<script setup lang="ts">
import { t } from '@/i18n'
import { statuses, type Status } from './model'
defineProps<{ status: Status }>()
</script>

<template>
  <span class="run-status" :data-status="status">{{ t(statuses[status]) }}</span>
</template>

<style scoped>
.run-status {
  --tone: var(--icon);
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  font-weight: 500;
  white-space: nowrap;
}
.run-status::before { content: ''; width: 7px; height: 7px; border-radius: 50%; background: var(--tone); }
[data-status=running], [data-status=starting] { --tone: var(--primary); }
[data-status=running]::before { box-shadow: 0 0 0 4px var(--tint); }
[data-status=queued] { --tone: light-dark(#b39a68, #dbbb82); }
[data-status=completed] { --tone: light-dark(#339778, #64c6a1); }
[data-status=cancelled], [data-status=cancelling] { color: var(--muted-foreground); }
[data-status=failed], [data-status=timeout] { --tone: light-dark(#ce5047, #ff8a86); }
</style>
