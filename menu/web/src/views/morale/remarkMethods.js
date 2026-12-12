// 摩拉台账的记录备注解析与构成摘要逻辑，按明细业务域独立维护。
export default {
    createRemarkSummary() {
      return {
        actions: new Map(),
        details: new Map()
      }
    },

    buildRecordsRemarkSummary(records) {
      const summary = this.createRemarkSummary()
      ;(records || []).forEach(record => this.mergeRecordRemark(summary, record))
      return this.finalizeRemarkSummary(summary)
    },

    mergeRecordRemark(summary, record) {
      const mark = this.parseRecordMark(record)
      if (mark) {
        if (Array.isArray(mark.details) && mark.details.length > 0) {
          mark.details.forEach(detail => {
            this.addRemarkDetail(summary, detail.action, Number(detail.single_morale || 0), Number(detail.count || 0), Number(detail.morale || 0))
          })
          // 混合归档中的 actions 可能包含旧明细，扣除已覆盖部分后保留剩余来源。
          this.getRemainingRemarkActions(mark.actions, mark.details).forEach(action => {
            const count = Math.max(1, Number(action.count || 1))
            const morale = Number(action.morale || 0)
            this.addRemarkDetail(summary, action.action, Math.round(morale / count), count, morale)
          })
          return
        }
        if (Array.isArray(mark.actions) && mark.actions.length > 0) {
          mark.actions.forEach(action => {
            // 旧归档只有 actions 时，用平均单次摩拉重新归类并保留单次构成。
            const count = Number(action.count || 0)
            const morale = Number(action.morale || 0)
            const singleMorale = count > 0 ? Math.round(morale / count) : morale
            this.addRemarkDetail(summary, action.action, singleMorale, count, morale)
          })
          return
        }
        if (Array.isArray(mark.days) && mark.days.length > 0) {
          // 兼容只有 days 的旧月归档，逐日读取 actions/details 后再聚合。
          mark.days.forEach(day => {
            const period = String(day?.period || '').trim()
            this.mergeRecordRemark(summary, {
              ...record,
              Time: period ? `${period} 00:00:00` : record?.Time,
              period: period || record?.period,
              morale: Number(day?.total_morale ?? 0),
              detail_count: this.getRemarkCollectionCount(day),
              record_type: 'day',
              mark: JSON.stringify(day)
            })
          })
          return
        }
        if (Array.isArray(mark.sources) && mark.sources.length > 0) {
          // 只有 sources 的旧归档也按原始来源恢复构成，避免退化成一条未知汇总。
          mark.sources.forEach(source => {
            const count = Math.max(1, Number(source?.count || 1))
            const singleMorale = Number(source?.morale || 0)
            this.addRemarkDetail(summary, source?.action, singleMorale, count, singleMorale * count)
          })
          return
        }
      }

      this.addRemarkDetail(
        summary,
        this.classifyMonsterReward(record?.action_id, record?.action, Number(record?.morale || 0))?.type || record?.action,
        Number(record?.morale || 0),
        Number(record?.detail_count || 1),
        Number(record?.morale || 0)
      )
    },

    addRemarkDetail(summary, action, singleMorale, count, morale) {
      if (!summary || count <= 0) return
      const monsterReward = this.classifyMonsterReward(0, action, singleMorale)
      const normalizedAction = this.normalizeRemarkAction(monsterReward?.type || action)
      const key = `${normalizedAction}-${singleMorale}`
      const current = summary.details.get(key) || {
        key,
        action: normalizedAction,
        single_morale: singleMorale,
        count: 0,
        morale: 0
      }
      current.count += count
      current.morale += morale
      summary.details.set(key, current)
      this.addRemarkAction(summary, normalizedAction, count, morale)
    },

    addRemarkAction(summary, action, count, morale) {
      if (!summary || count <= 0) return
      const normalizedAction = this.normalizeRemarkAction(action)
      const current = summary.actions.get(normalizedAction) || {
        key: normalizedAction,
        action: normalizedAction,
        count: 0,
        morale: 0
      }
      current.count += count
      current.morale += morale
      summary.actions.set(normalizedAction, current)
    },

    finalizeRemarkSummary(summary) {
      if (!summary) return { actions: [], details: [], rows: [] }
      const actions = [...summary.actions.values()].sort((a, b) => b.morale - a.morale || a.action.localeCompare(b.action))
      const details = [...summary.details.values()].sort((a, b) => {
        if (a.action === b.action) return b.single_morale - a.single_morale
        return a.action.localeCompare(b.action)
      })
      return {
        actions,
        details,
        rows: details.length ? details : actions.map(action => ({ ...action, single_morale: null }))
      }
    },

    parseRecordMark(record) {
      const mark = record?.mark
      if (!mark || typeof mark !== 'string') return null
      try {
        const parsed = JSON.parse(mark)
        if (parsed && (Array.isArray(parsed.actions) || Array.isArray(parsed.details) || Array.isArray(parsed.days) || Array.isArray(parsed.sources))) {
          return parsed
        }
      } catch (error) {
        return null
      }
      return null
    },

    expandDetailRecord(record) {
      const mark = this.parseRecordMark(record)
      if (!mark) return [record]
      const base = {
        ...record,
        parent_record_type: record.record_type,
        is_summary_detail: true
      }
      // 月归档会把日归档放在 mark.days 中，先递归到日再展开来源，避免只显示一行月汇总。
      return this.expandRemarkMark(mark, base, `${record.id || record.period || record.Time}`)
    },

    expandRemarkMark(mark, baseRecord, baseKey) {
      if (!mark || typeof mark !== 'object') return [baseRecord]

      if (Array.isArray(mark.days) && mark.days.length > 0) {
        return mark.days.flatMap((day, dayIndex) => {
          const period = String(day?.period || '').trim()
          const dayRecord = {
            ...baseRecord,
            id: `${baseKey}-day-${dayIndex}`,
            Time: period ? `${period} 00:00:00` : baseRecord.Time,
            period: period || baseRecord.period,
            morale: Number(day?.total_morale ?? 0),
            record_type: 'day',
            detail_count: this.getRemarkCollectionCount(day),
            mark: JSON.stringify(day),
            parent_record_type: baseRecord.record_type,
            is_summary_detail: true
          }
          // 每个日归档继续递归处理 sources、details 或旧 actions。
          return this.expandRemarkMark(day, dayRecord, `${baseKey}-day-${dayIndex}`)
        })
      }

      if (Array.isArray(mark.sources) && mark.sources.length > 0) {
        return mark.sources.flatMap((source, sourceIndex) => {
          // 来源聚合按原始 count 拆行，让导出与明细台账都能保留原始记录数。
          const count = Math.max(1, Number(source?.count || 1))
          return Array.from({ length: count }, (_, countIndex) => ({
            ...baseRecord,
            id: `${baseKey}-source-${sourceIndex}-${countIndex}`,
            Time: source?.time || baseRecord.Time,
            action_id: source?.action_id ?? source?.actionID ?? 0,
            action: source?.action,
            morale: Number(source?.morale || 0),
            single_morale: Number(source?.morale || 0),
            detail_count: 1,
            record_type: 'detail',
            is_summary_detail: false
          }))
        })
      }

      if (Array.isArray(mark.details) && mark.details.length > 0) {
        const detailRows = mark.details.map((detail, index) => ({
          ...baseRecord,
          id: `${baseKey}-detail-${index}`,
          action: detail?.action,
          morale: Number(detail?.morale || 0),
          single_morale: Number(detail?.single_morale || 0),
          detail_count: Math.max(1, Number(detail?.count || 1))
        }))
        const actionRows = this.expandRemarkActions(
          this.getRemainingRemarkActions(mark.actions, mark.details),
          baseRecord,
          `${baseKey}-remaining-action`
        )
        return detailRows.concat(actionRows)
      }

      if (Array.isArray(mark.actions) && mark.actions.length > 0) {
        return mark.actions.map((action, index) => {
          // 旧 actions 没有 single_morale，按总摩拉除以次数恢复平均单次值。
          const count = Math.max(1, Number(action?.count || 1))
          const morale = Number(action?.morale || 0)
          return {
            ...baseRecord,
            id: `${baseKey}-action-${index}`,
            action: action?.action,
            morale,
            single_morale: Math.round(morale / count),
            detail_count: count
          }
        })
      }

      return [baseRecord]
    },

    getRemarkCollectionCount(collection) {
      if (!collection || typeof collection !== 'object') return 1
      const declaredCount = Math.max(0, Number(collection.total_count || 0))
      let derivedCount = 0
      if (Array.isArray(collection.details) && collection.details.length > 0) {
        // 混合归档的原始条数还要补上 details 未覆盖的旧 actions。
        const detailCount = collection.details.reduce((total, detail) => total + Math.max(1, Number(detail?.count || 1)), 0)
        const remainingCount = this.getRemainingRemarkActions(collection.actions, collection.details)
          .reduce((total, action) => total + Math.max(1, Number(action?.count || 1)), 0)
        derivedCount = detailCount + remainingCount
      } else if (Array.isArray(collection.sources) && collection.sources.length > 0) {
        derivedCount = collection.sources.reduce((total, source) => total + Math.max(1, Number(source?.count || 1)), 0)
      } else if (Array.isArray(collection.actions) && collection.actions.length > 0) {
        derivedCount = collection.actions.reduce((total, action) => total + Math.max(1, Number(action?.count || 1)), 0)
      }
      // 旧归档的 total_count 可能只记录了 details，取声明值和结构推导值的较大值避免少报。
      return Math.max(1, declaredCount, derivedCount)
    },

    // 旧 actions 与新 details 同时存在时，只返回未被 details 覆盖的动作部分。
    getRemainingRemarkActions(actions, details) {
      const remaining = (Array.isArray(actions) ? actions : []).map(action => ({
        action: action?.action,
        count: Math.max(0, Number(action?.count || 0)),
        morale: Math.max(0, Number(action?.morale || 0))
      }))
      ;(Array.isArray(details) ? details : []).forEach(detail => {
        let needCount = Math.max(0, Number(detail?.count || 0))
        let needMorale = Math.max(0, Number(detail?.morale || 0))
        for (const current of remaining) {
          if (needCount <= 0 || !this.remarkActionMatchesDetail(current.action, detail?.action)) continue
          const takeCount = Math.min(current.count, needCount)
          if (takeCount <= 0) continue
          const ratioMorale = Number(detail?.count || 0) > 0
            ? Math.trunc(Number(detail?.morale || 0) * takeCount / Number(detail.count))
            : 0
          const takeMorale = Math.min(current.morale, needMorale, ratioMorale)
          current.count -= takeCount
          current.morale -= takeMorale
          needCount -= takeCount
          needMorale -= takeMorale
        }
      })
      return remaining.filter(action => action.count > 0 && action.morale > 0)
    },

    // 兼容旧动作名称与新归类名称，确保扣除逻辑和后端保持同一来源口径。
    remarkActionMatchesDetail(action, detailAction) {
      const left = String(action || '').trim()
      const right = String(detailAction || '').trim()
      if (left === right) return true
      const leftType = this.normalizeMonsterType(left)
      const rightType = this.normalizeMonsterType(right)
      if (leftType && rightType) return leftType === rightType
      return this.isMonsterRewardAction(0, left) &&
        (this.isMonsterRewardAction(0, right) || Boolean(rightType))
    },

    // 将剩余旧 actions 统一展开为可筛选的汇总行。
    expandRemarkActions(actions, baseRecord, baseKey) {
      return (actions || []).map((action, index) => {
        const count = Math.max(1, Number(action?.count || 1))
        const morale = Number(action?.morale || 0)
        return {
          ...baseRecord,
          id: `${baseKey}-${index}`,
          action: action?.action,
          morale,
          single_morale: Math.round(morale / count),
          detail_count: count
        }
      })
    },

    getRecordDetailCount(record) {
      const directCount = Number(record?.detail_count || 0)
      if (directCount > 0) return directCount
      const sourceCount = Number(record?.source_count || 0)
      if (sourceCount > 0) return sourceCount
      const mark = this.parseRecordMark(record)
      if (mark) return this.getRemarkCollectionCount(mark)
      return 1
    },

    normalizeRemarkAction(action) {
      const text = String(action || '').trim()
      return text || '未知来源'
    },

    formatRemarkLabel(row) {
      if (row.single_morale === null || row.single_morale === undefined) return row.action
      return `${row.action} ${this.formatMorale(row.single_morale)}`
    },

    formatRecordRemarkBrief(record) {
      return this.formatRemarkBrief(this.buildRecordsRemarkSummary([record]))
    },

    formatRemarkBrief(summary) {
      const finalized = summary?.rows ? summary : this.finalizeRemarkSummary(summary)
      const actions = finalized.actions || []
      const details = finalized.details || []
      if (!actions.length && !details.length) return '无收益构成'
      const parts = []
      if (actions.length) {
        const actionBrief = actions.slice(0, 4).map(row => `${row.action} ${row.count}次/${this.formatMorale(row.morale)}`)
        if (actions.length > actionBrief.length) actionBrief.push(`另 ${actions.length - actionBrief.length} 类`)
        parts.push(`分类：${actionBrief.join('，')}`)
      }
      if (details.length) {
        const detailBrief = details.slice(0, 4).map(row => `${this.formatRemarkLabel(row)} ${row.count}次`)
        if (details.length > detailBrief.length) detailBrief.push(`另 ${details.length - detailBrief.length} 项`)
        parts.push(`单次：${detailBrief.join('，')}`)
      }
      return parts.join('；')
    },
}
