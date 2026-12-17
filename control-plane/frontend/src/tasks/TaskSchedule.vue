<script setup lang="ts">
import type { Options } from './model'
import { encode, frequencies, weekdays, type Schedule } from './schedule'
const scheduled = defineModel<boolean>('scheduled', { required: true })
const enabled = defineModel<boolean>('enabled', { required: true })
const plan = defineModel<Schedule>('plan', { required: true })
defineProps<{ scheduler: Options['scheduler'] }>()
function change(e: Event) {
  const mode = (e.target as HTMLSelectElement).value as Schedule['mode']
  if (mode === 'custom') plan.value.custom = encode(plan.value)
  plan.value.mode = mode
}
</script>
<template>
  <div class="task-plan">
    <div class="flex flex-wrap items-center gap-5">
      <label class="task-check"><input v-model="scheduled" type="checkbox" @change="enabled = true" />定时执行</label>
      <label v-if="scheduled" class="task-check"><input v-model="enabled" type="checkbox" />启用计划</label>
      <span class="text-xs text-muted-foreground">{{ !scheduled ? '仅手动执行' : enabled ? scheduler.timezone : '已暂停 · ' + scheduler.timezone }}</span>
    </div>
    <template v-if="scheduled">
      <p v-if="!scheduler.cronEnabled" class="my-3 text-xs text-muted-foreground">全局定时调度已关闭，计划可以保存，暂不会自动触发。</p>
      <div class="task-grid mt-4">
        <label>执行频率<select :value="plan.mode" @change="change"><option v-for="(label, k) in frequencies" :key="k" :value="k">{{ label }}</option></select></label>
        <label v-if="plan.mode === 'custom'">Cron 表达式<input v-model="plan.custom" data-task-field="cron" required maxlength="100" placeholder="0 9 * * *" /></label>
        <label v-else-if="plan.mode === 'interval'">间隔（分钟）<input v-model.number="plan.minutes" type="number" min="1" max="59" required data-task-field="cron" /></label>
        <label v-else-if="plan.mode === 'hour'">每小时第几分钟<select data-task-field="cron" :value="Number(plan.time.slice(-2))" @change="plan.time = '00:' + ($event.target as HTMLSelectElement).value.padStart(2,'0')"><option v-for="i in 60" :key="i" :value="i-1">{{ i-1 }} 分</option></select></label>
        <template v-else>
          <label v-if="plan.mode === 'week'">星期<select v-model.number="plan.weekday"><option v-for="(day,i) in weekdays" :key="i" :value="i">{{ day }}</option></select></label>
          <label v-if="plan.mode === 'month'">日期<select v-model.number="plan.day"><option v-for="i in 31" :key="i" :value="i">{{ i }} 日</option></select></label>
          <label>执行时间<input v-model="plan.time" type="time" required data-task-field="cron" /></label>
        </template>
      </div>
      <p class="mt-3 text-xs text-muted-foreground">Cron　<code>{{ encode(plan) }}</code><span v-if="plan.mode === 'interval'">　从每小时第 0 分钟开始计算</span></p>
    </template>
  </div>
</template>
