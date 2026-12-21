import { t, useNotice } from '@/i18n'
import { computed, onUnmounted, ref, shallowRef, watch, type Ref } from 'vue'
import { api, ApiError, message } from '@/lib/api'
import type { Skill } from './api'

export function useSkills(selected?: Ref<string[]>) {
  const items = shallowRef<Skill[]>()
  const loading = ref(false), error = useNotice(), search = ref('')
  const byName = computed(() => new Map(items.value?.map(s => [s.name, s])))
  const matches = computed(() => {
    const q = search.value.trim().toLowerCase()
    return (items.value ?? []).filter(s => !q || `${s.name} ${s.description}`.toLowerCase().includes(q))
  })
  const issues = computed(() => {
    const result = new Map<string, string>()
    if (items.value) for (const name of selected?.value ?? []) {
      const item = byName.value.get(name)
      if (!item?.valid) result.set(name, item?.issues.join('；') || t('skills.missing'))
    }
    return result
  })
  let current: AbortController | undefined
  async function refresh() {
    current?.abort()
    const { signal } = current = new AbortController()
    loading.value = true
    error.value = ''
    try {
      const list = await api<{ items: Skill[]; total: number }>('skills?all=true', { signal })
      if (list.items.length !== list.total) throw new ApiError(() => t('skills.incomplete'), 500)
      if (!signal.aborted) items.value = list.items
    } catch (e) { if (!signal.aborted) error.value = () => message(e) }
    finally { if (!signal.aborted) loading.value = false }
  }
  if (selected) watch(() => selected.value?.length, count => {
    if (count && !items.value && !loading.value) void refresh()
  }, { immediate: true })
  onUnmounted(() => current?.abort())
  return { items, byName, issues, loading, error, search, matches, refresh }
}
