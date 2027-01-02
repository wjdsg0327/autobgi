// useListGroupsDetail.js
// 配置组详情与项目/组设置编辑逻辑，同时服务于主从工作台右侧编辑区和共享详情弹窗。
// 统一使用后端 projectSequence 编排语义进行项目增删改排序，并消费 flowresource 完整脚本参数元数据。

import { ref, computed, watch, onMounted, onBeforeUnmount } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { apiMethods } from '@/utils/api'
import { mapToTreeNodes, getTopLevelFolderKeys } from './useListGroupsDetail.helpers.mjs'
import { createGroupConfigDraft, buildGroupConfigPatch, validateGroupConfigPatch } from '@/components/list-groups/groupSettingsSchema.mjs'

let localNodeSeq = 0
const nextNodeUid = () => `lg-node-${++localNodeSeq}`

const cloneJson = (value, fallback = null) => {
  if (value === undefined) return fallback
  try {
    return JSON.parse(JSON.stringify(value))
  } catch {
    return fallback
  }
}

const normalizeProjectRecord = (raw, sourceIndex = null) => ({
  _uid: nextNodeUid(),
  _sourceIndex: sourceIndex,
  name: raw?.name ?? '',
  folderName: raw?.folderName ?? '',
  index: raw?.index ?? 0,
  type: raw?.type || 'Javascript',
  status: raw?.status === 'Disabled' ? 'Disabled' : 'Enabled',
  schedule: raw?.schedule || 'Daily',
  runNum: Number(raw?.runNum) >= 1 ? Math.floor(Number(raw.runNum)) : 1,
  allowJsNotification: raw?.allowJsNotification !== false,
  jsScriptSettingsObject: raw?.type === 'Javascript'
    ? cloneJson(raw?.jsScriptSettingsObject && typeof raw.jsScriptSettingsObject === 'object' ? raw.jsScriptSettingsObject : {}, {})
    : (raw?.jsScriptSettingsObject ? cloneJson(raw.jsScriptSettingsObject, null) : null)
})

const serializeProjectsForCompare = (list) => JSON.stringify(list.map(p => ({
  _sourceIndex: p._sourceIndex,
  name: p.name,
  folderName: p.folderName,
  type: p.type,
  status: p.status,
  schedule: p.schedule,
  runNum: p.runNum,
  allowJsNotification: p.allowJsNotification,
  jsScriptSettingsObject: p.jsScriptSettingsObject
})))

/**
 * @param {object} [deps]
 * @param {import('vue').Ref<number>} [deps.windowHeight] 外部视口高度
 * @param {import('vue').Ref<number>} [deps.windowWidth]  外部视口宽度
 * @param {Function} [deps.onSaved] 保存成功后的回调（用于工作台刷新列表统计）
 */
export const useListGroupsDetail = (deps = {}) => {
  const localWindowHeight = ref(typeof window !== 'undefined' ? window.innerHeight : 720)
  const localWindowWidth = ref(typeof window !== 'undefined' ? window.innerWidth : 1280)
  const windowHeight = deps.windowHeight || localWindowHeight
  const windowWidth = deps.windowWidth || localWindowWidth

  // ===== 详情状态 =====
  const showProjectDetailModal = ref(false)
  const detailGroupName = ref('')
  const projectDetails = ref([])
  const detailSettingsLabels = ref({})
  const jsSchemaCache = ref({}) // { [folderName]: { loading, loaded, error, fields } }
  const detailLoading = ref(false)
  const detailSaving = ref(false)
  const detailTab = ref('projects')
  const groupConfigDraft = ref(createGroupConfigDraft({}))
  const groupConfigOriginal = ref(createGroupConfigDraft({}))
  const detailLoaded = ref(false)
  const detailError = ref('')
  const detailRevision = ref('')
  const detailConfigErrors = ref({})
  const detailConflict = ref(false)
  const originalProjectsSnapshot = ref('[]')
  const projectDraftSnapshot = computed(() => serializeProjectsForCompare(projectDetails.value))
  const groupDraftSnapshot = computed(() => JSON.stringify(groupConfigDraft.value))
  const detailDirty = computed(() => projectDraftSnapshot.value !== originalProjectsSnapshot.value ||
    groupDraftSnapshot.value !== JSON.stringify(groupConfigOriginal.value))
  let detailEditVersion = 0
  // 同步记录草稿变更，刷新返回时也能识别曾经发生过的编辑。
  watch([projectDraftSnapshot, groupDraftSnapshot], () => { detailEditVersion += 1 }, { flush: 'sync' })
  let detailRequestSequence = 0
  let discardConfirmation = null

  // ===== JS 脚本选择 =====
  const jsScriptOptions = ref([])
  const jsScriptLoading = ref(false)
  const selectedJsScript = ref(null)

  // ===== KeyMouse 脚本选择 =====
  const keyMouseOptions = ref([])
  const keyMouseLoading = ref(false)
  const selectedKeyMouseScript = ref(null)

  // ===== 路径追踪抽屉 =====
  const pathingOptions = ref([])
  const pathingLoading = ref(false)
  const pathingDrawerOpen = ref(false)
  const checkedPathingKeys = ref([])
  const pathingExpandedKeys = ref([])
  const pathingSearchInput = ref('')
  const pathingSearch = ref('')
  let pathingSearchTimer = null

  watch(pathingSearchInput, (value) => {
    if (pathingSearchTimer) clearTimeout(pathingSearchTimer)
    pathingSearchTimer = setTimeout(() => {
      pathingSearch.value = value
    }, 180)
  })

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
        const route = pathingRouteMap.value.get(keyText.slice(5))
        if (route) selected.set(route.relativePath, route)
        return
      }
      if (keyText.startsWith('folder:')) {
        const routes = pathingFolderRouteMap.value.get(keyText.slice(7)) || []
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
        if (!level.has(key)) level.set(key, { title: part, key, children: new Map() })
        level = level.get(key).children
      })
      level.set(`file:${route.relativePath}`, { title: route.name, key: `file:${route.relativePath}`, isLeaf: true })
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

  const activePathingExpandedKeys = computed(() => (
    pathingSearch.value ? pathingVisibleFolderKeys.value : pathingExpandedKeys.value
  ))

  // ===== 抽屉响应式尺寸 =====
  const isMobileViewport = computed(() => windowWidth.value <= 640)
  const pathingDrawerPlacement = computed(() => (isMobileViewport.value ? 'bottom' : 'right'))
  const pathingDrawerWidth = computed(() => (isMobileViewport.value ? '100%' : 520))
  const pathingDrawerHeight = computed(() => (isMobileViewport.value ? '88vh' : undefined))
  const pathingTreeHeight = computed(() => {
    const reservedHeight = isMobileViewport.value ? 188 : 220
    const maxHeight = isMobileViewport.value ? windowHeight.value * 0.88 : windowHeight.value
    return Math.max(260, Math.floor(maxHeight - reservedHeight))
  })

  // ===== JS 脚本完整参数元数据（flowresource） =====
  const loadJsScriptSchema = async (folderName, force = false) => {
    if (!folderName) return []
    const existing = jsSchemaCache.value[folderName]
    if (!force && existing && (existing.loading || existing.loaded)) {
      return existing.fields || []
    }
    jsSchemaCache.value = {
      ...jsSchemaCache.value,
      [folderName]: { loading: true, loaded: false, error: '', fields: existing?.fields || [] }
    }
    try {
      const response = await apiMethods.getFlowScriptParameters(folderName)
      const data = response?.data ?? response
      if (data?.status !== 'success' && !Array.isArray(response?.data)) {
        throw new Error(data?.msg || '读取脚本参数失败')
      }
      const list = Array.isArray(response?.data) ? response.data : (Array.isArray(data?.data) ? data.data : [])
      jsSchemaCache.value = {
        ...jsSchemaCache.value,
        [folderName]: { loading: false, loaded: true, error: '', fields: list }
      }
      return list
    } catch (error) {
      jsSchemaCache.value = {
        ...jsSchemaCache.value,
        [folderName]: {
          loading: false,
          loaded: false,
          error: error?.msg || error?.message || '读取脚本参数失败',
          fields: existing?.fields || []
        }
      }
      return []
    }
  }

  const buildDefaultJsSettings = (fields) => {
    const defaults = {}
    if (!Array.isArray(fields)) return defaults
    for (const item of fields) {
      if (!item?.name || item.type === 'separator') continue
      if (Object.hasOwn(item, 'default')) {
        defaults[item.name] = cloneJson(item.default, item.default)
      } else if (item.type === 'checkbox') {
        defaults[item.name] = false
      } else if (item.type === 'multi-checkbox') {
        defaults[item.name] = []
      } else if (item.type === 'number') {
        defaults[item.name] = 0
      } else {
        defaults[item.name] = ''
      }
    }
    return defaults
  }

  // ===== 未保存保护与读取 =====
  const confirmDiscardDetail = () => {
    if (detailSaving.value) return Promise.resolve(false)
    if (!detailDirty.value) return Promise.resolve(true)
    if (discardConfirmation) return discardConfirmation
    discardConfirmation = new Promise(resolve => {
      Modal.confirm({
        title: '放弃未保存的修改？',
        content: '脚本项目和配置组设置的未保存修改都会丢失。',
        okText: '放弃修改',
        cancelText: '继续编辑',
        okButtonProps: { danger: true },
        onOk: () => { resolve(true) },
        onCancel: () => { resolve(false) }
      })
    }).finally(() => { discardConfirmation = null })
    return discardConfirmation
  }

  const loadProjectDetail = async (groupName, savedEditVersion) => {
    const afterSave = savedEditVersion !== undefined
    const canApply = () => groupName === detailGroupName.value &&
      (!afterSave || (detailEditVersion === savedEditVersion && !detailDirty.value))
    if (!canApply()) return false
    const requestSequence = ++detailRequestSequence
    // 保存后的读取不切换到加载界面，也不在失败时清空现有详情。
    if (!afterSave) {
      detailLoading.value = true
      detailLoaded.value = false
      detailError.value = ''
    }
    try {
      const res = await apiMethods.getGroupDetail(groupName)
      if (requestSequence !== detailRequestSequence || !canApply()) return false
      if (!res || res.status !== 'success') throw new Error(res?.msg || res?.error || '获取配置组详情失败')
      const rawProjects = Array.isArray(res.projects) ? res.projects : []
      projectDetails.value = rawProjects.map((proj, idx) => normalizeProjectRecord(proj, idx))
      originalProjectsSnapshot.value = serializeProjectsForCompare(projectDetails.value)
      detailSettingsLabels.value = res.settingsLabels || {}
      groupConfigDraft.value = createGroupConfigDraft(res.config || {})
      groupConfigOriginal.value = createGroupConfigDraft(res.config || {})
      detailRevision.value = res.revision || ''
      detailConfigErrors.value = {}
      detailConflict.value = false
      detailLoaded.value = true
      const folders = [...new Set(projectDetails.value.filter(p => p.type === 'Javascript' && p.folderName).map(p => p.folderName))]
      folders.forEach(folder => { loadJsScriptSchema(folder) })
      return true
    } catch (error) {
      if (requestSequence !== detailRequestSequence || !canApply()) return false
      if (afterSave) {
        message.warning('配置已保存，详情刷新失败；当前编辑内容已保留。')
        return false
      }
      detailError.value = error?.error || error?.msg || error?.message || '获取配置组详情失败，请重试'
      message.error(detailError.value)
      return false
    } finally {
      if (!afterSave && requestSequence === detailRequestSequence) detailLoading.value = false
    }
  }

  const openProjectDetail = async (groupName, tab = 'projects') => {
    if (!groupName) return false
    if (detailGroupName.value === groupName && detailLoaded.value && showProjectDetailModal.value) {
      detailTab.value = tab === 'settings' ? 'settings' : 'projects'
      return true
    }
    if (!(await confirmDiscardDetail())) return false
    detailGroupName.value = groupName
    showProjectDetailModal.value = true
    detailTab.value = tab === 'settings' ? 'settings' : 'projects'
    projectDetails.value = []
    originalProjectsSnapshot.value = '[]'
    detailSettingsLabels.value = {}
    groupConfigDraft.value = createGroupConfigDraft({})
    groupConfigOriginal.value = createGroupConfigDraft({})
    detailRevision.value = ''
    detailConfigErrors.value = {}
    detailConflict.value = false
    selectedJsScript.value = null
    selectedKeyMouseScript.value = null
    checkedPathingKeys.value = []
    pathingSearchInput.value = ''
    pathingSearch.value = ''
    pathingDrawerOpen.value = false
    return await loadProjectDetail(groupName)
  }

  const reloadProjectDetail = async () => {
    if (!(await confirmDiscardDetail())) return
    if (detailGroupName.value) await loadProjectDetail(detailGroupName.value)
  }

  const closeProjectDetail = async () => {
    if (!(await confirmDiscardDetail())) return false
    detailRequestSequence += 1
    showProjectDetailModal.value = false
    pathingDrawerOpen.value = false
    detailLoading.value = false
    detailGroupName.value = ''
    projectDetails.value = []
    originalProjectsSnapshot.value = '[]'
    groupConfigDraft.value = createGroupConfigDraft({})
    groupConfigOriginal.value = createGroupConfigDraft({})
    detailLoaded.value = false
    return true
  }

  const resetAllDrafts = async () => {
    if (!detailLoaded.value) return
    if (!(await confirmDiscardDetail())) return
    await loadProjectDetail(detailGroupName.value)
  }

  // ===== 资源列表加载 =====
  const loadJsScripts = async (force = false) => {
    if (jsScriptLoading.value || (!force && jsScriptOptions.value.length > 0)) return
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
    } catch {
      message.error('加载 JS 脚本失败')
    } finally {
      jsScriptLoading.value = false
    }
  }

  const loadKeyMouseScripts = async (force = false) => {
    if (keyMouseLoading.value || (!force && keyMouseOptions.value.length > 0)) return
    keyMouseLoading.value = true
    try {
      const res = await apiMethods.getLocalKeyMouseScripts()
      const list = Array.isArray(res?.data) ? res.data : []
      keyMouseOptions.value = list.map(item => ({
        name: item.name || '',
        label: item.label || item.name || ''
      })).filter(item => item.name)
    } catch {
      message.error('加载键鼠脚本失败')
    } finally {
      keyMouseLoading.value = false
    }
  }

  const filterSelectOption = (input, option) => {
    const label = String(option?.label || option?.children?.[0] || option?.value || '').toLowerCase()
    return label.includes(input.toLowerCase())
  }

  // ===== 节点增删改排序 =====
  const addJsProject = async (folderArg) => {
    const folderName = typeof folderArg === 'string' ? folderArg : selectedJsScript.value
    if (!folderName) return null
    if (jsScriptOptions.value.length === 0) await loadJsScripts()
    const script = jsScriptOptions.value.find(item => item.name === folderName)
    const schemaFields = await loadJsScriptSchema(folderName)
    const defaultSettings = buildDefaultJsSettings(schemaFields)
    const node = normalizeProjectRecord({
      name: script?.chineseName || folderName,
      folderName,
      jsScriptSettingsObject: defaultSettings,
      index: projectDetails.value.length + 1,
      type: 'Javascript',
      status: 'Enabled',
      schedule: 'Daily',
      runNum: 1,
      allowJsNotification: true
    }, null)
    projectDetails.value.push(node)
    if (typeof folderArg !== 'string') selectedJsScript.value = null
    message.success('已添加 JS 脚本，保存后生效')
    return node._uid
  }

  const addShellProject = (command = 'echo "Hello BetterGI"') => {
    const cmd = typeof command === 'string' && command.trim() ? command : 'echo "Hello BetterGI"'
    const node = normalizeProjectRecord({
      name: cmd,
      folderName: '',
      jsScriptSettingsObject: null,
      index: projectDetails.value.length + 1,
      type: 'Shell',
      status: 'Enabled',
      schedule: 'Daily',
      runNum: 1,
      allowJsNotification: true
    }, null)
    projectDetails.value.push(node)
    message.success('已添加 Shell 命令节点，保存后生效')
    return node._uid
  }

  const addKeyMouseProject = async (fileNameArg) => {
    const fileName = typeof fileNameArg === 'string' ? fileNameArg : selectedKeyMouseScript.value
    if (!fileName) return null
    const node = normalizeProjectRecord({
      name: fileName,
      folderName: '',
      jsScriptSettingsObject: null,
      index: projectDetails.value.length + 1,
      type: 'KeyMouse',
      status: 'Enabled',
      schedule: 'Daily',
      runNum: 1,
      allowJsNotification: true
    }, null)
    projectDetails.value.push(node)
    if (typeof fileNameArg !== 'string') selectedKeyMouseScript.value = null
    message.success('已添加键鼠脚本，保存后生效')
    return node._uid
  }

  const loadPathingFiles = async (force = false) => {
    if (pathingLoading.value || (!force && pathingOptions.value.length > 0)) return
    pathingLoading.value = true
    try {
      const res = await apiMethods.getLocalPathingFiles()
      const list = Array.isArray(res?.data) ? res.data : []
      pathingOptions.value = list.map(item => ({
        name: item.name || '',
        folderName: item.folderName || '',
        relativePath: item.relativePath || '',
        label: item.folderName ? `${item.folderName}\\${item.name}` : (item.name || '')
      })).filter(item => item.name && item.relativePath)
      pathingExpandedKeys.value = getTopLevelFolderKeys(pathingOptions.value)
    } catch {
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
    if (!pathingSearch.value) pathingExpandedKeys.value = keys
  }

  const clearPathingSelection = () => {
    checkedPathingKeys.value = []
  }

  const confirmPathingDrawer = () => {
    pathingDrawerOpen.value = false
  }

  const addPathingProjects = async () => {
    if (checkedPathingRoutes.value.length === 0) return []
    if (pathingOptions.value.length === 0) await loadPathingFiles()
    const selectedRoutes = checkedPathingRoutes.value
    const addedUids = []
    selectedRoutes.forEach(route => {
      const node = normalizeProjectRecord({
        name: route.name,
        folderName: route.folderName,
        jsScriptSettingsObject: null,
        index: projectDetails.value.length + 1,
        type: 'Pathing',
        status: 'Enabled',
        schedule: 'Daily',
        runNum: 1,
        allowJsNotification: true
      }, null)
      projectDetails.value.push(node)
      addedUids.push(node._uid)
    })
    checkedPathingKeys.value = []
    pathingSearchInput.value = ''
    pathingSearch.value = ''
    pathingDrawerOpen.value = false
    message.success(`已添加 ${selectedRoutes.length} 条路线，保存后生效`)
    return addedUids
  }

  const moveProject = (fromIndex, toIndex) => {
    if (fromIndex === toIndex) return
    if (fromIndex < 0 || fromIndex >= projectDetails.value.length) return
    if (toIndex < 0 || toIndex >= projectDetails.value.length) return
    const next = [...projectDetails.value]
    const [item] = next.splice(fromIndex, 1)
    next.splice(toIndex, 0, item)
    projectDetails.value = next
  }

  const duplicateProject = (uid) => {
    const idx = projectDetails.value.findIndex(p => p._uid === uid)
    if (idx < 0) return null
    const src = projectDetails.value[idx]
    const copy = normalizeProjectRecord({ ...src }, null)
    const next = [...projectDetails.value]
    next.splice(idx + 1, 0, copy)
    projectDetails.value = next
    return copy._uid
  }

  const removeProject = (uid) => {
    projectDetails.value = projectDetails.value.filter(p => p._uid !== uid)
  }

  const batchSetProjectStatus = (uids, status) => {
    const set = new Set(uids)
    projectDetails.value.forEach(p => {
      if (set.has(p._uid)) p.status = status
    })
  }

  const batchRemoveProjects = (uids) => {
    const set = new Set(uids)
    projectDetails.value = projectDetails.value.filter(p => !set.has(p._uid))
  }

  // ===== 构造 projectSequence 并统一保存 =====
  const buildProjectSequence = () => projectDetails.value.map(proj => {
    const changes = {
      type: proj.type,
      name: proj.name,
      folderName: proj.folderName || '',
      status: proj.status === 'Disabled' ? 'Disabled' : 'Enabled',
      schedule: proj.schedule || 'Daily',
      runNum: Math.max(1, Math.floor(Number(proj.runNum) || 1)),
      allowJsNotification: proj.allowJsNotification !== false
    }
    if (proj.type === 'Javascript') {
      changes.jsScriptSettingsObject = proj.jsScriptSettingsObject && typeof proj.jsScriptSettingsObject === 'object'
        ? proj.jsScriptSettingsObject
        : {}
    }
    return {
      sourceIndex: proj._sourceIndex !== null && proj._sourceIndex !== undefined ? proj._sourceIndex : null,
      changes
    }
  })

  const saveProjectDetail = async () => {
    if (detailSaving.value || detailLoading.value || !detailLoaded.value) return false
    detailConfigErrors.value = validateGroupConfigPatch(groupConfigOriginal.value, groupConfigDraft.value)
    if (Object.keys(detailConfigErrors.value).length > 0) {
      detailTab.value = 'settings'
      message.error('请检查配置组设置中标红的字段')
      return false
    }
    const emptyShell = projectDetails.value.find(p => p.type === 'Shell' && !String(p.name || '').trim())
    if (emptyShell) {
      detailTab.value = 'projects'
      message.error('Shell 命令节点内容不能为空')
      return false
    }
    detailSaving.value = true
    const requestSequence = detailRequestSequence
    const groupName = detailGroupName.value
    let refreshEditVersion
    try {
      const submittedVersion = detailEditVersion
      const projectsChanged = projectDraftSnapshot.value !== originalProjectsSnapshot.value
      const configPatch = buildGroupConfigPatch(groupConfigOriginal.value, groupConfigDraft.value)
      const submittedConfig = cloneJson(groupConfigDraft.value)
      const submittedProjects = projectsChanged ? cloneJson(projectDetails.value, []) : []
      const payload = {
        groupName,
        revision: detailRevision.value,
        ...(projectsChanged ? { projectSequence: cloneJson(buildProjectSequence(), []) } : {}),
        ...(Object.keys(configPatch).length > 0 ? { config: configPatch } : {})
      }
      const res = await apiMethods.saveGroupFlow(payload)
      if (requestSequence !== detailRequestSequence || groupName !== detailGroupName.value) return false
      if (!res || res.status !== 'success') {
        throw Object.assign(new Error(res?.msg || res?.error || '保存配置组失败'), res || {})
      }
      detailRevision.value = res.revision || detailRevision.value
      detailConflict.value = false
      const editedDuringSave = detailEditVersion !== submittedVersion
      // 磁盘按已提交顺序重新编号；只同步仍存在节点的来源下标，保留其新编辑和顺序。
      if (projectsChanged) {
        const savedPositions = new Map(submittedProjects.map((project, index) => {
          Object.assign(project, payload.projectSequence[index].changes, { _sourceIndex: index, index: index + 1 })
          return [project._uid, index]
        }))
        for (const project of projectDetails.value) {
          project._sourceIndex = savedPositions.get(project._uid) ?? null
          if (project._sourceIndex !== null) project.index = project._sourceIndex + 1
        }
        originalProjectsSnapshot.value = serializeProjectsForCompare(submittedProjects)
      }
      groupConfigOriginal.value = submittedConfig
      message.success('已保存；在 BetterGI 中重新进入调度器可刷新配置')
      if (!editedDuringSave && !detailDirty.value) refreshEditVersion = detailEditVersion
      if (typeof deps.onSaved === 'function') {
        deps.onSaved(groupName)
      }
      return true
    } catch (error) {
      if (requestSequence !== detailRequestSequence || groupName !== detailGroupName.value) return false
      if (error?.statusCode === 409 || error?.status === 409 || error?.code === 'GROUP_CONFIG_CONFLICT' || error?.errorCode === 'GROUP_CONFIG_CONFLICT') {
        detailConflict.value = true
        message.error('配置组已被其他操作修改，当前草稿已保留。请重新加载最新配置后再保存。')
      } else {
        if (error?.errors && typeof error.errors === 'object') detailConfigErrors.value = error.errors
        if (Object.keys(detailConfigErrors.value).length > 0) detailTab.value = 'settings'
        message.error(error?.error || error?.msg || error?.message || '保存配置组失败，请重试')
      }
      return false
    } finally {
      detailSaving.value = false
      // 保存完成立即恢复编辑；后台读回仅在此版本的草稿仍干净时才应用。
      if (refreshEditVersion !== undefined) void loadProjectDetail(groupName, refreshEditVersion)
    }
  }

  // 浏览器刷新与关闭共用现有草稿状态；路由守卫由工作台注册。
  const beforeUnload = event => {
    if (!detailDirty.value && !detailSaving.value) return
    event.preventDefault()
    event.returnValue = ''
  }
  onMounted(() => window.addEventListener('beforeunload', beforeUnload))
  onBeforeUnmount(() => {
    detailRequestSequence += 1
    window.removeEventListener('beforeunload', beforeUnload)
    if (pathingSearchTimer) clearTimeout(pathingSearchTimer)
  })

  return {
    showProjectDetailModal,
    detailGroupName,
    projectDetails,
    detailSettingsLabels,
    jsSchemaCache,
    detailLoading,
    detailSaving,
    detailTab,
    groupConfigDraft,
    groupConfigOriginal,
    detailLoaded,
    detailError,
    detailRevision,
    detailDirty,
    detailConfigErrors,
    detailConflict,
    jsScriptOptions,
    jsScriptLoading,
    selectedJsScript,
    keyMouseOptions,
    keyMouseLoading,
    selectedKeyMouseScript,
    pathingOptions,
    pathingLoading,
    pathingDrawerOpen,
    checkedPathingKeys,
    pathingExpandedKeys,
    pathingSearchInput,
    pathingSearch,
    windowHeight,
    windowWidth,
    pathingDrawerPlacement,
    pathingDrawerWidth,
    pathingDrawerHeight,
    pathingTreeHeight,
    checkedPathingRoutes,
    pathingTreeData,
    activePathingExpandedKeys,
    confirmDiscardDetail,
    openProjectDetail,
    reloadProjectDetail,
    closeProjectDetail,
    resetAllDrafts,
    loadJsScripts,
    loadJsScriptSchema,
    loadKeyMouseScripts,
    loadPathingFiles,
    filterSelectOption,
    openPathingDrawer,
    onPathingTreeCheck,
    onPathingTreeExpand,
    clearPathingSelection,
    confirmPathingDrawer,
    addJsProject,
    addPathingProjects,
    addShellProject,
    addKeyMouseProject,
    moveProject,
    duplicateProject,
    removeProject,
    batchSetProjectStatus,
    batchRemoveProjects,
    saveProjectDetail
  }
}

export default useListGroupsDetail
