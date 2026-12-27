<template>
  <!-- 读屏标签包含条目标题，以区分同页多个概要按钮。 -->
  <button type="button" class="peek" :aria-label="`${word} ${name}`" :aria-expanded="shown" @click.stop="$emit('toggle')">{{ word }}</button>
</template>

<script setup>
import { computed } from 'vue'
import { text } from './upstream/i18n'

// 公共文案尚未合入时使用中文默认值，两个收集子页共用同一交互。
const props = defineProps({ shown: Boolean, name: { type: String, required: true } })
defineEmits(['toggle'])
const word = computed(() => props.shown ? text.collection.unpeek ?? '收起' : text.collection.peek ?? '查看概要（可能剧透）')
</script>

<style scoped>
/* 按钮允许键盘聚焦，并与概要正文保持紧凑间距。 */
 .peek { padding:3px 8px; border:1px solid var(--mg-line); border-radius:999px; color:var(--mg-accent); background:var(--mg-soft); font-size:12px; white-space:nowrap; cursor:pointer }
.peek:hover { text-decoration:underline }
</style>
