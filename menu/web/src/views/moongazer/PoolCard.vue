<script setup>
import { computed, ref } from 'vue'
import { AlignLeft, ChartColumn, ChartPie, LayoutGrid, List, TableProperties } from '@lucide/vue'
import MoongazerIcon from './MoongazerIcon.vue'
import PullTip from './PullTip.vue'
import RadianceBadge from './RadianceBadge.vue'
import WishBars from './WishBars.vue'
import WishSequence from './WishSequence.vue'
import { rankedWishRows, wishMark, wishMarkLabel } from './wishCards'
import { luckOf } from './upstream/domain/wishes'
import { wishes as labels } from './upstream/i18n/zh/wishes'
import { formatDate, formatNumber } from './upstream/lib/format'

const props = defineProps({ card: { type: Object, required: true }, path: String, active: Boolean })
defineEmits(['full'])
const view = ref('list')
const stat = ref('stats')
const second = ref(false)
const c = labels.card
const views = [['list', List], ['grid', LayoutGrid], ['bar', AlignLeft]]
const statistics = [['stats', ChartColumn], ['ratio', ChartPie]]

// 左右两条保底采用游戏自身的叠加规则，未标明上限时仅显示当前间隔。
const top = computed(() => c.rank(props.card.top))
const range = computed(() => props.card.total ? labels.row.range(formatDate(props.card.first), formatDate(props.card.last)) : labels.row.empty)
const pity = computed(() => [
  { rank: props.card.top, label: props.card.novice ? labels.row.made : c.since(top.value), value: props.card.pity, of: props.card.of },
  { rank: props.card.second.rank, label: c.since(c.rank(props.card.second.rank)), value: props.card.second.pity, of: props.card.second.of },
])
function fill({ of, value }) { return of ? `${Math.min(100, value / of * 100)}%` : '0%' }

// 均值、最欧和最非使用最高星级，比例统计则覆盖已记录的全部星级。
const statItems = computed(() => {
  const { average, averageUp, event, of, tops } = props.card
  let best, worst
  for (const { pity } of tops) {
    best = Math.min(best ?? pity, pity)
    worst = Math.max(worst ?? pity, pity)
  }
  return [
    { label: c.average(top.value), value: average?.toFixed(2) },
    ...(event ? [{ label: c.averageUp, value: averageUp?.toFixed(2) }] : []),
    { label: c.worst, value: worst, luck: worst === undefined ? undefined : luckOf(worst, of) },
    { label: c.best, value: best, luck: best === undefined ? undefined : luckOf(best, of) },
  ]
})
const both = computed(() => props.card.top === 5 || props.card.seconds.length > 0)
const rank = computed(() => both.value && second.value ? props.card.second.rank : props.card.top)
const ranked = computed(() => rankedWishRows(props.card, rank.value))
</script>

<template>
  <article class="wish-pool-card" :aria-label="card.name">
    <!-- 卡头保留日期、完整记录入口和三种回顾方式。 -->
    <header class="wish-card-head">
      <h2>{{ card.name }}</h2><small :title="range">{{ range }}</small>
      <button v-if="card.total" type="button" class="wish-icon-button" data-no-deck-drag
        :aria-label="c.full" :title="c.full" @click="$emit('full')"><TableProperties :size="16" aria-hidden="true" /></button>
      <div class="wish-card-segment" role="group" :aria-label="c.viewLabel(card.name)" data-no-deck-drag>
        <button v-for="[key, icon] in views" :key="key" type="button" :aria-pressed="view === key" :aria-label="c.views[key]" :title="c.views[key]" @click="view = key">
          <component :is="icon" :size="16" aria-hidden="true" />
        </button>
      </div>
    </header>

    <!-- 牌组侧叠时保留轮廓和保底，详细档案只在前排挂载。 -->
    <section class="wish-card-overview">
      <div class="wish-card-total">
        <div><b>{{ formatNumber(card.total) }}</b><small>{{ labels.row.pulls }}</small></div>
        <div v-if="card.chips.length || card.radiance" class="wish-card-badges">
          <span v-for="chip in card.chips" :key="chip.label" class="wish-head-tag" :data-tone="chip.tone" :title="chip.tip">{{ chip.label }}</span>
          <RadianceBadge v-if="card.radiance && active" :value="card.radiance" />
        </div>
      </div>
      <div class="wish-card-pity">
        <div v-for="bar in pity" :key="bar.rank" class="wish-pity-box" :data-rank="bar.rank"
          :title="bar.of ? `${bar.label} ${bar.value} / ${bar.of}` : `${bar.label} ${bar.value}`">
          <i :style="{ width: fill(bar) }" aria-hidden="true"></i><span>{{ bar.label }}</span><b>{{ bar.value }}</b>
        </div>
      </div>
    </section>

    <template v-if="active">
      <section class="wish-card-overview">
        <div class="wish-card-segment wish-card-stat-switch" role="group" :aria-label="c.statLabel(card.name)" data-no-deck-drag>
          <button v-for="[key, icon] in statistics" :key="key" type="button" :aria-pressed="stat === key" @click="stat = key">
            <component :is="icon" :size="14" aria-hidden="true" />{{ c[key] }}
          </button>
        </div>
        <div v-if="stat === 'stats'" class="wish-card-stat" :style="{ gridTemplateColumns: `repeat(${statItems.length}, minmax(0,1fr))` }">
          <div v-for="metric in statItems" :key="metric.label"><small>{{ metric.label }}</small><b :data-luck="metric.luck">{{ metric.value ?? '—' }} <small v-if="metric.value !== undefined">{{ labels.row.pulls }}</small></b></div>
        </div>
        <div v-else class="wish-card-ratio">
          <div class="wish-ratio-track" aria-hidden="true"><i v-for="row in card.counts" :key="row.rank" :data-rank="row.rank" :style="{ flexGrow: row.count }" /></div>
          <div class="wish-ratio-labels">
            <span v-for="row in card.counts" :key="row.rank"><i :data-rank="row.rank" aria-hidden="true" />{{ c.rank(row.rank) }} <b>{{ formatNumber(row.count) }}</b><small v-if="card.total">{{ labels.row.rate(row.count / card.total) }}</small></span>
          </div>
        </div>
      </section>

      <!-- 列表展示逐抽序列，格子与条形可切换至低一档星级。 -->
      <div class="wish-card-body">
        <p v-if="!card.total" class="wish-archive-empty">{{ c.none(top) }}</p>
        <WishSequence v-else-if="view === 'list'" :card="card" :path="path" />
        <section v-else class="wish-card-ranked">
          <div v-if="both" class="wish-card-segment" role="group" :aria-label="labels.row.rarityLabel(card.name)" data-no-deck-drag>
            <button type="button" :aria-pressed="!second" @click="second = false">{{ top }}</button>
            <button type="button" :aria-pressed="second" @click="second = true">{{ c.rank(card.second.rank) }}</button>
          </div>
          <WishBars v-if="view === 'bar'" :rank="rank" :rows="ranked.rows" :current="ranked.current" :nominal="ranked.nominal"
            :total="card.total" :versions="card.group === 'genshin'" :path="path" />
          <ul v-else-if="ranked.rows.length" class="wish-card-grid" :aria-label="c.listLabel(card.name, c.rank(rank))">
            <li v-for="pull in ranked.rows" :key="pull.id">
              <PullTip :name="pull.name" :time="pull.time">
                <MoongazerIcon :name="pull.icon" :alt="pull.name" :path="path" :rarity="pull.rank" />
                <span class="wish-grid-name">{{ pull.name }}</span>
                <b class="wish-grid-count" :data-rank="rank" :data-luck="rank === card.top ? luckOf(pull.pity, ranked.nominal) : undefined">{{ pull.pity }}</b>
                  <small v-if="card.event && rank === card.top && wishMark(pull.tag)" class="wish-head-tag" :data-tone="wishMark(pull.tag)">{{ wishMarkLabel(pull.tag) }}</small>
              </PullTip>
            </li>
          </ul>
          <p v-else class="wish-archive-empty">{{ c.none(c.rank(rank)) }}</p>
        </section>
      </div>
    </template>
  </article>
</template>
