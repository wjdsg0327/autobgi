<template>
  <div class="group-workspace">
    <!-- 顶栏只保留工作台说明和常用操作，主题由统一配色变量控制。 -->
    <header class="workspace-banner">
      <div class="banner-content">
        <div class="banner-title-wrap">
          <span class="banner-mark"><RocketOutlined /></span>
          <div>
            <h1>配置组工作台</h1>
            <!-- 关键统计并入副标题，筛选入口统一保留在侧栏。 -->
            <p class="banner-subtitle">共 {{ groups.length }} 个配置组 · 已启用 {{ enabledProjectTotal }}/{{ projectTotal }} 个项目</p>
          </div>
        </div>
        <div class="banner-actions">
          <a-tooltip title="返回主页">
            <button type="button" class="banner-icon-button" aria-label="返回主页" @click="router.push('/')">
              <HomeOutlined />
            </button>
          </a-tooltip>
          <a-tooltip title="刷新工作台">
            <button type="button" class="banner-icon-button" aria-label="刷新工作台" :disabled="refreshing" @click="loadWorkspace({ silent: true })">
              <ReloadOutlined :class="{ spinning: refreshing }" />
            </button>
          </a-tooltip>
          <button type="button" class="banner-create-button" aria-label="新增配置组" @click="openCreateGroup">
            <PlusOutlined />
            <span>新增配置组</span>
          </button>
        </div>
      </div>
    </header>

    <!-- 桌面采用分类、列表、编辑三栏，窄屏保留编辑实例并切换可见区域。 -->
    <div class="workspace-shell" :class="{ 'mobile-editing': isNarrowViewport && mobileEditing }">
      <aside class="workspace-sidebar desktop-sidebar">
        <GroupWorkspaceSidebar
          :system-filters="systemFilters"
          :active-filter="activeFilter"
          :categories="decoratedCategories"
          :quick-sets="decoratedQuickSets"
          :selected-count="selectedNames.length"
          @select-filter="selectFilter"
          @create-category="openCollectionDialog('category')"
          @edit-category="openCollectionDialog('category', $event)"
          @create-quick-set="openCollectionDialog('quick_set')"
          @edit-quick-set="openCollectionDialog('quick_set', $event)"
          @select-quick-set="selectQuickSet"
          @start-quick-set="startQuickSet"
          @reorder-collection="reorderCollection"
        />
      </aside>

      <section v-show="!isNarrowViewport || !mobileEditing" class="workspace-main" aria-label="配置组列表">
        <div class="workspace-toolbar">
          <!-- 搜索独占首行，窄屏侧栏按钮与搜索框同行。 -->
          <div class="toolbar-search-row">
            <button type="button" class="mobile-sidebar-button" aria-label="打开分类和快捷组合" @click="sidebarOpen = true">
              <MenuOutlined />
            </button>
            <a-input v-model:value="searchKeyword" allow-clear class="workspace-search" placeholder="搜索配置组或分类">
              <template #prefix><SearchOutlined /></template>
            </a-input>
          </div>
          <!-- 排序与批选固定在第二行两端，避免窄栏发生折行。 -->
          <div class="toolbar-action-row">
            <a-select v-model:value="sortMode" class="workspace-sort" :options="sortOptions" @change="saveSortMode" />
            <button type="button" class="toolbar-select-button" @click="toggleSelectVisible">
              <CheckSquareOutlined />
              <span>{{ allVisibleSelected ? '取消当前结果' : '全选当前结果' }}</span>
            </button>
          </div>
        </div>

        <div class="workspace-result-line">
          <div>
            <strong>{{ activeFilterLabel }}</strong>
            <span>{{ filteredGroups.length }} / {{ groups.length }}</span>
          </div>
          <span v-if="canManualReorder" class="manual-order-note"><HolderOutlined /> 可拖动调整当前顺序</span>
          <span v-else-if="sortMode === 'custom'" class="manual-order-note muted">当前筛选使用全局自定义顺序</span>
        </div>

        <div v-if="loading" class="workspace-skeleton" aria-label="正在加载配置组">
          <div v-for="index in 8" :key="index" class="skeleton-row">
            <span></span><span></span><span></span><span></span>
          </div>
        </div>

        <div v-else-if="loadError" class="workspace-state error-state">
          <WarningOutlined />
          <h2>配置组没有加载成功</h2>
          <p>{{ loadError }}</p>
          <button type="button" class="state-action" @click="loadWorkspace">重新加载</button>
        </div>

        <div v-else-if="groups.length === 0" class="workspace-state">
          <FolderOpenOutlined />
          <h2>还没有配置组</h2>
          <p>创建第一个配置组后，可以在这里分类、编辑并启动。</p>
          <button type="button" class="state-action" @click="openCreateGroup">新增配置组</button>
        </div>

        <div v-else-if="filteredGroups.length === 0" class="workspace-state compact">
          <SearchOutlined />
          <h2>没有匹配的配置组</h2>
          <p>调整关键词或切换到其他分类。</p>
          <button type="button" class="state-action secondary" @click="resetFilters">清空筛选</button>
        </div>

        <div v-else class="group-list" role="list">
          <article
            v-for="group in filteredGroups"
            :key="group.name"
            class="group-row"
            :class="{
              selected: selectedSet.has(group.name),
              editing: detail.detailGroupName.value === group.name,
              dragging: rowDrag.name === group.name,
              'drag-over': rowDrag.overName === group.name && rowDrag.name !== group.name
            }"
            role="listitem"
            :draggable="canManualReorder"
            @dragstart="startRowDrag($event, group.name)"
            @dragenter.prevent="rowDrag.overName = group.name"
            @dragover.prevent="rowDrag.overName = group.name"
            @drop.prevent="finishRowDrag(group.name)"
            @dragend="clearRowDrag"
            @click="selectGroupForEdit(group.name)"
          >
            <div class="row-select-cell" @click.stop>
              <a-checkbox
                :checked="selectedSet.has(group.name)"
                :aria-label="`选择配置组 ${group.name}`"
                @change="toggleSelection(group.name)"
              />
              <a-tooltip :title="group.favorite ? '取消收藏' : '收藏配置组'">
                <button
                  type="button"
                  class="favorite-button"
                  :class="{ active: group.favorite }"
                  :aria-label="group.favorite ? `取消收藏 ${group.name}` : `收藏 ${group.name}`"
                  @click="toggleFavorite(group)"
                >
                  <StarFilled v-if="group.favorite" />
                  <StarOutlined v-else />
                </button>
              </a-tooltip>
              <span v-if="canManualReorder" class="row-drag-handle" aria-hidden="true"><HolderOutlined /></span>
            </div>

            <div class="row-identity">
              <button type="button" class="group-name-button" :title="group.name" :aria-current="detail.detailGroupName.value === group.name ? 'true' : undefined" @click.stop="selectGroupForEdit(group.name)">
                {{ group.name }}
              </button>
              <div class="group-category-line" @click.stop>
                <button
                  v-for="category in categoriesForGroup(group)"
                  :key="category.id"
                  type="button"
                  class="category-tag"
                  :style="categoryTagStyle(category.color)"
                  @click="selectFilter(`category:${category.id}`)"
                >
                  {{ category.name }}
                </button>
                <a-tooltip title="调整分类">
                  <button type="button" class="inline-category-button" :aria-label="`调整 ${group.name} 的分类`" @click="openCategoryAssignment([group.name])">
                    <TagsOutlined />
                  </button>
                </a-tooltip>
                <span v-if="group.readError" class="read-error-tag" :title="group.readError">文件读取异常</span>
              </div>
            </div>

            <div class="row-projects">
              <strong v-if="!group.readError">{{ group.enabledProjectCount }} / {{ group.projectCount }}</strong>
              <strong v-else>--</strong>
              <span>启用 / 全部</span>
            </div>

            <div class="row-times">
              <span><ClockCircleOutlined /> {{ formatLastStarted(group.lastStartedAt) }}</span>
              <span><EditOutlined /> {{ formatUpdatedAt(group.updatedAt) }}</span>
            </div>

            <div class="row-actions" @click.stop>
              <button
                type="button"
                class="row-action start"
                :disabled="isStarting || Boolean(group.readError)"
                :title="group.readError ? `无法启动：${group.readError}` : `启动「${group.name}」`"
                @click="startOneGroup(group)"
              >
                <LoadingOutlined v-if="startingGroupName === group.name" />
                <PlayCircleOutlined v-else />
                <span>启动</span>
              </button>
              <div v-if="canManualReorder" class="mobile-order-actions">
                <button type="button" aria-label="上移" @click="moveVisibleGroup(group.name, -1)"><ArrowUpOutlined /></button>
                <button type="button" aria-label="下移" @click="moveVisibleGroup(group.name, 1)"><ArrowDownOutlined /></button>
              </div>
            </div>
          </article>
        </div>
      </section>
      <main v-show="!isNarrowViewport || mobileEditing" class="workspace-editor" aria-label="配置组编辑区">
        <GroupEditorPane
          :detail="detail"
          embedded
          :show-back="isNarrowViewport"
          :available-groups="availableGroupNames"
          @back="mobileEditing = false"
          @copied="() => loadWorkspace({ silent: true })"
        />
      </main>
    </div>

    <transition name="selection-rise">
      <div v-if="selectedNames.length > 0" class="selection-bar">
        <button type="button" class="selection-summary" @click="selectedListOpen = true">
          <span class="selection-count">{{ selectedNames.length }}</span>
          <span>
            <small>已选择</small>
            <strong>{{ selectionPreview }}</strong>
          </span>
        </button>
        <div class="selection-actions">
          <button type="button" @click="openCategoryAssignment(selectedNames)"><TagsOutlined /><span>分类</span></button>
          <button type="button" @click="openCollectionDialog('quick_set')"><ThunderboltOutlined /><span>存为组合</span></button>
          <button type="button" @click="clearSelection"><DeleteOutlined /><span>清空</span></button>
          <button type="button" class="selection-start" :disabled="isStarting" @click="startSelectedGroups">
            <LoadingOutlined v-if="batchStarting" />
            <RocketOutlined v-else />
            <span>启动所选</span>
          </button>
        </div>
      </div>
    </transition>

    <a-drawer v-model:open="sidebarOpen" title="分类与快捷组合" placement="left" :width="300" class="workspace-mobile-drawer">
      <GroupWorkspaceSidebar
        :system-filters="systemFilters"
        :active-filter="activeFilter"
        :categories="decoratedCategories"
        :quick-sets="decoratedQuickSets"
        :selected-count="selectedNames.length"
        @select-filter="selectFilterFromDrawer"
        @create-category="openCollectionDialogFromDrawer('category')"
        @edit-category="openCollectionDialogFromDrawer('category', $event)"
        @create-quick-set="openCollectionDialogFromDrawer('quick_set')"
        @edit-quick-set="openCollectionDialogFromDrawer('quick_set', $event)"
        @select-quick-set="selectQuickSetFromDrawer"
        @start-quick-set="startQuickSetFromDrawer"
        @reorder-collection="reorderCollection"
      />
    </a-drawer>

    <a-modal
      v-model:open="collectionDialog.open"
      :title="collectionDialogTitle"
      width="620px"
      :confirm-loading="collectionSaving"
      ok-text="保存"
      cancel-text="取消"
      @ok="saveCollection"
    >
      <div class="workspace-form">
        <label>
          <span>{{ collectionDialog.kind === 'category' ? '分类名称' : '组合名称' }}</span>
          <a-input v-model:value="collectionDialog.name" :maxlength="64" placeholder="输入名称" @pressEnter="saveCollection" />
        </label>

        <label v-if="collectionDialog.kind === 'category'">
          <span>标记颜色</span>
          <div class="color-swatches">
            <button
              v-for="color in categoryColors"
              :key="color"
              type="button"
              :style="{ backgroundColor: color }"
              :class="{ active: collectionDialog.color === color }"
              :aria-label="`选择颜色 ${color}`"
              @click="collectionDialog.color = color"
            ></button>
          </div>
        </label>

        <label>
          <span>{{ collectionDialog.kind === 'category' ? '分类成员' : '组合成员' }}</span>
          <a-select
            :value="collectionDialog.members"
            mode="multiple"
            show-search
            allow-clear
            :options="groupSelectOptions"
            :filter-option="filterGroupOption"
            placeholder="选择配置组"
            @change="onCollectionMembersChange"
          />
        </label>

        <div v-if="collectionDialog.members.length > 0" class="ordered-member-list">
          <div v-for="(name, index) in collectionDialog.members" :key="name" class="ordered-member-row">
            <span>{{ index + 1 }}</span>
            <strong :title="name">{{ name }}</strong>
            <button type="button" aria-label="上移成员" :disabled="index === 0" @click="moveCollectionMember(index, -1)"><ArrowUpOutlined /></button>
            <button type="button" aria-label="下移成员" :disabled="index === collectionDialog.members.length - 1" @click="moveCollectionMember(index, 1)"><ArrowDownOutlined /></button>
            <button type="button" class="remove" aria-label="移除成员" @click="removeCollectionMember(name)"><CloseOutlined /></button>
          </div>
        </div>

        <button
          v-if="collectionDialog.id"
          type="button"
          class="danger-text-button"
          @click="confirmDeleteCollection"
        >
          <DeleteOutlined /> 删除{{ collectionDialog.kind === 'category' ? '分类' : '快捷组合' }}
        </button>
      </div>
    </a-modal>

    <a-modal
      v-model:open="categoryAssignment.open"
      :title="`调整分类（${categoryAssignment.groupNames.length} 个配置组）`"
      width="520px"
      :confirm-loading="categorySaving"
      ok-text="应用"
      cancel-text="取消"
      @ok="saveCategoryAssignment"
    >
      <div class="workspace-form">
        <div class="category-mode-switch">
          <button v-for="mode in categoryModes" :key="mode.value" type="button" :class="{ active: categoryAssignment.mode === mode.value }" @click="categoryAssignment.mode = mode.value">
            {{ mode.label }}
          </button>
        </div>
        <p class="form-help">{{ categoryModeHelp }}</p>
        <a-select
          v-model:value="categoryAssignment.categoryIds"
          mode="multiple"
          allow-clear
          :options="categorySelectOptions"
          placeholder="选择分类"
        />
      </div>
    </a-modal>

    <a-modal
      v-model:open="createDialog.open"
      title="新增配置组"
      width="520px"
      :confirm-loading="createDialog.saving"
      ok-text="创建"
      cancel-text="取消"
      @ok="createGroup"
    >
      <div class="workspace-form">
        <label>
          <span>配置组名称</span>
          <a-input v-model:value="createDialog.name" placeholder="例如：每日采集" @pressEnter="createGroup" />
        </label>
        <label>
          <span>加入分类（可选）</span>
          <a-select v-model:value="createDialog.categoryIds" mode="multiple" allow-clear :options="categorySelectOptions" placeholder="创建后加入这些分类" />
        </label>
        <p class="form-help">创建后直接进入编辑，可添加 JS、地图追踪、Shell 或键鼠项目。</p>
      </div>
    </a-modal>

    <a-modal v-model:open="selectedListOpen" title="已选配置组" width="560px" :footer="null">
      <div class="selected-list-dialog">
        <div v-for="(name, index) in selectedNames" :key="name" class="selected-list-row">
          <span>{{ index + 1 }}</span>
          <strong>{{ name }}</strong>
          <button type="button" aria-label="上移" :disabled="index === 0" @click="moveSelected(index, -1)"><ArrowUpOutlined /></button>
          <button type="button" aria-label="下移" :disabled="index === selectedNames.length - 1" @click="moveSelected(index, 1)"><ArrowDownOutlined /></button>
          <button type="button" class="remove" aria-label="取消选择" @click="removeSelected(name)"><CloseOutlined /></button>
        </div>
      </div>
    </a-modal>

    <!-- 各启动入口共用同一个草稿确认，沿用工作台现有弹窗。 -->
    <a-modal
      :open="Boolean(startDraftName)"
      title="启动前确认"
      width="520px"
      :mask-closable="false"
      @cancel="resolveStartDraft('cancel')"
    >
      <div class="workspace-form">
        <p>配置组「{{ startDraftName }}」有未保存修改。请选择本次要运行的版本。</p>
        <p class="form-help">运行已保存版只读取磁盘文件，当前草稿会继续留在编辑区。</p>
      </div>
      <template #footer>
        <a-button @click="resolveStartDraft('cancel')">取消</a-button>
        <a-button @click="resolveStartDraft('saved')">运行已保存版</a-button>
        <a-button type="primary" @click="resolveStartDraft('save')">保存并启动</a-button>
      </template>
    </a-modal>

    <transition name="fade">
      <div v-if="batchStarting" class="starting-overlay">
        <div class="starting-panel">
          <RocketOutlined />
          <strong>正在启动配置组</strong>
          <span>共 {{ activeStartCount }} 个，请稍候</span>
        </div>
      </div>
    </transition>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { onBeforeRouteLeave, useRouter } from 'vue-router'
import { message, Modal } from 'ant-design-vue'
import {
  ArrowDownOutlined,
  ArrowUpOutlined,
  CheckSquareOutlined,
  ClockCircleOutlined,
  CloseOutlined,
  DeleteOutlined,
  EditOutlined,
  FolderOpenOutlined,
  HeartOutlined,
  HolderOutlined,
  HomeOutlined,
  LoadingOutlined,
  MenuOutlined,
  PlayCircleOutlined,
  PlusOutlined,
  ReloadOutlined,
  RocketOutlined,
  SearchOutlined,
  StarFilled,
  StarOutlined,
  TagsOutlined,
  ThunderboltOutlined,
  UnorderedListOutlined,
  WarningOutlined
} from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'
import { useListGroupsDetail } from '@/composables/useListGroupsDetail'
import GroupEditorPane from './GroupEditorPane.vue'
import GroupWorkspaceSidebar from './GroupWorkspaceSidebar.vue'
import {
  buildLegacyWorkspaceMigration,
  moveWorkspaceItem,
  normalizeWorkspaceCollection,
  normalizeWorkspaceGroup,
  tokenizeWorkspaceSearch,
  unwrapWorkspaceResponse,
  workspaceDateTimestamp
} from './listGroupsWorkspace.helpers.mjs'

const router = useRouter()

// 视口尺寸同时驱动主从切换和详情内部路线抽屉的响应式尺寸。
const windowHeight = ref(typeof window !== 'undefined' ? window.innerHeight : 720)
const windowWidth = ref(typeof window !== 'undefined' ? window.innerWidth : 1280)
const isNarrowViewport = computed(() => windowWidth.value <= 1024)
const mobileEditing = ref(false)
const detail = useListGroupsDetail({
  windowHeight,
  windowWidth,
  onSaved: () => loadWorkspace({ silent: true })
})

// 由详情组合函数处理未保存确认和请求竞争；读取失败也展示编辑区以便重试。
const selectGroupForEdit = async name => {
  if (!name || detail.detailSaving.value) return
  if (detail.detailGroupName.value === name) {
    mobileEditing.value = true
    return
  }
  await detail.openProjectDetail(name)
  if (detail.detailGroupName.value === name) mobileEditing.value = true
}

// 只为桌面补全首次选择，刷新列表不会重载当前草稿或改变窄屏所在视图。
const ensureDesktopSelection = () => {
  if (!isNarrowViewport.value && !loading.value && !loadError.value && !detail.detailGroupName.value && groups.value.length > 0) {
    return selectGroupForEdit(groups.value[0].name)
  }
}

const updateViewport = () => {
  windowHeight.value = window.innerHeight
  windowWidth.value = window.innerWidth
  if (!isNarrowViewport.value) sidebarOpen.value = false
  ensureDesktopSelection()
}

const LEGACY_LAST_START_KEY = 'listGroups.lastStartTimes'
const LEGACY_QUICK_SET_KEY = 'listGroups.customGroups'
const MIGRATION_KEY = 'listGroups.workspaceMigrated.v1'

const loading = ref(true)
const refreshing = ref(false)
const loadError = ref('')
const groups = ref([])
// 编辑器复制配置组时使用完整名称列表，不受搜索或系统筛选影响。
const availableGroupNames = computed(() => groups.value.map(group => group.name))
const categories = ref([])
const quickSets = ref([])
const sortMode = ref('nameAsc')
const searchKeyword = ref('')
const activeFilter = ref('all')
const selectedNames = ref([])
const sidebarOpen = ref(false)
const selectedListOpen = ref(false)
const startingGroupName = ref('')
const batchStarting = ref(false)
const activeStartCount = ref(0)
const checkingStartDraft = ref(false)
const startIntentPending = ref(false)
const startDraftName = ref('')
let startDraftResolver

const rowDrag = reactive({ name: '', overName: '' })
const collectionSaving = ref(false)
const categorySaving = ref(false)

const categoryColors = ['#d94c8c', '#7d66c3', '#3f82c5', '#2f9c85', '#72a545', '#d28a31', '#d15d5d', '#8b6f62']
const sortOptions = [
  { label: '名称排序', value: 'nameAsc' },
  { label: '最近启动', value: 'recentDesc' },
  { label: '最近修改', value: 'updatedDesc' },
  { label: '项目数量', value: 'projectCountDesc' },
  { label: '自定义顺序', value: 'custom' }
]
const categoryModes = [
  { label: '添加', value: 'add' },
  { label: '移除', value: 'remove' },
  { label: '替换', value: 'replace' }
]

const collectionDialog = reactive({
  open: false,
  id: 0,
  kind: 'category',
  name: '',
  color: categoryColors[0],
  members: []
})

const categoryAssignment = reactive({
  open: false,
  groupNames: [],
  categoryIds: [],
  mode: 'add'
})

const createDialog = reactive({
  open: false,
  saving: false,
  name: '',
  categoryIds: []
})

const groupMap = computed(() => new Map(groups.value.map(group => [group.name, group])))
const categoryMap = computed(() => new Map(categories.value.map(category => [category.id, category])))
const selectedSet = computed(() => new Set(selectedNames.value))
const isStarting = computed(() => startIntentPending.value || checkingStartDraft.value || Boolean(startingGroupName.value) || batchStarting.value)

const decoratedCategories = computed(() => categories.value.map(category => {
  const validCount = category.members.filter(member => groupMap.value.has(member.groupName)).length
  return { ...category, validCount, missingCount: category.members.length - validCount }
}))

const decoratedQuickSets = computed(() => quickSets.value.map(quickSet => {
  const validCount = quickSet.members.filter(member => groupMap.value.has(member.groupName)).length
  return { ...quickSet, validCount, missingCount: quickSet.members.length - validCount }
}))

const recentCount = computed(() => groups.value.filter(group => group.lastStartedAt).length)
const projectTotal = computed(() => groups.value.reduce((total, group) => total + group.projectCount, 0))
const enabledProjectTotal = computed(() => groups.value.reduce((total, group) => total + group.enabledProjectCount, 0))
const uncategorizedCount = computed(() => groups.value.filter(group => group.categoryIds.length === 0).length)

const systemFilters = computed(() => [
  { key: 'all', label: '全部配置组', count: groups.value.length, icon: UnorderedListOutlined },
  { key: 'favorite', label: '收藏', count: groups.value.filter(group => group.favorite).length, icon: HeartOutlined },
  { key: 'recent', label: '最近启动', count: recentCount.value, icon: ClockCircleOutlined },
  { key: 'uncategorized', label: '未分类', count: uncategorizedCount.value, icon: FolderOpenOutlined },
  { key: 'selected', label: '已选择', count: selectedNames.value.length, icon: CheckSquareOutlined }
])

const localeCompareName = (a, b) => a.name.localeCompare(b.name, 'zh-CN', { numeric: true, sensitivity: 'base' })

const customOrderForActiveFilter = computed(() => {
  if (!activeFilter.value.startsWith('category:')) return null
  const categoryId = Number(activeFilter.value.slice(9))
  const category = categoryMap.value.get(categoryId)
  if (!category) return null
  return new Map(category.members.map((member, index) => [member.groupName, index]))
})

const filteredGroups = computed(() => {
  const tokens = tokenizeWorkspaceSearch(searchKeyword.value)
  let list = groups.value.filter(group => {
    if (activeFilter.value === 'favorite' && !group.favorite) return false
    if (activeFilter.value === 'recent' && !group.lastStartedAt) return false
    if (activeFilter.value === 'uncategorized' && group.categoryIds.length > 0) return false
    if (activeFilter.value === 'selected' && !selectedSet.value.has(group.name)) return false
    if (activeFilter.value.startsWith('category:')) {
      const categoryId = Number(activeFilter.value.slice(9))
      if (!group.categoryIds.includes(categoryId)) return false
    }
    if (tokens.length === 0) return true
    const categoryText = group.categoryIds.map(id => categoryMap.value.get(id)?.name || '').join(' ')
    const searchable = `${group.name} ${categoryText}`.toLocaleLowerCase('zh-CN')
    return tokens.every(token => searchable.includes(token))
  })

  const tieByName = (a, b) => localeCompareName(a, b)
  if (sortMode.value === 'recentDesc') {
    list.sort((a, b) => workspaceDateTimestamp(b.lastStartedAt) - workspaceDateTimestamp(a.lastStartedAt) || tieByName(a, b))
  } else if (sortMode.value === 'updatedDesc') {
    list.sort((a, b) => workspaceDateTimestamp(b.updatedAt) - workspaceDateTimestamp(a.updatedAt) || tieByName(a, b))
  } else if (sortMode.value === 'projectCountDesc') {
    list.sort((a, b) => b.projectCount - a.projectCount || tieByName(a, b))
  } else if (sortMode.value === 'custom') {
    const categoryOrder = customOrderForActiveFilter.value
    list.sort((a, b) => {
      if (categoryOrder) {
        return (categoryOrder.get(a.name) ?? Number.MAX_SAFE_INTEGER) - (categoryOrder.get(b.name) ?? Number.MAX_SAFE_INTEGER) || tieByName(a, b)
      }
      return a.customSort - b.customSort || tieByName(a, b)
    })
  } else {
    list.sort(tieByName)
  }
  return list
})

const activeFilterLabel = computed(() => {
  if (activeFilter.value.startsWith('category:')) {
    return categoryMap.value.get(Number(activeFilter.value.slice(9)))?.name || '分类'
  }
  return systemFilters.value.find(item => item.key === activeFilter.value)?.label || '全部配置组'
})

const canManualReorder = computed(() => sortMode.value === 'custom' && (activeFilter.value === 'all' || activeFilter.value.startsWith('category:')) && !searchKeyword.value.trim())
const allVisibleSelected = computed(() => filteredGroups.value.length > 0 && filteredGroups.value.every(group => selectedSet.value.has(group.name)))
const selectionPreview = computed(() => selectedNames.value.length <= 2 ? selectedNames.value.join('、') : `${selectedNames.value.slice(0, 2).join('、')} 等 ${selectedNames.value.length} 个`)
const groupSelectOptions = computed(() => groups.value.map(group => ({ label: group.name, value: group.name })))
const categorySelectOptions = computed(() => categories.value.map(category => ({ label: category.name, value: category.id })))
const collectionDialogTitle = computed(() => `${collectionDialog.id ? '编辑' : '新增'}${collectionDialog.kind === 'category' ? '分类' : '快捷组合'}`)
const categoryModeHelp = computed(() => ({
  add: '把所选分类添加到这些配置组，保留原有分类。',
  remove: '只移除所选分类，其他分类保持不变。',
  replace: '使用所选分类替换这些配置组当前的全部分类。'
}[categoryAssignment.mode]))

const categoriesForGroup = group => group.categoryIds.map(id => categoryMap.value.get(id)).filter(Boolean)

const categoryTagStyle = color => ({
  color,
  borderColor: `${color}55`,
  backgroundColor: `${color}12`
})

const formatLastStarted = value => {
  if (!value) return '从未启动'
  const timestamp = Date.parse(value)
  if (!Number.isFinite(timestamp)) return '从未启动'
  const diff = Date.now() - timestamp
  const minute = 60 * 1000
  const hour = 60 * minute
  const day = 24 * hour
  if (diff < minute) return '刚刚启动'
  if (diff < hour) return `${Math.floor(diff / minute)} 分钟前`
  if (diff < day) return `${Math.floor(diff / hour)} 小时前`
  if (diff < 7 * day) return `${Math.floor(diff / day)} 天前`
  return new Date(timestamp).toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false })
}

const formatUpdatedAt = value => {
  if (!value) return '更新时间未知'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '更新时间未知'
  return date.toLocaleDateString('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit' })
}

const migrateLegacyData = async () => {
  if (localStorage.getItem(MIGRATION_KEY) === '1') return false
  let quickSetData = []
  let lastStartTimes = {}
  try {
    const parsed = JSON.parse(localStorage.getItem(LEGACY_QUICK_SET_KEY) || '[]')
    if (Array.isArray(parsed)) {
      quickSetData = parsed
        .map(item => ({ name: String(item?.name || '').trim(), members: Array.isArray(item?.members) ? item.members.map(String) : [] }))
        .filter(item => item.name)
    }
  } catch (error) {
    quickSetData = []
  }
  try {
    const parsed = JSON.parse(localStorage.getItem(LEGACY_LAST_START_KEY) || '{}')
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) lastStartTimes = parsed
  } catch (error) {
    lastStartTimes = {}
  }

  const migrationPayload = buildLegacyWorkspaceMigration({ quickSets: quickSetData, lastStartTimes })
  if (migrationPayload.quickSets.length > 0 || Object.keys(migrationPayload.lastStartTimes).length > 0) {
    await apiMethods.migrateScriptGroupWorkspace(migrationPayload)
  }
  localStorage.setItem(MIGRATION_KEY, '1')
  localStorage.removeItem(LEGACY_QUICK_SET_KEY)
  localStorage.removeItem(LEGACY_LAST_START_KEY)
  return quickSetData.length > 0 || Object.keys(lastStartTimes).length > 0
}

const applyWorkspacePayload = payload => {
  categories.value = (Array.isArray(payload?.categories) ? payload.categories : []).map(item => normalizeWorkspaceCollection(item, categoryColors[0])).sort((a, b) => a.sort - b.sort)
  quickSets.value = (Array.isArray(payload?.quickSets) ? payload.quickSets : []).map(item => normalizeWorkspaceCollection(item, categoryColors[0])).sort((a, b) => a.sort - b.sort)
  const normalizedGroups = (Array.isArray(payload?.groups) ? payload.groups : []).map(normalizeWorkspaceGroup).filter(group => group.name)

  const derivedCategoryIds = new Map()
  categories.value.forEach(category => {
    category.members.forEach(member => {
      if (!derivedCategoryIds.has(member.groupName)) derivedCategoryIds.set(member.groupName, [])
      derivedCategoryIds.get(member.groupName).push(category.id)
    })
  })
  normalizedGroups.forEach(group => {
    if (group.categoryIds.length === 0 && derivedCategoryIds.has(group.name)) {
      group.categoryIds = derivedCategoryIds.get(group.name)
    }
  })
  groups.value = normalizedGroups
  sortMode.value = payload?.settings?.sortMode || payload?.sortMode || 'nameAsc'
  selectedNames.value = selectedNames.value.filter(name => normalizedGroups.some(group => group.name === name))
  if (activeFilter.value.startsWith('category:') && !categoryMap.value.has(Number(activeFilter.value.slice(9)))) {
    activeFilter.value = 'all'
  }
}

const loadWorkspace = async (options = {}) => {
  const silent = Boolean(options.silent)
  if (silent) refreshing.value = true
  else loading.value = true
  loadError.value = ''
  try {
    const response = await apiMethods.getScriptGroupWorkspace()
    applyWorkspacePayload(unwrapWorkspaceResponse(response))
    if (!options.skipMigration) {
      try {
        const migrated = await migrateLegacyData()
        if (migrated) {
          const migratedResponse = await apiMethods.getScriptGroupWorkspace()
          applyWorkspacePayload(unwrapWorkspaceResponse(migratedResponse))
        }
      } catch (migrationError) {
        console.warn('配置组本地数据迁移失败，将在下次加载时重试', migrationError)
        message.warning('旧版快捷组合暂未迁移，刷新后会重试')
      }
    }
  } catch (error) {
    loadError.value = error?.error || error?.message || '请检查 ABGI 配置和 BetterGI 配置组目录。'
  } finally {
    loading.value = false
    refreshing.value = false
    ensureDesktopSelection()
  }
}

const selectFilter = key => {
  activeFilter.value = key
}

const selectFilterFromDrawer = key => {
  selectFilter(key)
  sidebarOpen.value = false
}

const resetFilters = () => {
  activeFilter.value = 'all'
  searchKeyword.value = ''
}

const toggleSelection = name => {
  if (selectedSet.value.has(name)) selectedNames.value = selectedNames.value.filter(item => item !== name)
  else selectedNames.value = [...selectedNames.value, name]
}

const toggleSelectVisible = () => {
  const visibleNames = filteredGroups.value.map(group => group.name)
  if (allVisibleSelected.value) {
    const visibleSet = new Set(visibleNames)
    selectedNames.value = selectedNames.value.filter(name => !visibleSet.has(name))
    return
  }
  const next = [...selectedNames.value]
  const exists = new Set(next)
  visibleNames.forEach(name => {
    if (!exists.has(name)) next.push(name)
  })
  selectedNames.value = next
}

const clearSelection = () => {
  selectedNames.value = []
}

const removeSelected = name => {
  selectedNames.value = selectedNames.value.filter(item => item !== name)
}

const moveSelected = (index, direction) => {
  selectedNames.value = moveWorkspaceItem(selectedNames.value, index, index + direction)
}

const toggleFavorite = async group => {
  const previous = group.favorite
  group.favorite = !previous
  try {
    await apiMethods.saveScriptGroupPreference({ groupName: group.name, favorite: group.favorite })
  } catch (error) {
    group.favorite = previous
    message.error('收藏状态保存失败')
  }
}

const saveSortMode = async value => {
  sortMode.value = value
  try {
    await apiMethods.saveScriptGroupWorkspaceSettings({ sortMode: value })
  } catch (error) {
    message.error('排序方式保存失败')
  }
}

// 取消（包括关闭和 Esc）只结束当前启动意图，不修改草稿。
const resolveStartDraft = choice => {
  startDraftName.value = ''
  const resolve = startDraftResolver
  startDraftResolver = undefined
  resolve?.(choice)
}

const checkStartDraft = async names => {
  const editingName = detail.detailGroupName.value
  if (!names.includes(editingName)) return true
  if (detail.detailSaving.value) {
    message.info('当前配置组正在保存，请稍候再启动')
    return false
  }
  if (!detail.detailDirty.value) return true

  checkingStartDraft.value = true
  try {
    const choice = await new Promise(resolve => {
      startDraftResolver = resolve
      startDraftName.value = editingName
    })
    if (choice === 'saved') return true
    if (choice !== 'save' || detail.detailGroupName.value !== editingName) return false
    if (!(await detail.saveProjectDetail())) return false
    if (detail.detailDirty.value) {
      message.warning('保存期间有新修改，草稿已保留，本次未启动')
      return false
    }
    return true
  } finally {
    checkingStartDraft.value = false
  }
}

const startOneGroup = async group => {
  if (isStarting.value || group?.readError) return
  startIntentPending.value = true
  try {
    if (!(await checkStartDraft([group.name]))) return
    startingGroupName.value = group.name
    const toastKey = 'workspace-start-one'
    message.loading({ content: `正在启动「${group.name}」...`, key: toastKey, duration: 0 })
    try {
      const response = await apiMethods.startGroups([group.name])
      if (response?.status === 'error') throw new Error(response.message || '启动失败')
      group.lastStartedAt = new Date().toISOString()
      message.success({ content: `已启动「${group.name}」`, key: toastKey, duration: 3 })
      await loadWorkspace({ silent: true, skipMigration: true })
    } catch (error) {
      message.error({ content: error?.msg || error?.message || error?.error || '启动失败', key: toastKey, duration: 5 })
    } finally {
      startingGroupName.value = ''
    }
  } finally {
    startIntentPending.value = false
  }
}

const startGroupNames = async (names, successText) => {
  const validNames = names.filter(name => groupMap.value.has(name))
  if (validNames.length === 0 || isStarting.value) return false
  startIntentPending.value = true
  try {
    if (!(await checkStartDraft(validNames))) return false
    batchStarting.value = true
    activeStartCount.value = validNames.length
    try {
      const response = await apiMethods.startGroups(validNames)
      if (response?.status === 'error') throw new Error(response.message || '启动失败')
      message.success(successText || `已启动 ${validNames.length} 个配置组`)
      await loadWorkspace({ silent: true, skipMigration: true })
      return true
    } catch (error) {
      message.error(error?.message || '批量启动失败')
      return false
    }
  } finally {
    batchStarting.value = false
    activeStartCount.value = 0
    startIntentPending.value = false
  }
}

const startSelectedGroups = async () => {
  const started = await startGroupNames(selectedNames.value, `已启动 ${selectedNames.value.length} 个配置组`)
  if (started) clearSelection()
}

const selectQuickSet = quickSet => {
  selectedNames.value = quickSet.members.map(member => member.groupName).filter(name => groupMap.value.has(name))
  activeFilter.value = 'selected'
  if (quickSet.missingCount > 0) message.info(`组合中有 ${quickSet.missingCount} 个配置组已失效`)
}

const selectQuickSetFromDrawer = quickSet => {
  selectQuickSet(quickSet)
  sidebarOpen.value = false
}

const startQuickSet = quickSet => startGroupNames(quickSet.members.map(member => member.groupName), `已启动快捷组合「${quickSet.name}」`)

const startQuickSetFromDrawer = quickSet => {
  sidebarOpen.value = false
  return startQuickSet(quickSet)
}

const openCollectionDialog = (kind, collection = null) => {
  collectionDialog.kind = kind
  collectionDialog.id = collection?.id || 0
  collectionDialog.name = collection?.name || ''
  collectionDialog.color = collection?.color || categoryColors[0]
  collectionDialog.members = collection
    ? collection.members.filter(member => groupMap.value.has(member.groupName)).map(member => member.groupName)
    : kind === 'quick_set' ? [...selectedNames.value] : []
  collectionDialog.open = true
}

const openCollectionDialogFromDrawer = (kind, collection = null) => {
  sidebarOpen.value = false
  openCollectionDialog(kind, collection)
}

const onCollectionMembersChange = values => {
  const nextValues = Array.isArray(values) ? values.map(String) : []
  const nextSet = new Set(nextValues)
  const retained = collectionDialog.members.filter(name => nextSet.has(name))
  nextValues.forEach(name => {
    if (!retained.includes(name)) retained.push(name)
  })
  collectionDialog.members = retained
}

const moveCollectionMember = (index, direction) => {
  collectionDialog.members = moveWorkspaceItem(collectionDialog.members, index, index + direction)
}

const removeCollectionMember = name => {
  collectionDialog.members = collectionDialog.members.filter(item => item !== name)
}

const filterGroupOption = (input, option) => String(option?.label || '').toLocaleLowerCase('zh-CN').includes(String(input || '').toLocaleLowerCase('zh-CN'))

const saveCollection = async () => {
  const name = collectionDialog.name.trim()
  if (!name) {
    message.warning('请输入名称')
    return
  }
  collectionSaving.value = true
  const payload = {
    kind: collectionDialog.kind,
    name,
    color: collectionDialog.kind === 'category' ? collectionDialog.color : '',
    members: [...collectionDialog.members]
  }
  try {
    if (collectionDialog.id) await apiMethods.updateScriptGroupCollection(collectionDialog.id, payload)
    else await apiMethods.createScriptGroupCollection(payload)
    message.success(collectionDialog.id ? '保存成功' : '创建成功')
    collectionDialog.open = false
    await loadWorkspace({ silent: true, skipMigration: true })
  } catch (error) {
    message.error(error?.error || error?.message || '保存失败')
  } finally {
    collectionSaving.value = false
  }
}

const confirmDeleteCollection = () => {
  const id = collectionDialog.id
  const label = collectionDialog.kind === 'category' ? '分类' : '快捷组合'
  Modal.confirm({
    title: `删除${label}「${collectionDialog.name}」？`,
    content: collectionDialog.kind === 'category' ? '只会删除分类关系，不会删除配置组文件。' : '组合中的配置组不会被删除。',
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    async onOk() {
      await apiMethods.deleteScriptGroupCollection(id)
      collectionDialog.open = false
      message.success(`${label}已删除`)
      await loadWorkspace({ silent: true, skipMigration: true })
    }
  })
}

const reorderCollection = async ({ kind, sourceId, targetId }) => {
  const source = kind === 'category' ? categories.value : quickSets.value
  const fromIndex = source.findIndex(item => item.id === sourceId)
  const toIndex = source.findIndex(item => item.id === targetId)
  if (fromIndex < 0 || toIndex < 0 || fromIndex === toIndex) return
  const previous = [...source]
  const next = moveWorkspaceItem(source, fromIndex, toIndex).map((item, index) => ({ ...item, sort: index }))
  if (kind === 'category') categories.value = next
  else quickSets.value = next
  try {
    await apiMethods.reorderScriptGroupCollections(kind, next.map(item => item.id))
  } catch (error) {
    if (kind === 'category') categories.value = previous
    else quickSets.value = previous
    message.error('排序保存失败')
  }
}

const openCategoryAssignment = names => {
  const validNames = names.filter(name => groupMap.value.has(name))
  if (validNames.length === 0) return
  const categorySets = validNames.map(name => new Set(groupMap.value.get(name)?.categoryIds || []))
  const intersection = categorySets.length === 1
    ? [...categorySets[0]]
    : [...categorySets[0]].filter(id => categorySets.slice(1).every(set => set.has(id)))
  categoryAssignment.groupNames = validNames
  categoryAssignment.categoryIds = intersection
  categoryAssignment.mode = validNames.length === 1 ? 'replace' : 'add'
  categoryAssignment.open = true
}

const saveCategoryAssignment = async () => {
  if (categoryAssignment.mode !== 'replace' && categoryAssignment.categoryIds.length === 0) {
    message.warning('请选择分类')
    return
  }
  categorySaving.value = true
  try {
    await apiMethods.updateScriptGroupCategories({
      groupNames: [...categoryAssignment.groupNames],
      categoryIds: [...categoryAssignment.categoryIds],
      mode: categoryAssignment.mode
    })
    categoryAssignment.open = false
    message.success('分类已更新')
    await loadWorkspace({ silent: true, skipMigration: true })
  } catch (error) {
    message.error(error?.error || error?.message || '分类保存失败')
  } finally {
    categorySaving.value = false
  }
}

const openCreateGroup = () => {
  createDialog.name = ''
  createDialog.categoryIds = []
  createDialog.open = true
}

const createGroup = async () => {
  const name = createDialog.name.trim()
  if (!name || createDialog.saving) {
    if (!name) message.warning('请输入配置组名称')
    return
  }
  createDialog.saving = true
  try {
    const response = await apiMethods.createScriptGroup(name)
    if (response?.status === 'error') throw new Error(response.msg || response.message || '创建失败')
    if (createDialog.categoryIds.length > 0) {
      await apiMethods.updateScriptGroupCategories({ groupNames: [name], categoryIds: [...createDialog.categoryIds], mode: 'replace' })
    }
    createDialog.open = false
    message.success('配置组创建成功')
    await loadWorkspace({ silent: true, skipMigration: true })
    await selectGroupForEdit(name)
  } catch (error) {
    message.error(error?.error || error?.message || '创建失败')
  } finally {
    createDialog.saving = false
  }
}

const startRowDrag = (event, name) => {
  if (!canManualReorder.value) return
  rowDrag.name = name
  rowDrag.overName = name
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', name)
  }
}

const clearRowDrag = () => {
  rowDrag.name = ''
  rowDrag.overName = ''
}

const persistVisibleOrder = async nextVisibleNames => {
  if (activeFilter.value.startsWith('category:')) {
    const categoryId = Number(activeFilter.value.slice(9))
    const category = categoryMap.value.get(categoryId)
    if (!category) return
    const visibleSet = new Set(nextVisibleNames)
    const missingOrHidden = category.members.map(member => member.groupName).filter(name => !visibleSet.has(name))
    const members = [...nextVisibleNames, ...missingOrHidden]
    category.members = members.map((groupName, index) => ({ groupName, sort: index, exists: groupMap.value.has(groupName) }))
    await apiMethods.updateScriptGroupCollection(category.id, { members })
    return
  }
  const visibleSet = new Set(nextVisibleNames)
  const remaining = groups.value
    .slice()
    .sort((a, b) => a.customSort - b.customSort)
    .map(group => group.name)
    .filter(name => !visibleSet.has(name))
  const order = [...nextVisibleNames, ...remaining]
  const orderMap = new Map(order.map((name, index) => [name, index]))
  groups.value.forEach(group => { group.customSort = orderMap.get(group.name) ?? group.customSort })
  await apiMethods.reorderScriptGroups(order)
}

const finishRowDrag = async targetName => {
  const sourceName = rowDrag.name
  clearRowDrag()
  if (!sourceName || sourceName === targetName || !canManualReorder.value) return
  const names = filteredGroups.value.map(group => group.name)
  const next = moveWorkspaceItem(names, names.indexOf(sourceName), names.indexOf(targetName))
  try {
    await persistVisibleOrder(next)
  } catch (error) {
    message.error('自定义顺序保存失败')
    await loadWorkspace({ silent: true, skipMigration: true })
  }
}

const moveVisibleGroup = async (name, direction) => {
  const names = filteredGroups.value.map(group => group.name)
  const index = names.indexOf(name)
  const next = moveWorkspaceItem(names, index, index + direction)
  if (next.join('\u0000') === names.join('\u0000')) return
  try {
    await persistVisibleOrder(next)
  } catch (error) {
    message.error('自定义顺序保存失败')
    await loadWorkspace({ silent: true, skipMigration: true })
  }
}

// 站内导航复用组切换时的离开确认；决定启动版本期间先留在工作台。
onBeforeRouteLeave(() => !checkingStartDraft.value && detail.confirmDiscardDetail())

onMounted(() => {
  // 挂载后同步实际窗口尺寸，并在卸载时释放监听。
  updateViewport()
  window.addEventListener('resize', updateViewport)
  loadWorkspace()
})

onBeforeUnmount(() => {
  resolveStartDraft('cancel')
  window.removeEventListener('resize', updateViewport)
})
</script>

<style scoped>
@import '../../assets/css2.css';

/* 主题色统一由变量提供，便于浅色与望月靛蓝主题复用面板样式。 */
.group-workspace,
.workspace-form,
.selected-list-dialog {
  --workspace-pink: #d94c8c;
  --workspace-pink-dark: #b72d6f;
  --workspace-pink-soft: #fff0f6;
  --workspace-ink: #59455f;
  --workspace-muted: #8b788e;
  --workspace-line: #eadbe5;
  --workspace-green: #2f937d;
  --workspace-surface: #fff;
  --workspace-surface-soft: #fcf8fc;
  --workspace-hover: #fff7fb;
  --workspace-field: #fff;
  --workspace-danger: #c65353;
  --workspace-warning: #a76a24;
  --workspace-shadow: 0 8px 28px rgba(135, 83, 124, 0.08);
  color: var(--workspace-ink);
}

.group-workspace {
  height: 100dvh;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  padding: 14px 18px 16px;
  background: linear-gradient(135deg, var(--workspace-pink-soft), var(--workspace-surface-soft) 58%, var(--workspace-surface));
  font-family: 'M PLUS Rounded 1c', 'Microsoft YaHei', sans-serif;
}
.group-workspace:has(.selection-bar) { padding-bottom: 76px; }

/* 顶栏统计轻量展示，三栏工作区紧接横幅。 */
.workspace-banner,
.workspace-shell { width: 100%; max-width: 1920px; margin-inline: auto; }
.banner-content,
.banner-title-wrap,
.banner-actions { display: flex; align-items: center; gap: 10px; }
.banner-content { justify-content: space-between; padding-bottom: 14px; }
.banner-title-wrap { min-width: 0; }
.banner-title-wrap h1 { margin: 0; color: var(--workspace-ink); font-size: 22px; font-weight: 800; }
.banner-subtitle { margin: 3px 0 0; color: var(--workspace-muted); font-size: 12px; }
.banner-mark { display: grid; place-items: center; width: 40px; height: 40px; border-radius: 12px; background: var(--workspace-pink-soft); color: var(--workspace-pink); font-size: 21px; }
.banner-icon-button,
.banner-create-button,
.toolbar-select-button,
.mobile-sidebar-button,
.row-action,
.mobile-order-actions button,
.selection-actions button,
.state-action {
  display: inline-flex; align-items: center; justify-content: center; gap: 6px;
  min-height: 32px; padding: 0 10px; border: 1px solid var(--workspace-line);
  border-radius: 8px; background: var(--workspace-surface); color: var(--workspace-ink);
  font-size: 12px; font-weight: 700; cursor: pointer;
}
.banner-icon-button { width: 34px; padding: 0; }
.banner-create-button,
.state-action,
.selection-actions .selection-start { border-color: var(--workspace-pink); background: var(--workspace-pink); color: #fff; }
.state-action.secondary { border-color: var(--workspace-line); background: var(--workspace-surface); color: var(--workspace-ink); }
.banner-actions button:hover:not(:disabled),
.toolbar-select-button:hover,
.mobile-sidebar-button:hover { filter: brightness(0.96); }
.group-workspace button:disabled,
.workspace-form button:disabled,
.selected-list-dialog button:disabled { opacity: 0.45; cursor: not-allowed; }
/* 三栏各自滚动，编辑区始终获得主要宽度，自适应撑满剩余视口高度。 */
.workspace-shell {
  flex: 1;
  display: grid; grid-template-columns: 214px minmax(320px, 0.85fr) minmax(0, 1.65fr);
  align-items: stretch; gap: 12px; min-height: 0; margin-top: 0;
}
.workspace-sidebar,
.workspace-main { min-width: 0; min-height: 0; border: 1px solid var(--workspace-line); border-radius: 14px; background: var(--workspace-surface); box-shadow: var(--workspace-shadow); }
.workspace-sidebar { padding: 14px 10px; overflow-y: auto; }
.workspace-main { overflow-y: auto; scrollbar-gutter: stable; }
.workspace-editor { min-width: 0; min-height: 0; }
.workspace-editor :deep(.group-editor-pane.embedded) { border-radius: 14px; border-color: var(--workspace-line); box-shadow: var(--workspace-shadow); }
.workspace-toolbar { position: sticky; top: 0; z-index: 5; display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; padding: 10px 12px; border-bottom: 1px solid var(--workspace-line); background: var(--workspace-surface); }
.toolbar-search-row { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; min-width: 0; }
.toolbar-action-row { display: flex; align-items: center; justify-content: space-between; gap: 10px; min-width: 0; }
.workspace-search { width: 100%; min-width: 0; }
.workspace-sort { width: min(48%, 176px); min-width: 112px; }
.mobile-sidebar-button { display: none; }
.workspace-toolbar :deep(.ant-input-affix-wrapper),
.workspace-toolbar :deep(.ant-select-selector) { background: var(--workspace-field) !important; border-color: var(--workspace-line) !important; color: var(--workspace-ink) !important; box-shadow: none !important; }
.workspace-toolbar :deep(.ant-input) { background: transparent !important; color: var(--workspace-ink) !important; }
.workspace-toolbar :deep(.ant-select-selection-item),
.workspace-toolbar :deep(.ant-select-arrow),
.workspace-toolbar :deep(.ant-input-prefix),
.workspace-toolbar :deep(.ant-input-clear-icon) { color: var(--workspace-muted); }
.workspace-toolbar :deep(.ant-input::placeholder),
.workspace-toolbar :deep(.ant-select-selection-placeholder) { color: var(--workspace-muted); }
.workspace-toolbar :deep(.ant-input-affix-wrapper-focused),
.workspace-toolbar :deep(.ant-select-focused .ant-select-selector) { border-color: var(--workspace-pink) !important; }
.toolbar-select-button { white-space: nowrap; }
.workspace-result-line { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 4px; padding: 9px 12px; border-bottom: 1px solid var(--workspace-line); color: var(--workspace-muted); font-size: 11px; }
.workspace-result-line strong { margin-right: 6px; color: var(--workspace-pink-dark); }
.manual-order-note { display: inline-flex; align-items: center; gap: 4px; color: var(--workspace-pink); font-size: 10px; }
.manual-order-note.muted { color: var(--workspace-muted); }

/* 列表以名称和分类为主，项目统计及时间紧凑排布，编辑与批选分别标记。 */
.group-row { display: grid; grid-template-columns: 66px minmax(0, 1fr) auto; grid-template-areas: 'select identity actions' 'select projects actions' 'select times actions'; align-items: center; gap: 2px 6px; padding: 7px 9px; border-bottom: 1px solid var(--workspace-line); cursor: pointer; transition: background-color 0.16s ease; }
.group-row:last-child { border-bottom: 0; }
.group-row:hover { background: var(--workspace-hover); }
.group-row.selected { background: var(--workspace-pink-soft); }
.group-row.editing { border-left: 3px solid var(--workspace-pink); background: var(--workspace-pink-soft); }
.group-row.editing .group-name-button { color: var(--workspace-pink-dark); }
.group-row.dragging { opacity: 0.5; }
.group-row.drag-over { border-top: 2px solid var(--workspace-pink); }
.row-select-cell { grid-area: select; display: flex; align-items: center; align-self: center; flex-wrap: nowrap; gap: 3px; padding-top: 1px; }
.row-drag-handle { display: inline-flex; flex: 0 0 16px; justify-content: center; color: var(--workspace-muted); cursor: grab; }
.row-identity { grid-area: identity; min-width: 0; }
.group-name-button { display: block; max-width: 100%; padding: 0; overflow: hidden; border: 0; background: transparent; color: var(--workspace-ink); font-size: 13px; font-weight: 800; text-align: left; text-overflow: ellipsis; white-space: nowrap; cursor: pointer; }
.group-category-line { display: flex; align-items: center; flex-wrap: wrap; gap: 4px; margin-top: 2px; }
.category-tag,
.read-error-tag { max-width: 100%; padding: 0 6px; overflow: hidden; border: 1px solid var(--workspace-line); border-radius: 5px; background: var(--workspace-surface-soft); color: var(--workspace-muted); font-size: 10px; line-height: 18px; text-overflow: ellipsis; white-space: nowrap; }
.category-tag { cursor: pointer; }
.read-error-tag { color: var(--workspace-warning); }
.favorite-button,
.inline-category-button { display: inline-flex; align-items: center; justify-content: center; width: 24px; height: 24px; padding: 0; border: 0; border-radius: 6px; background: transparent; color: var(--workspace-muted); cursor: pointer; }
.favorite-button.active,
.favorite-button:hover,
.inline-category-button:hover { background: var(--workspace-pink-soft); color: var(--workspace-pink); }
.row-projects { grid-area: projects; display: flex; align-items: baseline; gap: 5px; }
.row-projects strong { color: var(--workspace-green); font-size: 12px; font-variant-numeric: tabular-nums; }
.row-projects span,
.row-times { color: var(--workspace-muted); font-size: 10px; }
.row-times { grid-area: times; display: flex; flex-wrap: wrap; gap: 4px 9px; }
.row-times span { display: inline-flex; align-items: center; gap: 4px; }
.row-actions { grid-area: actions; display: flex; flex-direction: column; gap: 6px; }
.row-action.start { padding: 0 10px; border-color: var(--workspace-green); background: rgba(47, 147, 125, 0.1); color: #1f7360; }
.row-action.start:hover:not(:disabled) { background: var(--workspace-green); color: #fff; }
.row-action:hover:not(:disabled) { background: var(--workspace-hover); }
.mobile-order-actions { display: flex; gap: 3px; }
.mobile-order-actions button { min-height: 26px; padding: 0 5px; color: var(--workspace-muted); }

/* 加载、空列表和异常状态保持在中间列表栏内。 */
.workspace-state { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 10px; min-height: 300px; padding: 24px 16px; color: var(--workspace-muted); text-align: center; }
.workspace-state > .anticon { color: var(--workspace-pink); font-size: 32px; }
.workspace-state h2 { margin: 0; color: var(--workspace-ink); font-size: 16px; }
.workspace-state p { margin: 0 0 8px; font-size: 12px; }
.error-state > .anticon { color: var(--workspace-warning); }
.skeleton-row { display: grid; grid-template-columns: 24px minmax(0, 1fr) 32px 36px; align-items: center; gap: 12px; min-height: 88px; padding: 12px; border-bottom: 1px solid var(--workspace-line); }
.skeleton-row span { height: 12px; border-radius: 4px; background: linear-gradient(90deg, var(--workspace-pink-soft), var(--workspace-surface), var(--workspace-pink-soft)); background-size: 220% 100%; animation: skeleton-move 1.2s linear infinite; }
.spinning { animation: workspace-spin 0.8s linear infinite; }

/* 批量选择始终独立于当前编辑组，避免覆盖编辑器底部内容。 */
.selection-bar { position: fixed; z-index: 80; right: 18px; bottom: 18px; left: 18px; display: flex; align-items: center; justify-content: space-between; gap: 14px; max-width: 980px; margin: auto; padding: 10px 12px; border: 1px solid var(--workspace-line); border-radius: 12px; background: var(--workspace-surface); box-shadow: var(--workspace-shadow); }
.selection-summary { display: flex; align-items: center; gap: 10px; min-width: 0; padding: 0; border: 0; background: transparent; color: var(--workspace-ink); text-align: left; cursor: pointer; }
.selection-count { display: grid; place-items: center; flex-shrink: 0; width: 34px; height: 34px; border-radius: 9px; background: var(--workspace-pink); color: #fff; font-weight: 800; }
.selection-summary span:last-child { display: flex; flex-direction: column; min-width: 0; }
.selection-summary small { color: var(--workspace-muted); font-size: 10px; }
.selection-summary strong { max-width: 270px; overflow: hidden; font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
.selection-actions { display: flex; gap: 7px; flex-shrink: 0; }
.selection-rise-enter-active,
.selection-rise-leave-active { transition: opacity 0.18s ease, transform 0.18s ease; }
.selection-rise-enter-from,
.selection-rise-leave-to { opacity: 0; transform: translateY(12px); }

/* 弹窗由 Vue 传送到页面根部，局部变量也在表单和已选列表根节点声明。 */
.workspace-form { display: flex; flex-direction: column; gap: 17px; padding-top: 4px; }
.workspace-form label { display: flex; flex-direction: column; gap: 7px; }
.workspace-form label > span { font-size: 12px; font-weight: 800; }
.form-help { margin: -5px 0 0; color: var(--workspace-muted); font-size: 11px; }
.color-swatches { display: flex; flex-wrap: wrap; gap: 9px; }
.color-swatches button { width: 25px; height: 25px; border: 3px solid var(--workspace-surface); border-radius: 6px; box-shadow: 0 0 0 1px var(--workspace-line); cursor: pointer; }
.color-swatches button.active { box-shadow: 0 0 0 2px var(--workspace-pink); }
.ordered-member-list,
.selected-list-dialog { max-height: 260px; overflow: auto; border: 1px solid var(--workspace-line); border-radius: 7px; background: var(--workspace-surface); }
.ordered-member-row,
.selected-list-row { display: grid; grid-template-columns: 28px minmax(0, 1fr) 30px 30px 30px; align-items: center; min-height: 40px; padding: 0 7px; border-bottom: 1px solid var(--workspace-line); }
.ordered-member-row:last-child,
.selected-list-row:last-child { border-bottom: 0; }
.ordered-member-row > span,
.selected-list-row > span { color: var(--workspace-muted); font-size: 10px; }
.ordered-member-row strong,
.selected-list-row strong { overflow: hidden; font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
.ordered-member-row button,
.selected-list-row button { width: 26px; height: 26px; padding: 0; border: 0; border-radius: 5px; background: transparent; color: var(--workspace-muted); cursor: pointer; }
.ordered-member-row button:hover,
.selected-list-row button:hover { background: var(--workspace-pink-soft); color: var(--workspace-pink); }
.ordered-member-row button.remove,
.selected-list-row button.remove,
.danger-text-button { color: var(--workspace-danger); }
.danger-text-button { align-self: flex-start; padding: 4px 0; border: 0; background: transparent; font-weight: 700; cursor: pointer; }
.category-mode-switch { display: grid; grid-template-columns: repeat(3, 1fr); gap: 6px; padding: 3px; border-radius: 7px; background: var(--workspace-surface-soft); }
.category-mode-switch button { min-height: 32px; border: 0; border-radius: 5px; background: transparent; color: var(--workspace-muted); font-weight: 700; cursor: pointer; }
.category-mode-switch button.active { background: var(--workspace-pink-soft); color: var(--workspace-pink-dark); }
.starting-overlay { position: fixed; z-index: 2000; inset: 0; display: grid; place-items: center; background: rgba(20, 20, 38, 0.45); backdrop-filter: blur(5px); }
.starting-panel { display: flex; align-items: center; flex-direction: column; gap: 10px; width: min(360px, calc(100vw - 36px)); padding: 30px; border-radius: 14px; background: var(--workspace-surface); color: var(--workspace-ink); box-shadow: var(--workspace-shadow); }
.starting-panel > .anticon { color: var(--workspace-pink); font-size: 34px; }
.starting-panel strong { font-size: 17px; }
.starting-panel span { color: var(--workspace-muted); font-size: 12px; }
.group-workspace button:focus-visible,
.workspace-form button:focus-visible,
.selected-list-dialog button:focus-visible { outline: 2px solid var(--workspace-pink); outline-offset: 2px; }

/* 望月主题变量与 Ant Design 控件覆写放在文末非 scoped 样式中，避免 html[data-theme='dark'] 被附加 data-v 属性导致失效。 */

/* 临界桌面宽度优先保障编辑区，1024px 及以下切换为单栏视图。 */
@media (min-width: 1025px) and (max-width: 1360px) {
  .workspace-shell { grid-template-columns: 184px 310px minmax(0, 1fr); gap: 10px; }
  .workspace-sidebar { padding-inline: 8px; }
}
@media (max-width: 1024px) {
  .group-workspace { height: auto; min-height: 100dvh; overflow: visible; padding-bottom: 24px; }
  .workspace-shell { display: block; flex: none; height: auto; min-height: 0; }
  .desktop-sidebar { display: none; }
  .workspace-main { overflow: visible; }
  .workspace-editor { height: calc(100dvh - 120px); min-height: 460px; }
  .mobile-sidebar-button { display: inline-flex; width: 34px; padding: 0; }
  .workspace-toolbar { grid-template-columns: 34px minmax(0, 1fr) 140px auto; }
  .workspace-search { grid-column: 2; grid-row: 1; }
  .group-row { grid-template-columns: 68px minmax(0, 1fr) auto; }
  .row-select-cell { gap: 8px; }
}
@media (max-width: 640px) {
  .group-workspace { padding: 10px 10px 24px; }
  .group-workspace:has(.selection-bar) { padding-bottom: 136px; }
  .banner-content { flex-wrap: wrap; gap: 10px; }
  .banner-title-wrap h1 { font-size: 20px; }
  .banner-actions { margin-left: auto; }
  .banner-mark { display: none; }
  .workspace-toolbar { padding: 9px; }
  .toolbar-search-row { grid-template-columns: 34px minmax(0, 1fr); }
  .toolbar-action-row { gap: 6px; }
  .workspace-sort { width: 46%; min-width: 108px; }
  .toolbar-select-button { padding-inline: 7px; font-size: 11px; }
  .workspace-editor { height: calc(100dvh - 108px); min-height: 420px; }
  .selection-bar { right: 8px; bottom: calc(8px + env(safe-area-inset-bottom)); left: 8px; flex-direction: column; align-items: stretch; gap: 8px; padding: 9px; }
  .selection-summary strong { max-width: calc(100vw - 90px); }
  .selection-actions { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 5px; }
  .selection-actions button { min-height: 36px; gap: 4px; padding: 0 4px; font-size: 11px; white-space: nowrap; }
}
@keyframes workspace-spin { to { transform: rotate(360deg); } }
@keyframes skeleton-move { to { background-position: -220% 0; } }
@media (prefers-reduced-motion: reduce) {
  .group-row,
  .selection-rise-enter-active,
  .selection-rise-leave-active { transition: none; }
  .spinning,
  .skeleton-row span { animation: none; }
}
</style>

<style>
/* 深色主题变量与弹窗覆写使用全局选择器。 */
html[data-theme='dark'] .group-workspace,
html[data-theme='dark'] .workspace-form,
html[data-theme='dark'] .selected-list-dialog {
  --workspace-pink: var(--abgi-accent, #1668dc);
  --workspace-pink-dark: var(--abgi-accent-text, #7fb2ff);
  --workspace-pink-soft: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22));
  --workspace-ink: var(--abgi-text, #e3e9f6);
  --workspace-muted: var(--abgi-text-secondary, #93a2c3);
  --workspace-line: var(--abgi-border, rgba(160, 185, 235, 0.22));
  --workspace-green: var(--abgi-accent-text, #7fb2ff);
  --workspace-surface: var(--abgi-surface-solid, #1b2540);
  --workspace-surface-soft: var(--abgi-surface-2, #18233e);
  --workspace-hover: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12));
  --workspace-field: var(--abgi-field, #0f1628);
  --workspace-danger: var(--abgi-danger, #ff7875);
  --workspace-warning: var(--abgi-warning, #e9bb79);
  --workspace-shadow: var(--abgi-shadow, 0 8px 28px rgba(0, 0, 0, 0.15));
}
html[data-theme='dark'] .group-workspace { background: var(--abgi-bg-gradient); }
html[data-theme='dark'] .group-workspace .category-tag { background: var(--workspace-pink-soft) !important; border-color: var(--workspace-line) !important; color: var(--workspace-ink) !important; }
html[data-theme='dark'] .group-workspace .favorite-button.active { color: var(--workspace-pink-dark); }
html[data-theme='dark'] .group-workspace .workspace-toolbar .ant-input-affix-wrapper,
html[data-theme='dark'] .group-workspace .workspace-toolbar .ant-select-selector {
  background: var(--workspace-field) !important;
  border-color: var(--workspace-line) !important;
  color: var(--workspace-ink) !important;
}
html[data-theme='dark'] .group-workspace .workspace-toolbar .ant-input,
html[data-theme='dark'] .group-workspace .workspace-toolbar .ant-select-selection-item,
html[data-theme='dark'] .group-workspace .workspace-toolbar .ant-select-arrow,
html[data-theme='dark'] .group-workspace .workspace-toolbar .ant-input-prefix {
  color: var(--workspace-ink) !important;
  background: transparent !important;
}
html[data-theme='dark'] .workspace-mobile-drawer :is(.ant-drawer-content, .ant-drawer-header, .ant-drawer-body) {
  background: var(--abgi-surface-solid);
  border-color: var(--abgi-border);
  color: var(--abgi-text);
}
html[data-theme='dark'] .workspace-mobile-drawer :is(.ant-drawer-title, .ant-drawer-close) { color: var(--abgi-text); }
</style>
