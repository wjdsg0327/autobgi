<template>
  <!-- 独立前缀让局部 Ant 控件避开 ABGI 遗留的全局 ant-* 强制样式。 -->
  <a-config-provider prefix-cls="mg-ant" :theme="mgAntdThemeConfig" :get-popup-container="mgPortalTarget" :get-target-container="mgPortalTarget">
  <main class="mg" :class="{ 'mg-dark': dark }">
    <!-- 桌面客户端的窄标题栏；仓库入口在宽屏、手机及空数据库状态下始终可用。 -->
    <header class="mg-titlebar">
      <router-link class="mg-brand" to="/" title="返回 ABGI 首页" aria-label="返回 ABGI 首页"><img :src="brand" alt=""><strong>望月</strong></router-link>
      <!-- 进程始终对应已保存的项目目录；首次启动创建数据库前也能操作。 -->
      <ProcessControls v-if="configuredPath" :key="configuredPath" ref="processControls" :project-dir="configuredPath" :saving="saving" @refresh-data="loadList()" />
      <div class="mg-caption-actions">
        <SnapshotPicker v-if="group?.snapshots.length && tab !== 'home' && tab !== 'overview' && (!accountTab || group.uid != null)" v-model="selected" :rows="group.snapshots" :latest="latestSnapshot" compact />
        <button v-if="configuredPath" type="button" @click="refreshPage({ manual: true })" :disabled="busy" aria-label="刷新数据" title="刷新数据"><RefreshCw :class="{ 'mg-spinning': busy }" /></button>
         <button type="button" @click="toggleTheme" :aria-label="themeLabel" :title="themeLabel"><component :is="themeMode === 'auto' ? Monitor : themeMode === 'dark' ? Moon : Sun" aria-hidden="true" /></button>
        <a class="mg-github" href="https://github.com/Capybara-sea/moongazer" target="_blank" rel="noopener noreferrer" aria-label="打开望月 GitHub 仓库（新窗口）" title="望月 GitHub 仓库"><GithubFilled aria-hidden="true" /></a>
      </div>
    </header>
    <div class="mg-shell" :class="{ 'mg-first-setup': !configuredPath }">
      <!-- 与望月相同的菜单顺序和分组；底部账号卡保留 ABGI 的账号切换能力。 -->
      <aside v-if="configuredPath" class="mg-side">
        <nav aria-label="望月导航">
          <template v-for="entry in tabs" :key="entry.id">
            <span v-if="entry.group" class="mg-group-label">{{ entry.group }}</span>
            <button :aria-label="entry.name" :aria-current="tab === entry.id ? 'page' : undefined" @click="tab = entry.id">
              <component :is="entry.icon" aria-hidden="true" /><span>{{ entry.name }}</span>
            </button>
          </template>
        </nav>
        <div class="mg-tools">
          <button class="mg-side-link" @click="settingOpen = !settingOpen; aboutOpen = false" :aria-expanded="settingOpen" aria-label="设置望月项目目录" title="设置望月项目目录"><Settings aria-hidden="true" /><span>设置</span></button>
          <button class="mg-side-link" @click="aboutOpen = !aboutOpen; settingOpen = false" :aria-expanded="aboutOpen" aria-label="关于望月" title="关于望月"><Info aria-hidden="true" /><span>关于</span></button>
        </div>
        <label v-if="group" class="mg-account">
          <MoongazerIcon :name="profilePictureIcon(account?.player?.profilePicture)" :path="dataPath" :alt="accountLabel" />
          <span class="mg-account-info"><strong>{{ accountLabel }}</strong><small>{{ group.uid == null ? 'UID 未记录' : 'UID ' + group.uid }}</small></span>
          <ChevronRight aria-hidden="true" />
          <span class="mg-connection"><span :class="{ error: listError }"><i></i> {{ listError ? '连接异常' : '数据库已连接' }}</span><small>{{ listError ? '请检查数据源' : '规划可保存' }}</small></span>
          <select aria-label="选择账号" v-model="accountChoice" @focus="loadNames">
            <option v-for="(entry, i) in groups" :key="entry.uid ?? 'no-uid'" :value="entry.uid">
              {{ names[entry.uid] || ('账号 ' + (i + 1)) }}{{ entry.uid == null ? '' : ' · UID ' + entry.uid }}
            </option>
          </select>
        </label>
      </aside>
      <section ref="scrollArea" class="mg-viewport" aria-label="望月内容">
        <div class="mg-main">
        <!-- 关于和设置沿用客户端侧栏位置，说明当前只读视图及资源许可。 -->
        <section v-if="aboutOpen" class="mg-source mg-panel">
          <h2>关于望月</h2><p>此页读取本机望月数据库，展示账号快照与祈愿记录，并可保存规划中的角色目标。</p>
          <div class="mg-toolbar"><a href="https://github.com/Capybara-sea/moongazer" target="_blank" rel="noopener noreferrer">望月 GitHub 仓库</a><router-link to="/">返回 ABGI 首页</router-link></div>
          <!-- 频道入口无需后端支持，手机扫码与外链均使用上游官方资源。 -->
<!--          <section class="mg-channel"><h3>{{ text.about.channel }}</h3><p>{{ text.about.channelName }} <code>{{ text.about.channelNumber }}</code>{{ text.about.channelRest }}</p>-->
<!--            <div class="mg-toolbar"><button type="button" class="mg-btn" @click="copyChannelNumber">{{ text.about.copyChannelNumber }}</button><button type="button" class="mg-btn" @click="channelDialog.showModal()">{{ text.about.showChannelQr }}</button><a class="mg-btn" href="https://pd.qq.com/s/0ed4duqwl5" target="_blank" rel="noopener noreferrer">{{ text.about.openChannel }}</a></div>-->
<!--            <small v-if="channelStatus" role="status">{{ channelStatus }}</small>-->
<!--          </section>-->
          <small><a :href="licenseURL" download="Moongazer-LICENSE.txt">开源许可</a> · <a :href="sourcesURL" download="Moongazer-数据来源.md">图鉴来源</a> · <a :href="fontLicenseURL" download="Sarasa-OFL.txt">字体许可</a> · <a :href="iconLicenseURL" download="Lucide-LICENSE.txt">图标许可</a></small>
        </section>
        <!-- 读取共享设置时只提示进度或重试；服务端确认未配置后才显示首次设置。 -->
        <div v-if="configError" role="alert" class="mg-notice">{{ configError }} <button class="mg-btn" @click="loadConfig">重试</button></div>
        <div v-else-if="configuredPath === null" role="status" class="mg-notice">正在读取望月项目目录…</div>
        <form v-else-if="!configuredPath || settingOpen" class="mg-source mg-panel" @submit.prevent="loadList({ directory: draftPath.trim(), manual: true })">
          <label for="mg-path">望月项目目录</label>
          <div class="mg-toolbar">
            <input id="mg-path" type="text" v-model="draftPath" required :disabled="saving" :placeholder="detectedDir || '填写 Moongazer.exe 所在目录'"
              :aria-invalid="saveError ? 'true' : undefined" :aria-describedby="saveError ? 'mg-path-hint mg-path-error' : 'mg-path-hint'" spellcheck="false">
            <button class="mg-btn primary" type="submit" :disabled="!draftPath.trim() || saving">{{ saving ? '正在验证…' : '保存' }}</button>
          </div>
          <small id="mg-path-hint">填写运行 ABGI 的电脑上 Moongazer.exe 所在的目录。保存后，访问此 ABGI 的设备共用该目录。</small>
          <small v-if="saveError" id="mg-path-error" class="mg-save-error" role="alert">{{ saveError }}</small>
          <small v-if="resolvedPath && !listError && !saveError && draftPath.trim() === configuredPath" role="status">已找到数据库 · {{ resolvedPath }}</small>
        </form>
        <div v-if="listError" role="alert" class="mg-notice">{{ listError }} <button class="mg-btn" @click="loadList({ manual: true })" :disabled="busy">重试</button></div>
        <!-- 首次安装尚未建库时，各工作页展示同步指引，随后自动切换为真实数据库内容。 -->
        <div v-if="awaitingDatabase && !listError" class="mg-notice" role="status"><h2>等待望月创建数据库</h2>请启动望月并完成首次同步。</div>
        <div v-else-if="configuredPath && busy && !resolvedPath && !listError" class="mg-notice" role="status">正在读取望月数据库…</div>
        <div v-else-if="resolvedPath && !snapshot && !showWishPage && !listError" class="mg-notice"><h2>暂无快照</h2>在望月客户端同步或导入账号数据后，此页会自动更新。
          <button v-if="fallbackWishUid" class="mg-btn" @click="tab = 'wishes'">查看已导入的祈愿记录</button>
        </div>
        <!-- 切换数据库或账号才重建工作页；同一账号刷新时保留搜索、分页和展开状态。 -->
        <template v-if="snapshot || showWishPage" :key="accountKey">
          <p v-if="detailError && (!accountTab || group?.uid != null)" role="alert" class="mg-notice">{{ detailError }} <button class="mg-btn" @click="detailRetry++">重试</button></p>
          <p v-if="!accountTab && !snapshot.hasRaw" class="mg-notice">此快照仅保留摘要（时间、数量、摩拉和原石），无法查看明细。</p>
          <JournalHome v-if="tab === 'home'" :revision="revision" :uid="group.uid" :snapshot="displayedSnapshot" :snapshots="group.snapshots" :account="account" :path="dataPath" @select="openSnapshot" @navigate="tab = $event" />
          <Overview v-else-if="tab === 'overview'" :revision="revision" :uid="group.uid" :snapshot="displayedSnapshot" :latest="snapshot.id === latestSnapshot.id" :snapshots="group.snapshots" :account="account" :path="dataPath" @select="openSnapshot" @navigate="tab = $event">
            <template #snapshot><SnapshotPicker v-model="selected" :rows="group.snapshots" :latest="latestSnapshot" /></template>
          </Overview>
          <!-- 导入祈愿的 UID 只用于祈愿页。匿名快照仅在没有祈愿账号时用于解释空状态。 -->
          <p v-else-if="showWishPage && !wishUid && fallbackWishError" role="alert" class="mg-notice">{{ fallbackWishError }} <button class="mg-btn" @click="loadList({ manual: true })">重试</button></p>
          <WishesAndPlan v-else-if="accountTab" :key="accountKey" :revision="revision" :tab="tab" :uid="tab === 'wishes' ? wishUid : group?.uid"
            :snapshot="tab === 'planner' || group?.uid === wishUid ? displayedSnapshot : null" :account="group?.uid != null ? account : null" :path="dataPath"
            :preselect="plannerPreselect" :locate-goal="plannerLocateGoal" @handled="clearPlannerJump" />
          <!-- 配装接收完整快照上下文，摘要快照也可进入并由页面解释空状态。 -->
          <GearPage v-else-if="tab === 'gear'" :uid="group?.uid" :snapshot="displayedSnapshot" :snapshots="group?.snapshots ?? []" :account="account" :path="dataPath" :revision="revision" :data-path="dataPath" :on-navigate="navigateFromGear" />
          <template v-else-if="account">
            <Collections v-if="tab === 'collection'" :account="account" :path="dataPath" :taken-at="displayedSnapshot.takenAt" />
            <Inventory v-else :key="tab" :tab="tab" :account="account" :previous="comparison?.account" :comparing="previousBusy" :path="dataPath" :taken-at="displayedSnapshot.takenAt" :wishes="wishes" :plan="inventoryPlan" @plan-goal="openPlanner" />
          </template>
          <p v-else-if="detailsBusy" class="mg-notice" role="status">正在读取快照明细…</p>
        </template>
        </div>
      </section>
    </div>
    <!-- 原生模态对话框支持 Escape 和焦点回退，点击遮罩也能关闭。 -->
    <dialog ref="channelDialog" class="mg-channel-dialog" aria-labelledby="mg-channel-title" @click="($event.target === channelDialog) && channelDialog.close()">
      <h2 id="mg-channel-title">{{ text.about.channel }}</h2><img :src="channelQr" :alt="text.about.channelQrAlt"><p>{{ text.about.channelQrHint }}</p>
      <form method="dialog"><button class="mg-btn" autofocus>{{ text.about.closeGroupQr }}</button></form>
    </dialog>
  </main>
  <!-- 与内容根并列，避免内容区裁切浮层，同时继承相同的明暗令牌。 -->
  <div id="mg-portal-root" ref="portalRoot" class="mg-portal" :class="{ 'mg-dark': dark }"></div>
  </a-config-provider>
</template>

<script setup>
import { computed, defineAsyncComponent, onMounted, onBeforeUnmount, provide, ref, shallowRef, watch } from 'vue'
import { theme as antdTheme } from 'ant-design-vue'
import { useTheme } from '@/composables/useTheme'
import { GithubFilled } from '@ant-design/icons-vue'
import { Backpack, ChevronRight, ClipboardList, Gem, House, Info, LayoutDashboard, Library, Monitor, Moon, RefreshCw, Settings, SlidersHorizontal, Sparkles, Sun, Sword, Users } from '@lucide/vue'
import { api } from '@/utils/api/client'
import brand from './moongazer/icon.png'
import { text } from './moongazer/upstream/i18n'
import MoongazerIcon from './moongazer/MoongazerIcon.vue'
import ProcessControls from './moongazer/ProcessControls.vue'
import SnapshotPicker from './moongazer/SnapshotPicker.vue'
import { profilePictureIcon } from './moongazer/upstream/domain/overviewData'
import licenseURL from './moongazer/upstream/LICENSE?url'
import iconLicenseURL from './moongazer/upstream/LUCIDE-LICENSE.txt?url'
import fontLicenseURL from './moongazer/fonts/OFL.txt?url'
import sourcesURL from './moongazer/data/SOURCES.md?url'
import { getData, preference, useMoongazerData } from './moongazer/client'
import { groupAccounts, latestKept, newestAccount } from './moongazer/upstream/domain/accounts'
import { parseAccount } from './moongazer/upstream/domain/account'
import { setTraveler } from './moongazer/upstream/domain/names'
import { characterData, weaponData } from './moongazer/upstream/domain/names'
import { compareIds, itemOf } from './moongazer/upstream/domain/wishes'
import { parsePlan } from './moongazer/upstream/domain/savedPlan'
import './moongazer/theme.css'

// 各工作页按需载入，首次进入总览只读取必要的快照。
const Overview = defineAsyncComponent(() => import('./moongazer/Overview.vue'))
const JournalHome = defineAsyncComponent(() => import('./moongazer/JournalHome.vue'))
const Inventory = defineAsyncComponent(() => import('./moongazer/Inventory.vue'))
const Collections = defineAsyncComponent(() => import('./moongazer/Collections.vue'))
const WishesAndPlan = defineAsyncComponent(() => import('./moongazer/WishesAndPlan.vue'))
const GearPage = defineAsyncComponent(() => import('./moongazer/gear/GearPage.vue'))
const tabs = [
  { id: 'home', name: '首页', icon: House },
  { id: 'overview', name: '总览', icon: LayoutDashboard, group: '账号数据' }, { id: 'characters', name: '角色', icon: Users },
  { id: 'weapons', name: '武器', icon: Sword }, { id: 'artifacts', name: '圣遗物', icon: Gem },
  { id: 'materials', name: '背包', icon: Backpack }, { id: 'collection', name: '收集', icon: Library },
  { id: 'wishes', name: '祈愿', icon: Sparkles }, { id: 'planner', name: '规划', icon: ClipboardList, group: '养成' },
  { id: 'gear', name: '配装', icon: SlidersHorizontal },
]
const tab = ref('home')
const accountTab = computed(() => tab.value === 'wishes' || tab.value === 'planner')
// 首次跟随 ABGI；读取旧二态偏好后保持原选择，后续仅保存新的三态键。
const { isDark: globalDark } = useTheme()
function readThemeMode() {
  try {
    const value = localStorage.getItem('abgi.moongazer.themeMode') ?? localStorage.getItem('abgi.moongazer.theme')
    return ['auto', 'light', 'dark'].includes(value) ? value : 'auto'
  } catch { return 'auto' }
}
const themeMode = ref(readThemeMode())
const dark = computed(() => themeMode.value === 'auto' ? globalDark.value : themeMode.value === 'dark')
const themeModes = ['auto', 'light', 'dark']
const themeNames = { auto: '跟随 ABGI', light: '明亮', dark: '深色' }
const themeLabel = computed(() => `主题：${themeNames[themeMode.value]}；点击切换为${themeNames[themeModes[(themeModes.indexOf(themeMode.value) + 1) % 3]]}`)
function toggleTheme() {
  themeMode.value = themeModes[(themeModes.indexOf(themeMode.value) + 1) % 3]
  try { localStorage.setItem('abgi.moongazer.themeMode', themeMode.value) } catch { /* 隐私模式下保留本次会话选择。 */ }
}
// 统一浮层容器的函数同时供 Ant 与自定义 Teleport 使用，挂载前回退内容根。
const portalRoot = ref(null)
const mgPortalTarget = () => portalRoot.value ?? document.querySelector('.mg') ?? document.body
provide('mgPortalTarget', mgPortalTarget)
provide('mgDark', dark)
const mgAntdThemeConfig = computed(() => ({
  inherit: false,
  algorithm: dark.value ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm,
  token: {
    colorPrimary: '#2864d3', colorBgBase: dark.value ? '#0d1528' : '#eff3fb',
    colorBgContainer: dark.value ? '#18243a' : '#f7f9fe', colorBgElevated: dark.value ? '#19263d' : '#fafcff',
    colorText: dark.value ? '#f1f5f9' : '#141c30', colorTextSecondary: dark.value ? '#a7b6cf' : '#55617c',
    colorError: dark.value ? '#f87171' : '#c53732', borderRadius: 10,
    fontFamily: '"ABGI Moongazer Sarasa", "Microsoft YaHei UI", sans-serif',
  },
}))
// 配装可直接传页签字符串；规划跳转继续沿用已有预选和定位协议。
function navigateFromGear(target, detail) {
  const destination = typeof target === 'string' ? target : target?.tab ?? target?.id
  if (destination === 'planner') openPlanner(detail ?? target?.detail ?? target)
  else if (tabs.some(entry => entry.id === destination)) tab.value = destination
}
// null 表示尚未取得共享设置，空串表示 ABGI 尚未配置望月。
const configuredPath = ref(null)
const draftPath = ref('')
const configError = ref('')
const resolvedPath = ref('')
const awaitingDatabase = ref(false)
const detectedDir = ref('')
const processControls = ref(null)
const settingOpen = ref(false)
const aboutOpen = ref(false)
// 二维码使用上游 assets/community/qq-channel.svg 完整原文件的 Base64，含末尾换行，不改写路径。
const channelDialog = ref(null)
const channelStatus = ref('')
const channelQr = 'data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAzNyAzNyI+PHRpdGxlPlFRIGNoYW5uZWwgcGQ2ODQ5NDM2MDwvdGl0bGU+PHBhdGggZmlsbD0iI2ZmZiIgZD0iTTAgMGgzN3YzN2gtMzd6Ii8+PHBhdGggc2hhcGUtcmVuZGVyaW5nPSJjcmlzcEVkZ2VzIiBzdHJva2U9IiMwMDAiIGQ9Ik00IDQuNWg3bTIgMGg0bTEgMGgybTEgMGgxbTQgMGg3bS0yOSAxaDFtNSAwaDFtNCAwaDFtMSAwaDFtMyAwaDFtMSAwaDFtMiAwaDFtNSAwaDFtLTI5IDFoMW0xIDBoM20xIDBoMW0xIDBoMW00IDBoMW0xIDBoMW0xIDBoMW00IDBoMW0xIDBoM20xIDBoMW0tMjkgMWgxbTEgMGgzbTEgMGgxbTkgMGgxbTEgMGgxbTMgMGgxbTEgMGgzbTEgMGgxbS0yOSAxaDFtMSAwaDNtMSAwaDFtMSAwaDJtMiAwaDFtMiAwaDJtMyAwaDFtMSAwaDFtMSAwaDNtMSAwaDFtLTI5IDFoMW01IDBoMW0xIDBoM20xIDBoMW00IDBoMW0xIDBoMm0xIDBoMW01IDBoMW0tMjkgMWg3bTEgMGgxbTEgMGgxbTEgMGgxbTEgMGgxbTEgMGgxbTEgMGgxbTEgMGgxbTEgMGg3bS0xOCAxaDFtMSAwaDFtMSAwaDRtMSAwaDFtLTIwIDFoMW0yIDBoMW0xIDBoMW0xIDBoMW0xIDBoMm0xIDBoMm0xIDBoMm0xIDBoMW0xIDBoMW0xIDBoMm0xIDBoMW0tMjcgMWgxbTEgMGgybTMgMGgxbTUgMGgybTMgMGgxbTMgMGgzbTIgMGgybS0yNCAxaDJtMiAwaDFtMyAwaDFtMiAwaDJtMiAwaDJtMyAwaDJtMSAwaDFtLTI4IDFoMW0xIDBoMW0xIDBoMW0zIDBoM20xIDBoMm0xIDBoM20xIDBoMm0zIDBoMW0xIDBoMm0tMjggMWgxbTEgMGgxbTIgMGgybTQgMGgxbTEgMGgybTEgMGgxbTEgMGgybTIgMGgxbTQgMGgxbS0yOSAxaDFtMSAwaDFtMiAwaDFtMiAwaDFtMSAwaDFtMSAwaDRtMSAwaDFtNCAwaDFtMSAwaDFtMSAwaDFtMSAwaDFtLTI4IDFoMW0xIDBoMm0xIDBoMW0yIDBoMW0xIDBoMW0xIDBoMW0xIDBoNG0zIDBoMW0xIDBoMW0yIDBoMm0tMjYgMWgxbTMgMGgybTEgMGgxbTIgMGgybTIgMGgxbTMgMGgzbTEgMGgxbTIgMGgxbS0yOCAxaDJtMyAwaDFtMiAwaDFtMSAwaDFtMSAwaDFtMyAwaDNtNyAwaDJtLTI5IDFoMm02IDBoMm0xIDBoMW0yIDBoMW0xIDBoMW00IDBoNm0xIDBoMW0tMjcgMWgxbTMgMGgybTEgMGg2bTEgMGgybTUgMGgxbTEgMGgybTEgMGgxbS0yNiAxaDNtMSAwaDFtMiAwaDNtMSAwaDFtMiAwaDJtMSAwaDFtMiAwaDFtMyAwaDFtLTI4IDFoMm0yIDBoNG0xIDBoM20xIDBoM20xIDBoOW0xIDBoMm0tMjEgMWgxbTIgMGgybTIgMGgybTEgMGgxbTEgMGgxbTMgMGgxbTEgMGgxbTEgMGgxbS0yOSAxaDdtMiAwaDJtMSAwaDRtMSAwaDRtMSAwaDFtMSAwaDFtMyAwaDFtLTI5IDFoMW01IDBoMW0yIDBoMW0xIDBoMW0xIDBoMm0xIDBoNW0zIDBoMm0tMjYgMWgxbTEgMGgzbTEgMGgxbTEgMGgzbTEgMGgxbTEgMGgxbTMgMGg3bTIgMGgybS0yOSAxaDFtMSAwaDNtMSAwaDFtMiAwaDFtMSAwaDFtNSAwaDJtNCAwaDFtMyAwaDFtLTI4IDFoMW0xIDBoM20xIDBoMW0zIDBoM20xIDBoM20xIDBoNG0zIDBoNG0tMjkgMWgxbTUgMGgxbTEgMGgzbTEgMGgxbTEgMGg0bTIgMGgxbTEgMGgybTMgMGgybS0yOSAxaDdtMiAwaDFtMSAwaDNtMyAwaDFtMiAwaDFtMyAwaDFtMiAwaDEiLz48L3N2Zz4K'
// 剪贴板仅在安全上下文可用，失败时保留可手选的频道号并明确提示。
async function copyChannelNumber() {
  try { await navigator.clipboard.writeText(text.about.channelNumber); channelStatus.value = text.about.channelNumberCopied }
  catch { channelStatus.value = text.about.channelCopyFailed }
}
const dataPath = computed(() => resolvedPath.value || configuredPath.value)
const rows = shallowRef([])
const names = ref({})
const groups = computed(() => groupAccounts(rows.value, []))
// UID 在历史清理后仍稳定，undefined 表示尚未选择，null 是未记录 UID 的账号组。
const selectedUid = ref()
const group = computed(() => groups.value.find(entry => entry.uid === selectedUid.value) ?? newestAccount(groups.value, rows.value))
// 望月允许单独导入祈愿，可能尚无任何快照。只有祈愿工作页采用该数据库的备选账号。
const fallbackWishUid = ref(null)
const fallbackWishError = ref('')
const wishUid = computed(() => group.value?.uid ?? fallbackWishUid.value)
const showWishPage = computed(() => tab.value === 'wishes' && !!resolvedPath.value)
const accountKey = computed(() => JSON.stringify([configuredPath.value, dataPath.value, tab.value === 'wishes' ? wishUid.value : group.value?.uid]))
const selected = ref(null)
const accountChoice = computed({
  get: () => group.value?.uid,
  set(uid) { selectedUid.value = uid; selected.value = null },
})
const latestSnapshot = computed(() => group.value && (latestKept(group.value) ?? group.value.snapshots[0]))
const snapshot = computed(() => (tab.value !== 'home' ? group.value?.snapshots.find(s => s.id === selected.value) : null) ?? latestSnapshot.value)
// 账号文档随每次成功轮询更新，快照原文另按内容指纹或手动重试读取。
const revision = ref(0)
const detailRetry = ref(0)
const busy = ref(false)
const saving = ref(false)
const saveError = ref('')
const listError = ref('')
// 内容独立滚动，每次切换页面或打开数据源时将新区域带回视口。
const scrollArea = ref(null)
watch(tab, () => {
  settingOpen.value = aboutOpen.value = false
  if (scrollArea.value) scrollArea.value.scrollTop = 0
})
watch([settingOpen, aboutOpen], ([settings, about]) => { if ((settings || about) && scrollArea.value) scrollArea.value.scrollTop = 0 })
let listRequest
let configRequest
let nameRequest
let timer
let rowsSignature = ''

// 修正输入后由下一次保存给出校验结果。
watch(draftPath, () => { saveError.value = '' })
function openSnapshot(row) { selected.value = row.id === latestSnapshot.value?.id ? null : row.id; tab.value = 'overview' }

// 展开账号选择器时才补取其他账号昵称，一次只读一份原文，切库后丢弃旧结果。
async function loadNames() {
  if (nameRequest) return
  const request = new AbortController()
  nameRequest = request
  const path = dataPath.value
  try {
    for (const other of groups.value) {
      if (names.value[other.uid] || other.uid === group.value?.uid) continue
      const kept = latestKept(other)
      if (!kept) continue
      try {
        const raw = await getData('export', { id: kept.id, path }, request.signal)
        if (request.signal.aborted) return
        if (raw?.gi_player?.nickname && !names.value[other.uid]) names.value[other.uid] = raw.gi_player.nickname
      } catch { if (request.signal.aborted) return } // 过期快照仍然可以通过 UID 选中。
    }
  } finally { if (nameRequest === request) nameRequest = null }
}
watch([configuredPath, dataPath], () => { nameRequest?.abort(); nameRequest = null })

// 仅在服务端没有共享目录时预填浏览器遗留值，保存动作由用户明确触发。
async function loadConfig() {
  configRequest?.abort()
  const request = new AbortController()
  configRequest = request
  configError.value = ''
  try {
    const result = await api.get('/api/moongazer/config', { signal: request.signal })
    if (request.signal.aborted) return
    if (typeof result?.projectDir !== 'string') throw Error('望月项目目录配置格式错误')
    configuredPath.value = result.projectDir.trim()
    draftPath.value = configuredPath.value || preference('path').trim()
    if (configuredPath.value) {
      loadList({ manual: true })
      startPolling()
    }
  } catch (error) {
    if (!request.signal.aborted) configError.value = error.error || error.message || '读取望月共享项目目录失败'
  } finally {
    if (configRequest === request) configRequest = null
  }
}

// 后台轮询只替换有变化的列表，手动刷新也重读当前快照，避免相同 ID 的缓存掩盖更新。
async function loadList({ manual = false, directory } = {}) {
  // 保存由后端验证、持久化并返回快照；刷新和轮询使用服务端此刻的共享设置。
  const submitting = directory !== undefined
  const requestedPath = submitting ? directory : configuredPath.value
  if (!requestedPath || saving.value || (!manual && (listRequest || document.hidden))) return
  listRequest?.abort()
  const request = new AbortController()
  listRequest = request
  busy.value = manual
  saving.value = submitting
  try {
    const result = submitting
      ? await api.put('/api/moongazer/config', { projectDir: directory }, { signal: request.signal })
      : await api.get('/api/moongazer/snapshots', { signal: request.signal })
    if (request.signal.aborted) return
    // 只有服务端确认目录可用且尚未建库时才接受空路径；真正的打开错误沿用原错误提示。
    const waiting = result?.awaitingDatabase === true
    if (!Array.isArray(result?.data) || !result.projectDir || typeof result.path !== 'string' ||
        (waiting ? result.path !== '' || result.data.length !== 0 : !result.path)) throw Error('望月快照列表格式错误')
    const switched = configuredPath.value !== result.projectDir || resolvedPath.value !== result.path
    if (switched) { selected.value = null; selectedUid.value = undefined; names.value = {} }
    awaitingDatabase.value = waiting
    resolvedPath.value = result.path
    detectedDir.value = result.projectDir
    // 其他设备可以更改共享目录，刷新时保留用户尚未提交的编辑。
    configuredPath.value = result.projectDir
    if (submitting || draftPath.value.trim() === requestedPath) draftPath.value = configuredPath.value
    const signature = JSON.stringify(result.data)
    if (switched || signature !== rowsSignature) {
      rows.value = result.data
      rowsSignature = signature
    }
    // 祈愿导入可单独变化；同库临时查询失败时保留已打开的账号，切库时立即隔离。
    fallbackWishError.value = waiting ? '' : result.fallbackWishError || ''
    if (waiting) fallbackWishUid.value = null
    else if (!fallbackWishError.value || switched) fallbackWishUid.value = result.fallbackWishUid ?? null
    // 固定首次展示的账号，其他账号写入时保留当前位置；所选账号或历史真的消失时才回退。
    if (selectedUid.value !== group.value?.uid) {
      selectedUid.value = group.value?.uid
      selected.value = null
    }
    if (selected.value != null && !group.value?.snapshots.some(s => s.id === selected.value)) selected.value = null
    listError.value = ''
    if (submitting) {
      saveError.value = ''
      settingOpen.value = false
      startPolling()
    }
    revision.value++
    if (manual) detailRetry.value++
  } catch (error) {
    if (!request.signal.aborted) {
      const message = error.error || error.message || '读取望月数据库失败'
      if (submitting) saveError.value = message
      else if (manual || !resolvedPath.value) listError.value = message
      // 尚未连通时方便修正目录；已有结果时保留页面和滚动位置，下一轮自动重试。
      if (!resolvedPath.value && manual) settingOpen.value = true
    }
  } finally {
    if (listRequest === request) { listRequest = null; busy.value = false; saving.value = false }
  }
}

// 跟随最新快照时允许保留上次读到的内容，主动选历史、换账号或换库时立即隔离旧结果。
const detailScope = computed(() => JSON.stringify([configuredPath.value, dataPath.value, group.value?.uid, tab.value === 'home' ? null : selected.value]))
function useSnapshotDetail(source, { keepWhileFollowing = false } = {}) {
  const data = shallowRef(null)
  const loading = ref(false)
  const error = ref('')
  let pending
  let loadedKey = ''
  watch([source, detailScope, revision, detailRetry], async ([row, scope, , retry], [, previousScope, , previousRetry]) => {
    const forced = retry !== previousRetry
    const key = row?.hasRaw ? JSON.stringify([scope, row.id, row.contentHash]) : ''
    // 同一目标的慢请求可以跨过多轮刷新；不同目标的迟到响应则丢弃。
    if (pending?.key === key) return
    pending?.controller.abort()
    pending = null
    if (!key || scope !== previousScope || (!keepWhileFollowing && data.value?.row.id !== row.id)) {
      data.value = null
      loadedKey = ''
      error.value = ''
    }
    loading.value = false
    if (!key || (row.contentHash && key === loadedKey && !forced)) return

    // 旧库可能没有哈希，这时随轮询重读。已有内容一直展示到新原文解析成功。
    const controller = new AbortController()
    pending = { key, controller }
    loading.value = !data.value
    try {
      const raw = await getData('export', { id: row.id, path: dataPath.value }, controller.signal)
      if (controller.signal.aborted) return
      if (!raw) throw Error('此快照的原文已被望月清理，请刷新快照列表。')
      data.value = { row, account: parseAccount(raw) }
      loadedKey = key
      error.value = ''
    } catch (cause) {
      // 临时读取失败保留可用结果，清除成功标记使下一轮可以重试同一编号。
      if (!controller.signal.aborted) {
        loadedKey = ''
        if (!data.value || forced) error.value = cause?.error || cause?.message || '读取快照明细失败'
      }
    } finally {
      if (pending?.controller === controller) { pending = null; loading.value = false }
    }
  })
  onBeforeUnmount(() => pending?.controller.abort())
  return { data, loading, error }
}

// 让页面标题与当前可见的原文一致；同一原文的时间、摘要和实时状态仍跟随最新列表。
const { data: detail, loading: detailsBusy, error: detailError } = useSnapshotDetail(snapshot, { keepWhileFollowing: true })
const account = computed(() => detail.value?.account)
// 角色详情仅需同账号祈愿原文，按需加载并在账号或数据库切换时隔离旧请求。
const inventorySource = { get path() { return dataPath.value }, get revision() { return revision.value } }
const inventoryUid = () => tab.value === 'characters' ? group.value?.uid : null
const { data: wishes } = useMoongazerData(inventorySource, 'wishes', inventoryUid, {
  initial: [],
  // 详情卡需要解包后的祈愿记录，与祈愿页保持相同的星级补全和编号排序。
  parse: doc => (doc?.records ?? []).map(([id, gachaType, itemId, rank, time, name]) => {
    const item = itemOf(itemId)
    const data = item && (item.kind === 'characters' ? characterData(item.key) : weaponData(item.key))
    return { id: String(id), gachaType, itemId, rank: rank > 0 ? Number(rank) : data?.rarity ?? null, time, name }
  }).sort((a, b) => compareIds(a.id, b.id)),
})
// 角色详情据此区分「加入规划」和「查看规划」，避免已有目标仍显示添加入口。
const { data: inventoryPlan } = useMoongazerData(inventorySource, 'planner', inventoryUid, { parse: parsePlan })
const plannerPreselect = ref(null)
const plannerLocateGoal = ref('')
function openPlanner(detail) {
  plannerPreselect.value = detail?.preselect ?? (typeof detail === 'string' || detail?.key ? detail : null)
  plannerLocateGoal.value = detail?.locateGoal ?? ''
  tab.value = 'planner'
}
function clearPlannerJump() {
  plannerPreselect.value = null
  plannerLocateGoal.value = ''
}
// 已消费或主动离开的跳转不会污染下一次进入规划，也不会跨账号沿用。
watch([dataPath, () => group.value?.uid], clearPlannerJump)
watch(tab, (value, previous) => { if (previous === 'planner' && value !== 'planner') clearPlannerJump() })
const displayedSnapshot = computed(() => {
  const loaded = detail.value?.row
  const target = snapshot.value
  return loaded && (loaded.id !== target?.id || loaded.contentHash !== target?.contentHash) ? loaded : target
})
const accountLabel = computed(() => names.value[group.value?.uid] || account.value?.player?.nickname || ('账号 ' + (groups.value.indexOf(group.value) + 1)))
watch(account, parsed => {
  setTraveler(parsed?.traveler)
  if (parsed?.player?.nickname && detail.value.row.id === latestSnapshot.value?.id) names.value[group.value.uid] = parsed.player.nickname
})

// 仅在对比页读取可见快照的上一份原文，防止把不同时间点的差值混在一起。
const older = computed(() => {
  if (!group.value || !displayedSnapshot.value || !['characters', 'materials'].includes(tab.value)) return null
  const list = group.value.snapshots
  const index = list.findIndex(s => s.id === displayedSnapshot.value.id)
  return index < 0 ? null : list.slice(index + 1).find(s => s.hasRaw) ?? null
})
const { data: comparison, loading: previousBusy } = useSnapshotDetail(older)

// 状态和数据库共用可见页的刷新节奏，各自的慢请求或错误不会挡住另一项。
function refreshPage(options = {}) {
  if (document.hidden && !options.manual) return
  processControls.value?.refresh()
  loadList(options)
}

// 可见时每 15 秒检查一次，从后台回来立即补读；离开工作页后释放监听和请求。
function startPolling() {
  if (timer == null) timer = window.setInterval(() => refreshPage(), 15000)
}
function onVisibilityChange() {
  if (!document.hidden) refreshPage()
}
onMounted(() => {
  document.addEventListener('visibilitychange', onVisibilityChange)
  loadConfig()
})
onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', onVisibilityChange)
  window.clearInterval(timer)
  configRequest?.abort()
  listRequest?.abort()
  nameRequest?.abort()
})
</script>

<style scoped>
/* 关于区和二维码只使用局部样式，沿用现有明暗主题变量。 */
.mg-channel { margin-block:16px; display:grid; gap:8px }
.mg-channel-dialog { width:min(360px,calc(100vw - 32px)); max-height:calc(100dvh - 32px); overflow:auto; padding:24px; border:1px solid var(--mg-rim-side); border-top-color:var(--mg-rim-top); border-bottom-color:var(--mg-rim-bottom); border-radius:18px; background:var(--mg-glass-overlay); color:var(--mg-text); backdrop-filter:var(--mg-glass-blur); -webkit-backdrop-filter:var(--mg-glass-blur); box-shadow:var(--mg-glass-pop-shadow); text-align:center }
.mg-channel-dialog::backdrop { background:var(--mg-overlay-scrim) }
.mg-channel-dialog img { display:block; width:240px; max-width:100%; margin:12px auto; image-rendering:pixelated }
.mg-channel-dialog p { margin-block:12px }
</style>
