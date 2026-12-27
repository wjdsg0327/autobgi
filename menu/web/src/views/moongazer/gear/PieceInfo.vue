<script setup>
import MoongazerIcon from '../MoongazerIcon.vue'
import { artifactIcon, formatStat, statName } from '../upstream/domain/builds.js'
import { useGear, setName, nameOf, slots } from './useGearStore.js'
import { mainStatValue } from './engine/builds.js'

// 使用同一展示顺序区分已生效与尚未激活的副词条。
defineProps({ piece: Object, compact: Boolean })
const s = useGear()
</script>
<template>
  <div v-if="piece" class="g-piece">
    <div class="g-row">
      <MoongazerIcon :path="s.path" :name="artifactIcon(piece.setKey,piece.slotKey)" :alt="slots[piece.slotKey]" :rarity="piece.rarity"/>
      <div><b>{{ setName(piece.setKey) }} +{{ piece.level }}</b>
        <small>{{ slots[piece.slotKey] }} · {{ nameOf(piece.location) || '背包' }} {{ piece.astralMark ? '★' : '' }} {{ piece.elixirCrafted ? '定轨' : '' }}</small></div>
    </div>
    <div>{{ statName(piece.mainStatKey) }} {{ formatStat(piece.mainStatKey, mainStatValue(piece.rarity,piece.mainStatKey,piece.level) ?? 0) }}</div>
    <small v-if="!compact">{{ piece.substats.map(v => statName(v.key)+' '+formatStat(v.key,v.value)).join(' · ') }}</small>
    <span class="g-accent" v-for="v in piece.unactivatedSubstats" :key="v.key">待激活 · {{ statName(v.key) }} {{ formatStat(v.key,v.value) }}</span>
  </div>
  <small v-else>空槽</small>
</template>
