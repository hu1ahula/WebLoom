<script setup lang="ts">
import { t, useNotice } from '@/i18n'
import { count } from '@/i18n/format'
import { ref } from 'vue'
import { FileArchive, UploadCloud } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { message } from '@/lib/api'
import { importSkill } from './api'
import SkillDialog from './SkillDialog.vue'

const emit = defineEmits<{ close: []; imported: [name: string] }>()
const file = ref<File>(), error = useNotice(), busy = ref(false), dragging = ref(false)
function choose(files?: FileList | null) {
  dragging.value = false
  if (busy.value || !files?.length) return
  file.value = files.length === 1 && /\.zip$/i.test(files[0]!.name) ? files[0] : undefined
  error.value = file.value ? '' : () => t('skills.chooseZip')
}
async function submit() {
  if (!file.value || busy.value) return
  busy.value = true
  try { emit('imported', (await importSkill(file.value)).name) }
  catch (e) { error.value = () => message(e) }
  finally { busy.value = false }
}
</script>
<template>
  <SkillDialog :title="t('skills.importTitle')" :description="t('skills.importNote')" :busy :error @close="emit('close')">
    <label class="relative mt-5 flex cursor-pointer flex-col items-center gap-2 rounded-xl border border-dashed p-7 text-center text-sm focus-within:border-primary hover:bg-accent" :class="{ 'border-primary bg-(--tint)': dragging }"
      @dragover.prevent="dragging = true" @dragleave="dragging = false" @drop.prevent="choose($event.dataTransfer?.files)">
      <input type="file" accept=".zip" :aria-label="t('skills.selectZip')" class="absolute inset-0 size-full cursor-pointer opacity-0" :disabled="busy" @change="choose(($event.target as HTMLInputElement).files)" />
      <FileArchive v-if="file" class="text-primary" /><UploadCloud v-else class="text-muted-foreground" />
      <span class="break-all">{{ file?.name ?? t('skills.drop') }}</span>
      <span v-if="file" class="text-xs text-muted-foreground">{{ t('skills.size', { size: count(file.size) }) }}</span>
    </label>
    <template #actions>
      <Button variant="outline" size="sm" :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</Button>
      <Button size="sm" :disabled="busy || !file" @click="submit">{{ busy ? t('skills.importing') : t('common.import') }}</Button>
    </template>
  </SkillDialog>
</template>
