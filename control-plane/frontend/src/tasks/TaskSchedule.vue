<script setup lang="ts">
import { t } from '@/i18n'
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
      <label class="task-check"><input v-model="scheduled" type="checkbox" @change="enabled = true" />{{ t('tasks.scheduled') }}</label>
      <label v-if="scheduled" class="task-check"><input v-model="enabled" type="checkbox" />{{ t('tasks.enable') }}</label>
      <span class="text-xs text-muted-foreground">{{ !scheduled ? t('tasks.manualOnly') : enabled ? scheduler.timezone : t('tasks.pausedNote') + scheduler.timezone }}</span>
    </div>
    <template v-if="scheduled">
      <p v-if="!scheduler.cronEnabled" class="my-3 text-xs text-muted-foreground">{{ t('tasks.globalOff') }}</p>
      <div class="task-grid mt-4">
        <label>{{ t('tasks.frequency') }}<select :value="plan.mode" @change="change"><option v-for="(label, k) in frequencies" :key="k" :value="k">{{ t(label) }}</option></select></label>
        <label v-if="plan.mode === 'custom'">{{ t('tasks.cron') }}<input v-model="plan.custom" data-task-field="cron" required maxlength="100" placeholder="0 9 * * *" /></label>
        <label v-else-if="plan.mode === 'interval'">{{ t('tasks.interval') }}<input v-model.number="plan.minutes" type="number" min="1" max="59" required data-task-field="cron" /></label>
        <label v-else-if="plan.mode === 'hour'">{{ t('tasks.minute') }}<select data-task-field="cron" :value="Number(plan.time.slice(-2))" @change="plan.time = '00:' + ($event.target as HTMLSelectElement).value.padStart(2,'0')"><option v-for="i in 60" :key="i" :value="i-1">{{ t('tasks.minuteValue', { minute: i-1 }) }}</option></select></label>
        <template v-else>
          <label v-if="plan.mode === 'week'">{{ t('tasks.weekday') }}<select v-model.number="plan.weekday"><option v-for="(day,i) in weekdays" :key="i" :value="i">{{ t(day) }}</option></select></label>
          <label v-if="plan.mode === 'month'">{{ t('tasks.day') }}<select v-model.number="plan.day"><option v-for="i in 31" :key="i" :value="i">{{ t('tasks.dayValue', { day: i }) }}</option></select></label>
          <label>{{ t('tasks.runTime') }}<input v-model="plan.time" type="time" required data-task-field="cron" /></label>
        </template>
      </div>
      <p class="mt-3 text-xs text-muted-foreground">Cron　<code>{{ encode(plan) }}</code><span v-if="plan.mode === 'interval'">　{{ t('tasks.intervalHint') }}</span></p>
    </template>
  </div>
</template>
