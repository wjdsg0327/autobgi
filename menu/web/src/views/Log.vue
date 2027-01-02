<template>
  <div class="app-container" :class="{ 'theme-hacker': isHackerTheme }">
    <canvas ref="animeStars" id="bg-canvas"></canvas>

    <header class="navbar">
      <div class="nav-center">
        <h1 class="page-title">BGI实时日志</h1>
        <!-- 连接状态使用响应式文字，避免直接读取非响应式 socket。 -->
        <div class="status-dot" :class="{ active: connectionStatus === '已连接' }"></div>
        <span class="connection-status" role="status">{{ connectionStatus }}</span>
      </div>

      <div class="nav-right">
        <div class="select-wrapper">
          <select v-model="selectedLog" @change="onLogChange" class="glass-select">
            <option value="" disabled>选择日志源...</option>
            <option v-for="file in logFiles" :key="file" :value="file">{{ file }}</option>
          </select>
        </div>
        <button class="glass-btn theme-btn" @click="toggleTheme">
          {{ isHackerTheme ? '魔法风' : '黑客风' }}
        </button>
      </div>
    </header>

    <div class="content-body">
      <section class="panel-section log-section">
        <div class="panel-header">
          <span class="panel-label">实时日志</span>
          <!-- 控件原位复用玻璃质感，不改变左右面板比例。 -->
          <div class="log-toolbar">
            <input v-model="keyword" class="glass-select log-filter" placeholder="过滤关键词..." aria-label="过滤当前日志" />
            <button class="glass-btn" @click="toggleFollow">
              {{ following ? '暂停跟随' : '跟随最新' }}{{ pendingLines ? ` +${pendingLines} 行新日志` : '' }}
            </button>
            <button class="glass-btn" @click="clearDisplay" title="仅清空本地显示，不删除服务端日志">清空显示</button>
            <button class="glass-btn" @click="reconnect" :disabled="!selectedLog">重连</button>
            <span v-if="trimmedLines" class="buffer-hint" :title="`已裁剪 ${trimmedLines} 行旧日志`">最近 3000 行</span>
          </div>
          <div class="window-controls">
            <span class="dot red"></span>
            <span class="dot yellow"></span>
            <span class="dot green"></span>
          </div>
        </div>
        <div class="log-viewport" ref="logContainer" @scroll="onLogScroll">
          <pre class="log-text">{{ logContent }}</pre>
        </div>
      </section>

      <aside class="panel-section swiper-section">
        <div class="swiper-container right-bg-swiper">
          <div class="swiper-wrapper" ref="swiperWrapper">
          </div>
          <!-- 加载中或没有可用图片时，在原轮播框内展示静态星空。 -->
          <div v-if="!availableImages" class="image-placeholder" role="status">
            <span>✦</span>
            <p>{{ imagesLoading ? '正在寻找星光...' : '星空静候 · 暂无可用图片' }}</p>
          </div>
          <div class="decorative-frame"></div>
        </div>
      </aside>
    </div>

    <button class="glass-btn floating-home-btn" @click="goHome" title="返回首页">
      <span class="icon">⌂</span>
    </button>

  </div>
</template>


<script setup>
import { computed, ref, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { useRouter } from 'vue-router'
import { Swiper } from 'swiper/bundle'
import 'swiper/css/bundle'

const router = useRouter()

// --- 响应式数据 ---
const animeStars = ref(null)
const logContainer = ref(null)
const swiperWrapper = ref(null)
const selectedLog = ref('')
const logFiles = ref([])
// 日志按行保存，过滤只生成纯文本，不将日志解释为 HTML。
const logLines = ref(['>> System Initializing...', '>> Waiting for log selection...', ''])
const keyword = ref('')
const following = ref(true)
const pendingLines = ref(0)
const trimmedLines = ref(0)
const connectionStatus = ref('已断开')
const availableImages = ref(0)
const imagesLoading = ref(false)
const logContent = computed(() => {
  const term = keyword.value.toLocaleLowerCase()
  return (term ? logLines.value.filter(line => line.toLocaleLowerCase().includes(term)) : logLines.value).join('\n')
})
const isHackerTheme = ref(false)

// --- 常量配置 ---
const CONSTANTS = {
  STAR_COUNT: 80,
  SWIPER_CONFIG: {
    delay: 8000,
    speed: 1200
  },
  MAX_LINES: 3000,
  RECONNECT_DELAYS: [1000, 2000, 4000, 8000, 15000],
  IMG_CACHE_KEY: 'sys_bg_cache_v1',
  IMG_CACHE_TTL: 604800000 // 7天
}

// --- WebSocket 变量 ---
let ws = null
let connectionGeneration = 0
let reconnectTimer = null
let reconnectAttempt = 0
let disposed = false
const requestController = new AbortController()
let canvas = null
let ctx = null
let width = 0
let height = 0
const stars = []
let mySwiper = null
let rafId = 0
// 滚动与图片监听器随组件统一释放。
let scrollRaf = 0
let imageGeneration = 0
let imagesRequested = false
const imageCleanups = new Set()

// --- 核心逻辑 ---

const goHome = () => router.push('/')

const toggleTheme = () => {
  isHackerTheme.value = !isHackerTheme.value
  setupStars()
  if (following.value) nextTick(scrollToBottom)
}

const onLogChange = () => {
  if (selectedLog.value) connectWebSocket(selectedLog.value)
}

const scrollToBottom = () => {
  const el = logContainer.value
  if (!el || disposed || !following.value) return
  // 使用 requestAnimationFrame 批处理多次消息导致的重复滚动
  if (scrollRaf) cancelAnimationFrame(scrollRaf)
  scrollRaf = requestAnimationFrame(() => {
    scrollRaf = 0
    if (!disposed && following.value) el.scrollTop = el.scrollHeight
  })
}

// 用户离开底部即暂停；回到底部或点击按钮才恢复跟随。
const onLogScroll = () => {
  const el = logContainer.value
  if (!el) return
  following.value = el.scrollTop + el.clientHeight >= el.scrollHeight - 20
  if (following.value) pendingLines.value = 0
  else if (scrollRaf) {
    cancelAnimationFrame(scrollRaf)
    scrollRaf = 0
  }
}

// 按钮可以主动暂停，即使当前已经位于底部。
const toggleFollow = () => {
  following.value = !following.value
  if (following.value) {
    pendingLines.value = 0
    nextTick(scrollToBottom)
  }
}

// 仅重置内存缓冲，不调用任何服务端清理接口。
const clearDisplay = () => {
  logLines.value = []
  pendingLines.value = 0
  trimmedLines.value = 0
}

// 保留跨消息的半行，并在每次追加时裁剪到固定行数。
const appendLog = text => {
  if (disposed || typeof text !== 'string' || !text) return
  const parts = text.replace(/\r\n?/g, '\n').split('\n')
  const lines = logLines.value
  const openLine = Boolean(lines.length && lines[lines.length - 1])
  const newLines = parts.length - 1 + (openLine ? 0 : 1) - (parts[parts.length - 1] === '' ? 1 : 0)
  if (lines.length) parts[0] = lines.pop() + parts[0]
  // 先裁剪再追加，历史大包也不会把响应式数组瞬间撑到数万行。
  const removed = Math.max(0, lines.length + parts.length - CONSTANTS.MAX_LINES)
  if (removed) {
    lines.splice(0, Math.min(removed, lines.length))
    trimmedLines.value += removed
  }
  // 避免一次性展开大量参数，超长历史消息也不会触发调用栈溢出。
  for (let i = Math.max(0, parts.length - CONSTANTS.MAX_LINES); i < parts.length; i++) lines.push(parts[i])
  if (following.value) nextTick(scrollToBottom)
  else pendingLines.value += Math.max(0, newLines)
}

// 过滤变化只影响本地呈现，暂停时不主动改变阅读位置。
watch(keyword, () => {
  if (following.value) nextTick(scrollToBottom)
})

// --- 动画效果 (保留原有逻辑，微调参数) ---
const setupStars = () => {
  if (!animeStars.value) return
  canvas = animeStars.value
  ctx = canvas.getContext('2d')
  width = window.innerWidth
  height = window.innerHeight
  canvas.width = width
  canvas.height = height

  stars.length = 0
  const isHacker = isHackerTheme.value

  for (let i = 0; i < CONSTANTS.STAR_COUNT; i++) {
    stars.push({
      x: Math.random() * width,
      y: Math.random() * height,
      size: Math.random() * (isHacker ? 3 : 2) + 1,
      speed: Math.random() * 0.05 + 0.02,
      brightness: Math.random(),
      maxBrightness: Math.random() * 0.5 + 0.5,
      increasing: Math.random() > 0.5,
      // 颜色配置：粉色魔法 vs 绿色代码
      color: isHacker 
        ? (Math.random() > 0.8 ? '#0f0' : '#00ff41') 
        : (Math.random() > 0.5 ? '#ff7eb3' : '#7afcff')
    })
  }
}

const drawStars = () => {
  rafId = 0
  if (disposed || document.hidden || !ctx) return
  ctx.clearRect(0, 0, width, height)
  const isHacker = isHackerTheme.value

  stars.forEach(star => {
    // 闪烁逻辑
    star.brightness += star.increasing ? star.speed : -star.speed
    if (star.brightness >= star.maxBrightness) star.increasing = false
    if (star.brightness <= 0.1) star.increasing = true

    // 移动逻辑 (Hacker模式下坠，Magic模式漂浮)
    if (isHacker) {
      star.y += star.speed * 20
      if (star.y > height) star.y = 0
    } else {
      star.y -= star.speed * 5
      if (star.y < 0) star.y = height
    }

    ctx.globalAlpha = star.brightness
    ctx.fillStyle = star.color
    
    if (isHacker) {
      // 绘制字符
      ctx.font = '12px monospace'
      ctx.fillText(Math.random() > 0.5 ? '1' : '0', star.x, star.y)
    } else {
      // 绘制圆点
      ctx.beginPath()
      ctx.arc(star.x, star.y, star.size, 0, Math.PI * 2)
      ctx.fill()
    }
  })
  ctx.globalAlpha = 1
  rafId = requestAnimationFrame(drawStars)
}

// 后台标签页停止星空 RAF，恢复可见后只启动一个动画循环。
const handleVisibilityChange = () => {
  if (rafId) cancelAnimationFrame(rafId)
  rafId = 0
  if (!document.hidden && !disposed) drawStars()
}

// 先解绑再关闭，主动切源不会被旧连接的关闭事件触发重连。
const closeSocket = () => {
  const socket = ws
  ws = null
  if (!socket) return
  socket.onopen = socket.onmessage = socket.onerror = socket.onclose = null
  socket.close()
}

// 每次尝试都校验源代次与 socket 身份，隔离已排队的旧事件。
const openSocket = (name, generation) => {
  if (disposed || generation !== connectionGeneration) return
  const scheduleReconnect = () => {
    if (disposed || generation !== connectionGeneration || reconnectTimer) return
    closeSocket()
    connectionStatus.value = '重连中...'
    const delay = CONSTANTS.RECONNECT_DELAYS[Math.min(reconnectAttempt++, CONSTANTS.RECONNECT_DELAYS.length - 1)]
    reconnectTimer = setTimeout(() => {
      reconnectTimer = null
      openSocket(name, generation)
    }, delay)
  }
  try {
    const protocol = location.protocol === 'https:' ? 'wss' : 'ws'
    const wsUrl = `${protocol}://${location.host}/ws/${encodeURIComponent(name)}`
    const socket = new WebSocket(wsUrl)
    ws = socket
    const isCurrent = () => !disposed && generation === connectionGeneration && socket === ws
    socket.onmessage = e => {
      if (isCurrent()) appendLog(e.data)
    }
    socket.onopen = () => {
      if (!isCurrent()) return
      connectionStatus.value = '已连接'
      reconnectAttempt = 0
      appendLog(`>> [SUCCESS] 连接成功: ${name}\n----------------------------------------\n`)
    }
    socket.onclose = e => {
      if (!isCurrent()) return
      appendLog(`\n>> [CLOSED] 连接已终止 (Code: ${e.code})，自动重连中...\n`)
      scheduleReconnect()
    }
    socket.onerror = () => {
      if (!isCurrent()) return
      appendLog('\n>> [ERROR] 连接失败，自动重连中...\n')
      scheduleReconnect()
    }
  } catch (err) {
    appendLog(`\n>> [ERROR] 连接失败: ${err.message}\n`)
    scheduleReconnect()
  }
}

// 切源和手动重连立即增加代次，旧回调及定时器无法再写入。
const connectWebSocket = (name, resetDisplay = true) => {
  if (disposed) return
  const generation = ++connectionGeneration
  clearTimeout(reconnectTimer)
  reconnectTimer = null
  reconnectAttempt = 0
  closeSocket()
  connectionStatus.value = name ? '重连中...' : '已断开'
  if (resetDisplay) {
    clearDisplay()
    following.value = true
  }
  if (!name) return
  appendLog(`>> 连接日志: ${name}...\n`)
  openSocket(name, generation)
}

// 手动重连保留当前阅读缓冲。
const reconnect = () => {
  if (selectedLog.value) connectWebSocket(selectedLog.value, false)
}

// --- 数据加载 (保持原有) ---
const loadLogFiles = async () => {
  try {
    const token = localStorage.getItem('aBgiToken')
    const headers = token ? { 'Authorization': token } : {}
    const res = await fetch('/api/logFiles', { headers, signal: requestController.signal })
    
    if (!res.ok) throw new Error(`Status ${res.status}`)
    const data = await res.json()
    if (disposed) return
    
    if (data.files?.length) {
      logFiles.value = data.files
      selectedLog.value = data.files[0]
      connectWebSocket(data.files[0])
    } else {
      logLines.value = ['>> No log files available.']
    }
  } catch (err) {
    if (!disposed) logLines.value = [`>> Failed to load file list: ${err.message}`]
  }
}

// 仅接收完整站内图片路径；旧缓存的裸文件名在此一次性迁移。
const normalizeImages = (list, migrate = false) => {
  if (!Array.isArray(list)) return []
  return [...new Set(list.map(item => {
    if (typeof item !== 'string') return ''
    const value = item.trim()
    const path = migrate && /^[^/\\:?#]+\.(?:png|jpe?g|webp|gif|avif|svg|bmp)$/i.test(value) ? `/img/${value}` : value
    if (!/^\/img\/[^\\]+\.(?:png|jpe?g|webp|gif|avif|svg|bmp)(?:[?#].*)?$/i.test(path)) return ''
    const url = new URL(path, location.origin)
    return url.origin === location.origin && url.pathname.startsWith('/img/') ? path : ''
  }).filter(Boolean))]
}

// 缓存故障或隐私模式不影响页面；空列表直接清除旧缓存。
const saveImageCache = list => {
  try {
    if (list.length) localStorage.setItem(CONSTANTS.IMG_CACHE_KEY, JSON.stringify({ list, timestamp: Date.now() }))
    else localStorage.removeItem(CONSTANTS.IMG_CACHE_KEY)
  } catch { /* 浏览器禁用本地存储时安全忽略。 */ }
}

// 只在图片验证成功后创建轮播，单张图片保持静态以免循环告警。
const refreshSwiper = () => {
  if (mySwiper) mySwiper.destroy(true, true)
  mySwiper = null
  if (disposed || !availableImages.value || window.innerWidth <= 768 || !swiperWrapper.value) return
  mySwiper = new Swiper(swiperWrapper.value.parentElement, {
    effect: 'fade',
    fadeEffect: { crossFade: true },
    loop: availableImages.value > 1,
    speed: CONSTANTS.SWIPER_CONFIG.speed,
    autoplay: availableImages.value > 1 ? {
      delay: CONSTANTS.SWIPER_CONFIG.delay,
      disableOnInteraction: false
    } : false,
    allowTouchMove: false // 禁止手动拖拽
  })
}

// 服务端列表优先，只有接口失败才回退到迁移、过期校验后的缓存。
const getImages = async () => {
  if (disposed || imagesRequested || window.innerWidth <= 768 || !swiperWrapper.value) return
  imagesRequested = true
  imagesLoading.value = true
  const generation = ++imageGeneration
  let cachedList = []
  try {
    const raw = JSON.parse(localStorage.getItem(CONSTANTS.IMG_CACHE_KEY) || 'null')
    const timestamp = Number(raw?.timestamp || raw?.time || 0)
    if (timestamp > 0 && timestamp <= Date.now() && Date.now() - timestamp < CONSTANTS.IMG_CACHE_TTL) {
      cachedList = normalizeImages(raw?.list, true)
    }
    // 先清除无效结构、过期项和裸文件名，实际可用性随后逐项探测。
    saveImageCache(cachedList)
  } catch {
    saveImageCache([])
  }
  let list = []
  try {
    const token = localStorage.getItem('aBgiToken')
    const res = await fetch('/api/images', {
      headers: token ? { Authorization: token } : {},
      signal: requestController.signal
    })
    if (!res.ok) throw new Error(`Status ${res.status}`)
    const data = await res.json()
    list = normalizeImages(Array.isArray(data) ? data : data.images)
  } catch {
    list = cachedList
  }
  if (disposed || generation !== imageGeneration) return
  const usable = new Set()
  // 图片先在脱离文档的节点加载，绝不向用户暴露损坏图标。
  await Promise.all(list.map(src => new Promise(resolve => {
    const img = new Image()
    let slide = null
    let settled = false
    let timeout = null
    const settle = () => {
      if (!settled) {
        settled = true
        clearTimeout(timeout)
        resolve()
      }
    }
    const cleanup = () => {
      img.onload = img.onerror = null
      clearTimeout(timeout)
      settle()
    }
    imageCleanups.add(cleanup)
    const fail = () => {
      // 后续加载错误也立即隐藏并移除对应幻灯片，随后重建轮播跳过它。
      img.style.display = 'none'
      if (slide && !disposed && generation === imageGeneration) {
        if (mySwiper) mySwiper.destroy(true, true)
        mySwiper = null
        slide.remove()
        usable.delete(src)
        availableImages.value = usable.size
        saveImageCache([...usable])
        refreshSwiper()
      }
      cleanup()
      imageCleanups.delete(cleanup)
    }
    img.onload = () => {
      if (disposed || generation !== imageGeneration || !img.naturalWidth) {
        fail()
        return
      }
      img.onload = null
      slide = document.createElement('div')
      slide.className = 'swiper-slide'
      img.alt = '星空轮播背景'
      // 保留原来铺满右栏的裁切方式和圆角。
      Object.assign(img.style, { width: '100%', height: '100%', objectFit: 'cover', borderRadius: '12px' })
      slide.appendChild(img)
      swiperWrapper.value.appendChild(slide)
      usable.add(src)
      settle()
    }
    img.onerror = fail
    timeout = setTimeout(fail, 10000)
    // 接口已经给出完整相对路径，此处严禁再次拼接 /img/。
    img.src = src
  })))
  if (disposed || generation !== imageGeneration) return
  availableImages.value = usable.size
  imagesLoading.value = false
  saveImageCache([...usable])
  await nextTick()
  refreshSwiper()
}

// --- 生命周期 ---
const handleResize = () => {
  setupStars()
  // 简单的去抖动处理
  if (window.innerWidth <= 768 && mySwiper) {
    mySwiper.destroy()
    mySwiper = null
  } else if (window.innerWidth > 768 && !mySwiper) {
    if (imagesRequested) refreshSwiper()
    else getImages()
  }
}

onMounted(() => {
  setupStars()
  drawStars()
  loadLogFiles()
  getImages()
  window.addEventListener('resize', handleResize)
  document.addEventListener('visibilitychange', handleVisibilityChange)
})

// 卸载开始即隔离所有异步结果，清理连接、加载监听器、定时器及两类 RAF。
onBeforeUnmount(() => {
  disposed = true
  connectionGeneration++
  imageGeneration++
  requestController.abort()
  clearTimeout(reconnectTimer)
  reconnectTimer = null
  closeSocket()
  connectionStatus.value = '已断开'
  if (mySwiper) mySwiper.destroy()
  if (rafId) cancelAnimationFrame(rafId)
  if (scrollRaf) cancelAnimationFrame(scrollRaf)
  imageCleanups.forEach(cleanup => cleanup())
  imageCleanups.clear()
  window.removeEventListener('resize', handleResize)
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})
</script>

<style scoped>
/* 核心修复：去除浏览器默认边距，防止灰边和滚动条 */
html, body {
  margin: 0;
  padding: 0;
  width: 100%;
  height: 100%;
  overflow: hidden; /* 禁止整个页面的滚动条 */
  background-color: #1a1b2e; /* 补上底色，防止露馅 */
}

/* 确保 Vue 根节点也占满 */
#app {
  width: 100%;
  height: 100%;
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.app-container > #bg-canvas) {
  color-scheme: dark;
  --abgi-bg: #090f1b;
  --abgi-bg-gradient: linear-gradient(145deg, rgba(15, 23, 36, 0.94), rgba(11, 18, 30, 0.86));
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-solid: #0f1724;
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-surface-hover: rgba(30, 41, 59, 0.58);
  --abgi-field: rgba(15, 23, 42, 0.76);
  --abgi-field-border: rgba(148, 163, 184, 0.22);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-border-strong: rgba(148, 163, 184, 0.25);
  --abgi-separator: rgba(148, 163, 184, 0.12);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-text-muted: #64748b;
  --abgi-accent: #3b82f6;
  --abgi-accent-text: #60a5fa;
  --abgi-accent-soft: rgba(37, 99, 235, 0.14);
  --abgi-success: #4ade80;
  --abgi-warning: #fbbf24;
  --abgi-danger: #f87171;
  --abgi-glass-highlight: inset 0 1px 0 rgba(148, 163, 184, 0.12);
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
  --abgi-shadow-elevated: 0 20px 60px rgba(2, 8, 23, 0.30);
}
html[data-theme="dark"] .app-container:has(> #bg-canvas) {
  --bg-core: var(--abgi-bg);
  --bg-gradient: var(--abgi-bg-gradient);
  --glass-bg: var(--abgi-surface);
  --glass-border: var(--abgi-border);
  --primary: var(--abgi-accent-text);
  --text-main: var(--abgi-text);
  --text-dim: var(--abgi-text-secondary);
  --shadow: var(--abgi-shadow);
  background: var(--abgi-bg-gradient);
  color: var(--abgi-text);
}

/* 背景保留原有占位，由冷灰渐变提供深色层次。 */
html[data-theme="dark"] .app-container:has(> #bg-canvas) #bg-canvas,
html[data-theme="dark"] .app-container:has(> #bg-canvas) .swiper-wrapper {
  opacity: 0;
}

/* 导航、正文和侧栏采用半透明玻璃，冷蓝细边框区分内容层次。 */
html[data-theme="dark"] .app-container:has(> #bg-canvas) .navbar,
html[data-theme="dark"] .app-container:has(> #bg-canvas) .panel-section,
html[data-theme="dark"] .app-container:has(> #bg-canvas) .swiper-container {
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}

/* 标题条使用次级底色，原生选项使用实色浮层保证阅读清晰。 */
html[data-theme="dark"] .app-container:has(> #bg-canvas) .panel-header {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-separator);
}
html[data-theme="dark"] .app-container:has(> #bg-canvas) .glass-select option {
  background: var(--abgi-surface-solid);
  color: var(--abgi-text);
}

/* 按钮、选择框和装饰框分别使用面板、输入底色及透明边界。 */
html[data-theme="dark"] .app-container:has(> #bg-canvas) .glass-btn {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
  color: var(--abgi-text);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .app-container:has(> #bg-canvas) .glass-select {
  background: var(--abgi-field);
  border-color: var(--abgi-field-border);
  color: var(--abgi-text);
}
html[data-theme="dark"] .app-container:has(> #bg-canvas) .decorative-frame {
  background: transparent;
  border-color: var(--abgi-border);
  box-shadow: none;
}

/* 悬停和键盘焦点以系统蓝反馈，标题与状态点使用相同强调色。 */
html[data-theme="dark"] .app-container:has(> #bg-canvas) .glass-btn:is(:hover, :focus-visible) {
  background: var(--abgi-surface-hover);
  border-color: var(--abgi-accent);
  color: var(--abgi-accent-text);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .app-container:has(> #bg-canvas) .page-title,
html[data-theme="dark"] .app-container:has(> #bg-canvas) .status-dot {
  color: var(--abgi-accent-text);
  text-shadow: none;
  box-shadow: none;
}

/* 滚动轨道融入输入底色，滑块使用冷蓝边界与强调色。 */
html[data-theme="dark"] .app-container:has(> #bg-canvas) .log-viewport::-webkit-scrollbar-track {
  background: var(--abgi-field);
}
html[data-theme="dark"] .app-container:has(> #bg-canvas) .log-viewport::-webkit-scrollbar-thumb {
  background: var(--abgi-field-border);
}
html[data-theme="dark"] .app-container:has(> #bg-canvas) .log-viewport::-webkit-scrollbar-thumb:hover {
  background: var(--abgi-accent-text);
}
</style>

<style scoped>
@import '../assets/css2.css';

/* --- 全局变量 --- */
.app-container {
  /* Magic Theme (默认) */
  --bg-core: #1a1b2e;
  --bg-gradient: linear-gradient(135deg, #1a1b2e 0%, #2d1b4e 100%);
  --glass-bg: rgba(255, 255, 255, 0.05);
  --glass-border: rgba(255, 255, 255, 0.1);
  --primary: #ff7eb3;
  --text-main: #ffffff;
  --text-dim: rgba(255, 255, 255, 0.6);
  --font-ui: 'Nunito', sans-serif;
  --font-code: 'JetBrains Mono', monospace;
  --shadow: 0 8px 32px 0 rgba(0, 0, 0, 0.3);
  
  /* 布局修复 */
  position: relative;
  width: 100%;  /* 改用 100% 避免 vw 计算误差 */
  height: 100%; /* 改用 100% */
  background: var(--bg-gradient);
  color: var(--text-main);
  font-family: var(--font-ui);
  display: flex;
  flex-direction: column;
}

/* Hacker Theme */
.theme-hacker {
  --bg-core: #000000;
  --bg-gradient: #000000;
  --glass-bg: rgba(0, 50, 0, 0.3);
  --glass-border: #00ff41;
  --primary: #00ff41;
  --text-main: #00ff41;
  --text-dim: #008F11;
  --font-ui: 'Courier New', monospace;
  --font-code: 'Courier New', monospace;
  --shadow: 0 0 15px rgba(0, 255, 65, 0.2);
}

#bg-canvas {
  position: absolute;
  top: 0;
  left: 0;
  z-index: 0;
  pointer-events: none;
}

/* --- 顶部导航栏 --- */
.navbar {
  position: relative;
  z-index: 10;
  height: 64px;
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 0 24px;
  background: rgba(20, 20, 30, 0.4);
  backdrop-filter: blur(10px);
  border-bottom: 1px solid var(--glass-border);
  flex-shrink: 0;
}

.nav-right{
    display: flex; /* 使用flexbox让内容在一行排列 */
  align-items: center; /* 垂直居中对齐 */
  gap: 10px; /* 可以调整两个元素之间的间距 */
}

.nav-center {
  display: flex;
  align-items: center;
  gap: 12px;
}

.page-title {
  font-size: 1.2rem;
  letter-spacing: 2px;
  font-weight: 700;
  text-shadow: 0 0 10px var(--primary);
}

.status-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #555;
  box-shadow: 0 0 0 2px rgba(255,255,255,0.1);
  transition: all 0.3s;
}

.status-dot.active {
  background: #00ff41;
  box-shadow: 0 0 8px #00ff41;
}

.glass-btn, .glass-select {
  background: var(--glass-bg);
  border: 1px solid var(--glass-border);
  color: var(--text-main);
  padding: 8px 16px;
  border-radius: 8px;
  backdrop-filter: blur(4px);
  cursor: pointer;
  transition: all 0.3s ease;
  font-family: inherit;
  font-size: 0.7rem;
  outline: none;
}

.glass-btn:hover {
  background: rgba(255, 255, 255, 0.15);
  border-color: var(--primary);
  box-shadow: 0 0 12px var(--primary);
}

.glass-select {
  min-width: 200px;
}

.glass-select option {
  background: #2a1f3d;
  color: white;
}

/* --- 主体内容 --- */
.content-body {
  position: relative;
  z-index: 5;
  flex: 1;
  display: flex;
  padding: 20px;
  gap: 20px;
  overflow: hidden;
  box-sizing: border-box; /* 关键：防止padding撑大容器 */
}

/* 左侧日志区 */
.panel-section {
  background: var(--glass-bg);
  border: 1px solid var(--glass-border);
  border-radius: 16px;
  backdrop-filter: blur(12px);
  box-shadow: var(--shadow);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  transition: all 0.3s ease;
}

.log-section {
  flex: 2; 
  position: relative;
  min-width: 0; /* 防止Flex子项溢出 */
}

/* 右侧轮播区 */
.swiper-section {
  flex: 1;
  padding: 0;
  background: transparent;
  border: none;
  box-shadow: none;
  backdrop-filter: none;
  min-width: 0; /* 防止Flex子项溢出 */
}

.panel-header {
  min-height: 40px;
  flex-shrink: 0;
  flex-wrap: wrap;
  gap: 6px;
  background: rgba(0, 0, 0, 0.2);
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 16px;
  border-bottom: 1px solid var(--glass-border);
}

/* 控件只占原头栏内部空间，窄屏换行而不撑开日志双栏。 */
.log-toolbar {
  display: flex;
  align-items: center;
  flex: 1;
  flex-wrap: wrap;
  gap: 6px;
  min-width: 0;
  padding: 4px 0;
}
.log-toolbar .glass-btn { padding: 5px 8px; white-space: nowrap; }
.log-toolbar .log-filter { min-width: 70px; width: 120px; flex: 1; padding: 5px 8px; cursor: text; }
.log-filter::placeholder { color: var(--text-dim); }
.connection-status, .buffer-hint { color: var(--text-dim); font-size: 0.7rem; }
.connection-status { white-space: nowrap; }
.glass-btn:disabled { opacity: 0.5; cursor: not-allowed; }

.panel-label {
  font-size: 0.8rem;
  color: var(--text-dim);
  font-weight: 700;
  letter-spacing: 1px;
}

.window-controls {
  display: flex;
  gap: 6px;
}

.dot { width: 10px; height: 10px; border-radius: 50%; opacity: 0.7; }
.red { background: #ff5f56; }
.yellow { background: #ffbd2e; }
.green { background: #27c93f; }

.log-viewport {
  flex: 1;
  overflow-y: auto;
  padding: 16px;
  /* 高频追加直接贴底，不叠加浏览器平滑滚动动画。 */
  scroll-behavior: auto;
}

.log-text {
  font-family: var(--font-code);
  font-size: 14px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-all;
  margin: 0;
  color: var(--text-main);
}

/* 滚动条美化 */
.log-viewport::-webkit-scrollbar { width: 8px; }
.log-viewport::-webkit-scrollbar-track { background: rgba(0,0,0,0.1); }
.log-viewport::-webkit-scrollbar-thumb { background: rgba(255, 255, 255, 0.2); border-radius: 4px; }
.log-viewport::-webkit-scrollbar-thumb:hover { background: var(--primary); }

.swiper-container {
  width: 100%;
  height: 100%;
  border-radius: 16px;
  overflow: hidden;
  position: relative;
  box-shadow: var(--shadow);
  border: 1px solid var(--glass-border);
}

.swiper-slide img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

/* 静态星空仅作为原右栏的兜底，颜色完全继承现有主题变量。 */
.image-placeholder {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  background: radial-gradient(circle at 20% 25%, var(--primary) 0 1px, transparent 2px),
    radial-gradient(circle at 75% 65%, var(--text-dim) 0 1px, transparent 2px),
    radial-gradient(ellipse at center, var(--glass-bg), transparent 70%);
  background-size: 83px 117px, 137px 159px, 100% 100%;
  color: var(--text-dim);
  pointer-events: none;
}
.image-placeholder > span { color: var(--primary); font-size: 2rem; }
.image-placeholder > p { font-size: 0.8rem; text-align: center; padding: 0 16px; }

/* 装饰框 */
.decorative-frame {
  position: absolute;
  top: 10px; left: 10px; right: 10px; bottom: 10px;
  border: 1px solid rgba(255,255,255,0.15);
  border-radius: 12px;
  pointer-events: none;
  z-index: 10;
}

.theme-hacker .decorative-frame {
  border-color: var(--primary);
  box-shadow: inset 0 0 10px var(--primary);
}


/* --- 新增：右下角悬浮按钮样式 --- */
.floating-home-btn {
  position: fixed;
  bottom: 40px;
  right: 40px;
  z-index: 1000; /* 确保在最上层 */
  width: 56px;
  height: 56px;
  border-radius: 50%; /* 圆形 */
  padding: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 4px 20px rgba(0, 0, 0, 0.4);
  font-size: 1.5rem; /* 图标放大 */
  transition: all 0.4s cubic-bezier(0.175, 0.885, 0.32, 1.275); /* 弹性动画 */
}

/* 悬浮时的效果增强 */
.floating-home-btn:hover {
  transform: translateY(-5px) scale(1.1);
  box-shadow: 0 0 20px var(--primary); /* 跟随主题色发光 */
  border-color: var(--primary);
}

/* 点击时的微缩反馈 */
.floating-home-btn:active {
  transform: scale(0.95);
}

/* 图标微调 */
.floating-home-btn .icon {
  margin-top: -4px; /* 视觉修正，让房子图标居中 */
}

/* --- 移动端适配 --- */
@media (max-width: 768px) {
  .content-body {
    flex-direction: column;
    padding: 10px;
    gap: 10px;
  }
.floating-home-btn {
    bottom: 20px;
    right: 20px;
    width: 48px;
    height: 48px;
  }
  .swiper-section {
    display: none !important; /* 强制隐藏 */
  }
  .page-title {
    display: none;
  }

  /* 移动端调整选择框尺寸（保留下方非空定义） */

  .log-section {
    flex: 1;
    width: 100%;
  }
  
  .navbar {
    padding: 0 12px;
  }
  
  .glass-select {
    min-width: 120px;
    font-size: 0.8rem;
  }
}
</style>
