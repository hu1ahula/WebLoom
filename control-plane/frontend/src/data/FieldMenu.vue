<script setup lang="ts">
import { t } from '@/i18n'
import { computed, ref } from 'vue'
import { ArrowDown, ArrowUp, Columns3, GripVertical, Search } from '@lucide/vue'
import { PopoverRoot, PopoverTrigger, PopoverContent, PopoverPortal } from 'reka-ui'
import { defaults, stamp, title, type Dataset, type Column } from './model'
const props = defineProps<{ dataset: Dataset }>()
const columns = defineModel<Column[]>({ required: true })
const search = ref(''), dragging = ref('')
const matched = computed(() => columns.value.filter(c => (title(c) + ' ' + c.name + ' ' + c.description).toLowerCase().includes(search.value.toLowerCase().trim())))
const count = computed(() => columns.value.filter(c => c.visible).length)
function move(name: string, to: number) {
  const list = columns.value.slice()
  const index = list.findIndex(c => c.name === name)
  if (index < 0 || to < 0 || to >= list.length) return
  const [col] = list.splice(index, 1)
  list.splice(to, 0, col!)
  columns.value = list
}
</script>
<template>
  <PopoverRoot @update:open="search = ''">
    <PopoverTrigger class="data-action" :aria-label="t('data.fieldSettings')"><Columns3 /><span>{{ t('data.fieldSettings') }}</span></PopoverTrigger>
    <PopoverPortal>
      <PopoverContent class="data-panel field-panel" align="end" :side-offset="7" :collision-padding="12" :aria-label="t('data.fieldSettings')">
        <div class="flex items-center justify-between px-1 pb-3"><strong class="font-medium">{{ t('data.shown', { count }) }}</strong><button class="text-xs text-muted-foreground" @click="columns = defaults(props.dataset); search = ''">{{ t('common.restore') }}</button></div>
        <label class="data-search"><Search /><input v-model="search" :placeholder="t('data.searchFields')" :aria-label="t('data.searchFields')" /></label>
        <div class="pick-results">
          <div v-for="col in matched" :key="col.name" class="field-item" :class="{ dragging: dragging === col.name }" draggable="true"
            @dragstart="dragging = col.name" @dragend="dragging = ''" @dragover.prevent @drop.prevent="move(dragging, columns.indexOf(col))">
            <GripVertical class="cursor-grab text-muted-foreground" />
            <label class="flex min-w-0 flex-1 items-center gap-2"><input v-model="col.visible" type="checkbox" :disabled="col.visible && count === 1" :aria-label="title(col)"/>
              <span class="truncate" :title="col.description">{{ title(col) }} <small v-if="col.name !== stamp.name">{{ col.label ? col.name : col.description }}</small></span>
            </label>
            <button :disabled="col === columns[0]" :aria-label="t('data.moveUp', { field: title(col) })" @click="move(col.name, columns.indexOf(col)-1)"><ArrowUp /></button>
            <button :disabled="col === columns.at(-1)" :aria-label="t('data.moveDown', { field: title(col) })" @click="move(col.name, columns.indexOf(col)+1)"><ArrowDown /></button>
          </div>
          <p v-if="!matched.length">{{ t('data.noFields') }}</p>
        </div>
      </PopoverContent>
    </PopoverPortal>
  </PopoverRoot>
</template>
