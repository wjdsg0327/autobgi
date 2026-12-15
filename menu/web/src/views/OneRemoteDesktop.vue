<template>
  <main ref="page" class="desktop-page">
    <header>
      <a-button type="text" shape="circle" aria-label="退出桌面查看" @click="leaveDesktop">
        <template #icon><ArrowLeftOutlined /></template>
      </a-button>
      <div class="identity">
        <strong>{{ profile?.name || '远程桌面' }}</strong>
        <small>{{ account }}</small>
      </div>
      <span role="status">{{ nativeOnly ? '本机查看' : stateLabels[state] }}</span>
      <a-button v-if="!nativeOnly && state === 'stopped'" type="primary" @click="surface?.startSession()">启动连接</a-button>
      <a-button v-if="!nativeOnly" type="text" aria-label="刷新画面" @click="surface?.refreshPicture()">
        <template #icon><ReloadOutlined /></template>刷新画面
      </a-button>
      <a-button type="text" shape="circle" aria-label="切换全屏" @click="toggleFullscreen">
        <template #icon><FullscreenOutlined /></template>
      </a-button>
    </header>
    <OneRemoteDesktopSurface v-if="profileId && !nativeOnly" :key="profileId" ref="surface"
      :profile-id="profileId" :active="routeActive" :label="profile?.name" interactive autofocus
      :before-connect="prepareSession" @state-change="state = $event" />
    <section v-else-if="nativeOnly" class="native-message">
      <strong>此账号使用 ABGI 主机上的本机小窗</strong>
      <span>需要网页画面时，请在档案管理中停止本机小窗并切换查看方式。</span>
      <a-button type="primary" @click="leaveDesktop">返回档案管理</a-button>
    </section>
  </main>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowLeftOutlined, FullscreenOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'
import { useDesktopRouteActivity, usesNativeDesktop } from '@/utils/openRemoteDesktop'
import OneRemoteDesktopSurface from '@/components/oneRemote/OneRemoteDesktopSurface.vue'

const route = useRoute()
const router = useRouter()
const routeActive = useDesktopRouteActivity({ pauseOnUpdate: true })
const page = ref(null)
const surface = ref(null)
const profile = ref(null)
const nativeOnly = ref(false)
const profileId = computed(() => String(route.params.profileId || ''))
const account = computed(() => profile.value?.domain
  ? `${profile.value.domain}\\${profile.value.username}`
  : profile.value?.username || profileId.value)
const state = ref('connecting')
const stateLabels = { connecting: '连接中', connected: '已连接', disconnected: '已断开', stopped: '已停止', failed: '连接失败', paused: '已暂停' }
const paused = { state: 'paused', message: '画面已暂停' }
let directEntry = route.meta.freshDesktopEntry && !document.hidden && route.query.skipStart !== '1' ? profileId.value : ''
route.meta.freshDesktopEntry = false

watch(profileId, async (id, previousId, onCleanup) => {
  let current = true
  onCleanup(() => { current = false })
  if (previousId !== undefined) directEntry = ''
  state.value = 'connecting'
  profile.value = null
  nativeOnly.value = false
  if (!id) return
  try {
    const response = await apiMethods.oneRemoteGetProfiles()
    if (current) profile.value = response?.data?.find(item => item.id === id) || null
  } catch {
    if (current) profile.value = null
  }
}, { immediate: true })

async function prepareSession(id, reason, signal) {
  const firstDirectVisit = reason === 'initial' && id === directEntry
  const cancelled = () => signal.aborted || !routeActive.value || document.hidden || id !== profileId.value
  directEntry = ''
  let response
  try {
    response = await apiMethods.oneRemoteGetStatus()
  } catch (error) {
    if ([401, 403, 404].includes(error?.statusCode || error?.response?.status)) {
      return { state: 'failed', message: error?.error || '当前无法访问 RDP 会话' }
    }
    throw error
  }
  if (cancelled()) return paused
  const info = response?.data
  if (info?.mode !== 'embedded' || !Array.isArray(info.managedSessions)) {
    return { state: 'failed', message: '当前无法查看内置 RDP 会话' }
  }
  const session = info.managedSessions.find(item => item.profileId === id)
  if (usesNativeDesktop(id, session, info?.nativeProfiles)) {
    nativeOnly.value = true
    return { state: 'disconnected', message: '此账号使用 ABGI 主机上的本机小窗，请返回管理页切换查看方式。' }
  }
  nativeOnly.value = false
  if (session?.desired) {
    if (['starting', 'connected', 'reconnecting'].includes(session.state)) return
    return { state: 'failed', message: session.lastError || '当前 RDP 连接不可用' }
  }
  if (reason === 'start' || (firstDirectVisit && route.query.skipStart !== '1')) {
    try {
      await apiMethods.oneRemoteStartProfile(id)
    } catch (error) {
      return { state: 'stopped', message: error?.error || error?.message || 'RDP 会话启动失败' }
    }
    return cancelled() ? paused : undefined
  }
  return { state: 'stopped', message: session?.lastError || 'RDP 会话已停止，可选择「启动连接」。' }
}

function leaveDesktop() {
  if (window.history.state?.back) router.back()
  else router.replace('/OneRemote')
}
async function toggleFullscreen() {
  if (document.fullscreenElement) await document.exitFullscreen()
  else await page.value?.requestFullscreen?.()
}
</script>

<style scoped>
.desktop-page { display: grid; grid-template-rows: auto minmax(0, 1fr); height: 100vh; height: 100dvh; min-width: 0; overflow: hidden; color: #e8edf2; background: #0e1114; }
header { display: flex; align-items: center; gap: 8px; min-height: 48px; padding: 0 8px; background: #181d22; }
header :deep(.ant-btn) { color: inherit; }
.identity { flex: 1; min-width: 0; }
.identity strong, .identity small { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.identity small, header span[role=status] { color: #b2bec9; font-size: 12px; }
.native-message { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 12px; min-height: 0; padding: 24px; color: #d8dfe6; background: #050607; text-align: center; }
.native-message span { color: #9eabb7; }
</style>

<style>
/* 独立桌面页使用深色渐变与玻璃工具栏，远程画面保持原始颜色。 */
html[data-theme="dark"] .desktop-page {
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 15% 0%, rgba(10, 132, 255, 0.08), transparent 60%), var(--abgi-bg);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-2: rgba(44, 44, 46, 0.78);
  --abgi-surface-hover: rgba(10, 132, 255, 0.14);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-field-border: var(--abgi-border);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #409cff;
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .desktop-page,
html[data-theme="dark"] .desktop-page .native-message {
  color: var(--abgi-text);
  background: var(--abgi-bg-gradient);
}
html[data-theme="dark"] .desktop-page header {
  color: var(--abgi-text);
  background: var(--abgi-surface);
  backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .desktop-page :is(.identity small, header span[role="status"], .native-message span) {
  color: var(--abgi-text-secondary);
}
html[data-theme="dark"] .desktop-page header .ant-btn:not(.ant-btn-primary) {
  color: var(--abgi-text);
  background: var(--abgi-surface-2);
  border-color: var(--abgi-field-border);
}
/* 连接按钮采用蓝色强调，普通工具悬停时显示系统蓝反馈。 */
html[data-theme="dark"] .desktop-page header .ant-btn:not(.ant-btn-primary):not(:disabled):hover {
  color: var(--abgi-accent-text);
  background: var(--abgi-surface-hover);
  border-color: var(--abgi-accent);
}
html[data-theme="dark"] .desktop-page .ant-btn-primary:not(:disabled) {
  color: var(--abgi-text);
  background: var(--abgi-accent);
  border-color: var(--abgi-accent);
}
</style>
