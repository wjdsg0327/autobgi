// 锄地一条龙看板的字段规范化与格式化纯函数，供 AutoHoeingOneDragon.vue 集中复用。
export const statusOptions = [ // 后端状态的中文显示名称。
  { value: 'available', label: '可运行' }, // 可立即运行的路线。
  { value: 'cooling', label: '冷却中' }, // 仍在冷却周期内的路线。
  { value: 'unrecorded', label: '未运行' }, // 尚无有效运行记录的路线。
  { value: 'invalid', label: '异常' } // 数据无法解析但路线仍被保留。
]; // 状态选项结束。
export const regionOrder = ['蒙德', '璃月', '稻妻', '须弥', '枫丹', '纳塔', '挪德卡莱', '至冬', '未知地区']; // 固定地区显示顺序并覆盖全部路线字母映射。

export function pick(object, keys) { // 从多个兼容字段名称中读取第一个存在值。
  for (const key of keys) if (object && object[key] !== undefined && object[key] !== null) return object[key]; // 保留零值和空数组等合法结果。
  return undefined; // 没有任何候选字段时返回空值。
} // 兼容字段读取结束。
export function accountValue(item) { return typeof item === 'string' ? item : String(pick(item, ['name', 'account', 'profile', 'id']) || ''); } // 统一账户值。
export function accountLabel(item, value) { return typeof item === 'string' ? item : String(pick(item, ['label', 'displayName', 'name', 'account', 'profile']) || value); } // 统一账户显示名称。
export function routeKey(route) { return String(pick(route, ['key', 'routeKey', 'id', 'path']) || ''); } // 读取路线稳定键。
export function routeName(route) { return String(pick(route, ['name', 'routeName', 'title']) || routeKey(route) || '未命名路线'); } // 读取路线显示名。
export function routeGroup(route) { return String(pick(route, ['executionGroup', 'execution_group', 'pathGroup', 'path_group', 'group']) || ''); } // 优先读取调试结果中的实际执行组。
export function routeSourceGroup(route) { return String(pick(route, ['sourceGroup', 'source_group']) || ''); } // 读取原始 pathing 来源文件夹。
export function routeRegion(route) { return String(pick(route, ['region', 'area']) || ''); } // 读取地区名称。
export function routeTags(route) { return stringArray(pick(route, ['tags', 'tag'])); } // 读取路线标签。
export function routeStatus(route) { const value = String(pick(route, ['status', 'state']) || '').toLowerCase(); return ['available', 'cooling', 'unrecorded', 'invalid'].includes(value) ? value : (value === 'ready' ? 'available' : 'invalid'); } // 将未知状态归入异常以便用户发现。
export function routeCanRun(route) { const value = pick(route, ['canRun', 'can_run']); if (value !== undefined && value !== null) return Boolean(value); const status = routeStatus(route); return status === 'available' || status === 'unrecorded'; } // 兼容新旧接口并按脚本规则判断是否可执行。
export function routeExpected(route) { return durationValue(pick(route, ['expectedDuration', 'estimatedDuration', 'expectedSeconds', 'duration'])); } // 读取预计耗时秒数。
export function routeAverage(route) { const value = pick(route, ['averageDuration', 'avgDuration', 'averageSeconds']); return value === undefined || value === null ? null : durationValue(value); } // 读取平均耗时秒数。
export function routeRecent(route) { const value = pick(route, ['recentDuration', 'lastDuration', 'recentSeconds']); return value === undefined || value === null ? null : durationValue(value); } // 读取最近耗时秒数。
export function routeRuns(route) { const value = Number(pick(route, ['runCount', 'runs', 'count']) || 0); return Number.isFinite(value) ? value : 0; } // 读取运行次数。
export function routeMora(route) { const value = Number(pick(route, ['estimatedMora', 'expectedMora', 'mora', 'estimatedIncome', 'income']) || 0); return Number.isFinite(value) ? value : 0; } // 读取路线预计摩拉。
export function cooldownValue(route) { const explicit = pick(route, ['cooldownAt', 'cooldownEndsAt', 'cooldownUntil', 'cooldownEnd', 'cooldown_end']); if (explicit !== undefined && explicit !== null && explicit !== '') return toMillis(explicit); if (routeStatus(route) === 'unrecorded' || routeStatus(route) === 'invalid') return 0; return toMillis(pick(route, ['cdTime'])); } // 读取有效路线冷却结束时间并隐藏 1970 哨兵。
export function routeMonsters(route) { return namedValues(pick(route, ['monsters', 'monsterDetails', 'monster'])); } // 读取怪物描述数组。
export function routeLoot(route) { return namedValues(pick(route, ['loot', 'pickups', 'items', 'pickupItems'])); } // 读取拾取物数组。
export function stringArray(value) { if (Array.isArray(value)) return value.map((item) => typeof item === 'string' ? item : String(pick(item, ['name', 'label', 'value']) || '')).filter(Boolean); if (typeof value === 'string') return value.split(/[,，、|]/).map((item) => item.trim()).filter(Boolean); return []; } // 兼容字符串、数组和对象标签。
export function namedValues(value) { // 将对象映射或数组统一转换为名称和数量数组。
  if (Array.isArray(value)) return value.map((item) => typeof item === 'string' ? { name: item, count: 1, type: '', mora: 0 } : { name: String(pick(item, ['name', 'label', 'item', 'monster']) || '未知'), count: numberValue(pick(item, ['count', 'quantity', 'num', 'value']), 0), type: String(pick(item, ['type', 'kind', 'category']) || ''), mora: numberValue(pick(item, ['expectedMora', 'mora', 'income']), 0) }).filter((item) => item.name); // 处理后端明细数组。
  if (value && typeof value === 'object') return Object.entries(value).map(([name, raw]) => ({ name, count: typeof raw === 'object' ? numberValue(pick(raw, ['count', 'quantity', 'num', 'value']), 0) : numberValue(raw, 0), type: typeof raw === 'object' ? String(pick(raw, ['type', 'kind', 'category']) || '') : '', mora: typeof raw === 'object' ? numberValue(pick(raw, ['expectedMora', 'mora', 'income']), 0) : 0 })).filter((item) => item.name); // 处理名称到数量的映射。
  return []; // 没有明细时返回空数组。
} // 明细规范化结束。
export function uniqueSorted(values) { return [...new Set(values.map((item) => String(item).trim()).filter(Boolean))].sort((a, b) => a.localeCompare(b, 'zh-CN')); } // 生成稳定排序选项。
export function numberValue(value, fallback = 0) { const result = Number(value); return Number.isFinite(result) ? result : fallback; } // 安全转换数字。
export function durationValue(value) { if (value === null || value === undefined || value === '') return 0; if (typeof value === 'number') return value > 100000 ? value / 1000 : value; const text = String(value).trim(); const clock = text.match(/^(?:(\d+)h)?\s*(?:(\d+)m)?\s*(?:(\d+)s)?$/i); if (clock && (clock[1] || clock[2] || clock[3])) return Number(clock[1] || 0) * 3600 + Number(clock[2] || 0) * 60 + Number(clock[3] || 0); const result = Number(text); return Number.isFinite(result) ? (result > 100000 ? result / 1000 : result) : 0; } // 支持秒数、毫秒数及 h/m/s 字符串。
export function toMillis(value) { if (value === null || value === undefined || value === '') return 0; if (typeof value === 'number') return value < 100000000000 ? value * 1000 : value; const text = String(value).trim(); if (/^\d+(?:\.\d+)?$/.test(text)) return toMillis(Number(text)); const local = text.replace(/^(\d{4})\/(\d{1,2})\/(\d{1,2})\s+/, '$1-$2-$3T'); const result = Date.parse(local); return Number.isFinite(result) ? result : 0; } // 兼容本地日期、ISO 日期和时间戳。
export function formatDate(value) { const millis = typeof value === 'number' ? value : toMillis(value); if (!millis) return '时间未知'; return new Date(millis).toLocaleString('zh-CN', { hour12: false }); } // 使用浏览器本地格式显示日期。
export function formatDuration(seconds) { const value = numberValue(seconds, 0); if (value <= 0) return '—'; const total = Math.round(value); const hours = Math.floor(total / 3600); const minutes = Math.floor((total % 3600) / 60); const secs = total % 60; if (hours) return `${hours}小时${minutes}分`; if (minutes) return `${minutes}分${secs ? `${secs}秒` : ''}`; return `${secs}秒`; } // 以易读中文显示耗时。
export function formatMora(value) { const amount = numberValue(value, 0); return `${Math.round(amount).toLocaleString('zh-CN')} 摩拉`; } // 统一摩拉千分位格式。
export function numberText(value) { return numberValue(value, 0).toLocaleString('zh-CN'); } // 统一数字千分位格式。
export function statusLabel(status) { return statusOptions.find((item) => item.value === status)?.label || '异常'; } // 读取状态中文标签。
export function cooldownText(route, now) { const remaining = Math.max(0, cooldownValue(route) - now); if (!remaining) return '已可运行'; const total = Math.ceil(remaining / 1000); const hours = Math.floor(total / 3600); const minutes = Math.floor((total % 3600) / 60); const seconds = total % 60; return `剩余 ${hours ? `${hours}小时` : ''}${minutes ? `${minutes}分` : ''}${seconds || (!hours && !minutes) ? `${seconds}秒` : ''}`; } // 倒计时只依赖调用方传入的服务端校准时间。
export function prettyJson(value) { if (value === undefined || value === null) return '暂无数据'; try { return JSON.stringify(value, null, 2); } catch { return String(value); } } // 折叠详情安全序列化。
export function errorText(value) { return value?.response?.data?.msg || value?.response?.data?.error || value?.msg || value?.error || value?.message || '读取失败，请稍后重试'; } // 兼容 Axios 和后端业务错误。
export function unwrap(response) { if (response?.status && response.status !== 'success') throw new Error(response.msg || response.error || '读取失败'); return response?.data ?? response; } // 解包统一成功响应。
