// 配置项以 BetterGI 0.65.0 的配置组设置界面为准，保留文件中未开放编辑的字段。
const field = (path, label, type, defaultValue, extra = {}) => ({ path, label, type, default: defaultValue, ...extra }) // 定义可编辑叶子与表单元数据。
const choices = values => values.map(value => ({ value, label: value === '' ? '不指定' : String(value) })) // 将字符串选项转成统一下拉格式。
const avatarOptions = choices(['', '1', '2', '3', '4']) // 角色编号必须按字符串保存。
const p = 'pathingConfig.' // 地图追踪配置的路径前缀。
const f = `${p}autoFightConfig.` // 自动战斗配置的路径前缀。
const d = `${f}finishDetectConfig.` // 战斗结束检测配置的路径前缀。
const integer = { integer: true } // 标识 BetterGI 的有符号整数配置。
export const groupSettingSections = [ // 按使用场景组织全部八十二个原生可编辑字段。
  { id: 'pathing', title: '地图追踪与队伍', description: '关闭行走配置时使用地图追踪内的条件配置；关闭开关会保留已填写的参数。', fields: [ // 配置地图追踪基础行为。
    field(`${p}enabled`, '启用地图追踪行走配置', 'boolean', true), // 对应地图追踪覆盖开关。
    field(`${p}autoPickEnabled`, '自动拾取', 'boolean', true, { help: '拾取路线中的掉落物和采集物。' }), // 配置沿途自动拾取。
    field(`${p}autoEatEnabled`, '自动吃药', 'boolean', false, { help: '检测到红血时使用便携营养袋。' }), // 配置便携营养袋。
    field(`${p}partyName`, '切换到队伍名称', 'string', '', { help: '填写游戏内设置的队伍名称，留空不切换。' }), // 保持队伍名称自由输入。
    field(`${p}isVisitStatueBeforeSwitchParty`, '切换队伍前前往安全神像', 'boolean', false), // 配置安全区域切换队伍。
    field(`${p}guardianAvatarIndex`, '生存位角色编号', 'string', '', { options: avatarOptions }), // 配置盾奶角色在队伍中的编号。
    field(`${p}guardianElementalSkillSecondInterval`, '生存位元素战技间隔', 'string', '', { numericString: true, min: 0, unit: '秒', help: '可留空；建议略大于实际技能冷却时间。' }), // 保持原生字符串间隔类型。
    field(`${p}guardianElementalSkillLongPress`, '生存位元素战技长按', 'boolean', false, { help: '关闭为短按，开启为长按。' }), // 区分长按与短按元素战技。
    field(`${p}mainAvatarIndex`, '主要行走角色编号', 'string', '', { options: avatarOptions }), // 配置主要行走角色。
    field(`${p}useGadgetIntervalMs`, '使用小道具间隔', 'number', 0, { ...integer, min: 0, unit: '毫秒', help: '填写 0 表示不使用。' }), // 配置沿途使用小道具的间隔。
    field(`${p}recoverTiming`, '低血量回复时机', 'number', 0, { ...integer, options: [{ value: 0, label: '任何路径点' }, { value: 1, label: '只在传送点' }, { value: 2, label: '不回复' }] }), // 按数字枚举保存回复时机。
    field(`${p}skipDuring`, '不在某时执行', 'string', '', { hourString: true, help: '留空不限制；填写 0–23 的小时，路线结束后在该时段跳过后续地图任务。' }), // 保持原生小时字符串类型。
    field(`${p}hideOnRepeat`, '不在连续任务中显示', 'boolean', false), // 控制连续执行列表中的显示。
  ] }, // 结束地图追踪基础配置。
  { id: 'travel', title: '赶路设置', fields: [ // 配置赶路角色与接近目标点的行为。
    field(`${p}hurryOnAvatar`, '赶路角色', 'string', '', { options: choices(['', '自动', '玛薇卡', '闲云', '桑多涅', '恰斯卡', '流浪者', '伊法', '希诺宁', '法尔伽', '夜兰']), help: '不指定时只普通跑图；自动时优先采用行走位角色。' }), // 使用原生支持的赶路角色选项。
    field(`${p}hurryOnFrameInterval`, '赶路帧间隔', 'number', 100, { ...integer, min: 1, max: 150, unit: '毫秒' }), // 限制原生支持的赶路帧间隔。
    field(`${p}travelMode`, '赶路模式', 'string', '精准靠近', { options: choices(['精准靠近', '连续赶路']) }), // 配置赶路模式。
    field(`${p}distance`, '赶路临界距离', 'number', 45, { ...integer, min: 0, unit: '米', help: '节点距离低于该值时进入接近或切换模式。' }), // 配置赶路和接近模式分界。
    field(`${p}approachStopDistance`, '接近停车距离', 'number', 25, { ...integer, min: 0, unit: '米', visible: 'approach', help: '不大于赶路临界距离。' }), // 仅显示支持停车逻辑的角色配置。
    field(`${p}switchToWalkEnabled`, '接近节点时切人步行', 'boolean', false, { visible: 'walk' }), // 为支持的角色配置步行切换。
    field(`${p}mwkJumpFlyEnabled`, '玛薇卡跳飞', 'boolean', true, { visible: 'mwk' }), // 配置玛薇卡跳飞开关。
    field(`${p}mwkJumpFlyDistance`, '跳飞启用距离', 'number', 75, { ...integer, min: 1, unit: '米', visible: 'jump', help: '必须大于赶路临界距离。' }), // 配置跳飞启用距离。
    field(`${p}mwkJumpFlyIntervalSeconds`, '跳飞间隔', 'number', 1, { min: 0, unit: '秒', visible: 'jumpInterval', help: '闲云采用所填间隔的一半。' }), // 支持原生小数间隔。
    field(`${p}mwkDisableSprintEnabled`, '玛薇卡车上禁用冲刺', 'boolean', false, { visible: 'mwk' }), // 配置车上冲刺以控制夜魂消耗。
    field(`${p}mwkJumpFlySprintCount`, '跳飞前额外冲刺次数', 'number', 0, { ...integer, min: 0, visible: 'jump', help: '0 表示不使用额外冲刺跳飞。' }), // 配置每次上车后的额外冲刺次数。
  ] }, // 结束赶路设置。
  { id: 'cycle', title: '执行周期', description: '按分界时间计算周期内第几天，匹配执行序号时才运行。', fields: [ // 配置周期执行条件。
    field(`${p}taskCycleConfig.enable`, '启用执行周期', 'boolean', false), // 配置执行周期开关。
    field(`${p}taskCycleConfig.boundaryTime`, '分界时间', 'number', 0, { ...integer, min: 0, max: 23, unit: '时', help: '例如 4 表示凌晨 4 点前属于前一天。' }), // 限制有效的小时边界。
    field(`${p}taskCycleConfig.isBoundaryTimeBasedOnServerTime`, '分界时间参考服务器时区', 'boolean', false, { help: '关闭时使用运行 BetterGI 的电脑本地时间。' }), // 配置周期边界采用的时区。
    field(`${p}taskCycleConfig.cycle`, '周期天数', 'number', 1, { ...integer, min: 1, unit: '天' }), // 配置正整数周期长度。
    field(`${p}taskCycleConfig.index`, '执行序号', 'number', 1, { ...integer, min: 1, help: '填写周期内第几天执行，不得大于周期天数。' }), // 配置周期中的执行日。
  ] }, // 结束执行周期配置。
  { id: 'skip', title: '完成任务跳过', fields: [ // 配置已经完成任务的跳过条件。
    field(`${p}taskCompletionSkipRuleConfig.enable`, '跳过已完成任务', 'boolean', false), // 配置完成任务跳过开关。
    field(`${p}taskCompletionSkipRuleConfig.skipPolicy`, '跳过策略', 'string', 'GroupPhysicalPathSkipPolicy', { options: [{ value: 'GroupPhysicalPathSkipPolicy', label: '配置组且物理路径相同跳过' }, { value: 'PhysicalPathSkipPolicy', label: '物理路径相同跳过' }, { value: 'SameNameSkipPolicy', label: '同类型同名跳过' }] }), // 保持原生策略标识符。
    field(`${p}taskCompletionSkipRuleConfig.boundaryTime`, '分界时间', 'number', 4, { ...integer, unit: '时', help: '0–23 为分界小时；-1 等超出范围的值表示不启用分界时间。' }), // 保留禁用分界的特殊数值语义。
    field(`${p}taskCompletionSkipRuleConfig.isBoundaryTimeBasedOnServerTime`, '分界时间参考服务器时区', 'boolean', false), // 配置跳过规则使用的时区。
    field(`${p}taskCompletionSkipRuleConfig.lastRunGapSeconds`, '上一次执行间隔', 'number', -1, { ...integer, unit: '秒', help: '负数表示不启用执行间隔判断。' }), // 保留负数禁用执行间隔的语义。
    field(`${p}taskCompletionSkipRuleConfig.referencePoint`, '间隔计算参考时间', 'string', 'EndTime', { options: [{ value: 'StartTime', label: '开始时间' }, { value: 'EndTime', label: '结束时间' }] }), // 配置开始或结束时间基准。
  ] }, // 结束完成任务跳过配置。
  { id: 'priority', title: '优先执行其他配置组', fields: [ // 配置当前组之前需要执行的配置组。
    field(`${p}preExecutionPriorityConfig.enabled`, '启用优先执行', 'boolean', false), // 配置优先执行开关。
    field(`${p}preExecutionPriorityConfig.groupNames`, '优先配置组名称', 'string', '', { help: '多个配置组名称使用英文逗号分隔。' }), // 保持原生组名文本格式。
    field(`${p}preExecutionPriorityConfig.maxRetryCount`, '失败重试次数', 'number', 1, { ...integer, min: 0 }), // 配置优先任务失败重试次数。
  ] }, // 结束优先执行配置。
  { id: 'fight', title: '自动战斗', fields: [ // 配置自动战斗策略与通用行为。
    field(`${p}autoFightEnabled`, '启用自动战斗配置', 'boolean', true, { help: '开启时同时启用地图追踪行走配置。' }), // 与原生自动启用行走配置的行为保持一致。
    field(`${f}strategyName`, '战斗策略', 'string', '根据队伍自动选择', { dynamicOptions: 'combatStrategies', help: '来自 BetterGI 的自动战斗目录，展开列表时刷新。' }), // 使用服务端提供的策略名称。
    field(`${f}actionSchedulerByCd`, '按技能冷却优化出招', 'string', '', { help: '例如：白术;钟离,12;，角色名后可用英文逗号指定冷却秒数。' }), // 保持原生技能调度字符串。
    field(`${f}timeout`, '自动战斗超时', 'number', 120, { ...integer, min: 0, unit: '秒' }), // 配置战斗持续时间限制。
    field(`${f}swimmingEnabled`, '战斗中检测游泳', 'boolean', true, { help: '先返回战斗节点，失败后前往七天神像。' }), // 配置战斗中的落水处理。
  ] }, // 结束自动战斗通用配置。
  { id: 'finish', title: '战斗结束检测', fields: [ // 配置完整的原生战斗结束检测界面。
    field(`${f}fightFinishDetectEnabled`, '检测战斗结束', 'boolean', true), // 配置战斗结束检测开关。
    field(`${d}fastCheckEnabled`, '更快触发战斗结束检查', 'boolean', false), // 配置快速检查开关。
    field(`${d}fastCheckParams`, '快速检查参数', 'string', '', { help: '填写秒数或角色名，多项使用英文分号分隔，例如 5;白术;。' }), // 保持快速检查参数的原生格式。
    field(`${d}checkAfterSwitchAvatar`, '切人后执行结束检查', 'boolean', false, { help: '目前仅 JSON 战斗策略生效。' }), // 配置切人后的检查时机。
    field(`${d}skipFightEndCheckWhenEnemyVisible`, '敌人可见时跳过结束检查', 'boolean', false, { help: '与旋转寻找敌人位置互斥。' }), // 避免与旋转寻敌同时启用。
    field(`${d}blockCheckBeforeBattleSeconds`, '开战后阻断结束检查', 'number', 0, { min: 0, max: 10, unit: '秒', help: '0 表示不阻断。' }), // 配置开战后的检查保护时间。
    field(`${d}paimonEndCheckEnabled`, '派蒙辅助检测', 'boolean', false), // 使用配置模型中的真实默认值。
    field(`${d}paimonEndCheckDelay`, '派蒙检测延时', 'number', 0.2, { min: 0.05, max: 0.4, unit: '秒', visible: 'paimon' }), // 使用原生派蒙检测范围。
    field(`${d}rotateFindEnemyEnabled`, '旋转寻找敌人位置', 'boolean', false, { help: '实验性功能；与敌人可见时跳过结束检查互斥。' }), // 配置旋转寻敌开关。
    field(`${d}rotaryFactor`, '旋转速度因子', 'number', 12, { ...integer, min: 1, max: 13, visible: 'rotate' }), // 配置原生旋转速度范围。
    field(`${d}checkBeforeBurst`, '释放元素爆发前检查', 'boolean', false, { visible: 'rotate' }), // 仅在旋转寻敌开启时显示。
    field(`${d}isFirstCheck`, '开战时尝试面向敌人', 'boolean', false, { visible: 'rotate' }), // 配置开战面向敌人的行为。
    field(`${d}checkEndDelay`, '检查战斗结束的延时', 'string', '0.4;钟离,1.4;', { help: '单位秒；可指定角色，例如 0.4;钟离,1.4;。' }), // 保持含角色覆盖的延时字符串。
    field(`${d}beforeDetectDelay`, '按键触发后检查延时', 'string', '0.4', { numericString: true, min: 0, unit: '秒', help: '过大可能真的打开队伍配置界面。' }), // 保持原生字符串延时类型。
  ] }, // 结束战斗结束检测配置。
  { id: 'vision', title: '战斗中视觉识别', fields: [ // 配置战斗中的持续索敌。
    field(`${f}enableCombatTargeting`, '战斗中持续索敌', 'boolean', false), // 配置战斗中持续面向敌人的行为。
    field(`${f}lockLostWaitTime`, '脱锁等待时间', 'number', 0.5, { min: 0, unit: '秒' }), // 配置敌人不可见后的等待时间。
    field(`${f}damageNumberRecognitionMode`, '伤害数字识别模式', 'number', 2, { ...integer, options: [{ value: 0, label: '禁用' }, { value: 1, label: 'OCR 识别' }, { value: 2, label: '颜色识别' }] }), // 按原生数字枚举保存识别模式。
    field(`${f}targetingDetectionInterval`, '索敌识别间隔', 'number', 50, { ...integer, min: 0, unit: '毫秒' }), // 配置索敌识别时间间隔。
    field(`${f}drawRecognitionResults`, '绘制识别结果位置', 'boolean', true), // 配置识别结果的遮罩显示。
  ] }, // 结束视觉识别配置。
  { id: 'guardian', title: '盾奶位技能', fields: [ // 配置战斗中的盾奶位技能行为。
    field(`${f}guardianAvatar`, '盾奶位角色编号', 'string', '', { options: avatarOptions, help: '不指定时关闭此功能。' }), // 配置盾奶位在队伍中的编号。
    field(`${f}guardianCombatSkip`, '禁用该角色策略并自动释放元素战技', 'boolean', false, { disabledWhen: 'noGuardian' }), // 配置盾奶位元素战技自动释放。
    field(`${f}burstEnabled`, '自动释放元素爆发', 'boolean', false, { disabledWhen: 'noGuardian' }), // 配置盾奶位元素爆发自动释放。
    field(`${f}guardianAvatarHold`, '盾奶位元素战技长按', 'boolean', false, { disabledWhen: 'noGuardian' }), // 配置盾奶位技能长按。
  ] }, // 结束盾奶位配置。
  { id: 'pickup', title: '战斗后拾取', fields: [ // 配置战斗后的原生拾取动作。
    field(`${f}pickDropsAfterFightEnabled`, '扫描掉落物光柱', 'boolean', true), // 配置战后光柱扫描。
    field(`${f}pickDropsAfterFightSeconds`, '光柱扫描最大时长', 'number', 15, { ...integer, min: 0, unit: '秒', visible: 'pickDrops' }), // 配置光柱扫描时长。
    field(`${f}kazuhaPickupEnabled`, '使用万叶或琴聚集材料', 'boolean', true), // 配置聚集掉落物的角色动作。
    field(`${f}qinDoublePickUp`, '二次拾取', 'boolean', false, { visible: 'kazuha' }), // 配置琴和万叶的二次拾取。
    field(`${f}expBasedPickupEnabled`, '按精英怪经验值判断拾取', 'boolean', false), // 配置经验值辅助判断拾取。
    field(`${f}battleThresholdForLoot`, '拾取战斗人次阈值', 'number', null, { ...integer, nullable: true, help: '可留空；仅填写不小于 2 的值时生效。' }), // 保留原生可空整数阈值。
    field(`${f}onlyPickEliteDropsMode`, '只拾取精英掉落模式', 'string', 'Closed', { options: [{ value: 'Closed', label: '关闭功能' }, { value: 'AllowAutoPickupForNonElite', label: '非精英允许自动拾取' }, { value: 'DisableAutoPickupForNonElite', label: '非精英关闭自动拾取' }], help: '需要路径文件支持区分怪物拾取。' }), // 配置精英掉落拾取策略。
    field(`${f}kazuhaPartyName`, '万叶拾取队伍名', 'string', '', { help: '战斗队伍没有万叶时，切换到此队伍拾取。' }), // 配置战后切换的队伍名称。
  ] }, // 结束战斗后拾取配置。
  { id: 'food', title: '自动吃食物', description: '供 JS 脚本调用增益类料理；名称不带“美味的”等前缀。', fields: [ // 仅暴露原生组设置中的三个料理名称。
    field(`${p}autoEatConfig.defaultAtkBoostingDishName`, '默认攻击类料理', 'string', '炸萝卜丸子', { nullable: true, help: '脚本 foodEffectType 为 1 时使用。' }), // 配置攻击类料理名称。
    field(`${p}autoEatConfig.defaultAdventurersDishName`, '默认冒险类料理', 'string', null, { nullable: true, help: '脚本 foodEffectType 为 2 时使用。' }), // 配置冒险类料理名称。
    field(`${p}autoEatConfig.defaultDefBoostingDishName`, '默认防御类料理', 'string', null, { nullable: true, help: '脚本 foodEffectType 为 3 时使用。' }), // 配置防御类料理名称。
  ] }, // 结束料理配置。
  { id: 'shell', title: 'Shell 执行配置', description: '关闭覆盖开关时使用 BetterGI 的默认 Shell 配置。', fields: [ // 配置本组已有 Shell 任务的执行选项。
    field('enableShellConfig', '覆盖 Shell 执行配置', 'boolean', false), // 配置本组 Shell 覆盖开关。
    field('shellConfig.disable', '禁用 Shell 任务', 'boolean', false, { help: '开启时跳过本组 Shell 任务。' }), // 配置跳过 Shell 任务。
    field('shellConfig.timeout', 'Shell 执行超时', 'number', 60, { ...integer, unit: '秒', help: '小于或等于 0 时不等待命令返回。' }), // 保留原生不等待命令的超时语义。
    field('shellConfig.noWindow', '隐藏命令执行窗口', 'boolean', true), // 配置命令窗口可见性。
    field('shellConfig.output', '在日志中记录命令输出', 'boolean', true), // 配置成功命令的输出记录。
  ] }, // 结束 Shell 配置。
] // 结束全部分区。
export const groupSettingFields = groupSettingSections.flatMap(section => section.fields) // 提供供前后端审核使用的完整字段清单。
const knownFields = new Map(groupSettingFields.map(item => [item.path, item])) // 建立路径白名单以禁止写入任意字段。
const isObject = value => value !== null && typeof value === 'object' && !Array.isArray(value) // 只接受普通配置对象的形状。
const clone = value => JSON.parse(JSON.stringify(value)) // 配置数据只包含可序列化的 JSON 值。
export const getGroupConfigField = (config, path) => path.split('.').reduce((value, key) => isObject(value) && Object.hasOwn(value, key) ? value[key] : undefined, config) // 安全读取配置叶子值。
const setField = (config, path, value) => { // 仅在内部对白名单路径执行赋值。
  const parts = path.split('.') // 将路径拆成已知的层级。
  const leaf = parts.pop() // 获取需要写入的叶子名称。
  let current = config // 从配置根节点开始下降。
  for (const key of parts) { // 逐级补齐缺失的配置对象。
    if (!Object.hasOwn(current, key) || !isObject(current[key])) current[key] = {} // 避免访问继承属性并修复缺失对象。
    current = current[key] // 继续访问下一层配置。
  } // 结束路径节点遍历。
  current[leaf] = value // 写入指定叶子且不改动同级字段。
} // 结束内部赋值函数。
export const createGroupConfigDraft = rawConfig => { // 为表单创建完整且保留未知字段的独立草稿。
  const draft = isObject(rawConfig) ? clone(rawConfig) : {} // 深拷贝原始数据以隔离编辑和服务器快照。
  if (getGroupConfigField(draft, `${p}recoverTiming`) == null) setField(draft, `${p}recoverTiming`, getGroupConfigField(draft, `${p}onlyInTeleportRecover`) === true ? 1 : 0) // 仅缺少新枚举时迁移旧回复布尔值。
  for (const item of groupSettingFields) if (getGroupConfigField(draft, item.path) === undefined) setField(draft, item.path, item.default) // 仅为缺失叶子补齐原生默认值。
  return draft // 返回可编辑的独立配置快照。
} // 结束草稿创建函数。
const equal = (left, right) => JSON.stringify(left) === JSON.stringify(right) // 比较包括空值和旧版异常值在内的 JSON 叶子。
const isFiniteNumber = value => typeof value === 'number' && Number.isFinite(value) // 严格识别数字而不将历史字符串或空值隐式转换。
const decimalNumber = /^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$/ // 与后端统一接受十进制小数和指数表示，排除进制前缀及下划线。
export const buildGroupConfigPatch = (originalDraft, draft) => { // 生成只包含改变过的已知叶子的嵌套补丁。
  const patch = {} // 未修改任何已知字段时返回空对象。
  for (const item of groupSettingFields) { // 只遍历明确开放编辑的配置叶子。
    const value = getGroupConfigField(draft, item.path) // 获取当前草稿值。
    if (value !== undefined && !equal(getGroupConfigField(originalDraft, item.path), value)) setField(patch, item.path, value) // 排除未知字段与未改变的默认值。
  } // 结束补丁叶子收集。
  return patch // 返回最小嵌套补丁。
} // 结束补丁创建函数。
export const updateGroupConfigField = (draft, path, value) => { // 返回包含原生联动结果的新草稿，不直接修改调用者对象。
  const next = clone(draft) // 深拷贝以适配组件双向绑定的不可变更新。
  if (!knownFields.has(path)) return next // 忽略非白名单字段更新。
  setField(next, path, value) // 写入用户修改的配置值。
  if (path === `${p}autoFightEnabled` && value === true) setField(next, `${p}enabled`, true) // 开启自动战斗时同时开启地图追踪覆盖。
  if (path === `${d}rotateFindEnemyEnabled` && value === true) setField(next, `${d}skipFightEndCheckWhenEnemyVisible`, false) // 启用旋转寻敌时关闭互斥跳过检查。
  if (path === `${d}skipFightEndCheckWhenEnemyVisible` && value === true) setField(next, `${d}rotateFindEnemyEnabled`, false) // 启用跳过检查时关闭互斥旋转寻敌。
  const distance = getGroupConfigField(next, `${p}distance`) // 读取联动所用的赶路临界距离。
  if ([`${p}distance`, `${p}approachStopDistance`, `${p}mwkJumpFlyDistance`].includes(path) && isFiniteNumber(distance)) { // 仅在距离相关字段发生有效变化时联动。
    const approach = getGroupConfigField(next, `${p}approachStopDistance`) // 保留历史停车距离的原始类型供后续校验。
    const jump = getGroupConfigField(next, `${p}mwkJumpFlyDistance`) // 保留历史跳飞距离的原始类型供后续校验。
    if (isFiniteNumber(approach) && approach > distance) setField(next, `${p}approachStopDistance`, distance) // 仅对有效数值执行停车距离联动。
    if (isFiniteNumber(jump) && jump <= distance) setField(next, `${p}mwkJumpFlyDistance`, distance + 1) // 仅对有效数值执行跳飞距离联动。
  } // 结束距离联动处理。
  return next // 返回独立的新草稿。
} // 结束带联动的字段更新。
export const validateGroupConfigPatch = (originalDraft, draft) => { // 只验证本次修改及其关联约束，避免旧字段阻止无关设置保存。
  const errors = {} // 用字段路径保存可直接显示的中文错误。
  const changed = path => !equal(getGroupConfigField(originalDraft, path), getGroupConfigField(draft, path)) // 判断字段是否在本次编辑中改变。
  for (const item of groupSettingFields) { // 按白名单执行数据类型和枚举校验。
    if (!changed(item.path)) continue // 保留没有改动的历史值和未来版本值。
    const value = getGroupConfigField(draft, item.path) // 读取需要校验的当前值。
    if (item.nullable && value === null) continue // 明确可空的字段允许保存空值。
    if (typeof value !== item.type || (item.type === 'number' && !Number.isFinite(value))) { errors[item.path] = `${item.label}的值类型不正确`; continue } // 拒绝类型错误和非有限数字。
    if (item.options && !item.options.some(option => option.value === value)) errors[item.path] = `请选择有效的${item.label}` // 校验固定枚举而不限制动态策略名称。
    if (item.integer && (!Number.isInteger(value) || value < -2147483648 || value > 2147483647)) errors[item.path] = `${item.label}必须是有效的整数` // 对齐原生有符号整数范围。
    if (item.type === 'number' && item.min !== undefined && value < item.min) errors[item.path] = `${item.label}不能小于 ${item.min}` // 校验数值下界。
    if (item.type === 'number' && item.max !== undefined && value > item.max) errors[item.path] = `${item.label}不能大于 ${item.max}` // 校验数值上界。
    if (item.numericString && value !== '' && (!decimalNumber.test(value.trim()) || !Number.isFinite(Number(value)) || Number(value) < (item.min ?? 0))) errors[item.path] = `${item.label}请填写非负数字或留空` // 与后端统一十进制格式且不改变字符串序列化类型。
    if (item.hourString && value !== '' && (!/^\d{1,2}$/.test(value) || Number(value) > 23)) errors[item.path] = '请填写 0–23 的小时，或留空' // 验证原生单小时字符串。
  } // 结束单字段校验。
  const relations = [ // 集中定义需要两侧保持数值类型的原生关联约束。
    { left: `${p}taskCycleConfig.index`, right: `${p}taskCycleConfig.cycle`, error: `${p}taskCycleConfig.index`, message: '执行序号不能大于周期天数' }, // 验证执行序号属于当前周期。
    { left: `${p}approachStopDistance`, right: `${p}distance`, error: `${p}approachStopDistance`, message: '接近停车距离不能大于赶路临界距离' }, // 验证停车距离不大于临界距离。
    { left: `${p}distance`, right: `${p}mwkJumpFlyDistance`, strict: true, error: `${p}mwkJumpFlyDistance`, message: '跳飞启用距离必须大于赶路临界距离' }, // 验证跳飞距离严格大于临界距离。
  ] // 结束原生数值关联规则。
  for (const relation of relations) { // 只检查当前修改会影响的关联配置。
    if (!changed(relation.left) && !changed(relation.right)) continue // 无关历史异常不影响其他配置保存。
    const left = getGroupConfigField(draft, relation.left) // 保留关联左侧字段的实际类型。
    const right = getGroupConfigField(draft, relation.right) // 保留关联右侧字段的实际类型。
    if (!isFiniteNumber(left)) errors[relation.left] = `${knownFields.get(relation.left).label}必须是有效数字` // 将历史空值或字符串错误定位到对应字段。
    if (!isFiniteNumber(right)) errors[relation.right] = `${knownFields.get(relation.right).label}必须是有效数字` // 拒绝被隐式转换为数值的历史配置。
    if (isFiniteNumber(left) && isFiniteNumber(right) && (left > right || (relation.strict && left === right))) errors[relation.error] = relation.message // 仅对真实数值执行大小比较。
  } // 结束受当前编辑影响的关联字段校验。
  const rotate = `${d}rotateFindEnemyEnabled` // 定义旋转寻敌的互斥路径。
  const skip = `${d}skipFightEndCheckWhenEnemyVisible` // 定义可见敌人跳过检查的互斥路径。
  if ((changed(rotate) || changed(skip)) && getGroupConfigField(draft, rotate) === true && getGroupConfigField(draft, skip) === true) errors[skip] = '敌人可见时跳过检查与旋转寻找敌人不能同时开启' // 防止提交同时开启的互斥配置。
  return errors // 返回可以直接展示到表单项的错误集合。
} // 结束配置补丁校验。
export const isGroupFieldVisible = (item, draft) => { // 与原生组设置保持条件显隐一致。
  const avatar = getGroupConfigField(draft, `${p}hurryOnAvatar`) // 获取当前赶路角色。
  const mwk = ['自动', '玛薇卡'].includes(avatar) // 判断是否允许显示玛薇卡相关配置。
  const rules = { mwk, jump: mwk && getGroupConfigField(draft, `${p}mwkJumpFlyEnabled`) === true, jumpInterval: ['自动', '玛薇卡', '闲云'].includes(avatar), walk: ['自动', '玛薇卡', '希诺宁'].includes(avatar), approach: ['自动', '玛薇卡', '希诺宁', '桑多涅', '恰斯卡', '伊法', '流浪者', '夜兰'].includes(avatar), paimon: getGroupConfigField(draft, `${d}paimonEndCheckEnabled`) === true, rotate: getGroupConfigField(draft, `${d}rotateFindEnemyEnabled`) === true, pickDrops: getGroupConfigField(draft, `${f}pickDropsAfterFightEnabled`) === true, kazuha: getGroupConfigField(draft, `${f}kazuhaPickupEnabled`) === true } // 集中声明原生显隐条件。
  return !item.visible || rules[item.visible] === true // 未定义条件的字段始终可见。
} // 结束字段可见性计算。
