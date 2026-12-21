<script setup lang="ts">
import { t, useNotice } from '@/i18n'
import { onUnmounted, ref, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ChevronDown, Copy, Database, Ellipsis, LoaderCircle, LockKeyhole, PanelRight, Pencil, Plus, RefreshCw, Search, TableProperties, Trash2, X } from '@lucide/vue'
import { DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle, DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger } from 'reka-ui'
import { Button } from '@/components/ui/button'
import { api, ApiError, message } from '@/lib/api'
import { dateTime, count } from '@/runs/model'
import Pager from '@/runs/Pager.vue'
import DatasetDrawer from '@/datasets/DatasetDrawer.vue'
import { copyLink, dataLink, keys, type Dataset } from '@/datasets/model'
import '@/runs/runs.css'
import '@/datasets/datasets.css'

const router = useRouter()
const rows = shallowRef<Dataset[]>([])
const detail = ref(''), deleting = shallowRef<Dataset>()
const error = useNotice(), removeError = useNotice(), busy = ref(false), loading = ref(true)
const name = ref(''), search = ref(''), total = ref(0), size = ref(20), page = ref(1)
let current: AbortController | undefined
async function load(clear = false) {
  current?.abort()
  const { signal } = current = new AbortController()
  if (clear) { rows.value = []; total.value = 0 }
  error.value = ''
  loading.value = true
  const query = new URLSearchParams({ q: search.value, limit: String(size.value), offset: String((page.value-1)*size.value) })
  try {
    const items = await api<Dataset[]>(`datasets?${query}`, { signal })
    if (signal.aborted) return
    if (!items.length && page.value > 1) { page.value--; return }
    if (items.some(item => !item.jsonSchema)) { error.value = () => t('data.schemaMissing'); return }
    rows.value = items
    total.value = items[0]?.totalCount ?? 0
  } catch (e) { if (!signal.aborted) error.value = () => message(e) }
  finally { if (!signal.aborted) loading.value = false }
}
watch(name, (v, _, cleanup) => {
  const timer = setTimeout(() => { search.value = v.trim() }, 300)
  cleanup(() => clearTimeout(timer))
})
watch([search,size], () => { page.value = 1 }, { flush: 'sync' })
watch([page,size,search], () => load(true), { immediate: true })
onUnmounted(() => current?.abort())
async function remove() {
  if (busy.value || !deleting.value || deleting.value.locked) return
  busy.value = true
  removeError.value = ''
  try {
    await api(`datasets/${deleting.value.id}`, { method: 'DELETE' })
    deleting.value = undefined
    await load()
  } catch (e) {
    removeError.value = () => message(e)
    if (e instanceof ApiError && e.status === 409) {
      deleting.value = { ...deleting.value!, locked: true }
      await load()
    }
  } finally { busy.value = false }
}
</script>

<template>
  <section class="surface ds-list flex flex-1 flex-col" :aria-label="t('datasets.list')">
    <div class="ds-tools">
      <label class="run-search"><Search class="size-4 shrink-0 text-muted-foreground" />
        <input v-model="name" :aria-label="t('datasets.search')" maxlength="200" :placeholder="t('datasets.search')" class="min-w-0 flex-1 outline-none" />
        <button v-if="name" :aria-label="t('common.clear')" @click="name = ''"><X class="size-4" /></button>
      </label>
      <Button variant="ghost" size="icon-sm" class="ml-auto text-muted-foreground" :disabled="loading" :aria-label="t('datasets.refresh')" @click="load()"><RefreshCw :class="{ 'animate-spin': loading }" /></Button>
      <Button variant="secondary" size="sm" class="rounded-lg text-[13px]" @click="router.push('/datasets/new')"><Plus />{{ t('datasets.create') }}</Button>
    </div>
    <p v-if="error && rows.length" role="alert" class="mx-5 mb-3 text-sm text-red-500">{{ t('common.previousResult', { error }) }}</p>
    <table class="ds-table ds-index">
      <thead><tr><th>{{ t('datasets.datasetName') }}</th><th>{{ t('datasets.fieldTotal') }}</th><th>{{ t('datasets.linked') }}</th><th>{{ t('runs.created') }}</th><th><span class="sr-only">{{ t('common.operations') }}</span></th></tr></thead>
      <tbody><tr v-for="row in rows" :key="row.id" @click="detail = row.id">
        <td><div class="flex min-w-0 items-center gap-2"><button class="truncate font-medium" @click.stop="detail = row.id">{{ row.name }}</button>
          <LockKeyhole v-if="row.locked" class="size-3 shrink-0 text-muted-foreground" :aria-label="t('datasets.locked')" /></div>
          <p class="mt-1 truncate text-xs text-muted-foreground" :title="row.description">{{ row.description }}</p>
        </td>
        <td>{{ keys(row.jsonSchema).length }}</td><td>{{ row.taskCount }}</td><td class="text-muted-foreground">{{ dateTime(row.createdAt, 'short') }}</td>
        <td @click.stop>
          <DropdownMenuRoot><DropdownMenuTrigger as-child><Button variant="ghost" size="icon-sm" class="rounded-lg text-muted-foreground" :aria-label="t('common.moreFor', { name: row.name })"><Ellipsis /></Button></DropdownMenuTrigger>
            <DropdownMenuPortal><DropdownMenuContent class="run-menu ds-menu" align="end" :side-offset="4" :collision-padding="10">
              <DropdownMenuItem @select="detail = row.id"><PanelRight />{{ t('common.details') }}</DropdownMenuItem>
              <DropdownMenuItem @select="router.push(`/datasets/${row.id}/edit`)"><Pencil />{{ t('common.edit') }}</DropdownMenuItem>
              <DropdownMenuItem @select="router.push(copyLink(row.id))"><Copy />{{ t('common.copy') }}</DropdownMenuItem>
              <DropdownMenuItem @select="router.push(dataLink(row.id))"><TableProperties />{{ t('datasets.view') }}</DropdownMenuItem>
              <DropdownMenuItem :disabled="row.locked" class="text-red-500" :title="row.locked ? t('datasets.inUse') : ''" @select="removeError = ''; deleting = row"><Trash2 />{{ t('common.delete') }}</DropdownMenuItem>
            </DropdownMenuContent></DropdownMenuPortal>
          </DropdownMenuRoot>
        </td>
      </tr></tbody>
    </table>
    <div v-if="!rows.length" class="ds-empty" aria-live="polite">
      <LoaderCircle v-if="loading" class="animate-spin" />
      <template v-else><Database /><p>{{ error || (search ? t('datasets.noMatches') : t('datasets.empty')) }}</p>
        <Button v-if="error || search" variant="outline" size="sm" @click="error ? load() : name = ''">{{ error ? t('common.reload') : t('common.clearFilters') }}</Button>
      </template>
    </div>
    <footer v-else class="ds-pager mt-auto border-t">
      <div class="flex items-center gap-3 text-muted-foreground">{{ t('common.total', { count: count(total) }) }}
        <label class="run-select"><select v-model.number="size" :aria-label="t('common.pageSize')"><option v-for="n in [10,20,50,100]" :key="n" :value="n">{{ t('common.perPage', { count: n }) }}</option></select><ChevronDown /></label>
      </div>
      <Pager :total="total" :size="size" :page="page" @change="page = $event" />
    </footer>
  </section>
  <DatasetDrawer v-if="detail" :id="detail" @close="detail = ''" />
  <DialogRoot :open="!!deleting" @update:open="!$event && !busy && (deleting = undefined)">
    <DialogPortal><DialogOverlay class="overlay run-confirm-shade" />
      <DialogContent v-if="deleting" class="panel-modal run-confirm p-6">
        <DialogTitle class="text-lg font-semibold">{{ t('datasets.delete') }}</DialogTitle>
        <DialogDescription class="mt-3 text-sm break-all text-muted-foreground">{{ t('datasets.deleteNote', { name: deleting.name }) }}</DialogDescription>
        <p v-if="removeError" role="alert" class="mt-3 text-sm text-red-500">{{ removeError }}</p>
        <div class="mt-6 flex justify-end gap-2"><Button variant="outline" size="sm" :disabled="busy" @click="deleting = undefined">{{ t('common.cancel') }}</Button>
          <Button size="sm" class="bg-red-600 hover:bg-red-700" :disabled="busy || deleting.locked" @click="remove">{{ t('common.confirmDelete') }}</Button></div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
