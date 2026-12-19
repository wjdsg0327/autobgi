<template>
  <section class="automation-editor" :class="{ 'inspector-open': inspectorOpen }">
    <!-- 节点操作集中到一行，菜单关闭时整行下方都是可拖拽的画布。 -->
    <div class="canvas-toolbar" role="group" aria-label="画布工具">
      <a-dropdown :trigger="['click']" :disabled="locked">
        <a-button :disabled="locked"><PlusOutlined /> 添加节点</a-button>
        <template #overlay>
          <a-menu @click="addNode($event.key)">
            <a-menu-item v-for="item in paletteItems" :key="item.kind"
              :disabled="['start', 'end'].includes(item.kind) && graph.nodes.some(node => node.kind === item.kind)">
              {{ item.label }}
            </a-menu-item>
          </a-menu>
        </template>
      </a-dropdown>
      <a-button :disabled="!canEditSelection" @click="copySelected"><CopyOutlined /> 复制节点</a-button>
      <a-button danger :disabled="!canEditSelection" @click="deleteSelected"><DeleteOutlined /> 删除节点</a-button>
      <!-- 历史记录覆盖节点、连线和布局，悬停时提示将要撤销或重做的操作。 -->
      <a-button aria-label="撤销" :title="`撤销${undoEntry?.label || ''}（Ctrl+Z）`" :disabled="locked || !undoEntry" @click="restoreEdit(-1)"><UndoOutlined /> 撤销</a-button>
      <a-button aria-label="重做" :title="`重做${redoEntry?.label || ''}（Ctrl+Y）`" :disabled="locked || !redoEntry" @click="restoreEdit(1)"><RedoOutlined /> 重做</a-button>
      <!-- 调整视野不修改节点坐标，只有主动整理布局才改变流程图。 -->
      <a-button class="view-tool" :disabled="!graph.nodes.length" @click="fitCanvas"><ExpandOutlined /> 适应画布</a-button>
      <a-button :disabled="locked || !graph.nodes.length" @click="autoLayout"><ApartmentOutlined /> 自动布局</a-button>
      <a-button class="inspector-toggle" :aria-expanded="inspectorOpen" :disabled="!selectedNode"
        @click="inspectorOpen = !inspectorOpen"><SlidersOutlined /> {{ inspectorOpen ? '收起属性' : '节点属性' }}</a-button>
    </div>

    <div class="automation-canvas-wrap" @keydown="handleCanvasKey">
      <VueFlow
        :nodes="nodesProxy"
        :edges="edgesProxy"
        class="automation-canvas"
        :min-zoom="0.24"
        :max-zoom="2"
        connection-line-type="bezier"
        :nodes-connectable="!locked"
        :nodes-draggable="!locked"
        :delete-key-code="null"
        @nodes-change="commitPositions"
        @connect="connectNodes"
        @node-click="selectNode"
        @edge-double-click="removeEdge"
      >
        <template #node-automationGraph="{ data, id, selected }">
          <article class="flow-node" :class="[`flow-${data.kind}`, data.traceClass, { selected: selected || (inspectorOpen && selectedId === id) }]">
            <!-- 仅在拖线时校验新增连接；全图装载与保存后回显需要接收已存在的连线。 -->
            <Handle v-if="data.kind !== 'start'" type="target" :is-valid-connection="canConnect" :position="Position.Top" aria-label="节点入口连接点" />
            <!-- 类型图标与左侧色线对应，名称和参数摘要在卡片内完整换行。 -->
            <div class="flow-node-title">
              <span class="node-icon" aria-hidden="true">
                <PlayCircleOutlined v-if="data.kind === 'start'" /><BranchesOutlined v-else-if="data.kind === 'condition'" />
                <ThunderboltOutlined v-else-if="data.kind === 'action'" /><FlagOutlined v-else />
                <!-- 在原图标上标记经过状态，长名称也不因预览而重新换行。 -->
                <span v-if="data.traceClass === 'trace-hit'" class="trace-check">✓</span>
              </span>
              <strong>{{ data.label }}</strong>
              <small>{{ data.summary }}</small>
            </div>
            <div v-if="data.kind === 'condition'" class="flow-handles">
              <span class="handle-caption true-caption" :class="{ 'exit-hit': data.tracedExits?.has('true') }">满足</span>
              <span class="handle-caption false-caption" :class="{ 'exit-hit': data.tracedExits?.has('false') }">不满足</span>
            </div>
            <Handle v-if="data.kind === 'condition'" id="true" class="true-handle" :class="{ 'exit-hit': data.tracedExits?.has('true') }" type="source" :is-valid-connection="canConnect" :position="Position.Bottom" aria-label="满足分支连接点" />
            <Handle v-if="data.kind === 'condition'" id="false" class="false-handle" :class="{ 'exit-hit': data.tracedExits?.has('false') }" type="source" :is-valid-connection="canConnect" :position="Position.Bottom" aria-label="不满足分支连接点" />
            <template v-else-if="data.kind === 'action'">
              <div class="flow-handles action-handles"><span class="handle-caption action-caption" :class="{ 'exit-hit': data.tracedExits?.has('default') }">执行后</span></div>
              <Handle id="default" class="action-handle" :class="{ 'exit-hit': data.tracedExits?.has('default') }" type="source" :is-valid-connection="canConnect" :position="Position.Bottom" aria-label="执行后连接点" />
            </template>
            <Handle v-else-if="data.kind !== 'end'" id="default" class="default-handle" :class="{ 'exit-hit': data.tracedExits?.has('default') }" type="source" :is-valid-connection="canConnect" :position="Position.Bottom" aria-label="默认分支连接点" />
          </article>
        </template>
        <Background pattern-color="#dbe4ee" :gap="22" :size="1" />
        <Controls position="bottom-left" :show-fit-view="false" :show-interactive="!locked" />
        <MiniMap position="bottom-right" pannable zoomable :node-color="routeTrace ? traceMapColor : undefined" />
      </VueFlow>
      <div v-if="!graph.nodes.length" class="canvas-hint">点击“添加节点”开始设计流程</div>
    </div>

    <!-- 点击节点时打开属性栏，收起后立即把这部分宽度还给画布。 -->
    <aside v-if="inspectorOpen" class="automation-inspector" aria-label="节点属性" @focusin="startFieldEdit" @focusout="endFieldEdit">
      <a-empty v-if="!selectedNode" description="选择节点编辑属性" />
      <template v-else>
        <div class="inspector-heading"><strong>{{ selectedNode.label || '节点属性' }}</strong><a-button type="text" aria-label="关闭节点属性" @click="inspectorOpen = false"><CloseOutlined /></a-button></div>
        <!-- 执行期间保持属性可查看，统一禁用写入控件及已打开的下拉菜单。 -->
        <a-config-provider :component-disabled="locked">
        <label class="field"><span>节点名称</span><a-input v-model:value="selectedNode.label" @change="markChanged" /></label>

        <template v-if="selectedNode.kind === 'condition' && selectedNode.conditionGroup">
          <label class="field"><span>条件组合</span><a-select v-model:value="selectedNode.conditionGroup.logic" :options="logicOptions" @change="markChanged" /></label>
          <div v-for="(item, index) in selectedNode.conditionGroup.items" :key="item.id || index" class="group-condition">
            <div class="group-condition-head"><strong>条件 {{ index + 1 }}</strong><a-button type="link" danger size="small" @click="removeGroupCondition(index)">删除</a-button></div>
            <a-select :value="item.type" :options="conditionTypeOptions" @change="setConditionType(item, $event)" />
            <!-- 条件组的每一项独立选择数据来源和材料。 -->
            <InventoryConditionFields v-if="isQuantity(item.type)" :condition="item" :catalog="catalog"
              :comparison-options="comparisonOptions" :disabled="locked" @change="markChanged" />
            <template v-else-if="item.type === 'weekday'">
              <a-select :value="item.weekdays?.[0]" :options="weekdayOptions" placeholder="指定星期" @change="setWeekday(item, $event)" />
            </template>
            <!-- 狗粮批发条件固定读取当天记录，不需要账号、材料或比较符参数。 -->
            <template v-else-if="item.type === 'dog_food_b_line_today'">
              <span class="condition-static">读取当天狗粮批发记录，线路为 B 时满足</span>
            </template>
            <template v-else>
              <a-input v-model:value="item.config" placeholder="一条龙配置" @change="markChanged" />
              <a-input v-model:value="item.group" placeholder="配置组" @change="markChanged" />
              <a-switch v-model:checked="item.expectedEnabled" checked-children="应开启" un-checked-children="应关闭" @change="markChanged" />
            </template>
          </div>
          <a-button block size="small" @click="addGroupCondition">添加组条件</a-button>
        </template>
        <template v-else-if="selectedNode.kind === 'condition'">
          <label class="field"><span>条件类型</span><a-select :value="selectedNode.condition.type" :options="conditionTypeOptions" @change="setConditionType(selectedNode.condition, $event)" /></label>
          <!-- 单条件和条件组共用同一套库存搜索与数量显示。 -->
          <InventoryConditionFields v-if="isQuantity(selectedNode.condition.type)" :condition="selectedNode.condition"
            :catalog="catalog" :comparison-options="comparisonOptions" :disabled="locked" @change="markChanged" />
          <template v-else-if="selectedNode.condition.type === 'weekday'">
            <a-select :value="selectedNode.condition.weekdays?.[0]" :options="weekdayOptions" placeholder="指定星期" @change="setWeekday(selectedNode.condition, $event)" />
          </template>
          <!-- 狗粮批发条件固定判断今天是否为 B 线，不展示无关的配置组字段。 -->
          <template v-else-if="selectedNode.condition.type === 'dog_food_b_line_today'">
            <span class="condition-static">读取当天狗粮批发记录，线路为 B 时满足</span>
          </template>
          <template v-else>
            <a-select v-model:value="selectedNode.condition.config" :options="configOptions" show-search allow-clear placeholder="一条龙配置" @change="markChanged" />
            <a-select v-model:value="selectedNode.condition.group" :options="groupOptions(selectedNode.condition.config)" show-search allow-clear placeholder="配置组" @change="markChanged" />
            <a-switch v-model:checked="selectedNode.condition.expectedEnabled" checked-children="应开启" un-checked-children="应关闭" @change="markChanged" />
          </template>
        </template>

        <!-- 行为参数逐行排列，空的配置组多选框也能占满属性栏。 -->
        <div v-else-if="selectedNode.kind === 'action'" class="action-fields">
          <label class="field"><span>行为类型</span>
            <a-select v-model:value="selectedNode.action.type" :options="actionTypeOptions"
              popup-class-name="automation-action-popup" @change="markChanged" />
          </label>
          <a-select v-if="selectedNode.action.type === 'start_one_long'" v-model:value="selectedNode.action.target"
            :options="oneLongOptions" popup-class-name="automation-action-popup" show-search allow-clear placeholder="一条龙配置" @change="markChanged" />
          <a-select v-else-if="selectedNode.action.type === 'start_groups'" v-model:value="selectedNode.action.groups"
            mode="multiple" :options="groups" popup-class-name="automation-action-popup" show-search allow-clear placeholder="配置组" @change="markChanged" />
          <!-- 只选择本地已安装脚本，清空选择后由执行器在运行时确定全部更新目标。 -->
          <div v-else-if="selectedNode.action.type === 'update_scripts'" class="field">
            <div class="script-field-heading">
              <label for="automation-update-scripts">更新目标（可多选）</label>
              <a-button type="link" size="small" :loading="scriptsLoading" @click="loadLocalScripts">刷新脚本</a-button>
            </div>
            <a-select id="automation-update-scripts" v-model:value="selectedNode.action.scriptNames"
              aria-label="更新目标脚本" mode="multiple" :options="scriptOptions" :loading="scriptsLoading"
              popup-class-name="automation-action-popup" :virtual="false" show-search allow-clear option-filter-prop="label"
              placeholder="留空更新全部已安装脚本" not-found-content="没有匹配的本地脚本" @change="markChanged" />
            <span v-if="scriptsError" role="alert" class="script-field-error">{{ scriptsError }}</span>
          </div>
          <!-- 凯瑟琳工坊动作按目标类型选择脚本或队列，保存稳定 ID 便于目录刷新后继续执行。 -->
          <div v-else-if="selectedNode.action.type === 'run_workshop'" class="field workshop-field">
            <span>工坊目标</span>
            <a-radio-group v-model:value="selectedNode.action.workshopTargetType" size="small" @change="changeWorkshopTargetType">
              <a-radio-button value="script">脚本</a-radio-button>
              <a-radio-button value="queue">队列</a-radio-button>
            </a-radio-group>
            <a-select v-if="selectedNode.action.workshopTargetType === 'queue'"
              v-model:value="selectedNode.action.workshopTargetId" :options="workshopQueueOptions"
              popup-class-name="automation-action-popup" show-search allow-clear option-filter-prop="label"
              placeholder="搜索并选择凯瑟琳工坊队列" not-found-content="没有匹配的工坊队列" @change="markChanged" />
            <a-select v-else v-model:value="selectedNode.action.workshopTargetId" :options="workshopScriptOptions"
              popup-class-name="automation-action-popup" show-search allow-clear option-filter-prop="label"
              placeholder="搜索并选择凯瑟琳工坊脚本" not-found-content="没有匹配的工坊脚本" @change="markChanged" />
            <span v-if="!workshopScriptOptions.length && !workshopQueueOptions.length" class="field-help">暂无可用的凯瑟琳工坊脚本或队列</span>
          </div>
          <template v-else-if="selectedNode.action.type === 'set_group_enabled'">
            <a-select v-model:value="selectedNode.action.config" :options="configOptions"
              popup-class-name="automation-action-popup" show-search allow-clear placeholder="一条龙配置" @change="markChanged" />
            <a-select v-model:value="selectedNode.action.group" :options="groupOptions(selectedNode.action.config)"
              popup-class-name="automation-action-popup" show-search allow-clear placeholder="配置组" @change="markChanged" />
            <a-switch v-model:checked="selectedNode.action.enabled" checked-children="开启" un-checked-children="关闭" @change="markChanged" />
          </template>
          <template v-else-if="selectedNode.action.type === 'set_all_groups_enabled'">
            <a-select v-model:value="selectedNode.action.config" :options="configOptions"
              popup-class-name="automation-action-popup" show-search allow-clear placeholder="一条龙配置" @change="markChanged" />
            <a-switch v-model:checked="selectedNode.action.enabled" checked-children="开启" un-checked-children="关闭" @change="markChanged" />
          </template>
          <template v-else-if="selectedNode.action.type === 'set_collection_folder_enabled'">
            <a-select v-model:value="selectedNode.action.folder" :options="folderOptions"
              popup-class-name="automation-action-popup" show-search allow-clear placeholder="采集文件夹" @change="markChanged" />
            <a-switch v-model:checked="selectedNode.action.enabled" checked-children="开启" un-checked-children="关闭" @change="markChanged" />
          </template>
          <template v-else>
            <a-select v-model:value="selectedNode.action.channel" :options="noticeChannels"
              popup-class-name="automation-action-popup" @change="markChanged" />
            <a-textarea v-model:value="selectedNode.action.message" :rows="3" placeholder="通知内容" @change="markChanged" />
          </template>
        </div>
        </a-config-provider>
      </template>
    </aside>
  </section>
</template>

<script setup>
import { computed, nextTick, onMounted, onBeforeUnmount, ref, watch } from 'vue'
import { VueFlow, Handle, MarkerType, Position, useVueFlow } from '@vue-flow/core'
import { Background } from '@vue-flow/background'
import { Controls } from '@vue-flow/controls'
import { MiniMap } from '@vue-flow/minimap'
import { ApartmentOutlined, BranchesOutlined, CloseOutlined, CopyOutlined, DeleteOutlined, ExpandOutlined, FlagOutlined, PlayCircleOutlined, PlusOutlined, RedoOutlined, SlidersOutlined, ThunderboltOutlined, UndoOutlined } from '@ant-design/icons-vue'
import { Modal } from 'ant-design-vue'
import { apiMethods } from '@/utils/api'
import dagre from '@dagrejs/dagre'
import InventoryConditionFields from './InventoryConditionFields.vue'
import { useGraphHistory } from './useGraphHistory'
// 编辑器独立加载画布、缩放工具及小地图样式，直接打开此页面也能操作。
import '@vue-flow/core/dist/style.css'
import '@vue-flow/core/dist/theme-default.css'
import '@vue-flow/controls/dist/style.css'
import '@vue-flow/minimap/dist/style.css'

const props = defineProps({
  rule: { type: Object, required: true }, catalog: { type: Object, default: () => ({}) },
  locked: { type: Boolean, default: false }, previewRoute: { type: Object, default: null }
})
const emit = defineEmits(['dirty', 'select'])
const { fitView, findNode, getViewport, setViewport } = useVueFlow()
const selectedId = ref('')
const paletteItems = [{ kind: 'start', label: '开始节点' }, { kind: 'condition', label: '条件节点' }, { kind: 'conditionGroup', label: '条件组（且/或）' }, { kind: 'action', label: '行为节点' }, { kind: 'end', label: '结束节点' }]
const conditionTypeOptions = [{ value: 'weekday', label: '星期' }, { value: 'bag_scan_quantity', label: '背包扫描数量' }, { value: 'teyvat_notebook_quantity', label: '提瓦特记事本数量' }, { value: 'genshin_bag_quantity', label: '原神背包数量' }, { value: 'group_enabled', label: '配置组状态' }, { value: 'dog_food_b_line_today', label: '狗粮批发今天是否跑 B 线' }]
const actionTypeOptions = [{ value: 'start_one_long', label: '启动一条龙' }, { value: 'start_groups', label: '启动配置组' }, { value: 'update_scripts', label: '更新脚本' }, { value: 'run_workshop', label: '执行凯瑟琳工坊脚本或队列' }, { value: 'set_group_enabled', label: '修改配置组状态' }, { value: 'set_all_groups_enabled', label: '修改全部配置组' }, { value: 'set_collection_folder_enabled', label: '采集路线批量启停' }, { value: 'send_notice', label: '发送通知' }]
const comparisonOptions = [{ value: 'gt', label: '大于' }, { value: 'gte', label: '大于等于' }, { value: 'lt', label: '小于' }, { value: 'lte', label: '小于等于' }, { value: 'eq', label: '等于' }, { value: 'neq', label: '不等于' }]
const logicOptions = [{ value: 'all', label: '全部满足（且）' }, { value: 'any', label: '任一满足（或）' }]
// 星期值统一使用 1 到 7，星期日使用 7，与后端领域模型保持一致。
const weekdayOptions = [{ label: '一', value: 1 }, { label: '二', value: 2 }, { label: '三', value: 3 }, { label: '四', value: 4 }, { label: '五', value: 5 }, { label: '六', value: 6 }, { label: '日', value: 7 }]
const graph = computed(() => props.rule.graph || { version: 1, entry: '', nodes: [], edges: [] })
const { undoEntry, redoEntry, record, step } = useGraphHistory(() => graph.value)
const selectedNode = computed(() => graph.value.nodes.find(node => node.id === selectedId.value))
// 首次进入和切换规则时优先展示全宽画布；节点属性可以随选随开。
const inspectorOpen = ref(false)
const canEditSelection = computed(() => !props.locked && selectedNode.value && !['start', 'end'].includes(selectedNode.value.kind))
// 切换规则或刷新规则后自动选中入口节点，避免检查器继续引用上一条规则的节点 ID。
watch(() => props.rule.graph, () => { if (!selectedNode.value) selectedId.value = graph.value.entry || graph.value.nodes[0]?.id || '' }, { deep: true, immediate: true })
const isQuantity = type => ['bag_scan_quantity', 'teyvat_notebook_quantity', 'genshin_bag_quantity'].includes(type)
// 用户切换数据源后要重新指定身份和材料，比较符和阈值仍沿用自己的设置。
const setConditionType = (condition, type) => {
  if (condition.type === type) return
  if (isQuantity(condition.type) || isQuantity(type)) {
    Object.assign(condition, { account: '', recordId: '', uid: '', region: '', material: '' })
  }
  condition.type = type
  markChanged()
}
// 切换工坊目标类型时清空旧资源 ID，防止脚本 ID 被误当成队列 ID 执行。
const changeWorkshopTargetType = () => {
  if (!selectedNode.value?.action) return
  selectedNode.value.action.workshopTargetId = ''
  markChanged()
}
const option = (value, label = value) => ({ value, label })
const configOptions = computed(() => (props.catalog.oneDragonConfigs || []).map(item => option(item.name, item.name)))
const oneLongOptions = computed(() => (props.catalog.oneLongs || []).map(value => option(value)))
const groups = computed(() => (props.catalog.groups || []).map(value => option(value)))
const folderOptions = computed(() => (props.catalog.collectionFolders || []).map(value => option(value, value === '.' ? '采集根目录' : value)))
const noticeChannels = computed(() => (props.catalog.noticeChannels || ['current']).map(value => option(value)))
const groupOptions = config => ((props.catalog.oneDragonGroups || {})[config] || []).map(item => option(item.name, item.name))
// 工坊目录统一转为可搜索的字符串选项，兼容服务端返回对象或旧版字符串。
const workshopOption = (item, kind) => {
  if (item && typeof item === 'object') {
    const value = item.id ?? item.value ?? item.name
    const name = item.name || item.label || `${kind === 'queue' ? '队列' : '脚本'} #${value}`
    return option(String(value), kind === 'queue' && item.scriptCount != null ? `${name}（${item.scriptCount} 个脚本）` : name)
  }
  return option(String(item), String(item))
}
const workshopScriptOptions = computed(() => (props.catalog.workshopScripts || []).map(item => workshopOption(item, 'script')))
const workshopQueueOptions = computed(() => (props.catalog.workshopQueues || []).map(item => workshopOption(item, 'queue')))
// 只在编辑脚本更新节点时读取本地清单，搜索中文名或文件夹名都能命中同一条候选。
const localScripts = ref([])
const scriptsLoading = ref(false)
const scriptsError = ref('')
async function loadLocalScripts() {
  if (scriptsLoading.value) return
  scriptsLoading.value = true
  scriptsError.value = ''
  try {
    const response = await apiMethods.getLocalJsScripts()
    if (!Array.isArray(response?.data)) throw new Error('本地脚本清单格式无效')
    localScripts.value = response.data.map(({ Name, ChineseName }) =>
      option(Name, ChineseName && ChineseName !== Name ? `${ChineseName}（${Name}）` : Name))
  } catch (error) {
    localScripts.value = []
    scriptsError.value = error?.message || error?.error || '读取本地脚本失败，请刷新重试'
  } finally {
    scriptsLoading.value = false
  }
}
watch(() => inspectorOpen.value && selectedNode.value?.action?.type === 'update_scripts', open => {
  if (open) loadLocalScripts()
})
// 保留已选的目录名，清单为空、加载失败或脚本已卸载时，也不会把指定更新变成全部更新。
const scriptOptions = computed(() => {
  const options = [...localScripts.value]
  const installed = new Set(options.map(item => item.value))
  for (const name of selectedNode.value?.action?.scriptNames || []) {
    if (!installed.has(name)) {
      const label = scriptsLoading.value || scriptsError.value ? name : `${name}（本地未找到）`
      options.push(option(name, label))
    }
  }
  return options
})
// 将内部连接分支名称转换成画布上的中文标签，行为节点统一使用默认后继。
const branchLabel = branch => ({ true: '满足', false: '不满足' }[branch])
// 让条件分支使用稳定颜色，行为节点执行后的单一路径统一使用蓝色。
const branchColor = branch => ({ true: '#16a34a', false: '#dc2626' }[branch] || '#2563eb')
// 兼容历史规则中的成功、失败行为边，展示时都落到行为节点唯一的执行后句柄。
const nodeById = computed(() => new Map(graph.value.nodes.map(node => [node.id, node])))
const displayBranch = edge => {
  const source = nodeById.value.get(edge.source)
  const branch = String(edge.branch || 'default').toLowerCase()
  if (source?.kind === 'action' && branch !== 'default') return 'default'
  return edge.branch || 'default'
}
// 只依据本次预览返回的连线 ID 标记出口；真假分支可以通向同一节点。
const routeTrace = computed(() => {
  if (!props.previewRoute) return null
  const edges = new Set(props.previewRoute.edgeIds)
  const exits = new Map()
  for (const edge of graph.value.edges) {
    if (!edges.has(edge.id)) continue
    if (!exits.has(edge.source)) exits.set(edge.source, new Set())
    exits.get(edge.source).add(displayBranch(edge))
  }
  return { nodes: new Set(props.previewRoute.nodeIds), edges, exits }
})
const traceColor = '#0f766e'
const traceMapColor = node => routeTrace.value?.nodes.has(node.id) ? traceColor : '#cbd5e1'

// 坐标使用独立副本；预览颜色、读屏名称和出口都是显示状态，不会写入规则。
const nodesProxy = computed(() => graph.value.nodes.map(node => {
  const label = node.label || node.id
  const trace = routeTrace.value
  const hit = trace?.nodes.has(node.id)
  return {
    id: node.id, type: 'automationGraph', position: { ...(node.position || { x: 120, y: 120 }) },
    ariaLabel: trace ? `${label}，${hit ? '预览经过' : '本次未经过'}` : label,
    data: {
      kind: node.kind, label, summary: nodeSummary(node),
      traceClass: trace ? (hit ? 'trace-hit' : 'trace-miss') : '', tracedExits: trace?.exits.get(node.id)
    }
  }
}))
const commitPositions = changes => {
  if (props.locked) return
  let moved = false
  for (const change of changes) {
    if (change.type !== 'position' || change.dragging) continue
    const node = graph.value.nodes.find(item => item.id === change.id)
    // 松手事件只携带节点 ID，键盘移动事件则直接携带最终位置。
    const position = change.position || findNode(change.id)?.position
    if (node && position && (node.position?.x !== position.x || node.position?.y !== position.y)) {
      node.position = { x: position.x, y: position.y }
      moved = true
    }
  }
  if (moved) recordEdit('移动节点')
}
// 命中的连线以粗实线覆盖浅色虚线，重叠的汇合处仍能看清实际走向。
const edgesProxy = computed(() => {
  const trace = routeTrace.value
  const edges = graph.value.edges.map(edge => {
    const branch = displayBranch(edge)
    const label = branchLabel(branch)
    const hit = trace?.edges.has(edge.id)
    const color = trace ? (hit ? traceColor : '#a1acb6') : branchColor(branch)
    const source = nodeById.value.get(edge.source)?.label || edge.source
    const target = nodeById.value.get(edge.target)?.label || edge.target
    return {
      ...edge, type: 'bezier', sourceHandle: branch, label,
      ariaLabel: [source + ' 到 ' + target, label, trace && (hit ? '预览命中' : '本次未经过')].filter(Boolean).join('，'),
      class: trace ? (hit ? 'trace-edge-hit' : 'trace-edge-miss') : '',
      style: { stroke: color, strokeWidth: trace ? (hit ? 4.5 : 2) : 3.5, strokeDasharray: trace && !hit ? '6 5' : 'none' },
      markerEnd: trace ? { type: MarkerType.ArrowClosed, color } : MarkerType.ArrowClosed
    }
  })
  if (trace) edges.sort((a, b) => Number(trace.edges.has(a.id)) - Number(trace.edges.has(b.id)))
  return edges
})

// 卡片使用与属性栏一致的中文名称，展示条件和操作目标；通知正文仍在属性栏编辑。
const nodeSummary = node => {
  if (node.kind === 'start') return '流程入口'
  if (node.kind === 'end') return '流程结束'
  if (node.conditionGroup) return `${node.conditionGroup.logic === 'any' ? '任一满足' : '全部满足'} · ${node.conditionGroup.items?.length || 0} 项条件`
  if (node.condition) {
    const item = node.condition
    const typeLabel = conditionTypeOptions.find(option => option.value === item.type)?.label || '条件'
    if (item.type === 'weekday') {
      const day = weekdayOptions.find(option => option.value === item.weekdays?.[0])
      return day ? `当前星期等于星期${day.label}` : typeLabel
    }
    if (item.type === 'dog_food_b_line_today') return '今日狗粮批发线路为 B'
    if (item.type === 'group_enabled') return item.group ? `${item.group} · ${item.expectedEnabled ? '已开启' : '已关闭'}` : typeLabel
    const operator = comparisonOptions.find(option => option.value === item.operator)
    return item.material && operator ? `${typeLabel} · ${item.material} ${operator.label} ${item.value}` : typeLabel
  }
  const action = node.action || {}
  const typeLabel = actionTypeOptions.find(option => option.value === action.type)?.label || '行为'
  switch (action.type) {
    case 'start_one_long': return action.target ? `启动一条龙 · ${action.target}` : typeLabel
    case 'start_groups': return action.groups?.length ? `${typeLabel} · ${action.groups.length === 1 ? action.groups[0] : action.groups.length + ' 个配置组'}` : typeLabel
    // 指定更新时直接展示全部目标目录，与保存的脚本名一致；卡片按现有样式换行。
    case 'update_scripts':
      return action.scriptNames?.length ? `更新脚本 · ${action.scriptNames.join('、')}` : '更新全部已安装脚本'
    case 'run_workshop': {
      const targetType = action.workshopTargetType === 'queue' ? 'queue' : 'script'
      const options = targetType === 'queue' ? workshopQueueOptions.value : workshopScriptOptions.value
      const target = options.find(item => String(item.value) === String(action.workshopTargetId || ''))
      return target ? `执行工坊${targetType === 'queue' ? '队列' : '脚本'} · ${target.label}` : `执行工坊${targetType === 'queue' ? '队列' : '脚本'} · 目标已删除（#${action.workshopTargetId || '未选择'}）`
    }
    case 'set_group_enabled': return action.group ? `${action.enabled ? '开启' : '关闭'}配置组 · ${action.group}` : typeLabel
    case 'set_all_groups_enabled': return action.config ? `${action.config} · ${action.enabled ? '开启' : '关闭'}全部配置组` : typeLabel
    case 'set_collection_folder_enabled': return action.folder ? `${action.enabled ? '启用' : '禁用'}路线 · ${action.folder === '.' ? '采集根目录' : action.folder}` : typeLabel
    default: return typeLabel
  }
}
// 新建星期条件只保存一个星期值，运行时按当前星期等值判断。
const makeCondition = () => ({ id: newId('condition'), type: 'weekday', material: '', operator: 'eq', value: 0, maxValue: 0, weekdays: [1], account: '', uid: '', region: '', recordId: '', config: '', group: '', expectedEnabled: true })
// 脚本名按目录数组保存，默认空数组对应更新全部。
// 动作模型预置工坊脚本字段，目标为空时由校验阻止保存，避免误执行错误资源。
const makeAction = () => ({ id: '', type: 'send_notice', target: '', config: '', group: '', groups: [], scriptNames: [], workshopTargetType: 'script', workshopTargetId: '', enabled: true, folder: '', channel: 'current', message: '自动化流程已执行' })
const newId = kind => `${kind}-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`
// 首次编辑空流程时创建固定入口和结束节点，后续节点由用户自由连线。
const ensureGraph = () => { let initialized = false; if (!props.rule.graph) { props.rule.graph = { version: 1, entry: '', nodes: [], edges: [] }; initialized = true }; if (!props.rule.graph.nodes.length) { const start = { id: newId('start'), kind: 'start', label: '开始', position: { x: 80, y: 220 } }; const end = { id: newId('end'), kind: 'end', label: '结束', position: { x: 760, y: 220 } }; props.rule.graph.nodes.push(start, end); props.rule.graph.entry = start.id; props.rule.graph.edges.push({ id: newId('edge'), source: start.id, target: end.id, branch: 'default' }); initialized = true }; return initialized }
// 将新节点插入当前节点唯一的后继路径，避免连续添加节点时产生孤立节点。
const insertNodeIntoSinglePath = node => {
  const source = selectedNode.value
  // 仅在动作节点的单一默认后继上插入，开始和条件节点新增节点保持待连接状态，避免分支连接误形成循环。
  if (!source || source.kind !== 'action') return
  const outgoing = props.rule.graph.edges.filter(edge => edge.source === source.id)
  if (outgoing.length > 1) return
  if (outgoing.length === 1) {
    const existing = outgoing[0]
    // 原后续步骤从新条件的“满足”出口继续；“不满足”出口留给用户配置其他路线。
    existing.source = node.id
    existing.branch = node.kind === 'condition' ? 'true' : 'default'
    delete existing.sourceHandle
  }
  // 行为节点的单一路径使用默认句柄，开始节点也沿默认出口继续。
  props.rule.graph.edges.push({ id: newId('edge'), source: source.id, target: node.id, branch: 'default' })
}
// 节点库只限制开始和结束节点各一个，条件与行为节点可以无限添加。
const addNode = kind => {
  if (props.locked) return
  const beforeSelection = selectedId.value
  ensureGraph()
  if (kind === 'start' && props.rule.graph.nodes.some(node => node.kind === 'start')) return
  if (kind === 'end' && props.rule.graph.nodes.some(node => node.kind === 'end')) return
  const nodeKind = kind === 'conditionGroup' ? 'condition' : kind
  // 新节点使用错开的网格落点，避免关闭自动布局后多个新节点完全重叠。
  const nodeIndex = props.rule.graph.nodes.length
  const node = { id: newId(nodeKind), kind: nodeKind, label: kind === 'conditionGroup' ? '条件组（且）' : nodeKind === 'condition' ? '条件' : nodeKind === 'action' ? '行为' : nodeKind === 'start' ? '开始' : '结束', position: { x: 320 + (nodeIndex % 4) * 320, y: 160 + Math.floor(nodeIndex / 4) * 190 } }
  if (kind === 'conditionGroup') node.conditionGroup = { logic: 'all', items: [makeCondition()] }
  else if (nodeKind === 'condition') node.condition = makeCondition()
  if (nodeKind === 'action') node.action = makeAction()
  props.rule.graph.nodes.push(node)
  if (nodeKind === 'condition' || nodeKind === 'action') insertNodeIntoSinglePath(node)
  selectedId.value = node.id
  inspectorOpen.value = true
  recordEdit('添加节点', { beforeSelection, afterSelection: node.id })
  // 新增节点只按当前画布位置落点，布局位置由用户拖拽或主动点击“自动布局”决定。
}
// 复制节点只复制自身参数，不复制原有连线，避免无意产生环路。
const copySelected = () => {
  if (!canEditSelection.value) return
  const source = selectedNode.value
  const copy = JSON.parse(JSON.stringify(source))
  copy.id = newId(source.kind)
  copy.label = `${source.label || '节点'} 副本`
  copy.position = { x: Number(source.position?.x ?? 120) + 44, y: Number(source.position?.y ?? 120) + 44 }
  // 行为与单条件沿用新节点标识，条件组的表单项独立生成标识，避免复制后共用输入框 ID。
  if (copy.action) {
    copy.action.id = copy.id.replace(/^action-/, '')
    copy.action.next = []
  }
  if (copy.condition) copy.condition.id = copy.id.replace(/^condition-/, '')
  for (const item of copy.conditionGroup?.items || []) item.id = newId('condition')
  props.rule.graph.nodes.push(copy)
  selectedId.value = copy.id
  recordEdit('复制节点', { beforeSelection: source.id, afterSelection: copy.id })
}
// 删除节点时把入边重新接到出边，保留前后流程连通并避免删除中间节点后入口断线。
const removeNodeAndReconnect = node => {
  if (props.locked || !graph.value.nodes.includes(node) || ['start', 'end'].includes(node.kind)) return
  const id = node.id
  const incoming = props.rule.graph.edges.filter(edge => edge.target === id)
  const outgoing = props.rule.graph.edges.filter(edge => edge.source === id)
  const bypassEdges = []
  incoming.forEach(entry => {
    outgoing.forEach(exit => {
      if (entry.source === exit.target) return
      const entrySource = props.rule.graph.nodes.find(node => node.id === entry.source)
      const rawBranch = entry.branch || 'default'
      const branch = entrySource?.kind === 'action' ? 'default' : rawBranch
      const duplicate = props.rule.graph.edges.some(edge => edge.source === entry.source && edge.target === exit.target && (edge.branch || 'default') === branch)
        || bypassEdges.some(edge => edge.source === entry.source && edge.target === exit.target && edge.branch === branch)
      if (!duplicate) bypassEdges.push({ id: newId('edge'), source: entry.source, target: exit.target, branch })
    })
  })
  props.rule.graph.nodes = props.rule.graph.nodes.filter(node => node.id !== id)
  props.rule.graph.edges = props.rule.graph.edges.filter(edge => edge.source !== id && edge.target !== id).concat(bypassEdges)
  selectedId.value = incoming[0]?.source || ''
  recordEdit('删除节点', { beforeSelection: node.id, afterSelection: selectedId.value })
}
// 删除有互斥分支的判断会让后继同时运行，先说明影响；普通串行中间节点仍直接接续。
const deleteSelected = () => {
  if (!canEditSelection.value) return
  const node = selectedNode.value
  const outgoing = graph.value.edges.filter(edge => edge.source === node.id)
  const trueTargets = new Set(outgoing.filter(edge => displayBranch(edge) === 'true').map(edge => edge.target))
  const falseTargets = new Set(outgoing.filter(edge => displayBranch(edge) === 'false').map(edge => edge.target))
  const differentRoutes = trueTargets.size !== falseTargets.size || [...trueTargets].some(id => !falseTargets.has(id))
  if (node.kind === 'condition' && trueTargets.size && falseTargets.size && differentRoutes) {
    Modal.confirm({
      title: `删除条件「${node.label || '条件'}」？`,
      content: '删除后，前置节点将直接连接满足和不满足两条路线，原本互斥的后续步骤可能同时执行。',
      okText: '删除并接续', okType: 'danger', cancelText: '取消', onOk: () => removeNodeAndReconnect(node)
    })
  } else {
    removeNodeAndReconnect(node)
  }
}
// 选择画布节点时保留当前视野，同步显示其编辑控件。
const selectNode = ({ node }) => {
  selectedId.value = node.id
  inspectorOpen.value = true
  emit('select', node.id)
}
// 拖线预览与最终写入共用校验。相同出口不能重复连到同一目标，但不同条件分支可以汇合。
const canConnect = ({ source, target, sourceHandle }) => {
  if (props.locked || !source || !target || source === target) return false
  const { nodes, edges } = graph.value
  const from = nodes.find(node => node.id === source)
  const to = nodes.find(node => node.id === target)
  if (!from || !to || from.kind === 'end' || to.kind === 'start') return false
  const branch = sourceHandle || 'default'
  if (from.kind === 'condition' ? !['true', 'false'].includes(branch) : branch !== 'default') return false
  if (edges.some(edge => edge.source === source && edge.target === target && displayBranch(edge) === branch)) return false

  // 目标已经能到达起点时，新增的这条边会闭合成环；只遍历可达节点一次。
  const successors = new Map()
  for (const edge of edges) {
    if (!successors.has(edge.source)) successors.set(edge.source, [])
    successors.get(edge.source).push(edge.target)
  }
  const pending = [target]
  const seen = new Set()
  while (pending.length) {
    const id = pending.pop()
    if (id === source) return false
    if (seen.has(id)) continue
    seen.add(id)
    for (const next of successors.get(id) || []) pending.push(next)
  }
  return true
}
const connectNodes = connection => {
  if (!canConnect(connection)) return
  graph.value.edges.push({ id: newId('edge'), source: connection.source, target: connection.target, branch: connection.sourceHandle || 'default' })
  recordEdit('添加连线')
}
// 双击边删除整条连接，节点本身和其他分支保持不变。
const removeEdge = ({ edge }) => {
  if (props.locked || !edge) return
  props.rule.graph.edges = props.rule.graph.edges.filter(item => item.id !== edge.id)
  recordEdit('删除连线')
}
// 键盘删除走与按钮一致的接续规则；文本输入及画布外的控件继续使用原生按键。
const handleCanvasKey = event => {
  if (props.locked || !['Backspace', 'Delete'].includes(event.key) || event.target.isContentEditable) return
  if (event.target.closest('input,textarea,select,button')) return
  const element = event.target.closest('.vue-flow__node, .vue-flow__edge')
  if (!element) return
  event.preventDefault()
  if (element.classList.contains('vue-flow__edge')) {
    removeEdge({ edge: graph.value.edges.find(edge => edge.id === element.dataset.id) })
  } else {
    selectedId.value = element.dataset.id
    deleteSelected()
  }
}
// 组内的增删独立记录，恢复时保留原来的参数和条件顺序。
const addGroupCondition = () => {
  if (props.locked || !selectedNode.value?.conditionGroup) return
  selectedNode.value.conditionGroup.items.push(makeCondition())
  recordEdit('添加组条件')
}
const removeGroupCondition = index => {
  if (props.locked || !selectedNode.value?.conditionGroup) return
  selectedNode.value.conditionGroup.items.splice(index, 1)
  recordEdit('删除组条件')
}
// 星期条件使用单选值，清除旧数组中的其他星期并忽略空选择。
const setWeekday = (condition, value) => {
  const weekday = Number(value)
  if (!Number.isInteger(weekday) || weekday < 1 || weekday > 7) return
  condition.weekdays = [weekday]
  markChanged()
}
// 仅编辑文本或数字时合并连续输入，切换下拉选项、开关和节点都是独立操作。
let editingField = null
const startFieldEdit = event => {
  editingField = event.target.matches('textarea, input:not([role="combobox"]):not([type="checkbox"])') ? {} : null
}
const endFieldEdit = () => { editingField = null }
const markChanged = () => recordEdit('修改节点属性', { field: editingField })
const recordEdit = (label, context) => {
  const entry = record(label, context)
  if (entry) emit('dirty')
  return entry
}

// 恢复整次编辑，包括删除节点时接续的边；仅布局操作需要同时还原视野。
const restoreEdit = direction => {
  if (props.locked) return
  const change = step(direction)
  if (!change) return
  const { graph: restored, operation } = change
  props.rule.graph = restored
  const selection = direction < 0 ? operation.beforeSelection : operation.afterSelection
  if (selection !== undefined) selectedId.value = selection
  if (operation.beforeViewport) {
    if (direction < 0) setViewport(operation.beforeViewport)
    else fitLayout(operation)
  }
  emit('dirty')
}

// 快捷键作用于此工作台，输入框保留原生文本撤销，弹窗和抽屉各自处理键盘输入。
const handleHistoryKey = event => {
  if (event.defaultPrevented || event.isComposing || props.locked || event.altKey || !(event.ctrlKey || event.metaKey)) return
  const target = event.target
  if (!(target instanceof Element) || target.isContentEditable || target.closest('input, textarea, select, [role="combobox"], [role="dialog"]')) return
  if (target !== document.body && !target.closest('.automation-page')) return
  const key = event.key.toLowerCase()
  if (key !== 'z' && (key !== 'y' || event.shiftKey)) return
  const direction = key === 'z' && !event.shiftKey ? -1 : 1
  if (!(direction < 0 ? undoEntry.value : redoEntry.value)) return
  event.preventDefault()
  restoreEdit(direction)
}
onMounted(() => window.addEventListener('keydown', handleHistoryKey))
onBeforeUnmount(() => window.removeEventListener('keydown', handleHistoryKey))
// 手动适应视野仅更新缩放和平移，不触碰节点位置或未保存状态。
const fitCanvas = () => fitView({ padding: 0.1, maxZoom: 1.1, minZoom: 0.24 })
// 等待 Vue Flow 更新节点几何信息再适应视野，快速撤销时跳过已作废的缩放。
const fitLayout = async entry => {
  const current = graph.value
  await nextTick()
  if (graph.value !== current) return
  if (entry.afterViewport) await setViewport(entry.afterViewport)
  else {
    await fitCanvas()
    entry.afterViewport = getViewport()
  }
}
// 自动布局只有在节点位置实际改变时才设置未保存状态，重复点击不会产生脏数据。
// 自动布局只由页面上的“自动布局”按钮调用，新增、改名和拖拽都保留用户当前的位置。
// 使用更大的层间距和节点间距，给分支标签与曲线留出可读空间。
const autoLayout = () => {
  if (props.locked) return
  const beforeViewport = getViewport()
  const initialized = ensureGraph()
  // 开启多重边后，条件或行为指向同一节点的不同分支都会参与布局约束。
  const layout = new dagre.graphlib.Graph({ multigraph: true })
  layout.setDefaultEdgeLabel(() => ({}))
  layout.setGraph({ rankdir: 'TB', nodesep: 220, ranksep: 176, edgesep: 96, marginx: 80, marginy: 72 })
  // 使用已渲染卡片的大小参与排版，较长的中文和文件路径可以换行增高。
  graph.value.nodes.forEach(node => {
    const size = findNode(node.id)?.dimensions
    layout.setNode(node.id, { width: size?.width || 248, height: size?.height || 108 })
  })
  graph.value.edges.forEach(edge => layout.setEdge(edge.source, edge.target, {}, edge.id || newId('layout-edge')))
  dagre.layout(layout)
  let changed = initialized
  graph.value.nodes.forEach(node => {
    const point = layout.node(node.id)
    if (!point) return
    const nextPosition = { x: point.x - point.width / 2, y: point.y - point.height / 2 }
    if (node.position?.x !== nextPosition.x || node.position?.y !== nextPosition.y) {
      node.position = nextPosition
      changed = true
    }
  })
  // 所有节点坐标作为一步记录，撤销时同时恢复整理前的平移和缩放。
  if (changed) {
    const entry = recordEdit('自动布局', { beforeViewport })
    if (entry) fitLayout(entry)
  }
}
// 在长流程中可单独定位本次命中的节点，保持其坐标及撤销历史。
const focusPreviewRoute = () => {
  const nodes = props.previewRoute?.nodeIds
  if (nodes?.length) return fitView({ nodes, padding: 0.12, minZoom: 0.24, maxZoom: 1.1 })
}
defineExpose({ autoLayout, addNode, deleteSelected, copySelected, focusPreviewRoute })
</script>

<style scoped>
/* 编辑区填满卡片剩余高度，属性关闭时画布独占整列。 */
.automation-editor { flex: 1; display: grid; min-height: 0; min-width: 0; grid-template-columns: minmax(0, 1fr); grid-template-rows: auto minmax(0, 1fr); }
.automation-editor.inspector-open { grid-template-columns: minmax(0, 1fr) clamp(250px, 20vw, 310px); }
.canvas-toolbar { grid-column: 1 / -1; display: flex; align-items: center; flex-wrap: wrap; gap: 6px; padding: 8px 14px; border-bottom: 1px solid #e2e8f0; background: #fff; }
.view-tool { margin-inline-start: auto; }
.automation-inspector { min-height: 0; min-width: 0; padding: 14px; overflow: auto; border-left: 1px solid #e2e8f0; background: #fff; }
/* 下拉框和弹层沿用属性栏宽度，开关仍按其内容大小显示。 */
.action-fields { display: grid; grid-template-columns: minmax(0, 1fr); gap: 10px; }
.action-fields > .field { margin: 0; }
/* 脚本选择器与现有行为字段对齐，窄栏保留刷新入口并允许错误原因换行。 */
.script-field-heading { display: flex; align-items: center; justify-content: space-between; gap: 6px; color: #475569; font-size: 12px; }
.field > .script-field-error { color: #b91c1c; overflow-wrap: anywhere; }
.action-fields :deep(.ant-select) { width: 100%; min-width: 0; }
.action-fields :deep(.ant-switch) { justify-self: start; }
/* 单选值随行数增高，多选标签保留删除按钮，连续英文和路径也能换行。 */
.action-fields :deep(.ant-select-single:not(.ant-select-customize-input) .ant-select-selector) {
  height: auto; min-height: 32px; align-items: center;
}
.action-fields :deep(.ant-select-single .ant-select-selection-item) {
  padding-block: 4px; line-height: 22px;
}
.action-fields :deep(.ant-select-multiple .ant-select-selection-item) {
  height: auto; min-height: 24px; min-width: 0; flex-shrink: 1; align-items: center; line-height: 22px;
}
.action-fields :deep(.ant-select-selection-item-remove) { flex-shrink: 0; }
.action-fields :deep(.ant-select-single .ant-select-selection-item),
.action-fields :deep(.ant-select-multiple .ant-select-selection-item-content) {
  white-space: normal; overflow-wrap: anywhere; text-overflow: clip;
}
/* 候选菜单挂载在页面根部，通过弹层类只调整行为节点的选项。 */
:global(.ant-select-dropdown.automation-action-popup .ant-select-item-option-content) {
  min-width: 0; white-space: normal; overflow-wrap: anywhere; text-overflow: clip;
}
.automation-canvas-wrap { position: relative; min-width: 0; min-height: 0; overflow: hidden; }
.automation-canvas { position: absolute; inset: 0; width: 100%; height: 100%; background: #f8fafc; }
.canvas-hint { position: absolute; top: 50%; left: 50%; color: #94a3b8; transform: translate(-50%, -50%); pointer-events: none; }
.flow-node { position: relative; box-sizing: border-box; width: 248px; min-height: 108px; padding: 17px 18px; border: 1px solid #cbd5e1; border-left: 5px solid #64748b; border-radius: 11px; background: #fff; box-shadow: 0 6px 16px rgb(15 23 42 / 10%); cursor: grab; } .flow-node:active { cursor: grabbing; }
.flow-node.selected { border-color: #2563eb; box-shadow: 0 0 0 2px rgb(37 99 235 / 18%); } .flow-start { border-left-color: #0ea5e9; } .flow-condition { border-left-color: #8b5cf6; } .flow-action { border-left-color: #10b981; } .flow-end { border-left-color: #64748b; }
/* 名称和参数都可自然换行，预留底部空间给分支连接点。 */
.flow-node-title { display: grid; grid-template-columns: 30px minmax(0, 1fr); align-items: center; gap: 7px 8px; padding-bottom: 6px; overflow-wrap: anywhere; }
.flow-node-title strong { color: #1e293b; font-size: 15px; line-height: 1.4; }
.flow-node-title small { grid-column: 1 / -1; color: #53657a; font-size: 12px; line-height: 1.55; }
.node-icon { display: grid; width: 30px; height: 30px; place-items: center; border-radius: 8px; background: #eaf0f5; color: #52657a; }
.flow-start .node-icon { color: #0369a1; background: #e0f2fe; }
.flow-condition .node-icon { color: #6d28d9; background: #f1eafe; }
.flow-action .node-icon { color: #047857; background: #dcf6eb; }
.flow-handles { position: absolute; right: 0; bottom: -28px; left: 0; z-index: 1; height: 28px; pointer-events: none; } .handle-caption { position: absolute; padding: 4px 8px; border-radius: 6px; color: #fff; font-size: 12px; font-weight: 600; line-height: 18px; white-space: nowrap; box-shadow: 0 2px 5px rgb(15 23 42 / 18%); } .true-caption { left: 25%; transform: translateX(-50%); background: #15803d; } .false-caption { left: 75%; transform: translateX(-50%); background: #b91c1c; } .action-caption { left: 50%; transform: translateX(-50%); background: #2563eb; }
.true-handle { left: 25% !important; background: #16a34a; } .false-handle { left: 75% !important; background: #dc2626; } .action-handle, .default-handle { left: 50% !important; background: #2563eb; }
.inspector-heading { display: flex; align-items: center; justify-content: space-between; margin-bottom: 14px; } .field { display: flex; flex-direction: column; gap: 5px; margin-bottom: 12px; } .field > span { color: #475569; font-size: 12px; }
.condition-static { display: block; padding: 9px 10px; color: #475569; background: #f8fafc; border: 1px solid #e2e8f0; border-radius: 8px; line-height: 1.5; }
.group-condition { display: flex; flex-direction: column; gap: 7px; margin-bottom: 10px; padding: 9px; border: 1px solid #e2e8f0; border-radius: 7px; background: #f8fafc; } .group-condition-head { display: flex; align-items: center; justify-content: space-between; }
.inline-fields { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; margin-bottom: 12px; } /* 放大连接句柄并保留足够的白色描边，便于鼠标精准拖拽。 */ .flow-node :deep(.vue-flow__handle) { width: 28px; height: 28px; border: 3px solid #fff; box-shadow: 0 2px 6px rgb(15 23 42 / 32%); transition: transform 120ms ease, box-shadow 120ms ease; } /* 悬停时沿 Vue Flow 原有方向位移，避免缩放改变句柄中心位置。 */ .flow-node :deep(.vue-flow__handle-bottom:hover) { transform: translate(-50%, 50%) scale(1.16); box-shadow: 0 3px 8px rgb(15 23 42 / 40%); } .flow-node :deep(.vue-flow__handle-top:hover) { transform: translate(-50%, -50%) scale(1.16); box-shadow: 0 3px 8px rgb(15 23 42 / 40%); } /* 使用稍粗的曲线和箭头，让多分支连接在浅色画布上保持清晰。 */ .automation-canvas :deep(.vue-flow__edge-path) { stroke-width: 3.5; } .automation-canvas :deep(.vue-flow__edge-text) { fill: #334155; font-size: 12px; font-weight: 600; } .automation-canvas :deep(.vue-flow__edge-textbg) { fill: #fff; fill-opacity: 0.96; stroke: #cbd5e1; stroke-width: 1; rx: 4; ry: 4; }
/* 勾号、实线和虚线共同区分预览路径，未经过的节点也保留可读的名称。 */
.flow-node.trace-hit { outline: 2px solid #0f766e; outline-offset: 2px; background: #f4fcfa; }
.trace-hit .node-icon { position: relative; }
.trace-check { position: absolute; right: -4px; bottom: -3px; display: grid; place-items: center; width: 16px; height: 16px; border: 1px solid white; border-radius: 50%; background: #0f766e; color: white; font: bold 11px/1 system-ui, sans-serif; }
.flow-node.trace-miss { border-color: #bdc6ce; border-style: dashed; background: #f4f6f8; box-shadow: none; }
.trace-miss .flow-node-title, .trace-miss .flow-handles, .trace-miss :deep(.vue-flow__handle) { filter: grayscale(1); }
.trace-hit .handle-caption, .trace-hit :deep(.vue-flow__handle.source) { background: #64748b; }
.trace-hit .handle-caption.exit-hit, .trace-hit :deep(.vue-flow__handle.source.exit-hit) { background: #0f766e; }
.automation-canvas :deep(.trace-edge-hit .vue-flow__edge-text) { fill: #07564f; }
.automation-canvas :deep(.trace-edge-hit .vue-flow__edge-textbg) { fill: #ecfdf7; stroke: #49958c; }
.automation-canvas :deep(.trace-edge-miss .vue-flow__edge-text) { fill: #687582; }
/* 小屏将属性放到画布下方，避免两栏并排后无法看清分支。 */
@media (max-width: 760px) {
  .automation-editor, .automation-editor.inspector-open { grid-template-columns: minmax(0, 1fr); grid-template-rows: auto minmax(48dvh, 1fr) auto; }
  .canvas-toolbar { gap: 4px; padding: 6px; }
  .view-tool { margin-inline-start: 0; }
  .canvas-toolbar :deep(.ant-btn) { padding-inline: 7px; }
  .automation-inspector { border-top: 1px solid #e2e8f0; border-left: 0; max-height: 38dvh; }
  .automation-canvas :deep(.vue-flow__minimap) { display: none; }
}
</style>

<style>
/* 深色玻璃主题使用全局表面、文字和强调色。 */
html[data-theme="dark"] .automation-editor{background:var(--abgi-bg-gradient, #090f1b);color:var(--abgi-text, #f1f5f9);--vf-background-color:transparent;--vf-controls-button-background-color:var(--abgi-surface-solid, #0f1724);--vf-controls-button-color:var(--abgi-text, #f1f5f9);--vf-controls-button-border-color:var(--abgi-border, rgba(148, 163, 184, 0.16))}
html[data-theme="dark"] .automation-editor :is(.canvas-toolbar,.automation-inspector,.flow-node,.flow-node.trace-hit,.flow-node.trace-miss){
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  backdrop-filter: blur(20px) saturate(180%);
  background:var(--abgi-surface, rgba(15, 23, 36, 0.88));border-color:var(--abgi-border, rgba(148, 163, 184, 0.16));color:var(--abgi-text, #f1f5f9);box-shadow:var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30));backdrop-filter:blur(20px) saturate(180%)
}
html[data-theme="dark"] .automation-editor .automation-canvas-wrap{background:transparent}
html[data-theme="dark"] .automation-editor .flow-node.selected{border-color:var(--abgi-accent, #3b82f6);box-shadow:var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30)), 0 0 0 1px var(--abgi-accent, #3b82f6)}
html[data-theme="dark"] .automation-editor :is(.flow-node-title strong,.inspector-heading strong){color:var(--abgi-text, #f1f5f9)}
html[data-theme="dark"] .automation-editor :is(.flow-node-title small,.field>span,.script-field-heading,.canvas-hint){color:var(--abgi-text-secondary, #94a3b8)}
html[data-theme="dark"] .automation-editor :is(.node-icon,.condition-static,.group-condition){background:var(--abgi-surface-2, rgba(15, 23, 42, 0.72));border-color:var(--abgi-border, rgba(148, 163, 184, 0.16));color:var(--abgi-text, #f1f5f9)}
html[data-theme="dark"] .automation-editor .flow-node .vue-flow__handle{border-color:var(--abgi-border, rgba(148, 163, 184, 0.16));box-shadow:none}
html[data-theme="dark"] .automation-editor .handle-caption{background:var(--abgi-surface-solid, #0f1724);color:var(--abgi-accent-text, #60a5fa);box-shadow:none}
html[data-theme="dark"] .automation-editor .vue-flow__edge-text{fill:var(--abgi-text, #f1f5f9)!important}
html[data-theme="dark"] .automation-editor .vue-flow__edge-textbg{fill:var(--abgi-surface-solid, #0f1724)!important;stroke:var(--abgi-border, rgba(148, 163, 184, 0.16))!important}
html[data-theme="dark"] .automation-editor :is(.vue-flow__minimap,.vue-flow__minimap svg,.vue-flow__controls-button){background:var(--abgi-surface-solid, #0f1724);border-color:var(--abgi-border, rgba(148, 163, 184, 0.16));color:var(--abgi-text, #f1f5f9);fill:var(--abgi-text, #f1f5f9)}
html[data-theme="dark"] .automation-editor .vue-flow__minimap-mask{fill:var(--abgi-bg, #090f1b);fill-opacity:.6}
html[data-theme="dark"] .automation-editor .vue-flow__minimap-node{stroke:var(--abgi-border, rgba(148, 163, 184, 0.16))}
html[data-theme="dark"] .automation-editor .vue-flow__minimap-node:is([fill="#cbd5e1"],[fill="#fff"],[fill="#ffffff"]){fill:var(--abgi-text-secondary, #94a3b8)}

html[data-theme="dark"] .automation-editor :is(.automation-canvas,.automation-canvas-wrap,.vue-flow__background){background:transparent}
html[data-theme="dark"] .automation-editor .vue-flow__background circle{fill:var(--abgi-separator, rgba(148, 163, 184, 0.16))}
html[data-theme="dark"] .automation-editor .trace-check{background:var(--abgi-surface-2, rgba(15, 23, 42, 0.72));border-color:var(--abgi-border, rgba(148, 163, 184, 0.16));color:var(--abgi-success, #4ade80)}
html[data-theme="dark"] .automation-editor .flow-node .node-icon{background:var(--abgi-accent-soft, rgba(37, 99, 235, 0.14));color:var(--abgi-accent-text, #60a5fa)}
html[data-theme="dark"] .automation-editor .field>.script-field-error{color:var(--abgi-danger, #f87171)}
html[data-theme="dark"] .automation-editor .vue-flow__controls-button:hover{background:var(--abgi-surface-hover, rgba(37, 99, 235, 0.14))}
html[data-theme="dark"] .automation-editor .vue-flow__controls-button svg{fill:var(--abgi-text, #f1f5f9)}

</style>
