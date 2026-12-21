<script setup lang="ts">
import { t, useNotice } from '@/i18n'
import { computed, onUnmounted, ref, shallowRef, watch } from 'vue'
import { Download } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { api, ApiError, message, request } from '@/lib/api'
import { active, count, type RunDetail, type WorkerEvent } from './model'
import EventTimeline from './EventTimeline.vue'
import RunConversation from './RunConversation.vue'
import type { Message } from './conversation'

interface Artifact { name: string; size: number }
const props = defineProps<{ run: RunDetail; events: WorkerEvent[]; tab: 'events' | 'session' | 'artifacts' }>()
const live = computed(() => active(props.run.status))
const base = `runs/${props.run.id}/`
const page = ref(1)
// The drawer remounts this component on tab changes. Keep each window bounded.
const limit = props.tab === 'events' ? 80 : 20
const history = shallowRef<WorkerEvent[]>([])
const session = shallowRef<Message[]>([])
const unavailable = ref(false)
const artifacts = shallowRef<Artifact[]>([])
const loading = ref(false)
const more = ref(false)
const error = useNotice()
const downloading = ref('')
const downloadError = useNotice()
let current: AbortController | undefined
const downloadRequest = new AbortController()
async function load() {
  current?.abort()
  if (live.value && props.tab !== 'artifacts') return
  const { signal } = current = new AbortController()
  loading.value = true
  error.value = ''
  unavailable.value = false
  const offset = (page.value - 1) * limit
  try {
    if (props.tab === 'artifacts') {
      const files = await api<Artifact[]>(base+'artifacts', { signal })
      if (!signal.aborted) artifacts.value = files
    } else {
      const path = `${base}${props.tab}?limit=${limit+1}&offset=${offset}`
      const items = await api<(Message | WorkerEvent)[]>(path, { signal })
      if (signal.aborted) return
      more.value = items.length > limit
      if (props.tab === 'events') history.value = items.slice(0, limit) as WorkerEvent[]
      else session.value = items.slice(0, limit) as Message[]
    }
  } catch (e) {
    if (signal.aborted) return
    if (props.tab === 'session' && e instanceof ApiError && e.status === 404) {
      unavailable.value = true
      session.value = []
      more.value = false
    } else error.value = () => message(e)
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
  } catch (e) { downloadError.value = () => message(e) }
  finally { downloading.value = '' }
}
watch([page, live], load, { immediate: true })
onUnmounted(() => { current?.abort(); downloadRequest.abort() })
</script>

<template>
  <p v-if="error" class="run-note" role="alert">{{ error }} <Button variant="outline" size="sm" @click="load">{{ t('common.retry') }}</Button></p>
  <p v-else-if="loading" class="run-note">{{ t('common.loading') }}</p>
  <template v-else>
    <template v-if="tab === 'artifacts'">
      <p v-if="!artifacts.length" class="run-note">{{ t('runs.noArtifacts') }}</p>
      <p v-if="downloadError" class="run-note" role="alert">{{ downloadError }}</p>
      <div v-for="file in artifacts" :key="file.name" class="run-item flex items-center gap-2">
        <span class="mr-auto truncate" :title="file.name">{{ file.name }}</span>
        <span class="text-xs text-muted-foreground">{{ count(file.size) }} B</span>
        <Button variant="ghost" size="icon-sm" :aria-label="t('data.downloadAs', { format: file.name })" :disabled="!!downloading" @click="download(file)"><Download /></Button>
      </div>
    </template>
    <template v-else>
      <template v-if="tab === 'events'">
        <p v-if="run.progress?.missing" class="mb-3 text-sm text-primary">{{ t('runs.missing', { count: run.progress.missing }) }}</p>
        <EventTimeline :events="live ? events : history" :live="live" />
      </template>
      <RunConversation v-else :run="run" :live="live" :events="events" :messages="session" :page="page" :unavailable="unavailable" />
      <div v-if="!live && (more || page > 1)" class="flex items-center justify-center gap-3 text-sm">
        <Button size="sm" variant="outline" :disabled="page === 1" @click="page--">{{ t('common.previous') }}</Button>{{ page }}
        <Button size="sm" variant="outline" :disabled="!more" @click="page++">{{ t('common.next') }}</Button>
      </div>
    </template>
  </template>
</template>
