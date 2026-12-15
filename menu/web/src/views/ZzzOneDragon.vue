<!-- 绝区零一条龙独立控制台。 -->
<template> <!-- 声明绝区零控制台模板。 -->
  <main class="zzz-page"> <!-- 采用独立容器隔离页面样式。 -->
    <header class="zzz-header"> <!-- 展示页面导航和模块名称。 -->
      <div class="zzz-heading"> <!-- 将返回入口与页面标题保持在同一视觉层级。 -->
        <a-button class="zzz-back-button" @click="router.push('/')">← 返回首页</a-button> <!-- 提供返回首页入口。 -->
        <div class="zzz-title-block"> <!-- 集中展示页面名称和运行提示。 -->
          <span class="zzz-kicker">ZENLESS ZONE ZERO</span> <!-- 用英文标识对应游戏。 -->
          <div class="zzz-title-line"><h1>绝区零一条龙</h1><a-tag v-if="run" :color="statusColor">{{ statusLabel }}</a-tag></div> <!-- 标题旁直接展示最近一次运行状态。 -->
          <p>连接官方一条龙，安排账号、运行与日程。</p> <!-- 说明页面职责。 -->
        </div> <!-- 结束页面标题内容。 -->
      </div> <!-- 结束页面标题区域。 -->
      <div class="zzz-header-actions"> <!-- 展示监控状态和定时任务入口。 -->
        <span class="zzz-poll-hint"><i :class="['zzz-status-dot', { active: busy }]" aria-hidden="true"></i>{{ busy ? '正在监控运行' : '等待启动' }}</span> <!-- 让用户知道当前页面是否在跟踪运行。 -->
        <a-button @click="router.push('/TaskCron')">管理定时任务</a-button> <!-- 复用现有定时任务页面。 -->
      </div> <!-- 结束页面标题操作。 -->
    </header> <!-- 结束页面标题区。 -->
    <a-alert v-if="configurationError || pageError" type="error" show-icon :message="configurationError || pageError" class="zzz-alert" /> <!-- 持续展示初始化或轮询错误。 -->
    <a-alert v-if="status.storageError" type="error" show-icon :message="status.storageError" class="zzz-alert" /> <!-- 展示后端运行记录或配置持久化失败的明确原因。 -->
    <div class="zzz-grid"> <!-- 将安装设置与当前运行并列展示。 -->
      <section class="zzz-panel"> <!-- 展示官方安装检测和默认配置。 -->
        <div class="zzz-panel-heading"> <!-- 将配置标题和检测状态放在同一行。 -->
          <div><span class="zzz-eyebrow">SETUP</span><h2>连接一条龙</h2></div> <!-- 明确路径配置区域用途。 -->
          <a-tag :color="detectionMatches ? 'green' : 'default'">{{ detectionMatches ? '已检测' : '待检测' }}</a-tag> <!-- 让当前安装检测状态一眼可见。 -->
        </div> <!-- 结束配置标题。 -->
        <a-form layout="vertical"> <!-- 使用现有表单组件保持统一交互。 -->
          <a-form-item label="安装目录"><a-input v-model:value="config.installDir" :disabled="configLocked" placeholder="例如 D:\Games\ZenlessZoneZero-OneDragon" /></a-form-item> <!-- 输入官方程序所在的安装目录。 -->
          <a-form-item label="启动器"><a-select v-model:value="config.launcher" :options="launcherOptions" :disabled="configLocked" /></a-form-item> <!-- 同时支持两种官方启动器。 -->
          <div class="zzz-actions"><a-button :loading="detecting" :disabled="configLocked || !config.installDir.trim()" @click="detectInstallation">检测安装</a-button><a-button type="primary" :loading="saving" :disabled="configLocked || !detectionMatches" @click="saveConfiguration">保存配置</a-button></div> <!-- 只有检测通过的安装才能保存。 -->
          <a-alert v-if="detectionMatches" type="success" show-icon :message="`已检测到 ${instances.length} 个账号，可用启动器 ${detection.launchers.length} 个`" :description="`本次将使用 ${detection.launcher}`" class="zzz-inline-alert" /> <!-- 展示自动检测实际选择的启动器，不改写用户自动设置。 -->
          <p v-else class="zzz-help">填写或更改目录后，请先检测安装。游戏路径、账号登录与内部任务在官方程序中配置。</p> <!-- 说明安装检测和官方配置的分工。 -->
          <h3>默认运行选项</h3> <!-- 将保存的默认选项与本次选项分开。 -->
          <ZzzRunOptions :model-value="defaultOptions" :instances="instances" :disabled="configLocked" @update:model-value="updateDefaults" /> <!-- 保存供新运行和定时任务使用的默认值。 -->
          <div class="zzz-notify"><a-switch v-model:checked="config.notify" :disabled="configLocked" aria-label="运行结果通知" /><span>运行结果通知</span></div> <!-- 单独控制本模块的结果通知。 -->
          <p class="zzz-help">使用 ABGI 当前通知渠道；定时任务无法启动时也会通知。</p> <!-- 解释通知渠道和触发条件。 -->
        </a-form> <!-- 结束安装及默认配置表单。 -->
      </section> <!-- 结束配置面板。 -->
      <section class="zzz-panel"> <!-- 展示当前运行和本次启动选项。 -->
        <div class="zzz-panel-heading"> <!-- 将运行标题和终态标签放在同一行。 -->
          <div><span class="zzz-eyebrow">RUN STATUS</span><h2>当前运行</h2></div> <!-- 用语区分流程完成和任务成功。 -->
          <a-tag :color="statusColor">{{ statusLabel }}</a-tag> <!-- 展示当前运行阶段。 -->
        </div> <!-- 结束运行标题。 -->
        <div v-if="!run" class="zzz-empty-state" role="status"><span class="zzz-empty-icon" aria-hidden="true">▶</span><div><strong>还没有运行记录</strong><p>完成安装检测并保存配置后，就可以从这里启动一条龙。</p></div></div> <!-- 提供首次进入页面时的明确下一步。 -->
        <p v-if="run?.message" class="zzz-run-message" role="status">{{ run.message }}</p> <!-- 展示后端提供的结果与错误原因。 -->
        <dl v-if="run" class="zzz-run-meta"> <!-- 显示最近运行的基本信息。 -->
          <div><dt>启动来源</dt><dd>{{ run.source === 'manual' ? '手动启动' : run.source === 'bot' ? '机器人指令' : '定时任务' }}</dd></div> <!-- 区分手动、机器人和定时任务触发。 -->
          <div><dt>开始时间</dt><dd>{{ formatTime(run.startedAt) }}</dd></div> <!-- 显示运行开始时间。 -->
          <div><dt>结束时间</dt><dd>{{ formatTime(run.endedAt) }}</dd></div> <!-- 显示最终结束时间。 -->
          <div><dt>本轮账号</dt><dd>{{ run.options?.instanceIds?.length ? run.options.instanceIds.join('、') : '沿用官方配置' }}</dd></div> <!-- 展示实际提交的账号范围。 -->
        </dl> <!-- 结束运行元信息。 -->
        <a-alert v-if="run?.failedTasks?.length" type="warning" show-icon message="本轮存在失败项" :description="failedTaskText" class="zzz-inline-alert" /> <!-- 补充任务记录中发现的失败项。 -->
        <a-alert v-if="run?.status === 'completed'" type="info" show-icon message="一条龙流程已结束，请结合日志与失败项确认各项任务结果。" class="zzz-inline-alert" /> <!-- 避免将流程结束解释为全部日常成功。 -->
        <h3>本次运行选项</h3> <!-- 单独修改当前启动所需的选项。 -->
        <ZzzRunOptions v-model="runOptions" :instances="instances" :disabled="busy || actionPending || initialLoading" /> <!-- 轮询只更新运行状态，不覆盖本次选择。 -->
        <p v-if="unsaved" class="zzz-help">配置尚未保存。请先检测并保存后再启动。</p> <!-- 明确未保存配置禁止启动的原因。 -->
        <div class="zzz-actions zzz-run-actions"><a-button type="primary" :loading="starting" :disabled="!canStart" @click="startRun">启动一条龙</a-button><a-button danger :loading="stopping" :disabled="!busy || actionPending || run?.status === 'stopping'" @click="stopRun">停止本次运行</a-button></div> <!-- 只停止由后端受管的当前运行。 -->
      </section> <!-- 结束运行控制面板。 -->
    </div> <!-- 结束上方双栏布局。 -->
    <section class="zzz-panel zzz-log-panel"> <!-- 展示有界的增量运行日志。 -->
      <div class="zzz-section-heading"><div><div class="zzz-log-title"><h2>运行日志</h2><span class="zzz-log-count">{{ logs.length }} 条</span></div><span class="zzz-help">每 2 秒更新，最多保留最近 1,500 条。</span></div><a-checkbox v-model:checked="followLogs">跟随最新日志</a-checkbox></div> <!-- 允许用户停留在历史日志位置。 -->
      <div ref="logContainer" class="zzz-log-output" role="log" aria-label="一条龙运行日志" tabindex="0"> <!-- 使用纯文本渲染避免日志被解释为页面代码。 -->
        <p v-if="!logs.length" class="zzz-log-empty">{{ run ? '本次运行暂无日志' : '启动一条龙后，日志将在这里显示' }}</p> <!-- 提供无日志时的清晰状态。 -->
        <div v-for="entry in logs" :key="`${logRunId}-${entry.cursor}`" class="zzz-log-line"><span class="zzz-log-time">{{ formatTime(entry.time) }}</span><span class="zzz-log-source">{{ entry.source }}</span><span>{{ entry.text }}</span></div> <!-- 保留日志来源与内容顺序。 -->
      </div> <!-- 结束日志滚动区域。 -->
    </section> <!-- 结束日志面板。 -->
  </main> <!-- 结束绝区零控制台。 -->
</template> <!-- 结束绝区零控制台模板。 -->
<!-- 管理配置、启动动作和可取消的状态轮询。 -->
<script setup> // 声明组合式控制台逻辑。
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue' // 引入页面状态及生命周期工具。
import { useRouter } from 'vue-router' // 使用前端路由完成导航。
import { message } from 'ant-design-vue' // 复用项目的操作结果提示。
import ZzzRunOptions from '@/components/ZzzRunOptions.vue' // 复用账号与关闭游戏选项组件。
import { zzzDefaultOptions, zzzErrorMessage, zzzOneDragonApi, zzzOptionsError } from '@/utils/zzzOneDragonApi' // 复用绝区零接口与校验逻辑。
const router = useRouter() // 获取当前页面路由实例。
const config = reactive({ installDir: '', launcher: '', instanceIds: [], closeGame: false, notify: true }) // 默认自动选择启动器，关闭游戏为否且通知为开启。
const savedConfig = ref('') // 保存配置快照用于检测未保存修改。
const detection = ref(null) // 记录安装检测结果。
const detectedInput = ref('') // 保存检测时的路径和启动器组合。
const runOptions = ref(zzzDefaultOptions()) // 独立持有本次启动选项。
const status = ref({ configured: false, busy: false, run: null }) // 保存后端当前状态。
const initialLoading = ref(true) // 首次加载完成前禁止写入操作。
const detecting = ref(false) // 指示安装检测请求状态。
const saving = ref(false) // 指示保存配置请求状态。
const starting = ref(false) // 指示启动请求状态。
const stopping = ref(false) // 指示停止请求状态。
const pageError = ref('') // 保存需要持续展示的网络错误。
const configurationError = ref('') // 保存不会被状态轮询清除的配置读取错误。
const logs = ref([]) // 保存最多两千条可见日志。
const logRunId = ref('') // 将日志游标绑定到具体运行。
const logCursor = ref(0) // 记录已读取的最后一条日志游标。
const followLogs = ref(true) // 默认跟随最新日志。
const logContainer = ref(null) // 保存日志滚动容器。
const controller = new AbortController() // 统一取消离开页面后的未完成请求。
const requestOptions = { signal: controller.signal } // 为全部请求共享页面生命周期信号。
let alive = true // 拒绝页面卸载后的异步回写。
let pollTimer = null // 保存下一次轮询计时器。
let polling = false // 阻止多个状态日志轮询重叠。
let actionVersion = 0 // 避免旧轮询结果覆盖更新的手动操作。
const snapshot = () => JSON.stringify({ ...config, instanceIds: [...config.instanceIds] }) // 比较当前配置与后端已保存配置。
const installationKey = () => JSON.stringify([config.installDir.trim(), config.launcher]) // 对安装检测绑定路径和启动器。
const instances = computed(() => detectionMatches.value ? detection.value?.instances || [] : []) // 路径变更时立即使旧账号检测失效。
const detectionMatches = computed(() => !!detection.value && detectedInput.value === installationKey()) // 仅使用匹配当前输入的检测结果。
const defaultOptions = computed(() => zzzDefaultOptions(config)) // 显示已编辑的默认运行选项。
const unsaved = computed(() => snapshot() !== savedConfig.value) // 提示用户必须先保存配置再启动。
const busy = computed(() => status.value.busy) // 由后端决定是否存在受管运行。
const run = computed(() => status.value.run) // 取最近一次运行记录。
const actionPending = computed(() => starting.value || stopping.value || saving.value || detecting.value) // 对互斥操作统一加锁。
const configLocked = computed(() => busy.value || actionPending.value || initialLoading.value) // 避免运行中修改安装位置。
const canStart = computed(() => !initialLoading.value && !busy.value && !actionPending.value && status.value.configured && !unsaved.value && detectionMatches.value) // 确保启动路径已经检测并保存。
const launcherOptions = computed(() => [{ value: '', label: '自动检测（优先集成启动器）' }, { value: 'OneDragon-RuntimeLauncher.exe', label: '集成启动器 · OneDragon-RuntimeLauncher.exe' }, { value: 'OneDragon-Launcher.exe', label: '原始启动器 · OneDragon-Launcher.exe' }]) // 提供自动选择及两种官方启动器的明确选项。
const statusLabel = computed(() => ({ starting: '启动中', running: '运行中', stopping: '停止中', completed: '流程完成', failed: '运行失败', stopped: '已停止', unknown: '结果未确认', skipped: '已跳过' }[run.value?.status] || '尚未运行')) // 映射所有受支持的运行终态。
const statusColor = computed(() => ({ starting: 'processing', running: 'processing', stopping: 'orange', completed: 'green', failed: 'red', stopped: 'default', unknown: 'orange', skipped: 'orange' }[run.value?.status] || 'default')) // 使用标签颜色区分状态。
const failedTaskText = computed(() => run.value?.failedTasks?.map(item => `账号 ${item.instanceId}：${item.task}`).join('；') || '') // 合并展示本轮任务记录中的失败项。
const formatTime = value => !value || String(value).startsWith('0001-') ? '—' : new Date(value).toLocaleString('zh-CN', { hour12: false }) // 将后端时间转换为用户本地时间。
const updateDefaults = value => Object.assign(config, zzzDefaultOptions(value)) // 只修改默认运行选项，保留安装与通知设置。
const detectInstallation = async () => { // 检测用户填写的安装目录。
  const input = installationKey() // 保存本次检测输入以拒绝过时响应。
  detecting.value = true // 展示检测进度。
  try { // 请求后端只读检测结果。
    const result = await zzzOneDragonApi.detect({ installDir: config.installDir.trim(), launcher: config.launcher }, requestOptions) // 不写入官方配置文件。
    if (!alive || input !== installationKey()) return false // 忽略页面离开或输入已改变的响应。
    config.installDir = result.installDir // 使用后端规范化后的安装路径。
    detection.value = result // 保存账号和启动器检测结果。
    detectedInput.value = installationKey() // 将检测绑定到规范化后的输入。
    return true // 告知初始化流程检测成功。
  } catch (error) { // 展示可操作的安装错误。
    if (alive) { detection.value = null; message.error(zzzErrorMessage(error)) } // 使失败的检测结果不可用于保存或启动。
    return false // 阻止后续操作误用安装状态。
  } finally { // 无论成功失败都结束加载提示。
    if (alive) detecting.value = false // 页面卸载后不回写响应式状态。
  } // 结束安装检测异常处理。
} // 结束安装检测操作。
const saveConfiguration = async () => { // 保存经检测的配置和默认运行选项。
  if (!detectionMatches.value) return // 防止调用时使用过期安装检测。
  const invalid = zzzOptionsError(defaultOptions.value, instances.value) // 检查默认账号仍然存在。
  if (invalid) { message.warning(invalid); return } // 请用户清除失效账号。
  saving.value = true // 禁止保存期间重复操作。
  try { // 将配置保存至模块的独立配置键。
    const saved = await zzzOneDragonApi.saveConfig(JSON.parse(snapshot()), requestOptions) // 传递纯对象副本避免请求中途被修改。
    if (!alive) return // 页面离开后忽略保存响应。
    Object.assign(config, saved, zzzDefaultOptions(saved)) // 接收后端规范化配置。
    savedConfig.value = snapshot() // 更新已保存快照。
    configurationError.value = '' // 用户明确保存配置后清除初始读取错误。
    detectedInput.value = installationKey() // 保持规范化路径与检测结果一致。
    status.value.configured = true // 保存成功后允许发起运行。
    message.success('配置已保存') // 明确告知保存结果。
  } catch (error) { // 展示后端保存校验错误。
    if (alive) message.error(zzzErrorMessage(error)) // 避免离开页面后弹出提示。
  } finally { // 结束保存进度。
    if (alive) saving.value = false // 恢复页面操作。
  } // 结束保存异常处理。
} // 结束配置保存操作。
const applyRun = record => { // 将手动操作返回的运行记录同步到页面。
  status.value = { ...status.value, busy: ['starting', 'running', 'stopping'].includes(record.status), run: record } // 保留安装状态并更新运行状态。
  if (logRunId.value !== record.id) { logs.value = []; logCursor.value = 0; logRunId.value = record.id } // 新运行从自己的日志起点读取。
} // 结束运行记录应用。
const startRun = async () => { // 使用本次选项异步启动一条龙。
  if (!canStart.value) return // 执行前再次检查页面启动条件。
  const invalid = zzzOptionsError(runOptions.value, instances.value) // 验证本次选择的账号存在。
  if (invalid) { message.warning(invalid); return } // 阻止失效账号启动。
  starting.value = true; actionVersion += 1 // 禁止重复启动并废弃旧轮询响应。
  try { // 启动工作完全由后端执行。
    const result = await zzzOneDragonApi.start(zzzDefaultOptions(runOptions.value), requestOptions) // 不把临时运行选项保存为默认配置。
    if (alive) { applyRun(result.run); message.success('已提交一条龙启动') } // 立即显示后端的启动状态。
  } catch (error) { // 显示权限、进程冲突等启动拒绝原因。
    if (alive) message.error(zzzErrorMessage(error)) // 不把被拒绝的启动显示为成功。
  } finally { // 恢复操作控件并安排状态刷新。
    if (alive) { starting.value = false; actionVersion += 1; schedulePoll() } // 用新一轮请求校准服务端状态。
  } // 结束启动异常处理。
} // 结束手动启动。
const stopRun = async () => { // 停止当前记录绑定的受管运行。
  if (!run.value || !busy.value || actionPending.value) return // 避免无运行或重复停止。
  stopping.value = true; actionVersion += 1 // 防止旧轮询结果覆盖停止状态。
  try { // 显式传递运行编号防止误停止其他运行。
    const result = await zzzOneDragonApi.stop(run.value.id, requestOptions) // 后端校验进程身份后执行停止。
    if (alive) applyRun(result.run) // 显示停止中或已停止的结果。
  } catch (error) { // 展示进程身份不匹配等停止错误。
    if (alive) message.error(zzzErrorMessage(error)) // 保留当前运行记录便于继续查看。
  } finally { // 停止请求完成后恢复控件。
    if (alive) { stopping.value = false; actionVersion += 1; schedulePoll() } // 刷新后端最终停止结果。
  } // 结束停止异常处理。
} // 结束手动停止。
const schedulePoll = () => { // 使用单次定时器避免请求超过间隔时重叠。
  if (!alive) return // 页面卸载后不创建新的轮询。
  clearTimeout(pollTimer) // 始终最多保留一个待执行计时器。
  pollTimer = setTimeout(poll, 2000) // 在上轮完成两秒后刷新。
} // 结束轮询调度。
const poll = async () => { // 顺序读取状态和该运行的增量日志。
  if (!alive || polling) return // 阻止卸载后的请求和重叠请求。
  if (starting.value || stopping.value) { schedulePoll(); return } // 手动操作期间等待新运行记录。
  polling = true // 标记本轮刷新已开始。
  const version = actionVersion // 绑定本次请求发起时的操作版本。
  try { // 将刷新错误收敛到页面单条提示。
    const current = await zzzOneDragonApi.status(requestOptions) // 先确认当前运行编号。
    if (!alive || version !== actionVersion) return // 放弃已过期的状态响应。
    status.value = current // 仅更新状态，保留用户正在编辑的选项。
    const id = current.run?.id || '' // 无运行时无需读取日志。
    if (id !== logRunId.value) { logs.value = []; logCursor.value = 0; logRunId.value = id } // 服务端启动新运行时清空旧日志。
    if (id) { // 存在运行记录才读取增量日志。
      const result = await zzzOneDragonApi.logs({ runId: id, cursor: logCursor.value }, requestOptions) // 读取游标之后的新日志。
      if (!alive || version !== actionVersion || logRunId.value !== id) return // 拒绝操作期间过时的日志响应。
      if (result.runId !== id) { logs.value = []; logCursor.value = 0; logRunId.value = result.runId || ''; return } // 后端已切换运行时等待下一轮状态校准。
      if (result.reset) logs.value = [] // 服务端日志缓存重置时清除本地旧内容。
      logs.value = [...logs.value, ...(result.entries || [])].slice(-2000) // 限制页面日志内存占用。
      logCursor.value = result.cursor // 保存服务端返回的最新游标。
      if (followLogs.value) { await nextTick(); if (alive && logContainer.value) logContainer.value.scrollTop = logContainer.value.scrollHeight } // 仅在开启跟随时滚动至最新日志。
    } // 结束增量日志读取。
    if (alive && version === actionVersion) pageError.value = '' // 仅在页面仍有效时清除网络错误，避免滚动等待后的过期回写。
  } catch (error) { // 捕获网络或服务端读取错误。
    if (alive && version === actionVersion) pageError.value = zzzErrorMessage(error, '运行状态暂时无法刷新') // 不连续弹出轮询错误通知。
  } finally { // 无论请求成功失败都保留后续重试。
    polling = false // 释放轮询互斥标记。
    schedulePoll() // 等待两秒后再次读取。
  } // 结束轮询异常处理。
} // 结束状态及日志轮询。
onMounted(async () => { // 首次打开页面时加载保存的配置。
  try { // 从现有模块配置初始化默认选项。
    const saved = await zzzOneDragonApi.config(requestOptions) // 读取保存的路径和启动参数。
    if (!alive) return // 拒绝页面已离开时的初始化响应。
    Object.assign(config, saved, zzzDefaultOptions(saved)) // 兼容空账号列表并复制配置。
    savedConfig.value = snapshot(); runOptions.value = zzzDefaultOptions(saved) // 本次运行只在首次加载时使用默认选项。
    if (config.installDir.trim()) await detectInstallation() // 有安装目录时自动只读检测。
  } catch (error) { // 显示初始化失败原因。
    if (alive) configurationError.value = zzzErrorMessage(error, '读取配置失败，请刷新页面重试') // 明确提示初始化配置未能读取。
  } finally { // 初始化完成后开始状态轮询。
    if (alive) { initialLoading.value = false; poll() } // 即使安装尚未配置也能查看最近运行记录。
  } // 结束初始化异常处理。
}) // 注册首次加载逻辑。
onBeforeUnmount(() => { alive = false; actionVersion += 1; clearTimeout(pollTimer); controller.abort() }) // 离开页面时取消计时器和全部未完成请求。
</script> <!-- 结束控制台交互逻辑。 -->
<!-- 采用清晰的双栏卡片布局并适配手机。 -->
<style scoped> /* 声明控制台局部样式。 */
.zzz-page { min-height: 100vh; padding: 34px max(22px, calc((100vw - 1260px) / 2)); background: linear-gradient(150deg, #fff8fc, #f4f4ff); color: #352d3b; } /* 保持与现有控制台协调的浅色背景。 */
.zzz-header, .zzz-heading, .zzz-section-heading, .zzz-actions { display: flex; align-items: center; justify-content: space-between; gap: 16px; } /* 对齐页面标题及操作区域。 */
.zzz-header { margin-bottom: 28px; flex-wrap: wrap; } /* 为顶部标题与面板留出空间。 */
.zzz-heading { justify-content: flex-start; align-items: flex-start; } /* 返回按钮与标题内容保持顶部对齐。 */
.zzz-back-button { margin-top: 4px; } /* 让返回入口与英文标题基线更接近。 */
.zzz-title-block { min-width: 0; } /* 允许窄屏标题自然收缩。 */
.zzz-title-line, .zzz-panel-heading, .zzz-log-title { display: flex; align-items: center; justify-content: space-between; gap: 12px; } /* 统一标题与状态标签的排布。 */
.zzz-title-line { justify-content: flex-start; } /* 页面标题旁紧跟当前状态。 */
.zzz-header-actions { display: flex; align-items: center; gap: 16px; } /* 将监控提示和定时任务入口并列展示。 */
.zzz-poll-hint { display: inline-flex; align-items: center; gap: 8px; color: #817485; font-size: 12px; white-space: nowrap; } /* 说明页面当前是否正在跟踪运行。 */
.zzz-status-dot { width: 7px; height: 7px; border-radius: 50%; background: #b7aeba; } /* 未运行时使用低强调度的状态点。 */
.zzz-status-dot.active { background: #52a675; box-shadow: 0 0 0 4px #52a6751f; } /* 运行中使用稳定的绿色提示。 */
.zzz-kicker, .zzz-eyebrow { font-size: 11px; letter-spacing: 2px; color: #b25488; font-weight: 700; } /* 用简洁英文标识页面和面板层级。 */
.zzz-eyebrow { display: block; margin-bottom: 5px; font-size: 10px; color: #a493a4; } /* 降低面板辅助标题的视觉权重。 */
h1 { font-size: 28px; margin: 3px 0 5px; font-weight: 750; } /* 强调模块标题。 */
h2 { font-size: 19px; font-weight: 700; margin: 0; } /* 统一卡片标题层次。 */
h3 { font-size: 14px; margin: 24px 0 18px; font-weight: 650; } /* 区分默认与本次运行选项。 */
.zzz-header p { color: #817485; margin: 0; } /* 降低副标题视觉权重。 */
.zzz-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 24px; align-items: stretch; } /* 桌面并排展示配置和运行状态。 */
.zzz-panel-heading { min-height: 43px; margin-bottom: 22px; } /* 保持配置和运行面板标题高度一致。 */
.zzz-panel { background: #ffffffed; border: 1px solid #eee3ee; border-radius: 20px; padding: 26px; box-shadow: 0 8px 30px #7253730a; min-width: 0; } /* 使用带轻阴影的统一卡片。 */
.zzz-actions { justify-content: flex-start; flex-wrap: wrap; } /* 允许窄屏时按钮自动换行。 */
.zzz-help { color: #807581; font-size: 12px; line-height: 1.8; margin: 13px 0 0; } /* 保持辅助说明易读。 */
.zzz-notify { display: flex; align-items: center; gap: 10px; margin-top: 23px; } /* 对齐通知开关和标题。 */
.zzz-alert { margin-bottom: 20px; } /* 在主要面板上方展示网络状态。 */
.zzz-inline-alert { margin-top: 18px; } /* 为检测或失败提示保留间距。 */
.zzz-section-heading { margin-bottom: 18px; } /* 保持日志标题和跟随开关对齐。 */
.zzz-run-message { padding: 13px 15px; background: #f8f5fc; border-radius: 10px; white-space: pre-wrap; overflow-wrap: anywhere; } /* 保留后端错误信息的换行。 */
.zzz-empty-state { display: flex; align-items: center; gap: 14px; min-height: 93px; margin-bottom: 24px; padding: 16px; border: 1px dashed #ded1df; border-radius: 12px; background: #fcf9fd; } /* 空状态保持运行面板的内容密度。 */
.zzz-empty-icon { display: grid; place-items: center; width: 34px; height: 34px; flex: 0 0 34px; border-radius: 50%; background: #f0e5f2; color: #a15b91; font-size: 14px; } /* 用简单图形提示下一步动作。 */
.zzz-empty-state strong { font-size: 14px; } /* 突出首次进入页面时的状态。 */
.zzz-empty-state p { margin: 5px 0 0; color: #817485; font-size: 12px; line-height: 1.6; } /* 解释开始运行所需的准备工作。 */
.zzz-run-meta { display: grid; gap: 13px; margin: 24px 0; } /* 以紧凑列表展示运行信息。 */
.zzz-run-meta div { display: grid; grid-template-columns: 78px minmax(0, 1fr); gap: 12px; } /* 时间和账号字段保持对齐。 */
.zzz-run-meta dt { color: #8c8090; } /* 弱化元信息标签。 */
.zzz-run-meta dd { margin: 0; overflow-wrap: anywhere; } /* 让长账号列表自然换行。 */
.zzz-run-actions { margin-top: 25px; } /* 将运行按钮与账号选择适当分隔。 */
.zzz-log-panel { margin-top: 24px; } /* 日志面板放在配置与运行卡片下方。 */
.zzz-log-title { justify-content: flex-start; } /* 让日志数量紧邻标题展示。 */
.zzz-log-count { padding: 2px 8px; border-radius: 999px; background: #f1eaf4; color: #8f6889; font-size: 11px; } /* 将当前日志条数收纳为轻量徽标。 */
.zzz-log-output { background: #211c2c; color: #ece4f3; border-radius: 12px; padding: 18px; height: 360px; overflow: auto; font-family: Consolas, monospace; font-size: 12px; line-height: 1.8; } /* 提供独立可滚动的日志阅读区域。 */
.zzz-log-line { white-space: pre-wrap; overflow-wrap: anywhere; } /* 支持日志换行并防止长文本撑宽页面。 */
.zzz-log-time { color: #a99ab9; margin-right: 12px; } /* 显示较弱的日志时间。 */
.zzz-log-source { color: #d8a2cb; margin-right: 12px; } /* 区分标准输出和文件日志来源。 */
.zzz-log-empty { color: #a99ab9; margin: 0; } /* 提供日志区域的空状态。 */
@media (max-width: 780px) { .zzz-grid { grid-template-columns: 1fr; } .zzz-page { padding: 22px 14px; } .zzz-panel { padding: 20px; } .zzz-header-actions { width: 100%; justify-content: space-between; } .zzz-heading { width: 100%; } .zzz-title-line { flex-wrap: wrap; } h1 { font-size: 23px; } .zzz-log-output { height: 320px; } } /* 小屏幕改为单栏并保持主要控件可见。 */
</style> <!-- 结束控制台局部样式。 -->

<style>
/* 液态玻璃：控制台与日志使用深色分层，玻璃面板保留运行中的绿色状态灯。 */
html[data-theme="dark"] .zzz-page {
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 15% 0%, rgba(10, 132, 255, 0.08), transparent 60%), var(--abgi-bg);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-2: rgba(44, 44, 46, 0.78);
  --abgi-field: var(--abgi-surface-2);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-text-muted: #6e6e73;
  --abgi-accent-text: #409cff;
  --abgi-accent-soft: rgba(10, 132, 255, 0.2);
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .zzz-page {
  background: var(--abgi-bg-gradient);
  color: var(--abgi-text);
}

html[data-theme="dark"] .zzz-page .zzz-panel {
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}

html[data-theme="dark"] .zzz-page :is(h1,h2,h3,.zzz-option-field label,.zzz-option-switch) {
  color: var(--abgi-text);
}

html[data-theme="dark"] .zzz-page :is(.zzz-poll-hint,.zzz-kicker,.zzz-eyebrow,.zzz-header p,.zzz-help,.zzz-empty-state p,.zzz-run-meta dt,.zzz-log-time,.zzz-log-empty) {
  color: var(--abgi-text-secondary);
}

html[data-theme="dark"] .zzz-page .zzz-status-dot:not(.active) {
  background: var(--abgi-text-muted);
}

html[data-theme="dark"] .zzz-page :is(.zzz-run-message,.zzz-empty-state,.zzz-empty-icon,.zzz-log-count) {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
  color: var(--abgi-text);
}

html[data-theme="dark"] .zzz-page .zzz-empty-icon {
  background: var(--abgi-accent-soft);
  color: var(--abgi-accent-text);
}

html[data-theme="dark"] .zzz-page .zzz-log-output {
  background: var(--abgi-field);
  color: var(--abgi-text);
}

html[data-theme="dark"] .zzz-page .zzz-log-source {
  color: var(--abgi-accent-text);
}
</style>
