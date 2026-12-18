<template>
  <div class="mys-tool">
    <header class="mys-workspace-header glass-panel">
      <div class="mys-workspace-brand">
        <span>ABGI · MYS WORKSPACE</span>
        <h1>{{ workspaceTitles[activeWorkspace] || '米游社工具' }}</h1>
      </div>
      <div class="mys-workspace-controls">
      <nav class="mys-workspace-tabs" role="tablist" aria-label="战斗策略工作区">
        <button
          v-for="item in workspaceTabs"
          :key="item.key"
          type="button"
          role="tab"
          :aria-selected="activeWorkspace === item.key"
          :class="{ 'mys-workspace-tab--active': activeWorkspace === item.key }"
          @click="switchWorkspace(item.key)"
        >
          <component :is="item.icon" />
          <span>{{ item.label }}</span>
        </button>
      </nav>
      </div>
    </header>

    <section v-show="activeWorkspace === 'account'" class="mys-workspace-view">
      <a-card class="mys-card account-center-entry" :bordered="false">
        <h2>米游社账户管理</h2>
        <p>账户凭据、原神角色、签到设置和 BetterGI 同步统一在账户中心维护。</p>
        <a-button type="primary" @click="goMysAccounts">打开米游社账户管理</a-button>
      </a-card>
    </section>

    <section v-show="activeWorkspace === 'characters'" class="mys-workspace-view">
    <a-card
      id="mys-character-panel"
      class="mys-card character-panel-card"
      :bordered="false"
    >
      <template #title>
        <div class="character-panel-title">
          <div>
            <div class="panel-title-main">角色原始数据总览</div>
            <div class="panel-title-sub">
              默认显示本地缓存。“更新面板”获取米游社或 HoYoLAB 的最新角色数据。圣遗物按喵喵规则本地评分，
              查看面板时自动检查规则更新（每日一次）；离线使用本地规则。
            </div>
          </div>
          <div class="character-panel-actions">
            <a-button
              type="primary"
              @click="refreshCharacterInfo"
              :loading="characterRefreshing"
              :disabled="characterLoading"
            >
              <template #icon><ReloadOutlined /></template>
              更新面板
            </a-button>
            <!-- 缓存读取和联网更新明确分开，失败时保留当前有效结果。 -->
            <a-button :loading="characterLoading && !characterRefreshing" :disabled="characterRefreshing" @click="loadCharacterInfo()">
              重新读取缓存
            </a-button>
            <a-button @click="goCultivationWorkbench()">养成脚本</a-button>
            <a-button
              @click="exportCharacterRoster"
              :disabled="characterLoading || !filteredSortedCharacters.length"
            >
              <template #icon><DownloadOutlined /></template>
              导出
            </a-button>
            <a-button
              @click="exportCharacterRosterImage"
              :loading="exportImageLoading"
              :disabled="characterLoading || !characterRecords.length"
            >
              <template #icon><FileImageOutlined /></template>
              导出图片
            </a-button>
            <!-- 批量扫描材料库存，快速找出当前可以继续培养的角色。 -->
            <a-button
              type="primary"
              ghost
              @click="openReadyUpgradeCharacters"
              :loading="readyUpgradeLoading"
              :disabled="
                characterLoading || readyUpgradeLoading || !characterRecords.length
              "
            >
              <template #icon><CheckCircleOutlined /></template>
              满级材料齐备
            </a-button>
            <a-button
              @click="switchWorkspace('strategy')"
            >
              <template #icon><ThunderboltOutlined /></template>
              战斗策略
            </a-button>
            <a-button
              @click="resetCharacterState"
              :disabled="
                characterLoading || (!characterLoaded && !characterError)
              "
            >
              <template #icon><ClearOutlined /></template>
              清空结果
            </a-button>
          </div>
        </div>
      </template>

      <!-- 账号选择与数据来源始终可见，不按最近更新时间隐式切换面板。 -->
      <div class="mys-panel-context">
        <MysAccountRoleSelector v-model="mysPanelSelection" @change="changeMysPanelSelection" @manage="goMysAccounts" />
        <span>角色数据：{{ characterUpdatedAt || '暂无缓存' }}</span>
        <!-- 规则版本与面板更新时间分开展示，读取缓存即可使用更新后的规则重新评分。 -->
        <span v-if="artifactRuleStatus" :title="artifactRuleVersion">评分规则：{{ artifactRuleStatus }}</span>
        <span>库存账户在“培养”中单独选择</span>
      </div>
      <a-alert
        v-if="characterError"
        class="character-error"
        type="error"
        show-icon
        :message="maskRoleMessage(characterError, mysPanelSelection?.uid)"
      />

      <div v-if="roleSummaryItems.length" class="account-summary-grid">
        <div
          v-for="item in roleSummaryItems"
          :key="item.label"
          class="summary-tile"
        >
          <span class="summary-label">{{ item.label }}</span>
          <span class="summary-value">{{ item.value }}</span>
        </div>
      </div>

      <div
        v-if="characterLoaded && !characterLoading"
        class="character-filter-bar"
      >
        <a-input-search
          v-model:value="characterSearchKeyword"
          class="character-search-input"
          placeholder="搜索角色名、元素、武器或评分档位"
          allow-clear
        />
        <span class="character-filter-count">
          显示 {{ filteredSortedCharacters.length }} /
          {{ characterRecords.length }}
        </span>
      </div>

      <div
        v-if="characterLoaded && tierSummaryItems.length && !characterLoading"
        class="tier-stats-grid"
      >
        <button
          v-for="item in tierSummaryItems"
          :key="item.key"
          type="button"
          class="tier-stat-card"
          :class="{ 'tier-stat-card--active': selectedTierFilter === item.key }"
          @click="selectTierFilter(item.key)"
        >
          <span class="tier-stat-label">{{ item.label }}</span>
          <strong class="tier-stat-value">{{ item.value }}</strong>
        </button>
      </div>

      <div v-if="characterLoading" class="character-loading">
        <a-spin size="large" />
        <p>
          {{
            characterRefreshing
              ? "正在更新角色面板并写入本地缓存，请稍候..."
              : "正在读取本地角色缓存，请稍候..."
          }}
        </p>
      </div>

      <div
        v-else-if="characterLoaded && filteredSortedCharacters.length"
        class="avatar-table-shell"
      >
        <div
          class="avatar-roster-table"
          role="table"
          aria-label="角色原始数据列表"
        >
          <div class="avatar-roster-head" role="row">
            <span role="columnheader">角色</span>
            <span role="columnheader">武器</span>
            <span role="columnheader">精炼</span>
            <span role="columnheader">AEQ</span>
            <span role="columnheader">圣遗物总分</span>
            <span role="columnheader">操作</span>
          </div>

          <div class="avatar-roster-body" role="rowgroup">
            <div
              v-for="avatar in filteredSortedCharacters"
              :key="avatarRowKey(avatar)"
              class="avatar-roster-row"
              role="row"
              tabindex="0"
              @click="openAvatarDetail(avatar)"
              @keydown="handleAvatarRowKeydown($event, avatar)"
            >
              <div class="avatar-roster-cell avatar-roster-role" role="cell">
                <div class="avatar-face avatar-roster-face">
                  <img
                    v-if="avatarBase(avatar).image"
                    :src="avatarBase(avatar).image"
                    :alt="avatarBase(avatar).name"
                  />
                  <div v-else class="avatar-face-fallback">
                    {{ avatarBase(avatar).name?.slice(0, 1) || "?" }}
                  </div>
                </div>
                <div class="avatar-roster-main">
                  <strong>{{ avatarBase(avatar).name || "-" }}</strong>
                  <span>
                    Lv.{{ avatarBase(avatar).level || 0 }} ·
                    {{ elementText(avatarBase(avatar).element) }} · 命座
                    {{ avatarBase(avatar).actived_constellation_num || 0 }}
                  </span>
                </div>
              </div>

              <div class="avatar-roster-cell avatar-roster-weapon" role="cell">
                <strong>{{ avatarWeapon(avatar)?.name || "-" }}</strong>
                <span v-if="avatarWeapon(avatar)?.level"
                  >Lv.{{ avatarWeapon(avatar)?.level }}</span
                >
              </div>

              <div class="avatar-roster-cell" role="cell">
                <span class="avatar-roster-pill">{{
                  avatarWeaponRefinement(avatar)
                }}</span>
              </div>

              <div class="avatar-roster-cell" role="cell">
                <span class="avatar-roster-pill avatar-roster-aeq">{{
                  aeqText(avatar)
                }}</span>
              </div>

              <div
                class="avatar-roster-cell avatar-roster-score"
                :class="{
                  'avatar-roster-score--muted': !hasAvatarScore(avatar),
                }"
                role="cell"
              >
                <template v-if="hasAvatarScore(avatar)">
                  <strong>{{
                    getAvatarScore(avatar)?.totalScore ?? "-"
                  }}</strong>
                  <span>{{
                    totalScoreLabel(getAvatarScore(avatar)?.totalScore)
                  }}</span>
                </template>
                <template v-else>
                  <strong>-</strong>
                  <span>未评分</span>
                </template>
              </div>

              <div class="avatar-roster-cell avatar-roster-actions" role="cell">
                <!-- 角色列表直接打开单角色培养材料面板，避免用户必须先进入详情弹窗。 -->
                <a-button
                  size="small"
                  type="primary"
                  ghost
                  :loading="cultivationTarget?.name === avatarBase(avatar).name && (cultivationAccountsLoading || cultivationLoading)"
                  @click.stop="openCharacterCultivation(avatar)"
                  @keydown.stop
                >
                  培养材料
                </a-button>
                <!-- 角色旁保留脚本入口，带入当前角色后由用户确认目标。 -->
                <a-button size="small" type="primary" ghost @click.stop="fillAvatarCultivationScript(avatar)" @keydown.stop>
                  填入养成脚本
                </a-button>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div v-else-if="characterLoaded" class="character-empty">
        <a-empty :description="characterEmptyDescription" />
      </div>

      <div v-else class="character-empty">
        <a-empty
          description="暂无本地面板缓存，点击“更新面板”获取所选角色的最新数据"
        />
      </div>
    </a-card>
    </section>

    <!-- 培养弹窗使用移动优先的材料卡片，避免手机端依赖表格横向滚动。 -->
    <a-modal
      v-model:open="cultivationModalVisible"
      class="character-cultivation-modal mys-cultivation-workbench cultivation-surface"
      wrap-class-name="character-cultivation-modal-wrap"
      :title="cultivationModalTitle"
      :footer="null"
      :width="1040"
    >
      <!-- 扫描账户始终保留在弹窗顶部，加载失败或没有扫描时也能刷新列表。 -->
      <div class="character-cultivation-account">
        <label for="cultivation-bag-account">扫描账户</label>
        <a-select
          id="cultivation-bag-account"
          :value="cultivationBagAccount"
          :options="cultivationBagAccounts.map((item) => ({ value: item.account, label: item.label }))"
          :loading="cultivationAccountsLoading"
          :disabled="cultivationAccountsLoading || !cultivationBagAccounts.length"
          placeholder="请选择扫描账户"
          @change="changeCultivationBagAccount"
        />
        <a-button :loading="cultivationAccountsLoading" @click="loadCultivationBagAccounts">
          <template #icon><ReloadOutlined /></template>
          刷新账户
        </a-button>
        <span>仅切换背包库存，角色等级和天赋沿用当前面板。</span>
      </div>
      <a-alert
        v-if="cultivationAccountNotice"
        class="character-cultivation-account-notice"
        :type="cultivationAccountNoticeType"
        show-icon
        :message="cultivationAccountNotice"
      />
      <!-- 单角色与计划编辑复用同一目标组件，调整后显式重新计算。 -->
      <div v-if="cultivationGoal" class="mys-cultivation-goal">
        <CultivationTargetEditor v-model="cultivationGoal" :current-level="cultivationCurrentLevel" :current-talents="cultivationCurrentTalents" />
        <div class="mys-cultivation-goal-actions">
          <a-button :loading="cultivationLoading" :disabled="cultivationBagAccount == null || cultivationAccountsLoading" @click="loadCharacterCultivation">按目标重新计算</a-button>
          <a-button type="primary" @click="fillCurrentCultivationScript">填入养成脚本</a-button>
        </div>
      </div>
      <div v-if="cultivationAccountsLoading" class="character-cultivation-loading">
        <a-spin />
        <span>正在读取扫描账户...</span>
      </div>
      <a-alert
        v-else-if="cultivationAccountsError"
        type="error"
        show-icon
        :message="cultivationAccountsError"
      >
        <template #action>
          <a-button size="small" @click="loadCultivationBagAccounts">重试</a-button>
        </template>
      </a-alert>
      <div v-else-if="!cultivationBagAccounts.length" class="character-cultivation-empty">
        暂无扫描账户数据，请先完成背包扫描后刷新账户。
      </div>
      <div v-else-if="cultivationLoading" class="character-cultivation-loading">
        <a-spin />
        <span>正在计算培养材料，请稍候...</span>
      </div>
      <a-alert
        v-else-if="cultivationError"
        type="error"
        show-icon
        :message="maskRoleMessage(cultivationError, mysPanelSelection?.uid)"
      >
        <template #action>
          <a-button size="small" @click="loadCharacterCultivation">重试</a-button>
        </template>
      </a-alert>
      <template v-else-if="cultivationInfo">
        <div class="mys-cultivation-sources">
          <span>面板 {{ maskRoleUID(cultivationInfo.uid) }} · {{ cultivationInfo.region }}</span>
          <span>面板更新 {{ formatCultivationTime(cultivationInfo.panelUpdatedAt) }}</span>
          <span>背包扫描 {{ cultivationInfo.bagUpdatedAt || '未知' }}</span>
        </div>
        <a-alert v-for="warning in cultivationInfo.warnings || []" :key="warning" type="warning" show-icon :message="warning" />
        <div class="character-cultivation-summary">
          <div>
            <span>当前等级</span>
            <strong>Lv.{{ cultivationInfo.level || 0 }}</strong>
          </div>
          <div>
            <span>当前天赋</span>
            <strong>{{ cultivationTalentText }}</strong>
          </div>
          <div>
            <span>材料种类</span>
            <strong>{{ cultivationMaterialSummary.total }}</strong>
          </div>
          <div>
            <span>已备齐</span>
            <strong>{{ cultivationMaterialSummary.complete }}</strong>
          </div>
          <div>
            <span>仍缺材料</span>
            <strong
              :class="{
                'character-cultivation-summary-alert':
                  cultivationMaterialSummary.missingTypes > 0,
              }"
            >
              {{ cultivationMaterialSummary.missingTypes }} 类
            </strong>
          </div>
          <div>
            <span>材料齐备</span>
            <strong>{{ cultivationMaterialSummary.complete }} / {{ cultivationMaterialSummary.total }} 类</strong>
          </div>
          <div
            class="character-cultivation-resin-summary"
            :title="cultivationResinEstimate.description"
          >
            <span>预计消耗树脂</span>
            <strong>{{ cultivationResinEstimate.resin }} 点</strong>
          </div>
        </div>
        <div class="character-cultivation-resin-note">
          按高难度平均掉落保守估算，仅计摩拉、经验书、天赋书和元素宝石。首领、周本、区域特产和怪物掉落不计入。
          <template v-if="cultivationResinEstimate.omittedCount">
            另有 {{ cultivationResinEstimate.omittedCount }} 类材料未计入。
          </template>
          <template v-else>当前缺口中的材料均已纳入估算。</template>
        </div>
        <div class="character-cultivation-heading">
          <div>
            <strong>材料清单</strong>
            <span>按当前目标计算 · 每项材料独立判断</span>
          </div>
          <span class="character-cultivation-hint">
            <a-checkbox v-model:checked="cultivationMissingOnly">只看缺少材料</a-checkbox>
            <a-select v-model:value="cultivationCategory" :options="cultivationCategoryOptions" aria-label="筛选材料类别" />
          </span>
        </div>
        <div class="character-cultivation-card-grid">
          <article
            v-for="record in filteredCultivationMaterials"
            :key="record.id || record.name"
            class="character-cultivation-material-card"
            :class="{
              'character-cultivation-material-card--complete':
                Number(record.missing) <= 0,
            }"
          >
            <div class="character-cultivation-material-main">
              <div class="character-cultivation-material-icon-wrap">
                <img
                  v-if="record.icon && !cultivationIconFailed(record)"
                  :src="record.icon"
                  :alt="record.name || '材料'"
                  loading="lazy"
                  @error="markCultivationIconFailed(record)"
                />
                <span
                  v-else
                  class="character-cultivation-material-icon-placeholder"
                  aria-hidden="true"
                />
              </div>
              <div class="character-cultivation-material-copy">
                <strong>{{ record.name || "-" }}</strong>
                <span>
                  {{ record.category || '材料' }} · {{ cultivationMaterialCompletion(record) }}% 已备齐
                </span>
              </div>
            </div>
            <div class="character-cultivation-progress">
              <span
                class="character-cultivation-progress-track"
                role="progressbar"
                :aria-valuenow="cultivationMaterialCompletion(record)"
                aria-valuemin="0"
                aria-valuemax="100"
                :aria-label="`${record.name || '材料'}备齐进度`"
              >
                <span
                  class="character-cultivation-progress-value"
                  :style="{
                    width: `${cultivationMaterialCompletion(record)}%`,
                  }"
                />
              </span>
            </div>
            <div class="character-cultivation-amounts">
              <div>
                <span>需要</span>
                <strong>{{ formatCultivationAmount(record.required) }}</strong>
              </div>
              <div>
                <span>已有</span>
                <strong>{{ formatCultivationAmount(record.owned) }}</strong>
              </div>
              <div
                :class="{
                  'character-cultivation-missing': Number(record.missing) > 0,
                  'character-cultivation-missing--zero':
                    Number(record.missing) <= 0,
                }"
              >
                <span>缺少</span>
                <strong>{{ formatCultivationAmount(record.missing) }}</strong>
              </div>
            </div>
          </article>
          <div
            v-if="!filteredCultivationMaterials.length"
            class="character-cultivation-empty"
          >
            {{ cultivationInfo.materials?.length ? '当前筛选没有材料' : '目标已达成，暂无需要准备的材料' }}
          </div>
        </div>
      </template>
      <a-empty v-else-if="!cultivationAccountsLoading && !cultivationAccountsError && cultivationBagAccounts.length" description="目标已调整，点击“按目标重新计算”查看材料需求。" />
    </a-modal>

    <!-- 批量培养弹窗展示材料已足够的角色及其完整材料对照。 -->
    <a-modal
      v-model:open="readyUpgradeModalVisible"
      class="ready-upgrade-modal"
      wrap-class-name="ready-upgrade-modal-wrap"
      title="材料已齐 · 可升级角色"
      :footer="null"
      :width="1120"
    >
      <!-- 批量结果与单角色培养共用扫描账户，切换账户后会重新计算所有角色。 -->
      <div class="ready-upgrade-account">
        <label for="ready-upgrade-bag-account">扫描账户</label>
        <a-select
          id="ready-upgrade-bag-account"
          :value="cultivationBagAccount"
          :options="cultivationBagAccounts.map((item) => ({ value: item.account, label: item.label }))"
          :loading="readyUpgradeLoading"
          :disabled="readyUpgradeLoading || !cultivationBagAccounts.length"
          placeholder="请选择扫描账户"
          @change="changeReadyUpgradeBagAccount"
        />
        <a-button :loading="readyUpgradeLoading" @click="loadReadyUpgradeCandidates">
          <template #icon><ReloadOutlined /></template>
          重新扫描
        </a-button>
        <span>按当前库存逐个检查满级满天赋材料。</span>
      </div>
      <a-alert
        v-if="readyUpgradeAccountNotice"
        class="ready-upgrade-account-notice"
        type="info"
        show-icon
        :message="readyUpgradeAccountNotice"
      />
      <div v-if="readyUpgradeLoading" class="ready-upgrade-loading">
        <a-spin />
        <span>正在逐个计算角色培养材料，请稍候...</span>
      </div>
      <a-alert
        v-else-if="readyUpgradeError"
        type="error"
        show-icon
        :message="maskRoleMessage(readyUpgradeError, mysPanelSelection?.uid)"
      >
        <template #action>
          <a-button size="small" @click="loadReadyUpgradeCandidates">重试</a-button>
        </template>
      </a-alert>
      <template v-else>
        <a-alert
          v-if="readyUpgradeFailedNames.length"
          class="ready-upgrade-warning"
          type="warning"
          show-icon
          :message="`有 ${readyUpgradeFailedNames.length} 位角色材料读取失败：${readyUpgradeFailedNames.join('、')}`"
        />
        <div v-if="readyUpgradeCandidates.length" class="ready-upgrade-list">
          <article
            v-for="candidate in readyUpgradeCandidates"
            :key="candidate.key"
            class="ready-upgrade-card"
          >
            <div class="ready-upgrade-card-head">
              <div class="ready-upgrade-avatar">
                <img
                  v-if="candidate.avatarImage"
                  :src="candidate.avatarImage"
                  :alt="candidate.name"
                  loading="lazy"
                />
                <span v-else>{{ candidate.name.slice(0, 1) || "?" }}</span>
              </div>
              <div class="ready-upgrade-role">
                <strong>{{ candidate.name }}</strong>
                <span>
                  当前 Lv.{{ candidate.level || 0 }} · 天赋
                  {{ readyUpgradeTalentText(candidate.talents) }}
                </span>
              </div>
              <a-tag color="green">材料已齐</a-tag>
            </div>
            <div class="ready-upgrade-materials">
              <div
                v-for="material in candidate.materials"
                :key="`${candidate.key}-${material.id || material.name}`"
                class="ready-upgrade-material"
              >
                <div class="ready-upgrade-material-icon">
                  <img
                    v-if="material.icon"
                    :src="material.icon"
                    :alt="material.name || '材料'"
                    loading="lazy"
                  />
                  <span v-else aria-hidden="true" />
                </div>
                <div class="ready-upgrade-material-main">
                  <strong>{{ material.name || "-" }}</strong>
                  <span>需要 {{ formatCultivationAmount(material.required) }}</span>
                </div>
                <div class="ready-upgrade-material-amount">
                  <span>已有</span>
                  <strong>{{ formatCultivationAmount(material.owned) }}</strong>
                </div>
                <div class="ready-upgrade-material-amount ready-upgrade-material-amount--complete">
                  <span>缺少</span>
                  <strong>{{ formatCultivationAmount(material.missing) }}</strong>
                </div>
              </div>
            </div>
          </article>
        </div>
        <a-empty
          v-else
          class="ready-upgrade-empty"
          description="当前扫描账户没有材料已全部备齐且仍有培养需求的角色"
        />
      </template>
    </a-modal>

    <!-- 两种策略工作区并列，首次打开 TXT；切换页签保留各自编辑状态。 -->
    <section v-show="activeWorkspace === 'strategy'" class="mys-workspace-view">
      <StrategyContextBar
        :mys-records="characterRecords"
        :mys-loaded="characterLoaded"
        :mys-loading="characterLoading"
        :mys-error="characterError"
        :mys-uid="characterRole?.game_uid || mysPanelSelection?.uid"
        @update:context="strategyContext = $event"
        @read-cache="loadCharacterInfo"
        @go-panel="switchWorkspace('characters')"
      />
      <a-tabs v-model:active-key="strategyFormat" :destroy-inactive-tab-pane="false">
        <a-tab-pane key="txt" tab="TXT 战斗策略">
          <TxtCombatStrategyEditor
            v-if="strategyVisited"
            :character-records="strategyContext.records"
            :data-source="strategyContext.dataSource"
            :moongazer-uid="strategyContext.moongazerUid"
            @convert-to-json="handleTxtToJson"
          />
        </a-tab-pane>
        <a-tab-pane key="json" tab="JSON 战斗策略">
          <JsonCombatStrategyEditor v-if="strategyVisited"
            :character-records="strategyContext.records"
            :character-loaded="strategyContext.loaded"
            :character-loading="strategyContext.loading"
            :data-source="strategyContext.dataSource"
            :moongazer-uid="strategyContext.moongazerUid"
            :external-txt-draft="pendingTxtToJson" />
        </a-tab-pane>
      </a-tabs>
    </section>

    <!-- 角色详情弹框：手机端优先展示圣遗物评分，桌面端保留完整信息布局。 -->
    <a-modal
      v-model:open="characterDetailModalVisible"
      class="character-detail-modal"
      :wrap-class-name="characterDetailWrapClass"
      :width="characterDetailModalWidth"
      :footer="null"
      :destroy-on-close="false"
      centered
    >
      <template #title>
        <!-- 顶栏只标明页面类型，角色名称在身份卡中突出展示。 -->
        <span class="character-detail-title">角色面板详情</span>
        <!-- 详情弹窗保留同一培养材料入口，方便查看当前角色后继续计算。 -->
        <a-button v-if="activeAvatar" type="link" size="small" @click="openCharacterCultivation(activeAvatar)">培养材料</a-button>
      </template>

      <template v-if="activeAvatar">
        <!-- 桌面左侧保留可搜索的角色目录，右侧展示当前角色面板。 -->
        <div class="desktop-profile-layout">
          <aside v-if="!isMobileViewport" class="desktop-profile-roster" aria-label="角色列表">
            <div class="desktop-profile-roster-head">
              <div>
                <span>角色目录</span>
                <strong>快速选择</strong>
              </div>
              <em>{{ sortedCharacters.length }}</em>
            </div>
            <input
              v-model="detailCharacterSearchKeyword"
              class="desktop-profile-roster-search"
              type="search"
              placeholder="搜索角色名称"
              aria-label="搜索角色名称"
              autocomplete="off"
            />
            <div ref="detailRosterListElement" class="desktop-profile-roster-list">
              <button
                v-for="avatar in detailSidebarCharacters"
                :key="avatarRowKey(avatar)"
                type="button"
                class="desktop-profile-roster-item"
                :class="{ 'desktop-profile-roster-item--active': isActiveDetailAvatar(avatar) }"
                :aria-current="isActiveDetailAvatar(avatar) ? 'true' : undefined"
                @click="selectDetailAvatar(avatar)"
              >
                <!-- 头像和分数构成两级识别信息，图片缺失时展示角色首字。 -->
                <span class="desktop-profile-roster-face">
                  <span>{{ avatarBase(avatar).name?.slice(0, 1) || "?" }}</span>
                  <img
                    v-if="avatarBase(avatar).image"
                    :src="avatarBase(avatar).image"
                    alt=""
                    loading="lazy"
                    @error="handleEquipImageError"
                  />
                </span>
                <span class="desktop-profile-roster-info">
                  <strong>{{ avatarBase(avatar).name || "-" }}</strong>
                  <small>Lv.{{ avatarBase(avatar).level || 0 }} · {{ elementText(avatarBase(avatar).element) }}</small>
                  <em>{{ hasAvatarScore(avatar) ? `${getAvatarScore(avatar)?.totalScore} 分` : "未评分" }}</em>
                </span>
              </button>
              <p v-if="!detailSidebarCharacters.length" class="desktop-profile-roster-empty">
                没有找到相关角色
              </p>
            </div>
          </aside>

          <div class="desktop-profile-content">
        <!-- 手机把同一份详情排成整页海报，并根据实际内容高度等比缩放。 -->
        <div class="desktop-profile-stage" :style="mobilePosterStageStyle">
          <div ref="mobilePosterElement" class="desktop-profile-shell" :style="mobilePosterShellStyle">
          <section class="desktop-profile-hero" :style="elementAccentStyle(activeAvatar)">
            <div class="desktop-profile-avatar">
              <!-- 立绘加载失败时露出角色首字兜底，避免顶部留下空白。 -->
              <div class="desktop-profile-avatar-fallback">
                {{ avatarBase(activeAvatar).name?.slice(0, 1) || "?" }}
              </div>
              <img
                v-if="avatarBase(activeAvatar).image"
                :src="avatarBase(activeAvatar).image"
                :alt="avatarBase(activeAvatar).name"
                @error="handleEquipImageError"
              />
            </div>

            <div class="desktop-profile-main">
              <span class="desktop-profile-kicker">ABGI · Yunzai/喵喵版</span>
              <h2>{{ avatarBase(activeAvatar).name || "-" }}</h2>
            </div>

            <!-- UID、等级、元素和命座统一成身份信息行，避免窄屏姓名列反复换行。 -->
            <div class="desktop-profile-meta">
              <span>UID {{ maskRoleUID(characterRole?.game_uid) }}</span>
              <span>Lv.{{ avatarBase(activeAvatar).level || 0 }}</span>
              <span>{{ elementText(avatarBase(activeAvatar).element) }}</span>
              <span>
                命座 {{ avatarBase(activeAvatar).actived_constellation_num || 0 }}
              </span>
            </div>

            <!-- 技能等级独立成行，窄屏时不再挤占姓名列。 -->
            <div class="desktop-profile-talents">
              <span
                v-for="item in talentEntries(activeAvatar)"
                :key="item.key"
              >
                {{ talentShortLabel(item.key) }}
                <strong>{{ item.level }}</strong>
              </span>
            </div>

            <div
              v-if="!isMobileViewport"
              class="desktop-profile-score"
              :class="{ 'desktop-profile-score--muted': !hasAvatarScore(activeAvatar) }"
            >
              <span>圣遗物总分</span>
              <strong>{{ getAvatarScore(activeAvatar)?.totalScore || "-" }}</strong>
              <em>
                {{
                  getAvatarScore(activeAvatar)?.markClass ||
                  (hasAvatarScore(activeAvatar)
                    ? totalScoreLabel(getAvatarScore(activeAvatar)?.totalScore)
                    : "未评分")
                }}
              </em>
            </div>
          </section>

          <section class="desktop-profile-body">
            <div class="desktop-profile-stats">
              <div class="desktop-profile-section-title">角色面板</div>
              <div class="desktop-profile-stat-grid">
                <div
                  v-for="stat in panelStats(activeAvatar)"
                  :key="stat.key"
                  class="desktop-profile-stat"
                >
                  <span>{{ stat.name }}</span>
                  <!-- 保留角色属性权重，方便查看评分依据。 -->
                  <em
                    v-if="artifactWeightText(activeAvatar, stat.key)"
                    class="desktop-profile-weight"
                  >
                    {{ artifactWeightText(activeAvatar, stat.key) }}
                  </em>
                  <strong>{{ stat.value }}</strong>
                  <small>
                    <template v-if="stat.base || stat.add">
                      {{ stat.base || "0" }} + {{ stat.add || "0" }}
                    </template>
                    <template v-else>-</template>
                  </small>
                </div>
              </div>

              <div class="desktop-profile-section-title desktop-profile-section-title--gap">
                词条汇总
              </div>
              <div class="desktop-profile-attr-summary">
                <span
                  v-for="item in artifactAttrSummary(activeAvatar)"
                  :key="item.key"
                >
                  <em>{{ compactArtifactPropName(item.key) }}</em>
                  <strong>+{{ item.value }}</strong>
                </span>
                <span
                  v-if="!artifactAttrSummary(activeAvatar).length"
                  class="desktop-profile-empty"
                >
                  暂无词条汇总
                </span>
              </div>
            </div>

            <!-- 手机总分与词条汇总横条接在属性表后，保持参考图的纵向阅读顺序。 -->
            <div v-if="isMobileViewport" class="mobile-profile-score-panel">
              <div class="mobile-profile-score-main">
                <span>圣遗物总分</span>
                <strong>{{ getAvatarScore(activeAvatar)?.totalScore || "-" }}</strong>
                <em>
                  {{
                    getAvatarScore(activeAvatar)?.markClass ||
                    (hasAvatarScore(activeAvatar)
                      ? totalScoreLabel(getAvatarScore(activeAvatar)?.totalScore)
                      : "未评分")
                  }}
                </em>
              </div>
              <div class="mobile-profile-score-summary">
                <span
                  v-for="item in artifactAttrSummary(activeAvatar)"
                  :key="item.key"
                >
                  <em>{{ compactArtifactPropName(item.key) }}</em>
                  <strong>+{{ item.value }}</strong>
                </span>
                <span v-if="!artifactAttrSummary(activeAvatar).length">
                  暂无词条汇总
                </span>
              </div>
              <p>评分规则：{{ getAvatarScore(activeAvatar)?.classTitle || "通用" }}</p>
            </div>

            <div class="desktop-profile-equips">
              <div class="desktop-profile-section-head">
                <div>
                  <div class="desktop-profile-section-title">武器与圣遗物</div>
                  <p>
                    评分规则：{{ getAvatarScore(activeAvatar)?.classTitle || "通用" }}
                  </p>
                </div>
                <strong>{{ getRelics(activeAvatar).length }} / 5</strong>
              </div>

              <div class="desktop-profile-artifact-grid">
                <article
                  class="desktop-profile-equip-card desktop-profile-weapon"
                  :class="equipRarityClass(avatarWeapon(activeAvatar)?.rarity || avatarWeapon(activeAvatar)?.star)"
                >
                  <!-- 桌面端武器卡片同时展示喵喵属性快照和当前精炼被动。 -->
                  <div class="desktop-profile-equip-head">
                    <span>武器</span>
                    <strong>{{ avatarWeaponRefinement(activeAvatar) }}</strong>
                  </div>
                  <div class="desktop-profile-equip-body">
                    <div
                      class="desktop-profile-equip-icon"
                      :class="equipRarityClass(avatarWeapon(activeAvatar)?.rarity || avatarWeapon(activeAvatar)?.star)"
                    >
                      <strong class="desktop-profile-equip-icon-fallback">武</strong>
                      <img
                        v-if="weaponIcon(activeAvatar).src"
                        :src="weaponIcon(activeAvatar).src"
                        :data-fallback="weaponIcon(activeAvatar).fallback"
                        :alt="avatarWeapon(activeAvatar)?.name || '武器'"
                        loading="lazy"
                        @error="handleEquipImageError"
                      />
                    </div>
                    <div class="desktop-profile-equip-info">
                      <h4>{{ avatarWeapon(activeAvatar)?.name || "-" }}</h4>
                      <p class="desktop-profile-set-name">
                        {{
                          avatarWeapon(activeAvatar)?.type_name ||
                          "武器类型未提供"
                        }}
                        · {{ weaponRarityText(activeAvatar) }}
                      </p>
                      <p class="desktop-profile-main-prop">
                        <em>Lv.{{ avatarWeapon(activeAvatar)?.level || "-" }}</em>
                        <strong>{{ avatarWeaponRefinement(activeAvatar) }}</strong>
                      </p>
                    </div>
                  </div>
                  <div class="desktop-profile-weapon-stats">
                    <span v-if="weaponStat(activeAvatar, 'mainStat')">
                      <em>{{ weaponStat(activeAvatar, "mainStat")?.name }}</em>
                      <strong>{{ weaponStat(activeAvatar, "mainStat")?.value }}</strong>
                    </span>
                    <span v-if="weaponStat(activeAvatar, 'subStat')">
                      <em>{{ weaponStat(activeAvatar, "subStat")?.name }}</em>
                      <strong>{{ weaponStat(activeAvatar, "subStat")?.value }}</strong>
                    </span>
                  </div>
                  <div class="desktop-profile-weapon-passive">
                    <strong v-if="avatarWeapon(activeAvatar)?.passiveTitle">
                      {{ avatarWeapon(activeAvatar)?.passiveTitle }}
                    </strong>
                    <p v-if="avatarWeapon(activeAvatar)?.passiveDescriptionAvailable">
                      {{ avatarWeapon(activeAvatar)?.passiveEffect }}
                    </p>
                    <span v-else-if="avatarWeapon(activeAvatar)">被动说明不可用，未使用猜测内容</span>
                    <span v-else>暂无武器资料</span>
                  </div>
                </article>

                <article
                  v-for="piece in getRelics(activeAvatar)"
                  :key="piece.id || `${getRelicName(piece)}-${getRelicPos(piece)}`"
                  class="desktop-profile-equip-card"
                  :class="equipRarityClass(piece?.rarity)"
                >
                  <div class="desktop-profile-equip-head">
                    <span>{{ getRelicPos(piece) }}</span>
                    <span
                      class="desktop-profile-piece-score"
                      :class="artifactPieceRankClass(activeAvatar, piece)"
                    >
                      <em>{{ artifactPieceRankText(activeAvatar, piece) }}</em>
                      <strong>{{ artifactPieceScoreText(activeAvatar, piece) }}</strong>
                    </span>
                  </div>
                  <div class="desktop-profile-equip-body">
                    <div
                      class="desktop-profile-equip-icon"
                      :class="equipRarityClass(piece?.rarity)"
                    >
                      <strong class="desktop-profile-equip-icon-fallback">{{
                        artifactSlotShortName(getRelicPos(piece))
                      }}</strong>
                      <img
                        v-if="relicIcon(activeAvatar, piece).src"
                        :src="relicIcon(activeAvatar, piece).src"
                        :data-fallback="relicIcon(activeAvatar, piece).fallback"
                        :alt="getRelicName(piece)"
                        loading="lazy"
                        @error="handleEquipImageError"
                      />
                      <span class="desktop-profile-equip-level">
                        +{{ getRelicLevel(piece) }}
                      </span>
                    </div>
                    <div class="desktop-profile-equip-info">
                      <h4 :title="getRelicName(piece)">{{ getRelicName(piece) }}</h4>
                      <p class="desktop-profile-set-name">
                        {{ getRelicSetName(piece) }}
                      </p>
                      <p class="desktop-profile-main-prop">
                        <em>{{ displayArtifactPropText(getMainPropertyType(piece)) }}</em>
                        <strong>+{{ getMainPropertyValue(piece) }}</strong>
                      </p>
                    </div>
                  </div>
                  <div class="desktop-profile-substats">
                    <!-- 手机双列词条省去数值前缀，保证属性简称和数值完整可读。 -->
                    <span
                      v-for="attr in getSubProperties(piece)"
                      :key="`${piece.id}-${getSubPropertyType(attr)}-${getSubPropertyValue(attr)}`"
                    >
                      <em>{{ displayArtifactPropText(getSubPropertyType(attr)) }}</em>
                      <strong>
                        {{ isMobileViewport ? "" : "+" }}{{
                          formatArtifactValue(
                            getSubPropertyValue(attr),
                            getSubPropertyType(attr),
                          )
                        }}
                      </strong>
                    </span>
                    <span
                      v-if="!getSubProperties(piece).length"
                      class="desktop-profile-empty"
                    >
                      暂无副词条
                    </span>
                  </div>
                </article>

                <article
                  v-if="!getRelics(activeAvatar).length"
                  class="desktop-profile-equip-card desktop-profile-empty-card"
                >
                  当前角色暂无原始圣遗物数据
                </article>
              </div>

              <!-- 武器长被动接在装备网格之后，仍属于同一张连续面板。 -->
              <div
                v-if="isMobileViewport && avatarWeapon(activeAvatar)?.passiveDescriptionAvailable"
                class="desktop-profile-mobile-notes"
              >
                <p>
                  <strong>{{ avatarWeapon(activeAvatar)?.passiveTitle || "武器被动" }}：</strong>
                  {{ avatarWeapon(activeAvatar)?.passiveEffect }}
                </p>
              </div>
            </div>

            <!-- 伤害计算跟随角色详情显示，手机端保留原面板的数据。 -->
            <section
              v-if="avatarDamageCalc(activeAvatar).rows.length"
              class="desktop-profile-damage"
            >
              <div class="desktop-profile-section-head">
                <div>
                  <div class="desktop-profile-section-title">伤害计算</div>
                  <p>
                    目标为 {{ avatarDamageCalc(activeAvatar).enemyLevel }} 级{{
                      avatarDamageCalc(activeAvatar).enemyName
                    }}
                  </p>
                </div>
              </div>
              <div class="desktop-profile-damage-table">
                <div class="desktop-profile-damage-row desktop-profile-damage-head">
                  <span>#</span>
                  <span>伤害类型</span>
                  <span>暴击伤害</span>
                  <span>期望伤害</span>
                </div>
                <div
                  v-for="(row, idx) in avatarDamageCalc(activeAvatar).rows"
                  :key="`${row.title}-${idx}`"
                  class="desktop-profile-damage-row"
                >
                  <span>{{ idx + 1 }}</span>
                  <span>{{ row.title }}</span>
                  <strong><small>暴击伤害</small>{{ row.dmg || row.avg }}</strong>
                  <strong><small>期望伤害</small>{{ row.avg }}</strong>
                </div>
              </div>
              <p class="desktop-profile-damage-source">
                伤害计算来源：{{ avatarDamageCalc(activeAvatar).createdBy || "喵喵" }}
              </p>
            </section>
          </section>
          </div>
        </div>

        <!-- 详情底栏使用原神风格的菱形箭头，桌面和手机共用当前列表的切换顺序。 -->
        <nav class="desktop-profile-navigation" aria-label="切换角色">
          <button
            v-for="direction in [-1, 1]"
            :key="direction"
            type="button"
            class="desktop-profile-nav-button"
            :disabled="!canStepAvatar(direction)"
            :aria-label="direction < 0 ? '上一个角色' : '下一个角色'"
            :title="direction < 0 ? '上一个角色' : '下一个角色'"
            @click="stepAvatar(direction)"
          >
            <!-- 同一枚装饰箭头旋转后用于上一位，保持两侧图形完全对称。 -->
            <svg
              class="desktop-profile-nav-icon"
              :class="{ 'desktop-profile-nav-icon--previous': direction < 0 }"
              viewBox="0 0 64 32"
              fill="none"
              aria-hidden="true"
              focusable="false"
            >
              <path d="M8 16h36" stroke="currentColor" stroke-width="2" stroke-linecap="round" />
              <path d="m39 6 15 10-15 10" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" />
              <path d="m8 16 8-8 8 8-8 8-8-8Z" fill="currentColor" fill-opacity=".16" stroke="currentColor" stroke-width="1.4" />
              <path d="m16 12 4 4-4 4-4-4 4-4Z" fill="currentColor" />
              <path d="m29 11 5 5-5 5" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </button>
        </nav>

          </div>
        </div>

      </template>
    </a-modal>
  </div>
</template>

<script setup>
import { computed, defineAsyncComponent, nextTick, ref, watch, onMounted, onUnmounted } from "vue";
import { message } from "ant-design-vue";
import {
  CheckCircleOutlined,
  ClearOutlined,
  CodeOutlined,
  DownloadOutlined,
  FileImageOutlined,
  ReloadOutlined,
  TeamOutlined,
  ThunderboltOutlined,
  UserOutlined,
} from "@ant-design/icons-vue";
import { apiMethods } from "@/utils/api";
import { maskRoleUID, maskRoleMessage } from "@/utils/mysPrivacy";
import { useRouter } from "vue-router"; // 培养入口携带明确面板身份，避免跨页面重新猜测账号。
import { useCultivationContext } from "@/composables/useCultivationContext";
import CultivationTargetEditor from "@/components/character-plan/CultivationTargetEditor.vue";
import {
  cultivationTargetParams,
  defaultCultivationTarget,
  formatCultivationTime,
  readCultivationSelection,
  rememberCultivationSelection,
} from "@/utils/cultivation.mjs"; // 两页共用目标、来源与扫描账户记忆规则。
import "./mysTool/cultivation-workbench.css"; // 只补充新增培养入口的布局，沿用页面原有的粉色卡片。
import "@/components/character-plan/workbench.css"; // 新增目标编辑器与弹窗沿用原页的粉色圆角主题。
import JsonCombatStrategyEditor from "@/components/mys-tool/JsonCombatStrategyEditor.vue";
import MysAccountRoleSelector from "@/components/mys-tool/MysAccountRoleSelector.vue";
import StrategyContextBar from "@/components/mys-tool/StrategyContextBar.vue";
import {
  normalizeAvatarDamageCalc,
  normalizeBackendArtifactScore,
  normalizePanelStats,
  summarizeArtifactAttributes,
} from "@/utils/artifactScore.mjs";
// TXT 编辑器及 CodeMirror 仅在进入策略工作区时加载。
const TxtCombatStrategyEditor = defineAsyncComponent(() => import("@/components/mys-tool/TxtCombatStrategyEditor.vue"));
const strategyVisited = ref(false);
const strategyFormat = ref((() => { try { return localStorage.getItem("abgi.strategy.format") === "json" ? "json" : "txt"; } catch { return "txt"; } })());
watch(strategyFormat, (value) => { try { localStorage.setItem("abgi.strategy.format", value); } catch { /* 浏览器禁用存储时仍允许切换页签。 */ } });
// 策略上下文独立于米游社角色面板，确保切换数据源不会改写原页面状态。
const strategyContext = ref({ dataSource: "mys", moongazerUid: "", records: [], loaded: false, loading: false, error: "" });
const pendingTxtToJson = ref(null);
const handleTxtToJson = (draft) => {
  pendingTxtToJson.value = draft ? { ...draft } : null;
  strategyFormat.value = "json";
};

const activeWorkspace = ref("characters");
watch(activeWorkspace, (value) => { if (value === "strategy") strategyVisited.value = true; }); // 工作区打开后保留草稿与撤销历史。
const workspaceTitles = { account: "米游社账户管理", characters: "角色面板与培养", strategy: "战斗策略工作台" }; // 标题与实际工作区保持一致。
const mysRouter = useRouter();
const mysContext = useCultivationContext();
const mysPanelSelection = ref(null);
let characterRequestSequence = 0; // 只有最后一次面板请求能更新页面。
const workspaceTabs = [
  { key: "account", label: "账户管理", icon: UserOutlined },
  { key: "characters", label: "角色面板", icon: TeamOutlined },
  { key: "strategy", label: "战斗策略", icon: CodeOutlined },
];

const characterLoading = ref(false);
const characterRefreshing = ref(false);
const characterLoaded = ref(false);
const characterError = ref("");
const characterRole = ref(null);
const characterRecords = ref([]);
const characterUpdatedAt = ref("");
const characterDetailModalVisible = ref(false);
const activeAvatar = ref(null);
// 培养信息弹窗独立维护请求状态，避免刷新角色面板时覆盖当前结果。
const cultivationModalVisible = ref(false);
const cultivationLoadingCharacter = ref("");
const cultivationInfo = ref(null);
const cultivationError = ref("");
const cultivationLoading = computed(() =>
  Boolean(cultivationLoadingCharacter.value),
);
// 培养页独立记忆扫描用户，空字符串是根目录账号，null 表示尚未选择。
const CULTIVATION_BAG_ACCOUNT_STORAGE_KEY = "autobgi_mys_cultivation_bag_account";
const readCultivationBagAccount = () => {
  try {
    return localStorage.getItem(CULTIVATION_BAG_ACCOUNT_STORAGE_KEY);
  } catch {
    return null;
  }
};
const cultivationBagAccount = ref(readCultivationBagAccount());
const cultivationBagAccounts = ref([]);
const cultivationAccountsLoading = ref(false);
const cultivationAccountsError = ref("");
const cultivationAccountNotice = ref("");
const cultivationAccountNoticeType = ref("info");
const cultivationTarget = ref(null);
const cultivationGoal = ref(null); // 用户目标与请求身份分别保存，调整目标不会改变面板来源。
const cultivationCurrentLevel = ref(1);
const cultivationCurrentTalents = ref([1, 1, 1]);
const cultivationMissingOnly = ref(false);
const cultivationCategory = ref("全部");
const cultivationCategoryOptions = computed(() => ["全部", ...new Set((cultivationInfo.value?.materials || []).map((item) => item.category || "材料"))].map((value) => ({ value, label: value })));
const filteredCultivationMaterials = computed(() => (cultivationInfo.value?.materials || []).filter((item) => (!cultivationMissingOnly.value || Number(item.missing) > 0) && (cultivationCategory.value === "全部" || item.category === cultivationCategory.value)));
// 批量可升级角色弹窗独立维护请求状态，避免覆盖正在查看的单角色培养信息。
const readyUpgradeModalVisible = ref(false);
const readyUpgradeLoading = ref(false);
const readyUpgradeError = ref("");
const readyUpgradeCandidates = ref([]);
const readyUpgradeFailedNames = ref([]);
const readyUpgradeAccountNotice = ref("");
let readyUpgradeRequest = 0;
// 列表与计算分别使用请求序号；关窗或卸载后，旧响应也不能覆盖新的选择。
let cultivationAccountsRequest = 0;
let cultivationCalculationRequest = 0;
let cultivationDisposed = false;
// 详情侧栏的搜索独立于主列表筛选，便于随时跳转到任意缓存角色。
const detailCharacterSearchKeyword = ref("");
const detailRosterListElement = ref(null);
const selectedTierFilter = ref("全部");
const characterSearchKeyword = ref("");
const exportImageLoading = ref(false);
const viewportWidth = ref(
  typeof window !== "undefined" ? window.innerWidth : 1024,
);
// 仅记录当前培养弹窗中加载失败的官方图标，避免同一个地址反复触发错误。
const cultivationFailedIcons = ref(new Set());
// 手机海报以固定设计宽度排版，再按屏幕的实际宽高等比适配。
const MOBILE_POSTER_WIDTH = 600;
const mobilePosterElement = ref(null);
const mobilePosterScale = ref(1);
const mobilePosterHeight = ref(0);
const mobilePosterReady = ref(false);
let mobilePosterObserver = null;

// 弹窗标题和天赋文本随当前请求结果更新。
const cultivationModalTitle = computed(() =>
  cultivationTarget.value?.name
    ? `${cultivationTarget.value.name} · 培养材料`
    : "角色培养材料",
);
const cultivationTalentText = computed(() => {
  const talents = Array.isArray(cultivationInfo.value?.talents)
    ? cultivationInfo.value.talents
    : [];
  return `A ${talents[0] ?? 0} · E ${talents[1] ?? 0} · Q ${
    talents[2] ?? 0
  }`;
});

// 每类材料独立判断，不再将摩拉和天赋书数量相加计算总体百分比。
const cultivationMaterialSummary = computed(() => {
  const materials = Array.isArray(cultivationInfo.value?.materials)
    ? cultivationInfo.value.materials
    : [];
  let complete = 0;
  for (const material of materials) {
    const materialMissing = Math.max(0, Number(material?.missing) || 0);
    if (materialMissing <= 0) {
      complete += 1;
    }
  }
  return {
    total: materials.length,
    complete,
    missingTypes: materials.length - complete,
  };
});

// 经验书 ID 对应的角色经验值，按缺口而不是总需求计算树脂。
const cultivationExperienceValues = {
  104001: 1000,
  104002: 5000,
  104003: 20000,
};

// 各类内容按保守平均产出折算，领取次数统一向上取整，避免低估随机掉落。
const cultivationResinConstants = {
  moraPerRun: 60000,
  experiencePerRun: 120000,
  talentEquivalentPerRun: 10,
  elementalGemEquivalentPerRun: 8,
  domainResin: 20,
  worldBossResin: 40,
};

// 元素宝石使用 1041xx ID，末位 1 到 4 分别表示四个合成阶级。
const isCultivationElementalGem = (id) => {
  const value = Number(id);
  const tier = value % 10;
  return value >= 104101 && value <= 104199 && tier >= 1 && tier <= 4;
};

// 宝石合成按 3 个低阶合成 1 个高阶，统一换算成最低阶等价数量。
const cultivationElementalGemEquivalent = (id) => {
  const tier = Number(id) % 10;
  return 3 ** Math.max(0, tier - 1);
};

// 每种元素宝石不能互相替代，按元素分别向上取整计算世界首领次数。
const cultivationElementalGemFamily = (id) => Math.floor(Number(id) / 10);

// 培养材料树脂估算只统计缺口，未知来源单独记录，避免把采集材料误算成树脂。
const cultivationResinEstimate = computed(() => {
  const materials = Array.isArray(cultivationInfo.value?.materials)
    ? cultivationInfo.value.materials
    : [];
  let mora = 0;
  let experience = 0;
  const talentEquivalentBySeries = new Map();
  const elementalGemEquivalentByFamily = new Map();
  const omittedNames = [];
  for (const material of materials) {
    const missing = Math.max(0, Number(material?.missing) || 0);
    if (missing <= 0) continue;
    const id = Number(material?.id);
    const name = String(material?.name || '材料');
    if (id === 202 || name === '摩拉') {
      mora += missing;
      continue;
    }
    if (Object.prototype.hasOwnProperty.call(cultivationExperienceValues, id)) {
      experience += missing * cultivationExperienceValues[id];
      continue;
    }
    if (material?.category === '天赋' && !name.includes('智识之冕')) {
      const tier = name.includes('哲学') ? 9 : name.includes('指引') ? 3 : 1;
      const series = name.replace(/教导|指引|哲学/g, '');
      talentEquivalentBySeries.set(
        series,
        (talentEquivalentBySeries.get(series) || 0) + missing * tier,
      );
      continue;
    }
    if (isCultivationElementalGem(id)) {
      const family = cultivationElementalGemFamily(id);
      elementalGemEquivalentByFamily.set(
        family,
        (elementalGemEquivalentByFamily.get(family) || 0) +
          missing * cultivationElementalGemEquivalent(id),
      );
      continue;
    }
    omittedNames.push(name);
  }

  let resin = 0;
  if (mora > 0) {
    resin += Math.ceil(mora / cultivationResinConstants.moraPerRun) * cultivationResinConstants.domainResin;
  }
  if (experience > 0) {
    resin += Math.ceil(experience / cultivationResinConstants.experiencePerRun) * cultivationResinConstants.domainResin;
  }
  for (const equivalent of talentEquivalentBySeries.values()) {
    resin += Math.ceil(equivalent / cultivationResinConstants.talentEquivalentPerRun) * cultivationResinConstants.domainResin;
  }
  for (const equivalent of elementalGemEquivalentByFamily.values()) {
    resin += Math.ceil(equivalent / cultivationResinConstants.elementalGemEquivalentPerRun) * cultivationResinConstants.worldBossResin;
  }
  const omittedPreview = omittedNames.slice(0, 3).join('、');
  return {
    resin,
    omittedCount: omittedNames.length,
    description: omittedPreview
      ? `预计 ${resin} 点树脂，未计入 ${omittedPreview}${omittedNames.length > 3 ? ' 等' : ''}`
      : `预计 ${resin} 点树脂，已计入当前可识别的树脂材料`,
  };
});

// 材料数量统一增加千位分隔符，让摩拉等大数在表格中更容易阅读。
const formatCultivationAmount = (value) => {
  const amount = Number(value);
  return Number.isFinite(amount)
    ? amount.toLocaleString("zh-CN")
    : String(value ?? 0);
};

// 材料进度按已有数量计算并限制在 0 到 100，避免异常库存值撑破进度条。
const cultivationMaterialCompletion = (record) => {
  const required = Number(record?.required);
  const owned = Number(record?.owned);
  if (!Number.isFinite(required) || required <= 0) {
    return 100;
  }
  if (!Number.isFinite(owned) || owned <= 0) {
    return 0;
  }
  return Math.min(100, Math.max(0, Math.floor((owned / required) * 100)));
};

// 图标地址来自官方接口，加载失败时仅显示无图占位，不使用本地通用图标。
const cultivationIconKey = (record) =>
  String(record?.id || record?.name || "").trim();
const cultivationIconFailed = (record) =>
  cultivationFailedIcons.value.has(cultivationIconKey(record));
const markCultivationIconFailed = (record) => {
  const key = cultivationIconKey(record);
  if (key) {
    cultivationFailedIcons.value = new Set([
      ...cultivationFailedIcons.value,
      key,
    ]);
  }
};

const artifactPropNameMap = {
  FIGHT_PROP_HP: "生命值",
  FIGHT_PROP_HP_PERCENT: "生命值%",
  FIGHT_PROP_ATTACK: "攻击力",
  FIGHT_PROP_ATTACK_PERCENT: "攻击力%",
  FIGHT_PROP_DEFENSE: "防御力",
  FIGHT_PROP_DEFENSE_PERCENT: "防御力%",
  FIGHT_PROP_CRITICAL: "暴击率",
  FIGHT_PROP_CRITICAL_HURT: "暴击伤害",
  FIGHT_PROP_CHARGE_EFFICIENCY: "元素充能效率",
  FIGHT_PROP_HEAL_ADD: "治疗加成",
  FIGHT_PROP_ELEMENT_MASTERY: "元素精通",
  FIGHT_PROP_PHYSICAL_ADD_HURT: "物理伤害加成",
  FIGHT_PROP_FIRE_ADD_HURT: "火元素伤害加成",
  FIGHT_PROP_ELEC_ADD_HURT: "雷元素伤害加成",
  FIGHT_PROP_WATER_ADD_HURT: "水元素伤害加成",
  FIGHT_PROP_GRASS_ADD_HURT: "草元素伤害加成",
  FIGHT_PROP_WIND_ADD_HURT: "风元素伤害加成",
  FIGHT_PROP_ROCK_ADD_HURT: "岩元素伤害加成",
  FIGHT_PROP_ICE_ADD_HURT: "冰元素伤害加成",
  1001: "生命值",
  1002: "生命值%",
  1003: "攻击力",
  1004: "攻击力%",
  1005: "暴击率",
  1006: "暴击伤害",
  1007: "元素充能效率",
  1008: "火元素伤害加成",
  1009: "元素精通",
  1010: "防御力",
  1011: "防御力%",
  1012: "治疗加成",
  1013: "物理伤害加成",
  1014: "雷元素伤害加成",
  1015: "水元素伤害加成",
  1016: "草元素伤害加成",
  1017: "风元素伤害加成",
  1018: "岩元素伤害加成",
  1019: "冰元素伤害加成",
  2: "生命值",
  3: "生命值%",
  5: "攻击力",
  6: "攻击力%",
  8: "防御力",
  9: "防御力%",
  20: "暴击率",
  22: "暴击伤害",
  23: "元素充能效率",
  26: "治疗加成",
  28: "元素精通",
  30: "物理伤害加成",
  2000: "生命值",
  2001: "生命值%",
  2002: "攻击力",
  2003: "攻击力%",
  2004: "防御力",
  2005: "防御力%",
  2006: "暴击率",
  2007: "暴击伤害",
  2008: "元素充能效率",
  2009: "治疗加成",
  2010: "元素精通",
  2011: "物理伤害加成",
  40: "火元素伤害加成",
  41: "雷元素伤害加成",
  42: "水元素伤害加成",
  43: "草元素伤害加成",
  44: "风元素伤害加成",
  45: "岩元素伤害加成",
  46: "冰元素伤害加成",
};

const roleSummaryItems = computed(() => {
  if (!characterRole.value) {
    return [];
  }
  return [
    { label: "UID", value: maskRoleUID(characterRole.value.game_uid) },
    { label: "昵称", value: characterRole.value.nickname || "-" },
    {
      label: "服务器",
      value:
        characterRole.value.region_name || characterRole.value.region || "-",
    },
    { label: "冒险等级", value: characterRole.value.level ?? "-" },
    { label: "角色数量", value: characterRecords.value.length },
    { label: "更新时间", value: characterUpdatedAt.value || "-" },
  ];
});

const isMobileViewport = computed(() => viewportWidth.value <= 768);
const isSingleScreenMobile = computed(() => viewportWidth.value <= 480);

// 外框占用缩放后的真实尺寸，避免 transform 保留原始高度造成滚动。
const mobilePosterStageStyle = computed(() =>
  isSingleScreenMobile.value
    ? {
        width: `${MOBILE_POSTER_WIDTH * mobilePosterScale.value}px`,
        height: `${mobilePosterHeight.value * mobilePosterScale.value}px`,
        visibility: mobilePosterReady.value ? "visible" : "hidden",
      }
    : undefined,
);

const mobilePosterShellStyle = computed(() =>
  isSingleScreenMobile.value
    ? {
        width: `${MOBILE_POSTER_WIDTH}px`,
        transform: `scale(${mobilePosterScale.value})`,
      }
    : undefined,
);

// 角色、伤害行数和视口高度都可能变化，按渲染后的海报尺寸重新计算比例。
const fitMobilePoster = () => {
  if (!isSingleScreenMobile.value || !characterDetailModalVisible.value) {
    return;
  }
  const poster = mobilePosterElement.value;
  const body = poster?.closest(".ant-modal-body");
  if (!poster || !body || !poster.offsetHeight) {
    return;
  }
  const bodyStyle = window.getComputedStyle(body);
  const availableWidth =
    body.clientWidth -
    Number.parseFloat(bodyStyle.paddingLeft || 0) -
    Number.parseFloat(bodyStyle.paddingRight || 0);
  const availableHeight =
    body.clientHeight -
    Number.parseFloat(bodyStyle.paddingTop || 0) -
    Number.parseFloat(bodyStyle.paddingBottom || 0);
  if (availableWidth <= 0 || availableHeight <= 0) {
    return;
  }
  const posterHeight = poster.offsetHeight;
  mobilePosterHeight.value = posterHeight;
  mobilePosterScale.value = Math.min(
    1,
    availableWidth / MOBILE_POSTER_WIDTH,
    availableHeight / posterHeight,
  );
  mobilePosterReady.value = true;
};

const switchWorkspace = (workspaceKey) => {
  if (workspaceTabs.some((item) => item.key === workspaceKey)) {
    activeWorkspace.value = workspaceKey;
  }
};

const characterDetailWrapClass = computed(() =>
  isMobileViewport.value
    ? "character-detail-modal-wrap character-detail-modal-wrap--mobile"
    : "character-detail-modal-wrap character-detail-modal-wrap--desktop",
);

const characterDetailModalWidth = computed(() => {
  // 手机详情增加可用宽度，让两列圣遗物卡片保留真实字号。
  if (isMobileViewport.value) {
    return "calc(100vw - 12px)";
  }
  if (!activeAvatar.value) {
    return 620;
  }
  // 桌面弹窗为左侧角色目录留出宽度，窄桌面仍受视口边距约束。
  return Math.max(880, Math.min(1440, viewportWidth.value - 64));
});

const avatarBase = (avatar) => {
  if (!avatar) {
    return {};
  }
  return (
    avatar.base || {
      id: avatar.id,
      name: avatar.name,
      element: avatar.element,
      image: avatar.image,
      rarity: avatar.rarity,
      level: avatar.level,
      actived_constellation_num: avatar.actived_constellation_num,
    }
  );
};

const avatarRowKey = (avatar) => avatarBase(avatar).id || avatar?.id;

const avatarWeapon = (avatar) => {
  return avatar?.weapon || avatar?.build?.weapon || null;
};

const avatarWeaponRefinement = (avatar) => {
  const weapon = avatarWeapon(avatar);
  if (!weapon) {
    return "-";
  }
  return `R${weapon.affix_level || weapon.affix || 0}`;
};

// 统一读取后端新增的武器属性字段，同时兼容旧缓存可能使用的下划线命名。
const weaponStat = (avatar, key) => {
  const weapon = avatarWeapon(avatar);
  if (!weapon) {
    return null;
  }
  const legacyKey = key === "mainStat" ? "main_stat" : "sub_stat";
  return weapon[key] || weapon[legacyKey] || null;
};

// 星级单独格式化，避免桌面和移动端重复拼接展示逻辑。
const weaponRarityText = (avatar) => {
  const rarity = Number(avatarWeapon(avatar)?.rarity || avatarWeapon(avatar)?.star || 0);
  return rarity > 0 ? `${rarity}星` : "星级未知";
};

const panelStats = (avatar) => normalizePanelStats(avatar).slice(0, 9);

const avatarDamageCalc = (avatar) => normalizeAvatarDamageCalc(avatar);

const artifactAttrSummary = (avatar) =>
  summarizeArtifactAttributes(getAvatarScore(avatar), 9);

const artifactWeightText = (avatar, key) => {
  const weight = getAvatarScore(avatar)?.charWeight?.[key];
  return weight ? `${weight}` : "";
};

const talentShortLabel = (key) => {
  const map = {
    a: "普攻",
    e: "战技",
    q: "爆发",
  };
  return map[key] || key?.toUpperCase?.() || "-";
};

const getCharacterExportRow = (avatar) => {
  const base = avatarBase(avatar);
  const score = getAvatarScore(avatar);
  return {
    name: base.name || "-",
    image: base.image || "",
    weapon: avatarWeapon(avatar)?.name || "-",
    refine: avatarWeaponRefinement(avatar),
    aeq: aeqText(avatar),
    score: hasAvatarScore(avatar) ? `${score?.totalScore ?? "-"}` : "-",
  };
};

const buildCharacterExportRows = (avatars) => {
  return avatars.map(getCharacterExportRow);
};

const csvCell = (value) => {
  const text = value == null ? "" : String(value);
  return `"${text.replace(/"/g, '""')}"`;
};

const formatExportDate = () => {
  const date = new Date();
  const pad = (value) => String(value).padStart(2, "0");
  return [
    date.getFullYear(),
    pad(date.getMonth() + 1),
    pad(date.getDate()),
  ].join("");
};

const downloadBlob = (blob, filename) => {
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
};

const exportCharacterRoster = () => {
  const rows = buildCharacterExportRows(filteredSortedCharacters.value);
  if (!rows.length) {
    message.warning("当前没有可导出的角色数据");
    return;
  }

  const csvRows = rows.map((row) => [
    row.name,
    row.weapon,
    row.refine,
    row.aeq,
    row.score,
  ]);
  const csv = [["角色", "武器", "精炼", "AEQ", "圣遗物总分"], ...csvRows]
    .map((row) => row.map(csvCell).join(","))
    .join("\r\n");
  const blob = new Blob([`\uFEFF${csv}`], {
    type: "text/csv;charset=utf-8;",
  });
  downloadBlob(blob, `角色圣遗物总览-${formatExportDate()}.csv`);
  message.success(`已导出 ${rows.length} 位角色`);
};

const drawRoundRect = (ctx, x, y, width, height, radius) => {
  const safeRadius = Math.min(radius, width / 2, height / 2);
  ctx.beginPath();
  ctx.moveTo(x + safeRadius, y);
  ctx.lineTo(x + width - safeRadius, y);
  ctx.quadraticCurveTo(x + width, y, x + width, y + safeRadius);
  ctx.lineTo(x + width, y + height - safeRadius);
  ctx.quadraticCurveTo(
    x + width,
    y + height,
    x + width - safeRadius,
    y + height,
  );
  ctx.lineTo(x + safeRadius, y + height);
  ctx.quadraticCurveTo(x, y + height, x, y + height - safeRadius);
  ctx.lineTo(x, y + safeRadius);
  ctx.quadraticCurveTo(x, y, x + safeRadius, y);
  ctx.closePath();
};

const fillRoundRect = (ctx, x, y, width, height, radius, fillStyle) => {
  drawRoundRect(ctx, x, y, width, height, radius);
  ctx.fillStyle = fillStyle;
  ctx.fill();
};

const strokeRoundRect = (ctx, x, y, width, height, radius, strokeStyle) => {
  drawRoundRect(ctx, x, y, width, height, radius);
  ctx.strokeStyle = strokeStyle;
  ctx.stroke();
};

const truncateCanvasText = (ctx, text, maxWidth) => {
  const safeText = text == null ? "" : String(text);
  if (ctx.measureText(safeText).width <= maxWidth) {
    return safeText;
  }
  let nextText = safeText;
  while (
    nextText.length > 0 &&
    ctx.measureText(`${nextText}...`).width > maxWidth
  ) {
    nextText = nextText.slice(0, -1);
  }
  return nextText ? `${nextText}...` : "...";
};

const drawText = (ctx, text, x, y, options = {}) => {
  const {
    color = "#3f274c",
    font = "500 24px Microsoft YaHei, PingFang SC, sans-serif",
    maxWidth = null,
    align = "left",
    baseline = "middle",
  } = options;
  ctx.fillStyle = color;
  ctx.font = font;
  ctx.textAlign = align;
  ctx.textBaseline = baseline;
  const drawValue = maxWidth ? truncateCanvasText(ctx, text, maxWidth) : text;
  ctx.fillText(drawValue, x, y);
};

const loadCanvasImage = async (src) => {
  if (!src) {
    return null;
  }
  try {
    const response = await fetch(src, { credentials: "omit", mode: "cors" });
    if (!response.ok) {
      return null;
    }
    const objectUrl = URL.createObjectURL(await response.blob());
    return await new Promise((resolve) => {
      const image = new Image();
      image.onload = () => resolve({ image, objectUrl });
      image.onerror = () => {
        URL.revokeObjectURL(objectUrl);
        resolve(null);
      };
      image.src = objectUrl;
    });
  } catch {
    return null;
  }
};

const drawAvatarImage = (ctx, row, image, x, y, size) => {
  fillRoundRect(ctx, x, y, size, size, 18, "#fff0f7");
  strokeRoundRect(ctx, x, y, size, size, 18, "rgba(255, 188, 220, 0.9)");
  ctx.save();
  drawRoundRect(ctx, x + 3, y + 3, size - 6, size - 6, 16);
  ctx.clip();
  if (image) {
    const scale = Math.max((size - 6) / image.width, (size - 6) / image.height);
    const drawWidth = image.width * scale;
    const drawHeight = image.height * scale;
    ctx.drawImage(
      image,
      x + 3 + (size - 6 - drawWidth) / 2,
      y + 3 + (size - 6 - drawHeight) / 2,
      drawWidth,
      drawHeight,
    );
  } else {
    const gradient = ctx.createLinearGradient(x, y, x + size, y + size);
    gradient.addColorStop(0, "#ffe1ef");
    gradient.addColorStop(1, "#f5efff");
    ctx.fillStyle = gradient;
    ctx.fillRect(x + 3, y + 3, size - 6, size - 6);
    drawText(ctx, row.name.slice(0, 1) || "?", x + size / 2, y + size / 2, {
      color: "#b24c89",
      font: "700 28px Microsoft YaHei, PingFang SC, sans-serif",
      align: "center",
    });
  }
  ctx.restore();
};

const drawExportImage = async (rows, options = {}) => {
  const title = options.title || "角色圣遗物总览";
  const subtitle =
    options.subtitle ||
    `Yunzai/喵喵版圣遗物评分 · 共 ${rows.length} 位角色 · ${new Date().toLocaleString()}`;
  const scale = Math.min(Math.max(window.devicePixelRatio || 1, 1), 2);
  const width = 1320;
  const padding = 42;
  const titleHeight = 86;
  const headerHeight = 54;
  const rowHeight = 74;
  const footerHeight = 34;
  const height =
    padding * 2 +
    titleHeight +
    headerHeight +
    rows.length * rowHeight +
    footerHeight;
  const canvas = document.createElement("canvas");
  canvas.width = Math.round(width * scale);
  canvas.height = Math.round(height * scale);
  canvas.style.width = `${width}px`;
  canvas.style.height = `${height}px`;
  const ctx = canvas.getContext("2d");
  ctx.scale(scale, scale);

  const bg = ctx.createLinearGradient(0, 0, width, height);
  bg.addColorStop(0, "#fff7fb");
  bg.addColorStop(0.5, "#fff0f7");
  bg.addColorStop(1, "#f7f1ff");
  ctx.fillStyle = bg;
  ctx.fillRect(0, 0, width, height);

  fillRoundRect(
    ctx,
    22,
    22,
    width - 44,
    height - 44,
    32,
    "rgba(255, 255, 255, 0.72)",
  );
  strokeRoundRect(
    ctx,
    22,
    22,
    width - 44,
    height - 44,
    32,
    "rgba(255, 188, 220, 0.72)",
  );

  const contentX = padding;
  const contentWidth = width - padding * 2;
  drawText(ctx, title, contentX, padding + 18, {
    color: "#3f274c",
    font: "800 34px Microsoft YaHei, PingFang SC, sans-serif",
    baseline: "top",
  });
  drawText(ctx, subtitle, contentX, padding + 62, {
    color: "#8d7b97",
    font: "500 17px Microsoft YaHei, PingFang SC, sans-serif",
    baseline: "top",
  });

  const columns = [
    { title: "角色", x: contentX + 22, width: 370 },
    { title: "武器", x: contentX + 430, width: 300 },
    { title: "精炼", x: contentX + 760, width: 90 },
    { title: "AEQ", x: contentX + 890, width: 130 },
    { title: "圣遗物总分", x: contentX + 1060, width: 190 },
  ];
  let y = padding + titleHeight;
  fillRoundRect(
    ctx,
    contentX,
    y,
    contentWidth,
    headerHeight,
    18,
    "rgba(255, 239, 247, 0.94)",
  );
  strokeRoundRect(
    ctx,
    contentX,
    y,
    contentWidth,
    headerHeight,
    18,
    "rgba(255, 198, 224, 0.9)",
  );
  columns.forEach((column) => {
    drawText(ctx, column.title, column.x, y + headerHeight / 2, {
      color: "#9b5c82",
      font: "700 18px Microsoft YaHei, PingFang SC, sans-serif",
      maxWidth: column.width,
    });
  });

  const imageEntries = await Promise.all(
    rows.map((row) => loadCanvasImage(row.image)),
  );
  y += headerHeight + 10;
  rows.forEach((row, index) => {
    const rowTop = y + index * rowHeight;
    const rowBg =
      index % 2 === 0
        ? "rgba(255, 255, 255, 0.92)"
        : "rgba(255, 249, 252, 0.9)";
    fillRoundRect(
      ctx,
      contentX,
      rowTop,
      contentWidth,
      rowHeight - 8,
      18,
      rowBg,
    );
    strokeRoundRect(
      ctx,
      contentX,
      rowTop,
      contentWidth,
      rowHeight - 8,
      18,
      "rgba(255, 214, 231, 0.76)",
    );
    fillRoundRect(ctx, contentX, rowTop + 14, 4, rowHeight - 36, 2, "#ff85c0");

    const centerY = rowTop + (rowHeight - 8) / 2;
    drawAvatarImage(
      ctx,
      row,
      imageEntries[index]?.image,
      columns[0].x,
      rowTop + 10,
      48,
    );
    drawText(ctx, row.name, columns[0].x + 62, centerY, {
      color: "#382340",
      font: "700 19px Microsoft YaHei, PingFang SC, sans-serif",
      maxWidth: columns[0].width - 72,
    });
    drawText(ctx, row.weapon, columns[1].x, centerY, {
      color: "#382340",
      font: "700 18px Microsoft YaHei, PingFang SC, sans-serif",
      maxWidth: columns[1].width,
    });
    drawText(ctx, row.refine, columns[2].x, centerY, {
      color: "#7f4266",
      font: "700 18px Microsoft YaHei, PingFang SC, sans-serif",
      maxWidth: columns[2].width,
    });
    drawText(ctx, row.aeq, columns[3].x, centerY, {
      color: "#7f4266",
      font: "700 18px Microsoft YaHei, PingFang SC, sans-serif",
      maxWidth: columns[3].width,
    });
    drawText(ctx, row.score, columns[4].x, centerY, {
      color: row.score === "-" ? "#b6adbf" : "#ff4fa5",
      font: "800 22px Microsoft YaHei, PingFang SC, sans-serif",
      maxWidth: columns[4].width,
    });
  });

  drawText(
    ctx,
    "ABGI · 原神角色原始数据总览",
    width - padding,
    height - padding - 4,
    {
      color: "#b292a8",
      font: "500 15px Microsoft YaHei, PingFang SC, sans-serif",
      align: "right",
      baseline: "bottom",
    },
  );

  const blob = await new Promise((resolve, reject) => {
    canvas.toBlob((nextBlob) => {
      if (nextBlob) {
        resolve(nextBlob);
      } else {
        reject(new Error("图片生成失败"));
      }
    }, "image/png");
  });
  imageEntries.forEach((entry) => {
    if (entry?.objectUrl) {
      URL.revokeObjectURL(entry.objectUrl);
    }
  });
  return blob;
};

const exportCharacterRosterImage = async () => {
  if (!characterRecords.value.length) {
    message.warning("当前没有可导出的角色数据");
    return;
  }

  exportImageLoading.value = true;
  try {
    const rows = buildCharacterExportRows(
      [...characterRecords.value].sort((left, right) => {
        const leftScore = Number(getAvatarScore(left)?.totalScore || 0);
        const rightScore = Number(getAvatarScore(right)?.totalScore || 0);
        if (rightScore !== leftScore) {
          return rightScore - leftScore;
        }
        return (avatarBase(right).level || 0) - (avatarBase(left).level || 0);
      }),
    );
    const blob = await drawExportImage(rows);
    downloadBlob(blob, `角色圣遗物总览-${formatExportDate()}.png`);
    message.success(`已导出 ${rows.length} 位角色图片`);
  } catch (error) {
    message.error(error?.message || "导出图片失败");
  } finally {
    exportImageLoading.value = false;
  }
};

const avatarScoreMap = computed(() => {
  const nextMap = {};
  characterRecords.value.forEach((avatar) => {
    const id = avatarBase(avatar).id || avatar?.id;
    if (!id) {
      return;
    }
    nextMap[id] = normalizeBackendArtifactScore(avatar);
  });
  return nextMap;
});

// 展示本批角色实际执行的规则来源；回退角色单独提示，避免误认为已使用同步规则。
const artifactRuleStatus = computed(() => {
  const scores = Object.values(avatarScoreMap.value).filter((score) => score.pieceCount);
  if (!scores.length) return "";
  const primary = scores.find((score) => score.source !== "legacy") || scores[0];
  const labels = { builtin: "内置喵喵快照", cache: "本地同步缓存", github: "最新同步规则", legacy: "内置兼容规则" };
  const version = primary.version && primary.source !== "legacy" ? ` · ${primary.version.slice(0, 8)}` : "";
  const fallback = scores.some((score) => score.source === "legacy") && primary.source !== "legacy" ? "（部分角色使用兼容规则）" : "";
  return `${labels[primary.source] || "喵喵规则"}${version}${fallback}`;
});

// 完整版本保留在悬浮说明中，避免长哈希占用手机端空间。
const artifactRuleVersion = computed(() => {
  const scores = Object.values(avatarScoreMap.value).filter((item) => item.pieceCount && item.version);
  const score = scores.find((item) => item.source !== "legacy") || scores[0];
  return score?.version ? `喵喵规则版本：${score.version}` : "";
});

const getAvatarScore = (avatar) => {
  const id = avatarBase(avatar).id || avatar?.id;
  if (!id) {
    return null;
  }
  return avatarScoreMap.value[id] || null;
};

const avatarTierLabel = (avatar) => {
  const totalScore = Number(getAvatarScore(avatar)?.totalScore || 0);
  return totalScoreLabel(totalScore);
};

const hasAvatarScore = (avatar) => {
  const score = getAvatarScore(avatar);
  return Boolean(score && score.pieceCount);
};

const getRelicScore = (avatar, piece) => {
  const score = getAvatarScore(avatar);
  if (!score?.pieces?.length) {
    return null;
  }
  const targetId = piece?.id ?? null;
  if (targetId != null) {
    const matchById = score.pieces.find((item) => item.id === targetId);
    if (matchById) {
      return matchById.score;
    }
  }
  const targetIndex = getRelics(avatar).findIndex((item) => item === piece);
  if (targetIndex >= 0 && score.pieces[targetIndex]) {
    return score.pieces[targetIndex].score;
  }
  const matchByName = score.pieces.find(
    (item) => item.name === getRelicName(piece),
  );
  return matchByName?.score ?? null;
};

const getRelicScoreDetail = (avatar, piece) => {
  const score = getAvatarScore(avatar);
  if (!score?.pieces?.length) {
    return null;
  }
  const targetId = piece?.id ?? null;
  if (targetId != null) {
    const matchById = score.pieces.find((item) => item.id === targetId);
    if (matchById) {
      return matchById;
    }
  }
  const targetIndex = getRelics(avatar).findIndex((item) => item === piece);
  if (targetIndex >= 0 && score.pieces[targetIndex]) {
    return score.pieces[targetIndex];
  }
  return score.pieces.find((item) => item.name === getRelicName(piece)) || null;
};

const tierSummaryItems = computed(() => {
  const counts = {
    全部: characterRecords.value.length,
    毕业: 0,
    小毕业: 0,
    初具人形: 0,
    未成型: 0,
  };

  characterRecords.value.forEach((avatar) => {
    const label = avatarTierLabel(avatar);
    if (Object.prototype.hasOwnProperty.call(counts, label)) {
      counts[label] += 1;
    } else {
      counts.未成型 += 1;
    }
  });

  return [
    { key: "全部", label: "全部", value: counts.全部 },
    { key: "毕业", label: "毕业", value: counts.毕业 },
    { key: "小毕业", label: "小毕业", value: counts.小毕业 },
    { key: "初具人形", label: "初具人形", value: counts.初具人形 },
    { key: "未成型", label: "未成型", value: counts.未成型 },
  ];
});

// 主列表、详情侧栏和底部箭头共用同一份按评分排序的角色数据。
const sortedCharacters = computed(() =>
  [...characterRecords.value].sort((left, right) => {
    const leftScore = Number(getAvatarScore(left)?.totalScore || 0);
    const rightScore = Number(getAvatarScore(right)?.totalScore || 0);
    if (rightScore !== leftScore) {
      return rightScore - leftScore;
    }
    const leftLevel = avatarBase(left).level || 0;
    const rightLevel = avatarBase(right).level || 0;
    if (rightLevel !== leftLevel) {
      return rightLevel - leftLevel;
    }
    return (
      (avatarBase(right).actived_constellation_num || 0) -
      (avatarBase(left).actived_constellation_num || 0)
    );
  }),
);

// 页面原有的搜索和档位筛选只影响主列表，不限制详情中快速选择的范围。
const filteredSortedCharacters = computed(() => {
  const keyword = characterSearchKeyword.value.trim().toLowerCase();
  return sortedCharacters.value.filter((avatar) => {
    const tierMatched =
      selectedTierFilter.value === "全部" ||
      avatarTierLabel(avatar) === selectedTierFilter.value;
    if (!tierMatched) {
      return false;
    }
    if (!keyword) {
      return true;
    }

    const base = avatarBase(avatar);
    const weapon = avatarWeapon(avatar);
    const score = getAvatarScore(avatar);
    // 搜索范围覆盖角色、元素、武器和评分档位，方便本地缓存角色较多时快速定位。
    const searchableText = [
      base.name,
      base.id,
      base.element,
      elementText(base.element),
      `Lv.${base.level || 0}`,
      aeqText(avatar),
      weapon?.name,
      weapon?.type,
      avatarWeaponRefinement(avatar),
      avatarTierLabel(avatar),
      score?.classTitle,
      score?.totalScore,
    ]
      .filter((item) => item != null && item !== "")
      .join(" ")
      .toLowerCase();

    return searchableText.includes(keyword);
  });
});

// 详情侧栏单独搜索，可按角色名称、元素和角色 ID 快速定位。
const detailSidebarCharacters = computed(() => {
  const keyword = detailCharacterSearchKeyword.value.trim().toLowerCase();
  if (!keyword) {
    return sortedCharacters.value;
  }
  return sortedCharacters.value.filter((avatar) => {
    const base = avatarBase(avatar);
    return [base.name, base.id, base.element, elementText(base.element)]
      .some((value) => String(value || "").toLowerCase().includes(keyword));
  });
});

// 当前角色用引用优先、ID 兜底，缓存刷新后仍能同步侧栏高亮。
const isActiveDetailAvatar = (avatar) => {
  if (avatar === activeAvatar.value) {
    return true;
  }
  const activeId = avatarRowKey(activeAvatar.value);
  return activeId != null && String(avatarRowKey(avatar)) === String(activeId);
};

// 详情导航按完整角色顺序定位，数据刷新后也可凭角色 ID 找回位置。
const activeAvatarIndex = computed(() => {
  const avatars = sortedCharacters.value;
  const directIndex = avatars.indexOf(activeAvatar.value);
  if (directIndex >= 0) {
    return directIndex;
  }
  const activeId = avatarRowKey(activeAvatar.value);
  if (activeId == null || activeId === "") {
    return -1;
  }
  return avatars.findIndex(
    (avatar) => String(avatarRowKey(avatar)) === String(activeId),
  );
});

// 首尾按钮禁用，避免切换到缓存角色列表之外。
const canStepAvatar = (direction) => {
  const targetIndex = activeAvatarIndex.value + direction;
  return (
    activeAvatarIndex.value >= 0 &&
    targetIndex >= 0 &&
    targetIndex < sortedCharacters.value.length
  );
};

// 切换后沿用原有监听器重新测量海报高度，保持每位角色都完整落在一屏内。
const stepAvatar = (direction) => {
  if (!canStepAvatar(direction)) {
    return;
  }
  activeAvatar.value = sortedCharacters.value[activeAvatarIndex.value + direction];
};

const selectTierFilter = (tierKey) => {
  selectedTierFilter.value = tierKey || "全部";
};

const characterEmptyDescription = computed(() => {
  const keyword = characterSearchKeyword.value.trim();
  if (keyword) {
    return `没有找到「${keyword}」相关角色`;
  }
  if (selectedTierFilter.value !== "全部") {
    return `当前没有「${selectedTierFilter.value}」档位角色`;
  }
  return "当前账号没有读取到角色信息";
});

const elementText = (element) => {
  const map = {
    Pyro: "火",
    Hydro: "水",
    Electro: "雷",
    Cryo: "冰",
    Anemo: "风",
    Geo: "岩",
    Dendro: "草",
  };
  return map[element] || element || "未知";
};

const aeqText = (avatar) => {
  const skills = Array.isArray(avatar?.skills) ? avatar.skills : [];
  if (!skills.length) {
    return "-";
  }
  return skills
    .slice(0, 3)
    .map((skill) => skill?.level || 0)
    .join("/");
};

const talentEntries = (avatar) => {
  const skills = Array.isArray(avatar?.skills) ? avatar.skills : [];
  const talent = avatar?.build?.talent;
  if (talent) {
    return [
      {
        key: "a",
        label: "普通攻击",
        level: talent.a?.level || 0,
        original: talent.a?.original || talent.a?.level || 0,
      },
      {
        key: "e",
        label: "元素战技",
        level: talent.e?.level || 0,
        original: talent.e?.original || talent.e?.level || 0,
      },
      {
        key: "q",
        label: "元素爆发",
        level: talent.q?.level || 0,
        original: talent.q?.original || talent.q?.level || 0,
      },
    ];
  }
  return [
    {
      key: "a",
      label: "普通攻击",
      level: skills[0]?.level || 0,
      original: skills[0]?.level || 0,
    },
    {
      key: "e",
      label: "元素战技",
      level: skills[1]?.level || 0,
      original: skills[1]?.level || 0,
    },
    {
      key: "q",
      label: "元素爆发",
      level: skills[2]?.level || 0,
      original: skills[2]?.level || 0,
    },
  ];
};

const getRelics = (avatar) => {
  if (Array.isArray(avatar?.relics)) {
    return avatar.relics;
  }
  if (Array.isArray(avatar?.reliquaries)) {
    return avatar.reliquaries;
  }
  if (Array.isArray(avatar?.build?.reliquaries)) {
    return avatar.build.reliquaries;
  }
  // 后端评分明细也包含圣遗物列表，可作为旧缓存字段缺失时的展示兜底。
  if (Array.isArray(avatar?.artisMark?.artis)) {
    return avatar.artisMark.artis;
  }
  return [];
};

const getRelicSetName = (piece) => {
  return (
    piece?.set?.name ||
    piece?.set_name ||
    piece?.setName ||
    piece?.set ||
    "未知套装"
  );
};

const getRelicName = (piece) => {
  return piece?.name || getRelicSetName(piece) || "未知圣遗物";
};

const getRelicPos = (piece) => {
  return piece?.pos_name || piece?.pos || piece?.equip_type || "-";
};

const getRelicLevel = (piece) => {
  return piece?.level ?? piece?.relicLevel ?? piece?.relic_level ?? 0;
};

// 仅在接口没有给出图片地址时才为 UI_xxx 资源名拼接备用图床地址。
const gameAssetCdnUrl = (name, useEnka = false) => {
  return useEnka
    ? `https://enka.network/ui/${name}.png`
    : `https://upload-bbs.miyoushe.com/game_record/genshin/equip/${name}.png`;
};

const resolveGameAsset = (candidates) => {
  let assetName = "";
  for (const item of candidates) {
    const text = String(item || "").trim();
    if (!text) {
      continue;
    }
    if (/^https?:\/\//i.test(text)) {
      return { src: text, fallback: "" };
    }
    // 保留 HoYoLAB 返回的 CDN 主机，兼容省略协议的地址。
    if (text.startsWith("//")) return { src: `https:${text}`, fallback: "" };
    const name = text.replace(/\.png$/i, "");
    if (!assetName && /^UI_/i.test(name)) assetName = name;
  }
  if (assetName) return { src: gameAssetCdnUrl(assetName), fallback: gameAssetCdnUrl(assetName, true) };
  return { src: "", fallback: "" };
};

const relicIcon = (avatar, piece) =>
  resolveGameAsset([
    piece?.icon,
    piece?.img,
    piece?.image,
    getRelicScoreDetail(avatar, piece)?.img,
  ]);

const weaponIcon = (avatar) =>
  resolveGameAsset([avatarWeapon(avatar)?.icon]);

const handleEquipImageError = (event) => {
  const img = event?.target;
  if (!img) {
    return;
  }
  if (img.dataset.fallback) {
    img.src = img.dataset.fallback;
    img.dataset.fallback = "";
    return;
  }
  img.style.display = "none";
};

// 兼容历史缓存中以字符串保存的装备星级。
const equipRarityClass = (rarity) => {
  const value = Number(rarity || 0);
  if (value >= 5) {
    return "rarity-5";
  }
  if (value >= 4) {
    return "rarity-4";
  }
  return "rarity-0";
};

const artifactPieceRankClass = (avatar, piece) => {
  const score = getRelicScore(avatar, piece);
  if (score == null) {
    return "rank-none";
  }
  const detail = getRelicScoreDetail(avatar, piece);
  const rank = String(detail?.markClass || pieceScoreLabel(score));
  return `rank-${rank.toLowerCase()}`;
};

const avatarElementColors = (element) => {
  const map = {
    Pyro: ["#ff8a5c", "#ffd08a"],
    Hydro: ["#57a8ff", "#8fd8ff"],
    Electro: ["#b07aff", "#e596ff"],
    Cryo: ["#63cbe8", "#b4f0ff"],
    Anemo: ["#5fd6b0", "#b0f5dc"],
    Geo: ["#ffc355", "#ffe9a8"],
    Dendro: ["#94c94f", "#d2f09a"],
  };
  return map[element] || ["#ff85c0", "#d9a7ff"];
};

const elementAccentStyle = (avatar) => {
  const [primary, soft] = avatarElementColors(avatarBase(avatar)?.element);
  return {
    background: `linear-gradient(100deg, ${primary}33, transparent 46%), linear-gradient(300deg, ${soft}26, transparent 40%), rgba(255, 255, 255, 0.9)`,
    borderColor: `${primary}59`,
  };
};

const artifactSlotShortName = (slot) => {
  const text = String(slot || "");
  if (/flower|生之花|花/i.test(text)) {
    return "花";
  }
  if (/plume|羽|死之羽/i.test(text)) {
    return "羽";
  }
  if (/sands|沙|时之沙/i.test(text)) {
    return "沙";
  }
  if (/goblet|杯|空之杯/i.test(text)) {
    return "杯";
  }
  if (/circlet|冠|理之冠/i.test(text)) {
    return "冠";
  }
  return text.slice(0, 1) || "圣";
};

const getMainPropertyType = (piece) => {
  return (
    piece?.main_property?.property_type ||
    piece?.main_prop_id ||
    piece?.mainPropId ||
    piece?.main?.key
  );
};

const getMainPropertyValue = (piece, avatar = activeAvatar.value) => {
  const propId = getMainPropertyType(piece);
  const value = piece?.main_property?.value;
  if (value == null || value === "") {
    return formatArtifactValue(
      getRelicScoreDetail(avatar, piece)?.main?.value,
      propId,
    );
  }
  return formatArtifactValue(value, propId);
};

const getSubProperties = (piece) => {
  if (Array.isArray(piece?.sub_property_list)) {
    return piece.sub_property_list;
  }
  if (Array.isArray(piece?.append_props)) {
    return piece.append_props;
  }
  if (Array.isArray(piece?.appendProps)) {
    return piece.appendProps;
  }
  if (Array.isArray(piece?.attrs)) {
    return piece.attrs;
  }
  return [];
};

const getSubPropertyType = (attr) => {
  return attr?.property_type || attr?.prop_id || attr?.propId || attr?.key;
};

const getSubPropertyValue = (attr) => {
  return attr?.value;
};

const pieceScoreLabel = (score) => {
  const value = Number(score || 0);
  if (value < 7) {
    return "D";
  }
  if (value < 14) {
    return "C";
  }
  if (value < 21) {
    return "B";
  }
  if (value < 28) {
    return "A";
  }
  if (value < 35) {
    return "S";
  }
  if (value < 42) {
    return "SS";
  }
  if (value < 49) {
    return "SSS";
  }
  if (value < 56) {
    return "ACE";
  }
  return "MAX";
};

const artifactPieceScoreText = (avatar, piece) => {
  const score = getRelicScore(avatar, piece);
  if (score == null) {
    return "--";
  }
  return `${score}分`;
};

const artifactPieceRankText = (avatar, piece) => {
  const detail = getRelicScoreDetail(avatar, piece);
  const score = getRelicScore(avatar, piece);
  if (score == null) {
    return "未评分";
  }
  return detail?.markClass || pieceScoreLabel(score);
};

const totalScoreLabel = (score) => {
  const value = Number(score || 0);
  if (value >= 230) {
    return "毕业";
  }
  if (value >= 200) {
    return "小毕业";
  }
  // 180 分至 200 分以下代表角色圣遗物已经初步成型。
  if (value >= 180) {
    return "初具人形";
  }
  return "未成型";
};

const totalScoreTagColor = (score) => {
  const value = Number(score || 0);
  if (value >= 190) {
    return "red";
  }
  if (value >= 180) {
    return "gold";
  }
  if (value >= 170) {
    return "purple";
  }
  if (value >= 160) {
    return "blue";
  }
  return "default";
};

const parseRawCharacterList = (rawData) => {
  if (!rawData) {
    return [];
  }
  let payload = rawData;
  if (typeof payload === "string") {
    try {
      payload = JSON.parse(payload);
    } catch (error) {
      return [];
    }
  }
  // 两个平台的角色详情都使用 data.list，缓存可沿用相同的解析方式。
  return Array.isArray(payload?.data?.list) ? payload.data.list : [];
};

const artifactPropText = (propId) => {
  return artifactPropNameMap[propId] || `词条 ${propId || "-"}`;
};

const isPercentArtifactProp = (propId) => {
  const name = artifactPropText(propId);
  // 米游社原始值部分百分比词条只给数字，这里按词条类型补齐云崽同款百分号。
  return /%|率|效率|伤害|加成/.test(name);
};

const compactArtifactPropName = (name) => {
  return String(name || "-")
    .replace("元素伤害加成", "伤")
    .replace("物理伤害加成", "物伤")
    .replace("元素充能效率", "充能")
    .replace("元素精通", "精通")
    .replace("暴击伤害", "爆伤")
    .replace("暴击率", "暴率")
    .replace("生命值%", "生命")
    .replace("攻击力%", "攻击")
    .replace("防御力%", "防御")
    .replace("治疗加成", "治疗");
};

const displayArtifactPropText = (propId) => {
  const name = artifactPropText(propId);
  return isMobileViewport.value ? compactArtifactPropName(name) : name;
};

const formatArtifactValue = (value, propId) => {
  if (value == null || value === "") {
    return "-";
  }
  const shouldShowPercent = isPercentArtifactProp(propId);
  if (typeof value !== "number") {
    const text = String(value);
    if (text === "-" || text === "—") {
      return text;
    }
    if (!shouldShowPercent || text.includes("%")) {
      return text;
    }
    return `${text}%`;
  }
  let text = "";
  if (Math.abs(value) >= 100 || Number.isInteger(value)) {
    text = `${value}`;
  } else {
    text = `${value.toFixed(1)}`;
  }
  return shouldShowPercent ? `${text}%` : text;
};

const resetCharacterState = () => {
  characterLoaded.value = false;
  characterError.value = "";
  characterRole.value = null;
  characterRecords.value = [];
  characterUpdatedAt.value = "";
  cultivationBagAccount.value = null; // 新账号重新读取各自记忆的扫描账户关联。
  activeAvatar.value = null;
  characterDetailModalVisible.value = false;
  cultivationModalVisible.value = false;
  cultivationLoadingCharacter.value = "";
  cultivationInfo.value = null;
  cultivationError.value = "";
  // 清空角色面板时同步关闭批量材料结果，避免弹窗继续展示已失效的角色。
  readyUpgradeModalVisible.value = false;
  readyUpgradeLoading.value = false;
  readyUpgradeCandidates.value = [];
  readyUpgradeFailedNames.value = [];
  readyUpgradeError.value = "";
  selectedTierFilter.value = "全部";
  characterSearchKeyword.value = "";
};

const handleViewportResize = () => {
  viewportWidth.value = window.innerWidth;
  // 浏览器地址栏和横竖屏切换也会改变可用高度，下一帧重新贴合海报。
  nextTick(() => window.requestAnimationFrame(fitMobilePoster));
};

const openAvatarDetail = (avatar) => {
  detailCharacterSearchKeyword.value = "";
  activeAvatar.value = avatar;
  characterDetailModalVisible.value = true;
};

// 写入页面自己的账号记忆；浏览器禁用存储时仍允许本次正常切换。
const rememberCultivationBagAccount = (account) => {
  // 扫描账户按面板身份记忆，跨页面跳转沿用同一手动关联。
  const uid = cultivationTarget.value?.uid || characterRole.value?.game_uid;
  const region = cultivationTarget.value?.region || characterRole.value?.region;
  if (uid && region) rememberCultivationSelection(uid, region, account);
  try {
    localStorage.setItem(CULTIVATION_BAG_ACCOUNT_STORAGE_KEY, account);
  } catch {
    // 隐私模式中的存储异常不影响当前弹窗的数据选择。
  }
};

// 每次计算都清理旧库存并固定面板身份，只有最后一次请求可以提交结果。
const loadCharacterCultivation = async () => {
  const target = cultivationTarget.value;
  const account = cultivationBagAccount.value;
  if (!target || account === null || !cultivationModalVisible.value || cultivationDisposed) {
    return;
  }
  const request = ++cultivationCalculationRequest;
  cultivationLoadingCharacter.value = target.name;
  cultivationError.value = "";
  cultivationInfo.value = null;
  cultivationFailedIcons.value = new Set();
  const isCurrent = () =>
    request === cultivationCalculationRequest && cultivationModalVisible.value && !cultivationDisposed;
  try {
    const options = { bagAccount: account, ...cultivationTargetParams(cultivationGoal.value) };
    // 身份字段成对提交，由后端拒绝不完整身份，避免悄悄换成全局当前账号。
    if (target.uid || target.region) {
      options.uid = target.uid;
      options.region = target.region;
    }
    const response = await apiMethods.getCharacterPlanInfo(target.name, options);
    if (!isCurrent()) {
      return;
    }
    if (response?.status !== "success" || !response.data) {
      throw new Error(response?.message || response?.error || "角色培养接口没有返回数据");
    }
    cultivationInfo.value = response.data;
  } catch (error) {
    if (isCurrent()) {
      cultivationError.value =
        error?.message || error?.msg || error?.error || "读取角色培养信息失败";
    }
  } finally {
    if (isCurrent()) {
      cultivationLoadingCharacter.value = "";
    }
  }
};

// 打开弹窗与手动重试均刷新账户列表，多账户场景要求明确选择，禁止静默切换库存。
const loadCultivationBagAccounts = async () => {
  if (!cultivationModalVisible.value || cultivationDisposed) {
    return;
  }
  const request = ++cultivationAccountsRequest;
  ++cultivationCalculationRequest;
  cultivationAccountsLoading.value = true;
  cultivationAccountsError.value = "";
  cultivationAccountNotice.value = "";
  cultivationAccountNoticeType.value = "info";
  cultivationLoadingCharacter.value = "";
  cultivationInfo.value = null;
  cultivationError.value = "";
  const isCurrent = () =>
    request === cultivationAccountsRequest && cultivationModalVisible.value && !cultivationDisposed;
  try {
    const response = await apiMethods.getBagScanAccounts();
    if (!isCurrent()) {
      return;
    }
    const payload = response?.data || response;
    if (!Array.isArray(payload?.accounts)) {
      throw new Error(response?.message || response?.error || "读取扫描账户列表失败");
    }
    cultivationBagAccounts.value = payload.accounts.filter((item) => typeof item.account === "string");
    const selectedExists = cultivationBagAccounts.value.some((item) => item.account === cultivationBagAccount.value);
    if (!selectedExists) {
      const hadSelection = cultivationBagAccount.value !== null;
      cultivationBagAccount.value = cultivationBagAccounts.value.length === 1 ? cultivationBagAccounts.value[0].account : null;
      if (hadSelection) {
        cultivationAccountNoticeType.value = "warning";
        cultivationAccountNotice.value = cultivationBagAccount.value === null
          ? "上次选择的扫描账户已不存在，当前没有可用账户。"
          : "上次选择的扫描账户已不存在，请确认当前唯一扫描账户。";
      } else if (cultivationBagAccount.value !== null) {
        // 首次使用默认账户也展示来源，避免用户误以为库存来自当前角色账号。
        const selected = cultivationBagAccounts.value.find((item) => item.account === cultivationBagAccount.value);
        cultivationAccountNotice.value = `当前扫描账户：${selected?.label || selected?.account || "根目录兼容数据"}`;
      } else if (cultivationBagAccounts.value.length > 1) {
        cultivationAccountNotice.value = "请选择与当前面板对应的扫描账户，角色面板与背包库存来自两个独立来源。";
      }
    }
    if (cultivationBagAccount.value !== null) {
      rememberCultivationBagAccount(cultivationBagAccount.value);
      // 列表已可用时立即放开选择器，材料请求期间仍允许继续切换用户。
      cultivationAccountsLoading.value = false;
      await loadCharacterCultivation();
    }
  } catch (error) {
    if (isCurrent()) {
      cultivationBagAccounts.value = [];
      cultivationAccountsError.value = error?.message || error?.error || "读取扫描账户列表失败";
    }
  } finally {
    if (isCurrent()) {
      cultivationAccountsLoading.value = false;
    }
  }
};

// 仅改变扫描库存来源，当前角色的等级、天赋和远程需求缓存继续沿用。
const changeCultivationBagAccount = (account) => {
  cultivationBagAccount.value = account;
  cultivationAccountNotice.value = "";
  rememberCultivationBagAccount(account);
  loadCharacterCultivation();
};

// 打开时捕获当前面板身份，避免全局账号变化影响本次角色的需求计算。
const openCharacterCultivation = async (avatar) => {
  const name = String(avatarBase(avatar)?.name || "").trim();
  if (!name) {
    message.warning("当前角色没有可用名称");
    return;
  }
  cultivationTarget.value = {
    name,
    uid: String(characterRole.value?.game_uid || "").trim(),
    region: String(characterRole.value?.region || "").trim(),
  };
  // 打开时恢复当前账号的库存关联，并显式显示临界等级的突破状态。
  cultivationCurrentLevel.value = Number(avatarBase(avatar).level) || 1;
  cultivationCurrentTalents.value = talentEntries(avatar).map((item) => item.original || item.level || 1);
  cultivationGoal.value = defaultCultivationTarget(name, cultivationCurrentLevel.value, avatarBase(avatar).promote_level);
  const selectionKey = JSON.stringify([cultivationTarget.value.uid, cultivationTarget.value.region]);
  cultivationBagAccount.value = readCultivationSelection().bags[selectionKey] ?? null;
  cultivationMissingOnly.value = false;
  cultivationCategory.value = "全部";
  cultivationModalVisible.value = true;
  await loadCultivationBagAccounts();
};

// 批量弹窗使用与单角色培养相同的天赋缩写，保持材料对照的阅读方式一致。
const readyUpgradeTalentText = (talents) => {
  const values = Array.isArray(talents) ? talents : [];
  return `A ${values[0] ?? 0} · E ${values[1] ?? 0} · Q ${values[2] ?? 0}`;
};

// 读取扫描账户并沿用上次选择，空字符串仍表示根目录兼容库存。
const resolveReadyUpgradeBagAccount = (response) => {
  const payload = response?.data || response;
  if (!Array.isArray(payload?.accounts)) {
    throw new Error(response?.message || response?.error || "读取扫描账户列表失败");
  }
  cultivationBagAccounts.value = payload.accounts.filter(
    (item) => typeof item.account === "string",
  );
  const selectedExists = cultivationBagAccounts.value.some(
    (item) => item.account === cultivationBagAccount.value,
  );
  if (!selectedExists) {
    const hadSelection = cultivationBagAccount.value !== null;
    // 多库存不沿用其他账号的默认账户，用户需要在当前弹窗中明确选择。
    cultivationBagAccount.value = cultivationBagAccounts.value.length === 1 ? cultivationBagAccounts.value[0].account : null;
    readyUpgradeAccountNotice.value = hadSelection
      ? cultivationBagAccount.value === null
        ? "上次选择的扫描账户已不存在，当前没有可用账户。"
        : "上次选择的扫描账户已不存在，请确认当前唯一账户。"
      : "";
  }
  if (cultivationBagAccount.value === null) {
    throw new Error(cultivationBagAccounts.value.length ? "请先选择与当前面板对应的扫描账户，再重新扫描" : "暂无扫描账户数据，请先完成背包扫描后重试");
  }
  rememberCultivationBagAccount(cultivationBagAccount.value);
  return cultivationBagAccount.value;
};

// 按固定并发数查询角色，避免一次打开弹窗时向后端同时发起过多培养计算。
const fetchReadyUpgradeCharacterResults = async (avatars, options, isCurrent) => {
  const results = new Array(avatars.length).fill(null);
  const failedNames = [];
  let nextIndex = 0;
  const worker = async () => {
    while (isCurrent()) {
      const index = nextIndex++;
      if (index >= avatars.length) {
        return;
      }
      const avatar = avatars[index];
      const name = String(avatarBase(avatar)?.name || "").trim();
      if (!name) {
        failedNames.push("未命名角色");
        continue;
      }
      try {
        const response = await apiMethods.getCharacterPlanInfo(name, options);
        if (!isCurrent()) {
          return;
        }
        if (response?.status !== "success" || !response.data) {
          throw new Error(response?.message || response?.error || "角色培养接口没有返回数据");
        }
        const materials = Array.isArray(response.data.materials)
          ? response.data.materials
          : [];
        // 没有有效材料需求时不计入候选，避免满级角色被误判为“材料已齐”。
        const hasValidRequirement = materials.length > 0 && materials.every((material) => (
          String(material?.name || "").trim() &&
          Number(material?.required) > 0
        ));
        const isReady = hasValidRequirement && materials.every(
          (material) => Number(material?.missing) <= 0,
        );
        if (isReady) {
          results[index] = {
            key: avatarRowKey(avatar) || name,
            name: response.data.name || name,
            level: response.data.level ?? avatarBase(avatar).level ?? 0,
            talents: response.data.talents,
            avatarImage: avatarBase(avatar).image || "",
            materials,
          };
        }
      } catch (error) {
        failedNames.push(name);
      }
    }
  };
  const workerCount = Math.min(4, Math.max(1, avatars.length));
  await Promise.all(Array.from({ length: workerCount }, () => worker()));
  return {
    candidates: results.filter(Boolean),
    failedNames,
  };
};

// 打开批量结果弹窗并立即按当前扫描账户计算所有角色。
const openReadyUpgradeCharacters = async () => {
  if (!characterRecords.value.length) {
    message.warning("请先加载角色面板数据");
    return;
  }
  readyUpgradeModalVisible.value = true;
  await loadReadyUpgradeCandidates();
};

// 重新读取账户、批量计算材料，并让旧请求无法覆盖当前弹窗结果。
const loadReadyUpgradeCandidates = async () => {
  if (!readyUpgradeModalVisible.value || cultivationDisposed) {
    return;
  }
  const request = ++readyUpgradeRequest;
  readyUpgradeLoading.value = true;
  readyUpgradeError.value = "";
  readyUpgradeCandidates.value = [];
  readyUpgradeFailedNames.value = [];
  const isCurrent = () =>
    request === readyUpgradeRequest &&
    readyUpgradeModalVisible.value &&
    !cultivationDisposed;
  try {
    const accountsResponse = await apiMethods.getBagScanAccounts();
    if (!isCurrent()) {
      return;
    }
    const bagAccount = resolveReadyUpgradeBagAccount(accountsResponse);
    const options = { bagAccount };
    // 身份字段成对提交，确保批量结果和当前面板属于同一游戏角色。
    const panelUid = String(characterRole.value?.game_uid || "").trim();
    const panelRegion = String(characterRole.value?.region || "").trim();
    if (panelUid && panelRegion) {
      options.uid = panelUid;
      options.region = panelRegion;
    }
    const result = await fetchReadyUpgradeCharacterResults(
      characterRecords.value,
      options,
      isCurrent,
    );
    if (!isCurrent()) {
      return;
    }
    readyUpgradeCandidates.value = result.candidates;
    readyUpgradeFailedNames.value = result.failedNames;
    if (!result.candidates.length && result.failedNames.length === characterRecords.value.length) {
      readyUpgradeError.value = "所有角色材料计算均失败，请检查扫描账户后重试";
    }
  } catch (error) {
    if (isCurrent()) {
      readyUpgradeError.value =
        error?.message || error?.msg || error?.error || "读取可升级角色失败";
    }
  } finally {
    if (isCurrent()) {
      readyUpgradeLoading.value = false;
    }
  }
};

// 批量弹窗切换扫描账户后立即重算，保证已有数量来自用户当前选择。
const changeReadyUpgradeBagAccount = (account) => {
  cultivationBagAccount.value = account;
  readyUpgradeAccountNotice.value = "";
  rememberCultivationBagAccount(account);
  loadReadyUpgradeCandidates();
};

// 同步使关窗前的异步请求失效，下一次打开不会收到上一角色或账号的结果。
watch(cultivationModalVisible, (visible) => {
  if (!visible) {
    ++cultivationAccountsRequest;
    ++cultivationCalculationRequest;
    cultivationAccountsLoading.value = false;
    cultivationLoadingCharacter.value = "";
    cultivationInfo.value = null;
    cultivationTarget.value = null;
  }
}, { flush: "sync" });

// 关闭批量弹窗时清理候选结果，并使进行中的角色请求失效。
watch(readyUpgradeModalVisible, (visible) => {
  if (!visible) {
    ++readyUpgradeRequest;
    readyUpgradeLoading.value = false;
    readyUpgradeError.value = "";
    readyUpgradeCandidates.value = [];
    readyUpgradeFailedNames.value = [];
    readyUpgradeAccountNotice.value = "";
  }
}, { flush: "sync" });

// 侧栏选中角色时保留搜索条件，便于连续查看搜索结果。
const selectDetailAvatar = (avatar) => {
  activeAvatar.value = avatar;
};

const handleAvatarRowKeydown = (event, avatar) => {
  if (event.key !== "Enter" && event.key !== " ") {
    return;
  }
  event.preventDefault();
  openAvatarDetail(avatar);
};

const formatUpdatedAt = (value) => {
  if (!value) {
    return "";
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }
  return date.toLocaleString();
};

const applyCharacterPayload = (payload) => {
  characterRole.value = payload?.role || null;
  characterRecords.value = Array.isArray(payload?.avatars)
    ? payload.avatars
    : parseRawCharacterList(payload?.raw_data);
  characterUpdatedAt.value = formatUpdatedAt(payload?.updated_at);
  characterLoaded.value = true;
  // 成功结果反向锁定面板选择，后续读取与联网更新都使用同一身份。
  if (characterRole.value?.game_uid && characterRole.value?.region) {
    mysPanelSelection.value = {
      ...(mysPanelSelection.value || {}),
      uid: characterRole.value.game_uid,
      region: characterRole.value.region,
    };
    rememberCultivationSelection(characterRole.value.game_uid, characterRole.value.region, null); // 仅更新面板记忆，保留各账号已有库存关联。
  }
};

// 面板请求共用序号，刷新失败保留旧缓存，切换账号后旧响应不能再覆盖页面。
const requestCharacterInfo = async (refresh = false) => {
  const request = ++characterRequestSequence;
  const identity = mysPanelSelection.value ? { ...mysPanelSelection.value } : {};
  if (!identity.accountId || !identity.uid || !identity.region) {
    characterLoading.value = false;
    characterRefreshing.value = false;
    characterError.value = "请先选择原神角色。";
    return;
  }
  characterLoading.value = true;
  characterRefreshing.value = refresh;
  characterError.value = "";
  try {
    const res = refresh ? await apiMethods.refreshMysCharacterInfo(identity) : await apiMethods.getMysCharacterInfo(identity);
    if (request !== characterRequestSequence || cultivationDisposed) return;
    if (res?.status !== "success") {
      throw new Error(res?.message || "读取角色面板失败");
    }
    if (identity.uid && (res.data?.role?.game_uid !== identity.uid || res.data?.role?.region !== identity.region)) {
      throw new Error("返回的面板账号与选择不一致，已拒绝显示");
    }
    applyCharacterPayload(res?.data);
    if (!characterRecords.value.length) {
      message.warning("已读取本地缓存，但没有角色数据");
      return;
    }
    if (refresh) {
      await mysContext.load(identity);
      if (request !== characterRequestSequence || cultivationDisposed) return; // 等待培养上下文期间也可能切换账户。
      message.success(`面板已更新，共 ${characterRecords.value.length} 位角色；背包库存仍以扫描时间为准`);
    }
  } catch (error) {
    if (request !== characterRequestSequence || cultivationDisposed) return;
    characterError.value = `${error?.message || error?.error || "读取角色面板失败"}${characterRecords.value.length ? "；当前继续显示上次成功读取的缓存。" : ""}`;
    message.error(maskRoleMessage(characterError.value, identity.uid));
  } finally {
    if (request === characterRequestSequence && !cultivationDisposed) {
      characterLoading.value = false;
      characterRefreshing.value = false;
    }
  }
};
const loadCharacterInfo = () => requestCharacterInfo(false); // 重新读取缓存不访问米游社。
const refreshCharacterInfo = () => requestCharacterInfo(true); // 只有此入口明确请求联网更新。

// 切换账号立刻失效培养和批量检查，避免把上个账号的结果带入新账号。
// 切换统一账户选择器后立即清空旧面板，避免多个账户的响应交叉显示。
const changeMysPanelSelection = async (selection) => {
  const request = ++characterRequestSequence; // 切换处理本身也绑定序号，避免迟到处理重新发起请求。
  cultivationModalVisible.value = false;
  characterDetailModalVisible.value = false;
  readyUpgradeModalVisible.value = false;
  ++readyUpgradeRequest;
  ++cultivationAccountsRequest; // 切换时连同隐藏弹窗的请求与加载状态一起作废。
  ++cultivationCalculationRequest;
  cultivationLoadingCharacter.value = "";
  cultivationAccountsLoading.value = false;
  cultivationInfo.value = null;
  cultivationError.value = "";
  readyUpgradeLoading.value = false;
  readyUpgradeCandidates.value = [];
  characterLoading.value = false;
  characterRefreshing.value = false;
  characterRecords.value = [];
  characterRole.value = null;
  characterLoaded.value = false;
  characterError.value = "";
  characterUpdatedAt.value = "";
  cultivationBagAccount.value = null; // 切换账号后不能沿用上个账号的库存选择。
  if (!selection) {
    mysPanelSelection.value = null;
    characterLoading.value = false;
    characterRefreshing.value = false;
    return;
  }
  mysPanelSelection.value = { ...selection };
  await mysContext.load({ uid: selection.uid, region: selection.region });
  if (request !== characterRequestSequence || cultivationDisposed) return;
  await loadCharacterInfo();
};

// 账户工作区只保留管理入口，凭据不会在角色面板页重复录入。
const goMysAccounts = () => mysRouter.push("/MysAccounts");

// 脚本入口只传递可选面板和目标，手工填写不依赖扫描账户或计划。
const goCultivationWorkbench = (extra = {}) => {
  const role = characterRole.value;
  const query = role?.game_uid && role?.region
    ? { accountId: mysPanelSelection.value?.accountId, uid: role.game_uid, region: role.region }
    : {};
  mysRouter.push({ path: "/CharacterPlan", query: { ...query, ...extra } });
};
const fillAvatarCultivationScript = (avatar) => {
  const name = avatarBase(avatar).name;
  const target = defaultCultivationTarget(name, avatarBase(avatar).level, avatarBase(avatar).promote_level);
  goCultivationWorkbench({ character: name, target: JSON.stringify(target) });
};
const fillCurrentCultivationScript = () => {
  if (!cultivationTarget.value || !cultivationGoal.value) return;
  goCultivationWorkbench({ character: cultivationTarget.value.name, target: JSON.stringify(cultivationGoal.value) });
};

// 弹窗挂载后观察内容尺寸，图片和异步数据变化时无需用户手动刷新。
watch(
  [characterDetailModalVisible, activeAvatar, isSingleScreenMobile],
  async () => {
    mobilePosterReady.value = false;
    await nextTick();
    mobilePosterObserver?.disconnect();
    if (isSingleScreenMobile.value && characterDetailModalVisible.value) {
      if (mobilePosterElement.value) {
        mobilePosterObserver?.observe(mobilePosterElement.value);
      }
      window.requestAnimationFrame(fitMobilePoster);
    }
  },
);

// 箭头切换、打开弹窗或调整窗口后，让桌面侧栏中的当前角色保持在可见范围内。
watch(
  [activeAvatar, characterDetailModalVisible, detailSidebarCharacters, viewportWidth],
  async () => {
    if (!characterDetailModalVisible.value || isMobileViewport.value) {
      return;
    }
    await nextTick();
    const list = detailRosterListElement.value;
    const item = list?.querySelector(".desktop-profile-roster-item--active");
    if (!list || !item) {
      return;
    }
    const listRect = list.getBoundingClientRect();
    const itemRect = item.getBoundingClientRect();
    if (itemRect.top < listRect.top) {
      list.scrollTop += itemRect.top - listRect.top - 6;
    } else if (itemRect.bottom > listRect.bottom) {
      list.scrollTop += itemRect.bottom - listRect.bottom + 6;
    }
  },
);

// 修改目标即清除旧计算结果，用户确认新目标后再显式请求材料。
watch(cultivationGoal, () => {
  ++cultivationCalculationRequest;
  cultivationLoadingCharacter.value = "";
  cultivationInfo.value = null;
  cultivationError.value = "";
}, { deep: true, flush: "sync" });

onMounted(async () => {
  // 不支持尺寸观察器的旧版 WebView 仍可通过窗口尺寸事件完成适配。
  if (typeof ResizeObserver !== "undefined") {
    mobilePosterObserver = new ResizeObserver(fitMobilePoster);
  }
  handleViewportResize();
  window.addEventListener("resize", handleViewportResize);
  window.visualViewport?.addEventListener("resize", handleViewportResize);
  // 统一账户选择器负责恢复跨页面身份，角色面板只在收到明确选择后读取缓存。
});

onUnmounted(() => {
  // 卸载后失效全部培养请求，防止迟到响应继续写入组件状态。
  cultivationDisposed = true;
  ++characterRequestSequence;
  ++cultivationAccountsRequest;
  ++cultivationCalculationRequest;
  ++readyUpgradeRequest;
  mobilePosterObserver?.disconnect();
  window.removeEventListener("resize", handleViewportResize);
  window.visualViewport?.removeEventListener("resize", handleViewportResize);
});
</script>

<style scoped>
.mys-tool {
  min-height: 100vh;
  padding: 40px 30px 80px;
  background:
    radial-gradient(
      circle at top,
      rgba(255, 196, 233, 0.65) 0%,
      rgba(249, 241, 255, 0.88) 36%,
      rgba(253, 251, 255, 1) 100%
    ),
    linear-gradient(
      135deg,
      rgba(255, 244, 250, 0.92),
      rgba(244, 248, 255, 0.88)
    );
}
.mys-workspace-header {
  display: flex;
  position: relative;
  z-index: 2;
  align-items: center;
  justify-content: space-between;
  gap: 22px;
  margin-bottom: 24px;
  padding: 16px 18px 16px 22px;
  border-radius: 18px;
}
.mys-workspace-brand {
  min-width: 0;
}
.mys-workspace-brand > span {
  color: #b24c89;
  font-size: 10px;
  font-weight: 900;
}
.mys-workspace-brand h1 {
  margin: 2px 0 0;
  color: #3f274c;
  font-size: 23px;
  font-weight: 900;
  line-height: 1.2;
}
.mys-workspace-controls {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 10px;
}
.mys-workspace-tabs {
  display: grid;
  grid-template-columns: repeat(3, minmax(132px, 1fr));
  gap: 4px;
  padding: 4px;
  border: 1px solid rgba(255, 205, 228, 0.82);
  border-radius: 8px;
  background: rgba(255, 245, 250, 0.78);
}
.mys-workspace-tabs button {
  display: inline-flex;
  min-height: 38px;
  align-items: center;
  justify-content: center;
  gap: 7px;
  padding: 6px 12px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: #836d8d;
  font-size: 12px;
  font-weight: 800;
  cursor: pointer;
  transition: background 0.18s ease, color 0.18s ease, box-shadow 0.18s ease;
}
.mys-workspace-tabs button:hover {
  color: #d63384;
}
.mys-workspace-tabs button:focus-visible {
  outline: 2px solid rgba(235, 47, 150, 0.42);
  outline-offset: 1px;
}
.mys-workspace-tabs .mys-workspace-tab--active {
  background: #fff;
  color: #eb2f96;
  box-shadow: 0 5px 14px rgba(214, 51, 132, 0.13);
}
.mys-workspace-tabs :deep(.anticon) {
  font-size: 15px;
}
.mys-workspace-view {
  min-width: 0;
}
/* 策略区说明卡与页面的浅色玻璃风格保持一致，同时明确动画数据的估算属性。 */
.strategy-preview-intro {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  margin-bottom: 14px;
  padding: 18px 20px;
  border: 1px solid rgba(255, 208, 229, 0.86);
  border-radius: 16px;
  background: linear-gradient(110deg, rgba(255, 255, 255, 0.88), rgba(255, 245, 251, 0.8));
  box-shadow: 0 10px 24px rgba(214, 51, 132, 0.08);
}
.strategy-preview-intro-kicker {
  color: #704c79;
  font-size: 11px;
  font-weight: 800;
  letter-spacing: 0.08em;
}
.strategy-preview-intro h2 {
  margin: 4px 0;
  color: #3f3349;
  font-size: 20px;
}
.strategy-preview-intro p {
  margin: 0;
  color: #6f6478;
  font-size: 13px;
}
.strategy-preview-intro-badge {
  display: flex;
  flex: none;
  flex-direction: column;
  gap: 3px;
  padding: 10px 13px;
  border: 1px solid rgba(255, 174, 211, 0.8);
  border-radius: 12px;
  background: rgba(255, 237, 247, 0.8);
  color: #704c79;
  font-size: 11px;
  text-align: right;
}
.strategy-preview-intro-badge strong {
  color: #704c79;
  font-size: 13px;
}
.strategy-legacy-action {
  display: flex;
  justify-content: flex-end;
  margin-bottom: 10px;
}
.strategy-legacy-action :deep(.ant-btn) {
  border-color: rgba(255, 190, 220, 0.9);
  background: rgba(255, 255, 255, 0.76);
  color: #704c79;
  font-weight: 700;
  box-shadow: 0 6px 16px rgba(214, 51, 132, 0.08);
}
.strategy-legacy-action :deep(.ant-btn:hover) {
  border-color: #ff85c0;
  background: #fff0f6;
  color: #704c79;
}
.glass-panel {
  border-radius: 24px;
  background: rgba(255, 255, 255, 0.8);
  border: 1px solid rgba(255, 255, 255, 0.4);
  box-shadow: 0 25px 60px rgba(255, 105, 180, 0.15);
  backdrop-filter: blur(12px);
}
.hero-card {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 32px;
  margin-bottom: 32px;
}
.hero-text h1 {
  font-size: 36px;
  color: #ff4fa5;
  margin-bottom: 12px;
}
.hero-text p {
  color: #7a7a8c;
  font-size: 16px;
  margin-bottom: 24px;
}
.hero-actions {
  display: flex;
  gap: 16px;
  flex-wrap: wrap;
}
.fill-config-button {
  border-color: rgba(82, 196, 26, 0.65);
  background: rgba(246, 255, 237, 0.9);
  color: #237804;
  font-weight: 700;
}
.fill-config-button:hover,
.fill-config-button:focus {
  border-color: #52c41a;
  color: #135200;
}
.hero-stats {
  display: flex;
  gap: 24px;
}
.stat-item {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
}
.stat-label {
  color: #9a9ab3;
  font-size: 14px;
}
.stat-value {
  color: #ff4fa5;
  font-size: 18px;
  font-weight: 700;
}
.cards-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
  gap: 24px;
  margin-bottom: 24px;
}
.mys-card {
  border-radius: 20px;
  border: none;
  box-shadow: 0 20px 40px rgba(149, 117, 205, 0.15);
}
.qr-section {
  display: grid;
  grid-template-columns: 220px 1fr;
  gap: 16px;
  margin-bottom: 16px;
}
.qr-preview {
  width: 220px;
  height: 220px;
  border-radius: 16px;
  background: rgba(255, 255, 255, 0.9);
  display: flex;
  align-items: center;
  justify-content: center;
  border: 1px dashed rgba(255, 105, 180, 0.4);
}
.qr-preview img {
  width: 100%;
  height: 100%;
  object-fit: contain;
}
.qr-placeholder {
  width: 220px;
  height: 220px;
  border-radius: 16px;
  background: rgba(255, 255, 255, 0.6);
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  color: #aaa;
}
.qr-info {
  font-size: 14px;
  color: #6f6f8d;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.qr-info .warning {
  color: #ff4f4f;
}
.checkin-config-panel {
  margin: 4px 0 16px;
  padding: 14px 16px;
  border: 1px solid rgba(255, 214, 231, 0.78);
  border-radius: 14px;
  background: rgba(255, 250, 253, 0.72);
}
.checkin-config-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 10px;
  color: #8a6580;
  font-size: 13px;
  font-weight: 800;
}
.checkin-options {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(128px, 1fr));
  gap: 8px 12px;
}
.checkin-options :deep(.ant-checkbox-wrapper) {
  min-height: 30px;
  margin-inline-start: 0;
  padding: 5px 8px;
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.62);
  color: #6f6f8d;
  font-weight: 650;
}
.checkin-config-actions {
  display: flex;
  justify-content: flex-end;
  margin-top: 14px;
}
.qr-log {
  font-size: 12px;
  color: #666;
  max-height: 160px;
  overflow-y: auto;
  background: rgba(0, 0, 0, 0.03);
  border-radius: 8px;
  padding: 8px 12px;
}
.manual-login-card {
  margin-bottom: 24px;
}
.manual-login-alert {
  margin-bottom: 18px;
}
.manual-credential-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 18px;
}
.manual-credential-field {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.manual-credential-field label {
  color: #5f4968;
  font-size: 14px;
  font-weight: 700;
}
.manual-credential-field :deep(textarea) {
  min-height: 92px;
  resize: vertical;
  overflow-wrap: anywhere;
}
.manual-login-actions {
  display: flex;
  justify-content: flex-end;
  margin-top: 18px;
}
@media (max-width: 768px) {
  .manual-credential-grid {
    grid-template-columns: 1fr;
  }

  .manual-login-actions .ant-btn {
    width: 100%;
  }
}
.character-panel-card :deep(.ant-card-head) {
  border-bottom: none;
  padding-bottom: 0;
}
.character-panel-title {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
  flex-wrap: wrap;
}
.panel-title-main {
  font-size: 22px;
  font-weight: 700;
  color: #443156;
}
.panel-title-sub {
  margin-top: 6px;
  color: #8f7f99;
  font-size: 14px;
}
.character-panel-actions {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
}

@media (max-width: 520px) {
  .auto-fight-candidate-list {
    grid-template-columns: 1fr;
  }

  .auto-fight-action-grid {
    grid-template-columns: 1fr;
  }
}
.character-error {
  margin-bottom: 20px;
}
.account-summary-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
  gap: 16px;
  margin-bottom: 24px;
}
.summary-tile {
  padding: 18px 20px;
  border-radius: 18px;
  background: linear-gradient(
    160deg,
    rgba(255, 255, 255, 0.94),
    rgba(255, 233, 244, 0.86)
  );
  border: 1px solid rgba(255, 170, 209, 0.26);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.8);
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.summary-label {
  font-size: 12px;
  color: #9b8aa5;
  letter-spacing: 0.06em;
}
.summary-value {
  font-size: 18px;
  color: #3f274c;
  font-weight: 700;
}
.character-loading,
.character-empty {
  min-height: 260px;
  border-radius: 20px;
  background: rgba(255, 255, 255, 0.58);
  border: 1px dashed rgba(255, 162, 204, 0.3);
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 16px;
}
.character-loading p {
  color: #8e7898;
}
.tier-stats-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
  gap: 14px;
  margin-bottom: 22px;
}
.tier-stat-card {
  border: 1px solid rgba(255, 182, 221, 0.26);
  border-radius: 18px;
  background: linear-gradient(
    160deg,
    rgba(255, 255, 255, 0.95),
    rgba(255, 240, 247, 0.85)
  );
  padding: 16px 18px;
  text-align: left;
  display: flex;
  flex-direction: column;
  gap: 8px;
  cursor: pointer;
  transition:
    transform 0.2s ease,
    box-shadow 0.2s ease,
    border-color 0.2s ease;
  box-shadow: 0 14px 26px rgba(220, 135, 184, 0.08);
}
.tier-stat-card:hover {
  transform: translateY(-2px);
  border-color: rgba(255, 125, 188, 0.42);
  box-shadow: 0 18px 30px rgba(220, 135, 184, 0.14);
}
.tier-stat-card--active {
  border-color: rgba(255, 95, 168, 0.6);
  background: linear-gradient(
    160deg,
    rgba(255, 245, 250, 0.98),
    rgba(255, 223, 238, 0.92)
  );
  box-shadow: 0 18px 34px rgba(220, 110, 170, 0.2);
}
.tier-stat-label {
  font-size: 13px;
  color: #9b8aa5;
}
.tier-stat-value {
  font-size: 24px;
  color: #3f274c;
}
.avatar-face {
  width: 76px;
  height: 76px;
  border-radius: 22px;
  overflow: hidden;
  background: linear-gradient(
    145deg,
    rgba(255, 212, 230, 0.65),
    rgba(255, 255, 255, 0.95)
  );
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}
.avatar-face img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.avatar-face-fallback {
  font-size: 28px;
  font-weight: 700;
  color: #b24c89;
}
.avatar-table-shell {
  overflow-x: auto;
  padding: 10px;
  border-radius: 22px;
  border: 1px solid rgba(255, 198, 224, 0.46);
  background: linear-gradient(
    155deg,
    rgba(255, 255, 255, 0.82),
    rgba(255, 246, 251, 0.74)
  );
  box-shadow: 0 18px 32px rgba(220, 135, 184, 0.1);
}
/* 操作列同时容纳培养材料和脚本入口，桌面端保持按钮完整可读。 */
.avatar-roster-table {
  min-width: 1070px;
}
.avatar-roster-head,
.avatar-roster-row {
  display: grid;
  grid-template-columns:
    minmax(240px, 1.5fr) minmax(180px, 1fr) 92px 112px
    150px 190px;
  align-items: center;
  column-gap: 14px;
}
.avatar-roster-head {
  min-height: 48px;
  padding: 0 18px;
  border: 1px solid rgba(255, 198, 224, 0.72);
  border-radius: 16px;
  background: linear-gradient(
    90deg,
    rgba(255, 250, 253, 0.96),
    rgba(255, 239, 248, 0.9)
  );
  color: #9b5c82;
  font-size: 13px;
  font-weight: 700;
}
.avatar-roster-row {
  position: relative;
  min-height: 76px;
  margin-top: 10px;
  padding: 10px 18px;
  overflow: hidden;
  border: 1px solid rgba(255, 214, 231, 0.72);
  border-radius: 18px;
  background: linear-gradient(
    120deg,
    rgba(255, 255, 255, 0.96),
    rgba(255, 249, 252, 0.9)
  );
  box-shadow: 0 10px 24px rgba(220, 135, 184, 0.08);
  cursor: pointer;
  transition:
    transform 0.18s ease,
    border-color 0.18s ease,
    box-shadow 0.18s ease,
    background 0.18s ease;
}
.avatar-roster-row::before {
  position: absolute;
  top: 14px;
  bottom: 14px;
  left: 0;
  width: 4px;
  border-radius: 0 999px 999px 0;
  background: linear-gradient(180deg, #ff85c0, #b37feb);
  content: "";
  opacity: 0.76;
}
.avatar-roster-row:hover,
.avatar-roster-row:focus-visible {
  transform: translateY(-1px);
  border-color: rgba(255, 133, 192, 0.62);
  background: linear-gradient(
    120deg,
    rgba(255, 255, 255, 0.98),
    rgba(255, 242, 248, 0.94)
  );
  box-shadow: 0 16px 30px rgba(220, 135, 184, 0.14);
}
.avatar-roster-row:focus-visible {
  outline: 2px solid rgba(255, 95, 168, 0.38);
  outline-offset: 2px;
}
.avatar-roster-cell {
  min-width: 0;
  color: #4a3556;
}
.avatar-roster-role {
  display: flex;
  align-items: center;
  gap: 12px;
}
.avatar-roster-face {
  width: 52px;
  height: 52px;
  border-radius: 16px;
  border: 1px solid rgba(255, 210, 232, 0.84);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.86);
}
.avatar-roster-face .avatar-face-fallback {
  font-size: 20px;
}
.avatar-roster-main,
.avatar-roster-weapon,
.avatar-roster-score {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}
.avatar-roster-main strong,
.avatar-roster-weapon strong,
.avatar-roster-score strong {
  overflow: hidden;
  color: #382340;
  font-size: 15px;
  font-weight: 700;
  line-height: 1.4;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.avatar-roster-main span,
.avatar-roster-weapon span,
.avatar-roster-score span {
  overflow: hidden;
  color: #8d7b97;
  font-size: 12px;
  line-height: 1.45;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.avatar-roster-pill {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 54px;
  padding: 5px 10px;
  border-radius: 999px;
  border: 1px solid rgba(255, 205, 228, 0.82);
  background: rgba(255, 244, 249, 0.94);
  color: #7f4266;
  font-weight: 700;
}
.avatar-roster-aeq {
  min-width: 72px;
}
.avatar-roster-score {
  align-items: flex-start;
}
.avatar-roster-score strong {
  color: #ff4fa5;
  font-size: 21px;
  line-height: 1.1;
}
.avatar-roster-score span {
  width: fit-content;
  padding: 2px 8px;
  border-radius: 999px;
  background: rgba(255, 240, 247, 0.94);
  color: #9b5c82;
}
.avatar-roster-score--muted strong {
  color: #b6adbf;
}
.avatar-roster-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  justify-content: flex-start;
  flex-wrap: wrap;
}
.avatar-roster-actions :deep(.ant-btn) {
  border-color: rgba(255, 133, 192, 0.56);
  color: #d64f91;
}
.avatar-roster-actions :deep(.ant-btn:hover),
.avatar-roster-actions :deep(.ant-btn:focus) {
  border-color: #ff4fa5;
  color: #ff4fa5;
}

/* 批量可升级角色弹窗沿用角色面板的浅色卡片语言，并保持材料对照紧凑可读。 */
.ready-upgrade-account {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 14px;
  padding: 12px 14px;
  border: 1px solid rgba(255, 205, 228, 0.78);
  border-radius: 14px;
  background: rgba(255, 248, 252, 0.88);
}

.ready-upgrade-account label {
  flex: none;
  color: #755f81;
  font-size: 13px;
  font-weight: 700;
}

.ready-upgrade-account .ant-select {
  min-width: 210px;
}

.ready-upgrade-account > span {
  min-width: 0;
  color: #8d7b97;
  font-size: 12px;
}

.ready-upgrade-account-notice,
.ready-upgrade-warning {
  margin-bottom: 14px;
}

.ready-upgrade-loading {
  display: flex;
  min-height: 220px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 14px;
  color: #8d7b97;
}

.ready-upgrade-list {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
  max-height: min(68vh, 720px);
  overflow-y: auto;
  padding: 2px 4px 6px 2px;
}

.ready-upgrade-card {
  min-width: 0;
  padding: 14px;
  border: 1px solid rgba(255, 205, 228, 0.82);
  border-radius: 18px;
  background: linear-gradient(145deg, rgba(255, 255, 255, 0.96), rgba(255, 243, 249, 0.92));
  box-shadow: 0 12px 26px rgba(220, 135, 184, 0.1);
}

.ready-upgrade-card-head {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 12px;
}

.ready-upgrade-avatar {
  display: flex;
  width: 48px;
  height: 48px;
  flex: none;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  border: 1px solid rgba(255, 183, 216, 0.9);
  border-radius: 15px;
  background: linear-gradient(145deg, #ffe0ee, #f6eaff);
  color: #b24c89;
  font-size: 20px;
  font-weight: 800;
}

.ready-upgrade-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.ready-upgrade-role {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 3px;
}

.ready-upgrade-role strong {
  overflow: hidden;
  color: #382340;
  font-size: 16px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ready-upgrade-role span {
  overflow: hidden;
  color: #8d7b97;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ready-upgrade-materials {
  display: grid;
  gap: 7px;
}

.ready-upgrade-material {
  display: grid;
  grid-template-columns: 34px minmax(0, 1fr) auto auto;
  align-items: center;
  gap: 8px;
  min-width: 0;
  padding: 7px 8px;
  border: 1px solid rgba(255, 224, 237, 0.92);
  border-radius: 11px;
  background: rgba(255, 255, 255, 0.76);
}

.ready-upgrade-material-icon {
  display: flex;
  width: 34px;
  height: 34px;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  border-radius: 9px;
  background: linear-gradient(145deg, #fff0f7, #f5efff);
}

.ready-upgrade-material-icon img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.ready-upgrade-material-icon span {
  width: 14px;
  height: 14px;
  border: 2px solid rgba(178, 76, 137, 0.25);
  border-radius: 50%;
}

.ready-upgrade-material-main {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 2px;
}

.ready-upgrade-material-main strong {
  overflow: hidden;
  color: #4a3556;
  font-size: 13px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ready-upgrade-material-main span,
.ready-upgrade-material-amount span {
  color: #9b8aa5;
  font-size: 11px;
}

.ready-upgrade-material-amount {
  display: flex;
  min-width: 42px;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
}

.ready-upgrade-material-amount strong {
  color: #4a3556;
  font-size: 13px;
}

.ready-upgrade-material-amount--complete strong {
  color: #3d9a69;
}

.ready-upgrade-empty {
  min-height: 210px;
  padding: 28px 12px;
  border: 1px dashed rgba(255, 183, 216, 0.76);
  border-radius: 16px;
  background: rgba(255, 250, 253, 0.78);
}

@media (max-width: 760px) {
  .ready-upgrade-account {
    align-items: stretch;
    flex-wrap: wrap;
  }

  .ready-upgrade-account .ant-select {
    min-width: min(100%, 260px);
    flex: 1;
  }

  .ready-upgrade-account > span {
    flex-basis: 100%;
  }

  .ready-upgrade-list {
    grid-template-columns: 1fr;
    max-height: 62vh;
  }
}

@media (max-width: 430px) {
  .ready-upgrade-material {
    grid-template-columns: 30px minmax(0, 1fr) auto;
  }

  .ready-upgrade-material-icon {
    width: 30px;
    height: 30px;
  }

  .ready-upgrade-material-amount--complete {
    grid-column: 2 / -1;
    grid-row: 2;
    align-items: flex-start;
    flex-direction: row;
    gap: 5px;
  }
}

/* 概览卡延续角色页面的浅粉色，让等级与天赋保持同一阅读层级。 */
/* 用户选择与刷新入口在窄屏自动换行，错误状态也保留完整操作入口。 */
.character-cultivation-account {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  margin-bottom: 16px;
}

.character-cultivation-account label {
  font-weight: 600;
}

.character-cultivation-account .ant-select {
  flex: 1 1 190px;
  min-width: 0;
  max-width: 360px;
}

.character-cultivation-account > span {
  flex-basis: 100%;
  font-size: 12px;
  opacity: 0.72;
}

.character-cultivation-account-notice {
  margin-bottom: 16px;
}

/* 培养摘要使用紧凑网格，桌面端展示完整信息，手机端自动折成两列。 */
.character-cultivation-summary {
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 8px;
  margin-bottom: 18px;
}
.character-cultivation-summary > div {
  display: flex;
  min-width: 0;
  min-height: 66px;
  flex-direction: column;
  justify-content: space-between;
  gap: 6px;
  padding: 11px 13px;
  border: 1px solid #f3dce7;
  border-radius: 13px;
  background: rgba(255, 255, 255, 0.88);
}
.character-cultivation-summary span {
  color: #9c7c8f;
  font-size: 11px;
  font-weight: 700;
  white-space: nowrap;
}
.character-cultivation-summary strong {
  overflow: hidden;
  color: #664056;
  font-size: 18px;
  font-variant-numeric: tabular-nums;
  line-height: 1.25;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.character-cultivation-summary-alert {
  color: #d65c93 !important;
}
/* 树脂估算卡片用同一组摘要样式，标题说明通过悬浮提示补充未计入项。 */
.character-cultivation-resin-summary strong {
  color: #b24f83;
}
.character-cultivation-resin-note {
  margin: -8px 2px 16px;
  color: #9c7c8f;
  font-size: 11px;
  line-height: 1.6;
}
/* 标题和说明让材料卡片与顶部摘要形成明确的视觉分段。 */
.character-cultivation-heading {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 14px;
  padding: 0 2px;
  margin-bottom: 10px;
}
.character-cultivation-heading > div {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 3px;
}
.character-cultivation-heading strong {
  color: #654357;
  font-size: 15px;
}
.character-cultivation-heading > div > span {
  color: #a08493;
  font-size: 10px;
  line-height: 1.4;
}
.character-cultivation-hint {
  flex: 0 0 auto;
  color: #927080;
  font-size: 11px;
  line-height: 1.5;
  text-align: right;
}
.character-cultivation-card-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}
.character-cultivation-material-card {
  min-width: 0;
  padding: 12px;
  border: 1px solid #f0dbe5;
  border-radius: 15px;
  background: rgba(255, 255, 255, 0.92);
  box-shadow: 0 5px 14px rgba(176, 104, 143, 0.06);
}
.character-cultivation-material-card--complete {
  border-color: #d7e9df;
  background: rgba(249, 253, 250, 0.94);
}
.character-cultivation-material-main {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 10px;
}
.character-cultivation-material-icon-wrap {
  display: grid;
  width: 48px;
  height: 48px;
  flex: 0 0 48px;
  place-items: center;
  overflow: hidden;
  border: 1px solid #f1dce7;
  border-radius: 12px;
  background: #fff8fb;
}
.character-cultivation-material-icon-wrap img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: contain;
}
.character-cultivation-material-icon-placeholder {
  display: block;
  width: 24px;
  height: 24px;
  border: 1px dashed #e6b8cc;
  border-radius: 7px;
  opacity: 0.7;
}
.character-cultivation-material-copy {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 5px;
}
.character-cultivation-material-copy strong {
  display: -webkit-box;
  overflow: hidden;
  color: #674759;
  font-size: 13px;
  font-weight: 800;
  line-height: 1.4;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}
.character-cultivation-material-copy span {
  color: #947583;
  font-size: 10px;
  font-variant-numeric: tabular-nums;
}
.character-cultivation-progress {
  margin-top: 11px;
}
.character-cultivation-progress-track {
  display: block;
  width: 100%;
  height: 5px;
  overflow: hidden;
  border-radius: 999px;
  background: #f7eaf0;
}
.character-cultivation-progress-value {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: #e5a5c1;
  transition: width 0.25s ease;
}
.character-cultivation-material-card--complete .character-cultivation-progress-value {
  background: #91b6a6;
}
.character-cultivation-amounts {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 6px;
  margin-top: 12px;
}
.character-cultivation-amounts > div {
  display: flex;
  min-width: 0;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
  padding: 6px 7px;
  border-radius: 8px;
  background: #fff8fb;
}
.character-cultivation-amounts span {
  color: #9a8490;
  font-size: 10px;
  line-height: 1.2;
}
.character-cultivation-amounts strong {
  overflow: hidden;
  max-width: 100%;
  color: #6d5765;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  line-height: 1.2;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.character-cultivation-amounts .character-cultivation-missing {
  background: #fff0f6;
}
.character-cultivation-amounts .character-cultivation-missing strong {
  color: #d65c93;
}
.character-cultivation-amounts .character-cultivation-missing--zero {
  background: #f2f8f4;
}
.character-cultivation-amounts .character-cultivation-missing--zero strong {
  color: #83a796;
}
.character-cultivation-loading {
  display: flex;
  min-height: 180px;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: #9b5c82;
}
.character-cultivation-empty {
  grid-column: 1 / -1;
  padding: 34px 16px;
  color: #a08493;
  text-align: center;
}
/* 768px 以下优先保留可读性，摘要保持两列，材料卡片改为单列。 */
@media (max-width: 768px) {
  .character-cultivation-summary {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 7px;
    margin-bottom: 14px;
  }
  .character-cultivation-summary > div {
    min-height: 59px;
    padding: 9px 11px;
  }
  .character-cultivation-summary strong {
    font-size: 16px;
  }
  .character-cultivation-heading {
    align-items: flex-start;
    gap: 9px;
  }
  .character-cultivation-hint {
    max-width: 132px;
  }
  .character-cultivation-card-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: 8px;
  }
  .character-cultivation-material-card {
    padding: 10px;
  }
  .character-cultivation-material-icon-wrap {
    width: 42px;
    height: 42px;
    flex-basis: 42px;
  }
  .character-cultivation-material-copy strong {
    font-size: 12px;
  }
  .character-cultivation-amounts {
    gap: 4px;
    margin-top: 9px;
  }
  .character-cultivation-amounts > div {
    padding: 5px 4px;
  }
  .character-cultivation-amounts strong {
    font-size: 12px;
  }
}
/* 角色详情弹框：模拟导出图片的粉色玻璃面板。 */
.character-detail-modal :deep(.ant-modal-content) {
  overflow: hidden;
  padding: 0;
  border: 1px solid rgba(255, 198, 224, 0.72);
  border-radius: 24px;
  background: linear-gradient(145deg, #fff8fc 0%, #fff0f7 54%, #f7f1ff 100%);
  box-shadow: 0 28px 72px rgba(155, 92, 130, 0.24);
}
.character-detail-modal :deep(.ant-modal-header) {
  margin: 0;
  padding: 18px 22px 10px;
  border-bottom: none;
  background: transparent;
}
.character-detail-title {
  color: #3f274c;
  font-size: 16px;
  font-weight: 800;
}
.character-detail-modal :deep(.ant-modal-body) {
  max-height: calc(100vh - 112px);
  overflow-y: auto;
  padding: 0 22px 22px;
}
.character-detail-modal :deep(.ant-modal-close) {
  top: 14px;
  right: 16px;
  color: #9b5c82;
}
.character-detail-modal :deep(.ant-modal-close:hover) {
  background: rgba(255, 239, 247, 0.9);
}
.character-panel-preview {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.character-panel-hero-card {
  position: relative;
  display: grid;
  grid-template-columns: 156px minmax(0, 1fr) 210px;
  gap: 24px;
  align-items: center;
  overflow: hidden;
  padding: 24px;
  border: 1px solid rgba(255, 205, 228, 0.82);
  border-radius: 22px;
  background:
    linear-gradient(90deg, rgba(255, 133, 192, 0.16), transparent 32%),
    rgba(255, 255, 255, 0.88);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.92);
}
.character-panel-hero-card::before {
  position: absolute;
  inset: 18px auto 18px 0;
  width: 5px;
  border-radius: 0 999px 999px 0;
  background: linear-gradient(180deg, #ff85c0, #b37feb);
  content: "";
}
.character-detail-avatar {
  width: 156px;
  height: 156px;
  overflow: hidden;
  border: 1px solid rgba(255, 210, 232, 0.9);
  border-radius: 26px;
  background: linear-gradient(
    145deg,
    rgba(255, 212, 230, 0.78),
    rgba(255, 255, 255, 0.96)
  );
  box-shadow: 0 16px 28px rgba(220, 135, 184, 0.16);
}
.character-detail-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.character-detail-avatar-fallback {
  display: flex;
  width: 100%;
  height: 100%;
  align-items: center;
  justify-content: center;
  color: #b24c89;
  font-size: 54px;
  font-weight: 900;
}
.character-detail-main {
  min-width: 0;
}
.character-detail-kicker {
  display: inline-flex;
  margin-bottom: 8px;
  color: #9b5c82;
  font-size: 13px;
  font-weight: 800;
}
.character-detail-main h2 {
  margin: 0;
  overflow-wrap: anywhere;
  color: #382340;
  font-size: 40px;
  font-weight: 900;
  line-height: 1.08;
}
.character-detail-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 10px;
}
.character-detail-meta span {
  display: inline-flex;
  align-items: center;
  min-height: 28px;
  padding: 4px 10px;
  border: 1px solid rgba(255, 205, 228, 0.8);
  border-radius: 999px;
  background: rgba(255, 246, 250, 0.9);
  color: #7f4266;
  font-size: 13px;
  font-weight: 800;
}
.character-detail-chip-grid {
  display: grid;
  grid-template-columns: minmax(220px, 1fr) 92px 112px;
  gap: 10px;
  margin-top: 18px;
}
.character-detail-chip {
  min-width: 0;
  padding: 10px 12px;
  border: 1px solid rgba(255, 205, 228, 0.7);
  border-radius: 16px;
  background: rgba(255, 246, 250, 0.78);
}
.character-detail-chip span {
  display: block;
  color: #9b8aa5;
  font-size: 12px;
  font-weight: 700;
}
.character-detail-chip strong {
  display: block;
  overflow: hidden;
  margin-top: 4px;
  color: #3f274c;
  font-size: 16px;
  font-weight: 900;
  line-height: 1.35;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.character-detail-talents {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 14px;
}
.character-detail-talent {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-height: 30px;
  padding: 5px 10px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.74);
  color: #8d7b97;
  font-size: 12px;
  font-weight: 700;
}
.character-detail-talent strong {
  color: #3f274c;
  font-size: 13px;
}
.character-detail-score-card {
  display: flex;
  min-height: 150px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 18px 16px;
  border: 1px solid rgba(255, 188, 220, 0.82);
  border-radius: 24px;
  background: linear-gradient(
    160deg,
    rgba(255, 239, 247, 0.96),
    rgba(255, 255, 255, 0.84)
  );
}
.character-detail-score-card span {
  color: #9b5c82;
  font-size: 14px;
  font-weight: 800;
}
.character-detail-score-card strong {
  margin-top: 8px;
  color: #ff4fa5;
  font-size: 44px;
  font-weight: 900;
  line-height: 1;
}
.character-detail-score-card em {
  margin-top: 8px;
  color: #8b5b78;
  font-size: 15px;
  font-style: normal;
  font-weight: 900;
}
.character-detail-score-card--muted strong {
  color: #b6adbf;
}
.character-detail-export {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  width: 100%;
  min-height: 36px;
  margin-top: 16px;
  padding: 0 12px;
  border: 1px solid rgba(255, 133, 192, 0.7);
  border-radius: 999px;
  background: #fff7fb;
  color: #eb2f96;
  font-size: 13px;
  font-weight: 800;
  cursor: pointer;
  transition:
    border-color 0.18s ease,
    box-shadow 0.18s ease,
    transform 0.18s ease;
}
.character-detail-export:hover,
.character-detail-export:focus-visible {
  border-color: rgba(255, 79, 165, 0.74);
  box-shadow: 0 10px 20px rgba(220, 135, 184, 0.18);
  outline: none;
  transform: translateY(-1px);
}
.character-detail-export:disabled {
  cursor: not-allowed;
  opacity: 0.55;
  transform: none;
}
.character-artifact-section {
  padding: 2px 2px 0;
}
.character-artifact-section-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  margin: 0 0 14px;
}
.character-artifact-section-head h3 {
  margin: 0;
  color: #3f274c;
  font-size: 22px;
  font-weight: 900;
}
.character-artifact-section-head p {
  margin: 5px 0 0;
  color: #8d7b97;
  font-size: 13px;
  font-weight: 700;
}
.character-artifact-section-head > span {
  flex: none;
  color: #9b5c82;
  font-size: 14px;
  font-weight: 900;
}
.character-artifact-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}
.character-artifact-card {
  position: relative;
  overflow: hidden;
  min-width: 0;
  padding: 18px;
  border: 1px solid rgba(255, 214, 231, 0.82);
  border-radius: 20px;
  background: rgba(255, 255, 255, 0.88);
  box-shadow: 0 10px 22px rgba(220, 135, 184, 0.08);
}
.character-artifact-logo-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  align-self: center;
  justify-self: center;
  padding: 0;
  border: none;
  background: transparent;
  box-shadow: none;
}
.character-artifact-logo-card img {
  width: 112px;
  height: 112px;
  object-fit: contain;
  filter: drop-shadow(0 12px 20px rgba(220, 135, 184, 0.22));
}
.character-artifact-logo-card strong {
  color: #9b5c82;
  font-size: 18px;
  font-weight: 900;
}
.character-artifact-card::before {
  position: absolute;
  top: 18px;
  bottom: 18px;
  left: 0;
  width: 4px;
  border-radius: 0 999px 999px 0;
  background: linear-gradient(180deg, #ff85c0, #b37feb);
  content: "";
}
.character-artifact-card-head {
  display: flex;
  justify-content: space-between;
  gap: 14px;
}
/* 圣遗物名称很长时允许左侧内容收缩，避免把右侧分数挤出卡片。 */
.character-artifact-card-head > div:first-child {
  min-width: 0;
}
.character-artifact-pos {
  display: inline-flex;
  margin-bottom: 6px;
  color: #9b5c82;
  font-size: 13px;
  font-weight: 900;
}
.character-artifact-card h4 {
  margin: 0;
  overflow: hidden;
  color: #382340;
  font-size: 17px;
  font-weight: 900;
  line-height: 1.35;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.character-artifact-card p {
  margin: 4px 0 0;
  overflow: hidden;
  color: #8d7b97;
  font-size: 12px;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.character-artifact-score {
  flex: none;
  min-width: 54px;
  text-align: right;
}
.character-artifact-score strong {
  display: block;
  color: #ff4fa5;
  font-size: 26px;
  font-weight: 900;
  font-variant-numeric: tabular-nums;
  line-height: 1;
  white-space: nowrap;
}
.character-artifact-score span {
  display: block;
  margin-top: 4px;
  color: #9b5c82;
  font-size: 12px;
  font-weight: 900;
}
.character-artifact-score--muted strong {
  color: #b6adbf;
}
.character-artifact-main {
  margin-top: 16px;
  padding: 11px 12px;
  border-radius: 14px;
  background: rgba(255, 239, 247, 0.84);
}
.character-artifact-main span {
  display: block;
  color: #9b8aa5;
  font-size: 12px;
  font-weight: 700;
}
.character-artifact-main strong {
  display: block;
  overflow: hidden;
  margin-top: 3px;
  color: #4a3556;
  font-size: 14px;
  font-weight: 900;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.character-artifact-substats {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
  margin-top: 12px;
}
.character-artifact-substats span {
  display: flex;
  min-width: 0;
  justify-content: space-between;
  gap: 8px;
  padding: 7px 10px;
  border: 1px solid rgba(255, 228, 239, 0.88);
  border-radius: 12px;
  background: rgba(255, 250, 253, 0.82);
  color: #755f81;
  font-size: 12px;
}
.character-artifact-substats em {
  overflow: hidden;
  font-style: normal;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.character-artifact-substats strong {
  flex: none;
  color: #3f274c;
  font-weight: 900;
}
.character-artifact-substats-empty {
  margin-top: 12px;
  color: #b6adbf;
  font-size: 13px;
  font-weight: 700;
}
@media (max-width: 1024px) {
  .character-panel-hero-card {
    grid-template-columns: 132px minmax(0, 1fr);
  }
  .character-detail-avatar {
    width: 132px;
    height: 132px;
  }
  .character-detail-score-card {
    grid-column: 1 / -1;
    min-height: 118px;
  }
  .character-detail-score-card strong {
    font-size: 36px;
  }
  .character-artifact-grid {
    grid-template-columns: 1fr;
  }
}
@media (max-width: 768px) {
  /* 移动端把两个操作按钮竖向排列，避免角色名称和操作互相挤压。 */
  .mys-tool {
    padding: 8px 8px 24px;
  }
  .character-panel-card {
    border-radius: 14px;
  }
  .character-panel-card :deep(.ant-card-head) {
    padding: 0 10px;
    min-height: 44px;
  }
  .character-panel-card :deep(.ant-card-body) {
    padding: 10px;
  }
  .panel-title-main {
    font-size: 16px;
    line-height: 1.2;
  }
  .panel-title-sub {
    display: none;
  }
  .character-panel-actions {
    width: 100%;
    display: grid !important;
    grid-template-columns: repeat(2, minmax(0, 1fr)) !important;
    align-items: stretch !important;
    gap: 8px !important;
  }
  .character-panel-actions :deep(.ant-btn) {
    flex: none;
    min-width: 0;
    width: 100%;
    margin: 0;
    box-sizing: border-box;
    white-space: nowrap;
    height: 30px;
    padding: 0 8px;
    font-size: 12px;
  }
  .account-summary-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 6px;
    margin-bottom: 8px;
  }
  .summary-tile {
    min-width: 0;
    padding: 8px 10px;
    border-radius: 10px;
  }
  .summary-label {
    font-size: 10px;
    line-height: 1.1;
  }
  .summary-value {
    font-size: 13px;
    line-height: 1.2;
    word-break: break-word;
  }
  .tier-stats-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 6px;
    margin-bottom: 8px;
  }
  .tier-stat-card {
    min-height: 48px;
    padding: 7px 9px;
    border-radius: 10px;
    gap: 3px;
    box-shadow: 0 8px 16px rgba(220, 135, 184, 0.07);
  }
  .tier-stat-label {
    font-size: 10px;
    line-height: 1.1;
  }
  .tier-stat-value {
    font-size: 17px;
    line-height: 1.1;
  }
  .character-panel-title,
  .character-panel-actions {
    flex-direction: column;
    align-items: flex-start;
  }
  .avatar-table-shell {
    border-radius: 12px;
    margin-right: -2px;
    margin-left: -2px;
    padding: 5px;
    overflow-x: visible;
  }
  .avatar-face {
    width: 64px;
    height: 64px;
    border-radius: 18px;
  }
  .avatar-roster-table {
    min-width: 0;
    width: 100%;
  }
  .avatar-roster-head,
  .avatar-roster-row {
    grid-template-columns: minmax(0, 1fr) 86px 112px;
    column-gap: 8px;
  }
  .avatar-roster-head span:nth-child(2),
  .avatar-roster-head span:nth-child(3),
  .avatar-roster-head span:nth-child(4),
  .avatar-roster-row > .avatar-roster-cell:nth-child(2),
  .avatar-roster-row > .avatar-roster-cell:nth-child(3),
  .avatar-roster-row > .avatar-roster-cell:nth-child(4) {
    display: none;
  }
  .avatar-roster-head {
    min-height: 34px;
    padding: 0 10px;
    border-radius: 10px;
    font-size: 11px;
  }
  .avatar-roster-row {
    min-height: 74px;
    margin-top: 6px;
    padding: 7px 10px;
    border-radius: 12px;
  }
  .avatar-roster-row::before {
    top: 10px;
    bottom: 10px;
    width: 3px;
  }
  .avatar-roster-face {
    width: 38px;
    height: 38px;
    border-radius: 10px;
  }
  .avatar-roster-role {
    gap: 8px;
    min-width: 0;
  }
  .avatar-roster-main strong,
  .avatar-roster-weapon strong {
    font-size: 12px;
    line-height: 1.25;
  }
  .avatar-roster-main span,
  .avatar-roster-weapon span,
  .avatar-roster-score span {
    font-size: 10px;
  }
  .avatar-roster-score {
    align-items: flex-end;
    text-align: right;
  }
  .avatar-roster-actions {
    align-items: stretch;
    flex-direction: column;
    gap: 4px;
    justify-content: flex-end;
  }
  .avatar-roster-actions :deep(.ant-btn) {
    height: 28px;
    width: 100%;
    padding: 0 8px;
    font-size: 11px;
  }
  .avatar-roster-score strong {
    font-size: 17px;
  }
  .character-loading,
  .character-empty {
    min-height: 220px;
    padding: 20px;
  }
  .character-detail-modal :deep(.ant-modal-content) {
    border-radius: 12px;
    background: linear-gradient(160deg, #fff8fc 0%, #fff0f7 58%, #f7f1ff 100%);
  }
  .character-detail-modal :deep(.ant-modal-header) {
    min-height: 0;
    padding: 6px 34px 2px 10px;
  }
  .character-detail-title {
    font-size: 12px;
    line-height: 1.2;
  }
  .character-detail-modal :deep(.ant-modal-body) {
    max-height: none;
    overflow: visible;
    padding: 0 6px 6px;
  }
  .character-detail-modal :deep(.ant-modal-close) {
    top: 2px;
    right: 4px;
  }
  .character-detail-modal :deep(.ant-modal-close-x) {
    width: 28px;
    height: 28px;
    font-size: 12px;
  }
  .character-panel-preview {
    gap: 6px;
  }
  .character-panel-hero-card {
    grid-template-columns: minmax(96px, 34%) minmax(0, 1fr);
    gap: 6px;
    align-items: stretch;
    min-height: 208px;
    padding: 8px;
    border-radius: 12px;
    background:
      linear-gradient(130deg, rgba(111, 66, 193, 0.18), transparent 46%),
      rgba(255, 255, 255, 0.88);
  }
  .character-panel-hero-card::before {
    inset: 8px auto 8px 0;
    width: 3px;
  }
  .character-detail-avatar {
    grid-row: 1 / span 2;
    width: 100%;
    height: 100%;
    min-height: 184px;
    border-radius: 10px;
  }
  .character-detail-avatar-fallback {
    font-size: 28px;
  }
  .character-detail-main {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 72px;
    gap: 5px;
    align-content: start;
  }
  .character-detail-kicker {
    grid-column: 1 / -1;
    margin-bottom: 0;
    font-size: 10px;
    line-height: 1.1;
  }
  .character-detail-main h2 {
    min-width: 0;
    font-size: clamp(18px, 6.2vw, 24px);
    line-height: 1;
  }
  .character-detail-meta {
    grid-column: 1 / -1;
    gap: 3px;
    margin-top: 0;
  }
  .character-detail-meta span {
    min-height: 18px;
    padding: 1px 5px;
    font-size: 10px;
    line-height: 1.1;
  }
  .character-detail-chip-grid {
    grid-column: 1 / -1;
    grid-template-columns: minmax(0, 1fr) 48px 58px;
    gap: 4px;
    margin-top: 0;
  }
  .character-detail-chip {
    min-height: 34px;
    padding: 4px 6px;
    border-radius: 8px;
  }
  .character-detail-chip span {
    font-size: 9px;
    line-height: 1;
  }
  .character-detail-chip strong {
    margin-top: 2px;
    font-size: 11px;
    line-height: 1.15;
  }
  .character-detail-talents {
    grid-column: 1 / -1;
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 4px;
    margin-top: 0;
  }
  .character-detail-talent {
    min-height: 24px;
    justify-content: space-between;
    gap: 3px;
    padding: 3px 5px;
    border-radius: 8px;
    font-size: 9px;
    line-height: 1.1;
  }
  .character-detail-talent strong {
    font-size: 10px;
  }
  .character-detail-score-card {
    grid-column: 2;
    grid-row: 1;
    align-self: start;
    min-height: 0;
    padding: 5px 4px;
    border-radius: 10px;
  }
  .character-detail-score-card span {
    font-size: 9px;
    line-height: 1;
  }
  .character-detail-score-card strong {
    margin-top: 2px;
    font-size: 21px;
    line-height: 1;
  }
  .character-detail-score-card em {
    margin-top: 2px;
    font-size: 10px;
    line-height: 1;
  }
  .character-detail-export {
    display: none;
  }
  .character-artifact-section-head {
    display: none;
  }
  .character-artifact-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 5px;
  }
  .character-artifact-card {
    min-height: 118px;
    padding: 6px;
    border-radius: 10px;
  }
  .character-artifact-logo-card {
    gap: 4px;
    min-height: 0;
    border: 0;
    border-radius: 0;
    padding: 0;
    background: transparent;
    box-shadow: none;
  }
  .character-artifact-logo-card img {
    width: 82px;
    height: 82px;
  }
  .character-artifact-logo-card strong {
    font-size: 12px;
    line-height: 1;
  }
  .character-artifact-card::before {
    top: 7px;
    bottom: 7px;
    width: 2px;
  }
  .character-artifact-card-head {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 48px;
    align-items: flex-start;
    gap: 4px;
  }
  .character-artifact-pos {
    margin-bottom: 2px;
    font-size: 9px;
    line-height: 1;
  }
  .character-artifact-card h4 {
    font-size: 11px;
    line-height: 1.15;
    white-space: nowrap;
  }
  .character-artifact-card p {
    margin-top: 1px;
    font-size: 9px;
    line-height: 1.1;
    white-space: nowrap;
  }
  .character-artifact-score {
    justify-self: end;
    min-width: 48px;
  }
  .character-artifact-score strong {
    font-size: 16px;
  }
  .character-artifact-score span {
    margin-top: 1px;
    font-size: 9px;
  }
  .character-artifact-main {
    margin-top: 5px;
    padding: 4px 5px;
    border-radius: 8px;
  }
  .character-artifact-main span {
    display: none;
  }
  .character-artifact-main strong {
    margin-top: 0;
    font-size: 10px;
    line-height: 1.1;
    white-space: nowrap;
  }
  .character-artifact-substats {
    grid-template-columns: 1fr;
    gap: 2px;
    margin-top: 4px;
  }
  .character-artifact-substats span {
    gap: 4px;
    min-height: 15px;
    padding: 1px 5px;
    border-radius: 7px;
    font-size: 9px;
    line-height: 1.25;
  }
  .character-artifact-substats em {
    max-width: 58%;
  }
  .character-artifact-substats-empty {
    margin-top: 4px;
    font-size: 10px;
  }
}
@media (max-width: 768px) and (max-height: 700px) {
  .character-detail-modal :deep(.ant-modal-header) {
    padding-top: 4px;
  }
  .character-panel-preview {
    gap: 4px;
  }
  .character-panel-hero-card {
    min-height: 184px;
    padding: 6px;
  }
  .character-detail-avatar {
    min-height: 164px;
  }
  .character-detail-main h2 {
    font-size: clamp(16px, 5.4vw, 21px);
  }
  .character-detail-meta span {
    min-height: 16px;
    padding: 1px 4px;
    font-size: 9px;
  }
  .character-detail-chip {
    min-height: 30px;
    padding: 3px 5px;
  }
  .character-detail-talent {
    min-height: 21px;
    padding: 2px 5px;
  }
  .character-detail-score-card strong {
    font-size: 19px;
  }
  .character-detail-export {
    min-height: 20px;
    margin-top: 3px;
  }
  .character-artifact-card {
    min-height: 104px;
    padding: 5px;
  }
  .character-artifact-logo-card {
    min-height: 0;
    padding: 0;
  }
  .character-artifact-logo-card img {
    width: 72px;
    height: 72px;
  }
  .character-artifact-main {
    margin-top: 3px;
    padding: 3px 5px;
  }
  .character-artifact-substats {
    gap: 1px;
    margin-top: 3px;
  }
  .character-artifact-substats span {
    min-height: 13px;
    padding: 1px 4px;
    font-size: 8px;
  }
}
/* 角色搜索栏：延续项目粉色玻璃卡片风格。 */
.character-filter-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  margin: 0 0 22px;
  padding: 14px 16px;
  border-radius: 18px;
  border: 1px solid rgba(255, 214, 231, 0.78);
  background: rgba(255, 250, 253, 0.72);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.72);
}

.character-search-input {
  max-width: 420px;
  flex: 1 1 260px;
}

.character-search-input :deep(.ant-input),
.character-search-input :deep(.ant-input-group-addon),
.character-search-input :deep(.ant-btn) {
  border-color: #ffd6e7;
}

.character-search-input :deep(.ant-input) {
  border-radius: 18px 0 0 18px;
}

.character-search-input :deep(.ant-input:focus) {
  border-color: #ffadd2;
  box-shadow: 0 0 0 2px rgba(255, 173, 210, 0.2);
}

.character-search-input :deep(.ant-btn) {
  border-radius: 0 18px 18px 0;
  color: #eb2f96;
}

.character-filter-count {
  flex: none;
  color: #9b8aa5;
  font-size: 13px;
  font-weight: 600;
}

@media (max-width: 768px) {
  .character-filter-bar {
    flex-direction: row;
    align-items: center;
    gap: 8px;
    margin-bottom: 8px;
    padding: 6px 8px;
    border-radius: 12px;
  }

  .character-search-input {
    max-width: none;
    width: auto;
    min-width: 0;
  }

  .character-search-input :deep(.ant-input),
  .character-search-input :deep(.ant-btn) {
    height: 30px;
    font-size: 12px;
  }

  .character-search-input :deep(.ant-input) {
    border-radius: 10px 0 0 10px;
  }

  .character-search-input :deep(.ant-btn) {
    width: 34px;
    border-radius: 0 10px 10px 0;
  }

  .character-filter-count {
    width: auto;
    min-width: 58px;
    font-size: 11px;
    line-height: 1.15;
    white-space: normal;
  }
}

@media (max-width: 768px) {
  .mys-workspace-header {
    align-items: stretch;
    gap: 10px;
    margin-bottom: 10px;
    padding: 10px;
    border-radius: 12px;
  }

  .mys-workspace-brand {
    display: none;
  }

  .mys-workspace-controls {
    width: 100%;
    gap: 8px;
  }

  .mys-workspace-tabs {
    width: 100%;
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .mys-workspace-tabs button {
    min-width: 0;
    min-height: 34px;
    gap: 4px;
    padding: 4px 6px;
    font-size: 10px;
    line-height: 1.2;
  }

  .mys-workspace-tabs :deep(.anticon) {
    flex: none;
    font-size: 13px;
  }


}

/* 针对动作节点和实时JSON模块的滚动条优化 */
:deep(.json-strategy-action-list),
:deep(.json-strategy-preview pre) {
  max-height: 65vh;
  overflow-y: auto;
  scrollbar-gutter: stable;
}

/* 移动端适配 */
@media (max-width: 768px) {
  :deep(.json-strategy-action-list),
  :deep(.json-strategy-preview pre) {
    max-height: calc(100vh - env(safe-area-inset-top) - env(safe-area-inset-bottom) - 180px);
  }
}

/* 自定义滚动条样式 */
:deep(.json-strategy-action-list::-webkit-scrollbar),
:deep(.json-strategy-preview pre::-webkit-scrollbar) {
  width: 6px;
  height: 6px;
}

:deep(.json-strategy-action-list::-webkit-scrollbar-track),
:deep(.json-strategy-preview pre::-webkit-scrollbar-track) {
  background: rgba(255, 173, 210, 0.05);
  border-radius: 3px;
}

:deep(.json-strategy-action-list::-webkit-scrollbar-thumb),
:deep(.json-strategy-preview pre::-webkit-scrollbar-thumb) {
  background: rgba(255, 173, 210, 0.3);
  border-radius: 3px;
}

:deep(.json-strategy-action-list::-webkit-scrollbar-thumb:hover),
:deep(.json-strategy-preview pre::-webkit-scrollbar-thumb:hover) {
  background: rgba(255, 173, 210, 0.6);
}
</style>

<style>
/* 批量材料弹窗使用独立外壳，确保宽度和滚动区域在传送到根节点后仍然生效。 */
.ready-upgrade-modal-wrap .ant-modal {
  top: 8px;
  max-width: calc(100vw - 16px);
  max-height: calc(100dvh - 16px);
  margin: 0 auto;
  padding-bottom: 0;
}

.ready-upgrade-modal-wrap .ant-modal-content {
  display: flex;
  max-height: calc(100dvh - 16px);
  flex-direction: column;
  overflow: hidden;
  padding: 0;
  border: 1px solid rgba(255, 208, 229, 0.9);
  border-radius: 20px;
  background: linear-gradient(160deg, #fffafd 0%, #fff5fa 100%);
  box-shadow: 0 24px 64px rgba(122, 69, 112, 0.2);
}

.ready-upgrade-modal-wrap .ant-modal-header {
  margin: 0;
  padding: 18px 48px 12px 24px;
  border-bottom: 0;
  background: transparent;
}

.ready-upgrade-modal-wrap .ant-modal-title {
  color: #3f274c;
  font-size: 17px;
  font-weight: 900;
}

.ready-upgrade-modal-wrap .ant-modal-body {
  min-height: 0;
  overflow-y: auto;
  padding: 6px 24px 24px;
}

@media (max-width: 768px) {
  .ready-upgrade-modal-wrap .ant-modal {
    top: 8px;
    width: calc(100vw - 16px) !important;
    max-width: calc(100vw - 16px);
    max-height: calc(100dvh - 16px);
  }

  .ready-upgrade-modal-wrap .ant-modal-header {
    padding: 14px 42px 8px 14px;
  }

  .ready-upgrade-modal-wrap .ant-modal-body {
    padding: 4px 12px 14px;
  }
}

/* 弹窗传送到页面根节点，用独立包裹类设置外壳，确保样式生效且不影响其他弹窗。 */
/* 弹窗传送到页面根节点，独立设置紧凑外壳与可滚动内容区。 */
.character-cultivation-modal-wrap .ant-modal {
  top: 8px;
  max-width: calc(100vw - 16px);
  max-height: calc(100dvh - 16px);
  margin: 0 auto;
  padding-bottom: 0;
}
.character-cultivation-modal-wrap .ant-modal-content {
  display: flex;
  max-height: calc(100dvh - 16px);
  flex-direction: column;
  overflow: hidden;
  padding: 0;
  border: 1px solid rgba(255, 208, 229, 0.9);
  border-radius: 20px;
  background: linear-gradient(160deg, #fffafd 0%, #fff5fa 100%);
  box-shadow: 0 24px 64px rgba(122, 69, 112, 0.2);
}
.character-cultivation-modal-wrap .ant-modal-header {
  margin: 0;
  padding: 18px 48px 12px 24px;
  border-bottom: 0;
  background: transparent;
}
.character-cultivation-modal-wrap .ant-modal-title {
  color: #3f274c;
  font-size: 17px;
  font-weight: 900;
  letter-spacing: 0.02em;
}
.character-cultivation-modal-wrap .ant-modal-close {
  top: 14px;
  right: 16px;
  color: #9b5c82;
}
.character-cultivation-modal-wrap .ant-modal-close:hover {
  background: rgba(255, 239, 247, 0.9);
  color: #d63384;
}
.character-cultivation-modal-wrap .ant-modal-body {
  min-height: 0;
  overflow-y: auto;
  padding: 6px 24px 24px;
}
@media (max-width: 768px) {
  .character-cultivation-modal-wrap .ant-modal {
    top: 8px;
    width: calc(100vw - 16px) !important;
    max-width: calc(100vw - 16px);
    max-height: calc(100dvh - 16px);
  }
  .character-cultivation-modal-wrap .ant-modal-header {
    padding: 14px 42px 8px 14px;
  }
  .character-cultivation-modal-wrap .ant-modal-body {
    min-height: 0;
    padding: 4px 12px 14px;
  }
  .character-cultivation-modal-wrap .ant-modal-title {
    font-size: 15px;
  }
}

/* 角色详情弹窗的基础外壳与主页面保持一致的浅色系。 */
.character-detail-modal-wrap .ant-modal {
  max-width: calc(100vw - 20px);
  margin: 0 auto;
  padding-bottom: 0;
}

.character-detail-modal-wrap .ant-modal-content {
  overflow: hidden;
  padding: 0 !important;
  border: 1px solid rgba(255, 198, 224, 0.72);
  border-radius: 16px;
  background: #fff8fc !important;
  box-shadow: 0 28px 72px rgba(155, 92, 130, 0.24);
}

.character-detail-modal-wrap .ant-modal-header {
  min-height: 0;
  margin: 0 !important;
  padding: 8px 42px 2px 16px !important;
  border-bottom: 0;
  background: transparent !important;
}

.character-detail-modal-wrap .ant-modal-body {
  max-height: calc(100vh - 32px);
  overflow: hidden;
  padding: 0 !important;
  background: transparent !important;
}

.character-detail-modal-wrap .ant-modal-close {
  top: 8px;
  right: 10px;
  color: #9b5c82;
}

.character-detail-modal-wrap.character-detail-modal-wrap--desktop .ant-modal {
  top: 24px;
  max-width: calc(100vw - 64px);
  padding-bottom: 0;
}

.character-detail-modal-wrap.character-detail-modal-wrap--desktop
  .ant-modal-content {
  overflow: hidden;
  padding: 0 !important;
  border: 1px solid rgba(255, 198, 224, 0.72);
  border-radius: 16px;
  background: linear-gradient(145deg, #fff8fc 0%, #fff0f7 54%, #f7f1ff 100%) !important;
  box-shadow: 0 28px 72px rgba(155, 92, 130, 0.24);
}

.character-detail-modal-wrap.character-detail-modal-wrap--desktop
  .ant-modal-header {
  min-height: 0;
  margin: 0 !important;
  padding: 8px 42px 2px 16px !important;
  border-bottom: 0;
  background: transparent !important;
}

.character-detail-modal-wrap.character-detail-modal-wrap--desktop
  .ant-modal-body {
  height: min(800px, calc(100dvh - 98px));
  max-height: calc(100vh - 82px);
  overflow: hidden;
  display: flex;
  flex-direction: column;
  padding: 0 14px 12px !important;
  background: transparent !important;
}

.character-detail-modal-wrap.character-detail-modal-wrap--desktop
  .character-detail-title {
  color: #3f274c;
  font-size: 15px;
  font-weight: 900;
}

.character-detail-modal-wrap.character-detail-modal-wrap--desktop
  .ant-modal-close {
  top: 8px;
  right: 10px;
  color: #9b5c82;
}

/* 手机继续让海报和底栏直接参与弹窗排版，桌面改为左侧目录与右侧详情。 */
.desktop-profile-layout,
.desktop-profile-content {
  display: contents;
}

.character-detail-modal-wrap--desktop .desktop-profile-layout {
  display: grid;
  width: 100%;
  min-height: 0;
  flex: 1;
  grid-template-columns: 208px minmax(0, 1fr);
  gap: 12px;
}

.character-detail-modal-wrap--desktop .desktop-profile-content {
  display: flex;
  min-width: 0;
  min-height: 0;
  flex-direction: column;
}

/* 目录自身滚动，搜索框和角色总数始终留在可见区域。 */
.desktop-profile-roster {
  display: flex;
  min-width: 0;
  min-height: 0;
  flex-direction: column;
  padding: 11px 9px 9px;
  border: 1px solid rgba(255, 205, 228, 0.85);
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.86);
  box-shadow: inset 0 1px 0 #fff, 0 5px 18px rgba(171, 102, 141, 0.08);
}

.desktop-profile-roster-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 2px 3px 0;
}

.desktop-profile-roster-head span,
.desktop-profile-roster-head strong {
  display: block;
}

.desktop-profile-roster-head span {
  color: #aa7898;
  font-size: 10px;
  font-weight: 800;
}

.desktop-profile-roster-head strong {
  color: #3f274c;
  font-size: 15px;
  font-weight: 950;
}

.desktop-profile-roster-head em {
  display: grid;
  min-width: 28px;
  height: 28px;
  place-items: center;
  padding: 0 4px;
  border: 1px solid rgba(255, 205, 228, 0.88);
  border-radius: 9px;
  background: #fff0f7;
  color: #b24c89;
  font-size: 11px;
  font-style: normal;
  font-weight: 900;
}

.desktop-profile-roster-search {
  width: 100%;
  height: 34px;
  flex: none;
  margin: 10px 0 8px;
  padding: 0 10px;
  border: 1px solid rgba(255, 205, 228, 0.9);
  border-radius: 9px;
  outline: none;
  background: #fffafd;
  color: #3f274c;
  font-size: 12px;
}

.desktop-profile-roster-search:focus {
  border-color: #e774ad;
  box-shadow: 0 0 0 2px rgba(231, 116, 173, 0.16);
}

.desktop-profile-roster-search::placeholder {
  color: #b9a2b3;
}

.desktop-profile-roster-list {
  min-height: 0;
  flex: 1;
  overflow-x: hidden;
  overflow-y: auto;
  scrollbar-gutter: stable;
}

.desktop-profile-roster-list::-webkit-scrollbar {
  width: 5px;
}

.desktop-profile-roster-list::-webkit-scrollbar-thumb {
  border-radius: 999px;
  background: rgba(255, 133, 192, 0.42);
}

/* 当前角色用粉色边框和左侧高亮线定位，头像、名称和总分保持清晰。 */
.desktop-profile-roster-item {
  display: grid;
  width: 100%;
  min-height: 64px;
  grid-template-columns: 42px minmax(0, 1fr);
  align-items: center;
  gap: 7px;
  margin-bottom: 6px;
  padding: 5px 6px;
  border: 1px solid rgba(255, 217, 233, 0.9);
  border-radius: 10px;
  background: rgba(255, 250, 253, 0.9);
  color: #3f274c;
  text-align: left;
  cursor: pointer;
}

.desktop-profile-roster-item:hover {
  border-color: rgba(234, 117, 173, 0.75);
  background: #fff1f8;
}

.desktop-profile-roster-item:focus-visible {
  outline: 2px solid #b85b8d;
  outline-offset: 1px;
}

.desktop-profile-roster-item--active {
  border-color: #e881b7;
  background: linear-gradient(90deg, #ffe6f2, #fff8fc);
  box-shadow: inset 3px 0 #e05b9c;
}

.desktop-profile-roster-face {
  position: relative;
  display: grid;
  width: 42px;
  height: 42px;
  place-items: center;
  overflow: hidden;
  border: 1px solid rgba(255, 205, 228, 0.88);
  border-radius: 10px;
  background: linear-gradient(145deg, #ffe9f4, #f0eaff);
  color: #b24c89;
  font-size: 19px;
  font-weight: 900;
}

.desktop-profile-roster-face img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: center 20%;
}

.desktop-profile-roster-info {
  display: block;
  min-width: 0;
}

.desktop-profile-roster-info strong,
.desktop-profile-roster-info small,
.desktop-profile-roster-info em {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.desktop-profile-roster-info strong {
  font-size: 13px;
  font-weight: 900;
}

.desktop-profile-roster-info small {
  color: #9b8aa5;
  font-size: 10px;
}

.desktop-profile-roster-info em {
  color: #e04d97;
  font-size: 11px;
  font-style: normal;
  font-weight: 900;
}

.desktop-profile-roster-empty {
  padding: 20px 6px;
  color: #9b8aa5;
  font-size: 12px;
  text-align: center;
}

/* 桌面、平板和手机共用底栏按钮外观，只有小屏海报另行调整定位。 */
.character-detail-modal-wrap .desktop-profile-navigation {
  position: relative;
  z-index: 2;
  display: flex;
  flex: none;
  height: 50px;
  align-items: center;
  justify-content: space-between;
  padding: 2px 9px;
  border-top: 1px solid rgba(199, 169, 125, 0.48);
  border-radius: 0 0 12px 12px;
  background: linear-gradient(90deg, rgba(255, 248, 244, 0.94), rgba(255, 251, 246, 0.98), rgba(255, 248, 244, 0.94));
}

.character-detail-modal-wrap .desktop-profile-nav-button {
  display: grid;
  width: 86px;
  height: 44px;
  place-items: center;
  padding: 0;
  border: 1px solid #c8ad7e;
  border-radius: 8px;
  background: linear-gradient(180deg, #fffefa, #f7ead9);
  box-shadow: inset 0 0 0 2px rgba(255, 255, 255, 0.8), 0 2px 5px rgba(113, 71, 58, 0.12);
  color: #967044;
  cursor: pointer;
  transition: background 0.18s ease, box-shadow 0.18s ease, transform 0.18s ease;
}

.character-detail-modal-wrap .desktop-profile-nav-button:not(:disabled):active {
  transform: translateY(1px);
}

.character-detail-modal-wrap .desktop-profile-nav-button:not(:disabled):hover {
  background: linear-gradient(180deg, #fffdf8, #f5dfc3);
  box-shadow: inset 0 0 0 2px rgba(255, 255, 255, 0.86), 0 3px 9px rgba(113, 71, 58, 0.2);
}

.character-detail-modal-wrap .desktop-profile-nav-button:focus-visible {
  outline: 2px solid #b85b8d;
  outline-offset: 2px;
}

.character-detail-modal-wrap .desktop-profile-nav-button:disabled {
  opacity: 0.52;
  box-shadow: none;
  cursor: default;
}

.character-detail-modal-wrap .desktop-profile-nav-icon {
  width: 57px;
  height: 28px;
}

.character-detail-modal-wrap .desktop-profile-nav-icon--previous {
  transform: rotate(180deg);
}

.character-detail-modal-wrap--desktop .desktop-profile-navigation {
  margin-top: 8px;
}

/* 桌面端保留原有布局层级，手机海报模式再启用可缩放外框。 */
.desktop-profile-stage {
  display: contents;
}

.desktop-profile-shell {
  display: grid;
  grid-template-rows: auto minmax(0, 1fr);
  gap: 10px;
  flex: 1;
  min-height: 0;
}

.desktop-profile-hero {
  display: grid;
  grid-template-columns: 88px minmax(0, 1fr) 168px;
  grid-template-rows: auto auto auto;
  gap: 0 14px;
  align-items: center;
  overflow: hidden;
  padding: 10px 14px;
  border: 1px solid rgba(255, 205, 228, 0.82);
  border-radius: 14px;
  background:
    linear-gradient(90deg, rgba(255, 133, 192, 0.16), transparent 34%),
    rgba(255, 255, 255, 0.9);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.92);
}

.desktop-profile-avatar {
  position: relative;
  grid-column: 1;
  grid-row: 1 / span 3;
  width: 88px;
  height: 88px;
  overflow: hidden;
  border: 1px solid rgba(255, 210, 232, 0.9);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.78);
  box-shadow: 0 10px 20px rgba(220, 135, 184, 0.16);
}

.desktop-profile-avatar img {
  position: absolute;
  inset: 0;
  z-index: 1;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.desktop-profile-avatar-fallback {
  display: flex;
  width: 100%;
  height: 100%;
  align-items: center;
  justify-content: center;
  color: #b24c89;
  font-size: 32px;
  font-weight: 900;
}

.desktop-profile-main {
  grid-column: 2;
  grid-row: 1;
  min-width: 0;
  align-self: end;
}

.desktop-profile-kicker {
  color: #9b5c82;
  font-size: 11px;
  font-weight: 900;
}

.desktop-profile-main h2 {
  margin: 2px 0 0;
  overflow-wrap: anywhere;
  color: #382340;
  font-size: 25px;
  font-weight: 950;
  line-height: 1.08;
}

.desktop-profile-meta,
.desktop-profile-talents {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 7px;
}

/* 桌面端身份与技能分行排在姓名下方，手机端两行均可铺满卡片。 */
.desktop-profile-meta {
  grid-column: 2;
  grid-row: 2;
}

.desktop-profile-meta span,
.desktop-profile-talents span {
  display: inline-flex;
  min-height: 20px;
  align-items: center;
  gap: 5px;
  padding: 2px 8px;
  border: 1px solid rgba(255, 205, 228, 0.8);
  border-radius: 999px;
  background: rgba(255, 246, 250, 0.9);
  color: #7f4266;
  font-size: 11px;
  font-weight: 800;
}

.desktop-profile-talents strong {
  color: #3f274c;
}

/* 技能等级在桌面端位于身份信息下方，手机端可直接换成整行。 */
.desktop-profile-talents {
  grid-column: 2;
  grid-row: 3;
  align-self: start;
}

.desktop-profile-score {
  display: flex;
  grid-column: 3;
  grid-row: 1 / span 3;
  min-height: 84px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  border: 1px solid rgba(255, 188, 220, 0.82);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.78);
}

.desktop-profile-score span {
  color: #9b5c82;
  font-size: 12px;
  font-weight: 900;
}

.desktop-profile-score strong {
  margin-top: 3px;
  color: #ff4fa5;
  font-size: 30px;
  font-weight: 950;
  line-height: 1;
}

.desktop-profile-score em {
  margin-top: 3px;
  color: #8b5b78;
  font-size: 13px;
  font-style: normal;
  font-weight: 900;
}

.desktop-profile-score--muted strong {
  color: #b6adbf;
}

.desktop-profile-body {
  display: grid;
  grid-template-columns: 310px minmax(0, 1fr);
  gap: 10px;
  min-height: 0;
  overflow-y: auto;
  padding-right: 4px;
  scrollbar-gutter: stable;
}

.desktop-profile-body::-webkit-scrollbar {
  width: 6px;
}

.desktop-profile-body::-webkit-scrollbar-thumb {
  border-radius: 999px;
  background: rgba(255, 133, 192, 0.42);
}

.desktop-profile-stats,
.desktop-profile-equips {
  min-width: 0;
  padding: 10px 12px;
  border: 1px solid rgba(255, 214, 231, 0.82);
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.88);
  align-self: start;
}

.desktop-profile-section-title {
  color: #3f274c;
  font-size: 14px;
  font-weight: 950;
  line-height: 1.2;
}

.desktop-profile-section-title--gap {
  margin-top: 10px;
}

.desktop-profile-stat-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
  margin-top: 8px;
}

.desktop-profile-stat {
  position: relative;
  min-width: 0;
  padding: 5px 8px;
  border: 1px solid rgba(255, 228, 239, 0.88);
  border-radius: 9px;
  background: rgba(255, 250, 253, 0.86);
}

.desktop-profile-stat span,
.desktop-profile-stat small {
  display: block;
  overflow: hidden;
  color: #9b8aa5;
  font-size: 10px;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 属性权重显示为轻量角标，不占用数值与基础加成的阅读空间。 */
.desktop-profile-stat span {
  padding-right: 28px;
}

.desktop-profile-weight {
  position: absolute;
  top: 5px;
  right: 8px;
  color: #d63384;
  font-size: 10px;
  font-style: normal;
  font-weight: 900;
}

.desktop-profile-stat strong {
  display: block;
  overflow: hidden;
  margin-top: 1px;
  color: #3f274c;
  font-size: 13px;
  font-weight: 950;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.desktop-profile-attr-summary {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 6px;
  margin-top: 8px;
}

.desktop-profile-attr-summary span,
.desktop-profile-substats span {
  display: flex;
  min-width: 0;
  justify-content: space-between;
  gap: 5px;
  padding: 3px 6px;
  border: 1px solid rgba(255, 228, 239, 0.88);
  border-radius: 8px;
  background: rgba(255, 250, 253, 0.82);
  color: #755f81;
  font-size: 10.5px;
}

.desktop-profile-attr-summary em,
.desktop-profile-substats em {
  overflow: hidden;
  font-style: normal;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.desktop-profile-attr-summary strong,
.desktop-profile-substats strong {
  flex: none;
  color: #3f274c;
  font-weight: 950;
}

.desktop-profile-section-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 8px;
}

.desktop-profile-section-head p {
  margin: 2px 0 0;
  color: #8d7b97;
  font-size: 11px;
  font-weight: 700;
}

.desktop-profile-section-head > strong {
  color: #9b5c82;
  font-size: 13px;
  font-weight: 950;
}

.desktop-profile-artifact-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(244px, 1fr));
  gap: 8px;
}

.desktop-profile-equip-card {
  min-width: 0;
  overflow: hidden;
  padding: 8px 9px;
  border: 1px solid rgba(255, 214, 231, 0.82);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.86);
}

.desktop-profile-weapon {
  background:
    linear-gradient(135deg, rgba(255, 133, 192, 0.14), transparent 56%),
    rgba(255, 255, 255, 0.9);
}

.desktop-profile-equip-card.rarity-5 {
  border-color: rgba(255, 186, 90, 0.78);
  background:
    linear-gradient(160deg, rgba(255, 196, 84, 0.13), transparent 58%),
    rgba(255, 253, 248, 0.92);
}

.desktop-profile-equip-card.rarity-4 {
  border-color: rgba(196, 152, 255, 0.72);
  background:
    linear-gradient(160deg, rgba(186, 152, 255, 0.14), transparent 58%),
    rgba(252, 250, 255, 0.92);
}

.desktop-profile-equip-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.desktop-profile-equip-head span {
  overflow: hidden;
  color: #9b5c82;
  font-size: 12px;
  font-weight: 950;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.desktop-profile-equip-head strong {
  flex: none;
  color: #ff4fa5;
  font-size: 14px;
  font-weight: 950;
}

.desktop-profile-piece-score {
  display: inline-flex;
  flex: none;
  align-items: baseline;
  gap: 4px;
  padding: 1px 7px;
  border-radius: 999px;
  background: rgba(255, 240, 247, 0.9);
}

.desktop-profile-piece-score em {
  font-size: 10px;
  font-style: normal;
  font-weight: 950;
}

.desktop-profile-piece-score strong {
  font-size: 11px;
  font-weight: 950;
}

.desktop-profile-piece-score.rank-none {
  color: #b6adbf;
  background: rgba(244, 242, 246, 0.9);
}

.desktop-profile-piece-score.rank-d,
.desktop-profile-piece-score.rank-c {
  color: #8d7b97;
  background: rgba(243, 240, 246, 0.9);
}

.desktop-profile-piece-score.rank-b {
  color: #3d7bd9;
  background: rgba(233, 242, 255, 0.95);
}

.desktop-profile-piece-score.rank-a {
  color: #9258e0;
  background: rgba(243, 235, 255, 0.95);
}

.desktop-profile-piece-score.rank-s,
.desktop-profile-piece-score.rank-ss {
  color: #d98b1f;
  background: rgba(255, 244, 224, 0.95);
}

.desktop-profile-piece-score.rank-sss,
.desktop-profile-piece-score.rank-ace {
  color: #ff4fa5;
  background: rgba(255, 236, 245, 0.95);
}

.desktop-profile-piece-score.rank-max {
  color: #ffffff;
  background: linear-gradient(120deg, #ff5c9e, #ff9a4d);
}

.desktop-profile-piece-score strong {
  color: inherit;
}

.desktop-profile-equip-body {
  display: flex;
  gap: 8px;
  align-items: stretch;
  margin-top: 6px;
}

.desktop-profile-equip-icon {
  position: relative;
  flex: none;
  width: 46px;
  height: 46px;
  overflow: hidden;
  border: 1.5px solid rgba(255, 205, 228, 0.9);
  border-radius: 10px;
  background:
    radial-gradient(circle at 30% 22%, rgba(255, 255, 255, 0.85), transparent 62%),
    linear-gradient(150deg, #ffeef6, #f3ecff);
}

.desktop-profile-equip-icon.rarity-5 {
  border-color: #ffb45a;
  background:
    radial-gradient(circle at 30% 22%, rgba(255, 255, 255, 0.85), transparent 62%),
    linear-gradient(150deg, #ffedc7, #ffd98f);
}

.desktop-profile-equip-icon.rarity-4 {
  border-color: #b98fff;
  background:
    radial-gradient(circle at 30% 22%, rgba(255, 255, 255, 0.85), transparent 62%),
    linear-gradient(150deg, #e9daff, #cbb2ff);
}

.desktop-profile-equip-icon img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.desktop-profile-equip-icon-fallback {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  color: rgba(63, 39, 76, 0.5);
  font-size: 18px;
  font-weight: 950;
}

.desktop-profile-equip-level {
  position: absolute;
  right: 0;
  bottom: 0;
  padding: 1px 5px;
  border-radius: 8px 0 6px 0;
  background: rgba(56, 35, 64, 0.78);
  color: #fff;
  font-size: 9px;
  font-weight: 950;
  line-height: 1.3;
}

.desktop-profile-equip-info {
  display: flex;
  flex: 1;
  min-width: 0;
  flex-direction: column;
  justify-content: center;
  gap: 2px;
}

.desktop-profile-equip-card h4 {
  margin: 0;
  overflow: hidden;
  color: #382340;
  font-size: 13px;
  font-weight: 950;
  line-height: 1.25;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.desktop-profile-set-name {
  margin: 0;
  overflow: hidden;
  color: #9b8aa5;
  font-size: 10px;
  font-weight: 800;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.desktop-profile-main-prop {
  display: flex;
  align-items: center;
  gap: 5px;
  margin: 1px 0 0;
  min-width: 0;
  padding: 1px 6px;
  border-radius: 7px;
  background: rgba(255, 233, 243, 0.75);
  color: #a04a7d;
  font-size: 10.5px;
  font-weight: 800;
}

.desktop-profile-main-prop em {
  flex: none;
  overflow: hidden;
  font-style: normal;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.desktop-profile-main-prop strong {
  flex: none;
  margin-left: auto;
  color: #ff4fa5;
  font-weight: 950;
}

/* 桌面端武器属性和被动区域使用紧凑网格，避免挤压五件圣遗物卡片。 */
.desktop-profile-weapon-stats {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 4px;
  margin-top: 6px;
}

.desktop-profile-weapon-stats span {
  display: flex;
  min-width: 0;
  justify-content: space-between;
  gap: 5px;
  padding: 3px 6px;
  border-radius: 7px;
  background: rgba(255, 240, 247, 0.82);
  color: #755f81;
  font-size: 10px;
  font-weight: 800;
}

.desktop-profile-weapon-stats em {
  overflow: hidden;
  font-style: normal;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.desktop-profile-weapon-stats strong {
  flex: none;
  color: #a04a7d;
  font-weight: 950;
}

.desktop-profile-weapon-passive {
  margin-top: 6px;
  color: #8d7b97;
  font-size: 10px;
  line-height: 1.35;
}

.desktop-profile-weapon-passive strong {
  display: block;
  overflow: hidden;
  color: #9b5c82;
  font-size: 10px;
  font-weight: 950;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.desktop-profile-weapon-passive p {
  display: -webkit-box;
  overflow: hidden;
  margin: 2px 0 0;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.desktop-profile-weapon-passive span {
  color: #b6adbf;
  font-weight: 700;
}

.desktop-profile-substats {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 4px;
  margin-top: 6px;
}

.desktop-profile-empty {
  justify-content: center !important;
  color: #b6adbf !important;
  font-weight: 800;
}

.desktop-profile-empty-card {
  display: flex;
  align-items: center;
  justify-content: center;
  color: #b6adbf;
  font-size: 13px;
  font-weight: 900;
}

/* 伤害计算沿用角色详情的浅色卡片与可横向阅读的数字列。 */
.desktop-profile-damage {
  grid-column: 1 / -1;
  min-width: 0;
  padding: 12px;
  border: 1px solid rgba(255, 214, 231, 0.82);
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.88);
}

.desktop-profile-damage-table {
  overflow-x: auto;
  border: 1px solid rgba(255, 228, 239, 0.88);
  border-radius: 10px;
}

.desktop-profile-damage-row {
  display: grid;
  grid-template-columns: 34px minmax(120px, 1fr) 106px 106px;
  gap: 8px;
  min-width: 380px;
  align-items: center;
  padding: 7px 10px;
  color: #755f81;
  font-size: 12px;
}

.desktop-profile-damage-row:nth-child(odd) {
  background: rgba(255, 245, 250, 0.82);
}

.desktop-profile-damage-head {
  color: #9b5c82;
  font-weight: 900;
}

.desktop-profile-damage-row strong {
  color: #3f274c;
  font-weight: 900;
  text-align: right;
}

.desktop-profile-damage-row strong small {
  display: none;
}

.desktop-profile-damage-source {
  margin: 8px 0 0;
  color: #9b8aa5;
  font-size: 11px;
  text-align: right;
}

@media (max-width: 1024px) and (min-width: 769px) {
  .desktop-profile-hero {
    grid-template-columns: 76px minmax(0, 1fr) 150px;
    gap: 10px;
    padding: 8px 12px;
  }

  .desktop-profile-avatar {
    width: 76px;
    height: 76px;
  }

  .desktop-profile-main h2 {
    font-size: 22px;
  }

  .desktop-profile-body {
    grid-template-columns: 290px minmax(0, 1fr);
  }
}

/* 窄桌面缩小角色目录，让属性和圣遗物优先并排显示。 */
@media (max-width: 1100px) and (min-width: 769px) {
  .character-detail-modal-wrap--desktop .desktop-profile-layout {
    grid-template-columns: 160px minmax(0, 1fr);
    gap: 9px;
  }

  .character-detail-modal-wrap--desktop .desktop-profile-body {
    grid-template-columns: 250px minmax(0, 1fr);
  }

  .character-detail-modal-wrap--desktop .desktop-profile-artifact-grid {
    grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
  }
}

/* 更窄的窗口才将属性和装备纵向排列，保证每张卡片有足够宽度。 */
@media (max-width: 900px) and (min-width: 769px) {
  .character-detail-modal-wrap--desktop .desktop-profile-body {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 768px) {
  /* 小屏幕将策略说明卡改为纵向布局，避免说明文字和动画标签挤压。 */
  .strategy-preview-intro {
    align-items: flex-start;
    flex-direction: column;
  }
  .strategy-preview-intro-badge {
    width: 100%;
    text-align: left;
  }
}

/* 手机详情按角色、属性、总分、装备与伤害的顺序组成一张连续面板。 */
@media (max-width: 768px) {
  .character-detail-modal-wrap--mobile .ant-modal {
    top: 0;
    width: calc(100vw - 12px) !important;
    max-width: calc(100vw - 12px);
    margin: 6px auto;
    padding-bottom: 0;
  }

  .character-detail-modal-wrap--mobile .ant-modal-content {
    overflow: hidden;
    border: 1px solid rgba(255, 198, 224, 0.8);
    border-radius: 18px !important;
    background: linear-gradient(160deg, #fff8fc, #fff0f7 65%, #f7f1ff) !important;
    box-shadow: 0 20px 48px rgba(110, 57, 99, 0.24);
  }

  .character-detail-modal-wrap--mobile .ant-modal-header {
    display: flex;
    min-height: 40px;
    height: auto !important;
    align-items: center;
    padding: 7px 48px 6px 12px !important;
    border-bottom: 1px solid rgba(255, 205, 228, 0.68);
    background: rgba(255, 255, 255, 0.76) !important;
  }

  .character-detail-modal-wrap--mobile .character-detail-title {
    color: #3f274c;
    font-size: 14px;
    font-weight: 900;
    line-height: 1.35;
  }

  .character-detail-modal-wrap--mobile .ant-modal-close {
    top: 2px;
    right: 4px;
    width: 40px;
    height: 40px;
    border-radius: 10px;
    color: #9b5c82;
  }

  .character-detail-modal-wrap--mobile .ant-modal-close:hover {
    background: #fff0f6;
    color: #d63384;
  }

  .character-detail-modal-wrap--mobile .ant-modal-body {
    max-height: calc(100vh - 54px) !important;
    max-height: calc(100dvh - 54px - env(safe-area-inset-bottom)) !important;
    overflow-x: hidden;
    overflow-y: auto !important;
    padding: 8px 8px calc(10px + env(safe-area-inset-bottom)) !important;
    background: transparent !important;
    overscroll-behavior: contain;
    -webkit-overflow-scrolling: touch;
  }

  /* 顶部用立绘和身份技能组成一体式角色区，下方顺序衔接属性与评分。 */
  .character-detail-modal-wrap--mobile .desktop-profile-shell {
    display: grid;
    grid-template-rows: auto auto;
    gap: 6px;
    min-height: 0;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-hero {
    grid-template-columns: 92px minmax(0, 1fr);
    grid-template-rows: auto auto auto;
    gap: 4px 8px;
    align-items: center;
    padding: 8px;
    border-radius: 12px;
    background:
      radial-gradient(circle at 14% 12%, rgba(255, 163, 207, 0.2), transparent 54%),
      rgba(255, 255, 255, 0.9);
  }

  .character-detail-modal-wrap--mobile .desktop-profile-avatar {
    grid-column: 1;
    grid-row: 1 / span 3;
    width: 92px;
    height: 104px;
    border: 0;
    border-radius: 10px;
    background: transparent;
    box-shadow: none;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-avatar img {
    object-fit: contain;
    object-position: center bottom;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-main {
    grid-column: 2;
    grid-row: 1;
    align-self: end;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-kicker {
    display: none;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-main h2 {
    margin-top: 0;
    font-size: 20px;
    line-height: 1.12;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-meta {
    grid-column: 2;
    grid-row: 2;
    gap: 3px;
    margin-top: 0;
  }

  /* 三项技能沿立绘右侧排列，与参考图保持相同的视觉关系。 */
  .character-detail-modal-wrap--mobile .desktop-profile-talents {
    grid-column: 2;
    grid-row: 3;
    display: flex;
    flex-wrap: nowrap;
    gap: 4px;
    margin-top: 0;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-meta span,
  .character-detail-modal-wrap--mobile .desktop-profile-talents span {
    min-height: 18px;
    padding: 1px 5px;
    font-size: 10.5px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-talents span {
    flex: 1;
    justify-content: center;
    white-space: nowrap;
  }

  /* 评分横条独立于角色区，左侧总分、右侧词条贡献在一处比较。 */
  .character-detail-modal-wrap--mobile .mobile-profile-score-panel {
    display: grid;
    grid-template-columns: 92px minmax(0, 1fr);
    gap: 6px;
    min-width: 0;
    padding: 7px;
    border: 1px solid rgba(255, 205, 228, 0.82);
    border-radius: 11px;
    background: rgba(255, 255, 255, 0.88);
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-main {
    display: flex;
    flex-direction: column;
    justify-content: center;
    align-items: center;
    gap: 2px;
    padding: 5px 2px;
    border-radius: 8px;
    background: linear-gradient(110deg, #fff1f7, #fff9fc);
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-main span {
    color: #9b5c82;
    font-size: 10px;
    font-weight: 900;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-main strong {
    color: #c62673;
    font-size: 23px;
    font-weight: 950;
    line-height: 1;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-main em {
    color: #a04a7d;
    font-size: 12px;
    font-style: normal;
    font-weight: 950;
    line-height: 1;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-summary {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 3px;
    align-content: center;
    min-width: 0;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-summary span {
    display: flex;
    min-width: 0;
    justify-content: space-between;
    gap: 2px;
    padding: 2px 3px;
    border-radius: 5px;
    background: rgba(255, 246, 250, 0.9);
    font-size: 10px;
    line-height: 1.2;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-summary em {
    overflow: hidden;
    color: #755f81;
    font-style: normal;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-summary strong {
    flex: none;
    color: #9b3c73;
    font-weight: 900;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-panel > p {
    grid-column: 1 / -1;
    margin: 0;
    color: #755f81;
    font-size: 10px;
  }

  /* 详情正文保持自然顺序，滚动仅发生在弹窗内容区。 */
  .character-detail-modal-wrap--mobile .desktop-profile-body {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 8px;
    min-height: 0;
    overflow: visible;
    padding: 0;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-stats,
  .character-detail-modal-wrap--mobile .desktop-profile-equips,
  .character-detail-modal-wrap--mobile .desktop-profile-damage {
    padding: 8px;
    border-radius: 12px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-section-title {
    font-size: 13px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equips .desktop-profile-section-head {
    margin-bottom: 5px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equips .desktop-profile-section-head p {
    display: none;
  }

  /* 属性沿用参考图的紧凑行表，固定权重与数值列以便逐行比较。 */
  .character-detail-modal-wrap--mobile .desktop-profile-stat-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: 0;
    margin-top: 5px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-stat {
    display: grid;
    grid-template-columns: minmax(62px, 1fr) 25px 64px minmax(78px, auto);
    gap: 3px;
    min-height: 26px;
    align-items: center;
    padding: 3px 5px;
    border: 0;
    border-bottom: 1px solid rgba(255, 228, 239, 0.88);
    border-radius: 0;
    background: transparent;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-stat:nth-child(even) {
    background: rgba(255, 246, 250, 0.78);
  }

  .character-detail-modal-wrap--mobile .desktop-profile-stat span {
    grid-column: 1;
    grid-row: 1;
    padding-right: 0;
    color: #755f81;
    font-size: 11px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-weight {
    position: static;
    grid-column: 2;
    grid-row: 1;
    font-size: 10px;
    text-align: center;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-stat strong {
    grid-column: 3;
    grid-row: 1;
    margin-top: 0;
    padding-right: 4px;
    font-size: 12.5px;
    text-align: right;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-stat small {
    grid-column: 4;
    grid-row: 1;
    padding-left: 4px;
    border-left: 1px solid rgba(255, 205, 228, 0.85);
    color: #9b5c82;
    font-size: 10px;
    text-align: right;
  }

  /* 词条汇总已集中展示在总分横条，这里只保留桌面端版本。 */
  .character-detail-modal-wrap--mobile .desktop-profile-section-title--gap,
  .character-detail-modal-wrap--mobile .desktop-profile-attr-summary {
    display: none;
  }

  /* 武器与五件圣遗物保持参考图顺序，手机以两列卡片保证文字可读。 */
  .character-detail-modal-wrap--mobile .desktop-profile-artifact-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 5px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-card {
    display: flex;
    min-height: 108px;
    flex-direction: column;
    padding: 6px;
    border-radius: 9px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-head {
    gap: 3px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-head > span:first-child {
    font-size: 10.5px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-piece-score {
    gap: 2px;
    padding: 0 3px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-piece-score em {
    font-size: 9.5px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-piece-score strong {
    font-size: 12px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-piece-score.rank-sss,
  .character-detail-modal-wrap--mobile .desktop-profile-piece-score.rank-ace {
    color: #c62673;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-body {
    align-items: center;
    gap: 5px;
    margin-top: 4px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-icon {
    width: 32px;
    height: 32px;
    border-radius: 7px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-card h4 {
    font-size: 11.5px;
  }

  /* 顶栏已有部位名，卡片正文用套装名替代重复且截断的圣遗物长名称。 */
  .character-detail-modal-wrap--mobile .desktop-profile-equip-card:not(.desktop-profile-weapon) h4,
  .character-detail-modal-wrap--mobile .desktop-profile-weapon .desktop-profile-set-name {
    display: none;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-card:not(.desktop-profile-weapon) .desktop-profile-set-name {
    color: #382340;
    font-size: 11.5px;
    font-weight: 950;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-main-prop {
    gap: 2px;
    padding: 0 3px;
    font-size: 10.5px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-main-prop em {
    min-width: 0;
    flex: 1;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-substats {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 2px;
    margin-top: auto;
    padding-top: 4px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-substats span {
    min-height: 17px;
    gap: 0;
    padding: 1px;
    font-size: 10.5px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-weapon-stats {
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
    margin-top: 4px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-weapon-stats span {
    padding: 1px 3px;
    font-size: 10.5px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-weapon-passive {
    margin-top: auto;
    padding-top: 3px;
  }

  /* 武器长被动留在桌面视图，手机首屏只保留被动名称和数值。 */
  .character-detail-modal-wrap--mobile .desktop-profile-weapon-passive p {
    display: none;
  }

  /* 长说明置于六件装备之后，用户可继续向下查看而无需切换页面。 */
  .character-detail-modal-wrap--mobile .desktop-profile-mobile-notes {
    margin-top: 6px;
    padding: 6px 8px;
    border-radius: 8px;
    background: rgba(255, 244, 250, 0.9);
    color: #755f81;
    font-size: 11px;
    line-height: 1.4;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-mobile-notes p {
    margin: 3px 0 0;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-mobile-notes strong {
    color: #9b5c82;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row {
    min-width: 340px;
    grid-template-columns: 22px minmax(98px, 1fr) 82px 82px;
    gap: 6px;
    padding: 7px 8px;
    font-size: 11px;
  }
}

/* 极窄屏仍保留完整角色信息和两列装备卡，压缩的是间距。 */
@media (max-width: 360px) {
  .character-detail-modal-wrap--mobile .desktop-profile-hero {
    grid-template-columns: 74px minmax(0, 1fr);
    gap: 3px 5px;
    padding: 7px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-avatar {
    width: 74px;
    height: 92px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-main h2 {
    font-size: 18px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-meta span,
  .character-detail-modal-wrap--mobile .desktop-profile-talents span {
    min-height: 17px;
    padding: 1px 4px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-stat {
    grid-template-columns: minmax(50px, 1fr) 22px 58px minmax(68px, auto);
    gap: 2px;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-panel {
    grid-template-columns: 80px minmax(0, 1fr);
    gap: 4px;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-main strong {
    font-size: 20px;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-summary span {
    font-size: 9px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-card {
    min-height: 104px;
    padding: 5px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-icon {
    width: 30px;
    height: 30px;
  }
}

/* 常见手机宽度的伤害记录改为可直接阅读的卡片，避免表格横向滚动。 */
@media (max-width: 420px) {
  .character-detail-modal-wrap--mobile .desktop-profile-damage-table {
    display: grid;
    gap: 6px;
    overflow: visible;
    border: 0;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-head {
    display: none;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row:not(.desktop-profile-damage-head) {
    min-width: 0;
    grid-template-columns: 22px repeat(2, minmax(0, 1fr));
    grid-template-rows: auto auto;
    gap: 5px;
    padding: 8px;
    border: 1px solid rgba(255, 228, 239, 0.88);
    border-radius: 9px;
    background: rgba(255, 250, 253, 0.9);
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row > span:first-child {
    grid-column: 1;
    grid-row: 1 / span 2;
    color: #b24c89;
    font-weight: 900;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row > span:nth-child(2) {
    grid-column: 2 / -1;
    grid-row: 1;
    color: #3f274c;
    font-weight: 900;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row strong {
    min-width: 0;
    padding: 5px 6px;
    border-radius: 7px;
    background: #fff;
    font-size: 12px;
    text-align: left;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row strong:first-of-type {
    grid-column: 2;
    grid-row: 2;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row strong:last-of-type {
    grid-column: 3;
    grid-row: 2;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row strong small {
    display: block;
    margin-bottom: 2px;
    color: #755f81;
    font-size: 11px;
    font-weight: 700;
  }
}

/* 手机单屏海报采用三列装备与紧凑伤害表，再由脚本按实际高度等比缩放。 */
@media (max-width: 480px) {
  /* 禁用弹窗默认的行内伪元素居中，避免窄屏出现换行并把整张海报推到屏幕外。 */
  .character-detail-modal-wrap--mobile.ant-modal-centered {
    display: flex;
    align-items: center;
    justify-content: center;
    overflow: hidden;
  }

  .character-detail-modal-wrap--mobile.ant-modal-centered::before {
    display: none;
  }

  .character-detail-modal-wrap--mobile .ant-modal {
    top: 0;
    width: calc(100vw - 8px) !important;
    max-width: calc(100vw - 8px);
    margin: 4px auto;
  }

  .character-detail-modal-wrap--mobile .ant-modal-content {
    display: flex;
    height: calc(100dvh - 8px - env(safe-area-inset-bottom));
    flex-direction: column;
  }

  .character-detail-modal-wrap--mobile .ant-modal-header {
    display: none;
  }

  .character-detail-modal-wrap--mobile .ant-modal-close {
    z-index: 3;
    top: 4px;
    right: 4px;
    width: 32px;
    height: 32px;
    border: 1px solid rgba(255, 205, 228, 0.85);
    background: rgba(255, 255, 255, 0.9);
  }

  .character-detail-modal-wrap--mobile .ant-modal-body {
    position: relative;
    display: flex;
    min-height: 0;
    max-height: none !important;
    flex: 1;
    align-items: center;
    justify-content: center;
    overflow: hidden !important;
    /* 底部预留独立操作区，海报缩放时自动扣除这一段高度。 */
    padding: 4px 4px 58px !important;
  }

  /* 手机单屏把共用底栏固定在海报下方预留的区域。 */
  .character-detail-modal-wrap--mobile .desktop-profile-navigation {
    position: absolute;
    right: 5px;
    bottom: 4px;
    left: 5px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-stage {
    display: block;
    flex: none;
  }

  /* 海报固定逻辑宽度：立绘与属性并排，总分、装备和伤害依次铺满整行。 */
  .character-detail-modal-wrap--mobile .desktop-profile-shell {
    display: grid;
    width: 600px;
    grid-template-columns: 215px minmax(0, 1fr);
    grid-template-rows: auto auto auto auto;
    gap: 8px;
    min-height: 0;
    flex: none;
    transform-origin: top left;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-body {
    display: contents;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-hero {
    position: relative;
    display: block;
    grid-column: 1;
    grid-row: 1;
    height: 365px;
    padding: 8px;
    border-radius: 12px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-avatar {
    position: absolute;
    top: 8px;
    left: 8px;
    width: calc(100% - 16px);
    height: 240px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-avatar img {
    object-fit: cover;
    object-position: center 35%;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-main {
    position: absolute;
    top: 252px;
    right: 8px;
    left: 8px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-main h2 {
    font-size: 24px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-meta {
    position: absolute;
    top: 282px;
    right: 8px;
    left: 8px;
    display: flex;
    flex-wrap: wrap;
    gap: 3px;
    margin: 0;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-talents {
    position: absolute;
    right: 8px;
    bottom: 8px;
    left: 8px;
    gap: 4px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-meta span,
  .character-detail-modal-wrap--mobile .desktop-profile-talents span {
    min-height: 19px;
    padding: 1px 5px;
    font-size: 14px;
  }

  /* 九行属性在海报右侧对齐，分隔基础值与加成值以便快速核对。 */
  .character-detail-modal-wrap--mobile .desktop-profile-stats {
    grid-column: 2;
    grid-row: 1;
    align-self: stretch;
    padding: 10px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-section-title {
    font-size: 18px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-stat-grid {
    margin-top: 6px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-stat {
    grid-template-columns: minmax(70px, 1fr) 30px 82px 113px;
    gap: 4px;
    min-height: 37px;
    padding: 4px 3px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-stat span {
    font-size: 18px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-weight {
    font-size: 14px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-stat strong {
    font-size: 20px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-stat small {
    font-size: 14px;
  }

  /* 总分与词条贡献横向排列，视觉位置对应参考图的评分横条。 */
  .character-detail-modal-wrap--mobile .mobile-profile-score-panel {
    grid-column: 1 / -1;
    grid-row: 2;
    grid-template-columns: 135px minmax(0, 1fr);
    gap: 6px;
    padding: 8px;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-main strong {
    font-size: 32px;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-main span,
  .character-detail-modal-wrap--mobile .mobile-profile-score-main em {
    font-size: 15px;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-summary {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 4px;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-summary span {
    padding: 3px 4px;
    font-size: 16px;
  }

  .character-detail-modal-wrap--mobile .mobile-profile-score-panel > p {
    font-size: 12px;
  }

  /* 六件装备固定为三列两行；副词条逐行显示，避免卡片缩小时交叉挤压。 */
  .character-detail-modal-wrap--mobile .desktop-profile-equips {
    grid-column: 1 / -1;
    grid-row: 3;
    padding: 9px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-artifact-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 6px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-card {
    min-height: 212px;
    padding: 7px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-head > span:first-child,
  .character-detail-modal-wrap--mobile .desktop-profile-piece-score strong,
  .character-detail-modal-wrap--mobile .desktop-profile-piece-score em {
    font-size: 18px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-icon {
    width: 42px;
    height: 42px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-card:not(.desktop-profile-weapon) h4 {
    display: block;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-card:not(.desktop-profile-weapon) .desktop-profile-set-name {
    display: none;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-equip-card h4 {
    font-size: 18px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-main-prop,
  .character-detail-modal-wrap--mobile .desktop-profile-weapon-stats span {
    font-size: 17px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-substats {
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
    margin-top: 6px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-substats span {
    min-height: 21px;
    padding: 2px 5px;
    font-size: 17px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-mobile-notes {
    font-size: 15px;
  }

  /* 伤害记录恢复紧凑表格，行数变化仍由海报适配比例兜底。 */
  .character-detail-modal-wrap--mobile .desktop-profile-damage {
    grid-column: 1 / -1;
    grid-row: 4;
    padding: 9px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-table {
    display: block;
    overflow: hidden;
    border: 1px solid rgba(255, 228, 239, 0.88);
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-head {
    display: grid;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row,
  .character-detail-modal-wrap--mobile .desktop-profile-damage-row:not(.desktop-profile-damage-head) {
    display: grid;
    min-width: 0;
    grid-template-columns: 28px minmax(0, 1fr) 105px 105px;
    grid-template-rows: auto;
    gap: 6px;
    min-height: 29px;
    align-items: center;
    padding: 4px 7px;
    border: 0;
    border-radius: 0;
    font-size: 16px;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row > span:first-child {
    grid-column: 1;
    grid-row: 1;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row > span:nth-child(2) {
    grid-column: 2;
    grid-row: 1;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row strong {
    padding: 0;
    background: transparent;
    font-size: 17px;
    text-align: right;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row strong:first-of-type {
    grid-column: 3;
    grid-row: 1;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row strong:last-of-type {
    grid-column: 4;
    grid-row: 1;
  }

  .character-detail-modal-wrap--mobile .desktop-profile-damage-row strong small {
    display: none;
  }
}
</style>

<style>

/* 液态玻璃：面板使用深色玻璃与半透明白色边线。 */
html[data-theme="dark"] .mys-tool,
html[data-theme="dark"] .ready-upgrade-modal-wrap,
html[data-theme="dark"] .character-cultivation-modal-wrap,
html[data-theme="dark"] .character-detail-modal-wrap,
html[data-theme="dark"] .character-detail-modal {
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 15% 0%, rgba(10, 132, 255, 0.08), transparent 60%), var(--abgi-bg);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-solid: #1c1c1e;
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
  --abgi-warning: #ff9f0a;
  --abgi-danger: #ff6961;
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .mys-tool {
  background: var(--abgi-bg-gradient) !important;
  color: var(--abgi-text);
}
html[data-theme="dark"] .mys-workspace-brand > span,
html[data-theme="dark"] .mys-workspace-brand h1,
html[data-theme="dark"] .mys-workspace-tabs button:hover,
html[data-theme="dark"] .strategy-preview-intro h2,
html[data-theme="dark"] .strategy-preview-intro p,
html[data-theme="dark"] .strategy-preview-intro-badge strong,
html[data-theme="dark"] .mys-tool .hero-text h1,
html[data-theme="dark"] .mys-tool .hero-text p,
html[data-theme="dark"] .mys-tool .stat-value,
html[data-theme="dark"] .mys-tool .qr-info,
html[data-theme="dark"] .mys-tool .checkin-config-head,
html[data-theme="dark"] .mys-tool .panel-title-main,
html[data-theme="dark"] .mys-tool .panel-title-sub,
html[data-theme="dark"] .mys-tool .summary-value,
html[data-theme="dark"] .tier-stat-value,
html[data-theme="dark"] .avatar-face-fallback,
html[data-theme="dark"] .avatar-roster-cell,
html[data-theme="dark"] .avatar-roster-main strong,
html[data-theme="dark"] .avatar-roster-weapon strong,
html[data-theme="dark"] .avatar-roster-score strong,
html[data-theme="dark"] .avatar-roster-weapon span,
html[data-theme="dark"] .ready-upgrade-account > span,
html[data-theme="dark"] .ready-upgrade-role strong,
html[data-theme="dark"] .ready-upgrade-material-main strong,
html[data-theme="dark"] .ready-upgrade-material-amount strong,
html[data-theme="dark"] .ready-upgrade-material-amount--complete strong,
html[data-theme="dark"] .character-cultivation-summary span,
html[data-theme="dark"] .character-cultivation-summary strong,
html[data-theme="dark"] .character-cultivation-resin-summary strong,
html[data-theme="dark"] .character-cultivation-heading strong,
html[data-theme="dark"] .character-cultivation-heading > div > span,
html[data-theme="dark"] .character-cultivation-material-copy strong,
html[data-theme="dark"] .character-cultivation-amounts span,
html[data-theme="dark"] .character-cultivation-amounts strong,
html[data-theme="dark"] .character-cultivation-amounts .character-cultivation-missing--zero strong,
html[data-theme="dark"] .character-detail-title,
html[data-theme="dark"] .character-detail-modal .ant-modal-close,
html[data-theme="dark"] .character-detail-avatar-fallback,
html[data-theme="dark"] .character-detail-main h2,
html[data-theme="dark"] .character-detail-chip span,
html[data-theme="dark"] .character-detail-chip strong,
html[data-theme="dark"] .character-detail-talent strong,
html[data-theme="dark"] .character-detail-score-card span,
html[data-theme="dark"] .character-detail-score-card strong,
html[data-theme="dark"] .character-detail-score-card em,
html[data-theme="dark"] .character-artifact-section-head h3,
html[data-theme="dark"] .character-artifact-section-head > span,
html[data-theme="dark"] .character-artifact-logo-card strong,
html[data-theme="dark"] .character-artifact-pos,
html[data-theme="dark"] .character-artifact-card h4,
html[data-theme="dark"] .character-artifact-card p,
html[data-theme="dark"] .character-artifact-score strong,
html[data-theme="dark"] .character-artifact-score span,
html[data-theme="dark"] .character-artifact-main strong,
html[data-theme="dark"] .character-artifact-substats strong,
html[data-theme="dark"] .ready-upgrade-modal-wrap .ant-modal-title,
html[data-theme="dark"] .character-cultivation-modal-wrap .ant-modal-title,
html[data-theme="dark"] .character-cultivation-modal-wrap .ant-modal-close,
html[data-theme="dark"] .character-detail-modal-wrap .ant-modal-close,
html[data-theme="dark"] .character-detail-modal-wrap.character-detail-modal-wrap--desktop .character-detail-title,
html[data-theme="dark"] .character-detail-modal-wrap.character-detail-modal-wrap--desktop .ant-modal-close,
html[data-theme="dark"] .desktop-profile-roster-head span,
html[data-theme="dark"] .desktop-profile-roster-head strong,
html[data-theme="dark"] .desktop-profile-avatar-fallback,
html[data-theme="dark"] .desktop-profile-main h2,
html[data-theme="dark"] .desktop-profile-talents strong,
html[data-theme="dark"] .desktop-profile-score span,
html[data-theme="dark"] .desktop-profile-score strong,
html[data-theme="dark"] .desktop-profile-score em,
html[data-theme="dark"] .desktop-profile-section-title,
html[data-theme="dark"] .desktop-profile-stat span,
html[data-theme="dark"] .desktop-profile-weight,
html[data-theme="dark"] .desktop-profile-stat strong,
html[data-theme="dark"] .desktop-profile-attr-summary strong,
html[data-theme="dark"] .desktop-profile-substats strong,
html[data-theme="dark"] .desktop-profile-section-head > strong,
html[data-theme="dark"] .desktop-profile-equip-head span,
html[data-theme="dark"] .desktop-profile-equip-head strong,
html[data-theme="dark"] .desktop-profile-equip-icon-fallback,
html[data-theme="dark"] .desktop-profile-equip-card h4,
html[data-theme="dark"] .desktop-profile-set-name,
html[data-theme="dark"] .desktop-profile-main-prop strong,
html[data-theme="dark"] .desktop-profile-weapon-stats strong,
html[data-theme="dark"] .desktop-profile-weapon-passive,
html[data-theme="dark"] .desktop-profile-weapon-passive strong,
html[data-theme="dark"] .desktop-profile-weapon-passive span,
html[data-theme="dark"] .desktop-profile-damage-row,
html[data-theme="dark"] .desktop-profile-damage-head,
html[data-theme="dark"] .desktop-profile-damage-row strong,
html[data-theme="dark"] .desktop-profile-damage-source,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .character-detail-title,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .mobile-profile-score-main strong,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .mobile-profile-score-main em,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .mobile-profile-score-summary em,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .mobile-profile-score-summary strong,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .mobile-profile-score-panel > p,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-stat span,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-piece-score.rank-sss,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-piece-score.rank-ace,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-equip-card:not(.desktop-profile-weapon) .desktop-profile-set-name,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-damage-row > span:first-child,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-damage-row > span:nth-child(2) {
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .mys-workspace-tabs,
html[data-theme="dark"] .character-cultivation-material-icon-wrap,
html[data-theme="dark"] .character-detail-chip,
html[data-theme="dark"] .desktop-profile-equip-icon,
html[data-theme="dark"] .desktop-profile-equip-icon.rarity-5,
html[data-theme="dark"] .desktop-profile-equip-icon.rarity-4,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-damage-row:not(.desktop-profile-damage-head) {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .mys-workspace-tabs button {
  background: transparent !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .mys-workspace-tabs button:focus-visible,
html[data-theme="dark"] .desktop-profile-roster-item:focus-visible,
html[data-theme="dark"] .character-detail-modal-wrap .desktop-profile-nav-button:focus-visible {
  outline-color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .mys-workspace-tabs .mys-workspace-tab--active {
  background: var(--abgi-accent-soft) !important; color: var(--abgi-accent-text) !important; box-shadow: none !important; border-color: var(--abgi-accent) !important;
}
html[data-theme="dark"] .character-detail-modal .ant-modal-content,
html[data-theme="dark"] .ready-upgrade-modal-wrap .ant-modal-content,
html[data-theme="dark"] .character-cultivation-modal-wrap .ant-modal-content,
html[data-theme="dark"] .character-detail-modal-wrap .ant-modal-content,
html[data-theme="dark"] .character-detail-modal-wrap.character-detail-modal-wrap--desktop .ant-modal-content,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .ant-modal-content {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-solid) !important; box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] .strategy-preview-intro,
html[data-theme="dark"] .tier-stat-card,
html[data-theme="dark"] .ready-upgrade-card,
html[data-theme="dark"] .character-cultivation-material-card,
html[data-theme="dark"] .character-panel-hero-card,
html[data-theme="dark"] .character-artifact-card,
html[data-theme="dark"] .character-filter-bar,
html[data-theme="dark"] .desktop-profile-roster,
html[data-theme="dark"] .desktop-profile-hero {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface) !important; box-shadow: var(--abgi-shadow) !important; backdrop-filter: blur(20px) saturate(180%) !important;
}
html[data-theme="dark"] .strategy-preview-intro-kicker,
html[data-theme="dark"] .mys-tool .stat-label,
html[data-theme="dark"] .mys-tool .manual-credential-field label,
html[data-theme="dark"] .mys-tool .summary-label,
html[data-theme="dark"] .character-loading p,
html[data-theme="dark"] .tier-stat-label,
html[data-theme="dark"] .avatar-roster-main span,
html[data-theme="dark"] .avatar-roster-score--muted strong,
html[data-theme="dark"] .ready-upgrade-account label,
html[data-theme="dark"] .ready-upgrade-loading,
html[data-theme="dark"] .ready-upgrade-role span,
html[data-theme="dark"] .ready-upgrade-material-main span,
html[data-theme="dark"] .ready-upgrade-material-amount span,
html[data-theme="dark"] .character-cultivation-resin-note,
html[data-theme="dark"] .character-cultivation-hint,
html[data-theme="dark"] .character-cultivation-material-copy span,
html[data-theme="dark"] .character-cultivation-loading,
html[data-theme="dark"] .character-cultivation-empty,
html[data-theme="dark"] .character-detail-kicker,
html[data-theme="dark"] .character-detail-score-card--muted strong,
html[data-theme="dark"] .character-artifact-section-head p,
html[data-theme="dark"] .character-artifact-score--muted strong,
html[data-theme="dark"] .character-artifact-main span,
html[data-theme="dark"] .character-artifact-substats-empty,
html[data-theme="dark"] .character-filter-count,
html[data-theme="dark"] .desktop-profile-roster-search::placeholder,
html[data-theme="dark"] .desktop-profile-roster-info small,
html[data-theme="dark"] .desktop-profile-roster-info em,
html[data-theme="dark"] .desktop-profile-roster-empty,
html[data-theme="dark"] .desktop-profile-kicker,
html[data-theme="dark"] .desktop-profile-score--muted strong,
html[data-theme="dark"] .desktop-profile-stat small,
html[data-theme="dark"] .desktop-profile-section-head p,
html[data-theme="dark"] .desktop-profile-empty,
html[data-theme="dark"] .desktop-profile-empty-card,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .mobile-profile-score-main span,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-mobile-notes strong,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-damage-row strong small {
  color: var(--abgi-text-secondary) !important;
}
html[data-theme="dark"] .strategy-preview-intro-badge,
html[data-theme="dark"] .mys-tool .fill-config-button,
html[data-theme="dark"] .avatar-roster-head,
html[data-theme="dark"] .avatar-roster-pill,
html[data-theme="dark"] .ready-upgrade-avatar,
html[data-theme="dark"] .desktop-profile-roster-head em,
html[data-theme="dark"] .desktop-profile-roster-face {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .strategy-legacy-action .ant-btn {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important; color: var(--abgi-text) !important; box-shadow: none !important;
}
html[data-theme="dark"] .strategy-legacy-action .ant-btn:hover {
  border-color: var(--abgi-accent) !important; background: var(--abgi-surface-hover) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .mys-tool .glass-panel,
html[data-theme="dark"] .mys-tool .summary-tile {
  background: var(--abgi-surface) !important; border-color: var(--abgi-border) !important; box-shadow: var(--abgi-shadow) !important; backdrop-filter: blur(20px) saturate(180%) !important;
}
html[data-theme="dark"] .mys-tool .fill-config-button:hover,
html[data-theme="dark"] .mys-tool .fill-config-button:focus,
html[data-theme="dark"] .avatar-roster-actions .ant-btn:hover,
html[data-theme="dark"] .avatar-roster-actions .ant-btn:focus {
  border-color: var(--abgi-accent) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .mys-card,
html[data-theme="dark"] .character-detail-modal-wrap .desktop-profile-nav-button:disabled {
  box-shadow: none !important;
}
html[data-theme="dark"] .mys-tool .qr-preview,
html[data-theme="dark"] .character-loading,
html[data-theme="dark"] .character-empty {
  background: var(--abgi-surface-2) !important; border-color: var(--abgi-border) !important;
}
html[data-theme="dark"] .mys-tool .qr-placeholder,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-mobile-notes {
  background: var(--abgi-surface-2) !important; color: var(--abgi-text-secondary) !important;
}
html[data-theme="dark"] .mys-tool .qr-info .warning {
  color: var(--abgi-warning) !important;
}
html[data-theme="dark"] .mys-tool .checkin-config-panel,
html[data-theme="dark"] .ready-upgrade-account,
html[data-theme="dark"] .ready-upgrade-material,
html[data-theme="dark"] .ready-upgrade-empty,
html[data-theme="dark"] .character-cultivation-summary > div,
html[data-theme="dark"] .character-cultivation-material-card--complete,
html[data-theme="dark"] .character-detail-score-card,
html[data-theme="dark"] .desktop-profile-score,
html[data-theme="dark"] .desktop-profile-stats,
html[data-theme="dark"] .desktop-profile-equips,
html[data-theme="dark"] .desktop-profile-stat,
html[data-theme="dark"] .desktop-profile-equip-card,
html[data-theme="dark"] .desktop-profile-equip-card.rarity-5,
html[data-theme="dark"] .desktop-profile-equip-card.rarity-4,
html[data-theme="dark"] .desktop-profile-damage,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .mobile-profile-score-panel {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .mys-tool .checkin-options .ant-checkbox-wrapper,
html[data-theme="dark"] .character-detail-talent,
html[data-theme="dark"] .desktop-profile-equip-level,
html[data-theme="dark"] .desktop-profile-main-prop,
html[data-theme="dark"] .desktop-profile-weapon-stats span {
  background: var(--abgi-surface-2) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .mys-tool .qr-log,
html[data-theme="dark"] .avatar-roster-score span {
  color: var(--abgi-text) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .tier-stat-card:hover,
html[data-theme="dark"] .character-detail-export:hover,
html[data-theme="dark"] .character-detail-export:focus-visible,
html[data-theme="dark"] .character-search-input .ant-input:focus,
html[data-theme="dark"] .desktop-profile-roster-search:focus {
  border-color: var(--abgi-accent) !important; box-shadow: none !important;
}
html[data-theme="dark"] .avatar-roster-row:hover {
  border-color: var(--abgi-accent) !important; background: var(--abgi-surface-hover) !important; box-shadow: none !important;
}
html[data-theme="dark"] .tier-stat-card--active {
  border-color: var(--abgi-accent) !important; background: var(--abgi-accent-soft) !important; box-shadow: none !important; color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .avatar-face,
html[data-theme="dark"] .ready-upgrade-material-icon,
html[data-theme="dark"] .character-cultivation-progress-track,
html[data-theme="dark"] .character-cultivation-amounts > div,
html[data-theme="dark"] .character-cultivation-amounts .character-cultivation-missing,
html[data-theme="dark"] .character-cultivation-amounts .character-cultivation-missing--zero,
html[data-theme="dark"] .character-detail-modal .ant-modal-close:hover {
  background: var(--abgi-surface-hover) !important;
}
html[data-theme="dark"] .mys-tool .json-strategy-action-list::-webkit-scrollbar-track,
html[data-theme="dark"] .mys-tool .json-strategy-preview pre::-webkit-scrollbar-track {
  background: var(--abgi-field) !important;
}
html[data-theme="dark"] .avatar-table-shell,
html[data-theme="dark"] .avatar-roster-row,
html[data-theme="dark"] .character-detail-avatar,
html[data-theme="dark"] .desktop-profile-avatar {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important; box-shadow: none !important;
}
html[data-theme="dark"] .mys-tool .json-strategy-action-list::-webkit-scrollbar-thumb:hover,
html[data-theme="dark"] .mys-tool .json-strategy-preview pre::-webkit-scrollbar-thumb:hover {
  background: var(--abgi-surface-hover) !important;
}
html[data-theme="dark"] .mys-tool .json-strategy-action-list::-webkit-scrollbar-thumb,
html[data-theme="dark"] .mys-tool .json-strategy-preview pre::-webkit-scrollbar-thumb,
html[data-theme="dark"] .desktop-profile-roster-list::-webkit-scrollbar-thumb,
html[data-theme="dark"] .desktop-profile-body::-webkit-scrollbar-thumb {
  background: var(--abgi-field-border) !important;
}
html[data-theme="dark"] .avatar-roster-row::before,
html[data-theme="dark"] .character-panel-hero-card::before,
html[data-theme="dark"] .character-artifact-card::before {
  background: var(--abgi-accent) !important;
}
html[data-theme="dark"] .avatar-roster-row:focus-visible {
  border-color: var(--abgi-accent) !important; background: var(--abgi-surface-hover) !important; box-shadow: none !important; outline-color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .avatar-roster-face {
  border-color: var(--abgi-border) !important; box-shadow: none !important;
}
html[data-theme="dark"] .avatar-roster-actions .ant-btn,
html[data-theme="dark"] .character-search-input .ant-btn {
  border-color: var(--abgi-border) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .ready-upgrade-material-icon span,
html[data-theme="dark"] .character-cultivation-material-icon-placeholder,
html[data-theme="dark"] .character-search-input .ant-input,
html[data-theme="dark"] .character-search-input .ant-input-group-addon,
html[data-theme="dark"] .desktop-profile-damage-table,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-damage-table {
  border-color: var(--abgi-border) !important;
}
html[data-theme="dark"] .character-cultivation-summary-alert,
html[data-theme="dark"] .character-cultivation-amounts .character-cultivation-missing strong {
  color: var(--abgi-danger) !important;
}
html[data-theme="dark"] .character-cultivation-progress-value,
html[data-theme="dark"] .character-cultivation-material-card--complete .character-cultivation-progress-value {
  background: var(--abgi-accent) !important;
}
html[data-theme="dark"] .character-detail-modal .ant-modal-header,
html[data-theme="dark"] .ready-upgrade-modal-wrap .ant-modal-header,
html[data-theme="dark"] .character-cultivation-modal-wrap .ant-modal-header,
html[data-theme="dark"] .character-detail-modal-wrap .ant-modal-header,
html[data-theme="dark"] .character-detail-modal-wrap .ant-modal-body,
html[data-theme="dark"] .character-detail-modal-wrap.character-detail-modal-wrap--desktop .ant-modal-header,
html[data-theme="dark"] .character-detail-modal-wrap.character-detail-modal-wrap--desktop .ant-modal-body,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .ant-modal-body,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-damage-row strong {
  background: transparent !important;
}
html[data-theme="dark"] .character-detail-meta span,
html[data-theme="dark"] .character-detail-export,
html[data-theme="dark"] .character-artifact-substats span,
html[data-theme="dark"] .desktop-profile-roster-item,
html[data-theme="dark"] .desktop-profile-meta span,
html[data-theme="dark"] .desktop-profile-talents span,
html[data-theme="dark"] .desktop-profile-attr-summary span,
html[data-theme="dark"] .desktop-profile-substats span {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .desktop-profile-roster-search {
  border-color: var(--abgi-field-border) !important; background: var(--abgi-field) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .character-artifact-logo-card,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-avatar {
  background: transparent !important; box-shadow: none !important;
}
html[data-theme="dark"] .character-artifact-main,
html[data-theme="dark"] .desktop-profile-weapon,
html[data-theme="dark"] .desktop-profile-piece-score,
html[data-theme="dark"] .desktop-profile-damage-row:nth-child(odd),
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-hero,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .mobile-profile-score-main,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .mobile-profile-score-summary span,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-stat:nth-child(even) {
  background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .character-cultivation-modal-wrap .ant-modal-close:hover,
html[data-theme="dark"] .character-detail-modal-wrap--mobile .ant-modal-close:hover {
  background: var(--abgi-surface-hover) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .desktop-profile-roster-item:hover {
  border-color: var(--abgi-accent) !important; background: var(--abgi-surface-hover) !important;
}
html[data-theme="dark"] .character-detail-modal-wrap .desktop-profile-navigation {
  border-top-color: var(--abgi-separator) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .character-detail-modal-wrap .desktop-profile-nav-button {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important; box-shadow: none !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .character-detail-modal-wrap .desktop-profile-nav-button:not(:disabled):hover {
  background: var(--abgi-surface-hover) !important; box-shadow: none !important;
}
html[data-theme="dark"] .desktop-profile-piece-score.rank-none,
html[data-theme="dark"] .desktop-profile-piece-score.rank-d,
html[data-theme="dark"] .desktop-profile-piece-score.rank-c {
  color: var(--abgi-text-secondary) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .desktop-profile-piece-score.rank-b,
html[data-theme="dark"] .desktop-profile-piece-score.rank-a,
html[data-theme="dark"] .desktop-profile-piece-score.rank-s,
html[data-theme="dark"] .desktop-profile-piece-score.rank-ss,
html[data-theme="dark"] .desktop-profile-piece-score.rank-sss,
html[data-theme="dark"] .desktop-profile-piece-score.rank-ace,
html[data-theme="dark"] .desktop-profile-piece-score.rank-max {
  color: var(--abgi-text) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .character-detail-modal-wrap--mobile .ant-modal-header {
  border-bottom-color: var(--abgi-separator) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .character-detail-modal-wrap--mobile .ant-modal-close {
  color: var(--abgi-text) !important; border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-stat {
  border-bottom-color: var(--abgi-separator) !important; background: transparent !important;
}
html[data-theme="dark"] .character-detail-modal-wrap--mobile .desktop-profile-stat small {
  border-left-color: var(--abgi-separator) !important; color: var(--abgi-text-secondary) !important;
}
/* 米游社工具输入与选择器使用独立的深色字段表面。 */
html[data-theme="dark"] .mys-tool :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-select-selector), html[data-theme="dark"] .character-detail-modal-wrap :is(.ant-input, .ant-input-affix-wrapper, .ant-select-selector) {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text) !important;
}
/* 工具主操作与详情导出按钮使用统一系统蓝强调。 */
html[data-theme="dark"] .mys-tool .ant-btn-primary:not(:disabled), html[data-theme="dark"] .strategy-legacy-action .ant-btn-primary:not(:disabled), html[data-theme="dark"] .character-detail-export {
  background: var(--abgi-accent) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}
/* 输入聚焦时用系统蓝边线和柔和光圈保持辨识度。 */
html[data-theme="dark"] .mys-tool .ant-input:focus, html[data-theme="dark"] .character-search-input .ant-input:focus, html[data-theme="dark"] .desktop-profile-roster-search:focus {
  border-color: var(--abgi-accent) !important;
  box-shadow: 0 0 0 2px var(--abgi-accent-soft) !important;
}
/* 高级评分与详情导航保持蓝色选中提示。 */
html[data-theme="dark"] .desktop-profile-piece-score:is(.rank-b, .rank-a, .rank-s, .rank-ss, .rank-sss, .rank-ace, .rank-max), html[data-theme="dark"] .character-detail-modal-wrap .desktop-profile-nav-button:not(:disabled):hover {
  background: var(--abgi-accent-soft) !important;
  color: var(--abgi-accent-text) !important;
}
/* 角色选中样式放在普通项与悬停之后，避免同等优先级覆盖蓝色反馈。 */
html[data-theme="dark"] .desktop-profile-roster-item.desktop-profile-roster-item--active {
  background: var(--abgi-accent-soft) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}
</style>
