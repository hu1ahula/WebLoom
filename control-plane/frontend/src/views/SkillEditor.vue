<script setup lang="ts">
import { t, useNotice } from '@/i18n'
import Preferences from '@/components/Preferences.vue'
import { onUnmounted, ref, watch } from 'vue'
import { ArrowLeft, ChevronRight, CircleAlert, Download, LoaderCircle, PanelLeft, Save, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import FileTree from '@/skills/FileTree.vue'
import SkillDialog from '@/skills/SkillDialog.vue'
import SourceEditor from '@/skills/SourceEditor.vue'
import { language } from '@/skills/languages'
import { useEditor } from '@/skills/useEditor'
import '@/runs/runs.css'

const { name, nodes, issues, doc, text, path, revision, error, treeError, unavailable, busy, dirty, status, loading,
  prompting, answer, conflict, refresh, open, reload, save, mutate, getFile } = useEditor()
const mobile = window.matchMedia('(max-width: 700px)')
const showTree = ref(!mobile.matches), width = ref(278), line = ref(1), column = ref(1), copyState = useNotice()
function resize() { showTree.value = !mobile.matches }
mobile.addEventListener('change', resize)
onUnmounted(() => mobile.removeEventListener('change', resize))
watch(revision, () => { line.value = column.value = 1 })
watch(conflict, () => { copyState.value = '' })
async function copy() {
  try { await navigator.clipboard.writeText(text.value); copyState.value = () => t('common.copied') }
  catch { copyState.value = () => t('skills.clipboard') }
}
function blockFileDrop(event: DragEvent) {
  if (event.dataTransfer?.types.includes('Files')) {
    event.preventDefault()
    event.stopPropagation()
  }
}
async function select(target: string) {
  await open(target)
  if (mobile.matches) showTree.value = false
}
</script>
<template>
  <main class="skill-editor flex h-dvh min-w-0 flex-col bg-card text-sm" @dragover.capture="blockFileDrop" @drop.capture="blockFileDrop">
    <header class="flex shrink-0 items-center gap-2 border-b px-3 py-2.5 sm:gap-3 sm:px-5">
      <Button variant="ghost" size="icon-sm" :aria-label="t('skills.back')" :title="t('skills.back')" @click="$router.push('/skills')"><ArrowLeft /></Button>
      <span class="text-muted-foreground max-sm:hidden">Skills</span><ChevronRight class="size-4 shrink-0 text-muted-foreground max-sm:hidden" />
      <h1 class="min-w-0 truncate font-semibold">{{ name || t('skills.create') }}</h1>
      <Preferences language-only class="ml-auto" />
      <Button variant="ghost" size="icon-sm" :title="t('skills.toggle')" :aria-label="t('skills.toggle')" :aria-expanded="showTree" @click="showTree = !showTree"><PanelLeft /></Button>
      <Button variant="secondary" size="sm" :disabled="busy || !dirty" @click="save()"><Save />{{ t('common.save') }}</Button>
    </header>
    <div class="relative flex min-h-0 flex-1">
      <button v-if="showTree" class="tree-shade absolute inset-0 z-10 bg-black/20" :aria-label="t('skills.closeTree')" @click="showTree = false" />
      <div v-show="showTree" class="tree-pane relative shrink-0 border-r bg-card" :style="{ width: width + 'px' }">
        <FileTree :key="name" class="h-full" :name :nodes :path :dirty :busy="busy || (!!name && !!doc && !doc.hash)" :mutate @refresh="refresh(true)" @open="select" @download="getFile" />
        <div class="tree-grip absolute inset-y-0 -right-1 z-10 w-2 cursor-col-resize touch-none hover:bg-primary/20" @pointerdown="($event.target as HTMLElement).setPointerCapture($event.pointerId)" @pointermove="($event.target as HTMLElement).hasPointerCapture($event.pointerId) && (width = Math.min(520, Math.max(215, $event.clientX)))" />
      </div>
      <div class="flex min-w-0 flex-1 flex-col">
        <div class="flex h-11 shrink-0 items-center gap-2 border-b px-4 font-mono text-[13px] text-muted-foreground"><span class="truncate" :title="path">{{ path }}</span><span v-if="dirty" class="size-1.5 rounded-full bg-primary" /></div>
        <div v-if="error || treeError || issues" role="alert" class="flex items-center gap-2 bg-red-500/10 px-4 py-2 text-[13px] text-red-600 dark:text-red-400">
          <CircleAlert class="size-4 shrink-0" /><span class="break-words">{{ error || treeError || issues }}</span>
          <button class="ml-auto p-1" :aria-label="t('common.dismiss')" @click="error = treeError = issues = ''"><X class="size-4" /></button>
        </div>
        <SourceEditor v-if="doc" :key="`${path}:${revision}`" :path :initial="text" :locked="busy" @change="text = $event" @cursor="(l,c) => { line = l; column = c }" />
        <div v-else-if="loading" class="m-auto"><LoaderCircle class="animate-spin" /></div>
        <div v-else class="m-auto grid justify-items-center gap-4 p-5 text-center text-muted-foreground">
          <p>{{ unavailable || t('skills.cannotOpen') }}</p>
          <div class="flex gap-2"><Button variant="outline" size="sm" @click="open(path)">{{ t('common.retry') }}</Button>
            <Button v-if="path !== 'SKILL.md' || nodes.some(n => n.path === path)" variant="secondary" size="sm" @click="getFile(path)"><Download />{{ t('common.download') }}</Button>
          </div>
        </div>
      </div>
    </div>
    <footer class="flex shrink-0 items-center gap-3 border-t bg-accent/50 px-4 py-2 text-xs text-muted-foreground">
      <span role="status" class="mr-auto" :class="{ 'text-primary': dirty }">{{ status }}</span>
      <template v-if="doc"><span>{{ language(path).title }}</span><span class="max-sm:hidden">UTF-8</span><span>{{ t('skills.position', { line, column }) }}</span></template>
    </footer>
    <SkillDialog v-if="prompting" :title="t('skills.unsavedChanges')" :description="t('skills.saveChanges', { path })" @close="answer('cancel')">
      <template #actions>
        <Button variant="ghost" size="sm" @click="answer('cancel')">{{ t('common.cancel') }}</Button>
        <Button variant="outline" size="sm" @click="answer('discard')">{{ t('skills.discard') }}</Button>
        <Button variant="secondary" size="sm" @click="answer('save')">{{ t('common.save') }}</Button>
      </template>
    </SkillDialog>
    <SkillDialog v-if="conflict" :title="t('skills.changed')" :description="t('skills.conflict')" :busy="loading" :error @close="conflict = false">
      <p v-if="copyState" role="status" class="mt-3 text-xs">{{ copyState }}</p>
      <template #actions>
        <Button variant="ghost" size="sm" @click="copy">{{ t('skills.copyContents') }}</Button>
        <Button variant="outline" size="sm" :disabled="loading" @click="conflict = false">{{ t('common.cancel') }}</Button>
        <Button variant="secondary" size="sm" :disabled="loading" @click="reload">{{ t('common.reload') }}</Button>
      </template>
    </SkillDialog>
  </main>
</template>
<style scoped>
.tree-pane { max-width: 50vw; }
.tree-shade { display: none; }
@media (width <= 700px) {
  .tree-pane { position: absolute; inset: 0 auto 0 0; z-index: 11; width: min(86vw, 320px) !important; max-width: none; }
  .tree-grip { display: none; }
  .tree-shade { display: block; }
}
</style>
