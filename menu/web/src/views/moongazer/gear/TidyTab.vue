<script setup>
import { computed, ref, shallowRef } from 'vue'
import MgContextMenu from '../components/MgContextMenu.vue'
import MgDialog from '../components/MgDialog.vue'
import { statName, formatStat } from '../upstream/domain/builds.js'
import { useGear, slots, nameOf, setName } from './useGearStore.js'
import { useJob } from './engine/gearAsk.js'
import { KEEP_GRADES, KEEP_CHANCES, verdictOf } from './engine/gearTidy.js'
import { lockable } from './engine/ingame.js'
import { pinnedPiece } from './engine/gearPins.js'
import { partiesOf } from './engine/gearParties.js'
import PagedGrid from './PagedGrid.vue'
import PieceInfo from './PieceInfo.vue'

// 基础清单立即可用，评分和需求在后台完成后再显示判定。
const emit = defineEmits(['help'])
const s = useGear(), set = ref(''), slot = ref(''), level = ref(''), mark = ref(''), usage = ref('')
const grade = ref('SS'), chance = ref(0.1), notice = ref('')
const sets = computed(() => [...new Set(s.source.artifacts.map(a => a.setKey))].sort((a,b)=>setName(a).localeCompare(setName(b),'zh')))
const { result, error, busy } = useJob(s, 'tidy', () => ({ job:'tidy', grade:grade.value,
  characters:s.options.map(c=>c.key), teams:partiesOf(s.source,s.calculation).saved,
  options:{ expected:false, fromOthers:true } }))
const labels = { keep:'保留', drop:'废弃', none:'未标记' }
const reason = { kept:'手动保留', dropped:'手动废弃', worn:'装备中', star:'星标', elixir:'定轨制作', used:'配装需求', seed:'强化潜力', grade:'满级评分', reach:'达标概率' }
const rows = computed(() => s.source.artifacts.flatMap((artifact,i) => {
  const marked = s.gear.marks[artifact.guid], facts = result.value?.[i]
  if ((set.value && artifact.setKey !== set.value) || (slot.value && artifact.slotKey !== slot.value) ||
    (level.value !== '' && artifact.level !== level.value) || (mark.value && (marked ?? 'none') !== mark.value)) return []
  const used = facts?.used?.length, worn = !!artifact.location
  if ((usage.value === 'worn' && !worn) || (usage.value === 'need' && !used) ||
    (usage.value === 'free' && (!facts || worn || used))) return []
  const verdict = facts && verdictOf({ ...facts, artifact, mark:marked }, { grade:grade.value, chance:chance.value })
  return [{ artifact, marked, verdict, facts, i }]
}))

// 仅用游戏 GUID 落库，防止通过快照下标将标记错误迁移到另一件。
function assign(piece, value) {
  if (lockable(piece)) s.field('marks', piece.guid, value)
}
const current = shallowRef(), menu = ref(false), x = ref(0), y = ref(0), pinDialog = ref(false), owner = ref('')
function show(event, piece) {
  current.value = piece
  x.value = event.clientX
  y.value = event.clientY
  menu.value = true
}
const items = computed(() => [
  ...['keep','drop','none'].map(id => ({ id, label:id==='none'?'取消标记':`标记${labels[id]}`, disabled:!current.value || !lockable(current.value) })),
  { separator:true }, { id:'pin', label:'固定给角色', disabled:!s.options.length },
  { id:'copy', label:'复制圣遗物信息' }, { id:'game', label:'加锁 / 解锁 / 加星标 / 定位 / 换上' },
])
const isPin = computed(() => current.value && owner.value && pinnedPiece(s.gear.pins,owner.value,current.value.slotKey,s.source.artifacts) === current.value)
async function action({ id }) {
  const p = current.value
  if (id === 'game') return emit('help')
  if (id === 'pin') {
    owner.value = s.options.find(c=>c.key===s.selected)?.key || s.options[0]?.key
    pinDialog.value = true
  } else if (id === 'copy') {
    const line = v => `${statName(v.key)} ${formatStat(v.key,v.value)}`
    const text = [`${setName(p.setKey)} · ${slots[p.slotKey]} +${p.level} · ${nameOf(p.location) || '背包'}`,
      statName(p.mainStatKey), ...p.substats.map(line), ...p.unactivatedSubstats.map(v=>'待激活 '+line)].join('\n')
    try { await navigator.clipboard.writeText(text); notice.value = '圣遗物信息已复制' }
    catch { notice.value = '无法访问剪贴板，请手动复制：'+text }
  } else assign(p,id==='none'?undefined:id)
}
</script>
<template>
  <section class="mg-panel g-stack">
    <div class="g-row"><h3>圣遗物整理</h3><small>建议保留条件</small>
      <select v-model="grade" aria-label="最低评级"><option v-for="v in KEEP_GRADES" :key="v">{{ v }}</option></select>
      <select v-model="chance" aria-label="最低达标概率"><option v-for="v in KEEP_CHANCES" :key="v" :value="v">达标 ≥ {{ v*100 }}%</option></select>
      <span class="g-spacer"/><button class="mg-btn mg-btn-sm" @click="emit('help')">加锁 / 解锁 / 加星标 / 定位 / 换上 · 客户端</button>
    </div>
    <div class="g-row">
      <select v-model="set" aria-label="套装"><option value="">全部套装</option><option v-for="k in sets" :key="k" :value="k">{{ setName(k) }}</option></select>
      <select v-model="slot" aria-label="部位"><option value="">全部部位</option><option v-for="(v,k) in slots" :key="k" :value="k">{{ v }}</option></select>
      <select v-model="level" aria-label="等级"><option value="">全部等级</option><option v-for="n in 21" :key="n" :value="n-1">+{{ n-1 }}</option></select>
      <select v-model="mark" aria-label="标记"><option value="">全部标记</option><option v-for="(v,k) in labels" :key="k" :value="k">{{ v }}</option></select>
      <select v-model="usage" aria-label="需求"><option value="">全部用途</option><option value="worn">装备中</option><option value="need">配装需要</option><option value="free">闲置且无需求</option></select>
    </div>
    <small role="status">{{ error || (busy ? '正在计算全账号需求、强化潜力和评级…' : '右键或点击更多操作。保留建议不会自动修改标记。') }} {{ notice }}</small>
    <PagedGrid :rows="rows" :size="60" v-slot="{row}">
      <article class="g-inset g-stack" @contextmenu.prevent="show($event,row.artifact)">
        <div class="g-row"><span class="g-tag">{{ labels[row.marked || 'none'] }}</span><small>{{ row.artifact.rarity }} 星 {{ row.artifact.lock ? '· 已锁' : '' }}</small><span class="g-spacer"/>
          <button class="mg-btn mg-btn-xs" aria-label="更多操作" @click="show($event,row.artifact)">•••</button></div>
        <PieceInfo :piece="row.artifact"/>
        <template v-if="row.verdict">
          <b :class="row.verdict.keep ? 'g-accent' : ''">{{ row.verdict.keep ? '保留' : '可废弃' }} · {{ reason[row.verdict.reason.kind] }} {{ row.verdict.reason.grade }} {{ row.verdict.reason.chance != null ? (row.verdict.reason.chance*100).toFixed(1)+'%' : '' }}</b>
          <small v-if="row.facts.used?.length">需求：{{ row.facts.used.map(nameOf).join('、') }}</small>
        </template>
        <div v-if="lockable(row.artifact)" class="g-row">
          <button v-for="k in ['keep','drop','none']" :key="k" class="mg-btn mg-btn-xs" :disabled="(row.marked || 'none')===k" @click="assign(row.artifact,k==='none'?undefined:k)">{{ k==='none'?'清除标记':labels[k] }}</button>
        </div><small v-else>标记需要带游戏编号的五星圣遗物</small>
      </article>
    </PagedGrid>
    <MgContextMenu v-model="menu" :x="x" :y="y" :items="items" @select="action"/>
    <MgDialog v-model="pinDialog" title="固定圣遗物"><select v-model="owner" aria-label="固定给角色"><option v-for="c in s.options" :key="c.key" :value="c.key">{{ nameOf(c.key) }}</option></select>
      <p>固定会替换该角色同部位的固定件。保护状态可能使固定暂不生效。</p>
      <template #footer><button class="mg-btn primary" @click="s.pin(owner,current);pinDialog=false">{{ isPin ? '取消固定' : '确认固定' }}</button></template>
    </MgDialog>
  </section>
</template>
