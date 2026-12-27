<script setup>
import { computed, ref, watch } from 'vue'
import MgDialog from '../components/MgDialog.vue'
import { statName } from '../upstream/domain/builds.js'
import { useGear, labelOf, newId, slots, setName, nameOf } from './useGearStore.js'
import { useJob } from './engine/gearAsk.js'
import { MAIN_OPTIONS, presetBuilds, piecesOf, goalOf } from './engine/gear.js'
import { setGroups } from './engine/gearSets.js'
import { WEIGHTED, markRules } from './engine/artifactMark.js'
import { wielderKey } from './engine/builds.js'
import PriorityView from './PriorityView.vue'

// 首次编辑复制该角色完整预设；后续始终保留未编辑方案及 ID。
const s = useGear(), id = ref(''), query = ref(''), confirm = ref(false), operation = ref('')
const key = computed(() => s.selected)
const defaults = computed(() => { if (s.presets) return presetBuilds(key.value); return [] })
const builds = computed(() => s.gear.builds[key.value] ?? defaults.value)
const build = computed(() => builds.value.find(b=>b.id===id.value) ?? builds.value[0])
const character = computed(() => s.roster.find(c => c.key === key.value))
const goal = computed(() => goalOf(character.value ?? { key:key.value },build.value))
const custom = computed(() => !!s.gear.builds[key.value])
watch(key, k => { id.value = s.gear.picked[k] ?? ''; query.value = '' }, { immediate:true })
function edit(change) {
  s.field('builds',key.value,builds.value.map(b => b === build.value ? { ...b, ...change } : b))
}
function add(base) {
  const row = { sets:[], pieces:4, mains:{ sands:[], goblet:[], circlet:[] }, ...base,
    name:base ? `${labelOf(base)} · 副本` : '新方案', id:newId() }
  s.field('builds',key.value,[...builds.value,row])
  id.value = row.id
}
function ask(action) { operation.value = action; confirm.value = true }
function remove() {
  const k = key.value, reset = operation.value === '恢复默认', deleted = build.value?.id
  const remaining = reset ? defaults.value : builds.value.filter(b=>b.id!==deleted)
  s.field('builds',k,reset ? undefined : remaining)
  if (reset) s.field('weights',k,undefined)
  const invalid = value => value && !['any','current'].includes(value) && !remaining.some(b=>b.id===value)
  if (reset || invalid(s.gear.picked[k])) s.field('picked',k,undefined)
  if (s.gear.parties.some(p=>invalid(p.builds[k]))) s.update({ parties:s.gear.parties.map(p => {
    if (!invalid(p.builds[k])) return p
    const builds = { ...p.builds }; delete builds[k]
    return { ...p, builds }
  }) })
  id.value = ''
  confirm.value = false
}

// 组合在引擎内按所选集合枚举，不把界面占位文字写入套装名。
const allSets = setGroups().flatMap(g=>g.sets)
const filtered = computed(() => allSets.filter(k=>setName(k).includes(query.value.trim())))
const toggle = (items,k) => items.includes(k) ? items.filter(x=>x!==k) : [...items,k]
function wear(sets, pieces = piecesOf(build.value)) { edit({ sets, pieces }) }
function limit(stat, side, input) {
  const limits = { ...build.value.limits }, range = { ...limits[stat] }
  const value = Math.round(Number(input))
  if (input === '' || !Number.isFinite(value)) delete range[side]
  else if (value <= 0 && side==='min') range.min = null
  else range[side] = Math.max(1, Math.min(stat==='critRate_' ? 100 : 999,value))
  if (range.min && range.max && range.min > range.max) delete range[side==='min'?'max':'min']
  if (Object.keys(range).length) limits[stat] = range
  else delete limits[stat]
  edit({ limits })
}
const { result, busy, error } = useJob(s,'goals',()=>build.value && { job:'goals', character:key.value, options:{ expected:false } })
const target = computed(() => result.value?.builds[build.value?.id])
const weights = computed(() => {
  if (s.gear.weights[key.value]) return s.gear.weights[key.value]
  if (goal.value.weights) return goal.value.weights
  const c = character.value, location = wielderKey(key.value)
  if (!c || c.missing) return {}
  return markRules(c,s.source.weapons.find(w=>w.location===location),s.source.artifacts.filter(a=>a.location===location)).weights
})
const weightNames = { hp:'生命',atk:'攻击',def:'防御',cpct:'暴击率',cdmg:'暴击伤害',mastery:'精通',recharge:'充能',dmg:'元素伤害',phy:'物理伤害',heal:'治疗' }
function weight(stat,value) {
  const next = { ...weights.value, [stat]:Math.min(100,Math.max(0,Math.round(Number(value)))) }
  s.field('weights',key.value,Object.values(next).some(n=>n>0) ? next : undefined)
}
</script>

<template>
  <div class="g-columns">
    <PriorityView simple/>
    <main class="mg-panel g-stack">
      <div class="g-row"><h3>{{ nameOf(key) }} · {{ custom ? '自定义方案' : '默认方案' }}</h3><span class="g-spacer"/>
        <button class="mg-btn mg-btn-sm" @click="add()">＋ 新增</button><button class="mg-btn mg-btn-sm" :disabled="!build" @click="add(build)">复制</button>
        <button class="mg-btn mg-btn-sm danger" :disabled="!build" @click="ask('删除方案')">删除</button>
        <button class="mg-btn mg-btn-sm" @click="ask('恢复默认')">恢复默认</button>
      </div>
      <div class="g-row"><button v-for="b in builds" :key="b.id" class="mg-chip" :aria-pressed="b.id===build.id" @click="id=b.id">{{ labelOf(b) }}</button></div>
      <details v-if="custom"><summary>查看默认方案（{{ defaults.length }}）</summary>
        <div v-for="b in defaults" :key="b.id" class="g-row"><b>{{ labelOf(b) }}</b><small>{{ Object.values(b.mains).map(v=>v.map(statName).join('/')).join(' · ') }}</small><button class="mg-btn mg-btn-xs" @click="add(b)">复制到自定义</button></div>
      </details>
      <div v-if="!build" class="g-empty">尚无方案，请新增或恢复默认。</div>
      <template v-else>
        <div class="g-row"><input :value="build.name" :placeholder="labelOf(build)" aria-label="方案名称" @input="edit({name:$event.target.value})">
          <button class="mg-btn mg-btn-sm" :disabled="(s.gear.picked[key] ?? builds[0].id)===build.id" @click="s.field('picked',key,build.id)">{{ (s.gear.picked[key] ?? builds[0].id)===build.id ? '使用中' : '使用此方案' }}</button>
        </div>
        <div class="g-row"><h3>套装</h3>
          <button class="mg-chip" :aria-pressed="piecesOf(build)===4" @click="wear(build.sets,4)">任选一套四件</button>
          <button class="mg-chip" :aria-pressed="piecesOf(build)===2" @click="wear(build.sets.length ? build.sets : allSets,2)">任配两套各两件</button>
          <button class="mg-btn mg-btn-xs" @click="wear(allSets,2)">全选 2+2</button>
          <button class="mg-btn mg-btn-xs" @click="wear([])">清空</button>
        </div>
        <small>{{ !build.sets.length ? '不限制套装' : piecesOf(build)===2 && build.sets.length===1 ? '当前仅要求两件，再选一套即可组成 2+2' : `已选 ${build.sets.length} 套` }}</small>
        <input v-model="query" type="search" placeholder="搜索套装" aria-label="搜索套装">
        <div class="g-inset g-row g-sets"><button v-for="k in filtered" :key="k" class="mg-chip" :aria-pressed="build.sets.includes(k)" @click="wear(toggle(build.sets,k))">{{ setName(k) }}</button></div>
        <h3>主词条 <small>可多选，留空不限</small></h3>
        <div v-for="(opts,k) in MAIN_OPTIONS" :key="k" class="g-row"><b>{{ slots[k] }}</b>
          <button v-for="v in opts" :key="v" class="mg-chip" :aria-pressed="build.mains[k].includes(v)" @click="edit({mains:{...build.mains,[k]:toggle(build.mains[k],v)}})">{{ statName(v) }}</button>
        </div>
        <h3>计算目标</h3>
        <div class="g-row"><label>伤害条目 <select :value="build.entry || ''" @change="edit({entry:$event.target.value || undefined})">
          <option value="">自动 · {{ target?.entry === 'weights' ? '词条评分' : target?.entry || goal.entry || '跟随预设' }}</option><option value="weights">词条评分</option>
          <option v-for="entry in new Set([...(result?.entries ?? []),build.entry].filter(v=>v && v!=='weights'))" :key="entry" :value="entry">{{ entry }}</option>
        </select></label><small>{{ error || (busy ? '正在计算目标…' : character?.missing ? '条目按零命 90 级、天赋 9 级预览' : '') }}</small></div>
        <div class="g-row">
          <label>充能下限 % <input type="number" min="0" max="999" :value="build.limits?.enerRech_?.min === null ? 0 : build.limits?.enerRech_?.min" :placeholder="String(goal.erFloor ?? '不限')" @change="limit('enerRech_','min',$event.target.value)"></label>
          <label>暴击率上限 % <input type="number" min="1" max="100" :value="build.limits?.critRate_?.max" :placeholder="String(target?.autoCap ?? '不限')" @change="limit('critRate_','max',$event.target.value)"></label>
          <button v-if="build.sets.includes('BlizzardStrayer') && piecesOf(build)===4" class="mg-btn mg-btn-sm" :disabled="busy" @click="limit('critRate_','max',target?.frozenCap ?? 60)">冰风冻结队 · 填入 {{ target?.frozenCap ?? 60 }}%</button>
        </div><small>充能留空跟随预设，0 取消下限。冰风四件套按冻结额外 40% 暴击率估算。</small>
        <div class="g-row"><h3>角色词条权重</h3><small>0–100 · 该角色所有方案共用</small><button class="mg-btn mg-btn-xs" @click="s.field('weights',key,undefined)">跟随默认</button></div>
        <div class="g-weights"><label v-for="stat in WEIGHTED" :key="stat">{{ weightNames[stat] }}<input type="number" min="0" max="100" :value="weights[stat] ?? 0" @change="weight(stat,$event.target.value)"></label></div>
      </template>
    </main>
    <MgDialog v-model="confirm" :title="`${operation}？`"><p>{{ operation==='恢复默认' ? `清除${nameOf(key)}的自定义方案、选择和权重。` : `删除「${build && labelOf(build)}」并移除关联选择。` }}</p>
      <template #footer><button class="mg-btn" @click="confirm=false">取消</button><button class="mg-btn danger" @click="remove">确认{{ operation }}</button></template>
    </MgDialog>
  </div>
</template>
