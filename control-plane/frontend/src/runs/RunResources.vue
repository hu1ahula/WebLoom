<script setup lang="ts">
import { computed, onUnmounted, ref, shallowRef, watch } from 'vue'
import { Download, RefreshCw } from '@lucide/vue'
import { parse, stringify } from 'lossless-json'
import { Button } from '@/components/ui/button'
import { api, ApiError, message, request } from '@/lib/api'
import { active, count, dateTime, records, type RunDetail, type WorkerEvent } from './model'
import Pager from './Pager.vue'

interface Session { role: string; tool?: string; text?: string; isError?: boolean; stopReason?: string; truncated?: boolean }
interface Artifact { name: string; size: number }
interface RecordPage { total: number; items: { data: unknown; submittedAt: string }[] }
const props = defineProps<{ run: RunDetail; sink: string; events: WorkerEvent[]; tab: 'events' | 'session' | 'records' | 'artifacts' }>()
const live = computed(() => active(props.run.status))
const base = `runs/${props.run.id}/`
const page = ref(1)
const limit = 20
const history = shallowRef<WorkerEvent[]>([])
const session = shallowRef<Session[]>([])
const artifacts = shallowRef<Artifact[]>([])
const data = shallowRef<RecordPage>()
const loading = ref(false)
const more = ref(false)
const error = ref('')
const downloading = ref('')
const downloadError = ref('')
let current: AbortController | undefined
const downloadRequest = new AbortController()
const eventsShown = computed(() => live.value ? [...props.events].reverse() : history.value)
const notice = computed(() => {
  if (props.tab === 'session' && live.value) return '执行结束并归档后可查看脱敏会话摘要。'
  if (props.tab === 'records' && props.sink === 'local') return '本次执行使用本地提交，归档后可在「产物」下载 records.jsonl。'
  return ''
})
function describe(e: WorkerEvent) {
  if (e.receipt?.count) return `本批提交 ${e.receipt.count} 条，累计 ${e.receipt.total} 条`
  return e.error || e.reason || e.text || e.tool || e.model || e.sink || e.status || (e.turn ? `第 ${e.turn} 轮` : e.stopReason)
}
async function load() {
  current?.abort()
  if (notice.value || (props.tab === 'events' && live.value)) return
  const { signal } = current = new AbortController()
  loading.value = true
  error.value = ''
  const offset = (page.value - 1) * limit
  try {
    if (props.tab === 'records') {
      const response = await request(`${base}records?limit=${limit}&offset=${offset}`, { signal })
      // Preserve large integer fields when displaying arbitrary JSONB objects.
      const result = parse(await response.text()) as { total: unknown; items: RecordPage['items'] }
      if (!signal.aborted) data.value = { total: Number(result.total), items: result.items }
    } else if (props.tab === 'artifacts') {
      const files = await api<Artifact[]>(base+'artifacts', { signal })
      if (!signal.aborted) artifacts.value = files
    } else {
      const path = `${base}${props.tab}?limit=${limit+1}&offset=${offset}`
      const items = await api<(Session | WorkerEvent)[]>(path, { signal })
      if (signal.aborted) return
      more.value = items.length > limit
      if (props.tab === 'events') history.value = items.slice(0, limit) as WorkerEvent[]
      else session.value = items.slice(0, limit) as Session[]
    }
  } catch (e) {
    if (!signal.aborted) error.value = props.tab === 'session' && e instanceof ApiError && e.status === 404 ? '本次执行没有会话归档' : message(e)
  } finally { if (!signal.aborted) loading.value = false }
}
async function download(file: Artifact) {
  downloading.value = file.name
  downloadError.value = ''
  try {
    const resource = await request(`${base}artifacts/${encodeURIComponent(file.name)}`, { signal: downloadRequest.signal })
    const url = URL.createObjectURL(await resource.blob())
    const link = document.createElement('a')
    link.href = url
    link.download = file.name
    link.click()
    window.setTimeout(() => URL.revokeObjectURL(url), 1000)
  } catch (e) { downloadError.value = message(e) }
  finally { downloading.value = '' }
}
watch([page, live, notice], load, { immediate: true })
onUnmounted(() => { current?.abort(); downloadRequest.abort() })
</script>

<template>
  <p v-if="notice" class="run-note">{{ notice }}</p>
  <p v-else-if="error" class="run-note" role="alert">{{ error }} <Button variant="outline" size="sm" @click="load">重试</Button></p>
  <p v-else-if="loading" class="run-note">加载中…</p>
  <template v-else>
    <template v-if="tab === 'records' && data">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2 text-sm">
        <span>Worker 已提交 {{ count(records(run)) }} 条 · 数据库已入库 {{ count(data.total) }} 行</span>
        <Button size="icon-sm" variant="outline" aria-label="刷新入库数据" @click="load"><RefreshCw /></Button>
      </div>
      <p v-if="!data.total" class="run-note">暂未查到入库记录，提交后可能需要等待消费。</p>
      <details v-for="(row, i) in data.items" :key="i" class="run-item">
        <summary>记录 {{ (page - 1) * limit + i + 1 }} · {{ dateTime(row.submittedAt) }}</summary>
        <pre class="run-code">{{ stringify(row.data, null, 2) }}</pre>
      </details>
      <Pager v-if="data.total > limit" :page="page" :total="data.total" :size="limit" @change="page = $event" />
    </template>
    <template v-else-if="tab === 'artifacts'">
      <p v-if="!artifacts.length" class="run-note">暂无可下载的产物</p>
      <p v-if="downloadError" class="run-note" role="alert">{{ downloadError }}</p>
      <div v-for="file in artifacts" :key="file.name" class="run-item flex items-center gap-2">
        <span class="mr-auto truncate" :title="file.name">{{ file.name }}</span>
        <span class="text-xs text-muted-foreground">{{ count(file.size) }} B</span>
        <Button variant="ghost" size="icon-sm" :aria-label="`下载 ${file.name}`" :disabled="!!downloading" @click="download(file)"><Download /></Button>
      </div>
    </template>
    <template v-else>
      <template v-if="tab === 'events'">
        <p v-if="live" class="mb-3 text-xs text-muted-foreground">最新事件在前，实时显示最近 100 条</p>
        <p v-if="run.progress?.missing" class="mb-3 text-sm text-primary">检测到 {{ run.progress.missing }} 个缺失的事件序号</p>
        <p v-if="!eventsShown.length" class="run-note">暂无执行事件</p>
        <div v-for="event in eventsShown" :key="event.seq" class="run-item">
          <div class="flex flex-wrap items-center gap-2"><span class="text-xs text-muted-foreground">#{{ event.seq }}</span><strong>{{ event.type }}</strong><time class="ml-auto text-xs text-muted-foreground">{{ dateTime(event.at) }}</time></div>
          <p :class="{ 'text-red-500': event.error || event.ok === false }">{{ describe(event) }}</p>
        </div>
      </template>
      <template v-else>
        <p v-if="!session.length" class="run-note">暂无会话摘要</p>
        <div v-for="(item, i) in session" :key="i" class="run-item">
          <strong>{{ item.truncated ? '内容已截断' : item.role === 'assistant' ? '助手' : item.role === 'user' ? '用户指令（已隐藏）' : `工具 · ${item.tool}` }}</strong>
          <p v-if="item.role === 'toolResult'" :class="{ 'text-red-500': item.isError }">{{ item.isError ? '执行失败' : '执行成功' }}</p>
          <p v-else>{{ item.text || item.stopReason }}</p>
        </div>
      </template>
      <div v-if="!live && (more || page > 1)" class="flex items-center justify-center gap-3 text-sm">
        <Button size="sm" variant="outline" :disabled="page === 1" @click="page--">上一页</Button>{{ page }}
        <Button size="sm" variant="outline" :disabled="!more" @click="page++">下一页</Button>
      </div>
    </template>
  </template>
</template>
