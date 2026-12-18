<script setup>
// 分享弹窗只接收当前页面卡片，实时记录自然随页面数据刷新进入预览。
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { shareImage } from './shareCanvas'
import { wishes as labels } from './upstream/i18n/zh/wishes'

const props = defineProps({ cards: { type: Array, required: true }, uid: [String, Number], nickname: String, path: String })
const emit = defineEmits(['close'])
const canvas = ref(null); const viewport = ref(null); const theme = ref('light'); const showName = ref(true); const showUid = ref(false); const logo = ref(true); const recent = ref(false); const picked = ref(new Set(props.cards.map(card => card.key))); const views = ref(Object.fromEntries(props.cards.map(card => [card.key, 'list']))); const dragging = ref(false); let origin
const shown = computed(() => props.cards.filter(card => picked.value.has(card.key)))
function draw() { if (canvas.value && shown.value.length) shareImage(canvas.value, shown.value, { theme: theme.value, nickname: showName.value ? props.nickname : '', uid: showUid.value ? props.uid : '', logo: logo.value, recent: recent.value, views: views.value }) }
function toggle(key) { const next = new Set(picked.value); next.has(key) ? next.delete(key) : next.add(key); picked.value = next }
function down(event) { if (!viewport.value) return; dragging.value = true; origin = { x: event.clientX, y: event.clientY, left: viewport.value.scrollLeft, top: viewport.value.scrollTop }; viewport.value.setPointerCapture?.(event.pointerId) }
function move(event) { if (!dragging.value || !origin || !viewport.value) return; viewport.value.scrollLeft = origin.left - event.clientX + origin.x; viewport.value.scrollTop = origin.top - event.clientY + origin.y }
function up() { dragging.value = false; origin = null }
function save() { if (!canvas.value) return; const link = document.createElement('a'); link.download = labels.share.fileName(new Date().toISOString().slice(0, 10).replaceAll('-', '')); link.href = canvas.value.toDataURL('image/png'); link.click() }
watch([shown, theme, showName, showUid, logo, recent, views], () => nextTick(draw), { deep: true }); onMounted(draw)
</script>

<template>
  <div class="share-dialog-backdrop" role="presentation" @click.self="emit('close')">
    <section class="share-dialog" role="dialog" aria-modal="true" :aria-label="labels.share.title">
      <header><h2>{{ labels.share.title }}</h2><button type="button" @click="emit('close')">×</button></header>
      <div ref="viewport" class="share-preview" :class="{ 'cursor-grabbing': dragging, 'cursor-grab': !dragging, 'select-none': true }" @pointerdown="down" @pointermove="move" @pointerup="up" @pointercancel="up"><canvas ref="canvas" :aria-label="labels.share.preview" /></div>
      <aside><h3>{{ labels.share.pools }}</h3><div v-for="card in cards" :key="card.key" class="share-pool-row"><label><input type="checkbox" :checked="picked.has(card.key)" @change="toggle(card.key)"> {{ card.name }}</label><select v-model="views[card.key]"><option value="list">{{ labels.card.views.list }}</option><option value="grid">{{ labels.card.views.grid }}</option><option value="bar">{{ labels.card.views.bar }}</option></select></div><hr><label><input v-model="showName" type="checkbox"> {{ labels.share.nickname }}</label><label><input v-model="showUid" type="checkbox"> {{ labels.share.uid }}</label><label><input v-model="logo" type="checkbox"> {{ labels.share.logo }}</label><label><input v-model="recent" type="checkbox"> {{ labels.share.recent(12) }}</label><div><button type="button" :aria-pressed="theme === 'light'" @click="theme = 'light'">{{ labels.share.light }}</button><button type="button" :aria-pressed="theme === 'dark'" @click="theme = 'dark'">{{ labels.share.dark }}</button></div></aside>
      <footer><button type="button" @click="emit('close')">{{ labels.share.cancel }}</button><button type="button" :disabled="!shown.length" @click="save">{{ labels.share.save }}</button></footer>
    </section>
  </div>
</template>

<style scoped>
/* 弹窗自身提供分享图的预览滚动、拖动和窄屏布局，不改公共主题文件。 */
.share-dialog-backdrop { position:fixed; inset:0; z-index:200; display:grid; place-items:center; padding:12px; background:#0d142880 }
.share-dialog { display:grid; grid-template-columns:minmax(0,1fr) 260px; gap:14px; width:min(960px,100%); max-height:calc(100dvh - 24px); padding:16px; overflow:auto; color:var(--mg-text); background:var(--mg-panel); border:1px solid var(--mg-line); border-radius:14px }
.share-dialog header,.share-dialog footer { grid-column:1 / -1; display:flex; align-items:center; justify-content:space-between; gap:8px }.share-dialog h2 { font-size:17px }.share-dialog header button { border:0; background:transparent; color:inherit; font-size:22px }.share-preview { min-height:360px; overflow:auto; padding:12px; background:var(--mg-soft); border:1px solid var(--mg-line); border-radius:10px }.share-preview canvas { display:block; max-width:none; margin:auto; border-radius:8px }.share-dialog aside { display:grid; align-content:start; gap:9px; font-size:13px }.share-dialog aside h3 { font-size:13px }.share-pool-row { display:flex; align-items:center; justify-content:space-between; gap:6px }.share-dialog select,.share-dialog footer button,.share-dialog aside button { color:inherit; background:var(--mg-soft); border:1px solid var(--mg-line); border-radius:6px; padding:5px 8px }.share-dialog footer { justify-content:flex-end }.share-dialog footer button:last-child { background:var(--mg-accent); color:#fff }.cursor-grab { cursor:grab }.cursor-grabbing { cursor:grabbing }
@media(max-width:760px) { .share-dialog { grid-template-columns:1fr }.share-dialog aside { grid-column:1 / -1 } }
</style>
