<template>
  <a-drawer
    :open="open"
    title="Maa 环境与调试目标"
    placement="right"
    width="min(520px, calc(100vw - 20px))"
    @close="$emit('update:open', false)"
  >
    <div class="target-drawer">
      <section class="setup-section">
        <header><h3>环境诊断</h3><a-tag :color="setup.ready ? 'green' : 'orange'">{{ setup.ready ? '可以运行' : '需要处理' }}</a-tag></header>
        <div class="check-list">
          <div v-for="item in checks" :key="item.label" :class="{ ok: item.ok }">
            <CheckCircleOutlined v-if="item.ok" />
            <CloseCircleOutlined v-else />
            <span><strong>{{ item.label }}</strong><small>{{ item.detail }}</small></span>
          </div>
        </div>
        <a-alert
          v-if="!setup.enabled"
          type="warning"
          show-icon
          message="Maa 功能未启用"
          description="流程仍可编辑，开启 Maa 并准备运行库后即可运行。"
        />
        <div class="setup-actions">
          <a-button :loading="setup.loading" @click="$emit('refresh')"><ReloadOutlined /> 重新检查</a-button>
          <a-button type="primary" ghost @click="$emit('settings')"><SettingOutlined /> 去设置</a-button>
        </div>
      </section>

      <section class="target-section">
        <header>
          <h3>外部调试目标</h3>
          <a-tag :color="runtime.initialized && runtime.activated !== false ? 'green' : runtime.initialized ? 'orange' : 'default'">{{ connectionLabel }}</a-tag>
        </header>
        <p>脚本内使用“获取窗口”时，正式运行不需要提前连接。这里用于截图、步骤调试以及 ADB 流程。</p>
        <a-segmented v-model:value="target.controller" block :options="controllerOptions" />

        <template v-if="target.controller === 'win32'">
          <div class="field-grid two">
            <label><span>窗口标题过滤</span><a-input v-model:value="target.windowName" allow-clear placeholder="输入部分标题" /></label>
            <label><span>进程名过滤</span><a-input v-model:value="target.processName" allow-clear placeholder="App 或 App.exe" /></label>
          </div>
          <label><span>窗口类名过滤</span><a-input v-model:value="target.windowClassName" allow-clear /></label>
        </template>
        <template v-else>
          <label><span>ADB 地址</span><a-input v-model:value="target.adbAddress" allow-clear placeholder="127.0.0.1:5555" /></label>
          <label><span>ADB 路径</span><a-input v-model:value="target.adbPath" allow-clear placeholder="留空使用全局配置" /></label>
          <label><span>Agent 路径</span><a-input v-model:value="target.agentPath" allow-clear /></label>
        </template>

        <a-alert v-if="runtime.activationError" type="warning" show-icon :message="runtime.activationError" />

        <div v-if="selectedWindow" class="selected-target">
          <DesktopOutlined />
          <span><strong>{{ targetName(selectedWindow) }}</strong><small>{{ targetDetail(selectedWindow) }}</small></span>
        </div>

        <div class="target-options">
          <a-checkbox v-model:checked="target.persist">设为默认目标</a-checkbox>
        </div>

        <div class="target-actions">
          <a-button :loading="target.scanning" @click="$emit('scan')"><SearchOutlined /> 扫描目标</a-button>
          <a-button type="primary" :disabled="!canConnect" :loading="target.connecting" @click="$emit('connect')"><LinkOutlined /> {{ connectLabel }}</a-button>
          <a-button v-if="runtime.initialized && runtime.controller === 'win32'" :loading="target.activating" @click="$emit('activate')"><AimOutlined /> 激活窗口</a-button>
          <a-button v-if="runtime.initialized" :loading="target.testingScreenshot" @click="$emit('screenshot')"><CameraOutlined /> 测试截图</a-button>
          <a-button v-if="runtime.initialized" danger :loading="target.shuttingDown" @click="$emit('shutdown')"><DisconnectOutlined /> 释放运行时</a-button>
        </div>

        <figure v-if="runtime.screenshotDataUrl" class="screenshot-preview">
          <img :src="runtime.screenshotDataUrl" alt="Maa 目标截图" />
          <figcaption>{{ runtime.screenshotWidth || '-' }} × {{ runtime.screenshotHeight || '-' }}</figcaption>
        </figure>

        <div v-if="target.scanned" class="target-list">
          <button
            v-for="item in currentTargets"
            :key="targetKey(item)"
            type="button"
            :class="{ active: isSelected(item), unavailable: item.available === false }"
            :disabled="item.available === false"
            @click="$emit('select', item)"
          >
            <span class="target-icon"><DesktopOutlined v-if="target.controller === 'win32'" /><MobileOutlined v-else /></span>
            <span>
              <strong>{{ targetName(item) }}</strong>
              <small>{{ targetDetail(item) }}</small>
            </span>
            <CheckOutlined v-if="isSelected(item)" />
          </button>
          <a-empty v-if="!currentTargets.length" :image="simpleImage" description="没有找到匹配目标" />
        </div>
      </section>
    </div>
  </a-drawer>
</template>

<script setup>
import { computed } from 'vue'
import { Empty } from 'ant-design-vue'
import {
  AimOutlined,
  CameraOutlined,
  CheckCircleOutlined,
  CheckOutlined,
  CloseCircleOutlined,
  DesktopOutlined,
  DisconnectOutlined,
  LinkOutlined,
  MobileOutlined,
  ReloadOutlined,
  SearchOutlined,
  SettingOutlined
} from '@ant-design/icons-vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  setup: { type: Object, required: true },
  target: { type: Object, required: true },
  runtime: { type: Object, required: true }
})
defineEmits(['update:open', 'refresh', 'settings', 'scan', 'select', 'connect', 'activate', 'screenshot', 'shutdown'])
const simpleImage = Empty.PRESENTED_IMAGE_SIMPLE
const controllerOptions = [{ label: 'Windows 窗口', value: 'win32' }, { label: 'ADB 设备', value: 'adb' }]

const checks = computed(() => [
  { label: 'Maa 功能开关', ok: props.setup.enabled, detail: props.setup.enabled ? '已启用' : '请前往设置开启' },
  { label: '运行库', ok: props.setup.framework, detail: props.setup.dllVersion || props.setup.version || props.setup.libDir || '未找到 MaaFramework 动态库' },
  { label: '资源目录', ok: props.setup.resource, detail: props.setup.resourceDir || '未找到 MaaResources' },
  { label: 'Pipeline 目录', ok: props.setup.pipeline, detail: props.setup.pipelineDir || '目录不可用' },
  { label: '动态切换窗口', ok: props.setup.dynamicControllerRebind, detail: props.setup.dynamicControllerRebind ? '当前版本支持' : '运行库尚未报告此能力' }
])
const currentTargets = computed(() => props.target.controller === 'adb' ? props.target.devices : props.target.windows)
const selectedWindow = computed(() => props.target.controller === 'win32' ? props.target.selectedWindow : null)
const canConnect = computed(() => props.target.controller === 'adb'
  ? Boolean(props.target.adbAddress)
  : Boolean(selectedWindow.value && selectedWindow.value.available !== false))
const connectLabel = computed(() => props.target.controller === 'adb' ? '连接设备' : '连接并激活')
const connectionLabel = computed(() => {
  if (!props.runtime.initialized) return '未连接'
  if (props.runtime.controller === 'win32' && props.runtime.activated === false) return '已连接，待激活'
  return '已连接'
})
const targetKey = (item) => props.target.controller === 'adb' ? item.address : `${item.handle || ''}-${item.pid || ''}-${item.windowName || ''}`
const targetName = (item) => props.target.controller === 'adb' ? (item.name || item.address || '未命名设备') : (item.windowName || '无标题窗口')
const targetDetail = (item) => props.target.controller === 'adb'
  ? `${item.address || '-'} · ${item.inputMethod || '默认输入'}`
  : `${item.processName || '未知进程'} · PID ${item.pid || '-'} · ${item.className || '未知类名'}${item.minimized ? ' · 已最小化，将自动恢复' : item.available === false ? ' · 不可用' : ''}`
const isSelected = (item) => props.target.controller === 'adb'
  ? props.target.adbAddress === item.address
  : targetKey(props.target.selectedWindow || {}) === targetKey(item)
</script>

<style scoped>
.target-drawer { display: grid; gap: 22px; }
.target-drawer section { display: grid; gap: 12px; }
section > header { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
h3 { margin: 0; color: #172033; font-size: 14px; }
.target-section > p { margin: -5px 0 0; color: #64748b; font-size: 11px; line-height: 1.55; }
.check-list { display: grid; border: 1px solid #e2e8f0; border-radius: 7px; overflow: hidden; }
.check-list > div { display: grid; grid-template-columns: 22px minmax(0, 1fr); gap: 7px; align-items: center; min-height: 48px; padding: 7px 10px; border-bottom: 1px solid #e2e8f0; color: #dc2626; }
.check-list > div:last-child { border-bottom: 0; }
.check-list > div.ok { color: #16a34a; }
.check-list span { display: grid; min-width: 0; }
.check-list strong { color: #334155; font-size: 11px; }
.check-list small { overflow: hidden; color: #64748b; font-size: 9px; text-overflow: ellipsis; white-space: nowrap; }
.setup-actions,
.target-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; }
.field-grid { display: grid; gap: 9px; }
.field-grid.two { grid-template-columns: repeat(2, minmax(0, 1fr)); }
label { display: grid; gap: 5px; }
label > span { color: #475569; font-size: 11px; font-weight: 700; }
.target-list { display: grid; max-height: 340px; gap: 6px; overflow: auto; }
.target-list > button { display: grid; width: 100%; min-height: 58px; grid-template-columns: 34px minmax(0, 1fr) 20px; gap: 8px; align-items: center; padding: 8px; border: 1px solid #e2e8f0; border-radius: 6px; color: #334155; background: #fff; text-align: left; }
.target-list > button:hover { border-color: #93c5fd; }
.target-list > button.active { border-color: #2563eb; background: #eff6ff; }
.target-list > button.unavailable { cursor: not-allowed; opacity: 0.58; }
.target-icon { display: grid; width: 32px; height: 32px; place-items: center; border-radius: 6px; color: #0e7490; background: #ecfeff; }
.target-list button > span:nth-child(2) { display: grid; min-width: 0; }
.target-list strong,
.target-list small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.target-list strong { font-size: 11px; }
.target-list small { color: #64748b; font-size: 9px; }
.selected-target { display: grid; min-height: 48px; grid-template-columns: 24px minmax(0, 1fr); gap: 8px; align-items: center; padding: 8px 10px; border: 1px solid #bfdbfe; border-radius: 6px; color: #1d4ed8; background: #eff6ff; }
.selected-target > span { display: grid; min-width: 0; }
.selected-target strong,
.selected-target small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.selected-target strong { color: #1e3a8a; font-size: 11px; }
.selected-target small { color: #475569; font-size: 9px; }
.target-options { display: flex; justify-content: flex-end; color: #475569; font-size: 11px; }
.screenshot-preview { display: grid; min-height: 120px; margin: 0; place-items: center; overflow: hidden; border: 1px solid #cbd5e1; border-radius: 6px; background: #111827; }
.screenshot-preview img { display: block; width: 100%; max-height: 240px; object-fit: contain; }
.screenshot-preview figcaption { width: 100%; padding: 5px 8px; color: #cbd5e1; background: #1f2937; font-size: 9px; text-align: right; }

@media (max-width: 560px) {
  .field-grid.two { grid-template-columns: 1fr; }
}
</style>

<style>
html[data-theme="dark"] .target-drawer {
  /* 暗色工作台变量与 AiTeamRecommend.vue 保持一致。 */
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-solid: #111c2c;
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-surface-hover: rgba(30, 41, 59, 0.58);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-accent: #3b82f6;
  --abgi-accent-soft: rgba(37, 99, 235, 0.14);
  --abgi-accent-text: #60a5fa;
  --abgi-success: #86efac;
  --abgi-danger: #fca5a5;
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
}
/* 深色目标抽屉覆盖诊断、窗口列表和截图说明，保留目标状态。 */
html[data-theme="dark"] .target-drawer { color: var(--abgi-text); background: var(--abgi-surface-solid); }
html[data-theme="dark"] .target-drawer :is(h3, .check-list strong, label > span, .selected-target strong) { color: var(--abgi-text); }
html[data-theme="dark"] .target-drawer :is(.target-section > p, .check-list small, .target-list small, .selected-target small, .target-options) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .target-drawer :is(.check-list, .check-list > div, .target-list > button) { border-color: var(--abgi-border); }
html[data-theme="dark"] .target-drawer .check-list > div { color: var(--abgi-danger); }
html[data-theme="dark"] .target-drawer .check-list > div.ok { color: var(--abgi-success); }
html[data-theme="dark"] .target-drawer .target-list > button { color: var(--abgi-text); background: var(--abgi-surface); box-shadow: var(--abgi-shadow); backdrop-filter: blur(20px) saturate(180%); }
html[data-theme="dark"] .target-drawer :is(.target-list > button:hover, .target-list > button.active, .target-icon, .selected-target) { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface-2); }
html[data-theme="dark"] .target-drawer .target-list > button.active { border-color: var(--abgi-accent); background: var(--abgi-accent-soft); color: var(--abgi-accent-text); }
html[data-theme="dark"] .target-drawer .screenshot-preview { border-color: var(--abgi-border); background: var(--abgi-surface-2); }
html[data-theme="dark"] .target-drawer .screenshot-preview figcaption { color: var(--abgi-text-secondary); background: var(--abgi-surface-2); }
html[data-theme="dark"] .target-drawer .target-list > button:hover:not(.active) { background: var(--abgi-surface-hover); }
</style>
