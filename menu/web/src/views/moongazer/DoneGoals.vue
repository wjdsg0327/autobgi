<script setup>
import { computed, inject, nextTick, ref, watch } from 'vue'
import MoongazerIcon from './MoongazerIcon.vue'
import { goalName, isWeaponGoal } from './upstream/domain/plan'
import { planner as labels } from './upstream/i18n/zh/planner'

// 已完成目标默认折叠；批量选择和全部完成时强制展开，定位请求保留展开状态。
const props = defineProps({
  cards: { type: Array, default: () => [] }, forced: Boolean, selecting: Boolean,
  selectedIds: { type: Set, default: () => new Set() }, saving: Boolean,
  flashId: String, path: String, scope: String, goalIcon: Function,
})
const emit = defineEmits(['edit', 'select', 'remove', 'toggle', 'copy'])
const portalTarget = inject('mgPortalTarget', () => document.body)
const dark = inject('mgDark', ref(false))
const opened = ref(false)
const asking = ref(null)
const dialog = ref(null)
const open = computed(() => props.forced || props.selecting || opened.value)
const bodyId = computed(() => `done-goals-${encodeURIComponent(props.scope || 'current')}`)
watch(() => props.scope, () => { opened.value = false; asking.value = null })

// 弹窗显示后移动焦点并约束 Tab，关闭后回到原操作入口。
watch(asking, async (value, _, cleanup) => {
  if (!value) return
  const previous = document.activeElement
  let active = true
  cleanup(() => { active = false; if (previous?.isConnected) previous.focus() })
  await nextTick()
  if (active) dialog.value?.querySelector('button')?.focus()
})
function trapFocus(event) {
  const buttons = [...dialog.value.querySelectorAll('button:not(:disabled)')]
  if (!buttons.length) return
  const target = event.shiftKey ? buttons.at(-1) : buttons[0]
  const edge = event.shiftKey ? buttons[0] : buttons.at(-1)
  if (document.activeElement === edge) { event.preventDefault(); target.focus() }
}

// 确认时传出开启弹窗时的编号集合，父层重新检查最新卡片是否仍完成。
function confirmRemove() {
  if (props.saving || !asking.value) return
  emit('remove', new Set(asking.value))
  asking.value = null
}
function expand() { opened.value = true }
defineExpose({ expand })
</script>

<template>
  <!-- 独立分栏始终占满目标区宽度，卡片以紧凑的内嵌表面展示。 -->
  <section v-if="cards.length" class="mg-panel done-goals" :aria-label="labels.completed.title(cards.length)">
    <header class="done-head">
      <h2><button type="button" class="done-fold" :disabled="forced || selecting" :aria-expanded="open" :aria-controls="bodyId" @click="opened = !opened"><span v-if="!forced && !selecting" aria-hidden="true">{{ open ? '⌄' : '›' }}</span>{{ labels.completed.title(cards.length) }}</button></h2>
      <button v-if="!selecting" type="button" class="mg-btn" :disabled="saving" @click="asking = new Set(cards.map(card => card.goal.id))">{{ labels.completed.remove }}</button>
    </header>
    <div v-show="open" :id="bodyId" class="done-list">
      <article v-for="card in cards" :id="`plan-goal-${card.goal.id}`" :key="card.goal.id" tabindex="-1" class="done-card" :class="{ 'is-flash': flashId === card.goal.id }">
        <input v-if="selecting" type="checkbox" :checked="selectedIds.has(card.goal.id)" :aria-label="labels.select.goal(goalName(card.goal))" @change="emit('select', card.goal.id)">
        <MoongazerIcon :name="goalIcon(card.goal)" :path="path" :alt="goalName(card.goal)" />
        <div class="done-title"><strong>{{ goalName(card.goal) }}</strong><small>{{ labels.status.done }} · Lv.{{ card.from.stage.level }} · 0 {{ labels.resin.unit }} / {{ labels.resin.days(0) }}</small></div>
        <div class="done-actions">
          <button type="button" class="mg-btn" :aria-label="labels.editLabel(goalName(card.goal))" :disabled="saving" @click="emit('edit', card.goal)">{{ labels.edit }}</button>
          <button v-if="card.goal.kind === 'custom' || card.goal.kind === 'customWeapon'" type="button" class="mg-btn" :disabled="saving" @click="emit('copy', card.goal)">复制</button>
          <button type="button" class="mg-btn" :disabled="saving" @click="emit('toggle', card.goal)">{{ labels.off }}</button>
          <button type="button" class="mg-btn" :disabled="saving" :aria-label="labels.removeLabel(goalName(card.goal))" @click="asking = new Set([card.goal.id])">{{ labels.removeYes }}</button>
        </div>
        <small v-if="!isWeaponGoal(card.goal)" class="done-talents">{{ labels.tags.talentLine(card.from.talents.auto, card.from.talents.skill, card.from.talents.burst) }}</small>
      </article>
    </div>
    <!-- 删除确认以独立弹窗呈现，取消、遮罩和 Escape 均不会改动目标。 -->
    <Teleport :to="portalTarget()">
      <div v-if="asking" class="mg-portal" :class="{ 'mg-dark': dark }" @click.self="asking = null" @keydown.esc="asking = null">
        <section ref="dialog" class="mg-panel done-confirm" role="dialog" aria-modal="true" aria-labelledby="done-remove-title" tabindex="-1" @keydown.tab="trapFocus">
          <h2 id="done-remove-title">{{ labels.completed.removeTitle(asking.size) }}</h2>
          <p>{{ labels.select.removeBody }}</p>
          <div class="done-actions"><button type="button" class="mg-btn" autofocus @click="asking = null">{{ labels.cancel }}</button><button type="button" class="mg-btn" :disabled="saving" @click="confirmRemove">{{ labels.removeYes }}</button></div>
        </section>
      </div>
    </Teleport>
  </section>
</template>

<style scoped>
/* 内嵌卡片使用现有主题变量，窄屏依照可用空间自动换列。 */
.done-goals { grid-column:1/-1; padding:12px 14px; border-radius:16px }
.done-head,.done-actions { display:flex; flex-wrap:wrap; align-items:center; justify-content:space-between; gap:8px }
.done-head h2 { margin:0; font-size:15px }.done-fold { display:flex; align-items:center; gap:8px; padding:8px; border:0; border-radius:8px; background:transparent; color:inherit; font:inherit; cursor:pointer }.done-fold:disabled { opacity:1; cursor:default }
.done-list { display:grid; grid-template-columns:repeat(auto-fill,minmax(min(240px,100%),1fr)); gap:8px; padding:8px 4px 4px }
.done-card { display:flex; flex-wrap:wrap; align-items:center; gap:8px; min-width:0; padding:12px; border-radius:12px; background:var(--mg-soft); scroll-margin-top:90px }.done-card.is-flash { outline:2px solid var(--mg-accent) }
.done-card .mg-item-icon { width:40px; height:40px }.done-title { flex:1; min-width:120px }.done-title strong { overflow-wrap:anywhere }.done-title small,.done-talents { display:block; color:var(--mg-muted); font-size:11px }.done-actions { justify-content:flex-end }.done-talents { width:100% }
/* 确认框置于顶层，保留主题色和移动端安全边距。 */
.done-confirm-backdrop { position:fixed; inset:0; z-index:40; display:grid; place-items:center; padding:20px; background:rgba(15,12,25,.48) }.done-confirm { width:min(440px,100%); padding:24px; border-radius:16px; background:var(--mg-panel) }.done-confirm h2 { font-size:17px }.done-confirm p { margin:16px 0; color:var(--mg-muted) }
</style>
