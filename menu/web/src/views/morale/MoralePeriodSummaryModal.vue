<template>
  <a-modal :open="open" :width="920" :footer="null" centered destroy-on-close
    wrap-class-name="mora-glass-modal mora-summary-modal" :title="modalTitle"
    @update:open="emit('update:open', $event)">
    <section class="summary-content">
      <!-- 期次控制、刷新与海报导出在窄屏下自动换行。 -->
      <header class="summary-controls">
        <div class="mora-pill-segment" role="tablist" aria-label="总结口径">
          <button v-for="item in scopes" :key="item.value" class="mora-pill-item" type="button" role="tab"
            :aria-selected="scope === item.value" :class="{ 'is-active': scope === item.value }"
            @click="emit('change-scope', item.value)">{{ item.label }}</button>
        </div>
        <div class="mora-date-stepper" aria-label="总结期次">
          <button class="mora-btn mora-btn-icon" type="button" aria-label="上一期" @click="stepDate(-1)">‹</button>
          <input v-if="scope === 'month'" class="mora-input" type="month" :value="targetDate" aria-label="选择总结月份" @change="changeDate" />
          <select v-else class="mora-select" :value="targetDate" aria-label="选择总结年份" @change="changeDate">
            <option v-for="year in yearOptions" :key="year" :value="year">{{ year }} 年</option>
          </select>
          <button class="mora-btn mora-btn-icon" type="button" aria-label="下一期" @click="stepDate(1)">›</button>
        </div>
        <div class="summary-actions">
          <button class="mora-btn mora-btn-icon" type="button" aria-label="刷新总结" title="刷新总结" :disabled="loading" @click="emit('refresh')">
            <ReloadOutlined :spin="loading" />
          </button>
          <button class="mora-btn mora-btn-primary" type="button" :disabled="!summary?.hasData || loading || exportingPoster" @click="savePoster">
            <DownloadOutlined aria-hidden="true" />{{ exportingPoster ? '正在生成' : '保存 PNG 海报' }}
          </button>
        </div>
      </header>

      <!-- 请求状态互斥，空数据和失败状态均可明确恢复。 -->
      <div v-if="loading" class="summary-state" role="status"><a-spin size="large" /><span>正在整理本期冒险记录...</span></div>
      <div v-else-if="error" class="summary-state is-error" role="alert">
        <strong>总结读取失败</strong><span>{{ error }}</span>
        <button class="mora-btn mora-btn-primary" type="button" @click="emit('refresh')">重新加载</button>
      </div>
      <div v-else-if="!summary || !summary.hasData" class="summary-state">
        <span class="summary-empty-mark" aria-hidden="true">✦</span><strong>本期尚无收益记录</strong>
        <span>同步旅行札记后，即可查看完整的摩拉冒险总结。</span>
      </div>
      <template v-else>
        <!-- 称号头图卡展示对比、精确收益以及脱敏角色信息。 -->
        <section class="mora-glass-card summary-hero">
          <div class="hero-copy">
            <span class="mora-badge is-accent">{{ summary.persona.tag }}</span>
            <h2>{{ summary.persona.title }}</h2>
            <p>{{ summary.persona.commentary }}</p>
            <div class="hero-amount">{{ formatSignedLedgerAmount(summary.totalMorale) }}</div>
            <span class="hero-exact">精确收益 {{ formatCount(summary.totalMorale) }} 摩拉</span>
            <span class="hero-comparison" :class="comparisonClass">
              {{ summary.previousLabel }}：{{ comparisonText }}
            </span>
          </div>
          <div class="hero-identity">
            <GenshinLedgerIcon kind="mora" />
            <span>{{ maskedRoleName }}</span>
            <span>UID {{ maskedUid }}</span>
            <span v-if="maskedRegion">{{ maskedRegion }}</span>
          </div>
        </section>

        <!-- 四项指标覆盖活跃日均、巅峰、战斗与探索。 -->
        <section class="milestone-grid" aria-label="周期里程碑">
          <article v-for="item in milestones" :key="item.label" class="mora-glass-subcard milestone-card">
            <span>{{ item.label }}</span><strong :title="item.value">{{ item.value }}</strong><small>{{ item.note }}</small>
          </article>
        </section>

        <MoraleSummaryCharts :open="open" :is-dark="isDark" :summary="summary" />

        <!-- 构成档位和来源排行按宽度分栏，在手机端自然叠放。 -->
        <section class="analysis-grid">
          <article class="mora-glass-subcard analysis-card">
            <h3>收益构成与精英怪档位</h3>
            <div v-if="visibleCategories.length" class="category-list">
              <div v-for="item in visibleCategories" :key="item.key" class="category-row">
                <div class="category-heading"><span>{{ item.label }}</span><strong>{{ formatCount(item.morale) }} · {{ formatShare(item.share) }}</strong></div>
                <div class="category-track"><i :style="{ width: shareWidth(item.share), background: item.color }" /></div>
                <!-- 旧归档缺少原始来源明细，说明其在其他收益中的金额。 -->
                <small v-if="item.key === 'other' && summary.legacyArchiveMorale > 0" class="category-note">含历史旧归档未细分 {{ formatLedgerAmount(summary.legacyArchiveMorale) }}</small>
              </div>
            </div>
            <p v-else class="analysis-empty">暂无分类构成</p>
            <div class="elite-grid" aria-label="精英怪固定摩拉档位">
              <div v-for="tier in summary.eliteBreakdown" :key="tier.morale" class="elite-chip">
                <strong>{{ formatCount(tier.morale) }}</strong><span>{{ formatCount(tier.count) }} 只</span>
              </div>
            </div>
          </article>
          <article class="mora-glass-subcard analysis-card">
            <h3>Top 收益来源排行</h3>
            <ol v-if="summary.topActions.length" class="action-list">
              <li v-for="(item, index) in summary.topActions" :key="`${item.action}-${index}`">
                <span class="action-rank">{{ String(index + 1).padStart(2, '0') }}</span>
                <div class="action-copy"><strong :title="item.action">{{ item.action }}</strong><small>{{ formatCount(item.count) }} 次 · {{ formatShare(item.share) }}</small></div>
                <b>{{ formatCount(item.morale) }}</b>
              </li>
            </ol>
            <p v-else class="analysis-empty">暂无收益来源明细</p>
          </article>
        </section>
      </template>
    </section>
  </a-modal>
</template>

<script setup>
import { computed, ref } from 'vue'
import { message } from 'ant-design-vue'
import { DownloadOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import GenshinLedgerIcon from '@/components/GenshinLedgerIcon.vue'
import MoraleSummaryCharts from './MoraleSummaryCharts.vue'
import { downloadMoraleSummaryPoster } from './moraleSummaryPoster.js'
import { formatCount, formatLedgerAmount, formatShare, formatSignedLedgerAmount, shareWidth, stepFilterDate } from './moraleFormatters.js'
import { maskRoleMessage, maskRoleUID } from '../../utils/mysPrivacy.js'

// 属性、事件名称和参数形式遵循总结弹框约定。
const props = defineProps({
  open: { type: Boolean, default: false },
  isDark: { type: Boolean, default: false },
  scope: { type: String, required: true },
  targetDate: { type: String, required: true },
  yearOptions: { type: Array, required: true },
  mysSelection: { type: Object, default: null },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  summary: { type: Object, default: null }
})
const emit = defineEmits(['update:open', 'change-scope', 'change-date', 'refresh'])
const exportingPoster = ref(false)
const scopes = [{ value: 'month', label: '月度总结' }, { value: 'year', label: '年度总结' }]
const modalTitle = computed(() => props.summary?.periodTitle || (props.scope === 'year' ? `${props.targetDate} 年度总结` : `${props.targetDate} 月度总结`))
// 角色名称和区服也可能含有 UID，和独立的 UID 文本一起脱敏。
const maskedUid = computed(() => maskRoleUID(props.mysSelection?.uid))
const maskedRoleName = computed(() => maskRoleMessage(props.mysSelection?.name || props.mysSelection?.nickname || '旅行者', props.mysSelection?.uid))
const maskedRegion = computed(() => maskRoleMessage(props.mysSelection?.region, props.mysSelection?.uid))
const comparisonText = computed(() => props.summary?.changePercent == null
  ? '暂无可用对比' : `${props.summary.changePercent > 0 ? '+' : ''}${formatShare(props.summary.changePercent)}`)
const comparisonClass = computed(() => props.summary?.changePercent > 0 ? 'is-up' : props.summary?.changePercent < 0 ? 'is-down' : '')
const visibleCategories = computed(() => props.summary?.categories?.filter(item => item.count || item.morale) || [])

// 四格里程碑统一由聚合模型提供，日期缺失时明确呈现可读说明。
const milestones = computed(() => {
  const s = props.summary
  if (!s) return []
  const hasDailyStats = s.hasDailyGranularity || s.activeDays > 0
  const missingDailyNote = '历史归档未保留逐日记录'
  // 混合归档展示逐日覆盖范围，不把没有逐日记录的旧月视为未活跃。
  const partialDaily = s.missingDailyMonths > 0 && s.activeDays > 0
  const coverageNote = `按有逐日记录的月份计算，缺 ${s.missingDailyMonths} 个旧归档月`
  const peakDay = s.peakDay ? `${s.peakDay.label} · ${formatLedgerAmount(s.peakDay.morale)}` : '—'
  return [
    { label: '活跃日均收益', value: hasDailyStats ? `${formatLedgerAmount(s.avgPerActiveDay)} 摩拉` : '—', note: partialDaily ? coverageNote : hasDailyStats ? '基于逐日收益记录' : missingDailyNote },
    { label: '巅峰纪录', value: s.peakMonth ? `${s.peakMonth.label} · ${formatLedgerAmount(s.peakMonth.morale)}` : peakDay, note: s.peakMonth && peakDay !== '—' ? `巅峰单日 ${peakDay}` : hasDailyStats ? '巅峰单日' : missingDailyNote },
    { label: '战斗讨伐', value: `${formatCount(s.monsterCount)} 只`, note: `精英 ${formatCount(s.eliteCount)} · 小怪 ${formatCount(s.smallCount)}` },
    { label: '探索与任务', value: `宝箱 ${formatCount(s.chestCount)} 次`, note: `任务 ${formatCount(s.taskCount)} 次` }
  ]
})

// 日期选择与前后翻期均回传父级，查询行为由父级统一管理。
function changeDate(event) {
  emit('change-date', event.target.value)
}
function stepDate(delta) {
  emit('change-date', stepFilterDate(props.scope, props.targetDate, delta))
}

// 海报导出错误在任何消息出口都先按当前角色 UID 脱敏。
async function savePoster() {
  if (!props.summary || exportingPoster.value) return
  const { uid, region } = props.mysSelection || {}
  exportingPoster.value = true
  try {
    const filename = await downloadMoraleSummaryPoster(props.summary, {
      isDark: props.isDark, uid, region
    })
    message.success(`海报已保存：${filename}`)
  } catch (error) {
    message.error(maskRoleMessage(error?.message || '海报生成失败，请重试。', uid))
  } finally {
    exportingPoster.value = false
  }
}
</script>

<style scoped>
/* 内容继承共享样式中定义的总结弹框主题变量。 */
.summary-content {
  display: grid; min-width: 0; gap: 13px; color: var(--mora-ink);
}

/* 控件可以换行并保持按钮触控尺寸。 */
.summary-controls, .summary-actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.summary-controls { justify-content: space-between; }
.summary-actions { margin-left: auto; }
.summary-state { display: flex; min-height: 220px; align-items: center; justify-content: center; flex-direction: column; gap: 11px; padding: 20px; color: var(--mora-sub); text-align: center; }
.summary-state strong { color: var(--mora-ink); font-size: 17px; }
.summary-state.is-error { overflow-wrap: anywhere; color: #ad3155; }
.summary-empty-mark { color: var(--mora-accent); font-size: 34px; }

/* 头图左侧以收益和称号为主，右侧身份严格显示脱敏 UID。 */
.summary-hero { display: flex; min-width: 0; align-items: center; justify-content: space-between; gap: 20px; padding: 20px; }
.hero-copy { display: grid; min-width: 0; justify-items: start; gap: 7px; }
.hero-copy h2 { margin: 2px 0 0; color: var(--mora-ink); font-size: clamp(23px, 4vw, 34px); font-weight: 850; }
.hero-copy p { margin: 0; color: var(--mora-sub); font-size: 13px; }
.hero-amount { max-width: 100%; color: var(--mora-gold); font-size: clamp(36px, 7vw, 54px); font-weight: 850; line-height: 1.1; overflow-wrap: anywhere; }
.hero-exact { color: var(--mora-muted); font-size: 12px; }
.hero-comparison { display: inline-flex; padding: 6px 10px; border-radius: 999px; background: var(--mora-accent-soft); color: var(--mora-sub); font-size: 12px; font-weight: 700; }
.hero-comparison.is-up { color: #16734c; }
.hero-comparison.is-down { color: #b42350; }
/* 提亮深色主题的涨跌文本，保留浅色主题原有配色。 */
html[data-theme="dark"] .hero-comparison.is-up { color: #86efac; }
html[data-theme="dark"] .hero-comparison.is-down { color: #fca5a5; }
.hero-identity { display: grid; flex: 0 0 auto; justify-items: center; gap: 6px; color: var(--mora-sub); font-size: 12px; }
.hero-identity :deep(.genshin-ledger-icon) { --game-icon-size: 46px; }

/* KPI 网格宽屏四列、中窄屏及手机两列，长数值可在格内换行。 */
.milestone-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 9px; }
.milestone-card { display: grid; min-width: 0; gap: 5px; padding: 12px; }
.milestone-card > span, .milestone-card small { color: var(--mora-muted); font-size: 11px; }
/* 覆盖范围说明允许换行，手机端也完整显示缺失的旧归档月份。 */
.milestone-card small { line-height: 1.5; overflow-wrap: anywhere; }
.milestone-card strong { color: var(--mora-ink); font-size: clamp(14px, 2vw, 19px); font-variant-numeric: tabular-nums; overflow-wrap: anywhere; line-height: 1.25; }

/* 分类构成及来源排行使用两栏 Bento 布局。 */
.analysis-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 11px; }
.analysis-card { min-width: 0; padding: 14px; }
.analysis-card h3 { margin: 0 0 12px; color: var(--mora-ink); font-size: 15px; }
.category-list { display: grid; gap: 11px; }
.category-row { min-width: 0; }
.category-heading { display: flex; justify-content: space-between; gap: 8px; color: var(--mora-sub); font-size: 12px; }
.category-heading > span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.category-heading strong { flex: 0 0 auto; color: var(--mora-ink); font-size: 11px; }
.category-track { height: 6px; margin-top: 5px; overflow: hidden; border-radius: 999px; background: var(--mora-accent-soft); }
.category-track i { display: block; height: 100%; border-radius: inherit; }
/* 未细分归档提示跟随分类行换行，避免占用金额和占比的列宽。 */
.category-note { display: block; margin-top: 5px; color: var(--mora-muted); font-size: 11px; line-height: 1.5; overflow-wrap: anywhere; }
.elite-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 6px; margin-top: 14px; }
.elite-chip { display: grid; min-width: 0; justify-items: center; gap: 2px; padding: 7px 3px; border: 1px solid var(--mora-border); border-radius: 11px; background: var(--mora-card-bg); }
.elite-chip strong { color: var(--mora-gold); font-size: 12px; }
.elite-chip span { color: var(--mora-sub); font-size: 10px; }
.action-list { display: grid; gap: 8px; margin: 0; padding: 0; list-style: none; }
.action-list li { display: grid; min-width: 0; grid-template-columns: 25px minmax(0, 1fr) auto; align-items: center; gap: 8px; }
.action-rank { color: var(--mora-accent); font-size: 12px; font-weight: 800; }
.action-copy { display: grid; min-width: 0; gap: 2px; }
.action-copy strong { overflow: hidden; color: var(--mora-ink); font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
.action-copy small { color: var(--mora-muted); font-size: 10px; }
.action-list b { color: var(--mora-ink); font-size: 12px; }
.analysis-empty { color: var(--mora-muted); font-size: 12px; }

@media (max-width: 720px) {
  .milestone-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@media (max-width: 640px) {
  .summary-controls { justify-content: center; }
  .summary-actions { width: 100%; justify-content: flex-end; margin-left: 0; }
  .summary-hero { align-items: flex-start; gap: 8px; padding: 14px; }
  .hero-copy p { line-height: 1.5; }
  .hero-identity { max-width: 88px; overflow-wrap: anywhere; text-align: center; }
  .milestone-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 7px; }
  .milestone-card { padding: 9px; }
  .analysis-grid { grid-template-columns: 1fr; }
}
</style>
