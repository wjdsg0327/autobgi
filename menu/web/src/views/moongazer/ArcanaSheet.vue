<template>
  <!-- 老快照缺少字段时说明读取方式，避免把未知持有量显示为零。 -->
  <div v-if="!view" class="arcana-unread" role="status">
    <p>{{ t.notRead }}</p><p>{{ t.notReadDetail }}</p>
  </div>
  <div v-else class="arcana-sheet">
    <!-- 每种圣牌只计一次成就进度，多出的牌计入可交换量。 -->
    <Teleport :to="headTarget || 'body'" :disabled="!headTarget">
    <section class="arcana-stats" :aria-label="t.stats">
      <div>
        <small>{{ t.kinds }}</small>
        <div><strong>{{ view.kinds }}</strong> <small>{{ t.kindsOf(ARCANA.length) }}</small></div>
        <div class="arcana-progress"><span class="arcana-meter" aria-hidden="true"><i :style="{ width: percent(ARCANA.length ? view.kinds / ARCANA.length : 0) }" /></span></div>
      </div>
      <div>
        <small>{{ t.copies }}</small>
        <div><strong>{{ formatNumber(view.copies) }}</strong> <small>{{ t.copiesUnit }}</small></div>
      </div>
      <div :title="t.spareLine">
        <small>{{ t.spare }}</small>
        <div><strong>{{ formatNumber(view.copies - view.kinds) }}</strong> <small>{{ t.copiesUnit }}</small></div>
      </div>
      <div :title="[tierHint, ARCANA_TIERS.map(t.tier).join(' · ')].join('\n')">
        <small>{{ t.achievement }}</small>
        <div><strong>{{ reached }}</strong> <small>{{ t.tiersOf(ARCANA_TIERS.length) }}</small></div>
        <div class="arcana-progress arcana-tiers" aria-hidden="true">
          <div v-for="(tier, index) in ARCANA_TIERS" :key="tier" :class="{ reached: fills[index] === 1 }">
            <span class="arcana-meter" aria-hidden="true"><i :style="{ width: percent(fills[index]) }" /></span>
          </div>
        </div>
      </div>
    </section>
    </Teleport>

    <!-- 牌背用于标识未持有，持有的圣牌悬停或键盘聚焦时可预览全图。 -->
    <div class="arcana-tools">
      <div class="mg-chips" role="group" :aria-label="t.filterLabel">
        <button v-for="(label, value) in t.filters" :key="value" type="button" class="mg-chip"
          :aria-pressed="filter === value" @click="filter = value">{{ label }}</button>
      </div>
      <div class="mg-toolbar">
        <button type="button" class="mg-btn" aria-haspopup="dialog" @click="openBox">{{ t.exportBox }}</button>
        <!-- 交换入口与导出并列，读屏和悬停提示均说明会复制 Box 码并打开新窗口。 -->
        <button type="button" class="mg-btn primary" :aria-label="t.openSwapLabel" :title="t.openSwapLabel" @click="openSwap">{{ t.openSwap }}</button>
        <small aria-live="polite">{{ t.shown(rows.length, view.rows.length) }}</small>
      </div>
    </div>
    <div v-if="!rows.length" class="mg-notice arcana-empty">
      {{ t.noMatch }}
      <button type="button" class="mg-btn" @click="filter = 'all'">{{ t.clear }}</button>
    </div>
    <section v-else class="mg-panel arcana-grid" :aria-label="t.list">
      <button v-for="row in rows" :key="row.info.id" type="button" class="arcana-card"
        :aria-label="t.cardLabel(row.info.full, row.count)" aria-haspopup="dialog" @click="openCard(row.info.id)">
        <span class="arcana-face" :class="{ held: row.count > 0 }"
          @pointermove="row.count > 0 && tilt($event)" @pointerleave="untilt">
          <MoongazerIcon v-if="row.count > 0" class="arcana-image arcana-art" :path="path" :name="row.info.art" :alt="row.info.name" />
          <MoongazerIcon class="arcana-image arcana-compact" :path="path" :name="row.count > 0 ? row.info.icon : ARCANA_BACK" :alt="row.info.name" />
        </span>
        <span class="arcana-label">
          <small>{{ roman(row.info.id) }}</small>
          <span :class="{ missing: row.count === 0 }">{{ row.info.name }}</span>
          <span v-if="row.count > 0" class="mg-tag" :class="{ duplicate: row.count > 1 }">{{ t.count(row.count) }}</span>
        </span>
      </button>
    </section>

    <!-- 原生对话框支持 Esc 关闭，焦点会回到打开卡面的按钮。 -->
    <dialog ref="cardDialog" class="arcana-dialog" :aria-labelledby="`${dialogId}-card`" @click.self="cardDialog.close()">
      <template v-if="selected">
        <div class="arcana-detail">
          <div class="arcana-stage">
            <MoongazerIcon class="arcana-image arcana-background" :path="path" :name="ARCANA_BACKGROUND" alt="" />
            <MoongazerIcon class="arcana-image arcana-detail-art" :path="path" :name="selected.info.art" :alt="selected.info.name" />
          </div>
          <div class="arcana-info">
            <small>{{ roman(selected.info.id) }}</small>
            <h2 :id="`${dialogId}-card`">{{ selected.info.full }}</h2>
            <p>{{ selected.count > 0 ? t.held(selected.count) : t.notHeld }}</p>
            <dl><dt>{{ t.obtain }}</dt><dd>{{ t.obtainBody }}</dd><dt>{{ t.trade }}</dt><dd>{{ t.tradeBody }}</dd></dl>
          </div>
        </div>
        <footer><button type="button" class="mg-btn" autofocus @click="cardDialog.close()">{{ t.close }}</button></footer>
      </template>
    </dialog>

    <!-- 保留可选择的代码，方便剪贴板权限不足时手动复制。 -->
    <dialog ref="boxDialog" class="arcana-dialog arcana-box" :aria-labelledby="`${dialogId}-box`" @click.self="boxDialog.close()">
      <h2 :id="`${dialogId}-box`">{{ t.exportBox }}</h2>
      <p>{{ t.boxHint }}</p>
      <p v-if="view.capped">{{ t.boxCapped(view.capped) }}</p>
      <input ref="boxInput" :value="code" :aria-label="t.exportBox" readonly spellcheck="false" @focus="$event.target.select()">
      <small role="status">{{ copyMessage }}</small>
      <!-- 提示链接会携带 Box 码及可用的 UID，交换站自动导入，剪贴板作为备用。 -->
      <div class="arcana-swap">
        <button type="button" class="mg-btn primary" :aria-label="t.openSwapLabel" :title="t.openSwapLabel"
          :aria-describedby="`${dialogId}-swap`" @click="openSwap({ fromDialog: true })">{{ t.copyAndOpenSwap }}</button>
        <small :id="`${dialogId}-swap`">{{ t.swapHint }}</small>
      </div>
      <footer>
        <button type="button" class="mg-btn" @click="boxDialog.close()">{{ t.close }}</button>
        <button type="button" class="mg-btn primary" autofocus @click="copyBox">{{ t.copyBox }}</button>
      </footer>
    </dialog>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, useId, watch } from 'vue'
import MoongazerIcon from './MoongazerIcon.vue'
import { ARCANA, ARCANA_BACK, ARCANA_BACKGROUND, ARCANA_TIERS, arcanaSwapUrl, boxCode, listedArcana, roman, tierFills } from './upstream/domain/arcana'
import { text } from './upstream/i18n'
import { formatNumber } from './upstream/lib/format'

// 列表、成就阶梯和弹窗共用父页解析后的同一份持有记录。
const props = defineProps({ view: Object, path: String, uid: [String, Number], headTarget: String })
const t = text.arcanaPage
const filter = ref('all')
const rows = computed(() => props.view ? listedArcana(props.view, filter.value) : [])
const fills = computed(() => tierFills(props.view?.kinds ?? 0))
const reached = computed(() => fills.value.filter(fill => fill === 1).length)
const tierHint = computed(() => reached.value === ARCANA_TIERS.length
  ? t.tiersDone
  : t.tierLeft(ARCANA_TIERS[reached.value] - (props.view?.kinds ?? 0)))
const percent = value => `${value * 100}%`

// 打开详情前先渲染牌面，便于原生对话框管理初始焦点。
const dialogId = useId()
const cardDialog = ref(null)
const pickedId = ref(null)
const selected = computed(() => props.view?.rows.find(row => row.info.id === pickedId.value))
async function openCard(id) {
  pickedId.value = id
  await nextTick()
  if (selected.value && cardDialog.value && !cardDialog.value.open) cardDialog.value.showModal()
}

// 导出按完整编号顺序编码，切换筛选条件也会保留全部圣牌计数。
const code = computed(() => props.view ? boxCode(props.view.rows.map(row => row.count)) : '')
const boxDialog = ref(null)
const boxInput = ref(null)
const copyMessage = ref('')
watch(code, () => { copyMessage.value = '' })
function openBox() {
  copyMessage.value = ''
  boxDialog.value.showModal()
}
async function copyBox() {
  const value = code.value
  try {
    await navigator.clipboard.writeText(value)
    if (value === code.value) copyMessage.value = t.boxCopied
  } catch {
    if (!boxDialog.value?.open) return
    boxInput.value?.focus()
    boxInput.value?.select()
    copyMessage.value = t.boxCopyFailed
  }
}

// 在点击的同步上下文中触发复制并打开交换站，剪贴板失败也不阻塞跳转。
function openSwap({ fromDialog = false } = {}) {
  const value = code.value
  // 仅为当前弹窗中的 Box 码反馈复制结果，失败时选中输入框方便手动复制。
  const updateCopyMessage = copied => {
    if (!fromDialog || !boxDialog.value?.open || value !== code.value) return
    if (!copied) {
      boxInput.value?.focus()
      boxInput.value?.select()
    }
    copyMessage.value = copied ? t.boxCopied : t.boxCopyFailed
  }
  if (fromDialog) copyMessage.value = ''
  try {
    navigator.clipboard.writeText(value).then(
      () => updateCopyMessage(true),
      () => updateCopyMessage(false),
    )
  } catch {
    // 剪贴板 API 缺失或同步抛错时提示手动复制，并继续打开交换站。
    updateCopyMessage(false)
  }
  // 没有持有圣牌时仅打开首页，避免导入空 Box 覆盖交换站已有记录。
  window.open(arcanaSwapUrl(props.view?.kinds > 0 ? value : null, props.uid), '_blank', 'noopener,noreferrer')
}

// 按指针位置轻微倾斜全图，触屏与减少动效模式仍可点击查看详情。
function tilt(event) {
  if (event.pointerType !== 'mouse') return
  const face = event.currentTarget
  const rect = face.getBoundingClientRect()
  face.style.setProperty('--arcana-rx', `${(0.5 - (event.clientY - rect.top) / rect.height) * 16}deg`)
  face.style.setProperty('--arcana-ry', `${((event.clientX - rect.left) / rect.width - 0.5) * 20}deg`)
}
function untilt(event) {
  event.currentTarget.style.removeProperty('--arcana-rx')
  event.currentTarget.style.removeProperty('--arcana-ry')
}
</script>

<style scoped>
/* 标题旁每格等宽等高，进度条固定贴底；独立使用时仍可在原位显示。 */
.arcana-sheet { display:grid; gap:16px; min-width:0; font-variant-numeric:tabular-nums }
.arcana-stats { display:flex; flex-wrap:wrap; align-items:stretch; gap:10px }
.arcana-stats > div { box-sizing:border-box; display:flex; flex-direction:column; gap:2px; width:150px; max-width:100%; padding:8px 12px; border:1px solid var(--mg-line); border-radius:12px; background:var(--mg-surface,var(--mg-soft)); font-variant-numeric:tabular-nums }
.arcana-stats small { color:var(--mg-muted); font-size:12px }
.arcana-stats strong { font-size:16px }
.arcana-progress { margin-top:auto; padding-top:4px }
.arcana-sheet small, .arcana-label .missing { color:var(--mg-muted) }
.arcana-meter { display:block; height:4px; border-radius:6px; background:var(--mg-line); overflow:hidden }
.arcana-meter i { display:block; height:100%; border-radius:inherit; background:var(--mg-accent) }
.arcana-tiers { display:grid; grid-template-columns:repeat(3,1fr); gap:4px }
.reached .arcana-meter i { background:var(--mg-positive) }
.arcana-sheet .reached small { color:var(--mg-positive) }
.arcana-tools,.arcana-empty { display:flex; flex-wrap:wrap; align-items:center; justify-content:space-between; gap:10px }
/* 未采集保留未知语义，以与上游一致的虚线空态说明读取方式。 */
.arcana-unread { display:flex; flex-direction:column; align-items:center; gap:12px; padding:40px 16px; border:1px dashed var(--mg-line); border-radius:14px; text-align:center; color:var(--mg-muted); font-size:13px }
.arcana-unread p { margin:0 }

/* 固定卡宽并逐行居中，末行数量不足时也与整行保持同一中心。 */
.arcana-grid { display:flex; flex-wrap:wrap; justify-content:center; gap:16px 20px; padding:12px }
.arcana-card {
  position:relative; display:grid; justify-items:center; align-content:start; gap:8px;
  box-sizing:border-box; flex:0 0 152px; max-width:100%; min-width:0; padding:8px 2px 10px; border:1px solid transparent; border-radius:12px; background:transparent;
  color:var(--mg-text); user-select:none;
}
.arcana-face { position:relative; display:block; width:min(120px,100%); aspect-ratio:120/310 }
.arcana-card:focus-visible, .arcana-card:has(.held:hover) { z-index:1 }
.arcana-sheet .arcana-image { border-radius:0; background:transparent }
.arcana-face .arcana-image { position:absolute; top:0; height:100%; pointer-events:none }
.arcana-face .arcana-compact { left:0; width:100% }
.arcana-face .arcana-art { left:50%; width:173.33%; opacity:0; transform:translateX(-50%) }
.arcana-card:focus-visible .arcana-art[data-icon-ready],
.arcana-face:hover .arcana-art[data-icon-ready] { opacity:1 }
.arcana-card:focus-visible .arcana-art[data-icon-ready] + .arcana-compact,
.arcana-face:hover .arcana-art[data-icon-ready] + .arcana-compact { opacity:0 }
.arcana-label { display:flex; flex-wrap:wrap; align-items:center; justify-content:center; gap:5px; font-size:13px }
.arcana-label .duplicate { color:var(--mg-accent); background:var(--mg-tint) }
@media (prefers-reduced-motion:no-preference) and (hover:hover) {
  .arcana-face .arcana-image { transition:opacity .2s ease,transform .2s ease }
  .arcana-face .arcana-art {
    transform:translateX(-50%) perspective(700px) rotateX(var(--arcana-rx,0deg)) rotateY(var(--arcana-ry,0deg)) scale(1.06);
  }
  .arcana-grid:has(.held:hover) .arcana-card:not(:hover) .arcana-face { opacity:.45 }
  .arcana-grid:has(.arcana-card:focus-visible .held) .arcana-card:not(:focus-visible) .arcana-face { opacity:.45 }
}
@media (max-width:480px) {
  .arcana-grid { gap:12px }
  .arcana-card { flex-basis:calc((100% - 12px)/2); max-width:152px }
  .arcana-face .arcana-art { width:125% }
}

/* 详情依旧显示游戏缓存中的全图，Box 码输入框保留原生选取能力。 */
.arcana-dialog {
  box-sizing:border-box; width:min(600px,calc(100vw - 24px)); max-height:calc(100dvh - 24px);
  padding:18px; border:1px solid var(--mg-rim-side); border-radius:18px; color:var(--mg-text); background:var(--mg-glass-overlay); backdrop-filter:var(--mg-glass-blur); -webkit-backdrop-filter:var(--mg-glass-blur); box-shadow:var(--mg-glass-pop-shadow);
}
.arcana-dialog::backdrop { background:rgb(10 17 33 / .6) }
.arcana-dialog footer { display:flex; justify-content:flex-end; gap:8px; margin-top:16px }
.arcana-dialog h2 { font-size:18px; margin:0 }
.arcana-detail { display:grid; grid-template-columns:minmax(0,232px) minmax(0,1fr); align-items:start; gap:20px }
.arcana-stage { position:relative; display:grid; place-items:center; overflow:hidden; min-width:0; border-radius:12px; background:#0b1024; aspect-ratio:232/332 }
.arcana-stage .arcana-background { position:absolute; inset:0; width:100%; height:100%; font-size:0 }
.arcana-stage .arcana-background :deep(img) { object-fit:cover }
.arcana-stage .arcana-detail-art { width:90%; height:94%; color:#fff }
.arcana-info { display:grid; gap:6px }
.arcana-info dl { margin:0; font-size:13px; line-height:1.6 }
.arcana-info dt { margin-top:10px; font-weight:600 }
.arcana-info dd { margin:2px 0 0; color:var(--mg-muted) }
.arcana-box { width:min(460px,calc(100vw - 24px)) }
.arcana-box p { margin:8px 0; color:var(--mg-muted) }
.arcana-box input { display:block; box-sizing:border-box; width:100%; margin:12px 0 4px; font-family:monospace; background:var(--mg-inset-bg); border-color:var(--mg-inset-line); box-shadow:var(--mg-inset-shadow) }
/* 交换入口随弹窗宽度换行，粘贴提示沿用望月的弱化文字色。 */
.arcana-swap { display:flex; flex-wrap:wrap; align-items:center; gap:8px; margin-top:12px }
.arcana-swap small { flex-basis:100%; color:var(--mg-muted) }
@media (max-width:480px) {
  .arcana-detail { grid-template-columns:1fr; gap:12px }
  .arcana-stage { width:min(100%,160px); margin:auto }
}
</style>
