import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { api, registryHost, type RepositoriesResponse, type RepositoryItem } from './api'
import { toImageEntry } from './images'

function legacyItems(data: RepositoriesResponse): RepositoryItem[] {
  if (data.items?.length) return data.items
  const details = new Map((data.details || []).map(item => [item.name, item]))
  return (data.repositories || []).map((name) => {
    const detail = details.get(name)
    return {
      id: `docker~${name}`,
      source: 'docker',
      sourceName: 'Docker Hub',
      host: registryHost,
      name,
      pullName: name,
      description: detail?.description || '',
      category: 'docker',
      website: detail?.website || '',
      visible: detail?.visible ?? true,
      hasReadme: detail?.hasReadme ?? false,
    }
  })
}

export function useCatalog(autoRefreshMs = 0) {
  const items = ref<RepositoryItem[]>([])
  const loading = ref(true)
  const refreshing = ref(false)
  const failed = ref(false)
  const updatedAt = ref<number | null>(null)
  const entries = computed(() => items.value.flatMap((item) => {
    if (!item.visible) return []
    return [toImageEntry(item)]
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
      items.value = legacyItems(data)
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

  return { items, entries, loading, refreshing, failed, updatedAt, refresh }
}
