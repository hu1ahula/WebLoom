<script setup lang="ts">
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
  <section class="surface data-page" aria-label="数据浏览器">
    <header class="data-toolbar">
      <div class="data-filters">
        <Picker label="选择数据集" path="datasets" dataset :selected="dataset" @choose="choose" />
        <template v-if="dataset">
          <Picker label="全部任务" :path="`${base}/tasks`" :selected="task" @choose="task = $event" />
          <Picker label="全部执行" :path="`${base}/runs`" :selected="run" :task-id="task?.id" @choose="run = $event" />
          <label class="data-select" :class="{ chosen: dates.range }"><select v-model="dates.range" aria-label="提交时间范围">
            <option value="">全部时间</option><option value="1">今天</option><option value="7">最近 7 天</option><option value="30">最近 30 天</option><option value="custom">自定义</option>
          </select><ChevronDown /></label>
        </template>
      </div>
      <div v-if="dates.range === 'custom'" class="data-dates">
        <input v-model="dates.start" type="date" :max="dates.end" aria-label="开始日期"/>至<input v-model="dates.end" type="date" :min="dates.start" aria-label="结束日期"/>
      </div>
      <div v-if="dataset" class="data-tools">
        <label class="data-search"><Search /><input v-model="search" type="text" aria-label="搜索数据内容" placeholder="搜索数据内容" maxlength="200" @keydown.enter="refresh"/>
          <button v-if="search" aria-label="清空搜索" @click="search = ''"><X /></button>
        </label>
        <button v-if="filtered" class="reset-data" @click="reset">重置</button>
        <FieldMenu v-model="columns" :dataset="dataset" />
        <ExportMenu :base="base" :params="params ?? ''" :size="size" :page="page" :columns="columns" :disabled="!rows.length || loading || !!error || keyword !== search.trim()" />
        <button class="data-action refresh-data" aria-label="刷新数据" title="刷新数据" :disabled="loading || params == null" @click="refresh"><RefreshCw :class="{ 'animate-spin': loading }" /></button>
      </div>
    </header>
    <p v-if="error && rows.length" role="alert" class="mx-5 mb-3 text-red-500">{{ error }}，当前保留上次结果</p>
    <DataTable v-if="rows.length" :rows="rows" :visible="visible" :columns="columns" />
    <div v-else class="data-empty" aria-live="polite">
      <LoaderCircle v-if="loading" class="size-6 animate-spin text-muted-foreground" aria-label="正在加载数据" />
      <template v-else>
        <TableProperties class="size-6 text-muted-foreground"/>
        <h3 class="text-sm font-medium">{{ error || (!dataset ? '暂无数据集' : params == null ? '请选择有效的起止日期' : filtered ? '没有匹配的数据' : '该数据集暂无入库记录') }}</h3>
        <Button size="sm" variant="outline" @click="error || !filtered ? refresh() : reset()">{{ error ? '重新加载' : filtered ? '清除筛选' : '刷新' }}</Button>
      </template>
    </div>
    <footer v-if="rows.length">
      <div class="flex items-center gap-3 text-muted-foreground">共 {{ count(total) }} 条
        <label class="data-select"><select v-model.number="size" aria-label="每页条数"><option v-for="n in [10,20,50,100]" :key="n" :value="n">{{ n }} 条 / 页</option></select><ChevronDown /></label>
      </div>
      <Pager :total="total" :size="size" :page="page" @change="page = $event" />
    </footer>
  </section>
</template>
