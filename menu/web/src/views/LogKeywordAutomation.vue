<template>
  <div class="log-automation-page">
    <div class="hero-glow hero-glow-left"></div>
    <div class="hero-glow hero-glow-right"></div>

    <div class="log-automation-shell">
      <section class="page-hero">
        <span class="hero-float hero-float-1" aria-hidden="true">💕</span>
        <span class="hero-float hero-float-2" aria-hidden="true">✨</span>
        <span class="hero-float hero-float-3" aria-hidden="true">⭐</span>
        <span class="hero-float hero-float-4" aria-hidden="true">🎀</span>

        <div class="hero-title-wrap">
          <div class="hero-icon" aria-hidden="true">
            <NodeIndexOutlined />
          </div>
          <div class="hero-text">
            <h1>
              日志自动化行为编排
              <span class="hero-sparkle">✨</span>
            </h1>
            <p>检测到日志关键词后，会乖乖按顺序执行你配置的每一个行为节点哦～</p>
          </div>
        </div>

        <div class="hero-mascot" aria-hidden="true">
          <span class="mascot-face">(ฅ'ω'ฅ)</span>
          <span class="mascot-bubble">命中就开工！</span>
        </div>

        <div class="hero-actions">
          <a-button
            class="ghost-btn"
            :disabled="importing || parsingImport"
            @click="goHome"
          >
            返回首页
          </a-button>
        </div>
      </section>

      <a-row :gutter="[24, 24]">
        <a-col :xs="24" :xl="9">
          <div class="sticky-panel">
            <a-card :bordered="false" class="editor-card">
              <template #title>
                <div class="card-title">
                  <span class="card-title-mark"></span>
                  <span>{{ isEditing ? '编辑规则' : '新建规则' }}</span>
                </div>
              </template>

              <a-alert class="tip-alert" type="info" show-icon>
                <template #message>
                  当日志输出匹配关键词时，会从左到右执行你配置的行为节点。
                </template>
              </a-alert>

              <a-form layout="vertical">
                <a-form-item label="关键词">
                  <!-- 每个关键词独立选择包含匹配或正则匹配模式。 -->
                  <div class="keyword-editor-list">
                    <div
                      v-for="(keyword, index) in formState.keywords"
                      :key="keyword.localId"
                      class="keyword-editor-row"
                    >
                      <a-input
                        v-model:value="keyword.keyword"
                        class="keyword-editor-input"
                        placeholder="输入日志关键词或正则表达式"
                        allow-clear
                      />
                      <a-select
                        v-model:value="keyword.matchMode"
                        class="keyword-editor-mode"
                        :options="keywordMatchModeOptions"
                      />
                      <a-button
                        type="text"
                        danger
                        :disabled="formState.keywords.length === 1"
                        aria-label="删除关键词"
                        title="删除关键词"
                        @click="removeKeyword(index)"
                      >
                        删除
                      </a-button>
                    </div>
                    <a-button type="dashed" block @click="addKeyword">
                      新增关键词
                    </a-button>
                  </div>
                </a-form-item>

                <a-form-item label="规则状态">
                  <div class="switch-line">
                    <a-switch v-model:checked="formState.enabled" />
                    <span>{{ formState.enabled ? '启用中' : '已停用' }}</span>
                  </div>
                </a-form-item>

                <div class="flow-editor-head">
                  <span>行为节点</span>
                  <a-button type="dashed" @click="addAction">新增节点</a-button>
                </div>

                <!-- 卡片只允许从专用手柄拖动，输入框和选择器继续处理各自的交互。 -->
                <div ref="flowEditorListRef" class="flow-editor-list">
                  <div
                    v-for="(action, index) in formState.actions"
                    :key="action.localId"
                    class="flow-editor-item"
                  >
                    <div class="flow-node-head">
                      <button
                        type="button"
                        class="flow-node-drag-handle"
                        :disabled="formState.actions.length <= 1"
                        aria-label="拖动调整节点顺序"
                        title="拖动调整节点顺序"
                      >
                        <HolderOutlined />
                      </button>
                      <span class="flow-node-index">{{ index + 1 }}</span>
                      <a-select
                        v-model:value="action.behavior"
                        class="flow-node-select"
                        placeholder="搜索或选择行为"
                        allow-clear
                        show-search
                        :filter-option="filterBehaviorOption"
                        @change="handleBehaviorChange(action)"
                      >
                        <a-select-option
                          v-for="behavior in behaviorOptions"
                          :key="behavior.value"
                          :value="behavior.value"
                        >
                          {{ behavior.label }}
                        </a-select-option>
                      </a-select>
                      <!-- 首尾按钮分别禁用，微调与拖动共用同一个节点移动方法。 -->
                      <div class="flow-node-actions">
                        <a-button
                          class="move-node-btn"
                          type="text"
                          size="small"
                          shape="circle"
                          aria-label="上移节点"
                          title="上移节点"
                          :disabled="index === 0"
                          @click="moveAction(index, index - 1)"
                        >
                          <template #icon><ArrowUpOutlined /></template>
                        </a-button>
                        <a-button
                          class="move-node-btn"
                          type="text"
                          size="small"
                          shape="circle"
                          aria-label="下移节点"
                          title="下移节点"
                          :disabled="index === formState.actions.length - 1"
                          @click="moveAction(index, index + 1)"
                        >
                          <template #icon><ArrowDownOutlined /></template>
                        </a-button>
                        <a-button
                          class="delete-node-btn"
                          danger
                          type="text"
                          shape="circle"
                          aria-label="删除节点"
                          title="删除节点"
                          :disabled="formState.actions.length === 1"
                          @click="removeAction(index)"
                        >
                          <template #icon><DeleteOutlined /></template>
                        </a-button>
                      </div>
                    </div>

                    <div v-if="findBehavior(action.behavior)" class="behavior-desc">
                      {{ findBehavior(action.behavior)?.description }}
                    </div>

                    <!-- 望月启停统一读取本机的项目目录，节点无需参数编辑器。 -->
                    <div v-if="!MOONGAZER_BEHAVIORS.has(action.behavior)" class="flow-node-body">
                      <!-- 队列选择提示使用来源页面的新名称，保留脚本队列行为。 -->
                      <a-select
                        v-if="action.behavior === 'run_managed_queue'"
                        v-model:value="action.data"
                        :options="scriptQueueOptions"
                        :loading="scriptQueueLoading"
                        placeholder="请选择凯瑟琳工坊中的队列"
                        show-search
                        allow-clear
                        @focus="ensureScriptQueues"
                      />
                      <!-- 远程脚本参数只保存节点 ID 与脚本昵称，不接触节点凭据。 -->
                      <div v-else-if="action.behavior === 'run_remote_managed_script'" class="remote-managed-script-fields">
                        <a-select
                          :value="getRemoteManagedScriptField(action, 'connectionId') || undefined"
                          :options="abgiTeamConnectionOptions"
                          :loading="abgiTeamConnectionsLoading"
                          placeholder="选择团酱节点"
                          show-search
                          allow-clear
                          :filter-option="filterRemoteConnectionOption"
                          @focus="() => loadAbgiTeamConnections()"
                          @change="value => handleRemoteConnectionChange(action, value)"
                        />
                        <a-auto-complete
                          :value="getRemoteManagedScriptField(action, 'scriptName')"
                          :options="remoteManagedScriptOptions"
                          :loading="remoteManagedScriptsLoading"
                          :filter-option="filterRemoteScriptOption"
                          placeholder="选择或输入凯瑟琳工坊脚本昵称"
                          allow-clear
                          @focus="loadRemoteManagedScripts(getRemoteManagedScriptField(action, 'connectionId'))"
                          @change="value => updateRemoteManagedScriptJSON(action, { scriptName: value })"
                        />
                        <span v-if="remoteManagedScriptHint" class="remote-managed-script-hint">{{ remoteManagedScriptHint }}</span>
                      </div>
                      <!-- 远程任务按团酱节点读取目录，离线时仍可手填一条龙或按执行顺序添加配置组。 -->
                      <div v-else-if="action.behavior === 'run_remote_bgi_task'" class="remote-bgi-task-fields">
                        <a-select
                          :value="getRemoteBGITaskField(action, 'connectionId') || undefined"
                          :options="abgiTeamConnectionOptions"
                          :loading="abgiTeamConnectionsLoading"
                          placeholder="选择团酱节点"
                          show-search
                          allow-clear
                          :filter-option="filterRemoteConnectionOption"
                          @focus="() => loadAbgiTeamConnections()"
                          @change="value => handleRemoteBGITaskConnectionChange(action, value)"
                        />
                        <a-select
                          :value="getRemoteBGITaskField(action, 'taskType')"
                          :options="remoteBGITaskTypeOptions"
                          placeholder="选择任务类型"
                          @change="value => handleRemoteBGITaskTypeChange(action, value)"
                        />
                        <a-auto-complete
                          v-if="getRemoteBGITaskField(action, 'taskType') === 'one_long'"
                          class="remote-bgi-task-target"
                          :value="getRemoteBGITaskField(action, 'name')"
                          :options="getRemoteBGIOneLongOptions(action)"
                          :filter-option="filterRemoteScriptOption"
                          placeholder="选择或输入一条龙名称"
                          allow-clear
                          @focus="() => loadRemoteBGICatalog(getRemoteBGITaskField(action, 'connectionId'))"
                          @change="value => updateRemoteBGITaskJSON(action, { name: value })"
                        />
                        <a-select
                          v-else-if="getRemoteBGITaskField(action, 'taskType') === 'script_groups'"
                          class="remote-bgi-task-target"
                          mode="tags"
                          :value="getRemoteBGITaskField(action, 'names')"
                          :options="getRemoteBGIScriptGroupOptions(action)"
                          :token-separators="[]"
                          :loading="getRemoteBGICatalogLoading(action)"
                          :filter-option="filterRemoteScriptOption"
                          placeholder="按执行顺序选择配置组，或输入名称后按回车添加"
                          allow-clear
                          @focus="() => loadRemoteBGICatalog(getRemoteBGITaskField(action, 'connectionId'))"
                          @inputKeyDown="event => handleRemoteBGIGroupKeyDown(action, event)"
                          @change="value => updateRemoteBGITaskJSON(action, { names: value })"
                        />
                        <span v-if="getRemoteBGICatalogHint(action)" class="remote-bgi-task-hint">{{ getRemoteBGICatalogHint(action) }}</span>
                      </div>
                      <MaaRunConfigEditor
                        v-else-if="action.behavior === 'run_maa_pipeline'"
                        v-model="action.data"
                        :ref="instance => setMaaEditorRef(action.localId, instance)"
                      />
                      <!-- 独立检测行为将备注与条件一起保存。 -->
                      <MoongazerArtifactCronFields
                        v-else-if="action.behavior === MOONGAZER_ARTIFACT_BEHAVIOR"
                        :draft="action.moongazerArtifact"
                        :show-mark="true"
                        @change="syncArtifactAction(action)"
                      />
                      <!-- 每个日志节点独立维护模型和新密钥，专用密码框仅供写入。 -->
                      <AiMonitorCronFields
                        v-else-if="action.behavior === AI_MONITOR_BEHAVIOR"
                        :draft="action.aiMonitor"
                        :saved="action.savedMonitor"
                      />
                      <a-select
                        v-else-if="action.behavior === 'obs_set_program_scene'"
                        v-model:value="action.data"
                        :options="obsSceneOptions"
                        :loading="obsInventoryLoading"
                        placeholder="选择 OBS 场景"
                        show-search
                        allow-clear
                        @focus="loadOBSInventory"
                      />
                      <div v-else-if="action.behavior === 'obs_set_scene_item_enabled'" class="obs-action-fields">
                        <a-select
                          :value="getOBSActionField(action, 'sceneName') || undefined"
                          :options="obsSceneOptions"
                          :loading="obsInventoryLoading"
                          placeholder="选择场景"
                          @focus="loadOBSInventory"
                          @change="(value) => setOBSSceneItemScene(action, value)"
                        />
                        <a-select
                          :value="getOBSActionField(action, 'sceneItemId') || undefined"
                          :options="getOBSSceneItemOptions(action)"
                          placeholder="选择来源"
                          @change="(value) => updateOBSActionJSON(action, { sceneItemId: value })"
                        />
                        <a-switch
                          :checked="getOBSActionField(action, 'enabled') !== false"
                          checked-children="显示"
                          un-checked-children="隐藏"
                          @change="(value) => updateOBSActionJSON(action, { enabled: value })"
                        />
                      </div>
                      <div v-else-if="action.behavior === 'obs_set_input_mute'" class="obs-action-fields two-fields">
                        <a-select
                          :value="getOBSActionField(action, 'inputName') || undefined"
                          :options="obsInputOptions"
                          :loading="obsInventoryLoading"
                          placeholder="选择音频输入"
                          @focus="loadOBSInventory"
                          @change="(value) => updateOBSActionJSON(action, { inputName: value, muted: getOBSActionField(action, 'muted') === true })"
                        />
                        <a-switch
                          :checked="getOBSActionField(action, 'muted') === true"
                          checked-children="静音"
                          un-checked-children="有声"
                          @change="(value) => updateOBSActionJSON(action, { muted: value })"
                        />
                      </div>
                      <div v-else-if="action.behavior === 'obs_set_input_volume'" class="obs-action-fields two-fields">
                        <a-select
                          :value="getOBSActionField(action, 'inputName') || undefined"
                          :options="obsInputOptions"
                          :loading="obsInventoryLoading"
                          placeholder="选择音频输入"
                          @focus="loadOBSInventory"
                          @change="(value) => updateOBSActionJSON(action, { inputName: value, volumePercent: getOBSActionField(action, 'volumePercent') ?? 100 })"
                        />
                        <a-input-number
                          :value="getOBSActionField(action, 'volumePercent') ?? 100"
                          :min="0"
                          :max="100"
                          addon-after="%"
                          @change="(value) => updateOBSActionJSON(action, { volumePercent: Number(value) })"
                        />
                      </div>
                      <a-select
                        v-else-if="action.behavior === 'obs_save_source_screenshot'"
                        v-model:value="action.data"
                        :options="obsSourceOptions"
                        :loading="obsInventoryLoading"
                        placeholder="选择 OBS 来源"
                        show-search
                        allow-clear
                        @focus="loadOBSInventory"
                      />
                      <a-auto-complete
                        v-else-if="action.behavior === 'play_macro'"
                        v-model:value="action.data"
                        :options="macroOptions"
                        :filter-option="filterMacroOption"
                        placeholder="选择宏，或输入宏 ID/名称/高级 JSON"
                        allow-clear
                      />
                      <a-auto-complete
                        v-else-if="['start_rdp_profile', 'logoff_rdp_profile'].includes(action.behavior)"
                        v-model:value="action.data"
                        :options="rdpProfileOptions"
                        :filter-option="filterRDPProfileOption"
                        placeholder="选择 RDP 档案，或输入档案 ID/名称/用户名"
                        allow-clear
                        @focus="() => loadRDPProfiles()"
                      />
                      <div
                        v-else-if="action.behavior === 'run_session_action'"
                        class="session-action-param-fields"
                      >
                        <a-alert
                          v-if="!sessionActionStatus.enabled"
                          type="warning"
                          show-icon
                          :message="sessionActionStatus.reason || '会话程序当前不可用'"
                          description="请先在会话程序页面完成配置后再保存此行为。"
                        />
                        <a-select
                          :value="getSessionActionField(action, 'profileId') || undefined"
                          :options="rdpProfileOptions"
                          :loading="sessionActionLoading"
                          :disabled="!sessionActionStatus.enabled"
                          placeholder="选择 RDP 档案"
                          show-search
                          allow-clear
                          :filter-option="filterRDPProfileOption"
                          @focus="() => loadSessionActionResources()"
                          @change="(value) => updateSessionActionJSON(action, { profileId: value })"
                        />
                        <a-select
                          :value="getSessionActionField(action, 'actionId') || undefined"
                          :options="sessionActionOptions"
                          :loading="sessionActionLoading"
                          :disabled="!sessionActionStatus.enabled"
                          placeholder="选择动作模板"
                          show-search
                          allow-clear
                          :filter-option="filterSessionActionOption"
                          @focus="() => loadSessionActionResources()"
                          @change="(value) => updateSessionActionJSON(action, { actionId: value })"
                        />
                      </div>
                      <div
                        v-else-if="action.behavior === 'control_task_cron'"
                        class="task-cron-param-row"
                      >
                        <a-select
                          :value="getControlTaskCronTarget(action)"
                          :options="taskCronOptions"
                          :loading="taskCronLoading"
                          placeholder="选择定时任务"
                          allow-clear
                          show-search
                          :filter-option="filterTaskCronOption"
                          @focus="() => loadTaskCrons()"
                          @change="(value) => handleControlTaskCronTargetChange(action, value)"
                        />
                        <a-select
                          :value="getControlTaskCronOperation(action)"
                          class="task-cron-operation-select"
                          placeholder="动作"
                          @change="(value) => handleControlTaskCronOperationChange(action, value)"
                        >
                          <a-select-option value="启动">启动</a-select-option>
                          <a-select-option value="关闭">关闭</a-select-option>
                        </a-select>
                      </div>
                      <div
                        v-else-if="action.behavior === 'create_once_task_cron'"
                        class="create-task-cron-fields"
                      >
                        <a-select
                          :value="getCreateOnceTaskCronField(action, 'name') || undefined"
                          :options="taskCronTypeOptions"
                          :loading="taskCronTypeLoading"
                          placeholder="选择要创建的定时任务"
                          allow-clear
                          show-search
                          option-filter-prop="label"
                          @focus="() => loadTaskCronTypes()"
                          @change="(value) => handleCreateOnceTaskCronTypeChange(action, value)"
                        />
                        <!-- 一次性任务沿用下方的外层备注，内层仅保存账号和条件。 -->
                        <MoongazerArtifactCronFields
                          v-if="getCreateOnceTaskCronField(action, 'name') === MOONGAZER_ARTIFACT_TASK"
                          :draft="action.onceMoongazerArtifact"
                          :show-mark="false"
                          @change="syncArtifactAction(action)"
                        />
                        <a-textarea
                          v-else
                          :value="getCreateOnceTaskCronField(action, 'data')"
                          :placeholder="getCreateOnceTaskCronDataPlaceholder(action)"
                          :auto-size="{ minRows: 2, maxRows: 4 }"
                          allow-clear
                          @change="(event) => updateCreateOnceTaskCronJSON(action, { data: event.target.value })"
                        />
                        <div class="create-task-cron-inline-fields">
                          <a-input-number
                            :value="getCreateOnceTaskCronField(action, 'delaySeconds')"
                            :min="1"
                            :max="31536000"
                            :precision="0"
                            addon-after="秒后执行"
                            @change="(value) => updateCreateOnceTaskCronJSON(action, { delaySeconds: value })"
                          />
                          <a-input
                            :value="getCreateOnceTaskCronField(action, 'mark')"
                            placeholder="任务备注（可选）"
                            allow-clear
                            @change="(event) => updateCreateOnceTaskCronJSON(action, { mark: event.target.value })"
                          />
                        </div>
                        <span class="task-cron-field-help">
                          {{ getCreateOnceTaskCronDataTip(action) }}
                        </span>
                      </div>
                      <!-- 键盘行为使用步骤编辑器，支持连续按键、组合键和逐步等待。 -->
                      <div
                        v-else-if="action.behavior === 'keyboard_operation'"
                        class="keyboard-action-editor"
                      >
                        <div class="keyboard-editor-tip">
                          同一步中的按键会同时按下，全部释放后等待设定的延迟；旧版单键规则保持原始字符串兼容。
                        </div>
                        <div
                          v-for="(step, stepIndex) in getKeyboardEditor(action).steps"
                          :key="`${action.localId}-keyboard-${stepIndex}`"
                          class="keyboard-step-row"
                        >
                          <span class="keyboard-step-index">{{ stepIndex + 1 }}</span>
                          <a-select
                            :value="step.keys"
                            mode="multiple"
                            show-search
                            :options="getKeyboardKeyOptions(action)"
                            placeholder="选择一个或多个键"
                            class="keyboard-key-select"
                            :max-tag-count="3"
                            @change="(value) => updateKeyboardStepKeys(action, stepIndex, value)"
                          />
                          <a-input-number
                            :value="step.delayMs"
                            :min="0"
                            :max="600000"
                            :precision="0"
                            addon-after="ms"
                            class="keyboard-delay-input"
                            @change="(value) => updateKeyboardStepDelay(action, stepIndex, value)"
                          />
                          <div class="keyboard-step-actions">
                            <a-button
                              size="small"
                              type="text"
                              :disabled="stepIndex === 0"
                              @click="moveKeyboardStep(action, stepIndex, -1)"
                            >
                              上移
                            </a-button>
                            <a-button
                              size="small"
                              type="text"
                              :disabled="stepIndex === getKeyboardEditor(action).steps.length - 1"
                              @click="moveKeyboardStep(action, stepIndex, 1)"
                            >
                              下移
                            </a-button>
                            <a-button
                              size="small"
                              danger
                              type="text"
                              :disabled="getKeyboardEditor(action).steps.length === 1"
                              @click="removeKeyboardStep(action, stepIndex)"
                            >
                              删除
                            </a-button>
                          </div>
                        </div>
                        <div class="keyboard-editor-footer">
                          <a-button type="dashed" size="small" @click="addKeyboardStep(action)">
                            新增按键步骤
                          </a-button>
                          <span class="keyboard-preview-text">
                            {{ formatKeyboardActionData(action) }}
                          </span>
                        </div>
                      </div>
                      <a-input
                        v-else
                        v-model:value="action.data"
                        :placeholder="findBehavior(action.behavior)?.dataPlaceholder || '参数内容'"
                        allow-clear
                      />
                    </div>
                  </div>
                </div>

                <div class="editor-preview">
                  <div class="preview-caption">执行流程预览</div>
                  <div class="preview-pipeline">
                    <div class="preview-source-chip">
                      <span class="preview-label">日志命中</span>
                      <div class="preview-keywords" v-if="formState.keywords.length">
                        <a-tag v-for="kw in formState.keywords" :key="kw.localId" color="pink">
                          {{ kw.keyword || '未填写关键词' }}
                          <small v-if="kw.matchMode === 'regex'">（正则）</small>
                        </a-tag>
                      </div>
                      <strong v-else>等待输入关键词</strong>
                    </div>
                    <!-- 日志来源位于排序容器外；每个行为只占一个直接子元素，索引与数组一致。 -->
                    <div
                      ref="previewActionListRef"
                      class="preview-action-list"
                      :class="{ 'preview-action-list-disabled': formState.actions.length <= 1 }"
                    >
                      <div
                        v-for="(action, index) in formState.actions"
                        :key="action.localId"
                        class="preview-action-item"
                      >
                        <span class="preview-arrow" aria-hidden="true"></span>
                        <div
                          class="preview-chip"
                          :class="{ 'preview-chip-empty': !hasActionData(action) }"
                          :title="formatActionData(action)"
                        >
                          <span class="preview-chip-index">{{ index + 1 }}</span>
                          <span class="preview-chip-label">{{ findBehavior(action.behavior)?.label || '待选择行为' }}</span>
                        </div>
                      </div>
                    </div>
                  </div>
                </div>

                <div class="editor-actions">
                  <a-button
                    type="primary"
                    class="save-btn"
                    :loading="saving"
                    :disabled="importing || parsingImport"
                    @click="submitRule"
                  >
                    {{ isEditing ? '保存修改' : '创建规则' }}
                  </a-button>
                  <a-button
                    :disabled="importing || parsingImport || importPreviewVisible"
                    @click="resetForm"
                  >
                    重置
                  </a-button>
                </div>
              </a-form>
            </a-card>
          </div>
        </a-col>

        <a-col :xs="24" :xl="15">
          <a-spin :spinning="loading">
            <div class="rules-header">
              <div class="rules-heading">
                <h2>已配置规则</h2>
                <div class="rules-stats">
                  <span class="stat-chip"><b>{{ ruleList.length }}</b> 条规则</span>
                  <span class="stat-chip"><b>{{ ruleStats.keywordCount }}</b> 个关键词</span>
                  <span class="stat-chip"><b>{{ ruleStats.actionCount }}</b> 个行为节点</span>
                </div>
                <!-- 规则筛选条原位放在标题区下方，不改变右侧规则卡片布局。 -->
                <div class="rule-filter-bar">
                  <a-input
                    v-model:value="ruleKeywordFilter"
                    class="rule-filter-input"
                    allow-clear
                    placeholder="搜索规则关键词"
                  />
                  <a-segmented
                    v-model:value="ruleStatusFilter"
                    class="rule-filter-status"
                    :options="ruleStatusOptions"
                  />
                  <span class="rule-filter-count">匹配 {{ filteredRuleList.length }} / 共 {{ ruleList.length }}</span>
                </div>
              </div>
              <div class="transfer-actions">
                <a-upload
                  class="transfer-upload"
                  accept=".json,application/json"
                  :file-list="[]"
                  :show-upload-list="false"
                  :before-upload="handleImportSingleRuleFile"
                  :disabled="loading || !rulesLoaded || behaviorLoading || saving || importing || parsingImport || importPreviewVisible"
                >
                  <a-button
                    class="transfer-button"
                    :loading="parsingImport"
                    :disabled="loading || !rulesLoaded || behaviorLoading || saving || importing || parsingImport || importPreviewVisible"
                  >
                    <template #icon><UploadOutlined /></template>
                    导入单条规则
                  </a-button>
                </a-upload>
                <a-upload
                  class="transfer-upload"
                  accept=".json,application/json"
                  :file-list="[]"
                  :show-upload-list="false"
                  :before-upload="handleImportRulesFile"
                  :disabled="loading || !rulesLoaded || behaviorLoading || saving || importing || parsingImport || importPreviewVisible"
                >
                  <a-button
                    class="transfer-button"
                    :loading="importing || parsingImport"
                    :disabled="loading || !rulesLoaded || behaviorLoading || saving || importing || parsingImport || importPreviewVisible"
                  >
                    <template #icon><UploadOutlined /></template>
                    导入批量配置
                  </a-button>
                </a-upload>
                <a-button
                  class="transfer-button transfer-export-all"
                  :disabled="loading || !rulesLoaded || behaviorLoading || saving || importing || parsingImport || importPreviewVisible"
                  @click="exportRulesJson"
                >
                  <template #icon><DownloadOutlined /></template>
                  导出全部配置
                </a-button>
              </div>
            </div>

            <a-empty
              v-if="!filteredRuleList.length"
              :description="ruleList.length ? '没有匹配的日志编排规则' : '还没有日志编排规则，先创建一条试试'"
            />

            <div v-else class="rule-grid">
              <article
                v-for="rule in filteredRuleList"
                :key="rule.id"
                class="rule-card"
              >
                <div class="rule-card-top">
                  <div class="rule-summary">
                    <div class="rule-keywords-list">
                      <a-tag
                        v-for="kw in (rule.keywords || [])"
                        :key="kw.id || kw.keyword"
                        class="rule-keyword-tag"
                        color="pink"
                      >
                        {{ keywordText(kw) }}
                        <small v-if="keywordMatchMode(kw) === 'regex'">（正则）</small>
                      </a-tag>
                    </div>
                    <div class="rule-meta">
                      <a-tag :color="rule.enabled ? 'green' : 'default'">
                        {{ rule.enabled ? '启用' : '停用' }}
                      </a-tag>
                      <span>节点 {{ rule.actions?.length || 0 }}</span>
                    </div>
                  </div>
                  <div class="rule-ops">
                    <a-button
                      class="rule-op-button"
                      type="text"
                      aria-label="导出此规则"
                      title="导出此规则"
                      :disabled="!rulesLoaded || importing || parsingImport || importPreviewVisible"
                      @click="exportSingleRuleJson(rule)"
                    >
                      <template #icon><DownloadOutlined /></template>
                      <span class="rule-op-label">导出此规则</span>
                    </a-button>
                    <a-button
                      class="rule-op-button"
                      type="text"
                      aria-label="编辑规则"
                      title="编辑规则"
                      :disabled="!rulesLoaded || importing || parsingImport || importPreviewVisible"
                      @click="startEdit(rule)"
                    >
                      <template #icon><EditOutlined /></template>
                      <span class="rule-op-label">编辑</span>
                    </a-button>
                    <a-popconfirm
                      title="确定删除这条规则吗？"
                      ok-text="删除"
                      cancel-text="取消"
                      @confirm="deleteRule(rule.id)"
                    >
                      <a-button
                        class="rule-op-button"
                        danger
                        type="text"
                        aria-label="删除规则"
                        title="删除规则"
                        :disabled="!rulesLoaded || importing || parsingImport || importPreviewVisible"
                      >
                        <template #icon><DeleteOutlined /></template>
                        <span class="rule-op-label">删除</span>
                      </a-button>
                    </a-popconfirm>
                  </div>
                </div>

                <div class="rule-flow-board">
                  <div class="rule-flow-source">
                    <span class="rule-flow-source-label">日志命中</span>
                    <div class="rule-flow-keywords">
                      <strong v-for="kw in (rule.keywords || [])" :key="kw.id || kw.keyword">
                        {{ keywordText(kw) }}<small v-if="keywordMatchMode(kw) === 'regex'">（正则）</small>
                      </strong>
                    </div>
                  </div>
                  <ol class="rule-flow-steps">
                    <li
                      v-for="(action, index) in rule.actions"
                      :key="action.id || `${rule.id}-${index}`"
                      class="rule-flow-step"
                    >
                      <span class="step-badge">{{ index + 1 }}</span>
                      <div class="step-content">
                        <div class="step-title">{{ findBehavior(action.behavior)?.label || action.behavior }}</div>
                        <div class="step-desc" :title="formatActionData(action)">{{ formatActionData(action) }}</div>
                      </div>
                    </li>
                  </ol>
                </div>
              </article>
            </div>
          </a-spin>
        </a-col>
      </a-row>
    </div>

    <a-modal
      v-model:open="importPreviewVisible"
      :title="importPreview?.importMode === 'single' ? '导入单条日志编排规则' : '导入批量日志编排配置'"
      :ok-text="importPreview?.createRules?.length ? (importPreview.importMode === 'single' ? '导入此规则' : '导入新增规则') : '没有可新增规则'"
      cancel-text="取消"
      :confirm-loading="importing"
      :ok-button-props="{ disabled: importing || !importPreview?.createRules?.length }"
      :cancel-button-props="{ disabled: importing }"
      :closable="!importing"
      :keyboard="!importing"
      :mask-closable="!importing"
      @ok="confirmImportRules"
      @cancel="cancelImportPreview"
    >
      <template v-if="importPreview">
        <div class="import-file-name" :title="importPreview.fileName">
          {{ importPreview.fileName }}
        </div>

        <a-descriptions
          class="import-summary"
          size="small"
          bordered
          :column="{ xs: 1, sm: 3 }"
        >
          <a-descriptions-item label="文件规则">
            {{ importPreview.totalRules }}
          </a-descriptions-item>
          <a-descriptions-item label="将新增">
            {{ importPreview.createRules.length }}
          </a-descriptions-item>
          <a-descriptions-item label="重复跳过">
            {{ importPreview.skippedRules.length }}
          </a-descriptions-item>
          <a-descriptions-item label="文件关键词">
            {{ importPreview.keywordCount }}
          </a-descriptions-item>
          <a-descriptions-item label="新增关键词">
            {{ importPreview.newKeywordCount }}
          </a-descriptions-item>
          <a-descriptions-item label="文件行为">
            {{ importPreview.actionCount }}
          </a-descriptions-item>
          <a-descriptions-item label="新增行为">
            {{ importPreview.newActionCount }}
          </a-descriptions-item>
        </a-descriptions>

        <a-alert
          v-if="importPreview.skippedRules.length"
          class="import-alert"
          type="info"
          show-icon
          :message="`${importPreview.skippedRules.length} 条规则因关键词已存在而跳过`"
          description="以下冲突规则不会覆盖或修改现有配置，详细对应关系如下。"
        />

        <div v-if="importPreview.skippedRules.length" class="import-conflict-list">
          <div
            v-for="skipped in importPreview.skippedRules"
            :key="`skipped-${skipped.index}`"
            class="import-conflict-item"
          >
            <div class="import-conflict-head">
              <strong>导入规则 {{ skipped.index + 1 }}</strong>
              <a-tag color="red">整条跳过</a-tag>
            </div>

            <div class="import-conflict-row">
              <span>导入关键词</span>
              <div class="import-conflict-keywords">
                <a-tag
                  v-for="keyword in skipped.rule.keywords"
                  :key="`import-${skipped.index}-${keywordText(keyword)}-${keywordMatchMode(keyword)}`"
                  :color="hasKeywordConflict(skipped.conflicts, keyword) ? 'red' : 'default'"
                >
                  {{ keywordText(keyword) }}<small v-if="keywordMatchMode(keyword) === 'regex'">（正则）</small>
                </a-tag>
              </div>
            </div>

            <div
              v-for="existing in skipped.existingRules"
              :key="`existing-${skipped.index}-${existing.index}`"
              class="import-existing-rule"
            >
              <div class="import-existing-rule-head">
                <strong>
                  {{ existing.id ? `现有规则 #${existing.id}` : `现有规则 ${existing.index + 1}` }}
                </strong>
                <a-tag :color="existing.enabled ? 'green' : 'default'">
                  {{ existing.enabled ? '启用' : '停用' }}
                </a-tag>
              </div>
              <div class="import-conflict-row">
                <span>冲突关键词</span>
                <div class="import-conflict-keywords">
                  <a-tag
                    v-for="keyword in existing.conflictingKeywords"
                    :key="`conflict-${skipped.index}-${existing.index}-${keywordText(keyword)}-${keywordMatchMode(keyword)}`"
                    color="red"
                  >
                    {{ keywordText(keyword) }}<small v-if="keywordMatchMode(keyword) === 'regex'">（正则）</small>
                  </a-tag>
                </div>
              </div>
              <div class="import-conflict-row">
                <span>现有关键词</span>
                <div class="import-conflict-keywords">
                  <a-tag
                    v-for="keyword in existing.keywords"
                    :key="`current-${skipped.index}-${existing.index}-${keywordText(keyword)}-${keywordMatchMode(keyword)}`"
                  >
                    {{ keywordText(keyword) }}<small v-if="keywordMatchMode(keyword) === 'regex'">（正则）</small>
                  </a-tag>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div class="import-merge-note">
          {{ importPreview.importMode === 'single' ? '单条导入策略' : '批量导入策略' }}：仅新增规则；包含现有关键词的整条规则会跳过，不会覆盖或删除当前配置。
          当前接口按规则逐条写入，若中途发生服务错误可能只完成部分规则。
        </div>

        <a-alert
          v-if="importPreview.referenceCount"
          class="import-alert"
          type="warning"
          show-icon
          message="文件中包含当前环境资源引用"
          description="宏、定时任务、配置组或本地文件参数会原样保留，导入后需确认对应资源仍然有效。"
        />

        <a-alert
          v-if="importPreview.validationWarningCount"
          class="import-alert"
          type="warning"
          show-icon
          :message="`有 ${importPreview.validationWarningCount} 项导入内容需要复核`"
          :description="importPreview.validationWarningText"
        />

        <a-alert
          v-if="importPreview.dangerousCount"
          class="import-alert"
          type="error"
          show-icon
          :message="`文件包含 ${importPreview.dangerousCount} 个可能产生副作用的行为`"
          :description="`涉及：${importPreview.dangerousBehaviorText}。请确认参数来源；勾选保留启用状态后会立即生效。`"
        />

        <!-- AI 监控凭据只保存在原设备，导入该类规则时始终等待用户补填。 -->
        <a-alert
          v-if="importPreview.createRules.some(rule => rule.actions.some(action => action.behavior === AI_MONITOR_BEHAVIOR))"
          class="import-alert"
          type="warning"
          show-icon
          message="包含 AI 监控的规则将以停用状态导入"
          description="导入后请编辑规则，为每个 AI 监控节点填写 API Key，再启用规则。"
        />
        <div v-if="importPreview.createRules.length" class="import-enable-option">
          <a-checkbox v-model:checked="keepImportedEnabled" :disabled="importing">
            保留文件中的启用状态
          </a-checkbox>
          <span v-if="keepImportedEnabled">全部规则写入成功后，恢复可启用规则的原状态。</span>
          <span v-else>所有新增规则会以停用状态导入。</span>
        </div>

        <div v-if="importing" class="import-progress">
          正在导入：已处理 {{ importProgress.done }} / {{ importProgress.total }} 条规则
        </div>
      </template>
    </a-modal>
  </div>
</template>

<script setup>
// 两个排序入口共享 Vue 状态，并随组件挂载和卸载管理 Sortable 实例。
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { message } from 'ant-design-vue'
import { ArrowDownOutlined, ArrowUpOutlined, DeleteOutlined, DownloadOutlined, EditOutlined, HolderOutlined, NodeIndexOutlined, UploadOutlined } from '@ant-design/icons-vue'
import Sortable from 'sortablejs'
import { apiMethods } from '@/utils/api'
import { getTaskDisplayName } from '@/utils/workshopDisplay.mjs' // 定时任务引用仅转换显示名称，保留历史匹配参数。
// 日志触发与值班表共用模型配置界面，密钥按各自的节点保存。
import AiMonitorCronFields from '@/components/AiMonitorCronFields.vue'
// 两种望月检测节点共用值班表参数编辑器和校验契约。
import MoongazerArtifactCronFields from '@/components/MoongazerArtifactCronFields.vue'
import {
  MOONGAZER_ARTIFACT_BEHAVIOR, MOONGAZER_ARTIFACT_TASK, createMoongazerArtifactDraft,
  formatMoongazerArtifactSummary, parseMoongazerArtifactConfig, serializeMoongazerArtifactConfig,
  validateMoongazerArtifactDraft, validateMoongazerArtifactJson
} from '@/utils/moongazerArtifactCron.mjs'
import { AI_MONITOR_TASK, aiMonitorDraft, aiMonitorDraftError, aiMonitorPayload, aiMonitorPublicConfigError, aiMonitorSummary, canKeepAiMonitorKey } from '@/utils/aiMonitorCron.mjs'
import MaaRunConfigEditor from '@/components/maa/MaaRunConfigEditor.vue'
import { parseMaaCronConfig } from '@/utils/maa/maaCronConfig.mjs'
import { parseOBSActionData, serializeOBSActionData, validateOBSActionData } from '@/utils/obsAutomation.mjs'
import {
  createKeyboardStep,
  formatKeyboardAutomationSteps,
  normalizeKeyboardKeyOptions,
  parseKeyboardAutomationData,
  serializeKeyboardAutomationSteps,
  validateKeyboardAutomationData
} from '@/utils/keyboardAutomation.mjs'
import {
  AI_MONITOR_BEHAVIOR,
  MOONGAZER_BEHAVIORS,
  readAiMonitorActionConfig,
  LOG_AUTOMATION_IMPORT_MAX_BYTES,
  createLogAutomationFileStamp,
  createLogAutomationRuleExport,
  parseLogAutomationImport,
  parseLogAutomationRuleImport,
  planLogAutomationImport,
  splitLogAutomationExports
} from './logKeywordAutomationTransfer.mjs'

const loading = ref(false)
const behaviorLoading = ref(false)
const saving = ref(false)
const behaviorOptions = ref([])
const ruleList = ref([])
const rulesLoaded = ref(false)
const macros = ref([])
const rdpProfiles = ref([])
const sessionActionCatalog = ref([])
const sessionActionLoading = ref(false)
const sessionActionStatus = reactive({ enabled: false, reason: '' })
const sessionActionLoaded = ref(false)
const taskCrons = ref([])
const taskCronLoading = ref(false)
const taskCronTypes = ref([])
const taskCronTypeLoading = ref(false)
const scriptQueues = ref([]) // 保存日志编排可选择的持久化脚本队列。
const scriptQueueLoading = ref(false) // 指示日志编排队列列表加载状态。
const abgiTeamConnections = ref([]) // 远程工坊脚本和 BGI 任务共用的团酱节点。
const abgiTeamConnectionsLoading = ref(false) // 团酱节点列表读取状态。
const remoteManagedScripts = ref([]) // 当前节点凯瑟琳工坊脚本昵称候选。
const remoteManagedScriptsLoading = ref(false) // 远端工坊脚本列表读取状态。
const remoteManagedScriptHint = ref('') // 节点离线或脚本目录不可用时保留手填提示。
let remoteManagedScriptsRequestId = 0 // 记录最近一次脚本候选请求，避免旧节点响应覆盖新节点。
const remoteBGICatalogMap = ref({}) // 每个团酱节点独立保存任务目录、提示和请求序号。
const remoteBGITaskTypeOptions = [ // 任务类型与远端执行接口的标识一致。
  { value: 'one_long', label: '一条龙' },
  { value: 'script_groups', label: '配置组' }
]
const obsInventory = ref({ scenes: [], inputs: [] })
const obsInventoryLoading = ref(false)
const editingId = ref(0)
// 规则列表筛选状态只影响右侧卡片，统计仍以完整规则集合为准。
const ruleKeywordFilter = ref('')
const ruleStatusFilter = ref('all')
const ruleStatusOptions = [
  { label: '全部', value: 'all' },
  { label: '已启用', value: 'enabled' },
  { label: '已停用', value: 'disabled' }
]
const importing = ref(false)
const parsingImport = ref(false)
const importPreviewVisible = ref(false)
const importPreview = ref(null)
const keepImportedEnabled = ref(false)
const importProgress = ref({ done: 0, total: 0 })
let importRequestId = 0
let actionSeed = 1
let keywordSeed = 1
const maaEditorRefs = new Map()
// 保存会话 ID、编辑对象 ID 和草稿快照，避免旧响应复位新规则草稿。
let ruleSubmitSessionId = 0
const ruleDraftSnapshot = ref('')
let allowRulePageLeave = false

const environmentReferenceBehaviors = new Set([
  'play_macro',
  'start_multi_user',
  'logoff_multi_user',
  'start_rdp_profile',
  'logoff_rdp_profile',
  'run_session_action',
  'control_task_cron',
  'create_once_task_cron',
  'run_maa_pipeline',
  'run_bat',
  'run_vbs',
  'run_managed_script', // 脚本昵称依赖本机凯瑟琳工坊记录，纳入导入时的环境引用统计。
  'run_remote_managed_script', // 远程脚本依赖导入目标环境中的团酱节点登记。
  'run_remote_bgi_task', // 一条龙和配置组名称依赖指定团酱节点的任务目录。
  'start_group',
  'start_oneLong',
  'obs_set_program_scene',
  'obs_set_scene_item_enabled',
  'obs_set_input_mute',
  'obs_set_input_volume',
  'obs_save_source_screenshot'
])

const dangerousBehaviors = new Set([
  MOONGAZER_ARTIFACT_BEHAVIOR, // 导入前提醒用户复核检测范围。
  ...MOONGAZER_BEHAVIORS, // 导入前提示启用规则后会操作本机望月客户端。
  'close_bgi_and_game',
  'restart_bgi',
  'start_multi_user',
  'logoff_multi_user',
  'restart_multi_user',
  'start_rdp_profile',
  'logoff_rdp_profile',
  'run_session_action',
  'run_bat',
  'run_vbs',
  'run_managed_script', // 管理脚本同样会执行本机程序，复用现有导入行为提示。
  'run_remote_managed_script', // 远程工坊脚本会在指定团酱节点执行。
  'run_remote_bgi_task', // 远程任务会启动指定团酱节点的一条龙或配置组。
  'mouse_operation',
  'keyboard_operation',
  AI_MONITOR_BEHAVIOR, // 监控命中异常时会向配置的模型发送画面，并可能执行键鼠补救。
  'start_group',
  'start_oneLong',
  'control_task_cron',
  'create_once_task_cron',
  'run_maa_pipeline',
  'play_macro',
  'start_replay_buffer',
  'close_replay_buffer',
  'Save_replay_buffer',
  'obs_start_recording',
  'stop_start_recording',
  'obs_pause_recording',
  'obs_resume_recording',
  'obs_split_recording',
  'obs_create_chapter',
  'obs_start_stream',
  'obs_stop_stream',
  'obs_set_program_scene',
  'obs_set_scene_item_enabled',
  'obs_set_input_mute',
  'obs_set_input_volume',
  'obs_save_source_screenshot',
  'start_red_blood_detection',
  'stop_red_blood_detection',
  'start_revive_detection',
  'stop_revive_detection',
  'start_q_detection',
  'stop_q_detection',
  'AI-ask',
  'send_qq_group_at_notice'
])

// 望月无参数节点在执行预览和已保存规则中显示相同的目录来源。
const moongazerProjectHint = '使用望月设置中保存的项目目录'

const createEmptyAction = () => ({
  localId: `local-${actionSeed++}`,
  behavior: undefined,
  data: ''
})

// 关键词匹配模式选项，默认包含匹配以兼容历史配置。
const keywordMatchModeOptions = [
  { value: 'contains', label: '包含匹配' },
  { value: 'regex', label: '正则匹配' }
]

// 创建一行关键词编辑状态，保留本地编号用于稳定渲染。
const createKeyword = (keyword = '', matchMode = 'contains', id = '') => ({
  localId: id ? `keyword-${id}` : `keyword-local-${keywordSeed++}`,
  keyword: String(keyword || ''),
  matchMode: matchMode === 'regex' ? 'regex' : 'contains'
})

// 读取关键词文本，兼容接口返回字符串和对象两种格式。
const keywordText = (item) => typeof item === 'string'
  ? item
  : String(item?.keyword || '')

// 读取关键词匹配模式，缺失时按历史包含匹配处理。
const keywordMatchMode = (item) => item?.matchMode === 'regex' ? 'regex' : 'contains'

// 将关键词转换为通知和错误信息中的简短文字。
const keywordDisplay = (item) => `${keywordText(item)}${keywordMatchMode(item) === 'regex' ? '（正则）' : ''}`

// 判断导入预览中的关键词是否与已有规则发生文本冲突。
const hasKeywordConflict = (conflicts, keyword) => (Array.isArray(conflicts) ? conflicts : [])
  .some((item) => keywordText(item) === keywordText(keyword))

// 新增一个关键词编辑行。
const addKeyword = () => {
  formState.keywords.push(createKeyword())
}

// 删除关键词编辑行，至少保留一行供用户继续填写。
const removeKeyword = (index) => {
  if (formState.keywords.length <= 1) return
  formState.keywords.splice(index, 1)
}

// 为键盘行为建立可编辑状态；未修改时保留原始 data，确保旧规则不被重写。
const createKeyboardEditorState = (data = '', dirty = false, keyOptions = []) => {
  try {
    const parsed = parseKeyboardAutomationData(data, keyOptions)
    return {
      sourceData: String(data ?? ''),
      steps: parsed.steps.length ? parsed.steps : [createKeyboardStep()],
      dirty,
      error: ''
    }
  } catch (error) {
    return {
      sourceData: String(data ?? ''),
      steps: [createKeyboardStep()],
      dirty,
      error: error?.message || '键盘编排参数无效'
    }
  }
}

const formState = reactive({
  keywords: [createKeyword()],
  enabled: true,
  actions: [createEmptyAction()]
})

// DOM 引用与排序实例独立保存，避免把第三方实例转换为响应式对象。
const flowEditorListRef = ref(null)
const previewActionListRef = ref(null)
let flowEditorSortable = null
let previewSortable = null

// 仅移动原对象，保留节点标识、监控草稿、键盘状态及以 localId 关联的编辑器引用。
const moveAction = (oldIndex, newIndex) => {
  const actions = formState.actions
  if (!Number.isInteger(oldIndex) || !Number.isInteger(newIndex)
    || oldIndex === newIndex || oldIndex < 0 || newIndex < 0
    || oldIndex >= actions.length || newIndex >= actions.length) return
  const [action] = actions.splice(oldIndex, 1)
  actions.splice(newIndex, 0, action)
}

// Sortable 已移动真实 DOM，先还原到 Vue 渲染时的位置，再交给 keyed v-for 统一重排。
const handleActionSortEnd = ({ item, from, oldIndex, newIndex }) => {
  if (!Number.isInteger(oldIndex) || !Number.isInteger(newIndex) || oldIndex === newIndex) return
  item.remove()
  from.insertBefore(item, from.children[oldIndex] || null)
  moveAction(oldIndex, newIndex)
}

// 两个容器都只包含行为节点，拖动索引可直接对应 actions，且不允许跨容器拖入。
const createActionSortable = (element, draggable, handle) => Sortable.create(element, {
  draggable,
  handle,
  animation: 180,
  ghostClass: 'action-sort-ghost',
  chosenClass: 'action-sort-chosen',
  dragClass: 'action-sort-drag',
  disabled: formState.actions.length <= 1,
  onEnd: handleActionSortEnd
})

// 新增、删除、重置和切换规则后，等待 Vue 更新 DOM 再同步单节点禁用状态。
watch(() => formState.actions.length, (length) => {
  flowEditorSortable?.option('disabled', length <= 1)
  previewSortable?.option('disabled', length <= 1)
}, { flush: 'post' })

const isEditing = computed(() => editingId.value > 0)

const ruleStats = computed(() => ruleList.value.reduce((stats, rule) => {
  stats.keywordCount += Array.isArray(rule?.keywords) ? rule.keywords.length : 0
  stats.actionCount += Array.isArray(rule?.actions) ? rule.actions.length : 0
  return stats
}, { keywordCount: 0, actionCount: 0 }))

// 规则关键词筛选支持状态胶囊，并保持原始规则顺序和卡片结构。
const filteredRuleList = computed(() => {
  const keyword = ruleKeywordFilter.value.trim().toLowerCase()
  return ruleList.value.filter(rule => {
    if (ruleStatusFilter.value === 'enabled' && !rule.enabled) return false
    if (ruleStatusFilter.value === 'disabled' && rule.enabled) return false
    if (!keyword) return true
    return (Array.isArray(rule.keywords) ? rule.keywords : [])
      .some(item => keywordText(item).toLowerCase().includes(keyword))
  })
})

// 以表单完整对象生成快照，覆盖关键词、节点顺序和各类专用节点草稿。
const getRuleDraftSnapshot = () => JSON.stringify(formState)
const isRuleDraftDirty = computed(() => saving.value || getRuleDraftSnapshot() !== ruleDraftSnapshot.value)
const markRuleDraftClean = () => {
  ruleDraftSnapshot.value = getRuleDraftSnapshot()
}

// 重置、切换和离开页面共用同一条未保存确认提示。
const confirmDiscardRuleDraft = () => {
  if (!isRuleDraftDirty.value) return true
  return window.confirm('当前规则草稿有未保存修改，确定放弃这些修改吗？')
}

markRuleDraftClean()

const findBehavior = (value) => behaviorOptions.value.find((item) => item.value === value)

// 监控服务只返回公开参数和密钥状态，编辑时据此判断是否仍可使用原密钥。
const savedAiMonitorConfig = (action) => ({
  ...readAiMonitorActionConfig(action.data),
  hasApiKey: Boolean(action.monitorKeyConfigured)
})

// 停用的无密钥规则可以作为草稿保存，启用或替换已有地址时校验密钥。
const monitorActionError = (action) => {
  if (!formState.enabled && !action.savedMonitor?.hasApiKey) {
    return aiMonitorPublicConfigError(action.aiMonitor)
  }
  return aiMonitorDraftError(action.aiMonitor, action.savedMonitor)
}

// 读取后端返回的键目录；旧服务未返回时由工具模块提供兼容目录。
const getKeyboardKeyOptions = (action) => normalizeKeyboardKeyOptions(findBehavior(action?.behavior)?.keyOptions)

// 懒加载键盘编辑状态，避免普通行为节点携带额外的编辑字段。
const getKeyboardEditor = (action) => {
  if (!action.keyboardEditor) {
    action.keyboardEditor = createKeyboardEditorState(action.data || '', false, getKeyboardKeyOptions(action))
  }
  return action.keyboardEditor
}

// 更新某一步的组合键，并标记为已修改以触发结构化 JSON 序列化。
const updateKeyboardStepKeys = (action, stepIndex, keys) => {
  const editor = getKeyboardEditor(action)
  if (!editor.steps[stepIndex]) return
  editor.steps[stepIndex].keys = Array.isArray(keys) ? [...keys] : []
  editor.dirty = true
  editor.error = ''
}

// 更新某一步释放后的等待时间，统一限制在非负整数范围内。
const updateKeyboardStepDelay = (action, stepIndex, value) => {
  const editor = getKeyboardEditor(action)
  if (!editor.steps[stepIndex]) return
  const delay = Number(value)
  editor.steps[stepIndex].delayMs = Number.isInteger(delay) && delay >= 0 ? Math.min(delay, 600000) : 0
  editor.dirty = true
  editor.error = ''
}

// 新增一个空键盘步骤，要求用户至少选择一个键后才能保存。
const addKeyboardStep = (action) => {
  const editor = getKeyboardEditor(action)
  if (editor.steps.length >= 100) {
    message.warning('键盘编排最多支持 100 个步骤')
    return
  }
  editor.steps.push(createKeyboardStep())
  editor.dirty = true
  editor.error = ''
}

// 删除指定步骤，始终保留一行方便用户继续编辑。
const removeKeyboardStep = (action, stepIndex) => {
  const editor = getKeyboardEditor(action)
  if (editor.steps.length <= 1) {
    message.warning('至少保留一个键盘步骤')
    return
  }
  editor.steps.splice(stepIndex, 1)
  editor.dirty = true
  editor.error = ''
}

// 调整步骤顺序，保持组合键内部顺序由统一序列化逻辑处理。
const moveKeyboardStep = (action, stepIndex, offset) => {
  const editor = getKeyboardEditor(action)
  const targetIndex = stepIndex + offset
  if (targetIndex < 0 || targetIndex >= editor.steps.length) return
  const [step] = editor.steps.splice(stepIndex, 1)
  editor.steps.splice(targetIndex, 0, step)
  editor.dirty = true
  editor.error = ''
}

// 将编辑器状态转换为预览文字，解析失败时保留原始参数提示用户修正。
const formatKeyboardActionData = (action) => {
  const editor = getKeyboardEditor(action)
  if (editor.error && !editor.steps.some((step) => step.keys.length)) return editor.error
  return formatKeyboardAutomationSteps(editor.steps, getKeyboardKeyOptions(action))
}

// 判断行为节点是否已经填写参数，键盘行为使用编辑器步骤而不是原始 data 判断。
const hasActionData = (action) => {
  // 望月动作选定后即已配置完成。
  if (MOONGAZER_BEHAVIORS.has(action?.behavior)) return true
  if (action?.behavior === MOONGAZER_ARTIFACT_BEHAVIOR) return !validateMoongazerArtifactDraft(action.moongazerArtifact)
  // 编辑中的参数只在专用草稿内，预览跟随草稿校验状态。
  if (action?.behavior === AI_MONITOR_BEHAVIOR) return !monitorActionError(action)
  if (action?.behavior === 'keyboard_operation') {
    return getKeyboardEditor(action).steps.some((step) => Array.isArray(step.keys) && step.keys.length)
  }
  if (action?.behavior === 'create_once_task_cron') {
    return isCreateOnceTaskCronDataComplete(action)
  }
  if (action?.behavior === 'run_remote_managed_script') return isRemoteManagedScriptDataComplete(action)
  if (action?.behavior === 'run_remote_bgi_task') return isRemoteBGITaskDataComplete(action)
  return Boolean(String(action?.data || '').trim())
}

const scriptQueueOptions = computed(() => scriptQueues.value.map(queue => ({ // 将队列记录转换为日志行为选择项。
  value: queue.name,
  label: `${queue.name}（${Array.isArray(queue.scripts) ? queue.scripts.length : 0} 个脚本）`
})))

const abgiTeamConnectionOptions = computed(() => abgiTeamConnections.value.map(connection => ({
  value: connection.id,
  label: `${connection.displayName || connection.id}${connection.enabled === false ? '（已停用）' : ''}`
})))

const remoteManagedScriptOptions = computed(() => remoteManagedScripts.value.map(nickname => ({ value: nickname, label: nickname })))

const remoteManagedConnectionNameMap = computed(() => new Map(abgiTeamConnections.value.map(connection => [
  connection.id,
  connection.displayName || connection.id
])))

const macroOptions = computed(() => macros.value.map((item) => ({
  value: item.id,
  label: `${item.name} (${item.eventCount || 0} 事件)`
})))

const macroNameMap = computed(() => {
  const map = new Map()
  macros.value.forEach((item) => {
    map.set(item.id, item.name)
    map.set(item.name, item.name)
  })
  return map
})

const rdpProfileOptions = computed(() => rdpProfiles.value.map((item) => {
  const domain = String(item.domain || '').trim()
  const username = String(item.username || '').trim()
  const account = domain && domain !== '.' ? `${domain}\\${username}` : username
  return {
    value: item.id,
    label: `${item.name} (${account})`
  }
}))

const rdpProfileNameMap = computed(() => {
  const map = new Map()
  rdpProfiles.value.forEach((item) => {
    const option = rdpProfileOptions.value.find((candidate) => candidate.value === item.id)
    const label = option?.label || item.name
    map.set(item.id, label)
    map.set(item.name, label)
    map.set(item.username, label)
  })
  return map
})

const sessionActionOptions = computed(() => sessionActionCatalog.value
  .map((item) => {
    const id = String(item?.id || '').trim()
    if (!id) return null
    const name = String(item?.name || id).trim()
    const description = String(item?.description || '').trim()
    return { value: id, label: description ? `${name}（${description}）` : name }
  })
  .filter(Boolean))

const sessionActionNameMap = computed(() => {
  const map = new Map()
  sessionActionOptions.value.forEach((item) => map.set(item.value, item.label))
  return map
})

const taskCronOptions = computed(() => taskCrons.value
  .map((item) => {
    const id = Number(item.id ?? item.ID ?? 0)
    const name = String(item.name || item.Name || '').trim()
    const mark = String(item.mark ?? item.Mark ?? '').trim()
    const status = Number(item.status ?? item.Status ?? 0)
    if (!id || !name) return null
    return {
      value: String(id),
       label: `#${id} ${getTaskDisplayName(name)}｜${mark || '无备注'}（${status === 1 ? '已启用' : '已暂停'}）`, // 只更新下拉显示，不改旧规则依赖的 name。
      id,
      name,
      mark,
      status
    }
  })
  .filter(Boolean))

const taskCronTypeOptions = computed(() => taskCronTypes.value
  .filter(item => item.name !== AI_MONITOR_TASK) // 带密钥的巡检使用 AI 监控行为单独配置。
  .map((item) => ({
    value: item.name,
    label: getTaskDisplayName(item.name),
    paramRequired: item.param_required,
    paramPlaceholder: item.param_placeholder,
    paramExample: item.param_example,
    paramTip: item.param_tip
  }))
  .filter((item) => item.value))

const taskCronIdMap = computed(() => {
  const map = new Map()
  taskCronOptions.value.forEach((item) => {
    map.set(item.value, item.label)
  })
  return map
})

const obsSceneOptions = computed(() => (obsInventory.value.scenes || []).map((scene) => ({
  value: scene.name,
  label: scene.current ? `${scene.name}（当前）` : scene.name
})))

const obsInputOptions = computed(() => (obsInventory.value.inputs || []).map((input) => ({
  value: input.name,
  label: input.name
})))

const obsSourceOptions = computed(() => {
  const names = new Set()
  ;(obsInventory.value.scenes || []).forEach((scene) => {
    ;(scene.items || []).forEach((item) => names.add(item.sourceName))
  })
  return [...names].sort().map((name) => ({ value: name, label: name }))
})

const taskCronLegacyTargetMap = computed(() => {
  const grouped = new Map()
  taskCronOptions.value.forEach((item) => {
    const key = `${item.name}|${item.mark}`
    grouped.set(key, [...(grouped.get(key) || []), item])
  })
  const map = new Map()
  grouped.forEach((items, key) => {
    if (items.length === 1) {
      map.set(key, items[0].value)
    }
  })
  return map
})

const filterBehaviorOption = (input, option) => {
  const behavior = behaviorOptions.value.find((item) => item.value === option.value)
  if (!behavior) return false
  const searchStr = input.toLowerCase()
  return (
    behavior.label.toLowerCase().includes(searchStr) ||
    (behavior.description && behavior.description.toLowerCase().includes(searchStr)) ||
    behavior.value.toLowerCase().includes(searchStr)
  )
}

const filterMacroOption = (input, option) => {
  const q = String(input || '').toLowerCase()
  return String(option?.value || '').toLowerCase().includes(q) ||
    String(option?.label || '').toLowerCase().includes(q)
}

const filterTaskCronOption = (input, option) => {
  const q = String(input || '').toLowerCase()
  return String(option?.value || '').toLowerCase().includes(q) ||
    String(option?.label || '').toLowerCase().includes(q)
}

const normalizeRule = (rule) => ({
  ...rule,
  keywords: Array.isArray(rule?.keywords)
    ? rule.keywords.map((item) => ({
      id: item?.id,
      keyword: keywordText(item).trim(),
      matchMode: keywordMatchMode(item)
    })).filter((item) => item.keyword)
    : [],
  actions: Array.isArray(rule.actions)
    ? [...rule.actions].sort((a, b) => (Number(a.sort) || 0) - (Number(b.sort) || 0))
    : []
})

const loadBehaviorOptions = async () => {
  behaviorLoading.value = true
  try {
    const res = await apiMethods.getLogAutomationBehaviors()
    // 兼容尚未返回新行为的非空目录，保留服务端已有描述。
    const options = Array.isArray(res) ? [...res] : []
    if (options.length && !options.some(item => item.value === MOONGAZER_ARTIFACT_BEHAVIOR)) {
      options.push({ value: MOONGAZER_ARTIFACT_BEHAVIOR, label: MOONGAZER_ARTIFACT_TASK, description: '检测今日同时满足所选副词条条件的胚子。' })
    }
    behaviorOptions.value = options
  } catch (error) {
    message.error('读取行为选项失败')
  } finally {
    behaviorLoading.value = false
  }
}

const loadOBSInventory = async () => {
  // OBS 离线时保留动作原始字符串；选择器清空但不会覆盖已经保存的规则参数。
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

const loadRules = async () => {
  loading.value = true
  try {
    const res = await apiMethods.getLogAutomationRules()
    if (!Array.isArray(res)) {
      throw new Error('规则列表响应格式无效')
    }
    ruleList.value = res.map(normalizeRule)
    rulesLoaded.value = true
    return true
  } catch (error) {
    rulesLoaded.value = false
    message.error('读取规则列表失败')
    return false
  } finally {
    loading.value = false
  }
}

const loadMacros = async () => {
  try {
    const res = await apiMethods.getMacros()
    macros.value = Array.isArray(res?.data) ? res.data : []
  } catch (error) {
    macros.value = []
  }
}

const loadRDPProfiles = async () => {
  try {
    const res = await apiMethods.oneRemoteGetProfiles()
    rdpProfiles.value = Array.isArray(res?.data) ? res.data : []
  } catch (error) {
    rdpProfiles.value = []
  }
}

const unwrapSessionActionResponse = (response) => {
  const value = response?.data ?? response ?? {}
  return value?.data && typeof value.data === 'object' && !Array.isArray(value.data)
    ? value.data
    : value
}

const loadSessionActionResources = async (force = false) => {
  if (sessionActionLoading.value || (sessionActionLoaded.value && !force)) return
  sessionActionLoading.value = true
  try {
    const statusResponse = await apiMethods.sessionActionsStatus()
    const status = unwrapSessionActionResponse(statusResponse)
    sessionActionStatus.enabled = Boolean(status?.enabled)
    const reasonLabels = {
      SESSION_ACTIONS_DISABLED: '会话程序开关未启用',
      RDP_FEATURE_DISABLED: '内置 RDP 未启用',
      EMBEDDED_MODE_REQUIRED: '1Remote 当前不是内置模式',
      STRONG_CREDENTIALS_REQUIRED: '管理员密码配置不符合要求',
      TASK_SCHEDULER_UNAVAILABLE: 'Windows 任务计划程序当前不可用'
    }
    sessionActionStatus.reason = (Array.isArray(status?.reasons) ? status.reasons : [])
      .map((item) => reasonLabels[item] || item)
      .join('；') || status?.reason || status?.blockReason || ''
    if (sessionActionStatus.enabled) {
      const [profilesResponse, catalogResponse] = await Promise.all([
        apiMethods.oneRemoteGetProfiles(),
        apiMethods.sessionActionsCatalog()
      ])
      const profiles = profilesResponse?.data ?? profilesResponse ?? []
      const catalog = catalogResponse?.data ?? catalogResponse ?? []
      rdpProfiles.value = Array.isArray(profiles?.data) ? profiles.data : (Array.isArray(profiles) ? profiles : [])
      sessionActionCatalog.value = Array.isArray(catalog?.data) ? catalog.data : (Array.isArray(catalog) ? catalog : [])
    } else {
      sessionActionCatalog.value = []
    }
    sessionActionLoaded.value = true
  } catch (error) {
    sessionActionStatus.enabled = false
    sessionActionStatus.reason = error?.error || error?.message || '会话程序状态读取失败'
    sessionActionCatalog.value = []
  } finally {
    sessionActionLoading.value = false
  }
}

const filterSessionActionOption = (input, option) => {
  const q = String(input || '').toLowerCase()
  return String(option?.value || '').toLowerCase().includes(q) ||
    String(option?.label || '').toLowerCase().includes(q)
}

const filterRDPProfileOption = (input, option) => {
  const q = String(input || '').toLowerCase()
  return String(option?.value || '').toLowerCase().includes(q) ||
    String(option?.label || '').toLowerCase().includes(q)
}

const loadTaskCrons = async (force = false) => {
  if (taskCronLoading.value || (!force && taskCrons.value.length)) {
    return
  }
  taskCronLoading.value = true
  try {
    const res = await apiMethods.getTaskCronList()
    taskCrons.value = Array.isArray(res) ? res : []
  } catch (error) {
    taskCrons.value = []
    message.error('读取定时任务列表失败')
  } finally {
    taskCronLoading.value = false
  }
}

const normalizeTaskCronType = (item) => {
  if (typeof item === 'string') {
    return {
      name: item,
      param_required: false,
      param_placeholder: '通常留空',
      param_example: '',
      param_tip: '这个任务暂时没有额外参数说明。'
    }
  }
  return {
    name: String(item?.name || '').trim(),
    param_required: Boolean(item?.param_required),
    param_placeholder: item?.param_placeholder || '通常留空',
    param_example: item?.param_example || '',
    param_tip: item?.param_tip || '这个任务暂时没有额外参数说明。'
  }
}

const loadTaskCronTypes = async (force = false) => {
  if (taskCronTypeLoading.value || (!force && taskCronTypes.value.length)) return
  taskCronTypeLoading.value = true
  try {
    const res = await apiMethods.getAvailableTaskCronNames()
    taskCronTypes.value = (Array.isArray(res) ? res : []).map(normalizeTaskCronType).filter(item => item.name)
  } catch (error) {
    taskCronTypes.value = []
    message.error('读取可创建的定时任务类型失败')
  } finally {
    taskCronTypeLoading.value = false
  }
}

const loadScriptQueues = async (force = false) => { // 读取日志编排可用的持久化脚本队列。
  if (scriptQueueLoading.value || (!force && scriptQueues.value.length)) return // 避免重复加载队列列表。
  scriptQueueLoading.value = true // 显示队列选择器加载状态。
  try { // 请求凯瑟琳工坊队列接口。
    const res = await apiMethods.getScriptManagementQueues()
    const list = Array.isArray(res) ? res : Array.isArray(res?.data) ? res.data : [] // 兼容不同响应包装。
    scriptQueues.value = list.filter(queue => String(queue?.name || '').trim()) // 过滤无名称队列。
  } catch (error) { // 队列读取失败时保留手工输入兼容能力。
    scriptQueues.value = []
    message.warning(error?.error || error?.message || '读取工坊队列失败') // 默认失败提示与队列来源页面名称保持一致。
  } finally { // 释放加载状态。
    scriptQueueLoading.value = false
  }
}

const ensureScriptQueues = () => { // 队列行为首次获得焦点时刷新队列选项。
  loadScriptQueues()
}

// 解析团酱接口响应中常见的数据包装，兼容页面已有 API 返回结构。
const unwrapAbgiTeamPayload = response => response?.data ?? response?.msg ?? response

// 首屏静默预加载节点名称，编辑时读取失败再提示用户。
const loadAbgiTeamConnections = async (silent = false) => {
  if (abgiTeamConnectionsLoading.value) return
  abgiTeamConnectionsLoading.value = true
  try {
    const response = await apiMethods.getAbgiTeamConnections()
    const payload = unwrapAbgiTeamPayload(response)
    abgiTeamConnections.value = (Array.isArray(payload) ? payload : payload?.connections || [])
      .filter(connection => connection?.id)
      .map(connection => ({ ...connection, id: String(connection.id) }))
  } catch (error) {
    abgiTeamConnections.value = []
    if (!silent) message.warning('读取团酱节点失败，可继续手动填写脚本昵称或任务名称')
  } finally {
    abgiTeamConnectionsLoading.value = false
  }
}

// 加载指定节点的工坊脚本昵称，失败时仅提示并保持脚本昵称可手动输入。
const loadRemoteManagedScripts = async connectionId => {
  const id = String(connectionId || '').trim()
  if (!id) return
  const requestId = ++remoteManagedScriptsRequestId
  remoteManagedScriptsLoading.value = true
  remoteManagedScriptHint.value = ''
  try {
    const response = await apiMethods.getAbgiTeamManagedScripts(id)
    if (requestId !== remoteManagedScriptsRequestId) return
    const payload = unwrapAbgiTeamPayload(response)
    remoteManagedScripts.value = (Array.isArray(payload) ? payload : [])
      .map(script => String(script?.nickname || '').trim())
      .filter(Boolean)
    if (!remoteManagedScripts.value.length) remoteManagedScriptHint.value = '该节点暂无可用脚本，可手动输入昵称'
  } catch (error) {
    if (requestId !== remoteManagedScriptsRequestId) return
    remoteManagedScripts.value = []
    remoteManagedScriptHint.value = '节点离线或脚本列表读取失败，可手动输入昵称'
  } finally {
    if (requestId === remoteManagedScriptsRequestId) remoteManagedScriptsLoading.value = false
  }
}

// 编辑已有规则时复用已登记节点和对应脚本候选。
const ensureRemoteManagedScriptResources = action => {
  loadAbgiTeamConnections()
  const connectionId = getRemoteManagedScriptField(action, 'connectionId')
  if (connectionId) loadRemoteManagedScripts(connectionId)
}

// 目录与多选标签共用名称规范，保留首次出现的顺序。
const normalizeRemoteBGITaskNames = values => [...new Set(
  (Array.isArray(values) ? values : []).map(value => String(value ?? '').trim()).filter(Boolean)
)]

// 渲染时只读取当前节点的缓存，未选择节点时不创建目录。
const getRemoteBGICatalogState = connectionId => {
  const id = String(connectionId || '').trim()
  return Object.hasOwn(remoteBGICatalogMap.value, id) ? remoteBGICatalogMap.value[id] : undefined
}

const getRemoteBGITaskCatalog = action => getRemoteBGICatalogState(getRemoteBGITaskField(action, 'connectionId'))
const getRemoteBGIOneLongOptions = action => (getRemoteBGITaskCatalog(action)?.oneLongs || [])
  .map(name => ({ value: name, label: name }))
const getRemoteBGIScriptGroupOptions = action => (getRemoteBGITaskCatalog(action)?.scriptGroups || [])
  .map(name => ({ value: name, label: name }))
const getRemoteBGICatalogLoading = action => Boolean(getRemoteBGITaskCatalog(action)?.loading)

// 同一节点可能只有一种任务，另一类目录为空时不打扰已有候选的编辑器。
const getRemoteBGICatalogHint = action => {
  const { connectionId, taskType } = getRemoteBGITaskObject(action)
  const state = getRemoteBGICatalogState(connectionId)
  // 一条龙自动补全与配置组选择器共用节点加载提示。
  if (state?.loading) return '正在读取该节点任务目录...'
  if (!state?.hint) return ''
  const names = taskType === 'script_groups' ? state.scriptGroups : state.oneLongs
  return names.length ? '' : state.hint
}

// 每个节点只接收自己的最新响应，聚焦刷新时保留已填写的目标。
const loadRemoteBGICatalog = async connectionId => {
  const id = String(connectionId || '').trim()
  if (!id) return
  if (!getRemoteBGICatalogState(id)) {
    remoteBGICatalogMap.value = {
      ...remoteBGICatalogMap.value,
      [id]: { oneLongs: [], scriptGroups: [], loading: false, hint: '', requestId: 0 }
    }
  }
  const state = getRemoteBGICatalogState(id)
  const requestId = ++state.requestId
  state.loading = true
  state.hint = ''
  try {
    const response = await apiMethods.getAbgiTeamCatalog(id)
    if (requestId !== state.requestId) return
    const payload = unwrapAbgiTeamPayload(response)
    state.oneLongs = normalizeRemoteBGITaskNames(payload?.oneLongs)
    state.scriptGroups = normalizeRemoteBGITaskNames(payload?.scriptGroups)
    if (!state.oneLongs.length || !state.scriptGroups.length) {
      state.hint = '该节点暂无此类任务，可手动输入名称'
    }
  } catch (error) {
    if (requestId !== state.requestId) return
    state.oneLongs = []
    state.scriptGroups = []
    state.hint = '节点离线或任务目录读取失败，可手动输入名称'
  } finally {
    if (requestId === state.requestId) state.loading = false
  }
}

const filterRemoteConnectionOption = (input, option) => {
  const query = String(input || '').toLowerCase()
  return String(option?.value || '').toLowerCase().includes(query) || String(option?.label || '').toLowerCase().includes(query)
}

const filterRemoteScriptOption = (input, option) => {
  const query = String(input || '').toLowerCase()
  return String(option?.value || '').toLowerCase().includes(query) || String(option?.label || '').toLowerCase().includes(query)
}

const downloadBlob = (blob, fileName) => {
  const url = window.URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = fileName
  document.body.appendChild(link)
  link.click()
  link.remove()
  window.setTimeout(() => window.URL.revokeObjectURL(url), 1000)
}

const ensureRulesCanExport = () => {
  if (!rulesLoaded.value) {
    message.warning('规则列表尚未读取成功，暂时无法导出')
    return false
  }
  if (ruleList.value.length) return true
  message.warning('当前没有可导出的日志编排规则')
  return false
}

const reportExportResult = (exports, ruleCount) => {
  const warnings = exports.flatMap((item) => item.warnings)
  const warningCount = exports.reduce((total, item) => total + item.warningCount, 0)
  const warningsTruncated = exports.some((item) => item.warningsTruncated)
  if (exports.length > 1) {
    warnings.unshift(`配置较大，已拆分为 ${exports.length} 个文件`)
  }
  if (warnings.length) {
    const listedWarningCount = exports.reduce((total, item) => total + item.warnings.length, 0)
    const extraWarningText = warningsTruncated && warningCount > listedWarningCount
      ? `（另有 ${warningCount - listedWarningCount} 条提示）`
      : ''
    message.warning(`已导出 ${ruleCount} 条规则${exports.length > 1 ? `（${exports.length} 个文件）` : ''}，${warnings[0]}${extraWarningText}`)
  } else {
    message.success(`已导出 ${ruleCount} 条日志编排规则`)
  }
}

const exportRulesJson = () => {
  if (!ensureRulesCanExport()) return
  try {
    const exports = splitLogAutomationExports(ruleList.value, behaviorOptions.value)
    const fileStamp = createLogAutomationFileStamp()
    exports.forEach((exported, index) => {
      const jsonText = JSON.stringify(exported, null, 2)
      const blob = new Blob([jsonText], { type: 'application/json;charset=utf-8' })
      const partText = exports.length > 1 ? `-part-${index + 1}-of-${exports.length}` : ''
      downloadBlob(blob, `abgi-log-keyword-automation-${fileStamp}${partText}.json`)
    })
    reportExportResult(exports, ruleList.value.length)
  } catch (error) {
    message.error(error?.message || '导出配置失败')
  }
}

const exportSingleRuleJson = (rule) => {
  if (!rulesLoaded.value || importing.value || parsingImport.value || importPreviewVisible.value) return
  if (!rule) {
    message.warning('未找到要导出的规则')
    return
  }
  try {
    const exported = createLogAutomationRuleExport(rule, behaviorOptions.value)
    const ruleId = Number(rule.id) || 'single'
    const fileName = `abgi-log-keyword-rule-${ruleId}-${createLogAutomationFileStamp()}.json`
    downloadBlob(
      new Blob([JSON.stringify(exported, null, 2)], { type: 'application/json;charset=utf-8' }),
      fileName
    )
    reportExportResult([exported], 1)
  } catch (error) {
    message.error(error?.message || '导出规则失败')
  }
}

const countEnvironmentReferences = (rules) => (Array.isArray(rules) ? rules : [])
  .reduce((total, rule) => total + (Array.isArray(rule?.actions) ? rule.actions : [])
    .filter((action) => environmentReferenceBehaviors.has(action.behavior)).length, 0)

const getBehaviorLabel = (value) => findBehavior(value)?.label || value

const summarizeDangerousActions = (rules) => {
  // 一次性检测和独立检测共用一条风险提示。
  let hasArtifact = false
  const values = []
  let count = 0
  ;(Array.isArray(rules) ? rules : []).forEach((rule) => {
    ;(Array.isArray(rule?.actions) ? rule.actions : []).forEach((action) => {
      if (!dangerousBehaviors.has(action.behavior)) return
      if (action.behavior === MOONGAZER_ARTIFACT_BEHAVIOR || isOnceArtifact(action)) hasArtifact = true
      count += 1
      if (!values.includes(action.behavior)) values.push(action.behavior)
    })
  })
  const categories = []
  if (hasArtifact) categories.push('望月今日胚子检测（导出时会重置指定 UID）')
  const has = (items) => values.some((value) => items.has(value))
  if (has(MOONGAZER_BEHAVIORS)) categories.push('望月客户端启停（使用本机保存的项目目录）') // 导入的启停操作会在接收规则的机器上生效。
  if (has(new Set(['run_bat', 'run_vbs', 'run_managed_script']))) categories.push('脚本执行') // 将管理脚本归入现有脚本执行分类。
  if (has(new Set(['run_remote_managed_script']))) categories.push('远程凯瑟琳工坊脚本执行') // 远程脚本在导入规则中明确标注执行目标类型。
  if (values.includes('run_remote_bgi_task')) categories.push('远程团酱一条龙/配置组执行') // 提醒导入者复核远程任务目标。
  if (has(new Set(['close_bgi_and_game', 'restart_bgi', 'restart_multi_user']))) categories.push('重启或关闭程序')
  if (has(new Set(['start_multi_user', 'logoff_multi_user', 'start_rdp_profile', 'logoff_rdp_profile']))) categories.push('启动或注销多用户及 RDP 会话')
  if (has(new Set(['run_session_action']))) categories.push('启动会话程序')
  if (has(new Set(['play_macro', 'mouse_operation', 'keyboard_operation']))) categories.push('桌面宏或键鼠操作')
  if (values.includes(AI_MONITOR_BEHAVIOR)) categories.push('AI 画面识别与键鼠补救') // 导入前展示监控节点的实际作用。
  if (has(new Set([
    'start_replay_buffer', 'close_replay_buffer', 'Save_replay_buffer', 'obs_start_recording', 'stop_start_recording',
    'obs_pause_recording', 'obs_resume_recording', 'obs_split_recording', 'obs_create_chapter',
    'obs_start_stream', 'obs_stop_stream', 'obs_set_program_scene', 'obs_set_scene_item_enabled',
    'obs_set_input_mute', 'obs_set_input_volume', 'obs_save_source_screenshot'
  ]))) {
    categories.push('OBS 控制')
  }
  if (has(new Set(['start_group', 'start_oneLong', 'control_task_cron']))) categories.push('配置组或定时任务控制')
  if (has(new Set([
    'start_red_blood_detection',
    'stop_red_blood_detection',
    'start_revive_detection',
    'stop_revive_detection',
    'start_q_detection',
    'stop_q_detection'
  ]))) categories.push('检测开关')
  if (has(new Set(['AI-ask']))) categories.push('向 AI 或通知渠道发送日志内容')
  if (has(new Set(['send_qq_group_at_notice']))) categories.push('向指定 QQ 外发日志内容')
  return {
    count,
    text: categories.length ? categories.join('、') : values.map(getBehaviorLabel).join('、')
  }
}

const handleImportRulesFile = async (file, options = {}) => {
  const requestId = ++importRequestId
  parsingImport.value = true
  try {
    if (!rulesLoaded.value) {
      throw new Error('规则列表尚未读取成功，暂时无法导入')
    }
    if (!/\.json$/i.test(file?.name || '')) {
      throw new Error('请选择 JSON 格式的日志编排文件')
    }
    if (Number(file?.size || 0) > LOG_AUTOMATION_IMPORT_MAX_BYTES) {
      throw new Error('导入文件不能超过 10 MB')
    }
    if (!behaviorOptions.value.length) {
      await loadBehaviorOptions()
    }
    if (!behaviorOptions.value.length) {
      throw new Error('行为选项尚未加载，暂时无法校验导入文件')
    }

    const actionWarnings = {
      count: 0,
      items: []
    }
    const parseOptions = {
      allowOversizedExport: true,
      strictActionData: false,
      onWarning: (warning) => {
        actionWarnings.count += 1
        if (actionWarnings.items.length < 6) actionWarnings.items.push(warning)
      }
    }
    const rules = options.singleOnly
      ? parseLogAutomationRuleImport(await file.text(), behaviorOptions.value, parseOptions)
      : parseLogAutomationImport(await file.text(), behaviorOptions.value, parseOptions)
    if (requestId !== importRequestId) return false
    const plan = planLogAutomationImport(rules, ruleList.value)
    const dangerous = summarizeDangerousActions(plan.createRules)
    importPreview.value = {
      fileName: file.name,
      importMode: options.singleOnly ? 'single' : 'batch',
      sourceRules: rules,
      totalRules: rules.length,
      keywordCount: rules.reduce((total, rule) => total + rule.keywords.length, 0),
      actionCount: rules.reduce((total, rule) => total + rule.actions.length, 0),
      newKeywordCount: plan.createRules.reduce((total, rule) => total + rule.keywords.length, 0),
      newActionCount: plan.createRules.reduce((total, rule) => total + rule.actions.length, 0),
      referenceCount: countEnvironmentReferences(plan.createRules),
      validationWarningCount: actionWarnings.count,
      validationWarningText: actionWarnings.items.join('；') +
        (actionWarnings.count > actionWarnings.items.length
          ? ` 等 ${actionWarnings.count} 条提示；这些参数会原样写入，默认以停用状态导入。`
          : '这些参数会原样写入，默认以停用状态导入。'),
      dangerousCount: dangerous.count,
      dangerousBehaviorText: dangerous.text,
      ...plan
    }
    keepImportedEnabled.value = false
    importPreviewVisible.value = true
  } catch (error) {
    if (requestId === importRequestId) {
      message.error(error?.message || '读取日志编排文件失败')
    }
  } finally {
    if (requestId === importRequestId) {
      parsingImport.value = false
    }
  }
  return false
}

const handleImportSingleRuleFile = (file) => handleImportRulesFile(file, { singleOnly: true })

const clearImportPreview = () => {
  importPreviewVisible.value = false
  importPreview.value = null
  keepImportedEnabled.value = false
  importProgress.value = { done: 0, total: 0 }
}

const cancelImportPreview = () => {
  if (importing.value) return
  clearImportPreview()
}

const isFatalImportError = (error) => {
  if (typeof error === 'string') {
    return /等待重启|认证已过期|无法连接|请求超时/.test(error)
  }
  const status = error?.response?.status ?? error?.status ?? error?.code
  const numericStatus = Number(status)
  const requestCannotContinue = [401, 403, 408, 429, 888].includes(numericStatus) ||
    (numericStatus >= 500 && numericStatus <= 599)
  return requestCannotContinue ||
    ['NETWORK_ERROR', 'NETWORK_TIMEOUT', 'ECONNABORTED', 'ETIMEDOUT', 'ERR_NETWORK', 'ERR_BAD_RESPONSE'].includes(status) ||
    ['NETWORK_ERROR', 'NETWORK_TIMEOUT'].includes(error?.error_code)
}

const getImportErrorMessage = (error, fallback) => {
  if (typeof error === 'string') return error
  return error?.error || error?.message || error?.error_message || error?.error_code || fallback
}

const getImportConflictSignature = (plan) => JSON.stringify(
  (plan?.skippedRules || []).map((skipped) => ({
    index: skipped.index,
    conflicts: [...skipped.conflicts].map(keywordDisplay).sort(),
    existingRules: [...skipped.existingRules]
      .map((existing) => ({
        owner: existing.id ? `id:${existing.id}` : `index:${existing.index}`,
        conflictingKeywords: [...existing.conflictingKeywords].map(keywordDisplay).sort()
      }))
      .sort((left, right) => left.owner.localeCompare(right.owner))
  }))
)

const confirmImportRules = async () => {
  let preview = importPreview.value
  if (!preview?.createRules?.length || !rulesLoaded.value || importing.value) return

  importing.value = true
  let shouldClose = false
  try {
    if (!(await loadRules())) return

    const refreshedPlan = planLogAutomationImport(preview.sourceRules, ruleList.value)
    const refreshedDangerous = summarizeDangerousActions(refreshedPlan.createRules)
    const conflictsChanged = getImportConflictSignature(preview) !== getImportConflictSignature(refreshedPlan)
    preview = {
      ...preview,
      ...refreshedPlan,
      newKeywordCount: refreshedPlan.createRules.reduce((total, rule) => total + rule.keywords.length, 0),
      newActionCount: refreshedPlan.createRules.reduce((total, rule) => total + rule.actions.length, 0),
      referenceCount: countEnvironmentReferences(refreshedPlan.createRules),
      dangerousCount: refreshedDangerous.count,
      dangerousBehaviorText: refreshedDangerous.text
    }
    importPreview.value = preview
    if (conflictsChanged) {
      keepImportedEnabled.value = false
      importProgress.value = { done: 0, total: 0 }
      message.warning('现有规则已发生变化，冲突预览已刷新，请确认后再次导入')
      return
    }

    const keepEnabled = keepImportedEnabled.value
    const enableCount = keepEnabled ? preview.createRules.filter((rule) => rule.enabled).length : 0
    importProgress.value = { done: 0, total: preview.createRules.length + enableCount }
    let importedCount = 0
    const failures = []
    const createdRules = []
    let refreshFailed = false
    let unprocessedCount = 0
    let rollbackFailures = 0
    let rollbackSkipped = false

    for (let index = 0; index < preview.createRules.length; index += 1) {
      const rule = preview.createRules[index]
      let fatalFailure = false
      try {
        const response = await apiMethods.createLogAutomationRule({
          id: 0,
          keywords: rule.keywords,
          enabled: false,
          actions: rule.actions
        })
        createdRules.push({
          id: Number(response?.id ?? response?.data?.id ?? 0),
          rule
        })
        importedCount += 1
      } catch (error) {
        failures.push({
          keywords: rule.keywords,
          reason: getImportErrorMessage(error, '创建规则失败')
        })
        if (isFatalImportError(error)) {
          unprocessedCount = preview.createRules.length - index - 1
          fatalFailure = true
        }
      }
      importProgress.value.done += 1
      if (fatalFailure) break
    }

    if (!failures.length && keepEnabled) {
      const enabledRules = createdRules.filter(({ rule }) => rule.enabled)
      const enabledIds = []
      for (let index = 0; index < enabledRules.length; index += 1) {
        const { id, rule } = enabledRules[index]
        let fatalFailure = false
        try {
          if (!id) {
            throw new Error('创建成功但后端未返回规则 ID，无法恢复启用状态')
          }
          await apiMethods.updateLogAutomationRule({
            id,
            keywords: rule.keywords,
            enabled: true,
            actions: rule.actions
          })
          enabledIds.push(id)
        } catch (error) {
          failures.push({
            keywords: rule.keywords,
            reason: getImportErrorMessage(error, '恢复启用状态失败')
          })
          if (isFatalImportError(error)) {
            unprocessedCount = enabledRules.length - index - 1
            rollbackSkipped = true
            fatalFailure = true
          }
        }
        importProgress.value.done += 1
        if (fatalFailure) break
      }
      if (failures.length && enabledIds.length && !rollbackSkipped) {
        for (const id of enabledIds) {
          try {
            const created = createdRules.find((item) => item.id === id)
            await apiMethods.updateLogAutomationRule({
              id,
              keywords: created.rule.keywords,
              enabled: false,
              actions: created.rule.actions
            })
          } catch (error) {
            rollbackFailures += 1
          }
        }
      }
    }

    if (importedCount) {
      refreshFailed = !(await loadRules())
    }
    if (refreshFailed) {
      const rollbackText = rollbackSkipped
        ? '服务错误导致部分启用状态未能自动回滚，请立即检查；'
        : rollbackFailures
          ? `另有 ${rollbackFailures} 条启用状态回滚失败，请立即检查；`
          : ''
      message.warning(`已新增 ${importedCount} 条规则，但列表刷新失败，${rollbackText}请手动刷新页面确认结果`)
      shouldClose = true
    } else if (!failures.length) {
      const skippedText = preview.skippedRules.length
        ? `，跳过 ${preview.skippedRules.length} 条重复规则`
        : ''
      const enabledText = keepEnabled && enableCount ? `，恢复启用 ${enableCount} 条` : ''
      message.success(`导入完成：新增 ${importedCount} 条规则${enabledText}${skippedText}`)
      shouldClose = true
    } else if (importedCount) {
      const skippedText = preview.skippedRules.length
        ? `，跳过 ${preview.skippedRules.length} 条`
        : ''
      const failureText = failures.slice(0, 2)
        .map((failure) => `${(failure.keywords || []).slice(0, 2).map(keywordDisplay).join('、') || '未知规则'}: ${failure.reason}`)
        .join('；')
      const pendingText = unprocessedCount ? `，未处理 ${unprocessedCount} 条` : ''
      const rollbackText = rollbackSkipped
        ? '，服务错误导致部分启用状态未能自动回滚，请立即检查'
        : rollbackFailures
          ? `，另有 ${rollbackFailures} 条启用状态回滚失败，请立即检查`
          : ''
      message.warning(`导入部分完成：新增 ${importedCount} 条${skippedText}，失败 ${failures.length} 条${pendingText}${rollbackText}（${failureText}）`)
      shouldClose = true
    } else {
      const pendingText = unprocessedCount ? `，还有 ${unprocessedCount} 条未处理` : ''
      message.error(`导入失败：${(failures[0]?.keywords || []).map(keywordDisplay).join('、') || '未知规则'}：${failures[0]?.reason || '创建规则失败'}${pendingText}`)
    }
  } finally {
    importing.value = false
    if (shouldClose) {
      clearImportPreview()
    }
  }
}

const addAction = () => {
  formState.actions.push(createEmptyAction())
}

const setMaaEditorRef = (localId, instance) => {
  if (instance) maaEditorRefs.set(localId, instance)
  else maaEditorRefs.delete(localId)
}

const removeAction = (index) => {
  if (formState.actions.length === 1) {
    message.warning('至少保留一个行为节点')
    return
  }
  formState.actions.splice(index, 1)
}

const handleBehaviorChange = (action) => {
  action.data = ''
  // 每次重新选择行为都从独立的空草稿开始。
  delete action.onceMoongazerArtifact
  delete action.moongazerArtifact
  if (action.behavior === MOONGAZER_ARTIFACT_BEHAVIOR) {
    action.moongazerArtifact = createMoongazerArtifactDraft()
    syncArtifactAction(action)
  }
  // 切换类型时丢弃旧节点凭据和未保存的 Key，重新选择监控视为新节点。
  delete action.id
  delete action.savedMonitor
  if (action.behavior === AI_MONITOR_BEHAVIOR) action.aiMonitor = aiMonitorDraft()
  else delete action.aiMonitor
  // 切换到键盘行为时立即创建一个可编辑步骤，保存时输出版本化 JSON。
  if (action.behavior === 'keyboard_operation') {
    action.keyboardEditor = createKeyboardEditorState('', true, getKeyboardKeyOptions(action))
  } else {
    delete action.keyboardEditor
  }
  if (action.behavior === 'control_task_cron') {
    loadTaskCrons(true)
  }
  if (action.behavior === 'create_once_task_cron') {
    loadTaskCronTypes()
  }
  if (['start_rdp_profile', 'logoff_rdp_profile'].includes(action.behavior)) {
    loadRDPProfiles()
  }
  if (action.behavior === 'run_session_action') {
    loadSessionActionResources()
  }
  if (action.behavior === 'run_remote_managed_script') {
    action.data = JSON.stringify({ connectionId: '', scriptName: '' })
    ensureRemoteManagedScriptResources(action)
  }
  // 新建远程任务默认选择一条龙，选择节点后再读取对应目录。
  if (action.behavior === 'run_remote_bgi_task') {
    action.data = JSON.stringify({ connectionId: '', taskType: 'one_long', name: '' })
    loadAbgiTeamConnections()
  }
  if (String(action.behavior || '').startsWith('obs_')) {
    loadOBSInventory()
  }
}

const getSessionActionObject = (action) => {
  try {
    const parsed = JSON.parse(String(action?.data || ''))
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed : {}
  } catch (error) {
    return {}
  }
}

const getSessionActionField = (action, field) => String(getSessionActionObject(action)[field] || '').trim()

// 两类团酱行为共用安全解析，参数损坏时仍可重新选择节点和目标。
const parseRemoteActionObject = action => {
  try {
    const parsed = JSON.parse(String(action?.data || ''))
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed : {}
  } catch (error) {
    return {}
  }
}

const getRemoteManagedScriptField = (action, field) => String(parseRemoteActionObject(action)[field] || '').trim()

const updateRemoteManagedScriptJSON = (action, patch) => {
  const current = parseRemoteActionObject(action)
  action.data = JSON.stringify({
    connectionId: String(patch?.connectionId ?? current.connectionId ?? '').trim(),
    scriptName: String(patch?.scriptName ?? current.scriptName ?? '').trim()
  })
}

const handleRemoteConnectionChange = (action, connectionId) => {
  updateRemoteManagedScriptJSON(action, { connectionId: connectionId || '' })
  remoteManagedScripts.value = []
  remoteManagedScriptHint.value = ''
  if (connectionId) loadRemoteManagedScripts(connectionId)
}

const isRemoteManagedScriptDataComplete = action => Boolean(
  getRemoteManagedScriptField(action, 'connectionId') && getRemoteManagedScriptField(action, 'scriptName')
)

const getRemoteManagedScriptDataError = action => {
  const connectionId = getRemoteManagedScriptField(action, 'connectionId')
  const scriptName = getRemoteManagedScriptField(action, 'scriptName')
  if (!connectionId) return '请选择团酱节点'
  if (connectionId.includes('{{') || connectionId.includes('}}')) return '团酱节点 ID 不能包含 {{ 或 }}'
  if (!scriptName) return '请选择或填写凯瑟琳工坊脚本昵称'
  if (scriptName.includes('{{') || scriptName.includes('}}')) return '脚本昵称不能包含 {{ 或 }}'
  return ''
}

// 读取远程任务时补齐编辑器字段，未知类型保留给表单校验。
const getRemoteBGITaskObject = action => {
  const data = parseRemoteActionObject(action)
  return {
    connectionId: String(data.connectionId ?? '').trim(),
    taskType: String(data.taskType ?? 'one_long'),
    name: String(data.name ?? '').trim(),
    names: normalizeRemoteBGITaskNames(data.names)
  }
}

const getRemoteBGITaskField = (action, field) => getRemoteBGITaskObject(action)[field] ?? ''

// 仅拦截重复名称的回车，避免事件冒泡到下拉列表后反选已选配置组。
const handleRemoteBGIGroupKeyDown = (action, event) => {
  if (event.key !== 'Enter' || event.isComposing || event.keyCode === 229) return
  const name = event.target?.value?.trim()
  if (!name || !getRemoteBGITaskField(action, 'names').includes(name)) return
  event.preventDefault()
  event.stopPropagation()
  message.info('该配置组已在执行列表中')
}

// 编辑与提交共用白名单，只序列化当前类型需要的目标字段。
const serializeRemoteBGITask = ({ connectionId, taskType = 'one_long', name, names }) => {
  const id = String(connectionId ?? '').trim()
  return taskType === 'script_groups'
    ? JSON.stringify({ connectionId: id, taskType, names: normalizeRemoteBGITaskNames(names) })
    : JSON.stringify({ connectionId: id, taskType, name: String(name ?? '').trim() })
}

const updateRemoteBGITaskJSON = (action, patch) => {
  action.data = serializeRemoteBGITask({ ...parseRemoteActionObject(action), ...patch })
}

// 切换节点保留同名目标；切换任务类型则清空旧目标并复用已读取的目录。
const handleRemoteBGITaskConnectionChange = (action, connectionId) => {
  updateRemoteBGITaskJSON(action, { connectionId })
  loadRemoteBGICatalog(connectionId)
}

const handleRemoteBGITaskTypeChange = (action, taskType) => {
  updateRemoteBGITaskJSON(action, { taskType, name: '', names: [] })
  const id = getRemoteBGITaskField(action, 'connectionId')
  if (id && !getRemoteBGICatalogState(id)) loadRemoteBGICatalog(id)
}

// 逐项校验原始字段，按后端的 Unicode 控制字符范围检查节点和目标。
const getRemoteBGITaskTextError = (text, label) => {
  if (typeof text !== 'string' || !text.trim()) return `${label}不能为空`
  if (/\p{Cc}/u.test(text.trim())) return `${label}不能包含控制字符`
  if (text.includes('{{') || text.includes('}}')) return `${label}不能包含 {{ 或 }}`
  return ''
}

// 按 Unicode 字符计数，节点 ID 不受任务名称长度限制。
const getRemoteBGITaskNameError = (text, label) => {
  const error = getRemoteBGITaskTextError(text, label)
  if (error) return error
  return Array.from(text.trim()).length > 512 ? `${label}不能超过 512 个字符` : ''
}

const getRemoteBGITaskDataError = action => {
  const data = parseRemoteActionObject(action)
  const { connectionId, taskType, name, names } = data
  const connectionError = getRemoteBGITaskTextError(connectionId, '团酱节点 ID')
  if (connectionError) return connectionError
  if (taskType !== 'one_long' && taskType !== 'script_groups') return '请选择一条龙或配置组任务类型'
  // 按原始 JSON 的键校验，互斥字段即使为空也不能随任务提交。
  const allowedKeys = ['connectionId', 'taskType', taskType === 'one_long' ? 'name' : 'names']
  const extraKey = Object.keys(data).find(key => !allowedKeys.includes(key))
  if (extraKey !== undefined) return `当前任务类型不允许包含字段 ${JSON.stringify(extraKey)}`
  if (taskType === 'one_long') return getRemoteBGITaskNameError(name, '一条龙名称')
  if (!Array.isArray(names) || !names.length) return '请至少选择或填写一个配置组'
  for (const [index, group] of names.entries()) {
    const error = getRemoteBGITaskNameError(group, `第 ${index + 1} 个配置组名称`)
    if (error) return error
  }
  // 与远端执行一致，配置组数量按去重后的名称统计。
  if (normalizeRemoteBGITaskNames(names).length > 100) return '配置组不能超过 100 个'
  return ''
}

// 预览与保存使用相同的完整性判断，不要求目标必须出现在远端目录中。
const isRemoteBGITaskDataComplete = action => !getRemoteBGITaskDataError(action)

const updateSessionActionJSON = (action, patch) => {
  const current = getSessionActionObject(action)
  const next = {
    profileId: String(patch?.profileId ?? current.profileId ?? '').trim(),
    actionId: String(patch?.actionId ?? current.actionId ?? '').trim()
  }
  action.data = JSON.stringify(next)
}

const isSessionActionDataComplete = (action) => Boolean(
  getSessionActionField(action, 'profileId') && getSessionActionField(action, 'actionId')
)

const getCreateOnceTaskCronObject = (action) => {
  try {
    const parsed = JSON.parse(String(action?.data || ''))
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      throw new Error('参数不是对象')
    }
    const rawDelay = parsed.delay_seconds ?? parsed.delaySeconds
    const delaySeconds = Number(rawDelay)
    return {
      name: String(parsed.name || '').trim(),
      data: String(parsed.data || ''),
      delaySeconds: Number.isInteger(delaySeconds) && delaySeconds >= 1 ? delaySeconds : 1,
      mark: String(parsed.mark || '').trim()
    }
  } catch (error) {
    return {
      name: '',
      data: '',
      delaySeconds: 1,
      mark: ''
    }
  }
}

const getCreateOnceTaskCronField = (action, field) => getCreateOnceTaskCronObject(action)[field]

const updateCreateOnceTaskCronJSON = (action, patch) => {
  const current = getCreateOnceTaskCronObject(action)
  const next = {
    name: String(patch?.name ?? current.name).trim(),
    data: String(patch?.data ?? current.data),
    delay_seconds: Math.min(31536000, Math.max(1, Math.floor(Number(patch?.delaySeconds ?? current.delaySeconds) || 1))),
    mark: String(patch?.mark ?? current.mark).trim()
  }
  action.data = JSON.stringify(next)
}

const getCreateOnceTaskCronTypeMeta = (action) => {
  const name = getCreateOnceTaskCronField(action, 'name')
  return taskCronTypes.value.find(item => item.name === name) || null
}

const getCreateOnceTaskCronDataPlaceholder = (action) => {
  return getCreateOnceTaskCronTypeMeta(action)?.param_placeholder || '任务参数（可留空）'
}

const getCreateOnceTaskCronDataTip = (action) => {
  // 专用表单无需显示原始 JSON 示例。
  if (isOnceArtifact(action)) return '日志命中后按延迟秒数执行一次检测。'
  const meta = getCreateOnceTaskCronTypeMeta(action)
  if (!meta) return '日志命中后按延迟秒数创建并执行一次性值班任务。'
  const example = meta.param_example ? `示例：${meta.param_example}` : ''
  return [meta.param_tip, example].filter(Boolean).join('；')
}

const getCreateOnceTaskCronDataError = (action) => {
  const config = getCreateOnceTaskCronObject(action)
  if (!config.name) return '请选择要创建的定时任务类型'
  if (config.name === AI_MONITOR_TASK) return '请到凯瑟琳值班表创建 AI 监控任务并设置模型密钥' // 同时拦截手工导入的旧规则。
  if (!Number.isInteger(config.delaySeconds) || config.delaySeconds < 1 || config.delaySeconds > 31536000) {
    return '一次性任务延迟秒数必须在 1 到 31536000 之间'
  }
  // 检测条件和外层备注均禁止日志模板。
  if (config.name === MOONGAZER_ARTIFACT_TASK) {
    if (/\{\{[^{}]*\}\}/.test(config.mark)) return '望月检测备注不允许使用日志模板'
    return validateMoongazerArtifactJson(config.data, { allowMark: false })
  }
  const meta = getCreateOnceTaskCronTypeMeta(action)
  if (meta?.param_required && !config.data.trim()) {
    return `「${getTaskDisplayName(config.name)}」需要填写任务参数`
  }
  return ''
}

const isCreateOnceTaskCronDataComplete = (action) => !getCreateOnceTaskCronDataError(action)

// 只在一次性任务中解析外层任务名。
const isOnceArtifact = action => action.behavior === 'create_once_task_cron' && getCreateOnceTaskCronField(action, 'name') === MOONGAZER_ARTIFACT_TASK

// 表单变动后立即同步，提交前再次同步以确保使用最新条件。
const syncArtifactAction = action => {
  if (action.behavior === MOONGAZER_ARTIFACT_BEHAVIOR) {
    action.data = serializeMoongazerArtifactConfig(action.moongazerArtifact, { includeMark: true })
  } else if (isOnceArtifact(action)) {
    updateCreateOnceTaskCronJSON(action, { data: serializeMoongazerArtifactConfig(action.onceMoongazerArtifact) })
  }
}

// 切入时仅复用合法参数，切出时清除检测专属数据，保留延迟和外层备注。
const handleCreateOnceTaskCronTypeChange = (action, name = '') => {
  const current = getCreateOnceTaskCronObject(action)
  if (name === MOONGAZER_ARTIFACT_TASK) {
    const { draft, error } = parseMoongazerArtifactConfig(current.data)
    action.onceMoongazerArtifact = error ? createMoongazerArtifactDraft() : draft
    updateCreateOnceTaskCronJSON(action, { name, data: serializeMoongazerArtifactConfig(action.onceMoongazerArtifact) })
    return
  }
  delete action.onceMoongazerArtifact
  updateCreateOnceTaskCronJSON(action, { name, data: current.name === MOONGAZER_ARTIFACT_TASK ? '' : current.data })
}

const getOBSActionObject = action => parseOBSActionData(action?.data)

const getOBSActionField = (action, field) => getOBSActionObject(action)[field]

const updateOBSActionJSON = (action, patch) => {
  // 表单控件只更新自己负责的字段，保留同一动作中的场景、来源和目标状态。
  action.data = serializeOBSActionData(action.data, patch)
}

const setOBSSceneItemScene = (action, sceneName) => {
  action.data = JSON.stringify({ sceneName, sceneItemId: 0, enabled: true })
}

const getOBSSceneItemOptions = (action) => {
  const sceneName = getOBSActionField(action, 'sceneName')
  const scene = (obsInventory.value.scenes || []).find((item) => item.name === sceneName)
  return (scene?.items || []).map((item) => ({ value: item.id, label: item.sourceName }))
}

const getControlTaskCronParts = (action) => {
  const parts = String(action?.data || '').split('|')
  if (parts.length < 2) {
    return { id: '', name: '', mark: '', operation: '', target: undefined, legacy: false }
  }
  const rawOperation = parts[parts.length - 1].trim()
  let operation = rawOperation
  if (['启动', '开启', '恢复'].includes(rawOperation)) {
    operation = '启动'
  }
  if (['关闭', '暂停', '停止'].includes(rawOperation)) {
    operation = '关闭'
  }

  if (parts.length === 2) {
    const id = parts[0].trim()
    return {
      id,
      name: '',
      mark: '',
      operation,
      target: id || undefined,
      legacy: false
    }
  }

  const name = parts[0].trim()
  const mark = parts[1].trim()
  const legacyKey = `${name}|${mark}`
  const target = taskCronLegacyTargetMap.value.get(legacyKey)
  return {
    id: target || '',
    name,
    mark,
    operation,
    target,
    legacy: true
  }
}

const getControlTaskCronTarget = (action) => getControlTaskCronParts(action).target

const getControlTaskCronOperation = (action) => getControlTaskCronParts(action).operation || undefined

const setControlTaskCronData = (action, target, operation) => {
  if (!target) {
    action.data = ''
    return
  }
  const nextOperation = operation || getControlTaskCronOperation(action) || '启动'
  action.data = `${target}|${nextOperation}`
}

const handleControlTaskCronTargetChange = (action, target) => {
  setControlTaskCronData(action, target, getControlTaskCronOperation(action))
}

const handleControlTaskCronOperationChange = (action, operation) => {
  setControlTaskCronData(action, getControlTaskCronTarget(action), operation)
}

const isControlTaskCronDataComplete = (action) => {
  const parts = getControlTaskCronParts(action)
  return Boolean(parts.target && ['启动', '关闭'].includes(parts.operation))
}

const serializeActionData = (action) => {
  // 表单即使来自旧数据，也只提交望月启停动作本身。
  if (MOONGAZER_BEHAVIORS.has(action?.behavior)) return ''
  // 即使编辑时未修改目标，也按当前任务类型剔除多余字段。
  if (action?.behavior === 'run_remote_bgi_task') return serializeRemoteBGITask(parseRemoteActionObject(action))
  if (action?.behavior === 'keyboard_operation') {
    const editor = getKeyboardEditor(action)
    if (!editor.dirty) {
      return String(editor.sourceData ?? action.data ?? '').trim()
    }
    return serializeKeyboardAutomationSteps(editor.steps, getKeyboardKeyOptions(action))
  }
  if (action?.behavior === 'control_task_cron') {
    const parts = getControlTaskCronParts(action)
    if (parts.target && ['启动', '关闭'].includes(parts.operation)) {
      return `${parts.target}|${parts.operation}`
    }
  }
  if (action?.behavior === 'create_once_task_cron') {
    const config = getCreateOnceTaskCronObject(action)
    if (config.name) {
      return JSON.stringify({
        name: config.name,
        data: config.data,
        delay_seconds: config.delaySeconds,
        mark: config.mark
      })
    }
  }
  if (action?.behavior === 'run_maa_pipeline') {
    return String(action?.data || '').trim()
  }
  if (action?.behavior === 'run_session_action') {
    const profileId = getSessionActionField(action, 'profileId')
    const actionId = getSessionActionField(action, 'actionId')
    if (profileId || actionId) {
      return JSON.stringify({ profileId, actionId })
    }
  }
  return action?.data?.trim() || ''
}

const formatMaaPipelineData = (action) => {
  const config = parseMaaCronConfig(action?.data)
  const controller = config.controller === 'adb' ? 'ADB' : 'Windows'
  return [controller, config.target, config.pipeline, config.entry || '自动入口'].filter(Boolean).join(' · ')
}

const formatControlTaskCronData = (action) => {
  const parts = getControlTaskCronParts(action)
  if (!parts.target) {
    if (parts.legacy && parts.name) {
      return `${getTaskDisplayName(parts.name)}｜${parts.mark || '无备注'} / ${parts.operation || '未选择动作'}` // 历史规则摘要使用新名称，不改存储参数。
    }
    return action?.data || '未选择定时任务'
  }
  const taskLabel = taskCronIdMap.value.get(parts.target) || `#${parts.target}`
  return `${taskLabel} / ${parts.operation || '未选择动作'}`
}

const formatActionData = (action) => {
  // 旧参数不代表实际使用的目录，列表与预览都指出望月设置才是来源。
  if (MOONGAZER_BEHAVIORS.has(action?.behavior)) return moongazerProjectHint
  // 摘要只展示脱敏账号和可读条件。
  if (action?.behavior === MOONGAZER_ARTIFACT_BEHAVIOR) return formatMoongazerArtifactSummary(action.data, { includeMark: true })
  // 列表和编辑预览只显示公开配置及密钥状态，从不格式化草稿中的 Key。
  if (action?.behavior === AI_MONITOR_BEHAVIOR) {
    if (!action.aiMonitor) return aiMonitorSummary(savedAiMonitorConfig(action))
    const draft = action.aiMonitor
    return aiMonitorSummary({
      ...readAiMonitorActionConfig(draft),
      hasApiKey: Boolean(draft.apiKey.trim()) || canKeepAiMonitorKey(draft, action.savedMonitor)
    })
  }
  const data = action?.data || ''
  if (action?.behavior === 'keyboard_operation') {
    return formatKeyboardActionData(action)
  }
  // 规则卡片和编辑预览共用节点名称，离线时仍展示已保存的目标及顺序。
  if (action?.behavior === 'run_remote_bgi_task') {
    const { connectionId, taskType, name, names } = getRemoteBGITaskObject(action)
    const connectionName = remoteManagedConnectionNameMap.value.get(connectionId) || connectionId || '未选择节点'
    return taskType === 'script_groups'
      ? `${connectionName} / 配置组：${names.length ? names.join('、') : '未选择配置组'}`
      : `${connectionName} / 一条龙：${name || '未选择一条龙'}`
  }
  if (!data) return '未填写参数'
  if (action?.behavior === 'play_macro') {
    return macroNameMap.value.get(data) || data
  }
  if (['start_rdp_profile', 'logoff_rdp_profile'].includes(action?.behavior)) {
    return rdpProfileNameMap.value.get(data) || data
  }
  if (action?.behavior === 'run_session_action') {
    const profileId = getSessionActionField(action, 'profileId')
    const actionId = getSessionActionField(action, 'actionId')
    const profileText = rdpProfileNameMap.value.get(profileId) || profileId || '未选择档案'
    const actionText = sessionActionNameMap.value.get(actionId) || actionId || '未选择动作'
    return `${profileText} / ${actionText}`
  }
  if (action?.behavior === 'run_remote_managed_script') {
    const connectionId = getRemoteManagedScriptField(action, 'connectionId')
    const scriptName = getRemoteManagedScriptField(action, 'scriptName')
    const connectionName = remoteManagedConnectionNameMap.value.get(connectionId) || connectionId || '未选择节点'
    return `${connectionName} / ${scriptName || '未选择脚本'}`
  }
  if (action?.behavior === 'control_task_cron') {
    return formatControlTaskCronData(action)
  }
  if (action?.behavior === 'create_once_task_cron') {
    const config = getCreateOnceTaskCronObject(action)
    if (!config.name) return '未选择定时任务'
    if (config.name === MOONGAZER_ARTIFACT_TASK) {
      return [config.name, formatMoongazerArtifactSummary(config.data), `${config.delaySeconds} 秒后执行`, config.mark && `备注：${config.mark}`].filter(Boolean).join(' · ')
    }
    const taskLabel = getTaskDisplayName(config.name)
    const mark = config.mark ? ` / ${config.mark}` : ''
    return `${taskLabel} / ${config.delaySeconds} 秒后执行${mark}`
  }
  if (action?.behavior === 'run_maa_pipeline') {
    return formatMaaPipelineData(action)
  }
  return data
}

const resetForm = ({ confirmDiscard = true, invalidateSubmit = true } = {}) => {
  if (importing.value || parsingImport.value || importPreviewVisible.value) return
  if (confirmDiscard && !confirmDiscardRuleDraft()) return false
  // 手动重置使旧保存响应失效，保存成功复位则保留当前提交会话。
  if (invalidateSubmit) {
    ruleSubmitSessionId += 1
    saving.value = false
  }
  editingId.value = 0
  formState.keywords = [createKeyword()]
  formState.enabled = true
  formState.actions = [createEmptyAction()]
  markRuleDraftClean()
  return true
}

const validateForm = () => {
  if (!formState.keywords.length) {
    message.warning('请至少填写一个关键词')
    return false
  }
  const keywordSet = new Set()
  for (const [index, item] of formState.keywords.entries()) {
    const text = String(item.keyword || '').trim()
    if (!text) {
      message.warning(`第 ${index + 1} 个关键词不能为空`)
      return false
    }
    if (keywordSet.has(text)) {
      message.warning(`关键词不能重复：${text}`)
      return false
    }
    keywordSet.add(text)
  }
  if (!formState.actions.length) {
    message.warning('请至少添加一个行为节点')
    return false
  }
  const invalidAction = formState.actions.find((item) => !item.behavior)
  if (invalidAction) {
    message.warning('还有行为节点未选择具体行为')
    return false
  }
  // 逐个校验独立配置，明确指出出错的行为序号。
  for (const [index, action] of formState.actions.entries()) {
    // 同步两种检测节点；一次性任务由下方统一检查延迟和内层参数。
    syncArtifactAction(action)
    if (action.behavior === MOONGAZER_ARTIFACT_BEHAVIOR) {
      const error = validateMoongazerArtifactDraft(action.moongazerArtifact)
      if (error) {
        message.warning(`第 ${index + 1} 个行为（${MOONGAZER_ARTIFACT_TASK}）${error}`)
        return false
      }
    }
    // 远程任务允许离线手填，保存前只校验任务参数。
    if (action.behavior === 'run_remote_bgi_task') {
      const error = getRemoteBGITaskDataError(action)
      if (error) {
        message.warning(`第 ${index + 1} 个行为（团酱-一条龙/配置组）${error}`)
        return false
      }
    }
    if (action.behavior !== AI_MONITOR_BEHAVIOR) continue
    const error = monitorActionError(action)
    if (error) {
      message.warning(`第 ${index + 1} 个行为（AI 监控）${error}`)
      return false
    }
  }
  const invalidKeyboardAction = formState.actions.find((item) => {
    if (item.behavior !== 'keyboard_operation') return false
    try {
      const editor = getKeyboardEditor(item)
      const data = editor.dirty
        ? serializeKeyboardAutomationSteps(editor.steps, getKeyboardKeyOptions(item))
        : editor.sourceData || item.data
      validateKeyboardAutomationData(data, getKeyboardKeyOptions(item))
      return false
    } catch (error) {
      item.keyboardEditor.error = error?.message || '键盘编排参数无效'
      return true
    }
  })
  if (invalidKeyboardAction) {
    message.warning(`键盘操作配置无效：${invalidKeyboardAction.keyboardEditor.error || '请检查步骤和按键'}`)
    return false
  }
  const invalidTaskCronAction = formState.actions.find((item) =>
    item.behavior === 'control_task_cron' && !isControlTaskCronDataComplete(item)
  )
  if (invalidTaskCronAction) {
    message.warning('请选择定时任务和动作')
    return false
  }
  const invalidCreateOnceTaskCronAction = formState.actions.find((item) =>
    item.behavior === 'create_once_task_cron' && !isCreateOnceTaskCronDataComplete(item)
  )
  if (invalidCreateOnceTaskCronAction) {
    message.warning(getCreateOnceTaskCronDataError(invalidCreateOnceTaskCronAction))
    return false
  }
  for (const action of formState.actions.filter(item => item.behavior === 'run_maa_pipeline')) {
    const editorError = maaEditorRefs.get(action.localId)?.validate?.()
    const config = parseMaaCronConfig(action.data)
    const error = editorError || (!String(config.pipeline || '').trim() ? '请选择要运行的 Maa Pipeline 文件' : '')
    if (error) {
      message.warning(error)
      return false
    }
  }
  const invalidScriptQueueAction = formState.actions.find((item) =>
    item.behavior === 'run_managed_queue' && !String(item.data || '').trim()
  )
  if (invalidScriptQueueAction) { // 保存前阻止日志规则创建空队列行为。
    message.warning('请选择凯瑟琳工坊中的队列') // 明确队列来源，保持行为标识和参数不变。
    return false
  }
  const invalidRDPAction = formState.actions.find((item) =>
    ['start_rdp_profile', 'logoff_rdp_profile'].includes(item.behavior) && !String(item.data || '').trim()
  )
  if (invalidRDPAction) {
    message.warning('请选择或填写 RDP 档案')
    return false
  }
  const invalidSessionAction = formState.actions.find((item) =>
    item.behavior === 'run_session_action' && !isSessionActionDataComplete(item)
  )
  if (invalidSessionAction) {
    message.warning(sessionActionStatus.enabled
      ? '请选择 RDP 档案和会话程序动作模板'
      : (sessionActionStatus.reason || '会话程序当前不可用，无法保存此行为'))
    return false
  }
  const invalidRemoteManagedScriptAction = formState.actions.find(item =>
    item.behavior === 'run_remote_managed_script' && getRemoteManagedScriptDataError(item)
  )
  if (invalidRemoteManagedScriptAction) {
    message.warning(getRemoteManagedScriptDataError(invalidRemoteManagedScriptAction))
    return false
  }
  const invalidMultiUserAction = formState.actions.find((item) =>
    ['start_multi_user', 'logoff_multi_user'].includes(item.behavior) && !String(item.data || '').trim()
  )
  if (invalidMultiUserAction) {
    message.warning('请填写要启动或注销的 1Remote 会话名称')
    return false
  }
  const invalidOBSAction = formState.actions.find((item) => validateOBSActionData(item.behavior, item.data))
  if (invalidOBSAction) {
    message.warning(validateOBSActionData(invalidOBSAction.behavior, invalidOBSAction.data))
    return false
  }
  return true
}

const buildPayload = () => ({
  id: editingId.value,
  keywords: formState.keywords
    .map((item) => ({
      keyword: String(item.keyword || '').trim(),
      matchMode: keywordMatchMode(item)
    }))
    .filter((item) => item.keyword),
  enabled: formState.enabled,
  actions: formState.actions.map((item) => {
    // 监控凭据只写入专用字段，已有节点用服务端 ID 关联原密钥。
    if (item.behavior === AI_MONITOR_BEHAVIOR) {
      return { ...(item.id ? { id: item.id } : {}), behavior: item.behavior, aiMonitor: aiMonitorPayload(item.aiMonitor) }
    }
    return { behavior: item.behavior, data: serializeActionData(item) }
  })
})

const submitRule = async () => {
  if (importing.value || parsingImport.value || importPreviewVisible.value) {
    return
  }
  if (!validateForm()) {
    return
  }
  // 记录提交时的编辑对象与草稿快照，响应返回前的切换或输入会使复位失效。
  const submitSessionId = ++ruleSubmitSessionId
  const submittedEditingId = editingId.value
  const submittedDraftSnapshot = getRuleDraftSnapshot()
  saving.value = true
  try {
    const payload = buildPayload()
    if (isEditing.value) {
      await apiMethods.updateLogAutomationRule(payload)
      message.success('规则已更新')
    } else {
      await apiMethods.createLogAutomationRule(payload)
      message.success('规则已创建')
    }
    const canResetSubmittedDraft = submitSessionId === ruleSubmitSessionId
      && editingId.value === submittedEditingId
      && getRuleDraftSnapshot() === submittedDraftSnapshot
    if (canResetSubmittedDraft) resetForm({ confirmDiscard: false, invalidateSubmit: false })
    // 旧响应只刷新规则列表，绝不清空当前的新草稿。
    await loadRules()
  } catch (error) {
    if (submitSessionId === ruleSubmitSessionId) {
      const msg = error?.error || error?.message || (isEditing.value ? '更新规则失败' : '创建规则失败')
      message.error(msg)
    }
  } finally {
    if (submitSessionId === ruleSubmitSessionId) saving.value = false
  }
}

const startEdit = (rule) => {
  if (!rulesLoaded.value || importing.value || parsingImport.value || importPreviewVisible.value) return
  if (!confirmDiscardRuleDraft()) return
  // 切换规则后让旧保存请求失去复位权限。
  ruleSubmitSessionId += 1
  saving.value = false
  editingId.value = Number(rule.id) || 0
  formState.keywords = (rule.keywords || []).map((item) => createKeyword(
    keywordText(item),
    keywordMatchMode(item),
    item?.id
  ))
  if (!formState.keywords.length) {
    formState.keywords = [createKeyword()]
  }
  formState.enabled = Boolean(rule.enabled)
  formState.actions = (rule.actions || []).map((item) => ({
    localId: `edit-${item.id || actionSeed++}`,
    behavior: item.behavior,
    // 编辑旧规则时清除望月节点的多余参数，后续切换仍按新节点初始化。
    data: MOONGAZER_BEHAVIORS.has(item.behavior) ? '' : item.data || '',
    // 回显时分开解析两类草稿，避免外层备注进入值班表参数。
    ...(item.behavior === MOONGAZER_ARTIFACT_BEHAVIOR && {
      moongazerArtifact: parseMoongazerArtifactConfig(item.data, { allowMark: true }).draft
    }),
    ...(isOnceArtifact(item) && {
      onceMoongazerArtifact: parseMoongazerArtifactConfig(getCreateOnceTaskCronField(item, 'data')).draft
    }),
    // 仅保留本节点的公开快照，新密钥输入框始终从空值开始。
    ...(item.behavior === AI_MONITOR_BEHAVIOR && {
      id: item.id,
      savedMonitor: savedAiMonitorConfig(item),
      aiMonitor: aiMonitorDraft(savedAiMonitorConfig(item))
    }),
    // 编辑旧键盘字符串时保留原始 data，只有用户改动步骤才转换为 JSON。
    keyboardEditor: item.behavior === 'keyboard_operation'
      ? createKeyboardEditorState(
        item.data || '',
        false,
        normalizeKeyboardKeyOptions(findBehavior(item.behavior)?.keyOptions)
      )
      : undefined
  }))
  if (!formState.actions.length) {
    formState.actions = [createEmptyAction()]
  }
  if (formState.actions.some((item) => item.behavior === 'control_task_cron')) {
    loadTaskCrons()
  }
  if (formState.actions.some((item) => item.behavior === 'create_once_task_cron')) {
    loadTaskCronTypes()
  }
  if (formState.actions.some((item) => ['start_rdp_profile', 'logoff_rdp_profile'].includes(item.behavior))) {
    loadRDPProfiles()
  }
  if (formState.actions.some((item) => item.behavior === 'run_session_action')) {
    loadSessionActionResources()
  }
  // 两类远程行为共用节点列表，同一团酱节点的任务目录只预加载一次。
  const remoteBGITasks = formState.actions.filter(item => item.behavior === 'run_remote_bgi_task')
  if (remoteBGITasks.length || formState.actions.some(item => item.behavior === 'run_remote_managed_script')) {
    loadAbgiTeamConnections()
    formState.actions.filter(item => item.behavior === 'run_remote_managed_script').forEach(item => {
      loadRemoteManagedScripts(getRemoteManagedScriptField(item, 'connectionId'))
    })
    const connectionIds = new Set(remoteBGITasks.map(item => getRemoteBGITaskField(item, 'connectionId')).filter(Boolean))
      connectionIds.forEach(id => loadRemoteBGICatalog(id))
  }
  markRuleDraftClean()
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

const deleteRule = async (id) => {
  if (!rulesLoaded.value || importing.value || parsingImport.value || importPreviewVisible.value) {
    return
  }
  try {
    await apiMethods.deleteLogAutomationRule(id)
    message.success('规则已删除')
    if (editingId.value === id) {
      resetForm({ confirmDiscard: false })
    }
    await loadRules()
  } catch (error) {
    const msg = error?.error || error?.message || '删除规则失败'
    message.error(msg)
  }
}

const goHome = () => {
  if (importing.value || parsingImport.value) return
  if (!confirmDiscardRuleDraft()) return
  // 已明确确认离开时跳过浏览器的第二次 beforeunload 提示。
  allowRulePageLeave = true
  window.location.href = '/'
}

// 浏览器刷新、关闭标签页或地址跳转时继续保护未保存规则草稿。
const handleRuleBeforeUnload = (event) => {
  if (allowRulePageLeave || !isRuleDraftDirty.value) return
  event.preventDefault()
  event.returnValue = ''
}

// 路由切换使用同一份草稿判断，避免从菜单离开时丢失编辑内容。
onBeforeRouteLeave(() => allowRulePageLeave || confirmDiscardRuleDraft())

onMounted(async () => {
  window.addEventListener('beforeunload', handleRuleBeforeUnload)
  // 在异步加载前绑定已挂载的编辑区，卡片从手柄拖动，预览从节点胶囊拖动。
  flowEditorSortable = createActionSortable(flowEditorListRef.value, '.flow-editor-item', '.flow-node-drag-handle')
  previewSortable = createActionSortable(previewActionListRef.value, '.preview-action-item', '.preview-chip')
  // 首屏规则卡片直接显示已登记的团酱节点名称。
  await Promise.all([
    loadBehaviorOptions(), loadRules(), loadMacros(), loadRDPProfiles(), loadOBSInventory(),
    loadScriptQueues(true), loadAbgiTeamConnections(true)
  ])
})

// 页面离开时销毁两个实例，释放事件监听和拖动过程中产生的临时 DOM。
onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', handleRuleBeforeUnload)
  flowEditorSortable?.destroy()
  previewSortable?.destroy()
  flowEditorSortable = null
  previewSortable = null
})
</script>

<style scoped>
.log-automation-page {
  position: relative;
  min-height: 100vh;
  padding: 28px 28px 48px;
  box-sizing: border-box;
  background:
    radial-gradient(circle at top left, rgba(255, 194, 209, 0.8), transparent 28%),
    radial-gradient(circle at bottom right, rgba(191, 227, 255, 0.75), transparent 32%),
    linear-gradient(180deg, #fff8fb 0%, #fff2f7 100%);
  overflow-x: clip;
}

.hero-glow {
  position: absolute;
  border-radius: 999px;
  filter: blur(90px);
  opacity: 0.45;
  pointer-events: none;
}

.hero-glow-left {
  top: -60px;
  left: -40px;
  width: 260px;
  height: 260px;
  background: #ff7ea8;
}

.hero-glow-right {
  right: -30px;
  bottom: 80px;
  width: 320px;
  height: 320px;
  background: #7fc8ff;
}

.log-automation-shell {
  position: relative;
  z-index: 1;
  max-width: 1500px;
  margin: 0 auto;
}

.page-hero {
  position: relative;
  display: flex;
  justify-content: space-between;
  gap: 20px;
  align-items: center;
  margin-bottom: 24px;
  padding: 22px 28px;
  border-radius: 26px;
  border: 1px solid rgba(255, 255, 255, 0.9);
  background:
    radial-gradient(circle at 90% 15%, rgba(127, 200, 255, 0.2), transparent 42%),
    radial-gradient(circle at 4% 95%, rgba(255, 126, 168, 0.16), transparent 40%),
    linear-gradient(120deg, rgba(255, 255, 255, 0.92) 0%, rgba(255, 240, 246, 0.9) 100%);
  box-shadow: 0 20px 50px rgba(218, 72, 126, 0.12);
  backdrop-filter: blur(16px);
  overflow: hidden;
}

.page-hero::before {
  content: '';
  position: absolute;
  right: 170px;
  top: -46px;
  width: 130px;
  height: 130px;
  border-radius: 999px;
  border: 2px dashed rgba(255, 158, 190, 0.35);
  pointer-events: none;
}

.page-hero::after {
  content: '';
  position: absolute;
  right: 120px;
  bottom: -28px;
  width: 90px;
  height: 90px;
  border-radius: 999px;
  border: 2px dashed rgba(127, 200, 255, 0.3);
  pointer-events: none;
}

.hero-title-wrap {
  display: flex;
  align-items: center;
  gap: 18px;
  min-width: 0;
}

.hero-icon {
  flex: none;
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 54px;
  height: 54px;
  border-radius: 18px;
  background: linear-gradient(135deg, #ff6d99 0%, #ff9d6c 100%);
  color: #fff;
  font-size: 27px;
  box-shadow: 0 12px 26px rgba(255, 116, 153, 0.35);
}

.hero-icon::after {
  content: '💕';
  position: absolute;
  top: -10px;
  right: -12px;
  font-size: 15px;
  line-height: 1;
  filter: drop-shadow(0 2px 4px rgba(214, 51, 132, 0.25));
}

.hero-text {
  min-width: 0;
}

.page-hero h1 {
  margin: 0 0 6px;
  color: #c6286d;
  font-size: 30px;
  line-height: 1.15;
  background: linear-gradient(90deg, #e23a72 0%, #ff6d99 50%, #ff9068 100%);
  -webkit-background-clip: text;
  background-clip: text;
  -webkit-text-fill-color: transparent;
}

.page-hero p {
  margin: 0;
  color: #8d4a66;
  font-size: 15px;
}

.hero-sparkle {
  display: inline-block;
  margin-left: 4px;
  font-size: 20px;
  color: #ffb02e;
  -webkit-text-fill-color: initial;
  animation: hero-twinkle 2.6s ease-in-out infinite;
}

.hero-mascot {
  position: relative;
  z-index: 1;
  flex: none;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  margin-right: 4px;
}

.mascot-face {
  color: #e23a72;
  font-size: 22px;
  font-weight: 700;
  line-height: 1;
  animation: hero-bob 3s ease-in-out infinite;
}

.mascot-bubble {
  padding: 4px 12px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.95);
  border: 1.5px dashed rgba(255, 158, 190, 0.9);
  color: #d63384;
  font-size: 12px;
  font-weight: 700;
  white-space: nowrap;
  box-shadow: 0 6px 14px rgba(214, 51, 132, 0.12);
  animation: hero-bob 3s ease-in-out infinite;
  animation-delay: 0.4s;
}

.hero-float {
  position: absolute;
  z-index: 0;
  pointer-events: none;
  animation: hero-float 4.2s ease-in-out infinite;
}

.hero-float-1 {
  left: 42%;
  top: 16%;
  font-size: 15px;
}

.hero-float-2 {
  left: 57%;
  top: 58%;
  font-size: 14px;
  animation-delay: 0.9s;
  animation-duration: 3.6s;
}

.hero-float-3 {
  left: 69%;
  top: 20%;
  font-size: 13px;
  animation-delay: 1.7s;
  animation-duration: 4.8s;
}

.hero-float-4 {
  left: 84%;
  top: 55%;
  font-size: 16px;
  animation-delay: 2.4s;
  animation-duration: 5.2s;
}

@keyframes hero-float {
  0%,
  100% {
    transform: translateY(0) rotate(-6deg);
  }

  50% {
    transform: translateY(-9px) rotate(8deg);
  }
}

@keyframes hero-twinkle {
  0%,
  100% {
    transform: scale(1) rotate(0deg);
    opacity: 1;
  }

  50% {
    transform: scale(1.3) rotate(20deg);
    opacity: 0.7;
  }
}

@keyframes hero-bob {
  0%,
  100% {
    transform: translateY(0);
  }

  50% {
    transform: translateY(-5px);
  }
}

.ghost-btn {
  border-radius: 999px;
  border-color: #ffc1d2;
  color: #c6286d;
}

.sticky-panel {
  position: sticky;
  top: 20px;
  max-height: calc(100vh - 32px);
  overflow-y: auto;
  padding: 4px 12px 12px 4px;
  margin: -4px -12px -12px -4px;
  scrollbar-width: thin;
  scrollbar-color: rgba(255, 126, 168, 0.4) transparent;
}

.sticky-panel::-webkit-scrollbar {
  width: 6px;
}

.sticky-panel::-webkit-scrollbar-thumb {
  background: rgba(255, 126, 168, 0.35);
  border-radius: 999px;
}

.sticky-panel::-webkit-scrollbar-track {
  background: transparent;
}

.editor-card,
.rule-card {
  border-radius: 24px;
  background: rgba(255, 255, 255, 0.82);
  box-shadow: 0 20px 50px rgba(207, 72, 128, 0.1);
  backdrop-filter: blur(18px);
}

.rule-card {
  box-sizing: border-box;
  min-width: 0;
  max-width: 100%;
  padding: 24px;
}

.card-title {
  display: flex;
  align-items: center;
  gap: 10px;
  color: #c6286d;
  font-weight: 700;
}

.card-title-mark {
  width: 10px;
  height: 10px;
  border-radius: 999px;
  background: linear-gradient(135deg, #ff6b98 0%, #ff9d6c 100%);
  box-shadow: 0 0 0 6px rgba(255, 130, 167, 0.15);
}

.tip-alert {
  margin-bottom: 18px;
  border-radius: 18px;
}

.switch-line {
  display: flex;
  gap: 12px;
  align-items: center;
  color: #8d4a66;
}

.flow-editor-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 12px;
  color: #8a305c;
  font-weight: 700;
}

.flow-editor-list {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.flow-editor-item {
  position: relative;
  padding: 14px;
  border-radius: 18px;
  background: linear-gradient(180deg, rgba(255, 245, 248, 0.96) 0%, rgba(244, 250, 255, 0.88) 100%);
  border: 1px solid rgba(255, 192, 213, 0.8);
}

.flow-editor-item + .flow-editor-item {
  margin-top: 18px;
}

.flow-editor-item:not(:last-child)::before {
  content: '';
  position: absolute;
  left: 24px;
  bottom: -18px;
  border-left: 5px solid transparent;
  border-right: 5px solid transparent;
  border-top: 6px solid rgba(127, 200, 255, 0.85);
}

.flow-editor-item:not(:last-child)::after {
  content: '';
  position: absolute;
  left: 28px;
  bottom: -12px;
  width: 2px;
  height: 12px;
  border-radius: 2px;
  background: linear-gradient(180deg, rgba(255, 126, 168, 0.8), rgba(127, 200, 255, 0.8));
}

.flow-node-head {
  display: flex;
  align-items: center;
  gap: 10px;
}

/* 专用拖动手柄保持紧凑，悬停和按下时明确显示可拖动状态。 */
.flow-node-drag-handle {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 30px;
  padding: 0;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: #bd7490;
  cursor: grab;
  touch-action: none;
  transition: color 0.18s, background 0.18s;
}

.flow-node-drag-handle:hover:not(:disabled) {
  background: rgba(255, 126, 168, 0.15);
  color: #c6286d;
}

.flow-node-drag-handle:active:not(:disabled) {
  cursor: grabbing;
}

.flow-node-drag-handle:disabled {
  color: #d5b9c5;
  cursor: default;
}

.flow-node-drag-handle:focus-visible {
  outline: 2px solid #ff7ea8;
  outline-offset: 2px;
}

.flow-node-index {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: 999px;
  background: linear-gradient(135deg, #ff7ea8 0%, #ffb56b 100%);
  color: #fff;
  font-weight: 700;
  font-size: 14px;
  box-shadow: 0 6px 14px rgba(255, 126, 168, 0.28);
}

.flow-node-select {
  flex: 1;
  min-width: 0;
}

/* 微调与删除按钮成组展示，避免挤占行为选择器的可用宽度。 */
.flow-node-actions {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 2px;
  margin-left: auto;
}

.move-node-btn:not(:disabled) {
  color: #b05a7d;
}

.move-node-btn:hover:not(:disabled) {
  background: rgba(255, 126, 168, 0.15);
  color: #c6286d;
}

.flow-node-body {
  margin-top: 12px;
}

.behavior-desc {
  margin: 8px 2px 0;
  color: #946072;
  font-size: 12px;
  line-height: 1.6;
}

.task-cron-param-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 104px;
  gap: 10px;
}

.create-task-cron-fields {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.create-task-cron-inline-fields {
  display: grid;
  grid-template-columns: 150px minmax(0, 1fr);
  gap: 10px;
}

.task-cron-field-help {
  color: #946072;
  font-size: 12px;
  line-height: 1.6;
}

.session-action-param-fields {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 10px;
}

/* 团酱任务与远程工坊共用两列布局，目标独占一行以容纳多个配置组。 */
.remote-managed-script-fields,
.remote-bgi-task-fields {
  display: grid;
  grid-template-columns: minmax(180px, 1fr) minmax(180px, 1fr);
  gap: 8px;
}

.remote-bgi-task-target {
  grid-column: 1 / -1;
  min-width: 0;
}

.remote-managed-script-hint,
.remote-bgi-task-hint {
  grid-column: 1 / -1;
  color: #946072;
  font-size: 12px;
  line-height: 1.5;
}

.session-action-param-fields .ant-alert {
  grid-column: 1 / -1;
}

.obs-action-fields {
  display: grid;
  grid-template-columns: minmax(150px, 1fr) minmax(150px, 1fr) auto;
  gap: 8px;
  align-items: center;
}

.obs-action-fields.two-fields {
  grid-template-columns: minmax(180px, 1fr) auto;
}

.task-cron-operation-select {
  min-width: 104px;
}

/* 键盘行为编辑器使用独立容器，避免组合键步骤挤压其他行为参数。 */
.keyboard-action-editor {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid rgba(255, 192, 213, 0.7);
  border-radius: 14px;
  background: rgba(255, 250, 252, 0.76);
}

.keyboard-editor-tip {
  color: #946072;
  font-size: 12px;
  line-height: 1.6;
}

.keyboard-step-row {
  display: grid;
  grid-template-columns: 28px minmax(0, 1fr) 128px auto;
  gap: 8px;
  align-items: center;
}

.keyboard-step-index {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 999px;
  background: rgba(255, 126, 168, 0.16);
  color: #b05a7d;
  font-size: 12px;
  font-weight: 700;
}

.keyboard-key-select {
  min-width: 0;
}

.keyboard-delay-input {
  width: 128px;
}

.keyboard-step-actions {
  display: flex;
  align-items: center;
  gap: 2px;
  white-space: nowrap;
}

.keyboard-editor-footer {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}

.keyboard-preview-text {
  flex: 1;
  min-width: 180px;
  overflow: hidden;
  color: #6e5260;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.editor-preview {
  margin-top: 18px;
  padding: 14px 16px 16px;
  border-radius: 18px;
  background: linear-gradient(135deg, rgba(255, 232, 240, 0.86) 0%, rgba(234, 245, 255, 0.86) 100%);
  border: 1px dashed rgba(204, 92, 136, 0.35);
}

.preview-caption {
  margin-bottom: 10px;
  color: #b05a7d;
  font-size: 12px;
  font-weight: 700;
  letter-spacing: 1px;
}

.preview-pipeline {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

/* 独立行为容器让日志来源固定在最前，每个节点的箭头随胶囊一起移动。 */
.preview-action-list {
  display: flex;
  flex: 1 1 180px;
  flex-wrap: wrap;
  align-items: center;
  min-width: 0;
  gap: 8px;
}

.preview-action-item {
  display: inline-flex;
  align-items: center;
  max-width: 100%;
  min-width: 0;
  gap: 8px;
}

.preview-action-item .preview-chip {
  min-width: 0;
  cursor: grab;
  touch-action: none;
  user-select: none;
}

.preview-action-item .preview-chip:hover {
  border-color: #ff9bbd;
  background: #fff3f8;
}

.preview-action-item .preview-chip:active {
  cursor: grabbing;
}

.preview-action-list-disabled .preview-chip {
  cursor: default;
  touch-action: auto;
}

/* 两个入口共用粉色占位和选中高亮，拖动时仍可辨认目标插入位置。 */
.flow-editor-item.action-sort-ghost,
.preview-action-item.action-sort-ghost .preview-chip {
  opacity: 0.45;
  border: 1px dashed #e75a93;
  background: #ffe0ed;
  box-shadow: inset 0 0 0 2px rgba(255, 126, 168, 0.2);
}

.flow-editor-item.action-sort-chosen,
.preview-action-item.action-sort-chosen .preview-chip {
  border-color: #ed7aa6;
  box-shadow: 0 8px 22px rgba(207, 72, 128, 0.2);
}

.action-sort-drag,
.action-sort-drag .flow-node-drag-handle,
.action-sort-drag .preview-chip {
  cursor: grabbing;
}

.preview-source-chip {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  max-width: 100%;
  padding: 6px 14px;
  border-radius: 999px;
  background: linear-gradient(135deg, #ff7ea8 0%, #ffa866 100%);
  color: #fff;
  box-shadow: 0 8px 18px rgba(255, 116, 153, 0.22);
}

.preview-source-chip .preview-label {
  color: #fff;
  font-size: 12px;
  opacity: 0.9;
}

.preview-source-chip strong {
  font-size: 13px;
}

.preview-keywords .ant-tag {
  margin-inline-end: 0;
}

.preview-arrow {
  position: relative;
  flex: none;
  width: 16px;
  height: 2px;
  background: linear-gradient(90deg, rgba(255, 122, 165, 0.8), rgba(127, 200, 255, 0.8));
}

.preview-arrow::after {
  content: '';
  position: absolute;
  right: -1px;
  top: -3px;
  border-left: 6px solid rgba(127, 200, 255, 0.9);
  border-top: 4px solid transparent;
  border-bottom: 4px solid transparent;
}

.preview-chip {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  max-width: 100%;
  padding: 5px 12px 5px 6px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.92);
  border: 1px solid rgba(188, 227, 255, 0.9);
  box-shadow: 0 6px 16px rgba(92, 122, 167, 0.08);
}

.preview-chip-empty {
  border-style: dashed;
  border-color: rgba(204, 92, 136, 0.45);
}

.preview-chip-index {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border-radius: 999px;
  background: rgba(127, 200, 255, 0.18);
  color: #4d82aa;
  font-size: 11px;
  font-weight: 700;
}

.preview-chip-label {
  max-width: 200px;
  overflow: hidden;
  color: #364b61;
  font-size: 13px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.editor-actions {
  display: flex;
  gap: 12px;
  margin-top: 20px;
}

.save-btn {
  border: none;
  border-radius: 999px;
  background: linear-gradient(135deg, #ff6d99 0%, #ffa057 100%);
  box-shadow: 0 14px 28px rgba(255, 114, 151, 0.28);
}

.rules-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
  margin-bottom: 16px;
}

.rules-header h2 {
  margin: 0 0 6px;
  color: #c6286d;
}

.rules-stats {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

/* 规则筛选条沿用标题区胶囊风格，窄屏时在标题下方自然换行。 */
.rule-filter-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 10px;
}

.rule-filter-input {
  width: min(260px, 100%);
}

.rule-filter-input :deep(.ant-input),
.rule-filter-input :deep(.ant-input-affix-wrapper) {
  border-radius: 999px;
  border-color: rgba(255, 192, 213, 0.8);
}

.rule-filter-status {
  border-radius: 999px;
  background: rgba(255, 244, 248, 0.92);
}

.rule-filter-count {
  color: #8d4a66;
  font-size: 12px;
  white-space: nowrap;
}

.stat-chip {
  padding: 3px 12px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.75);
  border: 1px solid rgba(255, 192, 213, 0.8);
  color: #8d4a66;
  font-size: 12px;
}

.stat-chip b {
  margin-right: 2px;
  color: #c6286d;
}

.transfer-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 8px;
}

.transfer-upload,
.transfer-button {
  min-width: 0;
}

.import-file-name {
  margin-bottom: 16px;
  overflow: hidden;
  color: #364b61;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.import-summary {
  margin-bottom: 16px;
}

.import-alert + .import-alert {
  margin-top: 12px;
}

.import-conflict-list {
  max-height: 340px;
  margin-top: 12px;
  overflow-y: auto;
  border-top: 1px solid #f2d5df;
  border-bottom: 1px solid #f2d5df;
}

.import-conflict-item {
  padding: 14px 2px;
}

.import-conflict-item + .import-conflict-item {
  border-top: 1px solid #f2e4e9;
}

.import-conflict-head,
.import-existing-rule-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  color: #5a3243;
}

.import-conflict-row {
  display: grid;
  grid-template-columns: 76px minmax(0, 1fr);
  gap: 8px;
  align-items: start;
  margin-top: 9px;
}

.import-conflict-row > span {
  color: #916273;
  font-size: 12px;
  line-height: 22px;
}

.import-conflict-keywords {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  min-width: 0;
}

.import-existing-rule {
  margin-top: 12px;
  padding-left: 12px;
  border-left: 3px solid #e887a7;
}

.import-merge-note {
  margin-top: 12px;
  color: #8d4a66;
  font-size: 12px;
  line-height: 1.6;
}

.import-enable-option {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 16px;
}

.import-enable-option span {
  color: #8d4a66;
  font-size: 12px;
}

.import-progress {
  margin-top: 16px;
  color: #4d82aa;
  font-size: 13px;
  font-weight: 600;
}

.rule-grid {
  display: grid;
  min-width: 0;
  gap: 18px;
}

.rule-card-top {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: start;
  margin-bottom: 18px;
}

.rule-summary {
  min-width: 0;
}

.rule-keywords-list {
  display: flex;
  flex-wrap: wrap;
  min-width: 0;
  gap: 6px;
  margin-bottom: 8px;
}

.rule-keyword-tag {
  max-width: 100%;
  height: auto;
  margin-inline-end: 0;
  overflow-wrap: anywhere;
  white-space: normal;
}

.preview-keywords {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

/* 关键词编辑行保持输入框、模式选择和删除操作在同一行。 */
.keyword-editor-list {
  display: grid;
  gap: 8px;
}

.keyword-editor-row {
  display: flex;
  gap: 8px;
  align-items: center;
}

.keyword-editor-input {
  min-width: 0;
  flex: 1;
}

.keyword-editor-mode {
  width: 112px;
  flex-shrink: 0;
}

.keyword-editor-row .ant-btn {
  flex-shrink: 0;
  padding-inline: 4px;
}

.rule-keyword-tag small,
.rule-flow-keywords small,
.preview-keywords small,
.import-conflict-keywords small {
  font-size: 11px;
  opacity: 0.8;
}

.rule-flow-keywords {
  display: flex;
  flex-wrap: wrap;
  min-width: 0;
  gap: 6px;
}

.rule-flow-keywords strong {
  display: inline-block;
  max-width: 100%;
  padding: 2px 8px;
  background: rgba(255, 255, 255, 0.25);
  border-radius: 8px;
  font-size: 13px;
  overflow-wrap: anywhere;
}

.rule-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  align-items: center;
  color: #946072;
  font-size: 12px;
}

.rule-ops {
  display: flex;
  gap: 6px;
  flex-shrink: 0;
}

.rule-flow-board {
  box-sizing: border-box;
  min-width: 0;
  max-width: 100%;
  padding: 16px;
  border-radius: 22px;
  background: linear-gradient(135deg, rgba(255, 244, 248, 0.95) 0%, rgba(243, 249, 255, 0.95) 100%);
  border: 1px solid rgba(255, 206, 220, 0.8);
}

.rule-flow-source {
  display: flex;
  box-sizing: border-box;
  flex-wrap: wrap;
  align-items: center;
  max-width: 100%;
  gap: 8px;
  padding: 10px 16px;
  border-radius: 18px;
  background: linear-gradient(135deg, #ff7ea8 0%, #ffa866 100%);
  color: #fff;
  box-shadow: 0 12px 26px rgba(255, 116, 153, 0.2);
}

.rule-flow-source-label {
  flex: none;
  font-size: 12px;
  opacity: 0.88;
}

.rule-flow-steps {
  display: flex;
  flex-direction: column;
  margin: 16px 0 0;
  padding: 0;
  list-style: none;
}

.rule-flow-step {
  position: relative;
  display: grid;
  grid-template-columns: 30px minmax(0, 1fr);
  gap: 12px;
  align-items: start;
  padding-bottom: 16px;
}

.rule-flow-step:last-child {
  padding-bottom: 0;
}

.rule-flow-step:not(:last-child)::before {
  content: '';
  position: absolute;
  left: 14px;
  top: 34px;
  bottom: 5px;
  width: 2px;
  border-radius: 2px;
  background: linear-gradient(180deg, rgba(255, 126, 168, 0.55), rgba(127, 200, 255, 0.55));
}

.rule-flow-step:not(:last-child)::after {
  content: '';
  position: absolute;
  left: 10px;
  bottom: -1px;
  border-left: 5px solid transparent;
  border-right: 5px solid transparent;
  border-top: 6px solid rgba(127, 200, 255, 0.85);
}

.rule-flow-step .step-badge {
  position: relative;
  z-index: 1;
  width: 30px;
  height: 30px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  background: linear-gradient(135deg, #ff7ea8 0%, #ffb56b 100%);
  color: #fff;
  font-size: 13px;
  font-weight: 700;
  box-shadow: 0 6px 14px rgba(255, 126, 168, 0.26);
}

.step-content {
  min-width: 0;
  padding: 10px 14px;
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.88);
  border: 1px solid rgba(255, 206, 220, 0.65);
}

.step-title {
  color: #324356;
  font-weight: 700;
  margin-bottom: 4px;
  overflow-wrap: anywhere;
}

.step-desc {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  overflow: hidden;
  color: #8d4a66;
  font-size: 13px;
  line-height: 1.65;
  overflow-wrap: anywhere;
  word-break: break-word;
}

@media (max-width: 1200px) {
  .sticky-panel {
    position: static;
    max-height: none;
    overflow: visible;
    padding: 0;
    margin: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .hero-float,
  .hero-sparkle,
  .mascot-face,
  .mascot-bubble {
    animation: none;
  }
}

@media (max-width: 768px) {
  .log-automation-page {
    padding: 12px;
  }

  .page-hero {
    flex-direction: column;
    align-items: flex-start;
    padding: 20px;
    border-radius: 20px;
  }

  .page-hero h1 {
    font-size: 24px;
  }

  .hero-icon {
    width: 44px;
    height: 44px;
    border-radius: 14px;
    font-size: 22px;
  }

  .hero-title-wrap {
    gap: 12px;
  }

  .keyboard-step-row {
    grid-template-columns: 28px minmax(0, 1fr);
  }

  .keyboard-delay-input {
    width: 100%;
    grid-column: 2;
  }

  .keyboard-step-actions {
    grid-column: 2;
  }

  .hero-float {
    display: none;
  }

  .flow-editor-item {
    min-width: 0;
    padding: 12px;
  }

  .flow-node-head {
    flex-wrap: wrap;
  }

  .flow-node-select {
    flex: 1 1 160px;
  }

  .task-cron-param-row {
    grid-template-columns: 1fr;
  }

  .create-task-cron-inline-fields {
    grid-template-columns: 1fr;
  }

  .session-action-param-fields {
    grid-template-columns: 1fr;
  }

  /* 窄屏下节点与任务类型分别占一行。 */
  .remote-managed-script-fields,
  .remote-bgi-task-fields {
    grid-template-columns: 1fr;
  }

  .obs-action-fields,
  .obs-action-fields.two-fields {
    grid-template-columns: 1fr;
  }

  .editor-actions {
    flex-direction: column;
  }

  .rules-header {
    align-items: flex-start;
    flex-direction: column;
  }

  .transfer-actions {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    width: 100%;
  }

  .transfer-upload,
  .transfer-button {
    width: 100%;
  }

  .transfer-button {
    height: 40px;
  }

  .transfer-upload {
    display: flex;
    justify-content: center;
  }

  .transfer-export-all {
    grid-column: 1 / -1;
  }

  .import-conflict-row {
    grid-template-columns: 1fr;
    gap: 2px;
  }

  .rule-card-top {
    flex-direction: column;
    gap: 14px;
    margin-bottom: 14px;
  }

  .rule-card {
    padding: 18px;
    border-radius: 20px;
  }

  .rule-summary {
    width: 100%;
  }

  .rule-ops {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    width: 100%;
    padding-top: 10px;
    border-top: 1px solid rgba(224, 180, 196, 0.55);
  }

  .rule-op-button {
    width: 100%;
    min-width: 0;
    padding-inline: 8px;
  }

  .rule-flow-board {
    padding: 14px;
    border-radius: 16px;
  }

  .rule-flow-source {
    padding: 10px 14px;
    border-radius: 14px;
  }

  .rule-flow-step {
    grid-template-columns: 28px minmax(0, 1fr);
    gap: 10px;
    padding-bottom: 14px;
  }

  .rule-flow-step:not(:last-child)::before {
    left: 13px;
    top: 32px;
  }

  .rule-flow-step:not(:last-child)::after {
    left: 9px;
  }

  .rule-flow-step .step-badge {
    width: 28px;
    height: 28px;
    font-size: 12px;
  }
}

@media (max-width: 480px) {
  .page-hero h1 {
    font-size: 24px;
  }

  .rule-op-button {
    height: 40px;
    padding-inline: 0;
    font-size: 16px;
  }

  .rule-op-label {
    display: none;
  }
}

@media (max-width: 360px) {
  .transfer-actions {
    grid-template-columns: 1fr;
  }

  .transfer-export-all {
    grid-column: auto;
  }
}
</style>

<style>
/* 液态玻璃编排页保留流程布局，以深色渐变和柔和文字承载编辑内容。 */
html[data-theme="dark"] .log-automation-page,
html[data-theme="dark"] body:has(.log-automation-page) :is(.ant-modal, .ant-popover) {
  --abgi-bg: #090f1b;
  --abgi-bg-gradient: linear-gradient(145deg, rgba(15, 23, 36, 0.94), rgba(11, 18, 30, 0.86));
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-solid: #0f1724;
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-field: var(--abgi-surface-2);
  --abgi-surface-hover: rgba(30, 41, 59, 0.58);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-field-border: var(--abgi-border);
  --abgi-separator: var(--abgi-border);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-text-muted: #64748b;
  --abgi-accent: #3b82f6;
  --abgi-accent-text: #60a5fa;
  --abgi-accent-soft: rgba(37, 99, 235, 0.14);
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
  color-scheme: dark;
}
html[data-theme="dark"] .log-automation-page {
  background: var(--abgi-bg-gradient);
  color: var(--abgi-text);
}

/* 原有柔光节点不改变占位，标题装饰沿用半透明边界。 */
html[data-theme="dark"] .log-automation-page .hero-glow {
  opacity: 0;
}
html[data-theme="dark"] .log-automation-page .page-hero::before,
html[data-theme="dark"] .log-automation-page .page-hero::after {
  border-color: var(--abgi-border);
}

/* 顶部介绍、编辑区与规则卡统一使用半透明玻璃及轻量阴影。 */
html[data-theme="dark"] .log-automation-page :is(.page-hero, .editor-card, .rule-card) {
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  color: var(--abgi-text);
  backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}

/* 流程预览、键盘编辑及节点内部使用次级面板，保持层次清楚。 */
html[data-theme="dark"] .log-automation-page :is(.mascot-bubble, .flow-editor-item, .keyboard-action-editor, .editor-preview, .preview-chip, .stat-chip, .rule-flow-board, .step-content) {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
  color: var(--abgi-text);
  box-shadow: none;
}

/* 标题使用清晰实色，说明与规则元信息采用次文字色。 */
html[data-theme="dark"] .log-automation-page .page-hero h1 {
  background: none;
  color: var(--abgi-text);
  -webkit-text-fill-color: var(--abgi-text);
}
html[data-theme="dark"] .log-automation-page :is(.card-title, .flow-editor-head, .preview-chip-label, .rules-header h2, .stat-chip b, .step-title, .mascot-face, .hero-sparkle) {
  color: var(--abgi-text);
}
html[data-theme="dark"] .log-automation-page :is(.page-hero p, .switch-line, .behavior-desc, .task-cron-field-help, .keyboard-editor-tip, .keyboard-preview-text, .preview-caption, .rule-meta, .step-desc) {
  color: var(--abgi-text-secondary);
}

/* 来源胶囊、编号和关键词使用蓝色柔底，保存按钮使用强调底色。 */
html[data-theme="dark"] .log-automation-page :is(.hero-icon, .card-title-mark, .flow-node-index, .keyboard-step-index, .preview-source-chip, .preview-chip-index, .rule-flow-source, .rule-flow-step .step-badge) {
  background: var(--abgi-accent-soft);
  border-color: var(--abgi-border);
  color: var(--abgi-accent-text);
  box-shadow: none;
}
html[data-theme="dark"] .log-automation-page .save-btn {
  background: linear-gradient(135deg, #2563eb, #1d4ed8);
  border-color: var(--abgi-accent);
  color: var(--abgi-text);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .log-automation-page .rule-flow-keywords strong {
  background: var(--abgi-accent-soft);
  color: var(--abgi-accent-text);
}

/* 流程连线与箭头改用系统蓝文字令牌，保留原有连接关系和绘制方式。 */
html[data-theme="dark"] .log-automation-page .preview-arrow,
html[data-theme="dark"] .log-automation-page .flow-editor-item:not(:last-child)::after,
html[data-theme="dark"] .log-automation-page .rule-flow-step:not(:last-child)::before {
  background: var(--abgi-text-muted);
}
html[data-theme="dark"] .log-automation-page .flow-editor-item:not(:last-child)::before,
html[data-theme="dark"] .log-automation-page .rule-flow-step:not(:last-child)::after {
  border-top-color: var(--abgi-text-muted);
}
html[data-theme="dark"] .log-automation-page .preview-arrow::after {
  border-left-color: var(--abgi-text-muted);
}

/* 拖动、悬停、选中和键盘焦点以蓝色边界提供反馈，禁用文字保持弱化。 */
html[data-theme="dark"] .log-automation-page :is(.flow-node-drag-handle, .move-node-btn:not(:disabled), .ghost-btn) {
  color: var(--abgi-text);
  border-color: var(--abgi-border);
}
html[data-theme="dark"] .log-automation-page :is(.flow-node-drag-handle:hover:not(:disabled), .move-node-btn:hover:not(:disabled), .preview-action-item .preview-chip:hover, .flow-editor-item.action-sort-ghost, .preview-action-item.action-sort-ghost .preview-chip, .flow-editor-item.action-sort-chosen, .preview-action-item.action-sort-chosen .preview-chip) {
  background: var(--abgi-surface-hover);
  color: var(--abgi-accent-text);
  border-color: var(--abgi-accent);
  box-shadow: none;
}
html[data-theme="dark"] .log-automation-page .flow-node-drag-handle:disabled {
  color: var(--abgi-text-muted);
}
html[data-theme="dark"] .log-automation-page .flow-node-drag-handle:focus-visible {
  outline-color: var(--abgi-accent-text);
}

/* 表单使用输入底色，卡片分隔线和提示面板沿用系统蓝层次。 */
html[data-theme="dark"] .log-automation-page :is(.ant-card-head, .rule-ops) {
  border-color: var(--abgi-separator);
}
html[data-theme="dark"] .log-automation-page :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-select-selector) {
  background: var(--abgi-field);
  border-color: var(--abgi-field-border);
  color: var(--abgi-text);
}
html[data-theme="dark"] .log-automation-page :is(.ant-alert, .ant-btn-default) {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
  color: var(--abgi-text);
}
html[data-theme="dark"] .log-automation-page .ant-btn-default:hover {
  background: var(--abgi-surface-hover);
  border-color: var(--abgi-accent);
  color: var(--abgi-accent-text);
}

/* 编辑区滚动条采用半透明滑块与深色轨道。 */
html[data-theme="dark"] .log-automation-page .sticky-panel {
  scrollbar-color: var(--abgi-field-border) var(--abgi-field);
}
html[data-theme="dark"] .log-automation-page .sticky-panel::-webkit-scrollbar-thumb {
  background: var(--abgi-field-border);
}
html[data-theme="dark"] .log-automation-page .sticky-panel::-webkit-scrollbar-track {
  background: var(--abgi-field);
}

/* 导入预览浮层使用实色面板，按当前页面限定覆盖范围。 */
html[data-theme="dark"] body:has(.log-automation-page) :is(.ant-modal-content, .ant-modal-header, .ant-popover-inner) {
  background: var(--abgi-surface-solid);
  color: var(--abgi-text);
  border-color: var(--abgi-border);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] body:has(.log-automation-page) :is(.import-file-name, .import-conflict-head, .import-existing-rule-head, .import-progress) {
  color: var(--abgi-text);
}
html[data-theme="dark"] body:has(.log-automation-page) :is(.import-conflict-row > span, .import-merge-note, .import-enable-option span) {
  color: var(--abgi-text-secondary);
}
html[data-theme="dark"] body:has(.log-automation-page) :is(.import-conflict-list, .import-conflict-item, .import-existing-rule) {
  border-color: var(--abgi-border);
}
html[data-theme="dark"] body:has(.log-automation-page) :is(.import-summary .ant-descriptions-item-label, .import-summary .ant-descriptions-item-content, .import-summary .ant-descriptions-view) {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-separator);
  color: var(--abgi-text);
}
</style>
