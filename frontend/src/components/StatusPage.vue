<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Activity, Boxes, Container, Package, RefreshCw, Server,
} from 'lucide-vue-next'
import { categoryOrder, type ImageCategory } from '../images'
import { useCatalog } from '../useCatalog'
import { useHealth } from '../useHealth'

const { t, d, n } = useI18n()
const { entries, loading, refreshing, failed, updatedAt, refresh } = useCatalog(30000)
const { online, latency, lastChecked, checking, check } = useHealth(30000)

const counts = computed<Record<ImageCategory, number>>(() => ({
  docker: entries.value.filter(entry => entry.category === 'docker').length,
  k8s: entries.value.filter(entry => entry.category === 'k8s').length,
  other: entries.value.filter(entry => entry.category === 'other').length,
}))

const catalogState = computed<boolean | null>(() => {
  if (loading.value || (!updatedAt.value && !failed.value)) return null
  return !failed.value
})
const overallState = computed<'good' | 'bad' | 'unknown'>(() => {
  if (online.value === false || failed.value) return 'bad'
  if (online.value === true && !failed.value) return 'good'
  return 'unknown'
})
const busy = computed(() => checking.value || refreshing.value)
const currentTime = computed(() => d(lastChecked.value || updatedAt.value || Date.now(), 'timestamp'))
const latencyText = computed(() => latency.value === null ? t('status.valueUnavailable') : t('status.milliseconds', { value: latency.value }))

const categoryRows = computed(() => {
  const total = entries.value.length
  return categoryOrder.map(category => ({
    category,
    count: counts.value[category],
    share: total > 0 ? counts.value[category] / total : 0,
  }))
})

const categoryIcons = { docker: Container, k8s: Boxes, other: Package }

function stateLabel(value: boolean | null) {
  if (value === null) return t('status.unknown')
  return t(value ? 'status.online' : 'status.offline')
}
function stateName(value: boolean | null) {
  if (value === null) return 'unknown'
  return value ? 'online' : 'offline'
}
function refreshAll() {
  void check()
  void refresh()
}
</script>

<template>
  <section id="site-status" class="status-page" tabindex="-1">
    <div class="section-heading status-heading">
      <div>
        <h1>{{ t('status.title') }}</h1>
        <p class="section-subtitle">{{ t('status.intro') }}</p>
      </div>
      <button class="refresh-button" type="button" :disabled="busy" @click="refreshAll">
        <RefreshCw :size="15" :class="{ spinning: busy }" aria-hidden="true" />
        {{ t('status.refresh') }}
      </button>
    </div>

    <div class="status-summary" :data-state="overallState">
      <span class="status-summary-icon"><Activity :size="22" aria-hidden="true" /></span>
      <div>
        <strong>{{ overallState === 'good' ? t('status.allOperational') : overallState === 'bad' ? t('status.degraded') : t('status.checkingState') }}</strong>
        <span>{{ t('status.updatedAt', { time: currentTime }) }}</span>
      </div>
    </div>

    <div class="status-cards">
      <article class="status-card" :data-state="stateName(online)">
        <span class="status-card-icon"><Server :size="19" aria-hidden="true" /></span>
        <div>
          <h2>{{ t('status.serviceApi') }}</h2>
          <p>{{ t('status.serviceApiDescription') }}</p>
          <span class="status-pill" :data-state="stateName(online)">{{ stateLabel(online) }}</span>
        </div>
      </article>
      <article class="status-card" :data-state="stateName(catalogState)">
        <span class="status-card-icon"><Activity :size="19" aria-hidden="true" /></span>
        <div>
          <h2>{{ t('status.serviceRegistry') }}</h2>
          <p>{{ t('status.serviceRegistryDescription') }}</p>
          <span class="status-pill" :data-state="stateName(catalogState)">{{ stateLabel(catalogState) }}</span>
        </div>
      </article>
      <article class="status-card count-card">
        <span class="status-card-icon"><Container :size="19" aria-hidden="true" /></span>
        <div>
          <h2>{{ t('status.imageCount') }}</h2>
          <p>{{ t('images.total', { count: entries.length }) }}</p>
          <strong class="status-count">{{ entries.length }}</strong>
        </div>
      </article>
      <article class="status-card count-card">
        <span class="status-card-icon"><Boxes :size="19" aria-hidden="true" /></span>
        <div>
          <h2>{{ t('status.k8sCount') }}</h2>
          <p>{{ t('images.categories.k8s') }}</p>
          <strong class="status-count">{{ counts.k8s }}</strong>
        </div>
      </article>
    </div>

    <div class="status-grid">
      <section class="status-section" aria-labelledby="status-services">
        <div class="side-heading status-section-heading"><h2 id="status-services">{{ t('status.services') }}</h2></div>
        <table class="status-table">
          <thead>
            <tr>
              <th scope="col">{{ t('status.service') }}</th>
              <th scope="col">{{ t('status.serviceStatus') }}</th>
              <th scope="col">{{ t('status.latency') }}</th>
              <th scope="col">{{ t('status.lastChecked') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td>
                <div class="service-name"><Server :size="16" aria-hidden="true" /><span>{{ t('status.serviceApi') }}</span></div>
                <small>{{ t('status.serviceApiDescription') }}</small>
              </td>
              <td><span class="status-pill" :data-state="stateName(online)">{{ stateLabel(online) }}</span></td>
              <td class="status-number">{{ latencyText }}</td>
              <td class="status-number">{{ currentTime }}</td>
            </tr>
            <tr>
              <td>
                <div class="service-name"><Activity :size="16" aria-hidden="true" /><span>{{ t('status.serviceCatalog') }}</span></div>
                <small>{{ t('status.serviceRegistryDescription') }}</small>
              </td>
              <td><span class="status-pill" :data-state="stateName(catalogState)">{{ stateLabel(catalogState) }}</span></td>
              <td class="status-number">{{ t('status.valueUnavailable') }}</td>
              <td class="status-number">{{ updatedAt ? d(updatedAt, 'timestamp') : t('status.valueUnavailable') }}</td>
            </tr>
          </tbody>
        </table>
        <p v-if="failed" class="status-alert" role="alert">{{ t('status.loadFailed') }}</p>
      </section>

      <section class="status-section" aria-labelledby="status-categories">
        <div class="side-heading status-section-heading"><h2 id="status-categories">{{ t('status.categories') }}</h2></div>
        <table class="status-table category-status-table">
          <thead>
            <tr>
              <th scope="col">{{ t('status.category') }}</th>
              <th scope="col">{{ t('status.count') }}</th>
              <th scope="col">{{ t('status.share') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in categoryRows" :key="row.category">
              <td>
                <div class="service-name">
                  <component :is="categoryIcons[row.category]" :size="16" aria-hidden="true" />
                  <span>{{ t(`images.categories.${row.category}`) }}</span>
                </div>
              </td>
              <td class="status-number">{{ row.count }}</td>
              <td>
                <div class="share-bar" :aria-label="`${t(`images.categories.${row.category}`)}: ${n(row.share, 'percent')}`">
                  <span :style="{ width: `${row.share * 100}%` }" />
                  <em>{{ n(row.share, 'percent') }}</em>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </section>
    </div>

    <section class="status-section status-notes" aria-labelledby="status-notes">
      <div class="side-heading status-section-heading"><h2 id="status-notes">{{ t('status.notes') }}</h2></div>
      <p>{{ t('status.noteBody') }}</p>
    </section>
  </section>
</template>
