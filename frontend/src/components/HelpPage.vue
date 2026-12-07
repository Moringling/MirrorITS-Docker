<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { FileText } from 'lucide-vue-next'
import { api, type SitePage } from '../api'
import MarkdownContent from './MarkdownContent.vue'

const { t, d } = useI18n()
const page = ref<SitePage | null>(null)
const loading = ref(true)
const failed = ref(false)
const content = computed(() => page.value?.content || '')
const updatedAt = computed(() => {
  if (!page.value?.updatedAt) return ''
  const date = new Date(page.value.updatedAt)
  return Number.isNaN(date.getTime()) ? page.value.updatedAt : d(date, 'timestamp')
})

async function load() {
  loading.value = true
  failed.value = false
  try {
    page.value = await api<SitePage>('/pages/help')
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void load()
})
</script>

<template>
  <section id="help" class="help-page" tabindex="-1" :aria-busy="loading">
    <h1>{{ t('help.title') }}</h1>
    <p v-if="loading" class="help-message" role="status">{{ t('help.loading') }}</p>
    <div v-else-if="failed" class="help-error" role="alert">
      <p>{{ t('help.loadFailed') }}</p>
      <button type="button" @click="load">{{ t('help.retry') }}</button>
    </div>
    <template v-else-if="content">
      <article class="help-content"><MarkdownContent :source="content" /></article>
      <p v-if="updatedAt" class="help-updated">{{ t('help.updatedAt', { time: updatedAt }) }}</p>
    </template>
    <div v-else class="help-empty">
      <FileText :size="30" :stroke-width="1.3" aria-hidden="true" />
      <p>{{ t('help.empty') }}</p>
    </div>
  </section>
</template>

<style scoped>
.help-page { max-width: 980px; min-height: 45vh; padding: 32px 0 80px; }
h1 { margin: 0 0 30px; color: var(--ink); font-size: 36px; font-weight: 600; line-height: 1.3; }
.help-message { color: var(--ink-2); font-size: 14px; }
.help-error p { margin: 0 0 14px; color: var(--red); }
.help-error button { padding: 8px 14px; border: 1px solid var(--line); border-radius: 4px; color: var(--blue); }
.help-error button:hover { background: var(--blue-soft); }
.help-content { overflow-wrap: anywhere; }
.help-content :deep(.markdown-content) { font-size: 15px; line-height: 1.9; }
.help-updated { margin: 28px 0 0; padding-top: 14px; border-top: 1px solid var(--line); color: var(--ink-2); font-size: 12px; }
.help-empty { display: flex; flex-direction: column; align-items: center; justify-content: center; min-height: 260px; border: 1px dashed var(--line); color: var(--ink-2); text-align: center; }
.help-empty p { margin: 12px 0 0; font-size: 14px; }
:root[data-theme='dark'] h1 { color: #fff; }
@media (max-width: 640px) {
  .help-page { padding: 16px 0 48px; }
  h1 { margin-bottom: 24px; font-size: 28px; }
}
</style>
