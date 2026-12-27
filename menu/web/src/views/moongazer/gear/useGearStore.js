import { computed, inject, onBeforeUnmount, proxyRefs, provide, ref, shallowRef, watch } from 'vue'
import { api } from '@/utils/api/client'
import { getPublicData } from '../client'
import { BUNDLED_PRESETS, buildsOf, setPresets } from './engine/gear.js'
import { presetsFrom } from './engine/gearPresets.js'
import { createQueue } from './engine/gearAsk.js'
import { documentOf, sourceOf } from './engine/adapter.js'
import { pinnedPiece, withPin, withoutPin } from './engine/gearPins.js'
import { wielderKey } from './engine/builds.js'
import { builds, names } from './engine/tables.js'

// 视图只提交变动的字段。按 ID 合并桌面端在方案、队伍中保存的附加数据。
const context = Symbol('配装')
export const useGear = () => inject(context)
export const nameOf = key => names.characters[key]?.name ?? (key === 'Traveler' ? '旅行者' : key)
export const setName = key => names.artifactSets[key]?.name ?? key
export const slots = { flower: '生之花', plume: '死之羽', sands: '时之沙', goblet: '空之杯', circlet: '理之冠' }
export const labelOf = build => build.name || (build.sets.length > 3
  ? `${setName(build.sets[0])}等 ${build.sets.length} 套 · ${build.pieces === 2 ? '任配 2+2' : '任选四件'}`
  : build.sets.map(setName).join(build.pieces === 2 ? ' + ' : ' / ') || '不限套装')
export const newId = () => globalThis.crypto?.randomUUID?.() ?? `web-${Date.now()}-${Math.random().toString(36).slice(2)}`
const record = x => x && typeof x === 'object' && !Array.isArray(x)
// 对比解析前后两份数据，只同步解析器认识的键。方案和队伍按 ID 对齐，避免排序后串行。
function mergeKnown(raw, before, after) {
  if (Array.isArray(after) && Array.isArray(raw) && Array.isArray(before) && before.some(row => row?.id)) {
    const old = new Map(raw.map(row => [row?.id,row]))
    const known = new Map(before.map(row => [row.id,row]))
    return [...after.map(row => mergeKnown(old.get(row.id),known.get(row.id),row)),
      ...raw.filter(row => !known.has(row?.id))]
  }
  if (!record(after) || !record(raw) || !record(before)) return after
  const out = { ...raw }
  for (const k of Object.keys(before)) if (!Object.hasOwn(after,k)) delete out[k]
  for (const [k,v] of Object.entries(after)) {
    if (Object.hasOwn(before,k) && JSON.stringify(v) === JSON.stringify(before[k])) continue
    out[k] = mergeKnown(raw[k],before[k],v)
  }
  return out
}

export function useGearStore(props) {
  const path = computed(() => props.dataPath || props.path || '')
  const source = computed(() => sourceOf(props.account))
  const queue = createQueue(), ready = ref(false), status = ref(''), error = ref('')
  const presets = shallowRef(BUNDLED_PRESETS), origin = ref('内置'), selected = ref('')
  const raw = shallowRef({}), gear = computed(() => documentOf(raw.value))
  const roster = computed(() => {
    const owned = source.value.characters
    const keys = new Set(owned.map(c => c.key))
    const known = new Set([...Object.keys(builds.characterStats), ...Object.keys(presets.value.byCharacter)])
    return [...owned, ...[...known].filter(k => !keys.has(k) && names.characters[k] && !k.startsWith('Manekin')).map(key => ({ key, missing: true }))]
  })
  watch(roster, rows => {
    if (!rows.some(c => c.key === selected.value)) selected.value = rows[0]?.key || ''
  }, { immediate: true })

  // 标记变化不重跑整库搜索，标记过滤由视图即时完成。
  const calculation = computed(previous => {
    const next = { ...gear.value, marks: {} }
    return previous && JSON.stringify(previous) === JSON.stringify(next) ? previous : next
  })
  let controller, timer, version = 0, writing = false, queued = false
  function reset() {
    controller?.abort()
    clearTimeout(timer)
    queue.clear()
    ready.value = writing = queued = false
    raw.value = {}
    status.value = error.value = selected.value = ''
    presets.value = BUNDLED_PRESETS
    setPresets(BUNDLED_PRESETS)
    origin.value = '内置'
  }

  // 文档读取失败时锁住编辑，避免用空白文档覆盖已有数据。
  async function load() {
    reset()
    if (!props.uid) return
    controller = new AbortController()
    const { signal } = controller
    const params = { uid: props.uid, path: path.value }
    try {
      const [doc, remote] = await Promise.all([
        api.get('/api/moongazer/gear', { params, signal }),
        getPublicData('gear', { signal }).catch(() => null),
      ])
      if (signal.aborted) return
      if (doc?.data !== null && !record(doc?.data)) throw Error('配装文档格式异常')
      raw.value = doc.data ?? {}
      const data = remote?.data
      if (data?.version && record(data.presets) && remote.source !== 'fallback') {
        const next = presetsFrom({ ...data, updatedAt: data.updated_at ?? data.updatedAt })
        if (next.version === data.version) {
          presets.value = next
          setPresets(next)
          origin.value = remote.stale || remote.source === 'cache' ? '缓存' : '实时'
        }
      }
      selected.value = roster.value[0]?.key || ''
      status.value = '已保存'
      ready.value = true
    } catch (e) { if (!signal.aborted) error.value = e.error || e.message || '读取配装失败，请刷新重试' }
  }

  // PUT 串行提交，快照和版本绑定；旧写入完成时不能覆盖新编辑的状态。
  async function save() {
    if (!ready.value || status.value === '冲突') return
    clearTimeout(timer)
    if (writing) { queued = true; return }
    const { signal } = controller, submitted = version
    writing = true
    status.value = '保存中'
    error.value = ''
    try {
      await api.put('/api/moongazer/gear', { uid: Number(props.uid), path: path.value, data: raw.value }, { signal })
      if (!signal.aborted) status.value = version === submitted ? '已保存' : '未保存'
    } catch (e) {
      if (signal.aborted) return
      const conflict = (e.statusCode ?? e.response?.status) === 409
      status.value = conflict ? '冲突' : '未保存'
      error.value = conflict ? '望月数据库已变更，请刷新后再保存' : e.error || e.message || '保存失败，请重试'
    } finally {
      if (!signal.aborted) {
        writing = false
        if (queued) { queued = false; save() }
      }
    }
  }
  function update(changes) {
    if (!ready.value || status.value === '冲突') return
    const old = raw.value
    for (const field of Object.keys(changes)) {
      changes[field] = mergeKnown(old[field],gear.value[field],changes[field])
    }
    if (changes.picked && record(old.choices)) changes.choices = changes.picked
    if (changes.tiers && Array.isArray(old.priority)) changes.priority = typeof old.priority[0] === 'string' ? changes.tiers.flat() : changes.tiers
    raw.value = { ...old, ...JSON.parse(JSON.stringify(changes)) }
    version++
    status.value = '未保存'
    clearTimeout(timer)
    timer = setTimeout(save, 600)
  }
  // 保留其他角色未识别的设置；删除只作用于指定键。
  function field(name, key, value) {
    const map = { ...gear.value[name] }
    if (value === undefined) delete map[key]
    else map[key] = value
    update({ [name]: map })
  }
  function pin(key, piece) {
    const { artifacts } = source.value, { pins } = gear.value
    const next = pinnedPiece(pins, key, piece.slotKey, artifacts) === piece
      ? withoutPin(pins, key, piece.slotKey) : withPin(pins, artifacts, key, piece)
    update({ pins: next })
  }
  const options = computed(() => {
    const seen = new Set()
    return source.value.characters.filter(({ key }) => {
      const id = wielderKey(key)
      if (seen.has(id)) return false
      seen.add(id)
      return true
    })
  })
  watch([() => props.uid, path], load, { immediate: true, flush: 'sync' })
  watch(() => props.revision, () => { if (status.value === '已保存' || !ready.value) load() })
  onBeforeUnmount(() => {
    queue.clear()
    clearTimeout(timer)
    if (!ready.value) controller?.abort()
    else if (status.value === '未保存') save()
  })
  const store = proxyRefs({ source, path, queue, ready, status, error, presets, origin, selected, gear,
    calculation, roster, options, update, field, pin, load, save, props, builds: key => buildsOf(gear.value, key) })
  provide(context, store)
  return store
}
