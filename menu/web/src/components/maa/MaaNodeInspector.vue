<template>
  <aside class="maa-node-inspector">
    <template v-if="node">
      <header class="inspector-head">
        <div class="selected-summary">
          <span class="summary-icon"><component :is="kindIcon" /></span>
          <span>
            <strong>{{ node.label || node.nodeId }}</strong>
            <code>{{ node.nodeId }}</code>
          </span>
        </div>
        <a-segmented v-model:value="mode" block :options="modeOptions" />
      </header>

      <div class="inspector-scroll">
        <a-alert
          v-if="locked"
          class="locked-alert"
          type="info"
          show-icon
          message="运行期间可查看参数，暂不能修改"
        />
        <section v-if="errors.length" class="issue-summary">
          <strong><ExclamationCircleOutlined /> 当前步骤有 {{ errors.length }} 项提示</strong>
          <button v-for="item in errors" :key="`${item.path}-${item.code}`" type="button">
            {{ item.message }}
          </button>
        </section>

        <template v-if="mode === 'basic'">
          <section class="form-section">
            <h3>步骤信息</h3>
            <label class="field" :class="{ invalid: fieldError('label') }">
              <span>步骤名称 <small>日志中显示</small></span>
              <a-input v-model:value="draft.label" :disabled="locked" @blur="commit('label', draft.label)" />
            </label>
            <div class="read-field">
              <span>步骤类型</span>
              <strong>{{ kindLabel }}</strong>
            </div>
          </section>

          <section v-if="kind === 'launch-program'" class="form-section">
            <h3>启动程序</h3>
            <label class="field" :class="{ invalid: fieldError('executable') }">
              <span>程序路径 <small>支持 .exe / .com</small></span>
              <a-input v-model:value="draft.executable" :disabled="locked" placeholder="C:\\Program Files\\App\\App.exe" @blur="commit('custom_action_param.executable', draft.executable)" />
            </label>
            <label class="field">
              <span>启动参数 <small>每行一个参数</small></span>
              <a-textarea v-model:value="draft.arguments" :disabled="locked" :rows="3" @blur="commitArguments" />
            </label>
            <label class="field">
              <span>工作目录 <small>可选</small></span>
              <a-input v-model:value="draft.workingDirectory" :disabled="locked" @blur="commit('custom_action_param.workingDirectory', draft.workingDirectory)" />
            </label>
            <div class="field-grid two">
              <label class="field">
                <span>启动后等待</span>
                <a-input-number v-model:value="draft.startDelay" :disabled="locked" :min="0" :step="100" addon-after="ms" @change="commit('custom_action_param.startDelay', draft.startDelay)" />
              </label>
              <label class="switch-field"><span>等待程序退出</span><a-switch v-model:checked="draft.wait" :disabled="locked" @change="commit('custom_action_param.wait', draft.wait)" /></label>
            </div>
          </section>

          <section v-else-if="kind === 'acquire-window'" class="form-section">
            <h3>获取窗口</h3>
            <label class="field">
              <span>窗口别名 <small>系统自动生成，用于后续切换</small></span>
              <a-input v-model:value="draft.alias" disabled />
            </label>
            <a-alert v-if="!draft.launchStepId && !draft.windowName && !draft.processName && !draft.className" type="info" show-icon message="当前默认绑定运行时前台窗口；如果前面连接了启动程序，选择关联启动步骤即可按进程树自动获取。" />
            <label class="field">
              <span>关联启动步骤 <small>限定为该步骤及其子进程</small></span>
              <a-select v-model:value="draft.launchStepId" :disabled="locked" :options="launchStepOptions" allow-clear show-search @change="commitLaunchStep" />
            </label>
            <label class="field" :class="{ invalid: fieldError('windowName') }">
              <span>窗口标题 <small>可选，多窗口时用于消歧</small></span>
              <a-input v-model:value="draft.windowName" :disabled="locked" placeholder="例如：微信" @blur="commit('custom_action_param.selector.windowName', draft.windowName)" />
            </label>
            <div class="field-grid two">
              <label class="field">
                <span>进程名 <small>可省略 .exe</small></span>
                <a-input v-model:value="draft.processName" :disabled="locked" placeholder="例如：WeChat" @blur="commit('custom_action_param.selector.processName', draft.processName)" />
              </label>
              <label class="field">
                <span>窗口类名 <small>模糊匹配</small></span>
                <a-input v-model:value="draft.className" :disabled="locked" @blur="commit('custom_action_param.selector.className', draft.className)" />
              </label>
            </div>
            <div class="field-grid two">
              <label class="field"><span>查找超时</span><a-input-number v-model:value="draft.timeoutMs" :disabled="locked" :min="100" :step="500" addon-after="ms" @change="commit('custom_action_param.timeoutMs', draft.timeoutMs)" /></label>
              <label class="field"><span>轮询间隔</span><a-input-number v-model:value="draft.pollIntervalMs" :disabled="locked" :min="50" :step="50" addon-after="ms" @change="commit('custom_action_param.pollIntervalMs', draft.pollIntervalMs)" /></label>
              <label class="field"><span>窗口稳定等待</span><a-input-number v-model:value="draft.stabilityMs" :disabled="locked" :min="0" :max="30000" :step="100" addon-after="ms" @change="commit('custom_action_param.stabilityMs', draft.stabilityMs)" /></label>
            </div>
            <div class="switch-grid">
              <label class="switch-field"><span>包含子进程</span><a-switch v-model:checked="draft.includeChildProcesses" :disabled="locked" @change="commit('custom_action_param.includeChildProcesses', draft.includeChildProcesses)" /></label>
              <label class="switch-field"><span>恢复窗口</span><a-switch v-model:checked="draft.restore" :disabled="locked" @change="commit('custom_action_param.restore', draft.restore)" /></label>
            </div>
          </section>

          <section v-else-if="kind === 'switch-window'" class="form-section">
            <h3>切换窗口</h3>
            <label class="field" :class="{ invalid: fieldError('alias') }">
              <span>窗口别名</span>
              <a-select v-model:value="draft.alias" :disabled="locked" :options="aliasOptions" show-search allow-clear @change="commit('custom_action_param.alias', draft.alias || '')" />
            </label>
            <!-- 切换窗口既支持已有别名，也支持从当前系统窗口中选择精确目标。 -->
            <div class="switch-window-picker">
              <div class="switch-window-picker-head">
                <span>当前窗口列表 <small>选择后写入窗口句柄和匹配信息</small></span>
                <a-button size="small" :loading="switchWindowScanning" :disabled="locked" @click="scanSwitchWindows">
                  <SearchOutlined /> 扫描窗口
                </a-button>
              </div>
              <a-select
                v-model:value="draft.windowHandle"
                :disabled="locked || switchWindowScanning"
                :options="switchWindowOptions"
                allow-clear
                show-search
                placeholder="扫描后选择要切换的窗口"
                @change="selectSwitchWindow"
              />
              <a-alert v-if="switchWindowError" type="warning" show-icon :message="switchWindowError" />
              <span class="field-hint">选择窗口后会优先使用精确句柄，可直接切换，无需先添加获取窗口节点；保留窗口别名可兼容原有流程。</span>
            </div>
            <div class="switch-grid">
              <label class="switch-field"><span>恢复窗口</span><a-switch v-model:checked="draft.restore" :disabled="locked" @change="commit('custom_action_param.restore', draft.restore)" /></label>
              <label class="switch-field"><span>激活窗口</span><a-switch v-model:checked="draft.activate" :disabled="locked" @change="commit('custom_action_param.activate', draft.activate)" /></label>
            </div>
          </section>

          <section v-else-if="kind === 'text-click'" class="form-section">
            <h3>文字识别</h3>
            <label class="field" :class="{ invalid: fieldError('expected') }">
              <span>要识别的文字 <small>匹配任意一个</small></span>
              <a-select v-model:value="draft.expected" :disabled="locked" mode="tags" placeholder="输入文字后按回车，可添加多个" @change="commit('expected', draft.expected)" />
            </label>
            <label class="field" :class="{ invalid: fieldError('model') }">
              <span>OCR 模型</span>
              <a-select v-model:value="draft.ocrModel" :disabled="locked" :options="modelOptions" show-search allow-clear @change="commit('model', draft.ocrModel || '')" />
            </label>
            <div class="field-grid two">
              <label class="field"><span>匹配阈值</span><a-input-number v-model:value="draft.threshold" :disabled="locked" :min="0" :max="1" :step="0.05" @change="commit('threshold', draft.threshold)" /></label>
              <label class="field"><span>步骤超时</span><a-input-number v-model:value="draft.timeout" :disabled="locked" :min="0" :step="1000" addon-after="ms" @change="commit('timeout', draft.timeout)" /></label>
            </div>
            <RoiField :value="draft.roi" :invalid="fieldError('roi')" @pick="$emit('pick', 'roi')" @clear="clearRoi" />
          </section>

          <section v-else-if="kind === 'image-click'" class="form-section">
            <h3>图片识别</h3>
            <label class="field" :class="{ invalid: fieldError('template') }">
              <span>图片资源</span>
              <div class="field-action">
                <a-select v-model:value="draft.template" :disabled="locked" :options="imageOptions" show-search allow-clear @change="commit('template', draft.template || '')" />
                <a-tooltip title="截图并保存图片"><a-button :disabled="locked" aria-label="截图并保存图片" @click="$emit('pick', 'image')"><CameraOutlined /></a-button></a-tooltip>
              </div>
            </label>
            <label class="field"><span>匹配阈值</span><a-input-number v-model:value="draft.threshold" :disabled="locked" :min="0" :max="1" :step="0.05" @change="commit('threshold', draft.threshold)" /></label>
            <RoiField :value="draft.roi" :invalid="fieldError('roi')" @pick="$emit('pick', 'roi')" @clear="clearRoi" />
          </section>

          <section v-else-if="kind === 'coordinate-click'" class="form-section">
            <h3>点击位置</h3>
            <div class="coordinate-box" :class="{ invalid: fieldError('target') }">
              <label class="field"><span>X</span><a-input-number v-model:value="draft.targetX" :disabled="locked" :precision="0" @change="commitTarget" /></label>
              <label class="field"><span>Y</span><a-input-number v-model:value="draft.targetY" :disabled="locked" :precision="0" @change="commitTarget" /></label>
              <a-button :disabled="locked" @click="$emit('pick', 'point')"><AimOutlined /> 从窗口点选</a-button>
            </div>
          </section>

          <section v-else-if="kind === 'input-text'" class="form-section">
            <h3>输入内容</h3>
            <label class="field" :class="{ invalid: fieldError('input_text') }">
              <span>文本内容</span>
              <a-textarea v-model:value="draft.inputText" :disabled="locked" :rows="5" placeholder="输入要发送到当前窗口的内容" @blur="commit('input_text', draft.inputText)" />
            </label>
          </section>

          <section v-else-if="kind === 'key'" class="form-section">
            <h3>键盘按键</h3>
            <label class="field" :class="{ invalid: fieldError('key') }">
              <span>虚拟键码</span>
              <a-input-number v-model:value="draft.key" :disabled="locked" :min="0" :max="255" :precision="0" @change="commit('key', draft.key)" />
            </label>
          </section>

          <section v-else-if="kind === 'launch-app' || kind === 'stop-app'" class="form-section">
            <h3>{{ kind === 'launch-app' ? '启动应用' : '关闭应用' }}</h3>
            <label class="field" :class="{ invalid: fieldError('package') }">
              <span>应用包名</span>
              <a-input v-model:value="draft.packageName" :disabled="locked" placeholder="com.example.app" @blur="commit('package', draft.packageName)" />
            </label>
          </section>

          <section v-else-if="kind === 'wait'" class="form-section">
            <h3>等待</h3>
            <label class="field"><span>等待时长</span><a-input-number v-model:value="draft.postDelay" :disabled="locked" :min="0" :step="100" addon-after="ms" @change="commit('post_delay', draft.postDelay)" /></label>
          </section>

          <section v-else-if="kind === 'loop'" class="form-section">
            <h3>循环</h3>
            <div class="field-grid two">
              <label class="field"><span>执行次数</span><a-input-number v-model:value="draft.repeat" :disabled="locked" :min="1" :precision="0" @change="commit('repeat', draft.repeat)" /></label>
              <label class="field"><span>每次间隔</span><a-input-number v-model:value="draft.repeatDelay" :disabled="locked" :min="0" :step="100" addon-after="ms" @change="commit('repeat_delay', draft.repeatDelay)" /></label>
            </div>
          </section>

          <section v-else class="form-section">
            <a-alert type="info" show-icon message="此节点包含高级字段，请切换到“完整参数”编辑。" />
          </section>
        </template>

        <template v-else>
          <section class="form-section">
            <h3>技术字段</h3>
            <label class="field">
              <span>技术节点 ID <small>修改后自动修复引用</small></span>
              <a-input v-model:value="draft.nodeId" :disabled="locked" @blur="commitNodeId" />
            </label>
            <div class="field-grid two">
              <label class="field"><span>识别类型</span><a-select v-model:value="draft.recognition" :disabled="locked" :options="recognitionOptions" show-search @change="commit('recognition', draft.recognition)" /></label>
              <label class="field"><span>动作类型</span><a-select v-model:value="draft.action" :disabled="locked" :options="actionOptions" show-search @change="commit('action', draft.action)" /></label>
            </div>
          </section>
          <section class="form-section raw-params">
            <h3>节点原始参数</h3>
            <span class="section-help">完整保留 Maa 原生字段、next/on_error 候选属性和未知扩展字段，失焦后自动生效。</span>
            <a-textarea v-model:value="draft.rawParams" :disabled="locked" :rows="18" spellcheck="false" @blur="commitRawParams" />
            <span v-if="rawError" class="raw-error">{{ rawError }}</span>
          </section>
        </template>

        <section class="form-section flow-section">
          <h3>流程连接</h3>
          <FlowList
            title="成功后执行"
            channel="next"
            :targets="successTargets"
            :options="targetOptions"
            :disabled="locked"
            @change="updateFlow"
          />
          <FlowList
            title="失败时执行"
            channel="on_error"
            :targets="errorTargets"
            :options="targetOptions"
            :disabled="locked"
            error
            @change="updateFlow"
          />
          <span class="section-help">候选项按从上到下依次尝试，画布连线位置不会改变优先级。</span>
        </section>
      </div>

      <footer>
        <span>参数自动应用</span>
        <div class="footer-actions">
          <a-tooltip title="复制当前步骤">
            <a-button :disabled="locked" aria-label="复制当前步骤" @click="$emit('copy')"><CopyOutlined /></a-button>
          </a-tooltip>
          <a-tooltip title="删除当前步骤">
            <a-button danger :disabled="locked" aria-label="删除当前步骤" @click="$emit('delete')"><DeleteOutlined /></a-button>
          </a-tooltip>
          <a-button :disabled="locked" @click="$emit('test')"><PlayCircleOutlined /> 测试当前步骤</a-button>
        </div>
      </footer>
    </template>

    <div v-else class="inspector-empty">
      <FormOutlined />
      <strong>选择一个步骤查看属性</strong>
      <span>可在画布中单击节点</span>
    </div>
  </aside>
</template>

<script setup>
import { computed, defineComponent, h, reactive, ref, watch } from 'vue'
import { Select } from 'ant-design-vue'
import {
  AimOutlined,
  AppstoreOutlined,
  CameraOutlined,
  CloseCircleOutlined,
  CodeOutlined,
  CopyOutlined,
  DeleteOutlined,
  DesktopOutlined,
  EditOutlined,
  ExclamationCircleOutlined,
  FileImageOutlined,
  FormOutlined,
  HolderOutlined,
  HourglassOutlined,
  KeyOutlined,
  PlayCircleOutlined,
  RedoOutlined,
  SearchOutlined,
  SwapOutlined
} from '@ant-design/icons-vue'
import { getPipelineNodeReferences, getTargetReferenceName, normalizeOcrExpected } from '@/utils/maa/maaPipeline.js'
import { inferMaaNodeKind, MAA_NODE_KINDS } from '@/composables/useMaaWorkbench.js'
import { apiMethods } from '@/utils/api'

const props = defineProps({
  node: { type: Object, default: null },
  nodeOptions: { type: Array, default: () => [] },
  images: { type: Array, default: () => [] },
  models: { type: Array, default: () => [] },
  aliases: { type: Array, default: () => [] },
  errors: { type: Array, default: () => [] },
  locked: { type: Boolean, default: false }
})

const emit = defineEmits(['field', 'replace-params', 'rename', 'set-flow', 'pick', 'copy', 'delete', 'test'])
const mode = ref('basic')
const rawError = ref('')
const modeOptions = [{ label: '基础设置', value: 'basic' }, { label: '完整参数', value: 'full' }]
const recognitionOptions = ['DirectHit', 'TemplateMatch', 'OCR', 'ColorMatch', 'FeatureMatch', 'NeuralNetworkClassify', 'NeuralNetworkDetect', 'Custom'].map((value) => ({ label: value, value }))
const actionOptions = ['DoNothing', 'Click', 'Swipe', 'Key', 'InputText', 'StartApp', 'StopApp', 'ClickKey', 'Custom'].map((value) => ({ label: value, value }))

const draft = reactive({
  nodeId: '', label: '', recognition: '', action: '', rawParams: '', executable: '', arguments: '', workingDirectory: '', wait: false, startDelay: 1500,
  alias: 'main', launchStepId: '', windowHandle: '', windowPID: 0, windowName: '', processName: '', className: '', timeoutMs: 30000, pollIntervalMs: 500, stabilityMs: 1000, includeChildProcesses: true, restore: true, activate: true,
  expected: [], ocrModel: '', template: '', threshold: 0.3, timeout: null, roi: [], targetX: 0, targetY: 0, inputText: '', key: 13, packageName: '', postDelay: 1000, repeat: 2, repeatDelay: 500
})

// 切换窗口的扫描状态独立于节点草稿，避免扫描过程触发流程内容变更。
const switchWindows = ref([])
const switchWindowScanning = ref(false)
const switchWindowError = ref('')

const flatten = (params = {}) => ({
  ...params,
  ...(params.recognition?.param && typeof params.recognition.param === 'object' ? params.recognition.param : {}),
  ...(params.action?.param && typeof params.action.param === 'object' ? params.action.param : {})
})

const loadDraft = () => {
  if (!props.node) return
  const params = props.node.params || {}
  const flat = flatten(params)
  const custom = flat.custom_action_param || {}
  const selector = custom.selector || {}
  const target = Array.isArray(flat.target) ? flat.target : [0, 0]
  Object.assign(draft, {
    nodeId: props.node.nodeId,
    label: props.node.label || props.node.nodeId,
    recognition: props.node.recognition || params.recognition?.type || params.recognition || 'DirectHit',
    action: props.node.action || params.action?.type || params.action || 'DoNothing',
    rawParams: JSON.stringify(params, null, 2),
    executable: custom.executable || '',
    arguments: Array.isArray(custom.arguments) ? custom.arguments.join('\n') : String(custom.arguments || ''),
    workingDirectory: custom.workingDirectory || custom.working_directory || '',
    wait: Boolean(custom.wait),
    startDelay: Number(custom.startDelay ?? custom.start_delay ?? 1500),
    alias: custom.alias || 'main',
    windowHandle: custom.windowHandle || custom.window_handle || selector.handle || selector.windowHandle || '',
    windowPID: Number(custom.windowPID ?? custom.windowPid ?? custom.window_pid ?? selector.pid ?? 0),
    launchStepId: selector.launchStepId || selector.launch_step_id || '',
    windowName: selector.windowName || selector.window_name || '',
    processName: selector.processName || selector.process_name || '',
    className: selector.className || selector.class_name || '',
    timeoutMs: Number(custom.timeoutMs ?? custom.timeout_ms ?? 30000),
    pollIntervalMs: Number(custom.pollIntervalMs ?? custom.poll_interval_ms ?? 500),
    stabilityMs: Number(custom.stabilityMs ?? custom.stability_ms ?? 1000),
    includeChildProcesses: custom.includeChildProcesses ?? custom.include_child_processes ?? true,
    restore: custom.restore ?? true,
    activate: custom.activate ?? true,
    expected: normalizeOcrExpected(flat.expected),
    ocrModel: flat.model || '',
    template: Array.isArray(flat.template) ? flat.template[0] || '' : flat.template || '',
    threshold: Number(flat.threshold ?? 0.3),
    timeout: flat.timeout === undefined ? null : Number(flat.timeout),
    roi: Array.isArray(flat.roi) ? [...flat.roi] : [],
    targetX: Number(target[0] ?? 0),
    targetY: Number(target[1] ?? 0),
    inputText: flat.input_text ?? '',
    key: Number(flat.key ?? 13),
    packageName: flat.package || '',
    postDelay: Number(flat.post_delay ?? 1000),
    repeat: Number(flat.repeat ?? 2),
    repeatDelay: Number(flat.repeat_delay ?? 500)
  })
  rawError.value = ''
}

watch(() => props.node?.nodeId, loadDraft, { immediate: true })
watch(() => props.node?.params, loadDraft, { deep: true })
watch(() => props.node?.label, (value) => { if (value !== undefined) draft.label = value })

const kind = computed(() => inferMaaNodeKind(props.node))
const kindLabel = computed(() => MAA_NODE_KINDS.find((item) => item.kind === kind.value)?.label || '自定义节点')
const iconMap = { 'launch-program': PlayCircleOutlined, 'acquire-window': DesktopOutlined, 'switch-window': SwapOutlined, 'launch-app': AppstoreOutlined, 'stop-app': CloseCircleOutlined, 'text-click': SearchOutlined, 'image-click': FileImageOutlined, 'coordinate-click': AimOutlined, 'input-text': EditOutlined, key: KeyOutlined, wait: HourglassOutlined, loop: RedoOutlined, custom: CodeOutlined }
const kindIcon = computed(() => iconMap[kind.value] || CodeOutlined)

const normalizeOption = (item) => typeof item === 'string' ? item : item?.value || item?.name || item?.path || ''
const imageOptions = computed(() => props.images.map(normalizeOption).filter(Boolean).map((value) => ({ label: value, value })))
const modelOptions = computed(() => props.models.map(normalizeOption).filter(Boolean).map((value) => ({ label: value, value })))
const aliasOptions = computed(() => [...new Set([...props.aliases, draft.alias].filter(Boolean))].map((value) => ({ label: value, value })))
// 将后端扫描结果统一转换为下拉选项，优先用 HWND 作为稳定值。
const switchWindowOptionValue = (item, index) => String(item?.handle || item?.windowHandle || `${item?.pid || 0}:${item?.windowName || ''}:${index}`)
const switchWindowOptions = computed(() => {
  // 草稿已有精确窗口但尚未重新扫描时，补一项临时选项避免下拉显示为空值。
  const scanned = [...switchWindows.value]
  if (draft.windowHandle && !scanned.some((item, index) => switchWindowOptionValue(item, index) === String(draft.windowHandle))) {
    scanned.unshift({
      handle: draft.windowHandle,
      pid: draft.windowPID,
      windowName: draft.windowName,
      className: draft.className,
      processName: draft.processName
    })
  }
  return scanned.map((item, index) => ({
    value: switchWindowOptionValue(item, index),
    label: [item?.windowName || '无标题窗口', item?.processName || '未知进程', item?.pid ? `PID ${item.pid}` : '无 PID', item?.minimized ? '已最小化' : '可用'].join(' · '),
    item
  }))
})
const launchStepOptions = computed(() => props.nodeOptions.filter((item) => (
  item.value !== props.node?.nodeId && (item.kind === 'launch-program' || (!item.kind && item.value.toLowerCase().includes('launch')))
)))
const targetOptions = computed(() => props.nodeOptions.filter((item) => item.value !== props.node?.nodeId))
const successTargets = computed(() => props.node ? getPipelineNodeReferences(props.node, 'next').references : [])
const errorTargets = computed(() => props.node ? getPipelineNodeReferences(props.node, 'onError').references : [])
const fieldError = (fragment) => props.errors.some((item) => String(item.path || '').toLowerCase().includes(String(fragment).toLowerCase()))

const commit = (path, value) => {
  if (!props.node || props.locked) return
  emit('field', { nodeId: props.node.nodeId, path, value })
}
const commitArguments = () => commit('custom_action_param.arguments', draft.arguments.split(/\r?\n/).map((item) => item.trim()).filter(Boolean))
const commitTarget = () => commit('target', [Number(draft.targetX) || 0, Number(draft.targetY) || 0])
const clearRoi = () => { draft.roi = []; commit('roi', undefined) }
const commitNodeId = () => {
  if (!draft.nodeId || draft.nodeId === props.node?.nodeId) return
  emit('rename', { oldId: props.node.nodeId, newId: draft.nodeId })
}
const commitRawParams = () => {
  if (props.locked) return
  try {
    const parsed = JSON.parse(draft.rawParams)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('参数必须是 JSON 对象')
    rawError.value = ''
    emit('replace-params', { nodeId: props.node.nodeId, params: parsed })
  } catch (error) {
    rawError.value = error?.message || 'JSON 格式无效'
  }
}
const commitLaunchStep = (value) => {
  const launchStepId = value || ''
  commit('custom_action_param.selector.launchStepId', launchStepId)
  commit('custom_action_param.selector.source', launchStepId ? 'launchstep' : (draft.windowName || draft.processName || draft.className ? 'selector' : 'foreground'))
}

// 扫描当前 Windows 顶层窗口；旧后端没有 targets/scan 时回退到兼容接口。
const scanSwitchWindows = async () => {
  switchWindowScanning.value = true
  switchWindowError.value = ''
  try {
    let response
    try {
      response = await apiMethods.maaScanTargets({ Controller: 'win32', controller: 'win32' })
    } catch (error) {
      const status = Number(error?.response?.status || error?.statusCode || error?.status)
      if (![404, 405, 501].includes(status)) throw error
      response = await apiMethods.maaWindows()
    }
    const body = response?.data ?? response ?? []
    // Axios 返回体通常是 { status, data }，同时兼容旧接口直接返回数组或命名列表。
    const list = Array.isArray(body)
      ? body
      : (Array.isArray(body.data) ? body.data : (body.windows || body.targets || []))
    // 不把后端明确标记为不可用的窗口放进选择项，避免保存后才发现无法连接。
    switchWindows.value = Array.isArray(list) ? list.filter((item) => item?.available !== false) : []
    if (!switchWindows.value.length) switchWindowError.value = '没有找到可用窗口，请确认目标程序已打开。'
  } catch (error) {
    switchWindows.value = []
    switchWindowError.value = error?.message || error?.error || '扫描窗口失败，请检查 Maa 环境设置。'
  } finally {
    switchWindowScanning.value = false
  }
}

// 选中窗口后同时写入精确句柄和可重获窗口的选择器字段，兼容不同后端版本。
const selectSwitchWindow = (value, option) => {
  const item = option?.item ||
    switchWindowOptions.value.find((candidate) => candidate.value === String(value))?.item ||
    switchWindows.value.find((candidate, index) => switchWindowOptionValue(candidate, index) === String(value))
  if (!item) {
    draft.windowHandle = ''
    draft.windowPID = 0
    ;[
      'custom_action_param.windowHandle',
      'custom_action_param.windowPID',
      'custom_action_param.selector.handle',
      'custom_action_param.selector.pid',
      'custom_action_param.selector.windowName',
      'custom_action_param.selector.className',
      'custom_action_param.selector.processName',
      'custom_action_param.selector.source'
    ].forEach((path) => commit(path, undefined))
    return
  }
  const handle = String(item.handle || item.windowHandle || '').trim()
  const pid = Number(item.pid) || 0
  draft.windowHandle = handle
  draft.windowPID = pid
  commit('custom_action_param.windowHandle', handle)
  commit('custom_action_param.windowPID', pid)
  commit('custom_action_param.selector.handle', handle)
  commit('custom_action_param.selector.pid', pid)
  // 直连窗口不再沿用旧的启动步骤约束，避免切换时被旧选择器再次过滤。
  commit('custom_action_param.selector.launchStepId', undefined)
  commit('custom_action_param.selector.windowName', item.windowName || '')
  commit('custom_action_param.selector.className', item.className || '')
  commit('custom_action_param.selector.processName', item.processName || '')
  // 使用 direct 标记告知后端按当前句柄切换，而不是仅按旧别名查找。
  commit('custom_action_param.selector.source', 'direct')
}

const RoiField = defineComponent({
  name: 'RoiField',
  props: { value: { type: Array, default: () => [] }, invalid: { type: Boolean, default: false } },
  emits: ['pick', 'clear'],
  setup(componentProps, { emit: childEmit }) {
    return () => h('div', { class: ['roi-field', { invalid: componentProps.invalid }] }, [
      h('div', { class: 'roi-copy' }, [h('strong', '识别范围 ROI'), h('span', componentProps.value?.length === 4 ? componentProps.value.join(', ') : '整个窗口')]),
      h('button', { type: 'button', disabled: props.locked, onClick: () => childEmit('pick') }, [h(AimOutlined), ' 从窗口框选']),
      componentProps.value?.length ? h('button', { type: 'button', disabled: props.locked, class: 'clear-roi', onClick: () => childEmit('clear') }, '清除') : null
    ])
  }
})

const FlowList = defineComponent({
  name: 'FlowList',
  props: { title: String, channel: String, targets: Array, options: Array, disabled: Boolean, error: Boolean },
  emits: ['change'],
  setup(componentProps, { emit: childEmit }) {
    const dragIndex = ref(-1)
    const dropIndex = ref(-1)
    const cloneReference = (value) => value && typeof value === 'object' ? JSON.parse(JSON.stringify(value)) : value
    const referenceName = (value) => getTargetReferenceName(value)
    const replaceTarget = (reference, value) => {
      if (!reference || typeof reference !== 'object' || Array.isArray(reference)) return value
      const next = cloneReference(reference)
      if (Object.prototype.hasOwnProperty.call(next, 'name')) next.name = value
      else if (Object.prototype.hasOwnProperty.call(next, 'node')) next.node = value
      else next.name = value
      return next
    }
    const update = (index, value) => {
      const targets = componentProps.targets.map(cloneReference)
      targets[index] = replaceTarget(targets[index], value)
      childEmit('change', { channel: componentProps.channel, targets })
    }
    const move = (index, offset) => {
      const targetIndex = index + offset
      if (targetIndex < 0 || targetIndex >= componentProps.targets.length) return
      const targets = componentProps.targets.map(cloneReference)
      ;[targets[index], targets[targetIndex]] = [targets[targetIndex], targets[index]]
      childEmit('change', { channel: componentProps.channel, targets })
    }
    const remove = (index) => childEmit('change', { channel: componentProps.channel, targets: componentProps.targets.filter((_, itemIndex) => itemIndex !== index) })
    const add = () => {
      const names = componentProps.targets.map(referenceName)
      const value = componentProps.options.find((item) => !names.includes(item.value))?.value || componentProps.options[0]?.value
      if (value) childEmit('change', { channel: componentProps.channel, targets: [...componentProps.targets, value] })
    }
    const resetDrag = () => {
      dragIndex.value = -1
      dropIndex.value = -1
    }
    const startDrag = (event, index) => {
      if (componentProps.disabled) {
        event.preventDefault()
        return
      }
      dragIndex.value = index
      dropIndex.value = index
      event.dataTransfer.effectAllowed = 'move'
      event.dataTransfer.setData('text/plain', String(index))
    }
    const dragOver = (event, index) => {
      if (componentProps.disabled || dragIndex.value < 0) return
      event.preventDefault()
      event.dataTransfer.dropEffect = 'move'
      dropIndex.value = index
    }
    const drop = (event, index) => {
      event.preventDefault()
      const sourceIndex = dragIndex.value
      resetDrag()
      if (componentProps.disabled || sourceIndex < 0 || sourceIndex === index) return
      const targets = componentProps.targets.map(cloneReference)
      const [target] = targets.splice(sourceIndex, 1)
      targets.splice(index, 0, target)
      childEmit('change', { channel: componentProps.channel, targets })
    }
    return () => h('div', { class: ['flow-list', { error: componentProps.error }] }, [
      h('div', { class: 'flow-list-title' }, [h('strong', componentProps.title), h('button', { type: 'button', disabled: componentProps.disabled, onClick: add }, '+ 添加')]),
      ...componentProps.targets.map((target, index) => h('div', {
        class: ['flow-row', { dragging: dragIndex.value === index, 'drop-target': dropIndex.value === index && dragIndex.value !== index }],
        key: `${referenceName(target)}-${index}`,
        onDragover: (event) => dragOver(event, index),
        onDrop: (event) => drop(event, index)
      }, [
        h('span', {
          class: 'flow-drag-handle',
          title: '拖动调整候选顺序',
          'aria-label': '拖动调整候选顺序',
          draggable: !componentProps.disabled,
          onDragstart: (event) => startDrag(event, index),
          onDragend: resetDrag
        }, [h(HolderOutlined)]),
        h('span', { class: 'flow-order' }, index + 1),
        h(Select, { value: referenceName(target), options: componentProps.options, disabled: componentProps.disabled, showSearch: true, onChange: (value) => update(index, value) }),
        h('button', { type: 'button', title: '上移', disabled: componentProps.disabled || index === 0, onClick: () => move(index, -1) }, '↑'),
        h('button', { type: 'button', title: '下移', disabled: componentProps.disabled || index === componentProps.targets.length - 1, onClick: () => move(index, 1) }, '↓'),
        h('button', { type: 'button', title: '删除', disabled: componentProps.disabled, onClick: () => remove(index) }, '×')
      ])),
      !componentProps.targets.length ? h('span', { class: 'empty-flow' }, '未连接') : null
    ])
  }
})
</script>

<style scoped>
.maa-node-inspector {
  display: grid;
  min-width: 0;
  min-height: 0;
  grid-template-rows: auto minmax(0, 1fr) auto;
  border-left: 1px solid #d8e0e9;
  background: #fff;
}

.inspector-head { padding: 12px; border-bottom: 1px solid #e2e8f0; }
.selected-summary { display: flex; min-width: 0; align-items: center; gap: 9px; margin-bottom: 10px; }
.selected-summary > span:last-child { display: grid; min-width: 0; flex: 1; }
.selected-summary strong,
.selected-summary code { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.selected-summary strong { color: #172033; font-size: 13px; }
.selected-summary code { color: #64748b; font-size: 10px; }
.summary-icon { display: grid; width: 32px; height: 32px; place-items: center; border-radius: 6px; color: #1d4ed8; background: #eff6ff; }
.inspector-scroll { min-height: 0; overflow: auto; padding: 12px 13px 24px; }
.locked-alert { margin-bottom: 10px; }

.issue-summary { display: grid; gap: 5px; margin-bottom: 12px; padding: 9px; border: 1px solid #fecaca; border-radius: 6px; background: #fff7f7; }
.issue-summary strong { color: #b91c1c; font-size: 11px; }
.issue-summary button { padding: 0; border: 0; color: #991b1b; background: transparent; font-size: 10px; line-height: 15px; text-align: left; }
.form-section { display: grid; gap: 11px; padding-bottom: 15px; }
.form-section + .form-section { padding-top: 14px; border-top: 1px solid #e2e8f0; }
.form-section h3 { margin: 0; color: #334155; font-size: 11px; }
.field { display: grid; min-width: 0; gap: 5px; }
.field > span,
.read-field > span { color: #475569; font-size: 11px; font-weight: 700; }
.field > span { display: flex; justify-content: space-between; gap: 6px; }
.field small { color: #94a3b8; font-size: 9px; font-weight: 400; }
.field :deep(.ant-input-number),
.field :deep(.ant-select) { width: 100%; }
.field.invalid :deep(.ant-input),
.field.invalid :deep(.ant-input-number),
.field.invalid :deep(.ant-select-selector),
.coordinate-box.invalid { border-color: #dc2626 !important; box-shadow: 0 0 0 1px rgba(220, 38, 38, 0.12); }
.read-field { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-height: 34px; padding: 0 9px; border: 1px solid #e2e8f0; border-radius: 6px; background: #f8fafc; }
.read-field strong { color: #172033; font-size: 11px; }
.field-grid { display: grid; min-width: 0; gap: 9px; }
.field-grid.two { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.switch-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 7px; }
/* 窗口选择区保持紧凑布局，让扫描、选择和兼容提示在窄面板中仍可读。 */
.switch-window-picker { display: grid; gap: 7px; padding: 9px; border: 1px solid #dbeafe; border-radius: 7px; background: #f8fbff; }
.switch-window-picker-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.switch-window-picker-head > span { display: grid; min-width: 0; color: #475569; font-size: 11px; font-weight: 700; }
.switch-window-picker-head small { color: #94a3b8; font-size: 9px; font-weight: 400; }
.switch-window-picker :deep(.ant-select) { width: 100%; }
.switch-window-picker .field-hint { color: #64748b; font-size: 9px; line-height: 1.45; }
.switch-field { display: flex; min-height: 36px; align-items: center; justify-content: space-between; gap: 8px; padding: 6px 8px; border: 1px solid #e2e8f0; border-radius: 6px; color: #475569; background: #f8fafc; font-size: 10px; }
.field-action { display: grid; grid-template-columns: minmax(0, 1fr) 34px; gap: 6px; }
.coordinate-box { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; padding: 9px; border: 1px solid #e2e8f0; border-radius: 6px; background: #f8fafc; }
.coordinate-box > button { grid-column: 1 / -1; }
.section-help { color: #64748b; font-size: 10px; line-height: 15px; }
.raw-params :deep(textarea) { font-family: Consolas, monospace; font-size: 11px; line-height: 1.55; }
.raw-error { color: #b91c1c; font-size: 10px; }

:deep(.roi-field) { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; gap: 6px; align-items: center; padding: 8px; border: 1px solid #e2e8f0; border-radius: 6px; background: #f8fafc; }
:deep(.roi-field.invalid) { border-color: #dc2626; }
:deep(.roi-copy) { display: grid; min-width: 0; }
:deep(.roi-copy strong) { color: #475569; font-size: 10px; }
:deep(.roi-copy span) { overflow: hidden; color: #64748b; font-size: 9px; text-overflow: ellipsis; white-space: nowrap; }
:deep(.roi-field button) { min-height: 30px; border: 1px solid #bfdbfe; border-radius: 5px; color: #1d4ed8; background: #eff6ff; font-size: 10px; }
:deep(.roi-field .clear-roi) { border-color: #e2e8f0; color: #64748b; background: #fff; }

.flow-section { gap: 13px; }
:deep(.flow-list) { display: grid; gap: 6px; }
:deep(.flow-list-title) { display: flex; align-items: center; justify-content: space-between; color: #1d4ed8; font-size: 10px; }
:deep(.flow-list.error .flow-list-title) { color: #b91c1c; }
:deep(.flow-list-title button) { min-height: 28px; border: 0; color: inherit; background: transparent; }
:deep(.flow-row) { display: grid; grid-template-columns: 20px 22px minmax(0, 1fr) 26px 26px 26px; gap: 4px; align-items: center; padding-block: 2px; border-radius: 4px; }
:deep(.flow-row.dragging) { opacity: 0.45; }
:deep(.flow-row.drop-target) { box-shadow: inset 0 0 0 2px #60a5fa; }
:deep(.flow-row .ant-select) { width: 100%; min-width: 0; }
:deep(.flow-drag-handle) { display: grid; width: 20px; height: 30px; place-items: center; color: #94a3b8; font-size: 13px; }
:deep(.flow-drag-handle[draggable='true']) { cursor: grab; }
:deep(.flow-order) { display: grid; height: 22px; place-items: center; border-radius: 4px; color: #1d4ed8; background: #eff6ff; font-size: 9px; font-weight: 800; }
:deep(.flow-row button) { width: 26px; height: 30px; padding: 0; border: 1px solid #e2e8f0; border-radius: 4px; color: #64748b; background: #fff; }
:deep(.empty-flow) { color: #94a3b8; font-size: 10px; }

footer { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 9px 12px; border-top: 1px solid #e2e8f0; background: #fff; }
footer span { color: #64748b; font-size: 9px; }
.footer-actions { display: flex; align-items: center; gap: 5px; }
.inspector-empty { display: grid; grid-row: 1 / -1; place-content: center; justify-items: center; gap: 7px; color: #94a3b8; }
.inspector-empty :deep(svg) { font-size: 26px; }
.inspector-empty strong { color: #475569; font-size: 12px; }
.inspector-empty span { font-size: 10px; }
</style>

<style>
html[data-theme="dark"] .maa-node-inspector {
  /* 暗色工作台变量与 AiTeamRecommend.vue 保持一致。 */
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-surface-hover: rgba(30, 41, 59, 0.58);
  --abgi-field: rgba(15, 23, 42, 0.76);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-separator: rgba(148, 163, 184, 0.16);
  --abgi-field-border: rgba(148, 163, 184, 0.22);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-accent: #3b82f6;
  --abgi-accent-soft: rgba(37, 99, 235, 0.14);
  --abgi-accent-text: #60a5fa;
  --abgi-success: #86efac;
  --abgi-warning: #fbbf24;
  --abgi-danger: #fca5a5;
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
}
/* 深色玻璃面板和蓝色高亮仅在 Apple 主题下生效。 */
html[data-theme="dark"] .maa-node-inspector { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface); box-shadow: var(--abgi-shadow); backdrop-filter: blur(20px) saturate(180%); }
html[data-theme="dark"] .maa-node-inspector :is(.inspector-head, .form-section + .form-section, footer) { border-color: var(--abgi-border); }
html[data-theme="dark"] .maa-node-inspector footer { background: var(--abgi-surface-2); }
html[data-theme="dark"] .maa-node-inspector :is(.selected-summary strong, .form-section h3, .read-field strong, .field > span, .read-field > span, .switch-window-picker-head > span, .roi-copy strong, .inspector-empty strong) { color: var(--abgi-text); }
html[data-theme="dark"] .maa-node-inspector :is(.selected-summary code, .field small, .switch-window-picker-head small, .field-hint, .section-help, .roi-copy span, .flow-drag-handle, .empty-flow, footer span, .inspector-empty) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .maa-node-inspector :is(.summary-icon, .issue-summary, .read-field, .switch-window-picker, .switch-field, .coordinate-box, .roi-field, .roi-field button, .roi-field .clear-roi, .flow-order, .flow-row button) { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface-2); }
html[data-theme="dark"] .maa-node-inspector :is(.issue-summary strong, .issue-summary button, .raw-error, .flow-list.error .flow-list-title) { color: var(--abgi-danger); }
html[data-theme="dark"] .maa-node-inspector .flow-list-title { color: var(--abgi-accent-text); }
html[data-theme="dark"] .maa-node-inspector :is(.field.invalid .ant-input, .field.invalid .ant-input-number, .field.invalid .ant-select-selector, .coordinate-box.invalid) { border-color: var(--abgi-danger) !important; }
</style>
