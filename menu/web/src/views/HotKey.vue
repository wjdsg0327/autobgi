<template>
  <div class="hotkey-page">
    <header class="page-header">
      <button class="nav-btn" @click="goHome">🏠 返回首页</button>
      <div class="title-wrap">
        <h1 class="page-title">BGI快捷键</h1>
      </div>
      <button class="nav-btn" :disabled="loading" @click="loadHotKeys">
        {{ loading ? '加载中...' : '🔄 刷新' }}
      </button>
    </header>

    <div class="content">
      <!-- 左侧保留遥控器，方便直接触发系统快捷键。 -->
      <section class="remote-panel">
        <div class="panel-heading">
          <div>
            <span class="section-kicker">QUICK ACTIONS</span>
            <h2>快速操作</h2>
          </div>
          <span class="status-badge" :class="{ ready: allItems.length > 0 && !lastError }">
            <span class="status-dot"></span>
            {{ screenText }}
          </span>
        </div>

        <div class="remote-screen">
          <div class="screen-row">
            <span class="screen-label">当前状态</span>
            <strong class="screen-value">{{ pressingKey ? `发送：${pressingKey}` : screenText }}</strong>
          </div>
          <div class="screen-meta">
            <span>系统快捷键 <b>{{ configuredCount }}/{{ allItems.length }}</b></span>
            <span>自定义快捷键 <b>{{ customShortcuts.length }}</b></span>
          </div>
        </div>

        <div class="remote">
          <div class="top-row">
            <button
              class="btn-circle power-btn"
              :class="{ active: pressingKey === mainButtons.power.key }"
              :title="buttonTitle(mainButtons.power)"
              :disabled="!mainButtons.power.key || pressing"
              @click="press(mainButtons.power.key)"
            >
              <span class="icon">⏻</span>
              <span class="txt">
                <span class="name">{{ mainButtons.power.name }}</span>
                <span class="key">{{ mainButtons.power.key || '未配置' }}</span>
              </span>
            </button>
          </div>

          <button
            class="btn-pill primary"
            :class="{ active: pressingKey === mainButtons.oneLong.key }"
            :title="buttonTitle(mainButtons.oneLong)"
            :disabled="!mainButtons.oneLong.key || pressing"
            @click="press(mainButtons.oneLong.key)"
          >
            <span class="pill-name">{{ mainButtons.oneLong.name }}</span>
            <span class="pill-key">{{ mainButtons.oneLong.key || '未配置' }}</span>
          </button>

          <div class="dpad">
            <div class="dpad-grid">
              <div></div>
              <button
                class="btn-circle"
                :class="{ active: pressingKey === mainButtons.logToggle.key }"
                :title="buttonTitle(mainButtons.logToggle)"
                :disabled="!mainButtons.logToggle.key || pressing"
                @click="press(mainButtons.logToggle.key)"
              >
                <span class="icon">▣</span>
                <span class="small-name">{{ mainButtons.logToggle.name }}</span>
              </button>
              <div></div>

              <button
                class="btn-circle"
                :class="{ active: pressingKey === mainButtons.pauseTask.key }"
                :title="buttonTitle(mainButtons.pauseTask)"
                :disabled="!mainButtons.pauseTask.key || pressing"
                @click="press(mainButtons.pauseTask.key)"
              >
                <span class="icon">Ⅱ</span>
                <span class="small-name">{{ mainButtons.pauseTask.name }}</span>
              </button>

              <button
                class="btn-circle center danger"
                :class="{ active: pressingKey === mainButtons.stopTask.key }"
                :title="buttonTitle(mainButtons.stopTask)"
                :disabled="!mainButtons.stopTask.key || pressing"
                @click="press(mainButtons.stopTask.key)"
              >
                <span class="icon">■</span>
                <span class="small-name">{{ mainButtons.stopTask.name }}</span>
              </button>

              <button
                class="btn-circle"
                :class="{ active: pressingKey === mainButtons.screenshot.key }"
                :title="buttonTitle(mainButtons.screenshot)"
                :disabled="!mainButtons.screenshot.key || pressing"
                @click="press(mainButtons.screenshot.key)"
              >
                <span class="icon">▧</span>
                <span class="small-name">{{ mainButtons.screenshot.name }}</span>
              </button>

              <div></div>
              <button
                class="btn-circle"
                :class="{ active: pressingKey === mainButtons.extra.key }"
                :title="buttonTitle(mainButtons.extra)"
                :disabled="!mainButtons.extra.key || pressing"
                @click="press(mainButtons.extra.key)"
              >
                <span class="icon">✦</span>
                <span class="small-name">{{ mainButtons.extra.name }}</span>
              </button>
              <div></div>
            </div>
          </div>
        </div>
        <p class="panel-tip">点击按钮会向当前桌面发送对应按键。按键为空时请到 BetterGI 配置中设置。</p>
      </section>

      <!-- 右侧集中展示系统快捷键，并提供搜索与发送入口。 -->
      <section class="list-panel">
        <div class="panel-heading">
          <div>
            <span class="section-kicker">KEYBOARD LIBRARY</span>
            <h2>快捷键列表</h2>
          </div>
          <span class="count-badge">{{ filteredItems.length }} 项</span>
        </div>

        <label class="search-box">
          <span class="search-icon">⌕</span>
          <input v-model.trim="searchText" type="search" placeholder="搜索动作名称或按键" aria-label="搜索快捷键" />
          <button v-if="searchText" type="button" title="清除搜索" @click="searchText = ''">×</button>
        </label>

        <div class="list-toolbar">
          <div>
            <strong>系统快捷键</strong>
            <span>来自 BetterGI 当前配置</span>
          </div>
          <span v-if="lastError" class="error-text">{{ lastError }}</span>
        </div>

        <div v-if="loading" class="list-state">
          <span class="loader"></span>
          正在读取快捷键配置...
        </div>
        <div v-else-if="filteredItems.length === 0" class="list-state empty-state">
          <strong>{{ allItems.length ? '没有匹配的快捷键' : '暂时没有读取到快捷键' }}</strong>
          <span>{{ allItems.length ? '换个关键词试试。' : '请确认 BetterGI 已启动并重新刷新。' }}</span>
        </div>
        <div v-else class="shortcut-list">
          <article v-for="item in filteredItems" :key="item.action" class="shortcut-card">
            <span class="shortcut-icon">{{ iconFor(item.action) }}</span>
            <div class="shortcut-info">
              <strong>{{ item.action }}</strong>
              <span>系统快捷键</span>
            </div>
            <kbd :class="{ empty: !item.key }">{{ item.key || '未配置' }}</kbd>
            <button
              class="send-btn"
              :disabled="!item.key || pressing"
              :class="{ active: pressingKey === item.key }"
              @click="press(item.key)"
            >
              {{ pressingKey === item.key ? '发送中' : '发送' }}
            </button>
          </article>
        </div>

        <!-- 用户快捷键区域复用已有接口，支持新增、编辑、发送和删除。 -->
        <div class="custom-divider">
          <div>
            <strong>我的快捷键</strong>
            <span>保存常用按键，随时快速发送</span>
          </div>
          <span class="count-badge">{{ customShortcuts.length }} 项</span>
        </div>

        <div v-if="customLoading" class="list-state compact-state">
          <span class="loader"></span>
          正在读取自定义快捷键...
        </div>
        <div v-else-if="customShortcuts.length === 0" class="custom-empty">
          还没有自定义快捷键，使用下面的表单添加一个吧。
        </div>
        <div v-else class="custom-list">
          <article v-for="item in customShortcuts" :key="item.id" class="custom-card">
            <button class="custom-main" :disabled="pressing" @click="press(item.key)">
              <span class="custom-name">{{ item.name }}</span>
              <kbd>{{ item.key }}</kbd>
            </button>
            <div class="custom-actions">
              <button type="button" title="编辑快捷键" @click="editCustomShortcut(item)">编辑</button>
              <button type="button" title="删除快捷键" :disabled="customDeletingId === String(item.id)" @click="confirmDelete(item)">删除</button>
            </div>
          </article>
        </div>

        <form class="custom-form" @submit.prevent="saveCustomShortcut">
          <div class="form-heading">
            <strong>{{ editingShortcutId ? '编辑快捷键' : '新增快捷键' }}</strong>
            <button v-if="editingShortcutId" type="button" class="cancel-edit" @click="resetCustomForm">取消编辑</button>
          </div>
          <div class="form-fields">
            <input v-model.trim="shortcutForm.name" type="text" maxlength="128" placeholder="名称，例如：打开日志" autocomplete="off" aria-label="自定义快捷键名称" />
            <input v-model.trim="shortcutForm.key" type="text" maxlength="64" placeholder="按键，例如：Ctrl+Alt+L" autocomplete="off" aria-label="自定义快捷键按键" @keydown="captureShortcutKey" />
            <button type="submit" class="save-btn" :disabled="customSaving">{{ customSaving ? '保存中...' : (editingShortcutId ? '保存修改' : '保存') }}</button>
          </div>
          <p class="form-tip">点击按键输入框后直接按组合键即可自动填写；系统快捷键重复时会提示，但仍允许保存。</p>
          <p v-if="formConflict" class="conflict-tip">⚠ {{ formConflict }}</p>
        </form>
      </section>
    </div>
  </div>
</template>

<script setup>
// 页面逻辑负责读取配置、发送按键，以及维护用户自定义快捷键。
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Modal, message } from 'ant-design-vue'
import { apiMethods } from '@/utils/api'

const router = useRouter()

// 基础状态：分别记录系统配置、自定义配置和当前请求状态。
const loading = ref(false)
const customLoading = ref(false)
const customSaving = ref(false)
const customDeletingId = ref('')
const pressingKey = ref('')
const hotKeyMap = ref({})
const customShortcuts = ref([])
const searchText = ref('')
const lastError = ref('')
const editingShortcutId = ref('')
const shortcutForm = reactive({ name: '', key: '' })

// 统一动作名称格式，兼容旧配置中斜杠两侧空格不一致的情况。
const normalizeAction = (value) => String(value || '').replace(/\s+/g, '').replace(/／/g, '/')

// 统一按键格式，仅用于比较冲突，不改变发送给后端的原始按键文本。
const normalizeKey = (value) => String(value || '').replace(/\s+/g, '').toUpperCase()

// 将接口返回的快捷键映射成稳定、可排序的列表。
const allItems = computed(() => Object.entries(hotKeyMap.value || {})
  .map(([action, key]) => ({ action, key: String(key || '').trim() }))
  .sort((left, right) => left.action.localeCompare(right.action, 'zh-Hans-CN')))

// 根据搜索条件筛选动作名称和按键。
const filteredItems = computed(() => {
  const keyword = searchText.value.trim().toLowerCase()
  if (!keyword) return allItems.value
  return allItems.value.filter((item) => `${item.action} ${item.key}`.toLowerCase().includes(keyword))
})

// 统计已经配置了按键的系统动作数量。
const configuredCount = computed(() => allItems.value.filter((item) => item.key).length)

// 兼容后端 UserHotKeyShortcut 的大小写字段命名。
const normalizeCustomShortcuts = (list) => {
  if (!Array.isArray(list)) return []
  return list
    .map((item) => ({
      id: item?.id ?? item?.ID,
      name: String(item?.name || item?.Name || '').trim(),
      key: String(item?.key || item?.KeyValue || '').trim()
    }))
    .filter((item) => item.id !== undefined && item.id !== null && item.name && item.key)
}

// 按钮动作的图标仅用于快速识别，不参与业务逻辑。
const iconFor = (action) => {
  const normalized = normalizeAction(action)
  if (normalized.includes('启动停止BetterGI')) return '⏻'
  if (normalized.includes('启动停止一条龙')) return '◆'
  if (normalized.includes('停止当前脚本')) return '■'
  if (normalized.includes('暂停当前脚本')) return 'Ⅱ'
  if (normalized.includes('游戏截图')) return '▧'
  if (normalized.includes('日志与状态')) return '▣'
  return '⌨'
}

// 根据接口中的动作名称映射遥控器上的主要按钮。
const findByNorm = (normalizedName) => allItems.value.find((item) => normalizeAction(item.action) === normalizedName) || null
const mainButtons = computed(() => {
  const power = findByNorm(normalizeAction('启动停止BetterGI')) || { action: '启动停止BetterGI', key: '' }
  const oneLong = findByNorm(normalizeAction('启动停止一条龙')) || { action: '启动停止一条龙', key: '' }
  const logToggle = findByNorm(normalizeAction('日志与状态窗口展示开关')) || { action: '日志与状态窗口展示开关', key: '' }
  const stopTask = findByNorm(normalizeAction('停止当前脚本/独立任务')) || { action: '停止当前脚本/独立任务', key: '' }
  const pauseTask = findByNorm(normalizeAction('暂停当前脚本/独立任务')) || { action: '暂停当前脚本/独立任务', key: '' }
  const screenshot = findByNorm(normalizeAction('游戏截图')) || { action: '游戏截图', key: '' }
  const used = new Set([power.action, oneLong.action, logToggle.action, stopTask.action, pauseTask.action, screenshot.action])
  const extra = allItems.value.find((item) => !used.has(item.action)) || { action: '更多动作', key: '' }

  return {
    power: { name: power.action, key: power.key },
    oneLong: { name: oneLong.action, key: oneLong.key },
    logToggle: { name: logToggle.action, key: logToggle.key },
    stopTask: { name: stopTask.action, key: stopTask.key },
    pauseTask: { name: pauseTask.action, key: pauseTask.key },
    screenshot: { name: screenshot.action, key: screenshot.key },
    extra: { name: extra.action, key: extra.key }
  }
})

const pressing = computed(() => Boolean(pressingKey.value))
const screenText = computed(() => {
  if (pressingKey.value) return `正在发送：${pressingKey.value}`
  if (loading.value) return '加载中...'
  if (lastError.value) return '读取失败'
  if (allItems.value.length === 0) return '暂无配置'
  return '已就绪'
})

// 计算当前表单按键与系统或其他自定义按键的冲突提示。
const formConflict = computed(() => {
  const normalized = normalizeKey(shortcutForm.key)
  if (!normalized) return ''
  const systemItem = allItems.value.find((item) => normalizeKey(item.key) === normalized)
  if (systemItem) return `按键“${shortcutForm.key}”与系统快捷键“${systemItem.action}”相同。`
  const customItem = customShortcuts.value.find((item) => normalizeKey(item.key) === normalized && String(item.id) !== String(editingShortcutId.value))
  return customItem ? `按键“${shortcutForm.key}”与自定义快捷键“${customItem.name}”相同。` : ''
})

// 读取 BetterGI 系统快捷键。
const loadHotKeys = async () => {
  loading.value = true
  lastError.value = ''
  try {
    const response = await apiMethods.hotKeyQuery()
    const data = response?.data
    hotKeyMap.value = data && typeof data === 'object' && !Array.isArray(data) ? data : {}
  } catch (error) {
    lastError.value = error?.error || error?.message || '快捷键配置读取失败'
    hotKeyMap.value = {}
    message.error(lastError.value)
  } finally {
    loading.value = false
  }
}

// 读取当前用户保存的快捷键。
const loadCustomShortcuts = async () => {
  customLoading.value = true
  try {
    const response = await apiMethods.getUserHotKeyShortcuts()
    customShortcuts.value = normalizeCustomShortcuts(response?.data)
  } catch (error) {
    customShortcuts.value = []
    message.error(error?.error || error?.message || '自定义快捷键读取失败')
  } finally {
    customLoading.value = false
  }
}

// 同时刷新两个数据源，避免用户需要分别刷新系统和自定义快捷键。
const refreshAll = async () => {
  await Promise.all([loadHotKeys(), loadCustomShortcuts()])
  message.success('快捷键配置已刷新')
}

// 向当前桌面发送快捷键，并用按钮状态避免重复点击。
const press = async (key) => {
  const normalizedKey = String(key || '').trim()
  if (!normalizedKey) {
    message.warning('这个动作还没有配置按键')
    return
  }
  pressingKey.value = normalizedKey
  try {
    const response = await apiMethods.pressHotKey(normalizedKey)
    if (response?.status && response.status !== 'success') {
      message.warning(response?.message || '按键请求未确认')
      return
    }
    message.success(`已发送：${normalizedKey}`)
  } catch (error) {
    message.error(error?.error || error?.message || `按键失败：${normalizedKey}`)
  } finally {
    pressingKey.value = ''
  }
}

// 组合按钮标题同时展示动作名称和实际按键，方便悬停确认。
const buttonTitle = (button) => `${button.name}：${button.key || '未配置'}`

// 将浏览器键盘事件转换为 BetterGI 可以识别的组合键文本。
const captureShortcutKey = (event) => {
  const modifierKeys = ['Control', 'Shift', 'Alt', 'Meta']
  if (modifierKeys.includes(event.key)) {
    event.preventDefault()
    return
  }
  if (['Tab', 'CapsLock'].includes(event.key)) return

  const parts = []
  if (event.ctrlKey) parts.push('Ctrl')
  if (event.altKey) parts.push('Alt')
  if (event.shiftKey) parts.push('Shift')
  if (event.metaKey) parts.push('Meta')

  const keyNames = {
    ' ': 'Space',
    Escape: 'Esc',
    ArrowUp: 'Up',
    ArrowDown: 'Down',
    ArrowLeft: 'Left',
    ArrowRight: 'Right',
    PageUp: 'PageUp',
    PageDown: 'PageDown',
    Backspace: 'Backspace',
    Delete: 'Delete'
  }
  const keyName = keyNames[event.key] || (event.key.length === 1 ? event.key.toUpperCase() : event.key)
  shortcutForm.key = [...parts, keyName].join('+')
  event.preventDefault()
}

// 清空或取消当前自定义快捷键编辑状态。
const resetCustomForm = () => {
  editingShortcutId.value = ''
  shortcutForm.name = ''
  shortcutForm.key = ''
}

// 将已有自定义快捷键加载到表单中，保存时会转为更新请求。
const editCustomShortcut = (item) => {
  editingShortcutId.value = String(item.id)
  shortcutForm.name = item.name
  shortcutForm.key = item.key
}

// 保存新增或编辑后的自定义快捷键。
const saveCustomShortcut = async () => {
  const name = shortcutForm.name.trim()
  const key = shortcutForm.key.trim()
  if (!name || !key) {
    message.warning('请填写快捷键名称和按键')
    return
  }

  const wasEditing = Boolean(editingShortcutId.value)
  customSaving.value = true
  try {
    const payload = { name, key }
    if (wasEditing) payload.id = Number(editingShortcutId.value)
    await apiMethods.saveUserHotKeyShortcut(payload)
    await loadCustomShortcuts()
    resetCustomForm()
    message.success(wasEditing ? '快捷键已更新' : '快捷键已保存')
  } catch (error) {
    message.error(error?.error || error?.message || '快捷键保存失败')
  } finally {
    customSaving.value = false
  }
}

// 删除前二次确认，避免误触删除常用快捷键。
const confirmDelete = (item) => {
  Modal.confirm({
    title: '删除自定义快捷键',
    content: `确定删除“${item.name}”吗？`,
    okText: '删除',
    cancelText: '取消',
    okType: 'danger',
    onOk: () => deleteCustomShortcut(item)
  })
}

// 删除自定义快捷键并同步列表。
const deleteCustomShortcut = async (item) => {
  customDeletingId.value = String(item.id)
  try {
    await apiMethods.deleteUserHotKeyShortcut(item.id)
    if (String(editingShortcutId.value) === String(item.id)) resetCustomForm()
    await loadCustomShortcuts()
    message.success('快捷键已删除')
  } catch (error) {
    message.error(error?.error || error?.message || '快捷键删除失败')
  } finally {
    customDeletingId.value = ''
  }
}

// 返回首页，并保留原有路由行为。
const goHome = () => router.push('/')

// 页面首次进入时读取系统和用户快捷键。
onMounted(() => {
  loadHotKeys()
  loadCustomShortcuts()
})
</script>

<style scoped>
.hotkey-page {
  min-height: 100vh;
  padding: 20px;
  background: radial-gradient(circle at 20% 10%, rgba(255, 190, 230, 0.5), transparent 45%),
    radial-gradient(circle at 80% 30%, rgba(190, 220, 255, 0.55), transparent 50%),
    linear-gradient(180deg, #fff7fb 0%, #fff 35%, #f7fbff 100%);
}

.page-header {
  display: grid;
  grid-template-columns: 160px 1fr 160px;
  gap: 12px;
  align-items: center;
  margin-bottom: 18px;
}

.nav-btn {
  border: 0;
  border-radius: 14px;
  padding: 10px 14px;
  font-size: 14px;
  color: #5b2b46;
  background: rgba(255, 255, 255, 0.85);
  box-shadow: 0 10px 24px rgba(255, 102, 163, 0.15);
  cursor: pointer;
}

.nav-btn:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.title-wrap {
  text-align: center;
}

.page-title {
  margin: 0;
  font-size: 26px;
  color: #d63384;
  letter-spacing: 1px;
}

.page-subtitle {
  margin: 6px 0 0;
  font-size: 13px;
  color: rgba(120, 55, 85, 0.75);
}

.content { display: flex; justify-content: center; align-items: flex-start; gap: 18px; }

.remote {
  width: 100%;
  max-width: 420px;
  margin: 0 auto;
  border-radius: 40px;
  padding: 18px 16px 22px;
  background: linear-gradient(160deg, rgba(255, 255, 255, 0.86), rgba(250, 248, 255, 0.86));
  backdrop-filter: blur(10px);
  border: 1px solid rgba(255, 255, 255, 0.7);
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.8),
    0 22px 46px rgba(0, 0, 0, 0.08),
    0 8px 18px rgba(214, 51, 132, 0.12);
}

.remote-screen {
  border-radius: 16px;
  padding: 12px;
  background: linear-gradient(135deg, rgba(28, 28, 38, 0.95), rgba(25, 25, 35, 0.9));
  color: #e8e8ef;
  margin-bottom: 16px;
  border: 1px solid rgba(255, 255, 255, 0.06);
  box-shadow: inset 0 0 0 1px rgba(255, 255, 255, 0.04);
}

.screen-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  font-size: 13px;
  line-height: 1.4;
}

.screen-label {
  opacity: 0.75;
}

.screen-value {
  font-weight: 600;
}

.remote-body {
  display: grid;
  grid-template-rows: auto auto 1fr;
  gap: 14px;
}

.top-row {
  display: flex;
  justify-content: center;
}

.btn-circle {
  appearance: none;
  border: 0;
  width: 88px;
  height: 88px;
  border-radius: 50%;
  background: radial-gradient(circle at 30% 25%, #fff0f5 0%, #ffd6e7 30%, #ffc2dd 60%, #ffb3d6 100%);
  box-shadow:
    0 10px 24px rgba(255, 102, 163, 0.18),
    inset 0 2px 0 rgba(255, 255, 255, 0.8);
  cursor: pointer;
  display: inline-flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  color: #6b1f46;
  transition: transform 0.08s ease, box-shadow 0.12s ease, filter 0.12s ease;
}

.btn-circle .icon {
  font-size: 22px;
  line-height: 1;
}

.btn-circle .small-name {
  font-size: 11px;
  margin-top: 4px;
  opacity: 0.9;
  text-align: center;
  padding: 0 6px;
}

.btn-circle .txt {
  display: grid;
  place-items: center;
}
.btn-circle .name {
  font-weight: 700;
  font-size: 13px;
  margin-top: 4px;
}
.btn-circle .key {
  font-size: 11px;
  opacity: 0.8;
}

.btn-circle:active:not(:disabled),
.btn-circle.active {
  transform: translateY(1px) scale(0.98);
  box-shadow:
    0 6px 14px rgba(255, 102, 163, 0.16),
    inset 0 1px 0 rgba(255, 255, 255, 0.8);
  filter: brightness(0.98);
}

.power-btn {
  background: radial-gradient(circle at 35% 25%, #ffe9ef 0%, #ffc2d4 55%, #ffb3d0 75%, #ff9fc3 100%);
  color: #6b1f46;
}

.btn-pill {
  appearance: none;
  border: 0;
  padding: 12px 16px;
  border-radius: 999px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  background: linear-gradient(135deg, rgba(238, 240, 255, 0.96), rgba(255, 255, 255, 0.9));
  color: #2c1230;
  box-shadow: 0 12px 26px rgba(99, 102, 241, 0.16);
  border: 1px solid rgba(99, 102, 241, 0.2);
  cursor: pointer;
  transition: transform 0.08s ease, box-shadow 0.12s ease, filter 0.12s ease;
}

.btn-pill .pill-name {
  font-weight: 800;
}
.btn-pill .pill-key {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, 'Liberation Mono', 'Courier New', monospace;
  font-size: 12px;
  opacity: 0.75;
}

.btn-pill:active:not(:disabled),
.btn-pill.active {
  transform: translateY(1px) scale(0.99);
  box-shadow: 0 8px 18px rgba(99, 102, 241, 0.14);
  filter: brightness(0.98);
}

.btn-pill:disabled,
.btn-circle:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.dpad {
  padding: 10px 0 2px;
}
.dpad-grid {
  display: grid;
  grid-template-columns: 1fr 1fr 1fr;
  grid-template-rows: 1fr 1fr 1fr;
  gap: 12px;
  align-items: center;
  justify-items: center;
}
.dpad-grid .center {
  width: 110px;
  height: 110px;
  background: radial-gradient(circle at 30% 25%, #ffe9ef 0%, #ffd5df 55%, #ffc8d9 75%, #ffb3d0 100%);
  box-shadow:
    0 14px 28px rgba(255, 102, 163, 0.18),
    inset 0 2px 0 rgba(255, 255, 255, 0.85);
}

.danger {
  border: 1px solid rgba(255, 99, 132, 0.25);
  background: linear-gradient(135deg, rgba(255, 235, 240, 0.96), rgba(255, 255, 255, 0.9));
  color: #7a1331;
}

.mini-btn {
  width: 64px;
  border: 0;
  border-radius: 12px;
  padding: 6px 10px;
  background: linear-gradient(135deg, #ff99cc 0%, #ff66a3 100%);
  color: #fff;
  font-weight: 700;
  cursor: pointer;
}

.list-panel {
  border-radius: 24px;
  padding: 16px;
  background: rgba(255, 255, 255, 0.7);
  backdrop-filter: blur(12px);
  border: 1px solid rgba(255, 255, 255, 0.65);
  box-shadow: 0 18px 40px rgba(0, 0, 0, 0.08);
  overflow: hidden;
}

.panel-title {
  font-size: 16px;
  font-weight: 800;
  color: #d63384;
  margin-bottom: 12px;
}

.panel-loading,
.panel-empty {
  padding: 16px 0;
  color: rgba(44, 18, 48, 0.65);
}

.panel-table {
  border-radius: 16px;
  overflow: hidden;
  border: 1px solid rgba(255, 102, 163, 0.15);
}

.table-row {
  display: grid;
  grid-template-columns: 1fr 180px 90px;
  gap: 0;
  align-items: center;
  background: rgba(255, 255, 255, 0.85);
}

.table-row.header {
  background: rgba(255, 102, 163, 0.12);
  font-weight: 800;
}

.col {
  padding: 10px 12px;
  border-bottom: 1px solid rgba(0, 0, 0, 0.05);
}

.table-row:last-child .col {
  border-bottom: 0;
}

.col.key {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, 'Liberation Mono', 'Courier New', monospace;
}

.mini-btn {
  width: 64px;
  border: 0;
  border-radius: 12px;
  padding: 6px 10px;
  background: linear-gradient(135deg, #ff99cc 0%, #ff66a3 100%);
  color: #fff;
  font-weight: 700;
  cursor: pointer;
}

.mini-btn:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

@media (max-width: 980px) {
  .content { justify-content: center; }
  .page-header {
    grid-template-columns: 120px 1fr 120px;
  }
}

@media (max-width: 576px) {
  .hotkey-page {
    padding: 14px;
  }
  .page-header {
    grid-template-columns: 1fr;
  }
  .nav-btn {
    width: 100%;
  }
  .table-row { grid-template-columns: 1fr 120px 80px; }
}
/* 新版快捷键工作台的布局与状态样式。 */
.content {
  display: grid;
  grid-template-columns: minmax(320px, 0.86fr) minmax(460px, 1.14fr);
  max-width: 1380px;
  margin: 0 auto;
  align-items: start;
  gap: 22px;
}

.remote-panel,
.list-panel {
  min-width: 0;
  border: 1px solid rgba(255, 255, 255, 0.82);
  border-radius: 26px;
  background: rgba(255, 255, 255, 0.68);
  backdrop-filter: blur(16px);
  box-shadow: 0 22px 50px rgba(81, 47, 84, 0.1), inset 0 1px 0 rgba(255, 255, 255, 0.85);
}

.remote-panel {
  padding: 20px;
}

.list-panel {
  padding: 20px;
}

.panel-heading {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.panel-heading h2 {
  margin: 5px 0 0;
  color: #3d203b;
  font-size: 20px;
}

.section-kicker {
  color: #a6537d;
  font-size: 10px;
  font-weight: 800;
  letter-spacing: 0.16em;
}

.status-badge,
.count-badge {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 6px;
  border-radius: 999px;
  padding: 6px 10px;
  color: #8a5b75;
  background: rgba(238, 231, 242, 0.72);
  font-size: 12px;
  font-weight: 700;
}

.status-badge.ready {
  color: #28755e;
  background: rgba(222, 247, 237, 0.82);
}

.status-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #bd9bb2;
}

.status-badge.ready .status-dot {
  background: #36ad82;
  box-shadow: 0 0 0 4px rgba(54, 173, 130, 0.12);
}

.screen-main-line,
.screen-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.screen-value {
  overflow: hidden;
  color: #ffd5e8;
  font-size: 13px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.screen-meta {
  margin-top: 10px;
  color: rgba(232, 232, 239, 0.62);
  font-size: 11px;
}

.screen-meta b {
  color: #ffffff;
}

.panel-tip,
.form-tip {
  margin: 14px 3px 0;
  color: rgba(81, 51, 75, 0.58);
  font-size: 12px;
  line-height: 1.6;
}

.search-box {
  display: flex;
  align-items: center;
  gap: 8px;
  border: 1px solid rgba(199, 45, 118, 0.14);
  border-radius: 14px;
  padding: 0 12px;
  background: rgba(255, 255, 255, 0.8);
}

.search-box:focus-within {
  border-color: rgba(199, 45, 118, 0.42);
  box-shadow: 0 0 0 3px rgba(199, 45, 118, 0.08);
}

.search-icon {
  color: #c72d76;
  font-size: 21px;
}

.search-box input {
  width: 100%;
  border: 0;
  outline: 0;
  padding: 11px 0;
  color: #3d203b;
  background: transparent;
}

.search-box button,
.cancel-edit {
  border: 0;
  color: #a6537d;
  background: transparent;
  cursor: pointer;
}

.list-toolbar,
.custom-divider {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin: 18px 0 9px;
}

.list-toolbar strong,
.custom-divider strong {
  display: block;
  color: #3d203b;
  font-size: 14px;
}

.list-toolbar span,
.custom-divider span:not(.count-badge) {
  display: block;
  margin-top: 3px;
  color: rgba(81, 51, 75, 0.58);
  font-size: 11px;
}

.error-text {
  color: #ba426a !important;
  text-align: right;
}

.shortcut-list,
.custom-list {
  display: grid;
  gap: 8px;
}

.shortcut-card,
.custom-card {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 10px;
  border: 1px solid rgba(199, 45, 118, 0.1);
  border-radius: 14px;
  padding: 9px 10px;
  background: rgba(255, 255, 255, 0.74);
  transition: transform 0.14s ease, box-shadow 0.14s ease, border-color 0.14s ease;
}

.shortcut-card:hover,
.custom-card:hover {
  border-color: rgba(199, 45, 118, 0.24);
  box-shadow: 0 8px 18px rgba(90, 53, 99, 0.08);
  transform: translateY(-1px);
}

.shortcut-icon {
  display: grid;
  width: 34px;
  height: 34px;
  flex: none;
  place-items: center;
  border-radius: 11px;
  color: #b72f70;
  background: rgba(255, 221, 237, 0.72);
  font-size: 17px;
}

.shortcut-info {
  min-width: 0;
  flex: 1;
}

.shortcut-info strong,
.shortcut-info span {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.shortcut-info strong {
  color: #3d203b;
  font-size: 13px;
}

.shortcut-info span {
  margin-top: 3px;
  color: rgba(81, 51, 75, 0.52);
  font-size: 11px;
}

kbd.empty {
  color: rgba(81, 51, 75, 0.45);
  background: rgba(237, 232, 239, 0.72);
}

.send-btn,
.save-btn {
  flex: none;
  border: 0;
  border-radius: 10px;
  padding: 8px 11px;
  color: #ffffff;
  background: linear-gradient(135deg, #e34d91, #bd3278);
  box-shadow: 0 6px 14px rgba(189, 50, 120, 0.18);
  cursor: pointer;
  font-size: 12px;
  font-weight: 700;
}

.list-state,
.custom-empty {
  display: flex;
  min-height: 100px;
  align-items: center;
  justify-content: center;
  gap: 7px;
  border: 1px dashed rgba(165, 104, 139, 0.25);
  border-radius: 14px;
  color: rgba(81, 51, 75, 0.58);
  background: rgba(255, 255, 255, 0.38);
  flex-direction: column;
  font-size: 12px;
  text-align: center;
}

.compact-state {
  min-height: 70px;
  flex-direction: row;
}

.loader {
  width: 17px;
  height: 17px;
  border: 2px solid rgba(199, 45, 118, 0.18);
  border-top-color: #c72d76;
  border-radius: 50%;
  animation: hotkey-spin 0.8s linear infinite;
}

.custom-divider {
  margin-top: 23px;
  padding-top: 18px;
  border-top: 1px solid rgba(165, 104, 139, 0.16);
}

.custom-main {
  display: flex;
  min-width: 0;
  flex: 1;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  border: 0;
  padding: 5px 0;
  color: #3d203b;
  background: transparent;
  cursor: pointer;
  text-align: left;
}

.custom-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.custom-actions {
  display: flex;
  flex: none;
  gap: 3px;
}

.custom-actions button {
  border: 0;
  border-radius: 8px;
  padding: 7px 8px;
  color: #9a5b7a;
  background: transparent;
  cursor: pointer;
  font-size: 11px;
}

.custom-actions button:hover:not(:disabled) {
  color: #bd3278;
  background: rgba(255, 221, 237, 0.6);
}

.custom-form {
  margin-top: 13px;
  border: 1px solid rgba(99, 102, 241, 0.12);
  border-radius: 15px;
  padding: 13px;
  background: rgba(248, 247, 255, 0.68);
}

.form-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  color: #493b78;
  font-size: 13px;
}

.form-fields {
  display: grid;
  grid-template-columns: 1fr 1fr auto;
  gap: 8px;
  margin-top: 9px;
}

.form-fields input {
  min-width: 0;
  border: 1px solid rgba(99, 102, 241, 0.14);
  border-radius: 10px;
  outline: 0;
  padding: 9px 10px;
  color: #3d203b;
  background: rgba(255, 255, 255, 0.8);
}

.form-fields input:focus {
  border-color: rgba(199, 45, 118, 0.42);
  box-shadow: 0 0 0 3px rgba(199, 45, 118, 0.08);
}

.conflict-tip {
  margin: 7px 0 0;
  color: #a76424;
  font-size: 11px;
}

/* 小屏设备改为单列，保证快捷键文本不会挤压。 */
@media (max-width: 980px) {
  .content {
    grid-template-columns: minmax(300px, 0.9fr) minmax(390px, 1.1fr);
  }
}

@media (max-width: 760px) {
  .content {
    grid-template-columns: 1fr;
  }

  .page-header {
    grid-template-columns: 1fr;
  }

  .title-wrap {
    order: -1;
  }

  .nav-btn {
    width: 100%;
  }

  .screen-meta {
    align-items: flex-start;
    flex-direction: column;
    gap: 4px;
  }
}

@media (max-width: 520px) {
  .hotkey-page {
    padding: 14px;
  }

  .remote-panel,
  .list-panel {
    padding: 15px;
    border-radius: 21px;
  }

  .shortcut-card {
    flex-wrap: wrap;
  }

  .shortcut-card kbd {
    margin-left: 44px;
  }

  .shortcut-card .send-btn {
    margin-left: auto;
  }

  .form-fields {
    grid-template-columns: 1fr;
  }

  .save-btn {
    width: 100%;
  }
}

@keyframes hotkey-spin {
  to { transform: rotate(360deg); }
}

</style>

<style>
/* 暗夜主题：望月深海靛蓝玻璃配色，仅覆盖当前页面及弹窗的暗色样式。 */
html[data-theme="dark"] .hotkey-page {
  background: var(--abgi-bg-gradient, #141c30) !important;
}

html[data-theme="dark"] .hotkey-page .nav-btn,
html[data-theme="dark"] .hotkey-page .send-btn,
html[data-theme="dark"] .hotkey-page .save-btn {
  color: var(--abgi-text, #e3e9f6) !important;
  background: var(--abgi-accent, #1668dc) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .hotkey-page .page-title,
html[data-theme="dark"] .hotkey-page .panel-title,
html[data-theme="dark"] .hotkey-page .panel-heading h2,
html[data-theme="dark"] .hotkey-page .screen-value,
html[data-theme="dark"] .hotkey-page .search-icon,
html[data-theme="dark"] .hotkey-page .list-toolbar strong,
html[data-theme="dark"] .hotkey-page .custom-divider strong,
html[data-theme="dark"] .hotkey-page .error-text,
html[data-theme="dark"] .hotkey-page .shortcut-info strong,
html[data-theme="dark"] .hotkey-page .conflict-tip {
  color: var(--abgi-text, #e3e9f6) !important;
}

html[data-theme="dark"] .hotkey-page .page-subtitle,
html[data-theme="dark"] .hotkey-page .panel-loading,
html[data-theme="dark"] .hotkey-page .panel-empty,
html[data-theme="dark"] .hotkey-page .section-kicker,
html[data-theme="dark"] .hotkey-page .screen-meta,
html[data-theme="dark"] .hotkey-page .screen-meta b,
html[data-theme="dark"] .hotkey-page .panel-tip,
html[data-theme="dark"] .hotkey-page .form-tip,
html[data-theme="dark"] .hotkey-page .list-toolbar span,
html[data-theme="dark"] .hotkey-page .custom-divider span:not(.count-badge),
html[data-theme="dark"] .hotkey-page .shortcut-info span,
html[data-theme="dark"] .hotkey-page .form-heading {
  color: var(--abgi-text-secondary, #93a2c3) !important;
}

html[data-theme="dark"] .hotkey-page .remote,
html[data-theme="dark"] .hotkey-page .list-panel {
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52)) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  box-shadow: var(--abgi-shadow) !important;
  backdrop-filter: blur(12px) !important;
}

html[data-theme="dark"] .hotkey-page .remote-screen {
  background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important;
  color: var(--abgi-text, #e3e9f6) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .hotkey-page .btn-circle {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  box-shadow: none !important;
  color: var(--abgi-text, #e3e9f6) !important;
}

html[data-theme="dark"] .hotkey-page .btn-circle:active:not(:disabled),
html[data-theme="dark"] .hotkey-page .btn-circle.active,
html[data-theme="dark"] .hotkey-page .btn-pill:active:not(:disabled),
html[data-theme="dark"] .hotkey-page .btn-pill.active {
  box-shadow: none !important;
}

html[data-theme="dark"] .hotkey-page .power-btn,
html[data-theme="dark"] .hotkey-page .mini-btn {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}

html[data-theme="dark"] .hotkey-page .btn-pill {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  color: var(--abgi-text, #e3e9f6) !important;
  box-shadow: none !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
}

html[data-theme="dark"] .hotkey-page .dpad-grid .center {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .hotkey-page .danger {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}

html[data-theme="dark"] .hotkey-page .panel-table {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
}

html[data-theme="dark"] .hotkey-page .table-row,
html[data-theme="dark"] .hotkey-page .table-row.header {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
}

html[data-theme="dark"] .hotkey-page .col {
  border-bottom-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)) !important;
}

html[data-theme="dark"] .hotkey-page .remote-panel,
html[data-theme="dark"] .hotkey-page .list-panel {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52)) !important;
  box-shadow: var(--abgi-shadow) !important;
  backdrop-filter: blur(12px) !important;
}

html[data-theme="dark"] .hotkey-page .status-badge,
html[data-theme="dark"] .hotkey-page .count-badge,
html[data-theme="dark"] .hotkey-page .status-badge.ready,
html[data-theme="dark"] .hotkey-page .shortcut-icon,
html[data-theme="dark"] .hotkey-page .custom-actions button:hover:not(:disabled) {
  color: var(--abgi-text-muted, #6f81a8) !important;
  background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)) !important;
}

html[data-theme="dark"] .hotkey-page .status-dot {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
}

html[data-theme="dark"] .hotkey-page .status-badge.ready .status-dot {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .hotkey-page .search-box,
html[data-theme="dark"] .hotkey-page .shortcut-card,
html[data-theme="dark"] .hotkey-page .custom-card,
html[data-theme="dark"] .hotkey-page .custom-form {
  border-color: var(--abgi-field-border, #3a4f7e) !important;
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
}

html[data-theme="dark"] .hotkey-page .search-box:focus-within,
html[data-theme="dark"] .hotkey-page .shortcut-card:hover,
html[data-theme="dark"] .hotkey-page .custom-card:hover,
html[data-theme="dark"] .hotkey-page .form-fields input:focus {
  border-color: var(--abgi-accent, #1668dc) !important;
  box-shadow: 0 0 0 2px var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)) !important;
}

html[data-theme="dark"] .hotkey-page .search-box input,
html[data-theme="dark"] .hotkey-page .search-box button,
html[data-theme="dark"] .hotkey-page .cancel-edit,
html[data-theme="dark"] .hotkey-page .custom-main,
html[data-theme="dark"] .hotkey-page .custom-actions button {
  color: var(--abgi-text, #e3e9f6) !important;
  background: transparent !important;
}

html[data-theme="dark"] .hotkey-page kbd.empty {
  color: var(--abgi-text-secondary, #93a2c3) !important;
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
}

html[data-theme="dark"] .hotkey-page .list-state,
html[data-theme="dark"] .hotkey-page .custom-empty {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  color: var(--abgi-text-secondary, #93a2c3) !important;
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
}

html[data-theme="dark"] .hotkey-page .loader {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  border-top-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)) !important;
}

html[data-theme="dark"] .hotkey-page .custom-divider {
  border-top-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)) !important;
}

html[data-theme="dark"] .hotkey-page .form-fields input {
  border-color: var(--abgi-field-border, #3a4f7e) !important;
  color: var(--abgi-text, #e3e9f6) !important;
  background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important;
}

/* 暗夜主题：补齐组件内部文字、输入控件和禁用状态，覆盖原有内联颜色。 */
html[data-theme="dark"] .hotkey-page {
  color: var(--abgi-text, #e3e9f6);
  color-scheme: dark;
}
html[data-theme="dark"] .hotkey-page :is(h1, h2, h3, h4, .ant-card-head-title, .ant-typography, .ant-form-item-label > label, .ant-statistic-content, .ant-statistic-content-value) {
  color: var(--abgi-text, #e3e9f6) !important;
  text-shadow: none !important;
}
html[data-theme="dark"] .hotkey-page :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-input-number-input, .ant-select-selector, .ant-picker, .ant-picker-input > input) {
  background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important;
  border-color: var(--abgi-field-border, #3a4f7e) !important;
  color: var(--abgi-text, #e3e9f6) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] .hotkey-page :is(input, textarea)::placeholder {
  color: var(--abgi-text-muted, #6f81a8) !important;
}
html[data-theme="dark"] .hotkey-page :is(.ant-card, .ant-alert, .ant-collapse, .ant-collapse-content, .ant-upload-drag, .ant-tabs-tab, .ant-radio-button-wrapper, .ant-tag:where(:not([class*="ant-tag-"]):not([style*="background"]):not([style*="color"]))) {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}
html[data-theme="dark"] .hotkey-page :is(.ant-card-head, .ant-divider, .ant-list-item) {
  border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)) !important;
}
html[data-theme="dark"] .hotkey-page :is(.ant-alert-message, .ant-alert-description, .ant-checkbox-wrapper, .ant-radio-wrapper, .ant-select-selection-item, .ant-select-arrow, .ant-collapse-header, .ant-empty-description, .ant-tabs-tab-btn) {
  color: var(--abgi-text, #e3e9f6) !important;
}
html[data-theme="dark"] .hotkey-page :is(.ant-btn, .ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  border-color: var(--abgi-border-strong, rgba(160, 185, 235, 0.34)) !important;
  color: var(--abgi-text, #e3e9f6) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] .hotkey-page :is(.ant-btn, button):disabled,
html[data-theme="dark"] .hotkey-page :is(.ant-input-disabled, .ant-select-disabled .ant-select-selector) {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  border-color: var(--abgi-field-border, #3a4f7e) !important;
  color: var(--abgi-text-muted, #6f81a8) !important;
}
html[data-theme="dark"] .hotkey-page :is(button, input, textarea, select):focus-visible {
  outline-color: var(--abgi-accent-text, #7fb2ff);
}

/* 暗夜主题：用冷蓝高亮区分快捷键监听状态，保证状态点可见。 */
html[data-theme="dark"] .hotkey-page .status-dot {
  background: var(--abgi-text-secondary, #93a2c3) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] .hotkey-page .status-badge.ready .status-dot {
  background: var(--abgi-text, #e3e9f6) !important;
}

/* 暗夜主题：按下和激活的遥控按钮使用可识别的冷蓝高亮。 */
html[data-theme="dark"] .hotkey-page :is(.btn-circle, .btn-pill).active,
html[data-theme="dark"] .hotkey-page :is(.btn-circle, .btn-pill):active:not(:disabled) {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  border-color: var(--abgi-border-strong, rgba(160, 185, 235, 0.34)) !important;
  color: var(--abgi-text-muted, #6f81a8) !important;
}

/* 暗夜主题：伪元素独立匹配，确保标签页分隔线使用深色边框。 */
html[data-theme="dark"] .hotkey-page .ant-tabs-nav::before {
  border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)) !important;
}

/* 望月暗色：玻璃卡片保持通透层次，主按钮与已选状态使用星海蓝高亮。 */
html[data-theme="dark"] .hotkey-page .ant-card {
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52)) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  backdrop-filter: blur(12px) !important;
  box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] .hotkey-page .ant-btn-primary:not(:disabled) {
  background: var(--abgi-accent, #1668dc) !important;
  border-color: var(--abgi-accent, #1668dc) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}
html[data-theme="dark"] .hotkey-page :is(.ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)) !important;
  border-color: var(--abgi-accent, #1668dc) !important;
  color: var(--abgi-accent-text, #7fb2ff) !important;
}
html[data-theme="dark"] .hotkey-page .ant-btn:not(.ant-btn-primary):not(:disabled):hover {
  background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)) !important;
  border-color: var(--abgi-accent, #1668dc) !important;
  color: var(--abgi-accent-text, #7fb2ff) !important;
}

/* 望月暗色：发送按钮、按键和监听指示以冷蓝区分启用与按下状态。 */
html[data-theme="dark"] .hotkey-page :is(.nav-btn, .send-btn, .save-btn):not(:disabled) {
  background: var(--abgi-accent, #1668dc) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}
html[data-theme="dark"] .hotkey-page kbd {
  background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  color: var(--abgi-accent-text, #7fb2ff) !important;
}
html[data-theme="dark"] .hotkey-page kbd.empty {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  color: var(--abgi-text-muted, #6f81a8) !important;
}
html[data-theme="dark"] .hotkey-page .status-badge.ready .status-dot {
  background: var(--abgi-accent-text, #7fb2ff) !important;
}
html[data-theme="dark"] .hotkey-page :is(.btn-circle, .btn-pill).active,
html[data-theme="dark"] .hotkey-page :is(.btn-circle, .btn-pill):active:not(:disabled) {
  background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)) !important;
  border-color: var(--abgi-accent, #1668dc) !important;
  color: var(--abgi-accent-text, #7fb2ff) !important;
}
html[data-theme="dark"] .hotkey-page .search-box {
  background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important;
  border-color: var(--abgi-field-border, #3a4f7e) !important;
}
html[data-theme="dark"] .hotkey-page .loader {
  border-top-color: var(--abgi-accent, #1668dc) !important;
}
</style>
