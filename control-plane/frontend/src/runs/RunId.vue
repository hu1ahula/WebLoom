<script setup lang="ts">
import { t } from '@/i18n'
import { ref } from 'vue'
import { Copy, Check } from '@lucide/vue'
import { shortId } from './model'
const props = defineProps<{ id: string; full?: boolean; label?: string }>()
const copied = ref(false)
async function copy() {
  try {
    await navigator.clipboard.writeText(props.id)
    copied.value = true
    setTimeout(() => copied.value = false, 1400)
  } catch { window.prompt(t('runs.copyPromptId', { label: props.label ?? ' Run ID' }), props.id) }
}
</script>
<template>
  <button class="run-id inline-flex min-w-0 max-w-full items-center gap-1.5 text-xs text-muted-foreground hover:text-foreground" :title="copied ? t('common.copied') : id" :aria-label="label ? t('runs.copyId', { label }) : t('runs.copyRun')" @click.stop="copy">
    <span v-if="full" class="break-all text-left font-mono">{{ id }}</span>
    <template v-else>
      <span class="short-id truncate font-mono">{{ shortId(id) }}</span>
      <span class="short-tail truncate font-mono">…{{ id.slice(-8) }}</span>
    </template>
    <component :is="copied ? Check : Copy" class="size-3 shrink-0" :class="{ 'text-primary': copied }" />
  </button>
</template>
