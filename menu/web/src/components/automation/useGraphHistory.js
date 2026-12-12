import { computed, ref, shallowReactive } from 'vue'

// 画布每次完成编辑后保存一份独立快照，历史仅属于当前打开的规则。
export function useGraphHistory(readGraph) {
  const snapshots = shallowReactive([{ json: JSON.stringify(readGraph()) }])
  const cursor = ref(0)
  const undoEntry = computed(() => cursor.value > 0 ? snapshots[cursor.value] : null)
  const redoEntry = computed(() => snapshots[cursor.value + 1] || null)
  let lastField = null

  // 同一次输入框编辑合为一步，撤销后继续编辑会截断原来的重做分支。
  function record(label, { field = null, ...context } = {}) {
    const json = JSON.stringify(readGraph())
    if (json === snapshots[cursor.value].json) return
    const entry = { json, label, ...context }
    if (field && field === lastField && cursor.value > 0) {
      // 同一字段改回原值时移除这一空操作，下一次撤销指向真正的上一步。
      if (snapshots[cursor.value - 1].json === json) {
        snapshots.pop()
        cursor.value--
        lastField = null
        return entry
      }
      snapshots[cursor.value] = entry
    } else {
      snapshots.splice(cursor.value + 1, snapshots.length, entry)
      // 最多保留一百次编辑及其起点，避免长时间编辑持续占用内存。
      if (snapshots.length > 101) snapshots.shift()
      cursor.value = snapshots.length - 1
    }
    lastField = field
    return entry
  }

  // 返回目标图和本次跨过的操作，布局与选中状态由画布恢复。
  function step(direction) {
    const operation = direction < 0 ? undoEntry.value : redoEntry.value
    if (!operation) return
    cursor.value += direction
    lastField = null
    return { graph: JSON.parse(snapshots[cursor.value].json), operation }
  }

  return { undoEntry, redoEntry, record, step }
}
