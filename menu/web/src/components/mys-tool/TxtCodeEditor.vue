<template><div ref="host" class="txt-code-host" aria-label="TXT 策略源代码编辑器"></div></template>

<script setup>
// 编辑器独立异步加载，所有文本与可视化修改都进入同一份撤销历史。
import { ref, onMounted, onBeforeUnmount, watch } from 'vue'
import { Compartment, EditorState, Transaction } from '@codemirror/state'
import { EditorView, keymap, lineNumbers, highlightActiveLine, highlightActiveLineGutter } from '@codemirror/view'
import { defaultKeymap, history, historyKeymap, undo, redo } from '@codemirror/commands'
import { bracketMatching, StreamLanguage, syntaxHighlighting, defaultHighlightStyle, HighlightStyle } from '@codemirror/language'
import { tags } from '@lezer/highlight'
import { useTheme } from '../../composables/useTheme.js'
import { autocompletion, completionKeymap, closeBrackets, closeBracketsKeymap } from '@codemirror/autocomplete'
import { setDiagnostics, lintGutter } from '@codemirror/lint'
import { searchKeymap, highlightSelectionMatches } from '@codemirror/search'

const props = defineProps({ modelValue: { type: String, default: '' }, catalog: { type: Object, required: true }, diagnostics: { type: Array, default: () => [] } })
const emit = defineEmits(['update:modelValue', 'selection', 'save', 'focus'])
const host = ref(null)
let view

// 单独切换深色高亮扩展，保留当前选区、撤销历史和默认主题的原始配色。
const { isDark } = useTheme()
const editorTheme = new Compartment()
const darkHighlight = HighlightStyle.define([
  { tag: tags.comment, color: 'var(--abgi-text-secondary)' },
  { tag: tags.keyword, color: '#da8fff' },
  { tag: tags.number, color: '#ffd60a' },
  { tag: tags.variableName, color: '#64d2ff' },
  { tag: tags.punctuation, color: 'var(--abgi-text)' },
])
function highlightTheme() {
  return isDark.value
    ? [EditorView.darkTheme.of(true), syntaxHighlighting(darkHighlight)]
    : syntaxHighlighting(defaultHighlightStyle)
}
watch(isDark, () => view?.dispatch({ effects: editorTheme.reconfigure(highlightTheme()) }))

// 中文角色、别名和动作共用目录补全；代码片段携带中文参数说明。
function completions(context) {
  const word = context.matchBefore(/[\p{L}\p{N}_]+/u)
  if (!word && !context.explicit) return null
  const options = props.catalog.actions.flatMap((action) => [action.method, ...action.aliases].map((name) => ({ label: name, displayLabel: `${name} · ${action.label}`, type: 'function', detail: action.description, apply: name === action.method ? action.example : name })))
  options.push({ label: 'round', detail: '指定轮次，如 1,3-5；只放在动作段开头', apply: 'round(1),', type: 'keyword' })
  for (const character of props.catalog.characters) for (const name of new Set([character.name, ...(character.aliases || [])])) options.push({ label: name, type: 'variable', apply: `${name} `, detail: name === character.name ? '角色出场段' : `${character.name} 的别名` })
  return { from: word?.from ?? context.pos, options, validFor: /^[\p{L}\p{N}_]*$/u }
}

// 轻量词法高亮只负责显示，真实结构和错误由无损解析器处理。
const language = StreamLanguage.define({
  token(stream) {
    if (stream.sol() && stream.match(/\s*(?:\/\/|#).*/u)) return 'comment'
    if (stream.eatSpace()) return null
    if (stream.match(/\d+(?:\.\d+)?/u)) return 'number'
    if (stream.match(/[(),;|]/u)) return 'punctuation'
    if (stream.match(/[A-Za-z]+/u)) return 'keyword'
    if (stream.match(/[\p{L}]+/u)) return 'variableName'
    stream.next(); return null
  },
})

// 暴露事务接口，使拖动、参数编辑和连招插入都能够一次撤销。
function change(value) {
  if (!view || !value) return
  view.dispatch({ changes: value, selection: { anchor: value.from + value.insert.length }, scrollIntoView: true })
}
function focusRange(from, to = from) {
  if (!view) return
  view.dispatch({ selection: { anchor: Math.min(from, view.state.doc.length), head: Math.min(to, view.state.doc.length) }, scrollIntoView: true })
  view.focus()
}
function reset(value) {
  if (!view) return
  view.setState(createState(value))
  refreshDiagnostics()
}
const selection = () => view ? { from: view.state.selection.main.from, to: view.state.selection.main.to } : { from: 0, to: 0 }
defineExpose({ change, reset, focusRange, selection, undo: () => view && undo(view), redo: () => view && redo(view) })

// 编辑器高度固定在工作区内；手机布局由父组件控制。
function createState(doc) {
  return EditorState.create({ doc, extensions: [
    lineNumbers(), highlightActiveLine(), highlightActiveLineGutter(), history(), bracketMatching(), closeBrackets(), lintGutter(), language,
    editorTheme.of(highlightTheme()), highlightSelectionMatches(), autocompletion({ override: [completions] }), EditorView.lineWrapping,
    keymap.of([{ key: 'Mod-s', run: () => { emit('save'); return true } }, ...closeBracketsKeymap, ...defaultKeymap, ...historyKeymap, ...searchKeymap, ...completionKeymap]),
    EditorView.domEventHandlers({ focus: () => emit('focus') }),
    EditorView.updateListener.of((update) => {
      if (update.docChanged) emit('update:modelValue', update.state.doc.toString())
      if (update.selectionSet || update.docChanged) emit('selection', selection())
    }),
    EditorView.theme({ '&': { height: '100%', fontSize: '13px' }, '.cm-scroller': { overflow: 'auto', fontFamily: 'Consolas, "Microsoft YaHei", monospace' }, '.cm-content': { padding: '16px 0', minHeight: '340px' }, '.cm-gutters': { background: '#f7f6fa', border: 'none', color: '#9a93a4' }, '&.cm-focused': { outline: 'none' } }),
  ] })
}
function refreshDiagnostics() {
  if (!view) return
  view.dispatch(setDiagnostics(view.state, props.diagnostics.map((item) => ({ ...item, from: Math.min(item.from, view.state.doc.length), to: Math.min(Math.max(item.from, item.to), view.state.doc.length) }))))
}
watch(() => props.modelValue, (value) => { if (view && view.state.doc.toString() !== value) view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: value }, annotations: Transaction.addToHistory.of(false) }) })
watch(() => props.diagnostics, refreshDiagnostics)
onMounted(() => { view = new EditorView({ state: createState(props.modelValue), parent: host.value }); refreshDiagnostics() })
onBeforeUnmount(() => view?.destroy())
</script>

<style scoped>
/* 编辑区域不向外扩展，长策略独立滚动。 */
.txt-code-host { height: 560px; min-width: 0; border: 1px solid #e6e1ec; border-radius: 12px; overflow: hidden; background: white; }
@media (max-width: 900px) { .txt-code-host { height: 55vh; min-height: 340px; } }
</style>

<style>

/* 深色玻璃主题：编辑器使用深色表面；不加滤镜，避免补全浮层受容器裁切。 */
html[data-theme="dark"] .txt-code-host {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-solid) !important; box-shadow: var(--abgi-shadow) !important;
}
/* 底色只绘制一次，保留 CodeMirror 的深色语法高亮和选区图层。 */
html[data-theme="dark"] .txt-code-host .cm-editor {
  background: var(--abgi-surface-solid) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .txt-code-host .cm-scroller,
html[data-theme="dark"] .txt-code-host .cm-content {
  background: transparent !important;
  color: var(--abgi-text) !important;
  caret-color: var(--abgi-accent-text);
}
html[data-theme="dark"] .txt-code-host .cm-gutters,
html[data-theme="dark"] .txt-code-host .cm-panels {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text-secondary) !important;
}
html[data-theme="dark"] .txt-code-host .cm-tooltip {
  background: var(--abgi-surface-solid) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text-secondary) !important;
}
html[data-theme="dark"] .txt-code-host .cm-selectionMatch,
html[data-theme="dark"] .txt-code-host .cm-searchMatch,
html[data-theme="dark"] .txt-code-host .cm-tooltip-autocomplete ul li[aria-selected] {
  background: var(--abgi-accent-soft) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .txt-code-host .cm-activeLine,
html[data-theme="dark"] .txt-code-host .cm-activeLineGutter {
  background: var(--abgi-surface-hover) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .txt-code-host .cm-selectionBackground {
  background: var(--abgi-accent-soft) !important;
}
html[data-theme="dark"] .txt-code-host .cm-content ::selection {
  background: var(--abgi-accent-soft) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .txt-code-host .cm-cursor {
  border-left-color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .txt-code-host .cm-diagnostic-error {
  border-left-color: var(--abgi-danger) !important;
}
html[data-theme="dark"] .txt-code-host .cm-diagnostic-warning {
  border-left-color: var(--abgi-warning) !important;
}
</style>
