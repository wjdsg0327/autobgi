<template>
  <section class="studio" :class="{ 'library-expanded': libraryExpanded }" aria-label="一条龙流程设计器">
    <!-- 节点库支持点击追加与拖到执行顺序中的任一插入位置。 -->
    <aside class="library pane" aria-label="节点库">
      <header class="pane-heading">
        <h2><AppstoreOutlined /> 节点库</h2>
        <!-- 展开后由整页容纳全部结果，不再限制侧栏高度；关闭后保留搜索。 -->
        <button type="button" class="expand-library" :aria-expanded="libraryExpanded" @click="libraryExpanded = !libraryExpanded">
          <component :is="libraryExpanded ? FullscreenExitOutlined : FullscreenOutlined" />
          {{ libraryExpanded ? '返回画布' : '展开节点库' }}
        </button>
      </header>
      <div class="library-tabs" aria-label="节点类型">
        <button v-for="tab in tabs" :key="tab.key" type="button" :aria-pressed="kind === tab.key" @click="switchCategory(tab.key)">
          {{ tab.label }} <span>{{ tab.key === 'group' ? groups.length : builtins.length }}</span>
        </button>
      </div>
      <a-input v-model:value="search" allow-clear placeholder="搜索节点" aria-label="搜索节点">
        <template #prefix><SearchOutlined /></template>
      </a-input>
      <span v-if="search.trim()" class="result-count" role="status">找到 {{ candidates.length }} 个{{ kind === 'group' ? '配置组' : '任务' }}</span>
      <div ref="libraryList" class="library-items" tabindex="0" aria-label="可用节点列表">
        <div v-for="name in candidates" :key="name" class="library-item">
          <button type="button" class="add-entry" :draggable="canInsert(name)" :disabled="!canInsert(name)"
                  :title="canInsert(name) ? '添加 ' + name : '与内置任务同名，可编辑此配置组'"
                  @dragstart="beginDrag($event, { name })" @dragend="endDrag" @click="insert(name)">
            <component :is="kind === 'task' ? ThunderboltOutlined : FolderOutlined" />
            <span class="entry-name">{{ name }}</span><PlusOutlined v-if="canInsert(name)" class="plus" />
          </button>
          <button v-if="kind === 'group'" type="button" class="edit-entry" :aria-label="'编辑配置组 ' + name" title="编辑配置组" @click="groupEditor.open(name)"><EditOutlined /></button>
        </div>
        <p v-if="!candidates.length" class="hint">{{ search ? '没有匹配的节点' : '暂无可用节点' }}</p>
      </div>
      <div class="library-actions">
        <a-button block @click="groupEditor.create()"><FolderAddOutlined /> 新建配置组</a-button>
        <a-button block @click="openResources()"><CodeOutlined /> 脚本与路线文件</a-button>
      </div>
    </aside>

    <!-- 中间画布按 BetterGI 实际执行顺序排列，连线上的加号也是拖放目标。 -->
    <section v-show="!libraryExpanded" class="stage" aria-label="流程画布">
      <header class="stage-bar">
        <h2><ApartmentOutlined /> 执行流程</h2>
        <span class="stage-count">{{ tasks.length }} 个节点</span>
        <span class="enabled-count">{{ enabledCount }} 个启用</span>
        <span v-if="dirty" class="dirty" role="status">待保存</span>
      </header>
      <div ref="canvasScroll" class="stage-scroll">
        <div class="sequence">
          <span class="terminal"><PlayCircleOutlined /> 开始</span>
          <template v-for="position in tasks.length + 1" :key="tasks[position - 1]?.id || 'end-slot'">
            <div class="connector" :class="{ targeted: dragOver === position - 1, dragging: !!dragged }"
                 @dragover.prevent="dragOver = position - 1" @drop.prevent.stop="dropAt(position - 1)">
              <button type="button" :aria-label="'在第 ' + position + ' 位插入节点'" @click="openInsert(position - 1)"><PlusOutlined /></button>
            </div>
            <button v-if="position <= tasks.length" type="button" class="flow-node"
                    :class="nodeClasses(tasks[position - 1])" :aria-pressed="selectedId === tasks[position - 1].id"
                    draggable="true" @dragstart="beginDrag($event, { id: tasks[position - 1].id })" @dragend="endDrag"
                    @dragover.prevent="dragOver = position - 1" @drop.prevent="dropAt(position - 1)"
                    @click="selectedId = tasks[position - 1].id" @dblclick="openNode(tasks[position - 1])">
              <span class="node-icon"><component :is="isBuiltin(tasks[position - 1].name) ? ThunderboltOutlined : FolderOutlined" /></span>
              <span class="node-label"><small>{{ String(position).padStart(2, '0') }} · {{ isBuiltin(tasks[position - 1].name) ? '内置任务' : '配置组' }}</small><strong>{{ tasks[position - 1].name }}</strong></span>
              <!-- 配置组的项目数量放在组名和拖动手柄之间，重复引用同一组时共享统计。 -->
              <span v-if="!isBuiltin(tasks[position - 1].name)" class="node-counts">
                <template v-if="nodeCounts[position - 1]">
                  <strong>共 {{ nodeCounts[position - 1].scriptCount + nodeCounts[position - 1].routeCount }} 项</strong>
                  <span>脚本 {{ nodeCounts[position - 1].scriptCount }} · 路线 {{ nodeCounts[position - 1].routeCount }}</span>
                </template>
                <span v-else>{{ groupCounts === null ? '统计中…' : '统计不可用' }}</span>
              </span>
              <FlagOutlined v-if="nextTaskId === tasks[position - 1].id" title="从此执行" />
              <span v-if="!tasks[position - 1].enabled" class="state-label">停用</span>
              <HolderOutlined class="handle" />
            </button>
          </template>
          <span class="terminal"><CheckCircleOutlined /> 结束</span>
          <p v-if="!tasks.length" class="empty-hint">点击连线上的加号，插入第一个节点。</p>
        </div>
      </div>
    </section>

    <!-- 检查器按节点类型提供编辑入口，移除操作只影响本条流程的草稿。 -->
    <aside v-show="!libraryExpanded" class="inspector pane" aria-label="节点属性">
      <h2><ControlOutlined /> 节点属性</h2>
      <template v-if="selected">
        <!-- 检查器的颜色和位置与画布中选中的节点一致。 -->
        <div class="selection-card" :class="{ group: !isBuiltin(selected.name) }">
          <span class="node-icon"><component :is="isBuiltin(selected.name) ? ThunderboltOutlined : FolderOutlined" /></span>
          <div><span class="type-label">第 {{ selectedIndex + 1 }} 步 · {{ isBuiltin(selected.name) ? '内置任务' : '配置组' }}</span><h3>{{ selected.name }}</h3></div>
        </div>
        <div class="property"><label for="flow-enable">启用节点</label><a-switch id="flow-enable" :checked="selected.enabled" @change="setEnabled" /></div>
        <div class="property"><label for="flow-start">从此执行</label><a-switch id="flow-start" :checked="selected.id === nextTaskId" :disabled="!selected.enabled" @change="setStart" /></div>
        <label class="field-label" for="flow-source">绑定{{ isBuiltin(selected.name) ? '任务' : '配置组' }}</label>
        <a-select id="flow-source" show-search :value="selected.name" :options="bindingOptions" @change="name => patchSelected({ name })" />
        <a-button type="primary" block @click="openNode(selected)"><EditOutlined /> {{ isBuiltin(selected.name) ? '打开任务设置' : '编辑配置组与子项' }}</a-button>
        <p v-if="!isBuiltin(selected.name)" class="hint">配置组文件由引用它的流程共用。</p>
        <div class="order-actions">
          <a-button :disabled="selectedIndex === 0" @click="moveSelected(-1)"><ArrowUpOutlined /> 上移</a-button>
          <a-button :disabled="selectedIndex === tasks.length - 1" @click="moveSelected(1)"><ArrowDownOutlined /> 下移</a-button>
        </div>
        <a-button block @click="duplicate"><CopyOutlined /> 复制节点</a-button>
        <a-popconfirm title="从当前一条龙移除此节点？" ok-text="移除" cancel-text="取消" @confirm="removeSelected">
          <a-button block danger><DeleteOutlined /> 移除节点</a-button>
        </a-popconfirm>
      </template>
      <p v-else class="hint">选择画布中的节点，编辑绑定、启用状态和执行顺序。</p>
      <a-button type="link" class="settings-link" @click="$emit('settings', '')"><SettingOutlined /> 一条龙设置</a-button>
    </aside>

    <!-- 在指定连接线上插入，手机和键盘用户也能精确选择位置。 -->
    <a-modal v-model:open="insertOpen" title="插入节点" ok-text="插入" cancel-text="取消" :ok-button-props="{ disabled: !insertName }" @ok="confirmInsert">
      <a-select v-model:value="insertName" class="insert-select" show-search option-filter-prop="label" placeholder="选择内置任务或配置组" :options="allOptions" />
    </a-modal>
    <FlowGroupEditor ref="groupEditor" :reserved-names="builtins" @changed="groupChanged" @resources="openResources" />
    <FlowResourceLibrary ref="resourceLibrary" v-model:open="resourcesOpen" :target="resourceTarget" @changed="groupEditor?.refreshResources()" />
  </section>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { ApartmentOutlined, AppstoreOutlined, ArrowDownOutlined, ArrowUpOutlined, CheckCircleOutlined, CodeOutlined, ControlOutlined, CopyOutlined, DeleteOutlined, EditOutlined, FlagOutlined, FolderAddOutlined, FolderOutlined, FullscreenExitOutlined, FullscreenOutlined, HolderOutlined, PlayCircleOutlined, PlusOutlined, SearchOutlined, SettingOutlined, ThunderboltOutlined } from '@ant-design/icons-vue'
import { makeTask } from '@/views/bgiConfig.helpers.mjs'
import FlowGroupEditor from './FlowGroupEditor.vue'
import FlowResourceLibrary from '@/components/dragon-flow/FlowResourceLibrary.vue'

// 主页面持有唯一的原生草稿，画布只将修改后的执行队列和起始标记交回主页面。
const props = defineProps({
  tasks: { type: Array, required: true },
  nextTaskId: { type: String, default: '' },
  builtins: { type: Array, required: true },
  groups: { type: Array, required: true },
  // 计数随选项一次返回；读取失败的配置组没有对应条目。
  groupCounts: { type: Object, default: null },
  dirty: Boolean
})
const emit = defineEmits(['update:tasks', 'update:nextTaskId', 'settings', 'groupsChanged'])
const groupEditor = ref(null)
const resourceLibrary = ref(null)
const resourcesOpen = ref(false)
const resourceTarget = ref(null)
const selectedId = ref('')
const selectedIndex = computed(() => props.tasks.findIndex(item => item.id === selectedId.value))
const selected = computed(() => props.tasks[selectedIndex.value])
const enabledCount = computed(() => props.tasks.filter(item => item.enabled).length)
const canvasScroll = ref(null)
const search = ref('')
const kind = ref('group')
const libraryList = ref(null)
const libraryExpanded = ref(false)
const tabs = [{ key: 'task', label: '内置任务' }, { key: 'group', label: '配置组' }]
const insertOpen = ref(false)
const insertPosition = ref(0)
const insertName = ref(null)
const dragged = ref(null)
const dragOver = ref(null)

// BGI 以名称区分内置任务与配置组，重名时与原生解析保持相同优先级。
const isBuiltin = name => props.builtins.includes(name)
const groupNames = computed(() => props.groups.filter(name => !isBuiltin(name)))
// 所有配置组文件都可管理；原生命名冲突仅限制绑定，不隐藏文件本身。
const canInsert = name => kind.value === 'task' || !isBuiltin(name)
const candidates = computed(() => {
  const names = kind.value === 'task' ? props.builtins : props.groups
  const query = search.value.trim().toLowerCase()
  return names.filter(name => name.toLowerCase().includes(query))
})

// 分类切换清除上一类的筛选词，结果变化后从列表第一项开始浏览。
function switchCategory(value) {
  if (kind.value === value) return
  kind.value = value
  search.value = ''
}
watch([search, kind, libraryExpanded], () => {
  if (libraryList.value) libraryList.value.scrollTop = 0
}, { flush: 'post' })
const allOptions = computed(() => [
  ...props.builtins.map(name => ({ value: name, label: name + ' · 内置任务' })),
  ...groupNames.value.map(name => ({ value: name, label: name + ' · 配置组' }))
])
const bindingOptions = computed(() => (isBuiltin(selected.value?.name) ? props.builtins : groupNames.value).map(value => ({ value })))
const nodeClasses = task => ({ group: !isBuiltin(task.name), disabled: !task.enabled, selected: task.id === selectedId.value })

// 旧流程可能使用不同的路径分隔符或大小写，按 Windows 文件路径匹配组内计数。
const groupPathKey = name => name.replaceAll('\\', '/').toLowerCase()
const nodeCounts = computed(() => {
  const counts = new Map(Object.entries(props.groupCounts || {}).map(([name, value]) => [groupPathKey(name), value]))
  return props.tasks.map(task => counts.get(groupPathKey(task.name)))
})

// 初次载入、删除或切换配置时保证检查器始终指向存在的节点。
watch(() => props.tasks, list => {
  if (!list.some(item => item.id === selectedId.value)) selectedId.value = list[0]?.id || ''
}, { immediate: true })

// 点击节点库追加，使用连线加号或拖放时则插入到指定位置。
function insert(name, position = props.tasks.length, enabled = true) {
  libraryExpanded.value = false
  const task = makeTask(name, enabled)
  const list = props.tasks.slice()
  list.splice(position, 0, task)
  selectedId.value = task.id
  emit('update:tasks', list)
  nextTick(() => canvasScroll.value?.querySelector('.flow-node.selected')?.scrollIntoView({ block: 'nearest' }))
}
function openInsert(position) {
  insertPosition.value = position
  insertName.value = null
  insertOpen.value = true
}
function confirmInsert() {
  if (!insertName.value) return
  insert(insertName.value, insertPosition.value)
  insertOpen.value = false
}

// 拖动内部节点按两个节点之间的间隙计算位置，跨过自己时扣除被移出的那个位置。
function beginDrag(event, item) {
  dragged.value = item
  event.dataTransfer.effectAllowed = item.id ? 'move' : 'copy'
  event.dataTransfer.setData('text/plain', item.id || item.name)
}
function endDrag() {
  dragged.value = null
  dragOver.value = null
}
function dropAt(position) {
  const item = dragged.value
  endDrag()
  if (!item) return
  if (!item.id) return insert(item.name, position)
  const from = props.tasks.findIndex(task => task.id === item.id)
  if (from < 0) return
  reorder(from, position > from ? position - 1 : position)
}
function reorder(from, to) {
  if (from === to || to < 0 || to >= props.tasks.length) return
  const list = props.tasks.slice()
  const [task] = list.splice(from, 1)
  list.splice(to, 0, task)
  selectedId.value = task.id
  emit('update:tasks', list)
}
const moveSelected = offset => reorder(selectedIndex.value, selectedIndex.value + offset)

// 节点采用独立 ID，使重复引用同一配置组时仍可分别开关、复制和移除。
function patchSelected(patch) {
  emit('update:tasks', props.tasks.map(task => task.id === selectedId.value ? { ...task, ...patch } : task))
}
function setStart(value) {
  emit('update:nextTaskId', value ? selectedId.value : '')
}
function setEnabled(enabled) {
  if (!enabled && props.nextTaskId === selectedId.value) setStart(false)
  patchSelected({ enabled })
}
function duplicate() {
  if (selected.value) insert(selected.value.name, selectedIndex.value + 1, selected.value.enabled)
}
function removeSelected() {
  if (props.nextTaskId === selectedId.value) setStart(false)
  const index = selectedIndex.value
  const list = props.tasks.filter(task => task.id !== selectedId.value)
  selectedId.value = list[Math.min(index, list.length - 1)]?.id || ''
  emit('update:tasks', list)
}

// 原生任务在共享设置面板里编辑，配置组在同一画布上打开子流程编辑器。
function openResources(target = null) {
  resourceTarget.value = target
  resourcesOpen.value = true
}
function openNode(task) {
  if (isBuiltin(task.name)) emit('settings', task.name)
  else groupEditor.value.open(task.name)
}
function groupChanged({ type, name }) {
  emit('groupsChanged')
  if (type === 'created') insert(name, selected.value ? selectedIndex.value + 1 : props.tasks.length)
  if (type === 'deleted') {
    if (props.tasks.some(task => task.name === name && task.id === props.nextTaskId)) setStart(false)
    emit('update:tasks', props.tasks.filter(task => task.name !== name))
  }
}

// 页面导航时也询问正在编辑的配置组是否放弃草稿。
defineExpose({
  hasUnsavedChanges: computed(() => groupEditor.value?.hasUnsavedChanges || resourceLibrary.value?.hasUnsavedChanges),
  async canLeave() {
    if (resourceLibrary.value && !(await resourceLibrary.value.canLeave())) return false
    return groupEditor.value?.canLeave() ?? true
  }
})
</script>

<style scoped src="./dragon-flow.css"></style>

<style>
/* 画布中的组件库控件由工作台根类限定，暗色规则不会扩散到其他页面。 */
html[data-theme="dark"] .studio :is(.ant-input, .ant-input-affix-wrapper, .ant-select-selector) {
  background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important;
  border-color: var(--abgi-field-border, #3a4f7e) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}
html[data-theme="dark"] .studio :is(.ant-select-selection-item, .ant-select-selection-placeholder, .ant-input-prefix, .ant-input-clear-icon) { color:var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .studio .ant-btn:not(.ant-btn-link):not(.ant-btn-text) {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  box-shadow: none;
}
html[data-theme="dark"] .studio .ant-btn:not(.ant-btn-dangerous) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .studio .ant-btn:not(:disabled):hover { background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)); border-color: var(--abgi-accent, #1668dc); }
html[data-theme="dark"] .studio .ant-btn:disabled { color:var(--abgi-text-muted, #6f81a8); background:var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); }
html[data-theme="dark"] .studio .ant-switch-checked { background: var(--abgi-accent, #1668dc); }
/* 主操作和链接使用冷蓝强调，输入提示保持较低亮度。 */
html[data-theme="dark"] .studio .ant-btn-primary:not(:disabled):not(.ant-btn-dangerous){background:var(--abgi-accent, #1668dc);border-color:var(--abgi-accent, #1668dc);color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .studio :is(.ant-btn-link,.ant-btn-text):not(.ant-btn-dangerous){color:var(--abgi-accent-text, #7fb2ff)}
html[data-theme="dark"] .studio .ant-select-selection-placeholder,
html[data-theme="dark"] .studio .ant-input::placeholder{color:var(--abgi-text-muted, #6f81a8)}
</style>
