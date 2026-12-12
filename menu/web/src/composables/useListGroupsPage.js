// useListGroupsPage.js
// 页面级 composable：视口、轮播图、列表加载、搜索排序、选择/启动、
// 自定义分组（localStorage 持久化）、最后启动时间。
//
// 行为与原 ListGroups.vue 完全一致。loadLocalData 没有挂到 onMounted（与原实现一致），
// 保持"refactor only, no behavior change"。
//
// 视口 ref（windowHeight / windowWidth）由本 composable 拥有，
// useListGroupsDetail 通过参数注入引用，避免视口状态被复制。

import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { message } from 'ant-design-vue'
import { apiMethods } from '@/utils/api'

// localStorage 键
const LAST_START_KEY = 'listGroups.lastStartTimes'
const CUSTOM_GROUPS_KEY = 'listGroups.customGroups'

export const useListGroupsPage = () => {
  // ===== 视口 =====
  const windowHeight = ref(typeof window !== 'undefined' ? window.innerHeight : 720)
  const windowWidth = ref(typeof window !== 'undefined' ? window.innerWidth : 1280)

  const updateViewportSize = () => {
    windowHeight.value = window.innerHeight
    windowWidth.value = window.innerWidth
  }

  onMounted(() => {
    updateViewportSize()
    window.addEventListener('resize', updateViewportSize)
  })
  onBeforeUnmount(() => {
    window.removeEventListener('resize', updateViewportSize)
  })

  // ===== 头部 / 轮播图（被 v-if="false" 模板使用，但保持运行以避免行为变化）=====
  const pageTitle = ref('配置组列表')
  const carouselImages = ref([])
  const currentImageIndex = ref(0)
  /** @type {ReturnType<typeof setInterval> | null} */
  let carouselInterval = null

  // ===== 列表加载 =====
  const groups = ref([])
  const loading = ref(true)

  const loadGroups = async () => {
    loading.value = true
    try {
      const response = await apiMethods.getListGroups()
      if (response && response.items) {
        groups.value = response.items
        pageTitle.value = response.title || '配置组列表'
      } else if (Array.isArray(response)) {
        groups.value = response
      } else {
        groups.value = []
      }
    } catch (error) {
      console.error('API Error:', error)
      groups.value = []
    } finally {
      loading.value = false
    }
  }

  // ===== 轮播图 =====
  const getImages = async () => {
    try {
      const response = await fetch('/api/images')
      if (!response.ok) throw new Error('Failed')
      const data = await response.json()
      carouselImages.value = data.images || []
      if (carouselImages.value.length > 0) startCarousel()
    } catch (error) {
      // 默认图片
      carouselImages.value = ['/img/bd.jpg', '/img/ff.png']
      startCarousel()
    }
  }

  const startCarousel = () => {
    if (carouselImages.value.length > 1) {
      carouselInterval = setInterval(() => {
        currentImageIndex.value = (currentImageIndex.value + 1) % carouselImages.value.length
      }, 5000)
    }
  }

  onBeforeUnmount(() => {
    if (carouselInterval) clearInterval(carouselInterval)
  })

  // ===== 搜索 / 排序 / 最后启动时间 / 自定义分组 =====
  const searchKeyword = ref('')
  const sortMode = ref('default') // default | lastStart
  const lastStartTimes = ref({})  // { 配置组名: 时间戳 }
  const customGroups = ref([])    // [{ name: '分组名', members: ['a','b'] }]
  const showSaveGroupModal = ref(false)
  const saveGroupName = ref('')

  const loadLocalData = () => {
    try {
      lastStartTimes.value = JSON.parse(localStorage.getItem(LAST_START_KEY) || '{}') || {}
    } catch (e) { lastStartTimes.value = {} }
    try {
      const parsed = JSON.parse(localStorage.getItem(CUSTOM_GROUPS_KEY) || '[]')
      customGroups.value = Array.isArray(parsed) ? parsed : []
    } catch (e) { customGroups.value = [] }
  }

  const persistLastStartTimes = () => {
    try { localStorage.setItem(LAST_START_KEY, JSON.stringify(lastStartTimes.value)) } catch (e) { /* 忽略 */ }
  }

  const persistCustomGroups = () => {
    try { localStorage.setItem(CUSTOM_GROUPS_KEY, JSON.stringify(customGroups.value)) } catch (e) { /* 忽略 */ }
  }

  const recordStartTimes = (names) => {
    const now = Date.now()
    names.forEach(name => { lastStartTimes.value[name] = now })
    persistLastStartTimes()
  }

  const formatLastStart = (name) => {
    const ts = lastStartTimes.value[name]
    if (!ts) return '从未启动'
    const diff = Date.now() - ts
    const minute = 60 * 1000
    const hour = 60 * minute
    const day = 24 * hour
    if (diff < minute) return '刚刚启动'
    if (diff < hour) return `${Math.floor(diff / minute)} 分钟前`
    if (diff < day) return `${Math.floor(diff / hour)} 小时前`
    if (diff < 7 * day) return `${Math.floor(diff / day)} 天前`
    const d = new Date(ts)
    const pad = n => String(n).padStart(2, '0')
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
  }

  const displayGroups = computed(() => {
    let list = [...groups.value]
    const kw = searchKeyword.value.trim().toLowerCase()
    if (kw) {
      list = list.filter(name => String(name).toLowerCase().includes(kw))
    }
    if (sortMode.value === 'lastStart') {
      list.sort((a, b) => (lastStartTimes.value[b] || 0) - (lastStartTimes.value[a] || 0))
    }
    return list
  })

  const toggleSortMode = () => {
    sortMode.value = sortMode.value === 'default' ? 'lastStart' : 'default'
  }

  // ===== 启动 / 选择 =====
  const selectedGroups = ref([])
  const isStarting = ref(false)
  const showLoadingOverlay = ref(false)
  const showDetailModal = ref(false)

  const isSelected = (groupName) => selectedGroups.value.includes(groupName)

  const toggleSelect = (groupName) => {
    if (isSelected(groupName)) {
      selectedGroups.value = selectedGroups.value.filter(name => name !== groupName)
    } else {
      selectedGroups.value = [...selectedGroups.value, groupName]
    }
  }

  const toggleSelectAll = () => {
    if (isAllSelected.value) {
      // 取消当前展示列表中的选择
      selectedGroups.value = selectedGroups.value.filter(name => !displayGroups.value.includes(name))
    } else {
      const merged = new Set([...selectedGroups.value, ...displayGroups.value])
      selectedGroups.value = Array.from(merged)
    }
  }

  const clearSelection = () => {
    selectedGroups.value = []
  }

  const isAllSelected = computed(() => {
    return displayGroups.value.length > 0 && displayGroups.value.every(name => selectedGroups.value.includes(name))
  })

  // 显示选中的文本预览（如：GroupA, GroupB...）
  const selectedGroupsText = computed(() => {
    const text = selectedGroups.value.join(', ')
    return text.length > 20 ? text.substring(0, 20) + '...' : text
  })

  // 智能生成预览文字
  const selectionPreview = computed(() => {
    const count = selectedGroups.value.length
    if (count === 0) return ''

    // 策略：手机屏幕小，只显示前 2 个名字，剩下的显示数量
    const maxNames = 2

    if (count <= maxNames) {
      return selectedGroups.value.join(', ')
    } else {
      const firstFew = selectedGroups.value.slice(0, maxNames).join(', ')
      const remaining = count // 这里显示总数，或者 count - maxNames 显示剩余数
      return `${firstFew} 等 ${remaining} 个`
    }
  })

  const isMobileViewport = computed(() => windowWidth.value <= 640)

  // ===== 启动 =====
  const startGroup = async (groupName) => {
    if (isStarting.value) return
    isStarting.value = true
    try {
      await apiMethods.startGroups([groupName])
      recordStartTimes([groupName])
      message.success(`已启动: ${groupName}`)
    } catch (error) {
      message.error('启动失败')
    } finally {
      isStarting.value = false
    }
  }

  const startSelected = async () => {
    if (isStarting.value || selectedGroups.value.length === 0) return

    isStarting.value = true
    showLoadingOverlay.value = true
    try {
      const res = await apiMethods.startGroups(selectedGroups.value)
      if (res && res.status === 'error') {
        message.error(res.message || '批量启动失败')
      } else {
        recordStartTimes(selectedGroups.value)
        message.success(`成功启动 ${selectedGroups.value.length} 个服务`)
        clearSelection()
      }
    } catch (error) {
      message.error('批量启动失败')
    } finally {
      isStarting.value = false
      showLoadingOverlay.value = false
    }
  }

  // ===== 自定义分组 =====
  const openSaveGroupModal = () => {
    if (selectedGroups.value.length === 0) {
      message.warning('请先选择配置组')
      return
    }
    saveGroupName.value = ''
    showSaveGroupModal.value = true
  }

  const saveCustomGroup = () => {
    const name = saveGroupName.value.trim()
    if (!name) {
      message.warning('请输入分组名称')
      return
    }
    const members = [...selectedGroups.value]
    const existing = customGroups.value.find(g => g.name === name)
    if (existing) {
      existing.members = members
      message.success(`分组「${name}」已更新（${members.length} 个配置组）`)
    } else {
      customGroups.value.push({ name, members })
      message.success(`分组「${name}」已保存（${members.length} 个配置组）`)
    }
    persistCustomGroups()
    showSaveGroupModal.value = false
  }

  // 判断某个自定义分组是否处于"全部选中"状态
  const isCustomGroupActive = (group) => {
    const valid = group.members.filter(m => groups.value.includes(m))
    return valid.length > 0 && valid.every(m => selectedGroups.value.includes(m))
  }

  // 点击自定义分组：一键选中/取消其成员
  const applyCustomGroup = (group) => {
    const valid = group.members.filter(m => groups.value.includes(m))
    if (valid.length === 0) {
      message.warning('该分组的配置组已不存在')
      return
    }
    if (isCustomGroupActive(group)) {
      // 已全选中 -> 取消这些成员
      selectedGroups.value = selectedGroups.value.filter(name => !valid.includes(name))
    } else {
      const merged = new Set([...selectedGroups.value, ...valid])
      selectedGroups.value = Array.from(merged)
      const missing = group.members.length - valid.length
      if (missing > 0) {
        message.info(`已选中 ${valid.length} 个，${missing} 个配置组已不存在`)
      }
    }
  }

  const removeCustomGroup = (group) => {
    customGroups.value = customGroups.value.filter(g => g.name !== group.name)
    persistCustomGroups()
    message.success(`已删除分组「${group.name}」`)
  }

  return {
    // 视口
    windowHeight,
    windowWidth,
    updateViewportSize,
    isMobileViewport,

    // 头部 / 轮播
    pageTitle,
    carouselImages,
    currentImageIndex,
    getImages,
    startCarousel,

    // 列表
    groups,
    loading,
    loadGroups,

    // 搜索 / 排序
    searchKeyword,
    sortMode,
    displayGroups,
    toggleSortMode,
    lastStartTimes,
    formatLastStart,

    // 选择 / 启动
    selectedGroups,
    isStarting,
    showLoadingOverlay,
    showDetailModal,
    isSelected,
    toggleSelect,
    toggleSelectAll,
    clearSelection,
    isAllSelected,
    selectedGroupsText,
    selectionPreview,
    startGroup,
    startSelected,

    // 自定义分组
    customGroups,
    showSaveGroupModal,
    saveGroupName,
    loadLocalData,
    persistLastStartTimes,
    persistCustomGroups,
    recordStartTimes,
    openSaveGroupModal,
    saveCustomGroup,
    isCustomGroupActive,
    applyCustomGroup,
    removeCustomGroup
  }
}

export default useListGroupsPage
