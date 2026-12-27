import { computed, shallowRef, watch } from 'vue'
import { getData } from '../../../client'
import { groupAccounts } from '../../domain/accounts'

// 仅缓存提取后的数量、好感与获取标识，不长期保存体积较大的快照原文。
const cache = new Map()
export async function readInventorySnapshot(row, path, signal) {
  const key = JSON.stringify([path, row.uid, row.id, row.contentHash, row.takenAt])
  if (cache.has(key)) return cache.get(key)
  const raw = await getData('export', { id: row.id, path }, signal)
  if (signal.aborted) return null
  if (!raw) throw Error('快照原文已清理')
  const characters = Object.fromEntries(Object.entries(raw.gi_characters ?? {}).map(([key, info]) => [key, { friendship: info.friendship, friendshipExp: info.friendshipExp }]))
  const artifacts = (raw.artifacts ?? []).filter(item => item?.setKey && item?.mainStatKey && ['flower', 'plume', 'sands', 'goblet', 'circlet'].includes(item.slotKey))
    .map(item => ({ id: item.id, gi_guid: item.gi_guid, obtainedAt: item.obtainedAt }))
  const value = { at: row.takenAt, id: row.id, materials: raw.materials, characters, artifacts }
  if (cache.size >= 32) cache.delete(cache.keys().next().value)
  cache.set(key, value)
  return value
}

// 外层尚未传入快照列表时在限定模块内按需读取；UID 与目录变化会取消旧请求。
export function useInventorySnapshots(props) {
  const snapshots = shallowRef([])
  const current = shallowRef(null)
  const friendshipHistory = shallowRef(new Map())
  const failure = shallowRef('')
  const uid = computed(() => props.account?.player?.uid)
  watch([uid, () => props.path, () => props.takenAt, () => props.tab], async (_, __, cleanup) => {
    const request = new AbortController()
    cleanup(() => request.abort())
    snapshots.value = []; current.value = null; friendshipHistory.value = new Map(); failure.value = ''
    if (!uid.value || !props.path || !['characters', 'materials', 'artifacts'].includes(props.tab)) return
    try {
      const list = await getData('snapshots', { path: props.path }, request.signal)
      if (request.signal.aborted) return
      // 快照接口返回 { data, path, ... }，只把真正的快照数组交给账号分组器。
      const rows = Array.isArray(list) ? list : list?.data
      const group = groupAccounts(Array.isArray(rows) ? rows : [], []).find(group => String(group.uid) === String(uid.value))
      snapshots.value = [...(group?.snapshots ?? [])].sort((a, b) => a.takenAt - b.takenAt)
      if (props.tab === 'materials') return
      const row = snapshots.value.find(row => row.takenAt === props.takenAt && row.hasRaw)
      if (row) {
        const data = await readInventorySnapshot(row, props.path, request.signal)
        if (request.signal.aborted) return
        current.value = data
      }
      if (request.signal.aborted) return
      if (props.tab === 'characters') {
        // 每位角色取最早有效经验点；全部找到后停止，旧导出缺经验时继续向后查找。
        const missing = new Set(props.account.characters.map(character => character.key).filter(key => {
          const info = current.value?.characters[key] ?? props.account.characterInfo.get(key)
          return info?.friendship < 10 && Number.isFinite(info?.friendshipExp)
        }))
        const points = new Map()
        for (const base of snapshots.value.filter(row => row.hasRaw && row.takenAt <= props.takenAt - 86400000)) {
          if (!missing.size || request.signal.aborted) break
          try {
            const data = await readInventorySnapshot(base, props.path, request.signal)
            if (request.signal.aborted) return
            for (const key of missing) {
              const info = data?.characters[key]
              if (info?.friendship >= 1 && info.friendship <= 10 && Number.isFinite(info.friendshipExp) && info.friendshipExp >= 0) {
                points.set(key, [{ at: data.at, level: info.friendship, exp: info.friendshipExp }]); missing.delete(key)
              }
            }
          } catch {
            if (request.signal.aborted) return
            failure.value = '部分历史快照读取失败'
          }
        }
        if (!request.signal.aborted) friendshipHistory.value = points
      }
    } catch (error) {
      if (!request.signal.aborted) failure.value = error?.error || error?.message || '历史快照读取失败'
    }
  }, { immediate: true })
  return { uid, snapshots, current, friendshipHistory, failure }
}
