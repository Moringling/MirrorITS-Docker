<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Database, FileText, Loader2, LogOut, Plus, RefreshCw,
  Save, Search, Trash2, Upload, X,
} from 'lucide-vue-next'
import {
  api, ApiError, jsonBody, repositoryPath, setSession,
  type AdminRepositoryDetail, type AdminRepositorySummary, type AdminSession,
  type Announcement, type AuditPage, type CacheJob, type ImageRequestStatsResponse,
  type RepositoryFile, type RepositoryMetadata, type SitePage,
} from '../api'
import MarkdownContent from './MarkdownContent.vue'

type AdminTab = 'images' | 'announcements' | 'help' | 'stats' | 'audit'

const { t, d, te } = useI18n()
const session = ref<AdminSession | null>(null)
const checking = ref(true)
const busy = ref(false)
const error = ref('')
const notice = ref('')
const tab = ref<AdminTab>('images')
const credentials = reactive({ username: '', password: '' })

const repositories = ref<AdminRepositorySummary[]>([])
const repositorySearch = ref('')
const selectedName = ref('')
const detail = ref<AdminRepositoryDetail | null>(null)
const metadata = ref<RepositoryMetadata | null>(null)
const tagSource = ref('')
const tagTarget = ref('')
const cacheTag = ref('')
const cacheJob = ref<CacheJob | null>(null)
const uploading = ref(false)

const addImageOpen = ref(false)
const newImage = reactive({
  name: '', tag: 'latest', description: '', category: 'docker', website: '', visible: true,
})
const newImageJob = ref<CacheJob | null>(null)
const newImageName = ref('')

const statsData = ref<ImageRequestStatsResponse | null>(null)
const statsDays = ref(7)
const statsSearch = ref('')
const audit = ref<AuditPage>({ items: [], page: 1, pageSize: 20, total: 0, totalPages: 1 })
const helpContent = ref('')
const helpUpdatedAt = ref('')
const helpView = ref<'write' | 'preview'>('write')

const articles = ref<Announcement[]>([])
const articleEditor = ref<Announcement | null>(null)
const articleDate = ref('')
const articleView = ref<'write' | 'preview'>('write')
const articleForm = ref<HTMLFormElement>()

const confirmation = ref<{ message: string; action: () => Promise<void> } | null>(null)
const confirmDialog = ref<HTMLDialogElement>()
let cacheTimer: ReturnType<typeof setInterval> | undefined
let addTimer: ReturnType<typeof setInterval> | undefined

const filteredRepositories = computed(() => {
  const query = repositorySearch.value.trim().toLowerCase()
  if (!query) return repositories.value
  return repositories.value.filter(item => item.name.toLowerCase().includes(query))
})
const sortedArticles = computed(() => [...articles.value].sort((a, b) => {
  if (a.pinned !== b.pinned) return a.pinned ? -1 : 1
  return new Date(b.date || b.createdAt).getTime() - new Date(a.date || a.createdAt).getTime()
}))
const cachePercent = computed(() => {
  if (!cacheJob.value || !cacheJob.value.totalBytes) return 0
  return Math.min(100, Math.round(cacheJob.value.doneBytes / cacheJob.value.totalBytes * 100))
})
const addRunning = computed(() => newImageJob.value?.state === 'queued' || newImageJob.value?.state === 'running')
const addCachePercent = computed(() => {
  if (!newImageJob.value || !newImageJob.value.totalBytes) return 0
  return Math.min(100, Math.round(newImageJob.value.doneBytes / newImageJob.value.totalBytes * 100))
})

const clone = <T,>(value: T): T => JSON.parse(JSON.stringify(value))

function message(value: unknown) {
  if (value instanceof ApiError) {
    if (value.code === 'NETWORK_ERROR') return t('admin.networkError')
    if (value.code === 'invalid credentials') return t('admin.loginFailed')
    if (value.status === 401) return t('admin.unauthorized')
    if (value.status === 403) return t('admin.unauthorized')
    const errors: Record<string, string> = {
      'title is required': t('admin.errors.titleRequired'),
      'published announcements need a body': t('admin.errors.bodyRequired'),
      'date must be RFC3339': t('admin.errors.invalidDate'),
      'image name is required': t('admin.errors.nameRequired'),
      'invalid repository name': t('admin.errors.invalidName'),
      'invalid tag': t('admin.errors.invalidTag'),
      'invalid category': t('admin.errors.invalidCategory'),
      'website must be an http(s) URL': t('admin.errors.invalidWebsite'),
    }
    if (errors[value.code]) return errors[value.code]
  }
  return t('admin.internalError')
}

async function run(action: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await action()
  } catch (value) {
    if (value instanceof ApiError && value.status === 401) {
      session.value = null
      setSession(null)
    }
    error.value = message(value)
  } finally {
    busy.value = false
  }
}

async function login() {
  const data = await api<AdminSession>('/admin/login', {
    method: 'POST',
    body: jsonBody(credentials),
  })
  setSession(data)
  session.value = data
  credentials.password = ''
  await loadTab(tab.value)
}

async function logout() {
  await api('/admin/logout', { method: 'POST' })
  session.value = null
  setSession(null)
  detail.value = null
  metadata.value = null
  articleEditor.value = null
}

function changeTab(value: AdminTab) {
  void run(async () => {
    tab.value = value
    await loadTab(value)
  })
}

async function loadTab(value: AdminTab) {
  if (value === 'images') await loadRepositories()
  else if (value === 'announcements') await loadArticles()
  else if (value === 'help') await loadHelp()
  else if (value === 'stats') await loadStats()
  else await loadAudit()
}

async function loadRepositories() {
  const data = await api<{ repositories: AdminRepositorySummary[] }>('/admin/repositories')
  repositories.value = data.repositories
  if (selectedName.value && repositories.value.some(item => item.name === selectedName.value)) {
    await openRepository(selectedName.value)
  } else if (repositories.value[0]) {
    await openRepository(repositories.value[0].name)
  } else {
    selectedName.value = ''
    detail.value = null
    metadata.value = null
  }
}

async function openRepository(name: string) {
  const data = await api<AdminRepositoryDetail>(`/admin/repositories/${repositoryPath(name)}`)
  selectedName.value = name
  detail.value = data
  metadata.value = clone(data.metadata)
  tagSource.value = data.tags[0] || ''
  tagTarget.value = ''
  cacheTag.value = data.tags[0] || ''
  cacheJob.value = null
  if (cacheTimer) clearInterval(cacheTimer)
}

function filterDescription(item: AdminRepositorySummary) {
  return item.metadata.description || ''
}

async function saveMetadata() {
  if (!detail.value || !metadata.value) return
  const saved = await api<RepositoryMetadata>(`/admin/repositories/${repositoryPath(detail.value.name)}`, {
    method: 'PUT',
    body: jsonBody({
      description: metadata.value.description,
      readme: metadata.value.readme,
      category: metadata.value.category,
      website: metadata.value.website,
      visible: metadata.value.visible,
    }),
  })
  metadata.value = clone(saved)
  detail.value.metadata = saved
  const row = repositories.value.find(item => item.name === detail.value?.name)
  if (row) row.metadata = saved
  notice.value = t('admin.saved')
}

function copyTagLabel(tag: string) {
  return tag
}

async function createTag() {
  if (!detail.value || !tagSource.value.trim() || !tagTarget.value.trim()) return
  const result = await api<{ name: string; tags: string[] }>(`/admin/tags/${repositoryPath(detail.value.name)}`, {
    method: 'POST',
    body: jsonBody({ source: tagSource.value.trim(), target: tagTarget.value.trim() }),
  })
  detail.value.tags = result.tags
  cacheTag.value = result.tags[0] || ''
  tagTarget.value = ''
  notice.value = t('admin.images.tagCreated')
}

function deleteTag(tag: string) {
  if (!detail.value) return
  void ask(t('admin.images.deleteTagConfirm', { tag }), async () => {
    await api(`/admin/tags/${repositoryPath(detail.value!.name)}?tag=${encodeURIComponent(tag)}`, { method: 'DELETE' })
    await openRepository(detail.value!.name)
    notice.value = t('admin.images.tagDeleted')
  })
}

async function startCache() {
  if (!detail.value || !cacheTag.value) return
  const job = await api<CacheJob>(`/admin/cache/${repositoryPath(detail.value.name)}`, {
    method: 'POST',
    body: jsonBody({ tag: cacheTag.value }),
  })
  cacheJob.value = job
  notice.value = t('admin.images.cacheStarted')
  if (cacheTimer) clearInterval(cacheTimer)
  cacheTimer = setInterval(() => { void pollCache(job.id) }, 1000)
}

async function pollCache(id: string) {
  try {
    const job = await api<CacheJob>(`/admin/cache-jobs/${id}`)
    cacheJob.value = job
    if (job.state === 'success' || job.state === 'failed') {
      if (cacheTimer) clearInterval(cacheTimer)
      cacheTimer = undefined
    }
  } catch {
    if (cacheTimer) clearInterval(cacheTimer)
    cacheTimer = undefined
  }
}

function openAddImage() {
  addImageOpen.value = true
  newImage.name = ''
  newImage.tag = 'latest'
  newImage.description = ''
  newImage.category = 'docker'
  newImage.website = ''
  newImage.visible = true
  newImageJob.value = null
  newImageName.value = ''
  error.value = ''
  notice.value = ''
  stopAddTimer()
}

function closeAddImage() {
  if (addRunning.value) return
  addImageOpen.value = false
  newImageJob.value = null
  stopAddTimer()
}

function stopAddTimer() {
  if (addTimer) clearInterval(addTimer)
  addTimer = undefined
}

async function createImage() {
  if (!newImage.name.trim() || addRunning.value) return
  const result = await api<{
    name: string
    tag: string
    metadata: RepositoryMetadata
    job: CacheJob
  }>('/admin/repositories', {
    method: 'POST',
    body: jsonBody({
      name: newImage.name.trim(),
      tag: newImage.tag.trim() || 'latest',
      description: newImage.description,
      category: newImage.category,
      website: newImage.website,
      visible: newImage.visible,
    }),
  })
  newImageName.value = result.name
  newImageJob.value = result.job
  notice.value = t('admin.images.addStarted', { name: result.name, tag: result.tag })
  stopAddTimer()
  addTimer = setInterval(() => { void pollNewImage(result.job.id) }, 1000)
}

async function pollNewImage(id: string) {
  try {
    const job = await api<CacheJob>(`/admin/cache-jobs/${id}`)
    newImageJob.value = job
    if (job.state === 'success') {
      stopAddTimer()
      await loadRepositories()
      await openRepository(newImageName.value)
      addImageOpen.value = false
      newImageJob.value = null
      notice.value = t('admin.images.imageAdded', { name: newImageName.value })
    } else if (job.state === 'failed') {
      stopAddTimer()
      error.value = job.error || t('admin.images.cacheFailed')
    }
  } catch (value) {
    stopAddTimer()
    error.value = message(value)
  }
}

function deleteImage() {
  if (!detail.value) return
  const name = detail.value.name
  void ask(t('admin.images.deleteImageConfirm', { name }), async () => {
    await api(`/admin/repositories/${repositoryPath(name)}`, { method: 'DELETE' })
    selectedName.value = ''
    detail.value = null
    metadata.value = null
    await loadRepositories()
    notice.value = t('admin.images.imageDeleted')
  })
}

async function uploadFile(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file || !detail.value) return
  uploading.value = true
  error.value = ''
  try {
    const form = new FormData()
    form.append('file', file)
    await api<RepositoryFile>(`/admin/files/${repositoryPath(detail.value.name)}`, {
      method: 'POST',
      body: form,
    })
    input.value = ''
    await openRepository(detail.value.name)
    notice.value = t('admin.saved')
  } catch (value) {
    error.value = message(value)
  } finally {
    uploading.value = false
  }
}

function deleteFile(file: RepositoryFile) {
  if (!detail.value) return
  void ask(t('admin.images.deleteFileConfirm', { name: file.originalName }), async () => {
    await api(`/admin/files/${repositoryPath(detail.value!.name)}?id=${file.id}`, { method: 'DELETE' })
    await openRepository(detail.value!.name)
    notice.value = t('admin.images.fileDeleted')
  })
}

function fileSize(bytes: number) {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

function formatCacheBytes(bytes: number) {
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

async function loadArticles() {
  const data = await api<{ announcements: Announcement[] }>('/admin/announcements')
  articles.value = data.announcements
}

async function loadStats() {
  const params = new URLSearchParams({ days: String(statsDays.value) })
  if (statsSearch.value.trim()) params.set('q', statsSearch.value.trim())
  statsData.value = await api<ImageRequestStatsResponse>(`/admin/stats?${params.toString()}`)
}

async function loadAudit(page = 1) {
  audit.value = await api<AuditPage>(`/admin/audit?page=${page}`)
}

async function loadHelp() {
  const page = await api<SitePage>('/admin/pages/help')
  helpContent.value = page.content
  helpUpdatedAt.value = page.updatedAt
}

async function saveHelp() {
  const page = await api<SitePage>('/admin/pages/help', {
    method: 'PUT',
    body: jsonBody({ content: helpContent.value }),
  })
  helpUpdatedAt.value = page.updatedAt
  notice.value = t('admin.saved')
}

function auditLabel(group: 'actions' | 'results', value: string) {
  const key = `admin.audit.${group}.${value}`
  return te(key) ? t(key) : value
}

function formatTimestamp(value: number) {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? String(value) : d(date, 'timestamp')
}

function dateInput(value: string) {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return new Intl.DateTimeFormat('en-CA', {
    year: 'numeric', month: '2-digit', day: '2-digit', timeZone: 'Asia/Shanghai',
  }).format(date)
}

function newArticle() {
  articleEditor.value = {
    id: 0, title: '', body: '', published: false, pinned: false,
    date: new Date().toISOString(), createdAt: '', updatedAt: '',
  }
  articleDate.value = dateInput(new Date().toISOString())
  articleView.value = 'write'
  void focusArticle()
}

function editArticle(item: Announcement) {
  articleEditor.value = clone(item)
  articleDate.value = dateInput(item.date)
  articleView.value = 'write'
  void focusArticle()
}

async function focusArticle() {
  await nextTick()
  articleForm.value?.scrollIntoView({ block: 'start' })
  articleForm.value?.querySelector<HTMLInputElement>('[name="article-title"]')?.focus({ preventScroll: true })
}

async function saveArticle(published: boolean) {
  if (!articleEditor.value) return
  const wasNew = !articleEditor.value.id
  const payload = {
    title: articleEditor.value.title,
    body: articleEditor.value.body,
    published,
    pinned: articleEditor.value.pinned,
    date: articleDate.value ? `${articleDate.value}T00:00:00+08:00` : '',
  }
  const saved = articleEditor.value.id
    ? await api<Announcement>(`/admin/announcements/${articleEditor.value.id}`, { method: 'PUT', body: jsonBody(payload) })
    : await api<Announcement>('/admin/announcements', { method: 'POST', body: jsonBody(payload) })
  articleEditor.value = saved
  articleDate.value = dateInput(saved.date)
  await loadArticles()
  notice.value = published
    ? t(wasNew ? 'admin.announcements.created' : 'admin.announcements.updated')
    : t('admin.saved')
}

function removeArticle(item: Announcement) {
  void ask(t('admin.announcements.deleteConfirm', { title: item.title }), async () => {
    await api(`/admin/announcements/${item.id}`, { method: 'DELETE' })
    if (articleEditor.value?.id === item.id) articleEditor.value = null
    await loadArticles()
    notice.value = t('admin.announcements.deleted')
  })
}

function formatDate(value: string) {
  if (!value) return t('admin.empty')
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : d(date, 'timestamp')
}

async function ask(messageText: string, action: () => Promise<void>) {
  confirmation.value = { message: messageText, action }
  await nextTick()
  confirmDialog.value?.showModal()
}

function confirmed() {
  const action = confirmation.value?.action
  confirmDialog.value?.close()
  if (action) void run(action)
}

onMounted(async () => {
  try {
    const data = await api<AdminSession>('/admin/session')
    setSession(data)
    session.value = data
    await loadTab(tab.value)
  } catch (value) {
    if (!(value instanceof ApiError && value.status === 401)) error.value = message(value)
  } finally {
    checking.value = false
  }
})

onBeforeUnmount(() => {
  if (cacheTimer) clearInterval(cacheTimer)
  if (addTimer) clearInterval(addTimer)
  setSession(null)
})
</script>

<template>
  <section id="administration" class="admin-page" tabindex="-1" :aria-busy="busy || checking">
    <div class="admin-top">
      <div>
        <h1>{{ t('admin.title') }}</h1>
        <p>{{ t(tab === 'images' ? 'admin.images.intro' : tab === 'announcements' ? 'admin.announcements.intro' : tab === 'help' ? 'admin.help.intro' : tab === 'stats' ? 'admin.stats.intro' : 'admin.audit.intro') }}</p>
      </div>
      <div v-if="session" class="admin-actions">
        <span class="admin-user"><Database :size="15" aria-hidden="true" />{{ session.username }}</span>
        <button type="button" @click="run(logout)"><LogOut :size="15" aria-hidden="true" />{{ t('admin.logout') }}</button>
      </div>
    </div>

    <p v-if="checking" class="admin-muted" role="status">{{ t('admin.checking') }}</p>
    <p v-if="error" class="admin-error" role="alert">{{ error }}</p>
    <p v-if="notice" class="admin-notice" role="status">{{ notice }}</p>

    <form v-if="!checking && !session" class="admin-login admin-form" @submit.prevent="run(login)">
      <label>{{ t('admin.username') }}<input v-model="credentials.username" autocomplete="username" required maxlength="128" /></label>
      <label>{{ t('admin.password') }}<input v-model="credentials.password" type="password" autocomplete="current-password" required maxlength="256" /></label>
      <button class="primary" :disabled="busy">{{ t(busy ? 'admin.busy' : 'admin.login') }}</button>
    </form>

    <template v-if="session">
      <nav class="admin-tabs" :aria-label="t('admin.title')">
        <button type="button" :aria-current="tab === 'images' ? 'page' : undefined" @click="changeTab('images')">{{ t('admin.tabs.images') }}</button>
        <button type="button" :aria-current="tab === 'announcements' ? 'page' : undefined" @click="changeTab('announcements')">{{ t('admin.tabs.announcements') }}</button>
        <button type="button" :aria-current="tab === 'help' ? 'page' : undefined" @click="changeTab('help')">{{ t('admin.tabs.help') }}</button>
        <button type="button" :aria-current="tab === 'stats' ? 'page' : undefined" @click="changeTab('stats')">{{ t('admin.tabs.stats') }}</button>
        <button type="button" :aria-current="tab === 'audit' ? 'page' : undefined" @click="changeTab('audit')">{{ t('admin.tabs.audit') }}</button>
      </nav>

      <template v-if="tab === 'images'">
        <div class="admin-toolbar">
          <h2>{{ t('admin.images.title') }}</h2>
          <div class="admin-actions">
            <button type="button" class="primary" :disabled="busy" @click="openAddImage"><Plus :size="15" aria-hidden="true" />{{ t('admin.images.addImage') }}</button>
            <button type="button" :disabled="busy" @click="run(loadRepositories)"><RefreshCw :size="15" aria-hidden="true" />{{ t('admin.refresh') }}</button>
          </div>
        </div>

        <section v-if="addImageOpen" class="admin-section admin-add-image">
          <div class="admin-toolbar">
            <h3>{{ t('admin.images.addTitle') }}</h3>
            <button type="button" :disabled="busy || addRunning" @click="closeAddImage"><X :size="15" aria-hidden="true" />{{ t('admin.close') }}</button>
          </div>
          <p class="admin-hint">{{ t('admin.images.addHint') }}</p>
          <form class="admin-form" @submit.prevent="run(createImage)">
            <div class="admin-columns">
              <label>{{ t('admin.images.imageName') }}
                <input v-model="newImage.name" required maxlength="255" placeholder="library/nginx" :disabled="addRunning" />
              </label>
              <label>{{ t('admin.images.imageTag') }}
                <input v-model="newImage.tag" required maxlength="128" pattern="[A-Za-z0-9_][A-Za-z0-9_.-]*" :disabled="addRunning" />
              </label>
            </div>
            <div class="admin-columns">
              <label>{{ t('admin.images.category') }}
                <select v-model="newImage.category" :disabled="addRunning">
                  <option value="docker">{{ t('images.categories.docker') }}</option>
                  <option value="k8s">{{ t('images.categories.k8s') }}</option>
                  <option value="other">{{ t('images.categories.other') }}</option>
                </select>
              </label>
              <label>{{ t('admin.images.website') }}<input v-model="newImage.website" type="url" :disabled="addRunning" /></label>
            </div>
            <label>{{ t('admin.images.description') }}<textarea v-model="newImage.description" rows="2" :placeholder="t('admin.images.descriptionHint')" :disabled="addRunning" /></label>
            <label class="check"><input v-model="newImage.visible" type="checkbox" :disabled="addRunning" />{{ t('admin.images.visible') }}</label>
            <div class="admin-actions">
              <button class="primary" :disabled="busy || addRunning || !newImage.name.trim()">
                <Loader2 v-if="addRunning" :size="15" class="spinning" aria-hidden="true" /><Plus v-else :size="15" aria-hidden="true" />
                {{ t(addRunning ? 'admin.images.adding' : 'admin.images.addSubmit') }}
              </button>
              <button type="button" :disabled="busy || addRunning" @click="closeAddImage">{{ t('admin.cancel') }}</button>
            </div>
            <div v-if="newImageJob" class="admin-cache-state" :data-state="newImageJob.state">
              <div class="admin-cache-line">
                <strong>{{ t(`admin.images.cacheState.${newImageJob.state}`) }}</strong>
                <span v-if="newImageJob.state === 'running'">{{ t('admin.images.cacheProgress', { done: formatCacheBytes(newImageJob.doneBytes), total: formatCacheBytes(newImageJob.totalBytes) }) }}</span>
              </div>
              <div class="admin-progress"><span :style="{ width: `${addCachePercent}%` }" /></div>
              <p v-if="newImageJob.error" class="admin-error">{{ newImageJob.error }}</p>
            </div>
          </form>
        </section>

        <div class="admin-split">
          <aside class="admin-repo-list" :aria-label="t('admin.images.directory')">
            <div class="search-box">
              <Search :size="17" aria-hidden="true" />
              <input v-model="repositorySearch" type="search" :placeholder="t('admin.search')" :aria-label="t('admin.search')" />
            </div>
            <button
              v-for="item in filteredRepositories"
              :key="item.name"
              type="button"
              class="admin-repo-item"
              :class="{ active: selectedName === item.name }"
              @click="run(() => openRepository(item.name))"
            >
              <span class="admin-repo-name">{{ item.name }}</span>
              <span class="admin-repo-meta">
                <span>{{ t(`images.categories.${item.metadata.category}`) }}</span>
                <span v-if="item.fileCount">{{ item.fileCount }} {{ t('admin.images.files') }}</span>
              </span>
              <small v-if="filterDescription(item)">{{ filterDescription(item) }}</small>
            </button>
            <p v-if="!filteredRepositories.length" class="admin-muted">{{ t('admin.images.noImages') }}</p>
          </aside>

          <section v-if="detail && metadata" class="admin-repo-editor">
            <header class="admin-repo-header">
              <div>
                <h2>{{ detail.name }}</h2>
                <p>{{ t('admin.images.tags') }}: {{ detail.tags.length }} · {{ detail.files.length }} {{ t('admin.images.files') }}</p>
              </div>
              <div class="admin-actions">
                <button type="button" class="danger" :disabled="busy" @click="deleteImage"><Trash2 :size="15" aria-hidden="true" />{{ t('admin.images.deleteImage') }}</button>
              </div>
            </header>

            <form class="admin-form admin-section" @submit.prevent="run(saveMetadata)">
              <h3>{{ t('admin.images.metadata') }}</h3>
              <div class="admin-columns">
                <label>{{ t('admin.images.category') }}
                  <select v-model="metadata.category">
                    <option value="docker">{{ t('images.categories.docker') }}</option>
                    <option value="k8s">{{ t('images.categories.k8s') }}</option>
                    <option value="other">{{ t('images.categories.other') }}</option>
                  </select>
                </label>
                <label>{{ t('admin.images.website') }}<input v-model="metadata.website" type="url" /></label>
              </div>
              <label>{{ t('admin.images.description') }}<textarea v-model="metadata.description" rows="2" :placeholder="t('admin.images.descriptionHint')" /></label>
              <label>{{ t('admin.images.readme') }}<textarea v-model="metadata.readme" rows="12" spellcheck="false" :placeholder="t('admin.images.readmeHint')" /></label>
              <label class="check"><input v-model="metadata.visible" type="checkbox" />{{ t('admin.images.visible') }}</label>
              <button class="primary" :disabled="busy"><Save :size="15" aria-hidden="true" />{{ t('admin.images.saveMetadata') }}</button>
            </form>

            <section class="admin-section">
              <h3>{{ t('admin.images.tags') }}</h3>
              <p class="admin-hint">{{ t('admin.images.tagHint') }}</p>
              <div v-if="detail.tags.length" class="admin-tag-list">
                <span v-for="tag in detail.tags" :key="tag" class="admin-tag">
                  <span>{{ copyTagLabel(tag) }}</span>
                  <button type="button" :title="t('admin.images.delete')" :disabled="busy" @click="deleteTag(tag)"><X :size="13" aria-hidden="true" /></button>
                </span>
              </div>
              <p v-else class="admin-muted">{{ t('admin.images.noTags') }}</p>
              <form class="admin-inline-form" @submit.prevent="run(createTag)">
                <label>{{ t('admin.images.sourceTag') }}
                  <select v-model="tagSource" required>
                    <option v-for="tag in detail.tags" :key="tag" :value="tag">{{ tag }}</option>
                  </select>
                </label>
                <label>{{ t('admin.images.targetTag') }}<input v-model="tagTarget" required pattern="[A-Za-z0-9_][A-Za-z0-9_.-]*" /></label>
                <button class="primary" :disabled="busy || !tagSource || !tagTarget.trim()"><Plus :size="15" aria-hidden="true" />{{ t('admin.images.createTag') }}</button>
              </form>
            </section>

            <section class="admin-section">
              <h3>{{ t('admin.images.cache') }}</h3>
              <form v-if="detail.tags.length" class="admin-inline-form" @submit.prevent="run(startCache)">
                <label>{{ t('admin.images.cacheTag') }}
                  <select v-model="cacheTag">
                    <option v-for="tag in detail.tags" :key="tag" :value="tag">{{ tag }}</option>
                  </select>
                </label>
                <button class="primary" :disabled="busy || !cacheTag || cacheJob?.state === 'queued' || cacheJob?.state === 'running'"><Loader2 v-if="cacheJob && (cacheJob.state === 'queued' || cacheJob.state === 'running')" :size="15" class="spinning" aria-hidden="true" /><RefreshCw v-else :size="15" aria-hidden="true" />{{ t('admin.images.startCache') }}</button>
              </form>
              <p v-else class="admin-muted">{{ t('admin.images.noTags') }}</p>
              <div v-if="cacheJob" class="admin-cache-state" :data-state="cacheJob.state">
                <div class="admin-cache-line">
                  <strong>{{ t(`admin.images.cacheState.${cacheJob.state}`) }}</strong>
                  <span v-if="cacheJob.state === 'running'">{{ t('admin.images.cacheProgress', { done: formatCacheBytes(cacheJob.doneBytes), total: formatCacheBytes(cacheJob.totalBytes) }) }}</span>
                </div>
                <div class="admin-progress"><span :style="{ width: `${cachePercent}%` }" /></div>
                <p v-if="cacheJob.error" class="admin-error">{{ cacheJob.error }}</p>
              </div>
            </section>

            <section class="admin-section">
              <div class="admin-toolbar">
                <h3>{{ t('admin.images.files') }}</h3>
                <label class="admin-upload-label">
                  <Upload :size="15" aria-hidden="true" />{{ uploading ? t('admin.images.uploading') : t('admin.images.upload') }}
                  <input type="file" :disabled="uploading" @change="uploadFile" />
                </label>
              </div>
              <ul v-if="detail.files.length" class="admin-file-list">
                <li v-for="file in detail.files" :key="file.id">
                  <FileText :size="16" aria-hidden="true" />
                  <a :href="`/api/v1/files/${repositoryPath(detail.name)}?id=${file.id}`" target="_blank" rel="noopener noreferrer">{{ file.originalName }}</a>
                  <small>{{ fileSize(file.sizeBytes) }}</small>
                  <button type="button" :title="t('admin.images.delete')" :disabled="busy" @click="deleteFile(file)"><Trash2 :size="14" aria-hidden="true" /></button>
                </li>
              </ul>
              <p v-else class="admin-muted">{{ t('admin.images.noFiles') }}</p>
            </section>
          </section>

          <div v-else class="admin-placeholder">
            <Database :size="28" aria-hidden="true" />
            <p>{{ t('admin.images.select') }}</p>
          </div>
        </div>
      </template>

      <template v-if="tab === 'announcements'">
        <div class="admin-toolbar">
          <h2>{{ t('admin.announcements.title') }}</h2>
          <div class="admin-actions">
            <a class="admin-public-link" href="/announcements" target="_blank" rel="noopener noreferrer">{{ t('admin.announcements.title') }}</a>
            <button type="button" class="primary" :disabled="busy" @click="newArticle"><Plus :size="15" aria-hidden="true" />{{ t('admin.announcements.new') }}</button>
          </div>
        </div>

        <form v-if="articleEditor" ref="articleForm" class="admin-editor admin-form" @submit.prevent="run(() => saveArticle(articleEditor?.published ?? false))">
          <div class="admin-toolbar">
            <h3>{{ t(articleEditor.id ? 'admin.announcements.edit' : 'admin.announcements.new') }}</h3>
            <button type="button" :disabled="busy" @click="articleEditor = null"><X :size="15" aria-hidden="true" />{{ t('admin.close') }}</button>
          </div>
          <label>{{ t('admin.announcements.articleTitle') }}<input v-model="articleEditor.title" name="article-title" required maxlength="300" /></label>
          <div class="admin-columns">
            <label>{{ t('admin.announcements.date') }}<input v-model="articleDate" type="date" /></label>
            <label class="check"><input v-model="articleEditor.pinned" type="checkbox" />{{ t('admin.announcements.pinned') }}</label>
          </div>
          <div class="article-view-switch">
            <button type="button" :aria-pressed="articleView === 'write'" @click="articleView = 'write'">{{ t('admin.announcements.body') }}</button>
            <button type="button" :aria-pressed="articleView === 'preview'" @click="articleView = 'preview'">{{ t('admin.announcements.preview') }}</button>
          </div>
          <div class="article-workspace" :data-view="articleView">
            <label class="article-source">{{ t('admin.announcements.body') }}<textarea v-model="articleEditor.body" rows="16" spellcheck="false" /></label>
            <section class="article-preview">
              <h4>{{ t('admin.announcements.preview') }}</h4>
              <h2>{{ articleEditor.title || t('admin.announcements.articleTitle') }}</h2>
              <MarkdownContent v-if="articleEditor.body" :source="articleEditor.body" />
              <p v-else class="admin-muted">{{ t('admin.announcements.previewEmpty') }}</p>
            </section>
          </div>
          <div class="admin-actions">
            <button type="submit" class="primary" :disabled="busy">{{ t(articleEditor.id ? 'admin.announcements.update' : 'admin.announcements.saveDraft') }}</button>
            <button type="button" :disabled="busy" @click="run(() => saveArticle(!articleEditor?.published))">{{ t(articleEditor.published ? 'admin.announcements.unpublish' : 'admin.announcements.publish') }}</button>
          </div>
        </form>

        <div class="admin-table-wrap">
          <table>
            <thead><tr><th>{{ t('admin.announcements.articleTitle') }}</th><th>{{ t('admin.announcements.status') }}</th><th>{{ t('admin.announcements.date') }}</th><th>{{ t('admin.actions') }}</th></tr></thead>
            <tbody>
              <tr v-for="item in sortedArticles" :key="item.id">
                <td class="admin-article-title">{{ item.title }}<span v-if="item.pinned"> · {{ t('admin.announcements.pinned') }}</span></td>
                <td>{{ t(item.published ? 'admin.announcements.published' : 'admin.announcements.draft') }}</td>
                <td>{{ formatDate(item.date) }}</td>
                <td><div class="admin-actions"><button type="button" :disabled="busy" @click="editArticle(item)">{{ t('admin.announcements.edit') }}</button><button type="button" :disabled="busy" @click="removeArticle(item)">{{ t('admin.announcements.remove') }}</button></div></td>
              </tr>
            </tbody>
          </table>
          <p v-if="!articles.length" class="admin-muted">{{ t('admin.announcements.noAnnouncements') }}</p>
        </div>
      </template>

      <template v-if="tab === 'help'">
        <div class="admin-toolbar">
          <h2>{{ t('admin.help.title') }}</h2>
          <a class="admin-public-link" href="/help/" target="_blank" rel="noopener noreferrer">{{ t('admin.help.view') }}</a>
        </div>
        <p class="admin-hint">{{ t('admin.help.intro') }}</p>
        <form class="admin-editor admin-form" @submit.prevent="run(saveHelp)">
          <div class="article-view-switch">
            <button type="button" :aria-pressed="helpView === 'write'" @click="helpView = 'write'">{{ t('admin.help.content') }}</button>
            <button type="button" :aria-pressed="helpView === 'preview'" @click="helpView = 'preview'">{{ t('admin.help.preview') }}</button>
          </div>
          <div class="article-workspace" :data-view="helpView">
            <label class="article-source">{{ t('admin.help.content') }}<textarea v-model="helpContent" rows="18" spellcheck="false" /></label>
            <section class="article-preview">
              <h4>{{ t('admin.help.preview') }}</h4>
              <MarkdownContent v-if="helpContent" :source="helpContent" />
              <p v-else class="admin-muted">{{ t('admin.help.previewEmpty') }}</p>
            </section>
          </div>
          <div class="admin-actions">
            <button type="submit" class="primary" :disabled="busy">{{ t('admin.help.save') }}</button>
            <span v-if="helpUpdatedAt" class="admin-muted">{{ t('admin.help.updatedAt', { time: formatDate(helpUpdatedAt) }) }}</span>
          </div>
        </form>
      </template>

      <template v-if="tab === 'stats'">
        <div class="admin-toolbar">
          <h2>{{ t('admin.stats.title') }}</h2>
          <form class="admin-stats-filters" @submit.prevent="run(loadStats)">
            <input v-model="statsSearch" type="search" :placeholder="t('admin.stats.search')" :aria-label="t('admin.stats.search')" />
            <label class="stats-period">
              <span>{{ t('admin.stats.period') }}</span>
              <select v-model.number="statsDays" @change="run(loadStats)">
                <option :value="1">{{ t('admin.stats.days.one') }}</option>
                <option :value="7">{{ t('admin.stats.days.seven') }}</option>
                <option :value="30">{{ t('admin.stats.days.thirty') }}</option>
                <option :value="0">{{ t('admin.stats.days.all') }}</option>
              </select>
            </label>
            <button type="submit" :disabled="busy"><Search :size="15" aria-hidden="true" />{{ t('admin.stats.query') }}</button>
          </form>
        </div>

        <template v-if="statsData">
          <div class="admin-stats-summary">
            <div><strong>{{ statsData.requests.toLocaleString() }}</strong><span>{{ t('admin.stats.requests') }}</span></div>
            <div><strong>{{ statsData.repositories.toLocaleString() }}</strong><span>{{ t('admin.stats.repositories') }}</span></div>
            <div><strong>{{ statsData.references.toLocaleString() }}</strong><span>{{ t('admin.stats.references') }}</span></div>
          </div>
          <p class="admin-hint">
            {{ statsData.from ? t('admin.stats.range', { from: statsData.from, to: statsData.to }) : t('admin.stats.rangeAll') }}
          </p>
          <div class="admin-table-wrap">
            <table>
              <thead><tr><th>{{ t('admin.stats.repository') }}</th><th>{{ t('admin.stats.reference') }}</th><th>{{ t('admin.stats.count') }}</th><th>{{ t('admin.stats.lastRequested') }}</th></tr></thead>
              <tbody>
                <tr v-for="item in statsData.stats" :key="`${item.repository}:${item.reference}`">
                  <td class="admin-repo-name">{{ item.repository }}</td>
                  <td class="admin-stat-tag">{{ item.reference }}</td>
                  <td>{{ item.count.toLocaleString() }}</td>
                  <td>{{ formatDate(item.lastRequestedAt) }}</td>
                </tr>
              </tbody>
            </table>
            <p v-if="!statsData.stats.length" class="admin-muted">{{ t('admin.stats.empty') }}</p>
          </div>
          <p v-if="statsData.truncated" class="admin-hint">{{ t('admin.stats.truncated') }}</p>
        </template>
        <p v-else class="admin-muted">{{ t('admin.loading') }}</p>
      </template>

      <template v-if="tab === 'audit'">
        <div class="admin-toolbar">
          <h2>{{ t('admin.audit.title') }}</h2>
          <div class="admin-actions">
            <span class="admin-muted">{{ t('admin.audit.total', { total: audit.total.toLocaleString() }) }}</span>
            <button type="button" :disabled="busy" @click="run(() => loadAudit(audit.page))"><RefreshCw :size="15" aria-hidden="true" />{{ t('admin.refresh') }}</button>
          </div>
        </div>
        <div class="admin-table-wrap">
          <table id="admin-audit-table" :aria-label="t('admin.audit.title')">
            <thead><tr><th>{{ t('admin.audit.time') }}</th><th>{{ t('admin.audit.actor') }}</th><th>{{ t('admin.audit.action') }}</th><th>{{ t('admin.audit.target') }}</th><th>{{ t('admin.audit.result') }}</th></tr></thead>
            <tbody>
              <tr v-for="entry in audit.items" :key="entry.id">
                <td>{{ formatTimestamp(entry.created) }}</td>
                <td>{{ entry.username }}</td>
                <td><span class="admin-audit-action">{{ auditLabel('actions', entry.action) }}</span></td>
                <td class="admin-audit-target">{{ entry.target || t('admin.empty') }}</td>
                <td><span class="admin-audit-result" :data-result="entry.result">{{ auditLabel('results', entry.result) }}</span></td>
              </tr>
            </tbody>
          </table>
          <p v-if="!audit.items.length" class="admin-muted">{{ t('admin.audit.empty') }}</p>
        </div>
        <nav v-if="audit.totalPages > 1" class="admin-pagination" :aria-label="t('admin.audit.pagination')">
          <span>{{ t('admin.audit.pagePosition', { page: audit.page, pages: audit.totalPages }) }}</span>
          <div class="admin-page-controls">
            <button type="button" :disabled="busy || audit.page <= 1" aria-controls="admin-audit-table" @click="run(() => loadAudit(audit.page - 1))">{{ t('admin.audit.previousPage') }}</button>
            <button type="button" :disabled="busy || audit.page >= audit.totalPages" aria-controls="admin-audit-table" @click="run(() => loadAudit(audit.page + 1))">{{ t('admin.audit.nextPage') }}</button>
          </div>
        </nav>
      </template>
    </template>

    <dialog ref="confirmDialog" class="admin-confirm" :aria-label="t('admin.confirm')" @close="confirmation = null">
      <p>{{ confirmation?.message }}</p>
      <div class="admin-actions">
        <button type="button" @click="confirmDialog?.close()">{{ t('admin.cancel') }}</button>
        <button type="button" class="primary" @click="confirmed">{{ t('admin.confirm') }}</button>
      </div>
    </dialog>
  </section>
</template>

<style scoped>
.admin-page { min-width: 0; padding: 12px 0 40px; }
.admin-top, .admin-toolbar { display: flex; justify-content: space-between; align-items: center; gap: 16px; flex-wrap: wrap; margin-bottom: 22px; }
.admin-top h1 { margin: 0; font-size: 32px; line-height: 1.3; letter-spacing: -.03em; }
.admin-top p { margin: 7px 0 0; color: var(--ink-2); font-size: 13px; }
.admin-toolbar { margin-bottom: 14px; }
.admin-toolbar h2 { margin: 0; font-size: 24px; }
.admin-toolbar h3 { margin: 0; }
.admin-toolbar > button, .admin-toolbar .admin-actions button { display: inline-flex; align-items: center; gap: 6px; }
.admin-stats-filters { display: flex; align-items: flex-end; gap: 10px; flex-wrap: wrap; }
.admin-stats-filters input[type='search'] { width: 260px; }
.admin-stats-filters .stats-period { flex-direction: row; align-items: center; gap: 8px; color: var(--ink-2); font-size: 12px; }
.admin-stats-filters .stats-period select { width: auto; min-height: 38px; }
.admin-stats-filters button { display: inline-flex; align-items: center; gap: 6px; }
.admin-stats-summary { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 14px; margin-bottom: 8px; }
.admin-stats-summary > div { display: flex; flex-direction: column; gap: 4px; padding: 18px; border: 1px solid var(--line); border-radius: 6px; background: var(--surface); }
.admin-stats-summary strong { color: var(--blue); font-size: 30px; line-height: 1.1; }
.admin-stats-summary span { color: var(--ink-2); font-size: 12px; }
.admin-stat-tag { color: var(--ink-2); font: 12px/1.5 ui-monospace, Consolas, monospace; }
.admin-pagination { display: flex; align-items: center; justify-content: space-between; gap: 14px; flex-wrap: wrap; margin-top: 18px; color: var(--ink-2); font-size: 13px; }
.admin-page-controls { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; font-variant-numeric: tabular-nums; }
.admin-page-controls button { min-height: 34px; padding: 5px 11px; }
.admin-audit-action { color: var(--ink); font-size: 13px; }
.admin-audit-target { color: var(--ink-2); font: 12px/1.5 ui-monospace, Consolas, monospace; overflow-wrap: anywhere; }
.admin-audit-result { display: inline-flex; align-items: center; padding: 2px 8px; border: 1px solid var(--line); border-radius: 999px; color: var(--ink-2); font-size: 11px; line-height: 1.6; white-space: nowrap; }
.admin-audit-result[data-result='success'] { border-color: color-mix(in srgb, var(--green) 30%, var(--line)); background: color-mix(in srgb, var(--green) 9%, transparent); color: var(--green); }
.admin-audit-result[data-result='denied'], .admin-audit-result[data-result='failed'] { border-color: color-mix(in srgb, var(--red) 30%, var(--line)); background: var(--red-soft); color: var(--red); }
.admin-audit-result[data-result='submitted'] { border-color: color-mix(in srgb, var(--blue) 30%, var(--line)); background: var(--blue-soft); color: var(--blue); }
.admin-actions { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; }
.admin-user { display: inline-flex; align-items: center; gap: 6px; color: var(--ink-2); font-size: 13px; }
button { min-height: 38px; padding: 7px 13px; border: 1px solid var(--line); border-radius: 4px; color: var(--ink); background: var(--panel); cursor: pointer; font-size: 14px; }
button:hover:not(:disabled) { border-color: var(--blue); color: var(--blue); }
button:disabled { opacity: .5; cursor: wait; }
.primary { background: var(--blue); color: var(--on-accent); border-color: var(--blue); }
.primary:hover:not(:disabled) { color: var(--on-accent); filter: brightness(1.08); }
.danger { color: var(--red); }
.danger:hover:not(:disabled) { border-color: var(--red); color: var(--red); }
.admin-tabs { display: flex; gap: 6px; overflow-x: auto; padding: 4px 0 18px; margin-bottom: 22px; }
.admin-tabs button { flex-shrink: 0; border-color: transparent; background: transparent; }
.admin-tabs [aria-current='page'] { border-bottom: 2px solid var(--blue); color: var(--blue); border-radius: 0; font-weight: 700; }
.admin-muted, .admin-hint { color: var(--ink-2); font-size: 13px; line-height: 1.65; }
.admin-hint { margin: 0 0 14px; }
.admin-error, .admin-notice { padding: 12px 16px; border-left: 3px solid var(--blue); background: var(--panel); overflow-wrap: anywhere; }
.admin-error { border-color: var(--red); color: var(--red); }
.admin-form { display: grid; gap: 18px; max-width: 1100px; }
.admin-login { max-width: 420px; }
label { display: flex; flex-direction: column; gap: 8px; min-width: 0; font-size: 14px; font-weight: 500; }
input, textarea, select { width: 100%; min-width: 0; min-height: 40px; padding: 9px 11px; border: 1px solid var(--line); border-radius: 4px; background: var(--panel); color: var(--ink); font: inherit; }
textarea { resize: vertical; line-height: 1.7; }
.check { flex-direction: row; align-items: center; gap: 8px; }
.check input { width: 18px; min-height: 18px; accent-color: var(--blue); }
.admin-columns { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 18px; }
.admin-form > button { justify-self: start; display: inline-flex; align-items: center; gap: 6px; }
.admin-split { display: grid; grid-template-columns: 300px minmax(0, 1fr); gap: 26px; align-items: start; }
.admin-repo-list { position: sticky; top: 16px; max-height: calc(100dvh - 32px); overflow: auto; padding-right: 4px; }
.admin-repo-list .search-box { height: 40px; margin-bottom: 10px; }
.admin-repo-list .search-box input { font-size: 12px; }
.admin-repo-item { display: grid; gap: 4px; width: 100%; margin-bottom: 4px; padding: 10px 11px; border-color: transparent; background: transparent; text-align: left; }
.admin-repo-item:hover, .admin-repo-item.active { background: var(--blue-soft); border-color: color-mix(in srgb, var(--blue) 28%, transparent); }
.admin-repo-name { color: var(--blue); font: 600 13px/1.5 ui-monospace, Consolas, monospace; overflow-wrap: anywhere; }
.admin-repo-meta { display: flex; flex-wrap: wrap; gap: 8px; color: var(--ink-2); font-size: 11px; }
.admin-repo-item small { color: var(--ink-2); font-size: 11px; line-height: 1.5; overflow-wrap: anywhere; }
.admin-repo-editor { min-width: 0; }
.admin-repo-header { display: flex; justify-content: space-between; align-items: flex-start; gap: 18px; flex-wrap: wrap; margin-bottom: 22px; }
.admin-repo-header h2 { margin: 0; color: var(--blue); font: 600 24px/1.4 ui-monospace, Consolas, monospace; overflow-wrap: anywhere; }
.admin-repo-header p { margin: 5px 0 0; color: var(--ink-2); font-size: 12px; }
.admin-section { margin: 26px 0; padding: 22px; border: 1px solid var(--line); border-radius: 6px; }
.admin-section h3 { margin: 0 0 14px; font-size: 19px; }
.admin-add-image { margin-top: 0; margin-bottom: 22px; }
.admin-add-image .admin-toolbar { margin-bottom: 6px; }
.admin-add-image .admin-form { max-width: none; }
.admin-tag-list { display: flex; flex-wrap: wrap; gap: 7px; margin-bottom: 16px; }
.admin-tag { display: inline-flex; align-items: center; gap: 4px; border: 1px solid var(--line); border-radius: 5px; background: var(--panel); font: 12px/1.5 ui-monospace, Consolas, monospace; }
.admin-tag > span { padding: 3px 7px; }
.admin-tag button { min-height: 27px; padding: 2px 5px; border: 0; border-left: 1px solid var(--line); border-radius: 0; color: var(--ink-2); background: transparent; }
.admin-tag button:hover:not(:disabled) { color: var(--red); }
.admin-inline-form { display: flex; align-items: flex-end; flex-wrap: wrap; gap: 12px; }
.admin-inline-form label { flex: 1 1 180px; max-width: 300px; }
.admin-cache-state { margin-top: 16px; padding: 12px 14px; border: 1px solid var(--line); border-radius: 5px; background: var(--surface); }
.admin-cache-line { display: flex; justify-content: space-between; gap: 12px; flex-wrap: wrap; color: var(--ink-2); font-size: 12px; }
.admin-cache-line strong { color: var(--ink); }
.admin-progress { height: 8px; margin-top: 9px; overflow: hidden; border-radius: 999px; background: var(--line); }
.admin-progress span { display: block; height: 100%; background: var(--blue); transition: width .3s; }
.admin-cache-state[data-state='success'] .admin-progress span { background: var(--green); }
.admin-cache-state[data-state='failed'] .admin-progress span { background: var(--red); }
.admin-upload-label { display: inline-flex; align-items: center; gap: 6px; min-height: 38px; padding: 7px 12px; border: 1px solid var(--line); border-radius: 4px; color: var(--blue); cursor: pointer; font-size: 13px; }
.admin-upload-label:hover { background: var(--blue-soft); }
.admin-upload-label input { display: none; }
.admin-file-list { display: grid; gap: 8px; margin: 0; padding: 0; list-style: none; }
.admin-file-list li { display: flex; align-items: center; gap: 8px; min-width: 0; padding: 8px 0; border-bottom: 1px solid var(--line); }
.admin-file-list a { min-width: 0; color: var(--blue); font-size: 13px; overflow-wrap: anywhere; }
.admin-file-list a:hover { text-decoration: underline; text-underline-offset: 3px; }
.admin-file-list small { margin-left: auto; color: var(--ink-2); font-size: 11px; white-space: nowrap; }
.admin-file-list button { min-height: 30px; padding: 3px 7px; }
.admin-placeholder { display: flex; flex-direction: column; align-items: center; justify-content: center; min-height: 260px; border: 1px dashed var(--line); color: var(--ink-2); }
.admin-placeholder p { margin: 10px 0 0; }
.admin-editor { margin: 20px 0; padding: 22px; border: 1px solid var(--line); border-radius: 6px; }
.admin-editor .admin-toolbar { margin-bottom: 4px; }
.admin-editor .admin-toolbar button { display: inline-flex; align-items: center; gap: 4px; }
.article-view-switch { display: none; gap: 8px; }
.article-view-switch [aria-pressed='true'] { color: var(--blue); border-color: var(--blue); }
.article-workspace { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 28px; align-items: start; }
.article-source textarea { min-height: 340px; font: 13px/1.7 ui-monospace, Consolas, monospace; }
.article-preview { min-width: 0; overflow-wrap: anywhere; }
.article-preview h4 { margin: 0 0 12px; font-size: 13px; font-weight: 500; color: var(--ink-2); }
.article-preview h2 { font-size: 24px; line-height: 1.5; color: var(--blue); }
.article-preview :deep(.markdown-content) { font-size: 15px; line-height: 1.9; }
.admin-table-wrap { max-width: 100%; overflow: auto; margin-top: 18px; }
table { width: 100%; border-collapse: collapse; font-size: 14px; }
th, td { padding: 12px 10px; border-bottom: 1px solid var(--line); text-align: left; vertical-align: middle; }
thead th { color: var(--ink-2); font-size: 12px; font-weight: 700; white-space: nowrap; }
.admin-article-title { overflow-wrap: anywhere; }
.admin-article-title span { color: var(--blue); font-size: 11px; }
.admin-confirm { width: min(500px, calc(100% - 32px)); padding: 26px; border: 1px solid var(--line); border-radius: 6px; color: var(--ink); background: var(--panel); }
.admin-confirm::backdrop { background: rgba(0, 0, 0, .5); }
.admin-confirm p { margin: 0 0 22px; line-height: 1.8; }
@media (max-width: 980px) {
  .admin-split { grid-template-columns: minmax(0, 1fr); }
  .admin-repo-list { position: static; max-height: none; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 4px; }
  .admin-repo-list .search-box { grid-column: 1 / -1; }
  .article-workspace { grid-template-columns: minmax(0, 1fr); }
}
@media (max-width: 700px) {
  .admin-top { align-items: flex-start; }
  .admin-top h1 { font-size: 27px; }
  .admin-columns { grid-template-columns: minmax(0, 1fr); }
  .admin-repo-list { grid-template-columns: minmax(0, 1fr); }
  .admin-section, .admin-editor { padding: 16px; }
  .admin-repo-header h2 { font-size: 19px; }
  .article-view-switch { display: flex; }
  .article-workspace[data-view='write'] .article-preview,
  .article-workspace[data-view='preview'] .article-source { display: none; }
  .admin-file-list li { flex-wrap: wrap; }
  .admin-file-list small { margin-left: 0; }
  .admin-pagination { align-items: flex-start; }
  .admin-page-controls { width: 100%; justify-content: space-between; }
  .admin-page-controls button { min-height: 42px; }
}
</style>
