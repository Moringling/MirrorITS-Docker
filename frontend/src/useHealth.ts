import { onBeforeUnmount, onMounted, ref } from 'vue'
import { checkHealth } from './api'

export function useHealth(pollMs = 30000) {
  const online = ref<boolean | null>(null)
  const latency = ref<number | null>(null)
  const lastChecked = ref<number | null>(null)
  const checking = ref(false)
  let running = true
  let timer: ReturnType<typeof setInterval> | undefined

  async function check() {
    if (checking.value) return
    checking.value = true
    try {
      latency.value = await checkHealth()
      online.value = true
    } catch {
      online.value = false
      latency.value = null
    } finally {
      if (running) {
        checking.value = false
        lastChecked.value = Date.now()
      }
    }
  }

  onMounted(() => {
    void check()
    timer = setInterval(() => {
      if (!document.hidden) void check()
    }, pollMs)
  })
  onBeforeUnmount(() => {
    running = false
    if (timer) clearInterval(timer)
  })

  return { online, latency, lastChecked, checking, check }
}
