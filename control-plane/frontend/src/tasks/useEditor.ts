import { t, useNotice } from '@/i18n'
import { computed, nextTick, onUnmounted, ref, shallowRef, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { stringify } from 'lossless-json'
import { api, message } from '@/lib/api'
import type { Choice, Dataset } from '@/data/model'
import { fields, resolve, restore } from './acquisition'
import { decode, encode } from './schedule'
import { emptyTask, enqueue, getTask, instructions, parameters, pretty, type Input, type Options, type Rules, type Task } from './model'

export function useEditor() {
  const route = useRoute(), router = useRouter()
  const editId = computed(() => String(route.params.id || ''))
  const source = computed(() => editId.value || String(route.query.copyFrom || ''))
  const draft = ref(emptyTask()), dataset = shallowRef<Dataset>(), options = shallowRef<Options>()
  const def = computed(() => draft.value.definition), instruction = computed(() => def.value.instruction)
  const list = computed(() => dataset.value ? fields(dataset.value.jsonSchema) : [])
  const overrides = ref<Rules>(Object.create(null)), collapsed = ref(new Set<string>())
  const resolved = computed(() => resolve(list.value, overrides.value))
  const rows = computed(() => resolved.value.rows.filter(f => !f.parents.some(p => collapsed.value.has(p))))
  const hosts = ref(''), params = ref('{}'), plan = ref(decode(null)), scheduled = ref(false)
  const cron = computed(() => scheduled.value ? encode(plan.value) : null)
  const showParams = ref(false), showLimits = ref(false)
  const saving = ref(false), loading = ref(true), retry = ref(0), error = useNotice(), failure = useNotice(), invalid = ref('')
  const pending = shallowRef<Input>(), initial = ref(''), savedId = ref('')
  const snapshot = () => JSON.stringify([draft.value, overrides.value, params.value, hosts.value, cron.value])
  const dirty = computed(() => !!initial.value && initial.value !== snapshot())
  watch([source, editId, retry], async (_, __, cleanup) => {
    const ctrl = new AbortController(), signal = ctrl.signal
    cleanup(() => ctrl.abort())
    initial.value = failure.value = error.value = invalid.value = savedId.value = ''
    loading.value = true
    pending.value = undefined
    showParams.value = showLimits.value = false
    try {
      const [config, task] = await Promise.all([api<Options>('task-options', { signal }), source.value ? getTask(source.value, signal) : undefined])
      const ds = task ? await api<Dataset>(`datasets/${task.datasetId}`, { signal }) : undefined
      if (signal.aborted) return
      options.value = config
      dataset.value = ds
      const input = emptyTask()
      if (task) {
        input.name = editId.value ? task.name : t('common.duplicate', { name: task.name.slice(0,195) })
        input.priority = task.priority
        input.datasetId = task.datasetId
        input.cron = task.cron
        input.enabled = editId.value ? task.enabled : !task.cron
        input.definition = task.definition
      } else input.definition.model.id = config.models[0]?.id ?? ''
      const d = input.definition
      if (!d.instruction.entryURLs?.length) d.instruction.entryURLs = ['']
      hosts.value = d.instruction.allowedHosts?.join(', ') ?? ''
      params.value = pretty(d.parameters)
      d.parameters = {}
      overrides.value = restore(list.value, d.acquisition)
      collapsed.value.clear()
      draft.value = input
      plan.value = decode(input.cron)
      scheduled.value = input.cron !== null
      initial.value = snapshot()
    } catch (e) { if (!signal.aborted) failure.value = () => message(e) }
    finally { if (!signal.aborted) loading.value = false }
  }, { immediate: true })

  function selectDataset(choice?: Choice) {
    if (!choice?.jsonSchema || !choice.name || choice.id === dataset.value?.id) return
    if (dataset.value && !window.confirm(t('tasks.switchDataset'))) return
    const types = new Map(list.value.map(f => [f.path, f.type]))
    dataset.value = { id: choice.id, name: choice.name, jsonSchema: choice.jsonSchema }
    draft.value.datasetId = choice.id
    const keep: Rules = Object.create(null)
    for (const f of list.value) {
      if (types.get(f.path) === f.type && overrides.value[f.path]) keep[f.path] = overrides.value[f.path]!
    }
    overrides.value = keep
    collapsed.value.clear()
    invalid.value = error.value = ''
  }
  function fail(key: string, text: string | (() => string)): undefined {
    invalid.value = key
    error.value = text
    if (key === 'parameters') showParams.value = true
    void nextTick(() => {
      const el = document.querySelector<HTMLElement>(key === 'dataset' ? '.task-basics .pick-data' : `[data-task-field="${CSS.escape(key)}"]`)
      el?.focus({ preventScroll: true })
      el?.scrollIntoView({ block: 'center' })
    })
  }
  function format() {
    try { params.value = pretty(parameters(params.value)); error.value = invalid.value = '' }
    catch { fail('parameters', () => t('tasks.invalidParams')) }
  }
  function validate(): Input | undefined {
    error.value = invalid.value = ''
    const input = draft.value, d = def.value, i = instruction.value
    if (!input.name.trim()) return fail('name', () => t('tasks.nameRequired'))
    if (!dataset.value) return fail('dataset', () => t('tasks.selectDataset'))
    if (!Number.isInteger(input.priority) || input.priority < -2147483648 || input.priority > 2147483647) return fail('priority',() => t('tasks.invalidPriority'))
    const allowedHosts = [...new Set(hosts.value.toLowerCase().split(/[\s,，、]+/).filter(Boolean))]
    const entryURLs = i.entryURLs.map(v => v.trim())
    if (d.capabilities.browser.enabled && !entryURLs.some(Boolean)) return fail('url0', () => t('tasks.noUrl'))
    for (const [index, entry] of entryURLs.entries()) {
      if (!entry) continue
      try {
        const u = new URL(entry)
        if (!/^https?:\/\//i.test(entry) || u.username || u.password) throw Error()
        if (allowedHosts.length && !allowedHosts.includes(u.hostname)) return fail(`url${index}`, () => t('tasks.domainError'))
      } catch { return fail(`url${index}`, () => t('tasks.badUrl')) }
    }
    for (const key of Object.keys(instructions) as (keyof typeof instructions)[]) {
      if (!i[key]?.trim()) return fail(key, () => t('tasks.required', { field: t(instructions[key][0]) }))
    }
    const missing = resolved.value.missing
    if (missing) {
      for (const p of missing.parents) collapsed.value.delete(p)
      return fail(`rule:${missing.path}`, () => t('tasks.missingRule', { path: missing.path }))
    }
    let values: Record<string, unknown>
    try { values = parameters(params.value) } catch { return fail('parameters', () => t('tasks.invalidParams')) }
    if (!options.value?.models.some(m => m.id === d.model.id)) return fail('model', () => t('tasks.noModel'))
    const invalidLimit = document.querySelector<HTMLInputElement>('.task-limits input:invalid')
    if (invalidLimit) { showLimits.value = true; return fail(invalidLimit.name, () => t('tasks.invalidLimit')) }
    if (scheduled.value && (!cron.value || cron.value.split(/\s+/).length !== 5 || document.querySelector('.task-plan input:invalid'))) {
      return fail('cron', () => t('tasks.invalidCron'))
    }
    return { ...input, name: input.name.trim(), cron: cron.value, definition: { ...d,
      instruction: { ...i, entryURLs: entryURLs.filter(Boolean), allowedHosts },
      parameters: values, acquisition: resolved.value.rules,
    } }
  }
  function submit(execute: boolean) {
    if (saving.value || pending.value) return
    const input = validate()
    if (!input) return
    if (execute) pending.value = input
    else void save(input)
  }
  async function save(input: Input) {
    if (saving.value) return
    const execute = !!pending.value
    pending.value = undefined
    saving.value = true
    const id = editId.value || savedId.value
    try {
      const saved = await api<Task>(id ? `tasks/${id}` : 'tasks', { method: id ? 'PUT' : 'POST', body: stringify(input) })
      savedId.value = saved.id
      initial.value = snapshot()
      let runId: string | undefined
      if (execute) {
        try { runId = (await enqueue(saved.id)).runId }
        catch (e) {
          error.value = () => t('tasks.enqueueUnknown', { error: message(e) })
          return
        }
      }
      saving.value = false
      await router.replace({ path: '/tasks', query: { runId } })
    } catch (e) {
      error.value = () => message(e)
      if (error.value.includes('Cron')) fail('cron', error.value)
    } finally { saving.value = false }
  }
  const leave = () => !saving.value && (!dirty.value || window.confirm(t('common.leave')))
  onBeforeRouteLeave(leave)
  onBeforeRouteUpdate(leave)
  function warn(e: BeforeUnloadEvent) { if (dirty.value || saving.value) { e.preventDefault(); e.returnValue = true } }
  window.addEventListener('beforeunload', warn)
  onUnmounted(() => window.removeEventListener('beforeunload', warn))
  return { draft, def, instruction, dataset, options, selectDataset, overrides, rows, collapsed, hosts, params, format,
    plan, scheduled, showParams, showLimits, saving, loading, retry, error, failure, invalid, pending, savedId, submit, save }
}
