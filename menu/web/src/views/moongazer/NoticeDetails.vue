<script setup>
import { computed } from 'vue'
import MoongazerIcon from './MoongazerIcon.vue'
import NoticeImage from './NoticeImage.vue'
import { arGate } from './upstream/domain/notices'
import { itemOf } from './upstream/domain/wishes'
import { lookup } from './upstream/domain/names'
import { rowName } from './upstream/domain/tasks'
import { formatDateTime } from './upstream/lib/format'

// 公告正文按文本分段渲染，避免将远端公告 HTML 作为页面代码执行。
const props = defineProps({ notice: Object, rows: Array, path: String, uid: Number })
const emit = defineEmits(['close'])
const tasks = computed(() => (props.rows ?? []).filter(row => row.kind === 'event' && row.notice?.id === props.notice?.id))
const ups = computed(() => props.notice?.banner ? [5,4].map(rarity => ({ rarity, items:(props.notice.banner['up'+rarity] ?? []).map(id => {
  const item = itemOf(id)
  return { id, ...(item ? lookup(item.kind,item.key) : { name:String(id) }) }
}) })).filter(group => group.items.length) : [])
</script>

<template>
  <a-modal :open="Boolean(notice)" :get-container="false" :title="notice?.label" :footer="null" :width="640" class="notice-dialog" @cancel="emit('close')">
    <article v-if="notice" class="notice-content">
      <small>{{ formatDateTime(notice.start) }} 至 {{ formatDateTime(notice.end) }}</small>
      <span v-if="arGate(notice)" class="mg-tag">冒险等阶 ≥ {{ arGate(notice) }}</span>
      <p v-if="notice.detail">{{ notice.detail }}</p>
      <NoticeImage v-if="notice.image" :file="notice.image" :uid="uid" :path="path" :alt="notice.label" />
      <section v-if="tasks.length"><h4>待办</h4><div v-for="row in tasks" :key="row.id" class="notice-task"><span>{{ rowName(row) }}</span><small>{{ row.done ? '已完成' : '待完成' }}</small></div></section>
      <section v-for="group in ups" :key="group.rarity"><h4>概率提升 {{ group.rarity }} 星</h4><div class="notice-items"><span v-for="item in group.items" :key="item.id"><MoongazerIcon :name="item.icon" :alt="item.name" :rarity="group.rarity" :path="path" />{{ item.name }}</span></div></section>
      <section v-for="(section,index) in (notice.sections ?? [])" :key="index"><h4 v-if="section.heading">{{ section.heading }}</h4><p v-for="(line,i) in (section.lines ?? [])" :key="i">{{ line }}</p><NoticeImage v-for="file in (section.images ?? []).filter(file => file !== notice.image)" :key="file" :file="file" :uid="uid" :path="path" /></section>
      <button type="button" class="mg-btn notice-close" @click="emit('close')">关闭</button>
    </article>
  </a-modal>
</template>

<style scoped>
/* 弹框继承当前望月主题，正文单独滚动，键盘和遮罩交互交给现有弹框组件。 */
.notice-dialog :deep(.ant-modal-content),.notice-dialog :deep(.ant-modal-header) { background:var(--mg-panel); color:var(--mg-text) }
.notice-dialog :deep(.ant-modal-title),.notice-dialog :deep(.ant-modal-close) { color:var(--mg-text) }
.notice-content { display:grid; gap:12px; max-height:65vh; overflow:auto; padding-right:4px; color:var(--mg-text); font-size:13px; line-height:1.65; overflow-wrap:anywhere }
.notice-content > small,.notice-task small { color:var(--mg-muted) }.notice-content .mg-tag { justify-self:start }
.notice-content h4 { font-size:12px; color:var(--mg-muted); margin-bottom:5px }.notice-content p { margin:0; white-space:pre-line }
.notice-task { display:flex; justify-content:space-between; align-items:center; gap:12px; padding:5px 0; border-top:1px solid var(--mg-line) }
.notice-items { display:flex; flex-wrap:wrap; gap:10px 16px }.notice-items > span { display:flex; align-items:center; gap:7px }.notice-items .mg-item-icon { width:32px; height:32px }
.notice-close { justify-self:end }
</style>
