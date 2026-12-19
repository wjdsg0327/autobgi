<template>
  <!-- 工具栏选择本地资源，正文编辑始终留在当前编排页。 -->
  <a-modal :open="open" wrap-class-name="bgi-flow-overlay" :width="800" :footer="null" :z-index="1200"
    :mask-closable="false" :closable="!busy" @cancel="close">
    <template #title>
      <span class="overlay-title"><span class="title-symbol" aria-hidden="true"><FolderOpenOutlined /></span>脚本与地图追踪</span>
    </template>
    <div class="resource-editor">
      <fieldset :disabled="busy" class="resource-types">
        <legend class="resource-sr">资源类型</legend>
        <button v-for="type in types" :key="type.key" type="button" class="resource-tab"
          :class="{ selected: kind === type.key }" :aria-pressed="kind === type.key" @click="changeKind(type.key)">
          <CodeOutlined v-if="type.key === 'js'" aria-hidden="true" /><AimOutlined v-else aria-hidden="true" />{{ type.label }}
        </button>
      </fieldset>
      <div class="resource-toolbar">
        <a-select :value="selection || undefined" show-search option-filter-prop="label" :options="options"
          :loading="busy" :disabled="busy" :placeholder="isScript ? '选择本地脚本' : '选择地图追踪路线'"
          :get-popup-container="trigger => trigger.parentElement" aria-label="选择本地资源" @change="loadSelection" />
        <a-button :disabled="busy" @click="startNew">{{ isScript ? '新建脚本' : '新建路线' }}</a-button>
      </div>
      <a-alert v-if="error" show-icon type="error" :message="error" />

      <!-- 名称用于创建原生目录或路线文件，已有资源保留原路径与其他资源的引用。 -->
      <template v-if="mode">
        <label v-if="mode === 'create'" class="resource-label">
          {{ isScript ? '脚本目录名称' : '路线相对路径' }}
          <a-input v-model:value="key" :disabled="busy" :placeholder="isScript ? '例如 每日巡查' : '例如 蒙德/采集路线.json'" />
        </label>
        <label class="resource-label">
          <span class="source-title"><span>{{ isScript ? '入口脚本' : '路线 JSON' }}</span><small>{{ entry }}</small></span>
          <textarea v-model="content" class="resource-code" :disabled="busy" spellcheck="false"
            :aria-label="isScript ? '脚本源码' : '路线 JSON 正文'"></textarea>
        </label>
        <small v-if="mode === 'edit'" class="resource-scope">保存后，引用此源文件的配置组都会使用修改后的内容。</small>
        <div class="resource-actions">
          <a-button v-if="mode === 'edit'" danger :disabled="busy" @click="remove">删除资源</a-button>
          <span class="resource-spacer"></span>
          <a-button v-if="mode === 'edit'" :disabled="busy" @click="loadSelection(selection)">重新读取</a-button>
          <a-button type="primary" :loading="busy" :disabled="!canSave" @click="save">
            {{ mode === 'create' ? '创建资源' : '保存修改' }}
          </a-button>
        </div>
      </template>
    </div>
  </a-modal>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { AimOutlined, CodeOutlined, FolderOpenOutlined } from '@ant-design/icons-vue'
import '../orchestration/flow-overlays.css' // 从工具栏单独打开资源库时也使用编排弹窗色板。
import { api, apiMethods } from '../../utils/api'

// 与画布只交换打开状态和变更事件，文件内容与配置组草稿分别保存。
const props = defineProps({
  open: { type: Boolean, default: false },
  target: { type: Object, default: null }
})
const emit = defineEmits(['update:open', 'changed'])
const types = [{ key: 'js', label: 'JS 脚本' }, { key: 'pathing', label: '地图追踪' }]
const endpoint = '/api/bgiFlow/resources'
const kind = ref('js')
const isScript = computed(() => kind.value === 'js')
const mode = ref('')
const selection = ref('')
const options = ref([])
const key = ref('')
const entry = ref('')
const revision = ref('')
const content = ref('')
const original = ref('')
const error = ref('')
const busy = ref(false)
const dirty = computed(() => mode.value === 'create' ? Boolean(key.value || original.value !== content.value) : original.value !== content.value)
const canSave = computed(() => !busy.value && key.value.trim() && content.value.trim() && (dirty.value || mode.value === 'create'))

// 输入冲突或网络失败时保留当前草稿，仅在用户明确选择放弃后再切换。
function confirmAction(title, description, okText, danger = false) {
  return new Promise(resolve => Modal.confirm({
    title, content: description, okText, cancelText: '取消', okType: danger ? 'danger' : 'primary', zIndex: 1250,
    onOk: () => resolve(true), onCancel: () => resolve(false)
  }))
}
function mayLeave() {
  return !dirty.value || confirmAction('放弃未保存的资源修改？', '继续后将关闭当前草稿。', '放弃修改', true)
}
function clearEditor() {
  mode.value = ''
  selection.value = ''
  key.value = ''
  entry.value = ''
  revision.value = ''
  content.value = ''
  original.value = ''
  error.value = ''
}

// 复用配置组的原生本地资源清单，使新建项目立即可以加入组内。
async function loadList() {
  const result = isScript.value ? await apiMethods.getLocalJsScripts() : await apiMethods.getLocalPathingFiles()
  const data = result.data || []
  options.value = isScript.value ? data.map(item => ({
    value: item.Name, label: item.Name === item.ChineseName ? item.Name : [item.ChineseName, item.Name].filter(Boolean).join(' · ')
  })) : data.map(item => ({ value: item.relativePath.replaceAll('\\', '/'), label: item.relativePath }))
}
async function perform(action) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await action()
  } catch (err) {
    error.value = err?.msg || err?.error || err?.message || '操作失败，请重试'
  } finally {
    busy.value = false
  }
}
async function changeKind(next) {
  if (busy.value || next === kind.value || !await mayLeave()) return
  kind.value = next
  clearEditor()
  options.value = []
  await perform(loadList)
}
async function close() {
  if (!busy.value && await mayLeave()) emit('update:open', false)
}
// 提供给上层路由守卫，避免导航期间丢失打开的资源草稿。
defineExpose({
  hasUnsavedChanges: computed(() => props.open && dirty.value),
  canLeave: () => !props.open || (!busy.value && mayLeave())
})
watch(() => props.open, open => {
  if (!open) return
  // 从流程节点进入时定位相应源文件，从工具栏进入时保留上次使用的资源类型。
  const target = props.target
  if (target?.key && types.some(type => type.key === target.kind)) kind.value = target.kind
  clearEditor()
  options.value = []
  perform(async () => {
    await loadList()
    if (target?.key && target.kind === kind.value) await readResource(target.key.replaceAll('\\', '/'))
  })
}, { immediate: true })

// 设置编辑基线，保存时携带文件版本，强制覆盖由后端拒绝。
function display(doc) {
  mode.value = 'edit'
  selection.value = doc.key
  key.value = doc.key
  entry.value = doc.entry
  revision.value = doc.revision
  content.value = doc.content
  original.value = doc.content
}
async function loadSelection(value) {
  if (busy.value || !await mayLeave()) return
  await perform(() => readResource(value))
}
async function readResource(value) {
  const res = await api.get(endpoint, { params: { kind: kind.value, key: value } })
  display(res.data)
}
async function startNew() {
  if (busy.value || !await mayLeave()) return
  clearEditor()
  mode.value = 'create'
  entry.value = isScript.value ? 'main.js' : ''
  content.value = isScript.value ? '// 在这里编写 BetterGI 脚本\n' :
    JSON.stringify({ info: { name: '', type: 'collect', map_name: 'Teyvat' }, positions: [] }, null, 2)
  original.value = content.value
}

// 成功写入后再刷新资源清单，版本冲突时保留可复制的正文。
async function save() {
  if (!canSave.value) return
  await perform(async () => {
    const req = { kind: kind.value, key: key.value.trim(), content: content.value, revision: revision.value }
    const res = mode.value === 'create' ? await api.post(endpoint, req) : await api.put(endpoint, req)
    display(res.data)
    emit('changed', { kind: kind.value, key: req.key })
    message.success('资源已保存')
    await loadList()
  })
}
async function remove() {
  if (busy.value || mode.value !== 'edit') return
  const scope = isScript.value ? '整个脚本目录及其文件' : '该路线 JSON 文件'
  const confirm = await confirmAction('删除「' + key.value + '」？',
    scope + '将移到 BetterGI 的 User/.abgi-deleted-resources。已被配置组引用的资源须先从组内移除。', '删除资源', true)
  if (!confirm) return
  await perform(async () => {
    await api.delete(endpoint, { data: { kind: kind.value, key: key.value, revision: revision.value } })
    emit('changed', { kind: kind.value, key: key.value })
    clearEditor()
    message.success('资源已删除')
    await loadList()
  })
}
</script>

<style scoped>
/* 与节点属性抽屉共享标题、类型选项和按钮样式，选择区域独立于文件正文。 */
.resource-editor { display: grid; gap: 13px; min-width: 0; color: var(--flow-ink); }
.resource-types { justify-self: start; display: flex; gap: 3px; min-width: 0; border: 1px solid var(--flow-line); border-radius: 11px; padding: 3px; margin: 0; }
.resource-tab { display: inline-flex; align-items: center; gap: 6px; padding: 5px 11px; border: 0; border-radius: 8px; background: transparent; color: var(--flow-muted); font: inherit; cursor: pointer; }
.resource-tab.selected { color: var(--flow-accent); background: var(--flow-soft); font-weight: 650; }
.resource-sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
.resource-toolbar, .resource-actions { display: flex; align-items: center; gap: 8px; }
.resource-toolbar { position: relative; min-width: 0; padding: 9px; border-radius: 12px; border: 1px solid var(--flow-line); background: var(--flow-panel); }
.resource-toolbar .ant-select, .resource-spacer { flex: 1; min-width: 0; }
.resource-label { display: grid; min-width: 0; gap: 6px; color: #67535e; font-weight: 600; }
.source-title { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 2px 8px; color: var(--flow-ink); }
.source-title small { font: 12px/1.5 Consolas, monospace; color: var(--flow-muted); overflow-wrap: anywhere; }
.resource-scope { color: var(--flow-muted); font-size: 12px; line-height: 1.6; }
/* 深色正文区域使长命令、JSON 缩进与文件名称容易区分，横向滚动限制在编辑框内。 */
.resource-code { box-sizing: border-box; width: 100%; min-width: 0; min-height: 140px; height: min(37vh, 360px); padding: 12px 14px; border: 1px solid #514452; border-radius: 11px; color: #f5ebf0; background: #352e38; caret-color: #ffbedf; font: 13px/1.65 Consolas, 'Microsoft YaHei', monospace; font-weight: 400; white-space: pre; overflow: auto; resize: vertical; tab-size: 2; }
.resource-code:focus-visible { outline: 2px solid var(--flow-pink); outline-offset: 2px; }
.resource-actions { padding-top: 10px; border-top: 1px solid var(--flow-line); }
@media (max-width: 500px) {
  .resource-actions { flex-wrap: wrap; }
  .resource-code { height: 30vh; padding: 10px; }
  .resource-toolbar { padding: 7px; }
  .resource-actions .ant-btn { padding-inline: 10px; }
}
</style>

<style>
/* 资源编辑器覆盖原有彩色标签和源码底色，不改变正文编辑与焦点行为。 */
html[data-theme="dark"] .bgi-flow-overlay .resource-editor { color: var(--abgi-text, #f1f5f9); }
html[data-theme="dark"] .bgi-flow-overlay :is(.resource-types, .resource-toolbar, .resource-actions) { border-color: var(--abgi-border, rgba(148, 163, 184, 0.16)); }
html[data-theme="dark"] .bgi-flow-overlay .resource-toolbar {
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  background: var(--abgi-surface, rgba(15, 23, 36, 0.88)); box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30)); backdrop-filter: blur(20px) saturate(180%);
}
html[data-theme="dark"] .bgi-flow-overlay .resource-label { color: var(--abgi-text, #f1f5f9); }
html[data-theme="dark"] .bgi-flow-overlay .resource-tab { color: var(--abgi-text-secondary, #94a3b8); }
html[data-theme="dark"] .bgi-flow-overlay .resource-tab.selected { background: var(--abgi-accent-soft, rgba(37, 99, 235, 0.14)); color: var(--abgi-accent-text, #60a5fa); }
html[data-theme="dark"] .bgi-flow-overlay .resource-code {
  background: var(--abgi-field, rgba(15, 23, 42, 0.76));
  border-color: var(--abgi-field-border, rgba(148, 163, 184, 0.22));
  color: var(--abgi-text, #f1f5f9);
  caret-color: var(--abgi-accent-text, #60a5fa);
}
html[data-theme="dark"] .bgi-flow-overlay .resource-code:focus-visible { outline-color: var(--abgi-accent, #3b82f6); }
</style>
