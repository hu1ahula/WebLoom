<script setup lang="ts">
import { t, useNotice } from '@/i18n'
import { computed, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import { RefreshCw } from '@lucide/vue'
import { parse } from 'lossless-json'
import { Button } from '@/components/ui/button'
import DataTable from '@/data/DataTable.vue'
import { defaults, stamp, type Column, type Dataset, type Row } from '@/data/model'
import '@/data/data.css'
import { api, message, request } from '@/lib/api'
import { active, count, records, type RunDetail } from './model'
import Pager from './Pager.vue'

const props = defineProps<{ run: RunDetail }>()
const size = 20
const pages = shallowRef<{ page: number; items: Row[] }[]>([])
const rows = computed(() => pages.value.flatMap(p => p.items))
const offset = computed(() => ((pages.value[0]?.page ?? 1) - 1) * size)
const page = ref(1), total = ref<number>(), loading = ref(false), error = useNotice()
const output = props.run.taskSnapshot.output
const fields = ref<Column[]>(output?.jsonSchema ? defaults({ jsonSchema: output.jsonSchema })
  : [...(output?.fields ?? []), stamp].map(f => ({ ...f, visible: true })))
// Include keys observed in the current window even for incomplete historical snapshots.
const columns = computed<Column[]>(previous => {
  const known = new Set(fields.value.map(f => f.name))
  const extra = new Set<string>()
  for (const row of rows.value) {
    for (const name of Object.keys(row.data)) if (!known.has(name)) extra.add(name)
  }
  if (!extra.size) return fields.value
  const prior = new Map(previous?.map(c => [c.name, c]))
  const additional = [...extra].map(name => prior.get(name) ?? reactive({ name, type: 'string', description: '', visible: true }))
  return [...fields.value.slice(0, -1), ...additional, fields.value.at(-1)!]
})

// Worker snapshots omit display labels and order. Only modern snapshots have an unambiguous dataset ID.
const metadata = new AbortController()
if (output?.jsonSchema && output.datasetId && /^[a-f\d-]{36}$/i.test(output.datasetId)) {
  api<Dataset>(`datasets/${output.datasetId}`, { signal: metadata.signal }).then(ds => {
    const widths = new Map(fields.value.map(c => [c.name, c.width]))
    fields.value = defaults(ds).map(c => ({ ...c, width: widths.get(c.name) }))
  }).catch(() => { /* The snapshot and actual records remain readable without display metadata. */ })
}

let current: AbortController | undefined
let retry: () => void
async function load(target: number, direction: -1 | 0 | 1 = 0) {
  current?.abort()
  const { signal } = current = new AbortController()
  loading.value = true
  error.value = ''
  try {
    const response = await request(`runs/${props.run.id}/records?limit=${size}&offset=${(target - 1) * size}`, { signal })
    const result = parse(await response.text()) as { total: unknown; items: Row[] }
    if (signal.aborted) return
    total.value = Number(result.total)
    const chunk = { page: target, items: result.items }
    if (!direction) {
      if (!chunk.items.length && target > 1) return load(1)
      pages.value = [chunk]
      page.value = target
    } else if (chunk.items.length && Math.abs(target - page.value) <= 2) {
      // Bound both the rendered cells and the retained JSON, even on very large runs.
      pages.value = direction > 0 ? [...pages.value.slice(-2), chunk] : [chunk, ...pages.value.slice(0, 2)]
    }
  } catch (e) {
    if (signal.aborted) return
    error.value = () => message(e)
    retry = () => load(target, direction)
  } finally { if (!signal.aborted) loading.value = false }
}
function viewport(index: number, edge: -1 | 0 | 1) {
  page.value = Math.floor(index / size) + 1
  if (!edge || loading.value || error.value) return
  const target = pages.value.at(edge > 0 ? -1 : 0)!.page + edge
  if (target > 0 && (target - 1) * size < (total.value ?? 0)) void load(target, edge)
}
watch(() => active(props.run.status), () => load(page.value), { immediate: true })
onUnmounted(() => { current?.abort(); metadata.abort() })
</script>

<template>
  <section class="data-page run-records" :aria-label="t('runs.stored')" :aria-busy="loading">
    <div class="mb-3 flex items-center justify-between gap-2 tabular-nums">
      <span class="text-xs text-balance sm:text-[13px]">{{ t('runs.totals', { submitted: count(records(run)), stored: count(total) }) }}</span>
      <Button size="icon-sm" variant="outline" :aria-label="t('runs.refreshRecords')" :disabled="loading" @click="load(page)">
        <RefreshCw :class="{ 'animate-spin': loading }" />
      </Button>
    </div>
    <p v-if="error" role="alert" class="mb-2 text-red-500">{{ error }} <Button size="sm" variant="outline" @click="retry()">{{ t('common.retry') }}</Button></p>
    <template v-if="rows.length">
      <DataTable :rows="rows" :offset="offset" :detail-fields="columns" :visible="columns" @viewport="viewport" />
      <Pager v-if="total && total > size" class="mt-3 justify-center" :page="page" :size="size" :total="total" @change="load($event)" />
    </template>
    <p v-else-if="!error" class="run-note">{{ loading ? t('common.loading') : t('runs.noRecords') }}</p>
  </section>
</template>

<style scoped>
.run-records { height: 100%; min-height: 230px; --inset: 14px; }
.run-records :deep(.data-scroll) {
  min-height: 100px; max-height: 760px; border: 1px solid var(--border); border-radius: 12px;
  overscroll-behavior: contain; overflow-anchor: none;
}
.run-records :deep(.data-table) { position: relative; }
.run-records :deep(.data-table th) { height: 36px; border-top: 0; }
.run-records :deep(.cell) { height: 38px; }
.run-records :deep(.data-detail > div) { padding-inline: 14px; }
.run-records :deep(.data-toast) { position: absolute; bottom: 72px; }
</style>
