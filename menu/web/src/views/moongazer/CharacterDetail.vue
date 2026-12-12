<template>
 <section class="mg-work detail">
   <!-- 顶部顺序与头像栏都跟随进入详情时的角色筛选与排序。 -->
   <header class="detail-head"><div><button class="back" aria-label="返回角色列表" @click="emit('back')"><LeftOutlined /> 角色</button><span>/</span><strong>{{ data.name }}</strong></div>
     <div><small>第 {{ index+1 }} / {{ order.length }} 个</small><button class="mg-btn" @click="move(-1)"><LeftOutlined /> 上一个</button><button class="mg-btn" @click="move(1)">下一个 <RightOutlined /></button></div>
   </header>
   <div class="detail-layout">
    <nav class="mg-panel portraits" ref="rail" aria-label="切换角色">
      <button v-for="r in portraits" :key="r.key" :title="r.name" :aria-label="r.name" :aria-pressed="r.key === key" @click="emit('select',r.key)"><MoongazerIcon :name="r.icon" :alt="r.name" :element="r.element" :path="path" /></button>
    </nav>
    <div class="detail-content" :key="key">
      <div class="mg-panel hero">
        <div class="hero-who"><MoongazerIcon class="hero-avatar" :name="data.icon" :element="data.element" :alt="data.name" :path="path" />
         <div><h1>{{ data.name }} <span v-if="data.rarity" class="rarity">{{ data.rarity }}★</span></h1><p v-if="profile?.title">{{ profile.title }}</p>
         <small>{{ [data.element && (profile?.vision || '神之眼') + ' · '+text.game.elements[data.element], profile?.constellation, text.game.weaponTypes[data.weapon]].filter(Boolean).join('　') }}</small>
         <small v-if="info?.obtainedAt">{{ formatDate(info.obtainedAt) }} 加入</small></div>
        </div>
        <div class="hero-nums"><div><small>等级</small><b>{{ character.level }} <small>/ {{ levelCap(character.ascension) }}</small></b></div><div><small>命座</small><b>{{ character.constellation }}命</b></div><div><small>好感</small><b><HeartOutlined /> {{ info?.friendship ?? '—' }}</b></div></div>
      </div>
      <div class="detail-columns">
       <div class="detail-stack">
        <section class="mg-panel"><div class="title-line"><h2>命之座</h2><small>{{ profile?.constellation }}</small><small class="push">{{ character.constellation }} / 6</small></div>
         <div class="const-grid"><details v-for="(item,i) in cons" :key="item.name" class="talent-tile" :class="{locked:character.constellation<=i}">
           <summary><MoongazerIcon :name="item.icon" :alt="item.name" :path="path" /><span><small>第 {{ i+1 }} 命</small><b>{{ item.name }}</b></span></summary><p>{{ item.text }}</p>
         </details></div><small v-if="!cons.length">未读取到命之座</small>
        </section>
        <section class="mg-panel"><h2>天赋</h2>
         <details v-for="talent in ['auto','skill','burst']" :key="talent" class="talent-row"><summary>
          <MoongazerIcon :name="talents.talents?.[talent]?.icon" :alt="text.game.talents[talent]" :path="path" />
          <span class="grow"><b>{{ text.game.talents[talent] }}</b> <small>{{ talents.talents?.[talent]?.name }}</small><span class="meter"><i :style="{width:Math.min(100,levels[talent].total / 13*100)+'%'}"></i></span></span><strong>Lv.{{ levels[talent].total }}</strong>
         </summary><p>{{ talents.talents?.[talent]?.text }}</p></details>
         <details v-for="item in talents.passives" :key="item.name" class="talent-row"><summary><MoongazerIcon :name="item.icon" :alt="item.name" :path="path" /><span>{{ item.name }}</span><small class="push">固有天赋</small></summary><p>{{ item.text }}</p></details>
        </section>
        <section class="mg-panel"><h2>武器</h2><template v-if="weapon">
         <div class="equipment-head"><MoongazerIcon :name="gear.icon" :rarity="gear.rarity" :alt="gear.name" :path="path"/><div><strong>{{ gear.name }}</strong><small>Lv.{{ weapon.level }} / {{ levelCap(weapon.ascension) }} · 精{{ weapon.refinement }}</small></div></div>
         <div v-if="weaponStat" class="mg-kv"><small>基础攻击力</small><b>{{ formatStat('atk',weaponStat.atk) }}</b></div>
         <div v-if="weaponStat?.sub" class="mg-kv"><small>{{ statName(weaponStat.sub.key) }}</small><b>{{ formatStat(weaponStat.sub.key,weaponStat.sub.value) }}</b></div>
         <details v-if="passive" class="talent-row"><summary>{{ passive.name }}</summary><p>{{ passive.segments.map(s=>s.text).join('') }}</p></details>
        </template><small v-else>未装备武器</small></section>
       </div>
       <div class="detail-stack">
        <section class="mg-panel"><div class="title-line"><h2>属性面板</h2><small>{{ text.characterDetail.statsHint }}</small></div>
         <div v-if="stats" class="stats-grid"><div v-for="r in statLines" :key="r.key" class="stat-line"><span>{{ statName(r.key) }}</span><b>{{ r.total }}</b><small>{{ r.base }} <em v-if="r.bonus">+{{ r.bonus }}</em></small></div></div>
         <small v-else>当前图鉴缺少该角色的属性数据。</small>
        </section>
        <section class="mg-panel"><div class="title-line"><h2>圣遗物</h2><span v-for="[set,count] in sets" :key="set" class="set-chip" :title="setEffects(set).map(s=>s.need+' 件套 · '+s.text).join('\n')">{{ lookup('artifactSets',set).name }} ×{{ count }}</span></div>
         <div class="pieces"><div v-for="a in artifacts" :key="a.slotKey" class="piece">
            <div class="equipment-head"><MoongazerIcon :name="artifactIcon(a.setKey,a.slotKey)" :rarity="a.rarity" :alt="lookup('artifactSets',a.setKey).name" :path="path" />
             <div><strong>{{ statName(a.mainStatKey) }} {{ mainValue(a) }}</strong><small>{{ text.game.slots[a.slotKey] }} · {{ lookup('artifactSets',a.setKey).name }}</small></div><span class="push">+{{ a.level }}</span></div>
            <div v-for="sub in a.substats" :key="sub.key" class="mg-kv"><span>{{ statName(sub.key) }}</span>{{ formatStat(sub.key,sub.value) }}</div>
            <div v-for="sub in a.unactivatedSubstats" :key="sub.key" class="mg-kv"><small>{{ statName(sub.key) }}（待激活）</small>{{ formatStat(sub.key,sub.value) }}</div>
         </div></div><small v-if="!artifacts.length">未装备圣遗物</small>
        </section>
        <section class="mg-panel"><h2>较上一份快照</h2><p v-for="(line,i) in changes" :key="i">{{ line.label }} {{ line.change?.text }}</p><small v-if="!changes.length">{{ previous ? '无变化' : '暂无可对比的快照' }}</small></section>
       </div>
      </div>
    </div>
   </div>
 </section>
</template>
<script setup>
import { computed, ref, watch, nextTick } from 'vue'
import { LeftOutlined, RightOutlined, HeartOutlined } from '@ant-design/icons-vue'
import { SLOTS } from './upstream/domain/good'
import MoongazerIcon from './MoongazerIcon.vue'
import { characterData, characterProfile, characterTalents, constellations, lookup, setEffects, weaponData, weaponPassive } from './upstream/domain/names'
import { artifactIcon, levelCap, formatStat, statName, mainStatValue, talentLevels, wielderKey } from './upstream/domain/builds'
import { BASE_STATS, OTHER_STATS, characterStats, weaponStats } from './upstream/domain/stats'
import { characterChanges } from './upstream/features/characters/changes'
import { formatDate } from './upstream/lib/format'
import { text } from './upstream/i18n'

// 普通角色与各元素旅行者遵循望月的装备归属和命座天赋加成规则。
const props = defineProps({character:Object, account:Object, order:Array, previous:Object, path:String})
const emit = defineEmits(['back','select'])
const key = computed(() => props.character.key)
const data = computed(() => characterData(key.value))
const info = computed(() => props.account.characterInfo.get(key.value))
const profile = computed(() => characterProfile(key.value))
const cons = computed(() => constellations(key.value))
const talents = computed(() => characterTalents(key.value))
const levels = computed(() => talentLevels(props.character))
const weapon = computed(() => props.account.weapons.find(w => w.location === wielderKey(key.value)))
const gear = computed(() => weapon.value && weaponData(weapon.value.key))
const weaponStat = computed(() => weapon.value && weaponStats(weapon.value))
const passive = computed(() => weapon.value && weaponPassive(weapon.value.key,weapon.value.refinement))
const artifacts = computed(() => props.account.artifacts.filter(a => a.location === wielderKey(key.value)).sort((a,b) => SLOTS.indexOf(a.slotKey)-SLOTS.indexOf(b.slotKey)))
const sets = computed(() => {
  const counts = new Map()
  for (const a of artifacts.value) counts.set(a.setKey, (counts.get(a.setKey) || 0) + 1)
  return [...counts]
})
const stats = computed(() => characterStats(props.character,weapon.value,artifacts.value))
const changes = computed(() => props.previous ? characterChanges(props.account,props.previous,key.value) : [])
function mainValue(a) {
  const value = mainStatValue(a.rarity,a.mainStatKey,a.level)
  return value == null ? '—' : formatStat(a.mainStatKey,value)
}

// 角色栏分别按横向和纵向滚动，保证切换角色不会把整个页面滚走。
const rail = ref(null)
const portraits = computed(() => props.order.map(r=>({key:r.key,...characterData(r.key)})))
const index = computed(() => props.order.findIndex(r=>r.key===key.value))
function move(step) {
  const list=props.order
  if (list.length) emit('select',list[(index.value+step+list.length)%list.length].key)
}
watch([key,rail],async () => {
  await nextTick()
  const box=rail.value, target=box?.querySelector('[aria-pressed=true]')
  if (!target) return
  const b=box.getBoundingClientRect(),t=target.getBoundingClientRect()
  if (t.left<b.left || t.right>b.right) box.scrollLeft+=t.left-b.left-box.clientWidth/2+t.width/2
  if (t.top<b.top || t.bottom>b.bottom) box.scrollTop+=t.top-b.top-box.clientHeight/2+t.height/2
})
// 基础属性展示白字与加成；其他属性只列常规项、有加成的项及角色自身元素。
const statLines=computed(() => {
  if (!stats.value) return []
  const stat=stats.value, always=['eleMas','critRate_','critDMG_','enerRech_']
  const shown=OTHER_STATS.filter(k=>always.includes(k) || k===data.value.element+'_dmg_' || stat[k]>0)
  return [...BASE_STATS.map(k=>({key:k,total:formatStat(k,stat[k].total),base:formatStat(k,stat[k].base),bonus:formatStat(k,Math.round(stat[k].total)-Math.round(stat[k].base))})),
    ...shown.map(k=>({key:k,total:formatStat(k,stat[k])}))]
})
</script>
<style scoped>
/* 头像栏和详情主体跟随望月桌面布局，手机把头像栏改为可触摸横滚。 */
.detail { max-width:1240px; width:100%; margin:auto; gap:16px }
.detail-head,.detail-head > div,.hero,.hero-who,.title-line,.equipment-head,.talent-row summary,.talent-tile summary { display:flex; align-items:center; gap:9px; min-width:0 }
.detail-head,.hero { flex-wrap:wrap; justify-content:space-between }
.detail-head .back { border:0; background:transparent; color:var(--mg-muted); padding:5px; cursor:pointer }
.detail-layout { display:flex; align-items:flex-start; gap:16px; min-width:0 }
.detail .portraits { position:sticky; top:20px; display:flex; flex-direction:column; align-items:center; flex:none; width:74px; gap:9px; max-height:calc(100dvh - 110px); overflow:auto; scrollbar-width:none; padding:10px 8px }
.portraits button { border:0; border-radius:12px; padding:0; background:transparent; display:flex; flex:none }
.portraits button[aria-pressed=true] { outline:2px solid var(--mg-accent); outline-offset:1px }
.portraits .mg-item-icon { width:54px; height:54px; border-radius:12px; --badge-size:18px }
.detail-content,.detail-stack { display:grid; gap:16px; min-width:0; align-content:start }
.detail-content { flex:1 }
.detail-columns { display:grid; grid-template-columns:minmax(0,1fr) minmax(0,1.5fr); gap:16px }
.detail .mg-panel { border-radius:14px }
.detail h2 { font-size:15px; margin-bottom:8px }
.hero { gap:14px; padding:20px }
.hero-who { gap:16px }
.hero-who small,.equipment-head small { display:block }
.hero .hero-avatar { width:96px; height:96px; border-radius:20px; --badge-size:32px }
.rarity,.set-chip { font-size:11px; padding:2px 6px; border-radius:6px; background:var(--mg-tint); color:var(--mg-accent); vertical-align:middle }
.hero-nums,.const-grid,.stats-grid,.pieces { display:grid; gap:8px; min-width:0 }
.hero-nums { grid-template-columns:repeat(3,minmax(66px,1fr)); flex:1 1 230px; max-width:360px }
.hero-nums > div,.piece,.talent-tile { border-radius:10px; background:var(--mg-soft); padding:9px 12px }
.hero-nums small,.hero-nums b { display:block }
.hero-nums b { font-size:18px; font-weight:600 }
.hero-nums b small { display:inline }
.title-line { flex-wrap:wrap; margin-bottom:8px; gap:6px }
.title-line h2 { margin:0 }
.push { margin-left:auto }
.const-grid,.pieces,.stats-grid { grid-template-columns:repeat(auto-fit,minmax(min(100%,186px),1fr)) }
.const-grid { grid-template-columns:repeat(2,minmax(0,1fr)) }
.talent-tile { padding:7px }
.talent-tile summary,.talent-row summary { list-style:none; cursor:pointer; font-size:13px }
.talent-tile .mg-item-icon,.talent-row .mg-item-icon,.piece .mg-item-icon { width:34px; height:34px; border-radius:7px }
.talent-tile small,.talent-tile b { display:block; font-size:12px }
.talent-tile.locked .mg-item-icon { opacity:.48; filter:grayscale(.6) }
.talent-row { border-bottom:1px solid var(--mg-line); padding:8px 0 }
details p { font-size:12px; white-space:pre-line; color:var(--mg-muted); margin-top:6px }
.grow { flex:1; min-width:0 }
.meter { display:block; height:4px; background:var(--mg-soft); border-radius:4px; margin-top:5px }
.meter i { display:block; height:100%; background:var(--mg-accent); border-radius:inherit }
.stat-line,.piece .mg-kv { display:flex; align-items:baseline; gap:6px; font-size:13px; font-variant-numeric:tabular-nums }
.stat-line { border-bottom:1px solid var(--mg-line); padding:5px 0 }
.stat-line > span { flex:1; color:var(--mg-muted) }
.stat-line em { font-style:normal; color:var(--mg-accent) }
.piece .mg-kv { padding:2px 0 }
.piece .equipment-head { margin-bottom:6px; font-size:13px }
@media(max-width:1150px){.detail-columns { grid-template-columns:minmax(0,1fr) minmax(0,1.13fr) }.const-grid { grid-template-columns:1fr }}
@media(max-width:900px){.detail-columns { grid-template-columns:1fr }.const-grid { grid-template-columns:repeat(2,minmax(0,1fr)) }}
@media(max-width:650px){.detail-layout { flex-direction:column }.detail-content { width:100% }.detail .portraits { flex-direction:row; position:static; width:100%; max-width:100%; overflow-x:auto; padding:8px 9px }.portraits .mg-item-icon { width:40px; height:40px }.hero .hero-avatar { width:68px; height:68px; --badge-size:24px }.detail-head > div { gap:5px }}
</style>
