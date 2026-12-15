<template>
  <div class="cooking-page">
    <div class="cooking-shell">
      <!-- 页头保持账户、扫描时间与保存操作可见，进度来源始终对应当前账户。 -->
      <nav class="cooking-nav"><a-button type="text" :disabled="saving" @click="goBack"><ArrowLeftOutlined />返回背包</a-button><span>AutoBGI / 料理手账</span><a-button :disabled="!canEdit || loading || saving" @click="openSettings"><SettingOutlined />计划设置</a-button></nav>
      <header class="cooking-header"><div><span class="eyebrow">收集进度与食材计划</span><h1>原神料理进度表</h1><p>分别记录每种品质，按已有库存安排接下来的料理。</p></div><div class="header-mark" aria-hidden="true"><BookOutlined /></div></header>
      <section class="account-bar" aria-label="料理计划账户">
        <label for="cooking-account">扫描账户</label><a-select id="cooking-account" :value="selectedAccount === null ? undefined : selectedAccount" :loading="accountLoading" :disabled="accountLoading || saving || !accounts.length" :options="accountOptions" placeholder="暂无扫描账户" aria-label="选择料理扫描账户" class="account-select" @change="changeAccount" />
        <a-button :loading="loading || accountLoading" :disabled="saving" @click="refresh"><ReloadOutlined />刷新库存</a-button>
        <div class="snapshot-caption"><span>扫描时间</span><strong>{{ result?.snapshot?.time || '暂无扫描记录' }}</strong></div>
      </section>
      <a-alert v-if="error" type="error" show-icon :message="error" class="page-alert" />
      <a-alert v-if="!accountLoading && !accounts.length && !error" type="info" show-icon message="暂无扫描账户，可先浏览料理目录。运行背包扫描后刷新即可设置计划。" class="page-alert" />
      <a-spin :spinning="loading || accountLoading">
        <template v-if="result">
          <!-- 总览直接使用后台全账户结果，列表筛选不会改变目标分母。 -->
          <section class="summary-grid" aria-label="当前账户收集总览">
            <article v-for="card in summaryCards" :key="card.label" class="summary-card"><div class="summary-title"><span>{{ card.label }}</span><span>{{ card.summary.enabled ? `${number(card.summary.achieved)} / ${number(card.summary.enabled)} 项达标${card.summary.unknown ? ' · 已知项进度' : ''}` : '未设置目标' }}</span></div><strong class="summary-value">{{ card.summary.enabled ? percent(summaryProgress(card.summary)) : '—' }}</strong><div class="summary-meter"><span :style="{ width: `${summaryProgress(card.summary) == null ? 0 : Math.max(0, Math.min(100, summaryProgress(card.summary) * 100))}%` }"></span></div><p>已知 {{ number(card.summary.known) }} 项 · 未知 {{ number(card.summary.unknown) }} 项</p><div class="summary-bottom"><span>已知完成量 <b>{{ number(card.summary.completed) }}</b></span><span>已知剩余 <b>{{ number(card.summary.remaining) }}</b></span></div></article>
            <article class="summary-card estimate-card"><div class="summary-title"><span>已知价格项材料估算</span><span v-if="result.estimates.incomplete" class="warning-label">部分估算</span></div><strong class="summary-value">{{ number(result.estimates.knownCost) }}<small>摩拉</small></strong><p>缺料 {{ number(result.estimates.shortageKinds) }} 种 · 库存未知 {{ number(result.estimates.unknownInventory) }} 种</p><div class="summary-bottom"><span>累计加工 <b>{{ number(result.estimates.knownMinutes) }}</b> 分钟</span><span>缺少单价 {{ number(result.estimates.missingPrices) }} 项</span></div></article>
          </section>
          <p class="overview-caption">进度按已知库存计算；存在未知库存时显示已知项进度，并同时标出未知项数量。特色料理只计收集进度，费用不包含全部炼金费用，累计加工量不代表实际完工时间。</p>
          <details v-if="result.warnings?.length" class="data-warnings"><summary>数据说明（{{ result.warnings.length }}）</summary><ul><li v-for="(warning, index) in result.warnings" :key="index">{{ warning }}</li></ul></details>
          <main class="cooking-workspace">
            <a-tabs v-model:active-key="activeTab">
              <a-tab-pane key="dishes" tab="料理进度">
                <div class="filter-bar"><a-input v-model:value="filters.name" allow-clear placeholder="搜索料理或角色" aria-label="搜索料理或角色" class="main-search"><template #prefix><SearchOutlined /></template></a-input><a-select v-model:value="filters.quality" :options="qualityOptions" aria-label="筛选料理品质" /><a-select v-model:value="filters.rarity" :options="rarityOptions" aria-label="筛选料理星级" /><a-select v-model:value="filters.region" :options="regionOptions" aria-label="筛选料理地区" /><a-select v-model:value="filters.category" :options="categoryOptions" aria-label="筛选料理作用" /><a-select v-model:value="filters.state" :options="stateOptions" aria-label="筛选料理状态" /></div>
                <div class="list-caption"><span>显示 {{ filteredGroups.length }} 道料理 · 展开查看各品质与特色</span><button type="button" class="text-action" @click="resetFilters">重置筛选</button></div>
                <a-empty v-if="!filteredGroups.length" description="没有符合条件的料理" />
                <div v-else class="dish-groups"><details v-for="group in pagedGroups" :key="group.name" class="dish-group"><summary><span class="dish-arrow">›</span><div class="dish-heading"><strong>{{ group.name }}</strong><span>{{ group.rarity ? `${group.rarity} 星` : '星级未标注' }} · {{ group.region || '其他' }} · {{ group.category || '其他' }}</span></div><span class="group-status">{{ group.rows.filter(row => row.enabled && row.remaining === 0).length }} / {{ group.rows.filter(row => row.enabled).length }} 项达标<span v-if="group.rows.some(row => row.enabled && row.inventory == null)"> · 有未知库存</span></span></summary><CookingItemTable :items="group.rows" :editable="canEdit && !saving" @edit="openItemEditor" /></details></div>
                <a-pagination v-if="filteredGroups.length" v-model:current="dishPage" :page-size="20" :total="filteredGroups.length" :show-size-changer="false" show-less-items class="main-pagination" />
              </a-tab-pane>
              <a-tab-pane key="potions" tab="精油与药剂">
                <div class="filter-bar"><a-input v-model:value="potionSearch" allow-clear placeholder="搜索精油或药剂" aria-label="搜索药剂" class="main-search" /><a-select v-model:value="potionState" :options="stateOptions" aria-label="筛选药剂状态" /></div>
                <p class="list-caption">精油与药剂独立设置目标；产量待核验时保留进度，材料计划标记为不完整。</p><CookingItemTable v-if="filteredPotions.length" :items="filteredPotions" :editable="canEdit && !saving" @edit="openItemEditor" /><a-empty v-else description="没有符合条件的药剂" />
              </a-tab-pane>
              <a-tab-pane key="materials" tab="食材与加工">
                <div class="filter-bar"><a-input v-model:value="materialSearch" allow-clear placeholder="搜索食材" aria-label="搜索食材缺口" class="main-search" /><a-select v-model:value="materialFilter" :options="materialFilterOptions" aria-label="筛选材料状态" /><a-button :disabled="!canEdit || saving" @click="openSettings">维护参考参数</a-button></div>
                <a-alert v-if="result.estimates.incomplete" type="warning" show-icon message="材料计划尚不完整。以下保留已知需求，受未知库存或待核验配方影响的项目已标注。" class="page-alert" />
                <p class="list-caption">先使用加工品库存，再折算剩余原料。默认按已知缺口降序；展开食材可查看需求来源。获取天数按参考日获取量估算。</p>
                <div v-if="pagedMaterials.length" class="material-scroll"><table class="material-table"><thead><tr><th>食材 / 需求来源</th><th>已知直接需求</th><th>已知加工需求</th><th>已知总需求</th><th>库存</th><th>已知缺口</th><th>参考估算</th><th>操作</th></tr></thead><tbody>
                  <tr v-for="material in pagedMaterials" :key="material.key"><td class="material-name"><details><summary><strong>{{ material.name }}</strong><span v-if="material.isProcessed" class="mini-tag">加工品</span></summary><div class="material-details"><p v-for="(reason, index) in material.reasons" :key="`reason-${index}`" class="warning-label">{{ reason }}</p><ul><li v-for="(source, index) in material.contributions" :key="`source-${index}`">{{ source.name }}：{{ number(source.amount) }}</li></ul><span v-if="!material.contributions?.length">暂无已知需求来源</span></div></details><span class="cell-caption">{{ material.parameter?.method || '获取方式未配置' }} · {{ material.parameter?.region || '区域未配置' }}</span><span v-if="!material.complete" class="cell-caption warning-label">需求未完整</span></td><td>{{ number(material.direct) }}</td><td>{{ number(material.processing) }}</td><td>{{ number(material.demand) }}</td><td><span :class="{ 'warning-label': material.inventory == null }">{{ material.inventory == null ? '未知' : number(material.inventory) }}</span><span class="cell-caption">{{ material.inventorySource === 'manual' ? '本次扫描补录' : material.scannedInventory != null ? '扫描库存' : '未识别' }}</span></td><td><strong>{{ number(material.shortage) }}</strong><span v-if="!material.complete" class="cell-caption">已知需求口径</span></td><td class="estimate-cell"><span v-if="material.isProcessed">加工 {{ number(material.batches) }} 次 · {{ material.minutes == null ? '耗时未配置或未知' : `${number(material.minutes)} 分钟` }}</span><span v-else>{{ material.cost == null ? '费用未配置或未知' : `${number(material.cost)} 摩拉` }}</span><span v-if="material.unavailableDaily" class="cell-caption warning-label">当前日获取量无法补齐</span><span v-else class="cell-caption">{{ material.days == null ? '日获取量未配置或缺口未知' : `按日获取量约 ${number(material.days)} 天` }}</span></td><td><a-button v-if="material.scannedInventory == null" size="small" :disabled="!canEdit || saving" @click="openMaterialEditor(material)">{{ material.inventorySource === 'manual' ? '修改补录' : '补录库存' }}</a-button><span v-else class="cell-caption">扫描值只读</span></td></tr>
                </tbody></table></div><a-empty v-else description="没有符合条件的食材" />
                <a-pagination v-if="filteredMaterials.length" v-model:current="materialPage" :page-size="20" :total="filteredMaterials.length" :show-size-changer="false" show-less-items class="main-pagination" />
              </a-tab-pane>
            </a-tabs>
          </main>
          <footer class="catalog-footer">配方目录：{{ result.catalogVersion || '当前版本' }} · 目标及参数按登录用户和扫描账户独立保存</footer>
        </template>
        <a-empty v-else-if="!loading && !accountLoading && !error" description="暂无料理计划数据" />
      </a-spin>
    </div>

    <!-- 行编辑同时支持目标调整与未知库存补录，扫描数量始终只读。 -->
    <a-modal :open="!!editor" :title="editor ? `${editor.name} · ${editor.isMaterial ? '库存补录' : qualityLabels[editor.quality]}` : ''" :mask-closable="false" :closable="!saving" :keyboard="!saving" :confirm-loading="saving" ok-text="保存并重新计算" cancel-text="取消" :cancel-button-props="{ disabled: saving }" @ok="saveEditor" @cancel="closeEditor">
      <div v-if="editor" class="item-editor"><a-alert v-if="saveError" type="error" show-icon :message="saveError" class="page-alert" /><template v-if="!editor.isMaterial"><label class="editor-switch">参与收集目标<a-switch v-model:checked="editor.enabled" /></label><label class="editor-switch">继承统一默认目标<a-switch v-model:checked="editor.inherit" /></label><label class="editor-field">目标份数<a-input-number v-model:value="editor.target" :disabled="editor.inherit" :min="1" :max="1000000" :precision="0" aria-label="单项目标份数" /></label><p v-if="editor.inherit" class="editor-note">当前默认目标 {{ number(result.plan.defaultTarget) }} 份。修改统一默认值时本项跟随更新。</p></template><div class="inventory-editor"><label>扫描库存<strong>{{ editor.scannedInventory == null ? '未识别' : number(editor.scannedInventory) }}</strong></label><template v-if="editor.scannedInventory == null"><label class="editor-field">本次扫描补录<a-input-number v-model:value="editor.manual" :min="0" :max="1000000000" :precision="0" placeholder="留空恢复未知" aria-label="手动补录库存" /></label><p class="editor-note">可以明确填入 0。补录只对本次扫描有效，新扫描后自动失效。</p><a-button v-if="editor.manual != null" size="small" @click="editor.manual = null">移除补录</a-button></template><p v-else class="editor-note">已有扫描值不接受手动覆盖。</p></div></div>
    </a-modal>
    <CookingPlanSettings :open="settingsOpen" :plan="result?.plan" :items="result?.items || []" :saving="saving" :error="saveError" @dirty="settingsDirty = $event" @close="closeSettings" @save="saveSettings" />
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { message, Modal } from 'ant-design-vue'
import { ArrowLeftOutlined, BookOutlined, ReloadOutlined, SearchOutlined, SettingOutlined } from '@ant-design/icons-vue'
import api from '@/utils/api'
import CookingItemTable from '@/components/cooking/CookingItemTable.vue'
import CookingPlanSettings from '@/components/cooking/CookingPlanSettings.vue'

// 请求编号隔离账户切换和组件卸载，显式空字符串账户不能转成默认账户。
const route = useRoute()
const router = useRouter()
const accounts = ref([])
const selectedAccount = ref(typeof route.query.bagAccount === 'string' ? route.query.bagAccount : null)
const accountLoading = ref(false)
const loading = ref(false)
const saving = ref(false)
const result = ref(null)
const error = ref('')
const saveError = ref('')
let requestID = 0
let accountRequestID = 0
let disposed = false
const activeTab = ref('dishes')
const settingsOpen = ref(false)
const settingsDirty = ref(false)
const editor = ref(null)
const editorOriginal = ref('')
const dishPage = ref(1)
const materialPage = ref(1)
const filters = ref({ name: '', quality: 'all', rarity: 'all', region: 'all', category: 'all', state: 'all' })
const potionSearch = ref('')
const potionState = ref('all')
const materialSearch = ref('')
const materialFilter = ref('all')
const qualityLabels = { strange: '奇怪', normal: '普通', delicious: '美味', special: '角色特色', potion: '精油 / 药剂' }
const qualityOptions = [{ value: 'all', label: '全部品质' }, ...Object.entries(qualityLabels).filter(([value]) => value !== 'potion').map(([value, label]) => ({ value, label }))]
const rarityOptions = [{ value: 'all', label: '全部星级' }, ...[1, 2, 3, 4, 5].map(value => ({ value: String(value), label: `${value} 星` }))]
const stateOptions = [{ value: 'all', label: '全部状态' }, { value: 'unfinished', label: '未达标' }, { value: 'unknown', label: '库存未知' }, { value: 'achieved', label: '已达标' }, { value: 'disabled', label: '已停用' }]
const materialFilterOptions = [{ value: 'all', label: '全部食材' }, { value: 'shortage', label: '存在缺口' }, { value: 'unknown', label: '库存未知' }, { value: 'processing', label: '加工品' }, { value: 'incomplete', label: '需求未完整' }]
const number = value => value == null ? '—' : Number(value).toLocaleString('zh-CN', { maximumFractionDigits: 2 })
const percent = value => value == null ? '--' : `${(Number(value) * 100).toFixed(1)}%`
const clone = value => JSON.parse(JSON.stringify(value))
const accountOptions = computed(() => accounts.value.map(account => ({ value: account.account, label: account.label || account.account || '未命名账户（根目录）' })))
const canEdit = computed(() => result.value && result.value.account !== null && accounts.value.some(account => account.account === result.value.account))
const dirty = computed(() => settingsDirty.value || (editor.value !== null && JSON.stringify(editor.value) !== editorOriginal.value))
const summaryCards = computed(() => [{ label: '料理收集进度', summary: result.value.dishes }, { label: '精油与药剂', summary: result.value.potions }])
// 完整库存使用整体进度；存在未知库存时回退到已知项进度并明确标注。
const summaryProgress = summary => summary?.progress ?? summary?.knownProgress ?? null

// 筛选只处理展示行，顶端完成率与成本一律读取服务端全量计算结果。
const dishes = computed(() => (result.value?.items || []).filter(item => item.kind !== 'potion'))
const regionOptions = computed(() => [{ value: 'all', label: '全部地区' }, ...[...new Set(dishes.value.map(item => item.region).filter(Boolean))].map(value => ({ value, label: value }))])
const categoryOptions = computed(() => [{ value: 'all', label: '全部作用' }, ...[...new Set(dishes.value.map(item => item.category).filter(Boolean))].map(value => ({ value, label: value }))])
function matchesState(item, state) {
  if (state === 'disabled') return !item.enabled
  if (state === 'unknown') return item.enabled && item.inventory == null
  if (state === 'achieved') return item.enabled && item.remaining === 0
  if (state === 'unfinished') return item.enabled && (item.remaining == null || item.remaining > 0)
  return true
}
const filteredGroups = computed(() => {
  const grouped = new Map()
  for (const item of dishes.value) {
    const base = item.baseRecipe || item.name
    const selected = filters.value
    if (!`${item.name} ${base} ${item.character}`.includes(selected.name.trim()) || (selected.quality !== 'all' && item.quality !== selected.quality) || (selected.rarity !== 'all' && String(item.rarity) !== selected.rarity) || (selected.region !== 'all' && item.region !== selected.region) || (selected.category !== 'all' && item.category !== selected.category) || !matchesState(item, selected.state)) continue
    if (!grouped.has(base)) grouped.set(base, { name: base, rarity: item.rarity, region: item.region, category: item.category, rows: [] })
    grouped.get(base).rows.push(item)
  }
  return [...grouped.values()].sort((a, b) => a.name.localeCompare(b.name, 'zh-CN'))
})
const pagedGroups = computed(() => filteredGroups.value.slice((dishPage.value - 1) * 20, dishPage.value * 20))
const filteredPotions = computed(() => (result.value?.items || []).filter(item => item.kind === 'potion' && item.name.includes(potionSearch.value.trim()) && matchesState(item, potionState.value)))
const filteredMaterials = computed(() => (result.value?.materials || []).filter(item => {
  if (!item.name.includes(materialSearch.value.trim())) return false
  if (materialFilter.value === 'shortage') return item.shortage != null && item.shortage > 0
  if (materialFilter.value === 'unknown') return item.inventory == null
  if (materialFilter.value === 'processing') return item.isProcessed
  if (materialFilter.value === 'incomplete') return !item.complete
  return true
}).sort((a, b) => (b.shortage ?? -1) - (a.shortage ?? -1) || a.name.localeCompare(b.name, 'zh-CN')))
const pagedMaterials = computed(() => filteredMaterials.value.slice((materialPage.value - 1) * 20, materialPage.value * 20))
watch(filters, () => { dishPage.value = 1 }, { deep: true })
watch([materialSearch, materialFilter], () => { materialPage.value = 1 })
const resetFilters = () => { filters.value = { name: '', quality: 'all', rarity: 'all', region: 'all', category: 'all', state: 'all' } }

// 在刷新、切账户和离开页面时保护未保存草稿，取消确认不会丢弃任何输入。
function confirmDiscard() {
  if (saving.value) return Promise.resolve(false)
  if (!dirty.value) return Promise.resolve(true)
  return new Promise(resolve => Modal.confirm({ title: '有尚未保存的修改', content: '继续后将丢弃当前草稿。', okText: '丢弃修改', cancelText: '继续编辑', onOk: () => resolve(true), onCancel: () => resolve(false) }))
}
function discardEditors() { editor.value = null; settingsOpen.value = false; settingsDirty.value = false; saveError.value = '' }
// 同时保留接口概述和校验详情，循环加工链等具体原因不能被通用提示遮住。
function failureText(failure, fallback) {
  const parts = [failure?.message, failure?.error].filter(value => typeof value === 'string' && value.trim()).map(value => value.trim())
  return [...new Set(parts)].join('：') || fallback
}
function query(account) { return account === null ? {} : { bagAccount: account } }
// 料理目录计算包含材料图展开，单独给读写接口更宽裕的超时时间，避免默认 35 秒误判失败。
const cookingRequestOptions = { timeout: 120000 }
function rememberAccount() {
  try { if (selectedAccount.value !== null) localStorage.setItem('autobgi_bag_statistics_account', selectedAccount.value) } catch (_) { /* 存储不可用时仅保持当前页面内选择。 */ }
}

// 首次进入优先路由指定账户；显式账户失效时保留错误，不自动切换别人的记录。
async function loadAccounts() {
  const id = ++accountRequestID
  requestID++
  accountLoading.value = true
  loading.value = false
  error.value = ''
  result.value = null
  try {
    const response = await api.get('/api/BagStatistics/accounts')
    if (disposed || id !== accountRequestID) return
    const seen = new Set()
    accounts.value = (response.accounts || []).filter(account => {
      if (typeof account.account !== 'string' || seen.has(account.account)) return false
      seen.add(account.account)
      return true
    })
    if (selectedAccount.value === null && accounts.value.length) {
      let stored = null
      try { stored = localStorage.getItem('autobgi_bag_statistics_account') } catch (_) { /* 无本地偏好时采用服务器默认账户。 */ }
      selectedAccount.value = accounts.value.some(account => account.account === stored) ? stored : response.defaultAccount ?? accounts.value[0].account
    }
    rememberAccount()
    await loadProgress()
  } catch (failure) {
    if (disposed || id !== accountRequestID) return
    error.value = failureText(failure, '读取扫描账户失败，请重试')
  } finally { if (!disposed && id === accountRequestID) accountLoading.value = false }
}
async function loadProgress() {
  const id = ++requestID
  loading.value = true
  error.value = ''
  result.value = null
  try {
    const response = await api.get('/api/BagStatistics/cookingProgress', { params: query(selectedAccount.value), ...cookingRequestOptions })
    if (disposed || id !== requestID) return
    result.value = response
    selectedAccount.value = response.account
    dishPage.value = 1
    materialPage.value = 1
    rememberAccount()
  } catch (failure) {
    if (!disposed && id === requestID) error.value = failureText(failure, '读取料理进度失败，请刷新重试')
  } finally { if (!disposed && id === requestID) loading.value = false }
}
async function refresh() { if (await confirmDiscard()) { discardEditors(); await loadAccounts() } }
async function changeAccount(account) {
  if (account === selectedAccount.value || !(await confirmDiscard())) return
  discardEditors()
  selectedAccount.value = account
  rememberAccount()
  await loadProgress()
}
function goBack() { router.push({ path: '/BagStatistics', query: { sourceFilter: 'bagscan-food', ...query(selectedAccount.value) } }) }

// 统一保存入口附带配置版本和扫描标识，冲突时保留草稿并要求显式刷新。
async function savePlan(plan) {
  if (!canEdit.value || saving.value) return false
  saving.value = true
  saveError.value = ''
  const id = requestID
  const account = selectedAccount.value
  try {
    const response = await api.put('/api/BagStatistics/cookingProgress/plan', { revision: result.value.revision, snapshotId: result.value.snapshot.id, plan }, { params: query(account), ...cookingRequestOptions })
    if (disposed || id !== requestID || account !== selectedAccount.value) return false
    result.value = response
    message.success('计划已保存并重新计算')
    return true
  } catch (failure) {
    if (!disposed && id === requestID) saveError.value = failure.statusCode === 409 ? `${failureText(failure, '计划或扫描已发生变化')}。请关闭编辑窗口后刷新库存，再重新修改；当前草稿尚未提交。` : failureText(failure, '保存失败，请稍后重试')
    return false
  } finally { if (!disposed) saving.value = false }
}
function openSettings() { saveError.value = ''; settingsOpen.value = true }
async function closeSettings() { if (await confirmDiscard()) { settingsOpen.value = false; settingsDirty.value = false; saveError.value = '' } }
async function saveSettings(plan) { if (await savePlan(plan)) { settingsOpen.value = false; settingsDirty.value = false } }

// 行编辑将空白手工库存解释为移除补录，将数值零作为有效库存保留。
function openItemEditor(item) {
  const setting = result.value.plan.targets[item.key] || {}
  editor.value = { key: item.key, name: item.name, quality: item.quality, isMaterial: false, enabled: setting.enabled ?? item.enabled ?? true, inherit: setting.target == null, target: setting.target ?? result.value.plan.defaultTarget, scannedInventory: item.scannedInventory, manual: item.scannedInventory == null ? result.value.plan.inventory[item.key] ?? null : null }
  editorOriginal.value = JSON.stringify(editor.value)
  saveError.value = ''
}
function openMaterialEditor(item) {
  editor.value = { key: item.key, name: item.name, isMaterial: true, scannedInventory: item.scannedInventory, manual: result.value.plan.inventory[item.key] ?? null }
  editorOriginal.value = JSON.stringify(editor.value)
  saveError.value = ''
}
async function closeEditor() { if (await confirmDiscard()) { editor.value = null; saveError.value = '' } }
async function saveEditor() {
  const edit = editor.value
  if (!edit) return
  if (!edit.isMaterial && !edit.inherit && (!Number.isInteger(edit.target) || edit.target < 1)) { saveError.value = '目标份数必须是正整数'; return }
  if (edit.manual != null && (!Number.isInteger(edit.manual) || edit.manual < 0)) { saveError.value = '补录库存必须是非负整数'; return }
  const plan = clone(result.value.plan)
  if (!edit.isMaterial) plan.targets[edit.key] = { target: edit.inherit ? null : edit.target, enabled: edit.enabled }
  if (edit.scannedInventory == null) {
    if (edit.manual == null) delete plan.inventory[edit.key]
    else plan.inventory[edit.key] = edit.manual
    plan.inventorySnapshot = result.value.snapshot.id
  }
  if (await savePlan(plan)) editor.value = null
}

// 浏览器关闭和路由跳转均保护未保存草稿，卸载后终止旧请求对页面的更新。
function beforeUnload(event) { if (dirty.value || saving.value) { event.preventDefault(); event.returnValue = '' } }
onBeforeRouteLeave(async () => { const allowed = await confirmDiscard(); if (allowed) discardEditors(); return allowed })
onMounted(() => { window.addEventListener('beforeunload', beforeUnload); loadAccounts() })
onBeforeUnmount(() => { disposed = true; requestID++; accountRequestID++; window.removeEventListener('beforeunload', beforeUnload) })
</script>

<style scoped>
/* 页面采用实色账本布局，数字、未知状态与主要操作在窄屏下仍可阅读。 */
.cooking-page { min-height: 100vh; padding: 0 24px 30px; background: #f9f5f7; color: #453440; font-family: 'Segoe UI', 'Microsoft YaHei', sans-serif; }
.cooking-shell { max-width: 1440px; margin: 0 auto; }
.cooking-nav { height: 66px; display: flex; align-items: center; gap: 18px; border-bottom: 1px solid #e9dfe5; }
.cooking-nav > span { color: #9a8894; font-size: 12px; flex: 1; }
.cooking-header { display: flex; align-items: center; justify-content: space-between; padding: 32px 12px 26px; }
.eyebrow { color: #ac6a89; font-size: 12px; letter-spacing: 2px; }
.cooking-header h1 { margin: 10px 0 9px; font-size: 32px; letter-spacing: -.7px; color: #463340; font-weight: 650; }
.cooking-header p { color: #927e8a; font-size: 13px; margin: 0; }
.header-mark { color: #d8adc2; font-size: 52px; padding: 8px 24px; }
.account-bar { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; padding: 16px 20px; border: 1px solid #e8dfe5; border-radius: 12px; background: white; margin-bottom: 18px; }
.account-bar > label { color: #897781; font-size: 12px; }
.account-select { min-width: 210px; }
.snapshot-caption { margin-left: auto; text-align: right; display: flex; gap: 12px; font-size: 12px; color: #9a8994; }
.snapshot-caption strong { font-weight: 500; color: #6f5d69; }
.page-alert { margin: 12px 0; }
.summary-grid { display: grid; grid-template-columns: 1fr 1fr 1.25fr; gap: 16px; }
.summary-card { border: 1px solid #e8dfe5; border-radius: 12px; background: #fff; padding: 20px; }
.summary-title { display: flex; justify-content: space-between; align-items: baseline; gap: 6px; color: #6f5363; font-size: 13px; }
.summary-title > span:last-child { color: #9d8b97; font-size: 11px; }
.summary-value { display: block; color: #513044; font-size: 31px; line-height: 1.6; margin-top: 9px; font-weight: 650; font-variant-numeric: tabular-nums; }
.summary-value small { font-size: 11px; font-weight: 400; color: #9d8b97; margin-left: 8px; }
.summary-meter { height: 5px; border-radius: 8px; background: #f4ebf1; overflow: hidden; }
.summary-meter > span { display: block; height: 100%; background: #c45d8b; border-radius: inherit; }
.summary-card p { margin: 10px 0; font-size: 11px; color: #9d8b97; }
.summary-bottom { display: flex; gap: 10px; justify-content: space-between; color: #95808d; font-size: 11px; }
.summary-bottom b { color: #66505e; font-weight: 500; }
.estimate-card { background: #fffcf6; border-color: #e9dfcd; }
.estimate-card .summary-value { color: #82613d; }
.estimate-card .summary-bottom { padding-top: 11px; border-top: 1px solid #efe6d8; margin-top: 14px; }
.overview-caption { margin: 14px 2px 18px; font-size: 11px; color: #9d8b97; line-height: 1.8; }
.data-warnings { border-radius: 8px; background: #fff8eb; padding: 12px 16px; margin: 0 0 16px; font-size: 12px; color: #94713e; }
.data-warnings summary { cursor: pointer; }
.data-warnings ul { padding-left: 20px; max-height: 240px; overflow-y: auto; line-height: 1.9; }
.cooking-workspace { padding: 4px 20px 20px; background: #fff; border: 1px solid #e8dfe5; border-radius: 12px; }
.filter-bar { display: flex; gap: 8px; flex-wrap: wrap; margin-bottom: 14px; }
.filter-bar .ant-select { min-width: 120px; }
.main-search { max-width: 260px; min-width: 180px; }
.list-caption { display: flex; justify-content: space-between; margin: 10px 0 14px; color: #9d8b97; font-size: 11px; line-height: 1.8; }
.text-action { border: 0; color: #ae6488; background: transparent; cursor: pointer; font-size: 12px; }
.dish-groups { display: grid; gap: 9px; }
.dish-group { border: 1px solid #ece3e8; border-radius: 8px; overflow: hidden; }
.dish-group > summary { display: flex; align-items: center; cursor: pointer; padding: 14px 16px; list-style: none; background: #fff; }
.dish-group > summary::-webkit-details-marker { display: none; }
.dish-group[open] > summary { background: #fdf8fb; }
.dish-arrow { font-size: 22px; width: 24px; color: #c398ae; transition: transform .12s; }
.dish-group[open] .dish-arrow { transform: rotate(90deg); }
.dish-heading { display: flex; align-items: baseline; gap: 16px; }
.dish-heading strong { font-size: 14px; color: #503d49; font-weight: 600; }
.dish-heading > span { color: #aa98a3; font-size: 11px; }
.group-status { margin-left: auto; color: #997c8e; font-size: 11px; white-space: nowrap; }
.main-pagination { margin-top: 20px; text-align: right; }
.material-scroll { overflow-x: auto; }
.material-table { width: 100%; min-width: 1120px; border-collapse: collapse; border: 0; text-align: left; font-size: 12px; color: #5f4d59; }
.material-table th { padding: 12px 10px; background: #f9f4f7; border: 0; color: #94818d; font-weight: 500; white-space: nowrap; }
.material-table td { padding: 14px 10px; border: 0; border-bottom: 1px solid #eee5eb; background: #fff; vertical-align: top; font-variant-numeric: tabular-nums; }
.material-name { min-width: 210px; max-width: 330px; }
.material-name summary { cursor: pointer; }
.material-details { font-size: 11px; color: #8e7886; padding-top: 6px; line-height: 1.7; }
.material-details ul { padding-left: 16px; max-height: 240px; overflow-y: auto; }
.cell-caption { display: block; font-size: 10px; color: #a18e9a; margin-top: 5px; line-height: 1.6; }
.warning-label, .summary-title > .warning-label { color: #a4732b; }
.mini-tag { font-size: 10px; margin-left: 7px; border-radius: 4px; padding: 2px 5px; background: #f6edf3; color: #a56f8d; font-weight: 400; }
.estimate-cell { min-width: 190px; }
.catalog-footer { text-align: center; color: #ac9ba6; font-size: 10px; padding-top: 22px; }
.item-editor { padding: 8px 0; color: #5b4653; }
.editor-switch { display: flex; align-items: center; justify-content: space-between; margin-bottom: 18px; }
.editor-field { display: flex; align-items: center; justify-content: space-between; gap: 18px; margin-top: 16px; }
.editor-field .ant-input-number { width: 190px; }
.editor-note { color: #9d8b97; font-size: 12px; line-height: 1.8; }
.inventory-editor { border-top: 1px solid #eee5eb; padding-top: 18px; margin-top: 20px; }
.inventory-editor > label:first-child { display: flex; justify-content: space-between; }
.inventory-editor strong { font-weight: 500; }
@media (max-width: 1050px) { .summary-grid { grid-template-columns: 1fr 1fr; } .estimate-card { grid-column: span 2; } .dish-heading { flex-direction: column; gap: 4px; } .snapshot-caption { flex-basis: 100%; margin: 0; } }
@media (max-width: 640px) { .cooking-page { padding: 0 12px 20px; } .cooking-nav { gap: 4px; } .cooking-nav > span { font-size: 10px; } .cooking-header { padding: 22px 2px; } .cooking-header h1 { font-size: 26px; } .header-mark { display: none; } .summary-grid { grid-template-columns: 1fr; } .estimate-card { grid-column: auto; } .account-bar { padding: 14px; gap: 8px; } .account-select { flex: 1; min-width: 150px; } .cooking-workspace { padding: 0 12px 16px; } .filter-bar .ant-select { flex: 1; min-width: 110px; } .main-search { max-width: none; flex-basis: 100%; } .group-status { white-space: normal; max-width: 110px; padding-left: 8px; text-align: right; } .dish-group > summary { padding: 12px 9px; } .main-pagination { text-align: center; } }
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.cooking-page) {
  color-scheme: dark;
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 12% 0%, rgba(10, 132, 255, 0.12), transparent 60%),
    linear-gradient(160deg, #12141b, #0b0c10 72%);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-solid: #1c1c1e;
  --abgi-surface-2: rgba(44, 44, 46, 0.8);
  --abgi-surface-hover: rgba(255, 255, 255, 0.09);
  --abgi-field: rgba(18, 18, 20, 0.78);
  --abgi-field-border: rgba(255, 255, 255, 0.2);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-border-strong: rgba(255, 255, 255, 0.26);
  --abgi-separator: rgba(255, 255, 255, 0.1);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-text-muted: #8e8e93;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #64b5ff;
  --abgi-accent-soft: rgba(10, 132, 255, 0.18);
  --abgi-success: #30d158;
  --abgi-warning: #ff9f0a;
  --abgi-danger: #ff453a;
  --abgi-glass-highlight: inset 0 1px 0 rgba(255, 255, 255, 0.1);
  --abgi-shadow: var(--abgi-glass-highlight), 0 10px 30px rgba(0, 0, 0, 0.32);
  --abgi-shadow-elevated: var(--abgi-glass-highlight), 0 20px 50px rgba(0, 0, 0, 0.48);
}
html[data-theme="dark"] .cooking-page { background: var(--abgi-bg-gradient); color: var(--abgi-text); }
html[data-theme="dark"] .cooking-page :is(.account-bar, .summary-card, .cooking-workspace, .dish-group > summary),
html[data-theme="dark"] .cooking-page .material-table td { background: var(--abgi-surface); border-color: var(--abgi-border); color: var(--abgi-text); }
html[data-theme="dark"] .cooking-page :is(.dish-group[open] > summary, .material-table th, .data-warnings, .mini-tag) { background: var(--abgi-surface-2); color: var(--abgi-text); }
html[data-theme="dark"] .cooking-page :is(.cooking-nav, .dish-group, .estimate-card .summary-bottom),
html[data-theme="dark"] .item-editor .inventory-editor { border-color: var(--abgi-border); }
html[data-theme="dark"] .cooking-page :is(.cooking-header h1, .summary-value, .summary-bottom b, .dish-heading strong, .snapshot-caption strong, .summary-title, .text-action),
html[data-theme="dark"] .item-editor { color: var(--abgi-text); }
html[data-theme="dark"] .cooking-page :is(.cooking-nav > span, .eyebrow, .cooking-header p, .header-mark, .account-bar > label, .snapshot-caption, .summary-title > span:last-child, .summary-value small, .summary-card p, .summary-bottom, .overview-caption, .list-caption, .dish-arrow, .dish-heading > span, .group-status, .material-details, .cell-caption, .catalog-footer),
html[data-theme="dark"] .item-editor .editor-note { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .cooking-page .material-table { color: var(--abgi-text); }
html[data-theme="dark"] .cooking-page .material-table th { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .cooking-page :is(.summary-meter, .mini-tag) { background: var(--abgi-field-border); }
html[data-theme="dark"] .cooking-page .summary-meter > span { background: var(--abgi-text); }
html[data-theme="dark"] .cooking-page .warning-label,
html[data-theme="dark"] .cooking-page .summary-title > .warning-label { color: #ff9f0a; }
html[data-theme="dark"] .cooking-page .dish-group > summary:hover { background: var(--abgi-surface-2); }
html[data-theme="dark"] .cooking-page .text-action:hover { color: var(--abgi-text-secondary); }

/* 料理卡片采用玻璃表面，表格、进度条和操作入口使用冷蓝层级。 */
html[data-theme="dark"] .cooking-page :is(.account-bar, .summary-card, .cooking-workspace) { backdrop-filter: blur(20px) saturate(180%); -webkit-backdrop-filter: blur(20px) saturate(180%); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .cooking-page :is(.dish-group > summary, .material-table td) { background: var(--abgi-surface-2); }
html[data-theme="dark"] .cooking-page .material-table td,
html[data-theme="dark"] .cooking-page :is(.cooking-nav, .estimate-card .summary-bottom),
html[data-theme="dark"] .item-editor .inventory-editor { border-color: var(--abgi-separator); }
html[data-theme="dark"] .cooking-page :is(.summary-meter, .mini-tag) { background: var(--abgi-accent-soft); }
html[data-theme="dark"] .cooking-page .summary-meter > span { background: var(--abgi-accent); }
html[data-theme="dark"] .cooking-page .dish-group > summary:hover { background: var(--abgi-surface-hover); }
html[data-theme="dark"] .cooking-page .text-action { color: var(--abgi-accent-text); }
html[data-theme="dark"] .cooking-page .text-action:hover { color: var(--abgi-text); }
</style>
