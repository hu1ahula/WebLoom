<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { Menu, Moon, Sun } from '@lucide/vue'
import { DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'
import { Button } from '@/components/ui/button'
import Sidebar from '@/components/Sidebar.vue'
import { useWorkspace } from '@/stores/workspace'
import { useAuth } from '@/stores/auth'

const route = useRoute()
const auth = useAuth()
const workspace = useWorkspace()
const nextTheme = computed(() => workspace.dark ? '浅色模式' : '深色模式')
const heading = computed(() => {
  if (route.name === 'overview') return '工作台概览'
  if (route.name === 'task-edit') return '编辑采集任务'
  if (route.name === 'task-new') return route.query.copyFrom ? '复制采集任务' : '新建采集任务'
  if (route.name === 'dataset-edit') return '编辑数据集'
  if (route.name === 'dataset-new') return route.query.copyFrom ? '复制数据集' : '新建数据集'
  return route.meta.page?.title
})
const drawer = ref(false)
const desktop = window.matchMedia('(min-width: 768px)')
function closeDrawer() { drawer.value = false }
watch(() => route.path, closeDrawer)
onMounted(() => desktop.addEventListener('change', closeDrawer))
onUnmounted(() => desktop.removeEventListener('change', closeDrawer))
</script>

<template>
  <RouterView v-if="route.name === 'login'" />
  <RouterView v-else-if="auth.allowed && route.meta.immersive" />
  <div v-else-if="auth.allowed" class="workspace">
    <Sidebar class="desktop-sidebar" :collapsed="workspace.collapsed"
      @toggle="workspace.collapsed = !workspace.collapsed" />
    <main class="flex min-w-0 flex-1 flex-col">
      <header class="page-header flex items-center gap-3">
        <DialogRoot v-model:open="drawer">
          <Button variant="ghost" size="icon" class="bg-card md:hidden" aria-label="打开导航" @click="drawer = true">
            <Menu class="size-5" />
          </Button>
          <DialogPortal>
            <DialogOverlay class="overlay drawer-overlay" />
            <DialogContent :aria-describedby="undefined" class="drawer">
              <DialogTitle class="sr-only">工作台导航</DialogTitle>
              <Sidebar mobile @toggle="closeDrawer" @navigate="closeDrawer" />
            </DialogContent>
          </DialogPortal>
        </DialogRoot>
        <div class="mr-auto min-w-0">
          <h1 class="page-title">{{ heading }}</h1>
        </div>
        <Button variant="ghost" size="icon" class="bg-card" :aria-label="nextTheme" :title="`切换到${nextTheme}`"
          @click="workspace.dark = !workspace.dark">
          <component :is="workspace.dark ? Sun : Moon" class="size-[17px]" />
        </Button>
      </header>
      <RouterView />
    </main>
  </div>
</template>
