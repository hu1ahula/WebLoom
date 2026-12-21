<script setup lang="ts">
import { Primitive } from 'reka-ui'

defineProps<{ variant?: 'outline' | 'ghost' | 'primary' }>()
</script>
<template>
  <Primitive as="button" data-slot="button" :class="['btn', variant ?? 'ghost']"><slot /></Primitive>
</template>
