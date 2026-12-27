<template>
  <!-- 三种说明共用原生对话框，窄屏可滚动，Esc 关闭后焦点回到打开说明的按钮。 -->
  <button type="button" class="mg-chip help-trigger" :class="{ 'lauma-owned': kind === 'lauma' && view.hasLauma }"
    :aria-label="kind === 'lauma' ? t.laumaLabel(chip) : title" aria-haspopup="dialog" :aria-controls="id" @click="dialog.showModal()">
    <CircleHelp v-if="kind !== 'lauma'" :size="14" aria-hidden="true" />{{ chip }}
    <ChevronDown v-if="kind === 'lauma'" :size="13" aria-hidden="true" />
  </button>
  <dialog ref="dialog" :id="id" class="story-help" :aria-labelledby="id + '-title'" @click.self="dialog.close()">
    <div class="help-content">
      <header><h2 :id="id + '-title'">{{ title }}</h2><button type="button" autofocus aria-label="关闭" @click="dialog.close()"><X :size="16" aria-hidden="true" /></button></header>
      <template v-if="kind === 'rules'">
        <ol><li v-for="rule in rules" :key="rule">{{ rule }}</li></ol>
        <small>{{ t.rulesSource }}</small>
      </template>
      <template v-else><p v-for="line in notes" :key="line">{{ line }}</p></template>
    </div>
  </dialog>
</template>

<script setup>
import { computed, ref, useId } from 'vue'
import { ChevronDown, CircleHelp, X } from '@lucide/vue'
import { ANECDOTE_REWARD, ANECDOTE_RULES, ANECDOTE_TOTALS, PER_DAY, anecdoteName } from './upstream/domain/anecdotes'
import { text } from './upstream/i18n'

// 机制说明取图鉴数据即可查看，另两种说明由父页在有旅闻快照时提供。
const props = defineProps({ kind: { type: String, required: true }, view: Object })
const dialog = ref(null)
const id = useId()
const t = text.anecdotePage
const { daily, lauma } = ANECDOTE_RULES
const { withLauma, withoutLauma, hidden } = ANECDOTE_TOTALS
const dailyName = anecdoteName(daily.id), lastName = anecdoteName(daily.last)
const choiceName = anecdoteName(lauma.choice), farewellName = anecdoteName(lauma.farewell)
const title = computed(() => ({ rules: t.rulesTitle, lauma: t.laumaTitle, how: t.howTitle })[props.kind])
const chip = computed(() => {
  if (props.kind === 'lauma') return props.view.hasLauma ? t.laumaChip.yes : t.laumaChip.no
  return props.kind === 'rules' ? t.rulesButton : t.how
})

// 两组特殊旅闻的名称、上限和奖励引用当前图鉴，跟随数据版本更新。
const rules = [
  t.rulesHidden, t.rulesDaily, t.rulesQuests,
  t.rulesTotals(withLauma.entries, withLauma.seals, withoutLauma.entries, withoutLauma.seals),
  t.rulesExtra(dailyName, lastName, daily.total, choiceName, farewellName, 1 + lauma.seals, lauma.days),
]

// 账号刷新时，已打开的说明随新的角色状态、剩余天数和最长前置链一起更新。
const notes = computed(() => {
  if (props.kind === 'lauma') return [
    t.laumaAuto,
    t.laumaWith(withLauma.entries, choiceName, farewellName, lauma.seals),
    t.laumaWithout(withoutLauma.entries, choiceName, farewellName, lauma.days),
    t.laumaSeals(withLauma.seals, withoutLauma.seals),
  ]
  const { fastest, hasLauma } = props.view
  const chain = fastest.chain && t.chain(fastest.chain.ids.map(anecdoteName))
  return [
    t.howTotal(withLauma.entries, hidden, withoutLauma.entries, farewellName, hasLauma),
    t.howSeals(dailyName, lastName, daily.total, choiceName, farewellName, lauma.seals, lauma.days,
      withLauma.seals, withoutLauma.seals, ANECDOTE_REWARD.seals, ANECDOTE_REWARD.primogems),
    t.howFastest(fastest.hidden, fastest.normal, PER_DAY, Math.ceil(fastest.normal / PER_DAY), chain, fastest.chain?.days ?? 0, fastest.days),
    t.howNote,
  ]
})
</script>

<style scoped>
/* 原生顶层保持望月主题变量，避免说明被统计卡片或内容滚动区裁切。 */
.help-trigger { min-height:26px; padding:2px 9px; font-size:12px; gap:4px }
.help-trigger svg { color:var(--mg-accent) }
.lauma-owned { color:var(--mg-positive); border-color:color-mix(in srgb,var(--mg-positive) 50%,transparent) }
.story-help { position:fixed; inset:0; width:min(34rem,calc(100% - 2rem)); max-height:80vh; margin:auto; padding:0; overflow:auto; border:1px solid var(--mg-rim-side); border-radius:18px; background:var(--mg-glass-overlay); color:var(--mg-text); backdrop-filter:var(--mg-glass-blur); -webkit-backdrop-filter:var(--mg-glass-blur); box-shadow:var(--mg-glass-pop-shadow) }
.story-help::backdrop { background:rgb(10 18 33 / .48) }
.help-content { display:grid; gap:10px; padding:18px 20px; font-size:13px; line-height:1.65 }
.help-content header { display:flex; align-items:center; justify-content:space-between; gap:10px }
.help-content header button { display:grid; place-items:center; width:32px; height:32px; padding:5px; border:1px solid var(--mg-inset-line); border-radius:9px; background:var(--mg-control-bg); color:var(--mg-text); box-shadow:inset 0 1px 0 var(--mg-rim-top); cursor:pointer }
.help-content ol { display:grid; gap:6px; margin:0; padding-left:1.6em; list-style:decimal }
</style>
