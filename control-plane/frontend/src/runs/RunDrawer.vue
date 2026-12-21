<script setup lang="ts">
import { t } from '@/i18n'
import { onUnmounted, ref } from 'vue'
import { Maximize2, Minimize2, RefreshCw, X } from '@lucide/vue'
import { DialogTitle } from 'reka-ui'
import DetailDrawer from '@/components/DetailDrawer.vue'
import DetailTabs from '@/components/DetailTabs.vue'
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
const tabs = { overview: 'runs.tabs.overview', events: 'runs.tabs.events', session: 'runs.tabs.session', records: 'runs.tabs.data', snapshot: 'runs.tabs.snapshot', artifacts: 'runs.tabs.artifacts' }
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
            <DialogTitle class="truncate text-lg font-semibold sm:text-xl" :title="run?.taskName">{{ run?.taskName || t('runs.details') }}</DialogTitle>
            <div class="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1"><StatusBadge v-if="run" :status="run.status" /><RunId :id="id" full /></div>
          </div>
          <div class="flex gap-1">
            <Button variant="ghost" size="icon-sm" class="max-md:hidden" :aria-label="full ? t('runs.exitFull') : t('runs.full')" @click="full = !full"><Minimize2 v-if="full" /><Maximize2 v-else /></Button>
            <Button variant="ghost" size="icon-sm" :aria-label="t('runs.close')" @click="close"><X class="size-5" /></Button>
          </div>
        </header>
        <div v-if="error" class="flex items-center justify-between px-6 py-2 text-sm text-red-500" role="alert">
          {{ error }}<Button size="sm" variant="outline" @click="refresh">{{ t('common.retry') }}</Button>
        </div>
        <template v-if="run">
          <DetailTabs :active="tab" :aria-label="t('runs.contents')">
            <button v-for="(title, key) in tabs" :key="key" :aria-pressed="key === tab" @click="tab = key">{{ t(title) }}</button>
          </DetailTabs>
          <div :key="tab" class="run-detail-body min-h-0 flex-1 overflow-y-auto overscroll-contain">
            <div v-if="tab === 'overview'">
              <div v-if="run.result.reason || run.progress?.lastError" class="mb-6 rounded-lg bg-accent p-4 text-sm break-words">
                <strong>{{ run.result.reason ? t('runs.reason') : t('runs.lastError') }}</strong>
                <p class="mt-1 whitespace-pre-wrap">{{ run.result.reason || run.progress?.lastError }}</p>
              </div>
              <section class="run-info">
                <h3>{{ t('runs.info') }}</h3>
                <dl>
                  <div><dt>{{ t('runs.trigger') }}</dt><dd>{{ t(triggers[run.triggerType]) }}</dd></div>
                  <div><dt>{{ t('common.priority') }}</dt><dd>{{ run.priority }}</dd></div>
                  <div><dt>{{ t('runs.created') }}</dt><dd>{{ dateTime(run.createdAt) }}</dd></div>
                  <div><dt>{{ t('runs.started') }}</dt><dd>{{ dateTime(run.startedAt) }}</dd></div>
                  <div><dt>{{ t('runs.ended') }}</dt><dd>{{ dateTime(run.finishedAt) }}</dd></div>
                  <div><dt>{{ t('runs.duration') }}</dt><dd>{{ duration(run, now) }}</dd></div>
                  <div><dt>Skills</dt><dd class="flex min-w-0 flex-wrap gap-1.5">
                    <span v-if="!run.taskSnapshot.capabilities?.skills?.length">—</span>
                    <CapabilityTag v-for="name in run.taskSnapshot.capabilities?.skills" :key="name" :name />
                  </dd></div>
                  <div><dt>{{ t('tasks.environment') }}</dt><dd class="flex min-w-0 flex-wrap gap-1.5">
                    <span v-if="!run.taskSnapshot.capabilities?.environment?.length">—</span>
                    <CapabilityTag v-for="name in run.taskSnapshot.capabilities?.environment" :key="name" environment :name />
                  </dd></div>
                  <div><dt>{{ t('runs.destination') }}</dt><dd>{{ run.result.sink || sink || '—' }}</dd></div>
                  <div><dt>{{ t('runs.submitted') }}</dt><dd>{{ t('runs.submissions', { records: count(records(run)), batches: count(run.result.batches ?? run.progress?.batches) }) }}</dd></div>
                  <div v-if="run.progress?.currentTool"><dt>{{ t('runs.currentTool') }}</dt><dd>{{ run.progress.currentTool }}</dd></div>
                </dl>
              </section>
              <section class="run-info">
                <h3>{{ t('runs.usage') }}</h3>
                <dl>
                  <div><dt>{{ t('common.model') }}</dt><dd>{{ run.result.model || '—' }}</dd></div>
                  <div><dt>{{ t('runs.turns') }}</dt><dd>{{ count(run.result.turns ?? run.progress?.turns) }}</dd></div>
                  <div><dt>{{ t('runs.tokens') }}</dt><dd>{{ count(tokens(run)) }}</dd></div>
                  <div><dt>{{ t('overview.cost') }}</dt><dd>{{ cost(run) }}</dd></div>
                  <template v-if="run.result.usage">
                    <div><dt>{{ t('runs.io') }}</dt><dd>{{ count(run.result.usage.input) }} / {{ count(run.result.usage.output) }}</dd></div>
                    <div><dt>{{ t('runs.cache') }}</dt><dd>{{ count(run.result.usage.cacheRead) }} / {{ count(run.result.usage.cacheWrite) }}</dd></div>
                  </template>
                </dl>
              </section>
            </div>
            <pre v-else-if="tab === 'snapshot'" class="run-code">{{ JSON.stringify(run.taskSnapshot, null, 2) }}</pre>
            <template v-else-if="tab === 'records'">
              <p v-if="(run.result.sink || sink) === 'local'" class="run-note">{{ t('runs.local') }}</p>
              <RunRecords v-else :run="run" />
            </template>
            <RunResources v-else :run="run" :tab="tab" :events="events" />
          </div>
          <footer class="flex flex-wrap items-center gap-2 border-t px-4 py-4 sm:px-7">
            <span class="mr-auto text-xs text-muted-foreground">{{ active(run.status) ? connection && t(connection) : t('runs.endedLabel') }}</span>
            <Button v-if="active(run.status)" variant="ghost" size="icon-sm" :aria-label="t('runs.refresh')" @click="refresh"><RefreshCw /></Button>
            <RunActions :run="run" @changed="changed" />
          </footer>
        </template>
        <p v-else-if="!error" class="m-auto text-sm text-muted-foreground">{{ t('runs.loading') }}</p>
  </DetailDrawer>
</template>
