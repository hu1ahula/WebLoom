<script setup lang="ts">
import { t } from '@/i18n'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { ChevronDown, ChevronRight, LoaderCircle, Play, Plus, RotateCcw, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import Picker from '@/data/Picker.vue'
import DatasetDrawer from '@/datasets/DatasetDrawer.vue'
import TaskConfirm from '@/tasks/TaskConfirm.vue'
import TaskSchedule from '@/tasks/TaskSchedule.vue'
import CapabilityPicker from '@/tasks/CapabilityPicker.vue'
import { useSkills } from '@/skills/useSkills'
import { environmentIssues, instructions, limits, limitKeys } from '@/tasks/model'
import { useEditor } from '@/tasks/useEditor'
import '@/runs/runs.css'
import '@/datasets/datasets.css'
import '@/data/data.css'
import '@/tasks/tasks.css'

const { draft, def, instruction, dataset, options, selectDataset, overrides, rows, collapsed, hosts, params, format,
  plan, scheduled, showParams, showLimits, saving, loading, retry, error, failure, invalid, pending, savedId, submit, save } = useEditor()
const preview = ref(false)
const selectedSkills = computed(() => def.value.capabilities.skills)
const { items, loading: checking, error: skillError, issues, refresh } = useSkills(selectedSkills)
const skills = computed(() => items.value?.filter(s => s.valid) ?? [])
const missing = computed(() => environmentIssues(def.value.capabilities.environment, options.value?.environment))
const blocked = computed(() => missing.value.size > 0 || (selectedSkills.value.length > 0 && (checking.value || !!skillError.value || !!issues.value.size)))
const sections = computed(() => [t('tasks.basics'), t('tasks.instructions'), t('tasks.rules'), t('tasks.parameters'), t('tasks.execution'), t('tasks.limits'), t('tasks.schedule')])
const active = ref(0), container = ref<HTMLElement>()
function track() {
  const nodes = container.value?.querySelectorAll('section')
  if (!nodes?.length) return
  let n = 0
  nodes.forEach((el, i) => { if (el.getBoundingClientRect().top < 112) n = i })
  active.value = Math.ceil(scrollY + innerHeight) >= document.documentElement.scrollHeight ? nodes.length - 1 : n
}
async function jump(i: number) {
  if (i === 3) showParams.value = true
  if (i === 5) showLimits.value = true
  await nextTick()
  container.value?.querySelectorAll('section')[i]?.scrollIntoView({block:'start'})
  active.value = i
}
watch(active, i => {
  const nav = document.querySelector<HTMLElement>('.task-nav'), item = nav?.children[i] as HTMLElement | undefined
  if (nav && item && nav.scrollWidth > nav.clientWidth) nav.scrollLeft = item.offsetLeft - (nav.clientWidth - item.clientWidth) / 2
})
onMounted(() => window.addEventListener('scroll', track, { passive: true }))
onUnmounted(() => window.removeEventListener('scroll', track))
function setLimit(key: keyof typeof limits, event: Event) {
  const input = event.target as HTMLInputElement
  if (input.value === '') delete def.value.limits[key]
  else def.value.limits[key] = input.valueAsNumber
}
function setRule(path: string, event: Event) {
  const value = (event.target as HTMLTextAreaElement).value
  if (invalid.value === `rule:${path}` && value.trim()) error.value = invalid.value = ''
  if (!value) delete overrides.value[path]
  else overrides.value[path] = value
}
</script>
<template>
  <div class="surface task-editor flex flex-1 flex-col">
    <div v-if="loading" class="ds-empty"><LoaderCircle class="animate-spin" /></div>
    <div v-else-if="failure" role="alert" class="ds-empty">{{ failure }}<Button size="sm" variant="outline" @click="retry++">{{ t('common.retry') }}</Button></div>
    <template v-else-if="options">
      <div class="task-layout">
        <nav class="task-nav" :aria-label="t('tasks.sections')">
          <button v-for="(name,i) in sections" :key="i" :aria-current="active === i ? 'location' : undefined" @click="jump(i)">{{ name }}</button>
        </nav>
        <fieldset ref="container" :disabled="saving" class="task-form min-w-0">
          <section>
            <h2>{{ t('tasks.basics') }}</h2>
            <label>{{ t('tasks.name') }}<input v-model="draft.name" data-task-field="name" maxlength="200" :placeholder="t('tasks.example')" /></label>
            <div class="task-grid task-basics">
              <div class="min-w-0"><div class="mb-2 flex items-center justify-between">{{ t('tasks.dataset') }}
                <button v-if="dataset" class="task-link" @click="preview = true">{{ t('tasks.schema') }}</button>
              </div><Picker :label="t('data.select')" path="datasets" dataset :selected="dataset" @choose="selectDataset" /></div>
              <label>{{ t('common.priority') }}<input v-model.number="draft.priority" data-task-field="priority" type="number" min="-2147483648" max="2147483647" /></label>
            </div>
          </section>
          <section>
            <h2>{{ t('tasks.instructions') }}</h2>
            <div class="flex items-center justify-between">{{ t('tasks.urls') }}
              <button class="task-link" :disabled="instruction.entryURLs.length >= 10" @click="instruction.entryURLs.push('')"><Plus class="size-3.5" />{{ t('tasks.addUrl') }}</button>
            </div>
            <div v-for="(_, i) in instruction.entryURLs" :key="i" class="mt-2 flex items-center gap-2">
              <input v-model="instruction.entryURLs[i]" :data-task-field="`url${i}`" :aria-label="t('tasks.entry', { index: i+1 })" type="url" placeholder="https://" />
              <Button v-if="instruction.entryURLs.length > 1" size="icon-sm" variant="ghost" :aria-label="t('tasks.removeUrl', { index: i+1 })" @click="instruction.entryURLs.splice(i,1)"><X /></Button>
            </div>
            <label class="mt-4">{{ t('tasks.hosts') }}<input v-model="hosts" :placeholder="t('tasks.hostHint')" /></label>
            <div class="task-grid">
              <label v-for="(meta,key) in instructions" :key="key">{{ t(meta[0]) }}<textarea v-model="instruction[key]" :data-task-field="key" rows="3" :placeholder="t(meta[1])" /></label>
            </div>
          </section>
          <section>
            <h2>{{ t('tasks.rules') }}</h2>
            <p v-if="!dataset" class="text-muted-foreground">{{ t('tasks.chooseFirst') }}</p>
            <template v-else>
              <p class="mb-3 text-xs text-muted-foreground">{{ t('tasks.ruleHint') }}</p>
              <div v-for="f in rows" :key="f.path" class="task-rule">
                <div class="min-w-0 break-all" :style="{paddingLeft: `${Math.min(f.parents.length,4)*10}px`}">
                  <div class="flex items-start gap-1">
                    <button v-if="!f.leaf" class="mt-0.5 shrink-0" :aria-label="t('tasks.toggle', { path: f.path })" :aria-expanded="!collapsed.has(f.path)" @click="collapsed.has(f.path) ? collapsed.delete(f.path) : collapsed.add(f.path)">
                      <ChevronRight v-if="collapsed.has(f.path)" class="size-4" /><ChevronDown v-else class="size-4" />
                    </button>
                    <span :title="f.description">{{ f.label }}<span v-if="f.required" :title="t('tasks.requiredField')" class="text-primary"> *</span></span>
                  </div>
                  <small>{{ f.path }} · {{ f.type }}</small>
                </div>
                <div class="min-w-0">
                  <textarea :aria-label="t('tasks.extractionFor', { path: f.path })" :data-task-field="`rule:${f.path}`" :aria-invalid="invalid === `rule:${f.path}`" rows="1" :value="overrides[f.path] || ''" :placeholder="f.fallback || (f.leaf ? t('tasks.enterRule') : t('tasks.childRule'))" :title="f.description" @input="setRule(f.path,$event)" />
                  <div class="mt-1 flex items-start gap-2 text-xs text-muted-foreground">
                    <button v-if="overrides[f.path]" class="task-link shrink-0" :aria-label="t('tasks.restoreFor', { path: f.path })" @click="delete overrides[f.path]"><RotateCcw class="size-3" />{{ t('common.restore') }}</button>
                    <span v-else>{{ f.source && t(f.source) }}</span>
                    <span v-if="f.description && (overrides[f.path] || f.source !== 'tasks.fieldDescription')" class="break-all">{{ f.description }}</span>
                  </div>
                </div>
              </div>
            </template>
          </section>
          <section>
            <button class="task-fold" :aria-expanded="showParams" @click="showParams = !showParams">{{ t('tasks.parameters') }}<small>{{ params.trim() === '{}' ? t('common.optional') : t('tasks.configured') }}</small><ChevronDown /></button>
            <div v-show="showParams" class="mt-4">
              <textarea v-model="params" class="font-mono" data-task-field="parameters" :aria-label="t('tasks.parameterJson')" rows="7" spellcheck="false" />
              <button class="task-link mt-2" @click="format">{{ t('tasks.format') }}</button>
            </div>
          </section>
          <section>
            <h2>{{ t('tasks.execution') }}</h2>
            <div class="task-grid">
              <label>{{ t('tasks.model') }}<select v-model="def.model.id" data-task-field="model">
                <option v-if="!options.models.some(m => m.id === def.model.id)" disabled :value="def.model.id">{{ def.model.id || t('common.model') }}{{ t('tasks.unavailable') }}</option>
                <option v-for="m in options.models" :key="m.id" :value="m.id">{{ m.id }}</option>
              </select></label>
              <label>{{ t('tasks.thinking') }}<select v-model="def.model.thinkingLevel"><option v-for="level in ['off','minimal','low','medium','high']" :key="level" :value="level">{{ t(`tasks.level.${level}`) }}</option></select></label>
              <label class="task-check"><input v-model="def.capabilities.browser.enabled" type="checkbox" />{{ t('tasks.enableBrowser') }}</label>
              <label v-if="def.capabilities.browser.enabled">{{ t('tasks.snapshot') }}<select v-model="def.capabilities.browser.snapshotMode"><option value="none">{{ t('tasks.snapshotMode.none') }}</option><option value="full">{{ t('tasks.snapshotMode.full') }}</option></select></label>
            </div>
            <CapabilityPicker v-model="def.capabilities.skills" :items="skills" :issues :loading="checking" :error="skillError" @refresh="refresh" />
            <CapabilityPicker v-model="def.capabilities.environment" environment :items="options.environment ?? []" :issues="missing" />
          </section>
          <section>
            <button class="task-fold" :aria-expanded="showLimits" @click="showLimits = !showLimits">{{ t('tasks.limits') }}<small>{{ Object.keys(def.limits).length ? t('tasks.customLimits', { count: Object.keys(def.limits).length }) : t('tasks.defaults') }}</small><ChevronDown /></button>
            <div v-show="showLimits" class="task-limits mt-4">
              <p class="text-xs text-muted-foreground">{{ t('tasks.limitHint') }}</p>
              <div class="task-grid"><label v-for="k in limitKeys" :key="k">{{ t(limits[k][0]) }}
                <input type="number" :data-task-field="k" :name="k" min="0" :max="limits[k][2]" :value="def.limits[k]" :placeholder="String(limits[k][1])" @input="setLimit(k, $event)" />
              </label></div>
              <button class="task-link mt-3" @click="def.limits = {}"><RotateCcw class="size-3" />{{ t('tasks.restoreLimits') }}</button>
            </div>
          </section>
          <section><h2>{{ t('tasks.schedule') }}</h2>
            <TaskSchedule v-model:scheduled="scheduled" v-model:enabled="draft.enabled" v-model:plan="plan" :scheduler="options.scheduler" />
          </section>
        </fieldset>
      </div>
      <footer class="task-save">
        <p v-if="error" role="alert" class="mr-auto text-xs text-red-500">{{ error }} <RouterLink v-if="savedId" :to="{path:'/runs',query:{taskId:savedId}}" class="underline">{{ t('tasks.viewRuns') }}</RouterLink></p>
        <Button variant="ghost" size="sm" :disabled="saving" @click="$router.push('/tasks')">{{ t('common.cancel') }}</Button>
        <Button variant="outline" size="sm" :disabled="saving || blocked" @click="submit(false)">{{ t('common.save') }}</Button>
        <Button variant="secondary" size="sm" :disabled="saving || blocked" @click="submit(true)"><Play />{{ t('tasks.actions.saveRun') }}</Button>
      </footer>
    </template>
  </div>
  <DatasetDrawer v-if="preview && dataset" :id="dataset.id" @close="preview = false" />
  <TaskConfirm v-if="pending" action="saveRun" :task="pending" :busy="saving" @close="pending = undefined" @confirm="save(pending)" />
</template>
