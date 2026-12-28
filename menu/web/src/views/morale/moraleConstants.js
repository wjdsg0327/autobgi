// 摩拉台账页面的分类常量集中在此，避免页面组件重复维护业务规则。

export const ELITE_MONSTER_MORALE_VALUES = [200, 400, 600, 800, 1200, 3000]
export const ELITE_MONSTER_MORALES = new Set(ELITE_MONSTER_MORALE_VALUES)
export const MONSTER_MORALE_TIER_UPPER_LIMIT = 3000

export const MONSTER_TIERS = [
  {
    type: '精英怪',
    single_morale: 0,
    amount_label: '200 / 400 / 600 / 800 / 1200 / 3000',
    description: '单次击杀奖励精确命中固定档位时，统一纳入精英怪收益。'
  },
  {
    type: '小怪',
    single_morale: 0,
    amount_label: '其他击杀奖励',
    description: '除固定精英档位外的其他正数击杀奖励，统一纳入小怪收益。'
  }
]

// 分类颜色在浅色与深色主题中都保持清晰辨识度。
export const INCOME_CATEGORY_META = [
  { key: 'monster', label: '击杀怪物奖励', unit: '只', color: '#8b5cf6' },
  { key: 'chest', label: '宝箱', unit: '次', color: '#d99b26' },
  { key: 'task', label: '任务', unit: '次', color: '#3b82f6' },
  { key: 'exploration', label: '探索', unit: '次', color: '#14b8a6' },
  { key: 'other', label: '其他收益', unit: '次', color: '#64748b' }
]

// 看板统计口径与每日刷新时间使用统一的胶囊选项。
export const SCOPE_OPTIONS = [
  { value: 'today', label: '今天' },
  { value: 'month', label: '本月' },
  { value: 'year', label: '本年' }
]

export const REFRESH_HOUR_OPTIONS = [
  { value: 4, label: '4点刷新' },
  { value: 0, label: '0点自然日' }
]
