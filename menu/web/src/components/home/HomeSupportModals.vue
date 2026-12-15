<template>
    <a-modal
      v-model:open="oneLongModal.visible"
      title="🌸 一条龙运行 🌸"
      :width="isMobile ? '96vw' : '680px'"
      class="anime-modal"
      @cancel="handleOneLongCancel"
    >
      <div class="one-dragon-launch-panel">
        <a-select
          v-model:value="oneLongModal.selectedValue"
          style="width: 100%"
          placeholder="请选择配置"
          :loading="oneLongModal.loading"
          :disabled="oneLongActionInProgress"
          @change="handleOneLongSelectionChange"
        >
          <a-select-option v-for="item in oneLongModal.options" :key="item" :value="item">
            {{ item }}
          </a-select-option>
        </a-select>

        <section class="one-dragon-progress-shell">
          <div class="one-dragon-progress-toolbar">
            <div class="one-dragon-counts" aria-live="polite">
              <span class="one-dragon-count is-completed">
                <CheckCircleOutlined />
                已跑 <strong>{{ oneLongProgressSummary.completed }}</strong>
              </span>
              <span class="one-dragon-count is-pending">
                <ClockCircleOutlined />
                未跑 <strong>{{ oneLongProgressSummary.pending }}</strong>
              </span>
            </div>
            <a-checkbox
              :checked="oneLongAllSelected"
              :indeterminate="oneLongSomeSelected"
              :disabled="oneLongModal.progressStatus !== 'ready' || oneLongModal.groups.length === 0"
              @change="handleOneLongSelectAll"
            >
              全选
            </a-checkbox>
          </div>

          <div class="one-dragon-run-source" :title="oneLongModal.logFile || ''">
            <HistoryOutlined />
            <span>{{ oneLongRunStatusText }}</span>
            <button
              v-if="oneLongModal.progressStatus === 'ready' && oneLongModal.groups.length"
              type="button"
              class="selection-shortcut"
              @click="handleOneLongSelectPending"
            >
              仅选未跑
            </button>
          </div>

          <div v-if="oneLongModal.progressStatus === 'loading'" class="one-dragon-progress-state">
            <LoadingOutlined spin />
            <span>正在读取运行记录</span>
          </div>

          <div v-else-if="oneLongModal.progressStatus === 'error'" class="one-dragon-progress-state is-error">
            <ExclamationCircleOutlined />
            <span>{{ oneLongModal.progressError }}</span>
            <button type="button" class="retry-progress-btn" title="重新读取" @click="handleOneLongRetry">
              <ReloadOutlined />
            </button>
          </div>

          <div v-else-if="oneLongModal.progressStatus === 'ready' && oneLongModal.groups.length === 0" class="one-dragon-progress-state">
            <span>该一条龙没有可运行的配置组</span>
          </div>

          <a-checkbox-group
            v-else-if="oneLongModal.progressStatus === 'ready'"
            class="one-dragon-group-options"
            :value="oneLongModal.selectedGroupNames"
            @change="handleOneLongSelectionUpdate"
          >
            <a-checkbox
              v-for="group in oneLongModal.groups"
              :key="group.name"
              :value="group.name"
              class="one-dragon-group-option"
              :class="{ 'is-completed': group.completed }"
            >
              <span class="one-dragon-group-content">
                <span class="one-dragon-group-name">{{ group.name }}</span>
                <span class="one-dragon-group-status" :class="group.completed ? 'is-completed' : 'is-pending'">
                  <CheckCircleOutlined v-if="group.completed" />
                  <ClockCircleOutlined v-else />
                  {{ group.completed ? '已跑' : '未跑' }}
                </span>
              </span>
            </a-checkbox>
          </a-checkbox-group>
        </section>
      </div>
      <template #footer>
        <div class="modal-footer-custom">
          <button class="cancel-btn" :disabled="oneLongActionInProgress" @click="handleOneLongCancel">取消</button>
          <button
            class="start-btn is-from-start"
            :disabled="oneLongStartDisabled"
            @click="handleOneLongStart"
          >
            <LoadingOutlined v-if="oneLongModal.starting" spin />
            <PlayCircleOutlined v-else />
            <span>{{ oneLongModal.starting ? '启动中...' : '从头启动' }}</span>
          </button>
          <button
            class="start-btn is-continue"
            :disabled="oneLongContinueDisabled"
            @click="handleOneLongContinue"
          >
            <LoadingOutlined v-if="oneLongModal.continuing" spin />
            <HistoryOutlined v-else />
            <span>{{ oneLongContinueActionText }}</span>
          </button>
        </div>
      </template>
    </a-modal>

    <a-modal
      v-model:open="oneRemoteModal.visible"
      title="🧩 1Remote 管理"
      :footer="null"
      :width="isMobile ? '98vw' : '900px'"
      class="anime-modal"
    >
      <div style="padding: 12px 0;">
        <div style="display: flex; flex-wrap: wrap; gap: 12px; align-items: center; margin-bottom: 12px;">
          <a-input
            v-model:value="oneRemoteModal.launcher"
            placeholder="launcher / username"
            style="width: 280px;"
            allowClear
          />
          <a-button type="primary" :loading="oneRemoteModal.startLoading" @click="handleOneRemoteStart">启动 1Remote</a-button>
          <a-button danger :loading="oneRemoteModal.logoffLoading" @click="handleOneRemoteLogoff">注销会话</a-button>
          <a-button :loading="oneRemoteModal.loading" @click="loadOneRemoteSessions">刷新列表</a-button>
        </div>

        <a-table
          :data-source="oneRemoteModal.sessions"
          :columns="oneRemoteColumns"
          :row-key="(record) => record.ID"
          size="small"
          :pagination="{ pageSize: 10 }"
          :row-selection="oneRemoteRowSelection"
        />

        <div style="margin-top: 10px; font-size: 12px; opacity: 0.85;">
          已选择会话ID: {{ oneRemoteSelectedID || '-' }}
        </div>
      </div>
    </a-modal>

    <a-modal
      v-model:open="updateNotesModal.visible"
      title="📋 更新说明"
      :footer="null"
      :width="isMobile ? '95vw' : '600px'"
      class="anime-modal"
    >
      <div class="update-notes-content">
        <div v-if="updateNotesModal.loading" style="text-align:center;padding:40px 0;color:#ff66a3;">加载中...</div>
        <div v-else-if="updateNotesModal.notes.length === 0" style="text-align:center;padding:40px 0;color:#999;">暂无更新说明</div>
        <div v-else>
          <div v-for="(note, index) in updateNotesModal.notes" :key="index" class="note-item">
            <div class="note-header">
              <span class="note-version">{{ note.version }}</span>
              <span class="note-date">{{ note.date }}</span>
            </div>
            <ul class="note-list">
              <li v-for="(item, i) in note.items" :key="i">{{ item }}</li>
            </ul>
          </div>
        </div>
      </div>
    </a-modal>
</template>

<script setup>
import { computed } from 'vue'
import {
  CheckCircleOutlined,
  ClockCircleOutlined,
  ExclamationCircleOutlined,
  HistoryOutlined,
  LoadingOutlined,
  PlayCircleOutlined,
  ReloadOutlined
} from '@ant-design/icons-vue'
import {
  formatContinueGroupActionLabel,
  getDefaultContinueGroupNames,
  summarizeOneDragonGroupProgress
} from '@/views/homeOneDragon.helpers.mjs'

const props = defineProps({
  oneLongModal: { type: Object, required: true },
  oneRemoteModal: { type: Object, required: true },
  updateNotesModal: { type: Object, required: true },
  oneRemoteColumns: { type: Array, required: true },
  oneRemoteSelectedID: { type: String, default: '' },
  isMobile: { type: Boolean, default: false },
  handleOneLongCancel: { type: Function, required: true },
  handleOneLongSelectionChange: { type: Function, required: true },
  handleOneLongSelectionUpdate: { type: Function, required: true },
  handleOneLongStart: { type: Function, required: true },
  handleOneLongContinue: { type: Function, required: true },
  handleOneLongRetry: { type: Function, required: true },
  handleOneRemoteStart: { type: Function, required: true },
  handleOneRemoteLogoff: { type: Function, required: true },
  loadOneRemoteSessions: { type: Function, required: true },
  onOneRemoteSelectChange: { type: Function, required: true }
})

// 汇总状态和按钮状态集中计算，模板只负责渲染和触发操作。
const oneLongProgressSummary = computed(() => summarizeOneDragonGroupProgress(props.oneLongModal.groups))
const oneLongSelectedCount = computed(() => props.oneLongModal.selectedGroupNames?.length || 0)
const oneLongActionInProgress = computed(() => props.oneLongModal.starting || props.oneLongModal.continuing)
const oneLongAllSelected = computed(() => (
  props.oneLongModal.groups.length > 0 && oneLongSelectedCount.value === props.oneLongModal.groups.length
))
const oneLongSomeSelected = computed(() => (
  oneLongSelectedCount.value > 0 && !oneLongAllSelected.value
))
const oneLongRunStatusText = computed(() => {
  if (props.oneLongModal.progressStatus === 'loading') return '正在读取最近一次运行记录'
  if (props.oneLongModal.progressStatus === 'error') return '运行记录读取失败'
  if (!props.oneLongModal.runFound) return '暂无上次运行记录'
  return props.oneLongModal.runCompleted ? '最近一次运行已结束' : '最近一次运行未完整结束'
})
const oneLongContinueActionText = computed(() => formatContinueGroupActionLabel(
  oneLongSelectedCount.value,
  props.oneLongModal.continuing
))
const oneLongStartDisabled = computed(() => (
  props.oneLongModal.loading ||
  oneLongActionInProgress.value ||
  !props.oneLongModal.selectedValue
))
const oneLongContinueDisabled = computed(() => (
  oneLongActionInProgress.value ||
  props.oneLongModal.progressStatus !== 'ready' ||
  oneLongSelectedCount.value === 0
))

// 全选和“仅选未跑”都回传给父组件，由父组件统一保持一条龙原始顺序。
const handleOneLongSelectAll = event => {
  props.handleOneLongSelectionUpdate(event?.target?.checked
    ? props.oneLongModal.groups.map(group => group.name)
    : [])
}

const handleOneLongSelectPending = () => {
  props.handleOneLongSelectionUpdate(getDefaultContinueGroupNames(props.oneLongModal.groups))
}

const oneRemoteRowSelection = computed(() => ({
  selectedRowKeys: props.oneRemoteModal.selectedRowKeys,
  onChange: props.onOneRemoteSelectChange
}))
</script>

<style scoped>
.anime-modal :deep(.ant-modal-content) {
  border-radius: 20px;
  border: 3px solid #ffcce6;
  background: #fff0f5;
}

.anime-modal :deep(.ant-modal-header) {
  background: transparent;
  border-bottom: 2px dashed #ffb6c1;
}

.anime-modal :deep(.ant-modal-title) {
  color: #ff3385;
  text-align: center;
}

.modal-footer-custom {
  display: grid;
  grid-template-columns: minmax(88px, 0.8fr) minmax(120px, 1fr) minmax(140px, 1.15fr);
  gap: 10px;
  padding-top: 15px;
  border-top: 2px dashed #ffb6c1;
  margin-top: 10px;
}

.one-dragon-launch-panel {
  display: grid;
  gap: 14px;
  padding: 18px 0 6px;
}

.one-dragon-progress-shell {
  display: grid;
  min-height: 250px;
  overflow: hidden;
  border: 1px solid #ead7e2;
  border-radius: 8px;
  background: #fffafd;
}

.one-dragon-progress-toolbar {
  display: flex;
  min-height: 50px;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  border-bottom: 1px solid #f0e4eb;
}

.one-dragon-counts {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  gap: 14px;
}

.one-dragon-count {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: #52606d;
  font-size: 13px;
}

.one-dragon-count strong {
  min-width: 1.5em;
  color: currentColor;
  font-size: 16px;
  text-align: center;
}

.one-dragon-count.is-completed {
  color: #16836f;
}

.one-dragon-count.is-pending {
  color: #b76516;
}

.one-dragon-run-source {
  display: flex;
  min-height: 38px;
  align-items: center;
  gap: 7px;
  padding: 8px 14px;
  border-bottom: 1px solid #f3e8ee;
  color: #7a6170;
  font-size: 12px;
}

.one-dragon-run-source > span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.selection-shortcut {
  margin-left: auto;
  padding: 2px 0;
  border: 0;
  background: transparent;
  color: #c3477a;
  cursor: pointer;
  font-size: 12px;
  font-weight: 700;
}

.selection-shortcut:hover,
.selection-shortcut:focus-visible {
  color: #972f5e;
  text-decoration: underline;
  outline: none;
}

.one-dragon-progress-state {
  display: flex;
  min-height: 160px;
  align-items: center;
  justify-content: center;
  gap: 9px;
  padding: 24px;
  color: #766873;
  text-align: center;
}

.one-dragon-progress-state.is-error {
  color: #a84b36;
}

.retry-progress-btn {
  display: inline-grid;
  width: 32px;
  height: 32px;
  flex: 0 0 32px;
  place-items: center;
  border: 1px solid #dfb4a9;
  border-radius: 50%;
  background: #fff;
  color: #a84b36;
  cursor: pointer;
}

.retry-progress-btn:hover,
.retry-progress-btn:focus-visible {
  border-color: #a84b36;
  outline: 2px solid rgba(168, 75, 54, 0.18);
  outline-offset: 2px;
}

.one-dragon-group-options {
  display: grid;
  max-height: min(38vh, 330px);
  overflow-y: auto;
  overscroll-behavior: contain;
}

.one-dragon-group-option {
  width: 100%;
  min-height: 48px;
  margin-inline-start: 0 !important;
  padding: 10px 14px;
  border-bottom: 1px solid #f3e8ee;
  transition: background-color 150ms ease;
}

.one-dragon-group-option:last-child {
  border-bottom: 0;
}

.one-dragon-group-option:hover {
  background: #fff3f8;
}

.one-dragon-group-option.is-completed {
  background: #f5fbf8;
}

.one-dragon-group-option.is-completed:hover {
  background: #edf8f3;
}

.one-dragon-group-option :deep(.ant-checkbox + span) {
  min-width: 0;
  flex: 1;
}

.one-dragon-group-content {
  display: grid;
  min-width: 0;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
}

.one-dragon-group-name {
  min-width: 0;
  overflow-wrap: anywhere;
  color: #4b3b45;
  font-size: 14px;
  font-weight: 650;
}

.one-dragon-group-status {
  display: inline-flex;
  min-width: 58px;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
  font-size: 12px;
  font-weight: 700;
}

.one-dragon-group-status.is-completed {
  color: #16836f;
}

.one-dragon-group-status.is-pending {
  color: #b76516;
}

.modal-footer-custom button {
  width: auto !important;
  min-width: 0;
  margin: 0;
  border-radius: 20px;
  font-size: 14px;
  height: 40px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.cancel-btn {
  background: #fff0f5 !important;
  color: #ff99cc !important;
  border: 2px solid #ffcce6 !important;
  box-shadow: none !important;
}

.cancel-btn:hover {
  background: #ffe6f0 !important;
}

.start-btn {
  color: white !important;
  font-weight: 900;
  gap: 7px;
}

.start-btn.is-from-start {
  background: #c65384 !important;
}

.start-btn.is-continue {
  background: #2563eb !important;
}

.modal-footer-custom button:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

@media (max-width: 576px) {
  .modal-footer-custom {
    grid-template-columns: 0.75fr 1fr 1.15fr;
    gap: 7px;
  }

  .modal-footer-custom button {
    height: 38px;
    padding-inline: 8px;
    font-size: 12px;
  }

  .one-dragon-progress-toolbar {
    align-items: flex-start;
  }

  .one-dragon-counts {
    gap: 8px 12px;
  }

  .one-dragon-group-option {
    padding-inline: 12px;
  }
}

.update-notes-content {
  max-height: 60vh;
  overflow-y: auto;
  padding: 8px 0;
}

.note-item {
  padding: 16px;
  margin-bottom: 16px;
  border-radius: 16px;
  background: rgba(255, 240, 245, 0.7);
  border: 1px solid rgba(255, 182, 193, 0.5);
}

.note-item:last-child {
  margin-bottom: 0;
}

.note-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 10px;
}

.note-version {
  font-size: 16px;
  font-weight: 800;
  color: #ff3385;
  background: linear-gradient(90deg, #ffcce6, #ffe6f0);
  padding: 4px 14px;
  border-radius: 20px;
}

.note-date {
  font-size: 13px;
  color: #d95d93;
}

.note-list {
  list-style: none;
  padding: 0;
  margin: 0;
}

.note-list li {
  position: relative;
  padding: 6px 0 6px 20px;
  font-size: 14px;
  color: #666;
  line-height: 1.6;
}

.note-list li::before {
  content: '🌸';
  position: absolute;
  left: 0;
  top: 6px;
  font-size: 12px;
}
</style>

<style>
/* 深色玻璃：首页辅助弹窗使用不透明深色浮层，保持挂载与原有交互。 */
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) .ant-modal-content {
  background: var(--abgi-surface-solid, #1c1c1e);
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  color: var(--abgi-text, #f5f5f7);
  box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45));
}
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) .ant-modal-header {
  background: var(--abgi-surface-solid, #1c1c1e);
  border-bottom-color: var(--abgi-separator, rgba(255, 255, 255, 0.1));
}
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) .ant-modal-title { color: var(--abgi-text, #f5f5f7); }
/* 深色玻璃：运行面板采用玻璃表面，配置选项和更新条目使用次级底色。 */
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) .one-dragon-progress-shell {
  background: var(--abgi-surface, rgba(28, 28, 30, 0.72));
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  color: var(--abgi-text, #f5f5f7);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45));
}
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) :is(.one-dragon-group-option, .note-item) {
  background: var(--abgi-surface-2, rgba(44, 44, 46, 0.78));
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  color: var(--abgi-text, #f5f5f7);
}
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) .one-dragon-group-option.is-completed { background: var(--abgi-surface-2, rgba(44, 44, 46, 0.78)); }
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) .one-dragon-group-option:hover,
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) .one-dragon-group-option.is-completed:hover { background: var(--abgi-surface-hover, rgba(10, 132, 255, 0.16)); }
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) :is(.one-dragon-progress-toolbar, .one-dragon-run-source, .modal-footer-custom) { border-color: var(--abgi-separator, rgba(255, 255, 255, 0.1)); }
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) :is(.one-dragon-count, .one-dragon-run-source, .one-dragon-progress-state, .note-date) { color: var(--abgi-text-secondary, #a1a1a6); }
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) :is(.one-dragon-group-name, .note-version, .note-list li) { color: var(--abgi-text, #f5f5f7); }
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) :is(.selection-shortcut, .selection-shortcut:hover, .selection-shortcut:focus-visible) { color: var(--abgi-accent-text, #409cff); }
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) :is(.one-dragon-count.is-completed, .one-dragon-group-status.is-completed) { color: var(--abgi-success, #30d158); }
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) :is(.one-dragon-count.is-pending, .one-dragon-group-status.is-pending) { color: var(--abgi-warning, #ff9f0a); }
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) .one-dragon-progress-state.is-error { color: var(--abgi-danger, #ff453a); }
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) .update-notes-content > div[style*="color"] { color: var(--abgi-text-secondary, #a1a1a6) !important; }
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) .note-version { background: var(--abgi-accent-soft, rgba(10, 132, 255, 0.2)); color: var(--abgi-accent-text, #409cff); }
/* 深色玻璃：次级操作使用蓝色悬停，开始按钮使用蓝色强调。 */
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) :is(.retry-progress-btn, .modal-footer-custom .cancel-btn) {
  background: var(--abgi-surface-2, rgba(44, 44, 46, 0.78)) !important;
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14)) !important;
  color: var(--abgi-text, #f5f5f7) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) :is(.retry-progress-btn, .modal-footer-custom .cancel-btn):hover {
  background: var(--abgi-surface-hover, rgba(10, 132, 255, 0.16)) !important;
  border-color: var(--abgi-accent, #0a84ff) !important;
  color: var(--abgi-accent-text, #409cff) !important;
}
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) .retry-progress-btn:focus-visible { border-color: var(--abgi-accent, #0a84ff) !important; outline-color: var(--abgi-accent-soft, rgba(10, 132, 255, 0.2)); }
html[data-theme="dark"] .anime-modal:has(:is(.one-dragon-launch-panel, .update-notes-content, input[placeholder="launcher / username"])) .modal-footer-custom .start-btn {
  background: var(--abgi-accent, #0a84ff) !important;
  border-color: var(--abgi-accent, #0a84ff) !important;
  color: #ffffff !important;
  box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45)) !important;
}
</style>
