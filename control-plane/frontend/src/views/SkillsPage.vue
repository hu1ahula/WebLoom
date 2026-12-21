<script lang="ts">
import { t, useNotice } from '@/i18n'
import { dateTime } from '@/i18n/format'
// Only keep navigation state for a round trip through the editor.
let previous: { search: string; filter: string; top: number } | undefined
</script>
<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { BookOpen, ChevronDown, Download, Ellipsis, LoaderCircle, Pencil, Plus, RefreshCw, Search, Trash2, Upload, X } from '@lucide/vue'
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger } from 'reka-ui'
import { Button } from '@/components/ui/button'
import { api, message } from '@/lib/api'
import { relative } from '@/tasks/model'
import { download, editPath, skillPath } from '@/skills/api'
import { useSkills } from '@/skills/useSkills'
import SkillDialog from '@/skills/SkillDialog.vue'
import SkillImport from '@/skills/SkillImport.vue'
import CapabilityTag from '@/components/CapabilityTag.vue'
import '@/runs/runs.css'

const { items, search, matches, loading, error, refresh } = useSkills()
const filter = ref(previous?.filter ?? ''), now = ref(Date.now())
search.value = previous?.search ?? ''
const top = previous?.top ?? 0
previous = undefined
const cards = computed(() => matches.value.filter(s => !filter.value || s.valid === (filter.value === 'valid')))
const importing = ref(false), removing = ref(''), deleting = ref(false), deleteError = useNotice()
const notice = useNotice(), actionError = useNotice()
let timer: number | undefined
async function changed(key: string, name: string) {
  importing.value = false
  removing.value = actionError.value = ''
  notice.value = () => t(key, { name })
  clearTimeout(timer)
  timer = window.setTimeout(() => { notice.value = '' }, 3500)
  await refresh()
}
async function remove() {
  if (deleting.value) return
  deleting.value = true
  try {
    await api(skillPath(removing.value), { method: 'DELETE' })
    await changed('skills.deleted', removing.value)
  } catch (e) { deleteError.value = () => message(e) }
  finally { deleting.value = false }
}
async function exportZip(name: string) {
  actionError.value = ''
  try { await download(name) } catch (e) { actionError.value = () => message(e) }
}
onMounted(async () => {
  await refresh()
  await nextTick()
  if (top && items.value) window.scrollTo(0, top)
})
onBeforeRouteLeave(to => {
  if (to.meta.immersive) previous = { search: search.value, filter: filter.value, top: scrollY }
})
onUnmounted(() => clearTimeout(timer))
</script>
<template>
  <div class="skill-page flex-1">
    <div class="skill-tools flex flex-wrap items-center gap-2">
      <label class="flex h-10 min-w-0 flex-1 items-center gap-2 rounded-xl bg-card px-3 focus-within:ring-1 focus-within:ring-primary">
        <Search class="size-4 shrink-0 text-muted-foreground" />
        <input v-model="search" type="search" :aria-label="t('skills.search')" :placeholder="t('skills.search')" class="min-w-0 flex-1 text-sm outline-none" />
      </label>
      <div class="relative"><select v-model="filter" class="h-10 cursor-pointer appearance-none rounded-xl bg-card pr-9 pl-3 text-sm" :aria-label="t('skills.status')">
        <option value="">{{ t('common.allStatuses') }}</option><option value="valid">{{ t('skills.valid') }}</option><option value="invalid">{{ t('runs.error') }}</option>
      </select><ChevronDown class="pointer-events-none absolute top-3 right-3 size-4 text-muted-foreground" /></div>
      <Button variant="ghost" size="icon" :aria-label="t('skills.refresh')" :title="t('common.refresh')" :disabled="loading" @click="now = Date.now(); refresh()"><RefreshCw :class="{ 'animate-spin': loading }" /></Button>
      <div class="ml-auto flex gap-2">
        <Button variant="outline" size="sm" @click="importing = true"><Upload />{{ t('common.import') }}</Button>
        <Button size="sm" variant="secondary" @click="$router.push('/skills/new')"><Plus />{{ t('skills.create') }}</Button>
      </div>
    </div>
    <div v-if="error || actionError || notice" :role="error || actionError ? 'alert' : 'status'" class="mt-4 flex items-center gap-2 rounded-xl bg-card px-4 py-2 text-sm" :class="{ 'text-red-500': error || actionError }">
      {{ error || actionError || notice }}
      <Button v-if="error" size="sm" variant="outline" @click="refresh">{{ t('common.retry') }}</Button>
      <Button v-else variant="ghost" size="icon-sm" class="ml-auto" :aria-label="t('common.dismiss')" @click="actionError = notice = ''"><X /></Button>
    </div>
    <div v-if="cards.length" class="skill-grid mt-5 grid gap-4">
      <article v-for="s in cards" :key="s.name" class="skill-card relative flex min-w-0 flex-col rounded-xl border bg-card p-5">
        <div class="flex items-center gap-3">
          <CapabilityTag :name="s.name" icon class="size-10" />
          <RouterLink :to="editPath(s.name)" class="min-w-0 flex-1 truncate font-semibold after:absolute after:inset-0 after:rounded-xl" :title="s.name">{{ s.name }}</RouterLink>
          <DropdownMenuRoot><DropdownMenuTrigger as-child>
            <Button variant="ghost" size="icon-sm" class="relative -mr-2 text-muted-foreground" :aria-label="t('common.actionsFor', { path: s.name })"><Ellipsis class="size-5" /></Button>
          </DropdownMenuTrigger><DropdownMenuPortal><DropdownMenuContent align="end" :side-offset="4" class="run-menu">
            <DropdownMenuItem @select="$router.push(editPath(s.name))"><Pencil />{{ t('common.edit') }}</DropdownMenuItem>
            <DropdownMenuItem @select="exportZip(s.name)"><Download />{{ t('skills.export') }}</DropdownMenuItem>
            <DropdownMenuItem class="text-red-500" @select="deleteError = ''; removing = s.name"><Trash2 />{{ t('common.delete') }}</DropdownMenuItem>
          </DropdownMenuContent></DropdownMenuPortal></DropdownMenuRoot>
        </div>
        <p class="my-4 line-clamp-3 h-[66px] text-[13px] leading-[22px] break-words" :class="s.valid ? 'text-muted-foreground' : 'text-red-500'">{{ s.valid ? s.description : s.issues.join('；') }}</p>
        <footer class="flex items-center gap-2 border-t pt-3 text-xs text-muted-foreground">
          <span class="size-1.5 rounded-full" :class="s.valid ? 'bg-emerald-500' : 'bg-red-500'" />
          <span :class="{ 'text-red-500': !s.valid }">{{ s.valid ? t('skills.valid') : t('runs.error') }}</span>
          <time class="ml-auto" :title="s.updatedAt ? `SKILL.md · ${dateTime(s.updatedAt)}` : undefined">{{ s.updatedAt ? relative(s.updatedAt, now) : '—' }}</time>
        </footer>
      </article>
    </div>
    <div v-else-if="!error" class="mt-20 grid justify-items-center gap-4 text-sm text-muted-foreground">
      <LoaderCircle v-if="loading" class="animate-spin" />
      <template v-else><BookOpen class="size-9 opacity-55" />{{ items?.length ? t('skills.noMatch') : t('skills.empty') }}
        <Button v-if="items?.length" variant="outline" size="sm" @click="search = filter = ''">{{ t('common.clearSelection') }}</Button>
      </template>
    </div>
    <SkillImport v-if="importing" @close="importing = false" @imported="changed('skills.imported', $event)" />
    <SkillDialog v-if="removing" :title="t('skills.delete')" :description="t('skills.deleteNote', { name: removing })" :error="deleteError" :busy="deleting" @close="removing = ''">
      <template #actions><Button size="sm" variant="outline" :disabled="deleting" @click="removing = ''">{{ t('common.cancel') }}</Button>
        <Button size="sm" class="bg-red-600 hover:bg-red-700" :disabled="deleting" @click="remove">{{ t('common.confirmDelete') }}</Button></template>
    </SkillDialog>
  </div>
</template>
<style scoped>
.skill-page { container-type: inline-size; }
.skill-tools label { max-width: 390px; }
.skill-grid { grid-template-columns: repeat(5, minmax(0,1fr)); }
@container (width < 1500px) { .skill-grid { grid-template-columns: repeat(4, minmax(0,1fr)); } }
@container (width < 1200px) { .skill-grid { grid-template-columns: repeat(3, minmax(0,1fr)); } }
@container (width < 900px) { .skill-grid { grid-template-columns: repeat(2, minmax(0,1fr)); } }
@container (width < 580px) {
  .skill-grid { grid-template-columns: minmax(0,1fr); }
  .skill-tools label { flex-basis: 100%; max-width: none; }
  .skill-tools { gap: 6px; }
  .skill-tools select { padding-inline: 9px 30px; font-size: 13px; }
  .skill-tools > div:last-child { gap: 5px; }
  .skill-tools > div:last-child button { padding-inline: 10px; gap: 5px; font-size: 13px; }
}
@container (width < 315px) {
  .skill-tools > div:last-child svg { display: none; }
}
.skill-card:hover, .skill-card:focus-within { border-color: color-mix(in srgb,var(--icon) 32%,var(--border)); box-shadow: 0 5px 16px #30240c08; }
@media (prefers-reduced-motion: no-preference) {
  .skill-card { transition: transform .18s, border-color .18s, box-shadow .18s; }
  .skill-card:hover { transform: translateY(-2px); }
}
</style>
