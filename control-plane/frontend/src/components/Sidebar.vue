<script setup lang="ts">
import { Keyboard, PanelLeftClose, PanelLeftOpen, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { sections } from '@/navigation'

defineProps<{ collapsed?: boolean; mobile?: boolean }>()
defineEmits<{ toggle: []; navigate: []; help: [] }>()
</script>

<template>
  <aside class="sidebar" :class="{ collapsed }">
    <div class="brand-row">
      <RouterLink v-if="!collapsed" to="/" class="flex items-center gap-2.5" aria-label="Crawler 首页" @click="$emit('navigate')">
        <img src="/crawler.svg" alt="" class="size-8" />
        <strong class="text-[19px] font-semibold tracking-[-.035em]">Crawler</strong>
      </RouterLink>
      <Button variant="ghost" size="icon-sm" class="rounded-lg text-muted-foreground"
        :aria-label="mobile ? '关闭导航' : collapsed ? '展开侧栏' : '收起侧栏'"
        :title="mobile ? '关闭导航' : collapsed ? '展开侧栏 [' : '收起侧栏 ['" @click="$emit('toggle')">
        <X v-if="mobile" /><PanelLeftOpen v-else-if="collapsed" /><PanelLeftClose v-else />
      </Button>
    </div>
    <nav aria-label="主导航" class="flex-1 overflow-y-auto">
      <div v-for="section in sections" :key="section.title" class="nav-section">
        <h2 v-if="section.title" class="nav-label">{{ section.title }}</h2>
        <RouterLink v-for="page in section.links" :key="page.name" :to="page.path"
          class="nav-item" :class="{ 'router-link-active': $route.meta.page.name === page.name }" :title="collapsed ? page.title : undefined" :aria-label="page.title" @click="$emit('navigate')">
          <component :is="page.icon" />
          <span v-if="!collapsed">{{ page.title }}</span>
        </RouterLink>
      </div>
    </nav>
    <div v-if="!mobile" class="mt-5 border-t pt-3">
      <button class="nav-item w-full" aria-label="键盘快捷键" title="键盘快捷键 (?)" @click="$emit('help')">
        <Keyboard />
        <template v-if="!collapsed">键盘快捷键<kbd class="key ml-auto">?</kbd></template>
      </button>
    </div>
  </aside>
</template>
