<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { BellOutlined, CloseOutlined } from '@ant-design/icons-vue'
import { CARD_REMINDERS } from './upstream/domain/reminderSettings'
import { text } from './upstream/i18n'

const props = defineProps({ uid: Number, path: String, settings: Object, error: String, card: { type: String, required: true } })
const emit = defineEmits(['refresh'])
const labels = text.reminders
const names = { ...text.daily, ...text.challenges, ...text.tasks.standing, events: labels.events, custom: labels.custom }
const open = ref(false)
const root = ref(null)
const triggerButton = ref(null)
const keys = computed(() => CARD_REMINDERS[props.card] ?? [])
const anyEnabled = computed(() => keys.value.some(key => props.settings?.[key]?.on))

// 右侧铃铛打开本卡片的提醒详情，点击外侧或按 Esc 均可关闭。
function dismiss(event) {
  if (!open.value) return
  if (event.type === 'keydown') {
    if (event.key === 'Escape') { open.value = false; triggerButton.value?.focus() }
  } else if (!root.value?.contains(event.target)) open.value = false
}
onMounted(() => { document.addEventListener('pointerdown', dismiss); document.addEventListener('keydown', dismiss) })
onBeforeUnmount(() => { document.removeEventListener('pointerdown', dismiss); document.removeEventListener('keydown', dismiss) })
watch(() => [props.uid, props.path], () => { open.value = false })

// 再次展开时让父组件重读客户端的新设置，另两张卡的铃铛同步更新。
watch(open, shown => { if (shown) emit('refresh') })

// 展示客户端采用的数值阈值、提前时间、派遣模式及冷却完成条件。
function trigger(key) {
  const setting = props.settings[key]
  if ('amount' in setting) return labels.reach + ' ' + setting.amount + ' ' + labels.reachAfter
  if (setting.lead) return labels.before[key] + ' ' + setting.lead.n + ' ' + labels.units[setting.lead.unit] + labels.after[key]
  if (key === 'expeditions') return labels.expeditionModes[setting.each ? 'each' : 'all']
  return labels.ready[key]
}
</script>

<template>
  <!-- 只读铃铛与原版放在对应卡片标题栏，展示该账号实际保存的触发条件。 -->
  <div class="reminder-settings" ref="root">
    <button ref="triggerButton" type="button" class="reminder-bell" :class="{ enabled:anyEnabled }" :disabled="!uid" :aria-expanded="open" :aria-label="labels.titles[card]" :title="labels.titles[card]" @click="open = !open"><BellOutlined/></button>
    <div v-if="open" class="reminder-popover" role="dialog" :aria-label="labels.titles[card]">
      <header><h4>{{ labels.titles[card] }}</h4><button type="button" aria-label="关闭" @click="open=false; triggerButton?.focus()"><CloseOutlined/></button></header>
      <p v-if="error" role="alert">{{ error }}</p>
      <p v-else-if="!settings" role="status">{{ labels.loading }}</p>
      <template v-else><div v-for="key in keys" :key="key" class="reminder-row" :title="labels.conditions[key]">
        <span>{{ names[key] }}<small>{{ trigger(key) }}</small></span><span class="switch" :class="{on:settings[key].on}" :aria-label="settings[key].on ? '已开启' : '已关闭'" role="img"></span>
      </div></template>
    </div>
  </div>
</template>

<style scoped>
/* 桌面在铃铛下方展开浮层，窄屏固定在视口内且独立滚动。 */
.reminder-settings { position:relative; display:inline-flex }
.reminder-bell,.reminder-popover header button { display:grid; place-items:center; width:32px; height:32px; border:1px solid var(--mg-inset-line); border-radius:9px; background:var(--mg-control-bg); color:var(--mg-muted); font-size:15px; box-shadow:inset 0 1px 0 var(--mg-rim-top); cursor:pointer }
.reminder-bell:hover,.reminder-bell[aria-expanded=true],.reminder-popover header button:hover { border-color:var(--mg-control-focus); background:var(--mg-control-hover) }
.reminder-bell.enabled { color:var(--mg-accent) }
.reminder-bell { position:relative }
.reminder-bell:not(.enabled)::after { content:""; position:absolute; inset:auto; width:18px; height:1px; background:currentColor; transform:rotate(45deg); box-shadow:0 -1px var(--mg-panel); pointer-events:none }
.reminder-popover { position:absolute; z-index:18; top:calc(100% + 6px); right:0; width:310px; max-height:min(480px,65dvh); overflow:auto; border:1px solid var(--mg-rim-side); border-radius:16px; padding:12px 15px; background:var(--mg-glass-overlay); backdrop-filter:var(--mg-glass-blur); -webkit-backdrop-filter:var(--mg-glass-blur); box-shadow:var(--mg-glass-pop-shadow); color:var(--mg-text); text-align:left }
.reminder-popover header,.reminder-row { display:flex; align-items:center; justify-content:space-between; gap:12px }
.reminder-row { padding:9px 0; font-size:13px; border-top:1px solid var(--mg-line); font-weight:500 }
.reminder-row small { display:block; font-weight:400 }
.switch { display:inline-flex; align-items:center; width:30px; height:18px; border:1px solid var(--mg-inset-line); border-radius:20px; padding:2px; background:var(--mg-control-track); flex:none }
.switch::after { content:""; width:12px; height:12px; border-radius:50%; background:var(--mg-glass-solid); box-shadow:0 1px 3px #0003 }
.switch.on { justify-content:flex-end; background:var(--mg-accent) }
@media(max-width:520px) { .reminder-popover { position:fixed; width:auto; inset:auto 12px 16px; max-height:66dvh } }
</style>
