<template>
  <div class="task-cron-page">
    <div class="bg-circle circle-1"></div>
    <div class="bg-circle circle-2"></div>

    <div class="main-container">
      <a-row :gutter="[24, 24]" class="content-row">
        <a-col :xs="24" :lg="9" :xl="7" class="form-col">
          <div class="sticky-wrapper">
            <div class="duty-profile">
              <img :src="catherineDutyImage" alt="凯瑟琳 Q 版值班插画" />
              <div class="profile-copy">
                <span class="profile-kicker">凯瑟琳值班表</span>
                <div class="next-duty-line">
                  <span>下一班</span>
                  <strong>{{ nextDutyTask }}</strong>
                </div>
              </div>
            </div>

            <a-card :bordered="false" class="pink-card form-card hover-effect">
              <template #title>
                <div class="card-header-title">
                  <plus-circle-outlined />
                  <span>{{ isEditing ? '编辑任务' : '新增任务' }}</span>
                </div>
              </template>
              
              <a-alert
                type="info"
                show-icon
                class="cron-tip"
              >
                <template #message>
                  <span style="font-size: 12px; color: #666;">
                    Cron: 秒 分 时 日 月 周<br/>
                    示例: 0 */5 * * * ? (每5分钟)
                  </span>
                </template>
              </a-alert>

              <a-form layout="vertical" class="custom-form">
                <a-form-item label="任务类型">
                  <!-- 使用组件内置搜索按中文显示名称过滤，保留新增和编辑共用的选中值与切换行为。 -->
                  <a-select
                    v-model:value="formState.name"
                    placeholder="选择后端注册任务"
                    :loading="dropdownLoading"
                    show-search
                    option-filter-prop="label"
                    allow-clear
                    class="pink-input"
                    :disabled="isEditing"
                    @change="handleTaskNameChange"
                  >
                    <!-- 搜索标签与可见任务名称一致，任务标识和参数徽标保持原样。 -->
                    <a-select-option
                      v-for="task in taskOptions"
                      :key="task.name"
                      :value="task.name"
                      :label="getTaskDisplayName(task.name)"
                    >
                      <span class="task-option">
                        <span>{{ getTaskDisplayName(task.name) }}</span> <!-- 仅替换可见名称，选项值继续使用历史任务标识。 -->
                        <span v-if="task.param_required" class="task-option-badge">需参数</span>
                      </span>
                    </a-select-option>
                  </a-select>
                </a-form-item>

                <a-form-item label="调度方式">
                  <!-- 旧任务缺少 schedule_type 时由脚本默认按 Cron 展示，保持历史任务可以直接编辑。 -->
                  <a-select
                    v-model:value="formState.schedule_type"
                    :options="scheduleTypeOptions"
                    class="pink-input"
                    @change="handleScheduleTypeChange"
                  />
                </a-form-item>

                <a-form-item :label="scheduleEditorLabel">
                  <!-- Cron 模式继续保留原有表达式输入和预设按钮。 -->
                  <template v-if="formState.schedule_type === 'cron'">
                    <a-input
                      v-model:value="formState.spec"
                      placeholder="例如：0 0 12 * * ?"
                      allow-clear
                      class="pink-input"
                    >
                      <template #suffix>
                        <a-tooltip title="点击查看在线生成器">
                          <question-circle-outlined style="color: #eb2f96; cursor: pointer" @click="openCronTool"/>
                        </a-tooltip>
                      </template>
                    </a-input>
                    <div class="preset-tags">
                      <a-tag
                        v-for="item in presetSpecs"
                        :key="item.label"
                        @click="applyPreset(item.spec)"
                      >
                        {{ item.label }}
                      </a-tag>
                    </div>
                  </template>

                  <!-- 固定间隔可指定首次执行时间，实现每隔若干天在指定时刻执行。 -->
                  <div v-else-if="formState.schedule_type === 'interval'" class="schedule-builder">
                    <div class="schedule-builder schedule-inline-fields">
                      <a-input-number v-model:value="scheduleForm.intervalValue" :min="1" :precision="0" class="pink-input" />
                      <a-select v-model:value="scheduleForm.intervalUnit" :options="intervalUnitOptions" class="pink-input" />
                    </div>
                    <div class="maa-cron-field">
                      <span class="maa-field-label">首次执行时间（可选）</span>
                      <!-- 时间面板固定使用单个显示格式，输入框则接受多种手动输入格式。 -->
                      <TaskSchedulePicker
                        v-model:value="scheduleForm.intervalStartAt"
                        :show-time="{ format: 'HH:mm:ss' }"
                        allow-clear
                        :format="scheduleDateTimeInputFormats"
                        value-format="YYYY-MM-DD HH:mm:ss"
                        placeholder="选择起始日期和时间"
                        class="pink-input schedule-date-picker"
                      />
                    </div>
                    <!-- 说明起点、漏跑和空值的含义，方便设置跨月的 42 天周期。 -->
                    <span class="maa-field-help">例如每隔 42 天在凌晨 5:00 执行：填写 42 天，首次执行时间选起始日期的 05:00:00。重启或恢复后沿用该周期，错过的轮次不补跑；留空则从启用时刻开始计时。时间按运行主机本地时区，1 天按 24 小时计算。</span>
                  </div>

                  <!-- 每日、每周、每月和每年均只配置一个本地时间点。 -->
                  <div v-else-if="formState.schedule_type === 'daily'" class="schedule-builder">
                    <div class="schedule-builder schedule-inline-fields">
                      <div class="maa-cron-field">
                        <span class="maa-field-label">每日执行时间</span>
                        <TaskSchedulePicker v-model:value="scheduleForm.dailyTime" picker="time" value-format="HH:mm" :format="scheduleClockInputFormats" class="pink-input" />
                      </div>
                      <div class="maa-cron-field">
                        <span class="maa-field-label">执行后顺延（分钟）</span>
                        <a-input-number
                          v-model:value="scheduleForm.dailyDelayMinutes"
                          :min="0"
                          :max="dailyDelayMaxMinutes"
                          :precision="0"
                          addon-after="分钟"
                          class="pink-input"
                        />
                      </div>
                    </div>
                    <span class="maa-field-help">首次按设定时间执行，之后每次在上一计划时间基础上顺延指定分钟；任务执行耗时、重启和恢复不会改变累计节奏，错过的轮次不会补执行。</span>
                  </div>
                  <div v-else-if="formState.schedule_type === 'weekly'" class="schedule-builder schedule-inline-fields">
                    <a-select v-model:value="scheduleForm.weeklyWeekday" :options="weekdayOptions" class="pink-input" />
                    <TaskSchedulePicker v-model:value="scheduleForm.weeklyTime" picker="time" value-format="HH:mm" :format="scheduleClockInputFormats" class="pink-input" />
                  </div>
                  <div v-else-if="formState.schedule_type === 'monthly'" class="schedule-builder schedule-inline-fields">
                    <a-input-number v-model:value="scheduleForm.monthlyDay" :min="1" :max="31" :precision="0" addon-after="日" class="pink-input" />
                    <TaskSchedulePicker v-model:value="scheduleForm.monthlyTime" picker="time" value-format="HH:mm" :format="scheduleClockInputFormats" class="pink-input" />
                  </div>
                  <div v-else-if="formState.schedule_type === 'yearly'" class="schedule-builder schedule-yearly-fields">
                    <a-select v-model:value="scheduleForm.yearlyMonth" :options="monthOptions" class="pink-input" />
                    <a-input-number v-model:value="scheduleForm.yearlyDay" :min="1" :max="31" :precision="0" addon-after="日" class="pink-input" />
                    <TaskSchedulePicker v-model:value="scheduleForm.yearlyTime" picker="time" value-format="HH:mm" :format="scheduleClockInputFormats" class="pink-input" />
                  </div>
                  <div v-else-if="formState.schedule_type === 'once'" class="schedule-builder">
                    <!-- 单独指定面板格式，避免将输入格式数组传入面板标题的日期格式化逻辑。 -->
                    <TaskSchedulePicker
                      v-model:value="scheduleForm.onceAt"
                      :show-time="{ format: 'HH:mm:ss' }"
                      :format="scheduleDateTimeInputFormats"
                      value-format="YYYY-MM-DD HH:mm:ss"
                      placeholder="选择执行日期和时间"
                      class="pink-input schedule-date-picker"
                    />
                  </div>

                  <a-alert v-if="scheduleFormError" type="warning" show-icon :message="scheduleFormError" />
                  <span v-if="formState.schedule_type !== 'cron' && !scheduleFormError" class="maa-field-help">
                    已生成规则：{{ formState.spec }}
                  </span>
                </a-form-item>

                <a-form-item :label="taskParamLabel" :required="selectedTaskMeta?.param_required">
                  <!-- 监控凭据单独编辑，通用参数输入框和示例不会接触密钥。 -->
                  <AiMonitorCronFields v-if="isAiMonitorTask" :draft="aiMonitorForm" :saved="savedAiMonitor" />
                  <MoongazerArtifactCronFields v-else-if="isMoongazerArtifactTask" :draft="moongazerArtifactForm" />
                  <div v-else-if="isGenshinUpdateTask" class="maa-cron-fields">
                    <a-checkbox v-model:checked="genshinUpdateForm.notify" @change="syncGenshinUpdateData">发送结果通知</a-checkbox>
                    <a-checkbox v-model:checked="genshinUpdateForm.shutdown" @change="syncGenshinUpdateData">完成后关机</a-checkbox>
                    <a-alert v-if="genshinUpdateParseError" type="warning" show-icon :message="genshinUpdateParseError" />
                    <span class="maa-field-help">自动读取 BetterGI / ABGI 默认游戏目录执行正式更新；无论是否有新版本或更新是否成功，结束后按开关执行通知和关机。</span>
                  </div>
                  <div v-else-if="isBotCommandTask" class="maa-cron-fields">
                    <div class="maa-cron-field">
                      <span class="maa-field-label">回执渠道</span>
                      <a-select
                        v-model:value="botCommandForm.channel"
                        :options="BOT_COMMAND_CHANNEL_OPTIONS"
                        class="pink-input"
                        @change="syncBotCommandData"
                      />
                    </div>
                    <div class="maa-cron-field">
                      <span class="maa-field-label">Bot 指令 <em>*</em></span>
                      <a-input
                        v-model:value="botCommandForm.command"
                        placeholder="输入要执行的 Bot 指令，例如：情况、截图、每日汇报、电脑性能"
                        allow-clear
                        class="pink-input"
                        @change="syncBotCommandData"
                      />
                    </div>
                    <a-alert v-if="botCommandParseError" type="warning" show-icon :message="botCommandParseError" />
                    <span class="maa-field-help">触发后将按 Bot 指令执行，并把执行结果发送到所选通知渠道（选择“仅执行，不发送回执”则不推送结果）。</span>
                  </div>
                  <div v-else-if="isZzzTask" class="maa-cron-fields"> <!-- 为绝区零任务提供可视化运行参数。 -->
                    <a-checkbox v-model:checked="zzzUseDefaults" :disabled="zzzLoading" @change="handleZzzDefaultsChange">使用绝区零模块已保存的默认选项</a-checkbox> <!-- 留空任务参数时由后端读取最新默认配置。 -->
                    <ZzzRunOptions v-model="zzzCronForm" :instances="zzzInstances" :loading="zzzLoading" :disabled="zzzUseDefaults || zzzLoading" @update:model-value="zzzParseError = ''" /> <!-- 复用多账号和关闭游戏控件。 -->
                    <a-alert v-if="zzzLoadError || zzzParseError" type="warning" show-icon :message="zzzLoadError || zzzParseError" /> <!-- 展示配置读取或历史参数错误。 -->
                    <div class="maa-field-with-action"><a-button :loading="zzzLoading" @click="loadZzzCronOptions">刷新账号</a-button><router-link to="/ZzzOneDragon">前往绝区零设置</router-link></div> <!-- 提供刷新及安装配置入口。 -->
                    <span class="maa-field-help">取消勾选后可为此定时任务指定账号；账号留空时沿用官方一条龙配置。</span> <!-- 区分模块默认选项和官方默认账号。 -->
                  </div> <!-- 结束绝区零定时任务表单。 -->
                  <div v-else-if="isSessionActionTask" class="session-action-cron-fields">
                    <div class="maa-cron-field">
                      <span class="maa-field-label">RDP 档案 <em>*</em></span>
                      <a-select
                        v-model:value="sessionActionForm.profileId"
                        :options="rdpProfileOptions"
                        :loading="sessionActionLoading"
                        :disabled="sessionActionStatusLoaded && !sessionActionStatus.enabled"
                        placeholder="选择用于启动程序的 RDP 档案"
                        show-search
                        allow-clear
                        option-filter-prop="label"
                        class="pink-input"
                        @focus="ensureSessionActionOptions"
                      />
                    </div>
                    <div class="maa-cron-field">
                      <span class="maa-field-label">动作模板 <em>*</em></span>
                      <a-select
                        v-model:value="sessionActionForm.actionId"
                        :options="sessionActionOptions"
                        :loading="sessionActionLoading"
                        :disabled="sessionActionStatusLoaded && !sessionActionStatus.enabled"
                        placeholder="选择要启动的程序动作"
                        show-search
                        allow-clear
                        option-filter-prop="label"
                        class="pink-input"
                        @focus="ensureSessionActionOptions"
                      />
                    </div>
                    <a-alert
                      v-if="sessionActionStatusLoaded && !sessionActionStatus.enabled"
                      type="warning"
                      show-icon
                      :message="sessionActionStatus.reason || '会话程序功能当前不可用，请先到会话程序页面检查配置。'"
                    />
                    <a-alert v-else type="info" show-icon message="任务会异步启动程序，并在会话程序运行记录中保存状态。" />
                  </div>
                  <div v-else-if="isMaaPipelineTask" class="maa-cron-fields"> <!-- 保留现有 Maa 任务表单分支。 -->
                    <div v-if="!maaTargetManaged" class="maa-cron-field">
                      <span class="maa-field-label">控制方式</span>
                      <a-segmented
                        v-model:value="maaCronForm.controller"
                        :options="maaControllerOptions"
                        block
                        @change="handleMaaControllerChange"
                      />
                    </div>

                    <div v-if="!maaTargetManaged" class="maa-cron-field">
                      <span class="maa-field-label">{{ maaTargetLabel }} <em>*</em></span>
                      <div class="maa-field-with-action">
                        <a-auto-complete
                          v-model:value="maaCronForm.target"
                          :options="maaTargetOptions"
                          :placeholder="maaTargetPlaceholder"
                          allow-clear
                          class="pink-input"
                          @focus="ensureMaaTargets"
                        />
                        <a-tooltip :title="`重新扫描${maaTargetLabel}`">
                          <a-button
                            class="maa-icon-button"
                            :loading="maaLoading.targets"
                            :aria-label="`重新扫描${maaTargetLabel}`"
                            @click="refreshMaaTargets()"
                          >
                            <template #icon><reload-outlined /></template>
                          </a-button>
                        </a-tooltip>
                      </div>
                      <span class="maa-field-help">
                        可以从扫描结果选择，也可以直接输入尚未启动的目标。
                      </span>
                    </div>

                    <div class="maa-cron-field">
                      <span class="maa-field-label">Pipeline 文件 <em>*</em></span>
                      <div class="maa-field-with-action">
                        <a-select
                          v-model:value="maaCronForm.pipeline"
                          :options="maaPipelineOptions"
                          :loading="maaLoading.pipelines"
                          placeholder="选择要定时运行的 Pipeline"
                          show-search
                          allow-clear
                          class="pink-input"
                          @focus="ensureMaaPipelines"
                          @change="handleMaaPipelineChange"
                        />
                        <a-tooltip title="刷新 Pipeline 列表">
                          <a-button
                            class="maa-icon-button"
                            :loading="maaLoading.pipelines"
                            aria-label="刷新 Pipeline 列表"
                            @click="refreshMaaPipelines()"
                          >
                            <template #icon><reload-outlined /></template>
                          </a-button>
                        </a-tooltip>
                      </div>
                      <span
                        v-if="maaPipelineState.file === maaCronForm.pipeline && maaPipelineState.status === 'invalid'"
                        class="maa-field-error"
                      >
                        {{ maaPipelineState.message || 'Pipeline 文件不存在或无法读取' }}
                      </span>
                    </div>

                    <a-alert
                      v-if="maaTargetManaged"
                      type="success"
                      show-icon
                      :message="maaTargetRequirementMessage"
                    />

                    <div class="maa-cron-field">
                      <span class="maa-field-label">入口节点</span>
                      <a-select
                        v-model:value="maaEntrySelection"
                        :options="maaEntryOptions"
                        :loading="maaLoading.entries"
                        placeholder="自动选择入口"
                        show-search
                        class="pink-input"
                      />
                      <span class="maa-field-help">
                        {{ maaAutoEntry ? `自动模式将从「${maaAutoEntry}」开始` : '不指定时按 Startup、Start、Entry、Main、首节点的顺序选择' }}
                      </span>
                      <span v-if="!maaSelectedEntryExists" class="maa-field-error">当前 Pipeline 中不存在这个入口节点，请重新选择。</span>
                    </div>

                    <a-collapse v-if="maaCronForm.controller === 'adb'" v-model:activeKey="maaAdvancedKeys" ghost class="maa-advanced-settings">
                      <a-collapse-panel key="adb" header="更多设置">
                        <div class="maa-advanced-grid">
                          <div class="maa-cron-field">
                            <span class="maa-field-label">ADB 程序路径</span>
                            <a-input v-model:value="maaCronForm.adbPath" allow-clear placeholder="留空则使用系统或 Maa 配置" />
                          </div>
                          <div class="maa-cron-field">
                            <span class="maa-field-label">Agent 路径</span>
                            <a-input v-model:value="maaCronForm.agentPath" allow-clear placeholder="通常留空" />
                          </div>
                        </div>
                      </a-collapse-panel>
                    </a-collapse>

                    <a-alert
                      type="info"
                      show-icon
                      message="页面会自动生成任务参数，无需手动填写 JSON。"
                    />
                  </div>
                  <div v-else-if="isBgiDesktopAvatarTask" class="one-dragon-group-cron-fields">
                    <div class="maa-cron-field">
                      <span class="maa-field-label">启动前关闭主桌面原神</span>
                      <div>
                        <a-switch
                          v-model:checked="bgiDesktopAvatarForm.closeGenshin"
                          checked-children="关闭主桌面原神"
                          un-checked-children="不关闭原神"
                        />
                      </div>
                      <span class="maa-field-help">默认关闭；开启后将尝试一并关闭主桌面原神客户端与米哈游启动器，若关闭失败仅记录警告并继续。</span>
                    </div>
                  </div>
                  <div v-else-if="isBgiDesktopAvatarOneDragonTask" class="one-dragon-group-cron-fields">
                    <div class="maa-cron-field">
                      <span class="maa-field-label">一条龙配置名称 <em>*</em></span>
                      <a-auto-complete
                        v-model:value="bgiDesktopAvatarForm.name"
                        :options="oneDragonConfigOptions"
                        placeholder="选择或填写 BetterGI 一条龙配置名称（无需 .json）"
                        allow-clear
                        class="pink-input"
                        @focus="ensureOneDragonConfigs"
                      />
                    </div>
                    <div class="maa-cron-field">
                      <span class="maa-field-label">启动前关闭主桌面原神</span>
                      <div>
                        <a-switch
                          v-model:checked="bgiDesktopAvatarForm.closeGenshin"
                          checked-children="关闭主桌面原神"
                          un-checked-children="不关闭原神"
                        />
                      </div>
                      <span class="maa-field-help">默认关闭；开启后将尝试一并关闭主桌面原神客户端与米哈游启动器，若关闭失败仅记录警告并继续。</span>
                    </div>
                  </div>
                  <div v-else-if="isOneDragonGroupStatusTask" class="one-dragon-group-cron-fields">
                    <div class="maa-cron-field">
                      <span class="maa-field-label">一条龙配置 <em>*</em></span>
                      <a-select
                        v-model:value="oneDragonGroupCronForm.config"
                        :options="oneDragonConfigOptions"
                        :loading="oneDragonConfigLoading"
                        placeholder="选择要修改的一条龙配置"
                        show-search
                        allow-clear
                        option-filter-prop="label"
                        class="pink-input"
                        @focus="ensureOneDragonConfigs"
                        @change="handleOneDragonConfigChange"
                      />
                    </div>
                    <div class="maa-cron-field">
                      <span class="maa-field-label">配置组 / 内置任务 <em>*</em></span>
                      <a-select
                        v-model:value="oneDragonGroupCronForm.groups"
                        :options="oneDragonGroupOptions"
                        :loading="oneDragonGroupLoading"
                        mode="multiple"
                        show-search
                        allow-clear
                        option-filter-prop="label"
                        placeholder="选择一个或多个配置组或内置任务"
                        class="pink-input"
                        @focus="ensureOneDragonGroups"
                      />
                      <span class="maa-field-help">只会改变当前一条龙中选中的配置组或内置任务，其他任务保持不变。</span>
                    </div>
                    <div class="maa-cron-field">
                      <span class="maa-field-label">执行动作 <em>*</em></span>
                      <a-segmented
                        v-model:value="oneDragonGroupCronForm.enabled"
                        :options="oneDragonGroupStatusOptions"
                        block
                      />
                    </div>
                    <a-alert
                      type="info"
                      show-icon
                      message="保存后会生成结构化任务参数，支持一次控制多个配置组或内置任务。"
                    />
                  </div>
                  <div v-else-if="isMysSignInTask" class="mys-sign-cron-fields">
                    <div class="maa-cron-field">
                      <div class="mys-sign-field-head">
                        <span class="maa-field-label">签到账号 <em>*</em></span>
                        <div class="mys-sign-actions">
                          <a-button type="link" size="small" :disabled="!enabledMysSignAccounts.length" @click="selectAllMysSignAccounts">
                            全选已启用
                          </a-button>
                          <a-button type="link" size="small" :disabled="!mysSignAccountIDs.length" @click="clearMysSignAccounts">
                            清空
                          </a-button>
                          <a-button type="link" size="small" :loading="mysSignAccountsLoading" @click="fetchMysSignAccounts()">
                            刷新账号
                          </a-button>
                        </div>
                      </div>
                      <a-select
                        v-model:value="mysSignAccountIDs"
                        :options="mysSignAccountOptions"
                        :loading="mysSignAccountsLoading"
                        mode="multiple"
                        show-search
                        allow-clear
                        option-filter-prop="label"
                        placeholder="选择一个或多个米游社账号"
                        class="pink-input"
                        @focus="ensureMysSignAccounts"
                      />
                    </div>
                    <a-alert
                      v-if="mysSignAccountsError"
                      type="error"
                      show-icon
                      message="米游社账号加载失败"
                      :description="mysSignAccountsError"
                    />
                    <a-alert
                      v-else-if="mysSignAccountsLoaded && !mysSignAccounts.length"
                      type="warning"
                      show-icon
                      message="还没有米游社账户，请先到“米游社账户管理”添加账号。"
                    />
                    <a-alert
                      v-else
                      type="info"
                      show-icon
                      message="任务只保存当前选择的具体账号；以后新增账号不会自动加入。"
                    />
                  </div>
                  <!-- 值班任务只绑定流程标识；显示名称及启用状态从自动化管理读取。 -->
                  <div v-else-if="isAutomationFlowTask" class="maa-cron-field">
                    <div class="maa-field-with-action">
                      <a-select
                        :value="formState.data || undefined"
                        :options="automationFlowOptions"
                        :loading="automationFlowStatus === 'loading'"
                        :virtual="false"
                        show-search allow-clear option-filter-prop="label"
                        placeholder="搜索并选择自动化流程" aria-label="自动化流程"
                        class="pink-input automation-flow-select" popup-class-name="task-cron-flow-options"
                        @update:value="value => formState.data = value || ''"
                      />
                      <a-button class="maa-icon-button" title="刷新流程" aria-label="刷新流程" :loading="automationFlowStatus === 'loading'" @click="fetchAutomationFlows">
                        <template #icon><ReloadOutlined /></template>
                      </a-button>
                    </div>
                    <a-alert v-if="automationFlowError" type="error" show-icon :message="automationFlowError" />
                    <template v-else-if="automationFlowStatus === 'ready'">
                      <span v-if="formState.data && automationBindingError" class="maa-field-help">{{ automationBindingError }}</span>
                      <span v-else-if="!automationFlowOptions.some(option => !option.disabled)" class="maa-field-help">
                        暂无已启用的流程，可前往<router-link to="/AutomationManagement">自动化管理</router-link>创建或启用。
                      </span>
                    </template>
                  </div>
                  <div v-else-if="isScriptQueueTask" class="script-queue-cron-fields"> <!-- 使用已保存队列名称生成定时任务参数。 -->
                    <a-select
                      v-model:value="scriptQueueCronName"
                      :options="scriptQueueOptions"
                      :loading="scriptQueuesLoading"
                      show-search
                      allow-clear
                      option-filter-prop="label"
                      placeholder="请选择凯瑟琳工坊中的队列"
                      class="pink-input"
                      @focus="ensureScriptQueues"
                    />
                    <a-button :loading="scriptQueuesLoading" @click="fetchScriptQueues()">刷新队列</a-button> <!-- 允许新增队列后立即刷新选择项。 -->
                    <span class="maa-field-help">队列会按凯瑟琳工坊中保存的顺序依次运行。</span> <!-- 说明队列来源页面，不改变执行顺序。 -->
                  </div>
                  <div v-else-if="isBgiLogCleanupTask" class="maa-cron-fields"> <!-- 使用数字控件填写 BetterGI 日志保留天数。 -->
                    <a-input-number
                      v-model:value="bgiLogRetentionDays"
                      :min="1"
                      :precision="0"
                      addon-after="天"
                      placeholder="例如 7"
                      class="pink-input"
                    />
                    <span class="maa-field-help">例如填写 7，运行时会删除修改时间早于 7 天前的 BetterGI .log 日志。</span> <!-- 说明截止时间计算方式。 -->
                  </div>
                  <a-auto-complete
                    v-else-if="formState.name === '运行宏'"
                    v-model:value="formState.data"
                    :options="macroOptions"
                    :filter-option="filterMacroOption"
                    placeholder="选择宏，或输入宏 ID/名称/高级 JSON"
                    allow-clear
                    class="pink-input macro-select"
                  />
                  <a-auto-complete
                    v-else-if="['启动RDP档案', '注销RDP档案'].includes(formState.name)"
                    v-model:value="formState.data"
                    :options="rdpProfileOptions"
                    :filter-option="filterRDPProfileOption"
                    placeholder="选择 RDP 档案，或输入档案 ID/名称/用户名"
                    allow-clear
                    class="pink-input"
                    @focus="fetchRDPProfiles"
                  />
                  <a-select
                    v-else-if="formState.name === '切换obs场景'"
                    v-model:value="formState.data"
                    :options="obsSceneOptions"
                    :loading="obsInventoryLoading"
                    placeholder="选择 OBS 场景"
                    show-search
                    allow-clear
                    class="pink-input"
                    @focus="fetchOBSInventory"
                  />
                  <a-select
                    v-else-if="formState.name === '保存obs来源截图'"
                    v-model:value="formState.data"
                    :options="obsSourceOptions"
                    :loading="obsInventoryLoading"
                    placeholder="选择 OBS 来源"
                    show-search
                    allow-clear
                    class="pink-input"
                    @focus="fetchOBSInventory"
                  />
                  <div v-else-if="formState.name === '设置obs来源显隐'" class="obs-cron-fields">
                    <a-select
                      :value="getOBSTaskField('sceneName') || undefined"
                      :options="obsSceneOptions"
                      :loading="obsInventoryLoading"
                      placeholder="选择场景"
                      @focus="fetchOBSInventory"
                      @change="setOBSTaskScene"
                    />
                    <a-select
                      :value="getOBSTaskField('sceneItemId') || undefined"
                      :options="obsTaskSceneItemOptions"
                      placeholder="选择来源"
                      @change="(value) => updateOBSTaskJSON({ sceneItemId: value })"
                    />
                    <a-switch
                      :checked="getOBSTaskField('enabled') !== false"
                      checked-children="显示"
                      un-checked-children="隐藏"
                      @change="(value) => updateOBSTaskJSON({ enabled: value })"
                    />
                  </div>
                  <div v-else-if="formState.name === '设置obs输入静音'" class="obs-cron-fields two-fields">
                    <a-select
                      :value="getOBSTaskField('inputName') || undefined"
                      :options="obsInputOptions"
                      :loading="obsInventoryLoading"
                      placeholder="选择音频输入"
                      @focus="fetchOBSInventory"
                      @change="(value) => updateOBSTaskJSON({ inputName: value, muted: getOBSTaskField('muted') === true })"
                    />
                    <a-switch
                      :checked="getOBSTaskField('muted') === true"
                      checked-children="静音"
                      un-checked-children="有声"
                      @change="(value) => updateOBSTaskJSON({ muted: value })"
                    />
                  </div>
                  <div v-else-if="formState.name === '设置obs输入音量'" class="obs-cron-fields two-fields">
                    <a-select
                      :value="getOBSTaskField('inputName') || undefined"
                      :options="obsInputOptions"
                      :loading="obsInventoryLoading"
                      placeholder="选择音频输入"
                      @focus="fetchOBSInventory"
                      @change="(value) => updateOBSTaskJSON({ inputName: value, volumePercent: getOBSTaskField('volumePercent') ?? 100 })"
                    />
                    <a-input-number
                      :value="getOBSTaskField('volumePercent') ?? 100"
                      :min="0"
                      :max="100"
                      addon-after="%"
                      @change="(value) => updateOBSTaskJSON({ volumePercent: Number(value) })"
                    />
                  </div>
                  <a-textarea
                    v-else
                    v-model:value="formState.data"
                    :auto-size="{ minRows: 3, maxRows: 5 }"
                    :placeholder="taskParamPlaceholder"
                    allow-clear
                    class="pink-input"
                  />
                  <div v-if="selectedTaskMeta && !isMaaPipelineTask && !isMysSignInTask && !isZzzTask && !isAutomationFlowTask && !isAiMonitorTask && !isMoongazerArtifactTask" class="param-guide"> <!-- 桌面分身任务沿用这里显示群文件下载和放置说明。 -->
                    <div class="param-guide-head">
                      <a-tag :color="selectedTaskMeta.param_required ? 'red' : 'green'" class="param-required-tag">
                        {{ selectedTaskMeta.param_required ? '必填' : '可留空' }}
                      </a-tag>
                      <span class="param-guide-title">{{ selectedTaskMeta.param_tip }}</span>
                    </div>
                    <div v-if="selectedTaskMeta.param_format" class="param-guide-line">
                      <span class="param-guide-label">格式</span>
                      <code>{{ selectedTaskMeta.param_format }}</code>
                    </div>
                    <div v-if="selectedTaskMeta.param_example" class="param-guide-line">
                      <span class="param-guide-label">示例</span>
                      <code>{{ selectedTaskMeta.param_example }}</code>
                      <a-button type="link" size="small" class="param-example-btn" @click="applyParamExample">
                        填入示例
                      </a-button>
                    </div>
                  </div>
                </a-form-item>

                <a-form-item>
                  <!-- 仅监控任务显示帮写入口，普通任务保留原有备注标签。 -->
                  <template #label>
                    <span>备注 (可选)</span>
                    <a-tooltip v-if="isAiMonitorTask" title="不知道怎么写？点击获取 AI 帮写模板">
                      <question-circle-outlined
                        style="color: #eb2f96; cursor: pointer; margin-left: 6px"
                        role="button"
                        tabindex="0"
                        aria-label="打开 AI 帮写监控嘱托"
                        @click="aiMonitorNoteHelpOpen = true"
                        @keydown.enter.prevent="aiMonitorNoteHelpOpen = true"
                        @keydown.space.prevent="aiMonitorNoteHelpOpen = true"
                      />
                    </a-tooltip>
                  </template>
                  <!-- 监控任务提示备注的模型用途，其他任务沿用原提示。 -->
                  <a-textarea
                    v-model:value="formState.mark"
                    :auto-size="{ minRows: 2, maxRows: 4 }"
                    :placeholder="isAiMonitorTask ? '任务备注信息...（AI监控时将作为补充嘱托传给视觉模型，如特殊弹窗判定、人工处理提醒等，最多 500 字）' : '任务备注信息...'"
                    allow-clear
                    class="pink-input"
                  />
                </a-form-item>

                <div class="form-actions">
                  <a-button 
                    type="primary" 
                    class="pink-btn submit-btn" 
                    :loading="formLoading"
                    @click="handleSubmitTask"
                    :disabled="submitDisabled"
                  >
                    {{ isEditing ? '保存修改' : '立即添加' }}
                  </a-button>
                  
                  <a-button 
                    v-if="isEditing" 
                    class="pink-btn ghost-btn" 
                    @click="resetForm"
                  >
                    取消
                  </a-button>

                  <a-button class="pink-btn text-btn" type="text" @click="comeBack">
                    返回首页
                  </a-button>
                </div>
              </a-form>
            </a-card>
          </div>
        </a-col>

        <a-col :xs="24" :lg="15" :xl="17" class="list-col">
          <div class="list-panel">
            <div class="list-panel-head">
              <div>
                <span class="panel-kicker">Duty board</span>
                <h2>今日排班信息</h2>
              </div>
              <div class="panel-meta">
                <a-tag color="pink">登记 {{ taskCronList.length }}</a-tag>
                <a-tag color="success">启用 {{ activeTaskCount }}</a-tag>
                <a-tag color="warning">暂停 {{ pausedTaskCount }}</a-tag>
              </div>
            </div>
            <!-- 筛选条嵌入排班列表头部，只过滤当前卡片，不改变左侧编辑布局。 -->
            <div class="task-filter-row">
              <a-input
                v-model:value="taskKeywordFilter"
                class="task-filter-input"
                allow-clear
                placeholder="搜索任务类型、备注或参数摘要"
              />
              <a-segmented
                v-model:value="taskStatusFilter"
                class="task-filter-status"
                :options="taskStatusOptions"
              />
              <span class="task-filter-count">匹配 {{ filteredTaskCronList.length }} / 共 {{ taskCronList.length }}</span>
              <a-button v-if="hasTaskCronFilter" type="link" class="task-filter-clear" @click="clearTaskFilters">清除筛选</a-button>
            </div>
            <a-spin :spinning="tableLoading">
              <template v-if="filteredTaskCronList.length > 0">
                <a-list
                   :grid="{ gutter: 16, xs: 1, sm: 1, md: 2, lg: 2, xl: 3, xxl: 3 }"
                   :data-source="filteredTaskCronList"
                >
                  <template #renderItem="{ item, index }">
                    <a-list-item class="full-height-item">
                      <a-card :bordered="false" class="task-item-card hover-effect">
                        
                        <div class="task-header" :class="{ 'flow-task-header': item.name === AUTOMATION_FLOW_TASK }">
                          <span class="task-order">{{ index + 1 }}</span>
                          <div class="task-name-wrapper">
                            <span class="task-name" :title="getTaskDisplayName(item.name)">{{ getTaskDisplayName(item.name) }}</span> <!-- 列表和悬浮提示共用显示映射，保留原始任务名称。 -->
                          </div>
                          <a-tag :color="item.paused ? 'orange' : '#87d068'" class="status-tag">
                             {{ item.paused ? '已暂停' : '已启用' }}
                          </a-tag>
                        </div>

                        <div class="task-body">
                          <div class="info-block">
                            <div class="info-label">
                              <clock-circle-outlined /> 调度方式
                            </div>
                            <div class="cron-box" :title="item.spec">
                              {{ formatTaskSchedule(item) }}
                            </div>
                          </div>

                          <div class="info-row">
                            <field-time-outlined class="icon" />
                            <span class="sub-text">下次: {{ item.paused ? '-' : (item.next || '暂无计划时间') }}</span>
                          </div>

                          <!-- 监控参数保存在专用字段，data 为空时仍显示公开配置摘要。 -->
                           <div class="info-row data-row" v-if="item.data || item.name === '米游社签到' || item.name === AI_MONITOR_TASK || item.name === MOONGAZER_ARTIFACT_TASK">
                            <code-outlined class="icon" />
                            <span class="sub-text text-truncate" :title="formatTaskData(item)">{{ formatTaskData(item) }}</span>
                          </div>

                          <div class="info-row mark-row" v-if="item.mark">
                            <edit-outlined class="icon" />
                            <span class="sub-text" :title="item.mark">备注: {{ item.mark }}</span>
                          </div>
                        </div>

                        <div class="task-actions">
                          <a-tooltip title="立即运行一次">
                            <a-button 
                              shape="circle" size="small" 
                              class="action-btn run-btn"
                              @click="AtOnceRunTask(item)"
                            >
                              <caret-right-outlined />
                            </a-button>
                          </a-tooltip>

                          <a-tooltip title="编辑配置">
                            <a-button 
                              shape="circle" size="small" 
                              class="action-btn edit-btn"
                              @click="startEdit(item)"
                            >
                              <edit-outlined />
                            </a-button>
                          </a-tooltip>

                          <a-popconfirm
                            :title="item.paused ? '恢复这个任务？' : '暂停这个任务？'"
                            ok-text="确定"
                            cancel-text="取消"
                            @confirm="togglePause(item)"
                          >
                            <a-tooltip :title="item.paused ? '恢复' : '暂停'">
                              <a-button 
                                shape="circle" 
                                size="small" 
                                class="action-btn"
                                :class="item.paused ? 'resume-btn' : 'pause-btn'"
                              >
                                <play-circle-outlined v-if="item.paused" />
                                <pause-circle-outlined v-else />
                              </a-button>
                            </a-tooltip>
                          </a-popconfirm>

                          <a-button 
                            shape="circle" size="small" 
                            class="action-btn delete-btn"
                            @click="confirmRemove(item)"
                          >
                            <delete-outlined />
                          </a-button>
                        </div>
                      </a-card>
                    </a-list-item>
                  </template>
                </a-list>
              </template>
              <template v-else-if="taskCronList.length === 0">
                <div class="empty-state">
                  <img :src="catherineDutyImage" alt="凯瑟琳 Q 版值班插画" />
                  <div>
                    <h3>前台暂时没有排班</h3>
                    <p>添加一个定时任务，凯瑟琳就能开始值班记录。</p>
                  </div>
                </div>
              </template>
              <template v-else>
                <div class="empty-state filtered-empty-state">
                  <div>
                    <h3>无匹配筛选结果</h3>
                    <p>请调整关键词或状态条件。</p>
                    <a-button type="link" class="task-filter-empty-clear" @click="clearTaskFilters">清除筛选</a-button>
                  </div>
                </div>
              </template>
            </a-spin>
          </div>
        </a-col>
      </a-row>
    </div>

    <!-- 帮写弹窗只提供操作说明与提问模板，由用户自行粘贴生成的嘱托。 -->
    <a-modal v-model:open="aiMonitorNoteHelpOpen" title="AI 帮写监控嘱托" :width="680">
      <ol class="ai-monitor-note-help-steps">
        <li>点击「一键复制模板」。</li>
        <li>打开任意聊天 AI，把游戏截图、你的要求和这段模板一起发给它。</li>
        <li>把 AI 生成的文本直接复制粘贴回「备注」框即可。</li>
      </ol>
      <a-textarea
        :value="aiMonitorNotePromptTemplate"
        :auto-size="{ minRows: 10, maxRows: 16 }"
        readonly
        aria-label="监控嘱托提问模板"
      />
      <template #footer>
        <a-button type="primary" class="pink-btn" @click="copyAiMonitorNotePrompt">一键复制模板</a-button>
      </template>
    </a-modal>
  </div>
</template>

<script setup>
import { onBeforeUnmount, onMounted, reactive, ref, computed, watch } from 'vue' // 为绝区零账号读取补充卸载清理。
import { useRoute } from 'vue-router'
import { message, Modal } from 'ant-design-vue'
import dayjs from 'dayjs' // 用于统一处理调度表单的本地日期时间。
import TaskSchedulePicker from '@/components/TaskSchedulePicker.vue' // 在手机端失焦或关闭面板时提交合法时间输入。
// 监控表单及校验规则共用后端的任务名称和公开配置结构。
import AiMonitorCronFields from '@/components/AiMonitorCronFields.vue'
import MoongazerArtifactCronFields from '@/components/MoongazerArtifactCronFields.vue'
import { AI_MONITOR_TASK, aiMonitorDraft, aiMonitorDraftError, aiMonitorNotePromptTemplate, aiMonitorPayload, aiMonitorSummary } from '@/utils/aiMonitorCron.mjs'
import { 
  PlusCircleOutlined, 
  QuestionCircleOutlined, 
  ClockCircleOutlined, 
  FieldTimeOutlined,
  CodeOutlined,
  CaretRightOutlined,
  EditOutlined,
  DeleteOutlined,
  PlayCircleOutlined,
  PauseCircleOutlined,
  ReloadOutlined
} from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'
import { maskRoleUID } from '@/utils/mysPrivacy' // 任务摘要只脱敏展示 UID，提交参数仍保留原值。
import { getTaskDisplayName } from '@/utils/workshopDisplay.mjs' // 统一展示工坊队列名称，保留原有任务标识。
import ZzzRunOptions from '@/components/ZzzRunOptions.vue' // 复用绝区零运行选项组件。
import { zzzDefaultOptions, zzzErrorMessage, zzzOneDragonApi, zzzOptionsError } from '@/utils/zzzOneDragonApi' // 复用已鉴权的绝区零配置接口。
import { parseGenshinUpdateData, serializeGenshinUpdateData, formatGenshinUpdateDescription } from '@/utils/genshinUpdateCron.mjs'
import {
  BOT_COMMAND_TASK,
  BOT_COMMAND_CHANNEL_OPTIONS,
  parseBotCommandCronData,
  serializeBotCommandCronData,
  formatBotCommandDescription
} from '@/utils/botCommandCron.mjs'
import { parseOBSActionData, serializeOBSActionData, validateOBSActionData } from '@/utils/obsAutomation.mjs'
import { resolveEntry } from '@/utils/maa/maaPipeline'
import {
  getMaaCronEntryNames,
  getMaaPipelineRunRequirements,
  normalizeMaaCronController,
  parseMaaCronConfig,
  serializeMaaCronConfig
} from '@/utils/maa/maaCronConfig.mjs'
import catherineDutyImage from '@/assets/catherine-duty.webp'

// --- 逻辑部分保持原样 ---

const MAA_PIPELINE_TASK = 'Maa Pipeline'
const MAA_AUTO_ENTRY = '__auto__'
// 调度器与页面使用同一个任务名称，规则的名称可在自动化管理中独立修改。
const AUTOMATION_FLOW_TASK = '启动自动化流程'
// 望月任务名称与后端注册任务保持一致，任务元数据缺失时仍由页面提供兜底选项。
const MOONGAZER_ARTIFACT_TASK = '望月今日胚子检测'
const MOONGAZER_SUBSTAT_LABELS = {
  hp_: { label: '生命值', percent: true, values: [4.1, 4.7, 5.3, 5.8] },
  atk_: { label: '攻击力', percent: true, values: [4.1, 4.7, 5.3, 5.8] },
  def_: { label: '防御力', percent: true, values: [5.1, 5.8, 6.6, 7.3] },
  eleMas: { label: '元素精通', percent: false, values: [16, 19, 21, 23] },
  enerRech_: { label: '元素充能效率', percent: true, values: [4.5, 5.2, 5.8, 6.5] },
  critRate_: { label: '暴击率', percent: true, values: [2.7, 3.1, 3.5, 3.9] },
  critDMG_: { label: '暴击伤害', percent: true, values: [5.4, 6.2, 7.0, 7.8] }
}

const formState = reactive({
  id: 0,
  entry_id: '',
  name: '',
  spec: '',
  schedule_type: 'cron',
  schedule_config: '',
  data: '',
  mark: '',
  status: 1
})

const route = useRoute()

const presetSpecs = [
  { label: '每天 4:05', spec: '0 5 4 * * *' },
  { label: '每周一 4:00', spec: '0 0 4 ? * MON' },
  { label: '每天 23:30', spec: '0 30 23 * * *' },
  { label: '每5分钟', spec: '0 */5 * * * ?' }
]

// 调度方式选项与后端 schedule_type 保持一一对应，空类型的历史记录统一映射为 Cron。
const scheduleTypeOptions = [
  { label: 'Cron 表达式', value: 'cron' },
  { label: '固定间隔', value: 'interval' },
  { label: '每日任务', value: 'daily' },
  { label: '每周任务', value: 'weekly' },
  { label: '每月任务', value: 'monthly' },
  { label: '每年任务', value: 'yearly' },
  { label: '一次性任务', value: 'once' }
]

// 固定间隔单位限制为后端支持的四种时间单位，避免产生无法恢复的配置。
const intervalUnitOptions = [
  { label: '秒', value: 'second' },
  { label: '分钟', value: 'minute' },
  { label: '小时', value: 'hour' },
  { label: '天', value: 'day' }
]

// 星期值采用 ISO 约定，后端会转换成 Cron 的星期名称。
const weekdayOptions = [
  { label: '星期一', value: 1 },
  { label: '星期二', value: 2 },
  { label: '星期三', value: 3 },
  { label: '星期四', value: 4 },
  { label: '星期五', value: 5 },
  { label: '星期六', value: 6 },
  { label: '星期日', value: 7 }
]

// 月份选项用于每年任务的单选月份。
const monthOptions = Array.from({ length: 12 }, (_, index) => ({
  label: `${index + 1} 月`,
  value: index + 1
}))

// 时间输入兼容手动修改后未补零的时、分；首个格式负责统一显示，value-format 仍按原格式保存。
const scheduleClockInputFormats = ['HH:mm', 'HH:m', 'H:mm', 'H:m']
const scheduleDateMinuteInputFormats = scheduleClockInputFormats.map(format => `YYYY-MM-DD ${format}`)

// 首次执行时间还支持单数字秒或省略秒，回车后规范成 HH:mm:ss，避免解析失败恢复旧值。
const scheduleDateTimeInputFormats = [
  ...scheduleClockInputFormats.flatMap(format => [`YYYY-MM-DD ${format}:ss`, `YYYY-MM-DD ${format}:s`]),
  ...scheduleDateMinuteInputFormats
]

// 每日顺延分钟与后端 time.Duration 的最大值保持一致，避免前端提交必然失败的超大数值。
const dailyDelayMaxMinutes = 153721427

// 每次打开编辑器前先清空所有模式的草稿，避免上一条任务的日期时间污染当前任务。
const defaultScheduleFormValues = {
  intervalValue: 5,
  intervalUnit: 'minute',
  intervalStartAt: '',
  dailyTime: '04:05',
  dailyDelayMinutes: 0,
  weeklyWeekday: 1,
  weeklyTime: '04:00',
  monthlyDay: 1,
  monthlyTime: '04:00',
  yearlyMonth: 1,
  yearlyDay: 1,
  yearlyTime: '04:00',
  onceAt: ''
}

// 调度表单保存各模式的原始输入，切换模式时不会丢失当前模式的编辑值。
const scheduleForm = reactive({ ...defaultScheduleFormValues })
const scheduleFormError = ref('')

// 调度方式对应的表单标题，帮助用户在编辑时确认当前保存的方式。
const scheduleEditorLabel = computed(() => {
  const option = scheduleTypeOptions.find(item => item.value === formState.schedule_type)
  return option ? option.label : 'Cron 表达式'
})

// 将前端时间值拆分为 Cron 的时、分、秒字段，前端只编辑到分钟时秒固定为 0。
const splitScheduleClock = value => {
  const parts = String(value || '').split(':').map(Number)
  return {
    hour: Number.isFinite(parts[0]) ? parts[0] : 0,
    minute: Number.isFinite(parts[1]) ? parts[1] : 0,
    second: Number.isFinite(parts[2]) ? parts[2] : 0
  }
}

// 返回指定年月的最大日期，用于前端提前拦截无效的每年日期组合。
const scheduleDaysInMonth = (month, year = 2000) => dayjs(`${year}-${String(month).padStart(2, '0')}-01`).daysInMonth()

// 校验调度表单并返回用户可以直接修正的中文提示。
const getScheduleFormError = () => {
  const type = formState.schedule_type || 'cron'
  if (type === 'cron') {
    return formState.spec?.trim() ? '' : '请填写 Cron 表达式'
  }
  if (type === 'interval') {
    if (!Number.isInteger(Number(scheduleForm.intervalValue)) || Number(scheduleForm.intervalValue) <= 0) return '固定间隔数值必须是大于 0 的整数'
    if (!intervalUnitOptions.some(item => item.value === scheduleForm.intervalUnit)) return '请选择固定间隔单位'
    // 与后端的时长上限保持一致，避免保存超过 time.Duration 范围的数值。
    const unitSeconds = { second: 1, minute: 60, hour: 3600, day: 86400 }[scheduleForm.intervalUnit]
    if (Number(scheduleForm.intervalValue) > Math.floor(9223372036 / unitSeconds)) return '固定间隔数值过大，请缩小间隔'
    // 周期起点允许在过去；严格回写比对可拦截被日期库自动进位的无效日期。
    const startAt = String(scheduleForm.intervalStartAt || '').trim()
    if (startAt) {
      const parsed = dayjs(startAt.replace(' ', 'T'))
      const format = startAt.length === 16 ? 'YYYY-MM-DD HH:mm' : 'YYYY-MM-DD HH:mm:ss'
      if (!/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}(:\d{2})?$/.test(startAt) || !parsed.isValid() || parsed.format(format) !== startAt) return '请选择有效的首次执行日期和时间'
    }
    return ''
  }
  const clockValues = {
    daily: scheduleForm.dailyTime,
    weekly: scheduleForm.weeklyTime,
    monthly: scheduleForm.monthlyTime,
    yearly: scheduleForm.yearlyTime
  }
  if (['daily', 'weekly', 'monthly', 'yearly'].includes(type)) {
    if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(String(clockValues[type] || ''))) return '执行时间必须填写为 HH:mm'
  }
  if (type === 'daily' && (!Number.isSafeInteger(Number(scheduleForm.dailyDelayMinutes)) || Number(scheduleForm.dailyDelayMinutes) < 0 || Number(scheduleForm.dailyDelayMinutes) > dailyDelayMaxMinutes)) return '每日顺延分钟必须是 0 到有效范围内的整数'
  if (type === 'weekly' && !weekdayOptions.some(item => item.value === Number(scheduleForm.weeklyWeekday))) return '请选择星期几'
  if (type === 'monthly' && (!Number.isInteger(Number(scheduleForm.monthlyDay)) || Number(scheduleForm.monthlyDay) < 1 || Number(scheduleForm.monthlyDay) > 31)) return '每月日期必须是 1 到 31'
  if (type === 'yearly') {
    if (!monthOptions.some(item => item.value === Number(scheduleForm.yearlyMonth))) return '请选择月份'
    if (!Number.isInteger(Number(scheduleForm.yearlyDay)) || Number(scheduleForm.yearlyDay) < 1 || Number(scheduleForm.yearlyDay) > scheduleDaysInMonth(Number(scheduleForm.yearlyMonth))) return '所选月份没有这个日期'
  }
  if (type === 'once') {
    const value = String(scheduleForm.onceAt || '').trim()
    const parsed = dayjs(value.replace(' ', 'T'))
    const format = value.length === 16 ? 'YYYY-MM-DD HH:mm' : 'YYYY-MM-DD HH:mm:ss'
    if (!/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}(:\d{2})?$/.test(value) || !parsed.isValid() || parsed.format(format) !== value) return '请选择有效的一次性执行时间'
    if (!parsed.isAfter(dayjs())) return '一次性执行时间必须晚于当前时间'
  }
  return ''
}

// 将当前表单转换为后端约定的 JSON 配置，并生成列表中使用的规范 spec。
const syncScheduleForm = () => {
  const type = formState.schedule_type || 'cron'
  formState.schedule_type = type
  const error = getScheduleFormError()
  scheduleFormError.value = error
  if (error) return false
  if (type === 'cron') {
    formState.schedule_config = ''
    return true
  }
  if (type === 'interval') {
    const suffix = { second: 's', minute: 'm', hour: 'h', day: 'd' }[scheduleForm.intervalUnit]
    // 仅在选择起点时传递 start_at，编辑旧任务不会自动改变其调度节奏。
    const config = { value: Number(scheduleForm.intervalValue), unit: scheduleForm.intervalUnit }
    const startAt = String(scheduleForm.intervalStartAt || '').trim()
    if (startAt) config.start_at = dayjs(startAt.replace(' ', 'T')).format('YYYY-MM-DD HH:mm:ss')
    formState.schedule_config = JSON.stringify(config)
    formState.spec = `@every ${Number(scheduleForm.intervalValue)}${suffix}`
    return true
  }
  if (type === 'daily') {
    const clock = splitScheduleClock(scheduleForm.dailyTime)
    const delayMinutes = Number(scheduleForm.dailyDelayMinutes)
    formState.schedule_config = JSON.stringify({ time: scheduleForm.dailyTime, delay_minutes: delayMinutes })
    if (delayMinutes > 0) {
      const totalMinutes = 24 * 60 + delayMinutes
      const hours = Math.floor(totalMinutes / 60)
      const minutes = totalMinutes % 60
      formState.spec = `@every ${hours}h${minutes ? `${minutes}m` : ''}`
    } else {
      formState.spec = `0 ${clock.minute} ${clock.hour} * * *`
    }
    return true
  }
  if (type === 'weekly') {
    const clock = splitScheduleClock(scheduleForm.weeklyTime)
    const weekday = ['MON', 'TUE', 'WED', 'THU', 'FRI', 'SAT', 'SUN'][Number(scheduleForm.weeklyWeekday) - 1]
    formState.schedule_config = JSON.stringify({ weekday: Number(scheduleForm.weeklyWeekday), time: scheduleForm.weeklyTime })
    formState.spec = `0 ${clock.minute} ${clock.hour} * * ${weekday}`
    return true
  }
  if (type === 'monthly') {
    const clock = splitScheduleClock(scheduleForm.monthlyTime)
    formState.schedule_config = JSON.stringify({ day: Number(scheduleForm.monthlyDay), time: scheduleForm.monthlyTime })
    formState.spec = `0 ${clock.minute} ${clock.hour} ${Number(scheduleForm.monthlyDay)} * *`
    return true
  }
  if (type === 'yearly') {
    const clock = splitScheduleClock(scheduleForm.yearlyTime)
    formState.schedule_config = JSON.stringify({ month: Number(scheduleForm.yearlyMonth), day: Number(scheduleForm.yearlyDay), time: scheduleForm.yearlyTime })
    formState.spec = `0 ${clock.minute} ${clock.hour} ${Number(scheduleForm.yearlyDay)} ${Number(scheduleForm.yearlyMonth)} *`
    return true
  }
  if (type === 'once') {
    const parsed = dayjs(scheduleForm.onceAt.replace(' ', 'T'))
    formState.schedule_config = JSON.stringify({ at: parsed.format('YYYY-MM-DD HH:mm:ss') })
    formState.spec = parsed.format('YYYY-MM-DD HH:mm:ss')
    return true
  }
  return false
}

// 用户切换调度方式时立即刷新预览，Cron 模式则继续使用手工输入的 spec。
const handleScheduleTypeChange = value => {
  formState.schedule_type = value || 'cron'
  syncScheduleForm()
}

// 清理调度表单，新增任务默认回到原有 Cron 模式。
const resetScheduleForm = () => {
  formState.schedule_type = 'cron'
  formState.schedule_config = ''
  Object.assign(scheduleForm, defaultScheduleFormValues)
  scheduleFormError.value = ''
}

// 编辑任务时将后端保存的调度配置还原到对应控件，旧记录默认按 Cron 处理。
const applyScheduleForm = record => {
  // 先清空上一次编辑留下的所有模式值，再按当前记录回填需要的字段。
  Object.assign(scheduleForm, defaultScheduleFormValues)
  const type = scheduleTypeOptions.some(item => item.value === record?.schedule_type) ? record.schedule_type : 'cron'
  formState.schedule_type = type
  formState.schedule_config = String(record?.schedule_config || '')
  scheduleFormError.value = ''
  if (type === 'cron') return
  let config = {}
  try {
    config = JSON.parse(formState.schedule_config || '{}')
  } catch (error) {
    scheduleFormError.value = '历史调度配置不是合法 JSON，请重新选择调度方式'
    return
  }
  // 完整回填到秒，防止仅修改备注时意外移动固定间隔的周期起点。
  if (type === 'interval') Object.assign(scheduleForm, {
    intervalValue: Number(config.value) || 1,
    intervalUnit: config.unit || 'minute',
    intervalStartAt: String(config.start_at || '').replace('T', ' ')
  })
  if (type === 'daily') Object.assign(scheduleForm, {
    dailyTime: String(config.time || '04:05').slice(0, 5),
    dailyDelayMinutes: Number.isSafeInteger(Number(config.delay_minutes)) ? Number(config.delay_minutes) : 0
  })
  if (type === 'weekly') Object.assign(scheduleForm, { weeklyWeekday: Number(config.weekday) || 1, weeklyTime: String(config.time || '04:00').slice(0, 5) })
  if (type === 'monthly') Object.assign(scheduleForm, { monthlyDay: Number(config.day) || 1, monthlyTime: String(config.time || '04:00').slice(0, 5) })
  if (type === 'yearly') Object.assign(scheduleForm, { yearlyMonth: Number(config.month) || 1, yearlyDay: Number(config.day) || 1, yearlyTime: String(config.time || '04:00').slice(0, 5) })
  if (type === 'once') {
    // 一次性任务保留后端保存的秒数，编辑备注或参数时不改变原定执行时刻。
    const value = String(config.at || '').replace('T', ' ')
    const parsed = dayjs(value.replace(' ', 'T'))
    scheduleForm.onceAt = parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm:ss') : value
  }
  syncScheduleForm()
}

// 表单输入变化时同步非 Cron 模式的预览和 JSON 配置。
watch(scheduleForm, () => {
  if (formState.schedule_type !== 'cron') syncScheduleForm()
}, { deep: true })

const taskCronList = ref([])
// 排班卡片筛选只作用于右侧列表，保留原始任务列表用于统计和空状态判断。
const taskKeywordFilter = ref('')
const taskStatusFilter = ref('all')
const taskStatusOptions = [
  { label: '全部', value: 'all' },
  { label: '已启用', value: 'enabled' },
  { label: '已暂停', value: 'paused' }
]
const taskOptions = ref([])
const scriptQueues = ref([]) // 保存凯瑟琳工坊中可供定时任务选择的持久化队列。
const scriptQueueCronName = ref('') // 保存当前定时任务选择的脚本队列名称。
const scriptQueuesLoading = ref(false) // 指示脚本队列列表是否正在读取。
const scriptQueuesLoaded = ref(false) // 记录是否已经完成脚本队列首次加载。
const mysSignAccounts = ref([])
const mysSignAccountIDs = ref([])
const mysSignAccountsLoading = ref(false)
const mysSignAccountsLoaded = ref(false)
const mysSignAccountsError = ref('')
const oneDragonConfigItems = ref([])
const oneDragonGroupItems = ref([])
const obsInventory = ref({ scenes: [], inputs: [] })
const obsInventoryLoading = ref(false)
const maaWindows = ref([])
const maaAdbDevices = ref([])
const maaPipelineFiles = ref([])
const maaPipelineContent = ref({})
const maaCronExtra = ref({})
const maaAdvancedKeys = ref([])
const maaPipelineState = reactive({ file: '', status: 'idle', message: '' })
const macros = ref([])
const rdpProfiles = ref([])
const sessionActionCatalog = ref([])
const sessionActionLoading = ref(false)
const sessionActionStatusLoaded = ref(false)
const sessionActionStatus = reactive({ enabled: false, reason: '' })
const sessionActionForm = reactive({ profileId: '', actionId: '' })
const tableLoading = ref(false)
// 多次刷新并发时只接收最新请求，避免旧列表覆盖暂停或删除后的结果。
let taskListRequest = 0
const formLoading = ref(false)
const dropdownLoading = ref(false)
const oneDragonConfigLoading = ref(false)
const oneDragonGroupLoading = ref(false)
const editingTaskId = ref(null)
const maaLoading = reactive({ targets: false, pipelines: false, entries: false })
let maaEntryRequestId = 0
const maaCronForm = reactive({
  controller: 'win32',
  target: '',
  pipeline: '',
  entry: '',
  adbPath: '',
  agentPath: ''
})

const oneDragonGroupCronForm = reactive({
  config: '',
  groups: [],
  enabled: true
})

const oneDragonGroupStatusOptions = [
  { label: '开启配置组', value: true },
  { label: '关闭配置组', value: false }
]

const maaControllerOptions = [
  { label: 'Windows 窗口', value: 'win32' },
  { label: 'ADB 设备', value: 'adb' }
]

const isMaaPipelineName = name => {
  const value = String(name || '').trim().toLowerCase()
  return value === MAA_PIPELINE_TASK.toLowerCase() || (value.includes('maa') && value.includes('pipeline'))
}

const selectedTaskMeta = computed(() => {
  return taskOptions.value.find((item) => item.name === formState.name) || null
})

// 旧设置仅用于判断能否沿用已保存的 Key。切换任务立即丢弃上次输入的新密钥。
const isAiMonitorTask = computed(() => formState.name === AI_MONITOR_TASK)
const savedAiMonitor = ref(null)
const aiMonitorForm = reactive(aiMonitorDraft())
const resetAiMonitorForm = (saved = null) => {
  savedAiMonitor.value = saved
  Object.assign(aiMonitorForm, aiMonitorDraft(saved))
}

// 帮写模板独立展示，不修改备注，也不触发任务提交。
const aiMonitorNoteHelpOpen = ref(false)
const copyAiMonitorNotePrompt = async () => {
  try {
    let copied = false
    // 优先使用浏览器剪贴板接口，权限拒绝或接口不可用时继续尝试兼容方式。
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(aiMonitorNotePromptTemplate)
        copied = true
      }
    } catch {
      // 部分浏览器或非安全来源无法使用剪贴板接口，交由下方兼容逻辑处理。
    }

    if (!copied) {
      // 临时文本域在复制结束后立即移除，并恢复按钮焦点，方便继续操作弹窗。
      const textarea = document.createElement('textarea')
      const focusedElement = document.activeElement
      try {
        textarea.value = aiMonitorNotePromptTemplate
        textarea.readOnly = true
        textarea.style.cssText = 'position: fixed; left: -9999px; top: 0; opacity: 0;'
        document.body.appendChild(textarea)
        textarea.focus({ preventScroll: true })
        textarea.select()
        copied = document.execCommand('copy')
      } finally {
        textarea.remove()
        focusedElement?.focus?.({ preventScroll: true })
      }
      if (!copied) throw new Error('浏览器未允许复制')
    }
    message.success('已复制提问模板')
  } catch {
    message.error('复制失败，请手动全选复制')
  }
}

const isGenshinUpdateTask = computed(() => formState.name === '更新原神')
const genshinUpdateForm = reactive({ notify: false, shutdown: false })
const genshinUpdateParseError = ref('')
const resetGenshinUpdateForm = () => { Object.assign(genshinUpdateForm, { notify: false, shutdown: false }); genshinUpdateParseError.value = '' }
const applyGenshinUpdateData = data => {
  const parsed = parseGenshinUpdateData(data)
  Object.assign(genshinUpdateForm, { notify: parsed.notify, shutdown: parsed.shutdown })
  genshinUpdateParseError.value = parsed.error
}
const syncGenshinUpdateData = () => {
  if (!isGenshinUpdateTask.value) return
  genshinUpdateParseError.value = ''
  formState.data = serializeGenshinUpdateData(genshinUpdateForm)
}
// 判断当前是否为望月今日胚子检测任务。
const isBotCommandTask = computed(() => formState.name === BOT_COMMAND_TASK)
const botCommandForm = reactive({ channel: '', command: '' })
const botCommandParseError = ref('')
const resetBotCommandForm = () => {
  Object.assign(botCommandForm, { channel: '', command: '' })
  botCommandParseError.value = ''
}
const applyBotCommandData = data => {
  const parsed = parseBotCommandCronData(data)
  Object.assign(botCommandForm, { channel: parsed.channel, command: parsed.command })
  botCommandParseError.value = parsed.error
}
const syncBotCommandData = () => {
  if (!isBotCommandTask.value) return
  botCommandParseError.value = ''
  formState.data = serializeBotCommandCronData(botCommandForm)
}
const isMoongazerArtifactTask = computed(() => formState.name === MOONGAZER_ARTIFACT_TASK)
const moongazerArtifactForm = reactive({ uid: 0, substats: [] })
const resetMoongazerArtifactForm = () => {
  Object.assign(moongazerArtifactForm, { uid: 0, substats: [] })
}
// 将望月可视化表单序列化为后端约定的 data JSON。
const syncMoongazerArtifactData = () => {
  if (!isMoongazerArtifactTask.value) return
  const uid = Number(moongazerArtifactForm.uid)
  const substats = Array.isArray(moongazerArtifactForm.substats)
    ? moongazerArtifactForm.substats.map(item => ({ key: String(item?.key || ''), minValue: Number(item?.minValue) }))
    : []
  formState.data = JSON.stringify({
    uid: Number.isInteger(uid) && uid >= 0 ? uid : 0,
    substats
  })
}
// 编辑历史任务时回显 UID 和副词条；无效记录保留空条件并交给提交校验提示。
const applyMoongazerArtifactData = data => {
  let parsed = {}
  try {
    parsed = JSON.parse(String(data || '{}'))
  } catch (error) {
    parsed = {}
  }
  const uid = Number(parsed?.uid)
  const substats = Array.isArray(parsed?.substats)
    ? parsed.substats
      .filter(item => MOONGAZER_SUBSTAT_LABELS[item?.key])
      .map(item => ({ key: item.key, minValue: Number(item.minValue) }))
      .filter(item => MOONGAZER_SUBSTAT_LABELS[item.key].values.includes(item.minValue))
    : []
  Object.assign(moongazerArtifactForm, {
    uid: Number.isInteger(uid) && uid >= 0 ? uid : 0,
    substats
  })
  syncMoongazerArtifactData()
}
const isMaaPipelineTask = computed(() => isMaaPipelineName(formState.name))

const isSessionActionTask = computed(() => formState.name === '启动会话程序')

const isScriptQueueTask = computed(() => formState.name === '启动脚本队列') // 判断当前是否编辑脚本队列任务。

// 目录只保留展示和校验所需字段，值班表无需保存在流程编辑器中维护的整张图。
const isAutomationFlowTask = computed(() => formState.name === AUTOMATION_FLOW_TASK)
const automationFlows = ref(new Map())
const automationFlowStatus = ref('idle')
const automationFlowError = ref('')
const fetchAutomationFlows = async () => {
  if (automationFlowStatus.value === 'loading') return
  automationFlowStatus.value = 'loading'
  automationFlowError.value = ''
  try {
    const res = await apiMethods.getAutomationRules()
    if (!Array.isArray(res?.data)) throw new Error('流程目录格式无效')
    automationFlows.value = new Map(res.data.map(rule => [String(rule.id), { name: rule.name, enabled: rule.enabled }]))
    automationFlowStatus.value = 'ready'
  } catch (error) {
    automationFlowError.value = `读取自动化流程失败：${getTaskCronApiError(error)}`
    automationFlowStatus.value = 'error'
  }
}

// 只有成功获取的目录才能判断目标已删除，网络出错时保留原绑定并显示读取状态。
const automationFlowLabel = id => {
  const rule = automationFlows.value.get(id)
  const name = rule?.name || `流程 #${id}`
  if (automationFlowStatus.value === 'error') return `${name}（目录读取失败）`
  if (automationFlowStatus.value !== 'ready' && !rule) return `${name}（正在读取）`
  if (!rule) return `${name}（已删除）`
  return rule.enabled ? name : `${name}（已停用）`
}
const automationFlowOptions = computed(() => {
  const options = Array.from(automationFlows.value, ([id, rule]) => ({
    value: id, label: automationFlowLabel(id), disabled: !rule.enabled
  }))
  // 历史排班仍显示原目标；编辑时须主动选择一个可运行的流程。
  const id = formState.data
  if (isAutomationFlowTask.value && id && !automationFlows.value.has(id)) {
    options.push({ value: id, label: automationFlowLabel(id), disabled: true })
  }
  return options
})
const automationBindingError = computed(() => {
  if (automationFlowError.value) return automationFlowError.value
  if (automationFlowStatus.value !== 'ready') return '正在读取自动化流程'
  if (!formState.data) return '请选择自动化流程'
  const rule = automationFlows.value.get(formState.data)
  if (!rule) return '原流程已删除，请重新选择'
  return rule.enabled ? '' : '原流程已停用，请重新选择或在自动化管理中启用'
})

const isBgiLogCleanupTask = computed(() => formState.name === '清理bgi日志') // 判断当前是否编辑 BetterGI 日志清理任务。

const bgiLogRetentionDays = computed({ // 将数字控件与任务数据中的字符串参数互相转换。
  get: () => {
    const value = String(formState.data || '').trim()
    return /^[1-9]\d*$/.test(value) ? Number(value) : null
  },
  set: value => {
    formState.data = value === null || value === undefined ? '' : String(value)
  }
})

const sessionActionOptions = computed(() => sessionActionCatalog.value.map((item) => ({
  value: item.id,
  label: item.description ? `${item.name}（${item.description}）` : item.name
})))

const scriptQueueOptions = computed(() => scriptQueues.value.map(queue => ({ // 将后端队列记录转换为选择器选项。
  value: queue.name,
  label: `${queue.name}（${Array.isArray(queue.scripts) ? queue.scripts.length : 0} 个脚本）`
})))

const BGI_DESKTOP_AVATAR_TASK = '启动BGI桌面分身'
const BGI_DESKTOP_AVATAR_ONE_DRAGON_TASK = '启动BGI桌面分身并一条龙'
const isBgiDesktopAvatarTask = computed(() => formState.name === BGI_DESKTOP_AVATAR_TASK)
const isBgiDesktopAvatarOneDragonTask = computed(() => formState.name === BGI_DESKTOP_AVATAR_ONE_DRAGON_TASK)
const bgiDesktopAvatarForm = reactive({
  name: '',
  closeGenshin: false
})

const isOneDragonGroupStatusTask = computed(() => formState.name === '一条龙配置组开启/关闭')

const isMysSignInTask = computed(() => formState.name === '米游社签到')
const isZzzTask = computed(() => formState.name === 'ZZZ一条龙') // 与后端注册的任务类型保持一致。
const zzzCronForm = ref(zzzDefaultOptions()) // 保存定时任务专用运行选项。
const zzzUseDefaults = ref(true) // 新建任务默认沿用模块保存的运行选项。
const zzzSavedDefaults = ref(zzzDefaultOptions()) // 保留已保存默认值供切换模式时显示。
const zzzInstances = ref([]) // 保存当前安装内检测到的账号列表。
const zzzLoading = ref(false) // 指示绝区零账号和默认配置加载状态。
const zzzLoadError = ref('') // 展示安装未配置或配置读取失败。
const zzzParseError = ref('') // 防止静默覆盖无效的历史任务参数。
let zzzRequestVersion = 0 // 拒绝切换任务后返回的旧账号响应。
let zzzController = null // 保存当前绝区零账号请求的取消信号。
const resetZzzCronForm = () => { // 在新建、取消及切换任务时清理旧状态。
  zzzRequestVersion += 1; zzzController?.abort(); zzzLoading.value = false // 取消过时请求，避免覆盖其他任务。
  zzzUseDefaults.value = true; zzzCronForm.value = zzzDefaultOptions(); zzzParseError.value = ''; zzzLoadError.value = '' // 恢复默认模式并清除错误。
} // 结束绝区零表单复位。
const loadZzzCronOptions = async () => { // 异步读取保存配置和官方账号实例。
  const version = ++zzzRequestVersion // 为本次读取生成唯一版本。
  zzzController?.abort(); zzzController = new AbortController() // 刷新时取消上一轮未完成的读取。
  const options = { signal: zzzController.signal } // 为两项请求共享取消信号。
  zzzLoading.value = true; zzzLoadError.value = ''; zzzInstances.value = [] // 清除过期账号并展示加载状态。
  try { // 同时请求互不依赖的默认配置和账号列表。
    const [saved, accounts] = await Promise.all([zzzOneDragonApi.config(options), zzzOneDragonApi.instances(options)]) // 减少定时任务表单等待时间。
    if (version !== zzzRequestVersion || !isZzzTask.value) return // 拒绝已经切换任务或重新加载的响应。
    if (!saved.installDir) throw new Error('请先在绝区零一条龙页面配置安装目录') // 明确提示尚未配置模块的原因。
    zzzSavedDefaults.value = zzzDefaultOptions(saved); zzzInstances.value = accounts.instances || [] // 保存默认选项与可选账号。
    if (zzzUseDefaults.value) zzzCronForm.value = zzzDefaultOptions(saved) // 只更新默认模式，保留用户自定义任务选项。
  } catch (error) { // 让用户能够在原表单中刷新重试。
    if (version === zzzRequestVersion && isZzzTask.value) zzzLoadError.value = zzzErrorMessage(error, '绝区零账号读取失败') // 不回写被取消的旧请求。
  } finally { // 仅释放当前加载请求的状态。
    if (version === zzzRequestVersion) zzzLoading.value = false // 避免旧请求错误解锁新请求。
  } // 结束账号读取异常处理。
} // 结束绝区零定时配置读取。
const handleZzzDefaultsChange = () => { // 在默认和自定义选项之间切换。
  zzzParseError.value = '' // 用户明确选择新模式后清除旧参数错误。
  if (zzzUseDefaults.value) zzzCronForm.value = zzzDefaultOptions(zzzSavedDefaults.value) // 恢复已保存的默认选项。
} // 结束默认模式切换。
const applyZzzCronData = data => { // 编辑任务时恢复账号与关闭游戏选项。
  resetZzzCronForm() // 清理上一个任务的请求和选项。
  if (String(data || '').trim()) { // 空参数保持实时沿用模块默认值。
    zzzUseDefaults.value = false // 有参数的任务使用显式运行选项。
    try { // 校验后端任务保存的结构化参数。
      const parsed = JSON.parse(data) // 解析已有任务的参数对象。
      if (!parsed || !Array.isArray(parsed.instanceIds) || parsed.instanceIds.some(id => !Number.isInteger(id) || id < 1) || typeof parsed.closeGame !== 'boolean') throw new Error('参数格式无效') // 防止历史损坏参数被静默保存。
      zzzCronForm.value = zzzDefaultOptions(parsed) // 恢复具体账号与关闭游戏开关。
    } catch (error) { // 显示需要重新选择参数的提示。
      zzzParseError.value = '原任务参数无效，请重新选择运行选项或改用模块默认选项' // 阻止错误参数直接提交。
    } // 结束历史参数解析。
  } // 结束显式参数恢复。
  loadZzzCronOptions() // 异步校验当前安装中的账号。
} // 结束绝区零任务编辑恢复。
const syncZzzCronData = () => { // 通过现有任务数据字段保存参数。
  if (isZzzTask.value) formState.data = zzzUseDefaults.value ? '' : JSON.stringify(zzzDefaultOptions(zzzCronForm.value)) // 空数据实时沿用模块默认配置。
} // 结束定时任务参数序列化。
onBeforeUnmount(() => { zzzRequestVersion += 1; zzzController?.abort() }) // 页面离开后取消未完成的账号读取。

const mysSignAccountByID = computed(() => new Map(mysSignAccounts.value.map(account => [account.id, account])))

const enabledMysSignAccounts = computed(() => mysSignAccounts.value.filter(account => account.enabled))

const mysSignAccountOptions = computed(() => {
  // 定时签到同时支持国际服，标出 HoYoLAB 便于区分同名账号。
  const options = mysSignAccounts.value.map(account => ({
    value: account.id,
    label: `${account.name}${account.platform === 'os' ? ' · HoYoLAB' : ''} · UID ${account.uidMasked || '-'}${account.enabled ? '' : '（已停用）'}`,
    disabled: !account.enabled
  }))
  const knownIDs = new Set(options.map(option => option.value))
  mysSignAccountIDs.value.forEach(id => {
    if (!knownIDs.has(id)) {
      options.unshift({
        value: id,
        label: `账号已删除 · ID …${String(id).slice(-6)}`,
        disabled: true
      })
    }
  })
  return options
})

const oneDragonConfigOptions = computed(() => oneDragonConfigItems.value
  .filter(item => item?.supported !== false && String(item?.name || '').trim())
  .map(item => ({ value: item.name, label: item.name })))

const oneDragonGroupOptions = computed(() => {
  const current = Array.isArray(oneDragonGroupCronForm.groups) ? oneDragonGroupCronForm.groups : []
  const items = oneDragonGroupItems.value.map(item => ({
    value: item.name,
    // 参考 BgiConfig.vue 的任务分类，在选项中明确标记 BGI 内置任务。
    label: `${item.name}${item.builtIn ? ' · 内置任务' : ''}${item.enabled === false ? '（当前关闭）' : ''}`
  }))
  const known = new Set(items.map(item => item.value))
  current.forEach(name => {
    if (name && !known.has(name)) items.unshift({ value: name, label: `${name}（当前配置）` })
  })
  return items
})

const maaTargetLabel = computed(() => maaCronForm.controller === 'adb' ? 'ADB 设备' : 'Windows 窗口')

const maaTargetPlaceholder = computed(() => maaCronForm.controller === 'adb'
  ? '选择设备，或输入 127.0.0.1:5555'
  : '选择窗口，或输入窗口标题')

const maaTargetOptions = computed(() => {
  if (maaCronForm.controller === 'adb') {
    return maaAdbDevices.value.map((item) => {
      const address = String(item?.address || '').trim()
      const name = String(item?.name || '').trim()
      return { value: address, label: name && name !== address ? `${name}（${address}）` : address }
    }).filter(item => item.value)
  }
  return maaWindows.value.map((item) => {
    const windowName = String(item?.windowName || '').trim()
    const state = item?.minimized ? '已最小化' : item?.usable === false ? '暂不可用' : ''
    return { value: windowName, label: state ? `${windowName}（${state}）` : windowName }
  }).filter(item => item.value)
})

const maaPipelineOptions = computed(() => {
  const names = [...maaPipelineFiles.value]
  if (maaCronForm.pipeline && !names.includes(maaCronForm.pipeline)) names.unshift(maaCronForm.pipeline)
  return names.map(name => ({
    value: name,
    label: name === maaPipelineState.file && maaPipelineState.status === 'invalid' ? `${name}（已失效）` : name
  }))
})

const maaAutoEntry = computed(() => resolveEntry(maaPipelineContent.value || {}))

const maaRunRequirements = computed(() => getMaaPipelineRunRequirements(
  maaPipelineContent.value,
  maaCronForm.entry || maaAutoEntry.value
))

const maaTargetManaged = computed(() => maaPipelineState.status === 'valid' &&
  maaRunRequirements.value.targetMode !== 'external')

const maaTargetRequired = computed(() => !maaTargetManaged.value)

const maaTargetRequirementMessage = computed(() => maaRunRequirements.value.targetMode === 'pipeline'
  ? '这个 Pipeline 会在流程内获取和切换 Windows 窗口，不需要选择外部目标。'
  : '这个 Pipeline 不执行窗口或设备操作，不需要选择目标。')

const maaSelectedEntryExists = computed(() => {
  const entry = String(maaCronForm.entry || '').trim()
  if (!entry || maaPipelineState.status !== 'valid') return true
  return Object.prototype.hasOwnProperty.call(maaPipelineContent.value || {}, entry)
})

const maaEntryOptions = computed(() => {
  const names = getMaaCronEntryNames(maaPipelineContent.value)
  if (maaCronForm.entry && !names.includes(maaCronForm.entry)) names.unshift(maaCronForm.entry)
  return [
    {
      value: MAA_AUTO_ENTRY,
      label: maaAutoEntry.value ? `自动选择入口（${maaAutoEntry.value}）` : '自动选择入口'
    },
    ...names.map(name => ({
      value: name,
      label: !Object.prototype.hasOwnProperty.call(maaPipelineContent.value || {}, name)
        ? `${name}（已失效）`
        : name === maaAutoEntry.value ? `${name}（默认）` : name
    }))
  ]
})

const maaEntrySelection = computed({
  get: () => maaCronForm.entry || MAA_AUTO_ENTRY,
  set: value => { maaCronForm.entry = value === MAA_AUTO_ENTRY ? '' : String(value || '') }
})

const obsSceneOptions = computed(() => (obsInventory.value.scenes || []).map((scene) => ({
  value: scene.name,
  label: scene.current ? `${scene.name}（当前）` : scene.name
})))

const obsInputOptions = computed(() => (obsInventory.value.inputs || []).map((input) => ({ value: input.name, label: input.name })))

const obsSourceOptions = computed(() => {
  const names = new Set()
  ;(obsInventory.value.scenes || []).forEach((scene) => {
    ;(scene.items || []).forEach((item) => names.add(item.sourceName))
  })
  return [...names].sort().map((name) => ({ value: name, label: name }))
})

const getOBSTaskObject = () => parseOBSActionData(formState.data)

const getOBSTaskField = field => getOBSTaskObject()[field]

const updateOBSTaskJSON = patch => {
  // 将多个 OBS 选择器合并为 TaskCron 现有 data 字符串，无需修改数据库结构。
  formState.data = serializeOBSActionData(formState.data, patch)
}

const setOBSTaskScene = sceneName => {
  formState.data = JSON.stringify({ sceneName, sceneItemId: 0, enabled: true })
}

const obsTaskSceneItemOptions = computed(() => {
  const scene = (obsInventory.value.scenes || []).find((item) => item.name === getOBSTaskField('sceneName'))
  return (scene?.items || []).map((item) => ({ value: item.id, label: item.sourceName }))
})

const macroOptions = computed(() => macros.value.map((item) => ({
  value: item.id,
  label: `${item.name} (${item.eventCount || 0} 事件)`
})))

const rdpProfileOptions = computed(() => rdpProfiles.value.map((item) => {
  const domain = String(item.domain || '').trim()
  const username = String(item.username || '').trim()
  const account = domain && domain !== '.' ? `${domain}\\${username}` : username
  return {
    value: item.id,
    label: `${item.name} (${account})`
  }
}))

const taskParamLabel = computed(() => {
  if (isAiMonitorTask.value) return 'AI 监控配置' // 说明端点、模型和密钥属于当前任务。
  if (isMoongazerArtifactTask.value) return '胚子检测条件'
  if (isAutomationFlowTask.value) return '自动化流程'
  if (isZzzTask.value) return '绝区零运行选项' // 为绝区零表单提供明确的参数标题。
  if (!formState.name) {
    return '任务参数'
  }
  if (isMaaPipelineTask.value) {
    return 'Maa 运行配置'
  }
  if (isMysSignInTask.value) {
    return '签到账号'
  }
  return selectedTaskMeta.value?.param_required ? '任务参数' : '任务参数 (可选)'
})

const taskParamPlaceholder = computed(() => {
  if (!formState.name) {
    return '先选择任务类型，页面会提示参数写法'
  }
  return selectedTaskMeta.value?.param_placeholder || '通常留空'
})

const submitDisabled = computed(() => {
  if (!formState.name || getScheduleFormError()) return true
  if (isAutomationFlowTask.value) return Boolean(automationBindingError.value)
  if (isMoongazerArtifactTask.value) return false
  if (!isMysSignInTask.value) return false
  if (mysSignAccountsLoading.value || mysSignAccountsError.value || !mysSignAccountsLoaded.value) return true
  if (!mysSignAccountIDs.value.length) return true
  return mysSignAccountIDs.value.some(id => {
    const account = mysSignAccountByID.value.get(id)
    return !account || !account.enabled
  })
})

const isEditing = computed(() => editingTaskId.value !== null)

const activeTaskCount = computed(() => taskCronList.value.filter((item) => !item.paused).length)

const pausedTaskCount = computed(() => taskCronList.value.filter((item) => item.paused).length)

const sortedTaskCronList = computed(() => {
  return [...taskCronList.value].sort(compareTaskCronByNextTime)
})

// 关键词同时匹配任务原名、显示名、备注和卡片上的参数摘要。
const filteredTaskCronList = computed(() => {
  const keyword = taskKeywordFilter.value.trim().toLowerCase()
  return sortedTaskCronList.value.filter(item => {
    if (taskStatusFilter.value === 'enabled' && item.paused) return false
    if (taskStatusFilter.value === 'paused' && !item.paused) return false
    if (!keyword) return true
    const searchableText = [
      item.name,
      getTaskDisplayName(item.name),
      item.mark,
      formatTaskData(item)
    ].map(value => String(value || '').toLowerCase()).join('\n')
    return searchableText.includes(keyword)
  })
})

const hasTaskCronFilter = computed(() => Boolean(taskKeywordFilter.value.trim()) || taskStatusFilter.value !== 'all')

// 清除筛选后恢复原有按下次执行时间排序的完整卡片列表。
const clearTaskFilters = () => {
  taskKeywordFilter.value = ''
  taskStatusFilter.value = 'all'
}

const nextDutyTask = computed(() => {
  // 下一班只显示调度器提供了实际执行时间的任务。
  const nextTask = sortedTaskCronList.value.find((item) => !item.paused && item.name && item.next)
  if (!nextTask) {
    return '等待登记'
  }
  // 多个流程共用任务类型，下一班显示绑定的流程名，方便直接辨认。
  const name = nextTask.name === AUTOMATION_FLOW_TASK ? automationFlowLabel(nextTask.data) : nextTask.name
  return `${name} · ${nextTask.next}`
})

const compareTaskCronByNextTime = (a, b) => {
  const aSort = getTaskCronNextSortValue(a)
  const bSort = getTaskCronNextSortValue(b)
  if (aSort.group !== bSort.group) {
    return aSort.group - bSort.group
  }
  if (aSort.time !== bSort.time) {
    return aSort.time - bSort.time
  }
  const textOrder = aSort.text.localeCompare(bSort.text)
  if (textOrder !== 0) {
    return textOrder
  }
  return (Number(a?.id) || 0) - (Number(b?.id) || 0)
}

const formatTaskData = item => {
  if (item?.name === BGI_DESKTOP_AVATAR_TASK || item?.name === BGI_DESKTOP_AVATAR_ONE_DRAGON_TASK) {
    return formatBgiDesktopAvatarDescription(item.name, item.data)
  }
  if (item?.name === '更新原神') return formatGenshinUpdateDescription(item.data)
  if (item?.name === BOT_COMMAND_TASK) return formatBotCommandDescription(item.data)
  if (item?.name === AI_MONITOR_TASK) return aiMonitorSummary(item.aiMonitor) // 卡片和悬浮提示共用公开内容。
  if (item?.name === MOONGAZER_ARTIFACT_TASK) return formatMoongazerArtifactDescription(item.data)
  // 名称实时取自规则目录，改名或停用后均保留相同的排班引用。
  if (item?.name === AUTOMATION_FLOW_TASK) return automationFlowLabel(item.data)
  if (item?.name === '启动会话程序') {
    try {
      const data = JSON.parse(String(item?.data || '{}'))
      const profile = rdpProfiles.value.find(profileItem => profileItem.id === data.profileId)
      const action = sessionActionCatalog.value.find(actionItem => actionItem.id === data.actionId)
      return [profile?.name || data.profileId, action?.name || data.actionId].filter(Boolean).join(' · ') || '参数无效，请编辑任务'
    } catch (error) {
      return '参数无效，请编辑任务'
    }
  }
  if (item?.name === 'ZZZ一条龙') { // 将任务列表中的运行参数转换为可读说明。
    if (!String(item.data || '').trim()) return '使用绝区零模块默认选项' // 明确默认模式的动态读取行为。
    try { // 兼容已有任务记录的显示。
      const data = JSON.parse(item.data) // 读取结构化账号和关闭游戏选项。
      if (!Array.isArray(data?.instanceIds)) return '运行参数无效，请编辑任务' // 对损坏记录提供操作提示。
      return `${data.instanceIds.length ? `账号 ${data.instanceIds.join('、')}` : '沿用官方账号配置'} · ${data.closeGame ? '结束后关闭游戏' : '保留游戏'}` // 不向用户直接展示参数对象。
    } catch (error) { return '运行参数无效，请编辑任务' } // 历史错误记录不阻止列表渲染。
  } // 结束绝区零任务说明格式化。
  if (item?.name === '米游社签到') {
    try {
      const data = JSON.parse(String(item?.data || '{}'))
      const accountIDs = Array.isArray(data.accountIds) ? data.accountIds : []
      if (!accountIDs.length) return '未选择账号，需要编辑任务'
      return accountIDs.map(id => {
        const account = mysSignAccountByID.value.get(id)
        if (!account) return `账号已删除（…${String(id).slice(-6)}）`
        return account.enabled ? account.name : `${account.name}（已停用）`
      }).join('、')
    } catch (error) {
      return '账号参数无效，需要编辑任务'
    }
  }
  if (item?.name === '一条龙配置组开启/关闭') {
    try {
      const data = JSON.parse(String(item?.data || '{}'))
      const action = data.enabled === false ? '关闭' : '开启'
      const groups = Array.isArray(data.groups) ? data.groups.join('、') : ''
      return [data.config, action, groups].filter(Boolean).join(' · ')
    } catch (error) {
      return item?.data || ''
    }
  }
  if (!isMaaPipelineName(item?.name)) return item?.data || ''
  const config = parseMaaCronConfig(item?.data)
  const controller = config.controller === 'adb' ? 'ADB' : 'Windows'
  return [controller, config.target, config.pipeline, config.entry || '自动入口'].filter(Boolean).join(' · ')
}

// 将望月任务 JSON 转换为列表卡片可直接阅读的条件摘要。
const formatMoongazerArtifactDescription = data => {
  try {
    const parsed = JSON.parse(String(data || '{}'))
    const uid = Number(parsed?.uid)
    const account = Number.isInteger(uid) && uid > 0 ? `UID ${maskRoleUID(uid)}` : '全部账号'
    const conditions = Array.isArray(parsed?.substats)
      ? parsed.substats.map(item => {
        const definition = MOONGAZER_SUBSTAT_LABELS[item?.key]
        const value = Number(item?.minValue)
        if (!definition || !Number.isFinite(value)) return ''
        return `${definition.label} ≥ ${value}${definition.percent ? '%' : ''}`
      }).filter(Boolean)
      : []
    return conditions.length ? `${account} · ${conditions.join(' 且 ')}` : `${account} · 未选择副词条`
  } catch (error) {
    return '参数无效，请编辑任务'
  }
}

// 将任务调度配置转换为列表卡片中的简短中文说明，旧任务继续显示原始 Cron。
const formatTaskSchedule = item => {
  const type = item?.schedule_type || 'cron'
  if (type === 'cron') return `Cron：${item?.spec || ''}`
  let config = {}
  try {
    config = JSON.parse(String(item?.schedule_config || '{}'))
  } catch (error) {
    return `${type}：配置无效`
  }
  if (type === 'interval') {
    const unit = { second: '秒', minute: '分钟', hour: '小时', day: '天' }[config.unit] || config.unit || '单位'
    // 列表展示持久化的周期起点，便于确认每隔若干天的具体执行时刻。
    const start = config.start_at ? `（从 ${String(config.start_at).replace('T', ' ')} 起）` : ''
    return `固定间隔：${config.value || '-'} ${unit}${start}`
  }
  if (type === 'daily') {
    const delayMinutes = Number(config.delay_minutes) || 0
    const delay = delayMinutes > 0 ? `（每次执行顺延 ${delayMinutes} 分钟）` : ''
    return `每日：${String(config.time || '').slice(0, 5)}${delay}`
  }
  if (type === 'weekly') return `每周：${weekdayOptions.find(option => option.value === Number(config.weekday))?.label || '-'} ${String(config.time || '').slice(0, 5)}`
  if (type === 'monthly') return `每月：${config.day || '-'} 日 ${String(config.time || '').slice(0, 5)}`
  if (type === 'yearly') return `每年：${config.month || '-'} 月 ${config.day || '-'} 日 ${String(config.time || '').slice(0, 5)}`
  if (type === 'once') return `一次性：${String(config.at || item?.spec || '').replace('T', ' ').slice(0, 19)}`
  return item?.spec || ''
}

const getTaskCronNextSortValue = (item) => {
  if (item?.paused) {
    return {
      group: 2,
      time: Number.POSITIVE_INFINITY,
      text: ''
    }
  }

  const text = String(item?.next || '').trim()
  if (!text) {
    return {
      group: 1,
      time: Number.POSITIVE_INFINITY,
      text: ''
    }
  }

  return {
    group: 0,
    time: parseTaskCronNextTime(text),
    text
  }
}

const parseTaskCronNextTime = (value) => {
  const timestamp = Date.parse(value.includes('T') ? value : value.replace(' ', 'T'))
  return Number.isFinite(timestamp) ? timestamp : Number.POSITIVE_INFINITY
}

const fetchTaskList = async () => {
  // 记录本次刷新序号，数据、错误提示与加载状态都归属同一个请求。
  const request = ++taskListRequest
  tableLoading.value = true
  try {
    const list = await apiMethods.getTaskCronList()
    if (request !== taskListRequest) return
    taskCronList.value = Array.isArray(list)
      ? list.map(normalizeTaskCron)
      : []
    // 仅有流程排班时需要为列表查询流程名称，其他任务沿用原有加载方式。
    if (taskCronList.value.some(item => item.name === AUTOMATION_FLOW_TASK)) fetchAutomationFlows()
    if (taskCronList.value.some(item => item.name === '启动会话程序')) {
      fetchSessionActionOptions({ silent: true })
    }
  } catch (error) {
    if (request === taskListRequest) message.error('获取任务列表失败')
  } finally {
    if (request === taskListRequest) tableLoading.value = false
  }
}

const fetchTaskNameOptions = async () => {
  dropdownLoading.value = true
  try {
    const options = await apiMethods.getAvailableTaskCronNames()
    taskOptions.value = Array.isArray(options)
      ? options.map(normalizeTaskOption).filter((item) => item.name)
      : []
    // 后端元数据暂未包含望月任务时，先提供完整的前端表单入口。
    if (!taskOptions.value.some(item => item.name === MOONGAZER_ARTIFACT_TASK)) {
      taskOptions.value.push({
        name: MOONGAZER_ARTIFACT_TASK,
        param_required: true,
        param_placeholder: '选择账号和至少一个副词条',
        param_format: '{"uid":0,"substats":[{"key":"critRate_","minValue":3.1}]}',
        param_example: '{"uid":0,"substats":[{"key":"critRate_","minValue":3.1}]}',
        param_tip: '检测望月账号中的圣遗物胚子，所有已勾选副词条都必须达到最低档位。'
      })
    }
  } catch (error) {
    message.error('获取可用任务名称失败')
    // 任务元数据接口失败时仍保留望月表单入口，方便已知任务直接配置。
    taskOptions.value = [{
      name: MOONGAZER_ARTIFACT_TASK,
      param_required: true,
      param_placeholder: '选择账号和至少一个副词条',
      param_format: '{"uid":0,"substats":[{"key":"critRate_","minValue":3.1}]}',
      param_example: '{"uid":0,"substats":[{"key":"critRate_","minValue":3.1}]}',
      param_tip: '检测望月账号中的圣遗物胚子，所有已勾选副词条都必须达到最低档位。'
    }]
  } finally {
    dropdownLoading.value = false
  }
}

const fetchScriptQueues = async ({ silent = false } = {}) => { // 读取持久化脚本队列供页面选择。
  if (scriptQueuesLoading.value) return // 避免重复发起相同请求。
  scriptQueuesLoading.value = true // 显示队列选择器加载状态。
  try { // 请求凯瑟琳工坊服务的队列列表。
    const response = await apiMethods.getTaskCronScriptQueues() // 使用定时任务专用的鉴权接口。
    const list = Array.isArray(response) ? response : Array.isArray(response?.data) ? response.data : [] // 兼容数组和 data 包装返回。
    scriptQueues.value = list.filter(item => String(item?.name || '').trim()).map(item => ({ ...item, name: String(item.name).trim() })) // 清理无效队列名称。
    scriptQueuesLoaded.value = true // 标记首次读取完成。
  } catch (error) { // 读取失败时保留已有选择，避免编辑历史任务被覆盖。
    if (!silent) message.warning(error?.error || error?.message || '读取工坊队列失败') // 仅主动刷新时提示错误。
  } finally { // 无论成功失败都释放加载状态。
    scriptQueuesLoading.value = false // 结束队列加载状态。
  }
}

const ensureScriptQueues = () => { // 选择器首次获得焦点时懒加载队列。
  if (!scriptQueuesLoaded.value && !scriptQueuesLoading.value) fetchScriptQueues({ silent: true }) // 避免页面进入时增加额外请求。
}

const applyScriptQueueCronData = data => { // 编辑任务时恢复保存的队列名称。
  scriptQueueCronName.value = String(data || '').trim() // 定时任务 data 直接保存队列名称。
  ensureScriptQueues() // 同时准备下拉选项以便用户重新选择。
}

const syncScriptQueueCronData = () => { // 将队列选择器值同步回通用任务参数字段。
  if (isScriptQueueTask.value) formState.data = String(scriptQueueCronName.value || '').trim() // 保持后端现有字符串参数结构。
}

const fetchMysSignAccounts = async ({ silent = false } = {}) => { // 读取米游社账号供签到任务使用。
  if (mysSignAccountsLoading.value) return // 避免重复读取账号。
  mysSignAccountsLoading.value = true
  mysSignAccountsError.value = ''
  try {
    const response = await apiMethods.getMysSignAccounts()
    mysSignAccounts.value = Array.isArray(response?.accounts) ? response.accounts : []
    mysSignAccountsLoaded.value = true
  } catch (error) {
    mysSignAccounts.value = []
    mysSignAccountsLoaded.value = false
    mysSignAccountsError.value = error?.message || error?.error || '无法读取米游社签到账号'
    if (!silent) message.error(mysSignAccountsError.value)
  } finally {
    mysSignAccountsLoading.value = false
  }
}

const ensureMysSignAccounts = () => {
  if (!mysSignAccountsLoaded.value && !mysSignAccountsLoading.value) fetchMysSignAccounts()
}

const selectAllMysSignAccounts = () => {
  mysSignAccountIDs.value = enabledMysSignAccounts.value.map(account => account.id)
}

const clearMysSignAccounts = () => {
  mysSignAccountIDs.value = []
}

const fetchOneDragonConfigs = async ({ silent = false } = {}) => {
  if (oneDragonConfigLoading.value) return
  oneDragonConfigLoading.value = true
  try {
    const response = await apiMethods.getBgiConfigAll()
    const items = Array.isArray(response?.data?.items) ? response.data.items : []
    oneDragonConfigItems.value = items.filter(item => item?.supported !== false)
    if (!silent && !oneDragonConfigItems.value.length) message.warning('没有可用的新版一条龙配置')
  } catch (error) {
    oneDragonConfigItems.value = []
    if (!silent) message.warning('读取一条龙配置失败')
  } finally {
    oneDragonConfigLoading.value = false
  }
}

const fetchOneDragonGroups = async (configName, { silent = false } = {}) => {
  const name = String(configName || '').trim()
  if (!name) {
    oneDragonGroupItems.value = []
    return
  }
  oneDragonGroupLoading.value = true
  try {
    const response = await apiMethods.getBgiConfigGroups(name)
    const items = Array.isArray(response?.data) ? response.data : []
    oneDragonGroupItems.value = items
      // 同时保留内置任务标记和当前启用状态，供选择器展示并兼容历史任务值。
      .map(item => ({
        name: String(item?.name || '').trim(),
        enabled: item?.enabled !== false,
        builtIn: item?.builtIn === true
      }))
      .filter(item => item.name)
  } catch (error) {
    oneDragonGroupItems.value = []
    if (!silent) message.warning('读取一条龙配置组失败')
  } finally {
    oneDragonGroupLoading.value = false
  }
}

const ensureOneDragonConfigs = () => {
  if (!oneDragonConfigItems.value.length) fetchOneDragonConfigs({ silent: true })
}

const ensureOneDragonGroups = () => {
  if (oneDragonGroupCronForm.config && !oneDragonGroupItems.value.length) {
    fetchOneDragonGroups(oneDragonGroupCronForm.config, { silent: true })
  }
}

const handleOneDragonConfigChange = value => {
  oneDragonGroupCronForm.config = String(value || '').trim()
  oneDragonGroupCronForm.groups = []
  oneDragonGroupItems.value = []
  if (oneDragonGroupCronForm.config) fetchOneDragonGroups(oneDragonGroupCronForm.config)
}

const fetchMacros = async () => {
  try {
    const res = await apiMethods.getMacros()
    macros.value = Array.isArray(res?.data) ? res.data : []
  } catch (error) {
    macros.value = []
  }
}

const fetchRDPProfiles = async () => {
  try {
    const res = await apiMethods.oneRemoteGetProfiles()
    rdpProfiles.value = Array.isArray(res?.data) ? res.data : []
  } catch (error) {
    rdpProfiles.value = []
  }
}

const unwrapSessionActionResponse = response => response?.data ?? response ?? {}

const fetchSessionActionOptions = async ({ silent = false } = {}) => {
  if (sessionActionLoading.value) return
  sessionActionLoading.value = true
  sessionActionStatusLoaded.value = false
  try {
    const statusResponse = await apiMethods.sessionActionsStatus()
    const status = unwrapSessionActionResponse(statusResponse)
    sessionActionStatus.enabled = Boolean(status?.enabled)
    const reasons = Array.isArray(status?.reasons) ? status.reasons : []
    const reasonLabels = {
      SESSION_ACTIONS_DISABLED: '会话程序开关未启用',
      RDP_FEATURE_DISABLED: '内置 RDP 未启用',
      EMBEDDED_MODE_REQUIRED: '1Remote 当前不是内置模式',
      STRONG_CREDENTIALS_REQUIRED: '管理员密码配置不符合要求',
      TASK_SCHEDULER_UNAVAILABLE: 'Windows 任务计划程序当前不可用'
    }
    sessionActionStatus.reason = reasons.map(item => reasonLabels[item] || item).join('；') || String(status?.reason || '')
    sessionActionStatusLoaded.value = true
    if (!sessionActionStatus.enabled) {
      sessionActionCatalog.value = []
      rdpProfiles.value = []
      if (!silent) message.warning(sessionActionStatus.reason || '会话程序功能当前不可用')
      return
    }
    const [profilesResponse, catalogResponse] = await Promise.all([
      apiMethods.oneRemoteGetProfiles(),
      apiMethods.sessionActionsCatalog()
    ])
    rdpProfiles.value = Array.isArray(profilesResponse?.data) ? profilesResponse.data : []
    const catalog = unwrapSessionActionResponse(catalogResponse)
    sessionActionCatalog.value = Array.isArray(catalog) ? catalog : []
  } catch (error) {
    sessionActionStatusLoaded.value = true
    sessionActionStatus.enabled = false
    sessionActionStatus.reason = error?.error || error?.message || '读取会话程序配置失败'
    sessionActionCatalog.value = []
    rdpProfiles.value = []
    if (!silent) message.warning(sessionActionStatus.reason)
  } finally {
    sessionActionLoading.value = false
  }
}

const ensureSessionActionOptions = () => {
  if (!sessionActionStatusLoaded.value && !sessionActionLoading.value) {
    fetchSessionActionOptions({ silent: true })
  }
}

const resetSessionActionForm = () => {
  sessionActionForm.profileId = ''
  sessionActionForm.actionId = ''
}

const syncSessionActionData = () => {
  if (!isSessionActionTask.value) return
  formState.data = JSON.stringify({
    profileId: String(sessionActionForm.profileId || '').trim(),
    actionId: String(sessionActionForm.actionId || '').trim()
  })
}

const applySessionActionData = data => {
  let parsed = {}
  try {
    parsed = JSON.parse(String(data || '{}'))
  } catch (error) {
    parsed = {}
  }
  sessionActionForm.profileId = String(parsed.profileId || '').trim()
  sessionActionForm.actionId = String(parsed.actionId || '').trim()
  ensureSessionActionOptions()
}

const fetchOBSInventory = async () => {
  // OBS 离线不阻止编辑已有任务，只是不提供新的资源候选项。
  if (obsInventoryLoading.value) return
  obsInventoryLoading.value = true
  try {
    const response = await apiMethods.GetOBSInventory()
    obsInventory.value = {
      scenes: Array.isArray(response?.msg?.scenes) ? response.msg.scenes : [],
      inputs: Array.isArray(response?.msg?.inputs) ? response.msg.inputs : []
    }
  } catch (error) {
    obsInventory.value = { scenes: [], inputs: [] }
  } finally {
    obsInventoryLoading.value = false
  }
}

const resetMaaCronForm = () => {
  Object.assign(maaCronForm, {
    controller: 'win32',
    target: '',
    pipeline: '',
    entry: '',
    adbPath: '',
    agentPath: ''
  })
  maaCronExtra.value = {}
  maaPipelineContent.value = {}
  Object.assign(maaPipelineState, { file: '', status: 'idle', message: '' })
  maaAdvancedKeys.value = []
}

const parseBgiDesktopAvatarParam = (taskName, rawData) => {
  const trimmed = String(rawData || '').trim()
  if (!trimmed) {
    return { name: '', closeGenshin: false }
  }
  if (trimmed.startsWith('{')) {
    try {
      const parsed = JSON.parse(trimmed)
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
        return {
          name: taskName === BGI_DESKTOP_AVATAR_ONE_DRAGON_TASK ? String(parsed.name || '').trim() : '',
          closeGenshin: Boolean(parsed.closeGenshin)
        }
      }
    } catch (error) {
      return { name: '', closeGenshin: false }
    }
  }
  if (taskName === BGI_DESKTOP_AVATAR_ONE_DRAGON_TASK) {
    return { name: trimmed, closeGenshin: false }
  }
  return { name: '', closeGenshin: false }
}

const resetBgiDesktopAvatarForm = () => {
  Object.assign(bgiDesktopAvatarForm, { name: '', closeGenshin: false })
}

const syncBgiDesktopAvatarData = () => {
  if (isBgiDesktopAvatarTask.value) {
    formState.data = JSON.stringify({ closeGenshin: Boolean(bgiDesktopAvatarForm.closeGenshin) })
    return
  }
  if (isBgiDesktopAvatarOneDragonTask.value) {
    formState.data = JSON.stringify({
      name: String(bgiDesktopAvatarForm.name || '').trim(),
      closeGenshin: Boolean(bgiDesktopAvatarForm.closeGenshin)
    })
  }
}

const applyBgiDesktopAvatarData = (taskName, data) => {
  const parsed = parseBgiDesktopAvatarParam(taskName, data)
  Object.assign(bgiDesktopAvatarForm, parsed)
  syncBgiDesktopAvatarData()
}

const formatBgiDesktopAvatarDescription = (taskName, data) => {
  const parsed = parseBgiDesktopAvatarParam(taskName, data)
  if (taskName === BGI_DESKTOP_AVATAR_TASK) {
    return parsed.closeGenshin ? '启动前关闭主桌面原神' : '启动前保留主桌面原神'
  }
  return `${parsed.name || '未填一条龙'} · ${parsed.closeGenshin ? '关闭主桌面原神' : '保留主桌面原神'}`
}

const resetOneDragonGroupCronForm = () => {
  Object.assign(oneDragonGroupCronForm, { config: '', groups: [], enabled: true })
  oneDragonGroupItems.value = []
}

const resetMysSignInCronForm = () => {
  mysSignAccountIDs.value = []
}

const syncMysSignInCronData = () => {
  if (!isMysSignInTask.value) return
  formState.data = JSON.stringify({
    accountIds: [...new Set(mysSignAccountIDs.value.map(id => String(id || '').trim()).filter(Boolean))]
  })
}

const applyMysSignInCronData = data => {
  let accountIDs = []
  try {
    const parsed = JSON.parse(String(data || '{}'))
    if (Array.isArray(parsed.accountIds)) {
      accountIDs = [...new Set(parsed.accountIds.map(id => String(id || '').trim()).filter(Boolean))]
    }
  } catch (error) {
    accountIDs = []
  }
  mysSignAccountIDs.value = accountIDs
  syncMysSignInCronData()
}

const syncOneDragonGroupCronData = () => {
  if (!isOneDragonGroupStatusTask.value) return
  formState.data = JSON.stringify({
    config: String(oneDragonGroupCronForm.config || '').trim(),
    groups: [...new Set((oneDragonGroupCronForm.groups || []).map(item => String(item || '').trim()).filter(Boolean))],
    enabled: oneDragonGroupCronForm.enabled !== false
  })
}

const applyOneDragonGroupCronData = data => {
  let parsed = {}
  try {
    parsed = JSON.parse(String(data || '{}'))
  } catch (error) {
    parsed = {}
  }
  Object.assign(oneDragonGroupCronForm, {
    config: String(parsed.config || parsed.configName || '').trim(),
    groups: Array.isArray(parsed.groups)
      ? [...new Set(parsed.groups.map(item => String(item || '').trim()).filter(Boolean))]
      : [],
    enabled: parsed.enabled !== false
  })
  if (oneDragonGroupCronForm.config) fetchOneDragonGroups(oneDragonGroupCronForm.config, { silent: true })
  syncOneDragonGroupCronData()
}

const syncMaaCronData = () => {
  if (!isMaaPipelineTask.value) return
  formState.data = serializeMaaCronConfig({ ...maaCronForm, extra: maaCronExtra.value })
}

const applyMaaCronData = data => {
  const parsed = parseMaaCronConfig(data)
  Object.assign(maaCronForm, {
    controller: parsed.controller,
    target: parsed.target,
    pipeline: parsed.pipeline,
    entry: parsed.entry,
    adbPath: parsed.adbPath,
    agentPath: parsed.agentPath
  })
  maaCronExtra.value = parsed.extra || {}
  syncMaaCronData()
}

const unwrapMaaList = (response, key) => {
  const data = response?.data || []
  if (Array.isArray(data)) return data
  return Array.isArray(data?.[key]) ? data[key] : []
}

const isMissingMaaScanEndpoint = error => {
  const status = Number(error?.response?.status || error?.statusCode || error?.status)
  if ([404, 405, 501].includes(status)) return true
  const detail = String(error?.message || error?.error || error || '').toLowerCase()
  return detail.includes('404 page not found') || detail.includes('cannot post /api/maa/targets/scan')
}

const refreshMaaTargets = async ({ silent = false } = {}) => {
  if (maaLoading.targets) return
  maaLoading.targets = true
  const controller = normalizeMaaCronController(maaCronForm.controller)
  try {
    let response
    try {
      response = await apiMethods.maaScanTargets(controller === 'adb'
        ? {
            controller: 'adb',
            Controller: 'adb',
            adbPath: maaCronForm.adbPath,
            AdbPath: maaCronForm.adbPath,
            adbAddress: '',
            AdbAddress: ''
          }
        : { controller: 'win32', Controller: 'win32', windowName: '', WindowName: '' })
    } catch (error) {
      // 只有旧后端不存在扫描接口时才回退；扫描参数错误必须直接提示，避免误用全局 ADB 配置。
      if (!isMissingMaaScanEndpoint(error) || (controller === 'adb' && String(maaCronForm.adbPath || '').trim())) {
        throw error
      }
      response = controller === 'adb' ? await apiMethods.maaAdbDevices() : await apiMethods.maaWindows()
    }
    const list = unwrapMaaList(response, controller === 'adb' ? 'devices' : 'windows')
    if (controller === 'adb') maaAdbDevices.value = list
    else maaWindows.value = list
    if (!silent) message.success(`扫描完成，共找到 ${list.length} 个${controller === 'adb' ? '设备' : '窗口'}`)
  } catch (error) {
    if (!silent) message.warning(error?.message || error?.error || `扫描${maaTargetLabel.value}失败，可直接手动输入`)
  } finally {
    maaLoading.targets = false
    if (controller !== maaCronForm.controller) ensureMaaTargets()
  }
}

const loadMaaEntryOptions = async (file, { preserveEntry = true, silent = false } = {}) => {
  const pipeline = String(file || '').trim()
  const requestId = ++maaEntryRequestId
  if (!preserveEntry) maaCronForm.entry = ''
  if (!pipeline) {
    maaPipelineContent.value = {}
    Object.assign(maaPipelineState, { file: '', status: 'idle', message: '' })
    maaLoading.entries = false
    return
  }
  maaLoading.entries = true
  Object.assign(maaPipelineState, { file: pipeline, status: 'loading', message: '' })
  try {
    const response = await apiMethods.maaReadPipeline(pipeline)
    if (requestId !== maaEntryRequestId || maaCronForm.pipeline !== pipeline) return
    const content = response?.data?.content
    maaPipelineContent.value = content && typeof content === 'object' && !Array.isArray(content) ? content : {}
    if (Object.keys(maaPipelineContent.value).length) {
      Object.assign(maaPipelineState, { file: pipeline, status: 'valid', message: '' })
    } else {
      Object.assign(maaPipelineState, { file: pipeline, status: 'invalid', message: 'Pipeline 中没有可执行节点' })
    }
  } catch (error) {
    if (requestId !== maaEntryRequestId || maaCronForm.pipeline !== pipeline) return
    maaPipelineContent.value = {}
    Object.assign(maaPipelineState, {
      file: pipeline,
      status: 'invalid',
      message: error?.message || error?.error || 'Pipeline 文件不存在或无法读取'
    })
    if (!silent) message.warning(error?.message || error?.error || '读取 Pipeline 节点失败')
  } finally {
    if (requestId === maaEntryRequestId) maaLoading.entries = false
  }
}

const refreshMaaPipelines = async ({ silent = false, loadEntries = true } = {}) => {
  if (maaLoading.pipelines) return
  maaLoading.pipelines = true
  try {
    const response = await apiMethods.maaPipelines()
    maaPipelineFiles.value = unwrapMaaList(response, 'pipelines').map(item => String(item || '').trim()).filter(Boolean)
    if (!silent) message.success(`已读取 ${maaPipelineFiles.value.length} 个 Pipeline`)
  } catch (error) {
    if (!silent) message.warning(error?.message || error?.error || '读取 Pipeline 列表失败')
  } finally {
    maaLoading.pipelines = false
  }
  if (loadEntries && maaCronForm.pipeline) {
    await loadMaaEntryOptions(maaCronForm.pipeline, { preserveEntry: true, silent })
  }
}

const ensureMaaTargets = () => {
  const list = maaCronForm.controller === 'adb' ? maaAdbDevices.value : maaWindows.value
  if (!list.length) refreshMaaTargets({ silent: true })
}

const ensureMaaPipelines = () => {
  if (!maaPipelineFiles.value.length) refreshMaaPipelines({ silent: true })
}

const handleMaaControllerChange = value => {
  maaCronForm.controller = normalizeMaaCronController(value)
  maaCronForm.target = ''
  ensureMaaTargets()
}

const handleMaaPipelineChange = value => {
  loadMaaEntryOptions(value, { preserveEntry: false })
}

const loadMaaCronOptions = async () => {
  await Promise.all([
    refreshMaaTargets({ silent: true }),
    refreshMaaPipelines({ silent: true, loadEntries: true })
  ])
}

const handleTaskNameChange = name => {
  resetAiMonitorForm() // 结束上一个监控任务的编辑，清空未提交的密钥。
  resetBotCommandForm()
  resetZzzCronForm() // 切换任务时取消旧绝区零配置读取。
  if (name === 'ZZZ一条龙') loadZzzCronOptions() // 选择绝区零任务后加载默认配置和账号。
  formState.data = ''
  if (name === AUTOMATION_FLOW_TASK) fetchAutomationFlows()
  resetSessionActionForm()
  scriptQueueCronName.value = '' // 切换任务时清理旧的脚本队列选择。
  resetMaaCronForm()
  resetBgiDesktopAvatarForm()
  resetOneDragonGroupCronForm()
  resetMysSignInCronForm()
  resetMoongazerArtifactForm()
  if (name === BGI_DESKTOP_AVATAR_TASK) {
    syncBgiDesktopAvatarData()
  }
  if (name === BGI_DESKTOP_AVATAR_ONE_DRAGON_TASK) {
    syncBgiDesktopAvatarData()
    fetchOneDragonConfigs({ silent: true })
  }
  if (isMaaPipelineName(name)) {
    syncMaaCronData()
    loadMaaCronOptions()
  }
  if (name === '一条龙配置组开启/关闭') {
    syncOneDragonGroupCronData()
    fetchOneDragonConfigs({ silent: true })
  }
  if (name === '米游社签到') {
    syncMysSignInCronData()
    fetchMysSignAccounts({ silent: true })
  }
  if (name === MOONGAZER_ARTIFACT_TASK) {
    syncMoongazerArtifactData()
  }
  if (name === '启动会话程序') {
    syncSessionActionData()
    fetchSessionActionOptions({ silent: true })
  }
  if (String(name || '').toLowerCase().includes('obs')) {
    fetchOBSInventory()
  }
}

watch(maaCronForm, () => {
  syncMaaCronData()
}, { deep: true })

watch(bgiDesktopAvatarForm, () => {
  syncBgiDesktopAvatarData()
}, { deep: true })

watch(oneDragonGroupCronForm, () => {
  syncOneDragonGroupCronData()
}, { deep: true })

watch(mysSignAccountIDs, () => {
  syncMysSignInCronData()
}, { deep: true })

// 望月表单每次变更都同步为后端要求的 JSON 字符串。
watch(moongazerArtifactForm, () => {
  syncMoongazerArtifactData()
}, { deep: true })

watch(sessionActionForm, () => {
  syncSessionActionData()
}, { deep: true })

watch(maaTargetManaged, value => {
  if (value) maaCronForm.controller = 'win32'
})

const filterMacroOption = (input, option) => {
  const q = String(input || '').toLowerCase()
  return String(option?.value || '').toLowerCase().includes(q) ||
    String(option?.label || '').toLowerCase().includes(q)
}

const filterRDPProfileOption = (input, option) => {
  const q = String(input || '').toLowerCase()
  return String(option?.value || '').toLowerCase().includes(q) ||
    String(option?.label || '').toLowerCase().includes(q)
}

const normalizeTaskOption = (item) => {
  if (typeof item === 'string') {
    return {
      name: item,
      param_required: false,
      param_placeholder: '通常留空',
      param_format: '',
      param_example: '',
      param_tip: '这个任务暂时没有额外参数说明。'
    }
  }

  return {
    name: item?.name || '',
    param_required: Boolean(item?.param_required),
    param_placeholder: item?.param_placeholder || '通常留空',
    param_format: item?.param_format || '',
    param_example: item?.param_example || '',
    param_tip: item?.param_tip || '这个任务暂时没有额外参数说明。'
  }
}

const comeBack = () => {
  window.location.href = '/'
}

const openCronTool = () => {
  window.open('https://cron.ciding.cc/', '_blank')
}

const handleSubmitTask = async () => {
  if (!syncScheduleForm()) {
    message.warning(scheduleFormError.value)
    return
  }
  syncZzzCronData() // 提交前将绝区零可视化选项写入任务参数。
  if (submitDisabled.value) {
    message.warning(scheduleFormError.value || '请选择任务')
    return
  }
  // 按字符数校验监控嘱托，与后端去除首尾空白后的长度限制一致。
  if (isAiMonitorTask.value && Array.from(String(formState.mark || '').trim()).length > 500) {
    message.error('AI监控备注（嘱托）不能超过 500 个字符')
    return
  }
  syncMaaCronData()
  syncBgiDesktopAvatarData()
  syncOneDragonGroupCronData()
  syncMysSignInCronData()
  syncMoongazerArtifactData()
  syncScriptQueueCronData()
  syncSessionActionData()
  const dataError = getTaskDataError()
  if (dataError) {
    message.warning(dataError)
    return
  }

  const editing = isEditing.value
  // 固定本次提交的会话、目标任务和草稿快照，迟到响应只允许刷新列表。
  const submitSessionId = ++taskSubmitSessionId
  const submittedTaskId = editing ? editingTaskId.value : null
  const submittedDraftRevision = taskDraftRevision.value
  const submittedDraftSnapshot = getTaskDraftSnapshot()
  formLoading.value = true
  try {
    const payload = {
      id: formState.id,
      entry_id: formState.entry_id,
      name: formState.name,
      spec: formState.spec.trim(),
      schedule_type: formState.schedule_type,
      schedule_config: formState.schedule_config,
      // 每条 AI 监控通过独立字段传参，通用 data 可供列表和旧联动读取。
      data: isAiMonitorTask.value ? '' : formState.data?.trim() || '',
      mark: formState.mark?.trim() || '',
      status: formState.status
    }
    if (isAiMonitorTask.value) payload.aiMonitor = aiMonitorPayload(aiMonitorForm) // 仅此处发送新密钥。
    let res
    if (editing) {
      res = await apiMethods.updateTaskCron({
        id: submittedTaskId,
        ...payload
      })
    } else {
      res = await apiMethods.addTaskCron(payload)
    }
    const msg = typeof res === 'string'
      ? res
      : editing
        ? '任务已更新'
        : '任务已添加'
    message.success(msg)
    const canResetSubmittedDraft = submitSessionId === taskSubmitSessionId
      && editingTaskId.value === submittedTaskId
      && taskDraftRevision.value === submittedDraftRevision
      && getTaskDraftSnapshot() === submittedDraftSnapshot
    if (canResetSubmittedDraft) resetForm({ invalidateSubmit: false })
    // 无论草稿是否仍然相同，都只刷新任务列表，避免旧响应回写编辑器。
    await fetchTaskList()
  } catch (error) {
    if (submitSessionId === taskSubmitSessionId) {
      message.error(`${editing ? '修改任务失败' : '添加任务失败'}：${getTaskCronApiError(error)}`)
    }
  } finally {
    if (submitSessionId === taskSubmitSessionId) formLoading.value = false
  }
}

// 提取后端返回的调度校验信息，避免一次性时间过期时只显示无法定位原因的通用提示。
const getTaskCronApiError = error => {
  const responseData = error?.response?.data
  if (typeof responseData === 'string' && responseData.trim()) return responseData
  if (responseData && typeof responseData === 'object') return responseData.error || responseData.message || responseData.msg || '服务器拒绝了请求'
  // Axios 拦截器也可能直接返回后端的 error 字段。
  return error?.error || error?.message || '请检查调度配置后重试'
}

const resetForm = ({ invalidateSubmit = true } = {}) => {
  // 手动取消或切换到新建时令旧保存响应失效，保存成功复位则保留当前会话。
  if (invalidateSubmit) {
    taskSubmitSessionId += 1
    formLoading.value = false
  }
  resetAiMonitorForm() // 取消或保存成功后立即清空新密钥。
  resetBotCommandForm()
  resetGenshinUpdateForm()
  resetZzzCronForm() // 新建或保存成功后清理绝区零专用状态。
  resetScheduleForm() // 新建或保存成功后恢复默认 Cron 调度方式。
  editingTaskId.value = null
  formState.id = 0
  formState.entry_id = ''
  formState.name = ''
  formState.spec = ''
  formState.data = ''
  formState.mark = ''
  formState.status = 0
  scriptQueueCronName.value = '' // 重置新建表单时清除脚本队列选择。
  resetSessionActionForm()
  resetMaaCronForm()
  resetBgiDesktopAvatarForm()
  resetOneDragonGroupCronForm()
  resetMysSignInCronForm()
  resetMoongazerArtifactForm()
}

const startEdit = (record) => {
  // 切换编辑对象后，旧保存请求只能更新列表，不能覆盖当前任务草稿。
  taskSubmitSessionId += 1
  formLoading.value = false
  resetAiMonitorForm(record.name === AI_MONITOR_TASK ? record.aiMonitor : null) // 编辑时密钥一律留空。
  resetGenshinUpdateForm()
  if (record.name === '更新原神') applyGenshinUpdateData(record.data || '')
  resetBotCommandForm()
  if (record.name === BOT_COMMAND_TASK) applyBotCommandData(record.data || '')
  resetZzzCronForm() // 切换编辑目标时取消旧绝区零账号请求。
  editingTaskId.value = record.id
  formState.id = record.id
  formState.entry_id = record.entry_id
  formState.name = record.name
  formState.spec = record.spec
  applyScheduleForm(record) // 编辑时还原调度方式和模式参数。
  formState.data = record.data || ''
  formState.mark = record.mark || ''
  formState.status = record.status || 0
  // 编辑时从记录恢复 ID，重新读取目录会显示改名、删除或停用后的状态。
  if (record.name === AUTOMATION_FLOW_TASK) fetchAutomationFlows()
  if (record.name === 'ZZZ一条龙') applyZzzCronData(record.data || '') // 恢复绝区零任务运行选项并校验账号。
  if (record.name === '启动会话程序') {
    applySessionActionData(record.data || '')
    fetchSessionActionOptions({ silent: true })
  } else if (record.name === '启动脚本队列') { // 恢复脚本队列任务的队列名称。
    applyScriptQueueCronData(record.data || '') // 将历史参数填入队列选择器。
  } else if (isMaaPipelineName(record.name)) {
    applyMaaCronData(record.data || '')
    loadMaaCronOptions()
  } else if (record.name === BGI_DESKTOP_AVATAR_TASK) {
    applyBgiDesktopAvatarData(record.name, record.data || '')
  } else if (record.name === BGI_DESKTOP_AVATAR_ONE_DRAGON_TASK) {
    applyBgiDesktopAvatarData(record.name, record.data || '')
    fetchOneDragonConfigs({ silent: true })
  } else if (record.name === '一条龙配置组开启/关闭') {
    applyOneDragonGroupCronData(record.data || '')
    fetchOneDragonConfigs({ silent: true })
  } else if (record.name === '米游社签到') {
    applyMysSignInCronData(record.data || '')
    fetchMysSignAccounts({ silent: true })
  } else if (record.name === MOONGAZER_ARTIFACT_TASK) {
    applyMoongazerArtifactData(record.data || '')
  } else {
    resetMaaCronForm()
    resetBgiDesktopAvatarForm()
    resetOneDragonGroupCronForm()
    resetMysSignInCronForm()
    resetMoongazerArtifactForm()
  }
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

const applyPreset = (spec) => {
  formState.spec = spec
}

const applyParamExample = () => {
  if (isBgiDesktopAvatarOneDragonTask.value) {
    bgiDesktopAvatarForm.name = selectedTaskMeta.value?.param_example || ''
    syncBgiDesktopAvatarData()
    return
  }
  if (isGenshinUpdateTask.value) { applyGenshinUpdateData(selectedTaskMeta.value?.param_example || ''); return }
  if (isBotCommandTask.value) { applyBotCommandData(selectedTaskMeta.value?.param_example || ''); syncBotCommandData(); return }
  if (isZzzTask.value) { applyZzzCronData(selectedTaskMeta.value?.param_example || ''); return } // 示例参数同步到专用选项控件。
  if (isMoongazerArtifactTask.value) { applyMoongazerArtifactData(selectedTaskMeta.value?.param_example || ''); return }
  if (!selectedTaskMeta.value?.param_example) {
    return
  }
  if (isOneDragonGroupStatusTask.value) {
    applyOneDragonGroupCronData(selectedTaskMeta.value.param_example)
    return
  }
  if (isSessionActionTask.value) {
    applySessionActionData(selectedTaskMeta.value.param_example)
    return
  }
  formState.data = selectedTaskMeta.value.param_example
}

const getTaskDataError = () => {
  if (isGenshinUpdateTask.value) {
    if (genshinUpdateParseError.value) return genshinUpdateParseError.value
    syncGenshinUpdateData()
    return parseGenshinUpdateData(formState.data).error
  }
  if (isBotCommandTask.value) {
    if (botCommandParseError.value) return botCommandParseError.value
    if (!String(botCommandForm.command || '').trim()) return '请填写要执行的 Bot 指令'
    syncBotCommandData()
    return parseBotCommandCronData(formState.data).error
  }
  if (isAiMonitorTask.value) return aiMonitorDraftError(aiMonitorForm, savedAiMonitor.value) // 按当前任务校验独立模型配置。
  if (isAutomationFlowTask.value) return automationBindingError.value
  if (isSessionActionTask.value) {
    if (sessionActionStatusLoaded.value && !sessionActionStatus.enabled) {
      return sessionActionStatus.reason || '会话程序功能当前不可用，请先完成会话程序配置'
    }
    const profileID = String(sessionActionForm.profileId || '').trim()
    const actionID = String(sessionActionForm.actionId || '').trim()
    if (!profileID) return '请选择用于启动程序的 RDP 档案'
    if (!actionID) return '请选择要启动的动作模板'
    syncSessionActionData()
    return ''
  }
  if (isZzzTask.value) { // 绝区零任务使用专用表单校验。
    if (zzzLoading.value) return '绝区零账号正在加载，请稍后再保存' // 防止账号尚未读取时提交。
    if (zzzParseError.value) return zzzParseError.value // 要求用户明确修复损坏的历史参数。
    if (zzzLoadError.value) return zzzLoadError.value // 安装不可用时先提示用户配置模块。
    const invalid = zzzOptionsError(zzzUseDefaults.value ? zzzSavedDefaults.value : zzzCronForm.value, zzzInstances.value) // 校验当前实际使用的账号范围。
    if (invalid) return invalid // 阻止保留已删除的账号。
    syncZzzCronData(); return '' // 将合法选项序列化并跳过通用文本参数校验。
  } // 结束绝区零专用校验。
  if (isMysSignInTask.value) {
    if (mysSignAccountsLoading.value) return '米游社账号正在加载，请稍后再保存'
    if (mysSignAccountsError.value || !mysSignAccountsLoaded.value) return '米游社账号加载失败，请刷新账号后重试'
    const accountIDs = [...new Set(mysSignAccountIDs.value.map(id => String(id || '').trim()).filter(Boolean))]
    if (!accountIDs.length) return '至少选择一个米游社签到账号'
    const unavailable = accountIDs.filter(id => {
      const account = mysSignAccountByID.value.get(id)
      return !account || !account.enabled
    })
    if (unavailable.length) return '请移除已停用或已删除的米游社账号后再保存'
    syncMysSignInCronData()
  }
  if (isMoongazerArtifactTask.value) {
    const substats = Array.isArray(moongazerArtifactForm.substats) ? moongazerArtifactForm.substats : []
    if (!substats.length) return '至少选择 1 个望月检测副词条'
    if (substats.some(item => {
      const definition = MOONGAZER_SUBSTAT_LABELS[item?.key]
      return !definition || !definition.values.includes(Number(item?.minValue))
    })) {
      return '望月检测副词条参数无效，请重新选择'
    }
    syncMoongazerArtifactData()
    return ''
  }
  if (isScriptQueueTask.value) { // 脚本队列任务要求选择一个已保存队列。
    syncScriptQueueCronData() // 提交前同步最新选择值。
    if (!scriptQueueCronName.value) return '请选择凯瑟琳工坊中的队列' // 拒绝空队列名称。
    return '' // 队列名称有效时跳过通用文本校验。
  }
  if (isBgiDesktopAvatarTask.value) {
    syncBgiDesktopAvatarData()
    return ''
  }
  if (isBgiDesktopAvatarOneDragonTask.value) {
    const name = String(bgiDesktopAvatarForm.name || '').trim()
    if (!name) return '请选择或填写 BetterGI 一条龙配置名称'
    syncBgiDesktopAvatarData()
    return ''
  }
  if (isOneDragonGroupStatusTask.value) {
    const config = String(oneDragonGroupCronForm.config || '').trim()
    const groups = [...new Set((oneDragonGroupCronForm.groups || []).map(item => String(item || '').trim()).filter(Boolean))]
    if (!config) return '请选择要修改的一条龙配置'
    if (!groups.length) return '至少选择一个配置组或内置任务'
    syncOneDragonGroupCronData()
    return ''
  }
  if (isMaaPipelineTask.value) {
    if (!['win32', 'adb'].includes(maaCronForm.controller)) {
      return '请选择 Windows 窗口或 ADB 设备'
    }
    const pipeline = String(maaCronForm.pipeline || '').trim()
    if (!pipeline) {
      return '请选择要运行的 Pipeline 文件'
    }
    if (maaPipelineState.file !== pipeline || maaPipelineState.status === 'idle') {
      loadMaaEntryOptions(pipeline, { preserveEntry: true, silent: true })
      return '正在校验 Pipeline，请稍后再保存'
    }
    if (maaPipelineState.status === 'loading') {
      return 'Pipeline 节点仍在读取，请稍后再保存'
    }
    if (maaPipelineState.status !== 'valid') {
      return maaPipelineState.message || 'Pipeline 文件不存在或无法读取，请重新选择'
    }
    if (maaTargetRequired.value && !String(maaCronForm.target || '').trim()) {
      return `请选择或填写${maaTargetLabel.value}`
    }
    const entry = String(maaCronForm.entry || '').trim()
    if (entry && !Object.prototype.hasOwnProperty.call(maaPipelineContent.value || {}, entry)) {
      return `当前 Pipeline 中不存在入口节点「${entry}」，请重新选择`
    }
  }
  const data = formState.data?.trim() || ''
  if (selectedTaskMeta.value?.param_required && !data) {
    return `「${getTaskDisplayName(formState.name)}」需要填写任务参数` // 校验提示仅显示新名称，不修改提交值。
  }
  if (!data) {
    return ''
  }

  if (formState.name === '删除obs视频' && !/^\d+$/.test(data)) {
    return '删除 OBS 视频的参数只能填写保留天数，例如 7'
  }
  // 清理 BetterGI 日志任务只允许保存正整数保留天数。
  if (isBgiLogCleanupTask.value && !/^[1-9]\d*$/.test(data)) {
    return '清理 BetterGI 日志的参数只能填写大于 0 的整数，例如 7'
  }
  const obsValidationError = validateOBSActionData(formState.name, data)
  if (obsValidationError) return obsValidationError
  if (formState.name === '联机更换房间') {
    const parts = data.split('-').filter(Boolean)
    if (parts.length !== 2) {
      return '联机更换房间请按“原房间-新房间”填写'
    }
  }
  if (formState.name === '一条龙全部开启/关闭' && !/^.+-(开启|关闭)$/.test(data)) {
    return '一条龙全部开启/关闭请按“一条龙名称-开启”或“一条龙名称-关闭”填写'
  }
  if (formState.name === '运行宏' && data.startsWith('{')) {
    try {
      const macroPayload = JSON.parse(data)
      if (!macroPayload.id && !macroPayload.name) {
        return '运行宏的 JSON 参数需要包含 id 或 name'
      }
    } catch (error) {
      return '运行宏的高级参数必须是合法 JSON'
    }
  }

  return ''
}

// 保存会话同时记录草稿代次和内容快照，防止旧请求返回时清空新草稿。
let taskSubmitSessionId = 0
const taskDraftRevision = ref(0)
const getTaskDraftSnapshot = () => JSON.stringify({
  formState,
  scheduleForm,
  aiMonitorForm,
  genshinUpdateForm,
  botCommandForm,
  zzzCronForm: zzzCronForm.value,
  zzzUseDefaults: zzzUseDefaults.value,
  sessionActionForm,
  maaCronForm,
  maaCronExtra: maaCronExtra.value,
  bgiDesktopAvatarForm,
  oneDragonGroupCronForm,
  mysSignAccountIDs: mysSignAccountIDs.value,
  moongazerArtifactForm,
  scriptQueueCronName: scriptQueueCronName.value
})

// 监听所有可编辑草稿字段，用户切换或输入后立即推进会话代次。
watch([
  formState,
  scheduleForm,
  aiMonitorForm,
  genshinUpdateForm,
  botCommandForm,
  zzzCronForm,
  zzzUseDefaults,
  sessionActionForm,
  maaCronForm,
  maaCronExtra,
  bgiDesktopAvatarForm,
  oneDragonGroupCronForm,
  mysSignAccountIDs,
  moongazerArtifactForm,
  scriptQueueCronName
], () => {
  taskDraftRevision.value += 1
}, { deep: true, flush: 'sync' })

const confirmRemove = (record) => {
  Modal.confirm({
    title: `确认删除任务「${getTaskDisplayName(record.name)}」？`, // 删除确认只映射名称，仍按原任务编号删除。
    content: '删除后需要重新创建才能恢复。',
    okText: '狠狠删除',
    cancelText: '再想想',
    okButtonProps: { danger: true },
    centered: true,
    onOk: () => removeTask(record.id, record.entry_id)
  })
}


// 监控按记录 ID 读取服务端凭据，普通任务继续使用原有类型和参数。
const AtOnceRunTask = ({ name: type, data, id }) => {
    if (type === '更新原神') {
      const parsed = parseGenshinUpdateData(data)
      if (parsed.error) { message.warning(parsed.error); return }
    }
    // 立即运行前再次校验参数，避免旧任务或接口调用绕过表单限制。
    if (type === '清理bgi日志' && !/^[1-9]\d*$/.test(String(data || '').trim())) {
      message.warning('清理 BetterGI 日志的参数只能填写大于 0 的整数，例如 7')
      return
    }
    Modal.confirm({
        title: '确认立即运行？',
        content: type === AUTOMATION_FLOW_TASK ? `立即启动「${automationFlowLabel(data)}」？` : '是否确认立即运行当前的任务？',
        okText: '确定',
        cancelText: '取消',
        centered: true, // 居中显示
        onOk: async () => {
            try { 
                  const res = await apiMethods.AtOnceRunTaskCron(type, data, id)
                  // 流程异步执行，接口受理后可在自动化管理的运行记录查看最终结果。
                  const msg = type === AUTOMATION_FLOW_TASK ? '流程已提交，结果可在自动化管理的运行记录中查看' : typeof res === 'string' ? res : '任务指令已发送'
                  message.success(msg)
                  fetchTaskList()
            } catch(e) { 
                message.error(`执行任务失败：${getTaskCronApiError(e)}`)
            }
        }
    })
}

// const AtOnceRunTask = async (type, data) => {
//   try {
//     const res = await apiMethods.AtOnceRunTaskCron(type, data)
//     const msg = typeof res === 'string' ? res : '任务指令已发送'
//     message.success(msg)
//     fetchTaskList()
//   } catch (error) {
//     message.error('执行任务失败')
//   }
// }

const removeTask = async (id, entry_id) => {
  try {
    const res = await apiMethods.removeTaskCron(id, entry_id)
    const msg = typeof res === 'string' ? res : '任务已删除'
    message.success(msg)
    fetchTaskList()
  } catch (error) {
    message.error('删除任务失败')
  }
}

const togglePause = async (record) => {
  const paused = Boolean(record?.paused)
  const id = record?.id
  if (!id) {
    message.error('未找到任务 id，无法执行操作')
    return
  }
  try {
    let res
    if (paused) {
      res = await apiMethods.resumeTaskCron(id)
    } else {
      res = await apiMethods.pauseTaskCron(id)
    }
    const defaultMsg = paused ? '任务已恢复' : '任务已暂停'
    const msg = typeof res === 'object' && res !== null && res.msg
      ? res.msg
      : typeof res === 'string'
        ? res
        : defaultMsg
    message.success(msg)
    if (paused && editingTaskId.value === record.id) {
      // 恢复接口返回的是新的 EntryID（UUID），编辑接口仍要求数据库主键，二者不能混用。
      editingTaskId.value = record.id
      if (res?.id) formState.entry_id = String(res.id)
    } else if (!paused && editingTaskId.value === record.id) {
      // 暂停正在编辑的任务只同步状态，保留用户尚未保存的全部草稿。
      formState.status = 0
    }
    if (paused && editingTaskId.value === record.id) formState.status = 1
    await fetchTaskList()
  } catch (error) {
    message.error(`${paused ? '恢复任务失败' : '暂停任务失败'}：${getTaskCronApiError(error)}`)
  }
}

const normalizeTaskCron = (item) => {
  const id = Number(item?.id) || 0
  const entry_id = String(item?.entry_id || '')
  const statusNum = Number(item?.status)
  const paused = !(statusNum === 1 && id > 0)
  return {
    ...item,
    id,
    entry_id,
    schedule_type: item?.schedule_type || 'cron',
    schedule_config: String(item?.schedule_config || ''),
    status: statusNum,
    paused
  }
}

// 从 Maa 编排页跳转时预填定时任务参数，普通进入页面不改变原有行为。
const applyMaaQueryPrefill = () => {
  const query = route.query || {}
  const read = key => {
    const value = query[key]
    return Array.isArray(value) ? value[0] : value
  }
  const pipeline = String(read('pipeline') || read('pipelineName') || '').trim()
  const entry = String(read('entry') || '').trim()
  const target = String(read('target') || read('window') || read('windowName') || read('adbAddress') || '').trim()
  const controller = String(read('controller') || read('targetType') || '').trim().toLowerCase()
  const adbPath = String(read('adbPath') || '').trim()
  const agentPath = String(read('agentPath') || '').trim()
  if (!pipeline && !target && !entry) return

  const maaName = taskOptions.value.find(item => item.name === 'Maa Pipeline')?.name ||
    taskOptions.value.find(item => String(item.name).toLowerCase().includes('maa') && String(item.name).toLowerCase().includes('pipeline'))?.name
  if (!maaName) return
  formState.name = maaName
  Object.assign(maaCronForm, {
    controller: normalizeMaaCronController(controller || (read('adbAddress') ? 'adb' : 'win32')),
    target,
    pipeline,
    entry,
    adbPath,
    agentPath
  })
  maaCronExtra.value = {}
  syncMaaCronData()
  loadMaaCronOptions()
}

onMounted(async () => {
  fetchTaskList()
  await fetchTaskNameOptions()
  fetchScriptQueues({ silent: true }) // 提前加载脚本队列，打开任务类型时可以直接选择。
  applyMaaQueryPrefill()
  fetchMysSignAccounts({ silent: true })
  fetchMacros()
  fetchRDPProfiles()
  fetchOBSInventory()
})
</script>

<style scoped>
:deep(*) {
  box-sizing: border-box;
}

/* 帮写步骤留出阅读间距，窄屏下随弹窗宽度自然换行。 */
.ai-monitor-note-help-steps {
  margin: 0 0 16px;
  padding-left: 22px;
  line-height: 1.8;
}

.ai-monitor-note-help-steps li + li {
  margin-top: 6px;
}

.obs-cron-fields {
  display: grid;
  grid-template-columns: minmax(150px, 1fr) minmax(150px, 1fr) auto;
  gap: 8px;
  align-items: center;
}

/* 调度方式控件在窄屏下自动换行，保证新增和编辑表单都能完整操作。 */
.schedule-builder {
  display: grid;
  gap: 8px;
  width: 100%;
}

.schedule-inline-fields {
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  align-items: center;
}

.schedule-yearly-fields {
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) minmax(0, 1fr);
  align-items: center;
}

.schedule-builder :deep(.ant-input-number),
.schedule-builder :deep(.ant-picker),
.schedule-builder :deep(.ant-select) {
  width: 100%;
  min-width: 0;
}

.schedule-date-picker {
  width: 100%;
}

.obs-cron-fields.two-fields {
  grid-template-columns: minmax(180px, 1fr) auto;
}

.maa-cron-fields {
  display: grid;
  gap: 14px;
  width: 100%;
}

.session-action-cron-fields {
  display: grid;
  gap: 14px;
  width: 100%;
}

.one-dragon-group-cron-fields {
  display: grid;
  gap: 14px;
  width: 100%;
}

.mys-sign-cron-fields {
  display: grid;
  gap: 14px;
  width: 100%;
}

.mys-sign-field-head,
.mys-sign-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  flex-wrap: wrap;
}

.mys-sign-actions {
  justify-content: flex-end;
}

.maa-cron-field {
  display: grid;
  gap: 7px;
  min-width: 0;
}
/* 允许较长的中文流程名和连续的英文名称在选择框和候选菜单中完整换行。 */
.automation-flow-select :deep(.ant-select-selector) { height: auto; min-height: 32px; }
.automation-flow-select :deep(.ant-select-selection-item),
:global(.task-cron-flow-options .ant-select-item-option-content) { white-space: normal; overflow-wrap: anywhere; text-overflow: clip; }

.maa-field-label {
  color: #5a3144;
  font-size: 13px;
  font-weight: 700;
  line-height: 1.4;
}

.maa-field-label em {
  color: #ff4d4f;
  font-style: normal;
}

.maa-field-with-action {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 36px;
  gap: 8px;
  align-items: center;
}

.maa-field-with-action > :first-child,
.maa-cron-field :deep(.ant-select),
.maa-cron-field :deep(.ant-input) {
  width: 100%;
  min-width: 0;
}

.maa-icon-button {
  width: 36px;
  height: 32px;
  padding: 0;
  color: #ad1457;
  border-color: #ffd6e7;
}

.maa-field-help {
  color: #8c6a79;
  font-size: 12px;
  line-height: 1.55;
  overflow-wrap: anywhere;
}

.maa-field-error {
  color: #cf1322;
  font-size: 12px;
  line-height: 1.55;
  overflow-wrap: anywhere;
}

.maa-advanced-settings {
  border-top: 1px solid #ffe4ef;
  border-bottom: 1px solid #ffe4ef;
}

.maa-advanced-settings :deep(.ant-collapse-header) {
  padding: 10px 0 !important;
  color: #6b4054 !important;
  font-size: 13px;
  font-weight: 700;
}

.maa-advanced-settings :deep(.ant-collapse-content-box) {
  padding: 0 0 12px !important;
}

.maa-advanced-grid {
  display: grid;
  gap: 12px;
}

.task-cron-page {
  position: relative;
  padding: 24px;
  background: #fff0f6;
  min-height: 100vh;
  color: #3d2632;
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Microsoft YaHei", "Helvetica Neue", Arial, sans-serif;
  overflow-x: hidden;
}

.bg-circle {
  position: absolute;
  border-radius: 50%;
  filter: blur(80px);
  z-index: 0;
  opacity: 0.45;
  pointer-events: none;
}

.circle-1 {
  top: -80px;
  left: -70px;
  width: 320px;
  height: 320px;
  background: #ffadd2;
}

.circle-2 {
  right: -90px;
  bottom: 50px;
  width: 420px;
  height: 420px;
  background: #ffd6e7;
}

.main-container {
  position: relative;
  z-index: 1;
  max-width: 1680px;
  margin: 0 auto;
}

.content-row {
  align-items: flex-start;
}

.sticky-wrapper {
  position: sticky;
  top: 24px;
  display: grid;
  gap: 14px;
}

.duty-profile {
  display: grid;
  grid-template-columns: 96px minmax(0, 1fr);
  gap: 12px;
  padding: 14px;
  border: 1px solid rgba(235, 47, 150, 0.16);
  border-radius: 8px;
  background:
    linear-gradient(135deg, rgba(255, 255, 255, 0.96), rgba(255, 240, 246, 0.92)),
    #fff;
  box-shadow: 0 12px 26px rgba(235, 47, 150, 0.12);
}

.duty-profile img {
  width: 96px;
  height: 96px;
  border: 2px solid #fff;
  border-radius: 8px;
  object-fit: cover;
  box-shadow: 0 8px 18px rgba(235, 47, 150, 0.16);
}

.profile-copy {
  min-width: 0;
  align-self: center;
}

.profile-kicker,
.panel-kicker {
  display: block;
  color: #eb2f96;
  font-size: 12px;
  font-weight: 800;
  letter-spacing: 0;
}

.next-duty-line {
  display: grid;
  gap: 4px;
  min-width: 0;
  margin-top: 8px;
  padding: 6px 8px;
  border-radius: 8px;
  background: #fff0f6;
  color: #8c4f6a;
  font-size: 12px;
}

.next-duty-line span {
  display: block;
}

.next-duty-line strong {
  min-width: 0;
  color: #ad1457;
  line-height: 1.45;
  overflow-wrap: anywhere;
}

.stat-value {
  display: block;
  color: #eb2f96;
  font-size: 22px;
  line-height: 1;
  font-weight: 900;
}

.stat-label {
  display: block;
  margin-top: 5px;
  color: #8c4f6a;
  font-size: 12px;
}

.pink-card {
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.94);
  box-shadow: 0 12px 28px rgba(235, 47, 150, 0.10);
  border: 1px solid rgba(235, 47, 150, 0.14);
  transition: all 0.3s ease;
}

.pink-card :deep(.ant-card-head) {
  min-height: 48px;
  border-bottom-color: rgba(235, 47, 150, 0.12);
}

.hover-effect:hover {
  transform: translateY(-2px);
  box-shadow: 0 16px 34px rgba(235, 47, 150, 0.16);
}

.card-header-title {
  display: flex;
  align-items: center;
  gap: 8px;
  color: #eb2f96;
  font-size: 16px;
  font-weight: 800;
}

.form-card :deep(.ant-card-body) {
  padding: 18px 20px 20px;
}

.cron-tip {
  margin-bottom: 14px;
  border: 1px solid #ffd6e7;
  border-radius: 8px;
  background: #fff7fb;
}

.cron-tip :deep(.ant-alert-icon) {
  color: #eb2f96;
}

.custom-form :deep(.ant-form-item-label > label) {
  color: #5a3144;
  font-weight: 700;
}

.custom-form :deep(.ant-form-item) {
  margin-bottom: 16px;
}

.pink-input :deep(.ant-input),
.pink-input :deep(.ant-input-affix-wrapper),
.pink-input :deep(.ant-select-selector) {
  border-radius: 8px;
  border-color: #ffd6e7;
  background: #fff;
}

.pink-input :deep(.ant-input):focus,
.pink-input :deep(.ant-input-affix-wrapper-focused),
.pink-input :deep(.ant-select-focused .ant-select-selector),
.pink-input :deep(.ant-select-selector:focus) {
  border-color: #ff85c0;
  box-shadow: 0 0 0 2px rgba(255, 133, 192, 0.18);
}

.task-option {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.task-option-badge {
  flex: none;
  color: #cf1322;
  background: #fff1f0;
  border: 1px solid #ffa39e;
  border-radius: 6px;
  padding: 0 6px;
  font-size: 12px;
  line-height: 18px;
}

.param-guide {
  margin-top: 10px;
  padding: 10px 12px;
  border: 1px solid #ffd6e7;
  border-radius: 8px;
  background: #fffafd;
}

.param-guide-head {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-bottom: 8px;
}

.param-required-tag {
  flex: none;
  margin-right: 0;
}

.param-guide-title {
  color: #6b4054;
  font-size: 12px;
  line-height: 22px;
}

.param-guide-line {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-top: 6px;
  color: #6b4054;
  font-size: 12px;
}

.param-guide-label {
  flex: none;
  width: 28px;
  color: #999;
}

.param-guide-line code {
  flex: 1;
  min-width: 0;
  padding: 1px 6px;
  border-radius: 6px;
  color: #ad1457;
  background: #fff0f6;
  white-space: pre-wrap;
  word-break: break-all;
}

.param-example-btn {
  flex: none;
  height: 22px;
  padding: 0;
  color: #eb2f96;
}

.preset-tags {
  margin-top: 10px;
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.preset-tags :deep(.ant-tag) {
  cursor: pointer;
  border-radius: 6px;
  border: 1px solid #ffd6e7;
  background: #fff0f6;
  color: #eb2f96;
  padding: 2px 10px;
  transition: all 0.2s;
}

.preset-tags :deep(.ant-tag):hover {
  border-color: #eb2f96;
  background: #eb2f96;
  color: white;
}

.pink-btn {
  border-radius: 8px;
  height: 38px;
  font-weight: 700;
}

.submit-btn {
  flex: 1;
  background: linear-gradient(135deg, #ff85c0 0%, #ff4d4f 100%);
  border: none;
  box-shadow: 0 8px 18px rgba(235, 47, 150, 0.22);
}

.submit-btn:hover {
  background: linear-gradient(135deg, #ffadd2 0%, #ff7875 100%);
  transform: translateY(-1px);
}

.ghost-btn {
  border: 1px solid #ffadd2;
  color: #eb2f96;
}

.text-btn {
  color: #8c4f6a;
}

.form-actions {
  display: flex;
  gap: 12px;
  margin-top: 24px;
  flex-wrap: wrap;
}

.list-panel {
  min-height: calc(100vh - 48px);
  padding: 18px;
  border: 1px solid rgba(235, 47, 150, 0.13);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.78);
  box-shadow: 0 12px 28px rgba(235, 47, 150, 0.08);
}

.list-panel-head {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: center;
  margin-bottom: 16px;
  padding: 0 2px 14px;
  border-bottom: 1px dashed #ffd6e7;
}

/* 右侧筛选条沿用排班表的粉色控件，保持紧凑并允许窄屏自然换行。 */
.task-filter-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin: -4px 0 14px;
}

.task-filter-input {
  flex: 1 1 220px;
  min-width: 180px;
}

.task-filter-input :deep(.ant-input),
.task-filter-input :deep(.ant-input-affix-wrapper) {
  border-radius: 999px;
  border-color: #ffd6e7;
}

.task-filter-status {
  flex: none;
  border-radius: 999px;
  background: #fff0f6;
}

.task-filter-count {
  flex: none;
  color: #8c4f6a;
  font-size: 12px;
  white-space: nowrap;
}

.task-filter-clear,
.task-filter-empty-clear {
  padding-inline: 4px;
  color: #eb2f96;
}

.list-panel-head h2 {
  margin: 2px 0 0;
  color: #ad1457;
  font-size: 24px;
  line-height: 1.2;
  font-weight: 900;
}

.panel-meta {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 8px;
}

.panel-meta :deep(.ant-tag) {
  margin-right: 0;
  border-radius: 6px;
  font-weight: 700;
}

.full-height-item {
  height: 100%;
}

.task-item-card {
  border-radius: 8px;
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.98), rgba(255, 250, 253, 0.96)),
    #ffffff;
  border: 1px solid rgba(255, 214, 231, 0.88);
  box-shadow: 0 10px 22px rgba(235, 47, 150, 0.08);
  display: flex;
  flex-direction: column;
  height: 100%; 
}

.task-item-card :deep(.ant-card-body) {
  flex: 1;
  display: flex;
  flex-direction: column;
  padding: 20px;
}

.task-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  margin-bottom: 16px;
}

.task-order {
  flex: none;
  width: 26px;
  height: 26px;
  margin-right: 10px;
  border: 1px solid #ffd6e7;
  border-radius: 50%;
  background: #fff0f6;
  color: #eb2f96;
  font-size: 13px;
  line-height: 24px;
  font-weight: 900;
  text-align: center;
}

.task-name-wrapper {
  flex: 1;
  margin-right: 12px;
}

.task-name {
  font-size: 16px;
  font-weight: 800;
  color: #3d2632;
  word-break: break-all;
  line-height: 1.4;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.status-tag {
  border-radius: 6px;
  border: 1px solid rgba(255, 255, 255, 0.58);
  padding: 0 8px;
  font-size: 12px;
  height: 22px;
  line-height: 22px;
  font-weight: 700;
}

/* 流程任务的名称完整展示，窄卡片将状态移到下一行。 */
.flow-task-header { flex-wrap: wrap; row-gap: 4px; }
.flow-task-header .task-name-wrapper { flex: 1 0 7em; margin-right: 4px; }
.flow-task-header .task-name { display: block; overflow: visible; }
.flow-task-header .status-tag { margin-inline-start: auto; }

.task-body {
  flex: 1;
  margin-bottom: 16px;
}

.info-block {
  background: #fff7fb;
  border-radius: 8px;
  padding: 10px;
  margin-bottom: 12px;
  border: 1px solid #ffd6e7;
}

.info-label {
  font-size: 12px;
  color: #9b6a80;
  margin-bottom: 4px;
  display: flex;
  align-items: center;
  gap: 4px;
}

.cron-box {
  font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, Courier, monospace;
  color: #eb2f96;
  font-weight: 800;
  font-size: 14px;
  word-break: break-all; 
  white-space: pre-wrap;
  line-height: 1.5;
}

.info-row {
  display: flex;
  align-items: center;
  margin-bottom: 6px;
  color: #6b4054;
  font-size: 13px;
}

.info-row:last-child {
  margin-bottom: 0;
}

.info-row .icon {
  margin-right: 8px;
  color: #ff85c0;
}

.sub-text {
  min-width: 0;
  color: #5a3144;
  white-space: normal;
  overflow-wrap: anywhere;
}

.text-truncate {
  max-width: 100%;
  display: inline-block;
  vertical-align: middle;
}

.task-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding-top: 12px;
  border-top: 1px dashed #ffd6e7;
  margin-top: auto;
}

.action-btn {
  border: 1px solid #ffd6e7;
  background: #fff0f6;
  color: #eb2f96;
  transition: all 0.2s;
  display: flex;
  align-items: center;
  justify-content: center;
}

.action-btn:hover {
  border-color: transparent;
  background: #eb2f96;
  color: white;
  transform: translateY(-1px);
}

.run-btn:hover { background: #18a058; }
.pause-btn:hover { background: #d9a441; }
.resume-btn:hover { background: #18a058; }
.delete-btn:hover { background: #f26f63; }

.empty-state {
  min-height: 340px;
  display: flex;
  flex-direction: row;
  align-items: center;
  justify-content: center;
  gap: 20px;
  text-align: center;
  padding: 32px 24px;
  border: 1px dashed #ffd6e7;
  border-radius: 8px;
  background: rgba(255, 250, 253, 0.78);
}

.empty-state img {
  width: min(210px, 42vw);
  aspect-ratio: 1;
  object-fit: cover;
  border-radius: 8px;
  flex: none;
}

.empty-state h3 {
  margin: 0;
  color: #ad1457;
  font-size: 20px;
  font-weight: 800;
}

.empty-state p {
  margin: 8px 0 0;
  color: #8c4f6a;
}

.filtered-empty-state {
  min-height: 260px;
}

@media (max-width: 992px) {
  .list-col {
    margin-top: 24px;
  }

  .list-panel {
    min-height: auto;
  }
}

@media (max-width: 768px) {
  .task-cron-page {
    padding: 16px;
  }

  .sticky-wrapper {
    position: static;
  }

  .duty-profile {
    grid-template-columns: 82px minmax(0, 1fr);
  }

  .duty-profile img {
    width: 82px;
    height: 82px;
  }

  .list-panel-head h2 {
    font-size: 22px;
  }

  .stat-value {
    font-size: 22px;
  }

  .form-actions {
    flex-direction: column;
  }

  .obs-cron-fields,
  .obs-cron-fields.two-fields {
    grid-template-columns: 1fr;
  }

  .submit-btn {
    width: 100%;
  }

  .list-panel-head {
    align-items: flex-start;
    flex-direction: column;
  }

  .panel-meta {
    justify-content: flex-start;
  }

  .empty-state {
    flex-direction: column;
  }

  .empty-state img {
    width: min(220px, 70vw);
  }
}
</style>

<style>
/* 液态玻璃：限定当前页面及其弹窗，使用局部深色色板并保持原有布局与默认样式。 */
html[data-theme="dark"] .task-cron-page,
html[data-theme="dark"] .task-cron-flow-options,
html[data-theme="dark"] .ai-monitor-note-help-steps,
html[data-theme="dark"] .ant-select-dropdown .task-option-badge {
  --abgi-bg: #090f1b;
  --abgi-bg-gradient: linear-gradient(145deg, rgba(15, 23, 36, 0.94), rgba(11, 18, 30, 0.86));
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-field: var(--abgi-surface-2);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-field-border: var(--abgi-border);
  --abgi-separator: var(--abgi-border);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-text-muted: #64748b;
  --abgi-accent: #3b82f6;
  --abgi-accent-text: #60a5fa;
  --abgi-accent-soft: rgba(37, 99, 235, 0.14);
  --abgi-success: #4ade80;
  --abgi-warning: #fbbf24;
  --abgi-danger: #f87171;
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
  color-scheme: dark;
}
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .maa-field-label,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .maa-field-label em,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .maa-field-error,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .maa-advanced-settings .ant-collapse-header,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .profile-kicker,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .panel-kicker,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .next-duty-line strong,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .stat-value,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .card-header-title,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .cron-tip .ant-alert-icon,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .custom-form .ant-form-item-label > label,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .param-guide-title,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .param-guide-line,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .param-example-btn,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .text-btn,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .list-panel-head h2,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .task-name,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .cron-box,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .empty-state h3 {
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .maa-icon-button {
  color: var(--abgi-text) !important;
  border-color: var(--abgi-border) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .maa-field-help,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .stat-label,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .param-guide-label,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .info-label,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .info-row,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .info-row .icon,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .sub-text,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .empty-state p {
  color: var(--abgi-text-secondary) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .maa-advanced-settings {
  border-top-color: var(--abgi-separator) !important;
  border-bottom-color: var(--abgi-separator) !important;
}

html[data-theme="dark"] .task-cron-page {
  background: var(--abgi-bg-gradient) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .circle-1,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .circle-2 {
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .duty-profile,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .list-panel {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface-2) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .duty-profile img {
  border-color: var(--abgi-border) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .next-duty-line {
  background: var(--abgi-surface-2) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .pink-card {
  background: var(--abgi-surface-2) !important;
  box-shadow: none !important;
  border-color: var(--abgi-border) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .pink-card .ant-card-head,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .list-panel-head {
  border-bottom-color: var(--abgi-separator) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .hover-effect:hover {
  box-shadow: none !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .cron-tip,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .param-guide,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .empty-state {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .pink-input .ant-input,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .pink-input .ant-input-affix-wrapper,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .pink-input .ant-select-selector {
  border-color: var(--abgi-field-border) !important;
  background: var(--abgi-field) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .pink-input .ant-input:focus,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .pink-input .ant-input-affix-wrapper-focused,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .pink-input .ant-select-focused .ant-select-selector,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .pink-input .ant-select-selector:focus {
  border-color: var(--abgi-accent) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .task-option-badge {
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .param-guide-line code {
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .preset-tags .ant-tag,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .action-btn {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface-2) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .preset-tags .ant-tag:hover,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .action-btn:hover {
  border-color: var(--abgi-field-border) !important;
  background: var(--abgi-surface-2) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .submit-btn {
  background: var(--abgi-surface-2) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .submit-btn:hover,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .run-btn:hover,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .pause-btn:hover,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .resume-btn:hover,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .delete-btn:hover {
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .ghost-btn {
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .task-item-card {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .task-order {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface-2) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .status-tag {
  border-color: var(--abgi-border) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .info-block {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .task-actions {
  border-top-color: var(--abgi-separator) !important;
}

/* 液态玻璃：补齐组件内部文字、输入控件和禁用状态，覆盖原有内联颜色。 */
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) {
  color: var(--abgi-text);
  color-scheme: dark;
}
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(h1, h2, h3, h4, .ant-card-head-title, .ant-typography, .ant-form-item-label > label, .ant-statistic-content, .ant-statistic-content-value) {
  color: var(--abgi-text) !important;
  text-shadow: none !important;
}
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-input-number-input, .ant-select-selector, .ant-picker, .ant-picker-input > input) {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(input, textarea)::placeholder {
  color: var(--abgi-text-muted) !important;
}
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(.ant-card, .ant-alert, .ant-collapse, .ant-collapse-content, .ant-upload-drag, .ant-tabs-tab, .ant-radio-button-wrapper, .ant-tag:where(:not([class*="ant-tag-"]):not([style*="background"]):not([style*="color"]))) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(.ant-card-head, .ant-divider, .ant-list-item) {
  border-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(.ant-alert-message, .ant-alert-description, .ant-checkbox-wrapper, .ant-radio-wrapper, .ant-select-selection-item, .ant-select-arrow, .ant-collapse-header, .ant-empty-description, .ant-tabs-tab-btn) {
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(.ant-btn, .ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(.ant-btn, button):disabled,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(.ant-input-disabled, .ant-select-disabled .ant-select-selector) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text-secondary) !important;
}
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(button, input, textarea, select):focus-visible {
  outline-color: var(--abgi-accent-text);
}

/* 液态玻璃：补齐内联帮助文字和传送到页面外层的选项、说明弹窗。 */
html[data-theme="dark"] .task-cron-page .bg-circle {
  background: transparent !important;
  box-shadow: none !important;
}
html[data-theme="dark"] .task-cron-page .cron-tip .ant-alert-message span,
html[data-theme="dark"] .task-cron-page .anticon-question-circle,
html[data-theme="dark"] .ai-monitor-note-help-steps {
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .ant-select-dropdown .task-option-badge {
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
}

/* 液态玻璃：伪元素独立匹配，确保标签页分隔线使用深色边框。 */
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .ant-tabs-nav::before {
  border-color: var(--abgi-separator) !important;
}

/* 液态玻璃：玻璃卡片与主操作独立设置，保持普通按钮、已选项和禁用控件的层级。 */
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(.ant-card) {
  background: var(--abgi-surface) !important;
  border-color: var(--abgi-border) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  box-shadow: var(--abgi-shadow) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(.ant-radio-button-wrapper-checked,.ant-tabs-tab-active) {
  background: var(--abgi-accent-soft) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(.ant-tabs-tab-active .ant-tabs-tab-btn,.ant-btn-link) {
  color: var(--abgi-accent-text) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .ant-btn-primary:not(:disabled) {
  background: linear-gradient(135deg, #2563eb, #1d4ed8) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .ant-btn-primary:not(:disabled):hover {
  background: linear-gradient(135deg, #2563eb, #1d4ed8) !important;
  border-color: var(--abgi-accent-text) !important;
  box-shadow: var(--abgi-shadow) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(.ant-input-disabled,.ant-select-disabled .ant-select-selector) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text-muted) !important;
}

/* 液态玻璃：任务面板使用玻璃效果，主操作采用系统蓝，校验错误继续保留红色提示。 */
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(.duty-profile,.list-panel,.pink-card,.task-item-card) {
  background: var(--abgi-surface) !important;
  border-color: var(--abgi-border) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  box-shadow: var(--abgi-shadow) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .hover-effect:hover {
  box-shadow: var(--abgi-shadow) !important;
  border-color: var(--abgi-accent) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(.profile-kicker,.panel-kicker,.task-option-badge,.task-order,.param-example-btn,.text-btn) {
  color: var(--abgi-accent-text) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .submit-btn {
  background: linear-gradient(135deg, #2563eb, #1d4ed8) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
  box-shadow: var(--abgi-shadow) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .submit-btn:hover {
  background: linear-gradient(135deg, #2563eb, #1d4ed8) !important;
  border-color: var(--abgi-accent-text) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .maa-field-error,
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .maa-field-label em {
  color: var(--abgi-danger) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .task-option-badge {
  background: var(--abgi-accent-soft) !important;
  border-color: var(--abgi-border) !important;
}

/* 液态玻璃：下拉菜单挂载到页面外层时，任务标识仍沿用系统蓝强调。 */
html[data-theme="dark"] .ant-select-dropdown .task-option-badge {
  background: var(--abgi-accent-soft) !important;
  color: var(--abgi-accent-text) !important;
  border-color: var(--abgi-border) !important;
}
/* 液态玻璃：保留运行、暂停和删除的语义悬停色，深色文字保证按钮内容清晰。 */
html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) :is(.run-btn, .resume-btn):not(:disabled):hover {
  background: var(--abgi-success) !important;
  border-color: var(--abgi-success) !important;
  color: var(--abgi-bg) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .pause-btn:not(:disabled):hover {
  background: var(--abgi-warning) !important;
  border-color: var(--abgi-warning) !important;
  color: var(--abgi-bg) !important;
}

html[data-theme="dark"] :is(.task-cron-page, .task-cron-flow-options) .delete-btn:not(:disabled):hover {
  background: var(--abgi-danger) !important;
  border-color: var(--abgi-danger) !important;
  color: var(--abgi-bg) !important;
}
</style>
