<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { CircleUserRound, LogOut, PanelLeftClose, PanelLeftOpen, X } from '@lucide/vue'
import { useAuth } from '@/stores/auth'
import { Button } from '@/components/ui/button'
import { sections } from '@/navigation'

const auth = useAuth(), route = useRoute()
function logout() {
  if (['task-new', 'task-edit', 'dataset-new', 'dataset-edit'].includes(String(route.name)) &&
      !window.confirm('退出登录将丢弃未保存的编辑，确定退出吗？')) return
  void auth.logout()
}
const props = defineProps<{ collapsed?: boolean; mobile?: boolean }>()
defineEmits<{ toggle: []; navigate: [] }>()
const toggleLabel = computed(() => props.mobile ? '关闭导航' : props.collapsed ? '展开侧栏' : '收起侧栏')
</script>

<template>
  <aside class="sidebar" :class="{ collapsed }">
    <div class="brand-row">
      <RouterLink to="/" class="flex items-center gap-2.5 overflow-hidden md:max-xl:gap-1.5" aria-label="WebLoom 首页"
        :inert="collapsed" :aria-hidden="collapsed" @click="$emit('navigate')">
        <img src="/crawler.svg" alt="" class="size-8 shrink-0" />
        <strong class="text-[19px] font-semibold tracking-[-.035em]">WebLoom</strong>
      </RouterLink>
      <Button variant="ghost" size="icon-sm" class="rounded-lg text-muted-foreground"
        :aria-label="toggleLabel" :title="toggleLabel" :aria-expanded="mobile ? undefined : !collapsed" @click="$emit('toggle')">
        <X v-if="mobile" /><PanelLeftOpen v-else-if="collapsed" /><PanelLeftClose v-else />
      </Button>
    </div>
    <nav aria-label="主导航" class="flex-1 overflow-y-auto">
      <div v-for="section in sections" :key="section.title" class="nav-section">
        <h2 v-if="section.title" class="nav-label" :aria-hidden="collapsed"><span>{{ section.title }}</span></h2>
        <RouterLink v-for="page in section.links" :key="page.name" :to="page.path"
          class="nav-item" :class="{ 'router-link-active': route.meta.page?.name === page.name }" :title="collapsed ? page.title : undefined" :aria-label="page.title" @click="$emit('navigate')">
          <component :is="page.icon" />
          <span>{{ page.title }}</span>
        </RouterLink>
      </div>
    </nav>
    <footer v-if="auth.session?.authenticated" class="mt-3 border-t pt-3">
      <div class="flex items-center gap-2 px-1.5">
        <div v-if="!collapsed" class="flex min-w-0 flex-1 items-center gap-2 text-sm">
          <CircleUserRound class="size-5 shrink-0 text-muted-foreground" />
          <span class="truncate" :title="auth.session.username">{{ auth.session.username }}</span>
        </div>
        <Button variant="ghost" size="icon-sm" aria-label="退出登录" title="退出登录" :disabled="auth.busy" @click="logout"><LogOut /></Button>
      </div>
      <p v-if="auth.error" role="alert" class="mt-2 text-xs text-red-500">{{ auth.error }}</p>
    </footer>
  </aside>
</template>
