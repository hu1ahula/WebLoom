<script setup lang="ts">
import { ref, watch } from 'vue'
import { PopoverRoot, PopoverTrigger, PopoverContent, PopoverPortal } from 'reka-ui'
import { Check, ChevronDown, Database, Search } from '@lucide/vue'
import { api, message } from '@/lib/api'
import { choiceName, type Choice } from './model'

const props = defineProps<{ label: string; path: string; selected?: Choice; taskId?: string; dataset?: boolean }>()
const emit = defineEmits<{ choose: [v?: Choice] }>()
const open = ref(false), loading = ref(false), more = ref(false)
const search = ref(''), error = ref('')
const rows = ref<Choice[]>([])
const limit = 30
function pick(item?: Choice) {
  open.value = false
  emit('choose', item)
}
const offset = ref(0)
watch([open, search, () => props.path, () => props.taskId], () => { offset.value = 0; rows.value = [] }, { flush: 'sync' })
watch([open, search, offset, () => props.path, () => props.taskId], (_, __, cleanup) => {
  if (!open.value) { search.value = ''; return }
  loading.value = true
  error.value = ''
  const ctrl = new AbortController()
  const timer = setTimeout(async () => {
    const query = new URLSearchParams({ limit: String(limit + 1), offset: String(offset.value), q: search.value.trim() })
    if (props.taskId) query.set('taskId', props.taskId)
    try {
      const data = await api<Choice[]>(`${props.path}?${query}`, { signal: ctrl.signal })
      if (ctrl.signal.aborted) return
      rows.value.push(...data.slice(0, limit))
      more.value = data.length > limit
    } catch (e) { if (!ctrl.signal.aborted) error.value = message(e) }
    finally { if (!ctrl.signal.aborted) loading.value = false }
  }, search.value && !offset.value ? 220 : 0)
  cleanup(() => { clearTimeout(timer); ctrl.abort() })
})
</script>
<template>
  <PopoverRoot v-model:open="open">
    <PopoverTrigger class="pick-data" :class="{ primary: dataset, chosen: selected }" :aria-label="label" :title="selected && choiceName(selected)">
      <Database v-if="dataset" class="size-[17px] text-primary" />
      <span class="truncate">{{ selected ? choiceName(selected) : label }}</span><ChevronDown class="size-3.5" />
    </PopoverTrigger>
    <PopoverPortal>
      <PopoverContent class="data-panel data-picker" :aria-label="label" align="start" :side-offset="6" :collision-padding="12">
        <label class="data-search"><Search /><input v-model="search" :placeholder="label === '全部执行' ? '搜索执行 ID' : '搜索名称'" :aria-label="`搜索${label}`" maxlength="200"/></label>
        <div class="pick-results">
          <button v-if="!dataset" @click="pick()">{{ label }}<Check v-if="!selected" /></button>
          <button v-for="item in rows" :key="item.id" :title="item.id" @click="pick(item)"><span>{{ choiceName(item) }}</span><Check v-if="item.id === selected?.id" /></button>
          <p v-if="loading">加载中…</p><p v-else-if="error" role="alert">{{ error }}</p>
          <button v-else-if="more" @click="offset += limit">加载更多</button><p v-else-if="!rows.length">暂无匹配项</p>
        </div>
      </PopoverContent>
    </PopoverPortal>
  </PopoverRoot>
</template>
