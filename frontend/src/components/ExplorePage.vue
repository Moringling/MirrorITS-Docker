<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowRight, Check, ChevronDown, Container, Copy, Download, ExternalLink,
  FileText, RefreshCw, Search, X,
} from 'lucide-vue-next'
import { api, mainMirrorSite, registryHost, repositoryPath, type RepositoryFile, type TagsResponse } from '../api'
import { announcementUrl, useAnnouncements } from '../announcements'
import { copyText } from '../copy-text'
import { type ImageEntry } from '../images'
import MarkdownContent from './MarkdownContent.vue'
import { useCatalog } from '../useCatalog'

const { t, d } = useI18n()
const { entries, loading, refreshing, failed, updatedAt, refresh } = useCatalog()
const {
  items: announcements,
  loading: announcementsLoading,
  failed: announcementsFailed,
  load: loadAnnouncements,
} = useAnnouncements()
const search = ref('')
const searchInput = ref<HTMLInputElement>()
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
const previewAnnouncements = computed(() => announcements.value.slice(0, 3))

const filteredEntries = computed(() => {
  const query = search.value.trim().toLowerCase()
  return entries.value.filter((entry) => {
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

const hasFilters = computed(() => Boolean(search.value.trim()))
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

    <div class="main-grid">
      <section id="mirrors" class="mirror-section" tabindex="-1">
        <div class="mirror-controls">
          <div class="section-heading explore-heading">
            <div>
              <h1>{{ t('images.title') }}</h1>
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
          <p v-if="updatedAt" class="catalog-updated">{{ t('images.updatedAt', { time: d(updatedAt, 'timestamp') }) }}</p>
        </div>

        <div v-if="filteredEntries.length" class="mirror-table-wrap">
          <table class="mirror-table image-table">
            <thead>
              <tr>
                <th scope="col">{{ t('images.columns.name') }}</th>
                <th scope="col">{{ t('images.columns.tags') }}</th>
              </tr>
            </thead>
            <tbody>
              <template v-for="entry in filteredEntries" :key="entry.name">
                <tr>
                      <td class="name-cell">
                        <div class="image-name-group">
                          <span class="image-mark">
                            <Container :size="17" aria-hidden="true" />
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
                      <td colspan="2">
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
