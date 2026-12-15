<template>
  <div class="bag-page bag-journal-page" :class="{ 'mg-dark': isDarkMode, 'lower-docked': isLowerDocked }">
    <!-- 标题栏与望月保持相同的返回、品牌及主题操作位置。 -->
    <header class="journal-caption">
      <button class="journal-home" type="button" @click="goHome" aria-label="返回 ABGI 首页" title="返回 ABGI 首页">
        <ArrowLeftOutlined /><span>AutoBGI</span>
      </button>
      <span class="caption-divider" aria-hidden="true"></span>
      <Backpack :size="15" aria-hidden="true" /><span>背包统计</span>
      <div class="caption-tools">
        <button type="button" :title="isDarkMode ? '切换明亮主题' : '切换暗黑主题'" :aria-label="isDarkMode ? '切换明亮主题' : '切换暗黑主题'" @click="toggleThemeMode">
          <component :is="isDarkMode ? 'Sun' : 'Moon'" :size="16" aria-hidden="true" />
        </button>
        <button type="button" title="使用说明" aria-label="查看页面使用说明" @click="showHelpModal = true"><QuestionCircleOutlined /></button>
        <a-dropdown :trigger="['click']" placement="bottomRight" overlay-class-name="bag-menu-popup">
          <button type="button" title="更多管理操作" aria-label="更多管理操作"><MoreOutlined /></button>
          <template #overlay>
            <a-menu>
              <a-menu-item key="monday" @click="openAutoMondayModal"><CalendarOutlined /> 全自动周一</a-menu-item>
              <a-menu-item key="activity-switch-notice" @click="openActivitySwitchNoticeModal"><BellOutlined /> 活动切换通知</a-menu-item>
              <a-menu-divider />
              <a-menu-item key="overflow" @click="checkBag">溢出检查</a-menu-item>
              <a-menu-item key="blacklist" @click="openBlackListModal">黑名单管理</a-menu-item>
              <a-menu-divider />
              <a-menu-item key="clean" @click="deleteBag">清理统计</a-menu-item>
              <a-menu-item key="clear" danger @click="clearAllStatistics">清空所有统计</a-menu-item>
            </a-menu>
          </template>
        </a-dropdown>
      </div>
    </header>
    <div class="journal-shell">
      <!-- 桌面为带计数的固定分类栏，窄屏以同一导航横向滚动。 -->
      <aside class="journal-sidebar" aria-label="背包统计导航">
        <nav class="journal-sources" aria-label="材料来源">
          <template v-for="entry in sourceNavigation" :key="entry.key">
            <span v-if="entry.group" class="source-group">{{ entry.group }}</span>
            <button type="button" :aria-pressed="sourceFilter === entry.key" @click="sourceFilter = entry.key">
              <component :is="entry.icon" :size="16" aria-hidden="true" />
              <span>{{ entry.label }}</span><small>{{ entry.count }}</small>
            </button>
          </template>
        </nav>
        <!-- 账户选择仅作用于扫描记录；账户错误可通过同一位置重试。 -->
        <section class="journal-account" aria-label="背包扫描账户">
          <div class="account-tools">
            <label for="bag-scan-account" title="仅切换背包扫描记录">扫描账户</label>
            <button type="button" aria-label="刷新扫描账户" title="刷新扫描账户" :disabled="bagScanAccountsLoading" @click="loadBagScanAccounts"><ReloadOutlined :spin="bagScanAccountsLoading" /></button>
          </div>
          <a-select id="bag-scan-account" :value="bagScanAccountsReady && selectedBagAccount !== null ? selectedBagAccount : undefined"
            :loading="bagScanAccountsLoading" :disabled="bagScanAccountsLoading || !bagScanAccounts.length"
            placeholder="暂无扫描账户" aria-label="选择背包扫描账户" popup-class-name="bag-select-popup" @change="changeBagScanAccount">
            <a-select-option v-for="account in bagScanAccounts" :key="account.account" :value="account.account">{{ account.label }}</a-select-option>
          </a-select>
        </section>
      </aside>

      <main class="journal-viewport">
      <div class="journal-content">
        <header class="journal-heading">
          <h1>背包统计</h1>
          <div class="journal-actions">
            <a-button @click="goMoralePage"><template #icon><DollarOutlined /></template>摩拉收益</a-button>
            <a-button @click="goMyBag"><template #icon><Backpack :size="14" /></template>我的背包</a-button>
            <a-button type="primary" @click="openAddMaterialModal"><template #icon><PlusOutlined /></template>新增统计材料</a-button>
          </div>
        </header>
        <a-alert v-if="bagScanAccountsError" type="error" show-icon :message="bagScanAccountsError" />
        <a-alert v-else-if="bagScanAccountsReady && !bagScanAccounts.length" type="info" show-icon message="暂无背包扫描记录，扫描后可刷新账户；其他来源仍可查看。" />

        <!-- 摘要使用客户端数字卡布局，数值仍由原有统计口径计算。 -->
        <section class="journal-summary" aria-label="背包统计概览">
          <div><span>关注材料</span><strong>{{ followedMaterialCount }} <small>/ {{ allMaterialGroups.length }} 种</small></strong></div>
          <div><span>最近有变化</span><strong>{{ changedMaterialCount }} <small>种</small></strong></div>
          <div><span>历史记录</span><strong>{{ formatNumber(totalRecordCount) }} <small>条</small></strong></div>
          <div><span>最新记录</span><strong class="summary-date">{{ latestRecordDate || '暂无记录' }}</strong></div>
        </section>

        <!-- 「全部材料」和「我的关注」保留原有统计图维度与折叠状态。 -->
        <section
          v-if="(sourceFilter === 'all' || sourceFilter === 'followed') && allMaterialGroups.length > 0"
          class="overview-studio"
          :aria-label="sourceFilter === 'all' ? '全部材料总览与统计图' : '我的关注总览与统计图'"
        >
          <div class="overview-studio-head">
            <div class="overview-studio-title">
              <h2>{{ sourceFilter === 'all' ? '全部材料统计' : '关注材料统计' }}</h2>
            </div>

            <div class="overview-studio-controls">
              <!-- 「全部」模式图表维度 -->
              <div v-if="sourceFilter === 'all'" class="studio-mode-group" role="tablist" aria-label="全部统计图维度">
                <button
                  type="button"
                  class="studio-mode-btn"
                  :class="{ active: allChartMode === 'category' }"
                  @click="switchAllChartMode('category')"
                >
                  分类分布
                </button>
                <button
                  type="button"
                  class="studio-mode-btn"
                  :class="{ active: allChartMode === 'top' }"
                  @click="switchAllChartMode('top')"
                >
                  持有 Top 15
                </button>
                <button
                  type="button"
                  class="studio-mode-btn"
                  :class="{ active: allChartMode === 'delta' }"
                  @click="switchAllChartMode('delta')"
                >
                  近期变化
                </button>
              </div>

              <!-- 「我的关注」模式图表维度 -->
              <div v-else class="studio-mode-group" role="tablist" aria-label="关注统计图维度">
                <button
                  type="button"
                  class="studio-mode-btn"
                  :class="{ active: followedChartMode === 'trend' }"
                  @click="switchFollowedChartMode('trend')"
                >
                  趋势对比
                </button>
                <button
                  type="button"
                  class="studio-mode-btn"
                  :class="{ active: followedChartMode === 'bar' }"
                  @click="switchFollowedChartMode('bar')"
                >
                  数量与变动
                </button>
              </div>

              <button
                type="button"
                class="studio-collapse-btn"
                :aria-expanded="!isOverviewCollapsed"
                @click="toggleOverviewCollapse"
              >
                {{ isOverviewCollapsed ? '展开统计' : '收起统计' }}
              </button>
            </div>
          </div>

          <div v-show="!isOverviewCollapsed" class="overview-studio-body">
            <!-- 四宫格总览 KPI -->
            <div v-if="sourceFilter === 'all'" class="overview-kpi-grid">
              <div class="overview-kpi-tile">
                <span class="kpi-name">收录材料总数</span>
                <strong class="kpi-num">{{ allOverviewSummary.totalTypes }} <small>种</small></strong>
                <span class="kpi-sub">已关注 {{ followedMaterialCount }} · 未关注 {{ availableMaterialCount }}</span>
              </div>
              <div class="overview-kpi-tile">
                <span class="kpi-name">近期变动情况</span>
                <strong class="kpi-num">{{ allOverviewSummary.changedCount }} <small>种</small></strong>
                <span class="kpi-sub">
                  <em class="text-up">↑ {{ allOverviewSummary.risingCount }} 上升</em> ·
                  <em class="text-down">↓ {{ allOverviewSummary.fallingCount }} 下降</em>
                </span>
              </div>
              <div class="overview-kpi-tile">
                <span class="kpi-name">数据来源覆盖</span>
                <strong class="kpi-num">{{ allOverviewSummary.sourceCount }} <small>类</small></strong>
                <span class="kpi-sub">记事本 {{ notebookMaterialCount }} · 扫描 {{ allOverviewSummary.bagScanCount }}</span>
              </div>
              <div class="overview-kpi-tile">
                <span class="kpi-name">累计采集快照</span>
                <strong class="kpi-num">{{ formatNumber(totalRecordCount) }} <small>条</small></strong>
                <span class="kpi-sub">最新：{{ latestRecordDate || '暂无记录' }}</span>
              </div>
            </div>

            <div v-else class="overview-kpi-grid">
              <div class="overview-kpi-tile">
                <span class="kpi-name">已关注材料</span>
                <strong class="kpi-num">{{ followedOverviewSummary.totalTypes }} <small>种</small></strong>
                <span class="kpi-sub">累计记录 {{ formatNumber(followedOverviewSummary.recordCount) }} 条</span>
              </div>
              <div class="overview-kpi-tile">
                <span class="kpi-name">近期变化分布</span>
                <strong class="kpi-num">{{ followedOverviewSummary.changedCount }} <small>种</small></strong>
                <span class="kpi-sub">
                  <em class="text-up">↑ {{ followedOverviewSummary.risingCount }}</em> ·
                  <em class="text-down">↓ {{ followedOverviewSummary.fallingCount }}</em> ·
                  持平 {{ followedOverviewSummary.flatCount }}
                </span>
              </div>
              <div class="overview-kpi-tile">
                <span class="kpi-name">近期净增材料</span>
                <strong class="kpi-num text-up">+{{ formatNumber(followedOverviewSummary.positiveDeltaSum) }}</strong>
                <span class="kpi-sub">下降项合计 {{ formatNumber(followedOverviewSummary.negativeDeltaSum) }}</span>
              </div>
              <div class="overview-kpi-tile">
                <span class="kpi-name">关注最新更新</span>
                <strong class="kpi-num kpi-date-val">{{ followedOverviewSummary.latestDate || '暂无' }}</strong>
                <span class="kpi-sub">
                  <button
                    v-if="followedMaterialGroups.length > 0"
                    type="button"
                    class="inline-table-toggle"
                    @click="showFollowedInlineTable = !showFollowedInlineTable"
                  >
                    {{ showFollowedInlineTable ? '收起总览表 ▴' : '展开总览表 ▾' }}
                  </button>
                  <span v-else>在全部材料中长按卡片添加关注</span>
                </span>
              </div>
            </div>

            <!-- 图表辅助工具条（排除超大数值 / 相对变化切换） -->
            <div class="overview-chart-subbar">
              <span class="chart-caption">{{ activeInlineChartCaption }}</span>
              <div class="chart-sub-actions">
                <label v-if="sourceFilter === 'all' && allChartMode === 'top'" class="studio-check">
                  <input v-model="excludeHugeCurrency" type="checkbox" @change="renderInlineOverviewChart" />
                  <span>排除摩拉/经验</span>
                </label>
                <div v-if="sourceFilter === 'followed' && followedChartMode === 'trend'" class="delta-switch-group">
                  <button
                    type="button"
                    class="mini-pill-btn"
                    :class="{ active: !followedTrendDeltaMode }"
                    @click="setFollowedTrendDeltaMode(false)"
                  >
                    实际数量
                  </button>
                  <button
                    type="button"
                    class="mini-pill-btn"
                    :class="{ active: followedTrendDeltaMode }"
                    @click="setFollowedTrendDeltaMode(true)"
                  >
                    相对变化 (Δ)
                  </button>
                </div>
              </div>
            </div>

            <!-- ECharts 容器 -->
            <div
              v-show="hasInlineChartData"
              ref="inlineOverviewChartRef"
              class="overview-echart"
              role="img"
              :aria-label="sourceFilter === 'all' ? '全部材料统计图' : '我的关注统计图'"
            ></div>
            <div v-if="!hasInlineChartData" class="overview-chart-empty">
              {{ sourceFilter === 'followed' ? '暂无已关注材料，在全部材料中长按卡片即可生成趋势图' : '当前筛选下暂无可展示的图表数据' }}
            </div>

            <!-- 「我的关注」可折叠紧凑总览表 -->
            <div v-if="sourceFilter === 'followed' && showFollowedInlineTable && followedMaterialGroups.length > 0" class="followed-inline-table-wrap">
              <table class="overview-ledger-table">
                <thead>
                  <tr>
                    <th>材料名称</th>
                    <th>数据来源</th>
                    <th class="num-col">当前数量</th>
                    <th class="num-col">最近变化</th>
                    <th class="num-col">累计变化</th>
                    <th>最新记录</th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="group in followedMaterialGroups"
                    :key="`inline-ov-${group.orderKey}`"
                    class="clickable-row"
                    @click="openMaterialDetail(group)"
                  >
                    <td><div class="mat-name-cell"><BagMaterialIcon :name="group.name" :category="group.category" :source="group.latest.source" :size="28" />{{ group.displayName }}</div></td>
                    <td><span class="source-mini-pill">{{ group.sourceLabel }}</span></td>
                    <td class="num-col"><strong>{{ formatNumber(group.latest.num, group.isExternalScript) }}</strong></td>
                    <td class="num-col" :class="deltaClass(group.latestChange)">
                      {{ formatDelta(group.latestChange, group.isExternalScript) }}
                    </td>
                    <td class="num-col" :class="deltaClass(group.totalChange)">
                      {{ formatDelta(group.totalChange, group.isExternalScript) }}
                    </td>
                    <td class="date-col">{{ group.latestDateLabel }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </section>

        <section class="journal-materials" aria-label="材料列表">
        <!-- 把当前视图、总览入口、搜索和筛选放在材料网格之前。 -->
        <div class="journal-material-heading">
          <h2>{{ sourceNavigation.find(entry => entry.key === sourceFilter)?.label || '材料' }}</h2>
          <div v-if="sourceFilter === 'all' || sourceFilter === 'followed'" class="journal-actions">
            <a-button @click="openOverviewModal(sourceFilter)"><template #icon><BarChartOutlined /></template>{{ sourceFilter === 'all' ? '全部总览' : '关注总览图' }}</a-button>
            <a-button v-if="sourceFilter === 'followed'" @click="openFollowedOverview"><template #icon><TableOutlined /></template>打开总览</a-button>
          </div>
        </div>
        <div class="journal-toolbar">
          <a-input v-model:value="searchKeyword" allow-clear placeholder="搜索材料名称" aria-label="搜索材料名称" class="toolbar-search"><template #prefix><SearchOutlined /></template></a-input>
          <!-- 高频操作放在搜索框旁；变化筛选和排序始终可用，键盘也能切换。 -->
          <div class="journal-list-options" role="group" aria-label="材料列表选项">
            <a-button :class="{ 'is-selected': changedOnly }" :aria-pressed="changedOnly" @click="changedOnly = !changedOnly">
              <template #icon><span class="journal-change-indicator" aria-hidden="true">{{ changedOnly ? '✓' : '' }}</span></template>
              只看有变化
            </a-button>
            <select v-model="materialSortMode" class="journal-sort" aria-label="材料排序">
              <option value="quantity">按材料数量</option>
              <option value="change">按变化数量</option>
            </select>
          </div>
          <div class="toolbar-actions">
            <!-- 料理进度使用独立快照接口，入口仅在食物分类显示。 -->
            <a-button v-if="sourceFilter === 'bagscan-food'" type="primary" @click="goCookingProgress">原神料理进度表</a-button>
            <a-button :class="{ 'is-selected': !isToolbarCollapsed }" :aria-expanded="!isToolbarCollapsed" aria-controls="bag-material-filters" @click="toggleToolbarCollapse"><template #icon><FilterOutlined /></template>筛选<span v-if="selectedMaterials.length" class="filter-count">{{ selectedMaterials.length }}</span></a-button>
            <a-dropdown :trigger="['click']" placement="bottomRight" overlay-class-name="bag-menu-popup">
              <a-button aria-label="显示设置"><template #icon><SettingOutlined /></template><span class="display-settings-label">显示</span></a-button>
              <template #overlay>
                <a-menu>
                  <a-menu-item key="lower" @click="toggleLowerDocked">{{ isLowerDocked ? '取消卡片下沉' : '卡片下沉' }}</a-menu-item>
                </a-menu>
              </template>
            </a-dropdown>
          </div>
        </div>
        <div v-if="!isToolbarCollapsed" id="bag-material-filters" class="filter-panel">
          <label for="bag-material-select">指定材料</label>
          <a-select id="bag-material-select" v-model:value="selectedMaterials" mode="multiple" :max-tag-count="2" allow-clear placeholder="选择需要关注的材料" aria-label="筛选材料" popup-class-name="bag-select-popup" class="toolbar-filter">
            <a-select-option v-for="material in uniqueMaterials" :key="material" :value="material">{{ formatBagScanMaterialName(material) }}</a-select-option>
          </a-select>
          <button v-if="hasActiveFilter" type="button" class="text-button" @click="cancelSelection">清除筛选</button>
        </div>
        <div class="collection-meta" aria-live="polite">
          <span>当前显示 <strong>{{ visibleMaterialCount }}</strong> 种材料<button v-if="hasActiveFilter" type="button" class="text-button" @click="cancelSelection">清除筛选</button></span>
          <span v-if="visibleMaterialCount" class="collection-help">点按查看记录，长按切换关注</span>
        </div>

        <!-- 材料数量、最近变化和来源在同一个格子中，明细仍由原有弹窗展示。 -->
        <div class="bag-content" :aria-busy="isLoading">
          <a-alert v-if="bagDataError" class="bag-data-error" type="error" show-icon :message="bagDataError">
            <template #action><a-button size="small" @click="loadData">重试</a-button></template>
          </a-alert>
          <a-spin :spinning="isLoading">
            <a-empty v-if="!isLoading && !bagScanAccountsError && !bagDataError && materialGroups.length === 0" :description="emptyDescription">
              <!-- 优先恢复被筛掉的材料，默认关注为空时再提供浏览入口。 -->
              <a-button v-if="showChangedReset" type="primary" @click="changedOnly = false">显示全部变化状态</a-button>
              <a-button v-else-if="hasListCriteria && uniqueMaterials.length" type="primary" @click="cancelSelection">清除筛选条件</a-button>
              <a-button v-else-if="sourceFilter === 'followed'" type="primary" @click="sourceFilter = 'all'">浏览全部材料</a-button>
              <a-button v-else-if="hasActiveFilter" type="primary" @click="cancelSelection">清除筛选条件</a-button>
              <a-button v-else type="primary" @click="openAddMaterialModal">新增统计材料</a-button>
            </a-empty>
            <!-- 元素宝石和天赋书按系列标题分区，其余来源继续使用普通材料网格。 -->
            <div v-else-if="isMaterialGroupedView" class="material-sections" role="list" :aria-label="sourceFilter === 'bagscan-talent-book' ? '天赋书统计' : '元素宝石统计'">
              <section v-for="section in displayMaterialSections" :key="section.title" class="material-section" role="listitem">
                <h3 class="material-section-title">{{ section.title }}</h3>
                <div class="material-grid" role="list" :aria-label="`${section.title}材料`">
                  <BagMaterialCard
                    v-for="entry in section.groups"
                    :key="entry.group.orderKey"
                    :group="entry.group"
                    :in-blacklist="isBlacklisted(entry.group.name)"
                    @select="openMaterialDetail"
                    @long-press="toggleFollowMaterial"
                  />
                </div>
              </section>
            </div>
            <div v-else class="material-grid" role="list" aria-label="材料统计">
              <BagMaterialCard
                v-for="group in materialGroups"
                :key="group.orderKey"
                :group="group"
                :in-blacklist="isBlacklisted(group.name)"
                @select="openMaterialDetail"
                @long-press="toggleFollowMaterial"
              />
            </div>
          </a-spin>
        </div>
        </section>
      </div>
      </main>
    </div>

    <!-- 独立总览与统计图弹窗（支持「全部材料总览」与「我的关注总览」） -->
    <a-modal
      wrap-class-name="bag-journal-dialog"
      v-model:open="showOverviewModal"
      :title="overviewModalScope === 'all' ? '全部材料总览与统计图' : '我的关注总览与统计图'"
      :footer="null"
      width="980px"
      @cancel="closeOverviewModal"
    >
      <div class="overview-modal-shell">
        <div class="overview-modal-top">
          <div class="dialog-scope-switch">
            <button
              type="button"
              class="dialog-scope-btn"
              :class="{ active: overviewModalScope === 'all' }"
              @click="switchOverviewModalScope('all')"
            >
              全部材料 ({{ allMaterialGroups.length }})
            </button>
            <button
              type="button"
              class="dialog-scope-btn"
              :class="{ active: overviewModalScope === 'followed' }"
              @click="switchOverviewModalScope('followed')"
            >
              我的关注 ({{ followedMaterialGroups.length }})
            </button>
          </div>

          <div class="overview-modal-right">
            <a-input
              v-model:value="overviewModalSearch"
              allow-clear
              placeholder="在总览表中筛选材料..."
              class="overview-modal-search"
            />
            <a-button
              v-if="overviewModalScope === 'followed'"
              size="small"
              @click="openFollowedOverview"
            >
              独立全屏总览页
            </a-button>
          </div>
        </div>

        <div ref="modalOverviewChartRef" class="overview-modal-echart"></div>

        <div class="overview-modal-table-wrap">
          <table class="dialog-overview-table">
            <thead>
              <tr>
                <th>材料名称</th>
                <th>来源 / 分类</th>
                <th class="num-col">当前数量</th>
                <th class="num-col">最近变化</th>
                <th class="num-col">累计变化</th>
                <th class="num-col">记录数</th>
                <th>最新更新</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="group in overviewModalGroups"
                :key="`modal-ov-${group.orderKey}`"
                class="dialog-ledger-row"
                @click="openDetailFromOverviewModal(group)"
              >
                <td>
                  <!-- 名称按钮兼顾图标、键盘打开详情和整行点击。 -->
                  <button type="button" class="dialog-material-name" @click.stop="openDetailFromOverviewModal(group)">
                    <BagMaterialIcon :name="group.name" :category="group.category" :source="group.latest.source" :size="28" />
                    <span>{{ group.displayName }}</span>
                    <span v-if="group.isFollowed" class="dialog-source">已关注</span>
                  </button>
                </td>
                <td><span class="dialog-source">{{ group.sourceLabel }}</span></td>
                <td class="num-col"><strong>{{ formatNumber(group.latest.num, group.isExternalScript) }}</strong></td>
                <td class="num-col" :class="deltaClass(group.latestChange)">
                  {{ formatDelta(group.latestChange, group.isExternalScript) }}
                </td>
                <td class="num-col" :class="deltaClass(group.totalChange)">
                  {{ formatDelta(group.totalChange, group.isExternalScript) }}
                </td>
                <td class="num-col">{{ group.records.length }}</td>
                <td class="date-col">{{ group.latestDateLabel }}</td>
              </tr>
              <tr v-if="overviewModalGroups.length === 0">
                <td colspan="7" class="dialog-table-empty">暂无匹配的统计材料</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </a-modal>

    <!-- 材料详情集中展示数量、历史与趋势。 -->
    <a-modal wrap-class-name="bag-journal-dialog"
      v-model:open="showMaterialDetailModal"
      :footer="null"
      width="720px"
      @cancel="closeMaterialDetailModal"
    >
      <!-- 使用真实材料图标作为历史详情标题，标题文字保留完整名称。 -->
      <template #title>
        <span v-if="activeDetailGroup" class="dialog-material-name">
          <BagMaterialIcon :name="activeDetailGroup.name" :category="activeDetailGroup.category" :source="activeDetailGroup.latest.source" :size="36" />
          <span>{{ activeDetailGroup.displayName }}</span>
        </span>
        <span v-else>材料明细</span>
      </template>
      <template v-if="activeDetailGroup">
        <div class="mat-detail-metrics">
          <div class="detail-kpi">
            <span>当前数量</span>
            <strong>{{ formatNumber(activeDetailGroup.latest.num, activeDetailGroup.isExternalScript) }}</strong>
          </div>
          <div class="detail-kpi">
            <span>累计变化</span>
            <strong :class="deltaClass(activeDetailGroup.totalChange)">
              {{ formatDelta(activeDetailGroup.totalChange, activeDetailGroup.isExternalScript) }}
            </strong>
          </div>
          <div class="detail-kpi">
            <span>历史记录数</span>
            <strong>{{ activeDetailGroup.records.length }}</strong>
          </div>
          <div class="detail-kpi">
            <span>最近更新</span>
            <strong class="kpi-date">{{ activeDetailGroup.latestDateLabel }}</strong>
          </div>
        </div>

        <div class="mat-detail-chart-box">
          <div class="chart-header">
            <span class="chart-title">数量趋势</span>
          </div>
          <div v-if="activeDetailGroup.records.length >= 2" ref="detailChartRef" class="detail-echart"></div>
          <div v-else class="empty-block" style="padding: 28px 0;">仅有 1 条记录，暂无趋势变化曲线</div>
        </div>

        <div class="mat-detail-history">
          <div class="history-title">历史记录明细</div>
          <div class="history-table-wrapper">
            <table class="history-table">
              <thead>
                <tr>
                  <th>记录时间</th>
                  <th>记录数量</th>
                  <th>变化量</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="record in activeDetailGroup.decoratedRecords"
                  :key="`${activeDetailGroup.name}-${record.date}-${record.num}`"
                >
                  <td class="col-date">{{ record.date }}</td>
                  <td class="col-num">{{ formatNumber(record.num, activeDetailGroup.isExternalScript) }}</td>
                  <td class="col-diff" :class="deltaClass(record.diff)">
                    {{ record.diff === null ? '首条记录' : formatDelta(record.diff, activeDetailGroup.isExternalScript) }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <div class="mat-detail-actions">
          <div class="actions-left">
            <a-button
              v-if="!activeDetailGroup.isExternalScript"
              danger
              @click="handleDetailDelete"
            >
              删除材料
            </a-button>
            <a-button
              v-if="isBlacklisted(activeDetailGroup.name)"
              @click="removeFromBlackList(activeDetailGroup.name)"
            >
              移出黑名单
            </a-button>
            <a-button
              v-else
              @click="addToBlackList(activeDetailGroup.name)"
            >
              加入黑名单
            </a-button>
          </div>
          <div class="actions-right">
            <a-button type="primary" @click="closeMaterialDetailModal">确定</a-button>
          </div>
        </div>
      </template>
    </a-modal>

    <!-- 先展示角色的现有记录，联网同步期间仍可查看已知的超限材料。 -->
    <a-modal wrap-class-name="bag-journal-dialog" v-model:open="showDetailModal" title="溢出材料详情（大于 8000）" :footer="null" width="860px">
      <div class="overflow-toolbar">
        <p class="modal-help">打开时自动同步缺失、过期或不完整的国服角色背包。点击「刷新结果」可重新同步全部国服角色。</p>
        <a-button :loading="!!overflowPhase" @click="loadOverflow(true)"><template #icon><ReloadOutlined /></template>{{ overflowPhase === 'sync' ? '正在同步背包' : '刷新结果' }}</a-button>
      </div>
      <a-alert v-if="overflowError" class="overflow-load-error" type="error" show-icon :message="overflowError" :description="overflowAccounts.length ? '仍显示上次读取的结果，可再次刷新。' : undefined" />
      <a-spin :spinning="overflowPhase === 'cache' && !overflowLoaded" tip="正在读取账户与角色缓存">
        <div v-if="!overflowLoaded && !overflowAccounts.length && !overflowError" class="empty-block">正在读取全部账户的角色缓存…</div>
        <div v-else-if="overflowLoaded && !overflowAccounts.length && !overflowError" class="empty-block">暂无米游社账户，请先到账户管理添加账户。</div>
        <!-- 只保留整份详情的纵向滚动，账户与角色默认全部展开，不截断材料数量。 -->
        <div v-if="overflowAccounts.length" class="overflow-groups" aria-label="全部账户溢出材料" tabindex="0">
          <section v-for="account in overflowAccounts" :key="account.accountId" class="overflow-account">
            <header class="overflow-account-header">
              <h3>{{ account.name || '未命名账户' }}</h3>
              <a-tag>{{ account.platform === 'os' ? '国际服 · HoYoLAB' : '国服 · 米游社' }}</a-tag>
              <span>账户 {{ account.uidMasked || '-' }}</span>
            </header>
            <p v-if="account.status !== 'ready' || account.message" class="overflow-state" :class="{ 'is-warning': account.status === 'error' }" role="status">{{ account.message || (account.status === 'no_roles' ? '暂无原神角色，请到账户管理读取角色。' : '账户角色缓存读取失败，请稍后重试。') }}</p>
            <article v-for="role in account.roles" :key="`${role.uid}-${role.region}`" class="overflow-role">
              <header class="overflow-role-header">
                <div>
                  <h4>{{ role.nickname || '未命名角色' }}</h4>
                  <span>{{ maskRoleUID(role.uid) }} · {{ role.regionName || role.region }}</span>
                  <small v-if="['ready', 'stale', 'incomplete'].includes(role.status) || role.cachedAt || role.items.length" class="overflow-role-count">当前缓存 {{ role.items.length }} 项超限材料</small>
                </div>
                <a-tag :color="overflowStatusColor(role.status)">{{ overflowStatusLabel(role.status) }}</a-tag>
              </header>
              <p class="overflow-cache-time">缓存时间：{{ formatOverflowTime(role.cachedAt) }}</p>
              <p v-if="role.status !== 'ready' || role.message" class="overflow-state" :class="{ 'is-warning': role.status !== 'ready' }" role="status">{{ maskRoleMessage(role.message || overflowStatusMessage(role.status), role.uid) }}</p>
              <div v-if="role.items.length" class="overflow-list">
                <div v-for="(item, index) in role.items" :key="`${item.category}-${item.id}-${index}`" class="overflow-row">
                  <div class="overflow-material">
                    <!-- 溢出列表有物品编号，优先按编号区分同名的材料和任务道具。 -->
                    <BagMaterialIcon :name="item.name" :category="item.category" :item-id="item.id" :size="32" />
                    <div class="overflow-material-copy"><strong>{{ item.name }}</strong><small>{{ item.category || '未分类' }}</small></div>
                    <span class="overflow-material-number">{{ formatNumber(item.number) }}</span>
                  </div>
                  <div class="overflow-material-actions">
                    <a-tag v-if="isBlacklisted(item.name)" color="red">已加入黑名单</a-tag>
                    <a-button v-if="isBlacklisted(item.name)" size="small" :loading="blackListSaving[blackListName(item.name)]" @click="removeFromBlackList(item.name)">移出黑名单</a-button>
                    <a-button v-else size="small" :loading="blackListSaving[blackListName(item.name)]" @click="addToBlackList(item.name)">加入黑名单</a-button>
                  </div>
                </div>
              </div>
              <p v-else class="overflow-empty">{{ overflowEmptyText(role.status, role.cachedAt) }}</p>
            </article>
          </section>
        </div>
      </a-spin>
    </a-modal>

    <!-- 黑名单只做标记，不从材料网格中移除。 -->
    <a-modal wrap-class-name="bag-journal-dialog" v-model:open="showBlackListModal" title="黑名单管理" :footer="null" width="620px">
      <p class="modal-help">黑名单用于标记不想反复关注的材料，统计卡片仍会保留。</p>
      <div v-if="blackList.length === 0" class="empty-block">暂时没有黑名单材料。</div>
      <div v-else class="blacklist-tags">
        <a-tag v-for="item in blackList" :key="item" closable color="default" @close.prevent="removeFromBlackList(item)">
          <BagMaterialIcon :name="item" :size="22" /><span>{{ item }}</span>
        </a-tag>
      </div>
    </a-modal>

    <!-- 手动补充统计材料仍沿用原有材料名称校验，长按关注则由材料卡完成。 -->
    <a-modal wrap-class-name="bag-journal-dialog" v-model:open="showAddMaterialModal" title="新增统计材料" :footer="null" width="480px">
      <div class="add-form">
        <a-input v-model:value="newMaterialName" placeholder="输入材料名称" @pressEnter="addMaterial" />
        <a-button type="primary" block @click="addMaterial">确认添加</a-button>
      </div>
    </a-modal>

    <!-- 帮助弹窗列出旅行者札记需要启用的统计来源。 -->
    <a-modal wrap-class-name="bag-journal-dialog" v-model:open="showHelpModal" title="页面使用说明" :footer="null" width="560px">
      <div class="bag-help-content">
        <p class="modal-help">这个页面需要：</p>
        <ul class="bag-help-list">
          <li>提瓦特记事本（爱丽丝）脚本</li>
          <li>背包扫描（烏兔&amp;大梦）脚本</li>
          <li>长按加入关注</li>
        </ul>
      </div>
    </a-modal>

    <!-- 材料趋势图独立切换来源内的材料。 -->
    <a-modal wrap-class-name="bag-journal-dialog"
      v-model:open="showTrendModal"
      :footer="null"
      width="920px"
      @cancel="closeTrendModal"
    >
      <template #title>
        <span class="dialog-material-name">
          <BagMaterialIcon v-if="selectedTrendSummary" :name="trendMaterialName" :category="selectedTrendSummary.latest.category" :source="selectedTrendSummary.latest.source" :size="32" />
          <span>{{ trendModalTitle }}</span>
        </span>
      </template>
      <div class="trend-modal-toolbar">
        <div>
          <p class="modal-help">查看材料数量走势。</p>
          <strong v-if="selectedTrendSummary">{{ selectedTrendSummary.records.length }} 条记录</strong>
        </div>
        <a-select popup-class-name="bag-select-popup" v-model:value="trendMaterialName" class="trend-material-select" placeholder="选择材料" @change="renderTrendChart">
          <a-select-option v-for="material in trendMaterialOptions" :key="material" :value="material">
              {{ formatBagScanMaterialName(material) }}
          </a-select-option>
        </a-select>
      </div>

      <template v-if="selectedTrendSummary">
        <div class="trend-summary-strip">
          <div>
            <span>最新数量</span>
            <strong>{{ formatNumber(selectedTrendSummary.latest.num, selectedTrendSummary.isExternalScript) }}</strong>
          </div>
          <div>
            <span>最近变化</span>
            <strong :class="deltaClass(selectedTrendSummary.latestChange)">
              {{ formatDelta(selectedTrendSummary.latestChange, selectedTrendSummary.isExternalScript) }}
            </strong>
          </div>
          <div>
            <span>累计变化</span>
            <strong :class="deltaClass(selectedTrendSummary.totalChange)">
              {{ formatDelta(selectedTrendSummary.totalChange, selectedTrendSummary.isExternalScript) }}
            </strong>
          </div>
          <div>
            <span>最新记录</span>
            <strong>{{ selectedTrendSummary.latest.date }}</strong>
          </div>
        </div>
        <div ref="trendChartRef" class="trend-chart"></div>
      </template>
      <div v-else class="empty-block">暂无可展示的材料趋势。</div>
    </a-modal>

    <!-- 全自动周一保留账号切换、冷却时间与读取异常提示。 -->
    <a-modal wrap-class-name="bag-journal-dialog"
      v-model:open="showAutoMondayModal"
      title="全自动周一"
      :footer="null"
      width="920px"
      :after-close="stopAutoMondayClock"
    >
      <a-spin :spinning="autoMondayLoading">
        <div class="auto-monday-shell">
          <a-result
            v-if="autoMondayError && !autoMondayLoading"
            status="error"
            title="记录读取失败"
            :sub-title="autoMondayError"
          >
            <template #extra>
              <a-button type="primary" @click="loadAutoMondayRecords">
                <template #icon><ReloadOutlined /></template>
                重新读取
              </a-button>
            </template>
          </a-result>

          <template v-else>
            <a-alert
              v-if="autoMondayWarnings.length > 0"
              class="auto-monday-warning"
              type="warning"
              show-icon
              message="部分记录未能读取"
            >
              <template #description>
                <ul class="auto-monday-warning-list">
                  <li
                    v-for="(warning, index) in autoMondayWarnings.slice(0, 3)"
                    :key="`${warning.fileName}-${warning.line || 0}-${index}`"
                  >
                    {{ warning.fileName }}{{ warning.line ? ` · 第 ${warning.line} 行` : '' }}：{{ warning.message }}
                  </li>
                  <li v-if="autoMondayWarnings.length > 3">
                    另有 {{ autoMondayWarnings.length - 3 }} 条警告
                  </li>
                </ul>
              </template>
            </a-alert>

            <template v-if="autoMondayAccounts.length > 0">
              <div class="auto-monday-toolbar">
                <div class="auto-monday-account-copy">
                  <span>当前账号</span>
                  <strong>{{ selectedAutoMondayAccount?.account || '--' }}</strong>
                  <small v-if="selectedAutoMondayAccount">
                    文件更新于 {{ formatAutoMondayDate(selectedAutoMondayAccount.updatedAt) }}
                  </small>
                </div>
                <div class="auto-monday-toolbar-actions">
                  <a-select
                    popup-class-name="bag-select-popup" v-model:value="selectedAutoMondayFileName"
                    class="auto-monday-account-select"
                    aria-label="选择全自动周一账号"
                  >
                    <a-select-option
                      v-for="account in autoMondayAccounts"
                      :key="account.fileName"
                      :value="account.fileName"
                    >
                      {{ account.account }}
                    </a-select-option>
                  </a-select>
                  <a-tooltip title="刷新记录" overlay-class-name="bag-journal-tooltip">
                    <a-button
                      shape="circle"
                      :loading="autoMondayLoading"
                      aria-label="刷新全自动周一记录"
                      @click="loadAutoMondayRecords"
                    >
                      <template #icon><ReloadOutlined /></template>
                    </a-button>
                  </a-tooltip>
                </div>
              </div>

              <div class="auto-monday-summary">
                <div class="auto-monday-summary-item">
                  <span>任务总数</span>
                  <strong>{{ selectedAutoMondayTasks.length }}</strong>
                </div>
                <div class="auto-monday-summary-item is-ready">
                  <span>现在可执行</span>
                  <strong>{{ autoMondayReadyCount }}</strong>
                </div>
                <div class="auto-monday-summary-item is-cooling">
                  <span>冷却中</span>
                  <strong>{{ autoMondayCoolingCount }}</strong>
                </div>
                <div class="auto-monday-summary-item is-next">
                  <span>下一个就绪</span>
                  <strong>
                    {{ selectedAutoMondayTasks.length === 0 ? '暂无任务' : (autoMondayNextTask?.name || '全部就绪') }}
                  </strong>
                  <small v-if="autoMondayNextTask">
                    {{ formatAutoMondayRelative(autoMondayNextTask.readyAt) }}
                  </small>
                </div>
              </div>

              <div class="auto-monday-readiness">
                <div>
                  <span>本轮就绪进度</span>
                  <strong>{{ autoMondayReadyRate }}%</strong>
                </div>
                <a-progress
                  :percent="autoMondayReadyRate"
                  :show-info="false"
                  :stroke-color="autoMondayProgressColor"
                  trail-color="var(--mg-soft)"
                  aria-label="任务就绪比例"
                />
              </div>

              <div v-if="selectedAutoMondayTasks.length > 0" class="auto-monday-task-list">
                <article
                  v-for="(task, index) in selectedAutoMondayTasks"
                  :key="`${selectedAutoMondayFileName}-${task.name}-${task.readyAt}-${index}`"
                  class="auto-monday-task"
                  :class="{ 'is-ready': task.isReady }"
                >
                  <span class="auto-monday-task-marker" aria-hidden="true"></span>
                  <div class="auto-monday-task-main">
                    <strong>{{ task.name }}</strong>
                    <span>{{ formatAutoMondayDate(task.readyAt) }}</span>
                  </div>
                  <div class="auto-monday-task-status">
                    <a-tag :color="task.isReady ? 'green' : 'blue'">
                      {{ task.isReady ? '可执行' : '冷却中' }}
                    </a-tag>
                    <strong>{{ formatAutoMondayRelative(task.readyAt) }}</strong>
                  </div>
                </article>
              </div>
              <a-empty v-else description="这个账号还没有任务记录" />
            </template>

            <a-empty
              v-else-if="!autoMondayLoading"
              :description="autoMondayWarnings.length > 0 ? '没有可展示的有效记录' : 'record 目录中没有 TXT 记录'"
            >
              <a-button type="primary" @click="loadAutoMondayRecords">
                <template #icon><ReloadOutlined /></template>
                重新读取
              </a-button>
            </a-empty>
          </template>
        </div>
      </a-spin>
    </a-modal>

    <!-- 活动切换通知展示脚本最近一次识别快照，未知状态继续按未知值展示。 -->
    <a-modal
      wrap-class-name="bag-journal-dialog"
      v-model:open="showActivitySwitchNoticeModal"
      title="活动切换通知"
      :footer="null"
      width="980px"
    >
      <a-spin :spinning="activitySwitchNoticeLoading">
        <div class="activity-notice-shell">
          <a-result
            v-if="activitySwitchNoticeError && !activitySwitchNoticeLoading"
            status="error"
            title="识别结果读取失败"
            :sub-title="activitySwitchNoticeError"
          >
            <template #extra>
              <a-button type="primary" @click="loadActivitySwitchNoticeRecords">
                <template #icon><ReloadOutlined /></template>
                重新读取
              </a-button>
            </template>
          </a-result>

          <template v-else-if="activitySwitchNoticeResult">
            <div class="activity-notice-toolbar">
              <div class="auto-monday-account-copy">
                <span>最近一次运行</span>
                <strong>{{ formatActivitySwitchNoticeDate(activitySwitchNoticeResult.finishedAt || activitySwitchNoticeResult.updatedAt) }}</strong>
                <small>文件更新于 {{ formatActivitySwitchNoticeDate(activitySwitchNoticeFileUpdatedAt) }}</small>
              </div>
              <a-button :loading="activitySwitchNoticeLoading" @click="loadActivitySwitchNoticeRecords">
                <template #icon><ReloadOutlined /></template>
                刷新结果
              </a-button>
            </div>

            <a-alert
              v-if="activitySwitchNoticeResult.error"
              class="activity-notice-warning"
              type="warning"
              show-icon
              message="脚本运行结束时报告了错误"
              :description="activitySwitchNoticeResult.error"
            />

            <div class="activity-notice-section-grid">
              <article
                v-for="section in activitySwitchNoticeSections"
                :key="section.key"
                class="activity-notice-section"
              >
                <header class="activity-notice-section-header">
                  <strong>{{ section.label }}</strong>
                  <a-tag :color="activitySwitchNoticeStatusColor(section.status)">
                    {{ activitySwitchNoticeStatusLabel(section.status) }}
                  </a-tag>
                </header>
                <p v-if="section.reason" class="activity-notice-section-reason">{{ section.reason }}</p>

                <template v-if="section.key === 'activity'">
                  <div v-if="activitySwitchNoticeActivityDetails.length" class="activity-notice-detail-list">
                    <div
                      v-for="detail in activitySwitchNoticeActivityDetails"
                      :key="`${detail.name}-${detail.text || ''}`"
                      class="activity-notice-detail"
                    >
                      <strong>{{ detail.name || '未命名活动' }}</strong>
                      <span>{{ detail.text || '剩余时间未知' }}</span>
                      <small v-if="detail.desc">{{ detail.desc }}</small>
                    </div>
                  </div>
                  <div v-else-if="activitySwitchNoticeActivityNames.length" class="activity-notice-name-list">
                    <a-tag v-for="name in activitySwitchNoticeActivityNames" :key="name">{{ name }}</a-tag>
                  </div>
                  <span v-else class="activity-notice-empty-text">没有可确认的活动数据</span>
                </template>

                <template v-else-if="section.key === 'monthlyCard'">
                  <strong class="activity-notice-value">
                    月卡剩余 {{ activitySwitchNoticeMetric(section.data, 'days') }} 天
                  </strong>
                  <span class="activity-notice-detail-text">
                    <template v-if="section.data?.claimed === true">今日已领取</template>
                    <template v-else-if="section.data?.claimed === false">今日未领取</template>
                    <template v-else>今日领取状态未知</template>
                    <template v-if="section.data?.warnDays !== null && section.data?.warnDays !== undefined">
                      · 提醒阈值 {{ section.data.warnDays }} 天
                    </template>
                    <template v-if="section.data?.notified === true"> · 已发送提醒</template>
                  </span>
                </template>

                <template v-else-if="section.key === 'holyRelics'">
                  <strong class="activity-notice-value">
                    {{ activitySwitchNoticeMetric(section.data, 'remaining') }} 个剩余空间
                  </strong>
                  <span class="activity-notice-detail-text">
                    当前 {{ activitySwitchNoticeMetric(section.data, 'count') }} / {{ activitySwitchNoticeMetric(section.data, 'total') }}
                    <template v-if="section.data?.threshold !== null && section.data?.threshold !== undefined">
                      · 阈值 {{ section.data.threshold }}
                    </template>
                  </span>
                </template>

                <template v-else-if="section.key === 'dailyCommission'">
                  <strong class="activity-notice-value">
                    委托 {{ activitySwitchNoticePair(section.data?.daily) }}
                  </strong>
                  <span class="activity-notice-detail-text">
                    原粹树脂 {{ activitySwitchNoticePair(section.data?.physical) }}
                  </span>
                </template>

                <template v-else-if="section.key === 'longTermTrainingPoints'">
                  <strong class="activity-notice-value">
                    点数 {{ activitySwitchNoticeMetric(section.data, 'pointNumber') }}
                  </strong>
                  <span class="activity-notice-detail-text">
                    {{ activitySwitchNoticeMetric(section.data, 'expireTimeText') }}
                  </span>
                </template>

                <template v-else-if="section.key === 'campaignArea'">
                  <strong class="activity-notice-value">
                    剩余 {{ activitySwitchNoticeMetric(section.data, 'count') }} / {{ activitySwitchNoticeMetric(section.data, 'total') }}
                  </strong>
                  <span class="activity-notice-detail-text">{{ activitySwitchNoticeMetric(section.data, 'text') }}</span>
                </template>

                <template v-else-if="section.key === 'mapMission'">
                  <div v-if="activitySwitchNoticeMapMatches.length" class="activity-notice-name-list">
                    <a-tag v-for="match in activitySwitchNoticeMapMatches" :key="match">{{ match }}</a-tag>
                  </div>
                  <span v-else class="activity-notice-empty-text">没有可确认的地图任务</span>
                </template>

                <span v-else class="activity-notice-detail-text">
                  {{ formatActivitySwitchNoticeData(section.data) }}
                </span>
              </article>
            </div>
          </template>

          <a-empty
            v-else-if="!activitySwitchNoticeLoading"
            description="ActivitySwitchNotice 尚未生成识别结果，请先运行一次脚本"
          >
            <a-button type="primary" @click="loadActivitySwitchNoticeRecords">
              <template #icon><ReloadOutlined /></template>
              重新读取
            </a-button>
          </a-empty>
        </div>
      </a-spin>
    </a-modal>
  </div>
</template>

<script>
import { apiMethods } from '@/utils/api'
import api from '@/utils/api'
import { Modal, message } from 'ant-design-vue'
import { markRaw, provide } from 'vue'
import { useTheme } from '@/composables/useTheme'
import { Backpack, Moon, Sun, Layers, Star, NotebookText, Sprout, Utensils, TreePine, Hammer, BookOpen, Gem, Leaf, Pickaxe, Sparkles, Coins } from '@lucide/vue'
import {
  ArrowLeftOutlined,
  BarChartOutlined,
  BellOutlined,
  CalendarOutlined,
  DollarOutlined,
  FilterOutlined,
  MoreOutlined,
  PlusOutlined,
  QuestionCircleOutlined,
  ReloadOutlined,
  SearchOutlined,
  SettingOutlined,
  TableOutlined,
} from '@ant-design/icons-vue'
import './moongazer/palette.css'
import { preference, savePreference, useMoongazerIconDirectory } from './moongazer/client'
import * as echarts from 'echarts'
import BagMaterialCard from '@/components/bag/BagMaterialCard.vue'
import BagMaterialIcon from '@/components/bag/BagMaterialIcon.vue'
import { maskRoleUID, maskRoleMessage } from '@/utils/mysPrivacy'
import {
  formatNumber,
  formatDelta,
  deltaClass,
  resolveMaterialName,
  isTeyvatNotebookName,
  isTeyvatNotebookSource,
  isBagScanSource,
  parseBagScanMaterialName,
  formatBagScanMaterialName,
  elementalGemSubcategoryNames,
  resolveElementalGemSubcategory,
  talentBookSubcategoryNames,
  resolveTalentBookSubcategory
} from '@/utils/bagFormatters'

const autoMondayDateFormatter = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hour12: false
})

const BAG_ACCOUNT_STORAGE_KEY = 'autobgi_bag_statistics_account'
const BAG_MATERIAL_SORT_KEY = 'autobgi_bag_material_sort'

// 首次进入或遇到失效的偏好时，按当前持有数量降序展示。
function readMaterialSortMode() {
  try {
    return localStorage.getItem(BAG_MATERIAL_SORT_KEY) === 'change' ? 'change' : 'quantity'
  } catch {
    return 'quantity'
  }
}

// 优先沿用望月主题；旧背包偏好只用于首次映射，独立总览仍使用它自己的旧配置。
const readBagThemeMode = () => {
  const saved = preference('theme')
  if (saved === 'dark' || saved === 'light') return saved
  try {
    const legacy = localStorage.getItem('autobgi_bag_theme')
    if (legacy === 'mono') return 'dark'
    if (legacy === 'pink') return 'light'
  } catch { /* 存储不可用时读取系统主题。 */ }
  return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

const HUGE_CURRENCY_NAMES = new Set(['摩拉', '摩拉数值', '祝圣精华', '祝圣油膏', '大英雄的经验', '冒险家的经验', '流浪者的经验'])

export default {
  name: 'BagStatistics',
  // 本页所有材料图标共用同一份服务器目录，避免每个物品单独查询设置。
  setup() {
    provide('moongazerIconDirectory', useMoongazerIconDirectory())
    // 全局 Apple 主题只参与图表配色，保留本页原有独立主题按钮和偏好。
    const { isDark: globalIsDark } = useTheme()
    return { globalIsDark }
  },
  components: {
    BagMaterialCard,
    BagMaterialIcon,
    Backpack,
    Moon,
    Sun,
    ArrowLeftOutlined,
    BarChartOutlined,
    BellOutlined,
    CalendarOutlined,
    DollarOutlined,
    FilterOutlined,
    MoreOutlined,
    PlusOutlined,
    QuestionCircleOutlined,
    ReloadOutlined,
    SearchOutlined,
    SettingOutlined,
    TableOutlined,
  },
  data() {
    return {
      themeMode: readBagThemeMode(),
      items: [],
      bagScanAccounts: [],
      selectedBagAccount: typeof this.$route.query.bagAccount === 'string' ? this.$route.query.bagAccount : null,
      bagScanAccountsLoading: false,
      bagScanAccountsReady: false,
      bagScanAccountsError: '',
      bagDataError: '',
      bagAccountRequestId: 0,
      bagDataRequestId: 0,
      bagPageDisposed: false,
      sourceFilter: this.$route.query.sourceFilter === 'bagscan-food' ? 'bagscan-food' : 'followed',
      isToolbarCollapsed: localStorage.getItem('autobgi_bag_toolbar_collapsed') !== 'false',
      isLowerDocked: localStorage.getItem('autobgi_bag_cards_lower') === 'true',
      selectedMaterials: [],
      expandedMaterials: [],
      searchKeyword: '',
      // 变化筛选仅在本次浏览中生效，排序方式沿用浏览器上次的选择。
      changedOnly: false,
      materialSortMode: readMaterialSortMode(),
      followedMaterialKeys: [],
      followedMaterialSaving: false,
      isLoading: true,
      showDetailModal: false,
      // 读取缓存与联网同步共用一次请求生命周期，弹窗关闭时取消，保留最后展示的结果。
      overflowAccounts: [],
      overflowPhase: '',
      overflowLoaded: false,
      overflowError: '',
      overflowController: null,
      showBlackListModal: false,
      blackList: [],
      blackListSaving: {},
      showAddMaterialModal: false,
      newMaterialName: '',
      showHelpModal: false,
      showTrendModal: false,
      trendMaterialName: '',
      trendChart: null,
      showMaterialDetailModal: false,
      activeDetailGroup: null,
      detailChart: null,
      // 新增：全部总览 & 我的关注总览与统计图状态
      isOverviewCollapsed: localStorage.getItem('autobgi_bag_overview_collapsed') === 'true',
      allChartMode: 'category',
      excludeHugeCurrency: true,
      followedChartMode: 'trend',
      followedTrendDeltaMode: false,
      showFollowedInlineTable: false,
      inlineOverviewChart: null,
      showOverviewModal: false,
      overviewModalScope: 'all',
      overviewModalSearch: '',
      modalOverviewChart: null,
      showAutoMondayModal: false,
      autoMondayLoading: false,
      autoMondayError: '',
      autoMondayAccounts: [],
      autoMondayWarnings: [],
      selectedAutoMondayFileName: '',
      autoMondayNow: Date.now(),
      autoMondayClockOffset: 0,
      autoMondayTimer: null,
      showActivitySwitchNoticeModal: false,
      activitySwitchNoticeLoading: false,
      activitySwitchNoticeError: '',
      activitySwitchNoticeResult: null,
      activitySwitchNoticeFileUpdatedAt: ''
    }
  },
  computed: {
    // 桌面侧栏和手机分类使用同一份计数，与各来源现有的过滤规则一致。
    sourceNavigation() {
      return [
        { key: 'all', label: '全部材料', icon: Layers, count: this.availableMaterialCount, group: '材料来源' },
        { key: 'followed', label: '我的关注', icon: Star, count: this.followedMaterialCount },
        { key: 'notebook', label: '提瓦特记事本', icon: NotebookText, count: this.notebookMaterialCount },
        { key: 'bagscan-development', label: '养成道具', icon: Sprout, count: this.bagScanDevelopmentCount, group: '背包扫描' },
        { key: 'bagscan-food', label: '食物', icon: Utensils, count: this.bagScanFoodCount },
        { key: 'bagscan-wood', label: '木材', icon: TreePine, count: this.bagScanWoodCount },
        { key: 'bagscan-prototype', label: '原胚', icon: Hammer, count: this.bagScanPrototypeCount },
        { key: 'bagscan-talent-book', label: '天赋书', icon: BookOpen, count: this.bagScanTalentBookCount },
        { key: 'bagscan-elemental-gem', label: '元素宝石', icon: Gem, count: this.bagScanElementalGemCount },
        { key: 'bagscan-material', label: '材料', icon: Leaf, count: this.bagScanMaterialCount },
        { key: 'bagscan-forging-ore', label: '锻造矿', icon: Pickaxe, count: this.bagScanForgingOreCount },
        { key: 'bagscan-artifact-exp', label: '狗粮经验', icon: Sparkles, count: this.bagScanArtifactExpCount },
        { key: 'bagscan-wishes-mora', label: '抽卡资源&摩拉', icon: Coins, count: this.bagScanWishesMoraCount }
      ]
    },
    normalizedItems() {
      return this.items
        .map(record => this.normalizeRecord(record))
        .filter(item => item.cl && item.date)
        .sort((a, b) => {
          if (a.cl === b.cl) return a.timestamp - b.timestamp
          return a.cl.localeCompare(b.cl)
        })
    },

    // 材料列表与指定材料下拉共用来源范围，包含「我的关注」独立展示的规则。
    sourceMaterialGroups() {
      return this.allMaterialGroups.filter(group => this.matchesSourceFilter(group, this.sourceFilter))
    },
    uniqueMaterials() {
      return [...new Set(this.sourceMaterialGroups.map(item => item.name))].sort()
    },

    notebookMaterialCount() {
      return this.allMaterialGroups.filter(group => this.matchesSourceFilter(group, 'notebook')).length
    },

    followedMaterialCount() {
      return this.allMaterialGroups.filter(group => group.isFollowed).length
    },

    availableMaterialCount() {
      return this.allMaterialGroups.filter(group => !group.isFollowed).length
    },

    bagScanDevelopmentCount() {
      return this.allMaterialGroups.filter(group => this.matchesSourceFilter(group, 'bagscan-development')).length
    },

    bagScanFoodCount() {
      return this.allMaterialGroups.filter(group => this.matchesSourceFilter(group, 'bagscan-food')).length
    },

    bagScanWoodCount() {
      return this.allMaterialGroups.filter(group => this.matchesSourceFilter(group, 'bagscan-wood')).length
    },

    bagScanPrototypeCount() {
      return this.allMaterialGroups.filter(group => this.matchesSourceFilter(group, 'bagscan-prototype')).length
    },

    bagScanTalentBookCount() {
      return this.allMaterialGroups.filter(group => this.matchesSourceFilter(group, 'bagscan-talent-book')).length
    },

    bagScanElementalGemCount() {
      return this.allMaterialGroups.filter(group => this.matchesSourceFilter(group, 'bagscan-elemental-gem')).length
    },

    bagScanMaterialCount() {
      return this.allMaterialGroups.filter(group => this.matchesSourceFilter(group, 'bagscan-material')).length
    },

    bagScanForgingOreCount() {
      return this.allMaterialGroups.filter(group => this.matchesSourceFilter(group, 'bagscan-forging-ore')).length
    },

    bagScanArtifactExpCount() {
      return this.allMaterialGroups.filter(group => this.matchesSourceFilter(group, 'bagscan-artifact-exp')).length
    },

    bagScanWishesMoraCount() {
      return this.allMaterialGroups.filter(group => this.matchesSourceFilter(group, 'bagscan-wishes-mora')).length
    },

    totalMaterialCount() {
      return this.uniqueMaterials.length
    },

    totalRecordCount() {
      return this.normalizedItems.length
    },

    latestRecordDate() {
      const latest = this.normalizedItems.reduce((current, item) => {
        if (!current || item.timestamp > current.timestamp) return item
        return current
      }, null)
      return latest?.date || ''
    },

    // 排序只改变显示顺序，不计入可清除的筛选条件。
    hasListCriteria() {
      return this.changedOnly || this.selectedMaterials.length > 0 || this.searchKeyword.trim() !== ''
    },
    hasActiveFilter() {
      return this.hasListCriteria || this.sourceFilter !== 'all'
    },

    allMaterialGroups() {
      const groups = new Map()
      this.normalizedItems.forEach(item => {
        const sourceType = isTeyvatNotebookSource(item.source) || isTeyvatNotebookName(item.cl)
          ? 'notebook'
          : isBagScanSource(item.source) || parseBagScanMaterialName(item.cl).category
            ? 'bagscan'
            : 'legacy'
        const orderKey = `${sourceType}:${item.cl}`
        if (!groups.has(orderKey)) groups.set(orderKey, { sourceType, records: [] })
        groups.get(orderKey).records.push(item)
      })

      return [...groups.entries()].map(([orderKey, groupData]) => {
        const { sourceType, records } = groupData
        const name = records[0].cl
        records.sort((a, b) => a.timestamp - b.timestamp)
        const decoratedRecords = records.map((record, index) => ({
          ...record,
          diff: index === 0 ? null : record.num - records[index - 1].num
        }))
        const first = decoratedRecords[0]
        const latest = decoratedRecords[decoratedRecords.length - 1]
        const previous = decoratedRecords[decoratedRecords.length - 2]
        const latestChange = previous ? latest.num - previous.num : 0
        const totalChange = latest.num - first.num
        const bagScanMaterial = parseBagScanMaterialName(name)
        const materialName = resolveMaterialName(name)
        const bagScanCategories = [...new Set([
          ...records
            .filter(record => isBagScanSource(record.source))
            .map(record => record.category)
            .filter(Boolean),
          bagScanMaterial.category
        ].filter(Boolean))]
        const category = bagScanCategories.join('、')
        const elementalGemSubcategory = resolveElementalGemSubcategory(name)
        const talentBookSubcategory = resolveTalentBookSubcategory(name)
        const displayMaterialName = bagScanMaterial.category ? bagScanMaterial.materialName : name
        const pulls = materialName === '原石' ? Math.floor(latest.num / 160) : 0
        const isTeyvatNb = records.some(record => isTeyvatNotebookSource(record.source)) || isTeyvatNotebookName(name)
        const isBagScan = records.some(record => isBagScanSource(record.source))
        const isExternalScript = isTeyvatNb || isBagScan
        const isFollowed = this.followedMaterialKeys.includes(orderKey)
        const sourceLabels = []
        if (isTeyvatNb) sourceLabels.push('提瓦特记事本')
        if (isBagScan) {
          const categoryLabels = bagScanCategories.length
            ? bagScanCategories.map(item => `背包扫描·${item}`)
            : ['背包扫描']
          sourceLabels.push(...categoryLabels)
        }

        return {
          orderKey,
          sourceType,
          name,
          materialName,
          category,
          bagScanCategories,
          elementalGemSubcategory,
          talentBookSubcategory,
          displayName: pulls > 0 ? `${displayMaterialName}（${pulls} 抽）` : displayMaterialName,
          shortName: displayMaterialName,
          isTeyvatNotebook: isTeyvatNb,
          isBagScan,
          isExternalScript,
          isFollowed,
          sourceLabel: sourceLabels.length > 0 ? sourceLabels.join(' / ') : '本地脚本',
          records,
          decoratedRecords: decoratedRecords.slice().reverse(),
          first,
          latest,
          latestChange,
          totalChange,
          latestDateLabel: latest.date
        }
      })
    },

    // 已关注材料按固定优先级排序
    followedMaterialGroups() {
      return this.allMaterialGroups
        .filter(group => group.isFollowed)
        .sort((a, b) => this.compareMaterialGroups(a, b))
    },

    // ─── 新增：「全部总览」统计汇总与图表数据 ───
    allOverviewSummary() {
      const all = this.allMaterialGroups
      const risingCount = all.filter(g => g.latestChange > 0).length
      const fallingCount = all.filter(g => g.latestChange < 0).length
      const bagScanCount = all.filter(g => g.isBagScan).length
      const sources = new Set(all.map(g => g.sourceLabel))
      return {
        totalTypes: all.length,
        changedCount: risingCount + fallingCount,
        risingCount,
        fallingCount,
        bagScanCount,
        sourceCount: sources.size
      }
    },

    allCategoryChartData() {
      const buckets = new Map()
      const addBucket = (label, group) => {
        if (!buckets.has(label)) {
          buckets.set(label, { label, total: 0, changed: 0, sumQty: 0 })
        }
        const entry = buckets.get(label)
        entry.total += 1
        if (group.latestChange !== 0) entry.changed += 1
        entry.sumQty += Number(group.latest?.num) || 0
      }

      this.allMaterialGroups.forEach(group => {
        if (group.isTeyvatNotebook) {
          addBucket('提瓦特记事本', group)
        } else if (group.isBagScan && group.bagScanCategories.length > 0) {
          group.bagScanCategories.forEach(cat => addBucket(cat, group))
        } else if (group.isBagScan) {
          addBucket('背包扫描', group)
        } else {
          addBucket('本地脚本', group)
        }
      })

      return [...buckets.values()].sort((a, b) => b.total - a.total)
    },

    allTopQuantityChartData() {
      return this.allMaterialGroups
        .filter(group => {
          if (!this.excludeHugeCurrency) return true
          return !HUGE_CURRENCY_NAMES.has(group.materialName) && !HUGE_CURRENCY_NAMES.has(group.shortName)
        })
        .slice()
        .sort((a, b) => (b.latest?.num || 0) - (a.latest?.num || 0))
        .slice(0, 15)
    },

    allTopDeltaChartData() {
      return this.allMaterialGroups
        .filter(group => group.latestChange !== 0)
        .slice()
        .sort((a, b) => Math.abs(b.latestChange) - Math.abs(a.latestChange))
        .slice(0, 12)
    },

    // ─── 新增：「我的关注总览」统计汇总与图表数据 ───
    followedOverviewSummary() {
      const list = this.followedMaterialGroups
      let risingCount = 0
      let fallingCount = 0
      let flatCount = 0
      let positiveDeltaSum = 0
      let negativeDeltaSum = 0
      let recordCount = 0
      let latestDate = ''
      let latestTs = 0

      list.forEach(group => {
        recordCount += group.records.length
        if (group.latestChange > 0) {
          risingCount += 1
          positiveDeltaSum += group.latestChange
        } else if (group.latestChange < 0) {
          fallingCount += 1
          negativeDeltaSum += group.latestChange
        } else {
          flatCount += 1
        }
        if ((group.latest?.timestamp || 0) > latestTs) {
          latestTs = group.latest.timestamp
          latestDate = group.latest.date
        }
      })

      return {
        totalTypes: list.length,
        changedCount: risingCount + fallingCount,
        risingCount,
        fallingCount,
        flatCount,
        positiveDeltaSum,
        negativeDeltaSum,
        recordCount,
        latestDate
      }
    },

    followedTrendChartData() {
      const list = this.followedMaterialGroups.slice(0, 15)
      if (!list.length) return { dates: [], series: [] }

      const dateSet = new Set()
      list.forEach(group => {
        group.records.forEach(rec => {
          if (rec.date) dateSet.add(rec.date)
        })
      })
      const dates = [...dateSet].sort((a, b) => {
        const ta = new Date(a.replace(/-/g, '/')).getTime() || 0
        const tb = new Date(b.replace(/-/g, '/')).getTime() || 0
        return ta - tb
      })

      const series = list.map(group => {
        const map = new Map()
        group.records.forEach(rec => map.set(rec.date, rec.num))
        const firstVal = group.first?.num || 0
        // 按时间轴向前填充最近已知值，避免某天未扫描导致折线断裂
        let lastKnown = null
        const data = dates.map(d => {
          if (map.has(d)) lastKnown = map.get(d)
          if (lastKnown === null) return null
          return this.followedTrendDeltaMode ? lastKnown - firstVal : lastKnown
        })
        return {
          name: group.shortName,
          isExternalScript: group.isExternalScript,
          data
        }
      })

      return { dates, series }
    },

    hasInlineChartData() {
      if (this.sourceFilter === 'all') {
        if (this.allChartMode === 'category') return this.allCategoryChartData.length > 0
        if (this.allChartMode === 'top') return this.allTopQuantityChartData.length > 0
        return this.allTopDeltaChartData.length > 0
      }
      if (this.sourceFilter === 'followed') {
        return this.followedMaterialGroups.length > 0
      }
      return false
    },

    activeInlineChartCaption() {
      if (this.sourceFilter === 'all') {
        if (this.allChartMode === 'category') return '统计各来源与背包扫描分类的材料种数及近期有变化的材料数'
        if (this.allChartMode === 'top') return '展示当前持有数量最多的前 15 种材料（悬停可查看详细数量与近期变化）'
        return '展示最近一次记录中增减幅度最大的前 12 种材料'
      }
      if (this.followedChartMode === 'trend') {
        return this.followedTrendDeltaMode
          ? '以每项关注材料首条记录为基准（0），对比各自累计增减变化量'
          : '对比所有已关注材料的历史数量变化曲线（数值量级差异较大时可切换「相对变化」）'
      }
      return '同图对比已关注材料的当前持有数量与最近一次增减量'
    },

    overviewModalGroups() {
      const base = this.overviewModalScope === 'all'
        ? this.allMaterialGroups.slice().sort((a, b) => this.compareMaterialGroups(a, b))
        : this.followedMaterialGroups
      const kw = this.overviewModalSearch.trim().toLocaleLowerCase('zh-CN')
      if (!kw) return base
      return base.filter(g => `${g.name} ${g.materialName} ${g.sourceLabel}`.toLocaleLowerCase('zh-CN').includes(kw))
    },

    // 先应用搜索和指定材料，保留关闭变化筛选后可恢复的结果。
    matchingMaterialGroups() {
      const keyword = this.searchKeyword.trim().toLocaleLowerCase('zh-CN')
      return this.sourceMaterialGroups.filter(group => {
        const materialMatched = this.selectedMaterials.length === 0 || this.selectedMaterials.includes(group.name)
        const searchText = `${group.name} ${group.materialName} ${group.category}`.toLocaleLowerCase('zh-CN')
        return materialMatched && searchText.includes(keyword)
      })
    },

    // 用原始数量比较，最近的增加和减少按绝对幅度排名，同值沿用既有材料次序。
    materialGroups() {
      const groups = this.changedOnly
        ? this.matchingMaterialGroups.filter(group => group.latestChange !== 0)
        : this.matchingMaterialGroups.slice()
      const byChange = this.materialSortMode === 'change'
      return groups.sort((a, b) => {
        const difference = byChange ? Math.abs(b.latestChange) - Math.abs(a.latestChange) : b.latest.num - a.latest.num
        return difference || this.compareMaterialGroups(a, b)
      })
    },
    // 仅当关闭变化筛选就能看到材料时，提供保留来源和搜索词的快捷操作。
    showChangedReset() {
      return this.changedOnly && this.matchingMaterialGroups.length > 0 && this.materialGroups.length === 0
    },

    isMaterialGroupedView() {
      return this.sourceFilter === 'bagscan-elemental-gem' || this.sourceFilter === 'bagscan-talent-book'
    },

    displayMaterialSections() {
      const indexedGroups = this.materialGroups.map((group, index) => ({ group, index }))
      const grouped = new Map()
      const isTalentBookView = this.sourceFilter === 'bagscan-talent-book'
      const subcategoryNames = isTalentBookView ? talentBookSubcategoryNames : elementalGemSubcategoryNames
      const fallbackTitle = isTalentBookView ? '其他天赋书' : '其他元素宝石'
      indexedGroups.forEach(entry => {
        const title = (isTalentBookView ? entry.group.talentBookSubcategory : entry.group.elementalGemSubcategory) || fallbackTitle
        if (!grouped.has(title)) grouped.set(title, [])
        grouped.get(title).push(entry)
      })
      // 图鉴外的新系列沿用原有顺序，切换数量排序时仅调整同一标题下的卡片。
      const subcategory = isTalentBookView ? 'talentBookSubcategory' : 'elementalGemSubcategory'
      const detectedTitles = [...new Set(this.sourceMaterialGroups
        .filter(group => group[subcategory] && !subcategoryNames.includes(group[subcategory]))
        .sort(this.compareMaterialGroups)
        .map(group => group[subcategory]))]
      const orderedTitles = [
        ...subcategoryNames,
        ...detectedTitles,
        ...(grouped.has(fallbackTitle) ? [fallbackTitle] : [])
      ]
      return orderedTitles
        .filter(title => grouped.has(title))
        .map(title => ({ title, groups: grouped.get(title) }))
    },

    visibleMaterialCount() {
      return this.materialGroups.length
    },

    changedMaterialCount() {
      return this.allMaterialGroups.filter(group => group.latestChange !== 0).length
    },

    fallingMaterialCount() {
      return this.materialGroups.filter(group => group.latestChange < 0).length
    },

    emptyDescription() {
      if (this.sourceFilter.startsWith('bagscan-') && !this.bagScanAccounts.length) return '暂无背包扫描记录，请扫描后刷新账户'
      if (this.sourceFilter === 'followed' && !this.sourceMaterialGroups.length) return '还没有关注材料，长按材料卡即可加入关注'
      if (this.hasListCriteria && this.sourceMaterialGroups.length) return '没有符合筛选条件的材料'
      return this.hasActiveFilter ? '当前筛选条件下没有材料统计记录' : '还没有背包统计数据'
    },

    trendMaterialOptions() {
      return this.uniqueMaterials
    },

    selectedTrendRecords() {
      if (!this.trendMaterialName) return []
      return this.normalizedItems
        .filter(item => item.cl === this.trendMaterialName)
        .sort((a, b) => a.timestamp - b.timestamp)
    },

    selectedTrendSummary() {
      const records = this.selectedTrendRecords
      if (records.length === 0) return null
      const first = records[0]
      const latest = records[records.length - 1]
      const previous = records[records.length - 2]
      return {
        records,
        first,
        latest,
        isTeyvatNotebook: records.some(record => isTeyvatNotebookSource(record.source)) || isTeyvatNotebookName(this.trendMaterialName),
        isBagScan: records.some(record => isBagScanSource(record.source)),
        isExternalScript: records.some(record => isTeyvatNotebookSource(record.source) || isBagScanSource(record.source)) || isTeyvatNotebookName(this.trendMaterialName),
        latestChange: previous ? latest.num - previous.num : 0,
        totalChange: latest.num - first.num
      }
    },

    trendModalTitle() {
      return this.trendMaterialName ? `${formatBagScanMaterialName(this.trendMaterialName)} 变化趋势` : '材料变化趋势'
    },

    selectedAutoMondayAccount() {
      return this.autoMondayAccounts.find(account => account.fileName === this.selectedAutoMondayFileName) || null
    },

    selectedAutoMondayTasks() {
      const tasks = Array.isArray(this.selectedAutoMondayAccount?.tasks)
        ? this.selectedAutoMondayAccount.tasks
        : []
      return tasks
        .map(task => {
          const timestamp = new Date(task.readyAt).getTime()
          return {
            ...task,
            timestamp,
            isReady: Number.isFinite(timestamp) && timestamp <= this.autoMondayNow
          }
        })
        .filter(task => task.name && Number.isFinite(task.timestamp))
        .sort((a, b) => {
          if (a.isReady !== b.isReady) return a.isReady ? -1 : 1
          return a.isReady ? b.timestamp - a.timestamp : a.timestamp - b.timestamp
        })
    },

    autoMondayReadyCount() {
      return this.selectedAutoMondayTasks.filter(task => task.isReady).length
    },

    autoMondayCoolingCount() {
      return this.selectedAutoMondayTasks.length - this.autoMondayReadyCount
    },

    autoMondayReadyRate() {
      const total = this.selectedAutoMondayTasks.length
      return total === 0 ? 0 : Math.round((this.autoMondayReadyCount / total) * 100)
    },

    autoMondayNextTask() {
      return this.selectedAutoMondayTasks.find(task => !task.isReady) || null
    },

    autoMondayProgressColor() {
      // 就绪比例使用望月主题的完成色或进度条色。
      return this.autoMondayReadyRate === 100 ? 'var(--mg-positive)' : 'var(--mg-brand)'
    },

    activitySwitchNoticeSections() {
      const sectionLabels = [
        ['activity', '活动'],
        ['monthlyCard', '月卡'],
        ['campaignArea', '周本'],
        ['dailyCommission', '每日委托与树脂'],
        ['longTermTrainingPoints', '历练点'],
        ['mapMission', '地图任务'],
        ['holyRelics', '圣遗物空间']
      ]
      const sections = this.activitySwitchNoticeResult?.sections || {}
      return sectionLabels.map(([key, label]) => ({
        key,
        label,
        ...(sections[key] || { status: 'not_run', data: null, reason: '本次结果没有该分段' })
      }))
    },

    activitySwitchNoticeActivityDetails() {
      const data = this.activitySwitchNoticeResult?.sections?.activity?.data
      return Array.isArray(data?.details) ? data.details.filter(item => item && item.name) : []
    },

    activitySwitchNoticeActivityNames() {
      const data = this.activitySwitchNoticeResult?.sections?.activity?.data
      return Array.isArray(data?.names) ? data.names.filter(Boolean) : []
    },

    activitySwitchNoticeMapMatches() {
      const data = this.activitySwitchNoticeResult?.sections?.mapMission?.data
      return Array.isArray(data?.matches)
        ? data.matches.map(item => item?.text).filter(Boolean)
        : []
    },

    isDarkMode() {
      return this.themeMode === 'dark'
    },

    chartPalette() {
      // Canvas 不继承页面样式，全局 Apple 主题使用与深色玻璃面板一致的配色。
      if (this.globalIsDark) {
        return {
          line: '#0a84ff', point: '#64b5ff', secondary: '#7976ff',
          positive: '#30d158', negative: '#ff6961',
          axis: '#a1a1a6', axisLine: 'rgba(255, 255, 255, 0.14)', grid: 'rgba(255, 255, 255, 0.10)',
          tooltipBg: '#1c1c1e', tooltipBorder: 'rgba(255, 255, 255, 0.14)', tooltipText: '#f5f5f7',
          areaStart: 'rgba(10,132,255,.18)', areaEnd: 'rgba(10,132,255,.02)',
          seriesColors: ['#0a84ff', '#bf5af2', '#40c8e0', '#ff9f0a', '#64d2ff', '#ff375f', '#30d158', '#7976ff']
        }
      }
      // Canvas 不继承 CSS 变量，为图表提供与玻璃面板一致的明暗色值。
      return this.isDarkMode
        ? {
            line: '#7fb2ff', point: '#a3c9ff', secondary: '#b59aef',
            positive: '#3fbf87', negative: '#f9736c',
            axis: '#a6b5d1', axisLine: '#455a80', grid: 'rgba(160,185,235,.14)',
            tooltipBg: '#1f2c4b', tooltipBorder: '#536990', tooltipText: '#e3e9f6',
            areaStart: 'rgba(127,178,255,.28)', areaEnd: 'rgba(127,178,255,.02)',
            seriesColors: ['#7fb2ff', '#b59aef', '#52c7ba', '#e5bc72', '#81caed', '#e39aaa', '#85cb8a', '#a8a8f0']
          }
        : {
            line: '#1668dc', point: '#1459bd', secondary: '#8059b1',
            positive: '#187a4f', negative: '#c53732',
            axis: '#55617c', axisLine: '#bdcbe1', grid: 'rgba(110,130,180,.18)',
            tooltipBg: '#f7faff', tooltipBorder: '#c9d4ea', tooltipText: '#141c30',
            areaStart: 'rgba(22,104,220,.20)', areaEnd: 'rgba(22,104,220,.02)',
            seriesColors: ['#1668dc', '#8059b1', '#128372', '#a8791c', '#2989b6', '#ae536e', '#49863e', '#6869b9']
          }
    }
  },

  watch: {
    // 全局主题即时切换时重绘现有画布，返回默认主题后恢复原页面色板。
    globalIsDark() {
      this.$nextTick(() => {
        if (this.detailChart) this.renderDetailChart()
        if (this.trendChart) this.renderTrendChart()
        if (this.inlineOverviewChart) this.renderInlineOverviewChart()
        if (this.modalOverviewChart) this.renderModalOverviewChart()
      })
    },
    // 记住卡片排序；即使浏览器禁止存储，本次切换仍可即时生效。
    materialSortMode(mode) {
      try { localStorage.setItem(BAG_MATERIAL_SORT_KEY, mode) }
      catch { /* 存储不可用时保留本次选择。 */ }
    },
    // 同步使旧请求失效，快速关闭再打开也不能被前一次响应覆盖。
    showDetailModal: {
      flush: 'sync',
      handler(open) {
        if (!open) this.invalidateOverflowRequest()
      }
    },
    sourceFilter() {
      this.$nextTick(() => this.renderInlineOverviewChart())
    },
    allMaterialGroups() {
      if ((this.sourceFilter === 'all' || this.sourceFilter === 'followed') && !this.isOverviewCollapsed) {
        this.$nextTick(() => this.renderInlineOverviewChart())
      }
      if (this.showOverviewModal) {
        this.$nextTick(() => this.renderModalOverviewChart())
      }
    },
    followedMaterialKeys() {
      if (this.sourceFilter === 'followed' && !this.isOverviewCollapsed) {
        this.$nextTick(() => this.renderInlineOverviewChart())
      }
      if (this.showOverviewModal && this.overviewModalScope === 'followed') {
        this.$nextTick(() => this.renderModalOverviewChart())
      }
    }
  },

  async mounted() {
    this.loadThemeMode()
    window.addEventListener('resize', this.handleOverviewChartResize)
    await Promise.all([
      this.loadBagScanAccounts(),
      this.loadBagStatisticsPreference(),
      this.loadBlackList()
    ])
  },

  beforeUnmount() {
    this.bagPageDisposed = true
    this.bagAccountRequestId++
    this.bagDataRequestId++
    this.invalidateOverflowRequest()
    this.clearThemeClass()
    window.removeEventListener('resize', this.handleTrendChartResize)
    window.removeEventListener('resize', this.handleDetailChartResize)
    window.removeEventListener('resize', this.handleOverviewChartResize)
    this.stopAutoMondayClock()
    if (this.trendChart) {
      this.trendChart.dispose()
      this.trendChart = null
    }
    if (this.detailChart) {
      this.detailChart.dispose()
      this.detailChart = null
    }
    if (this.inlineOverviewChart) {
      this.inlineOverviewChart.dispose()
      this.inlineOverviewChart = null
    }
    if (this.modalOverviewChart) {
      this.modalOverviewChart.dispose()
      this.modalOverviewChart = null
    }
  },

  methods: {
    formatNumber,
    formatDelta,
    deltaClass,
    formatBagScanMaterialName,
    maskRoleUID,
    maskRoleMessage,

    loadThemeMode() {
      this.themeMode = readBagThemeMode()
      this.applyThemeClass()
    },

    applyThemeClass() {
      // Ant 弹层挂在 body，这两个类只在本页挂载期间提供望月主题。
      document.body.classList.add('bag-journal-page')
      document.body.classList.toggle('bag-journal-dark', this.isDarkMode)
    },

    clearThemeClass() {
      document.body.classList.remove('bag-journal-page', 'bag-journal-dark')
    },

    toggleThemeMode() {
      this.themeMode = this.isDarkMode ? 'light' : 'dark'
      savePreference('theme', this.themeMode)
      this.applyThemeClass()
      this.$nextTick(() => {
        if (this.detailChart) this.renderDetailChart()
        if (this.trendChart) this.renderTrendChart()
        if (this.inlineOverviewChart) this.renderInlineOverviewChart()
        if (this.modalOverviewChart) this.renderModalOverviewChart()
      })
    },

    // ─── 新增：总览面板与 ECharts 渲染逻辑 ───
    toggleOverviewCollapse() {
      this.isOverviewCollapsed = !this.isOverviewCollapsed
      try {
        localStorage.setItem('autobgi_bag_overview_collapsed', String(this.isOverviewCollapsed))
      } catch (e) {
        // ignore
      }
      if (!this.isOverviewCollapsed) {
        this.$nextTick(() => this.renderInlineOverviewChart())
      }
    },

    switchAllChartMode(mode) {
      if (this.allChartMode === mode) return
      this.allChartMode = mode
      this.$nextTick(() => this.renderInlineOverviewChart())
    },

    switchFollowedChartMode(mode) {
      if (this.followedChartMode === mode) return
      this.followedChartMode = mode
      this.$nextTick(() => this.renderInlineOverviewChart())
    },

    setFollowedTrendDeltaMode(enabled) {
      if (this.followedTrendDeltaMode === enabled) return
      this.followedTrendDeltaMode = enabled
      this.$nextTick(() => this.renderInlineOverviewChart())
    },

    handleOverviewChartResize() {
      this.inlineOverviewChart?.resize()
      this.modalOverviewChart?.resize()
    },

    buildOverviewChartOption(scope, mode) {
      const palette = this.chartPalette
      const isMobile = typeof window !== 'undefined' && window.innerWidth <= 640
      const baseTooltip = {
        trigger: 'axis',
        confine: true,
        backgroundColor: palette.tooltipBg,
        borderColor: palette.tooltipBorder,
        textStyle: { color: palette.tooltipText, fontSize: 12 }
      }

      if (scope === 'all') {
        if (mode === 'category') {
          const rows = this.allCategoryChartData
          return {
            animationDuration: 300,
            tooltip: {
              ...baseTooltip,
              axisPointer: { type: 'shadow' },
              formatter(params) {
                const idx = params[0]?.dataIndex ?? 0
                const row = rows[idx]
                if (!row) return ''
                return [
                  `<b>${row.label}</b>`,
                  `材料种数：<b>${row.total}</b> 种`,
                  `近期变动：<b>${row.changed}</b> 种`,
                  `库存总量：<b>${formatNumber(row.sumQty)}</b>`
                ].join('<br/>')
              }
            },
            legend: {
              top: 0,
              left: 0,
              itemWidth: 12,
              itemHeight: 8,
              textStyle: { color: palette.axis, fontSize: 12, fontWeight: 600 }
            },
            grid: { top: 38, left: 42, right: 20, bottom: rows.length > 6 ? 44 : 26 },
            xAxis: {
              type: 'category',
              data: rows.map(r => r.label),
              axisLine: { lineStyle: { color: palette.axisLine } },
              axisTick: { show: false },
              axisLabel: {
                color: palette.axis,
                fontSize: 11,
                interval: 0,
                rotate: rows.length > 6 ? 25 : 0
              }
            },
            yAxis: {
              type: 'value',
              minInterval: 1,
              axisLabel: { color: palette.axis, fontSize: 11 },
              splitLine: { lineStyle: { color: palette.grid, type: 'dashed' } }
            },
            series: [
              {
                name: '材料种数',
                type: 'bar',
                barMaxWidth: 22,
                itemStyle: { color: palette.line, borderRadius: [5, 5, 0, 0] },
                data: rows.map(r => r.total)
              },
              {
                name: '近期有变化',
                type: 'bar',
                barMaxWidth: 22,
                itemStyle: { color: palette.secondary, borderRadius: [5, 5, 0, 0] },
                data: rows.map(r => r.changed)
              }
            ]
          }
        }

        if (mode === 'top') {
          const rows = this.allTopQuantityChartData
          return {
            animationDuration: 300,
            tooltip: {
              ...baseTooltip,
              axisPointer: { type: 'shadow' },
              formatter(params) {
                const idx = params[0]?.dataIndex ?? 0
                const row = rows[idx]
                if (!row) return ''
                return [
                  `<b>${row.displayName}</b>`,
                  `来源：${row.sourceLabel}`,
                  `当前数量：<b>${formatNumber(row.latest.num, row.isExternalScript)}</b>`,
                  `最近变化：<b>${formatDelta(row.latestChange, row.isExternalScript)}</b>`
                ].join('<br/>')
              }
            },
            grid: { top: 20, left: 56, right: 20, bottom: 48 },
            xAxis: {
              type: 'category',
              data: rows.map(r => r.shortName),
              axisLine: { lineStyle: { color: palette.axisLine } },
              axisTick: { show: false },
              axisLabel: {
                color: palette.axis,
                fontSize: 11,
                interval: 0,
                rotate: 28,
                width: 72,
                overflow: 'truncate'
              }
            },
            yAxis: {
              type: 'value',
              axisLabel: {
                color: palette.axis,
                fontSize: 11,
                formatter: v => formatNumber(v)
              },
              splitLine: { lineStyle: { color: palette.grid, type: 'dashed' } }
            },
            series: [
              {
                name: '当前数量',
                type: 'bar',
                barMaxWidth: 24,
                itemStyle: { color: palette.line, borderRadius: [5, 5, 0, 0] },
                data: rows.map(r => r.latest.num)
              }
            ]
          }
        }

        // mode === 'delta'
        const rows = this.allTopDeltaChartData
        return {
          animationDuration: 300,
          tooltip: {
            ...baseTooltip,
            axisPointer: { type: 'shadow' },
            formatter(params) {
              const idx = params[0]?.dataIndex ?? 0
              const row = rows[idx]
              if (!row) return ''
              return [
                `<b>${row.displayName}</b>`,
                `最近变化：<b>${formatDelta(row.latestChange, row.isExternalScript)}</b>`,
                `当前持有：<b>${formatNumber(row.latest.num, row.isExternalScript)}</b>`
              ].join('<br/>')
            }
          },
          grid: { top: 20, left: 56, right: 20, bottom: 48 },
          xAxis: {
            type: 'category',
            data: rows.map(r => r.shortName),
            axisLine: { lineStyle: { color: palette.axisLine } },
            axisTick: { show: false },
            axisLabel: {
              color: palette.axis,
              fontSize: 11,
              interval: 0,
              rotate: 28,
              width: 72,
              overflow: 'truncate'
            }
          },
          yAxis: {
            type: 'value',
            axisLabel: {
              color: palette.axis,
              fontSize: 11,
              formatter: v => formatDelta(v)
            },
            splitLine: { lineStyle: { color: palette.grid, type: 'dashed' } }
          },
          series: [
            {
              name: '最近变化量',
              type: 'bar',
              barMaxWidth: 24,
              data: rows.map(r => ({
                value: r.latestChange,
                itemStyle: {
                  color: r.latestChange >= 0 ? palette.positive : palette.negative,
                  borderRadius: r.latestChange >= 0 ? [5, 5, 0, 0] : [0, 0, 5, 5]
                }
              }))
            }
          ]
        }
      }

      // scope === 'followed'
      if (mode === 'trend') {
        const { dates, series } = this.followedTrendChartData
        const deltaMode = this.followedTrendDeltaMode
        return {
          animationDuration: 300,
          color: palette.seriesColors,
          tooltip: {
            ...baseTooltip,
            formatter(params) {
              if (!Array.isArray(params) || !params.length) return ''
              const lines = [`<b>${params[0].axisValue}</b>`]
              params.forEach(p => {
                if (p.value === null || p.value === undefined) return
                const text = deltaMode ? formatDelta(p.value) : formatNumber(p.value)
                lines.push(`${p.marker} ${p.seriesName}：<b>${text}</b>`)
              })
              return lines.join('<br/>')
            }
          },
          legend: {
            type: 'scroll',
            top: 0,
            left: 0,
            itemWidth: 12,
            itemHeight: 8,
            textStyle: { color: palette.axis, fontSize: 11, fontWeight: 600 }
          },
          grid: { top: 40, left: 56, right: 22, bottom: 28 },
          xAxis: {
            type: 'category',
            boundaryGap: false,
            data: dates,
            axisLine: { lineStyle: { color: palette.axisLine } },
            axisLabel: { color: palette.axis, fontSize: 11 }
          },
          yAxis: {
            type: 'value',
            axisLabel: {
              color: palette.axis,
              fontSize: 11,
              formatter: v => (deltaMode ? formatDelta(v) : formatNumber(v))
            },
            splitLine: { lineStyle: { color: palette.grid, type: 'dashed' } }
          },
          series: series.map(s => ({
            name: s.name,
            type: 'line',
            smooth: 0.3,
            connectNulls: true,
            symbol: 'circle',
            symbolSize: 5,
            lineStyle: { width: 2.2 },
            data: s.data
          }))
        }
      }

      // followed bar mode: 当前数量 + 最近变化
      const rows = this.followedMaterialGroups.slice(0, 15)
      return {
        animationDuration: 300,
        tooltip: {
          ...baseTooltip,
          axisPointer: { type: 'shadow' },
          formatter(params) {
            const idx = params[0]?.dataIndex ?? 0
            const row = rows[idx]
            if (!row) return ''
            return [
              `<b>${row.displayName}</b>`,
              `当前数量：<b>${formatNumber(row.latest.num, row.isExternalScript)}</b>`,
              `最近变化：<b>${formatDelta(row.latestChange, row.isExternalScript)}</b>`,
              `累计变化：<b>${formatDelta(row.totalChange, row.isExternalScript)}</b>`
            ].join('<br/>')
          }
        },
        legend: {
          top: 0,
          left: 0,
          itemWidth: 12,
          itemHeight: 8,
          textStyle: { color: palette.axis, fontSize: 12, fontWeight: 600 }
        },
        grid: { top: 38, left: 54, right: isMobile ? 42 : 54, bottom: 46 },
        xAxis: {
          type: 'category',
          data: rows.map(r => r.shortName),
          axisLine: { lineStyle: { color: palette.axisLine } },
          axisTick: { show: false },
          axisLabel: {
            color: palette.axis,
            fontSize: 11,
            interval: 0,
            rotate: 26,
            width: 72,
            overflow: 'truncate'
          }
        },
        yAxis: [
          {
            type: 'value',
            name: '当前数量',
            nameTextStyle: { color: palette.axis, fontSize: 11 },
            axisLabel: { color: palette.axis, fontSize: 11, formatter: v => formatNumber(v) },
            splitLine: { lineStyle: { color: palette.grid, type: 'dashed' } }
          },
          {
            type: 'value',
            name: '最近变化',
            nameTextStyle: { color: palette.secondary, fontSize: 11 },
            axisLabel: { color: palette.secondary, fontSize: 11, formatter: v => formatDelta(v) },
            splitLine: { show: false }
          }
        ],
        series: [
          {
            name: '当前数量',
            type: 'bar',
            yAxisIndex: 0,
            barMaxWidth: 22,
            itemStyle: { color: palette.line, borderRadius: [5, 5, 0, 0] },
            data: rows.map(r => r.latest.num)
          },
          {
            name: '最近变化',
            type: 'line',
            yAxisIndex: 1,
            smooth: 0.3,
            symbol: 'circle',
            symbolSize: 7,
            itemStyle: { color: palette.secondary, borderColor: palette.tooltipBg, borderWidth: 1.5 },
            lineStyle: { width: 2.5, color: palette.secondary },
            data: rows.map(r => r.latestChange)
          }
        ]
      }
    },

    renderInlineOverviewChart() {
      const el = this.$refs.inlineOverviewChartRef
      // 切换来源或重新加载账户都会替换图表节点，及时释放旧画布。
      if (this.inlineOverviewChart && this.inlineOverviewChart.getDom() !== el) {
        this.inlineOverviewChart.dispose()
        this.inlineOverviewChart = null
      }
      if (!el || !this.hasInlineChartData || this.isOverviewCollapsed) return

      if (!this.inlineOverviewChart) {
        this.inlineOverviewChart = markRaw(echarts.init(el))
      }
      const mode = this.sourceFilter === 'all' ? this.allChartMode : this.followedChartMode
      this.inlineOverviewChart.setOption(this.buildOverviewChartOption(this.sourceFilter, mode), true)
      this.inlineOverviewChart.resize()
    },

    openOverviewModal(scope = 'all') {
      this.overviewModalScope = scope
      this.overviewModalSearch = ''
      this.showOverviewModal = true
      this.$nextTick(() => this.renderModalOverviewChart())
    },

    switchOverviewModalScope(scope) {
      if (this.overviewModalScope === scope) return
      this.overviewModalScope = scope
      this.$nextTick(() => this.renderModalOverviewChart())
    },

    closeOverviewModal() {
      this.showOverviewModal = false
      if (this.modalOverviewChart) {
        this.modalOverviewChart.dispose()
        this.modalOverviewChart = null
      }
    },

    renderModalOverviewChart() {
      const el = this.$refs.modalOverviewChartRef
      if (!el || !this.showOverviewModal) return
      if (!this.modalOverviewChart) {
        this.modalOverviewChart = markRaw(echarts.init(el))
      }
      const mode = this.overviewModalScope === 'all' ? 'category' : 'bar'
      this.modalOverviewChart.setOption(this.buildOverviewChartOption(this.overviewModalScope, mode), true)
      this.modalOverviewChart.resize()
    },

    openDetailFromOverviewModal(group) {
      this.closeOverviewModal()
      this.openMaterialDetail(group)
    },

    normalizeRecord(record = {}) {
      const date = String(record.Data || record.date || '').trim()
      const name = String(record.Cl || record.cl || '').trim()
      const rawNumber = String(record.Num || record.num || '0').replace(/[^\d.-]/g, '')
      const timestamp = date ? new Date(date.replace(/-/g, '/')).getTime() : 0
      return {
        date,
        cl: name,
        source: String(record.Source || record.source || '').trim(),
        category: String(record.Category || record.category || '').trim(),
        num: Number(rawNumber) || 0,
        timestamp: Number.isFinite(timestamp) ? timestamp : 0
      }
    },

    matchesSourceFilter(group, filter = this.sourceFilter) {
      if (filter === 'followed') return group.isFollowed
      if (group.isFollowed) return false
      if (filter === 'all') return true
      if (filter === 'notebook') return group.isTeyvatNotebook
      if (filter === 'bagscan') return group.isBagScan
      if (filter === 'bagscan-development') return group.bagScanCategories.includes('养成道具')
      if (filter === 'bagscan-food') return group.bagScanCategories.includes('食物')
      if (filter === 'bagscan-wood') return group.bagScanCategories.includes('木材')
      if (filter === 'bagscan-prototype') return group.bagScanCategories.includes('原胚')
      if (filter === 'bagscan-talent-book') return group.bagScanCategories.includes('天赋书')
      if (filter === 'bagscan-elemental-gem') return group.bagScanCategories.includes('元素宝石')
      if (filter === 'bagscan-material') return group.bagScanCategories.includes('材料')
      if (filter === 'bagscan-forging-ore') return group.bagScanCategories.includes('锻造矿')
      if (filter === 'bagscan-artifact-exp') return group.bagScanCategories.includes('狗粮经验')
      if (filter === 'bagscan-wishes-mora') return group.bagScanCategories.includes('抽卡资源&摩拉')
      return !group.isExternalScript
    },

    compareMaterialGroups(a, b) {
      const sourceRank = group => group.isTeyvatNotebook ? 0 : group.isBagScan ? 1 : 2
      if (sourceRank(a) !== sourceRank(b)) {
        return sourceRank(a) - sourceRank(b)
      }

      const priority = group => {
        const material = group.materialName || group.name
        if (material === '原石') return 0
        if (material === '摩拉' || material === '摩拉数值') return 1
        if (material === '小经验瓶') return 2
        if (material === '大经验瓶') return 3
        return 4
      }
      const priorityDiff = priority(a) - priority(b)
      if (priorityDiff !== 0) return priorityDiff
      return b.latest.timestamp - a.latest.timestamp
    },

    toggleToolbarCollapse() {
      this.isToolbarCollapsed = !this.isToolbarCollapsed
      try {
        localStorage.setItem('autobgi_bag_toolbar_collapsed', String(this.isToolbarCollapsed))
      } catch (e) {
        // ignore
      }
    },

    toggleLowerDocked() {
      this.isLowerDocked = !this.isLowerDocked
      try {
        localStorage.setItem('autobgi_bag_cards_lower', String(this.isLowerDocked))
      } catch (e) {
        // ignore
      }
    },

    openMaterialDetail(group) {
      this.activeDetailGroup = group
      this.showMaterialDetailModal = true
      window.addEventListener('resize', this.handleDetailChartResize)
      this.$nextTick(() => {
        this.renderDetailChart()
      })
    },

    closeMaterialDetailModal() {
      this.showMaterialDetailModal = false
      window.removeEventListener('resize', this.handleDetailChartResize)
      this.disposeDetailChart()
    },

    renderDetailChart() {
      const el = this.$refs.detailChartRef
      const group = this.activeDetailGroup
      if (!el || !group || group.records.length < 2) return

      if (!this.detailChart) {
        this.detailChart = markRaw(echarts.init(el))
      }

      const records = group.records
      const dates = records.map(r => r.date)
      const nums = records.map(r => r.num)
      const palette = this.chartPalette

      this.detailChart.setOption({
        color: [palette.line],
        tooltip: {
          trigger: 'axis',
          confine: true,
          // 默认主题保留 ECharts 原有提示框，暗夜下只覆盖视觉配色。
          ...(this.globalIsDark ? {
            backgroundColor: palette.tooltipBg,
            borderColor: palette.tooltipBorder,
            textStyle: { color: palette.tooltipText }
          } : {}),
          valueFormatter: v => formatNumber(v, group.isExternalScript)
        },
        grid: { top: 20, left: 54, right: 24, bottom: 28 },
        xAxis: {
          type: 'category',
          boundaryGap: false,
          data: dates,
          axisLabel: { color: palette.axis, fontSize: 11 },
          axisLine: { lineStyle: { color: palette.axisLine } }
        },
        yAxis: {
          type: 'value',
          axisLabel: {
            color: palette.axis,
            fontSize: 11,
            formatter: v => formatNumber(v, group.isExternalScript)
          },
          splitLine: { lineStyle: { color: palette.grid } }
        },
        series: [{
          name: group.displayName,
          type: 'line',
          smooth: true,
          symbol: 'circle',
          symbolSize: 6,
          lineStyle: { width: 2.5, color: palette.line },
          itemStyle: { color: palette.point, borderColor: palette.tooltipBg, borderWidth: 2 },
          areaStyle: {
            color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: palette.areaStart },
              { offset: 1, color: palette.areaEnd }
            ])
          },
          data: nums
        }]
      }, true)
    },

    disposeDetailChart() {
      if (this.detailChart) {
        try {
          this.detailChart.dispose()
        } catch (e) {
          console.warn(e)
        }
        this.detailChart = null
      }
    },

    handleDetailChartResize() {
      if (this.detailChart) {
        this.detailChart.resize()
      }
    },

    handleDetailDelete() {
      if (!this.activeDetailGroup) return
      const name = this.activeDetailGroup.name
      this.closeMaterialDetailModal()
      this.deleteMaterial(name)
    },

    applyBagStatisticsPreference(response) {
      const preference = response?.data || response || {}
      this.followedMaterialKeys = Array.isArray(preference.followedMaterialKeys)
        ? [...new Set(preference.followedMaterialKeys.map(String).map(item => item.trim()).filter(Boolean))]
        : []
    },

    async loadBagStatisticsPreference() {
      try {
        const response = await apiMethods.getBagStatisticsPreference()
        this.applyBagStatisticsPreference(response)
      } catch (error) {
        console.error('加载材料关注偏好失败:', error)
        this.followedMaterialKeys = []
        message.warning('材料关注偏好加载失败，请稍后重试')
      }
    },

    async toggleFollowMaterial(group) {
      if (!group || this.followedMaterialSaving) return
      const materialKey = String(group.orderKey || '').trim()
      if (!materialKey) return
      const previousKeys = [...this.followedMaterialKeys]
      const isFollowed = previousKeys.includes(materialKey)
      const nextKeys = isFollowed
        ? previousKeys.filter(key => key !== materialKey)
        : [...previousKeys, materialKey]
      this.followedMaterialKeys = nextKeys
      this.followedMaterialSaving = true
      try {
        const response = await apiMethods.saveBagStatisticsPreference({
          followedMaterialKeys: nextKeys
        })
        this.applyBagStatisticsPreference(response)
        message.success(isFollowed ? '已取消关注' : '已加入我的关注')
      } catch (error) {
        this.followedMaterialKeys = previousKeys
        console.error('保存材料关注失败:', error)
        message.error('关注设置保存失败，请稍后重试')
      } finally {
        this.followedMaterialSaving = false
      }
    },

    resetBagData() {
      this.items = []
      this.activeDetailGroup = null
      this.closeMaterialDetailModal()
      this.closeTrendModal()
      this.trendMaterialName = ''
    },

    rememberBagScanAccount() {
      try {
        if (this.selectedBagAccount === null) localStorage.removeItem(BAG_ACCOUNT_STORAGE_KEY)
        else localStorage.setItem(BAG_ACCOUNT_STORAGE_KEY, this.selectedBagAccount)
      } catch (error) {
        console.warn('无法保存背包扫描账户:', error)
      }
    },

    async loadBagScanAccounts() {
      const requestId = ++this.bagAccountRequestId
      this.bagDataRequestId++
      this.bagScanAccountsLoading = true
      this.bagScanAccountsReady = false
      this.bagScanAccountsError = ''
      this.bagDataError = ''
      this.isLoading = true
      this.resetBagData()
      try {
        const response = await apiMethods.getBagScanAccounts()
        if (this.bagPageDisposed || requestId !== this.bagAccountRequestId) return
        const seen = new Set()
        this.bagScanAccounts = (Array.isArray(response?.accounts) ? response.accounts : [])
          .filter(account => {
            if (typeof account?.account !== 'string' || seen.has(account.account)) return false
            seen.add(account.account)
            return true
          })
          .map(account => ({ account: account.account, label: String(account.label || account.account || '未命名账户（根目录）') }))
        let savedAccount = this.selectedBagAccount
        if (savedAccount === null) {
          try {
            savedAccount = localStorage.getItem(BAG_ACCOUNT_STORAGE_KEY)
          } catch (error) {
            // ignore
          }
        }
        const savedExists = savedAccount !== null && this.bagScanAccounts.some(account => account.account === savedAccount)
        const defaultAccount = this.bagScanAccounts.find(account => account.account === response?.defaultAccount) || this.bagScanAccounts[0]
        this.selectedBagAccount = savedExists ? savedAccount : defaultAccount?.account ?? null
        if (!savedExists && defaultAccount) {
          if (savedAccount !== null) message.warning(`原扫描账户已不可用，已切换到 ${defaultAccount.label}`)
          else message.info(`当前扫描账户：${defaultAccount.label}`)
        }
        this.rememberBagScanAccount()
        this.bagScanAccountsReady = true
        this.bagScanAccountsLoading = false
        await this.loadData()
      } catch (error) {
        if (this.bagPageDisposed || requestId !== this.bagAccountRequestId) return
        this.bagScanAccounts = []
        this.bagScanAccountsError = error?.message || error?.error || '扫描账户加载失败，请刷新账户重试'
        this.resetBagData()
        this.isLoading = false
      } finally {
        if (!this.bagPageDisposed && requestId === this.bagAccountRequestId) this.bagScanAccountsLoading = false
      }
    },

    async changeBagScanAccount(account) {
      if (!this.bagScanAccountsReady || !this.bagScanAccounts.some(item => item.account === account)) return
      this.selectedBagAccount = account
      this.rememberBagScanAccount()
      await this.loadData()
    },

    async loadData() {
      if (!this.bagScanAccountsReady || this.bagPageDisposed) return
      const requestId = ++this.bagDataRequestId
      const account = this.selectedBagAccount
      this.isLoading = true
      this.bagDataError = ''
      this.resetBagData()
      try {
        const response = await apiMethods.getBagStatistics(account === null ? undefined : account)
        if (this.bagPageDisposed || requestId !== this.bagDataRequestId) return
        this.items = Array.isArray(response) ? response : []
        this.$nextTick(() => this.renderInlineOverviewChart())
      } catch (error) {
        if (this.bagPageDisposed || requestId !== this.bagDataRequestId) return
        this.resetBagData()
        this.bagDataError = error?.message || error?.error || '加载背包统计失败，请重试或刷新账户'
        console.error('加载数据失败:', error)
      } finally {
        if (!this.bagPageDisposed && requestId === this.bagDataRequestId) this.isLoading = false
      }
    },

    goHome() { this.$router.push('/') },
    goMyBag() { this.$router.push('/MyBag') },
    goMoralePage() { this.$router.push('/Morale') },

    goCookingProgress() {
      const query = this.selectedBagAccount === null ? {} : { bagAccount: this.selectedBagAccount }
      this.$router.push({ path: '/CookingProgress', query })
    },

    openFollowedOverview() {
      const query = this.selectedBagAccount === null ? {} : { bagAccount: this.selectedBagAccount }
      this.$router.push({ path: '/BagStatisticsOverview', query })
    },

    async openAutoMondayModal() {
      this.showAutoMondayModal = true
      this.startAutoMondayClock()
      await this.loadAutoMondayRecords()
    },

    async openActivitySwitchNoticeModal() {
      this.showActivitySwitchNoticeModal = true
      await this.loadActivitySwitchNoticeRecords()
    },

    async loadActivitySwitchNoticeRecords() {
      try {
        this.activitySwitchNoticeLoading = true
        this.activitySwitchNoticeError = ''
        const response = await apiMethods.getActivitySwitchNoticeRecords()
        this.activitySwitchNoticeResult = response?.result || null
        this.activitySwitchNoticeFileUpdatedAt = response?.fileUpdatedAt || ''
      } catch (error) {
        console.error('读取活动切换通知识别结果失败:', error)
        this.activitySwitchNoticeError = error?.response?.data?.message || error?.message || error?.error || '无法读取识别结果，请先运行 ActivitySwitchNotice 脚本。'
        this.activitySwitchNoticeResult = null
        this.activitySwitchNoticeFileUpdatedAt = ''
      } finally {
        this.activitySwitchNoticeLoading = false
      }
    },

    activitySwitchNoticeStatusLabel(status) {
      const labels = {
        running: '运行中',
        completed: '已完成',
        failed: '失败',
        observed: '已识别',
        unknown: '未知',
        skipped: '已跳过',
        pending: '待执行',
        not_run: '未执行'
      }
      return labels[status] || '未知'
    },

    activitySwitchNoticeStatusColor(status) {
      const colors = {
        running: 'blue',
        completed: 'green',
        failed: 'red',
        observed: 'green',
        unknown: 'orange',
        skipped: 'default',
        pending: 'blue',
        not_run: 'default'
      }
      return colors[status] || 'default'
    },

    formatActivitySwitchNoticeDate(value) {
      if (!value) return '未知'
      const date = new Date(value)
      return Number.isNaN(date.getTime()) ? '时间无效' : autoMondayDateFormatter.format(date)
    },

    activitySwitchNoticeMetric(data, key) {
      const value = data?.[key]
      return value === null || value === undefined || value === '' ? '未知' : String(value)
    },

    activitySwitchNoticePair(value) {
      if (!value || value.use === null || value.use === undefined || value.total === null || value.total === undefined) {
        return '未知'
      }
      return `${value.use}/${value.total}`
    },

    formatActivitySwitchNoticeData(data) {
      if (data === null || data === undefined) return '未知'
      try {
        return JSON.stringify(data)
      } catch (error) {
        return '数据无法展示'
      }
    },

    async loadAutoMondayRecords() {
      try {
        this.autoMondayLoading = true
        this.autoMondayError = ''
        const requestedAt = Date.now()
        const response = await apiMethods.getAutoMondayRecords()
        const accounts = Array.isArray(response?.accounts) ? response.accounts : []
        this.autoMondayAccounts = accounts.map(account => ({
          ...account,
          tasks: Array.isArray(account.tasks) ? account.tasks : []
        }))
        this.autoMondayWarnings = Array.isArray(response?.warnings) ? response.warnings : []

        const selectedStillExists = this.autoMondayAccounts.some(
          account => account.fileName === this.selectedAutoMondayFileName
        )
        if (!selectedStillExists) {
          this.selectedAutoMondayFileName = this.autoMondayAccounts[0]?.fileName || ''
        }
        const receivedAt = Date.now()
        const serverTimestamp = new Date(response?.serverNow).getTime()
        const clientMidpoint = Math.round((requestedAt + receivedAt) / 2)
        this.autoMondayClockOffset = Number.isFinite(serverTimestamp) ? serverTimestamp - clientMidpoint : 0
        this.syncAutoMondayNow()
      } catch (error) {
        console.error('读取全自动周一记录失败:', error)
        this.autoMondayError = error?.message || error?.error || '无法读取记录，请检查 BetterGI 路径配置。'
        this.autoMondayAccounts = []
        this.autoMondayWarnings = []
      } finally {
        this.autoMondayLoading = false
      }
    },

    startAutoMondayClock() {
      this.stopAutoMondayClock()
      this.syncAutoMondayNow()
      this.autoMondayTimer = window.setInterval(() => {
        this.syncAutoMondayNow()
      }, 30000)
    },

    syncAutoMondayNow() {
      this.autoMondayNow = Date.now() + this.autoMondayClockOffset
    },

    stopAutoMondayClock() {
      if (this.autoMondayTimer !== null) {
        window.clearInterval(this.autoMondayTimer)
        this.autoMondayTimer = null
      }
    },

    formatAutoMondayDate(value) {
      const date = new Date(value)
      return Number.isNaN(date.getTime()) ? '时间无效' : autoMondayDateFormatter.format(date)
    },

    formatAutoMondayRelative(value) {
      const timestamp = new Date(value).getTime()
      if (!Number.isFinite(timestamp)) return '时间无效'
      const diff = timestamp - this.autoMondayNow
      const absoluteSeconds = Math.floor(Math.abs(diff) / 1000)
      if (absoluteSeconds < 60) {
        return diff <= 0 ? '刚刚就绪' : '不到 1 分钟'
      }
      const days = Math.floor(absoluteSeconds / 86400)
      const hours = Math.floor((absoluteSeconds % 86400) / 3600)
      const minutes = Math.floor((absoluteSeconds % 3600) / 60)
      const parts = []
      if (days > 0) parts.push(`${days} 天`)
      if (hours > 0 && parts.length < 2) parts.push(`${hours} 小时`)
      if (days === 0 && minutes > 0 && parts.length < 2) parts.push(`${minutes} 分钟`)
      return diff <= 0 ? `已就绪 ${parts.join(' ')}` : `还需 ${parts.join(' ')}`
    },

    openTrendModal(materialName = '') {
      const fallbackMaterial = materialName || this.selectedMaterials[0] || this.materialGroups[0]?.name || this.uniqueMaterials[0] || ''
      if (!fallbackMaterial) {
        message.info('暂无可展示的趋势数据')
        return
      }
      this.trendMaterialName = fallbackMaterial
      this.showTrendModal = true
      window.addEventListener('resize', this.handleTrendChartResize)
      this.renderTrendChart()
    },

    closeTrendModal() {
      this.showTrendModal = false
      window.removeEventListener('resize', this.handleTrendChartResize)
      if (this.trendChart) {
        this.trendChart.dispose()
        this.trendChart = null
      }
    },

    renderTrendChart() {
      this.$nextTick(() => {
        const el = this.$refs.trendChartRef
        const summary = this.selectedTrendSummary
        if (!el || !summary) return

        if (!this.trendChart) {
          this.trendChart = markRaw(echarts.init(el))
        }

        const dates = summary.records.map(item => item.date)
        const nums = summary.records.map(item => item.num)
        const palette = this.chartPalette
        this.trendChart.setOption({
          color: [palette.line],
          tooltip: {
            trigger: 'axis',
            // 提示框由图表生成，需要与全局暗夜面板使用同一组颜色。
            ...(this.globalIsDark ? {
              backgroundColor: palette.tooltipBg,
              borderColor: palette.tooltipBorder,
              textStyle: { color: palette.tooltipText }
            } : {}),
            valueFormatter: value => formatNumber(value, summary.isExternalScript)
          },
          grid: { top: 36, left: 56, right: 28, bottom: 48 },
          xAxis: {
            type: 'category',
            boundaryGap: false,
            data: dates,
            axisLabel: { color: palette.axis },
            axisLine: { lineStyle: { color: palette.axisLine } }
          },
          yAxis: {
            type: 'value',
            name: '数量',
            ...(this.globalIsDark ? { nameTextStyle: { color: palette.axis } } : {}),
            axisLabel: {
              color: palette.axis,
              formatter: value => formatNumber(value, summary.isExternalScript)
            },
            splitLine: { lineStyle: { color: palette.grid } }
          },
          series: [{
            name: formatBagScanMaterialName(this.trendMaterialName),
            type: 'line',
            smooth: true,
            symbol: 'circle',
            symbolSize: 7,
            lineStyle: { width: 2.5, color: palette.line },
            itemStyle: { color: palette.point, borderColor: palette.tooltipBg, borderWidth: 2 },
            areaStyle: {
              color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
                { offset: 0, color: palette.areaStart },
                { offset: 1, color: palette.areaEnd }
              ])
            },
            data: nums
          }]
        }, true)
      })
    },

    handleTrendChartResize() {
      if (this.trendChart) this.trendChart.resize()
    },

    // 打开弹窗先读全部角色快照，让已有结果可以立即查看。
    checkBag() {
      this.showDetailModal = true
      return this.loadOverflow()
    },

    // 关闭弹窗或离开页面时中止请求，旧响应不能覆盖再次打开后的结果。
    invalidateOverflowRequest() {
      this.overflowController?.abort()
      this.overflowController = null
      this.overflowPhase = ''
    },

    // 只接受成功的分组结果，刷新失败时继续展示原有快照。
    applyOverflowReport(report) {
      if (!Array.isArray(report?.accounts)) throw new Error('溢出详情返回格式异常，请稍后重试')
      this.overflowAccounts = report.accounts
      this.overflowLoaded = true
    },

    // 打开时按快照状态发起自动同步，按钮操作则显式要求后端刷新；每次最多有一个请求在途。
    async loadOverflow(force = false) {
      if (!this.showDetailModal || this.bagPageDisposed || this.overflowController) return
      const controller = new AbortController()
      this.overflowController = controller
      this.overflowError = ''
      try {
        if (!force) {
          this.overflowPhase = 'cache'
          const report = await apiMethods.getBagOverflow(controller.signal)
          if (controller.signal.aborted) return
          this.applyOverflowReport(report)
          // 全部可同步角色均有新鲜缓存时省去联网请求，具体同步哪些角色由后端再次判断。
          const needsSync = report.accounts.some(account => account.platform !== 'os'
            && account.roles.some(role => ['stale', 'missing', 'incomplete'].includes(role.status)))
          if (!needsSync) return
        }

        // 同步时保留当前分组和缓存时间，服务端返回各角色更新后的结果和失败原因。
        this.overflowPhase = 'sync'
        const report = await apiMethods.refreshBagOverflow(force, controller.signal)
        if (!controller.signal.aborted) this.applyOverflowReport(report)
      } catch (error) {
        if (controller.signal.aborted) return
        const action = this.overflowPhase === 'sync' ? '同步背包失败' : '读取溢出缓存失败'
        this.overflowError = `${action}：${error?.message || error?.error || '请稍后重试'}`
      } finally {
        // 旧请求结束时不得清除重新打开弹窗后创建的新请求。
        if (!controller.signal.aborted) {
          this.overflowController = null
          this.overflowPhase = ''
        }
      }
    },

    // 缓存缺失或不完整不能宣称没有超限，状态和空列表分别解释。
    overflowStatusLabel(status) {
      return { ready: '缓存可用', stale: '缓存已过期', incomplete: '缓存不完整', missing: '暂无缓存', error: '读取失败', refresh_failed: '同步失败' }[status] || '状态未知'
    },
    overflowStatusColor(status) {
      return { ready: 'green', stale: 'orange', incomplete: 'orange', error: 'red', refresh_failed: 'red' }[status] || 'default'
    },
    overflowStatusMessage(status) {
      return { stale: '显示已有缓存，数量可能已变化。', incomplete: '已有缓存未覆盖全部品类，仅展示已记录的超限材料。', missing: '尚无此角色的背包缓存。', error: '此角色背包读取失败，其他角色结果仍可查看。', refresh_failed: '此角色背包同步失败，可点击「刷新结果」重试。' }[status] || '暂时无法确认此角色的完整背包状态。'
    },
    // 同步失败时区分已有空结果与从未取得库存，避免将失败状态误报成没有超限。
    overflowEmptyText(status, cachedAt) {
      if (status === 'ready') return '没有超过 8000 的材料。'
      if (status === 'refresh_failed') return cachedAt ? '上次缓存中未发现超过 8000 的材料，当前数量待确认。' : '暂无可用的背包缓存，当前数量待确认。'
      if (status === 'stale' || status === 'incomplete') return '已有缓存中未发现超过 8000 的材料，当前完整背包情况仍需确认。'
      return '暂无可展示的超限材料数据。'
    },
    formatOverflowTime(value) {
      const timestamp = value ? new Date(value) : null
      return timestamp && !Number.isNaN(timestamp.getTime()) ? timestamp.toLocaleString('zh-CN') : '暂无有效时间'
    },

    // 黑名单仅与后端保持首尾空白规范化，不修改材料显示原文或添加角色前缀。
    blackListName(name) {
      return String(name ?? '').trim()
    },
    isBlacklisted(name) {
      return this.blackList.includes(this.blackListName(name))
    },
    async loadBlackList() {
      try {
        const response = await apiMethods.getBlackList()
        const names = response?.data?.BlackLists
        this.blackList = [...new Set((Array.isArray(names) ? names : []).map(this.blackListName).filter(Boolean))]
      } catch (error) {
        console.error('加载黑名单失败:', error)
      }
    },

    async addToBlackList(materialName) {
      materialName = this.blackListName(materialName)
      if (!materialName) return
      if (this.blackList.includes(materialName) || this.blackListSaving[materialName]) return
      // 全局黑名单仍使用材料原名；不同角色的同名行共享提交锁和标记。
      this.blackListSaving[materialName] = true
      try {
        await apiMethods.addBlackList([materialName])
        if (this.bagPageDisposed) return
        this.blackList.push(materialName)
        message.success('已添加到黑名单')
      } catch (error) {
        if (!this.bagPageDisposed) message.error('添加黑名单失败: ' + (error.message || error))
      } finally {
        delete this.blackListSaving[materialName]
      }
    },

    async removeFromBlackList(materialName) {
      materialName = this.blackListName(materialName)
      if (!materialName) return
      if (this.blackListSaving[materialName]) return
      Modal.confirm({
        wrapClassName: 'bag-journal-dialog',
        title: '确认移除',
        content: `确定要从黑名单中移除 ${materialName} 吗？`,
        okText: '确定',
        cancelText: '取消',
        onOk: async () => {
          if (this.blackListSaving[materialName]) return
          this.blackListSaving[materialName] = true
          try {
            await apiMethods.deleteBlackList(materialName)
            if (this.bagPageDisposed) return
            this.blackList = this.blackList.filter(item => item !== materialName)
            message.success('已从黑名单中移除')
          } catch (error) {
            if (!this.bagPageDisposed) message.error('移除黑名单失败: ' + (error.message || error))
          } finally {
            delete this.blackListSaving[materialName]
          }
        }
      })
    },

    openBlackListModal() { this.showBlackListModal = true },

    async deleteBag() {
      Modal.confirm({
        wrapClassName: 'bag-journal-dialog',
        title: '确认清理',
        content: '此操作会清理全部账户的统计数据。提瓦特记事本及背包扫描的每个账户各自保留最近三次记录，不限于当前选择的扫描账户。',
        okText: '确定',
        cancelText: '取消',
        okType: 'danger',
        onOk: async () => {
          try {
            const data = await api.post('/api/deleteBag')
            message.success(data.message || '操作成功')
            await this.loadData()
          } catch (error) {
            message.error('请求出错：' + (error.message || error))
          }
        }
      })
    },

    cancelSelection() {
      // 清空列表条件时恢复全部变化状态，保留用户选定的排序方式。
      this.changedOnly = false
      this.selectedMaterials = []
      this.searchKeyword = ''
      this.sourceFilter = 'all'
    },

    async deleteMaterial(materialName) {
      Modal.confirm({
        wrapClassName: 'bag-journal-dialog',
        title: '确认删除',
        content: `确定要删除材料 "${materialName}" 的所有统计记录吗？此操作无法撤销。`,
        okText: '确定删除',
        cancelText: '取消',
        okType: 'danger',
        onOk: async () => {
          try {
            await api.delete(`/api/BagStatistics/DELETE?name=${encodeURIComponent(materialName)}`)
            if (this.activeDetailGroup?.name === materialName) {
              this.closeMaterialDetailModal()
            }
            await this.loadData()
          } catch (error) {
            console.error('删除材料失败:', error)
            message.error('删除材料失败: ' + (error.message || error))
          }
        }
      })
    },

    openAddMaterialModal() {
      this.showAddMaterialModal = true
      this.newMaterialName = ''
    },

    async addMaterial() {
      const name = this.newMaterialName.trim()
      if (!name) {
        message.warning('请输入材料名称')
        return
      }
      try {
        await api.post(`/api/BagStatistics/ADD?name=${encodeURIComponent(name)}`)
        message.success('材料添加成功')
        this.showAddMaterialModal = false
        this.newMaterialName = ''
        await this.loadData()
      } catch (error) {
        console.error('添加材料失败:', error)
        message.error('添加材料失败: ' + (error.message || error))
      }
    },

    async clearAllStatistics() {
      Modal.confirm({
        wrapClassName: 'bag-journal-dialog',
        title: '危险操作',
        content: '确定要清空所有背包统计数据吗？此操作将删除所有材料的统计记录，且无法撤销。',
        okText: '确定清空',
        cancelText: '取消',
        okType: 'danger',
        onOk: async () => {
          try {
            await api.post('/api/BagStatistics/CLEAR')
            message.success('所有统计数据已清空')
            this.closeMaterialDetailModal()
            await this.loadData()
          } catch (error) {
            console.error('清空数据失败:', error)
            message.error('清空数据失败: ' + (error.message || error))
          }
        }
      })
    }
  }
}
</script>

<style src="@/assets/bag-statistics.css"></style>
<style src="@/assets/bag-journal-dialogs.css"></style>

<style scoped>
/* 统计图工具栏可换行，保持图表与操作在同一块面板内。 */
.overview-studio-head, .overview-chart-subbar {
  display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px;
}
.overview-studio-controls { display: flex; flex-wrap: wrap; align-items: center; gap: 8px }
.overview-studio-body { display: flex; flex-direction: column; gap: 12px; margin-top: 14px; padding-top: 14px }
.studio-mode-group { display: inline-flex; padding: 3px; border: 1px solid var(--mg-line); border-radius: 11px }
.studio-mode-btn, .studio-collapse-btn, .mini-pill-btn {
  border: 1px solid transparent; border-radius: 8px; font-size: 12px; cursor: pointer;
}
.studio-mode-btn { height: 28px; padding: 0 11px; background: transparent }
.studio-collapse-btn { height: 30px; padding: 0 12px }
.mini-pill-btn { padding: 3px 10px; border-radius: 99px }
.delta-switch-group, .studio-check { display: inline-flex; align-items: center; gap: 6px }
.studio-check, .chart-caption { font-size: 12px }
.studio-check, .clickable-row { cursor: pointer }

/* 汇总指标维持四列布局，窄窗口改为两列。 */
.overview-kpi-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px }
.overview-kpi-tile {
  display: flex; flex-direction: column; gap: 3px; padding: 11px 14px;
  border: 1px solid var(--mg-separator); border-radius: 14px;
}
.kpi-name, .kpi-num small { font-size: 12px }
.kpi-num { font-size: 21px; line-height: 1.2; font-variant-numeric: tabular-nums }
.kpi-date-val { font-size: 15px; overflow-wrap: anywhere }
.kpi-sub { font-size: 11.5px }
.kpi-sub em { font-style: normal; font-weight: 600 }
.overview-echart { width: 100%; height: 270px }
.overview-chart-empty { padding: 36px 16px; border-radius: 14px; text-align: center; font-size: 13px }

/* 关注明细可在面板内滚动，表头固定，数量列靠右对齐。 */
.inline-table-toggle { padding: 0; border: 0; background: transparent; font-size: 12px; cursor: pointer }
.followed-inline-table-wrap { max-height: 320px; overflow: auto; border: 1px solid var(--mg-line); border-radius: 14px }
.overview-ledger-table { border-collapse: collapse }
.overview-ledger-table th { position: sticky; top: 0; z-index: 1; text-align: left }
.overview-ledger-table :is(th,td) { padding: 9px 12px }
.overview-ledger-table .num-col { text-align: right; font-variant-numeric: tabular-nums }
.mat-name-cell { display: flex; align-items: center; gap: 6px }
.source-mini-pill { padding: 2px 8px; border-radius: 999px; font-size: 11px }

@media (max-width: 900px) {
  .overview-kpi-grid { grid-template-columns: repeat(2, minmax(0, 1fr)) }
}
@media (max-width: 640px) {
  .overview-kpi-grid { gap: 8px }
  .overview-kpi-tile { padding: 9px 10px }
  .kpi-num { font-size: 18px }
  .kpi-date-val { font-size: 14px }
  .overview-echart { height: 225px }
}
</style>

<style scoped src="@/assets/bag-journal-layout.css"></style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.bag-page.bag-journal-page, body.bag-journal-page) {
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
html[data-theme="dark"] .bag-page.bag-journal-page,
html[data-theme="dark"] body.bag-journal-page {
  --mg-bg: var(--abgi-bg); --mg-panel: var(--abgi-surface); --mg-side: var(--abgi-surface); --mg-soft: var(--abgi-surface-2);
  --mg-text: var(--abgi-text); --mg-muted: var(--abgi-text-secondary);
  --mg-line: var(--abgi-border); --mg-separator: var(--abgi-separator); --mg-field-line: var(--abgi-field-border);
  --mg-field: var(--abgi-field); --mg-brand: var(--abgi-accent); --mg-accent: var(--abgi-accent-text);
  --mg-on-accent: var(--abgi-text); --mg-tint: var(--abgi-accent-soft);
  --mg-positive: #30d158; --mg-negative: #ff6961; --mg-gold: #ff9f0a;
  --mg-glow-a: transparent; --mg-glow-b: transparent; --mg-thumb: var(--abgi-field-border);
  --mg-shadow: var(--abgi-shadow); --mg-inset: var(--abgi-glass-highlight);
}
html[data-theme="dark"] .bag-page.bag-journal-page { background: var(--abgi-bg-gradient) !important; }
html[data-theme="dark"] .bag-page.bag-journal-page::before { background: none; }
/* 页面面板共用冷蓝玻璃层，保持原有分区与操作尺寸。 */
html[data-theme="dark"] .bag-page.bag-journal-page :is(.journal-caption,.journal-sidebar,.journal-summary > div,.overview-studio,.mat-card) { background: var(--abgi-surface); border-color: var(--abgi-border); backdrop-filter: blur(20px) saturate(180%); -webkit-backdrop-filter: blur(20px) saturate(180%); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .bag-page.bag-journal-page .journal-sort { color-scheme: dark; }
/* 已选视图以系统蓝突出，按钮仍沿用原有交互。 */
html[data-theme="dark"] .bag-page.bag-journal-page .journal-content :is(.studio-mode-btn.active,.mini-pill-btn.active) { color: var(--abgi-accent-text); background: var(--abgi-accent-soft); border-color: var(--abgi-accent); }
html[data-theme="dark"] .bag-page.bag-journal-page .journal-shell .ant-btn.ant-btn-primary,
html[data-theme="dark"] .bag-page.bag-journal-page .journal-shell .ant-btn.ant-btn-primary:not(:disabled):hover { color: var(--abgi-text); background: var(--abgi-accent); border-color: var(--abgi-accent); }
</style>
