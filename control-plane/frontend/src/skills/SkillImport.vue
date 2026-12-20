<script setup lang="ts">
import { ref } from 'vue'
import { FileArchive, UploadCloud } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { message } from '@/lib/api'
import { importSkill } from './api'
import SkillDialog from './SkillDialog.vue'

const emit = defineEmits<{ close: []; imported: [name: string] }>()
const file = ref<File>(), error = ref(''), busy = ref(false), dragging = ref(false)
function choose(files?: FileList | null) {
  dragging.value = false
  if (busy.value || !files?.length) return
  file.value = files.length === 1 && /\.zip$/i.test(files[0]!.name) ? files[0] : undefined
  error.value = file.value ? '' : '请选择一个 ZIP 文件'
}
async function submit() {
  if (!file.value || busy.value) return
  busy.value = true
  try { emit('imported', (await importSkill(file.value)).name) }
  catch (e) { error.value = message(e) }
  finally { busy.value = false }
}
</script>
<template>
  <SkillDialog title="导入 Skill" description="每次导入一个包含 SKILL.md 的 ZIP 文件，同名 Skill 不会被覆盖。" :busy :error @close="emit('close')">
    <label class="relative mt-5 flex cursor-pointer flex-col items-center gap-2 rounded-xl border border-dashed p-7 text-center text-sm focus-within:border-primary hover:bg-accent" :class="{ 'border-primary bg-(--tint)': dragging }"
      @dragover.prevent="dragging = true" @dragleave="dragging = false" @drop.prevent="choose($event.dataTransfer?.files)">
      <input type="file" accept=".zip" aria-label="选择 ZIP 文件" class="absolute inset-0 size-full cursor-pointer opacity-0" :disabled="busy" @change="choose(($event.target as HTMLInputElement).files)" />
      <FileArchive v-if="file" class="text-primary" /><UploadCloud v-else class="text-muted-foreground" />
      <span class="break-all">{{ file?.name ?? '点击选择或拖入 ZIP 文件' }}</span>
      <span v-if="file" class="text-xs text-muted-foreground">{{ file.size.toLocaleString() }} 字节 · 点击重新选择</span>
    </label>
    <template #actions>
      <Button variant="outline" size="sm" :disabled="busy" @click="emit('close')">取消</Button>
      <Button size="sm" :disabled="busy || !file" @click="submit">{{ busy ? '导入中…' : '导入' }}</Button>
    </template>
  </SkillDialog>
</template>
