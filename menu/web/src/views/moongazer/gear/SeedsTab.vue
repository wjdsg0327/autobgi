<script setup>
import { computed, ref } from 'vue'
import { useGear, nameOf } from './useGearStore.js'
import { useJob } from './engine/gearAsk.js'
import { CHANCES, isSeed, unpackSeeds } from './engine/gearSeeds.js'
import { withoutDropped } from './engine/gearMarks.js'
import PieceInfo from './PieceInfo.vue'
import PagedGrid from './PagedGrid.vue'

// 同件适合多位角色时展示成功概率最高者，保留联合强化推荐。
const s = useGear(), key = ref(s.options.find(c=>c.key===s.selected)?.key || ''), least = ref(0.05)
const { result, busy, error } = useJob(s, 'seeds', () => ({ job:'potential', characters:key.value ? [key.value] : s.options.map(c=>c.key) }))
const rows = computed(() => {
  const best = new Map()
  for (const item of result.value ?? []) {
    const found = withoutDropped(unpackSeeds(item,s.source.artifacts),s.gear.marks)
    for (const { seeds } of found.slots) for (const seed of seeds) {
      if (!isSeed(seed,least.value) || best.get(seed.artifact)?.chance >= seed.chance) continue
      best.set(seed.artifact,{ ...seed, character:item.character, unit:item.kind === 'weights' ? ' 个词条' : '%' })
    }
  }
  return [...best.values()].sort((a,b)=>b.chance-a.chance)
})
</script>
<template>
  <section class="mg-panel g-stack">
    <div class="g-row"><h3>五星强化潜力</h3>
      <select v-model="key" aria-label="适用角色"><option value="">全账号</option><option v-for="c in s.options" :key="c.key" :value="c.key">{{ nameOf(c.key) }}</option></select>
      <select v-model="least" aria-label="最低成功率"><option v-for="n in CHANCES" :key="n" :value="n">成功率 ≥ {{ n*100 }}%</option></select></div>
    <small>达标指强化至 +20 后优于推荐五件的满级期望。提升为成功样本的平均收益；联合强化单独标出。已排除废弃件。</small>
    <div v-if="!rows.length" class="g-empty">{{ error || (busy ? '正在模拟强化与套装替换…' : '没有达标的胚子，请检查角色是否可配齐五件。') }}</div>
    <PagedGrid v-else :rows="rows" v-slot="{row}">
      <article class="g-inset g-stack"><div class="g-row"><b>{{ nameOf(row.character) }}</b><span class="g-spacer"/><span class="g-tag">达标 {{ (row.chance*100).toFixed(1) }}%</span></div>
        <progress :value="row.chance" max="1"/><PieceInfo :piece="row.artifact"/>
        <b v-if="row.gain">成功时预期提升 {{ row.gain.by.toFixed(2) }}{{ row.unit }}</b>
        <small v-if="row.gain?.recharge">充能改善 {{ row.gain.recharge.toFixed(1) }}%</small>
        <small v-if="row.together">联合强化提升 {{ row.together.by.toFixed(2) }}{{ row.unit }}</small>
      </article>
    </PagedGrid>
  </section>
</template>
