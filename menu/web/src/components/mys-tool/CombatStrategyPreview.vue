<template>
  <!-- 这个面板只展示策略的近似执行顺序，不会修改传入的 JSON 数据。 -->
  <section ref="previewHost" class="combat-preview" aria-label="战斗策略预览">
    <!-- 头部同时说明估算口径和当前轮次的总时长。 -->
    <header class="preview-header">
      <div>
        <h3 class="preview-title">策略预览</h3>
        <p class="preview-note">{{ actionEvents.length }} 个动作 · 按优先级估算</p>
      </div>
      <span class="preview-duration">{{ formatTime(totalDuration) }} 一轮</span>
    </header>

    <!-- 没有可执行动作时给出明确提示，避免出现空白动画区域。 -->
    <div v-if="!timeline.length" class="preview-empty">
      <span class="empty-icon" aria-hidden="true">◌</span>
      <span>当前策略没有可演示的动作。</span>
    </div>

    <!-- 有动作时提供播放控制、速度选择和可拖动的时间进度。 -->
      <template v-else>
       <div class="preview-compact-timeline" aria-label="本轮动作顺序">
        <button v-for="(event, index) in actionEvents" :key="event.key" type="button" :class="{ active: isActive(event) }" :title="eventTitle(event)" @click="seekEvent(event)"><small>{{ index + 1 }}</small>{{ event.character || '当前角色' }} · {{ event.displayName }}</button>
       </div>
       <details class="preview-details" @toggle="animationOpen = $event.target.open">
        <summary>动画演示</summary>
        <!-- 展开后再创建场景和详细泳道；折叠时释放相关节点并停止计时。 -->
        <template v-if="animationOpen">
      <div class="preview-controls">
        <button class="control-button control-primary" type="button" @click="togglePlayback">
          <span aria-hidden="true">{{ playing ? '❚❚' : '▶' }}</span>
          {{ playing ? '暂停' : '播放' }}
        </button>
        <button class="control-button" type="button" @click="resetPlayback">重置</button>
        <div class="speed-group" role="group" aria-label="播放速度">
          <button
            v-for="option in speedOptions"
            :key="option"
            class="speed-button"
            :class="{ active: playbackRate === option }"
            type="button"
            @click="setPlaybackRate(option)"
          >{{ option }}x</button>
        </div>
        <!-- 循环次数由用户控制，便于反复观察角色切换和技能衔接是否顺畅。 -->
        <label class="loop-control" for="combat-preview-loop-count">
          <span>循环</span>
          <select id="combat-preview-loop-count" v-model.number="loopCount" @change="changeLoopCount">
            <option v-for="option in loopOptions" :key="option" :value="option">{{ option }} 次</option>
          </select>
        </label>
        <span class="loop-readout">第 {{ currentLoopNumber }} / {{ loopCount }} 轮</span>
        <span class="time-readout">{{ formatTime(currentTime) }} / {{ formatTime(totalDuration) }}</span>
      </div>

      <!-- range 输入框让用户可以直接查看某一个技能窗口或换人节点。 -->
      <input
        v-model.number="currentTime"
        class="preview-progress"
        type="range"
        min="0"
        :max="totalDuration"
        step="0.05"
        aria-label="动画进度"
        @input="pausePlayback"
      />

      <!-- 用简化的战斗场景突出当前出场角色和动作名称，让时间轴更接近实际战斗画面。 -->
      <section class="battle-stage" aria-label="近似战斗画面">
        <div class="battle-stage-head">
          <div>
            <span class="battle-stage-kicker">战斗画面（近似）</span>
            <strong>{{ activeEvent ? activeBattleActionLabel : '点击播放查看出招' }}</strong>
          </div>
          <span class="battle-stage-note">E / Q 冷却按参考值倒计时</span>
        </div>
        <div class="battle-arena" :class="{ 'battle-arena--active': activeEvent }">
          <div class="battle-arena-glow" :class="activeBattleEventClass" aria-hidden="true"></div>
          <div class="battle-party">
            <article
              v-for="lane in lanes"
              :key="`battle-${lane.name}`"
              class="battle-character"
              :class="{ 'battle-character--active': laneActive(lane) }"
            >
              <div class="battle-character-avatar">
                <img v-if="lane.avatar" :src="lane.avatar" :alt="`${lane.name}战斗头像`" @error="hideAvatar(lane.name)" />
                <span v-else aria-hidden="true">{{ initials(lane.name) }}</span>
              </div>
              <div class="battle-character-copy">
                <strong :title="lane.name">{{ lane.name }}</strong>
                <span>{{ laneStatus(lane).activeEvent?.displayName || '等待出招' }}</span>
              </div>
              <div class="battle-character-cooldowns" :aria-label="`${lane.name}技能冷却`">
                <span class="battle-cooldown battle-cooldown--e" :class="{ ready: laneStatus(lane).e.ready }">E {{ cooldownStatusText(laneStatus(lane).e) }}</span>
                <span class="battle-cooldown battle-cooldown--q" :class="{ ready: laneStatus(lane).q.ready }">Q {{ cooldownStatusText(laneStatus(lane).q) }}</span>
              </div>
            </article>
          </div>
          <!-- 当前 E/Q 因上一轮或本轮重复施放而未转好时，用醒目的横幅显示冷却冲突和剩余时间。 -->
          <div v-if="activeEvent" class="battle-action-banner" :class="[activeBattleEventClass, { 'battle-action-banner--cooldown': activeCooldownWarning }]" role="status" aria-live="polite">
            <span class="battle-action-symbol" aria-hidden="true">{{ activeEvent.skillType === 'q' ? 'Q' : activeEvent.skillType === 'e' ? 'E' : '✦' }}</span>
            <div>
              <strong>{{ activeCooldownWarning ? `${activeCooldownWarning.type.toUpperCase()} 冷却中` : activeBattleActionLabel }}</strong>
              <span v-if="activeCooldownWarning">{{ activeEvent.character || '当前角色' }} · {{ activeCooldownWarning.type.toUpperCase() }} 冷却中，剩余 {{ formatCountdown(activeCooldownWarning.remaining) }}；动作剩余 {{ formatCountdown(eventRemaining(activeEvent)) }}</span>
              <span v-else>{{ activeEvent.character || '当前角色' }} · {{ formatCountdown(eventRemaining(activeEvent)) }} 后完成</span>
            </div>
          </div>
          <div v-else class="battle-arena-empty">播放后将在这里显示角色出招</div>
        </div>
      </section>

      <!-- 时间轴继续保留精确的动作顺序，作为战斗画面的详细核对入口。 -->
      <div class="timeline-shell">
        <div class="timeline-axis" aria-hidden="true">
          <span v-for="tick in timeTicks" :key="tick" class="axis-tick" :style="tickStyle(tick)">{{ formatTime(tick) }}</span>
        </div>
        <div class="timeline-body">
          <div v-if="switchEvents.length" class="switch-lane">
            <span class="lane-label">换人</span>
            <div class="lane-track">
              <span
                v-for="event in switchEvents"
                :key="event.key"
                class="switch-event"
                :class="{ active: isActive(event) }"
                :style="eventStyle(event)"
                :title="switchTitle(event)"
              >
                <span class="switch-marker" aria-hidden="true">⇄</span>
                <span class="switch-text">{{ event.from || '当前' }} → {{ event.character || '下一位' }}</span>
              </span>
            </div>
          </div>
          <div v-for="lane in lanes" :key="lane.name" class="character-lane" :class="{ active: laneActive(lane) }">
            <div class="lane-label character-label">
              <div class="character-label-main">
                <span class="avatar-wrap">
                  <img v-if="lane.avatar" :src="lane.avatar" :alt="`${lane.name}头像`" @error="hideAvatar(lane.name)" />
                  <span v-else class="avatar-fallback" aria-hidden="true">{{ initials(lane.name) }}</span>
                </span>
                <span class="character-name" :title="lane.name">{{ lane.name }}</span>
              </div>
              <!-- 每条角色泳道持续显示动作、技能和下一次出招状态，方便检查轮转衔接。 -->
              <div class="character-status" :aria-label="`${lane.name}倒计时状态`">
                <span
                  class="status-chip status-action"
                  :class="{ active: laneStatus(lane).activeEvent }"
                >{{ laneStatus(lane).activeEvent ? `动作 ${formatCountdown(laneStatus(lane).actionRemaining)}` : laneStatus(lane).nextEvent ? `下次 ${formatCountdown(laneStatus(lane).nextRemaining)}` : '本轮结束' }}</span>
                <span class="status-chip status-e" :class="{ ready: laneStatus(lane).e.ready }">E {{ cooldownStatusText(laneStatus(lane).e) }}</span>
                <span class="status-chip status-q" :class="{ ready: laneStatus(lane).q.ready }">Q {{ cooldownStatusText(laneStatus(lane).q) }}</span>
              </div>
            </div>
            <div class="lane-track">
              <!-- 每个动作的 CD 单独画在泳道上，避免被动作卡片的溢出裁剪。 -->
              <template v-for="event in lane.events" :key="event.key">
                <span
                  v-if="event.cooldown"
                  class="cooldown-window"
                  :style="cooldownWindowStyle(event)"
                  title="技能冷却参考值（估算）"
                >
                  <span class="cooldown-fill" :style="cooldownFillStyle(event)"></span>
                </span>
                <span
                  class="action-event"
                  :class="[eventClass(event), { active: isActive(event), 'action-event--cooldown': isCooldownConflictEvent(event) }]"
                  :style="eventStyle(event)"
                  :title="eventTitle(event)"
                >
                  <span class="event-label">{{ event.displayName }}</span>
                  <span v-if="event.warning" class="event-warning" :title="event.warning" aria-label="动作提示">!</span>
                </span>
              </template>
            </div>
          </div>
          <!-- 播放头覆盖所有泳道，让当前时间在动画中保持明显可见。 -->
          <span class="playhead" :style="{ left: `${progressPercent}%` }" aria-hidden="true"><i></i></span>
        </div>
      </div>

        </template>
       </details>
      <!-- 当前动作卡片解释命令、条件和剩余冷却，帮助用户核对动画含义。 -->
      <div class="current-event-card" :class="{ muted: !activeEvent }">
        <template v-if="activeEvent">
          <span class="current-event-icon" aria-hidden="true">{{ activeEvent.type === 'switch' ? '⇄' : activeEvent.skillType === 'q' ? 'Q' : activeEvent.skillType === 'e' ? 'E' : '·' }}</span>
          <div class="current-event-copy">
            <strong>{{ activeEvent.type === 'switch' ? switchTitle(activeEvent) : `${activeEvent.character || '角色'} · ${activeEvent.displayName}` }}</strong>
            <span>{{ activeEvent.command || '按策略执行动作' }}<template v-if="activeEvent.conditionHint || activeEvent.condition"> · 条件：{{ activeEvent.conditionHint || activeEvent.condition }}</template></span>
          </div>
          <div class="current-countdown-group">
            <span class="current-action-time">{{ activeEvent.type === 'switch' ? `换人剩余 ${formatCountdown(eventRemaining(activeEvent))}` : `动作剩余 ${formatCountdown(eventRemaining(activeEvent))}` }}</span>
            <!-- 动作卡片同时显示冲突提示和原技能 CD，保留用户核对两个倒计时的入口。 -->
            <span v-if="activeCooldownWarning" class="current-cooldown-warning" role="status">{{ activeCooldownWarning.type.toUpperCase() }} 冷却中，剩余 {{ formatCountdown(activeCooldownWarning.remaining) }}</span>
            <span v-if="activeEvent.cooldown" class="current-cooldown">{{ cooldownLabel(activeEvent) }}</span>
          </div>
        </template>
        <span v-else>拖动进度条或点击播放，查看当前动作和换人节点。</span>
      </div>

      <!-- 技能冷却结束时显示角色和技能名称，帮助用户观察下一轮是否能及时接上。 -->
      <div v-if="cdReadyNotice" class="cd-ready-notice" role="status" aria-live="polite">
        <span class="cd-ready-icon" aria-hidden="true">✓</span>
        <span>{{ cdReadyNotice.text }}</span>
      </div>

      <!-- 对无法解析的条件保留提示，使用户知道动画与实际运行时存在差异。 -->
      <ul v-if="warnings.length" class="preview-warnings">
        <li v-for="warning in warnings" :key="warning">{{ warning }}</li>
      </ul>
    </template>
  </section>
</template>

<script setup>
// 使用 Vue 的响应式 API 维护播放状态，动画只在当前组件内运行。
import { computed, onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
// 使用命名空间导入兼容不同版本时间线工具，旧版本缺少某个导出时仍可走本地兜底。
import * as timelineUtils from '@/utils/combatStrategyTimeline.mjs'

// 定义父组件传入的策略、AI 轮转说明和角色面板缓存。
const props = defineProps({
  strategy: { type: Object, default: null },
  rotationSteps: { type: Array, default: () => [] },
  characterRecords: { type: Array, default: () => [] },
  active: { type: Boolean, default: true },
})

// 固定动画交互使用的速度选项，避免影响策略本身的节奏估算。
const speedOptions = [0.5, 1, 2]
// 提供常用循环次数，用户可以重复观察角色轮转和冷却衔接。
const loopOptions = [1, 2, 3, 5, 10]
const playbackRate = ref(1)
const loopCount = ref(1)
const completedLoops = ref(0)
const currentTime = ref(0)
const playing = ref(false)
const frameHandle = ref(0)
const lastFrameTime = ref(0)
// 当前循环中显示的技能就绪提示，以及自动隐藏提示的定时器。
const cdReadyNotice = ref(null)
let cdReadyNoticeTimer = 0
// 记录头像加载失败的角色，失败后显示首字占位而不是显示破图图标。
const avatarFailures = ref(new Set())
const pageVisible = ref(typeof document === 'undefined' || document.visibilityState !== 'hidden')
const previewHost = ref(null)
const viewportVisible = ref(true)
const animationOpen = ref(false)
const canAnimate = computed(() => animationOpen.value && props.active && pageVisible.value && viewportVisible.value)
let visibilityObserver
function updateVisibility() {
  pageVisible.value = document.visibilityState !== 'hidden'
  if (!canAnimate.value) pausePlayback()
}
if (typeof document !== 'undefined') document.addEventListener('visibilitychange', updateVisibility)
watch(canAnimate, (visible) => { if (!visible) pausePlayback() })
onDeactivated(pausePlayback)

// 紧凑时间轴也能跳转到动作摘要，不需要打开动画演示。
function seekEvent(event) {
  pausePlayback()
  currentTime.value = event.start
}

// 兼容时间线工具可能返回数组或带 events 字段的结果对象。
const rawTimeline = computed(() => {
  const strategy = props.strategy || {}
  const builder = timelineUtils.buildCombatStrategyTimeline || timelineUtils.buildTimeline || timelineUtils.createCombatStrategyTimeline
  if (typeof builder === 'function') {
    try {
      const result = builder(strategy, { rotationSteps: props.rotationSteps })
      return Array.isArray(result) ? result : (result?.events || result?.timeline || [])
    } catch (error) {
      // 工具函数异常时继续使用本地解析，避免策略预览整个消失。
      return fallbackTimeline(strategy)
    }
  }
  return fallbackTimeline(strategy)
})

// 标准化工具字段，允许后端使用 snake_case 或旧版大写字段而不破坏界面。
const timeline = computed(() => normalizeTimeline(rawTimeline.value))
const actionEvents = computed(() => timeline.value.filter((event) => event.type !== 'switch'))
const switchEvents = computed(() => timeline.value.filter((event) => event.type === 'switch'))
const totalDuration = computed(() => Math.max(0.1, ...timeline.value.map((event) => event.end)))
// 将已完成循环数转换为界面上的当前循环编号。
const currentLoopNumber = computed(() => {
  if (completedLoops.value >= loopCount.value && currentTime.value >= totalDuration.value) return loopCount.value
  return Math.min(loopCount.value, completedLoops.value + 1)
})
const progressPercent = computed(() => totalDuration.value ? Math.min(100, Math.max(0, currentTime.value / totalDuration.value * 100)) : 0)
const activeEvent = computed(() => timeline.value.find((event) => currentTime.value >= event.start && currentTime.value < event.end) || null)
// 当前事件只在技能自身冷却尚未结束时显示冲突提示，避免把正常施法误报为冷却中。
const activeCooldownWarning = computed(() => cooldownConflictStatus(activeEvent.value))
// 将当前事件转换为战斗场景中的动作标题，优先使用策略动作名称而不是任务编号。
const activeBattleActionLabel = computed(() => activeEvent.value?.displayName || activeEvent.value?.actionName || '准备出招')
// 将当前技能类型映射到战斗场景的视觉主题，普通动作使用通用高亮。
const activeBattleEventClass = computed(() => {
  if (activeEvent.value?.type === 'switch') return 'battle-effect-switch'
  if (activeEvent.value?.skillType === 'q') return 'battle-effect-q'
  if (activeEvent.value?.skillType === 'e') return 'battle-effect-e'
  if (activeEvent.value?.skillType === 'attack') return 'battle-effect-attack'
  return 'battle-effect-other'
})
const warnings = computed(() => [...new Set(timeline.value.map((event) => event.warning).filter(Boolean))])

// 根据动作角色合并泳道，并绑定角色头像信息。
const lanes = computed(() => {
  const map = new Map()
  actionEvents.value.forEach((event) => {
    const name = event.character || '未指定角色'
    if (!map.has(name)) map.set(name, { name, events: [], avatar: avatarFor(name) })
    map.get(name).events.push(event)
  })
  return [...map.values()]
})

// 按当前播放时间一次性计算所有角色的状态，避免模板重复执行冷却排序影响播放流畅度。
const laneStatuses = computed(() => {
  const map = new Map()
  lanes.value.forEach((lane) => map.set(lane.name, calculateLaneStatus(lane)))
  return map
})

// 从缓存的角色状态中读取模板需要的单个泳道状态。
function laneStatus(lane) {
  return laneStatuses.value.get(lane?.name) || {
    activeEvent: null,
    actionRemaining: 0,
    nextEvent: null,
    nextRemaining: 0,
    e: { ready: true, remaining: 0 },
    q: { ready: true, remaining: 0 },
  }
}

// 根据当前播放时间聚合单个角色的动作、技能和下一次出招状态。
function calculateLaneStatus(lane) {
  const time = currentTime.value
  const events = Array.isArray(lane?.events) ? lane.events : []
  const activeEvent = events.find((event) => time >= event.start && time < event.end) || null
  const nextEvent = events.find((event) => event.start > time + 0.0001) || null
  return {
    activeEvent,
    actionRemaining: activeEvent ? eventRemaining(activeEvent) : 0,
    nextEvent,
    nextRemaining: nextEvent ? Math.max(0, nextEvent.start - time) : 0,
    e: laneCooldownStatus(events, 'e'),
    q: laneCooldownStatus(events, 'q'),
  }
}

// 从角色当前及此前循环的技能事件中取出最近一次 E/Q 冷却，并计算剩余秒数。
function laneCooldownStatus(events, type) {
  const time = currentTime.value
  const absoluteTime = completedLoops.value * totalDuration.value + time
  const candidates = []
  events
    .filter((event) => event.cooldown > 0 && cooldownTypeOf(event) === type)
    .forEach((event) => {
      for (let occurrence = 0; occurrence <= completedLoops.value; occurrence += 1) {
        const offset = occurrence * totalDuration.value
        const start = event.cooldownStart + offset
        const end = (event.cooldownEnd > event.cooldownStart ? event.cooldownEnd : event.cooldownStart + event.cooldown) + offset
        if (start <= absoluteTime + 0.0001) candidates.push({ event, start, end })
      }
    })
  const latest = candidates.sort((left, right) => left.start - right.start)[candidates.length - 1]
  if (!latest) return { ready: true, remaining: 0, event: null }
  const remaining = Math.max(0, latest.end - absoluteTime)
  return { ready: remaining <= 0.001, remaining, event: latest.event }
}

// 统一识别 E/Q 类型，兼容时间线工具对象字段和旧版技能字段。
function cooldownTypeOf(event) {
  const value = String(event?.cooldownType || event?.skillType || '').toLowerCase()
  return value === 'skill' ? 'e' : value === 'burst' ? 'q' : value
}

// 识别 E/Q 重复施放时仍未结束的上一段冷却，返回当前剩余倒计时供画面明确提示。
function cooldownConflictStatus(event) {
  if (!event || event.type === 'switch' || !event.cooldown || !['e', 'q'].includes(cooldownTypeOf(event))) return null
  const roundDuration = Number(totalDuration.value)
  if (!Number.isFinite(roundDuration) || roundDuration <= 0) return null
  const currentRoundOffset = completedLoops.value * roundDuration
  const eventStart = Number(event.start) + currentRoundOffset
  const absoluteTime = currentTime.value + currentRoundOffset
  let latestCooldownEnd = 0
  actionEvents.value
    .filter((candidate) => candidate.character === event.character
      && candidate.cooldown > 0
      && cooldownTypeOf(candidate) === cooldownTypeOf(event))
    .forEach((candidate) => {
      for (let occurrence = 0; occurrence <= completedLoops.value; occurrence += 1) {
        const offset = occurrence * roundDuration
        const candidateStart = Number(candidate.cooldownStart) + offset
        const candidateEnd = (candidate.cooldownEnd > candidate.cooldownStart
          ? candidate.cooldownEnd
          : candidate.cooldownStart + candidate.cooldown) + offset
        // 只比较当前施放之前已经开始的技能，同一事件在更早循环的 occurrence 也要参与比较。
        if (candidateStart < eventStart - 0.0001 && candidateEnd > latestCooldownEnd) latestCooldownEnd = candidateEnd
      }
    })
  const remainingAtCast = latestCooldownEnd - eventStart
  const remaining = latestCooldownEnd - absoluteTime
  if (remainingAtCast <= 0.001 || remaining <= 0.001) return null
  return {
    type: cooldownTypeOf(event),
    remaining,
    remainingAtCast,
  }
}

// 判断时间轴上的事件是否就是当前处于冷却冲突的 E/Q 技能。
function isCooldownConflictEvent(event) {
  return Boolean(activeCooldownWarning.value && activeEvent.value?.key === event?.key)
}

// 计算当前事件或换人事件距离结束的剩余时间。
function eventRemaining(event) {
  return Math.max(0, Number(event?.end || 0) - currentTime.value)
}

// 将动态倒计时固定为一位小数，避免播放时数字跳动过于明显。
function formatCountdown(seconds) {
  return `${Math.max(0, Number(seconds) || 0).toFixed(1)}s`
}

// 返回角色状态区使用的技能文本，冷却完成后统一显示“就绪”。
function cooldownStatusText(status) {
  return status?.ready ? '就绪' : formatCountdown(status?.remaining)
}

// 返回当前事件卡片使用的动态技能冷却文本。
function cooldownLabel(event) {
  const type = cooldownTypeOf(event).toUpperCase() || '技能'
  const status = cooldownStatus(event)
  return status.ready ? `${type} 就绪` : `${type} 剩余 ${formatCountdown(status.remaining)}`
}

// 计算任意技能事件在当前播放时间下的冷却状态。
function cooldownStatus(event) {
  if (!event?.cooldown) return { ready: true, remaining: 0 }
  const start = Number(event.cooldownStart)
  const fallbackStart = Number.isFinite(start) ? start : Number(event.start) || 0
  const end = Number(event.cooldownEnd)
  const fallbackEnd = Number.isFinite(end) && end > fallbackStart
    ? end
    : fallbackStart + Number(event.cooldown)
  const remaining = Math.max(0, fallbackEnd - currentTime.value)
  return { ready: remaining <= 0.001, remaining }
}

// 根据总时长生成等距刻度，长轮次最多显示六个刻度避免拥挤。
const timeTicks = computed(() => {
  const count = Math.min(6, Math.max(2, Math.ceil(totalDuration.value / 5) + 1))
  return Array.from({ length: count }, (_, index) => totalDuration.value * index / (count - 1))
})

// 轮转策略发生编辑时重建时间线并将播放头放回起点，避免旧时间超出新轮次。
watch(() => [props.strategy, props.rotationSteps], () => {
  currentTime.value = 0
  completedLoops.value = 0
  clearCdReadyNotice()
  pausePlayback()
}, { deep: true })
// 卸载组件时停止动画并清理技能就绪提示的定时器。
onBeforeUnmount(() => {
  stopAnimationFrame()
  clearCdReadyNoticeTimer()
  visibilityObserver?.disconnect()
  if (typeof document !== 'undefined') document.removeEventListener('visibilitychange', updateVisibility)
})

// 只有接近视口且所在面板激活时才继续计时，切换页签后暂停动画。
watch(previewHost, (element) => {
  visibilityObserver?.disconnect()
  if (element && typeof IntersectionObserver !== 'undefined') {
    visibilityObserver = new IntersectionObserver(([entry]) => { viewportVisible.value = Boolean(entry?.isIntersecting) })
    visibilityObserver.observe(element)
  }
})

// 开始或暂停当前循环的 requestAnimationFrame 播放。
function togglePlayback() {
  if (!timeline.value.length || !canAnimate.value) return
  if (playing.value) pausePlayback()
  else {
    if (currentTime.value >= totalDuration.value) {
      currentTime.value = 0
      completedLoops.value = 0
      clearCdReadyNotice()
    }
    playing.value = true
    lastFrameTime.value = performance.now()
    stopAnimationFrame()
    frameHandle.value = requestAnimationFrame(stepPlayback)
  }
}
// 暂停播放但保留当前时间，方便用户检查动作条件和倒计时。
function pausePlayback() {
  playing.value = false
  stopAnimationFrame()
  clearCdReadyNotice()
}
// 把播放头归零并清空循环进度和技能就绪提示。
function resetPlayback() {
  pausePlayback()
  currentTime.value = 0
  completedLoops.value = 0
  clearCdReadyNotice()
}
// 修改循环次数后从第一轮重新开始，避免用户误解当前循环进度。
function changeLoopCount() {
  const value = Number(loopCount.value)
  loopCount.value = loopOptions.includes(value) ? value : loopOptions[0]
  resetPlayback()
}
// 更新播放速度；播放中的动画会在下一帧采用新速度。
function setPlaybackRate(rate) {
  playbackRate.value = Number(rate) || 1
}
// 推进时间，在每轮结束时决定是进入下一轮还是停止播放。
function stepPlayback(timestamp) {
  if (!playing.value || !canAnimate.value) { pausePlayback(); return }
  const elapsed = Math.max(0, timestamp - lastFrameTime.value) / 1000
  lastFrameTime.value = timestamp
  const previousTime = currentTime.value
  const targetTime = previousTime + elapsed * playbackRate.value
  const nextTime = Math.min(totalDuration.value, targetTime)
  // 在播放头跨过冷却结束点时显示角色和技能就绪提示。
  announceReadyCooldowns(previousTime, nextTime, completedLoops.value)
  currentTime.value = nextTime
  if (targetTime >= totalDuration.value) {
    if (completedLoops.value + 1 < loopCount.value) {
      completedLoops.value += 1
      currentTime.value = 0
      lastFrameTime.value = timestamp
      frameHandle.value = requestAnimationFrame(stepPlayback)
      return
    }
    completedLoops.value = loopCount.value
    playing.value = false
    stopAnimationFrame()
    return
  }
  frameHandle.value = requestAnimationFrame(stepPlayback)
}
// 检查当前及此前循环中的冷却结束点，避免短轮次跨轮后漏掉就绪提示。
function announceReadyCooldowns(startTime, endTime, loopIndex) {
  if (endTime <= startTime || !totalDuration.value) return
  const absoluteStart = loopIndex * totalDuration.value + startTime
  const absoluteEnd = loopIndex * totalDuration.value + endTime
  const messages = []
  actionEvents.value.forEach((event) => {
    const cooldownEnd = Number(event.cooldownEnd)
    if (!event.cooldown || !Number.isFinite(cooldownEnd)) return
    for (let occurrence = 0; occurrence <= loopIndex; occurrence += 1) {
      const occurrenceEnd = occurrence * totalDuration.value + cooldownEnd
      if (occurrenceEnd > absoluteStart + 0.0001 && occurrenceEnd <= absoluteEnd + 0.0001) {
        const type = cooldownTypeOf(event).toUpperCase() || '技能'
        const message = `${event.character || '角色'}${type}好了`
        if (!messages.includes(message)) messages.push(message)
      }
    }
  })
  if (messages.length) showCdReadyNotice(messages.join('；'))
}
// 显示短暂的技能就绪提示，连续多个技能同时结束时合并为一条消息。
function showCdReadyNotice(text) {
  clearCdReadyNoticeTimer()
  const notice = { id: Date.now(), text }
  cdReadyNotice.value = notice
  cdReadyNoticeTimer = setTimeout(() => {
    if (cdReadyNotice.value?.id === notice.id) cdReadyNotice.value = null
    cdReadyNoticeTimer = 0
  }, 2800)
}
// 清除当前技能就绪提示和计时器。
function clearCdReadyNotice() {
  clearCdReadyNoticeTimer()
  cdReadyNotice.value = null
}
// 只清理定时器，不改变提示对象，供组件卸载时安全调用。
function clearCdReadyNoticeTimer() {
  if (cdReadyNoticeTimer) clearTimeout(cdReadyNoticeTimer)
  cdReadyNoticeTimer = 0
}
// 取消现有帧回调，调用前无需判断句柄是否有效。
function stopAnimationFrame() {
  if (frameHandle.value) cancelAnimationFrame(frameHandle.value)
  frameHandle.value = 0
}
// 把秒数格式化为更易读的短时间文本。
function formatTime(seconds) {
  const value = Number(seconds) || 0
  return `${value < 10 ? value.toFixed(1) : Math.round(value)}s`
}
// 返回时间刻度的位置样式。
function tickStyle(tick) {
  return { left: `${totalDuration.value ? tick / totalDuration.value * 100 : 0}%` }
}
// 返回动作卡片在轨道上的起点和宽度，最小宽度保证短按键仍可看见。
function eventStyle(event) {
  const left = totalDuration.value ? event.start / totalDuration.value * 100 : 0
  const width = totalDuration.value ? Math.max(event.end - event.start, 0.15) / totalDuration.value * 100 : 0
  return { left: `${left}%`, width: `${Math.min(100 - left, Math.max(width, 1.2))}%` }
}
// 返回冷却窗口在整条泳道上的位置，让用户能看到技能占用的完整 CD 区间。
function cooldownWindowStyle(event) {
  const left = totalDuration.value ? event.start / totalDuration.value * 100 : 0
  const width = totalDuration.value ? event.cooldown / totalDuration.value * 100 : 0
  return { left: `${left}%`, width: `${Math.min(100 - left, Math.max(2, width))}%` }
}
// 当前时间位于动作窗口时将冷却条填充到对应进度。
function cooldownFillStyle(event) {
  const elapsed = Math.max(0, currentTime.value - event.start)
  return { width: `${Math.min(100, elapsed / event.cooldown * 100)}%` }
}
// 判断事件是否为当前播放头所在的动作。
function isActive(event) {
  return activeEvent.value?.key === event.key
}
// 判断某角色泳道是否正在执行动作。
function laneActive(lane) {
  return activeEvent.value?.character === lane.name && activeEvent.value.type !== 'switch'
}
// 将事件类型转换为 CSS 颜色类别。
function eventClass(event) {
  if (event.skillType === 'q') return 'event-q'
  if (event.skillType === 'e') return 'event-e'
  if (event.skillType === 'attack') return 'event-attack'
  if (event.skillType === 'wait') return 'event-wait'
  return 'event-other'
}
// 生成动作卡片的纯文本说明，不拼接未经处理的 HTML。
function eventTitle(event) {
  const condition = event.conditionHint || event.condition ? `；条件：${event.conditionHint || event.condition}` : ''
  const cd = event.cooldown ? `；CD 参考：${formatTime(event.cooldown)}` : ''
  const cooldownWarning = isCooldownConflictEvent(event)
    ? `；${cooldownTypeOf(event).toUpperCase()} 冷却中，剩余 ${formatCountdown(activeCooldownWarning.value.remaining)}`
    : ''
  return `${event.character || '角色'} · ${event.displayName}（${formatTime(event.end - event.start)}）${condition}${cd}${cooldownWarning}`
}
// 生成换人节点的纯文本说明。
function switchTitle(event) {
  return `${event.from || '当前角色'} → ${event.character || '下一位'}，预计 ${formatTime(event.end - event.start)}`
}
// 根据角色名生成两个以内的首字母，占位颜色由 CSS 统一处理。
function initials(name) {
  return String(name || '?').trim().slice(0, 2) || '?'
}
// 头像加载失败后只更新失败集合，不改变父组件缓存对象。
function hideAvatar(name) {
  const next = new Set(avatarFailures.value)
  next.add(name)
  avatarFailures.value = next
}
// 从米游社缓存的多种字段中读取角色图标地址。
function avatarFor(name) {
  if (avatarFailures.value.has(name)) return ''
  const record = props.characterRecords.find((item) => {
    const base = item?.base && typeof item.base === 'object' ? item.base : item
    return String(base?.name || item?.name || item?.characterName || '').trim() === name
  })
  const images = record?.images || record?.base?.images || {}
  const value = record?.avatar || record?.avatarUrl || record?.icon || record?.image || images.filename_icon || images.icon || images.avatar || images.sideIcon
  return typeof value === 'string' ? value : ''
}

// 使用工具的命令拆分器；工具不可用时采用可识别括号深度的保守拆分。
function splitCommands(value) {
  if (typeof timelineUtils.splitActionCommands === 'function') return timelineUtils.splitActionCommands(value)
  const text = String(value || '')
  const result = []
  let depth = 0
  let start = 0
  for (let index = 0; index < text.length; index += 1) {
    if (text[index] === '(') depth += 1
    else if (text[index] === ')') depth = Math.max(0, depth - 1)
    else if (text[index] === ',' && depth === 0) {
      if (text.slice(start, index).trim()) result.push(text.slice(start, index).trim())
      start = index + 1
    }
  }
  if (text.slice(start).trim()) result.push(text.slice(start).trim())
  return result
}
// 将旧策略动作转换为本地兜底事件，保证工具升级期间仍能展示基本动画。
function fallbackTimeline(strategy) {
  const actions = Array.isArray(strategy?.Actions) ? strategy.Actions : []
  const sorted = actions.map((action, index) => ({ action, index })).sort((left, right) => {
    const indexDiff = (Number(left.action?.Index) || 0) - (Number(right.action?.Index) || 0)
    if (indexDiff) return indexDiff
    const leftPriority = Math.min(...(Array.isArray(left.action?.MorePriorities) ? left.action.MorePriorities.map((item) => Number(item?.Priority) || Number.MAX_SAFE_INTEGER) : [Number.MAX_SAFE_INTEGER]))
    const rightPriority = Math.min(...(Array.isArray(right.action?.MorePriorities) ? right.action.MorePriorities.map((item) => Number(item?.Priority) || Number.MAX_SAFE_INTEGER) : [Number.MAX_SAFE_INTEGER]))
    return leftPriority - rightPriority || left.index - right.index
  })
  const events = []
  let cursor = 0
  let previousCharacter = ''
  sorted.forEach(({ action }, actionIndex) => {
    const character = String(action?.Character || '未指定角色')
    if (previousCharacter && previousCharacter !== character) {
      events.push({ type: 'switch', character, from: previousCharacter, start: cursor, end: cursor + 0.4, warning: '换人时间为估算' })
      cursor += 0.4
    }
    previousCharacter = character
    const commands = splitCommands(action?.Action)
    commands.forEach((command, commandIndex) => {
      const durationInfo = commandDuration(command)
      events.push({
        type: 'action',
        character,
        command,
        displayName: durationInfo.label,
        skillType: durationInfo.skillType,
        cooldown: durationInfo.cooldown,
        condition: action?.Condition?.Expression || '',
        start: cursor,
        end: cursor + durationInfo.duration,
        warning: durationInfo.warning,
        key: `fallback-${actionIndex}-${commandIndex}`,
      })
      cursor += durationInfo.duration
    })
  })
  return events
}
// 估算单条 BetterGI 指令的动画时长和技能冷却参考值。
function commandDuration(command) {
  const text = String(command || '').trim()
  const match = text.match(/^([a-z]+)(?:\((.*)\))?$/i)
  if (!match) return { duration: 0.4, label: text || '动作', skillType: 'other', warning: '无法解析动作参数，使用默认时长' }
  const name = match[1].toLowerCase()
  const args = match[2] || ''
  const numeric = Number.parseFloat(args.split(',')[0])
  if (name === 'q' || name === 'burst') return { duration: 1.7, label: '元素爆发', skillType: 'q', cooldown: 15, warning: '爆发动画和 CD 为估算' }
  if (name === 'e' || name === 'skill') return { duration: 0.2, label: '元素战技', skillType: 'e', cooldown: 10, warning: '战技动画和 CD 为估算' }
  if (name === 'attack') return { duration: Number.isFinite(numeric) && numeric > 0 ? numeric : 0.8, label: '普通攻击', skillType: 'attack' }
  if (name === 'charge') return { duration: Number.isFinite(numeric) && numeric > 0 ? numeric : 1, label: '蓄力攻击', skillType: 'attack' }
  if (name === 'wait' || name === 'after') return { duration: Number.isFinite(numeric) && numeric >= 0 ? numeric : 0.5, label: '等待', skillType: 'wait' }
  if (['dash', 'jump', 'j', 'walk', 'w', 'a', 's', 'd'].includes(name)) return { duration: Number.isFinite(numeric) && numeric > 0 ? numeric : 0.35, label: '移动', skillType: 'other' }
  if (name === 'check' || name === 'ready') return { duration: 0.15, label: '状态检查', skillType: 'other' }
  return { duration: 0.35, label: name || '动作', skillType: 'other', warning: `指令 ${name || '未知'} 使用默认时长` }
}
// 将工具事件统一成组件内部的数值字段并补齐稳定 key，防止不规范数据破坏渲染。
function normalizeTimeline(items) {
  let cursor = 0
  let previousCharacter = ''
  return (Array.isArray(items) ? items : []).map((raw, index) => {
    const rawType = String(raw?.type || raw?.kind || raw?.eventType || '').toLowerCase()
    const type = ['switch', 'change', 'swap', 'change-character'].includes(rawType) ? 'switch' : 'action'
    const character = String(raw?.character ?? raw?.Character ?? raw?.toCharacter ?? raw?.to ?? '').trim()
    const startValue = Number(raw?.start ?? raw?.startTime ?? raw?.begin)
    const endValue = Number(raw?.end ?? raw?.endTime ?? raw?.finish)
    const duration = Number(raw?.duration ?? raw?.length) || Math.max(0.15, endValue > startValue ? endValue - startValue : 0)
    const start = Number.isFinite(startValue) && startValue >= 0 ? startValue : cursor
    const end = Number.isFinite(endValue) && endValue > start ? endValue : start + duration
    const command = String(raw?.command ?? raw?.action ?? raw?.Action ?? '').trim()
    const parsed = commandDuration(command)
    // 时间线工具将换人来源命名为 fromCharacter，将动作名命名为 actionName，此处统一到组件字段。
    const warningList = Array.isArray(raw?.warnings) ? raw.warnings : []
    const hintList = Array.isArray(raw?.conditionHints) ? raw.conditionHints : []
    const cooldownSource = raw?.cooldown && typeof raw.cooldown === 'object' ? raw.cooldown : null
    const cooldownValue = cooldownSource
      ? cooldownSource.seconds ?? cooldownSource.duration
      : raw?.cooldown ?? raw?.cooldownSeconds
    const cooldownStartValue = Number(cooldownSource?.start ?? raw?.cooldownStart ?? raw?.cooldownStartTime ?? startValue)
    const cooldownEndValue = Number(cooldownSource?.end ?? raw?.cooldownEnd ?? raw?.cooldownEndTime)
    const cooldownType = String(cooldownSource?.type ?? cooldownSource?.label ?? raw?.cooldownType ?? raw?.skillType ?? parsed.skillType ?? '').toLowerCase()
    // 先完成空值合并，再用逻辑或补上换人默认提示，避免混用运算符触发语法限制。
    const warningValue = raw?.warning ?? raw?.note ?? warningList.filter(Boolean).join('；')
    const normalizedCooldownStart = Number.isFinite(cooldownStartValue) && cooldownStartValue >= 0 ? cooldownStartValue : start
    const event = {
      ...raw,
      type,
      character,
      from: String(raw?.from ?? raw?.fromCharacter ?? raw?.previousCharacter ?? previousCharacter).trim(),
      command,
      // 额外优先级分支必须在动画标题中显式标记，避免用户把同一动作的不同调度路径误认为重复动作。
      displayName: String(
        `${(raw?.displayName ?? raw?.actionName ?? raw?.label ?? raw?.name ?? parsed.label ?? command) || '动作'}${raw?.branchLabel ? ` · ${raw.branchLabel}` : ''}`,
      ),
      skillType: String(raw?.skillType ?? raw?.skill ?? parsed.skillType ?? 'other').toLowerCase(),
      cooldown: Number(cooldownValue ?? parsed.cooldown) || 0,
      // 保留技能冷却的完整时间窗口，供每个角色的动态倒计时复用。
      cooldownType: cooldownType === 'burst' ? 'q' : cooldownType === 'skill' ? 'e' : cooldownType,
      cooldownStart: normalizedCooldownStart,
      cooldownEnd: Number.isFinite(cooldownEndValue) && cooldownEndValue > normalizedCooldownStart
        ? cooldownEndValue
        : normalizedCooldownStart + (Number(cooldownValue ?? parsed.cooldown) || 0),
      condition: String(raw?.condition ?? raw?.expression ?? raw?.Condition?.Expression ?? hintList.join('；')).trim(),
      conditionHint: hintList.join('；'),
      warning: String(warningValue || (type === 'switch' ? '换人时间为估算' : '')).trim(),
      start,
      end,
      key: String(raw?.key || `timeline-${index}`),
    }
    cursor = end
    if (character) previousCharacter = character
    return event
  }).filter((event) => event.end > event.start)
}
</script>

<style scoped>
/* 预览面板使用独立的浅色卡片，能够嵌入弹窗和简洁模式两种背景。 */
.combat-preview { --preview-bg: #f7f9fc; --preview-border: #e5e9f2; --preview-text: #263247; --preview-muted: #7b879e; --preview-accent: #6c63ff; background: var(--preview-bg); border: 1px solid var(--preview-border); border-radius: 14px; padding: 16px; color: var(--preview-text); overflow: hidden; }
.preview-details { margin-top: 10px; }
.preview-details > summary { width: fit-content; cursor: pointer; color: var(--preview-muted); font-size: 12px; }
.preview-compact-timeline { display: flex; gap: 6px; overflow-x: auto; padding: 2px 0 8px; }
.preview-compact-timeline > button { cursor: pointer; flex: 0 0 auto; max-width: 220px; overflow: hidden; padding: 6px 8px; border: 1px solid var(--preview-border); border-radius: 8px; background: var(--preview-bg); color: var(--preview-muted); font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
.preview-compact-timeline > button.active { border-color: var(--preview-accent); color: var(--preview-text); }
.preview-compact-timeline small { margin-right: 5px; opacity: .7; }
.preview-header { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
.preview-title { margin: 0; font-size: 16px; line-height: 1.4; }
.preview-note { margin: 3px 0 0; color: var(--preview-muted); font-size: 12px; }
.preview-duration { flex: none; color: var(--preview-accent); font-size: 12px; font-weight: 600; }
.preview-empty { display: flex; align-items: center; justify-content: center; gap: 8px; min-height: 110px; color: var(--preview-muted); font-size: 13px; }
.empty-icon { font-size: 24px; opacity: .55; }
.preview-controls { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; margin-bottom: 8px; }
.control-button, .speed-button { border: 1px solid var(--preview-border); border-radius: 7px; background: #fff; color: var(--preview-text); cursor: pointer; font-size: 12px; line-height: 28px; padding: 0 10px; transition: border-color .2s, color .2s, background .2s; }
.control-button:hover, .speed-button:hover { border-color: var(--preview-accent); color: var(--preview-accent); }
.control-primary { border-color: var(--preview-accent); background: var(--preview-accent); color: #fff; }
.control-primary:hover { background: #5951de; color: #fff; }
.speed-group { display: inline-flex; gap: 2px; margin-left: 2px; padding: 2px; border-radius: 8px; background: #edf0f6; }
.speed-button { border: 0; background: transparent; line-height: 24px; padding: 0 8px; }
.speed-button.active { background: #fff; box-shadow: 0 1px 3px rgb(27 39 67 / 15%); color: var(--preview-accent); font-weight: 600; }
.loop-control { display: inline-flex; align-items: center; gap: 4px; color: var(--preview-muted); font-size: 12px; white-space: nowrap; }
.loop-control select { height: 28px; padding: 0 5px; border: 1px solid var(--preview-border); border-radius: 7px; background: #fff; color: var(--preview-text); font-size: 12px; cursor: pointer; }
.loop-readout { color: var(--preview-muted); font-size: 12px; font-variant-numeric: tabular-nums; white-space: nowrap; }
.time-readout { margin-left: auto; color: var(--preview-muted); font-variant-numeric: tabular-nums; font-size: 12px; white-space: nowrap; }
.preview-progress { display: block; width: 100%; height: 5px; margin: 4px 0 17px; accent-color: var(--preview-accent); cursor: pointer; }
/* 战斗场景用角色卡、技能光晕和动作横幅构成简化的实际战斗画面。 */
.battle-stage {
  margin-bottom: 15px;
  padding: 12px;
  border: 1px solid #dfe4f0;
  border-radius: 12px;
  background: #eef2f9;
}
.battle-stage-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 9px;
}
.battle-stage-head > div {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 2px;
}
.battle-stage-kicker,
.battle-stage-note {
  color: var(--preview-muted);
  font-size: 10px;
}
.battle-stage-head strong {
  overflow: hidden;
  color: var(--preview-text);
  font-size: 13px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.battle-stage-note {
  flex: none;
  color: var(--preview-accent);
}
.battle-arena {
  position: relative;
  min-height: 156px;
  overflow: hidden;
  padding: 16px;
  border: 1px solid rgba(158, 174, 210, 0.7);
  border-radius: 10px;
  background:
    radial-gradient(circle at 78% 42%, rgba(142, 192, 226, 0.46), transparent 28%),
    linear-gradient(145deg, #283854, #18253b 58%, #334e6d);
  color: #fff;
}
.battle-arena::before,
.battle-arena::after {
  position: absolute;
  border: 1px solid rgba(202, 228, 255, 0.18);
  border-radius: 50%;
  content: "";
  pointer-events: none;
}
.battle-arena::before {
  width: 220px;
  height: 220px;
  right: -55px;
  bottom: -138px;
}
.battle-arena::after {
  width: 150px;
  height: 150px;
  right: 35px;
  bottom: -92px;
}
.battle-arena-glow {
  position: absolute;
  z-index: 0;
  top: 18%;
  right: 16%;
  width: 94px;
  height: 94px;
  border-radius: 50%;
  opacity: 0;
  filter: blur(4px);
  transform: scale(0.7);
}
.battle-arena--active .battle-arena-glow {
  opacity: 0.7;
  animation: battle-glow-pulse 1.15s ease-in-out infinite;
}
.battle-arena-glow.battle-effect-q { background: radial-gradient(circle, rgba(232, 124, 255, 0.9), rgba(147, 84, 221, 0.05) 70%); }
.battle-arena-glow.battle-effect-e { background: radial-gradient(circle, rgba(78, 222, 216, 0.9), rgba(58, 130, 217, 0.05) 70%); }
.battle-arena-glow.battle-effect-attack { background: radial-gradient(circle, rgba(255, 185, 109, 0.85), rgba(219, 101, 116, 0.05) 70%); }
.battle-arena-glow.battle-effect-switch { background: radial-gradient(circle, rgba(255, 202, 91, 0.85), rgba(240, 163, 75, 0.05) 70%); }
.battle-arena-glow.battle-effect-other { background: radial-gradient(circle, rgba(170, 190, 230, 0.78), rgba(103, 131, 177, 0.05) 70%); }
.battle-party {
  position: relative;
  z-index: 1;
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(175px, 1fr));
  gap: 8px;
}
.battle-character {
  display: grid;
  grid-template-columns: 34px minmax(0, 1fr);
  align-items: center;
  gap: 8px;
  min-width: 0;
  padding: 7px;
  border: 1px solid rgba(221, 234, 255, 0.18);
  border-radius: 8px;
  background: rgba(12, 22, 39, 0.56);
  transition: border-color 0.2s, background 0.2s, transform 0.2s;
}
.battle-character--active {
  border-color: rgba(255, 255, 255, 0.8);
  background: rgba(80, 105, 155, 0.72);
  box-shadow: 0 0 0 2px rgba(137, 197, 255, 0.28), 0 7px 18px rgba(0, 0, 0, 0.24);
  transform: translateY(-2px);
}
.battle-character-avatar {
  display: flex;
  width: 34px;
  height: 34px;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  border: 1px solid rgba(255, 255, 255, 0.5);
  border-radius: 50%;
  background: linear-gradient(135deg, #a99dff, #69c7d6);
  color: #fff;
  font-size: 11px;
  font-weight: 700;
}
.battle-character-avatar img { width: 100%; height: 100%; object-fit: cover; }
.battle-character-copy { min-width: 0; }
.battle-character-copy strong,
.battle-character-copy span { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.battle-character-copy strong { font-size: 11px; }
.battle-character-copy span { margin-top: 2px; color: rgba(232, 240, 255, 0.75); font-size: 10px; }
.battle-character-cooldowns {
  display: flex;
  grid-column: 1 / -1;
  gap: 4px;
}
.battle-cooldown {
  flex: 1;
  padding: 2px 4px;
  border-radius: 4px;
  color: #b9f2ef;
  background: rgba(56, 183, 188, 0.22);
  font-size: 9px;
  font-variant-numeric: tabular-nums;
  text-align: center;
  white-space: nowrap;
}
.battle-cooldown--q { color: #f1c4fa; background: rgba(215, 107, 232, 0.22); }
.battle-cooldown.ready { color: #d9ffe0; background: rgba(76, 175, 104, 0.35); }
.battle-action-banner {
  position: relative;
  z-index: 1;
  display: flex;
  align-items: center;
  gap: 9px;
  width: fit-content;
  max-width: min(100%, 360px);
  margin: 14px auto 0;
  padding: 7px 12px 7px 8px;
  border: 1px solid rgba(255, 255, 255, 0.35);
  border-radius: 8px;
  background: rgba(8, 16, 29, 0.78);
  box-shadow: 0 7px 18px rgba(0, 0, 0, 0.25);
  animation: battle-action-enter 0.24s ease-out;
}
/* 技能冲突横幅使用橙色警示，突出“冷却中”而非静默展示普通技能名称。 */
.battle-action-banner--cooldown {
  border-color: rgba(255, 176, 92, 0.95);
  background: rgba(92, 38, 35, 0.9);
  box-shadow: 0 0 0 2px rgba(255, 176, 92, 0.2), 0 7px 18px rgba(0, 0, 0, 0.28);
}
.battle-action-banner--cooldown .battle-action-symbol {
  background: rgba(255, 176, 92, 0.3);
  color: #ffd29a;
}
.battle-action-banner > div { display: flex; min-width: 0; flex-direction: column; gap: 2px; }
.battle-action-banner strong,
.battle-action-banner span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.battle-action-banner strong { font-size: 12px; }
.battle-action-banner span { color: rgba(232, 240, 255, 0.78); font-size: 10px; }
.battle-arena-empty {
  position: relative;
  z-index: 1;
  margin-top: 22px;
  color: rgba(232, 240, 255, 0.72);
  font-size: 12px;
  text-align: center;
}
/* 光晕和动作横幅使用短动画强调当前出招，不改变实际策略执行。 */
@keyframes battle-glow-pulse {
  0%, 100% { opacity: 0.42; transform: scale(0.78); }
  50% { opacity: 0.88; transform: scale(1.18); }
}
@keyframes battle-action-enter {
  from { opacity: 0; transform: translateY(5px) scale(0.96); }
  to { opacity: 1; transform: translateY(0) scale(1); }
}
.timeline-shell { overflow-x: auto; padding-bottom: 3px; }
.timeline-axis { position: relative; height: 18px; min-width: 600px; margin-left: 190px; color: var(--preview-muted); font-size: 10px; font-variant-numeric: tabular-nums; }
.axis-tick { position: absolute; transform: translateX(-50%); white-space: nowrap; }
.timeline-body { position: relative; min-width: 600px; }
.switch-lane, .character-lane { display: flex; min-height: 48px; border-top: 1px solid rgb(224 229 238 / 70%); }
.switch-lane { min-height: 31px; border-top: 0; }
.lane-label { display: flex; flex: 0 0 190px; align-items: center; gap: 5px; overflow: hidden; padding-right: 8px; color: var(--preview-muted); font-size: 11px; white-space: nowrap; }
.character-label { align-items: stretch; justify-content: center; gap: 4px; padding-top: 5px; padding-bottom: 5px; color: var(--preview-text); font-weight: 600; white-space: normal; }
.character-label-main { display: flex; width: 100%; min-width: 0; align-items: center; gap: 5px; }
.character-name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.character-status { display: flex; width: 100%; min-width: 0; flex-wrap: wrap; gap: 3px; overflow: hidden; font-size: 9px; font-weight: 500; font-variant-numeric: tabular-nums; }
.status-chip { display: inline-flex; max-width: 100%; align-items: center; overflow: hidden; padding: 2px 4px; border-radius: 4px; background: #eef1f7; color: var(--preview-muted); text-overflow: ellipsis; white-space: nowrap; }
.status-action.active { background: #eceaff; color: var(--preview-accent); font-weight: 600; }
.status-e { background: #e3f7f6; color: #237b7e; }
.status-q { background: #f5e9fa; color: #8b4d9d; }
.status-e.ready, .status-q.ready { background: #e9f7ed; color: #34824c; }
.lane-track { position: relative; flex: 1; min-height: inherit; background-image: linear-gradient(to right, rgb(219 225 237 / 46%) 1px, transparent 1px); background-size: 10% 100%; }
.character-lane.active .lane-track { background-color: rgb(108 99 255 / 3%); }
.avatar-wrap { display: inline-flex; flex: 0 0 25px; width: 25px; height: 25px; align-items: center; justify-content: center; overflow: hidden; border-radius: 50%; background: linear-gradient(135deg, #a99dff, #69c7d6); color: #fff; font-size: 10px; }
.avatar-wrap img { width: 100%; height: 100%; object-fit: cover; }
.avatar-fallback { line-height: 1; }
.action-event, .switch-event { position: absolute; top: 50%; display: flex; align-items: center; overflow: hidden; min-width: 13px; border-radius: 6px; transform: translateY(-50%); transition: box-shadow .15s, transform .15s, filter .15s; }
.action-event { height: 27px; padding: 0 7px; color: #fff; font-size: 10px; font-weight: 600; }
/* 冷却冲突事件用橙色描边标注，方便用户在单轮时间轴中定位重复出招。 */
.action-event--cooldown {
  outline: 2px solid #f0a34b;
  outline-offset: 1px;
  filter: saturate(1.15) brightness(1.08);
}
.event-label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.event-q { background: linear-gradient(100deg, #d76be8, #8c62dd); }
.event-e { background: linear-gradient(100deg, #38b7bc, #4f86d9); }
.event-attack { background: linear-gradient(100deg, #e99161, #d46e85); }
.event-wait { background: #a7b1c4; }
.event-other { background: #7889a8; }
.cooldown-window { position: absolute; z-index: 0; top: calc(50% + 15px); height: 4px; overflow: hidden; border-radius: 3px; background: rgb(108 99 255 / 16%); }
.cooldown-fill { display: block; height: 100%; background: #8f85ff; opacity: .85; transition: width .1s linear; }
.event-warning { display: inline-flex; width: 12px; height: 12px; align-items: center; justify-content: center; margin-left: 3px; border-radius: 50%; background: rgb(255 255 255 / 30%); font-size: 9px; }
.switch-event { height: 22px; padding: 0 6px; background: #f0a34b; color: #fff; font-size: 10px; }
.switch-event.active { z-index: 2; box-shadow: 0 0 0 2px #fff, 0 0 0 4px rgb(240 163 75 / 38%); }
.switch-marker { margin-right: 3px; font-size: 12px; }
.switch-text { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.playhead { position: absolute; z-index: 4; top: 0; bottom: 0; width: 2px; background: var(--preview-accent); pointer-events: none; transition: left .08s linear; }
.playhead i { position: absolute; top: -4px; left: -4px; width: 10px; height: 10px; border-radius: 50%; background: var(--preview-accent); }
.current-event-card { display: flex; align-items: center; gap: 9px; min-height: 48px; margin-top: 13px; padding: 8px 11px; border: 1px solid #e0e5f0; border-radius: 9px; background: #fff; }
.current-event-card.muted { color: var(--preview-muted); font-size: 12px; }
.current-event-icon { display: inline-flex; width: 28px; height: 28px; align-items: center; justify-content: center; flex: none; border-radius: 8px; background: #eceaff; color: var(--preview-accent); font-size: 12px; font-weight: 700; }
.current-event-copy { display: flex; min-width: 0; flex: 1; flex-direction: column; gap: 2px; font-size: 11px; }
.current-event-copy strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 12px; }
.current-event-copy span { overflow: hidden; color: var(--preview-muted); text-overflow: ellipsis; white-space: nowrap; }
.current-countdown-group { display: flex; flex: none; flex-direction: column; align-items: flex-end; gap: 3px; font-size: 11px; font-variant-numeric: tabular-nums; text-align: right; }
.current-action-time { color: var(--preview-text); }
/* 当前动作卡片用暖色文字同步显示未结束的技能冷却。 */
.current-cooldown-warning { color: #b85d00; font-weight: 700; }
.cd-ready-notice { display: flex; align-items: center; gap: 7px; margin-top: 8px; padding: 8px 11px; border: 1px solid #b7e5c1; border-radius: 8px; background: #f0fbf2; color: #267a3f; font-size: 12px; font-weight: 600; animation: cd-ready-fade-in .18s ease-out; }
.cd-ready-icon { display: inline-flex; width: 18px; height: 18px; align-items: center; justify-content: center; border-radius: 50%; background: #4caf68; color: #fff; font-size: 11px; }
/* 技能就绪提示使用短暂的淡入位移动画，避免打断用户观察时间轴。 */
@keyframes cd-ready-fade-in {
  from { opacity: 0; transform: translateY(-3px); }
  to { opacity: 1; transform: translateY(0); }
}
.preview-warnings { margin: 10px 0 0; padding: 7px 10px 7px 27px; border-radius: 7px; background: #fff7e6; color: #ad6800; font-size: 11px; }
@media (max-width: 600px) {
  /* 小屏幕将无关的总时长移到下一行，保留时间轴的可滚动宽度。 */
  .preview-header { flex-direction: column; gap: 4px; }
  .time-readout { width: 100%; margin-left: 0; }
  .timeline-axis { margin-left: 160px; }
  .lane-label { flex-basis: 160px; }
  .current-event-card { align-items: flex-start; }
  .current-countdown-group { align-items: flex-start; text-align: left; }
  .current-cooldown { display: inline; }
}
</style>

<style>

/* 深色玻璃主题：战斗预览采用玻璃表面，保留技能与冷却的语义颜色。 */
html[data-theme="dark"] .combat-preview .battle-arena::before,
html[data-theme="dark"] .combat-preview .battle-arena::after {
  border-color: var(--abgi-border) !important;
}html[data-theme="dark"] .combat-preview {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  box-shadow: var(--abgi-shadow) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .combat-preview .control-button,
html[data-theme="dark"] .combat-preview .current-event-card {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .combat-preview .loop-control select {
  border-color: var(--abgi-field-border) !important; background: var(--abgi-field) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .combat-preview .speed-button {
  border-color: var(--abgi-border) !important; background: transparent !important;
}
html[data-theme="dark"] .combat-preview .speed-button:hover {
  border-color: var(--abgi-accent) !important;
}
html[data-theme="dark"] .combat-preview .control-button:hover {
  border-color: var(--abgi-accent) !important;
  background: var(--abgi-surface-hover) !important;
}
html[data-theme="dark"] .combat-preview .control-primary {
  border-color: var(--abgi-accent) !important; color: var(--abgi-text) !important; background: var(--abgi-accent) !important;
}
html[data-theme="dark"] .combat-preview .avatar-wrap {
  background: var(--abgi-surface-hover) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .combat-preview .control-primary:hover {
  background: var(--abgi-accent) !important; color: var(--abgi-text) !important; border-color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .combat-preview .speed-group,
html[data-theme="dark"] .combat-preview .status-chip,
html[data-theme="dark"] .combat-preview .status-action.active,
html[data-theme="dark"] .combat-preview .character-lane.active .lane-track,
html[data-theme="dark"] .combat-preview .current-event-icon {
  background: var(--abgi-accent-soft) !important;
}
html[data-theme="dark"] .combat-preview .speed-button.active {
  background: var(--abgi-accent-soft) !important; box-shadow: none !important; border-color: var(--abgi-accent) !important; color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .combat-preview .battle-stage,
html[data-theme="dark"] .combat-preview .battle-character {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .combat-preview .battle-arena {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .combat-preview .battle-arena-glow.battle-effect-q,
html[data-theme="dark"] .combat-preview .battle-arena-glow.battle-effect-e,
html[data-theme="dark"] .combat-preview .battle-arena-glow.battle-effect-attack,
html[data-theme="dark"] .combat-preview .battle-arena-glow.battle-effect-switch,
html[data-theme="dark"] .combat-preview .battle-arena-glow.battle-effect-other,
html[data-theme="dark"] .combat-preview .event-wait,
html[data-theme="dark"] .combat-preview .event-other,
html[data-theme="dark"] .combat-preview .cooldown-window,
html[data-theme="dark"] .combat-preview .event-warning {
  background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .combat-preview .battle-character--active {
  border-color: var(--abgi-accent) !important; background: var(--abgi-accent-soft) !important; box-shadow: none !important; color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .combat-preview .battle-character-avatar {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .combat-preview .battle-character-copy span,
html[data-theme="dark"] .combat-preview .battle-arena-empty {
  color: var(--abgi-text-secondary) !important;
}
html[data-theme="dark"] .combat-preview .battle-cooldown {
  color: var(--abgi-text) !important; background: rgba(0, 170, 165, 0.16) !important;
}
html[data-theme="dark"] .combat-preview .battle-cooldown--q {
  color: var(--abgi-text) !important; background: rgba(175, 82, 222, 0.16) !important;
}
html[data-theme="dark"] .combat-preview .battle-cooldown.ready {
  color: var(--abgi-success) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .combat-preview .battle-action-banner,
html[data-theme="dark"] .combat-preview .battle-action-banner--cooldown {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important; box-shadow: none !important;
}
html[data-theme="dark"] .combat-preview .battle-action-banner--cooldown .battle-action-symbol {
  background: var(--abgi-surface-2) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .combat-preview .battle-action-banner span,
html[data-theme="dark"] .combat-preview .action-event {
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .combat-preview .switch-lane,
html[data-theme="dark"] .combat-preview .character-lane {
  border-top-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .combat-preview .status-e,
html[data-theme="dark"] .combat-preview .status-q {
  background: var(--abgi-surface-2) !important; color: var(--abgi-text-secondary) !important;
}
html[data-theme="dark"] .combat-preview .status-e.ready,
html[data-theme="dark"] .combat-preview .status-q.ready,
html[data-theme="dark"] .combat-preview .cd-ready-icon {
  background: var(--abgi-surface-2) !important; color: var(--abgi-success) !important;
}
html[data-theme="dark"] .combat-preview .lane-track {
  background-image: none !important;
}
html[data-theme="dark"] .combat-preview .action-event--cooldown {
  outline-color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .combat-preview .event-q {
  background: rgba(175, 82, 222, 0.16) !important;
}
html[data-theme="dark"] .combat-preview .event-e {
  background: rgba(0, 170, 165, 0.16) !important;
}
html[data-theme="dark"] .combat-preview .event-attack {
  background: rgba(255, 159, 10, 0.16) !important;
}
html[data-theme="dark"] .combat-preview .cooldown-fill {
  background: var(--abgi-accent) !important;
}
html[data-theme="dark"] .combat-preview .switch-event {
  background: rgba(255, 159, 10, 0.16) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .combat-preview .switch-event.active {
  box-shadow: none !important;
}
html[data-theme="dark"] .combat-preview .current-cooldown-warning {
  color: var(--abgi-warning) !important;
}
html[data-theme="dark"] .combat-preview .cd-ready-notice {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important; color: var(--abgi-success) !important;
}
html[data-theme="dark"] .combat-preview .preview-warnings {
  background: var(--abgi-surface-2) !important; color: var(--abgi-warning) !important;
}
/* 复用原有预览色彩变量，确保继承变量的标题、时间轴和控制条同步切换。 */
html[data-theme="dark"] .combat-preview {
  --preview-bg: var(--abgi-surface-2);
  --preview-border: var(--abgi-border);
  --preview-text: var(--abgi-text);
  --preview-muted: var(--abgi-text-secondary);
  --preview-accent: var(--abgi-accent-text);
  background: var(--abgi-surface) !important;
  color: var(--abgi-text) !important;
  border-color: var(--abgi-border) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  box-shadow: var(--abgi-shadow) !important;
}
/* 主操作采用蓝色底色，悬停与选中状态延续同一蓝色层次。 */
html[data-theme="dark"] .combat-preview .control-primary {
  background: var(--abgi-accent) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .combat-preview .control-button:hover {
  background: var(--abgi-surface-hover) !important;
  border-color: var(--abgi-accent) !important;
}
html[data-theme="dark"] .combat-preview .control-primary:hover {
  background: var(--abgi-accent) !important;
  border-color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .combat-preview .speed-button.active {
  background: var(--abgi-accent-soft) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .combat-preview .battle-action-banner--cooldown {
  border-color: var(--abgi-warning) !important;
}
html[data-theme="dark"] .combat-preview .battle-action-banner--cooldown .battle-action-symbol,
html[data-theme="dark"] .combat-preview .action-event--cooldown {
  color: var(--abgi-warning) !important;
  outline-color: var(--abgi-warning) !important;
}
/* 保留当前切人事件的可视提示，使用蓝色光圈呼应深色玻璃主题。 */
html[data-theme="dark"] .combat-preview .switch-event.active {
  box-shadow: 0 0 0 2px var(--abgi-accent-soft), 0 0 0 4px var(--abgi-text-secondary) !important;
}
/* 时间轴选中状态使用柔和蓝底，保持技能语义颜色和冷却提示。 */
html[data-theme="dark"] .combat-preview .status-action.active, html[data-theme="dark"] .combat-preview .character-lane.active .lane-track {
  background: var(--abgi-accent-soft) !important;
}
</style>
