<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { ChevronLeft, ChevronRight, Copy, ZoomIn, ZoomOut } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { count, type WorkerEvent } from './model'
import { clock, elapsed, groupEvents, kind, kinds, layout, name, type Kind, type Span } from './timeline'

const props = defineProps<{ events: WorkerEvent[]; live: boolean }>()
const list = ref(false)
const expanded = ref(false)
const filter = ref<Kind>()
const chosen = ref<number>()
const hovered = ref<number>()
const zoom = ref(1)
const chart = ref<HTMLElement>()
const width = ref(300)
const observer = new ResizeObserver(([entry]) => { if (entry) width.value = entry.contentRect.width })
onMounted(() => observer.observe(chart.value!))
onUnmounted(() => observer.disconnect())
const spans = computed(() => groupEvents(props.events))
const visible = computed(() => spans.value.filter(s => !filter.value || kind(s) === filter.value))
const current = computed(() => visible.value.find(s => s.start.seq === chosen.value) ??
  (props.live ? visible.value.at(-1) : visible.value[0]))
const index = computed(() => current.value ? visible.value.indexOf(current.value) : -1)
const preview = computed(() => visible.value.find(s => s.start.seq === hovered.value))
const result = computed(() => current.value?.end ?? current.value?.start)
const parent = computed(() => {
  const id = current.value?.start.parentId
  return id && spans.value.find(s => s.start.id === id)
})
const from = computed(() => Math.min(...props.events.map(e => Date.parse(e.at))))
const to = computed(() => Math.max(...props.events.map(e => Date.parse(e.at))))
const plotWidth = computed(() => Math.max(220, width.value) * zoom.value)
const plot = computed(() => layout(visible.value, from.value, to.value, plotWidth.value))
const ticks = computed(() => {
  const delta = to.value - from.value
  const steps = delta ? Math.min(delta, Math.max(1, Math.floor(plotWidth.value / 128))) : 0
  return Array.from({ length: steps + 1 }, (_, i) => clock(new Date(from.value + delta * i / (steps || 1)).toISOString()))
})
function select(span?: Span) {
  if (span) chosen.value = span.start.seq
}
function showParent() {
  filter.value = undefined
  if (parent.value) select(parent.value)
}
function summary(s: Span) {
  const e = s.end ?? s.start
  if (e.error || e.reason) return e.error || e.reason
  if (e.receipt?.count) return `本批提交 ${e.receipt.count} 条，累计 ${e.receipt.total} 条`
  if (e.type === 'model.response') return e.text
  if (e.type === 'run.start' && e.sink) return `提交目标：${e.sink}`
  if (e.type === 'pi.start' && e.model) return `模型：${e.model}`
  return e.text || e.model || e.sink || e.status || e.stopReason
}
function blockLabel(s: Span) {
  return [`#${s.start.seq}`, name(s), clock(s.start.at), elapsed(s)].filter(Boolean).join(' · ')
}
const args = computed(() => {
  const input = current.value?.start.args
  if (!input) return ''
  if (typeof input.code === 'string' && Object.keys(input).length === 1) return input.code
  return JSON.stringify(input, null, 2)
})
const missingArgs = computed(() => {
  const e = current.value?.start
  if (e?.argsOmitted === 'size') return '参数过大，已省略'
  if (e?.argsOmitted === 'credentials') return '可能包含凭证，已隐藏'
  return e?.type === 'tool.end' ? '当前窗口没有对应的开始事件' : '本次调用未记录参数'
})
const copied = ref('')
async function copy() {
  const seq = current.value?.start.seq
  try {
    await navigator.clipboard.writeText(args.value)
    if (current.value?.start.seq === seq) copied.value = '已复制'
  } catch { copied.value = '复制失败' }
}
watch([() => current.value?.start.seq, list], () => { copied.value = ''; expanded.value = false })
watch([() => current.value?.start.seq, plotWidth, list, plot], () => {
  if (list.value || !chart.value) return
  const el = chart.value.querySelector<HTMLButtonElement>('[aria-pressed=true]')
  if (!el) return
  // Scroll only the chart, never the drawer or the page behind it.
  const box = chart.value, x = el.offsetLeft, y = el.offsetTop + (el.parentElement?.offsetTop ?? 0)
  if (x < box.scrollLeft || x + 18 > box.scrollLeft + box.clientWidth) box.scrollLeft = x - box.clientWidth / 3
  if (y < box.scrollTop + 28 || y + 24 > box.scrollTop + box.clientHeight) box.scrollTop = y - box.clientHeight / 2
}, { flush: 'post' })
</script>

<template>
  <div class="timeline">
    <div class="flex flex-wrap items-center gap-2">
      <h3 class="font-semibold">执行事件</h3>
      <span class="text-xs text-muted-foreground">{{ live ? '最近 ' : '本页 ' }}{{ events.length }} 条</span>
      <div class="switcher ml-auto">
        <button :aria-pressed="!list" @click="list = false">时间轴</button>
        <button :aria-pressed="list" @click="list = true">列表</button>
      </div>
    </div>
    <div v-show="!list">
      <div v-if="events.length" class="my-3 flex flex-wrap items-center gap-x-3 gap-y-1">
        <button v-for="([label, color], key) in kinds" :key="key" class="legend" :aria-pressed="key === filter"
          :class="{ dim: filter && key !== filter }" @click="filter = filter === key ? undefined : key">
          <i :style="{ background: color }" />{{ label }}
        </button>
        <div class="ml-auto flex items-center gap-1 text-xs text-muted-foreground">
          <Button variant="ghost" size="icon-sm" aria-label="缩小时间轴" :disabled="zoom === 1" @click="zoom /= 2"><ZoomOut /></Button>
          {{ zoom }}×
          <Button variant="ghost" size="icon-sm" aria-label="放大时间轴" :disabled="zoom === 8" @click="zoom *= 2"><ZoomIn /></Button>
        </div>
      </div>
      <div v-show="events.length" ref="chart" class="viewport" @mouseleave="hovered = undefined">
        <div v-if="events.length" :style="{ width: `${plotWidth}px` }">
          <div class="ticks">
            <span v-for="(tick, i) in ticks" :key="tick" :style="{ left: `${i * 100 / (ticks.length - 1 || 1)}%` }">{{ tick }}</span>
          </div>
          <div class="track" :style="{ height: `${plot.height}px` }">
            <span v-for="(_,i) in ticks" :key="i" class="guide" :style="{ left: `${i * 100 / (ticks.length - 1 || 1)}%` }" />
            <button v-for="{span, x, w, lane} in plot.blocks" :key="span.start.seq" class="block-btn"
              :style="{ left: `${x}px`, top: `${6 + lane * 26}px`, width: `${w}px`, background: kinds[kind(span)][1] }"
              :aria-label="blockLabel(span)" :aria-pressed="span === current" @click="select(span)"
              @mouseenter="hovered = span.start.seq" @mouseleave="hovered = undefined"
              @focus="hovered = span.start.seq" @blur="hovered = undefined" />
          </div>
        </div>
      </div>
      <p v-if="events.length" class="mt-2 truncate text-xs text-muted-foreground">{{ preview ? blockLabel(preview) : '点击色块查看详情，点击图例筛选事件' }}</p>
      <section v-if="current && result" class="mt-5 border-t pt-4">
        <div class="flex items-center gap-2">
          <i :style="{ background: kinds[kind(current)][1] }" />
          <strong class="min-w-0">{{ name(current) }}</strong>
          <span class="text-xs text-muted-foreground">#{{ current.start.seq }}</span>
          <div class="ml-auto flex shrink-0 items-center gap-1">
            <Button variant="ghost" size="icon-sm" aria-label="上一个事件" :disabled="index <= 0" @click="select(visible[index-1])"><ChevronLeft /></Button>
            <Button variant="ghost" size="icon-sm" aria-label="下一个事件" :disabled="index >= visible.length-1" @click="select(visible[index+1])"><ChevronRight /></Button>
          </div>
        </div>
        <div class="my-3 flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-muted-foreground">
          <span v-if="current.turn">第 {{ current.turn }} 轮</span>
          <time>{{ clock(current.start.at) }}<template v-if="current.end"> → {{ clock(current.end.at) }}</template></time>
          <span v-if="elapsed(current)">{{ elapsed(current) }}</span>
          <span v-if="result.tokens != null">累计 {{ count(result.tokens) }} Token</span>
          <span v-if="result.stopReason">{{ result.stopReason }}</span>
          <span v-if="result.ok != null" :class="result.ok ? 'text-emerald-600' : 'text-red-500'">{{ result.ok ? '成功' : '失败' }}</span>
          <span v-else-if="result.type === 'tool.start'">{{ live ? '等待结束事件' : '本页仅有开始事件' }}</span>
          <button v-if="parent" class="underline underline-offset-4" @click="showParent">父调用 · {{ name(parent) }} #{{ parent.start.seq }}</button>
        </div>
        <p v-if="summary(current)" class="mb-3 whitespace-pre-wrap" :class="{ 'text-red-500': kind(current) === 'error' }">{{ summary(current) }}</p>
        <template v-if="current.start.tool">
          <div class="my-2 flex items-center justify-between text-[13px] font-medium">
            {{ ['submit_records','upload_file'].includes(current.start.tool) ? '参数摘要' : '调用参数' }}
            <button v-if="args" class="flex items-center gap-1 py-1 text-xs text-muted-foreground" @click="copy"><Copy class="size-3.5" />{{ copied || '复制参数' }}</button>
          </div>
          <pre v-if="args" class="run-code">{{ args }}</pre>
          <p v-else class="text-sm text-muted-foreground">{{ missingArgs }}</p>
        </template>
        <div class="mt-4 text-xs text-muted-foreground">
          <button class="flex items-center gap-1 py-2" :aria-expanded="expanded" @click="expanded = !expanded">
            <ChevronRight class="size-3.5" :class="{ 'rotate-90': expanded }" />事件 JSON
          </button>
          <pre v-if="expanded" class="run-code">{{ JSON.stringify(current.end ? [current.start, current.end] : current.start, null, 2) }}</pre>
        </div>
      </section>
      <p v-else-if="events.length" class="run-note">没有匹配的事件 <button class="underline" @click="filter = undefined">清除筛选</button></p>
    </div>
    <template v-if="list">
      <details v-for="event in live ? [...events].reverse() : events" :key="event.seq" class="run-item">
        <summary>#{{ event.seq }} · {{ event.type }} · {{ clock(event.at) }} {{ event.tool }}</summary>
        <p :class="{ 'text-red-500': event.error || event.ok === false }">{{ summary({ start: event }) || event.stopReason }}</p>
        <pre class="run-code">{{ JSON.stringify(event, null, 2) }}</pre>
      </details>
    </template>
    <p v-if="!events.length" class="run-note">暂无执行事件</p>
  </div>
</template>

<style scoped>
.timeline { font-variant-numeric: tabular-nums; padding-bottom: 16px; }
.switcher { display: flex; padding: 3px; background: var(--accent); border-radius: 9px; font-size: 12px; }
.switcher button { padding: 5px 10px; color: var(--muted-foreground); border-radius: 7px; }
.switcher [aria-pressed=true] { background: var(--card); color: var(--foreground); box-shadow: 0 1px 3px #0001; }
.legend { display: flex; align-items: center; gap: 5px; font-size: 12px; padding: 6px 0; }
.legend.dim:not(:hover) { opacity: .5; }
i { display: inline-block; flex: none; width: 10px; height: 10px; border-radius: 3px; }
.viewport { position: relative; overflow: auto; max-height: 225px; scrollbar-width: thin; }
.ticks { height: 29px; color: var(--muted-foreground); font-size: 11px; position: sticky; top: 0; z-index: 1; background: var(--card); }
.ticks span { position: absolute; top: 6px; transform: translateX(-50%); white-space: nowrap; }
.ticks span:last-child { transform: translateX(-100%); }
.ticks span:first-child { transform: none; }
.track { position: relative; background: color-mix(in srgb, var(--accent) 54%, transparent); border-block: 1px solid var(--border); }
.guide { position: absolute; inset-block: 0; border-left: 1px dashed var(--border); }
.block-btn { position: absolute; height: 18px; border-radius: 4px; box-shadow: inset 0 -2px 1px #0001; }
.block-btn:hover { filter: brightness(1.1); }
.block-btn[aria-pressed=true], .block-btn:focus-visible { outline: 2px solid var(--foreground); outline-offset: 1px; }
.run-code { max-height: 42vh; overflow: auto; color: var(--foreground); overflow-wrap: anywhere; }
</style>
