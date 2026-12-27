<script setup>
import { computed } from 'vue'
import { useGear, nameOf, setName, slots, labelOf } from './useGearStore.js'
import { pinnedPiece, withoutPin } from './engine/gearPins.js'
import { wielderKey } from './engine/builds.js'
import { groupOf, keepsWorn, losesPieces } from './engine/gearTeam.js'
import PieceInfo from './PieceInfo.vue'

// 团队让出后以实际归属为准，单人试穿只替换预览，不改写快照。
const props = defineProps({ member: Object, tried: Object, given: Map })
const s = useGear()
const key = computed(() => props.member.character.key)
const group = computed(() => groupOf(props.member, !!props.given && losesPieces(props.member, props.given)))
const stay = computed(() => !props.tried && keepsWorn(props.member,props.given))
const next = computed(() => props.tried?.next ?? (stay.value ? null : props.member.next) ?? props.member.now)
const picks = computed(() => props.tried?.picks ?? (stay.value ? null : props.member.picks) ?? props.member.worn)
const change = computed(() => props.member.now.value > 0 ? (next.value / props.member.now.value - 1) * 100 : null)
const plan = computed(() => s.builds(key.value).find(b => b.id === props.member.by))
const fmt = n => n.toLocaleString('zh-CN', { maximumFractionDigits: 1 })
const at = (list, slot) => list.find(p => p.artifact.slotKey === slot)?.artifact
function sets(list) {
  const counts = new Map()
  for (const { artifact: a } of list) counts.set(a.setKey, (counts.get(a.setKey) || 0) + 1)
  return [...counts].filter(([,n]) => n >= 2).map(([k,n]) => `${setName(k)} ×${n >= 4 ? 4 : 2}`).join(' + ') || '散件'
}
const rows = computed(() => Object.keys(slots).map(slot => {
  const current = at(props.member.worn, slot), piece = at(picks.value, slot)
  const pinned = pinnedPiece(s.gear.pins, key.value, slot, s.source.artifacts)
  return { slot, current, piece, pinned, hasPin: s.gear.pins[wielderKey(key.value)]?.[slot] }
}))
</script>
<template>
  <section class="g-stack">
    <div class="g-row"><h3>{{ nameOf(key) }}</h3><span class="g-tag">{{ plan ? labelOf(plan) : member.by === 'current' ? '维持套装' : '不限套装' }}</span>
      <small>{{ tried ? '试穿预览' : member.kept && given ? '已保护原装备' : member.blocked ? '固定件与条件冲突' : member.short ? '方案缺件，已放宽条件' : group === 'choose' ? '需权衡收益与属性限制' : stay ? '建议维持当前配置' : member.pins.length ? '满足固定件要求' : '按属性限制与目标收益推荐' }}</small>
    </div>
    <div class="g-inset g-row g-metric">
      <div><small>{{ next.kind === 'weights' ? '词条评分' : next.title || next.entry }}</small><strong>{{ fmt(member.now.value) }} → {{ fmt(next.value) }}</strong></div>
      <strong :class="change < 0 ? 'g-error' : 'g-accent'">{{ change === null ? '—' : `${change > 0 ? '+' : ''}${change.toFixed(2)}%` }}</strong>
      <div><small>元素充能效率</small>{{ fmt(member.now.stats.enerRech_) }}% → {{ fmt(next.stats.enerRech_) }}%</div>
      <small>{{ next.outside > 0 || next.short > 0 ? '属性或充能未达标' : '符合属性区间' }}</small>
    </div>
    <div class="g-compare"><b>当前 · {{ sets(member.worn) }}</b><b>{{ tried ? '试穿' : '推荐' }} · {{ sets(picks) }}</b></div>
    <div v-for="row in rows" :key="row.slot" class="g-compare g-slot">
      <div><PieceInfo :piece="row.current"/><button v-if="row.current && row.current !== row.piece" class="mg-btn mg-btn-xs" @click="s.pin(key,row.current)">{{ row.pinned === row.current ? '取消固定' : '固定当前' }}</button></div>
      <div><PieceInfo :piece="row.piece"/><div class="g-row">
        <small>{{ row.current === row.piece ? '不变' : '替换' }}</small>
        <button v-if="row.piece" class="mg-btn mg-btn-xs" @click="s.pin(key,row.piece)">{{ row.pinned === row.piece ? '取消固定' : '固定给'+nameOf(key) }}</button>
        <button v-if="row.hasPin && (!row.pinned || (row.pinned !== row.piece && row.pinned !== row.current))" class="mg-btn mg-btn-xs" @click="s.update({pins:withoutPin(s.gear.pins,key,row.slot)})">清除未生效固定</button>
      </div></div>
    </div>
  </section>
</template>
