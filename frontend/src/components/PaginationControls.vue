<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{
  page: number
  totalPages: number
  total: number
}>()
const emit = defineEmits<{ change: [page: number] }>()
const { t } = useI18n()
</script>

<template>
  <nav class="image-pagination" :aria-label="t('images.pagination.label')">
    <span class="pagination-summary">{{ t('images.pagination.summary', { total }) }}</span>
    <div v-if="totalPages > 1" class="pagination-controls">
      <span aria-live="polite">{{ t('images.pagination.position', { page, pages: totalPages }) }}</span>
      <button type="button" :disabled="page <= 1" @click="emit('change', page - 1)">{{ t('images.pagination.previous') }}</button>
      <button type="button" :disabled="page >= totalPages" @click="emit('change', page + 1)">{{ t('images.pagination.next') }}</button>
    </div>
  </nav>
</template>
