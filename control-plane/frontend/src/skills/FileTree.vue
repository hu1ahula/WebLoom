<script setup lang="ts">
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
const tree = computed<FileNode[]>(() => [{ name: props.name || '新建 Skill', path: '/', type: 'directory', size: 0,
  children: props.name ? sort(props.nodes) : [{ name: entry, path: entry, type: 'file', size: 0 }],
}])
const expanded = ref(['/']), error = ref(''), filename = ref(''), deleting = ref('')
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
  if (!leaf || /[/\\]/.test(leaf) || leaf === '.' || leaf === '..') { error.value = '请填写单个文件或目录名称'; return }
  const dir = kind === 'rename' ? anchor.slice(0, anchor.lastIndexOf('/') + 1) : anchor === '/' ? '' : `${anchor}/`
  const path = dir + leaf
  error.value = ''
  try {
    if (path !== anchor && !await props.mutate({ kind, path, from: anchor })) return
    if (kind === 'rename') expanded.value = expanded.value.map(p => p === anchor || p.startsWith(anchor + '/') ? path + p.slice(anchor.length) : p)
    edit.value = undefined
  } catch (e) { error.value = message(e) }
}
const deleteError = ref('')
async function remove() {
  const path = deleting.value
  deleting.value = ''
  try { await props.mutate({ kind: 'delete', path }) }
  catch (e) { deleting.value = path; deleteError.value = message(e) }
}
async function copy(path: string) {
  try { await navigator.clipboard.writeText(path) } catch { error.value = '无法复制相对路径，请检查剪贴板权限。' }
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
      <span class="mr-auto truncate pl-2 font-medium">文件</span>
      <template v-if="name">
        <Button variant="ghost" size="icon-sm" title="新建文件" aria-label="新建文件" :disabled="busy" @click="begin('file')"><FilePlus2 /></Button>
        <Button variant="ghost" size="icon-sm" title="新建文件夹" aria-label="新建文件夹" :disabled="busy" @click="begin('directory')"><FolderPlus /></Button>
        <Button variant="ghost" size="icon-sm" title="刷新目录" aria-label="刷新目录" :disabled="busy" @click="emit('refresh')"><RefreshCw /></Button>
        <Button variant="ghost" size="icon-sm" title="全部折叠" aria-label="全部折叠" @click="expanded = ['/']; edit = undefined"><ChevronsDownUp /></Button>
      </template>
    </div>
    <div v-if="error" role="alert" class="flex items-start gap-2 p-3 text-xs break-all text-red-500">{{ error }}<button aria-label="关闭提示" class="ml-auto" @click="error = ''"><X class="size-4" /></button></div>
    <TreeRoot v-slot="{ flattenItems }" v-model:expanded="expanded" :items="tree" :get-key="n => n.path" :model-value="{ path }" aria-label="Skill 文件" class="flex-1 overflow-auto p-2 text-[13px]">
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
            <DropdownMenuTrigger as-child><button class="ml-auto shrink-0 rounded p-1.5 text-muted-foreground hover:bg-card sm:opacity-0 sm:group-focus-within:opacity-100 sm:group-hover:opacity-100" :disabled="busy" :aria-label="`${n.path} 操作`" @click.stop><Ellipsis class="size-4" /></button></DropdownMenuTrigger>
            <DropdownMenuPortal><DropdownMenuContent class="run-menu" align="start" @close-auto-focus="edit && $event.preventDefault()">
              <template v-if="n.type === 'directory'">
                <DropdownMenuItem @select="begin('file', n.path)"><FilePlus2 />新建文件</DropdownMenuItem>
                <DropdownMenuItem @select="begin('directory', n.path)"><FolderPlus />新建文件夹</DropdownMenuItem>
              </template>
              <DropdownMenuItem v-if="n.path !== entry" @select="begin('rename', n.path)"><Pencil />重命名</DropdownMenuItem>
              <DropdownMenuItem @select="copy(n.path)"><Copy />复制相对路径</DropdownMenuItem>
              <DropdownMenuItem v-if="n.type === 'file'" @select="emit('download', n.path)"><Download />下载</DropdownMenuItem>
              <DropdownMenuItem v-if="n.path !== entry" class="text-red-500" @select="deleting = n.path; deleteError = ''"><Trash2 />删除</DropdownMenuItem>
            </DropdownMenuContent></DropdownMenuPortal>
          </DropdownMenuRoot>
        </TreeItem>
        <li v-if="edit?.anchor === n.path" role="none" class="flex items-center gap-1 py-1" @keydown.stop @keydown.esc="edit = undefined">
          <form class="flex w-full items-center gap-1" @submit.prevent="commit">
            <input v-model="filename" :disabled="busy" aria-label="文件或目录名称" :placeholder="edit.kind === 'directory' ? '文件夹名称' : '文件名称'" class="min-w-0 flex-1 rounded border bg-card px-2 py-1" />
            <button aria-label="确认名称" :disabled="busy" class="p-1"><Check class="size-4" /></button>
            <button type="button" aria-label="取消输入" :disabled="busy" class="p-1" @click="edit = undefined; error = ''"><X class="size-4" /></button>
          </form>
        </li>
      </template>
    </TreeRoot>
    <SkillDialog v-if="deleting" title="确认删除" :description="`永久删除「${deleting}」？此操作无法撤销。`" :error="deleteError" @close="deleting = ''">
      <template #actions><Button size="sm" variant="outline" @click="deleting = ''">取消</Button><Button size="sm" class="bg-red-600 hover:bg-red-700" @click="remove">确认删除</Button></template>
    </SkillDialog>
  </aside>
</template>
