<script setup>
import { ref, watch } from 'vue'

// 公告图片通过同源鉴权端点读取，切换账号、目录或关闭弹框时释放请求和对象 URL。
const props = defineProps({ file: String, uid: Number, path: String, alt: String })
const url = ref('')
const failed = ref(false)
// 当前公告图片发生错误时立即释放对象 URL，避免错误资源继续占用内存。
const activeObjectUrl = ref('')
function releaseObjectUrl() {
  if (!activeObjectUrl.value) return
  URL.revokeObjectURL(activeObjectUrl.value)
  activeObjectUrl.value = ''
}
watch(() => [props.file, props.uid, props.path], async ([file, uid, path], _, cleanup) => {
  releaseObjectUrl()
  url.value = ''
  failed.value = false
  if (!file || uid == null) return
  const controller = new AbortController()
  cleanup(() => {
    controller.abort()
    releaseObjectUrl()
  })
  try {
    const params = new URLSearchParams({ file, uid: String(uid) })
    if (path) params.set('path', path)
    const token = localStorage.getItem('aBgiToken')
    const response = await fetch('/api/moongazer/notice-image?' + params, {
      headers: token ? { Authorization: token } : {},
      signal: controller.signal,
    })
    if (!response.ok) return
    const blob = await response.blob()
    if (!controller.signal.aborted) {
      activeObjectUrl.value = URL.createObjectURL(blob)
      url.value = activeObjectUrl.value
    }
  } catch { /* 公告图片缺失时继续显示已读取的正文。 */ }
}, { immediate: true })

// 浏览器无法渲染图片时及时清理已经生成的对象 URL。
function handleImageError() {
  failed.value = true
  url.value = ''
  releaseObjectUrl()
}
</script>

<template>
  <!-- 原始公告图片随正文容器缩放，图片读取失败时正文仍可滚动查看。 -->
  <img v-if="url && !failed" :src="url" :alt="alt || ''" class="notice-image" @error="handleImageError">
</template>

<style scoped>
.notice-image { display:block; max-width:100%; height:auto; margin:6px auto; border-radius:8px }
</style>
