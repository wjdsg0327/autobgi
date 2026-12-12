export const fishingStatusMeta = { ready: { label: '已刷新', color: '#31a78a' }, cooling: { label: '冷却中', color: '#eba64a' }, unrecorded: { label: '无记录', color: '#98a5bc' }, invalid: { label: '记录异常', color: '#dc6e84' } }; // 统一图表与列表的状态文案和配色。
export const normalizeFishingText = (value) => String(value ?? '').normalize('NFKC').replaceAll('花锵', '花鳉').replaceAll('錆假龙', '锖假龙').replaceAll('流纹京紫鲽鱼', '流纹京紫蝶鱼').toLocaleLowerCase(); // 兼容脚本中的鱼名错字，綦假龙作为独立鱼种保留。
export const fishingSlotStatus = (slot, now) => slot?.status === 'cooling' && Number.isFinite(slot.readyAt) && now >= slot.readyAt ? 'ready' : slot?.status || 'unrecorded'; // 使用服务端恢复时间处理倒计时边界。
export function fishingSummary(points, now) { // 按当前点位的两个独立时段统计。
  const result = { total: points.length, ready: 0, cooling: 0, unrecorded: 0, invalid: 0 }; // 历史点位由调用方独立提供。
  for (const point of points) for (const time of ['daytime', 'nighttime']) result[fishingSlotStatus(point[time], now)] += 1; // 每个昼夜记录分别计数。
  return result; // 返回点位总数和时段计数。
} // 结束状态汇总。
export function filterFishingPoints(points, filters, materials, now) { // 看板筛选仅影响展示，不生成运行配置。
  const query = normalizeFishingText(filters.search).trim(); // 搜索忽略首尾空白和常见异体字。
  const materialFish = materials.find((item) => item.name === filters.material)?.fish || []; // 获取目标物品需要的鱼类。
  return points.filter((point) => { // 所有不同维度的筛选同时生效。
    const fish = (point.fish || []).map(normalizeFishingText); // 使用副本匹配鱼名，保留原始点位数据。
    if (query && !normalizeFishingText([point.key, point.area, point.name, point.routeType, ...point.fish, ...point.baits].join(' ')).includes(query)) return false; // 支持地点、鱼类和鱼饵的统一搜索。
    if (filters.area && point.area !== filters.area) return false; // 精确匹配地区。
    if (filters.fish && !fish.includes(normalizeFishingText(filters.fish))) return false; // 鱼名匹配支持兼容写法。
    if (filters.bait && !point.baits.includes(filters.bait)) return false; // 按钓点可用鱼饵筛选。
    if (filters.material && !materialFish.some((name) => fish.includes(normalizeFishingText(name)))) return false; // 兑换目标匹配任意一种所需鱼。
    if (filters.status && !['daytime', 'nighttime'].some((time) => fishingSlotStatus(point[time], now) === filters.status)) return false; // 任一昼夜时段符合条件即可显示该点。
    return true; // 当前点位满足全部条件。
  }); // 结束筛选并保持脚本原始顺序。
} // 结束点位筛选。
export function fishingPeriodSeries(points, now) { // 将筛选后的点位转为白天和夜晚的独立状态分布。
  return [{ key: 'daytime', name: '白天' }, { key: 'nighttime', name: '夜晚' }].map((period) => ({ ...period, data: Object.entries(fishingStatusMeta).map(([status, meta]) => ({ name: meta.label, value: points.filter((point) => fishingSlotStatus(point[period.key], now) === status).length, status, itemStyle: { color: meta.color } })) })); // 每个时段独立计数并保留全部状态及统一配色。
} // 结束昼夜状态汇总。
export function fishingCountdown(slot, now) { // 将服务端恢复时间转为可读倒计时。
  const status = fishingSlotStatus(slot, now); // 跨越恢复边界后立即更新文案。
  if (status !== 'cooling') return fishingStatusMeta[status]?.label || '记录异常'; // 无记录不误报为已刷新。
  const seconds = Math.max(0, Math.ceil((slot.readyAt - now) / 1000)); // 向上取整避免提前显示归零。
  const days = Math.floor(seconds / 86400), hours = Math.floor(seconds % 86400 / 3600), minutes = Math.floor(seconds % 3600 / 60); // 倒计时只显示剩余时长，不重算日历规则。
  return `${days ? `${days}天 ` : ''}${String(hours).padStart(2, '0')}:${String(minutes).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`; // 输出天数及完整时分秒。
} // 结束倒计时格式化。
export function fishingTimestamp(value, timezone) { // 使用服务端报告的时区显示时间。
  if (value === null || value === undefined || !Number.isFinite(value)) return '—'; // 缺少记录时不虚构时间。
  const offset = /^UTC([+-])(\d{2}):(\d{2})$/.exec(timezone || ''); // 支持后端明确的时区偏移格式。
  if (offset || timezone === 'UTC') { // 固定偏移不受浏览器所在时区影响。
    const minutes = offset ? (Number(offset[2]) * 60 + Number(offset[3])) * (offset[1] === '-' ? -1 : 1) : 0; // 将偏移统一换算为分钟。
    return new Date(value + minutes * 60000).toISOString().slice(0, 19).replace('T', ' '); // 显示服务端日期和时间。
  } // 结束固定偏移分支。
  try { return new Intl.DateTimeFormat('zh-CN', { timeZone: timezone || 'UTC', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23' }).format(value); } catch { return new Date(value).toISOString().replace('T', ' ').slice(0, 19) + ' UTC'; } // 兼容标准时区名称并对未知时区明确回退。
} // 结束时间格式化。
export const isFishingSetting = (field) => Boolean(field.name) && !field.name.startsWith('show_info') && field.type !== 'separator'; // 装饰字段只参与分组，不进入可编辑配置。
export const cloneFishingValue = (value) => Array.isArray(value) ? [...value] : value; // 复制数组防止表单原地修改原始设置。
export function fishingSettingValues(schema, settings) { // 缺省字段只在表单中显示默认值。
  return Object.fromEntries(schema.filter(isFishingSetting).map((field) => [field.name, cloneFishingValue(Object.hasOwn(settings, field.name) ? settings[field.name] : field.default ?? (field.type === 'multi-checkbox' ? [] : field.type === 'checkbox' ? false : ''))])); // 保持数组、布尔值和字符串原始类型。
} // 结束表单初值构建。
export function fishingSettingsPatch(schema, baseline, draft) { // 只提交与初次展示值不同的字段。
  return Object.fromEntries(schema.filter(isFishingSetting).filter((field) => JSON.stringify(baseline[field.name]) !== JSON.stringify(draft[field.name])).map((field) => [field.name, cloneFishingValue(draft[field.name])])); // 未改动的默认值和未知字段不写入配置。
} // 结束差量构建。
export function fishingSettingsGroups(schema) { // 按脚本定义顺序识别四个表单区域。
  const groups = []; // 保留当前脚本的字段排列。
  for (const field of schema) { // 依次处理装饰标题和真实字段。
    if (field.name?.startsWith('show_info')) { const label = field.label?.match(/[\[【]([^\]】]+)[\]】]/)?.[1] || field.label || '配置'; groups.push({ key: field.name, label, developer: label.includes('开发者'), fields: [] }); continue; } // 装饰输入框转换为分组标题。
    if (!isFishingSetting(field)) continue; // 分隔线无需额外输入控件。
    if (!groups.length) groups.push({ key: 'basic', label: '基础配置', developer: false, fields: [] }); // 未提供标题的脚本仍然可编辑。
    groups.at(-1).fields.push(field); // 将字段归入最近出现的分组。
  } // 结束字段分组。
  return groups.filter((group) => group.fields.length); // 不显示没有可编辑项的空区域。
} // 结束表单分组。
export function validateFishingSettings(values, schema) { // 提交前验证脚本关键参数。
  for (const field of schema.filter(isFishingSetting)) { // 按字段类型校验可编辑设置。
    const value = values[field.name]; // 读取当前表单值。
    if (field.type === 'multi-checkbox' && (!Array.isArray(value) || value.some((item) => typeof item !== 'string'))) return `${field.label}必须为字符串数组`; // 防止多选被序列化为空格串。
    if (field.type === 'checkbox' && typeof value !== 'boolean') return `${field.label}必须为开关值`; // 保持布尔类型。
    if (field.name.startsWith('time_out') && (typeof value !== 'string' || !/^[1-9]\d*$/.test(value))) return `${field.label}必须为正整数字符串`; // 超时继续使用脚本原来的字符串格式。
  } // 结束基础类型校验。
  const isTimeSet = (value) => value !== undefined && value !== null && value !== '' && value !== '无'; // 零点和零分也是有效设置。
  if (isTimeSet(values.time_kill_hour) !== isTimeSet(values.time_kill_minute)) return '定时停止的小时和分钟必须同时设置或同时选择“无”'; // 避免只设置一项造成脚本忽略。
  return ''; // 空字符串表示校验通过。
} // 结束配置验证。
export function buildFishingPlan(filters, dashboard, schema) { // 将看板筛选转换为可写入脚本配置的运行计划。
  const hasMaterial = Boolean(filters.material); // 兑换目标优先于地区、鱼类和鱼饵，文本和冷却状态仅影响看板。
  const runtimeFilters = { ...filters, search: '', status: undefined, ...(hasMaterial ? { area: undefined, fish: undefined, bait: undefined } : {}) };
  const plannedPoints = filterFishingPoints(dashboard?.points || [], runtimeFilters, dashboard?.materials || [], Date.now()); // 点位预览不依赖配置实例。
  if (schema == null) return { patch: {}, warnings: [], representable: false, plannedPoints }; // 等待读取配置时只提供预览；已读取的空数组仍要校验。

  const fields = new Map(schema.filter(isFishingSetting).map((field) => [field.name, field])); // 只按所选实例实际加载的脚本定义构建写入增量。
  const patch = {}; // 保存将要写入配置组的字段增量。
  const warnings = []; // 收集无法由脚本配置表达的看板条件。
  const setField = (name, value) => { // 仅向当前脚本声明过的字段写入计划值。
    if (!fields.has(name)) { warnings.push(`当前脚本缺少字段 ${name}`); return; } // 不猜测旧版或自定义脚本字段。
    patch[name] = Array.isArray(value) ? [...value] : value; // 复制数组避免计划修改表单草稿。
  }; // 完成字段写入助手。
  const setEmptyChoice = (name) => { // 从脚本实际选项中选择未启用值，兼容无括号旧版本。
    const field = fields.get(name); // 获取需要写入的单选字段。
    if (!field) { warnings.push(`当前脚本缺少字段 ${name}`); return; } // 缺少字段时不猜测写入值。
    const choice = field.options?.find((item) => item === '无(默认)' || item === '无') || (typeof field.default === 'string' && field.default); // 优先使用脚本声明的标准空值。
    if (!choice) { warnings.push(`当前脚本字段 ${name} 没有可用的未选择值`); return; } // 防止保存时被后端枚举校验拒绝。
    patch[name] = choice; // 写入脚本支持的真实字符串。
  }; // 完成未启用选项助手。
  if (filters.search) warnings.push('文本搜索只影响看板显示，不能写入钓鱼脚本筛选'); // 运行脚本没有文本搜索字段。
  if (filters.status) warnings.push('冷却状态只影响看板显示，不能写入钓鱼脚本筛选'); // 运行脚本没有状态筛选字段。
  if (hasMaterial) { // 生成兑换目标优先的脚本设置。
    const materialField = fields.get('path_sort_material'); // 获取脚本兑换目标字段定义。
    const target = normalizeFishingText(filters.material); // 兼容名称中的异体字和大小写。
    const option = materialField?.options?.find((item) => normalizeFishingText(item).includes(target)); // 从脚本原始选项中定位完整值。
    if (!option) warnings.push(`当前脚本没有兑换目标“${filters.material}”`); // 防止写入脚本无法识别的值。
    if (option) setField('path_sort_material', option); // 优先保留脚本声明的完整选项文本。
    else setEmptyChoice('path_sort_material'); // 找不到兑换目标时仅保留可保存的未启用值并显示警告。
    setField('path_sort_area', []); // 清空被兑换目标覆盖的地区筛选。
    setField('path_sort_fish', []); // 清空被兑换目标覆盖的鱼类筛选。
    setField('path_sort_bait', []); // 清空被兑换目标覆盖的鱼饵筛选。
  } else { // 生成地区、鱼类和鱼饵筛选。
    setEmptyChoice('path_sort_material'); // 清除旧兑换目标，避免旧设置继续覆盖新计划。
    setField('path_sort_area', filters.area ? [filters.area] : []); // 单选地区转换为脚本多选数组。
    setField('path_sort_fish', filters.fish ? [filters.fish] : []); // 单选鱼类转换为脚本多选数组。
    setField('path_sort_bait', filters.bait ? [filters.bait] : []); // 单选鱼饵转换为脚本多选数组。
  } // 完成优先级转换。
  setEmptyChoice('path_select'); // 看板计划不使用脚本开发者调试点。
  setEmptyChoice('path_continue'); // 计划从筛选结果的第一个点位开始。
  return { patch, warnings, representable: warnings.length === 0, plannedPoints }; // 返回可审阅的增量和计划点位。
} // 结束运行计划生成。
export const hasFishingChoice = (value) => Boolean(value) && value !== '无(默认)' && value !== '无'; // 识别脚本约定的未选择值。
export function fishingFieldDisabled(name, values) { // 按脚本优先级禁用暂时不生效的筛选。
  const debug = hasFishingChoice(values.path_select), material = hasFishingChoice(values.path_sort_material); // 调试点优先于兑换目标，兑换目标优先于普通筛选。
  if (['path_sort_area', 'path_sort_fish', 'path_sort_bait'].includes(name)) return debug || material; // 只禁用控件并保留原有选择。
  if (name === 'path_sort_material') return debug; // 调试模式绕过兑换目标筛选。
  if (name === 'path_continue') return debug || material || ['path_sort_area', 'path_sort_fish', 'path_sort_bait'].some((key) => values[key]?.length); // 继续点仅在全部点位筛选启用时有意义。
  return name === 'developer_log' || name === 'tsurumi_method' && !values.block_tsurumi; // 不可用调试日志和未启用的鹤观方式不接受修改。
} // 结束字段可用性计算。
