<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Check, Copy, Download, FileText } from 'lucide-vue-next'
import type { ImageEntry } from '../images'
import type { ImageTagState } from '../imageDetail'
import { TAG_PAGE, fileSize, fileUrl, pullCommand, tagCopyKey } from '../imageDetail'
import { copyText } from '../copy-text'
import MarkdownContent from './MarkdownContent.vue'

const props = defineProps<{
  entry: ImageEntry
  state?: ImageTagState
}>()
const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()
const copiedKey = ref('')
const tagLimit = ref(TAG_PAGE)

const visibleTags = computed(() => (props.state?.tags || []).slice(0, tagLimit.value))
const remainingTags = computed(() => Math.max(0, (props.state?.tags.length || 0) - tagLimit.value))

function showMoreTags() {
  tagLimit.value += TAG_PAGE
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
</script>

<template>
  <div class="tag-panel">
    <p v-if="!state || state.loading" class="tag-message" role="status">{{ t('images.loadingTags') }}</p>
    <div v-else-if="state.error" class="tag-message">
      <span>{{ t('images.tagsFailed') }}</span>
      <button class="text-button" type="button" @click="emit('retry')">{{ t('images.retry') }}<ArrowRight :size="14" /></button>
    </div>
    <template v-else>
      <template v-if="state.tags.length">
        <div class="tag-chips">
          <button
            v-for="tag in visibleTags"
            :key="tag"
            type="button"
            class="tag-chip"
            :title="pullCommand(entry.name, tag)"
            @click="copyValue(pullCommand(entry.name, tag), tagCopyKey(entry.name, tag))"
          >
            <Check v-if="copiedKey === tagCopyKey(entry.name, tag)" :size="12" aria-hidden="true" />
            <span>{{ tag }}</span>
          </button>
          <button v-if="remainingTags" type="button" class="tag-chip more-tags" @click="showMoreTags">
            {{ t('images.moreTags', { count: remainingTags }) }}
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
      <details v-if="state.readme" class="tag-readme">
        <summary><FileText :size="15" aria-hidden="true" />{{ t('images.readme') }}</summary>
        <MarkdownContent :source="state.readme" />
      </details>
      <div v-if="state.files.length" class="tag-files">
        <h3>{{ t('images.files') }}</h3>
        <a v-for="file in state.files" :key="file.id" :href="fileUrl(entry.name, file.id)">
          <Download :size="15" aria-hidden="true" />
          <span>{{ file.originalName }}</span>
          <small>{{ fileSize(file.sizeBytes) }}</small>
        </a>
      </div>
    </template>
  </div>
</template>
