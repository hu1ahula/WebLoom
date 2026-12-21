<script setup lang="ts">
import { t } from '@/i18n'
import { computed, ref } from 'vue'
import type { Schema } from '@/datasets/model'
import { nested, text } from './model'
const props = defineProps<{ value: unknown; schema?: Schema; depth?: number }>()
const open = ref(!props.depth), limit = ref(50)
const entries = computed(() => {
  const v = props.value
  if (!nested(v)) return []
  if (Array.isArray(v)) return v.slice(0,limit.value).map((value,i) => ({ key: `[${i}]`, value, schema: props.schema?.items }))
  const order = new Set([...(props.schema?.['x-order'] ?? []), ...Object.keys(v)])
  return [...order].filter(key => Object.hasOwn(v,key)).map(key => ({ key, value:v[key], schema:props.schema?.properties?.[key] }))
})
</script>
<template>
  <details v-if="nested(value)" :open="open" @toggle="open = ($event.target as HTMLDetailsElement).open">
    <summary class="cursor-pointer text-muted-foreground">{{ text(value) }}</summary>
    <div v-if="open" class="my-1 border-l pl-2 sm:pl-3">
      <div v-for="item in entries" :key="item.key" class="flex flex-wrap items-baseline gap-x-2 py-0.5">
        <span class="text-muted-foreground" :title="item.key">{{ item.schema?.title || item.key }}</span>
        <NestedValue :value="item.value" :schema="item.schema" :depth="(depth ?? 0)+1" />
      </div>
      <button v-if="Array.isArray(value) && value.length>limit" class="text-xs underline" @click="limit+=50">{{ t('common.more') }}</button>
    </div>
  </details>
  <span v-else>{{ text(value) }}</span>
</template>
