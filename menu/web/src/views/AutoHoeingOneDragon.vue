<template>
  <main class="hoe-page">
    <!-- 轻量静态樱花波点与柔光背景（无持续重绘动画，滚动与切换更流畅） -->
    <div class="bg-pattern" aria-hidden="true"></div>
    <div class="bg-glow" aria-hidden="true"></div>

    <!-- 悬浮玻璃顶栏 -->
    <header class="hoe-header glass-card">
      <div class="heading-row">
        <button class="back-btn" type="button" @click="router.push('/')">
          <ArrowLeftOutlined aria-hidden="true" />
          <span>首页</span>
        </button>
        <div class="title-block">
          <div class="eyebrow">BETTERGI · AUTO HOEING</div>
          <h1>
            <img class="title-icon" :src="routeIcon" alt="" />
            <span>锄地一条龙</span>
            <span v-if="dashboard" class="pill-chip">脚本 {{ dashboard.version || '版本未知' }}</span>
          </h1>
          <p>查看路线冷却、运行耗时、怪物收益和拾取物统计。</p>
        </div>
      </div>

      <div class="toolbar">
        <div class="account-control">
          <label for="hoe-account">账户</label>
          <a-select
            id="hoe-account"
            :value="selectedAccount || undefined"
            :options="accountOptions"
            placeholder="暂无账户记录"
            show-search
            option-filter-prop="label"
            :disabled="loading || !accountOptions.length"
            @change="changeAccount"
          />
        </div>
        <a-button class="refresh-btn" :loading="loading" @click="refreshDashboard(true)">
          <template #icon><ReloadOutlined aria-hidden="true" /></template>
          刷新数据
        </a-button>
      </div>
    </header>

    <a-alert
      v-if="error"
      class="notice"
      type="error"
      show-icon
      message="读取失败"
      :description="dashboard ? `${error}（已保留上次成功读取的数据，可点击刷新重试。）` : error"
    />
    <a-alert
      v-for="(warning, index) in visibleWarnings"
      :key="`hoe-warning-${index}`"
      class="notice"
      type="warning"
      show-icon
      :message="warning"
    />

    <div v-if="!dashboard && loading" class="initial-loading glass-card">
      <a-spin tip="正在读取锄地路线和运行记录…" />
    </div>

    <template v-if="dashboard">
      <!-- 四张管理入口玻璃卡片 -->
      <section class="management-row">
        <button class="manage-card glass-card settings-entry" type="button" @click="settingsOpen = true">
          <span class="manage-icon" aria-hidden="true"><SettingOutlined aria-hidden="true" /></span>
          <span class="manage-text">
            <strong>脚本设置</strong>
            <small>查看当前脚本的只读 JSON 配置</small>
          </span>
          <span class="manage-badge">只读</span>
        </button>

        <button class="manage-card glass-card blacklist-entry" type="button" @click="blacklistOpen = true">
          <span class="manage-icon" aria-hidden="true"><StopOutlined aria-hidden="true" /></span>
          <span class="manage-text">
            <strong>黑名单</strong>
            <small>新增或删除后立即保存到当前账户</small>
          </span>
          <span class="manage-badge">{{ dashboard.blacklist?.length || 0 }} 项</span>
        </button>

        <button class="manage-card glass-card pickup-entry" type="button" @click="pickupOpen = true">
          <span class="manage-icon" aria-hidden="true"><InboxOutlined aria-hidden="true" /></span>
          <span class="manage-text">
            <strong>拾取模板</strong>
            <small>选择怪物掉落模板复制到保留目录</small>
          </span>
          <span class="manage-badge">已保留 {{ keptPickupItems.length }} 张</span>
        </button>

        <button class="manage-card glass-card generator-entry" type="button" @click="openGenerator">
          <span class="manage-icon" aria-hidden="true"><CompassOutlined aria-hidden="true" /></span>
          <span class="manage-text">
            <strong>刷新</strong>
            <small>仅供娱乐！！！</small>
          </span>
          <span class="manage-badge">ABGI</span>
        </button>
      </section>

      <a-alert
        v-if="!debugSelectionAvailable"
        class="notice debug-empty-notice"
        type="info"
        show-icon
        message="暂无调试路线分配结果"
        description="请先在锄地脚本中运行“调试路线分配”，看板只展示调试结果中被选中的路线。"
      />

      <template v-if="debugSelectionAvailable">
        <!-- 双栏统计图表玻璃卡片 -->
        <section class="chart-grid">
          <article class="glass-card panel chart-card">
            <div class="section-heading">
              <h2>📊 地区路线数量</h2>
              <span>总路线 / 可执行</span>
            </div>
            <div ref="regionChart" class="chart" role="img" aria-label="地区路线数量图"></div>
          </article>

          <article class="glass-card panel chart-card">
            <div class="section-heading">
              <h2>🎁 拾取物排行</h2>
              <span>筛选路线记录次数</span>
            </div>
            <div ref="lootChart" class="chart" role="img" aria-label="拾取物排行图"></div>
          </article>
        </section>

        <!-- 路线筛选玻璃卡片 -->
        <section class="glass-card panel filter-panel">
          <div class="section-heading">
            <div>
              <h2>🔎 路线筛选</h2>
              <p>按状态、分组、地区、标签、物品或关键词快速查找路线。</p>
            </div>
            <button class="page-btn" type="button" @click="clearFilters">清空筛选</button>
          </div>
          <div class="filter-grid">
            <a-input
              v-model:value="filters.search"
              allow-clear
              aria-label="搜索路线"
              placeholder="搜索路线名称、怪物或物品"
            />
            <a-select
              v-model:value="filters.status"
              :options="statusOptions"
              placeholder="全部状态"
              allow-clear
              aria-label="筛选状态"
            />
            <a-select
              v-model:value="filters.pathGroup"
              :options="toOptions(pathGroupOptions)"
              placeholder="全部路径组"
              allow-clear
              show-search
              option-filter-prop="label"
              aria-label="筛选路径组"
            />
            <a-select
              v-model:value="filters.region"
              :options="toOptions(regionOptions)"
              placeholder="全部地区"
              allow-clear
              show-search
              option-filter-prop="label"
              aria-label="筛选地区"
            />
            <a-select
              v-model:value="filters.tag"
              :options="toOptions(tagOptions)"
              placeholder="全部标签"
              allow-clear
              show-search
              option-filter-prop="label"
              aria-label="筛选标签"
            />
            <a-select
              v-model:value="filters.loot"
              :options="toOptions(lootOptions)"
              placeholder="全部物品"
              allow-clear
              show-search
              option-filter-prop="label"
              aria-label="筛选物品"
            />
          </div>
        </section>

        <!-- 当前筛选汇总玻璃卡片 -->
        <section class="glass-card panel filter-summary-panel">
          <div class="section-heading">
            <div>
              <h2>✨ 当前筛选汇总</h2>
              <p>统计 {{ numberText(filteredSummary.routeCount) }} 条路线；拾取物按路线历史记录次数计算。</p>
            </div>
          </div>
          <div class="filter-summary-grid">
            <article class="filter-summary-card summary-routes">
              <div class="card-top">
                <img class="card-icon" :src="routeIcon" alt="" />
                <span>路线数</span>
              </div>
              <strong>{{ numberText(filteredSummary.routeCount) }}</strong>
            </article>

            <article class="filter-summary-card summary-elite">
              <div class="card-top">
                <img class="card-icon" :src="eliteIcon" alt="" />
                <span>精英</span>
              </div>
              <strong>{{ numberText(filteredSummary.eliteCount) }}</strong>
            </article>

            <article class="filter-summary-card summary-common">
              <div class="card-top">
                <img class="card-icon" :src="monsterIcon" alt="" />
                <span>小怪</span>
              </div>
              <strong>{{ numberText(filteredSummary.commonCount) }}</strong>
            </article>

            <article class="filter-summary-card summary-mora">
              <div class="card-top">
                <img class="card-icon" :src="moraIcon" alt="" />
                <span>预计摩拉</span>
              </div>
              <strong>{{ formatMora(filteredSummary.expectedMora) }}</strong>
            </article>
          </div>

          <div class="summary-loot-list">
            <span v-for="item in filteredSummary.loot" :key="item.name" class="summary-loot-chip">
              {{ item.name }} · {{ numberText(item.count) }} 条路线
            </span>
            <span v-if="!filteredSummary.loot.length" class="muted">暂无拾取物记录</span>
          </div>
        </section>

        <!-- 路线明细玻璃卡片 -->
        <section class="glass-card panel table-panel">
          <div class="section-heading">
            <div>
              <h2>📋 路线详情</h2>
              <p>共筛选出 {{ numberText(filteredRoutes.length) }} 条路线</p>
            </div>
          </div>

          <!-- 电脑端完整玻璃表格 -->
          <div class="table-wrap desktop-table-wrap">
            <table class="route-table">
              <thead>
                <tr>
                  <th>路线</th>
                  <th>状态 / 冷却</th>
                  <th>地区 / 分组</th>
                  <th>标签</th>
                  <th>耗时</th>
                  <th>运行</th>
                  <th>怪物</th>
                  <th>拾取物 / 收益</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="route in pagedRoutes" :key="routeKey(route)">
                  <td class="route-name">
                    <strong :title="routeKey(route)">{{ routeName(route) }}</strong>
                    <small>{{ routeKey(route) }}</small>
                  </td>
                  <td>
                    <span class="status-badge" :class="`status-${routeStatus(route)}`">
                      {{ statusLabel(routeStatus(route)) }}
                    </span>
                    <small v-if="routeStatus(route) === 'cooling'" class="cooldown">
                      {{ cooldownText(route, nowMs) }}
                    </small>
                    <small v-else-if="cooldownValue(route)" class="cooldown">
                      结束：{{ formatDate(cooldownValue(route)) }}
                    </small>
                  </td>
                  <td>
                    <strong>{{ routeRegion(route) || '未分区' }}</strong>
                    <small>
                      {{ routeGroup(route) || '未分组' }}
                      {{ routeSourceGroup(route) && routeSourceGroup(route) !== routeGroup(route) ? ` · 来源 ${routeSourceGroup(route)}` : '' }}
                    </small>
                  </td>
                  <td>
                    <div class="tag-list">
                      <span v-for="tag in routeTags(route)" :key="tag" class="tag-chip">{{ tag }}</span>
                      <span v-if="!routeTags(route).length" class="muted">—</span>
                    </div>
                  </td>
                  <td>
                    <div>预计 {{ formatDuration(routeExpected(route)) }}</div>
                    <small>平均 {{ formatDuration(routeAverage(route)) }}</small>
                    <small v-if="routeRecent(route) !== null">最近 {{ formatDuration(routeRecent(route)) }}</small>
                  </td>
                  <td class="run-count">{{ numberText(routeRuns(route)) }} 次</td>
                  <td>
                    <div class="compact-list">
                      <span
                        v-for="monster in routeMonsters(route)"
                        :key="`${monster.name}-${monster.type}`"
                        :title="monster.mora ? `预计 ${formatMora(monster.mora)}` : ''"
                      >
                        {{ monster.name }} × {{ numberText(monster.count) }}
                        <em v-if="monster.mora"> · {{ formatMora(monster.mora) }}</em>
                      </span>
                      <span v-if="!routeMonsters(route).length" class="muted">—</span>
                    </div>
                  </td>
                  <td>
                    <div class="compact-list">
                      <span v-for="item in routeLoot(route)" :key="`${item.name}-${item.count}`">
                        {{ item.name }} × {{ numberText(item.count) }}
                      </span>
                      <span v-if="!routeLoot(route).length" class="muted">—</span>
                    </div>
                    <small class="mora">预计 {{ formatMora(routeMora(route)) }}</small>
                  </td>
                </tr>
                <tr v-if="!pagedRoutes.length">
                  <td colspan="8" class="empty-row">没有符合筛选条件的路线</td>
                </tr>
              </tbody>
            </table>
          </div>

          <!-- 手机端紧凑路线卡片（免横向滚动） -->
          <div class="mobile-route-list">
            <div v-if="!pagedRoutes.length" class="mobile-empty">没有符合筛选条件的路线</div>
            <article
              v-for="route in pagedRoutes"
              :key="`m-${routeKey(route)}`"
              class="mobile-route-card"
              :class="`m-status-${routeStatus(route)}`"
            >
              <div class="m-route-top">
                <div class="m-route-title-wrap">
                  <h3 class="m-route-title">{{ routeName(route) }}</h3>
                  <span class="m-route-key">{{ routeKey(route) }}</span>
                </div>
                <span class="status-badge" :class="`status-${routeStatus(route)}`">
                  {{ statusLabel(routeStatus(route)) }}
                </span>
              </div>

              <div class="m-route-pills">
                <span class="m-pill">🗺️ {{ routeRegion(route) || '未分区' }} · {{ routeGroup(route) || '未分组' }}</span>
                <span class="m-pill">⏱️ 预计 {{ formatDuration(routeExpected(route)) }}</span>
                <span class="m-pill m-pill-runs">🔄 {{ numberText(routeRuns(route)) }} 次</span>
                <span class="m-pill m-pill-mora">💰 {{ formatMora(routeMora(route)) }}</span>
              </div>

              <div v-if="routeStatus(route) === 'cooling' || cooldownValue(route)" class="m-cooldown-bar">
                <span v-if="routeStatus(route) === 'cooling'">⏳ {{ cooldownText(route, nowMs) }}</span>
                <span v-else>🕒 结束：{{ formatDate(cooldownValue(route)) }}</span>
              </div>

              <div v-if="routeTags(route).length" class="m-tag-row">
                <span v-for="tag in routeTags(route)" :key="tag" class="tag-chip">{{ tag }}</span>
              </div>

              <div v-if="routeMonsters(route).length || routeLoot(route).length" class="m-detail-grid">
                <div v-if="routeMonsters(route).length" class="m-detail-box">
                  <span class="m-detail-label">👾 怪物</span>
                  <span
                    v-for="monster in routeMonsters(route)"
                    :key="`${monster.name}-${monster.type}`"
                    class="m-detail-item"
                  >
                    {{ monster.name }} × {{ numberText(monster.count) }}
                  </span>
                </div>
                <div v-if="routeLoot(route).length" class="m-detail-box">
                  <span class="m-detail-label">🎒 拾取</span>
                  <span
                    v-for="item in routeLoot(route)"
                    :key="`${item.name}-${item.count}`"
                    class="m-detail-item"
                  >
                    {{ item.name }} × {{ numberText(item.count) }}
                  </span>
                </div>
              </div>
            </article>
          </div>

          <div class="pagination">
            <button class="page-btn" type="button" :disabled="page <= 1" @click="page -= 1">
              <ArrowLeftOutlined aria-hidden="true" />
              <span>上一页</span>
            </button>
            <span>第 {{ page }} / {{ totalPages }} 页 · 共 {{ filteredRoutes.length }} 条</span>
            <button class="page-btn" type="button" :disabled="page >= totalPages" @click="page += 1">
              <span>下一页</span>
              <ArrowRightOutlined aria-hidden="true" />
            </button>
            <select v-model.number="pageSize" class="page-size" aria-label="每页路线数">
              <option :value="10">10 条 / 页</option>
              <option :value="20">20 条 / 页</option>
              <option :value="50">50 条 / 页</option>
            </select>
          </div>
        </section>
      </template>

      <!-- 脚本设置弹框 -->
      <a-modal
        v-model:open="settingsOpen"
        title="脚本设置（只读）"
        :width="'min(720px, 94vw)'"
        wrap-class-name="hoe-modal"
        :footer="null"
        destroy-on-close
      >
        <div class="settings-toolbar">
          <span class="muted">以下内容由脚本生成，仅供查看。</span>
          <a-button size="small" @click="copySettings">
            <CopyOutlined aria-hidden="true" /> 复制内容
          </a-button>
        </div>
        <pre class="settings-json">{{ prettyJson(dashboard.settings) }}</pre>
      </a-modal>

      <!-- 黑名单管理弹框 -->
      <a-modal
        v-model:open="blacklistOpen"
        title="黑名单管理"
        :width="'min(640px, 94vw)'"
        wrap-class-name="hoe-modal"
        :footer="null"
        destroy-on-close
      >
        <p class="modal-hint">新增或删除后立即保存到当前账户。</p>
        <div class="management-form">
          <a-input
            v-model:value="blacklistInput"
            :maxlength="128"
            :disabled="blacklistSaving"
            placeholder="输入要加入黑名单的物品，回车快速添加"
            aria-label="新增黑名单"
            @press-enter="addBlacklistItem"
          />
          <a-button type="primary" :loading="blacklistSaving" :disabled="!blacklistInput.trim()" @click="addBlacklistItem">
            添加
          </a-button>
        </div>
        <a-alert v-if="blacklistError" class="modal-alert" type="error" show-icon :message="blacklistError" />
        <div class="blacklist-list">
          <span v-for="item in dashboard.blacklist || []" :key="item" class="blacklist-chip">
            <span class="chip-text">{{ item }}</span>
            <button
              type="button"
              class="chip-delete"
              :disabled="blacklistSaving"
              :aria-label="`删除黑名单 ${item}`"
              @click="removeBlacklistItem(item)"
            >
              <DeleteOutlined aria-hidden="true" />
            </button>
          </span>
        </div>
        <a-empty v-if="!(dashboard.blacklist || []).length" :image="simpleEmptyImage" description="暂无黑名单" />
      </a-modal>

      <!-- 拾取模板管理弹框 -->
      <a-modal
        v-model:open="pickupOpen"
        title="拾取模板管理"
        :width="'min(880px, 96vw)'"
        wrap-class-name="hoe-modal"
        :footer="null"
        destroy-on-close
      >
        <div class="pickup-columns">
          <div class="pickup-column">
            <div class="pickup-column-head">
              <strong>已保留</strong>
              <span class="muted">{{ keptPickupItems.length }} 张</span>
            </div>
            <div class="pickup-kept-list">
              <span v-for="item in keptPickupItems" :key="item.path" class="pickup-chip" :title="item.path">
                <span class="chip-text">{{ item.path }}</span>
                <button
                  type="button"
                  class="chip-delete"
                  :disabled="pickupSaving"
                  :aria-label="`删除拾取模板 ${item.name}`"
                  @click="removePickupItem(item.path)"
                >
                  <DeleteOutlined aria-hidden="true" />
                </button>
              </span>
              <span v-if="!keptPickupItems.length" class="pickup-empty">暂无保留模板</span>
            </div>
          </div>

          <div class="pickup-column">
            <div class="pickup-column-head">
              <strong>可添加</strong>
              <span class="muted">{{ filteredPickupItems.length }} 个源模板</span>
            </div>
            <a-input
              v-model:value="pickupSearch"
              allow-clear
              :disabled="pickupSaving"
              placeholder="搜索源模板路径"
              aria-label="搜索拾取模板"
            />
            <div class="pickup-available-list">
              <div
                v-for="item in filteredPickupItems"
                :key="item.path"
                class="pickup-option"
                :class="{ added: item.added }"
              >
                <span class="pickup-option-name" :title="item.path">{{ item.path }}</span>
                <a-tag v-if="item.added" class="added-tag">已添加</a-tag>
                <button
                  v-else
                  type="button"
                  class="option-add-btn"
                  :disabled="pickupSaving"
                  @click="addPickupItem(item.path)"
                >
                  <PlusOutlined aria-hidden="true" /> 添加
                </button>
              </div>
              <span v-if="!filteredPickupItems.length" class="pickup-empty">没有匹配的源模板</span>
            </div>
          </div>
        </div>
        <a-alert v-if="pickupError" class="modal-alert" type="error" show-icon :message="pickupError" />
      </a-modal>

      <!-- 生成调试路线弹框 -->
      <a-modal
        v-model:open="generatorOpen"
        title="生成调试路线"
        :width="'min(860px, 96vw)'"
        wrap-class-name="hoe-modal"
        :footer="null"
        destroy-on-close
      >
        <a-alert
          class="modal-alert"
          type="info"
          show-icon
          message="生成结果会替换当前调试结果目录"
          description="算法读取路线、怪物图鉴、运行记录和配置参数，不启动 BetterGI。"
        />
        <a-radio-group v-model:value="generatorMode" class="generator-mode" :disabled="generatorLoading">
          <a-radio-button value="group">关联配置组</a-radio-button>
        </a-radio-group>
        <a-alert v-if="generatorError" class="modal-alert" type="error" show-icon :message="generatorError" />

        <template v-if="generatorMode === 'group'">
          <a-select
            v-model:value="generatorGroupKey"
            class="generator-group-select"
            placeholder="选择包含锄地脚本的配置组"
            :options="generatorGroupOptions"
            :disabled="generatorLoading || !generatorGroupOptions.length"
            show-search
            option-filter-prop="label"
            @change="changeGeneratorGroup"
          />
          <a-empty
            v-if="!generatorGroupOptions.length"
            description="没有找到包含锄地一条龙脚本的配置组，请先在 BetterGI 配置组中添加脚本"
            :image="simpleEmptyImage"
          />
          <div v-else class="generator-settings-preview">
            <span>账户：{{ selectedGeneratorProject?.accountName || '默认账户' }}</span>
            <pre>{{ prettyJson(selectedGeneratorProject?.settings || {}) }}</pre>
          </div>
        </template>

        <template v-else>
          <div class="generator-form-grid">
            <a-form-item v-for="field in generatorFields" :key="field.name" :label="field.label">
              <a-switch
                v-if="field.type === 'checkbox'"
                v-model:checked="generatorDraft[field.name]"
                :disabled="generatorLoading"
                checked-children="启用"
                un-checked-children="关闭"
              />
              <a-input v-else v-model:value="generatorDraft[field.name]" :disabled="generatorLoading" />
            </a-form-item>
          </div>
        </template>

        <div class="generator-footer">
          <span class="muted">生成后会自动刷新看板路线和分组统计。</span>
          <a-button
            type="primary"
            :loading="generatorLoading"
            :disabled="generatorMode === 'group' && !generatorGroupKey"
            @click="generateDebugRoutes"
          >
            生成调试路线
          </a-button>
        </div>

        <div class="debug-report-actions">
          <a-button :loading="debugReportLoading" @click="viewDebugReport">
            {{ debugReportVisible ? '刷新分配结果' : '查看当前结果' }}
          </a-button>
          <span v-if="dashboard?.debugReportUpdatedAt" class="muted">
            更新于 {{ formatDate(dashboard.debugReportUpdatedAt) }}
          </span>
        </div>

        <a-collapse v-if="debugReportVisible" class="debug-report-collapse">
          <a-collapse-panel key="report" header="路线分配结果.txt">
            <pre v-if="dashboard?.debugReport" class="debug-report-json">{{ dashboard.debugReport }}</pre>
            <a-empty v-else :image="simpleEmptyImage" description="暂无路线分配结果，请先生成或运行调试路线分配" />
          </a-collapse-panel>
        </a-collapse>
      </a-modal>
    </template>
  </main>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { Empty, message } from 'ant-design-vue';
import {
  ArrowLeftOutlined,
  ArrowRightOutlined,
  CompassOutlined,
  CopyOutlined,
  DeleteOutlined,
  InboxOutlined,
  PlusOutlined,
  ReloadOutlined,
  SettingOutlined,
  StopOutlined
} from '@ant-design/icons-vue';
import * as echarts from 'echarts';
import { useTheme } from '@/composables/useTheme';

// 主题状态仅更新图表配色，切换后同步刷新画布。
const { isDark } = useTheme();
import routeIcon from '../assets/icons/webui-v2/route.png';
import eliteIcon from '../assets/icons/webui-v2/elite.png';
import monsterIcon from '../assets/icons/webui-v2/monster.png';
import moraIcon from '../assets/icons/webui-v2/mora.png';
import { apiMethods } from '../utils/api';
import {
  accountLabel,
  accountValue,
  cooldownText,
  cooldownValue,
  errorText,
  formatDate,
  formatDuration,
  formatMora,
  numberText,
  pick,
  prettyJson,
  regionOrder,
  routeAverage,
  routeCanRun,
  routeExpected,
  routeGroup,
  routeKey,
  routeLoot,
  routeMora,
  routeMonsters,
  routeName,
  routeRegion,
  routeRecent,
  routeRuns,
  routeSourceGroup,
  routeStatus,
  routeTags,
  statusLabel,
  statusOptions,
  toMillis,
  uniqueSorted,
  unwrap
} from './autoHoeingOneDragon.helpers.mjs';

const router = useRouter();
const simpleEmptyImage = Empty.PRESENTED_IMAGE_SIMPLE;
const dashboard = ref(null);
const loading = ref(false);
const error = ref('');
const selectedAccount = ref('');
const settingsOpen = ref(false);
const blacklistOpen = ref(false);
const pickupOpen = ref(false);
const clientNow = ref(Date.now());
const serverOffset = ref(0);
const page = ref(1);
const pageSize = ref(20);
const filters = reactive({
  search: '',
  status: undefined,
  pathGroup: undefined,
  region: undefined,
  tag: undefined,
  loot: undefined
});
const blacklistInput = ref('');
const blacklistSaving = ref(false);
const blacklistError = ref('');
const pickupItems = ref({ kept: [], available: [] });
const pickupSearch = ref('');
const pickupSaving = ref(false);
const pickupError = ref('');
const generatorOpen = ref(false);
const generatorMode = ref('group');
const generatorOptions = ref({ groups: [], defaults: {}, fields: [] });
const generatorGroupKey = ref('');
const generatorDraft = reactive({});
const generatorLoading = ref(false);
const generatorError = ref('');
const debugReportVisible = ref(false);
const debugReportLoading = ref(false);
const regionChart = ref(null);
const lootChart = ref(null);
const charts = [];
let requestId = 0;
let clockTimer = 0;
let resizeObserver = null;
let disposed = false;

const routes = computed(() => (Array.isArray(dashboard.value?.routes) ? dashboard.value.routes : []));
const debugSelectionAvailable = computed(() => dashboard.value?.debugSelection?.available === true);
const visibleWarnings = computed(() =>
  (dashboard.value?.warnings || []).filter((warning) => !String(warning).includes('无法解析怪物片段'))
);
const accountOptions = computed(() => {
  const accounts = Array.isArray(dashboard.value?.accounts) ? dashboard.value.accounts : [];
  return accounts
    .map((item) => {
      const value = accountValue(item);
      return { value, label: accountLabel(item, value) };
    })
    .filter((item) => item.value);
});
const keptPickupItems = computed(() => (Array.isArray(pickupItems.value.kept) ? pickupItems.value.kept : []));
const filteredPickupItems = computed(() => {
  const search = pickupSearch.value.trim().toLowerCase();
  const available = Array.isArray(pickupItems.value.available) ? pickupItems.value.available : [];
  return available.filter((item) => !search || `${item.path} ${item.name}`.toLowerCase().includes(search));
});
const generatorFields = computed(() =>
  Array.isArray(generatorOptions.value.fields) ? generatorOptions.value.fields : []
);
const generatorGroupOptions = computed(() =>
  (generatorOptions.value.groups || []).flatMap((group) =>
    (group.projects || []).map((project) => ({
      label: `${group.groupName} · ${project.name || '锄地脚本'} · ${project.accountName || '默认账户'}`,
      value: `${group.groupName}::${project.arrayPosition}`,
      groupName: group.groupName,
      arrayPosition: project.arrayPosition
    }))
  )
);
const selectedGeneratorProject = computed(() => {
  const option = generatorGroupOptions.value.find((item) => item.value === generatorGroupKey.value);
  if (!option) return null;
  const group = (generatorOptions.value.groups || []).find((item) => item.groupName === option.groupName);
  return (group?.projects || []).find((item) => item.arrayPosition === option.arrayPosition) || null;
});
const nowMs = computed(() => clientNow.value + serverOffset.value);
const filteredRoutes = computed(() =>
  routes.value.filter((route) => {
    const status = routeStatus(route);
    if (filters.status && status !== filters.status) return false;
    if (filters.pathGroup && routeGroup(route) !== filters.pathGroup) return false;
    if (filters.region && routeRegion(route) !== filters.region) return false;
    if (filters.tag && !routeTags(route).includes(filters.tag)) return false;
    if (filters.loot && !routeLoot(route).some((item) => item.name === filters.loot)) return false;
    if (filters.search) {
      const text = [
        routeKey(route),
        routeName(route),
        routeRegion(route),
        routeGroup(route),
        ...routeTags(route),
        ...routeMonsters(route).map((item) => item.name),
        ...routeLoot(route).map((item) => item.name)
      ]
        .join(' ')
        .toLowerCase();
      if (!text.includes(filters.search.trim().toLowerCase())) return false;
    }
    return true;
  })
);
const pagedRoutes = computed(() =>
  filteredRoutes.value.slice((page.value - 1) * pageSize.value, page.value * pageSize.value)
);
const totalPages = computed(() => Math.max(1, Math.ceil(filteredRoutes.value.length / pageSize.value)));
const pathGroupOptions = computed(() => uniqueSorted(routes.value.map((route) => routeGroup(route)).filter(Boolean)));
const regionOptions = computed(() => uniqueSorted(routes.value.map((route) => routeRegion(route)).filter(Boolean)));
const tagOptions = computed(() => uniqueSorted(routes.value.flatMap((route) => routeTags(route))));
const lootOptions = computed(() =>
  uniqueSorted(routes.value.flatMap((route) => routeLoot(route).map((item) => item.name)).filter(Boolean))
);
const filteredSummary = computed(() => {
  const result = { routeCount: filteredRoutes.value.length, eliteCount: 0, commonCount: 0, expectedMora: 0, loot: [] };
  const lootCounts = new Map();
  filteredRoutes.value.forEach((route) => {
    routeMonsters(route).forEach((monster) => {
      if (['elite', '精英', '首领', 'boss'].includes(String(monster.type).toLowerCase())) {
        result.eliteCount += monster.count;
      } else {
        result.commonCount += monster.count;
      }
    });
    result.expectedMora += routeMora(route);
    new Set(routeLoot(route).map((item) => item.name)).forEach((name) => {
      lootCounts.set(name, (lootCounts.get(name) || 0) + 1);
    });
  });
  result.loot = [...lootCounts.entries()]
    .map(([name, count]) => ({ name, count }))
    .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name, 'zh-CN'));
  return result;
});

function toOptions(values) {
  return values.map((value) => ({ label: String(value), value }));
}
function clearFilters() {
  Object.assign(filters, {
    search: '',
    status: undefined,
    pathGroup: undefined,
    region: undefined,
    tag: undefined,
    loot: undefined
  });
}
function rememberAccount(value) {
  try {
    localStorage.setItem('autoHoeingOneDragon.account', value || '');
  } catch {
    /* 隐私模式下忽略本地存储失败。 */
  }
}
function restoreAccount() {
  try {
    return localStorage.getItem('autoHoeingOneDragon.account') || '';
  } catch {
    return '';
  }
}
async function loadGeneratorOptions() {
  try {
    const data = unwrap(await apiMethods.getAutoHoeingGeneratorOptions());
    generatorOptions.value = data || { groups: [], defaults: {}, fields: [] };
    Object.keys(generatorDraft).forEach((key) => delete generatorDraft[key]);
    Object.assign(generatorDraft, data?.defaults || {});
    generatorGroupKey.value = generatorGroupOptions.value[0]?.value || '';
  } catch (cause) {
    generatorError.value = errorText(cause);
  }
}
function openGenerator() {
  generatorError.value = '';
  generatorOpen.value = true;
  if (!generatorOptions.value.fields.length && !generatorOptions.value.groups.length) loadGeneratorOptions();
}
async function viewDebugReport() {
  debugReportLoading.value = true;
  try {
    await refreshDashboard(true);
    debugReportVisible.value = true;
  } finally {
    debugReportLoading.value = false;
  }
}
function changeGeneratorGroup(value) {
  generatorGroupKey.value = value || '';
  generatorError.value = '';
}
async function generateDebugRoutes() {
  if (generatorLoading.value) return;
  generatorLoading.value = true;
  generatorError.value = '';
  try {
    const option = generatorGroupOptions.value.find((item) => item.value === generatorGroupKey.value);
    if (!option) {
      generatorError.value = '请选择包含锄地一条龙脚本的 BetterGI 配置组';
      return;
    }
    const payload =
      generatorMode.value === 'group'
        ? { mode: 'group', groupName: option?.groupName || '', arrayPosition: option?.arrayPosition ?? -1 }
        : { mode: 'manual', accountName: generatorDraft.accountName || '', settings: { ...generatorDraft } };
    const result = unwrap(await apiMethods.generateAutoHoeingDebugRoutes(payload));
    message.success(`调试路线已生成，共 ${result?.debugSelection?.totalRoutes || 0} 条`);
    await refreshDashboard(true);
    debugReportVisible.value = true;
  } catch (cause) {
    generatorError.value = errorText(cause);
  } finally {
    generatorLoading.value = false;
  }
}
function copySettings() {
  const text = prettyJson(dashboard.value?.settings);
  if (text === '暂无数据') {
    message.warning('暂无可复制的设置内容');
    return;
  }
  if (!navigator.clipboard?.writeText) {
    message.error('当前浏览器不支持一键复制，请手动选择文本复制');
    return;
  }
  navigator.clipboard
    .writeText(text)
    .then(() => message.success('设置内容已复制到剪贴板'))
    .catch(() => message.error('复制失败，请手动选择文本复制'));
}

async function refreshDashboard(force = false) {
  if (disposed || (loading.value && !force)) return;
  const currentRequest = ++requestId;
  loading.value = true;
  try {
    const data = unwrap(await apiMethods.getAutoHoeingOneDragonDashboard(selectedAccount.value));
    if (disposed || currentRequest !== requestId) return;
    dashboard.value = data || {};
    pickupItems.value = data?.pickupItems || { kept: [], available: [] };
    blacklistInput.value = '';
    blacklistError.value = '';
    pickupError.value = '';
    const server = toMillis(pick(data, ['serverNow', 'server_now', 'now']));
    serverOffset.value = server ? server - Date.now() : 0;
    clientNow.value = Date.now();
    if (!selectedAccount.value || !accountOptions.value.some((item) => item.value === selectedAccount.value)) {
      selectedAccount.value = String(pick(data, ['account', 'profile']) || accountOptions.value[0]?.value || '');
    }
    rememberAccount(selectedAccount.value);
    error.value = '';
  } catch (cause) {
    if (!disposed && currentRequest === requestId) error.value = errorText(cause);
  } finally {
    if (!disposed && currentRequest === requestId) loading.value = false;
  }
}
function changeAccount(value) {
  selectedAccount.value = value || '';
  refreshDashboard(true);
}
async function saveBlacklistItems(items) {
  if (!selectedAccount.value || blacklistSaving.value) return;
  blacklistSaving.value = true;
  blacklistError.value = '';
  try {
    const saved = unwrap(
      await apiMethods.saveAutoHoeingBlacklist({
        profile: selectedAccount.value,
        version: dashboard.value?.blacklistVersion || '',
        items
      })
    );
    dashboard.value = { ...dashboard.value, blacklist: saved.blacklist || [], blacklistVersion: saved.version || '' };
    blacklistInput.value = '';
    message.success('黑名单已更新');
  } catch (cause) {
    blacklistError.value = errorText(cause);
  } finally {
    blacklistSaving.value = false;
  }
}
async function addBlacklistItem() {
  const item = blacklistInput.value.trim();
  if (!item || (dashboard.value?.blacklist || []).includes(item)) return;
  await saveBlacklistItems([...(dashboard.value?.blacklist || []), item]);
}
async function removeBlacklistItem(item) {
  await saveBlacklistItems((dashboard.value?.blacklist || []).filter((value) => value !== item));
}
async function addPickupItem(path) {
  if (!path || pickupSaving.value) return;
  pickupSaving.value = true;
  pickupError.value = '';
  try {
    pickupItems.value = unwrap(await apiMethods.addAutoHoeingPickupItem(path));
    message.success('模板已复制到保留目录');
  } catch (cause) {
    pickupError.value = errorText(cause);
  } finally {
    pickupSaving.value = false;
  }
}
async function removePickupItem(path) {
  if (pickupSaving.value) return;
  pickupSaving.value = true;
  pickupError.value = '';
  try {
    pickupItems.value = unwrap(await apiMethods.deleteAutoHoeingPickupItem(path));
    message.success('模板已从保留目录删除');
  } catch (cause) {
    pickupError.value = errorText(cause);
  } finally {
    pickupSaving.value = false;
  }
}
function renderChart(element, option) {
  if (!element) return null;
  let chart = charts.find((item) => item.getDom() === element);
  if (!chart) {
    chart = echarts.init(element);
    charts.push(chart);
  }
  chart.setOption(option, true);
  return chart;
}
function regionDistribution() {
  const counts = new Map();
  filteredRoutes.value.forEach((route) => {
    const name = routeRegion(route) || '未知地区';
    const current = counts.get(name) || { total: 0, available: 0 };
    current.total += 1;
    if (routeCanRun(route)) current.available += 1;
    counts.set(name, current);
  });
  return regionOrder.filter((name) => counts.has(name)).map((name) => ({ name, ...counts.get(name) }));
}
function lootDistribution() {
  return filteredSummary.value.loot.slice(0, 12).map((item) => ({ name: item.name, value: item.count }));
}
async function renderCharts() {
  await nextTick();
  if (disposed || !dashboard.value) return;
  const regionData = regionDistribution();
  const lootData = lootDistribution();
  renderChart(regionChart.value, {
    animation: false,
    tooltip: {
      trigger: 'axis',
      backgroundColor: isDark.value ? '#1b2540' : 'rgba(255, 250, 253, 0.96)',
      borderColor: isDark.value ? 'rgba(160, 185, 235, 0.22)' : 'rgba(244, 91, 143, 0.35)',
      textStyle: { color: isDark.value ? '#e3e9f6' : '#36222c', fontSize: 12 }
    },
    legend: { bottom: 0, textStyle: { color: isDark.value ? '#e3e9f6' : '#593a4a', fontWeight: 600 } },
    grid: { top: 24, left: 42, right: 16, bottom: 48 },
    xAxis: {
      type: 'category',
      data: regionData.map((item) => item.name),
      axisLine: { lineStyle: { color: isDark.value ? 'rgba(160, 185, 235, 0.22)' : 'rgba(244, 91, 143, 0.25)' } },
      axisLabel: { interval: 0, rotate: 28, color: isDark.value ? '#93a2c3' : '#593a4a' }
    },
    yAxis: {
      type: 'value',
      minInterval: 1,
      splitLine: { lineStyle: { color: isDark.value ? 'rgba(160, 185, 235, 0.14)' : 'rgba(244, 91, 143, 0.12)', type: 'dashed' } },
      axisLabel: { color: isDark.value ? '#93a2c3' : '#866374' }
    },
    series: [
      {
        name: '总路线',
        type: 'bar',
        data: regionData.map((item) => item.total),
        itemStyle: { color: '#ff85ad', borderRadius: [6, 6, 0, 0] },
        label: { show: true, position: 'top', color: isDark.value ? '#e3e9f6' : '#593a4a', fontWeight: 700 }
      },
      {
        name: '可执行',
        type: 'bar',
        data: regionData.map((item) => item.available),
        itemStyle: { color: '#22c55e', borderRadius: [6, 6, 0, 0] },
        label: { show: true, position: 'top', color: isDark.value ? '#86efac' : '#1f8a52', fontWeight: 700 }
      }
    ]
  });

  renderChart(lootChart.value, {
    animation: false,
    tooltip: {
      trigger: 'axis',
      backgroundColor: isDark.value ? '#1b2540' : 'rgba(255, 250, 253, 0.96)',
      borderColor: isDark.value ? 'rgba(160, 185, 235, 0.22)' : 'rgba(244, 91, 143, 0.35)',
      textStyle: { color: isDark.value ? '#e3e9f6' : '#36222c', fontSize: 12 }
    },
    grid: { top: 12, left: 82, right: 28, bottom: 20 },
    xAxis: {
      type: 'value',
      minInterval: 1,
      splitLine: { lineStyle: { color: isDark.value ? 'rgba(160, 185, 235, 0.14)' : 'rgba(244, 91, 143, 0.12)', type: 'dashed' } },
      axisLabel: { color: isDark.value ? '#93a2c3' : '#866374' }
    },
    yAxis: {
      type: 'category',
      data: lootData.slice().reverse().map((item) => item.name),
      axisLine: { lineStyle: { color: isDark.value ? 'rgba(160, 185, 235, 0.22)' : 'rgba(244, 91, 143, 0.25)' } },
      axisLabel: { width: 72, overflow: 'truncate', color: isDark.value ? '#93a2c3' : '#593a4a', fontWeight: 600 }
    },
    series: [
      {
        type: 'bar',
        data: lootData.slice().reverse().map((item) => item.value),
        itemStyle: { color: '#f45b8f', borderRadius: [0, 6, 6, 0] },
        label: { show: true, position: 'right', color: isDark.value ? '#e3e9f6' : '#593a4a', fontWeight: 700 }
      }
    ]
  });
}
function resizeCharts() {
  charts.forEach((chart) => chart.resize());
}
function updateClock() {
  clientNow.value = Date.now();
}
watch(
  [filteredRoutes, pageSize],
  () => {
    page.value = Math.min(page.value, totalPages.value);
    renderCharts();
  },
  { deep: true }
);
watch(
  filters,
  () => {
    page.value = 1;
    renderCharts();
  },
  { deep: true }
);

// 主题状态仅更新图表配色，切换后同步刷新画布。
watch(isDark, renderCharts);

onMounted(() => {
  selectedAccount.value = restoreAccount();
  refreshDashboard();
  loadGeneratorOptions();
  clockTimer = window.setInterval(updateClock, 1000);
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(resizeCharts);
    [regionChart, lootChart].forEach((element) => {
      if (element.value) resizeObserver.observe(element.value);
    });
  }
  window.addEventListener('resize', resizeCharts);
});
onUnmounted(() => {
  disposed = true;
  requestId += 1;
  window.clearInterval(clockTimer);
  resizeObserver?.disconnect();
  window.removeEventListener('resize', resizeCharts);
  charts.forEach((chart) => chart.dispose());
  charts.splice(0, charts.length);
});
</script>

<style scoped>
/* ─── 清透樱花粉玻璃卡片主题变量 ─────────────────── */
.hoe-page {
  --pink: #f45b8f;
  --pink-bg: #ffedf4;
  --ink-title: #36222c;
  --ink-body: #593a4a;
  --ink-sub: #866374;
  --glass-bg: rgba(255, 255, 255, 0.78);
  --glass-border: rgba(255, 255, 255, 0.94);
  --glass-shadow: 0 8px 24px rgba(235, 95, 148, 0.09);

  position: relative;
  min-height: 100vh;
  min-height: 100dvh;
  padding: 16px 0 48px;
  color: var(--ink-title);
  background-color: var(--pink-bg);
  font-family: "PingFang SC", "Microsoft YaHei", -apple-system, BlinkMacSystemFont, sans-serif;
  overflow-x: hidden;
  -webkit-tap-highlight-color: transparent;
}

.hoe-page *,
.hoe-page *::before,
.hoe-page *::after {
  box-sizing: border-box;
}

button,
select {
  font-family: inherit;
}

/* 静态樱花波点与柔光背景（零性能负担） */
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

.hoe-header,
.notice,
.initial-loading,
section {
  position: relative;
  z-index: 1;
  width: 92%;
  max-width: 1360px;
  margin-left: auto;
  margin-right: auto;
}

/* ─── 悬浮玻璃顶栏 ───────────────────────────────── */
.hoe-header {
  margin-bottom: 16px;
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
  color: var(--ink-title);
  font-size: clamp(20px, 2.5vw, 26px);
  font-weight: 800;
  line-height: 1.25;
}

.title-icon {
  width: 32px;
  height: 32px;
  object-fit: contain;
  flex: 0 0 auto;
}

.heading-row p {
  margin: 0;
  color: var(--ink-sub);
  font-size: 12.5px;
  font-weight: 600;
}

.toolbar {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  flex-wrap: wrap;
}

.account-control {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--ink-body);
  font-size: 13px;
  font-weight: 700;
}

.account-control :deep(.ant-select) {
  width: min(230px, 54vw);
}

.account-control :deep(.ant-select-selector),
.filter-grid :deep(.ant-select-selector),
.filter-grid :deep(.ant-input-affix-wrapper),
.filter-grid :deep(.ant-input) {
  border-radius: 12px !important;
  border-color: rgba(244, 91, 143, 0.25) !important;
  background: rgba(255, 255, 255, 0.88) !important;
}

.filter-grid :deep(.ant-select) {
  min-width: 0;
  width: 100%;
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

.refresh-btn {
  height: 36px;
  border: none !important;
  border-radius: 12px !important;
  background: linear-gradient(135deg, #ff7aa8, #f45b8f) !important;
  color: #fff !important;
  font-weight: 700 !important;
  box-shadow: 0 4px 12px rgba(244, 91, 143, 0.26) !important;
  transition: transform 0.15s ease !important;
}

.refresh-btn:hover:not(:disabled) {
  transform: translateY(-1px);
}

.notice {
  margin-bottom: 14px;
  border-radius: 16px;
}

.initial-loading {
  margin: 48px auto;
  padding: 64px 20px;
  text-align: center;
}

/* ─── 四张管理入口玻璃卡片 ─────────────────────────── */
.management-row {
  margin-bottom: 16px;
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
}

.manage-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 14px 16px;
  cursor: pointer;
  font: inherit;
  text-align: left;
  transition: transform 0.15s ease, background 0.15s ease, border-color 0.15s ease;
}

.manage-card:hover {
  transform: translateY(-2px);
  background: rgba(255, 255, 255, 0.9);
  border-color: rgba(244, 91, 143, 0.38);
}

.manage-card:active {
  transform: scale(0.99);
}

.manage-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 42px;
  height: 42px;
  border-radius: 13px;
  color: var(--entry-color);
  font-size: 20px;
  line-height: 1;
  background: var(--entry-bg);
  border: 1px solid #fff;
  flex-shrink: 0;
}

.manage-icon :deep(svg) {
  display: block;
}

.manage-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
}

.manage-text strong {
  color: var(--ink-title);
  font-size: 14.5px;
  font-weight: 800;
}

.manage-text small {
  color: var(--ink-sub);
  font-size: 11.5px;
  font-weight: 600;
  line-height: 1.4;
}

.manage-badge {
  flex-shrink: 0;
  padding: 3px 10px;
  border: 1px solid var(--entry-border);
  border-radius: 999px;
  color: var(--entry-color);
  background: var(--entry-bg);
  font-size: 11.5px;
  font-weight: 700;
  white-space: nowrap;
}

.settings-entry { --entry-bg: #fff0f6; --entry-color: #f45b8f; --entry-border: rgba(244, 91, 143, 0.28); }
.blacklist-entry { --entry-bg: #fff1f0; --entry-color: #cf1322; --entry-border: rgba(207, 19, 34, 0.25); }
.pickup-entry { --entry-bg: #eefbf5; --entry-color: #1f8a52; --entry-border: rgba(31, 138, 82, 0.25); }
.generator-entry { --entry-bg: #eef5ff; --entry-color: #2563eb; --entry-border: rgba(37, 99, 235, 0.25); }

/* ─── 通用面板与小节标题 ───────────────────────────── */
.panel {
  padding: 18px 20px;
  margin-bottom: 16px;
}

.section-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
}

.section-heading h2 {
  margin: 0 0 3px;
  color: var(--ink-title);
  font-size: 16px;
  font-weight: 800;
}

.section-heading p,
.section-heading > span {
  margin: 0;
  color: var(--ink-sub);
  font-size: 12px;
  font-weight: 600;
}

/* ─── 双栏图表 ─────────────────────────────────────── */
.chart-grid {
  margin-bottom: 16px;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.chart-card {
  margin-bottom: 0;
  min-width: 0;
}

.chart {
  width: 100%;
  height: 265px;
}

/* ─── 筛选网格 ─────────────────────────────────────── */
.filter-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}

/* ─── 动态汇总卡片 ─────────────────────────────────── */
.filter-summary-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}

.filter-summary-card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 14px 16px;
  border: 1px solid rgba(255, 255, 255, 0.92);
  border-top: 3px solid var(--accent);
  border-radius: 16px;
  background: rgba(255, 255, 255, 0.85);
  transition: transform 0.15s ease, background 0.15s ease;
}

.filter-summary-card:hover {
  transform: translateY(-2px);
  background: #fff;
}

.card-top {
  display: flex;
  align-items: center;
  gap: 8px;
}

.card-icon {
  display: block;
  width: 28px;
  height: 28px;
  object-fit: contain;
  flex: 0 0 auto;
}

.filter-summary-card span {
  color: var(--ink-sub);
  font-size: 12.5px;
  font-weight: 700;
}

.filter-summary-card strong {
  color: var(--accent);
  font-size: 24px;
  font-weight: 800;
  line-height: 1.2;
  font-variant-numeric: tabular-nums;
}

.summary-routes { --accent: #2563eb; }
.summary-elite { --accent: #f45b8f; }
.summary-common { --accent: #7c3aed; }
.summary-mora { --accent: #d97706; }

.summary-loot-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 14px;
  padding-top: 12px;
  border-top: 1px dashed rgba(244, 91, 143, 0.22);
}

.summary-loot-chip {
  padding: 4px 11px;
  border: 1px solid rgba(244, 91, 143, 0.26);
  border-radius: 999px;
  color: var(--ink-body);
  background: rgba(255, 255, 255, 0.85);
  font-size: 12px;
  font-weight: 700;
}

/* ─── 电脑端玻璃表格 ───────────────────────────────── */
.table-wrap {
  overflow-x: auto;
  border-radius: 15px;
  border: 1px solid rgba(244, 91, 143, 0.18);
  background: rgba(255, 255, 255, 0.65);
}

.route-table {
  width: 100%;
  min-width: 1080px;
  border-collapse: collapse;
  font-size: 13px;
}

.route-table th {
  padding: 11px 12px;
  color: var(--ink-title);
  font-weight: 800;
  font-size: 12.5px;
  text-align: left;
  white-space: nowrap;
  background: rgba(255, 237, 244, 0.85);
  border-bottom: 1.5px solid rgba(244, 91, 143, 0.22);
}

.route-table td {
  padding: 11px 12px;
  vertical-align: top;
  border-bottom: 1px solid rgba(244, 91, 143, 0.1);
}

.route-table tbody tr:last-child td {
  border-bottom: none;
}

.route-table tbody tr:hover td {
  background: rgba(255, 255, 255, 0.92);
}

.route-name strong,
.route-table td > strong {
  display: block;
  color: var(--ink-title);
  font-weight: 700;
  line-height: 1.45;
}

.route-table small {
  display: block;
  margin-top: 3px;
  color: var(--ink-sub);
  font-size: 11.5px;
  line-height: 1.4;
}

.status-badge,
.tag-chip {
  display: inline-block;
  padding: 2px 9px;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 700;
  white-space: nowrap;
}

.status-available {
  color: #1f8a52;
  background: #e2f7ec;
  border: 1px solid rgba(31, 138, 82, 0.25);
}

.status-cooling {
  color: #d46b08;
  background: #fff7e6;
  border: 1px solid #ffd591;
}

.status-unrecorded {
  color: #7a6670;
  background: rgba(255, 255, 255, 0.85);
  border: 1px solid rgba(134, 99, 116, 0.25);
}

.status-invalid {
  color: #cf1322;
  background: #fff1f0;
  border: 1px solid #ffa39e;
}

.cooldown {
  color: #d46b08 !important;
  font-weight: 600;
}

.tag-list,
.compact-list {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  min-width: 90px;
}

.tag-chip {
  color: var(--pink);
  background: rgba(255, 240, 246, 0.9);
  border: 1px solid rgba(244, 91, 143, 0.28);
}

.compact-list span {
  display: block;
  width: 100%;
  color: var(--ink-body);
  font-size: 12px;
  font-weight: 600;
  line-height: 1.5;
}

.compact-list em {
  font-style: normal;
  color: #b45309;
}

.run-count {
  color: #7c3aed;
  font-weight: 800;
  white-space: nowrap;
}

.mora {
  color: #b45309 !important;
  font-weight: 700;
  white-space: nowrap;
}

.muted {
  color: var(--ink-sub);
}

.empty-row {
  padding: 42px !important;
  color: var(--ink-sub);
  text-align: center;
  font-weight: 600;
}

/* 手机端路线卡片默认隐藏 */
.mobile-route-list {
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
  color: var(--ink-sub);
  font-size: 12.5px;
  font-weight: 700;
}

.page-size {
  height: 35px;
  border: 1px solid rgba(244, 91, 143, 0.28);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.9);
  color: var(--ink-body);
  font-weight: 700;
  padding: 0 10px;
  outline: none;
}

/* ─── 弹框统一样式 ─────────────────────────────────── */
:global(.hoe-modal .ant-modal) {
  max-width: calc(100vw - 24px);
}

:global(.hoe-modal .ant-modal-content) {
  border-radius: 22px !important;
  border: 1.5px solid rgba(255, 255, 255, 0.95) !important;
  background: linear-gradient(160deg, rgba(255, 251, 253, 0.96), rgba(255, 240, 246, 0.94)) !important;
  box-shadow: 0 20px 48px rgba(54, 34, 44, 0.18) !important;
  backdrop-filter: blur(16px);
}

:global(.hoe-modal .ant-modal-header) {
  background: transparent !important;
  padding-bottom: 12px;
  border-bottom: 1px solid rgba(244, 91, 143, 0.2);
}

:global(.hoe-modal .ant-modal-title) {
  color: var(--ink-title) !important;
  font-weight: 800 !important;
}

:global(.hoe-modal .ant-btn-primary) {
  border: none !important;
  border-radius: 11px !important;
  background: linear-gradient(135deg, #ff7aa8, #f45b8f) !important;
  font-weight: 700 !important;
}

.settings-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
}

.settings-toolbar :deep(.ant-btn),
.management-form :deep(.ant-btn) {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
}

.settings-toolbar .muted {
  font-size: 12px;
}

.settings-json {
  max-height: 420px;
  margin: 0;
  padding: 14px;
  overflow: auto;
  border: 1px solid rgba(244, 91, 143, 0.22);
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.88);
  color: var(--ink-body);
  font: 12px/1.7 ui-monospace, SFMono-Regular, Consolas, monospace;
  white-space: pre-wrap;
  word-break: break-word;
}

.modal-hint {
  margin: 0 0 12px;
  color: var(--ink-sub);
  font-size: 12px;
}

.modal-alert {
  margin-top: 12px;
}

.management-form {
  display: flex;
  gap: 10px;
}

.management-form :deep(.ant-input) {
  flex: 1;
  min-width: 0;
  border-radius: 11px;
  border-color: rgba(244, 91, 143, 0.28);
}

.blacklist-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  min-height: 34px;
  align-content: flex-start;
  margin-top: 14px;
}

.blacklist-chip,
.pickup-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  min-width: 0;
  padding: 5px 8px 5px 11px;
  border: 1px solid rgba(244, 91, 143, 0.28);
  border-radius: 999px;
  color: var(--pink);
  background: #fff;
  font-size: 12px;
  font-weight: 700;
}

.chip-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.chip-delete {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 20px;
  height: 20px;
  padding: 0;
  border: 0;
  border-radius: 50%;
  color: var(--pink);
  background: transparent;
  cursor: pointer;
  line-height: 1;
}

.chip-delete :deep(svg) {
  font-size: 11px;
}

.chip-delete:hover:not(:disabled) {
  color: #cf1322;
  background: #ffe1e1;
}

.chip-delete:disabled {
  opacity: 0.45;
  cursor: wait;
}

.pickup-columns {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr);
  gap: 18px;
}

.pickup-column {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.pickup-column-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.pickup-column-head strong {
  color: var(--ink-title);
  font-size: 13px;
  font-weight: 800;
}

.pickup-kept-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-content: flex-start;
  min-height: 140px;
  max-height: 320px;
  padding: 10px;
  overflow-y: auto;
  border: 1px dashed rgba(244, 91, 143, 0.35);
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.72);
}

.pickup-available-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-height: 140px;
  max-height: 320px;
  padding: 8px;
  overflow-y: auto;
  border: 1px solid rgba(244, 91, 143, 0.22);
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.88);
}

.pickup-option {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 7px 10px;
  border-radius: 10px;
  transition: background 0.15s ease;
}

.pickup-option:hover:not(.added) {
  background: #fff0f6;
}

.pickup-option.added {
  background: #fafafa;
}

.pickup-option-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--ink-body);
  font-size: 13px;
}

.pickup-option.added .pickup-option-name {
  color: var(--ink-sub);
}

.added-tag {
  margin: 0;
  flex-shrink: 0;
}

.option-add-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  flex-shrink: 0;
  padding: 3px 12px;
  border: 1px solid rgba(244, 91, 143, 0.35);
  border-radius: 999px;
  background: #fff;
  color: var(--pink);
  font-size: 12px;
  font-weight: 700;
  cursor: pointer;
  transition: background 0.15s ease, border-color 0.15s ease;
  white-space: nowrap;
}

.option-add-btn:hover:not(:disabled) {
  background: #fff0f6;
  border-color: var(--pink);
}

.option-add-btn:disabled {
  opacity: 0.45;
  cursor: wait;
}

.pickup-empty {
  padding: 24px 0;
  color: var(--ink-sub);
  font-size: 12px;
  text-align: center;
}

.generator-mode {
  width: 100%;
  margin: 14px 0 18px;
}

.generator-group-select {
  width: 100%;
  margin-bottom: 14px;
}

.generator-settings-preview {
  max-height: 260px;
  margin-bottom: 16px;
  padding: 12px;
  overflow: auto;
  border: 1px solid rgba(244, 91, 143, 0.22);
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.85);
  color: var(--ink-body);
}

.generator-settings-preview pre {
  margin: 10px 0 0;
  white-space: pre-wrap;
  word-break: break-word;
  font: 12px/1.6 ui-monospace, SFMono-Regular, Consolas, monospace;
}

.generator-form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 4px 14px;
}

.generator-form-grid :deep(.ant-form-item) {
  margin-bottom: 12px;
}

.generator-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 16px;
  padding-top: 14px;
  border-top: 1px dashed rgba(244, 91, 143, 0.25);
}

.debug-report-actions {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-top: 16px;
  padding-top: 14px;
  border-top: 1px dashed rgba(244, 91, 143, 0.25);
}

.debug-report-collapse {
  margin-top: 12px;
}

.debug-report-json {
  max-height: 420px;
  margin: 0;
  padding: 14px;
  overflow: auto;
  border: 1px solid rgba(244, 91, 143, 0.22);
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.88);
  color: var(--ink-body);
  font: 12px/1.7 ui-monospace, SFMono-Regular, Consolas, monospace;
  white-space: pre-wrap;
  word-break: break-word;
}

.pickup-kept-list::-webkit-scrollbar,
.pickup-available-list::-webkit-scrollbar,
.settings-json::-webkit-scrollbar {
  width: 6px;
  height: 6px;
}

.pickup-kept-list::-webkit-scrollbar-thumb,
.pickup-available-list::-webkit-scrollbar-thumb,
.settings-json::-webkit-scrollbar-thumb {
  border-radius: 999px;
  background: #f5b5ce;
}

/* ─── 平板适配 (≤ 1100px) ───────────────────────── */
@media (max-width: 1100px) {
  .management-row,
  .filter-summary-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .chart-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 900px) {
  .pickup-columns,
  .generator-form-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

/* ─── 手机端适配 (≤ 768px) ───────────────────────── */
@media (max-width: 768px) {
  .hoe-page {
    padding: 10px 0 36px;
  }

  .hoe-header,
  .notice,
  .initial-loading,
  section {
    width: 94%;
  }

  .hoe-header {
    padding: 13px 14px;
    border-radius: 18px;
    margin-bottom: 12px;
  }

  .heading-row {
    width: 100%;
    flex-direction: column;
    gap: 10px;
  }

  .toolbar {
    width: 100%;
    justify-content: flex-start;
  }

  .account-control {
    flex: 1;
    min-width: 0;
  }

  .account-control :deep(.ant-select) {
    flex: 1;
    width: 0;
    min-width: 0;
  }

  .title-icon {
    width: 28px;
    height: 28px;
  }

  .management-row {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
    margin-bottom: 12px;
  }

  .manage-card {
    flex-direction: column;
    align-items: flex-start;
    padding: 12px;
    gap: 8px;
    border-radius: 16px;
  }

  .manage-icon {
    width: 36px;
    height: 36px;
    font-size: 17px;
    border-radius: 11px;
  }

  .manage-badge {
    align-self: flex-start;
  }

  .panel {
    padding: 14px;
    border-radius: 18px;
    margin-bottom: 12px;
  }

  .chart {
    height: 240px;
  }

  .filter-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: 8px;
  }

  .filter-summary-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 9px;
  }

  .filter-summary-card {
    padding: 11px 12px;
  }

  .filter-summary-card strong {
    font-size: 20px;
  }

  .card-icon {
    width: 24px;
    height: 24px;
  }

  /* 手机端隐藏宽表格，启用免横向滚动的玻璃卡片列表 */
  .desktop-table-wrap {
    display: none;
  }

  .mobile-route-list {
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

  .mobile-route-card {
    padding: 12px;
    border-radius: 15px;
    background: rgba(255, 255, 255, 0.88);
    border: 1px solid rgba(244, 91, 143, 0.22);
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .mobile-route-card.m-status-available {
    border-left: 3.5px solid #22c55e;
  }

  .mobile-route-card.m-status-cooling {
    border-left: 3.5px solid #f59e0b;
  }

  .m-route-top {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 8px;
  }

  .m-route-title-wrap {
    min-width: 0;
  }

  .m-route-title {
    margin: 0;
    font-size: 14px;
    font-weight: 800;
    color: var(--ink-title);
    line-height: 1.35;
    word-break: break-all;
  }

  .m-route-key {
    display: block;
    margin-top: 2px;
    font-size: 11px;
    color: var(--ink-sub);
    word-break: break-all;
  }

  .m-route-pills {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .m-pill {
    padding: 2px 8px;
    border-radius: 999px;
    font-size: 11.5px;
    font-weight: 700;
    color: var(--ink-body);
    background: rgba(255, 237, 244, 0.78);
  }

  .m-pill-runs {
    color: #7c3aed;
    background: rgba(243, 232, 255, 0.85);
  }

  .m-pill-mora {
    color: #b45309;
    background: rgba(254, 243, 199, 0.85);
  }

  .m-cooldown-bar {
    font-size: 11.5px;
    font-weight: 700;
    color: #d46b08;
    background: #fff7e6;
    padding: 4px 10px;
    border-radius: 9px;
  }

  .m-tag-row {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
  }

  .m-detail-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
    padding-top: 8px;
    border-top: 1px dashed rgba(244, 91, 143, 0.2);
  }

  .m-detail-box {
    display: flex;
    flex-direction: column;
    gap: 3px;
    min-width: 0;
  }

  .m-detail-label {
    font-size: 11px;
    font-weight: 800;
    color: var(--ink-sub);
  }

  .m-detail-item {
    font-size: 11.5px;
    font-weight: 600;
    color: var(--ink-body);
    line-height: 1.4;
    word-break: break-word;
  }

  .pagination {
    gap: 8px;
  }

  .management-form {
    flex-direction: column;
  }

  .generator-footer {
    align-items: stretch;
    flex-direction: column;
  }
}
</style>

<style>
/* 望月暗黑主题复用深蓝玻璃配色，保留原有布局与默认粉色样式。 */
html[data-theme="dark"] .hoe-page,
html[data-theme="dark"] .hoe-modal {
  --pink: var(--abgi-accent-text, #7fb2ff);
  --pink-bg: var(--abgi-bg, #141c30);
  --ink: var(--abgi-text, #e3e9f6);
  --ink-deep: var(--abgi-text, #e3e9f6);
  --ink-title: var(--abgi-text, #e3e9f6);
  --ink-body: var(--abgi-text, #e3e9f6);
  --ink-sub: var(--abgi-text-secondary, #93a2c3);
  --ink-soft: var(--abgi-text-secondary, #93a2c3);
  --ink-faint: var(--abgi-text-muted, #6f81a8);
  --glass-bg: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  --glass-border: var(--abgi-border, rgba(160, 185, 235, 0.22));
  --glass-shadow: var(--abgi-shadow);
  --card-bg: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  --stroke: var(--abgi-border, rgba(160, 185, 235, 0.22));
  --stroke-pink: var(--abgi-border, rgba(160, 185, 235, 0.22));
  --shadow-card: var(--abgi-shadow);
}

html[data-theme="dark"] .hoe-page {
  color: var(--abgi-text, #e3e9f6);
  background: var(--abgi-bg-gradient, #141c30);
}

html[data-theme="dark"] .hoe-page .bg-pattern,
html[data-theme="dark"] .hoe-page .bg-glow {
  background: none;
}

html[data-theme="dark"] .hoe-page .glass-card {
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  box-shadow: var(--abgi-shadow);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}

html[data-theme="dark"] .hoe-page .back-btn,
html[data-theme="dark"] .hoe-page .page-btn,
html[data-theme="dark"] .hoe-page .page-size,
html[data-theme="dark"] .hoe-modal .settings-json,
html[data-theme="dark"] .hoe-modal .option-add-btn,
html[data-theme="dark"] .hoe-modal .generator-settings-preview,
html[data-theme="dark"] .hoe-modal .debug-report-json {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  color: var(--abgi-text, #e3e9f6);
}

html[data-theme="dark"] .hoe-page .back-btn:hover,
html[data-theme="dark"] .hoe-page .page-btn:hover:not(:disabled),
html[data-theme="dark"] .hoe-page .manage-card:hover,
html[data-theme="dark"] .hoe-modal .option-add-btn:hover:not(:disabled) {
  background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}

html[data-theme="dark"] .hoe-page .eyebrow,
html[data-theme="dark"] .hoe-page h1,
html[data-theme="dark"] .hoe-page .account-control,
html[data-theme="dark"] .hoe-page .manage-text strong,
html[data-theme="dark"] .hoe-page .section-heading h2,
html[data-theme="dark"] .hoe-page .filter-summary-card strong,
html[data-theme="dark"] .hoe-page .route-name strong,
html[data-theme="dark"] .hoe-page .route-table td > strong,
html[data-theme="dark"] .hoe-page .compact-list span,
html[data-theme="dark"] .hoe-page .compact-list em,
html[data-theme="dark"] .hoe-page .run-count,
html[data-theme="dark"] .hoe-modal .pickup-column-head strong,
html[data-theme="dark"] .hoe-modal .pickup-option-name,
html[data-theme="dark"] .hoe-page .m-route-title,
html[data-theme="dark"] .hoe-page .m-detail-item {
  color: var(--abgi-text, #e3e9f6);
}

html[data-theme="dark"] .hoe-page .heading-row p,
html[data-theme="dark"] .hoe-page .manage-text small,
html[data-theme="dark"] .hoe-page .section-heading p,
html[data-theme="dark"] .hoe-page .section-heading > span,
html[data-theme="dark"] .hoe-page .filter-summary-card span,
html[data-theme="dark"] .hoe-page .route-table small,
html[data-theme="dark"] .hoe-page .muted,
html[data-theme="dark"] .hoe-page .empty-row,
html[data-theme="dark"] .hoe-modal .modal-hint,
html[data-theme="dark"] .hoe-modal .pickup-option.added .pickup-option-name,
html[data-theme="dark"] .hoe-modal .pickup-empty,
html[data-theme="dark"] .hoe-page .mobile-empty,
html[data-theme="dark"] .hoe-page .m-route-key,
html[data-theme="dark"] .hoe-page .m-detail-label {
  color: var(--abgi-text-secondary, #93a2c3);
}

html[data-theme="dark"] .hoe-page .account-control .ant-select-selector,
html[data-theme="dark"] .hoe-page .filter-grid .ant-select-selector,
html[data-theme="dark"] .hoe-page .filter-grid .ant-input-affix-wrapper,
html[data-theme="dark"] .hoe-page .filter-grid .ant-input {
  border-color: var(--abgi-field-border, #3a4f7e) !important;
  background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important;
}

html[data-theme="dark"] .hoe-page .pill-chip {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  color: var(--abgi-text, #e3e9f6);
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}

html[data-theme="dark"] .hoe-page .refresh-btn {
  background: var(--abgi-accent, #1668dc) !important;
  color: var(--abgi-text, #e3e9f6) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .hoe-page .manage-icon,
html[data-theme="dark"] .hoe-page .status-unrecorded,
html[data-theme="dark"] .hoe-page .tag-chip {
  color: var(--abgi-text, #e3e9f6);
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}

html[data-theme="dark"] .hoe-page .manage-badge,
html[data-theme="dark"] .hoe-page .summary-loot-chip,
html[data-theme="dark"] .hoe-modal .blacklist-chip,
html[data-theme="dark"] .hoe-modal .pickup-chip {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  color: var(--abgi-text, #e3e9f6);
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
}

html[data-theme="dark"] .hoe-page .filter-summary-card {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  border-top-color: var(--abgi-separator, rgba(160, 185, 235, 0.14));
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
}

html[data-theme="dark"] .hoe-page .filter-summary-card:hover,
html[data-theme="dark"] .hoe-page .route-table tbody tr:hover td,
html[data-theme="dark"] .hoe-modal .pickup-option:hover:not(.added) {
  background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12));
}

html[data-theme="dark"] .hoe-page .summary-loot-list,
html[data-theme="dark"] .hoe-modal .generator-footer,
html[data-theme="dark"] .hoe-modal .debug-report-actions,
html[data-theme="dark"] .hoe-page .m-detail-grid {
  border-top-color: var(--abgi-separator, rgba(160, 185, 235, 0.14));
}

html[data-theme="dark"] .hoe-page .table-wrap,
html[data-theme="dark"] .hoe-modal .pickup-kept-list,
html[data-theme="dark"] .hoe-modal .pickup-available-list {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
}

html[data-theme="dark"] .hoe-page .route-table th {
  color: var(--abgi-text, #e3e9f6);
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  border-bottom-color: var(--abgi-separator, rgba(160, 185, 235, 0.14));
}

html[data-theme="dark"] .hoe-page .route-table td {
  border-bottom-color: var(--abgi-separator, rgba(160, 185, 235, 0.14));
}

html[data-theme="dark"] .hoe-page .status-available {
  color: #86efac;
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}

html[data-theme="dark"] .hoe-page .status-cooling {
  color: #fcd34d;
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}

html[data-theme="dark"] .hoe-page .status-invalid {
  color: #fca5a5;
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}

html[data-theme="dark"] .hoe-page .cooldown,
html[data-theme="dark"] .hoe-page .mora {
  color: #fcd34d !important;
}

html[data-theme="dark"] .hoe-page .pagination {
  border-top-color: var(--abgi-separator, rgba(160, 185, 235, 0.14));
  color: var(--abgi-text-secondary, #93a2c3);
}

html[data-theme="dark"] .hoe-modal .ant-modal-content {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  background: var(--abgi-surface-solid, #1b2540) !important;
  box-shadow: var(--abgi-shadow) !important;
}

html[data-theme="dark"] .hoe-modal .ant-modal-header {
  background: transparent !important;
  border-bottom-color: var(--abgi-separator, rgba(160, 185, 235, 0.14));
}

html[data-theme="dark"] .hoe-modal .ant-modal-title {
  color: var(--abgi-text, #e3e9f6) !important;
}

html[data-theme="dark"] .hoe-modal .ant-btn-primary {
  background: var(--abgi-accent, #1668dc) !important;
}

html[data-theme="dark"] .hoe-modal .management-form .ant-input {
  border-color: var(--abgi-field-border, #3a4f7e);
}

html[data-theme="dark"] .hoe-modal .chip-delete {
  color: var(--abgi-text, #e3e9f6);
  background: transparent;
}

html[data-theme="dark"] .hoe-modal .chip-delete:hover:not(:disabled) {
  color: var(--abgi-text, #e3e9f6);
  background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12));
}

html[data-theme="dark"] .hoe-modal .pickup-option.added,
html[data-theme="dark"] .hoe-modal .pickup-kept-list::-webkit-scrollbar-thumb,
html[data-theme="dark"] .hoe-modal .pickup-available-list::-webkit-scrollbar-thumb,
html[data-theme="dark"] .hoe-modal .settings-json::-webkit-scrollbar-thumb {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
}

html[data-theme="dark"] .hoe-page .mobile-route-card {
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  box-shadow: var(--abgi-shadow);
}

html[data-theme="dark"] .hoe-page .mobile-route-card.m-status-available,
html[data-theme="dark"] .hoe-page .mobile-route-card.m-status-cooling {
  border-left-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}

html[data-theme="dark"] .hoe-page .m-pill,
html[data-theme="dark"] .hoe-page .m-pill-runs {
  color: var(--abgi-text, #e3e9f6);
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
}

html[data-theme="dark"] .hoe-page .m-pill-mora,
html[data-theme="dark"] .hoe-page .m-cooldown-bar {
  color: #fcd34d;
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
}

/* 望月暗黑主题复用深蓝玻璃配色，保留原有布局与默认粉色样式。 */
html[data-theme="dark"] .hoe-modal .ant-modal-title,
html[data-theme="dark"] .hoe-modal .ant-form-item-label > label,
html[data-theme="dark"] .hoe-modal .ant-input {
  color: var(--abgi-text, #e3e9f6) !important;
}

html[data-theme="dark"] .hoe-modal .ant-input,
html[data-theme="dark"] .hoe-modal .ant-select-selector,
html[data-theme="dark"] .hoe-modal .ant-btn {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  color: var(--abgi-text, #e3e9f6);
}


/* 保留焦点提示与加载反馈，只替换装饰颜色。 */
html[data-theme="dark"] .hoe-page :focus-visible {
  outline-color: var(--abgi-accent-text, #7fb2ff);
}

html[data-theme="dark"] .hoe-page .state-emoji {
  filter: none;
}


/* 弹窗字段与原生选择器共用输入底色，浮层主体保持不透明。 */
html[data-theme="dark"] .hoe-page .page-size,
html[data-theme="dark"] .hoe-modal .settings-json,
html[data-theme="dark"] .hoe-modal .ant-input,
html[data-theme="dark"] .hoe-modal .ant-select-selector {
  background: var(--abgi-field, rgba(15, 22, 40, 0.75));
  border-color: var(--abgi-field-border, #3a4f7e);
}
</style>
