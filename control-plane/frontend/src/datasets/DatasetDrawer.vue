<script setup lang="ts">
import { t, useNotice } from '@/i18n'
import { ref, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { DialogTitle } from 'reka-ui'
import { Copy, LoaderCircle, Pencil, TableProperties, X } from '@lucide/vue'
import DetailDrawer from '@/components/DetailDrawer.vue'
import DetailTabs from '@/components/DetailTabs.vue'
import { Button } from '@/components/ui/button'
import { api, message } from '@/lib/api'
import { dateTime } from '@/runs/model'
import RunId from '@/runs/RunId.vue'
import Pager from '@/runs/Pager.vue'
import { copyLink, dataLink, keys, rows, type Dataset, type Task } from './model'

const props = defineProps<{ id: string }>()
const emit = defineEmits<{ close: [] }>()
const router = useRouter()
const ds = shallowRef<Dataset>(), tasks = shallowRef<Task[]>([])
const tab = ref<'fields' | 'tasks'>('fields')
const loading = ref(false), error = useNotice(), page = ref(1), retry = ref(0)
const size = 10
watch([tab,page,retry], async (_, __, cleanup) => {
  error.value = ''
  if (ds.value && tab.value === 'fields') { loading.value = false; return }
  const ctrl = new AbortController()
  cleanup(() => ctrl.abort())
  loading.value = true
  const path = `datasets/${props.id}`
  try {
    if (!ds.value) ds.value = await api<Dataset>(path, { signal: ctrl.signal })
    else {
      const list = await api<Task[]>(`${path}/tasks?limit=${size}&offset=${(page.value-1)*size}`, { signal: ctrl.signal })
      if (ctrl.signal.aborted) return
      if (!list.length && page.value > 1) { page.value = 1; return }
      tasks.value = list
      ds.value = { ...ds.value, taskCount: list[0]?.totalCount ?? 0 }
    }
  } catch (e) { if (!ctrl.signal.aborted) error.value = () => message(e) }
  finally { if (!ctrl.signal.aborted) loading.value = false }
}, { immediate: true })
</script>
<template>
  <DetailDrawer v-slot="{ close }" class="ds-drawer" @close="emit('close')">
      <header class="flex items-start justify-between gap-3 px-5 pt-5 sm:px-7 sm:pt-7">
        <div class="min-w-0"><DialogTitle class="text-lg font-semibold break-all sm:text-xl">{{ ds?.name ?? t('datasets.details') }}</DialogTitle>
          <RunId :id="id" :label="t('datasets.id')" full class="mt-2" />
        </div>
        <Button variant="ghost" size="icon-sm" :aria-label="t('datasets.close')" @click="close"><X class="size-5" /></Button>
      </header>
      <template v-if="ds">
        <div class="px-5 py-5 sm:px-7">
          <p class="max-h-[18dvh] overflow-auto text-sm break-words whitespace-pre-wrap">{{ ds.description }}</p>
          <div class="mt-4 flex flex-wrap gap-x-6 gap-y-2 text-xs text-muted-foreground tabular-nums"><span>{{ t('common.createdAt', { time: dateTime(ds.createdAt) }) }}</span><span>{{ t('common.updatedAt', { time: dateTime(ds.updatedAt) }) }}</span></div>
        </div>
        <DetailTabs :active="tab" :aria-label="t('datasets.contents')">
          <button :aria-pressed="tab === 'fields'" @click="tab = 'fields'">{{ t('datasets.fieldCount', { count: keys(ds.jsonSchema).length }) }}</button>
          <button :aria-pressed="tab === 'tasks'" @click="tab = 'tasks'">{{ t('datasets.taskCount', { count: ds.taskCount }) }}</button>
        </DetailTabs>
      </template>
      <div class="min-h-0 flex-1 overflow-auto px-5 sm:px-7">
        <div v-if="error" role="alert" class="ds-empty">{{ error }}<Button variant="outline" size="sm" @click="retry++">{{ t('common.retry') }}</Button></div>
        <div v-else-if="loading" class="ds-empty"><LoaderCircle class="animate-spin" /></div>
        <table v-else-if="ds && tab === 'fields'" class="ds-table ds-schema">
          <thead><tr><th>{{ t('datasets.fieldName') }}</th><th>{{ t('common.type') }}</th><th>{{ t('common.required') }}</th><th>{{ t('datasets.description') }}</th></tr></thead>
          <tbody><tr v-for="f in rows(ds.jsonSchema)" :key="f.path"><td :style="{paddingLeft: `${Math.min(f.depth,4)*7}px`}">{{ f.node.title || f.path }}<small v-if="f.node.title">{{ f.path }}</small></td>
            <td>{{ f.type }}</td><td>{{ f.required ? t('common.yes') : t('common.no') }}</td><td class="text-muted-foreground">{{ f.node.description || '—' }}</td>
          </tr></tbody>
        </table>
        <template v-else-if="ds && tasks.length">
          <div v-for="item in tasks" :key="item.id" class="flex items-center justify-between gap-4 border-b py-4 text-sm">
            <div class="min-w-0 break-all">{{ item.name }}<small class="mt-1 block text-muted-foreground">{{ t('common.createdAt', { time: dateTime(item.createdAt) }) }}</small></div>
            <span class="shrink-0 text-xs text-muted-foreground">{{ item.enabled ? t('common.enabled') : t('common.disabled') }}</span>
          </div>
          <Pager v-if="ds.taskCount > size" class="my-5 justify-center" :size="size" :page="page" :total="ds.taskCount" @change="page = $event" />
        </template>
        <p v-else class="ds-empty">{{ t('datasets.noTasks') }}</p>
      </div>
      <footer v-if="ds" class="flex flex-wrap items-center justify-end gap-2 border-t p-4 sm:px-7">
        <Button size="sm" variant="ghost" class="mr-auto" @click="router.push(dataLink(id))"><TableProperties />{{ t('datasets.view') }}</Button>
        <Button size="sm" variant="outline" @click="router.push(copyLink(id))"><Copy />{{ t('common.copy') }}</Button>
        <Button size="sm" variant="secondary" @click="router.push(`/datasets/${id}/edit`)"><Pencil />{{ t('common.edit') }}</Button>
      </footer>
  </DetailDrawer>
</template>
