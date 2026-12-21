<script setup lang="ts">
import { t } from '@/i18n'
import { computed } from 'vue'
import { ChevronLeft, ChevronRight } from '@lucide/vue'
import { Button } from '@/components/ui/button'
const props = defineProps<{ total: number; size: number; page: number }>()
const emit = defineEmits<{ change: [page: number] }>()
const last = computed(() => Math.max(1, Math.ceil(props.total / props.size)))
const numbers = computed(() => {
  const start = Math.max(1, Math.min(props.page - 2, last.value - 4))
  return Array.from({ length: Math.min(5, last.value) }, (_, i) => start + i)
})
</script>
<template>
  <nav :aria-label="t('common.pagination')" class="flex items-center gap-1">
    <Button variant="ghost" size="icon-sm" :aria-label="t('common.previous')" :disabled="page <= 1" @click="emit('change', page - 1)"><ChevronLeft /></Button>
    <Button v-for="n in numbers" :key="n" size="icon-sm" :aria-current="page === n ? 'page' : undefined" :variant="page === n ? 'secondary' : 'ghost'" @click="emit('change', n)">{{ n }}</Button>
    <Button variant="ghost" size="icon-sm" :aria-label="t('common.next')" :disabled="page >= last" @click="emit('change', page + 1)"><ChevronRight /></Button>
  </nav>
</template>
