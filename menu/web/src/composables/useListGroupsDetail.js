// useListGroupsDetail.js
// 项目详情弹窗 + JS 脚本下拉 + 路径追踪抽屉的 composable。
// 之所以把这三块合并：addJsProject / addPathingProjects 都会写入 projectDetails，
// 强行拆分会引入跨 composable 的反向依赖。
//
// 详情统一编辑脚本项目和 BetterGI 配置组设置，并使用文件版本避免覆盖外部修改。
// 打开详情会重置路线选择，关闭或刷新时先确认是否丢弃未保存的修改。
//
// 视口（windowHeight / windowWidth）由共享详情组件拥有并通过参数注入，
// 让调度页面和日志分析页面使用相同的响应式抽屉布局。

import { ref, computed, watch, onBeforeUnmount } from 'vue'
import { message, Modal } from 'ant-design-vue' // 使用统一消息和未保存修改确认弹窗。
import { apiMethods } from '@/utils/api'
import { mapToTreeNodes, getTopLevelFolderKeys } from './useListGroupsDetail.helpers.mjs'
import { createGroupConfigDraft, buildGroupConfigPatch, validateGroupConfigPatch } from '@/components/list-groups/groupSettingsSchema.mjs' // 复用组设置默认值、变更补丁和字段校验。

/**
 * @param {object} [deps]
 * @param {import('vue').Ref<number>} [deps.windowHeight] 外部视口高度
 * @param {import('vue').Ref<number>} [deps.windowWidth]  外部视口宽度
 */
export const useListGroupsDetail = (deps = {}) => {
  const externalWindowHeight = deps.windowHeight
  const externalWindowWidth = deps.windowWidth
  // 当未注入外部视口时（理论上不会发生），使用局部兜底，保持与原实现一致的初始值
  const localWindowHeight = ref(typeof window !== 'undefined' ? window.innerHeight : 720)
  const localWindowWidth = ref(typeof window !== 'undefined' ? window.innerWidth : 1280)
  const windowHeight = externalWindowHeight || localWindowHeight
  const windowWidth = externalWindowWidth || localWindowWidth

  // ===== 详情弹窗状态 =====
  const showProjectDetailModal = ref(false)
  const detailGroupName = ref('')
  const projectDetails = ref([])
  const detailSettingsLabels = ref({})
  const detailLoading = ref(false)
  const detailSaving = ref(false)
  const detailTab = ref('projects') // 默认显示原有脚本项目页签。
  const groupConfigDraft = ref(createGroupConfigDraft({})) // 单独保存配置组设置的可编辑草稿。
  const groupConfigOriginal = ref(createGroupConfigDraft({})) // 保留加载时的设置快照以生成最小更新补丁。
  const detailLoaded = ref(false) // 仅允许保存已完整加载的配置组。
  const detailError = ref('') // 保存详情读取失败原因供弹窗重试区域显示。
  const detailRevision = ref('') // 记录读取时的文件版本以防覆盖 BetterGI 的并发修改。
  const detailConfigErrors = ref({}) // 按字段路径展示组设置校验错误。
  const detailConflict = ref(false) // 标记文件已在外部更新，保留草稿并提供主动刷新入口。
  const originalProjectsSnapshot = ref('[]') // 保留完整项目原始快照，避免默认值转换造成误报。
  const detailDirty = computed(() => JSON.stringify(projectDetails.value) !== originalProjectsSnapshot.value || JSON.stringify(groupConfigDraft.value) !== JSON.stringify(groupConfigOriginal.value)) // 同时检测脚本项目和组设置的未保存修改。
  let detailRequestSequence = 0 // 为每次详情读取编号以忽略晚到的旧响应。
  let discardConfirmation = null // 复用正在显示的丢弃确认，避免重复弹窗。

  // ===== JS 脚本选择 =====
  const jsScriptOptions = ref([])
  const jsScriptLoading = ref(false)
  const selectedJsScript = ref(null)

  // ===== 路径追踪抽屉 =====
  const pathingOptions = ref([])
  const pathingLoading = ref(false)
  const pathingDrawerOpen = ref(false)
  const checkedPathingKeys = ref([])
  const pathingExpandedKeys = ref([])
  const pathingSearchInput = ref('')
  const pathingSearch = ref('')
  /** @type {ReturnType<typeof setTimeout> | null} */
  let pathingSearchTimer = null

  // 180ms 防抖：把 input 实时值推到 pathingSearch
  watch(pathingSearchInput, (value) => {
    if (pathingSearchTimer) clearTimeout(pathingSearchTimer)
    pathingSearchTimer = setTimeout(() => {
      pathingSearch.value = value
    }, 180)
  })

  // ===== 路径追踪：派生数据 =====
  const pathingRouteMap = computed(() => {
    const routeMap = new Map()
    pathingOptions.value.forEach(route => routeMap.set(route.relativePath, route))
    return routeMap
  })

  const pathingFolderRouteMap = computed(() => {
    const folderMap = new Map()
    pathingOptions.value.forEach(route => {
      const folders = route.folderName ? route.folderName.split('\\').filter(Boolean) : []
      let folderPath = ''
      folders.forEach(folder => {
        folderPath = folderPath ? `${folderPath}\\${folder}` : folder
        if (!folderMap.has(folderPath)) folderMap.set(folderPath, [])
        folderMap.get(folderPath).push(route)
      })
    })
    return folderMap
  })

  const checkedPathingRoutes = computed(() => {
    if (checkedPathingKeys.value.length === 0) return []

    const selected = new Map()
    checkedPathingKeys.value.forEach(key => {
      const keyText = String(key)
      if (keyText.startsWith('file:')) {
        const relativePath = keyText.slice(5)
        const route = pathingRouteMap.value.get(relativePath)
        if (route) selected.set(route.relativePath, route)
        return
      }

      if (keyText.startsWith('folder:')) {
        const folderName = keyText.slice(7)
        const routes = pathingFolderRouteMap.value.get(folderName) || []
        routes.forEach(route => selected.set(route.relativePath, route))
      }
    })

    return Array.from(selected.values())
  })

  const pathingTreeData = computed(() => {
    const query = pathingSearch.value.trim().toLowerCase()
    const rootMap = new Map()

    pathingOptions.value.forEach(route => {
      const searchable = `${route.label}\n${route.relativePath}`.toLowerCase()
      if (query && !searchable.includes(query)) return

      const folderParts = route.folderName ? route.folderName.split('\\').filter(Boolean) : []
      let level = rootMap
      let folderPath = ''

      folderParts.forEach(part => {
        folderPath = folderPath ? `${folderPath}\\${part}` : part
        const key = `folder:${folderPath}`
        if (!level.has(key)) {
          level.set(key, {
            title: part,
            key,
            children: new Map()
          })
        }
        level = level.get(key).children
      })

      level.set(`file:${route.relativePath}`, {
        title: route.name,
        key: `file:${route.relativePath}`,
        isLeaf: true
      })
    })

    return mapToTreeNodes(rootMap)
  })

  const pathingVisibleFolderKeys = computed(() => {
    const keys = []
    const collect = nodes => {
      nodes.forEach(node => {
        if (node.children?.length) {
          keys.push(node.key)
          collect(node.children)
        }
      })
    }
    collect(pathingTreeData.value)
    return keys
  })

  const activePathingExpandedKeys = computed(() => {
    return pathingSearch.value ? pathingVisibleFolderKeys.value : pathingExpandedKeys.value
  })

  // ===== 抽屉响应式尺寸 =====
  const isMobileViewport = computed(() => windowWidth.value <= 640)
  const pathingDrawerPlacement = computed(() => isMobileViewport.value ? 'bottom' : 'right')
  const pathingDrawerWidth = computed(() => isMobileViewport.value ? '100%' : 520)
  const pathingDrawerHeight = computed(() => isMobileViewport.value ? '88vh' : undefined)
  const pathingTreeHeight = computed(() => {
    const reservedHeight = isMobileViewport.value ? 188 : 220
    const maxHeight = isMobileViewport.value ? windowHeight.value * 0.88 : windowHeight.value
    return Math.max(260, Math.floor(maxHeight - reservedHeight))
  })

  // ===== 详情弹窗入口与未保存修改保护 =====
  const confirmDiscardDetail = () => { // 在离开草稿前统一确认，保存期间禁止切换。
    if (detailSaving.value) return Promise.resolve(false) // 等待正在执行的保存完成，避免状态切换。
    if (!detailDirty.value) return Promise.resolve(true) // 没有修改时直接执行关闭或刷新。
    if (discardConfirmation) return discardConfirmation // 多次点击共用同一次确认结果。
    discardConfirmation = new Promise(resolve => { // 将确认对话框转换为可等待的操作。
      Modal.confirm({ // 使用现有 Ant Design 弹窗风格提示草稿丢弃。
        title: '放弃未保存的修改？', // 明确当前操作会丢弃草稿。
        content: '脚本项目和配置组设置的未保存修改都会丢失。', // 覆盖详情内两个编辑页签。
        okText: '放弃修改', // 使用明确的破坏性确认文案。
        cancelText: '继续编辑', // 默认允许返回编辑状态。
        okButtonProps: { danger: true }, // 标明确认动作会丢弃未保存内容。
        onOk: () => resolve(true), // 用户确认后允许继续操作。
        onCancel: () => resolve(false) // 用户取消后保留当前草稿。
      }) // 完成丢弃确认弹窗配置。
    }).finally(() => { discardConfirmation = null }) // 关闭确认后允许下一次独立确认。
    return discardConfirmation // 返回等待用户选择的结果。
  } // 结束未保存修改确认。

  const loadProjectDetail = async groupName => { // 读取完整详情，失败时保留已有草稿供检查。
    const requestSequence = ++detailRequestSequence // 捕获本次请求编号，阻止旧响应覆盖新页面。
    detailLoading.value = true // 在请求期间禁用保存和编辑入口。
    detailLoaded.value = false // 只有本次读取成功后才能重新保存。
    detailError.value = '' // 清除前一次读取失败的提示。
    try { // 读取配置组项目、设置和文件版本。
      const res = await apiMethods.getGroupDetail(groupName) // 使用同一次请求获取完整配置组数据。
      if (requestSequence !== detailRequestSequence) return false // 忽略用户切组或关闭后晚到的数据。
      if (!res || res.status !== 'success') throw new Error(res?.msg || res?.error || '获取配置组详情失败') // 统一处理业务失败和网络失败。
      projectDetails.value = Array.isArray(res.projects) ? res.projects : [] // 为脚本项目编辑器提供独立响应数据。
      originalProjectsSnapshot.value = JSON.stringify(projectDetails.value) // 保留尚未归一化的完整脚本快照。
      detailSettingsLabels.value = res.settingsLabels || {} // 同步脚本字段标签和控件类型。
      groupConfigDraft.value = createGroupConfigDraft(res.config || {}) // 按 BetterGI 默认值建立可编辑设置草稿。
      groupConfigOriginal.value = createGroupConfigDraft(res.config || {}) // 创建另一份独立设置快照以比较后续修改。
      detailRevision.value = res.revision || '' // 后续保存带上此次读取的文件版本。
      detailConfigErrors.value = {} // 新数据成功加载后清除旧的字段错误。
      detailConflict.value = false // 成功读取最新文件后解除并发冲突提示。
      detailLoaded.value = true // 标记详情已完整加载，允许用户保存。
      return true // 让保存或刷新调用者判断是否成功重新读取。
    } catch (error) { // 将详情读取失败原因展示在弹窗内。
      if (requestSequence !== detailRequestSequence) return false // 忽略过期请求的错误提示。
      detailError.value = error?.error || error?.msg || error?.message || '获取配置组详情失败，请重试' // 优先展示后端给出的具体失败原因。
      message.error(detailError.value) // 为无法立即看到错误区域的用户提供消息反馈。
      return false // 保留已有草稿并阻止保存未成功加载的数据。
    } finally { // 只由最新请求解除加载状态。
      if (requestSequence === detailRequestSequence) detailLoading.value = false // 避免旧请求提前结束当前加载提示。
    } // 结束详情读取错误处理。
  } // 结束完整详情读取。

  const openProjectDetail = async (groupName, tab = 'projects') => { // 从任一页面打开配置组，并接收入口需要的初始页签。
    if (!(await confirmDiscardDetail())) return // 切换配置组前保留用户对草稿的选择。
    detailGroupName.value = groupName // 记录当前正在编辑的配置组名称。
    showProjectDetailModal.value = true // 先显示弹窗中的读取状态。
    detailTab.value = tab === 'settings' ? 'settings' : 'projects' // 仅在丢弃确认通过后切换页签，未知页签回退脚本项目。
    projectDetails.value = [] // 新配置组不沿用上一组的项目草稿。
    originalProjectsSnapshot.value = '[]' // 重置项目基准，使新弹窗在加载前保持未修改状态。
    detailSettingsLabels.value = {} // 清空上一组脚本字段标签。
    groupConfigDraft.value = createGroupConfigDraft({}) // 重置新配置组的默认设置草稿。
    groupConfigOriginal.value = createGroupConfigDraft({}) // 同步新草稿的未修改基准。
    detailRevision.value = '' // 不允许将上一组文件版本用于新配置组。
    detailConfigErrors.value = {} // 清除上一组的字段校验信息。
    detailConflict.value = false // 新配置组不继承上一组的文件冲突状态。
    selectedJsScript.value = null // 清空上一组尚未添加的脚本选择。
    checkedPathingKeys.value = [] // 清空上一组尚未添加的路线选择。
    pathingSearchInput.value = '' // 重置路线搜索框。
    pathingSearch.value = '' // 重置用于过滤路线的防抖搜索值。
    pathingDrawerOpen.value = false // 切组后关闭上一组的路线抽屉。
    await loadProjectDetail(groupName) // 读取当前配置组的完整数据。
  } // 结束详情打开入口。

  const reloadProjectDetail = async () => { // 在冲突或读取失败后由用户主动加载最新配置。
    if (!(await confirmDiscardDetail())) return // 刷新前确认是否丢弃未保存的两个页签草稿。
    if (detailGroupName.value) await loadProjectDetail(detailGroupName.value) // 保持当前页签并读取磁盘上的最新配置。
  } // 结束详情刷新入口。

  const closeProjectDetail = async () => { // 统一处理遮罩、关闭按钮和取消按钮。
    if (!(await confirmDiscardDetail())) return // 保存期间或用户选择继续编辑时保留弹窗。
    detailRequestSequence += 1 // 使关闭前发出的读取请求失效。
    showProjectDetailModal.value = false // 关闭配置组详情弹窗。
    pathingDrawerOpen.value = false // 同时关闭依附于详情的路线选择抽屉。
    detailLoading.value = false // 关闭后清理加载状态，避免悬挂提示。
    projectDetails.value = [] // 清理已确认放弃的脚本草稿。
    originalProjectsSnapshot.value = '[]' // 同步清空脚本基准，避免下次打开重复确认。
    groupConfigDraft.value = createGroupConfigDraft({}) // 清理已确认放弃的配置组设置草稿。
    groupConfigOriginal.value = createGroupConfigDraft({}) // 同步清空组设置基准。
    detailLoaded.value = false // 已关闭的数据不可继续触发保存。
  } // 结束详情关闭入口。

  // ===== JS 脚本 =====
  const loadJsScripts = async () => {
    if (jsScriptLoading.value || jsScriptOptions.value.length > 0) return

    jsScriptLoading.value = true
    try {
      const res = await apiMethods.getLocalJsScripts()
      const list = Array.isArray(res?.data) ? res.data : []
      jsScriptOptions.value = list.map(item => {
        const name = item.Name || item.name || ''
        const chineseName = item.ChineseName || item.chineseName || ''
        return {
          name,
          chineseName,
          label: chineseName && chineseName !== name ? `${chineseName}（${name}）` : name
        }
      }).filter(item => item.name)
    } catch (error) {
      message.error('加载 JS 脚本失败')
    } finally {
      jsScriptLoading.value = false
    }
  }

  const filterSelectOption = (input, option) => {
    const label = String(option?.children?.[0] || option?.value || '').toLowerCase()
    return label.includes(input.toLowerCase())
  }

  const addJsProject = async () => {
    if (!selectedJsScript.value) return
    if (jsScriptOptions.value.length === 0) {
      await loadJsScripts()
    }

    const script = jsScriptOptions.value.find(item => item.name === selectedJsScript.value)
    const folderName = selectedJsScript.value

    // 同一脚本允许多次追加，每个项目使用独立序号与设置对象。
    const nextIndex = projectDetails.value.reduce((max, proj) => {
      const index = typeof proj.index === 'string' ? parseInt(proj.index, 10) || 0 : Number(proj.index || 0)
      return Math.max(max, index)
    }, 0) + 1

    projectDetails.value.push({
      name: script?.chineseName || folderName,
      folderName,
      jsScriptSettingsObject: {},
      index: nextIndex,
      type: 'Javascript',
      status: 'Enabled',
      schedule: 'Daily',
      runNum: 1,
      allowJsNotification: true
    })
    selectedJsScript.value = null
    message.success('已添加，保存后生效')
  }

  // ===== 路径追踪 =====
  const loadPathingFiles = async () => {
    if (pathingLoading.value || pathingOptions.value.length > 0) return

    pathingLoading.value = true
    try {
      const res = await apiMethods.getLocalPathingFiles()
      const list = Array.isArray(res?.data) ? res.data : []
      pathingOptions.value = list.map(item => {
        const relativePath = item.relativePath || ''
        const folderName = item.folderName || ''
        const name = item.name || ''
        return {
          name,
          folderName,
          relativePath,
          label: folderName ? `${folderName}\\${name}` : name
        }
      }).filter(item => item.name && item.relativePath)
      pathingExpandedKeys.value = getTopLevelFolderKeys(pathingOptions.value)
    } catch (error) {
      message.error('加载本地路线失败')
    } finally {
      pathingLoading.value = false
    }
  }

  const openPathingDrawer = async () => {
    pathingDrawerOpen.value = true
    await loadPathingFiles()
  }

  const onPathingTreeCheck = (keys) => {
    checkedPathingKeys.value = Array.isArray(keys) ? keys : (keys?.checked || [])
  }

  const onPathingTreeExpand = (keys) => {
    if (!pathingSearch.value) {
      pathingExpandedKeys.value = keys
    }
  }

  const clearPathingSelection = () => {
    checkedPathingKeys.value = []
  }

  const confirmPathingDrawer = () => {
    pathingDrawerOpen.value = false
  }

  const addPathingProjects = async () => {
    if (checkedPathingRoutes.value.length === 0) return
    if (pathingOptions.value.length === 0) {
      await loadPathingFiles()
    }

    const selectedRoutes = checkedPathingRoutes.value
    let nextIndex = projectDetails.value.reduce((max, proj) => {
      const index = typeof proj.index === 'string' ? parseInt(proj.index, 10) || 0 : Number(proj.index || 0)
      return Math.max(max, index)
    }, 0) + 1

    // 允许重复添加已有路线；所选路线已在本次树形选择中完成去重。
    selectedRoutes.forEach(route => {
      projectDetails.value.push({
        name: route.name,
        folderName: route.folderName,
        jsScriptSettingsObject: null,
        index: nextIndex,
        type: 'Pathing',
        status: 'Enabled',
        schedule: 'Daily',
        runNum: 1,
        allowJsNotification: true
      })
      nextIndex += 1
    })

    checkedPathingKeys.value = []
    pathingSearchInput.value = ''
    pathingSearch.value = ''
    pathingDrawerOpen.value = false
    message.success(`已添加 ${selectedRoutes.length} 条路线，保存后生效`) // 所选路线全部追加，提示本次实际添加数量。
  }

  // ===== 设置标签解析 =====
  const getSettingsLabel = (folderName, key) => {
    const field = detailSettingsLabels.value[folderName]?.[key]
    if (field) {
      return typeof field === 'string' ? field : (field.label || key)
    }
    return key
  }

  const getSettingsType = (folderName, key) => {
    const field = detailSettingsLabels.value[folderName]?.[key]
    if (field && typeof field === 'object') {
      return field.type || ''
    }
    return ''
  }

  const getSettingsOptions = (folderName, key) => {
    const field = detailSettingsLabels.value[folderName]?.[key]
    if (field && typeof field === 'object' && field.options) {
      return field.options
    }
    return []
  }

  // ===== 将项目与配置组设置统一保存 =====
  const saveProjectDetail = async () => { // 同一次请求提交脚本项目和已修改的组设置。
    if (detailSaving.value || detailLoading.value || !detailLoaded.value) return // 阻止重复保存和读取失败后误提交默认数据。
    detailConfigErrors.value = validateGroupConfigPatch(groupConfigOriginal.value, groupConfigDraft.value) // 在发送请求前校验本次修改的组设置字段。
    if (Object.keys(detailConfigErrors.value).length > 0) { // 将用户导向需要修正的设置控件。
      detailTab.value = 'settings' // 自动切换到显示字段错误的配置组设置页签。
      message.error('请检查配置组设置中标红的字段') // 提示用户先修复本地校验错误。
      return // 校验失败时保留全部草稿且不发送保存请求。
    } // 结束组设置字段校验处理。
    detailSaving.value = true // 保存期间禁止关闭、刷新和重复提交。
    try { // 组装兼容原有脚本编辑行为的项目列表。
      const projects = JSON.stringify(projectDetails.value) === originalProjectsSnapshot.value ? [] : projectDetails.value.map(proj => ({ // 未改脚本时发送空增量，避免组设置保存改写历史项目值。
        name: proj.name, // 提交脚本或路线名称。
        folderName: proj.folderName, // 提交本地脚本或路线所在目录。
        index: typeof proj.index === 'string' ? parseInt(proj.index, 10) || 0 : proj.index, // 延续原有项目序号数字转换。
        type: proj.type, // 保留脚本和地图追踪类型。
        status: proj.status, // 保存用户设置的启用状态。
        schedule: proj.schedule || 'Daily', // 保留原有项目调度默认值。
        runNum: proj.runNum || 1, // 保留原有项目重复次数默认值。
        allowJsNotification: proj.allowJsNotification, // 保存脚本通知开关。
        jsScriptSettingsObject: proj.jsScriptSettingsObject || null // 保存脚本自身的设置对象。
      })) // 完成项目列表的保存数据构造。
      const configPatch = buildGroupConfigPatch(groupConfigOriginal.value, groupConfigDraft.value) // 仅提交发生修改的已知组设置叶子字段。
      const savedProjectsSnapshot = JSON.stringify(projectDetails.value) // 记录本次提交的完整项目草稿用于保存后的基准更新。
      const savedConfigSnapshot = JSON.parse(JSON.stringify(groupConfigDraft.value)) // 为成功保存后的设置基准保留独立快照。
      const res = await apiMethods.saveProjectSettings(detailGroupName.value, projects, configPatch, detailRevision.value) // 用文件版本校验将项目和组设置补丁一起写入。
      if (!res || res.status !== 'success') throw Object.assign(new Error(res?.msg || res?.error || '保存配置组失败'), res || {}) // 保留业务错误字段并统一交给保留草稿的错误分支。
      originalProjectsSnapshot.value = savedProjectsSnapshot // 保存成功后更新项目基准，即使重新读取失败也不误报已保存内容。
      groupConfigOriginal.value = savedConfigSnapshot // 保存成功后更新组设置的比较基准。
      detailRevision.value = res.revision || detailRevision.value // 采用后端返回的新文件版本。
      detailConflict.value = false // 成功保存后解除之前的冲突提示。
      message.success('已保存；在 BetterGI 中重新进入调度器可刷新配置') // 说明保存结果和原生程序读取新设置的方法。
      await loadProjectDetail(detailGroupName.value) // 保持当前页签并重新读取已落盘的项目、设置和文件版本。
    } catch (error) { // 保存失败时保留项目及组设置草稿供用户修复或刷新。
      if (error?.statusCode === 409 || error?.status === 409 || error?.code === 'GROUP_CONFIG_CONFLICT' || error?.errorCode === 'GROUP_CONFIG_CONFLICT') { // 识别文件版本已变更的并发冲突。
        detailConflict.value = true // 让弹窗显示冲突说明和主动重新加载入口。
        message.error('配置组已被其他操作修改，当前草稿已保留。请重新加载最新配置后再保存。') // 不自动清空发生冲突时的未保存内容。
      } else { // 展示业务校验或网络保存失败的具体原因。
        if (error?.errors && typeof error.errors === 'object') detailConfigErrors.value = error.errors // 兼容后端按字段路径返回的组设置校验错误。
        if (Object.keys(detailConfigErrors.value).length > 0) detailTab.value = 'settings' // 后端字段校验失败时切换到对应设置页。
        message.error(error?.error || error?.msg || error?.message || '保存配置组失败，请重试') // 优先保留后端返回的中文错误内容。
      } // 结束冲突和常规失败的分类处理。
    } finally { // 无论成功失败都解除保存中的交互锁定。
      detailSaving.value = false // 允许用户继续编辑、重试或关闭详情。
    } // 结束保存错误处理。
  } // 结束配置组统一保存入口。

  // ===== 清理：组件卸载时清除防抖 timer =====
  onBeforeUnmount(() => {
    detailRequestSequence += 1 // 组件卸载后忽略尚未完成的详情请求。
    if (pathingSearchTimer) clearTimeout(pathingSearchTimer)
  })

  return {
    // 状态
    showProjectDetailModal,
    detailGroupName,
    projectDetails,
    detailSettingsLabels,
    detailLoading,
    detailSaving,
    detailTab, // 暴露脚本项目与配置组设置的当前页签。
    groupConfigDraft, // 暴露配置组设置草稿给表单双向绑定。
    groupConfigOriginal, // 暴露加载时快照以保留旧版本字段和值。
    detailLoaded, // 供详情页在成功读取前禁用保存。
    detailError, // 供详情页展示读取失败原因和重试入口。
    detailRevision, // 暴露当前文件版本供详情状态使用。
    detailDirty, // 供弹窗提示存在未保存修改。
    detailConfigErrors, // 为配置组表单提供按字段路径组织的校验反馈。
    detailConflict, // 供弹窗展示外部修改冲突及重新加载入口。
    jsScriptOptions,
    jsScriptLoading,
    selectedJsScript,
    pathingOptions,
    pathingLoading,
    pathingDrawerOpen,
    checkedPathingKeys,
    pathingExpandedKeys,
    pathingSearchInput,
    pathingSearch,
    windowHeight,
    windowWidth,

    // 派生
    isMobileViewport,
    pathingDrawerPlacement,
    pathingDrawerWidth,
    pathingDrawerHeight,
    pathingTreeHeight,
    pathingRouteMap,
    pathingFolderRouteMap,
    checkedPathingRoutes,
    pathingTreeData,
    pathingVisibleFolderKeys,
    activePathingExpandedKeys,

    // 方法
    openProjectDetail,
    closeProjectDetail, // 统一保护关闭按钮、取消按钮和遮罩关闭时的草稿。
    reloadProjectDetail, // 由用户确认后主动读取最新配置组内容。
    loadJsScripts,
    filterSelectOption,
    loadPathingFiles,
    openPathingDrawer,
    onPathingTreeCheck,
    onPathingTreeExpand,
    clearPathingSelection,
    confirmPathingDrawer,
    addJsProject,
    addPathingProjects,
    getSettingsLabel,
    getSettingsType,
    getSettingsOptions,
    saveProjectDetail
  }
}

export default useListGroupsDetail
