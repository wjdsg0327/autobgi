<script setup>
import { computed, ref, watch } from 'vue'
import MgSegmented from '../components/MgSegmented.vue'
import { useGear, slots, nameOf, labelOf } from './useGearStore.js'
import { useJob } from './engine/gearAsk.js'
import { unpackSolo } from './engine/gearSolo.js'
import { unpackTeam } from './engine/gearTeam.js'
import PriorityView from './PriorityView.vue'
import Comparison from './Comparison.vue'
import PieceInfo from './PieceInfo.vue'

// 多人视图只在分配条件变化时重算，切换查看角色沿用同一次分配。
defineEmits(['edit'])
const s = useGear(), mode = ref('单人最佳'), lend = ref(false), expected = ref(false)
const single = computed(() => mode.value === '单人最佳')
const tries = ref({}), slot = ref('flower'), count = ref(12)
const owned = computed(() => s.source.characters.some(c => c.key === s.selected))
watch([() => s.selected, mode, lend, expected, () => s.calculation, () => s.source], () => { tries.value = {}; count.value = 12 })
const { result, error, busy } = useJob(s, 'role', () => {
  const options = { lend: lend.value, fromOthers: true, expected: expected.value }
  return single.value ? owned.value && { job: 'solo', options, character: s.selected, tries: Object.values(tries.value) } : { job: 'team', options }
})
const solo = computed(() => single.value && result.value?.member && unpackSolo(result.value, s.source.artifacts))
const team = computed(() => !single.value && result.value?.members && unpackTeam(result.value, s.source.artifacts))
const member = computed(() => solo.value?.member ?? team.value?.members.find(m => m.character.key === s.selected))
const candidates = computed(() => solo.value?.slots.find(t => t.slot === slot.value)?.candidates ?? [])
function tryPiece(piece) {
  tries.value[piece.slotKey] = s.source.artifacts.indexOf(piece)
}
</script>
<template>
  <div class="g-columns">
    <PriorityView/>
    <main class="mg-panel g-stack">
      <div class="g-row"><MgSegmented v-model="mode" :options="['单人最佳','多人分配']"/>
        <label v-if="single"><input v-model="lend" type="checkbox">借用未保护角色装备</label>
        <label><input v-model="expected" type="checkbox">按满级期望</label>
      </div>
      <div class="g-row"><b>{{ nameOf(s.selected) }}</b>
        <select aria-label="配装方案" :value="s.gear.picked[s.selected] ?? ''" @change="s.field('picked',s.selected,$event.target.value || undefined)">
          <option value="">自动 · 优先首个方案</option><option v-for="b in s.builds(s.selected)" :key="b.id" :value="b.id">{{ labelOf(b) }}</option>
          <option value="current">保持当前套装</option><option value="any">不限套装和主词条</option>
        </select><button class="mg-btn mg-btn-sm" @click="$emit('edit')">编辑方案</button>
      </div>
      <div v-if="team" class="g-row"><small>分配顺序 · {{ team.members.length }} 人</small>
        <select :value="s.selected" aria-label="查看分配结果" @change="s.selected = $event.target.value"><option v-for="m in team.members" :key="m.character.key" :value="m.character.key">{{ nameOf(m.character.key) }} · {{ m.kept ? '保护' : m.short ? '缺件' : m.next ? '已计算' : '维持' }}</option></select>
      </div>
      <div v-if="busy || error || !member" class="g-empty">{{ error || (busy ? '正在搜索配装…' : !owned ? '该角色尚未拥有，可提前设置方案与优先级。' : '暂无结果，请检查装备、评分规则或指定优先级。') }}</div>
      <template v-else>
        <Comparison :member="member" :given="team?.givenTo" :tried="solo?.tried"/>
        <template v-if="solo">
          <div class="g-row"><h3>替换试穿</h3><select v-model="slot" aria-label="试穿部位" @change="count = 12"><option v-for="(name,k) in slots" :key="k" :value="k">{{ name }}</option></select>
            <button class="mg-btn mg-btn-sm" :disabled="!solo.tried" @click="tries = {}">重置试穿</button></div>
          <small>数值为替换后的整套目标值；可连续试穿不同部位。{{ candidates.length ? '' : '此部位暂无可用候选。' }}</small>
          <div class="g-grid"><div v-for="(c,i) in candidates.slice(0,count)" :key="i" class="g-inset g-stack">
            <PieceInfo :piece="c.artifact"/><small>{{ c.fits ? '符合条件' : c.offSet ? '破坏套装' : c.offMain ? '主词条不符' : '超出属性限制' }}</small>
            <button class="mg-btn mg-btn-sm" @click="tryPiece(c.artifact)">试穿 · {{ c.reading.value.toFixed(1) }}</button>
          </div></div>
          <button v-if="candidates.length > count" class="mg-btn" @click="count += 12">更多候选</button>
        </template>
      </template>
    </main>
  </div>
</template>
