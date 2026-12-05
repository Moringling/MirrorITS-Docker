import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { api, type RepositoriesResponse, type RepositoryDetailSummary } from './api'
import { toImageEntry, type ImageCategory } from './images'

const categories = new Set<ImageCategory>(['docker', 'k8s', 'other'])

export function useCatalog(autoRefreshMs = 0) {
  const names = ref<string[]>([])
  const details = ref<Record<string, RepositoryDetailSummary>>({})
  const loading = ref(true)
  const refreshing = ref(false)
  const failed = ref(false)
  const updatedAt = ref<number | null>(null)
  const entries = computed(() => names.value.flatMap((name) => {
    const detail = details.value[name]
    if (detail && !detail.visible) return []
    const entry = toImageEntry(name)
    if (!detail) return [entry]
    return [{
      ...entry,
      category: categories.has(detail.category as ImageCategory) ? detail.category as ImageCategory : entry.category,
      customDescription: detail.description || undefined,
      hubUrl: detail.website || entry.hubUrl,
    }]
  }))
  let controller: AbortController | undefined
  let timer: ReturnType<typeof setInterval> | undefined
  let sequence = 0

  async function refresh() {
    const request = ++sequence
    controller?.abort()
    controller = new AbortController()
    refreshing.value = true
    try {
      const data = await api<RepositoriesResponse>('/repositories', { signal: controller.signal })
      if (request !== sequence) return
      names.value = [...data.repositories].sort((a, b) => a.localeCompare(b))
      details.value = Object.fromEntries((data.details || []).map(item => [item.name, item]))
      failed.value = false
      updatedAt.value = Date.now()
    } catch (error) {
      if ((error as Error).name === 'AbortError' || request !== sequence) return
      failed.value = true
    } finally {
      if (request === sequence) {
        loading.value = false
        refreshing.value = false
      }
    }
  }

  onMounted(() => {
    void refresh()
    if (autoRefreshMs > 0) {
      timer = setInterval(() => {
        if (!document.hidden) void refresh()
      }, autoRefreshMs)
    }
  })
  onBeforeUnmount(() => {
    sequence++
    controller?.abort()
    if (timer) clearInterval(timer)
  })

  return { names, details, entries, loading, refreshing, failed, updatedAt, refresh }
}
