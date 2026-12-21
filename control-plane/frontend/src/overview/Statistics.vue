<script setup lang="ts">
import { t } from '@/i18n'
import { percent } from '@/i18n/format'
import { computed, defineAsyncComponent, h } from 'vue'
import { amountNote, compact, count, modelBars, usd, type Stats } from './model'

const Chart = defineAsyncComponent({
  loader: () => import('./Chart.vue'),
  delay: 0,
  loadingComponent: () => h('div', { class: 'plot empty' }, t('overview.loadingChart')),
  errorComponent: () => h('div', { class: 'plot empty', role: 'alert' }, t('overview.chartError')),
})
const props = defineProps<{ stats: Stats }>()
const models = computed(() => modelBars(props.stats.models, props.stats.current.tokens.total))
const cards = computed(() => {
  const { records, completed, failed, timeout, tokens, cost } = props.stats.current
  const runs = completed + failed + timeout
  return [
    { title: t('overview.records'), value: compact(records), hint: t('overview.recordNote', { count: count(records) }) },
    { title: t('overview.successRate'), value: runs ? percent(completed / runs, 2) : '—',
      hint: t('overview.successNote', { completed: count(completed), runs: count(runs) }) },
    { title: t('overview.tokens'), value: compact(tokens.total), hint: `${count(tokens.total)} Token`, note: amountNote(tokens) },
    { title: t('overview.cost'), value: usd(cost.total), hint: cost.total == null ? t('overview.unknownCost') : `${cost.total} USD`, note: amountNote(cost) },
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
    <div class="panel-head"><h3>{{ t('overview.collectionTrend') }}</h3><span>{{ t('overview.storedLabel') }}</span></div>
    <Chart v-if="stats.current.records" :stats="stats" kind="records" />
    <div v-else class="empty">{{ t('overview.noRecords') }}</div>
  </section>
  <section class="surface panel">
    <div class="panel-head"><h3>{{ t('overview.tokenTrend') }}</h3><span>{{ t('overview.byFinish') }}</span></div>
    <Chart v-if="stats.current.tokens.known" :stats="stats" kind="tokens" />
    <div v-else class="empty">{{ t('overview.noTokens') }}</div>
  </section>
  <section class="surface panel">
    <div class="panel-head"><h3>{{ t('overview.modelUsage') }}</h3><span>{{ t('overview.byShare') }}</span></div>
    <ul v-if="models.length" class="model-list">
      <li v-for="(m, i) in models" :key="i" :title="`${m.name} · ${count(m.value)} Token`">
        <span class="truncate">{{ m.name }}</span>
        <b>{{ compact(m.value) }}</b><span>{{ percent(m.percent / 100, 1) }}</span>
        <div class="bar"><i :style="{ width: `${m.percent}%` }" /></div>
      </li>
    </ul>
    <div v-else class="empty">{{ t('overview.noUsage') }}</div>
  </section>
</template>
