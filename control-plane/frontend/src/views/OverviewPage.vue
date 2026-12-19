<script setup lang="ts">
import { ChevronRight, RefreshCw } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { compact, count, ranges, runLink, stamp } from '@/overview/model'
import { useOverview } from '@/overview/useOverview'
import Statistics from '@/overview/Statistics.vue'
import '@/overview/overview.css'

const { selection, live, stats, refresh, invalid, today, auto } = useOverview()
const primary = { running: '运行中', queued: '排队中', completed: '今日完成', failed: '今日失败' }
const secondary = { starting: '启动中', cancelling: '取消中', timeout: '今日超时' }

function nextTime(at: string) {
  if (!today.value) return stamp(at)
  const days = (Date.parse(at.slice(0, 10)) - Date.parse(today.value)) / 86400000
  return (days === 0 ? '今天' : days === 1 ? '明天' : at.slice(0, 10)) + ' ' + at.slice(11, 16)
}
</script>

<template>
  <div class="overview">
    <div class="dash-heading">
      <h2>当前与今日</h2>
      <div v-if="live.data" class="live-extra">
        <template v-for="(title, key) in secondary" :key="key">
          <RouterLink v-if="live.data.counts[key]" :to="runLink(key, live.data)">{{ title }} {{ count(live.data.counts[key]) }}</RouterLink>
        </template>
      </div>
      <div class="dash-refresh">
        <span v-if="live.data">更新于 {{ live.data.asOf.slice(11, 19) }}</span>
        <button role="switch" :aria-checked="auto" title="当前与今日每 15 秒、采集统计每 5 分钟刷新" @click="auto = !auto"><i />自动刷新</button>
        <Button size="icon-sm" variant="ghost" aria-label="刷新概览" @click="refresh">
          <RefreshCw class="size-4" :class="{ 'animate-spin': live.loading || stats.loading }" />
        </Button>
      </div>
    </div>
    <p v-if="live.error" class="dash-error" role="alert">当前状态更新失败：{{ live.error }} <span v-if="live.data">（上次成功：{{ stamp(live.data.asOf) }}）</span> <button @click="live.refresh">重试</button></p>
    <div v-if="live.data" class="surface live-metrics">
      <RouterLink v-for="(title, key) in primary" :key="key" :class="key" :to="runLink(key, live.data)"
        :title="`${title} ${count(live.data.counts[key])} 次`">
        <span>{{ title }}</span><strong>{{ compact(live.data.counts[key]) }}</strong>
      </RouterLink>
    </div>
    <div v-else-if="live.loading" class="surface live-metrics" aria-label="加载当前状态" />

    <div class="dash-heading stats-heading">
      <h2>采集统计</h2>
      <span v-if="stats.data">{{ stamp(stats.data.from) }} 至 {{ stamp(stats.data.to) }}</span>
      <div class="dash-ranges" role="group" aria-label="统计时间范围">
        <button v-for="(label, key) in ranges" :key="key" :aria-pressed="selection.range === key" @click="selection.range = key">{{ label }}</button>
      </div>
    </div>
    <div v-if="selection.range === 'custom'" class="dash-dates">
      <input type="date" v-model="selection.start" :max="selection.end || today" aria-label="开始日期" />至
      <input type="date" v-model="selection.end" :min="selection.start" :max="today" aria-label="结束日期" />
      <span v-if="invalid" role="alert">{{ invalid }}</span>
    </div>
    <p v-if="stats.error" class="dash-error" role="alert">采集统计更新失败：{{ stats.error }} <span v-if="stats.data">（上次成功：{{ stamp(stats.data.asOf) }}）</span> <button @click="stats.refresh">重试</button></p>
    <div class="dash-grid">
      <Statistics v-if="stats.data" :stats="stats.data" />
      <template v-else-if="stats.loading">
        <div class="surface stats-metrics" aria-label="加载统计数据" />
        <div v-for="i in 3" :key="i" class="surface panel" />
      </template>
      <section class="surface panel schedule" title="到点仍有执行时可能跳过">
        <div class="panel-head"><h3>即将执行</h3><span>预计触发时间</span></div>
        <div v-if="!live.data" class="empty">{{ live.loading ? '加载中…' : '当前无法读取调度计划' }}</div>
        <div v-else-if="!live.data.cronEnabled" class="empty">定时调度未开启</div>
        <div v-else-if="!live.data.upcoming.length" class="empty">暂无定时计划</div>
        <div v-else class="plans">
          <RouterLink v-for="job in live.data.upcoming" :key="job.id" :to="{ path: '/tasks', query: { taskId: job.id } }">
            <span class="truncate" :title="job.name">{{ job.name }}</span>
            <time :datetime="job.nextRunAt">{{ nextTime(job.nextRunAt) }}</time><ChevronRight />
          </RouterLink>
        </div>
      </section>
    </div>
    <p v-if="stats.data" class="dash-foot">统计更新于 {{ stats.data.asOf.slice(11, 19) }}</p>
  </div>
</template>
