<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { announcementAnchor, announcementUrl, useAnnouncements } from '../announcements'
import MarkdownContent from './MarkdownContent.vue'

const { t, d } = useI18n()
const { items, loading, failed, load } = useAnnouncements()

function announcementDate(date: string) {
  const value = new Date(date)
  return Number.isNaN(value.getTime()) ? date : d(value, 'article')
}

async function locateArticle() {
  await nextTick()
  let anchor: string
  try {
    anchor = decodeURIComponent(window.location.hash.slice(1))
  } catch {
    return
  }
  if (!items.value.some(item => announcementAnchor(item.id) === anchor)) return
  const target = document.getElementById(anchor)
  target?.scrollIntoView({ block: 'start', behavior: 'instant' })
  target?.focus({ preventScroll: true })
}

async function init() {
  await load()
  await locateArticle()
}

onMounted(() => {
  void init()
  window.addEventListener('hashchange', locateArticle)
})
onBeforeUnmount(() => window.removeEventListener('hashchange', locateArticle))
</script>

<template>
  <section id="announcements" class="announcements-page" tabindex="-1" :aria-busy="loading">
    <h1>{{ t('announcements.title') }}</h1>
    <p class="announcements-intro">{{ t('announcements.intro') }}</p>

    <p v-if="loading" role="status">{{ t('announcements.loading') }}</p>
    <div v-else-if="failed && !items.length" class="announcement-error" role="alert">
      <p>{{ t('announcements.loadFailed') }}</p>
      <button type="button" @click="load(true)">{{ t('announcements.retry') }}</button>
    </div>
    <p v-else-if="!items.length">{{ t('announcements.empty') }}</p>
    <p v-else-if="failed" class="data-notice" role="status">{{ t('announcements.loadFailed') }}</p>

    <article
      v-for="item in items"
      :id="announcementAnchor(item.id)"
      :key="item.id"
      class="announcement"
      tabindex="-1"
      :aria-labelledby="`${announcementAnchor(item.id)}-title`"
    >
      <h2 :id="`${announcementAnchor(item.id)}-title`">
        <a :href="announcementUrl(item.id)">{{ item.title }}</a>
      </h2>
      <div class="announcement-meta">
        <time :datetime="item.date">{{ announcementDate(item.date) }}</time>
        <span v-if="item.pinned">{{ t('announcements.pinned') }}</span>
      </div>
      <MarkdownContent :source="item.body" />
    </article>
  </section>
</template>

<style scoped>
.announcements-page { max-width: 980px; min-height: 45vh; padding: 32px 0 80px; }
h1 { margin: 0 0 14px; color: var(--ink); font-size: 36px; font-weight: 600; line-height: 1.3; }
.announcements-intro { margin: 0 0 38px; color: var(--ink-2); font-size: 15px; line-height: 1.8; }
.announcement { margin: 0 0 48px; scroll-margin-top: 24px; overflow-wrap: anywhere; }
.announcement:last-child { margin-bottom: 0; }
h2 { margin: 0 0 10px; font-size: 26px; font-weight: 600; line-height: 1.5; }
h2 a { color: var(--blue); }
h2 a:hover { text-decoration: underline; text-underline-offset: 5px; }
.announcement-meta { display: flex; align-items: center; gap: 16px; margin-bottom: 22px; color: var(--muted); font-size: 14px; }
.announcement-meta span { color: var(--blue); }
.announcement :deep(.markdown-content) { font-size: 16px; line-height: 1.9; }
.announcement-error button { padding: 8px 16px; border: 1px solid var(--line); border-radius: 4px; color: var(--blue); }
:root[data-theme='dark'] h1 { color: #fff; }
@media (max-width: 640px) {
  .announcements-page { padding: 16px 0 48px; }
  h1 { margin-bottom: 10px; font-size: 28px; }
  .announcements-intro { margin-bottom: 28px; }
  h2 { font-size: 22px; }
  .announcement { margin-bottom: 36px; }
  .announcement-meta { margin-bottom: 16px; }
}
</style>
