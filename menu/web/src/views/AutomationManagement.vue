<template>
  <main class="automation-page">
    <!-- 沿用采集管理的返回入口和图标标题，把规则导航和执行操作分开。 -->
    <header class="page-header">
      <div class="page-identity">
        <router-link to="/" class="home-link" aria-label="回到首页" title="回到首页"><ArrowLeftOutlined /></router-link>
        <span class="page-icon" aria-hidden="true"><ApartmentOutlined /></span>
        <h1>自动化管理</h1>
      </div>
      <div class="header-actions">
        <div class="action-group rule-navigation">
          <a-button :disabled="busy" aria-haspopup="dialog" :aria-expanded="ruleListOpen" @click="ruleListOpen = true"><FolderOpenOutlined />规则列表</a-button>
          <a-button :disabled="busy" @click="createRule()"><PlusOutlined />新建规则</a-button>
          <a-button :disabled="!currentRule?.id" @click="openRuns"><HistoryOutlined />运行记录</a-button>
        </div>
        <div class="action-group">
          <a-button :loading="previewLoading" :disabled="!currentRule || busy" @click="previewRule"><EyeOutlined />预览</a-button>
          <a-button :loading="saving" :disabled="!currentRule || busy" @click="saveRule"><SaveOutlined />保存规则</a-button>
          <a-button type="primary" class="run-button" :loading="runLoading" :disabled="!currentRule?.enabled || busy" @click="runRule"><CaretRightOutlined />启动流程</a-button>
        </div>
      </div>
    </header>

    <!-- 规则列表按需展开，编辑时把原先的侧栏宽度留给画布。 -->
    <a-drawer v-model:open="ruleListOpen" title="规则列表" placement="left" width="min(340px, 100vw)">
      <template #extra><a-button type="link" size="small" @click="loadRules">刷新</a-button></template>
      <nav class="rule-sidebar" aria-label="自动化规则">
        <a-input v-model:value="ruleSearch" allow-clear aria-label="搜索规则" placeholder="搜索规则"><template #prefix><SearchOutlined /></template></a-input>
        <a-spin :spinning="loadingRules">
          <div class="rule-list">
            <div v-for="rule in filteredRules" :key="rule.id" class="rule-item" :class="{ active: rule.id === currentRule?.id }">
              <button type="button" class="rule-item-select" :aria-current="rule.id === currentRule?.id" @click="chooseRule(rule)">
                <span class="rule-status" :class="{ enabled: rule.enabled }"></span>
                <span class="rule-item-main"><strong>{{ rule.name }}</strong><small>{{ ruleSummary(rule) }}</small></span>
              </button>
              <span class="rule-item-actions">
                <a-button type="text" size="small" title="复制规则" :aria-label="`复制规则 ${rule.name}`" @click="duplicateRule(rule)"><CopyOutlined /></a-button>
                <a-button type="text" size="small" danger title="删除规则" :aria-label="`删除规则 ${rule.name}`" @click="removeRule(rule)"><DeleteOutlined /></a-button>
              </span>
            </div>
            <a-empty v-if="!filteredRules.length" :image="Empty.PRESENTED_IMAGE_SIMPLE" :description="ruleSearch.trim() ? '没有匹配的规则' : '暂无自动化规则'" />
          </div>
        </a-spin>
        <div class="sidebar-footer"><span>目录资源 {{ catalogReady ? '已加载' : '使用默认项' }}</span><a-button type="link" size="small" @click="loadCatalog">重新读取目录</a-button></div>
      </nav>
    </a-drawer>

    <!-- 画布独占页面主体，统计与操作说明随当前规则显示在一行。 -->
    <section v-if="currentRule" class="workspace" aria-label="流程编辑器">
      <div class="rule-title-row">
        <EditOutlined class="name-icon" aria-hidden="true" />
        <a-input v-model:value="currentRule.name" :disabled="busy" class="rule-name-input" aria-label="规则名称" placeholder="规则名称" />
        <a-switch v-model:checked="currentRule.enabled" :disabled="busy" aria-label="启用规则" checked-children="启用" un-checked-children="停用" />
        <span v-if="dirty" class="dirty-label">未保存</span>
        <div class="flow-summary">
          <span>{{ currentRule.graph?.nodes?.length || 0 }} 个节点 · {{ currentRule.graph?.edges?.length || 0 }} 条连线</span>
          <a-popover trigger="click" placement="bottomRight" title="画布操作">
            <template #content>
              <div class="graph-help">
                <p>从节点库添加节点，再从节点底部的连接点拖到下一节点的顶部。双击连线可以删除连接。</p>
                <p>条件按“满足”或“不满足”分支执行。找不到数据时，该条件按“不满足”处理。行为执行完成后沿唯一出口继续，同一出口连接的多个分支并行执行。</p>
                <p>“适应画布”缩放视野；“自动布局”重新排列节点。</p>
                <p>点击“启动流程”会按当前规则执行一次。</p>
              </div>
            </template>
            <a-button type="text" size="small" title="画布操作" aria-label="画布操作"><QuestionCircleOutlined /></a-button>
          </a-popover>
        </div>
      </div>
      <!-- 路线结果留在画布旁，条件明细按需展开，继续查看分支时保留当前视野。 -->
      <section v-if="previewRoute" class="preview-strip" aria-label="路线预览">
        <div class="preview-summary" role="status">
          <strong class="route-key">命中路线</strong><span class="route-key route-missed">未经过</span>
          <span>经过 {{ previewRoute.nodeIds.length }} 个节点 · 预计执行 {{ previewRoute.actionIds.length }} 个行为</span>
        </div>
        <div class="preview-controls">
          <a-button v-if="previewRoute.nodeIds.length" size="small" @click="graphEditor?.focusPreviewRoute()">定位路线</a-button>
          <a-button size="small" @click="previewOpen = true">条件明细</a-button>
          <a-button type="text" size="small" @click="clearPreview">退出预览</a-button>
        </div>
      </section>
      <AutomationGraphEditor ref="graphEditor" :key="editorSession" :rule="currentRule" :catalog="catalog" :locked="busy" :preview-route="previewRoute" @dirty="markDirty" />
    </section>
    <a-empty v-else description="请先新建或选择一条自动化规则" />

    <!-- 预览与历史记录使用同一套中文状态和节点结果展示。 -->
    <AutomationResults v-model:preview-open="previewOpen" v-model:runs-open="runsOpen" :preview="previewResult"
      :runs="runs" :loading="runsLoading" :error="runsError" :retrying="retryingId" :can-retry="currentRule?.enabled && !busy"
      @refresh="loadRuns" @retry="retryRun" />
  </main>
</template>

<script setup>
import { computed, onMounted, onBeforeUnmount, ref, watch } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { message, Modal, Empty } from 'ant-design-vue'
import { ApartmentOutlined, ArrowLeftOutlined, CaretRightOutlined, CopyOutlined, DeleteOutlined, EditOutlined, EyeOutlined, FolderOpenOutlined, HistoryOutlined, PlusOutlined, QuestionCircleOutlined, SaveOutlined, SearchOutlined } from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'
import AutomationGraphEditor from '@/components/automation/AutomationGraphEditor.vue'
import AutomationResults from '@/components/automation/AutomationResults.vue'

// 提供后端暂未返回目录时的可用默认选项，保证页面仍能编辑草稿。
const fallbackCatalog = {
  groups: [],
  oneLongs: [],
  materials: ['苹果'],
  notebookSources: [],
  collectionFolders: [],
  noticeChannels: ['当前通知配置'],
  // 工坊目录由服务端 catalog 提供，接口不可用时保留空数组以保证草稿仍可编辑。
  workshopScripts: [],
  workshopQueues: []
}

// 条件和动作选项与自动化规则 JSON 中的 type 字段保持稳定映射。
const conditionTypeOptions = [
  { value: 'weekday', label: '星期' },
  { value: 'bag_scan_quantity', label: '背包扫描数量' },
  { value: 'teyvat_notebook_quantity', label: '提瓦特记事本数量' },
  { value: 'genshin_bag_quantity', label: '原神背包数量' },
  { value: 'group_enabled', label: '配置组是否开启' },
  { value: 'dog_food_b_line_today', label: '狗粮批发今天是否跑 B 线' }
]
const actionTypeOptions = [
  { value: 'start_one_long', label: '启动一条龙' },
  { value: 'start_groups', label: '启动配置组' },
  { value: 'update_scripts', label: '更新脚本' },
  { value: 'run_workshop', label: '执行凯瑟琳工坊脚本或队列' },
  { value: 'set_group_enabled', label: '开启或关闭配置组' },
  { value: 'set_all_groups_enabled', label: '开启或关闭全部配置组' },
  { value: 'set_collection_folder_enabled', label: '批量开启或关闭采集文件夹 JSON' },
  { value: 'send_notice', label: '发送通知' }
]
const comparisonOptions = [{ value: 'gt', label: '大于' }, { value: 'gte', label: '大于等于' }, { value: 'lt', label: '小于' }, { value: 'lte', label: '小于等于' }, { value: 'eq', label: '等于' }, { value: 'neq', label: '不等于' }]
const logicOptions = [{ value: 'all', label: '全部满足（且）' }, { value: 'any', label: '任一满足（或）' }]
// 星期值统一使用 1 到 7，星期日使用 7，与后端领域模型保持一致。
const weekdayOptions = [{ label: '一', value: 1 }, { label: '二', value: 2 }, { label: '三', value: 3 }, { label: '四', value: 4 }, { label: '五', value: 5 }, { label: '六', value: 6 }, { label: '日', value: 7 }]
const noticeChannelOptions = [{ value: 'current', label: '当前通知配置' }, { value: 'qq', label: 'QQ' }, { value: 'wechat', label: '微信' }, { value: 'telegram', label: 'Telegram' }, { value: 'feishu', label: '飞书' }]

// 响应包装兼容 data/items/list 三种常见后端返回格式。
const unwrapList = (response) => {
  if (Array.isArray(response)) return response
  if (Array.isArray(response?.items)) return response.items
  if (Array.isArray(response?.data)) return response.data
  if (Array.isArray(response?.data?.items)) return response.data.items
  return []
}

// 深拷贝规则避免编辑器直接修改列表缓存，保存成功后再替换列表对象。
const clone = value => JSON.parse(JSON.stringify(value))
let localIdSeed = 1
const nextId = prefix => `${prefix}-${Date.now()}-${localIdSeed++}`

// 创建默认条件、动作和规则对象，星期条件只保存一个目标星期。
const createCondition = (type = 'bag_scan_quantity') => ({ id: nextId('condition'), type, material: '苹果', operator: 'lt', value: 8000, weekdays: [1], account: '', uid: '', region: '', recordId: '', config: '', group: '', expectedEnabled: true })
// 行为节点统一沿 next 执行；更新脚本保存目录名数组，留空时更新全部已安装脚本。
// 工坊动作以稳定的目录 ID 关联目标，目标类型切换时由画布清空旧 ID。
const createAction = (type = 'start_one_long') => ({ id: nextId('action'), type, next: [], target: '', config: '', group: '', groups: [], scriptNames: [], workshopTargetType: 'script', workshopTargetId: '', enabled: true, folder: '', channel: 'current', message: '自动化流程已命中条件' })
// 新规则使用星期条件和通知动作，并把默认列表同步成真正的画布节点。
const createRuleDraft = () => {
  const conditions = { logic: 'all', items: [{ ...createCondition('weekday'), operator: 'eq', weekdays: [1] }] }
  const actions = { mode: 'serial', items: [createAction('send_notice')] }
  return { id: 0, name: `新自动化规则-${Date.now()}-${localIdSeed++}`, enabled: true, trigger: { weekdays: [] }, conditions, actions, graph: buildGraphFromLegacyRule({ conditions, actions }) }
}

// 将旧版条件和动作数组迁移为可编辑的流程图，保证历史任务刷新后仍能继续使用。
const buildGraphFromLegacyRule = rule => {
  const start = { id: nextId('start'), kind: 'start', label: '开始', position: { x: 80, y: 36 } }
  const end = { id: nextId('end'), kind: 'end', label: '结束', position: { x: 80, y: 560 } }
  const nodes = [start]
  const edges = []
  const connect = (source, target, branch = 'default') => edges.push({ id: nextId('edge'), source, target, branch })

  // 迁移旧条件列表时保留原有的“全部满足”或“任一满足”组合方式。
  const conditions = rule.conditions?.items || []
  let gate = start
  if (conditions.length) {
    const single = conditions.length === 1
    gate = {
      id: single ? `condition-${conditions[0].id}` : nextId('condition-group'), kind: 'condition',
      label: single ? conditionTypeLabel(conditions[0].type) : '条件组', position: { x: 80, y: 210 },
      ...(single ? { condition: clone(conditions[0]) } : { conditionGroup: clone(rule.conditions) })
    }
    nodes.push(gate)
    connect(start.id, gate.id)
    connect(gate.id, end.id, 'false')
  }

  // 显式连接按旧执行器的无入边动作起步；普通列表分别还原串行或并行。
  const actions = rule.actions?.items || []
  const targets = new Set(actions.flatMap(action => action.next || []))
  const parallel = rule.actions?.mode === 'parallel'
  const gateBranch = conditions.length ? 'true' : 'default'
  actions.forEach((action, i) => {
    const nodeId = `action-${action.id}`
    const position = targets.size || parallel ? { x: 390 + i * 300, y: 380 } : { x: 390, y: 380 + i * 174 }
    nodes.push({ id: nodeId, kind: 'action', label: actionTypeLabel(action.type), position, action: clone(action) })
    if (targets.size ? !targets.has(action.id) : (parallel || i === 0)) connect(gate.id, nodeId, gateBranch)
    const next = targets.size ? [...new Set(action.next || [])] : (!parallel && actions[i + 1] ? [actions[i + 1].id] : [])
    if (next.length) next.forEach(id => connect(nodeId, `action-${id}`))
    else connect(nodeId, end.id)
  })
  if (!actions.length) connect(gate.id, end.id, gateBranch)
  nodes.push(end)
  return { version: 1, entry: start.id, nodes, edges }
}

// 归一化画布数据，补齐旧版本节点缺失的位置和参数字段。
const normalizeGraph = (graph, fallbackRule) => {
  if (!graph || !Array.isArray(graph.nodes) || !graph.nodes.length) return buildGraphFromLegacyRule(fallbackRule)
  const nodes = graph.nodes.map(node => {
    const data = node.data || {}
    const sourceKind = node.kind || data.kind || (node.type && node.type !== 'automationGraph' ? node.type : '')
    const kind = sourceKind === 'trigger' ? 'start' : sourceKind === 'condition-group' ? 'condition' : sourceKind
    const sourceCondition = node.condition || data.condition
    const sourceConditionGroup = node.conditionGroup || data.conditionGroup
    const sourceAction = node.action || data.action
    // 保留旧节点上的 mode 字段供历史页面读取，但新图执行不再使用它。
    const normalized = { ...node, kind, id: node.id || nextId(kind || 'node'), label: node.label || data.label || kind, position: node.position || { x: 120, y: 120 } }
    if (kind === 'condition' && sourceConditionGroup) {
      normalized.conditionGroup = { ...sourceConditionGroup, logic: sourceConditionGroup.logic || sourceConditionGroup.operator || 'all', items: Array.isArray(sourceConditionGroup.items) ? sourceConditionGroup.items.map(item => normalizeCondition(item)) : [] }
    } else if (kind === 'condition') normalized.condition = normalizeCondition(sourceCondition || {})
    if (kind === 'action') normalized.action = { ...createAction(sourceAction?.type), ...(sourceAction || {}) }
    return normalized
  })
  const entry = graph.entry || nodes.find(node => node.kind === 'start')?.id || nodes[0]?.id || ''
  const nodeKinds = new Map(nodes.map(node => [node.id, node.kind]))
  // 旧动作成功/失败合为一个出口；条件的旧默认边仅补到没有显式出边的一侧。
  const branches = new Map()
  const inputEdges = (Array.isArray(graph.edges) ? graph.edges : []).map(edge => {
    const raw = String(edge.branch || edge.sourceHandle || 'default').toLowerCase()
    let branch = raw
    if (nodeKinds.get(edge.source) === 'action') branch = 'default'
    else if (['success','yes','ontrue','onsuccess','pass'].includes(raw)) branch = 'true'
    else if (['failure','error','no','onfalse','onfailure','onerror','fail'].includes(raw)) branch = 'false'
    if (!branches.has(edge.source)) branches.set(edge.source, new Set())
    branches.get(edge.source).add(branch)
    return { ...edge, branch }
  })
  const edges = []
  const seen = new Set()
  for (const edge of inputEdges) {
    const fallback = nodeKinds.get(edge.source) === 'condition' && edge.branch === 'default'
    const handles = fallback ? ['true', 'false'].filter(key => !branches.get(edge.source).has(key)) : [edge.branch]
    handles.forEach((branch, index) => {
      const key = JSON.stringify([edge.source, edge.target, branch])
      if (seen.has(key)) return
      seen.add(key)
      edges.push({ ...edge, id: !index && edge.id ? edge.id : nextId('edge'), branch, sourceHandle: branch })
    })
  }
  return { version: graph.version || 1, entry, nodes, edges }
}

// 将服务端或旧版草稿归一化到当前编辑器需要的字段。
const normalizeRule = (raw = {}) => {
  const base = createRuleDraft()
  const conditions = raw.conditions || {}
  const actions = raw.actions || {}
  const normalized = {
    ...base,
    ...raw,
    id: raw.id || 0,
    name: String(raw.name || base.name),
    enabled: raw.enabled !== false,
    trigger: { ...base.trigger, ...(raw.trigger || {}) },
    conditions: { logic: conditions.logic === 'any' ? 'any' : 'all', items: Array.isArray(conditions.items) ? conditions.items.map(item => normalizeCondition(item)) : [] },
    actions: { mode: actions.mode === 'parallel' ? 'parallel' : 'serial', items: Array.isArray(actions.items) ? actions.items.map(item => {
      const normalizedAction = { ...createAction(item.type), ...item, id: item.id || nextId('action'), next: [...(Array.isArray(item.next) ? item.next : []), ...(Array.isArray(item.onTrue) ? item.onTrue : []), ...(Array.isArray(item.onFalse) ? item.onFalse : [])] }
      // 读取旧规则后马上清掉历史分支字段，后续编辑和保存只使用 next。
      delete normalizedAction.onTrue
      delete normalizedAction.onFalse
      return normalizedAction
    }) : [] }
  }
  normalized.graph = normalizeGraph(raw.graph, normalized)
  return normalized
}

// 归一化星期条件，只保留一个可编辑的目标星期。
const normalizeCondition = item => {
  const source = item || {}
  const allowedKeys = ['id', 'type', 'material', 'operator', 'value', 'maxValue', 'weekdays', 'account', 'uid', 'region', 'recordId', 'config', 'group', 'expected', 'expectedEnabled']
  const copied = Object.fromEntries(allowedKeys.filter(key => Object.prototype.hasOwnProperty.call(source, key)).map(key => [key, source[key]]))
  const condition = { ...createCondition(source.type), ...copied, id: source.id || nextId('condition') }
  // 旧版条件组曾把记事本记录名存入 account，编辑时统一使用记录标识。
  if (source.type === 'teyvat_notebook_quantity') {
    condition.recordId = source.recordId || source.account || ''
    condition.account = ''
  }
  if (source.type === 'weekday') {
    // 兼容旧规则保存的前端星期日 0，编辑时统一到领域层使用的 7。
    const values = Array.isArray(source.weekdays) ? source.weekdays : []
    const selected = values.map(value => Number(value)).find(value => Number.isInteger(value) && value >= 0 && value <= 7)
    condition.weekdays = [selected === 0 ? 7 : (selected ?? 1)]
    condition.operator = 'eq'
  }
  // 兼容旧规则的 expected 字段，并同步回 expected，防止关闭开关时被旧 true 值覆盖。
  if (source.type === 'group_enabled') {
    if (!Object.prototype.hasOwnProperty.call(source, 'expectedEnabled')) condition.expectedEnabled = Boolean(source.expected)
    condition.expected = Boolean(condition.expectedEnabled)
  }
  return condition
}

// 页面状态包含规则、目录、画布、预览和运行记录五类数据。
const rules = ref([])
const currentRule = ref(null)
// 切换到另一份规则才重建编辑器；本地草稿首次保存取得 ID 时保留撤销历史。
const editorSession = ref(0)
watch(currentRule, () => { editorSession.value++ })
const catalog = ref(clone(fallbackCatalog))
const ruleSearch = ref('')
// 抽屉的开关只影响布局，保留正在编辑的流程和节点位置。
const ruleListOpen = ref(false)
const loadingRules = ref(false)
const saving = ref(false)
const previewLoading = ref(false)
const runLoading = ref(false)
const runsLoading = ref(false)
const previewOpen = ref(false)
const runsOpen = ref(false)
const previewResult = ref(null)
// 高亮属于当前规则的一次快照，只在画布中显示，保存时不进入规则和编辑历史。
const graphEditor = ref(null)
const previewRoute = computed(() => {
  const route = previewResult.value?.route
  return Array.isArray(route?.edgeIds) ? route : null
})
const clearPreview = () => {
  previewOpen.value = false
  previewResult.value = null
}
// 只比较可能影响预览或其明细的字段，拖动、缩放和调整布局不会使快照过期。
const previewDefinition = computed(() => {
  const graph = currentRule.value?.graph
  if (!graph) return ''
  return JSON.stringify([
    graph.entry,
    graph.nodes.map(node => [node.id, node.kind, node.label, node.condition, node.conditionGroup, node.action]),
    graph.edges.map(edge => [edge.id, edge.source, edge.target, edge.branch || edge.sourceHandle])
  ])
})
// 切换规则、增删路线或修改条件后立即收起旧高亮，避免把旧分支展示为当前结果。
watch([currentRule, previewDefinition], clearPreview)
const runs = ref([])
const runsError = ref('')
const retryingId = ref(null)
const busy = computed(() => saving.value || runLoading.value || previewLoading.value || retryingId.value !== null || loadingRules.value)
const dirty = ref(false)
const lastSavedJson = ref('')
const catalogReady = ref(false)
// 当前标签页记住所选规则的 ID，刷新后仍回到它；规则内容由服务端重新读取。
const selectedRuleKey = 'automation.selectedRuleId'
watch(() => currentRule.value?.id, id => {
  if (id) sessionStorage.setItem(selectedRuleKey, String(id))
})

const filteredRules = computed(() => { const query = ruleSearch.value.trim().toLowerCase(); return rules.value.filter(item => !query || item.name.toLowerCase().includes(query)) })

// 判断条件是否是需要比较数值的材料条件。
const isQuantityCondition = condition => ['bag_scan_quantity', 'teyvat_notebook_quantity', 'genshin_bag_quantity'].includes(condition.type)
const conditionTypeLabel = type => conditionTypeOptions.find(item => item.value === type)?.label || type
const actionTypeLabel = type => actionTypeOptions.find(item => item.value === type)?.label || type
const ruleSummary = rule => `${rule.graph.nodes.filter(node => node.kind === 'condition').length} 个条件节点 · ${rule.graph.nodes.filter(node => node.kind === 'action').length} 个行为`

// 保存时同步一份旧数组快照，兼容尚未迁移到图模型的接口和历史数据读取方。
const syncLegacyArraysFromGraph = rule => {
  const graphNodes = rule.graph?.nodes || []
  const conditionItems = graphNodes.filter(node => node.kind === 'condition' && node.condition).map(node => ({ ...clone(node.condition), id: String(node.condition.id || node.id.replace(/^condition-/, '')) }))
  const actionItems = graphNodes.filter(node => node.kind === 'action' && node.action).map(node => {
    // 保存时移除历史成功和失败字段，行为节点只向后端提交统一的 next 后继。
    const action = clone(node.action)
    delete action.onTrue
    delete action.onFalse
    return { ...action, id: String(node.action.id || node.id.replace(/^action-/, '')), next: [] }
  })
  // 兼容数组只引用真实动作 ID，后继是条件或结束时由完整图描述。
  const actionsByNode = new Map()
  graphNodes.filter(node => node.kind === 'action' && node.action).forEach((node, i) => actionsByNode.set(node.id, actionItems[i]))
  for (const edge of rule.graph?.edges || []) {
    const source = actionsByNode.get(edge.source)
    const target = actionsByNode.get(edge.target)
    if (source && target && !source.next.includes(target.id)) source.next.push(target.id)
  }
  rule.conditions = { logic: rule.conditions?.logic === 'any' ? 'any' : 'all', items: conditionItems }
  if (actionItems.length) {
    // 旧数组只保留一个 mode 字段，按开始节点出边数量推导兼容值，真实执行仍以 graph 为准。
    const startId = graphNodes.find(node => node.kind === 'start')?.id
    const startOutgoing = (rule.graph?.edges || []).filter(edge => edge.source === startId).length
    rule.actions = { mode: startOutgoing > 1 ? 'parallel' : 'serial', items: actionItems }
  }
}

// 加载目录失败时保留默认项，不阻断规则编辑。
const loadCatalog = async () => {
  try {
    const response = await apiMethods.getAutomationCatalog()
    const source = response?.data && !Array.isArray(response.data) ? response.data : response
    catalog.value = { ...fallbackCatalog, ...(source || {}) }
    catalogReady.value = true
  } catch (error) {
    catalogReady.value = false
  }
}

// 加载规则列表并默认选中第一条，服务端返回空列表时创建本地草稿。
const loadRules = async () => {
  loadingRules.value = true
  try {
    const response = await apiMethods.getAutomationRules()
    rules.value = unwrapList(response).map(normalizeRule)
    // 刷新列表只同步已保存的规则，不覆盖正在编辑的内容。
    if (dirty.value && currentRule.value) return
    const preferredId = currentRule.value?.id || Number(sessionStorage.getItem(selectedRuleKey))
    const latest = rules.value.find(item => item.id === preferredId)
    if (latest || rules.value.length) selectRule(latest || rules.value[0])
    else await createRule(false)
  } catch (error) {
    message.warning(error?.error || error?.message || '读取自动化规则失败，已打开本地草稿')
    if (!currentRule.value) await createRule(false)
  } finally {
    loadingRules.value = false
  }
}

// 选中规则前提示未保存修改，避免误丢弃条件和动作。
const selectRule = rule => {
  if (dirty.value && currentRule.value && !window.confirm('当前规则尚未保存，确定切换吗？')) return false
  currentRule.value = normalizeRule(clone(rule))
  lastSavedJson.value = JSON.stringify(currentRule.value)
  dirty.value = false
  return true
}

// 只有用户确认切换后才收起列表，取消时可留在抽屉继续选择。
const chooseRule = rule => {
  // 再次点选正在编辑的规则时只收起列表，保留手动位置和未保存内容。
  if (currentRule.value?.id === rule.id || selectRule(rule)) ruleListOpen.value = false
}

// 复制规则直接创建一条新的持久化记录，避免只复制当前页面草稿造成刷新后丢失。
const duplicateRule = async rule => {
  if (busy.value) return
  const source = normalizeRule(clone(rule))
  source.id = 0
  source.name = unusedRuleName(`${source.name || '自动化规则'} - 副本`)
  saving.value = true
  try {
    const response = await apiMethods.createAutomationRule(source)
    const saved = normalizeRule(response?.data?.rule || response?.rule || response?.data || response || source)
    rules.value.unshift(saved)
    chooseRule(saved)
    message.success('自动化规则已复制')
  } catch (error) {
    message.error(error?.error || error?.message || '复制自动化规则失败')
  } finally {
    saving.value = false
  }
}

// 新建规则先生成可保存的默认流程，显式点击时立即落库，避免刷新页面后任务消失。
const createRule = async (persist = true) => {
  if (persist && busy.value) return
  if (dirty.value && !window.confirm('当前规则尚未保存，确定新建吗？')) return
  const draft = createRuleModel()
  if (persist) {
    saving.value = true
    try {
      const response = await apiMethods.createAutomationRule(draft)
      const saved = normalizeRule(response?.data?.rule || response?.rule || response?.data || response || draft)
      if (!saved.id) throw new Error('服务端未返回新规则 ID')
      currentRule.value = saved
      rules.value.unshift(clone(saved))
      lastSavedJson.value = JSON.stringify(saved)
      dirty.value = false
      message.success('已创建自动化规则')
      return
    } catch (error) {
      message.error(error?.error || error?.message || '创建自动化规则失败')
    } finally {
      saving.value = false
    }
  }
  currentRule.value = draft
  lastSavedJson.value = JSON.stringify(draft)
  dirty.value = false
}
// 新建和重复复制时使用可读名称，遇到重名再加序号。
const unusedRuleName = base => {
  const names = new Set(rules.value.map(rule => rule.name))
  let name = base
  for (let n = 2; names.has(name); n++) name = `${base}（${n}）`
  return name
}
const createRuleModel = () => normalizeRule({ ...createRuleDraft(), name: unusedRuleName('新自动化规则') })

// 深度比较当前规则与最近一次保存快照，驱动画布和未保存提示。
const markDirty = () => { dirty.value = JSON.stringify(currentRule.value) !== lastSavedJson.value }
watch(currentRule, () => { markDirty() }, { deep: true })

// 本地校验覆盖图节点和关键参数，后端随后继续校验入口、连线和 DAG 环路。
const validateLocal = rule => {
  const errors = []
  if (!String(rule.name || '').trim()) errors.push('规则名称不能为空')
  const nodes = rule.graph?.nodes || []
  const conditionNodes = nodes.filter(node => node.kind === 'condition' && (node.condition || node.conditionGroup))
  const actionNodes = nodes.filter(node => node.kind === 'action' && node.action)
  if (!nodes.some(node => node.kind === 'start')) errors.push('流程至少需要一个开始节点')
  if (!actionNodes.length) errors.push('流程至少需要一个行为节点')
  // 单独的条件与组内的条件按相同规则校验；数量只从数据源读取，规则只保存阈值。
  const validateCondition = (condition, label) => {
    if (isQuantityCondition(condition)) {
      if (!condition.material?.trim()) errors.push(`${label}未选择材料`)
      if (condition.value == null || condition.value === '' || !Number.isFinite(Number(condition.value))) errors.push(`${label}缺少比较数量`)
      if (condition.type === 'teyvat_notebook_quantity') {
        if (!condition.recordId?.trim()) errors.push(`${label}未选择记事本记录来源`)
      } else if (!condition.account?.trim()) errors.push(`${label}未选择账号`)
      if (condition.type === 'genshin_bag_quantity' && (!condition.uid?.trim() || !condition.region?.trim())) errors.push(`${label}未选择原神角色和区服`)
    }
    if (condition.type === 'group_enabled' && (!condition.config?.trim() || !condition.group?.trim())) errors.push(`${label}未选择一条龙或配置组`)
    if (condition.type === 'weekday' && condition.weekdays?.length !== 1) errors.push(`${label}必须选择一个星期`)
  }
  conditionNodes.forEach((node, index) => {
    if (node.conditionGroup) {
      const items = node.conditionGroup.items || []
      if (!items.length) errors.push(`第 ${index + 1} 个条件组至少需要一个条件`)
      items.forEach((item, i) => validateCondition(item, `第 ${index + 1} 个条件组的第 ${i + 1} 项`))
    } else {
      validateCondition(node.condition, `第 ${index + 1} 个条件`)
    }
  })
  actionNodes.map(node => node.action).forEach((action, index) => {
    // 行为节点只检查统一的后继列表，历史成功或失败字段会在读取时合并到 next。
    if (action.type === 'start_one_long' && !String(action.target || '').trim()) errors.push(`第 ${index + 1} 个一条龙动作未填写目标`)
    if (action.type === 'start_groups' && !(action.groups || []).length) errors.push(`第 ${index + 1} 个启动配置组动作未选择配置组`)
    if (action.type === 'set_group_enabled' && (!String(action.config || '').trim() || !String(action.group || '').trim())) errors.push(`第 ${index + 1} 个配置组动作未选择一条龙或配置组`)
    if (action.type === 'set_all_groups_enabled' && !String(action.config || '').trim()) errors.push(`第 ${index + 1} 个全部配置组动作未选择一条龙`)
    if (action.type === 'set_collection_folder_enabled' && !String(action.folder || '').trim()) errors.push(`第 ${index + 1} 个采集文件夹动作未填写文件夹`)
    // 工坊动作必须指定脚本或队列及其 ID，避免空目标触发全部资源执行。
    if (action.type === 'run_workshop') {
      if (!['script', 'queue'].includes(action.workshopTargetType)) errors.push(`第 ${index + 1} 个工坊动作目标类型无效`)
      if (!String(action.workshopTargetId || '').trim()) errors.push(`第 ${index + 1} 个工坊动作未选择脚本或队列`)
    }
  })
  return errors
}

// 将编辑器模型提交给后端，兼容新增和更新两种接口返回格式。
const saveRule = async () => {
  if (!currentRule.value || saving.value) return false
  const errors = validateLocal(currentRule.value)
  if (errors.length) { message.warning(errors[0]); return false }
  saving.value = true
  try {
    const payload = clone(currentRule.value)
    syncLegacyArraysFromGraph(payload)
    const response = payload.id ? await apiMethods.updateAutomationRule(payload.id, payload) : await apiMethods.createAutomationRule(payload)
    const saved = normalizeRule(response?.data?.rule || response?.rule || response?.data || response || payload)
    if (!saved.id && payload.id) saved.id = payload.id
    // 回填服务端版本等字段，沿用刚提交的画布对象，保留节点选择和当前视野。
    Object.assign(currentRule.value, { ...saved, graph: currentRule.value.graph })
    lastSavedJson.value = JSON.stringify(currentRule.value)
    dirty.value = false
    const index = rules.value.findIndex(item => item.id === saved.id)
    if (index >= 0) rules.value.splice(index, 1, clone(saved))
    else rules.value.unshift(clone(saved))
    message.success('自动化规则已保存')
    return true
  } catch (error) {
    message.error(error?.error || error?.message || '保存自动化规则失败')
    return false
  } finally {
    saving.value = false
  }
}

// 草稿和已保存规则都提交当前画布做只读预览，无需先落库。
const previewRule = async () => {
  if (!currentRule.value || busy.value) return
  const rule = currentRule.value
  const definition = previewDefinition.value
  const isCurrent = () => currentRule.value === rule && previewDefinition.value === definition
  const errors = validateLocal(rule)
  clearPreview()
  previewLoading.value = true
  try {
    if (errors.length) {
      previewResult.value = { valid: false, errors }
      previewOpen.value = true
      return
    }
    const payload = clone(rule)
    syncLegacyArraysFromGraph(payload)
    const result = await apiMethods.previewAutomationRule(payload.id || 0, payload)
    // 新版本服务端按边 ID 返回命中路径；只有校验或请求异常才主动打开明细。
    if (!isCurrent()) return
    previewResult.value = result
    previewOpen.value = !previewRoute.value
  } catch (error) {
    if (!isCurrent()) return
    previewResult.value = { error: error?.error || error?.message || '服务端预览失败' }
    previewOpen.value = true
  } finally {
    previewLoading.value = false
  }
}

// 启动前自动保存新建或已修改规则，确保用户可以直接从当前流程进入一次性执行。
const runRule = async () => {
  if (!currentRule.value?.enabled || busy.value) return
  runLoading.value = true
  try {
    if ((!currentRule.value.id || dirty.value) && !(await saveRule())) return
    const response = await apiMethods.runAutomationRule(currentRule.value.id, {})
    const result = response?.data || response || {}
    if (result.status === 'skipped_false') message.info('条件未满足，未执行动作')
    else if (result.status === 'skipped_unknown') message.warning('条件数据未知，本次已跳过动作')
    else if (result.status === 'partial') message.warning('流程部分完成，请查看运行记录')
    else if (result.status === 'success') message.success('自动化流程已执行完成')
    else message.error('流程执行失败，请查看运行记录')
  } catch (error) {
    message.error(error?.error || error?.message || '提交自动化执行失败')
    // 后端会在动作失败后先写入运行记录，再返回错误，失败分支也要立即刷新记录。
  } finally {
    runLoading.value = false
    if (runsOpen.value) await loadRuns()
  }
}

// 删除规则前使用二次确认，删除后自动选择剩余规则或创建草稿。
const removeRule = rule => {
  if (busy.value) return
  Modal.confirm({ title: '删除自动化规则', content: `确定删除「${rule.name}」吗？`, okType: 'danger', onOk: async () => {
    try {
      if (rule.id) await apiMethods.deleteAutomationRule(rule.id)
      rules.value = rules.value.filter(item => item.id !== rule.id)
      if (currentRule.value?.id === rule.id) {
        // 删除已经确认，直接切换到下一条，避免取消二次提示后停留在已删除的规则。
        dirty.value = false
        if (rules.value.length) selectRule(rules.value[0])
        else await createRule(false)
      }
      message.success('自动化规则已删除')
    } catch (error) { message.error(error?.error || error?.message || '删除自动化规则失败') }
  } })
}

// 读取运行记录并打开抽屉，后端暂时没有记录时显示空列表。
const loadRuns = async () => {
  const id = currentRule.value?.id
  if (!id) { runs.value = []; return }
  const request = ++runsRequest
  runsLoading.value = true
  runsError.value = ''
  try {
    const items = unwrapList(await apiMethods.getAutomationRuns({ ruleId: id }))
    if (runsRequest === request) runs.value = items
  } catch (error) {
    if (runsRequest === request) runsError.value = error?.error || error?.message || '读取运行记录失败'
  } finally {
    if (runsRequest === request) runsLoading.value = false
  }
}
let runsRequest = 0
const openRuns = async () => { runs.value = []; runsOpen.value = true; await loadRuns() }

// 只重试运行记录中失败的动作，完成后刷新记录列表。
const retryRun = async item => {
  if (!item?.id || !currentRule.value?.enabled || busy.value) return
  retryingId.value = item.id
  try {
    const response = await apiMethods.retryAutomationRun(item.id)
    if (response?.data?.status === 'success') message.success('失败动作已重试成功')
    else message.warning('重试后仍有失败动作，请查看最新记录')
  } catch (error) {
    message.error(error?.error || error?.message || '重试失败动作失败')
  } finally {
    retryingId.value = null
    await loadRuns()
  }
}

// 初始化页面目录、规则和运行记录，避免各个面板重复发起请求。
// 对真正修改过的规则，在导航或浏览器刷新前保留离开确认。
const beforeUnload = event => {
  if (dirty.value) { event.preventDefault(); event.returnValue = '' }
}
onBeforeRouteLeave(() => !dirty.value || window.confirm('当前规则尚未保存，确定离开吗？'))
onMounted(async () => {
  window.addEventListener('beforeunload', beforeUnload)
  await Promise.all([loadCatalog(), loadRules()])
})
onBeforeUnmount(() => window.removeEventListener('beforeunload', beforeUnload))

// 暴露运行记录入口给后续首页快捷菜单或外部按钮。
defineExpose({ openRuns, saveRule, previewRule })
</script>

<style scoped>
/* 页面随视口伸缩，将标题和规则栏之外的高度全部分配给编辑器。 */
.automation-page {
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  height: 100vh;
  height: 100dvh;
  min-height: 480px;
  gap: 10px;
  padding: 12px 14px;
  color: #322e3c;
  background: radial-gradient(ellipse at top left, #ffe5ef, transparent 46%),
    radial-gradient(ellipse at top right, #e7eefa, transparent 56%), #f6f4f8;
}
/* 与采集管理一致的轻量标题卡，常用操作保留在一行。 */
.page-header { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; padding: 9px 14px; border: 1px solid #fff; border-radius: 16px; background: rgb(255 255 255 / 87%); box-shadow: 0 4px 18px rgb(73 45 66 / 6%); }
.page-identity, .header-actions, .action-group { display: flex; align-items: center; gap: 8px; }
.page-header h1 { margin: 0 0 0 2px; color: #352d3b; font-size: 21px; line-height: 1.25; }
.home-link, .page-icon { display: inline-grid; place-items: center; border-radius: 10px; }
.home-link { width: 28px; height: 32px; color: #766a76; }
.home-link:hover, .home-link:focus-visible { background: #fae9f0; color: #a73465; }
.page-icon { width: 34px; height: 34px; color: #fff; font-size: 18px; background: linear-gradient(145deg,#e276a4,#c74777); }
.header-actions, .action-group { flex-wrap: wrap; }
.rule-navigation { padding-right: 10px; border-right: 1px solid #e6dfe7; }
.rule-navigation :deep(.ant-btn) { border-color: transparent; box-shadow: none; background: transparent; }
.header-actions :deep(.ant-btn) { border-radius: 8px; }
.header-actions .run-button:not(:disabled) { color: #fff; background: #ad3d70; border-color: #ad3d70; }
.header-actions .run-button:not(:disabled):hover { background: #98325f; border-color: #98325f; }

/* 编辑器占满剩余区域；规则名可缩短，统计和帮助按钮随窗口换行。 */
.workspace {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  border: 1px solid #e5dfe8;
  border-radius: 14px;
  overflow: hidden;
  box-shadow: 0 5px 16px rgb(67 50 75 / 5%);
  background: #fff;
}
.rule-title-row { display: flex; flex-shrink: 0; flex-wrap: wrap; align-items: center; gap: 6px 9px; padding: 6px 14px; border-bottom: 1px solid #eae4eb; background: linear-gradient(100deg,#fff8fb,#fff 55%); }
.name-icon { color: #9d7289; }
.rule-name-input { flex: 0 1 340px; min-width: 0; border-color: transparent; font-size: 17px; font-weight: 650; }
.rule-name-input { background: transparent; }
.rule-name-input:hover, .rule-name-input:focus { border-color: #dfa0bc; background: white; }
.flow-summary { display: flex; align-items: center; gap: 12px; margin-left: auto; color: #64748b; font-size: 12px; }
/* 命中提示和退出入口随窗口换行，保持画布可见并允许继续拖动视野。 */
.preview-strip, .preview-summary, .preview-controls { display: flex; align-items: center; flex-wrap: wrap; gap: 6px 10px; }
.preview-strip { flex: none; justify-content: space-between; padding: 6px 14px; background: #f0f8f6; border-bottom: 1px solid #c5e5dc; }
.preview-summary { color: #375b52; font-size: 13px; }
.preview-summary strong { color: #155548; }
.route-key { display: inline-flex; gap: 6px; align-items: center; }
.route-key::before { content: ''; width: 19px; border-top: 4px solid #0f766e; }
.route-missed { color: #526071; }
.route-missed::before { border-top: 2px dashed #94a3b8; }
.dirty-label { color: #885706; background: #fff4d9; border-radius: 5px; padding: 1px 6px; font-size: 12px; }
.graph-help { width: min(300px, 75vw); color: #475569; }
.graph-help p { margin: 0 0 8px; }
.graph-help p:last-child { margin-bottom: 0; }

/* 抽屉自身处理长列表滚动，选择、复制和删除各有独立的键盘焦点。 */
.rule-sidebar { display: flex; flex-direction: column; gap: 12px; }
.rule-item { display: flex; align-items: center; gap: 4px; padding-right: 4px; border-bottom: 1px solid #eef2f7; }
.rule-item.active { border-radius: 8px; background: #fbeef4; }
.rule-item:not(.active):hover { background: #f8f7fa; }
.rule-item-select { display: flex; flex: 1; align-items: center; min-width: 0; gap: 9px; padding: 10px 6px; border: 0; color: inherit; text-align: left; background: transparent; cursor: pointer; }
.rule-status { width: 8px; height: 8px; flex: 0 0 8px; border-radius: 50%; background: #cbd5e1; }
.rule-status.enabled { background: #16a34a; }
.rule-item-main { display: flex; min-width: 0; flex-direction: column; gap: 3px; }
.rule-item-main strong { white-space: normal; overflow-wrap: anywhere; }
.rule-item-main small, .sidebar-footer { color: #64748b; font-size: 12px; }
.rule-item-actions, .sidebar-footer { display: flex; align-items: center; justify-content: space-between; }

/* 小屏保留画布的编辑高度，较矮的横屏可通过页面滚动到达工具。 */
@media (max-width: 760px) {
  .automation-page { min-height: 620px; padding: 8px; gap: 8px; }
  .page-header h1 { font-size: 20px; }
  .page-header { padding: 8px; gap: 6px; }
  .header-actions, .action-group { gap: 3px; }
  .rule-navigation { border: 0; padding: 0; }
  .header-actions :deep(.ant-btn) { padding-inline: 7px; }
  .rule-title-row { padding: 6px 8px; gap: 4px 8px; }
  .rule-name-input { flex: 1 1 150px; font-size: 15px; }
  .flow-summary { gap: 8px; }
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.automation-page) {
  color-scheme: dark;
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 12% 0%, rgba(10, 132, 255, 0.12), transparent 60%),
    linear-gradient(160deg, #12141b, #0b0c10 72%);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-solid: #1c1c1e;
  --abgi-surface-2: rgba(44, 44, 46, 0.8);
  --abgi-surface-hover: rgba(255, 255, 255, 0.09);
  --abgi-field: rgba(18, 18, 20, 0.78);
  --abgi-field-border: rgba(255, 255, 255, 0.2);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-border-strong: rgba(255, 255, 255, 0.26);
  --abgi-separator: rgba(255, 255, 255, 0.1);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-text-muted: #8e8e93;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #64b5ff;
  --abgi-accent-soft: rgba(10, 132, 255, 0.18);
  --abgi-success: #30d158;
  --abgi-warning: #ff9f0a;
  --abgi-danger: #ff453a;
  --abgi-glass-highlight: inset 0 1px 0 rgba(255, 255, 255, 0.1);
  --abgi-shadow: var(--abgi-glass-highlight), 0 10px 30px rgba(0, 0, 0, 0.32);
  --abgi-shadow-elevated: var(--abgi-glass-highlight), 0 20px 50px rgba(0, 0, 0, 0.48);
}
html[data-theme="dark"] .automation-page {
  background: var(--abgi-bg-gradient);
  color: var(--abgi-text);
}

html[data-theme="dark"] .automation-page :is(.page-header,.workspace) {
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
  color: var(--abgi-text);
}

html[data-theme="dark"] .automation-page :is(.rule-title-row,.preview-strip) {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-separator);
  color: var(--abgi-text);
}

html[data-theme="dark"] .automation-page :is(.page-header h1,.preview-summary strong,.rule-name-input) {
  color: var(--abgi-text);
}

html[data-theme="dark"] .automation-page :is(.home-link,.name-icon,.flow-summary,.preview-summary,.route-missed,.graph-help) {
  color: var(--abgi-text-secondary);
}

html[data-theme="dark"] .automation-page .rule-name-input:is(:hover,:focus) {
  background: var(--abgi-field);
  border-color: var(--abgi-field-border);
}

html[data-theme="dark"] .automation-page .header-actions .run-button:not(:disabled) {
  background: var(--abgi-accent);
  border-color: var(--abgi-accent);
  color: var(--abgi-text);
}

html[data-theme="dark"] .automation-page .header-actions .run-button:not(:disabled):hover {
  background: var(--abgi-accent);
  border-color: var(--abgi-accent-text);
  color: var(--abgi-text);
  box-shadow: var(--abgi-shadow);
}

html[data-theme="dark"] .automation-page .rule-item.active {
  background: var(--abgi-accent-soft);
  color: var(--abgi-accent-text);
}

html[data-theme="dark"] .automation-page .rule-item:not(.active):hover {
  background: var(--abgi-surface-hover);
}

html[data-theme="dark"] .automation-page :is(.rule-item,.rule-navigation) {
  border-color: var(--abgi-separator);
}

html[data-theme="dark"] .automation-page :is(.rule-item-main small,.sidebar-footer) {
  color: var(--abgi-text-secondary);
}

html[data-theme="dark"] .automation-page .rule-status {
  background: var(--abgi-text-muted);
}

html[data-theme="dark"] .automation-page .rule-status.enabled {
  background: var(--abgi-success);
}

html[data-theme="dark"] .automation-page :is(.home-link:hover,.home-link:focus-visible,.page-icon,.dirty-label) {
  background: var(--abgi-accent-soft);
  color: var(--abgi-accent-text);
  box-shadow: none;
}

html[data-theme="dark"] .automation-page :is(.route-key,.route-missed)::before {
  border-top-color: var(--abgi-text-secondary);
}

/* 操作帮助通过浮层挂载，使用独立选择器保留页面外层的文字色。 */
html[data-theme="dark"] .graph-help {
  color: var(--abgi-text-secondary);
}

/* 侧栏沿用独立选择器，适配现有导航容器。 */

/* Apple 主题：侧栏使用次级底色与冷蓝选中态。 */
html[data-theme="dark"] .rule-sidebar {
  background: var(--abgi-surface-2);
  color: var(--abgi-text);
}

html[data-theme="dark"] .rule-sidebar .rule-item {
  border-color: var(--abgi-separator);
  color: var(--abgi-text);
}

html[data-theme="dark"] .rule-sidebar .rule-item.active {
  background: var(--abgi-accent-soft);
  color: var(--abgi-accent-text);
}

html[data-theme="dark"] .rule-sidebar .rule-item:not(.active):hover {
  background: var(--abgi-surface-hover);
  color: var(--abgi-text);
}

html[data-theme="dark"] .rule-sidebar :is(.rule-item-main small,.sidebar-footer) {
  color: var(--abgi-text-secondary);
}

html[data-theme="dark"] .rule-sidebar .rule-status {
  background: var(--abgi-text-muted);
}

html[data-theme="dark"] .rule-sidebar .rule-status.enabled {
  background: var(--abgi-success);
}
</style>
