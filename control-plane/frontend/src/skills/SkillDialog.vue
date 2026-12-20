<script setup lang="ts">
import { DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'
defineProps<{ title: string; description: string; busy?: boolean; error?: string }>()
const emit = defineEmits<{ close: [] }>()
</script>
<template>
  <DialogRoot :open="true" @update:open="!busy && emit('close')"><DialogPortal>
    <DialogOverlay class="overlay z-30" />
    <DialogContent class="panel-modal z-40 p-6">
      <DialogTitle class="text-lg font-semibold">{{ title }}</DialogTitle>
      <DialogDescription class="mt-3 text-sm leading-relaxed break-words text-muted-foreground">{{ description }}</DialogDescription>
      <slot />
      <p v-if="error" role="alert" class="mt-3 text-sm break-words text-red-500">{{ error }}</p>
      <div class="mt-6 flex flex-wrap justify-end gap-2"><slot name="actions" /></div>
    </DialogContent>
  </DialogPortal></DialogRoot>
</template>
