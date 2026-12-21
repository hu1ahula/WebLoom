import { t, useNotice } from '@/i18n'
import { computed, onUnmounted, ref, shallowRef, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter, type NavigationGuard } from 'vue-router'
import { api, ApiError, message } from '@/lib/api'
import { useAuth } from '@/stores/auth'
import { download, editPath, entry, importSkill, readFile, skillPath, type Document, type FileNode, type Skill } from './api'

const template = '---\nname:\ndescription:\n---\n\n'
const draft = (): Document => ({ path: entry, hash: '', content: template, size: 0 })
export type Mutation = { kind: 'file' | 'directory' | 'rename' | 'delete'; path: string; from?: string }

export function useEditor() {
  const route = useRoute(), router = useRouter(), auth = useAuth()
  const name = ref(''), nodes = shallowRef<FileNode[]>([]), issues = ref('')
  const doc = shallowRef<Document>(), text = ref(''), path = ref(entry), revision = ref(0)
  const error = useNotice(), treeError = useNotice(), unavailable = useNotice(), failed = ref(false)
  const loading = ref(false), saving = ref(false), changing = ref(false), conflict = ref(false)
  const busy = computed(() => saving.value || changing.value || loading.value)
  const dirty = computed(() => !!doc.value && text.value !== doc.value.content)
  const status = computed(() => saving.value ? t('skills.saving') : loading.value ? t('skills.reading') : failed.value ? t('skills.failed') : !doc.value ? t('skills.readOnly') : dirty.value ? t('skills.unsaved') : name.value ? t('skills.saved') : t('skills.notCreated'))
  const lifetime = new AbortController()
  let treeRequest: AbortController | undefined
  let readRequest: AbortController | undefined
  let resolvePrompt: ((choice: 'save' | 'discard' | 'cancel') => void) | undefined
  const prompting = ref(false)
  function answer(choice: 'save' | 'discard' | 'cancel') {
    prompting.value = false
    resolvePrompt?.(choice)
    resolvePrompt = undefined
  }
  function replace(docValue: Document | undefined) {
    doc.value = docValue
    text.value = docValue?.content ?? ''
    revision.value++
    failed.value = conflict.value = false
    error.value = unavailable.value = ''
  }
  async function refresh(reloadClean = false) {
    if (!name.value) return
    treeRequest?.abort()
    const { signal } = treeRequest = new AbortController()
    const base = skillPath(name.value)
    try {
      const [tree, info] = await Promise.all([api<FileNode[]>(`${base}/tree`, { signal }), api<Skill>(base, { signal })])
      if (signal.aborted) return
      nodes.value = tree
      issues.value = info.issues.join('；')
      treeError.value = ''
      if (reloadClean && !busy.value && !dirty.value) await read(path.value, !!doc.value)
    } catch (e) { if (!signal.aborted) treeError.value = () => message(e) }
  }
  async function read(target: string, preserve = false) {
    readRequest?.abort()
    const { signal } = readRequest = new AbortController()
    loading.value = true
    try {
      const file = await readFile(name.value, target, signal)
      if (signal.aborted) return false
      path.value = target
      replace(file)
      return true
    } catch (e) {
      if (signal.aborted) return false
      if (preserve) error.value = () => message(e)
      else {
        path.value = target
        replace(undefined)
        unavailable.value = () => message(e)
      }
      return false
    } finally { if (!signal.aborted) loading.value = false }
  }
  // Import returns only metadata. Do not overwrite a concurrent external edit or re-import on retry.
  async function confirmCreation() {
    const file = await readFile(name.value, entry, lifetime.signal)
    if (file.content !== text.value) {
      conflict.value = true
      failed.value = true
      return false
    }
    doc.value = file
    return true
  }
  async function save(leaving = false) {
    if (!doc.value || busy.value || !dirty.value) return false
    saving.value = true
    failed.value = false
    error.value = ''
    const content = text.value, existing = !!doc.value.hash
    try {
      if (existing) {
        const file = await api<Document>(`${skillPath(name.value)}/files`, {
          method: 'PUT', body: JSON.stringify({ path: path.value, hash: doc.value.hash, content }),
        })
        doc.value = file
      } else {
        if (!name.value) {
          const created = await importSkill(new File([content], entry, { type: 'text/markdown' }))
          if (lifetime.signal.aborted || !auth.allowed) return false
          name.value = created.name
        }
        if (!await confirmCreation()) return false
        if (!leaving) await router.replace(editPath(name.value))
      }
      if (!leaving) void refresh()
      return !dirty.value
    } catch (e) {
      failed.value = true
      if (existing && e instanceof ApiError && e.status === 409) conflict.value = true
      else error.value = () => (!existing && name.value ? t('skills.readBack') : '') + message(e)
      return false
    } finally { saving.value = false }
  }
  async function allowChange(leaving = false) {
    if (saving.value || changing.value || prompting.value || conflict.value) return false
    if (!dirty.value) return true
    prompting.value = true
    const choice = await new Promise<'save' | 'discard' | 'cancel'>(resolve => { resolvePrompt = resolve })
    if (choice === 'save') return save(leaving)
    return choice === 'discard'
  }
  async function open(target: string) {
    if (target === path.value && doc.value && !loading.value) return
    if (await allowChange()) await read(target)
  }
  async function reload() {
    if (await read(path.value, true)) {
      if (route.name === 'skill-new') await router.replace(editPath(name.value))
      void refresh()
    }
  }
  async function mutate(op: Mutation) {
    if (busy.value) return false
    const deleting = op.kind === 'delete', rename = op.kind === 'rename'
    const affected = (p: string) => path.value === p || path.value.startsWith(p + '/')
    const removed = deleting && affected(op.path)
    if ((removed || op.kind === 'file') && !await allowChange()) return false
    changing.value = true
    const base = skillPath(name.value)
    try {
      if (deleting) await api(`${base}/files?${new URLSearchParams({ path: op.path })}`, { method: 'DELETE' })
      else if (rename) {
        await api(`${base}/rename`, { method: 'POST', body: JSON.stringify({ from: op.from, to: op.path }) })
        if (op.from && affected(op.from)) {
          path.value = op.path + path.value.slice(op.from.length)
          if (doc.value) doc.value = { ...doc.value, path: path.value }
        }
      } else await api(`${base}/files`, { method: 'POST', body: JSON.stringify({ path: op.path, type: op.kind }) })
      await refresh()
      if (removed || op.kind === 'file') await read(removed ? entry : op.path)
      return true
    } finally { changing.value = false }
  }
  async function getFile(target: string) {
    try { await download(name.value, target) } catch (e) { error.value = () => message(e) }
  }
  watch(() => route.params.name, raw => {
    if (!route.meta.immersive) return
    const next = String(raw ?? '')
    if (next && next === name.value) return
    treeRequest?.abort()
    readRequest?.abort()
    loading.value = false
    name.value = next
    nodes.value = []
    issues.value = treeError.value = ''
    path.value = entry
    replace(next ? undefined : draft())
    if (next) { void refresh(); void read(entry) }
  }, { immediate: true })
  const guard: NavigationGuard = to => {
    if (!auth.allowed || (to.name === 'skill-edit' && to.params.name === name.value)) return true
    return allowChange(true)
  }
  onBeforeRouteLeave(guard)
  onBeforeRouteUpdate(guard)
  function warn(event: BeforeUnloadEvent) {
    if (dirty.value || saving.value || changing.value) { event.preventDefault(); event.returnValue = true }
  }
  window.addEventListener('beforeunload', warn)
  onUnmounted(() => {
    lifetime.abort(); treeRequest?.abort(); readRequest?.abort(); answer('cancel')
    window.removeEventListener('beforeunload', warn)
  })
  return { name, nodes, issues, doc, text, path, revision, error, treeError, unavailable, busy, dirty, status, loading,
    prompting, answer, conflict, refresh, open, reload, save, mutate, getFile }
}
