<script setup lang="ts">
import { t, useNotice } from '@/i18n'
import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import { DialogTitle } from 'reka-ui'
import { LoaderCircle, Pencil, Play, X } from '@lucide/vue'
import DetailDrawer from '@/components/DetailDrawer.vue'
import DetailTabs from '@/components/DetailTabs.vue'
import { Button } from '@/components/ui/button'
import { api, message } from '@/lib/api'
import type { Dataset } from '@/datasets/model'
import { cost, count, dateTime, duration, records, type RunRow } from '@/runs/model'
import RunId from '@/runs/RunId.vue'
import StatusBadge from '@/runs/StatusBadge.vue'
import Pager from '@/runs/Pager.vue'
import { fields, resolve, restore } from './acquisition'
import { environmentIssues, getTask, instructions, limits, nextTime, pretty, type Options, type Task } from './model'
import { scheduleLabel } from './schedule'
import CapabilityTag from '@/components/CapabilityTag.vue'
import { useSkills } from '@/skills/useSkills'

const props = defineProps<{ id: string; suspended: boolean; scheduler?: Options['scheduler']; environment?: Options['environment'] }>()
const emit = defineEmits<{ close: []; view: [id: string]; execute: [task: Task] }>()
const task = shallowRef<Task>(), ds = shallowRef<Dataset>(), history = shallowRef<RunRow[]>([])
const def = computed(() => task.value?.definition)
const selected = computed(() => def.value?.capabilities.skills ?? [])
const { byName, issues, loading: checking, error: skillError, refresh } = useSkills(selected)
const variables = computed(() => def.value?.capabilities.environment ?? [])
const missing = computed(() => environmentIssues(variables.value, props.environment))
const rules = computed(() => {
  if (!ds.value || !def.value) return []
  const list = fields(ds.value.jsonSchema)
  return resolve(list, restore(list, def.value.acquisition)).rows
})
const tab = ref<'config'|'history'>('config'), page = ref(1), retry = ref(0)
const size = 10, error = useNotice(), loading = ref(true)
const body = ref<HTMLElement>()
let scroll = 0
watch([page,tab], () => { scroll = 0; body.value?.scrollTo(0,0) })
watch([tab,page,retry,() => props.suspended], async (_, [, , , wasSuspended], cleanup) => {
  if (props.suspended) { scroll = body.value?.scrollTop ?? 0; return }
  const ctrl = new AbortController(), signal = ctrl.signal
  cleanup(() => ctrl.abort())
  // Keep the current page visible while refreshing after a run closes.
  loading.value = !wasSuspended || (tab.value === 'history' ? !history.value.length : !ds.value)
  error.value = ''
  try {
    if (!task.value) task.value = await getTask(props.id, signal)
    if (tab.value === 'config') {
      if (!ds.value) ds.value = await api<Dataset>(`datasets/${task.value.datasetId}`, { signal })
    } else {
      const items = await api<RunRow[]>(`tasks/${props.id}/runs?limit=${size}&offset=${(page.value-1)*size}`, { signal })
      if (signal.aborted) return
      if (!items.length && page.value > 1) { page.value = 1; return }
      history.value = items
    }
  } catch (e) { if (!signal.aborted) error.value = () => message(e) }
  finally {
    if (!signal.aborted) {
      loading.value = false
      await nextTick()
      body.value?.scrollTo(0, scroll)
    }
  }
}, { immediate: true })
</script>
<template>
  <DetailDrawer v-slot="{ close }" class="task-drawer" :suspended="suspended" @close="emit('close')">
      <header class="flex items-start justify-between gap-3 px-5 pt-5 pb-3 sm:px-7 sm:pt-7">
        <div class="min-w-0"><DialogTitle class="truncate text-lg font-semibold sm:text-xl">{{ task?.name ?? t('tasks.details') }}</DialogTitle><RunId full :label="t('tasks.id')" :id="id" class="mt-2" /></div>
        <Button variant="ghost" size="icon-sm" :aria-label="t('tasks.close')" @click="close"><X /></Button>
      </header>
      <DetailTabs :active="tab" :aria-label="t('tasks.contents')">
        <button :aria-pressed="tab === 'config'" @click="tab = 'config'">{{ t('tasks.settings') }}</button>
        <button :aria-pressed="tab === 'history'" @click="tab = 'history'">{{ t('tasks.history') }}</button>
      </DetailTabs>
      <div ref="body" class="min-h-0 flex-1 overflow-auto overscroll-contain px-5 sm:px-7">
        <div v-if="error" role="alert" class="ds-empty">{{ error }}<Button variant="outline" size="sm" @click="retry++">{{ t('common.retry') }}</Button></div>
        <div v-else-if="loading" class="ds-empty"><LoaderCircle class="animate-spin" /></div>
        <template v-else-if="tab === 'history'">
          <template v-if="history.length">
            <table class="ds-table task-history"><thead><tr><th>{{ t('tasks.runTime') }}</th><th>{{ t('common.status') }}</th><th>{{ t('common.submitted') }}</th><th>{{ t('common.duration') }}</th><th>{{ t('common.cost') }}</th></tr></thead>
              <tbody><tr v-for="r in history" :key="r.id" @click="emit('view',r.id)">
                <td><button @click.stop="emit('view',r.id)">{{ dateTime(r.createdAt) }}</button></td><td><StatusBadge :status="r.status" /></td>
                <td :data-label="t('common.submitted')">{{ count(records(r)) }}</td><td :data-label="t('common.duration')">{{ duration(r, Date.now()) }}</td><td :data-label="t('common.cost')">{{ cost(r) }}</td>
              </tr></tbody>
            </table>
            <Pager class="my-5 justify-center" :page="page" :size="size" :total="history[0]!.totalCount" @change="page = $event" />
          </template>
          <p v-else class="ds-empty">{{ t('tasks.never') }}</p>
        </template>
        <div v-else-if="task && def && ds" class="task-info">
          <h3>{{ t('tasks.basics') }}</h3><dl>
            <dt>{{ t('tasks.dataset') }}</dt><dd>{{ ds.name }}</dd><dt>{{ t('common.priority') }}</dt><dd>{{ task.priority }}</dd>
            <dt>{{ t('runs.created') }}</dt><dd>{{ dateTime(task.createdAt) }}</dd><dt>{{ t('common.updated') }}</dt><dd>{{ dateTime(task.updatedAt) }}</dd>
          </dl>
          <h3>{{ t('tasks.instructions') }}</h3><dl>
            <dt>{{ t('tasks.urls') }}</dt><dd>{{ def.instruction.entryURLs?.join('\n') || '—' }}</dd>
            <dt>{{ t('tasks.hosts') }}</dt><dd>{{ def.instruction.allowedHosts?.join(t('common.separator')) || t('common.unspecified') }}</dd>
            <template v-for="(label,k) in instructions" :key="k"><dt>{{ t(label[0]) }}</dt><dd>{{ def.instruction[k] }}</dd></template>
          </dl>
          <h3>{{ t('tasks.extraction') }}</h3>
          <div v-for="f in rules" :key="f.path" class="task-note" :style="{paddingLeft: `${Math.min(4,f.parents.length)*10}px`}">
            <div :title="f.description">{{ f.label }}<small>{{ f.path }} · {{ f.type }}</small></div><span>{{ f.value || '—' }}</span>
          </div>
          <h3>{{ t('tasks.parameters') }}</h3><pre class="overflow-auto text-xs">{{ pretty(def.parameters) }}</pre>
          <h3>{{ t('tasks.execution') }}</h3><dl>
            <dt>{{ t('common.model') }}</dt><dd>{{ def.model.id }}</dd><dt>{{ t('tasks.thinking') }}</dt><dd>{{ t(`tasks.level.${def.model.thinkingLevel}`) }}</dd>
            <dt>{{ t('tasks.browser') }}</dt><dd>{{ def.capabilities.browser.enabled ? t('tasks.enabledSnapshot', { mode: t(`tasks.snapshotMode.${def.capabilities.browser.snapshotMode}`) }) : t('tasks.browserOff') }}</dd>
            <dt>Skills</dt><dd class="flex min-w-0 flex-wrap gap-1.5">
              <span v-if="!selected.length">—</span>
              <CapabilityTag v-for="name in selected" :key="name" :name :description="byName.get(name)?.description" :issue="issues.get(name)" />
              <button v-if="skillError" class="text-xs text-red-500" @click="refresh">{{ t('tasks.skillRetry') }}</button>
            </dd>
            <dt>{{ t('tasks.environment') }}</dt><dd class="flex min-w-0 flex-wrap gap-1.5">
              <span v-if="!variables.length">—</span>
              <CapabilityTag v-for="name in variables" :key="name" environment :name :description="environment?.find(v => v.name === name)?.description"
                :issue="environment ? missing.get(name) : t('tasks.variablesMissing')" />
            </dd>
          </dl>
          <h3>{{ t('tasks.limits') }}</h3><dl><template v-for="(meta,k) in limits" :key="k"><dt>{{ t(meta[0]) }}</dt><dd>{{ def.limits[k] === 0 ? t('common.unlimited') : count(def.limits[k] ?? meta[1]) }}</dd></template></dl>
          <h3>{{ t('tasks.schedule') }}</h3><dl>
            <dt>{{ t('tasks.scheduleType') }}</dt><dd>{{ scheduleLabel(task.cron, task.enabled) }}</dd>
            <template v-if="task.cron"><dt>Cron</dt><dd>{{ task.cron }} · {{ scheduler?.timezone }}</dd></template>
            <dt>{{ t('tasks.nextRun') }}</dt><dd>{{ nextTime(task.nextRunAt, scheduler?.timezone) }}{{ task.cron && scheduler && !scheduler.cronEnabled ? t('tasks.cronOff') : '' }}</dd>
          </dl>
        </div>
      </div>
      <footer v-if="task" class="flex justify-end gap-2 border-t p-4 sm:px-7">
        <Button size="sm" variant="outline" @click="$router.push(`/tasks/${id}/edit`)"><Pencil />{{ t('tasks.edit') }}</Button>
        <Button size="sm" variant="secondary" :disabled="checking || !!issues.size || !!missing.size" @click="emit('execute',task)"><Play />{{ t('tasks.actions.run') }}</Button>
      </footer>
  </DetailDrawer>
</template>
