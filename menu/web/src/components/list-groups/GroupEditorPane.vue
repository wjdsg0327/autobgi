<template>
  <div class="group-editor-pane" :class="{ embedded }">
    <div v-if="!detail.detailGroupName.value" class="editor-empty-selection">
      <FolderOpenOutlined class="empty-icon" />
      <h3>选择一个配置组开始编辑</h3>
      <p>点击左侧配置组行即可查看和调整脚本项目、地图追踪、Shell 命令与配置组设置。</p>
    </div>

    <template v-else>
      <header class="editor-header">
        <div class="editor-title-wrap">
          <button
            v-if="showBack"
            type="button"
            class="editor-back-btn"
            aria-label="返回配置组列表"
            @click="emit('back')"
          >
            <ArrowLeftOutlined />
            <span>列表</span>
          </button>
          <div class="editor-title-meta">
            <h2 class="editor-title" :title="detail.detailGroupName.value">{{ detail.detailGroupName.value }}</h2>
            <span class="editor-subtitle">
              共 {{ detail.projectDetails.value.length }} 个项目 · 已启用 {{ enabledCount }} 个
              <template v-if="detail.detailDirty.value">
                · <strong class="dirty-dot">有未保存修改</strong>
              </template>
            </span>
          </div>
        </div>
        <div class="editor-header-actions">
          <a-tooltip title="从磁盘重新读取最新配置">
            <a-button size="small" :disabled="detail.detailLoading.value || detail.detailSaving.value" @click="detail.reloadProjectDetail">
              <ReloadOutlined :spin="detail.detailLoading.value" />
            </a-button>
          </a-tooltip>
          <a-button
            v-if="detail.detailDirty.value"
            size="small"
            :disabled="detail.detailSaving.value"
            @click="detail.resetAllDrafts"
          >
            放弃修改
          </a-button>
          <a-button
            type="primary"
            size="small"
            :loading="detail.detailSaving.value"
            :disabled="detail.detailLoading.value || !detail.detailLoaded.value"
            @click="detail.saveProjectDetail"
          >
            {{ detail.detailSaving.value ? '保存中...' : '保存全部' }}
          </a-button>
          <button
            v-if="!embedded"
            type="button"
            class="editor-close-btn"
            aria-label="关闭详情"
            :disabled="detail.detailSaving.value"
            @click="emit('close')"
          >
            <CloseOutlined />
          </button>
        </div>
      </header>

      <div class="editor-tabs" role="tablist" aria-label="配置组编辑内容">
        <button
          type="button"
          role="tab"
          :aria-selected="detail.detailTab.value === 'projects'"
          :class="{ active: detail.detailTab.value === 'projects' }"
          @click="detail.detailTab.value = 'projects'"
        >
          脚本与项目 <span class="tab-badge">{{ detail.projectDetails.value.length }}</span>
        </button>
        <button
          type="button"
          role="tab"
          :aria-selected="detail.detailTab.value === 'settings'"
          :class="{ active: detail.detailTab.value === 'settings' }"
          @click="detail.detailTab.value = 'settings'"
        >
          配置组设置
          <span v-if="Object.keys(detail.detailConfigErrors.value).length" class="tab-badge warn">待检查</span>
        </button>
      </div>

      <div class="editor-body" :inert="detail.detailSaving.value || undefined" :aria-busy="detail.detailSaving.value">
        <div v-if="detail.detailLoading.value" class="editor-state">
          <a-spin />
          <span>正在加载配置组详情...</span>
        </div>

        <div v-else-if="detail.detailError.value" class="editor-state error" role="alert">
          <p>{{ detail.detailError.value }}</p>
          <a-button type="primary" size="small" @click="detail.reloadProjectDetail">重新加载</a-button>
        </div>

        <template v-else-if="detail.detailLoaded.value">
          <a-alert
            v-if="detail.detailConflict.value"
            type="warning"
            show-icon
            class="editor-conflict-alert"
            message="配置文件已被外部修改，当前草稿尚未保存。请重新加载后再编辑。"
          >
            <template #action>
              <a-button size="small" @click="detail.reloadProjectDetail">重新加载</a-button>
            </template>
          </a-alert>

          <!-- 页签一：脚本项目 -->
          <section v-show="detail.detailTab.value === 'projects'" class="projects-tab-panel">
            <!-- 添加项目栏 -->
            <div class="add-project-bar">
              <a-select v-model:value="addType" class="add-type-select" :options="addTypeOptions" />

              <template v-if="addType === 'Javascript'">
                <a-select
                  v-model:value="detail.selectedJsScript.value"
                  show-search
                  allow-clear
                  class="add-resource-select"
                  placeholder="搜索并选择本地 JS 脚本"
                  :filter-option="detail.filterSelectOption"
                  :loading="detail.jsScriptLoading.value"
                  @focus="detail.loadJsScripts()"
                >
                  <a-select-option v-for="script in detail.jsScriptOptions.value" :key="script.name" :value="script.name" :label="script.label">
                    {{ script.label }}
                  </a-select-option>
                </a-select>
                <a-button type="primary" :disabled="!detail.selectedJsScript.value" @click="handleAddJs">
                  <PlusOutlined /> 添加 JS
                </a-button>
              </template>

              <template v-else-if="addType === 'Pathing'">
                <button
                  type="button"
                  class="pathing-pick-btn"
                  :disabled="detail.pathingLoading.value"
                  @click="detail.openPathingDrawer"
                >
                  <CompassOutlined />
                  <span>{{ detail.pathingLoading.value ? '读取路线中...' : '从本地路线树勾选' }}</span>
                  <span v-if="detail.checkedPathingRoutes.value.length > 0" class="route-badge">
                    已选 {{ detail.checkedPathingRoutes.value.length }}
                  </span>
                </button>
                <a-button
                  type="primary"
                  :disabled="detail.checkedPathingRoutes.value.length === 0"
                  @click="handleAddPathing"
                >
                  <PlusOutlined /> 添加路线
                </a-button>
              </template>

              <template v-else-if="addType === 'Shell'">
                <a-input
                  v-model:value="newShellCommand"
                  class="add-resource-select"
                  placeholder="输入 Shell 命令（添加后可展开编辑多行脚本）"
                  @pressEnter="handleAddShell"
                />
                <a-button type="primary" @click="handleAddShell">
                  <PlusOutlined /> 添加 Shell
                </a-button>
              </template>

              <template v-else-if="addType === 'KeyMouse'">
                <a-select
                  v-model:value="detail.selectedKeyMouseScript.value"
                  show-search
                  allow-clear
                  class="add-resource-select"
                  placeholder="选择本地键鼠脚本（User/KeyMouseScript）"
                  :filter-option="detail.filterSelectOption"
                  :loading="detail.keyMouseLoading.value"
                  @focus="detail.loadKeyMouseScripts()"
                >
                  <a-select-option v-for="km in detail.keyMouseOptions.value" :key="km.name" :value="km.name" :label="km.label">
                    {{ km.label }}
                  </a-select-option>
                </a-select>
                <a-button type="primary" :disabled="!detail.selectedKeyMouseScript.value" @click="handleAddKeyMouse">
                  <PlusOutlined /> 添加键鼠
                </a-button>
              </template>
            </div>

            <!-- 项目过滤与批量操作栏 -->
            <div v-if="detail.projectDetails.value.length > 0" class="project-filter-bar">
              <a-input
                v-model:value="projectKeyword"
                allow-clear
                size="small"
                class="project-search-input"
                placeholder="筛选项目名称、目录或命令..."
              >
                <template #prefix><SearchOutlined /></template>
              </a-input>
              <a-select v-model:value="projectTypeFilter" size="small" class="project-filter-select" :options="typeFilterOptions" />
              <a-select v-model:value="projectStatusFilter" size="small" class="project-filter-select" :options="statusFilterOptions" />
              <div class="project-batch-actions">
                <a-checkbox
                  :checked="allFilteredSelected"
                  :indeterminate="someFilteredSelected && !allFilteredSelected"
                  @change="toggleSelectAllFiltered"
                >
                  全选
                </a-checkbox>
                <template v-if="selectedProjectUids.length > 0">
                  <a-button size="small" @click="batchEnable('Enabled')">启用 ({{ selectedProjectUids.length }})</a-button>
                  <a-button size="small" @click="batchEnable('Disabled')">停用</a-button>
                  <a-popconfirm title="确认删除所选项目？" ok-text="删除" cancel-text="取消" @confirm="batchDelete">
                    <a-button size="small" danger>删除</a-button>
                  </a-popconfirm>
                </template>
              </div>
            </div>

            <div v-if="detail.projectDetails.value.length === 0" class="projects-empty">
              <InboxOutlined class="empty-icon" />
              <p>当前配置组还没有项目，可在上方添加 JS 脚本、地图追踪、Shell 或键鼠脚本。</p>
            </div>

            <div v-else-if="filteredProjects.length === 0" class="projects-empty">
              <p>没有符合筛选条件的项目</p>
              <a-button size="small" @click="resetProjectFilters">清空筛选</a-button>
            </div>

            <!-- 紧凑项目列表 -->
            <div v-else class="project-compact-list">
              <div
                v-for="item in filteredProjects"
                :key="item.proj._uid"
                class="project-item"
                :class="{
                  disabled: item.proj.status === 'Disabled',
                  expanded: expandedUids.has(item.proj._uid),
                  dragging: dragState.uid === item.proj._uid,
                  'drag-over': dragState.overUid === item.proj._uid && dragState.uid !== item.proj._uid
                }"
                :draggable="canDragProjects"
                @dragstart="onDragStart($event, item.proj._uid)"
                @dragenter.prevent="dragState.overUid = item.proj._uid"
                @dragover.prevent="dragState.overUid = item.proj._uid"
                @drop.prevent="onDrop(item.proj._uid)"
                @dragend="clearDrag"
              >
                <div class="project-item-row" @click="toggleExpand(item.proj._uid)">
                  <div class="project-row-left" @click.stop>
                    <a-checkbox
                      :checked="selectedUidSet.has(item.proj._uid)"
                      @change="toggleSelectProject(item.proj._uid)"
                    />
                    <span v-if="canDragProjects" class="drag-handle" title="拖动调整执行顺序"><HolderOutlined /></span>
                    <span class="project-order">#{{ item.realIndex + 1 }}</span>
                  </div>

                  <div class="project-row-main">
                    <div class="project-title-line">
                      <span class="type-pill" :class="`type-${item.proj.type.toLowerCase()}`">{{ typeLabel(item.proj.type) }}</span>
                      <strong class="project-name" :title="item.proj.name">{{ projectDisplayName(item.proj) }}</strong>
                    </div>
                    <div class="project-meta-line">
                      <span v-if="item.proj.type === 'Pathing'" class="mono-sub">{{ item.proj.folderName || '根目录' }}</span>
                      <span v-else-if="item.proj.type === 'Javascript'" class="mono-sub">{{ item.proj.folderName }}</span>
                      <span v-else-if="item.proj.type === 'Shell'" class="mono-sub">Shell 命令</span>
                      <span v-if="item.proj.runNum > 1" class="meta-chip">{{ item.proj.runNum }} 次</span>
                      <span v-if="item.proj.schedule && item.proj.schedule !== 'Daily'" class="meta-chip">{{ item.proj.schedule }}</span>
                    </div>
                  </div>

                  <div class="project-row-right" @click.stop>
                    <a-switch
                      size="small"
                      :checked="item.proj.status !== 'Disabled'"
                      @change="val => { item.proj.status = val ? 'Enabled' : 'Disabled' }"
                    />
                    <button
                      type="button"
                      class="icon-tool-btn"
                      title="上移"
                      :disabled="item.realIndex === 0"
                      @click="detail.moveProject(item.realIndex, item.realIndex - 1)"
                    >
                      <ArrowUpOutlined />
                    </button>
                    <button
                      type="button"
                      class="icon-tool-btn"
                      title="下移"
                      :disabled="item.realIndex === detail.projectDetails.value.length - 1"
                      @click="detail.moveProject(item.realIndex, item.realIndex + 1)"
                    >
                      <ArrowDownOutlined />
                    </button>
                    <button
                      type="button"
                      class="icon-tool-btn"
                      title="复制节点"
                      @click="handleDuplicate(item.proj._uid)"
                    >
                      <CopyOutlined />
                    </button>
                    <a-popconfirm title="确认从配置组移除此项目？" ok-text="移除" cancel-text="取消" @confirm="detail.removeProject(item.proj._uid)">
                      <button type="button" class="icon-tool-btn danger" title="移除节点">
                        <DeleteOutlined />
                      </button>
                    </a-popconfirm>
                    <button
                      type="button"
                      class="icon-tool-btn"
                      :title="expandedUids.has(item.proj._uid) ? '收起参数' : '展开编辑'"
                      @click="toggleExpand(item.proj._uid)"
                    >
                      <UpOutlined v-if="expandedUids.has(item.proj._uid)" />
                      <DownOutlined v-else />
                    </button>
                  </div>
                </div>

                <!-- 展开后的详细属性与参数面板 -->
                <div v-if="expandedUids.has(item.proj._uid)" class="project-item-detail">
                  <div v-if="item.proj.type === 'Shell'" class="detail-field-block">
                    <label class="detail-label">Shell 命令内容</label>
                    <a-textarea
                      v-model:value="item.proj.name"
                      :auto-size="{ minRows: 3, maxRows: 10 }"
                      spellcheck="false"
                      placeholder="输入要执行的命令或脚本内容"
                      class="shell-textarea"
                    />
                  </div>

                  <div class="detail-common-grid">
                    <div class="detail-field-block">
                      <label class="detail-label">执行次数</label>
                      <a-input-number v-model:value="item.proj.runNum" size="small" :min="1" :precision="0" style="width: 100%" />
                    </div>
                    <div class="detail-field-block">
                      <label class="detail-label">执行周期</label>
                      <a-auto-complete
                        v-model:value="item.proj.schedule"
                        size="small"
                        :options="scheduleOptions"
                        placeholder="Daily / Cron"
                        style="width: 100%"
                      />
                    </div>
                    <div v-if="item.proj.type === 'Javascript'" class="detail-field-block switch-block">
                      <label class="detail-label">允许脚本通知</label>
                      <a-switch v-model:checked="item.proj.allowJsNotification" size="small" />
                    </div>
                  </div>

                  <!-- JS 脚本完整参数编辑（复用 FlowScriptParameters 保证与编排页一致） -->
                  <div v-if="item.proj.type === 'Javascript'" class="js-params-box">
                    <FlowScriptParameters
                      :project="item.proj"
                      :labels="detail.detailSettingsLabels.value[item.proj.folderName]"
                      @change="(key, val) => setJsParam(item.proj, key, val)"
                    />
                  </div>
                </div>
              </div>
            </div>
          </section>

          <!-- 页签二：配置组设置 -->
          <section v-show="detail.detailTab.value === 'settings'" class="settings-tab-panel">
            <GroupSettingsEditor
              v-model="detail.groupConfigDraft.value"
              :original-value="detail.groupConfigOriginal.value"
              :disabled="detail.detailSaving.value"
              :errors="detail.detailConfigErrors.value"
              :group-name="detail.detailGroupName.value"
              :available-groups="availableGroups"
              @copied="emit('copied', $event)"
            />
          </section>
        </template>
      </div>
    </template>

    <!-- 本地路线选择抽屉 -->
    <a-drawer
      v-model:open="detail.pathingDrawerOpen.value"
      title="选择本地地图追踪路线"
      :placement="detail.pathingDrawerPlacement.value"
      :width="detail.pathingDrawerWidth.value"
      :height="detail.pathingDrawerHeight.value"
      class="pathing-drawer"
    >
      <div class="pathing-drawer-body">
        <a-input
          v-model:value="detail.pathingSearchInput.value"
          placeholder="搜索文件夹或 JSON 文件"
          allow-clear
          class="pathing-search"
        />
        <div class="pathing-drawer-meta">
          <span>来自 User\AutoPathing</span>
          <span>{{ detail.checkedPathingRoutes.value.length }} 条待添加</span>
        </div>
        <div v-if="detail.pathingLoading.value" class="pathing-drawer-empty">正在读取本地路线...</div>
        <div v-else-if="detail.pathingTreeData.value.length === 0" class="pathing-drawer-empty">未找到本地路线 JSON</div>
        <a-tree
          v-else
          v-model:checkedKeys="detail.checkedPathingKeys.value"
          :expandedKeys="detail.activePathingExpandedKeys.value"
          checkable
          :height="detail.pathingTreeHeight.value"
          :virtual="true"
          :autoExpandParent="Boolean(detail.pathingSearch.value)"
          :tree-data="detail.pathingTreeData.value"
          :selectable="false"
          class="pathing-tree"
          @check="detail.onPathingTreeCheck"
          @expand="detail.onPathingTreeExpand"
        />
      </div>
      <template #footer>
        <div class="pathing-drawer-footer">
          <a-button @click="detail.clearPathingSelection">清空</a-button>
          <a-button type="primary" :disabled="detail.checkedPathingRoutes.value.length === 0" @click="detail.confirmPathingDrawer">
            选好了（{{ detail.checkedPathingRoutes.value.length }}）
          </a-button>
        </div>
      </template>
    </a-drawer>

    <!-- 自定义 JSON 参数弹窗 -->
    <a-modal
      v-model:open="jsonParamModal.open"
      title="编辑脚本参数"
      ok-text="应用"
      cancel-text="取消"
      @ok="applyCustomParam"
    >
      <div class="json-param-form">
        <label>
          <span>参数名</span>
          <a-input v-model:value="jsonParamModal.name" :disabled="jsonParamModal.existing" placeholder="输入参数键名" />
        </label>
        <label>
          <span>JSON 值</span>
          <a-textarea v-model:value="jsonParamModal.text" :rows="5" placeholder='例如 "文本"、true、3 或 ["选项"]' />
        </label>
        <p v-if="jsonParamModal.error" class="json-param-error">{{ jsonParamModal.error }}</p>
      </div>
    </a-modal>
  </div>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import {
  ArrowDownOutlined,
  ArrowLeftOutlined,
  ArrowUpOutlined,
  CloseOutlined,
  CompassOutlined,
  CopyOutlined,
  DeleteOutlined,
  DownOutlined,
  FolderOpenOutlined,
  HolderOutlined,
  InboxOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
  UpOutlined
} from '@ant-design/icons-vue'
import GroupSettingsEditor from './GroupSettingsEditor.vue'
import FlowScriptParameters from '../orchestration/FlowScriptParameters.vue'

const props = defineProps({
  detail: { type: Object, required: true },
  embedded: { type: Boolean, default: false },
  showBack: { type: Boolean, default: false },
  availableGroups: { type: Array, default: () => [] }
})

const emit = defineEmits(['back', 'close', 'copied'])

const addType = ref('Javascript')
const newShellCommand = ref('')
const addTypeOptions = [
  { value: 'Javascript', label: 'JS 脚本' },
  { value: 'Pathing', label: '地图追踪' },
  { value: 'Shell', label: 'Shell 命令' },
  { value: 'KeyMouse', label: '键鼠脚本' }
]

const scheduleOptions = [
  { value: 'Daily', label: 'Daily（每天）' },
  { value: 'EveryTwoDays', label: 'EveryTwoDays（每两天）' },
  { value: 'Monday', label: 'Monday（每周一）' },
  { value: 'Weekly', label: 'Weekly（每周）' }
]

const projectKeyword = ref('')
const projectTypeFilter = ref('all')
const projectStatusFilter = ref('all')
const typeFilterOptions = [
  { value: 'all', label: '全部类型' },
  { value: 'Javascript', label: 'JS 脚本' },
  { value: 'Pathing', label: '地图追踪' },
  { value: 'Shell', label: 'Shell' },
  { value: 'KeyMouse', label: '键鼠' }
]
const statusFilterOptions = [
  { value: 'all', label: '全部状态' },
  { value: 'Enabled', label: '已启用' },
  { value: 'Disabled', label: '已停用' }
]

const expandedUids = ref(new Set())
const selectedProjectUids = ref([])
const dragState = reactive({ uid: null, overUid: null })

const selectedUidSet = computed(() => new Set(selectedProjectUids.value))
const enabledCount = computed(() => props.detail.projectDetails.value.filter(p => p.status !== 'Disabled').length)

const canDragProjects = computed(() => (
  !projectKeyword.value.trim() &&
  projectTypeFilter.value === 'all' &&
  projectStatusFilter.value === 'all'
))

const filteredProjects = computed(() => {
  const kw = projectKeyword.value.trim().toLowerCase()
  return props.detail.projectDetails.value
    .map((proj, realIndex) => ({ proj, realIndex }))
    .filter(({ proj }) => {
      if (projectTypeFilter.value !== 'all' && proj.type !== projectTypeFilter.value) return false
      if (projectStatusFilter.value !== 'all' && proj.status !== projectStatusFilter.value) return false
      if (kw) {
        const text = `${proj.name || ''} ${proj.folderName || ''}`.toLowerCase()
        if (!text.includes(kw)) return false
      }
      return true
    })
})

const allFilteredSelected = computed(() => (
  filteredProjects.value.length > 0 &&
  filteredProjects.value.every(item => selectedUidSet.value.has(item.proj._uid))
))
const someFilteredSelected = computed(() => (
  filteredProjects.value.some(item => selectedUidSet.value.has(item.proj._uid))
))

watch(() => props.detail.detailGroupName.value, () => {
  expandedUids.value = new Set()
  selectedProjectUids.value = []
  projectKeyword.value = ''
  projectTypeFilter.value = 'all'
  projectStatusFilter.value = 'all'
})

const typeLabel = (type) => ({
  Javascript: 'JS',
  Pathing: '追踪',
  Shell: 'Shell',
  KeyMouse: '键鼠'
}[type] || type)

const projectDisplayName = (proj) => {
  if (proj.type === 'Shell') {
    const firstLine = String(proj.name || '').split(/\r?\n/)[0].trim()
    return firstLine || '（空命令）'
  }
  return proj.name || proj.folderName || '未命名项目'
}

const toggleExpand = (uid) => {
  const next = new Set(expandedUids.value)
  if (next.has(uid)) next.delete(uid)
  else next.add(uid)
  expandedUids.value = next
}

const toggleSelectProject = (uid) => {
  if (selectedUidSet.value.has(uid)) {
    selectedProjectUids.value = selectedProjectUids.value.filter(id => id !== uid)
  } else {
    selectedProjectUids.value = [...selectedProjectUids.value, uid]
  }
}

const toggleSelectAllFiltered = (e) => {
  const filteredIds = filteredProjects.value.map(i => i.proj._uid)
  if (e.target.checked) {
    selectedProjectUids.value = [...new Set([...selectedProjectUids.value, ...filteredIds])]
  } else {
    const removeSet = new Set(filteredIds)
    selectedProjectUids.value = selectedProjectUids.value.filter(id => !removeSet.has(id))
  }
}

const resetProjectFilters = () => {
  projectKeyword.value = ''
  projectTypeFilter.value = 'all'
  projectStatusFilter.value = 'all'
}

const batchEnable = (status) => {
  props.detail.batchSetProjectStatus(selectedProjectUids.value, status)
}

const batchDelete = () => {
  props.detail.batchRemoveProjects(selectedProjectUids.value)
  selectedProjectUids.value = []
}

const handleAddJs = async () => {
  const uid = await props.detail.addJsProject()
  if (uid) expandedUids.value = new Set([...expandedUids.value, uid])
}

const handleAddPathing = async () => {
  await props.detail.addPathingProjects()
}

const handleAddShell = () => {
  const uid = props.detail.addShellProject(newShellCommand.value)
  newShellCommand.value = ''
  if (uid) expandedUids.value = new Set([...expandedUids.value, uid])
}

const handleAddKeyMouse = async () => {
  await props.detail.addKeyMouseProject()
}

const handleDuplicate = (uid) => {
  const copyUid = props.detail.duplicateProject(uid)
  if (copyUid) expandedUids.value = new Set([...expandedUids.value, copyUid])
}

// 拖拽排序
const onDragStart = (event, uid) => {
  if (!canDragProjects.value) return
  dragState.uid = uid
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', uid)
  }
}

const onDrop = (targetUid) => {
  if (!dragState.uid || dragState.uid === targetUid) return
  const fromIdx = props.detail.projectDetails.value.findIndex(p => p._uid === dragState.uid)
  const toIdx = props.detail.projectDetails.value.findIndex(p => p._uid === targetUid)
  props.detail.moveProject(fromIdx, toIdx)
  clearDrag()
}

const clearDrag = () => {
  dragState.uid = null
  dragState.overUid = null
}

// JS 脚本参数渲染与修改
const getJsSchemaState = (folderName) => (
  props.detail.jsSchemaCache.value[folderName] || { loading: false, loaded: false, error: '', fields: [] }
)

const getJsParamFields = (proj) => {
  const settings = proj.jsScriptSettingsObject && typeof proj.jsScriptSettingsObject === 'object'
    ? proj.jsScriptSettingsObject
    : {}
  const schemaFields = getJsSchemaState(proj.folderName).fields || []
  const labelsMap = props.detail.detailSettingsLabels.value[proj.folderName] || {}
  const definitions = new Map()

  for (const item of schemaFields) {
    if (item?.name && item.type !== 'separator') {
      definitions.set(item.name, item)
    }
  }
  for (const [key, item] of Object.entries(labelsMap)) {
    if (!definitions.has(key) && item?.type !== 'separator') {
      definitions.set(key, { ...item, name: key })
    }
  }
  for (const key of Object.keys(settings)) {
    if (!definitions.has(key)) definitions.set(key, { name: key })
  }

  return Array.from(definitions.values(), item => {
    const value = Object.hasOwn(settings, item.name) ? settings[item.name] : item.default
    const type = item.type || (typeof value === 'boolean' ? 'checkbox' : '')
    const choices = type === 'cascade-select' ? Object.values(item.cascadeOptions || {}).flat() : (item.options || [])
    const options = [...new Set(choices.filter(opt => typeof opt === 'string'))].map(opt => ({ value: opt, label: opt }))
    const label = String(item.label || item.name).trim().replace(/^#+\s*/, '')
    return { name: item.name, type, value, options, label }
  })
}

const setJsParam = (proj, key, val) => {
  if (!proj.jsScriptSettingsObject || typeof proj.jsScriptSettingsObject !== 'object') {
    proj.jsScriptSettingsObject = {}
  }
  proj.jsScriptSettingsObject[key] = val
}

const jsonParamModal = reactive({
  open: false,
  targetProj: null,
  existing: false,
  name: '',
  text: '',
  error: ''
})

const openCustomParamModal = (proj, field) => {
  jsonParamModal.targetProj = proj
  jsonParamModal.existing = Boolean(field)
  jsonParamModal.name = field?.name || ''
  jsonParamModal.text = field ? JSON.stringify(field.value, null, 2) : '""'
  jsonParamModal.error = ''
  jsonParamModal.open = true
}

const applyCustomParam = () => {
  const key = jsonParamModal.name.trim()
  if (!key) {
    jsonParamModal.error = '请输入参数名'
    return
  }
  try {
    const parsed = JSON.parse(jsonParamModal.text)
    setJsParam(jsonParamModal.targetProj, key, parsed)
    jsonParamModal.open = false
  } catch {
    jsonParamModal.error = 'JSON 格式无效，请检查引号或括号'
  }
}
</script>

<style scoped>
.group-editor-pane {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: #fff;
  color: #46374b;
}

.group-editor-pane.embedded {
  border-radius: 18px;
  border: 1px solid #f0dfea;
  box-shadow: 0 12px 32px rgba(154, 83, 128, 0.08);
  overflow: hidden;
}

.editor-empty-selection {
  margin: auto;
  padding: 48px 24px;
  text-align: center;
  color: #8b788a;
  max-width: 360px;
}

.editor-empty-selection .empty-icon {
  font-size: 38px;
  color: #eb7ab3;
  margin-bottom: 12px;
}

.editor-empty-selection h3 {
  margin: 0 0 8px;
  font-size: 17px;
  color: #513e54;
}

.editor-empty-selection p {
  margin: 0;
  font-size: 13px;
  line-height: 1.65;
}

.editor-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 14px 18px;
  background: linear-gradient(135deg, #fff6fb 0%, #fff 100%);
  border-bottom: 1px solid #f3e4ee;
  flex-shrink: 0;
}

.editor-title-wrap {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.editor-back-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  border: 1px solid #ecd5e3;
  background: #fff;
  color: #6d4f67;
  border-radius: 8px;
  padding: 5px 10px;
  font-size: 12px;
  cursor: pointer;
  flex-shrink: 0;
}

.editor-title-meta { min-width: 0; }
.editor-title {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
  color: #463249;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.editor-subtitle {
  display: block;
  font-size: 12px;
  color: #8e798d;
  margin-top: 2px;
}

.dirty-dot { color: #d63384; font-weight: 600; }

.editor-header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.editor-close-btn {
  border: none;
  background: transparent;
  color: #8b788a;
  width: 28px;
  height: 28px;
  border-radius: 8px;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.editor-close-btn:hover { background: #f8e8f2; color: #513e54; }

.editor-tabs {
  display: flex;
  gap: 6px;
  padding: 10px 18px 0;
  background: #fffafd;
  border-bottom: 1px solid #f2e4ed;
  flex-shrink: 0;
}

.editor-tabs button {
  border: 0;
  background: transparent;
  padding: 8px 14px 10px;
  font-size: 13px;
  font-weight: 600;
  color: #887386;
  cursor: pointer;
  border-bottom: 2px solid transparent;
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.editor-tabs button.active {
  color: #d63384;
  border-bottom-color: #ec5ea2;
}

.tab-badge {
  font-size: 11px;
  padding: 1px 7px;
  border-radius: 999px;
  background: #f5e8f1;
  color: #7c5e75;
}

.tab-badge.warn {
  background: #fff1f0;
  color: #cf1322;
}

.editor-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 16px 18px;
  background: #fcf8fb;
}

.editor-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 48px 16px;
  color: #8b788a;
}

.editor-conflict-alert { margin-bottom: 14px; }

.add-project-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  padding: 12px;
  background: #fff;
  border: 1px solid #f0dfea;
  border-radius: 12px;
  margin-bottom: 12px;
}

.add-type-select { width: 118px; flex-shrink: 0; }
.add-resource-select { flex: 1; min-width: 180px; }

.pathing-pick-btn {
  flex: 1;
  min-width: 180px;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  border: 1px solid #e6d2e0;
  background: #fff8fc;
  color: #c0397b;
  border-radius: 8px;
  padding: 5px 12px;
  cursor: pointer;
  font-size: 13px;
  font-weight: 500;
}

.route-badge {
  margin-left: auto;
  background: #ec5ea2;
  color: #fff;
  font-size: 11px;
  padding: 1px 8px;
  border-radius: 999px;
}

.project-filter-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}

.project-search-input { flex: 1; min-width: 160px; }
.project-filter-select { width: 108px; }
.project-batch-actions { display: flex; align-items: center; gap: 6px; margin-left: auto; }

.projects-empty {
  text-align: center;
  padding: 42px 16px;
  color: #8b788a;
  background: #fff;
  border: 1px dashed #e9d6e4;
  border-radius: 12px;
}

.projects-empty .empty-icon { font-size: 32px; color: #d9a7c4; margin-bottom: 8px; }

.project-compact-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.project-item {
  background: #fff;
  border: 1px solid #eee0ea;
  border-radius: 12px;
  transition: border-color 0.15s, box-shadow 0.15s;
}

.project-item.disabled { opacity: 0.68; }
.project-item.expanded { border-color: #eba8ca; box-shadow: 0 6px 18px rgba(214, 51, 132, 0.08); }
.project-item.dragging { opacity: 0.45; }
.project-item.drag-over { border-color: #ec5ea2; box-shadow: 0 0 0 2px rgba(236, 94, 162, 0.18); }

.project-item-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  cursor: pointer;
}

.project-row-left {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.drag-handle { color: #b59eb1; cursor: grab; display: inline-flex; }
.project-order { font-size: 12px; font-weight: 700; color: #9c7f96; min-width: 24px; }

.project-row-main { flex: 1; min-width: 0; }
.project-title-line { display: flex; align-items: center; gap: 6px; min-width: 0; }

.type-pill {
  font-size: 11px;
  font-weight: 600;
  padding: 1px 7px;
  border-radius: 6px;
  flex-shrink: 0;
}
.type-javascript { background: #fff7e6; color: #d46b08; }
.type-pathing { background: #e6f7ff; color: #096dd9; }
.type-shell { background: #f6ffed; color: #389e0d; }
.type-keymouse { background: #f9f0ff; color: #722ed1; }

.project-name {
  font-size: 13px;
  color: #463249;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.project-meta-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 3px;
}

.mono-sub {
  font-size: 11px;
  color: #937d90;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 320px;
}

.meta-chip {
  font-size: 11px;
  color: #7c5e75;
  background: #f5ebf2;
  padding: 0 6px;
  border-radius: 4px;
}

.project-row-right {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.icon-tool-btn {
  border: 0;
  background: transparent;
  color: #8b788a;
  width: 26px;
  height: 26px;
  border-radius: 6px;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.icon-tool-btn:hover:not(:disabled) { background: #f7eaf2; color: #463249; }
.icon-tool-btn:disabled { opacity: 0.35; cursor: default; }
.icon-tool-btn.danger:hover { background: #fff1f0; color: #cf1322; }

.project-item-detail {
  padding: 12px 14px 14px;
  border-top: 1px solid #f4e8f0;
  background: #fffbfe;
  border-radius: 0 0 12px 12px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.detail-common-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
  gap: 10px;
  align-items: end;
}

.detail-field-block { display: flex; flex-direction: column; gap: 4px; }
.detail-field-block.switch-block { flex-direction: row; align-items: center; justify-content: space-between; padding-bottom: 4px; }
.detail-label { font-size: 12px; font-weight: 600; color: #6e596d; }
.shell-textarea { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 12px; }

.js-params-box {
  border: 1px solid #f0dfea;
  border-radius: 10px;
  padding: 10px 12px;
  background: #fff;
}

.js-params-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  font-weight: 600;
  color: #6b5369;
  margin-bottom: 8px;
}

.js-params-loading, .js-params-empty { font-size: 12px; color: #968193; padding: 6px 0; }
.js-params-list { display: flex; flex-direction: column; gap: 8px; }
.js-param-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(160px, 48%);
  gap: 10px;
  align-items: center;
}
.js-param-label { font-size: 12px; color: #594756; overflow-wrap: anywhere; }
.js-param-control { min-width: 0; }

.pathing-drawer-body { display: flex; flex-direction: column; gap: 10px; }
.pathing-drawer-meta { display: flex; justify-content: space-between; font-size: 12px; color: #8b788a; }
.pathing-drawer-empty { text-align: center; padding: 36px 0; color: #998395; }
.pathing-drawer-footer { display: flex; justify-content: flex-end; gap: 8px; }

.json-param-form { display: flex; flex-direction: column; gap: 10px; }
.json-param-form label { display: flex; flex-direction: column; gap: 4px; font-size: 12px; font-weight: 600; }
.json-param-error { margin: 0; color: #cf1322; font-size: 12px; }

@media (max-width: 640px) {
  .editor-header { flex-wrap: wrap; padding: 12px 14px; }
  .editor-body { padding: 12px 14px; }
  .js-param-row { grid-template-columns: minmax(0, 1fr); }
  .project-item-row { flex-wrap: wrap; }
  .project-row-right { width: 100%; justify-content: flex-end; }
}
</style>

<style>
html[data-theme="dark"] .group-editor-pane { background: var(--abgi-surface, rgba(22, 32, 58, 0.85)); color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .group-editor-pane.embedded { border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); }
html[data-theme="dark"] .group-editor-pane .editor-header { background: var(--abgi-surface-2, rgba(24, 35, 62, 0.85)); border-bottom-color: var(--abgi-separator, rgba(160, 185, 235, 0.16)); }
html[data-theme="dark"] .group-editor-pane .editor-title { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .group-editor-pane .editor-subtitle,
html[data-theme="dark"] .group-editor-pane .editor-empty-selection { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .group-editor-pane .editor-empty-selection h3 { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .group-editor-pane .editor-tabs { background: rgba(20, 30, 54, 0.72); border-bottom-color: var(--abgi-separator, rgba(160, 185, 235, 0.16)); }
html[data-theme="dark"] .group-editor-pane .editor-tabs button { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .group-editor-pane .editor-tabs button.active { color: #60a5fa; border-bottom-color: #60a5fa; }
html[data-theme="dark"] .group-editor-pane .tab-badge { background: rgba(147, 197, 253, 0.16); color: #bfdbfe; }
html[data-theme="dark"] .group-editor-pane .editor-body { background: transparent; }
html[data-theme="dark"] .group-editor-pane .add-project-bar,
html[data-theme="dark"] .group-editor-pane .project-item,
html[data-theme="dark"] .group-editor-pane .js-params-box,
html[data-theme="dark"] .group-editor-pane .projects-empty { background: var(--abgi-surface, rgba(34, 48, 82, 0.56)); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); }
html[data-theme="dark"] .group-editor-pane .project-item-detail { background: rgba(19, 28, 50, 0.7); border-top-color: var(--abgi-separator, rgba(160, 185, 235, 0.16)); }
html[data-theme="dark"] .group-editor-pane .project-name,
html[data-theme="dark"] .group-editor-pane .detail-label,
html[data-theme="dark"] .group-editor-pane .js-param-label,
html[data-theme="dark"] .group-editor-pane .js-params-box .parameter,
html[data-theme="dark"] .group-editor-pane .js-params-box .parameter-heading h4 { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .group-editor-pane .mono-sub { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .group-editor-pane .pathing-pick-btn { background: rgba(34, 48, 82, 0.72); border-color: var(--abgi-border, rgba(160, 185, 235, 0.25)); color: #93c5fd; }
html[data-theme="dark"] .group-editor-pane .editor-back-btn { background: rgba(34, 48, 82, 0.72); border-color: var(--abgi-border, rgba(160, 185, 235, 0.25)); color: var(--abgi-text, #e3e9f6); }
</style>
