<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronDown, History, LoaderCircle, RefreshCw, Search, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { useRunList } from '@/runs/useRunList'
import { cost, count, dateTime, duration, records, shortId, statuses, tokens, triggers } from '@/runs/model'
import RunDrawer from '@/runs/RunDrawer.vue'
import RunActions from '@/runs/RunActions.vue'
import RunId from '@/runs/RunId.vue'
import StatusBadge from '@/runs/StatusBadge.vue'
import Pager from '@/runs/Pager.vue'
import '@/runs/runs.css'

const { linked, finished, taskId, clearTask, filters, search, filtered, reset, rows, total, size, page, loading, error, auto, updated, refresh, now, rangeValid } = useRunList()
const selected = ref('')
function changed(newId?: string) {
  if (newId) selected.value = newId
  refresh()
}
function openRow(id: string) {
  if (!window.getSelection()?.toString()) selected.value = id
}
const today = computed(() => dateTime(new Date(now.value).toISOString()).slice(0, 10))
function created(value: string) {
  const stamp = dateTime(value)
  if (stamp.startsWith(today.value)) return stamp.slice(11)
  return stamp.slice(0, 4) === today.value.slice(0, 4) ? stamp.slice(5, 16) : stamp.slice(0, 10)
}
</script>

<template>
  <section class="surface run-list flex flex-1 flex-col" aria-label="执行列表">
    <form class="run-filters" @submit.prevent="refresh">
      <button v-if="taskId" type="button" class="flex items-center gap-1 rounded-lg bg-accent px-3 py-2" :title="taskId" aria-label="清除任务筛选" @click="clearTask">任务 {{ shortId(taskId) }} <X class="size-3.5" /></button>
      <label class="run-search">
        <Search class="size-4 shrink-0 text-muted-foreground" />
        <input v-model="search" maxlength="200" aria-label="搜索任务名称或 Run ID" placeholder="搜索任务名称或 Run ID" class="min-w-0 flex-1 bg-transparent outline-none" />
        <button v-if="search" type="button" aria-label="清空搜索" @click="search = ''"><X class="size-4" /></button>
      </label>
      <div class="run-options">
        <label class="run-select"><select v-model="filters.status" aria-label="执行状态" :class="{ chosen: filters.status }">
          <option value="">全部状态</option><option v-for="(name, key) in statuses" :key="key" :value="key">{{ name }}</option>
        </select><ChevronDown /></label>
        <label class="run-select"><select v-model="filters.triggerType" aria-label="触发方式" :class="{ chosen: filters.triggerType }">
          <option value="">触发方式</option><option v-for="(name, key) in triggers" :key="key" :value="key">{{ name }}</option>
        </select><ChevronDown /></label>
        <label class="run-select"><select v-model="filters.range" :aria-label="finished ? '结束时间范围' : '创建时间范围'" :class="{ chosen: filters.range }">
          <option v-if="filters.range==='overview'" value="overview">概览时段</option>
          <option value="">全部时间</option><option value="1">今天</option><option value="7">最近 7 天</option><option value="30">最近 30 天</option><option value="custom">自定义</option>
        </select><ChevronDown /></label>
        <button v-if="filtered" type="button" class="run-reset" @click="reset">重置</button>
      </div>
      <div class="run-refresh">
        <button type="button" role="switch" :aria-checked="auto" title="每 5 秒刷新一次" @click="auto = !auto">
          <span class="auto-switch" /><span>自动刷新</span>
        </button>
        <Button type="button" size="icon-sm" variant="ghost" :disabled="loading" aria-label="刷新列表" :title="updated ? `刷新列表 · 上次更新 ${updated}` : '刷新列表'" @click="refresh">
          <RefreshCw class="size-[15px]" :class="{ 'animate-spin': loading }" />
        </Button>
      </div>
      <div v-if="filters.range==='overview' && linked" class="run-dates flex-wrap break-all">
        {{ finished ? '结束时间' : '创建时间' }}：{{ linked.from }} 至 {{ linked.to }}（不含）
      </div>
      <div v-if="filters.range === 'custom'" class="run-dates">
        <input v-model="filters.start" type="date" class="run-input" aria-label="开始日期" :max="filters.end" />至
        <input v-model="filters.end" type="date" class="run-input" aria-label="结束日期" :min="filters.start" />
        <span v-if="!rangeValid">请选择有效的起止日期</span>
      </div>
    </form>
    <div v-if="error && rows.length" class="mx-5 mb-3 text-sm text-red-500" role="alert">{{ error }}，当前保留上次结果</div>
    <div class="run-table-wrap">
      <table class="run-table">
        <thead><tr>
          <th class="task-cell">任务名称</th><th class="status-cell">状态</th><th class="model-cell">模型</th>
          <th class="number records-cell" title="Worker 确认提交的记录数">已提交</th>
          <th class="number tokens-cell">Token<span class="compact-label"> / 费用</span></th><th class="number cost-cell" title="估算费用">费用</th>
          <th class="number duration-cell">耗时</th><th class="number date-cell">{{ finished ? '结束时间' : '创建时间' }}</th>
          <th class="action-cell"><span class="sr-only">操作</span></th>
        </tr></thead>
        <tbody>
          <tr v-for="row in rows" :key="row.id" @click="openRow(row.id)">
            <td class="task-cell">
              <button class="task-name" :title="row.taskName" @click.stop="selected = row.id">{{ row.taskName || shortId(row.taskId) }}</button>
              <div class="task-meta"><span>{{ triggers[row.triggerType] }}</span><RunId :id="row.id" /></div>
            </td>
            <td class="status-cell"><StatusBadge :status="row.status" /><small v-if="row.status === 'queued'">优先级 {{ row.priority }}</small></td>
            <td class="model-cell"><span class="block truncate" :title="row.result.model">{{ row.result.model || '—' }}</span></td>
            <td class="number records-cell" data-label="已提交">{{ count(records(row)) }}</td>
            <td class="number tokens-cell" data-label="Token">{{ count(tokens(row)) }}<small class="compact-cost">{{ cost(row) }}</small></td>
            <td class="number cost-cell" data-label="费用">{{ cost(row) }}</td>
            <td class="number duration-cell" data-label="耗时">{{ duration(row, now) }}</td>
            <td class="number date-cell"><time v-if="finished && row.finishedAt" :datetime="row.finishedAt" :title="dateTime(row.finishedAt)">{{ created(row.finishedAt) }}</time><time v-else :datetime="row.createdAt" :title="dateTime(row.createdAt)">{{ created(row.createdAt) }}</time></td>
            <td class="action-cell" @click.stop>
              <RunActions :run="row" compact @view="selected = row.id" @changed="changed" />
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="!rows.length" class="grid min-h-72 flex-1 place-items-center p-5 text-center" aria-live="polite">
      <LoaderCircle v-if="loading" aria-label="正在加载执行记录" class="size-6 animate-spin text-muted-foreground" />
      <div v-else>
        <History class="mx-auto mb-4 size-6 text-muted-foreground" />
        <h3 class="text-sm font-medium">{{ error || (!rangeValid ? '请选择起止日期' : filtered ? '没有匹配的执行记录' : '暂无执行记录') }}</h3>
        <Button v-if="error || filtered" variant="outline" size="sm" class="mt-4" @click="error ? refresh() : reset()">{{ error ? '重新加载' : '清除筛选' }}</Button>
      </div>
    </div>
    <footer v-if="rows.length" class="mt-auto flex flex-wrap items-center justify-between gap-3 border-t px-4 py-4 sm:px-6">
      <div class="flex items-center gap-3 text-[13px] text-muted-foreground">
        共 {{ count(total) }} 条
        <label class="run-select"><select v-model.number="size" aria-label="每页条数"><option v-for="n in [10,20,50,100]" :key="n" :value="n">{{ n }} 条 / 页</option></select><ChevronDown /></label>
      </div>
      <Pager :total="total" :size="size" :page="page" @change="page = $event" />
    </footer>
  </section>
  <RunDrawer v-if="selected" :key="selected" :id="selected" @close="selected = ''" @changed="changed" />
</template>
