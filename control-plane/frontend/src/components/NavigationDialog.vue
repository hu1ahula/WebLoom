<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { CornerDownLeft, Search, X } from '@lucide/vue'
import { DialogClose, DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'
import { Button } from '@/components/ui/button'
import { pages } from '@/navigation'

const props = defineProps<{ mode: 'jump' | 'help'; modifier: string }>()
const emit = defineEmits<{ close: [] }>()
const router = useRouter()
const query = ref('')
const selected = ref(0)
const matches = computed(() => pages.filter(p => `${p.title} ${p.name}`.includes(query.value.trim().toLowerCase())))
watch(query, () => { selected.value = 0 })
function navigate(event: KeyboardEvent) {
  if (event.isComposing || !matches.value.length) return
  const length = matches.value.length
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault()
    selected.value = (selected.value + (event.key === 'ArrowDown' ? 1 : -1) + length) % length
  } else if (event.key === 'Enter') {
    const target = matches.value[selected.value]
    if (target) router.push(target.path)
    emit('close')
  }
}
const shortcuts = [['快速跳转', `${props.modifier} K`], ['展开 / 收起侧栏', '['], ['键盘快捷键', '?'], ['关闭弹窗', 'Esc']]
</script>

<template>
  <DialogRoot :open="true" @update:open="emit('close')">
    <DialogPortal>
      <DialogOverlay class="overlay" />
      <DialogContent :aria-describedby="undefined" class="panel-modal">
        <DialogTitle :class="mode === 'jump' ? 'sr-only' : 'p-5 font-semibold'">
          {{ mode === 'jump' ? '快速跳转' : '键盘快捷键' }}
        </DialogTitle>
        <template v-if="mode === 'jump'">
          <div class="flex items-center gap-3 border-b px-5 py-4">
            <Search class="size-5 text-muted-foreground" />
            <input v-model="query" type="text" placeholder="搜索页面…" aria-label="搜索页面" autocomplete="off"
              class="min-w-0 flex-1 bg-transparent pr-9 outline-none" @keydown="navigate" />
          </div>
          <div class="p-2">
            <RouterLink v-for="(page, i) in matches" :key="page.path" :to="page.path"
              class="flex items-center gap-3 rounded-xl p-3 text-sm" :class="{ 'bg-accent': selected === i }"
              @pointermove="selected = i" @focus="selected = i" @click="emit('close')">
              <component :is="page.icon" class="size-[18px] text-muted-foreground" />
              {{ page.title }}
              <CornerDownLeft v-if="selected === i" class="ml-auto size-4 text-muted-foreground" />
            </RouterLink>
            <p v-if="!matches.length" class="p-5 text-center text-sm text-muted-foreground">没有匹配的页面</p>
          </div>
        </template>
        <div v-else class="px-5 pb-3">
          <p v-for="[label, key] in shortcuts" :key="label" class="flex items-center justify-between border-t py-3 text-sm">
            {{ label }} <kbd class="key">{{ key }}</kbd>
          </p>
        </div>
        <DialogClose as-child>
          <Button variant="ghost" size="icon-sm" aria-label="关闭" class="absolute top-3 right-3"><X /></Button>
        </DialogClose>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
