<template>
  <div class="credential-capture">
    <!-- 国服优先扫码，手动输入作为备用方式；手机同样保留扫码入口。 -->
    <a-radio-group v-if="!international" :value="captureMode" :disabled="submitting" class="capture-mode" @change="changeMode($event.target.value)">
      <a-radio-button value="qr"><QrcodeOutlined /> 扫码登录</a-radio-button>
      <a-radio-button value="manual">手动输入</a-radio-button>
    </a-radio-group>

    <section v-if="captureMode === 'qr' && !international" class="scan-panel" aria-label="米游社扫码登录">
      <div class="qr-preview" :class="{ inactive: ['expired', 'cancelled', 'error', 'save-error', 'saved'].includes(scanStatus) }">
        <a-spin v-if="qrLoading" />
        <img v-else-if="qrData.url" :src="qrData.url" alt="使用米游社 APP 扫描此二维码" />
        <QrcodeOutlined v-else class="qr-placeholder" />
      </div>
      <!-- 常规扫码过程只展示当前状态，不要求用户理解轮询或保存票据。 -->
      <div class="scan-status" aria-live="polite">
        <a-spin v-if="submitting" size="small" />
        <strong>{{ scanStatusText }}</strong>
      </div>
      <p class="scan-hint">使用米游社 APP 扫码并确认，账户会自动保存并读取角色。</p>
      <div class="capture-actions">
        <a-button v-if="scanResult && scanStatus === 'save-error'" type="primary" :loading="submitting" @click="submitCredentials(scanResult)">重试保存</a-button>
        <a-button :disabled="submitting" :loading="qrLoading" @click="startScan">{{ qrData.url ? '重新扫码' : '重新获取二维码' }}</a-button>
      </div>
    </section>

    <!-- 国际服只接收 HoYoLAB Cookie；手动输入保留原有仅 CK 能力。 -->
    <section v-else class="manual-panel" aria-label="手动输入登录信息">
      <a-alert type="info" show-icon message="登录信息仅提交给当前 ABGI 服务" :description="credentialHint" />
      <div class="manual-grid" :class="{ 'cookie-only': international }">
        <label>
          <span>{{ international ? 'HoYoLAB Cookie' : 'CK' }}</span>
          <a-textarea
            v-model:value="manualCookie"
            :disabled="submitting"
            :auto-size="{ minRows: 3, maxRows: 6 }"
            autocomplete="off"
            :spellcheck="false"
            :placeholder="international ? '粘贴完整 Cookie 值或 Cookie: 请求头' : 'ltoken=...;ltuid=...;cookie_token=...;account_id=...'"
          />
        </label>
        <label v-if="!international">
          <span>SK{{ props.allowCookieOnly ? '（可选）' : '' }}</span>
          <a-textarea
            v-model:value="manualSToken"
            :disabled="submitting"
            :auto-size="{ minRows: 3, maxRows: 6 }"
            autocomplete="off"
            :spellcheck="false"
            placeholder="stuid=...;stoken=v2_...;mid=..."
          />
        </label>
      </div>
      <a-button type="primary" :loading="submitting" :disabled="!canSubmitManual" @click="submitManual"><SaveOutlined />{{ submitLabel }}</a-button>
    </section>

    <!-- 失败原因留在当前窗口；诊断细节折叠，避免正常流程充满技术日志。 -->
    <a-alert v-if="errorMessage" type="warning" show-icon :message="errorMessage" class="capture-error" />
    <details v-if="logs.length" class="capture-diagnostics">
      <summary>查看诊断信息</summary>
      <div class="capture-log"><div v-for="(line, index) in logs" :key="index">{{ line }}</div></div>
    </details>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { QrcodeOutlined, SaveOutlined } from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'

// 保存协议保持不变，父页面通过保存状态锁定平台和弹窗操作。
const props = defineProps({
  saveCredentials: { type: Function, required: true },
  submitLabel: { type: String, default: '保存登录信息' },
  international: { type: Boolean, default: false },
  allowCookieOnly: { type: Boolean, default: false },
  temporaryQr: { type: Boolean, default: false }
})
const emit = defineEmits(['busy-change'])
const captureMode = ref(props.international ? 'manual' : 'qr')
const qrLoading = ref(false)
const polling = ref(false)
const submitting = ref(false)
const qrData = ref({ ticket: '', device: '', appId: 0, url: '' })
const scanResult = ref(null)
const scanStatus = ref('loading')
const errorMessage = ref('')
const logs = ref([])
const manualCookie = ref('')
const manualSToken = ref('')
let timer = null
let session = 0
let disposed = false

// 展示配置能力与当前扫码状态，不把凭据格式正确当成联网登录成功。
const credentialHint = computed(() => props.international
  ? '粘贴已登录 HoYoLAB 的 Cookie，保存后会自动读取原神角色。'
  : props.allowCookieOnly
    ? '可只保存 CK 用于角色和摩拉功能；参与米游社签到还需同一账户的 SK。'
    : '请填写来自同一米游社账户的 CK 和 SK。')
const canSubmitManual = computed(() => Boolean(manualCookie.value.trim() && (props.international || props.allowCookieOnly || manualSToken.value.trim())))
const scanStatusText = computed(() => ({
  loading: '正在生成二维码', waiting: '等待扫码', scanned: '已扫码，请在手机上确认',
  saving: '正在保存账户', saved: '账户已保存', expired: '二维码已过期',
  cancelled: '已取消登录', error: '暂时无法完成扫码', 'save-error': '账户尚未确认保存'
}[scanStatus.value] || '等待扫码'))
const errorText = (error, fallback) => error?.message || error?.error || error?.msg || fallback
const appendLog = (text) => {
  if (disposed) return
  logs.value.unshift(`${new Date().toLocaleTimeString()} ${text}`)
  logs.value = logs.value.slice(0, 30)
}

// 关闭、切换方式和重新扫码都会使旧请求失效，迟到结果不得自动保存。
const stopPolling = () => {
  polling.value = false
  session += 1
  if (timer) clearTimeout(timer)
  timer = null
  qrLoading.value = false
}
const isCurrent = currentSession => !disposed && currentSession === session

// 保持原有查询间隔；扫码成功先结束轮询，再用一次性票据保存一次。
const poll = (data, currentSession) => {
  polling.value = true
  const next = () => {
    if (!polling.value || !isCurrent(currentSession)) return
    timer = setTimeout(check, 5000)
  }
  const check = async () => {
    if (!polling.value || !isCurrent(currentSession)) return
    timer = null
    try {
      const response = await apiMethods.checkMysQrcode({
        ticket: data.ticket, device: data.device, app_id: data.appId,
        ...(props.temporaryQr ? { temporary: 1 } : {})
      })
      if (!polling.value || !isCurrent(currentSession)) return
      errorMessage.value = ''
      if (response?.status === 'success') {
        stopPolling()
        if (!response.loginTicket) {
          scanStatus.value = 'error'
          errorMessage.value = '扫码结果不完整，请重新扫码。'
          appendLog('服务端没有返回登录票据')
          return
        }
        scanResult.value = { loginTicket: response.loginTicket }
        appendLog('手机已确认，正在自动保存账户')
        await submitCredentials(scanResult.value)
        return
      }
      if (response?.status === 'failed') throw response
      if (response?.status === 'expired' || response?.status === 'cancelled') {
        stopPolling()
        scanStatus.value = response.status
        appendLog(response.status === 'cancelled' ? '手机已取消登录' : '二维码已过期')
        return
      }
      if (response?.status === 'scanned' && scanStatus.value !== 'scanned') {
        scanStatus.value = 'scanned'
        appendLog('已扫码，等待手机确认')
      }
      next()
    } catch (error) {
      if (!polling.value || !isCurrent(currentSession)) return
      if (error?.status === 'failed' && error.retryable !== true) {
        stopPolling()
        scanStatus.value = 'error'
        errorMessage.value = errorText(error, '扫码失败，请重新扫码。')
        appendLog('扫码失败；可在 ABGI 的 logs 目录按时间查找“米游社扫码诊断”')
        return
      }
      errorMessage.value = '暂时无法查询扫码状态，正在自动重试。'
      appendLog('查询扫码状态失败：' + errorText(error, '网络错误'))
      next()
    }
  }
  next()
}

// 每次生成二维码都建立新会话，保存期间不能丢弃正在提交的票据。
const startScan = async () => {
  if (disposed || submitting.value || props.international || captureMode.value !== 'qr') return
  stopPolling()
  const currentSession = session
  qrLoading.value = true
  scanStatus.value = 'loading'
  errorMessage.value = ''
  qrData.value = { ticket: '', device: '', appId: 0, url: '' }
  scanResult.value = null
  logs.value = []
  try {
    const response = await apiMethods.getMysQrcode(props.temporaryQr ? { temporary: 1 } : {})
    if (!isCurrent(currentSession)) return
    const nextData = {
      ticket: response?.ticket || '', device: response?.device || '',
      appId: response?.app_id ?? 0, url: response?.qr_image || ''
    }
    if (!nextData.ticket || !nextData.device || !nextData.url) throw new Error('二维码返回数据不完整')
    qrData.value = nextData
    scanStatus.value = 'waiting'
    appendLog('二维码已生成，等待扫码')
    poll(nextData, currentSession)
  } catch (error) {
    if (!isCurrent(currentSession)) return
    scanStatus.value = 'error'
    errorMessage.value = errorText(error, '二维码生成失败，请重试。')
    appendLog('二维码生成失败：' + errorMessage.value)
  } finally {
    if (isCurrent(currentSession)) qrLoading.value = false
  }
}

// 切换到手动输入立即停止后台扫码，切回时生成新的二维码。
const changeMode = mode => {
  if (disposed || submitting.value || props.international || mode === captureMode.value) return
  stopPolling()
  captureMode.value = mode
  scanResult.value = null
  errorMessage.value = ''
  if (mode === 'qr') startScan()
}

// 手动输入只在用户点击保存时提交，国际服保留完整 Cookie 请求头兼容。
const submitManual = () => {
  if (!canSubmitManual.value) return
  if (props.international) return submitCredentials(manualCookie.value)
  const cookie = manualCookie.value.trim()
  const stoken = manualSToken.value.trim()
  return submitCredentials(stoken ? `${cookie}\n${stoken}` : cookie)
}

// 同一会话最多一个保存请求；失败保留输入，成功提示统一由父页面负责。
const submitCredentials = async loginResult => {
  if (disposed || submitting.value || !loginResult) return
  stopPolling()
  const currentSession = session
  submitting.value = true
  errorMessage.value = ''
  if (captureMode.value === 'qr') scanStatus.value = 'saving'
  emit('busy-change', true)
  try {
    await props.saveCredentials(loginResult)
    if (!isCurrent(currentSession)) return
    manualCookie.value = ''
    manualSToken.value = ''
    scanResult.value = null
    scanStatus.value = 'saved'
    appendLog('账户已保存')
  } catch (error) {
    if (!isCurrent(currentSession)) return
    const text = errorText(error, '账户保存失败，请重试。')
    const ticketExpired = typeof loginResult === 'object' && /登录票据.*(失效|过期)/.test(text)
    const responseUncertain = error?.error_code === 'NETWORK_TIMEOUT' || error?.error_code === 'NETWORK_ERROR' || error?.statusCode === 0
    // 网络断开可能发生在服务端保存成功之后，先提醒核对，不能自动重复提交。
    errorMessage.value = ticketExpired || responseUncertain
      ? `${text} 请先关闭窗口并刷新账户列表，确认是否已保存；未保存时再重试或重新扫码。`
      : text
    if (ticketExpired) scanResult.value = null
    if (captureMode.value === 'qr') scanStatus.value = ticketExpired ? 'expired' : 'save-error'
    appendLog(ticketExpired ? '登录票据已失效，请核对账户列表' : '保存未完成，请查看上方提示后重试')
  } finally {
    if (isCurrent(currentSession)) {
      submitting.value = false
      emit('busy-change', false)
    }
  }
}

// 父页面仅在弹窗打开时挂载组件；卸载立即终止会话并释放保存状态。
onMounted(() => {
  if (!props.international) startScan()
})
onBeforeUnmount(() => {
  disposed = true
  stopPolling()
  if (submitting.value) emit('busy-change', false)
  manualCookie.value = ''
  manualSToken.value = ''
  scanResult.value = null
})
</script>

<style scoped>
/* 登录区域突出二维码与当前状态，备用方式和诊断信息降低视觉权重。 */
.credential-capture { display: grid; gap: 18px; min-width: 0; }
.capture-mode { justify-self: center; }
.scan-panel { display: grid; justify-items: center; gap: 14px; padding: 12px 0; }
.qr-preview { display: grid; place-items: center; width: 224px; height: 224px; max-width: 100%; border: 1px solid #ece5f3; border-radius: 18px; background: #fff; }
.qr-preview img { display: block; width: 208px; max-width: calc(100% - 16px); height: auto; }
.qr-preview.inactive img { opacity: .3; }
.qr-placeholder { font-size: 64px; color: #b5a9bf; }
.scan-status { display: flex; align-items: center; gap: 9px; font-size: 16px; color: #4e405c; text-align: center; }
.scan-hint { margin: 0; color: #807483; line-height: 1.7; text-align: center; }
.capture-actions { display: flex; gap: 10px; justify-content: center; flex-wrap: wrap; }
.capture-error { overflow-wrap: anywhere; }
.capture-diagnostics { min-width: 0; color: #807483; font-size: 12px; }
.capture-diagnostics summary { cursor: pointer; }
.capture-log { max-height: 150px; overflow: auto; margin-top: 10px; padding: 12px; border-radius: 12px; background: #f5f2f8; color: #706478; font: 12px/1.7 Consolas, monospace; overflow-wrap: anywhere; }
/* 手动输入在窄屏改为单列，国际服始终使用完整宽度。 */
.manual-panel { min-width: 0; }
.manual-grid { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 16px; margin: 18px 0; }
.manual-grid.cookie-only { grid-template-columns: minmax(0, 1fr); }
.manual-grid label { display: grid; gap: 8px; min-width: 0; color: #5d5362; font-weight: 600; }
@media (max-width: 768px) {
  .manual-grid { grid-template-columns: minmax(0, 1fr); }
  .scan-panel { padding: 4px 0; }
}
</style>

<style>

/* 望月暗黑主题：凭据说明采用蓝灰文字，日志与输入采用深蓝底色。 */
html[data-theme="dark"] .credential-capture {
  color: var(--abgi-text, #e3e9f6);
}
html[data-theme="dark"] .credential-capture .qr-preview {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important; background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
}
html[data-theme="dark"] .credential-capture .qr-placeholder,
html[data-theme="dark"] .credential-capture .scan-status,
html[data-theme="dark"] .credential-capture .scan-hint,
html[data-theme="dark"] .credential-capture .capture-diagnostics,
html[data-theme="dark"] .credential-capture .manual-grid label {
  color: var(--abgi-text-secondary, #93a2c3) !important;
}
html[data-theme="dark"] .credential-capture .capture-log {
  background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important; color: var(--abgi-text, #e3e9f6) !important;
}
/* 手工凭据输入采用深蓝字段底与冷蓝边线。 */
html[data-theme="dark"] .credential-capture :is(.ant-input, .ant-input-affix-wrapper) {
  background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important;
  border-color: var(--abgi-field-border, #3a4f7e) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}
</style>
