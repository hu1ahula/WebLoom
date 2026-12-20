<script setup lang="ts">
import { computed } from 'vue'
import { BookOpen, Braces, TriangleAlert } from '@lucide/vue'
import { TooltipContent, TooltipPortal, TooltipProvider, TooltipRoot, TooltipTrigger } from 'reka-ui'
const props = defineProps<{ name: string; description?: string; issue?: string; icon?: boolean; environment?: boolean }>()
const symbol = computed(() => props.environment ? Braces : BookOpen)
const tone = computed(() => {
  let n = 0
  for (const c of props.name) n = (31 * n + c.charCodeAt(0)) >>> 0
  return props.issue ? 'bg-red-500/10 text-red-600 dark:text-red-400' : [
    'bg-orange-500/12 text-orange-700 dark:text-orange-300', 'bg-sky-500/12 text-sky-700 dark:text-sky-300',
    'bg-teal-500/12 text-teal-700 dark:text-teal-300', 'bg-violet-500/12 text-violet-700 dark:text-violet-300',
    'bg-rose-500/10 text-rose-700 dark:text-rose-300', 'bg-indigo-500/10 text-indigo-700 dark:text-indigo-300',
  ][n % 6]
})
</script>
<template>
  <span v-if="icon" :class="tone" class="grid shrink-0 place-items-center rounded-[28%]" aria-hidden="true"><component :is="symbol" class="size-[52%]" /></span>
  <span v-else class="inline-flex max-w-full min-w-0 items-center gap-1 rounded-lg px-2 py-1 text-xs font-medium" :class="tone">
    <TooltipProvider v-if="issue || description" :delay-duration="250"><TooltipRoot>
      <TooltipTrigger as-child><span tabindex="0" class="inline-flex min-w-0 items-center gap-1.5 break-all">
        <TriangleAlert v-if="issue" class="size-3.5 shrink-0" /><component :is="symbol" v-else class="size-3.5 shrink-0" />{{ name }}
      </span></TooltipTrigger>
      <TooltipPortal><TooltipContent :side-offset="6" class="z-50 max-w-[min(340px,86vw)] rounded-lg bg-secondary px-3 py-2 text-xs break-words whitespace-pre-wrap text-secondary-foreground shadow-md">{{ issue || description }}</TooltipContent></TooltipPortal>
    </TooltipRoot></TooltipProvider>
    <template v-else><component :is="symbol" class="size-3.5 shrink-0" /><span class="break-all">{{ name }}</span></template>
    <slot />
  </span>
</template>
