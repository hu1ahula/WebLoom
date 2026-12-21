<script setup lang="ts">
import { t, useNotice } from '@/i18n'
import { ref } from 'vue'
import { Ban, Ellipsis, PanelRight, RotateCw, SlidersHorizontal } from '@lucide/vue'
import {
  DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle,
  DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger,
} from 'reka-ui'
import { Button } from '@/components/ui/button'
import { api, ApiError, message } from '@/lib/api'
import { actions, active, shortId, type Action, type Run } from './model'

const props = defineProps<{ run: Run; compact?: boolean }>()
const emit = defineEmits<{ changed: [newId?: string]; view: [] }>()
const action = ref<Action>()
const priority = ref<number | string>(0)
const busy = ref(false)
const error = useNotice()
const icons = { cancel: Ban, rerun: RotateCw, priority: SlidersHorizontal }
const explanation = {
  cancel: 'runs.cancelNote',
  rerun: 'runs.rerunNote',
  priority: 'runs.priorityNote',
}
function choices(status: Run['status']): Action[] {
  if (status === 'cancelling') return []
  if (status === 'queued') return ['priority', 'cancel']
  return active(status) ? ['cancel'] : ['rerun']
}
function open(kind: Action) {
  priority.value = props.run.priority
  error.value = ''
  action.value = kind
}
async function submit() {
  if (!action.value || busy.value) return
  busy.value = true
  error.value = ''
  try {
    const update = action.value === 'priority'
    const res = await api<{ runId: string }>(`runs/${props.run.id}/${action.value}`, {
      method: update ? 'PATCH' : 'POST',
      body: update ? JSON.stringify({ priority: priority.value }) : undefined,
    })
    emit('changed', action.value === 'rerun' ? res.runId : undefined)
    action.value = undefined
  } catch (e) {
    error.value = () => message(e)
    if (e instanceof ApiError && e.status === 409) emit('changed')
  }
  finally { busy.value = false }
}
</script>

<template>
  <DropdownMenuRoot v-if="compact">
    <DropdownMenuTrigger as-child>
      <Button variant="ghost" size="icon-sm" class="rounded-lg text-muted-foreground data-[state=open]:bg-accent" :aria-label="t('common.actions')" :title="t('common.actions')"><Ellipsis class="size-[18px]" /></Button>
    </DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent align="end" :side-offset="4" :collision-padding="10" class="run-menu">
        <DropdownMenuItem @select="emit('view')"><PanelRight />{{ t('common.details') }}</DropdownMenuItem>
        <DropdownMenuItem v-for="kind in choices(run.status)" :key="kind" :class="{ 'text-red-500': kind === 'cancel' }" @select="open(kind)">
          <component :is="icons[kind]" />{{ t(actions[kind]) }}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
  <template v-else>
    <Button v-for="kind in choices(run.status)" :key="kind" variant="outline" size="sm"
      :class="['rounded-lg', { 'text-red-500': kind === 'cancel' }]" @click="open(kind)">
      <component :is="icons[kind]" />{{ t(actions[kind]) }}
    </Button>
  </template>
  <DialogRoot :open="!!action" @update:open="!$event && !busy && (action = undefined)">
    <DialogPortal>
      <DialogOverlay class="overlay run-confirm-shade" />
      <DialogContent v-if="action" class="panel-modal run-confirm p-6">
        <DialogTitle class="text-lg font-semibold">{{ t(actions[action]) }}</DialogTitle>
        <p class="mt-3 break-words text-sm font-medium">{{ run.taskName }} · {{ shortId(run.id) }}</p>
        <DialogDescription class="mt-2 text-sm text-muted-foreground">{{ t(explanation[action]) }}</DialogDescription>
        <form @submit.prevent="submit">
          <input v-if="action === 'priority'" v-model.number="priority" class="run-input mt-4 w-full" :aria-label="t('common.priority')" required type="number" min="-2147483648" max="2147483647" step="1" />
          <p v-if="error" class="mt-3 text-sm text-red-500" role="alert">{{ error }}</p>
          <div class="mt-6 flex justify-end gap-2">
            <Button type="button" size="sm" variant="outline" :disabled="busy" @click="action = undefined">{{ t('common.back') }}</Button>
            <Button type="submit" size="sm" :disabled="busy" :class="action === 'cancel' ? 'bg-red-600 hover:bg-red-700' : ''">{{ busy ? t('common.submitting') : t(`runs.confirm.${action}`) }}</Button>
          </div>
        </form>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
