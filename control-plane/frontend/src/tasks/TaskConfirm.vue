<script setup lang="ts">
import { t } from '@/i18n'
import { DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'
import { Button } from '@/components/ui/button'
import { limits, type Input } from './model'
const props = defineProps<{ task: Input; action: 'run' | 'saveRun' | 'remove' | 'pause' | 'resume'; busy: boolean; error?: string }>()
const emit = defineEmits<{ close: []; confirm: [] }>()
function limit(key: 'timeoutSeconds' | 'maxRecords') {
  const n = props.task.definition.limits[key] ?? limits[key][1]
  return n ? key === 'maxRecords' ? t('tasks.records', { count: n }) : t('tasks.seconds', { count: n }) : t('common.unlimited')
}
</script>
<template>
  <DialogRoot :open="true" @update:open="!busy && emit('close')"><DialogPortal>
    <DialogOverlay class="overlay run-confirm-shade" />
    <DialogContent class="panel-modal run-confirm p-6">
      <DialogTitle class="text-lg font-semibold">{{ t(`tasks.actions.${action}`) }}</DialogTitle>
      <DialogDescription class="mt-3 text-sm break-all text-muted-foreground">{{ t(`tasks.confirm.${action}`, { name: task.name }) }}
        <template v-if="action === 'remove'">{{ t('tasks.deleteNote') }}</template>
        <template v-else-if="action === 'pause'">{{ t('tasks.pauseNote') }}</template>
        <template v-else-if="action === 'resume'">{{ t('tasks.resumeNote') }}</template>
        <template v-else>{{ t('tasks.costNote') }}</template>
      </DialogDescription>
      <div v-if="action === 'run' || action === 'saveRun'" class="mt-4 space-y-2 rounded-lg bg-accent p-4 text-sm break-all">
        <p>{{ t('tasks.modelNote', { model: task.definition.model.id }) }}</p><p>{{ t('tasks.limitNote', { limit: limit('maxRecords'), timeout: limit('timeoutSeconds') }) }}</p>
      </div>
      <p v-if="error" role="alert" class="mt-3 text-sm text-red-500">{{ error }}</p>
      <div class="mt-6 flex justify-end gap-2">
        <Button variant="outline" size="sm" :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</Button>
        <Button size="sm" :class="action === 'remove' ? 'bg-red-600 hover:bg-red-700' : ''" :disabled="busy" @click="emit('confirm')">{{ action === 'remove' ? t('common.confirmDelete') : action === 'run' || action === 'saveRun' ? t('tasks.confirmRun') : t('common.confirm') }}</Button>
      </div>
    </DialogContent>
  </DialogPortal></DialogRoot>
</template>
