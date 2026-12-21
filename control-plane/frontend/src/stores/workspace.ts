import { ref } from 'vue'
import { defineStore } from 'pinia'
import type { Locale } from '@/i18n'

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
  const locale = ref<Locale | undefined>(saved.locale === 'zh-CN' || saved.locale === 'en-US' ? saved.locale : undefined)
  return { dark, collapsed, locale }
})

export function persistWorkspace(store: ReturnType<typeof useWorkspace>) {
  store.$subscribe((_, state) => {
    try {
      localStorage.setItem(key, JSON.stringify({
        ...loadPreferences(), dark: state.dark, collapsed: state.collapsed, locale: state.locale,
      }))
    } catch {
      // Storage can be unavailable in a private browser session.
    }
  })
}
