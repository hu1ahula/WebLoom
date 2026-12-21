<script setup lang="ts">
import { t } from '@/i18n'
import { ChevronDown, LoaderCircle, RefreshCw, Search, TableProperties, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import Pager from '@/runs/Pager.vue'
import { count } from '@/runs/model'
import Picker from '@/data/Picker.vue'
import FieldMenu from '@/data/FieldMenu.vue'
import ExportMenu from '@/data/ExportMenu.vue'
import DataTable from '@/data/DataTable.vue'
import { useData } from '@/data/useData'
import '@/data/data.css'

const { dataset, task, run, choose, columns, visible, dates, search, keyword, page, size, rows, total, params, base, filtered, loading, error, reset, refresh } = useData()
</script>
<template>
  <section class="surface data-page" :aria-label="t('data.explorer')">
    <header class="data-toolbar">
      <div class="data-filters">
        <Picker :label="t('data.select')" path="datasets" dataset :selected="dataset" @choose="choose" />
        <template v-if="dataset">
          <Picker :label="t('data.allTasks')" :path="`${base}/tasks`" :selected="task" @choose="task = $event" />
          <Picker :label="t('data.allRuns')" :path="`${base}/runs`" :selected="run" :task-id="task?.id" @choose="run = $event" />
          <label class="data-select" :class="{ chosen: dates.range }"><select v-model="dates.range" :aria-label="t('data.range')">
            <option value="">{{ t('common.allTime') }}</option><option value="1">{{ t('common.today') }}</option><option value="7">{{ t('common.lastWeek') }}</option><option value="30">{{ t('common.lastMonth') }}</option><option value="custom">{{ t('common.custom') }}</option>
          </select><ChevronDown /></label>
        </template>
      </div>
      <div v-if="dates.range === 'custom'" class="data-dates">
        <input v-model="dates.start" type="date" :max="dates.end" :aria-label="t('common.startDate')"/>{{ t('common.to') }}<input v-model="dates.end" type="date" :min="dates.start" :aria-label="t('common.endDate')"/>
      </div>
      <div v-if="dataset" class="data-tools">
        <label class="data-search"><Search /><input v-model="search" type="text" :aria-label="t('data.searchData')" :placeholder="t('data.searchData')" maxlength="200" @keydown.enter="refresh"/>
          <button v-if="search" :aria-label="t('common.clear')" @click="search = ''"><X /></button>
        </label>
        <button v-if="filtered" class="reset-data" @click="reset">{{ t('common.reset') }}</button>
        <FieldMenu v-model="columns" :dataset="dataset" />
        <ExportMenu :base="base" :params="params ?? ''" :size="size" :page="page" :columns="columns" :disabled="!rows.length || loading || !!error || keyword !== search.trim()" />
        <button class="data-action refresh-data" :aria-label="t('data.refresh')" :title="t('data.refresh')" :disabled="loading || params == null" @click="refresh"><RefreshCw :class="{ 'animate-spin': loading }" /></button>
      </div>
    </header>
    <p v-if="error && rows.length" role="alert" class="mx-5 mb-3 text-red-500">{{ t('common.previousResult', { error }) }}</p>
    <DataTable v-if="rows.length" :rows="rows" :visible="visible" :columns="columns" />
    <div v-else class="data-empty" aria-live="polite">
      <LoaderCircle v-if="loading" class="size-6 animate-spin text-muted-foreground" :aria-label="t('data.loading')" />
      <template v-else>
        <TableProperties class="size-6 text-muted-foreground"/>
        <h3 class="text-sm font-medium">{{ error || (!dataset ? t('datasets.empty') : params == null ? t('overview.invalidDates') : filtered ? t('data.none') : t('data.empty')) }}</h3>
        <Button size="sm" variant="outline" @click="error || !filtered ? refresh() : reset()">{{ error ? t('common.reload') : filtered ? t('common.clearFilters') : t('common.refresh') }}</Button>
      </template>
    </div>
    <footer v-if="rows.length">
      <div class="flex items-center gap-3 text-muted-foreground">{{ t('common.totalRecords', { count: count(total) }) }}
        <label class="data-select"><select v-model.number="size" :aria-label="t('common.pageSize')"><option v-for="n in [10,20,50,100]" :key="n" :value="n">{{ t('common.rowsPerPage', { count: n }) }}</option></select><ChevronDown /></label>
      </div>
      <Pager :total="total" :size="size" :page="page" @change="page = $event" />
    </footer>
  </section>
</template>
