<script setup lang="ts">
import { computed, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ChevronDown, Copy, Ellipsis, History, ListChecks, LoaderCircle, Pause, Pencil, Play, Plus, RefreshCw, Search, TableProperties, Trash2, X } from '@lucide/vue'
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger } from 'reka-ui'
import { Button } from '@/components/ui/button'
import { api, message } from '@/lib/api'
import Picker from '@/data/Picker.vue'
import type { Choice } from '@/data/model'
import DatasetDrawer from '@/datasets/DatasetDrawer.vue'
import RunDrawer from '@/runs/RunDrawer.vue'
import Pager from '@/runs/Pager.vue'
import StatusBadge from '@/runs/StatusBadge.vue'
import { count, dateTime } from '@/runs/model'
import TaskDrawer from '@/tasks/TaskDrawer.vue'
import TaskConfirm from '@/tasks/TaskConfirm.vue'
import { domain, enqueue, nextTime, relative, type Options, type Task, type TaskRow } from '@/tasks/model'
import { scheduleLabel } from '@/tasks/schedule'
import '@/runs/runs.css'
import '@/data/data.css'
import '@/datasets/datasets.css'
import '@/tasks/tasks.css'

const router = useRouter(), route = useRoute()
const detail = ref(''), dataset = ref(''), run = ref('')
if (typeof route.query.taskId === 'string' && /^[a-f\d-]{36}$/i.test(route.query.taskId)) {
  detail.value = route.query.taskId
  void router.replace('/tasks')
} else if (typeof route.query.runId === 'string' && /^[a-f\d-]{36}$/i.test(route.query.runId)) {
  run.value = route.query.runId
  void router.replace('/tasks')
}
const search = ref(''), q = ref(''), filter = shallowRef<Choice>(), schedule = ref('')
const filtered = computed(() => !!(search.value || filter.value || schedule.value))
const rows = shallowRef<TaskRow[]>([]), options = shallowRef<Options>()
const loading = ref(false), error = ref(''), optionsError = ref('')
const page = ref(1), total = ref(0), size = ref(20), now = ref(Date.now())
const clock = setInterval(() => { now.value = Date.now() }, 60000)
let current: AbortController | undefined
const config = new AbortController()
async function loadOptions() {
  try { options.value = await api<Options>('task-options', { signal: config.signal }); optionsError.value = '' }
  catch (e) { if (!config.signal.aborted) optionsError.value = message(e) }
}
void loadOptions()
async function load(clear = false) {
  current?.abort()
  const { signal } = current = new AbortController()
  loading.value = true
  error.value = ''
  if (clear) { rows.value = []; total.value = 0 }
  const query = new URLSearchParams({ limit: String(size.value), offset: String((page.value - 1) * size.value) })
  if (q.value) query.set('q', q.value)
  if (filter.value) query.set('datasetId', filter.value.id)
  if (schedule.value) query.set('scheduleType', schedule.value)
  try {
    const items = await api<TaskRow[]>(`tasks?${query}`, { signal })
    if (signal.aborted) return
    if (!items.length && page.value > 1) { page.value--; return }
    rows.value = items
    total.value = items[0]?.totalCount ?? 0
  } catch (e) { if (!signal.aborted) error.value = message(e) }
  finally { if (!signal.aborted) loading.value = false }
}
function reset() { q.value = search.value = schedule.value = ''; filter.value = undefined }
watch(search, (v, _, cleanup) => {
  const timer = setTimeout(() => { q.value = v.trim() }, 300)
  cleanup(() => clearTimeout(timer))
})
watch([q, size, filter, schedule], () => { page.value = 1 }, { flush: 'sync' })
watch([q, size, filter, schedule, page], () => load(true), { immediate: true })
onUnmounted(() => { current?.abort(); config.abort(); clearInterval(clock) })

type Action = '立即执行' | '删除任务' | '暂停定时' | '恢复定时'
const pending = shallowRef<{ task: Task; action: Action }>(), busy = ref(false), actionError = ref('')
function ask(task: Task, action: Action) {
  actionError.value = ''
  pending.value = { task, action }
}
async function confirm() {
  if (!pending.value || busy.value) return
  busy.value = true
  actionError.value = ''
  const { task, action } = pending.value
  try {
    if (action === '立即执行') run.value = (await enqueue(task.id)).runId
    else if (action === '删除任务') await api(`tasks/${task.id}`, { method: 'DELETE' })
    else await api(`tasks/${task.id}/${task.enabled ? 'disable' : 'enable'}`, { method: 'POST' })
    pending.value = undefined
    await load()
  } catch (e) { actionError.value = message(e) }
  finally { busy.value = false }
}
function changed(id?: string) { if (id) run.value = id; void load() }
</script>

<template>
  <section class="surface ds-list flex flex-1 flex-col" aria-label="采集任务列表">
    <div class="ds-tools task-tools">
      <label class="run-search"><Search class="size-4 shrink-0 text-muted-foreground" />
        <input v-model="search" aria-label="搜索任务名称" placeholder="搜索任务名称" maxlength="200" class="min-w-0 flex-1 outline-none" />
        <button v-if="search" aria-label="清空搜索" @click="search = ''"><X class="size-4" /></button>
      </label>
      <Picker label="全部数据集" path="datasets" :selected="filter" @choose="filter = $event" />
      <label class="run-select"><select v-model="schedule" aria-label="调度方式" :class="{chosen: schedule}">
        <option value="">全部调度方式</option><option value="manual">手动执行</option><option value="scheduled">定时执行</option><option value="paused">已暂停</option>
      </select><ChevronDown /></label>
      <button v-if="filtered" class="run-reset" @click="reset">重置</button>
      <div class="ml-auto flex items-center gap-2">
        <Button variant="ghost" size="icon-sm" class="text-muted-foreground" :disabled="loading" aria-label="刷新任务" @click="load(); loadOptions()"><RefreshCw :class="{ 'animate-spin': loading }" /></Button>
        <Button variant="secondary" size="sm" class="rounded-lg" @click="router.push('/tasks/new')"><Plus />新建任务</Button>
      </div>
    </div>
    <p v-if="optionsError" role="alert" class="mx-5 mb-3 text-red-500">任务选项读取失败：{{ optionsError }}</p>
    <p v-else-if="options && !options.scheduler.cronEnabled && rows.some(t => t.cron && t.enabled)" class="mx-5 mb-4 text-xs text-muted-foreground">全局定时调度已关闭，当前仅可手动执行。</p>
    <p v-if="error && rows.length" role="alert" class="mx-5 mb-3 text-red-500">{{ error }}，当前保留上次结果</p>
    <table class="ds-table task-table">
      <thead><tr><th>任务名称</th><th>数据集</th><th>调度方式</th><th>最近执行</th><th :title="options?.scheduler.timezone">下次执行</th><th><span class="sr-only">操作</span></th></tr></thead>
      <tbody><tr v-for="row in rows" :key="row.id" @click="detail = row.id">
        <td><button class="task-name" :title="row.name" @click.stop="detail = row.id">{{ row.name }}</button><small v-if="domain(row)" class="truncate">{{ domain(row) }}</small></td>
        <td><button class="max-w-full truncate hover:underline" :title="row.datasetName" @click.stop="dataset = row.datasetId">{{ row.datasetName }}</button></td>
        <td :title="row.cron ?? ''"><span class="block truncate" :class="{ 'text-muted-foreground': row.cron && !row.enabled }">{{ scheduleLabel(row.cron, row.enabled) }}</span></td>
        <td><button v-if="row.latestRun" class="text-left" :title="dateTime(row.latestRun.createdAt)" @click.stop="run = row.latestRun.id">
          <StatusBadge :status="row.latestRun.status" /><small>{{ relative(row.latestRun.createdAt, now) }}</small>
        </button><span v-else class="text-muted-foreground">尚未执行</span></td>
        <td class="text-muted-foreground" :title="options?.scheduler.timezone">{{ nextTime(row.nextRunAt, options?.scheduler.timezone) }}</td>
        <td @click.stop><div class="flex justify-end">
          <Button size="icon-sm" variant="ghost" :aria-label="`立即执行 ${row.name}`" title="立即执行" @click="ask(row, '立即执行')"><Play class="size-3.5" /></Button>
          <DropdownMenuRoot><DropdownMenuTrigger as-child><Button size="icon-sm" variant="ghost" class="text-muted-foreground" :aria-label="`${row.name} 更多操作`"><Ellipsis /></Button></DropdownMenuTrigger>
            <DropdownMenuPortal><DropdownMenuContent class="run-menu" align="end" :side-offset="4" :collision-padding="10">
              <DropdownMenuItem @select="router.push(`/tasks/${row.id}/edit`)"><Pencil />编辑任务</DropdownMenuItem>
              <DropdownMenuItem @select="router.push({path:'/tasks/new', query:{copyFrom: row.id}})"><Copy />复制任务</DropdownMenuItem>
              <DropdownMenuItem v-if="row.cron" @select="ask(row, row.enabled ? '暂停定时' : '恢复定时')"><Pause v-if="row.enabled" /><Play v-else />{{ row.enabled ? '暂停定时' : '恢复定时' }}</DropdownMenuItem>
              <DropdownMenuItem @select="router.push({ path:'/runs', query:{taskId: row.id} })"><History />查看执行记录</DropdownMenuItem>
              <DropdownMenuItem @select="router.push({ path:'/data', query:{datasetId: row.datasetId, taskId: row.id} })"><TableProperties />查看采集数据</DropdownMenuItem>
              <DropdownMenuItem class="text-red-500" @select="ask(row, '删除任务')"><Trash2 />删除任务</DropdownMenuItem>
            </DropdownMenuContent></DropdownMenuPortal>
          </DropdownMenuRoot>
        </div></td>
      </tr></tbody>
    </table>
    <div v-if="!rows.length" class="ds-empty" aria-live="polite"><LoaderCircle v-if="loading" class="animate-spin" />
      <template v-else><ListChecks /><p>{{ error || (filtered ? '没有匹配的任务' : '暂无采集任务') }}</p>
        <Button v-if="error || filtered" variant="outline" size="sm" @click="error ? load() : reset()">{{ error ? '重新加载' : '清除筛选' }}</Button>
      </template>
    </div>
    <footer v-else class="ds-pager mt-auto border-t">
      <div class="flex items-center gap-3 text-muted-foreground">共 {{ count(total) }} 个
        <label class="run-select"><select v-model.number="size" aria-label="每页条数"><option v-for="n in [10,20,50,100]" :key="n" :value="n">{{ n }} 个 / 页</option></select><ChevronDown /></label>
      </div><Pager :total="total" :size="size" :page="page" @change="page = $event" />
    </footer>
  </section>
  <DatasetDrawer v-if="dataset" :id="dataset" @close="dataset = ''" />
  <TaskDrawer v-if="detail" :id="detail" :scheduler="options?.scheduler" :environment="options?.environment" :suspended="!!run" @close="detail = ''" @execute="ask($event, '立即执行')" @view="run = $event" />
  <RunDrawer v-if="run" :key="run" :id="run" @close="run = ''; load()" @changed="changed" />
  <TaskConfirm v-if="pending" v-bind="pending" :busy="busy" :error="actionError" @close="pending = undefined" @confirm="confirm" />
</template>
