<script setup lang="ts">
import { t } from '@/i18n'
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
const today = computed(() => new Date(now.value))
function created(value: string) {
  const date = new Date(value)
  if (date.toDateString() === today.value.toDateString()) return dateTime(value, 'time')
  return dateTime(value, date.getFullYear() === today.value.getFullYear() ? 'recent' : 'date')
}
</script>

<template>
  <section class="surface run-list flex flex-1 flex-col" :aria-label="t('runs.listTitle')">
    <form class="run-filters" @submit.prevent="refresh">
      <button v-if="taskId" type="button" class="flex items-center gap-1 rounded-lg bg-accent px-3 py-2" :title="taskId" :aria-label="t('runs.clearTask')" @click="clearTask">{{ t('runs.forTask', { id: shortId(taskId) }) }} <X class="size-3.5" /></button>
      <label class="run-search">
        <Search class="size-4 shrink-0 text-muted-foreground" />
        <input v-model="search" maxlength="200" :aria-label="t('runs.search')" :placeholder="t('runs.search')" class="min-w-0 flex-1 bg-transparent outline-none" />
        <button v-if="search" type="button" :aria-label="t('common.clear')" @click="search = ''"><X class="size-4" /></button>
      </label>
      <div class="run-options">
        <label class="run-select"><select v-model="filters.status" :aria-label="t('runs.status')" :class="{ chosen: filters.status }">
          <option value="">{{ t('common.allStatuses') }}</option><option v-for="(name, key) in statuses" :key="key" :value="key">{{ t(name) }}</option>
        </select><ChevronDown /></label>
        <label class="run-select"><select v-model="filters.triggerType" :aria-label="t('runs.trigger')" :class="{ chosen: filters.triggerType }">
          <option value="">{{ t('runs.trigger') }}</option><option v-for="(name, key) in triggers" :key="key" :value="key">{{ t(name) }}</option>
        </select><ChevronDown /></label>
        <label class="run-select"><select v-model="filters.range" :aria-label="finished ? t('runs.finishRange') : t('runs.createdRange')" :class="{ chosen: filters.range }">
          <option v-if="filters.range==='overview'" value="overview">{{ t('runs.overviewRange') }}</option>
          <option value="">{{ t('common.allTime') }}</option><option value="1">{{ t('common.today') }}</option><option value="7">{{ t('common.lastWeek') }}</option><option value="30">{{ t('common.lastMonth') }}</option><option value="custom">{{ t('common.custom') }}</option>
        </select><ChevronDown /></label>
        <button v-if="filtered" type="button" class="run-reset" @click="reset">{{ t('common.reset') }}</button>
      </div>
      <div class="run-refresh">
        <button type="button" role="switch" :aria-checked="auto" :title="t('runs.autoHint')" @click="auto = !auto">
          <span class="auto-switch" /><span>{{ t('common.auto') }}</span>
        </button>
        <Button type="button" size="icon-sm" variant="ghost" :disabled="loading" :aria-label="t('runs.refreshList')" :title="updated ? t('runs.lastUpdated', { time: dateTime(updated, 'time') }) : t('runs.refreshList')" @click="refresh">
          <RefreshCw class="size-[15px]" :class="{ 'animate-spin': loading }" />
        </Button>
      </div>
      <div v-if="filters.range==='overview' && linked" class="run-dates flex-wrap break-all">
        {{ finished ? t('runs.ended') : t('runs.created') }} · {{ linked.from }} {{ t('common.to') }} {{ linked.to }} {{ t('runs.exclusive') }}</div>
      <div v-if="filters.range === 'custom'" class="run-dates">
        <input v-model="filters.start" type="date" class="run-input" :aria-label="t('common.startDate')" :max="filters.end" />{{ t('common.to') }}
        <input v-model="filters.end" type="date" class="run-input" :aria-label="t('common.endDate')" :min="filters.start" />
        <span v-if="!rangeValid">{{ t('overview.invalidDates') }}</span>
      </div>
    </form>
    <div v-if="error && rows.length" class="mx-5 mb-3 text-sm text-red-500" role="alert">{{ t('common.previousResult', { error }) }}</div>
    <div class="run-table-wrap">
      <table class="run-table">
        <thead><tr>
          <th class="task-cell">{{ t('tasks.name') }}</th><th class="status-cell">{{ t('common.status') }}</th><th class="model-cell">{{ t('common.model') }}</th>
          <th class="number records-cell" :title="t('runs.workerCount')">{{ t('common.submitted') }}</th>
          <th class="number tokens-cell">Token<span class="compact-label"> {{ t('runs.costColumn') }}</span></th><th class="number cost-cell" :title="t('overview.cost')">{{ t('common.cost') }}</th>
          <th class="number duration-cell">{{ t('common.duration') }}</th><th class="number date-cell">{{ finished ? t('runs.ended') : t('runs.created') }}</th>
          <th class="action-cell"><span class="sr-only">{{ t('common.operations') }}</span></th>
        </tr></thead>
        <tbody>
          <tr v-for="row in rows" :key="row.id" @click="openRow(row.id)">
            <td class="task-cell">
              <button class="task-name" :title="row.taskName" @click.stop="selected = row.id">{{ row.taskName || shortId(row.taskId) }}</button>
              <div class="task-meta"><span>{{ t(triggers[row.triggerType]) }}</span><RunId :id="row.id" /></div>
            </td>
            <td class="status-cell"><StatusBadge :status="row.status" /><small v-if="row.status === 'queued'">{{ t('runs.priorityLabel', { priority: row.priority }) }}</small></td>
            <td class="model-cell"><span class="block truncate" :title="row.result.model">{{ row.result.model || '—' }}</span></td>
            <td class="number records-cell" :data-label="t('common.submitted')">{{ count(records(row)) }}</td>
            <td class="number tokens-cell" data-label="Token">{{ count(tokens(row)) }}<small class="compact-cost">{{ cost(row) }}</small></td>
            <td class="number cost-cell" :data-label="t('common.cost')">{{ cost(row) }}</td>
            <td class="number duration-cell" :data-label="t('common.duration')">{{ duration(row, now) }}</td>
            <td class="number date-cell"><time v-if="finished && row.finishedAt" :datetime="row.finishedAt" :title="dateTime(row.finishedAt)">{{ created(row.finishedAt) }}</time><time v-else :datetime="row.createdAt" :title="dateTime(row.createdAt)">{{ created(row.createdAt) }}</time></td>
            <td class="action-cell" @click.stop>
              <RunActions :run="row" compact @view="selected = row.id" @changed="changed" />
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="!rows.length" class="grid min-h-72 flex-1 place-items-center p-5 text-center" aria-live="polite">
      <LoaderCircle v-if="loading" :aria-label="t('runs.loadingList')" class="size-6 animate-spin text-muted-foreground" />
      <div v-else>
        <History class="mx-auto mb-4 size-6 text-muted-foreground" />
        <h3 class="text-sm font-medium">{{ error || (!rangeValid ? t('common.selectDates') : filtered ? t('runs.noMatches') : t('runs.empty')) }}</h3>
        <Button v-if="error || filtered" variant="outline" size="sm" class="mt-4" @click="error ? refresh() : reset()">{{ error ? t('common.reload') : t('common.clearFilters') }}</Button>
      </div>
    </div>
    <footer v-if="rows.length" class="mt-auto flex flex-wrap items-center justify-between gap-3 border-t px-4 py-4 sm:px-6">
      <div class="flex items-center gap-3 text-[13px] text-muted-foreground">
        {{ t('common.totalRecords', { count: count(total) }) }}
        <label class="run-select"><select v-model.number="size" :aria-label="t('common.pageSize')"><option v-for="n in [10,20,50,100]" :key="n" :value="n">{{ t('common.rowsPerPage', { count: n }) }}</option></select><ChevronDown /></label>
      </div>
      <Pager :total="total" :size="size" :page="page" @change="page = $event" />
    </footer>
  </section>
  <RunDrawer v-if="selected" :key="selected" :id="selected" @close="selected = ''" @changed="changed" />
</template>
