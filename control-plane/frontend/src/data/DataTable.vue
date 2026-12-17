<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { ChevronRight, Copy } from '@lucide/vue'
import NestedValue from './NestedValue.vue'
import { cell, clamp, json, link, numberField, stamp, text, title, type Row, type Column } from './model'
const props = defineProps<{ rows: Row[]; visible: Column[]; columns: Column[] }>()
const scroller = ref<HTMLDivElement>()
const expanded = ref(-1), raw = ref(false), notice = ref('')
const width = ref(0)
let observer: ResizeObserver | undefined, timer: ReturnType<typeof setTimeout>
onMounted(() => {
  observer = new ResizeObserver(entries => { width.value = entries[0]!.contentRect.width })
  observer.observe(scroller.value!)
})
onUnmounted(() => { observer?.disconnect(); clearTimeout(timer) })
watch(() => props.rows, () => { expanded.value = -1; scroller.value?.scrollTo({ top: 0 }) })
const layout = computed(() => {
  const sizes = props.visible.map(c => c.width ?? (c.type === 'integer' ? 201 : c.type === 'time' ? 188 : numberField(c) || c.type === 'boolean' ? 115 : 205))
  const gap = Math.max(0, width.value - 44 - sizes.reduce((a, b) => a + b, 0))
  const flexible = props.visible.filter(c => !c.width && ['string', 'array'].includes(c.type))
  const fill = flexible.length ? flexible : props.visible.filter(c => !c.width)
  return sizes.map((w, i) => w + (fill.includes(props.visible[i]!) ? gap / fill.length : 0))
})
const tableWidth = computed(() => layout.value.reduce((a, b) => a + b, 44))
let drag: { x: number; start: number; col: Column } | undefined
function start(event: PointerEvent, col: Column, index: number) {
  if (event.button !== 0) return
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
  drag = { x: event.clientX, start: layout.value[index]!, col }
}
function resize(event: PointerEvent) {
  if (drag) drag.col.width = clamp(drag.start + event.clientX - drag.x)
}
function toggle(i: number) {
  if (window.getSelection()?.toString()) return
  expanded.value = expanded.value === i ? -1 : i
  raw.value = false
}
async function copy(value: unknown) {
  try {
    await navigator.clipboard.writeText(typeof value === 'string' ? value : json(value))
    notice.value = '已复制'
  } catch { notice.value = '复制失败，请手动复制' }
  clearTimeout(timer)
  timer = setTimeout(() => { notice.value = '' }, 1600)
}
function value(row: Row, col: Column) {
  const v = cell(row, col.name)
  return { text: text(v), href: link(v), empty: v == null || v === '', value: v }
}
const displayed = computed(() => props.rows.map(row => props.visible.map(col => value(row, col))))
</script>
<template>
  <div ref="scroller" class="data-scroll">
    <table class="data-table" :style="{ width: `${tableWidth}px` }" aria-label="采集数据">
      <colgroup><col style="width:44px" /><col v-for="(col,i) in visible" :key="col.name" :style="{ width: `${layout[i]}px` }" /></colgroup>
      <thead><tr><th><span class="sr-only">展开</span></th>
        <th v-for="(col, index) in visible" :key="col.name" :class="{ numeric: numberField(col) }" :title="col.label ? `${col.name} · ${col.description}` : col.description || col.name">
          <span class="block truncate">{{ title(col) }}</span>
          <button class="resize-col" :aria-label="`调整 ${title(col)} 列宽`" @pointerdown.prevent="start($event, col, index)" @pointermove="resize" @lostpointercapture="drag = undefined"
            @keydown.left.prevent="col.width = clamp(layout[index]! - 15)" @keydown.right.prevent="col.width = clamp(layout[index]! + 15)" @dblclick="col.width = undefined" />
        </th>
      </tr></thead>
      <tbody>
        <template v-for="(row,i) in rows" :key="i">
          <tr class="data-line" :class="{ expanded: expanded === i }" @click="toggle(i)">
            <td><button :aria-label="`${expanded === i ? '收起' : '展开'}第 ${i+1} 条`" :aria-expanded="expanded === i" @click.stop="toggle(i)"><ChevronRight :class="{ 'rotate-90': expanded === i }" /></button></td>
            <td v-for="(item,j) in displayed[i]" :key="visible[j]!.name" :class="{ numeric: numberField(visible[j]!), faint: item.empty || visible[j]!.name === stamp.name }">
              <div class="cell" :title="item.text">
                <a v-if="item.href" :href="item.href" class="truncate" target="_blank" rel="noopener noreferrer" @click.stop>{{ item.text }}</a>
                <span v-else class="truncate">{{ item.text }}</span>
                <button class="cell-copy" :aria-label="`复制 ${title(visible[j]!)}`" @click.stop="copy(item.value)"><Copy /></button>
              </div>
            </td>
          </tr>
          <tr v-if="expanded === i"><td :colspan="visible.length + 1" class="data-detail">
            <div :style="{ width: `${Math.min(width, tableWidth)}px` }">
              <div class="detail-tabs flex items-center text-xs text-muted-foreground">
                <button :aria-pressed="!raw" @click="raw = false">字段视图</button><button :aria-pressed="raw" @click="raw = true">原始 JSON</button>
                <button class="ml-auto flex items-center gap-1.5" @click="copy(row.data)"><Copy />复制 JSON</button>
              </div>
              <pre v-if="raw">{{ json(row.data) }}</pre>
              <dl v-else><template v-for="col in columns" :key="col.name">
                <dt :title="col.label ? col.name : col.description">{{ title(col) }}</dt>
                <dd><NestedValue :value="cell(row, col.name)" :schema="col.schema" /></dd>
              </template></dl>
            </div>
          </td></tr>
        </template>
      </tbody>
    </table>
  </div>
  <div v-if="notice" class="data-toast" role="status">{{ notice }}</div>
</template>
