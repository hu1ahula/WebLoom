<script setup lang="ts">
import { t } from '@/i18n'
import { computed, ref, watch } from 'vue'
import { Check, ChevronDown, X } from '@lucide/vue'
import { ComboboxAnchor, ComboboxContent, ComboboxInput, ComboboxItem, ComboboxPortal, ComboboxRoot, ComboboxTrigger, ComboboxViewport, TagsInputItem, TagsInputItemDelete, TagsInputRoot } from 'reka-ui'
import CapabilityTag from '@/components/CapabilityTag.vue'
import type { NamedOption } from './model'

const props = defineProps<{
  environment?: boolean
  items: NamedOption[]
  issues: Map<string, string>
  loading?: boolean
  error?: string
}>()
const emit = defineEmits<{ refresh: [] }>()
const label = computed(() => props.environment ? t('tasks.environment') : 'Skill')
const placeholder = computed(() => props.environment ? t('tasks.chooseVariables') : t('tasks.chooseSkills'))

const selected = defineModel<string[]>({ required: true })
const open = ref(false), search = ref('')
const byName = computed(() => new Map(props.items.map(item => [item.name, item])))
const available = computed(() => {
  const q = search.value.trim().toLowerCase()
  return props.items.filter(item => `${item.name} ${item.description}`.toLowerCase().includes(q))
})
watch(open, value => {
  if (value && !props.loading) emit('refresh')
  if (!value) search.value = ''
})
</script>
<template>
  <div class="mt-4">
    <p class="mb-2">{{ environment ? label : 'Skills' }} <span class="text-muted-foreground">{{ t('common.optionalNote') }}</span></p>
    <ComboboxRoot v-model="selected" v-model:open="open" multiple ignore-filter open-on-click open-on-focus>
      <ComboboxAnchor class="flex min-h-10 items-center gap-2 rounded-lg border px-2 py-1 focus-within:border-(--icon)" :class="{ 'border-red-500': issues.size }">
        <TagsInputRoot v-model="selected" class="flex min-w-0 flex-1 flex-wrap items-center gap-1.5">
          <TagsInputItem v-for="name in selected" :key="name" :value="name" class="inline-flex max-w-full">
            <CapabilityTag :environment :name :description="byName.get(name)?.description" :issue="issues.get(name)">
              <TagsInputItemDelete :aria-label="t('common.remove', { name })" class="rounded p-0.5 hover:bg-black/10"><X class="size-3.5" /></TagsInputItemDelete>
            </CapabilityTag>
          </TagsInputItem>
          <ComboboxInput v-model="search" :aria-label="placeholder" autocomplete="off" class="capability-search" :placeholder="open ? t('common.searchOptions') : selected.length ? '' : placeholder" />
        </TagsInputRoot>
        <ComboboxTrigger :aria-label="t('tasks.openOptions', { label })" class="p-1"><ChevronDown class="size-4" /></ComboboxTrigger>
      </ComboboxAnchor>
      <ComboboxPortal><ComboboxContent position="popper" align="start" :side-offset="5" :hide-when-empty="false" :class="environment ? 'environment-dropdown' : 'skill-dropdown'" class="capability-dropdown z-20 overflow-hidden rounded-xl border bg-card p-1 shadow-lg">
        <ComboboxViewport class="capability-options overflow-y-auto overscroll-contain">
          <p v-if="loading || error || !available.length" class="p-3 text-sm text-muted-foreground">{{ loading ? t('common.loading') : error || t('tasks.noOptions', { label }) }}</p>
          <template v-else><ComboboxItem v-for="s in available" :key="s.name" :value="s.name" class="flex cursor-pointer items-start gap-3 rounded-lg p-3 text-sm outline-none data-[highlighted]:bg-accent">
            <span class="mt-0.5 grid size-4 shrink-0 place-items-center rounded border" :class="{ 'bg-secondary text-secondary-foreground': selected.includes(s.name) }"><Check v-if="selected.includes(s.name)" class="size-3.5" /></span>
            <CapabilityTag :environment :name="s.name" icon class="size-7" /><div class="min-w-0 break-words"><strong class="font-medium">{{ s.name }}</strong><p class="mt-1 text-xs leading-5 text-muted-foreground">{{ s.description }}</p></div>
          </ComboboxItem></template>
        </ComboboxViewport>
      </ComboboxContent></ComboboxPortal>
    </ComboboxRoot>
    <p v-for="[name,reason] in issues" :key="name" role="alert" class="mt-2 text-xs break-words text-red-500">{{ name }} · {{ reason }}</p>
    <p v-if="error" role="alert" class="mt-2 text-xs text-red-500">{{ t('tasks.optionsError', { label, error }) }} <button class="underline" @click="emit('refresh')">{{ t('common.retry') }}</button></p>
  </div>
</template>
<style>
.task-form input.capability-search, .task-form input.capability-search:focus { flex: 1 0 110px; width: 0; min-width: 0; padding: 3px; border: none; outline: none; }
.capability-dropdown { width: var(--reka-combobox-trigger-width); }
.capability-options { max-height: min(330px, calc(var(--reka-combobox-content-available-height) - 16px)); }
</style>
