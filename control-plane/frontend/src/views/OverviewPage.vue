<script setup lang="ts">
import { t } from '@/i18n'
import { ChevronRight, RefreshCw } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { compact, count, ranges, runLink, stamp } from '@/overview/model'
import { useOverview } from '@/overview/useOverview'
import Statistics from '@/overview/Statistics.vue'
import '@/overview/overview.css'

const { selection, live, stats, refresh, invalid, today, auto } = useOverview()
const primary = { running: 'runs.running', queued: 'runs.queued', completed: 'overview.completed', failed: 'overview.failed' }
const secondary = { starting: 'runs.starting', cancelling: 'runs.cancelling', timeout: 'overview.timeout' }

function nextTime(at: string) {
  if (!today.value) return stamp(at)
  const days = (Date.parse(at.slice(0, 10)) - Date.parse(today.value)) / 86400000
  return (days === 0 ? t('common.today') : days === 1 ? t('common.tomorrow') : stamp(at, 'day')) + ' ' + stamp(at, 'hour')
}
</script>

<template>
  <div class="overview">
    <div class="dash-heading">
      <h2>{{ t('overview.live') }}</h2>
      <div v-if="live.data" class="live-extra">
        <template v-for="(title, key) in secondary" :key="key">
          <RouterLink v-if="live.data.counts[key]" :to="runLink(key, live.data)">{{ t(title) }} {{ count(live.data.counts[key]) }}</RouterLink>
        </template>
      </div>
      <div class="dash-refresh">
        <span v-if="live.data">{{ t('common.updatedAt', { time: stamp(live.data.asOf, 'seconds') }) }}</span>
        <button role="switch" :aria-checked="auto" :title="t('overview.autoNote')" @click="auto = !auto"><i />{{ t('common.auto') }}</button>
        <Button size="icon-sm" variant="ghost" :aria-label="t('overview.refresh')" @click="refresh">
          <RefreshCw class="size-4" :class="{ 'animate-spin': live.loading || stats.loading }" />
        </Button>
      </div>
    </div>
    <p v-if="live.error" class="dash-error" role="alert">{{ t('overview.liveError', { error: live.error }) }} <span v-if="live.data">{{ t('overview.lastSuccess', { time: stamp(live.data.asOf) }) }}</span> <button @click="live.refresh">{{ t('common.retry') }}</button></p>
    <div v-if="live.data" class="surface live-metrics">
      <RouterLink v-for="(title, key) in primary" :key="key" :class="key" :to="runLink(key, live.data)"
        :title="t('overview.liveCount', { title: t(title), count: count(live.data.counts[key]) })">
        <span>{{ t(title) }}</span><strong>{{ compact(live.data.counts[key]) }}</strong>
      </RouterLink>
    </div>
    <div v-else-if="live.loading" class="surface live-metrics" :aria-label="t('overview.loading')" />

    <div class="dash-heading stats-heading">
      <h2>{{ t('overview.stats') }}</h2>
      <span v-if="stats.data">{{ t('overview.period', { from: stamp(stats.data.from), to: stamp(stats.data.to) }) }}</span>
      <div class="dash-ranges" role="group" :aria-label="t('overview.range')">
        <button v-for="(label, key) in ranges" :key="key" :aria-pressed="selection.range === key" @click="selection.range = key">{{ t(label) }}</button>
      </div>
    </div>
    <div v-if="selection.range === 'custom'" class="dash-dates">
      <input type="date" v-model="selection.start" :max="selection.end || today" :aria-label="t('common.startDate')" />{{ t('common.to') }}
      <input type="date" v-model="selection.end" :min="selection.start" :max="today" :aria-label="t('common.endDate')" />
      <span v-if="invalid" role="alert">{{ invalid }}</span>
    </div>
    <p v-if="stats.error" class="dash-error" role="alert">{{ t('overview.statsError', { error: stats.error }) }} <span v-if="stats.data">{{ t('overview.lastSuccess', { time: stamp(stats.data.asOf) }) }}</span> <button @click="stats.refresh">{{ t('common.retry') }}</button></p>
    <div class="dash-grid">
      <Statistics v-if="stats.data" :stats="stats.data" />
      <template v-else-if="stats.loading">
        <div class="surface stats-metrics" :aria-label="t('overview.loadingStats')" />
        <div v-for="i in 3" :key="i" class="surface panel" />
      </template>
      <section class="surface panel schedule" :title="t('overview.skip')">
        <div class="panel-head"><h3>{{ t('overview.upcoming') }}</h3><span>{{ t('overview.expected') }}</span></div>
        <div v-if="!live.data" class="empty">{{ live.loading ? t('common.loading') : t('overview.unavailable') }}</div>
        <div v-else-if="!live.data.cronEnabled" class="empty">{{ t('overview.off') }}</div>
        <div v-else-if="!live.data.upcoming.length" class="empty">{{ t('overview.noSchedules') }}</div>
        <div v-else class="plans">
          <RouterLink v-for="job in live.data.upcoming" :key="job.id" :to="{ path: '/tasks', query: { taskId: job.id } }">
            <span class="truncate" :title="job.name">{{ job.name }}</span>
            <time :datetime="job.nextRunAt">{{ nextTime(job.nextRunAt) }}</time><ChevronRight />
          </RouterLink>
        </div>
      </section>
    </div>
    <p v-if="stats.data" class="dash-foot">{{ t('overview.updated', { time: stamp(stats.data.asOf, 'seconds') }) }}</p>
  </div>
</template>
