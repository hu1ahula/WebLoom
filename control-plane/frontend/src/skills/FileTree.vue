<script setup lang="ts">
import { t, useNotice } from '@/i18n'
import { computed, nextTick, ref } from 'vue'
import { BookOpen, Check, ChevronRight, ChevronsDownUp, Copy, Download, Ellipsis, File, FileCode, FilePlus2, FileText, Folder, FolderOpen, FolderPlus, Pencil, RefreshCw, Trash2, X } from '@lucide/vue'
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger, TreeItem, TreeRoot } from 'reka-ui'
import { Button } from '@/components/ui/button'
import { message } from '@/lib/api'
import { entry, type FileNode } from './api'
import type { Mutation } from './useEditor'
import SkillDialog from './SkillDialog.vue'

const props = defineProps<{ nodes: FileNode[]; path: string; name: string; dirty: boolean; busy: boolean; mutate: (op: Mutation) => Promise<boolean> }>()
const emit = defineEmits<{ open: [path: string]; refresh: []; download: [path: string] }>()
function sort(nodes: FileNode[]): FileNode[] {
  const rank = (n: FileNode) => n.path === entry ? 0 : n.type === 'directory' ? 1 : 2
  return nodes.map(n => n.type === 'directory' ? { ...n, children: sort(n.children ?? []) } : n)
    .sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name))
}
const tree = computed<FileNode[]>(() => [{ name: props.name || t('skills.create'), path: '/', type: 'directory', size: 0,
  children: props.name ? sort(props.nodes) : [{ name: entry, path: entry, type: 'file', size: 0 }],
}])
const expanded = ref(['/']), error = useNotice(), filename = ref(''), deleting = ref('')
const edit = ref<{ kind: 'file' | 'directory' | 'rename'; anchor: string }>()
const area = ref<HTMLElement>()
function begin(kind: 'file' | 'directory' | 'rename', anchor = '/') {
  edit.value = { kind, anchor }
  error.value = ''
  filename.value = kind === 'rename' ? anchor.split('/').pop()! : ''
  if (kind !== 'rename' && !expanded.value.includes(anchor)) expanded.value.push(anchor)
  void nextTick(() => area.value?.querySelector('input')?.select())
}
async function commit() {
  if (!edit.value || props.busy) return
  const { kind, anchor } = edit.value
  const leaf = filename.value.trim()
  if (!leaf || /[/\\]/.test(leaf) || leaf === '.' || leaf === '..') { error.value = () => t('skills.invalidName'); return }
  const dir = kind === 'rename' ? anchor.slice(0, anchor.lastIndexOf('/') + 1) : anchor === '/' ? '' : `${anchor}/`
  const path = dir + leaf
  error.value = ''
  try {
    if (path !== anchor && !await props.mutate({ kind, path, from: anchor })) return
    if (kind === 'rename') expanded.value = expanded.value.map(p => p === anchor || p.startsWith(anchor + '/') ? path + p.slice(anchor.length) : p)
    edit.value = undefined
  } catch (e) { error.value = () => message(e) }
}
const deleteError = useNotice()
async function remove() {
  const path = deleting.value
  deleting.value = ''
  try { await props.mutate({ kind: 'delete', path }) }
  catch (e) { deleting.value = path; deleteError.value = () => message(e) }
}
async function copy(path: string) {
  try { await navigator.clipboard.writeText(path) } catch { error.value = () => t('skills.copyFailed') }
}
function fileIcon(path: string) {
  if (path === entry) return BookOpen
  if (/\.(js|ts|py|sh|css|html|xml|json|ya?ml)$/i.test(path)) return FileCode
  return /\.(md|txt|csv)$/i.test(path) ? FileText : File
}
</script>
<template>
  <aside ref="area" class="flex min-h-0 flex-col bg-accent/50">
    <div class="flex h-11 shrink-0 items-center gap-0.5 border-b px-2 text-xs text-muted-foreground">
      <span class="mr-auto truncate pl-2 font-medium">{{ t('skills.tree') }}</span>
      <template v-if="name">
        <Button variant="ghost" size="icon-sm" :title="t('skills.newFile')" :aria-label="t('skills.newFile')" :disabled="busy" @click="begin('file')"><FilePlus2 /></Button>
        <Button variant="ghost" size="icon-sm" :title="t('skills.newFolder')" :aria-label="t('skills.newFolder')" :disabled="busy" @click="begin('directory')"><FolderPlus /></Button>
        <Button variant="ghost" size="icon-sm" :title="t('skills.refreshTree')" :aria-label="t('skills.refreshTree')" :disabled="busy" @click="emit('refresh')"><RefreshCw /></Button>
        <Button variant="ghost" size="icon-sm" :title="t('skills.collapse')" :aria-label="t('skills.collapse')" @click="expanded = ['/']; edit = undefined"><ChevronsDownUp /></Button>
      </template>
    </div>
    <div v-if="error" role="alert" class="flex items-start gap-2 p-3 text-xs break-all text-red-500">{{ error }}<button :aria-label="t('common.dismiss')" class="ml-auto" @click="error = ''"><X class="size-4" /></button></div>
    <TreeRoot v-slot="{ flattenItems }" v-model:expanded="expanded" :items="tree" :get-key="n => n.path" :model-value="{ path }" :aria-label="t('skills.files')" class="flex-1 overflow-auto p-2 text-[13px]">
      <template v-for="{ value: n, bind, level } in flattenItems" :key="n.path">
        <TreeItem v-show="edit?.kind !== 'rename' || edit.anchor !== n.path" v-bind="bind" v-slot="{ isExpanded }" :style="{ paddingLeft: (level-1)*14 + 5 + 'px' }"
          class="group flex h-8 cursor-pointer items-center gap-1.5 rounded-md pr-1 outline-offset-[-2px] hover:bg-accent data-[selected]:bg-(--tint) data-[selected]:font-medium"
          @select.prevent="n.type === 'file' && !busy && emit('open', n.path)" @toggle="n.type === 'file' && $event.preventDefault()">
          <template v-if="n.type === 'directory'">
            <ChevronRight class="size-3.5 shrink-0 text-muted-foreground" :class="{ 'rotate-90': isExpanded }" />
            <component :is="isExpanded ? FolderOpen : Folder" class="size-4 shrink-0 text-amber-600" />
          </template>
          <component :is="fileIcon(n.path)" v-else class="ml-5 size-4 shrink-0" :class="n.path === entry ? 'text-primary' : fileIcon(n.path) === FileCode ? 'text-teal-600 dark:text-teal-400' : 'text-sky-600 dark:text-sky-400'" />
          <span class="truncate" :title="n.path === '/' ? name : n.path">{{ n.name }}</span>
          <span v-if="dirty && n.path === path" class="size-1.5 shrink-0 rounded-full bg-primary" />
          <DropdownMenuRoot v-if="name && n.path !== '/'">
            <DropdownMenuTrigger as-child><button class="ml-auto shrink-0 rounded p-1.5 text-muted-foreground hover:bg-card sm:opacity-0 sm:group-focus-within:opacity-100 sm:group-hover:opacity-100" :disabled="busy" :aria-label="t('common.actionsFor', { path: n.path })" @click.stop><Ellipsis class="size-4" /></button></DropdownMenuTrigger>
            <DropdownMenuPortal><DropdownMenuContent class="run-menu" align="start" @close-auto-focus="edit && $event.preventDefault()">
              <template v-if="n.type === 'directory'">
                <DropdownMenuItem @select="begin('file', n.path)"><FilePlus2 />{{ t('skills.newFile') }}</DropdownMenuItem>
                <DropdownMenuItem @select="begin('directory', n.path)"><FolderPlus />{{ t('skills.newFolder') }}</DropdownMenuItem>
              </template>
              <DropdownMenuItem v-if="n.path !== entry" @select="begin('rename', n.path)"><Pencil />{{ t('skills.rename') }}</DropdownMenuItem>
              <DropdownMenuItem @select="copy(n.path)"><Copy />{{ t('skills.copyPath') }}</DropdownMenuItem>
              <DropdownMenuItem v-if="n.type === 'file'" @select="emit('download', n.path)"><Download />{{ t('common.download') }}</DropdownMenuItem>
              <DropdownMenuItem v-if="n.path !== entry" class="text-red-500" @select="deleting = n.path; deleteError = ''"><Trash2 />{{ t('common.delete') }}</DropdownMenuItem>
            </DropdownMenuContent></DropdownMenuPortal>
          </DropdownMenuRoot>
        </TreeItem>
        <li v-if="edit?.anchor === n.path" role="none" class="flex items-center gap-1 py-1" @keydown.stop @keydown.esc="edit = undefined">
          <form class="flex w-full items-center gap-1" @submit.prevent="commit">
            <input v-model="filename" :disabled="busy" :aria-label="t('skills.nodeName')" :placeholder="edit.kind === 'directory' ? t('skills.folderName') : t('skills.fileName')" class="min-w-0 flex-1 rounded border bg-card px-2 py-1" />
            <button :aria-label="t('skills.confirmName')" :disabled="busy" class="p-1"><Check class="size-4" /></button>
            <button type="button" :aria-label="t('skills.cancelInput')" :disabled="busy" class="p-1" @click="edit = undefined; error = ''"><X class="size-4" /></button>
          </form>
        </li>
      </template>
    </TreeRoot>
    <SkillDialog v-if="deleting" :title="t('common.confirmDelete')" :description="t('skills.deleteNode', { name: deleting })" :error="deleteError" @close="deleting = ''">
      <template #actions><Button size="sm" variant="outline" @click="deleting = ''">{{ t('common.cancel') }}</Button><Button size="sm" class="bg-red-600 hover:bg-red-700" @click="remove">{{ t('common.confirmDelete') }}</Button></template>
    </SkillDialog>
  </aside>
</template>
