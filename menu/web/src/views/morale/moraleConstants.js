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

export const INCOME_CATEGORY_META = [
  { key: 'monster', label: '击杀怪物奖励', unit: '只', color: '#7b69b6' },
  { key: 'chest', label: '宝箱', unit: '次', color: '#c79a3b' },
  { key: 'task', label: '任务', unit: '次', color: '#4f7e9e' },
  { key: 'exploration', label: '探索', unit: '次', color: '#67aaa8' },
  { key: 'other', label: '其他收益', unit: '次', color: '#8fa1b2' }
]
