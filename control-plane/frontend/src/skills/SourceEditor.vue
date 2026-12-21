<script setup lang="ts">
import { locale, t } from '@/i18n'
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { Compartment, EditorState } from '@codemirror/state'
import { EditorView, drawSelection, highlightActiveLine, highlightActiveLineGutter, highlightSpecialChars, keymap, lineNumbers } from '@codemirror/view'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { bracketMatching, defaultHighlightStyle, foldGutter, foldKeymap, indentOnInput, syntaxHighlighting } from '@codemirror/language'
import { closeBrackets, closeBracketsKeymap } from '@codemirror/autocomplete'
import { highlightSelectionMatches, searchKeymap } from '@codemirror/search'
import { oneDark } from '@codemirror/theme-one-dark'
import { useWorkspace } from '@/stores/workspace'
import { language } from './languages'

// The parent keys the editor by file revision. Saving keeps this instance and undo history.
const props = defineProps<{ path: string; initial: string; locked: boolean }>()
const emit = defineEmits<{ change: [text: string]; cursor: [line: number, column: number] }>()
const workspace = useWorkspace()
const holder = ref<HTMLElement>()
const theme = new Compartment(), syntax = new Compartment(), lock = new Compartment()
const appearance = () => workspace.dark ? oneDark : syntaxHighlighting(defaultHighlightStyle)
const labels = new Compartment()
function editorLabels() {
  return [
    EditorView.contentAttributes.of({ 'aria-label': t('skills.content'), spellcheck: 'false' }),
    EditorState.phrases.of({
      Find: t('skills.editor.find'), Replace: t('skills.editor.replace'), next: t('skills.editor.next'),
      previous: t('skills.editor.previous'), all: t('skills.editor.all'), 'match case': t('skills.editor.case'),
      regexp: t('skills.editor.regex'), 'by word': t('skills.editor.word'), replace: t('skills.editor.replace'),
      'replace all': t('skills.editor.replaceAll'), close: t('common.close'), 'Go to line': t('skills.editor.line'),
      go: t('skills.editor.go'), 'Fold line': t('skills.editor.fold'), 'Unfold line': t('skills.editor.unfold'),
      'folded code': t('skills.editor.folded'), unfold: t('skills.editor.unfold'),
    }),
  ]
}
let view: EditorView | undefined
onMounted(() => {
  const eol = props.initial.includes('\r\n') ? '\r\n' : '\n'
  view = new EditorView({
    parent: holder.value,
    doc: props.initial.replace(/\r\n?/g, '\n'),
    extensions: [lineNumbers(), highlightActiveLineGutter(), highlightSpecialChars(), history(), foldGutter(),
      drawSelection(), indentOnInput(), bracketMatching(), closeBrackets(), highlightActiveLine(), highlightSelectionMatches(),
      EditorView.lineWrapping, labels.of(editorLabels()),
      keymap.of([...closeBracketsKeymap, ...defaultKeymap, ...searchKeymap, ...historyKeymap, ...foldKeymap, indentWithTab]),
      syntax.of([]), theme.of(appearance()), lock.of(EditorState.readOnly.of(props.locked)),
      EditorView.updateListener.of(update => {
        if (update.docChanged) emit('change', update.state.doc.sliceString(0, undefined, eol))
        if (update.selectionSet || update.docChanged) {
          const pos = update.state.selection.main.head, line = update.state.doc.lineAt(pos)
          emit('cursor', line.number, pos - line.from + 1)
        }
      }),
    ],
  })
  language(props.path).load?.().then(lang => view?.dispatch({ effects: syntax.reconfigure(lang) }))
    .catch(() => { /* Language chunks are optional; plain text editing remains available. */ })
})
watch(locale, () => view?.dispatch({ effects: labels.reconfigure(editorLabels()) }))
watch(() => workspace.dark, () => view?.dispatch({ effects: theme.reconfigure(appearance()) }))
watch(() => props.locked, v => view?.dispatch({ effects: lock.reconfigure(EditorState.readOnly.of(v)) }))
onUnmounted(() => { view?.destroy(); view = undefined })
</script>
<template><div ref="holder" class="skill-source min-h-0 flex-1" /></template>
<style>
.skill-source .cm-editor { height: 100%; font-size: 14px; background: var(--card); color: var(--foreground); }
.skill-source .cm-editor.cm-focused, .skill-source .cm-content:focus { outline: none; }
.skill-source .cm-scroller { font-family: Consolas, 'SFMono-Regular', monospace; line-height: 1.7; }
.skill-source .cm-gutters { background: var(--card); border-color: var(--border); color: var(--icon); }
.skill-source .cm-content { padding-block: 14px; }
.skill-source .cm-line { padding-inline: 15px; }
.skill-source .cm-activeLine, .skill-source .cm-activeLineGutter { background-color: color-mix(in srgb, var(--icon) 9%, transparent); }
.skill-source .cm-panels { background: var(--background); color: var(--foreground); border-color: var(--border); }
.skill-source .cm-textfield { background: var(--card); border-color: var(--border); border-radius: 4px; }
</style>
