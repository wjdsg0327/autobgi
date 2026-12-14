import { computed, ref } from 'vue'
import { theme } from 'ant-design-vue'

const THEME_STORAGE_KEY = 'abgi_web_theme'

export function normalizeTheme(value) {
  return String(value || '').trim().toLowerCase() === 'dark' ? 'dark' : 'default'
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

export function applyThemeToDom(themeName) {
  const normalized = normalizeTheme(themeName)
  currentTheme.value = normalized
  if (typeof document !== 'undefined') {
    document.documentElement.setAttribute('data-theme', normalized)
    document.documentElement.style.colorScheme = normalized === 'dark' ? 'dark' : 'light'
  }
  try {
    localStorage.setItem(THEME_STORAGE_KEY, normalized)
  } catch (e) {
    // 忽略隐私模式下 localStorage 写入失败
  }
  return normalized
}

export async function syncThemeFromServer() {
  try {
    const res = await fetch('/api/auth/getSystemConfig', { cache: 'no-store' })
    if (!res.ok) return currentTheme.value
    const data = await res.json()
    if (data && data.webTheme) {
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
      return undefined
    }
    return {
      algorithm: theme.darkAlgorithm,
      token: {
        colorBgBase: '#141c30',
        colorBgContainer: '#1b2540',
        colorBgElevated: '#1f2b4a',
        colorBgLayout: '#141c30',
        colorBorder: '#3a4f7e',
        colorBorderSecondary: 'rgba(160, 185, 235, 0.18)',
        colorText: '#e3e9f6',
        colorTextSecondary: '#93a2c3',
        colorTextTertiary: '#6f81a8',
        colorPrimary: '#1668dc',
        colorLink: '#7fb2ff'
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
