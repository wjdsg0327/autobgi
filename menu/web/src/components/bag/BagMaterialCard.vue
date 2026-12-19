<template>
  <!-- 卡片可用单击或键盘打开；长按切换关注，触屏取消手势仍由原逻辑处理。 -->
  <article class="mat-card" :class="{ 'is-expanded': expanded }" role="button" tabindex="0"
    :aria-label="`${group.displayName}，当前 ${formatNumber(group.latest.num, group.isExternalScript)}，${group.isFollowed ? '已加入我的关注，' : ''}查看历史详情`"
    @click="handleCardClick" @keydown.enter.prevent="$emit('select', group)" @keydown.space.prevent="$emit('select', group)"
    @pointerdown="startLongPress" @pointerup="clearLongPress" @pointercancel="cancelLongPress"
    @pointerleave="clearLongPress" @pointermove="handlePointerMove" @contextmenu.prevent>
    <div class="mat-heading">
      <BagMaterialIcon :name="group.name" :category="group.category" :source="group.latest.source" :size="48" />
      <div class="mat-caption">
        <strong class="mat-name" :title="group.displayName">{{ group.displayName }}</strong>
        <small class="mat-source" :title="sourceTitle">{{ group.sourceLabel }}</small>
      </div>
    </div>
    <!-- 数量和最近变化使用独立行，长数字与未知材料名仍可读全。 -->
    <div class="mat-amount">
      <span>当前数量</span>
      <b :class="{ 'long-value': formatNumber(group.latest.num, group.isExternalScript).length > 10 }">{{ formatNumber(group.latest.num, group.isExternalScript) }}</b>
    </div>
    <div class="mat-footer">
      <span class="mat-change">最近 <b :class="deltaClass(group.latestChange)">{{ formatDelta(group.latestChange, group.isExternalScript) }}</b></span>
      <span v-if="inBlacklist" class="mat-status blocked">已屏蔽</span>
      <span v-if="group.isFollowed" class="mat-status">已关注</span>
    </div>
  </article>
</template>

<script>
import { formatNumber, formatDelta, deltaClass } from '@/utils/bagFormatters'
import BagMaterialIcon from './BagMaterialIcon.vue'

export default {
  name: 'BagMaterialCard',
  components: { BagMaterialIcon },
  // 卡片只保留展示、黑名单和关注所需参数，排序入口已经从页面移除。
  props: {
    group: { type: Object, required: true },
    inBlacklist: { type: Boolean, default: false },
    expanded: { type: Boolean, default: false }
  },
  emits: ['select', 'long-press'],
  data() {
    return {
      // 长按状态只属于当前卡片，避免多个卡片同时响应同一个计时器。
      longPressTimer: null,
      longPressTriggered: false,
      pointerStartX: 0,
      pointerStartY: 0
    }
  },
  computed: {
    sourceTitle() {
      const source = `数据来源：${this.group.sourceLabel || '游戏背包'}`
      return this.inBlacklist ? `${source}，已加入统计黑名单` : source
    }
  },
  // 复用全页数值规则，并将点击与长按分开处理，避免长按后又打开详情。
  methods: {
    formatNumber,
    formatDelta,
    deltaClass,
    startLongPress(event) {
      if (event.pointerType === 'mouse' && event.button !== 0) return
      this.clearLongPress()
      this.longPressTriggered = false
      this.pointerStartX = event.clientX
      this.pointerStartY = event.clientY
      this.longPressTimer = window.setTimeout(() => {
        this.longPressTriggered = true
        this.$emit('long-press', this.group)
      }, 600)
    },
    clearLongPress() {
      if (this.longPressTimer !== null) {
        window.clearTimeout(this.longPressTimer)
        this.longPressTimer = null
      }
    },
    cancelLongPress() {
      this.clearLongPress()
      this.longPressTriggered = false
    },
    handlePointerMove(event) {
      // 手指移动表示用户正在滚动，移动超过阈值后取消长按，避免误触。
      if (Math.hypot(event.clientX - this.pointerStartX, event.clientY - this.pointerStartY) > 12) {
        this.clearLongPress()
      }
    },
    handleCardClick() {
      if (this.longPressTriggered) {
        this.longPressTriggered = false
        return
      }
      this.$emit('select', this.group)
    }
  },
  beforeUnmount() {
    this.clearLongPress()
  }
}
</script>

<style scoped>
/* 复用望月玻璃材质和品质底色，整张卡维持可点击、可聚焦的操作区域。 */
.mat-card {
  display:flex; flex-direction:column; gap:12px; min-width:0; padding:14px; border:1px solid var(--mg-line);
  border-radius:14px; background:var(--mg-panel); color:var(--mg-text); box-shadow:var(--mg-shadow);
  backdrop-filter:blur(18px) saturate(150%); cursor:pointer; user-select:none; touch-action:pan-y;
}
.mat-card:hover, .mat-card.is-expanded { border-color:var(--mg-accent) }
.mat-card:focus-visible { outline:2px solid var(--mg-brand); outline-offset:2px }
.mat-heading { display:flex; align-items:center; gap:10px; min-width:0 }
.mat-caption { flex:1; min-width:0; display:grid; gap:2px }
.mat-name {
  overflow-wrap:anywhere;
  font-size:15px; line-height:1.35; font-weight:600; color:var(--mg-text);
}
.mat-source { min-width:0; overflow:hidden; white-space:nowrap; text-overflow:ellipsis; color:var(--mg-muted); font-size:11px }
.mat-amount, .mat-footer { display:flex; align-items:baseline; justify-content:space-between; flex-wrap:wrap; gap:4px 8px }
.mat-amount {
  min-width:0; margin-top:auto; padding:6px 9px; border-radius:8px; background:var(--mg-soft); box-shadow:var(--mg-inset);
}
.mat-amount span, .mat-change { color:var(--mg-muted); font-size:12px }
.mat-amount b { min-width:0; overflow-wrap:anywhere; font-size:19px; font-variant-numeric:tabular-nums; font-weight:600; line-height:1.35 }
.mat-amount .long-value { font-size:15px }
.mat-change { font-variant-numeric:tabular-nums; overflow-wrap:anywhere }
.mat-change b { color:var(--mg-text); font-weight:500 }
.mat-change .up { color:var(--mg-positive) } .mat-change .down { color:var(--mg-negative) }
.mat-status { padding:1px 6px; border-radius:5px; background:var(--mg-tint); color:var(--mg-accent); font-size:10px }
.mat-status.blocked { color:var(--mg-negative); background:color-mix(in srgb,var(--mg-negative) 11%,transparent) }
/* 手机双列卡片保留完整数量；名称占两行时仍与邻卡的数量栏对齐。 */
@media(max-width:560px) {
  .mat-card { gap:9px; padding:10px }
  .mat-heading { gap:7px }
  .mat-name { font-size:13px }
  .mat-amount { padding:5px 7px }
  .mat-amount b { font-size:17px }
  .mat-amount .long-value { font-size:13px }
}
</style>

<style>
/* 全局深色玻璃优先于背包页的独立主题，数量与关注状态保持原有卡片结构。 */
html[data-theme="dark"] .bag-page .mat-card {
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  color: var(--abgi-text, #f1f5f9); background: var(--abgi-surface, rgba(15, 23, 36, 0.88)); border-color: var(--abgi-border, rgba(148, 163, 184, 0.16)); backdrop-filter: blur(20px) saturate(180%); box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30));
}
html[data-theme="dark"] .bag-page .mat-card:hover,
html[data-theme="dark"] .bag-page .mat-card.is-expanded { border-color: var(--abgi-accent, #3b82f6); background: var(--abgi-surface-hover, rgba(37, 99, 235, 0.14)); }
html[data-theme="dark"] .bag-page .mat-card:focus-visible { outline-color: var(--abgi-accent, #3b82f6); }
html[data-theme="dark"] .bag-page .mat-card .mat-name,
html[data-theme="dark"] .bag-page .mat-card .mat-amount b { color: var(--abgi-text, #f1f5f9); }
html[data-theme="dark"] .bag-page .mat-card :is(.mat-source,.mat-amount span,.mat-change) { color: var(--abgi-text-secondary, #94a3b8); }
html[data-theme="dark"] .bag-page .mat-card .mat-amount { background: var(--abgi-surface-2, rgba(15, 23, 42, 0.72)); box-shadow: none; }
html[data-theme="dark"] .bag-page .mat-card .mat-change b { color: var(--abgi-text, #f1f5f9); }
html[data-theme="dark"] .bag-page .mat-card .mat-change .up { color: var(--abgi-success, #4ade80); }
html[data-theme="dark"] .bag-page .mat-card .mat-change .down { color: var(--abgi-danger, #f87171); }
html[data-theme="dark"] .bag-page .mat-card .mat-status { color: var(--abgi-accent-text, #60a5fa); background: var(--abgi-accent-soft, rgba(37, 99, 235, 0.14)); }
html[data-theme="dark"] .bag-page .mat-card .mat-status.blocked { color: var(--abgi-danger, #f87171); background: var(--abgi-surface-2, rgba(15, 23, 42, 0.72)); }
</style>
