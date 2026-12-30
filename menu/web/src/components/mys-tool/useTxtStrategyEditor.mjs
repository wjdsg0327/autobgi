// 工作区状态集中管理；文件、正文、收藏各自维护错误，异步失败不清空用户输入。
import { computed, ref, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { Modal, message } from 'ant-design-vue'
import { apiMethods as api } from '@/utils/api'
import { normalizeNewlines, parseTXT, applyChange, insertSegment, insertActions, removeAction, removeSegment, moveAction, setRounds, roundsError, fixInlineComment, cursorInsertion, matchesRound } from './txtStrategyModel.mjs'

const draftPrefix = 'abgi.txt-strategy.draft.v1'
const explain = (error) => error?.message || error?.msg || error?.error || '请求失败，请重试'
const unwrap = (response) => { if (response?.status !== 'success') throw new Error(explain(response)); return response.data }
const confirm = (title, content) => new Promise((resolve) => Modal.confirm({ title, content, okText: '继续', cancelText: '取消', onOk: () => resolve(true), onCancel: () => resolve(false) }))

// 诊断项保留解析器的原始区间，确定性错误只附加可撤销的最小修复信息。
function addDiagnosticFix(item, source, catalog) {
  const from = Number(item?.from), to = Number(item?.to ?? from)
  if (!Number.isInteger(from) || from < 0 || from > source.length) return item
  const text = source.slice(from, Math.max(from, to))
  const punctuation = text.search(/[，（）]/u)
  if (punctuation >= 0) {
    const value = text[punctuation]
    return { ...item, fixType: 'punctuation', fixFrom: from + punctuation, fixTo: from + punctuation + 1, fixValue: { '，': ',', '（': '(', '）': ')' }[value], fixLabel: '改为英文标点' }
  }
  const methodMatch = text.match(/^([A-Za-z][A-Za-z0-9_]*)/u)
  const method = methodMatch?.[1]
  const definition = method && catalog.actions.find((action) => action.method !== method && action.method.toLowerCase() === method.toLowerCase())
  if (definition) return { ...item, fixType: 'method-case', fixFrom: from, fixTo: from + method.length, fixValue: definition.method, fixLabel: '统一方法名' }
  const emptyMatch = text.match(/^([A-Za-z][A-Za-z0-9_]*)\s*\(\s*\)$/u)
  const emptyDefinition = emptyMatch && catalog.actions.find((action) => action.method === emptyMatch[1] && action.max === 0)
  if (emptyDefinition) return { ...item, fixType: 'empty-parentheses', fixFrom: from, fixTo: from + text.length, fixValue: emptyDefinition.method, fixLabel: '移除空括号' }
  return item
}

// 全角标点本身可被解析器兼容，但在 TXT 中统一为英文标点可避免跨工具复制时产生歧义。
function findPunctuationDiagnostics(source, existing) {
  const result = []
  let offset = 0
  for (const line of source.split('\n')) {
    const commentAt = line.indexOf('//')
    for (let index = 0; index < line.length; index++) {
      const value = line[index]
      if (!/[，（）]/u.test(value) || commentAt >= 0 && index >= commentAt) continue
      const from = offset + index
      if (existing.some((item) => Number(item.from) <= from && Number(item.to ?? item.from) > from)) continue
      const prefix = source.slice(0, from)
      result.push({ severity: 'error', message: '请使用英文标点，便于在不同编辑器中稳定解析', from, to: from + 1, line: prefix.split('\n').length, column: from - prefix.lastIndexOf('\n'), fixType: 'punctuation', fixFrom: from, fixTo: from + 1, fixValue: { '，': ',', '（': '(', '）': ')' }[value], fixLabel: '改为英文标点' })
    }
    offset += line.length + 1
  }
  return result
}

export function useTxtStrategyEditor(options = {}) {
  // 每个浏览器标签页使用独立草稿，避免另一页关闭或保存时删除当前页未保存的内容。
  let draftOwner = `${Date.now()}-${Math.random().toString(36).slice(2)}`
  try { draftOwner = sessionStorage.getItem(`${draftPrefix}.owner`) || draftOwner; sessionStorage.setItem(`${draftPrefix}.owner`, draftOwner) } catch { /* 禁用会话存储时仍保留本次页面的独立标识。 */ }
  const draftKey = `${draftPrefix}.${draftOwner}`
  const code = ref(null), fileInput = ref(null)
  const content = ref(''), savedContent = ref(''), path = ref(''), version = ref(''), owned = ref(false)
  const catalog = ref({ actions: [], characters: [], snippets: [], maxBytes: 131072 })
  const catalogReady = ref(false), loading = ref(false), busy = ref(false), disposed = ref(false)
  const files = ref([]), directories = ref(['']), listError = ref(''), catalogError = ref(''), snippetError = ref(''), saveError = ref('')
  const snippets = ref([]), remoteDiagnostics = ref([]), remoteError = ref(''), recoverableDraft = ref(null)
  const fileSearch = ref(''), librarySearch = ref(''), libraryTab = ref('generic'), mobileView = ref('visual'), insertionMode = ref('visual')
  const activeIndex = ref(0), selectedAction = ref(-1), checkedActions = ref([]), newCharacter = ref(''), previewRound = ref(1), roundInput = ref('')
  const saveOpen = ref(false), saveName = ref(''), saveDirectory = ref(''), saveMode = ref('create')
  const snippetOpen = ref(false), snippetDraft = ref({}), snippetRepeat = ref(1), snippetTarget = ref('segment')
  const favoriteOpen = ref(false), favoriteDraft = ref({}), favoriteBusy = ref(false)
  let validationTimer, draftTimer, validationRequest = 0, openRequest = 0

  // 原文变化重新解析，不通过角色选择或候选勾选重建整份文档。
  const parsed = computed(() => parseTXT(content.value, catalog.value))
  const segment = computed(() => parsed.value.segments[activeIndex.value] || null)
  const dirty = computed(() => content.value !== savedContent.value)
  const diagnostics = computed(() => {
    const result = [...parsed.value.diagnostics]
    for (const item of remoteDiagnostics.value) if (!result.some((existing) => existing.from === item.from && existing.severity === item.severity && existing.message === item.message)) result.push(item)
    const annotated = result.map((item) => addDiagnosticFix(item, content.value, catalog.value))
    return [...annotated, ...findPunctuationDiagnostics(content.value, annotated)]
  })
  const errors = computed(() => diagnostics.value.filter((item) => item.severity === 'error'))
  const warnings = computed(() => diagnostics.value.filter((item) => item.severity === 'warning'))
  const visibleFiles = computed(() => files.value.filter((item) => item.path.toLowerCase().includes(fileSearch.value.toLowerCase())))
  // 当前数据源角色优先置顶，选项保留等级和命座摘要，其他角色仍来自完整动作目录。
  const characterRecords = options.characterRecords || ref([])
  const dataSource = options.dataSource || ref('mys')
  const editorView = options.editorView || mobileView
  const panelRecordBase = (record) => record?.base && typeof record.base === 'object' ? record.base : record || {}
  const panelRecordName = (record) => String(panelRecordBase(record).name || record?.name || record?.characterName || record?.character_name || '').trim()
  const panelRecordLevel = (record) => Number(panelRecordBase(record).level || record?.build?.level || record?.character?.level || 0) || 0
  const panelRecordConstellation = (record) => Number(panelRecordBase(record).actived_constellation_num ?? panelRecordBase(record).constellation ?? record?.constellationLevel ?? record?.character?.constellation ?? 0) || 0
  const characterOptions = computed(() => {
    const owned = new Map()
    for (const record of characterRecords.value || []) {
      const name = panelRecordName(record)
      if (!name || owned.has(name)) continue
      const level = panelRecordLevel(record), constellation = panelRecordConstellation(record)
      owned.set(name, { label: `${name} · Lv.${level || '-'} · ${constellation}命`, value: name, title: `${name}，等级 ${level || '未知'}，命座 ${constellation}` })
    }
    const rest = (catalog.value.characters || []).map((item) => ({ label: item.name, value: item.name })).filter((item) => !owned.has(item.value))
    return [
      ...(owned.size ? [{ label: `${dataSource.value === 'moongazer' ? '望月数据' : '当前数据源'} · 已拥有 ${owned.size}`, options: [...owned.values()] }] : []),
      { label: '其他角色', options: rest },
    ]
  })
  const libraryItems = computed(() => {
    const items = libraryTab.value === 'personal' ? snippets.value : catalog.value.snippets.filter((item) => item.category === libraryTab.value)
    const keyword = librarySearch.value.toLowerCase()
    const character = segment.value?.character || newCharacter.value
    return items.filter((item) => (!keyword || `${item.name} ${item.character} ${item.description}`.toLowerCase().includes(keyword)) && (libraryTab.value !== 'character' || keyword || !character || item.character === character))
  })
  const preview = computed(() => parsed.value.segments.filter((item) => matchesRound(item.rounds, previewRound.value)))
  const snippetText = computed(() => Array.from({ length: Math.max(1, Math.min(50, Math.floor(Number(snippetRepeat.value) || 1))) }, () => snippetDraft.value.content || '').join(','))
  const snippetDiagnostics = computed(() => parseTXT(`${newCharacter.value || '钟离'} ${snippetText.value}`, catalog.value).diagnostics.filter((item) => item.severity === 'error'))
  const snippetTimings = computed(() => {
    const value = snippetDraft.value.content || '', result = []
    for (const match of value.matchAll(/\b(attack|charge|wait|after|dash|w|a|s|d)\((\d+(?:\.\d+)?)\)/gu)) result.push({ from: match.index + match[1].length + 1, to: match.index + match[0].length - 1, method: match[1], value: Number(match[2]) })
    return result
  })

  // 保存草稿只写本浏览器，原策略始终需要显式保存；写入失败有明确提示。
  function persistDraft() {
    try {
      if (dirty.value) localStorage.setItem(draftKey, JSON.stringify({ content: content.value, savedContent: savedContent.value, path: path.value, version: version.value, owned: owned.value, at: Date.now() }))
      else if (recoverableDraft.value?._key !== draftKey) localStorage.removeItem(draftKey)
    } catch { message.warning('浏览器草稿空间不足，请下载 TXT 或保存策略') }
  }
  async function guard() { return !dirty.value || await confirm('当前策略有未保存修改', '继续将替换当前编辑内容，请先保存或下载需要保留的策略。') }
  function change(value) {
    if (!value) return
    if (code.value) code.value.change(value)
    else content.value = applyChange(content.value, value)
  }
  async function resetDocument(document = {}) {
    content.value = normalizeNewlines(document.content || '')
    savedContent.value = content.value; path.value = document.path || ''; version.value = document.version || ''; owned.value = false
    activeIndex.value = 0; selectedAction.value = -1; checkedActions.value = []; remoteDiagnostics.value = []; saveError.value = ''
    await nextTick(); code.value?.reset(content.value)
  }
  // 外部工作台加载与内部读取共用完整事务，避免正文、版本和保存基线分离。
  async function loadExternalContent(filePath, text, fileVersion = '') {
    openRequest++
    loading.value = true
    try {
      await resetDocument({ path: filePath, content: text, version: fileVersion })
      saveName.value = ''
    } finally { loading.value = false }
  }
  // 切换文档使旧读取失效；读取未结束时禁止保存，避免内容与路径来自不同文档。
  async function newDocument() { if (busy.value || !await guard() || busy.value) return; openRequest++; loading.value = false; saveName.value = ''; await resetDocument() }
  async function loadFiles() {
    listError.value = ''
    try { const data = unwrap(await api.getTxtStrategyFiles()); if (disposed.value) return; files.value = data.files; directories.value = data.directories; listError.value = data.warnings.join('；') }
    catch (error) { if (!disposed.value) listError.value = explain(error) }
  }
  async function openFile(filePath) {
    if (busy.value || !await guard() || busy.value) return
    const request = ++openRequest, original = content.value; loading.value = true
    try {
      const data = unwrap(await api.getTxtStrategyFile(filePath))
      if (disposed.value || request !== openRequest || content.value !== original && !await guard()) return
      if (!disposed.value && request === openRequest) await resetDocument(data)
    }
    catch (error) { if (!disposed.value && request === openRequest) message.error(explain(error)) }
    finally { if (request === openRequest) loading.value = false }
  }
  async function importFile(event) {
    const file = event.target.files?.[0]; event.target.value = ''
    if (!file || busy.value || !await guard() || busy.value) return
    if (!/\.txt$/iu.test(file.name) || file.size > 131075) { message.error('请选择不超过 128 KiB 的 UTF-8 TXT 文件'); return }
    const request = ++openRequest, original = content.value; loading.value = true
    try {
      const text = new TextDecoder('utf-8', { fatal: true }).decode(await file.arrayBuffer())
      if (disposed.value || request !== openRequest || content.value !== original && !await guard()) return
      await resetDocument({ content: text }); savedContent.value = ''; saveName.value = file.name
      message.success('已导入编辑区，保存后才会写入 BetterGI')
    } catch { message.error('无法读取文件，请使用 UTF-8 编码') }
    finally { if (request === openRequest) loading.value = false }
  }
  async function recoverDraft() {
    const draft = recoverableDraft.value; if (!draft) return
    if (busy.value || !await guard() || busy.value) return
    openRequest++; loading.value = false
    content.value = normalizeNewlines(draft.content); savedContent.value = draft.savedContent || ''; path.value = draft.path || ''; version.value = draft.version || ''; owned.value = Boolean(draft.owned)
    recoverableDraft.value = null; persistDraft(); nextTick(() => code.value?.reset(content.value))
    // 只移除被恢复的旧副本；其他标签页正在维护的草稿保持独立。
    if (draft._key === draftPrefix) { try { localStorage.removeItem(draft._key) } catch { /* 旧版本草稿保留不影响编辑。 */ } }
  }
  function discardDraft() { const key = recoverableDraft.value?._key; recoverableDraft.value = null; try { if (key) localStorage.removeItem(key) } catch { message.warning('浏览器不允许清理草稿') } }

  // 打开既有文件默认另存副本，只有本会话创建的文件可直接保存。
  function nextCopyName(source) {
    const base = source.replace(/\.txt$/iu, '') || '新战斗策略'
    let candidate = `${base}-副本.txt`, number = 2
    while (files.value.some((item) => item.path.toLowerCase() === candidate.toLowerCase())) candidate = `${base}-副本${number++}.txt`
    return candidate
  }
  function prepareSave(asCopy = false, overwrite = false) {
    if (busy.value || !catalogReady.value) return Promise.resolve(false)
    if (loading.value) { message.info('正在读取策略，请稍后保存'); return Promise.resolve(false) }
    saveError.value = ''
    if (errors.value.length) { message.warning('请先修正语法错误，再保存策略'); return Promise.resolve(false) }
    if (owned.value && !asCopy && !overwrite) return performSave(path.value, 'update')
    saveMode.value = overwrite ? 'update' : 'create'
    const target = overwrite ? path.value : path.value ? nextCopyName(path.value) : saveName.value || '新战斗策略.txt'
    const slash = target.lastIndexOf('/')
    saveDirectory.value = slash < 0 ? '' : target.slice(0, slash)
    saveName.value = target.slice(slash + 1)
    saveOpen.value = true
    return new Promise((resolve) => { pendingSaveResolve = resolve })
  }
  let pendingSaveResolve = null
  async function performSave(target, mode) {
    if (busy.value || loading.value) return false
    busy.value = true; saveError.value = ''
    const snapshot = content.value
    try {
      const result = unwrap(await api.saveTxtStrategy({ path: target, content: snapshot, mode, expectedVersion: mode === 'update' ? version.value : '' }))
      path.value = result.path; version.value = result.version; savedContent.value = normalizeNewlines(snapshot); owned.value = true; saveOpen.value = false
      recoverableDraft.value = null; persistDraft(); await loadFiles()
      message.success(mode === 'create' ? '策略已保存，请在 BetterGI 中选择新策略' : '已保存，原内容已自动备份')
      return content.value === savedContent.value
    } catch (error) {
      saveError.value = explain(error)
      if (content.value === snapshot && Array.isArray(error?.diagnostics)) remoteDiagnostics.value = error.diagnostics
      return false
    } finally { busy.value = false }
  }
  async function submitSave() {
    const filename = saveName.value.trim()
    if (!filename || /[\\/]/u.test(filename)) { saveError.value = '请输入不含目录分隔符的文件名'; pendingSaveResolve?.(false); pendingSaveResolve = null; return false }
    const target = `${saveDirectory.value ? `${saveDirectory.value}/` : ''}${/\.txt$/iu.test(filename) ? filename : `${filename}.txt`}`
    if (saveMode.value === 'update' && !await confirm('覆盖原策略', `将更新 ${path.value}，保存前会自动备份原文件。`)) { pendingSaveResolve?.(false); pendingSaveResolve = null; return false }
    const result = await performSave(target, saveMode.value)
    pendingSaveResolve?.(result); pendingSaveResolve = null
    return result
  }
  // 关闭保存对话框等同取消，保证等待中的工作台切换可以结束。
  function cancelPendingSave() { saveOpen.value = false; pendingSaveResolve?.(false); pendingSaveResolve = null }
  function download() {
    const url = URL.createObjectURL(new Blob([content.value], { type: 'text/plain;charset=utf-8' }))
    const link = document.createElement('a'); link.href = url; link.download = path.value.split('/').pop() || '战斗策略草稿.txt'; link.click(); setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
  async function copy(text = content.value) {
    try { await navigator.clipboard.writeText(text); message.success('已复制') }
    catch { message.warning('浏览器不允许剪贴板访问，请在文本编辑器中选中并复制') }
  }

  // 编排只作用于当前选中段及动作，不合并同名角色的其他出场段。
  function selectSegment(index) { activeIndex.value = index; selectedAction.value = -1; checkedActions.value = []; insertionMode.value = 'visual' }
  function selectAction(index) { selectedAction.value = index; insertionMode.value = 'visual' }
  function onSelection(selection) {
    if (insertionMode.value !== 'text') return
    const index = parsed.value.segments.findIndex((item) => selection.from >= item.from && selection.from <= item.to)
    if (index >= 0) { activeIndex.value = index; selectedAction.value = parsed.value.segments[index].actions.findIndex((item) => selection.from >= item.from && selection.from <= item.to) }
  }
  function appendSegment(character = newCharacter.value, actions = 'e') {
    if (!character) { message.warning('请先选择角色'); return }
    const edit = insertSegment(content.value, segment.value, character, actions)
    change(edit); activeIndex.value = parsed.value.segments.findIndex(item => item.statementFrom >= edit.from && item.character === character); selectedAction.value = -1; checkedActions.value = []
  }
  function insert(text, target = insertionMode.value) {
    if (target === 'new') { appendSegment(snippetDraft.value.character || newCharacter.value, text); return }
    if (target === 'text') { change(cursorInsertion(content.value, code.value?.selection() || { from: content.value.length, to: content.value.length }, text, newCharacter.value || segment.value?.character || '钟离')); return }
    if (!segment.value) { appendSegment(newCharacter.value, text); return }
    if (!segment.value.valid) { message.warning('当前段存在错误，请先在文本编辑器中修正'); return }
    change(insertActions(segment.value, selectedAction.value < 0 ? segment.value.actions.length - 1 : selectedAction.value, text))
  }
  function remove(index) {
    if (segment.value?.valid) change(segment.value.actions.length === 1 ? removeSegment(content.value, segment.value, parsed.value.segments) : removeAction(segment.value, index))
    activeIndex.value = Math.max(0, Math.min(activeIndex.value, parsed.value.segments.length - 1)); checkedActions.value = []
  }
  function move(from, to) { if (segment.value?.valid) { change(moveAction(content.value, segment.value, from, to)); selectedAction.value = to; checkedActions.value = [] } }
  function duplicate(index) { const action = segment.value?.actions[index]; if (action && segment.value.valid) change(insertActions(segment.value, index, action.text)) }
  function updateRounds() { const error = roundInput.value ? roundsError(roundInput.value) : ''; if (error) { message.warning(error); return }; if (segment.value?.valid) change(setRounds(segment.value, roundInput.value.trim())) }
  // 点击动作库立即插入默认指令，并选中新动作，使连续点击按先后顺序编排。
  function addAction(action) {
    const visual = insertionMode.value !== 'text', count = segment.value?.actions.length || 0
    const index = selectedAction.value < 0 ? count : Math.min(selectedAction.value + 1, count)
    insert(action.example)
    if (visual && segment.value?.actions.length === count + 1) { selectedAction.value = index; checkedActions.value = [] }
  }
  // 行内参数只替换当前动作；允许暂时为空或无效，避免出错后控件反而无法修正。
  function updateAction(index, value) {
    const action = segment.value?.actions[index]
    if (!action?.definition) return
    const insert = `${value.method}${value.args.length ? `(${value.args.join(',')})` : ''}`
    if (insert === action.text) return
    selectAction(index)
    change({ from: action.from, to: action.to, insert })
  }
  function jumpTo(item) { editorView.value = 'text'; mobileView.value = 'text'; code.value?.focusRange(item.from, item.to) }
  function fixComment(item) { change(fixInlineComment(content.value, item.from)) }
  // 常见的确定性语法修复都生成普通文本变更，因此可以沿用编辑器撤销历史。
  function fixDiagnostic(item) {
    if (!item?.fixType) return
    if (item.fixType === 'punctuation') change({ from: item.fixFrom, to: item.fixTo, insert: item.fixValue })
    if (item.fixType === 'method-case') change({ from: item.fixFrom, to: item.fixTo, insert: item.fixValue })
    if (item.fixType === 'empty-parentheses') change({ from: item.fixFrom, to: item.fixTo, insert: item.fixValue })
  }

  // 将多处局部改动合并为一次事务，批量操作可以一次撤销并保留原始空白。
  function applyEdits(edits) {
    const list = edits.filter((item) => item && item.from <= item.to).sort((a, b) => a.from - b.from)
    if (!list.length) return false
    const first = list[0], last = list[list.length - 1]
    let cursor = first.from, insert = ''
    for (const item of list) {
      if (item.from < cursor) return false
      insert += content.value.slice(cursor, item.from) + item.insert
      cursor = item.to
    }
    insert += content.value.slice(cursor, last.to)
    change({ from: first.from, to: last.to, insert })
    return true
  }
  function selectedIndexes() {
    return [...new Set(checkedActions.value)].filter((index) => segment.value?.actions[index]).sort((a, b) => a - b)
  }
  function batchDuplicate() {
    if (!segment.value?.valid) return
    const indexes = selectedIndexes()
    if (!indexes.length) return
    applyEdits(indexes.map((index) => {
      const action = segment.value.actions[index]
      return { from: action.to, to: action.to, insert: `,${action.text}` }
    }))
    checkedActions.value = []
  }
  function batchDelete() {
    if (!segment.value?.valid) return
    const indexes = selectedIndexes()
    if (!indexes.length) return
    if (indexes.length === segment.value.actions.length) {
      change(removeSegment(content.value, segment.value, parsed.value.segments))
    } else {
      const edits = []
      let start = 0
      while (start < indexes.length) {
        let end = start
        while (indexes[end + 1] === indexes[end] + 1) end++
        const first = indexes[start], last = indexes[end]
        if (first === 0) edits.push({ from: segment.value.actions[first].from, to: segment.value.actions[last + 1].from, insert: '' })
        else edits.push({ from: segment.value.actions[first - 1].to, to: segment.value.actions[last].to, insert: '' })
        start = end + 1
      }
      applyEdits(edits)
    }
    checkedActions.value = []; selectedAction.value = -1
  }
  function batchAdjustDuration(delta) {
    if (!segment.value?.valid) return
    const edits = []
    for (const index of selectedIndexes()) {
      const action = segment.value.actions[index]
      const argumentIndex = action.definition?.kind === 'walk' ? 1 : ['seconds', 'positiveSeconds'].includes(action.definition?.kind) ? 0 : -1
      const current = argumentIndex < 0 ? NaN : Number(action.args[argumentIndex])
      if (!Number.isFinite(current)) continue
      const minimum = ['positiveSeconds', 'walk'].includes(action.definition.kind) ? 0.1 : 0
      const value = Math.max(minimum, Number((current + delta).toFixed(3)))
      const args = [...action.args]; args[argumentIndex] = String(value)
      edits.push({ from: action.from, to: action.to, insert: `${action.method}(${args.join(',')})` })
    }
    if (!edits.length) { message.info('所选动作没有可调整的时长参数'); return }
    applyEdits(edits)
  }

  // 连招插入前可修改每处时长及重复次数，展开后的结果仍是普通 TXT 指令。
  function openSnippet(item) {
    snippetDraft.value = { ...item }; snippetRepeat.value = 1
    snippetTarget.value = insertionMode.value === 'text' ? 'text' : item.character && item.character !== segment.value?.character ? 'new' : 'segment'
    snippetOpen.value = true
  }
  function setTiming(timing, value) { const source = snippetDraft.value.content; snippetDraft.value.content = source.slice(0, timing.from) + String(value ?? 0) + source.slice(timing.to) }
  function submitSnippet() { if (snippetDiagnostics.value.length) return; insert(snippetText.value, snippetTarget.value); snippetOpen.value = false }
  async function refreshSnippets() {
    snippetError.value = ''
    try { const items = unwrap(await api.getTxtSnippets()); if (!disposed.value) snippets.value = items }
    catch (error) { if (!disposed.value) snippetError.value = explain(error) }
  }
  function favoriteSelection() {
    if (!segment.value?.valid) return
    const indexes = checkedActions.value.length ? [...checkedActions.value].filter(index => segment.value.actions[index]).sort((a, b) => a - b) : segment.value.actions.map((_, index) => index)
    if (indexes.some((value, index) => index && value !== indexes[index - 1] + 1)) { message.warning('请选择连续动作收藏'); return }
    if (!indexes.length) return
    favoriteDraft.value = { name: '', character: segment.value.character, description: '', content: indexes.map((index) => segment.value.actions[index].text).join(',') }; favoriteOpen.value = true
  }
  function editFavorite(item) { favoriteDraft.value = { ...item }; favoriteOpen.value = true }
  async function saveFavorite() {
    if (favoriteBusy.value) return
    favoriteBusy.value = true
    try {
      const item = favoriteDraft.value
      const result = unwrap(await (item.id ? api.updateTxtSnippet(item.id, item) : api.createTxtSnippet(item)))
      snippets.value = result; favoriteOpen.value = false; message.success('连招已保存到 ABGI 主机')
    } catch (error) { message.error(explain(error)) }
    finally { favoriteBusy.value = false }
  }
  async function deleteFavorite(item) {
    if (!await confirm('删除主机收藏', `所有访问此 ABGI 的浏览器都将移除「${item.name}」。`)) return
    try { snippets.value = unwrap(await api.deleteTxtSnippet(item.id, item.version)) }
    catch (error) { message.error(explain(error)) }
  }

  // 校验响应与输入快照绑定，旧请求不能把新正文标错；销毁时取消定时写入。
  watch(content, () => {
    remoteDiagnostics.value = []; clearTimeout(validationTimer); clearTimeout(draftTimer)
    const request = ++validationRequest, snapshot = content.value
    draftTimer = setTimeout(persistDraft, 350)
    validationTimer = setTimeout(async () => {
      if (!catalogReady.value) return
      try { const result = unwrap(await api.validateTxtStrategy(snapshot)); if (!disposed.value && request === validationRequest) { remoteDiagnostics.value = result; remoteError.value = '' } }
      catch (error) { if (!disposed.value && request === validationRequest) remoteError.value = explain(error) }
    }, 500)
  })
  watch(() => segment.value?.rounds, (rounds) => { roundInput.value = rounds || '' }, { immediate: true })
  function beforeUnload(event) { if (dirty.value) { persistDraft(); event.preventDefault(); event.returnValue = '' } }
  onBeforeRouteLeave(async () => { if (busy.value) return false; return await guard() })
  async function loadCatalog() {
    catalogError.value = ''
    try { const value = unwrap(await api.getTxtStrategyCatalog()); if (disposed.value) return; catalog.value = value; catalogReady.value = true; newCharacter.value = value.characters[0]?.name || '' }
    catch (error) { if (!disposed.value) catalogError.value = explain(error) }
  }
  onMounted(async () => {
    try {
      const drafts = []
      for (let index = 0; index < localStorage.length; index++) {
        const key = localStorage.key(index)
        if (!key?.startsWith(draftPrefix)) continue
        try { const stored = JSON.parse(localStorage.getItem(key) || 'null'); if (typeof stored?.content === 'string' && stored.content !== stored.savedContent) drafts.push({ ...stored, _key: key }) } catch { /* 单份损坏草稿不影响其余草稿恢复。 */ }
      }
      recoverableDraft.value = drafts.find(item => item._key === draftKey) || drafts.sort((a, b) => b.at - a.at)[0] || null
    } catch { /* 浏览器禁用存储时继续允许手动编辑。 */ }
    window.addEventListener('beforeunload', beforeUnload)
    await Promise.allSettled([loadCatalog(), loadFiles(), refreshSnippets()])
  })
  onBeforeUnmount(() => { persistDraft(); disposed.value = true; validationRequest++; openRequest++; clearTimeout(validationTimer); clearTimeout(draftTimer); window.removeEventListener('beforeunload', beforeUnload) })

  return { code, fileInput, content, path, owned, version, catalog, catalogReady, loading, busy, files, directories, listError, catalogError, snippetError, saveError, remoteError, recoverableDraft, fileSearch, librarySearch, libraryTab, mobileView, insertionMode, activeIndex, selectedAction, checkedActions, newCharacter, previewRound, roundInput, saveOpen, saveName, saveDirectory, saveMode, snippetOpen, snippetDraft, snippetRepeat, snippetTarget, favoriteOpen, favoriteDraft, favoriteBusy, parsed, segment, dirty, diagnostics, errors, warnings, visibleFiles, characterOptions, libraryItems, preview, snippetText, snippetDiagnostics, snippetTimings, newDocument, loadFiles, openFile, importFile, recoverDraft, discardDraft, loadExternalContent, prepareSave, submitSave, cancelPendingSave, download, copy, selectSegment, selectAction, onSelection, appendSegment, remove, move, duplicate, updateRounds, addAction, updateAction, jumpTo, fixComment, fixDiagnostic, batchDuplicate, batchDelete, batchAdjustDuration, openSnippet, setTiming, submitSnippet, refreshSnippets, favoriteSelection, editFavorite, saveFavorite, deleteFavorite, loadCatalog }
}
