<script setup>
import { computed, ref, shallowRef, watch } from 'vue'
import { api } from '@/utils/api/client'
import MgDialog from '../components/MgDialog.vue'
import { useGear, nameOf, labelOf, newId } from './useGearStore.js'
import { partiesFrom } from './engine/adapter.js'
import { partiesOf } from './engine/gearParties.js'
import { unpackTeam, keepsWorn } from './engine/gearTeam.js'
import { useJob } from './engine/gearAsk.js'
import Comparison from './Comparison.vue'

// 旧解析器没有保留衣装队伍，仅在此页按快照编号补读。
const s = useGear(), wardrobe = shallowRef(), message = ref(''), id = ref(''), confirm = ref(false)
watch(() => [s.props.snapshot, s.props.account, s.path], async ([snapshot, account, path], _, cleanup) => {
  wardrobe.value = partiesFrom(account, snapshot, snapshot?.data, snapshot?.raw)
  message.value = ''
  if (wardrobe.value || !snapshot?.id) return
  const controller = new AbortController(), { signal } = controller
  cleanup(() => controller.abort())
  message.value = '读取游戏队伍…'
  try {
    const response = await api.get('/api/moongazer/export', { params: { id: snapshot.id, path }, signal })
    if (!signal.aborted) { wardrobe.value = partiesFrom(response.data); message.value = '' }
  } catch { if (!signal.aborted) message.value = '快照原文不可用，仍可自建队伍。' }
}, { immediate: true })
const game = computed(() => partiesOf({ ...s.source, ...wardrobe.value }, s.gear).game)
const party = computed(() => s.gear.parties.find(p => p.id === id.value) ?? s.gear.parties[0])
const title = p => p.name || p.members.map(nameOf).join(' / ')
function create(p) {
  const members = p?.members ?? s.options.slice(0,4).map(c => c.key)
  if (!members.length) return
  const next = { id: newId(), name: p?.name || `队伍 ${s.gear.parties.length + 1}`, members, main: p?.main ?? members[0], builds: {} }
  s.update({ parties: [...s.gear.parties, next] })
  id.value = next.id
}
function edit(change) {
  s.update({ parties: s.gear.parties.map(p => p.id === party.value.id ? { ...p, ...change } : p) })
}
function remove() {
  s.update({ parties: s.gear.parties.filter(p => p.id !== party.value.id) })
  confirm.value = false
}
// 更换成员时移除对应方案，保留其他人的独立选择。
function replace(index, key) {
  const { members, main, builds } = party.value
  const next = [...members], own = { ...builds }
  delete own[members[index]]
  next.splice(index, 1, ...key ? [key] : [])
  edit({ members: next, main: next.includes(main) ? main : next[0], builds: own })
}
const expected = ref(false)
const { result, busy, error } = useJob(s, 'party', () => party.value?.members.length >= 2 && {
  job: 'party', party: { ...party.value, main: party.value.main || party.value.members[0] }, options: { expected: expected.value },
})
const team = computed(() => result.value && unpackTeam(result.value.team, s.source.artifacts))
// 让出机制可能重建候选件列表，使用整套读数汇总，避免依赖临时单件分数。
const score = computed(() => team.value?.members.reduce((sum,m) => {
  const reading = keepsWorn(m,team.value.givenTo) ? m.now : m.next ?? m.now
  return sum + reading.score
}, 0))
</script>
<template>
  <div class="g-columns">
    <aside class="mg-panel g-stack">
      <div class="g-row"><h3>配装队伍</h3><button class="mg-btn mg-btn-sm" :disabled="!s.options.length" @click="create()">＋ 新建</button></div>
      <button v-for="p in s.gear.parties" :key="p.id" class="mg-btn" :class="{primary:p.id===party.id}" @click="id=p.id">{{ title(p) }}</button>
      <h3>游戏队伍</h3><small v-if="!game.length">{{ message || '当前快照没有可导入的新队伍' }}</small>
      <div v-for="p in game" :key="p.id" class="g-inset g-stack"><b>{{ p.current ? '当前 · ' : '' }}{{ p.name || `队伍 ${p.slot}` }}</b><small>{{ p.members.map(nameOf).join(' / ') }}</small>
        <button class="mg-btn mg-btn-sm" @click="create(p)">导入队伍</button></div>
    </aside>
    <main class="mg-panel g-stack">
      <div v-if="!party" class="g-empty">新建或导入一支队伍，开始共同分配。</div>
      <template v-else>
        <div class="g-row"><input :key="party.id" aria-label="队伍名称" :value="party.name" maxlength="40" placeholder="队伍名称" @change="edit({name:$event.target.value.trim()})">
          <label><input v-model="expected" type="checkbox">满级期望</label><span class="g-spacer"/><button class="mg-btn danger" @click="confirm=true">删除队伍</button></div>
        <small>优先保障主角色，再比较队内分配顺序。只使用背包、队内装备和已固定件。</small>
        <div v-for="(key,i) in party.members" :key="key" class="g-row">
          <select :value="key" :aria-label="`成员 ${i+1}`" @change="replace(i,$event.target.value)">
            <option v-if="!s.options.some(c=>c.key===key)" :value="key">{{ nameOf(key) }}（未拥有）</option>
            <option v-for="c in s.options" :key="c.key" :disabled="key!==c.key && party.members.includes(c.key)" :value="c.key">{{ nameOf(c.key) }}</option></select>
          <select :value="party.builds[key] || ''" aria-label="队内方案" @change="edit({builds:{...party.builds,[key]:$event.target.value || undefined}})">
            <option value="">沿用角色方案</option><option v-for="b in s.builds(key)" :key="b.id" :value="b.id">{{ labelOf(b) }}</option><option value="current">保持套装</option><option value="any">不限</option></select>
          <button class="mg-chip" :aria-pressed="(party.main || party.members[0])===key" @click="edit({main:key})">优先</button>
          <button class="mg-btn mg-btn-xs" :disabled="party.members.length===1" @click="replace(i,'')">移除</button>
        </div>
        <select v-if="party.members.length < 4" value="" aria-label="添加成员" @change="replace(party.members.length,$event.target.value); $event.target.value=''">
          <option disabled value="">＋ 添加成员</option><option v-for="c in s.options.filter(c=>!party.members.includes(c.key))" :key="c.key" :value="c.key">{{ nameOf(c.key) }}</option></select>
        <div v-if="!team" class="g-empty">{{ error || (busy ? '比较队内分配顺序…' : '至少需要两位可评分的角色') }}</div>
        <template v-else>
          <div class="g-inset g-row"><b>全队圣遗物评分 {{ score.toFixed(1) }}</b><small>{{ team.members.map(m=>nameOf(m.character.key)).join(' → ') }}</small></div>
          <Comparison v-for="m in team.members" :key="m.character.key" :member="m" :given="team.givenTo"/>
        </template>
      </template>
    </main>
    <MgDialog v-model="confirm" title="删除配装队伍？"><p>确认删除「{{ party && title(party) }}」？游戏队伍不受影响。</p><template #footer><button class="mg-btn" @click="confirm=false">取消</button><button class="mg-btn danger" @click="remove">确认删除</button></template></MgDialog>
  </div>
</template>
