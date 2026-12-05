<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowRight, Boxes, Check, ChevronDown, Container, Copy, Download, ExternalLink,
  FileText, Package, RefreshCw, Search, Server, X,
} from 'lucide-vue-next'
import { api, mainMirrorSite, registryHost, repositoryPath, type RepositoryFile, type TagsResponse } from '../api'
import { announcementUrl, useAnnouncements } from '../announcements'
import { copyText } from '../copy-text'
import { categoryOrder, type CategoryFilter, type ImageEntry } from '../images'
import MarkdownContent from './MarkdownContent.vue'
import { useCatalog } from '../useCatalog'
import { useHealth } from '../useHealth'

const { t, d } = useI18n()
const { entries, loading, refreshing, failed, updatedAt, refresh } = useCatalog()
const { online, checking } = useHealth()
const {
  items: announcements,
  loading: announcementsLoading,
  failed: announcementsFailed,
  load: loadAnnouncements,
} = useAnnouncements()
const search = ref('')
const searchInput = ref<HTMLInputElement>()
const category = ref<CategoryFilter>('all')
const expanded = reactive(new Set<string>())
interface TagState {
  loading: boolean
  error: boolean
  tags: string[]
  readme: string
  files: RepositoryFile[]
}

const tagStates = reactive<Record<string, TagState>>({})
const tagLimits = reactive<Record<string, number>>({})
const copiedKey = ref('')

const TAG_PAGE = 60
const categoryIcons = { docker: Container, k8s: Boxes, other: Package }
const categoryFilters: CategoryFilter[] = ['all', ...categoryOrder]
const daemonConfig = JSON.stringify({ 'registry-mirrors': [`https://${registryHost}`] }, null, 2)
const previewAnnouncements = computed(() => announcements.value.slice(0, 3))

const counts = computed<Record<CategoryFilter, number>>(() => ({
  all: entries.value.length,
  docker: entries.value.filter(entry => entry.category === 'docker').length,
  k8s: entries.value.filter(entry => entry.category === 'k8s').length,
  other: entries.value.filter(entry => entry.category === 'other').length,
}))

const healthLabel = computed(() => {
  if (checking.value && online.value === null) return t('status.checking')
  if (online.value === null) return t('status.unknown')
  return t(online.value ? 'status.online' : 'status.offline')
})

const filteredEntries = computed(() => {
  const query = search.value.trim().toLowerCase()
  return entries.value.filter((entry) => {
    if (category.value !== 'all' && entry.category !== category.value) return false
    if (!query) return true
    return [
      entry.name,
      entry.shortName,
      description(entry),
      ...(tagStates[entry.name]?.tags || []),
      tagStates[entry.name]?.readme || '',
      ...(tagStates[entry.name]?.files || []).map(file => file.originalName),
    ].join(' ').toLowerCase().includes(query)
  })
})

const groups = computed(() => {
  if (entries.value.length === 0) return []
  const visibleCategories = category.value === 'all' ? categoryOrder : [category.value]
  return visibleCategories
    .map(value => ({
      category: value,
      items: filteredEntries.value.filter(entry => entry.category === value),
    }))
    .filter(group => group.items.length > 0 || (!search.value.trim() && category.value === 'all'))
})

const hasFilters = computed(() => Boolean(search.value.trim()) || category.value !== 'all')
const showEmpty = computed(() => !loading.value && filteredEntries.value.length === 0)

function description(entry: ImageEntry) {
  return entry.customDescription || t(`images.descriptions.${entry.descriptionKey}`)
}

function tagButtonLabel(entry: ImageEntry) {
  const state = tagStates[entry.name]
  if (!state) return t('images.loadTags')
  if (state.loading) return t('images.loadingTags')
  if (state.error) return t('images.retry')
  if (!state.tags.length && (state.readme || state.files.length)) return t('images.details')
  if (!state.tags.length) return t('images.tagsEmpty')
  return t('images.tagCount', { count: state.tags.length })
}

function fileUrl(name: string, id: number) {
  return `/api/v1/files/${repositoryPath(name)}?id=${id}`
}

function fileSize(bytes: number) {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

function tagLimit(name: string) {
  return tagLimits[name] ?? TAG_PAGE
}

function visibleTags(name: string) {
  return (tagStates[name]?.tags || []).slice(0, tagLimit(name))
}

function remainingTags(name: string) {
  return Math.max(0, (tagStates[name]?.tags.length || 0) - tagLimit(name))
}

function showMoreTags(name: string) {
  tagLimits[name] = tagLimit(name) + TAG_PAGE
}

async function loadTags(name: string) {
  const previous = tagStates[name]
  tagStates[name] = {
    loading: true,
    error: false,
    tags: previous?.tags || [],
    readme: previous?.readme || '',
    files: previous?.files || [],
  }
  try {
    const data = await api<TagsResponse>(`/repositories/${repositoryPath(name)}`)
    tagStates[name] = {
      loading: false,
      error: false,
      tags: [...(data.tags || [])].sort((a, b) => a.localeCompare(b, undefined, { numeric: true, sensitivity: 'base' })),
      readme: data.metadata?.readme || '',
      files: data.files || [],
    }
  } catch {
    tagStates[name] = { loading: false, error: true, tags: [], readme: '', files: [] }
  }
}

function toggleTags(entry: ImageEntry) {
  if (expanded.has(entry.name)) {
    expanded.delete(entry.name)
    return
  }
  expanded.add(entry.name)
  if (!tagStates[entry.name] || tagStates[entry.name].error) void loadTags(entry.name)
}

function resetFilters() {
  search.value = ''
  category.value = 'all'
  searchInput.value?.focus()
}

function pullCommand(name: string, tag?: string) {
  return `docker pull ${registryHost}/${name}${tag ? `:${tag}` : ''}`
}

function tagCopyKey(name: string, tag: string) {
  return `tag:${name}:${tag}`
}

async function copyValue(value: string, key: string) {
  try {
    await copyText(value)
    copiedKey.value = key
    window.setTimeout(() => {
      if (copiedKey.value === key) copiedKey.value = ''
    }, 1800)
  } catch {
    copiedKey.value = ''
  }
}

function announcementDate(date: string) {
  const value = new Date(date)
  return Number.isNaN(value.getTime()) ? date : d(value, 'announcement')
}

onMounted(() => {
  void loadAnnouncements()
})

function focusSearch() {
  searchInput.value?.focus()
}
defineExpose({ focusSearch })
</script>

<template>
  <div class="explore-page">
    <p v-if="loading" class="data-notice" role="status">{{ t('common.loading') }}</p>
    <p v-else-if="failed && entries.length" class="data-notice" role="status">{{ t('images.staleHint') }}</p>

    <section class="docker-hero" aria-labelledby="hero-title">
      <div class="docker-hero-copy">
        <p class="hero-eyebrow">{{ t('images.heroEyebrow') }}</p>
        <h1 id="hero-title">{{ t('images.heroTitle') }} <span>{{ t('images.heroAccent') }}</span></h1>
        <p class="hero-description">{{ t('images.heroDescription') }}</p>
        <p class="hero-registry-label">{{ t('images.registryLabel') }}</p>
        <button class="registry-address" type="button" :title="t('common.copy')" @click="copyValue(registryHost, 'registry')">
          <Server :size="16" aria-hidden="true" />
          <code>{{ registryHost }}</code>
          <Check v-if="copiedKey === 'registry'" :size="17" aria-hidden="true" />
          <Copy v-else :size="17" aria-hidden="true" />
        </button>
        <p class="hero-registry-hint">{{ t('images.registryHint') }}</p>
      </div>
      <div class="hero-panel">
        <div class="hero-health" :data-online="online === null ? 'unknown' : String(online)">
          <span class="live-dot" aria-hidden="true" />
          <span>{{ healthLabel }}</span>
        </div>
        <ul class="hero-features">
          <li><Check :size="14" aria-hidden="true" />{{ t('images.heroFeatureRuntime') }}</li>
          <li><Check :size="14" aria-hidden="true" />{{ t('images.heroFeatureCatalog') }}</li>
          <li><Check :size="14" aria-hidden="true" />{{ t('images.heroFeatureTags') }}</li>
        </ul>
        <div class="hero-stats">
          <div class="hero-stat">
            <strong>{{ counts.all }}</strong>
            <span>{{ t('status.imageCount') }}</span>
          </div>
          <div class="hero-stat">
            <strong>{{ counts.docker }}</strong>
            <span>{{ t('status.dockerCount') }}</span>
          </div>
          <div class="hero-stat">
            <strong>{{ counts.k8s }}</strong>
            <span>{{ t('status.k8sCount') }}</span>
          </div>
        </div>
      </div>
    </section>

    <div class="main-grid">
      <section id="mirrors" class="mirror-section" tabindex="-1">
        <div class="mirror-controls">
          <div class="section-heading explore-heading">
            <div>
              <h1>{{ t('images.title') }}</h1>
              <p class="section-subtitle">{{ t('images.intro') }}</p>
            </div>
            <button class="refresh-button" type="button" :disabled="refreshing" @click="refresh">
              <RefreshCw :size="15" :class="{ spinning: refreshing }" aria-hidden="true" />
              {{ t('images.refresh') }}
            </button>
          </div>
          <div class="search-box">
            <Search :size="19" aria-hidden="true" />
            <input
              ref="searchInput"
              v-model="search"
              type="search"
              :placeholder="t('images.search')"
              :aria-label="t('images.search')"
              autocomplete="off"
            />
            <button v-if="search" class="icon-button clear-search" :aria-label="t('images.clear')" @click="resetFilters">
              <X :size="16" />
            </button>
          </div>
          <span class="sr-only" role="status">{{ t('images.results', { count: filteredEntries.length }) }}</span>
          <div class="category-tabs" role="group" :aria-label="t('images.title')">
            <button
              v-for="filter in categoryFilters"
              :key="filter"
              type="button"
              class="category-tab"
              :aria-pressed="category === filter"
              @click="category = filter"
            >
              {{ t(`images.categories.${filter}`) }}
              <span>{{ counts[filter] }}</span>
            </button>
          </div>
          <p v-if="updatedAt" class="catalog-updated">{{ t('images.updatedAt', { time: d(updatedAt, 'timestamp') }) }}</p>
        </div>

        <div v-if="groups.length" class="image-groups">
          <section v-for="group in groups" :key="group.category" class="image-group" :data-category="group.category">
            <div class="group-heading">
              <div class="group-title">
                <span class="group-icon"><component :is="categoryIcons[group.category]" :size="17" aria-hidden="true" /></span>
                <h2>{{ t(`images.categories.${group.category}`) }}</h2>
                <span class="group-count">{{ group.items.length }}</span>
              </div>
              <p>{{ t(`images.categoryDescriptions.${group.category}`) }}</p>
            </div>
            <div v-if="group.items.length" class="mirror-table-wrap">
              <table class="mirror-table image-table">
                <thead>
                  <tr>
                    <th scope="col">{{ t('images.columns.name') }}</th>
                    <th scope="col">{{ t('images.columns.category') }}</th>
                    <th scope="col">{{ t('images.columns.tags') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <template v-for="entry in group.items" :key="entry.name">
                    <tr :data-category="entry.category">
                      <td class="name-cell">
                        <div class="image-name-group">
                          <span class="image-mark" :data-category="entry.category">
                            <component :is="categoryIcons[entry.category]" :size="17" aria-hidden="true" />
                          </span>
                          <span class="image-name-text">
                            <span class="image-name-line">
                              <a class="image-name-button" :href="entry.hubUrl" target="_blank" rel="noopener noreferrer" :title="entry.name">
                                {{ entry.displayName }}
                                <ExternalLink :size="13" aria-hidden="true" />
                              </a>
                              <span v-if="entry.official" class="official-badge">{{ t('images.official') }}</span>
                            </span>
                            <span class="image-description">{{ description(entry) }}</span>
                          </span>
                        </div>
                      </td>
                      <td class="category-cell">
                        <span class="category-badge" :data-category="entry.category">{{ t(`images.categories.${entry.category}`) }}</span>
                      </td>
                      <td class="tags-cell">
                        <button
                          type="button"
                          class="tag-toggle"
                          :aria-expanded="expanded.has(entry.name)"
                          @click="toggleTags(entry)"
                        >
                          <span>{{ tagButtonLabel(entry) }}</span>
                          <ChevronDown :size="15" :class="{ rotated: expanded.has(entry.name) }" aria-hidden="true" />
                        </button>
                      </td>
                    </tr>
                    <tr v-if="expanded.has(entry.name)" class="tag-detail-row">
                      <td colspan="3">
                        <div class="tag-panel">
                          <p v-if="tagStates[entry.name]?.loading" class="tag-message" role="status">{{ t('images.loadingTags') }}</p>
                          <div v-else-if="tagStates[entry.name]?.error" class="tag-message">
                            <span>{{ t('images.tagsFailed') }}</span>
                            <button class="text-button" type="button" @click="loadTags(entry.name)">{{ t('images.retry') }}<ArrowRight :size="14" /></button>
                          </div>
                          <template v-else>
                            <template v-if="tagStates[entry.name]?.tags.length">
                              <div class="tag-chips">
                                <button
                                  v-for="tag in visibleTags(entry.name)"
                                  :key="tag"
                                  type="button"
                                  class="tag-chip"
                                  :title="pullCommand(entry.name, tag)"
                                  @click="copyValue(pullCommand(entry.name, tag), tagCopyKey(entry.name, tag))"
                                >
                                  <Check v-if="copiedKey === tagCopyKey(entry.name, tag)" :size="12" aria-hidden="true" />
                                  <span>{{ tag }}</span>
                                </button>
                                <button v-if="remainingTags(entry.name)" type="button" class="tag-chip more-tags" @click="showMoreTags(entry.name)">
                                  {{ t('images.moreTags', { count: remainingTags(entry.name) }) }}
                                </button>
                              </div>
                              <div class="tag-pull-row">
                                <span>{{ t('images.pull') }}</span>
                                <code>{{ pullCommand(entry.name) }}</code>
                                <button
                                  type="button"
                                  class="inline-copy"
                                  :aria-label="t('images.copyPull')"
                                  :title="t('images.copyPull')"
                                  @click="copyValue(pullCommand(entry.name), `pull:${entry.name}`)"
                                >
                                  <Check v-if="copiedKey === `pull:${entry.name}`" :size="15" aria-hidden="true" />
                                  <Copy v-else :size="15" aria-hidden="true" />
                                </button>
                              </div>
                            </template>
                            <p v-else class="tag-message">{{ t('images.tagsEmpty') }}</p>
                            <details v-if="tagStates[entry.name]?.readme" class="tag-readme">
                              <summary><FileText :size="15" aria-hidden="true" />{{ t('images.readme') }}</summary>
                              <MarkdownContent :source="tagStates[entry.name]?.readme" />
                            </details>
                            <div v-if="tagStates[entry.name]?.files.length" class="tag-files">
                              <h3>{{ t('images.files') }}</h3>
                              <a v-for="file in tagStates[entry.name]?.files" :key="file.id" :href="fileUrl(entry.name, file.id)">
                                <Download :size="15" aria-hidden="true" />
                                <span>{{ file.originalName }}</span>
                                <small>{{ fileSize(file.sizeBytes) }}</small>
                              </a>
                            </div>
                          </template>
                        </div>
                      </td>
                    </tr>
                  </template>
                </tbody>
              </table>
            </div>
            <p v-else class="group-empty">{{ t('images.empty') }}</p>
          </section>
          <p class="catalog-legend">{{ t('images.legend') }}</p>
        </div>

        <div v-if="showEmpty" class="empty-state">
          <Search :size="30" :stroke-width="1.3" aria-hidden="true" />
          <h3>{{ hasFilters ? t('images.emptySearch') : t('images.empty') }}</h3>
          <p>{{ hasFilters ? t('images.emptySearchHint') : t('images.emptyHint') }}</p>
          <button v-if="hasFilters" class="text-button" @click="resetFilters">{{ t('images.reset') }}<ArrowRight :size="15" /></button>
          <button v-else class="text-button" @click="refresh">{{ t('images.refresh') }}<RefreshCw :size="14" /></button>
        </div>
      </section>

      <aside class="sidebar">
        <section class="side-section announcements">
          <div class="side-heading">
            <h2>{{ t('announcements.sidebarTitle') }}</h2>
            <a class="sidebar-more" href="/announcements" :aria-label="t('announcements.more')">{{ t('announcements.moreLabel') }}</a>
          </div>
          <a v-for="item in previewAnnouncements" :key="item.id" class="news-item" :href="announcementUrl(item.id)" :title="item.title">
            <time :datetime="item.date">{{ announcementDate(item.date) }}</time>
            <span class="news-title">{{ item.title }}</span>
          </a>
          <p v-if="announcementsLoading" class="sidebar-empty" role="status">{{ t('common.loading') }}</p>
          <p v-else-if="announcementsFailed && !announcements.length" class="sidebar-empty">{{ t('announcements.loadFailed') }}</p>
          <p v-else-if="!announcements.length" class="sidebar-empty">{{ t('announcements.empty') }}</p>
        </section>

        <section class="side-section quick-start">
          <div class="side-heading"><h2>{{ t('images.registryLabel') }}</h2></div>
          <p>{{ t('images.registryHint') }}</p>
          <pre class="config-snippet"><code>{{ daemonConfig }}</code></pre>
          <button class="config-copy" type="button" @click="copyValue(daemonConfig, 'config')">
            <Check v-if="copiedKey === 'config'" :size="15" aria-hidden="true" />
            <Copy v-else :size="15" aria-hidden="true" />
            {{ copiedKey === 'config' ? t('common.copied') : t('common.copy') }}
          </button>
        </section>

        <section class="side-section useful-links">
          <div class="side-heading"><h2>{{ t('images.linksTitle') }}</h2></div>
          <a :href="mainMirrorSite" target="_blank" rel="noopener noreferrer">{{ t('images.linkMain') }}</a>
          <a href="https://www.itouc.cn/news/" target="_blank" rel="noopener noreferrer">{{ t('images.linkNews') }}</a>
          <a href="https://git.itouc.cn/ITStudio_OUC/MirrorITS-Docker/issues" target="_blank" rel="noopener noreferrer">{{ t('images.linkFeedback') }}</a>
          <a href="https://docs.docker.com/" target="_blank" rel="noopener noreferrer">{{ t('images.linkDocker') }}</a>
        </section>
      </aside>
    </div>
  </div>
</template>
