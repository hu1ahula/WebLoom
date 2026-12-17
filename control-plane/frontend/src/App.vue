<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { Menu, Moon, Search, Sun } from '@lucide/vue'
import { DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'
import { Button } from '@/components/ui/button'
import Sidebar from '@/components/Sidebar.vue'
import NavigationDialog from '@/components/NavigationDialog.vue'
import { useWorkspace } from '@/stores/workspace'

const route = useRoute()
const workspace = useWorkspace()
const heading = computed(() => {
  if (route.name === 'overview') return '工作台概览'
  if (route.name === 'task-edit') return '编辑采集任务'
  if (route.name === 'task-new') return route.query.copyFrom ? '复制采集任务' : '新建采集任务'
  if (route.name === 'dataset-edit') return '编辑数据集'
  if (route.name === 'dataset-new') return route.query.copyFrom ? '复制数据集' : '新建数据集'
  return route.meta.page.title
})
const drawer = ref(false)
const dialog = ref<'jump' | 'help' | null>(null)
const isMac = /Mac|iPhone|iPad/.test(navigator.platform)
const modifier = isMac ? '⌘' : 'Ctrl'
const date = new Intl.DateTimeFormat('zh-CN', { month: 'long', day: 'numeric', weekday: 'long' })
const formatToday = () => date.format().replace('星期', '，星期')
const today = ref(formatToday())
const desktop = window.matchMedia('(min-width: 768px)')

function closePanels() {
  drawer.value = false
  dialog.value = null
}
function keydown(event: KeyboardEvent) {
  if (event.isComposing || event.repeat || event.altKey) return
  if (document.querySelector('.run-drawer, .run-confirm, .data-panel, [role="menu"]')) return
  if (event.ctrlKey || event.metaKey) {
    if (event.key.toLowerCase() !== 'k') return
    event.preventDefault()
    drawer.value = false
    dialog.value = dialog.value === 'jump' ? null : 'jump'
  } else if (!drawer.value && !dialog.value && !(event.target as HTMLElement)?.closest('input,textarea,[contenteditable]')) {
    if (event.key === '?') dialog.value = 'help'
    if (event.key === '[' && desktop.matches) workspace.collapsed = !workspace.collapsed
  }
}
watch(() => route.path, closePanels)
let timer: number
onMounted(() => {
  window.addEventListener('keydown', keydown)
  desktop.addEventListener('change', closePanels)
  timer = window.setInterval(() => { today.value = formatToday() }, 60_000)
})
onUnmounted(() => {
  window.removeEventListener('keydown', keydown)
  desktop.removeEventListener('change', closePanels)
  window.clearInterval(timer)
})
</script>

<template>
  <div class="workspace">
    <Sidebar class="desktop-sidebar" :collapsed="workspace.collapsed"
      @toggle="workspace.collapsed = !workspace.collapsed" @help="dialog = 'help'" />
    <main class="flex min-w-0 flex-1 flex-col">
      <header class="page-header flex items-center gap-3">
        <DialogRoot v-model:open="drawer">
          <Button variant="ghost" size="icon" class="bg-card md:hidden" aria-label="打开导航" @click="drawer = true">
            <Menu class="size-5" />
          </Button>
          <DialogPortal>
            <DialogOverlay class="overlay" />
            <DialogContent :aria-describedby="undefined" class="drawer">
              <DialogTitle class="sr-only">工作台导航</DialogTitle>
              <Sidebar mobile @toggle="drawer = false" @navigate="drawer = false" />
            </DialogContent>
          </DialogPortal>
        </DialogRoot>
        <div class="mr-auto min-w-0">
          <h1 class="page-title">{{ heading }}</h1>
          <p v-if="route.name === 'overview'" class="mt-1 hidden text-sm text-muted-foreground sm:block">
            欢迎回来，今天是 {{ today }}
          </p>
        </div>
        <div class="theme-toggle flex shrink-0 rounded-full bg-card p-0.5" role="group" aria-label="界面主题">
          <Button v-for="(icon, i) in [Sun, Moon]" :key="i" :variant="workspace.dark === Boolean(i) ? 'secondary' : 'ghost'"
            size="icon" class="size-8" :aria-label="i ? '深色模式' : '浅色模式'"
            :title="i ? '深色模式' : '浅色模式'" :aria-pressed="workspace.dark === Boolean(i)" @click="workspace.dark = Boolean(i)">
            <component :is="icon" class="size-[17px]" />
          </Button>
        </div>
        <Button variant="ghost" aria-label="快速跳转" class="size-9 bg-card px-0 text-[13px] text-muted-foreground sm:w-auto sm:px-3.5" @click="dialog = 'jump'">
          <Search />
          <span class="hidden sm:inline">快速跳转</span>
          <kbd class="key ml-1 hidden lg:inline">{{ modifier }} K</kbd>
        </Button>
      </header>
      <RouterView />
    </main>
    <NavigationDialog v-if="dialog" :mode="dialog" :modifier="modifier" @close="dialog = null" />
  </div>
</template>
