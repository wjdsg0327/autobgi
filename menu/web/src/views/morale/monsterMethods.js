// 摩拉台账的怪物收益分类与汇总逻辑，按怪物业务域独立维护。
import {
  ELITE_MONSTER_MORALE_VALUES,
  ELITE_MONSTER_MORALES,
  MONSTER_MORALE_TIER_UPPER_LIMIT
} from './moraleConstants'

export default {
    collectEliteMoraleBreakdown(records) {
      const counts = new Map(ELITE_MONSTER_MORALE_VALUES.map(morale => [morale, 0]))

      // 按汇总备注优先读取 details，只有旧数据缺少明细时才回退到 actions 或 days。
      const consumeMark = mark => {
        if (!mark || typeof mark !== 'object') return
        if (Array.isArray(mark.details) && mark.details.length > 0) {
          mark.details.forEach(detail => {
            const morale = Number(detail?.single_morale || 0)
            const result = this.classifyMonsterReward(0, detail?.action, morale)
            if (result?.type === '精英怪' && counts.has(morale)) {
              counts.set(morale, counts.get(morale) + Number(detail?.count || 0))
            }
          })
          return
        }
        if (Array.isArray(mark.actions) && mark.actions.length > 0) {
          mark.actions.forEach(action => {
            const count = Number(action?.count || 0)
            const totalMorale = Number(action?.morale || 0)
            const averageMorale = count > 0 ? Math.round(totalMorale / count) : 0
            if (averageMorale > MONSTER_MORALE_TIER_UPPER_LIMIT) return
            // 旧 actions 已保存分类时保持原类型，避免平均值把精英档位误判成小怪。
            const storedType = this.normalizeMonsterType(action?.action)
            const result = storedType
              ? { type: storedType, morale: averageMorale }
              : this.classifyMonsterReward(0, action?.action, averageMorale)
            if (result?.type === '精英怪' && counts.has(averageMorale)) {
              counts.set(averageMorale, counts.get(averageMorale) + count)
            }
          })
          return
        }
        if (Array.isArray(mark.days) && mark.days.length > 0) {
          mark.days.forEach(day => consumeMark(day))
          return
        }
        if (Array.isArray(mark.sources) && mark.sources.length > 0) {
          mark.sources.forEach(source => {
            const count = Math.max(1, Number(source?.count || 1))
            const morale = Number(source?.morale || 0)
            const result = this.classifyMonsterReward(source?.action_id ?? source?.actionID ?? 0, source?.action, morale)
            if (result?.type === '精英怪' && counts.has(morale)) {
              counts.set(morale, counts.get(morale) + count)
            }
          })
        }
      }

      ;(records || []).forEach(record => {
        const mark = this.parseRecordMark(record)
        if (mark) {
          consumeMark(mark)
          return
        }
        const morale = Number(record?.single_morale ?? this.getRecordNum(record))
        const result = this.classifyMonsterReward(record?.action_id, record?.action, morale)
        if (result?.type === '精英怪' && counts.has(morale)) {
          counts.set(morale, counts.get(morale) + Math.max(1, Number(record?.detail_count || 1)))
        }
      })

      return ELITE_MONSTER_MORALE_VALUES.map(morale => ({ morale, count: counts.get(morale) }))
    },

    decorateMonsterRecord(record) {
      const moraleForTier = record?.single_morale === null || record?.single_morale === undefined
        ? this.getRecordNum(record)
        : Number(record.single_morale || 0)
      const result = this.classifyMonsterReward(record?.action_id, record?.action, moraleForTier)
      return {
        ...record,
        is_monster_mora: Boolean(result),
        monster_type: result?.type || '',
        monster_morale_tier: result?.amount_label || ''
      }
    },

    classifyMonsterReward(actionId, action, morale) {
      const actionText = String(action || '').trim()
      if (this.isExcludedMonsterRewardAction(actionText)) {
        return null
      }
      if (!this.isMonsterMoraleType(actionText) && !this.isMonsterRewardAction(actionId, actionText)) {
        return null
      }
      const num = Number(morale || 0) // 将待分类摩拉统一转换为数值。
      if (num <= 0) return null // 非正数奖励继续沿用原有的不分类处理。
      if (num > MONSTER_MORALE_TIER_UPPER_LIMIT) return null // 超过三千的奖励不进入精英怪或小怪档位。
      return this.buildMonsterTier(ELITE_MONSTER_MORALES.has(num) ? '精英怪' : '小怪', num) // 三千以内继续按固定精英档位分类。
    },

    buildMonsterTier(type, morale) {
      const normalizedType = this.normalizeMonsterType(type) || type
      return {
        type: normalizedType,
        morale: Number(morale || 0),
        amount_label: `${this.formatMorale(morale)} / 只`
      }
    },

    isMonsterRewardAction(actionId, action) {
      if (Number(actionId || 0) === 37) return true
      const text = String(action || '').trim()
      if (!text) return false
      return ['击杀怪物', '击杀', '杀怪', '怪物', '讨伐', '敌人', '锄地'].some(keyword => text.includes(keyword))
    },

    isExcludedMonsterRewardAction(action) {
      return String(action || '').trim().toUpperCase().includes('BBOSS')
    },

    isMonsterMoraleType(action) {
      return Boolean(this.normalizeMonsterType(action))
    },

    normalizeMonsterType(action) {
      const text = String(action || '').trim()
      if (text === '小怪') return '小怪'
      if (['精英怪', '普通精英怪', '中级精英怪', '高级精英怪'].includes(text)) return '精英怪'
      return ''
    },

    monsterTypeColor(type) {
      const text = this.normalizeMonsterType(type)
      if (text === '精英怪') return 'volcano'
      if (text === '小怪') return 'cyan'
      return 'default'
    },

    buildMonsterSummaryFromRecords(records) {
      const buckets = new Map()
      ;(records || []).forEach(record => {
        const mark = this.parseRecordMark(record)
        if (mark && Array.isArray(mark.details) && mark.details.length > 0) {
          mark.details.forEach(detail => {
            const result = this.classifyMonsterReward(0, detail.action, Number(detail.single_morale || 0))
            if (result) {
              this.addMonsterBucket(buckets, result.type, result.morale, Number(detail.count || 0), Number(detail.morale || 0))
            }
          })
          return
        }
        if (mark && Array.isArray(mark.actions) && mark.actions.length > 0) {
          mark.actions.forEach(action => {
            const count = Number(action.count || 0)
            const totalMorale = Number(action.morale || 0)
            const averageMorale = count > 0 ? Math.round(totalMorale / count) : 0
            if (averageMorale > MONSTER_MORALE_TIER_UPPER_LIMIT) return
            // 已保存分类沿用旧类型，原始动作则按平均单次摩拉恢复精英或小怪档位。
            const storedType = this.normalizeMonsterType(action.action)
            const result = storedType
              ? { type: storedType, morale: averageMorale }
              : this.classifyMonsterReward(0, action.action, averageMorale)
            if (!result) return
            this.addMonsterBucket(buckets, result.type, result.morale, count, totalMorale)
          })
          return
        }

        const decorated = record?.is_monster_mora === undefined ? this.decorateMonsterRecord(record) : record
        if (decorated.is_monster_mora) {
          this.addMonsterBucket(
            buckets,
            decorated.monster_type,
            this.getRecordNum(decorated),
            Number(decorated.detail_count || 1),
            this.getRecordNum(decorated)
          )
        }
      })

      const rows = [...buckets.values()].sort((a, b) => b.sort - a.sort || b.single_morale - a.single_morale)
      const eliteRows = rows.filter(row => row.group === 'elite')
      const smallRows = rows.filter(row => row.group === 'small')
      const eliteCount = eliteRows.reduce((sum, row) => sum + row.count, 0)
      const smallCount = smallRows.reduce((sum, row) => sum + row.count, 0)
      const eliteMorale = eliteRows.reduce((sum, row) => sum + row.morale, 0)
      const smallMorale = smallRows.reduce((sum, row) => sum + row.morale, 0)
      return {
        total_count: rows.reduce((sum, row) => sum + row.count, 0),
        total_morale: rows.reduce((sum, row) => sum + row.morale, 0),
        elite_count: eliteCount,
        small_count: smallCount,
        elite_morale: eliteMorale,
        small_morale: smallMorale,
        groups: [
          { key: 'elite', label: '精英怪', count: eliteCount, morale: eliteMorale },
          { key: 'small', label: '小怪', count: smallCount, morale: smallMorale }
        ],
        rows
      }
    },

    addMonsterBucket(buckets, type, singleMorale, count, morale) {
      const normalizedType = this.normalizeMonsterType(type)
      if (!normalizedType || count <= 0) return
      const key = normalizedType
      const current = buckets.get(key) || {
        type: normalizedType,
        group: this.monsterTypeGroup(normalizedType),
        single_morale: 0,
        amount_label: this.monsterBucketAmountLabel(normalizedType),
        count: 0,
        morale: 0,
        sort: this.monsterTypeSort(normalizedType)
      }
      current.count += Number(count || 0)
      current.morale += Number(morale || 0)
      buckets.set(key, current)
    },

    monsterBucketAmountLabel(type) {
      return this.normalizeMonsterType(type) === '精英怪'
        ? '200 / 400 / 600 / 800 / 1200 / 3000'
        : '其他击杀奖励'
    },

    monsterTypeGroup(type) {
      return this.normalizeMonsterType(type) === '小怪' ? 'small' : 'elite'
    },

    monsterTypeSort(type) {
      const normalizedType = this.normalizeMonsterType(type)
      if (normalizedType === '精英怪') return 2
      if (normalizedType === '小怪') return 1
      return 0
    },
}
