import { t, useNotice } from '@/i18n'
import { onUnmounted, ref, shallowRef } from 'vue'
import { createParser } from 'eventsource-parser'
import { api, message, request } from '@/lib/api'
import { active, type Progress, type RunDetail, type Status, type WorkerEvent } from './model'

// One stream per open drawer. Archive pages are fetched separately after completion.
export function useRunDetail(id: string, changed: () => void) {
  const run = shallowRef<RunDetail>()
  const events = shallowRef<WorkerEvent[]>([])
  const error = useNotice()
  const connection = ref('')
  const sink = ref('')
  const path = `runs/${id}`
  const lifetime = new AbortController()
  const { signal } = lifetime
  let stream: AbortController | undefined
  let last = 0
  let retry: number
  let update: number | undefined
  let version = 0

  function stopStream() {
    stream?.abort()
    stream = undefined
    window.clearTimeout(retry)
    window.clearTimeout(update)
    update = undefined
    connection.value = ''
  }

  async function refresh() {
    const sequence = ++version
    const prior = run.value?.status
    try {
      const detail = await api<RunDetail>(path, { signal })
      if (signal.aborted || sequence !== version) return
      // Keep the snapshot and archived result accessible if monitoring is unavailable.
      run.value = { ...detail, taskName: detail.taskSnapshot.instruction.name, progress: run.value?.progress }
      error.value = ''
      if (active(detail.status)) {
        if (!stream) void subscribe()
      } else {
        stopStream()
        if (prior && active(prior)) changed()
      }
      await readProgress(sequence)
    } catch (e) {
      if (signal.aborted || sequence !== version) return
      error.value = () => message(e)
      if (prior && active(prior) && !stream) retry = window.setTimeout(refresh, 5000)
    }
  }

  async function readProgress(sequence: number) {
    try {
      const progress = await api<Progress>(`${path}/progress`, { signal })
      const r = run.value
      if (!signal.aborted && sequence === version && r && progress.seq >= (r.progress?.seq ?? 0)) {
        run.value = { ...r, progress: progress.seq ? progress : undefined }
        error.value = ''
      }
    } catch (e) {
      if (!signal.aborted && sequence === version) error.value = () => t('runs.progressFailed', { error: message(e) })
    }
  }

  // Fold bursts of tool events into one read of the server's canonical progress.
  function scheduleProgress() {
    if (update != null) return
    update = window.setTimeout(async () => {
      const cursor = last
      await readProgress(version)
      update = undefined
      if (stream && last > cursor) scheduleProgress()
    }, 400)
  }

  async function subscribe() {
    window.clearTimeout(retry)
    const subscription = stream = new AbortController()
    connection.value = last ? 'runs.reconnecting' : 'runs.connecting'
    try {
      const response = await request(`${path}/stream`, {
        headers: { Accept: 'text/event-stream', 'Last-Event-ID': String(last) }, signal: subscription.signal,
      })
      if (subscription.signal.aborted) return
      if (!response.body || !response.headers.get('content-type')?.includes('text/event-stream')) throw Error()
      connection.value = 'runs.live'
      const parser = createParser({ onEvent(item) {
        if (subscription.signal.aborted) return
        if (item.event === 'status') {
          const { status } = JSON.parse(item.data) as { status: Status }
          if (!active(status)) stopStream()
          if (status !== run.value?.status) void refresh()
        } else if (item.event === 'worker') {
          const event: WorkerEvent = JSON.parse(item.data)
          if (event.seq <= last) return
          last = event.seq
          if (event.sink) sink.value = event.sink
          events.value = [...events.value.slice(-99), event]
          if (last > (run.value?.progress?.seq ?? 0)) scheduleProgress()
        }
      } })
      const reader = response.body.pipeThrough(new TextDecoderStream()).getReader()
      while (!subscription.signal.aborted) {
        const { value, done } = await reader.read()
        if (done) break
        parser.feed(value)
      }
    } catch {
      // The server ends a normal stream with a terminal status. Retry unexpected disconnects only.
    } finally {
      if (stream === subscription && !signal.aborted) {
        subscription.abort()
        stream = undefined
        connection.value = 'runs.interrupted'
        retry = window.setTimeout(refresh, 2500)
      }
    }
  }

  function stop() {
    lifetime.abort()
    stopStream()
  }
  onUnmounted(stop)
  void refresh()
  return { run, events, error, connection, sink, refresh, stop }
}
