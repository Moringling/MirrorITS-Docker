<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowRight, ChevronDown, Container, ExternalLink, LayoutGrid, List,
  RefreshCw, Search, X,
} from 'lucide-vue-next'
import { api, mainMirrorSite, repositoryPath, type TagsResponse } from '../api'
import { announcementUrl, useAnnouncements } from '../announcements'
import type { ImageTagState } from '../imageDetail'
import { type ImageEntry } from '../images'
import { readPreference, savePreference } from '../locales'
import ImageInfoPanel from './ImageInfoPanel.vue'
import PaginationControls from './PaginationControls.vue'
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
const tagStates = reactive<Record<string, ImageTagState>>({})

type ViewMode = 'list' | 'cards'
const storedView = readPreference('mirrorits.imageView')
const viewMode = ref<ViewMode>(storedView === 'cards' ? 'cards' : 'list')
const page = ref(1)
const pageSize = computed(() => viewMode.value === 'cards' ? 12 : 20)
const previewAnnouncements = computed(() => announcements.value.slice(0, 3))

const filteredEntries = computed(() => {
  const query = search.value.trim().toLowerCase()
  return entries.value.filter((entry) => {
    if (!query) return true
    return [
      entry.name,
      entry.sourceName,
      entry.host,
      entry.shortName,
      description(entry),
      ...(tagStates[entry.id]?.tags || []),
      tagStates[entry.id]?.readme || '',
      ...(tagStates[entry.id]?.files || []).map(file => file.originalName),
    ].join(' ').toLowerCase().includes(query)
  })
})

const hasFilters = computed(() => Boolean(search.value.trim()))
const showEmpty = computed(() => !loading.value && filteredEntries.value.length === 0)
const totalPages = computed(() => Math.max(1, Math.ceil(filteredEntries.value.length / pageSize.value)))
const pagedEntries = computed(() => filteredEntries.value.slice((page.value - 1) * pageSize.value, page.value * pageSize.value))

watch(search, () => {
  page.value = 1
})
watch([() => filteredEntries.value.length, pageSize], () => {
  if (page.value > totalPages.value) page.value = totalPages.value
})

function description(entry: ImageEntry) {
  return entry.customDescription || t(`images.descriptions.${entry.descriptionKey}`)
}

function tagButtonLabel(entry: ImageEntry) {
  const state = tagStates[entry.id]
  if (!state) return t('images.loadTags')
  if (state.loading) return t('images.loadingTags')
  if (state.error) return t('images.retry')
  if (!state.tags.length && (state.readme || state.files.length)) return t('images.details')
  if (!state.tags.length) return t('images.tagsEmpty')
  return t('images.tagCount', { count: state.tags.length })
}

async function loadTags(id: string) {
  const previous = tagStates[id]
  tagStates[id] = {
    loading: true,
    error: false,
    tags: previous?.tags || [],
    readme: previous?.readme || '',
    files: previous?.files || [],
  }
  try {
    const data = await api<TagsResponse>(`/repositories/${repositoryPath(id)}`)
    tagStates[id] = {
      loading: false,
      error: false,
      tags: [...(data.tags || [])].sort((a, b) => a.localeCompare(b, undefined, { numeric: true, sensitivity: 'base' })),
      readme: data.metadata?.readme || '',
      files: data.files || [],
    }
  } catch {
    tagStates[id] = { loading: false, error: true, tags: [], readme: '', files: [] }
  }
}

function toggleTags(entry: ImageEntry) {
  if (expanded.has(entry.id)) {
    expanded.delete(entry.id)
    return
  }
  expanded.add(entry.id)
  if (!tagStates[entry.id] || tagStates[entry.id].error) void loadTags(entry.id)
}

function resetFilters() {
  search.value = ''
  searchInput.value?.focus()
}

function changePage(value: number) {
  page.value = Math.min(Math.max(1, value), totalPages.value)
  document.getElementById('mirrors')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

function changeView(value: ViewMode) {
  if (viewMode.value === value) return
  viewMode.value = value
  page.value = 1
  savePreference('mirrorits.imageView', value)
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
          <div class="catalog-toolbar">
            <p v-if="updatedAt" class="catalog-updated">{{ t('images.updatedAt', { time: d(updatedAt, 'timestamp') }) }}</p>
            <div class="view-switch" role="group" :aria-label="t('images.view.label')">
              <button type="button" :aria-pressed="viewMode === 'list'" @click="changeView('list')">
                <List :size="15" aria-hidden="true" />{{ t('images.view.list') }}
              </button>
              <button type="button" :aria-pressed="viewMode === 'cards'" @click="changeView('cards')">
                <LayoutGrid :size="15" aria-hidden="true" />{{ t('images.view.cards') }}
              </button>
            </div>
          </div>
        </div>

        <div v-if="filteredEntries.length" class="image-results">
        <div v-if="pagedEntries.length && viewMode === 'list'" class="mirror-table-wrap">
          <table class="mirror-table image-table">
            <thead>
              <tr>
                <th scope="col">{{ t('images.columns.name') }}</th>
                <th scope="col">{{ t('images.columns.tags') }}</th>
              </tr>
            </thead>
            <tbody>
              <template v-for="entry in pagedEntries" :key="entry.id">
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
                              <span v-if="entry.source !== 'docker'" class="source-badge" :title="entry.host">{{ entry.sourceName }}</span>
                            </span>
                            <span class="image-description">{{ description(entry) }}</span>
                          </span>
                        </div>
                      </td>
                      <td class="tags-cell">
                        <button
                          type="button"
                          class="tag-toggle"
                          :aria-expanded="expanded.has(entry.id)"
                          @click="toggleTags(entry)"
                        >
                          <span>{{ tagButtonLabel(entry) }}</span>
                          <ChevronDown :size="15" :class="{ rotated: expanded.has(entry.id) }" aria-hidden="true" />
                        </button>
                      </td>
                    </tr>
                    <tr v-if="expanded.has(entry.id)" class="tag-detail-row">
                      <td colspan="2">
                        <ImageInfoPanel :entry="entry" :state="tagStates[entry.id]" @retry="loadTags(entry.id)" />
                      </td>
                    </tr>
              </template>
            </tbody>
          </table>
        </div>

        <div v-if="pagedEntries.length && viewMode === 'cards'" class="image-card-grid">
          <article v-for="entry in pagedEntries" :key="entry.id" class="image-card">
            <header class="image-card-head">
              <span class="image-mark"><Container :size="17" aria-hidden="true" /></span>
              <span class="image-name-line">
                <a class="image-name-button" :href="entry.hubUrl" target="_blank" rel="noopener noreferrer" :title="entry.name">
                  {{ entry.displayName }}
                  <ExternalLink :size="13" aria-hidden="true" />
                </a>
                <span v-if="entry.official" class="official-badge">{{ t('images.official') }}</span>
                <span v-if="entry.source !== 'docker'" class="source-badge" :title="entry.host">{{ entry.sourceName }}</span>
              </span>
            </header>
            <p class="image-card-description">{{ description(entry) }}</p>
            <div class="image-card-footer">
              <button
                type="button"
                class="tag-toggle"
                :aria-expanded="expanded.has(entry.id)"
                @click="toggleTags(entry)"
              >
                <span>{{ tagButtonLabel(entry) }}</span>
                <ChevronDown :size="15" :class="{ rotated: expanded.has(entry.id) }" aria-hidden="true" />
              </button>
            </div>
            <div v-if="expanded.has(entry.id)" class="image-card-details">
              <ImageInfoPanel :entry="entry" :state="tagStates[entry.id]" @retry="loadTags(entry.id)" />
            </div>
          </article>
        </div>

        <PaginationControls
          :page="page"
          :total-pages="totalPages"
          :total="filteredEntries.length"
          @change="changePage"
        />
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
