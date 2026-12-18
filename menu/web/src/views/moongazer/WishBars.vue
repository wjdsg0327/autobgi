<script setup>
import { computed } from 'vue'
import { Clock } from '@lucide/vue'
import MoongazerIcon from './MoongazerIcon.vue'
import PullTip from './PullTip.vue'
import { wishes as labels } from './upstream/i18n/zh/wishes'
import { formatNumber } from './upstream/lib/format'

const props = defineProps({ rank: Number, rows: Array, total: Number, current: Number, nominal: Number, versions: Boolean, path: String })
const a = labels.archive
// 四星间隔可能因五星而超过标称保底，刻度取完整记录中的最长间隔。
const scale = computed(() => props.rows.reduce((max, row) => Math.max(max, row.pity), Math.max(1, props.nominal, props.current)))
const rowsWithCurrent = computed(() => [{ name: a.currentInterval, pity: props.current }, ...props.rows])
</script>

<template>
  <section class="wish-bars" :data-rank="rank" :aria-label="a.intervals"
    :style="{ '--wish-count-width': `${Math.max(4, formatNumber(scale).length + 1)}ch` }">
    <header><span>{{ a.intervals }}</span><span>{{ a.barScale(scale) }}</span></header>
    <!-- 最新的间隔在前，最后一条只能从档案起点计数。 -->
    <ol :aria-label="a.newestFirst">
      <li v-for="(row, index) in rowsWithCurrent" :key="row.id ?? 'current'">
        <div v-if="versions && index && (index === 1 || row.version !== rowsWithCurrent[index - 1].version)" class="wish-bars-version">
          {{ row.version ? a.barVersion(row.version) : a.unknownVersion }}
        </div>
        <!-- 日期提示覆盖整行，鼠标和键盘共用应用提示组件。 -->
        <PullTip as="div" class="wish-bars-row" :data-current="!index || undefined" :name="row.name" :time="row.time">
          <MoongazerIcon v-if="index" :name="row.icon" :alt="row.name" :rarity="row.rank" :path="path" />
          <Clock v-else :size="16" class="wish-bars-clock" aria-hidden="true" />
          <div class="wish-bars-detail">
            <div class="wish-bars-name"><strong>{{ row.name }}</strong><small v-if="row.tag === 'radiance' || row.tag === 'guaranteed' || row.tag === 'won'" class="wish-head-tag" :data-tone="row.tag">{{ labels.tags[row.tag] }}</small></div>
            <div class="wish-bars-track" aria-hidden="true"><i :style="{ transform: `scaleX(${Math.min(1, Math.max(0, row.pity / scale))})` }" /></div>
          </div>
          <span class="wish-bars-count">{{ total ? `${index === rows.length ? '≥' : ''}${formatNumber(row.pity)}` : '—' }}</span>
        </PullTip>
      </li>
    </ol>
    <p v-if="!rows.length" class="wish-archive-empty">{{ labels.card.none(labels.card.rank(rank)) }}</p>
    <p v-if="total" class="wish-bars-edge">{{ a.intervalEdge }}</p>
  </section>
</template>
