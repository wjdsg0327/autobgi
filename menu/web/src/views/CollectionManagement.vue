<template>
  <div class="collection-management" :class="{ 'has-route-selection': selectedRoutePaths.length > 0 }">
    <!-- 轻量静态樱花波点与柔光背景 -->
    <div class="bg-pattern" aria-hidden="true"></div>
    <div class="bg-glow" aria-hidden="true"></div>

    <!-- 顶部悬浮玻璃工具栏 -->
    <div class="toolbar-container glass-card">
      <div class="toolbar-left">
        <a-tooltip title="回到首页">
          <a-button
            type="text"
            class="back-home-btn"
            aria-label="回到首页"
            @click="goHome"
          >
            <template #icon><ArrowLeftOutlined /></template>
          </a-button>
        </a-tooltip>
        <div class="page-title">
          <span class="title-icon"><EnvironmentOutlined /></span>
          <span class="toolbar-title-copy">
            <span class="title-text">采集管理</span>
            <span class="title-subtitle">路线、冷却与采集记录</span>
          </span>
        </div>
      </div>
      <div class="toolbar-right">
        <label class="account-control">
          <span class="account-control-label">当前账户</span>
          <a-select 
            v-model:value="selectedAccount" 
            @change="onAccountChange" 
            class="account-select"
            placeholder="选择账户"
            :loading="accountLoading"
          >
            <template #suffixIcon>
              <UserOutlined />
            </template>
            <a-select-option v-for="account in accountList" :key="account" :value="account">
              {{ account }}
            </a-select-option>
          </a-select>
        </label>
        <a-button
          @click="refreshData"
          :loading="loading"
          type="primary"
          class="refresh-btn"
          aria-label="刷新采集数据"
        >
          <template #icon><ReloadOutlined /></template>
          <span class="refresh-label">{{ loading ? '刷新中' : '刷新数据' }}</span>
        </a-button>
      </div>
    </div>

    <!-- 主内容区 -->
    <div class="content-container">
      <!-- 四宫格统计玻璃卡片 -->
      <div v-if="activeTab === 'cd' && statisticsData" class="stats-cards">
        <button
          type="button"
          class="stat-card glass-card stat-card-total"
          :class="{ 'stat-card-active': selectedStatus === '' }"
          :aria-pressed="selectedStatus === ''"
          @click="onCardClick('')"
        >
          <span class="stat-icon"><FolderOpenOutlined /></span>
          <div class="stat-info">
            <div class="stat-label">采集路径</div>
            <div class="stat-value">{{ statisticsData.totalFiles }}</div>
            <div class="stat-desc">条路径文件</div>
          </div>
          <span v-if="selectedStatus === ''" class="stat-card-indicator"><CheckOutlined /></span>
        </button>
        <button
          type="button"
          class="stat-card glass-card stat-card-available"
          :class="{ 'stat-card-active': selectedStatus === '可采集' }"
          :aria-pressed="selectedStatus === '可采集'"
          @click="onCardClick('可采集')"
        >
          <span class="stat-icon"><CheckCircleOutlined /></span>
          <div class="stat-info">
            <div class="stat-label">可采集</div>
            <div class="stat-value">{{ statisticsData.availableCount }}</div>
            <div class="stat-desc">{{ statisticsData.totalFiles ? ((statisticsData.availableCount / statisticsData.totalFiles) * 100).toFixed(1) : '0.0' }}%</div>
          </div>
          <span v-if="selectedStatus === '可采集'" class="stat-card-indicator"><CheckOutlined /></span>
        </button>
        <button
          type="button"
          class="stat-card glass-card stat-card-cooling"
          :class="{ 'stat-card-active': selectedStatus === '冷却中' }"
          :aria-pressed="selectedStatus === '冷却中'"
          @click="onCardClick('冷却中')"
        >
          <span class="stat-icon"><ClockCircleOutlined /></span>
          <div class="stat-info">
            <div class="stat-label">冷却中</div>
            <div class="stat-value">{{ statisticsData.coolingCount }}</div>
            <div class="stat-desc">{{ statisticsData.totalFiles ? ((statisticsData.coolingCount / statisticsData.totalFiles) * 100).toFixed(1) : '0.0' }}%</div>
          </div>
          <span v-if="selectedStatus === '冷却中'" class="stat-card-indicator"><CheckOutlined /></span>
        </button>
        <button
          type="button"
          class="stat-card glass-card stat-card-material"
          :class="{ 'stat-card-active': selectedStatus === 'material' }"
          :aria-pressed="selectedStatus === 'material'"
          @click="onCardClick('material')"
        >
          <span class="stat-icon"><AppstoreOutlined /></span>
          <div class="stat-info">
            <div class="stat-label">材料种类</div>
            <div class="stat-value">{{ statisticsData.materialTypes }}</div>
            <div class="stat-desc">种材料</div>
          </div>
          <span v-if="selectedStatus === 'material'" class="stat-card-indicator"><CheckOutlined /></span>
        </button>
      </div>

      <!-- 标签页切换玻璃主面板 -->
      <a-card class="tabs-container glass-card">
        <a-tabs v-model:activeKey="activeTab" size="large" @change="onTabChange">
          <!-- 拾取记录标签页 -->
          <a-tab-pane key="pickup">
            <template #tab>
              <span class="tab-title">
                <CalendarOutlined class="tab-icon" />
                <span>拾取记录</span>
              </span>
            </template>
            
            <div class="tab-toolbar">
              <a-button @click="refreshPickupData" :loading="pickupLoading" type="primary">
                <template #icon><ReloadOutlined /></template>
                {{ pickupLoading ? '刷新中...' : '刷新数据' }}
              </a-button>
            </div>

            <div v-if="pickupData.length === 0" class="empty-state">
              <div class="empty-icon">📅</div>
              <div class="empty-text">暂无拾取记录</div>
            </div>

            <a-timeline v-if="pickupData.length > 0" mode="left" class="pickup-timeline">
              <a-timeline-item  
                v-for="(record, index) in pickupData" 
                :key="index"
                :color="index === 0 ? 'green' : 'blue'"
              >
                <template #dot>
                  <span class="timeline-dot">{{ index === 0 ? '🌟' : '📅' }}</span>
                </template>
                
                <div class="pickup-record">
                  <div class="pickup-header">
                    <span class="pickup-date">
                      <span class="date-icon">📆</span>
                      {{ record.Date }}
                    </span>
                    <a-tag :color="index === 0 ? 'green' : 'blue'">
                      {{ index === 0 ? '最近' : formatDateDiff(record.Date) }}
                    </a-tag>
                  </div>
                  
                  <a-divider style="margin: 12px 0" />
                  
                  <div class="pickup-stats">
                    <div class="stat-item">
                      <span class="stat-label">采集种类：</span>
                      <span class="stat-value">{{ Object.keys(flattenItems(record.Item)).length }} 种</span>
                    </div>
                    <div class="stat-item">
                      <span class="stat-label">总采集量：</span>
                      <span class="stat-value">{{ calculateDailyTotal(record.Item) }} 个</span>
                    </div>
                  </div>
                  
                  <div class="pickup-items">
                    <div class="pickup-category" v-for="([category, items]) in getSortedCategoryEntries(record.Item)" :key="category">
                      <span class="category-label">{{ category }}：</span>
                      <div v-for="([itemName, count]) in sortedEntries(items)" :key="itemName" class="pickup-tag-wrap">
                        <a-tag
                          :color="getItemTagColor(itemName)"
                          class="pickup-item-tag"
                        >
                          <span class="item-name">{{ itemName }}</span>
                          <span class="item-count">× {{ count }}</span>
                        </a-tag>
                      </div>
                    </div>
                  </div>
                </div>
              </a-timeline-item>
            </a-timeline>
          </a-tab-pane>

          <!-- CD记录标签页 -->
          <a-tab-pane key="cd">
            <template #tab>
              <span class="tab-title">
                <ClockCircleOutlined class="tab-icon" />
                <span>CD记录</span>
              </span>
            </template>
            
            <div class="tree-container">
              <!-- CD记录多维统计图面板（时长、路线、拾取、效率） -->
              <section
                v-if="rawTreeData && treeData.length > 0"
                class="cd-chart-panel"
                :class="{ 'panel-collapsed': !cdChartPanelOpen }"
              >
                <div class="cd-chart-head-bar">
                  <button
                    type="button"
                    class="panel-toggle cd-chart-toggle"
                    :aria-expanded="cdChartPanelOpen"
                    aria-controls="cd-chart-content"
                    @click="cdChartPanelOpen = !cdChartPanelOpen"
                  >
                    <span class="panel-toggle-copy">
                      <span class="cd-chart-title">
                        <BarChartOutlined />
                        <span>多维统计图（时长 · 路线 · 拾取 · 效率）</span>
                      </span>
                      <span class="cd-chart-kpis">
                        <span class="kpi-pill pill-route">🛣️ 路线 {{ cdChartOverview.routeCount }} 条</span>
                        <span class="kpi-pill pill-time">⏱️ 预计时长 {{ formatDurationSec(cdChartOverview.totalDurationSec) }}</span>
                        <span class="kpi-pill pill-pickup">🎒 场均拾取 {{ cdChartOverview.totalAvgPickup }} 个</span>
                        <span class="kpi-pill pill-eff">⚡ 综合效率 {{ cdChartOverview.avgEfficiencyText }}</span>
                      </span>
                    </span>
                    <span class="panel-toggle-side">
                      <DownOutlined class="panel-toggle-icon" />
                    </span>
                  </button>
                </div>

                <div v-show="cdChartPanelOpen" id="cd-chart-content" class="panel-content cd-chart-body">
                  <div class="cd-chart-toolbar">
                    <span class="cd-chart-hint">
                      {{ cdChartMode === 'folder' ? '按顶级文件夹汇总路线数、单轮耗时、场均拾取与平均效率（点击图例可单独筛选指标）' : '展示当前筛选结果中效率最高的前 12 条路线对比' }}
                    </span>
                    <div class="cd-chart-mode-tabs" role="tablist" aria-label="统计图维度切换">
                      <button
                        type="button"
                        class="mode-tab-btn"
                        :class="{ active: cdChartMode === 'folder' }"
                        @click="switchCdChartMode('folder')"
                      >
                        📂 分类汇总对比
                      </button>
                      <button
                        type="button"
                        class="mode-tab-btn"
                        :class="{ active: cdChartMode === 'route' }"
                        @click="switchCdChartMode('route')"
                      >
                        🏆 单路线效率榜
                      </button>
                    </div>
                  </div>

                  <div
                    ref="cdChartRef"
                    class="cd-echarts-box"
                    role="img"
                    aria-label="CD记录时长、路线、拾取与效率统计图"
                  ></div>
                </div>
              </section>

              <div class="tree-actions">
                <section class="cooking-route-panel" :class="{ 'panel-collapsed': !cookingPanelOpen }">
                  <button
                    type="button"
                    class="panel-toggle cooking-route-header"
                    :aria-expanded="cookingPanelOpen"
                    aria-controls="cooking-route-content"
                    @click="cookingPanelOpen = !cookingPanelOpen"
                  >
                    <span class="panel-toggle-copy">
                      <span class="cooking-route-title">
                        <FireOutlined />
                        <span>按料理添加采集路线</span>
                      </span>
                      <span class="cooking-route-subtitle">选择料理和制作份数，自动添加可采集食材路线</span>
                    </span>
                    <span class="panel-toggle-side">
                      <a-tag v-if="cookingRecipeDataUpdated" color="blue">
                        数据 {{ cookingRecipeDataUpdated }}
                      </a-tag>
                      <DownOutlined class="panel-toggle-icon" />
                    </span>
                  </button>
                  <div v-show="cookingPanelOpen" id="cooking-route-content" class="panel-content">
                    <div class="cooking-route-controls">
                      <a-select
                        v-model:value="selectedCookingRecipeName"
                        class="cooking-recipe-select"
                        placeholder="搜索并选择料理"
                        show-search
                        allow-clear
                        :loading="cookingRecipeLoading"
                        :options="cookingRecipeOptions"
                        :filter-option="filterCookingRecipeOption"
                        @change="onCookingRecipeChange"
                      />
                      <a-input-number
                        v-model:value="cookingServings"
                        :min="1"
                        :max="999"
                        addon-before="份数"
                        class="cooking-servings-input"
                      />
                      <a-button
                        type="primary"
                        :disabled="!selectedCookingRecipe"
                        :loading="cookingRouteLoading"
                        @click="addSelectedCookingRoutes"
                      >
                        自动添加路线
                      </a-button>
                    </div>
                    <div v-if="selectedCookingRecipe" class="cooking-ingredient-preview">
                      <span class="cooking-preview-label">所需材料：</span>
                      <a-tag
                        v-for="ingredient in selectedCookingRecipe.ingredients"
                        :key="ingredient.name"
                        :color="getItemTagColor(ingredient.name)"
                      >
                        {{ ingredient.name }} ×{{ ingredient.amount * cookingServings }}
                      </a-tag>
                      <a-tag v-if="selectedCookingRecipe.type === '特殊料理'" color="purple">
                        {{ selectedCookingRecipe.character }}特殊料理
                      </a-tag>
                    </div>
                    <div v-if="cookingRouteResult" class="cooking-route-result">
                      <div class="cooking-result-summary">
                        <a-tag color="green">新增 {{ cookingRouteResult.addedCount || 0 }}</a-tag>
                        <a-tag color="blue">已存在 {{ cookingRouteResult.existingCount || 0 }}</a-tag>
                        <a-tag color="default">无需路线 {{ cookingRouteResult.skippedCount || 0 }}</a-tag>
                        <a-tag :color="cookingRouteResult.failedCount ? 'red' : 'green'">
                          失败 {{ cookingRouteResult.failedCount || 0 }}
                        </a-tag>
                      </div>
                      <div class="cooking-result-items">
                        <a-tag
                          v-for="ingredient in cookingRouteResult.ingredients || []"
                          :key="ingredient.name"
                          :color="getCookingRouteStatusColor(ingredient.status)"
                          :title="ingredient.message || ingredient.skipReason || ''"
                        >
                          {{ ingredient.name }} ×{{ ingredient.requiredAmount }} ·
                          {{ getCookingRouteStatusLabel(ingredient.status) }}
                        </a-tag>
                      </div>
                    </div>
                  </div>
                </section>

                <section
                  v-if="rawTreeData && rawTreeData.path"
                  class="material-filter-panel"
                  :class="{ 'panel-collapsed': !materialPanelOpen }"
                >
                  <button
                    type="button"
                    class="panel-toggle material-filter-header"
                    :aria-expanded="materialPanelOpen"
                    aria-controls="material-filter-content"
                    @click="materialPanelOpen = !materialPanelOpen"
                  >
                    <span class="panel-section-heading">
                      <SearchOutlined />
                      <span>材料冲突筛选</span>
                    </span>
                    <span class="panel-toggle-side">
                      <a-tag v-if="hasActiveMaterialFilter" color="green">已应用</a-tag>
                      <DownOutlined class="panel-toggle-icon" />
                    </span>
                  </button>
                  <div v-show="materialPanelOpen" id="material-filter-content" class="panel-content">
                    <div class="material-filter-controls">
                      <a-input-search
                        v-model:value="materialQuery"
                        class="material-search"
                        placeholder="输入材料名，例如：夏槲果"
                        :loading="materialRouteLoading"
                        allow-clear
                        enter-button="筛选"
                        @search="searchMaterialRoutes"
                        @change="onMaterialQueryChange"
                      />
                      <a-switch
                        v-model:checked="materialLatestOnly"
                        checked-children="最近"
                        un-checked-children="历史"
                        @change="searchMaterialRoutes"
                      />
                      <a-switch
                        v-model:checked="materialExactMatch"
                        checked-children="精确"
                        un-checked-children="模糊"
                        @change="searchMaterialRoutes"
                      />
                      <a-button
                        :disabled="!hasActiveMaterialFilter"
                        @click="clearMaterialFilter"
                      >
                        清空
                      </a-button>
                      <a-button
                        type="primary"
                        :disabled="!hasActiveMaterialFilter || materialRoutes.length === 0"
                        :loading="aiAnalysisLoading"
                        @click="runMaterialAiAnalysis"
                      >
                        AI分析
                      </a-button>
                    </div>
                    <div v-if="hasActiveMaterialFilter" class="material-filter-summary">
                      <a-tag color="green">冲突路线 {{ materialRouteAnalysis?.total || 0 }} 条</a-tag>
                      <a-tag v-if="materialRouteAnalysis?.summary?.latestRouteCount" color="blue">
                        最近命中 {{ materialRouteAnalysis.summary.latestRouteCount }} 条
                      </a-tag>
                      <a-tag v-if="materialRouteAnalysis?.summary?.conflictCount > 1" color="volcano">
                        冲突文件夹 {{ materialRouteAnalysis.summary.conflictCount }} 个
                      </a-tag>
                      <span v-if="materialRoutes.length === 0" class="material-empty-hint">没有找到跨文件夹冲突路线</span>
                    </div>
                    <div v-if="materialRoutes.length > 0" class="material-route-chips">
                      <a-tag
                        v-for="route in materialRoutes.slice(0, 12)"
                        :key="route.path || route.routeName"
                        :color="route.latestMatched ? 'green' : 'blue'"
                        class="material-route-chip"
                      >
                        {{ route.folderName ? `${route.folderName}/` : '' }}{{ route.routeName }} ×{{ route.matchedCount }}
                      </a-tag>
                      <span v-if="materialRoutes.length > 12" class="material-more">等 {{ materialRoutes.length }} 条</span>
                    </div>
                  </div>
                </section>

                <section
                  v-if="rawTreeData && rawTreeData.path"
                  class="efficiency-package-panel"
                  :class="{ 'panel-collapsed': !efficiencyPanelOpen }"
                >
                  <button
                    type="button"
                    class="panel-toggle efficiency-package-header"
                    :aria-expanded="efficiencyPanelOpen"
                    aria-controls="efficiency-package-content"
                    @click="efficiencyPanelOpen = !efficiencyPanelOpen"
                  >
                    <span class="efficiency-package-heading">
                      <FilterOutlined class="efficiency-package-icon" />
                      <span class="efficiency-package-title">效率筛选与路线包</span>
                    </span>
                    <span class="efficiency-package-summary">
                      <a-tag color="green">匹配路线 {{ visibleRoutePaths.length }} 条</a-tag>
                      <a-tag color="cyan">保留文件夹 {{ matchedFolderCount }} 个</a-tag>
                      <a-tag v-if="hasActiveEfficiencyFilter" color="gold">
                        {{ efficiencyFilterText }}
                      </a-tag>
                      <DownOutlined class="panel-toggle-icon" />
                    </span>
                  </button>

                  <div v-show="efficiencyPanelOpen" id="efficiency-package-content" class="panel-content efficiency-package-content">
                    <div class="efficiency-package-controls">
                      <div class="efficiency-filter-workspace">
                        <div class="efficiency-range-controls">
                          <label class="efficiency-field">
                            <span class="efficiency-field-label">最低效率</span>
                            <a-input-number
                              v-model:value="efficiencyMinInput"
                              :min="0"
                              :precision="2"
                              :step="0.1"
                              placeholder="不限"
                              @pressEnter="applyEfficiencyFilter"
                            />
                          </label>
                          <span class="efficiency-range-divider">至</span>
                          <label class="efficiency-field">
                            <span class="efficiency-field-label">最高效率</span>
                            <a-input-number
                              v-model:value="efficiencyMaxInput"
                              :min="0"
                              :precision="2"
                              :step="0.1"
                              placeholder="不限"
                              @pressEnter="applyEfficiencyFilter"
                            />
                          </label>
                          <span class="efficiency-unit">个/分钟</span>
                          <a-button type="primary" @click="applyEfficiencyFilter">
                            <template #icon><FilterOutlined /></template>
                            筛选
                          </a-button>
                          <a-button :disabled="!hasActiveEfficiencyFilter && efficiencyMinInput == null && efficiencyMaxInput == null" @click="clearEfficiencyFilter">
                            清空
                          </a-button>
                        </div>
                      </div>

                      <div class="route-package-actions">
                        <a-tree-select
                          v-model:value="exportScopePath"
                          class="export-scope-select"
                          :tree-data="exportFolderOptions"
                          :dropdown-style="{ maxHeight: '420px', overflow: 'auto' }"
                          tree-default-expand-all
                          show-search
                          tree-node-filter-prop="searchText"
                          placeholder="选择导出范围"
                        />
                        <a-button
                          type="primary"
                          class="export-package-btn"
                          :loading="exportLoading"
                          :disabled="visibleRoutePaths.length === 0"
                          @click="exportFilteredRoutes"
                        >
                          <template #icon><DownloadOutlined /></template>
                          导出压缩包
                        </a-button>
                        <a-button class="import-package-btn" @click="openRoutePackageImport">
                          <template #icon><UploadOutlined /></template>
                          导入压缩包
                        </a-button>
                      </div>
                    </div>
                  </div>
                </section>
              </div>

              <div class="route-list-header">
                <div class="route-list-title">
                  <BranchesOutlined />
                  <span>路线列表</span>
                </div>
                <div class="route-list-tools">
                  <span class="route-list-meta">当前显示 {{ visibleRoutePaths.length }} 条路线</span>
                  <a-select v-model:value="efficiencySortOrder" class="route-sort-select" size="small" aria-label="效率排序">
                    <a-select-option value="none">默认顺序</a-select-option>
                    <a-select-option value="asc">效率升序</a-select-option>
                    <a-select-option value="desc">效率降序</a-select-option>
                  </a-select>
                  <a-button
                    size="small"
                    :disabled="visibleToggleRoutePaths.length === 0 || routeOperationLoading"
                    @click="selectAllVisibleRoutes"
                  >
                    全选当前结果
                  </a-button>
                </div>
              </div>

              <!-- 仅在路线已选中时显示上下文操作 -->
              <Transition name="selection-bar">
                <div v-if="selectedRoutePaths.length > 0" class="route-selection-bar" role="region" aria-label="已选路线操作">
                  <div class="route-selection-count">
                    <CheckCircleOutlined />
                    <span>已选 <strong>{{ selectedRoutePaths.length }}</strong> 条路线</span>
                  </div>
                  <div class="route-selection-actions">
                    <a-button size="small" :disabled="routeOperationLoading" @click="clearSelectedRoutes">
                      清空选择
                    </a-button>
                    <a-button size="small" type="primary" :loading="routeToggleLoading" :disabled="selectedActiveRoutePaths.length === 0 || routeDeleteLoading || routeResetLoading || deleteNodeLoading" @click="confirmToggleRoutes(true)">
                      禁用（{{ selectedActiveRoutePaths.length }}）
                    </a-button>
                    <a-button size="small" :loading="routeToggleLoading" :disabled="selectedDisabledRoutePaths.length === 0 || routeDeleteLoading || routeResetLoading || deleteNodeLoading" @click="confirmToggleRoutes(false)">
                      恢复（{{ selectedDisabledRoutePaths.length }}）
                    </a-button>
                    <a-button size="small" :loading="routeResetLoading" :disabled="routeOperationLoading || loading || !selectedAccount" @click="resetRouteCooldowns(selectedRoutePaths)">
                      重置所选 CD
                    </a-button>
                    <a-button danger size="small" :loading="routeDeleteLoading" :disabled="routeToggleLoading || routeResetLoading || deleteNodeLoading" @click="confirmDeleteRoutes">
                      <template #icon><DeleteOutlined /></template>
                      删除（{{ selectedRoutePaths.length }}）
                    </a-button>
                  </div>
                </div>
              </Transition>

              <a-tree
                v-if="treeData.length > 0"
                :tree-data="treeData"
                :show-line="{ showLeafIcon: false }"
                :show-icon="true"
                :default-expand-all="false"
                :selectable="false"
                class="collection-tree"
              >
                <template #title="{ title, dataRef, ...nodeData }">
                  <div class="tree-node-wrapper" :class="[`node-type-${nodeData.is_dir ? 'folder' : 'file'}`, { 'node-material-hit': isMaterialRouteHit(nodeData, dataRef), 'node-route-disabled': isDisabledRouteNode(nodeData, dataRef) }]">
                    <div class="node-main">
                      <div class="node-header">
                        <span
                          v-if="nodeData.is_dir"
                          class="node-title folder-material-query-title"
                          title="点击查询背包材料数量"
                          @click.stop="queryFolderMaterial(dataRef || nodeData)"
                        >
                          {{ title }}
                        </span>
                        <span v-else-if="isToggleRouteNode(dataRef || nodeData)" class="route-title-with-check">
                          <a-checkbox
                            :checked="isRouteSelected(dataRef || nodeData)"
                            :disabled="routeOperationLoading"
                            @click.stop
                            @change="event => onRouteSelectionChange(dataRef || nodeData, event)"
                          />
                          <span class="node-title">{{ title }}</span>
                        </span>
                        <span v-else class="node-title">{{ title }}</span>
                        
                        <!-- 文件夹节点 -->
                        <template v-if="nodeData.is_dir">
                          <div class="node-actions">
                            <span class="children-count-badge">
                              📊 {{ (nodeData.nodeStats || (dataRef && dataRef.nodeStats) || {available: 0, total: 0}).available }}/{{ (nodeData.nodeStats || (dataRef && dataRef.nodeStats) || {available: 0, total: 0}).total }}
                            </span>
                            <span class="folder-duration-badge">
                              ⏱ 总耗时 {{ formatDurationSec(getNodeTimingStats(nodeData, dataRef).totalAverageDurationSec) }}
                            </span>
                            <span class="folder-remaining-duration-badge">
                              ⏳ 剩余耗时 {{ formatDurationSec(getNodeTimingStats(nodeData, dataRef).remainingDurationSec) }}
                            </span>
                            <span class="folder-run-duration-badge">
                              ▶ 已运行 {{ formatDurationSec(getNodeTimingStats(nodeData, dataRef).runDurationSec) }}
                            </span>
                            <a-button
                              type="primary"
                              size="small"
                              class="folder-create-btn"
                              @click.stop="openCreateFolderModal(dataRef || nodeData)"
                            >
                              新建文件夹
                            </a-button>
                            <a-button
                              v-if="!isRootCollectionFolder(dataRef || nodeData)"
                              size="small"
                              class="folder-rename-btn"
                              :disabled="routeOperationLoading"
                              @click.stop="openRenameFolderModal(dataRef || nodeData)"
                            >
                              重命名
                            </a-button>
                            <a-button
                              type="primary"
                              size="small"
                              class="folder-script-btn"
                              @click.stop="openCreateScriptModal(dataRef || nodeData)"
                            >
                              新增路线
                            </a-button>
                            <a-button
                              v-if="getFolderToggleStats(dataRef || nodeData).activeCount > 0"
                              size="small"
                              class="folder-toggle-btn"
                              :disabled="routeOperationLoading"
                              @click.stop="confirmToggleFolder(dataRef || nodeData, true)"
                            >
                              禁用全部（{{ getFolderToggleStats(dataRef || nodeData).activeCount }}）
                            </a-button>
                            <a-button
                              v-if="getFolderToggleStats(dataRef || nodeData).disabledCount > 0"
                              size="small"
                              class="folder-toggle-btn"
                              :disabled="routeOperationLoading"
                              @click.stop="confirmToggleFolder(dataRef || nodeData, false)"
                            >
                              恢复全部（{{ getFolderToggleStats(dataRef || nodeData).disabledCount }}）
                            </a-button>
                            <a-button
                              v-if="getFolderToggleStats(dataRef || nodeData).paths.length > 0"
                              size="small"
                              class="folder-toggle-btn"
                              :loading="routeResetLoading"
                              :disabled="routeOperationLoading || loading || !selectedAccount"
                              title="重置当前账户在此文件夹及全部子文件夹中的路线 CD"
                              @click.stop="resetRouteCooldowns(getFolderToggleStats(dataRef || nodeData).paths)"
                            >
                              重置全部 CD
                            </a-button>
                            <a-button
                              danger
                              size="small"
                              class="folder-delete-btn"
                              :disabled="routeOperationLoading"
                              @click.stop="confirmDeleteNode(dataRef || nodeData)"
                            >
                              删除
                            </a-button>
                          </div>
                        </template>
                        
                        <!-- 文件节点：显示冷却倒计时 -->
                        <template v-else-if="nodeData.record && nodeData.record.FileName">
                          <div class="file-node-badges">
                            <span v-if="getMaterialRouteHit(nodeData, dataRef)" class="material-hit-badge">
                              🎯 {{ formatMaterialHit(getMaterialRouteHit(nodeData, dataRef)) }}
                            </span>
                            <span class="avg-duration-badge">
                              ⏱ 平均耗时 {{ formatDurationSec(getNodeTimingStats(nodeData, dataRef).averageDurationSec) }}
                            </span>
                            <span v-if="nodeData.countdown !== undefined && !isDisabledRouteNode(nodeData, dataRef)" class="countdown-badge" :class="getCountdownClass(nodeData.countdown)">
                              {{ formatCountdown(nodeData.countdown) }}
                            </span>
                          </div>
                        </template>
                      </div>
                      
                      <!-- 文件节点：显示record信息 -->
                      <div v-if="!nodeData.is_dir" class="file-info-row">
                        <div class="file-info-left">
                          <div v-if="nodeData.record?.CdTime" class="cd-time-info">
                            <span class="cd-time-label">⏰ CD时间：</span>
                            <span class="cd-time-value">
                              {{ nodeData.record.CdTime }}
                            </span>
                          </div>
                          <div v-if="nodeData.record?.History && Array.isArray(nodeData.record.History) && nodeData.record.History.length > 0" class="latest-collect">
                            <span class="latest-label">📌 最近采集（{{ nodeData.record.History.length }}次记录）：</span>
                            <a-tag
                              :title="`平均耗时 ${formatDurationSec(calculateAvgTime(nodeData.record.History))}，总采集量 ${calculateTotalItems(nodeData.record.History)} 个`"
                              color="geekblue"
                              size="small"
                              class="efficiency-tag"
                            >
                              ⚡ 效率 {{ formatEfficiency(nodeData.record.History) }}
                            </a-tag>
                            <a-tag 
                              v-for="(count, itemName) in flattenItems(nodeData.record.History[0].Item)" 
                              :key="itemName"
                              :color="getItemTagColor(itemName)"
                              size="small"
                              class="item-mini-tag"
                            >
                              {{ itemName }} ×{{ count }}
                            </a-tag>
                          </div>
                          <div v-else class="latest-collect">
                            <span class="latest-label">📌 采集历史：</span>
                            <span class="no-history-hint">暂无历史记录</span>
                          </div>
                        </div>
                        <div class="file-info-right">
                          <a-tag 
                            v-if="nodeData.record?.Status && !isDisabledRouteNode(nodeData, dataRef)"
                            :color="getStatusColor(nodeData.record.Status)" 
                            class="status-tag"
                          >
                            <span v-if="nodeData.record.Status === '可采集'">✅</span>
                            <span v-else-if="nodeData.record.Status === '冷却中'">⏳</span>
                            <span v-else>❓</span>
                            {{ nodeData.record.Status }}
                          </a-tag>
                          <a-tag v-if="isDisabledRouteNode(nodeData, dataRef)" color="red" class="status-tag">
                            ⛔ 已禁用
                          </a-tag>
                          <a-button
                            v-if="isToggleRouteNode(dataRef || nodeData)"
                            size="small"
                            :loading="routeResetLoading"
                            :disabled="routeOperationLoading || loading || !selectedAccount"
                            @click.stop="resetRouteCooldowns([(dataRef || nodeData).path])"
                          >
                            重置 CD
                          </a-button>
                          <a-button
                            danger
                            size="small"
                            class="file-delete-btn"
                            :disabled="routeOperationLoading"
                            @click.stop="confirmDeleteNode(dataRef || nodeData)"
                          >
                            删除
                          </a-button>
                          <a-button 
                            v-if="nodeData.record?.History && nodeData.record.History.length > 0"
                            type="primary"
                            size="small"
                            @click="showHistory(nodeData.record)"
                            class="history-btn"
                          >
                            📊 查看完整历史
                          </a-button>
                        </div>
                      </div>
                    </div>
                  </div>
                </template>
                
                <template #icon="{ ...nodeData }">
                  <span class="tree-node-icon" :class="`icon-${nodeData.is_dir ? 'folder' : 'file'}`">
                    <template v-if="nodeData.is_dir">📁</template>
                    <template v-else-if="!nodeData.is_dir && isDisabledRouteNode(nodeData)">
                      <span class="file-icon-disabled">⛔</span>
                    </template>
                    <template v-else-if="!nodeData.is_dir && nodeData.record && nodeData.record.FileName">
                      <span 
                        v-if="nodeData.record.Status === '可采集'" 
                        class="file-icon-available"
                      >✅</span>
                      <span 
                        v-else-if="nodeData.record.Status === '冷却中'" 
                        class="file-icon-cd"
                      >⏳</span>
                      <span v-else>❓</span>
                    </template>
                    <template v-else>📄</template>
                  </span>
                </template>
              </a-tree>
              
              <!-- 空状态 -->
              <div v-else class="empty-state">
                <div class="empty-icon">{{ hasActiveRouteFilter ? '🔎' : '📭' }}</div>
                <div class="empty-text">{{ hasActiveRouteFilter ? '没有符合条件的路线' : '暂无采集数据' }}</div>
                <div class="empty-hint">
                  {{ hasActiveRouteFilter ? '请调整筛选条件后重试' : '请选择账户后刷新数据' }}
                </div>
              </div>
            </div>
          </a-tab-pane>

          <!-- 黑名单管理标签页 -->
          <a-tab-pane key="blacklist">
            <template #tab>
              <span class="tab-title">
                <StopOutlined class="tab-icon" />
                <span>黑名单管理</span>
              </span>
            </template>

            <div class="blacklist-management">
              <a-alert
                class="blacklist-warning"
                type="warning"
                show-icon
                message="采集脚本运行时可能回写内存黑名单，修改可能在后续被覆盖。"
              />
              <div class="blacklist-toolbar">
                <div class="blacklist-filters">
                  <a-select
                    v-model:value="blacklistAccount"
                    class="blacklist-account-select"
                    :options="blacklistAccountOptions"
                    :loading="blacklistLoading && blacklistAccountOptions.length === 0"
                    show-search
                    option-filter-prop="label"
                    placeholder="选择黑名单账户"
                    aria-label="选择黑名单账户"
                    @change="onBlacklistAccountChange"
                  />
                  <a-input-search
                    v-model:value="blacklistKeyword"
                    class="blacklist-search"
                    placeholder="搜索黑名单条目"
                    allow-clear
                  />
                </div>
                <div class="blacklist-actions">
                  <a-tag color="red">{{ blacklistItems.length }} 项</a-tag>
                  <a-tooltip title="刷新黑名单">
                    <a-button
                      class="blacklist-icon-button"
                      :loading="blacklistLoading"
                      aria-label="刷新黑名单"
                      @click="refreshBlacklistData(true)"
                    >
                      <template #icon><ReloadOutlined /></template>
                    </a-button>
                  </a-tooltip>
                  <a-button
                    type="primary"
                    :disabled="!blacklistAccount || !blacklistVersion || blacklistLoading"
                    @click="openCreateBlacklistItem"
                  >
                    <template #icon><PlusOutlined /></template>
                    新增条目
                  </a-button>
                </div>
              </div>

              <a-empty v-if="!blacklistAccount" description="暂无黑名单账户" class="blacklist-empty" />
              <a-table
                v-else
                class="blacklist-table"
                :columns="blacklistColumns"
                :data-source="filteredBlacklistRows"
                :loading="blacklistLoading"
                :pagination="blacklistPagination"
                row-key="name"
                size="middle"
              >
                <template #bodyCell="{ column, record }">
                  <template v-if="column.key === 'name'">
                    <div class="blacklist-name-cell">
                      <StopOutlined class="blacklist-name-icon" />
                      <span class="blacklist-name" :title="record.name">{{ record.name }}</span>
                    </div>
                  </template>
                  <template v-else-if="column.key === 'actions'">
                    <a-space :size="4">
                      <a-tooltip title="编辑">
                        <a-button
                          type="text"
                          size="small"
                          aria-label="编辑黑名单条目"
                          @click="openEditBlacklistItem(record.name)"
                        >
                          <template #icon><EditOutlined /></template>
                        </a-button>
                      </a-tooltip>
                      <a-tooltip title="删除">
                        <a-button
                          type="text"
                          danger
                          size="small"
                          :loading="blacklistDeletingItem === record.name"
                          aria-label="删除黑名单条目"
                          @click="confirmDeleteBlacklistItem(record.name)"
                        >
                          <template #icon><DeleteOutlined /></template>
                        </a-button>
                      </a-tooltip>
                    </a-space>
                  </template>
                </template>
                <template #emptyText>
                  <a-empty :description="blacklistKeyword.trim() ? '没有匹配的黑名单条目' : '暂无黑名单条目'" />
                </template>
              </a-table>
            </div>
          </a-tab-pane>
        </a-tabs>
      </a-card>
    </div>

    <!-- 黑名单编辑弹窗 -->
    <a-modal
      v-model:open="blacklistModalVisible"
      :title="blacklistModalTitle"
      :confirm-loading="blacklistSubmitLoading"
      :ok-button-props="{ disabled: !blacklistFormItem.trim() }"
      :cancel-button-props="{ disabled: blacklistSubmitLoading }"
      :closable="!blacklistSubmitLoading"
      :keyboard="!blacklistSubmitLoading"
      :mask-closable="!blacklistSubmitLoading"
      ok-text="保存"
      cancel-text="取消"
      wrap-class-name="collection-glass-modal"
      @ok="submitBlacklistItem"
      @cancel="closeBlacklistModal"
    >
      <a-form layout="vertical">
        <a-form-item label="账户">
          <a-input :value="blacklistFormAccount" disabled />
        </a-form-item>
        <a-form-item label="黑名单条目">
          <a-input
            v-model:value="blacklistFormItem"
            :maxlength="200"
            show-count
            autofocus
            placeholder="输入物品名称"
            @pressEnter="submitBlacklistItem"
          />
        </a-form-item>
      </a-form>
    </a-modal>

    <!-- 历史记录弹窗 -->
    <a-modal 
      v-model:open="historyVisible" 
      :width="900"
      :footer="null"
      wrap-class-name="collection-glass-modal history-modal"
    >
      <template #title>
        <div class="modal-title">
          <span class="title-icon">📊</span>
          <span class="title-text">采集历史记录</span>
        </div>
      </template>
      
      <div v-if="currentHistory" class="history-content">
        <div class="file-info-header">
          <div class="file-info-item">
            <span class="info-label">文件名：</span>
            <span class="info-value">{{ currentHistory.FileName }}</span>
          </div>
          <div class="file-info-item">
            <span class="info-label">状态：</span>
            <a-tag :color="getStatusColor(currentHistory.Status)">{{ currentHistory.Status }}</a-tag>
          </div>
          <div class="file-info-item">
            <span class="info-label">CD时间：</span>
            <span class="info-value">{{ currentHistory.CdTime }}</span>
          </div>
        </div>
        
        <a-divider style="margin: 16px 0" />
        
        <div class="stats-summary">
          <div class="stat-card">
            <div class="stat-label">历史记录</div>
            <div class="stat-value">{{ currentHistory.History && Array.isArray(currentHistory.History) ? currentHistory.History.length : 0 }} 次</div>
          </div>
          <div class="stat-card">
            <div class="stat-label">平均耗时</div>
            <div class="stat-value">{{ formatDurationSec(calculateAvgTime(currentHistory.History)) }}</div>
          </div>
          <div class="stat-card">
            <div class="stat-label">总采集量</div>
            <div class="stat-value">{{ calculateTotalItems(currentHistory.History) }} 个</div>
          </div>
        </div>
        
        <a-divider style="margin: 16px 0">详细记录</a-divider>
        
        <div v-if="currentHistory.History && Array.isArray(currentHistory.History) && currentHistory.History.length > 0" class="history-list">
          <div 
            v-for="(record, index) in currentHistory.History" 
            :key="index" 
            class="history-item"
          >
            <div class="history-item-header">
              <span class="history-index">第 {{ index + 1 }} 次</span>
              <span class="history-duration">
                <span class="duration-icon">⏱️</span>
                {{ formatDurationSec(record.DurationSec) }}
              </span>
            </div>
            <div class="history-item-body">
              <div class="items-label">采集物品：</div>
              <div class="items-tags">
                <div v-for="([category, items]) in getSortedCategoryEntries(record.Item)" :key="category" class="history-category-row">
                  <span class="category-label">{{ category }}：</span>
                  <template v-for="([itemName, count]) in sortedEntries(items)" :key="itemName">
                    <a-tag :color="getItemTagColor(itemName)" class="item-tag">
                      <span class="item-name">{{ itemName }}</span>
                      <span class="item-count">× {{ count }}</span>
                    </a-tag>
                  </template>
                </div>
              </div>
            </div>
          </div>
        </div>
        <div v-else class="empty-state">
          <div class="empty-icon">📋</div>
          <div class="empty-text">暂无采集历史记录</div>
        </div>
      </div>
    </a-modal>

    <!-- 材料 AI 分析弹窗 -->
    <a-modal
      v-model:open="aiAnalysisVisible"
      title="材料路线 AI 分析"
      :footer="null"
      :width="860"
      wrap-class-name="collection-glass-modal material-ai-modal"
    >
      <div class="material-ai-content">
        <div class="material-ai-header">
          <a-tag color="green">{{ materialQuery.trim() || '未选择材料' }}</a-tag>
          <a-tag color="blue">冲突 {{ materialRoutes.length }} 条路线</a-tag>
          <a-tag v-if="aiAnalysisLoading" color="processing">分析中</a-tag>
        </div>
        <div class="material-ai-answer">
          <a-spin v-if="aiAnalysisLoading && !aiAnalysisText" />
          <pre v-else>{{ aiAnalysisText || '暂无分析结果' }}</pre>
        </div>
      </div>
    </a-modal>

    <!-- 新建文件夹弹窗 -->
    <a-modal
      v-model:open="createFolderVisible"
      title="新建文件夹"
      :confirm-loading="createFolderLoading"
      :ok-button-props="{ disabled: !createFolderName.trim() }"
      wrap-class-name="collection-glass-modal"
      @ok="submitCreateFolder"
      @cancel="closeCreateFolderModal"
    >
      <div class="create-folder-content">
        <div class="create-folder-target">
          <span class="create-folder-label">父级目录：</span>
          <span class="create-folder-value">{{ createFolderParentLabel || '-' }}</span>
        </div>
        <a-input
          v-model:value="createFolderName"
          placeholder="请输入文件夹名称"
          :maxlength="50"
          @pressEnter="submitCreateFolder"
        />
      </div>
    </a-modal>

    <!-- 修改文件夹弹窗，保留原目录路径并只允许修改当前文件夹名称。 -->
    <a-modal
      v-model:open="renameFolderVisible"
      title="修改文件夹"
      :confirm-loading="renameFolderLoading"
      :ok-button-props="{ disabled: !renameFolderName.trim() }"
      wrap-class-name="collection-glass-modal"
      @ok="submitRenameFolder"
      @cancel="closeRenameFolderModal"
    >
      <div class="create-folder-content">
        <div class="create-folder-target">
          <span class="create-folder-label">当前路径：</span>
          <span class="create-folder-value">{{ renameFolderTargetPath || '-' }}</span>
        </div>
        <a-input
          v-model:value="renameFolderName"
          placeholder="请输入文件夹名称"
          :maxlength="50"
          @pressEnter="submitRenameFolder"
        />
      </div>
    </a-modal>

    <!-- 新增路线弹窗 -->
    <a-modal
      v-model:open="createScriptVisible"
      title="新增路线"
      :width="createScriptModalWidth"
      :confirm-loading="createScriptLoading"
      :ok-button-props="{ disabled: createScriptCatalogLoading || createScriptSelection.length === 0 }"
      wrap-class-name="collection-glass-modal"
      @ok="submitCreateScript"
      @cancel="closeCreateScriptModal"
    >
      <div class="create-folder-content">
        <a-spin :spinning="createScriptCatalogLoading">
          <a-input
            v-model:value="createScriptKeyword"
            placeholder="🔍 输入关键字（如材料名、地名）快速搜索路径文件"
            allow-clear
            class="create-script-search-input"
          />
          <div v-if="createScriptKeyword.trim()" class="create-script-search-results">
            <template v-if="createScriptSearchResults.list.length > 0">
              <div
                v-for="item in createScriptSearchResults.list"
                :key="item.text"
                class="create-script-search-item"
                :class="{ 'is-selected': item.text === selectedScriptPathText }"
                @click="pickScriptSearchResult(item)"
              >
                {{ item.text }}
              </div>
              <div v-if="createScriptSearchResults.truncated" class="create-script-search-more">
                结果太多，只显示前 {{ createScriptSearchResults.list.length }} 条，请输入更精确的关键字
              </div>
            </template>
            <div v-else class="create-script-search-empty">没有匹配的路径文件</div>
          </div>
          <a-cascader
            v-model:value="createScriptSelection"
            :options="createScriptOptions"
            placeholder="或逐级选择路线"
            style="width: 100%;"
            popup-class-name="create-script-cascader-popup"
            :dropdown-menu-column-style="cascaderColumnStyle"
          />
          <p class="create-script-search-tip">💡 搜索支持多个关键字（空格分隔），点击结果即可选中；也可以在下方逐级浏览选择</p>
        </a-spin>
      </div>
    </a-modal>

    <!-- 导入路线压缩包弹窗 -->
    <a-modal
      v-model:open="routePackageImportVisible"
      title="导入路线压缩包"
      :confirm-loading="routePackageImportLoading"
      :ok-button-props="{ disabled: !routePackageImportTargetPath || !routePackageImportFile }"
      :cancel-button-props="{ disabled: routePackageImportLoading }"
      :closable="!routePackageImportLoading"
      :keyboard="!routePackageImportLoading"
      :mask-closable="!routePackageImportLoading"
      ok-text="导入"
      cancel-text="取消"
      wrap-class-name="collection-glass-modal"
      @ok="submitRoutePackageImport"
      @cancel="closeRoutePackageImport"
    >
      <div class="route-package-import-content">
        <a-alert
          type="warning"
          show-icon
          message="路线目录由所有账户共享，导入后将对所有账户生效。"
        />

        <label class="route-package-import-field">
          <span class="route-package-import-label">
            <FolderOpenOutlined />
            目标文件夹
          </span>
          <a-tree-select
            v-model:value="routePackageImportTargetPath"
            :tree-data="importFolderOptions"
            :dropdown-style="{ maxHeight: '420px', overflow: 'auto' }"
            tree-default-expand-all
            show-search
            tree-node-filter-prop="searchText"
            placeholder="请选择导入目录"
          />
        </label>

        <div class="route-package-import-field">
          <span class="route-package-import-label">
            <UploadOutlined />
            路线压缩包
          </span>
          <div class="route-package-file-picker">
            <a-upload
              :show-upload-list="false"
              :before-upload="beforeRoutePackageUpload"
              :disabled="routePackageImportLoading"
              accept=".zip,application/zip"
            >
              <a-button>
                <template #icon><UploadOutlined /></template>
                选择 ZIP
              </a-button>
            </a-upload>
            <div v-if="routePackageImportFile" class="selected-package-file">
              <span class="selected-package-name" :title="routePackageImportFile.name">
                {{ routePackageImportFile.name }}
              </span>
              <a-button
                type="text"
                danger
                size="small"
                title="移除文件"
                :disabled="routePackageImportLoading"
                @click="clearRoutePackageImportFile"
              >
                <template #icon><CloseOutlined /></template>
              </a-button>
            </div>
          </div>
        </div>
      </div>
    </a-modal>
  </div>
</template>

<script setup>
import { ref, onMounted, computed, onUnmounted, watch, nextTick } from 'vue'
import { useRouter } from 'vue-router'
import { useTheme } from '@/composables/useTheme'
import { message, Modal } from 'ant-design-vue'
import { BarChart, LineChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { init, use } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import {
  AppstoreOutlined,
  ArrowLeftOutlined,
  BarChartOutlined,
  BranchesOutlined,
  CalendarOutlined,
  CheckCircleOutlined,
  CheckOutlined,
  CloseOutlined,
  ClockCircleOutlined,
  DeleteOutlined,
  DownloadOutlined,
  DownOutlined,
  EditOutlined,
  EnvironmentOutlined,
  FilterOutlined,
  FireOutlined,
  FolderOpenOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
  StopOutlined,
  UploadOutlined,
  UserOutlined
} from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'
import { attachCollectionTimingStats, calculateAverageDurationSec, formatDurationSec } from '@/utils/collectionTiming.mjs'
import {
  getItemTagColor,
  flattenItems,
  calculateDailyTotal,
  sortedItems,
  groupItemsByCategory,
  sortedEntries,
  getSortedCategoryEntries,
  calculateTotalItems
} from './collectionManagement/collectionMaterialHelpers'
import dayjs from 'dayjs'
import '@fontsource/outfit/500.css'
import '@fontsource/outfit/600.css'
import '@fontsource/outfit/700.css'

use([BarChart, LineChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])

// 图表和页面使用同一主题状态，默认主题沿用原有粉色图表配置。
const { isDark } = useTheme()

const loading = ref(false)
const accountLoading = ref(false)
const selectedStatus = ref('')
const selectedAccount = ref('')
const accountList = ref([])
const rawTreeData = ref(null)
const historyVisible = ref(false)
const currentHistory = ref(null)
const createFolderVisible = ref(false)
const createFolderLoading = ref(false)
const createFolderName = ref('')
const createFolderParentPath = ref('')
const createFolderParentLabel = ref('')
// 保存当前修改文件夹弹窗的目标路径、原名称和输入名称。
const renameFolderVisible = ref(false)
const renameFolderLoading = ref(false)
const renameFolderTargetPath = ref('')
const renameFolderOriginalName = ref('')
const renameFolderName = ref('')
const createScriptVisible = ref(false)
const createScriptLoading = ref(false)
const createScriptCatalogLoading = ref(false)
const createScriptParentPath = ref('')
const createScriptParentLabel = ref('')
const createScriptSelection = ref([])
const createScriptOptions = ref([])
const deleteNodeLoading = ref(false)
const pickupLoading = ref(false)
const pickupData = ref([])
const activeTab = ref('cd')
const cdChartPanelOpen = ref(true)
const cdChartMode = ref('folder')
const cdChartRef = ref(null)
let cdChartInstance = null
let cdChartResizeObserver = null
const cookingPanelOpen = ref(false)
const materialPanelOpen = ref(false)
const efficiencyPanelOpen = ref(true)
const blacklistLoading = ref(false)
const blacklistAccount = ref('')
const blacklistAccounts = ref([])
const blacklistItems = ref([])
const blacklistVersion = ref('')
const blacklistKeyword = ref('')
const blacklistModalVisible = ref(false)
const blacklistSubmitLoading = ref(false)
const blacklistDeletingItem = ref('')
const blacklistEditingItem = ref('')
const blacklistFormItem = ref('')
const blacklistFormAccount = ref('')
const blacklistFormVersion = ref('')
const currentTime = ref(dayjs())
const materialQuery = ref('')
const materialLatestOnly = ref(true)
const materialExactMatch = ref(false)
const materialRouteLoading = ref(false)
const materialRouteAnalysis = ref(null)
const efficiencyMinInput = ref(null)
const efficiencyMaxInput = ref(null)
const appliedEfficiencyMin = ref(null)
const appliedEfficiencyMax = ref(null)
const efficiencySortOrder = ref('none')
const selectedRoutePaths = ref([])
const routeToggleLoading = ref(false)
const routeDeleteLoading = ref(false)
const routeResetLoading = ref(false)
// 汇总路线、删除和文件夹改名操作状态，避免多个文件操作同时修改目录树。
const routeOperationLoading = computed(() => routeToggleLoading.value || routeDeleteLoading.value || routeResetLoading.value || deleteNodeLoading.value || renameFolderLoading.value)
let collectionRefreshSequence = 0
let materialRouteRequestSequence = 0
const exportScopePath = ref('')
const exportLoading = ref(false)
const routePackageImportVisible = ref(false)
const routePackageImportLoading = ref(false)
const routePackageImportTargetPath = ref('')
const routePackageImportFile = ref(null)
const aiAnalysisVisible = ref(false)
const aiAnalysisLoading = ref(false)
const aiAnalysisText = ref('')
const cookingRecipeLoading = ref(false)
const cookingRouteLoading = ref(false)
const cookingRecipes = ref([])
const cookingRecipeDataUpdated = ref('')
const selectedCookingRecipeName = ref()
const cookingServings = ref(1)
const cookingRouteResult = ref(null)
let backpackMaterialRequestSequence = 0
let blacklistRequestSequence = 0
const backpackMaterialMessageKey = 'collection-folder-backpack-material'
const viewportWidth = ref(typeof window !== 'undefined' ? window.innerWidth : 1024)
const onResize = () => {
  viewportWidth.value = window.innerWidth
  cdChartInstance?.resize()
}
const createScriptModalWidth = computed(() => {
  const w = viewportWidth.value
  if (w <= 480) return '96vw'
  if (w <= 768) return '94vw'
  return 900
})
const cascaderColumnStyle = computed(() => {
  const w = viewportWidth.value
  if (w <= 480) return { minWidth: '140px', maxWidth: '45vw' }
  if (w <= 768) return { minWidth: '180px', maxWidth: '42vw' }
  return { minWidth: '260px' }
})

const createScriptKeyword = ref('')

const createScriptFlatPaths = computed(() => {
  const result = []
  const walk = (options, prefixValues, prefixLabels) => {
    for (const option of options || []) {
      const values = [...prefixValues, option.value]
      const labels = [...prefixLabels, String(option.label || '')]
      if (option.children && option.children.length > 0) {
        walk(option.children, values, labels)
      } else {
        result.push({
          values,
          text: labels.join(' / '),
          lowerText: labels.join('/').toLowerCase()
        })
      }
    }
  }
  walk(createScriptOptions.value, [], [])
  return result
})

const createScriptSearchResults = computed(() => {
  const kw = createScriptKeyword.value.trim().toLowerCase()
  if (!kw) return { list: [], truncated: false }

  const keywords = kw.split(/\s+/).filter(Boolean)
  const matched = []
  const LIMIT = 50
  let truncated = false

  for (const item of createScriptFlatPaths.value) {
    if (keywords.every(k => item.lowerText.includes(k))) {
      if (matched.length >= LIMIT) {
        truncated = true
        break
      }
      matched.push(item)
    }
  }

  matched.sort((a, b) => a.lowerText.indexOf(keywords[0]) - b.lowerText.indexOf(keywords[0]))
  return { list: matched, truncated }
})

const selectedScriptPathText = computed(() => {
  if (!createScriptSelection.value || createScriptSelection.value.length === 0) return ''
  return createScriptSelection.value.join(' / ')
})

const pickScriptSearchResult = (item) => {
  createScriptSelection.value = [...item.values]
}

const formatCountdown = (countdown) => {
  if (countdown <= 0) return '已可采集'
  
  const days = Math.floor(countdown / (24 * 60 * 60))
  const hours = Math.floor((countdown % (24 * 60 * 60)) / (60 * 60))
  const minutes = Math.floor((countdown % (60 * 60)) / 60)
  const seconds = countdown % 60
  
  if (days > 0) return `${days}天${hours}小时`
  if (hours > 0) return `${hours}小时${minutes}分钟`
  if (minutes > 0) return `${minutes}分${seconds}秒`
  return `${seconds}秒`
}

const formatDateDiff = (dateStr) => {
  try {
    const date = dayjs(dateStr)
    const today = dayjs()
    const diff = today.diff(date, 'day')

    if (diff === 0) return '今天'
    if (diff === 1) return '昨天'
    if (diff === 2) return '前天'
    return `${diff} 天前`
  } catch (e) {
    return dateStr || ''
  }
}

const getCountdownClass = (countdown) => {
  if (countdown <= 0) return 'countdown-available'
  if (countdown < 60 * 60) return 'countdown-soon'
  if (countdown < 24 * 60 * 60) return 'countdown-today'
  return 'countdown-long'
}

const router = useRouter()

const goHome = () => {
  router.push('/')
}

const calculateAvgTime = calculateAverageDurationSec

const emptyTimingStats = Object.freeze({
  averageDurationSec: 0,
  remainingDurationSec: 0,
  totalAverageDurationSec: 0,
  runDurationSec: 0
})

const getNodeTimingStats = (...nodes) => {
  for (const node of nodes) {
    if (node?.timingStats) return node.timingStats
    if (node?.dataRef?.timingStats) return node.dataRef.timingStats
  }
  return emptyTimingStats
}

const materialRoutes = computed(() => materialRouteAnalysis.value?.routes || [])

const materialRouteMap = computed(() => {
  const map = new Map()
  materialRoutes.value.forEach(route => {
    if (route.path) map.set(route.path, route)
    if (route.routeName) map.set(route.routeName, route)
  })
  return map
})

const hasActiveMaterialFilter = computed(() => Boolean(materialQuery.value.trim() && materialRouteAnalysis.value))

const hasActiveEfficiencyFilter = computed(() => (
  appliedEfficiencyMin.value != null || appliedEfficiencyMax.value != null
))

const hasActiveRouteFilter = computed(() => (
  Boolean(selectedStatus.value) || hasActiveMaterialFilter.value || hasActiveEfficiencyFilter.value
))

const blacklistColumns = [
  { title: '黑名单条目', dataIndex: 'name', key: 'name' },
  { title: '操作', key: 'actions', width: 112, align: 'right' }
]

const blacklistPagination = {
  pageSize: 20,
  hideOnSinglePage: true,
  showSizeChanger: false
}

const blacklistAccountOptions = computed(() => {
  const accounts = new Set([
    ...accountList.value,
    ...blacklistAccounts.value,
    selectedAccount.value,
    blacklistAccount.value
  ].filter(Boolean))
  return Array.from(accounts)
    .sort((left, right) => left.localeCompare(right, 'zh-CN'))
    .map(account => ({ label: account, value: account }))
})

const filteredBlacklistRows = computed(() => {
  const keyword = blacklistKeyword.value.trim().toLowerCase()
  return blacklistItems.value
    .filter(item => !keyword || item.toLowerCase().includes(keyword))
    .map(item => ({ name: item }))
})

const blacklistModalTitle = computed(() => {
  const action = blacklistEditingItem.value ? '编辑' : '新增'
  return `${action}黑名单条目`
})

const efficiencyFilterText = computed(() => {
  const min = appliedEfficiencyMin.value
  const max = appliedEfficiencyMax.value
  if (min != null && max != null) return `${min} 至 ${max} 个/分钟`
  if (min != null) return `不少于 ${min} 个/分钟`
  if (max != null) return `不高于 ${max} 个/分钟`
  return '未限制效率'
})

const cookingRecipeOptions = computed(() => cookingRecipes.value.map(recipe => ({
  value: recipe.name,
  label: recipe.type === '特殊料理'
    ? `${recipe.name}（${recipe.character || '角色'}特殊料理）`
    : recipe.name
})))

const selectedCookingRecipe = computed(() => (
  cookingRecipes.value.find(recipe => recipe.name === selectedCookingRecipeName.value) || null
))

const filterCookingRecipeOption = (input, option) => {
  return String(option?.label || '').toLowerCase().includes(String(input || '').trim().toLowerCase())
}

const queryFolderMaterial = async (node) => {
  const folderName = String(node?.name || node?.title || '').trim()
  if (!folderName) return

  const requestSequence = ++backpackMaterialRequestSequence
  message.loading({
    key: backpackMaterialMessageKey,
    content: `正在查询「${folderName}」的背包数量...`,
    duration: 0
  })

  try {
    const result = await apiMethods.getBackpackMaterial(folderName)
    if (requestSequence !== backpackMaterialRequestSequence) return

    message.info({
      key: backpackMaterialMessageKey,
      content: `${result.materialName}：背包中有 ${result.count} 个`,
      duration: 4
    })
  } catch (error) {
    if (requestSequence !== backpackMaterialRequestSequence) return

    const content = error?.message || `查询「${folderName}」的背包数量失败`
    const showMessage = error?.code === 'material_not_found' || error?.code === 'material_ambiguous'
      ? message.warning
      : message.error
    showMessage({
      key: backpackMaterialMessageKey,
      content,
      duration: 4
    })
  }
}

const onCookingRecipeChange = () => {
  cookingRouteResult.value = null
}

const getCookingRouteStatusLabel = (status) => {
  const labels = {
    added: '已新增',
    exists: '已存在',
    skipped: '无需路线',
    failed: '添加失败'
  }
  return labels[status] || '未处理'
}

const getCookingRouteStatusColor = (status) => {
  const colors = {
    added: 'green',
    exists: 'blue',
    skipped: 'default',
    failed: 'red'
  }
  return colors[status] || 'default'
}

const getMaterialRouteHit = (...nodes) => {
  for (const node of nodes) {
    const target = node?.dataRef || node
    if (!target || target.is_dir) continue
    const byPath = target.path ? materialRouteMap.value.get(target.path) : null
    if (byPath) return byPath
    const byName = target.record?.FileName ? materialRouteMap.value.get(target.record.FileName) : null
    if (byName) return byName
  }
  return null
}

const isMaterialRouteHit = (...nodes) => Boolean(getMaterialRouteHit(...nodes))

const formatMaterialHit = (route) => {
  if (!route) return ''
  const itemText = Object.entries(route.matchedItems || {})
    .map(([name, count]) => `${name}×${count}`)
    .slice(0, 2)
    .join('、')
  return itemText || `命中 ${route.matchedCount || 0}`
}

const calculateRouteEfficiency = (history) => {
  if (!history || !Array.isArray(history) || history.length === 0) return null
  const totalItems = calculateTotalItems(history)
  const totalDurationSec = history.reduce((sum, record) => sum + (Number(record?.DurationSec) || 0), 0)
  if (!totalItems || totalDurationSec <= 0) return null

  return (totalItems / totalDurationSec) * 60
}

const formatEfficiency = (history) => {
  const perMin = calculateRouteEfficiency(history)
  if (perMin == null) return '—'

  const digits = perMin >= 100 ? 0 : perMin >= 10 ? 1 : 2
  return `${perMin.toFixed(digits)} 个/分钟`
}

const fetchAccountList = async () => {
  accountLoading.value = true
  try {
    const response = await apiMethods.getAllUserFiles()
    accountList.value = response || []
    
    if (accountList.value.length > 0 && !selectedAccount.value) {
      selectedAccount.value = accountList.value[0]
    }
  } catch (error) {
    message.error('获取账户列表失败: ' + error.message)
  } finally {
    accountLoading.value = false
  }
}

const fetchCookingRecipes = async () => {
  cookingRecipeLoading.value = true
  try {
    const response = await apiMethods.getCookingRecipes()
    cookingRecipes.value = Array.isArray(response?.recipes) ? response.recipes : []
    cookingRecipeDataUpdated.value = response?.dataUpdated || ''
  } catch (error) {
    cookingRecipes.value = []
    message.error('获取料理列表失败: ' + (error?.message || '未知错误'))
  } finally {
    cookingRecipeLoading.value = false
  }
}

const addSelectedCookingRoutes = async () => {
  if (cookingRouteLoading.value) return
  if (!selectedCookingRecipe.value) {
    message.warning('请先选择料理')
    return
  }

  const servings = Number(cookingServings.value)
  if (!Number.isInteger(servings) || servings < 1 || servings > 999) {
    message.warning('料理份数必须在1到999之间')
    return
  }

  cookingRouteLoading.value = true
  cookingRouteResult.value = null
  try {
    const response = await apiMethods.addCookingRoutes({
      recipeName: selectedCookingRecipe.value.name,
      servings
    })
    cookingRouteResult.value = response

    const added = response?.addedCount || 0
    const existing = response?.existingCount || 0
    const failed = response?.failedCount || 0
    if (failed > 0) {
      message.warning(`料理路线处理完成：新增 ${added} 种，已存在 ${existing} 种，失败 ${failed} 种`)
    } else {
      message.success(`料理路线处理完成：新增 ${added} 种，已存在 ${existing} 种`)
    }
    await refreshData(false)
  } catch (error) {
    message.error('添加料理路线失败: ' + (error?.message || '未知错误'))
  } finally {
    cookingRouteLoading.value = false
  }
}

const statisticsData = computed(() => {
  if (!rawTreeData.value) return null

  let totalFiles = 0
  let availableCount = 0
  let coolingCount = 0
  const materialSet = new Set()

  const countFiles = (node) => {
    if (!node) return

    if (!node.is_dir && node.name) {
      totalFiles++

      if (node.record && node.record.FileName && !node.disabled) {
        if (node.record.Status === '可采集') {
          availableCount++
        } else if (node.record.Status === '冷却中') {
          coolingCount++
        }

        if (node.record.History && Array.isArray(node.record.History)) {
          node.record.History.forEach(history => {
            if (history.Item && typeof history.Item === 'object') {
              Object.keys(history.Item).forEach(itemName => {
                if (itemName && itemName.trim()) {
                  materialSet.add(itemName.trim())
                }
              })
            }
          })
        }
      }
    }

    if (node.children && Array.isArray(node.children)) {
      node.children.forEach(child => countFiles(child))
    }
  }

  countFiles(rawTreeData.value)

  return {
    totalFiles,
    availableCount,
    coolingCount,
    materialTypes: materialSet.size
  }
})

const convertToTreeData = (node, parentKey = '0') => {
  if (!node) return []
  
  if (node.name === 'pathing' && node.children && Array.isArray(node.children)) {
    const children = []
    node.children.forEach((child, index) => {
      const childNodes = convertToTreeData(child, `0-${index}`)
      children.push(...childNodes)
    })
    return children
  }
  
  const key = node.path || `${parentKey}-${node.name}`
  
  const treeNode = {
    title: node.name,
    key: key,
    ...node,
    dataRef: { 
      ...node
    }
  }
  
  if (!node.is_dir && node.record && node.record.FileName) {
    if (node.record.CdTime) {
      const cdTime = dayjs(node.record.CdTime)
      const now = currentTime.value
      const countdown = cdTime.diff(now, 'second')
      treeNode.dataRef.countdown = countdown > 0 ? countdown : 0
    }
  }
  
  if (node.children && Array.isArray(node.children) && node.children.length > 0) {
    const children = []
    node.children.forEach((child, index) => {
      const childNodes = convertToTreeData(child, `${key}-${index}`)
      children.push(...childNodes)
    })
    if (children.length > 0) {
      treeNode.children = children
    }
  }
  
  return [treeNode]
}

const refreshBlacklistData = async (showSuccessMessage = false) => {
  if (!blacklistAccount.value && selectedAccount.value) blacklistAccount.value = selectedAccount.value

  const accountName = blacklistAccount.value
  const requestSequence = ++blacklistRequestSequence
  blacklistLoading.value = true
  try {
    const response = await apiMethods.getCollectionBlacklists(accountName)
    if (requestSequence !== blacklistRequestSequence) return
    if (accountName && blacklistAccount.value !== accountName) return
    blacklistAccounts.value = Array.isArray(response?.accounts) ? response.accounts : []
    blacklistAccount.value = response?.name || accountName || ''
    blacklistItems.value = Array.isArray(response?.items) ? response.items : []
    blacklistVersion.value = response?.version || ''
    if (showSuccessMessage) message.success('黑名单已刷新')
  } catch (error) {
    if (requestSequence !== blacklistRequestSequence) return
    if (accountName && blacklistAccount.value !== accountName) return
    blacklistItems.value = []
    blacklistVersion.value = ''
    message.error('获取黑名单失败: ' + (error?.message || '未知错误'))
  } finally {
    if (requestSequence === blacklistRequestSequence) blacklistLoading.value = false
  }
}

const onTabChange = (tabKey) => {
  if (tabKey === 'blacklist') {
    if (!blacklistAccount.value) blacklistAccount.value = selectedAccount.value
    refreshBlacklistData(false)
    return
  }
  if (tabKey === 'cd' && cdChartPanelOpen.value) {
    nextTick(() => renderCdChart())
  }
}

const onBlacklistAccountChange = () => {
  blacklistRequestSequence++
  blacklistItems.value = []
  blacklistVersion.value = ''
  blacklistKeyword.value = ''
  refreshBlacklistData(false)
}

const openCreateBlacklistItem = () => {
  if (!blacklistAccount.value || !blacklistVersion.value) {
    message.warning('请先选择黑名单账户')
    return
  }
  blacklistEditingItem.value = ''
  blacklistFormItem.value = ''
  blacklistFormAccount.value = blacklistAccount.value
  blacklistFormVersion.value = blacklistVersion.value
  blacklistModalVisible.value = true
}

const openEditBlacklistItem = (item) => {
  blacklistEditingItem.value = item
  blacklistFormItem.value = item
  blacklistFormAccount.value = blacklistAccount.value
  blacklistFormVersion.value = blacklistVersion.value
  blacklistModalVisible.value = true
}

const resetBlacklistModal = () => {
  blacklistEditingItem.value = ''
  blacklistFormItem.value = ''
  blacklistFormAccount.value = ''
  blacklistFormVersion.value = ''
}

const closeBlacklistModal = () => {
  if (blacklistSubmitLoading.value) return
  blacklistModalVisible.value = false
  resetBlacklistModal()
}

const submitBlacklistItem = async () => {
  if (blacklistSubmitLoading.value) return

  const accountName = blacklistFormAccount.value
  const expectedVersion = blacklistFormVersion.value
  const editingItem = blacklistEditingItem.value
  const item = blacklistFormItem.value.trim()
  if (!accountName || !expectedVersion) {
    message.warning('请刷新黑名单后重试')
    return
  }
  if (!item) {
    message.warning('请输入黑名单条目')
    return
  }
  if (editingItem === item) {
    closeBlacklistModal()
    return
  }

  blacklistSubmitLoading.value = true
  try {
    if (editingItem) {
      await apiMethods.updateCollectionBlacklistItem({
        name: accountName,
        oldItem: editingItem,
        newItem: item,
        version: expectedVersion
      })
      message.success('黑名单条目已修改')
    } else {
      await apiMethods.createCollectionBlacklistItem({ name: accountName, item, version: expectedVersion })
      message.success('黑名单条目已新增')
    }
    blacklistModalVisible.value = false
    resetBlacklistModal()
    if (blacklistAccount.value === accountName) await refreshBlacklistData(false)
  } catch (error) {
    if (error?.code === 'blacklist_version_conflict') {
      if (blacklistAccount.value === accountName) {
        await refreshBlacklistData(false)
        blacklistFormVersion.value = blacklistVersion.value
      }
      message.warning(error?.message || '黑名单已更新，请重试')
    } else {
      message.error((editingItem ? '修改' : '新增') + '黑名单失败: ' + (error?.message || '未知错误'))
    }
  } finally {
    blacklistSubmitLoading.value = false
  }
}

const deleteBlacklistItem = async (accountName, item, expectedVersion) => {
  blacklistDeletingItem.value = item
  try {
    await apiMethods.deleteCollectionBlacklistItem({ name: accountName, item, version: expectedVersion })
    message.success('黑名单条目已删除')
    if (blacklistAccount.value === accountName) await refreshBlacklistData(false)
  } catch (error) {
    if (error?.code === 'blacklist_version_conflict') {
      if (blacklistAccount.value === accountName) await refreshBlacklistData(false)
      message.warning(error?.message || '黑名单已更新，请重试')
      return
    }
    message.error('删除黑名单失败: ' + (error?.message || '未知错误'))
    throw error
  } finally {
    blacklistDeletingItem.value = ''
  }
}

const confirmDeleteBlacklistItem = (item) => {
  const accountName = blacklistAccount.value
  const expectedVersion = blacklistVersion.value
  Modal.confirm({
    title: '确认删除黑名单条目',
    content: `条目「${item}」删除后无法恢复，是否继续？`,
    okText: '确认删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: () => deleteBlacklistItem(accountName, item, expectedVersion)
  })
}

const normalizeEfficiencyInput = (value) => {
  if (value == null || value === '') return null
  const parsed = Number(value)
  if (!Number.isFinite(parsed) || parsed < 0) return null
  return Math.round(parsed * 100) / 100
}

const resetExportScope = () => {
  exportScopePath.value = rawTreeData.value?.path || ''
}

const applyEfficiencyFilter = () => {
  const min = normalizeEfficiencyInput(efficiencyMinInput.value)
  const max = normalizeEfficiencyInput(efficiencyMaxInput.value)

  if (min != null && max != null && min > max) {
    message.warning('最低效率不能大于最高效率')
    return
  }

  appliedEfficiencyMin.value = min
  appliedEfficiencyMax.value = max
  efficiencyMinInput.value = min
  efficiencyMaxInput.value = max
  resetExportScope()

  if (min == null && max == null) {
    message.success('已取消效率筛选')
    return
  }
  message.success(`已应用效率筛选：${efficiencyFilterText.value}`)
}

const clearEfficiencyFilter = () => {
  efficiencyMinInput.value = null
  efficiencyMaxInput.value = null
  appliedEfficiencyMin.value = null
  appliedEfficiencyMax.value = null
  resetExportScope()
}

const treeData = computed(() => {
  if (!rawTreeData.value) return []

  const convertedData = convertToTreeData(rawTreeData.value)

  const hasTreeFilter = Boolean(
    selectedStatus.value || hasActiveMaterialFilter.value || hasActiveEfficiencyFilter.value
  )

  const filterTree = (nodes) => {
    return nodes.map(node => {
      const data = node.dataRef || node
      const isDirectory = Boolean(data.is_dir)

      if (!isDirectory) {
        const record = data.record
        let keepFile = true

        if (selectedStatus.value === '可采集' || selectedStatus.value === '冷却中') {
          if (data.disabled || !record?.FileName || record.Status !== selectedStatus.value) {
            keepFile = false
          }
        } else if (selectedStatus.value === 'material') {
          if (!record?.History || !Array.isArray(record.History) || record.History.length === 0) {
            keepFile = false
          }
        }

        if (hasActiveMaterialFilter.value && !getMaterialRouteHit(node)) {
          keepFile = false
        }

        if (hasActiveEfficiencyFilter.value) {
          const efficiency = calculateRouteEfficiency(record?.History)
          if (efficiency == null) {
            keepFile = false
          } else if (appliedEfficiencyMin.value != null && efficiency < appliedEfficiencyMin.value) {
            keepFile = false
          } else if (appliedEfficiencyMax.value != null && efficiency > appliedEfficiencyMax.value) {
            keepFile = false
          }
        }

        if (!keepFile) return null
      }

      if (Array.isArray(node.children) && node.children.length > 0) {
        const filteredChildren = filterTree(node.children).filter(Boolean)
        if (filteredChildren.length > 0) {
          return { ...node, children: filteredChildren }
        }
        if (!isDirectory) {
          return node
        }
        return null
      }

      if (isDirectory) return null
      return node
    }).filter(Boolean)
  }

  const filteredData = hasTreeFilter ? filterTree(convertedData) : convertedData
  return sortTreeNodes(filteredData)
})

const isJsonRouteNode = (node) => {
  const data = node?.dataRef || node
  return !data?.is_dir && /\.json$/i.test(String(data?.name || node?.title || ''))
}

const isDisabledRouteNode = (...nodes) => {
  for (const node of nodes) {
    const data = node?.dataRef || node
    if (!data || data.is_dir) continue
    if (data.disabled === true || data.Disabled === true || /\.json\.不跑$/i.test(String(data.name || data.title || ''))) {
      return true
    }
  }
  return false
}

const isToggleRouteNode = (...nodes) => isJsonRouteNode(nodes[0]) || isDisabledRouteNode(...nodes)

const isDisabledRoutePath = (routePath) => /\.json\.不跑$/i.test(String(routePath || ''))

const routeEfficiencyForNode = (node) => {
  const data = node?.dataRef || node
  return calculateRouteEfficiency(data?.record?.History)
}

const sortTreeNodes = (nodes) => {
  if (!Array.isArray(nodes)) return []
  const prepared = nodes.map(node => ({
    ...node,
    children: Array.isArray(node.children) ? sortTreeNodes(node.children) : node.children
  }))
  if (efficiencySortOrder.value === 'none') return prepared

  return prepared
    .map((node, index) => ({ node, index }))
    .sort((left, right) => {
      const leftData = left.node.dataRef || left.node
      const rightData = right.node.dataRef || right.node
      if (leftData.is_dir || rightData.is_dir) {
        if (leftData.is_dir && rightData.is_dir) return left.index - right.index
        return leftData.is_dir ? -1 : 1
      }

      const leftEfficiency = routeEfficiencyForNode(left.node)
      const rightEfficiency = routeEfficiencyForNode(right.node)
      const leftMissing = leftEfficiency == null
      const rightMissing = rightEfficiency == null
      if (leftMissing !== rightMissing) return leftMissing ? 1 : -1
      if (!leftMissing && leftEfficiency !== rightEfficiency) {
        const factor = efficiencySortOrder.value === 'asc' ? 1 : -1
        return (leftEfficiency - rightEfficiency) * factor
      }
      const nameResult = String(leftData.name || left.node.title || '').localeCompare(
        String(rightData.name || right.node.title || ''),
        'zh-CN'
      )
      return nameResult || left.index - right.index
    })
    .map(item => item.node)
}

const collectVisibleRoutePaths = (nodes, result = []) => {
  for (const node of nodes || []) {
    if (isJsonRouteNode(node) && node.path) {
      result.push(node.path)
    }
    if (Array.isArray(node.children)) {
      collectVisibleRoutePaths(node.children, result)
    }
  }
  return result
}

const visibleRoutePaths = computed(() => collectVisibleRoutePaths(treeData.value, []))

// ─── CD记录多维统计图数据计算（时长、路线、拾取、效率） ───
const extractRouteMetrics = (node, folderName) => {
  const data = node?.dataRef || node
  const history = Array.isArray(data?.record?.History) ? data.record.History : []
  const runs = history.length
  const totalDurationSec = history.reduce((sum, r) => sum + (Number(r?.DurationSec) || 0), 0)
  const totalItems = calculateTotalItems(history)
  const timing = getNodeTimingStats(node, data)
  const avgDurationSec = runs > 0
    ? totalDurationSec / runs
    : (Number(timing.averageDurationSec) || 0)
  const avgPickup = runs > 0 ? totalItems / runs : 0
  const efficiency = totalDurationSec > 0 && totalItems > 0
    ? (totalItems / totalDurationSec) * 60
    : 0
  const isAvailable = data?.record?.Status === '可采集' && !isDisabledRouteNode(node, data)

  return {
    name: String(data?.name || node?.title || '').replace(/\.json(\.不跑)?$/i, ''),
    folderName,
    avgDurationSec,
    avgPickup,
    efficiency,
    runs,
    isAvailable
  }
}

const cdChartAnalytics = computed(() => {
  const nodes = treeData.value || []
  const folderStats = []
  const allRoutes = []

  const collectFromBranch = (branchNode, topFolderName) => {
    const data = branchNode?.dataRef || branchNode
    if (!data) return
    if (!data.is_dir) {
      if (isToggleRouteNode(branchNode, data)) {
        const metrics = extractRouteMetrics(branchNode, topFolderName)
        allRoutes.push(metrics)
      }
      return
    }
    for (const child of branchNode.children || []) {
      collectFromBranch(child, topFolderName)
    }
  }

  for (const topNode of nodes) {
    const data = topNode?.dataRef || topNode
    if (!data) continue
    if (data.is_dir) {
      const folderName = String(data.name || topNode.title || '未分类')
      const beforeCount = allRoutes.length
      collectFromBranch(topNode, folderName)
      const slice = allRoutes.slice(beforeCount)
      if (slice.length > 0) {
        const routeCount = slice.length
        const availableCount = slice.filter(r => r.isAvailable).length
        const totalDurationSec = slice.reduce((sum, r) => sum + r.avgDurationSec, 0)
        const totalPickup = slice.reduce((sum, r) => sum + r.avgPickup, 0)
        const effRoutes = slice.filter(r => r.efficiency > 0)
        const avgEfficiency = effRoutes.length
          ? effRoutes.reduce((sum, r) => sum + r.efficiency, 0) / effRoutes.length
          : 0

        folderStats.push({
          name: folderName,
          routeCount,
          availableCount,
          totalDurationSec,
          totalDurationMin: Number((totalDurationSec / 60).toFixed(1)),
          totalPickup: Math.round(totalPickup),
          avgEfficiency: Number(avgEfficiency.toFixed(2))
        })
      }
    } else if (isToggleRouteNode(topNode, data)) {
      allRoutes.push(extractRouteMetrics(topNode, '根目录'))
    }
  }

  const rootFiles = allRoutes.filter(r => r.folderName === '根目录')
  if (rootFiles.length > 0) {
    const totalDurationSec = rootFiles.reduce((sum, r) => sum + r.avgDurationSec, 0)
    const totalPickup = rootFiles.reduce((sum, r) => sum + r.avgPickup, 0)
    const effRoutes = rootFiles.filter(r => r.efficiency > 0)
    const avgEfficiency = effRoutes.length
      ? effRoutes.reduce((sum, r) => sum + r.efficiency, 0) / effRoutes.length
      : 0
    folderStats.push({
      name: '根目录',
      routeCount: rootFiles.length,
      availableCount: rootFiles.filter(r => r.isAvailable).length,
      totalDurationSec,
      totalDurationMin: Number((totalDurationSec / 60).toFixed(1)),
      totalPickup: Math.round(totalPickup),
      avgEfficiency: Number(avgEfficiency.toFixed(2))
    })
  }

  const topRoutes = [...allRoutes]
    .filter(r => r.efficiency > 0 || r.avgPickup > 0 || r.avgDurationSec > 0)
    .sort((a, b) => b.efficiency - a.efficiency || b.avgPickup - a.avgPickup)
    .slice(0, 12)

  return { folderStats, allRoutes, topRoutes }
})

const cdChartOverview = computed(() => {
  const routes = cdChartAnalytics.value.allRoutes
  const routeCount = routes.length
  const totalDurationSec = Math.round(routes.reduce((sum, r) => sum + r.avgDurationSec, 0))
  const totalAvgPickup = Math.round(routes.reduce((sum, r) => sum + r.avgPickup, 0))
  const effRoutes = routes.filter(r => r.efficiency > 0)
  const avgEfficiency = effRoutes.length
    ? effRoutes.reduce((sum, r) => sum + r.efficiency, 0) / effRoutes.length
    : 0
  return {
    routeCount,
    totalDurationSec,
    totalAvgPickup,
    avgEfficiencyText: avgEfficiency > 0 ? `${avgEfficiency.toFixed(1)} 个/分` : '—'
  }
})

const switchCdChartMode = (mode) => {
  if (cdChartMode.value === mode) return
  cdChartMode.value = mode
  nextTick(() => renderCdChart())
}

const disposeCdChart = () => {
  cdChartResizeObserver?.disconnect()
  cdChartResizeObserver = null
  cdChartInstance?.dispose()
  cdChartInstance = null
}

const renderCdChart = () => {
  const el = cdChartRef.value
  if (!el || activeTab.value !== 'cd' || !cdChartPanelOpen.value || treeData.value.length === 0) return

  if (!cdChartInstance) {
    cdChartInstance = init(el)
    if (typeof ResizeObserver !== 'undefined') {
      cdChartResizeObserver = new ResizeObserver(() => {
        cdChartInstance?.resize()
      })
      cdChartResizeObserver.observe(el)
    }
  }

  const isMobile = viewportWidth.value <= 640
  const option = cdChartMode.value === 'folder'
    ? buildFolderChartOption(isMobile)
    : buildRouteChartOption(isMobile)

  cdChartInstance.setOption(option, true)
  cdChartInstance.resize()
}

const buildFolderChartOption = (isMobile) => {
  const folders = cdChartAnalytics.value.folderStats
  return {
    animationDuration: 300,
    tooltip: {
      trigger: 'axis',
      confine: true,
      axisPointer: { type: 'shadow', shadowStyle: { color: isDark.value ? 'rgba(170, 195, 245, 0.12)' : 'rgba(244, 91, 143, 0.06)' } },
      backgroundColor: isDark.value ? '#1b2540' : 'rgba(255, 250, 253, 0.97)',
      borderColor: isDark.value ? 'rgba(160, 185, 235, 0.22)' : 'rgba(244, 91, 143, 0.35)',
      textStyle: { color: isDark.value ? '#e3e9f6' : '#36222c', fontSize: 12 },
      formatter(params) {
        const idx = params[0]?.dataIndex ?? 0
        const f = folders[idx]
        if (!f) return ''
        return [
          `<b style="color:${isDark.value ? '#e3e9f6' : '#f45b8f'}">📂 ${f.name}</b>`,
          `🛣️ 路线数量：<b>${f.routeCount}</b> 条 <span style="color:${isDark.value ? '#86efac' : '#1f8a52'}">（可采集 ${f.availableCount} 条）</span>`,
          `⏱️ 单轮总耗时：<b>${formatDurationSec(f.totalDurationSec)}</b>（约 ${f.totalDurationMin} 分钟）`,
          `🎒 场均总拾取：<b>${f.totalPickup}</b> 个`,
          `⚡ 平均效率：<b style="color:${isDark.value ? '#e3e9f6' : '#f45b8f'}">${f.avgEfficiency}</b> 个/分钟`
        ].join('<br/>')
      }
    },
    legend: {
      top: 0,
      left: 0,
      itemWidth: 12,
      itemHeight: 8,
      itemGap: isMobile ? 10 : 18,
      textStyle: { color: isDark.value ? '#e3e9f6' : '#593a4a', fontSize: isMobile ? 11 : 12, fontWeight: 600 }
    },
    grid: {
      top: isMobile ? 54 : 40,
      left: isMobile ? 38 : 48,
      right: isMobile ? 38 : 48,
      bottom: folders.length > 6 ? 44 : 26
    },
    xAxis: {
      type: 'category',
      data: folders.map(f => f.name),
      axisLine: { lineStyle: { color: isDark.value ? 'rgba(160, 185, 235, 0.22)' : 'rgba(244, 91, 143, 0.25)' } },
      axisTick: { show: false },
      axisLabel: {
        color: isDark.value ? '#93a2c3' : '#593a4a',
        fontSize: 11,
        interval: 0,
        rotate: folders.length > 6 ? 25 : 0,
        width: 72,
        overflow: 'truncate'
      }
    },
    yAxis: [
      {
        type: 'value',
        name: '数量 / 分钟',
        nameTextStyle: { color: isDark.value ? '#93a2c3' : '#866374', fontSize: 11 },
        splitLine: { lineStyle: { color: isDark.value ? 'rgba(160, 185, 235, 0.14)' : 'rgba(244, 91, 143, 0.12)', type: 'dashed' } },
        axisLabel: { color: isDark.value ? '#93a2c3' : '#866374', fontSize: 11 }
      },
      {
        type: 'value',
        name: '效率(个/分)',
        nameTextStyle: { color: '#f45b8f', fontSize: 11 },
        splitLine: { show: false },
        axisLabel: { color: isDark.value ? '#93a2c3' : '#f45b8f', fontSize: 11 }
      }
    ],
    series: [
      {
        name: '路线数(条)',
        type: 'bar',
        yAxisIndex: 0,
        barMaxWidth: 20,
        itemStyle: { color: '#8b5cf6', borderRadius: [5, 5, 0, 0] },
        data: folders.map(f => f.routeCount)
      },
      {
        name: '单轮耗时(分钟)',
        type: 'bar',
        yAxisIndex: 0,
        barMaxWidth: 20,
        itemStyle: { color: '#f59e0b', borderRadius: [5, 5, 0, 0] },
        data: folders.map(f => f.totalDurationMin)
      },
      {
        name: '场均拾取(个)',
        type: 'bar',
        yAxisIndex: 0,
        barMaxWidth: 20,
        itemStyle: { color: '#14b8a6', borderRadius: [5, 5, 0, 0] },
        data: folders.map(f => f.totalPickup)
      },
      {
        name: '平均效率(个/分)',
        type: 'line',
        yAxisIndex: 1,
        smooth: 0.35,
        symbol: 'circle',
        symbolSize: 7,
        z: 4,
        itemStyle: { color: '#f45b8f', borderColor: isDark.value ? '#1b2540' : '#fff', borderWidth: 1.5 },
        lineStyle: { width: 3, color: '#f45b8f' },
        data: folders.map(f => f.avgEfficiency)
      }
    ]
  }
}

const buildRouteChartOption = (isMobile) => {
  const routes = cdChartAnalytics.value.topRoutes
  return {
    animationDuration: 300,
    tooltip: {
      trigger: 'axis',
      confine: true,
      axisPointer: { type: 'shadow', shadowStyle: { color: isDark.value ? 'rgba(170, 195, 245, 0.12)' : 'rgba(244, 91, 143, 0.06)' } },
      backgroundColor: isDark.value ? '#1b2540' : 'rgba(255, 250, 253, 0.97)',
      borderColor: isDark.value ? 'rgba(160, 185, 235, 0.22)' : 'rgba(244, 91, 143, 0.35)',
      textStyle: { color: isDark.value ? '#e3e9f6' : '#36222c', fontSize: 12 },
      formatter(params) {
        const idx = params[0]?.dataIndex ?? 0
        const r = routes[idx]
        if (!r) return ''
        return [
          `<b style="color:${isDark.value ? '#e3e9f6' : '#f45b8f'}">${r.name}</b> <span style="color:${isDark.value ? '#93a2c3' : '#866374'}">(${r.folderName})</span>`,
          `⚡ 采集效率：<b style="color:${isDark.value ? '#e3e9f6' : '#f45b8f'}">${r.efficiency.toFixed(2)}</b> 个/分钟`,
          `🎒 场均拾取：<b>${r.avgPickup.toFixed(1)}</b> 个`,
          `⏱️ 平均耗时：<b>${formatDurationSec(r.avgDurationSec)}</b>`,
          `📊 历史记录：<b>${r.runs}</b> 次`
        ].join('<br/>')
      }
    },
    legend: {
      top: 0,
      left: 0,
      itemWidth: 12,
      itemHeight: 8,
      itemGap: isMobile ? 10 : 18,
      textStyle: { color: isDark.value ? '#e3e9f6' : '#593a4a', fontSize: isMobile ? 11 : 12, fontWeight: 600 }
    },
    grid: {
      top: isMobile ? 54 : 40,
      left: isMobile ? 38 : 48,
      right: isMobile ? 38 : 48,
      bottom: 48
    },
    xAxis: {
      type: 'category',
      data: routes.map(r => r.name),
      axisLine: { lineStyle: { color: isDark.value ? 'rgba(160, 185, 235, 0.22)' : 'rgba(244, 91, 143, 0.25)' } },
      axisTick: { show: false },
      axisLabel: {
        color: isDark.value ? '#93a2c3' : '#593a4a',
        fontSize: 11,
        interval: 0,
        rotate: 28,
        width: 76,
        overflow: 'truncate'
      }
    },
    yAxis: [
      {
        type: 'value',
        name: '效率 / 拾取',
        nameTextStyle: { color: isDark.value ? '#93a2c3' : '#866374', fontSize: 11 },
        splitLine: { lineStyle: { color: isDark.value ? 'rgba(160, 185, 235, 0.14)' : 'rgba(244, 91, 143, 0.12)', type: 'dashed' } },
        axisLabel: { color: isDark.value ? '#93a2c3' : '#866374', fontSize: 11 }
      },
      {
        type: 'value',
        name: '耗时(秒)',
        nameTextStyle: { color: '#f59e0b', fontSize: 11 },
        splitLine: { show: false },
        axisLabel: { color: isDark.value ? '#93a2c3' : '#f59e0b', fontSize: 11 }
      }
    ],
    series: [
      {
        name: '效率(个/分)',
        type: 'bar',
        yAxisIndex: 0,
        barMaxWidth: 22,
        itemStyle: { color: '#f45b8f', borderRadius: [5, 5, 0, 0] },
        data: routes.map(r => Number(r.efficiency.toFixed(2)))
      },
      {
        name: '场均拾取(个)',
        type: 'bar',
        yAxisIndex: 0,
        barMaxWidth: 22,
        itemStyle: { color: '#14b8a6', borderRadius: [5, 5, 0, 0] },
        data: routes.map(r => Number(r.avgPickup.toFixed(1)))
      },
      {
        name: '平均耗时(秒)',
        type: 'line',
        yAxisIndex: 1,
        smooth: 0.35,
        symbol: 'circle',
        symbolSize: 7,
        z: 4,
        itemStyle: { color: '#f59e0b', borderColor: isDark.value ? '#1b2540' : '#fff', borderWidth: 1.5 },
        lineStyle: { width: 2.5, type: 'dashed', color: '#f59e0b' },
        data: routes.map(r => Math.round(r.avgDurationSec))
      }
    ]
  }
}

const cdChartSignature = computed(() => JSON.stringify(cdChartAnalytics.value))

watch(
  // 主题切换时仅重绘已打开的图表，不触发业务数据查询。
  [cdChartSignature, cdChartPanelOpen, isDark],
  ([, isOpen]) => {
    if (isOpen && activeTab.value === 'cd') {
      nextTick(() => renderCdChart())
    }
  }
)

const collectToggleRoutePaths = (nodes, result = []) => {
  for (const node of nodes || []) {
    if (isToggleRouteNode(node) && node.path) result.push(node.path)
    if (Array.isArray(node.children)) collectToggleRoutePaths(node.children, result)
  }
  return result
}

const getFolderToggleStats = (node) => {
  const stats = { activeCount: 0, disabledCount: 0, paths: [] }
  const walk = (current) => {
    const data = current?.dataRef || current
    if (!data) return
    if (!data.is_dir && isToggleRouteNode(data) && data.path) {
      stats.paths.push(data.path)
      if (isDisabledRouteNode(data)) stats.disabledCount++
      else stats.activeCount++
    }
    for (const child of data.children || []) walk(child)
  }
  walk(node)
  return stats
}

const visibleToggleRoutePaths = computed(() => collectToggleRoutePaths(treeData.value, []))

const selectedActiveRoutePaths = computed(() => selectedRoutePaths.value.filter(path => !isDisabledRoutePath(path)))
const selectedDisabledRoutePaths = computed(() => selectedRoutePaths.value.filter(path => isDisabledRoutePath(path)))

watch(visibleToggleRoutePaths, (paths) => {
  const visibleSet = new Set(paths)
  const retained = selectedRoutePaths.value.filter(path => visibleSet.has(path))
  if (retained.length !== selectedRoutePaths.value.length) {
    selectedRoutePaths.value = retained
  }
})

const isRouteSelected = (node) => {
  const target = node?.dataRef?.path ? node.dataRef : node
  return Boolean(target?.path && selectedRoutePaths.value.includes(target.path))
}

const onRouteSelectionChange = (node, event) => {
  const target = node?.dataRef?.path ? node.dataRef : node
  if (!target?.path || !isToggleRouteNode(target)) return
  const checked = Boolean(event?.target?.checked)
  const selected = new Set(selectedRoutePaths.value)
  if (checked) selected.add(target.path)
  else selected.delete(target.path)
  selectedRoutePaths.value = Array.from(selected)
}

const selectAllVisibleRoutes = () => {
  const selected = new Set(selectedRoutePaths.value)
  visibleToggleRoutePaths.value.slice(0, 5000).forEach(path => selected.add(path))
  selectedRoutePaths.value = Array.from(selected)
  if (visibleToggleRoutePaths.value.length > 5000) {
    message.warning('单次最多选择5000条路线，已选择当前结果中的前5000条')
  }
}

const clearSelectedRoutes = () => {
  selectedRoutePaths.value = []
}

const resetRouteCooldowns = async (routePaths) => {
  if (routeOperationLoading.value || loading.value) return
  const accountName = selectedAccount.value
  const paths = Array.from(new Set((routePaths || []).filter(Boolean)))
  if (!accountName) { message.warning('请先选择账户'); return }
  if (paths.length === 0) { message.info('没有可重置 CD 的路线'); return }
  if (paths.length > 5000) { message.warning('单次最多重置5000条路线，请缩小文件夹范围后重试'); return }
  routeResetLoading.value = true
  try {
    const response = await apiMethods.resetCollectionCooldown({ name: accountName, paths })
    if (selectedAccount.value !== accountName) return
    const successCount = Number(response?.successCount || 0)
    const skippedCount = Number(response?.skippedCount || 0)
    const failedCount = Number(response?.failedCount || 0)
    const summary = `CD 重置完成：成功 ${successCount} 条，无记录跳过 ${skippedCount} 条，失败 ${failedCount} 条`
    if (failedCount > 0) message.warning(`${summary}${response?.failures?.[0]?.message ? `；${response.failures[0].message}` : ''}`)
    else message.success(summary)
    const completedPaths = new Set([...(response?.paths || []), ...(response?.skippedPaths || [])])
    selectedRoutePaths.value = selectedRoutePaths.value.filter(path => !completedPaths.has(path))
    await refreshData(false)
  } catch (error) {
    if (selectedAccount.value === accountName) message.error(`重置 CD 失败：${error?.failures?.[0]?.message || error?.message || error?.error || '未知错误'}`)
  } finally {
    routeResetLoading.value = false
  }
}

const deleteRoutes = async () => {
  const paths = [...selectedRoutePaths.value]
  if (routeOperationLoading.value || paths.length === 0) return

  routeDeleteLoading.value = true
  try {
    const response = await apiMethods.deleteCollectionRoutes({ paths })
    const successCount = Number(response?.successCount || 0)
    const failedCount = Number(response?.failedCount || 0)
    if (failedCount > 0) {
      message.warning(`${response?.message || '路线删除完成'}：成功 ${successCount} 条，失败 ${failedCount} 条`)
    } else {
      message.success(response?.message || `已删除 ${successCount} 条路线`)
    }
    const submittedPaths = new Set(paths)
    const failedPaths = new Set((response?.failures || []).map(item => item?.path).filter(Boolean))
    selectedRoutePaths.value = selectedRoutePaths.value.filter(path => !submittedPaths.has(path) || failedPaths.has(path))
    await refreshData(false)
  } catch (error) {
    const failureDetail = error?.failures?.[0]?.message
    message.error(`删除路线失败：${failureDetail || error?.message || error?.error || '未知错误'}`)
  } finally {
    routeDeleteLoading.value = false
  }
}

const confirmDeleteRoutes = () => {
  const count = selectedRoutePaths.value.length
  if (count === 0) return
  Modal.confirm({
    title: '确认批量删除路线',
    content: `将永久删除已选的 ${count} 条路线，删除后无法恢复，是否继续？`,
    okText: '确认删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: deleteRoutes
  })
}

const toggleRoutePaths = async (paths, disabled) => {
  if (routeOperationLoading.value || paths.length === 0) return

  if (paths.length > 5000) {
    message.warning('单次最多处理5000条路线，请缩小文件夹范围后重试')
    return
  }

  routeToggleLoading.value = true
  try {
    const response = await apiMethods.toggleCollectionRoutes({ paths, disabled })
    const successCount = Number(response?.successCount || 0)
    const failedCount = Number(response?.failedCount || 0)
    if (failedCount > 0) {
      message.warning(`${response?.message || '路线状态更新完成'}：成功 ${successCount} 条，失败 ${failedCount} 条`)
    } else {
      message.success(response?.message || `已${disabled ? '禁用' : '恢复'} ${successCount} 条路线`)
    }
    const submittedPaths = new Set(paths)
    const failedPaths = new Set((response?.failures || []).map(item => item?.path).filter(Boolean))
    selectedRoutePaths.value = selectedRoutePaths.value.filter(path => !submittedPaths.has(path) || failedPaths.has(path))
    await refreshData(false)
  } catch (error) {
    const failureDetail = error?.failures?.[0]?.message
    message.error(`${disabled ? '禁用' : '恢复'}路线失败：${failureDetail || error?.message || error?.error || '未知错误'}`)
  } finally {
    routeToggleLoading.value = false
  }
}

const toggleRoutes = async (disabled) => {
  const paths = disabled ? selectedActiveRoutePaths.value : selectedDisabledRoutePaths.value
  await toggleRoutePaths(paths, disabled)
}

const confirmToggleRoutes = (disabled) => {
  const paths = disabled ? selectedActiveRoutePaths.value : selectedDisabledRoutePaths.value
  if (paths.length === 0) return
  Modal.confirm({
    title: `确认${disabled ? '禁用' : '恢复'}路线`,
    content: `将${disabled ? '禁用' : '恢复'}已选的 ${paths.length} 条路线，是否继续？`,
    okText: '确认',
    cancelText: '取消',
    onOk: () => toggleRoutes(disabled)
  })
}

const confirmToggleFolder = (node, disabled) => {
  const stats = getFolderToggleStats(node)
  const paths = stats.paths.filter(path => disabled ? !isDisabledRoutePath(path) : isDisabledRoutePath(path))
  if (paths.length === 0) return
  if (paths.length > 5000) {
    message.warning('该文件夹包含超过5000条路线，暂不支持一次性操作')
    return
  }

  const folderName = String(node?.name || node?.title || '当前文件夹')
  Modal.confirm({
    title: `确认${disabled ? '禁用' : '恢复'}文件夹路线`,
    content: `将${disabled ? '禁用' : '恢复'}文件夹「${folderName}」下的 ${paths.length} 条路线，是否继续？`,
    okText: '确认',
    cancelText: '取消',
    onOk: () => toggleRoutePaths(paths, disabled)
  })
}

const countVisibleFolders = (nodes) => {
  let count = 0
  for (const node of nodes || []) {
    const data = node?.dataRef || node
    if (data?.is_dir && collectVisibleRoutePaths([node], []).length > 0) count++
    if (Array.isArray(node.children)) count += countVisibleFolders(node.children)
  }
  return count
}

const matchedFolderCount = computed(() => countVisibleFolders(treeData.value))

const buildFilteredFolderOptions = (nodes) => {
  const options = []
  for (const node of nodes || []) {
    const data = node?.dataRef || node
    if (!data?.is_dir || !data.path) continue

    const routeCount = collectVisibleRoutePaths([node], []).length
    if (routeCount === 0) continue

    options.push({
      title: `${data.name || node.title}（${routeCount}）`,
      searchText: String(data.path).replace(rawTreeData.value?.path || '', '全部筛选结果'),
      value: data.path,
      children: buildFilteredFolderOptions(node.children)
    })
  }
  return options
}

const exportFolderOptions = computed(() => {
  if (!rawTreeData.value?.path) return []
  return [{
    title: `全部筛选结果（${visibleRoutePaths.value.length}）`,
    searchText: '全部筛选结果 根目录',
    value: rawTreeData.value.path,
    children: buildFilteredFolderOptions(treeData.value)
  }]
})

const buildImportFolderOption = (node, isRoot = false) => {
  if (!node?.is_dir || !node.path) return null
  const children = (node.children || [])
    .filter(child => child?.is_dir)
    .map(child => buildImportFolderOption(child, false))
    .filter(Boolean)

  return {
    title: isRoot ? '根目录' : node.name,
    searchText: isRoot ? '根目录 pathing' : node.path,
    value: node.path,
    children
  }
}

const importFolderOptions = computed(() => {
  const rootOption = buildImportFolderOption(rawTreeData.value, true)
  return rootOption ? [rootOption] : []
})

const getStatusColor = (status) => {
  switch (status) {
    case '可采集': return 'green'
    case '冷却中': return 'orange'
    default: return 'default'
  }
}

const showHistory = (record) => {
  if (!record || !record.FileName) return
  if (!record.History || !Array.isArray(record.History)) {
    record.History = []
  }
  currentHistory.value = record
  historyVisible.value = true
}

const onMaterialQueryChange = () => {
  if (!materialQuery.value.trim()) {
    clearMaterialFilter()
  }
}

const searchMaterialRoutes = async () => {
  const accountName = selectedAccount.value
  const requestSequence = ++materialRouteRequestSequence
  const query = materialQuery.value.trim()
  if (!query) {
    clearMaterialFilter()
    return
  }
  if (!selectedAccount.value) {
    message.warning('请先选择账户')
    return
  }

  materialRouteLoading.value = true
  try {
    const response = await apiMethods.getCollectionMaterialRoutes(accountName, query, {
      exact: materialExactMatch.value,
      latestOnly: materialLatestOnly.value
    })
    if (selectedAccount.value !== accountName || requestSequence !== materialRouteRequestSequence) return
    materialRouteAnalysis.value = response || null
    resetExportScope()
    if ((response?.total || 0) === 0) {
      message.info(`没有找到「${query}」的跨文件夹冲突路线`)
    } else {
      message.success(`找到 ${response.total} 条冲突路线`)
    }
  } catch (error) {
    if (selectedAccount.value !== accountName || requestSequence !== materialRouteRequestSequence) return
    materialRouteAnalysis.value = null
    message.error('材料筛选失败: ' + (error?.message || '未知错误'))
  } finally {
    if (requestSequence === materialRouteRequestSequence) materialRouteLoading.value = false
  }
}

const clearMaterialFilter = () => {
  materialRouteRequestSequence += 1
  materialRouteLoading.value = false
  materialQuery.value = ''
  materialRouteAnalysis.value = null
  aiAnalysisText.value = ''
  resetExportScope()
}

const normalizeClientPath = (value) => String(value || '')
  .replace(/\//g, '\\')
  .replace(/\\+$/, '')
  .toLowerCase()

const getScopedExportPaths = (basePath) => {
  const normalizedBase = normalizeClientPath(basePath)
  if (!normalizedBase) return []
  return visibleRoutePaths.value.filter(filePath => {
    const normalizedFile = normalizeClientPath(filePath)
    return normalizedFile.startsWith(`${normalizedBase}\\`)
  })
}

const getClientPathBaseName = (value) => {
  const parts = String(value || '').replace(/\//g, '\\').split('\\').filter(Boolean)
  return parts[parts.length - 1] || '采集路线'
}

const sanitizeDownloadFileName = (value) => String(value || '采集路线')
  .replace(/[<>:"/\\|?*]/g, '_')
  .trim() || '采集路线'

const readApiErrorMessage = async (error, fallback) => {
  if (error instanceof Blob) {
    try {
      const text = await error.text()
      const parsed = JSON.parse(text)
      return parsed?.message || parsed?.error || fallback
    } catch {
      return fallback
    }
  }
  return error?.message || error?.error || fallback
}

const exportFilteredRoutes = async () => {
  if (exportLoading.value) return

  const rootPath = rawTreeData.value?.path || ''
  const basePath = exportScopePath.value || rootPath
  const filePaths = getScopedExportPaths(basePath)
  if (!basePath || filePaths.length === 0) {
    message.warning('所选范围没有可导出的路线')
    resetExportScope()
    return
  }

  exportLoading.value = true
  try {
    const blob = await apiMethods.exportCollectionRoutes({ basePath, filePaths })
    const objectUrl = window.URL.createObjectURL(blob)
    const link = document.createElement('a')
    const isAll = normalizeClientPath(basePath) === normalizeClientPath(rootPath)
    const scopeName = isAll ? '采集路线-筛选结果' : `${getClientPathBaseName(basePath)}-筛选结果`
    link.href = objectUrl
    link.download = `${sanitizeDownloadFileName(scopeName)}-${dayjs().format('YYYYMMDD-HHmmss')}.zip`
    document.body.appendChild(link)
    link.click()
    link.remove()
    window.URL.revokeObjectURL(objectUrl)
    message.success(`已导出 ${filePaths.length} 条路线`)
  } catch (error) {
    message.error(await readApiErrorMessage(error, '导出路线压缩包失败'))
  } finally {
    exportLoading.value = false
  }
}

const openRoutePackageImport = () => {
  routePackageImportTargetPath.value = ''
  routePackageImportFile.value = null
  routePackageImportVisible.value = true
}

const closeRoutePackageImport = () => {
  if (routePackageImportLoading.value) return
  routePackageImportVisible.value = false
  routePackageImportTargetPath.value = ''
  routePackageImportFile.value = null
}

const clearRoutePackageImportFile = () => {
  if (routePackageImportLoading.value) return
  routePackageImportFile.value = null
}

const beforeRoutePackageUpload = (file) => {
  if (!/\.zip$/i.test(file?.name || '')) {
    message.error('只支持 ZIP 路线压缩包')
    return false
  }
  if ((Number(file?.size) || 0) > 50 * 1024 * 1024) {
    message.error('路线压缩包不能超过 50MB')
    return false
  }

  routePackageImportFile.value = file
  return false
}

const submitRoutePackageImport = async () => {
  if (routePackageImportLoading.value) return
  if (!routePackageImportTargetPath.value) {
    message.warning('请选择目标文件夹')
    return
  }
  if (!routePackageImportFile.value) {
    message.warning('请选择路线压缩包')
    return
  }

  routePackageImportLoading.value = true
  try {
    const response = await apiMethods.importCollectionRoutes(
      routePackageImportFile.value,
      routePackageImportTargetPath.value
    )
    const result = response?.data || response || {}
    const importedCount = Number(result.importedCount ?? result.imported) || 0
    const skippedCount = Number(result.skippedCount ?? result.skipped) || 0
    routePackageImportVisible.value = false
    routePackageImportTargetPath.value = ''
    routePackageImportFile.value = null
    message.success(`导入完成：新增 ${importedCount} 条，跳过 ${skippedCount} 条`)
    await refreshData(false)
    if (hasActiveEfficiencyFilter.value && importedCount > 0) {
      message.info('新导入路线暂无效率记录，当前效率筛选下可能暂不显示')
    }
  } catch (error) {
    message.error(await readApiErrorMessage(error, '导入路线压缩包失败'))
  } finally {
    routePackageImportLoading.value = false
  }
}

const buildMaterialAnalysisPrompt = () => {
  const query = materialQuery.value.trim()
  const routeLines = materialRoutes.value.slice(0, 30).map((route, index) => {
    const items = Object.entries(route.matchedItems || {})
      .map(([name, count]) => `${name}×${count}`)
      .join('、') || '无明细'
    const latest = route.latestMatched ? '最近一次命中' : '历史命中'
    const efficiency = route.averageEfficiency ? `，平均效率 ${route.averageEfficiency.toFixed(2)} 个/分钟` : ''
    return `${index + 1}. ${route.routeName}：所在文件夹 ${route.folderName || route.folderPath || '未知'}，${items}，${latest}，命中 ${route.matchedRuns}/${route.historyRuns} 次${efficiency}，状态 ${route.status || '未知'}`
  }).join('\n')
  const conflictFolders = materialRouteAnalysis.value?.summary?.conflictFolders || []

  return `请分析采集CD管理里材料「${query}」的跨文件夹冲突。冲突定义：不同文件夹下的路线都采集了这个材料，可能互相抢材料；同一个文件夹内多条路线命中不算跨文件夹冲突。请给出哪些文件夹可能重复抢材料、哪些路线优先删或保留、以及建议的排查顺序。

账号：${selectedAccount.value}
筛选模式：${materialLatestOnly.value ? '只看最近一次采集命中' : '查看全部历史命中'}，${materialExactMatch.value ? '精确匹配' : '模糊匹配'}
冲突路线数：${materialRoutes.value.length}
冲突文件夹：${conflictFolders.length > 0 ? conflictFolders.join('、') : '无跨文件夹冲突'}
路线摘要：
${routeLines}

请用简洁中文输出，重点放在跨文件夹冲突判断和可执行建议。`
}

const runMaterialAiAnalysis = async () => {
  if (!hasActiveMaterialFilter.value || materialRoutes.value.length === 0) {
    message.warning('请先筛选出相关路线')
    return
  }

  aiAnalysisVisible.value = true
  aiAnalysisLoading.value = true
  aiAnalysisText.value = ''

  try {
    const token = localStorage.getItem('aBgiToken') || ''
    const response = await fetch('/api/ai/chat/stream', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: token
      },
      body: JSON.stringify({
        message: buildMaterialAnalysisPrompt(),
        mode: 'tool'
      })
    })

    if (!response.ok) {
      const text = await response.text()
      let errMsg = text || 'AI 分析失败'
      try {
        const json = JSON.parse(text)
        errMsg = json.message || json.error || errMsg
      } catch (e) {
      }
      throw new Error(errMsg)
    }

    const reader = response.body?.getReader()
    if (!reader) {
      throw new Error('浏览器不支持流式读取')
    }

    const decoder = new TextDecoder('utf-8')
    while (true) {
      const { done, value } = await reader.read()
      if (done) break
      aiAnalysisText.value += decoder.decode(value, { stream: true })
    }
    aiAnalysisText.value += decoder.decode()
  } catch (error) {
    aiAnalysisText.value = 'AI 分析失败：' + (error?.message || '未知错误')
    message.error(aiAnalysisText.value)
  } finally {
    aiAnalysisLoading.value = false
  }
}

const isScriptDirectory = (node) => {
  if (!node || !node.is_dir || !Array.isArray(node.children)) {
    return false
  }

  const dirChildren = node.children.filter(child => child?.is_dir)
  const fileChildren = node.children.filter(child => child && !child.is_dir)

  return node.name !== 'pathing' && dirChildren.length === 0 && fileChildren.length > 0
}

const getNodeTypeLabel = (node) => {
  if (!node?.is_dir) return '文件'
  return isScriptDirectory(node) ? '路线' : '文件夹'
}

const convertScriptOptions = (items) => {
  if (!Array.isArray(items)) return []

  return items.map(item => {
    const children = convertScriptOptions(item.fileNameChild)

    return {
      label: item.fileName,
      value: item.fileName,
      children: children.length > 0 ? children : undefined
    }
  })
}

const loadCreateScriptOptions = async () => {
  createScriptCatalogLoading.value = true
  try {
    const response = await apiMethods.getCollectionScriptCatalog()
    createScriptOptions.value = convertScriptOptions(response?.data || [])
  } catch (error) {
    createScriptOptions.value = []
    message.error('获取路线列表失败: ' + (error?.message || '未知错误'))
  } finally {
    createScriptCatalogLoading.value = false
  }
}

const openCreateFolderModal = (node) => {
  const targetNode = node?.dataRef?.path ? node.dataRef : node
  if (!targetNode || !targetNode.is_dir || !targetNode.path) {
    message.warning('请选择有效的文件夹')
    return
  }

  createFolderParentPath.value = targetNode.path
  createFolderParentLabel.value = targetNode.name === 'pathing' ? '根目录' : targetNode.path
  createFolderName.value = ''
  createFolderVisible.value = true
}

// 判断树节点是否为采集目录根节点，根目录不能被重命名。
const isRootCollectionFolder = (node) => Boolean(node?.is_dir && node.name === 'pathing')

// 打开文件夹修改弹窗并回填当前名称。
const openRenameFolderModal = (node) => {
  const targetNode = node?.dataRef?.path ? node.dataRef : node
  if (!targetNode || !targetNode.is_dir || !targetNode.path) {
    message.warning('请选择有效的文件夹')
    return
  }
  if (isRootCollectionFolder(targetNode)) {
    message.warning('根目录不允许修改')
    return
  }

  renameFolderTargetPath.value = targetNode.path
  renameFolderOriginalName.value = String(targetNode.name || '').trim()
  renameFolderName.value = renameFolderOriginalName.value
  renameFolderVisible.value = true
}

const openCreateScriptModal = async (node) => {
  const targetNode = node?.dataRef?.path ? node.dataRef : node
  if (!targetNode || !targetNode.is_dir || !targetNode.path) {
    message.warning('请选择有效的文件夹')
    return
  }

  createScriptParentPath.value = targetNode.path
  createScriptParentLabel.value = targetNode.name === 'pathing' ? '根目录' : targetNode.path
  createScriptSelection.value = []
  createScriptKeyword.value = ''
  createScriptVisible.value = true
  await loadCreateScriptOptions()
}

const closeCreateFolderModal = () => {
  if (createFolderLoading.value) return

  createFolderVisible.value = false
  createFolderName.value = ''
  createFolderParentPath.value = ''
  createFolderParentLabel.value = ''
}

// 关闭修改文件夹弹窗并清理本次编辑状态。
const closeRenameFolderModal = () => {
  if (renameFolderLoading.value) return

  renameFolderVisible.value = false
  renameFolderTargetPath.value = ''
  renameFolderOriginalName.value = ''
  renameFolderName.value = ''
}

const closeCreateScriptModal = () => {
  if (createScriptLoading.value || createScriptCatalogLoading.value) return

  createScriptVisible.value = false
  createScriptParentPath.value = ''
  createScriptParentLabel.value = ''
  createScriptSelection.value = []
  createScriptOptions.value = []
  createScriptKeyword.value = ''
}

const deleteNode = async (targetNode) => {
  if (routeOperationLoading.value) return

  deleteNodeLoading.value = true
  try {
    const response = await apiMethods.deleteCollectionNode({
      targetPath: targetNode.path
    })

    if (!response?.path) {
      throw new Error(response?.message || '未知错误')
    }

    message.success(response?.message || '删除成功')
    await refreshData()
  } catch (error) {
    message.error('删除失败: ' + (error?.message || '未知错误'))
    throw error
  } finally {
    deleteNodeLoading.value = false
  }
}

const confirmDeleteNode = (node) => {
  const targetNode = node?.dataRef?.path ? node.dataRef : node
  if (!targetNode || !targetNode.path) {
    message.warning('请选择有效的文件夹')
    return
  }
  if (targetNode.is_dir && targetNode.name === 'pathing') {
    message.warning('根目录不允许删除')
    return
  }

  const typeLabel = getNodeTypeLabel(targetNode)
  Modal.confirm({
    title: `确认删除${typeLabel}`,
    content: `${typeLabel}「${targetNode.name}」删除后无法恢复，是否继续？`,
    okText: '确认删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: () => deleteNode(targetNode)
  })
}

const submitCreateFolder = async () => {
  if (createFolderLoading.value) return

  const folderName = createFolderName.value.trim()
  if (!createFolderParentPath.value) {
    message.warning('请选择父级目录')
    return
  }
  if (!folderName) {
    message.warning('请输入文件夹名称')
    return
  }

  createFolderLoading.value = true
  try {
    const response = await apiMethods.createCollectionFolder({
      parentPath: createFolderParentPath.value,
      folderName
    })

    if (!response?.path) {
      throw new Error(response?.message || '未知错误')
    }

    createFolderLoading.value = false
    message.success(response?.message || '文件夹创建成功')
    closeCreateFolderModal()
    await refreshData()
  } catch (error) {
    message.error('创建文件夹失败: ' + (error?.message || '未知错误'))
  } finally {
    createFolderLoading.value = false
  }
}

// 提交文件夹改名请求，成功后重新读取目录树。
const submitRenameFolder = async () => {
  if (renameFolderLoading.value) return

  const folderName = renameFolderName.value.trim()
  if (!renameFolderTargetPath.value) {
    message.warning('请选择有效的文件夹')
    return
  }
  if (!folderName) {
    message.warning('请输入文件夹名称')
    return
  }
  if (folderName === renameFolderOriginalName.value) {
    message.info('文件夹名称未修改')
    return
  }

  renameFolderLoading.value = true
  try {
    const response = await apiMethods.renameCollectionFolder({
      targetPath: renameFolderTargetPath.value,
      newName: folderName
    })

    if (!response?.path) {
      throw new Error(response?.message || '未知错误')
    }

    renameFolderLoading.value = false
    message.success(response?.message || '文件夹修改成功')
    closeRenameFolderModal()
    await refreshData()
  } catch (error) {
    message.error('修改文件夹失败: ' + (error?.message || '未知错误'))
  } finally {
    renameFolderLoading.value = false
  }
}

const submitCreateScript = async () => {
  if (createScriptLoading.value || createScriptCatalogLoading.value) return

  if (!createScriptParentPath.value) {
    message.warning('请选择父级目录')
    return
  }
  if (!Array.isArray(createScriptSelection.value) || createScriptSelection.value.length === 0) {
    message.warning('请选择要新增的路线')
    return
  }

  createScriptLoading.value = true
  try {
    const response = await apiMethods.createCollectionScript({
      parentPath: createScriptParentPath.value,
      scriptPath: createScriptSelection.value.join('\\')
    })

    if (!response?.path) {
      throw new Error(response?.message || '未知错误')
    }

    createScriptLoading.value = false
    message.success(response?.message || '路线新增成功')
    closeCreateScriptModal()
    await refreshData()
  } catch (error) {
    message.error('新增路线失败: ' + (error?.message || '未知错误'))
  } finally {
    createScriptLoading.value = false
  }
}

const calculateNodeStats = (node) => {
  let total = 0
  let available = 0

  if (!node) return { total, available }

  if (!node.is_dir) {
    total = 1
    if (node.record && node.record.Status === '可采集' && !node.disabled) {
      available = 1
    }
  } else if (node.children && Array.isArray(node.children)) {
    node.children.forEach(child => {
      const childStats = calculateNodeStats(child)
      total += childStats.total
      available += childStats.available
    })
  }

  node.nodeStats = { total, available }
  return { total, available }
}

const refreshData = async (showSuccessMessage = true) => {
  const accountName = selectedAccount.value
  const refreshSequence = ++collectionRefreshSequence
  if (!selectedAccount.value) {
    loading.value = false
    message.warning('请先选择账户')
    return
  }
  
  loading.value = true
  try {
    const response = await apiMethods.getCollectionManagement(accountName)
    if (selectedAccount.value !== accountName || refreshSequence !== collectionRefreshSequence) return
    
    currentTime.value = dayjs()
    if (response && typeof response === 'object') {
      calculateNodeStats(response)
      attachCollectionTimingStats(response)
      rawTreeData.value = response
      if (!exportScopePath.value) {
        exportScopePath.value = response.path || ''
      }
      nextTick(() => renderCdChart())
    } else {
      rawTreeData.value = null
      disposeCdChart()
    }
    if (materialQuery.value.trim()) {
      await searchMaterialRoutes()
    }
    if (selectedAccount.value !== accountName || refreshSequence !== collectionRefreshSequence) return
    
    if (showSuccessMessage) {
      message.success('刷新成功')
    }
  } catch (error) {
    if (selectedAccount.value === accountName && refreshSequence === collectionRefreshSequence) {
      message.error('获取采集数据失败: ' + error.message)
    }
  } finally {
    if (refreshSequence === collectionRefreshSequence) loading.value = false
  }
}

const refreshPickupData = async () => {
  if (!selectedAccount.value) {
    message.warning('请先选择账户')
    return
  }
  
  pickupLoading.value = true
  try {
    const response = await apiMethods.getPickupHistory(selectedAccount.value)
    pickupData.value = response || []
  } catch (error) {
    message.error('获取采集历史失败: ' + error.message)
  } finally {
    pickupLoading.value = false
  }
}

const onCardClick = (status) => {
  if (selectedStatus.value === status) {
    selectedStatus.value = ''
  } else {
    selectedStatus.value = status
  }
  resetExportScope()
}

const onAccountChange = () => {
  rawTreeData.value = null
  disposeCdChart()
  materialRouteRequestSequence += 1
  materialRouteLoading.value = false
  selectedRoutePaths.value = []
  materialRouteAnalysis.value = null
  aiAnalysisText.value = ''
  resetExportScope()
  refreshData()
  refreshPickupData()
  if (activeTab.value === 'blacklist') {
    blacklistAccount.value = selectedAccount.value
    blacklistItems.value = []
    blacklistVersion.value = ''
    refreshBlacklistData(false)
  }
}

onMounted(async () => {
  await Promise.all([fetchAccountList(), fetchCookingRecipes()])
  if (selectedAccount.value) {
    await refreshData()
    await refreshPickupData()
  }
  window.addEventListener('resize', onResize)
})

onUnmounted(() => {
  backpackMaterialRequestSequence++
  blacklistRequestSequence++
  message.destroy(backpackMaterialMessageKey)
  disposeCdChart()
  window.removeEventListener('resize', onResize)
})
</script>

<style scoped>
/* ─── 清透樱花粉玻璃卡片主题变量 ─────────────────── */
.collection-management {
  --pink: #f45b8f;
  --pink-soft: #ff85ad;
  --pink-bg: #ffedf4;
  --ink-title: #36222c;
  --ink-body: #593a4a;
  --ink-sub: #866374;
  --glass-bg: rgba(255, 255, 255, 0.78);
  --glass-border: rgba(255, 255, 255, 0.94);
  --glass-shadow: 0 8px 24px rgba(235, 95, 148, 0.09);
  --maxw: 1380px;

  position: relative;
  min-height: 100vh;
  min-height: 100dvh;
  padding: 16px 0 48px;
  color: var(--ink-title);
  background-color: var(--pink-bg);
  font-family: "Outfit", "PingFang SC", "Microsoft YaHei", -apple-system, sans-serif;
  overflow-x: hidden;
  -webkit-tap-highlight-color: transparent;
}

.collection-management *,
.collection-management *::before,
.collection-management *::after {
  box-sizing: border-box;
}

/* 静态樱花波点与柔光背景 */
.bg-pattern {
  position: fixed;
  inset: 0;
  background-image: radial-gradient(rgba(244, 91, 143, 0.16) 1.5px, transparent 1.5px);
  background-size: 20px 20px;
  z-index: 0;
  pointer-events: none;
}

.bg-glow {
  position: fixed;
  inset: 0;
  z-index: 0;
  pointer-events: none;
  background:
    radial-gradient(circle at 10% 8%, rgba(255, 179, 209, 0.42), transparent 42%),
    radial-gradient(circle at 90% 24%, rgba(214, 232, 255, 0.44), transparent 45%),
    radial-gradient(circle at 48% 92%, rgba(255, 194, 219, 0.36), transparent 48%);
}

/* 核心玻璃卡片 */
.glass-card {
  background: var(--glass-bg);
  border: 1.5px solid var(--glass-border);
  border-radius: 20px;
  box-shadow:
    var(--glass-shadow),
    inset 0 1px 0 rgba(255, 255, 255, 0.98);
  backdrop-filter: blur(14px) saturate(140%);
  -webkit-backdrop-filter: blur(14px) saturate(140%);
}

.toolbar-container,
.content-container {
  position: relative;
  z-index: 1;
  width: 92%;
  max-width: var(--maxw);
  margin-left: auto;
  margin-right: auto;
}

/* ─── 悬浮玻璃顶栏 ───────────────────────────────── */
.toolbar-container {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 16px;
  padding: 14px 20px;
}

.toolbar-left,
.toolbar-right,
.page-title,
.account-control {
  display: flex;
  align-items: center;
}

.toolbar-left {
  min-width: 0;
  gap: 12px;
}

.toolbar-right {
  flex: 0 1 auto;
  gap: 10px;
}

.page-title {
  min-width: 0;
  gap: 12px;
}

.back-home-btn {
  display: inline-flex;
  flex: 0 0 38px;
  align-items: center;
  justify-content: center;
  width: 38px;
  min-width: 38px;
  height: 38px;
  padding: 0;
  color: var(--pink) !important;
  background: rgba(255, 255, 255, 0.88) !important;
  border: 1px solid rgba(244, 91, 143, 0.28) !important;
  border-radius: 12px !important;
  transition: transform 0.15s ease, background 0.15s ease, border-color 0.15s ease;
}

.back-home-btn:hover,
.back-home-btn:focus-visible {
  transform: translateX(-2px);
  background: #fff !important;
  border-color: var(--pink) !important;
}

.title-icon {
  display: inline-flex;
  flex: 0 0 42px;
  align-items: center;
  justify-content: center;
  width: 42px;
  height: 42px;
  color: #fff;
  font-size: 20px;
  background: linear-gradient(135deg, #ff7aa8, #f45b8f);
  border-radius: 13px;
  box-shadow: 0 4px 12px rgba(244, 91, 143, 0.26);
}

.toolbar-title-copy {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 2px;
}

.title-text {
  color: var(--ink-title);
  font-size: 20px;
  font-weight: 800;
  line-height: 1.2;
  white-space: nowrap;
}

.title-subtitle {
  color: var(--ink-sub);
  font-size: 12px;
  font-weight: 600;
  line-height: 1.4;
  white-space: nowrap;
}

.account-control {
  gap: 8px;
  min-height: 38px;
  padding: 3px 6px 3px 12px;
  background: rgba(255, 255, 255, 0.86);
  border: 1px solid rgba(244, 91, 143, 0.25);
  border-radius: 12px;
}

.account-control-label {
  color: var(--ink-sub);
  font-size: 12px;
  font-weight: 700;
  white-space: nowrap;
}

.account-select {
  width: clamp(150px, 17vw, 230px);
  min-width: 150px;
}

.account-select :deep(.ant-select-selector) {
  border-color: transparent !important;
  background: transparent !important;
  box-shadow: none !important;
  font-weight: 700;
  color: var(--ink-title);
}

.refresh-btn {
  height: 38px;
  padding-inline: 16px;
  border-radius: 12px !important;
  font-weight: 700;
}

.collection-management :deep(.ant-btn) {
  border-radius: 11px;
  font-weight: 600;
}

.collection-management :deep(.ant-btn-primary:not(:disabled)) {
  color: #fff;
  background: linear-gradient(135deg, #ff7aa8, #f45b8f);
  border-color: var(--pink);
  box-shadow: 0 3px 10px rgba(244, 91, 143, 0.24);
}

.collection-management :deep(.ant-btn-primary:not(:disabled):hover),
.collection-management :deep(.ant-btn-primary:not(:disabled):focus-visible) {
  color: #fff;
  background: linear-gradient(135deg, #ff6499, #e8477f);
  border-color: #e8477f;
}

.collection-management :deep(.ant-input:focus),
.collection-management :deep(.ant-input-focused),
.collection-management :deep(.ant-input-number-focused),
.collection-management :deep(.ant-select-focused .ant-select-selector),
.collection-management :deep(.ant-tree-select-focused .ant-select-selector) {
  border-color: var(--pink) !important;
  box-shadow: 0 0 0 3px rgba(244, 91, 143, 0.14) !important;
}

.collection-management :deep(.ant-switch.ant-switch-checked) {
  background: var(--pink);
}

.collection-management :deep(.ant-checkbox-checked .ant-checkbox-inner) {
  background: var(--pink);
  border-color: var(--pink);
}

/* ─── 四宫格统计玻璃卡片 ───────────────────────────── */
.stats-cards {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
  margin-bottom: 16px;
}

.stat-card {
  position: relative;
  display: flex;
  align-items: center;
  min-width: 0;
  gap: 14px;
  padding: 16px 18px;
  overflow: hidden;
  color: var(--ink-title);
  font: inherit;
  text-align: left;
  cursor: pointer;
  border-top: 3px solid var(--card-accent, var(--pink));
  transition: transform 0.15s ease, background 0.15s ease, border-color 0.15s ease;
}

.stat-card-total { --card-accent: #f45b8f; --icon-bg: #fff0f6; --icon-color: #f45b8f; }
.stat-card-available { --card-accent: #22c55e; --icon-bg: #e2f7ec; --icon-color: #1f8a52; }
.stat-card-cooling { --card-accent: #f59e0b; --icon-bg: #fff7e6; --icon-color: #d46b08; }
.stat-card-material { --card-accent: #8b5cf6; --icon-bg: #f3e8ff; --icon-color: #7c3aed; }

.stat-card:hover {
  transform: translateY(-2px);
  background: rgba(255, 255, 255, 0.9);
}

.stat-card-active,
.stat-card-active:hover {
  background: rgba(255, 255, 255, 0.96) !important;
  border-color: var(--card-accent) !important;
  box-shadow: 0 8px 22px rgba(244, 91, 143, 0.16) !important;
  transform: translateY(-1px);
}

.stat-icon {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 44px;
  height: 44px;
  color: var(--icon-color);
  font-size: 20px;
  background: var(--icon-bg);
  border: 1px solid #fff;
  border-radius: 13px;
}

.stat-info {
  min-width: 0;
  flex: 1;
}

.stat-label {
  margin: 0 0 3px;
  color: var(--ink-sub);
  font-size: 12.5px;
  font-weight: 700;
}

.stat-value {
  margin: 0 0 2px;
  color: var(--ink-title);
  font-size: 26px;
  font-weight: 800;
  line-height: 1.15;
  font-variant-numeric: tabular-nums;
}

.stat-desc {
  color: var(--ink-sub);
  font-size: 11.5px;
  font-weight: 600;
}

.stat-card-indicator {
  position: absolute;
  top: 10px;
  right: 10px;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: var(--card-accent);
  color: #fff;
  font-size: 11px;
  display: grid;
  place-items: center;
}

/* ─── 标签页玻璃主面板 ─────────────────────────────── */
.tabs-container {
  overflow: hidden;
}

.tabs-container :deep(.ant-card-body) {
  padding: 0;
}

.tabs-container :deep(.ant-tabs-nav) {
  margin: 0;
  padding: 10px 20px 0;
  background: rgba(255, 255, 255, 0.55);
  border-bottom: 1.5px solid rgba(244, 91, 143, 0.16);
}

.tabs-container :deep(.ant-tabs-nav::before) {
  border-bottom: none;
}

.tabs-container :deep(.ant-tabs-tab) {
  margin: 0 18px 0 0;
  padding: 12px 6px 12px;
  color: var(--ink-sub);
  font-weight: 700;
  transition: color 0.15s ease;
}

.tabs-container :deep(.ant-tabs-tab:hover) {
  color: var(--pink);
}

.tabs-container :deep(.ant-tabs-tab-active .ant-tabs-tab-btn),
.tabs-container :deep(.ant-tabs-tab-active .tab-title) {
  color: var(--pink);
}

.tabs-container :deep(.ant-tabs-ink-bar) {
  height: 3px;
  background: linear-gradient(90deg, #ff7aa8, #f45b8f);
  border-radius: 999px;
}

.tabs-container :deep(.ant-tabs-content) {
  min-height: 420px;
  padding: 18px 20px 22px;
}

.tab-title {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: 14px;
}

.tab-icon {
  font-size: 15px;
}

.tab-toolbar {
  display: flex;
  justify-content: flex-end;
  margin-bottom: 16px;
  padding-bottom: 12px;
  border-bottom: 1px dashed rgba(244, 91, 143, 0.22);
}

/* ─── CD记录多维统计图面板 ─────────────────────────── */
.cd-chart-panel {
  margin-bottom: 14px;
  border-radius: 16px;
  background: rgba(255, 255, 255, 0.78);
  border: 1px solid rgba(244, 91, 143, 0.24);
  border-left: 3.5px solid var(--pink);
  overflow: hidden;
}

.cd-chart-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 14.5px;
  font-weight: 800;
  color: var(--ink-title);
}

.cd-chart-kpis {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 6px;
}

.kpi-pill {
  padding: 2px 9px;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 700;
}

.pill-route {
  background: #f3e8ff;
  color: #7c3aed;
  border: 1px solid #e9d5ff;
}

.pill-time {
  background: #fef3c7;
  color: #b45309;
  border: 1px solid #fde68a;
}

.pill-pickup {
  background: #e6fffb;
  color: #08979c;
  border: 1px solid #87e8de;
}

.pill-eff {
  background: #fff0f6;
  color: var(--pink);
  border: 1px solid rgba(244, 91, 143, 0.28);
}

.cd-chart-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
}

.cd-chart-hint {
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-sub);
}

.cd-chart-mode-tabs {
  display: inline-flex;
  padding: 3px;
  border-radius: 11px;
  background: rgba(255, 237, 244, 0.75);
  border: 1px solid rgba(244, 91, 143, 0.22);
}

.mode-tab-btn {
  height: 28px;
  padding: 0 11px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--ink-sub);
  font-size: 12px;
  font-weight: 700;
  cursor: pointer;
  transition: background 0.15s ease, color 0.15s ease;
}

.mode-tab-btn:hover:not(.active) {
  color: var(--pink);
  background: rgba(255, 255, 255, 0.8);
}

.mode-tab-btn.active {
  background: linear-gradient(135deg, #ff7aa8, #f45b8f);
  color: #fff;
  box-shadow: 0 2px 6px rgba(244, 91, 143, 0.24);
}

.cd-echarts-box {
  width: 100%;
  height: 280px;
}

/* ─── 折叠工具面板（料理 / 材料筛选 / 效率路线包） ─── */
.tree-actions {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  margin-bottom: 16px;
}

.cooking-route-panel,
.material-filter-panel,
.efficiency-package-panel {
  min-width: 0;
  border-radius: 16px;
  background: rgba(255, 255, 255, 0.72);
  border: 1px solid rgba(244, 91, 143, 0.22);
  overflow: hidden;
  transition: border-color 0.15s ease, background 0.15s ease;
}

.cooking-route-panel {
  border-left: 3.5px solid #f59e0b;
}

.material-filter-panel {
  border-left: 3.5px solid #3b82f6;
}

.efficiency-package-panel {
  grid-column: 1 / -1;
  border-left: 3.5px solid var(--pink);
}

.panel-toggle {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  min-height: 54px;
  gap: 12px;
  padding: 12px 16px;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  background: transparent;
  border: 0;
  transition: background 0.15s ease;
}

.panel-toggle:hover {
  background: rgba(255, 237, 244, 0.55);
}

.panel-toggle-copy {
  min-width: 0;
}

.panel-toggle-side {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}

.panel-toggle-icon {
  color: var(--ink-sub);
  font-size: 12px;
  transition: transform 0.18s ease;
}

.panel-toggle[aria-expanded="true"] .panel-toggle-icon {
  transform: rotate(180deg);
}

.panel-content {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 14px 16px 16px;
  border-top: 1px dashed rgba(244, 91, 143, 0.22);
  background: rgba(255, 255, 255, 0.45);
}

.cooking-route-title,
.panel-section-heading,
.efficiency-package-heading,
.route-list-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 14.5px;
  font-weight: 800;
  color: var(--ink-title);
}

.cooking-route-subtitle {
  display: block;
  margin-top: 3px;
  color: var(--ink-sub);
  font-size: 12px;
  font-weight: 600;
}

.panel-collapsed .cooking-route-subtitle {
  display: none;
}

.cooking-route-controls {
  display: grid;
  grid-template-columns: minmax(180px, 1fr) 140px auto;
  align-items: center;
  gap: 8px;
}

.cooking-recipe-select,
.cooking-servings-input,
.material-search {
  width: 100%;
}

.cooking-ingredient-preview,
.cooking-result-summary,
.cooking-result-items,
.material-filter-summary,
.material-route-chips,
.efficiency-package-summary,
.efficiency-range-controls,
.route-package-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.cooking-preview-label {
  color: var(--ink-body);
  font-size: 12.5px;
  font-weight: 700;
}

.cooking-route-result {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-top: 10px;
  border-top: 1px dashed rgba(244, 91, 143, 0.22);
}

.material-filter-controls {
  display: grid;
  grid-template-columns: minmax(190px, 1fr) auto auto auto auto;
  align-items: center;
  gap: 8px;
}

.material-empty-hint,
.material-more {
  color: var(--ink-sub);
  font-size: 12.5px;
}

.material-route-chip {
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
}

.efficiency-package-controls {
  display: grid;
  grid-template-columns: minmax(0, 1.2fr) minmax(340px, 0.8fr);
  gap: 12px;
  align-items: center;
}

.efficiency-field {
  display: flex;
  align-items: center;
  gap: 6px;
}

.efficiency-field-label,
.efficiency-unit,
.efficiency-range-divider {
  color: var(--ink-body);
  font-size: 12.5px;
  font-weight: 600;
  white-space: nowrap;
}

.efficiency-field :deep(.ant-input-number) {
  width: 108px;
}

.export-scope-select {
  flex: 1;
  min-width: 220px;
}

/* ─── 路线列表头部与悬浮批量操作条 ─────────────────── */
.route-list-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
  padding: 6px 4px 12px;
  border-bottom: 1px dashed rgba(244, 91, 143, 0.24);
}

.route-list-title > :first-child {
  color: var(--pink);
}

.route-list-meta {
  color: var(--ink-sub);
  font-size: 12px;
  font-weight: 700;
  white-space: nowrap;
}

.route-list-tools,
.route-selection-bar,
.route-selection-count,
.route-selection-actions {
  display: flex;
  align-items: center;
}

.route-list-tools {
  justify-content: flex-end;
  gap: 8px;
}

.route-sort-select {
  min-width: 124px;
}

.route-selection-bar {
  position: sticky;
  z-index: 12;
  top: 10px;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
  padding: 10px 14px;
  color: var(--ink-title);
  background: rgba(255, 245, 250, 0.94);
  border: 1.5px solid rgba(244, 91, 143, 0.42);
  border-radius: 14px;
  box-shadow: 0 8px 24px rgba(244, 91, 143, 0.16);
  backdrop-filter: blur(12px);
}

.route-selection-count,
.route-selection-actions {
  gap: 8px;
}

.route-selection-count {
  flex: 0 0 auto;
  font-size: 13px;
  font-weight: 700;
  color: var(--pink);
}

.route-selection-count strong {
  font-size: 16px;
}

.route-selection-actions {
  justify-content: flex-end;
  flex-wrap: wrap;
}

.selection-bar-enter-active,
.selection-bar-leave-active {
  transition: opacity 0.15s ease, transform 0.15s ease;
}

.selection-bar-enter-from,
.selection-bar-leave-to {
  opacity: 0;
  transform: translateY(-6px);
}

/* ─── 采集目录树节点卡片 ───────────────────────────── */
.collection-tree {
  background: transparent;
  min-width: 100%;
}

:deep(.ant-tree-treenode) {
  padding: 4px 0;
}

:deep(.ant-tree-node-content-wrapper) {
  flex: 1;
  min-width: 0;
  padding: 0 !important;
  line-height: 1.3;
}

:deep(.ant-tree-node-content-wrapper:hover) {
  background: transparent !important;
}

:deep(.ant-tree-title) {
  width: 100%;
}

:deep(.ant-tree-switcher) {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  color: var(--pink);
}

:deep(.ant-tree-indent-unit) {
  width: 22px;
}

.tree-node-wrapper {
  width: 100%;
  max-width: 100%;
}

.node-main {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px 14px;
  color: var(--ink-title);
  background: rgba(255, 255, 255, 0.88);
  border: 1px solid rgba(244, 91, 143, 0.2);
  border-left: 3.5px solid rgba(244, 91, 143, 0.45);
  border-radius: 14px;
  transition: background-color 0.15s ease, border-color 0.15s ease;
}

.tree-node-wrapper:hover .node-main {
  background: #fff;
  border-color: rgba(244, 91, 143, 0.42);
}

.node-type-folder .node-main {
  background: linear-gradient(145deg, rgba(255, 245, 250, 0.92), rgba(255, 255, 255, 0.9));
  border-left-color: var(--pink);
}

.node-type-folder .node-title {
  color: var(--ink-title);
  font-size: 15px;
  font-weight: 800;
}

.folder-material-query-title {
  cursor: pointer;
}

.folder-material-query-title:hover {
  color: var(--pink);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.node-material-hit .node-main {
  background: rgba(242, 253, 246, 0.94);
  border-left-color: #22c55e;
}

.node-route-disabled .node-main {
  background: rgba(255, 244, 246, 0.85);
  border-left-color: #e11d48;
  opacity: 0.85;
}

.node-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.route-title-with-check {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex: 1;
}

.node-title {
  font-size: 14px;
  font-weight: 700;
  color: var(--ink-title);
  flex: 1;
  word-break: break-all;
  line-height: 1.4;
}

.node-actions,
.file-node-badges {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  flex-wrap: wrap;
}

.children-count-badge,
.avg-duration-badge,
.folder-duration-badge,
.folder-remaining-duration-badge,
.folder-run-duration-badge,
.countdown-badge,
.material-hit-badge {
  padding: 2px 9px;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 700;
  white-space: nowrap;
}

.children-count-badge {
  color: var(--pink);
  background: rgba(244, 91, 143, 0.12);
  border: 1px solid rgba(244, 91, 143, 0.25);
}

.folder-duration-badge {
  color: #b45309;
  background: #fef3c7;
  border: 1px solid #fde68a;
}

.folder-remaining-duration-badge {
  color: #7c3aed;
  background: #f3e8ff;
  border: 1px solid #e9d5ff;
}

.folder-run-duration-badge,
.avg-duration-badge {
  color: #0e7490;
  background: #ecfeff;
  border: 1px solid #cffafe;
}

.countdown-available,
.material-hit-badge {
  color: #1f8a52;
  background: #e2f7ec;
  border: 1px solid rgba(31, 138, 82, 0.25);
}

.countdown-soon {
  color: #cf1322;
  background: #fff1f0;
  border: 1px solid #ffa39e;
}

.countdown-today {
  color: #d46b08;
  background: #fff7e6;
  border: 1px solid #ffd591;
}

.countdown-long {
  color: var(--pink);
  background: #fff0f6;
  border: 1px solid rgba(244, 91, 143, 0.25);
}

.file-info-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  padding-top: 8px;
  border-top: 1px dashed rgba(244, 91, 143, 0.18);
  flex-wrap: wrap;
}

.file-info-left {
  display: flex;
  flex-direction: column;
  gap: 6px;
  flex: 1;
  min-width: 0;
}

.cd-time-info,
.latest-collect {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.cd-time-label,
.latest-label {
  font-size: 12px;
  color: var(--ink-sub);
  font-weight: 700;
}

.cd-time-value {
  font-size: 12px;
  color: var(--ink-body);
  font-weight: 700;
  background: rgba(255, 237, 244, 0.8);
  border: 1px solid rgba(244, 91, 143, 0.2);
  padding: 1px 8px;
  border-radius: 8px;
}

.no-history-hint {
  font-size: 12px;
  color: #b59aa7;
  font-style: italic;
}

.item-mini-tag,
.efficiency-tag {
  font-size: 11.5px;
  margin: 0;
  border-radius: 8px;
}

.file-info-right {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
  flex-wrap: wrap;
}

.status-tag {
  font-weight: 700;
  border-radius: 999px;
  margin: 0;
}

.tree-node-icon {
  font-size: 17px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
}

/* ─── 拾取记录时间线 ───────────────────────────────── */
.pickup-timeline {
  margin-top: 14px;
}

.pickup-timeline :deep(.ant-timeline-item-tail) {
  border-inline-start-color: rgba(244, 91, 143, 0.3);
}

.timeline-dot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  font-size: 14px;
  background: #fff0f6;
  border: 1.5px solid rgba(244, 91, 143, 0.4);
  border-radius: 50%;
}

.pickup-record {
  margin-left: 14px;
  padding: 16px 18px;
  background: rgba(255, 255, 255, 0.88);
  border: 1px solid rgba(244, 91, 143, 0.22);
  border-left: 4px solid var(--pink);
  border-radius: 16px;
  transition: transform 0.15s ease, background 0.15s ease;
}

.pickup-record:hover {
  transform: translateY(-2px);
  background: #fff;
}

.pickup-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.pickup-date {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
  font-weight: 800;
  color: var(--ink-title);
}

.pickup-stats {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 10px;
  margin-bottom: 14px;
  padding: 10px 14px;
  background: rgba(255, 237, 244, 0.65);
  border: 1px solid rgba(244, 91, 143, 0.18);
  border-radius: 12px;
}

.stat-item {
  display: flex;
  align-items: center;
  gap: 6px;
}

.stat-item .stat-label {
  margin: 0;
  font-size: 12.5px;
  color: var(--ink-sub);
}

.stat-item .stat-value {
  margin: 0;
  font-size: 14.5px;
  color: var(--pink);
  font-weight: 800;
}

.pickup-category {
  display: block;
  width: 100%;
  margin-bottom: 8px;
}

.category-label {
  display: inline-block;
  min-width: 72px;
  margin-right: 8px;
  font-weight: 700;
  color: var(--ink-title);
}

.pickup-tag-wrap {
  display: inline-block;
  margin-right: 6px;
  margin-bottom: 6px;
}

.pickup-item-tag {
  font-size: 12.5px;
  padding: 3px 10px;
  border-radius: 999px;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-weight: 600;
  margin: 0;
}

/* ─── 黑名单管理 ───────────────────────────────────── */
.blacklist-management {
  min-height: 360px;
}

.blacklist-warning {
  margin-bottom: 14px;
  border-radius: 12px;
}

.blacklist-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
  padding-bottom: 14px;
  border-bottom: 1px dashed rgba(244, 91, 143, 0.22);
}

.blacklist-filters {
  min-width: 0;
  flex: 1;
  display: flex;
  align-items: center;
  gap: 10px;
}

.blacklist-account-select {
  width: min(240px, 40%);
}

.blacklist-search {
  width: min(400px, 60%);
}

.blacklist-actions,
.blacklist-name-cell {
  display: flex;
  align-items: center;
}

.blacklist-actions {
  justify-content: flex-end;
  gap: 8px;
}

.blacklist-icon-button {
  width: 32px;
  min-width: 32px;
  height: 32px;
  padding: 0;
}

.blacklist-name-cell {
  min-width: 0;
  gap: 10px;
}

.blacklist-name-icon {
  flex: 0 0 auto;
  color: #cf1322;
}

.blacklist-name {
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--ink-title);
  font-weight: 600;
}

.blacklist-table :deep(table) {
  border: 1px solid rgba(244, 91, 143, 0.2) !important;
  border-radius: 14px !important;
  overflow: hidden;
}

.blacklist-table :deep(th) {
  color: var(--ink-title) !important;
  font-weight: 800 !important;
  background: rgba(255, 237, 244, 0.85) !important;
  border-bottom: 1px solid rgba(244, 91, 143, 0.22) !important;
}

.blacklist-table :deep(td) {
  color: var(--ink-body) !important;
  background: rgba(255, 255, 255, 0.85) !important;
  border-bottom: 1px solid rgba(244, 91, 143, 0.1) !important;
}

.blacklist-table :deep(.ant-table-tbody > tr:hover > td) {
  background: #fff !important;
}

.blacklist-empty {
  padding: 64px 16px;
}

/* ─── 空状态 ───────────────────────────────────────── */
.empty-state {
  text-align: center;
  padding: 64px 20px;
}

.empty-icon {
  font-size: 52px;
  margin-bottom: 12px;
  opacity: 0.7;
}

.empty-text {
  font-size: 16px;
  color: var(--ink-title);
  font-weight: 800;
  margin-bottom: 6px;
}

.empty-hint {
  font-size: 13px;
  color: var(--ink-sub);
}

/* ─── 弹窗内部样式 ─────────────────────────────────── */
.modal-title {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--ink-title);
  font-size: 17px;
  font-weight: 800;
}

.history-content {
  max-height: 70vh;
  overflow-y: auto;
}

.file-info-header {
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
  padding: 12px 14px;
  background: rgba(255, 255, 255, 0.85);
  border: 1px solid rgba(244, 91, 143, 0.22);
  border-radius: 13px;
}

.file-info-item {
  display: flex;
  align-items: center;
  gap: 6px;
}

.info-label {
  font-weight: 700;
  color: var(--ink-sub);
  font-size: 13px;
}

.info-value {
  color: var(--ink-title);
  font-size: 13px;
  font-weight: 700;
}

.stats-summary {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.stats-summary .stat-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  padding: 14px;
  background: rgba(255, 255, 255, 0.88);
  border: 1px solid rgba(244, 91, 143, 0.22);
  border-radius: 14px;
  cursor: default;
}

.stats-summary .stat-card:hover {
  transform: none;
}

.history-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.history-item {
  background: rgba(255, 255, 255, 0.88);
  border: 1px solid rgba(244, 91, 143, 0.2);
  border-radius: 14px;
  padding: 12px 14px;
}

.history-item-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 10px;
  padding-bottom: 8px;
  border-bottom: 1px dashed rgba(244, 91, 143, 0.2);
}

.history-index {
  font-size: 13px;
  font-weight: 800;
  color: var(--pink);
  background: #fff0f6;
  padding: 2px 10px;
  border-radius: 999px;
}

.history-duration {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12.5px;
  color: #1f8a52;
  font-weight: 700;
  background: #e2f7ec;
  padding: 2px 10px;
  border-radius: 999px;
}

.history-item-body {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.items-label {
  font-size: 12.5px;
  color: var(--ink-sub);
  font-weight: 700;
}

.history-category-row {
  margin-bottom: 6px;
}

.item-tag {
  font-size: 12px;
  padding: 2px 9px;
  border-radius: 999px;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-weight: 600;
}

.material-ai-content {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.material-ai-header {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.material-ai-answer {
  min-height: 220px;
  max-height: 58vh;
  overflow: auto;
  padding: 14px;
  background: rgba(255, 255, 255, 0.88);
  border: 1px solid rgba(244, 91, 143, 0.22);
  border-radius: 14px;
}

.material-ai-answer pre {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-word;
  font-family: inherit;
  line-height: 1.7;
  color: var(--ink-title);
}

.create-folder-content {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.create-folder-target {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  background: rgba(255, 255, 255, 0.85);
  border: 1px solid rgba(244, 91, 143, 0.22);
  border-radius: 12px;
}

.create-folder-label {
  flex-shrink: 0;
  color: var(--ink-sub);
  font-weight: 700;
}

.create-folder-value {
  color: var(--ink-title);
  font-weight: 700;
  word-break: break-all;
}

.create-script-search-input {
  margin-bottom: 8px;
}

.create-script-search-results {
  max-height: 240px;
  overflow-y: auto;
  border: 1px solid rgba(244, 91, 143, 0.22);
  border-radius: 12px;
  background: #fff;
  margin-bottom: 8px;
}

.create-script-search-item {
  padding: 7px 12px;
  font-size: 13px;
  color: var(--ink-body);
  cursor: pointer;
  word-break: break-all;
  transition: background 0.15s;
}

.create-script-search-item:hover,
.create-script-search-item.is-selected {
  color: var(--pink);
  background: #fff0f6;
  font-weight: 700;
}

.create-script-search-more,
.create-script-search-empty {
  padding: 8px 12px;
  font-size: 12px;
  color: var(--ink-sub);
  text-align: center;
}

.create-script-search-tip {
  margin: 8px 0 0;
  color: var(--ink-sub);
  font-size: 12px;
  line-height: 1.5;
}

.route-package-import-content {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.route-package-import-field {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.route-package-import-label {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--ink-title);
  font-weight: 700;
}

.route-package-file-picker {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.selected-package-file {
  display: inline-flex;
  align-items: center;
  min-width: 0;
  max-width: 100%;
  gap: 4px;
  padding: 3px 6px 3px 10px;
  background: #fff;
  border: 1px solid rgba(244, 91, 143, 0.28);
  border-radius: 10px;
}

.selected-package-name {
  max-width: 300px;
  overflow: hidden;
  color: var(--ink-body);
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* ─── 平板适配 (≤ 1100px) ───────────────────────── */
@media (max-width: 1100px) {
  .tree-actions {
    grid-template-columns: 1fr;
  }

  .efficiency-package-panel {
    grid-column: auto;
  }

  .efficiency-package-controls {
    grid-template-columns: 1fr;
  }

  .stats-cards {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

/* ─── 手机端适配 (≤ 768px) ───────────────────────── */
@media (max-width: 768px) {
  .collection-management {
    padding: 10px 0 36px;
  }

  .toolbar-container,
  .content-container {
    width: 94%;
  }

  .toolbar-container {
    flex-direction: column;
    align-items: stretch;
    gap: 10px;
    padding: 12px 14px;
    border-radius: 18px;
    margin-bottom: 12px;
  }

  .toolbar-right {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 8px;
  }

  .account-control {
    min-width: 0;
  }

  .account-select {
    width: 100% !important;
    min-width: 0;
  }

  .refresh-btn {
    min-width: 104px;
  }

  .stats-cards {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
    margin-bottom: 12px;
  }

  .stat-card {
    padding: 12px;
    gap: 10px;
    border-radius: 16px;
  }

  .stat-icon {
    width: 38px;
    height: 38px;
    font-size: 18px;
    border-radius: 11px;
  }

  .stat-value {
    font-size: 22px;
  }

  .tabs-container {
    border-radius: 18px;
  }

  .tabs-container :deep(.ant-tabs-nav) {
    padding: 6px 12px 0;
  }

  .tabs-container :deep(.ant-tabs-tab) {
    margin-right: 14px;
    padding: 10px 2px;
  }

  .tabs-container :deep(.ant-tabs-content) {
    padding: 12px;
  }

  .panel-toggle {
    min-height: 48px;
    padding: 10px 12px;
  }

  .panel-content {
    padding: 12px;
  }

  .cd-chart-mode-tabs {
    width: 100%;
  }

  .mode-tab-btn {
    flex: 1;
  }

  .cd-echarts-box {
    height: 235px;
  }

  .cooking-route-controls,
  .material-filter-controls {
    display: flex;
    flex-direction: column;
    align-items: stretch;
  }

  .efficiency-field {
    flex: 1 1 calc(50% - 16px);
  }

  .efficiency-field :deep(.ant-input-number) {
    width: 100%;
  }

  .export-scope-select {
    flex-basis: 100%;
    width: 100%;
  }

  .export-package-btn,
  .import-package-btn {
    flex: 1 1 140px;
  }

  :deep(.ant-tree-indent-unit) {
    width: 12px !important;
  }

  :deep(.ant-tree-switcher) {
    width: 22px;
  }

  .node-main {
    padding: 10px;
    border-radius: 12px;
  }

  .node-header {
    flex-direction: column;
    align-items: flex-start;
    gap: 6px;
  }

  .node-actions,
  .file-node-badges {
    width: 100%;
    justify-content: flex-start;
  }

  .file-info-row {
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
  }

  .file-info-right {
    width: 100%;
  }

  .pickup-record {
    margin-left: 8px;
    padding: 12px;
  }

  .pickup-stats {
    grid-template-columns: 1fr;
    gap: 6px;
  }

  .blacklist-toolbar,
  .blacklist-filters {
    flex-direction: column;
    align-items: stretch;
  }

  .blacklist-account-select,
  .blacklist-search {
    width: 100%;
  }
}

@media (max-width: 480px) {
  .title-subtitle {
    display: none;
  }

  .route-list-header {
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
  }

  .route-list-tools {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    width: 100%;
  }

  .route-list-meta {
    grid-column: 1 / -1;
  }

  .route-sort-select {
    width: 100%;
    min-width: 0;
  }

  .route-selection-bar {
    position: fixed;
    z-index: 100;
    right: 10px;
    bottom: max(10px, env(safe-area-inset-bottom));
    left: 10px;
    top: auto;
    flex-direction: column;
    align-items: stretch;
    gap: 8px;
    margin: 0;
    padding: 10px;
  }

  .route-selection-count {
    justify-content: space-between;
  }

  .route-selection-actions {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 6px;
  }

  .route-selection-actions :deep(.ant-btn) {
    min-width: 0;
    padding-inline: 4px;
  }

  .has-route-selection {
    padding-bottom: 156px;
  }

  .node-actions :deep(.ant-btn),
  .file-info-right :deep(.ant-btn) {
    flex: 1 1 calc(50% - 4px);
    min-width: 0;
  }

  .stats-summary {
    grid-template-columns: 1fr;
  }
}
</style>

<style>
/* 全局玻璃弹窗与级联选择器美化 */
.collection-glass-modal .ant-modal-content {
  border-radius: 22px !important;
  border: 1.5px solid rgba(255, 255, 255, 0.95) !important;
  background: linear-gradient(160deg, rgba(255, 251, 253, 0.96), rgba(255, 240, 246, 0.94)) !important;
  box-shadow: 0 20px 48px rgba(54, 34, 44, 0.18) !important;
  backdrop-filter: blur(16px);
}

.collection-glass-modal .ant-modal-header {
  background: transparent !important;
  border-bottom: 1px solid rgba(244, 91, 143, 0.2) !important;
}

.collection-glass-modal .ant-modal-title {
  color: #36222c !important;
  font-weight: 800 !important;
}

.collection-glass-modal .ant-btn-primary:not(:disabled) {
  border-color: #f45b8f !important;
  background: linear-gradient(135deg, #ff7aa8, #f45b8f) !important;
}

.create-script-cascader-popup .ant-cascader-menu {
  min-width: 260px;
  min-height: 350px;
  max-height: 680px;
}

.create-script-cascader-popup .ant-cascader-menu-item {
  white-space: nowrap;
  padding-right: 24px;
}

@media (max-width: 768px) {
  .create-script-cascader-popup .ant-cascader-menus {
    max-width: 94vw;
    overflow-x: auto;
  }
  .create-script-cascader-popup .ant-cascader-menu {
    min-width: 180px;
    max-width: 42vw;
    max-height: 72vh;
  }
  .create-script-cascader-popup .ant-cascader-menu-item {
    white-space: normal;
    word-break: break-all;
    padding-right: 12px;
  }
}

@media (max-width: 480px) {
  .create-script-cascader-popup .ant-cascader-menus {
    max-width: 96vw;
  }
  .create-script-cascader-popup .ant-cascader-menu {
    min-width: 140px;
    max-width: 45vw;
    max-height: 75vh;
  }
}
</style>

<style>
/* 暗夜主题统一采集管理及专属弹窗令牌，保留原布局和默认粉色主题。 */
html[data-theme="dark"] :is(.collection-management, .collection-glass-modal) {
  --pink: var(--abgi-accent, #1668dc);
  --pink-soft: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22));
  --pink-bg: var(--abgi-bg, #141c30);
  --ink-title: var(--abgi-text, #e3e9f6);
  --ink-body: var(--abgi-text, #e3e9f6);
  --ink-sub: var(--abgi-text-secondary, #93a2c3);
  --glass-bg: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  --glass-border: var(--abgi-border, rgba(160, 185, 235, 0.22));
  --glass-shadow: var(--abgi-shadow);
  color: var(--abgi-text, #e3e9f6);
  color-scheme: dark;
}
html[data-theme="dark"] .collection-management { background: var(--abgi-bg-gradient, #141c30); }
html[data-theme="dark"] .collection-management :is(.bg-pattern, .bg-glow) { background: none; }
html[data-theme="dark"] .collection-management :is(.glass-card, .stat-card, .stat-card:hover, .cd-chart-panel, .cooking-route-panel, .material-filter-panel, .efficiency-package-panel, .node-main, .node-type-folder .node-main, .node-material-hit .node-main, .node-route-disabled .node-main, .pickup-record, .pickup-record:hover) {
  color: var(--abgi-text, #e3e9f6);
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  box-shadow: var(--abgi-shadow);
  backdrop-filter: blur(12px);
}
html[data-theme="dark"] .collection-management :is(.stat-card-total, .stat-card-available, .stat-card-cooling, .stat-card-material) {
  --card-accent: var(--abgi-accent-text, #7fb2ff);
  --icon-bg: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  --icon-color: var(--abgi-accent-text, #7fb2ff);
}
html[data-theme="dark"] .collection-management :is(.stat-card-active, .tree-node-wrapper:hover .node-main) { border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)); box-shadow: none; }
html[data-theme="dark"] .collection-management :is(.title-icon, .stat-icon, .stat-card-indicator, .account-control, .cd-chart-mode-tabs, .panel-content, .route-selection-bar, .pickup-stats, .timeline-dot) {
  color: var(--abgi-text, #e3e9f6);
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  box-shadow: none;
}
html[data-theme="dark"] .collection-management :is(.stat-value, .stat-item .stat-value, .route-selection-count, .blacklist-name-icon) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .collection-management .stat-card-indicator { background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)); }
html[data-theme="dark"] .collection-management :is(.panel-toggle:hover, .mode-tab-btn:hover:not(.active), .mode-tab-btn.active) { color: var(--abgi-text, #e3e9f6); background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)); box-shadow: none; }
html[data-theme="dark"] .collection-management :is(.back-home-btn, .back-home-btn:hover, .back-home-btn:focus-visible) { color: var(--abgi-text, #e3e9f6) !important; border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important; background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)) !important; box-shadow: none; }
html[data-theme="dark"] .collection-management :is(.tab-toolbar, .cooking-route-result, .route-list-header, .file-info-row, .blacklist-toolbar, .ant-timeline-item-tail) { border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)); }
html[data-theme="dark"] .collection-management .ant-timeline-item-tail { border-inline-start-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); }
html[data-theme="dark"] .collection-management .tabs-container .ant-tabs-nav { border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)); background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); }
html[data-theme="dark"] .collection-management .tabs-container .ant-tabs-ink-bar { background: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .collection-management :is(.no-history-hint, .ant-tabs-tab, .ant-empty-description) { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .collection-management :is(.collection-tree, .ant-tree-node-content-wrapper) { color: var(--abgi-text, #e3e9f6); background: transparent; }
html[data-theme="dark"] .collection-management :is(.kpi-pill, .children-count-badge, .avg-duration-badge, .folder-duration-badge, .folder-remaining-duration-badge, .folder-run-duration-badge, .countdown-badge, .material-hit-badge, .cd-time-value) {
  color: var(--abgi-text, #e3e9f6);
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
}
/* 控件、状态标签和表格覆盖组件内的浅色背景，不影响其他页面。 */
html[data-theme="dark"] :is(.collection-management, .collection-glass-modal) :is(.ant-btn, .ant-select-selector, .ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-input-number-handler-wrap, .ant-picker, .ant-alert) {
  color: var(--abgi-text, #e3e9f6) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] :is(.collection-management, .collection-glass-modal) :is(.ant-btn-primary:not(:disabled), .ant-btn-primary:not(:disabled):hover, .ant-btn-primary:not(:disabled):focus-visible) { color: var(--abgi-text, #e3e9f6) !important; border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important; background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)) !important; box-shadow: none !important; }
html[data-theme="dark"] :is(.collection-management, .collection-glass-modal) :is(.ant-input:focus, .ant-input-focused, .ant-input-number-focused, .ant-select-focused .ant-select-selector, .ant-tree-select-focused .ant-select-selector) { border-color: var(--abgi-accent, #1668dc) !important; box-shadow: none !important; }
html[data-theme="dark"] :is(.collection-management, .collection-glass-modal) :is(.ant-select-selection-item, .ant-select-arrow, .ant-input-number-input, .ant-alert-message, .ant-alert-description, .ant-checkbox-wrapper, .ant-radio-wrapper) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] :is(.collection-management, .collection-glass-modal) :is(.ant-input::placeholder, .ant-select-selection-placeholder, .ant-input-number-input::placeholder) { color: var(--abgi-text-muted, #6f81a8); }
html[data-theme="dark"] :is(.collection-management, .collection-glass-modal) :is(.ant-tag, .item-mini-tag, .efficiency-tag, .status-tag, .pickup-item-tag, .item-tag) { color: var(--abgi-text, #e3e9f6) !important; border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important; background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important; }
html[data-theme="dark"] :is(.collection-management, .collection-glass-modal) :is(.ant-checkbox-inner, .ant-radio-inner, .ant-switch) { border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); }
html[data-theme="dark"] :is(.collection-management, .collection-glass-modal) :is(.ant-checkbox-checked .ant-checkbox-inner, .ant-radio-checked .ant-radio-inner, .ant-switch-checked) { border-color: var(--abgi-text-secondary, #93a2c3); background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)); }
html[data-theme="dark"] .collection-management :is(.ant-table, .ant-table-container, .blacklist-table table, .blacklist-table td) { color: var(--abgi-text, #e3e9f6) !important; border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)) !important; background: var(--abgi-surface, rgba(34, 48, 82, 0.52)) !important; }
html[data-theme="dark"] .collection-management :is(.blacklist-table th, .blacklist-table .ant-table-tbody > tr:hover > td) { color: var(--abgi-text, #e3e9f6) !important; border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important; background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)) !important; }
html[data-theme="dark"] .collection-management :is(.ant-pagination-item, .ant-pagination-prev .ant-pagination-item-link, .ant-pagination-next .ant-pagination-item-link) { color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); }
html[data-theme="dark"] .collection-management :is(.ant-pagination-item a, .ant-pagination-item-link) { color: var(--abgi-text, #e3e9f6); }
/* 专属弹窗与级联菜单在 body 下挂载，使用各自根类保持覆盖范围。 */
html[data-theme="dark"] .collection-glass-modal .ant-modal-content { color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important; background: var(--abgi-surface-solid, #1b2540) !important; box-shadow: var(--abgi-shadow) !important; }
html[data-theme="dark"] .collection-glass-modal .ant-modal-header { border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)) !important; background: var(--abgi-surface-solid, #1b2540) !important; }
html[data-theme="dark"] .collection-glass-modal :is(.ant-modal-title, .ant-modal-close) { color: var(--abgi-text, #e3e9f6) !important; }
html[data-theme="dark"] .collection-glass-modal :is(.file-info-header, .stats-summary .stat-card, .history-item, .material-ai-answer, .create-folder-target, .create-script-search-results, .selected-package-file) { color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); box-shadow: none; }
html[data-theme="dark"] .collection-glass-modal :is(.history-index, .history-duration, .create-script-search-item:hover, .create-script-search-item.is-selected) { color: var(--abgi-text, #e3e9f6); background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)); }
html[data-theme="dark"] .collection-glass-modal .history-item-header { border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); }
html[data-theme="dark"] .collection-glass-modal :is(.modal-title, .info-value, .stat-value, .material-ai-answer pre, .create-folder-value, .create-script-search-item, .route-package-import-label, .selected-package-name) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .collection-glass-modal :is(.info-label, .stat-label, .stat-desc, .items-label, .create-folder-label, .create-script-search-more, .create-script-search-empty, .create-script-search-tip) { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .create-script-cascader-popup :is(.ant-cascader-menus, .ant-cascader-menu) { color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); background: var(--abgi-surface-solid, #1b2540); }
html[data-theme="dark"] .create-script-cascader-popup :is(.ant-cascader-menu-item-active, .ant-cascader-menu-item:hover, .ant-cascader-menu-item-expand) { color: var(--abgi-text, #e3e9f6); background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)); }

/* 输入、主按钮和激活态独立着色，避免共用控件规则覆盖蓝色反馈。 */
html[data-theme="dark"] :is(.collection-management, .collection-glass-modal) :is(.ant-select-selector, .ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-input-number-handler-wrap, .ant-picker) { background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important; border-color: var(--abgi-field-border, #3a4f7e) !important; }
html[data-theme="dark"] :is(.collection-management, .collection-glass-modal) :is(.ant-btn-primary:not(:disabled), .ant-btn-primary:not(:disabled):hover, .ant-btn-primary:not(:disabled):focus-visible) { color: var(--abgi-text, #e3e9f6) !important; border-color: var(--abgi-accent, #1668dc) !important; background: var(--abgi-accent, #1668dc) !important; }
html[data-theme="dark"] .collection-management :is(.stat-card-active, .mode-tab-btn.active) { color: var(--abgi-accent-text, #7fb2ff); background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); border-color: var(--abgi-accent, #1668dc); }
html[data-theme="dark"] .collection-management :is(.stat-card-indicator, .tabs-container .ant-tabs-ink-bar) { background: var(--abgi-accent, #1668dc); }
html[data-theme="dark"] :is(.collection-management, .collection-glass-modal) :is(.ant-checkbox-checked .ant-checkbox-inner, .ant-radio-checked .ant-radio-inner, .ant-switch-checked) { background: var(--abgi-accent, #1668dc); border-color: var(--abgi-accent, #1668dc); }
html[data-theme="dark"] .collection-management .ant-pagination-item-active { border-color: var(--abgi-accent, #1668dc); }
html[data-theme="dark"] .collection-management .ant-pagination-item-active a { color: var(--abgi-accent-text, #7fb2ff); }
html[data-theme="dark"] .create-script-cascader-popup .ant-cascader-menu-item-active { color: var(--abgi-accent-text, #7fb2ff); background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); }
</style>
