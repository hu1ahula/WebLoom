<script setup lang="ts">
import { t } from '@/i18n'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { Menu } from '@lucide/vue'
import { DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'
import { Button } from '@/components/ui/button'
import Sidebar from '@/components/Sidebar.vue'
import { useWorkspace } from '@/stores/workspace'
import { useAuth } from '@/stores/auth'

const route = useRoute()
const auth = useAuth()
const workspace = useWorkspace()
const heading = computed(() => {
  if (route.name === 'overview') return t('overview.title')
  if (route.name === 'task-edit') return t('tasks.editTitle')
  if (route.name === 'task-new') return route.query.copyFrom ? t('tasks.copyTitle') : t('tasks.createTitle')
  if (route.name === 'dataset-edit') return t('datasets.edit')
  if (route.name === 'dataset-new') return route.query.copyFrom ? t('datasets.copy') : t('datasets.create')
  return route.meta.page && t(route.meta.page.title)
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
          <Button variant="ghost" size="icon" class="bg-card md:hidden" :aria-label="t('navigation.open')" @click="drawer = true">
            <Menu class="size-5" />
          </Button>
          <DialogPortal>
            <DialogOverlay class="overlay drawer-overlay" />
            <DialogContent :aria-describedby="undefined" class="drawer">
              <DialogTitle class="sr-only">{{ t('navigation.workspace') }}</DialogTitle>
              <Sidebar mobile @toggle="closeDrawer" @navigate="closeDrawer" />
            </DialogContent>
          </DialogPortal>
        </DialogRoot>
        <div class="mr-auto min-w-0">
          <h1 class="page-title">{{ heading }}</h1>
        </div>
      </header>
      <RouterView />
    </main>
  </div>
</template>
