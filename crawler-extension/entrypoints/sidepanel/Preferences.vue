<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { X, Eye, EyeOff } from '@lucide/vue'
import { saveSettings, type Settings } from '../../lib/settings'
import Button from './Button.vue'

const props = defineProps<{ current: Settings; hasMessages: boolean }>()
const emit = defineEmits<{ saved: [value: Settings]; close: [] }>()
const draft = reactive({ ...props.current })
const dialog = ref<HTMLDialogElement>(), visible = ref(false), saving = ref(false), error = ref('')
onMounted(() => dialog.value?.showModal())
async function save() {
  if (props.hasMessages && draft.base.trim().replace(/\/+$/, '') !== props.current.base &&
    !confirm('更换接口地址会清空当前对话，避免将历史消息发送至其他服务。继续吗？')) return
  saving.value = true; error.value = ''
  try { emit('saved', await saveSettings(draft)) }
  catch (e) { error.value = e instanceof Error ? e.message : '未能保存模型设置。' }
  finally { saving.value = false }
}
</script>
<template>
  <dialog ref="dialog" aria-labelledby="settings-title" @cancel.prevent="!saving && emit('close')">
    <form @submit.prevent="save">
      <div class="flex items-center justify-between"><h2 id="settings-title">模型设置</h2>
        <Button type="button" aria-label="关闭设置" :disabled="saving" @click="emit('close')"><X /></Button>
      </div>
      <p class="muted">使用支持流式输出及工具调用的 OpenAI 兼容接口。网页观察、标注和对话会发送至此服务。</p>
      <label>Base URL<input required type="url" :value="draft.base" placeholder="https://api.example.com/v1" @input="draft.base = ($event.target as HTMLInputElement).value; draft.key = ''"></label>
      <label>模型名称<input required v-model="draft.model" placeholder="Model ID"></label>
      <label>API Key<span class="relative block"><input required v-model="draft.key" :type="visible ? 'text' : 'password'" autocomplete="off" placeholder="修改接口地址后需重新输入密钥">
        <Button class="eye" type="button" :aria-label="visible ? '隐藏密钥' : '显示密钥'" @click="visible = !visible"><EyeOff v-if="visible" /><Eye v-else /></Button>
      </span></label>
      <label class="flex items-center gap-2"><input type="checkbox" v-model="draft.remember">记住 API Key</label>
      <p class="muted">{{ draft.remember ? '密钥将保存到本地，Chrome 不提供凭证级加密保护。' : '密钥仅在本次浏览器会话期间保留。' }}</p>
      <p v-if="draft.base.startsWith('http:')" class="warning">HTTP 会明文传输密钥及网页内容，请仅用于可信的本地服务。</p>
      <p v-if="error" role="alert">{{ error }}</p>
      <Button variant="primary" type="submit" :disabled="saving" class="w-full">{{ saving ? '等待授权…' : '保存设置' }}</Button>
    </form>
  </dialog>
</template>
