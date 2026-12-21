<script setup lang="ts">
import { t } from '@/i18n'
import { computed, ref } from 'vue'
import { Bot, Copy, UserRound } from '@lucide/vue'
import { conversation, liveMessages, type Message } from './conversation'
import type { RunDetail, WorkerEvent } from './model'
import ConversationTool from './ConversationTool.vue'

const props = defineProps<{
  run: RunDetail; live: boolean; events: WorkerEvent[]; messages: Message[]; page: number; unavailable: boolean
}>()
const copied = ref('')
const instruction = computed(() => props.run.taskSnapshot.instruction)
const preview = computed(() => {
  const { name, goal, scope, strategy, entryURLs, completionCriteria } = instruction.value
  // The snapshot has not passed through the session projection. Avoid exposing
  // credentials typed directly into the instruction or embedded in the URL.
  return [goal || name, scope && t('runs.scope', { scope }), entryURLs?.length && t('runs.urls', { urls: entryURLs.join(t('common.separator')) }),
    strategy && t('runs.strategy', { strategy }), completionCriteria && t('runs.criteria', { completionCriteria })].filter(Boolean).join('\n')
    .replace(/https?:\/\/[^/\s]+@\S+|wss?:\/\/\S+/gi, '[redacted]')
    .replace(/(?:\b(?:user(?:[_. -]?name)?|login|pass(?:[_. -]?word)?|pwd|passwd|token|api[_-]?key|authorization|cookie)|用户名|密码)["']?\s*[:=：].*/gi, '[redacted]')
})
const rows = computed(() => {
  const items = props.live ? liveMessages(props.events) : conversation(props.messages)
  if (props.page === 1 && (items[0]?.role !== 'user' || !items[0].text)) {
    const snapshot: Message = { role: 'user', text: preview.value }
    if (items[0]?.role === 'user') items.shift()
    items.unshift(snapshot)
  }
  return items
})
const fallback = computed(() => props.live || props.messages[0]?.role !== 'user' || !props.messages[0]?.text)
async function copy(text: string, index: number) {
  try {
    await navigator.clipboard.writeText(text)
    copied.value = String(index)
  } catch { copied.value = 'failed' }
}
</script>

<template>
  <section :aria-label="t('runs.conversation')" class="conversation">
    <p v-if="live" class="note">{{ t('runs.preview') }}</p>
    <p v-else-if="unavailable || !messages.length" class="note">{{ t('runs.noSession') }}</p>
    <article v-for="(item,i) in rows" :key="live && item.turn ? `turn-${item.turn}` : i" :class="{ user: item.role === 'user' }">
      <ConversationTool v-if="item.role === 'toolResult'" :call="{ tool: item.tool || t('runs.tool'), result: item }" :live="live" result-only />
      <template v-else-if="item.role">
        <header>
          <template v-if="item.role === 'user'">
            <UserRound /><strong>{{ t('runs.prompt') }}</strong>
            <span v-if="page === 1 && i === 0 && fallback">{{ t('runs.taskSnapshot') }}</span>
          </template>
          <template v-else>
            <Bot /><strong>{{ t('runs.assistant') }}</strong><span v-if="item.turn">{{ t('runs.turn', { turn: item.turn }) }}</span>
          </template>
          <button v-if="item.text" :aria-label="item.role === 'user' ? t('runs.copyPrompt') : t('runs.copyReply')" @click="copy(item.text, i)">
            <Copy />{{ copied === String(i) ? t('common.copied') : t('common.copy') }}
          </button>
        </header>
        <div v-if="item.text" class="body">
          <strong v-if="page === 1 && !i && !fallback && instruction.goal && item.text.includes(instruction.goal) && item.text !== instruction.goal" class="mb-2 block">{{ instruction.goal }}</strong>
          <div class="whitespace-pre-wrap">{{ item.text }}</div>
        </div>
        <p v-else-if="!item.calls?.length" class="note">{{ item.stopReason === 'error' ? t('runs.modelFailed') : t('runs.emptyText') }}</p>
        <ConversationTool v-for="(call,j) in item.calls" :key="call.id || j" :call="call" :live="live" />
      </template>
      <p v-if="item.truncated && item.role !== 'toolResult'" class="note">{{ item.role ? t('runs.truncated') : t('runs.largeMessage') }}</p>
    </article>
    <p v-if="live && rows.length === 1" class="note">{{ t('runs.awaiting') }}</p>
    <p v-if="copied === 'failed'" role="status">{{ t('common.copyFailed') }}</p>
  </section>
</template>

<style scoped>
.conversation { max-width: 920px; margin: auto; padding-bottom: 12px; }
.note { font-size: 12px; color: var(--muted-foreground); margin-block: 8px; }
article { margin-bottom: 24px; }
header { display: flex; align-items: center; gap: 8px; font-size: 12px; color: var(--muted-foreground); margin-bottom: 9px; }
header strong { color: var(--foreground); font-size: 14px; }
header > svg { color: var(--primary); width: 18px; height: 18px; }
header button { display: flex; align-items: center; gap: 4px; margin-left: auto; padding: 4px; }
header button:hover { color: var(--foreground); }
header button svg { width: 13px; height: 13px; }
.body { line-height: 1.8; overflow-wrap: anywhere; }
.user { margin-left: auto; width: fit-content; max-width: 94%; margin-top: 8px; }
.user header > svg { color: var(--muted-foreground); }
.user .body { padding: 13px 16px; background: var(--accent); border-radius: 14px 3px 14px 14px; max-height: max(230px, 35vh); overflow-y: auto; scrollbar-width: thin; }
@media (width < 540px) { .user { max-width: 100%; } }
</style>
