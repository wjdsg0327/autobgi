<template>
  <main class="fishing-page">
    <!-- 轻量静态樱花波点与柔光背景（无持续重绘动画，滚动与切换更流畅） -->
    <div class="bg-pattern" aria-hidden="true"></div>
    <div class="bg-glow" aria-hidden="true"></div>

    <!-- 悬浮玻璃顶栏 -->
    <header class="fishing-header glass-card">
      <div class="heading-row">
        <button class="back-btn" type="button" @click="router.push('/')">
          <span>←</span>
          <span>首页</span>
        </button>
        <div class="title-block">
          <div class="eyebrow">TEYVAT · FISHING</div>
          <h1>
            <span>🎣 提瓦特自动钓鱼 ✨</span>
            <span v-if="dashboard" class="pill-chip">脚本 {{ dashboard.version || '版本未知' }}</span>
          </h1>
          <p>查看钓点昼夜记录，筛选目标鱼类并安排下一次垂钓。</p>
        </div>
      </div>

      <div v-if="dashboard?.diagnostics" class="header-meta">
        <span class="meta-pill">📍 {{ dashboard.diagnostics.pointCount }} 个点位</span>
        <span class="meta-pill">🧩 {{ dashboard.diagnostics.pointFormat }}</span>
      </div>
    </header>

    <a-tabs v-model:activeKey="activeTab" class="fishing-tabs">
      <!-- ==================== 页签 1：钓鱼看板 ==================== -->
      <a-tab-pane key="dashboard" tab="🎣 钓鱼看板">
        <!-- 记录标识与操作玻璃栏 -->
        <section class="glass-card panel toolbar">
          <div class="profile-control">
            <label for="fishing-profile">记录标识</label>
            <a-select
              id="fishing-profile"
              :value="selectedProfile || undefined"
              :options="profileOptions"
              placeholder="暂无记录标识"
              show-search
              option-filter-prop="label"
              :disabled="!dashboard?.profiles?.length"
              @change="changeProfile"
            />
          </div>

          <div class="toolbar-end">
            <span v-if="dashboard" class="muted">
              当前：{{ dashboard.profile || '暂无记录' }} · {{ dashboard.timezone }}
            </span>
            <a-button :loading="archiveMutating" :disabled="!dashboard?.profile" @click="backupArchive">
              备份记录
            </a-button>
            <a-button danger :loading="archiveMutating" :disabled="!dashboard?.profile" @click="resetProfileArchive">
              清除当前标识
            </a-button>
            <a-button class="refresh-btn" :loading="dashboardLoading" @click="refreshDashboard()">
              刷新记录
            </a-button>
          </div>
        </section>

        <a-alert
          v-if="dashboardError"
          class="notice"
          type="error"
          show-icon
          :message="dashboardError"
          :description="dashboard ? '已保留上次成功读取的数据，可点击刷新重试。' : '请确认已在 ABGI 中配置 BetterGI 目录，并安装 AutoFishingTeyvat 脚本后重试。'"
        />
        <a-alert
          v-for="(warning, index) in dashboard?.warnings || []"
          :key="index"
          class="notice"
          type="warning"
          show-icon
          :message="warning"
        />

        <div v-if="!dashboard && dashboardLoading" class="initial-loading glass-card">
          <a-spin tip="正在读取钓点与记录…" />
        </div>

        <template v-if="dashboard">
          <!-- 四宫格总览玻璃卡片 -->
          <section class="summary-grid">
            <article
              v-for="card in summaryCards"
              :key="card.key"
              class="summary-card glass-card"
              :style="{ '--accent': card.color }"
            >
              <div class="card-top">
                <em class="card-icon">{{ card.icon }}</em>
                <span>{{ card.label }}</span>
              </div>
              <strong>{{ summary[card.key] }}</strong>
              <small>{{ card.hint }}</small>
            </article>
          </section>

          <!-- 脚本诊断玻璃卡片 -->
          <section v-if="dashboard.diagnostics" class="glass-card panel diagnostics-panel">
            <div class="section-heading">
              <div>
                <h2>🩺 脚本诊断</h2>
                <p>看板只读取 BetterGI 目录中的脚本清单、main.js 和 archive.json。</p>
              </div>
              <span class="pill-chip pill-ok">解析正常</span>
            </div>
            <div class="diagnostics-grid">
              <div class="diag-tile">
                <span>脚本版本</span>
                <strong>{{ dashboard.diagnostics.manifestVersion || '未知' }}</strong>
              </div>
              <div class="diag-tile">
                <span>最低 BetterGI</span>
                <strong>{{ dashboard.diagnostics.requiredBgiVersion || '未声明' }}</strong>
              </div>
              <div class="diag-tile">
                <span>点位格式</span>
                <strong>{{ dashboard.diagnostics.pointFormat }}</strong>
              </div>
              <div class="diag-tile">
                <span>元数据来源</span>
                <strong>{{ dashboard.diagnostics.metadataSource || '未知' }}</strong>
              </div>
              <div class="diag-tile">
                <span>记录文件</span>
                <strong>{{ dashboard.diagnostics.archiveFile }}</strong>
              </div>
            </div>
          </section>

          <!-- 寻找钓点筛选玻璃卡片 -->
          <section class="glass-card panel">
            <div class="section-heading">
              <div>
                <h2>🔎 寻找钓点</h2>
                <p>已选 {{ filteredPoints.length }} / {{ dashboard.points.length }} 个点位；状态条件匹配白天或夜晚。</p>
              </div>
              <button class="page-btn" type="button" @click="clearFilters">清空筛选</button>
            </div>

            <div class="filter-grid">
              <a-input
                v-model:value="filters.search"
                aria-label="搜索钓点"
                allow-clear
                placeholder="搜索地点、鱼类、鱼饵…"
              />
              <a-select
                v-model:value="filters.area"
                aria-label="筛选地区"
                :options="areaOptions"
                placeholder="全部地区"
                allow-clear
                show-search
                option-filter-prop="label"
              />
              <a-select
                v-model:value="filters.fish"
                aria-label="筛选鱼类"
                :options="fishOptions"
                placeholder="全部鱼类"
                allow-clear
                show-search
                :filter-option="filterFishOption"
              />
              <a-select
                v-model:value="filters.bait"
                aria-label="筛选鱼饵"
                :options="baitOptions"
                placeholder="全部鱼饵"
                allow-clear
                show-search
                option-filter-prop="label"
              />
              <a-select
                v-model:value="filters.material"
                aria-label="筛选兑换目标"
                :options="materialOptions"
                placeholder="全部兑换目标"
                allow-clear
                show-search
                option-filter-prop="label"
              />
              <a-select
                v-model:value="filters.status"
                aria-label="筛选冷却状态"
                :options="statusOptions"
                placeholder="全部状态"
                allow-clear
              />
            </div>
          </section>

          <!-- 运行计划玻璃卡片 -->
          <section class="glass-card panel plan-panel">
            <div class="section-heading">
              <div>
                <h2>🧭 运行计划</h2>
                <p>选择一个钓鱼配置实例，预览并应用当前可表达的地区、鱼类、鱼饵或兑换目标筛选。</p>
              </div>
              <span class="pill-chip">{{ planPoints.length }} 个点位</span>
            </div>

            <div class="plan-toolbar">
              <a-select
                class="plan-config-select"
                :value="selectedConfiguration || undefined"
                :options="configurationOptions"
                :loading="settingsLoading || configurationsLoading"
                :disabled="settingsSaving || settingsLoading || !configurationOptions.length"
                show-search
                option-filter-prop="label"
                placeholder="选择要写入的钓鱼配置"
                @change="selectConfiguration"
              />
              <a-button
                type="primary"
                class="primary-pink-btn"
                :loading="settingsSaving"
                :disabled="!!planBlockReason"
                @click="applyFishingPlan"
              >
                应用并保存计划
              </a-button>
              <!-- 配置缺失或读取失败时，在运行计划旁提供对应入口。 -->
              <a-button v-if="noConfigurations" @click="router.push('/listGroups')">前往配置组管理</a-button>
              <a-button
                v-else-if="configurationsError || settingsError"
                :loading="configurationsLoading || settingsLoading"
                :disabled="settingsSaving"
                @click="configurationsError ? loadConfigurations() : reloadSettings()"
              >
                重新读取配置
              </a-button>
            </div>

            <a-alert
              v-if="planWarnings.length"
              class="notice plan-warning"
              type="warning"
              show-icon
              message="部分看板条件不能写入脚本配置"
              :description="planWarnings.join('；')"
            />

            <div class="plan-summary">
              <span><strong>目标配置：</strong>{{ selectedConfigurationLabel || '尚未选择' }}</span>
              <span><strong>计划筛选：</strong>{{ planFilterText }}</span>
              <span>
                <strong>计划状态：</strong>
                <em :class="planBlockReason ? 'state-warn-text' : 'state-ok-text'">
                  {{ planBlockReason || '可以应用' }}
                </em>
              </span>
            </div>
          </section>

          <!-- 地区昼夜状态环形图玻璃卡片 -->
          <section class="glass-card panel chart-panel">
            <div class="section-heading">
              <div>
                <h2>🌓 地区昼夜状态</h2>
                <p>{{ filters.area || '全部地区' }} · 白天、夜晚分别统计，悬停查看数量与占比。</p>
              </div>
              <span class="pill-chip">{{ filteredPoints.length }} 个钓点</span>
            </div>
            <div
              v-show="filteredPoints.length"
              ref="chartElement"
              class="region-chart"
              role="img"
              :aria-label="`${filters.area || '全部地区'}白天和夜晚钓点状态占比环形图`"
            ></div>
            <a-empty v-if="!filteredPoints.length" description="没有符合筛选条件的点位" :image="simpleEmptyImage" />
          </section>

          <!-- 钓点详情玻璃卡片 -->
          <section class="glass-card panel table-panel">
            <div class="section-heading">
              <div>
                <h2>📋 钓点详情</h2>
                <p>时间按 {{ dashboard.timezone }} 显示；支持单点位独立清理昼夜记录。</p>
              </div>
              <span class="muted">第 {{ page }} / {{ totalPages }} 页</span>
            </div>

            <!-- 电脑端完整玻璃表格 -->
            <div class="table-wrap desktop-table-wrap">
              <table class="fish-table">
                <thead>
                  <tr>
                    <th class="col-point">地区 / 钓点 / 路线</th>
                    <th class="col-fish">鱼类</th>
                    <th class="col-baits">鱼饵</th>
                    <th class="col-period">☀ 白天</th>
                    <th class="col-period">☾ 夜晚</th>
                    <th class="col-actions">记录操作</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="point in pagedPoints" :key="point.key">
                    <td class="td-point">
                      <strong class="point-name" :title="point.key">{{ point.name }}</strong>
                      <div class="point-subline">{{ point.area }} · {{ point.routeType || '普通' }}</div>
                    </td>
                    <td class="td-fish">
                      <div class="fish-tags">
                        <span
                          v-for="fish in point.fish"
                          :key="fish"
                          class="fish-badge"
                          :title="fishDescription(fish)"
                          :aria-label="`${fish}：${fishDescription(fish)}`"
                        >
                          {{ fish }}
                        </span>
                      </div>
                    </td>
                    <td class="td-baits">{{ point.baits.join('、') || '—' }}</td>
                    <td v-for="period in periods" :key="period.key" class="td-period">
                      <FishingPeriod :slot="point[period.key]" :timezone="dashboard.timezone" />
                    </td>
                    <td class="td-actions">
                      <a-button size="small" type="link" @click="resetPointPeriod(point, 'Daytime')">清白天</a-button>
                      <a-button size="small" type="link" danger @click="resetPointPeriod(point, 'Nighttime')">清夜晚</a-button>
                    </td>
                  </tr>
                  <tr v-if="!pagedPoints.length">
                    <td colspan="6" class="td-empty">暂无符合条件的钓点</td>
                  </tr>
                </tbody>
              </table>
            </div>

            <!-- 手机端紧凑钓点卡片（免横向滚动） -->
            <div class="mobile-point-list">
              <div v-if="!pagedPoints.length" class="mobile-empty">暂无符合条件的钓点</div>
              <article v-for="point in pagedPoints" :key="`m-${point.key}`" class="mobile-point-card">
                <div class="m-point-top">
                  <div class="m-point-title-wrap">
                    <h3 class="m-point-name">{{ point.name }}</h3>
                    <span class="m-point-sub">{{ point.area }} · {{ point.routeType || '普通' }}</span>
                  </div>
                  <div class="m-point-actions">
                    <button type="button" class="m-mini-btn" @click="resetPointPeriod(point, 'Daytime')">清白天</button>
                    <button type="button" class="m-mini-btn is-danger" @click="resetPointPeriod(point, 'Nighttime')">清夜晚</button>
                  </div>
                </div>

                <div class="m-fish-row">
                  <span
                    v-for="fish in point.fish"
                    :key="fish"
                    class="fish-badge"
                    :title="fishDescription(fish)"
                  >
                    {{ fish }}
                  </span>
                </div>

                <div v-if="point.baits.length" class="m-bait-line">
                  🪱 鱼饵：{{ point.baits.join('、') }}
                </div>

                <div class="m-period-grid">
                  <div class="m-period-box">
                    <span class="m-period-label">☀ 白天</span>
                    <FishingPeriod :slot="point.daytime" :timezone="dashboard.timezone" />
                  </div>
                  <div class="m-period-box">
                    <span class="m-period-label">☾ 夜晚</span>
                    <FishingPeriod :slot="point.nighttime" :timezone="dashboard.timezone" />
                  </div>
                </div>
              </article>
            </div>

            <div class="pagination">
              <button class="page-btn" type="button" :disabled="page <= 1" @click="page -= 1">← 上一页</button>
              <span class="page-info">第 {{ page }} / {{ totalPages }} 页 · 共 {{ filteredPoints.length }} 个点位</span>
              <button class="page-btn" type="button" :disabled="page >= totalPages" @click="page += 1">下一页 →</button>
              <select
                class="page-size-select"
                aria-label="每页点位数量"
                :value="pageSize"
                @change="onPageSizeChange($event.target.value)"
              >
                <option v-for="option in pageSizeOptions" :key="option.value" :value="option.value">
                  {{ option.label }}
                </option>
              </select>
            </div>
          </section>

          <!-- 历史点名折叠玻璃卡片 -->
          <details
            v-if="dashboard.historyPoints?.length"
            :open="historyOpen"
            class="glass-card panel history-panel"
            @toggle="historyOpen = $event.target.open"
          >
            <summary>
              历史点名记录 · {{ dashboard.historyPoints.length }} 个
              <span class="muted">（不计入当前点位）</span>
            </summary>
            <div v-if="historyOpen" class="history-list">
              <article v-for="point in dashboard.historyPoints" :key="point.key">
                <strong>{{ point.key }}</strong>
                <FishingPeriod
                  v-for="period in periods"
                  :key="period.key"
                  :slot="point[period.key]"
                  :timezone="dashboard.timezone"
                  :label="period.label"
                  inline
                />
              </article>
            </div>
          </details>
        </template>
      </a-tab-pane>

      <!-- ==================== 页签 2：脚本配置 ==================== -->
      <a-tab-pane key="settings" tab="⚙️ 脚本配置">
        <section class="glass-card panel">
          <div class="section-heading">
            <div>
              <h2>🎛️ 选择已有钓鱼实例</h2>
              <p>仅修改所选实例的设置；看板中的运行计划也会写入当前选中的实例。</p>
            </div>
            <a-button :loading="configurationsLoading" :disabled="settingsSaving" @click="loadConfigurations">
              刷新实例
            </a-button>
          </div>

          <a-select
            class="configuration-select"
            :value="selectedConfiguration || undefined"
            :options="configurationOptions"
            :loading="settingsLoading"
            :disabled="settingsSaving"
            show-search
            option-filter-prop="label"
            placeholder="选择配置组与钓鱼实例"
            @change="selectConfiguration"
          />

          <a-alert v-if="configurationsError" class="notice" type="error" show-icon :message="configurationsError" />

          <a-empty
            v-if="noConfigurations"
            description="尚无提瓦特自动钓鱼实例"
          >
            <a-button type="primary" class="primary-pink-btn" @click="router.push('/listGroups')">
              前往配置组管理
            </a-button>
          </a-empty>
        </section>

        <a-alert
          v-if="settingsError"
          class="notice"
          :type="settingsConflict ? 'warning' : 'error'"
          show-icon
          :message="settingsError"
        >
          <template #action>
            <a-button size="small" :disabled="settingsSaving || settingsLoading" @click="reloadSettings">
              重新加载
            </a-button>
          </template>
        </a-alert>

        <a-spin :spinning="settingsLoading" tip="正在读取脚本配置…">
          <section v-if="settingsDocument" class="glass-card panel settings-panel">
            <div class="section-heading">
              <div>
                <h2>{{ settingsDocument.groupName }} · 实例 {{ settingsDocument.arrayPosition + 1 }}</h2>
                <p>缺省项展示默认值，保存时仅写入本次修改的字段。</p>
              </div>
              <span class="pill-chip" :class="dirty ? 'pill-warn' : 'pill-ok'">
                {{ dirty ? `${changedCount} 项未保存` : '已同步' }}
              </span>
            </div>

            <a-alert class="notice" type="info" show-icon :message="priorityHint" />

            <a-form layout="vertical" :disabled="settingsSaving || settingsLoading">
              <a-collapse v-model:activeKey="expandedGroups" :bordered="false" class="settings-groups">
                <a-collapse-panel v-for="group in settingsGroups" :key="group.key" :header="group.label">
                  <div class="settings-grid">
                    <a-form-item
                      v-for="field in group.fields"
                      :key="field.name"
                      :label="field.label"
                      :class="{ 'wide-field': field.type === 'multi-checkbox' }"
                    >
                      <a-select
                        v-if="field.type === 'multi-checkbox'"
                        v-model:value="settingsDraft[field.name]"
                        mode="multiple"
                        :options="fieldOptions(field)"
                        :disabled="fieldDisabled(field)"
                        :max-tag-count="'responsive'"
                        show-search
                        option-filter-prop="label"
                        placeholder="未选择；使用脚本默认范围"
                      />
                      <a-switch
                        v-else-if="field.type === 'checkbox'"
                        v-model:checked="settingsDraft[field.name]"
                        :disabled="fieldDisabled(field)"
                        checked-children="启用"
                        un-checked-children="关闭"
                      />
                      <a-select
                        v-else-if="field.type === 'select'"
                        v-model:value="settingsDraft[field.name]"
                        :options="fieldOptions(field)"
                        :disabled="fieldDisabled(field)"
                        show-search
                        option-filter-prop="label"
                      />
                      <a-input
                        v-else
                        v-model:value="settingsDraft[field.name]"
                        :disabled="fieldDisabled(field)"
                        :inputmode="field.name.startsWith('time_out') ? 'numeric' : 'text'"
                      />
                      <small v-if="fieldDisabled(field)" class="field-hint">
                        {{ field.name === 'developer_log' ? '脚本声明此功能不可用。' : '当前选择下此项不生效，原值仍会保留。' }}
                      </small>
                    </a-form-item>
                  </div>
                </a-collapse-panel>
              </a-collapse>
            </a-form>

            <div class="save-bar glass-card">
              <span class="muted">
                {{ dirty ? '离开或切换实例前会提醒保存草稿。' : '配置将保存到所选 BetterGI 配置组。' }}
              </span>
              <div>
                <a-button :disabled="settingsSaving || settingsLoading" @click="reloadSettings">重新加载</a-button>
                <a-button
                  type="primary"
                  class="primary-pink-btn"
                  :loading="settingsSaving"
                  :disabled="!dirty || settingsLoading"
                  @click="saveSettings"
                >
                  保存修改
                </a-button>
              </div>
            </div>
          </section>
        </a-spin>
      </a-tab-pane>
    </a-tabs>
  </main>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, provide, reactive, ref, watch } from 'vue';
import { onBeforeRouteLeave, useRouter } from 'vue-router';
import { Empty, message, Modal } from 'ant-design-vue';
import * as echarts from 'echarts';
import { useTheme } from '@/composables/useTheme';

// 主题状态仅更新图表配色，切换后同步刷新画布。
const { isDark } = useTheme();
import { apiMethods } from '../utils/api';
import FishingPeriod from '../components/fishing/FishingPeriod.vue';
import {
  buildFishingPlan,
  cloneFishingValue,
  filterFishingPoints,
  fishingFieldDisabled,
  fishingPeriodSeries,
  fishingSettingValues,
  fishingSettingsGroups,
  fishingSettingsPatch,
  fishingStatusMeta,
  fishingSummary,
  hasFishingChoice,
  normalizeFishingText,
  validateFishingSettings
} from './autoFishingTeyvat.helpers.mjs';

const router = useRouter(),
  activeTab = ref('dashboard'),
  simpleEmptyImage = Empty.PRESENTED_IMAGE_SIMPLE;
const dashboard = ref(null),
  dashboardLoading = ref(false),
  dashboardError = ref(''),
  selectedProfile = ref('');
const filters = reactive({
  search: '',
  area: undefined,
  fish: undefined,
  bait: undefined,
  material: undefined,
  status: undefined
});
const clientNow = ref(Date.now()),
  serverOffset = ref(0),
  now = computed(() => clientNow.value + serverOffset.value);
const statusNow = ref(Date.now()),
  historyOpen = ref(false);
provide('autoFishingClock', now);

const chartElement = ref(null),
  page = ref(1),
  pageSize = ref(15);
const configurations = ref([]),
  configurationsLoading = ref(false),
  configurationsError = ref(''),
  selectedConfiguration = ref('');
const settingsDocument = ref(null),
  settingsDraft = ref({}),
  settingsBaseline = ref({}),
  expandedGroups = ref([]);
const settingsLoading = ref(false),
  settingsSaving = ref(false),
  settingsError = ref(''),
  settingsConflict = ref(false),
  archiveMutating = ref(false);

let dashboardRequest = 0,
  settingsRequest = 0,
  disposed = false,
  chart = null,
  resizeObserver = null,
  clockTimer = null,
  pollTimer = null;

const periods = [
  { key: 'daytime', label: '白天' },
  { key: 'nighttime', label: '夜晚' }
];
const summaryCards = [
  { key: 'total', icon: '🎣', label: '当前钓点', hint: '不包含历史点名', color: '#f45b8f' },
  { key: 'ready', icon: '✅', label: '已刷新时段', hint: '白天、夜晚分别统计', color: '#22a07b' },
  { key: 'cooling', icon: '⏳', label: '冷却时段', hint: '按日历日期等待恢复', color: '#e69324' },
  { key: 'unrecorded', icon: '💤', label: '无记录时段', hint: '尚无脚本写入记录', color: '#866374' }
];
const pageSizeOptions = [
  { label: '15 条/页', value: 15 },
  { label: '30 条/页', value: 30 },
  { label: '60 条/页', value: 60 }
];

const profileOptions = computed(() =>
  (dashboard.value?.profiles || []).map((profile) => ({ label: profile.id, value: profile.id }))
);
const areaOptions = computed(() => options(dashboard.value?.regions || []));
const fishOptions = computed(() =>
  (dashboard.value?.fish || []).map((fish) => ({
    label: `${fish.name}${fish.time ? ` · ${fish.time}` : ''}`,
    value: fish.name
  }))
);
const baitOptions = computed(() => options(dashboard.value?.baits || []));
const materialOptions = computed(() => options((dashboard.value?.materials || []).map((item) => item.name)));
const statusOptions = Object.entries(fishingStatusMeta).map(([value, meta]) => ({ label: meta.label, value }));
const nextReadyAt = computed(() =>
  Math.min(
    Infinity,
    ...(dashboard.value?.points || [])
      .flatMap((point) => periods.map((period) => point[period.key]))
      .filter((slot) => slot?.status === 'cooling' && Number.isFinite(slot.readyAt) && slot.readyAt > statusNow.value)
      .map((slot) => slot.readyAt)
  )
);
const summary = computed(() => fishingSummary(dashboard.value?.points || [], statusNow.value));
const filteredPoints = computed(() =>
  filterFishingPoints(dashboard.value?.points || [], filters, dashboard.value?.materials || [], statusNow.value)
);
const totalPages = computed(() => Math.max(1, Math.ceil(filteredPoints.value.length / pageSize.value)));
const pagedPoints = computed(() =>
  filteredPoints.value.slice((page.value - 1) * pageSize.value, page.value * pageSize.value)
);
const periodSeries = computed(() => fishingPeriodSeries(filteredPoints.value, statusNow.value));
const fishDescriptions = computed(
  () =>
    new Map(
      (dashboard.value?.fish || []).map((fish) => [
        normalizeFishingText(fish.name),
        `${fish.bait} · ${fish.time || '时段未知'}`
      ])
    )
);
const chartSignature = computed(() => JSON.stringify(periodSeries.value));
const configurationOptions = computed(() =>
  configurations.value.map((item) => ({
    label: `${item.groupName} · 配置组 ${item.arrayPosition + 1} · ${item.name || '提瓦特自动钓鱼'}${item.status ? ` · ${item.status}` : ''}`,
    value: configurationKey(item)
  }))
);
const selectedConfigurationLabel = computed(
  () => configurationOptions.value.find((item) => item.value === selectedConfiguration.value)?.label || ''
);
const settingsGroups = computed(() => fishingSettingsGroups(settingsDocument.value?.schema || []));
const settingsPatch = computed(() =>
  fishingSettingsPatch(settingsDocument.value?.schema || [], settingsBaseline.value, settingsDraft.value)
);
const changedCount = computed(() => Object.keys(settingsPatch.value).length),
  dirty = computed(() => changedCount.value > 0);
// 区分实例列表为空、请求未完成和读取失败，只有取得当前实例的字段定义才能检查脚本兼容性。
const noConfigurations = computed(() =>
  !configurationsLoading.value && !configurationsError.value && !configurations.value.length
);
const planConfigHint = computed(() => {
  if (configurationsLoading.value || settingsLoading.value) return '正在读取钓鱼配置…';
  if (configurationsError.value) return `读取钓鱼实例列表失败：${configurationsError.value}`;
  if (noConfigurations.value) return '请先将「提瓦特自动钓鱼」加入 BetterGI 配置组';
  if (!selectedConfigurationLabel.value) return '请选择要写入的钓鱼实例';
  if (settingsError.value) return settingsError.value;
  return settingsDocument.value ? '' : '等待读取实例配置';
});
// 没有实例文档时保留未加载状态，让计划只计算预览点位。
const fishingPlan = computed(() => buildFishingPlan(filters, dashboard.value, settingsDocument.value?.schema));
const planPoints = computed(() => fishingPlan.value.plannedPoints),
  planWarnings = computed(() => planConfigHint.value ? [] : fishingPlan.value.warnings);
// 按钮、状态文案和保存入口共用同一个判断，预览仍可在未选实例时使用。
const planBlockReason = computed(() => {
  if (planConfigHint.value) return planConfigHint.value;
  if (settingsSaving.value) return '正在保存钓鱼配置…';
  if (!fishingPlan.value.representable) return '请查看上方的脚本配置提示';
  return planPoints.value.length ? '' : '没有符合筛选条件的钓点';
});
const planFilterText = computed(() => {
  const values = [];
  if (filters.material) values.push(`兑换目标：${filters.material}`);
  else {
    if (filters.area) values.push(`地区：${filters.area}`);
    if (filters.fish) values.push(`鱼类：${filters.fish}`);
    if (filters.bait) values.push(`鱼饵：${filters.bait}`);
  }
  return values.length ? values.join('、') : '全部可运行筛选';
});
const priorityHint = computed(() =>
  hasFishingChoice(settingsDraft.value.path_select)
    ? '调试垂钓点优先：兑换目标与地区、鱼类、鱼饵筛选暂不生效，原值会保留。'
    : hasFishingChoice(settingsDraft.value.path_sort_material)
      ? '兑换目标优先：地区、鱼类、鱼饵筛选暂不生效，原值会保留。'
      : '可按地区、鱼类、鱼饵设置范围；选择兑换目标后优先按目标筛选，选择调试点后优先运行该点。'
);

function options(values) {
  return values.map((value) => ({ label: value, value }));
}
function configurationKey(item) {
  return JSON.stringify([item.groupName, item.arrayPosition]);
}
function filterFishOption(input, option) {
  return normalizeFishingText(option.label).includes(normalizeFishingText(input));
}
function fishDescription(name) {
  return fishDescriptions.value.get(normalizeFishingText(name)) || name;
}
function fieldOptions(field) {
  return options(field.options || []);
}
function fieldDisabled(field) {
  return settingsSaving.value || settingsLoading.value || fishingFieldDisabled(field.name, settingsDraft.value);
}
function clearFilters() {
  Object.assign(filters, {
    search: '',
    area: undefined,
    fish: undefined,
    bait: undefined,
    material: undefined,
    status: undefined
  });
}
function onPageSizeChange(value) {
  const size = Number(value);
  if (!pageSizeOptions.some((option) => option.value === size)) return;
  pageSize.value = size;
  page.value = 1;
}
function apiData(response) {
  if (response?.status !== 'success') throw new Error(response?.msg || response?.error || '读取失败');
  return response.data;
}
function errorText(error) {
  return (
    error?.response?.data?.msg ||
    error?.response?.data?.error ||
    error?.msg ||
    error?.error ||
    error?.message ||
    '读取失败，请稍后重试'
  );
}
function rememberProfile(profile) {
  try {
    localStorage.setItem('autoFishingTeyvat.profile', profile || '');
  } catch {
    /* 隐私模式拒绝存储时仍可继续使用页面。 */
  }
}

async function refreshDashboard(force = false) {
  if (disposed || (dashboardLoading.value && !force)) return;
  const request = ++dashboardRequest,
    profile = selectedProfile.value;
  dashboardLoading.value = true;
  try {
    const data = apiData(await apiMethods.getFishingDashboard(profile));
    if (disposed || request !== dashboardRequest) return;
    dashboard.value = data;
    selectedProfile.value = data.profile || '';
    serverOffset.value = data.serverNow - Date.now();
    clientNow.value = Date.now();
    statusNow.value = data.serverNow;
    dashboardError.value = '';
    rememberProfile(selectedProfile.value);
  } catch (error) {
    if (!disposed && request === dashboardRequest) dashboardError.value = errorText(error);
  } finally {
    if (!disposed && request === dashboardRequest) dashboardLoading.value = false;
  }
}
function changeProfile(value) {
  selectedProfile.value = value;
  refreshDashboard(true);
}

async function loadConfigurations() {
  if (configurationsLoading.value || settingsSaving.value || disposed) return;
  configurationsLoading.value = true;
  try {
    const items = apiData(await apiMethods.getFishingConfigurations());
    if (disposed) return;
    configurations.value = items || [];
    configurationsError.value = '';
    if (!selectedConfiguration.value && configurations.value.length) {
      await selectConfiguration(configurationKey(configurations.value[0]));
    }
  } catch (error) {
    if (!disposed) configurationsError.value = errorText(error);
  } finally {
    if (!disposed) configurationsLoading.value = false;
  }
}
function confirmDiscard() {
  if (!dirty.value) return Promise.resolve(true);
  return new Promise((resolve) =>
    Modal.confirm({
      title: '放弃未保存的配置修改？',
      content: '当前草稿还未写入 BetterGI 配置组。',
      okText: '放弃修改',
      cancelText: '继续编辑',
      onOk: () => resolve(true),
      onCancel: () => resolve(false)
    })
  );
}
async function selectConfiguration(key) {
  if (key === selectedConfiguration.value || settingsSaving.value || !(await confirmDiscard())) return;
  selectedConfiguration.value = key;
  settingsDocument.value = null;
  settingsDraft.value = {};
  settingsBaseline.value = {};
  await fetchSettings();
}
function applySettings(document) {
  settingsDocument.value = document;
  settingsBaseline.value = fishingSettingValues(document.schema, document.settings || {});
  settingsDraft.value = Object.fromEntries(
    Object.entries(settingsBaseline.value).map(([key, value]) => [key, cloneFishingValue(value)])
  );
  expandedGroups.value = fishingSettingsGroups(document.schema)
    .filter((group) => !group.developer)
    .map((group) => group.key);
  settingsError.value = '';
  settingsConflict.value = false;
}
async function fetchSettings() {
  if (!selectedConfiguration.value || disposed) return;
  const request = ++settingsRequest,
    [groupName, arrayPosition] = JSON.parse(selectedConfiguration.value);
  settingsLoading.value = true;
  try {
    const document = apiData(await apiMethods.getFishingSettings(groupName, arrayPosition));
    if (!disposed && request === settingsRequest) applySettings(document);
  } catch (error) {
    if (!disposed && request === settingsRequest) settingsError.value = errorText(error);
  } finally {
    if (!disposed && request === settingsRequest) settingsLoading.value = false;
  }
}
async function reloadSettings() {
  if (!settingsSaving.value && (await confirmDiscard())) await fetchSettings();
}
async function saveSettings() {
  if (!settingsDocument.value || !dirty.value || settingsSaving.value || settingsLoading.value) return;
  const validation = validateFishingSettings(settingsDraft.value, settingsDocument.value.schema);
  if (validation) {
    message.warning(validation);
    return;
  }
  const { groupName, arrayPosition, revision } = settingsDocument.value;
  settingsSaving.value = true;
  settingsError.value = '';
  settingsConflict.value = false;
  let saved = false;
  try {
    const savedDocument = apiData(
      await apiMethods.saveFishingSettings({
        groupName,
        arrayPosition,
        revision,
        settingsPatch: settingsPatch.value
      })
    );
    saved = true;
    const document = apiData(await apiMethods.getFishingSettings(groupName, arrayPosition));
    if (document.revision !== savedDocument.revision) {
      throw { statusCode: 409, msg: '配置保存后又被其他操作修改，无法确认当前文件与本次保存结果一致' };
    }
    if (!disposed) {
      applySettings(document);
      message.success('配置已保存并回读确认');
    }
  } catch (error) {
    if (!disposed) {
      settingsConflict.value = error?.response?.status === 409 || error?.statusCode === 409;
      settingsError.value = settingsConflict.value
        ? `${errorText(error)}。草稿已保留，请重新加载确认文件内容后再编辑。`
        : saved
          ? `配置已保存，但回读失败：${errorText(error)}。请重新加载确认，当前草稿仍保留。`
          : errorText(error);
    }
  } finally {
    if (!disposed) settingsSaving.value = false;
  }
}
async function applyFishingPlan() {
  // 只允许向已加载且支持当前计划的实例提交修改。
  if (planBlockReason.value) return;
  const plan = fishingPlan.value;
  Modal.confirm({
    title: '应用当前运行计划？',
    content: `将把 ${plan.plannedPoints.length} 个点位的筛选写入「${selectedConfigurationLabel.value}」，并清除旧的调试点和继续点设置。`,
    okText: '应用并保存',
    cancelText: '取消',
    async onOk() {
      Object.entries(plan.patch).forEach(([name, value]) => {
        settingsDraft.value[name] = cloneFishingValue(value);
      });
      await nextTick();
      await saveSettings();
    }
  });
}
async function backupArchive() {
  if (archiveMutating.value) return;
  archiveMutating.value = true;
  try {
    const data = apiData(await apiMethods.backupFishingArchive());
    message.success(`钓鱼记录已备份：${data.backupFile}`);
  } catch (error) {
    message.error(errorText(error));
  } finally {
    archiveMutating.value = false;
  }
}
async function resetPointPeriod(point, period) {
  if (!dashboard.value?.profile || archiveMutating.value) return;
  Modal.confirm({
    title: `清除${period === 'Daytime' ? '白天' : '夜晚'}记录？`,
    content: `点位「${point.key}」的本次记录会先自动备份，再标记为未记录。`,
    okText: '清除并备份',
    cancelText: '取消',
    async onOk() {
      archiveMutating.value = true;
      try {
        const data = apiData(
          await apiMethods.resetFishingArchive({ profile: dashboard.value.profile, key: point.key, period })
        );
        message.success(`记录已清除，备份：${data.backupFile}`);
        await refreshDashboard(true);
      } catch (error) {
        message.error(errorText(error));
      } finally {
        archiveMutating.value = false;
      }
    }
  });
}
async function resetProfileArchive() {
  if (!dashboard.value?.profile || archiveMutating.value) return;
  Modal.confirm({
    title: '清除当前记录标识？',
    content: `将清除「${dashboard.value.profile}」下的全部昼夜记录，操作前会自动创建备份。`,
    okText: '清除并备份',
    okType: 'danger',
    cancelText: '取消',
    async onOk() {
      archiveMutating.value = true;
      try {
        const data = apiData(
          await apiMethods.resetFishingArchive({ profile: dashboard.value.profile, key: '', period: 'all' })
        );
        message.success(`记录标识已清除，备份：${data.backupFile}`);
        await refreshDashboard(true);
      } catch (error) {
        message.error(errorText(error));
      } finally {
        archiveMutating.value = false;
      }
    }
  });
}

async function renderChart() {
  await nextTick();
  if (disposed || !chartElement.value || activeTab.value !== 'dashboard' || !filteredPoints.value.length) return;
  if (!chart) {
    chart = echarts.init(chartElement.value);
    if (typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver(() => chart?.resize());
      resizeObserver.observe(chartElement.value);
    }
  }
  const titles = periodSeries.value.flatMap((period, index) => [
    {
      text: period.name,
      left: index ? '75%' : '25%',
      top: '3%',
      textAlign: 'center',
      textStyle: { color: isDark.value ? '#f5f5f7' : '#593a4a', fontSize: 15, fontWeight: 700 }
    },
    {
      text: String(filteredPoints.value.length),
      subtext: '个钓点',
      left: index ? '75%' : '25%',
      top: '42%',
      textAlign: 'center',
      itemGap: 5,
      textStyle: { color: isDark.value ? '#0a84ff' : '#f45b8f', fontSize: 30, fontWeight: 800 },
      subtextStyle: { color: isDark.value ? '#a1a1a6' : '#866374', fontSize: 12, fontWeight: 600 }
    }
  ]);
  const series = periodSeries.value.map((period, index) => ({
    name: period.name,
    type: 'pie',
    radius: ['48%', '66%'],
    center: [index ? '75%' : '25%', '51%'],
    data: period.data,
    stillShowZeroSum: false,
    label: { show: false },
    labelLine: { show: false },
    itemStyle: { borderColor: isDark.value ? '#1c1c1e' : '#fff', borderWidth: 3, borderRadius: 6 },
    emphasis: { scaleSize: 5 },
    selectedMode: false
  }));
  chart.setOption(
    {
      baseOption: {
        animation: false,
        tooltip: {
          trigger: 'item',
          confine: true,
          backgroundColor: isDark.value ? 'rgba(28, 28, 30, 0.94)' : 'rgba(255, 250, 253, 0.96)',
          borderColor: isDark.value ? 'rgba(255, 255, 255, 0.14)' : 'rgba(244, 91, 143, 0.35)',
          textStyle: { color: isDark.value ? '#f5f5f7' : '#36222c', fontSize: 12 },
          formatter: '{a}<br/>{b}：{c} 个钓点（{d}%）'
        },
        title: titles,
        legend: {
          bottom: 0,
          left: 'center',
          selectedMode: false,
          icon: 'circle',
          itemWidth: 9,
          itemHeight: 9,
          itemGap: 20,
          textStyle: { color: isDark.value ? '#f5f5f7' : '#593a4a', fontSize: 12, fontWeight: 600 }
        },
        series
      },
      media: [
        {
          query: { maxWidth: 600 },
          option: {
            title: [
              { left: '50%', top: '2%' },
              { left: '50%', top: '20%' },
              { left: '50%', top: '48%' },
              { left: '50%', top: '66%' }
            ],
            series: [
              { center: ['50%', '27%'], radius: [65, 90] },
              { center: ['50%', '73%'], radius: [65, 90] }
            ],
            legend: { itemGap: 12, textStyle: { fontSize: 11 } }
          }
        },
        {
          option: {
            title: titles,
            series: [
              { center: ['25%', '51%'], radius: ['48%', '66%'] },
              { center: ['75%', '51%'], radius: ['48%', '66%'] }
            ],
            legend: { itemGap: 20, textStyle: { fontSize: 12 } }
          }
        }
      ]
    },
    true
  );
  chart.resize();
}

function handleResize() {
  chart?.resize();
}
function updateClock() {
  if (document.hidden || activeTab.value !== 'dashboard') return;
  clientNow.value = Date.now();
  if (now.value >= nextReadyAt.value || now.value < statusNow.value) statusNow.value = now.value;
}
function handleVisibility() {
  if (!document.hidden) {
    updateClock();
    refreshDashboard();
    handleResize();
  }
}
function protectBeforeUnload(event) {
  if (dirty.value || settingsSaving.value) {
    event.preventDefault();
    event.returnValue = '';
  }
}

watch(filters, () => {
  page.value = 1;
});
watch(
  () => filteredPoints.value.length,
  (length) => {
    page.value = Math.min(page.value, Math.max(1, Math.ceil(length / pageSize.value)));
  }
);
watch(chartSignature, renderChart);
watch(activeTab, (value) => {
  if (value === 'dashboard') {
    updateClock();
    renderChart();
  }
});
onBeforeRouteLeave(async () => {
  if (settingsSaving.value) {
    message.info('正在保存配置，请稍候');
    return false;
  }
  return confirmDiscard();
});

// 主题状态仅更新图表配色，切换后同步刷新画布。
watch(isDark, renderChart);

onMounted(() => {
  try {
    selectedProfile.value = localStorage.getItem('autoFishingTeyvat.profile') || '';
  } catch {
    /* 存储被禁用时由服务端选择最近记录。 */
  }
  refreshDashboard();
  loadConfigurations();
  clockTimer = window.setInterval(updateClock, 1000);
  pollTimer = window.setInterval(() => {
    if (!document.hidden && activeTab.value === 'dashboard') refreshDashboard();
  }, 30000);
  document.addEventListener('visibilitychange', handleVisibility);
  window.addEventListener('resize', handleResize);
  window.addEventListener('beforeunload', protectBeforeUnload);
});

onUnmounted(() => {
  disposed = true;
  dashboardRequest += 1;
  settingsRequest += 1;
  window.clearInterval(clockTimer);
  window.clearInterval(pollTimer);
  document.removeEventListener('visibilitychange', handleVisibility);
  window.removeEventListener('resize', handleResize);
  window.removeEventListener('beforeunload', protectBeforeUnload);
  resizeObserver?.disconnect();
  chart?.dispose();
  chart = null;
});
</script>

<style scoped>
/* ─── 清透樱花粉玻璃卡片主题变量 ─────────────────── */
.fishing-page {
  --pink: #f45b8f;
  --pink-bg: #ffedf4;
  --ink-title: #36222c;
  --ink-body: #593a4a;
  --ink-sub: #866374;
  --glass-bg: rgba(255, 255, 255, 0.78);
  --glass-border: rgba(255, 255, 255, 0.94);
  --glass-shadow: 0 8px 24px rgba(235, 95, 148, 0.09);

  position: relative;
  overflow-x: hidden;
  min-height: 100vh;
  min-height: 100dvh;
  padding: 16px 0 48px;
  color: var(--ink-title);
  background-color: var(--pink-bg);
  font-family: "PingFang SC", "Microsoft YaHei", -apple-system, BlinkMacSystemFont, sans-serif;
  -webkit-tap-highlight-color: transparent;
}

.fishing-page *,
.fishing-page *::before,
.fishing-page *::after {
  box-sizing: border-box;
}

button,
select {
  font-family: inherit;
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

/* ─── 悬浮玻璃顶栏 ───────────────────────────────── */
.fishing-header {
  position: relative;
  z-index: 1;
  width: 92%;
  max-width: 1360px;
  margin: 0 auto 14px;
  padding: 16px 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}

.heading-row {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  min-width: 0;
}

.back-btn,
.page-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 35px;
  padding: 0 14px;
  border: 1px solid rgba(244, 91, 143, 0.28);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.88);
  color: var(--pink);
  font-size: 13px;
  font-weight: 700;
  cursor: pointer;
  transition: transform 0.15s ease, background 0.15s ease, border-color 0.15s ease;
  white-space: nowrap;
}

.back-btn:hover,
.page-btn:hover:not(:disabled) {
  transform: translateY(-1px);
  background: #fff;
  border-color: var(--pink);
}

.page-btn:disabled {
  opacity: 0.42;
  cursor: not-allowed;
}

.title-block {
  min-width: 0;
}

.eyebrow {
  color: var(--pink);
  letter-spacing: 1.8px;
  font-size: 11px;
  font-weight: 800;
}

h1 {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin: 4px 0;
  font-size: clamp(20px, 2.5vw, 26px);
  font-weight: 800;
  color: var(--ink-title);
  line-height: 1.25;
}

h2 {
  margin: 0 0 3px;
  font-size: 16px;
  font-weight: 800;
  color: var(--ink-title);
}

p {
  margin: 0;
  color: var(--ink-sub);
  font-size: 12.5px;
  font-weight: 600;
  line-height: 1.5;
}

.header-meta {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  flex-wrap: wrap;
}

.meta-pill {
  padding: 4px 12px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.85);
  border: 1px solid rgba(244, 91, 143, 0.22);
  color: var(--ink-body);
  font-size: 12px;
  font-weight: 700;
}

.pill-chip {
  display: inline-flex;
  align-items: center;
  padding: 2px 10px;
  border-radius: 999px;
  background: rgba(244, 91, 143, 0.12);
  color: var(--pink);
  border: 1px solid rgba(244, 91, 143, 0.26);
  font-size: 12px;
  font-weight: 700;
  white-space: nowrap;
}

.pill-chip.pill-warn {
  background: #fff7e6;
  color: #d46b08;
  border-color: #ffd591;
}

.pill-chip.pill-ok {
  background: #e2f7ec;
  color: #1f8a52;
  border-color: rgba(31, 138, 82, 0.25);
}

/* ─── 玻璃页签栏 ─────────────────────────────────── */
.fishing-tabs {
  position: relative;
  z-index: 1;
  width: 92%;
  max-width: 1360px;
  margin: 0 auto;
}

.fishing-tabs :deep(.ant-tabs-nav) {
  margin-bottom: 14px !important;
  padding: 4px;
  border-radius: 16px;
  background: rgba(255, 255, 255, 0.72);
  border: 1.5px solid rgba(255, 255, 255, 0.92);
  backdrop-filter: blur(12px);
}

.fishing-tabs :deep(.ant-tabs-nav::before) {
  border-bottom: none !important;
}

.fishing-tabs :deep(.ant-tabs-ink-bar) {
  display: none !important;
}

.fishing-tabs :deep(.ant-tabs-tab) {
  margin: 0 4px 0 0 !important;
  padding: 7px 18px !important;
  border-radius: 12px !important;
  color: var(--ink-sub) !important;
  font-weight: 700 !important;
  transition: background 0.15s ease, color 0.15s ease !important;
}

.fishing-tabs :deep(.ant-tabs-tab:hover) {
  color: var(--pink) !important;
  background: rgba(255, 255, 255, 0.75);
}

.fishing-tabs :deep(.ant-tabs-tab-active) {
  background: linear-gradient(135deg, #ff7aa8, #f45b8f) !important;
  box-shadow: 0 3px 10px rgba(244, 91, 143, 0.25);
}

.fishing-tabs :deep(.ant-tabs-tab-active .ant-tabs-tab-btn) {
  color: #fff !important;
  text-shadow: none !important;
}

/* ─── 通用面板 ─────────────────────────────────────── */
.panel {
  padding: 18px 20px;
  margin-bottom: 16px;
}

.toolbar,
.toolbar-end,
.section-heading,
.save-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
}

.toolbar {
  flex-wrap: wrap;
}

.profile-control {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.profile-control label {
  flex-shrink: 0;
  font-weight: 700;
  color: var(--ink-body);
}

.profile-control :deep(.ant-select) {
  width: min(300px, 52vw);
}

.toolbar-end {
  flex-wrap: wrap;
}

.refresh-btn,
.primary-pink-btn {
  border: none !important;
  border-radius: 12px !important;
  background: linear-gradient(135deg, #ff7aa8, #f45b8f) !important;
  color: #fff !important;
  font-weight: 700 !important;
  box-shadow: 0 4px 12px rgba(244, 91, 143, 0.25) !important;
}

.refresh-btn:disabled,
.primary-pink-btn:disabled {
  opacity: 0.52 !important;
  box-shadow: none !important;
}

.muted {
  color: var(--ink-sub);
  font-size: 12px;
  font-weight: 600;
}

.notice {
  margin: 0 0 14px;
  border-radius: 16px;
}

.plan-warning {
  margin-top: 12px;
  margin-bottom: 0;
}

.initial-loading {
  margin: 48px auto;
  padding: 64px 20px;
  text-align: center;
}

/* ─── 四宫格总览玻璃卡片 ───────────────────────────── */
.summary-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
  margin-bottom: 16px;
}

.summary-card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 16px 18px;
  border-top: 3px solid var(--accent);
  transition: transform 0.15s ease, background 0.15s ease;
}

.summary-card:hover {
  transform: translateY(-2px);
  background: rgba(255, 255, 255, 0.9);
}

.card-top {
  display: flex;
  align-items: center;
  gap: 8px;
}

.card-icon {
  font-style: normal;
  font-size: 19px;
}

.card-top span {
  color: var(--ink-sub);
  font-size: 12.5px;
  font-weight: 700;
}

.summary-card strong {
  font-size: 28px;
  font-weight: 800;
  color: var(--accent);
  line-height: 1.15;
  font-variant-numeric: tabular-nums;
}

.summary-card small {
  color: var(--ink-sub);
  font-size: 11.5px;
  font-weight: 600;
}

/* ─── 脚本诊断玻璃卡片 ─────────────────────────────── */
.diagnostics-grid {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 10px;
}

.diag-tile {
  padding: 10px 12px;
  border-radius: 13px;
  background: rgba(255, 255, 255, 0.84);
  border: 1px solid rgba(244, 91, 143, 0.18);
}

.diag-tile span {
  display: block;
  color: var(--ink-sub);
  font-size: 11.5px;
  font-weight: 700;
}

.diag-tile strong {
  display: block;
  margin-top: 4px;
  color: var(--ink-title);
  font-size: 13px;
  font-weight: 800;
  overflow-wrap: anywhere;
}

.section-heading {
  margin-bottom: 14px;
}

.section-heading p {
  font-size: 12px;
}

/* ─── 筛选与运行计划 ───────────────────────────────── */
.filter-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}

.filter-grid :deep(.ant-select-selector),
.filter-grid :deep(.ant-input-affix-wrapper),
.filter-grid :deep(.ant-input),
.profile-control :deep(.ant-select-selector),
.configuration-select :deep(.ant-select-selector),
.plan-config-select :deep(.ant-select-selector) {
  border-radius: 12px !important;
  border-color: rgba(244, 91, 143, 0.25) !important;
  background: rgba(255, 255, 255, 0.88) !important;
}

.filter-grid :deep(.ant-select) {
  min-width: 0;
  width: 100%;
}

.plan-toolbar {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.plan-config-select {
  flex: 1;
  min-width: 260px;
}

.plan-summary {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 20px;
  margin-top: 12px;
  padding-top: 10px;
  border-top: 1px dashed rgba(244, 91, 143, 0.22);
  color: var(--ink-body);
  font-size: 12px;
}

.plan-summary span {
  overflow-wrap: anywhere;
}

.state-ok-text {
  font-style: normal;
  color: #1f8a52;
  font-weight: 800;
}

.state-warn-text {
  font-style: normal;
  color: #d46b08;
  font-weight: 800;
}

/* ─── 地区昼夜环形图 ───────────────────────────────── */
.region-chart {
  width: 100%;
  height: 320px;
}

.chart-panel {
  container-type: inline-size;
}

@container (max-width: 600px) {
  .region-chart {
    height: 520px;
  }
}

.chart-panel :deep(.ant-empty) {
  margin: 36px auto;
}

/* ─── 电脑端玻璃表格 ───────────────────────────────── */
.table-wrap {
  overflow-x: auto;
  border-radius: 15px;
  border: 1px solid rgba(244, 91, 143, 0.18);
  background: rgba(255, 255, 255, 0.65);
}

.fish-table {
  width: 100%;
  min-width: 1060px;
  border-collapse: collapse;
  font-size: 13px;
}

.fish-table thead tr {
  background: rgba(255, 237, 244, 0.85);
}

.fish-table th {
  padding: 11px 14px;
  text-align: left;
  color: var(--ink-title);
  font-weight: 800;
  font-size: 12.5px;
  border-bottom: 1.5px solid rgba(244, 91, 143, 0.22);
  white-space: nowrap;
}

.fish-table th.col-point { min-width: 210px; }
.fish-table th.col-fish { min-width: 230px; }
.fish-table th.col-baits { min-width: 130px; }
.fish-table th.col-period { min-width: 185px; }
.fish-table th.col-actions { min-width: 130px; }

.fish-table td {
  padding: 11px 14px;
  border-bottom: 1px solid rgba(244, 91, 143, 0.1);
  vertical-align: top;
}

.fish-table tbody tr:last-child td {
  border-bottom: none;
}

.fish-table tbody tr:hover td {
  background: rgba(255, 255, 255, 0.92);
}

.td-point {
  max-width: 260px;
}

.point-name {
  display: block;
  color: var(--ink-title);
  line-height: 1.5;
  font-weight: 700;
}

.point-subline {
  color: var(--ink-sub);
  font-size: 11.5px;
  font-weight: 600;
  margin-top: 4px;
}

.fish-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.fish-badge {
  display: inline-block;
  padding: 2px 9px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 700;
  background: rgba(255, 240, 246, 0.9);
  color: var(--pink);
  border: 1px solid rgba(244, 91, 143, 0.26);
  white-space: nowrap;
}

.td-baits {
  color: var(--ink-body);
  font-size: 12px;
  font-weight: 600;
  line-height: 1.7;
}

.td-period {
  min-width: 185px;
}

.td-actions {
  white-space: nowrap;
}

.td-empty {
  text-align: center;
  color: var(--ink-sub);
  padding: 40px 0;
  font-weight: 600;
}

/* 手机端钓点卡片列表默认隐藏 */
.mobile-point-list {
  display: none;
}

/* ─── 分页控件 ─────────────────────────────────────── */
.pagination {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-wrap: wrap;
  gap: 12px;
  margin-top: 16px;
  padding-top: 14px;
  border-top: 1px dashed rgba(244, 91, 143, 0.24);
}

.page-info {
  color: var(--ink-sub);
  font-size: 12.5px;
  font-weight: 700;
}

.page-size-select {
  height: 35px;
  padding: 0 10px;
  border: 1px solid rgba(244, 91, 143, 0.28);
  border-radius: 12px;
  color: var(--ink-body);
  background: rgba(255, 255, 255, 0.9);
  font-size: 12.5px;
  font-weight: 700;
  cursor: pointer;
  outline: none;
}

/* ─── 历史点名折叠面板 ─────────────────────────────── */
.history-panel summary {
  cursor: pointer;
  font-weight: 800;
  color: var(--ink-title);
}

.history-list {
  display: grid;
  gap: 10px;
  margin-top: 14px;
}

.history-list article {
  padding: 12px 14px;
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.85);
  border: 1px solid rgba(244, 91, 143, 0.2);
  overflow-wrap: anywhere;
}

.history-list strong {
  display: block;
  margin-bottom: 6px;
  color: var(--ink-title);
  font-size: 12.5px;
}

.history-list p {
  font-size: 12px;
  margin-top: 4px;
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

/* ─── 脚本配置页签 ─────────────────────────────────── */
.configuration-select {
  width: min(100%, 720px);
  margin-bottom: 12px;
}

.settings-groups {
  background: transparent !important;
}

.settings-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px 24px;
  padding-top: 8px;
}

.settings-grid .wide-field {
  grid-column: 1 / -1;
}

.settings-grid :deep(.ant-form-item-label > label) {
  height: auto;
  white-space: pre-line;
  line-height: 1.6;
  color: var(--ink-title);
  font-weight: 700;
}

.settings-grid :deep(.ant-select) {
  width: 100%;
}

.field-hint {
  display: block;
  color: var(--ink-sub);
  margin-top: 6px;
}

.save-bar {
  position: sticky;
  bottom: 12px;
  padding: 14px 18px;
  margin-top: 16px;
  border-radius: 16px;
  z-index: 2;
}

.save-bar > div {
  display: flex;
  gap: 10px;
  flex-shrink: 0;
}

/* ─── 平板适配 (≤ 1024px) ───────────────────────── */
@media (max-width: 1024px) {
  .summary-grid,
  .diagnostics-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .filter-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .toolbar-end {
    width: 100%;
  }
}

/* ─── 手机端适配 (≤ 768px) ───────────────────────── */
@media (max-width: 768px) {
  .fishing-page {
    padding: 10px 0 36px;
  }

  .fishing-header,
  .fishing-tabs {
    width: 94%;
  }

  .fishing-header {
    padding: 13px 14px;
    border-radius: 18px;
    margin-bottom: 10px;
  }

  .heading-row {
    align-items: flex-start;
    flex-direction: column;
    gap: 10px;
  }

  .header-meta {
    justify-content: flex-start;
  }

  .panel {
    padding: 14px;
    border-radius: 18px;
    margin-bottom: 12px;
  }

  .summary-grid {
    gap: 10px;
    margin-bottom: 12px;
  }

  .summary-card {
    padding: 12px;
  }

  .summary-card strong {
    font-size: 24px;
  }

  .diagnostics-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }

  .filter-grid,
  .settings-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: 8px;
  }

  .section-heading {
    align-items: flex-start;
    gap: 10px;
  }

  .section-heading > .page-btn {
    flex-shrink: 0;
  }

  .plan-toolbar {
    align-items: stretch;
  }

  .plan-config-select {
    min-width: 0;
    width: 100%;
  }

  .plan-toolbar .ant-btn {
    width: 100%;
  }

  .region-chart {
    height: 500px;
  }

  .save-bar {
    flex-direction: column;
    align-items: stretch;
    bottom: 8px;
  }

  .save-bar > div {
    justify-content: flex-end;
  }

  .profile-control {
    width: 100%;
  }

  .profile-control :deep(.ant-select) {
    flex: 1;
    width: 0;
  }

  .toolbar-end {
    gap: 8px;
  }

  /* 手机端隐藏宽表格，启用免横向滚动的玻璃卡片列表 */
  .desktop-table-wrap {
    display: none;
  }

  .mobile-point-list {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .mobile-empty {
    text-align: center;
    padding: 36px 12px;
    color: var(--ink-sub);
    font-size: 13px;
    font-weight: 600;
  }

  .mobile-point-card {
    padding: 12px;
    border-radius: 15px;
    background: rgba(255, 255, 255, 0.88);
    border: 1px solid rgba(244, 91, 143, 0.22);
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .m-point-top {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 8px;
  }

  .m-point-title-wrap {
    min-width: 0;
  }

  .m-point-name {
    margin: 0;
    font-size: 14px;
    font-weight: 800;
    color: var(--ink-title);
    line-height: 1.35;
  }

  .m-point-sub {
    display: block;
    margin-top: 2px;
    font-size: 11.5px;
    font-weight: 600;
    color: var(--ink-sub);
  }

  .m-point-actions {
    display: inline-flex;
    gap: 6px;
    flex-shrink: 0;
  }

  .m-mini-btn {
    padding: 3px 9px;
    border-radius: 9px;
    border: 1px solid rgba(244, 91, 143, 0.3);
    background: #fff;
    color: var(--pink);
    font-size: 11.5px;
    font-weight: 700;
    cursor: pointer;
  }

  .m-mini-btn.is-danger {
    color: #cf1322;
    border-color: rgba(207, 19, 34, 0.28);
    background: #fff5f6;
  }

  .m-fish-row {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
  }

  .m-bait-line {
    font-size: 12px;
    font-weight: 600;
    color: var(--ink-body);
  }

  .m-period-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
    padding-top: 8px;
    border-top: 1px dashed rgba(244, 91, 143, 0.2);
  }

  .m-period-box {
    padding: 8px 10px;
    border-radius: 11px;
    background: rgba(255, 237, 244, 0.55);
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .m-period-label {
    font-size: 11.5px;
    font-weight: 800;
    color: var(--ink-title);
  }
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.fishing-page) {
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
html[data-theme="dark"] .fishing-page {
  --pink: var(--abgi-accent-text);
  --pink-bg: var(--abgi-bg);
  --ink: var(--abgi-text);
  --ink-deep: var(--abgi-text);
  --ink-title: var(--abgi-text);
  --ink-body: var(--abgi-text);
  --ink-sub: var(--abgi-text-secondary);
  --ink-soft: var(--abgi-text-secondary);
  --ink-faint: var(--abgi-text-muted);
  --glass-bg: var(--abgi-surface);
  --glass-border: var(--abgi-border);
  --glass-shadow: var(--abgi-shadow);
  --card-bg: var(--abgi-surface);
  --stroke: var(--abgi-border);
  --stroke-pink: var(--abgi-border);
  --shadow-card: var(--abgi-shadow);
}

html[data-theme="dark"] .fishing-page {
  color: var(--abgi-text);
  background: var(--abgi-bg-gradient);
}

html[data-theme="dark"] .fishing-page .bg-pattern,
html[data-theme="dark"] .fishing-page .bg-glow {
  background: none;
}

html[data-theme="dark"] .fishing-page .glass-card {
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  box-shadow: var(--abgi-shadow);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
}

html[data-theme="dark"] .fishing-page .back-btn,
html[data-theme="dark"] .fishing-page .page-btn,
html[data-theme="dark"] .fishing-page .m-mini-btn {
  border-color: var(--abgi-border);
  background: var(--abgi-surface-2);
  color: var(--abgi-text);
}

html[data-theme="dark"] .fishing-page .back-btn:hover,
html[data-theme="dark"] .fishing-page .page-btn:hover:not(:disabled) {
  background: var(--abgi-surface-hover);
  border-color: var(--abgi-border);
}

html[data-theme="dark"] .fishing-page .eyebrow,
html[data-theme="dark"] .fishing-page h1,
html[data-theme="dark"] .fishing-page h2,
html[data-theme="dark"] .fishing-page .profile-control label,
html[data-theme="dark"] .fishing-page .summary-card strong,
html[data-theme="dark"] .fishing-page .diag-tile strong,
html[data-theme="dark"] .fishing-page .point-name,
html[data-theme="dark"] .fishing-page .td-baits,
html[data-theme="dark"] .fishing-page .history-panel summary,
html[data-theme="dark"] .fishing-page .history-list strong,
html[data-theme="dark"] .fishing-page .settings-grid .ant-form-item-label > label,
html[data-theme="dark"] .fishing-page .m-point-name,
html[data-theme="dark"] .fishing-page .m-bait-line,
html[data-theme="dark"] .fishing-page .m-period-label {
  color: var(--abgi-text);
}

html[data-theme="dark"] .fishing-page p,
html[data-theme="dark"] .fishing-page .muted,
html[data-theme="dark"] .fishing-page .card-top span,
html[data-theme="dark"] .fishing-page .summary-card small,
html[data-theme="dark"] .fishing-page .diag-tile span,
html[data-theme="dark"] .fishing-page .point-subline,
html[data-theme="dark"] .fishing-page .td-empty,
html[data-theme="dark"] .fishing-page .page-info,
html[data-theme="dark"] .fishing-page .field-hint,
html[data-theme="dark"] .fishing-page .mobile-empty,
html[data-theme="dark"] .fishing-page .m-point-sub {
  color: var(--abgi-text-secondary);
}

html[data-theme="dark"] .fishing-page .meta-pill {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
  color: var(--abgi-text);
}

html[data-theme="dark"] .fishing-page .pill-chip,
html[data-theme="dark"] .fishing-page .pill-chip.pill-warn,
html[data-theme="dark"] .fishing-page .fish-badge {
  background: var(--abgi-surface-2);
  color: var(--abgi-text);
  border-color: var(--abgi-border);
}

html[data-theme="dark"] .fishing-page .pill-chip.pill-ok {
  background: var(--abgi-surface-2);
  color: #30d158;
  border-color: var(--abgi-border);
}

html[data-theme="dark"] .fishing-page .fishing-tabs .ant-tabs-nav,
html[data-theme="dark"] .fishing-page .diag-tile,
html[data-theme="dark"] .fishing-page .history-list article {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
}

html[data-theme="dark"] .fishing-page .fishing-tabs .ant-tabs-tab {
  color: var(--abgi-text-secondary) !important;
}

html[data-theme="dark"] .fishing-page .fishing-tabs .ant-tabs-tab:hover {
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-hover);
}

html[data-theme="dark"] .fishing-page .fishing-tabs .ant-tabs-tab-active {
  background: var(--abgi-accent-soft) !important;
  box-shadow: none;
}

html[data-theme="dark"] .fishing-page .fishing-tabs .ant-tabs-tab-active .ant-tabs-tab-btn {
  color: var(--abgi-accent-text) !important;
  text-shadow: none !important;
}

html[data-theme="dark"] .fishing-page .refresh-btn,
html[data-theme="dark"] .fishing-page .primary-pink-btn {
  background: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .fishing-page .refresh-btn:disabled,
html[data-theme="dark"] .fishing-page .primary-pink-btn:disabled {
  box-shadow: none !important;
}

html[data-theme="dark"] .fishing-page .summary-card,
html[data-theme="dark"] .fishing-page .pagination,
html[data-theme="dark"] .fishing-page .m-period-grid {
  border-top-color: var(--abgi-separator);
}

html[data-theme="dark"] .fishing-page .summary-card:hover,
html[data-theme="dark"] .fishing-page .fish-table tbody tr:hover td {
  background: var(--abgi-surface-hover);
}

html[data-theme="dark"] .fishing-page .filter-grid .ant-select-selector,
html[data-theme="dark"] .fishing-page .filter-grid .ant-input-affix-wrapper,
html[data-theme="dark"] .fishing-page .filter-grid .ant-input,
html[data-theme="dark"] .fishing-page .profile-control .ant-select-selector,
html[data-theme="dark"] .fishing-page .configuration-select .ant-select-selector,
html[data-theme="dark"] .fishing-page .plan-config-select .ant-select-selector {
  border-color: var(--abgi-field-border) !important;
  background: var(--abgi-field) !important;
}

html[data-theme="dark"] .fishing-page .plan-summary {
  border-top-color: var(--abgi-separator);
  color: var(--abgi-text);
}

html[data-theme="dark"] .fishing-page .state-ok-text {
  color: #30d158;
}

html[data-theme="dark"] .fishing-page .state-warn-text {
  color: #ff9f0a;
}

html[data-theme="dark"] .fishing-page .table-wrap {
  border-color: var(--abgi-border);
  background: var(--abgi-surface-2);
}

html[data-theme="dark"] .fishing-page .fish-table thead tr,
html[data-theme="dark"] .fishing-page .m-period-box {
  background: var(--abgi-surface-2);
}

html[data-theme="dark"] .fishing-page .fish-table th {
  color: var(--abgi-text);
  border-bottom-color: var(--abgi-separator);
}

html[data-theme="dark"] .fishing-page .fish-table td {
  border-bottom-color: var(--abgi-separator);
}

html[data-theme="dark"] .fishing-page .page-size-select {
  border-color: var(--abgi-field-border);
  color: var(--abgi-text);
  background: var(--abgi-field);
}

html[data-theme="dark"] .fishing-page .settings-groups {
  background: transparent !important;
}

html[data-theme="dark"] .fishing-page .mobile-point-card {
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}

html[data-theme="dark"] .fishing-page .m-mini-btn.is-danger {
  color: #ff6961;
  border-color: var(--abgi-border);
  background: var(--abgi-surface-2);
}


/* 保留焦点提示与加载反馈，只替换装饰颜色。 */
html[data-theme="dark"] .fishing-page :focus-visible {
  outline-color: var(--abgi-accent-text);
}

html[data-theme="dark"] .fishing-page .state-emoji {
  filter: none;
}

</style>
