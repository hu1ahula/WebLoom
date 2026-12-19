<script setup lang="ts">
import { ref } from 'vue'
import { DialogContent, DialogOverlay, DialogPortal, DialogRoot } from 'reka-ui'

defineOptions({ inheritAttrs: false })
const props = defineProps<{ suspended?: boolean }>()
const emit = defineEmits<{ closing: []; close: [] }>()
const closing = ref(false)

function close() {
  if (closing.value || props.suspended) return
  closing.value = true
  emit('closing')
}
</script>

<template>
  <DialogRoot :open="!closing" @update:open="!$event && close()">
    <DialogPortal>
      <DialogOverlay class="overlay drawer-overlay run-shade" />
      <!-- Reka restores focus when the content unmounts, even if motion was disabled mid-exit. -->
      <DialogContent class="run-drawer" v-bind="$attrs" :aria-describedby="undefined" :inert="closing || suspended"
        @close-auto-focus="closing && emit('close')">
        <slot :close="close" />
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
