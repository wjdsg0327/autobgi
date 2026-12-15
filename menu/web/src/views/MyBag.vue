<template>
  <div class="my-bag-page">
    <header class="page-header page-width">
      <div class="header-leading">
        <button type="button" class="back-button" title="返回背包统计" @click="goBack">
          <ArrowLeftOutlined aria-hidden="true" />
          <span class="back-button-text">返回</span>
        </button>
        <div class="title-lockup">
          <h1>我的背包</h1>
          <p>{{ formatNumber(totalItemKinds) }} 种材料 · {{ formatNumber(totalQuantity) }} 件</p>
        </div>
      </div>
      <div class="header-actions">
        <span class="snapshot-note">更新 {{ lastUpdatedLabel }}</span>
        <button type="button" class="icon-button" title="重新同步背包" aria-label="重新同步背包" :disabled="loading" @click="loadBagInfo">
          <ReloadOutlined :spin="loading" aria-hidden="true" />
        </button>
      </div>
    </header>

    <section class="account-selector page-width" aria-label="背包角色">
      <MysAccountRoleSelector v-model="mysSelection" @change="changeMysSelection" @manage="goMysAccounts" />
    </section>

    <nav class="region-switcher page-width" aria-label="切换国家">
      <div class="region-tabs" role="tablist" aria-label="国家">
        <button
          v-for="region in navigationOptions"
          :key="region.key"
          type="button"
          class="region-tab"
          :class="{ active: activeRegionKey === region.key, 'is-empty': region.baseCount === 0 }"
          role="tab"
          :id="`region-tab-${region.key}`"
          :aria-selected="activeRegionKey === region.key"
          aria-controls="inventory-panel"
          @click="setActiveRegion(region.key)"
        >
          <span>{{ region.name }}</span>
          <strong>{{ region.count }}</strong>
        </button>
      </div>
      <div v-if="activeRegionKey === 'other'" class="common-category-tabs" role="tablist" aria-label="通用物资分类">
        <button
          v-for="category in commonGroups"
          :id="`common-tab-${category.key}`"
          :key="category.key"
          type="button"
          class="common-category-tab"
          :class="{ active: activeCommonCategoryKey === category.key, 'is-empty': category.baseCount === 0 }"
          role="tab"
          :aria-selected="activeCommonCategoryKey === category.key"
          aria-controls="inventory-panel"
          @click="setCommonCategory(category.key)"
        >
          <span>{{ category.name }}</span>
          <strong>{{ category.count }}</strong>
        </button>
      </div>
    </nav>

    <section class="inventory-toolbar page-width" aria-label="材料筛选">
      <div class="region-heading">
        <h2>{{ activeDisplayName }}</h2>
        <span>{{ formatNumber(activeItemCount) }} 种</span>
      </div>
      <label class="search-box">
        <SearchOutlined aria-hidden="true" /><span class="sr-only">搜索材料名称</span>
        <input v-model="searchKeyword" type="search" autocomplete="off" placeholder="搜索材料名称" @keyup.esc="clearSearch" />
        <button v-if="hasSearch" type="button" class="search-clear" title="清除搜索" aria-label="清除搜索" @click="clearSearch"><CloseOutlined aria-hidden="true" /></button>
      </label>
    </section>

    <main id="inventory-panel" class="inventory-content page-width" role="tabpanel" :aria-labelledby="inventoryLabelledBy">
      <div v-if="loading" class="state-panel loading-panel" role="status" aria-live="polite">
        <div class="state-mark state-mark-loading"><ReloadOutlined :spin="true" aria-hidden="true" /></div><h2>正在整理旅途物资</h2><p>正在从米游社同步最新背包快照。</p>
      </div>
      <div v-else-if="!mysSelection" class="state-panel empty-panel">
        <div class="state-mark"><InboxOutlined aria-hidden="true" /></div><h2>请选择原神角色</h2><p>选择角色后会自动使用所属账户，同步对应的背包快照。</p>
      </div>
      <div v-else-if="errorMessage" class="state-panel error-panel" role="alert">
        <div class="state-mark"><WarningOutlined aria-hidden="true" /></div><h2>背包暂时无法打开</h2><p>{{ errorMessage }}</p>
        <button type="button" class="solid-action" @click="loadBagInfo"><ReloadOutlined aria-hidden="true" /><span>再次同步</span></button>
      </div>
      <div v-else-if="!hasBagData" class="state-panel empty-panel">
        <div class="state-mark"><InboxOutlined aria-hidden="true" /></div><h2>还没有背包快照</h2><p>完成一次米游社背包同步后，材料会按地区排列在这里。</p>
        <button type="button" class="solid-action" @click="loadBagInfo"><ReloadOutlined aria-hidden="true" /><span>立即同步</span></button>
      </div>
      <!-- 快照中的物品全部用尽时，单独显示背包空状态。 -->
      <div v-else-if="totalItemKinds === 0" class="state-panel empty-panel">
        <div class="state-mark"><InboxOutlined aria-hidden="true" /></div><h2>暂无可展示的物品</h2>
      </div>
      <template v-else>
        <section v-if="activeItems.length" class="item-grid" :aria-label="`${activeDisplayName}材料`">
          <article
            v-for="(item, index) in activeItems"
            :key="itemKey(item, item.category)"
            class="item-tile"
            :title="`${item.name} · ${categoryLabel(item.category)} · ${formatNumber(item.number)}`"
          >
            <div class="item-icon-frame">
              <span class="item-icon-fallback" aria-hidden="true">{{ item.name.slice(0, 1) }}</span>
              <img
                v-if="item.icon && !isIconBroken(item, item.category)"
                :src="item.icon"
                alt=""
                width="48"
                height="48"
                :loading="index < 24 ? 'eager' : 'lazy'"
                :fetchpriority="index < 3 ? 'high' : 'auto'"
                decoding="async"
                @load="handleIconLoad"
                @error="handleIconError(item, item.category)"
              />
            </div>
            <h3>{{ item.name }}</h3>
            <strong class="item-quantity">×{{ formatNumber(item.number) }}</strong>
          </article>
        </section>
        <div v-else class="local-empty"><span class="local-empty-mark" aria-hidden="true"><SearchOutlined v-if="hasSearch" /><EnvironmentOutlined v-else /></span><div><h3>{{ hasSearch ? '当前国家没有匹配材料' : `${activeDisplayName}暂未记录物资` }}</h3><p>{{ hasSearch ? '切换其他国家，或清除搜索词。' : '这里还没有可展示的背包数据。' }}</p></div></div>
      </template>
    </main>
  </div>
</template>

<script>
import api from '@/utils/api'
import MysAccountRoleSelector from '@/components/mys-tool/MysAccountRoleSelector.vue'
import {
  ArrowLeftOutlined,
  CloseOutlined,
  EnvironmentOutlined,
  InboxOutlined,
  ReloadOutlined,
  SearchOutlined,
  WarningOutlined
} from '@ant-design/icons-vue'
import { message } from 'ant-design-vue'

export default {
  name: 'MyBag',
  components: {
    MysAccountRoleSelector,
    ArrowLeftOutlined,
    CloseOutlined,
    EnvironmentOutlined,
    InboxOutlined,
    ReloadOutlined,
    SearchOutlined,
    WarningOutlined
  },
  data() {
    return {
      bagInfo: {},
      loading: false,
      errorMessage: '',
      // 当前背包查询只保存账户和角色标识，凭据始终由后端读取。
      mysSelection: null,
      bagRequestSequence: 0,
      disposed: false,
      searchKeyword: '',
      activeRegionKey: 'mondstadt',
      activeCommonCategoryKey: 'mineral',
      brokenIcons: {},
      lastUpdated: null,
      regions: [
        { key: 'mondstadt', name: '蒙德', aliases: ['蒙德'] },
        { key: 'liyue', name: '璃月', aliases: ['璃月'] },
        { key: 'inazuma', name: '稻妻', aliases: ['稻妻'] },
        { key: 'sumeru', name: '须弥', aliases: ['须弥'] },
        { key: 'fontaine', name: '枫丹', aliases: ['枫丹'] },
        { key: 'natlan', name: '纳塔', aliases: ['纳塔'] },
        { key: 'nodkrai', name: '挪德卡莱', aliases: ['挪德卡莱', '挪德'] },
        { key: 'snezhnaya', name: '至冬', aliases: ['至冬'] }
      ],
      commonCategories: [
        { key: 'mineral', name: '矿石' },
        { key: 'valuable', name: '贵重物品' },
        { key: 'collect', name: '采集' },
        { key: 'wood', name: '木材' }
      ]
    }
  },
  computed: {
    normalizedCategories() {
      if (!this.bagInfo || typeof this.bagInfo !== 'object') return []
      return Object.entries(this.bagInfo)
        .map(([category, rawItems]) => ({
          category,
          items: Array.isArray(rawItems) ? rawItems.map(item => this.normalizeItem(item, category)).filter(Boolean) : []
        }))
        .filter(group => group.items.length > 0)
    },
    regionGroups() {
      return this.regions.map(region => {
        const items = this.normalizedCategories
          .filter(group => this.regionForCategory(group.category)?.key === region.key)
          .flatMap(group => group.items)
        return { ...region, items: this.sortItems(items), baseCount: items.length }
      })
    },
    otherItems() {
      const items = this.normalizedCategories
        .filter(group => !this.regionForCategory(group.category))
        .flatMap(group => group.items)
      return this.sortItems(items)
    },
    commonGroups() {
      return this.commonCategories.map(category => {
        const items = this.otherItems.filter(item => this.commonCategoryKey(item) === category.key)
        return { ...category, items, baseCount: items.length, count: this.filteredItems(items).length }
      })
    },
    regionNavigation() {
      return this.regionGroups.map(region => ({ ...region, count: this.filteredItems(region.items).length }))
    },
    navigationOptions() {
      return [
        ...this.regionNavigation,
        { key: 'other', name: '通用', count: this.otherNavigationCount, baseCount: this.otherItems.length }
      ]
    },
    activeRegionGroup() {
      return this.regionGroups.find(region => region.key === this.activeRegionKey) || null
    },
    activeCommonGroup() {
      return this.commonGroups.find(category => category.key === this.activeCommonCategoryKey) || this.commonGroups[0]
    },
    activeItems() {
      const items = this.activeRegionKey === 'other' ? (this.activeCommonGroup?.items || []) : (this.activeRegionGroup?.items || [])
      return this.filteredItems(items)
    },
    activeDisplayName() {
      return this.activeRegionKey === 'other' ? (this.activeCommonGroup?.name || '通用物资') : (this.activeRegionGroup?.name || '蒙德')
    },
    inventoryLabelledBy() {
      return this.activeRegionKey === 'other' ? `region-tab-other common-tab-${this.activeCommonCategoryKey}` : `region-tab-${this.activeRegionKey}`
    },
    activeItemCount() {
      return this.activeItems.length
    },
    totalItemKinds() {
      return this.normalizedCategories.reduce((total, group) => total + group.items.length, 0)
    },
    totalQuantity() {
      return this.normalizedCategories.reduce((total, group) => total + group.items.reduce((sum, item) => sum + item.number, 0), 0)
    },
    otherNavigationCount() {
      return this.filteredItems(this.otherItems).length
    },
    hasSearch() {
      return this.searchKeyword.trim().length > 0
    },
    hasBagData() {
      // 用原始物品记录判断快照是否存在，数量为零的记录也属于快照。
      return Object.values(this.bagInfo).some(items => items.some(item => item && typeof item === 'object'))
    },
    lastUpdatedLabel() {
      if (!this.lastUpdated) return '尚未同步'
      return new Intl.DateTimeFormat('zh-CN', { hour: '2-digit', minute: '2-digit' }).format(this.lastUpdated)
    }
  },
  async mounted() {
    document.documentElement.classList.add('my-bag-theme')
    document.body.classList.add('my-bag-theme')
    document.querySelector('#app')?.classList.add('my-bag-root-theme')
  },
  beforeUnmount() {
    this.disposed = true
    this.bagRequestSequence += 1
    document.documentElement.classList.remove('my-bag-theme')
    document.body.classList.remove('my-bag-theme')
    document.querySelector('#app')?.classList.remove('my-bag-root-theme')
  },
  methods: {
    async loadBagInfo() {
      if (!this.mysSelection) {
        this.bagRequestSequence += 1
        this.bagInfo = {}
        this.lastUpdated = null
        this.loading = false
        return
      }
      const request = ++this.bagRequestSequence
      const selection = { ...this.mysSelection }
      this.loading = true
      this.errorMessage = ''
      this.bagInfo = {}
      this.lastUpdated = null
      try {
        // 显式传递账户和角色，避免背包请求借用其他页面或默认账户。
        const data = await api.get('/api/BagStatistics/getBagInfo', { params: selection })
        if (this.disposed || request !== this.bagRequestSequence || this.selectionKey(selection) !== this.selectionKey(this.mysSelection)) return
        this.bagInfo = this.normalizeBagInfo(data)
        this.brokenIcons = {}
        this.lastUpdated = new Date()
        this.selectFirstAvailableRegion()
      } catch (error) {
        if (this.disposed || request !== this.bagRequestSequence || this.selectionKey(selection) !== this.selectionKey(this.mysSelection)) return
        console.error('加载背包信息失败', error)
        this.errorMessage = error?.error_code === 'NETWORK_TIMEOUT' ? '同步请求超时，请确认后端服务状态后重试。' : '无法连接到背包数据源，请确认米游社配置后重试。'
        message.error('加载背包信息失败')
      } finally {
        if (!this.disposed && request === this.bagRequestSequence) this.loading = false
      }
    },
    // 账户或角色变化立即清空旧快照，并让旧请求失效后再读取新身份。
    changeMysSelection(selection) {
      this.bagRequestSequence += 1
      this.mysSelection = selection
      this.loading = false // 清空选择时立即结束旧请求的加载状态，迟到响应不会再负责清理。
      this.bagInfo = {}
      this.brokenIcons = {}
      this.lastUpdated = null
      this.errorMessage = ''
      this.activeRegionKey = 'mondstadt'
      this.activeCommonCategoryKey = 'mineral'
      if (selection) this.loadBagInfo()
    },
    selectionKey(selection) {
      return selection?.accountId && selection?.uid && selection?.region
        ? `${selection.accountId}|${selection.uid}|${selection.region}`
        : ''
    },
    normalizeBagInfo(data) {
      const source = data && typeof data === 'object' && data.data && typeof data.data === 'object' && !Array.isArray(data.data) ? data.data : data
      if (!source || typeof source !== 'object' || Array.isArray(source)) return {}
      return Object.fromEntries(Object.entries(source).map(([category, items]) => [category, Array.isArray(items) ? items : []]))
    },
    normalizeItem(rawItem, category) {
      if (!rawItem || typeof rawItem !== 'object') return null
      const number = Number(rawItem.Number ?? rawItem.number ?? 0)
      // 统一保留有库存的物品，列表、搜索和分类统计都使用这份数据。
      if (!Number.isFinite(number) || number <= 0) return null
      const name = String(rawItem.Name ?? rawItem.name ?? '未命名材料')
      return { id: rawItem.ID ?? rawItem.id ?? `${category}-${name}`, name, icon: String(rawItem.Icon ?? rawItem.icon ?? ''), number, category, parentName: String(rawItem.ParentName ?? rawItem.parentName ?? '') }
    },
    regionForCategory(category) {
      return this.regions.find(region => region.aliases.some(alias => category.includes(alias))) || null
    },
    commonCategoryKey(item) {
      const source = `${item.parentName} ${item.category}`
      if (source.includes('木材')) return 'wood'
      if (source.includes('矿物') || source.includes('矿石')) return 'mineral'
      if (source.includes('贵重') || source.includes('特殊物品')) return 'valuable'
      return 'collect'
    },
    sortItems(items) {
      return [...items].sort((a, b) => b.number - a.number || a.name.localeCompare(b.name, 'zh-CN'))
    },
    filteredItems(items) {
      const keyword = this.searchKeyword.trim().toLocaleLowerCase('zh-CN')
      return keyword ? items.filter(item => item.name.toLocaleLowerCase('zh-CN').includes(keyword)) : items
    },
    categoryLabel(category) {
      if (category.includes('特产')) return '特产'
      if (category.includes('采集')) return '采集'
      return category
    },
    formatNumber(value) {
      return new Intl.NumberFormat('zh-CN').format(Number(value) || 0)
    },
    itemKey(item, category) {
      return `${category}-${item.id}`
    },
    isIconBroken(item, category) {
      return Boolean(this.brokenIcons[this.itemKey(item, category)])
    },
    handleIconError(item, category) {
      this.brokenIcons = { ...this.brokenIcons, [this.itemKey(item, category)]: true }
    },
    handleIconLoad(event) {
      event.currentTarget.classList.add('is-loaded')
    },
    selectFirstAvailableRegion() {
      const first = this.regionGroups.find(region => region.baseCount > 0)
      this.activeRegionKey = first?.key || (this.otherItems.length ? 'other' : 'mondstadt')
      this.selectFirstAvailableCommonCategory()
    },
    setActiveRegion(key) {
      this.activeRegionKey = key
      if (key === 'other') this.selectFirstAvailableCommonCategory()
    },
    selectFirstAvailableCommonCategory() {
      const current = this.commonGroups.find(category => category.key === this.activeCommonCategoryKey)
      if (current?.baseCount > 0) return
      this.activeCommonCategoryKey = this.commonGroups.find(category => category.baseCount > 0)?.key || 'mineral'
    },
    setCommonCategory(key) {
      this.activeCommonCategoryKey = key
    },
    clearSearch() {
      this.searchKeyword = ''
    },
    goBack() {
      if (window.history.length > 1) this.$router.back()
      else this.$router.push('/BagStatistics')
    },
    goMysAccounts() {
      this.$router.push('/MysAccounts')
    }
  }
}
</script>

<style scoped>
.my-bag-page {
  --home-bg: #ffecf5;
  --home-dot: #ffcce6;
  --home-primary: #ff3385;
  --home-accent: #ff66a3;
  --home-accent-soft: #ff99cc;
  --home-ink: #d81b60;
  --home-muted: #d95d93;
  --home-soft: #fff0f5;
  --home-soft-2: #ffe6f0;
  --home-panel: rgba(255, 255, 255, 0.82);
  --home-glass: rgba(255, 255, 255, 0.65);
  --home-line: rgba(255, 182, 193, 0.5);
  min-height: 100vh;
  box-sizing: border-box;
  padding: 18px 24px 44px;
  color: var(--home-ink);
  background-color: var(--home-bg);
  background-image: radial-gradient(var(--home-dot) 2px, transparent 2px);
  background-size: 20px 20px;
  font-family: "Microsoft YaHei", "PingFang SC", "Noto Sans CJK SC", Arial, sans-serif;
}

:global(html.my-bag-theme), :global(body.my-bag-theme), :global(#app.my-bag-root-theme) {
  background-color: #ffecf5;
  background-image: radial-gradient(#ffcce6 2px, transparent 2px);
  background-size: 20px 20px;
  color: #d81b60;
}
:global(#app.my-bag-root-theme) { height: auto; min-height: 100vh; }

.page-width { width: min(1400px, 100%); margin: 0 auto; }
.account-selector {
  box-sizing: border-box;
  padding: 12px 14px;
  margin-bottom: 12px;
  border: 2px solid rgba(255, 255, 255, 0.8);
  border-radius: 18px;
  background: var(--home-glass);
  box-shadow: 0 6px 20px rgba(255, 105, 180, 0.13);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}
.back-button, .icon-button, .region-tab, .common-category-tab, .solid-action, .search-clear { font: inherit; cursor: pointer; }
.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  box-sizing: border-box;
  min-height: 82px;
  padding: 15px 18px;
  margin-bottom: 14px;
  border: 2px solid rgba(255, 255, 255, 0.8);
  border-radius: 0 0 24px 24px;
  background: var(--home-glass);
  box-shadow: 0 5px 15px rgba(255, 105, 180, 0.22);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}
.header-leading { display: flex; align-items: center; gap: 14px; min-width: 0; }
.back-button, .icon-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  min-height: 34px;
  padding: 0 11px;
  border: 1px solid var(--home-accent-soft);
  border-radius: 15px;
  color: var(--home-primary);
  background: var(--home-bg);
  box-shadow: 0 4px 10px rgba(255, 105, 180, 0.16);
  font-size: 12px;
  font-weight: 800;
  white-space: nowrap;
  transition: transform 160ms ease, border-color 160ms ease, box-shadow 160ms ease;
}
.back-button:hover, .back-button:focus-visible, .icon-button:hover:not(:disabled), .icon-button:focus-visible:not(:disabled) {
  border-color: var(--home-primary);
  transform: translateY(-1px);
  box-shadow: 0 6px 14px rgba(255, 105, 180, 0.24);
}
.title-lockup { min-width: 0; }
.title-lockup h1 { margin: 0; color: var(--home-primary); font-size: 2rem; font-weight: 900; line-height: 1.1; }
.title-lockup p { margin: 3px 0 0; color: var(--home-muted); font-size: 12px; line-height: 1.3; }
.header-actions { display: flex; align-items: center; gap: 10px; flex-shrink: 0; }
.snapshot-note { color: var(--home-muted); font-size: 11px; white-space: nowrap; }
.icon-button { width: 36px; height: 36px; padding: 0; }
.icon-button:disabled { cursor: wait; opacity: 0.55; }

.region-switcher {
  box-sizing: border-box;
  padding: 10px 12px;
  margin-bottom: 12px;
  border: 2px solid rgba(255, 255, 255, 0.8);
  border-radius: 18px;
  background: var(--home-glass);
  box-shadow: 0 6px 20px rgba(255, 105, 180, 0.13);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}
.region-tabs { display: grid; grid-template-columns: repeat(9, minmax(0, 1fr)); gap: 7px; }
.region-tab {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  min-width: 0;
  min-height: 36px;
  padding: 5px 7px;
  overflow: hidden;
  border: 1px solid transparent;
  border-radius: 12px;
  color: var(--home-ink);
  background: rgba(255, 255, 255, 0.5);
  font-size: 13px;
  font-weight: 800;
  white-space: nowrap;
  transition: color 160ms ease, background 160ms ease, box-shadow 160ms ease, transform 160ms ease;
}
.region-tab strong { color: var(--home-muted); font: 700 11px "Outfit", Arial, sans-serif; }
.region-tab:hover, .region-tab:focus-visible { color: var(--home-primary); background: var(--home-soft); transform: translateY(-1px); }
.region-tab.active { color: #fff; background: linear-gradient(135deg, #ff99cc 0%, #ff66a3 100%); border-color: rgba(255, 102, 163, 0.86); box-shadow: 0 4px 10px rgba(255, 105, 180, 0.3); }
.region-tab.active strong { color: #fff; }
.region-tab.is-empty { color: #d95d93; opacity: 0.7; }
.common-category-tabs {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 6px;
  width: min(560px, 100%);
  box-sizing: border-box;
  padding-top: 9px;
  margin: 9px auto 0;
  border-top: 1px solid rgba(255, 153, 204, 0.45);
}
.common-category-tab {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-width: 0;
  min-height: 32px;
  padding: 4px 8px;
  border: 1px solid rgba(255, 153, 204, 0.48);
  border-radius: 10px;
  color: var(--home-ink);
  background: rgba(255, 255, 255, 0.55);
  font-size: 12px;
  font-weight: 800;
  white-space: nowrap;
  transition: color 160ms ease, border-color 160ms ease, background 160ms ease, box-shadow 160ms ease;
}
.common-category-tab strong { color: var(--home-muted); font: 700 10px "Outfit", Arial, sans-serif; }
.common-category-tab:hover, .common-category-tab:focus-visible { border-color: var(--home-accent-soft); background: var(--home-soft); }
.common-category-tab.active { color: var(--home-primary); border-color: var(--home-accent); background: #fff; box-shadow: inset 0 -2px 0 var(--home-accent); }
.common-category-tab.active strong { color: var(--home-primary); }
.common-category-tab.is-empty { opacity: 0.62; }

.inventory-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 2px 2px 11px; }
.region-heading { display: flex; align-items: baseline; gap: 8px; min-width: 0; }
.region-heading h2 { margin: 0; color: var(--home-primary); font-size: 1.25rem; font-weight: 900; }
.region-heading span { color: var(--home-muted); font: 700 12px "Outfit", Arial, sans-serif; white-space: nowrap; }
.search-box {
  display: flex;
  align-items: center;
  gap: 8px;
  width: min(300px, 100%);
  min-height: 38px;
  box-sizing: border-box;
  padding: 0 11px;
  border: 1px solid rgba(255, 153, 204, 0.75);
  border-radius: 14px;
  color: var(--home-accent);
  background: rgba(255, 255, 255, 0.72);
  transition: border-color 160ms ease, box-shadow 160ms ease;
}
.search-box:focus-within { border-color: var(--home-primary); box-shadow: 0 0 0 3px rgba(255, 153, 204, 0.22); }
.search-box input { width: 100%; min-width: 0; padding: 0; border: 0; outline: 0; color: var(--home-ink); background: transparent; font: inherit; font-size: 12px; }
.search-box input::placeholder { color: var(--home-muted); }
.search-clear { display: inline-grid; width: 22px; height: 22px; flex: 0 0 auto; place-items: center; padding: 0; border: 0; border-radius: 8px; color: var(--home-primary); background: transparent; }
.search-clear:hover, .search-clear:focus-visible { background: var(--home-soft-2); }

.inventory-content {
  min-height: 300px;
  box-sizing: border-box;
  padding: 15px;
  border: 2px solid rgba(255, 255, 255, 0.8);
  border-radius: 20px;
  background: var(--home-panel);
  box-shadow: 0 8px 32px rgba(255, 105, 180, 0.15);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}
.item-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(104px, 1fr)); gap: 8px; }
.item-tile {
  position: relative;
  display: grid;
  grid-template-rows: 48px minmax(24px, auto);
  min-width: 0;
  min-height: 94px;
  box-sizing: border-box;
  padding: 8px;
  border: 1px solid rgba(255, 182, 193, 0.5);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.5);
  transition: border-color 160ms ease, background 160ms ease, transform 160ms ease, box-shadow 160ms ease;
}
.item-tile:hover { border-color: var(--home-accent-soft); background: rgba(255, 255, 255, 0.78); transform: translateY(-1px); box-shadow: 0 7px 18px rgba(255, 105, 180, 0.12); }
.item-icon-frame { position: relative; display: grid; width: 48px; height: 48px; place-items: center; overflow: hidden; border: 1px solid var(--home-dot); border-radius: 10px; background: var(--home-soft); }
.item-icon-frame img { position: absolute; inset: 0; display: block; width: 100%; height: 100%; object-fit: contain; opacity: 0; transition: opacity 140ms ease; }
.item-icon-frame img.is-loaded { opacity: 1; }
.item-icon-fallback { display: grid; width: 31px; height: 31px; place-items: center; border-radius: 10px; color: var(--home-primary); background: var(--home-soft-2); font-size: 17px; font-weight: 900; }
.item-tile h3 { display: -webkit-box; align-self: center; max-width: 100%; margin: 5px 0 0; overflow: hidden; color: var(--home-ink); font-size: 11px; font-weight: 800; line-height: 1.3; text-overflow: ellipsis; -webkit-box-orient: vertical; -webkit-line-clamp: 2; }
.item-quantity { position: absolute; top: 8px; right: 8px; color: #c2185b; font: 800 11px "Outfit", Arial, sans-serif; line-height: 1; }

.local-empty { display: flex; align-items: center; gap: 12px; min-height: 170px; padding: 20px; color: var(--home-muted); }
.local-empty-mark, .state-mark { display: grid; place-items: center; flex: 0 0 auto; border: 1px solid var(--home-dot); border-radius: 12px; color: var(--home-primary); background: var(--home-soft); }
.local-empty-mark { width: 40px; height: 40px; font-size: 17px; }
.local-empty h3 { margin: 0 0 3px; color: var(--home-primary); font-size: 17px; font-weight: 900; }
.local-empty p { margin: 0; font-size: 12px; }
.state-panel { display: grid; min-height: 260px; place-content: center; justify-items: center; padding: 24px; text-align: center; }
.state-mark { width: 50px; height: 50px; margin-bottom: 13px; font-size: 21px; }
.state-mark-loading { color: var(--home-accent); }
.state-panel h2 { margin: 0 0 6px; color: var(--home-primary); font-size: 20px; font-weight: 900; }
.state-panel p { max-width: 360px; margin: 0 0 16px; color: var(--home-muted); font-size: 12px; line-height: 1.6; }
.solid-action { display: inline-flex; align-items: center; gap: 7px; min-height: 36px; padding: 0 14px; border: 0; border-radius: 18px; color: #fff; background: linear-gradient(135deg, #ff99cc 0%, #ff66a3 100%); box-shadow: 0 4px 10px rgba(255, 105, 180, 0.3); font-size: 12px; font-weight: 900; transition: transform 160ms ease, box-shadow 160ms ease; }
.solid-action:hover, .solid-action:focus-visible { transform: translateY(-1px); box-shadow: 0 6px 14px rgba(255, 105, 180, 0.38); }
.sr-only { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip: rect(0, 0, 0, 0); white-space: nowrap; border: 0; }
button:focus-visible, input:focus-visible { outline: 2px solid var(--home-primary); outline-offset: 2px; }

@media (max-width: 900px) {
  .my-bag-page { padding-right: 16px; padding-left: 16px; }
  .region-tabs { grid-template-columns: repeat(5, minmax(0, 1fr)); }
}

@media (max-width: 576px) {
  .my-bag-page { padding: 10px 10px 28px; }
  .page-width { width: 95%; }
  .page-header { min-height: 70px; padding: 11px 10px; border-radius: 0 0 18px 18px; }
  .header-leading { gap: 9px; }
  .back-button { min-height: 31px; padding: 0 8px; }
  .back-button-text { display: none; }
  .title-lockup h1 { font-size: 1.8rem; }
  .title-lockup p { font-size: 10px; }
  .snapshot-note { font-size: 10px; }
  .icon-button { width: 33px; height: 33px; }
  .region-switcher { padding: 8px; border-radius: 15px; }
  .region-tabs { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 6px; }
  .region-tab { min-height: 32px; padding: 4px 3px; font-size: 12px; }
  .region-tab strong { font-size: 10px; }
  .common-category-tabs { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .inventory-toolbar { align-items: stretch; flex-direction: column; gap: 7px; padding-bottom: 9px; }
  .region-heading { justify-content: space-between; }
  .search-box { width: 100%; min-height: 36px; }
  .inventory-content { padding: 9px; border-radius: 16px; }
  .item-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 6px; }
  .item-tile { grid-template-rows: 42px minmax(22px, auto); min-height: 84px; padding: 6px; border-radius: 10px; }
  .item-icon-frame { width: 42px; height: 42px; border-radius: 8px; }
  .item-tile h3 { margin-top: 4px; font-size: 10px; }
  .item-quantity { top: 6px; right: 6px; font-size: 10px; }
  .state-panel { min-height: 220px; padding: 18px; }
}

@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { scroll-behavior: auto !important; transition-duration: 0.01ms !important; animation-duration: 0.01ms !important; animation-iteration-count: 1 !important; }
}
</style>

<style>
/* 液态玻璃只覆盖本页配色，保留默认主题的布局与交互。 */
html[data-theme="dark"] body.my-bag-theme,
html[data-theme="dark"] #app.my-bag-root-theme,
html[data-theme="dark"] .my-bag-page {
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 15% 0%, rgba(10, 132, 255, 0.08), transparent 60%), var(--abgi-bg);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-2: rgba(44, 44, 46, 0.78);
  --abgi-field: var(--abgi-surface-2);
  --abgi-surface-hover: rgba(10, 132, 255, 0.14);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-field-border: var(--abgi-border);
  --abgi-separator: var(--abgi-border);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #409cff;
  --abgi-accent-soft: rgba(10, 132, 255, 0.2);
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"].my-bag-theme,
html[data-theme="dark"] body.my-bag-theme,
html[data-theme="dark"] #app.my-bag-root-theme,
html[data-theme="dark"] .my-bag-page {
  color: var(--abgi-text);
  background: var(--abgi-bg-gradient);
}
html[data-theme="dark"] .my-bag-page {
  --home-bg: var(--abgi-bg);
  --home-dot: var(--abgi-separator);
  --home-primary: var(--abgi-accent-text);
  --home-accent: var(--abgi-accent);
  --home-accent-soft: var(--abgi-accent-soft);
  --home-ink: var(--abgi-text);
  --home-muted: var(--abgi-text-secondary);
  --home-soft: var(--abgi-surface-2);
  --home-soft-2: var(--abgi-surface-hover);
  --home-panel: var(--abgi-surface);
  --home-glass: var(--abgi-surface);
  --home-line: var(--abgi-border);
  color-scheme: dark;
}
/* 主面板使用半透明系统蓝玻璃，不改变背包网格布局。 */
html[data-theme="dark"] .my-bag-page :is(.account-selector, .page-header, .region-switcher, .inventory-content) {
  border-color: var(--abgi-border);
  background: var(--abgi-surface);
  backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .my-bag-page :is(.back-button, .icon-button, .region-tab, .common-category-tab, .search-box, .item-tile) {
  color: var(--abgi-text);
  border-color: var(--abgi-field-border);
  background: var(--abgi-surface-2);
  box-shadow: none;
}
html[data-theme="dark"] .my-bag-page :is(.back-button:hover, .back-button:focus-visible, .icon-button:hover, .icon-button:focus-visible, .region-tab:hover, .region-tab:focus-visible, .common-category-tab:hover, .common-category-tab:focus-visible, .item-tile:hover) {
  color: var(--abgi-accent-text);
  border-color: var(--abgi-accent);
  background: var(--abgi-surface-hover);
  box-shadow: none;
}
html[data-theme="dark"] .my-bag-page :is(.region-tab.active, .common-category-tab.active) {
  color: var(--abgi-accent-text);
  border-color: var(--abgi-accent);
  background: var(--abgi-accent-soft);
  box-shadow: none;
}
html[data-theme="dark"] .my-bag-page .solid-action { color: var(--abgi-text); background: var(--abgi-accent); border-color: var(--abgi-accent); box-shadow: none; }
html[data-theme="dark"] .my-bag-page :is(.solid-action:hover, .solid-action:focus-visible) { background: var(--abgi-accent); box-shadow: 0 0 0 2px var(--abgi-accent-soft); }
html[data-theme="dark"] .my-bag-page .common-category-tabs { border-color: var(--abgi-separator); }
html[data-theme="dark"] .my-bag-page .search-box { background: var(--abgi-field); }
html[data-theme="dark"] .my-bag-page .search-box:focus-within { border-color: var(--abgi-accent); box-shadow: 0 0 0 2px var(--abgi-accent-soft); }
html[data-theme="dark"] .my-bag-page :is(.region-tab.active strong, .common-category-tab.active strong) { color: var(--abgi-accent-text); }
html[data-theme="dark"] .my-bag-page .item-quantity { color: var(--abgi-text); }
html[data-theme="dark"] .my-bag-page :is(.region-tab.is-empty, .selector-line label) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .my-bag-page :is(.ant-select-selector, .ant-input) { color: var(--abgi-text); border-color: var(--abgi-field-border); background: var(--abgi-field); }
html[data-theme="dark"] .my-bag-page :is(.ant-select-selection-item, .ant-select-arrow) { color: var(--abgi-text); }
</style>
