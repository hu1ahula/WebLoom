<script setup lang="ts">
import { t } from '@/i18n'
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { CircleUserRound, LogOut, PanelLeftClose, PanelLeftOpen, X } from '@lucide/vue'
import { useAuth } from '@/stores/auth'
import { Button } from '@/components/ui/button'
import Preferences from './Preferences.vue'
import { sections } from '@/navigation'

const auth = useAuth(), route = useRoute()
function logout() {
  if (['task-new', 'task-edit', 'dataset-new', 'dataset-edit'].includes(String(route.name)) &&
      !window.confirm(t('login.confirmSignOut'))) return
  void auth.logout()
}
const props = defineProps<{ collapsed?: boolean; mobile?: boolean }>()
defineEmits<{ toggle: []; navigate: [] }>()
const toggleLabel = computed(() => props.mobile ? t('navigation.close') : props.collapsed ? t('navigation.expand') : t('navigation.collapse'))
</script>

<template>
  <aside class="sidebar" :class="{ collapsed }">
    <div class="brand-row">
      <RouterLink to="/" class="flex items-center gap-2.5 overflow-hidden md:max-xl:gap-1.5" :aria-label="t('navigation.home')"
        :inert="collapsed" :aria-hidden="collapsed" @click="$emit('navigate')">
        <img src="/crawler.svg" alt="" class="size-8 shrink-0" />
        <strong class="text-[19px] font-semibold tracking-[-.035em]">WebLoom</strong>
      </RouterLink>
      <Button variant="ghost" size="icon-sm" class="rounded-lg text-muted-foreground"
        :aria-label="toggleLabel" :title="toggleLabel" :aria-expanded="mobile ? undefined : !collapsed" @click="$emit('toggle')">
        <X v-if="mobile" /><PanelLeftOpen v-else-if="collapsed" /><PanelLeftClose v-else />
      </Button>
    </div>
    <nav :aria-label="t('navigation.main')" class="flex-1 overflow-y-auto">
      <div v-for="section in sections" :key="section.title" class="nav-section">
        <h2 v-if="section.title" class="nav-label" :aria-hidden="collapsed"><span>{{ t(section.title) }}</span></h2>
        <RouterLink v-for="page in section.links" :key="page.name" :to="page.path"
          class="nav-item" :class="{ 'router-link-active': route.meta.page?.name === page.name }" :title="collapsed ? t(page.title) : undefined" :aria-label="t(page.title)" @click="$emit('navigate')">
          <component :is="page.icon" />
          <span>{{ t(page.title) }}</span>
        </RouterLink>
      </div>
    </nav>
    <Preferences class="mt-3 border-t pt-3" :class="collapsed ? 'flex-col' : 'justify-end'" />
    <footer v-if="auth.session?.authenticated" class="mt-2">
      <div class="flex items-center gap-2 px-1.5">
        <div v-if="!collapsed" class="flex min-w-0 flex-1 items-center gap-2 text-sm">
          <CircleUserRound class="size-5 shrink-0 text-muted-foreground" />
          <span class="truncate" :title="auth.session.username">{{ auth.session.username }}</span>
        </div>
        <Button variant="ghost" size="icon-sm" :aria-label="t('login.signOut')" :title="t('login.signOut')" :disabled="auth.busy" @click="logout"><LogOut /></Button>
      </div>
      <p v-if="auth.error" role="alert" class="mt-2 text-xs text-red-500">{{ auth.error }}</p>
    </footer>
  </aside>
</template>
