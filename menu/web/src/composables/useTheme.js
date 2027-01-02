import { computed, ref } from 'vue'
import { theme } from 'ant-design-vue'

const THEME_STORAGE_KEY = 'abgi_web_theme'

export function normalizeTheme(value) {
  const normalized = String(value || '').trim().toLowerCase()
  return normalized === 'dark' || normalized === 'apple' ? 'dark' : 'default'
}

function readStoredTheme() {
  try {
    return normalizeTheme(localStorage.getItem(THEME_STORAGE_KEY))
  } catch (e) {
    return 'default'
  }
}

const currentTheme = ref(readStoredTheme())
let initialized = false
// 每次主题应用或发起同步都推进版本，旧请求不会覆盖更新的选择。
let themeVersion = 0

// 所有主题入口共用一个追踪器，重复初始化时复用已有监听。
let disposePointerTracker = null

// 根组件卸载或退出 Apple 主题时释放追踪器。
export function unmountPointerTracker() {
  disposePointerTracker?.()
  disposePointerTracker = null
}

// 仅在 Apple 主题下监测系统动效偏好。
function mountPointerTracker() {
  if (disposePointerTracker || typeof window === 'undefined' || !window.matchMedia) return
  const motion = window.matchMedia('(prefers-reduced-motion: reduce)')
  const style = document.documentElement.style
  let frame = null
  let x = 0
  let y = 0

  // 每帧只提交最后一次指针位置，避免逐卡片测量布局。
  function trackPointer(event) {
    x = event.clientX
    y = event.clientY
    if (frame !== null) return
    frame = window.requestAnimationFrame(() => {
      frame = null
      style.setProperty('--abgi-pointer-x', `${x}px`)
      style.setProperty('--abgi-pointer-y', `${y}px`)
    })
  }

  // 取消尚未提交的帧，防止切换主题后重新写入高光坐标。
  function stopTracking() {
    window.removeEventListener('pointermove', trackPointer)
    if (frame !== null) window.cancelAnimationFrame(frame)
    frame = null
    style.removeProperty('--abgi-pointer-x')
    style.removeProperty('--abgi-pointer-y')
  }

  // 标签页隐藏或系统要求减少动效时暂停，恢复后再监听指针。
  function syncMotion() {
    if (document.hidden || motion.matches) stopTracking()
    else window.addEventListener('pointermove', trackPointer, { passive: true })
  }
  motion.addEventListener('change', syncMotion)
  document.addEventListener('visibilitychange', syncMotion)
  syncMotion()

  // 同时释放可见性、动效偏好和指针监听。
  disposePointerTracker = () => {
    document.removeEventListener('visibilitychange', syncMotion)
    motion.removeEventListener('change', syncMotion)
    stopTracking()
  }
}

export function applyThemeToDom(themeName) {
  themeVersion += 1
  const normalized = normalizeTheme(themeName)
  currentTheme.value = normalized
  if (typeof document !== 'undefined') {
    document.documentElement.setAttribute('data-theme', normalized)
    document.documentElement.style.colorScheme = normalized === 'dark' ? 'dark' : 'light'
    // 本地设置、跨标签页同步和服务端主题变化统一在此处理。
    if (normalized === 'dark') mountPointerTracker()
    else unmountPointerTracker()
  }
  try {
    localStorage.setItem(THEME_STORAGE_KEY, normalized)
  } catch (e) {
    // 忽略隐私模式下 localStorage 写入失败
  }
  return normalized
}

export async function syncThemeFromServer() {
  const requestVersion = ++themeVersion
  try {
    const res = await fetch('/api/auth/getSystemConfig', { cache: 'no-store' })
    if (!res.ok) return currentTheme.value
    const data = await res.json()
    if (requestVersion === themeVersion && data?.webTheme) {
      return applyThemeToDom(data.webTheme)
    }
  } catch (e) {
    // 网络异常时保留本地缓存主题
  }
  return currentTheme.value
}

export function initTheme() {
  applyThemeToDom(currentTheme.value)
  if (!initialized && typeof window !== 'undefined') {
    initialized = true
    window.addEventListener('storage', (event) => {
      if (event.key === THEME_STORAGE_KEY) {
        applyThemeToDom(event.newValue)
      }
    })
    syncThemeFromServer()
  }
}

export function useTheme() {
  const isDark = computed(() => currentTheme.value === 'dark')

  const antdThemeConfig = computed(() => {
    if (!isDark.value) {
      return {}
    }
    return {
      algorithm: theme.darkAlgorithm,
      token: {
        colorBgBase: '#090f1b',
        colorBgContainer: '#0f1724',
        colorBgElevated: '#111c2c',
        colorBgLayout: '#090f1b',
        colorBorder: 'rgba(148, 163, 184, 0.22)',
        colorBorderSecondary: 'rgba(148, 163, 184, 0.14)',
        colorText: '#f1f5f9',
        colorTextSecondary: '#94a3b8',
        colorTextTertiary: '#64748b',
        colorPrimary: '#2563eb',
        colorLink: '#60a5fa',
        colorSuccess: '#4ade80',
        colorWarning: '#fbbf24',
        colorError: '#f87171',
        borderRadius: 12,
        fontFamily: '-apple-system, BlinkMacSystemFont, "SF Pro Text", "SF Pro Display", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei UI", sans-serif'
      }
    }
  })

  return {
    currentTheme,
    isDark,
    antdThemeConfig,
    setTheme: applyThemeToDom,
    initTheme,
    syncThemeFromServer
  }
}
