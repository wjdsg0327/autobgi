<template>
  <!-- 将共享编辑器挂载到页面根部，并保留弹窗关闭保护与过渡动画。 -->
  <Teleport to="body">
    <transition name="fade-modal">
      <div v-if="showProjectDetailModal" class="modal-overlay pd-overlay" @click="detail.closeProjectDetail()">
        <div class="pd-dialog" role="dialog" aria-modal="true" :aria-label="detailGroupName + ' 配置组详情'" @click.stop>
          <GroupEditorPane :detail="detail" :embedded="false" @close="detail.closeProjectDetail()" />
        </div>
      </div>
    </transition>
  </Teleport>
</template>

<script setup>
// 由弹窗管理详情状态，编辑界面统一复用共享面板。
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useListGroupsDetail } from '@/composables/useListGroupsDetail.js'
import GroupEditorPane from './GroupEditorPane.vue'

// 向详情逻辑注入实时视口尺寸，保持路线抽屉的响应式布局。
const windowHeight = ref(typeof window === 'undefined' ? 720 : window.innerHeight)
const windowWidth = ref(typeof window === 'undefined' ? 1280 : window.innerWidth)
const updateViewportSize = () => {
  windowHeight.value = window.innerHeight
  windowWidth.value = window.innerWidth
}
onMounted(() => {
  updateViewportSize()
  window.addEventListener('resize', updateViewportSize)
})
onBeforeUnmount(() => window.removeEventListener('resize', updateViewportSize))

// 顶层引用用于模板自动解包，完整详情对象直接交给编辑器使用。
const detail = useListGroupsDetail({ windowHeight, windowWidth })
const showProjectDetailModal = detail.showProjectDetailModal
const detailGroupName = detail.detailGroupName

// 保留父页面通过组件引用指定配置组和初始页签的调用方式。
defineExpose({ open: (groupName, tab = 'projects') => detail.openProjectDetail(groupName, tab) })
</script>

<style scoped>
/* 保留遮罩定位、背景模糊和弹窗淡入淡出。 */
.modal-overlay { box-sizing: border-box; position: fixed; top: 0; left: 0; width: 100%; height: 100%; background: rgba(0, 0, 0, 0.5); backdrop-filter: blur(10px) saturate(180%); z-index: 1000; display: flex; align-items: center; justify-content: center; animation: overlayFade 0.3s ease; }
.pd-overlay { padding: 16px; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif; }
.fade-modal-enter-active, .fade-modal-leave-active { transition: opacity 0.3s ease; }
.fade-modal-enter-from, .fade-modal-leave-to { opacity: 0; }
@keyframes overlayFade {
  from { opacity: 0; }
  to { opacity: 1; }
}

/* 限制弹窗尺寸，让共享编辑器在容器内伸缩并独立滚动。 */
.pd-dialog { background: #fff; width: 100%; max-width: 860px; max-height: 90vh; border-radius: 20px; display: flex; flex-direction: column; overflow: hidden; box-shadow: 0 24px 80px rgba(0, 0, 0, 0.18), 0 8px 24px rgba(255, 110, 180, 0.12); animation: pdSlideUp 0.35s cubic-bezier(0.16, 1, 0.3, 1); }
.pd-dialog > :deep(.group-editor-pane) { flex: 1; min-height: 0; }
@keyframes pdSlideUp {
  from { opacity: 0; transform: translateY(30px) scale(0.97); }
  to { opacity: 1; transform: translateY(0) scale(1); }
}

/* 手机端保留底部弹出形态，平板端沿用较窄的弹窗宽度。 */
@media (max-width: 480px) {
  .pd-overlay { padding: 0; align-items: flex-end; }
  .pd-dialog { max-width: 100%; max-height: 95vh; border-radius: 20px 20px 0 0; animation: pdSlideUpMobile 0.3s ease-out; }
  @keyframes pdSlideUpMobile {
    from { transform: translateY(100%); }
    to { transform: translateY(0); }
  }
}
@media (min-width: 481px) and (max-width: 768px) {
  .pd-dialog { max-width: 520px; }
}

/* 弹窗容器适配暗色主题，编辑器内部主题由共享组件负责。 */
:global(html[data-theme="dark"] .pd-dialog) { background: var(--abgi-surface-solid, #1b2540); color: var(--abgi-text, #e3e9f6); box-shadow: var(--abgi-shadow); }
</style>
