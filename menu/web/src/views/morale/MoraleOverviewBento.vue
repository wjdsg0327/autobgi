<template>
  <!-- 顶层收益与来源构成组成桌面双栏 Bento 布局。 -->
  <section class="overview-bento" :aria-busy="isLoading">
    <div class="overview-top-grid">
      <!-- 胡桃主收益卡通过主题渐变保持人物背景柔和且文字清晰。 -->
      <article class="mora-glass-card hero-card">
        <div class="hero-copy">
          <div class="hero-eyebrow">
            <GenshinLedgerIcon kind="mora" />
            <span>本期摩拉收益 · MORA</span>
          </div>
          <strong
            class="hero-mora-amount"
            :class="mainIncomeAmountClass"
            :title="rawTotalFormatted"
          >
            {{ mainIncomeAmount }}
          </strong>
          <div class="hero-meta-row">
            <span v-if="showExactTotal" class="hero-meta-pill" :title="rawTotalFormatted">
              精确值 {{ rawTotalFormatted }}
            </span>
            <span class="hero-meta-pill">{{ formatCount(totalSourceCount) }} 条原始来源</span>
            <span
              v-if="previousPeriodChange !== null"
              class="hero-meta-pill change-pill"
              :class="changeBadgeClass"
            >
              {{ changeBadgeText }}
            </span>
          </div>
        </div>
        <span v-if="isLoading" class="hero-loading-mark" aria-label="收益数据加载中"></span>
      </article>

      <!-- 分类金额和占比条展示本期收益构成。 -->
      <article class="mora-glass-card composition-card">
        <header class="composition-heading">
          <div class="composition-title">
            <GenshinLedgerIcon kind="records" />
            <div>
              <h2>收益构成</h2>
              <p>各类旅行札记来源</p>
            </div>
          </div>
          <span class="mora-badge is-accent">{{ formatCount(totalSourceCount) }} 条来源</span>
        </header>

        <div v-if="sourceCategoryRows.length" class="composition-list">
          <div v-for="row in sourceCategoryRows" :key="row.key" class="composition-row">
            <div class="composition-row-heading">
              <span class="category-label">
                <i class="category-dot" :style="{ backgroundColor: row.color }"></i>
                <strong>{{ row.label }}</strong>
                <small>{{ formatCount(row.count) }}{{ row.unit }}</small>
              </span>
              <span class="category-amount" :title="formatMorale(row.morale)">
                {{ formatLedgerAmount(row.morale) }}
                <small>{{ formatShare(row.share) }}</small>
              </span>
            </div>
            <div class="composition-track" aria-hidden="true">
              <span
                class="composition-fill"
                :style="{ width: shareWidth(row.share), backgroundColor: row.color }"
              ></span>
            </div>
          </div>
        </div>
        <div v-else class="composition-empty" role="status">
          {{ isLoading ? '正在整理收益来源…' : '当前周期暂无收益来源' }}
        </div>
      </article>
    </div>

    <!-- 分类明细网格支持精英档位和其他来源的触屏气泡查看。 -->
    <section class="metric-section" aria-labelledby="morale-metric-heading">
      <header class="metric-section-heading">
        <div>
          <h2 id="morale-metric-heading">收益明细</h2>
          <p>总怪包含精英怪与小怪 · 点击或悬浮带「细分」标记的卡片查看详情</p>
        </div>
      </header>

      <div v-if="sourceMetricCards.length" class="metric-grid">
        <template v-for="row in sourceMetricCards" :key="row.key">
          <a-popover
            v-if="hasBreakdownPopover(row)"
            :trigger="['hover', 'focus', 'click']"
            placement="top"
            overlay-class-name="mora-breakdown-popover"
          >
            <template #content>
              <div class="breakdown-content">
                <template v-if="row.key === 'elite'">
                  <h3>精英怪摩拉档位</h3>
                  <div v-if="eliteMoraleBreakdown.length" class="breakdown-list">
                    <div v-for="item in eliteMoraleBreakdown" :key="item.morale" class="breakdown-row">
                      <span>{{ formatCount(item.morale) }} 摩拉</span>
                      <strong>{{ formatCount(item.count) }} 只</strong>
                    </div>
                  </div>
                  <p v-else class="breakdown-empty">当前周期暂无精英怪收益</p>
                </template>
                <template v-else>
                  <h3>探索与其他来源</h3>
                  <div class="breakdown-list">
                    <div v-for="item in otherMoraleBreakdown" :key="item.action" class="breakdown-row other-breakdown-row">
                      <span>{{ item.action }}</span>
                      <strong>{{ formatCount(item.count) }} 次 · {{ formatLedgerAmount(item.morale) }} 摩拉</strong>
                      <small>{{ formatShare(item.share) }}</small>
                    </div>
                  </div>
                </template>
              </div>
            </template>

            <article
              class="mora-glass-card tier-glass-card has-breakdown"
              role="button"
              tabindex="0"
              :style="{ '--tier-color': row.color }"
              :aria-label="`${row.label}收益细分`"
            >
              <span class="tier-top-glow"></span>
              <span class="mora-badge is-accent tier-breakdown-badge">细分</span>
              <div class="tier-heading">
                <GenshinLedgerIcon :kind="iconKind(row.key)" />
                <div>
                  <h3>{{ row.label }}</h3>
                  <p>{{ row.note }}</p>
                </div>
              </div>
              <div class="tier-numbers">
                <strong class="tier-count" :title="`${formatCount(row.count)}${row.unit}`">
                  {{ formatCount(row.count) }}<span class="tier-unit">{{ row.unit }}</span>
                </strong>
                <div class="tier-submetrics">
                  <span class="tier-amount" :title="formatMorale(row.morale)">
                    {{ formatLedgerAmount(row.morale) }} 摩拉
                  </span>
                  <span class="tier-share">{{ formatShare(row.share) }}</span>
                </div>
                <small class="tier-avg">单次均值：{{ formatAverageMorale(row) }}</small>
              </div>
              <div class="tier-track" aria-hidden="true">
                <span :style="{ width: shareWidth(row.share), backgroundColor: row.color }"></span>
              </div>
            </article>
          </a-popover>

          <article
            v-else
            class="mora-glass-card tier-glass-card"
            :style="{ '--tier-color': row.color }"
          >
            <span class="tier-top-glow"></span>
            <div class="tier-heading">
              <GenshinLedgerIcon :kind="iconKind(row.key)" />
              <div>
                <h3>{{ row.label }}</h3>
                <p>{{ row.note }}</p>
              </div>
            </div>
            <div class="tier-numbers">
              <strong class="tier-count" :title="`${formatCount(row.count)}${row.unit}`">
                {{ formatCount(row.count) }}<span class="tier-unit">{{ row.unit }}</span>
              </strong>
              <div class="tier-submetrics">
                <span class="tier-amount" :title="formatMorale(row.morale)">
                  {{ formatLedgerAmount(row.morale) }} 摩拉
                </span>
                <span class="tier-share">{{ formatShare(row.share) }}</span>
              </div>
              <small class="tier-avg">单次均值：{{ formatAverageMorale(row) }}</small>
            </div>
            <div class="tier-track" aria-hidden="true">
              <span :style="{ width: shareWidth(row.share), backgroundColor: row.color }"></span>
            </div>
          </article>
        </template>
      </div>
      <div v-else class="metric-empty mora-glass-card" role="status">
        {{ isLoading ? '正在加载收益明细…' : '当前周期暂无收益明细' }}
      </div>
    </section>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import GenshinLedgerIcon from '../../components/GenshinLedgerIcon.vue'
import { formatCount, formatLedgerAmount, formatMorale, formatShare, shareWidth } from './moraleFormatters.js'

// 组件仅接收父级已计算的收益与分类明细，不修改业务统计口径。
const props = defineProps({
  mainIncomeAmount: { type: String, required: true },
  mainIncomeAmountClass: { type: String, default: 'is-regular' },
  rawTotalFormatted: { type: String, required: true },
  totalSourceCount: { type: Number, default: 0 },
  previousPeriodChange: { type: Number, default: null },
  isLoading: { type: Boolean, default: false },
  sourceCategoryRows: {
    type: Array,
    default: () => []
  },
  sourceMetricCards: {
    type: Array,
    default: () => []
  },
  eliteMoraleBreakdown: {
    type: Array,
    default: () => []
  },
  otherMoraleBreakdown: {
    type: Array,
    default: () => []
  }
})

// 由精确金额推导展示条件，并按环比方向标记收益变化。
const showExactTotal = computed(() => {
  const amount = Number(String(props.rawTotalFormatted).replace(/,/g, ''))
  return Number.isFinite(amount) && Math.abs(amount) >= 10000
})

const changeBadgeClass = computed(() => {
  if (props.previousPeriodChange > 0) return 'is-success'
  if (props.previousPeriodChange < 0) return 'is-danger'
  return 'is-warning'
})

const changeBadgeText = computed(() => {
  const change = Number(props.previousPeriodChange || 0)
  const prefix = change > 0 ? '+' : ''
  return `环比 ${prefix}${change.toFixed(1)}%`
})

// 单次均值取整后格式化，避免卡片出现多位小数。
function formatAverageMorale(row) {
  if (!row?.count || row.count <= 0) return '-'
  return formatLedgerAmount(Math.round(Number(row.morale || 0) / Number(row.count)))
}

// 只有契约规定的精英怪和存在细分数据的其他分类显示分档气泡。
function hasBreakdownPopover(row) {
  return row.key === 'elite' || (row.key === 'other' && props.otherMoraleBreakdown.length > 0)
}

// 使用现有图集中的类别图标，其他大额击杀仍归入怪物图标。
function iconKind(key) {
  const iconKinds = {
    total: 'monster',
    monster: 'monster',
    'other-large': 'monster',
    elite: 'elite',
    small: 'small',
    chest: 'chest',
    task: 'task',
    exploration: 'exploration',
    other: 'other'
  }
  return iconKinds[key] || 'mora'
}
</script>

<style scoped>
/* Bento 顶层收益区在宽屏下保留主收益优先的双列比例。 */
.overview-bento {
  display: grid;
  gap: 24px;
  min-width: 0;
}

.overview-top-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.35fr) minmax(0, 1fr);
  gap: 18px;
  min-width: 0;
}

/* 胡桃主卡以左侧文字保护渐变保留右侧人物细节。 */
.mora-glass-card.hero-card {
  display: flex;
  min-height: 264px;
  align-items: stretch;
  padding: 28px 30px;
  background-image:
    linear-gradient(108deg, rgba(255, 246, 250, 0.96) 0%, rgba(255, 240, 247, 0.88) 38%, rgba(255, 232, 243, 0.32) 64%, rgba(255, 228, 240, 0.08) 100%),
    url('@/assets/hu-tao-morale-card.webp');
  background-position: center, right 68%;
  background-size: cover, cover;
  background-repeat: no-repeat;
  background-attachment: scroll, scroll;
}

:global(html[data-theme="dark"]) .mora-glass-card.hero-card {
  background-image:
    linear-gradient(108deg, rgba(9, 15, 27, 0.96) 0%, rgba(15, 23, 36, 0.86) 40%, rgba(15, 23, 36, 0.34) 66%, rgba(15, 23, 36, 0.10) 100%),
    url('@/assets/hu-tao-morale-card.webp');
  background-position: center, right 68%;
  background-size: cover, cover;
  background-repeat: no-repeat;
  background-attachment: scroll, scroll;
}

.hero-copy {
  display: flex;
  width: min(100%, 560px);
  flex-direction: column;
  align-items: flex-start;
  justify-content: center;
}

.hero-eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 6px 12px 6px 8px;
  border: 1px solid rgba(195, 102, 139, 0.2);
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.66);
  color: #8e3a5a;
  font-size: 12px;
  font-weight: 800;
  letter-spacing: 0.03em;
}

.hero-eyebrow :deep(.genshin-ledger-icon) {
  --game-icon-size: 25px;
}

.hero-mora-amount {
  display: block;
  max-width: 100%;
  margin: 18px 0 22px;
  color: #4a152b;
  font-size: clamp(42px, 5.4vw, 70px);
  font-weight: 850;
  letter-spacing: -0.055em;
  line-height: 1.04;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
  text-shadow: 0 2px 16px rgba(255, 255, 255, 0.58);
}

.hero-mora-amount.is-long {
  font-size: clamp(36px, 4.6vw, 58px);
}

.hero-mora-amount.is-dense {
  font-size: clamp(30px, 3.8vw, 48px);
}

.hero-mora-amount.is-micro {
  font-size: clamp(26px, 3.2vw, 40px);
}

:global(html[data-theme="dark"]) .hero-eyebrow {
  border-color: rgba(251, 191, 36, 0.25);
  background: rgba(15, 23, 36, 0.58);
  color: #fcd34d;
}

:global(html[data-theme="dark"]) .hero-mora-amount {
  color: #f8fafc;
  text-shadow: 0 2px 18px rgba(2, 8, 23, 0.66);
}

.hero-meta-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.hero-meta-pill {
  display: inline-flex;
  min-height: 30px;
  align-items: center;
  padding: 5px 10px;
  border: 1px solid rgba(195, 102, 139, 0.2);
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.68);
  color: #663349;
  font-size: 11px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.hero-meta-pill.is-success {
  border-color: rgba(34, 160, 107, 0.25);
  background: rgba(236, 255, 245, 0.86);
  color: #16734c;
}

.hero-meta-pill.is-warning {
  border-color: rgba(200, 138, 30, 0.28);
  background: rgba(255, 247, 224, 0.88);
  color: #8a5b0c;
}

.hero-meta-pill.is-danger {
  border-color: rgba(225, 67, 112, 0.25);
  background: rgba(255, 239, 245, 0.9);
  color: #b42350;
}

:global(html[data-theme="dark"]) .hero-meta-pill {
  border-color: rgba(148, 163, 184, 0.22);
  background: rgba(9, 15, 27, 0.62);
  color: #e2e8f0;
}

:global(html[data-theme="dark"]) .hero-meta-pill.is-success {
  border-color: rgba(74, 222, 128, 0.24);
  background: rgba(22, 101, 52, 0.32);
  color: #86efac;
}

:global(html[data-theme="dark"]) .hero-meta-pill.is-warning {
  border-color: rgba(251, 191, 36, 0.24);
  background: rgba(120, 83, 15, 0.32);
  color: #fcd34d;
}

:global(html[data-theme="dark"]) .hero-meta-pill.is-danger {
  border-color: rgba(248, 113, 113, 0.25);
  background: rgba(127, 29, 29, 0.3);
  color: #fca5a5;
}

.hero-loading-mark {
  position: absolute;
  right: 18px;
  bottom: 18px;
  width: 9px;
  height: 9px;
  border-radius: 50%;
  background: var(--mora-accent);
  box-shadow: 0 0 0 5px var(--mora-accent-soft);
  animation: hero-loading-pulse 1.5s ease-in-out infinite;
}

/* 加载提示以轻微呼吸反馈更新状态，不改变卡片布局。 */
@keyframes hero-loading-pulse {
  50% { opacity: 0.42; transform: scale(0.8); }
}

/* 收益构成列表将金额和占比对齐，保留每类的主题色标识。 */
.composition-card {
  display: flex;
  min-width: 0;
  flex-direction: column;
  padding: 22px;
}

.composition-heading,
.composition-title,
.composition-row-heading,
.category-label,
.category-amount {
  display: flex;
  align-items: center;
}

.composition-heading {
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 18px;
}

.composition-title {
  min-width: 0;
  gap: 10px;
}

.composition-title :deep(.genshin-ledger-icon) {
  --game-icon-size: 38px;
}

.composition-title h2,
.composition-title p,
.metric-section-heading h2,
.metric-section-heading p,
.tier-heading h3,
.tier-heading p {
  margin: 0;
}

.composition-title h2 {
  color: var(--mora-ink);
  font-size: 16px;
  font-weight: 800;
}

.composition-title p {
  margin-top: 3px;
  color: var(--mora-muted);
  font-size: 11px;
}

.composition-list {
  display: grid;
  gap: 14px;
}

.composition-row-heading {
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 7px;
}

.category-label {
  min-width: 0;
  gap: 7px;
  color: var(--mora-ink);
}

.category-label strong {
  overflow: hidden;
  font-size: 12px;
  font-weight: 750;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.category-label small,
.category-amount small {
  color: var(--mora-muted);
  font-size: 10px;
  font-weight: 600;
  white-space: nowrap;
}

.category-dot {
  width: 8px;
  height: 8px;
  flex: 0 0 auto;
  border-radius: 50%;
  box-shadow: 0 0 0 3px color-mix(in srgb, currentColor 12%, transparent);
}

.category-amount {
  flex: 0 0 auto;
  gap: 8px;
  color: var(--mora-ink);
  font-size: 12px;
  font-weight: 800;
  font-variant-numeric: tabular-nums;
}

.composition-track,
.tier-track {
  overflow: hidden;
  height: 6px;
  border-radius: 999px;
  background: rgba(128, 110, 121, 0.12);
}

.composition-fill,
.tier-track span {
  display: block;
  height: 100%;
  border-radius: inherit;
  box-shadow: 0 0 12px color-mix(in srgb, currentColor 24%, transparent);
  transition: width 320ms ease;
}

.composition-empty,
.metric-empty {
  display: grid;
  min-height: 120px;
  place-items: center;
  color: var(--mora-muted);
  font-size: 13px;
}

/* 收益明细网格随视口收缩，卡片共享顶部色线和轻量进度槽。 */
.metric-section {
  display: grid;
  gap: 14px;
  min-width: 0;
}

.metric-section-heading {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  padding: 0 2px;
}

.metric-section-heading h2 {
  color: var(--mora-ink);
  font-size: 19px;
  font-weight: 850;
  letter-spacing: -0.02em;
}

.metric-section-heading p {
  margin-top: 5px;
  color: var(--mora-muted);
  font-size: 11px;
  line-height: 1.5;
}

.metric-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(235px, 1fr));
  gap: 14px;
  min-width: 0;
}

.tier-glass-card {
  display: flex;
  min-width: 0;
  min-height: 184px;
  flex-direction: column;
  padding: 18px;
  border-color: color-mix(in srgb, var(--tier-color, var(--mora-accent)) 24%, var(--mora-border));
  cursor: default;
  transition: transform 180ms ease, border-color 180ms ease, box-shadow 180ms ease;
}

.tier-glass-card[role="button"] {
  cursor: pointer;
}

.tier-glass-card:hover,
.tier-glass-card:focus-visible {
  transform: translateY(-2px);
  border-color: color-mix(in srgb, var(--tier-color, var(--mora-accent)) 48%, var(--mora-border));
  box-shadow: var(--mora-shadow), 0 10px 28px color-mix(in srgb, var(--tier-color, var(--mora-accent)) 12%, transparent);
}

.tier-glass-card:focus-visible {
  outline: 3px solid color-mix(in srgb, var(--tier-color, var(--mora-accent)) 35%, transparent);
  outline-offset: 3px;
}

.tier-top-glow {
  position: absolute;
  top: 0;
  right: 18px;
  left: 18px;
  height: 2px;
  border-radius: 0 0 999px 999px;
  background: linear-gradient(90deg, transparent, var(--tier-color, var(--mora-accent)), transparent);
  box-shadow: 0 0 12px color-mix(in srgb, var(--tier-color, var(--mora-accent)) 36%, transparent);
}

.tier-breakdown-badge {
  position: absolute;
  z-index: 3;
  top: 12px;
  right: 12px;
}

.tier-heading {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 9px;
  padding-right: 0;
}

.tier-glass-card.has-breakdown .tier-heading {
  padding-right: 44px;
}

.tier-heading :deep(.genshin-ledger-icon) {
  --game-icon-size: 34px;
}

.tier-heading > div {
  min-width: 0;
}

.tier-heading h3 {
  overflow: hidden;
  color: var(--mora-ink);
  font-size: 13px;
  font-weight: 800;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tier-heading p {
  overflow: hidden;
  margin-top: 3px;
  color: var(--mora-muted);
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tier-numbers {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 16px 0 14px;
}

.tier-count {
  color: var(--mora-ink);
  font-size: 22px;
  font-weight: 850;
  line-height: 1.15;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.tier-unit {
  margin-left: 3px;
  color: var(--mora-sub);
  font-size: 13px;
  font-weight: 700;
}

.tier-submetrics {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 4px 8px;
}

.tier-amount {
  color: var(--mora-gold);
  font-size: 14px;
  font-weight: 800;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.tier-share {
  color: var(--mora-sub);
  font-size: 12px;
  font-weight: 750;
  font-variant-numeric: tabular-nums;
}

.tier-avg {
  color: var(--mora-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}

.tier-track {
  height: 5px;
  margin-top: auto;
}

.metric-empty {
  min-height: 132px;
  padding: 20px;
}

/* 弹层内容沿用页面局部排版，浮层外观由 WS-1 的全局根类处理。 */
.breakdown-content {
  min-width: 190px;
  max-width: min(360px, calc(100vw - 48px));
  color: var(--mora-ink);
}

.breakdown-content h3 {
  margin: 0 0 10px;
  color: var(--mora-ink);
  font-size: 12px;
  font-weight: 800;
}

.breakdown-list {
  display: grid;
  gap: 8px;
}

.breakdown-row {
  display: grid;
  grid-template-columns: 1fr auto;
  align-items: center;
  gap: 8px;
  padding: 7px 9px;
  border: 1px solid var(--mora-border);
  border-radius: 10px;
  background: var(--mora-subcard-bg);
  font-size: 11px;
}

.breakdown-row strong {
  color: var(--mora-ink);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}

.other-breakdown-row {
  grid-template-columns: minmax(0, 1fr) auto;
}

.other-breakdown-row > span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.other-breakdown-row > strong {
  text-align: right;
}

.other-breakdown-row > small {
  grid-column: 1 / -1;
  color: var(--mora-muted);
  font-size: 10px;
}

.breakdown-empty {
  margin: 0;
  color: var(--mora-muted);
  font-size: 11px;
}

/* 平板与手机分别按方案收为三列和两列，窄屏不产生横向滚动。 */
@media (max-width: 1024px) {
  .metric-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 960px) {
  .overview-top-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .hero-card {
    min-height: 242px;
  }
}

@media (max-width: 640px) {
  .overview-bento {
    gap: 20px;
  }

  .overview-top-grid {
    gap: 12px;
  }

  .mora-glass-card.hero-card {
    min-height: 232px;
    padding: 20px 18px;
    background-position: center, 72% 66%;
  }

  /* 深色主题在手机端同步调整立绘位置，优先级与深色完整背景声明保持一致。 */
  :global(html[data-theme="dark"]) .mora-glass-card.hero-card {
    background-position: center, 72% 66%;
  }

  .hero-mora-amount {
    margin: 16px 0 18px;
    font-size: clamp(38px, 11vw, 52px);
  }

  .hero-mora-amount.is-long {
    font-size: clamp(32px, 9vw, 44px);
  }

  .hero-mora-amount.is-dense,
  .hero-mora-amount.is-micro {
    font-size: clamp(27px, 7.5vw, 36px);
  }

  .hero-meta-row {
    gap: 6px;
  }

  .hero-meta-pill {
    min-height: 28px;
    padding-inline: 8px;
    font-size: 10px;
  }

  .composition-card {
    padding: 17px 15px;
  }

  .composition-heading {
    align-items: flex-start;
  }

  .composition-heading > .mora-badge {
    max-width: 118px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .composition-row-heading {
    gap: 6px;
  }

  .category-label {
    gap: 5px;
  }

  .category-label strong {
    max-width: 96px;
  }

  .category-label small {
    font-size: 9px;
  }

  .category-amount {
    gap: 5px;
    font-size: 11px;
  }

  .category-amount small {
    font-size: 9px;
  }

  .metric-section-heading p {
    max-width: 36em;
  }

  .metric-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }

  .tier-glass-card {
    min-height: 172px;
    padding: 14px 12px;
  }

  .tier-heading {
    gap: 6px;
  }

  .tier-glass-card.has-breakdown .tier-heading {
    padding-right: 36px;
  }

  .tier-heading :deep(.genshin-ledger-icon) {
    --game-icon-size: 29px;
  }

  .tier-heading h3 {
    font-size: 12px;
  }

  .tier-heading p {
    font-size: 9px;
  }

  .tier-breakdown-badge {
    top: 9px;
    right: 9px;
    min-height: 20px;
    padding-inline: 7px;
    font-size: 9px;
  }

  .tier-numbers {
    gap: 5px;
    margin: 12px 0 10px;
  }

  .tier-count {
    font-size: 18px;
  }

  .tier-unit {
    font-size: 11px;
  }

  .tier-amount {
    font-size: 12px;
  }

  .tier-share {
    font-size: 11px;
  }

  .tier-avg {
    font-size: 10px;
  }
}
</style>
