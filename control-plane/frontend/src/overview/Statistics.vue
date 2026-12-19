<script setup lang="ts">
import { computed, defineAsyncComponent, h } from 'vue'
import { amountNote, compact, count, modelBars, usd, type Stats } from './model'

const Chart = defineAsyncComponent({
  loader: () => import('./Chart.vue'),
  delay: 0,
  loadingComponent: () => h('div', { class: 'plot empty' }, '正在加载图表…'),
  errorComponent: () => h('div', { class: 'plot empty', role: 'alert' }, '图表加载失败，请刷新页面'),
})
const props = defineProps<{ stats: Stats }>()
const models = computed(() => modelBars(props.stats.models, props.stats.current.tokens.total))
const cards = computed(() => {
  const { records, completed, failed, timeout, tokens, cost } = props.stats.current
  const runs = completed + failed + timeout
  return [
    { title: '入库记录数', value: compact(records), hint: `${count(records)} 条 · 按提交时间统计` },
    { title: '执行成功率', value: runs ? `${(completed * 100 / runs).toFixed(2)}%` : '—',
      hint: `完成 ${count(completed)} / ${count(runs)} 次 · 含超时，排除取消` },
    { title: 'Token 消耗', value: compact(tokens.total), hint: `${count(tokens.total)} Token`, note: amountNote(tokens) },
    { title: '估算费用', value: usd(cost.total), hint: cost.total == null ? '费用未知' : `${cost.total} USD`, note: amountNote(cost) },
  ]
})
</script>

<template>
  <dl class="surface stats-metrics">
    <div v-for="card in cards" :key="card.title" :title="card.hint">
      <dt>{{ card.title }}</dt>
      <dd>{{ card.value }}</dd>
      <small v-if="card.note">{{ card.note }}</small>
    </div>
  </dl>
  <section class="surface panel">
    <div class="panel-head"><h3>采集数据趋势</h3><span>入库记录数 · 条</span></div>
    <Chart v-if="stats.current.records" :stats="stats" kind="records" />
    <div v-else class="empty">所选时段暂无入库记录</div>
  </section>
  <section class="surface panel">
    <div class="panel-head"><h3>Token 消耗趋势</h3><span>按执行结束时间</span></div>
    <Chart v-if="stats.current.tokens.known" :stats="stats" kind="tokens" />
    <div v-else class="empty">暂无 Token 用量记录</div>
  </section>
  <section class="surface panel">
    <div class="panel-head"><h3>模型用量分布</h3><span>按 Token 占比</span></div>
    <ul v-if="models.length" class="model-list">
      <li v-for="(m, i) in models" :key="i" :title="`${m.name} · ${count(m.value)} Token`">
        <span class="truncate">{{ m.name }}</span>
        <b>{{ compact(m.value) }}</b><span>{{ m.percent.toFixed(1) }}%</span>
        <div class="bar"><i :style="{ width: `${m.percent}%` }" /></div>
      </li>
    </ul>
    <div v-else class="empty">暂无可分配的 Token 用量</div>
  </section>
</template>
