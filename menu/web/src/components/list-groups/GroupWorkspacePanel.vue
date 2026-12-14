<template>
  <div class="group-workspace">
    <div class="workspace-sky-bg" aria-hidden="true">
      <span class="workspace-cloud cloud-one"></span>
      <span class="workspace-cloud cloud-two"></span>
      <span class="workspace-sakura sakura-one"></span>
      <span class="workspace-sakura sakura-two"></span>
      <span class="workspace-sakura sakura-three"></span>
    </div>

    <header class="workspace-banner">
      <div class="banner-content">
        <div class="banner-title-wrap">
          <span class="banner-mark"><RocketOutlined /></span>
          <div>
            <p class="banner-eyebrow">SAKURA SCRIPT STUDIO</p>
            <h1>调度圣坛</h1>
            <p class="banner-subtitle">将诸般术式收归圣坛，编列阵式，一键唤醒命运之轮</p>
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

    <section class="workspace-status-rail" aria-label="配置组工作台概览">
      <button
        type="button"
        class="status-lane rose-lane"
        :class="{ active: activeFilter === 'all' }"
        :aria-pressed="activeFilter === 'all'"
        @click="selectFilter('all')"
      >
        <span class="lane-signal"></span>
        <span class="lane-copy"><small>配置组</small><strong>{{ groups.length }} 个</strong></span>
        <UnorderedListOutlined />
      </button>
      <button
        type="button"
        class="status-lane lavender-lane"
        :class="{ active: activeFilter === 'favorite' }"
        :aria-pressed="activeFilter === 'favorite'"
        @click="selectFilter('favorite')"
      >
        <span class="lane-signal"></span>
        <span class="lane-copy"><small>收藏</small><strong>{{ favoriteCount }} 个</strong></span>
        <StarFilled />
      </button>
      <button
        type="button"
        class="status-lane mint-lane"
        :class="{ active: activeFilter === 'recent' }"
        :aria-pressed="activeFilter === 'recent'"
        @click="selectFilter('recent')"
      >
        <span class="lane-signal"></span>
        <span class="lane-copy"><small>最近启动</small><strong>{{ recentCount }} 个</strong></span>
        <ClockCircleOutlined />
      </button>
      <div class="status-health">
        <div><small>启用项目</small><strong>{{ enabledProjectTotal }}</strong></div>
        <div><small>全部项目</small><strong>{{ projectTotal }}</strong></div>
        <div><small>分类</small><strong>{{ categories.length }}</strong></div>
        <div><small>快捷组合</small><strong>{{ quickSets.length }}</strong></div>
        <div><small>已选</small><strong>{{ selectedNames.length }}</strong></div>
      </div>
    </section>

    <div class="workspace-shell">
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

      <main class="workspace-main">
        <div class="workspace-toolbar">
          <button type="button" class="mobile-sidebar-button" aria-label="打开分类和快捷组合" @click="sidebarOpen = true">
            <MenuOutlined />
          </button>
          <a-input
            v-model:value="searchKeyword"
            allow-clear
            class="workspace-search"
            placeholder="搜索配置组或分类"
          >
            <template #prefix><SearchOutlined /></template>
          </a-input>
          <a-select v-model:value="sortMode" class="workspace-sort" :options="sortOptions" @change="saveSortMode" />
          <button type="button" class="toolbar-select-button" @click="toggleSelectVisible">
            <CheckSquareOutlined />
            <span>{{ allVisibleSelected ? '取消当前结果' : '全选当前结果' }}</span>
          </button>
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
          <div class="group-list-head" aria-hidden="true">
            <span></span>
            <span>配置组</span>
            <span>项目</span>
            <span>时间</span>
            <span>操作</span>
          </div>

          <article
            v-for="group in filteredGroups"
            :key="group.name"
            class="group-row"
            :class="{
              selected: selectedSet.has(group.name),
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
          >
            <div class="row-select-cell">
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
              <button type="button" class="group-name-button" :title="group.name" @click="emit('open-detail', group.name)">
                {{ group.name }}
              </button>
              <div class="group-category-line">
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
                <span v-if="group.categoryIds.length === 0" class="uncategorized-tag">未分类</span>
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

            <div class="row-actions">
              <button
                type="button"
                class="row-action start"
                :disabled="isStarting || group.readError"
                @click="startOneGroup(group)"
              >
                <LoadingOutlined v-if="startingGroupName === group.name" />
                <PlayCircleOutlined v-else />
                <span>启动</span>
              </button>
              <button type="button" class="row-action detail" @click="emit('open-detail', group.name)">
                <SettingOutlined />
                <span>详情</span>
              </button>
              <div v-if="canManualReorder" class="mobile-order-actions">
                <button type="button" aria-label="上移" @click="moveVisibleGroup(group.name, -1)"><ArrowUpOutlined /></button>
                <button type="button" aria-label="下移" @click="moveVisibleGroup(group.name, 1)"><ArrowDownOutlined /></button>
              </div>
            </div>
          </article>
        </div>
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
        <p class="form-help">创建后会直接打开详情，可以继续添加 JS 或地图追踪路线。</p>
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
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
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
  SettingOutlined,
  StarFilled,
  StarOutlined,
  TagsOutlined,
  ThunderboltOutlined,
  UnorderedListOutlined,
  WarningOutlined
} from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'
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

const emit = defineEmits(['open-detail'])
const router = useRouter()

const LEGACY_LAST_START_KEY = 'listGroups.lastStartTimes'
const LEGACY_QUICK_SET_KEY = 'listGroups.customGroups'
const MIGRATION_KEY = 'listGroups.workspaceMigrated.v1'

const loading = ref(true)
const refreshing = ref(false)
const loadError = ref('')
const groups = ref([])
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
const isStarting = computed(() => Boolean(startingGroupName.value) || batchStarting.value)

const decoratedCategories = computed(() => categories.value.map(category => {
  const validCount = category.members.filter(member => groupMap.value.has(member.groupName)).length
  return { ...category, validCount, missingCount: category.members.length - validCount }
}))

const decoratedQuickSets = computed(() => quickSets.value.map(quickSet => {
  const validCount = quickSet.members.filter(member => groupMap.value.has(member.groupName)).length
  return { ...quickSet, validCount, missingCount: quickSet.members.length - validCount }
}))

const recentCount = computed(() => groups.value.filter(group => group.lastStartedAt).length)
const favoriteCount = computed(() => groups.value.filter(group => group.favorite).length)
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

const startOneGroup = async group => {
  if (isStarting.value) return
  startingGroupName.value = group.name
  try {
    const response = await apiMethods.startGroups([group.name])
    if (response?.status === 'error') throw new Error(response.message || '启动失败')
    group.lastStartedAt = new Date().toISOString()
    message.success(`已启动「${group.name}」`)
    await loadWorkspace({ silent: true, skipMigration: true })
  } catch (error) {
    message.error(error?.message || '启动失败')
  } finally {
    startingGroupName.value = ''
  }
}

const startGroupNames = async (names, successText) => {
  const validNames = names.filter(name => groupMap.value.has(name))
  if (validNames.length === 0 || isStarting.value) return false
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
  } finally {
    batchStarting.value = false
    activeStartCount.value = 0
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
    emit('open-detail', name)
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

onMounted(() => {
  loadWorkspace()
})
</script>

<style scoped>
@import '../../assets/css2.css';

.group-workspace {
  --workspace-pink: #d94c8c;
  --workspace-pink-dark: #b72d6f;
  --workspace-pink-soft: #fff0f6;
  --workspace-ink: #332a30;
  --workspace-muted: #7e6b75;
  --workspace-line: #eadde4;
  --workspace-green: #2f937d;
  min-height: 100vh;
  padding-bottom: 96px;
  background: #f7f7fa;
  color: var(--workspace-ink);
  font-family: 'M PLUS Rounded 1c', 'Microsoft YaHei', sans-serif;
}

.workspace-banner {
  position: relative;
  height: 94px;
  overflow: hidden;
  background: #c64b85;
  color: #fff;
}

.banner-carousel,
.banner-carousel img,
.banner-tint {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}

.banner-carousel img {
  object-fit: cover;
  opacity: 0;
  transform: scale(1.02);
  transition: opacity 0.8s ease;
}

.banner-carousel img.active {
  opacity: 1;
}

.banner-tint {
  background: linear-gradient(90deg, rgba(112, 28, 69, 0.9), rgba(180, 55, 113, 0.72) 48%, rgba(42, 35, 50, 0.52));
}

.banner-content {
  position: relative;
  z-index: 1;
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: min(1500px, 100%);
  height: 100%;
  margin: 0 auto;
  padding: 0 26px;
}

.banner-title-wrap {
  display: flex;
  align-items: center;
  min-width: 0;
  gap: 14px;
}

.banner-mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  border: 1px solid rgba(255, 255, 255, 0.52);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.14);
  font-size: 11px;
  font-weight: 900;
  backdrop-filter: blur(8px);
}

.banner-title-wrap h1 {
  margin: 0;
  font-size: 24px;
  font-weight: 800;
  letter-spacing: 0;
}

.banner-title-wrap p {
  margin: 3px 0 0;
  color: rgba(255, 255, 255, 0.82);
  font-size: 12px;
}

.banner-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.banner-icon-button,
.banner-create-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 36px;
  border: 1px solid rgba(255, 255, 255, 0.48);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.13);
  color: #fff;
  cursor: pointer;
  backdrop-filter: blur(8px);
}

.banner-icon-button {
  width: 36px;
  padding: 0;
}

.banner-create-button {
  gap: 7px;
  padding: 0 14px;
  background: #fff;
  color: #a92967;
  font-weight: 800;
}

.banner-icon-button:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.spinning {
  animation: workspace-spin 0.8s linear infinite;
}

@keyframes workspace-spin { to { transform: rotate(360deg); } }

.workspace-shell {
  display: grid;
  grid-template-columns: 238px minmax(0, 1fr);
  width: min(1500px, 100%);
  min-height: calc(100vh - 94px);
  margin: 0 auto;
}

.workspace-sidebar {
  padding: 22px 16px 40px 20px;
  border-right: 1px solid var(--workspace-line);
  background: #fbfafc;
}

.workspace-main {
  min-width: 0;
  padding: 20px 24px 48px;
}

.workspace-toolbar {
  position: sticky;
  top: 0;
  z-index: 10;
  display: grid;
  grid-template-columns: minmax(240px, 1fr) 156px auto;
  gap: 10px;
  padding: 0 0 12px;
  background: #f7f7fa;
}

.workspace-search,
.workspace-sort {
  width: 100%;
}

.toolbar-select-button,
.mobile-sidebar-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  min-height: 32px;
  padding: 0 12px;
  border: 1px solid #ddced6;
  border-radius: 7px;
  background: #fff;
  color: #68545f;
  font-weight: 700;
  cursor: pointer;
}

.mobile-sidebar-button {
  display: none;
  width: 34px;
  padding: 0;
}

.workspace-result-line {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 30px;
  margin-bottom: 7px;
  color: var(--workspace-muted);
  font-size: 12px;
}

.workspace-result-line strong {
  margin-right: 7px;
  color: #473740;
}

.manual-order-note {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: #b14376;
}

.manual-order-note.muted {
  color: #9b8992;
}

.group-list {
  overflow: hidden;
  border: 1px solid var(--workspace-line);
  border-radius: 8px;
  background: #fff;
}

.group-list-head,
.group-row {
  display: grid;
  grid-template-columns: 82px minmax(250px, 1fr) 116px 186px 188px;
  align-items: center;
}

.group-list-head {
  min-height: 38px;
  padding: 0 12px;
  border-bottom: 1px solid var(--workspace-line);
  background: #faf7f9;
  color: #8b7580;
  font-size: 11px;
  font-weight: 800;
}

.group-row {
  min-height: 64px;
  padding: 7px 12px;
  border-bottom: 1px solid #f0e7ec;
  transition: background-color 0.16s ease, border-color 0.16s ease;
}

.group-row:last-child {
  border-bottom: 0;
}

.group-row:hover {
  background: #fffafd;
}

.group-row.selected {
  background: #fff0f6;
  box-shadow: inset 3px 0 0 var(--workspace-pink);
}

.group-row.dragging {
  opacity: 0.55;
}

.group-row.drag-over {
  box-shadow: inset 0 2px 0 var(--workspace-pink);
}

.row-select-cell {
  display: flex;
  align-items: center;
  gap: 9px;
}

.favorite-button,
.inline-category-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  padding: 0;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: #b9a5af;
  cursor: pointer;
}

.favorite-button:hover,
.favorite-button.active {
  background: #ffe5f0;
  color: #d44487;
}

.row-drag-handle {
  color: #c0adb6;
  cursor: grab;
}

.row-identity {
  min-width: 0;
  padding-right: 14px;
}

.group-name-button {
  display: block;
  max-width: 100%;
  padding: 0;
  overflow: hidden;
  border: 0;
  background: transparent;
  color: #392c34;
  font-size: 14px;
  font-weight: 800;
  text-align: left;
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: pointer;
}

.group-name-button:hover {
  color: var(--workspace-pink-dark);
}

.group-category-line {
  display: flex;
  align-items: center;
  min-width: 0;
  gap: 5px;
  margin-top: 5px;
  overflow: hidden;
}

.category-tag,
.uncategorized-tag,
.read-error-tag {
  flex: 0 0 auto;
  max-width: 112px;
  padding: 1px 6px;
  overflow: hidden;
  border: 1px solid #e1d5db;
  border-radius: 5px;
  background: #f7f4f6;
  color: #806d77;
  font-size: 10px;
  line-height: 17px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.category-tag {
  cursor: pointer;
}

.uncategorized-tag {
  border-style: dashed;
}

.read-error-tag {
  border-color: #e5ae63;
  background: #fff7e8;
  color: #a05f12;
}

.inline-category-button {
  width: 22px;
  height: 22px;
}

.row-projects {
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.row-projects strong {
  color: #356f64;
  font-size: 14px;
  font-variant-numeric: tabular-nums;
}

.row-projects span,
.row-times span {
  color: #93818b;
  font-size: 10px;
}

.row-times {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.row-times span {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.row-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 7px;
}

.row-action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 78px;
  height: 32px;
  gap: 6px;
  border: 1px solid;
  border-radius: 7px;
  background: #fff;
  font-size: 12px;
  font-weight: 800;
  cursor: pointer;
}

.row-action.start {
  border-color: #a8d5ca;
  color: #277c69;
}

.row-action.detail {
  border-color: #ebbad0;
  color: #b72d6f;
}

.row-action:hover:not(:disabled) {
  transform: translateY(-1px);
}

.row-action:disabled {
  opacity: 0.42;
  cursor: not-allowed;
}

.mobile-order-actions {
  display: none;
}

.workspace-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 360px;
  padding: 40px;
  border: 1px solid var(--workspace-line);
  border-radius: 8px;
  background: #fff;
  color: #967c89;
  text-align: center;
}

.workspace-state.compact {
  min-height: 280px;
}

.workspace-state > .anticon {
  color: #d96c9e;
  font-size: 36px;
}

.workspace-state h2 {
  margin: 15px 0 5px;
  color: #4a3842;
  font-size: 17px;
}

.workspace-state p {
  margin: 0 0 18px;
  font-size: 12px;
}

.error-state > .anticon {
  color: #ca7b24;
}

.state-action {
  min-height: 34px;
  padding: 0 16px;
  border: 0;
  border-radius: 7px;
  background: var(--workspace-pink);
  color: #fff;
  font-weight: 800;
  cursor: pointer;
}

.state-action.secondary {
  border: 1px solid #ddcad4;
  background: #fff;
  color: #725a66;
}

.workspace-skeleton {
  overflow: hidden;
  border: 1px solid var(--workspace-line);
  border-radius: 8px;
  background: #fff;
}

.skeleton-row {
  display: grid;
  grid-template-columns: 80px minmax(220px, 1fr) 120px 180px;
  align-items: center;
  min-height: 64px;
  gap: 20px;
  padding: 0 14px;
  border-bottom: 1px solid #f0e7ec;
}

.skeleton-row span {
  height: 12px;
  border-radius: 4px;
  background: linear-gradient(90deg, #f2e9ee, #faf6f8, #f2e9ee);
  background-size: 220% 100%;
  animation: skeleton-move 1.2s linear infinite;
}

@keyframes skeleton-move { to { background-position: -220% 0; } }

.selection-bar {
  position: fixed;
  z-index: 80;
  right: 24px;
  bottom: 20px;
  left: max(262px, calc((100vw - 1500px) / 2 + 262px));
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  max-width: 980px;
  min-height: 62px;
  margin: 0 auto;
  padding: 10px 12px 10px 16px;
  border: 1px solid #e5c5d4;
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.96);
  box-shadow: 0 14px 34px rgba(91, 48, 70, 0.18);
  backdrop-filter: blur(18px);
}

.selection-summary {
  display: flex;
  align-items: center;
  min-width: 0;
  gap: 10px;
  padding: 0;
  border: 0;
  background: transparent;
  text-align: left;
  cursor: pointer;
}

.selection-count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  flex: 0 0 auto;
  border-radius: 7px;
  background: var(--workspace-pink);
  color: #fff;
  font-weight: 900;
}

.selection-summary span:last-child {
  display: flex;
  min-width: 0;
  flex-direction: column;
}

.selection-summary small {
  color: #9c8792;
  font-size: 10px;
}

.selection-summary strong {
  max-width: 270px;
  overflow: hidden;
  color: #4a3741;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.selection-actions {
  display: flex;
  align-items: center;
  gap: 7px;
}

.selection-actions button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 34px;
  gap: 6px;
  padding: 0 11px;
  border: 1px solid #dfd0d7;
  border-radius: 7px;
  background: #fff;
  color: #6d5662;
  font-size: 12px;
  font-weight: 800;
  cursor: pointer;
}

.selection-actions .selection-start {
  border-color: var(--workspace-pink);
  background: var(--workspace-pink);
  color: #fff;
}

.selection-rise-enter-active,
.selection-rise-leave-active {
  transition: opacity 0.18s ease, transform 0.18s ease;
}

.selection-rise-enter-from,
.selection-rise-leave-to {
  opacity: 0;
  transform: translateY(14px);
}

.workspace-form {
  display: flex;
  flex-direction: column;
  gap: 17px;
  padding-top: 4px;
}

.workspace-form label {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.workspace-form label > span {
  color: #58434e;
  font-size: 12px;
  font-weight: 800;
}

.form-help {
  margin: -5px 0 0;
  color: #8e7883;
  font-size: 11px;
}

.color-swatches {
  display: flex;
  flex-wrap: wrap;
  gap: 9px;
}

.color-swatches button {
  width: 25px;
  height: 25px;
  border: 3px solid #fff;
  border-radius: 6px;
  box-shadow: 0 0 0 1px #d9cbd2;
  cursor: pointer;
}

.color-swatches button.active {
  box-shadow: 0 0 0 2px #3e3037;
}

.ordered-member-list,
.selected-list-dialog {
  display: flex;
  max-height: 260px;
  flex-direction: column;
  overflow: auto;
  border: 1px solid #eadde4;
  border-radius: 7px;
}

.ordered-member-row,
.selected-list-row {
  display: grid;
  grid-template-columns: 28px minmax(0, 1fr) 30px 30px 30px;
  align-items: center;
  min-height: 40px;
  padding: 0 7px;
  border-bottom: 1px solid #f0e7ec;
}

.ordered-member-row:last-child,
.selected-list-row:last-child {
  border-bottom: 0;
}

.ordered-member-row > span,
.selected-list-row > span {
  color: #a28d97;
  font-size: 10px;
}

.ordered-member-row strong,
.selected-list-row strong {
  min-width: 0;
  overflow: hidden;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ordered-member-row button,
.selected-list-row button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  padding: 0;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: #8f7884;
  cursor: pointer;
}

.ordered-member-row button:hover,
.selected-list-row button:hover {
  background: #fff0f6;
  color: #bd3374;
}

.ordered-member-row button.remove,
.selected-list-row button.remove {
  color: #c45c5c;
}

.danger-text-button {
  align-self: flex-start;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 0;
  border: 0;
  background: transparent;
  color: #bd4545;
  font-weight: 700;
  cursor: pointer;
}

.category-mode-switch {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 6px;
  padding: 3px;
  border-radius: 7px;
  background: #f5eff2;
}

.category-mode-switch button {
  min-height: 32px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: #806a75;
  font-weight: 800;
  cursor: pointer;
}

.category-mode-switch button.active {
  background: #fff;
  color: #b72d6f;
  box-shadow: 0 2px 8px rgba(73, 45, 59, 0.09);
}

.starting-overlay {
  position: fixed;
  z-index: 2000;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(42, 30, 37, 0.38);
  backdrop-filter: blur(5px);
}

.starting-panel {
  display: flex;
  width: min(360px, calc(100vw - 36px));
  flex-direction: column;
  align-items: center;
  gap: 8px;
  padding: 30px;
  border-radius: 8px;
  background: #fff;
  box-shadow: 0 24px 60px rgba(32, 20, 26, 0.25);
}

.starting-panel > .anticon {
  color: var(--workspace-pink);
  font-size: 34px;
  animation: rocket-float 1s ease-in-out infinite alternate;
}

.starting-panel strong {
  margin-top: 5px;
  color: #4c3641;
  font-size: 17px;
}

.starting-panel span {
  color: #8d7882;
  font-size: 12px;
}

@keyframes rocket-float { to { transform: translateY(-5px); } }

button:focus-visible {
  outline: 2px solid var(--workspace-pink);
  outline-offset: 2px;
}

@media (max-width: 1100px) {
  .group-list-head,
  .group-row {
    grid-template-columns: 76px minmax(220px, 1fr) 100px 150px 168px;
  }

  .row-times span:last-child {
    display: none;
  }
}

@media (max-width: 820px) {
  .group-workspace {
    padding-bottom: 124px;
  }

  .workspace-banner {
    height: 76px;
  }

  .banner-content {
    padding: 0 14px;
  }

  .banner-mark,
  .banner-title-wrap p {
    display: none;
  }

  .banner-title-wrap h1 {
    font-size: 19px;
  }

  .banner-create-button {
    width: 36px;
    padding: 0;
  }

  .banner-create-button span {
    display: none;
  }

  .workspace-shell {
    display: block;
    min-height: calc(100vh - 76px);
  }

  .desktop-sidebar {
    display: none;
  }

  .workspace-main {
    padding: 12px;
  }

  .workspace-toolbar {
    grid-template-columns: 34px minmax(0, 1fr) 120px;
    gap: 7px;
    padding-bottom: 9px;
  }

  .mobile-sidebar-button {
    display: inline-flex;
  }

  .toolbar-select-button {
    grid-column: 1 / -1;
    min-height: 34px;
  }

  .workspace-result-line {
    padding: 0 2px;
  }

  .manual-order-note {
    font-size: 10px;
  }

  .group-list {
    border: 0;
    background: transparent;
  }

  .group-list-head {
    display: none;
  }

  .group-row {
    display: grid;
    grid-template-columns: 70px minmax(0, 1fr) auto;
    grid-template-areas:
      'select identity actions'
      'select times actions'
      'projects projects projects';
    min-height: 104px;
    margin-bottom: 8px;
    padding: 10px;
    border: 1px solid var(--workspace-line);
    border-radius: 8px;
    background: #fff;
  }

  .row-select-cell { grid-area: select; align-self: start; padding-top: 4px; }
  .row-identity { grid-area: identity; padding-right: 8px; }
  .row-projects { grid-area: projects; flex-direction: row; align-items: baseline; gap: 6px; padding: 8px 0 0 70px; }
  .row-times { grid-area: times; flex-direction: row; margin-top: 7px; }
  .row-actions { grid-area: actions; flex-direction: column; }

  .row-action {
    min-width: 70px;
    height: 32px;
  }

  .mobile-order-actions {
    display: flex;
    gap: 4px;
  }

  .mobile-order-actions button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 28px;
    padding: 0;
    border: 1px solid #e2d4db;
    border-radius: 6px;
    background: #fff;
    color: #806b76;
  }

  .row-drag-handle {
    display: none;
  }

  .selection-bar {
    right: 8px;
    bottom: calc(8px + env(safe-area-inset-bottom));
    left: 8px;
    flex-direction: column;
    align-items: stretch;
    gap: 8px;
    padding: 9px;
  }

  .selection-summary {
    padding: 0 3px;
  }

  .selection-summary strong {
    max-width: calc(100vw - 90px);
  }

  .selection-actions {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
  }

  .selection-actions button {
    min-width: 0;
    padding: 0 7px;
  }
}

@media (max-width: 520px) {
  .workspace-toolbar {
    grid-template-columns: 34px minmax(0, 1fr);
  }

  .workspace-sort {
    grid-column: 1 / -1;
  }

  .row-times span:last-child {
    display: none;
  }

  .selection-actions {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }

  .selection-actions .selection-start {
    grid-column: auto;
  }

  .selection-actions button {
    min-height: 38px;
    gap: 3px;
    padding: 0 4px;
    font-size: 11px;
    white-space: nowrap;
  }
}

@media (prefers-reduced-motion: reduce) {
  .banner-carousel img,
  .group-row,
  .selection-rise-enter-active,
  .selection-rise-leave-active {
    transition: none;
  }

  .spinning,
  .skeleton-row span,
  .starting-panel > .anticon {
    animation: none;
  }
}

/* 与 OBS 录制小屋统一的樱花天空视觉 */
.group-workspace {
  --workspace-pink: #ff69b4;
  --workspace-pink-dark: #d64f94;
  --workspace-pink-soft: #fff0f5;
  --workspace-ink: #5d4d68;
  --workspace-muted: #8b7d96;
  --workspace-line: rgba(255, 183, 197, 0.58);
  --workspace-green: #45aa91;
  position: relative;
  isolation: isolate;
  overflow: hidden;
  padding: 16px 16px 110px;
  background: linear-gradient(135deg, #fff0f5 0%, #f1edff 52%, #e5fbfb 100%);
  color: var(--workspace-ink);
  font-family: 'M PLUS Rounded 1c', 'Microsoft YaHei', sans-serif;
}

.workspace-sky-bg {
  position: absolute;
  z-index: -1;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
}

.workspace-cloud {
  position: absolute;
  display: block;
  width: 210px;
  height: 52px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.68);
  filter: blur(3px);
  animation: workspace-cloud-float 34s linear infinite;
}

.workspace-cloud::before,
.workspace-cloud::after {
  position: absolute;
  content: '';
  border-radius: 50%;
  background: inherit;
}

.workspace-cloud::before {
  top: -34px;
  left: 42px;
  width: 86px;
  height: 86px;
}

.workspace-cloud::after {
  top: -21px;
  right: 27px;
  width: 66px;
  height: 66px;
}

.cloud-one { top: 118px; left: -230px; }
.cloud-two { top: 54%; left: -310px; animation-delay: -17s; animation-duration: 44s; opacity: 0.72; }

.workspace-sakura {
  position: absolute;
  top: -22px;
  display: block;
  width: 12px;
  height: 18px;
  border-radius: 100% 0 100% 0;
  background: #ff9fbd;
  box-shadow: 5px 5px 0 rgba(255, 255, 255, 0.3);
  animation: workspace-sakura-fall 17s linear infinite;
}

.sakura-one { left: 18%; animation-delay: -4s; }
.sakura-two { left: 56%; animation-delay: -11s; animation-duration: 21s; }
.sakura-three { left: 84%; animation-delay: -7s; animation-duration: 19s; }

.workspace-banner {
  position: relative;
  z-index: 2;
  width: min(1720px, 100%);
  height: auto;
  margin: 0 auto;
  overflow: visible;
  background: transparent;
  color: var(--workspace-ink);
}

.banner-content {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  height: auto;
  padding: 4px 0 16px;
}

.banner-title-wrap {
  gap: 13px;
}

.banner-mark {
  width: 46px;
  height: 46px;
  border: 2px solid rgba(255, 255, 255, 0.92);
  border-radius: 14px;
  background: linear-gradient(135deg, #ff9aaf, #c9a6e3);
  box-shadow: 0 7px 20px rgba(255, 105, 180, 0.22);
  color: #fff;
  font-size: 22px;
  backdrop-filter: none;
}

.banner-title-wrap .banner-eyebrow {
  margin: 0 0 2px;
  color: var(--workspace-pink);
  font-size: 10px;
  font-weight: 700;
  line-height: 1.2;
}

.banner-title-wrap h1 {
  color: var(--workspace-ink);
  font-family: 'M PLUS Rounded 1c', 'Microsoft YaHei', sans-serif;
  font-size: 25px;
  line-height: 1.1;
}

.banner-title-wrap .banner-subtitle {
  margin: 4px 0 0;
  color: var(--workspace-muted);
  font-size: 12px;
}

.banner-actions {
  gap: 8px;
}

.banner-icon-button,
.banner-create-button {
  height: 34px;
  border: 1px solid #efd5e5;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.86);
  box-shadow: 0 5px 14px rgba(177, 156, 217, 0.12);
  color: #8a6b93;
  backdrop-filter: blur(12px);
}

.banner-icon-button:hover,
.banner-create-button:hover {
  border-color: #ffb4ce;
  background: #fff;
  color: var(--workspace-pink);
}

.banner-create-button {
  padding: 0 15px;
  border-color: #ff9fbd;
  background: #ff9fbd;
  color: #fff;
  box-shadow: 0 6px 16px rgba(255, 105, 180, 0.22);
}

.banner-create-button:hover {
  border-color: #ff83ad;
  background: #ff83ad;
  color: #fff;
}

.workspace-status-rail {
  position: relative;
  z-index: 2;
  display: grid;
  grid-template-columns: repeat(3, minmax(160px, 0.72fr)) minmax(460px, 2fr);
  width: min(1720px, 100%);
  margin: 0 auto;
  overflow: hidden;
  border: 2px solid rgba(255, 255, 255, 0.9);
  border-radius: 20px;
  background: rgba(255, 255, 255, 0.86);
  box-shadow: 0 10px 30px rgba(177, 156, 217, 0.16);
  backdrop-filter: blur(14px);
}

.status-lane {
  display: grid;
  grid-template-columns: 9px minmax(0, 1fr) auto;
  align-items: center;
  min-width: 0;
  min-height: 62px;
  gap: 10px;
  padding: 11px 14px;
  border: 0;
  border-right: 1px dashed var(--workspace-line);
  background: transparent;
  color: var(--workspace-ink);
  text-align: left;
  cursor: pointer;
}

.status-lane:hover {
  background: rgba(255, 240, 245, 0.7);
}

.status-lane.active {
  background: rgba(255, 240, 245, 0.78);
  box-shadow: inset 0 -3px 0 rgba(255, 105, 180, 0.34);
}

.status-lane.lavender-lane.active {
  background: rgba(244, 239, 255, 0.82);
  box-shadow: inset 0 -3px 0 rgba(177, 156, 217, 0.48);
}

.status-lane.mint-lane.active {
  background: rgba(232, 249, 244, 0.82);
  box-shadow: inset 0 -3px 0 rgba(69, 170, 145, 0.42);
}

.status-lane .lane-signal {
  width: 8px;
  height: 32px;
  border-radius: 999px;
  background: #ddd4e3;
}

.rose-lane .lane-signal { background: #ff6d9a; }
.lavender-lane .lane-signal { background: #b477c8; }
.mint-lane .lane-signal { background: #45aa91; }

.lane-copy {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 2px;
}

.lane-copy small,
.status-health small {
  color: var(--workspace-muted);
  font-size: 11px;
}

.lane-copy strong {
  color: var(--workspace-ink);
  font-size: 14px;
}

.status-lane > .anticon {
  color: #b19cd9;
  font-size: 19px;
}

.status-health {
  display: grid;
  grid-template-columns: repeat(5, minmax(64px, 1fr));
  align-items: center;
}

.status-health div {
  min-width: 0;
  padding: 9px 12px;
  border-right: 1px dashed var(--workspace-line);
}

.status-health div:last-child {
  border-right: 0;
}

.status-health strong {
  display: block;
  margin-top: 4px;
  overflow: hidden;
  color: var(--workspace-ink);
  font-family: Consolas, monospace;
  font-size: 14px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.workspace-shell {
  position: relative;
  z-index: 2;
  grid-template-columns: 294px minmax(0, 1fr);
  width: min(1720px, 100%);
  min-height: 0;
  gap: 16px;
  margin: 16px auto 0;
}

.workspace-sidebar,
.workspace-main {
  min-width: 0;
  border: 2px solid rgba(255, 255, 255, 0.92);
  border-radius: 22px;
  background: rgba(255, 255, 255, 0.86);
  box-shadow: 0 12px 34px rgba(255, 143, 177, 0.17);
  backdrop-filter: blur(14px);
}

.workspace-sidebar {
  align-self: start;
  padding: 18px 16px 28px;
  border-right: 2px solid rgba(255, 255, 255, 0.92);
}

.workspace-main {
  overflow: hidden;
  padding: 0 0 28px;
}

.workspace-toolbar {
  padding: 14px 16px 12px;
  border-bottom: 2px dashed var(--workspace-line);
  background: rgba(255, 255, 255, 0.58);
}

.workspace-toolbar :deep(.ant-input-affix-wrapper),
.workspace-toolbar :deep(.ant-select-selector) {
  border-color: #efd5e5 !important;
  border-radius: 12px !important;
  background: rgba(255, 255, 255, 0.82) !important;
  box-shadow: none !important;
}

.workspace-toolbar :deep(.ant-input-affix-wrapper-focused),
.workspace-toolbar :deep(.ant-select-focused .ant-select-selector) {
  border-color: #ff9fbd !important;
  box-shadow: 0 0 0 2px rgba(255, 159, 189, 0.16) !important;
}

.toolbar-select-button,
.mobile-sidebar-button {
  border-color: #efd5e5;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.82);
  color: #8a6b93;
}

.toolbar-select-button:hover,
.mobile-sidebar-button:hover {
  border-color: #ff9fbd;
  color: var(--workspace-pink);
}

.workspace-result-line {
  min-height: 40px;
  margin: 0;
  padding: 8px 17px;
  border-bottom: 1px dashed var(--workspace-line);
}

.workspace-result-line strong {
  color: var(--workspace-pink-dark);
}

.group-list {
  border: 0;
  border-radius: 0;
  background: transparent;
}

.group-list-head {
  border-bottom: 1px dashed var(--workspace-line);
  background: rgba(255, 255, 255, 0.3);
  color: #967d9d;
}

.group-row {
  border-bottom: 1px dashed var(--workspace-line);
  background: transparent;
}

.group-row:hover {
  background: rgba(255, 240, 245, 0.72);
}

.group-row.selected {
  background: rgba(255, 226, 237, 0.76);
  box-shadow: inset 4px 0 0 #ff8fb1;
}

.group-name-button {
  color: var(--workspace-ink);
  font-family: 'M PLUS Rounded 1c', 'Microsoft YaHei', sans-serif;
}

.category-tag,
.uncategorized-tag,
.read-error-tag {
  border-radius: 999px;
}

.favorite-button,
.inline-category-button {
  border-radius: 50%;
}

.row-projects strong {
  color: var(--workspace-green);
}

.row-action {
  border-radius: 999px;
  box-shadow: 0 3px 10px rgba(177, 156, 217, 0.08);
}

.row-action.start {
  border-color: #a8dacf;
  background: rgba(232, 249, 244, 0.9);
  color: #2d8c76;
}

.row-action.detail {
  border-color: #f0bed2;
  background: rgba(255, 240, 246, 0.92);
  color: #d54f91;
}

.workspace-state,
.workspace-skeleton {
  margin: 16px;
  border: 2px solid rgba(255, 255, 255, 0.92);
  border-radius: 18px;
  background: rgba(255, 255, 255, 0.64);
  box-shadow: inset 0 0 0 1px rgba(255, 183, 197, 0.22);
}

.selection-bar {
  border: 2px solid rgba(255, 255, 255, 0.94);
  border-radius: 20px;
  background: rgba(255, 255, 255, 0.9);
  box-shadow: 0 14px 38px rgba(177, 113, 151, 0.2);
}

.selection-count {
  border-radius: 12px;
  background: linear-gradient(135deg, #ff8fb1, #b19cd9);
  box-shadow: 0 5px 13px rgba(255, 105, 180, 0.22);
}

.selection-actions button {
  border-color: #efd5e5;
  border-radius: 999px;
  color: #806889;
}

.selection-actions .selection-start {
  border-color: #ff8fb1;
  background: #ff8fb1;
  box-shadow: 0 5px 14px rgba(255, 105, 180, 0.22);
}

@keyframes workspace-cloud-float {
  from { transform: translateX(0); }
  to { transform: translateX(calc(100vw + 560px)); }
}

@keyframes workspace-sakura-fall {
  from { transform: translate3d(0, -30px, 0) rotate(0deg); }
  to { transform: translate3d(85px, calc(100vh + 80px), 0) rotate(420deg); }
}

@media (max-width: 1320px) {
  .workspace-status-rail {
    grid-template-columns: repeat(3, minmax(150px, 1fr));
  }

  .status-health {
    grid-column: 1 / -1;
    border-top: 1px dashed var(--workspace-line);
  }

  .workspace-shell {
    grid-template-columns: 270px minmax(0, 1fr);
  }
}

@media (max-width: 820px) {
  .group-workspace {
    padding: 12px 12px 128px;
  }

  .workspace-sky-bg {
    display: none;
  }

  .workspace-banner {
    height: auto;
  }

  .banner-content {
    padding: 2px 0 12px;
  }

  .banner-mark {
    display: inline-flex;
    width: 38px;
    height: 38px;
    font-size: 18px;
  }

  .banner-title-wrap h1 {
    font-size: 21px;
  }

  .banner-eyebrow,
  .banner-subtitle {
    display: block;
  }

  .banner-subtitle {
    max-width: 230px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .workspace-status-rail {
    grid-template-columns: repeat(3, minmax(100px, 1fr));
    border-radius: 16px;
  }

  .status-lane {
    min-height: 56px;
    padding: 9px 10px;
  }

  .status-lane > .anticon {
    display: none;
  }

  .status-health {
    grid-template-columns: repeat(5, minmax(54px, 1fr));
  }

  .status-health div {
    padding: 8px;
  }

  .workspace-shell {
    margin-top: 12px;
  }

  .workspace-main {
    border-radius: 16px;
  }

  .workspace-toolbar {
    padding: 12px;
  }

  .group-row {
    border: 2px solid rgba(255, 255, 255, 0.92);
    border-radius: 16px;
    background: rgba(255, 255, 255, 0.76);
    box-shadow: 0 8px 20px rgba(177, 156, 217, 0.1);
  }

  .selection-bar {
    border-radius: 16px;
  }
}

@media (max-width: 520px) {
  .banner-eyebrow,
  .banner-subtitle {
    display: none;
  }

  .banner-content {
    align-items: stretch;
    flex-direction: column;
    gap: 10px;
  }

  .banner-actions {
    justify-content: flex-end;
  }

  .banner-create-button {
    width: auto;
    padding: 0 14px;
  }

  .banner-create-button span {
    display: inline;
  }

  .workspace-status-rail {
    grid-template-columns: repeat(3, minmax(88px, 1fr));
  }

  .status-lane {
    grid-template-columns: 7px minmax(0, 1fr);
    gap: 7px;
  }

  .status-health {
    grid-template-columns: repeat(3, 1fr);
  }

  .status-health div:nth-child(4),
  .status-health div:nth-child(5) {
    display: none;
  }
}

@media (prefers-reduced-motion: reduce) {
  .workspace-cloud,
  .workspace-sakura {
    animation: none !important;
  }
}
</style>

<style>
/* 暗色主题使用望月靛蓝玻璃面板与星海蓝高亮，保留原有布局与交互。 */
html[data-theme="dark"] .group-workspace{--workspace-pink:var(--abgi-accent-text, #7fb2ff);--workspace-pink-dark:var(--abgi-accent-text, #7fb2ff);--workspace-pink-soft:var(--abgi-accent-soft, rgba(22, 104, 220, 0.22));--workspace-ink:var(--abgi-text, #e3e9f6);--workspace-muted:var(--abgi-text-secondary, #93a2c3);--workspace-line:var(--abgi-border, rgba(160, 185, 235, 0.22));--workspace-green:var(--abgi-accent-text, #7fb2ff);background:var(--abgi-bg-gradient, #141c30);color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .group-workspace :is(.workspace-sky-bg,.workspace-cloud,.workspace-sakura,.workspace-banner),
html[data-theme="dark"] .group-workspace .workspace-cloud::before,
html[data-theme="dark"] .group-workspace .workspace-cloud::after{background:transparent;box-shadow:none}
html[data-theme="dark"] .group-workspace :is(.workspace-status-rail,.workspace-sidebar,.workspace-main,.workspace-toolbar,.workspace-state,.workspace-skeleton,.selection-bar,.starting-panel){background:var(--abgi-surface, rgba(34, 48, 82, 0.52));border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));color:var(--abgi-text, #e3e9f6);box-shadow:var(--abgi-shadow);backdrop-filter:blur(12px)}
html[data-theme="dark"] .group-workspace :is(.banner-mark,.banner-icon-button,.banner-create-button,.toolbar-select-button,.mobile-sidebar-button,.row-action,.state-action,.selection-actions button,.mobile-order-actions button){background:var(--abgi-surface-2, rgba(24, 35, 62, 0.72));border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));color:var(--abgi-text, #e3e9f6);box-shadow:none}
html[data-theme="dark"] .group-workspace :is(.group-list-head,.group-row,.group-row:hover,.group-row.selected,.status-lane.active){background:var(--abgi-surface-2, rgba(24, 35, 62, 0.72));border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));box-shadow:none}
html[data-theme="dark"] .group-workspace .group-row.selected{box-shadow:inset 4px 0 var(--abgi-accent, #1668dc)}
html[data-theme="dark"] .group-workspace :is(.group-name-button,.workspace-state h2,.selection-summary strong){color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .group-workspace :is(.banner-title-wrap p,.banner-title-wrap .banner-subtitle,.manual-order-note,.group-list-head,.row-projects span,.row-times span,.selection-summary small,.favorite-button,.row-drag-handle,.workspace-state){color:var(--abgi-text-secondary, #93a2c3)}
html[data-theme="dark"] .group-workspace :is(.category-tag,.uncategorized-tag,.read-error-tag){background:var(--abgi-surface-2, rgba(24, 35, 62, 0.72))!important;border-color:var(--abgi-border, rgba(160, 185, 235, 0.22))!important;color:var(--abgi-text, #e3e9f6)!important}
html[data-theme="dark"] .group-workspace .workspace-toolbar :is(.ant-input-affix-wrapper,.ant-select-selector){background:var(--abgi-field, rgba(15, 22, 40, 0.75))!important;border-color:var(--abgi-field-border, #3a4f7e)!important;color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .group-workspace .starting-overlay{background:rgba(9, 16, 32, 0.72)}
html[data-theme="dark"] .workspace-form{color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .workspace-form :is(.ordered-member-list,.ordered-member-row,.selected-list-dialog,.selected-list-row){border-color:var(--abgi-border, rgba(160, 185, 235, 0.22))}
html[data-theme="dark"] .workspace-form :is(.form-help,.ordered-member-row>span,.selected-list-row>span){color:var(--abgi-text-secondary, #93a2c3)}
html[data-theme="dark"] .workspace-form .category-mode-switch{background:var(--abgi-surface-2, rgba(24, 35, 62, 0.72))}
html[data-theme="dark"] .workspace-form .category-mode-switch button.active{background:var(--abgi-accent-soft, rgba(22, 104, 220, 0.22));color:var(--abgi-accent-text, #7fb2ff)}
html[data-theme="dark"] .workspace-mobile-drawer :is(.ant-drawer-content,.ant-drawer-header,.ant-drawer-body){background:var(--abgi-surface-solid, #1b2540);border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));color:var(--abgi-text, #e3e9f6)}

html[data-theme="dark"] .group-workspace .banner-tint{background:var(--abgi-bg-gradient, #141c30)}
html[data-theme="dark"] .group-workspace :is(.status-lane:hover,.status-lane.active,.status-lane.lavender-lane.active,.status-lane.mint-lane.active){background:var(--abgi-accent-soft, rgba(22, 104, 220, 0.22));box-shadow:inset 0 -3px var(--abgi-accent, #1668dc)}
html[data-theme="dark"] .group-workspace :is(.banner-icon-button:hover,.banner-create-button:hover,.toolbar-select-button:hover,.mobile-sidebar-button:hover,.row-action.start,.row-action.detail,.favorite-button:hover,.favorite-button.active,.state-action.secondary,.selection-actions .selection-start){background:var(--abgi-accent-soft, rgba(22, 104, 220, 0.22));border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));color:var(--abgi-accent-text, #7fb2ff);box-shadow:none}
html[data-theme="dark"] .group-workspace .selection-count{background:var(--abgi-surface-2, rgba(24, 35, 62, 0.72));color:var(--abgi-text, #e3e9f6);box-shadow:none}
html[data-theme="dark"] .group-workspace .skeleton-row{border-color:var(--abgi-border, rgba(160, 185, 235, 0.22))}
html[data-theme="dark"] .group-workspace .skeleton-row span{background:linear-gradient(90deg,var(--abgi-field, rgba(15, 22, 40, 0.75)),var(--abgi-surface-2, rgba(24, 35, 62, 0.72)),var(--abgi-field, rgba(15, 22, 40, 0.75)))}
html[data-theme="dark"] .group-workspace .workspace-toolbar :is(.ant-input-affix-wrapper-focused,.ant-select-focused .ant-select-selector){border-color:var(--abgi-accent, #1668dc)!important;box-shadow:0 0 0 2px var(--abgi-accent-soft, rgba(22, 104, 220, 0.22))}
html[data-theme="dark"] .group-workspace :is(.starting-panel span,.manual-order-note.muted,.status-lane>.anticon,.workspace-state>.anticon,.inline-category-button){color:var(--abgi-text-secondary, #93a2c3)}
html[data-theme="dark"] .group-workspace :is(.workspace-result-line strong,.row-projects strong,.starting-panel strong){color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .group-workspace .group-row.drag-over{box-shadow:inset 0 2px var(--abgi-accent, #1668dc)}
html[data-theme="dark"] .workspace-form label>span{color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] :is(.workspace-form,.selected-list-dialog) :is(.ordered-member-row,.selected-list-row){border-color:var(--abgi-border, rgba(160, 185, 235, 0.22))}
html[data-theme="dark"] .selected-list-dialog{background:var(--abgi-surface-solid, #1b2540);border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .selected-list-dialog .selected-list-row>span{color:var(--abgi-text-secondary, #93a2c3)}
html[data-theme="dark"] :is(.workspace-form,.selected-list-dialog) :is(.ordered-member-row button,.selected-list-row button,.category-mode-switch button){background:transparent;color:var(--abgi-text-secondary, #93a2c3)}
html[data-theme="dark"] :is(.workspace-form,.selected-list-dialog) :is(.ordered-member-row button:hover,.selected-list-row button:hover){background:var(--abgi-surface-hover, rgba(170, 195, 245, 0.12));color:var(--abgi-accent-text, #7fb2ff)}
html[data-theme="dark"] :is(.workspace-form,.selected-list-dialog) :is(.ordered-member-row button.remove,.selected-list-row button.remove,.danger-text-button){color:#ff7875}
html[data-theme="dark"] .workspace-form .category-mode-switch button.active{background:var(--abgi-accent-soft, rgba(22, 104, 220, 0.22));color:var(--abgi-accent-text, #7fb2ff);box-shadow:none}
html[data-theme="dark"] .workspace-form .color-swatches button{border-color:var(--abgi-surface-solid, #1b2540);box-shadow:0 0 0 1px var(--abgi-accent-soft, rgba(22, 104, 220, 0.22))}
html[data-theme="dark"] .workspace-form .color-swatches button.active{box-shadow:0 0 0 2px var(--abgi-accent, #1668dc)}
html[data-theme="dark"] .workspace-mobile-drawer :is(.ant-drawer-title,.ant-drawer-close){color:var(--abgi-text, #e3e9f6)}
/* 悬停和选中分开呈现，保留列表、状态栏和原有操作的布局。 */
html[data-theme="dark"] .group-workspace .group-row:hover{background:var(--abgi-surface-hover, rgba(170, 195, 245, 0.12))}
html[data-theme="dark"] .group-workspace .group-row.selected{background:var(--abgi-accent-soft, rgba(22, 104, 220, 0.22));border-color:var(--abgi-accent, #1668dc)}
html[data-theme="dark"] .group-workspace :is(.banner-create-button,.row-action.start,.selection-actions .selection-start){background:var(--abgi-accent, #1668dc);border-color:var(--abgi-accent, #1668dc);color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .group-workspace :is(.row-action.detail,.favorite-button.active,.status-lane.active){color:var(--abgi-accent-text, #7fb2ff)}
html[data-theme="dark"] .group-workspace :is(.group-list-head,.group-row,.skeleton-row){border-color:var(--abgi-separator, rgba(160, 185, 235, 0.14))}
</style>
