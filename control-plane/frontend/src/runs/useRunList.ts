import { useNotice } from '@/i18n'
import { computed, onMounted, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, message } from '@/lib/api'
import { linkedRange, rangeParams, statuses, type RunRow } from './model'

const defaults = { query: '', status: '', triggerType: '', range: '', start: '', end: '' }
export function useRunList() {
  const route = useRoute(), router = useRouter()
  const taskId = computed(() => typeof route.query.taskId === 'string' ? route.query.taskId : '')
  function clearTask() { void router.replace({ path: '/runs', query: { ...route.query, taskId: undefined } }) }
  const linked = linkedRange(route.query)
  const status = typeof route.query.status === 'string' && Object.hasOwn(statuses,route.query.status) ? route.query.status : ''
  const filters = reactive({ ...defaults, status, range:linked ? 'overview' : '' })
  const finished = computed(() => filters.range === 'overview' && route.query.timeField === 'finishedAt')
  const range = computed(() => filters.range === 'overview' ? linked : rangeParams(filters.range,filters.start,filters.end))
  watch([() => filters.range, () => filters.status], () => {
    if (!linked && !status) return
    const query = { ...route.query, status: filters.status || undefined }
    if (filters.range !== 'overview') Object.assign(query,{from:undefined,to:undefined,timeField:undefined})
    void router.replace({ path:route.path, query })
  })
  const page = ref(1)
  const size = ref(20)
  const rows = shallowRef<RunRow[]>([])
  const total = ref(0)
  const loading = ref(false)
  const error = useNotice()
  const auto = ref(true)
  const now = ref(Date.now())
  const updated = ref('')
  const search = ref('')
  let timer: number
  let current: AbortController | undefined
  const rangeValid = computed(() => !!range.value)
  const filtered = computed(() => !!(taskId.value || search.value || filters.status || filters.triggerType || filters.range))

  watch(search, (value, _, cleanup) => {
    const delay = window.setTimeout(() => { filters.query = value.trim() }, 300)
    cleanup(() => window.clearTimeout(delay))
  })
  function reset() {
    search.value = ''
    Object.assign(filters, defaults)
    if (taskId.value) clearTask()
  }
  function stop() {
    current?.abort()
    current = undefined
    loading.value = false
    clearTimeout(timer)
  }
  function schedule() {
    clearTimeout(timer)
    if (auto.value && !document.hidden && !loading.value && rangeValid.value) {
      timer = window.setTimeout(refresh, 5000)
    }
  }
  async function refresh() {
    stop()
    if (!range.value) return
    const { signal } = current = new AbortController()
    loading.value = true
    const params = new URLSearchParams({ limit: String(size.value), offset: String((page.value - 1) * size.value) })
    if (finished.value) params.set('timeField','finishedAt')
    for (const [key, value] of Object.entries({ ...range.value, q: filters.query, status: filters.status, triggerType: filters.triggerType })) {
      if (value) params.set(key, value)
    }
    try {
      const endpoint = taskId.value ? `tasks/${encodeURIComponent(taskId.value)}/runs` : 'runs'
      const data = await api<RunRow[]>(`${endpoint}?${params}`, { signal })
      if (signal.aborted) return
      if (!data.length && page.value > 1) {
        page.value = 1
        return
      }
      rows.value = data
      total.value = data[0]?.totalCount ?? 0
      error.value = ''
      updated.value = new Date().toISOString()
    } catch (e) {
      if (!signal.aborted) error.value = () => message(e)
    } finally {
      if (!signal.aborted) {
        loading.value = false
        schedule()
      }
    }
  }
  watch([taskId, filters, size], () => { page.value = 1 }, { flush: 'sync' })
  watch([taskId, page, size, filters], () => {
    rows.value = []
    total.value = 0
    updated.value = error.value = ''
    refresh()
  }, { immediate: true })
  watch(auto, schedule)
  function visibility() {
    if (document.hidden) clearTimeout(timer)
    else if (auto.value) refresh()
  }
  let clock: number
  onMounted(() => {
    clock = window.setInterval(() => { now.value = Date.now() }, 1000)
    document.addEventListener('visibilitychange', visibility)
  })
  onUnmounted(() => {
    stop()
    clearInterval(clock)
    document.removeEventListener('visibilitychange', visibility)
  })
  return { linked, finished, taskId, clearTask, filters, search, filtered, reset, rows, total, size, page, loading, error, auto, updated, refresh, now, rangeValid }
}
