<template>
  <div class="screen-page">
    <header class="screen-header">
      <button class="back-button" type="button" @click="router.back()">返回</button>
      <div class="title-block">
        <h1>屏幕共享</h1>
        <p>{{ statusText }}</p>
      </div>
      <div class="toolbar">
        <select v-model="selectedProfile" aria-label="画质档位" @change="changeProfile"> <!-- 选择本机记忆的观看档位。 -->
          <option v-for="profile in profiles" :key="profile.id" :value="profile.id">{{ profile.label }}</option> <!-- 展示四个固定档位。 -->
        </select> <!-- 结束档位选择。 -->
        <button type="button" :disabled="!manualPaused && !hasFrame" @click="toggleFreeze">{{ manualPaused ? '继续' : '冻结' }}</button> <!-- 冻结当前画面或恢复实时观看。 -->
        <button type="button" :disabled="!hasFrame || savingFrame" @click="saveFrame">{{ savingFrame ? '保存中' : '保存画面' }}</button> <!-- 保存完整画面而非缩放后的裁切区域。 -->
        <button type="button" :disabled="!hasFrame" @click="fitImage">适应窗口</button> <!-- 将缩放和拖动复位。 -->
        <button type="button" :disabled="manualPaused" @click="reloadStream">刷新</button> <!-- 手动冻结时避免刷新意外恢复播放。 -->
        <button type="button" @click="toggleFullscreen">
          <FullscreenExitOutlined v-if="isFullscreen" />
          <FullscreenOutlined v-else />
          {{ isFullscreen ? '退出全屏' : '全屏' }}
        </button>
      </div>
    </header>

    <main class="screen-main">
      <section ref="viewerRef" class="viewer" :class="{ 'is-fullscreen-fallback': fallbackFullscreen }">
        <div ref="viewportRef" class="stream-viewport" @wheel="handleWheel" @pointerdown="handlePointerDown" @pointermove="handlePointerMove" @pointerup="handlePointerUp" @pointercancel="handlePointerUp" @lostpointercapture="handlePointerUp"> <!-- 仅画面区域接收手势，独立于键盘及工具栏。 -->
          <div class="stream-layer" :style="transformStyle"> <!-- 实时图片和冻结画布使用完全相同的变换。 -->
            <img v-if="streamUrl" ref="streamRef" :key="streamKey" :data-stream-key="streamKey" :src="streamUrl" class="stream" alt="实时屏幕" draggable="false" @load="handleLoad" @error="handleError" /> <!-- 保留真实图片引用和连接代次以主动断流。 -->
            <canvas v-show="manualPaused" ref="frozenCanvasRef" class="stream" aria-label="已冻结的屏幕画面"></canvas> <!-- 持有同步复制的冻结帧，不重新向服务端截图。 -->
          </div> <!-- 结束共享画面变换层。 -->
        </div> <!-- 结束画面手势区域。 -->
        <div v-if="!isReady && !manualPaused" class="overlay"> <!-- 冻结画面保持可见，不显示连接遮罩。 -->
          <div class="spinner"></div>
          <span>{{ overlayText }}</span>
        </div>
        <div v-if="manualPaused || streamWarning || statusQueryError" class="viewer-notice" role="status"> <!-- 区分冻结、采集停更和状态查询失败。 -->
          <span v-if="manualPaused">画面已冻结{{ selectedProfile !== activeProfile ? '，继续后应用所选画质' : '' }}</span> <!-- 标明暂停期间切档尚未作用于当前冻结帧。 -->
          <span v-if="streamWarning">{{ streamWarning }}</span> <!-- 仅表示服务端采集停更。 -->
          <span v-if="statusQueryError">状态读取失败：{{ statusQueryError }}</span> <!-- 查询失败不冒充采集停止。 -->
        </div> <!-- 结束画面状态提示。 -->
        <div v-if="isFullscreen" class="viewer-actions"> <!-- 全屏时保留冻结、保存和复位入口。 -->
          <button type="button" :disabled="!manualPaused && !hasFrame" @click="toggleFreeze">{{ manualPaused ? '继续' : '冻结' }}</button> <!-- 切换冻结状态。 -->
          <button type="button" :disabled="!hasFrame || savingFrame" @click="saveFrame">保存画面</button> <!-- 保存当前完整帧。 -->
          <button type="button" :disabled="!hasFrame" @click="fitImage">适应窗口</button> <!-- 恢复画面显示范围。 -->
        </div> <!-- 结束全屏操作栏。 -->

        <button
          v-if="isFullscreen"
          class="fullscreen-exit"
          type="button"
          title="退出全屏"
          aria-label="退出全屏"
          @click="toggleFullscreen"
        >
          <FullscreenExitOutlined />
        </button>

        <button
          v-if="!keyboardOpen"
          class="keyboard-fab"
          type="button"
          title="键盘遥控器"
          :style="keyboardFloatingStyle"
          @pointerdown="startKeyboardDrag"
          @click="toggleKeyboardPanel"
        >
          <ControlOutlined />
        </button>

        <section
          v-else
          class="keyboard-remote"
          :style="keyboardFloatingStyle"
        >
          <header class="keyboard-remote-head" @pointerdown="startKeyboardDrag">
            <div>
              <span>键盘遥控器</span>
              <strong>{{ shortcutStatusText }}</strong>
            </div>
            <div class="keyboard-remote-actions">
              <button type="button" title="刷新快捷键" :disabled="shortcutLoading" @click.stop="loadUserShortcuts">
                <ReloadOutlined />
              </button>
              <button type="button" title="收起" @click.stop="keyboardOpen = false">
                <CloseOutlined />
              </button>
            </div>
          </header>

          <div class="keyboard-select-row">
            <select v-model="selectedShortcutId" :disabled="shortcutLoading || userShortcuts.length === 0">
              <option value="" disabled>选择已保存快捷键</option>
              <option v-for="item in userShortcuts" :key="item.id" :value="String(item.id)">
                {{ item.name }} - {{ item.key }}
              </option>
            </select>
            <button
              type="button"
              :disabled="!selectedShortcut || shortcutPressing"
              @click="pressShortcut(selectedShortcut)"
            >
              {{ shortcutPressing ? '发送中' : '按下' }}
            </button>
          </div>

          <div v-if="userShortcuts.length > 0" class="keyboard-custom-list">
            <div
              v-for="item in userShortcuts"
              :key="item.id"
              class="keyboard-custom-item"
            >
              <button
                type="button"
                class="keyboard-custom-press"
                :disabled="shortcutPressing"
                :title="item.key"
                @click="pressShortcut(item)"
              >
                <span>{{ item.name }}</span>
                <strong>{{ item.key }}</strong>
              </button>
              <button
                type="button"
                class="keyboard-custom-delete"
                :disabled="shortcutDeletingId === item.id"
                title="删除快捷键"
                @click.stop="deleteShortcut(item)"
              >
                <CloseOutlined />
              </button>
            </div>
          </div>
          <div v-else class="keyboard-empty">
            暂无已保存快捷键
          </div>

          <form class="keyboard-add-form" @submit.prevent="saveShortcut">
            <input
              v-model.trim="shortcutForm.name"
              type="text"
              maxlength="128"
              placeholder="名称"
              autocomplete="off"
            />
            <input
              v-model.trim="shortcutForm.key"
              list="screen-key-options"
              type="text"
              maxlength="64"
              placeholder="按键"
              autocomplete="off"
            />
            <datalist id="screen-key-options">
              <option v-for="key in keyOptions" :key="key" :value="key" />
            </datalist>
            <button type="submit" :disabled="shortcutSaving" title="新增快捷键">
              <PlusOutlined />
            </button>
          </form>
        </section>
      </section>

      <section class="status-strip">
        <div>
          <span>连接</span>
          <strong>{{ manualPaused ? '已冻结' : (isReady ? '已连接' : '等待画面') }}</strong> <!-- 冻结时不误报视频连接仍然在线。 -->
        </div>
        <div>
          <span>目标帧率上限</span> <!-- 明确这不是浏览器实测收帧率。 -->
          <strong>{{ activeProfileInfo.fps }} FPS</strong> <!-- 展示当前画面所属档位的发送上限。 -->
        </div>
        <div>
          <span>画质</span>
          <strong>{{ activeProfileInfo.label }}</strong> <!-- 以档位名称表达画质，避免暴露编码参数。 -->
        </div>
        <div>
          <span>观看</span>
          <strong>{{ status.activeClients ?? 0 }}</strong>
        </div>
        <div>
          <span>全局发送速率</span> <!-- 当前统计包含全部观看端。 -->
          <strong>{{ networkSpeedText }}</strong>
        </div>
        <div>
          <span>分辨率</span>
          <strong>{{ resolutionText }}</strong>
        </div>
      </section>
    </main>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { message } from 'ant-design-vue'
import {
  CloseOutlined,
  ControlOutlined,
  FullscreenExitOutlined,
  FullscreenOutlined,
  PlusOutlined,
  ReloadOutlined
} from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'
import { useScreenViewport } from '@/composables/useScreenViewport' // 复用专属视口手势逻辑，隔离键盘面板拖动。

const router = useRouter()
const viewerRef = ref(null)
const streamRef = ref(null) // 保存图片元素，直接替换图片源才能可靠取消长连接。
const viewportRef = ref(null) // 指向仅包含画面的手势区域。
const frozenCanvasRef = ref(null) // 保存冻结帧的持久画布节点。
const frameSize = reactive({ width: 0, height: 0 }) // 记录真实显示帧的尺寸以计算缩放边界。
const manualPaused = ref(false) // 独立记录手动冻结，不被前台恢复事件改写。
const frozenAvailable = ref(false) // 只有完整复制成功的画布才能保存和展示。
const savingFrame = ref(false) // 防止重复触发异步图片编码和下载。
const profiles = [ // 固定档位与后端约定一致，页面只发送档位标识。
  { id: 'smooth', label: '流畅', fps: 5 }, // 流畅档降低帧率和输出尺寸。
  { id: 'balanced', label: '均衡', fps: 10 }, // 均衡档作为首次使用的默认选择。
  { id: 'clear', label: '清晰', fps: 15 }, // 清晰档保留原始分辨率。
  { id: 'hd', label: '高清', fps: 15 } // 高清档以更高编码质量保留原始画面的细节。
] // 结束档位定义。
const readProfile = () => { // 浏览器禁用存储时仍能正常观看。
  try { // 读取之前保存的观看偏好。
    const saved = localStorage.getItem('abgiScreenProfile') // 使用专属键避免影响其他页面。
    return profiles.some((profile) => profile.id === saved) ? saved : 'balanced' // 不接受未知或过期的档位名称。
  } catch { return 'balanced' } // 存储不可用时使用均衡档。
} // 结束档位偏好读取。
const selectedProfile = ref(readProfile()) // 下拉框当前选择，可在冻结时为下次播放预选。
const activeProfile = ref(selectedProfile.value) // 标记当前或冻结画面真正使用的档位。
const activeProfileInfo = computed(() => profiles.find((profile) => profile.id === activeProfile.value)) // 统一状态栏显示。
const streamUrl = ref('')
const streamKey = ref(0)
const isReady = ref(false)
const hasFrame = computed(() => manualPaused.value ? frozenAvailable.value : isReady.value && frameSize.width > 0 && frameSize.height > 0) // 没有有效画面时禁止冻结、保存和手势。
const { transformStyle, fitImage, handleWheel, handlePointerDown, handlePointerMove, handlePointerUp, stopGestures, updateViewport } = useScreenViewport({ viewportRef, frameSize, hasFrame }) // 图片与冻结画布共用缩放和拖动状态。
const loadFailed = ref(false)
const nativeFullscreen = ref(false)
const fallbackFullscreen = ref(false)
const shortcutLoading = ref(false)
const shortcutSaving = ref(false)
const shortcutPressing = ref(false)
const shortcutDeletingId = ref(null)
const keyboardOpen = ref(false)
const keyboardDragging = ref(false)
const keyboardMoved = ref(false)
const selectedShortcutId = ref('')
const userShortcuts = ref([])
const shortcutForm = reactive({
  name: '',
  key: ''
})
const keyboardPosition = reactive({
  x: 18,
  y: 18
})
const status = reactive({
  enabled: false,
  activeClients: 0,
  streamBytes: 0,
  frameRate: 10,
  quality: 50,
  bounds: null,
  lastError: ''
})

let statusTimer = null
let reconnectTimer = null
let dragState = null
let lastStreamBytes = null
let lastStreamTime = 0
const pageActive = ref(false) // 标记页面是否处于可见会话，手动冻结时仍可查询状态。
let pagePresented = true // 区分浏览器文档是否已经收到离开页面事件。
let componentDisposed = false // 组件销毁后禁止任何异步回调恢复连接。
let healthTimer = null // 每秒更新停更提示而不增加状态接口请求次数。
const clockNow = ref(Date.now()) // 使用本机经过时间推进服务端提供的帧龄。
const connectionStartedAt = ref(0) // 记录本轮首次等待画面的开始时间。
const statusReceivedAt = ref(0) // 记录帧龄样本到达时间，避免依赖两端时钟一致。
const statusQueryError = ref('') // 单独保存接口查询错误，不覆盖服务端抓屏错误。
let saveGeneration = 0 // 让离开页面后的图片编码结果失效。
const downloadUrls = new Map() // 统一管理下载临时地址及其释放定时器。
const pendingSnapshots = new Set() // 页面退出时也释放尚在编码的临时画布。
let statusRequestId = 0 // 为状态请求分配递增序号，以判断响应先后顺序。
let appliedStatusRequestId = 0 // 记录已经处理的最新响应，避免慢请求被持续轮询全部丢弃。
const stoppedStreamImage = 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7' // 用透明图片终止旧流，避免空地址产生额外页面请求。

const token = computed(() => localStorage.getItem('aBgiToken') || '')
const networkSpeed = ref(0)
const isFullscreen = computed(() => nativeFullscreen.value || fallbackFullscreen.value)

const keyOptions = [
  'F1',
  'F2',
  'F3',
  'F4',
  'F5',
  'F6',
  'F7',
  'F8',
  'F9',
  'F10',
  'F11',
  'F12',
  'Escape',
  'Return',
  'Space',
  'Tab',
  'Back',
  'D1',
  'D2',
  'D3',
  'D4',
  'D5',
  'D6',
  'D7',
  'D8',
  'D9',
  'D0',
  'NumPad0',
  'NumPad1',
  'NumPad2',
  'NumPad3',
  'NumPad4',
  'NumPad5',
  'NumPad6',
  'NumPad7',
  'NumPad8',
  'NumPad9'
]

const resolutionText = computed(() => {
  const width = frameSize.width || status.streamWidth // 优先显示当前实际图片或冻结画布的宽度。
  const height = frameSize.height || status.streamHeight // 尚未解码时使用当前档位服务端输出尺寸。
  return width && height ? `${width}×${height}` : '等待画面' // 不将主显示器尺寸误作压缩后输出尺寸。
})

const formatBytesPerSecond = (value) => {
  if (!Number.isFinite(value) || value <= 0) return '0 KB/s'
  if (value >= 1024 * 1024) return `${(value / 1024 / 1024).toFixed(2)} MB/s`
  return `${(value / 1024).toFixed(1)} KB/s`
}

const networkSpeedText = computed(() => {
  if (!statusReceivedAt.value) return '等待中' // 全局发送速率独立于当前页面是否冻结。
  return formatBytesPerSecond(networkSpeed.value)
})

const streamWarning = computed(() => { // 仅根据服务端帧龄提示采集停更，不推测浏览器实际收帧延迟。
  if (!pageActive.value || manualPaused.value || !streamUrl.value || !status.enabled || statusQueryError.value) return '' // 暂停和查询失败时不显示停更告警。
  if (status.frameAgeMs !== null && status.frameAgeMs !== undefined && statusReceivedAt.value) { // 已有服务端帧时按收到样本后的经过时间推进。
    const age = Number(status.frameAgeMs) + Math.max(0, clockNow.value - statusReceivedAt.value) // 避免浏览器和服务器时钟差导致误报。
    return age > 6000 ? '采集画面已停止更新' : '' // 超过六秒未采集到新帧才提示。
  } // 结束已有帧的停更判断。
  return connectionStartedAt.value && clockNow.value - connectionStartedAt.value > 6000 ? '尚未获取画面，请检查电脑的屏幕采集状态' : '' // 首次连接没有帧时提供单独提示。
}) // 结束停更提示计算。

const statusText = computed(() => {
  if (manualPaused.value) return '画面已冻结，可缩放查看或保存' // 手动冻结始终优先显示用户选择的状态。
  if (!pageActive.value) return '已在后台暂停' // 区分后台自动暂停和网络断线。
  if (!status.enabled) return '实时屏幕未开启'
  if (status.lastError) return status.lastError
  if (streamWarning.value) return streamWarning.value // 采集停止时不继续声称画面正在更新。
  if (isReady.value) return '正在接收实时画面'
  return '正在建立连接'
})

const overlayText = computed(() => {
  if (!status.enabled) return '请先在 ABGI 设置中开启实时屏幕'
  if (loadFailed.value) return '连接中断，正在重试'
  return '正在连接屏幕流'
})

const selectedShortcut = computed(() => {
  if (!selectedShortcutId.value) return null
  return userShortcuts.value.find((item) => String(item.id) === String(selectedShortcutId.value)) || null
})

const shortcutStatusText = computed(() => {
  if (shortcutPressing.value) return '正在发送按键'
  if (shortcutLoading.value) return '正在加载'
  if (userShortcuts.value.length === 0) return '暂无自定义快捷键'
  return `已保存 ${userShortcuts.value.length} 个`
})

const keyboardFloatingStyle = computed(() => ({
  left: `${keyboardPosition.x}px`,
  top: `${keyboardPosition.y}px`
}))

const buildStreamUrl = () => {
  const params = new URLSearchParams({
    tk: token.value,
    profile: activeProfile.value, // 每次请求独立选择档位，不改变其他观看端。
    t: `${Date.now()}-${streamKey.value}` // 同一毫秒内刷新也使用不同地址，避免复用旧图片请求。
  })
  return `/api/abgiScreen/stream?${params.toString()}`
}

const stopStream = () => { // 在退出、刷新和重连时共用真实图片请求的清理逻辑。
  streamKey.value += 1 // 先使旧连接失效，阻止取消图片时触发的事件安排重连。
  clearTimeout(reconnectTimer) // 取消尚未执行的自动重连。
  reconnectTimer = null // 清除定时器引用，便于重复调用清理函数。
  if (streamRef.value) streamRef.value.src = stoppedStreamImage // 同步替换真实图片源，不依赖卸载期间已停止的响应式渲染。
  streamUrl.value = '' // 清除模板中的流地址，正常渲染时同步移除图片。
  isReady.value = false // 清理后不再显示已连接状态。
  loadFailed.value = false // 新连接重新开始时不保留上一次错误提示。
  if (!manualPaused.value) { frameSize.width = 0; frameSize.height = 0 } // 冻结时保留画布尺寸，其余场景等待新图片尺寸。
} // 结束图片流清理。

const startStream = () => { // 每次建立连接前先取消旧流。
  if (!pageActive.value || componentDisposed || manualPaused.value) return // 后台、销毁或手动冻结时禁止创建连接。
  stopStream() // 刷新和自动重连都不能遗留旧图片请求。
  activeProfile.value = selectedProfile.value // 仅在实际开始播放时应用预选档位。
  clearFrozenFrame() // 开始新的实时连接时释放不再展示的冻结画布。
  status.frameAgeMs = null // 不将上一档位的帧龄用于新连接。
  status.streamWidth = 0; status.streamHeight = 0 // 等待新档位真实输出尺寸。
  connectionStartedAt.value = Date.now(); clockNow.value = Date.now() // 重新记录首次等待画面的时间。
  statusReceivedAt.value = 0; statusQueryError.value = '' // 清除旧连接状态样本及查询错误。
  resetNetworkSpeed() // 换流后重新采样全局发送速度。
  if (!token.value) { // 缺少登录凭据时保持流已关闭。
    router.push('/login') // 交由现有登录页面完成认证。
    return // 不再生成未认证的流地址。
  } // 结束登录凭据检查。
  streamUrl.value = buildStreamUrl() // 只为当前激活页面创建新的图片请求。
  loadStatus() // 读取与新图片相同档位的状态。
} // 结束连接启动。

const reloadStream = () => { // 手动刷新复用相同的连接替换逻辑。
  if (!pageActive.value || componentDisposed || manualPaused.value) return // 忽略退出后或冻结状态下的刷新操作。
  startStream() // 主动取消旧流后建立新流。
} // 结束手动刷新。

const isCurrentStreamEvent = (event) => { // 校验图片事件仍属于当前连接。
  const image = event?.currentTarget // 使用绑定监听器的图片节点识别事件来源。
  return pageActive.value && !componentDisposed && !manualPaused.value && Boolean(streamUrl.value) && image === streamRef.value && Number(image?.dataset.streamKey) === streamKey.value && image?.getAttribute('src') === streamUrl.value // 排除旧图片、透明占位图及已退出页面的事件。
} // 结束图片事件校验。

const handleLoad = (event) => { // 只接收当前图片的加载成功事件。
  if (!isCurrentStreamEvent(event)) return // 旧图片加载完成不得恢复连接状态。
  clearTimeout(reconnectTimer) // 已恢复画面时取消此前安排的重试。
  reconnectTimer = null // 清除失效的重试引用。
  frameSize.width = event.currentTarget.naturalWidth; frameSize.height = event.currentTarget.naturalHeight // 使用已解码画面的自然尺寸计算手势边界和截图大小。
  isReady.value = true // 显示当前流已经就绪。
  loadFailed.value = false // 清除当前连接的失败提示。
} // 结束画面加载处理。

const handleError = (event) => { // 图片加载失败时仅重试当前连接。
  if (!isCurrentStreamEvent(event)) return // 主动取消旧流产生的错误不能触发重连。
  const generation = streamKey.value // 记录安排重试时所属的连接代次。
  isReady.value = false // 当前流已无法显示画面。
  loadFailed.value = true // 展示等待重试的提示。
  resetNetworkSpeed() // 中断后重新计算网速。
  clearTimeout(reconnectTimer) // 多次错误只保留一个重试任务。
  reconnectTimer = setTimeout(() => { // 保留现有的一点五秒自动重试间隔。
    reconnectTimer = null // 执行时释放当前定时器引用。
    if (pageActive.value && !componentDisposed && !manualPaused.value && generation === streamKey.value) startStream() // 页面退出、冻结或连接被替换后忽略旧重试。
  }, 1500) // 延迟重试，避免连接失败时频繁发送请求。
} // 结束画面错误处理。

const loadStatus = async () => { // 读取状态时防止旧页面和旧连接的响应回写。
  if (!pageActive.value || componentDisposed) return // 后台页面不再发送状态请求，前台冻结仍保留查询。
  const generation = streamKey.value // 记录请求发起时的连接代次。
  const requestId = ++statusRequestId // 记录当前请求顺序，但不因新请求发出而丢弃仍有效的响应。
  try { // 保留状态接口失败时的页面提示。
    const res = await apiMethods.abgiScreenStatus({ profile: activeProfile.value }) // 状态与当前实际显示或冻结画面使用相同档位。
    if (!pageActive.value || componentDisposed || generation !== streamKey.value || requestId < appliedStatusRequestId) return // 丢弃失效连接的响应及比已处理响应更早的结果。
    appliedStatusRequestId = requestId // 推进已处理响应序号，允许慢于轮询间隔的请求仍然更新状态。
    Object.assign(status, res || {}) // 只将有效响应写入当前页面。
    statusReceivedAt.value = Date.now(); clockNow.value = Date.now() // 记录本地接收时间以推进服务端帧龄。
    statusQueryError.value = '' // 有效响应恢复后立即移除查询错误。
    updateNetworkSpeed(res?.streamBytes) // 只使用当前连接期间的有效状态采样。
  } catch (error) { // 状态请求失败时同样检查其有效性。
    if (!pageActive.value || componentDisposed || generation !== streamKey.value || requestId < appliedStatusRequestId) return // 旧请求失败不能覆盖当前连接或更新的已处理结果。
    appliedStatusRequestId = requestId // 记录当前错误的顺序，避免更早的成功响应覆盖新错误。
    statusQueryError.value = error?.msg || error?.error || error?.message || '无法连接状态接口' // 查询失败单独显示，不覆盖服务端采集错误。
  } // 结束状态请求处理。
} // 结束状态读取。

const updateNetworkSpeed = (streamBytes) => {
  const bytes = Number(streamBytes)
  const now = Date.now()
  if (!Number.isFinite(bytes) || bytes < 0) return

  if (lastStreamBytes !== null && now > lastStreamTime && bytes >= lastStreamBytes) {
    const elapsedSeconds = (now - lastStreamTime) / 1000
    networkSpeed.value = elapsedSeconds > 0 ? (bytes - lastStreamBytes) / elapsedSeconds : 0
  } else if (lastStreamBytes !== null && bytes < lastStreamBytes) {
    networkSpeed.value = 0
  }

  lastStreamBytes = bytes
  lastStreamTime = now
}

const resetNetworkSpeed = () => {
  networkSpeed.value = 0
  lastStreamBytes = null
  lastStreamTime = 0
}

const clearFrozenFrame = () => { // 释放已经不再使用的冻结图像内存。
  frozenAvailable.value = false // 禁止保存已经释放的画布。
  if (frozenCanvasRef.value) { frozenCanvasRef.value.width = 0; frozenCanvasRef.value.height = 0 } // 重置画布尺寸立即释放像素缓冲。
} // 结束冻结帧释放。

const copyCurrentFrame = (canvas) => { // 在同一同步任务中复制用户此刻看到的完整画面。
  const source = manualPaused.value ? frozenCanvasRef.value : streamRef.value // 冻结时始终取冻结画布，不发起新的服务端截图。
  const width = manualPaused.value ? source?.width : source?.naturalWidth // 图片截图使用自然尺寸，不受视口缩放影响。
  const height = manualPaused.value ? source?.height : source?.naturalHeight // 保留当前帧的完整高度。
  if (!hasFrame.value || !source || !width || !height || !canvas) throw new Error('尚无可用画面') // 没有有效帧时不能生成空白图片。
  canvas.width = width; canvas.height = height // 按原始帧尺寸建立独立副本。
  const context = canvas.getContext('2d') // 获取浏览器画布的图像复制上下文。
  if (!context) throw new Error('浏览器无法创建图片画布') // 不支持画布时保留实时播放并说明失败。
  context.drawImage(source, 0, 0, width, height) // 同步捕获当前帧后再允许断流或异步编码。
  return { width, height } // 返回已复制画面的真实尺寸。
} // 结束当前帧复制。

const toggleFreeze = () => { // 手动冻结和继续只改变本页面的播放意图。
  if (!pageActive.value || componentDisposed) return // 后台页面不接受迟到操作。
  if (manualPaused.value) { // 用户明确继续后才解除手动暂停。
    manualPaused.value = false // 允许建立使用新档位的实时流。
    startStream() // 统一断旧流、清画布和加载新画面。
    return // 不再执行冻结分支。
  } // 结束继续播放分支。
  if (!hasFrame.value) return // 首帧尚未到达时不允许冻结空白画面。
  try { // 只有复制成功后才停止真实图片请求。
    const size = copyCurrentFrame(frozenCanvasRef.value) // 在取消图片前同步拷贝用户看到的当前帧。
    frameSize.width = size.width; frameSize.height = size.height // 保持冻结前后缩放边界一致。
    frozenAvailable.value = true; manualPaused.value = true // 标记冻结帧有效且由用户主动暂停。
    stopStream() // 真正终止视频请求及自动重试，保留当前画布。
    stopGestures() // 清理进行中的触点以免冻结后继续收到旧拖动。
    loadStatus() // 可见冻结页面继续显示全局观看与发送统计。
  } catch (error) { // 复制失败时继续显示实时画面。
    clearFrozenFrame() // 不保留不完整的截图缓冲。
    message.error(error?.message || '冻结画面失败') // 向用户说明无法冻结的原因。
  } // 结束冻结处理。
} // 结束手动播放切换。

const changeProfile = () => { // 记忆档位并且只为正在播放的页面换流。
  if (!profiles.some((profile) => profile.id === selectedProfile.value)) selectedProfile.value = 'balanced' // 防止无效选择进入请求地址。
  try { localStorage.setItem('abgiScreenProfile', selectedProfile.value) } catch { /* 存储受限时保留本次选择即可。 */ } // 不因浏览器存储限制中断观看。
  if (pageActive.value && !manualPaused.value) startStream() // 冻结时只预选档位，继续之后再应用。
} // 结束观看档位切换。

const clearDownloads = () => { // 离开页面时取消未完成的下载回调和临时资源。
  saveGeneration += 1; savingFrame.value = false // 旧的异步图片编码不得在后台触发下载。
  downloadUrls.forEach((timer, url) => { clearTimeout(timer); URL.revokeObjectURL(url) }) // 释放每个已创建的下载地址。
  downloadUrls.clear() // 清空已释放地址索引。
  pendingSnapshots.forEach((canvas) => { canvas.width = 0; canvas.height = 0 }) // 释放待编码画布持有的完整像素数据。
  pendingSnapshots.clear() // 不保留退出后的画布引用。
} // 结束截图资源清理。

const saveFrame = async () => { // 将点击时的完整帧保存为带时间戳的本地图片。
  if (!pageActive.value || componentDisposed || !hasFrame.value || savingFrame.value) return // 拒绝后台、空白或重复保存。
  const generation = saveGeneration // 捕获本次保存属于哪个可见会话。
  const canvas = document.createElement('canvas') // 独立副本避免后续实时帧或冻结操作改变保存内容。
  pendingSnapshots.add(canvas); savingFrame.value = true // 将异步编码缓冲纳入生命周期管理。
  const date = new Date() // 文件名使用用户点击保存时的本地时间。
  const pad = (value) => String(value).padStart(2, '0') // 统一年月日及时间的文件名格式。
  const filename = `ABGI屏幕-${date.getFullYear()}${pad(date.getMonth() + 1)}${pad(date.getDate())}-${pad(date.getHours())}${pad(date.getMinutes())}${pad(date.getSeconds())}.png` // 生成可区分的截图文件名。
  try { // 保存失败时通过页面消息反馈。
    copyCurrentFrame(canvas) // 必须先同步捕获，再进入异步编码。
    const blob = await new Promise((resolve) => canvas.toBlob(resolve, 'image/png')) // 使用无损格式导出整张画面。
    if (generation !== saveGeneration || componentDisposed || !pageActive.value) return // 离开页面后的结果不再创建地址或下载。
    if (!blob) throw new Error('图片编码失败') // 编码没有返回数据时不触发空文件下载。
    const url = URL.createObjectURL(blob) // 为浏览器下载创建短期有效地址。
    const timer = setTimeout(() => { URL.revokeObjectURL(url); downloadUrls.delete(url) }, 1000) // 给浏览器开始下载留出时间后释放地址。
    downloadUrls.set(url, timer) // 退出时可立即清理未到期地址。
    const link = document.createElement('a') // 使用原生下载行为保存到用户设备。
    link.href = url; link.download = filename // 设置图片数据地址和带时间戳的文件名。
    document.body.appendChild(link) // 加入文档以兼容移动浏览器的下载触发。
    try { link.click() } finally { link.remove() } // 触发保存并立即移除临时元素。
  } catch (error) { // 只在仍属于当前会话时报告保存失败。
    if (generation === saveGeneration && !componentDisposed) message.error(error?.message || '保存画面失败') // 避免退出后弹出过期提示。
  } finally { // 编码成功或失败都释放临时像素副本。
    canvas.width = 0; canvas.height = 0; pendingSnapshots.delete(canvas) // 不将每次保存的图像留在内存。
    if (generation === saveGeneration) savingFrame.value = false // 旧回调不得清除新保存任务的进行状态。
  } // 结束当前帧保存。
} // 结束截图下载。

const normalizeShortcutList = (list) => {
  if (!Array.isArray(list)) return []
  return list
    .map((item) => ({
      id: item.id ?? item.ID,
      name: String(item.name || '').trim(),
      key: String(item.key || item.KeyValue || '').trim()
    }))
    .filter((item) => item.id && item.name && item.key)
}

const loadUserShortcuts = async () => {
  shortcutLoading.value = true
  try {
    const res = await apiMethods.getUserHotKeyShortcuts()
    const list = normalizeShortcutList(res?.data || [])
    userShortcuts.value = list
    if (!list.some((item) => String(item.id) === String(selectedShortcutId.value))) {
      selectedShortcutId.value = list[0] ? String(list[0].id) : ''
    }
  } catch (error) {
    message.error('自定义快捷键加载失败')
  } finally {
    shortcutLoading.value = false
  }
}

const saveShortcut = async () => {
  const name = shortcutForm.name.trim()
  const key = shortcutForm.key.trim()
  if (!name || !key) {
    message.warning('请填写快捷键名称和按键')
    return
  }
  shortcutSaving.value = true
  try {
    const res = await apiMethods.saveUserHotKeyShortcut({ name, key })
    const savedId = res?.data?.id || res?.data?.ID
    shortcutForm.name = ''
    shortcutForm.key = ''
    await loadUserShortcuts()
    if (savedId) selectedShortcutId.value = String(savedId)
    message.success('快捷键已保存')
  } catch (error) {
    message.error(error?.error || error?.message || '快捷键保存失败')
  } finally {
    shortcutSaving.value = false
  }
}

const pressShortcut = async (shortcut) => {
  const key = String(shortcut?.key || '').trim()
  if (!key) return
  shortcutPressing.value = true
  try {
    await apiMethods.pressHotKey(key)
    message.success(`已按下：${shortcut.name || key}`)
  } catch (error) {
    message.error(`按键失败：${shortcut.name || key}`)
  } finally {
    shortcutPressing.value = false
  }
}

const deleteShortcut = async (shortcut) => {
  const id = shortcut?.id
  if (!id) return
  shortcutDeletingId.value = id
  try {
    await apiMethods.deleteUserHotKeyShortcut(id)
    if (String(selectedShortcutId.value) === String(id)) {
      selectedShortcutId.value = ''
    }
    await loadUserShortcuts()
    message.success('快捷键已删除')
  } catch (error) {
    message.error(error?.error || error?.message || '快捷键删除失败')
  } finally {
    shortcutDeletingId.value = null
  }
}

const clampKeyboardPosition = (x, y) => {
  const viewer = viewerRef.value
  if (!viewer) return { x, y }
  const rect = viewer.getBoundingClientRect()
  const width = keyboardOpen.value ? 336 : 48
  const height = keyboardOpen.value ? 410 : 48
  return {
    x: Math.min(Math.max(8, x), Math.max(8, rect.width - width - 8)),
    y: Math.min(Math.max(8, y), Math.max(8, rect.height - height - 8))
  }
}

const moveKeyboardTo = (x, y) => {
  const next = clampKeyboardPosition(x, y)
  keyboardPosition.x = next.x
  keyboardPosition.y = next.y
}

const handleKeyboardDragMove = (event) => {
  if (!dragState) return
  const dx = event.clientX - dragState.startClientX
  const dy = event.clientY - dragState.startClientY
  if (Math.abs(dx) > 3 || Math.abs(dy) > 3) {
    keyboardMoved.value = true
  }
  moveKeyboardTo(dragState.startX + dx, dragState.startY + dy)
}

const stopKeyboardDrag = () => {
  keyboardDragging.value = false
  dragState = null
  window.removeEventListener('pointermove', handleKeyboardDragMove)
  window.removeEventListener('pointerup', stopKeyboardDrag)
}

const startKeyboardDrag = (event) => {
  if (event.button !== undefined && event.button !== 0) return
  if (event.target?.closest?.('button, input, select') && keyboardOpen.value) return
  event.preventDefault()
  keyboardDragging.value = true
  keyboardMoved.value = false
  dragState = {
    startClientX: event.clientX,
    startClientY: event.clientY,
    startX: keyboardPosition.x,
    startY: keyboardPosition.y
  }
  window.addEventListener('pointermove', handleKeyboardDragMove)
  window.addEventListener('pointerup', stopKeyboardDrag)
}

const toggleKeyboardPanel = () => {
  if (keyboardMoved.value) {
    keyboardMoved.value = false
    return
  }
  keyboardOpen.value = true
  moveKeyboardTo(keyboardPosition.x, keyboardPosition.y)
}

const getFullscreenElement = () => document.fullscreenElement || document.webkitFullscreenElement || null

const syncFullscreenState = () => {
  nativeFullscreen.value = getFullscreenElement() === viewerRef.value
}

const setFallbackFullscreen = (active) => {
  fallbackFullscreen.value = active
  document.documentElement.classList.toggle('screen-fullscreen-open', active)
}

const requestNativeFullscreen = async (el) => {
  const request = el.requestFullscreen || el.webkitRequestFullscreen
  if (!request) return false
  try {
    await request.call(el)
    syncFullscreenState()
    return Boolean(getFullscreenElement())
  } catch (error) {
    return false
  }
}

const exitNativeFullscreen = async () => {
  const exit = document.exitFullscreen || document.webkitExitFullscreen
  if (!exit) return
  await exit.call(document)
}

const toggleFullscreen = async () => {
  const el = viewerRef.value
  if (!el) return

  try {
    if (fallbackFullscreen.value) {
      setFallbackFullscreen(false)
      return
    }

    if (getFullscreenElement()) {
      await exitNativeFullscreen()
      return
    }

    const enteredNativeFullscreen = await requestNativeFullscreen(el)
    if (!enteredNativeFullscreen) {
      setFallbackFullscreen(true)
    }
  } catch (error) {
    setFallbackFullscreen(false)
    message.warning('全屏切换失败，请检查浏览器权限')
  }
}

const stopScreenSession = () => { // 路由退出和浏览器页面隐藏共用完整清理流程。
  pageActive.value = false // 先禁止启动连接及处理迟到的异步回调。
  clearInterval(statusTimer) // 停止后台状态轮询。
  statusTimer = null // 重复清理时不保留旧轮询引用。
  clearInterval(healthTimer); healthTimer = null // 后台不再运行停更提示时钟。
  stopStream() // 直接取消真实图片请求，同时清除重连和画面状态。
  stopKeyboardDrag() // 页面离开时移除拖动监听器。
  stopGestures(); clearDownloads() // 后台释放触点、待处理截图和下载地址。
  resetNetworkSpeed(); statusReceivedAt.value = 0 // 前台恢复后重新采样全局速度。
} // 结束页面会话清理。

const resumeScreenSession = () => { // 首次挂载和历史缓存恢复使用同一启动流程。
  if (componentDisposed || pageActive.value || !pagePresented || document.visibilityState === 'hidden') return // 可见性和历史缓存事件共同决定是否恢复唯一会话。
  pageActive.value = true; clockNow.value = Date.now() // 允许当前可见页面发送状态和图片请求。
  if (manualPaused.value) loadStatus(); else startStream() // 手动冻结仅恢复查询，用户此前播放才自动重新连接。
  statusTimer = setInterval(loadStatus, 3000) // 每个激活会话仅启动一个状态轮询。
  healthTimer = setInterval(() => { clockNow.value = Date.now() }, 1000) // 本地推进帧龄，不增加网络轮询。
  syncFullscreenState() // 历史缓存恢复时重新读取浏览器全屏状态。
  updateViewport() // 页面恢复时按当前容器尺寸重新约束缩放范围。
} // 结束页面会话恢复。

const handlePageShow = (event) => { // 浏览器从历史缓存恢复时组件不会重新挂载。
  pagePresented = true // 文档重新进入浏览器当前页面。
  resumeScreenSession() // 普通显示与历史缓存恢复都通过相同条件去重。
} // 结束浏览器页面恢复处理。

const handlePageHide = () => { // 浏览器离开文档时先记录文档不可显示。
  pagePresented = false; stopScreenSession() // 避免可见性事件乱序提前重启连接。
  setFallbackFullscreen(false) // 离开文档时恢复页面滚动样式。
} // 结束浏览器页面离开处理。

const handleVisibilityChange = () => { // 锁屏和切换浏览器标签也暂停网络资源。
  if (document.visibilityState === 'hidden') stopScreenSession(); else resumeScreenSession() // 自动恢复不能改变手动冻结意图。
} // 结束页面可见性处理。

onMounted(() => { // 挂载页面时注册浏览器生命周期并启动唯一连接会话。
  document.addEventListener('fullscreenchange', syncFullscreenState) // 保留标准全屏状态同步。
  document.addEventListener('webkitfullscreenchange', syncFullscreenState) // 保留移动端兼容的全屏事件。
  document.addEventListener('visibilitychange', handleVisibilityChange) // 手机锁屏和切换应用时停止后台工作。
  window.addEventListener('pagehide', handlePageHide) // 浏览器返回或离开文档时主动断流。
  window.addEventListener('pageshow', handlePageShow) // 支持浏览器前进返回缓存中的页面恢复。
  resumeScreenSession() // 首次进入时读取状态并建立连接。
  loadUserShortcuts() // 保留原有快捷键加载行为。
}) // 结束页面挂载处理。

onBeforeUnmount(() => { // Vue 路由切换时在图片节点移除之前取消请求。
  componentDisposed = true // 永久阻止本组件实例的异步任务重启连接。
  stopScreenSession() // 同步完成图片、轮询和重连的清理。
  clearFrozenFrame(); setFallbackFullscreen(false) // 销毁后释放冻结像素并恢复全局滚动样式。
  document.removeEventListener('fullscreenchange', syncFullscreenState) // 移除标准全屏监听器。
  document.removeEventListener('webkitfullscreenchange', syncFullscreenState) // 移除移动端全屏监听器。
  document.removeEventListener('visibilitychange', handleVisibilityChange) // 移除锁屏与标签切换监听器。
  window.removeEventListener('pagehide', handlePageHide) // 防止销毁后再次收到页面隐藏事件。
  window.removeEventListener('pageshow', handlePageShow) // 防止销毁后历史恢复事件重新启动会话。
}) // 结束组件销毁处理。
</script>

<style scoped>
.screen-page {
  min-height: 100vh;
  display: grid;
  grid-template-rows: auto 1fr;
  background: #101114;
  color: #f5f7fb;
}

.screen-header {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto; /* 标题允许收缩，避免长状态文字撑大顶部布局。 */
  align-items: center;
  gap: 18px;
  padding: 18px 24px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);
  background: #181a1f;
}

.title-block { /* 允许标题在工具栏旁按可用空间换行。 */
  min-width: 0; /* 解除网格子项默认的最小内容宽度。 */
  overflow-wrap: anywhere; /* 长错误消息也不会撑出手机屏幕。 */
} /* 结束标题宽度约束。 */

.title-block h1 {
  margin: 0;
  font-size: 22px;
  line-height: 1.2;
  font-weight: 700;
}

.title-block p {
  margin: 4px 0 0;
  color: #aab1c0;
  font-size: 13px;
}

.back-button,
.toolbar button {
  height: 36px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  border-radius: 6px;
  padding: 0 14px;
  color: #f5f7fb;
  background: #252932;
  cursor: pointer;
}

.back-button:hover,
.toolbar button:hover {
  background: #303746;
}

.toolbar {
  display: flex;
  min-width: 0; /* 工具栏宽度始终受顶部网格约束。 */
  flex-wrap: wrap; /* 增加操作后允许工具栏自动换行。 */
  gap: 10px;
}

.toolbar button {
  display: inline-flex;
  white-space: nowrap; /* 保持按钮文字完整，避免固定高度内折成多行。 */
  align-items: center;
  justify-content: center;
  gap: 6px;
}

.screen-main {
  display: grid;
  grid-template-rows: minmax(0, 1fr) auto;
  gap: 16px;
  padding: 18px;
  min-height: 0;
}

.viewer {
  position: relative;
  height: clamp(300px, calc(100dvh - 250px), 900px); /* 为绝对定位的画面层提供稳定且适合手机的显示高度。 */
  min-height: 360px;
  border: 1px solid rgba(255, 255, 255, 0.1);
  border-radius: 8px;
  overflow: hidden;
  background: #050607;
  display: flex;
  align-items: center;
  justify-content: center;
}

.viewer:fullscreen,
.viewer:-webkit-full-screen,
.viewer.is-fullscreen-fallback {
  border: 0;
  border-radius: 0;
}

.viewer.is-fullscreen-fallback {
  position: fixed;
  inset: 0;
  z-index: 9999;
  width: 100vw;
  height: 100vh;
  height: 100dvh;
  min-height: 0;
}

.stream {
  width: 100%;
  height: 100%;
  max-height: none; /* 画面始终适应视口，不再被页面级高度上限重复裁切。 */
  object-fit: contain;
  display: block;
}

.stream-viewport { /* 将画面手势与键盘、按钮分离为兄弟区域。 */
  position: absolute; /* 占满观看容器但不决定容器尺寸。 */
  inset: 0; /* 对齐容器的四条边。 */
  overflow: hidden; /* 放大后只显示容器内的图像部分。 */
  touch-action: none; /* 交由双指缩放逻辑处理画面区域的触摸手势。 */
  user-select: none; /* 拖动时不选择周围文字。 */
} /* 结束画面手势区域样式。 */

.stream-layer { /* 实时图片和冻结画布使用同一居中变换层。 */
  position: absolute; /* 使变换中心与视口中心重合。 */
  inset: 0; /* 保持原始层大小等于视口。 */
  transform-origin: center center; /* 配合手势中的中心坐标计算。 */
} /* 结束共享画面层样式。 */

.stream-layer .stream { /* 防止两个画面节点改变层的布局。 */
  position: absolute; /* 冻结切换时占用同一显示区域。 */
  inset: 0; /* 图片和画布均从共同原点定位。 */
  pointer-events: none; /* 将触摸和滚轮事件统一交给视口。 */
} /* 结束图像节点定位。 */

.viewer:fullscreen, .viewer:-webkit-full-screen { /* 原生全屏采用屏幕完整高度。 */
  width: 100%; /* 铺满全屏宽度。 */
  height: 100%; /* 覆盖普通页面的固定观看高度。 */
} /* 结束原生全屏尺寸。 */

.toolbar select, .viewer-actions button { /* 为新控件使用现有深色视觉样式。 */
  min-height: 36px; /* 与已有工具栏保持一致。 */
  border: 1px solid rgba(255, 255, 255, 0.14); /* 提供清晰的控件边界。 */
  border-radius: 6px; /* 沿用页面圆角大小。 */
  padding: 0 12px; /* 保留文字两侧触摸空间。 */
  color: #f5f7fb; /* 保持深色背景下的文字对比度。 */
  background: #252932; /* 与已有按钮统一底色。 */
  cursor: pointer; /* 提示控件可操作。 */
} /* 结束新控件基础样式。 */

.toolbar button:disabled, .viewer-actions button:disabled { /* 显示无画面或冻结期间的不可用操作。 */
  opacity: 0.45; /* 减弱不可用按钮的视觉权重。 */
  cursor: not-allowed; /* 说明当前状态不允许操作。 */
} /* 结束禁用样式。 */

.viewer-actions { /* 全屏期间仍能控制画面冻结和保存。 */
  position: absolute; /* 让操作栏固定在观看区域内。 */
  right: max(12px, env(safe-area-inset-right)); /* 避开手机安全区域。 */
  bottom: max(12px, env(safe-area-inset-bottom)); /* 保留底部系统手势空间。 */
  display: flex; /* 水平排列紧凑操作按钮。 */
  flex-wrap: wrap; /* 窄屏时允许按钮换行。 */
  gap: 8px; /* 防止相邻按钮误触。 */
  z-index: 8; /* 位于画面上方且独立于图像缩放。 */
} /* 结束全屏操作栏。 */

.viewer-notice { /* 展示冻结、采集停更或状态接口故障。 */
  position: absolute; /* 不改变画面布局及缩放中心。 */
  left: 12px; /* 对齐画面左下角。 */
  bottom: 64px; /* 避开全屏底部操作栏。 */
  max-width: calc(100% - 24px); /* 防止提示文字溢出手机宽度。 */
  display: grid; /* 多种提示同时存在时分行显示。 */
  gap: 4px; /* 保留消息之间的可读间距。 */
  padding: 8px 12px; /* 使文字与背景边缘保持距离。 */
  border-radius: 6px; /* 与工具栏视觉一致。 */
  color: #ffe2a3; /* 提示与正常连接状态颜色区分。 */
  background: rgba(24, 26, 31, 0.9); /* 保证复杂桌面背景下仍然可读。 */
  font-size: 13px; /* 使用适合手机阅读的提示字号。 */
  pointer-events: none; /* 提示区域不阻挡画面手势。 */
  z-index: 6; /* 将提示展示在图像和加载遮罩上方。 */
} /* 结束画面提示样式。 */

.viewer:fullscreen .stream,
.viewer:-webkit-full-screen .stream,
.viewer.is-fullscreen-fallback .stream {
  max-height: none;
}

.fullscreen-exit {
  position: absolute;
  top: max(12px, env(safe-area-inset-top));
  right: max(12px, env(safe-area-inset-right));
  z-index: 8;
  width: 44px;
  height: 44px;
  display: grid;
  place-items: center;
  border: 1px solid rgba(255, 255, 255, 0.2);
  border-radius: 6px;
  color: #f5f7fb;
  background: rgba(24, 26, 31, 0.82);
  backdrop-filter: blur(10px);
  cursor: pointer;
}

.fullscreen-exit svg {
  font-size: 20px;
}

:global(html.screen-fullscreen-open),
:global(html.screen-fullscreen-open body) {
  overflow: hidden;
  overscroll-behavior: none;
}

.overlay {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 14px;
  color: #d7dce8;
  background: rgba(5, 6, 7, 0.72);
  pointer-events: none;
}

.spinner {
  width: 34px;
  height: 34px;
  border: 3px solid rgba(255, 255, 255, 0.18);
  border-top-color: #66d9a3;
  border-radius: 50%;
  animation: spin 0.9s linear infinite;
}

.status-strip {
  display: grid;
  grid-template-columns: repeat(6, minmax(110px, 1fr));
  gap: 10px;
}

.status-strip div {
  min-width: 0;
  border: 1px solid rgba(255, 255, 255, 0.1);
  border-radius: 8px;
  padding: 12px 14px;
  background: #181a1f;
}

.status-strip span {
  display: block;
  color: #9299aa;
  font-size: 12px;
}

.status-strip strong {
  display: block;
  margin-top: 4px;
  color: #66d9a3;
  font-size: 18px;
  overflow-wrap: anywhere;
}

.keyboard-fab,
.keyboard-remote {
  position: absolute;
  z-index: 5;
}

.keyboard-fab {
  width: 48px;
  height: 48px;
  display: grid;
  place-items: center;
  border: 1px solid rgba(255, 255, 255, 0.1);
  border-radius: 50%;
  color: #f5f7fb;
  background: rgba(37, 41, 50, 0.92);
  box-shadow: 0 12px 30px rgba(0, 0, 0, 0.32);
  backdrop-filter: blur(12px);
  cursor: grab;
}

.keyboard-fab svg {
  font-size: 22px;
}

.keyboard-fab:active {
  cursor: grabbing;
}

.keyboard-remote {
  width: min(336px, calc(100% - 16px));
  max-height: calc(100% - 16px);
  display: grid;
  gap: 10px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  border-radius: 8px;
  padding: 12px;
  color: #f5f7fb;
  background: rgba(24, 26, 31, 0.94);
  box-shadow: 0 18px 46px rgba(0, 0, 0, 0.38);
  backdrop-filter: blur(14px);
  overflow: auto;
}

.keyboard-remote-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  cursor: grab;
  user-select: none;
}

.keyboard-remote-head:active {
  cursor: grabbing;
}

.keyboard-remote-head span {
  display: block;
  color: #9299aa;
  font-size: 12px;
}

.keyboard-remote-head strong {
  display: block;
  margin-top: 4px;
  color: #f5f7fb;
  font-size: 15px;
}

.keyboard-remote-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.keyboard-select-row,
.keyboard-add-form {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 10px;
}

.keyboard-add-form {
  grid-template-columns: minmax(0, 0.7fr) minmax(0, 1fr) 38px;
}

.keyboard-remote button,
.keyboard-remote input,
.keyboard-remote select {
  height: 36px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  border-radius: 6px;
  color: #f5f7fb;
  background: #252932;
}

.keyboard-remote input,
.keyboard-remote select {
  min-width: 0;
  padding: 0 10px;
  outline: none;
}

.keyboard-remote input::placeholder {
  color: #7f8798;
}

.keyboard-remote input:focus,
.keyboard-remote select:focus {
  border-color: rgba(102, 217, 163, 0.6);
  box-shadow: 0 0 0 2px rgba(102, 217, 163, 0.12);
}

.keyboard-remote button {
  padding: 0 14px;
  cursor: pointer;
}

.keyboard-remote-actions button,
.keyboard-add-form button {
  display: grid;
  place-items: center;
  padding: 0;
}

.keyboard-remote button:hover:not(:disabled),
.keyboard-fab:hover {
  background: #303746;
}

.keyboard-remote button:disabled,
.keyboard-remote input:disabled,
.keyboard-remote select:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.keyboard-custom-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  max-height: 104px;
  overflow: auto;
  padding-right: 2px;
}

.keyboard-custom-item {
  min-width: 0;
  display: inline-flex;
  align-items: center;
  max-width: 100%;
  border: 1px solid rgba(255, 255, 255, 0.14);
  border-radius: 6px;
  overflow: hidden;
  background: #252932;
}

.keyboard-custom-press {
  height: 34px;
  min-width: 0;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  border: 0 !important;
  border-radius: 0 !important;
  background: transparent !important;
}

.keyboard-custom-delete {
  width: 34px;
  height: 34px !important;
  flex: 0 0 34px;
  border: 0 !important;
  border-left: 1px solid rgba(255, 255, 255, 0.1) !important;
  border-radius: 0 !important;
  padding: 0 !important;
  background: rgba(255, 255, 255, 0.03) !important;
  color: #f0a0a0 !important;
}

.keyboard-custom-delete:hover:not(:disabled) {
  background: rgba(255, 99, 99, 0.16) !important;
}

.keyboard-custom-list span {
  max-width: 180px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.keyboard-custom-list strong {
  color: #66d9a3;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, 'Liberation Mono', 'Courier New', monospace;
  font-size: 12px;
}

.keyboard-empty {
  border: 1px dashed rgba(255, 255, 255, 0.14);
  border-radius: 6px;
  padding: 14px;
  color: #9299aa;
  text-align: center;
  font-size: 13px;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 1100px) { /* 平板和手机横屏将工具栏单独放在一整行。 */
  .screen-header { /* 返回按钮和标题共同占据第一行。 */
    grid-template-columns: auto minmax(0, 1fr); /* 避免六个工具控件与标题争抢横向空间。 */
  } /* 结束中等屏幕顶部布局。 */
  .toolbar { /* 工具栏使用顶部容器的全部可用宽度。 */
    grid-column: 1 / -1; /* 不再挤在标题右侧的窄列中。 */
  } /* 结束工具栏跨列布局。 */
} /* 结束平板及横屏适配。 */

@media (max-width: 720px) {
  .screen-header {
    grid-template-columns: minmax(0, 1fr); /* 单列宽度不能被控件的内容最小宽度撑开。 */
    gap: 12px;
    padding: 14px;
  }

  .toolbar {
    display: grid; /* 固定列数，避免按钮被弹性布局压成过窄的小块。 */
    grid-template-columns: repeat(3, minmax(0, 1fr)); /* 较宽手机按三列两行排列六个控件。 */
    width: 100%;
    gap: 8px; /* 在有限宽度下为文字保留更多空间。 */
  }

  .toolbar button, .toolbar select, .back-button { /* 所有顶部控件使用相同的尺寸计算规则。 */
    box-sizing: border-box; /* 将内边距和边框包含在分配的列宽内。 */
    min-width: 0; /* 允许控件适应所在网格列。 */
    width: 100%; /* 填满所在列而不额外扩张。 */
    height: auto; /* 不再用固定高度裁切文字。 */
    min-height: 40px; /* 保留适合手机点击的最小高度。 */
    padding: 8px 10px; /* 保证文字与按钮边框之间有足够间距。 */
    font-size: 14px; /* 统一原生选择框和按钮的文字尺寸。 */
    line-height: 20px; /* 让文字在不同手机字体下仍完整位于边框内。 */
    white-space: nowrap; /* 保存画面和退出全屏等文字保持单行。 */
  } /* 结束手机顶部控件尺寸规则。 */

  .screen-main {
    padding: 12px;
  }

  .viewer {
    min-height: 260px;
  }

  .status-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .keyboard-remote {
    width: min(312px, calc(100% - 16px));
  }

}

@media (max-width: 420px) { /* 小屏手机给每个控件分配更宽的列。 */
  .toolbar { /* 六个控件分成两列三行，避免文字和图标拥挤。 */
    grid-template-columns: repeat(2, minmax(0, 1fr)); /* 覆盖较宽手机的三列布局。 */
  } /* 结束小屏工具栏布局。 */
} /* 结束小屏手机适配。 */
</style>

<style>
/* 实时屏幕页采用深色渐变，玻璃效果仅作用于工具和状态面板。 */
html[data-theme="dark"] .screen-page {
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 15% 0%, rgba(10, 132, 255, 0.08), transparent 60%), var(--abgi-bg);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-solid: #1c1c1e;
  --abgi-surface-2: rgba(44, 44, 46, 0.78);
  --abgi-field: var(--abgi-surface-2);
  --abgi-surface-hover: rgba(10, 132, 255, 0.14);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-field-border: var(--abgi-border);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-text-muted: #6e6e73;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #409cff;
  --abgi-danger: #ff6961;
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .screen-page {
  color: var(--abgi-text);
  background: var(--abgi-bg-gradient);
}
html[data-theme="dark"] .screen-page .viewer {
  color: var(--abgi-text);
  background: var(--abgi-field);
}
html[data-theme="dark"] .screen-page :is(.screen-header, .status-strip div) {
  color: var(--abgi-text);
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .screen-page :is(.back-button, .toolbar button, .viewer-actions button, .keyboard-fab, .keyboard-remote button, .keyboard-custom-item) {
  color: var(--abgi-text);
  background: var(--abgi-surface-2);
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"] .screen-page :is(.back-button:hover, .toolbar button:hover, .keyboard-remote button:hover:not(:disabled), .keyboard-fab:hover) {
  color: var(--abgi-accent-text);
  background: var(--abgi-surface-hover);
  border-color: var(--abgi-accent);
}
html[data-theme="dark"] .screen-page .keyboard-remote input::placeholder,
html[data-theme="dark"] .screen-page :is(.title-block p, .status-strip span, .keyboard-remote-head span, .keyboard-empty) {
  color: var(--abgi-text-secondary);
}
html[data-theme="dark"] .screen-page :is(.title-block h1, .keyboard-remote-head strong, .keyboard-custom-list strong, .status-strip strong) {
  color: var(--abgi-text);
}
html[data-theme="dark"] .screen-page :is(.viewer, .keyboard-empty, .keyboard-custom-item) {
  border-color: var(--abgi-border);
}
html[data-theme="dark"] .screen-page .overlay {
  color: var(--abgi-text);
  background: var(--abgi-surface-solid);
}
html[data-theme="dark"] .screen-page .spinner {
  border-color: var(--abgi-border);
  border-top-color: var(--abgi-accent-text);
}
/* 覆盖原有重要声明的快捷键删除按钮，仍以浅红文字提示删除操作。 */
html[data-theme="dark"] .screen-page .keyboard-custom-delete {
  color: var(--abgi-danger) !important;
  background: var(--abgi-surface-2) !important;
  border-left-color: var(--abgi-field-border) !important;
}
html[data-theme="dark"] .screen-page .keyboard-custom-delete:hover:not(:disabled) {
  background: var(--abgi-surface-hover) !important;
}
/* 浮动键盘使用实色底，输入控件与下拉选项使用独立字段底色。 */
html[data-theme="dark"] .screen-page :is(.keyboard-remote, .fullscreen-exit, .viewer-notice) {
  color: var(--abgi-text);
  background: var(--abgi-surface-solid);
  border-color: var(--abgi-border);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .screen-page :is(.toolbar select, .keyboard-remote input, .keyboard-remote select) {
  color: var(--abgi-text);
  background: var(--abgi-field);
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"] .screen-page select option {
  color: var(--abgi-text);
  background: var(--abgi-surface-solid);
}
html[data-theme="dark"] .screen-page :is(input, select, button):focus-visible {
  outline-color: var(--abgi-accent);
  border-color: var(--abgi-accent);
}
html[data-theme="dark"] .screen-page .keyboard-remote input::placeholder {
  color: var(--abgi-text-muted);
}
</style>
