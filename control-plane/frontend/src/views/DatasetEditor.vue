<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { LoaderCircle, LockKeyhole, Plus } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { api, message } from '@/lib/api'
import { blank, copyLink, fromSchema, readSchema, toSchema, type Dataset, type Field } from '@/datasets/model'
import ImportFields from '@/datasets/ImportFields.vue'
import SchemaRow from '@/datasets/SchemaRow.vue'
import '@/runs/runs.css'
import '@/datasets/datasets.css'

const router = useRouter(), route = useRoute()
const editId = computed(() => String(route.params.id || ''))
const source = computed(() => editId.value || String(route.query.copyFrom || ''))
const fresh = () => ({ name: '', description: '', root: { ...blank('object'), children: [blank()] } })
const draft = ref(fresh())
const fields = computed(() => draft.value.root.children)
const locked = ref(false), loading = ref(true), saving = ref(false)
const initial = ref(''), failure = ref(''), error = ref(''), retry = ref(0)
const code = ref(false), text = ref(''), originalText = ref('')
const dirty = computed(() => !!initial.value && (initial.value !== JSON.stringify(draft.value) || (code.value && text.value !== originalText.value)))
watch([source, editId, retry], async (_, __, cleanup) => {
  loading.value = true
  initial.value = failure.value = error.value = ''
  locked.value = code.value = false
  const ctrl = new AbortController()
  cleanup(() => ctrl.abort())
  try {
    if (source.value) {
      if (!/^[a-f\d-]{36}$/i.test(source.value)) { failure.value = '数据集 ID 无效'; return }
      const ds = await api<Dataset>(`datasets/${source.value}`, { signal: ctrl.signal })
      if (ctrl.signal.aborted) return
      locked.value = !!editId.value && ds.locked
      const name = editId.value ? ds.name : `${ds.name.slice(0,195)} 副本`
      draft.value = { name, description: ds.description, root: fromSchema(ds.jsonSchema) }
    } else draft.value = fresh()
    initial.value = JSON.stringify(draft.value)
  } catch (e) { if (!ctrl.signal.aborted) failure.value = message(e) }
  finally { if (!ctrl.signal.aborted) loading.value = false }
}, { immediate: true })
function canLeave() {
  return !saving.value && (!dirty.value || window.confirm('更改尚未保存，确定离开吗？'))
}
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate(canLeave)
function warn(event: BeforeUnloadEvent) {
  if (dirty.value || saving.value) { event.preventDefault(); event.returnValue = true }
}
window.addEventListener('beforeunload', warn)
onUnmounted(() => window.removeEventListener('beforeunload', warn))

function empty() {
  return !fields.value.length || (fields.value.length === 1 && JSON.stringify(fields.value[0]) === JSON.stringify(blank()))
}
function append(items: Field[]) {
  if (locked.value) return
  if (empty()) fields.value.splice(0)
  fields.value.push(...items)
  error.value = ''
}
function toggleCode() {
  try {
    if (code.value) {
      if (text.value !== originalText.value) draft.value.root = readSchema(text.value)
    } else {
      originalText.value = text.value = empty() ? '' : JSON.stringify(toSchema(draft.value.root), null, 2)
    }
    code.value = !code.value
    error.value = ''
  } catch (e) { error.value = (e as Error).message }
}
async function save() {
  if (saving.value || loading.value || failure.value) return
  const name = draft.value.name.trim(), description = draft.value.description.trim()
  if (!name || !description) { error.value = '请填写数据集名称和描述'; return }
  let body: string
  try {
    const root = code.value ? readSchema(text.value) : draft.value.root
    body = JSON.stringify({ name, description, jsonSchema: toSchema(root) })
  } catch (e) { error.value = (e as Error).message; return }
  saving.value = true
  try {
    await api<Dataset>(editId.value ? `datasets/${editId.value}` : 'datasets', { method: editId.value ? 'PUT' : 'POST', body })
    initial.value = ''
    saving.value = false
    await router.replace('/datasets')
  } catch (e) { error.value = message(e) }
  finally { saving.value = false }
}
</script>

<template>
  <form class="surface ds-editor flex-1" aria-label="数据集编辑器" @submit.prevent="save" @input="error = ''">
    <div v-if="loading" class="ds-empty"><LoaderCircle class="animate-spin" /></div>
    <div v-else-if="failure" class="ds-empty" role="alert">{{ failure }}<Button type="button" size="sm" variant="outline" @click="retry++">重试</Button></div>
    <fieldset v-else :disabled="saving" class="min-w-0">
      <div class="ds-basics">
        <label>数据集名称<input v-model="draft.name" required maxlength="200" placeholder="例如：笔记本电脑商品" /></label>
        <label>数据集描述<textarea v-model="draft.description" required rows="2" placeholder="说明每条记录代表什么" /></label>
      </div>
      <div class="ds-fields-heading">
        <h2>字段定义 <span v-if="!code">{{ fields.length }}</span></h2>
        <Button type="button" size="sm" variant="ghost" @click="toggleCode">{{ code ? '可视化编辑' : 'JSON Schema' }}</Button>
        <template v-if="!locked && !code"><ImportFields @add="append" />
          <Button type="button" size="sm" variant="outline" @click="fields.push(blank())"><Plus />添加字段</Button>
        </template>
      </div>
      <div v-if="locked" class="ds-locked"><LockKeyhole class="size-4 shrink-0" /><span>字段结构已锁定，可在可视化编辑中修改显示名。调整结构请 <RouterLink :to="copyLink(editId)">复制为新数据集</RouterLink>。</span></div>
      <template v-if="code">
        <textarea v-model="text" aria-label="JSON Schema 源码" class="font-mono" rows="18" spellcheck="false" :readonly="locked" placeholder="粘贴 JSON Schema，切换到可视化编辑检查字段" />
        <p class="ds-help">Draft-07 子集。每层对象需设置 additionalProperties: false。x-order 指定同级字段顺序。</p>
      </template>
      <template v-else>
        <div class="ds-grid" :class="{ locked }">
          <div class="ds-row ds-labels"><span v-if="!locked" /><span>字段名</span><span>显示名</span><span>类型</span><span>必填</span><span>字段描述</span></div>
          <SchemaRow v-for="(field,i) in fields" :key="field.key" :field="field" :siblings="fields" :index="i" :locked="locked" :position="String(i+1)" :depth="1" />
        </div>
        <p v-if="!locked" class="ds-help">字段名以英文字母开头，可含数字和下划线。object 可添加子字段，array 需指定元素类型。必填表示字段必须存在，非空请设置最小长度。</p>
      </template>
    </fieldset>
    <footer v-if="!loading" class="ds-save">
      <p v-if="error" role="alert" class="mr-auto break-all text-[13px] text-red-500">{{ error }}</p>
      <Button variant="outline" size="sm" type="button" :disabled="saving" @click="router.push('/datasets')">取消</Button>
      <Button v-if="!failure" variant="secondary" size="sm" type="submit" :disabled="saving">{{ saving ? '保存中…' : '保存' }}</Button>
    </footer>
  </form>
</template>
