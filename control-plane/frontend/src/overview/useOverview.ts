import { t, useNotice } from '@/i18n'
import { computed, onUnmounted, reactive, ref, shallowRef, watch, type Ref } from 'vue'
import { api, message } from '@/lib/api'
import type { Live, Range, Stats } from './model'

// Keep only the selection when navigating to a detail list and back.
const selection = reactive({ range:'7d' as Range, start:'', end:'' })
const auto = ref(true)

function source<T>(path: Ref<string>, interval: number) {
  const data = shallowRef<T>()
  const error = useNotice(), loading = ref(false)
  let request: AbortController | undefined
  let timer: number | undefined, due = 0
  function schedule() {
    clearTimeout(timer)
    if (auto.value && !document.hidden && !loading.value && path.value) {
      timer = window.setTimeout(refresh, Math.max(0, due-Date.now()))
    }
  }
  async function refresh() {
    if (!path.value || loading.value) return
    clearTimeout(timer)
    loading.value = true
    const controller = request = new AbortController()
    try {
      const value = await api<T>(path.value, {signal:controller.signal})
      if (controller.signal.aborted) return
      data.value = value
      error.value = ''
    } catch (e) {
      if (!controller.signal.aborted) error.value = () => message(e)
    } finally {
      if (!controller.signal.aborted) {
        loading.value = false
        due = Date.now()+interval
        schedule()
      }
    }
  }
  function cancel() {
    request?.abort()
    clearTimeout(timer)
    loading.value = false
  }
  watch(path, () => {
    cancel()
    data.value = undefined
    error.value = ''
    void refresh()
  }, {immediate:true})
  watch(auto, schedule)
  document.addEventListener('visibilitychange',schedule)
  onUnmounted(() => {
    cancel()
    document.removeEventListener('visibilitychange',schedule)
  })
  return reactive({data, loading, error, refresh})
}

export function useOverview() {
  const live = source<Live>(ref('overview/live'), 15000)
  const today = computed(() => live.data?.asOf.slice(0,10))
  const invalid = computed(() => {
    const { range, start, end } = selection
    if (range !== 'custom') return ''
    const days = (Date.parse(end)-Date.parse(start))/86400000
    if (!Number.isFinite(days) || days < 0) return t('overview.invalidDates')
    if (days >= 90) return t('overview.maxDays')
    if (today.value && end > today.value) return t('overview.future')
    return ''
  })
  const path = computed(() => {
    if (invalid.value) return ''
    const {range,start,end} = selection
    return `overview/stats?range=${range}` + (range === 'custom' ? `&start=${start}&end=${end}` : '')
  })
  const stats = source<Stats>(path, 300000)
  function refresh() { void live.refresh(); void stats.refresh() }
  return { selection, auto, live, stats, refresh, invalid, today }
}
