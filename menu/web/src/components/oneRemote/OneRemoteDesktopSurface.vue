<template>
  <div ref="root" class="desktop-surface" @focusout="onFocusOut">
    <div v-if="interactive && active" class="surface-tools" role="toolbar" aria-label="桌面操作">
      <a-segmented v-model:value="scale" size="small" :options="scaleOptions" />
      <button type="button" :disabled="!canInput" title="切换窗口 (Alt+Tab)" @pointerdown.prevent @click="shortcut('altTab')">Alt+Tab</button>
      <button type="button" :disabled="!canInput" title="显示桌面 (Win+D)" @pointerdown.prevent @click="shortcut('showDesktop')">显示桌面</button>
      <button type="button" :disabled="!canInput" title="任务视图 (Win+Tab)" @pointerdown.prevent @click="shortcut('taskView')">任务视图</button>
      <div class="shortcut-menu">
        <button type="button" :disabled="!canInput" :aria-expanded="shortcutMenuOpen" @pointerdown.prevent @click="shortcutMenuOpen = !shortcutMenuOpen">组合键 ▾</button>
        <div v-if="shortcutMenuOpen" class="shortcut-menu-list" role="menu">
          <button v-for="item in shortcutItems" :key="item.key" type="button" role="menuitem" :disabled="!canInput" @pointerdown.prevent @click="runMenuShortcut(item.key)">{{ item.label }}</button>
        </div>
      </div>
    </div>
    <div ref="stage" class="surface-stage" :style="{ '--inset': `${inset}px` }">
      <div :class="['surface-scroll', { fit: !interactive || scale === 'fit' }]">
        <canvas ref="canvas" :aria-label="label || '远程桌面画面'" :tabindex="canInput ? 0 : undefined"
          :class="{ controlling: canInput }" :style="canvasStyle"
          @contextmenu="canInput && $event.preventDefault()"
          @pointerdown="pointerDown" @pointermove="pointerMove" @pointerup="pointerUp"
          @pointercancel="resetInput" @lostpointercapture="lostCapture"
          @keydown="keyDown" @keyup="keyUp" @wheel="wheel" />
      </div>
      <template v-if="interactive && active">
        <textarea ref="ime" class="surface-ime" aria-label="远程桌面键盘输入" tabindex="-1"
          inputmode="text" enterkeyhint="enter" autocomplete="off" autocorrect="off"
          autocapitalize="off" spellcheck="false" @keydown="imeKey" @keyup="keyUp" @beforeinput="beforeInput"
          @input="imeInput" @compositionstart="startComposition" @compositionend="endComposition"
          @blur="resetInput" />
        <div v-if="keyboardOpen" class="surface-keys" role="toolbar" aria-label="远程桌面功能键">
          <div class="modifier-row">
            <button v-for="modifier in modifiers" :key="modifier.code" type="button" :disabled="!canInput"
              :aria-pressed="lockedModifiers.has(modifier.code)" :class="{ locked: lockedModifiers.has(modifier.code) }"
              @pointerdown.prevent @click="toggleModifier(modifier)">{{ modifier.label }}</button>
            <button v-if="lockedModifiers.size" type="button" :disabled="!canInput" @pointerdown.prevent @click="releaseModifiers">释放修饰键</button>
            <span v-if="lockedModifiers.size" class="modifier-hint">15 秒无操作自动释放</span>
          </div>
          <div v-for="(row, index) in keyRows" :key="index">
            <button v-for="[code, name] in row" :key="code" type="button" :aria-label="code"
              @pointerdown.prevent @click="tapKey(scanCodes[code])">{{ name }}</button>
          </div>
        </div>
        <button v-if="canInput" type="button" class="keyboard-toggle" :class="{ open: keyboardOpen }"
          :aria-pressed="keyboardOpen" @pointerdown.prevent @click="toggleKeyboard">
          {{ keyboardOpen ? '收起键盘' : '键盘' }}
        </button>
      </template>
      <div v-if="state !== 'connected'" class="surface-overlay" role="status" aria-live="polite">
        <a-spin v-if="state === 'connecting'" />
        <!-- 仅展示有效的正数会话 ID，避免将后端零值显示为断开会话。 -->
        <span v-if="failureInfo?.failureClass === 'max_connections' || failureInfo?.actionRequired === 'cleanup_disconnected'">检测到原会话处于断开状态并占用连接数{{ Number(failureInfo?.disconnectedSessionId) > 0 ? `（会话 ${failureInfo.disconnectedSessionId}）` : '' }}</span>
        <span v-else>{{ refreshState === 'pending' ? '正在刷新画面…' : failureInfo?.error || message || '画面已暂停' }}</span>
        <span v-if="state === 'disconnected'">画面订阅正在重连 · 第 {{ retryCount }} 次 · {{ Math.ceil(nextRetryInMs / 1000) }} 秒后重试</span>
        <button v-if="state === 'disconnected'" type="button" @click.stop="stopRetry">停止重试</button>
        <button v-if="failureInfo?.failureClass === 'max_connections' || failureInfo?.actionRequired === 'cleanup_disconnected'" type="button" @click.stop="cleanupAndReconnect">清理断开会话并重连</button>
        <button v-else-if="state === 'failed' || state === 'disconnected' || state === 'stopped'" type="button" data-picture-refresh @click.stop="state === 'stopped' ? startSession() : refreshPicture()">{{ state === 'stopped' ? '重新启动连接' : '手动重连' }}</button>
      </div>
      <div v-else-if="refreshState === 'done'" class="refresh-feedback" role="status">{{ label || profileId }} · 已刷新</div>
    </div>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useDesktopStream } from './useDesktopStream'
import { apiMethods } from '@/utils/api'
import { message as toast } from 'ant-design-vue'

const props = defineProps({
  profileId: { type: String, required: true },
  active: { type: Boolean, default: true },
  interactive: Boolean,
  label: { type: String, default: '' },
  canvasStyle: Object,
  beforeConnect: Function,
  refreshRequest: Number,
  autofocus: Boolean
})
const emit = defineEmits(['state-change', 'ready', 'refresh-consumed', 'cleanup-reconnect'])
const canvas = ref(null)
const root = ref(null)
const stage = ref(null)
const ime = ref(null)
const scale = ref('fit')
const scaleOptions = [{ label: '适应窗口', value: 'fit' }, { label: '原始尺寸', value: 'actual' }]
const keyboardOpen = ref(false)
// 组合键菜单仅属于当前桌面根节点，避免全屏时被裁切或挂到全屏层外。
const shortcutMenuOpen = ref(false)
const shortcutItems = [
  { key: 'altTab', label: '切换窗口 (Alt+Tab)' }, { key: 'altShiftTab', label: '反向切换 (Alt+Shift+Tab)' },
  { key: 'altF4', label: '关闭窗口 (Alt+F4)' }, { key: 'taskManager', label: '任务管理器 (Ctrl+Shift+Esc)' },
  { key: 'showDesktop', label: '显示桌面 (Win+D)' }, { key: 'taskView', label: '任务视图 (Win+Tab)' },
  { key: 'startMenu', label: '开始菜单 (Win)' }, { key: 'runDialog', label: '运行 (Win+R)' },
  { key: 'fileExplorer', label: '资源管理器 (Win+E)' }
]
// 修饰键扫描码与远端协议保持一致；锁定期间普通按键不会清除这些状态。
const modifiers = [
  { code: 'ControlLeft', scanCode: 0x1D, label: 'Ctrl' }, { code: 'AltLeft', scanCode: 0x38, label: 'Alt' },
  { code: 'ShiftLeft', scanCode: 0x2A, label: 'Shift' }, { code: 'MetaLeft', scanCode: 0xE05B, label: 'Win' }
]
const lockedModifiers = ref(new Set())
let modifierTimer
const inset = ref(0)
const heldKeys = new Map()
const heldButtons = new Set()
const buttonMasks = [1, 4, 2, 8, 16]
let pointerId = null
let point = { x: 0, y: 0 }
let moveFrame = 0
let insetFrame = 0
let compositionTimer
let composing = false
let committed = ''
const sentinel = '\u200B'
const { state, message, refreshState, nextRetryInMs, retryCount, failureInfo, stopRetry, refreshPicture, startSession, send } = useDesktopStream(props, canvas, resetInput,
  (width, height) => emit('ready', { width, height }), request => emit('refresh-consumed', request))
const canInput = computed(() => props.interactive && props.active && state.value === 'connected')
async function cleanupAndReconnect() {
  emit('cleanup-reconnect', props.profileId)
  try {
    await apiMethods.oneRemoteCleanupDisconnected(props.profileId, true)
    toast.success('已提交清理并重连')
    await refreshPicture()
  } catch (error) {
    toast.error(error?.error || error?.message || '清理断开会话失败')
  }
}
watch(state, value => emit('state-change', value), { immediate: true, flush: 'sync' })
watch(canInput, enabled => {
  if (!enabled) {
    resetInput()
    if (document.activeElement === canvas.value) canvas.value?.blur()
  }
}, { flush: 'sync' })
watch(canInput, enabled => {
  if (enabled && props.autofocus && document.activeElement === document.body && document.hasFocus()) {
    canvas.value?.focus({ preventScroll: true })
  }
}, { flush: 'post' })
defineExpose({ refreshPicture, startSession })

const scanCodes = {
  Escape: 0x01, Digit1: 0x02, Digit2: 0x03, Digit3: 0x04, Digit4: 0x05, Digit5: 0x06,
  Digit6: 0x07, Digit7: 0x08, Digit8: 0x09, Digit9: 0x0A, Digit0: 0x0B,
  Minus: 0x0C, Equal: 0x0D, Backspace: 0x0E, Tab: 0x0F,
  KeyQ: 0x10, KeyW: 0x11, KeyE: 0x12, KeyR: 0x13, KeyT: 0x14, KeyY: 0x15,
  KeyU: 0x16, KeyI: 0x17, KeyO: 0x18, KeyP: 0x19, BracketLeft: 0x1A, BracketRight: 0x1B,
  Enter: 0x1C, ControlLeft: 0x1D, KeyA: 0x1E, KeyS: 0x1F, KeyD: 0x20, KeyF: 0x21,
  KeyG: 0x22, KeyH: 0x23, KeyJ: 0x24, KeyK: 0x25, KeyL: 0x26,
  Semicolon: 0x27, Quote: 0x28, Backquote: 0x29, ShiftLeft: 0x2A, Backslash: 0x2B,
  KeyZ: 0x2C, KeyX: 0x2D, KeyC: 0x2E, KeyV: 0x2F, KeyB: 0x30, KeyN: 0x31, KeyM: 0x32,
  Comma: 0x33, Period: 0x34, Slash: 0x35, ShiftRight: 0x36, NumpadMultiply: 0x37,
  AltLeft: 0x38, Space: 0x39, CapsLock: 0x3A,
  F1: 0x3B, F2: 0x3C, F3: 0x3D, F4: 0x3E, F5: 0x3F, F6: 0x40, F7: 0x41, F8: 0x42,
  F9: 0x43, F10: 0x44, NumLock: 0x45, ScrollLock: 0x46, Numpad7: 0x47, Numpad8: 0x48,
  Numpad9: 0x49, NumpadSubtract: 0x4A, Numpad4: 0x4B, Numpad5: 0x4C, Numpad6: 0x4D,
  NumpadAdd: 0x4E, Numpad1: 0x4F, Numpad2: 0x50, Numpad3: 0x51, Numpad0: 0x52,
  NumpadDecimal: 0x53, F11: 0x57, F12: 0x58, NumpadEnter: 0xE01C, ControlRight: 0xE01D,
  NumpadDivide: 0xE035, AltRight: 0xE038, Home: 0xE047, ArrowUp: 0xE048, PageUp: 0xE049,
  ArrowLeft: 0xE04B, ArrowRight: 0xE04D, End: 0xE04F, ArrowDown: 0xE050, PageDown: 0xE051,
  Insert: 0xE052, Delete: 0xE053, MetaLeft: 0xE05B, MetaRight: 0xE05C, ContextMenu: 0xE05D
}
const functionKeys = Array.from({ length: 12 }, (_, index) => [`F${index + 1}`, `F${index + 1}`])
const keyRows = [functionKeys.slice(0, 6), functionKeys.slice(6), [
  ['Escape', 'Esc'], ['Tab', 'Tab'], ['Backspace', '⌫'], ['ArrowLeft', '←'],
  ['ArrowUp', '↑'], ['ArrowDown', '↓'], ['ArrowRight', '→'], ['Enter', '↵']
]]
const imeControlKeys = new Set([...keyRows.flat().map(([code]) => code),
  'NumpadEnter', 'Delete', 'Home', 'End', 'PageUp', 'PageDown'])

function input(payload) {
  return canInput.value && !document.hidden && send(payload)
}
function shortcut(shortcutName) {
  if (!canInput.value) return
  if (input({ type: 'shortcut', shortcut: shortcutName })) canvas.value?.focus({ preventScroll: true })
  shortcutMenuOpen.value = false
}
// 菜单项统一走受控快捷键入口，并刷新锁定修饰键的闲置计时。
function runMenuShortcut(name) { touchModifiers(); shortcut(name) }
function touchModifiers() {
  clearTimeout(modifierTimer)
  if (lockedModifiers.value.size) modifierTimer = setTimeout(releaseModifiers, 15000)
}
// 释放函数同时处理状态与远端 keyUp，作为所有清理路径的共同出口。
function releaseModifiers() {
  clearTimeout(modifierTimer)
  modifierTimer = undefined
  for (const code of lockedModifiers.value) {
    const scanCode = heldKeys.get(code)
    if (scanCode) send({ type: 'keyUp', scanCode })
    heldKeys.delete(code)
  }
  lockedModifiers.value = new Set()
}
function toggleModifier(modifier) {
  if (!canInput.value) return
  if (lockedModifiers.value.has(modifier.code)) {
    lockedModifiers.value.delete(modifier.code)
    send({ type: 'keyUp', scanCode: heldKeys.get(modifier.code) || modifier.scanCode })
    heldKeys.delete(modifier.code)
    lockedModifiers.value = new Set(lockedModifiers.value)
    touchModifiers()
    return
  }
  if (input({ type: 'keyDown', scanCode: modifier.scanCode })) {
    heldKeys.set(modifier.code, modifier.scanCode)
    lockedModifiers.value = new Set([...lockedModifiers.value, modifier.code])
    touchModifiers()
  }
}
function tapKey(scanCode) {
  if (input({ type: 'keyDown', scanCode })) input({ type: 'keyUp', scanCode })
  touchModifiers()
}
function keyDown(event) {
  const scanCode = scanCodes[event.code]
  if (!canInput.value || !scanCode) return
  event.preventDefault()
  touchModifiers()
  if (lockedModifiers.value.has(event.code)) return
  if (!event.repeat && !heldKeys.has(event.code) && input({ type: 'keyDown', scanCode })) {
    heldKeys.set(event.code, scanCode)
  }
}
function keyUp(event) {
  const scanCode = heldKeys.get(event.code)
  if (!scanCode) return
  event.preventDefault()
  heldKeys.delete(event.code)
  input({ type: 'keyUp', scanCode })
  if (lockedModifiers.value.has(event.code)) {
    lockedModifiers.value.delete(event.code)
    lockedModifiers.value = new Set(lockedModifiers.value)
    touchModifiers()
  }
}
function pointerPoint(event) {
  const target = canvas.value
  const rect = target.getBoundingClientRect()
  return {
    x: Math.max(0, Math.min(target.width - 1, Math.floor((event.clientX - rect.left) * target.width / rect.width))),
    y: Math.max(0, Math.min(target.height - 1, Math.floor((event.clientY - rect.top) * target.height / rect.height)))
  }
}
function pointerDown(event) {
  if (!canInput.value || !event.isPrimary || event.button < 0) return
  if (!keyboardOpen.value) canvas.value.focus({ preventScroll: true })
  shortcutMenuOpen.value = false
  point = pointerPoint(event)
  if (!input({ type: 'mouseDown', button: event.button, ...point })) return
  heldButtons.add(event.button)
  pointerId = event.pointerId
  canvas.value.setPointerCapture(pointerId)
  event.preventDefault()
}
function pointerMove(event) {
  if (!canInput.value || !event.isPrimary) return
  point = pointerPoint(event)
  if (pointerId === event.pointerId && Number.isInteger(event.buttons) && buttonMasks[event.button]) {
    const button = event.button
    const down = Boolean(event.buttons & buttonMasks[button])
    if (down && !heldButtons.has(button) && input({ type: 'mouseDown', button, ...point })) heldButtons.add(button)
    if (!down && heldButtons.delete(button)) input({ type: 'mouseUp', button, ...point })
  }
  if (moveFrame) return
  moveFrame = requestAnimationFrame(() => {
    moveFrame = 0
    input({ type: 'mouseMove', ...point })
  })
}
function pointerUp(event) {
  if (pointerId !== event.pointerId) return
  point = pointerPoint(event)
  releasePointer()
  event.preventDefault()
}
function lostCapture(event) {
  if (pointerId === event.pointerId) resetInput()
}
function wheel(event) {
  if (!canInput.value) return
  event.preventDefault()
  input({ type: 'wheel', delta: Math.max(-10, Math.min(10, -event.deltaY / 100)) })
}
function releasePointer() {
  cancelAnimationFrame(moveFrame)
  moveFrame = 0
  for (const button of heldButtons) send({ type: 'mouseUp', button, ...point })
  heldButtons.clear()
  const previous = pointerId
  pointerId = null
  if (previous !== null && canvas.value?.hasPointerCapture(previous)) canvas.value.releasePointerCapture(previous)
}
function resetInput() {
  // 失焦、结束控制、隐藏标签页及卸载时统一释放所有可能残留的键。
  clearTimeout(modifierTimer)
  modifierTimer = undefined
  for (const scanCode of heldKeys.values()) send({ type: 'keyUp', scanCode })
  heldKeys.clear()
  lockedModifiers.value = new Set()
  shortcutMenuOpen.value = false
  releasePointer()
  clearTimeout(compositionTimer)
  cancelAnimationFrame(insetFrame)
  insetFrame = 0
  committed = ''
  composing = false
  keyboardOpen.value = false
  inset.value = 0
  if (ime.value) {
    ime.value.value = ''
    if (document.activeElement === ime.value) ime.value.blur()
  }
}
function onFocusOut(event) {
  if (event.target === canvas.value || !root.value?.contains(event.relatedTarget)) resetInput()
}

function sendText(value) {
  let chunk = []
  function flush() {
    if (chunk.length) input({ type: 'text', text: chunk.join('') })
    chunk = []
  }
  for (const character of value.replace(/\r\n?/g, '\n')) {
    if (character === '\n' || character === '\t') {
      flush()
      tapKey(character === '\n' ? scanCodes.Enter : scanCodes.Tab)
    } else {
      chunk.push(character)
      if (chunk.length === 128) flush()
    }
  }
  flush()
}
function resetText() {
  clearTimeout(compositionTimer)
  committed = ''
  if (ime.value) {
    ime.value.value = sentinel
    ime.value.setSelectionRange(1, 1)
  }
}
function imeValue() {
  const value = ime.value?.value || ''
  return value.startsWith(sentinel) ? value.slice(1) : value
}
function updateInset() {
  if (!keyboardOpen.value || !window.visualViewport || !stage.value) return
  const { height, offsetTop } = window.visualViewport
  const covered = stage.value.getBoundingClientRect().bottom - height - offsetTop
  inset.value = Math.max(0, Math.min(covered, stage.value.clientHeight - 190))
}
function toggleKeyboard() {
  if (keyboardOpen.value) {
    releaseModifiers()
    keyboardOpen.value = false
    inset.value = 0
    resetText()
    return
  }
  if (!canInput.value || !ime.value) return
  ime.value.focus({ preventScroll: true })
  keyboardOpen.value = true
  resetText()
  navigator.virtualKeyboard?.show?.()
  insetFrame = requestAnimationFrame(updateInset)
}
function imeKey(event) {
  if (!keyboardOpen.value || composing || event.isComposing || event.keyCode === 229) return
  // 锁定修饰键时，将物理键盘的有效扫描码按组合键发送到远端。
  const scanCode = scanCodes[event.code]
  const isModifier = modifiers.some(modifier => modifier.code === event.code)
  if (lockedModifiers.value.has(event.code)) {
    event.preventDefault()
    touchModifiers()
    return
  }
  const code = [event.code, event.key].find(key => imeControlKeys.has(key))
    || (lockedModifiers.value.size > 0 && scanCode && !isModifier ? event.code : null)
  if (!code) return
  event.preventDefault()
  sendText(committed || imeValue())
  resetText()
  tapKey(scanCode || scanCodes[code])
}
const editKeys = {
  deleteContentBackward: 'Backspace', deleteContentForward: 'Delete', insertLineBreak: 'Enter', insertParagraph: 'Enter'
}
function beforeInput(event) {
  if (!keyboardOpen.value || composing || event.isComposing || !event.cancelable) return
  const key = editKeys[event.inputType]
  if (key) {
    event.preventDefault()
    sendText(committed || imeValue())
    tapKey(scanCodes[key])
  } else if (event.data && event.inputType?.startsWith('insert')) {
    event.preventDefault()
    sendText(event.data)
  } else return
  resetText()
}
function imeInput(event) {
  if (!keyboardOpen.value || composing || event.isComposing) return
  const text = committed || imeValue()
  if (text) sendText(text)
  else if (editKeys[event.inputType]) tapKey(scanCodes[editKeys[event.inputType]])
  resetText()
}
function startComposition() {
  if (!keyboardOpen.value) return
  clearTimeout(compositionTimer)
  committed = ''
  composing = true
}
function endComposition(event) {
  if (!keyboardOpen.value || !composing) return
  composing = false
  committed = event.data || imeValue()
  compositionTimer = setTimeout(() => {
    if (keyboardOpen.value) {
      sendText(committed)
      resetText()
    }
  }, 0)
}

watch(canInput, (enabled, _, onCleanup) => {
  if (!enabled) return
  window.addEventListener('blur', resetInput)
  window.addEventListener('resize', updateInset)
  window.visualViewport?.addEventListener('resize', updateInset)
  window.visualViewport?.addEventListener('scroll', updateInset)
  onCleanup(() => {
    window.removeEventListener('blur', resetInput)
    window.removeEventListener('resize', updateInset)
    window.visualViewport?.removeEventListener('resize', updateInset)
    window.visualViewport?.removeEventListener('scroll', updateInset)
  })
}, { flush: 'sync' })
onBeforeUnmount(resetInput)
</script>

<style scoped>
.desktop-surface { display: flex; flex-direction: column; width: 100%; height: 100%; min-width: 0; min-height: 0; color: #d8dfe6; background: #050607; }
.surface-tools { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; padding: 4px 8px; background: #181d22; }
.shortcut-menu { position: relative; }
.shortcut-menu-list { position: absolute; z-index: 20; top: calc(100% + 4px); left: 0; display: grid; min-width: 230px; padding: 4px; gap: 2px; background: #181d22; border: 1px solid #505b65; border-radius: 6px; box-shadow: 0 8px 24px #0008; }
.shortcut-menu-list button { text-align: left; white-space: nowrap; }
.desktop-surface button { padding: 4px 8px; border: 1px solid #505b65; border-radius: 4px; color: inherit; background: #293139; cursor: pointer; }
.desktop-surface button:disabled { opacity: .55; cursor: default; }
.surface-stage { position: relative; flex: 1; min-height: 0; min-width: 0; overflow: hidden; }
.surface-scroll, .surface-overlay { position: absolute; inset: 0; overflow: auto; }
.surface-scroll.fit { display: flex; align-items: center; justify-content: center; overflow: hidden; }
.surface-scroll canvas { display: block; width: auto; height: auto; pointer-events: none; }
.surface-scroll.fit canvas { max-width: 100%; max-height: 100%; object-fit: contain; flex: none; }
.surface-scroll .controlling { pointer-events: auto; touch-action: none; }
.surface-ime { position: absolute; bottom: 8px; right: 8px; width: 1px; height: 1px; padding: 0; border: 0; opacity: .01; font-size: 16px; pointer-events: none; }
.keyboard-toggle, .surface-keys { position: absolute; right: max(8px, env(safe-area-inset-right)); bottom: calc(max(8px, env(safe-area-inset-bottom)) + var(--inset)); }
.keyboard-toggle.open { margin-bottom: 128px; }
.surface-keys { display: grid; gap: 4px; padding: 5px; width: min(360px, calc(100% - 16px)); box-sizing: border-box; background: #181d22; border-radius: 6px; }
.surface-keys > div { display: flex; gap: 3px; }
.surface-keys .modifier-row { flex-wrap: wrap; align-items: center; }
.surface-keys .modifier-row button.locked { color: #fff; background: #1677ff; border-color: #69a7ff; box-shadow: 0 0 0 2px #1677ff55; }
.modifier-hint { font-size: 11px; opacity: .75; }
.surface-keys button { flex: 1; min-width: 0; padding: 0; height: 34px; font-size: 12px; }
.surface-overlay { display: flex; flex-direction: column; justify-content: center; align-items: center; gap: 8px; text-align: center; padding: 8px; background: rgba(5,6,7,.88); }
.refresh-feedback { position: absolute; top: 8px; left: 8px; max-width: calc(100% - 16px); padding: 3px 8px; border-radius: 4px; color: #d7f7e4; background: #203b30; font-size: 12px; overflow-wrap: anywhere; pointer-events: none; }
</style>

<style>
/* 远程容器留白使用深色底，玻璃工具栏不改变画布内容的颜色。 */
html[data-theme="dark"] .desktop-surface {
  color: var(--abgi-text);
  background: var(--abgi-surface-solid);
}
html[data-theme="dark"] .desktop-surface .surface-tools {
  background: var(--abgi-surface);
  backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .desktop-surface button {
  color: var(--abgi-text);
  background: var(--abgi-surface-2);
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"] .desktop-surface .surface-overlay {
  color: var(--abgi-text);
  background: var(--abgi-surface-solid);
}
html[data-theme="dark"] .desktop-surface .refresh-feedback {
  color: var(--abgi-success);
  background: var(--abgi-surface-2);
}
/* 悬浮键盘保持实色可读，比例选择和展开状态采用蓝色高亮。 */
html[data-theme="dark"] .desktop-surface .surface-keys {
  background: var(--abgi-surface-solid);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .desktop-surface .shortcut-menu-list {
  background: var(--abgi-surface-solid);
  border-color: var(--abgi-field-border);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .desktop-surface .surface-keys .modifier-row button.locked {
  color: var(--abgi-accent-text);
  background: var(--abgi-accent);
  border-color: var(--abgi-accent);
}
html[data-theme="dark"] .desktop-surface button:not(:disabled):hover {
  color: var(--abgi-accent-text);
  background: var(--abgi-surface-hover);
  border-color: var(--abgi-accent);
}
html[data-theme="dark"] .desktop-surface .ant-segmented {
  color: var(--abgi-text-secondary);
  background: var(--abgi-field);
}
html[data-theme="dark"] .desktop-surface :is(.ant-segmented-item-selected, .ant-segmented-thumb, .keyboard-toggle[aria-pressed="true"]) {
  color: var(--abgi-accent-text);
  background: var(--abgi-accent-soft);
  border-color: var(--abgi-accent);
}
</style>
