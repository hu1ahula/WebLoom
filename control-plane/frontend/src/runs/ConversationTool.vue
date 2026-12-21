<script setup lang="ts">
import { t } from '@/i18n'
import { computed, ref } from 'vue'
import { ChevronRight, CodeXml, Copy, Wrench } from '@lucide/vue'
import type { Call } from './conversation'

const props = defineProps<{ call: Call; live: boolean; resultOnly?: boolean }>()
const open = ref(false)
const copied = ref('')
const script = computed(() => props.call.tool === 'codemode' && typeof props.call.args?.code === 'string')
const input = computed(() => script.value ? String(props.call.args!.code) : JSON.stringify(props.call.args, null, 2))
const state = computed(() => {
  if (props.call.result) return props.call.result.isError ? t('runs.failed') : t('runs.success')
  return props.live ? t('runs.waiting') : t('runs.noResultPage')
})
// Render tokens as text; never insert HTML from the model or visited site.
const tokens = computed(() => {
  const js = input.value ?? ''
  const re = /\/\/[^\n]*|\/\*[\s\S]*?\*\/|"(?:[^"\\\n]|\\.)*"|'(?:[^'\\\n]|\\.)*'|`(?:[^`\\]|\\.)*`|\b(?:async|await|const|let|var|return|function|if|else|for|of|in|throw|new|true|false|null|try|catch|while|\d+)\b/g
  const parts = []
  let pos = 0
  for (const m of js.matchAll(re)) {
    const text = m[0]
    if (pos < m.index) parts.push({ text: js.slice(pos, m.index) })
    parts.push({ text, style: text.startsWith('/') ? 'comment' : /^["'`]/.test(text) ? 'string' : 'keyword' })
    pos = m.index + text.length
  }
  parts.push({ text: js.slice(pos) })
  return parts
})
async function copy(text: string, label: string) {
  try {
    await navigator.clipboard.writeText(text)
    copied.value = label
  } catch { copied.value = 'failed' }
}
</script>

<template>
  <div class="call">
    <button class="head" :aria-expanded="open" @click="open = !open">
      <ChevronRight class="size-3.5" :class="{ 'rotate-90': open }" />
      <CodeXml v-if="call.tool === 'codemode'" class="size-4" /><Wrench v-else class="size-3.5" />
      <span class="min-w-0 text-left font-medium">{{ resultOnly ? t('runs.resultPrefix') : '' }}{{ call.tool === 'codemode' ? 'Code Mode' : call.tool }}</span>
      <span class="ml-auto text-xs whitespace-nowrap" :class="call.result?.isError ? 'text-red-500' : call.result ? 'text-emerald-600 dark:text-emerald-400' : 'text-muted-foreground'">{{ state }}</span>
    </button>
    <div v-if="open" class="border-t px-3 pb-3">
      <template v-if="!resultOnly">
        <div class="caption">
          {{ script ? 'JavaScript' : t('runs.arguments') }}
          <button v-if="input" @click="copy(input, 'input')"><Copy />{{ copied === 'input' ? t('common.copied') : t('runs.copyArgs') }}</button>
        </div>
        <pre v-if="script"><span v-for="(token,i) in tokens" :key="i" :class="token.style">{{ token.text }}</span></pre>
        <pre v-else-if="input">{{ input }}</pre>
        <p v-else>{{ call.argsOmitted === 'size' ? t('runs.tooLarge') : call.argsOmitted === 'credentials' ? t('runs.sensitive') : t('runs.noArgs') }}</p>
      </template>
      <template v-if="call.result">
        <div class="caption">
          {{ live ? t('runs.summary') : t('runs.result') }}
          <button v-if="call.result.text" @click="copy(call.result.text, 'result')"><Copy />{{ copied === 'result' ? t('common.copied') : t('runs.copyResult') }}</button>
        </div>
        <pre v-if="call.result.text">{{ call.result.text }}</pre>
        <p v-else>{{ live ? t('runs.afterEnd') : t('runs.noOutput') }}</p>
        <p v-if="call.result.truncated">{{ t('runs.truncated') }}</p>
      </template>
      <p v-if="copied === 'failed'" role="status">{{ t('common.copyFailed') }}</p>
    </div>
  </div>
</template>

<style scoped>
.call { margin-top: 9px; border: 1px solid var(--border); border-radius: 10px; font-size: 13px; }
.head { display: flex; align-items: center; gap: 8px; width: 100%; padding: 11px 12px; border-radius: inherit; background: color-mix(in srgb, var(--accent) 48%, transparent); }
.head:hover { background: var(--accent); }
.head svg { flex-shrink: 0; color: var(--muted-foreground); }
.caption, .caption button { display: flex; align-items: center; gap: 5px; color: var(--muted-foreground); font-size: 12px; }
.caption { margin: 12px 0 7px; justify-content: space-between; }
.caption svg { width: 13px; height: 13px; }
.caption button:hover { color: var(--foreground); }
pre { padding: 12px; border-radius: 7px; background: var(--accent); font-size: 12px; line-height: 1.75; white-space: pre-wrap; overflow-wrap: anywhere; max-height: 40vh; overflow: auto; }
p, .comment { color: var(--muted-foreground); }
.string { color: light-dark(#067052, #72dfae); }
.keyword { color: light-dark(#7341bf, #c3a2fc); }
</style>
