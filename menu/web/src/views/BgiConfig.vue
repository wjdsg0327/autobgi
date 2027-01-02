<template>
  <main class="bgi-config-page" :class="{ 'designer-page': designerMode }">
    <div class="page-shell">
      <header class="page-toolbar">
        <div class="toolbar-heading">
          <a-button type="text" class="back-button" title="返回首页" aria-label="返回首页" @click="goHome">
            <ArrowLeftOutlined />
          </a-button>
          <div>
            <span v-if="!designerMode" class="eyebrow">BETTERGI / ONE DRAGON</span>
            <h1>{{ designerMode ? 'BGI 一条龙编排' : '一条龙配置' }}</h1>
            <!-- 标题下直接说明画布的两种编辑手势，沿用配置组工作台的标题布局。 -->
            <p v-if="designerMode" class="designer-subtitle">拖动节点调整顺序，双击节点编辑设置。</p>
          </div>
        </div>

        <div class="toolbar-actions">
          <a-select
            v-model:value="currentName"
            class="config-picker"
            :options="configOptions"
            placeholder="选择一条龙配置"
            :loading="loadingList"
            :disabled="saving || loadingConfig || loadingList"
            @change="handleConfigChange"
          />
          <a-button title="新建配置" :disabled="saving || loadingConfig || loadingList" @click="openCreateModal">
            <PlusOutlined />
            <span class="button-label">新建</span>
          </a-button>
          <a-button v-if="hasConfig" title="重命名配置" :disabled="!canMutate" @click="openRenameModal">
            <EditOutlined />
          </a-button>
          <a-popconfirm
            v-if="hasConfig"
            title="确定删除当前一条龙配置吗？"
            ok-text="删除"
            cancel-text="取消"
            @confirm="deleteConfig"
          >
            <a-button danger title="删除配置" :disabled="!canMutate">
              <DeleteOutlined />
            </a-button>
          </a-popconfirm>
          <a-button type="primary" :loading="saving" :disabled="!canSaveConfig" @click="saveConfig()">
            <SaveOutlined />
            <span class="button-label">保存</span>
          </a-button>
          <!-- 打开当前编辑草稿的只读流程图，不改变配置内容。 -->
          <a-button v-if="!designerMode" title="查看当前一条龙流程图" :disabled="!hasConfig" @click="openFlowModal">
            <ApartmentOutlined />
            <span class="button-label">流程图</span>
          </a-button>
          <!-- 旧配置页可携带所选名称直接进入流程编排，编排页可在冲突后重新读取磁盘。 -->
          <a-button v-if="!designerMode" @click="enterDesigner"><ApartmentOutlined /> 流程编排</a-button>
          <a-button v-else title="重新加载流程" aria-label="重新加载流程" :disabled="saving || loadingList || loadingConfig" @click="reloadDesigner"><ReloadOutlined /></a-button>
          <!-- 启动当前已加载的一条龙配置，手机端保留完整按钮文字。 -->
          <a-button type="primary" class="start-one-long-button" title="启动当前一条龙配置" :loading="startingOneLong" :disabled="!canStartOneLong" @click="startCurrentOneLong">
            <PlayCircleOutlined />
            <span>启动一条龙</span>
          </a-button>
        </div>
      </header>

      <a-alert
        v-if="bgiRunning"
        class="runtime-alert"
        type="warning"
        show-icon
        :message="'BetterGI 正在运行'"
        description="保存、重命名或删除时会再次确认，避免退出时覆盖网页修改。"
      />

      <a-alert
        v-if="unsupportedItems.length && !hasConfig"
        class="format-alert"
        type="info"
        show-icon
        message="发现旧版一条龙文件"
        description="这些文件只能在新版 BGI 原生页面保存转换后，才能由此处编辑。"
      />

      <!-- 自动拾取名单是全局设置，通过按钮打开弹框管理。 -->
      <section v-if="!designerMode" class="auto-pick-launcher">
        <div>
          <strong>自动拾取名单</strong>
          <span>管理 BetterGI 的黑白名单和自动拾取模式</span>
        </div>
        <a-button type="primary" ghost title="打开自动拾取名单设置" @click="openAutoPickModal">
          <SettingOutlined />
          自动拾取名单
          <a-tag v-if="autoPickDirty" color="orange">未保存</a-tag>
        </a-button>
      </section>

      <section v-if="hasConfig" :class="designerMode ? 'designer-workspace' : 'editor-grid'">
        <!-- 两种视图共享正在编辑的一条龙和保存按钮，只有流程模式显示节点画布。 -->
        <DragonFlowCanvas v-if="designerMode" :key="originalName" ref="designerCanvas"
          v-model:tasks="editorState.tasks" v-model:next-task-id="editorState.nextTaskId"
          :builtins="options.builtInTasks" :groups="options.scriptGroups" :group-counts="options.scriptGroupCounts" :dirty="configEditorDirty"
          :inert="(loadingList || loadingConfig || saving) || undefined"
          @settings="openDesignerSettings" @groups-changed="loadOptions" />
        <div v-else class="task-panel" :class="{ 'mobile-hidden': mobileTab !== 'tasks' }">
          <div class="panel-heading">
            <div>
              <h2>配置组</h2>
            </div>
            <div class="task-count">
              <strong>{{ enabledTaskCount }}</strong><span>/ {{ tasks.length }} 启用</span>
            </div>
          </div>

          <div class="task-toolbar">
            <a-button type="primary" ghost @click="openAddTaskModal">
              <PlusOutlined /> 添加任务
            </a-button>
            <a-button v-if="editorState.nextTaskId" type="text" @click="clearNextTask">
              <ClearOutlined /> 清除起始标记
            </a-button>
          </div>

          <div v-if="!tasks.length" class="empty-tasks">
            <MenuOutlined />
            <strong>任务流为空</strong>
            <span>添加内置任务或本地配置组开始编排。</span>
            <a-button type="link" @click="openAddTaskModal">添加第一个任务</a-button>
          </div>

          <div v-else class="task-list">
            <div
              v-for="(task, index) in tasks"
              :key="task.id"
              class="task-row"
              :class="{ dragging: draggingIndex === index, 'is-next': editorState.nextTaskId === task.id }"
              draggable="true"
              @dragstart="onDragStart(index)"
              @dragover.prevent
              @drop="onDrop(index)"
              @dragend="onDragEnd"
            >
              <div class="route-marker">
                <span class="route-dot"></span>
                <span class="route-index">{{ String(index + 1).padStart(2, '0') }}</span>
              </div>
              <DragOutlined class="drag-handle" title="拖动排序" />
              <div class="task-main">
                <div class="task-title-line">
                  <!-- 仅组名打开共享配置组，行内的启停、拖动和排序仍各自操作一条龙任务。 -->
                  <strong v-if="isBuiltInTask(task.name)">{{ task.name }}</strong>
                  <button v-else type="button" class="group-name-button" :disabled="!canMutate"
                    :aria-label="'编辑配置组 ' + task.name" :title="'编辑配置组 ' + task.name"
                    @click.stop="groupEditor.open(task.name)">{{ task.name }}</button>
                  <a-tag v-if="isBuiltInTask(task.name)" color="blue">内置</a-tag>
                  <a-tag v-else color="default">配置组</a-tag>
                  <a-tag v-if="editorState.nextTaskId === task.id" color="processing">从此执行</a-tag>
                </div>
              </div>
              <div class="task-controls">
                <a-switch v-model:checked="task.enabled" checked-children="开" un-checked-children="关" />
                <div class="task-actions">
                  <a-button type="text" :disabled="index === 0" title="上移" @click="moveTask(index, -1)"><UpOutlined /></a-button>
                  <a-button type="text" :disabled="index === tasks.length - 1" title="下移" @click="moveTask(index, 1)"><DownOutlined /></a-button>
                  <a-button type="text" title="复制配置组" @click="copyTask(index)"><CopyOutlined /></a-button>
                  <a-button
                    type="text"
                    :class="{ 'next-action': editorState.nextTaskId === task.id }"
                    :title="editorState.nextTaskId === task.id ? '取消起始标记' : '从此执行'"
                    @click="toggleNextTask(task)"
                  ><FlagOutlined /></a-button>
                  <!-- 外层移除的是此步骤，配置组文件仍可被其他步骤引用。 -->
                  <a-popconfirm :title="'从一条龙移除「' + task.name + '」？'" ok-text="移除" cancel-text="取消" @confirm="removeTask(index)">
                    <a-button type="text" danger title="从一条龙移除"><DeleteOutlined /></a-button>
                  </a-popconfirm>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- 编排模式从节点打开相应的原生设置分组，参数仍由页面顶部统一保存。 -->
        <component :is="designerMode ? Drawer : 'div'" v-bind="designerMode ? { open: designerSettingsOpen, title: '一条龙设置', width: 'min(820px, 100vw)' } : {}" @close="designerSettingsOpen = false">
        <div class="settings-panel" :class="{ 'mobile-hidden': !designerMode && mobileTab !== 'settings', 'drawer-settings': designerMode }">
          <div class="panel-heading settings-heading">
            <div>

              <h2>{{ editorState.name || '未命名配置' }}</h2>
            </div>
            <span v-if="configEditorDirty" class="dirty-state"><span></span>未保存</span>
          </div>

          <!-- 全局文件读取失败时只锁定通用参数，当前一条龙自身仍可编辑。 -->
          <a-alert v-if="taskSettingsLoadError" show-icon type="warning" :message="'无法读取通用任务参数：' + taskSettingsLoadError">
            <template #action><a-button size="small" @click="loadTaskSettings()">重试</a-button></template>
          </a-alert>
          <a-collapse v-model:activeKey="activePanels" ghost>
            <a-collapse-panel key="domain" header="自动秘境">
              <!-- 三张卡片可独立展开，标题按钮与每日、每周开关分别接受键盘和鼠标操作。 -->
              <div class="domain-cards">
                <section v-for="card in domainCards" :key="card.key" class="domain-card">
                  <div class="domain-card-heading">
                    <button
                      type="button" class="domain-card-trigger" :aria-label="card.title"
                      :aria-expanded="expandedDomainCards.has(card.key)" :aria-controls="`domain-card-${card.key}`"
                      @click="toggleDomainCard(card.key)"
                    >
                      <DownOutlined class="domain-card-arrow" :class="{ expanded: expandedDomainCards.has(card.key) }" />
                      <span><strong>{{ card.title }}</strong><small>{{ card.description }}</small></span>
                    </button>
                    <!-- 两个互斥开关只改一条龙已有的每周启用字段。 -->
                    <a-switch
                      v-if="card.key !== 'training'" :aria-label="`启用${card.title}`"
                      :checked="card.key === 'weekly' ? editorState.settings.weeklyDomainEnabled : !editorState.settings.weeklyDomainEnabled"
                      @update:checked="enabled => editorState.settings.weeklyDomainEnabled = card.key === 'weekly' ? enabled : !enabled"
                    />
                  </div>
                  <div v-show="expandedDomainCards.has(card.key)" :id="`domain-card-${card.key}`" class="domain-card-body">
                    <!-- 一条龙的培养卡只显示客户端提供的四项，关闭自动计算时保留已填设置。 -->
                    <a-form v-if="card.key === 'training'" layout="vertical" :disabled="taskSettingsLocked">
                      <div class="domain-calculation-row">
                        <div><strong>自动计算今日刷取次数</strong><small>按提升指南里的材料缺口计算次数。关闭后只刷指南中的第一个秘境。</small></div>
                        <a-switch v-model:checked="taskSettings.autoDomain.trainingGuideCalculateRunsEnabled" aria-label="自动计算今日刷取次数" />
                      </div>
                      <div v-if="taskSettings.autoDomain.trainingGuideCalculateRunsEnabled" class="field-grid two-columns">
                        <a-form-item label="刷取偏好"><a-select v-model:value="taskSettings.autoDomain.trainingGuideRunPreference" :options="trainingRunPreferenceOptions" /></a-form-item>
                        <a-form-item label="备选秘境" extra="培养目标已完成或当天没有可刷材料时使用。">
                          <a-select :value="taskSettings.autoDomain.trainingGuideFallbackDomainName || undefined" show-search option-filter-prop="label" allow-clear :options="domainOptions(taskSettings.autoDomain.trainingGuideFallbackDomainName)" placeholder="留空保留剩余树脂" @change="value => taskSettings.autoDomain.trainingGuideFallbackDomainName = value || ''" />
                        </a-form-item>
                        <a-form-item v-if="taskSettings.autoDomain.trainingGuideFallbackDomainName && !isArtifactDomain(taskSettings.autoDomain.trainingGuideFallbackDomainName)" label="备选秘境周日或限时奖励">
                          <a-select v-model:value="taskSettings.autoDomain.trainingGuideFallbackSundaySelectedValue" :options="rewardOptions(taskSettings.autoDomain.trainingGuideFallbackSundaySelectedValue, taskSettings.autoDomain.trainingGuideFallbackDomainName, '')" />
                        </a-form-item>
                      </div>
                    </a-form>
                    <!-- 每日只选队伍、秘境和奖励，提升指南与具体秘境共用一个选择器。 -->
                    <div v-else-if="card.key === 'daily'" class="field-grid two-columns">
                      <a-form-item label="每日队伍"><a-input v-model:value="editorState.settings.partyName" allow-clear placeholder="留空则不切换队伍" /></a-form-item>
                      <a-form-item label="每日秘境">
                        <a-select :value="editorState.settings.domainName || undefined" show-search option-filter-prop="label" allow-clear :options="domainOptions(editorState.settings.domainName, true)" placeholder="选择秘境" @change="handleDefaultDomainChange" />
                      </a-form-item>
                      <a-form-item v-if="canSelectDomainReward(editorState.settings.domainName)" label="周日或限时奖励">
                        <a-select :value="editorState.settings.sundayEverySelectedValue || '0'" :options="rewardOptions(editorState.settings.sundayEverySelectedValue, editorState.settings.domainName)" @update:value="value => editorState.settings.sundayEverySelectedValue = value" />
                      </a-form-item>
                    </div>
                    <!-- 默认行与每日共用队伍、秘境；每周默认奖励和七天覆盖值分别保存。 -->
                    <template v-else>
                      <p class="weekly-domain-hint">每天凌晨 4 点切换。当天留空的项目沿用默认行。</p>
                      <div class="weekday-grid weekday-header"><span>日期</span><span>队伍</span><span>秘境</span><span>奖励</span></div>
                      <div v-for="row in weeklyDomainRows" :key="row.key" class="weekday-grid">
                        <strong>{{ row.label }}</strong>
                        <a-input v-model:value="editorState.settings[row.partyKey]" :aria-label="row.label + '队伍'" :placeholder="row.key === 'default' ? '留空不切换队伍' : '沿用默认队伍'" />
                        <a-select
                          :value="editorState.settings[row.domainKey] || undefined" :aria-label="row.label + '秘境'" show-search option-filter-prop="label" allow-clear
                          :options="domainOptions(editorState.settings[row.domainKey], true)" :placeholder="row.key === 'default' ? '选择秘境' : '沿用默认秘境'"
                          @change="value => row.key === 'default' ? handleDefaultDomainChange(value) : handleWeeklyDomainChange(row.key, value)"
                        />
                        <a-select
                          :value="editorState.settings[row.rewardKey] || '0'" :aria-label="row.label + '奖励'" :disabled="!canSelectDomainReward(effectiveWeeklyDomain(row))"
                          :options="rewardOptions(editorState.settings[row.rewardKey], effectiveWeeklyDomain(row))" @update:value="value => editorState.settings[row.rewardKey] = value"
                        />
                      </div>
                      <!-- 按角色填表是网页辅助操作，需要时展开，不占用每周日程的表头。 -->
                      <details class="weekly-fill-tool">
                        <summary>按角色填充每周秘境</summary>
                        <div class="weekly-fill-actions">
                          <a-select v-model:value="selectedWeeklyCharacter" aria-label="养成角色" show-search allow-clear :options="characterOptions" placeholder="选择角色" />
                          <a-button :disabled="!selectedWeeklyCharacter" @click="fillWeeklyDomainsByCharacter">填入秘境和奖励</a-button>
                        </div>
                      </details>
                    </template>
                  </div>
                </section>
              </div>

              <!-- 独立任务参数复用同一份全局草稿，展开后按职责编辑，仍由页面顶部保存。 -->
              <details class="domain-extra-settings">
                <summary>独立任务设置</summary>
                <a-form layout="vertical" :disabled="taskSettingsLocked">
                  <a-tabs default-active-key="basic" size="small">
                    <!-- 默认秘境同一选择器支持实际副本和提升指南。 -->
                    <a-tab-pane key="basic" tab="基础">
                      <div class="field-grid three-columns">
                        <a-form-item label="战斗策略"><a-select v-model:value="taskSettings.autoFight.strategyName" show-search allow-clear :options="strategyOptions(taskSettings.autoFight.strategyName)" /></a-form-item>
                        <a-form-item label="默认队伍"><a-input v-model:value="taskSettings.autoDomain.partyName" allow-clear /></a-form-item>
                        <a-form-item label="默认秘境"><a-select :value="taskSettings.autoDomain.domainName || undefined" show-search option-filter-prop="label" allow-clear :options="domainOptions(taskSettings.autoDomain.domainName, true)" placeholder="从当前秘境门口开始" @change="changeTaskDomain" /></a-form-item>
                        <a-form-item v-if="canSelectDomainReward(taskSettings.autoDomain.domainName)" label="周日或限时奖励">
                          <a-select v-model:value="taskSettings.autoDomain.sundaySelectedValue" :options="rewardOptions(taskSettings.autoDomain.sundaySelectedValue, taskSettings.autoDomain.domainName, '')" />
                        </a-form-item>
                        <a-form-item label="战斗结束延迟（秒）"><a-input-number v-model:value="taskSettings.autoDomain.fightEndDelay" :min="0" :precision="1" /></a-form-item>
                        <a-form-item label="左右移动次数"><a-input-number v-model:value="taskSettings.autoDomain.leftRightMoveTimes" :min="0" :precision="0" /></a-form-item>
                        <a-form-item label="死亡后重试次数"><a-input-number v-model:value="taskSettings.autoDomain.reviveRetryCount" :min="0" :precision="0" /></a-form-item>
                        <a-form-item label="短距离移动"><a-switch v-model:checked="taskSettings.autoDomain.shortMovement" /></a-form-item>
                        <a-form-item label="只步行"><a-switch v-model:checked="taskSettings.autoDomain.walkToF" /></a-form-item>
                        <a-form-item label="自动吃药"><a-switch v-model:checked="taskSettings.autoDomain.autoEat" /></a-form-item>
                        <a-form-item label="自动分解圣遗物"><a-switch v-model:checked="taskSettings.autoDomain.autoArtifactSalvage" /></a-form-item>
                        <a-form-item label="启用奖励识别" :extra="hasDomainTargets ? '材料目标启用期间自动识别奖励' : undefined">
                          <a-switch :checked="hasDomainTargets || taskSettings.autoDomain.rewardRecognitionEnabled" :disabled="taskSettingsLocked || hasDomainTargets" @update:checked="value => taskSettings.autoDomain.rewardRecognitionEnabled = value" />
                        </a-form-item>
                      </div>
                    </a-tab-pane>
                    <!-- 培养高级参数与上一层培养卡共用自动计算开关和刷取偏好。 -->
                    <a-tab-pane key="training" tab="培养">
                      <div class="field-grid two-columns">
                        <a-form-item label="合成收益预留率（%）" extra="自动计算且选择适量刷取时使用">
                          <a-input-number v-model:value="taskSettings.autoDomain.trainingGuideCraftingBonusReservePercent" :disabled="trainingBudgetLocked || taskSettings.autoDomain.trainingGuideRunPreference !== 0" :min="0" :max="20" :precision="0" />
                        </a-form-item>
                        <a-form-item label="按领奖结果更新养成库存"><a-switch v-model:checked="taskSettings.autoDomain.trainingGuideRewardRecognitionEnabled" :disabled="trainingBudgetLocked" /></a-form-item>
                        <a-form-item label="识别失败时按固定预算继续"><a-switch v-model:checked="taskSettings.autoDomain.trainingGuideRewardFailureBudgetEnabled" :disabled="trainingBudgetLocked || !taskSettings.autoDomain.trainingGuideRewardRecognitionEnabled" /></a-form-item>
                        <a-form-item label="低冒险等阶适配" extra="秘境难度尚未解锁时选择可用难度"><a-switch v-model:checked="taskSettings.autoDomain.trainingGuideLowARAdaptationEnabled" /></a-form-item>
                        <a-form-item label="培养计划详细诊断" extra="保存识别记录和诊断截图"><a-switch v-model:checked="taskSettings.autoDomain.trainingGuideDiagnosticsEnabled" :disabled="trainingBudgetLocked" /></a-form-item>
                      </div>
                    </a-tab-pane>
                    <!-- 材料只从当前秘境掉落中选择，全部目标达标后独立任务提前结束。 -->
                    <a-tab-pane key="materials" tab="材料目标">
                      <p class="domain-extra-note">支持材料目标的 BetterGI 独立任务会统计本次掉落，全部达标后结束。</p>
                      <template v-if="taskSettings.autoDomain.domainName !== TRAINING_GUIDE_DOMAIN">
                        <a-form-item label="按材料数量提前结束" :extra="domainTargetChoices.length ? undefined : '当前秘境没有可选掉落材料'">
                          <a-switch :checked="hasDomainTargets" :disabled="taskSettingsLocked || (!hasDomainTargets && !domainTargetChoices.length)" @update:checked="toggleDomainTargets" />
                        </a-form-item>
                        <div v-if="hasDomainTargets" class="domain-target-list">
                          <div v-for="(target, index) in taskSettings.autoDomain.targetItems" :key="index" class="domain-target-row">
                            <a-form-item label="材料"><a-select v-model:value="target.itemName" show-search option-filter-prop="label" :options="domainTargetOptions(target.itemName)" /></a-form-item>
                            <a-form-item label="目标数量"><a-input-number v-model:value="target.targetCount" :min="1" :max="2147483647" :precision="0" /></a-form-item>
                            <a-button type="text" danger :aria-label="`删除材料目标：${target.itemName}`" title="删除目标" @click="taskSettings.autoDomain.targetItems.splice(index, 1)"><DeleteOutlined /></a-button>
                          </div>
                          <a-button type="dashed" :disabled="taskSettingsLocked || !unusedDomainTargets.length" @click="addDomainTarget"><PlusOutlined />添加材料目标</a-button>
                        </div>
                      </template>
                      <p v-else class="domain-extra-note">在“基础”中选择具体秘境后即可设置材料目标。</p>
                    </a-tab-pane>
                    <!-- 树脂次数与允许使用的种类沿用原有设置和新旧版本兼容写入方式。 -->
                    <a-tab-pane key="resin" tab="树脂">
                      <div class="field-grid three-columns">
                        <a-form-item label="使用方式"><a-select v-model:value="taskSettings.autoDomain.resinUsage.mode" :options="resinPerTypeModeOptions" /></a-form-item>
                        <a-form-item v-if="taskSettings.autoDomain.resinUsage.mode === 'PerType'" label="浓缩树脂次数"><a-input-number v-model:value="taskSettings.autoDomain.resinUsage.counts.condensed" :min="0" :precision="0" /></a-form-item>
                        <a-form-item v-if="taskSettings.autoDomain.resinUsage.mode === 'PerType'" label="原粹树脂次数"><a-input-number v-model:value="taskSettings.autoDomain.resinUsage.counts.original" :min="0" :precision="0" /></a-form-item>
                        <a-form-item v-if="taskSettings.autoDomain.resinUsage.mode === 'PerType'" label="须臾树脂次数"><a-input-number v-model:value="taskSettings.autoDomain.resinUsage.counts.transient" :min="0" :precision="0" /></a-form-item>
                        <a-form-item v-if="taskSettings.autoDomain.resinUsage.mode === 'PerType'" label="脆弱树脂次数"><a-input-number v-model:value="taskSettings.autoDomain.resinUsage.counts.fragile" :min="0" :precision="0" /></a-form-item>
                        <a-form-item v-if="taskSettings.autoDomain.resinUsage.mode !== 'PerType'" label="允许浓缩树脂"><a-switch v-model:checked="taskSettings.autoDomain.resinUsage.allowed.condensed" /></a-form-item>
                        <a-form-item v-if="taskSettings.autoDomain.resinUsage.mode !== 'PerType'" label="允许原粹树脂"><a-switch v-model:checked="taskSettings.autoDomain.resinUsage.allowed.original" /></a-form-item>
                        <a-form-item v-if="taskSettings.autoDomain.resinUsage.mode !== 'PerType'" label="允许须臾树脂"><a-switch v-model:checked="taskSettings.autoDomain.resinUsage.allowed.transient" /></a-form-item>
                        <a-form-item v-if="taskSettings.autoDomain.resinUsage.mode !== 'PerType'" label="允许脆弱树脂"><a-switch v-model:checked="taskSettings.autoDomain.resinUsage.allowed.fragile" /></a-form-item>
                        <a-form-item label="原粹树脂档位"><a-select v-model:value="taskSettings.autoDomain.resinUsage.originalTier" :options="resinTierOptions" /></a-form-item>
                      </div>
                    </a-tab-pane>
                  </a-tabs>
                </a-form>
              </details>
            </a-collapse-panel>

            <a-collapse-panel key="boss" header="自动首领讨伐">
              <div class="field-grid two-columns">
                <a-form-item label="战斗策略">
                  <a-select v-model:value="editorState.settings.autoBossStrategyName" show-search allow-clear :options="strategyOptions(editorState.settings.autoBossStrategyName)" />
                </a-form-item>
                <a-form-item label="首领">
                  <a-select v-model:value="editorState.settings.autoBossName" show-search allow-clear :options="bossOptions(editorState.settings.autoBossName)" placeholder="选择首领" />
                </a-form-item>
                <a-form-item label="切换队伍">
                  <a-input v-model:value="editorState.settings.autoBossTeamName" allow-clear placeholder="留空则不切换队伍" />
                </a-form-item>
                <a-form-item label="指定讨伐次数">
                  <a-switch v-model:checked="editorState.settings.autoBossSpecifyRunCount" />
                </a-form-item>
                <a-form-item v-if="editorState.settings.autoBossSpecifyRunCount" label="讨伐次数">
                  <a-input-number v-model:value="editorState.settings.autoBossRunCount" :min="1" :precision="0" />
                </a-form-item>
                <a-form-item v-if="editorState.settings.autoBossSpecifyRunCount" label="原粹不足用须臾树脂">
                  <a-switch v-model:checked="editorState.settings.autoBossUseTransientResin" />
                </a-form-item>
                <a-form-item v-if="editorState.settings.autoBossSpecifyRunCount" label="原粹不足用脆弱树脂">
                  <a-switch v-model:checked="editorState.settings.autoBossUseFragileResin" />
                </a-form-item>
                <a-form-item label="每轮后返回神像">
                  <a-switch v-model:checked="editorState.settings.autoBossReturnToStatueAfterEachRound" />
                </a-form-item>
                <a-form-item label="启用奖励识别">
                  <a-switch v-model:checked="editorState.settings.autoBossRewardRecognitionEnabled" />
                </a-form-item>
                <a-form-item label="死亡后重试次数">
                  <a-input-number v-model:value="editorState.settings.autoBossReviveRetryCount" :min="0" :precision="0" />
                </a-form-item>
              </div>

              <!-- 通用参数与当前任务放在同一面板，随顶部保存按钮提交。 -->
              <div class="subsection-heading"><strong>通用参数</strong><span>所有一条龙共用；修改后点击顶部“保存”</span></div>
              <a-form layout="vertical" :disabled="taskSettingsLocked">
                <div class="field-grid three-columns">
                  <a-form-item label="战斗策略"><a-select v-model:value="taskSettings.autoBoss.strategyName" show-search allow-clear :options="strategyOptions(taskSettings.autoBoss.strategyName)" /></a-form-item>
                  <a-form-item label="首领"><a-select v-model:value="taskSettings.autoBoss.bossName" show-search allow-clear :options="bossOptions(taskSettings.autoBoss.bossName)" /></a-form-item>
                  <a-form-item label="战斗队伍"><a-input v-model:value="taskSettings.autoBoss.teamName" allow-clear /></a-form-item>
                  <a-form-item label="死亡后重试次数"><a-input-number v-model:value="taskSettings.autoBoss.reviveRetryCount" :min="0" :precision="0" /></a-form-item>
                  <a-form-item label="战斗超时（秒）"><a-input-number v-model:value="taskSettings.autoBoss.timeout" :min="1" :precision="0" /></a-form-item>
                  <a-form-item label="每轮后返回神像"><a-switch v-model:checked="taskSettings.autoBoss.returnToStatueAfterEachRound" /></a-form-item>
                  <a-form-item label="启用奖励识别"><a-switch v-model:checked="taskSettings.autoBoss.rewardRecognitionEnabled" /></a-form-item>
                </div>
                <div class="subsection-heading"><strong>树脂使用</strong><span>按指定次数时可启用须臾或脆弱树脂</span></div>
                <div class="field-grid three-columns">
                  <a-form-item label="使用方式"><a-select v-model:value="taskSettings.autoBoss.resinUsage.mode" :options="bossResinModeOptions" /></a-form-item>
                  <a-form-item v-if="taskSettings.autoBoss.resinUsage.mode === 'RunCount'" label="领奖次数"><a-input-number v-model:value="taskSettings.autoBoss.resinUsage.runCount" :min="1" :precision="0" /></a-form-item>
                  <a-form-item label="使用须臾树脂"><a-switch v-model:checked="taskSettings.autoBoss.resinUsage.allowed.transient" /></a-form-item>
                  <a-form-item label="使用脆弱树脂"><a-switch v-model:checked="taskSettings.autoBoss.resinUsage.allowed.fragile" /></a-form-item>
                </div>
              </a-form>
            </a-collapse-panel>

            <!-- 使用现有详细设置布局编辑任务参数。 -->
            <a-collapse-panel key="stygian" header="自动幽境危战">
              <p class="panel-caption">所有一条龙共用，修改后点击顶部“保存”。</p>
              <a-form layout="vertical" :disabled="taskSettingsLocked">
                <div class="field-grid three-columns">
                  <a-form-item label="战斗策略"><a-select v-model:value="taskSettings.autoStygianOnslaught.strategyName" show-search allow-clear :options="strategyOptions(taskSettings.autoStygianOnslaught.strategyName)" /></a-form-item>
                  <a-form-item label="首领序号"><a-select v-model:value="taskSettings.autoStygianOnslaught.bossNum" :options="stygianBossOptions" /></a-form-item>
                  <a-form-item label="战斗队伍"><a-input v-model:value="taskSettings.autoStygianOnslaught.fightTeamName" allow-clear /></a-form-item>
                  <a-form-item label="自动分解圣遗物"><a-switch v-model:checked="taskSettings.autoStygianOnslaught.autoArtifactSalvage" /></a-form-item>
                </div>
                <div class="subsection-heading"><strong>树脂使用</strong><span>幽境支持耗尽、指定次数和按树脂分别指定</span></div>
                <div class="field-grid three-columns">
                  <a-form-item label="使用方式"><a-select v-model:value="taskSettings.autoStygianOnslaught.resinUsage.mode" :options="resinPerTypeModeOptions" /></a-form-item>
                  <a-form-item v-if="taskSettings.autoStygianOnslaught.resinUsage.mode === 'PerType'" label="浓缩树脂次数"><a-input-number v-model:value="taskSettings.autoStygianOnslaught.resinUsage.counts.condensed" :min="0" :precision="0" /></a-form-item>
                  <a-form-item v-if="taskSettings.autoStygianOnslaught.resinUsage.mode === 'PerType'" label="原粹树脂次数"><a-input-number v-model:value="taskSettings.autoStygianOnslaught.resinUsage.counts.original" :min="0" :precision="0" /></a-form-item>
                  <a-form-item v-if="taskSettings.autoStygianOnslaught.resinUsage.mode === 'PerType'" label="须臾树脂次数"><a-input-number v-model:value="taskSettings.autoStygianOnslaught.resinUsage.counts.transient" :min="0" :precision="0" /></a-form-item>
                  <a-form-item v-if="taskSettings.autoStygianOnslaught.resinUsage.mode === 'PerType'" label="脆弱树脂次数"><a-input-number v-model:value="taskSettings.autoStygianOnslaught.resinUsage.counts.fragile" :min="0" :precision="0" /></a-form-item>
                  <a-form-item v-if="taskSettings.autoStygianOnslaught.resinUsage.mode !== 'PerType'" label="允许浓缩树脂"><a-switch v-model:checked="taskSettings.autoStygianOnslaught.resinUsage.allowed.condensed" /></a-form-item>
                  <a-form-item v-if="taskSettings.autoStygianOnslaught.resinUsage.mode !== 'PerType'" label="允许原粹树脂"><a-switch v-model:checked="taskSettings.autoStygianOnslaught.resinUsage.allowed.original" /></a-form-item>
                  <a-form-item v-if="taskSettings.autoStygianOnslaught.resinUsage.mode !== 'PerType'" label="允许须臾树脂"><a-switch v-model:checked="taskSettings.autoStygianOnslaught.resinUsage.allowed.transient" /></a-form-item>
                  <a-form-item v-if="taskSettings.autoStygianOnslaught.resinUsage.mode !== 'PerType'" label="允许脆弱树脂"><a-switch v-model:checked="taskSettings.autoStygianOnslaught.resinUsage.allowed.fragile" /></a-form-item>
                </div>
              </a-form>
            </a-collapse-panel>

            <a-collapse-panel key="leyline" header="自动地脉花">
              <div class="field-grid three-columns">
                <a-form-item label="一条龙模式"><a-switch v-model:checked="editorState.settings.leyLineOneDragonMode" /></a-form-item>
                <a-form-item label="树脂耗尽模式"><a-switch v-model:checked="editorState.settings.leyLineResinExhaustionMode" /></a-form-item>
                <a-form-item label="次数取小值"><a-switch v-model:checked="editorState.settings.leyLineOpenModeCountMin" :disabled="!editorState.settings.leyLineResinExhaustionMode" /></a-form-item>
                <a-form-item label="刷取次数"><a-input-number v-model:value="editorState.settings.leyLineRunCount" :min="0" :precision="0" /></a-form-item>
              </div>
              <div class="subsection-heading"><strong>运行日期</strong><span>类型或国家留空时使用独立任务默认值</span></div>
              <div v-for="day in WEEKDAYS" :key="`ley-${day.key}`" class="leyline-row">
                <a-checkbox v-model:checked="editorState.settings[`leyLineRun${day.key[0].toUpperCase()}${day.key.slice(1)}`]">{{ day.label }}</a-checkbox>
                <a-select v-model:value="editorState.settings[`leyLine${day.key[0].toUpperCase()}${day.key.slice(1)}Type`]" allow-clear :options="leyLineTypeOptions" placeholder="类型" />
                <a-select v-model:value="editorState.settings[`leyLine${day.key[0].toUpperCase()}${day.key.slice(1)}Country`]" allow-clear :options="countryOptions" placeholder="国家" />
              </div>

              <!-- 通用参数与当前任务放在同一面板，随顶部保存按钮提交。 -->
              <div class="subsection-heading"><strong>通用参数</strong><span>所有一条龙共用；修改后点击顶部“保存”</span></div>
              <a-form layout="vertical" :disabled="taskSettingsLocked">
                <div class="field-grid three-columns">
                  <a-form-item label="类型"><a-select v-model:value="taskSettings.autoLeyLineOutcrop.leyLineOutcropType" allow-clear :options="leyLineTypeOptions" /></a-form-item>
                  <a-form-item label="地区"><a-select v-model:value="taskSettings.autoLeyLineOutcrop.country" allow-clear :options="countryOptions" /></a-form-item>
                  <a-form-item v-if="taskSettings.autoLeyLineOutcrop.resinUsage.mode === 'RunCount'" label="刷取次数"><a-input-number v-model:value="taskSettings.autoLeyLineOutcrop.resinUsage.runCount" :min="1" :precision="0" /></a-form-item>
                  <a-form-item label="次数取小值"><a-switch v-model:checked="taskSettings.autoLeyLineOutcrop.openModeCountMin" :disabled="taskSettings.autoLeyLineOutcrop.resinUsage.mode !== 'Exhaust'" /></a-form-item>
                  <a-form-item label="战斗队伍"><a-input v-model:value="taskSettings.autoLeyLineOutcrop.team" allow-clear /></a-form-item>
                  <a-form-item label="好感队伍"><a-input v-model:value="taskSettings.autoLeyLineOutcrop.friendshipTeam" allow-clear /></a-form-item>
                  <a-form-item label="战斗超时（秒）"><a-input-number v-model:value="taskSettings.autoLeyLineOutcrop.timeout" :min="0" :precision="0" /></a-form-item>
                  <a-form-item label="前往合成台"><a-switch v-model:checked="taskSettings.autoLeyLineOutcrop.isGoToSynthesizer" /></a-form-item>
                  <a-form-item label="奖励后扫描掉落"><a-switch v-model:checked="taskSettings.autoLeyLineOutcrop.scanDropsAfterRewardEnabled" /></a-form-item>
                  <a-form-item label="扫描时长（秒）"><a-input-number v-model:value="taskSettings.autoLeyLineOutcrop.scanDropsAfterRewardSeconds" :min="0" :precision="0" /></a-form-item>
                </div>
                <div class="subsection-heading"><strong>树脂使用</strong><span>默认使用指定次数模式</span></div>
                <div class="field-grid three-columns">
                  <a-form-item label="使用方式"><a-select v-model:value="taskSettings.autoLeyLineOutcrop.resinUsage.mode" :options="resinRunCountModeOptions" /></a-form-item>
                  <a-form-item v-if="taskSettings.autoLeyLineOutcrop.resinUsage.mode !== 'PerType'" label="允许须臾树脂"><a-switch v-model:checked="taskSettings.autoLeyLineOutcrop.resinUsage.allowed.transient" /></a-form-item>
                  <a-form-item v-if="taskSettings.autoLeyLineOutcrop.resinUsage.mode !== 'PerType'" label="允许脆弱树脂"><a-switch v-model:checked="taskSettings.autoLeyLineOutcrop.resinUsage.allowed.fragile" /></a-form-item>
                </div>
              </a-form>
            </a-collapse-panel>

            <!-- 使用现有详细设置布局编辑任务参数。 -->
            <a-collapse-panel key="artifact" header="圣遗物分解">
              <p class="panel-caption">所有一条龙共用，修改后点击顶部“保存”。</p>
              <a-form layout="vertical" :disabled="taskSettingsLocked">
                <div class="field-grid two-columns">
                  <a-form-item label="最高分解星级"><a-select v-model:value="taskSettings.artifactSalvage.maxArtifactStar" :options="artifactStarOptions" /></a-form-item>
                </div>
              </a-form>
            </a-collapse-panel>

            <a-collapse-panel key="daily" header="奖励与地区">
              <div class="field-grid two-columns">
                <a-form-item label="合成树脂地区"><a-select v-model:value="editorState.settings.craftingBenchCountry" :options="craftingCountryOptions" /></a-form-item>
                <a-form-item label="冒险者协会地区"><a-select v-model:value="editorState.settings.adventurersGuildCountry" :options="adventurersCountryOptions" /></a-form-item>
                <a-form-item label="好感队伍"><a-input v-model:value="editorState.settings.dailyRewardPartyName" allow-clear placeholder="领取每日奖励前切换的队伍" /></a-form-item>
                <a-form-item label="保留原粹树脂"><a-input-number v-model:value="editorState.settings.minResinToKeep" :min="0" :precision="0" /></a-form-item>
              </div>
            </a-collapse-panel>

            <a-collapse-panel key="pot" header="尘歌壶">
              <div class="field-grid two-columns">
                <a-form-item label="进壶方式"><a-select v-model:value="editorState.settings.sereniteaPotTpType" :options="potTypeOptions" /></a-form-item>
                <a-form-item label="购买日期">
                  <a-select v-model:value="potSchedule" :options="potScheduleOptions" />
                </a-form-item>
              </div>
              <a-form-item label="购买商品">
                <a-checkbox-group v-model:value="potObjects" :options="secretObjectOptions" />
              </a-form-item>
            </a-collapse-panel>

            <a-collapse-panel key="completion" header="完成后操作">
              <a-form-item label="一条龙结束后"><a-select v-model:value="editorState.settings.completionAction" :options="completionOptions" /></a-form-item>
            </a-collapse-panel>
          </a-collapse>
        </div>
        </component>
      </section>

      <div v-else-if="!loadingList" class="empty-config">
        <SettingOutlined />
        <h2>选择一个新版一条龙配置</h2>
        <p v-if="configItems.length">旧版文件需要先在 BGI 原生页面保存转换。</p>
        <p v-else>还没有配置文件，可以新建一个空白配置。</p>
        <a-button type="primary" @click="openCreateModal"><PlusOutlined /> 新建配置</a-button>
      </div>

      <div v-if="!designerMode" class="mobile-tabs">
        <a-segmented v-model:value="mobileTab" :options="[{ label: '任务流', value: 'tasks' }, { label: '详细设置', value: 'settings' }]" />
      </div>
    </div>

    <!-- 普通页与编排页复用配置组编辑器，组详情自行重读，保存不会重载外层一条龙草稿。 -->
    <FlowGroupEditor v-if="!designerMode && hasConfig" ref="groupEditor" list-first />

    <a-modal v-model:open="showAddTaskModal" title="添加任务" ok-text="添加" cancel-text="取消" @ok="addSelectedTasks">
      <a-checkbox-group v-model:value="selectedTaskNames" class="task-choice-list" :options="taskChoiceOptions" />
    </a-modal>

    <a-modal v-model:open="showCreateModal" title="新建一条龙配置" ok-text="创建" cancel-text="取消" :confirm-loading="saving" @ok="createConfig">
      <a-form layout="vertical"><a-form-item label="配置名称" required><a-input v-model:value="createName" maxlength="80" show-count placeholder="例如：每日材料" @press-enter="createConfig" /></a-form-item></a-form>
    </a-modal>

    <a-modal v-model:open="showRenameModal" title="重命名配置" ok-text="保存" cancel-text="取消" :confirm-loading="saving" @ok="renameConfig">
      <a-form layout="vertical"><a-form-item label="新名称" required><a-input v-model:value="renameName" maxlength="80" show-count @press-enter="renameConfig" /></a-form-item></a-form>
    </a-modal>

    <!-- 同时说明本次需要保存的独立文件，沿用一条龙的现有弹窗。 -->
    <a-modal :open="startDraftLabels.length > 0" title="启动前确认" :width="520" :mask-closable="false"
      @cancel="resolveStartDraft('cancel')">
      <p>以下内容有未保存修改：{{ startDraftLabels.join('、') }}。</p>
      <p>“保存并启动”会先保存以上内容；“运行已保存版”会保留草稿，使用磁盘上的配置。</p>
      <template #footer>
        <a-button @click="resolveStartDraft('cancel')">取消</a-button>
        <a-button @click="resolveStartDraft('saved')">运行已保存版</a-button>
        <a-button type="primary" @click="resolveStartDraft('save')">保存并启动</a-button>
      </template>
    </a-modal>

    <!-- 流程图只读取当前编辑器状态，关闭弹窗不会触发保存或重新加载。 -->
    <a-modal
      v-model:open="showFlowModal"
      class="one-dragon-flow-modal"
      :width="760"
      :footer="null"
      @cancel="closeFlowModal"
    >
      <!-- 流程图标题栏提供只读图片下载操作，导出内容来自当前编辑草稿。 -->
      <template #title>
        <div class="flow-modal-title">
          <span>一条龙流程图 · {{ editorState.name || '未命名配置' }}</span>
          <a-button
            size="small"
            type="primary"
            ghost
            :loading="flowExporting"
            :disabled="!tasks.length"
            title="下载流程图图片"
            @click.stop="downloadFlowImage"
          >
            <DownloadOutlined />
            下载图片
          </a-button>
        </div>
      </template>
      <div class="flow-modal-content">
        <!-- 弹窗摘要与任务列表共用实时草稿，确保未保存修改也能立即反映。 -->
        <div class="flow-modal-summary">
          <p class="panel-caption">按配置组顺序展示当前一条龙执行流程。</p>
          <div class="flow-summary-count"><strong>{{ tasks.length }}</strong><span>个步骤 · {{ enabledTaskCount }} 个启用</span></div>
        </div>

        <div v-if="tasks.length" class="flowchart">
          <template v-for="(task, index) in tasks" :key="`${task.id || 'task'}-${index}`">
            <!-- 每个节点展示任务顺序、类型、启用状态和起始标记。 -->
            <article
              class="flow-node"
              :class="{ 'is-disabled': !task.enabled, 'is-start': editorState.nextTaskId === task.id }"
            >
              <div class="flow-node-index">{{ String(index + 1).padStart(2, '0') }}</div>
              <div class="flow-node-body">
                <div class="flow-node-title">
                  <strong>{{ task.name || '未命名任务' }}</strong>
                  <a-tag :color="isBuiltInTask(task.name) ? 'blue' : 'default'">{{ isBuiltInTask(task.name) ? '内置' : '配置组' }}</a-tag>
                  <a-tag v-if="editorState.nextTaskId === task.id" color="processing">从此执行</a-tag>
                </div>
                <div class="flow-node-meta">
                  <span :class="task.enabled ? 'is-enabled' : 'is-disabled'">{{ task.enabled ? '已启用' : '已禁用' }}</span>
                </div>
                <!-- 配置组主节点内部展开脚本、地图追踪及其他项目，不改变主流程编号。 -->
                <div v-if="!isBuiltInTask(task.name)" class="flow-project-list" :class="{ 'is-parent-disabled': !task.enabled }">
                  <div v-if="['idle', 'loading'].includes(flowGroupState(task.name).status)" class="flow-project-placeholder">
                    <ReloadOutlined spin />
                    <span>正在读取配置组项目</span>
                  </div>
                  <div v-else-if="flowGroupState(task.name).status === 'error'" class="flow-project-placeholder is-error">
                    <span>配置组项目读取失败</span>
                  </div>
                  <div v-else-if="!flowGroupState(task.name).projects.length" class="flow-project-placeholder">
                    <span>暂无配置组项目</span>
                  </div>
                  <div v-else class="flow-project-items">
                    <!-- 与配置组详情共用文件中的执行顺序，并标注每个项目自己的启用状态。 -->
                    <template v-for="(project, projectIndex) in flowGroupState(task.name).projects" :key="project.key">
                      <div
                        class="flow-project-node"
                        :class="{ 'is-disabled': !task.enabled || !project.enabled }"
                      >
                        <div class="flow-project-content">
                          <div class="flow-project-title">
                            <strong>{{ project.name }}</strong>
                            <a-tag color="default">{{ project.typeLabel }}</a-tag>
                          </div>
                          <span class="flow-project-status">{{ project.statusText }}</span>
                        </div>
                      </div>
                      <!-- 相邻配置组项目之间用箭头表达组内实际执行顺序。 -->
                      <div v-if="projectIndex < flowGroupState(task.name).projects.length - 1" class="flow-project-arrow" aria-hidden="true">
                        <DownOutlined />
                      </div>
                    </template>
                  </div>
                </div>
              </div>
            </article>
            <!-- 相邻任务之间用箭头表示一条龙的线性执行顺序。 -->
            <div v-if="index < tasks.length - 1" class="flow-arrow" aria-hidden="true"><DownOutlined /></div>
          </template>
        </div>

        <!-- 没有配置组时仍保留清晰的空流程状态。 -->
        <div v-else class="flow-empty">
          <ApartmentOutlined />
          <strong>当前一条龙没有任务</strong>
          <span>关闭弹窗后可从任务流面板添加配置组。</span>
        </div>
      </div>
    </a-modal>

    <!-- 自动拾取设置弹框复用原有名单编辑状态，关闭时单独确认未保存修改。 -->
    <a-modal
      :open="showAutoPickModal"
      class="auto-pick-modal"
      title="自动拾取名单"
      :width="1120"
      :footer="null"
      :mask-closable="false"
      @cancel="closeAutoPickModal"
    >
      <div class="auto-pick-modal-content">
        <div class="auto-pick-modal-toolbar">
          <div>
            <p class="panel-caption">管理 BetterGI User 目录中的五份原生 TXT 名单。</p>
            <span v-if="autoPickDirty" class="dirty-state"><span></span>名单未保存</span>
          </div>
          <div class="auto-pick-actions">
            <a-button :disabled="autoPickLoading || autoPickSaving" title="复制自动拾取名单 JSON" @click="copyAutoPickJson">
              <CopyOutlined />
              复制 JSON
            </a-button>
            <a-button :disabled="autoPickLoading || autoPickSaving" title="导入自动拾取名单 JSON" @click="openAutoPickImportModal">
              <UploadOutlined />
              导入 JSON
            </a-button>
            <a-button :loading="autoPickLoading" :disabled="autoPickSaving" title="重新加载名单" @click="loadAutoPick()">
              <ReloadOutlined />
              重载
            </a-button>
            <a-button type="primary" :loading="autoPickSaving" :disabled="!autoPickDirty" title="保存名单" @click="saveAutoPick">
              <SaveOutlined />
              保存名单
            </a-button>
          </div>
        </div>

        <a-alert
          v-if="autoPickState.betterGIRunning || bgiRunning"
          class="auto-pick-runtime-alert"
          type="warning"
          show-icon
          message="BetterGI 正在运行"
          description="名单文件可以保存，但当前进程可能已经缓存旧名单；重启 BetterGI 或切换拾取模式后生效。"
        />

        <div class="auto-pick-settings">
          <a-form-item label="启用自动拾取">
            <a-switch v-model:checked="autoPickState.settings.enabled" checked-children="开" un-checked-children="关" />
          </a-form-item>
          <a-form-item label="拾取模式">
            <a-radio-group v-model:value="autoPickState.settings.mode" button-style="solid">
              <a-radio-button value="Blacklist">黑名单模式</a-radio-button>
              <a-radio-button value="Whitelist">白名单模式</a-radio-button>
            </a-radio-group>
          </a-form-item>
          <a-form-item label="黑名单优先拾取">
            <a-switch v-model:checked="autoPickState.settings.blacklistModePickEnabled" />
          </a-form-item>
          <a-form-item label="白名单排除项">
            <a-switch v-model:checked="autoPickState.settings.whitelistModeDoNotPickEnabled" />
          </a-form-item>
        </div>

        <div class="auto-pick-list-grid">
          <article
            v-for="definition in autoPickListDefinitions"
            :key="definition.key"
            class="auto-pick-list-card"
            :class="{ 'is-active': definition.mode === autoPickState.settings.mode }"
          >
            <div class="list-card-heading">
              <div>
                <h3>{{ definition.title }}</h3>
                <p>{{ definition.description }}</p>
              </div>
              <a-tag>{{ autoPickState.lists[definition.key].length }}</a-tag>
            </div>

            <div class="list-entry-form">
              <a-input
                v-model:value="autoPickDrafts[definition.key]"
                allow-clear
                placeholder="输入一项后添加"
                @press-enter="addAutoPickEntry(definition.key)"
              />
              <a-button type="primary" ghost title="添加名单项" @click="addAutoPickEntry(definition.key)">
                <PlusOutlined />
                添加
              </a-button>
            </div>

            <a-textarea
              v-model:value="autoPickPasteBuffers[definition.key]"
              class="list-paste-input"
              :auto-size="{ minRows: 2, maxRows: 5 }"
              placeholder="可粘贴多行，保存时会自动去空行、去首尾空白并去重"
            />
            <a-button type="link" class="paste-button" :disabled="!autoPickPasteBuffers[definition.key]?.trim()" @click="appendAutoPickPaste(definition.key)">
              <PlusOutlined />
              批量添加
            </a-button>

            <div v-if="autoPickState.lists[definition.key].length" class="auto-pick-entry-list">
              <div
                v-for="(entry, index) in autoPickState.lists[definition.key]"
                :key="`${definition.key}-${entry}-${index}`"
                class="auto-pick-entry"
                :class="{ dragging: autoPickDragging.key === definition.key && autoPickDragging.index === index }"
                draggable="true"
                @dragstart="startAutoPickDrag(definition.key, index)"
                @dragover.prevent
                @drop="dropAutoPick(definition.key, index)"
                @dragend="endAutoPickDrag"
              >
                <DragOutlined class="entry-drag-handle" title="拖动排序" />
                <span class="entry-text">{{ entry }}</span>
                <div class="entry-actions">
                  <a-button type="text" :disabled="index === 0" title="上移" @click="moveAutoPickEntry(definition.key, index, -1)"><UpOutlined /></a-button>
                  <a-button type="text" :disabled="index === autoPickState.lists[definition.key].length - 1" title="下移" @click="moveAutoPickEntry(definition.key, index, 1)"><DownOutlined /></a-button>
                  <a-button type="text" danger title="删除名单项" @click="removeAutoPickEntry(definition.key, index)"><DeleteOutlined /></a-button>
                </div>
              </div>
            </div>
            <div v-else class="auto-pick-empty">暂无名单项</div>
          </article>
        </div>

        <div class="auto-pick-modal-footer">
          <a-button @click="closeAutoPickModal">关闭</a-button>
        </div>
      </div>
    </a-modal>

    <!-- JSON 导入弹框只预览和校验数据，确认应用后才修改当前名单草稿。 -->
    <a-modal
      :open="showAutoPickImportModal"
      title="导入自动拾取名单 JSON"
      :width="760"
      :footer="null"
      :mask-closable="false"
      @cancel="closeAutoPickImportModal"
    >
      <div class="auto-pick-import-content">
        <p class="panel-caption">粘贴由“复制 JSON”生成的内容。导入只替换五类名单，不会改变当前拾取模式和开关。</p>
        <a-textarea
          v-model:value="autoPickImportText"
          class="auto-pick-import-textarea"
          :auto-size="{ minRows: 12, maxRows: 24 }"
          placeholder="粘贴 JSON 数据"
          @input="handleAutoPickImportTextChange"
        />
        <a-alert v-if="autoPickImportError" type="error" show-icon :message="autoPickImportError" />

        <div v-if="autoPickImportPreview" class="auto-pick-import-preview">
          <div class="auto-pick-import-summary">
            <strong>解析预览</strong>
            <span>共 {{ autoPickImportPreview.total }} 项</span>
          </div>
          <div v-for="item in autoPickImportPreview.items" :key="item.key" class="auto-pick-import-item">
            <div>
              <strong>{{ item.title }}</strong>
              <span>{{ item.count }} 项</span>
            </div>
            <p>{{ item.samples.length ? item.samples.join('、') : '暂无内容' }}</p>
          </div>
        </div>

        <div class="auto-pick-import-footer">
          <a-button @click="closeAutoPickImportModal">取消</a-button>
          <a-button type="primary" ghost :disabled="!autoPickImportText.trim()" @click="previewAutoPickImport">解析预览</a-button>
          <a-button type="primary" :disabled="!autoPickImportPreview" @click="applyAutoPickImport">应用导入</a-button>
        </div>
      </div>
    </a-modal>
  </main>
</template>

<script setup>
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { Drawer, Modal, message } from 'ant-design-vue'
import {
  ApartmentOutlined, ArrowLeftOutlined, ClearOutlined, CopyOutlined, DeleteOutlined, DownloadOutlined, DownOutlined,
  DragOutlined, EditOutlined, FlagOutlined, MenuOutlined, PlayCircleOutlined, PlusOutlined,
  ReloadOutlined, SaveOutlined, SettingOutlined, UpOutlined, UploadOutlined
} from '@ant-design/icons-vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { apiMethods } from '@/utils/api'
import FlowGroupEditor from '@/components/orchestration/FlowGroupEditor.vue' // 普通页直接在当前任务流内打开配置组。
import {
  buildSavePayload, cloneConfig, configsEqual, createDefaultConfig, makeTask,
  normalizeConfigResponse, validateConfig, WEEKDAYS, DEFAULT_BUILT_IN_TASKS, TRAINING_GUIDE_DOMAIN,
  buildWeeklyDomainUpdates, normalizeTalentRewardName, buildWeeklyCharacterOptions,
  createDefaultTaskSettings, normalizeTaskSettingsResponse, buildTaskSettingsPayload, validateTaskSettings // 任务参数沿用 BetterGI 全局配置并复用统一校验。
} from './bgiConfig.helpers.mjs'

// 自动拾取面板固定管理 BetterGI 当前版本实际读取的五份名单。
const AUTO_PICK_LIST_DEFINITIONS = [
  { key: 'blacklist', mode: 'Blacklist', title: '精确不拾取', description: '黑名单模式下精确匹配后跳过。' },
  { key: 'fuzzyBlacklist', mode: 'Blacklist', title: '模糊不拾取', description: '黑名单模式下按名称模糊匹配后跳过。' },
  { key: 'blacklistWhitelist', mode: 'Blacklist', title: '优先拾取', description: '黑名单模式下优先拾取的例外名单。' },
  { key: 'whitelistPick', mode: 'Whitelist', title: '基础拾取', description: '白名单模式下允许拾取的基础名单。' },
  { key: 'whitelistDoNotPick', mode: 'Whitelist', title: '排除项', description: '白名单模式下明确不拾取的名单。' }
]

// 暴露给模板的定义使用独立常量，避免模板直接依赖内部命名细节。
const autoPickListDefinitions = AUTO_PICK_LIST_DEFINITIONS

// 创建自动拾取编辑器的空状态，保证缺少文件时页面仍可编辑。
const createAutoPickState = () => ({
  settings: {
    enabled: true,
    mode: 'Whitelist',
    blacklistModePickEnabled: false,
    whitelistModeDoNotPickEnabled: true
  },
  lists: Object.fromEntries(AUTO_PICK_LIST_DEFINITIONS.map(definition => [definition.key, []])),
  betterGIRunning: false
})

// 深拷贝自动拾取状态，用于比较脏状态和保存后的快照。
const cloneAutoPickState = state => JSON.parse(JSON.stringify(state))

// 将服务端或粘贴输入统一为去空白、去空行、保留首次出现顺序的名单。
const normalizeAutoPickList = values => {
  const source = Array.isArray(values) ? values : String(values || '').split(/\r?\n/)
  const seen = new Set()
  const result = []
  for (const value of source) {
    const item = String(value ?? '').trim()
    if (!item || seen.has(item)) continue
    seen.add(item)
    result.push(item)
  }
  return result
}

const router = useRouter()
// 通过路由属性决定展示顺序画布还是原设置列表，直接访问编排页也可指定配置名称。
const route = useRoute()
const props = defineProps({ designerMode: Boolean })
const DragonFlowCanvas = defineAsyncComponent(() => import('@/components/orchestration/DragonFlowCanvas.vue'))
const designerCanvas = ref(null)
const groupEditor = ref(null) // 普通页的配置组弹层独立管理项目和组设置草稿。
const designerSettingsOpen = ref(false)
const panelByTask = {
  '合成树脂': 'daily', '自动秘境': 'domain', '自动首领讨伐': 'boss', '自动幽境危战': 'stygian',
  '自动地脉花': 'leyline', '领取每日奖励': 'daily', '领取尘歌壶奖励': 'pot'
}
const openDesignerSettings = taskName => {
  activePanels.value = panelByTask[taskName] ? [panelByTask[taskName]] : []
  designerSettingsOpen.value = true
}
const enterDesigner = () => router.push({ path: '/BgiFlow', query: originalName.value ? { name: originalName.value } : {} })
const configItems = ref([])
const currentName = ref('')
const originalName = ref('')
const editorState = ref(createDefaultConfig())
const savedSnapshot = ref(createDefaultConfig())
const revision = ref('')
const options = reactive({
  // null 表示正在读取，已经读完但没有对应条目的配置组单独显示统计不可用。
  scriptGroupCounts: null,
  builtInTasks: [...DEFAULT_BUILT_IN_TASKS], scriptGroups: [], combatStrategies: ['根据队伍自动选择'], domains: [], bosses: [], countries: [],
  craftingCountries: [], adventurersCountries: [], leyLineTypes: [], secretObjects: [], sereniteaPotTypes: [], completionActions: [], sundayRewardValues: [], characters: []
})
const loadingList = ref(false)
const loadingConfig = ref(false)
const saving = ref(false)
// 单独记录一条龙启动请求，避免连续点击重复启动。
const startingOneLong = ref(false)
const startDraftLabels = ref([])
let startDraftResolver
const showAddTaskModal = ref(false)
const showCreateModal = ref(false)
const showRenameModal = ref(false)
// 控制只读一条龙流程图弹窗的显示状态。
const showFlowModal = ref(false)
// 控制流程图图片生成状态，避免重复点击触发多个下载任务。
const flowExporting = ref(false)
// 按配置组名称保存流程图读取状态，避免单个配置组失败时影响其他节点。
const flowGroupStates = ref({})
let flowRequestSequence = 0
const showAutoPickModal = ref(false)
const showAutoPickImportModal = ref(false)
const selectedTaskNames = ref([])
const createName = ref('')
const renameName = ref('')
const draggingIndex = ref(null)
const mobileTab = ref('tasks')
// 自动秘境首先展示原生设置卡片，画布打开特定任务时仍由节点选择外层面板。
const activePanels = ref(['domain'])
const domainCards = [
  { key: 'daily', title: '每日秘境刷取配置', description: '每天使用同一套队伍和秘境设置。' },
  { key: 'training', title: '培养计划刷取设置', description: '秘境选择“自动选择 · 提升指南”时生效。' },
  { key: 'weekly', title: '每周秘境刷取配置', description: '按星期安排队伍、秘境和奖励。' }
]
// 默认行沿用一条龙已有字段，七个星期行各自保留覆盖值。
const weeklyDomainRows = [
  { key: 'default', label: '默认', partyKey: 'partyName', domainKey: 'domainName', rewardKey: 'sundayWeeklySelectedValue' },
  ...WEEKDAYS.map(({ key, label }) => ({
    key, label, partyKey: key + 'PartyName', domainKey: key + 'DomainName', rewardKey: key + 'SelectedValue'
  }))
]
// 折叠状态只存在于页面，允许同时展开多个卡片以核对每日与每周设置。
const expandedDomainCards = reactive(new Set(['training']))
const toggleDomainCard = key => {
  if (expandedDomainCards.has(key)) expandedDomainCards.delete(key)
  else expandedDomainCards.add(key)
}
const bgiRunning = ref(false)
const selectedWeeklyCharacter = ref('')
const characterAvatars = ref([]) // 保存当前账号的米游社角色面板缓存，用于展示三项天赋等级。
// 自动拾取名单与一条龙配置分开维护，避免保存其中一类设置时覆盖另一类修改。
const autoPickState = reactive(createAutoPickState())
const autoPickSavedSnapshot = ref(createAutoPickState())
const autoPickDrafts = reactive(Object.fromEntries(AUTO_PICK_LIST_DEFINITIONS.map(definition => [definition.key, ''])))
const autoPickPasteBuffers = reactive(Object.fromEntries(AUTO_PICK_LIST_DEFINITIONS.map(definition => [definition.key, ''])))
const autoPickLoading = ref(false)
const autoPickSaving = ref(false)
const autoPickDragging = reactive({ key: '', index: null })
const autoPickImportText = ref('')
const autoPickImportPreview = ref(null)
const autoPickImportError = ref('')
// 通用任务参数沿用 BetterGI 的全局配置，界面与一条龙设置共用顶部保存入口。
const taskSettings = reactive(createDefaultTaskSettings())
const taskSettingsSavedSnapshot = ref(createDefaultTaskSettings())
const taskSettingsRevision = ref('')
const taskSettingsLoading = ref(false)
const taskSettingsLoadError = ref('')
// 通用设置只允许在原生文件读取成功后修改，避免默认值覆盖用户原配置。
const taskSettingsLocked = computed(() => !hasConfig.value || saving.value || taskSettingsLoading.value || !!taskSettingsLoadError.value)
// 用实际刷取结果说明两种偏好，保存时沿用 BetterGI 的整数值。
const trainingRunPreferenceOptions = [
  { label: '适量刷取，预留合成天赋的额外产出', value: 0 },
  { label: '充分刷取，直到材料足够', value: 1 }
]
const trainingBudgetLocked = computed(() => taskSettingsLocked.value || !taskSettings.autoDomain.trainingGuideCalculateRunsEnabled)
const resinModeOptions = [
  { label: '刷至树脂耗尽', value: 'Exhaust' },
  { label: '指定领奖次数', value: 'RunCount' },
  { label: '按树脂分别指定', value: 'PerType' }
]
const resinPerTypeModeOptions = resinModeOptions.filter(option => option.value !== 'RunCount')
const bossResinModeOptions = resinModeOptions.filter(option => option.value !== 'PerType')
const resinRunCountModeOptions = resinModeOptions.filter(option => option.value !== 'PerType')
const stygianBossOptions = [1, 2, 3].map(value => ({ label: `首领 ${value}`, value }))
const artifactStarOptions = ['4', '3', '2', '1'].map(value => ({ label: `${value} 星及以下`, value }))
const resinTierOptions = [
  { label: '默认档位', value: 'Default' },
  { label: '仅 20 原粹树脂', value: 'Only20' },
  { label: '优先 40 原粹树脂', value: 'Prefer40' }
]

const tasks = computed(() => editorState.value.tasks)
const hasConfig = computed(() => Boolean(originalName.value))
const dirty = computed(() => !configsEqual(editorState.value, savedSnapshot.value))
// 页面离开和切换配置时统一检查所有未保存修改。
const autoPickDirty = computed(() => JSON.stringify(autoPickState) !== JSON.stringify(autoPickSavedSnapshot.value) ||
  AUTO_PICK_LIST_DEFINITIONS.some(definition => Boolean(autoPickDrafts[definition.key]?.trim() || autoPickPasteBuffers[definition.key]?.trim())))
// 导入只会替换名单数组，因此只在名单自身有未保存修改时提示覆盖确认。
const autoPickListsDirty = computed(() => AUTO_PICK_LIST_DEFINITIONS.some(definition => JSON.stringify(autoPickState.lists[definition.key]) !== JSON.stringify(autoPickSavedSnapshot.value.lists[definition.key])))
// 顶部保存按钮和未保存标记同时覆盖当前一条龙设置与 BetterGI 全局任务参数。
const taskSettingsDirty = computed(() => JSON.stringify(taskSettings) !== JSON.stringify(taskSettingsSavedSnapshot.value))
const configEditorDirty = computed(() => dirty.value || taskSettingsDirty.value)
const canSaveConfig = computed(() => hasConfig.value && currentName.value === originalName.value && configEditorDirty.value && !saving.value && !loadingList.value && !loadingConfig.value)
const hasUnsavedChanges = computed(() => configEditorDirty.value || autoPickDirty.value)
const canMutate = computed(() => hasConfig.value && !saving.value && !loadingList.value && !loadingConfig.value)
// 配置切换期间只允许启动名称与当前选择一致的已加载配置。
const canStartOneLong = computed(() => hasConfig.value && currentName.value === originalName.value && !loadingList.value && !loadingConfig.value && !saving.value && !autoPickLoading.value && !autoPickSaving.value && !startingOneLong.value)
const enabledTaskCount = computed(() => tasks.value.filter(task => task.enabled).length)
const unsupportedItems = computed(() => configItems.value.filter(item => !item.supported))
const configOptions = computed(() => configItems.value.map(item => ({
  value: item.name,
  label: item.supported ? item.name : `${item.name} · 需新版 BGI 转换`,
  disabled: !item.supported
})))
const characterOptions = computed(() => buildWeeklyCharacterOptions(options.characters, characterAvatars.value)) // 缓存加载后更新天赋标签，并保留角色选项的名称值和原有顺序。
const taskChoiceOptions = computed(() => {
  const builtIns = options.builtInTasks.map(name => ({ label: `${name} · 内置任务`, value: name }))
  const groups = options.scriptGroups.map(name => ({ label: `${name} · 配置组`, value: name }))
  return [...builtIns, ...groups.filter(group => !options.builtInTasks.includes(group.value))]
})
const countryOptions = computed(() => options.countries.map(value => ({ label: value, value })))
const craftingCountryOptions = computed(() => options.craftingCountries.map(value => ({ label: value, value })))
const adventurersCountryOptions = computed(() => options.adventurersCountries.map(value => ({ label: value, value })))
const leyLineTypeOptions = computed(() => options.leyLineTypes.map(value => ({ label: value, value })))
const potTypeOptions = computed(() => options.sereniteaPotTypes.map(value => ({ label: value, value })))
const completionOptions = computed(() => options.completionActions.map(value => ({ label: value || '无', value })))
const secretObjectOptions = computed(() => options.secretObjects.map(value => ({ label: value, value })))
const potScheduleOptions = [
  { label: '每天重复', value: '每天重复' },
  ...WEEKDAYS.map(day => ({ label: day.label, value: day.label }))
]

const potObjects = computed({
  get: () => {
    const values = editorState.value.settings.secretTreasureObjects || []
    return potScheduleOptions.some(option => option.value === values[0]) ? values.slice(1) : [...values]
  },
  set: value => {
    const schedule = potSchedule.value
    editorState.value.settings.secretTreasureObjects = schedule ? [schedule, ...value] : [...value]
  }
})
const potSchedule = computed({
  get: () => {
    const current = editorState.value.settings.secretTreasureObjects?.[0]
    return potScheduleOptions.some(option => option.value === current) ? current : '每天重复'
  },
  set: value => {
    const values = editorState.value.settings.secretTreasureObjects || []
    editorState.value.settings.secretTreasureObjects = [value, ...values.slice(1)]
  }
})

const selectOptionsWithCurrent = (values, current, formatter = value => value) => {
  const source = Array.isArray(values) ? values : []
  const items = source.map(value => ({ label: formatter(value), value }))
  if (current && !source.includes(current)) items.unshift({ label: `${current} · 当前值`, value: current })
  return items
}
// 主秘境可以按提升指南自动选择，备选秘境只列具体副本；两种下拉都可回显旧名称。
const domainOptions = (current, includeTrainingGuide = false) => {
  const items = options.domains.filter(domain => domain.name !== TRAINING_GUIDE_DOMAIN).map(domain => ({
    label: [domain.category, domain.country, domain.name].filter(Boolean).join(' · '),
    value: domain.name
  }))
  if (current && current !== TRAINING_GUIDE_DOMAIN && !items.some(item => item.value === current)) items.unshift({ label: `${current} · 当前值`, value: current })
  if (includeTrainingGuide) items.unshift({ label: '自动选择 · 提升指南', value: TRAINING_GUIDE_DOMAIN })
  return items
}
const findDomain = domainName => options.domains.find(item => item?.name === domainName)
const isArtifactDomain = domainName => findDomain(domainName)?.category === '圣遗物'
// 当天秘境为空时，按实际继承的默认秘境展示奖励选项，保留原配置里的奖励序号。
const effectiveWeeklyDomain = row => editorState.value.settings[row.domainKey] || editorState.value.settings.domainName
// 提升指南自行选奖，圣遗物秘境的掉落固定，只有其他来源需要选择奖励序号。
const canSelectDomainReward = domainName => domainName !== TRAINING_GUIDE_DOMAIN && !isArtifactDomain(domainName)
// 可用目标来自独立任务默认秘境的实际掉落，同一种材料只允许选择一次。
const domainTargetChoices = computed(() => findDomain(taskSettings.autoDomain.domainName)?.targetDrops || [])
const hasDomainTargets = computed(() => taskSettings.autoDomain.targetItems.length > 0)
const unusedDomainTargets = computed(() => {
  const selected = new Set(taskSettings.autoDomain.targetItems.map(target => target.itemName))
  return domainTargetChoices.value.filter(name => !selected.has(name))
})
const domainTargetOptions = current => {
  const names = domainTargetChoices.value.filter(name => name === current || unusedDomainTargets.value.includes(name))
  return selectOptionsWithCurrent(names, current)
}

// 用户主动更换独立秘境时，仅保留新秘境也会掉落的目标；载入配置不会触发筛选。
const changeTaskDomain = value => {
  const domainName = value || ''
  const domain = taskSettings.autoDomain
  if (domain.domainName === domainName) return
  domain.domainName = domainName
  const allowed = new Set(domainTargetChoices.value)
  domain.targetItems = domain.targetItems.filter(target => allowed.has(target.itemName))
}

// 空目标列表表示关闭；开启时以首个未选择的掉落和数量 1 创建一行。
const addDomainTarget = () => {
  const itemName = unusedDomainTargets.value[0]
  if (itemName) taskSettings.autoDomain.targetItems.push({ itemName, targetCount: 1 })
}
const toggleDomainTargets = enabled => {
  if (enabled && !hasDomainTargets.value) addDomainTarget()
  if (!enabled) taskSettings.autoDomain.targetItems = []
}
const strategyOptions = current => selectOptionsWithCurrent(options.combatStrategies, current)
const bossOptions = current => {
  const items = options.bosses.map(boss => ({
    label: boss.country ? `${boss.country} · ${boss.name}` : boss.name,
    value: boss.name
  }))
  if (current && !items.some(item => item.value === current)) items.unshift({ label: `${current} · 当前值`, value: current })
  return items
}
// 一条龙默认奖励写为“0”，独立任务和培养计划的默认奖励写为空字符串。
const rewardOptions = (current, domainName = '', defaultValue = '0') => {
  const domain = findDomain(domainName)
  if (domain?.category === '圣遗物') return [{ label: '默认', value: defaultValue }]

  const configuredValues = Array.isArray(options.sundayRewardValues) && options.sundayRewardValues.length
    ? options.sundayRewardValues
    : ['0', '1', '2', '3']
  const source = Array.isArray(domain?.rewards) && domain.rewards.length
    ? ['0', ...domain.rewards.map((_, index) => String(index + 1))]
    : configuredValues
  const items = source.map(rawValue => {
    const value = String(rawValue || '0')
    const reward = Number(value) > 0 ? domain?.rewards?.[Number(value) - 1] : ''
    if (value === '0') return { label: '默认', value: defaultValue }
    return { label: reward ? `${value} · ${normalizeTalentRewardName(reward)}` : value, value }
  })
  if (current && !items.some(item => item.value === String(current))) {
    items.unshift({ label: `${current} · 当前值`, value: String(current) })
  }
  return items
}

const handleDefaultDomainChange = domainName => {
  // 清除后的空字符串按原生格式保存，切换来源时保留已有的备用奖励序号。
  editorState.value.settings.domainName = domainName || ''
  if (!isArtifactDomain(domainName)) return
  editorState.value.settings.sundayEverySelectedValue = '0'
  editorState.value.settings.sundayWeeklySelectedValue = '0'
}

const handleWeeklyDomainChange = (dayKey, domainName) => {
  // 每天的提升指南标记独立保存，清空代表继承默认秘境。
  editorState.value.settings[`${dayKey}DomainName`] = domainName || ''
  if (isArtifactDomain(domainName)) editorState.value.settings[`${dayKey}SelectedValue`] = '0'
}

// 圣遗物秘境不选择特定掉落，读取旧配置时统一清除遗留奖励序号。
const normalizeArtifactDomainRewards = settings => {
  if (!settings) return
  if (isArtifactDomain(settings.domainName)) {
    settings.sundayEverySelectedValue = '0'
    settings.sundayWeeklySelectedValue = '0'
  }
  for (const day of WEEKDAYS) {
    if (isArtifactDomain(settings[`${day.key}DomainName`])) settings[`${day.key}SelectedValue`] = '0'
  }
}

// 统一去除任务名称两端空白，避免配置文件中的格式差异误判为配置组。
const isBuiltInTask = name => options.builtInTasks.includes(String(name || '').trim())
const errorCode = error => error?.error_code || error?.code || error?.response?.data?.error_code
const errorText = error => error?.message || error?.error || error?.response?.data?.error || '操作失败'

// 兼容后端统一 data 包装和直接返回业务对象两种响应形式。
const unwrapAutoPickResponse = response => {
  const outer = response?.data ?? response ?? {}
  return outer?.data && !outer.settings && !outer.lists ? outer.data : outer
}

// 从后端响应中读取名单，字段缺失时保留当前编辑器值，避免保存响应不带详情时清空页面。
const normalizeAutoPickResponse = (response, fallback = createAutoPickState()) => {
  const payload = unwrapAutoPickResponse(response)
  const settingsSource = payload?.settings || payload?.autoPickConfig || {}
  const listsSource = payload?.lists || {}
  const settingValue = (key, defaultValue) => Object.prototype.hasOwnProperty.call(settingsSource, key) ? settingsSource[key] : defaultValue
  const listValue = key => Object.prototype.hasOwnProperty.call(listsSource, key) ? normalizeAutoPickList(listsSource[key]) : [...(fallback.lists[key] || [])]
  const mode = String(settingValue('mode', fallback.settings.mode)).toLowerCase() === 'whitelist' ? 'Whitelist' : 'Blacklist'
  return {
    settings: {
      enabled: Boolean(settingValue('enabled', fallback.settings.enabled)),
      mode,
      blacklistModePickEnabled: Boolean(settingValue('blacklistModePickEnabled', fallback.settings.blacklistModePickEnabled)),
      whitelistModeDoNotPickEnabled: Boolean(settingValue('whitelistModeDoNotPickEnabled', fallback.settings.whitelistModeDoNotPickEnabled))
    },
    lists: Object.fromEntries(AUTO_PICK_LIST_DEFINITIONS.map(definition => [definition.key, listValue(definition.key)])),
    betterGIRunning: Boolean(payload?.betterGIRunning ?? payload?.bgiRunning ?? payload?.running ?? fallback.betterGIRunning)
  }
}

// 将读取或保存后的状态写入响应式对象，并同步干净快照。
const applyAutoPickState = state => {
  Object.assign(autoPickState.settings, state.settings)
  for (const definition of AUTO_PICK_LIST_DEFINITIONS) {
    autoPickState.lists[definition.key].splice(0, autoPickState.lists[definition.key].length, ...state.lists[definition.key])
    // 重新读取或保存成功后清空尚未提交的单行输入和批量粘贴缓存。
    autoPickDrafts[definition.key] = ''
    autoPickPasteBuffers[definition.key] = ''
  }
  autoPickState.betterGIRunning = state.betterGIRunning
  autoPickSavedSnapshot.value = cloneAutoPickState(autoPickState)
}

// 构建后端约定的 settings/lists 请求体，不附带运行状态等只读字段。
const buildAutoPickPayload = () => ({
  settings: { ...autoPickState.settings },
  lists: Object.fromEntries(AUTO_PICK_LIST_DEFINITIONS.map(definition => [definition.key, normalizeAutoPickList(autoPickState.lists[definition.key])]))
})

// 生成只包含五类名单的分享对象，不把本机模式和开关带给其他用户。
const buildAutoPickSharePayload = () => Object.fromEntries(
  AUTO_PICK_LIST_DEFINITIONS.map(definition => [definition.key, normalizeAutoPickList(autoPickState.lists[definition.key])])
)

// 复制格式化 JSON，方便直接粘贴到其他 ABGI 实例的导入框。
const copyAutoPickJson = async () => {
  const content = `${JSON.stringify(buildAutoPickSharePayload(), null, 2)}\n`
  try {
    await navigator.clipboard.writeText(content)
    message.success('自动拾取名单 JSON 已复制')
  } catch {
    message.error('复制失败，请检查浏览器剪贴板权限')
  }
}

// 判断导入节点是否为普通 JSON 对象。
const isAutoPickRecord = value => value && typeof value === 'object' && !Array.isArray(value)

// 解析并规范化导入名单，只读取五类名单字段并忽略其他附加字段。
const parseAutoPickImport = text => {
  let parsed
  try {
    parsed = JSON.parse(text)
  } catch {
    throw new Error('JSON 格式无效，请检查粘贴内容')
  }
  if (!isAutoPickRecord(parsed)) throw new Error('JSON 根节点必须是对象')

  const source = isAutoPickRecord(parsed.lists) ? parsed.lists : parsed
  const lists = {}
  for (const definition of AUTO_PICK_LIST_DEFINITIONS) {
    if (!Object.prototype.hasOwnProperty.call(source, definition.key)) {
      throw new Error(`缺少名单字段：${definition.title}`)
    }
    if (!Array.isArray(source[definition.key]) || source[definition.key].some(item => typeof item !== 'string')) {
      throw new Error(`${definition.title} 必须是字符串数组`)
    }
    lists[definition.key] = normalizeAutoPickList(source[definition.key])
  }

  const items = AUTO_PICK_LIST_DEFINITIONS.map(definition => ({
    key: definition.key,
    title: definition.title,
    count: lists[definition.key].length,
    samples: lists[definition.key].slice(0, 3)
  }))
  return {
    lists,
    items,
    total: items.reduce((sum, item) => sum + item.count, 0)
  }
}

// 打开导入弹框时清空上一次预览，避免旧解析结果误导当前操作。
const openAutoPickImportModal = () => {
  autoPickImportText.value = ''
  autoPickImportPreview.value = null
  autoPickImportError.value = ''
  showAutoPickImportModal.value = true
}

// 取消导入不会修改当前自动拾取名单草稿。
const closeAutoPickImportModal = () => {
  showAutoPickImportModal.value = false
}

// 用户继续编辑 JSON 时清除旧预览，避免应用过期的解析结果。
const handleAutoPickImportTextChange = () => {
  autoPickImportPreview.value = null
  autoPickImportError.value = ''
}

// 仅解析并展示预览，不写入当前编辑状态。
const previewAutoPickImport = () => {
  autoPickImportError.value = ''
  autoPickImportPreview.value = null
  try {
    autoPickImportPreview.value = parseAutoPickImport(autoPickImportText.value)
  } catch (error) {
    autoPickImportError.value = error?.message || '导入内容校验失败'
  }
}

// 应用导入结果时整体替换五类名单，模式和开关保持当前值。
const applyAutoPickImport = () => {
  const preview = autoPickImportPreview.value
  if (!preview) return

  const apply = () => {
    for (const definition of AUTO_PICK_LIST_DEFINITIONS) {
      const list = autoPickState.lists[definition.key]
      list.splice(0, list.length, ...preview.lists[definition.key])
    }
    showAutoPickImportModal.value = false
    message.success(`已导入 ${preview.total} 项自动拾取名单`)
  }

  if (!autoPickListsDirty.value) {
    apply()
    return
  }

  Modal.confirm({
    title: '覆盖当前未保存名单？',
    content: '当前自动拾取名单有未保存修改，应用导入会替换这些修改。',
    okText: '覆盖并应用',
    cancelText: '返回预览',
    onOk: apply
  })
}

// 打开自动拾取弹框，名单数据在页面进入时已并行加载。
const openAutoPickModal = () => {
  showAutoPickModal.value = true
}

// 关闭自动拾取弹框前确认是否放弃名单编辑。
const closeAutoPickModal = async () => {
  if (autoPickDirty.value && !(await confirmAutoPickDiscard())) return
  showAutoPickModal.value = false
}

// 读取 BetterGI 自动拾取配置和五份用户名单。
const loadAutoPick = async ({ silent = false } = {}) => {
  autoPickLoading.value = true
  try {
    const response = await apiMethods.getBgiAutoPick()
    const normalized = normalizeAutoPickResponse(response, cloneAutoPickState(autoPickState))
    applyAutoPickState(normalized)
  } catch (error) {
    if (!silent) message.warning(`读取自动拾取名单失败：${errorText(error)}`)
  } finally {
    autoPickLoading.value = false
  }
}

// 保存自动拾取名单；BetterGI 运行时允许直接写入，由面板提示缓存刷新方式。
const saveAutoPick = async () => {
  if (autoPickLoading.value || autoPickSaving.value || !autoPickDirty.value) return false
  autoPickSaving.value = true
  try {
    for (const definition of AUTO_PICK_LIST_DEFINITIONS) {
      // 保存并启动时一并提交仍留在输入框中的新行和粘贴项。
      const pending = [autoPickDrafts[definition.key], autoPickPasteBuffers[definition.key]]
        .flatMap(value => String(value || '').split(/\r?\n/))
      const normalized = normalizeAutoPickList([...autoPickState.lists[definition.key], ...pending])
      autoPickState.lists[definition.key].splice(0, autoPickState.lists[definition.key].length, ...normalized)
      autoPickDrafts[definition.key] = ''
      autoPickPasteBuffers[definition.key] = ''
    }
    const submitted = cloneAutoPickState(autoPickState)
    // 中文注释：把名单以外的输入缓存也纳入请求快照，避免响应清空请求期间的新草稿。
    const submittedDrafts = Object.fromEntries(AUTO_PICK_LIST_DEFINITIONS.map(definition => [definition.key, autoPickDrafts[definition.key]]))
    const submittedPasteBuffers = Object.fromEntries(AUTO_PICK_LIST_DEFINITIONS.map(definition => [definition.key, autoPickPasteBuffers[definition.key]]))
    const response = await apiMethods.saveBgiAutoPick(buildAutoPickPayload())
    if (!response?.success) throw new Error(response?.message || response?.error || '自动拾取保存响应无效')
    const normalized = normalizeAutoPickResponse(response, submitted)
    const draftsUnchanged = AUTO_PICK_LIST_DEFINITIONS.every(definition => autoPickDrafts[definition.key] === submittedDrafts[definition.key])
    const pasteBuffersUnchanged = AUTO_PICK_LIST_DEFINITIONS.every(definition => autoPickPasteBuffers[definition.key] === submittedPasteBuffers[definition.key])
    if (JSON.stringify(autoPickState) === JSON.stringify(submitted) && draftsUnchanged && pasteBuffersUnchanged) applyAutoPickState(normalized)
    else {
      // 中文注释：保存响应只更新基准版本，保留请求期间新改的名单、选项和输入缓存。
      autoPickState.betterGIRunning = normalized.betterGIRunning
      autoPickSavedSnapshot.value = cloneAutoPickState(normalized)
    }
    message.success('自动拾取名单已保存')
    return true
  } catch (error) {
    message.error(`保存自动拾取名单失败：${errorText(error)}`)
    return false
  } finally {
    autoPickSaving.value = false
  }
}

// 将 BetterGI 全局任务参数响应应用到页面草稿，保持嵌套树脂字段可编辑。
const applyTaskSettingsState = normalized => {
  Object.assign(taskSettings.autoFight, normalized.settings.autoFight)
  Object.assign(taskSettings.autoDomain, normalized.settings.autoDomain)
  Object.assign(taskSettings.autoDomain.resinUsage, normalized.settings.autoDomain.resinUsage)
  Object.assign(taskSettings.autoDomain.resinUsage.allowed, normalized.settings.autoDomain.resinUsage.allowed)
  Object.assign(taskSettings.autoDomain.resinUsage.counts, normalized.settings.autoDomain.resinUsage.counts)
  Object.assign(taskSettings.autoBoss, normalized.settings.autoBoss)
  Object.assign(taskSettings.autoBoss.resinUsage, normalized.settings.autoBoss.resinUsage)
  Object.assign(taskSettings.autoBoss.resinUsage.allowed, normalized.settings.autoBoss.resinUsage.allowed)
  Object.assign(taskSettings.autoBoss.resinUsage.counts, normalized.settings.autoBoss.resinUsage.counts)
  Object.assign(taskSettings.autoStygianOnslaught, normalized.settings.autoStygianOnslaught)
  Object.assign(taskSettings.autoStygianOnslaught.resinUsage, normalized.settings.autoStygianOnslaught.resinUsage)
  Object.assign(taskSettings.autoStygianOnslaught.resinUsage.allowed, normalized.settings.autoStygianOnslaught.resinUsage.allowed)
  Object.assign(taskSettings.autoStygianOnslaught.resinUsage.counts, normalized.settings.autoStygianOnslaught.resinUsage.counts)
  Object.assign(taskSettings.autoLeyLineOutcrop, normalized.settings.autoLeyLineOutcrop)
  Object.assign(taskSettings.autoLeyLineOutcrop.resinUsage, normalized.settings.autoLeyLineOutcrop.resinUsage)
  Object.assign(taskSettings.autoLeyLineOutcrop.resinUsage.allowed, normalized.settings.autoLeyLineOutcrop.resinUsage.allowed)
  Object.assign(taskSettings.autoLeyLineOutcrop.resinUsage.counts, normalized.settings.autoLeyLineOutcrop.resinUsage.counts)
  Object.assign(taskSettings.artifactSalvage, normalized.settings.artifactSalvage)
}

// 读取 BetterGI 原生 User/config.json 中的全局任务参数。
const loadTaskSettings = async ({ silent = false } = {}) => {
  taskSettingsLoading.value = true
  taskSettingsLoadError.value = ''
  try {
    const response = await apiMethods.getBgiTaskSettings()
    const normalized = normalizeTaskSettingsResponse(response)
    applyTaskSettingsState(normalized)
    taskSettingsSavedSnapshot.value = JSON.parse(JSON.stringify(normalized.settings))
    taskSettingsRevision.value = normalized.revision
    bgiRunning.value = normalized.betterGIRunning
  } catch (error) {
    taskSettingsLoadError.value = errorText(error)
    if (!silent) message.error(`读取 BetterGI 任务参数失败：${taskSettingsLoadError.value}`)
  } finally {
    taskSettingsLoading.value = false
  }
}

// 追加单行名单并即时去重，保留用户原有顺序。
const addAutoPickEntry = key => {
  const value = String(autoPickDrafts[key] || '').trim()
  if (!value) return
  const list = autoPickState.lists[key]
  const next = normalizeAutoPickList([...list, value])
  list.splice(0, list.length, ...next)
  autoPickDrafts[key] = ''
}

// 解析批量粘贴内容并追加到对应名单。
const appendAutoPickPaste = key => {
  const values = normalizeAutoPickList(autoPickPasteBuffers[key])
  if (!values.length) return
  const list = autoPickState.lists[key]
  list.splice(0, list.length, ...normalizeAutoPickList([...list, ...values]))
  autoPickPasteBuffers[key] = ''
}

// 删除、上下移动名单项，给拖动排序提供键盘和按钮替代操作。
const removeAutoPickEntry = (key, index) => { autoPickState.lists[key].splice(index, 1) }
const moveAutoPickEntry = (key, index, offset) => {
  const list = autoPickState.lists[key]
  const nextIndex = index + offset
  if (nextIndex < 0 || nextIndex >= list.length) return
  const [item] = list.splice(index, 1)
  list.splice(nextIndex, 0, item)
}

// 记录当前拖动项并在放置时保持名单顺序。
const startAutoPickDrag = (key, index) => {
  autoPickDragging.key = key
  autoPickDragging.index = index
}
const endAutoPickDrag = () => {
  autoPickDragging.key = ''
  autoPickDragging.index = null
}
const dropAutoPick = (key, index) => {
  if (autoPickDragging.key !== key || autoPickDragging.index === null || autoPickDragging.index === index) {
    endAutoPickDrag()
    return
  }
  const list = autoPickState.lists[key]
  const [item] = list.splice(autoPickDragging.index, 1)
  list.splice(index, 0, item)
  endAutoPickDrag()
}

const fillWeeklyDomainsByCharacter = () => {
  const characters = Array.isArray(options.characters) ? options.characters : []
  const character = characters.find(item => item?.name === selectedWeeklyCharacter.value)
  if (!character) {
    message.warning('请选择要养成的角色')
    return
  }

  const result = buildWeeklyDomainUpdates(character, options.domains)
  if (result.error) {
    message.warning(result.error)
    return
  }

  const settings = editorState.value.settings
  const dayLabels = Object.fromEntries(WEEKDAYS.map(day => [day.key, day.label]))
  const conflictDays = result.filledDays.filter(dayKey => {
    const domainKey = `${dayKey}DomainName`
    const rewardKey = `${dayKey}SelectedValue`
    const currentDomain = String(settings[domainKey] || '').trim()
    const currentReward = String(settings[rewardKey] || '0')
    return (currentDomain && currentDomain !== result.updates[domainKey]) ||
      (currentReward !== '0' && currentReward !== result.updates[rewardKey])
  })

  const applyUpdates = () => {
    Object.assign(settings, result.updates)
    message.success(`已按“${character.name}”填充 ${result.filledDays.length} 天秘境配置`)
    if (result.warnings.length) message.info(result.warnings[0])
  }

  if (!conflictDays.length) {
    applyUpdates()
    return
  }

  Modal.confirm({
    title: '覆盖已有每周秘境配置？',
    content: `${conflictDays.map(day => dayLabels[day] || day).join('、')} 已有不同配置。`,
    okText: '覆盖并填充',
    cancelText: '取消',
    onOk: applyUpdates
  })
}

const confirmDiscard = () => new Promise(resolve => {
  Modal.confirm({
    title: '放弃未保存修改？',
    content: '当前页面有未保存的一条龙配置、自动拾取名单或任务参数，继续操作会丢失这些修改。',
    okText: '放弃修改',
    cancelText: '继续编辑',
    onOk: () => resolve(true),
    onCancel: () => resolve(false)
  })
})

// 关闭自动拾取弹框前只检查名单编辑器，避免打断一条龙配置的独立编辑。
const confirmAutoPickDiscard = () => new Promise(resolve => {
  Modal.confirm({
    title: '放弃名单修改？',
    content: '自动拾取名单有未保存修改，关闭弹框会丢失这些修改。',
    okText: '放弃修改',
    cancelText: '继续编辑',
    onOk: () => resolve(true),
    onCancel: () => resolve(false)
  })
})

const runMutation = async request => {
  try {
    return await request(false)
  } catch (error) {
    if (errorCode(error) !== 'BGI_RUNNING_CONFIRM_REQUIRED') throw error
    const confirmed = await new Promise(resolve => {
      Modal.confirm({
        title: 'BetterGI 正在运行',
        content: '继续写入可能在 BetterGI 退出时被覆盖，确定继续吗？',
        okText: '继续写入',
        cancelText: '取消',
        onOk: () => resolve(true),
        onCancel: () => resolve(false)
      })
    })
    if (!confirmed) return null
    return request(true)
  }
}

// 连续保存配置组时，只有最新一轮读取才能更新节点上的数量。
let optionsRequest = 0
const loadOptions = async () => {
  const request = ++optionsRequest
  if (props.designerMode) options.scriptGroupCounts = null
  try {
    const response = await apiMethods.getBgiConfigOptions(props.designerMode)
    if (request !== optionsRequest) return
    const data = response?.data || {}
    Object.assign(options, data)
    if (props.designerMode) options.scriptGroupCounts = data.scriptGroupCounts || {}
  } catch (error) {
    if (request !== optionsRequest) return
    if (props.designerMode) options.scriptGroupCounts = {}
    message.warning(`读取 BGI 选项失败：${errorText(error)}`)
  }
}

const loadCharacterAvatars = async () => { // 独立读取米游社本地面板，使天赋查询不影响一条龙配置加载。
  try { // 单独处理面板缓存读取失败的情况。
    const response = await apiMethods.getMysCharacterInfo() // 复用米游社工具接口读取当前账号缓存，不触发远程面板更新。
    characterAvatars.value = response?.status === 'success' && Array.isArray(response?.data?.avatars) ? response.data.avatars : [] // 仅接收成功响应中的角色数组，其余情况显示未知等级。
  } catch { // 无缓存或请求失败时仍允许选择角色并自动填充。
    characterAvatars.value = [] // 清空面板数据，让三项缺失天赋统一显示问号。
  } // 结束缓存请求的异常处理。
} // 结束米游社角色面板加载方法。

const loadConfigList = async (preferredName = '') => {
  loadingList.value = true
  try {
    const response = await apiMethods.getBgiConfigAll()
    configItems.value = response?.data?.items || []
    bgiRunning.value = Boolean(response?.data?.betterGIRunning)
    const nextName = preferredName && configItems.value.some(item => item.name === preferredName && item.supported)
      ? preferredName
      : configItems.value.find(item => item.supported)?.name || ''
    if (nextName) await loadConfig(nextName)
    else resetEditor()
  } catch (error) {
    message.error(`读取配置列表失败：${errorText(error)}`)
  } finally {
    loadingList.value = false
  }
}

const loadConfig = async name => {
  if (!name) return
  loadingConfig.value = true
  try {
    const response = await apiMethods.findBgiConfig(name)
    const normalized = normalizeConfigResponse(response)
    normalizeArtifactDomainRewards(normalized.config.settings)
    editorState.value = normalized.config
    savedSnapshot.value = cloneConfig(normalized.config)
    revision.value = normalized.revision
    currentName.value = name
    originalName.value = name
    selectedWeeklyCharacter.value = ''
  } catch (error) {
    // 读取失败时让选择器重新指向仍显示的草稿，避免操作对象与标题不一致。
    currentName.value = originalName.value
    if (errorCode(error) === 'BGI_CONFIG_FORMAT_UNSUPPORTED') {
      message.info('该文件是旧格式，请先在新版 BGI 原生页面保存一次')
    } else {
      message.error(`读取配置失败：${errorText(error)}`)
    }
  } finally {
    loadingConfig.value = false
  }
}

const resetEditor = () => {
  if (showFlowModal.value) closeFlowModal()
  flowGroupStates.value = {}
  currentName.value = ''
  originalName.value = ''
  editorState.value = createDefaultConfig()
  savedSnapshot.value = createDefaultConfig()
  revision.value = ''
  selectedWeeklyCharacter.value = ''
}

const handleConfigChange = async nextName => {
  const previousName = originalName.value
  if (nextName === previousName) return
  if (hasUnsavedChanges.value && !(await confirmDiscard())) {
    currentName.value = previousName
    return
  }
  // 切换一条龙时关闭旧流程图，避免旧配置组详情短暂显示在新配置上。
  if (showFlowModal.value) closeFlowModal()
  // 切换一条龙配置时同时放弃未保存的自动拾取名单修改，保持提示与实际行为一致。
  if (autoPickDirty.value) await loadAutoPick({ silent: true })
  // 任务参数属于 BetterGI 全局设置，切换配置前丢弃页面上的未保存全局修改。
  if (taskSettingsDirty.value) await loadTaskSettings({ silent: true })
  await loadConfig(nextName)
}

// 顶部保存统一提交当前一条龙文件和 BetterGI 全局任务参数。
const saveConfig = async () => {
  if (!canSaveConfig.value) return false
  normalizeArtifactDomainRewards(editorState.value.settings)
  const configValidation = validateConfig(editorState.value)
  // 材料选择按当前掉落校验，未改动的旧目标允许原样保存。
  const taskValidation = validateTaskSettings(taskSettings, options.domains, taskSettingsSavedSnapshot.value.autoDomain)
  if (configValidation || taskValidation) {
    message.warning(configValidation || taskValidation)
    return false
  }

  // 固定本次提交内容，保存期间继续编辑的内容不会被响应覆盖。
  const configDirtyAtStart = dirty.value
  const taskDirtyAtStart = taskSettingsDirty.value
  const submittedConfig = cloneConfig(editorState.value)
  const submittedTaskSettings = JSON.parse(JSON.stringify(taskSettings))
  const configPayload = configDirtyAtStart ? buildSavePayload(originalName.value, submittedConfig, revision.value) : null
  const taskPayload = taskDirtyAtStart ? buildTaskSettingsPayload(submittedTaskSettings, taskSettingsRevision.value) : null
  let configSaved = !configPayload
  let taskSaved = !taskPayload
  let pendingLabel = ''
  const partialSaveText = () => {
    const saved = []
    if (configSaved && configPayload) saved.push('一条龙设置')
    if (taskSaved && taskPayload) saved.push('全局任务参数')
    return saved.length ? `${saved.join('、')}已保存；` : ''
  }

  saving.value = true
  try {
    // 两类文件共用一次运行确认；重试时跳过已经成功的请求，避免重复提交。
    const completed = await runMutation(async force => {
      if (configPayload && !configSaved) {
        pendingLabel = '一条龙设置'
        const response = await apiMethods.saveBgiConfig({ ...configPayload, force })
        if (!response?.success || !response?.data?.config || !response?.data?.revision) throw new Error(response?.message || '一条龙保存响应无效')
        const normalized = normalizeConfigResponse(response)
        if (configsEqual(editorState.value, submittedConfig)) editorState.value = normalized.config
        savedSnapshot.value = cloneConfig(normalized.config)
        revision.value = normalized.revision
        configSaved = true
      }
      if (taskPayload && !taskSaved) {
        pendingLabel = '全局任务参数'
        const response = await apiMethods.saveBgiTaskSettings({ ...taskPayload, force })
        if (!response?.success || !response?.data?.settings || !response?.data?.revision) throw new Error(response?.message || '全局任务参数保存响应无效')
        const normalized = normalizeTaskSettingsResponse(response)
        if (JSON.stringify(taskSettings) === JSON.stringify(submittedTaskSettings)) applyTaskSettingsState(normalized)
        taskSettingsSavedSnapshot.value = JSON.parse(JSON.stringify(normalized.settings))
        taskSettingsRevision.value = normalized.revision
        taskSaved = true
      }
      return true
    })
    if (!completed) {
      if (partialSaveText()) message.warning(`${partialSaveText()}其余修改仍未保存。`)
      return false
    }
    message.success('配置已保存')
    // 服务端已返回写入后的草稿和版本；普通保存不改变配置名单，无需再次覆盖编辑器。
    return true
  } catch (error) {
    const prefix = partialSaveText()
    if (errorCode(error) === 'BGI_CONFIG_CONFLICT') {
      message.error(`${prefix}${pendingLabel || '配置'}已被其他进程修改，请重新加载后再保存`)
    } else {
      message.error(`${prefix}${pendingLabel || '配置'}保存失败：${errorText(error)}`)
    }
    return false
  } finally {
    saving.value = false
  }
}

// 关闭弹窗和取消同义，返回选择而不触碰任何草稿。
const resolveStartDraft = choice => {
  startDraftLabels.value = []
  const resolve = startDraftResolver
  startDraftResolver = undefined
  resolve?.(choice)
}

// 复用原保存、运行中确认及冲突校验，任一失败均不发送启动请求。
const startCurrentOneLong = async () => {
  if (!canStartOneLong.value) return
  const name = originalName.value
  startingOneLong.value = true
  try {
    if (hasUnsavedChanges.value) {
      const saveConfigDraft = configEditorDirty.value
      const saveAutoPickDraft = autoPickDirty.value
      const choice = await new Promise(resolve => {
        startDraftResolver = resolve
        startDraftLabels.value = [
          dirty.value && '一条龙配置',
          taskSettingsDirty.value && '全局任务参数',
          saveAutoPickDraft && '自动拾取名单'
        ].filter(Boolean)
      })
      if (choice === 'cancel' || name !== originalName.value || name !== currentName.value) return
      if (choice === 'save') {
        if (saveConfigDraft && configEditorDirty.value && !(await saveConfig())) return
        if (saveAutoPickDraft && autoPickDirty.value && !(await saveAutoPick())) return
        if (hasUnsavedChanges.value) {
          message.warning('保存期间有新修改，草稿已保留，本次未启动')
          return
        }
      }
    }
    if (name !== originalName.value || name !== currentName.value || loadingList.value || loadingConfig.value || saving.value || autoPickLoading.value || autoPickSaving.value) return
    const response = await apiMethods.startOneLong(name)
    if (response?.status !== 'success') throw new Error(response?.error || response?.msg || '启动失败')
    bgiRunning.value = true
    message.success(`已启动一条龙：${name}`)
  } catch (error) {
    message.error(`启动一条龙失败：${errorText(error)}`)
  } finally {
    startingOneLong.value = false
  }
}

const openCreateModal = () => {
  createName.value = ''
  showCreateModal.value = true
}

const createConfig = async () => {
  if (saving.value) return
  const name = createName.value.trim()
  if (!name) {
    message.warning('请输入配置名称')
    return
  }
  // 创建成功会切换到新文件，先保留用户取消和继续编辑原草稿的机会。
  saving.value = true
  try {
    if (hasUnsavedChanges.value && !(await confirmDiscard())) return
    const response = await runMutation(force => apiMethods.createBgiConfig({ name, force }))
    if (!response) return
    showCreateModal.value = false
    message.success('一条龙配置已创建')
    await refreshSharedDrafts()
    await loadConfigList(name)
  } catch (error) {
    message.error(`创建失败：${errorText(error)}`)
  } finally {
    saving.value = false
  }
}

const openRenameModal = () => {
  renameName.value = originalName.value
  showRenameModal.value = true
}

const renameConfig = async () => {
  if (saving.value) return
  const newName = renameName.value.trim()
  if (!newName || newName === originalName.value) {
    showRenameModal.value = false
    return
  }
  saving.value = true
  try {
    const response = await runMutation(force => apiMethods.renameBgiConfig({ name: originalName.value, newName, revision: revision.value, force }))
    if (!response) return
    showRenameModal.value = false
    message.success('一条龙配置已重命名')
    // 按同次改名得到的版本继续编辑，保留任务顺序、设置和未保存的节点。
    configItems.value = configItems.value.map(item => item.name === originalName.value ? { ...item, name: newName } : item)
    originalName.value = currentName.value = newName
    savedSnapshot.value.name = editorState.value.name = newName
    revision.value = response.data.revision
  } catch (error) {
    message.error(`重命名失败：${errorText(error)}`)
  } finally {
    saving.value = false
  }
}

const deleteConfig = async () => {
  if (!canMutate.value) return
  saving.value = true
  try {
    const response = await runMutation(force => apiMethods.deleteBgiConfig({ name: originalName.value, revision: revision.value, force }))
    if (!response) return
    message.success('一条龙配置已删除')
    resetEditor()
    await loadConfigList()
  } catch (error) {
    message.error(`删除失败：${errorText(error)}`)
  } finally {
    saving.value = false
  }
}

// BetterGI 按项目数组顺序执行，流程图与组详情采用相同顺序和启用判定。
const normalizeFlowProjects = projects => (Array.isArray(projects) ? projects : [])
  .map((project, originalIndex) => {
    const enabled = project?.status === 'Enabled'
    const type = String(project?.type || '').trim()
    return {
      key: `${String(project?.name || project?.folderName || 'project')}-${originalIndex}`,
      name: String(project?.name || project?.folderName || '未命名项目'),
      typeLabel: ({ Javascript: '脚本', Pathing: '地图追踪', Shell: 'Shell 命令', KeyMouse: '键鼠脚本' })[type] || type || '项目',
      enabled,
      statusText: enabled ? '已启用' : '已停用'
    }
  })

// 模板统一通过该方法读取配置组状态，缺少详情时显示加载占位而不是误判为空。
const flowGroupState = groupName => {
  const normalizedName = String(groupName || '').trim()
  return flowGroupStates.value[normalizedName] || { status: 'idle', projects: [], error: '' }
}

// 收集当前编辑草稿中需要读取详情的配置组名称，并去除重复项目引用。
const flowGroupNames = () => Array.from(new Set(
  tasks.value
    .filter(task => String(task?.name || '').trim() && !isBuiltInTask(task.name))
    .map(task => String(task.name).trim())
))

// 并行读取所有配置组详情，单个请求失败时保留该配置组的主节点和错误占位。
const loadFlowGroupDetails = async () => {
  const requestSequence = ++flowRequestSequence
  const names = flowGroupNames()
  flowGroupStates.value = Object.fromEntries(names.map(name => [name, { status: 'loading', projects: [], error: '' }]))
  if (!names.length) return

  const results = await Promise.allSettled(names.map(name => apiMethods.getGroupDetail(name)))
  if (requestSequence !== flowRequestSequence || !showFlowModal.value) return

  const nextStates = {}
  results.forEach((result, index) => {
    const name = names[index]
    if (result.status === 'fulfilled' && result.value?.status === 'success') {
      nextStates[name] = { status: 'success', projects: normalizeFlowProjects(result.value.projects), error: '' }
      return
    }
    nextStates[name] = { status: 'error', projects: [], error: result.reason?.error || result.reason?.message || '配置组项目读取失败' }
  })
  flowGroupStates.value = nextStates
}

// 关闭流程图时使尚未完成的详情请求失效，避免旧配置覆盖下一次打开内容。
const closeFlowModal = () => {
  showFlowModal.value = false
  flowRequestSequence += 1
}

// 打开流程图时直接使用当前编辑草稿，避免请求后端覆盖页面上的未保存修改。
const openFlowModal = () => {
  if (!hasConfig.value) return
  showFlowModal.value = true
  void loadFlowGroupDetails()
}

// 在画布上绘制圆角矩形，供流程图节点、项目节点和状态标签复用。
const drawFlowCanvasRoundRect = (context, x, y, width, height, radius) => {
  const safeRadius = Math.min(radius, width / 2, height / 2)
  context.beginPath()
  context.moveTo(x + safeRadius, y)
  context.lineTo(x + width - safeRadius, y)
  context.quadraticCurveTo(x + width, y, x + width, y + safeRadius)
  context.lineTo(x + width, y + height - safeRadius)
  context.quadraticCurveTo(x + width, y + height, x + width - safeRadius, y + height)
  context.lineTo(x + safeRadius, y + height)
  context.quadraticCurveTo(x, y + height, x, y + height - safeRadius)
  context.lineTo(x, y + safeRadius)
  context.quadraticCurveTo(x, y, x + safeRadius, y)
  context.closePath()
}

// 按画布实际宽度拆分中英文混合文本，保证长配置组名称不会超出节点边界。
const wrapFlowCanvasText = (context, value, maxWidth) => {
  const text = String(value ?? '')
  if (!text) return ['']
  const lines = []
  let currentLine = ''
  for (const character of text) {
    if (character === '\n') {
      lines.push(currentLine || ' ')
      currentLine = ''
      continue
    }
    const nextLine = currentLine + character
    if (currentLine && context.measureText(nextLine).width > maxWidth) {
      lines.push(currentLine)
      currentLine = character
    } else {
      currentLine = nextLine
    }
  }
  if (currentLine || !lines.length) lines.push(currentLine || ' ')
  return lines
}

// 绘制流程图中的状态标签，并返回标签宽度供同一行继续排版。
const drawFlowCanvasPill = (context, text, x, y, colors) => {
  context.font = '600 12px Arial, "Microsoft YaHei", sans-serif'
  const width = context.measureText(text).width + 20
  const height = 24
  drawFlowCanvasRoundRect(context, x, y, width, height, 8)
  context.fillStyle = colors.background
  context.fill()
  context.strokeStyle = colors.border || colors.background
  context.lineWidth = 1
  context.stroke()
  context.fillStyle = colors.text
  context.textBaseline = 'middle'
  context.fillText(text, x + 10, y + height / 2)
  return width
}

// 绘制带箭头尖端的纵向连接线，主流程和配置组子流程共用同一套视觉语义。
const drawFlowCanvasArrow = (context, x, startY, endY, color) => {
  if (endY <= startY) return
  context.strokeStyle = color
  context.fillStyle = color
  context.lineWidth = 3
  context.beginPath()
  context.moveTo(x, startY)
  context.lineTo(x, endY - 9)
  context.stroke()
  context.beginPath()
  context.moveTo(x - 7, endY - 11)
  context.lineTo(x + 7, endY - 11)
  context.lineTo(x, endY)
  context.closePath()
  context.fill()
}

// 根据当前编辑草稿计算所有节点高度，导出时完整包含滚动区域内的配置组项目。
const buildFlowCanvasLayouts = (context, canvasWidth) => {
  const horizontalPadding = 70
  const nodeWidth = canvasWidth - horizontalPadding * 2
  const layouts = tasks.value.map((task, index) => {
    context.font = '700 20px Arial, "Microsoft YaHei", sans-serif'
    const titleLines = wrapFlowCanvasText(context, task.name || '未命名任务', nodeWidth - 180)
    const builtIn = isBuiltInTask(task.name)
    const state = builtIn ? null : flowGroupState(task.name)
    let projectLayouts = []
    let projectSectionHeight = 0

    if (!builtIn) {
      if (state.status === 'success' && state.projects.length) {
        projectLayouts = state.projects.map(project => {
          context.font = '600 15px Arial, "Microsoft YaHei", sans-serif'
          const nameLines = wrapFlowCanvasText(context, project.name, nodeWidth - 336)
          return { project, nameLines, height: Math.max(46, 42 + nameLines.length * 19) }
        })
        projectSectionHeight = 34 + projectLayouts.reduce((total, item) => total + item.height, 0) + Math.max(0, projectLayouts.length - 1) * 24
      } else {
        projectSectionHeight = 64
      }
    }

    const headerHeight = 76 + titleLines.length * 26
    return {
      task,
      index,
      builtIn,
      state,
      titleLines,
      projectLayouts,
      height: Math.max(108, headerHeight + projectSectionHeight)
    }
  })
  const totalHeight = 142 + layouts.reduce((total, layout) => total + layout.height, 0) + Math.max(0, layouts.length - 1) * 48
  return { horizontalPadding, nodeWidth, layouts, totalHeight }
}

// 将流程图节点、配置组项目及其顺序箭头绘制到高分辨率画布中。
const renderFlowCanvas = () => {
  const canvasWidth = 1200
  const scale = 2
  const measurementCanvas = document.createElement('canvas')
  const measurementContext = measurementCanvas.getContext('2d')
  const layout = buildFlowCanvasLayouts(measurementContext, canvasWidth)
  const canvas = document.createElement('canvas')
  canvas.width = canvasWidth * scale
  canvas.height = layout.totalHeight * scale
  const context = canvas.getContext('2d')
  context.scale(scale, scale)
  context.textBaseline = 'top'
  context.fillStyle = '#fff8fc'
  context.fillRect(0, 0, canvasWidth, layout.totalHeight)
  context.strokeStyle = '#ffd0e4'
  context.lineWidth = 2
  drawFlowCanvasRoundRect(context, 18, 18, canvasWidth - 36, layout.totalHeight - 36, 24)
  context.stroke()

  // 绘制图片标题和当前编辑草稿的任务统计。
  context.fillStyle = '#4d3543'
  context.font = '700 28px Arial, "Microsoft YaHei", sans-serif'
  context.fillText(`一条龙流程图 · ${editorState.value.name || '未命名配置'}`, 70, 54)
  context.fillStyle = '#8d7783'
  context.font = '500 15px Arial, "Microsoft YaHei", sans-serif'
  context.fillText(`共 ${tasks.value.length} 个步骤 · ${enabledTaskCount.value} 个启用`, 70, 94)

  let currentY = 132
  layout.layouts.forEach((item, itemIndex) => {
    const { task, builtIn, state, titleLines, projectLayouts, height } = item
    const x = layout.horizontalPadding
    const disabled = !task.enabled
    const nodeBorder = disabled ? '#d8d2d6' : '#ffd0e4'
    const nodeBackground = disabled ? '#f7f5f6' : '#ffffff'
    drawFlowCanvasRoundRect(context, x, currentY, layout.nodeWidth, height, 18)
    context.fillStyle = nodeBackground
    context.fill()
    context.strokeStyle = nodeBorder
    context.lineWidth = 2
    context.stroke()

    // 绘制主流程编号圆点和任务标题。
    const indexX = x + 36
    const indexY = currentY + 36
    context.beginPath()
    context.arc(indexX, indexY, 22, 0, Math.PI * 2)
    context.fillStyle = disabled ? '#efebed' : '#fff8fc'
    context.fill()
    context.strokeStyle = disabled ? '#aaa1a7' : '#f4519d'
    context.lineWidth = 3
    context.stroke()
    context.fillStyle = disabled ? '#80747b' : '#c83c79'
    context.font = '700 13px Arial, "Microsoft YaHei", sans-serif'
    context.textAlign = 'center'
    context.textBaseline = 'middle'
    context.fillText(String(item.index + 1).padStart(2, '0'), indexX, indexY)
    context.textAlign = 'left'
    context.textBaseline = 'top'
    context.fillStyle = disabled ? '#786d74' : '#3e2c37'
    context.font = '700 20px Arial, "Microsoft YaHei", sans-serif'
    titleLines.forEach((line, lineIndex) => context.fillText(line, x + 72, currentY + 20 + lineIndex * 26))

    // 绘制任务类型、启用状态和起始标记。
    let pillX = x + 72
    const pillY = currentY + 28 + titleLines.length * 26
    pillX += drawFlowCanvasPill(context, builtIn ? '内置' : '配置组', pillX, pillY, builtIn
      ? { background: '#e6f4ff', border: '#91caff', text: '#1677ff' }
      : { background: '#fff0f7', border: '#ffc4df', text: '#c83c79' }) + 8
    pillX += drawFlowCanvasPill(context, disabled ? '已禁用' : '已启用', pillX, pillY, disabled
      ? { background: '#efebed', border: '#d8d2d6', text: '#80747b' }
      : { background: '#edf9f1', border: '#b7e3c5', text: '#3c9a68' }) + 8
    if (editorState.value.nextTaskId === task.id) {
      drawFlowCanvasPill(context, '从此执行', pillX, pillY, { background: '#e6f4ff', border: '#91caff', text: '#1677ff' })
    }

    if (!builtIn) {
      // 绘制配置组项目区域，项目箭头只连接相邻项目且不会改变主步骤编号。
      const projectStartY = currentY + 76 + titleLines.length * 26
      context.setLineDash([5, 5])
      context.strokeStyle = '#f0b4d1'
      context.lineWidth = 1
      context.beginPath()
      context.moveTo(x + 72, projectStartY)
      context.lineTo(x + layout.nodeWidth - 24, projectStartY)
      context.stroke()
      context.setLineDash([])
      context.fillStyle = '#8d7783'
      context.font = '600 12px Arial, "Microsoft YaHei", sans-serif'
      context.fillText('配置组项目', x + 72, projectStartY + 10)

      if (state.status === 'success' && projectLayouts.length) {
        let projectY = projectStartY + 30
        projectLayouts.forEach((projectLayout, projectIndex) => {
          const project = projectLayout.project
          const projectDisabled = disabled || !project.enabled
          const projectX = x + 72
          const projectWidth = layout.nodeWidth - 96
          drawFlowCanvasRoundRect(context, projectX, projectY, projectWidth, projectLayout.height, 10)
          context.fillStyle = projectDisabled ? '#f2eff1' : '#fff8fc'
          context.fill()
          context.strokeStyle = projectDisabled ? '#b9afb5' : '#ffc4df'
          context.lineWidth = 1.5
          context.stroke()
          context.fillStyle = projectDisabled ? '#786d74' : '#604b58'
          context.font = '600 15px Arial, "Microsoft YaHei", sans-serif'
          projectLayout.nameLines.forEach((line, lineIndex) => context.fillText(line, projectX + 14, projectY + 12 + lineIndex * 19))
          const projectPillY = projectY + projectLayout.height - 30
          let projectPillX = projectX + projectWidth - 210
          projectPillX += drawFlowCanvasPill(context, project.typeLabel, projectPillX, projectPillY, { background: '#ffffff', border: '#e4c9d6', text: '#77596a' }) + 6
          drawFlowCanvasPill(context, project.statusText, projectPillX, projectPillY, projectDisabled
            ? { background: '#efebed', border: '#d8d2d6', text: '#80747b' }
            : { background: '#edf9f1', border: '#b7e3c5', text: '#3c9a68' })
          if (projectIndex < projectLayouts.length - 1) {
            drawFlowCanvasArrow(context, projectX + projectWidth / 2, projectY + projectLayout.height + 3, projectY + projectLayout.height + 23, projectDisabled ? '#aaa1a7' : '#f4519d')
          }
          projectY += projectLayout.height + 24
        })
      } else {
        const placeholder = state.status === 'error' ? '配置组项目读取失败' : state.status === 'success' ? '暂无配置组项目' : '正在读取配置组项目'
        context.fillStyle = state.status === 'error' ? '#b97183' : '#8d7783'
        context.font = '500 13px Arial, "Microsoft YaHei", sans-serif'
        context.fillText(placeholder, x + 72, projectStartY + 38)
      }
    }

    currentY += height
    if (itemIndex < layout.layouts.length - 1) {
      // 主流程箭头连接相邻任务节点，保持与弹窗内的纵向流程一致。
      drawFlowCanvasArrow(context, canvasWidth / 2, currentY + 4, currentY + 42, '#f4519d')
      currentY += 48
    }
  })
  return canvas
}

// 将画布编码为 PNG 并触发浏览器下载，文件名沿用当前一条龙配置名称。
const downloadFlowImage = async () => {
  if (flowExporting.value || !tasks.value.length) return
  flowExporting.value = true
  try {
    const canvas = renderFlowCanvas()
    const blob = await new Promise(resolve => canvas.toBlob(resolve, 'image/png'))
    if (!blob) throw new Error('图片编码失败')
    const safeName = String(editorState.value.name || '一条龙流程图').replace(/[\\/:*?"<>|]/g, '_').trim() || '一条龙流程图'
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `${safeName}-流程图.png`
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
    message.success('流程图图片已下载')
  } catch (error) {
    message.error(`下载流程图失败：${error?.message || '请稍后重试'}`)
  } finally {
    flowExporting.value = false
  }
}

// 当前编辑草稿增删或重排配置组时，流程图打开状态同步刷新对应详情。
watch(() => flowGroupNames().join('\u0000'), () => {
  if (showFlowModal.value) void loadFlowGroupDetails()
})

const openAddTaskModal = () => {
  selectedTaskNames.value = []
  showAddTaskModal.value = true
}

const addSelectedTasks = () => {
  for (const name of selectedTaskNames.value) editorState.value.tasks.push(makeTask(name))
  showAddTaskModal.value = false
  selectedTaskNames.value = []
}

const copyTask = index => {
  const copy = makeTask(tasks.value[index].name, tasks.value[index].enabled)
  editorState.value.tasks.splice(index + 1, 0, copy)
}

const removeTask = index => {
  const removed = tasks.value[index]
  editorState.value.tasks.splice(index, 1)
  if (editorState.value.nextTaskId === removed.id) editorState.value.nextTaskId = ''
}

const moveTask = (index, offset) => {
  const nextIndex = index + offset
  if (nextIndex < 0 || nextIndex >= tasks.value.length) return
  const list = editorState.value.tasks
  const [item] = list.splice(index, 1)
  list.splice(nextIndex, 0, item)
}

const toggleNextTask = task => {
  if (editorState.value.nextTaskId === task.id) {
    editorState.value.nextTaskId = ''
    return
  }
  if (!task.enabled) {
    message.warning('请先开启这个任务，再设置从此执行')
    return
  }
  editorState.value.nextTaskId = task.id
}

const clearNextTask = () => { editorState.value.nextTaskId = '' }
const onDragStart = index => { draggingIndex.value = index }
const onDragEnd = () => { draggingIndex.value = null }
const onDrop = index => {
  const from = draggingIndex.value
  if (from === null || from === index) return onDragEnd()
  const list = editorState.value.tasks
  const [item] = list.splice(from, 1)
  list.splice(index, 0, item)
  onDragEnd()
}

// 用户确认放弃后才重置全局参数和名单编辑器。
const refreshSharedDrafts = async () => {
  await Promise.all([
    taskSettingsDirty.value && loadTaskSettings({ silent: true }),
    autoPickDirty.value && loadAutoPick({ silent: true })
  ])
}

// 冲突和读取失败后可在当前页重载原生文件，取消时完整保留当前草稿。
const reloadDesigner = async () => {
  if (hasUnsavedChanges.value && !(await confirmDiscard())) return
  await Promise.all([loadConfigList(originalName.value), loadOptions(), loadTaskSettings({ silent: true })])
}
const goHome = () => router.push('/')

// 浏览器后退、返回首页和路由跳转均遵循相同的草稿保护。
onBeforeRouteLeave(async () => {
  if (saving.value || autoPickSaving.value || startingOneLong.value || startDraftLabels.value.length) return false
  // 普通页离开时先处理打开的配置组，随后再检查外层一条龙的草稿。
  if (groupEditor.value && !(await groupEditor.value.canLeave())) return false
  if (designerCanvas.value && !(await designerCanvas.value.canLeave())) return false
  return !hasUnsavedChanges.value || await confirmDiscard()
})

watch(() => editorState.value.settings.autoBossSpecifyRunCount, enabled => {
  if (!enabled) {
    editorState.value.settings.autoBossUseTransientResin = false
    editorState.value.settings.autoBossUseFragileResin = false
  }
})

const beforeUnload = event => {
  // 浏览器刷新和关闭也保护当前打开的配置组与资源正文。
  if (!hasUnsavedChanges.value && !designerCanvas.value?.hasUnsavedChanges) return
  event.preventDefault()
  event.returnValue = ''
}

onMounted(async () => {
  window.addEventListener('beforeunload', beforeUnload)
  // 编排页无需读取自动拾取名单，保留任务设置面板使用的选项和角色面板。
  await Promise.all([loadOptions(), loadConfigList(String(route.query.name || '')), loadTaskSettings(), loadCharacterAvatars(), !props.designerMode && loadAutoPick()])
})

// 卸载时释放启动确认以及浏览器监听。
onBeforeUnmount(() => {
  resolveStartDraft('cancel')
  window.removeEventListener('beforeunload', beforeUnload)
})
</script>

<style scoped>
@import '@fontsource/outfit/400.css';
@import '@fontsource/outfit/600.css';

.bgi-config-page {
  --ink: #3f3540;
  --muted: #9b7189;
  --line: #ffd0e4;
  --surface: #ffffff;
  --canvas: #fff0f7;
  --pink: #f4519d;
  --pink-dark: #e73f8e;
  --pink-soft: #fff5fa;
  --pink-border: #ffb6d7;
  min-height: 100vh;
  position: relative;
  overflow: hidden;
  background-color: var(--canvas);
  background-image: repeating-linear-gradient(90deg, rgba(255, 255, 255, .28) 0, rgba(255, 255, 255, .28) 42px, rgba(250, 164, 204, .12) 42px, rgba(250, 164, 204, .12) 45px);
  color: var(--ink);
  font-family: 'Outfit', 'PingFang SC', 'Microsoft YaHei', sans-serif;
}

.bgi-config-page::before {
  content: '';
  position: fixed;
  inset: 0 3.5%;
  z-index: 0;
  border-right: 2px solid rgba(244, 81, 157, .28);
  border-left: 2px solid rgba(244, 81, 157, .28);
  pointer-events: none;
}

.page-shell { position: relative; z-index: 1; max-width: 1480px; margin: 0 auto; padding: 28px 36px 54px; }
.page-toolbar { display: flex; justify-content: space-between; align-items: center; gap: 24px; margin-bottom: 22px; }
.toolbar-heading, .toolbar-actions, .panel-heading, .task-toolbar, .task-title-line, .task-actions { display: flex; align-items: center; }
.toolbar-heading { gap: 12px; }
.back-button { width: 38px; height: 38px; color: var(--pink); }
.eyebrow { display: block; margin-bottom: 5px; color: var(--pink-dark); font-size: 12px; font-weight: 700; letter-spacing: .08em; }
.section-kicker { display: inline-block; padding: 7px 15px; color: #fff; background: var(--pink); border-radius: 12px; font-size: 14px; font-weight: 700; letter-spacing: 0; box-shadow: 0 4px 10px rgba(244, 81, 157, .16); }
h1, h2 { margin: 0; font-weight: 700; letter-spacing: 0; }
h1 { display: inline-flex; padding: 8px 20px; color: #fff; background: var(--pink); border-radius: 15px; font-size: 28px; line-height: 1.15; box-shadow: 0 5px 14px rgba(244, 81, 157, .2); }
h2 { font-size: 23px; }
.toolbar-actions { flex-wrap: wrap; justify-content: flex-end; gap: 8px; }
.config-picker { width: 240px; }
.runtime-alert, .format-alert { margin-bottom: 16px; background: rgba(255, 255, 255, .92); border-color: var(--pink-border); }
.auto-pick-launcher { display: flex; align-items: center; justify-content: space-between; gap: 18px; margin-bottom: 20px; padding: 16px 20px; background: var(--surface); border: 2px solid var(--pink-border); border-radius: 18px; box-shadow: 0 8px 18px rgba(231, 63, 142, .08); }
.auto-pick-launcher > div { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
.auto-pick-launcher strong { color: var(--pink-dark); font-size: 17px; }
.auto-pick-launcher > div > span { color: var(--muted); font-size: 12px; }
.auto-pick-launcher :deep(.ant-tag) { margin-left: 8px; }
.auto-pick-modal-content { max-height: calc(100vh - 190px); overflow-y: auto; padding: 2px 2px 0; }
.auto-pick-modal :deep(.ant-modal-body) { padding: 20px 24px 16px; }
.auto-pick-modal-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 18px; padding-bottom: 16px; border-bottom: 2px solid var(--pink-soft); }
.auto-pick-modal-toolbar .panel-caption { margin: 0 0 5px; }
.auto-pick-modal-footer { display: flex; justify-content: flex-end; padding-top: 16px; border-top: 2px solid var(--pink-soft); }
.panel-caption { margin: 5px 0 0; color: var(--muted); font-size: 13px; }
.auto-pick-actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; justify-content: flex-end; }
.auto-pick-runtime-alert { margin: 0 24px 16px; background: #fffaf0; border-color: #f0c36d; }
.auto-pick-settings { display: grid; grid-template-columns: minmax(140px, .8fr) minmax(250px, 1.3fr) repeat(2, minmax(150px, 1fr)); gap: 14px 18px; padding: 0 24px 20px; border-bottom: 2px solid var(--pink-soft); }
.auto-pick-settings :deep(.ant-form-item) { margin-bottom: 0; }
.auto-pick-list-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; padding: 20px 24px 24px; }
.auto-pick-modal-content .auto-pick-settings { padding-inline: 0; }
.auto-pick-modal-content .auto-pick-list-grid { padding-inline: 0; }
.auto-pick-import-content { display: flex; flex-direction: column; gap: 14px; }
.auto-pick-import-textarea { font-family: Consolas, 'Courier New', monospace; font-size: 12px; }
.auto-pick-import-preview { display: flex; flex-direction: column; gap: 8px; padding: 14px; border: 1px solid var(--pink-border); border-radius: 12px; background: var(--pink-soft); }
.auto-pick-import-summary { display: flex; align-items: baseline; justify-content: space-between; color: var(--pink-dark); }
.auto-pick-import-summary span { color: var(--muted); font-size: 12px; }
.auto-pick-import-item { padding: 8px 10px; border: 1px solid #ffe0ed; border-radius: 9px; background: #fff; }
.auto-pick-import-item > div { display: flex; justify-content: space-between; gap: 12px; }
.auto-pick-import-item > div span { color: var(--muted); font-size: 12px; }
.auto-pick-import-item p { margin: 4px 0 0; color: var(--muted); font-size: 12px; overflow-wrap: anywhere; }
.auto-pick-import-footer { display: flex; justify-content: flex-end; gap: 8px; padding-top: 4px; }
.auto-pick-list-card { min-width: 0; padding: 16px; border: 2px solid #ffe0ed; border-radius: 16px; background: #fff; transition: border-color .2s, box-shadow .2s; }
.auto-pick-list-card.is-active { border-color: var(--pink); box-shadow: 0 5px 12px rgba(244, 81, 157, .08); }
.list-card-heading { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; margin-bottom: 12px; }
.list-card-heading h3 { margin: 0; color: var(--pink-dark); font-size: 16px; }
.list-card-heading p { margin: 4px 0 0; color: var(--muted); font-size: 12px; line-height: 1.45; }
.list-card-heading :deep(.ant-tag) { flex: 0 0 auto; margin: 0; color: var(--pink-dark); background: var(--pink-soft); border-color: var(--pink-border); }
.list-entry-form { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 8px; }
.list-paste-input { margin-top: 10px; }
.paste-button { height: auto; padding: 5px 0; color: var(--pink-dark); }
.auto-pick-entry-list { display: flex; flex-direction: column; gap: 7px; margin-top: 8px; max-height: 260px; overflow-y: auto; }
.auto-pick-entry { display: flex; align-items: center; gap: 8px; min-height: 36px; padding: 5px 7px; border: 1px solid #ffe0ed; border-radius: 10px; background: #fff8fc; transition: opacity .2s, border-color .2s; }
.auto-pick-entry:hover { border-color: var(--pink); }
.auto-pick-entry.dragging { opacity: .45; }
.entry-drag-handle { flex: 0 0 auto; color: #dda0bd; cursor: grab; }
.entry-text { flex: 1; min-width: 0; overflow-wrap: anywhere; color: var(--ink); font-size: 13px; }
.entry-actions { display: flex; flex: 0 0 auto; align-items: center; }
.entry-actions .ant-btn { width: 28px; height: 28px; padding: 0; color: #c283a4; }
.entry-actions .ant-btn:hover { color: var(--pink); }
.auto-pick-empty { padding: 16px 0 4px; color: var(--muted); font-size: 12px; text-align: center; }
.editor-grid { display: grid; grid-template-columns: minmax(360px, 0.82fr) minmax(0, 1.6fr); gap: 20px; align-items: start; }
.task-panel, .settings-panel { background: var(--surface); border: 2px solid var(--pink-border); border-radius: 24px; min-width: 0; box-shadow: 0 10px 24px rgba(231, 63, 142, .1); }
.task-panel { position: sticky; top: 18px; overflow: hidden; }
.panel-heading { justify-content: space-between; padding: 22px 24px 18px; border-bottom: 2px solid var(--pink-soft); }
.settings-heading { border-bottom: 0; }
.task-count { color: var(--muted); font-size: 13px; font-weight: 600; }
.task-count strong { color: var(--pink); font-size: 25px; margin-right: 4px; }
.task-toolbar { gap: 8px; padding: 14px 22px; border-bottom: 2px solid var(--pink-soft); }
.task-list { padding: 14px 18px 22px; }
.task-row { position: relative; display: flex; align-items: center; gap: 10px; min-height: 74px; margin-bottom: 12px; padding: 12px 12px 12px 0; border: 2px solid #ffe0ed; border-radius: 18px; background: #fff; box-shadow: 0 5px 12px rgba(244, 81, 157, .07); transition: background .2s, border-color .2s, opacity .2s, transform .2s; }
.task-row:last-child { margin-bottom: 0; }
.task-row:hover, .task-row.is-next { border-color: var(--pink); background: #fff8fc; transform: translateY(-1px); }
.task-row.dragging { opacity: .45; }
.route-marker { position: relative; display: flex; flex-direction: column; align-items: center; justify-content: center; width: 42px; align-self: stretch; }
.route-marker::before { content: ''; position: absolute; top: -13px; bottom: -13px; width: 2px; background: #ffc4df; }
.task-row:first-child .route-marker::before { top: 50%; }
.task-row:last-child .route-marker::before { bottom: 50%; }
.route-dot { position: relative; z-index: 1; width: 11px; height: 11px; border: 3px solid var(--pink); border-radius: 50%; background: var(--surface); }
.is-next .route-dot { background: var(--pink); box-shadow: 0 0 0 4px var(--pink-soft); }
.route-index { margin-top: 5px; color: #c58ca8; font-size: 10px; font-weight: 700; }
.drag-handle { color: #dda0bd; cursor: grab; }
/* 给任务名称和标签预留五个汉字的宽度，避免窄面板中每行只显示一个字。 */
.task-main { flex: 1; min-width: min(5em, 100%); }
.task-title-line { flex-wrap: wrap; gap: 5px; }
/* 任务名称随可用宽度换行，连续的英文或数字也能完整显示。 */
.task-title-line strong { max-width: 100%; white-space: normal; overflow-wrap: anywhere; }
/* 组名作为独立按钮支持键盘和触屏；长名称在任务栏内换行。 */
.group-name-button { max-width: 100%; padding: 3px 0; border: 0; background: transparent; color: var(--ink); font: inherit; font-weight: 700; text-align: left; overflow-wrap: anywhere; text-decoration: underline; text-decoration-color: var(--pink-border); text-underline-offset: 3px; cursor: pointer; }
.group-name-button:hover, .group-name-button:focus-visible { color: var(--pink-dark); text-decoration-color: currentColor; }
.group-name-button:focus-visible { outline: 2px solid currentColor; outline-offset: 2px; }
.group-name-button:disabled { color: var(--muted); cursor: default; }
/* 横向空间不足时，开关和操作按钮组分行显示。 */
.task-controls { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 8px; }
.task-actions { gap: 0; }
.task-actions .ant-btn { color: #c283a4; padding-inline: 6px; }
.task-actions .ant-btn:hover, .task-actions .next-action { color: var(--pink); }
.empty-tasks, .empty-config { display: flex; flex-direction: column; align-items: center; justify-content: center; color: var(--muted); text-align: center; }
.empty-tasks { min-height: 300px; gap: 8px; padding: 24px; }
.empty-tasks > .anticon { color: var(--pink); font-size: 28px; }
.empty-tasks strong { color: var(--ink); font-size: 16px; }
.empty-tasks span, .empty-config p { margin: 0; font-size: 13px; }
.empty-config { min-height: 58vh; gap: 10px; padding: 48px 24px; border: 2px solid var(--pink-border); border-radius: 24px; background: #fff; box-shadow: 0 10px 24px rgba(231, 63, 142, .1); }
.empty-config > .anticon { color: var(--pink); font-size: 40px; }
.empty-config h2 { font-size: 20px; }
.dirty-state { color: #c77935; font-size: 12px; }
.dirty-state span { display: inline-block; width: 7px; height: 7px; margin-right: 5px; border-radius: 50%; background: #e5a044; }
.settings-panel :deep(.ant-collapse) { border-top: 2px solid var(--pink-soft); border-radius: 0 0 22px 22px; }
.settings-panel :deep(.ant-collapse-header) { padding: 18px 24px !important; color: var(--pink-dark); font-size: 17px; font-weight: 700; }
.settings-panel :deep(.ant-collapse-content-box) { padding: 0 24px 24px !important; }
.field-grid { display: grid; gap: 14px 18px; }
.two-columns { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.three-columns { grid-template-columns: repeat(3, minmax(0, 1fr)); }
.field-grid :deep(.ant-form-item), .settings-panel :deep(.ant-form-item) { margin-bottom: 0; }
.subsection-heading { display: flex; align-items: baseline; justify-content: space-between; gap: 16px; padding: 10px 0 12px; color: var(--pink-dark); }
.subsection-heading span { color: var(--muted); font-size: 12px; }
/* 秘境卡片的折叠按钮和刷取模式开关各自独立，窄屏时标题说明可换行。 */
.domain-cards { display: grid; gap: 10px; margin-bottom: 12px; }
.domain-card { min-width: 0; border: 1px solid var(--pink-border); border-radius: 14px; }
.domain-card-heading { display: flex; align-items: center; gap: 12px; padding-right: 16px; }
.domain-card-trigger { display: flex; align-items: center; gap: 10px; flex: 1; min-width: 0; padding: 14px 16px; border: 0; border-radius: 14px; background: transparent; color: var(--pink-dark); font: inherit; text-align: left; cursor: pointer; }
.domain-card-trigger:focus-visible { outline: 2px solid var(--pink); outline-offset: -2px; }
.domain-card-arrow { flex-shrink: 0; font-size: 12px; transform: rotate(-90deg); }
.domain-card-arrow.expanded { transform: rotate(0); }
.domain-card-trigger small, .domain-calculation-row small { display: block; margin-top: 3px; color: var(--muted); font-size: 12px; line-height: 1.5; }
.domain-card-body { padding: 16px; border-top: 1px solid var(--pink-border); }
.domain-calculation-row { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding-bottom: 14px; margin-bottom: 14px; border-bottom: 1px solid var(--pink-border); }
.weekday-grid { display: grid; grid-template-columns: 56px minmax(120px, 1fr) minmax(170px, 1.5fr) minmax(112px, .7fr); gap: 8px; align-items: center; padding: 6px 0; }
.weekday-header { color: var(--pink-dark); font-size: 12px; font-weight: 700; }
/* 每周填表辅助入口默认收起，展开后再挑选养成角色。 */
.weekly-domain-hint { margin: 0 0 8px; color: var(--muted); font-size: 13px; }
.weekly-fill-tool { margin-top: 12px; }
.weekly-fill-tool summary { width: fit-content; color: var(--pink-dark); cursor: pointer; }
.weekly-fill-actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 8px; }
.weekly-fill-actions :deep(.ant-select) { flex: 1 1 160px; min-width: 0; }
.domain-target-list { display: grid; gap: 10px; margin: 12px 0; }
.domain-target-row { display: grid; grid-template-columns: minmax(0, 2fr) minmax(70px, 1fr) auto; align-items: end; gap: 8px; }
.domain-target-row :deep(.ant-input-number) { width: 100%; }
/* 独立任务设置保持为轻量二级入口，展开后只显示当前页签的全局参数。 */
.domain-extra-settings { margin-top: 12px; }
.domain-extra-settings > summary { width: fit-content; padding: 6px 0; color: var(--pink-dark); font-size: 14px; font-weight: 600; cursor: pointer; }
.domain-extra-settings > summary:focus-visible { outline: 2px solid var(--pink); outline-offset: 3px; border-radius: 2px; }
.domain-extra-settings > .ant-form { padding: 4px 0 8px; }
.domain-extra-note { margin: 0 0 12px; color: var(--muted); font-size: 13px; }
.leyline-row { display: grid; grid-template-columns: 100px minmax(150px, 1fr) minmax(150px, 1fr); gap: 10px; align-items: center; padding: 6px 0; }
.mobile-tabs { display: none; }
.modal-intro { color: var(--muted); font-size: 13px; }
.task-choice-list { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }

/* 一条龙流程图使用只读纵向节点和箭头，保持与当前任务数组相同的执行顺序。 */
.one-dragon-flow-modal :deep(.ant-modal-body) { padding: 20px 24px 24px; }
.flow-modal-title { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding-right: 22px; }
.flow-modal-content { max-height: calc(100vh - 190px); overflow-y: auto; }
.flow-modal-summary { display: flex; align-items: baseline; justify-content: space-between; gap: 16px; padding-bottom: 16px; border-bottom: 2px solid var(--pink-soft); }
.flow-modal-summary .panel-caption { margin: 0; }
.flow-summary-count { display: flex; align-items: baseline; flex: 0 0 auto; gap: 6px; color: var(--muted); font-size: 13px; font-weight: 600; }
.flow-summary-count strong { color: var(--pink); font-size: 26px; }
.flowchart { display: flex; flex-direction: column; align-items: center; padding: 20px 0 8px; }
.flow-node { display: flex; width: min(100%, 560px); min-height: 84px; align-items: center; gap: 14px; padding: 14px 18px 14px 14px; border: 2px solid #ffd0e4; border-radius: 18px; background: #fff; box-shadow: 0 7px 18px rgba(231, 63, 142, .09); transition: border-color .2s, background .2s, opacity .2s; }
.flow-node.is-start { border-color: var(--pink); background: #fff8fc; box-shadow: 0 0 0 4px var(--pink-soft), 0 7px 18px rgba(231, 63, 142, .12); }
.flow-node.is-disabled { border-color: #d8d2d6; background: #f7f5f6; opacity: .72; box-shadow: 0 4px 12px rgba(81, 62, 73, .06); }
.flow-node-index { display: grid; flex: 0 0 42px; width: 42px; height: 42px; place-items: center; border: 3px solid var(--pink); border-radius: 50%; color: var(--pink-dark); background: #fff; font-size: 12px; font-weight: 700; }
.flow-node.is-disabled .flow-node-index { border-color: #aaa1a7; color: #80747b; background: #efebed; }
.flow-node-body { flex: 1; min-width: 0; }
.flow-node-title { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
.flow-node-title strong { min-width: 0; color: var(--ink); font-size: 16px; overflow-wrap: anywhere; }
.flow-node.is-disabled .flow-node-title strong { color: #786d74; }
.flow-node-meta { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; margin-top: 8px; color: var(--muted); font-size: 11px; }
.flow-node-meta .is-enabled { color: #3c9a68; font-weight: 700; }
.flow-node-meta .is-disabled { color: #8b7f86; font-weight: 700; }
.flow-arrow { display: grid; width: 34px; height: 38px; place-items: center; color: var(--pink); }
.flow-arrow :deep(.anticon) { font-size: 19px; }
/* 配置组项目使用缩进子列表，视觉上归属于主节点且不占用主流程编号。 */
.flow-project-list { display: flex; flex-direction: column; gap: 6px; margin-top: 12px; padding: 10px 0 0 14px; border-top: 1px dashed #f0b4d1; }
.flow-project-list.is-parent-disabled { opacity: .72; }
.flow-project-items { display: flex; flex-direction: column; gap: 6px; }
.flow-project-node { position: relative; display: flex; min-width: 0; align-items: center; padding: 8px 10px; border-left: 2px solid #ffc4df; border-radius: 0 10px 10px 0; background: #fff8fc; }
.flow-project-node::before { content: ''; position: absolute; left: -2px; top: 50%; width: 10px; border-top: 2px solid #ffc4df; }
.flow-project-node.is-disabled { border-left-color: #b9afb5; background: #f2eff1; opacity: .72; }
.flow-project-node.is-disabled::before { border-top-color: #b9afb5; }
/* 组内项目箭头只连接相邻子节点，末尾项目不会渲染多余箭头。 */
.flow-project-arrow { display: grid; align-self: center; width: 26px; height: 26px; place-items: center; color: var(--pink); }
.flow-project-arrow :deep(.anticon) { font-size: 15px; }
.flow-project-content { display: flex; min-width: 0; flex: 1; align-items: center; justify-content: space-between; gap: 10px; }
.flow-project-title { display: flex; min-width: 0; align-items: center; flex-wrap: wrap; gap: 5px; }
.flow-project-title strong { min-width: 0; color: #604b58; font-size: 13px; overflow-wrap: anywhere; }
.flow-project-status { flex: 0 0 auto; color: #3c9a68; font-size: 10px; font-weight: 700; }
.flow-project-node.is-disabled .flow-project-status { color: #8b7f86; }
.flow-project-placeholder { display: flex; align-items: center; gap: 6px; min-height: 28px; color: var(--muted); font-size: 11px; }
.flow-project-placeholder.is-error { color: #b97183; }
.flow-empty { display: flex; min-height: 260px; flex-direction: column; align-items: center; justify-content: center; gap: 8px; color: var(--muted); text-align: center; }
.flow-empty > .anticon { color: var(--pink); font-size: 38px; }
.flow-empty strong { color: var(--ink); font-size: 17px; }
.flow-empty span { font-size: 13px; }

.bgi-config-page :deep(.ant-btn) { border-radius: 14px; border-color: var(--pink-border); color: var(--pink-dark); font-weight: 600; }
.bgi-config-page :deep(.ant-btn:hover) { border-color: var(--pink); color: var(--pink-dark); }
.bgi-config-page :deep(.ant-btn-primary), .bgi-config-page :deep(.ant-btn-primary:hover) { border-color: var(--pink); background: var(--pink); color: #fff; }
.bgi-config-page :deep(.ant-btn-dangerous) { color: #de5c77; }
.bgi-config-page :deep(.ant-input), .bgi-config-page :deep(.ant-input-number), .bgi-config-page :deep(.ant-select-selector) { border-color: var(--pink-border) !important; border-radius: 14px !important; }
.bgi-config-page :deep(.ant-input:focus), .bgi-config-page :deep(.ant-input-number-focused), .bgi-config-page :deep(.ant-select-focused .ant-select-selector) { border-color: var(--pink) !important; box-shadow: 0 0 0 2px rgba(244, 81, 157, .13) !important; }
.bgi-config-page :deep(.ant-switch-checked) { background: var(--pink) !important; }
.bgi-config-page :deep(.ant-tag) { border-radius: 8px; border-color: transparent; font-weight: 600; }
.bgi-config-page :deep(.ant-form-item-label > label) { color: #674a5b; font-weight: 600; }

@media (max-width: 1050px) {
  .page-toolbar { align-items: flex-start; flex-direction: column; }
  .toolbar-actions { width: 100%; justify-content: flex-start; }
  .editor-grid { grid-template-columns: 1fr; }
  .task-panel { position: static; }
  .auto-pick-settings { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@media (max-width: 720px) {
  .page-shell { padding: 18px 14px 80px; }
  .page-toolbar { gap: 14px; margin-bottom: 12px; }
  /* 窄屏工具栏为流程图按钮预留同一行的图标位置。 */
  .toolbar-actions { display: grid; grid-template-columns: 1fr repeat(4, auto); width: 100%; }
  .config-picker { width: 100%; grid-column: 1 / -1; }
  .button-label { display: none; }
  /* 启动命令在窄屏独占一行，避免工具栏出现孤立图标。 */
  .start-one-long-button { grid-column: 1 / -1; }
  .auto-pick-launcher { align-items: stretch; flex-direction: column; }
  .auto-pick-launcher .ant-btn { width: 100%; }
  .auto-pick-modal-toolbar { align-items: flex-start; flex-direction: column; }
  .auto-pick-modal-content { max-height: calc(100vh - 140px); }
  .auto-pick-actions { width: 100%; justify-content: flex-start; }
  .auto-pick-settings { grid-template-columns: 1fr; padding-inline: 16px; }
  .auto-pick-runtime-alert { margin-inline: 16px; }
  .auto-pick-list-grid { grid-template-columns: 1fr; padding-inline: 16px; }
  .editor-grid { display: block; }
  .mobile-tabs { position: fixed; right: 12px; bottom: 14px; left: 12px; z-index: 10; display: flex; justify-content: center; padding: 6px; background: rgba(255, 255, 255, .96); border: 2px solid var(--pink-border); border-radius: 16px; box-shadow: 0 8px 24px rgba(231, 63, 142, .16); }
  .mobile-hidden { display: none; }
  .task-panel, .settings-panel { border-radius: 18px; }
  .task-row { display: grid; grid-template-columns: 32px 18px minmax(0, 1fr); grid-template-rows: auto auto; gap: 10px 8px; min-height: 0; padding: 14px 10px 12px 0; }
  .route-marker { grid-column: 1; grid-row: 1 / 3; width: 32px; }
  .drag-handle { grid-column: 2; grid-row: 1; }
  .task-main { grid-column: 3; grid-row: 1; width: 100%; }
  .task-controls { grid-column: 2 / -1; grid-row: 2; width: 100%; justify-content: space-between; }
  .task-actions { margin-left: auto; }
  .task-actions .ant-btn { width: 28px; height: 28px; padding-inline: 0; }
  .two-columns, .three-columns { grid-template-columns: 1fr; }
  /* 培养计划的长选项在手机抽屉内可收缩到卡片宽度。 */
  .domain-card .two-columns { grid-template-columns: minmax(0, 1fr); }
  .weekday-grid { grid-template-columns: 44px minmax(0, 1fr); }
  .weekday-header { display: none; }
  .weekday-grid > :nth-child(3), .weekday-grid > :nth-child(4) { grid-column: 2; }
  .leyline-row { grid-template-columns: 1fr; gap: 6px; }
  .task-choice-list { grid-template-columns: 1fr; }
  /* 窄屏弹窗改为上下排列摘要，节点保留完整宽度和可换行标题。 */
  .flow-modal-title { align-items: flex-start; flex-direction: column; gap: 8px; padding-right: 0; }
  .flow-modal-summary { align-items: flex-start; flex-direction: column; gap: 8px; }
  .flow-node { width: 100%; }
  .flow-project-content { align-items: flex-start; flex-direction: column; gap: 3px; }
}

@media (prefers-reduced-motion: reduce) {
  .task-row { transition: none; }
}

/* 复用调度圣坛的樱花天空配色，变量同时应用于传送到页面根部的设置抽屉。 */
.designer-page, .drawer-settings {
  --ink: #54475e; --muted: #796881; --line: #eadfe8; --surface: white;
  --pink: #bd5189; --pink-dark: #9c3c70; --pink-soft: #fff1f7; --pink-border: #e7d7e3;
}
.designer-page { background: linear-gradient(135deg, #fff0f5 0%, #f1edff 52%, #e5fbfb 100%); }
.designer-page::before { display: none; }
.designer-page .page-shell { box-sizing: border-box; max-width: 1780px; padding: 20px clamp(12px, 2vw, 30px) 24px; }
.designer-page .page-toolbar { margin-bottom: 18px; }
.designer-page .toolbar-heading { gap: 13px; }
.designer-page h1 { padding: 0; background: none; box-shadow: none; color: var(--ink); font-size: clamp(21px, 2vw, 27px); line-height: 1.25; }
.designer-subtitle { margin: 4px 0 0; color: var(--muted); font-size: 13px; line-height: 1.45; }
.designer-page :deep(.ant-btn) { border-radius: 10px; }
.designer-page .toolbar-actions { align-items: center; }
.designer-page .toolbar-actions :deep(.ant-btn) { border-radius: 99px; }
.designer-page .toolbar-actions :deep(.ant-btn-primary:disabled) { color: #958a94; border-color: #e1d8df; background: #f4eff3; }
.designer-page .back-button { flex-shrink: 0; width: 44px; height: 44px; border: 2px solid #fffc; border-radius: 14px; background: linear-gradient(135deg,#cc7399,#a486ba); color: white; box-shadow: 0 5px 15px #b9638b30; }
.designer-page .back-button:hover { color: white; background: #ae668e; }
.designer-page .config-picker :deep(.ant-select-selector) { border-radius: 99px !important; }
.designer-page :deep(.ant-input-affix-wrapper) { border-radius: 10px; border-color: var(--pink-border); }
.designer-page :deep(.ant-input-affix-wrapper input.ant-input) { border-radius: 0 !important; }
.drawer-settings { box-shadow: none; border: 0; }
.drawer-settings .settings-heading { padding: 0 0 16px; }
@media (max-width: 640px) {
  /* 窄屏的保存、新建按钮保留可见文字，避免只靠图标识别。 */
  .designer-page .toolbar-actions { display: flex; gap: 6px; }
  .designer-page .config-picker { width: 100%; }
  .designer-page .button-label { display: inline; }
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.bgi-config-page) {
  color-scheme: dark;
  --abgi-bg: #090f1b;
  --abgi-bg-gradient: linear-gradient(145deg, rgba(15, 23, 36, 0.94), rgba(11, 18, 30, 0.86));
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-solid: #0f1724;
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-surface-hover: rgba(37, 99, 235, 0.14);
  --abgi-field: rgba(15, 23, 42, 0.76);
  --abgi-field-border: rgba(148, 163, 184, 0.22);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-border-strong: rgba(148, 163, 184, 0.25);
  --abgi-separator: rgba(148, 163, 184, 0.16);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-text-muted: #64748b;
  --abgi-accent: #3b82f6;
  --abgi-accent-text: #60a5fa;
  --abgi-accent-soft: rgba(37, 99, 235, 0.14);
  --abgi-success: #4ade80;
  --abgi-warning: #fbbf24;
  --abgi-danger: #f87171;
  --abgi-glass-highlight: inset 0 1px 0 rgba(148, 163, 184, 0.08);
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
  --abgi-shadow-elevated: 0 20px 60px rgba(2, 8, 23, 0.30);
}
html[data-theme="dark"] .bgi-config-page {
  --ink: var(--abgi-text) !important;
  --muted: var(--abgi-text-secondary) !important;
  --line: var(--abgi-border) !important;
  --surface: var(--abgi-surface) !important;
  --canvas: var(--abgi-bg) !important;
  --pink: var(--abgi-accent-text) !important;
  --pink-dark: var(--abgi-accent-text) !important;
  --pink-soft: var(--abgi-accent-soft) !important;
  --pink-border: var(--abgi-border) !important;
  background: var(--abgi-bg-gradient) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .bgi-config-page::before {
  border-right-color: var(--abgi-border) !important;
  border-left-color: var(--abgi-border) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .back-button,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .eyebrow,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-launcher strong,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-launcher > div > span,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-import-summary,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-import-summary span,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-import-item > div span,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-import-item p,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .list-card-heading h3,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .list-card-heading p,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .paste-button,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .entry-text,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .entry-actions .ant-btn:hover,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .group-name-button:disabled,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .task-actions .ant-btn,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .task-actions .ant-btn:hover,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .task-actions .next-action,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .dirty-state,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .settings-panel .ant-collapse-header,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .subsection-heading,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .subsection-heading span,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .weekday-header,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .weekly-fill-tool summary,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .domain-extra-settings > summary,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-node-title strong,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-node.is-disabled .flow-node-title strong,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-arrow,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-project-arrow,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-project-title strong,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-project-status,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-project-node.is-disabled .flow-project-status,
html[data-theme="dark"] .bgi-config-page .ant-btn-dangerous,
html[data-theme="dark"] .bgi-config-page .ant-form-item-label > label {
  color: var(--abgi-text-muted) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .section-kicker,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) h1 {
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-2) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .runtime-alert,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .format-alert,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-runtime-alert {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-launcher,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .task-panel,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .settings-panel {
  background: var(--abgi-surface) !important;
  border-color: var(--abgi-border) !important;
  box-shadow: var(--abgi-shadow) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  -webkit-backdrop-filter: blur(20px) saturate(180%) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-modal-toolbar,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-settings,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .panel-heading,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .task-toolbar,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .domain-calculation-row,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-modal-summary {
  border-bottom-color: var(--abgi-separator) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-modal-footer,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .settings-panel .ant-collapse,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .domain-card-body,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-project-list,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-project-node::before,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-project-node.is-disabled::before {
  border-top-color: var(--abgi-separator) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .panel-caption,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .entry-drag-handle,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .entry-actions .ant-btn,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-empty,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .task-count,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .task-count strong,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .route-index,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .drag-handle,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .empty-tasks,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .empty-config,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .empty-tasks > .anticon,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .empty-tasks strong,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .empty-config > .anticon,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .domain-card-trigger small,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .domain-calculation-row small,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .weekly-domain-hint,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .domain-extra-note,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .modal-intro,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-summary-count,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-summary-count strong,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-node-meta,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-node-meta .is-enabled,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-node-meta .is-disabled,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-project-placeholder,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-project-placeholder.is-error,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-empty,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-empty > .anticon,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-empty strong,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .designer-subtitle {
  color: var(--abgi-text-muted) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-import-preview,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-import-item,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-list-card,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-entry {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-list-card.is-active,
html[data-theme="dark"] .bgi-config-page .ant-input:focus,
html[data-theme="dark"] .bgi-config-page .ant-input-number-focused,
html[data-theme="dark"] .bgi-config-page .ant-select-focused .ant-select-selector {
  border-color: var(--abgi-accent) !important;
  box-shadow: 0 0 0 2px var(--abgi-accent-soft) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .list-card-heading .ant-tag {
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .auto-pick-entry:hover {
  border-color: var(--abgi-border-strong) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .task-row,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .empty-config,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-node,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-node.is-disabled {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface) !important;
  box-shadow: var(--abgi-shadow) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  -webkit-backdrop-filter: blur(20px) saturate(180%) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .task-row:hover,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .task-row.is-next {
  border-color: var(--abgi-accent) !important;
  background: var(--abgi-accent-soft) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .route-marker::before,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .dirty-state span {
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .route-dot {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .is-next .route-dot {
  background: var(--abgi-accent-soft) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .group-name-button {
  background: transparent !important;
  color: var(--abgi-text) !important;
  text-decoration-color: var(--abgi-accent-text) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .group-name-button:hover,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .group-name-button:focus-visible {
  color: var(--abgi-text) !important;
  text-decoration-color: var(--abgi-accent-text) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .domain-card,
html[data-theme="dark"] .bgi-config-page .ant-input,
html[data-theme="dark"] .bgi-config-page .ant-input-number,
html[data-theme="dark"] .bgi-config-page .ant-select-selector,
html[data-theme="dark"] .bgi-config-page .ant-tag:where(:not([class*="ant-tag-"]):not([style*="background"]):not([style*="color"])),
html[data-theme="dark"] .bgi-config-page.designer-page .ant-input-affix-wrapper {
  border-color: var(--abgi-field-border) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .domain-card-trigger {
  background: transparent !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-node.is-start {
  border-color: var(--abgi-accent) !important;
  background: var(--abgi-accent-soft) !important;
  box-shadow: var(--abgi-shadow) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  -webkit-backdrop-filter: blur(20px) saturate(180%) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-node-index,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-node.is-disabled .flow-node-index {
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
  background: var(--abgi-surface) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  -webkit-backdrop-filter: blur(20px) saturate(180%) !important;
  box-shadow: var(--abgi-shadow) !important;
}

html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-project-node,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .flow-project-node.is-disabled {
  border-left-color: var(--abgi-border) !important;
  background: var(--abgi-surface) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  -webkit-backdrop-filter: blur(20px) saturate(180%) !important;
  box-shadow: var(--abgi-shadow) !important;
}

html[data-theme="dark"] .bgi-config-page .ant-btn {
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .bgi-config-page .ant-btn:hover {
  border-color: var(--abgi-border-strong) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .bgi-config-page .ant-btn-primary,
html[data-theme="dark"] .bgi-config-page .ant-btn-primary:hover {
  border-color: var(--abgi-border-strong) !important;
  background: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .bgi-config-page .ant-switch-checked {
  background: var(--abgi-accent-soft) !important;
}

@media (max-width: 720px) {
  html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .mobile-tabs {
    background: var(--abgi-surface-2) !important;
    border-color: var(--abgi-border) !important;
    box-shadow: none !important;
  }
}

html[data-theme="dark"] .bgi-config-page.designer-page,
html[data-theme="dark"] .drawer-settings {
  --ink: var(--abgi-text) !important;
  --muted: var(--abgi-text-secondary) !important;
  --line: var(--abgi-border) !important;
  --surface: var(--abgi-surface) !important;
  --pink: var(--abgi-accent-text) !important;
  --pink-dark: var(--abgi-accent-text) !important;
  --pink-soft: var(--abgi-accent-soft) !important;
  --pink-border: var(--abgi-border) !important;
}

html[data-theme="dark"] .bgi-config-page.designer-page {
  background: var(--abgi-bg-gradient) !important;
}

html[data-theme="dark"] .bgi-config-page.designer-page h1 {
  background: transparent !important;
  box-shadow: none !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .bgi-config-page.designer-page .toolbar-actions .ant-btn-primary:disabled {
  color: var(--abgi-text-muted) !important;
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] .bgi-config-page.designer-page .back-button {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface-2) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .bgi-config-page.designer-page .back-button:hover {
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-hover) !important;
}

html[data-theme="dark"] .drawer-settings {
  box-shadow: none !important;
}

/* Apple 主题：补齐组件内部文字、输入控件和禁用状态，覆盖原有内联颜色。 */
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) {
  color: var(--abgi-text);
  color-scheme: dark;
}
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) :is(h1, h2, h3, h4, .ant-card-head-title, .ant-typography, .ant-form-item-label > label, .ant-statistic-content, .ant-statistic-content-value) {
  color: var(--abgi-text) !important;
  text-shadow: none !important;
}
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-input-number-input, .ant-select-selector, .ant-picker, .ant-picker-input > input) {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) :is(input, textarea)::placeholder {
  color: var(--abgi-text-muted) !important;
}
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) :is(.ant-card, .ant-alert, .ant-collapse, .ant-collapse-content, .ant-upload-drag, .ant-tabs-tab, .ant-radio-button-wrapper, .ant-tag:where(:not([class*="ant-tag-"]):not([style*="background"]):not([style*="color"]))) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) :is(.ant-card-head, .ant-divider, .ant-list-item) {
  border-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) :is(.ant-alert-message, .ant-alert-description, .ant-checkbox-wrapper, .ant-radio-wrapper, .ant-select-selection-item, .ant-select-arrow, .ant-collapse-header, .ant-empty-description, .ant-tabs-tab-btn) {
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) :is(.ant-btn, .ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border-strong) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) :is(.ant-btn, button):disabled,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) :is(.ant-input-disabled, .ant-select-disabled .ant-select-selector) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text-muted) !important;
}
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) :is(button, input, textarea, select):focus-visible {
  outline-color: var(--abgi-accent-text);
}

/* Apple 主题：传送弹窗独立继承页面配色变量，避免读取浅色默认值。 */
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) {
  --ink: var(--abgi-text) !important;
  --muted: var(--abgi-text-secondary) !important;
  --line: var(--abgi-border) !important;
  --surface: var(--abgi-surface) !important;
  --canvas: var(--abgi-bg) !important;
  --pink: var(--abgi-accent-text) !important;
  --pink-dark: var(--abgi-accent-text) !important;
  --pink-soft: var(--abgi-accent-soft) !important;
  --pink-border: var(--abgi-border) !important;
}

/* Apple 主题：以冷蓝高亮保留开关启用状态，并使用高对比度滑块。 */
html[data-theme="dark"] .bgi-config-page .ant-switch {
  background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .bgi-config-page .ant-switch-checked {
  background: var(--abgi-accent) !important;
}
html[data-theme="dark"] .bgi-config-page .ant-switch .ant-switch-handle::before {
  background: var(--abgi-surface-solid) !important;
}

/* Apple 主题：伪元素独立匹配，确保标签页分隔线使用深灰边框。 */
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .ant-tabs-nav::before {
  border-color: var(--abgi-separator) !important;
}

/* Apple 主题：玻璃卡片保持通透层次，主按钮与已选状态使用系统蓝高亮。 */
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .ant-card {
  background: var(--abgi-surface) !important;
  border-color: var(--abgi-border) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  -webkit-backdrop-filter: blur(20px) saturate(180%) !important;
  box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .ant-btn-primary:not(:disabled) {
  background: var(--abgi-accent) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) :is(.ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-accent-soft) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .ant-btn:not(.ant-btn-primary):not(:disabled):hover {
  background: var(--abgi-surface-hover) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}

/* Apple 主题：配置弹窗使用实色浮层，流程起点与开关保留清晰的冷蓝状态。 */
html[data-theme="dark"] :is(.one-dragon-flow-modal, .auto-pick-modal) :is(.ant-modal-content, .ant-modal-header),
html[data-theme="dark"] .drawer-settings {
  background: var(--abgi-surface-solid) !important;
  border-color: var(--abgi-border) !important;
  box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) :is(.flow-node.is-start, .task-row.is-next, .auto-pick-list-card.is-active) {
  background: var(--abgi-accent-soft) !important;
  border-color: var(--abgi-accent) !important;
}
html[data-theme="dark"] .bgi-config-page .ant-switch-checked,
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) .is-next .route-dot {
  background: var(--abgi-accent) !important;
}
html[data-theme="dark"] :is(.bgi-config-page, .one-dragon-flow-modal, .auto-pick-modal, .drawer-settings, .auto-pick-import-content, .task-choice-list) :is(.section-kicker, .flow-node-index) {
  color: var(--abgi-accent-text) !important;
}
</style>
