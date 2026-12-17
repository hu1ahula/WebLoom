<script setup lang="ts">
import { ArrowUpRight, ChevronRight, Clock3 } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { pages } from '@/navigation'
import { useWorkspace } from '@/stores/workspace'

const workspace = useWorkspace()
const modules = pages.filter(page => page.name !== 'overview')
</script>

<template>
  <nav aria-label="模块入口" class="shortcut-grid">
    <RouterLink v-for="page in modules" :key="page.path" :to="page.path" class="shortcut">
      <div class="flex items-start justify-between">
        <span class="module-icon"><component :is="page.icon" /></span>
        <ArrowUpRight class="shortcut-arrow size-5" />
      </div>
      <div>
        <h2 class="font-semibold">{{ page.title }}</h2>
        <p>{{ page.description }}</p>
      </div>
    </RouterLink>
  </nav>
  <section class="surface recent flex flex-1 flex-col">
    <div class="flex h-9 items-center justify-between">
      <h2 class="flex items-center gap-2.5 font-semibold"><Clock3 class="size-[19px]" />最近访问</h2>
      <Button v-if="workspace.recent.length" variant="ghost" size="sm" class="text-muted-foreground" @click="workspace.history = []">清空记录</Button>
    </div>
    <div v-if="workspace.recent.length" class="mt-3 divide-y">
      <RouterLink v-for="page in workspace.recent" :key="page.name" :to="page.path" class="recent-link">
        <span class="module-icon"><component :is="page.icon" /></span>
        <span class="text-[15px] font-medium">{{ page.title }}</span>
        <span class="text-sm text-muted-foreground max-sm:hidden">{{ page.description }}</span>
        <ChevronRight class="ml-auto size-[18px] text-muted-foreground" />
      </RouterLink>
    </div>
    <div v-else class="empty-history">
      <img src="/history.svg" alt="" width="300" height="176" />
      <h3 class="mt-3 font-semibold">暂无访问记录</h3>
      <p class="mt-2 text-sm text-muted-foreground">最近打开的页面会显示在这里</p>
    </div>
  </section>
</template>
