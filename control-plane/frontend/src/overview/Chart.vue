<script setup lang="ts">
import { locale, t } from '@/i18n'
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { init, use, type ECharts } from 'echarts/core'
import { LineChart, BarChart } from 'echarts/charts'
import { GridComponent, TooltipComponent } from 'echarts/components'
import { SVGRenderer } from 'echarts/renderers'
import { useWorkspace } from '@/stores/workspace'
import { amountNote, compact, count, stamp, type Stats } from './model'

use([LineChart, BarChart, GridComponent, TooltipComponent, SVGRenderer])
const props = defineProps<{ stats: Stats; kind: 'records' | 'tokens' }>()
const workspace = useWorkspace()
const root = ref<HTMLElement>()
const focus = ref(-1)
let chart: ECharts | undefined
const observer = new ResizeObserver(() => chart?.resize())

function describe(index: number) {
  const point = props.stats.series[index]
  if (!point) return ''
  const time = props.stats.grain === 'hour' ? `${stamp(point.at)} ${point.at.slice(19)}` : stamp(point.at, 'day')
  const value = props.kind === 'records' ? t('overview.stored', { count: count(point.records) }) :
    `Token  ${count(point.tokens.total)}  ${amountNote(point.tokens)}`
  return `${time}\n${value}`
}

function draw() {
  focus.value = -1
  const { series, grain } = props.stats
  const dark = workspace.dark
  const color = dark ? '#bbb2a9' : '#736f69'
  const labels = series.map(({ at }) => stamp(at, grain === 'hour' ? 'hour' : 'axis'))
  chart?.setOption({
    animation: false,
    textStyle: { fontFamily: 'Inter, Microsoft YaHei, sans-serif' },
    grid: { left: 2, right: 8, top: 14, bottom: 2, containLabel: true },
    tooltip: {
      trigger: 'axis', confine: true, renderMode: 'richText', transitionDuration: 0,
      formatter: (params: { dataIndex: number }[]) => describe(params[0]?.dataIndex ?? -1),
    },
    xAxis: {
      type: 'category', data: labels, axisTick: { show: false }, axisLine: { show: false },
      axisLabel: { color, hideOverlap: true, fontSize: 11, margin: 11 },
    },
    yAxis: {
      type: 'value', min: 0, minInterval: 1, splitNumber: 4,
      axisLabel: { color, fontSize: 10, formatter: compact },
      splitLine: { lineStyle: { color: dark ? '#47413c' : '#ecebe8', type: 'dashed' } },
    },
    series: props.kind === 'records' ? {
      type: 'line', data: series.map(p => p.records), color: '#f56831',
      showSymbol: labels.length <= 12, symbol: 'circle', symbolSize: 6, lineStyle: { width: 2.5 },
      areaStyle: { color: { type: 'linear', x: 0, y: 0, x2: 0, y2: 1,
        colorStops: [{ offset: 0, color: '#f5683140' }, { offset: 1, color: '#f5683104' }] } },
    } : {
      type: 'bar', data: series.map(p => p.tokens.total), barMaxWidth: 26,
      itemStyle: { color: dark ? '#8b98b4' : '#96a9ce', borderRadius: [4, 4, 0, 0] },
    },
  }, { notMerge: true })
}
function step(direction: number) {
  focus.value = Math.min(props.stats.series.length - 1, Math.max(0, focus.value + direction))
  chart?.dispatchAction({ type: 'showTip', seriesIndex: 0, dataIndex: focus.value })
}
function blur() {
  focus.value = -1
  chart?.dispatchAction({ type: 'hideTip' })
}
watch([() => props.stats, () => props.kind, () => workspace.dark, locale], draw)
onMounted(() => {
  chart = init(root.value!, undefined, { renderer: 'svg' })
  draw()
  observer.observe(root.value!)
})
onUnmounted(() => { observer.disconnect(); chart?.dispose() })
</script>

<template>
  <div ref="root" class="plot" tabindex="0" :aria-label="t('overview.trendHelp', { metric: kind === 'records' ? t('data.records') : t('overview.tokens') })"
    @keydown.left.prevent="step(-1)" @keydown.right.prevent="step(1)" @blur="blur" />
  <span v-if="focus >= 0" class="sr-only" aria-live="polite">{{ describe(focus) }}</span>
</template>
