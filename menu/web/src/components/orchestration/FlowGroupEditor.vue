<template>
  <!-- 普通一条龙和流程编排共用配置组文件，组内草稿由抽屉单独保存。 -->
  <a-drawer :open="visible" width="min(940px, 100vw)" root-class-name="bgi-flow-overlay" :mask-closable="!busy"
    :keyboard="!busy" :closable="!busy" @close="close">
    <template #title>
      <span class="overlay-title"><span class="title-symbol" aria-hidden="true"><PartitionOutlined /></span>{{ name }} · 配置组</span>
      <p v-if="listFirst" class="group-scope">保存后，所有引用此配置组的一条龙都会使用新设置。</p>
    </template>
    <div v-if="loading" class="load-state" role="status"><a-spin /> 正在读取配置组…</div>
    <a-result v-else-if="loadError" status="error" title="配置组读取失败" :sub-title="loadError">
      <template #extra><a-button @click="readGroup">重新读取</a-button></template>
    </a-result>
    <div v-else-if="revision" :inert="busy || undefined" class="group-editor" :class="{ 'list-first': listFirst, 'editing-project': active && tab === 'flow' }">
      <a-alert v-if="writeError" type="error" show-icon :message="writeError">
        <template v-if="conflict || reloadSuggested" #action><a-button size="small" @click="reload">重新读取</a-button></template>
      </a-alert>
      <!-- 页签共享一份文件版本，组设置与节点次序可以一并修改。 -->
      <div class="view-bar">
        <div role="group" aria-label="配置组视图" class="view-choices">
          <button :aria-pressed="tab === 'flow'" @click="tab = 'flow'">{{ listFirst ? '组内项目' : '节点流程' }} <span>{{ nodes.length }}</span></button>
          <button :aria-pressed="tab === 'settings'" @click="tab = 'settings'">配置组设置</button>
        </div>
        <a-button v-if="!listFirst" size="small" @click="emit('resources')"><template #icon><FolderOpenOutlined /></template>脚本与路线资源库</a-button>
      </div>
      <GroupSettingsEditor v-if="tab === 'settings'" v-model="config" :original-value="originalConfig" :errors="configErrors" :disabled="busy" />
      <template v-else>
        <!-- 资源从当前 BetterGI 读取，Shell 直接作为组内的新节点添加。 -->
        <div class="palette">
          <label class="type-choice">节点类型
            <select v-model="addType" @change="pickValue = undefined"><option value="Javascript">JS 脚本</option><option value="Pathing">地图追踪</option><option value="Shell">Shell 命令</option></select>
          </label>
          <a-select v-if="addType !== 'Shell'" v-model:value="pickValue" class="picker" show-search allow-clear option-filter-prop="label"
            :loading="catalogBusy" :options="addType === 'Javascript' ? scripts : routes" :placeholder="addType === 'Javascript' ? '搜索本地脚本' : '搜索路线名称或目录'"
            :aria-label="addType === 'Javascript' ? '选择本地脚本' : '选择本地路线'" />
          <a-button type="primary" :disabled="addType !== 'Shell' && !pickValue" @click="addNode">添加节点</a-button>
        </div>
        <a-alert v-if="catalogError" type="warning" :message="catalogError" show-icon>
          <template #action><a-button size="small" @click="refreshResources">重试</a-button></template>
        </a-alert>
        <div v-if="!nodes.length" class="empty-group">配置组为空，可添加第一个节点。</div>
        <div v-else class="project-layout">
          <!-- 拖放或使用箭头改变执行顺序，序号始终根据当前流程的位置生成。 -->
          <ol ref="projectList" class="node-list" aria-label="配置组执行顺序">
            <li v-for="(node, index) in nodes" :key="node.id" class="node" :data-kind="node.project.type" :class="{ selected: node.id === selectedId, muted: !isEnabled(node.project) }"
              @dragover.prevent @drop.prevent="dropOn(node)">
              <button type="button" class="node-face" draggable="true" :data-node-id="node.id" :title="node.project.name" :aria-pressed="selectedId === node.id" @click="selectProject(node)"
                @dragstart="beginDrag($event, node)" @dragend="draggedId = null">
                <span class="node-order">{{ index + 1 }}</span>
                <!-- 路线目录区分同名文件，列表只摘录命令，属性面板保留完整多行正文。 -->
                <span class="node-caption"><small>{{ typeLabel(node.project.type) }}{{ !isEnabled(node.project) ? ' · 已停用' : (listFirst ? ' · 已启用' : '') }}</small>
                  <strong>{{ projectTitle(node.project) }}</strong>
                  <span v-if="listFirst && node.project.type === 'Pathing'" class="route-folder">{{ node.project.folderName || '根目录' }}</span>
                </span>
              </button>
              <!-- 列表开关直接绑定这一项，即使路线同名也能分别启停。 -->
              <a-switch v-if="listFirst && node.project.type === 'Pathing'" class="route-switch" size="small"
                :aria-label="'启停地图追踪 ' + routeKey(node.project)" :checked="isEnabled(node.project)"
                @change="setEnabled(node.project, $event)" />
              <div class="node-tools">
                <button title="上移节点" aria-label="上移节点" :disabled="index === 0" @click="move(index, index - 1)">↑</button>
                <button title="下移节点" aria-label="下移节点" :disabled="index === nodes.length - 1" @click="move(index, index + 1)">↓</button>
              </div>
            </li>
          </ol>
          <!-- 节点属性面板始终绑定稳定节点标识，拖动同名脚本不会串用参数。 -->
          <section v-if="active" :key="active.id" class="inspector" aria-label="节点属性">
            <!-- 单栏屏幕从项目详情返回原列表位置，切换视图保留同一份草稿。 -->
            <button v-if="listFirst" type="button" class="back-to-projects" @click="backToList()"><LeftOutlined /> 返回项目清单</button>
            <div class="inspector-heading"><h3 ref="inspectorTitle" tabindex="-1">{{ listFirst ? projectTitle(active.project) : typeLabel(active.project.type) }}</h3>
              <div class="inspector-actions">
                <a-button v-if="!listFirst && ['Javascript', 'Pathing'].includes(active.project.type)" size="small" type="link" @click="editSource">编辑源文件</a-button>
                <a-button size="small" danger type="text" @click="removeNode(active)">{{ listFirst ? '从配置组移除' : '移除节点' }}</a-button>
              </div></div>
            <label v-if="active.project.type === 'Shell'" class="field">Shell 命令
              <a-textarea v-model:value="active.project.name" :auto-size="{ minRows: 3, maxRows: 10 }" spellcheck="false" />
            </label>
            <template v-else-if="active.project.type === 'Javascript'">
              <label class="field">脚本目录
                <a-select :value="active.project.folderName" :options="scripts" show-search option-filter-prop="label" @change="replaceResource" />
              </label>
              <label class="field">节点名称<a-input v-model:value="active.project.name" /></label>
            </template>
            <label v-else-if="active.project.type === 'Pathing'" class="field">地图追踪路线
              <a-select :value="routeKey(active.project)" :options="routes" show-search option-filter-prop="label" @change="replaceResource" />
            </label>
            <p v-else class="identity">{{ active.project.name }}</p>
            <div class="common-fields">
              <label class="field">启用节点<a-switch :checked="isEnabled(active.project)" @change="setEnabled(active.project, $event)" /></label>
              <label class="field">执行次数<a-input-number v-model:value="active.project.runNum" :precision="0" :min="1" /></label>
              <label class="field">执行周期
                <a-auto-complete v-model:value="active.project.schedule" :options="scheduleOptions" placeholder="选择周期或输入 Cron" />
              </label>
            </div>
            <template v-if="active.project.type === 'Javascript'">
              <label class="toggle-field">允许脚本通知<a-switch :checked="active.project.allowJsNotification !== false" @change="active.project.allowJsNotification = $event" /></label>
              <FlowScriptParameters :project="active.project" :labels="labels[active.project.folderName]" :resource-version="resourceVersion" @change="setParameter" />
            </template>
          </section>
        </div>
      </template>
    </div>
    <template #footer>
      <!-- 删除整个配置组与从组里移除节点分开操作，写入失败时保留草稿。 -->
      <div class="editor-footer">
        <a-button v-if="!listFirst" danger :disabled="!revision || busy || loading" @click="deleteGroup">删除配置组</a-button>
        <span class="save-mark" role="status">{{ dirty ? '有未保存的修改' : '' }}</span>
        <a-button :disabled="busy" @click="close">关闭</a-button>
        <a-button type="primary" :loading="busy" :disabled="!dirty || !revision || loading || conflict" @click="save">保存配置组</a-button>
      </div>
    </template>
  </a-drawer>
  <!-- 创建配置组成功后在同一页面打开子流程，并通知外层更新绑定。 -->
  <a-modal :open="creating" title="新建配置组" wrap-class-name="bgi-flow-overlay" ok-text="创建" cancel-text="取消" :confirm-loading="busy"
    :closable="!busy" :mask-closable="!busy" @cancel="!busy && (creating = false)" @ok="confirmCreate">
    <label class="field">配置组名称<a-input v-model:value="newName" autofocus :disabled="busy" @press-enter="confirmCreate" /></label>
    <p v-if="createError" role="alert">{{ createError }}</p>
  </a-modal>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { FolderOpenOutlined, LeftOutlined, PartitionOutlined } from '@ant-design/icons-vue'
import './flow-overlays.css' // 抽屉与创建弹窗共用配置组工作台色板。
import { apiMethods } from '@/utils/api'
import GroupSettingsEditor from '@/components/list-groups/GroupSettingsEditor.vue'
import { buildGroupConfigPatch, createGroupConfigDraft, validateGroupConfigPatch } from '@/components/list-groups/groupSettingsSchema.mjs'
import FlowScriptParameters from './FlowScriptParameters.vue'
import { buildProjectSequence, createGroupProject, declaredDefaults, hasProjectChanges, validateProjectSequence } from './flowGroupProjects.mjs'

// 文件快照与界面草稿分开保存；画布编号不写入 BetterGI 配置。
const emit = defineEmits(['changed', 'resources'])
const props = defineProps({
  reservedNames: { type: Array, default: () => [] },
  // 普通页先展示组内清单；画布仍直接选中首个节点并开放源文件管理。
  listFirst: { type: Boolean, default: false }
})
const visible = ref(false), creating = ref(false), loading = ref(false), busy = ref(false)
const name = ref(''), revision = ref(''), tab = ref('flow')
const nodes = ref([]), originals = ref([]), originalConfig = ref({}), config = ref({})
const labels = ref({}), configErrors = ref({}), selectedId = ref(null), draggedId = ref(null)
const projectList = ref(null), inspectorTitle = ref(null)
const loadError = ref(''), writeError = ref(''), conflict = ref(false), reloadSuggested = ref(false)
const newName = ref(''), createError = ref(''), addType = ref('Javascript'), pickValue = ref()
const scripts = ref([]), routes = ref([]), catalogError = ref(''), catalogBusy = ref(false), resourceVersion = ref(0)
let nextId = 0, readGeneration = 0, catalogGeneration = 0
const active = computed(() => nodes.value.find(node => node.id === selectedId.value))
const sequence = computed(() => buildProjectSequence(nodes.value, originals.value))
const projectsChanged = computed(() => hasProjectChanges(sequence.value, originals.value))
const configPatch = computed(() => buildGroupConfigPatch(originalConfig.value, config.value))
const dirty = computed(() => visible.value && !!revision.value && (projectsChanged.value || Object.keys(configPatch.value).length > 0))
const errorText = (error, fallback) => error?.msg || error?.error || error?.message || fallback
const typeLabel = type => ({ Javascript: 'JS 脚本', Pathing: '地图追踪', Shell: 'Shell 命令', KeyMouse: '键鼠脚本' }[type] || type || '项目')
const routeKey = project => [project.folderName, project.name].filter(Boolean).join('/').replaceAll('\\', '/')
// BetterGI 仅执行状态完全匹配 Enabled 的项目，缺失或未知状态显示为停用。
const isEnabled = project => project.status === 'Enabled'
// 多行 Shell 在列表和确认框中只显示首行摘要，编辑时始终使用原始命令。
function projectTitle(project) {
  if (project.type !== 'Shell') return project.name || project.folderName || '未命名项目'
  const command = String(project.name || '').trim()
  const firstLine = command.split(/\r?\n/, 1)[0]
  if (!firstLine) return '未填写命令'
  const summary = firstLine.slice(0, 64)
  return command.length > summary.length ? summary + '…' : summary
}
const scheduleOptions = Object.entries({ Daily: '每日', EveryTwoDays: '间隔两天', Monday: '每周一', Tuesday: '每周二',
  Wednesday: '每周三', Thursday: '每周四', Friday: '每周五', Saturday: '每周六', Sunday: '每周日' }).map(([value, label]) => ({ value, label }))

// 离开抽屉、重新读取或切换到另一组时都保护尚未保存的修改。
function confirmAction(title, content, okText) {
  return new Promise(resolve => Modal.confirm({
    title, content, okText, cancelText: '取消', okType: 'danger',
    onOk: () => resolve(true), onCancel: () => resolve(false)
  }))
}
async function canLeave() {
  if (busy.value) return false
  return !dirty.value || await confirmAction('放弃配置组修改？', '当前配置组有未保存的节点或设置修改。', '放弃修改')
}
async function close() {
  if (!(await canLeave())) return
  visible.value = false
  ++readGeneration
}
async function reload() {
  if (await canLeave()) await readGroup()
}
async function open(groupName) {
  if (!groupName || !(await canLeave())) return
  name.value = groupName
  visible.value = true
  tab.value = 'flow'
  addType.value = 'Javascript'
  pickValue.value = undefined
  refreshResources()
  await readGroup()
}

// 只有最新一次打开操作可接收响应，失败时禁止从空草稿写回磁盘。
async function readGroup() {
  const current = ++readGeneration
  loading.value = true
  revision.value = ''
  loadError.value = writeError.value = ''
  try {
    const result = await apiMethods.getGroupDetail(name.value)
    if (current !== readGeneration) return
    if (result?.status !== 'success' || !result.revision || !Array.isArray(result.projects)) throw new Error(errorText(result, '配置组内容无效'))
    originals.value = result.projects
    nodes.value = result.projects.map((project, sourceIndex) => ({ id: ++nextId, sourceIndex, project: JSON.parse(JSON.stringify(project)) }))
    originalConfig.value = createGroupConfigDraft(result.config)
    config.value = createGroupConfigDraft(result.config)
    labels.value = result.settingsLabels || {}
    revision.value = result.revision
    configErrors.value = {}
    conflict.value = false
    reloadSuggested.value = false
    selectedId.value = props.listFirst ? null : (nodes.value[0]?.id ?? null)
  } catch (error) {
    if (current === readGeneration) loadError.value = errorText(error, '配置组读取失败')
  } finally {
    if (current === readGeneration) loading.value = false
  }
}

// 资源库编辑后重新读取可选项，保留配置组里暂时找不到的引用。
async function refreshResources() {
  if (!visible.value) return
  const current = ++catalogGeneration
  resourceVersion.value++
  catalogBusy.value = true
  catalogError.value = ''
  const [js, pathing] = await Promise.allSettled([apiMethods.getLocalJsScripts(), apiMethods.getLocalPathingFiles()])
  if (current !== catalogGeneration) return
  if (js.status === 'fulfilled') scripts.value = (js.value?.data || []).map(item => ({
    value: item.Name, title: item.ChineseName || item.Name, label: item.ChineseName && item.ChineseName !== item.Name ? item.ChineseName + '（' + item.Name + '）' : item.Name
  }))
  if (pathing.status === 'fulfilled') routes.value = (pathing.value?.data || []).map(item => ({
    ...item, value: routeKey(item), label: routeKey(item)
  }))
  if (js.status === 'rejected' || pathing.status === 'rejected') catalogError.value = '部分本地资源读取失败。'
  catalogBusy.value = false
}
function selectedResource(type, key) {
  return (type === 'Javascript' ? scripts.value : routes.value).find(item => item.value === key)
}
// 详情与清单各自有可聚焦入口，手机切回时回到刚编辑的项目。
async function selectProject(node) {
  selectedId.value = node.id
  if (props.listFirst) {
    await nextTick()
    inspectorTitle.value?.focus()
  }
}
async function backToList(focusId = selectedId.value) {
  selectedId.value = null
  await nextTick()
  projectList.value?.querySelector(`[data-node-id="${focusId}"]`)?.focus()
}
function addNode() {
  const resource = selectedResource(addType.value, pickValue.value)
  if (addType.value !== 'Shell' && !resource) return
  const node = { id: ++nextId, sourceIndex: null, project: createGroupProject(addType.value, resource) }
  nodes.value.push(node)
  selectProject(node)
  pickValue.value = undefined
}
function replaceResource(key) {
  const node = active.value
  const old = node.project
  const resource = selectedResource(old.type, key)
  if (!resource) return
  if (old.type === 'Pathing') {
    Object.assign(old, { name: resource.name, folderName: resource.folderName })
    return
  }
  // 更换脚本资源时保留节点其他字段，服务端在目录变化时清理旧参数和旧脚本授权。
  old.folderName = resource.value
  old.name = resource.title
  const original = originals.value[node.sourceIndex]
  old.jsScriptSettingsObject = original?.folderName === key
    ? JSON.parse(JSON.stringify(original.jsScriptSettingsObject || {})) : {}
}
// 从当前节点进入确切的文件，资源编辑完成后继续处理尚未保存的组草稿。
function editSource() {
  const project = active.value.project
  emit('resources', project.type === 'Javascript'
    ? { kind: 'js', key: project.folderName } : { kind: 'pathing', key: routeKey(project) })
}
// 开关仅改动当前配置组内这一条引用，保存时由差异补丁提交。
function setEnabled(project, value) { project.status = value ? 'Enabled' : 'Disabled' }
function setParameter(key, value) {
  const project = active.value.project
  project.jsScriptSettingsObject = { ...project.jsScriptSettingsObject, [key]: value }
}

// 节点删除、键盘按钮和拖放都只修改当前草稿，提交前可以取消整次编辑。
async function removeNode(node) {
  if (!node) return
  if (props.listFirst && !await confirmAction('从配置组移除「' + projectTitle(node.project) + '」？',
    '保存配置组后，此项目将从「' + name.value + '」的执行清单移除。本地资源文件会保留。', '从配置组移除')) return
  const index = nodes.value.findIndex(item => item.id === node.id)
  if (index < 0) return
  nodes.value.splice(index, 1)
  const neighborId = (nodes.value[index] || nodes.value[index - 1])?.id ?? null
  if (props.listFirst) await backToList(neighborId)
  else selectedId.value = neighborId
}
function move(from, to) {
  if (from === to || from < 0 || to < 0 || from >= nodes.value.length || to >= nodes.value.length) return
  const [node] = nodes.value.splice(from, 1)
  nodes.value.splice(to, 0, node)
}
function beginDrag(event, node) {
  draggedId.value = node.id
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('text/plain', String(node.id))
}
function dropOn(node) {
  move(nodes.value.findIndex(item => item.id === draggedId.value), nodes.value.indexOf(node))
  draggedId.value = null
}

// 新绑定的脚本采用清单默认值，同一脚本在同一次保存中只读取一次参数定义。
async function sequenceWithDefaults() {
  const current = buildProjectSequence(nodes.value, originals.value)
  const fresh = current.filter(step => step.changes.folderName && (
    step.changes.type === 'Javascript' || originals.value[step.sourceIndex]?.type === 'Javascript'
  ))
  const folders = [...new Set(fresh.map(step => step.changes.folderName))]
  const schemas = new Map(await Promise.all(folders.map(async folder => {
    try {
      const result = await apiMethods.getFlowScriptParameters(folder)
      return [folder, declaredDefaults(Array.isArray(result?.data) ? result.data : [])]
    } catch {
      // 未提供可读取表单的第三方脚本也能加入编排，仍提交手工配置的参数。
      return [folder, {}]
    }
  })))
  for (const { changes } of fresh) {
    const settings = { ...schemas.get(changes.folderName), ...changes.jsScriptSettingsObject }
    if (Object.keys(settings).length) changes.jsScriptSettingsObject = settings
  }
  return current
}

// 先校验两个编辑区域，再将节点增量和设置放入同一版本校验请求。
async function save() {
  if (!dirty.value || busy.value || conflict.value) return
  const invalid = validateProjectSequence(nodes.value, sequence.value)
  configErrors.value = validateGroupConfigPatch(originalConfig.value, config.value)
  if (invalid) {
    tab.value = 'flow'
    selectProject(invalid.node)
    writeError.value = invalid.message
    return
  }
  if (Object.keys(configErrors.value).length) {
    tab.value = 'settings'
    writeError.value = '请检查标红的配置组设置。'
    return
  }
  busy.value = true
  writeError.value = ''
  try {
    const result = await apiMethods.saveGroupFlow({
      groupName: name.value, revision: revision.value, config: configPatch.value,
      ...(projectsChanged.value ? { projectSequence: await sequenceWithDefaults() } : {})
    })
    if (result?.status !== 'success') throw new Error(errorText(result, '配置组保存失败'))
    message.success('配置组已保存')
    emit('changed', { type: 'saved', name: name.value })
    await readGroup()
  } catch (error) {
    writeError.value = errorText(error, '配置组保存失败')
    conflict.value = error?.statusCode === 409
  } finally {
    busy.value = false
  }
}

// 配置组创建立即生成原生文件，引用与一条龙自身的草稿由父画布维护。
async function create() {
  if (!(await canLeave())) return
  visible.value = false
  ++readGeneration
  newName.value = createError.value = ''
  creating.value = true
}
async function confirmCreate() {
  const groupName = newName.value.trim()
  if (busy.value) return
  if (!groupName) { createError.value = '请输入配置组名称。'; return }
  if (props.reservedNames.includes(groupName)) {
    createError.value = '此名称已用于 BetterGI 内置任务，请换一个配置组名称。'
    return
  }
  busy.value = true
  createError.value = ''
  try {
    const result = await apiMethods.createScriptGroup(groupName)
    if (result?.status !== 'success') throw new Error(errorText(result, '配置组创建失败'))
    creating.value = false
    emit('changed', { type: 'created', name: groupName })
    busy.value = false
    await open(groupName)
  } catch (error) {
    createError.value = errorText(error, '配置组创建失败')
  } finally {
    busy.value = false
  }
}
async function deleteGroup() {
  if (busy.value || !revision.value || !await confirmAction('删除配置组「' + name.value + '」？', '将删除这份配置组文件。脚本和路线资源会保留。', '删除配置组')) return
  busy.value = true
  writeError.value = ''
  try {
    const result = await apiMethods.deleteGroupFlow(name.value, revision.value)
    if (result?.status !== 'success') throw new Error(errorText(result, '配置组删除失败'))
    visible.value = false
    emit('changed', { type: 'deleted', name: name.value })
    message.success('配置组已删除')
  } catch (error) {
    writeError.value = errorText(error, '配置组删除失败')
    // 引用占用和并发修改均可能返回冲突，只开放重载入口，仍允许调整其他字段。
    reloadSuggested.value = error?.statusCode === 409
  } finally {
    busy.value = false
  }
}
// 移动端刷新页面或关闭浏览器时也保护当前配置组草稿。
function beforeUnload(event) {
  if (!dirty.value) return
  event.preventDefault()
  event.returnValue = ''
}
onMounted(() => window.addEventListener('beforeunload', beforeUnload))
onBeforeUnmount(() => {
  ++readGeneration
  ++catalogGeneration
  window.removeEventListener('beforeunload', beforeUnload)
})
// 通知页面在刷新和关闭浏览器前保护未提交的组内修改。
defineExpose({ open, create, canLeave, refreshResources, hasUnsavedChanges: dirty })
</script>

<style scoped>
/* 标签、节点选择器和保存栏沿用配置组工作台的粉色状态、白色卡片和纤细边框。 */
.group-scope { margin: 5px 0 0; color: var(--flow-muted); font-size: 12px; font-weight: 400; line-height: 1.5; }
.group-editor { display: grid; gap: 14px; color: var(--flow-ink); min-width: 0; }
.view-bar, .palette, .editor-footer, .view-choices, .inspector-heading, .inspector-actions, .toggle-field { display: flex; align-items: center; gap: 8px; }
.view-bar, .inspector-heading, .toggle-field { justify-content: space-between; }
.view-bar { flex-wrap: wrap; }
.view-choices { padding: 3px; border: 1px solid var(--flow-line); border-radius: 11px; background: white; gap: 3px; }
.view-choices button { border: 0; border-radius: 8px; padding: 5px 10px; background: transparent; color: var(--flow-muted); font: inherit; cursor: pointer; }
.view-choices button[aria-pressed="true"] { color: var(--flow-accent); background: var(--flow-soft); font-weight: 650; }
.view-choices span { font-size: 12px; font-variant-numeric: tabular-nums; }
.palette { flex-wrap: wrap; padding: 10px 12px; border: 1px solid var(--flow-line); border-radius: 12px; background: white; }
.type-choice { display: flex; align-items: center; gap: 8px; color: var(--flow-muted); font-size: 13px; }
.type-choice select { min-height: 32px; padding: 0 5px; border: 1px solid var(--flow-line); border-radius: 8px; color: var(--flow-ink); background: white; }
.picker { flex: 1 1 160px; min-width: 0; }
.load-state, .empty-group { padding: 42px 12px; text-align: center; color: var(--flow-muted); }
.empty-group { border: 1px dashed #dfc1d0; border-radius: 12px; background: white; }

/* 不同资源类型使用稳定的色标，选中态始终以品牌色边框标记。 */
.project-layout { display: grid; grid-template-columns: minmax(188px, .8fr) minmax(280px, 1.3fr); gap: 16px; align-items: start; }
/* 普通页默认完整展示执行清单，桌面选中项目后再划出右侧属性区。 */
.list-first:not(.editing-project) .project-layout { grid-template-columns: minmax(0, 1fr); }
.list-first .node-face { cursor: pointer; }
.back-to-projects { display: none; }
.route-folder { min-width: 0; overflow-wrap: anywhere; color: var(--flow-muted); font-size: 12px; }
.route-switch { flex: none; margin-inline: 3px 8px; }
.node-list { display: grid; gap: 12px; min-width: 0; margin: 0; padding: 2px; list-style: none; }
.node { --node-bg: #f2eaf7; --node-fg: #755389; position: relative; display: flex; align-items: center; min-width: 0; border: 1px solid var(--flow-line); border-radius: 12px; background: white; }
.node[data-kind="Pathing"] { --node-bg: #e6f5ee; --node-fg: #337861; }
.node[data-kind="Shell"] { --node-bg: #fff1e4; --node-fg: #915724; }
.node:not(:last-child)::after { content: ''; position: absolute; top: 100%; left: 25px; height: 14px; width: 2px; background: #dfc6d2; }
.node:hover { border-color: #d8afc3; }
.node.selected { border-color: var(--flow-pink); box-shadow: inset 3px 0 var(--flow-pink), 0 2px 8px #a62b6612; }
.node.muted { border-style: dashed; }
.node.muted .node-caption { color: var(--flow-muted); }
.node-face { flex: 1; display: flex; align-items: center; gap: 9px; min-width: 0; padding: 11px 8px 11px 10px; border: 0; border-radius: 12px; background: transparent; color: inherit; font: inherit; text-align: left; cursor: grab; }
.node-face:active { cursor: grabbing; }
.node-order { display: grid; place-items: center; flex: none; width: 30px; height: 30px; color: var(--node-fg); background: var(--node-bg); border-radius: 9px; font-size: 13px; font-weight: 650; font-variant-numeric: tabular-nums; }
.node-caption { display: grid; gap: 2px; min-width: 0; }
.node-caption strong { overflow: hidden; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow-wrap: anywhere; font-size: 14px; line-height: 1.42; font-weight: 600; }
.node-caption small { color: var(--flow-muted); font-size: 11px; }
.node-tools { display: grid; gap: 2px; padding: 3px 6px 3px 0; }
.node-tools button { width: 28px; min-height: 22px; border: 0; border-radius: 5px; background: #f7f3f5; color: #725763; cursor: pointer; }
.node-tools button:not(:disabled):hover { color: var(--flow-accent); background: var(--flow-soft); }
.node-tools button:disabled { opacity: .38; cursor: default; }

/* 属性编辑区与脚本参数之间按内容分段，长路径和长命令不会撑宽抽屉。 */
.inspector { display: grid; gap: 12px; min-width: 0; padding: 15px; border: 1px solid var(--flow-line); border-radius: 14px; background: white; box-shadow: 0 3px 10px #4c243008; }
.inspector-heading { flex-wrap: wrap; padding-bottom: 9px; border-bottom: 1px solid var(--flow-line); }
.inspector-heading h3 { margin: 0; overflow-wrap: anywhere; font-size: 16px; font-weight: 650; color: var(--flow-ink); }
.inspector-actions { gap: 2px; flex-wrap: wrap; }
.identity { margin: 0; overflow-wrap: anywhere; }
.common-fields { display: grid; grid-template-columns: repeat(auto-fit,minmax(90px,1fr)); align-items: start; gap: 10px; }
.field { display: grid; align-content: start; gap: 5px; min-width: 0; }
.field, .toggle-field, .type-choice { color: #67535e; font-size: 13px; }
.field :deep(.ant-switch) { justify-self: start; }
.field :deep(.ant-input-number), .field :deep(.ant-select) { min-width: 0; width: 100%; }
.toggle-field { padding-top: 9px; border-top: 1px solid var(--flow-line); }
.save-mark { flex: 1; color: #916323; font-size: 12px; }
.save-mark:not(:empty)::before { content: ''; display: inline-block; width: 6px; height: 6px; margin-right: 5px; border-radius: 50%; background: #bf883b; vertical-align: middle; }
@media (max-width: 640px) {
  .project-layout { grid-template-columns: minmax(0,1fr); gap: 12px; }
  .node-list { max-height: 34vh; overflow-y: auto; scrollbar-gutter: stable; }
  /* 手机上普通页一次只展示清单或单项详情，长路线和参数均使用抽屉自身的滚动区。 */
  .list-first .node-list { max-height: none; overflow: visible; }
  .list-first.editing-project .node-list, .list-first.editing-project .palette { display: none; }
  .back-to-projects { display: inline-flex; align-items: center; gap: 5px; justify-self: start; min-height: 36px; padding: 0 6px; border: 0; border-radius: 6px; background: var(--flow-soft); color: var(--flow-accent); font: inherit; cursor: pointer; }
  .inspector { padding: 12px; }
  .palette { display: grid; grid-template-columns: minmax(0,1fr) auto; padding: 8px; }
  .palette .picker { grid-column: 1 / -1; grid-row: 2; }
  .palette :deep(.ant-btn-primary) { grid-column: 2; grid-row: 1; }
  .node-tools button { min-height: 27px; width: 30px; }
  .editor-footer { flex-wrap: wrap; gap: 6px; }
  .save-mark:not(:empty) { flex-basis: 100%; order: 1; }
}
@media (max-width: 370px) {
  .editor-footer :deep(.ant-btn) { padding-inline: 10px; }
}
</style>

<style>
/* 组内节点与属性面板使用望月玻璃层次，原生选择器采用冷蓝字段色。 */
html[data-theme="dark"] .bgi-flow-overlay :is(.view-choices, .palette, .empty-group, .group-editor .node, .group-editor .inspector) {
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  color: var(--abgi-text, #e3e9f6);
  box-shadow:var(--abgi-shadow);backdrop-filter:blur(12px)}
html[data-theme="dark"] .bgi-flow-overlay .type-choice select {
  background: var(--abgi-field, rgba(15, 22, 40, 0.75));
  border-color: var(--abgi-field-border, #3a4f7e);
  color: var(--abgi-text, #e3e9f6);
}
html[data-theme="dark"] .bgi-flow-overlay :is(.field, .toggle-field, .type-choice, .inspector-heading h3) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .bgi-flow-overlay :is(.group-editor .node, .group-editor .node[data-kind]) {
  --node-bg:var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  --node-fg: var(--abgi-text, #e3e9f6);
}
html[data-theme="dark"] .bgi-flow-overlay .group-editor .node:not(:last-child)::after { background:var(--abgi-border, rgba(160, 185, 235, 0.22)); }
html[data-theme="dark"] .bgi-flow-overlay .group-editor .node:hover { border-color:var(--abgi-accent, #1668dc); }
html[data-theme="dark"] .bgi-flow-overlay .group-editor .node.selected {
  background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22));
  border-color: var(--abgi-accent, #1668dc);
  box-shadow: inset 3px 0 var(--abgi-accent, #1668dc);
}
html[data-theme="dark"] .bgi-flow-overlay .node-tools button { background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .bgi-flow-overlay .node-tools button:not(:disabled):hover { background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)); color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .bgi-flow-overlay .save-mark { color:var(--abgi-accent-text, #7fb2ff); }
html[data-theme="dark"] .bgi-flow-overlay .save-mark:not(:empty)::before { background:var(--abgi-accent, #1668dc); }
</style>
