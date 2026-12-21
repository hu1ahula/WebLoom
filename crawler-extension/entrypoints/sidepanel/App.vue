<script setup lang="ts">
import { computed, nextTick, onMounted, ref, shallowRef } from 'vue'
import { ArrowUp, Check, ChevronRight, CircleAlert, LoaderCircle, MousePointer2, MousePointerSquareDashed,
  Settings2, Square, SquarePen, Unplug, X, Zap } from '@lucide/vue'
import { runAgent, type Message } from '../../lib/agent'
import { useBrowser } from '../../lib/browser'
import { withMarks, type Mark } from '../../lib/marks'
import { loadSettings, endpoint, type Settings } from '../../lib/settings'
import Button from './Button.vue'
import Markdown from './Markdown.vue'
import Preferences from './Preferences.vue'

type Line = { role: 'user' | 'assistant' | 'tool' | 'notice'; text: string; marks?: Mark[]; name?: string; params?: string; image?: string; error?: boolean }
const lines = ref<Line[]>([]), history: Message[] = []
const settings = shallowRef<Settings>({ base: '', key: '', model: '', remember: false })
const preferences = ref(false), notice = ref(''), input = ref(''), tokens = ref<number>()
const running = shallowRef<AbortController>(), log = ref<HTMLElement>()
function notify(message: string) { notice.value = message }
function stop() {
  if (!running.value) return
  running.value.abort(); running.value = undefined
  lines.value.push({ role: 'notice', text: '本轮已停止' })
}
const { target, url, busy, marking, controlled, marks, request, connect, disconnect, control, refuse,
  toggleMarks, locate, clearMarks, runner } = useBrowser(notify, stop)
const host = computed(() => url.value ? new URL(url.value).host : '')
const status = computed(() => !target.value ? '未连接' : controlled.value ? 'Agent 控制中' : '用户控制 · Agent 只读')
const ready = computed(() => !busy.value && Boolean(input.value.trim() || marks.value.length))
const grant = () => control(true)
async function initialize() {
  try { settings.value = await loadSettings() } catch { notify('无法读取配置，请检查模型设置。') }
}
onMounted(initialize)
function reset() {
  if ((lines.value.length || marks.value.length || input.value) && !confirm('新建对话将清空当前消息和标注，无法恢复。继续吗？')) return
  stop(); history.length = 0; lines.value = []; clearMarks(); input.value = notice.value = ''; tokens.value = undefined
  if (controlled.value) void control(false)
  if (marking.value) void toggleMarks()
}
function scroll(force = false) {
  const el = log.value
  if (el && (force || el.scrollHeight - el.scrollTop - el.clientHeight < 70)) void nextTick(() => { el.scrollTop = el.scrollHeight })
}
function saved(data: Settings) {
  if (settings.value.base !== data.base && lines.value.length) {
    stop(); history.length = 0; lines.value = []; tokens.value = undefined
  }
  settings.value = data; preferences.value = false; notice.value = ''
}
async function send() {
  if (running.value || !ready.value) return
  const config = settings.value
  if (!config.key) { preferences.value = true; return }
  const controller = new AbortController(), signal = controller.signal
  running.value = controller; notice.value = ''
  try {
    if (!await chrome.permissions.contains({ origins: [endpoint(config.base).origin] })) throw Error('请在设置中重新授权模型接口。')
    if (marking.value) await toggleMarks()
    signal.throwIfAborted()
    const text = input.value.trim(), batch = [...marks.value]
    history.push({ role: 'user', content: withMarks(text, batch) })
    lines.value.push({ role: 'user', text, marks: batch }); scroll(true)
    clearMarks(); input.value = ''; tokens.value = undefined
    let current: Line | undefined, total = 0, known = true
    await runAgent(config, history, signal, {
      start() { current = undefined },
      text(delta) {
        if (!current) {
          lines.value.push({ role: 'assistant', text: '' }); current = lines.value.at(-1)!
        }
        current.text += delta; scroll()
      },
      tool(call, output, failed) {
        if (!output) {
          lines.value.push({ role: 'tool', text: '', name: call.function.name, params: call.function.arguments })
          current = lines.value.at(-1)!
        } else if (current) {
          current.text = output.text; current.image = output.image; current.error = failed
        }
        scroll()
      },
      usage(n) { if (n === undefined) known = false; else total += n; tokens.value = known ? total : undefined },
    }, runner(signal), () => `${status.value} ${host.value}`)
  } catch (e) {
    if (!signal.aborted) {
      const text = e instanceof TypeError ? '连接模型失败，请检查服务地址和网络。' : e instanceof Error ? e.message : '本轮执行失败。'
      lines.value.push({ role: 'notice', text, error: true }); scroll(true)
    }
  } finally {
    if (running.value === controller) running.value = undefined
  }
}
function keydown(e: KeyboardEvent) {
  if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); void send() }
}
</script>

<template>
  <header class="flex items-center gap-1">
    <img src="/loom.svg" alt="" width="25" height="25">
    <h1>WebLoom <span>Scout</span></h1>
    <Button aria-label="新建对话" title="新建对话" :disabled="busy" @click="reset"><SquarePen /></Button>
    <Button aria-label="模型设置" title="模型设置" :disabled="!!running" @click="preferences = true"><Settings2 /></Button>
  </header>
  <section class="connection flex items-center gap-1" :class="{ live: target, agent: controlled }">
    <i></i><div class="min-w-0 flex-1"><p class="truncate" :title="host">{{ host || '当前标签页' }}</p><small>{{ status }}</small></div>
    <Button v-if="!target" variant="outline" :disabled="busy || !!running" @click="connect()">连接当前页</Button>
    <template v-else>
      <Button :variant="controlled ? 'primary' : 'outline'" :disabled="busy" @click="controlled ? control(false) : grant()">
        <MousePointer2 v-if="controlled" />{{ controlled ? '用户接管' : '授权 Agent' }}
      </Button>
      <Button title="断开连接" aria-label="断开连接" :disabled="busy" @click="disconnect"><Unplug /></Button>
    </template>
  </section>
  <main ref="log" aria-label="对话">
    <section v-if="!lines.length" class="welcome">
      <div class="emblem"><MousePointerSquareDashed /></div>
      <h2>想采集页面上的哪些数据？</h2>
      <p>连接网页，标注感兴趣的内容。告诉我一条记录应该包含什么，我会帮你设计 JSON Schema 和采集任务。</p>
      <button v-if="!settings.key" class="setup" @click="preferences = true">配置模型 <ChevronRight /></button>
      <p class="tip">标注和网页观察将发送到所选模型。只连接可信页面，授权后 Agent 可跨站操作当前标签页。关闭侧栏前请复制需要保留的内容。</p>
    </section>
    <template v-for="(line, i) in lines" :key="i">
      <div v-if="line.role === 'user'" class="user-message">
        <div v-for="mark in line.marks" :key="mark.id" :title="mark.url" class="truncate"><b>{{ mark.id }}</b> {{ mark.text || mark.image }}</div>{{ line.text }}
      </div>
      <section v-else-if="line.role === 'assistant'" class="reply">
        <div class="byline"><img src="/loom.svg" alt="" width="16" height="16"> Scout</div>
        <Markdown :text="line.text" />
      </section>
      <details v-else-if="line.role === 'tool'" class="tool">
        <summary><ChevronRight /><span class="truncate">{{ line.name }}</span>
          <LoaderCircle v-if="!line.text && running && i === lines.length-1" class="animate-spin" />
          <CircleAlert v-else-if="line.error || !line.text" class="warning" /><Check v-else />
        </summary>
        <pre>{{ line.params }}</pre><pre>{{ line.text || (running ? '正在执行…' : '已停止') }}</pre>
        <img v-if="line.image" :src="line.image" alt="当前页面截图" />
      </details>
      <p v-else class="info" :class="{ warning: line.error }">{{ line.text }}</p>
    </template>
    <div v-if="running && !request" role="status" class="info flex items-center gap-2"><LoaderCircle class="animate-spin" /> 正在处理…</div>
  </main>
  <footer>
    <div v-if="notice" class="info flex items-center justify-between" role="alert">{{ notice }}<Button aria-label="关闭提示" @click="notice = ''"><X /></Button></div>
    <div v-if="request" class="authorization" role="alert">
      <strong>Agent 请求控制当前网页</strong><p>即将调用 {{ request }}。授权后可跨站操作，直到你接管或连接断开。</p>
      <div class="flex justify-end gap-2"><Button :disabled="busy" @click="refuse">拒绝</Button><Button variant="primary" :disabled="busy" @click="grant">允许操作</Button></div>
    </div>
    <div v-if="marking" class="hint">单击标注 · ↑ ↓ 调整层级 · Esc 结束</div>
    <div class="composer">
      <div v-if="marks.length" class="attachments">
        <div class="flex items-center justify-between"><small>已标注 {{ marks.length }} 项</small><button @click="clearMarks()">清空</button></div>
        <div v-for="mark in marks" :key="mark.id" class="flex items-center gap-1">
          <button class="min-w-0 flex-1 truncate text-left" :title="mark.url" :disabled="controlled" @click="locate(mark.id)"><b>{{ mark.id }}</b>{{ mark.text || mark.image }}</button>
          <button :aria-label="`移除标注 ${mark.id}`" @click="clearMarks(mark.id)"><X /></button>
        </div>
      </div>
      <textarea v-model="input" aria-label="采集需求" rows="2" placeholder="描述你的采集需求…" @keydown="keydown" />
      <div class="flex items-center gap-2">
        <Button :variant="marking ? 'primary' : 'outline'" :disabled="!target || controlled || busy || !!running" @click="toggleMarks"><MousePointerSquareDashed />{{ marking ? '结束标注' : '开始标注' }}</Button>
        <span class="min-w-0 flex-1 truncate text-right muted" :title="settings.model">{{ settings.model }}</span>
        <Button v-if="running" class="send" aria-label="停止" title="停止本轮" @click="stop"><Square fill="currentColor" /></Button>
        <Button v-else variant="primary" class="send" aria-label="发送" title="发送" :disabled="!ready" @click="send"><ArrowUp /></Button>
      </div>
    </div>
    <div class="footnote"><Zap /> {{ lines.length ? `本轮 Token：${tokens?.toLocaleString() ?? '未知'}` : '仅保留当前对话' }} · 关闭侧栏即清空</div>
  </footer>
  <Preferences v-if="preferences" :current="settings" :has-messages="!!lines.length" @saved="saved" @close="preferences = false" />
</template>
