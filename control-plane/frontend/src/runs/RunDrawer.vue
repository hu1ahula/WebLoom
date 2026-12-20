<script setup lang="ts">
import { onUnmounted, ref } from 'vue'
import { Maximize2, Minimize2, RefreshCw, X } from '@lucide/vue'
import { DialogTitle } from 'reka-ui'
import DetailDrawer from '@/components/DetailDrawer.vue'
import { Button } from '@/components/ui/button'
import { active, cost, count, dateTime, duration, records, tokens, triggers } from './model'
import { useRunDetail } from './useRunDetail'
import RunId from './RunId.vue'
import RunActions from './RunActions.vue'
import StatusBadge from './StatusBadge.vue'
import RunResources from './RunResources.vue'
import RunRecords from './RunRecords.vue'
import CapabilityTag from '@/components/CapabilityTag.vue'

const props = defineProps<{ id: string }>()
const emit = defineEmits<{ close: []; changed: [newId?: string] }>()
const { run, events, error, connection, sink, refresh, stop } = useRunDetail(props.id, () => emit('changed'))
const full = ref(false)
const tabs = { overview: '概况', events: '事件', session: '会话', records: '数据', snapshot: '快照', artifacts: '产物' }
const tab = ref<keyof typeof tabs>('overview')
const now = ref(Date.now())
const clock = window.setInterval(() => { now.value = Date.now() }, 1000)
onUnmounted(() => clearInterval(clock))
function changed(newId?: string) {
  if (!newId) void refresh()
  emit('changed', newId)
}
</script>

<template>
  <DetailDrawer v-slot="{ close }" :class="{ full }" @closing="stop" @close="emit('close')">
        <header class="flex items-start justify-between gap-2 px-5 pt-5 pb-4 sm:px-7 sm:pt-7">
          <div class="min-w-0">
            <DialogTitle class="truncate text-lg font-semibold sm:text-xl" :title="run?.taskName">{{ run?.taskName || '执行详情' }}</DialogTitle>
            <div class="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1"><StatusBadge v-if="run" :status="run.status" /><RunId :id="id" full /></div>
          </div>
          <div class="flex gap-1">
            <Button variant="ghost" size="icon-sm" class="max-md:hidden" :aria-label="full ? '退出全屏' : '全屏展开'" @click="full = !full"><Minimize2 v-if="full" /><Maximize2 v-else /></Button>
            <Button variant="ghost" size="icon-sm" aria-label="关闭执行详情" @click="close"><X class="size-5" /></Button>
          </div>
        </header>
        <div v-if="error" class="flex items-center justify-between px-6 py-2 text-sm text-red-500" role="alert">
          {{ error }}<Button size="sm" variant="outline" @click="refresh">重试</Button>
        </div>
        <template v-if="run">
          <nav aria-label="执行详情内容" class="run-tabs">
            <button v-for="(title, key) in tabs" :key="key" :aria-pressed="key === tab" @click="tab = key">{{ title }}</button>
          </nav>
          <div :key="tab" class="run-detail-body min-h-0 flex-1 overflow-y-auto overscroll-contain">
            <div v-if="tab === 'overview'">
              <div v-if="run.result.reason || run.progress?.lastError" class="mb-6 rounded-lg bg-accent p-4 text-sm break-words">
                <strong>{{ run.result.reason ? '结束原因' : '最近错误' }}</strong>
                <p class="mt-1 whitespace-pre-wrap">{{ run.result.reason || run.progress?.lastError }}</p>
              </div>
              <section class="run-info">
                <h3>执行信息</h3>
                <dl>
                  <div><dt>触发方式</dt><dd>{{ triggers[run.triggerType] }}</dd></div>
                  <div><dt>优先级</dt><dd>{{ run.priority }}</dd></div>
                  <div><dt>创建时间</dt><dd>{{ dateTime(run.createdAt) }}</dd></div>
                  <div><dt>开始时间</dt><dd>{{ dateTime(run.startedAt) }}</dd></div>
                  <div><dt>结束时间</dt><dd>{{ dateTime(run.finishedAt) }}</dd></div>
                  <div><dt>执行耗时</dt><dd>{{ duration(run, now) }}</dd></div>
                  <div><dt>Skills</dt><dd class="flex min-w-0 flex-wrap gap-1.5">
                    <span v-if="!run.taskSnapshot.capabilities?.skills?.length">—</span>
                    <CapabilityTag v-for="name in run.taskSnapshot.capabilities?.skills" :key="name" :name />
                  </dd></div>
                  <div><dt>环境变量</dt><dd class="flex min-w-0 flex-wrap gap-1.5">
                    <span v-if="!run.taskSnapshot.capabilities?.environment?.length">—</span>
                    <CapabilityTag v-for="name in run.taskSnapshot.capabilities?.environment" :key="name" environment :name />
                  </dd></div>
                  <div><dt>提交目标</dt><dd>{{ run.result.sink || sink || '—' }}</dd></div>
                  <div><dt>Worker 已提交</dt><dd>{{ count(records(run)) }} 条 · {{ count(run.result.batches ?? run.progress?.batches) }} 批</dd></div>
                  <div v-if="run.progress?.currentTool"><dt>当前工具</dt><dd>{{ run.progress.currentTool }}</dd></div>
                </dl>
              </section>
              <section class="run-info">
                <h3>模型用量</h3>
                <dl>
                  <div><dt>模型</dt><dd>{{ run.result.model || '—' }}</dd></div>
                  <div><dt>轮数</dt><dd>{{ count(run.result.turns ?? run.progress?.turns) }}</dd></div>
                  <div><dt>总 Token</dt><dd>{{ count(tokens(run)) }}</dd></div>
                  <div><dt>估算费用</dt><dd>{{ cost(run) }}</dd></div>
                  <template v-if="run.result.usage">
                    <div><dt>输入 / 输出</dt><dd>{{ count(run.result.usage.input) }} / {{ count(run.result.usage.output) }}</dd></div>
                    <div><dt>缓存读取 / 写入</dt><dd>{{ count(run.result.usage.cacheRead) }} / {{ count(run.result.usage.cacheWrite) }}</dd></div>
                  </template>
                </dl>
              </section>
            </div>
            <pre v-else-if="tab === 'snapshot'" class="run-code">{{ JSON.stringify(run.taskSnapshot, null, 2) }}</pre>
            <template v-else-if="tab === 'records'">
              <p v-if="(run.result.sink || sink) === 'local'" class="run-note">本次执行使用本地提交，归档后可在「产物」下载 records.jsonl。</p>
              <RunRecords v-else :run="run" />
            </template>
            <RunResources v-else :run="run" :tab="tab" :events="events" />
          </div>
          <footer class="flex flex-wrap items-center gap-2 border-t px-4 py-4 sm:px-7">
            <span class="mr-auto text-xs text-muted-foreground">{{ active(run.status) ? connection : '执行已结束' }}</span>
            <Button v-if="active(run.status)" variant="ghost" size="icon-sm" aria-label="刷新详情" @click="refresh"><RefreshCw /></Button>
            <RunActions :run="run" @changed="changed" />
          </footer>
        </template>
        <p v-else-if="!error" class="m-auto text-sm text-muted-foreground">正在加载执行详情…</p>
  </DetailDrawer>
</template>
