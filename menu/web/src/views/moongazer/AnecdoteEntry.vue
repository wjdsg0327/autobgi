<template>
  <!-- 标题上直接显示印签和累计天数，保留展开条目查看线索的操作。 -->
  <details class="story-entry">
    <summary>
      <b>{{ info.title }}</b><small>{{ region }}</small><small v-if="info.hidden">{{ t.hidden }}</small>
      <span v-if="isDaily || row.seals !== undefined" class="mg-tag seal" :title="t.seals">{{ isDaily ? t.daily : t.sealsTag(row.seals) }}</span>
      <span v-if="isDaily && row.days > 0" class="mg-tag">{{ t.dailyDone(row.days) }}</span>
      <small v-if="info.id === daily.last">{{ t.pairTotal(anecdoteName(daily.id), daily.total) }}</small>
      <span v-if="info.id === lauma.choice && row.days !== undefined" class="mg-tag">{{ t.repeatDays(lauma.days, row.days) }}</span>
      <small v-if="absent">{{ t.needsLauma }}</small><span class="mg-tag story-status">{{ t.status[row.status] }}</span>
    </summary>
    <!-- 未记录的旅闻先给线索，由读者决定是否查看可能剧透的概要。 -->
    <div class="story-body">
      <p v-if="line">{{ line }}</p>
      <button v-if="!absent && !row.recorded && info.summary" type="button" class="peek" :aria-pressed="peek" @click="peek = !peek">{{ peek ? t.unpeek : t.peek }}</button>
      <ul v-if="tips.length" :aria-label="t.tips"><li v-for="tip in tips" :key="tip">{{ tip }}</li></ul>
    </div>
  </details>
</template>

<script setup>
import { computed, ref } from 'vue'
import { ANECDOTE_RULES, anecdoteName, characterName } from './upstream/domain/anecdotes'
import { text } from './upstream/i18n'

// 条目保留领域层的原始印签值。未采集到分配数时只显示已知的两条合计。
const props = defineProps({ row: { type: Object, required: true }, region: String })
const t = text.anecdotePage
const { daily, lauma } = ANECDOTE_RULES
const info = computed(() => props.row.info)
const isDaily = computed(() => info.value.id === daily.id)
const absent = computed(() => props.row.status === 'absent')
const peek = ref(false)
const line = computed(() => {
  if (absent.value) return t.absent
  if (props.row.recorded || peek.value) return info.value.summary
  return info.value.hidden ? t.hiddenLine : info.value.hint
})

// 老快照可能没有任务列表，前置条件保留“无法判断”，角色和旅闻已知时再显示结果。
function needLine(need) {
  let name = need.name
  if (need.kind === 'anecdote') name = t.needAnecdote(anecdoteName(need.id))
  if (need.kind === 'character') name = t.needCharacter(characterName(need.key))
  if (need.met === undefined) return t.needUnknown(name)
  if (need.met) return `${t.needMet(name)} · ${t.needDone}`
  return need.kind === 'character' ? t.needMissing(name) : t.needOpen(name)
}

// 仍需重复完成的条目也保留地点提示。触发方式和前置条件只用于尚未遇到的旅闻。
const tips = computed(() => {
  const { row } = props
  const { place, time, after, trigger, tip, unsure } = row.info
  if (absent.value || (row.recorded && row.left === 0)) return []
  const unmet = row.status === 'unmet'
  return [
    unmet && trigger && t.trigger(trigger), place && t.place(place), time && t.time[time],
    after !== undefined && t.after(anecdoteName(after)), ...(unmet ? row.needs.map(needLine) : []),
    unmet && tip, unmet && unsure && t.unsure(unsure),
  ].filter(Boolean)
})
</script>

<style scoped>
/* 印签颜色与统计区一致；长条目允许换行，状态标签靠右。 */
.story-entry { padding:8px 0; border-top:1px solid var(--mg-line) }
.story-entry summary { display:flex; flex-wrap:wrap; align-items:center; gap:5px 8px; cursor:pointer; list-style:none }
.story-status { margin-left:auto }
.story-entry .seal { color:var(--mg-gold); background:color-mix(in srgb,var(--mg-gold) 12%,transparent) }
.story-body { display:grid; justify-items:start; gap:5px; padding-top:6px; color:var(--mg-muted); font-size:13px; white-space:pre-line }
.story-body ul { display:grid; gap:3px; width:100%; padding:6px 10px 6px 24px; border-radius:8px; background:var(--mg-soft); list-style:disc }
.story-body .peek { padding:0; border:0; color:var(--mg-accent); background:transparent; font-size:12px }
</style>
