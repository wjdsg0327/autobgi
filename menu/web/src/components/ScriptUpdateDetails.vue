<template>
  <Teleport to="body">
    <Transition name="update-details-fade">
      <!-- 独立弹窗展示仓库近期提交，关闭时中止当前弹窗的请求。 -->
      <div v-if="open" class="update-details-mask" @mousedown.self="closeDialog">
        <section
          ref="panelRef"
          class="update-details-panel"
          role="dialog"
          aria-modal="true"
          aria-labelledby="update-details-title"
          tabindex="-1"
        >
          <header class="details-header">
            <div class="details-heading">
              <h2 id="update-details-title">更新详情</h2>
              <p>{{ displayName || scriptName }}</p>
              <span v-if="displayName !== scriptName" class="script-folder">{{ scriptName }}</span>
            </div>
            <button ref="closeButtonRef" type="button" class="close-button" aria-label="关闭更新详情" @click="closeDialog">✕</button>
          </header>

          <div class="details-body">
            <!-- 打开后直接加载近期提交，并说明提交记录与脚本版本范围的关系。 -->
            <section aria-labelledby="update-commits-title" :aria-busy="commits.loading">
              <h3 id="update-commits-title" class="section-title">近期提交</h3>
              <p class="evidence-note">以下为仓库中近期影响该脚本的提交。仓库没有脚本版本号与提交的精确映射，不能将这些记录视为本次升级的完整更新说明。</p>
              <div v-if="commits.loading" class="load-state" role="status">
                <span class="loading-ring" aria-hidden="true"></span>
                <strong>正在读取近期提交…</strong>
              </div>
              <div v-else-if="commits.error" class="load-state error-state" role="alert">
                <strong>近期提交读取失败</strong>
                <p>{{ commits.error }}</p>
                <button type="button" class="action-button" @click="loadCommits">重试</button>
              </div>
              <template v-else-if="commits.data">
                <div class="source-card">
                  <strong>{{ commits.data.source }} · {{ commits.data.branch }}</strong>
                  <span class="repository-path">{{ commits.data.repoUrl }}</span>
                  <span class="repository-path">{{ commits.data.repoPath }}</span>
                </div>
                <div v-if="commitWarnings.length" class="warning-list" role="note">
                  <p v-for="warning in commitWarnings" :key="warning">{{ warning }}</p>
                </div>
                <div v-if="!commitList.length" class="empty-state">暂无近期提交记录。</div>
                <div v-else class="commit-list">
                  <details v-for="commit in commitList" :key="commit.sha" class="commit-card">
                    <summary>
                      <strong class="commit-message">{{ commit.message }}</strong>
                      <span class="commit-meta">{{ commit.shortSha }} · {{ commit.author }} · {{ formatDate(commit.date) }}</span>
                      <span class="commit-file-count">{{ commit.files?.length || 0 }} 个相关文件</span>
                    </summary>
                    <div class="commit-content">
                      <a v-if="safeCommitURL(commit.htmlUrl)" :href="safeCommitURL(commit.htmlUrl)" target="_blank" rel="noopener noreferrer" class="commit-link">在仓库查看提交 ↗</a>
                      <p v-if="!commit.files?.length" class="file-note">该提交的文件清单暂不可用，请查看提示或仓库原始记录。</p>
                      <!-- 文件清单只展示变更类型和路径，重命名时补充原路径或目标路径。 -->
                      <ul v-else class="changed-file-list" aria-label="变更文件">
                        <li v-for="(file, fileIndex) in commit.files" :key="file.path + ':' + fileIndex" class="file-card">
                          <div class="file-row">
                            <span class="file-status" :class="statusClass(file.status)">{{ statusText(file.status) }}</span>
                            <span class="file-path">{{ file.path }}</span>
                            <span v-if="file.sharedDependency" class="dependency-tag">共享依赖</span>
                          </div>
                          <div v-if="file.previousPath || file.targetPath" class="file-path-details">
                            <p v-if="file.previousPath" class="file-note">原路径：{{ file.previousPath }}</p>
                            <p v-if="file.targetPath" class="file-note">目标路径：{{ file.targetPath }}</p>
                          </div>
                        </li>
                      </ul>
                    </div>
                  </details>
                </div>
              </template>
            </section>
          </div>

          <footer class="details-footer">
            <span>提交记录可能随仓库更新而变化。</span>
            <button type="button" class="action-button secondary-button" :disabled="commits.loading" @click="loadCommits">重新读取</button>
            <button type="button" class="action-button" @click="closeDialog">关闭</button>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { apiMethods } from '@/utils/api'

// 弹窗只接收脚本身份，打开后通过只读接口获取近期提交。
const props = defineProps({
  open: { type: Boolean, default: false },
  scriptName: { type: String, default: '' },
  displayName: { type: String, default: '' }
})
const emit = defineEmits(['close'])
const panelRef = ref(null)
const closeButtonRef = ref(null)
const commits = reactive({ data: null, loading: false, error: '' })
const commitWarnings = computed(() => commits.data?.warnings || [])
const commitList = computed(() => commits.data?.commits || [])
let currentController = null
let session = 0
let previousBodyOverflow = ''
let bodyLocked = false

// 取消当前请求，并用弹窗会话和控制器双重校验，防止旧响应覆盖新脚本。
const cancelRequest = () => {
  session += 1
  currentController?.abort()
  currentController = null
}

// 重试和刷新共用只读请求，当前请求被替换后也不会回写旧数据。
const errorText = (error) => error?.message || error?.msg || error?.error || '读取失败，请稍后重试。'
const loadCommits = async () => {
  if (!props.open || !props.scriptName) return
  currentController?.abort()
  const controller = new AbortController()
  currentController = controller
  const requestSession = session
  commits.loading = true
  commits.error = ''
  try {
    const response = await apiMethods.getNewScriptHouseChanges(props.scriptName, controller.signal)
    if (controller.signal.aborted || requestSession !== session || currentController !== controller) return
    if (!response?.data || response.status === 'error' || response.status === 'failed' || response.status === false) {
      throw new Error(errorText(response))
    }
    commits.data = response.data
  } catch (error) {
    if (controller.signal.aborted || requestSession !== session || currentController !== controller) return
    commits.error = errorText(error)
  } finally {
    if (requestSession === session && currentController === controller) {
      commits.loading = false
      currentController = null
    }
  }
}

// 关闭或切换脚本时复位提交状态，并在弹窗存在期间锁定背景滚动。
const unlockBody = () => {
  if (!bodyLocked) return
  document.body.style.overflow = previousBodyOverflow
  bodyLocked = false
}
const closeDialog = () => {
  cancelRequest()
  emit('close')
}
watch(() => [props.open, props.scriptName], ([open, scriptName]) => {
  cancelRequest()
  Object.assign(commits, { data: null, loading: false, error: '' })
  if (!open) {
    unlockBody()
    return
  }
  if (!bodyLocked) {
    previousBodyOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    bodyLocked = true
  }
  nextTick(() => closeButtonRef.value?.focus())
  if (scriptName) loadCommits()
}, { immediate: true })

// 键盘焦点始终停留在弹窗内，Escape 关闭后由页面恢复触发按钮焦点。
const handleKeydown = (event) => {
  if (!props.open) return
  if (event.key === 'Escape') {
    event.preventDefault()
    closeDialog()
    return
  }
  if (event.key !== 'Tab') return
  const focusable = Array.from(panelRef.value?.querySelectorAll('button:not(:disabled), a[href], summary') || [])
    .filter(element => element.getClientRects().length > 0 && element.tabIndex >= 0)
  if (!focusable.length) return
  const first = focusable[0]
  const last = focusable[focusable.length - 1]
  const outside = !panelRef.value?.contains(document.activeElement)
  if ((event.shiftKey && document.activeElement === first) || (!event.shiftKey && document.activeElement === last) || outside) {
    event.preventDefault()
    ;(event.shiftKey ? last : first).focus()
  }
}
onMounted(() => window.addEventListener('keydown', handleKeydown))
onUnmounted(() => {
  cancelRequest()
  unlockBody()
  window.removeEventListener('keydown', handleKeydown)
})

// 文件清单统一显示变更状态，提交信息和文件路径使用文本插值渲染。
const statusText = (status) => ({ added: '新增', modified: '修改', deleted: '删除', renamed: '重命名', copied: '复制' }[status] || '变更')
const statusClass = (status) => `status-${['added', 'modified', 'deleted', 'renamed', 'copied'].includes(status) ? status : 'modified'}`
const formatDate = (value) => {
  if (!value) return '时间未知'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString('zh-CN', { hour12: false })
}
const safeCommitURL = (value) => {
  try {
    const url = new URL(value)
    return ['http:', 'https:'].includes(url.protocol) ? url.href : ''
  } catch {
    return ''
  }
}
</script>

<style scoped>
/* 弹窗传送到页面根部后仍独立保有脚本屋的颜色与可读性。 */
.update-details-mask {
  --details-pink: #cf386b;
  --details-ink: #36222c;
  --details-sub: #806174;
  position: fixed;
  inset: 0;
  z-index: 1200;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  background: rgba(54, 34, 44, 0.34);
  backdrop-filter: blur(8px);
}
.update-details-panel {
  width: min(980px, 100%);
  max-height: min(90dvh, 960px);
  min-height: 300px;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  color: var(--details-ink);
  background: #fff8fb;
  border: 1px solid #fff;
  border-radius: 22px;
  box-shadow: 0 22px 60px rgba(54, 34, 44, 0.24);
  font-family: inherit;
}
.details-header { display: flex; align-items: flex-start; gap: 16px; padding: 22px 24px 14px; }
.details-heading { flex: 1; min-width: 0; }
.details-heading h2 { margin: 0 0 6px; font-size: 20px; font-weight: 800; }
.details-heading p { margin: 0; font-size: 15px; font-weight: 700; overflow-wrap: anywhere; }
.script-folder { display: block; margin-top: 3px; font-size: 12px; color: var(--details-sub); overflow-wrap: anywhere; }
.close-button { flex: none; width: 32px; height: 32px; border-radius: 50%; border: 1px solid #f0cedc; background: #fff; color: var(--details-sub); cursor: pointer; }
/* 单区提交列表保持标题与内容层次，滚动只发生在弹窗主体内。 */
.details-body { flex: 1; min-height: 0; overflow: auto; overscroll-behavior: contain; padding: 18px 24px; border-top: 1px solid #f2dbe5; }
.section-title { margin: 0; font-size: 15px; font-weight: 800; }
.source-card { display: flex; flex-direction: column; gap: 5px; padding: 12px 14px; background: #fff; border: 1px solid #f0d8e2; border-radius: 12px; font-size: 12px; color: var(--details-sub); }
.source-card strong { color: var(--details-ink); font-size: 14px; }
.repository-path, .file-note, .warning-list { overflow-wrap: anywhere; }
.evidence-note { font-size: 12px; line-height: 1.65; color: var(--details-sub); margin: 12px 0; }
.status-added { color: #16643a; background: #e4f5e9; }
.status-modified { color: #8a520c; background: #fff0d7; }
.status-deleted { color: #b12d45; background: #ffe7eb; }
.status-renamed, .status-copied { color: #6952a3; background: #f0eafd; }
.warning-list { margin: 12px 0; padding: 10px 14px; border: 1px solid #efdb9d; border-radius: 10px; color: #795819; background: #fff9e9; font-size: 12px; line-height: 1.65; }
.warning-list p { margin: 4px 0; }
.commit-list { display: flex; flex-direction: column; gap: 9px; }
/* 文件使用静态清单直接列出，长路径自动折行，避免额外的文件展开操作。 */
.changed-file-list { display: flex; flex-direction: column; gap: 8px; margin: 0; padding: 0; list-style: none; }
.file-card { min-width: 0; border: 1px solid #ead4de; border-radius: 10px; background: #fff; overflow: hidden; }
.file-row { display: flex; flex-wrap: wrap; align-items: baseline; gap: 6px 9px; padding: 11px 12px; }
.file-status { flex: none; border-radius: 5px; padding: 2px 6px; font-size: 11px; font-weight: 700; }
.file-path { flex: 1; min-width: 120px; overflow-wrap: anywhere; font-family: ui-monospace, Consolas, monospace; font-size: 12px; line-height: 1.6; }
.dependency-tag { color: #66529a; background: #f0eafd; border-radius: 5px; padding: 2px 6px; font-size: 11px; }
.file-path-details { padding: 0 12px 10px; }
.file-note { font-size: 12px; color: var(--details-sub); line-height: 1.65; margin: 0; }
.commit-card { border: 1px solid #ead4de; border-radius: 12px; background: #fff; overflow: hidden; }
.commit-card > summary { padding: 13px 14px; cursor: pointer; }
.commit-message { display: block; font-size: 13px; line-height: 1.65; white-space: pre-wrap; overflow-wrap: anywhere; }
.commit-meta { display: block; margin-top: 5px; font-size: 11px; line-height: 1.7; color: var(--details-sub); overflow-wrap: anywhere; }
.commit-file-count { display: block; font-size: 11px; color: var(--details-pink); margin-top: 3px; }
.commit-content { display: flex; flex-direction: column; gap: 8px; padding: 0 12px 12px; }
.commit-link { color: var(--details-pink); font-size: 12px; align-self: flex-start; margin: 2px 0 4px; }
.load-state { min-height: 230px; display: flex; align-items: center; justify-content: center; flex-direction: column; gap: 12px; padding: 24px; text-align: center; }
.load-state strong { font-size: 14px; }
.load-state p { margin: 0; max-width: 100%; color: var(--details-sub); font-size: 13px; line-height: 1.7; overflow-wrap: anywhere; }
.error-state strong { color: #ae2f4d; }
.empty-state { padding: 30px 14px; font-size: 13px; text-align: center; color: var(--details-sub); }
.loading-ring { width: 24px; height: 24px; border: 3px solid #f5d6e2; border-top-color: var(--details-pink); border-radius: 50%; animation: details-spin 0.8s linear infinite; }
.details-footer { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; border-top: 1px solid #f0dae4; padding: 13px 24px; }
.details-footer > span { flex: 1; font-size: 11px; color: var(--details-sub); }
.action-button { padding: 8px 16px; border: 1px solid transparent; border-radius: 9px; background: #d44477; color: #fff; cursor: pointer; font-size: 12px; font-weight: 700; }
.secondary-button { background: #fff; border-color: #edcad9; color: #a72553; }
.action-button:disabled { opacity: 0.5; cursor: not-allowed; }
button:focus-visible, a:focus-visible, summary:focus-visible { outline: 2px solid #b73566; outline-offset: 2px; }
.update-details-fade-enter-active, .update-details-fade-leave-active { transition: opacity 0.16s ease; }
.update-details-fade-enter-from, .update-details-fade-leave-to { opacity: 0; }
@keyframes details-spin { to { transform: rotate(360deg); } }
/* 手机端缩短内边距，保留完整提交操作和文件路径信息。 */
@media (max-width: 600px) {
  .update-details-mask { padding: 10px; }
  .update-details-panel { max-height: 94dvh; border-radius: 16px; }
  .details-header { padding: 16px 14px 12px; }
  .details-heading h2 { font-size: 18px; }
  .details-body { padding: 14px; }
  .file-row { padding: 10px; gap: 5px 7px; }
  .file-path { min-width: 100px; }
  .file-path-details { padding: 0 10px 10px; }
  .details-footer { padding: 12px 14px max(12px, env(safe-area-inset-bottom)); gap: 8px; }
  .details-footer > span { flex-basis: 100%; }
  .details-footer button { flex: 1; }
}
@media (prefers-reduced-motion: reduce) {
  .update-details-fade-enter-active, .update-details-fade-leave-active { transition: none; }
  .loading-ring { animation-duration: 1.8s; }
}
</style>

<style>
/* 深色玻璃更新详情复用全局变量，传送到 body 后保持深色配色。 */
html[data-theme="dark"] .update-details-mask {
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  backdrop-filter: blur(20px) saturate(180%);
  --details-pink: var(--abgi-accent-text, #409cff);
  --details-ink: var(--abgi-text, #f5f5f7);
  --details-sub: var(--abgi-text-secondary, #a1a1a6);
  background: rgba(0, 0, 0, 0.58);
  color-scheme: dark;
}
html[data-theme="dark"] .update-details-panel {
  background: var(--abgi-surface-solid, #1c1c1e);
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45));
}
/* 来源、文件和提交卡片使用玻璃面板，辅助按钮保留轻量深色底色。 */
html[data-theme="dark"] .update-details-panel :is(.source-card, .file-card, .commit-card) {
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  background: var(--abgi-surface, rgba(28, 28, 30, 0.72));
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45));
}
html[data-theme="dark"] .update-details-panel :is(.close-button, .secondary-button) {
  background: var(--abgi-surface-2, rgba(44, 44, 46, 0.78));
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  color: var(--abgi-text-secondary, #a1a1a6);
}
html[data-theme="dark"] .update-details-panel :is(.details-body, .details-footer) {
  border-color: var(--abgi-separator, rgba(255, 255, 255, 0.1));
}
html[data-theme="dark"] .update-details-panel :is(.dependency-tag, .file-status, .warning-list) {
  background: var(--abgi-surface-2, rgba(44, 44, 46, 0.78));
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  color: var(--abgi-text, #f5f5f7);
}
/* 主操作使用蓝色，与辅助按钮和状态标签区分。 */
html[data-theme="dark"] .update-details-panel .action-button:not(.secondary-button) {
  background: var(--abgi-accent, #0a84ff);
  border-color: var(--abgi-accent, #0a84ff);
  color: #ffffff;
}
/* 变更状态通过高对比语义色区分，统一标签和警告底色。 */
html[data-theme="dark"] .update-details-panel .status-added {
  color: var(--abgi-success, #30d158);
}
html[data-theme="dark"] .update-details-panel :is(.status-modified, .warning-list) {
  color: var(--abgi-warning, #ff9f0a);
}
html[data-theme="dark"] .update-details-panel :is(.status-deleted, .error-state strong) {
  color: var(--abgi-danger, #ff453a);
}
html[data-theme="dark"] .update-details-panel :is(.status-renamed, .status-copied, .dependency-tag) {
  color: #bf5af2;
}
html[data-theme="dark"] .update-details-panel .loading-ring {
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  border-top-color: var(--abgi-accent-text, #409cff);
}
html[data-theme="dark"] .update-details-panel :is(button:hover:not(:disabled), .commit-card > summary:hover) {
  background: var(--abgi-surface-hover, rgba(10, 132, 255, 0.16));
  color: var(--abgi-accent-text, #409cff);
}
html[data-theme="dark"] .update-details-panel .action-button:not(.secondary-button):hover:not(:disabled) {
  background: var(--abgi-accent, #0a84ff);
  color: #ffffff;
  box-shadow: 0 0 0 3px var(--abgi-accent-soft, rgba(10, 132, 255, 0.2));
}
html[data-theme="dark"] .update-details-panel :is(button:focus-visible, a:focus-visible, summary:focus-visible) {
  outline-color: var(--abgi-accent-text, #409cff);
}
</style>
