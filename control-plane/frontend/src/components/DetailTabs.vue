<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'

const props = defineProps<{ active: string }>()
const nav = ref<HTMLElement>()
const transform = ref('')

function align() {
  const bar = nav.value
  const selected = bar?.querySelector('button[aria-pressed="true"]')
  if (!bar || !selected) return
  const { left, width } = selected.getBoundingClientRect()
  const x = left - bar.getBoundingClientRect().left + bar.scrollLeft
  transform.value = `translateX(${x}px) scaleX(${width})`
}

const observer = new ResizeObserver(align)
onMounted(() => {
  align()
  observer.observe(nav.value!)
  // Counts and font changes can shift a tab without resizing the bar.
  nav.value!.querySelectorAll('button').forEach(button => observer.observe(button))
})
watch(() => props.active, align, { flush: 'post' })
onUnmounted(() => observer.disconnect())
</script>

<template>
  <nav ref="nav" class="run-tabs">
    <slot />
    <span v-if="transform" class="tab-indicator" aria-hidden="true" :style="{ transform }" />
  </nav>
</template>
