<script setup lang="ts">
import { DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'
import { Button } from '@/components/ui/button'
import { limits, type Input } from './model'
const props = defineProps<{ task: Input; action: '立即执行' | '保存并执行' | '删除任务' | '暂停定时' | '恢复定时'; busy: boolean; error?: string }>()
const emit = defineEmits<{ close: []; confirm: [] }>()
function limit(key: 'timeoutSeconds' | 'maxRecords', unit: string) {
  const n = props.task.definition.limits[key] ?? limits[key][1]
  return n ? `${n} ${unit}` : '不限'
}
</script>
<template>
  <DialogRoot :open="true" @update:open="!busy && emit('close')"><DialogPortal>
    <DialogOverlay class="overlay run-confirm-shade" />
    <DialogContent class="panel-modal run-confirm p-6">
      <DialogTitle class="text-lg font-semibold">{{ action }}</DialogTitle>
      <DialogDescription class="mt-3 text-sm break-all text-muted-foreground">确定{{ action }}「{{ task.name }}」？
        <template v-if="action === '删除任务'">历史执行和采集记录将保留。</template>
        <template v-else-if="action === '暂停定时'">已入队及运行中的执行不受影响。</template>
        <template v-else-if="action === '恢复定时'">全局调度开启后将按原计划触发。</template>
        <template v-else>本次执行可能产生模型费用。</template>
      </DialogDescription>
      <div v-if="action.endsWith('执行')" class="mt-4 space-y-2 rounded-lg bg-accent p-4 text-sm break-all">
        <p>模型　{{ task.definition.model.id }}</p><p>采集上限　{{ limit('maxRecords','条') }}　超时　{{ limit('timeoutSeconds','秒') }}</p>
      </div>
      <p v-if="error" role="alert" class="mt-3 text-sm text-red-500">{{ error }}</p>
      <div class="mt-6 flex justify-end gap-2">
        <Button variant="outline" size="sm" :disabled="busy" @click="emit('close')">取消</Button>
        <Button size="sm" :class="action === '删除任务' ? 'bg-red-600 hover:bg-red-700' : ''" :disabled="busy" @click="emit('confirm')">{{ action === '删除任务' ? '确认删除' : action.endsWith('执行') ? '确认执行' : '确认' }}</Button>
      </div>
    </DialogContent>
  </DialogPortal></DialogRoot>
</template>
