<template>
  <!-- 关闭时不挂载弹窗；打开时通过原生对话框隔离背景焦点。 -->
  <Teleport to="body">
    <dialog
      v-if="isOpen"
      ref="dialog"
      class="quick-jump-dialog"
      aria-labelledby="abgi-quick-jump-title"
      @click.self="closeJump"
      @cancel.prevent="onCancel"
      @keydown="onDialogKeydown"
    >
      <div class="quick-jump-card">
        <div class="quick-jump-heading">
          <h2 id="abgi-quick-jump-title">快捷跳转</h2>
          <button type="button" class="quick-jump-close" aria-label="关闭快捷跳转" @click="closeJump">×</button>
        </div>
        <input
          ref="searchInput"
          v-model="query"
          class="quick-jump-input"
          role="combobox"
          aria-label="搜索页面"
          aria-controls="abgi-quick-jump-results"
          aria-expanded="true"
          :aria-activedescendant="results[activeIndex] ? optionId(activeIndex) : undefined"
          placeholder="搜索页面、别名或拼音首字母…"
          autocomplete="off"
          autofocus
          @compositionstart="composing = true"
          @compositionend="composing = false"
        />
        <ul id="abgi-quick-jump-results" class="quick-jump-results" role="listbox" aria-label="可跳转页面">
          <li
            v-for="(entry, index) in results"
            :id="optionId(index)"
            :key="entry.path"
            class="quick-jump-option"
            role="option"
            :aria-selected="activeIndex === index"
            @mousedown.prevent
            @click="jumpTo(entry)"
          >
            <span class="quick-jump-name">{{ entry.name }}</span>
            <span class="quick-jump-group">{{ entry.group }}</span>
          </li>
        </ul>
        <p v-if="!results.length" class="quick-jump-empty" role="status">没有找到匹配的页面</p>
        <div class="quick-jump-hint" aria-hidden="true">↑ ↓ 选择 <span>Enter 跳转</span> Esc 关闭</div>
      </div>
    </dialog>
  </Teleport>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { safeGetToken } from '../utils/api/client'

// 路径与平铺路由对应；独立入口保留首页叫法、历史别名和拼音首字母。
const groups = {
  '常用': [
    ['/', '首页', 'sy', '主页 控制台 zy kzt'],
    ['/Config', 'ABGI 设置', 'abgisz', '系统设置 xtsz'],
    ['/Backup', '备份管理', 'bfgl'],
    ['/bg', '背景管理', 'bjgl', '主题 zt'],
    ['/Update', '检查更新', 'jcgx', '升级 sj']
  ],
  '实时监测': [
    ['/log', '实时日志', 'ssrz'],
    ['/autoLog', 'ABGI 日志查询', 'abgirzcx', '日志 rzcx'],
    ['/screen', '屏幕共享', 'pmgx', '屏幕监看 pmjk'],
    ['/obsVideo', '录屏管理', 'lpgl', '录像 lx'],
    ['/OneRemote/Wall', '桌面墙', 'zmq', '远控控制台 远程桌面 ykkzt yczm /OneRemote/Console', 'rdp']
  ],
  '数据分析': [
    ['/logAnalysis', '屑荧进村', 'xyjc', '日志材料统计 日志分析 rzcltj rzfx'],
    ['/archive', '归档查询', 'gdcx'],
    ['/other', '配置组运行情况', 'pzzyxqk'],
    ['/getAutoArtifactsPro', '查看狗粮日志', 'ckglrz', '狗粮日志 圣遗物 glrz syw'],
    ['/harvest', '收获统计', 'shtj'],
    ['/BagStatistics', '旅行者札记', 'lxzzj', '背包统计 bbtj'],
    ['/Moongazer', '望月', 'wy'],
    ['/CollectionManagement', '采集管理', 'cjgl'],
    ['/Morale', '摩拉收益', 'mlsy'],
    ['/StoredReport', '热点周报', 'rdzb', '历史报告 存档报告 lsbg cdbg'],
    ['/abundantOre', '矿产看板', 'kckb'],
    ['/autoFishingTeyvat', '提瓦特自动钓鱼', 'twtzddy', '自动钓鱼 zddy'],
    ['/autoHoeingOneDragon', '锄地一条龙', 'cdytl'],
    ['/RedBloodStats', '回血复活统计', 'hxfhtj']
  ],
  '自动化控制': [
    ['/newJsNames', '脚本屋', 'jbw', '脚本 jb'],
    ['/Pathing', '地图追踪更新配置', 'dtzzgxpz', '路径规划 ljgh'],
    ['/listGroups', '调度圣坛', 'ddst', '配置组 pzz'],
    ['/CalculateTaskEnabledList', '任务计算器', 'rwjsq'],
    ['/CDAwareAutoGather', 'CD 管理自动采集', 'cdglzdcj', '自动采集 zdcj'],
    ['/TaskCron', '凯瑟琳值班表', 'kslzbb', '定时任务 dsrw'],
    ['/ZzzOneDragon', '绝区零一条龙', 'jqlytl'],
    ['/LogKeywordAutomation', '日志行为编排', 'rzxwbp', '日志关键词 rzgjc'],
    ['/AutomationManagement', '自动化管理', 'zdhgl'],
    ['/OneLongPlan', '一条龙计划', 'ytljh'],
    ['/CharacterPlan', '角色养成一条龙', 'jsycytl', '角色计划 jsjh'],
    ['/BgiConfig', 'BGI 一条龙配置', 'bgiytlpz'],
    ['/BgiFlow', 'BGI 一条龙编排', 'bgiytlbp', '流程编排 lcbp'],
    ['/HotKey', 'BGI 快捷键', 'bgikjj', '快捷键 kjj'],
    ['/MacroRecorder', '宏录制', 'hlz'],
    ['/OneRemote', '1Remote 管理', '1remotegl', '远程桌面 远控管理 RDP yczm ykgl'],
    ['/SessionActions', '预定程序', 'ydcx', '会话操作 hhcz'],
    ['/Maa', 'Maa 控制台', 'maakzt', '', 'maa'],
    ['/ScriptManagement', '凯瑟琳工坊', 'kslgf', '脚本管理 jbgl']
  ],
  '提瓦特指挥所': [
    ['/AiChat', 'AI 助手', 'aizs'],
    ['/Gitlog', '仓库管理', 'ckgl', '仓库提交记录 仓库 Commit 记录 cktjjl tjjl'],
    ['/Online', '联机管理', 'ljgl'],
    ['/MysTool', '战斗策略', 'zdcl'],
    ['/MysAccounts', '米游社账户管理', 'myszhgl', '米游社账号管理'],
    ['/MysSignIn', '米游社签到', 'mysqd'],
    ['/GachaLog', '祈愿记录', 'qyjl', '抽卡记录 ckjl'],
    ['/Skills', '技能管理', 'jngl'],
    ['/Repository', 'ABGI 仓库', 'abgick', '脚本仓库 jbck'],
    ['/AbgiTeam', '团酱', 'tj']
  ]
}
const entries = Object.entries(groups).flatMap(([group, items]) => items.map(([path, name, initials, aliases = '', feature]) => ({
  path, name, group, feature, keywords: [name, group, initials, aliases, path].join(' ').toLowerCase()
})))
const RECENT_KEY = 'abgi_quick_jump_recent'
const RECENT_LIMIT = 8
const OPEN_EVENT = 'abgi:open-quick-jump'
const excludedPage = /^(?:\/login\/?$|\/oneremote\/(?:desktop(?:\/|$)|(?:wall|console)\/?$)|\/screen\/?$)/i
const editorSelector = '.cm-editor, [contenteditable="true"]'

const router = useRouter()
const route = useRoute()
const dialog = ref(null)
const searchInput = ref(null)
const isOpen = ref(false)
const query = ref('')
const composing = ref(false)
const activeIndex = ref(0)
const recentPaths = ref([])
const rdpEnabled = ref(false)
const maaEnabled = ref(false)
let featuresRequested = false
let previousFocus = null

// 配置失败时静默保留关闭状态；仅向受保护的配置接口发送 ABGI 令牌。
async function readConfig(url, headers) {
  try {
    const response = await fetch(url, { cache: 'no-store', headers })
    return response.ok ? await response.json() : null
  } catch (_) {
    return null
  }
}

function loadFeatures(token) {
  if (featuresRequested) return
  featuresRequested = true
  void readConfig('/api/auth/getSystemConfig').then(config => {
    rdpEnabled.value = config?.rdpEnabled === true
  })
  void readConfig('/api/config', { Authorization: token }).then(config => {
    maaEnabled.value = Boolean(config?.maaEnabled ?? config?.data?.maaEnabled ?? config?.data?.Maa?.Enable)
  })
}

// 最近访问只保存有效路径，存储受限时本次会话仍可使用快捷跳转。
function readRecent() {
  try {
    const saved = JSON.parse(localStorage.getItem(RECENT_KEY) || '[]')
    if (Array.isArray(saved)) {
      recentPaths.value = [...new Set(saved.filter(path => entries.some(entry => entry.path === path)))].slice(0, RECENT_LIMIT)
    }
  } catch (_) {
    // 保留本次会话已有的记录。
  }
}

function remember(path) {
  recentPaths.value = [path, ...recentPaths.value.filter(item => item !== path)].slice(0, RECENT_LIMIT)
  try {
    localStorage.setItem(RECENT_KEY, JSON.stringify(recentPaths.value))
  } catch (_) {
    // 保留内存中的最近访问。
  }
}

const results = computed(() => {
  const available = entries.filter(entry => (
    (!entry.feature) || (entry.feature === 'rdp' ? rdpEnabled.value : maaEnabled.value)
  ))
  const terms = query.value.toLowerCase().trim().split(/\s+/).filter(Boolean)
  if (terms.length) return available.filter(entry => terms.every(term => entry.keywords.includes(term)))
  const byPath = new Map(available.map(entry => [entry.path, entry]))
  return [
    ...recentPaths.value.map(path => byPath.get(path)).filter(Boolean),
    ...available.filter(entry => !recentPaths.value.includes(entry.path))
  ]
})

const optionId = index => `abgi-quick-jump-option-${index}`
// 新搜索从首项开始；开关异步更新时保留当前高亮项。
watch([query, results], ([term, next], [previousTerm, previous]) => {
  if (term !== previousTerm) {
    activeIndex.value = 0
  } else {
    const selectedPath = previous[activeIndex.value]?.path
    activeIndex.value = Math.max(0, next.findIndex(entry => entry.path === selectedPath))
  }
})

// 打开前先判断页面、登录状态和编辑器焦点，再决定是否接管快捷键。
function openJump(event) {
  const focused = document.activeElement
  const token = safeGetToken()
  if (!token || excludedPage.test(route.path) || focused?.closest(editorSelector) || event?.target?.closest?.(editorSelector)) return

  if (event instanceof KeyboardEvent) event.preventDefault()
  if (isOpen.value) {
    searchInput.value?.focus()
    return
  }

  previousFocus = focused
  query.value = ''
  composing.value = false
  readRecent()
  isOpen.value = true
  loadFeatures(token)
  nextTick(() => {
    if (!isOpen.value || !dialog.value) return
    activeIndex.value = 0
    dialog.value.showModal()
    searchInput.value?.focus({ preventScroll: true })
  })
}

function closeJump() {
  if (!isOpen.value) return
  const focus = previousFocus
  previousFocus = null
  dialog.value?.close()
  isOpen.value = false
  composing.value = false
  nextTick(() => {
    if (!isOpen.value && focus?.isConnected) focus.focus?.({ preventScroll: true })
  })
}

// 仅在成功停留于目标页后更新最近访问，功能守卫重定向时不写入。
async function jumpTo(entry) {
  if (!isOpen.value || !entry) return
  closeJump()
  if (!safeGetToken()) return
  try {
    await router.push(entry.path)
    if (route.path.toLowerCase() === entry.path.toLowerCase()) remember(entry.path)
  } catch (_) {
    // 加载页面失败由路由现有流程处理。
  }
}

function onShortcut(event) {
  if (event.defaultPrevented || event.isComposing || event.keyCode === 229) return
  if ((event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey && event.key.toLowerCase() === 'k') {
    // 长按时阻止浏览器重新接管快捷键，避免再次移动弹窗内的焦点。
    if (event.repeat && isOpen.value) {
      event.preventDefault()
      return
    }
    openJump(event)
  }
}

function onCancel() {
  if (!composing.value) closeJump()
}

// 输入法选词、确认和取消期间保留按键原生行为。
function onDialogKeydown(event) {
  if (event.isComposing || event.keyCode === 229 || composing.value) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    closeJump()
    return
  }
  if (event.target !== searchInput.value) return

  const count = results.value.length
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault()
    if (!count) return
    const step = event.key === 'ArrowDown' ? 1 : -1
    activeIndex.value = (activeIndex.value + step + count) % count
    nextTick(() => document.getElementById(optionId(activeIndex.value))?.scrollIntoView({ block: 'nearest' }))
  } else if (event.key === 'Enter') {
    event.preventDefault()
    void jumpTo(results.value[activeIndex.value])
  }
}

watch(() => route.fullPath, closeJump)
onMounted(() => {
  window.addEventListener('keydown', onShortcut)
  window.addEventListener(OPEN_EVENT, openJump)
})
onUnmounted(() => {
  window.removeEventListener('keydown', onShortcut)
  window.removeEventListener(OPEN_EVENT, openJump)
  closeJump()
})
</script>

<style scoped>
/* 默认主题沿用粉色毛玻璃、圆角卡片与胶囊高亮。 */
.quick-jump-dialog {
  --jump-surface: rgba(255, 248, 252, 0.92);
  --jump-border: #ffcce6;
  --jump-field: rgba(255, 255, 255, 0.82);
  --jump-text: #4a2c3a;
  --jump-muted: #80536a;
  --jump-accent: #d65b91;
  --jump-selected: #ffe0ee;
  --jump-shadow: 0 16px 48px rgba(153, 63, 107, 0.24), inset 0 1px 0 rgba(255, 255, 255, 0.78);
  box-sizing: border-box;
  width: min(540px, calc(100% - 32px));
  max-height: min(640px, calc(100% - 32px));
  padding: 0;
  overflow: hidden;
  border: 1px solid var(--jump-border);
  border-radius: 24px;
  background: var(--jump-surface);
  color: var(--jump-text);
  backdrop-filter: blur(20px);
  -webkit-backdrop-filter: blur(20px);
  box-shadow: var(--jump-shadow);
}

.quick-jump-dialog::backdrop {
  background: rgba(75, 35, 57, 0.26);
}

/* 深色主题复用原有深海蓝黑玻璃变量与系统蓝强调。 */
html[data-theme="dark"] .quick-jump-dialog {
  --jump-surface: var(--abgi-bg-gradient);
  --jump-border: var(--abgi-accent-border);
  --jump-field: var(--abgi-field);
  --jump-text: var(--abgi-text);
  --jump-muted: var(--abgi-text-secondary);
  --jump-accent: var(--abgi-accent-text);
  --jump-selected: rgba(37, 99, 235, 0.32);
  --jump-shadow: var(--abgi-shadow-elevated), inset 0 1px 0 rgba(148, 163, 184, 0.16);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
}

html[data-theme="dark"] .quick-jump-dialog::backdrop {
  background: rgba(2, 8, 23, 0.55);
}

.quick-jump-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  box-sizing: border-box;
  max-height: min(638px, calc(100dvh - 34px));
  padding: 18px;
}

.quick-jump-heading,
.quick-jump-option {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.quick-jump-heading h2 {
  margin: 0;
  color: inherit;
  font-size: 19px;
}

.quick-jump-close {
  width: 30px;
  height: 30px;
  padding: 0;
  border: 0;
  border-radius: 50%;
  background: transparent;
  color: inherit;
  cursor: pointer;
  font: inherit;
  font-size: 22px;
  line-height: 1;
}

.quick-jump-input {
  box-sizing: border-box;
  width: 100%;
  padding: 9px 14px;
  border: 1px solid var(--jump-border);
  border-radius: 999px;
  background: var(--jump-field);
  color: var(--jump-text);
  font: inherit;
}

.quick-jump-input::placeholder {
  color: var(--jump-muted);
}

.quick-jump-input:focus-visible,
.quick-jump-close:focus-visible {
  outline: 2px solid var(--jump-accent);
  outline-offset: 1px;
}

/* 结果独立滚动，键盘高亮选项始终可见。 */
.quick-jump-results {
  min-height: 0;
  max-height: 48vh;
  overflow: auto;
  overscroll-behavior: contain;
  margin: 0;
  padding: 0;
  list-style: none;
}

.quick-jump-option {
  margin: 2px 0;
  padding: 8px 14px;
  border-radius: 999px;
  cursor: pointer;
}

.quick-jump-option[aria-selected="true"],
.quick-jump-option:hover,
.quick-jump-close:hover {
  background: var(--jump-selected);
}

.quick-jump-name {
  min-width: 0;
  overflow-wrap: anywhere;
  font-size: 14px;
  font-weight: 600;
}

.quick-jump-group,
.quick-jump-hint,
.quick-jump-empty {
  color: var(--jump-muted);
  font-size: 12px;
}

.quick-jump-group {
  flex-shrink: 0;
}

.quick-jump-empty {
  margin: 0;
  padding: 10px;
  text-align: center;
}

.quick-jump-hint {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
}
</style>
