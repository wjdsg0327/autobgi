<script setup>
import { computed, ref, watch } from 'vue'
// 限制图标和词条节点数量，列表缩小时钳制当前页。
const props = defineProps({ rows: Array, size: { type: Number, default: 48 } })
const page = ref(1), pages = computed(() => Math.max(1, Math.ceil(props.rows.length / props.size)))
watch(pages, n => { page.value = Math.min(n,page.value) })
</script>
<template>
  <div class="g-row"><small>共 {{ rows.length }} 条</small><span class="g-spacer"/>
    <button class="mg-btn mg-btn-sm" :disabled="page<=1" @click="page--">上一页</button>{{ page }} / {{ pages }}
    <button class="mg-btn mg-btn-sm" :disabled="page>=pages" @click="page++">下一页</button>
  </div>
  <div class="g-grid"><slot v-for="row in rows.slice((page-1)*size,page*size)" :row="row"/></div>
</template>
