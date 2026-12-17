<script setup lang="ts">
import { computed, ref } from 'vue'
import { DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle, DialogTrigger } from 'reka-ui'
import { Braces } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { inferFields, type Field } from './model'
const emit = defineEmits<{ add: [fields: Field[]] }>()
const open = ref(false), sample = ref('')
const result = computed(() => {
  if (!sample.value.trim()) return { error: '', fields: [] }
  try { return { error: '', fields: inferFields(sample.value) } }
  catch (e) { return { error: (e as Error).message, fields: [] } }
})
function add() {
  if (!result.value.fields.length) return
  emit('add', result.value.fields)
  open.value = false
}
</script>
<template>
  <DialogRoot v-model:open="open" @update:open="sample = ''">
    <DialogTrigger as-child><Button type="button" size="sm" variant="ghost"><Braces />从 JSON 导入</Button></DialogTrigger>
    <DialogPortal>
      <DialogOverlay class="overlay run-confirm-shade" />
      <DialogContent class="panel-modal run-confirm ds-import p-5 sm:p-6">
        <DialogTitle class="text-lg font-semibold">从 JSON 导入字段</DialogTitle>
        <DialogDescription class="mt-2 text-sm leading-relaxed text-muted-foreground">粘贴一条示例记录，在本机识别字段和类型。仅追加字段定义，不保存示例值。</DialogDescription>
        <textarea v-model="sample" class="mt-4 w-full rounded-lg border bg-accent p-3 font-mono text-sm" rows="8" aria-label="示例 JSON" spellcheck="false" placeholder='{"title":"示例商品","price":99.9}' />
        <p v-if="result.error" role="alert" class="mt-2 text-sm break-all text-red-500">{{ result.error }}</p>
        <p v-else-if="result.fields.length" class="mt-2 text-sm text-muted-foreground">识别到 {{ result.fields.length }} 个顶层字段。数组中部分对象缺少的字段默认选填。</p>
        <div class="mt-5 flex justify-end gap-2"><Button size="sm" variant="outline" @click="open = false">取消</Button><Button size="sm" variant="secondary" :disabled="!result.fields.length" @click="add">导入字段</Button></div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
