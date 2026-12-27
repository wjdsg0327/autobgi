<template>
  <!-- 背包每种材料以游戏品质底色的图标、名称、持有量与增减值独立排列。 -->
  <article v-if="kind === 'materials'" class="mg-card item-card bag-card">
    <MoongazerIcon :name="item.icon" :rarity="item.rarity || 1" :alt="item.name" :path="path" />
    <div class="bag-content"><button type="button" class="mg-btn ghost mg-btn-xs bag-name" :aria-label="'查看' + item.name + '数量走势'" @click="$emit('trend')">{{ item.name }}</button><div class="bag-amount"><b>{{ formatNumber(item.count) }}</b><small v-if="item.change" :class="item.change > 0 ? 'gain' : 'loss'">{{ item.change > 0 ? '+' : '−' }}{{ formatNumber(Math.abs(item.change)) }}</small></div></div>
    <button type="button" class="mg-chip mg-icon-btn mg-btn-xs" :aria-pressed="pinned" :disabled="pinDisabled" :aria-label="(pinned ? '取消关注' : '关注') + item.name" :title="pinned ? '取消关注' : '关注物品'" @click="$emit('pin')">{{ pinned ? '★' : '☆' }}</button>
  </article>
  <!-- 圣遗物将主属性、词条以及装备位置分层显示，未激活的词条保留标识。 -->
  <article v-else-if="kind === 'artifacts'" class="mg-card item-card relic-card">
    <div class="item-head"><MoongazerIcon :name="item.icon" :rarity="item.artifact.rarity" :alt="item.name" :path="path" />
      <div class="item-caption"><strong :title="item.name">{{ item.name }}</strong><small>{{ text.game.slots[item.artifact.slotKey] }}</small></div>
      <StarFilled v-if="item.artifact.astralMark" class="gold" aria-label="星标" /><LockOutlined v-if="item.artifact.lock" aria-label="已锁定" /><span class="level-label">+{{ item.artifact.level }}</span>
    </div>
    <div class="main-stat"><span>{{ statName(item.artifact.mainStatKey) }}</span><b>{{ main }}</b></div>
    <div class="substats"><div v-for="s in item.artifact.substats" :key="s.key"><span>{{ statName(s.key) }}</span>{{ formatStat(s.key,s.value) }}</div>
      <div class="pending" v-for="s in item.artifact.unactivatedSubstats" :key="s.key"><span>{{ statName(s.key) }}（待激活）</span>{{ formatStat(s.key,s.value) }}</div></div>
    <footer class="item-foot"><span>{{ item.wielder ? text.artifacts.wielder(item.wielder) : '未装备' }}</span><span v-if="item.artifact.elixirCrafted" class="bonus">{{ text.artifacts.elixir }}</span><span v-if="item.artifact.totalRolls != null">{{ text.artifacts.rolls(item.artifact.totalRolls) }}</span></footer>
  </article>
  <!-- 角色与武器共用头像标题和星级标签；角色蓝字天赋来自命座带来的实际加成。 -->
  <component v-else :is="kind === 'characters' ? 'button':'article'" class="mg-card item-card" :class="'kind-'+kind" @click="kind === 'characters' && $emit('open')">
    <span class="item-head">
      <MoongazerIcon class="head-icon" :name="item.icon" :element="item.element" :rarity="kind === 'weapons' ? item.rarity : undefined" :alt="item.name" :path="path" />
      <span class="item-caption"><span class="name-line"><strong>{{ item.name }}</strong><span v-if="item.rarity" class="star-chip" :data-stars="item.rarity">{{ item.rarity }}★</span></span><small>{{ item.type }}</small></span>
      <RightOutlined v-if="kind === 'characters'" /><LockOutlined v-else-if="item.weapon.lock" aria-label="已锁定" />
    </span>
    <span v-if="kind === 'characters'" class="stat-blocks char-blocks">
      <span><small>等级</small><b>{{ item.character.level }}</b></span><span><small>命座</small><b>{{ item.character.constellation }}命</b></span>
      <span><small>好感</small><b>{{ item.info.friendship ?? '—' }}</b></span><span><small>天赋</small><b><template v-for="(t,i) in item.info.talents" :key="t.key"><i v-if="i">/</i><em :class="{boost:t.boosted}">{{ t.total }}</em></template></b></span>
    </span>
    <span v-if="kind === 'characters' && friendship" class="friendship-block" :title="friendship.left != null ? '距离满级还需 ' + friendship.left + ' 好感经验' : friendship.label"><progress v-if="friendship.percent != null" :value="friendship.percent" max="100" :aria-label="item.name + '当前等级好感进度'"/><small>{{ friendship.percent != null && friendship.level < 10 ? friendship.percent + '% · ' : '' }}{{ friendship.label }}</small></span>
    <span v-if="kind === 'weapons'" class="stat-blocks"><span><small>等级</small><b>{{ item.weapon.level }} <i>/ {{ levelCap(item.weapon.ascension) }}</i></b></span><span><small>精炼</small><b>精{{ item.weapon.refinement }}</b></span></span>
    <span v-if="kind === 'characters'" class="item-foot gear-lines">
      <span class="weapon-row"><span v-if="item.info.weapon" class="gear-line weapon-line"><MoongazerIcon :name="item.info.weapon.icon" :alt="item.info.weapon.name" :title="weaponHint" :rarity="item.info.weapon.rarity" :path="path" /><span>{{ item.info.weapon.name }}</span><small>精{{ item.info.weapon.refinement }}</small></span><small v-else class="no-weapon">未装备武器</small><span v-if="item.info.mark" class="artifact-mark">圣遗物评分 <b>{{ item.info.mark.total.toFixed(1) }} · {{ item.info.mark.grade }}</b></span></span>
       <span v-if="item.info.sets?.length" class="gear-sets"><span v-for="s in item.info.sets" :key="s.key" class="gear-line"><MoongazerIcon :name="s.icon" :alt="s.name" :title="setHint(s)" :rarity="s.rarity" :path="path" /><span>{{ s.name }}</span><i>×{{ s.count }}</i></span></span>
       <small v-else-if="!item.info.sets">未装备圣遗物</small>
    </span>
    <span v-else class="item-foot"><template v-if="item.wielder"><MoongazerIcon :name="item.wielder.icon" :alt="item.wielder.name" :path="path" /><small>装备于</small><span>{{ item.wielder.name }}</span></template><small v-else>未装备</small></span>
  </component>
</template>
<script setup>
import { computed } from 'vue'
import { LockOutlined, RightOutlined, StarFilled } from '@ant-design/icons-vue'
import MoongazerIcon from './MoongazerIcon.vue'
import { setEffects, weaponPassive } from './upstream/domain/names'
import { levelCap, formatStat, mainStatValue, statName } from './upstream/domain/builds'
import { formatNumber } from './upstream/lib/format'
import { text } from './upstream/i18n'

// 主属性依据该件圣遗物的星级和强化等级查询望月客户端数值表。
const props = defineProps({item:Object,kind:String,path:String,friendship:Object,pinned:Boolean,pinDisabled:Boolean})
defineEmits(['open', 'pin', 'trend'])
// 鼠标悬浮时展示精炼对应的武器效果及各档套装需求，详情页也可用触屏展开查看。
const weaponHint = computed(() => {
  const weapon = props.item.info?.weapon
  if (!weapon) return ''
  const passive = weaponPassive(weapon.key,weapon.refinement)
  return [weapon.name,passive?.name,passive?.segments.map(segment=>segment.text).join('')].filter(Boolean).join('\n')
})
function setHint(set) {
  return [set.name,...setEffects(set.key).map(effect=>effect.need+' 件套 · '+effect.text)].join('\n')
}
const main = computed(() => {
  const a=props.item.artifact
  const value=mainStatValue(a.rarity,a.mainStatKey,a.level)
  return value == null ? '—' : formatStat(a.mainStatKey,value)
})
</script>
<style scoped>
/* 卡片的尺寸、栏数、图标和分隔线分别匹配四个数据页。 */
.mg .item-card { min-width:0; display:flex; flex-direction:column; text-align:left; border-radius:14px; padding:14px; gap:12px; font-variant-numeric:tabular-nums }
.item-head,.name-line,.gear-line,.gear-sets,.item-foot,.bag-amount { display:flex; align-items:center; min-width:0; gap:8px }
.item-head { gap:12px }
.item-caption { flex:1; min-width:0; display:grid; gap:2px }
.item-caption strong { font-size:15px; line-height:1.35 }
.item-caption strong,.gear-line > span:not(.mg-item-icon) { overflow:hidden; white-space:nowrap; text-overflow:ellipsis }
.item-caption small,.item-foot small { font-size:12px; color:var(--mg-muted) }
.head-icon { width:52px; height:52px; border-radius:12px; font-size:18px }
.item-head > .anticon { color:var(--mg-muted); font-size:14px }
.star-chip,.level-label,.bonus { flex:none; padding:1px 6px; border-radius:6px; font-weight:600; font-size:11px; color:var(--mg-muted); background:var(--mg-soft); white-space:nowrap }
.star-chip[data-stars="5"] { background:#c89b3c29; color:#7d5a0f }
.star-chip[data-stars="4"] { background:#966ee624; color:#6941b3 }
.star-chip[data-stars="3"],.bonus { background:var(--mg-tint); color:var(--mg-accent) }
:global(.mg-dark .star-chip[data-stars="5"]) { color:#e5c07b }
:global(.mg-dark .star-chip[data-stars="4"]) { color:#c9b0f7 }
.stat-blocks { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:6px }
.char-blocks { grid-template-columns:repeat(3,minmax(0,1fr)) max-content }
.stat-blocks > span { min-width:0; display:flex; flex-direction:column; border-radius:8px; background:var(--mg-soft); padding:5px 8px }
.stat-blocks small { color:var(--mg-muted); font-size:11px }
.stat-blocks b { font-size:14px; font-weight:600; white-space:nowrap }
.stat-blocks i { color:var(--mg-muted); font-weight:400; font-style:normal }
.stat-blocks em { font-style:normal }
.boost,.bonus { color:var(--mg-accent) }
.item-foot { border-top:1px solid var(--mg-line); padding-top:10px; margin-top:auto; font-size:12px }
.item-foot .mg-item-icon { width:24px; height:24px; border-radius:6px; font-size:11px }
.gear-lines { flex-direction:column; align-items:stretch; gap:6px; margin-top:0 }
.gear-line > small { margin-left:auto }
.weapon-row { display:flex; align-items:center; gap:8px; min-width:0 }
.weapon-line { flex:1; min-width:0 }
.no-weapon { flex:1; min-width:0 }
.gear-sets { gap:10px; color:var(--mg-muted) }
.gear-sets .gear-line { min-width:0; max-width:100%; gap:5px }
.gear-sets i { flex:none; font-style:normal }
.mg .relic-card { gap:10px }
.relic-card .item-head { gap:8px }
.relic-card .mg-item-icon { width:44px; height:44px; border-radius:10px }
.relic-card .item-caption strong { font-size:14px }
.relic-card .level-label { font-size:12px }
.relic-card .gold { color:#ba903b }
.main-stat,.substats > div { display:flex; align-items:baseline; justify-content:space-between; gap:8px; font-size:13px }
.main-stat span,.pending { color:var(--mg-muted) }
.main-stat b { font-size:20px; font-weight:600 }
.substats { display:grid; gap:3px }
.relic-card .item-foot > :first-child { flex:1 }
.mg .bag-card { padding:10px 12px; gap:12px; flex-direction:row; align-items:center; border-radius:12px; font-size:13px; line-height:1.35 }
.bag-card .mg-item-icon { width:40px; height:40px; border-radius:10px }
.bag-amount { align-items:baseline; gap:6px; flex-wrap:wrap }
.bag-amount b { font-size:16px }
/* 关注按钮独立于走势入口，键盘操作不会误触卡片动作。 */
.bag-content { flex:1; min-width:0 }
.bag-card .bag-name { justify-content:flex-start; text-align:left; white-space:normal; padding:0; min-height:24px }
.friendship-block { display:grid; gap:4px; color:var(--mg-muted); font-size:11px }
.friendship-block progress { appearance:none; width:100%; height:4px; border:0; border-radius:9px; background:var(--mg-inset-bg); accent-color:var(--mg-accent) }
.friendship-block progress::-webkit-progress-bar { background:var(--mg-inset-bg); border-radius:9px }
.friendship-block progress::-webkit-progress-value { background:var(--mg-accent); border-radius:9px }
.friendship-block progress::-moz-progress-bar { background:var(--mg-accent); border-radius:9px }
.gain { color:var(--mg-positive) }
.loss { color:var(--mg-negative,#ab5156) }
.artifact-mark { display:flex; align-items:center; gap:6px; flex:none; color:var(--mg-muted); font-size:12px; white-space:nowrap }
.artifact-mark b { color:var(--mg-accent) }
@media(max-width:440px){.mg .bag-card { padding:8px; gap:7px }.bag-card .mg-item-icon { width:34px; height:34px }}
</style>
