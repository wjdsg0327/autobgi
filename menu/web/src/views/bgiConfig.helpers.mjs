export const WEEKDAYS = [
  { key: 'monday', label: '周一' },
  { key: 'tuesday', label: '周二' },
  { key: 'wednesday', label: '周三' },
  { key: 'thursday', label: '周四' },
  { key: 'friday', label: '周五' },
  { key: 'saturday', label: '周六' },
  { key: 'sunday', label: '周日' }
]

const WEEKDAY_KEY_BY_NUMBER = {
  0: 'sunday',
  1: 'monday',
  2: 'tuesday',
  3: 'wednesday',
  4: 'thursday',
  5: 'friday',
  6: 'saturday'
}

// 将 BGI 的完整奖励名归一为角色数据使用的天赋书短名。
export const normalizeTalentRewardName = value => {
  const text = String(value || '').trim()
  const quoted = text.match(/[「『]([^」』]+)[」』]/u)
  return String(quoted?.[1] || text).replace(/的(?:教导|指引|哲学)$/, '').trim()
}

const characterTalentSchedules = character => {
  const schedules = Array.isArray(character?.talentSchedules)
    ? character.talentSchedules
    : []
  if (schedules.length) return schedules

  const talentBook = String(character?.talentBook || '').trim()
  const talentTime = Array.isArray(character?.talentTime) ? character.talentTime : []
  return talentBook || talentTime.length
    ? [{ talentBook, talentTime }]
    : []
}

const TALENT_ELEMENT_NAMES = { // 将米游社元素标识转换为旅行者选项使用的中文元素。
  pyro: '火', // 对应火元素旅行者。
  hydro: '水', // 对应水元素旅行者。
  electro: '雷', // 对应雷元素旅行者。
  cryo: '冰', // 对应冰元素旅行者。
  anemo: '风', // 对应风元素旅行者。
  geo: '岩', // 对应岩元素旅行者。
  dendro: '草' // 对应草元素旅行者。
} // 结束旅行者元素映射。

const normalizeTalentElement = value => { // 兼容米游社英文元素及角色列表中的中文元素名称。
  const element = String(value || '').trim().replace(/元素$/u, '').trim() // 去掉中文元素后缀及两端空格。
  return TALENT_ELEMENT_NAMES[element.toLowerCase()] || (/^[火水雷冰风岩草]$/u.test(element) ? element : '') // 仅接受已知元素以避免误匹配。
} // 结束元素名称归一化。

const formatTalentLevel = value => { // 将原始天赋等级转换为下拉标签中的等级或未知占位符。
  if (typeof value !== 'number' && typeof value !== 'string') return '?' // 排除布尔值和对象等非等级数据。
  const level = Number(value) // 兼容米游社缓存中的数字及数字字符串。
  return Number.isSafeInteger(level) && level > 0 ? String(level) : '?' // 只显示有效的正整数等级。
} // 结束天赋等级格式化。

export const buildWeeklyCharacterOptions = (characters, avatars) => { // 为养成角色生成包含三项天赋和材料的下拉选项。
  const avatarsByName = new Map() // 按角色名称索引普通角色的本地面板。
  const travelersByElement = new Map() // 按元素单独索引旅行者以隔离不同形态的天赋。
  for (const avatar of Array.isArray(avatars) ? avatars : []) { // 容忍缺失缓存并保留缓存原有顺序。
    const base = avatar?.base || avatar || {} // 沿用米游社工具对面板基础信息的读取方式。
    const id = String(base.id || avatar?.id || '').trim() // 兼容字符串和数字形式的角色编号。
    if (id === '10000005' || id === '10000007') { // 仅通过男女旅行者的固定编号识别旅行者缓存。
      const element = normalizeTalentElement(base.element) // 将缓存中的当前元素转换为统一名称。
      if (element && !travelersByElement.has(element)) travelersByElement.set(element, avatar) // 只为确认过的元素保留首个面板。
      continue // 避免旅行者自定义名称误匹配普通角色。
    } // 结束旅行者缓存索引处理。
    const name = String(base.name || '').trim() // 普通角色忽略名称两端空格进行匹配。
    if (name && !avatarsByName.has(name)) avatarsByName.set(name, avatar) // 同名缓存沿用首条可匹配记录。
  } // 结束本地面板索引构建。
  const seen = new Set() // 保留原有角色名称去重规则。
  const result = [] // 按原有顺序收集所有有效角色选项。
  for (const character of Array.isArray(characters) ? characters : []) { // 没有角色数据时返回空选项列表。
    const name = String(character?.name || '').trim() // 使用去除空格的名称过滤和匹配角色。
    if (!name || seen.has(name)) continue // 丢弃空名称和已出现的同名角色。
    seen.add(name) // 记录已生成选项的角色名称。
    const traveler = name.match(/^旅行者\s*[（(]\s*([^()（）]+?)\s*[)）]$/u) // 从旅行者选项的括号中提取元素形态。
    const avatar = traveler ? travelersByElement.get(normalizeTalentElement(traveler[1])) : avatarsByName.get(name) // 旅行者按元素匹配，普通角色按名称匹配。
    const skills = Array.isArray(avatar?.skills) ? avatar.skills : [] // 缺失技能缓存时使用三个未知等级。
    const levels = [0, 1, 2].map(index => formatTalentLevel(skills[index]?.level)).join('-') // 按普攻、元素战技、元素爆发顺序显示原始等级。
    const books = [...new Set(characterTalentSchedules(character).map(item => normalizeTalentRewardName(item?.talentBook)).filter(Boolean))] // 沿用材料简称及去重顺序并兼容旧版单本天赋书。
    const suffix = books.length ? `-${books.join(' / ')}` : '' // 多种材料使用斜杠连接且缺少材料时省略末尾分隔符。
    result.push({ value: character.name, label: `${character.name}-[${levels}]${suffix}` }) // 保留原始选项值以兼容按角色自动填充。
  } // 结束角色下拉选项生成。
  return result // 返回与原有角色列表顺序一致的选项。
} // 结束养成角色选项构建。

// 根据角色天赋副本和奖励列表生成每周配置字段，不修改现有配置。
export const buildWeeklyDomainUpdates = (character, domains) => {
  const domainName = String(character?.talentCopy || '').trim()
  if (!domainName) return { error: '角色没有配置天赋秘境', updates: {}, filledDays: [], warnings: [] }

  const domain = (Array.isArray(domains) ? domains : []).find(item => item?.name === domainName)
  if (!domain) {
    return { error: `当前 BGI 选项中没有找到秘境：${domainName}`, updates: {}, filledDays: [], warnings: [] }
  }

  const rewards = Array.isArray(domain.rewards) ? domain.rewards : []
  const schedules = characterTalentSchedules(character)
  if (!schedules.length) {
    return { error: '角色没有配置天赋书日程', updates: {}, filledDays: [], warnings: [] }
  }
  const updates = {}
  const filledDays = []
  const warnings = []
  for (const schedule of schedules) {
    const talentBook = normalizeTalentRewardName(schedule?.talentBook)
    const rewardIndex = rewards.findIndex(reward => normalizeTalentRewardName(reward) === talentBook)
    if (rewardIndex < 0) {
      return {
        error: `秘境“${domainName}”中没有找到天赋书“${talentBook || '未配置'}”`,
        updates: {},
        filledDays: [],
        warnings: []
      }
    }

    const selectedValue = String(rewardIndex + 1)
    for (const rawDay of Array.isArray(schedule?.talentTime) ? schedule.talentTime : []) {
      const dayKey = WEEKDAY_KEY_BY_NUMBER[Number(rawDay)]
      if (!dayKey) continue
      const domainKey = `${dayKey}DomainName`
      const rewardKey = `${dayKey}SelectedValue`
      if (dayKey === 'sunday' && updates[rewardKey] && updates[rewardKey] !== selectedValue) {
        if (!warnings.length) warnings.push(`周日同时开放多种天赋书，已默认选择“${normalizeTalentRewardName(rewards[Number(updates[rewardKey]) - 1])}”`)
        continue
      }
      updates[domainKey] = domainName
      updates[rewardKey] = selectedValue
      if (!filledDays.includes(dayKey)) filledDays.push(dayKey)
    }
  }

  if (!filledDays.length) {
    return { error: '角色没有可用的天赋秘境开放日', updates: {}, filledDays: [], warnings: [] }
  }

  return { error: '', updates, filledDays, warnings }
}

export const DEFAULT_BUILT_IN_TASKS = [
  '领取邮件',
  '合成树脂',
  '自动秘境',
  '自动首领讨伐',
  '自动幽境危战',
  '自动地脉花',
  '领取每日奖励',
  '领取尘歌壶奖励'
]

const defaultSettings = {
  craftingBenchCountry: '枫丹',
  adventurersGuildCountry: '枫丹',
  partyName: '',
  domainName: '',
  weeklyDomainEnabled: false,
  autoBossName: '',
  autoBossStrategyName: '根据队伍自动选择',
  autoBossTeamName: '',
  autoBossSpecifyRunCount: false,
  autoBossRunCount: 1,
  autoBossUseTransientResin: false,
  autoBossUseFragileResin: false,
  autoBossReviveRetryCount: 3,
  autoBossReturnToStatueAfterEachRound: false,
  autoBossRewardRecognitionEnabled: false,
  autoBossTotalRunCountLimit: 0,
  autoBossCompletedRunCount: 0,
  autoBossTimeout: 240,
  dailyRewardPartyName: '',
  minResinToKeep: 0,
  sundayEverySelectedValue: '0',
  sundayWeeklySelectedValue: '0',
  sereniteaPotTpType: '地图传送',
  secretTreasureObjects: [],
  leyLineOneDragonMode: false,
  leyLineRunMonday: true,
  leyLineRunTuesday: true,
  leyLineRunWednesday: true,
  leyLineRunThursday: true,
  leyLineRunFriday: true,
  leyLineRunSaturday: true,
  leyLineRunSunday: true,
  leyLineMondayType: '',
  leyLineMondayCountry: '',
  leyLineTuesdayType: '',
  leyLineTuesdayCountry: '',
  leyLineWednesdayType: '',
  leyLineWednesdayCountry: '',
  leyLineThursdayType: '',
  leyLineThursdayCountry: '',
  leyLineFridayType: '',
  leyLineFridayCountry: '',
  leyLineSaturdayType: '',
  leyLineSaturdayCountry: '',
  leyLineSundayType: '',
  leyLineSundayCountry: '',
  leyLineRunCount: 0,
  leyLineResinExhaustionMode: false,
  leyLineOpenModeCountMin: false,
  mondayPartyName: '',
  mondayDomainName: '',
  mondaySelectedValue: '0',
  tuesdayPartyName: '',
  tuesdayDomainName: '',
  tuesdaySelectedValue: '0',
  wednesdayPartyName: '',
  wednesdayDomainName: '',
  wednesdaySelectedValue: '0',
  thursdayPartyName: '',
  thursdayDomainName: '',
  thursdaySelectedValue: '0',
  fridayPartyName: '',
  fridayDomainName: '',
  fridaySelectedValue: '0',
  saturdayPartyName: '',
  saturdayDomainName: '',
  saturdaySelectedValue: '0',
  sundayPartyName: '',
  sundayDomainName: '',
  sundaySelectedValue: '0',
  completionAction: ''
}

export const createDefaultSettings = () => ({
  ...defaultSettings,
  secretTreasureObjects: []
})

export const createDefaultConfig = (name = '') => ({
  name,
  nextTaskId: '',
  tasks: [],
  settings: createDefaultSettings()
})

// BetterGI 通过秘境名称的特殊取值识别“跟随培养计划”。
export const TRAINING_GUIDE_DOMAIN = '根据提升指南选择秘境'

// 创建独立任务全局设置的默认草稿，字段对应 BetterGI User/config.json 的可编辑节点。
export const createDefaultTaskSettings = () => ({
  autoFight: { strategyName: '根据队伍自动选择' },
  autoDomain: {
    resinUsage: {
      mode: 'Exhaust', runCount: 1,
      allowed: { condensed: true, original: true, transient: false, fragile: false },
      counts: { condensed: 0, original: 0, transient: 0, fragile: 0, originalBase: 0, original20: 0, original40: 0 }, originalTier: 'Default', priority: ['浓缩树脂', '原粹树脂']
    },
    fightEndDelay: 5, shortMovement: false, walkToF: true, leftRightMoveTimes: 3, autoEat: false,
    partyName: '', domainName: '', autoArtifactSalvage: false, sundaySelectedValue: '', reviveRetryCount: 3,
    rewardRecognitionEnabled: false,
    // 培养计划由一条龙和独立秘境共用，旧配置缺少字段时采用 BetterGI 的默认值。
    trainingGuideCalculateRunsEnabled: true, trainingGuideRunPreference: 0, trainingGuideCraftingBonusReservePercent: 7,
    trainingGuideRewardRecognitionEnabled: true, trainingGuideRewardFailureBudgetEnabled: false,
    trainingGuideDiagnosticsEnabled: false, trainingGuideLowARAdaptationEnabled: false,
    trainingGuideFallbackDomainName: '', trainingGuideFallbackSundaySelectedValue: '',
    // 独立任务通过非空材料列表启用提前停止，每个草稿独立持有列表。
    targetItems: []
  },
  autoBoss: {
    resinUsage: {
      mode: 'Exhaust', runCount: 1,
      allowed: { condensed: false, original: true, transient: false, fragile: false },
      counts: { condensed: 0, original: 0, transient: 0, fragile: 0, originalBase: 0, original20: 0, original40: 0 }, originalTier: 'Default', priority: ['原粹树脂']
    },
    bossName: '', strategyName: '根据队伍自动选择', teamName: '', specifyRunCount: false, runCount: 1,
    useTransientResin: false, useFragileResin: false, reviveRetryCount: 3,
    returnToStatueAfterEachRound: false, rewardRecognitionEnabled: false, timeout: 240
  },
  autoStygianOnslaught: {
    resinUsage: {
      mode: 'Exhaust', runCount: 1,
      allowed: { condensed: true, original: true, transient: false, fragile: false },
      counts: { condensed: 0, original: 0, transient: 0, fragile: 0, originalBase: 0, original20: 0, original40: 0 }, originalTier: 'Default', priority: ['浓缩树脂', '原粹树脂']
    },
    strategyName: '根据队伍自动选择', bossNum: 1, autoArtifactSalvage: false, fightTeamName: ''
  },
  autoLeyLineOutcrop: {
    resinUsage: {
      mode: 'RunCount', runCount: 6,
      allowed: { condensed: true, original: true, transient: false, fragile: false },
      counts: { condensed: 0, original: 0, transient: 0, fragile: 0, originalBase: 0, original20: 0, original40: 0 }, originalTier: 'Default', priority: ['浓缩树脂', '原粹树脂']
    },
    leyLineOutcropType: '启示之花', country: '蒙德', openModeCountMin: false, count: 6, team: '', friendshipTeam: '', timeout: 120,
    isGoToSynthesizer: false, scanDropsAfterRewardEnabled: false, scanDropsAfterRewardSeconds: 12
  },
  artifactSalvage: { maxArtifactStar: '4' }
})

// 将后端缺失字段和旧版树脂对象归一到稳定的网页草稿结构。
export const normalizeTaskSettingsResponse = (payload, fallback = createDefaultTaskSettings()) => {
  const envelope = payload?.data?.settings ? payload.data : payload?.settings ? payload : null
  const source = envelope?.settings || {}
  const mergeResin = (kind, value) => ({
    ...fallback[kind].resinUsage,
    ...(value || {}),
    allowed: { ...fallback[kind].resinUsage.allowed, ...(value?.allowed || {}) },
    counts: { ...fallback[kind].resinUsage.counts, ...(value?.counts || {}) }
  })
  const domain = { ...fallback.autoDomain, ...(source.autoDomain || {}) }
  domain.resinUsage = mergeResin('autoDomain', source.autoDomain?.resinUsage)
  // 旧配置没有材料目标，已保存的行复制到草稿后可独立编辑。
  domain.targetItems = Array.isArray(domain.targetItems) ? domain.targetItems.map(item => ({ ...item })) : []
  const boss = { ...fallback.autoBoss, ...(source.autoBoss || {}) }
  boss.resinUsage = mergeResin('autoBoss', source.autoBoss?.resinUsage)
  const stygian = { ...fallback.autoStygianOnslaught, ...(source.autoStygianOnslaught || {}) }
  stygian.resinUsage = mergeResin('autoStygianOnslaught', source.autoStygianOnslaught?.resinUsage)
  const leyLine = { ...fallback.autoLeyLineOutcrop, ...(source.autoLeyLineOutcrop || {}) }
  leyLine.resinUsage = mergeResin('autoLeyLineOutcrop', source.autoLeyLineOutcrop?.resinUsage)
  return {
    settings: {
      autoFight: { ...fallback.autoFight, ...(source.autoFight || {}) },
      autoDomain: domain,
      autoBoss: boss,
      autoStygianOnslaught: stygian,
      autoLeyLineOutcrop: leyLine,
      artifactSalvage: { ...fallback.artifactSalvage, ...(source.artifactSalvage || {}) }
    },
    revision: String(envelope?.revision || ''),
    modifiedAt: String(envelope?.modifiedAt || ''),
    betterGIRunning: Boolean(envelope?.betterGIRunning)
  }
}

// 构造全局任务设置保存请求，避免把响应中的运行状态写回后端。
export const buildTaskSettingsPayload = (settings, revision = '', force = false) => ({
  revision,
  force,
  settings: JSON.parse(JSON.stringify(settings))
})

// 新增或改变材料目标时按该秘境的掉落表检查，保留其他版本写入且未编辑的目标。
const validateDomainTargets = (domain, domains, savedDomain) => {
  const targets = domain.targetItems || []
  if (savedDomain && domain.domainName === savedDomain.domainName &&
      JSON.stringify(targets) === JSON.stringify(savedDomain.targetItems || [])) return ''
  const drops = new Set(domains.find(item => item.name === domain.domainName)?.targetDrops || [])
  const selected = new Set()
  for (const target of targets) {
    if (!drops.has(target?.itemName)) return '请选择当前秘境可掉落的目标材料'
    if (selected.has(target.itemName)) return '同一种秘境材料只能设置一个目标'
    if (!Number.isInteger(target.targetCount) || target.targetCount < 1 || target.targetCount > 2147483647) return '材料目标数量须为 1 到 2147483647 的整数'
    selected.add(target.itemName)
  }
  return ''
}

// 校验全局任务设置的数值范围，错误文本直接用于中文提示。
export const validateTaskSettings = (settings, domains = [], savedDomain) => {
  const domain = settings?.autoDomain || {}
  const boss = settings?.autoBoss || {}
  const stygian = settings?.autoStygianOnslaught || {}
  const leyLine = settings?.autoLeyLineOutcrop || {}
  if (Number(domain.fightEndDelay) < 0 || Number(domain.leftRightMoveTimes) < 0 || Number(domain.reviveRetryCount) < 0) return '自动秘境数值不能为负数'
  // 表单可能暂时清空数字，区分合法的零预留率与未输入的值。
  if (![0, 1].includes(domain.trainingGuideRunPreference)) return '请选择培养计划的刷取偏好'
  const reserve = domain.trainingGuideCraftingBonusReservePercent
  if (!Number.isInteger(reserve) || reserve < 0 || reserve > 20) return '合成收益预留率须为 0 到 20 的整数'
  if (domain.trainingGuideFallbackDomainName === TRAINING_GUIDE_DOMAIN) return '备选秘境须选择具体秘境'
  if (!['', '1', '2', '3'].includes(domain.trainingGuideFallbackSundaySelectedValue)) return '备选秘境奖励须为默认或第 1 至 3 项'
  const targetError = validateDomainTargets(domain, domains, savedDomain)
  if (targetError) return targetError
  if ((boss.resinUsage?.mode === 'RunCount' && Number(boss.resinUsage?.runCount) < 1) || Number(boss.reviveRetryCount) < 0 || Number(boss.timeout) < 1) return '自动首领讨伐数值无效'
  if (Number(stygian.bossNum) < 1 || Number(stygian.bossNum) > 3) return '自动幽境危战首领序号必须为 1 到 3'
  if (Number(leyLine.resinUsage?.runCount) < 1 || Number(leyLine.timeout) < 0 || Number(leyLine.scanDropsAfterRewardSeconds) < 0) return '自动地脉花数值不能为负数'
  return ''
}

const clone = (value) => {
  if (typeof structuredClone === 'function') {
    try {
      return structuredClone(value)
    } catch {
      // Vue reactive objects are proxies and cannot be passed to structuredClone.
    }
  }
  return JSON.parse(JSON.stringify(value))
}

export const normalizeConfigResponse = (payload) => {
  const envelope = payload?.data?.config ? payload.data : payload?.config ? payload : null
  const source = envelope?.config || {}
  const config = {
    ...createDefaultConfig(),
    ...source,
    tasks: Array.isArray(source.tasks)
      ? source.tasks.map(task => ({
        id: String(task?.id || ''),
        name: String(task?.name || ''),
        enabled: Boolean(task?.enabled)
      }))
      : [],
    settings: {
      ...createDefaultSettings(),
      ...(source.settings || {}),
      secretTreasureObjects: Array.isArray(source.settings?.secretTreasureObjects)
        ? [...source.settings.secretTreasureObjects]
        : []
    }
  }
  return {
    config,
    revision: String(envelope?.revision || ''),
    modifiedAt: String(envelope?.modifiedAt || '')
  }
}

export const createTaskId = () => {
  if (globalThis.crypto?.randomUUID) return globalThis.crypto.randomUUID()
  return `task-${Date.now()}-${Math.random().toString(36).slice(2)}`
}

export const makeTask = (name, enabled = true) => ({
  id: createTaskId(),
  name: String(name || '').trim(),
  enabled: Boolean(enabled)
})

export const cloneConfig = (config) => clone(config)

export const buildSavePayload = (originalName, config, revision = '', force = false) => ({
  originalName,
  revision,
  force,
  config: {
    ...clone(config),
    name: String(config?.name || '').trim(),
    nextTaskId: String(config?.nextTaskId || ''),
    tasks: (Array.isArray(config?.tasks) ? config.tasks : []).map(task => ({
      id: String(task?.id || ''),
      name: String(task?.name || '').trim(),
      enabled: Boolean(task?.enabled)
    })),
    settings: {
      ...createDefaultSettings(),
      ...(config?.settings || {}),
      secretTreasureObjects: Array.isArray(config?.settings?.secretTreasureObjects)
        ? [...config.settings.secretTreasureObjects]
        : []
    }
  }
})

export const validateConfig = (config) => {
  if (!String(config?.name || '').trim()) return '配置名称不能为空'
  const tasks = Array.isArray(config?.tasks) ? config.tasks : []
  const ids = new Set()
  for (const task of tasks) {
    if (!String(task?.id || '').trim() || !String(task?.name || '').trim()) return '任务名称和 ID 不能为空'
    if (ids.has(task.id)) return '任务 ID 不能重复'
    ids.add(task.id)
  }
  const nextTaskId = String(config?.nextTaskId || '')
  if (nextTaskId) {
    const nextTask = tasks.find(task => task.id === nextTaskId)
    if (!nextTask) return '起始任务不存在'
    if (!nextTask.enabled) return '起始任务必须处于开启状态'
  }
  const settings = config?.settings || {}
  if (Number(settings.autoBossRunCount) < 1) return '首领讨伐次数必须大于 0'
  if (Number(settings.autoBossReviveRetryCount) < 0) return '首领复活重试次数不能为负数'
  if (Number(settings.minResinToKeep) < 0) return '保留原粹树脂数量不能为负数'
  if (Number(settings.leyLineRunCount) < 0) return '地脉花刷取次数不能为负数'
  return ''
}

export const configsEqual = (left, right) => JSON.stringify(left) === JSON.stringify(right)
