<script setup lang="ts">
import { computed, onUnmounted } from 'vue'
import MarkdownIt from 'markdown-it'
import hljs from 'highlight.js/lib/core'
import json from 'highlight.js/lib/languages/json'
import javascript from 'highlight.js/lib/languages/javascript'

const props = defineProps<{ text: string }>()
hljs.registerLanguage('json', json)
hljs.registerLanguage('javascript', javascript)
const md = new MarkdownIt({ html: false, breaks: true }).disable(['image', 'link', 'autolink'])
const blocks: string[] = []
md.renderer.rules.fence = (tokens, i) => {
  const token = tokens[i]!, lang = token.info.trim().split(/\s+/)[0]!.toLowerCase()
  const source = token.content, id = blocks.push(source) - 1
  const language = lang === 'js' ? 'javascript' : lang
  const code = ['json','javascript'].includes(language) && source.length < 60000
    ? hljs.highlight(source, { language }).value : md.utils.escapeHtml(source)
  return `<div class="snippet"><div>${md.utils.escapeHtml(lang || 'text')}<button data-copy="${id}">复制</button></div><pre><code>${code}</code></pre></div>`
}
const html = computed(() => { blocks.length = 0; return md.render(props.text) })
let timer: number | undefined
async function copy(e: MouseEvent) {
  const button = e.target
  if (!(button instanceof HTMLButtonElement)) return
  const source = blocks[Number(button.dataset.copy)]
  if (source == null) return
  try { await navigator.clipboard.writeText(source); button.textContent = '已复制' }
  catch { button.textContent = '请手动选择复制' }
  timer = window.setTimeout(() => { button.textContent = '复制' }, 2000)
}
onUnmounted(() => clearTimeout(timer))
</script>
<template><div class="markdown" @click="copy" v-html="html" /></template>
