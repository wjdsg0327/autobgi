<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import MoongazerIcon from './MoongazerIcon.vue'
import GoalEditor from './GoalEditor.vue'
import DoneGoals from './DoneGoals.vue'
import { customGoalText, isCustomGoal, parseCustomGoals, replaceCustomGoal } from './customGoal'
import { getData, preference, savePreference, savePlanner } from './client'
import { groupAccounts, latestKept } from './upstream/domain/accounts'
import { importPlan, matchGoals, planFileText, readPlanText } from './upstream/domain/planFile'
import { moveShownGoal, moveGoals, removeDone, removeGoals, setGoalsOff } from './upstream/domain/planEdits'
import { wielderKey } from './upstream/domain/builds'
import { unknownSlot } from './upstream/domain/customCharacter'
import { isConvertCost } from './upstream/domain/convert'
import { WEAPON_TYPES, WEAPON_TYPE_ICONS } from './upstream/domain/elements'
import { characterData, lookup, materialData, materialTypeName, weaponData } from './upstream/domain/names'
import { characterFrom, goalName, isWeaponGoal, materialTotals, orderGroups, planCards, splitMora, summaryGroup, weaponPlanned, withClaims, MORA_EXP_GROUP, SPECIALTY_GROUP, WEEKLY_BOSS_GROUP, WORLD_BOSS_GROUP } from './upstream/domain/plan'
import { characterTarget, weaponTarget } from './upstream/domain/planDefaults'
import { characterCaps, defaultOrder, domainDay, expUnit, isExp, plannableKeys, plannerBag, START, TALENTS, weaponCaps } from './upstream/domain/planner'
import { parsePlan } from './upstream/domain/savedPlan'
import { farmToday, upgradeRows } from './upstream/domain/today'
import { estimateResin, resinBreakdown, resinDays, resinEstimateLabel, resinHowLines, resinSourceIcon, resinStock, resinTerms, sourceGroup, RESIN_OPTIONS, RESIN_OPTION_NAMES } from './upstream/domain/resinEstimate'
import { text } from './upstream/i18n'
import { planner as labels } from './upstream/i18n/zh/planner'
import { formatAmount, formatDateTime, formatMonthDay, formatNumber, formatTime } from './upstream/lib/format'
import { useListGlide } from './upstream/lib/useListGlide'

// 客户端按目标顺序分配同一批材料，再应用合成或允许的转换；快照切换后重新计算。
const props = defineProps({ data: Object, uid: [Number, String], account: Object, path: String, snapshot: Object, preselect: [String, Object], locateGoal: String })
const emit = defineEmits(['saved', 'handled'])
// 本地保存结果立即接管，避免保存后的刷新间隙覆盖连续操作。
const savedPlan = shallowRef(null)
watch(() => props.data, () => { savedPlan.value = null })
// 树脂设置和历史键名均由公共模型解析，页面只保留最近一次保存结果。
const plan = computed(() => savedPlan.value ?? parsePlan(props.data))
const cards = computed(() => props.account ? planCards(plan.value, props.account, plannerBag(props.account.materials)) : [])
const todo = computed(() => cards.value.filter(card => !card.done))
const done = computed(() => cards.value.filter(card => card.done))
const donePanel = ref(null)
const totals = computed(() => materialTotals(cards.value))
const totalRows = computed(() => [...totals.value.values()].map(lineView))
const readyRows = computed(() => upgradeRows(cards.value))
const onlyMissing = ref(true)
const showSettings = ref(false)
const pickerOpen = ref(false)
const pickerKind = ref('character')
const pickerQuery = ref('')
const pickerElement = ref('')
const pickerRarity = ref('')
const pickerWeaponType = ref('')
const pickerBoost = ref(false)
const pickerUnmaxed = ref(false)
const pickerEquipped = ref(false)
const pickerWithWeapon = ref(true)
const pickerSaving = ref(false)
const pickerError = ref('')
const planError = ref('')
const deleteConfirmId = ref('')
const editingGoalId = ref('')
const replacing = ref(null)
// 剪贴板授权可能跨越账号切换，过期结果直接丢弃。
const copiedId = ref('')
const pasteOpen = ref(false)
const pasteText = ref('')
const pasteInput = ref(null)
const reading = ref(false)
let clipboardSession = 0
let copyTimer
// 新增目标仅保存在弹窗草稿中，取消无需写入数据库。
const addingGoals = shallowRef([])
const compact = ref(preference('planner.compact') === 'true')
watch(compact, value => savePreference('planner.compact', String(value)))
const selecting = ref(false)
const selectedIds = ref(new Set())
const batchAdding = ref(false)
const pickedOptions = ref(new Map())
const fileInput = ref(null)
const importFile = shallowRef(null)
const importOverwrite = ref(false)
const importSettings = ref(false)
const importCounts = computed(() => {
  const matches = importFile.value && props.account ? matchGoals(plan.value, props.account, importFile.value.goals) : []
  const known = matches.filter(m => m.planned !== undefined).length
  return { known, added: matches.length - known }
})
const draggingGoal = ref(-1)
const flashId = ref('')
// 数据和背包可能晚于定位请求到达，保留待定位目标直到节点真实存在。
const pendingLocateId = ref('')
const pickerInput = ref(null)
let pickerRequest
let handledPreselect
const now = ref(Date.now())
// 同一份估算供应总计与分组，单卡独立取整，当前树脂库存只从总天数扣除一次。
const terms = computed(() => props.account ? resinTerms(props.account, plan.value, props.snapshot?.takenAt ?? now.value, now.value) : {})
const estimate = computed(() => estimateResin(totals.value.values(), terms.value))
const totalDays = computed(() => resinDays(estimate.value, now.value, props.account ? resinStock(props.account, now.value) : 0))
const estimateHow = computed(() => props.account ? resinHowLines(props.account, plan.value) : [])
const cardEstimates = computed(() => new Map(cards.value.map(card => [card.goal.id, estimateResin(card.lines, terms.value)])))
const summaryPanel = useListGlide(() => [shownRows.value, farm.value, readyRows.value, estimate.value], { disabled: () => draggingGoal.value >= 0 })
let timer
onMounted(() => { timer = setInterval(() => { now.value = Date.now() }, 60_000) })
onBeforeUnmount(() => { pendingLocateId.value = ''; clearInterval(timer); clearTimeout(copyTimer); clipboardSession++; pickerRequest?.abort() })
// 切换账号或数据源时取消旧保存，避免把角色写入另一个规划。
watch([() => props.uid, () => props.path], () => {
  pickerRequest?.abort()
  pickerSaving.value = false
  clipboardSession++
  reading.value = false
  copiedId.value = ''
  pasteOpen.value = false
  pasteText.value = ''
  replacing.value = null
  pickerOpen.value = false
  pickerError.value = ''
  planError.value = ''
  deleteConfirmId.value = ''
  editingGoalId.value = ''
  savedPlan.value = null
  addingGoals.value = []
  selectedIds.value = new Set()
  selecting.value = false
  pickedOptions.value = new Map()
  importFile.value = null
  handledPreselect = undefined
  batchAdding.value = false
  flashId.value = ''
  pendingLocateId.value = props.locateGoal || ''
})
// 今日材料与周几的高亮均按游戏日重置；米粒状图标下只显示需求或缺口。
const day = computed(() => domainDay(now.value))
const farm = computed(() => farmToday(totals.value, day.value).map(lineView))
const shownRows = computed(() => totalRows.value.filter(row => !onlyMissing.value || row.need > row.have || row.converted > 0 || unknownSlot(row.key) || isConvertCost(row.key)))
// 汇总按材料来源分组；保留已保存分组次序，并让每个标题引用整体估算中的来源行。
const summaryGroups = computed(() => {
  const groups = new Map()
  for (const row of shownRows.value) {
    const id = summaryGroup(row.key)
    if (!groups.has(id)) groups.set(id, [])
    groups.get(id).push(row)
  }
  const names = { [MORA_EXP_GROUP]: labels.moraExp, [SPECIALTY_GROUP]: labels.specialties, [WORLD_BOSS_GROUP]: labels.worldBoss, [WEEKLY_BOSS_GROUP]: labels.weeklyBoss }
  return orderGroups([...groups.keys()], plan.value.summaryOrder).map(id => {
    const rows = estimate.value.rows.filter(row => sourceGroup(row.source) === id)
    return { id, name: names[id] ?? (materialTypeName(id) || '其他材料'), lines: groups.get(id), estimate: {
      rows, resin: rows.reduce((sum, row) => sum + row.resin, 0), weeks: id === WEEKLY_BOSS_GROUP ? estimate.value.weeks : 0,
    } }
  })
})
// 只有选中账号的背包已就绪才展示计算时间，摘要快照也可以浏览保存的目标名称。
const subtitle = computed(() => props.account && props.snapshot && labels.subtitle(props.snapshot.live ? labels.live : formatDateTime(props.snapshot.takenAt), plan.value.goals.length, plan.value.goals.filter(g => g.off).length))
const editingCard = computed(() => addingGoals.value.length && props.account
  ? planCards({ ...plan.value, goals: [addingGoals.value[0]] }, props.account, plannerBag(props.account.materials))[0]
  : editingGoalId.value ? cards.value.find(card => card.goal.id === editingGoalId.value) : undefined)

// 经验折算成最高档经验书或矿，需求向上取整、可用数量向下取整，与客户端相同。
function lineView(line) {
  const unit = expUnit(line.key)
  const item = materialData(unit?.item ?? line.key)
  const unknown = unknownSlot(line.key)
  const displayName = unknown
    ? labels.unknownSlot((unknown.of === 'weapon' ? labels.weaponSlots : labels.slots)[unknown.slot])
    : item.name
  const size = unit?.exp || 1
  return {
    ...line, name: displayName, icon: item.icon,
    goals: (line.goals || []).map(goal => typeof goal === 'string' ? goal : goalName(goal)),
    quality: item.rarity, caption: line.need > line.have ? '缺' + formatAmount(Math.ceil((line.need - line.have) / size), 'up') : formatAmount(Math.ceil(line.need / size), 'up'),
    wanted: formatNumber(Math.ceil(line.need / size)), owned: formatNumber(Math.floor(line.have / size)),
    missing: formatNumber(Math.ceil(Math.max(0, line.need - line.have) / size)),
  }
}

// 摩拉按实际用途分到突破和天赋，合成消耗与对应的材料行一起归属。
function materialGroups(card) {
  const mora = splitMora(card)
  const rest = card.lines.filter(line => line.key !== 'Mora')
  return [
    { label: labels.rows?.ascension || '突破', lines: [...rest.filter(line => card.stageKeys.has(line.key) || isExp(line.key)), ...(mora.ascension ? [mora.ascension] : [])] },
    { label: labels.rows?.talents || '天赋', lines: [...rest.filter(line => !card.stageKeys.has(line.key) && !isExp(line.key)), ...(mora.talents ? [mora.talents] : [])] },
  ].filter(group => group.lines.length)
}

// 自定义目标保留玩家填写的名称，普通目标使用同版本图鉴图标。
function goalIcon(goal) {
  if (goal.kind === 'character' || goal.kind === 'weapon') {
    return lookup(goal.kind === 'character' ? 'characters' : 'weapons', goal.key).icon
  }
  // 自定义目标沿用望月客户端 Unknown 目标的游戏问号图标。
  return 'UI_ItemIcon_None'
}
function stageText(card) {
  const from = card.from.stage
  const to = isWeaponGoal(card.goal) ? card.goal.to : card.goal.to.stage
  return 'Lv.' + from.level + '（突破 ' + from.phase + '） → Lv.' + to.level + '（突破 ' + to.phase + '）'
}
// 紧凑卡片保留拥有、停用和材料状态，材料齐备时不显示“缺零种”。
function statusText(card) {
  if (card.off) return labels.status.off
  if (card.done) return labels.status.done
  if (labels.tags[card.standing]) return labels.tags[card.standing]
  const missing = card.lines.filter(line => line.need > line.have).length
  return missing ? labels.status.short(missing) : labels.status.complete
}

// 列出客户端筛出的下一步培养动作；突破同时给出等级上限，避免和直接升级混淆。
function actionText(target) {
  if (target.kind === 'talent') return labels.talentTitle(labels.talents[target.talent], target.from, target.to)
  const stage = value => value.level + '/' + value.cap
  return (target.kind === 'ascend' ? '突破 ' : '升级 ') + stage(target.from) + ' → ' + stage(target.to)
}
const recipeText = ([key, count]) => materialData(key).name + ' × ' + formatNumber(count)

// 添加角色和武器沿用望月客户端的排序、筛选和已规划排除规则。
const elementNames = { pyro: '火', hydro: '水', anemo: '风', electro: '雷', dendro: '草', cryo: '冰', geo: '岩' }
const characterOptions = computed(() => {
  if (!props.account) return []
  const planned = new Set(plan.value.goals.filter(goal => goal.kind === 'character').map(goal => goal.key))
  const query = pickerQuery.value.trim().toLowerCase()
  return plannableKeys('character')
    .map(key => {
      const data = characterData(key)
      const [from, standing] = characterFrom(props.account, key)
      return {
        key,
        name: data.name || key,
        icon: data.icon,
        rarity: data.rarity || 0,
        element: data.element || '',
        level: from.stage.level,
        standing,
        // 其他元素沿用当前旅行者等级，排序时仍与当前旅行者一起置顶。
        owned: standing !== 'unowned',
        // 等级上限跟随当前资料，允许 90 级以上新版本角色继续进入规划。
        maxed: standing !== 'unowned' && from.stage.level >= (characterCaps().at(-1) || 100),
        weapon: data.weapon || '',
      }
    })
    .filter(option => !planned.has(option.key))
    .filter(option => !query || option.name.toLowerCase().includes(query) || option.key.toLowerCase().includes(query))
    .filter(option => !pickerElement.value || option.element === pickerElement.value)
    .filter(option => !pickerRarity.value || String(option.rarity) === pickerRarity.value)
    .filter(option => !pickerWeaponType.value || option.weapon === pickerWeaponType.value)
    .filter(option => !pickerUnmaxed.value || !option.maxed)
    .sort((left, right) => Number(right.owned) - Number(left.owned) || right.level - left.level || right.rarity - left.rarity || left.name.localeCompare(right.name, 'zh'))
})
const allWeaponOptions = computed(() => {
  if (!props.account) return []
  const plannable = new Set(plannableKeys('weapon'))
  const options = []
  // 有拥有记录的武器逐件列出，使用装备者和副本序号兼容无 guid 的导出文件。
  for (const [index, own] of (props.account.weapons || []).entries()) {
    if (!plannable.has(own.key)) continue
    const data = weaponData(own.key)
    const copy = [...(props.account.weapons || []).slice(0, index)].filter(item => item.key === own.key && item.location === own.location).length
    const pick = { key: own.key, guid: own.guid, wielder: own.location, copy }
    const holder = own.location ? lookup('characters', own.location).name : '未装备'
    const planned = weaponPlanned(plan.value, props.account, pick)
    options.push({
      id: own.guid ? `guid-${own.guid}` : `own-${index}`, key: own.key, name: data.name || own.key, icon: data.icon, rarity: data.rarity || 0,
      weapon: data.type || '', level: own.level || 1, ascension: own.ascension || 0, owned: true, planned, wielder: own.location || '', guid: own.guid,
      copy, refinement: own.refinement || 1, holder,
      maxed: own.level >= (weaponCaps(data.rarity || 5).at(-1) || 100),
    })
  }
  const ownedKeys = new Set((props.account.weapons || []).map(item => item.key))
  for (const key of plannable) {
    if (ownedKeys.has(key)) continue
    const data = weaponData(key)
    options.push({ id: key, key, name: data.name || key, icon: data.icon, rarity: data.rarity || 0, weapon: data.type || '', level: 1, owned: false, planned: weaponPlanned(plan.value, props.account, { key }), holder: '未拥有' })
  }
  return options
})
const weaponOptions = computed(() => allWeaponOptions.value
    .filter(option => !option.planned)
    .filter(option => !pickerQuery.value.trim() || (option.name + ' ' + option.key).toLowerCase().includes(pickerQuery.value.trim().toLowerCase()))
    .filter(option => !pickerRarity.value || String(option.rarity) === pickerRarity.value)
    .filter(option => !pickerWeaponType.value || option.weapon === pickerWeaponType.value)
    .filter(option => !pickerUnmaxed.value || !option.maxed)
    .filter(option => !pickerEquipped.value || Boolean(option.wielder))
    .sort((left, right) => left.owned !== right.owned ? Number(right.owned) - Number(left.owned) : left.owned ? right.level - left.level || right.rarity - left.rarity || left.name.localeCompare(right.name, 'zh') : right.rarity - left.rarity || left.name.localeCompare(right.name, 'zh'))
)

// 构造与客户端一致的规划文档，只增加新目标并保留当前设定。
function plannerDocument(goals) {
  const next = { version: 1, goals, focus: plan.value.focus, defaults: plan.value.defaults }
  if (plan.value.summaryOrder) next.summaryOrder = plan.value.summaryOrder
  if (plan.value.convert) next.convert = plan.value.convert
  next.resinSkips = plan.value.resinSkips
  return next
}

// 树脂设置与目标共用带取消保护的保存请求，读取与文件交换统一使用公共模型。
async function setResinCount(option, on) {
  const resinSkips = RESIN_OPTIONS.filter(key => key === option ? !on : plan.value.resinSkips?.includes(key))
  const next = { ...plannerDocument(plan.value.goals), resinSkips }
  await savePlanGoals(next.goals, labels.saveFailed, next)
}

// 分项说明可通过悬浮、键盘聚焦和点击展开，统一使用相同的自然恢复速度。
function estimateText(value) {
  return resinEstimateLabel(value, now.value)
}

// 优先使用浏览器原生 UUID，离线或旧浏览器使用带时间的本地备用编号。
function goalId() {
  return globalThis.crypto?.randomUUID?.() || `abgi-${Date.now()}-${Math.random().toString(36).slice(2)}`
}

// 打开角色或武器筛选弹窗时重置上一次搜索并把焦点放到搜索框。
function openPicker(kind = 'character', draft = null) {
  replacing.value = draft
  if (draft) batchAdding.value = false
  pickerKind.value = kind
  pickerQuery.value = ''
  pickerElement.value = ''
  pickerRarity.value = ''
  pickerWeaponType.value = ''
  pickerBoost.value = false
  pickerUnmaxed.value = false
  pickerEquipped.value = false
  pickerWithWeapon.value = true
  pickerError.value = ''
  planError.value = ''
  pickedOptions.value = new Map()
  pickerOpen.value = true
  nextTick(() => pickerInput.value?.focus())
}

// 保存进行中禁止关闭，其他情况下清理弹窗错误并退出。
function closePicker() {
  if (pickerSaving.value) return
  replacing.value = null
  pickerOpen.value = false
  pickerError.value = ''
}

// 角色先生成独立草稿，装备武器由最终确认时的复选框决定。
function characterGoals(option) {
  if (pickerSaving.value || !props.account || !props.uid || !props.path) return
  const [from] = characterFrom(props.account, option.key)
  const goal = {
    id: goalId(),
    kind: 'character',
    key: option.key,
    to: characterTarget(plan.value.defaults, from, defaultOrder(option.key), characterCaps()),
  }
  // 望月默认把角色当前装备、尚未规划的武器一并加入，旅行者共用装备栏。
  const ownWeapon = allWeaponOptions.value.find(option => option.owned && option.wielder === wielderKey(goal.key) && !option.planned)
  const added = [goal, ...(ownWeapon ? [weaponGoal(ownWeapon, false)] : [])]
  return added
}

// 武器目标保留实际 guid、装备者和副本序号，使无 guid 的导出数据也能被望月正确识别。
function weaponGoal(option, boost = pickerBoost.value) {
  const data = weaponData(option.key)
  const from = { level: option.level || START.stage.level, phase: option.ascension ?? START.stage.phase }
  return {
    id: goalId(), kind: 'weapon', key: option.key,
    to: weaponTarget(plan.value.defaults, from, weaponCaps(data.rarity || 5)),
    ...(option.guid ? { guid: option.guid } : {}),
    ...(option.wielder !== undefined ? { wielder: option.wielder } : {}),
    ...(option.copy !== undefined ? { copy: option.copy } : {}),
    ...(boost ? { expBoost: true } : {}),
  }
}

// 选择目标仅打开草稿编辑器，主卡片区仍使用已保存规划。
function addGoals(added) {
  closePicker()
  addingGoals.value = added
  editingGoalId.value = ''
}

// 自定义目标从初始阶段套用当前账号的默认培养设置。
function addCustom() {
  const base = { id: goalId(), name: labels.customName[pickerKind.value], rarity: 5, slots: {} }
  const goal = pickerKind.value === 'weapon'
    ? { ...base, kind: 'customWeapon', type: 'sword', to: weaponTarget(plan.value.defaults, START.stage, weaponCaps(5)) }
    : { ...base, kind: 'custom', to: characterTarget(plan.value.defaults, START, [...TALENTS], characterCaps()) }
  return addGoals([goal])
}

// 替换时只更新原位置，关闭选择器则返回原编辑草稿。
async function addOption(option) {
  if (!replacing.value && batchAdding.value) {
    const key = option.id || option.key
    const picked = new Map(pickedOptions.value)
    if (picked.has(key)) picked.delete(key)
    else picked.set(key, option)
    pickedOptions.value = picked
    return
  }
  if (!replacing.value) return addGoals(pickerKind.value === 'weapon' ? [weaponGoal(option)] : characterGoals(option))
  const goal = replaceCustomGoal(props.account, replacing.value, option)
  const goals = plan.value.goals.map(item => item.id === goal.id ? goal : item)
  if (await savePlanGoals(goals, '替换规划目标失败')) {
    editingGoalId.value = ''
    closePicker()
  }
}

// 只使用系统剪贴板，成功提示随卡片短暂显示。
async function copyGoal(goal) {
  const session = clipboardSession
  planError.value = ''
  try {
    await navigator.clipboard.writeText(customGoalText(goal))
    if (session !== clipboardSession) return
    copiedId.value = goal.id
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => { copiedId.value = '' }, 1600)
  } catch {
    if (session === clipboardSession) planError.value = '无法写入剪贴板，请使用 HTTPS 或 localhost 并允许剪贴板权限。'
  }
}

// 手动输入与直接读取共用整批校验和保存逻辑。
function closePaste() {
  if (pickerSaving.value) return
  pasteOpen.value = false
  pasteText.value = ''
  planError.value = ''
}
async function importGoals(source) {
  const standard = readPlanText(source)
  if (typeof standard !== 'string') {
    importFile.value = standard
    importOverwrite.value = false
    importSettings.value = false
    pasteOpen.value = false
    return
  }
  // 非标准文本仍兼容旧自定义目标；标准文件错误直接显示明确原因。
  if (standard !== 'notPlan') { planError.value = labels.file.problems[standard]; return }
  let added
  try {
    added = parseCustomGoals(source).map(goal => ({ ...goal, id: goalId() }))
  } catch (error) {
    planError.value = error.message
    return
  }
  if (await savePlanGoals([...plan.value.goals, ...added], '导入规划失败')) closePaste()
}

// 无权限时允许用户在文本框内使用浏览器原生粘贴。
async function pasteGoals() {
  const session = clipboardSession
  planError.value = ''
  reading.value = true
  let source
  try {
    source = await navigator.clipboard.readText()
  } catch {
    if (session !== clipboardSession) return
    pasteOpen.value = true
    nextTick(() => pasteInput.value?.focus())
    return
  } finally {
    if (session === clipboardSession) reading.value = false
  }
  if (session === clipboardSession) await importGoals(source)
}

// 规划卡片的停用和删除与添加共用同一个原子保存请求，切换账号时不会落到旧数据库。
async function savePlanGoals(goals, message, document = plannerDocument(goals)) {
  if (pickerSaving.value || !props.account || !props.uid || !props.path) return false
  pickerSaving.value = true
  pickerError.value = ''
  planError.value = ''
  pickerRequest?.abort()
  const request = new AbortController()
  pickerRequest = request
  try {
    await savePlanner(Number(props.uid), props.path, { ...document, version: 1 }, { signal: request.signal })
    if (request.signal.aborted) return false
    savedPlan.value = document
    emit('saved')
    return true
  } catch (error) {
    const target = pickerOpen.value ? pickerError : planError
    if (!request.signal.aborted) target.value = error?.error || error?.message || message
    return false
  } finally {
    if (pickerRequest === request) pickerRequest = null
    if (!request.signal.aborted) pickerSaving.value = false
  }
}

// 编辑器完成后替换目标对象，保留旅行者和武器实例的全部识别字段。
async function saveEditedGoal(goal) {
  // 历史卡片可能带临时认领信息；编辑旧目标时保持原有实例标识。
  const original = plan.value.goals.find(item => item.id === goal.id)
  if (original?.kind === 'weapon') goal = { ...goal, guid: original.guid, wielder: original.wielder, copy: original.copy }
  const added = addingGoals.value.length ? [goal, ...(pickerWithWeapon.value ? addingGoals.value.slice(1) : [])] : []
  const goals = added.length ? [...plan.value.goals, ...added] : plan.value.goals.map(item => item.id === goal.id ? goal : item)
  if (await savePlanGoals(goals, '保存规划目标失败')) {
    editingGoalId.value = ''
    addingGoals.value = []
  }
}

// 关闭和取消统一丢弃草稿，不产生撤回保存请求。
function closeEditor() {
  if (pickerSaving.value) return
  editingGoalId.value = ''
  addingGoals.value = []
}

function editGoal(goal) {
  addingGoals.value = []
  planError.value = ''
  editingGoalId.value = goal.id
}

// 停用只保留 off 标记，重新启用时删除该标记以符合望月 settings 文档格式。
function toggleGoal(goal) {
  const goals = plan.value.goals.map(item => item.id === goal.id ? { ...item, off: goal.off ? undefined : true } : item)
  savePlanGoals(goals, '保存规划状态失败')
}

// 删除先显示卡片内确认项，避免误触后无法恢复目标。
function askDeleteGoal(goal) {
  if (pickerSaving.value) return
  deleteConfirmId.value = deleteConfirmId.value === goal.id ? '' : goal.id
}

function deleteGoal(goal) {
  if (deleteConfirmId.value !== goal.id) return
  savePlanGoals(plan.value.goals.filter(item => item.id !== goal.id), '删除规划目标失败')
  deleteConfirmId.value = ''
}

// 批量添加沿用默认培养值，并按实例去重随同装备的武器。
async function addPicked() {
  const added = []
  for (const option of pickedOptions.value.values()) {
    const goals = pickerKind.value === 'weapon' ? [weaponGoal(option)] : characterGoals(option)
    for (const goal of (pickerWithWeapon.value ? goals : goals.slice(0, 1))) {
      const duplicate = goal.kind === 'weapon' && added.some(g => g.kind === 'weapon' && g.key === goal.key && g.guid === goal.guid && g.wielder === goal.wielder && g.copy === goal.copy)
      if (!duplicate) added.push(goal)
    }
  }
  if (added.length && await savePlanGoals([...plan.value.goals, ...added], '批量添加失败')) closePicker()
}

// 选择集合采用替换更新，列表刷新后剔除已删除的编号。
function selectGoal(id) {
  const ids = new Set(selectedIds.value)
  if (ids.has(id)) ids.delete(id)
  else ids.add(id)
  selectedIds.value = ids
}
watch(() => plan.value.goals, goals => {
  selectedIds.value = new Set([...selectedIds.value].filter(id => goals.some(goal => goal.id === id)))
})
async function batchEdit(action) {
  if (!selectedIds.value.size || pickerSaving.value) return
  if (action === 'remove' && !window.confirm(labels.select.removeTitle(selectedIds.value.size) + '\n' + labels.select.removeBody)) return
  const next = action === 'remove' ? removeGoals(plan.value, selectedIds.value)
    : ['first', 'last'].includes(action) ? moveGoals(plan.value, selectedIds.value, action)
      : setGoalsOff(plan.value, selectedIds.value, action === 'off')
  if (await savePlanGoals(next.goals, '批量操作失败', next)) selectedIds.value = new Set()
}

// 拖拽柄和方向键共用顺序更新，选择模式下由复选框替代。
function reorder(from, to) {
  draggingGoal.value = -1
  const next = moveShownGoal(plan.value, todo.value.map(card => card.goal.id), from, to)
  if (next !== plan.value) savePlanGoals(next.goals, '调整顺序失败', next)
}

// 使用确认时的编号集合与最新卡片交集，快照变化后不误删重新变为未完成的目标。
function removeCompleted(asked) {
  const next = removeDone(plan.value, cards.value, asked)
  if (next.goals.length !== plan.value.goals.length) savePlanGoals(next.goals, '移除已完成目标失败', next)
}

// 浏览器文件读取带会话保护，账号切换后忽略尚未完成的读取。
async function readFile(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  const session = clipboardSession
  try {
    const source = await file.text()
    if (session !== clipboardSession) return
    const parsed = readPlanText(source)
    if (typeof parsed === 'string') { planError.value = labels.file.problems[parsed]; return }
    importFile.value = parsed
    importOverwrite.value = false
    importSettings.value = false
  } catch { if (session === clipboardSession) planError.value = labels.file.importFailed }
}
function exportFile() {
  try {
    // 标准接口直接生成完整文件，避免页面二次改写设置或遮蔽浏览器 document。
    const url = URL.createObjectURL(new Blob([planFileText(plan.value, props.account)], { type: 'application/json' }))
    const anchor = document.createElement('a')
    anchor.href = url
    anchor.download = `moongazer-plan-${props.uid}.json`
    anchor.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  } catch { planError.value = labels.file.exportFailed }
}
async function confirmImport() {
  const next = importPlan(plan.value, props.account, importFile.value, { overwrite: importOverwrite.value, settings: importSettings.value })
  if (await savePlanGoals(next.goals, labels.file.importFailed, next)) importFile.value = null
}

// Task H 可通过预选角色键或公开方法进入草稿；已有目标只滚动定位。
async function locate(id) {
  pendingLocateId.value = id
  if (!id || props.data == null || !cards.value.some(card => card.goal.id === id)) return
  // 先展开已完成分栏，再等待 Vue 把目标节点显示出来后滚动。
  if (done.value.some(card => card.goal.id === id)) donePanel.value?.expand()
  await nextTick()
  if (done.value.some(card => card.goal.id === id)) { donePanel.value?.expand(); await nextTick() }
  // 等待期间可能切换账号或收到新请求，旧定位不得清空新参数。
  if (pendingLocateId.value !== id) return
  const node = document.getElementById(`plan-goal-${id}`)
  if (!node) return
  flashId.value = id
  node.scrollIntoView({ behavior: 'smooth', block: 'center' })
  node.focus({ preventScroll: true })
  pendingLocateId.value = ''
  if (props.locateGoal === id) emit('handled', id)
}
function preselectGoal(value) {
  if (!props.account || pickerSaving.value || !value) return
  const key = typeof value === 'string' ? value : value.key
  const kind = typeof value === 'string' ? 'character' : value.kind || 'character'
  const existing = plan.value.goals.find(goal => goal.kind === kind && goal.key === key)
  if (existing) { locate(existing.id); emit('handled', value); return }
  const option = kind === 'weapon' ? allWeaponOptions.value.find(item => item.key === key && !item.planned)
    : plannableKeys('character').includes(key) ? { key } : undefined
  if (!option) return
  pickerWithWeapon.value = true
  batchAdding.value = false
  addGoals(kind === 'weapon' ? [weaponGoal(option, false)] : characterGoals(option))
  emit('handled', value)
}
watch([() => props.preselect, () => props.account, () => props.data], () => {
  if (!props.preselect || props.preselect === handledPreselect || !props.account || props.data == null) return
  handledPreselect = props.preselect
  preselectGoal(props.preselect)
}, { immediate: true })
watch(() => props.locateGoal, id => { if (id) locate(id) }, { immediate: true })
// 卡片计算完成后再补定位；成功清空待办，后续数据刷新不重复滚动。
watch([() => props.data, cards], () => {
  if (pendingLocateId.value) locate(pendingLocateId.value)
}, { flush: 'post' })
defineExpose({ preselectGoal, locate, openPicker })

// 负数 ID 是服务端合成的当前快照，同样必须匹配最新有原文的行及内容哈希。
// 从列表重新归属 UID，避免把摘要行或旧原文误判为可持久化的最新背包。
watch([() => props.account, () => props.snapshot, () => props.data, () => props.uid, () => props.path], async (_, __, cleanup) => {
  const request = new AbortController()
  cleanup(() => request.abort())
  if (!props.account || !props.snapshot?.hasRaw || !props.uid || !props.path || props.data == null) return
  const candidate = withClaims(plan.value, props.account)
  if (candidate === plan.value) return
  const shown = props.snapshot
  const base = plan.value
  try {
    const rows = await getData('snapshots', {}, request.signal)
    if (request.signal.aborted || !Array.isArray(rows) || pickerSaving.value || plan.value !== base) return
    const group = groupAccounts(rows, []).find(group => String(group.uid) === String(props.uid))
    const newest = group && latestKept(group)
    if (!newest || newest.id !== shown.id || newest.contentHash !== shown.contentHash || newest.takenAt !== shown.takenAt) return
    await savePlanGoals(candidate.goals, '保存武器绑定失败', candidate)
  } catch { /* 列表暂时不可用时保留临时显示，下次快照刷新再尝试绑定。 */ }
}, { immediate: true })
</script>

<template>
  <!-- 桌面沿用 304px 辅助栏与右侧目标卡，窄屏优先显示目标。 -->
  <div class="mg-section plan-page">
    <header class="plan-header" :inert="reading"><div><h1>{{ labels.title }}</h1><small v-if="subtitle">{{ subtitle }}</small></div>
      <div v-if="account" class="plan-actions">
        <input ref="fileInput" hidden type="file" accept=".json,application/json" @change="readFile">
        <button class="mg-btn" type="button" :aria-pressed="compact" @click="compact = !compact">{{ compact ? labels.views.cards : labels.views.compact }}</button>
        <button class="mg-btn" type="button" :aria-pressed="selecting" @click="selecting = !selecting; selectedIds = new Set()">{{ labels.select.start }}</button>
        <button class="mg-btn" type="button" :disabled="pickerSaving" @click="fileInput?.click()">{{ labels.file.import }}</button>
        <button class="mg-btn" type="button" @click="exportFile">{{ labels.file.export }}</button>
        <button class="mg-btn" :aria-expanded="showSettings" @click="showSettings = !showSettings"><span aria-hidden="true">⚙</span> {{ labels.settings }}</button>
        <button class="mg-btn" type="button" :disabled="pickerSaving || reading" @click="pasteGoals">{{ reading ? '读取中…' : '粘贴' }}</button>
        <button class="client-goal primary" type="button" :disabled="pickerSaving" @click="openPicker('character')">＋ {{ labels.addCharacter }}</button>
        <button class="client-goal primary" type="button" :disabled="pickerSaving" @click="openPicker('weapon')">＋ {{ labels.addWeapon }}</button>
      </div>
    </header>
    <!-- 吸顶管理栏保留窄屏换行，批量删除需要明确确认。 -->
    <nav v-if="selecting && account" class="plan-selection mg-panel" :aria-label="labels.select.bar">
      <strong role="status">{{ labels.select.count(selectedIds.size) }}</strong>
      <button class="mg-btn" @click="selectedIds = new Set(plan.goals.map(goal => goal.id))">{{ labels.select.all }}</button>
      <button class="mg-btn" @click="selectedIds = new Set()">{{ labels.select.none }}</button>
      <button v-for="action in ['first','last','on','off','remove']" :key="action" class="mg-btn" :disabled="pickerSaving || !selectedIds.size" @click="batchEdit(action)">{{ labels.select[action] }}</button>
      <button class="mg-btn" @click="batchAdding = true; openPicker('character')">批量添加</button>
      <button class="mg-btn" @click="selecting = false; selectedIds = new Set()">{{ labels.select.done }}</button>
    </nav>
    <!-- 标准文件先预览新增、重复和跳过数量，再一次性写入目标与可选设置。 -->
    <div v-if="importFile" class="planner-picker-backdrop" @click.self="!pickerSaving && (importFile = null)">
      <section class="mg-panel paste-panel" role="dialog" aria-modal="true" aria-label="导入规划" @keydown.esc="!pickerSaving && (importFile = null)">
        <h2>{{ labels.file.import }}</h2>
        <p>{{ labels.file.added }}：{{ importCounts.added }} · {{ labels.file.known }}：{{ importCounts.known }} · {{ labels.file.skipped }}：{{ importFile.skipped }}</p>
        <small v-if="importFile.skipped">{{ labels.file.skippedDetail }}</small>
        <label><input v-model="importOverwrite" type="checkbox" :disabled="pickerSaving"> {{ labels.file.overwrite }}</label>
        <label v-if="importFile.settings"><input v-model="importSettings" type="checkbox" :disabled="pickerSaving"> {{ labels.file.withSettings }}</label>
        <p v-if="planError" role="alert">{{ planError }}</p>
        <div class="plan-actions"><button class="mg-btn" :disabled="pickerSaving" @click="importFile = null">取消</button><button class="mg-btn" :disabled="pickerSaving || (!importCounts.added && !(importOverwrite && importCounts.known) && !importSettings)" @click="confirmImport">{{ labels.file.confirm }}</button></div>
      </section>
    </div>
    <!-- 浏览器拒绝读取时，手动粘贴只在本次弹窗中保留。 -->
    <div v-if="pasteOpen" class="planner-picker-backdrop" @click.self="closePaste">
      <section class="mg-panel paste-panel" role="dialog" aria-modal="true" aria-label="粘贴自定义目标" @keydown.esc="closePaste">
        <header class="planner-picker-head"><h2>粘贴自定义目标</h2><button type="button" class="planner-picker-close" :disabled="pickerSaving" @click="closePaste">关闭</button></header>
        <textarea ref="pasteInput" v-model="pasteText" rows="7" aria-label="目标 JSON" placeholder="请粘贴自定义角色或武器的 JSON，支持单个目标或数组。" :disabled="pickerSaving" />
        <p v-if="planError" class="planner-picker-error" role="alert">{{ planError }}</p>
        <button type="button" class="mg-btn" :disabled="pickerSaving || !pasteText.trim()" @click="importGoals(pasteText)">确认导入</button>
      </section>
    </div>
    <!-- 角色选择弹窗把客户端的搜索与筛选带到 ABGI。 -->
    <div v-if="pickerOpen" class="planner-picker-backdrop" role="presentation" @click.self="closePicker">
      <section class="planner-picker mg-panel" role="dialog" aria-modal="true" aria-labelledby="planner-picker-title" @keydown.esc="closePicker">
        <header class="planner-picker-head">
          <h2 id="planner-picker-title">{{ replacing ? labels.replace[pickerKind] : pickerKind === 'weapon' ? labels.addWeapon : labels.addCharacter }}</h2>
          <button type="button" class="planner-picker-close" :disabled="pickerSaving" @click="closePicker">关闭</button>
        </header>
        <div class="planner-picker-filters">
          <input ref="pickerInput" v-model="pickerQuery" type="search" :placeholder="pickerKind === 'weapon' ? '搜索武器' : '搜索角色'" :aria-label="pickerKind === 'weapon' ? '搜索武器' : '搜索角色'">
          <select v-if="pickerKind !== 'weapon'" v-model="pickerElement" aria-label="筛选元素"><option value="">全部元素</option><option v-for="(name, key) in elementNames" :key="key" :value="key">{{ name }}元素</option></select>
          <select v-model="pickerRarity" aria-label="筛选星级"><option value="">全部星级</option><option v-for="rarity in (pickerKind === 'weapon' ? [5,4,3,2,1] : [5,4])" :key="rarity" :value="String(rarity)">{{ rarity }} 星</option></select>
          <!-- 添加角色或武器时，在星级筛选右侧显示自定义入口。 -->
           <button v-if="!replacing && !batchAdding" type="button" class="mg-btn planner-picker-custom" :disabled="pickerSaving" @click="addCustom">＋ {{ labels.addCustom[pickerKind] }}</button>
           <label v-if="!replacing" class="planner-boost"><input v-model="batchAdding" type="checkbox" @change="pickedOptions = new Map()"> 批量添加</label>
           <select v-if="batchAdding" v-model="pickerKind" aria-label="目标类型" @change="pickedOptions = new Map()"><option value="character">角色</option><option value="weapon">武器</option></select>
          <!-- 角色和武器使用同一组类型筛选，按钮同时保留文字和选中状态。 -->
          <div class="mg-chips planner-weapon-filter" role="group" aria-label="筛选武器类型">
            <button type="button" class="mg-chip" :aria-pressed="pickerWeaponType === ''" @click="pickerWeaponType = ''">全部类型</button>
            <button v-for="type in WEAPON_TYPES" :key="type" type="button" class="mg-chip" :aria-pressed="pickerWeaponType === type" @click="pickerWeaponType = type">
              <MoongazerIcon class="mg-type-glyph" :name="WEAPON_TYPE_ICONS[type]" :path="path" glyph />
              {{ text.game.weaponTypes[type] }}
            </button>
          </div>
          <label v-if="!replacing && pickerKind === 'weapon'" class="planner-boost"><input v-model="pickerBoost" type="checkbox"> 活动武器经验 ×1.5</label>
          <label class="planner-boost"><input v-model="pickerUnmaxed" type="checkbox"> 仅显示未满级</label>
          <label v-if="pickerKind === 'weapon'" class="planner-boost"><input v-model="pickerEquipped" type="checkbox"> 仅显示已装备</label>
          <label v-else-if="!replacing" class="planner-boost"><input v-model="pickerWithWeapon" type="checkbox"> 同时添加装备的武器</label>
        </div>
        <p v-if="pickerError" class="planner-picker-error" role="alert">{{ pickerError }}</p>
        <div class="planner-picker-list">
          <button v-for="option in (pickerKind === 'weapon' ? weaponOptions : characterOptions)" :key="option.id || option.key" type="button" class="planner-character-option" :aria-pressed="batchAdding ? pickedOptions.has(option.id || option.key) : undefined" :disabled="pickerSaving" @click="addOption(option)">
            <span v-if="batchAdding" aria-hidden="true">{{ pickedOptions.has(option.id || option.key) ? '☑' : '☐' }}</span>
            <MoongazerIcon :name="option.icon" :alt="option.name" :path="path" :rarity="option.rarity" :element="option.element" />
            <span><strong>{{ option.name }}</strong><small>{{ pickerKind === 'weapon' ? (option.owned ? `已拥有 · Lv.${option.level} · 精炼${option.refinement} · ${option.holder}` : '未拥有') : (option.standing === 'owned' ? `已拥有 · Lv.${option.level}` : option.standing === 'otherElement' ? `其他元素 · Lv.${option.level}` : '未拥有') }} · {{ option.rarity }} 星</small></span>
          </button>
          <p v-if="!(pickerKind === 'weapon' ? weaponOptions : characterOptions).length" class="mg-muted">没有符合条件的可添加{{ pickerKind === 'weapon' ? '武器' : '角色' }}。</p>
        </div>
        <button v-if="batchAdding" type="button" class="mg-btn" :disabled="pickerSaving || !pickedOptions.size" @click="addPicked">添加 {{ pickedOptions.size }} 个目标</button>
      </section>
    </div>
    <section v-if="account && showSettings" class="mg-panel plan-box"><h2>{{ labels.settingsLabel }}</h2>
      <p>{{ labels.focusLabel }} · {{ labels.focus[plan.focus] }}</p>
      <p>角色默认目标 Lv.{{ plan.defaults.character.stage.level }} · 武器默认目标 Lv.{{ plan.defaults.weapon.level }}</p>
      <!-- 勾选表示计入估算，持久化只记录被跳过的来源。 -->
      <fieldset class="resin-settings"><legend>{{ labels.resin.title }}</legend>
        <label v-for="option in RESIN_OPTIONS" :key="option"><input type="checkbox" :checked="!plan.resinSkips?.includes(option)" :disabled="pickerSaving" :aria-label="labels.resin.countLabel(RESIN_OPTION_NAMES[option])" @change="setResinCount(option, $event.target.checked)"> {{ RESIN_OPTION_NAMES[option] }}</label>
        <small>{{ labels.resin.countHint }}</small>
      </fieldset>
    </section>
    <div class="plan-grid" :inert="reading">
      <p v-if="planError && !pasteOpen" class="mg-notice plan-error" role="alert">{{ planError }} <button class="mg-btn" type="button" @click="planError = ''">关闭</button></p>
      <!-- 没有背包时只展示保存的目标，避免把未知材料数量当成已计算的缺口。 -->
      <aside v-if="account" ref="summaryPanel" class="plan-side">
        <section v-if="cards.length" data-glide class="mg-panel plan-box"><h2>可升级</h2>
          <p v-if="!readyRows.length" data-glide class="mg-muted">暂无可升级项目</p>
          <div v-for="row in readyRows" :key="row.card.goal.id" data-glide class="upgrade-row">
            <MoongazerIcon :name="goalIcon(row.card.goal)" :alt="goalName(row.card.goal)" :path="path" />
            <div><strong>{{ goalName(row.card.goal) }}</strong><p>{{ actionText(row.target) }}</p>
              <small v-for="recipe in row.recipes" :key="recipe.output[0]">{{ recipe.kind === 'combine' ? '先合成' : '先转换' }} · {{ recipe.inputs.map(recipeText).join(' + ') }} → {{ recipeText(recipe.output) }}</small>
            </div>
          </div>
        </section>
        <section data-glide class="mg-panel plan-box"><h2>{{ labels.today(day.weekday) }}</h2>
          <p v-if="day.allOpen !== undefined" data-glide :title="labels.abundanceUntil(formatMonthDay(day.allOpen) + ' ' + formatTime(day.allOpen))">{{ labels.allOpen }}<br><small>{{ labels.abundance }} · {{ labels.until(formatMonthDay(day.allOpen) + ' ' + formatTime(day.allOpen)) }}</small></p>
          <ol v-else data-glide class="week-strip" aria-hidden="true"><li v-for="(weekday, index) in labels.weekdays" :key="weekday" :class="{ current: index === day.weekday }">{{ weekday }}</li></ol>
          <small v-if="day.allOpen === undefined" data-glide>{{ day.weekday === 6 ? labels.sunday : farm.length ? labels.todayHint : labels.todayNone }}</small>
          <div v-if="farm.length" class="plan-items"><span v-for="row in farm" :key="row.key" data-glide class="mat" :title="row.name + ' · ' + row.caption">
            <MoongazerIcon :name="row.icon" :path="path" :alt="row.name" :data-rarity="row.quality" /><em>{{ row.caption }}</em></span></div>
        </section>
        <section data-glide class="mg-panel plan-box"><div class="box-head"><h2>{{ labels.summary }}</h2><label><input v-model="onlyMissing" type="checkbox"> {{ labels.onlyShort }}</label></div>
          <!-- 原生 details 同时支持触屏点击、键盘展开和悬浮查看说明。 -->
          <details v-if="estimate.rows.length" data-glide class="resin-detail resin-total">
            <summary :title="estimateHow.join('\n')"><strong>约 {{ formatNumber(estimate.resin) }} {{ labels.resin.unit }}</strong><span>{{ labels.resin.days(totalDays.days, totalDays.weeks) }} ⓘ</span></summary>
            <div class="resin-notes"><p v-for="line in estimateHow" :key="line">{{ line }}</p><p v-for="line in resinBreakdown(estimate, now).slice(0, -1)" :key="line">{{ line }}</p></div>
          </details>
          <small v-if="!shownRows.length" data-glide>{{ labels.summaryEmpty }}</small>
          <section v-for="group in summaryGroups" :key="group.id" data-glide class="summary-group">
            <header class="box-head"><h3>{{ group.name }}</h3>
              <details v-if="group.estimate.rows.length" class="resin-detail">
                <summary :title="resinBreakdown(group.estimate, now).join('\n')"><span v-for="row in group.estimate.rows" :key="row.source" class="resin-source-icon"><MoongazerIcon :name="resinSourceIcon(row.source)" :path="path" :alt="labels.resin.runs(row.runs)" /></span>{{ estimateText(group.estimate) }} ⓘ</summary>
                <div class="resin-notes"><p v-for="line in resinBreakdown(group.estimate, now)" :key="line">{{ line }}</p></div>
              </details>
            </header>
            <div class="plan-items"><span v-for="row in group.lines" :key="row.key" data-glide class="mat" :title="row.name + ' · ' + row.owned + ' / ' + row.wanted + ' · ' + row.goals.join('、')">
              <MoongazerIcon :name="row.icon" :path="path" :alt="row.name" :data-rarity="row.quality" /><em :class="{ met: row.have >= row.need }">{{ row.caption }}</em></span></div>
          </section>
        </section>
      </aside>
      <div class="plan-goals" :class="{ 'is-compact': compact }">
        <template v-if="!account"><p class="mg-notice">当前账号暂无可用的背包数据，无法计算材料缺口。</p>
          <article v-for="goal in plan.goals" :key="goal.id" class="mg-card">{{ goalName(goal) }}</article>
        </template>
        <section v-else-if="!plan.goals.length" class="mg-panel plan-box empty-goals"><h2>{{ labels.empty }}</h2><small>点击上方“添加角色”或“添加武器”即可创建培养目标。</small></section>
        <p v-else-if="cards.length && !todo.length" class="mg-notice all-completed">{{ labels.completed.all }}</p>
        <article v-for="(card, index) in todo" :id="`plan-goal-${card.goal.id}`" :key="card.goal.id" tabindex="-1" class="mg-panel plan-box goal-card" :class="{ 'is-off': card.off, 'is-flash': flashId === card.goal.id }" @dragover.prevent @drop.prevent="draggingGoal >= 0 && reorder(draggingGoal, index)">
          <div class="box-head goal-header">
            <input v-if="selecting" type="checkbox" :checked="selectedIds.has(card.goal.id)" :aria-label="labels.select.goal(goalName(card.goal))" @change="selectGoal(card.goal.id)">
            <button v-else type="button" class="goal-action goal-grip" :disabled="pickerSaving" draggable="true" :aria-label="labels.dragLabel(goalName(card.goal))" @dragstart="draggingGoal = index" @dragend="draggingGoal = -1" @keydown.up.prevent="reorder(index, index - 1)" @keydown.down.prevent="reorder(index, index + 1)">⠿</button>
            <div class="goal-title"><strong>{{ goalName(card.goal) }}</strong><small>{{ statusText(card) }}</small></div>
            <div class="goal-actions">
              <button v-if="isCustomGoal(card.goal)" type="button" class="goal-action" @click="copyGoal(card.goal)">{{ copiedId === card.goal.id ? '已复制' : '复制' }}</button>
              <button type="button" class="goal-action" :title="isCustomGoal(card.goal) ? labels.editCustom : labels.edit" :aria-label="isCustomGoal(card.goal) ? labels.editCustomLabel(goalName(card.goal)) : labels.editLabel(goalName(card.goal))" :disabled="pickerSaving" @click="editGoal(card.goal)">修改</button>
              <button type="button" class="goal-action" :disabled="pickerSaving" @click="toggleGoal(card.goal)">{{ card.off ? '启用' : '停用' }}</button>
              <template v-if="deleteConfirmId === card.goal.id">
                <span class="goal-delete-ask">确定删除？</span><button type="button" class="goal-action danger" :disabled="pickerSaving" @click="deleteGoal(card.goal)">确定</button><button type="button" class="goal-action" :disabled="pickerSaving" @click="deleteConfirmId = ''">取消</button>
              </template>
              <button v-else type="button" class="goal-action danger" :disabled="pickerSaving" @click="askDeleteGoal(card.goal)">删除</button>
            </div>
          </div>
          <div class="goal-stats"><MoongazerIcon :name="goalIcon(card.goal)" :path="path" :alt="goalName(card.goal)" />
            <div><small>等级</small><b :title="stageText(card)">{{ card.from.stage.level }} → {{ (isWeaponGoal(card.goal) ? card.goal.to : card.goal.to.stage).level }}</b></div>
            <template v-if="!isWeaponGoal(card.goal)"><div v-for="key in ['auto','skill','burst']" :key="key"><small>{{ labels.talents[key] }}</small><b>{{ card.from.talents[key] }} → {{ card.goal.to.talents[key] || '—' }}</b></div></template>
          </div>
          <details class="resin-detail card-resin">
            <summary :title="resinBreakdown(cardEstimates.get(card.goal.id), now).join('\n')">{{ estimateText(cardEstimates.get(card.goal.id)) }} ⓘ</summary>
            <div class="resin-notes"><p v-for="line in resinBreakdown(cardEstimates.get(card.goal.id), now)" :key="line">{{ line }}</p></div>
          </details>
          <template v-for="group in (compact ? [] : materialGroups(card))" :key="group.label">
            <div class="goal-materials"><small>{{ group.label }}</small><div class="plan-items">
              <span v-for="row in group.lines.map(lineView)" :key="row.key" class="mat" :title="row.name + ' · ' + row.owned + ' / ' + row.wanted">
                <MoongazerIcon :name="row.icon" :path="path" :alt="row.name" :data-rarity="row.quality" /><span v-if="row.made" class="recipe-mark">合</span><em :class="{ met: row.have >= row.need }">{{ row.caption }}</em></span>
            </div></div>
          </template>
          <details v-if="!compact && card.lines.length"><summary>所需材料 · {{ card.lines.length }} 种</summary>
            <div v-for="row in card.lines.map(lineView)" :key="row.key" class="mg-kv"><span>{{ row.name }}</span><span>{{ row.owned }} / {{ row.wanted }}<small v-if="row.need > row.have"> · 缺 {{ row.missing }}</small></span></div>
          </details>
        </article>
        <!-- 已完成卡片共用编辑入口，改高目标后自动回到未完成区。 -->
        <DoneGoals ref="donePanel" :cards="done" :forced="!todo.length" :selecting="selecting" :selected-ids="selectedIds" :saving="pickerSaving" :flash-id="flashId" :path="path" :scope="`${uid}:${path}`" :goal-icon="goalIcon" @edit="editGoal" @select="selectGoal" @remove="removeCompleted" @toggle="toggleGoal" @copy="copyGoal" />
        <section v-if="totalRows.some(row => row.steps?.length || row.conversion)" class="mg-panel plan-box"><h2>先合成或转换</h2>
          <template v-for="row in totalRows" :key="row.key">
            <p v-for="step in row.steps" :key="step.to">{{ materialData(step.from).name }} × {{ step.count }} → {{ materialData(step.to).name }} × {{ step.made }}</p>
            <p v-if="row.conversion">转换 {{ row.name }} × {{ row.conversion.count }}，消耗 {{ materialData(row.conversion.cost).name }} × {{ row.conversion.paid }}</p>
          </template>
        </section>
      </div>
    </div>
    <GoalEditor
      v-show="!replacing"
      :card="editingCard"
      :account="account"
      :plan="plan"
      :taken-at="snapshot?.takenAt"
      :now="now"
      :path="path"
      :saving="pickerSaving"
      :adding="addingGoals.length > 0"
      :error="planError"
      @close="closeEditor"
      @replace="openPicker(isWeaponGoal($event) ? 'weapon' : 'character', $event)"
      @save="saveEditedGoal"
    >
      <label v-if="addingGoals.length > 1" class="planner-boost"><input v-model="pickerWithWeapon" type="checkbox"> 同时添加装备的武器</label>
    </GoalEditor>
  </div>
</template>

<style scoped>
/* 估算沿用主题变量；说明以原生折叠交互支持悬浮、点击与键盘。 */
.resin-settings { display:grid; gap:8px; border:1px solid var(--mg-line); border-radius:10px; padding:12px }.resin-settings label { display:flex; align-items:center; gap:6px }.resin-settings small { color:var(--mg-muted) }
.resin-detail { min-width:0; color:var(--mg-muted); font-size:12px }.resin-detail summary { cursor:pointer; list-style:none; overflow-wrap:anywhere }.resin-detail summary::-webkit-details-marker { display:none }.resin-detail summary:focus-visible { outline:2px solid var(--mg-accent); outline-offset:3px; border-radius:4px }.resin-total summary { display:flex; flex-wrap:wrap; align-items:baseline; gap:6px 10px }.resin-total strong { color:var(--mg-text,inherit); font-size:17px }.resin-notes { display:grid; gap:6px; padding:10px 0 2px; font-size:12px; line-height:1.6 }.resin-notes p { margin:0 }.summary-group { display:grid; gap:8px; min-width:0 }.summary-group h3 { margin:0; font-size:13px }.summary-group .resin-detail { flex:1 1 140px; text-align:right }.summary-group .resin-notes { text-align:left }.resin-source-icon { display:inline-flex; vertical-align:middle; margin-right:2px }.resin-source-icon :deep(.mg-item-icon) { width:20px; height:20px }.all-completed { grid-column:1/-1 }
/* FLIP 定位以各级材料容器为参照，淡出克隆彻底移除列表标记。 */
.plan-side,.plan-side [data-glide],.plan-side .plan-items { position:relative }.plan-side { box-sizing:border-box }.plan-side[data-gliding] { overflow:clip }.plan-side :deep([data-glide-ghost]),.plan-side :deep([data-glide-ghost] *) { list-style:none!important }.plan-side :deep([data-glide-ghost]::marker),.plan-side :deep([data-glide-ghost] *::marker) { content:'' }
/* 吸顶工具栏、紧凑网格和离屏渲染遵循上游规划页的布局规则。 */
.plan-selection { position:sticky; top:8px; z-index:5; display:flex; align-items:center; flex-wrap:wrap; gap:8px; padding:12px; border-radius:16px }
.plan-goals { transition:padding .2s ease }
.plan-goals.is-compact { grid-template-columns:repeat(auto-fill,minmax(min(240px,100%),1fr)); gap:10px }
.is-compact .goal-card { padding:12px; gap:8px }
.is-compact .goal-stats .mg-item-icon { width:40px; height:40px }
.is-compact .goal-stats b { font-size:13px }
.goal-card { content-visibility:auto; contain-intrinsic-size:auto 280px; overflow-clip-margin:4px; scroll-margin-top:90px }
.is-compact .goal-card { contain-intrinsic-size:auto 150px }
.goal-card.is-flash { outline:2px solid var(--mg-accent) }
.planner-character-option { content-visibility:auto; contain-intrinsic-size:auto 60px; overflow-clip-margin:4px }
.planner-character-option[aria-pressed=true] { border-color:var(--mg-accent); background:var(--mg-accent-soft,var(--mg-soft)) }
.goal-grip { cursor:grab }
/* 手动粘贴沿用选择器的遮罩和面板配色。 */
.paste-panel { display:grid; gap:12px; width:min(480px,100%); background:var(--mg-panel) }
.paste-panel textarea { resize:vertical; min-width:0; border:1px solid var(--mg-line); border-radius:8px; padding:10px; background:var(--mg-soft); color:inherit }
/* 侧栏和目标面板使用客户端的 16px 圆角与对齐间距，手机上目标先于侧栏。 */
.plan-page { gap:16px; min-width:0 }
.plan-grid { display:grid; grid-template-columns:304px minmax(0,1fr); align-items:start; gap:16px }
.plan-side,.plan-goals { display:grid; align-content:start; gap:16px; min-width:0 }
.plan-goals { grid-template-columns:repeat(auto-fill,minmax(min(360px,100%),1fr)) }
.plan-goals:only-child { grid-column:1/-1 }
.plan-header,.plan-actions,.box-head { display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:8px }
.plan-error { grid-column:1/-1; margin:0 }
.plan-header h1 { font-size:20px; line-height:1.3 }.plan-box { display:grid; align-content:start; padding:18px 20px; border-radius:16px; gap:12px }
.planner-picker-backdrop { position:fixed; inset:0; z-index:20; display:grid; place-items:center; padding:20px; background:rgba(15,12,25,.48) }
.planner-picker { display:flex; flex-direction:column; width:min(720px,100%); height:min(720px,calc(100vh - 40px)); max-height:calc(100vh - 40px); overflow:hidden; background:var(--mg-panel); box-shadow:0 18px 60px rgba(20,10,30,.24) }
/* 标题栏、筛选栏和角色选项统一垂直居中。 */
.planner-picker-head,.planner-picker-filters,.planner-character-option { display:flex; align-items:center; gap:10px }
.planner-picker-head { justify-content:space-between }.planner-picker-head h2 { font-size:18px }
.planner-picker-close { border:0; background:transparent; color:var(--mg-muted); cursor:pointer }
.planner-picker-filters { flex-wrap:wrap }.planner-picker-filters input,.planner-picker-filters select { min-height:34px; border:1px solid var(--mg-line); border-radius:8px; padding:5px 9px; background:var(--mg-soft); color:inherit }.planner-picker-filters input { flex:1; min-width:180px }
/* 自定义按钮与搜索框和下拉框对齐，窄屏时整颗按钮换行。 */
.planner-picker-filters .planner-picker-custom { min-height:34px; border-radius:8px; padding:5px 10px; white-space:nowrap }
/* 武器类型独占一行，六个按钮在窄屏内自动折行。 */
.planner-weapon-filter { flex-basis:100%; gap:6px }
.planner-weapon-filter .mg-chip { min-height:28px; padding:3px 10px; font-size:13px }
/* 筛选复选框保持紧凑，列表在弹窗剩余空间内独立滚动。 */
.planner-boost { display:flex; align-items:center; gap:5px; font-size:12px; white-space:nowrap; cursor:pointer }.planner-picker-filters input[type=checkbox] { flex:none; min-width:0; min-height:0; padding:0; margin:0 }
.planner-picker-error { color:var(--mg-err,#ac5248); margin:0 }.planner-picker-list { display:grid; grid-template-columns:repeat(auto-fill,minmax(190px,1fr)); min-height:0; flex:1; gap:8px; overflow-y:auto; overflow-x:hidden; overscroll-behavior:contain; padding:2px }
.planner-character-option { width:100%; border:1px solid var(--mg-line); border-radius:10px; padding:8px; background:var(--mg-soft); color:inherit; text-align:left; cursor:pointer }.planner-character-option:hover,.planner-character-option:focus-visible { border-color:var(--mg-accent) }.planner-character-option .mg-item-icon { width:42px; height:42px; flex:none }.planner-character-option span { display:grid; min-width:0; gap:2px }.planner-character-option strong,.planner-character-option small { overflow:hidden; text-overflow:ellipsis; white-space:nowrap }
.plan-box h2 { font-size:15px }.empty-goals { grid-column:1/-1; gap:2px; align-self:start }.plan-actions .client-goal,.plan-actions .mg-btn { display:inline-flex; align-items:center; border:1px solid var(--mg-line); min-height:32px; border-radius:8px; padding:4px 11px; background:var(--mg-panel); font-size:13px; color:inherit }
.goal-header { align-items:flex-start }.goal-title { display:flex; flex:1 1 110px; flex-wrap:wrap; min-width:0; align-items:center; gap:8px }.goal-title strong { max-width:100%; overflow:hidden; text-overflow:ellipsis; white-space:nowrap }.goal-actions { display:flex; flex-wrap:wrap; align-items:center; justify-content:flex-end; gap:4px }.goal-action { border:1px solid var(--mg-line); border-radius:6px; padding:3px 7px; background:var(--mg-soft); color:inherit; cursor:pointer; font-size:11px }.goal-action:hover,.goal-action:focus-visible { border-color:var(--mg-accent) }.goal-action:disabled { cursor:wait; opacity:.6 }.goal-action.danger:hover,.goal-action.danger:focus-visible { border-color:var(--mg-err,#ac5248); color:var(--mg-err,#ac5248) }.goal-delete-ask { font-size:11px; color:var(--mg-err,#ac5248) }
.goal-card.is-off { opacity:.52 }
.plan-actions .client-goal.primary { background:var(--mg-accent); color:var(--mg-panel) }
.box-head label,.week-strip { font-size:12px }.week-strip { display:grid; grid-template-columns:repeat(7,1fr); gap:4px; margin:0; padding:0; list-style:none; text-align:center; color:var(--mg-muted) }
.week-strip li { padding:2px; background:var(--mg-soft); border-radius:6px }.week-strip .current { background:var(--mg-accent); color:var(--mg-panel) }
.event-note { font-size:11px }.upgrade-row,.goal-stats,.goal-materials { display:flex; align-items:center; gap:10px }
.upgrade-row p,.goal-card summary { color:var(--mg-accent); font-size:12px }.goal-card summary { cursor:pointer }
.goal-stats { flex-wrap:wrap; gap:12px }.goal-stats > div { display:grid; line-height:1.4 }.goal-stats b { font-size:16px }
.goal-stats .mg-item-icon { width:55px; height:55px }.goal-materials { align-items:flex-start }.goal-materials > small { writing-mode:vertical-rl; padding-top:4px }
.plan-items { display:flex; flex-wrap:wrap; gap:8px }.mat { position:relative; width:44px; display:grid; gap:2px; justify-items:center; align-content:start }
.mat .mg-item-icon { width:44px; height:44px; border-radius:8px }.mat .mg-item-icon[data-rarity="5"] { background:#b38b58 }.mat .mg-item-icon[data-rarity="4"] { background:#9985ad }.mat .mg-item-icon[data-rarity="3"] { background:#7f9bb1 }
.mat em { font-size:11px; white-space:nowrap; font-style:normal; color:var(--mg-err,#ac5248) }.mat em.met { color:var(--mg-muted) }
.recipe-mark { position:absolute; top:-3px; right:-2px; border-radius:5px; background:#9e7734; padding:0 3px; color:#fff; font-size:10px }
@media(max-width:1023px) { .plan-grid { grid-template-columns:minmax(0,1fr) }.plan-side { order:2 }.plan-goals { order:1 } }
@media(max-width:540px) { .plan-box { padding:14px 15px }.plan-actions .client-goal,.plan-actions .mg-btn { font-size:12px; padding:4px 8px }.goal-stats { gap:8px } }
</style>
