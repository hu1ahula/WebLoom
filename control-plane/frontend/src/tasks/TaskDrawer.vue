<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import { DialogTitle } from 'reka-ui'
import { LoaderCircle, Pencil, Play, X } from '@lucide/vue'
import DetailDrawer from '@/components/DetailDrawer.vue'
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
const size = 10, error = ref(''), loading = ref(true)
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
  } catch (e) { if (!signal.aborted) error.value = message(e) }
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
        <div class="min-w-0"><DialogTitle class="truncate text-lg font-semibold sm:text-xl">{{ task?.name ?? '任务详情' }}</DialogTitle><RunId full label="任务 ID" :id="id" class="mt-2" /></div>
        <Button variant="ghost" size="icon-sm" aria-label="关闭任务详情" @click="close"><X /></Button>
      </header>
      <nav class="run-tabs" aria-label="任务详情内容">
        <button :aria-pressed="tab === 'config'" @click="tab = 'config'">任务配置</button>
        <button :aria-pressed="tab === 'history'" @click="tab = 'history'">执行历史</button>
      </nav>
      <div ref="body" class="min-h-0 flex-1 overflow-auto overscroll-contain px-5 sm:px-7">
        <div v-if="error" role="alert" class="ds-empty">{{ error }}<Button variant="outline" size="sm" @click="retry++">重试</Button></div>
        <div v-else-if="loading" class="ds-empty"><LoaderCircle class="animate-spin" /></div>
        <template v-else-if="tab === 'history'">
          <template v-if="history.length">
            <table class="ds-table task-history"><thead><tr><th>执行时间</th><th>状态</th><th>已提交</th><th>耗时</th><th>费用</th></tr></thead>
              <tbody><tr v-for="r in history" :key="r.id" @click="emit('view',r.id)">
                <td><button @click.stop="emit('view',r.id)">{{ dateTime(r.createdAt) }}</button></td><td><StatusBadge :status="r.status" /></td>
                <td>{{ count(records(r)) }}</td><td>{{ duration(r, Date.now()) }}</td><td>{{ cost(r) }}</td>
              </tr></tbody>
            </table>
            <Pager class="my-5 justify-center" :page="page" :size="size" :total="history[0]!.totalCount" @change="page = $event" />
          </template>
          <p v-else class="ds-empty">尚未执行</p>
        </template>
        <div v-else-if="task && def && ds" class="task-info">
          <h3>基础信息</h3><dl>
            <dt>目标数据集</dt><dd>{{ ds.name }}</dd><dt>优先级</dt><dd>{{ task.priority }}</dd>
            <dt>创建时间</dt><dd>{{ dateTime(task.createdAt) }}</dd><dt>更新时间</dt><dd>{{ dateTime(task.updatedAt) }}</dd>
          </dl>
          <h3>采集说明</h3><dl>
            <dt>入口地址</dt><dd>{{ def.instruction.entryURLs?.join('\n') || '—' }}</dd>
            <dt>允许访问域名</dt><dd>{{ def.instruction.allowedHosts?.join('、') || '未指定' }}</dd>
            <template v-for="(label,k) in instructions" :key="k"><dt>{{ label[0] }}</dt><dd>{{ def.instruction[k] }}</dd></template>
          </dl>
          <h3>字段获取方式</h3>
          <div v-for="f in rules" :key="f.path" class="task-note" :style="{paddingLeft: `${Math.min(4,f.parents.length)*10}px`}">
            <div :title="f.description">{{ f.label }}<small>{{ f.path }} · {{ f.type }}</small></div><span>{{ f.value || '—' }}</span>
          </div>
          <h3>任务参数</h3><pre class="overflow-auto text-xs">{{ pretty(def.parameters) }}</pre>
          <h3>执行配置</h3><dl>
            <dt>模型</dt><dd>{{ def.model.id }}</dd><dt>思考深度</dt><dd>{{ def.model.thinkingLevel }}</dd>
            <dt>浏览器</dt><dd>{{ def.capabilities.browser.enabled ? `已开启 · 快照 ${def.capabilities.browser.snapshotMode}` : '关闭' }}</dd>
            <dt>Skills</dt><dd class="flex min-w-0 flex-wrap gap-1.5">
              <span v-if="!selected.length">—</span>
              <CapabilityTag v-for="name in selected" :key="name" :name :description="byName.get(name)?.description" :issue="issues.get(name)" />
              <button v-if="skillError" class="text-xs text-red-500" @click="refresh">无法获取 Skill 信息，重试</button>
            </dd>
            <dt>环境变量</dt><dd class="flex min-w-0 flex-wrap gap-1.5">
              <span v-if="!variables.length">—</span>
              <CapabilityTag v-for="name in variables" :key="name" environment :name :description="environment?.find(v => v.name === name)?.description"
                :issue="environment ? missing.get(name) : '暂时无法确认环境变量配置'" />
            </dd>
          </dl>
          <h3>执行限制</h3><dl><template v-for="(meta,k) in limits" :key="k"><dt>{{ meta[0] }}</dt><dd>{{ def.limits[k] === 0 ? '不限' : count(def.limits[k] ?? meta[1]) }}</dd></template></dl>
          <h3>定时计划</h3><dl>
            <dt>调度方式</dt><dd>{{ scheduleLabel(task.cron, task.enabled) }}</dd>
            <template v-if="task.cron"><dt>Cron</dt><dd>{{ task.cron }} · {{ scheduler?.timezone }}</dd></template>
            <dt>下次执行</dt><dd>{{ nextTime(task.nextRunAt, scheduler?.timezone) }}{{ task.cron && scheduler && !scheduler.cronEnabled ? '（全局调度已关闭）' : '' }}</dd>
          </dl>
        </div>
      </div>
      <footer v-if="task" class="flex justify-end gap-2 border-t p-4 sm:px-7">
        <Button size="sm" variant="outline" @click="$router.push(`/tasks/${id}/edit`)"><Pencil />编辑任务</Button>
        <Button size="sm" variant="secondary" :disabled="checking || !!issues.size || !!missing.size" @click="emit('execute',task)"><Play />立即执行</Button>
      </footer>
  </DetailDrawer>
</template>
