<script setup>
import { computed, ref } from 'vue'
import MoongazerIcon from '../MoongazerIcon.vue'
import { names } from './engine/tables.js'
import { elementOf } from './engine/builds.js'
import { pickOrder, placeInTier, tierOf } from './engine/gearTiers.js'
import { useGear, nameOf } from './useGearStore.js'

// 档位按桌面端顺序排列；取消勾选即保护角色当前装备。
defineProps({ simple: Boolean })
const s = useGear(), search = ref(''), missing = ref(false)
const rows = computed(() => {
  const order = pickOrder(s.gear.tiers)
  const rank = key => order.includes(key) ? order.indexOf(key) : Infinity
  return s.roster.filter(c => (!c.missing || missing.value) && nameOf(c.key).includes(search.value.trim()))
    .sort((a,b) => Number(!!a.missing) - Number(!!b.missing) || rank(a.key) - rank(b.key))
})
function toggle(key) {
  const kept = new Set(s.gear.kept)
  if (kept.has(key)) kept.delete(key)
  else kept.add(key)
  s.update({ kept: [...kept] })
}
// 自动档位排在第五档之后，每步跨一档，末档下移恢复自动。
function move(key, step) {
  const at = tierOf(s.gear.tiers,key)
  s.update({ tiers:placeInTier(s.gear.tiers,key,(at < 0 ? 5 : at) + step) })
}
</script>

<template>
  <aside class="mg-panel g-stack">
    <div class="g-row"><h3>{{ simple ? '选择角色' : '角色优先级' }}</h3><span class="g-spacer"/><label><input v-model="missing" type="checkbox">未拥有</label></div>
    <input v-model="search" type="search" placeholder="搜索角色" aria-label="搜索角色">
    <small v-if="!simple">Ⅰ 先分配，未勾选的角色保留原装备。</small>
    <div class="g-list">
      <div v-for="c in rows" :key="c.key" class="g-person g-row" :class="{chosen:s.selected === c.key}">
        <input v-if="!simple && !c.missing" type="checkbox" :checked="!s.gear.kept.includes(c.key)" :aria-label="nameOf(c.key)+'参与分配'" @change="toggle(c.key)">
        <button class="g-who g-row" @click="s.selected = c.key">
          <MoongazerIcon :name="names.characters[c.key]?.icon" :alt="nameOf(c.key)" :element="elementOf(c.key)" :path="s.path" :rarity="names.characters[c.key]?.rarity"/>
          <span>{{ nameOf(c.key) }}<small>{{ c.missing ? '未拥有' : `${c.constellation} 命 · Lv.${c.level}` }}</small></span>
        </button>
        <select v-if="!simple" :aria-label="nameOf(c.key)+'优先级'" :value="tierOf(s.gear.tiers,c.key)" @change="s.update({ tiers: placeInTier(s.gear.tiers,c.key,Number($event.target.value)) })">
          <option :value="-1">自动</option><option v-for="(n,i) in ['Ⅰ','Ⅱ','Ⅲ','Ⅳ','Ⅴ']" :key="i" :value="i">{{ n }}</option>
        </select>
      </div>
      <small v-if="!rows.length">没有匹配角色</small>
    </div>
    <div v-if="!simple && s.selected" class="g-row"><b>{{ nameOf(s.selected) }}</b><span class="g-spacer"/>
      <button class="mg-btn mg-btn-xs" :disabled="tierOf(s.gear.tiers,s.selected)===0" @click="move(s.selected,-1)">↑ 上移</button>
      <button class="mg-btn mg-btn-xs" :disabled="tierOf(s.gear.tiers,s.selected)===-1" @click="move(s.selected,1)">↓ 下移</button>
    </div>
  </aside>
</template>
