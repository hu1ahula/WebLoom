<script setup lang="ts">
import { Check, Languages, Moon, Sun } from '@lucide/vue'
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger } from 'reka-ui'
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import { locale, t } from '@/i18n'
import { useWorkspace } from '@/stores/workspace'

defineProps<{ languageOnly?: boolean }>()
const workspace = useWorkspace()
const languages = { 'zh-CN': '简体中文', 'en-US': 'English' } as const
const nextTheme = computed(() => workspace.dark ? t('common.light') : t('common.dark'))
</script>

<template>
  <div class="flex items-center gap-1">
    <DropdownMenuRoot>
      <DropdownMenuTrigger as-child>
        <Button variant="ghost" size="icon" :aria-label="t('common.language')" :title="t('common.language')"><Languages /></Button>
      </DropdownMenuTrigger>
      <DropdownMenuPortal>
        <DropdownMenuContent align="end" :side-offset="6" :collision-padding="8" class="z-[110] min-w-36 rounded-xl border bg-card p-1 text-sm shadow-lg">
          <DropdownMenuItem v-for="(name, lang) in languages" :key="lang" :lang="lang"
            class="flex cursor-pointer items-center justify-between rounded-lg px-3 py-2 outline-none data-highlighted:bg-accent"
            :aria-current="lang === locale" @select="workspace.locale = lang">
            {{ name }}<Check v-if="lang === locale" class="size-4" />
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenuPortal>
    </DropdownMenuRoot>
    <Button v-if="!languageOnly" variant="ghost" size="icon" :aria-label="nextTheme" :title="t('common.switchTheme', { theme: nextTheme })"
      @click="workspace.dark = !workspace.dark"><component :is="workspace.dark ? Sun : Moon" /></Button>
  </div>
</template>
