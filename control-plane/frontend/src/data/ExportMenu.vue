<script setup lang="ts">
import { computed, ref } from 'vue'
import { Download } from '@lucide/vue'
import { PopoverRoot, PopoverTrigger, PopoverContent, PopoverPortal } from 'reka-ui'
import { Button } from '@/components/ui/button'
import { stamp, type Column } from './model'
import { useAuth } from '@/stores/auth'
const auth = useAuth()
const props = defineProps<{ base: string; params: string; size: number; page: number; columns: Column[]; disabled: boolean }>()
const open = ref(false), format = ref('csv'), scope = ref('all'), fields = ref('visible'), time = ref(false)
const target = ref<HTMLIFrameElement>()
const error = ref('')
function checkDownload() {
  if (!target.value?.hasAttribute('src') || target.value.contentDocument?.URL === 'about:blank') return
  // The iframe download bypasses the shared fetch handler, including its 401 handling.
  if (auth.session?.enabled) void auth.check()
  // A successful attachment never replaces the iframe document.
  error.value = '导出失败，请重试或缩小筛选范围'
  open.value = true
}
const url = computed(() => {
  const query = new URLSearchParams(props.params)
  query.set('format', format.value)
  query.set('scope', scope.value)
  if (scope.value === 'page') {
    query.set('limit', String(props.size))
    query.set('offset', String((props.page - 1) * props.size))
  }
  const keys = props.columns.filter(c => c.name === stamp.name ? time.value : fields.value === 'all' || c.visible).map(c => c.name)
  if (!keys.length) return ''
  query.set('fields', keys.join(','))
  return `/api/${props.base}/export?${query}`
})
function download() {
  if (!url.value || props.disabled || !target.value) return
  error.value = ''
  // Let the browser stream Content-Disposition attachments to disk, without
  // navigating away from the current filters on an HTTP error.
  target.value.src = url.value
  open.value = false
}
</script>
<template>
  <iframe ref="target" hidden title="数据下载" sandbox="allow-same-origin allow-downloads" @load="checkDownload" />
  <PopoverRoot v-model:open="open">
    <PopoverTrigger class="data-action" aria-label="导出数据" :disabled="disabled"><Download /><span>导出</span></PopoverTrigger>
    <PopoverPortal>
      <PopoverContent class="data-panel export-panel" aria-label="导出数据" align="end" :side-offset="7" :collision-padding="12">
        <strong class="font-medium">导出数据</strong>
        <label>文件格式<select v-model="format"><option value="csv">CSV</option><option value="jsonl">JSONL</option></select></label>
        <label>数据范围<select v-model="scope"><option value="all">全部筛选结果</option><option value="page">当前页</option></select></label>
        <label>导出字段<select v-model="fields"><option value="visible">当前显示字段</option><option value="all">全部字段</option></select></label>
        <label><input v-model="time" type="checkbox" />包含提交时间</label>
        <p v-if="error" role="alert" class="text-xs text-red-500">{{ error }}</p>
        <p v-if="!url" class="text-xs text-muted-foreground">请至少选择一个导出字段</p>
        <Button variant="secondary" size="sm" :disabled="disabled || !url" @click="download">下载 {{ format.toUpperCase() }}</Button>
      </PopoverContent>
    </PopoverPortal>
  </PopoverRoot>
</template>
