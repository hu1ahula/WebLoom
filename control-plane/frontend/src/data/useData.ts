import { t, useNotice } from '@/i18n'
import { computed, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import { parse } from 'lossless-json'
import { useRoute, useRouter } from 'vue-router'
import { api, ApiError, message, request } from '@/lib/api'
import { rangeParams } from '@/runs/model'
import { columnsFor, type Choice, type Column, type Dataset, type Row } from './model'

const last = 'crawler.lastDataset'
export function useData() {
  const route = useRoute(), router = useRouter()
  const dataset = shallowRef<Dataset>()
  const columns = ref<Column[]>([])
  const visible = computed(() => columns.value.filter(c => c.visible))
  const task = shallowRef<Choice>()
  const run = shallowRef<Choice>()
  const dates = reactive({ range: '', start: '', end: '' })
  const search = ref(''), keyword = ref('')
  const page = ref(1), size = ref(50), total = ref(0)
  const rows = shallowRef<Row[]>([])
  const loading = ref(true), error = useNotice()
  const base = computed(() => `datasets/${dataset.value?.id}/records`)
  const filtered = computed(() => !!(task.value || run.value || search.value || dates.range))
  const params = computed(() => {
    const range = rangeParams(dates.range, dates.start, dates.end)
    if (!range || !dataset.value) return null
    const p = new URLSearchParams()
    const values = { ...range, taskId: task.value?.id, runId: run.value?.id, q: keyword.value }
    for (const [key, value] of Object.entries(values)) if (value) p.set(key, value)
    return p.toString()
  })
  let current: AbortController | undefined
  function start() {
    current?.abort()
    current = new AbortController()
    loading.value = true
    error.value = ''
    return current.signal
  }
  function reset() {
    task.value = run.value = undefined
    search.value = keyword.value = dates.range = dates.start = dates.end = ''
    page.value = 1
  }
  function choose(v: Choice | undefined) {
    if (!v?.name || v.id === dataset.value?.id) return
    if (!v.jsonSchema) { error.value = () => t('data.schemaMissing'); return }
    reset()
    dataset.value = { id: v.id, name: v.name, jsonSchema: v.jsonSchema }
    columns.value = columnsFor(dataset.value)
    if (route.query.datasetId && route.query.datasetId !== v.id) void router.replace({ path: '/data', query: { datasetId: v.id } })
    try { localStorage.setItem(last, v.id) } catch { /* optional */ }
  }
  async function init() {
    const signal = start()
    let id: string | null = null
    if (typeof route.query.datasetId === 'string') id = route.query.datasetId
    else try { id = localStorage.getItem(last) } catch { /* optional */ }
    try {
      let first: Dataset | undefined
      if (id && /^[a-f0-9-]{36}$/i.test(id)) {
        try { first = await api<Dataset>(`datasets/${id}`, { signal }) }
        catch (e) { if (route.query.datasetId || !(e instanceof ApiError && e.status === 404)) throw e }
      }
      first ??= (await api<Dataset[]>('datasets?limit=1', { signal }))[0]
      const taskId = route.query.taskId
      let selected: Choice | undefined
      if (typeof taskId === 'string' && taskId && first) {
        if (!/^[a-f0-9-]{36}$/i.test(taskId)) throw new ApiError(() => t('tasks.invalidId'), 400)
        selected = { id: taskId }
        try {
          const info = await api<Choice>(`tasks/${taskId}`, { signal })
          selected.name = info.name
        } catch (e) { if (!(e instanceof ApiError && e.status === 404)) throw e }
      }
      if (!signal.aborted) { choose(first); task.value = selected }
    } catch (e) { if (!signal.aborted) error.value = () => message(e) }
    finally { if (!signal.aborted) loading.value = false }
  }
  async function load(clear: boolean) {
    const signal = start()
    if (clear) { rows.value = []; total.value = 0 }
    const p = params.value
    if (p == null) { loading.value = false; return }
    try {
      const query = new URLSearchParams(p)
      query.set('limit', String(size.value))
      query.set('offset', String((page.value - 1) * size.value))
      const response = await request(`${base.value}?${query}`, { signal })
      const data = parse(await response.text()) as { total: unknown; items: Row[] }
      if (signal.aborted) return
      if (!data.items.length && page.value > 1) { page.value = 1; return }
      total.value = Number(data.total)
      rows.value = data.items
    } catch (e) { if (!signal.aborted) error.value = () => message(e) }
    finally { if (!signal.aborted) loading.value = false }
  }
  function refresh() {
    if (!dataset.value) return init()
    if (keyword.value !== search.value.trim()) keyword.value = search.value.trim()
    else return load(false)
  }
  watch(search, (v, _, cleanup) => {
    const timer = setTimeout(() => { keyword.value = v.trim() }, 300)
    cleanup(() => clearTimeout(timer))
  })
  watch(task, () => {
    run.value = undefined
    if (route.query.taskId && route.query.taskId !== task.value?.id) {
      void router.replace({ path: '/data', query: { datasetId: dataset.value?.id, taskId: task.value?.id } })
    }
  })
  watch([params, base, size], () => { page.value = 1 }, { flush: 'sync' })
  watch([params, base, page, size], () => load(true))
  watch(columns, value => {
    if (!dataset.value) return
    const prefs = value.map(({ name, visible, width }) => ({ name, visible, width }))
    try { localStorage.setItem(`crawler.columns.${dataset.value.id}`, JSON.stringify(prefs)) } catch { /* optional */ }
  }, { deep: true })
  onUnmounted(() => current?.abort())
  init()
  return { dataset, task, run, choose, columns, visible, dates, search, keyword, page, size, rows, total, params, base, filtered, loading, error, reset, refresh }
}
