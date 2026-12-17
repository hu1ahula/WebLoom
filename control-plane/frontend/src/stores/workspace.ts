import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { pages, type Page } from '@/navigation'

const key = 'crawler.workspace.v1'

function loadPreferences() {
  try {
    return JSON.parse(localStorage.getItem(key) ?? '{}') ?? {}
  } catch {
    return {}
  }
}

export const useWorkspace = defineStore('workspace', () => {
  const saved = loadPreferences()
  const dark = ref(saved.dark === true)
  const collapsed = ref(saved.collapsed === true)
  const history = ref<string[]>(Array.isArray(saved.history) ? saved.history : [])
  const recent = computed(() => history.value.flatMap(name => pages.filter(page => page.name === name)))

  function visit(page: Page) {
    if (page.name === 'overview') return
    history.value = [page.name, ...history.value.filter(name => name !== page.name)].slice(0, 4)
  }

  return { dark, collapsed, history, recent, visit }
})

export function persistWorkspace(store: ReturnType<typeof useWorkspace>) {
  store.$subscribe((_, state) => {
    try {
      localStorage.setItem(key, JSON.stringify({
        dark: state.dark, collapsed: state.collapsed, history: state.history,
      }))
    } catch {
      // Storage can be unavailable in a private browser session.
    }
  })
}
