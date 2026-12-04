import { ref } from 'vue'
import { api, type Announcement, type AnnouncementsResponse } from './api'

const items = ref<Announcement[]>([])
const loading = ref(false)
const failed = ref(false)
let loaded = false
let pending: Promise<void> | null = null

async function load(force = false) {
  if (pending) return pending
  if (loaded && !force) return
  loading.value = true
  failed.value = false
  pending = (async () => {
    try {
      const data = await api<AnnouncementsResponse>('/announcements')
      items.value = [...data.announcements].sort((a, b) => {
        if (a.pinned !== b.pinned) return a.pinned ? -1 : 1
        const at = new Date(a.date).getTime() || 0
        const bt = new Date(b.date).getTime() || 0
        if (at !== bt) return bt - at
        return b.id - a.id
      })
      loaded = true
    } catch {
      failed.value = true
    } finally {
      loading.value = false
      pending = null
    }
  })()
  return pending
}

export function useAnnouncements() {
  return { items, loading, failed, load }
}

export const announcementAnchor = (id: number | string) => `announcement-${id}`
export const announcementUrl = (id: number | string) => `/announcements#${encodeURIComponent(announcementAnchor(id))}`
