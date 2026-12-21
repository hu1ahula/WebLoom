<script setup lang="ts">
import { t } from '@/i18n'
import { computed, ref } from 'vue'
import { ArrowDown, ArrowUp, ChevronRight, GripVertical, Plus, SlidersHorizontal, X } from '@lucide/vue'
import { blank, bounds, fieldName, types, type Field, type Kind } from './model'

const props = defineProps<{ field: Field; siblings?: Field[]; index?: number; locked: boolean; position: string; depth: number }>()
const open = ref(true), settings = ref(false), dragging = ref(false)
const group = computed(() => ['array','object'].includes(props.field.type))
const duplicate = computed(() => props.siblings?.some((v,i) => i !== props.index && v.name === props.field.name))
const constraints = computed(() => !!(props.field.min || props.field.max || props.field.choices))
function changeType(event: Event) {
  const select = event.target as HTMLSelectElement
  const f = props.field, next = select.value as Kind
  if ((f.children.length || f.item || constraints.value) && !window.confirm(t('datasets.changeType'))) {
    select.value = f.type
    return
  }
  Object.assign(f, blank(next, f.name), { key: f.key, required: f.required, title: f.title, description: f.description })
  open.value = true
  settings.value = false
}
function move(from: number, to: number) {
  const list = props.siblings
  if (!list || props.locked || from<0 || from>=list.length || to<0 || to>=list.length || from===to) return
  list.splice(to,0,list.splice(from,1)[0]!)
}
function drag(active: boolean) {
  dragging.value = active
  dragged = active ? props.field : undefined
}
function drop() {
  const from = props.siblings?.indexOf(dragged!) ?? -1
  if (from >= 0) move(from,props.index!)
  dragging.value = false
  dragged = undefined
}
</script>
<script lang="ts">
let dragged: Field | undefined
</script>
<template>
  <div class="ds-row ds-edit-row" :class="{ dragging, 'ds-item': !siblings }" @dragover.prevent @drop.prevent="drop">
    <div v-if="!locked && siblings" class="ds-grip" draggable="true" tabindex="0" :title="t('datasets.drag')" :aria-label="t('datasets.reorder', { position })"
      @keydown.up.prevent.self="move(index!,index!-1)" @keydown.down.prevent.self="move(index!,index!+1)" @dragstart="drag(true)" @dragend="drag(false)">
      <GripVertical /><span>{{ t('datasets.row', { position }) }}</span>
      <button type="button" :disabled="!index" :aria-label="t('datasets.up', { position })" @click="move(index!,index!-1)"><ArrowUp /></button>
      <button type="button" :disabled="index === siblings.length-1" :aria-label="t('datasets.down', { position })" @click="move(index!,index!+1)"><ArrowDown /></button>
    </div>
    <span v-else-if="!locked" class="ds-item-gap" />
    <div class="flex min-w-0 items-center gap-1">
      <button v-if="group" type="button" :aria-expanded="open" :aria-label="t('datasets.toggleChildren', { position })" @click="open=!open"><ChevronRight :class="['size-4',{'rotate-90':open}]" /></button>
      <label v-if="siblings" class="flex-1"><span>{{ t('datasets.name') }}</span><input v-model="field.name" :aria-label="t('datasets.rowName', { position })" :disabled="locked" maxlength="64" :placeholder="t('datasets.exampleName')" spellcheck="false" :aria-invalid="!!field.name && (!fieldName.test(field.name) || duplicate)" /></label>
      <span v-else class="text-xs text-muted-foreground">{{ t('datasets.arrayItem') }}</span>
    </div>
    <label><span>{{ t('datasets.displayName') }}</span><input v-model="field.title" :aria-label="t('datasets.rowTitle', { position })" maxlength="100" :placeholder="t('common.optional')" /></label>
    <label><span>{{ t('common.type') }}</span><select :value="field.type" :aria-label="t('datasets.rowType', { position })" :disabled="locked" @change="changeType"><option v-for="t in types" :key="t" :value="t" :disabled="depth>=10 && (t==='object'||t==='array')">{{ t }}</option></select></label>
    <label v-if="siblings" class="ds-check"><span>{{ t('common.required') }}</span><input v-model="field.required" type="checkbox" :aria-label="t('datasets.rowRequired', { position })" :disabled="locked" /></label><span v-else />
    <div class="ds-desc flex min-w-0 items-center gap-1">
      <label class="flex-1"><span>{{ t('datasets.description') }}</span><input v-model="field.description" :aria-label="t('datasets.rowDescription', { position })" :disabled="locked" :title="field.description" :placeholder="t('datasets.describe')" /></label>
      <button v-if="field.type!=='object'" type="button" class="p-1.5" :class="constraints ? 'text-primary' : 'text-muted-foreground'" :title="t('datasets.constraints')" :aria-label="t('datasets.rowConstraints', { position })" :aria-expanded="settings" @click="settings=!settings"><SlidersHorizontal class="size-4" /></button>
    </div>
    <button v-if="!locked && siblings" class="ds-drop" type="button" :aria-label="t('datasets.deleteRow', { position })" @click="siblings.splice(index!,1)"><X /></button>
  </div>
  <div v-if="settings" class="ds-constraints">
    <label v-for="(key,i) in bounds[field.type]" :key="key">{{ key }}<input v-model="field[i?'max':'min']" :disabled="locked" :placeholder="t('common.unlimited')" inputmode="decimal" /></label>
    <label v-if="field.type!=='array'">{{ t('datasets.enum') }}<input v-model="field.choices" :disabled="locked" :placeholder="t('datasets.enumHint')" /></label>
  </div>
  <div v-if="group && open" class="ds-children">
    <SchemaRow v-if="field.item" :field="field.item" :locked="locked" :position="position+'[]'" :depth="depth+1" />
    <template v-else>
      <SchemaRow v-for="(child,i) in field.children" :key="child.key" :field="child" :siblings="field.children" :index="i" :locked="locked" :position="`${position}.${i+1}`" :depth="depth+1" />
      <button v-if="!locked" type="button" class="my-1 flex items-center gap-1 px-1 py-1.5 text-xs text-muted-foreground hover:text-foreground" :aria-label="t('datasets.addChildAt', { position })" @click="field.children.push(blank())"><Plus class="size-3.5" />{{ t('datasets.addChild') }}</button>
    </template>
  </div>
</template>
