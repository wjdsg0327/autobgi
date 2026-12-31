<template>
  <section ref="editorRoot" class="json-strategy-workbench" :class="{ 'json-strategy-workbench--embedded': props.embedded }">
    <header v-if="!props.embedded" class="json-strategy-header">
      <div class="json-strategy-heading">
        <span class="json-strategy-kicker">BetterGI JSON Strategy</span>
        <h2>战斗策略编排</h2>
        <div class="json-strategy-status">
          <a-tag color="pink">{{ strategyActions.length }} 个动作</a-tag>
          <a-tag color="purple">{{ strategyCharacterNames.length }} 名角色</a-tag>
          <a-tag :color="validationErrors.length ? 'error' : 'success'">
            {{ validationErrors.length ? `${validationErrors.length} 项待处理` : "结构有效" }}
          </a-tag>
          <a-tag v-if="compatibilityWarnings.length" color="warning">
            {{ compatibilityWarnings.length }} 项运行提示
          </a-tag>
          <a-tag v-if="isDirty" color="orange">有未保存修改</a-tag>
          <a-tag color="blue">{{ strategyFileName || "未命名草稿" }}</a-tag>
          <a-tag :color="props.dataSource === 'moongazer' ? 'cyan' : 'gold'">{{ props.dataSource === 'moongazer' ? "望月" : "米游社" }}</a-tag>
        </div>
      </div>

      <div class="json-strategy-toolbar">
        <input
          ref="importInputRef"
          class="json-strategy-file-input"
          type="file"
          accept="application/json,.json"
          @change="handleImportFile"
        />
        <template v-if="!advancedEditorVisible">
          <a-button
            v-if="wizardStep !== 1 || hasMeaningfulDraft"
            class="json-strategy-toolbar-text-button"
            @click="wizardStep === 1 ? wizardContinueDraft() : (wizardStep = 2)"
          >
            <template #icon><EditOutlined /></template>
            {{ wizardStep === 1 ? "继续编辑草稿" : "继续生成" }}
          </a-button>
          <a-button class="json-strategy-toolbar-text-button" @click="openAdvancedStrategyEditor">
            <template #icon><AppstoreOutlined /></template>
            高级编辑
          </a-button>
        </template>
        <template v-else>
        <a-button type="primary" :loading="saving" :disabled="!canSave" @click="saveStrategy">
          <template #icon><SaveOutlined /></template>
          保存
        </a-button>
        <a-button-group>
          <a-button aria-label="撤销" title="撤销 Ctrl+Z" :disabled="!canUndo" @click="undoHistory"><template #icon><UndoOutlined /></template>撤销</a-button>
          <a-button aria-label="重做" title="重做 Ctrl+Y" :disabled="!canRedo" @click="redoHistory"><template #icon><RedoOutlined /></template>重做</a-button>
        </a-button-group>
        <a-button @click="advancedEditorVisible = false"><template #icon><AppstoreOutlined /></template>向导模式</a-button>
        <a-dropdown placement="bottomRight">
          <a-button>更多操作 <ArrowDownOutlined /></a-button>
          <template #overlay>
            <a-menu @click="handleWorkbenchMenuClick">
              <a-menu-item key="new">新建空白</a-menu-item>
              <a-menu-item key="import">导入 JSON</a-menu-item>
              <a-menu-item key="read" :disabled="Boolean(fileNameError)">从 BetterGI 读取同名</a-menu-item>
              <a-menu-item key="copy">复制 JSON</a-menu-item>
              <a-menu-item key="download" :disabled="validationErrors.length > 0">下载 JSON</a-menu-item>
              <a-menu-item key="help">语法速查指南</a-menu-item>
            </a-menu>
          </template>
        </a-dropdown>
        </template>
      </div>
    </header>

    <!-- 简洁模式使用向导承载主流程，避免普通用户一开始面对 JSON 和 BetterGI 术语。 -->
    <section v-if="!props.embedded && !advancedEditorVisible" class="json-strategy-wizard">
      <div class="json-strategy-wizard-head">
        <div>
          <span class="json-strategy-guided-kicker">JSON 战斗策略向导</span>
          <h3>从目标描述到可保存策略</h3>
          <p>先选择资料来源，再查看 AI 候选和风险提示，最后由你确认保存到 BetterGI。</p>
        </div>
        <a-tag :color="wizardStep >= 3 ? 'success' : 'purple'">
          {{ wizardStepLabel }}
        </a-tag>
      </div>
      <a-steps
        :current="wizardStep - 1"
        size="small"
        class="json-strategy-wizard-steps"
      >
        <a-step title="选择来源" description="面板、自然语言或已有策略" />
        <a-step title="补充要求" description="告诉 AI 想怎么打" />
        <a-step title="确认保存" description="查看风险并写入 BetterGI" />
      </a-steps>

      <div v-if="wizardStep === 1" class="json-strategy-wizard-source">
        <div class="json-strategy-wizard-source-head">
          <div>
            <strong>你想从哪里开始？</strong>
            <span>选择后只展示当前流程需要的信息。</span>
          </div>
          <a-button
            v-if="hasMeaningfulDraft"
            type="link"
            @click="wizardContinueDraft"
          >
            继续当前草稿
          </a-button>
        </div>
        <div class="json-strategy-source-grid">
          <button
            v-for="source in wizardSourceOptions"
            :key="source.value"
            type="button"
            class="json-strategy-source-card"
            :class="{ 'json-strategy-source-card--active': wizardSource === source.value }"
            @click="selectWizardSource(source.value)"
          >
            <component :is="source.icon" />
            <strong>{{ source.label }}</strong>
            <span>{{ source.description }}</span>
            <small>{{ source.hint }}</small>
          </button>
        </div>
        <div class="json-strategy-wizard-secondary-actions">
          <a-button @click="openImportPicker">
            <template #icon><UploadOutlined /></template>
            导入 JSON
          </a-button>
          <a-button @click="openAdvancedStrategyEditor">
            <template #icon><AppstoreOutlined /></template>
            直接打开高级编辑
          </a-button>
        </div>
      </div>

      <div v-else-if="wizardStep === 2" class="json-strategy-wizard-context">
        <div class="json-strategy-wizard-context-copy">
          <span>当前来源</span>
          <strong>{{ wizardSourceLabel }}</strong>
          <p>{{ wizardSourceDescription }}</p>
        </div>
        <div v-if="wizardSource === 'refine'" class="json-strategy-wizard-refine-load">
          <a-input
            v-model:value="strategyFileBaseName"
            :status="fileNameError ? 'error' : ''"
            placeholder="填写已有 JSON 文件名后读取"
          >
            <template #addonAfter>.json</template>
          </a-input>
          <a-button
            :loading="loadingExisting"
            :disabled="Boolean(fileNameError)"
            @click="loadGeneratedStrategy()"
          >
            <template #icon><FolderOpenOutlined /></template>
            读取 BetterGI
          </a-button>
        </div>
        <div v-else-if="wizardSource === 'universal'" class="json-strategy-wizard-universal">
          <a-alert
            type="info"
            show-icon
            message="万能策略适合日常锄地、普通副本和非高压场景"
            description="它会替换当前草稿并覆盖现有动作；传奇 Boss 或特殊队伍建议使用角色面板生成。"
          />
          <a-popconfirm
            title="应用万能战斗策略？"
            :description="universalPresetConfirmText"
            ok-text="应用并覆盖"
            cancel-text="取消"
            @confirm="applyUniversalStrategy"
          >
            <a-button type="primary" :loading="universalLoading">
              <template #icon><ThunderboltOutlined /></template>
              应用万能策略
            </a-button>
          </a-popconfirm>
        </div>
        <a-button @click="wizardBackToSources" :disabled="aiGenerating">
          更换来源
        </a-button>
      </div>

      <div v-else class="json-strategy-wizard-draft-state">
        <div>
          <strong>{{ isDirty ? "草稿尚未保存" : "策略已保存" }}</strong>
          <span>{{ strategyFileName || "填写文件名后即可保存到 BetterGI" }}</span>
        </div>
        <a-button @click="wizardStep = 2">继续微调</a-button>
      </div>
    </section>

    <section v-if="advancedEditorVisible && !props.embedded" class="json-strategy-guided-start">
      <div class="json-strategy-guided-copy">
        <span class="json-strategy-guided-kicker">AI 战斗策略工作台</span>
        <h3>只要描述想怎么打，剩下的交给智能体</h3>
        <p>智能体会结合角色面板、技能机制和 BetterGI 运行规则规划轮转，自动检查条件、结束检测和特殊长轴。你不需要手写 JSON。</p>
      </div>
      <div class="json-strategy-guided-actions">
        <span>常用要求</span>
        <button
          v-for="item in guidedPromptItems"
          :key="item.label"
          type="button"
          class="json-strategy-guided-chip"
          @click="applyGuidedPrompt(item.prompt)"
        >
          {{ item.label }}
        </button>
      </div>
    </section>

    <section v-if="advancedEditorVisible && !props.embedded" class="json-strategy-flow-guide" aria-label="策略生成流程">
      <div v-for="item in strategyWorkflow" :key="item.step" class="json-strategy-flow-card">
        <span class="json-strategy-flow-step">{{ item.step }}</span>
        <div>
          <strong>{{ item.title }}</strong>
          <small>{{ item.detail }}</small>
        </div>
      </div>
    </section>

      <!-- 嵌入态把起稿和微调放在最上方，文件名与保存状态由工作台展示。 -->
      <section v-if="props.embedded" class="json-strategy-quick-bar">
        <a-input v-model:value="quickInstruction" :maxlength="6000" :placeholder="hasMeaningfulDraft ? '描述需要微调的地方，例如：缩短第一轮循环' : '一句话描述队伍和战斗目标'" @press-enter="startQuickGeneration(quickInstruction)" />
        <a-button type="primary" :loading="aiGenerating" :disabled="aiGenerating || !quickInstruction.trim()" @click="startQuickGeneration(quickInstruction)">{{ hasMeaningfulDraft ? '微调策略' : '一句话生成' }}</a-button>
        <a-button @click="openAIDrawer(hasMeaningfulDraft ? 'refine' : 'generate')">更多 AI 选项</a-button>
        <!-- 收起候选可继续核对差异，不会自动应用或要求重新生成。 -->
        <a-button v-if="pendingCandidate" size="small" @click="aiPreviewVisible = true">查看候选</a-button>
        <a-button type="link" size="small" @click="metaExpanded = !metaExpanded">
          {{ metaExpanded ? '收起设置' : strategyFileName ? '文件设置' : '填写文件名' }}
        </a-button>
      </section>
      <div v-if="advancedEditorVisible && (!props.embedded || metaExpanded)" class="json-strategy-meta">
      <label class="json-strategy-field">
        <span>JSON 文件名</span>
        <a-input
          v-model:value="strategyFileBaseName"
          :placeholder="aiRecommendedFileName || '例如：芙宁娜通用循环'"
        >
          <template #addonAfter>.json</template>
        </a-input>
        <small v-if="fileNameError" class="json-strategy-inline-error">{{ fileNameError }}</small>
        <small v-if="aiRecommendedFileName" class="json-strategy-file-recommendation">
          AI 推荐：<button type="button" @click="applyRecommendedFileName">{{ aiRecommendedFileName }}</button>
        </small>
      </label>
      <label class="json-strategy-field">
        <span>策略名称</span>
        <a-input
          v-model:value="strategyInfo.name"
          :maxlength="60"
          placeholder="例如：深境螺旋通用循环"
        />
      </label>
      <label class="json-strategy-field">
        <span>作者</span>
        <a-input
          v-model:value="strategyInfo.author"
          :maxlength="40"
          placeholder="填写作者或队伍名称"
        />
      </label>
      <label class="json-strategy-field json-strategy-description-field">
        <span>策略说明</span>
        <a-input
          v-model:value="strategyInfo.description"
          :maxlength="180"
          placeholder="可选：说明适用场景、队伍或运行注意事项"
        />
      </label>
        <div class="json-strategy-save-target">
          <span>保存位置</span>
          <code>BetterGI/User/AutoFight/{{ strategyFileName || "请先填写文件名" }}</code>
        </div>
      </div>

    <section v-if="advancedEditorVisible && !props.embedded" class="json-strategy-universal-preset">
      <div class="json-strategy-universal-copy">
        <ThunderboltOutlined />
        <div>
          <span>万能战斗策略</span>
          <small>{{ universalPresetSummary }}</small>
        </div>
      </div>
      <a-popconfirm
        title="应用万能战斗策略？"
        :description="universalPresetConfirmText"
        ok-text="应用并覆盖"
        cancel-text="取消"
        placement="bottomRight"
        @confirm="applyUniversalStrategy"
      >
        <a-button :loading="universalLoading">
          <template #icon><ThunderboltOutlined /></template>
          应用万能策略
        </a-button>
      </a-popconfirm>
    </section>

    <section
      v-if="!props.embedded && (advancedEditorVisible || (wizardStep === 2 && wizardSource !== 'universal'))"
      class="json-strategy-ai-agent"
    >
      <input
        ref="txtImportInputRef"
        class="json-strategy-file-input"
        type="file"
        accept=".txt,text/plain"
        @change="handleTxtImportFile"
      />
      <div class="json-strategy-ai-head">
        <div class="json-strategy-ai-title">
          <RobotOutlined />
          <div>
            <span>AI 策略智能体</span>
            <small>{{ aiPanelSubtitle }}</small>
          </div>
        </div>
        <!-- 将生成模式和思考等级放在同一组控件中，便于提交前一次性确认 AI 行为。 -->
        <div class="json-strategy-ai-head-controls">
          <div v-if="!advancedEditorVisible" class="json-strategy-wizard-current-source">
            <span>当前来源</span>
            <strong>{{ wizardSourceLabel }}</strong>
            <a-button type="link" size="small" @click="wizardBackToSources">更换</a-button>
          </div>
          <a-segmented
            v-else
            v-model:value="aiMode"
            :options="aiModeOptions"
          />
          <!-- 思考等级只影响本次 AI 请求，默认使用低等级以兼顾速度和结果质量。 -->
          <label class="json-strategy-thinking-control">
            <span>思考等级</span>
            <a-select
              v-model:value="thinkingLevel"
              class="json-strategy-thinking-select"
              :options="thinkingLevelOptions"
              aria-label="AI 思考等级"
            />
            <small>等级越高，推理更充分但耗时更长</small>
          </label>
        </div>
      </div>
      <div class="json-strategy-ai-research-strip">
        <span>配队分析框架</span>
        <strong>职责分工 · 充能闭环 · 增益窗口 · 反应顺序 · 生存兜底</strong>
        <small>先确认轮转能循环，再追求理论伤害；资料不确定时会写入风险提示。</small>
      </div>
      <div v-if="aiMode === 'convert'" class="json-strategy-ai-source">
        <div class="json-strategy-ai-source-actions">
          <a-button @click="openTxtImportPicker">
            <template #icon><UploadOutlined /></template>
            导入 TXT
          </a-button>
          <a-button :loading="txtSourceLoading" @click="loadGeneratedTxtSource">
            <template #icon><FolderOpenOutlined /></template>
            读取 BetterGI TXT
          </a-button>
        </div>
        <span :class="{ 'json-strategy-ai-source-error': txtSourceError }">
          {{ txtSourceError || txtSourceFileName || "手动粘贴" }}
        </span>
      </div>
      <GameTeamStrategyPanel
        :key="documentId"
        :context="props.strategyContext"
        v-if="aiMode === 'game-teams'"
        :moongazer-uid="props.moongazerUid"
        :thinking-level="thinkingLevel"
        :scenario="aiScenario"
        @update:scenario="aiScenario = $event"
        @candidate-ready="handleGameTeamCandidate"
        @generation-error="handleGameTeamError"
        @apply-strategy="handleGameTeamApply"
        @refresh-files="emit('refresh-files')"
      />
      <!-- 面板模式只从父页面传入的本地缓存选择 1 至 4 名角色，不在此处发起米游社请求。 -->
      <div v-else-if="aiMode === 'panel-generate'" class="json-strategy-panel-source">
        <!-- 展示选择数量和当前缓存状态，让用户在提交前知道缺少哪一项资料。 -->
        <div class="json-strategy-panel-source-head">
          <div>
            <strong>选择 1 至 4 名角色</strong>
            <small>AI 会读取本地面板、技能、武器和圣遗物资料；单人也可以生成专属长轴</small>
          </div>
          <a-tag :color="selectedCharacters.length >= 1 ? 'success' : 'warning'">
            {{ selectedCharacters.length }}/4
          </a-tag>
        </div>
        <!-- 角色必须来自 MysTool 当前已经加载的本地面板缓存。 -->
        <a-select
          v-model:value="selectedCharacters"
          class="json-strategy-panel-character-select"
          mode="multiple"
          show-search
          allow-clear
          :max-tag-count="4"
          :max-count="4"
          :disabled="!characterLoaded || characterLoading"
          :loading="characterLoading"
          :options="panelCharacterOptions"
          :filter-option="filterCharacterOption"
          @change="handlePanelCharacterSelection"
          :placeholder="props.dataSource === 'moongazer' ? '请先在上方切换到有效望月 UID 并刷新，再选择角色' : '请先加载面板，再选择 1 至 4 名不同角色'"
        />
          <a-alert
            v-if="pendingPrefillTeam && !panelCharacterOptions.length"
            class="json-strategy-panel-source-alert"
            type="info"
            show-icon
            :message="characterLoading ? '正在加载本地角色目录，推荐队伍会在加载完成后自动匹配' : '本地角色目录暂不可用，推荐队伍已保留；请加载面板后自动匹配'"
          />
          <a-alert
            v-if="panelSelectionError"
          class="json-strategy-panel-source-alert"
          type="warning"
          show-icon
          :message="panelSelectionError"
        />
        <!-- 摘要卡片只展示发送给后端的关键面板字段，避免用户误以为会上传原始响应。 -->
        <div v-if="selectedPanelSummaries.length" class="json-strategy-panel-summary-list">
          <div
            v-for="summary in selectedPanelSummaries"
            :key="summary.name"
            class="json-strategy-panel-summary"
          >
            <strong>{{ summary.name }}</strong>
            <span>{{ summary.element || "未知元素" }} · Lv.{{ summary.level || "-" }} · 命座 {{ summary.constellation }}</span>
            <span>天赋 A/E/Q：{{ summary.talents }}</span>
            <span>武器：{{ summary.weapon || "未记录" }} {{ summary.weaponLevel ? `Lv.${summary.weaponLevel}` : "" }} {{ summary.refinement || "" }}</span>
            <span>圣遗物评分：{{ summary.artifactScore }}</span>
          </div>
        </div>
      </div>
      <div v-if="aiMode !== 'game-teams'" class="json-strategy-ai-compose">
        <a-textarea
          v-if="aiMode === 'convert'"
          v-model:value="txtSource"
          :maxlength="MAX_TXT_SOURCE_BYTES"
          :auto-size="{ minRows: 5, maxRows: 12 }"
          :placeholder="aiPromptPlaceholder"
          @keydown.ctrl.enter.prevent="() => requestAIStrategy()"
        />
        <a-textarea
          v-else
          v-model:value="aiInstruction"
          :maxlength="6000"
          :auto-size="{ minRows: 2, maxRows: 6 }"
          :placeholder="aiPromptPlaceholder"
          @keydown.ctrl.enter.prevent="() => requestAIStrategy()"
        />
        <a-button
          type="primary"
          :loading="aiGenerating"
          :disabled="!canRequestAIStrategy"
          @click="() => requestAIStrategy()"
        >
          <template #icon><SendOutlined /></template>
          {{ aiSubmitLabel }}
        </a-button>
        <a-button v-if="aiGenerating" danger @click="cancelAIRequest">取消生成</a-button>
      </div>
      <AiImageGeneration v-if="aiGenerating" :active="aiGenerating" :options="{ compact: true, statusText: '正在思考并生成战斗策略...' }" />
      <a-alert v-if="aiRequestError" type="error" show-icon :message="aiRequestError.message">
        <!-- 诊断独立于草稿展示，错误响应没有候选时仍可查看详情。 -->
        <template #description>
          <div class="json-strategy-ai-retry-actions">
            <a-button v-if="aiMode !== 'game-teams' && lastAIPayload" size="small" @click="retryAIRequest">按原参数重试</a-button>
            <a-button v-if="aiMode !== 'game-teams' && lastAIPayload" size="small" @click="retryAIRequestFast">降档快速重试</a-button>
            <a-button v-if="failedDraft" size="small" @click="loadFailedDraft">载入草稿手动修正</a-button>
          </div>
          <ul v-if="aiRequestError.diagnostics.length" class="json-strategy-diagnostic-details"><li v-for="(item, index) in aiRequestError.diagnostics" :key="index">{{ diagnosticText(item) }}</li></ul>
          <details v-if="failedDraft"><summary>查看失败草稿 JSON</summary><pre class="json-strategy-failed-json">{{ failedDraftJSON }}</pre></details>
        </template>
      </a-alert>
    </section>

    <!-- 嵌入态 AI 面板使用同一份请求状态，避免复制后端调用和校验逻辑。 -->
    <a-drawer v-if="props.embedded || embeddedDrawerTab !== 'ai'" v-model:open="embeddedDrawerOpen" :title="embeddedDrawerTitle" placement="right" width="min(620px, 94vw)" root-class-name="json-strategy-embedded-drawer" destroy-on-close @close="handleEmbeddedDrawerClose">
        <input v-if="props.embedded" ref="txtImportInputRef" class="json-strategy-file-input" type="file" accept=".txt,text/plain" @change="handleTxtImportFile" />
      <section v-if="embeddedDrawerTab === 'ai'" class="json-strategy-embedded-ai">
        <div class="json-strategy-embedded-ai-head"><div><strong>AI 策略智能体</strong><small>{{ aiPanelSubtitle }}</small></div><a-segmented v-model:value="aiMode" :disabled="aiGenerating" :options="aiModeOptions" /></div>
        <label class="json-strategy-thinking-control"><span>思考等级</span><div class="json-strategy-reasoning-slider"><ReasoningEffortSlider :options="reasoningSliderOptions" /></div><small>低 · 平衡 · 高，等级越高推理更充分</small></label>
        <div v-if="aiMode === 'convert'" class="json-strategy-ai-source">
          <div class="json-strategy-ai-source-actions"><a-button @click="openTxtImportPicker"><UploadOutlined /> 导入 TXT</a-button><a-button :loading="txtSourceLoading" @click="loadGeneratedTxtSource"><FolderOpenOutlined /> 读取 BetterGI TXT</a-button></div>
          <span :class="{ 'json-strategy-ai-source-error': txtSourceError }">{{ txtSourceError || txtSourceFileName || '手动粘贴' }}</span>
        </div>
        <GameTeamStrategyPanel
          v-if="aiMode === 'game-teams'"
          :key="documentId"
          :context="props.strategyContext"
          :moongazer-uid="props.moongazerUid"
          :thinking-level="thinkingLevel"
          :scenario="aiScenario"
          @update:scenario="aiScenario = $event"
          @candidate-ready="handleGameTeamCandidate"
          @generation-error="handleGameTeamError"
          @apply-strategy="handleGameTeamApply"
          @refresh-files="emit('refresh-files')"
        />
        <template v-else>
        <div v-if="aiMode === 'panel-generate'" class="json-strategy-panel-source"><div class="json-strategy-panel-source-head"><div><strong>选择 1 至 4 名角色</strong><small>使用当前已加载的本地面板缓存生成策略</small></div><a-tag :color="selectedCharacters.length >= 1 ? 'success' : 'warning'">{{ selectedCharacters.length }}/4</a-tag></div><a-select v-model:value="selectedCharacters" mode="multiple" show-search allow-clear :max-tag-count="4" :max-count="4" :disabled="!characterLoaded || characterLoading" :loading="characterLoading" :options="panelCharacterOptions" :filter-option="filterCharacterOption" @change="handlePanelCharacterSelection" placeholder="选择 1 至 4 名角色" /><a-alert v-if="pendingPrefillTeam && !panelCharacterOptions.length" type="info" show-icon :message="characterLoading ? '正在加载本地角色目录，推荐队伍会在加载完成后自动匹配' : '本地角色目录暂不可用，推荐队伍已保留；请加载面板后自动匹配'" /><a-alert v-if="panelSelectionError" type="warning" show-icon :message="panelSelectionError" /></div>
        <div v-if="aiMode === 'generate' || aiMode === 'panel-generate'" class="json-strategy-scenario-control">
          <span>战斗场景</span>
          <a-radio-group v-model:value="aiScenario" size="small" button-style="solid">
            <a-radio-button v-for="option in aiScenarioOptions" :key="option.value" :value="option.value">{{ option.label }}</a-radio-button>
          </a-radio-group>
        </div>
        <a-textarea v-if="aiMode === 'convert'" v-model:value="txtSource" :maxlength="MAX_TXT_SOURCE_BYTES" :auto-size="{ minRows: 7, maxRows: 14 }" :placeholder="aiPromptPlaceholder" @keydown.ctrl.enter.prevent="() => requestAIStrategy()" />
        <a-textarea v-else v-model:value="aiInstruction" :maxlength="6000" :auto-size="{ minRows: 5, maxRows: 12 }" :placeholder="aiPromptPlaceholder" @keydown.ctrl.enter.prevent="() => requestAIStrategy()" />
        <div class="json-strategy-ai-submit-actions"><a-button v-if="aiGenerating" danger @click="() => cancelAIRequest()">取消生成</a-button><a-button type="primary" block :loading="aiGenerating" :disabled="!canRequestAIStrategy" @click="() => requestAIStrategy()"><SendOutlined /> {{ aiSubmitLabel }}</a-button></div>
        <AiImageGeneration v-if="aiGenerating" :active="aiGenerating" :options="{ compact: true, statusText: '正在思考并生成战斗策略...' }" />
        </template>
        <a-alert v-if="aiRequestError" type="error" show-icon :message="aiRequestError.message">
          <!-- 批量面板返回的本地校验错误也可以载入修复。 -->
          <template #description>
            <div class="json-strategy-ai-retry-actions">
              <a-button v-if="aiMode !== 'game-teams' && lastAIPayload" size="small" @click="retryAIRequest">按原参数重试</a-button>
              <a-button v-if="aiMode !== 'game-teams' && lastAIPayload" size="small" @click="retryAIRequestFast">降档快速重试</a-button>
              <a-button v-if="failedDraft" size="small" @click="loadFailedDraft">载入草稿手动修正</a-button>
            </div>
            <ul v-if="aiRequestError.diagnostics.length" class="json-strategy-diagnostic-details"><li v-for="(item, index) in aiRequestError.diagnostics" :key="index">{{ diagnosticText(item) }}</li></ul>
            <details v-if="failedDraft"><summary>查看失败草稿 JSON</summary><pre class="json-strategy-failed-json">{{ failedDraftJSON }}</pre></details>
          </template>
        </a-alert>
        <a-alert v-if="loadError" type="warning" show-icon :message="loadError" />
      </section>
      <!-- 检查与预览可以互相切换，有运行提示时同样能查看时间轴。 -->
      <a-segmented v-if="embeddedDrawerTab !== 'ai'" v-model:value="embeddedDrawerTab" :options="[{label:'检查结果', value:'diagnostics'}, {label:'执行预览', value:'preview'}]" />
      <section v-if="embeddedDrawerTab === 'preview'" class="json-strategy-embedded-preview">
        <div class="json-strategy-section-head"><div><span>执行顺序预览</span><small>{{ strategyActions.length }} 个动作 · {{ strategyCharacterNames.length }} 名角色</small></div><a-tag :color="strategyHasCheck ? 'success' : 'warning'">{{ strategyHasCheck ? '包含结束检测' : '建议补充 check' }}</a-tag></div>
        <CombatStrategyPreview :active="embeddedDrawerOpen" :strategy="strategyDocument" :rotation-steps="simpleTimelineSteps" :character-records="characterRecords" class="json-strategy-preview-host" />
      </section>
      <section v-else-if="embeddedDrawerTab === 'diagnostics'" class="json-strategy-embedded-diagnostics">
        <div class="json-strategy-section-head"><div><span>语法诊断</span><small>{{ validationErrors.length }} 个错误 · {{ compatibilityWarnings.length }} 条运行提示</small></div><a-tag :color="validationErrors.length ? 'error' : 'success'">{{ validationErrors.length ? '需要处理' : '可以保存' }}</a-tag></div>
        <a-alert v-if="!validationErrors.length && !compatibilityWarnings.length && !drawerDiagnostics.length" type="success" show-icon message="Info、Actions 与动作名称均有效，可以保存。" />
        <ul v-if="validationErrors.length" class="json-strategy-embedded-diagnostic-list"><li v-for="error in validationErrors" :key="error" class="error">{{ error }}</li></ul>
        <ul v-if="compatibilityWarnings.length" class="json-strategy-embedded-diagnostic-list"><li v-for="warning in compatibilityWarnings" :key="warning" class="warning">{{ warning }}</li></ul>
        <ul v-if="drawerDiagnostics.length" class="json-strategy-diagnostic-details"><li v-for="(item, index) in drawerDiagnostics" :key="index">{{ diagnosticText(item) }}</li></ul>
      </section>
    </a-drawer>

    <a-alert
      v-if="loadError"
      class="json-strategy-load-alert"
      type="warning"
      show-icon
      :message="loadError"
      closable
      @close="loadError = ''"
    />
    <!-- 版本冲突明确保留本地草稿，用户可从文件侧栏重新加载后合并。 -->
    <a-alert v-if="saveConflict" class="json-strategy-load-alert" type="error" show-icon :message="saveConflict" />
    <!-- 原始诊断和实时检查分别展示，修复时可核对服务端指出的字段。 -->
    <a-alert v-if="repairDiagnostics !== null" class="json-strategy-load-alert" :type="validationErrors.length ? 'warning' : 'success'" show-icon :message="validationErrors.length ? '失败草稿：通过实时执行校验后可保存' : '失败草稿已通过实时执行校验'">
      <template #description>
        <ul v-if="validationErrors.length" class="json-strategy-diagnostic-details"><li v-for="error in validationErrors" :key="error">{{ error }}</li></ul>
        <details v-if="repairDiagnostics.length"><summary>查看原始诊断</summary><ul class="json-strategy-diagnostic-details"><li v-for="(item, index) in repairDiagnostics" :key="index">{{ diagnosticText(item) }}</li></ul></details>
      </template>
    </a-alert>

    <div v-if="advancedEditorVisible" class="json-strategy-layout">
      <aside class="json-strategy-outline">
        <div class="json-strategy-section-head">
          <div>
            <span>动作节点</span>
            <small>每轮执行优先级最小且条件为真的动作</small>
          </div>
          <a-dropdown placement="bottomRight">
            <a-button type="primary" size="small"><PlusOutlined /> 添加动作 <ArrowDownOutlined /></a-button>
             <template #overlay><a-menu @click="handleAddActionMenuClick"><a-menu-item key="blank">空白动作</a-menu-item><a-menu-item key="character" :disabled="!templateCharacter">添加所选角色 Q / E</a-menu-item><a-menu-divider /><a-menu-item v-for="template in strategyTemplates" :key="`template:${template.key}`" :disabled="template.requiresCharacter && !templateCharacter">{{ template.label }}</a-menu-item></a-menu></template>
          </a-dropdown>
        </div>

        <div class="json-strategy-template-row">
          <a-select
            v-model:value="templateCharacter"
            show-search
            allow-clear
            placeholder="选择角色（用于插入 Q / E 模板）"
            :loading="charactersLoading"
            :options="characterOptions"
            :filter-option="filterCharacterOption"
          />
          <small>选择后可从“添加动作”菜单插入 Q / E 模板</small>
        </div>

        <div class="json-strategy-view-row">
          <a-segmented
            v-model:value="nodeViewMode"
            size="small"
            :options="nodeViewOptions"
          />
        </div>

        <div class="json-strategy-action-list">
          <a-empty
            v-if="!strategyActions.length"
            description="暂无动作节点"
          />
          <template v-if="nodeViewMode !== 'character'">
          <button
            v-for="(action, actionIndex) in displayActions"
            :key="action.id"
            type="button"
            class="json-strategy-action-item"
            :class="{
              'json-strategy-action-item--active': selectedActionId === action.id,
              'json-strategy-action-item--invalid': actionErrorCount(action) > 0,
            }"
            @click="selectAction(action.id)"
          >
            <span class="json-strategy-action-priority">{{ action.Index }}</span>
            <span class="json-strategy-action-copy">
              <strong>{{ action.Name || `动作 ${actionIndex + 1}` }}</strong>
              <small>
                {{ action.Character || "当前角色" }}
                <template v-if="action.MorePriorities.length">
                  · MP×{{ action.MorePriorities.length }}
                </template>
              </small>
            </span>
            <span class="json-strategy-action-method">
              {{ actionCommandCount(action.Action) }}
            </span>
            <template v-if="props.embedded">
              <span class="json-strategy-action-card-summary">{{ humanizeRotationTrigger(action.Condition?.Expression) }} · {{ splitActionCommands(action.Action).join(' · ') || '未填写指令' }}</span>
            </template>
          </button>
          </template>
          <!-- 角色视图只改变浏览顺序和折叠方式，不改变 Actions 的真实顺序。 -->
          <a-collapse v-else v-model:active-key="expandedCharacterGroups" ghost class="json-strategy-character-groups">
            <a-collapse-panel v-for="group in groupedDisplayActions" :key="group.character" :header="`${group.character} · ${group.actions.length} 个动作`">
              <button
                v-for="(action, actionIndex) in group.actions"
                :key="action.id"
                type="button"
                class="json-strategy-action-item json-strategy-action-card"
                :class="{
                  'json-strategy-action-item--active': selectedActionId === action.id,
                  'json-strategy-action-item--invalid': actionErrorCount(action) > 0,
                }"
                @click="selectAction(action.id)"
              >
                <span class="json-strategy-action-priority">{{ action.Index }}</span>
                <span class="json-strategy-action-copy"><strong>{{ action.Name || `动作 ${actionIndex + 1}` }}</strong><small>{{ action.Character || '当前角色' }} · {{ actionCommandCount(action.Action) }} 条指令</small><em>{{ humanizeRotationTrigger(action.Condition?.Expression) }}</em></span>
                <span class="json-strategy-action-method">{{ actionCommandCount(action.Action) }}</span>
                <span class="json-strategy-action-card-commands">{{ splitActionCommands(action.Action).join(' · ') || '未填写指令' }}</span>
              </button>
            </a-collapse-panel>
          </a-collapse>
        </div>

        <div v-if="activeAction" class="json-strategy-outline-tools">
          <a-tooltip
            :title="nodeViewMode === 'priority' ? '优先级视图下不可移动，请切回编辑顺序' : '上移节点'"
          >
            <a-button
              aria-label="上移节点"
              :disabled="nodeViewMode === 'priority' || activeActionIndex <= 0"
              @click="moveActiveAction(-1)"
            >
              <template #icon><ArrowUpOutlined /></template>
            </a-button>
          </a-tooltip>
          <a-tooltip
            :title="nodeViewMode === 'priority' ? '优先级视图下不可移动，请切回编辑顺序' : '下移节点'"
          >
            <a-button
              aria-label="下移节点"
              :disabled="
                nodeViewMode === 'priority' ||
                activeActionIndex >= strategyActions.length - 1
              "
              @click="moveActiveAction(1)"
            >
              <template #icon><ArrowDownOutlined /></template>
            </a-button>
          </a-tooltip>
          <a-tooltip title="复制节点">
            <a-button aria-label="复制节点" @click="duplicateActiveAction">
              <template #icon><CopyOutlined /></template>
            </a-button>
          </a-tooltip>
          <a-popconfirm
            title="确定删除当前动作节点吗？"
            ok-text="删除"
            cancel-text="取消"
            @confirm="removeActiveAction"
          >
            <a-tooltip title="删除节点">
              <a-button danger aria-label="删除节点">
                <template #icon><DeleteOutlined /></template>
              </a-button>
            </a-tooltip>
          </a-popconfirm>
        </div>
      </aside>

      <main class="json-strategy-editor">
        <a-tabs v-model:active-key="editorTab" class="json-strategy-tabs">
          <a-tab-pane key="action" tab="动作配置">
            <a-empty
              v-if="!activeAction"
              description="从左侧选择或新增动作节点"
            />
            <div v-else class="json-strategy-action-form">
              <div class="json-strategy-form-grid">
                <label class="json-strategy-field">
                  <span>动作名称</span>
                  <a-input
                    v-model:value="activeAction.Name"
                    :maxlength="60"
                    placeholder="用于日志与 since/count 引用"
                    :status="activeActionNameErrors.length ? 'error' : ''"
                  />
                  <small
                    v-if="activeActionNameErrors.length"
                    class="json-strategy-inline-error"
                  >
                    {{ activeActionNameErrors[0] }}
                  </small>
                </label>
                <label class="json-strategy-field">
                  <span>执行角色</span>
                  <a-select
                    v-model:value="activeAction.Character"
                    show-search
                    allow-clear
                    placeholder="留空时使用当前角色"
                    :options="characterOptions"
                    :filter-option="filterCharacterOption"
                  />
                  <small
                    v-if="activeActionCharacterErrors.length"
                    class="json-strategy-inline-error"
                  >
                    {{ activeActionCharacterErrors[0] }}
                  </small>
                </label>
                <label class="json-strategy-field json-strategy-priority-field">
                  <span>优先级</span>
                  <a-input-number
                    v-model:value="activeAction.Index"
                    :precision="0"
                    :step="10"
                  />
                </label>
                <label class="json-strategy-switch-field">
                  <span>
                    确保 E 施放
                    <a-tooltip title="动作执行后由 BetterGI 检查 E 是否进入冷却，具体重试次数由运行时版本决定">
                      <QuestionCircleOutlined />
                    </a-tooltip>
                  </span>
                  <a-switch v-model:checked="activeAction.EnsureCast" />
                </label>
                <label class="json-strategy-switch-field">
                  <span>
                    红箭头瞄准
                    <a-tooltip title="保留 BetterGI 的 redArrowAim 字段，适用于需要红箭头瞄准辅助的动作">
                      <QuestionCircleOutlined />
                    </a-tooltip>
                  </span>
                  <a-switch v-model:checked="activeAction.redArrowAim" />
                </label>
              </div>

              <section class="json-strategy-condition-builder">
                <div class="json-strategy-editor-title">
                  <div>
                    <span>触发条件</span>
                    <small>表达式为真时进入候选，同轮只执行首个命中的动作</small>
                  </div>
                </div>
                <a-input
                  v-model:value="activeAction.Condition.Expression"
                  class="json-strategy-code-input"
                  placeholder="例如：q-ready() && since() > 12"
                  :status="activeActionConditionErrors.length ? 'error' : ''"
                />
                <p
                  v-if="activeActionConditionErrors.length"
                  class="json-strategy-inline-error"
                >
                  {{ activeActionConditionErrors[0] }}
                </p>
                <p
                  v-if="activeActionConditionWarnings.length"
                  class="json-strategy-inline-warning"
                >
                  {{ activeActionConditionWarnings[0] }}
                </p>
                <div class="json-strategy-token-row">
                  <button
                    v-for="func in conditionFunctions"
                    :key="func.name"
                    type="button"
                    class="json-strategy-token"
                    :class="{ 'json-strategy-token--modern': func.version !== '0.62.2' }"
                    @click="appendConditionToken(func.name)"
                  >
                    <a-tooltip placement="top">
                      <template #title>
                        <div class="json-strategy-token-tip">
                          <strong>{{ func.label }} · {{ func.name }}</strong>
                          <span>{{ func.description }}</span>
                          <span>参数：{{ func.args }}</span>
                          <span>示例：<code>{{ func.example }}</code></span>
                          <span :class="{ 'json-strategy-token-tip-modern': func.version !== '0.62.2' }">
                            需要 BetterGI {{ func.version }}+
                          </span>
                        </div>
                      </template>
                      <span>{{ func.label }}</span>
                    </a-tooltip>
                  </button>
                  <span class="json-strategy-token-divider"></span>
                  <button
                    v-for="token in conditionOperatorTokens"
                    :key="token"
                    type="button"
                    class="json-strategy-token json-strategy-token--operator"
                    @click="appendConditionToken(token)"
                  >
                    <code>{{ token }}</code>
                  </button>
                  <button
                    type="button"
                    class="json-strategy-token json-strategy-token--clear"
                    @click="clearConditionExpression"
                  >
                    重置
                  </button>
                </div>
                <div class="json-strategy-preset-list">
                  <a-tooltip
                    v-for="preset in conditionPresets"
                    :key="preset.expression"
                    :title="preset.description"
                  >
                    <button
                      type="button"
                      class="json-strategy-preset"
                      @click="applyConditionPreset(preset.expression)"
                    >
                      <span>{{ preset.label }}</span>
                      <code>{{ preset.expression }}</code>
                    </button>
                  </a-tooltip>
                </div>
                <!-- 使用已有动作名下拉生成可校验的 since/count 衔接条件。 -->
                <div class="json-strategy-action-reference">
                  <span>引用已有动作名</span>
                  <a-select
                    v-model:value="conditionActionReference"
                    allow-clear
                    size="small"
                    class="json-strategy-action-reference-select"
                    :options="actionNameOptions"
                    placeholder="选择动作，自动插入 since(动作名)"
                    @change="insertActionReference"
                  />
                  <small>用于避免手打动作名；插入后可继续组合 <code>&gt; 5</code>、<code>count(...)</code> 等条件。</small>
                </div>
              </section>

              <section class="json-strategy-command-builder">
                <div class="json-strategy-editor-title">
                  <div>
                    <span>动作指令</span>
                    <small>点击动作库追加，执行顺序从左到右</small>
                  </div>
                  <div class="json-strategy-command-head-actions">
                    <a-tooltip title="末尾追加结束检测指令 check">
                      <a-button
                        size="small"
                        :disabled="activeActionHasCheck"
                        @click="appendCheckToActiveAction"
                      >
                        <template #icon><CheckOutlined /></template>
                        追加 check
                      </a-button>
                    </a-tooltip>
                    <strong>{{ activeActionCommands.length }} 条</strong>
                  </div>
                </div>

                <div class="json-strategy-command-chips">
                  <a-empty
                    v-if="!activeActionCommands.length"
                    description="从下方动作库添加指令"
                  />
                  <a-tag
                    v-for="(command, commandIndex) in activeActionCommands"
                    :key="`${commandIndex}-${command}`"
                    closable
                    class="json-strategy-command-chip"
                    :class="{
                      'json-strategy-command-chip--invalid': isCommandInvalid(command),
                      'json-strategy-command-chip--dragging': commandDragIndex === commandIndex,
                    }"
                    draggable="true"
                    @dragstart="handleCommandDragStart(commandIndex, $event)"
                    @dragover.prevent
                    @drop.prevent="handleCommandDrop(commandIndex)"
                    @close.prevent="removeActionCommand(commandIndex)"
                  >
                    <span>{{ commandIndex + 1 }}</span>
            <span
              class="json-strategy-command-chip-text"
              role="button"
              tabindex="0"
              title="点击编辑，拖拽调整顺序"
              @click="openCommandEdit(commandIndex)"
              @keydown.enter.prevent="openCommandEdit(commandIndex)"
              @keydown.space.prevent="openCommandEdit(commandIndex)"
            >
                      {{ command }}
                    </span>
                  </a-tag>
                </div>

                <div v-if="commandEdit.visible" class="json-strategy-command-edit">
                  <a-input
                    v-model:value="commandEdit.value"
                    size="small"
                    class="json-strategy-code-input"
                    placeholder="编辑指令，例如 attack(2)"
                    :status="commandEditError ? 'error' : ''"
                    @keydown.enter.prevent="confirmCommandEdit"
                  />
                  <a-button
                    size="small"
                    type="primary"
                    :disabled="Boolean(commandEditError)"
                    @click="confirmCommandEdit"
                  >
                    应用指令
                  </a-button>
                  <a-button
                    size="small"
                    aria-label="左移指令"
                    :disabled="commandEdit.index <= 0"
                    @click="moveCommand(commandEdit.index, commandEdit.index - 1)"
                  >
                    <template #icon><ArrowLeftOutlined /></template>
                  </a-button>
                  <a-button
                    size="small"
                    aria-label="右移指令"
                    :disabled="commandEdit.index >= activeActionCommands.length - 1"
                    @click="moveCommand(commandEdit.index, commandEdit.index + 1)"
                  >
                    <template #icon><ArrowRightOutlined /></template>
                  </a-button>
                  <a-button
                    size="small"
                    danger
                    aria-label="删除指令"
                    @click="removeActionCommand(commandEdit.index); closeCommandEdit()"
                  >
                    <template #icon><DeleteOutlined /></template>
                  </a-button>
                  <a-button size="small" @click="closeCommandEdit">收起</a-button>
                </div>
                <!-- 选中带秒数参数的指令后提供 0.1 秒步进，减少手工改小数的成本。 -->
                <div v-if="durationCommandTarget" class="json-strategy-duration-tuner">
                  <span>时长快捷微调：<code>{{ durationCommandTarget.command }}</code></span>
                  <a-button size="small" @click="adjustCommandDuration(-0.1)">-0.1s</a-button>
                  <a-button size="small" @click="adjustCommandDuration(0.1)">+0.1s</a-button>
                </div>
                <p
                  v-if="commandEdit.visible && commandEditError"
                  class="json-strategy-inline-error"
                >
                  {{ commandEditError }}
                </p>

                <a-tabs
                  v-model:active-key="actionLibraryTab"
                  size="small"
                  class="json-strategy-library-tabs"
                >
                  <a-tab-pane
                    v-for="group in actionGroups"
                    :key="group.key"
                    :tab="group.label"
                  >
                    <div class="json-strategy-action-library">
                      <a-tooltip
                        v-for="action in group.actions"
                        :key="`${action.category}-${action.method}`"
                        placement="top"
                      >
                        <template #title>
                          {{ action.description }}
                          <br />示例：{{ action.examples.join("、") }}
                        </template>
                        <button
                          type="button"
                          class="json-strategy-library-action"
                          @click="appendActionCommand(action.insertText)"
                        >
                          <strong>{{ action.name }}</strong>
                          <code>{{ action.method }}</code>
                        </button>
                      </a-tooltip>
                    </div>
                  </a-tab-pane>
                </a-tabs>

                <label class="json-strategy-field">
                  <span>指令源码</span>
                  <a-textarea
                    v-model:value="activeAction.Action"
                    class="json-strategy-code-textarea"
                    :auto-size="{ minRows: 2, maxRows: 5 }"
                    placeholder="e,wait(0.3),q"
                  />
                  <small
                    v-if="activeActionCommandErrors.length"
                    class="json-strategy-inline-error"
                  >
                    {{ activeActionCommandErrors[0] }}
                  </small>
                </label>
              </section>

              <section class="json-strategy-more-priority">
                <div class="json-strategy-editor-title">
                  <div>
                    <span>额外优先级</span>
                    <small>让同一动作在另一组条件下出现在不同优先级</small>
                  </div>
                  <a-button size="small" @click="addMorePriority">
                    <template #icon><PlusOutlined /></template>
                    添加
                  </a-button>
                </div>
                <a-empty
                  v-if="!activeAction.MorePriorities.length"
                  description="当前动作没有额外优先级"
                />
                <div
                  v-for="(item, priorityIndex) in activeAction.MorePriorities"
                  :key="item.id"
                  class="json-strategy-priority-row"
                >
                  <a-input
                    v-model:value="item.Expression"
                    class="json-strategy-code-input"
                    placeholder="触发条件"
                  />
                  <a-input-number
                    v-model:value="item.Priority"
                    :precision="0"
                    :step="10"
                    aria-label="额外优先级"
                  />
                  <a-tooltip title="删除额外优先级">
                    <a-button
                      danger
                      aria-label="删除额外优先级"
                      @click="removeMorePriority(priorityIndex)"
                    >
                      <template #icon><DeleteOutlined /></template>
                    </a-button>
                  </a-tooltip>
                </div>
              </section>
            </div>
          </a-tab-pane>

          <a-tab-pane key="pre-actions" tab="战前动作">
            <div class="json-strategy-tab-panel">
              <div class="json-strategy-editor-title">
                <div>
                  <span>PreActions</span>
                  <small>每场战斗主循环开始前按顺序执行</small>
                </div>
                <a-button size="small" @click="addPreAction">
                  <template #icon><PlusOutlined /></template>
                  添加
                </a-button>
              </div>
              <a-empty
                v-if="!preActions.length"
                description="暂无战前动作"
              />
              <div
                v-for="(item, index) in preActions"
                :key="item.id"
                class="json-strategy-pre-action-row"
              >
                <span>{{ index + 1 }}</span>
                <a-input
                  v-model:value="item.value"
                  class="json-strategy-code-input"
                  placeholder="角色名 e,wait(0.3),q"
                />
                <small v-if="preActionErrors[index]" class="json-strategy-inline-error">
                  {{ preActionErrors[index] }}
                </small>
                <a-tooltip title="删除战前动作">
                  <a-button danger aria-label="删除战前动作" @click="removePreAction(index)">
                    <template #icon><DeleteOutlined /></template>
                  </a-button>
                </a-tooltip>
              </div>
            </div>
          </a-tab-pane>

          <a-tab-pane key="config" tab="自定义配置">
            <div class="json-strategy-tab-panel">
              <div class="json-strategy-editor-title">
                <div>
                  <span>Info.Config</span>
                  <small>值支持字符串、数字、布尔值、数组或对象</small>
                </div>
                <a-button size="small" @click="addConfigItem">
                  <template #icon><PlusOutlined /></template>
                  添加
                </a-button>
              </div>
              <a-empty
                v-if="!configItems.length"
                description="暂无自定义配置"
              />
              <div
                v-for="(item, index) in configItems"
                :key="item.id"
                class="json-strategy-config-row"
              >
                <a-input v-model:value="item.key" placeholder="配置键" />
                <a-input
                  v-model:value="item.value"
                  class="json-strategy-code-input"
                  placeholder='配置值，例如 true、12、["a"]'
                />
                <a-tooltip title="删除配置">
                  <a-button danger aria-label="删除配置" @click="removeConfigItem(index)">
                    <template #icon><DeleteOutlined /></template>
                  </a-button>
                </a-tooltip>
              </div>
            </div>
          </a-tab-pane>
        </a-tabs>
      </main>

      <aside v-show="!props.embedded" class="json-strategy-preview">
        <div class="json-strategy-section-head">
          <div>
            <span>实时 JSON</span>
            <small>{{ jsonLineCount }} 行</small>
          </div>
          <a-tooltip title="复制 JSON">
            <a-button size="small" aria-label="复制 JSON" @click="copyJSONContent">
              <template #icon><CopyOutlined /></template>
            </a-button>
          </a-tooltip>
        </div>
        <pre><code>{{ jsonContent }}</code></pre>
        <div class="json-strategy-validation">
          <div class="json-strategy-validation-head">
            <CheckCircleOutlined v-if="!validationErrors.length && !compatibilityWarnings.length" />
            <WarningOutlined v-else />
            <span>{{ validationErrors.length ? "校验结果" : compatibilityWarnings.length ? "运行提示" : "可以保存" }}</span>
          </div>
          <p v-if="!validationErrors.length && !compatibilityWarnings.length">
             Info、Actions 与动作名称均有效，并兼容 BetterGI 0.62+；使用新版条件函数时请按上方版本提醒确认 0.63.1+。
          </p>
          <ul v-if="validationErrors.length">
            <li v-for="error in validationErrors" :key="error">{{ error }}</li>
          </ul>
          <ul v-if="compatibilityWarnings.length" class="json-strategy-compatibility-warnings">
            <li v-for="warning in compatibilityWarnings" :key="warning">{{ warning }}</li>
          </ul>
        </div>
      </aside>
    </div>

    <section v-else-if="!props.embedded && wizardStep >= 3" class="json-strategy-simple-result">
      <div class="json-strategy-simple-head">
        <div>
          <span class="json-strategy-guided-kicker">当前策略概览</span>
          <h3>{{ strategyInfo.name || "尚未命名策略" }}</h3>
          <p v-if="aiCandidate?.summary">{{ aiCandidate.summary }}</p>
          <p v-else>用上方 AI 面板生成或微调策略，应用后可以直接保存到 BetterGI。</p>
          <div class="json-strategy-overview-facts">
            <a-tag color="pink">{{ strategyActions.length }} 个动作</a-tag>
            <a-tag color="purple">{{ strategyCharacterNames.length }} 名角色</a-tag>
            <a-tag :color="strategyHasCheck ? 'green' : 'orange'">
              {{ strategyHasCheck ? "包含结束检测" : "建议补充结束检测" }}
            </a-tag>
            <a-tag v-if="preActions.length" color="purple">战前动作 {{ preActions.length }} 条</a-tag>
          </div>
          <p class="json-strategy-overview-summary">{{ strategyOverviewText }}</p>
          <div v-if="strategyOverviewHighlights.length" class="json-strategy-overview-highlights">
            <span v-for="item in strategyOverviewHighlights" :key="item">{{ item }}</span>
          </div>
        </div>
        <div class="json-strategy-simple-actions">
          <a-tag :color="validationErrors.length ? 'error' : 'success'">
            {{ validationErrors.length ? `${validationErrors.length} 项需要处理` : "可以保存" }}
          </a-tag>
        </div>
      </div>
      <section class="json-strategy-simple-save">
        <div class="json-strategy-simple-save-fields">
          <label class="json-strategy-field">
            <span>保存文件名</span>
            <a-input
              v-model:value="strategyFileBaseName"
              :status="fileNameError ? 'error' : ''"
              :placeholder="aiRecommendedFileName || '例如：芙宁娜通用循环'"
            >
              <template #addonAfter>.json</template>
            </a-input>
            <small v-if="fileNameError" class="json-strategy-inline-error">{{ fileNameError }}</small>
            <small v-else>保存到 BetterGI/User/AutoFight/{{ strategyFileName || "待填写文件名" }}</small>
          </label>
          <label class="json-strategy-field">
            <span>策略名称</span>
            <a-input
              v-model:value="strategyInfo.name"
              :maxlength="60"
              placeholder="例如：深境螺旋通用循环"
            />
          </label>
          <label class="json-strategy-field json-strategy-description-field">
            <span>策略说明（可选）</span>
            <a-input
              v-model:value="strategyInfo.description"
              :maxlength="180"
              placeholder="说明适用场景、队伍或运行注意事项"
            />
          </label>
        </div>
        <div class="json-strategy-simple-save-actions">
          <a-button @click="openAdvancedStrategyEditor">
            <template #icon><AppstoreOutlined /></template>
            需要精细调整？
          </a-button>
          <a-popconfirm
            title="确认保存到 BetterGI？"
            :description="`将写入 BetterGI/User/AutoFight/${strategyFileName || '当前文件'}；若同名文件已存在，将覆盖原文件。`"
            ok-text="确认保存"
            cancel-text="返回检查"
            @confirm="saveStrategy"
          >
            <a-button
              type="primary"
              :loading="saving"
              :disabled="!canSave"
            >
              <template #icon><SaveOutlined /></template>
              确认保存到 BetterGI
            </a-button>
          </a-popconfirm>
        </div>
      </section>
      <!-- 简洁模式把不会阻止保存的运行提示放在确认按钮附近，避免用户只看到结构校验结果。 -->
      <a-alert
        v-if="compatibilityWarnings.length"
        type="warning"
        show-icon
        message="保存前请确认运行提示"
      >
        <template #description>
          <ul class="json-strategy-simple-warning-list">
            <li v-for="warning in compatibilityWarnings" :key="warning">{{ warning }}</li>
          </ul>
        </template>
      </a-alert>
      <a-alert
        v-if="validationErrors.length"
        type="warning"
        show-icon
        message="智能体还没有生成可保存的完整策略"
        description="继续在上方用自然语言补充要求，或打开“详细编排”查看具体问题。"
      />
      <div v-if="strategyActions.length" class="json-strategy-simple-timeline">
        <article
          v-for="(step, index) in simpleTimelineSteps"
          :key="`${step.actionName || 'action'}-${step.order}-${index}`"
          class="json-strategy-simple-step"
        >
          <span class="json-strategy-simple-order">{{ index + 1 }}</span>
          <div>
            <strong>{{ step.actionName || `动作 ${index + 1}` }}</strong>
            <span>{{ step.character || "当前出战角色" }}</span>
            <p>{{ step.summary }}</p>
            <small v-if="rotationEffectText(step)" class="json-strategy-simple-detail">
              <b>效果：</b>{{ rotationEffectText(step) }}
            </small>
            <small v-if="rotationHandoffText(step)" class="json-strategy-simple-detail">
              <b>衔接：</b>{{ rotationHandoffText(step) }}
            </small>
          </div>
        </article>
      </div>
      <!-- 简洁模式继续展示可播放的近似战斗时序，动作编辑后会自动重新计算。 -->
      <CombatStrategyPreview
        v-if="strategyActions.length"
        :strategy="strategyDocument"
        :rotation-steps="simpleTimelineSteps"
        :character-records="characterRecords"
        class="json-strategy-preview-host"
      />
      <a-empty v-else description="还没有策略动作，先告诉 AI 你的队伍和战斗目标" />
      <div v-if="aiStrategyAssessment" class="json-strategy-simple-assessment">
        <strong>智能体的运行结论</strong>
        <p>{{ aiRotationSummary || aiStrategyAssessment.cycleSummary }}</p>
        <span v-if="aiStrategyAssessment.cycleRisks?.length">{{ aiStrategyAssessment.cycleRisks[0] }}</span>
      </div>
    </section>

    <!-- 长策略只滚动预览正文，保留标题和应用按钮。 -->
    <a-modal v-model:open="aiPreviewVisible"
      wrap-class-name="json-strategy-ai-preview-modal"
      centered
      :title="aiCandidate?.needsClarification ? 'AI 需要补充信息' : 'AI 策略预览'"
      width="920px"
      :ok-text="advancedEditorVisible ? '应用到编辑器' : '确认候选'"
      cancel-text="继续编辑要求"
      :ok-button-props="{ disabled: !aiCandidate?.strategy }"
      @ok="applyAIStrategy"
    >
      <div v-if="aiCandidate" class="json-strategy-ai-preview">
        <!-- 候选只进入预览态，只有点击应用后才会成为草稿，保存按钮也不会直接写入 BetterGI。 -->
         <a-alert
           type="info"
           show-icon
           message="AI 候选：尚未应用到草稿，也尚未写入 BetterGI"
         />
         <a-tabs v-model:active-key="aiPreviewTab" class="json-strategy-ai-preview-tabs">
           <a-tab-pane key="conclusion" tab="运行结论" />
           <a-tab-pane key="diff" tab="结构 diff" />
           <a-tab-pane key="json" tab="完整 JSON" />
         </a-tabs>
         <div v-if="aiPreviewTab === 'conclusion'">
         <div class="json-strategy-ai-result-head">
          <a-tag color="cyan">{{ aiCandidateModeLabel }}</a-tag>
          <a-tag v-if="aiCandidate.needsClarification" color="orange">等待补充</a-tag>
          <a-tag v-else color="pink">{{ aiCandidate.strategy?.Actions?.length || 0 }} 个动作</a-tag>
          <span v-if="aiRecommendedFileName" class="json-strategy-ai-file-recommendation">
            文件名推荐：{{ aiRecommendedFileName }}.json
          </span>
        </div>
        <!-- AI 策略只向用户展示战斗结论，不展示 JSON 语法和动作编排细节。 -->
        <section v-if="aiStrategyAssessment || aiRotationSteps.length" class="json-strategy-ai-assessment">
          <!-- 以用户实际看到的先后顺序展示动作，让结果回答“运行时会干什么”。 -->
          <section class="json-strategy-ai-assessment-card json-strategy-ai-rotation-card">
            <div class="json-strategy-ai-assessment-head">
              <div>
                <strong>出招顺序和原因</strong>
                <small>按策略优先路径说明每一步如何承接下一位角色</small>
              </div>
            </div>
            <p v-if="aiRotationSummary">{{ aiRotationSummary }}</p>
            <ol v-if="aiRotationSteps.length" class="json-strategy-ai-rotation-list">
              <li
                v-for="step in aiRotationSteps"
                :key="`${step.order}-${step.actionName}-${step.character}`"
                class="json-strategy-ai-rotation-item"
              >
                <span class="json-strategy-ai-rotation-order">{{ step.order }}</span>
                <div class="json-strategy-ai-rotation-copy">
                  <div class="json-strategy-ai-rotation-title">
                    <strong>{{ step.character || "当前角色" }}</strong>
                  </div>
                  <!-- 只展示服务端整理后的简短摘要，隐藏 BetterGI 条件和动作字段。 -->
                  <p class="json-strategy-ai-rotation-summary">{{ step.summary }}</p>
                  <p v-if="rotationEffectText(step)" class="json-strategy-ai-rotation-detail">
                    <b>效果：</b>{{ rotationEffectText(step) }}
                  </p>
                  <p v-if="rotationEquipmentText(step)" class="json-strategy-ai-rotation-detail">
                    <b>武器/装备：</b>{{ rotationEquipmentText(step) }}
                  </p>
                  <p v-if="rotationHandoffText(step)" class="json-strategy-ai-rotation-detail">
                    <b>角色衔接：</b>{{ rotationHandoffText(step) }}
                  </p>
                </div>
              </li>
            </ol>
            <p v-else class="json-strategy-ai-assessment-muted">当前策略暂未生成可读的出招顺序，请继续编辑要求后重试。</p>
            <!-- AI 候选在应用前即可播放，帮助用户确认出场顺序、动作时长和参考 CD。 -->
            <CombatStrategyPreview
              v-if="aiCandidate?.strategy?.Actions?.length"
              :active="aiPreviewVisible"
              :strategy="aiCandidate.strategy"
              :rotation-steps="aiRotationSteps"
              :character-records="characterRecords"
              class="json-strategy-preview-host"
            />
          </section>
          <section v-if="aiStrategyAssessment" class="json-strategy-ai-assessment-card json-strategy-ai-cycle-card">
            <div class="json-strategy-ai-assessment-head">
              <div>
                <strong>循环结论</strong>
                <small>根据所选角色的动作、能量和特殊轮转检查</small>
              </div>
              <a-tag :color="aiCycleStatusColor">{{ aiCycleStatusLabel }}</a-tag>
            </div>
            <p v-if="aiStrategyAssessment.cycleSummary">{{ aiStrategyAssessment.cycleSummary }}</p>
            <ul v-if="aiStrategyAssessment.cycleRisks.length" class="json-strategy-ai-assessment-list">
              <li v-for="risk in aiStrategyAssessment.cycleRisks" :key="risk">{{ risk }}</li>
            </ul>
            <p v-else class="json-strategy-ai-assessment-ok">暂未发现会阻断循环的已知问题。</p>
          </section>

          <section v-if="aiStrategyAssessment" class="json-strategy-ai-assessment-card">
            <div class="json-strategy-ai-assessment-head">
              <div>
                <strong>反应组合</strong>
                <small>队伍元素共鸣与技能可以触发的反应</small>
              </div>
            </div>
            <div v-if="aiStrategyAssessment.reactionSummary.length" class="json-strategy-ai-assessment-lines">
              <p v-for="reaction in aiStrategyAssessment.reactionSummary" :key="reaction">{{ reaction }}</p>
            </div>
            <div v-if="aiTeamAnalysis?.reactionTags?.length" class="json-strategy-ai-team-tags">
              <a-tag v-for="tag in aiTeamAnalysis.reactionTags" :key="tag" color="purple">{{ tag }}</a-tag>
            </div>
            <p v-if="!aiStrategyAssessment.reactionSummary.length && !aiTeamAnalysis?.reactionTags?.length" class="json-strategy-ai-assessment-muted">
              当前队伍没有可确认的反应说明。
            </p>
          </section>

        </section>
        <p v-else>{{ aiCandidate.summary }}</p>
        <!-- 非面板模式保留队伍摘要，面板模式已经在上方的反应组合中展示。 -->
        <section v-if="!aiStrategyAssessment && aiTeamAnalysis" class="json-strategy-ai-team-analysis">
          <div class="json-strategy-ai-team-head">
            <strong>队伍组合分析</strong>
            <span>{{ teamElementSummary }}</span>
          </div>
          <div v-if="aiTeamAnalysis.bonuses?.length" class="json-strategy-ai-team-lines">
            <span v-for="bonus in aiTeamAnalysis.bonuses" :key="bonus">{{ bonus }}</span>
          </div>
          <div v-if="aiTeamAnalysis.reactionTags?.length" class="json-strategy-ai-team-tags">
            <a-tag v-for="tag in aiTeamAnalysis.reactionTags" :key="tag" color="purple">{{ tag }}</a-tag>
          </div>
          <ul v-if="aiTeamAnalysis.specialHints?.length" class="json-strategy-ai-team-hints">
            <li v-for="hint in aiTeamAnalysis.specialHints" :key="hint">{{ hint }}</li>
          </ul>
          <small v-for="note in aiTeamAnalysis.notes || []" :key="note">{{ note }}</small>
        </section>
        <!-- 逐动作设计说明继续兼容后端协议，但不在预览弹窗中展示。 -->
        <div v-if="!aiStrategyAssessment && aiCharacterMappings.length" class="json-strategy-ai-mappings">
          <span>角色别名映射</span>
          <a-tag v-for="[source, target] in aiCharacterMappings" :key="source" color="magenta">
            {{ source }} → {{ target }}
          </a-tag>
        </div>
        <a-alert
          v-if="!aiStrategyAssessment && aiDiff?.candidateMissingCheck"
          type="warning"
          show-icon
          message="候选策略缺少可执行的 check 指令，BetterGI 主循环不会在敌人死亡后自动停止"
        />
        <a-alert
          v-if="aiCandidate.needsClarification"
          type="info"
          show-icon
          message="请补充策略信息"
          :description="aiCandidate.clarification"
        />
        <a-alert
          v-if="aiCandidate.warnings?.length"
          type="warning"
          show-icon
          message="需要确认"
        >
          <template #description>
            <ul>
              <li v-for="warning in aiCandidate.warnings" :key="warning">{{ warning }}</li>
            </ul>
          </template>
        </a-alert>
         <!-- 候选 JSON 继续保存在编辑器内部，用户确认后通过应用按钮写入编辑器。 -->
         </div>
         <section v-else-if="aiPreviewTab === 'diff'" class="json-strategy-ai-diff json-strategy-ai-diff-tab">
           <div v-if="aiDiff" class="json-strategy-ai-diff-content">
             <div class="json-strategy-ai-diff-head">
               <span>与当前编辑器对比</span>
               <a-tag v-if="aiDiff.added.length" color="success">新增 {{ aiDiff.added.length }}</a-tag>
               <a-tag v-if="aiDiff.removed.length" color="error">移除 {{ aiDiff.removed.length }}</a-tag>
               <a-tag v-if="aiDiff.changed.length" color="warning">修改 {{ aiDiff.changed.length }}</a-tag>
             </div>
              <a-alert v-if="aiDiff.candidateMissingCheck" type="warning" show-icon message="候选策略缺少可执行的 check 指令" />
               <ul v-if="aiDiff.info.length || aiDiff.orderChanged" class="json-strategy-ai-diff-info"><li v-for="item in aiDiff.info" :key="item.key">{{ item.text }}</li><li v-if="aiDiff.orderChanged">已有动作的相对顺序发生变化</li></ul>
             <a-alert v-if="aiDiff.identical" type="info" show-icon message="候选策略与当前编辑器内容一致" />
             <a-checkbox-group v-model:value="aiSelectedDiffKeys" class="json-strategy-ai-diff-selection" :options="aiDiffSelectionOptions" />
             <ul>
               <li v-for="action in aiDiff.added" :key="`tab-add-${action.__diffKey}`"><em>新增</em><strong>{{ action.Name }}</strong><code>{{ action.Action }}</code></li>
               <li v-for="action in aiDiff.changed" :key="`tab-change-${action.__diffKey}`"><em>修改</em><strong>{{ action.Name }}</strong><code>{{ action.Action }}</code></li>
               <li v-for="action in aiDiff.removed" :key="`tab-remove-${action.__diffKey}`"><em>移除</em><strong>{{ action.Name }}</strong><code>{{ action.Action }}</code></li>
             </ul>
           </div>
           <a-empty v-else description="当前没有可比较的旧策略动作" />
         </section>
         <section v-else class="json-strategy-ai-json-tab">
           <div class="json-strategy-ai-json-toolbar"><span>候选策略只读 JSON</span><a-button size="small" @click="copyAiCandidateJSON"><CopyOutlined /> 复制 JSON</a-button></div>
           <pre><code>{{ aiCandidateJSON }}</code></pre>
         </section>
      </div>
      <template #footer>
        <a-button @click="aiPreviewVisible = false">继续编辑要求</a-button>
         <a-button type="primary" :disabled="!aiCandidate?.strategy || aiCandidate.needsClarification" @click="applyAIStrategy()">应用到草稿</a-button>
      </template>
    </a-modal>

    <a-drawer
      v-model:open="helpVisible"
      title="BetterGI JSON 策略语法速查"
      width="min(600px, 94vw)"
      class="json-strategy-help-drawer"
    >
      <div class="json-strategy-help">
        <section>
          <h4>执行模型</h4>
          <p>
            BetterGI 每一轮从所有动作中挑选<strong>优先级最小且条件为真</strong>的一个执行，执行完立刻重新评估。
            主条件对应 <code>Actions.Index</code>；<code>MorePriorities</code> 可以让同一动作以其他优先级参与调度。
            <code>count</code> / <code>since</code> 按动作名统计执行状态，所以动作名必须唯一且稳定。
          </p>
        </section>

        <section>
          <h4>动作指令</h4>
          <table>
            <thead>
              <tr><th>指令</th><th>说明</th><th>示例</th></tr>
            </thead>
            <tbody>
              <tr><td><code>e</code> / <code>skill</code></td><td>元素战技；hold 长按、wait 等 CD、fast 未就绪快速跳过</td><td><code>e(hold,wait)</code></td></tr>
              <tr><td><code>q</code> / <code>burst</code></td><td>元素爆发，至少等待 1.7 秒</td><td><code>q</code></td></tr>
              <tr><td><code>attack</code></td><td>普通攻击，参数为持续秒数</td><td><code>attack(3)</code></td></tr>
              <tr><td><code>charge</code></td><td>重击（长按左键），参数为持续秒数</td><td><code>charge(2)</code></td></tr>
              <tr><td><code>wait</code> / <code>after</code></td><td>等待秒数</td><td><code>wait(0.5)</code></td></tr>
              <tr><td><code>ready</code></td><td>等待大招动画结束（四星无效，上限 4 秒），不是换人指令</td><td><code>ready</code></td></tr>
              <tr><td><code>dash</code> / <code>jump</code></td><td>冲刺（秒数可选）/ 跳跃</td><td><code>dash(2)</code></td></tr>
              <tr><td><code>walk</code> / <code>w a s d</code></td><td>行走，参数为方向和秒数</td><td><code>walk(w,0.2)</code></td></tr>
              <tr><td><code>check</code></td><td>触发一次战斗结束检测，是主循环停止的唯一途径</td><td><code>check</code></td></tr>
              <tr><td><code>mousedown / mouseup / click</code></td><td>鼠标按键 left、right、middle</td><td><code>click(right)</code></td></tr>
              <tr><td><code>moveby / scroll</code></td><td>鼠标相对移动 x,y；滚轮格数</td><td><code>moveby(500,0)</code></td></tr>
              <tr><td><code>keydown / keyup / keypress</code></td><td>键盘按键（字母、数字、下划线）</td><td><code>keydown(A)</code></td></tr>
            </tbody>
          </table>
          <p>
            <a :href="autoFightActionDocUrl" target="_blank" rel="noopener">
              查看 BetterGI 官方战斗策略文档
            </a>
          </p>
        </section>

        <section>
          <h4>条件函数</h4>
          <table>
            <thead>
              <tr><th>函数</th><th>说明</th><th>版本</th></tr>
            </thead>
            <tbody>
              <tr v-for="func in conditionFunctions" :key="func.name">
                <td><code>{{ func.name }}</code></td>
                <td>{{ func.description }}（{{ func.args }}）</td>
                <td>
                  <a-tag :color="func.version === '0.62.2' ? 'default' : 'orange'" class="json-strategy-help-version">
                    {{ func.version }}+
                  </a-tag>
                </td>
              </tr>
            </tbody>
          </table>
          <p>
            比较只用 <code>&gt;</code>、<code>&lt;</code>、<code>=</code>；逻辑组合用
            <code>&amp;&amp;</code>、<code>||</code>、<code>!</code> 和括号，不支持 <code>==</code>、<code>!=</code>。
          </p>
        </section>

        <section>
          <h4>常见坑</h4>
          <ul>
            <li>主循环不会因敌人死亡自然停止：至少放一个<strong>可执行</strong>的 <code>check</code> 动作。</li>
            <li>换人靠动作的 <strong>Character 字段</strong>（执行前自动切人）；不要用 <code>keypress(1)</code> 模拟数字键切人，也不会同步 BetterGI 角色状态。</li>
            <li>Character 留空 = 对当前出战角色执行；此时无参数的 <code>e-ready()</code> / <code>q-ready()</code> 无法定位角色会被过滤，必须写 <code>e-ready(角色名)</code>。</li>
            <li>不能填“通用 / 当前角色 / 任意”等伪角色名，BetterGI 会直接过滤掉该动作。</li>
            <li><code>EnsureCast</code> 只能确认已进入调度的 E；关键后台技能建议再加 <code>count(动作名) = 0</code> 的首次兜底条件。</li>
            <li><code>last-exec(15)</code> 用于判断目标动作距离上次执行的时间；动作名作为参数时必须先在策略中声明。</li>
            <li>长按、蓄力、走位结束后必须 <code>keyup</code> / <code>mouseup</code> 再 <code>check</code>，否则按键会一直保持按下。</li>
            <li><code>attack(3)</code> 的参数是持续 3 秒，不是攻击 3 次。</li>
            <li>重复 <code>Index</code> 需要 BetterGI 0.63.0+（用于共享 count/since 分段统计）；<code>onfield</code> / <code>min</code> / <code>max</code> / <code>last-check</code> 需要 0.63.1+。</li>
            <li>老 TXT 策略可在上方 AI 面板选择“TXT 转换”，由 AI 迁移为等价 JSON 策略。</li>
          </ul>
        </section>
      </div>
    </a-drawer>
  </section>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import { message } from "ant-design-vue";
import {
  AppstoreOutlined,
  ArrowDownOutlined,
  ArrowLeftOutlined,
  ArrowRightOutlined,
  ArrowUpOutlined,
  BookOutlined,
  CheckCircleOutlined,
  CheckOutlined,
  CopyOutlined,
  DeleteOutlined,
  DownloadOutlined,
  EditOutlined,
  FileAddOutlined,
  FileTextOutlined,
  FolderOpenOutlined,
  PlusOutlined,
  QuestionCircleOutlined,
  RedoOutlined,
  RobotOutlined,
  SaveOutlined,
  SendOutlined,
  ThunderboltOutlined,
  TeamOutlined,
  UndoOutlined,
  UploadOutlined,
  UserAddOutlined,
  WarningOutlined,
} from "@ant-design/icons-vue";
import { apiMethods } from "@/utils/api";
// 对暂无 signal 参数的文件接口使用同一个 Axios 客户端。
import { api } from "@/utils/api/client";
// AI 返回与应用前都校验同一份文档，旧后端响应也不能绕过执行检查。
import { prepareGeneratedCombatStrategy, validateGeneratedCombatStrategy } from "@/utils/combatStrategyGenerated.mjs";
// 复用独立的轮转动画组件，让 AI 预览和简洁模式使用同一套演示逻辑。
import CombatStrategyPreview from "@/components/mys-tool/CombatStrategyPreview.vue";
import GameTeamStrategyPanel from "@/components/mys-tool/GameTeamStrategyPanel.vue";
// 复用 LeiBox 的 AI 生成等待态和思考等级滑块，保持生成过程有明确反馈。
import AiImageGeneration from "@/components/leibox/ai-generating/AiImageGeneration.vue";
import ReasoningEffortSlider from "@/components/leibox/reasoning-effort-slider/ReasoningEffortSlider.vue";
import {
  AUTO_FIGHT_ACTION_DOC_URL,
  AUTO_FIGHT_ACTION_GROUPS,
} from "@/utils/autoFightActions";
import {
  CONDITION_FUNCTIONS,
  CONDITION_OPERATOR_TOKENS,
  MODERN_CONDITION_NAMES,
  MODERN_CONDITION_VERSION,
  PSEUDO_CHARACTER_NAMES,
  STRATEGY_TEMPLATES,
  conditionUsesImplicitCharacter,
  analyzeCombatStrategy,
  extractConditionFunctionNames,
  isValidActionName,
  normalizePseudoCharacterName,
  splitActionCommands,
  strategyHasExecutableCheck,
  validatePreAction,
  validateActionCommands,
  validateConditionExpression,
  validateSingleCommand,
} from "@/utils/combatStrategySchema.mjs";
// 抽离无副作用的响应处理、文件名处理、预填标准化与 JSON 快照复制工具。
import {
  cloneJsonValue,
  extractAIErrorDetails,
  getApiErrorCode,
  normalizePrefillTeam,
  normalizeRecommendedFileName,
  normalizeResponseData,
  readStrategyParts,
  requestErrorMessage,
  strategySourceFields,
  sanitizePrefillFileName,
} from "@/components/mys-tool/jsonStrategy/helpers";
// 历史栈只接收编辑器状态引用，保持主组件现有状态和 watch 关系不变。
import { useCombatStrategyHistory } from "@/components/mys-tool/jsonStrategy/useCombatStrategyHistory";

const props = defineProps({ // 接收外部生成的初始策略并保留独立页面的默认行为。
  initialStrategy: { type: Object, default: null }, // 外部候选只在挂载时导入，避免覆盖后续手动编辑。
  initialFileName: { type: String, default: "" }, // 外部文件名可包含扩展名，编辑器只展示主文件名。
  rememberFileName: { type: Boolean, default: true }, // 日志预览可关闭文件名记忆，避免影响米游社页面。
  characterRecords: { type: Array, default: () => [] }, // 父页面传入的本地角色面板缓存。
  characterLoaded: { type: Boolean, default: false }, // 父页面是否已经完成面板缓存读取。
  characterLoading: { type: Boolean, default: false }, // 父页面是否正在读取或更新面板缓存。
  dataSource: { type: String, default: "mys" }, // 当前统一数据源标识。
  moongazerUid: { type: String, default: "" }, // 望月数据源 UID。
  externalTxtDraft: { type: Object, default: null }, // 从 TXT 编辑器交接的待转换内容。
  prefillTeam: { type: [Object, Array], default: null }, // AI 推荐队伍传入的角色名单和上下文。
  mysSelection: { type: Object, default: null }, // 当前米游社账号角色选择，用于 AI 请求和助手上下文。
  strategyContext: { type: Object, default: null }, // 受控批量面板传入的完整策略上下文。
  // 外层统一工作台接管顶栏时启用嵌入契约。
  embedded: { type: Boolean, default: false },
}); // 完成外部初始化参数声明。
const emit = defineEmits(['state-change', 'refresh-files', 'saved']);

const conditionPresets = [
  { label: "始终", expression: "true", description: "不附加限制条件" },
  { label: "Q 就绪", expression: "q-ready()", description: "当前动作所属角色的元素爆发可用" },
  { label: "E 就绪", expression: "e-ready()", description: "当前动作所属角色的元素战技可用" },
  { label: "在场且 E 就绪", expression: "onfield() && e-ready()", description: "当前动作角色在场且元素战技可用，需要 BetterGI 0.63.1+" },
  { label: "低血量", expression: "low-hp()", description: "当前出战角色处于低血量状态" },
  { label: "开战 5 秒", expression: "battle-time(5)", description: "战斗开始超过 5 秒" },
  { label: "间隔 5 秒", expression: "since() > 5", description: "当前动作距离上次执行超过 5 秒" },
  { label: "前置动作完成后衔接", expression: "last-exec(15)", description: "使用上次执行时间判断衔接窗口，可继续替换动作名参数" },
  { label: "当前在场 · 0.63+", expression: "onfield()", description: "动作所属角色当前在场，需要 BetterGI 0.63.1+" },
  { label: "队伍存在", expression: "in-party(角色名)", description: "队伍中存在指定角色，请替换角色名" },
];

const actionGroups = AUTO_FIGHT_ACTION_GROUPS;
const MAX_TXT_SOURCE_BYTES = 128 * 1024;
const actionLibraryTab = ref(actionGroups[0]?.key || "basic");
const editorTab = ref("action");
const importInputRef = ref(null);
const txtImportInputRef = ref(null);
const saving = ref(false);
const loadingExisting = ref(false);
const txtSourceLoading = ref(false);
const charactersLoading = ref(false);
const universalLoading = ref(false);
const universalProfileStats = ref(null);
const loadError = ref("");
const aiMode = ref("generate");
// 思考等级沿用后端约定的英文值，确保新建、微调、面板生成和 TXT 转换请求一致。
const thinkingLevel = ref("low");
const aiInstruction = ref("");
const txtSource = ref("");
const txtSourceFileName = ref("");
const aiGenerating = ref(false);
// 保存当前请求控制器和序号，防止取消或关闭抽屉后的旧响应覆盖新状态。
let aiAbortController = null;
let aiRequestSequence = 0;
const aiRequestError = ref(null);
// 失败时保存服务端原始候选和诊断，允许用户载入画布修正并继续使用实时校验。
const failedDraft = ref(null);
const failedDraftJSON = computed(() => JSON.stringify(failedDraft.value?.strategy, null, 2));
const quickInstruction = ref("");
const lastAIPayload = ref(null);
const aiPreviewVisible = ref(false);
const aiCandidate = ref(null);
const aiSelectedDiffKeys = ref([]);
const aiPreviewTab = ref("conclusion");
// 保留已应用的分析供时间轴使用，只有尚未应用的候选提供再次审阅入口。
const pendingCandidate = ref(false);
const showCandidate = (candidate) => {
  aiCandidate.value = candidate;
  pendingCandidate.value = !candidate.needsClarification && Boolean(candidate.strategy);
  aiPreviewTab.value = "conclusion";
  aiPreviewVisible.value = true;
  wizardStep.value = 2;
};
const advancedEditorVisible = ref(props.embedded); // 嵌入工作台直接进入高级画布，独立页面继续使用向导首屏。
// 嵌入工作台默认收起元数据，避免文件名、作者和说明在首屏堆叠成大块表单。
const metaExpanded = ref(!props.embedded);
// 向导步骤只管理用户流程，不改变高级编辑器原有的数据结构和校验逻辑。
const wizardStep = ref(1);
const wizardSource = ref("generate");
const wizardSourceOptions = [
  {
    value: "panel-generate",
    label: "按角色面板生成",
    description: "使用当前已加载的角色、武器和圣遗物资料。",
    hint: "适合已有完整面板的队伍",
    icon: TeamOutlined,
  },
  {
    value: "generate",
    label: "描述目标新建",
    description: "用自然语言说明队伍、场景和想要的循环。",
    hint: "不需要先理解 JSON",
    icon: RobotOutlined,
  },
  {
    value: "convert",
    label: "转换 TXT 策略",
    description: "导入旧 TXT，让 AI 转成可校验的 JSON。",
    hint: "保留顺序并显示转换风险",
    icon: FileTextOutlined,
  },
  {
    value: "refine",
    label: "微调已有策略",
    description: "读取当前草稿或已有 JSON，只修改需要调整的动作。",
    hint: "支持按动作选择性应用",
    icon: EditOutlined,
  },
  {
    value: "universal",
    label: "使用万能模板",
    description: "先得到适合日常场景的通用轮转，再按需调整。",
    hint: "会替换当前草稿",
    icon: ThunderboltOutlined,
  },
];
// 仅实际编辑或载入的正文可作为微调基线；选择角色和预览候选不改变正文。
const hasMeaningfulDraft = computed(() => {
  const hasCustomAction = strategyActions.value.some((action) =>
    String(action?.Name || "") !== "通用攻击" ||
    String(action?.Character || "").trim() ||
    String(action?.Action || "").trim() !== "attack(1)" ||
    String(action?.Condition?.Expression || "").trim() !== "true",
  );
  return Boolean(
    savedDocumentSnapshot.value ||
    (strategyActions.value.length && !blankSnapshot.value) ||
    strategyActions.value.length > 1 ||
    configItems.value.length || preActions.value.length ||
    hasCustomAction,
  );
});
const wizardStepLabel = computed(() => {
  if (wizardStep.value <= 1) return "选择来源";
  if (aiPreviewVisible.value) return "候选待确认";
  if (wizardStep.value === 2) return `补充要求 · ${wizardSourceLabel.value}`;
  return isDirty.value ? "草稿未保存" : "策略已保存";
});
const strategyWorkflow = [
  { step: "01", title: "确定队伍", detail: "按面板、角色名或已有策略建立可信上下文。" },
  { step: "02", title: "描述目标", detail: "告诉 AI 场景、站场偏好、循环长度和稳定性要求。" },
  { step: "03", title: "审查并应用", detail: "先看轮转、风险和可执行分支，再选择性应用修改。" },
];

const guidedPromptItems = [
  // 快捷要求直接对应常见的手册编排方式，帮助模型先确定轮转目标，再决定动作细节。
  { label: "按面板生成", prompt: "请只使用我选择的角色和当前面板资料，按护盾/治疗→后台技能→速切爆发与后台大招→增益与反应→主C输出的顺序生成稳定、可循环的 BetterGI JSON 策略；每名角色都要有符合自身职责的可执行动作，无法安全安排时写入 warnings。" },
  { label: "优先开技能", prompt: "优先释放护盾、治疗和后台技能，再安排爆发与站场输出；技能未就绪时切换到下一条可执行分支，不要原地等待或重复按冷却中的技能。" },
  { label: "更稳更少漏技能", prompt: "以稳定为先：技能和爆发使用就绪条件，并为关键动作保留有限的首次执行与超时重试；长按鼠标或键盘动作必须释放后才能 check 或换人。" },
  { label: "适配锄地", prompt: "按日常锄地设计短轮转：后台技能和护盾优先，主C只执行最短必要输出；每个动作段结束及时执行可运行的 check，避免过长站场连段。" },
  { label: "主C长轴", prompt: "为队伍主C保留完整长轴输出，但把长按、移动和连续攻击拆成可恢复的动作段；每段结束释放按键并 check，技能未就绪时回到辅助轮转。" },
  { label: "传奇 Boss", prompt: "按传奇 Boss 战斗设计：优先保证护盾、治疗、减伤和充能闭环，再安排爆发窗口；保留安全的技能失败重试和真实 check，避免长时间站场空转。" },
];
const selectedCharacters = ref([]); // 面板模式保存用户选中的 1 至 4 名角色。
const pendingPrefillTeam = ref(null); // 面板角色目录异步加载完成前暂存完整推荐预填对象。
const pendingPrefillMissing = ref([]); // 保留当前策略上下文中暂时无法匹配的角色名。
const lastPrefillWarningKey = ref(''); // 同一次 nonce 只提示一次，避免目录更新时重复弹窗。
const consumedPrefillNonces = new Set(); // 同一组件内每个非零 nonce 仅消费一次。
const teamOrigin = ref(null); // 保存已应用队伍的来源、UID 和分组。
const panelStrategyTeamActive = ref(false); // 应用面板策略后，微调请求继续携带同一队伍。
const templateCharacter = ref(undefined);
const characterOptions = ref([]);
const selectedActionId = ref("");
const strategyActions = ref([]);
const preActions = ref([]);
const configItems = ref([]);
const strategyFileBaseName = ref("");
// 文件名输入只编辑最后一段，应用 AI 推荐名也保留原相对目录。
const strategyDirectory = ref("");
const editorRoot = ref(null);
const blankSnapshot = ref("");
const setFilePath = (fileName) => {
  const path = String(fileName || "").trim().replaceAll("\\", "/").replace(/\.json$/iu, "");
  const split = path.lastIndexOf("/") + 1;
  strategyDirectory.value = path.slice(0, split);
  strategyFileBaseName.value = path.slice(split);
};
// 保留官方 Info 扩展字段，避免编辑器保存时丢失描述和未来字段。
const strategyInfo = reactive({ name: "ABGI JSON 战斗策略", author: "", description: "" });
const documentExtras = ref({});
const infoExtras = ref({});
const savedDocumentSnapshot = ref("");
const savedFileName = ref(""); // 仅对该已保存目标使用对应的并发版本。
// 文档身份、版本和保存快照与当前编辑状态分离，防止异步保存清除后续修改。
// 非安全上下文也可能运行 BetterGI 页面，文档标识只用于区分本地草稿。
const newDocumentId = () => `json-${globalThis.crypto?.randomUUID?.() || `${Date.now()}-${Math.random().toString(36).slice(2)}`}`;
const documentId = ref(newDocumentId());
// 同一文档另存后还能切回旧路径继续使用该路径的版本。
const documentVersions = new Map();
const versionPathKey = (path) => path.toLowerCase();
const documentRevision = ref(0);
const saveConflict = ref("");
let savedSnapshotSequence = 0;
let documentOperation = 0; // 文件切换时废弃未完成的读取、模板及导入结果。
let readSequence = 0; // 连续读取只接收最后一次结果。
let documentController = new AbortController();
let fileReadController = null;
const repairDiagnostics = ref(null); // 非空表示当前草稿必须通过完整执行校验。
// 拒绝直接写回失败正文；撤销回原稿或仅修改文件名也不能解除限制。
const rejectedDrafts = reactive(new Set());
const drawerDiagnostics = ref([]); // 外部传入的一组诊断仅供预览。
// 历史模块复用主组件的响应式数据，外部公开的撤销和重做入口保持不变。
const {
  history,
  canUndo,
  canRedo,
  pushHistorySnapshot,
  undoHistory,
  redoHistory,
  disposeHistory,
} = useCombatStrategyHistory({
  strategyActions,
  preActions,
  configItems,
  strategyInfo,
  documentExtras,
  infoExtras,
  selectedActionId,
});
const nodeViewMode = ref("edit");
const nodeViewOptions = [
  ...(props.embedded
    ? [{ label: "全部动作流", value: "edit" }, { label: "按角色分组", value: "character" }]
    : [{ label: "编辑顺序", value: "edit" }, { label: "按优先级", value: "priority" }]),
];
const expandedCharacterGroups = ref([]);
const strategyTemplates = STRATEGY_TEMPLATES;
const conditionFunctions = CONDITION_FUNCTIONS;
const conditionOperatorTokens = CONDITION_OPERATOR_TOKENS;
const autoFightActionDocUrl = AUTO_FIGHT_ACTION_DOC_URL;
const helpVisible = ref(false);
const embeddedDrawerOpen = ref(false);
const embeddedDrawerTab = ref("ai");
const embeddedDrawerTitle = computed(() => ({ ai: "AI 生成 / 微调", preview: "执行顺序预览", diagnostics: "语法诊断" }[embeddedDrawerTab.value] || "策略辅助区"));
const commandDragIndex = ref(-1);
const commandEdit = reactive({ index: -1, value: "", visible: false });
// 条件引用下拉在插入后清空，避免再次打开下拉时误重复插入上一次动作名。
const conditionActionReference = ref(undefined);
const rememberedFileNameKey = "abgi-json-strategy-file-name";
const aiModeOptions = [
  { label: "AI 新建", value: "generate" },
  { label: "AI 微调", value: "refine" },
  { label: "按面板生成", value: "panel-generate" },
  { label: "按游戏队伍", value: "game-teams" },
  { label: "TXT 转换", value: "convert" },
];
const aiScenario = ref("overworld");
const aiScenarioOptions = [
  { label: "大世界锄地", value: "overworld" },
  { label: "副本秘境", value: "domain" },
  { label: "高难 / 危战", value: "endgame" },
];
// 思考等级选项用于控制模型推理深度，默认低等级以减少普通请求等待时间。
const thinkingLevelOptions = [
  { label: "不思考", value: "none" },
  { label: "低", value: "low" },
  { label: "中", value: "medium" },
  { label: "高", value: "high" },
];

// LeiBox 滑块使用 simple、medium、deep，编辑器请求继续使用 low、medium、high。
const sliderLevelMap = { low: "simple", medium: "medium", high: "deep" };
const reverseSliderLevelMap = { simple: "low", medium: "medium", deep: "high" };
const reasoningSliderOptions = computed(() => ({
  value: sliderLevelMap[thinkingLevel.value] || "simple",
  disabled: aiGenerating.value,
  onValueChange: (value) => {
    thinkingLevel.value = reverseSliderLevelMap[value] || "medium";
  },
}));

let localId = 0;
const nextId = (prefix) => `${prefix}-${Date.now()}-${++localId}`;

const createAction = (overrides = {}) => ({
  id: nextId("action"),
  Name: "通用攻击",
  Character: "",
  Action: "attack(1)",
  Condition: { Expression: "true" },
  Index: nextPriority(),
  EnsureCast: false,
  redArrowAim: false,
  MorePriorities: [],
  ...overrides,
});

const nextPriority = () => {
  const priorities = strategyActions.value.map((item) => Number(item.Index) || 0);
  return priorities.length ? Math.max(...priorities) + 10 : 10;
};

const activeActionIndex = computed(() =>
  strategyActions.value.findIndex((item) => item.id === selectedActionId.value),
);

const activeAction = computed(() =>
  activeActionIndex.value >= 0 ? strategyActions.value[activeActionIndex.value] : null,
);

const activeActionCommands = computed(() => splitActionCommands(activeAction.value?.Action));
const actionCommandCount = (value) => splitActionCommands(value).length;

// 把动作指令转换成普通用户能理解的摘要，简洁模式不展示 JSON 或 BetterGI 原始语法。
const humanActionSummary = (action) => {
  const commands = splitActionCommands(action?.Action).map((item) => String(item).trim().toLowerCase());
  const labels = [];
  if (commands.some((item) => /^(e|skill)(?:\(|$)/u.test(item))) labels.push("释放元素战技");
  if (commands.some((item) => /^(q|burst)(?:\(|$)/u.test(item))) labels.push("释放元素爆发");
  if (commands.some((item) => /^charge(?:\(|$)/u.test(item))) labels.push("持续重击输出");
  else if (commands.some((item) => /^attack(?:\(|$)/u.test(item))) labels.push("普通攻击输出");
  if (commands.some((item) => /^wait(?:\(|$)/u.test(item))) labels.push("等待状态恢复");
  if (commands.some((item) => /^check(?:\(|$)/u.test(item))) labels.push("检查战斗是否结束");
  if (!labels.length) labels.push("按条件执行当前动作");
  return labels.join("，");
};

// 快捷要求只负责填充自然语言输入，不会直接修改当前策略或写入文件。
const applyGuidedPrompt = (prompt) => {
  aiMode.value = "generate";
  aiInstruction.value = prompt;
  wizardSource.value = "generate";
  wizardStep.value = 2;
  message.success("已填入要求，可以继续补充队伍或战斗目标");
};

// 选择来源时同步现有 AI 模式，保证向导和旧编辑器共用同一份请求状态。
const selectWizardSource = (source) => {
  const nextSource = wizardSourceOptions.some((item) => item.value === source)
    ? source
    : "generate";
  wizardSource.value = nextSource;
  // 万能模板不是 AI 请求模式，保留原模式值供后续继续微调使用。
  if (nextSource !== "universal") {
    aiMode.value = nextSource;
  }
  wizardStep.value = 2;
  if (nextSource === "refine" && !strategyActions.value.length) {
    message.info("当前还没有策略，请先导入 JSON 或返回选择其他来源");
  }
};

// 返回来源步骤只改变向导位置，不清理用户已经填写的输入，便于来回比较不同入口。
const wizardBackToSources = () => {
  if (aiGenerating.value) return;
  wizardStep.value = 1;
};

// 继续当前草稿时跳过来源选择，直接显示简洁视图和保存入口。
const wizardContinueDraft = () => {
  wizardStep.value = 3;
};

// 高级编辑器仍然复用原来的三栏结构，打开时保留当前向导草稿和候选状态。
const openAdvancedStrategyEditor = () => {
  advancedEditorVisible.value = true;
  wizardStep.value = 3;
};

const parseConfigValue = (value) => {
  const text = String(value ?? "").trim();
  if (!text) return "";
  try {
    return JSON.parse(text);
  } catch {
    return value;
  }
};

const strategyConfig = computed(() => {
  if (!configItems.value.length) return null;
  return configItems.value.reduce((result, item) => {
    const key = String(item.key || "").trim();
    if (key) result[key] = parseConfigValue(item.value);
    return result;
  }, {});
});

// 重新组装 JSON 时先合并未知字段，再覆盖编辑器维护的官方字段，保证导入导出不丢扩展属性。
const strategyDocument = computed(() => {
  const info = {
    ...infoExtras.value,
    Name: strategyInfo.name.trim(),
    Author: strategyInfo.author.trim(),
    Description: strategyInfo.description.trim(),
    Config: strategyConfig.value,
    PreActions: preActions.value.map((item) => item.value.trim()).filter(Boolean),
  };
  const actions = strategyActions.value.map((action) => ({
    ...(action._extra || {}),
    Name: String(action.Name ?? "").trim(),
    Character: action.Character || "",
    Action: String(action.Action ?? "").trim(),
    Condition: { Expression: String(action.Condition?.Expression ?? "").trim() },
    Index: Number(action.Index) || 0,
    EnsureCast: Boolean(action.EnsureCast),
    redArrowAim: Boolean(action.redArrowAim),
    MorePriorities: (action.MorePriorities || []).map((item) => ({
      ...(item._extra || {}),
      Expression: String(item.Expression ?? "").trim(),
      Priority: Number(item.Priority) || 0,
    })),
  }));
  return { ...documentExtras.value, Info: info, Actions: actions };
});

const jsonContent = computed(() => JSON.stringify(strategyDocument.value, null, 2));
const jsonLineCount = computed(() => jsonContent.value.split("\n").length);
const strategyFileName = computed(() => {
  const baseName = strategyFileBaseName.value.trim();
  return baseName ? `${strategyDirectory.value}${baseName}.json` : "";
});
// 优先使用 AI 的策略名称，并根据传奇 Boss 要求补充文件名语义。
const aiRecommendedFileName = computed(() => {
  const strategy = aiCandidate.value?.strategy;
  if (!strategy || typeof strategy !== "object") return "";
  const info = strategy.Info ?? strategy.info ?? {};
  const selected = Array.isArray(aiCandidate.value?.selectedCharacters)
    ? aiCandidate.value.selectedCharacters
    : (Array.isArray(strategy.Actions) ? strategy.Actions.map((item) => item?.Character).filter(Boolean) : []);
  const names = [...new Set(selected.map((name) => String(name).trim()).filter(Boolean))].slice(0, 4);
  const instruction = String(aiInstruction.value || "");
  const isLegendaryBoss = /传奇\s*boss|传奇首领|高血量|高伤害 boss/iu.test(instruction);
  let candidate = String(info.Name ?? info.name ?? "").trim();
  if (!candidate || candidate === "ABGI JSON 战斗策略") {
    candidate = `${names.join("-") || "AI"}${isLegendaryBoss ? "-传奇Boss" : ""}战斗策略`;
  } else if (isLegendaryBoss && !/传奇|boss/iu.test(candidate)) {
    candidate = `${candidate}-传奇Boss`;
  }
  return normalizeRecommendedFileName(candidate);
});
// 用户没有手动填写文件名时，应用 AI 候选后自动采用推荐名称。
const applyRecommendedFileName = () => {
  if (!aiRecommendedFileName.value) return;
  strategyFileBaseName.value = aiRecommendedFileName.value;
  message.success(`已采用 AI 推荐文件名：${strategyFileName.value}`);
};
const fileNameError = computed(() => {
  const baseName = strategyFileBaseName.value.trim();
  if (!baseName) return "请填写 JSON 文件名";
  if (/\.json$/iu.test(baseName)) return "文件名无需重复填写 .json 扩展名";
  // 逐段校验相对路径，以便原位保存子目录策略，同时拒绝绝对路径和目录跳转。
  if (/[\\/]/u.test(baseName)) return "文件名不能包含目录分隔符";
  const segments = `${strategyDirectory.value}${baseName}`.split("/");
  if (new TextEncoder().encode(strategyFileName.value).length > 240) return "JSON 相对路径不能超过 240 字节";
  if (segments.some((part) => !part || /[<>:"\\|?*\u0000-\u001f]/u.test(part))) return "请输入有效的 JSON 相对路径";
  if (segments.some((part) => /[. ]$/u.test(part))) return "文件名或目录不能以点或空格结尾";
  if (segments.some((part) => /^(con|prn|aux|nul|conin\$|conout\$|(?:com|lpt)[1-9¹²³])(?:\.|$)/iu.test(part))) return "文件名或目录不能使用 Windows 保留名称";
  return "";
});
const universalPresetConfirmText = computed(() =>
  strategyFileName.value
    ? `当前编辑内容将被替换，JSON 文件名“${strategyFileName.value}”会保留。请确认 BetterGI 已开启战斗结束检测。`
    : "当前编辑内容将被替换，JSON 文件名仍保持为空，应用后请自定义文件名，并确认 BetterGI 已开启战斗结束检测。",
);
const universalPresetSummary = computed(() => {
  const stats = universalProfileStats.value;
  if (!stats) return "BetterGI 0.63+ · 动作后 check · 每轮单护盾 · 特殊长轴";
  return `${stats.characterCount} 名角色 · BetterGI 0.63+ · 动作后 check · 每轮单护盾 · ${stats.attackProfileCount} 名机制攻击 · ${stats.energyAttackCount} 名攻击回能 · ${stats.specialRotationCount} 名特殊长轴 · ${stats.shieldCount} 名护盾 · ${stats.healerCount} 名治疗`;
});
const strategyCharacterNames = computed(() => [
  ...new Set(strategyActions.value.map((item) => item.Character).filter(Boolean)),
]);
// 判断当前策略是否包含至少一条可能执行的战斗结束检测。
const strategyHasCheck = computed(() => strategyHasExecutableCheck(
  strategyActions.value.map((action) => ({
    Action: action.Action,
    Condition: { Expression: action.Condition.Expression },
    MorePriorities: action.MorePriorities,
  })),
));
// 把当前策略的动作、轮转、反应和风险压缩成普通用户能快速理解的概览。
const strategyOverviewText = computed(() => {
  if (!strategyActions.value.length) return "当前还没有可执行动作，请先描述队伍、目标和战斗偏好。";
  const parts = [
    `当前策略包含 ${strategyActions.value.length} 个动作，覆盖 ${strategyCharacterNames.value.length || "当前出战"} 名角色`,
  ];
  if (aiStrategyAssessment.value?.cycleSummary) parts.push(aiStrategyAssessment.value.cycleSummary);
  if (aiStrategyAssessment.value?.rotationSummary) parts.push(aiStrategyAssessment.value.rotationSummary);
  if (aiStrategyAssessment.value?.damageSummary) parts.push(aiStrategyAssessment.value.damageSummary);
  if (!aiStrategyAssessment.value && aiCandidate.value?.summary) parts.push(aiCandidate.value.summary);
  return compactRotationText(parts.join("；"), 360);
});
// 提取概览中最值得用户确认的反应和运行风险，避免把所有后台资料堆在首页。
const strategyOverviewHighlights = computed(() => {
  const assessment = aiStrategyAssessment.value;
  if (!assessment) return [];
  return [
    ...(assessment.reactionSummary || []).slice(0, 2),
    ...(assessment.cycleRisks || []).slice(0, 1),
  ].map((item) => compactRotationText(item, 100)).filter(Boolean);
});
// 兼容米游社缓存的多种版本字段，统一取得角色基础资料对象。
const panelRecordBase = (record) => record?.base && typeof record.base === "object" ? record.base : record || {};
// 角色名称是后端校验和 BetterGI Character 字段共用的唯一标识。
const panelRecordName = (record) => String(
  panelRecordBase(record).name || record?.name || record?.characterName || "",
).trim();
// 读取角色元素，供面板摘要和选择下拉展示。
const panelRecordElement = (record) => String(
  panelRecordBase(record).element || record?.element || "",
).trim();
// 读取角色等级，兼容基础字段和构筑字段。
const panelRecordLevel = (record) => Number(panelRecordBase(record).level || record?.build?.level || 0) || 0;
// 读取命座数量，兼容米游社和旧缓存命名。
const panelRecordConstellation = (record) => Number(
  panelRecordBase(record).actived_constellation_num ??
    panelRecordBase(record).constellation ??
    record?.constellationLevel ??
    0,
) || 0;
// 读取武器对象，兼容角色顶层和 build 嵌套结构。
const panelRecordWeapon = (record) => record?.weapon || record?.build?.weapon || null;
// 读取天赋等级，供摘要提示和后端上下文确认。
const panelRecordTalents = (record) => {
  const talent = record?.build?.talent || record?.talent;
  const skills = Array.isArray(record?.skills) ? record.skills : [];
  return {
    a: Number(talent?.a?.level ?? skills[0]?.level ?? 0) || 0,
    e: Number(talent?.e?.level ?? skills[1]?.level ?? 0) || 0,
    q: Number(talent?.q?.level ?? skills[2]?.level ?? 0) || 0,
  };
};
// 读取圣遗物评分，保留后端评分对象或数值评分的兼容性。
const panelRecordArtifactScore = (record) => {
  const candidates = [
    record?.artifactScore,
    record?.artifact_score,
    record?.build?.artifactScore,
    record?.build?.artifact_score,
    record?.artisMark,
    record?.score,
  ];
  for (const candidate of candidates) {
    if (typeof candidate === "number" || typeof candidate === "string") {
      const value = String(candidate).trim();
      if (value) return value;
    }
    if (candidate && typeof candidate === "object") {
      const value = candidate.totalScore ?? candidate.total_score ?? candidate.score ?? candidate.mark ?? candidate.Mark ?? candidate._mark;
      if (value != null && String(value).trim()) return String(value);
    }
  }
  return "-";
};
// 以本地缓存中的官方角色名生成面板选择项，缓存为空时不回退到远端角色目录。
const panelCharacterOptions = computed(() => {
  const seen = new Set();
  return props.characterRecords
    .map((record) => {
      const name = panelRecordName(record);
      if (!name || seen.has(name)) return null;
      seen.add(name);
      const element = panelRecordElement(record);
      return { value: name, label: element ? `${name} · ${element}` : name };
    })
    .filter(Boolean);
});
// 生成选择角色的紧凑摘要，原始面板字段仍由后端从缓存读取。
const selectedPanelSummaries = computed(() => {
  const recordsByName = new Map(
    props.characterRecords.map((record) => [panelRecordName(record), record]),
  );
  return selectedCharacters.value
    .map((name) => recordsByName.get(name))
    .filter(Boolean)
    .map((record) => {
      const weapon = panelRecordWeapon(record);
      const talents = panelRecordTalents(record);
      return {
        name: panelRecordName(record),
        element: panelRecordElement(record),
        level: panelRecordLevel(record),
        constellation: panelRecordConstellation(record),
        weapon: weapon?.name || weapon?.weaponName || "",
        weaponLevel: Number(weapon?.level || 0) || 0,
        refinement: weapon?.affix_level || weapon?.affix ? `R${weapon.affix_level || weapon.affix}` : "",
        talents: `${talents.a}/${talents.e}/${talents.q}`,
        artifactScore: panelRecordArtifactScore(record),
      };
    });
});
// 面板模式在未加载缓存、缓存不足或未选择 1 至 4 名角色时明确阻止请求。
const panelSelectionError = computed(() => {
  if (!props.characterLoaded) return props.dataSource === "moongazer" ? `请先在上方切换到有效望月 UID${props.moongazerUid ? `（当前 ${props.moongazerUid}）` : ""}并刷新角色数据` : "请先在角色面板区域读取本地缓存";
  if (props.characterLoading) return "角色面板正在读取，请稍候";
  if (!panelCharacterOptions.value.length) return props.dataSource === "moongazer" ? "当前望月 UID 没有可用角色数据，请检查 UID 并刷新" : "当前没有可用的本地角色面板缓存";
  if (pendingPrefillMissing.value.length) return `推荐队伍中以下角色未在当前策略上下文中匹配到：${pendingPrefillMissing.value.join("、")}；已保留在预填名单中`;
  if (selectedCharacters.value.length < 1 || selectedCharacters.value.length > 4) return "请选择 1 至 4 名不同角色后再生成策略";
  const available = new Set(panelCharacterOptions.value.map((item) => item.value));
  const missing = selectedCharacters.value.filter((name) => !available.has(name));
  return missing.length ? `角色面板已变化，请重新选择：${missing.join("、")}` : "";
});
const txtSourceByteLength = computed(() => new TextEncoder().encode(txtSource.value).length);
const txtSourceError = computed(() => {
  if (txtSourceByteLength.value > MAX_TXT_SOURCE_BYTES) {
    return `TXT 不能超过 ${MAX_TXT_SOURCE_BYTES / 1024} KB`;
  }
  return "";
});
const aiPanelSubtitle = computed(() => {
  if (aiMode.value === "panel-generate") {
    return `本地面板 · 已选 ${selectedCharacters.value.length}/4`;
  }
  if (aiMode.value === "refine") return `当前策略 · ${strategyActions.value.length} 个动作`;
  if (aiMode.value === "convert") {
    const lineCount = txtSource.value ? txtSource.value.split(/\r?\n/u).length : 0;
    return `TXT 来源 · ${lineCount} 行`;
  }
  return "新策略";
});
const wizardSourceLabel = computed(() =>
  wizardSourceOptions.find((item) => item.value === wizardSource.value)?.label || "描述目标新建",
);
const wizardSourceDescription = computed(() =>
  wizardSourceOptions.find((item) => item.value === wizardSource.value)?.description ||
  "用自然语言说明队伍、场景和想要的循环。",
);
const aiPromptPlaceholder = computed(() => {
  if (aiMode.value === "panel-generate") {
    return "可选：说明想要的输出循环、战斗场景或操作偏好；留空也可以由 AI 按面板分析生成";
  }
  if (aiMode.value === "refine") {
    return "例如：把芙宁娜元素爆发提前，并将元素战技失败重试打开，其他动作保持不变";
  }
  if (aiMode.value === "convert") {
    return "粘贴 BetterGI TXT 战斗策略";
  }
  return "例如：钟离、芙宁娜、夜兰、胡桃，先开盾和后台技能，再让胡桃持续输出";
});
const aiSubmitLabel = computed(() => {
  if (aiMode.value === "panel-generate") return "按面板生成";
  if (aiMode.value === "refine") return "分析并微调";
  if (aiMode.value === "convert") return "分析并转换";
  return "分析并生成";
});
const canRequestAIStrategy = computed(
  () =>
    !aiGenerating.value &&
    (aiMode.value === "convert"
      ? Boolean(txtSource.value.trim()) && !txtSourceError.value
      : aiMode.value === "panel-generate"
        ? !panelSelectionError.value
      : Boolean(aiInstruction.value.trim()) &&
        (aiMode.value !== "refine" || hasMeaningfulDraft.value)),
);
const aiCandidateModeLabel = computed(() => {
  if (aiCandidate.value?.mode === "panel-generate") return "按面板生成";
  if (aiCandidate.value?.mode === "refine") return "微调";
  if (aiCandidate.value?.mode === "convert") return "TXT 转换";
  return "新建";
});
const aiCandidateJSON = computed(() =>
  aiCandidate.value?.strategy
    ? JSON.stringify(aiCandidate.value.strategy, null, 2)
    : "",
);
// 把后端返回的文本、数组和对象统一成用户可直接阅读的文字列表。
const assessmentTextList = (value) => {
  if (Array.isArray(value)) {
    return value
      .map((item) => {
        if (typeof item === "string" || typeof item === "number") return String(item).trim();
        if (!item || typeof item !== "object") return "";
        return String(item.summary ?? item.text ?? item.description ?? item.name ?? "").trim();
      })
      .filter(Boolean);
  }
  if (value == null) return [];
  if (typeof value === "object") {
    const text = value.summary ?? value.text ?? value.description ?? value.name;
    return text == null ? [] : [String(text).trim()].filter(Boolean);
  }
  return [String(value).trim()].filter(Boolean);
};
// 统一伤害、武器和圣遗物条目的中英文兼容字段，避免后端升级后预览空白。
const assessmentRecordList = (value) => {
  const records = Array.isArray(value)
    ? value
    : value && typeof value === "object" && Array.isArray(value.rows)
      ? value.rows
      : value && typeof value === "object"
        ? [value]
        : [];
  return records
    .filter((item) => item && typeof item === "object")
    .map((item) => ({
      ...item,
      character: item.character ?? item.Character ?? item.role ?? item.Role ?? "",
      skill: item.skill ?? item.Skill ?? item.ability ?? item.Ability ?? "",
      action: item.action ?? item.Action ?? "",
      damage: item.damage ?? item.Damage,
      expectedDamage: item.expectedDamage ?? item.expected_damage ?? item.ExpectedDamage,
      value: item.value ?? item.Value,
      summary: item.summary ?? item.Summary ?? item.description ?? item.Description ?? "",
      note: item.note ?? item.Note ?? "",
      weapon: item.weapon ?? item.Weapon ?? "",
      refinement: item.refinement ?? item.Refinement ?? item.refine ?? item.Refine ?? "",
      level: item.level ?? item.Level,
      benefit: item.benefit ?? item.Benefit ?? "",
      effect: item.effect ?? item.Effect ?? "",
      set: item.set ?? item.Set ?? item.artifactSet ?? item.ArtifactSet ?? "",
      stats: item.stats ?? item.Stats ?? "",
      mainStats: item.mainStats ?? item.main_stats ?? item.MainStats ?? "",
      name: item.name ?? item.Name ?? "",
    }));
};
// 把 BetterGI 条件转换成用户能直接理解的执行时机，避免弹窗暴露原始表达式。
const humanizeRotationTrigger = (value) => {
  const expression = String(value ?? "").trim();
  if (!expression || expression === "true") return "条件满足时";
  // 将比较符号改成中文，直接说明动作何时会进入候选路径。
  const comparisonText = (operator) => ({
    ">": "超过",
    ">=": "达到或超过",
    "<": "少于",
    "<=": "不超过",
    "=": "等于",
  }[operator] || operator);
  return expression
    .replace(/q-ready\(\)/giu, "元素爆发就绪时")
    .replace(/e-ready\(\)/giu, "元素战技就绪时")
    .replace(/low-hp\(\)/giu, "当前角色低血量时")
    .replace(/onfield\(\)/giu, "角色在场时")
    .replace(/battle-time\(([^)]+)\)/giu, "战斗开始约 $1 秒后")
    .replace(/since\(\s*\)\s*([<>]=?|=)\s*([\d.]+)/giu, (_match, operator, seconds) => `距离本动作上次执行${comparisonText(operator)}约 ${seconds} 秒`)
    .replace(/since\(\s*([^)]*)\s*\)\s*([<>]=?|=)\s*([\d.]+)/giu, (_match, actionName, operator, seconds) => `距离上次执行 ${actionName}${comparisonText(operator)}约 ${seconds} 秒`)
    .replace(/count\(\s*([^)]*)\s*\)\s*([<>]=?|=)\s*([\d.]+)/giu, (_match, actionName, operator, count) => `本轮动作 ${actionName} 的执行次数${comparisonText(operator)}${count} 次`)
    .replace(/\s*&&\s*/gu, "，并且")
    .replace(/\s*\|\|\s*/gu, "，或")
    .replace(/\btrue\b/giu, "条件满足")
    .replace(/\bfalse\b/giu, "条件不满足");
};
// 将策略命令翻译成动作描述，兼容旧接口没有 rotationSteps 的响应。
const humanizeRotationMove = (value) => {
  const commands = splitActionCommands(value);
  if (!commands.length) return "执行战斗动作";
  return commands.map((command) => {
    const match = String(command).trim().match(/^([\w-]+)(?:\(([^)]*)\))?/u);
    if (!match) return "执行战斗动作";
    const name = match[1].toLowerCase();
    const argument = String(match[2] || "").trim();
    if (name === "e" || name === "skill") return "释放元素战技";
    if (name === "q" || name === "burst") return "释放元素爆发";
    if (name === "attack") return argument ? `普通攻击约 ${argument} 秒` : "普通攻击";
    if (name === "charge") return argument ? `重击约 ${argument} 秒` : "重击";
    if (name === "wait" || name === "after") return argument ? `等待 ${argument} 秒` : "等待技能结束";
    if (name === "ready") return "等待技能动画结束";
    if (name === "dash") return "冲刺调整位置";
    if (name === "jump") return "跳跃调整位置";
    if (name === "walk" || name === "w" || name === "a" || name === "s" || name === "d") return "移动调整位置";
    if (name === "moveby" || name === "scroll") return "调整镜头并索敌";
    if (name === "click" || name === "mousedown" || name === "mouseup") return "执行鼠标操作";
    if (name === "keydown" || name === "keyup" || name === "keypress") return "执行按键操作";
    if (name === "check") return "检测战斗是否结束";
    return "执行战斗动作";
  }).join("，");
};
// 将模型或旧接口的长文本压缩成结果弹窗可以快速阅读的一句话。
const compactRotationText = (value, maxLength = 220) => {
  const text = String(value ?? "")
    .replace(/[\r\n\t]+/gu, " ")
    .replace(/\s{2,}/gu, " ")
    .trim();
  if (text.length <= maxLength) return text;
  return `${text.slice(0, Math.max(0, maxLength - 1)).trim()}…`;
};
// 将动作节点转换成时间线步骤，字段缺失时使用空数组保证模板安全渲染。
const normalizeRotationStep = (item, fallbackOrder = 1) => {
  const source = item && typeof item === "object" ? item : {};
  const references = source.damageReference ?? source.damage_reference ?? source.damage ?? [];
  const referenceRecords = Array.isArray(references)
    ? references
        .map((reference) => {
          if (typeof reference === "string" || typeof reference === "number") return { text: String(reference) };
          if (!reference || typeof reference !== "object") return null;
          return {
            ...reference,
            text: String(reference.text ?? reference.summary ?? reference.description ?? "").trim(),
            skill: reference.skill ?? reference.Skill ?? reference.ability ?? "",
            action: reference.action ?? reference.Action ?? "",
            name: reference.name ?? reference.Name ?? "",
            damage: reference.damage ?? reference.Damage,
            expectedDamage: reference.expectedDamage ?? reference.expected_damage ?? reference.ExpectedDamage,
          };
        })
        .filter(Boolean)
    : assessmentRecordList(references);
  return {
    order: Number(source.order ?? source.Order ?? source.index ?? source.Index ?? fallbackOrder) || fallbackOrder,
    character: String(source.character ?? source.Character ?? source.role ?? source.Role ?? "").trim(),
    actionName: String(source.actionName ?? source.action_name ?? source.name ?? source.Name ?? "").trim(),
    // 新接口直接返回简短摘要，旧接口则由 aiRotationSteps 依据动作字段回退生成。
    summary: compactRotationText(source.summary ?? source.Summary ?? source.shortSummary ?? source.short_summary ?? "", 90),
    trigger: humanizeRotationTrigger(source.trigger ?? source.Trigger ?? source.condition ?? source.Condition?.Expression),
    move: String(source.move ?? source.Move ?? source.actionText ?? source.action_text ?? "").trim() || humanizeRotationMove(source.Action ?? source.action),
    result: String(source.result ?? source.Result ?? source.outcome ?? source.Outcome ?? "").trim(),
    effects: assessmentTextList(source.effects ?? source.Effects ?? source.buffs ?? source.Buffs),
    // 兼容后端的队伍衔接字段，也识别旧模型常用的角色帮助和技能搭配字段。
    teamSupport: assessmentTextList(
      source.teamSupport
        ?? source.team_support
        ?? source.roleHelp
        ?? source.role_help
        ?? source.handoff
        ?? source.teamInteraction
        ?? source.team_interaction
        ?? source.transitionHelp
        ?? source.transition_help
        ?? source.skillCombo
        ?? source.skill_combo,
    ),
    equipmentHelp: assessmentTextList(source.equipmentHelp ?? source.equipment_help ?? source.equipment ?? source.Equipment),
    damageReference: referenceRecords,
  };
};
// 合并角色衔接和装备触发说明，避免把装备单独拆成结果区域或重复展示。
const rotationSupportText = (step) => [...new Set([...(step?.teamSupport || []), ...(step?.equipmentHelp || [])].filter(Boolean))].join("；");
// 将动作结果和技能效果合并成一条适中的说明，避免预览只有“释放 E/Q”。
const rotationEffectText = (step) => {
  const values = [step?.result, ...(step?.effects || [])]
    .map((item) => compactRotationText(item, 110))
    .filter(Boolean);
  return [...new Set(values)].slice(0, 2).join("；");
};
// 把武器、圣遗物或装备被动单独展示，避免用户误以为收益来自元素反应。
const rotationEquipmentText = (step) => [...new Set((step?.equipmentHelp || [])
  .map((item) => compactRotationText(item, 120))
  .filter(Boolean))].slice(0, 1).join("；");
// 将上一位角色留下的效果和下一位角色的反应目的压缩成一条衔接说明。
const rotationHandoffText = (step) => [...new Set((step?.teamSupport || [])
  .map((item) => compactRotationText(item, 130))
  .filter(Boolean))].slice(0, 2).join("；");
// 旧响应没有 summary 时，把动作结果、角色帮助和装备触发合并为一段简短说明。
const buildRotationSummary = (step, nextStep) => {
  if (!step) return "";
  // 优先使用后端根据角色和动作生成的摘要，仅在旧响应缺失时回退拼接。
  if (step.summary) return compactRotationText(step.summary, 90);
  const character = String(step.character || "当前角色").trim();
  const move = compactRotationText(step.move || humanizeRotationMove(step.action), 45);
  const result = compactRotationText(step.result, 45);
  const support = compactRotationText(rotationSupportText(step), 45);
  const fragments = [];
  if (move) fragments.push(`${character}${move}`);
  if (result) fragments.push(result);
  if (support) fragments.push(support);
  if (!fragments.length) fragments.push(`${character}执行当前动作`);
  // 角色发生切换时补一句承接关系，让用户知道下一步为什么接上来。
  if (nextStep?.character && nextStep.character !== step.character) {
    fragments.push(`随后切换到${nextStep.character}`);
  }
  return compactRotationText(fragments.join("，"), 90);
};
// 将策略评估整理成三个结果区域所需的最小字段，缺失评估时返回空值以兼容旧接口。
const aiStrategyAssessment = computed(() => {
  const raw = aiCandidate.value?.strategyAssessment ?? aiCandidate.value?.strategy_assessment;
  if (!raw || typeof raw !== "object") {
    // 旧版后端没有 strategyAssessment 时，面板候选仍使用 Actions 生成兼容时间线。
    const candidateCharacters = aiCandidate.value?.selectedCharacters;
    const panelContext = aiCandidate.value?.mode === "panel-generate"
      || (aiCandidate.value?.mode === "refine"
        && (panelStrategyTeamActive.value || (Array.isArray(candidateCharacters) && candidateCharacters.length >= 1 && candidateCharacters.length <= 4)));
    if (!panelContext) return null;
    return {
      rotationSummary: "按策略优先级展示实际出招顺序；条件不满足时会进入下一条动作。",
      rotationSteps: [],
      cycleStatus: "无法确认",
      cycleSummary: "旧接口没有返回循环评估，当前只展示策略动作顺序。",
      cycleRisks: [],
      damageSummary: "旧接口没有返回本地验证伤害结果。",
      verifiedDamage: [],
      reactionSummary: [],
      weaponContributions: [],
      artifactContributions: [],
    };
  }
  return {
    rotationSummary: String(raw.rotationSummary ?? raw.rotation_summary ?? "").trim(),
    rotationSteps: Array.isArray(raw.rotationSteps ?? raw.rotation_steps)
      ? (raw.rotationSteps ?? raw.rotation_steps).map((step, index) => normalizeRotationStep(step, index + 1))
      : [],
    cycleStatus: String(raw.cycleStatus ?? raw.cycle_status ?? "无法确认").trim() || "无法确认",
    cycleSummary: String(raw.cycleSummary ?? raw.cycle_summary ?? "").trim(),
    cycleRisks: assessmentTextList(raw.cycleRisks ?? raw.cycle_risks),
    damageSummary: String(raw.damageSummary ?? raw.damage_summary ?? "").trim(),
    verifiedDamage: assessmentRecordList(raw.verifiedDamage ?? raw.verified_damage),
    reactionSummary: assessmentTextList(raw.reactionSummary ?? raw.reaction_summary),
    weaponContributions: assessmentRecordList(raw.weaponContributions ?? raw.weapon_contributions),
    artifactContributions: assessmentRecordList(raw.artifactContributions ?? raw.artifact_contributions),
  };
});
// 旧接口把装备作用单独放在 assessment 中，回退时按步骤角色合并到出招说明里。
const mergeRotationEquipmentHelp = (step) => {
  const existing = assessmentTextList(step?.equipmentHelp);
  if (existing.length) return existing;
  const character = String(step?.character ?? "").trim();
  if (!character || !aiStrategyAssessment.value) return existing;
  const weaponHelp = (aiStrategyAssessment.value.weaponContributions || [])
    .filter((item) => String(item.character ?? "").trim() === character)
    .map((item) => {
      const weapon = item.weapon || item.name || "武器";
      const passive = item.passiveEffect || item.teamValue || item.benefit || item.effect;
      return passive ? `${weapon}：${passive}` : "";
    });
  const artifactHelp = (aiStrategyAssessment.value.artifactContributions || [])
    .filter((item) => String(item.character ?? "").trim() === character)
    .map((item) => {
      const sets = item.set || item.name || (Array.isArray(item.sets) ? item.sets.join("、") : "圣遗物");
      const value = item.teamValue || item.benefit || item.effect || item.summary;
      return value ? `${sets}：${value}` : "";
    });
  return [...weaponHelp, ...artifactHelp].filter(Boolean);
};
// 新后端优先使用 rotationSteps，旧响应则按动作优先级生成可读的回退时间线。
const aiRotationSteps = computed(() => {
  const assessmentSteps = aiStrategyAssessment.value?.rotationSteps || [];
  if (assessmentSteps.length) {
    const steps = [...assessmentSteps]
      .sort((left, right) => left.order - right.order)
      .map((step) => ({ ...step, equipmentHelp: mergeRotationEquipmentHelp(step) }));
    return steps.map((step, index) => ({
      ...step,
      summary: buildRotationSummary(step, steps[index + 1]),
    }));
  }
  const actions = aiCandidate.value?.strategy?.Actions;
  if (!Array.isArray(actions)) return [];
  return actions
    .map((action, index) => ({
      ...normalizeRotationStep({
        order: Number(action?.Index) || index + 1,
        character: action?.Character,
        actionName: action?.Name,
        trigger: typeof action?.Condition === "string" ? action.Condition : action?.Condition?.Expression,
        Action: action?.Action,
      }, index + 1),
      // 旧接口回退时也按同一 Index 下的 MorePriorities 还原优先路径。
      priority: Array.isArray(action?.MorePriorities)
        ? action.MorePriorities.reduce((value, item) => Math.min(value, Number(item?.Priority) || Number.MAX_SAFE_INTEGER), Number.MAX_SAFE_INTEGER)
        : Number.MAX_SAFE_INTEGER,
      sourceOrder: index,
    }))
    .sort((left, right) => left.order - right.order || left.priority - right.priority || left.sourceOrder - right.sourceOrder)
    .map((step, index, orderedSteps) => ({
      ...step,
      order: index + 1,
      equipmentHelp: mergeRotationEquipmentHelp(step),
      summary: buildRotationSummary(
        { ...step, equipmentHelp: mergeRotationEquipmentHelp(step) },
        orderedSteps[index + 1],
      ),
    }));
});
// 使用后端的循环概要，旧响应没有概要时保持时间线简洁。
const aiRotationSummary = computed(() => compactRotationText(aiStrategyAssessment.value?.rotationSummary || "", 120));
// 将循环状态映射到稳定、风险和未知三种界面颜色，避免直接展示后端枚举值。
const aiCycleStatusColor = computed(() => {
  const status = aiStrategyAssessment.value?.cycleStatus || "无法确认";
  if (/可循环|稳定|stable|success|ok/iu.test(status)) return "success";
  if (/风险|risk|warning/iu.test(status)) return "warning";
  return "default";
});
// 循环状态使用中文兜底，确保旧模型返回英文枚举时用户仍能看懂。
const aiCycleStatusLabel = computed(() => {
  const status = aiStrategyAssessment.value?.cycleStatus || "无法确认";
  if (/可循环|稳定|stable|success|ok/iu.test(status)) return "可循环";
  if (/风险|risk|warning/iu.test(status)) return "存在风险";
  return "无法确认";
});
// 只有面板策略的微调阶段继续使用已选角色限制，避免普通新建或 TXT 转换继承旧队伍状态。
const panelTeamValidationActive = computed(
  () => panelStrategyTeamActive.value && aiMode.value === "refine",
);
// 统一动作说明的显示格式，兼容后端返回数组或缺少可选字段的情况。
const aiActionExplanations = computed(() => {
  const explanations = aiCandidate.value?.actionExplanations ?? aiCandidate.value?.action_explanations;
  if (!Array.isArray(explanations)) return [];
  return explanations
    .filter((item) => item && typeof item === "object")
    .map((item) => ({
      actionName: String(item.actionName ?? item.action_name ?? "").trim(),
      character: String(item.character ?? "").trim(),
      reason: String(item.reason ?? "").trim(),
      panelEvidence: Array.isArray(item.panelEvidence)
        ? item.panelEvidence.filter(Boolean).join("；")
        : String(item.panelEvidence ?? item.panel_evidence ?? "").trim(),
    }))
    .filter((item) => item.actionName || item.reason || item.panelEvidence);
});
// 读取后端队伍证据并生成元素人数摘要，避免把解释写入策略 JSON。
const aiTeamAnalysis = computed(() => {
  const analysis = aiCandidate.value?.teamAnalysis;
  return analysis && typeof analysis === "object" ? analysis : null;
});
// 将队伍元素人数压缩成预览标题，方便用户确认共鸣来源。
const teamElementSummary = computed(() => {
  const counts = aiTeamAnalysis.value?.elementCounts;
  if (!counts || typeof counts !== "object") return "";
  return Object.entries(counts)
    .filter(([, count]) => Number(count) > 0)
    .map(([element, count]) => `${element}×${count}`)
    .join("、");
});

const knownCharacterSet = computed(() =>
  new Set(characterOptions.value.map((option) => option.value)),
);

const actionNameSet = computed(() => {
  const names = new Set();
  strategyActions.value.forEach((action) => {
    const name = action.Name.trim().toLowerCase();
    if (name) names.add(name);
  });
  return names;
});

// 下拉展示原始动作名，校验集合仍使用小写以兼容 BetterGI 的动作名匹配规则。
const actionNameOptions = computed(() => [...new Set(
  strategyActions.value
    .map((action) => String(action?.Name || "").trim())
    .filter(Boolean),
)].map((name) => ({ value: name, label: name })));

const expressionValidationOptions = computed(() => ({
  actionNames: actionNameSet.value,
  strictReferences: true, // 明确引用不存在的动作时阻止保存，而不是仅提示警告。
  // 应用面板策略后的微调继续限制条件函数只能引用同一队伍。
  knownCharacters: panelTeamValidationActive.value
    ? new Set(selectedCharacters.value)
    : knownCharacterSet.value,
}));

// 每个动作节点的结构化诊断：按字段分区，供行内提示与全局校验列表复用。
const actionDiagnostics = computed(() => {
  const diagnostics = new Map();
  const nameCounts = new Map();
  strategyActions.value.forEach((action) => {
    const name = action.Name.trim().toLowerCase();
    if (name) nameCounts.set(name, (nameCounts.get(name) || 0) + 1);
  });

  strategyActions.value.forEach((action) => {
    const sections = { name: [], character: [], commands: [], condition: [], priorities: [] };
    const warnings = [];
    const name = action.Name.trim();

    if (name && !isValidActionName(name)) {
      sections.name.push("名称不能使用空格、逗号、运算符、纯数字或内置条件函数名");
    } else if (name && (nameCounts.get(name.toLowerCase()) || 0) > 1) {
      warnings.push("动作名重复，count/since 引用会混淆");
    } else if (!name) {
      warnings.push("动作名称为空，不能通过名称引用该动作的执行历史");
    }

    validateActionCommands(action.Action, { allowEmpty: true }).errors.forEach((error) => {
      sections.commands.push(error.message);
    });
    if (action.EnsureCast && !/(?:^|,)(?:e|skill)(?:\(|,|$)/iu.test(String(action.Action || ""))) {
      warnings.push("EnsureCast 已开启，但当前动作没有 E/skill 指令");
    }

    if (PSEUDO_CHARACTER_NAMES.has(normalizePseudoCharacterName(action.Character))) {
      sections.character.push(`不能使用「${action.Character}」，请选择具体角色`);
    } else if (
      panelTeamValidationActive.value &&
      action.Character &&
      !selectedCharacters.value.includes(action.Character)
    ) {
      sections.character.push(`面板策略只能使用已选角色：${selectedCharacters.value.join("、")}`);
    } else if (action.Character && knownCharacterSet.value.size && !knownCharacterSet.value.has(action.Character)) {
      warnings.push(`角色「${action.Character}」不在角色目录中，请确认名称`);
    }

    const options = expressionValidationOptions.value;
    const conditionResult = validateConditionExpression(action.Condition.Expression, options);
    conditionResult.errors.forEach((item) => sections.condition.push(item));
    conditionResult.warnings.forEach((item) => warnings.push(`触发条件：${item}`));
    if (!action.Character && conditionUsesImplicitCharacter(action.Condition.Expression)) {
      sections.condition.push("执行角色为空时不能使用无角色参数的 E/Q/在场条件");
    }

    action.MorePriorities.forEach((item, priorityIndex) => {
      const label = `额外优先级 ${priorityIndex + 1}`;
      const result = validateConditionExpression(item.Expression, options);
      result.errors.forEach((message) => sections.priorities.push(`${label}：${message}`));
      result.warnings.forEach((message) => warnings.push(`${label}：${message}`));
      if (!item.Expression.trim()) {
        sections.priorities.push(`${label}缺少条件`);
      }
      if (!action.Character && conditionUsesImplicitCharacter(item.Expression)) {
        sections.priorities.push(`${label}：执行角色为空时不能使用无角色参数的 E/Q/在场条件`);
      }
    });

    const errors = [
      ...sections.name,
      ...sections.character,
      ...sections.commands,
      ...sections.condition,
      ...sections.priorities,
    ];
    diagnostics.set(action.id, { sections, errors, warnings });
  });
  return diagnostics;
});

const diagnosticsFor = (action) =>
  actionDiagnostics.value.get(action?.id) ?? {
    sections: { name: [], character: [], commands: [], condition: [], priorities: [] },
    errors: [],
    warnings: [],
  };

const activeActionDiagnostics = computed(() => diagnosticsFor(activeAction.value));
const activeActionNameErrors = computed(() => activeActionDiagnostics.value.sections.name);
const activeActionCharacterErrors = computed(() => activeActionDiagnostics.value.sections.character);
const activeActionCommandErrors = computed(() => activeActionDiagnostics.value.sections.commands);
const activeActionConditionErrors = computed(() => activeActionDiagnostics.value.sections.condition);
const activeActionConditionWarnings = computed(() =>
  activeActionDiagnostics.value.warnings.filter((item) => item.startsWith("触发条件")),
);

// 为每条战前动作提供与动作节点一致的行内诊断。
const preActionErrors = computed(() => preActions.value.map((item) => validatePreAction(item.value)));

// 运行调度级静态分析，提前提示分支遮蔽和按键未释放风险。
const strategyDiagnostics = computed(() => analyzeCombatStrategy(strategyActions.value));

// 用最后一次保存快照判断当前是否存在未写入 BetterGI 的修改。
const isDirty = computed(() => (savedDocumentSnapshot.value || blankSnapshot.value) !== jsonContent.value || savedFileName.value !== strategyFileName.value);

// 文档文本或名称变化时单调递增 revision，供聊天建议检测过期基线。
let lastRevisionSource = "";
watch([jsonContent, strategyFileName], ([content, name]) => {
  const source = `${name}\u0000${content}`;
  if (source !== lastRevisionSource) {
    lastRevisionSource = source;
    documentRevision.value += 1;
  }
}, { immediate: true, flush: "sync" });

// 统一提供策略助手使用的完整快照，内容始终为 JSON 对象。
const getAssistantSnapshot = () => ({
  document: {
    id: documentId.value,
    revision: documentRevision.value,
    format: "json",
    fileName: strategyFileName.value,
    content: cloneJsonValue(strategyDocument.value, {}),
    dirty: isDirty.value,
  },
  team: {
    characters: selectedCharacters.value.length ? [...selectedCharacters.value] : [...strategyCharacterNames.value],
    selectedTeams: (teamOrigin.value?.selectedTeams || []).map((team) => [...team.characters]),
    scenario: aiScenario.value,
  },
  context: strategySourceFields(sourceSelection.value),
  diagnostics: [
    ...(validationErrors.value.length ? repairDiagnostics.value || [] : []),
    ...validationErrors.value.map((message) => ({ severity: "error", message })),
    ...compatibilityWarnings.value.map((message) => ({ severity: "warning", message })),
  ],
  focus: { character: activeAction.value?.Character || "", actionName: activeAction.value?.Name || "" },
});

const validationErrors = computed(() => {
  const errors = [];
  if (fileNameError.value) errors.push(fileNameError.value);
  if (!strategyInfo.name.trim()) errors.push("请填写策略名称");
  if (!strategyActions.value.length) errors.push("至少需要一个动作节点");
  if (rejectedDrafts.has(jsonContent.value)) errors.push("这是未通过校验的原始草稿，请按诊断修改策略正文后再保存");

  strategyActions.value.forEach((action, index) => {
    const label = action.Name.trim() || `动作 ${index + 1}`;
    diagnosticsFor(action).errors.forEach((message) => errors.push(`${label}：${message}`));
  });

  const configKeys = new Set();
  configItems.value.forEach((item, index) => {
    const key = item.key.trim();
    if (!key) errors.push(`自定义配置第 ${index + 1} 行缺少配置键`);
    else if (configKeys.has(key)) errors.push(`自定义配置键重复：${key}`);
    else configKeys.add(key);
  });

  preActionErrors.value.forEach((error, index) => {
    if (error) errors.push(`第 ${index + 1} 条战前动作：${error}`);
  });
  // 修复态额外检查动作遮蔽、角色引用和执行字段，编辑时持续更新保存许可。
  if (repairDiagnostics.value !== null) {
    const actions = strategyDocument.value.Actions;
    errors.push(...validateGeneratedCombatStrategy(strategyDocument.value, { knownCharacters: knownCharacterSet.value }));
    if (preActions.value.length > 20) errors.push("战前动作不能超过 20 条");
    const codes = new Set(repairDiagnostics.value.map((item) => item?.code ?? item?.Code));
    if (codes.has("FINISH_CHECK_REQUIRED") && !strategyHasCheck.value) errors.push("需要添加可执行的结束检测 check");
    errors.push(...strategyDiagnostics.value.filter((item) => /按键/u.test(item)));
    if (codes.has("INDEX_DUPLICATE") && new Set(actions.map((action) => action.Index)).size !== actions.length) errors.push("请修正重复的动作优先级 Index");
    if (codes.has("CHECK_CADENCE")) {
      const cadenceError = validateRepairCheckCadence(actions);
      if (cadenceError) errors.push(cadenceError);
    }
    if (codes.has("TEAM_COVERAGE")) {
      const missing = selectedCharacters.value.filter((name) => !strategyCharacterNames.value.includes(name));
      if (missing.length) errors.push(`队伍缺少动作：${missing.join("、")}`);
    }
    if (codes.has("CHARACTER_NOT_SELECTED") && selectedCharacters.value.length) {
      const extras = strategyCharacterNames.value.filter((name) => !selectedCharacters.value.includes(name));
      if (extras.length) errors.push(`使用了所选队伍之外的角色：${extras.join("、")}`);
    }
  }
  return [...new Set(errors)];
});

const compatibilityWarnings = computed(() => {
  const modernFunctions = new Set();
  const duplicateIndexes = new Set();
  const seenIndexes = new Set();

  strategyActions.value.forEach((action) => {
    const expressions = [
      action.Condition.Expression,
      ...action.MorePriorities.map((item) => item.Expression),
    ];
    expressions.forEach((expression) => {
      extractConditionFunctionNames(expression).forEach((name) => {
        if (MODERN_CONDITION_NAMES.has(name)) modernFunctions.add(name);
      });
    });

    const index = Number(action.Index) || 0;
    if (seenIndexes.has(index)) duplicateIndexes.add(index);
    seenIndexes.add(index);
  });

  const warnings = [];
  if (modernFunctions.size) {
    warnings.push(
      `条件函数 ${[...modernFunctions].sort().join("、")} 需要 BetterGI ${MODERN_CONDITION_VERSION}+`,
    );
  }
  if (duplicateIndexes.size) {
    warnings.push(
      `重复 Actions.Index 需要 BetterGI 0.63.0+，重复值：${[...duplicateIndexes].sort((a, b) => a - b).join("、")}`,
    );
  }
  if (
    strategyActions.value.length &&
    !strategyHasExecutableCheck(
      strategyActions.value.map((action) => ({
        Action: action.Action,
        Condition: { Expression: action.Condition.Expression },
        MorePriorities: action.MorePriorities,
      })),
    )
  ) {
    warnings.push(
      "未检测到可执行的 check 指令：BetterGI 主循环不会在敌人死亡后自动停止，建议至少一个动作包含 check",
    );
  }
  warnings.push(...strategyDiagnostics.value);
  return warnings;
});

const canSave = computed(() => !saving.value && !loadingExisting.value && !universalLoading.value && validationErrors.value.length === 0);

// 重算面板的两角色检测节奏，按 Index 和额外优先级顺序检查。
function validateRepairCheckCadence(actions) {
  const priority = (action) => Math.min(...action.MorePriorities.map((item) => item.Priority), Infinity);
  const ordered = [...actions].sort((a, b) => a.Index - b.Index || priority(a) - priority(b));
  let character = "";
  let segments = 0;
  let groups = 0;
  for (const action of ordered) {
    const commands = splitActionCommands(action.Action).map((command) => command.trim().toLowerCase().split("(")[0]);
    if (action.Character && action.Character !== character && commands.some((command) => command !== "check")) {
      character = action.Character;
      segments += 1;
    }
    const check = commands.indexOf("check");
    if (segments > 2 || (check >= 0 && (segments !== 2 || commands.slice(check + 1).some((command) => command !== "wait")))) {
      return `「${action.Name}」：请在每两个连续角色段结束后执行一次 check，之后仅可接 wait`;
    }
    if (check >= 0) {
      groups += 1;
      segments = 0;
      character = "";
    }
  }
  return segments > 1 || (!groups && !segments) ? "请在每两个连续角色段结束后执行一次 check" : "";
}

// 已应用队伍优先使用生成时的来源，避免切换全局账号后误用其他面板。
const sourceSelection = computed(() => teamOrigin.value || props.strategyContext || props);

// 生成保留队伍槽位、标签和成员；聊天快照单独投影出成员数组。
const createTeamOrigin = (source = {}) => ({
  ...strategySourceFields({
    dataSource: source.dataSource || props.strategyContext?.dataSource || props.dataSource,
    moongazerUid: source.moongazerUid ?? (props.strategyContext?.moongazerUid || props.moongazerUid),
    mysSelection: source.mysSelection ?? props.strategyContext?.mysSelection ?? props.mysSelection,
  }),
  scenario: source.scenario || aiScenario.value,
  selectedTeams: cloneJsonValue(source.selectedTeams || [], []).filter((team) => Array.isArray(team?.characters)),
});
const useTeamOrigin = (origin, characters) => {
  teamOrigin.value = origin;
  selectedCharacters.value = [...new Set(origin.selectedTeams.length ? origin.selectedTeams.flatMap((team) => team.characters) : characters || [])];
  aiScenario.value = origin.scenario;
  panelStrategyTeamActive.value = true;
};

// 抽屉契约：AI、预览和诊断共用现有响应式状态，不复制业务请求。
const openAIDrawer = (mode = "generate") => {
  if (["generate", "refine", "panel-generate", "game-teams", "convert"].includes(mode)) {
    aiMode.value = mode;
    wizardSource.value = mode;
  }
  // 打开抽屉只切换展示状态，不重置推荐队伍及其异步暂存名单。
  embeddedDrawerTab.value = "ai";
  embeddedDrawerOpen.value = true;
};
// 工作台和独立页面都可进入游戏队伍入口。
const openBatchPanel = () => {
  openAIDrawer("game-teams");
  if (!props.embedded) wizardStep.value = 2;
};

// 游戏队伍单队或合并多队生成完成时，复用现有候选预览与结论弹窗。
const handleGameTeamCandidate = ({ result, suggestedFileBase, ...source }) => {
  const data = { ...result };
  let prepared;
  try {
    prepared = prepareGeneratedCombatStrategy(data.strategy, { knownCharacters: knownCharacterSet.value });
  } catch (cause) {
    setAIError(cause, data.strategy, source);
    return;
  }
  data.mode = data.mode || "panel-generate";
  data.strategy = prepared.strategy;
  data.warnings = [...new Set([...(data.warnings || []), ...prepared.warnings])];
  data.teamOrigin = createTeamOrigin(source);
  data.suggestedFileBase = suggestedFileBase;
  const unionChars = [...new Set(data.teamOrigin.selectedTeams.flatMap((team) => team.characters))];
  if (unionChars.length) data.selectedCharacters = unionChars;
  // 新候选到达后清除上一次批量生成留下的错误草稿。
  aiRequestError.value = failedDraft.value = null;
  showCandidate(data);
};

// 游戏队伍生成失败沿用 AI 错误面板，保留结构化失败草稿供修正。
const handleGameTeamError = ({ error, source }) => setAIError(error, null, source);

// 从逐队批量结果中把某一队策略直接载入中央画布微调。
const handleGameTeamApply = ({ strategy, fileBaseName, selectedCharacters: teamChars, ...source }) => {
  if (!strategy) return;
  // 用替换前的元信息判断画布是否适合采用推荐文件名。
  const useSuggestedName = canAutoNamePrefill();
  try {
    const prepared = prepareGeneratedCombatStrategy(strategy, { knownCharacters: knownCharacterSet.value });
    applyStrategyDocument(prepared.strategy);
    // 逐队结果接管画布后，先前候选和失败信息不再属于此草稿。
    pendingCandidate.value = false;
    aiCandidate.value = aiRequestError.value = failedDraft.value = null;
    if (fileBaseName && useSuggestedName) strategyFileBaseName.value = sanitizePrefillFileName(fileBaseName);
    repairDiagnostics.value = null;
    useTeamOrigin(createTeamOrigin(source), teamChars);
    // 独立页面同步进入可编辑、可保存的结果步骤。
    aiMode.value = wizardSource.value = "refine";
    wizardStep.value = 3;
    embeddedDrawerOpen.value = false;
    message.success(`已载入「${fileBaseName || strategy.Info?.Name || "队伍策略"}」到画布`);
  } catch (cause) {
    setAIError(cause, strategy, source);
  }
};

// 关闭嵌入抽屉时取消当前请求，避免稍后返回的旧候选突然打开预览覆盖用户正在编辑的内容。
const handleEmbeddedDrawerClose = () => {
  if (aiGenerating.value) cancelAIRequest(false);
  embeddedDrawerOpen.value = false;
};

const openPreviewDrawer = (tab = "preview") => {
  drawerDiagnostics.value = Array.isArray(tab) ? cloneJsonValue(tab, []) : [];
  embeddedDrawerTab.value = tab === "diagnostics" || tab === true || Array.isArray(tab) ? "diagnostics" : "preview";
  embeddedDrawerOpen.value = true;
};

// AI 聊天的一键建议进入现有候选通道，始终要求用户再应用到草稿。
const applyAssistantSuggestion = (instruction) => {
  const text = String(instruction || "").trim();
  if (!text) return;
  if (aiGenerating.value) return message.info("已有生成请求，请等待完成或先取消");
  if (!hasMeaningfulDraft.value) return message.info("请先编写或生成策略，再按建议微调");
  openAIDrawer("refine");
  aiInstruction.value = text;
  if (!props.embedded) wizardStep.value = 2;
  void requestAIStrategy();
};

// 根据聊天诊断定位动作并切换到可编辑详情。
const locateAction = (finding) => {
  const name = String(typeof finding === "string" ? finding : finding?.actionName || finding?.action_name || "").trim().toLowerCase();
  const character = String(finding?.character || "").trim();
  const pathIndex = /^Actions\[(\d+)\]/iu.exec(String(finding?.path || ""));
  const action = (name && strategyActions.value.find((item) => String(item.Name || "").trim().toLowerCase() === name && (!character || item.Character === character)))
    || (name && strategyActions.value.find((item) => String(item.Name || "").trim().toLowerCase() === name))
    || (pathIndex && strategyActions.value[Number(pathIndex[1])])
    || (character && strategyActions.value.find((item) => item.Character === character));
  if (!action) return false;
  selectAction(action.id);
  // 分组视图中展开定位到的角色卡片。
  const group = action.Character.trim() || "当前角色";
  if (!expandedCharacterGroups.value.includes(group)) expandedCharacterGroups.value = [...expandedCharacterGroups.value, group];
  embeddedDrawerOpen.value = false;
  // 仅在当前实例中滚动，避免误定位到独立弹窗的同名动作。
  nextTick(() => editorRoot.value?.querySelector('.json-strategy-action-item--active')?.scrollIntoView({ block: 'nearest' }));
  return true;
};

// 快速入口默认按现有策略微调，有草稿时始终把当前文档作为基线。
const startQuickGeneration = (instruction) => {
  const text = String(instruction || "").trim();
  if (!text || aiGenerating.value) return;
  // 预填名单还未应用成策略时，按选定的角色面板起稿。
  const panelSelected = pendingPrefillTeam.value || selectedCharacters.value.length;
  openAIDrawer(hasMeaningfulDraft.value ? "refine" : panelSelected ? "panel-generate" : "generate");
  aiInstruction.value = text;
  quickInstruction.value = "";
  if (!props.embedded) wizardStep.value = 2;
  void requestAIStrategy();
};

const actionErrorCount = (action) => {
  const localCount = diagnosticsFor(action).errors.length;
  if (!repairDiagnostics.value || !validationErrors.value.length) return localCount;
  const path = `Actions[${strategyActions.value.indexOf(action)}]`;
  return localCount + repairDiagnostics.value.filter(item => item?.actionName ? item.actionName === action.Name : item?.path?.startsWith(path)).length;
};

const filterCharacterOption = (input, option) =>
  String(option?.label || option?.value || "")
    .toLowerCase()
    .includes(String(input || "").toLowerCase());

// 选择控件只保留四个不重复的官方角色名，防止粘贴或旧状态绕过数量限制。
const handlePanelCharacterSelection = (names) => {
  pendingPrefillTeam.value = null;
  pendingPrefillMissing.value = [];
  teamOrigin.value = null;
  const allowed = new Set(panelCharacterOptions.value.map((item) => item.value));
  selectedCharacters.value = [...new Set((Array.isArray(names) ? names : []).map(String))]
    .filter((name) => allowed.has(name))
    .slice(0, 4);
};

// 只有新建默认草稿才自动命名，已保存策略或用户自定义名称均保留原内容。
const canAutoNamePrefill = () => {
  const currentName = String(strategyInfo.name || '').trim();
  const defaultNames = new Set(['', 'ABGI JSON 战斗策略', '未命名策略', '未命名草稿']);
  return !savedDocumentSnapshot.value && defaultNames.has(currentName);
};

// 只把当前角色目录中的名称用于生成，同时保留未匹配名称并明确提示用户。
const applyPrefillTeam = (value) => {
  const prefill = normalizePrefillTeam(value);
  if (!prefill.team.length || (prefill.nonce && consumedPrefillNonces.has(prefill.nonce))) return;
  if (prefill.nonce) consumedPrefillNonces.add(prefill.nonce);
  pendingPrefillTeam.value = prefill;
  selectedCharacters.value = [];
  teamOrigin.value = createTeamOrigin({ dataSource: Array.isArray(value) ? undefined : prefill.source, moongazerUid: prefill.uid || undefined, mysSelection: prefill.mysSelection });
  aiMode.value = "panel-generate";
  wizardSource.value = "panel-generate";
  panelStrategyTeamActive.value = true;
  openAIDrawer("panel-generate");
  if (!props.embedded) wizardStep.value = 2;
  if (prefill.teamName && canAutoNamePrefill()) {
    // 同步填充 Info.Name 和文件名，用户之后仍可在元数据栏继续修改。
    strategyInfo.name = prefill.teamName;
    strategyFileBaseName.value = sanitizePrefillFileName(prefill.teamName);
  }
  matchPrefillCharacters();
};

// 目录更新只补做匹配，避免重复改名、切换模式或消费 nonce。
const matchPrefillCharacters = () => {
  const prefill = pendingPrefillTeam.value;
  if (!prefill || !panelCharacterOptions.value.length) return;
  const requested = prefill.team;
  const allowed = new Set(panelCharacterOptions.value.map((item) => item.value));
  const missing = requested.filter((name) => !allowed.has(name));
  pendingPrefillMissing.value = missing;
  selectedCharacters.value = requested.filter((name) => allowed.has(name)).slice(0, 4);
  const warningKey = `${prefill.nonce}:${prefill.source}:${prefill.uid}:${missing.join("|")}`;
  if (missing.length && warningKey !== lastPrefillWarningKey.value) {
    lastPrefillWarningKey.value = warningKey;
    message.warning(`推荐队伍中有角色未在当前策略上下文中匹配到：${missing.join("、")}；已保留在预填名单中`);
  }
};

// 集中分发高级工具栏操作，避免重复铺设图标按钮。
const handleWorkbenchMenuClick = ({ key }) => {
  if (key === "new") resetStrategy();
  else if (key === "import") openImportPicker();
  else if (key === "read") loadGeneratedStrategy();
  else if (key === "copy") copyJSONContent();
  else if (key === "download") downloadJSONContent();
  else if (key === "help") helpVisible.value = true;
};

// TXT 交接在初始化文档和预填队伍后打开，兼容挂载前已传入的内容。
const receiveExternalTxtDraft = (draft) => {
  const content = typeof draft?.content === "string" ? draft.content : "";
  if (!content.trim()) return;
  txtSource.value = content;
  txtSourceFileName.value = String(draft.fileName || "");
  wizardSource.value = "convert";
  aiMode.value = "convert";
  if (props.embedded) openAIDrawer("convert");
  else advancedEditorVisible.value = false;
  wizardStep.value = 2;
};
watch(() => props.externalTxtDraft, receiveExternalTxtDraft);

// 推荐页切入时可能早于角色缓存完成，等目录可用后再填充，避免异步读取清空预填名单。
watch(() => props.prefillTeam, applyPrefillTeam, { deep: true });

// 推荐名单早于角色目录到达时，只在目录可用后补做一次名称匹配。
watch(panelCharacterOptions, matchPrefillCharacters);

// 面板缓存刷新或清空后移除失效角色；不主动触发网络刷新，保留有效的同名选择。
watch(
  [() => props.characterLoaded, () => props.characterRecords],
  ([loaded]) => {
    if (pendingPrefillTeam.value || teamOrigin.value) return;
    const previous = [...selectedCharacters.value];
    if (!loaded && !pendingPrefillTeam.value) {
      selectedCharacters.value = [];
    } else if (loaded) {
      const allowed = new Set(panelCharacterOptions.value.map((item) => item.value));
      selectedCharacters.value = previous.filter((name) => allowed.has(name)).slice(0, 4);
    }
    const removed = previous.filter((name) => !selectedCharacters.value.includes(name));
    if (removed.length) {
      panelStrategyTeamActive.value = false;
      message.warning(`面板缓存已变化，已移除：${removed.join("、")}`);
    }
  },
  { deep: true },
);

// 统一组装 AI 参数，重试时可以完整复用失败请求而不改变用户原始输入。
const buildAIPayload = () => {
  const payload = {
    mode: aiMode.value,
    thinkingLevel: thinkingLevel.value,
    scenario: aiScenario.value,
    ...strategySourceFields(sourceSelection.value),
  };
  if (aiMode.value === "convert") {
    payload.sourceText = txtSource.value;
    payload.sourceFileName = txtSourceFileName.value;
  } else {
    // 面板模式允许不填写额外要求，后端会根据所选角色面板自行分析默认循环。
    payload.instruction = aiInstruction.value.trim();
  }
  if (aiMode.value === "refine") {
      payload.currentStrategy = cloneJsonValue(strategyDocument.value, {});
      // 面板策略应用后，微调请求继续携带原队伍，避免 AI 改用缓存中的其他角色。
      if (panelStrategyTeamActive.value && selectedCharacters.value.length >= 1 && selectedCharacters.value.length <= 4) {
        payload.selectedCharacters = [...selectedCharacters.value];
      }
  }
  if (aiMode.value === "panel-generate") {
      // 只发送角色名和用户补充要求，具体面板资料由后端从权威缓存读取。
      payload.selectedCharacters = [...selectedCharacters.value];
  }
  // 仅传当前策略已应用的分组，目录里未选择的游戏队伍不参与微调。
  if (aiMode.value === "refine" && teamOrigin.value?.selectedTeams.length) {
    payload.selectedTeams = cloneJsonValue(teamOrigin.value.selectedTeams, []);
    delete payload.selectedCharacters;
  }
  return payload;
};

// 主动停止时只结束当前请求，不清空文本输入和已经存在的草稿。
const cancelAIRequest = (showMessage = true) => {
  aiRequestSequence += 1;
  aiAbortController?.abort();
  aiAbortController = null;
  aiGenerating.value = false;
  if (showMessage) message.info("已取消 AI 生成，原输入已保留");
};

const retryAIRequest = () => {
  if (!lastAIPayload.value) return;
  requestAIStrategy(lastAIPayload.value);
};

const retryAIRequestFast = () => {
  if (!lastAIPayload.value) return;
  // none 保持 none；其他等级按高→中、其余→低降档。
  const currentLevel = lastAIPayload.value.thinkingLevel || "low";
  const payload = { ...lastAIPayload.value, thinkingLevel: currentLevel === "none" ? "none" : currentLevel === "high" ? "medium" : "low" };
  thinkingLevel.value = payload.thinkingLevel;
  requestAIStrategy(payload);
};

const requestAIStrategy = async (payloadOverride = null) => {
  // 忽略模板事件误传的 DOM Event，避免把 {"isTrusted":true} 当成请求体发给后端。
  const validOverride = payloadOverride && !(payloadOverride instanceof Event) && typeof payloadOverride === "object"
    ? payloadOverride
    : null;
  if (aiGenerating.value || (!validOverride && !canRequestAIStrategy.value)) return;
  const requestId = ++aiRequestSequence;
  const controller = new AbortController();
  aiAbortController = controller;
  const payload = validOverride ? cloneJsonValue(validOverride, {}) : buildAIPayload();
  const requestMode = payload.mode || aiMode.value;
  const requestCharacters = Array.isArray(payload.selectedCharacters) ? [...payload.selectedCharacters] : [];
  lastAIPayload.value = cloneJsonValue(payload, {});
  pendingCandidate.value = false;
  aiRequestError.value = null;
  failedDraft.value = null;
  aiCandidate.value = null;
  aiPreviewVisible.value = false;
  aiGenerating.value = true;
  try {
    const response = await apiMethods.generateAutoFightStrategyWithAI(payload, controller.signal);
    if (controller.signal.aborted || requestId !== aiRequestSequence) return;
    const data = normalizeResponseData(response);
    const returnedErrorCode = getApiErrorCode(data);
    if (returnedErrorCode || (response?.status && response.status !== "success")) throw response;
    if (requestMode === "panel-generate" || payload.selectedTeams?.length || requestCharacters.length) {
      data.teamOrigin = createTeamOrigin(payload);
      if (requestCharacters.length) data.selectedCharacters = requestCharacters;
    }
    // 无论候选是否需要补充问题，都保存面板队伍供预览和后续应用继续使用。
    if (requestMode === "panel-generate") {
      data.mode = data.mode || "panel-generate";
      data.selectedCharacters = requestCharacters;
    }
    if (data.needsClarification) {
      if (!String(data.clarification || "").trim()) {
        const invalidClarification = new Error("AI 需要补充信息，但没有返回具体问题");
        invalidClarification.errorCode = "AI_OUTPUT_INVALID";
        throw invalidClarification;
      }
      showCandidate(data);
      return;
    }
    if (!data.strategy || !Array.isArray(data.strategy.Actions)) {
      const invalidOutput = new Error("AI 未返回完整战斗策略");
      invalidOutput.errorCode = "AI_OUTPUT_INVALID";
      invalidOutput.data = { failedDraft: data.strategy };
      throw invalidOutput;
    }
    // 自动修复已知旧式衔接，任何剩余错误都在展示候选前拦截。
    let prepared;
    try {
      prepared = prepareGeneratedCombatStrategy(data.strategy, { knownCharacters: knownCharacterSet.value });
    } catch (cause) {
      cause.errorCode = cause.errorCode || "AI_REPAIR_FAILED";
      cause.data = { failedDraft: data.strategy, diagnostics: validateGeneratedCombatStrategy(data.strategy, { knownCharacters: knownCharacterSet.value }) };
      throw cause;
    }
    data.strategy = prepared.strategy;
    data.warnings = [...new Set([...(data.warnings || []), ...prepared.warnings])];
    showCandidate(data);
  } catch (error) {
    if (controller.signal.aborted || error?.name === "CanceledError" || error?.code === "ERR_CANCELED" || requestId !== aiRequestSequence) return;
    setAIError(error, null, payload);
  } finally {
    if (requestId === aiRequestSequence) {
      aiGenerating.value = false;
      aiAbortController = null;
    }
  }
};

// 诊断数据允许服务端返回字符串或结构化字段，界面完整保留可读信息。
const diagnosticText = (item) => {
  if (typeof item === "string") return item;
  const location = [item?.actionName, item?.path, item?.code].filter(Boolean).join(" · ");
  return [location, item?.message, item?.expression, item?.signature].filter(Boolean).join("：") || JSON.stringify(item);
};

// 服务端直接返回原始策略对象；本地执行校验失败也保留候选和完整诊断。
const setAIError = (error, localStrategy = null, source = null) => {
  const details = extractAIErrorDetails(error);
  const rawStrategy = details.failedDraft || localStrategy;
  const localErrors = localStrategy ? validateGeneratedCombatStrategy(localStrategy, { knownCharacters: knownCharacterSet.value }) : [];
  const diagnostics = [...details.diagnostics, ...details.warnings, ...localErrors];
  const text = requestErrorMessage(error, "AI 战斗策略生成失败");
  aiRequestError.value = { message: text, diagnostics };
  failedDraft.value = rawStrategy ? { strategy: cloneJsonValue(rawStrategy, {}), diagnostics, source } : null;
  message.error(text);
};

// 失败草稿仅进入编辑器并受本地完整校验约束，验证未通过时保存按钮保持禁用。
const loadFailedDraft = () => {
  if (!failedDraft.value?.strategy) return;
  try {
    const draft = failedDraft.value;
    applyStrategyDocument(draft.strategy, { allowIncomplete: true });
    pendingCandidate.value = false;
    aiCandidate.value = null;
    rejectedDrafts.add(jsonContent.value);
    repairDiagnostics.value = draft.diagnostics;
    // 优先定位首个有路径的错误；缺少文件名时同步展开设置。
    const first = draft.diagnostics.find(item => item?.actionName || item?.path?.startsWith('Actions['));
    if (first) locateAction(first);
    if (fileNameError.value) metaExpanded.value = true;
    if (draft.source && (draft.source.selectedTeams?.length || draft.source.selectedCharacters?.length)) {
      useTeamOrigin(createTeamOrigin(draft.source), draft.source.selectedCharacters);
    }
    aiMode.value = "refine";
    openAdvancedStrategyEditor();
    failedDraft.value = null;
    aiRequestError.value = null;
    embeddedDrawerOpen.value = false;
    message.info("失败草稿已载入；请按校验提示修正后再保存");
  } catch (error) {
    message.error(error?.message || "失败草稿无法载入");
  }
};

const applyAIStrategy = () => {
  if (!aiCandidate.value?.strategy || aiCandidate.value.needsClarification) return;
  try {
    const candidate = cloneJsonValue(aiCandidate.value.strategy, {});
    const diff = aiDiff.value;
    const allDiffKeys = aiDiffSelectionOptions.value.map((item) => item.value);
    const selectedDiffKeys = new Set(aiSelectedDiffKeys.value);
    const applyPartial = diff && !diff.identical && selectedDiffKeys.size < allDiffKeys.length;
    let strategyToApply = candidate;
    if (applyPartial) {
      if (!selectedDiffKeys.size) {
        message.warning("请至少选择一项 AI 修改");
        return;
      }
      // 局部应用仅合并勾选的字段和动作，排序选项不会隐式添加或移除动作。
      const actionName = (action, index) => String(action?.Name || `动作-${index + 1}`).trim().toLowerCase();
      const candidateByName = new Map(candidate.Actions.map((action, index) => [actionName(action, index), action]));
      const selectedRemoved = new Set(diff.removed
        .filter((action) => selectedDiffKeys.has(action.__diffKey))
        .map((action, index) => actionName(action, action.__diffIndex ?? index)));
      const selectedChanged = new Set(diff.changed
        .filter((action) => selectedDiffKeys.has(action.__diffKey))
        .map((action, index) => actionName(action, action.__diffIndex ?? index)));
      const mergedActions = strategyDocument.value.Actions
        .map((action, index) => {
          const name = actionName(action, index);
          if (selectedRemoved.has(name)) return null;
          if (selectedChanged.has(name) && candidateByName.has(name)) return candidateByName.get(name);
          return action;
        })
        .filter(Boolean);
      diff.added.forEach((action) => {
        if (selectedDiffKeys.has(action.__diffKey)) {
          const cleanAction = Object.fromEntries(Object.entries(action).filter(([key]) => !key.startsWith("__diff")));
          mergedActions.push(cleanAction);
        }
      });
      const info = { ...strategyDocument.value.Info };
      for (const field of diff.info) {
        if (!selectedDiffKeys.has(field.key)) continue;
        if (Object.hasOwn(candidate.Info || {}, field.name)) info[field.name] = candidate.Info[field.name];
        else delete info[field.name];
      }
      let orderedActions = mergedActions;
      if (selectedDiffKeys.has("order")) {
        const candidateNames = new Set(candidate.Actions.map(actionName));
        const mergedByName = new Map(mergedActions.map((action, index) => [actionName(action, index), action]));
        const reordered = candidate.Actions.map(actionName).map((key) => mergedByName.get(key)).filter(Boolean);
        // 未出现在候选中且未勾选移除的动作留在合并后的原槽位。
        let next = 0;
        orderedActions = mergedActions.map((action, index) => candidateNames.has(actionName(action, index)) ? reordered[next++] : action);
      }
      strategyToApply = { ...strategyDocument.value, Info: info, Actions: orderedActions };
    }
    // 局部勾选可能删掉其他条件引用的动作，因此合并结果也必须再次通过校验。
    const errors = validateGeneratedCombatStrategy(strategyToApply, { knownCharacters: knownCharacterSet.value });
    if (errors.length) throw new Error(errors.join("；"));
    const autoName = !strategyFileBaseName.value.trim() ? aiCandidate.value.suggestedFileBase || aiRecommendedFileName.value : "";
    applyStrategyDocument(strategyToApply);
    // 局部应用可能保留原失败草稿的规则问题，继续执行修复态检查。
    if (!applyPartial) repairDiagnostics.value = null;
    pendingPrefillTeam.value = null;
    pendingPrefillMissing.value = [];
    // 面板候选应用后保留已选角色，后续微调自动复用这组面板资料。
    if (aiCandidate.value.teamOrigin) useTeamOrigin(aiCandidate.value.teamOrigin, aiCandidate.value.selectedCharacters);
    else if (!applyPartial) {
      selectedCharacters.value = [];
      teamOrigin.value = null;
      panelStrategyTeamActive.value = false;
    }
    // 用户没有自定义文件名时，直接采用 AI 根据策略名称生成的推荐文件名。
    if (autoName) strategyFileBaseName.value = sanitizePrefillFileName(autoName);
    pendingCandidate.value = false;
    aiPreviewVisible.value = false;
    aiMode.value = "refine";
    wizardSource.value = "refine";
    wizardStep.value = 3;
    embeddedDrawerOpen.value = false;
    message.success(applyPartial ? "已将选中的 AI 修改应用到编辑器，尚未写入 BetterGI" : "策略仅已应用到编辑器，尚未写入 BetterGI");
  } catch (error) {
    message.error(error?.message || "AI 策略无法应用到编辑器");
  }
};

const applyUniversalStrategy = async () => {
  if (universalLoading.value) return;
  const operation = documentOperation;
  const revision = documentRevision.value;
  universalLoading.value = true;
  try {
    const response = await api.get("/api/autoFightStrategy/universal-json", { signal: documentController.signal });
    if (operation !== documentOperation || revision !== documentRevision.value) return;
    const data = normalizeResponseData(response);
    if (!data.strategy || !Array.isArray(data.strategy.Actions)) {
      throw new Error("后端未返回完整的万能战斗策略");
    }

    // 万能预设在当前文件内替换草稿，同时取消基于旧草稿生成的候选。
    cancelAIRequest(false);
    resetAssistantAndTeamState();
    applyStrategyDocument(data.strategy);
    const characterCount = Number(data.characterCount) || strategyCharacterNames.value.length;
    const actionCount = Number(data.actionCount) || strategyActions.value.length;
    const profileStats = data.profileStats && typeof data.profileStats === "object" ? data.profileStats : {};
    universalProfileStats.value = {
      characterCount,
      shieldCount: Number(profileStats.shieldCount) || 0,
      healerCount: Number(profileStats.healerCount) || 0,
      claymoreCount: Number(profileStats.claymoreCount) || 0,
      attackProfileCount: Number(profileStats.attackProfileCount) || 0,
      energyAttackCount: Number(profileStats.energyAttackCount) || 0,
      specialRotationCount: Number(profileStats.specialRotationCount) || 0,
    };
    wizardSource.value = "generate";
    wizardStep.value = 3;
    message.success(
      `已应用角色特性感知策略：${characterCount} 名角色，${actionCount} 个动作；JSON 文件名保持不变`,
    );
  } catch (error) {
    if (operation === documentOperation) message.error(requestErrorMessage(error, "万能战斗策略读取失败"));
  } finally {
    if (operation === documentOperation) universalLoading.value = false;
  }
};

const selectAction = (id) => {
  // 切换节点时结束上一节点尚未提交的指令编辑。
  if (selectedActionId.value !== id) commandEdit.visible = false;
  selectedActionId.value = id;
  editorTab.value = "action";
};

const addAction = () => {
  const action = createAction({ Name: `动作-${strategyActions.value.length + 1}` });
  strategyActions.value.push(action);
  selectAction(action.id);
};

const addCharacterTemplate = () => {
  const character = String(templateCharacter.value || "").trim();
  if (!character) return;
  const burstAction = createAction({
    Name: `${character}-元素爆发`,
    Character: character,
    Action: "burst",
    Condition: { Expression: "q-ready()" },
  });
  const skillAction = createAction({
    Name: `${character}-元素战技`,
    Character: character,
    Action: "skill",
    Condition: { Expression: "e-ready()" },
    EnsureCast: true,
  });
  strategyActions.value.push(burstAction, skillAction);
  selectAction(burstAction.id);
  message.success(`已添加 ${character} 的 Q、E 动作节点`);
};

const moveActiveAction = (offset) => {
  const sourceIndex = activeActionIndex.value;
  const targetIndex = sourceIndex + offset;
  if (sourceIndex < 0 || targetIndex < 0 || targetIndex >= strategyActions.value.length) return;
  const next = [...strategyActions.value];
  const [action] = next.splice(sourceIndex, 1);
  next.splice(targetIndex, 0, action);
  strategyActions.value = next;
};

const duplicateActiveAction = () => {
  if (!activeAction.value) return;
  const source = activeAction.value;
  const copy = createAction({
    ...source,
    id: nextId("action"),
    Name: source.Name ? `${source.Name}-副本` : "动作副本",
    Condition: { ...source.Condition },
    Index: Number(source.Index) + 1,
    MorePriorities: source.MorePriorities.map((item) => ({ ...item, id: nextId("priority") })),
  });
  strategyActions.value.splice(activeActionIndex.value + 1, 0, copy);
  selectAction(copy.id);
};

const removeActiveAction = () => {
  const index = activeActionIndex.value;
  if (index < 0) return;
  strategyActions.value.splice(index, 1);
  selectedActionId.value = strategyActions.value[Math.min(index, strategyActions.value.length - 1)]?.id || "";
};

const applyConditionPreset = (expression) => {
  if (!activeAction.value) return;
  const current = activeAction.value.Condition.Expression.trim();
  if (!current || current === "true" || expression === "true") {
    activeAction.value.Condition.Expression = expression;
    return;
  }
  activeAction.value.Condition.Expression = `${current} && ${expression}`;
};

const appendActionCommand = (command) => {
  if (!activeAction.value || !command) return;
  const commands = splitActionCommands(activeAction.value.Action);
  activeAction.value.Action = [...commands, command].join(",");
};

// 从当前编辑中的指令读取可调整的秒数参数，覆盖 attack、wait、charge、dash、walk 和方向指令。
const durationCommandTarget = computed(() => {
  if (!commandEdit.visible || commandEdit.index < 0) return null;
  const value = String(commandEdit.value || "").trim();
  const match = /^([a-z]+)\(([^()]*)\)$/iu.exec(value);
  if (!match) return null;
  const name = match[1].toLowerCase();
  const args = match[2].split(",").map((item) => item.trim());
  const durationIndex = name === "walk" ? 1 : 0;
  const durationNames = new Set(["attack", "charge", "wait", "after", "dash", "walk", "w", "a", "s", "d"]);
  if (!durationNames.has(name) || args.length <= durationIndex || !/^-?(?:\d+\.?\d*|\.\d+)$/u.test(args[durationIndex])) return null;
  return { command: value, name, args, durationIndex };
});

const removeActionCommand = (index) => {
  if (!activeAction.value) return;
  const commands = splitActionCommands(activeAction.value.Action);
  commands.splice(index, 1);
  activeAction.value.Action = commands.join(",");
};

const isCommandInvalid = (command) => Boolean(validateSingleCommand(command));

const activeActionHasCheck = computed(() => activeActionCommands.value.includes("check"));

const appendCheckToActiveAction = () => {
  if (!activeAction.value || activeActionHasCheck.value) return;
  const commands = splitActionCommands(activeAction.value.Action);
  activeAction.value.Action = [...commands, "check"].join(",");
};

// 指令 chips：点击编辑、左右移动、拖拽排序。
const openCommandEdit = (index) => {
  commandEdit.index = index;
  commandEdit.value = activeActionCommands.value[index] ?? "";
  commandEdit.visible = true;
};

const closeCommandEdit = () => {
  commandEdit.visible = false;
  commandEdit.index = -1;
};

const commandEditError = computed(() => {
  if (commandEdit.index < 0) return "";
  const value = commandEdit.value.trim();
  if (!value) return "指令不能为空";
  return validateSingleCommand(value) || "";
});

const confirmCommandEdit = () => {
  if (!activeAction.value || commandEdit.index < 0) {
    closeCommandEdit();
    return;
  }
  const value = commandEdit.value.trim();
  const error = value ? validateSingleCommand(value) : "指令不能为空";
  if (error) {
    message.warning(error);
    return;
  }
  const commands = splitActionCommands(activeAction.value.Action);
  if (commands[commandEdit.index] !== undefined) commands[commandEdit.index] = value;
  activeAction.value.Action = commands.join(",");
  closeCommandEdit();
};

// 微调直接更新动作串并保留编辑面板，用户可以连续点击检查时长变化。
const adjustCommandDuration = (delta) => {
  const target = durationCommandTarget.value;
  if (!activeAction.value || !target || commandEdit.index < 0) return;
  const current = Number(target.args[target.durationIndex]);
  // walk 与方向移动指令要求时长大于 0，其他支持时长的指令允许微调到 0。
  const minimum = target.name === "walk" || ["w", "a", "s", "d"].includes(target.name) ? 0.1 : 0;
  const next = Math.max(minimum, Math.round((current + delta) * 10) / 10);
  target.args[target.durationIndex] = String(next);
  const nextCommand = `${target.name}(${target.args.join(",")})`;
  const commands = splitActionCommands(activeAction.value.Action);
  if (commands[commandEdit.index] === undefined) return;
  commands[commandEdit.index] = nextCommand;
  activeAction.value.Action = commands.join(",");
  commandEdit.value = nextCommand;
};

const moveCommand = (fromIndex, toIndex) => {
  if (!activeAction.value) return;
  const commands = splitActionCommands(activeAction.value.Action);
  if (
    fromIndex < 0 ||
    toIndex < 0 ||
    fromIndex >= commands.length ||
    toIndex >= commands.length ||
    fromIndex === toIndex
  ) {
    return;
  }
  const [command] = commands.splice(fromIndex, 1);
  commands.splice(toIndex, 0, command);
  activeAction.value.Action = commands.join(",");
};

const handleCommandDragStart = (index, event) => {
  commandDragIndex.value = index;
  event.dataTransfer.effectAllowed = "move";
  event.dataTransfer.setData("text/plain", String(index));
};

const handleCommandDrop = (index) => {
  moveCommand(commandDragIndex.value, index);
  commandDragIndex.value = -1;
};

// 条件构造器：按 token 追加，函数自带括号。
const appendConditionToken = (token) => {
  if (!activeAction.value) return;
  const current = String(activeAction.value.Condition.Expression ?? "");
  const trimmedRight = current.replace(/\s+$/u, "");
  let separator = "";
  if (trimmedRight && !/[(!]$/u.test(trimmedRight) && token !== ")" && token !== "(") {
    separator = " ";
  }
  activeAction.value.Condition.Expression = `${trimmedRight}${separator}${token}`;
};

// 将用户选择的动作名放入 BetterGI 支持的 since(动作名) 引用中，减少中文名和连字符的拼写错误。
const insertActionReference = (name) => {
  const actionName = String(name || "").trim();
  conditionActionReference.value = undefined;
  if (!actionName || !activeAction.value) return;
  // 完整插入“前置动作已执行且本动作尚未在该阶段执行”的可校验衔接表达式。
  const reference = `count(${actionName}) > 0 && since(${actionName}) < since()`;
  const current = String(activeAction.value.Condition.Expression || "").trim();
  activeAction.value.Condition.Expression = !current || current === "true"
    ? reference
    : `${current} && (${reference})`;
};

const clearConditionExpression = () => {
  if (activeAction.value) activeAction.value.Condition.Expression = "true";
};

// 左侧节点视图：编辑顺序 or 按优先级排序（BetterGI 每轮取最小优先级执行）。
const displayActions = computed(() => {
  if (nodeViewMode.value !== "priority") return strategyActions.value;
  return strategyActions.value
    .map((action, order) => ({ action, order }))
    .sort(
      (a, b) =>
        (Number(a.action.Index) || 0) - (Number(b.action.Index) || 0) || a.order - b.order,
    )
    .map((entry) => entry.action);
});

// 嵌入态角色分组只负责展示，组内仍按优先级和原始顺序稳定排列。
const groupedDisplayActions = computed(() => {
  const groups = new Map();
  displayActions.value.forEach((action) => {
    const character = action.Character.trim() || "当前角色";
    if (!groups.has(character)) groups.set(character, { character, actions: [] });
    groups.get(character).actions.push(action);
  });
  return [...groups.values()];
});

// 简洁模式优先复用 AI 的动作解释，普通手动策略则使用本地动作翻译。
const simpleTimelineSteps = computed(() => {
  const rotationByName = new Map(aiRotationSteps.value.map((step) => [step.actionName.toLowerCase(), step]));
  return displayActions.value.map((action, index) => {
    const name = String(action.Name || "").trim().toLowerCase();
    const existing = rotationByName.get(name);
    if (existing) return existing;
    const fallback = normalizeRotationStep({
      order: index + 1,
      character: action.Character,
      actionName: action.Name,
      trigger: action.Condition?.Expression,
      Action: action.Action,
    }, index + 1);
    return {
      ...fallback,
      summary: `${fallback.character || "当前角色"}：${humanActionSummary(action)}`,
    };
  });
});

const handleTemplateMenuClick = ({ key }) => {
  const template = strategyTemplates.find((item) => item.key === key);
  applyStrategyTemplate(template);
};

const applyStrategyTemplate = (template) => {
  if (!template) return;
  if (template.requiresCharacter && !templateCharacter.value) {
    message.warning("请先在上方“选择角色模板”下拉框选择角色，再插入该模板");
    return;
  }
  const character = template.requiresCharacter ? String(templateCharacter.value) : "";
  const created = template.build(character).map((partial) =>
    createAction({
      Name: partial.Name,
      Character: partial.Character,
      Action: partial.Action,
      Condition: { Expression: partial.Condition },
      Index: partial.Index ?? nextPriority(),
      EnsureCast: Boolean(partial.EnsureCast),
      MorePriorities: (partial.MorePriorities ?? []).map((item) => ({
        id: nextId("priority"),
        Expression: item.Expression,
        Priority: item.Priority,
      })),
    }),
  );
  strategyActions.value.push(...created);
  selectAction(created[0].id);
  message.success(`已插入模板：${template.label}`);
};

// AI 候选与当前编辑器的动作级差异。
const aiDiff = computed(() => {
  const candidate = aiCandidate.value?.strategy;
  if (!candidate || !Array.isArray(candidate.Actions)) {
    return null;
  }
  const normalizeForDiff = (action) =>
    JSON.stringify({
      Name: action.Name ?? "",
      Character: action.Character ?? "",
      Action: action.Action ?? "",
      Condition: action.Condition?.Expression ?? "",
      Index: Number(action.Index) || 0,
      EnsureCast: Boolean(action.EnsureCast),
      redArrowAim: Boolean(action.redArrowAim),
      MorePriorities: action.MorePriorities ?? [],
    });
  const actionName = (action, index) => String(action?.Name || `动作-${index + 1}`).trim().toLowerCase();
  const currentByName = new Map(
    strategyDocument.value.Actions.map((action, index) => [actionName(action, index), action]),
  );
  const candidateNames = new Set(candidate.Actions.map((action, index) => actionName(action, index)));
  const added = candidate.Actions
    .map((action, index) => ({ ...action, __diffIndex: index, __diffKey: `added:${actionName(action, index)}` }))
    .filter((action) => !currentByName.has(actionName(action, action.__diffIndex ?? 0)));
  const removed = strategyDocument.value.Actions
    .map((action, index) => ({ ...action, __diffIndex: index, __diffKey: `removed:${actionName(action, index)}` }))
    .filter((action, index) => !candidateNames.has(actionName(action, index)));
  const changed = candidate.Actions
    .map((action, index) => ({ ...action, __diffIndex: index, __diffKey: `changed:${actionName(action, index)}` }))
    .filter((action, index) => {
    const current = currentByName.get(actionName(action, index));
    return current && normalizeForDiff(current) !== normalizeForDiff(action);
  });
  // Info 元数据与动作顺序均纳入差异摘要，避免候选预览漏报文档级修改。
  const info = [];
  const currentInfo = strategyDocument.value.Info || {};
  const candidateInfo = candidate.Info || {};
  for (const field of new Set([...Object.keys(currentInfo), ...Object.keys(candidateInfo)])) {
    const previous = JSON.stringify(currentInfo[field]);
    const next = JSON.stringify(candidateInfo[field]);
    if (previous !== next) info.push({ key: `info:${field}`, name: field, text: `Info.${field}：${previous ?? "无"} → ${next ?? "无"}` });
  }
  // 新动作默认追加，嵌入现有动作之间时也需要单独报告排序变化。
  const currentOrder = [...strategyDocument.value.Actions.map(actionName).filter((name) => candidateNames.has(name)), ...added.map((action) => actionName(action, action.__diffIndex))];
  const candidateOrder = candidate.Actions.map(actionName);
  const orderChanged = JSON.stringify(currentOrder) !== JSON.stringify(candidateOrder);
  return {
    added,
    removed,
    changed,
    info,
    orderChanged,
    candidateMissingCheck: !strategyHasExecutableCheck(candidate.Actions),
    identical: !added.length && !removed.length && !changed.length && !info.length && !orderChanged,
  };
});

// 为 AI 差异应用提供可勾选的动作级选择项，默认全选候选变更。
const aiDiffSelectionOptions = computed(() => {
  if (!aiDiff.value) return [];
  return [
    ...aiDiff.value.added.map((action) => ({ value: action.__diffKey, label: `新增：${action.Name || "未命名动作"}` })),
    ...aiDiff.value.changed.map((action) => ({ value: action.__diffKey, label: `修改：${action.Name || "未命名动作"}` })),
    ...aiDiff.value.removed.map((action) => ({ value: action.__diffKey, label: `移除：${action.Name || "未命名动作"}` })),
    ...aiDiff.value.info.map((field) => ({ value: field.key, label: `更新 Info.${field.name}` })),
    ...(aiDiff.value.orderChanged ? [{ value: "order", label: "调整动作顺序" }] : []),
  ];
});

watch(aiDiffSelectionOptions, (options) => {
  aiSelectedDiffKeys.value = options.map((item) => item.value);
}, { immediate: true });

const aiCharacterMappings = computed(() =>
  Object.entries(aiCandidate.value?.characterMappings ?? {}),
);

const addMorePriority = () => {
  if (!activeAction.value) return;
  activeAction.value.MorePriorities.push({
    id: nextId("priority"),
    Expression: "since() > 10",
    Priority: Number(activeAction.value.Index) + 10,
  });
};

const removeMorePriority = (index) => activeAction.value?.MorePriorities.splice(index, 1);
const addPreAction = () => preActions.value.push({ id: nextId("pre"), value: "" });
const removePreAction = (index) => preActions.value.splice(index, 1);
const addConfigItem = () => configItems.value.push({ id: nextId("config"), key: "", value: "" });
const removeConfigItem = (index) => configItems.value.splice(index, 1);

// 从大小写不同的导入文档中读取同一字段，兼容手写 JSON 和 BetterGI 文件。
const readField = (source, names, fallback = undefined) => {
  if (!source || typeof source !== "object") return fallback;
  const entries = Object.entries(source);
  for (const name of names) {
    const match = entries.find(([key]) => key.toLowerCase() === name.toLowerCase());
    if (match) return match[1];
  }
  return fallback;
};

// 提取未被编辑器建模的字段，保存时原样合并回动作对象。
const collectUnknownFields = (source, knownNames) => {
  if (!source || typeof source !== "object") return {};
  const known = new Set(knownNames.map((name) => name.toLowerCase()));
  return Object.fromEntries(Object.entries(source).filter(([key]) => !known.has(key.toLowerCase())));
};

const normalizeImportedAction = (rawAction, index) => {
  const source = rawAction && typeof rawAction === "object" ? rawAction : {};
  const priorityItems = readField(source, ["MorePriorities"], []) || [];
  return {
    id: nextId("action"),
    Name: String(readField(source, ["Name"], "") ?? ""),
    Character: String(readField(source, ["Character"], "") ?? ""),
    Action: String(readField(source, ["Action"], "") ?? ""),
    Condition: {
      Expression: String(
        readField(readField(source, ["Condition"], {}), ["Expression"], "") ?? "",
      ),
    },
    Index: Number(readField(source, ["Index"], (index + 1) * 10)),
    EnsureCast: Boolean(readField(source, ["EnsureCast"], false)),
    redArrowAim: Boolean(readField(source, ["redArrowAim", "RedArrowAim"], false)),
    _extra: collectUnknownFields(source, ["id", "Name", "Character", "Action", "Condition", "Index", "EnsureCast", "redArrowAim", "RedArrowAim", "MorePriorities"]),
    MorePriorities: (Array.isArray(priorityItems) ? priorityItems : []).map((item) => ({
      id: nextId("priority"),
      Expression: String(readField(item, ["Expression"], "") ?? ""),
      Priority: Number(readField(item, ["Priority"], 0)),
      _extra: collectUnknownFields(item, ["id", "Expression", "Priority"]),
    })),
  };
};

const configValueToText = (value) =>
  typeof value === "string" ? value : JSON.stringify(value);

const applyStrategyDocument = (document, { allowIncomplete = false } = {}) => {
  const { info, actions } = readStrategyParts(document, allowIncomplete);
  // 整体替换策略时暂停快照，避免导入过程产生大量中间撤销点。
  clearTimeout(history.timer);
  pushHistorySnapshot();
  const operation = documentOperation;
  history.suspend = true;
  try {
    documentExtras.value = collectUnknownFields(document, ["Info", "Actions"]);
    infoExtras.value = collectUnknownFields(info, ["Name", "Author", "Description", "Config", "PreActions"]);
    strategyInfo.name = String(readField(info, ["Name"], "") ?? "");
    strategyInfo.author = String(readField(info, ["Author"], "") ?? "");
    strategyInfo.description = String(readField(info, ["Description"], "") ?? "");
    strategyActions.value = actions.map(normalizeImportedAction); // 已校验候选按原语义导入，禁止依赖当前 AI 模式再次改写条件。
    const importedPreActions = readField(info, ["PreActions"], []) ?? [];
    preActions.value = (Array.isArray(importedPreActions) ? importedPreActions : []).map((value) => ({
      id: nextId("pre"),
      value: String(value ?? ""),
    }));
    const importedConfig = readField(info, ["Config"], null);
    configItems.value = importedConfig && typeof importedConfig === "object" && !Array.isArray(importedConfig)
      ? Object.entries(importedConfig).map(([key, value]) => ({
          id: nextId("config"),
          key,
          value: configValueToText(value),
        }))
      : [];
    selectedActionId.value = strategyActions.value[0]?.id || "";
    editorTab.value = "action";
  } finally {
    nextTick(() => {
      if (operation !== documentOperation) return;
      history.suspend = false;
      pushHistorySnapshot();
    });
  }
};

const resetStrategy = () => {
  beginDocumentChange();
  strategyFileBaseName.value = "";
  wizardSource.value = "generate";
  wizardStep.value = 1;
  aiCandidate.value = null;
  aiPreviewVisible.value = false;
  aiSelectedDiffKeys.value = [];
  rememberStrategyPath("");
  resetStrategyContent();
};

const resetStrategyContent = () => {
  const operation = documentOperation;
  history.suspend = true;
  // 新建空白策略不继承此前面板策略的队伍校验上下文。
  panelStrategyTeamActive.value = false;
  strategyInfo.name = "ABGI JSON 战斗策略";
  strategyInfo.author = "";
  strategyInfo.description = "";
  documentExtras.value = {};
  infoExtras.value = {};
  savedDocumentSnapshot.value = "";
  preActions.value = [];
  configItems.value = [];
  const action = createAction();
  strategyActions.value = [action];
  selectedActionId.value = action.id;
  editorTab.value = "action";
  // 未触碰的占位动作不算用户修改，也不能被当作微调基线。
  blankSnapshot.value = jsonContent.value;
  nextTick(() => {
    if (operation !== documentOperation) return;
    history.suspend = false;
    pushHistorySnapshot();
  });
};

const openImportPicker = () => importInputRef.value?.click();
const openTxtImportPicker = () => txtImportInputRef.value?.click();

// TXT 在送给 AI 前先做编码、空内容和大小检查，避免无效文本占用模型请求。
const applyTxtSource = (content, fileName = "") => {
  const text = String(content ?? "").replace(/^\uFEFF/u, "");
  if (!text.trim()) throw new Error("TXT 战斗策略为空");
  if (text.includes("\uFFFD")) {
    throw new Error("TXT 编码无法识别，请先将文件另存为 UTF-8");
  }
  if (new TextEncoder().encode(text).length > MAX_TXT_SOURCE_BYTES) {
    throw new Error(`TXT 不能超过 ${MAX_TXT_SOURCE_BYTES / 1024} KB`);
  }

  const normalizedFileName = String(fileName || "").split(/[\\/]/u).pop() || "";
  if ([...normalizedFileName].length > 200) throw new Error("TXT 文件名过长");
  txtSource.value = text;
  txtSourceFileName.value = normalizedFileName;
  aiMode.value = "convert";
  wizardSource.value = "convert";
  wizardStep.value = 2;
};

// 文件切换时清空队伍、候选、助手输入与请求状态。
const resetAssistantAndTeamState = () => {
  pendingCandidate.value = false;
  aiCandidate.value = null;
  failedDraft.value = null;
  aiRequestError.value = null;
  aiInstruction.value = "";
  quickInstruction.value = "";
  txtSource.value = "";
  txtSourceFileName.value = "";
  aiPreviewVisible.value = false;
  aiPreviewTab.value = "conclusion";
  aiSelectedDiffKeys.value = [];
  lastAIPayload.value = null;
  repairDiagnostics.value = null;
  drawerDiagnostics.value = [];
  embeddedDrawerOpen.value = false;
  thinkingLevel.value = "low";
  aiMode.value = "generate";
  aiScenario.value = "overworld";
  teamOrigin.value = null;
  selectedCharacters.value = [];
  panelStrategyTeamActive.value = false;
  pendingPrefillTeam.value = null;
  pendingPrefillMissing.value = [];
  lastPrefillWarningKey.value = "";
  expandedCharacterGroups.value = [];
  commandEdit.visible = false;
  commandDragIndex.value = -1;
  conditionActionReference.value = undefined;
  templateCharacter.value = undefined;
};

// 外部加载、新建、导入和卸载使用同一事务边界，历史不能越过文件切换。
const beginDocumentChange = () => {
  documentOperation += 1;
  readSequence += 1;
  savedSnapshotSequence += 1;
  documentController.abort();
  documentController = new AbortController();
  fileReadController?.abort();
  fileReadController = null;
  cancelAIRequest(false);
  saving.value = loadingExisting.value = universalLoading.value = txtSourceLoading.value = false;
  universalProfileStats.value = null;
  resetAssistantAndTeamState();
  documentId.value = newDocumentId();
  documentVersions.clear();
  rejectedDrafts.clear();
  strategyDirectory.value = blankSnapshot.value = "";
  savedDocumentSnapshot.value = savedFileName.value = "";
  saveConflict.value = loadError.value = "";
  clearTimeout(history.timer);
  history.timer = null;
  history.stack = [];
  history.pointer = -1;
  history.suspend = true;
};

// 所有动作模板统一由“添加动作”菜单分发，保留普通空白节点入口。
const handleAddActionMenuClick = ({ key }) => {
  if (key === "blank") addAction();
  else if (key === "character") addCharacterTemplate();
  else if (String(key).startsWith("template:")) handleTemplateMenuClick({ key: String(key).slice("template:".length) });
};

// 保留策略库的相对路径和版本；验证结构后才清空当前草稿的上下文。
const replaceDocument = (fileName, obj, version, persisted) => {
  const normalized = typeof obj === "string" ? JSON.parse(obj.replace(/^\uFEFF/u, "")) : obj;
  readStrategyParts(normalized);
  beginDocumentChange();
  setFilePath(fileName);
  applyStrategyDocument(normalized);
  if (persisted) {
    savedDocumentSnapshot.value = jsonContent.value;
    savedFileName.value = strategyFileName.value;
    documentVersions.set(versionPathKey(strategyFileName.value), String(version || ""));
  }
  wizardSource.value = "refine";
  aiMode.value = "refine";
  wizardStep.value = 3;
};
const loadExternalStrategy = (fileName, obj, version = "") => replaceDocument(fileName, obj, version, true);

const handleTxtImportFile = async (event) => {
  const operation = documentOperation;
  const file = event.target.files?.[0];
  event.target.value = "";
  if (!file) return;
  if (!/\.txt$/iu.test(file.name)) {
    message.error("只能导入 .txt 战斗策略");
    return;
  }
  if (file.size > MAX_TXT_SOURCE_BYTES) {
    message.error(`TXT 不能超过 ${MAX_TXT_SOURCE_BYTES / 1024} KB`);
    return;
  }
  try {
    const text = await file.text();
    if (operation !== documentOperation) return;
    applyTxtSource(text, file.name);
    message.success(`已导入 ${file.name}`);
  } catch (error) {
    if (operation === documentOperation) message.error(error?.message || "导入 TXT 失败");
  }
};

const loadGeneratedTxtSource = async () => {
  if (txtSourceLoading.value) return;
  const operation = documentOperation;
  txtSourceLoading.value = true;
  try {
    const response = await api.get("/api/autoFightStrategy/generated", { params: { format: "txt" }, signal: documentController.signal });
    if (operation !== documentOperation) return;
    const data = normalizeResponseData(response);
    if (!data.exists || !data.content) {
      message.warning("BetterGI 中未找到 ABGI生成策略.txt");
      return;
    }
    applyTxtSource(data.content, data.fileName || "ABGI生成策略.txt");
    message.success(`已读取 ${data.fileName || "ABGI生成策略.txt"}`);
  } catch (error) {
    if (operation === documentOperation) message.error(requestErrorMessage(error, "读取 BetterGI TXT 失败"));
  } finally {
    if (operation === documentOperation) txtSourceLoading.value = false;
  }
};

const handleImportFile = async (event) => {
  const file = event.target.files?.[0];
  event.target.value = "";
  if (file) await importFile(file);
};

// 工作台可传文件、已解析文档或二者；无参数时仍打开原文件选择器。
const importFile = async (input, parsed) => {
  if (input == null) return openImportPicker();
  const operation = documentOperation;
  const revision = documentRevision.value;
  const read = ++readSequence;
  fileReadController?.abort();
  fileReadController = null;
  try {
    const content = parsed ?? (typeof input?.text === "function" ? await input.text() : input);
    if (operation !== documentOperation || revision !== documentRevision.value || read !== readSequence) return false;
    const fileName = typeof input?.text === "function" ? input.name : "";
    replaceDocument(fileName, content, "", false);
    message.success(fileName ? `已导入 ${fileName}` : "已导入 JSON 策略");
    return true;
  } catch (error) {
    if (operation === documentOperation && read === readSequence) message.error(error?.message || "导入 JSON 失败");
    return false;
  } finally {
    if (operation === documentOperation && read === readSequence) loadingExisting.value = false;
  }
};

const copyJSONContent = async () => {
  try {
    await navigator.clipboard.writeText(jsonContent.value);
    message.success("JSON 已复制");
  } catch {
    message.error("复制失败，请使用下载功能");
  }
};

const downloadJSONContent = () => {
  if (validationErrors.value.length > 0) return; // 阻止直接调用时下载已经编辑为无效结构的策略。
  const blob = new Blob([`${jsonContent.value}\n`], { type: "application/json;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = `${strategyFileBaseName.value.trim()}.json`;
  link.click();
  URL.revokeObjectURL(url);
};

// 候选预览复制使用服务端返回的策略快照，不受当前编辑器草稿影响。
const copyAiCandidateJSON = async () => {
  try {
    await navigator.clipboard.writeText(aiCandidateJSON.value);
    message.success("候选 JSON 已复制");
  } catch {
    message.error("复制失败，请手动选择 JSON 内容");
  }
};

const saveStrategy = async () => {
  if (!canSave.value) return;
  // 保存请求冻结文档身份、文件名、内容和乐观并发版本。
  const snapshot = Object.freeze({
    docId: documentId.value,
    fileName: strategyFileName.value,
    content: jsonContent.value,
    expectedVersion: documentVersions.get(versionPathKey(strategyFileName.value)) || "",
  });
  const characterNames = [...strategyCharacterNames.value];
  const saveSequence = ++savedSnapshotSequence;
  saving.value = true;
  saveConflict.value = "";
  try {
    const response = await api.post("/api/autoFightStrategy/generate", {
      format: "json",
      fileName: snapshot.fileName,
      characterNames,
      content: snapshot.content,
      ...(snapshot.expectedVersion ? { expectedVersion: snapshot.expectedVersion } : {}),
    }, { signal: documentController.signal });
    if (saveSequence !== savedSnapshotSequence || documentId.value !== snapshot.docId) return false;
    // 兼容网关把冲突放在业务回包中的情况，异常响应不能推进已保存基线。
    if (response?.status !== "success" || getApiErrorCode(response) === "STRATEGY_VERSION_CONFLICT") throw response;
    const data = normalizeResponseData(response);
    const matchesCurrent = strategyFileName.value === snapshot.fileName && jsonContent.value === snapshot.content;
    // 已落盘的快照是下一次保存的基线；当前名称或内容已变化时仍为未保存。
    savedDocumentSnapshot.value = snapshot.content;
    savedFileName.value = snapshot.fileName;
    const version = String(data.version || "");
    documentVersions.set(versionPathKey(snapshot.fileName), version);
    emit("saved", { fileName: data.fileName || snapshot.fileName, version, documentId: snapshot.docId });
    // 文件已写入时，浏览器存储被禁用不应导致误报保存失败。
    if (matchesCurrent) rememberStrategyPath(snapshot.fileName);
    wizardStep.value = 3;
    message.success(matchesCurrent ? `已保存 ${snapshot.fileName}` : `已保存 ${snapshot.fileName} 的提交版本，后续编辑仍在草稿中`);
    return matchesCurrent;
  } catch (error) {
    if (saveSequence !== savedSnapshotSequence) return false;
    if (getApiErrorCode(error) === "STRATEGY_VERSION_CONFLICT" || Number(error?.response?.status || error?.statusCode || error?.status) === 409) {
      saveConflict.value = `「${snapshot.fileName}」已在磁盘上变更。当前草稿已保留，请重新加载并核对修改，或另存为新文件。`;
      message.error(saveConflict.value);
    } else {
      message.error(requestErrorMessage(error, "写入 JSON 战斗策略失败"));
    }
    return false;
  } finally {
    if (saveSequence === savedSnapshotSequence) saving.value = false;
  }
};

// 角色目录由组件共享，切换文档时可继续加载，卸载时取消。
const characterCatalogController = new AbortController();
const loadCharacters = async () => {
  charactersLoading.value = true;
  try {
    const response = await api.get("/api/autoFightStrategy/characters", { signal: characterCatalogController.signal });
    if (characterCatalogController.signal.aborted) return;
    const items = Array.isArray(response?.data) ? response.data : Array.isArray(response) ? response : [];
    characterOptions.value = items.map((item) => ({ value: item.name, label: item.name }));
  } catch (error) {
    if (characterCatalogController.signal.aborted) return;
    loadError.value = requestErrorMessage(
      error,
      "角色列表读取失败，仍可手动编辑已有角色名",
    );
  } finally {
    if (!characterCatalogController.signal.aborted) charactersLoading.value = false;
  }
};

// 记忆相对路径而非末级文件名，独立编辑器再次打开时仍指向原目录。
const rememberStrategyPath = (path) => {
  if (!props.rememberFileName) return;
  try {
    if (path) localStorage.setItem(rememberedFileNameKey, path.replace(/\.json$/iu, ""));
    else localStorage.removeItem(rememberedFileNameKey);
  } catch { /* 隐私模式下仍能正常编辑和保存。 */ }
};

const loadGeneratedStrategy = async (showFeedback = true, target = strategyFileName.value) => {
  if (!target || (target === strategyFileName.value && fileNameError.value)) {
    if (showFeedback) message.warning(fileNameError.value);
    return false;
  }
  const read = ++readSequence;
  const operation = documentOperation;
  const revision = documentRevision.value;
  fileReadController?.abort();
  const controller = new AbortController();
  fileReadController = controller;
  loadingExisting.value = true;
  try {
    const response = await api.get("/api/autoFightStrategy/generated", { params: { format: "json", fileName: target }, signal: controller.signal });
    if (read !== readSequence || operation !== documentOperation || revision !== documentRevision.value) return false;
    const data = normalizeResponseData(response);
    if (data.exists && data.content) {
      loadExternalStrategy(data.fileName || target, data.content, data.version);
      rememberStrategyPath(strategyFileName.value);
      if (showFeedback) message.success(`已读取 ${strategyFileName.value}`);
      return true;
    }
    if (showFeedback) message.warning(`BetterGI 中未找到 ${target}`);
  } catch (error) {
    if (read !== readSequence || operation !== documentOperation || revision !== documentRevision.value) return false;
    loadError.value = requestErrorMessage(
      error,
      "已有 JSON 策略读取失败，当前草稿已保留",
    );
  } finally {
    if (read === readSequence) {
      fileReadController = null;
      loadingExisting.value = false;
    }
  }
  return false;
};

// 外层按文件名打开 JSON，读取成功前保留当前名称和文档。
const openExternalFile = (fileName) => loadGeneratedStrategy(true, String(fileName || "").trim());

// 输入框内保留原生 Ctrl+Z，编辑器级撤销只在非输入焦点时接管。
const handleGlobalKeydown = (event) => {
  if (!(event.ctrlKey || event.metaKey) || event.altKey) return;
  const target = event.target;
  const tag = String(target?.tagName ?? "").toLowerCase();
  if (tag === "input" || tag === "textarea" || target?.isContentEditable) return;
  const key = String(event.key ?? "").toLowerCase();
  if (key === "z" && !event.shiftKey) {
    event.preventDefault();
    undoHistory();
  } else if ((key === "z" && event.shiftKey) || key === "y") {
    event.preventDefault();
    redoHistory();
  }
};

onMounted(() => {
  window.addEventListener("keydown", handleGlobalKeydown);
});

// 卸载时取消文档请求并清空队伍及历史。
onUnmounted(() => {
  window.removeEventListener("keydown", handleGlobalKeydown);
  beginDocumentChange();
  documentController.abort();
  characterCatalogController.abort();
  disposeHistory();
});

onMounted(async () => {
  if (props.initialStrategy) { // 外部候选优先初始化，避免同名旧文件的异步读取覆盖新策略。
    try { // 沿用现有导入校验并展示外部文档错误。
      replaceDocument(props.initialFileName, props.initialStrategy, "", false);
    } catch (error) { // 防止外部文档异常中断组件挂载。
      resetStrategyContent();
      loadError.value = requestErrorMessage(error, "初始化生成的战斗策略失败"); // 在现有提示区域展示导入失败原因。
    } // 完成外部策略初始化异常处理。
  } else {
    resetStrategyContent();
    if (props.rememberFileName) {
      try { setFilePath(localStorage.getItem(rememberedFileNameKey)); } catch { /* 无浏览器存储时保留空白文件名。 */ }
    }
  }
  applyPrefillTeam(props.prefillTeam);
  receiveExternalTxtDraft(props.externalTxtDraft);
  // 只恢复用户上次使用的文件名，不再静默读取磁盘策略；读取动作由向导或高级工具栏主动触发。
  await loadCharacters();
});

// 工作台状态只同步顶栏需要的最小字段，避免暴露 JSON 文档内部结构。
watch(
  [strategyFileName, documentId, documentRevision, isDirty, canSave, saving, canUndo, canRedo, validationErrors, compatibilityWarnings, aiGenerating, loadingExisting, universalLoading, txtSourceLoading, selectedCharacters, teamOrigin, aiScenario, sourceSelection, selectedActionId, repairDiagnostics],
  () => emit("state-change", {
    fileName: strategyFileName.value,
    format: "json",
    documentId: documentId.value,
    revision: documentRevision.value,
    dirty: isDirty.value,
    canSave: canSave.value,
    saving: saving.value,
    busy: saving.value,
    canUndo: canUndo.value,
    canRedo: canRedo.value,
    errorCount: validationErrors.value.length,
    warningCount: compatibilityWarnings.value.length,
  }),
  { immediate: true },
);

// 统一工作台通过 expose 调用这些稳定入口，内部状态仍由组件自己维护。
defineExpose({
  openFile: openExternalFile,
  loadExternalStrategy,
  resetStrategy,
  save: saveStrategy,
  exportFile: downloadJSONContent,
  undo: undoHistory,
  redo: redoHistory,
  openAIDrawer,
  openPreviewDrawer,
  prefillTeam: applyPrefillTeam,
  getAssistantSnapshot,
  applyAssistantSuggestion,
  locateAction,
  locateFinding: locateAction,
  openBatchPanel,
  loadUniversalTemplate: applyUniversalStrategy,
  startQuickGeneration,
  importFile,
});
</script>

<style scoped>
/* 工作台内统一使用通过浅色卡片背景对比度检查的文字色阶。 */
.json-strategy-workbench {
  --json-strategy-text: #493d52;
  --json-strategy-text-strong: #3f3349;
  --json-strategy-text-muted: #6f6478;
  --json-strategy-code: #67536f;
  --json-strategy-label: #704c79;
  --json-strategy-error: #a83e4b;
  --json-strategy-error-strong: #cf3f58;
  --json-strategy-warning: #805000;
  --json-strategy-success: #356b4c;
}

/* 嵌入工作台去掉独立页面的外框留白，让外层统一容器掌控画布高度。 */
.json-strategy-quick-bar { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; padding: 10px 16px; }
.json-strategy-quick-bar :deep(.ant-input) { flex: 1 1 240px; width: auto; }
.json-strategy-diagnostic-details { overflow-wrap: anywhere; margin-block: 8px; padding-inline-start: 20px; }
.json-strategy-failed-json { max-height: 320px; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; }
.json-strategy-workbench--embedded { container-type: inline-size; overflow: visible; border: 0; border-radius: 0; background: transparent; box-shadow: none; backdrop-filter: none; }
.json-strategy-workbench--embedded .json-strategy-layout { grid-template-columns: clamp(215px, 32%, 276px) minmax(0, 1fr); min-height: 0; }
/* 侧栏、聊天和父布局都会压缩画布，按实际可用宽度切换为上下布局。 */
@container (max-width: 680px) {
  .json-strategy-workbench--embedded .json-strategy-layout { display: block; }
  .json-strategy-workbench--embedded .json-strategy-action-list { max-height: 280px; }
  .json-strategy-workbench--embedded .json-strategy-form-grid,
  .json-strategy-workbench--embedded .json-strategy-meta { grid-template-columns: minmax(0, 1fr); }
}
.json-strategy-meta-summary { display: flex; min-width: 0; align-items: center; justify-content: space-between; gap: 12px; padding: 8px 22px; background: rgba(255, 248, 252, 0.82); }
.json-strategy-meta-summary > div { display: grid; min-width: 0; gap: 2px; }
.json-strategy-meta-summary strong, .json-strategy-meta-summary span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.json-strategy-meta-summary strong { color: #493454; font-size: 13px; }
.json-strategy-meta-summary span { color: #6f6478; font-size: 11px; }
.json-strategy-embedded-ai, .json-strategy-embedded-preview, .json-strategy-embedded-diagnostics { display: grid; gap: 14px; }
.json-strategy-embedded-ai-head { display: grid; gap: 10px; min-width: 0; }
.json-strategy-embedded-ai-head :deep(.ant-segmented) { overflow-x: auto; }
.json-strategy-embedded-ai-head > div { display: grid; gap: 3px; }
.json-strategy-embedded-ai-head strong { color: #493454; font-size: 16px; }
.json-strategy-embedded-ai-head small { color: #6f6478; font-size: 11px; }
.json-strategy-embedded-ai .json-strategy-thinking-control { min-width: 0; }
.json-strategy-embedded-timeline { display: grid; gap: 8px; }
.json-strategy-embedded-timeline article { display: grid; grid-template-columns: 28px minmax(0, 1fr); gap: 9px; padding: 10px; border: 1px solid rgba(255, 190, 220, 0.7); border-radius: 9px; background: #fff8fc; }
.json-strategy-embedded-timeline article > span { display: inline-flex; width: 26px; height: 26px; align-items: center; justify-content: center; border-radius: 50%; background: #fff0f6; color: #a61d65; font-size: 11px; font-weight: 900; }
.json-strategy-embedded-timeline article > div { display: grid; gap: 3px; min-width: 0; }
.json-strategy-embedded-timeline article strong { color: #493454; font-size: 12px; }
.json-strategy-embedded-timeline article b { color: #704c79; font-size: 11px; }
.json-strategy-embedded-timeline article p, .json-strategy-embedded-timeline article small { margin: 0; color: #5e5365; font-size: 11px; line-height: 1.5; }
.json-strategy-embedded-diagnostic-list { display: grid; gap: 8px; margin: 0; padding-left: 20px; color: #5e5365; font-size: 12px; line-height: 1.6; }
.json-strategy-embedded-diagnostic-list .error { color: #a83e4b; }
.json-strategy-embedded-diagnostic-list .warning { color: #805000; }

.json-strategy-workbench {
  overflow: hidden;
  border: 1px solid rgba(255, 205, 228, 0.88);
  border-radius: 18px;
  background: rgba(255, 252, 254, 0.88);
  box-shadow: 0 18px 48px rgba(205, 118, 165, 0.14);
  backdrop-filter: blur(18px);
}

.json-strategy-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  padding: 20px 22px;
  border-bottom: 1px solid rgba(255, 218, 235, 0.84);
  background:
    linear-gradient(90deg, rgba(255, 133, 192, 0.13), transparent 38%),
    rgba(255, 255, 255, 0.74);
}

.json-strategy-heading h2 {
  margin: 2px 0 7px;
  color: #3f274c;
  font-size: 24px;
  line-height: 1.2;
}

.json-strategy-kicker {
  color: #704c79;
  font-size: 11px;
  font-weight: 900;
  text-transform: uppercase;
}

.json-strategy-toolbar-label {
  color: #7b5b72;
  font-size: 12px;
  font-weight: 700;
  white-space: nowrap;
}

/* 向导首屏把来源选择和阶段状态集中在一张卡片中，减少用户的决策成本。 */
.json-strategy-wizard {
  margin: 18px 22px 0;
  padding: 22px;
  border: 1px solid rgba(211, 177, 216, 0.72);
  border-radius: 18px;
  background:
    radial-gradient(circle at 100% 0, rgba(255, 210, 232, 0.42), transparent 34%),
    linear-gradient(135deg, rgba(255, 252, 255, 0.98), rgba(249, 245, 255, 0.96));
  box-shadow: 0 14px 32px rgba(128, 83, 143, 0.08);
}

.json-strategy-wizard-head,
.json-strategy-wizard-source-head,
.json-strategy-wizard-context,
.json-strategy-wizard-draft-state {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 18px;
}

.json-strategy-wizard-head h3 {
  margin: 4px 0 5px;
  color: #412b4d;
  font-size: 24px;
}

.json-strategy-wizard-head p,
.json-strategy-wizard-context-copy p {
  margin: 0;
  color: #786779;
  line-height: 1.65;
}

.json-strategy-wizard-steps {
  margin: 22px 0 20px;
}

/* 向导步骤沿用工作台的粉紫色视觉，覆盖 Ant Design 默认蓝色主色。 */
.json-strategy-wizard-steps :deep(.ant-steps-item-process .ant-steps-item-icon) {
  border-color: #704c79;
  background: #b24c89;
}

.json-strategy-wizard-steps :deep(.ant-steps-item-process .ant-steps-icon),
.json-strategy-wizard-steps :deep(.ant-steps-item-finish .ant-steps-item-icon > .ant-steps-icon) {
  color: #704c79;
}

.json-strategy-wizard-steps :deep(.ant-steps-item-finish .ant-steps-item-icon) {
  border-color: #d77caf;
}

.json-strategy-wizard-steps :deep(.ant-steps-item-finish .ant-steps-item-tail::after) {
  background-color: #d77caf;
}

.json-strategy-wizard-steps :deep(.ant-steps-item-process .ant-steps-item-tail::after) {
  background-color: #d77caf;
}

.json-strategy-wizard-steps :deep(.ant-steps-item-process .ant-steps-item-title),
.json-strategy-wizard-steps :deep(.ant-steps-item-finish .ant-steps-item-title) {
  color: #6f3d64;
}

.json-strategy-wizard-source-head {
  align-items: center;
  margin-bottom: 12px;
}

.json-strategy-wizard-source-head strong,
.json-strategy-wizard-source-head span {
  display: block;
}

.json-strategy-wizard-source-head strong {
  color: #412b4d;
  font-size: 15px;
}

.json-strategy-wizard-source-head span {
  margin-top: 3px;
  color: #6f6478;
  font-size: 12px;
}

.json-strategy-source-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 12px;
}

.json-strategy-source-card {
  display: flex;
  min-height: 148px;
  flex-direction: column;
  align-items: flex-start;
  gap: 7px;
  padding: 15px;
  border: 1px solid rgba(218, 191, 222, 0.9);
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.78);
  color: #513c5c;
  text-align: left;
  cursor: pointer;
  transition: border-color 0.18s ease, box-shadow 0.18s ease, transform 0.18s ease;
}

.json-strategy-source-card:hover,
.json-strategy-source-card--active {
  border-color: #d77caf;
  box-shadow: 0 10px 22px rgba(192, 91, 148, 0.14);
  transform: translateY(-2px);
}

.json-strategy-source-card > :deep(.anticon) {
  color: #704c79;
  font-size: 20px;
}

.json-strategy-source-card strong {
  color: #412b4d;
  font-size: 14px;
}

.json-strategy-source-card span,
.json-strategy-source-card small {
  color: #806c83;
  font-size: 11px;
  line-height: 1.5;
}

.json-strategy-source-card small {
  margin-top: auto;
  color: #704c79;
}

.json-strategy-wizard-secondary-actions {
  display: flex;
  justify-content: flex-end;
  gap: 9px;
  margin-top: 14px;
}

.json-strategy-wizard-context {
  align-items: center;
  flex-wrap: wrap;
  padding: 14px 16px;
  border: 1px solid rgba(222, 195, 225, 0.82);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.68);
}

.json-strategy-wizard-context-copy {
  min-width: 220px;
  flex: 1;
}

.json-strategy-wizard-context-copy > span,
.json-strategy-wizard-context-copy > strong {
  display: block;
}

.json-strategy-wizard-context-copy > span {
  color: #704c79;
  font-size: 11px;
  font-weight: 800;
}

.json-strategy-wizard-context-copy > strong {
  margin: 3px 0;
  color: #412b4d;
  font-size: 17px;
}

.json-strategy-wizard-refine-load {
  display: flex;
  min-width: min(420px, 100%);
  align-items: flex-start;
  gap: 8px;
}

.json-strategy-wizard-refine-load .ant-input-group-wrapper {
  flex: 1;
}

.json-strategy-wizard-universal {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  margin-top: 12px;
}

.json-strategy-wizard-universal :deep(.ant-alert) {
  min-width: 0;
  flex: 1;
}

.json-strategy-wizard-draft-state {
  align-items: center;
  padding: 13px 15px;
  border: 1px solid rgba(222, 195, 225, 0.82);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.68);
}

.json-strategy-wizard-draft-state strong,
.json-strategy-wizard-draft-state span {
  display: block;
}

.json-strategy-wizard-draft-state strong {
  color: #412b4d;
  font-size: 14px;
}

.json-strategy-wizard-draft-state span {
  margin-top: 3px;
  color: #806c83;
  font-size: 12px;
}

.json-strategy-wizard-current-source {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 5px 8px;
  border: 1px solid rgba(218, 191, 222, 0.9);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.78);
}

.json-strategy-wizard-current-source span {
  color: #6f6478;
  font-size: 11px;
}

.json-strategy-wizard-current-source strong {
  color: #6f3d64;
  font-size: 12px;
}

.json-strategy-wizard-current-source :deep(.ant-btn) {
  height: auto;
  padding: 0;
  font-size: 11px;
}

/* 简洁模式把用户注意力放在自然语言要求和可执行结论上。 */
.json-strategy-guided-start {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
  margin: 18px 22px 0;
  padding: 20px 22px;
  border: 1px solid rgba(215, 164, 202, 0.46);
  border-radius: 16px;
  background: linear-gradient(120deg, rgba(255, 241, 249, 0.98), rgba(248, 245, 255, 0.94));
}

/* 用三步流程卡把“选队伍—描述目标—审查应用”变成清晰的生成路径。 */
.json-strategy-flow-guide { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; margin: 12px 22px 0; }
.json-strategy-flow-card { display: flex; align-items: flex-start; gap: 10px; min-height: 72px; padding: 13px 14px; border: 1px solid rgba(223, 193, 220, 0.72); border-radius: 12px; background: rgba(255, 252, 255, 0.9); box-shadow: 0 6px 18px rgba(104, 66, 117, 0.05); }
.json-strategy-flow-step { display: inline-flex; flex: none; width: 28px; height: 28px; align-items: center; justify-content: center; border-radius: 9px; background: #f7d8e9; color: #a23e79; font-size: 11px; font-weight: 950; }
.json-strategy-flow-card strong, .json-strategy-flow-card small { display: block; }
.json-strategy-flow-card strong { color: #4b3155; font-size: 13px; }
.json-strategy-flow-card small { margin-top: 4px; color: #6f6478; font-size: 11px; line-height: 1.45; }
.json-strategy-ai-research-strip { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 3px 12px; align-items: center; margin-top: 12px; padding: 10px 12px; border: 1px solid rgba(219, 202, 245, 0.88); border-radius: 10px; background: linear-gradient(100deg, rgba(248, 243, 255, 0.96), rgba(255, 247, 252, 0.95)); }
.json-strategy-ai-research-strip span { color: #704c79; font-size: 11px; font-weight: 900; }
.json-strategy-ai-research-strip strong { color: #4f3d68; font-size: 12px; }
.json-strategy-ai-research-strip small { grid-column: 2; color: #6f6478; font-size: 12px; }

.json-strategy-guided-copy h3,
.json-strategy-simple-head h3 {
  margin: 4px 0 6px;
  color: #412b4d;
  font-size: 21px;
}

.json-strategy-guided-copy p,
.json-strategy-simple-head p {
  max-width: 760px;
  margin: 0;
  color: #786779;
  line-height: 1.7;
}

.json-strategy-guided-kicker {
  color: #704c79;
  font-size: 11px;
  font-weight: 900;
  letter-spacing: 0.08em;
}

.json-strategy-guided-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  min-width: 340px;
}

.json-strategy-guided-actions > span {
  width: 100%;
  color: #8b6c82;
  font-size: 12px;
  text-align: right;
}

.json-strategy-guided-chip {
  padding: 7px 11px;
  border: 1px solid rgba(190, 114, 166, 0.42);
  border-radius: 999px;
  color: #704c79;
  background: rgba(255, 255, 255, 0.82);
  cursor: pointer;
  transition: transform 0.18s ease, background 0.18s ease;
}

.json-strategy-guided-chip:hover {
  background: #fff;
  transform: translateY(-1px);
}

/* 简洁模式只展示动作时间线和运行结论，原始 JSON 保留在详细编排模式。 */
.json-strategy-simple-result {
  margin: 18px 22px 24px;
  padding: 22px;
  border: 1px solid rgba(224, 198, 218, 0.8);
  border-radius: 16px;
  background: rgba(255, 255, 255, 0.72);
}

.json-strategy-simple-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 20px;
  margin-bottom: 18px;
}

.json-strategy-simple-actions {
  display: flex;
  align-items: center;
  gap: 12px;
  white-space: nowrap;
}

.json-strategy-simple-save {
  display: grid;
  gap: 14px;
  margin: 18px 0;
  padding: 15px;
  border: 1px solid rgba(218, 191, 222, 0.85);
  border-radius: 13px;
  background: rgba(255, 250, 254, 0.8);
}

.json-strategy-simple-save-fields {
  display: grid;
  grid-template-columns: minmax(220px, 1fr) minmax(180px, 0.8fr) minmax(220px, 1.2fr);
  gap: 12px;
}

.json-strategy-simple-save-actions {
  display: flex;
  justify-content: flex-end;
  gap: 9px;
}

.json-strategy-simple-warning-list {
  margin: 0;
  padding-left: 18px;
}

.json-strategy-simple-timeline {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(230px, 1fr));
  gap: 12px;
  margin-top: 18px;
}

/* 动画演示与文字时间线之间保留清晰间距，避免两个时间视图粘连。 */
.json-strategy-preview-host {
  display: block;
  margin-top: 18px;
}

.json-strategy-simple-step {
  display: flex;
  gap: 12px;
  min-height: 108px;
  padding: 15px;
  border: 1px solid rgba(221, 198, 218, 0.75);
  border-radius: 13px;
  background: rgba(255, 250, 253, 0.94);
}

.json-strategy-simple-order {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 28px;
  width: 28px;
  height: 28px;
  border-radius: 50%;
  color: #fff;
  background: #b85a95;
  font-weight: 800;
}

.json-strategy-simple-step strong,
.json-strategy-simple-step span,
.json-strategy-simple-step p {
  display: block;
}

.json-strategy-simple-step strong {
  color: #4d3155;
}

.json-strategy-simple-step span {
  margin-top: 4px;
  color: #6f6478;
  font-size: 12px;
}

/* 覆盖卡片通用 span 样式，确保时间线序号保持白色并清晰可见。 */
.json-strategy-simple-step .json-strategy-simple-order {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 28px;
  width: 28px;
  height: 28px;
  margin-top: 0;
  color: #fff;
  font-size: 12px;
  font-weight: 800;
  line-height: 1;
}

.json-strategy-simple-step p {
  margin: 9px 0 0;
  color: #6c5d6d;
  line-height: 1.55;
}

.json-strategy-simple-detail {
  display: block;
  margin-top: 6px;
  color: #7a6d7d;
  font-size: 11px;
  line-height: 1.5;
}

.json-strategy-simple-detail b {
  color: #9a5d86;
}

.json-strategy-overview-facts,
.json-strategy-overview-highlights {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 10px;
}

.json-strategy-overview-facts :deep(.ant-tag) {
  margin: 0;
}

.json-strategy-overview-summary {
  margin-top: 10px !important;
  color: #63566a !important;
  font-size: 13px;
}

.json-strategy-overview-highlights span {
  padding: 4px 8px;
  border-radius: 6px;
  color: #7c5f80;
  background: rgba(247, 235, 248, 0.8);
  font-size: 11px;
}

.json-strategy-simple-assessment {
  margin-top: 18px;
  padding: 14px 16px;
  border-left: 4px solid #bc659c;
  border-radius: 10px;
  background: rgba(250, 242, 250, 0.9);
}

.json-strategy-simple-assessment p {
  margin: 6px 0 0;
  color: #69596b;
  line-height: 1.6;
}

.json-strategy-simple-assessment span {
  display: block;
  margin-top: 6px;
  color: #805000;
  font-size: 12px;
}

.json-strategy-status,
.json-strategy-toolbar,
.json-strategy-outline-tools {
  display: flex;
  align-items: center;
  gap: 7px;
}

.json-strategy-status :deep(.ant-tag) {
  margin: 0;
  border-radius: 6px;
  font-weight: 700;
}

.json-strategy-toolbar {
  flex-wrap: wrap;
  justify-content: flex-end;
}

.json-strategy-toolbar :deep(.ant-btn),
.json-strategy-outline-tools :deep(.ant-btn) {
  width: 36px;
  min-width: 36px;
  padding: 0;
}

.json-strategy-toolbar :deep(.ant-btn-primary) {
  width: auto;
  padding: 0 15px;
}

/* 简洁模式的文字按钮不能继承高级工具栏图标按钮的固定宽度，避免文字被挤压错位。 */
.json-strategy-toolbar :deep(.json-strategy-toolbar-text-button) {
  width: auto;
  min-width: max-content;
  padding: 0 12px;
  white-space: nowrap;
}

.json-strategy-file-input {
  display: none;
}

.json-strategy-meta {
  display: grid;
  grid-template-columns:
    minmax(190px, 0.9fr) minmax(180px, 0.9fr)
    minmax(150px, 0.65fr) minmax(280px, 1.2fr);
  gap: 14px;
  align-items: end;
  padding: 14px 22px;
  border-bottom: 1px solid rgba(255, 225, 238, 0.8);
  background: rgba(255, 248, 252, 0.7);
}

.json-strategy-field,
.json-strategy-save-target {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 6px;
}

/* 策略说明占据两列，保证较长的 BetterGI 描述不会挤压文件名和作者字段。 */
.json-strategy-description-field {
  grid-column: span 2;
}

.json-strategy-field > span,
.json-strategy-save-target > span,
.json-strategy-switch-field > span {
  color: #755f81;
  font-size: 12px;
  font-weight: 800;
}

.json-strategy-file-recommendation {
  color: #6f6478;
  font-size: 11px;
  line-height: 1.4;
}

.json-strategy-file-recommendation button {
  padding: 0;
  border: 0;
  color: #704c79;
  background: transparent;
  cursor: pointer;
  font-weight: 800;
}

.json-strategy-file-recommendation button:hover {
  text-decoration: underline;
}

.json-strategy-save-target code {
  overflow: hidden;
  min-height: 32px;
  padding: 6px 9px;
  border: 1px solid rgba(255, 213, 232, 0.85);
  border-radius: 6px;
  background: rgba(255, 255, 255, 0.84);
  color: #67536f;
  font-size: 12px;
  line-height: 18px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.json-strategy-load-alert {
  margin: 12px 22px 0;
}

.json-strategy-universal-preset {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 12px 22px;
  border-bottom: 1px solid rgba(255, 218, 235, 0.82);
  background: rgba(255, 252, 254, 0.8);
}

.json-strategy-universal-copy {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 9px;
  color: #704c79;
}

.json-strategy-universal-copy > :deep(.anticon) {
  flex: none;
  font-size: 20px;
}

.json-strategy-universal-copy > div {
  display: flex;
  min-width: 0;
  flex-direction: column;
}

.json-strategy-universal-copy span {
  color: #5d3b65;
  font-size: 13px;
  font-weight: 900;
}

.json-strategy-universal-copy small {
  margin-top: 2px;
  color: #6f6478;
  font-size: 12px;
  font-weight: 700;
}

.json-strategy-universal-preset :deep(.ant-btn) {
  color: #704c79;
  border-color: rgba(235, 47, 150, 0.38);
  background: rgba(255, 255, 255, 0.9);
  box-shadow: none;
}

.json-strategy-universal-preset :deep(.ant-btn:hover) {
  color: #d63384;
  border-color: #ff85c0;
  background: #fff0f6;
}

.json-strategy-ai-agent {
  display: grid;
  gap: 11px;
  padding: 14px 22px;
  border-bottom: 1px solid rgba(190, 222, 222, 0.82);
  background: rgba(244, 251, 251, 0.86);
}

.json-strategy-ai-head,
.json-strategy-ai-title,
.json-strategy-ai-compose,
.json-strategy-ai-result-head {
  display: flex;
  align-items: center;
}

.json-strategy-ai-head {
  justify-content: space-between;
  gap: 14px;
}

/* 思考等级控件与模式切换保持同一行，窄屏时再自动改为纵向排列。 */
.json-strategy-ai-head-controls {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: flex-end;
  gap: 9px;
}

.json-strategy-thinking-control {
  display: grid;
  min-width: 194px;
  grid-template-columns: auto 86px;
  align-items: center;
  gap: 4px 7px;
  color: #315e65;
  font-size: 11px;
  font-weight: 800;
}

.json-strategy-thinking-select {
  width: 86px;
}

.json-strategy-thinking-control small {
  grid-column: 1 / -1;
  color: #496d72;
  font-size: 12px;
  font-weight: 600;
  line-height: 1.35;
}

.json-strategy-ai-title {
  min-width: 0;
  gap: 9px;
  color: #176f73;
}

.json-strategy-ai-title > :deep(.anticon) {
  flex: none;
  font-size: 20px;
}

.json-strategy-ai-title > div {
  display: flex;
  min-width: 0;
  flex-direction: column;
}

.json-strategy-ai-title span {
  color: #315e65;
  font-size: 13px;
  font-weight: 900;
}

.json-strategy-ai-title small {
  margin-top: 2px;
  color: #496d72;
  font-size: 12px;
  font-weight: 700;
}

.json-strategy-ai-source,
.json-strategy-ai-source-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.json-strategy-ai-source {
  min-width: 0;
  justify-content: space-between;
}

.json-strategy-ai-source > span {
  min-width: 0;
  overflow: hidden;
  color: #496d72;
  font-size: 11px;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.json-strategy-ai-source > .json-strategy-ai-source-error {
  color: #cf3f58;
}

/* 面板角色选择区域使用与 AI 主题一致的浅色信息层级。 */
.json-strategy-panel-source {
  display: grid;
  gap: 9px;
  padding: 11px 12px;
  border: 1px solid rgba(127, 187, 188, 0.48);
  border-radius: 8px;
  background: rgba(232, 248, 248, 0.64);
}

.json-strategy-panel-source-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.json-strategy-panel-source-head > div {
  display: grid;
  gap: 3px;
}

.json-strategy-panel-source-head strong {
  color: #315e65;
  font-size: 12px;
}

.json-strategy-panel-source-head small {
  color: #496d72;
  font-size: 11px;
}

.json-strategy-panel-source-head :deep(.ant-tag) {
  margin: 0;
  border-radius: 6px;
  font-weight: 800;
}

.json-strategy-panel-character-select {
  width: 100%;
}

.json-strategy-panel-source-alert {
  margin: 0;
}

.json-strategy-panel-summary-list {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 7px;
}

.json-strategy-panel-summary {
  display: grid;
  min-width: 0;
  gap: 3px;
  padding: 8px;
  border: 1px solid rgba(127, 187, 188, 0.35);
  border-radius: 7px;
  background: rgba(255, 255, 255, 0.78);
}

.json-strategy-panel-summary strong {
  overflow: hidden;
  color: #315e65;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.json-strategy-panel-summary span {
  overflow: hidden;
  color: #496d72;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.json-strategy-ai-compose {
  align-items: flex-end;
  gap: 9px;
}

.json-strategy-ai-compose :deep(.ant-input) {
  border-color: rgba(127, 187, 188, 0.65);
  background: rgba(255, 255, 255, 0.88);
}

.json-strategy-ai-compose :deep(.ant-btn-primary) {
  min-width: 126px;
  background: #28898b;
  box-shadow: none;
}

.json-strategy-ai-compose :deep(.ant-btn-primary:hover) {
  background: #19787b;
}

/* 弹窗挂载在页面外层，用专属类限制高度，标题和底部按钮随内容自然占位。 */
:global(.json-strategy-ai-preview-modal .ant-modal-content) {
  display: flex;
  flex-direction: column;
  max-height: calc(100vh - 32px);
  max-height: calc(100dvh - 32px);
}

:global(.json-strategy-ai-preview-modal .ant-modal-body) {
  min-height: 0;
  overflow-y: auto;
}

/* 将每层单列网格限制在可用宽度内，长动作串和时间轴不会撑宽其他卡片。 */
.json-strategy-ai-preview,
.json-strategy-ai-assessment,
.json-strategy-ai-assessment-card {
  grid-template-columns: minmax(0, 1fr);
}

.json-strategy-ai-preview {
  display: grid;
  gap: 12px;
  overflow-wrap: anywhere;
}

/* 长文件名和角色别名可在弹窗内换行。 */
.json-strategy-ai-result-head {
  flex-wrap: wrap;
  gap: 7px;
}

.json-strategy-ai-preview :deep(.ant-tag) {
  max-width: 100%;
  white-space: normal;
}

.json-strategy-ai-result-head :deep(.ant-tag) {
  margin: 0;
  border-radius: 6px;
  font-weight: 700;
}

.json-strategy-ai-file-recommendation {
  margin-left: auto;
  color: #7b6b80;
  font-size: 11px;
}

.json-strategy-ai-rotation-detail {
  margin: 0;
  color: #6c6171;
  font-size: 11px;
  line-height: 1.55;
}

.json-strategy-ai-rotation-detail b {
  color: #8b5d80;
  font-weight: 800;
}

.json-strategy-ai-preview > p {
  margin: 0;
  color: #5e5365;
  line-height: 1.65;
}

/* 面板策略结论集中展示出招顺序、循环和反应，装备帮助随步骤并入摘要。 */
.json-strategy-ai-assessment {
  display: grid;
  gap: 10px;
}

.json-strategy-ai-assessment-card {
  display: grid;
  gap: 8px;
  padding: 12px 14px;
  border: 1px solid rgba(127, 187, 188, 0.42);
  border-radius: 9px;
  background: rgba(247, 253, 253, 0.88);
}

.json-strategy-ai-cycle-card {
  border-color: rgba(255, 190, 220, 0.78);
  background: rgba(255, 247, 251, 0.88);
}

/* 出招时间线使用编号卡片突出真实运行顺序，避免用户阅读 JSON 字段。 */
.json-strategy-ai-rotation-card {
  border-color: rgba(255, 190, 220, 0.78);
  background: rgba(255, 247, 251, 0.88);
}

.json-strategy-ai-rotation-list {
  display: grid;
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.json-strategy-ai-rotation-item {
  display: grid;
  grid-template-columns: 28px minmax(0, 1fr);
  gap: 9px;
  align-items: start;
  padding: 9px;
  border: 1px solid rgba(255, 190, 220, 0.52);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.78);
}

.json-strategy-ai-rotation-order {
  display: inline-flex;
  width: 26px;
  height: 26px;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  background: #fff0f6;
  color: #d63384;
  font-size: 11px;
  font-weight: 900;
}

.json-strategy-ai-rotation-copy {
  display: grid;
  min-width: 0;
  gap: 4px;
}

.json-strategy-ai-rotation-title {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 7px;
}

.json-strategy-ai-rotation-title strong {
  color: #493454;
  font-size: 12px;
  font-weight: 900;
}

.json-strategy-ai-rotation-title span {
  color: #704c79;
  font-size: 11px;
  font-weight: 800;
}

.json-strategy-ai-rotation-copy p,
.json-strategy-ai-rotation-damage,
.json-strategy-ai-rotation-effects,
.json-strategy-ai-rotation-support {
  margin: 0;
  color: #5e5365;
  font-size: 12px;
  line-height: 1.55;
}

.json-strategy-ai-rotation-copy p b,
.json-strategy-ai-rotation-support b,
.json-strategy-ai-rotation-damage b {
  color: #496d72;
  font-weight: 800;
}

.json-strategy-ai-rotation-effects {
  display: grid;
  gap: 2px;
  padding-left: 16px;
  color: #176f73;
}

.json-strategy-ai-rotation-equipment {
  color: #67536f !important;
}

/* 角色承接与装备帮助共用一个区域，让用户按出招顺序理解队伍配合。 */
.json-strategy-ai-rotation-support {
  display: grid;
  gap: 3px;
  padding: 5px 7px;
  border-left: 2px solid rgba(179, 126, 235, 0.6);
  border-radius: 3px;
  background: rgba(248, 243, 255, 0.72);
}

.json-strategy-ai-rotation-team-support {
  color: #176f73 !important;
}

.json-strategy-ai-rotation-damage {
  color: #176f73;
}

.json-strategy-ai-assessment-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.json-strategy-ai-assessment-head > div {
  display: grid;
  gap: 3px;
}

.json-strategy-ai-assessment-head strong {
  color: #493454;
  font-size: 13px;
  font-weight: 900;
}

.json-strategy-ai-assessment-head small {
  color: #6f6478;
  font-size: 12px;
}

.json-strategy-ai-assessment-card p {
  margin: 0;
  color: #5e5365;
  font-size: 11px;
  line-height: 1.65;
}

.json-strategy-ai-assessment-list {
  display: grid;
  gap: 4px;
  margin: 0;
  padding-left: 18px;
  color: #805000;
  font-size: 11px;
  line-height: 1.55;
}

.json-strategy-ai-assessment-ok {
  color: #356b4c !important;
}

.json-strategy-ai-assessment-muted {
  color: #6f6478 !important;
}

.json-strategy-ai-damage-list,
.json-strategy-ai-equipment-list {
  display: grid;
  gap: 7px;
}

.json-strategy-ai-damage-item,
.json-strategy-ai-equipment-item {
  display: grid;
  gap: 3px;
  padding: 8px 9px;
  border: 1px solid rgba(127, 187, 188, 0.26);
  border-radius: 7px;
  background: rgba(255, 255, 255, 0.74);
}

.json-strategy-ai-damage-title,
.json-strategy-ai-damage-values {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
}

.json-strategy-ai-damage-title strong,
.json-strategy-ai-equipment-item strong {
  color: #493454;
  font-size: 11px;
}

.json-strategy-ai-damage-title span,
.json-strategy-ai-equipment-item > span {
  color: #496d72;
  font-size: 12px;
}

.json-strategy-ai-damage-values span {
  padding: 2px 6px;
  border-radius: 5px;
  background: #eef9f9;
  color: #176f73;
  font-size: 12px;
  font-weight: 800;
}

.json-strategy-ai-damage-item p,
.json-strategy-ai-equipment-item p {
  color: #755f81;
  font-size: 12px;
}

.json-strategy-ai-assessment-lines {
  display: grid;
  gap: 4px;
}

.json-strategy-ai-assessment-lines p {
  padding-left: 10px;
  border-left: 2px solid #b37feb;
}

/* 队伍分析区域把共鸣和特殊轮转证据展示在动作说明之前。 */
.json-strategy-ai-team-analysis {
  display: grid;
  gap: 7px;
  padding: 11px 13px;
  border: 1px solid rgba(255, 190, 220, 0.7);
  border-radius: 8px;
  background: rgba(255, 247, 251, 0.82);
}

.json-strategy-ai-team-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  color: #493454;
  font-size: 12px;
}

.json-strategy-ai-team-head span,
.json-strategy-ai-team-analysis small {
  color: #6f6478;
  font-size: 12px;
}

.json-strategy-ai-team-lines,
.json-strategy-ai-team-hints {
  display: grid;
  gap: 4px;
  margin: 0;
  padding-left: 17px;
  color: #755f81;
  font-size: 11px;
  line-height: 1.55;
}

.json-strategy-ai-team-lines {
  padding-left: 0;
}

.json-strategy-ai-team-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.json-strategy-ai-team-tags :deep(.ant-tag) {
  margin: 0;
}

.json-strategy-ai-preview ul {
  margin: 0;
  padding-left: 18px;
}

.json-strategy-ai-preview pre {
  max-height: 480px;
  margin: 0;
  overflow: auto;
  padding: 14px;
  border-radius: 7px;
  background: #222b2d;
  color: #e6fbfb;
  font-size: 11px;
  line-height: 1.6;
}

/* 说明区域与 JSON 预览分离，保证解释不会被写入策略文件。 */
.json-strategy-ai-explanations {
  display: grid;
  gap: 7px;
  padding: 11px 13px;
  border: 1px solid rgba(127, 187, 188, 0.46);
  border-radius: 8px;
  background: rgba(239, 251, 251, 0.62);
}

.json-strategy-ai-explanations-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  color: #315e65;
  font-size: 12px;
}

.json-strategy-ai-explanations-head span {
  color: #496d72;
  font-size: 12px;
}

.json-strategy-ai-explanation {
  display: grid;
  gap: 3px;
  padding-top: 7px;
  border-top: 1px solid rgba(127, 187, 188, 0.24);
}

.json-strategy-ai-explanation-title {
  display: flex;
  align-items: center;
  gap: 7px;
}

.json-strategy-ai-explanation-title strong {
  color: #493454;
  font-size: 11px;
}

.json-strategy-ai-explanation-title :deep(.ant-tag) {
  margin: 0;
  border-radius: 5px;
  font-size: 12px;
}

.json-strategy-ai-explanation p,
.json-strategy-ai-explanation small {
  margin: 0;
  color: #5e5365;
  font-size: 11px;
  line-height: 1.55;
}

.json-strategy-ai-explanation small {
  color: #496d72;
}

.json-strategy-layout {
  display: grid;
  grid-template-columns: 240px minmax(440px, 1fr) minmax(320px, 0.72fr);
  min-height: 680px;
}

.json-strategy-outline,
.json-strategy-preview {
  min-width: 0;
  background: rgba(255, 248, 252, 0.66);
}

.json-strategy-outline {
  display: flex;
  flex-direction: column;
  border-right: 1px solid rgba(255, 218, 235, 0.82);
}

.json-strategy-preview {
  display: grid;
  grid-template-rows: auto minmax(0, 1fr) auto;
  border-left: 1px solid rgba(255, 218, 235, 0.82);
}

.json-strategy-section-head,
.json-strategy-editor-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.json-strategy-section-head {
  min-height: 60px;
  padding: 12px 14px;
  border-bottom: 1px solid rgba(255, 225, 238, 0.82);
}

.json-strategy-section-head > div,
.json-strategy-editor-title > div {
  display: flex;
  min-width: 0;
  flex-direction: column;
}

.json-strategy-section-head span,
.json-strategy-editor-title span {
  color: #3f274c;
  font-size: 14px;
  font-weight: 900;
}

.json-strategy-section-head small,
.json-strategy-editor-title small {
  margin-top: 2px;
  color: #6f6478;
  font-size: 11px;
  font-weight: 700;
}

.json-strategy-template-row {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px 12px;
  border-bottom: 1px solid rgba(255, 229, 241, 0.76);
}

.json-strategy-template-row :deep(.ant-select) {
  width: 100%;
}

.json-strategy-template-row small {
  color: #6f6478;
  font-size: 11px;
  line-height: 1.45;
}

.json-strategy-action-list {
  min-height: 240px;
  flex: 1;
  overflow-y: auto;
  padding: 8px;
}

.json-strategy-action-list :deep(.ant-empty) {
  margin-top: 70px;
}

.json-strategy-action-item {
  display: grid;
  width: 100%;
  min-height: 58px;
  grid-template-columns: 34px minmax(0, 1fr) 24px;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
  padding: 7px 8px;
  border: 1px solid transparent;
  border-radius: 7px;
  background: transparent;
  color: #5c4867;
  text-align: left;
  cursor: pointer;
  transition: border-color 0.18s ease, background 0.18s ease, transform 0.18s ease;
}

.json-strategy-action-item:hover {
  border-color: rgba(255, 190, 220, 0.78);
  background: rgba(255, 255, 255, 0.76);
}

.json-strategy-action-item--active {
  border-color: #ffadd2;
  background: rgba(255, 240, 247, 0.96);
  box-shadow: inset 3px 0 0 #eb2f96;
}

.json-strategy-action-item--invalid:not(.json-strategy-action-item--active) {
  border-color: rgba(255, 120, 117, 0.45);
}

.json-strategy-action-priority {
  display: inline-flex;
  width: 32px;
  height: 32px;
  align-items: center;
  justify-content: center;
  border-radius: 6px;
  background: rgba(255, 225, 239, 0.9);
  color: #d63384;
  font-size: 11px;
  font-weight: 900;
}

.json-strategy-action-copy {
  display: flex;
  min-width: 0;
  flex-direction: column;
}

.json-strategy-action-copy strong,
.json-strategy-action-copy small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.json-strategy-action-copy strong {
  color: #493454;
  font-size: 12px;
}

.json-strategy-action-copy small {
  margin-top: 3px;
  color: #6f6478;
  font-size: 12px;
}

.json-strategy-action-method {
  color: #704c79;
  font-size: 11px;
  font-weight: 900;
  text-align: center;
}

.json-strategy-outline-tools {
  justify-content: center;
  padding: 10px 12px;
  border-top: 1px solid rgba(255, 225, 238, 0.82);
}

.json-strategy-editor {
  min-width: 0;
  background: rgba(255, 255, 255, 0.72);
}

.json-strategy-tabs :deep(.ant-tabs-nav) {
  margin: 0;
  padding: 0 18px;
  background: rgba(255, 250, 253, 0.72);
}

.json-strategy-tabs :deep(.ant-tabs-content-holder) {
  padding: 18px;
}

.json-strategy-action-form,
.json-strategy-tab-panel {
  display: grid;
  gap: 18px;
}

.json-strategy-form-grid {
  display: grid;
  grid-template-columns: minmax(180px, 1fr) minmax(180px, 1fr) 100px 116px;
  gap: 12px;
  align-items: end;
}

.json-strategy-priority-field :deep(.ant-input-number) {
  width: 100%;
}

.json-strategy-switch-field {
  display: flex;
  min-height: 56px;
  flex-direction: column;
  align-items: flex-start;
  justify-content: space-between;
  padding: 8px 10px;
  border: 1px solid #ffd6e7;
  border-radius: 6px;
  background: rgba(255, 248, 252, 0.82);
}

.json-strategy-condition-builder,
.json-strategy-command-builder,
.json-strategy-more-priority {
  min-width: 0;
  max-width: 100%;
  padding-top: 16px;
  border-top: 1px solid rgba(255, 225, 238, 0.9);
}

.json-strategy-editor-title {
  margin-bottom: 10px;
}

.json-strategy-code-input :deep(input),
.json-strategy-code-textarea :deep(textarea),
.json-strategy-preview code {
  font-family: Consolas, "Courier New", monospace;
}

.json-strategy-preset-list,
.json-strategy-action-library,
.json-strategy-command-chips {
  display: flex;
  min-width: 0;
  max-width: 100%;
  flex-wrap: wrap;
  gap: 7px;
}

.json-strategy-preset-list {
  margin-top: 9px;
}

.json-strategy-preset {
  display: inline-flex;
  min-height: 32px;
  align-items: center;
  gap: 6px;
  padding: 5px 8px;
  border: 1px solid rgba(255, 205, 228, 0.9);
  border-radius: 6px;
  background: rgba(255, 249, 252, 0.88);
  color: #704c79;
  cursor: pointer;
}

.json-strategy-preset:hover,
.json-strategy-library-action:hover {
  border-color: #ff85c0;
  background: #fff0f6;
}

.json-strategy-preset span {
  font-size: 11px;
  font-weight: 800;
}

.json-strategy-preset code {
  color: #704c79;
  font-size: 12px;
}

.json-strategy-command-chips {
  min-height: 54px;
  align-content: flex-start;
  margin-bottom: 8px;
  padding: 9px;
  border: 1px dashed rgba(255, 190, 220, 0.9);
  border-radius: 7px;
  background: rgba(255, 248, 252, 0.64);
}

.json-strategy-command-chips :deep(.ant-empty) {
  width: 100%;
  margin: 0;
}

.json-strategy-command-chip {
  display: inline-flex;
  min-height: 26px;
  align-items: center;
  margin: 0;
  border-radius: 6px;
  background: #fff0f6;
  color: #67536f;
  font-family: Consolas, "Courier New", monospace;
}

.json-strategy-command-chip > span {
  margin-right: 5px;
  color: #704c79;
  font-weight: 900;
}

.json-strategy-action-card { grid-template-columns: 34px minmax(0, 1fr) 24px; align-items: start; }
.json-strategy-action-card .json-strategy-action-copy { gap: 3px; }
.json-strategy-action-card .json-strategy-action-copy em { overflow: hidden; color: #6f6478; font-size: 11px; font-style: normal; text-overflow: ellipsis; white-space: nowrap; }
.json-strategy-action-card-commands, .json-strategy-action-card-summary { grid-column: 2 / -1; overflow: hidden; color: #67536f; font-size: 11px; line-height: 1.5; text-overflow: ellipsis; white-space: nowrap; }
.json-strategy-action-card-tuning { grid-column: 2 / -1; display: flex; gap: 5px; justify-content: flex-end; }
.json-strategy-action-card-tuning :deep(.ant-btn) { height: 24px; padding-inline: 6px; color: #704c79; border-color: #dfc7e1; font-size: 11px; }
.json-strategy-character-groups :deep(.ant-collapse-header) { color: #493454; font-size: 12px; font-weight: 800; }
.json-strategy-character-groups :deep(.ant-collapse-content-box) { padding: 0 0 4px; }

.json-strategy-library-tabs :deep(.ant-tabs-nav) {
  margin: 0 0 8px;
  padding: 0;
  background: transparent;
}

.json-strategy-action-library {
  max-height: 180px;
  overflow-y: auto;
  padding: 2px 1px 9px;
}

.json-strategy-library-action {
  display: inline-flex;
  min-width: 88px;
  min-height: 42px;
  flex-direction: column;
  align-items: flex-start;
  justify-content: center;
  padding: 6px 9px;
  border: 1px solid rgba(255, 214, 231, 0.9);
  border-radius: 7px;
  background: #fff;
  color: #493454;
  cursor: pointer;
}

.json-strategy-library-action strong {
  font-size: 11px;
}

.json-strategy-library-action code {
  margin-top: 2px;
  color: #704c79;
  font-size: 12px;
}

.json-strategy-command-builder > .json-strategy-field {
  margin-top: 10px;
}

.json-strategy-priority-row,
.json-strategy-pre-action-row,
.json-strategy-config-row {
  display: grid;
  gap: 8px;
  align-items: center;
  margin-top: 8px;
}

.json-strategy-priority-row {
  grid-template-columns: minmax(0, 1fr) 100px 34px;
}

.json-strategy-pre-action-row {
  grid-template-columns: 26px minmax(0, 1fr) 34px;
}

.json-strategy-pre-action-row > span {
  color: #704c79;
  font-size: 12px;
  font-weight: 900;
  text-align: center;
}

.json-strategy-config-row {
  grid-template-columns: minmax(120px, 0.42fr) minmax(0, 1fr) 34px;
}

.json-strategy-priority-row :deep(.ant-input-number) {
  width: 100%;
}

.json-strategy-priority-row :deep(.ant-btn),
.json-strategy-pre-action-row :deep(.ant-btn),
.json-strategy-config-row :deep(.ant-btn) {
  width: 34px;
  padding: 0;
}

.json-strategy-preview pre {
  min-height: 0;
  margin: 0;
  overflow: auto;
  padding: 14px;
  background: #281f2d;
  color: #ffe6f1;
  font-size: 11px;
  line-height: 1.65;
  white-space: pre;
}

.json-strategy-validation {
  max-height: 170px;
  overflow-y: auto;
  padding: 12px 14px;
  border-top: 1px solid rgba(255, 218, 235, 0.82);
  background: rgba(255, 252, 254, 0.96);
}

.json-strategy-validation-head {
  display: flex;
  align-items: center;
  gap: 7px;
  color: #356b4c;
  font-size: 12px;
  font-weight: 900;
}

.json-strategy-validation:has(ul) .json-strategy-validation-head {
  color: #805000;
}

.json-strategy-validation p,
.json-strategy-validation ul {
  margin: 7px 0 0;
  color: #755f81;
  font-size: 11px;
  line-height: 1.55;
}

.json-strategy-validation ul {
  padding-left: 17px;
}

.json-strategy-compatibility-warnings {
  color: #805000 !important;
}

.json-strategy-view-row {
  display: grid;
  min-width: 0;
  max-width: 100%;
  grid-template-columns: minmax(0, 1fr);
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-bottom: 1px solid rgba(255, 229, 241, 0.76);
}

.json-strategy-view-row :deep(.ant-segmented) {
  display: flex;
  width: 100%;
  min-width: 0;
  max-width: 100%;
  flex-wrap: wrap;
}

.json-strategy-view-row :deep(.ant-segmented-item) {
  flex: 1;
}

.json-strategy-view-row :deep(.ant-segmented-item-content) {
  width: 100%;
  text-align: center;
}

/* 视图切换占满第一行，模板入口独立到第二行，避免窄栏横向遮挡。 */
.json-strategy-view-row > :deep(.ant-dropdown) {
  justify-self: end;
  min-width: 0;
  max-width: 100%;
}
.json-strategy-view-row > :deep(.ant-dropdown) .ant-btn { max-width: 100%; }

.json-strategy-template-menu-item {
  display: flex;
  min-width: 200px;
  flex-direction: column;
}

.json-strategy-template-menu-item strong {
  color: #493454;
  font-size: 12px;
}

.json-strategy-template-menu-item small {
  margin-top: 2px;
  color: #6f6478;
  font-size: 11px;
}

.json-strategy-inline-error {
  margin: 5px 0 0;
  color: #cf3f58;
  font-size: 11px;
  font-weight: 700;
  line-height: 1.5;
}

.json-strategy-inline-warning {
  margin: 5px 0 0;
  color: #805000;
  font-size: 11px;
  font-weight: 700;
  line-height: 1.5;
}

.json-strategy-token-row {
  display: flex;
  min-width: 0;
  max-width: 100%;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 10px;
  padding: 9px;
  border: 1px dashed rgba(190, 222, 222, 0.95);
  border-radius: 7px;
  background: rgba(244, 251, 251, 0.7);
}

.json-strategy-token {
  display: inline-flex;
  min-height: 28px;
  align-items: center;
  padding: 3px 8px;
  border: 1px solid rgba(127, 187, 188, 0.5);
  border-radius: 6px;
  background: #fff;
  color: #176f73;
  font-size: 11px;
  font-weight: 800;
  cursor: pointer;
  transition: border-color 0.15s ease, background 0.15s ease;
}

.json-strategy-token:hover {
  border-color: #356b4c;
  background: #eef9f9;
}

.json-strategy-token--modern span {
  color: #805000;
}

.json-strategy-token--operator {
  min-width: 30px;
  justify-content: center;
  padding: 3px 6px;
}

.json-strategy-token--operator code {
  color: #5e5365;
  font-weight: 900;
}

.json-strategy-token--clear {
  border-color: rgba(255, 205, 228, 0.95);
  color: #704c79;
}

.json-strategy-token--clear:hover {
  border-color: #ff85c0;
  background: #fff0f6;
}

.json-strategy-token-divider {
  width: 1px;
  min-height: 22px;
  margin: 0 3px;
  background: rgba(190, 222, 222, 0.95);
}

.json-strategy-token-tip {
  display: grid;
  max-width: 320px;
  gap: 4px;
  font-size: 11px;
  line-height: 1.5;
}

.json-strategy-token-tip code {
  color: #a7f3f3;
}

.json-strategy-token-tip-modern {
  color: #ffd591;
}

.json-strategy-command-head-actions {
  display: flex;
  align-items: center;
  gap: 9px;
}

.json-strategy-command-head-actions strong {
  color: #704c79;
  font-size: 12px;
}

.json-strategy-command-chip {
  cursor: grab;
}

.json-strategy-command-chip:active {
  cursor: grabbing;
}

.json-strategy-command-chip--invalid {
  border-color: #ffa39e !important;
  background: #fff1f0 !important;
  color: #cf3f58 !important;
}

.json-strategy-command-chip--dragging {
  border-color: #704c79 !important;
  background: #fff8fc !important;
  box-shadow: inset 0 0 0 1px rgba(112, 76, 121, 0.18);
}

.json-strategy-command-chip-text {
  margin-right: 0;
  color: inherit;
  font-weight: 600;
  cursor: pointer;
  text-decoration: underline dotted transparent;
  text-underline-offset: 3px;
}

.json-strategy-command-chip-text:hover {
  text-decoration-color: currentcolor;
}

/* 自定义卡片、快捷按钮和可点击指令提供统一且清晰的键盘焦点环。 */
.json-strategy-workbench :is(
  .json-strategy-source-card,
  .json-strategy-guided-chip,
  .json-strategy-action-item,
  .json-strategy-preset,
  .json-strategy-library-action,
  .json-strategy-token,
  .json-strategy-command-chip-text,
  .json-strategy-file-recommendation button
):focus-visible {
  outline: 3px solid #704c79;
  outline-offset: 3px;
  box-shadow: 0 0 0 2px rgba(255, 255, 255, 0.94);
}

.json-strategy-workbench :deep(.ant-btn:focus-visible),
.json-strategy-workbench :deep(.ant-select-focused .ant-select-selector),
.json-strategy-workbench :deep(.ant-input:focus-visible),
.json-strategy-workbench :deep(.ant-input-affix-wrapper:focus-within),
.json-strategy-workbench :deep(.ant-input-number-focused),
.json-strategy-workbench :deep(.ant-switch:focus-visible) {
  outline: 3px solid #704c79;
  outline-offset: 2px;
}

.json-strategy-command-edit {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 7px;
  margin-top: 9px;
  padding: 9px;
  border: 1px solid rgba(255, 190, 220, 0.95);
  border-radius: 7px;
  background: rgba(255, 248, 252, 0.85);
}

.json-strategy-action-reference {
  display: flex;
  min-width: 0;
  max-width: 100%;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 9px;
  margin-top: 9px;
  padding: 9px;
  border: 1px solid rgba(190, 222, 222, 0.9);
  border-radius: 7px;
  background: rgba(244, 251, 251, 0.72);
}

.json-strategy-action-reference > span {
  color: var(--json-strategy-label);
  font-size: 12px;
  font-weight: 800;
}

.json-strategy-action-reference-select {
  flex: 1 1 220px;
  min-width: 0;
  max-width: 100%;
}

.json-strategy-action-reference small {
  width: 100%;
  color: var(--json-strategy-text-muted);
  font-size: 12px;
  line-height: 1.5;
}

.json-strategy-action-reference code,
.json-strategy-duration-tuner code {
  color: var(--json-strategy-code);
  font-family: Consolas, "Courier New", monospace;
  font-weight: 700;
}

.json-strategy-duration-tuner {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 7px;
  margin-top: 8px;
  padding: 7px 9px;
  border: 1px solid rgba(190, 222, 222, 0.9);
  border-radius: 7px;
  background: rgba(244, 251, 251, 0.72);
  color: var(--json-strategy-text-muted);
  font-size: 12px;
}

.json-strategy-duration-tuner > span {
  margin-right: auto;
}

.json-strategy-command-edit .json-strategy-code-input {
  flex: 1;
  min-width: 160px;
}

.json-strategy-ai-mappings {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 7px;
}

.json-strategy-ai-mappings > span {
  color: #755f81;
  font-size: 12px;
  font-weight: 800;
}

.json-strategy-ai-mappings :deep(.ant-tag) {
  margin: 0;
  border-radius: 6px;
  font-weight: 700;
}

.json-strategy-ai-diff {
  padding: 11px 13px;
  border: 1px solid rgba(255, 205, 228, 0.9);
  border-radius: 8px;
  background: rgba(255, 248, 252, 0.72);
}

.json-strategy-ai-diff-head {
  display: flex;
  /* 窄屏允许差异数量标签换到下一行。 */
  flex-wrap: wrap;
  align-items: center;
  gap: 7px;
}

.json-strategy-ai-diff-head > span {
  color: #3f274c;
  font-size: 12px;
  font-weight: 900;
}

.json-strategy-ai-diff-head :deep(.ant-tag) {
  margin: 0;
  border-radius: 6px;
  font-weight: 700;
}

/* AI 差异选择区使用紧凑网格，方便用户只应用需要的动作修改。 */
.json-strategy-ai-diff-selection {
  display: grid;
  gap: 6px 12px;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  margin-top: 10px;
}

/* 复选框保留原有大小，长动作名在标签剩余宽度内折行。 */
.json-strategy-ai-diff-selection :deep(.ant-checkbox-wrapper),
.json-strategy-ai-diff-selection :deep(.ant-checkbox + span) {
  min-width: 0;
  white-space: normal;
  overflow-wrap: anywhere;
}

.json-strategy-ai-diff ul {
  margin: 9px 0 0;
  padding: 0;
  list-style: none;
}

/* 差异行依次展示类型、动作名和完整指令，长名称和指令各自在列内换行。 */
.json-strategy-ai-diff li {
  display: grid;
  grid-template-columns: auto fit-content(35%) minmax(0, 1fr);
  align-items: baseline;
  gap: 8px;
  margin-top: 6px;
  font-size: 11px;
}

.json-strategy-ai-diff li:first-child {
  margin-top: 0;
}

.json-strategy-ai-diff li em {
  padding: 1px 7px;
  border-radius: 5px;
  background: #fff0f6;
  color: #704c79;
  font-size: 12px;
  font-style: normal;
  font-weight: 900;
}

.json-strategy-ai-diff li strong {
  color: #493454;
}

.json-strategy-ai-diff li code {
  color: #67536f;
  font-family: Consolas, "Courier New", monospace;
}

.json-strategy-help {
  display: grid;
  gap: 20px;
}

.json-strategy-help h4 {
  margin: 0 0 8px;
  color: #3f274c;
  font-size: 14px;
}

.json-strategy-help p {
  margin: 6px 0 0;
  color: #5e5365;
  font-size: 12px;
  line-height: 1.7;
}

.json-strategy-help a {
  color: #704c79;
  font-weight: 800;
}

.json-strategy-help table {
  width: 100%;
  border-collapse: collapse;
  font-size: 11px;
}

.json-strategy-help th,
.json-strategy-help td {
  padding: 6px 8px;
  border: 1px solid rgba(255, 218, 235, 0.85);
  color: #5e5365;
  line-height: 1.55;
  text-align: left;
  vertical-align: top;
}

.json-strategy-help th {
  background: rgba(255, 240, 247, 0.9);
  color: #493454;
  font-weight: 900;
}

.json-strategy-help td code {
  color: #67536f;
  font-family: Consolas, "Courier New", monospace;
  word-break: break-all;
}

.json-strategy-help ul {
  margin: 0;
  padding-left: 18px;
  color: #5e5365;
  font-size: 12px;
  line-height: 1.8;
}

.json-strategy-help-version {
  margin: 0;
  border-radius: 5px;
  font-size: 12px;
  font-weight: 800;
}

@media (max-width: 1280px) {
  .json-strategy-layout {
    grid-template-columns: 220px minmax(0, 1fr);
  }

  .json-strategy-preview {
    grid-column: 1 / -1;
    min-height: 460px;
    border-top: 1px solid rgba(255, 218, 235, 0.82);
    border-left: 0;
  }

  .json-strategy-preview pre {
    max-height: 440px;
  }
}

@media (max-width: 900px) {
  .json-strategy-header {
    align-items: flex-start;
  }

  .json-strategy-meta {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .json-strategy-save-target {
    grid-column: 1 / -1;
  }

  .json-strategy-form-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .json-strategy-source-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .json-strategy-simple-save-fields {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 768px) {
  .json-strategy-wizard {
    margin: 12px 14px 0;
    padding: 16px;
  }

  .json-strategy-wizard-head {
    flex-direction: column;
    gap: 9px;
  }

  .json-strategy-wizard-head h3 {
    font-size: 20px;
  }

  .json-strategy-wizard-steps {
    margin: 16px 0;
  }

  .json-strategy-wizard-steps :deep(.ant-steps-item-description) {
    display: none;
  }

  .json-strategy-source-grid {
    grid-template-columns: 1fr;
  }

  .json-strategy-source-card {
    min-height: 0;
  }

  .json-strategy-wizard-secondary-actions,
  .json-strategy-wizard-refine-load,
  .json-strategy-wizard-universal {
    align-items: stretch;
    flex-direction: column;
  }

  .json-strategy-wizard-secondary-actions :deep(.ant-btn),
  .json-strategy-wizard-refine-load :deep(.ant-btn),
  .json-strategy-wizard-refine-load .ant-input-group-wrapper,
  .json-strategy-wizard-universal :deep(.ant-btn) {
    width: 100%;
  }

  .json-strategy-wizard-context,
  .json-strategy-wizard-draft-state {
    align-items: stretch;
    flex-direction: column;
  }

  .json-strategy-simple-save-fields {
    grid-template-columns: 1fr;
  }

  .json-strategy-simple-save-actions {
    flex-direction: column-reverse;
  }

  .json-strategy-simple-save-actions :deep(.ant-btn) {
    width: 100%;
  }

  .json-strategy-flow-guide { grid-template-columns: 1fr; margin: 12px 14px 0; }
  .json-strategy-ai-research-strip { grid-template-columns: 1fr; }
  .json-strategy-ai-research-strip small { grid-column: auto; }

  .json-strategy-guided-start,
  .json-strategy-simple-head {
    align-items: stretch;
    flex-direction: column;
    margin: 12px 14px 0;
    padding: 16px;
  }

  .json-strategy-guided-actions {
    min-width: 0;
    justify-content: flex-start;
  }

  .json-strategy-guided-actions > span {
    text-align: left;
  }

  .json-strategy-simple-result {
    margin: 12px 14px 18px;
    padding: 16px;
  }

  .json-strategy-simple-actions {
    justify-content: space-between;
    white-space: normal;
  }

  .json-strategy-simple-actions :deep(.ant-btn) {
    flex: 1;
  }


  .json-strategy-header {
    flex-direction: column;
    gap: 12px;
    padding: 14px;
  }

  .json-strategy-heading h2 {
    font-size: 20px;
  }

  .json-strategy-toolbar {
    width: 100%;
    justify-content: flex-start;
  }

  .json-strategy-toolbar :deep(.ant-btn-primary) {
    width: 100%;
    flex: 1 0 100%;
  }

  .json-strategy-meta {
    grid-template-columns: 1fr;
    padding: 12px 14px;
  }

  .json-strategy-description-field {
    grid-column: auto;
  }

  .json-strategy-ai-agent {
    padding: 12px 14px;
  }

  .json-strategy-universal-preset {
    align-items: stretch;
    flex-direction: column;
    padding: 12px 14px;
  }

  .json-strategy-universal-preset :deep(.ant-btn) {
    width: 100%;
  }

  .json-strategy-ai-head {
    align-items: stretch;
    flex-direction: column;
  }

  .json-strategy-ai-head-controls {
    align-items: stretch;
    flex-direction: column;
  }

  .json-strategy-ai-head-controls :deep(.ant-segmented) {
    width: 100%;
  }

  .json-strategy-ai-head-controls :deep(.ant-segmented-item) {
    flex: 1;
    text-align: center;
  }

  .json-strategy-thinking-control {
    width: 100%;
    grid-template-columns: auto minmax(0, 1fr);
  }

  .json-strategy-thinking-select {
    width: 100%;
  }

  .json-strategy-ai-source {
    align-items: stretch;
    flex-direction: column;
  }

  .json-strategy-ai-source-actions {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .json-strategy-ai-diff-selection {
    /* 手机单列同样允许长名称收缩到正文宽度。 */
    grid-template-columns: minmax(0, 1fr);
  }

  .json-strategy-ai-source-actions :deep(.ant-btn) {
    min-width: 0;
  }

  /* 小屏幕按两列排列面板摘要，保证所选角色信息仍可扫描。 */
  .json-strategy-panel-summary-list {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .json-strategy-ai-compose {
    align-items: stretch;
    flex-direction: column;
  }

  .json-strategy-ai-compose :deep(.ant-btn-primary) {
    width: 100%;
  }

  .json-strategy-save-target {
    grid-column: auto;
  }

  .json-strategy-layout {
    display: block;
    min-height: 0;
  }

  .json-strategy-outline {
    min-height: 390px;
    border-right: 0;
    border-bottom: 1px solid rgba(255, 218, 235, 0.82);
  }

  .json-strategy-action-list {
    max-height: 300px;
  }

  .json-strategy-tabs :deep(.ant-tabs-content-holder) {
    padding: 14px;
  }

  .json-strategy-form-grid {
    grid-template-columns: 1fr;
  }

  .json-strategy-switch-field {
    min-height: 50px;
    flex-direction: row;
    align-items: center;
  }

  .json-strategy-priority-row {
    grid-template-columns: minmax(0, 1fr) 76px 34px;
  }

  .json-strategy-config-row {
    grid-template-columns: minmax(95px, 0.45fr) minmax(0, 1fr) 34px;
  }

  .json-strategy-preview {
    min-height: 420px;
  }
}

@media (max-width: 480px) {
  /* 极窄屏幕改为单列，避免角色武器和评分发生横向溢出。 */
  .json-strategy-panel-summary-list {
    grid-template-columns: 1fr;
  }
}
</style>

<style>

/* 深色玻璃主题：策略工作区采用玻璃面板，次级内容采用分层深色底色。 */
html[data-theme="dark"] .json-strategy-workbench {
  --abgi-canvas: #1f2430;
  --abgi-surface: #252b38;
  --abgi-surface-solid: #252b38;
  --abgi-surface-2: #2d3444;
  --abgi-field: #353d50;
  --abgi-accent: #7aa2f7;
  --abgi-accent-text: #edf1f7;
  --abgi-text: #edf1f7;
  --abgi-text-secondary: #b8c0d4;
  --abgi-text-muted: rgba(226, 232, 240, 0.68);
  --abgi-border: rgba(226, 232, 240, 0.14);
  --abgi-field-border: rgba(226, 232, 240, 0.2);
  --abgi-separator: rgba(226, 232, 240, 0.1);
  --abgi-accent-soft: rgba(122, 162, 247, 0.18);
  border-color: var(--abgi-border) !important; background: var(--abgi-surface) !important; box-shadow: var(--abgi-shadow) !important;
  color: var(--abgi-text);
  backdrop-filter: blur(20px) saturate(180%) !important;
}

.json-strategy-ai-preview-tabs { margin: 12px 0; }
.json-strategy-ai-preview-tabs .ant-tabs-nav { margin-bottom: 12px; }
.json-strategy-ai-diff-tab { min-width: 0; max-width: 100%; }
.json-strategy-ai-diff-content { min-width: 0; max-width: 100%; }
.json-strategy-ai-json-tab { min-width: 0; max-width: 100%; }
.json-strategy-ai-json-toolbar { display: flex; min-width: 0; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 8px; color: var(--json-strategy-text-muted); font-size: 12px; }
.json-strategy-ai-json-tab pre { max-width: 100%; max-height: 480px; margin: 0; overflow: auto; padding: 14px; border-radius: 8px; background: #281f2d; color: #ffe6f1; font: 11px/1.65 Consolas, "Courier New", monospace; white-space: pre; }
html[data-theme="dark"] .json-strategy-header {
  border-bottom-color: var(--abgi-separator) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .json-strategy-heading h2,
html[data-theme="dark"] .json-strategy-wizard-head h3,
html[data-theme="dark"] .json-strategy-wizard-head p,
html[data-theme="dark"] .json-strategy-wizard-context-copy p,
html[data-theme="dark"] .json-strategy-wizard-steps .ant-steps-item-process .ant-steps-item-title,
html[data-theme="dark"] .json-strategy-wizard-steps .ant-steps-item-finish .ant-steps-item-title,
html[data-theme="dark"] .json-strategy-wizard-source-head strong,
html[data-theme="dark"] .json-strategy-wizard-source-head span,
html[data-theme="dark"] .json-strategy-source-card > .anticon,
html[data-theme="dark"] .json-strategy-source-card strong,
html[data-theme="dark"] .json-strategy-source-card span,
html[data-theme="dark"] .json-strategy-wizard-context-copy > span,
html[data-theme="dark"] .json-strategy-wizard-context-copy > strong,
html[data-theme="dark"] .json-strategy-wizard-draft-state strong,
html[data-theme="dark"] .json-strategy-wizard-draft-state span,
html[data-theme="dark"] .json-strategy-wizard-current-source span,
html[data-theme="dark"] .json-strategy-wizard-current-source strong,
html[data-theme="dark"] .json-strategy-flow-card strong,
html[data-theme="dark"] .json-strategy-ai-research-strip span,
html[data-theme="dark"] .json-strategy-ai-research-strip strong,
html[data-theme="dark"] .json-strategy-guided-copy h3,
html[data-theme="dark"] .json-strategy-simple-head h3,
html[data-theme="dark"] .json-strategy-guided-copy p,
html[data-theme="dark"] .json-strategy-simple-head p,
html[data-theme="dark"] .json-strategy-guided-actions > span,
html[data-theme="dark"] .json-strategy-simple-step strong,
html[data-theme="dark"] .json-strategy-simple-step span,
html[data-theme="dark"] .json-strategy-simple-step .json-strategy-simple-order,
html[data-theme="dark"] .json-strategy-simple-step p,
html[data-theme="dark"] .json-strategy-simple-detail,
html[data-theme="dark"] .json-strategy-simple-detail b,
html[data-theme="dark"] .json-strategy-overview-summary,
html[data-theme="dark"] .json-strategy-simple-assessment p,
html[data-theme="dark"] .json-strategy-simple-assessment span,
html[data-theme="dark"] .json-strategy-save-target > span,
html[data-theme="dark"] .json-strategy-file-recommendation,
html[data-theme="dark"] .json-strategy-universal-copy,
html[data-theme="dark"] .json-strategy-thinking-control,
html[data-theme="dark"] .json-strategy-ai-title,
html[data-theme="dark"] .json-strategy-ai-title span,
html[data-theme="dark"] .json-strategy-panel-source-head strong,
html[data-theme="dark"] .json-strategy-panel-summary strong,
html[data-theme="dark"] .json-strategy-panel-summary span,
html[data-theme="dark"] .json-strategy-ai-file-recommendation,
html[data-theme="dark"] .json-strategy-ai-rotation-detail,
html[data-theme="dark"] .json-strategy-ai-rotation-detail b,
html[data-theme="dark"] .json-strategy-ai-preview > p,
html[data-theme="dark"] .json-strategy-ai-rotation-title strong,
html[data-theme="dark"] .json-strategy-ai-rotation-title span,
html[data-theme="dark"] .json-strategy-ai-rotation-copy p,
html[data-theme="dark"] .json-strategy-ai-rotation-damage,
html[data-theme="dark"] .json-strategy-ai-rotation-effects,
html[data-theme="dark"] .json-strategy-ai-rotation-copy p b,
html[data-theme="dark"] .json-strategy-ai-rotation-support b,
html[data-theme="dark"] .json-strategy-ai-rotation-damage b,
html[data-theme="dark"] .json-strategy-ai-rotation-equipment,
html[data-theme="dark"] .json-strategy-ai-rotation-team-support,
html[data-theme="dark"] .json-strategy-ai-assessment-head strong,
html[data-theme="dark"] .json-strategy-ai-assessment-card p,
html[data-theme="dark"] .json-strategy-ai-damage-title strong,
html[data-theme="dark"] .json-strategy-ai-equipment-item strong,
html[data-theme="dark"] .json-strategy-ai-damage-title span,
html[data-theme="dark"] .json-strategy-ai-equipment-item > span,
html[data-theme="dark"] .json-strategy-ai-damage-item p,
html[data-theme="dark"] .json-strategy-ai-equipment-item p,
html[data-theme="dark"] .json-strategy-ai-team-head,
html[data-theme="dark"] .json-strategy-ai-team-head span,
html[data-theme="dark"] .json-strategy-ai-team-lines,
html[data-theme="dark"] .json-strategy-ai-explanations-head,
html[data-theme="dark"] .json-strategy-ai-explanations-head span,
html[data-theme="dark"] .json-strategy-ai-explanation-title strong,
html[data-theme="dark"] .json-strategy-ai-explanation p,
html[data-theme="dark"] .json-strategy-section-head span,
html[data-theme="dark"] .json-strategy-editor-title span,
html[data-theme="dark"] .json-strategy-action-copy strong,
html[data-theme="dark"] .json-strategy-action-method,
html[data-theme="dark"] .json-strategy-preset code,
html[data-theme="dark"] .json-strategy-command-chip > span,
html[data-theme="dark"] .json-strategy-library-action code,
html[data-theme="dark"] .json-strategy-pre-action-row > span,
html[data-theme="dark"] .json-strategy-validation p,
html[data-theme="dark"] .json-strategy-validation ul,
html[data-theme="dark"] .json-strategy-template-menu-item strong,
html[data-theme="dark"] .json-strategy-token--modern span,
html[data-theme="dark"] .json-strategy-token--operator code,
html[data-theme="dark"] .json-strategy-token-tip code,
html[data-theme="dark"] .json-strategy-token-tip-modern,
html[data-theme="dark"] .json-strategy-command-head-actions strong,
html[data-theme="dark"] .json-strategy-ai-mappings > span,
html[data-theme="dark"] .json-strategy-ai-diff-head > span,
html[data-theme="dark"] .json-strategy-ai-diff li strong,
html[data-theme="dark"] .json-strategy-ai-diff li code {
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .json-strategy-wizard-steps .ant-steps-item-process .ant-steps-icon,
html[data-theme="dark"] .json-strategy-wizard-steps .ant-steps-item-finish .ant-steps-item-icon > .ant-steps-icon {
  color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .json-strategy-kicker,
html[data-theme="dark"] .json-strategy-toolbar-label,
html[data-theme="dark"] .json-strategy-source-card small,
html[data-theme="dark"] .json-strategy-flow-card small,
html[data-theme="dark"] .json-strategy-ai-research-strip small,
html[data-theme="dark"] .json-strategy-guided-kicker,
html[data-theme="dark"] .json-strategy-field > span,
html[data-theme="dark"] .json-strategy-switch-field > span,
html[data-theme="dark"] .json-strategy-universal-copy span,
html[data-theme="dark"] .json-strategy-universal-copy small,
html[data-theme="dark"] .json-strategy-thinking-control small,
html[data-theme="dark"] .json-strategy-ai-title small,
html[data-theme="dark"] .json-strategy-ai-source > span,
html[data-theme="dark"] .json-strategy-panel-source-head small,
html[data-theme="dark"] .json-strategy-ai-assessment-head small,
html[data-theme="dark"] .json-strategy-ai-assessment-muted,
html[data-theme="dark"] .json-strategy-ai-team-analysis small,
html[data-theme="dark"] .json-strategy-ai-team-hints,
html[data-theme="dark"] .json-strategy-ai-explanation small,
html[data-theme="dark"] .json-strategy-section-head small,
html[data-theme="dark"] .json-strategy-editor-title small,
html[data-theme="dark"] .json-strategy-action-copy small,
html[data-theme="dark"] .json-strategy-template-menu-item small,
html[data-theme="dark"] .json-strategy-help h4,
html[data-theme="dark"] .json-strategy-help p,
html[data-theme="dark"] .json-strategy-help a,
html[data-theme="dark"] .json-strategy-help td code,
html[data-theme="dark"] .json-strategy-help ul {
  color: var(--abgi-text-secondary) !important;
}
html[data-theme="dark"] .json-strategy-wizard,
html[data-theme="dark"] .json-strategy-flow-card {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface) !important; box-shadow: var(--abgi-shadow) !important; backdrop-filter: blur(20px) saturate(180%) !important;
}
html[data-theme="dark"] .json-strategy-command-chips {
  border-color: var(--abgi-border) !important; background: var(--abgi-accent-soft) !important;
}
html[data-theme="dark"] .json-strategy-wizard-steps .ant-steps-item-process .ant-steps-item-icon {
  border-color: var(--abgi-accent) !important; background: var(--abgi-accent-soft) !important;
}
html[data-theme="dark"] .json-strategy-ai-compose .ant-input {
  border-color: var(--abgi-field-border) !important; background: var(--abgi-field) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .json-strategy-wizard-steps .ant-steps-item-finish .ant-steps-item-icon {
  border-color: var(--abgi-border) !important;
}
html[data-theme="dark"] .json-strategy-wizard-steps .ant-steps-item-finish .ant-steps-item-tail::after,
html[data-theme="dark"] .json-strategy-wizard-steps .ant-steps-item-process .ant-steps-item-tail::after,
html[data-theme="dark"] .json-strategy-token-divider {
  background: var(--abgi-accent-soft) !important;
}
html[data-theme="dark"] .json-strategy-source-card,
html[data-theme="dark"] .json-strategy-preset,
html[data-theme="dark"] .json-strategy-library-action,
html[data-theme="dark"] .json-strategy-token {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .json-strategy-source-card:hover {
  border-color: var(--abgi-accent) !important; box-shadow: none !important;
}
html[data-theme="dark"] .json-strategy-source-card--active {
  border-color: var(--abgi-accent) !important; box-shadow: none !important; background: var(--abgi-accent-soft) !important; color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .json-strategy-wizard-context,
html[data-theme="dark"] .json-strategy-wizard-draft-state,
html[data-theme="dark"] .json-strategy-wizard-current-source,
html[data-theme="dark"] .json-strategy-guided-start,
html[data-theme="dark"] .json-strategy-ai-research-strip,
html[data-theme="dark"] .json-strategy-simple-result,
html[data-theme="dark"] .json-strategy-simple-save,
html[data-theme="dark"] .json-strategy-simple-step,
html[data-theme="dark"] .json-strategy-panel-source,
html[data-theme="dark"] .json-strategy-panel-summary,
html[data-theme="dark"] .json-strategy-ai-assessment-card,
html[data-theme="dark"] .json-strategy-ai-cycle-card,
html[data-theme="dark"] .json-strategy-ai-rotation-card,
html[data-theme="dark"] .json-strategy-ai-rotation-item,
html[data-theme="dark"] .json-strategy-ai-damage-item,
html[data-theme="dark"] .json-strategy-ai-equipment-item,
html[data-theme="dark"] .json-strategy-ai-team-analysis,
html[data-theme="dark"] .json-strategy-ai-explanations,
html[data-theme="dark"] .json-strategy-switch-field,
html[data-theme="dark"] .json-strategy-token-row,
html[data-theme="dark"] .json-strategy-command-edit,
html[data-theme="dark"] .json-strategy-ai-diff {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .json-strategy-flow-step,
html[data-theme="dark"] .json-strategy-ai-rotation-order,
html[data-theme="dark"] .json-strategy-ai-damage-values span,
html[data-theme="dark"] .json-strategy-action-priority,
html[data-theme="dark"] .json-strategy-ai-diff li em {
  background: var(--abgi-surface-2) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .json-strategy-guided-chip {
  border-color: var(--abgi-border) !important; color: var(--abgi-text) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .json-strategy-guided-chip:hover,
html[data-theme="dark"] .json-strategy-tabs .ant-tabs-nav {
  background: var(--abgi-surface-hover) !important;
}
html[data-theme="dark"] .json-strategy-ai-compose .ant-btn-primary:hover {
  background: var(--abgi-accent) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .json-strategy-simple-order,
html[data-theme="dark"] .json-strategy-overview-highlights span {
  color: var(--abgi-text) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .json-strategy-simple-assessment {
  border-left-color: var(--abgi-separator) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .json-strategy-meta,
html[data-theme="dark"] .json-strategy-universal-preset,
html[data-theme="dark"] .json-strategy-ai-agent {
  border-bottom-color: var(--abgi-separator) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .json-strategy-file-recommendation button {
  color: var(--abgi-text) !important; background: transparent !important;
}
html[data-theme="dark"] .json-strategy-save-target code {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .json-strategy-universal-preset .ant-btn {
  color: var(--abgi-text) !important; border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important; box-shadow: none !important;
}
html[data-theme="dark"] .json-strategy-universal-preset .ant-btn:hover {
  color: var(--abgi-text) !important; border-color: var(--abgi-accent) !important; background: var(--abgi-surface-hover) !important;
}
html[data-theme="dark"] .json-strategy-ai-source > .json-strategy-ai-source-error,
html[data-theme="dark"] .json-strategy-inline-error {
  color: var(--abgi-danger) !important;
}
html[data-theme="dark"] .json-strategy-ai-compose .ant-btn-primary {
  background: var(--abgi-accent) !important; box-shadow: none !important; border-color: var(--abgi-accent) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .json-strategy-ai-rotation-support {
  color: var(--abgi-text) !important; border-left-color: var(--abgi-separator) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .json-strategy-ai-assessment-list,
html[data-theme="dark"] .json-strategy-compatibility-warnings,
html[data-theme="dark"] .json-strategy-inline-warning {
  color: var(--abgi-warning) !important;
}
html[data-theme="dark"] .json-strategy-ai-assessment-ok,
html[data-theme="dark"] .json-strategy-validation-head,
html[data-theme="dark"] .json-strategy-validation:has(ul) .json-strategy-validation-head {
  color: var(--abgi-success) !important;
}
html[data-theme="dark"] .json-strategy-ai-assessment-lines p {
  border-left-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .json-strategy-ai-preview pre,
html[data-theme="dark"] .json-strategy-command-chip,
html[data-theme="dark"] .json-strategy-preview pre {
  background: var(--abgi-surface-2) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .json-strategy-ai-explanation,
html[data-theme="dark"] .json-strategy-outline-tools,
html[data-theme="dark"] .json-strategy-condition-builder,
html[data-theme="dark"] .json-strategy-command-builder,
html[data-theme="dark"] .json-strategy-more-priority {
  border-top-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .json-strategy-outline {
  background: var(--abgi-surface-2) !important; border-right-color: var(--abgi-separator) !important; border-bottom-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .json-strategy-preview {
  background: var(--abgi-surface-2) !important; border-left-color: var(--abgi-separator) !important; border-top-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .json-strategy-section-head,
html[data-theme="dark"] .json-strategy-template-row,
html[data-theme="dark"] .json-strategy-view-row {
  border-bottom-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .json-strategy-template-row small {
  color: var(--abgi-text-secondary) !important;
}
html[data-theme="dark"] .json-strategy-action-item {
  border-color: var(--abgi-border) !important; background: transparent !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .json-strategy-action-item:hover,
html[data-theme="dark"] .json-strategy-preset:hover,
html[data-theme="dark"] .json-strategy-library-action:hover,
html[data-theme="dark"] .json-strategy-token:hover,
html[data-theme="dark"] .json-strategy-token--clear:hover {
  border-color: var(--abgi-accent) !important; background: var(--abgi-surface-hover) !important;
}
html[data-theme="dark"] .json-strategy-action-item--active {
  border-color: var(--abgi-accent) !important; background: var(--abgi-accent-soft) !important; box-shadow: none !important; color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .json-strategy-action-item--invalid:not(.json-strategy-action-item--active) {
  border-color: var(--abgi-danger) !important;
}
html[data-theme="dark"] .json-strategy-editor {
  background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .json-strategy-library-tabs .ant-tabs-nav {
  background: transparent !important;
}
html[data-theme="dark"] .json-strategy-validation {
  border-top-color: var(--abgi-separator) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .json-strategy-token--clear {
  border-color: var(--abgi-border) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .json-strategy-command-chip--invalid {
  border-color: var(--abgi-danger) !important; background: var(--abgi-surface-2) !important; color: var(--abgi-danger) !important;
}
html[data-theme="dark"] .json-strategy-help th {
  border-color: var(--abgi-border) !important; color: var(--abgi-text-secondary) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .json-strategy-help td {
  border-color: var(--abgi-border) !important; color: var(--abgi-text-secondary) !important;
}
/* 传送到页面根节点的预览、帮助与模板菜单沿用同一深色面板颜色。 */
html[data-theme="dark"] .json-strategy-ai-preview-modal .ant-modal-content,
html[data-theme="dark"] .json-strategy-ai-preview-modal .ant-modal-header,
html[data-theme="dark"] .json-strategy-help-drawer .ant-drawer-content,
html[data-theme="dark"] .json-strategy-help-drawer .ant-drawer-header,
html[data-theme="dark"] .ant-dropdown-menu:has(.json-strategy-template-menu-item) {
  background: var(--abgi-surface-solid) !important;
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .json-strategy-ai-preview-modal .ant-modal-title,
html[data-theme="dark"] .json-strategy-ai-preview-modal .ant-modal-close,
html[data-theme="dark"] .json-strategy-help-drawer .ant-drawer-title,
html[data-theme="dark"] .json-strategy-help-drawer .ant-drawer-close,
html[data-theme="dark"] .json-strategy-help h4 {
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .ant-dropdown-menu:has(.json-strategy-template-menu-item) .ant-dropdown-menu-item:hover,
html[data-theme="dark"] .ant-dropdown-menu:has(.json-strategy-template-menu-item) .ant-dropdown-menu-item-active {
  background: var(--abgi-surface-hover) !important;
}
/* 策略表单输入和代码预览使用深色字段底，保留面板层次。 */
html[data-theme="dark"] .json-strategy-workbench :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-select-selector), html[data-theme="dark"] .json-strategy-ai-preview pre, html[data-theme="dark"] .json-strategy-preview pre {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text) !important;
}
/* 策略链接与当前步骤使用蓝色文字强调。 */
html[data-theme="dark"] .json-strategy-help a, html[data-theme="dark"] .json-strategy-file-recommendation button, html[data-theme="dark"] .json-strategy-wizard-steps .ant-steps-item-process .ant-steps-item-title {
  color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .json-strategy-embedded-tools { background: var(--abgi-surface-2) !important; border-color: var(--abgi-border) !important; }
html[data-theme="dark"] .json-strategy-embedded-tool-copy strong, html[data-theme="dark"] .json-strategy-embedded-ai-head strong, html[data-theme="dark"] .json-strategy-embedded-timeline article strong { color: var(--abgi-text) !important; }
html[data-theme="dark"] .json-strategy-embedded-tool-copy span, html[data-theme="dark"] .json-strategy-embedded-ai-head small, html[data-theme="dark"] .json-strategy-embedded-timeline article p, html[data-theme="dark"] .json-strategy-embedded-timeline article small { color: var(--abgi-text-secondary) !important; }
html[data-theme="dark"] .json-strategy-embedded-timeline article { background: var(--abgi-surface-2) !important; border-color: var(--abgi-border) !important; }
html[data-theme="dark"] .json-strategy-embedded-timeline article > span { background: var(--abgi-accent-soft) !important; color: var(--abgi-accent-text) !important; }
html[data-theme="dark"] .json-strategy-action-card .json-strategy-action-copy em,
html[data-theme="dark"] .json-strategy-action-card-commands,
html[data-theme="dark"] .json-strategy-action-card-summary,
html[data-theme="dark"] .json-strategy-action-reference small { color: var(--abgi-text-secondary) !important; }
html[data-theme="dark"] .json-strategy-action-card-tuning .ant-btn,
html[data-theme="dark"] .json-strategy-duration-tuner .ant-btn { color: var(--abgi-accent-text) !important; background: var(--abgi-surface-2) !important; border-color: var(--abgi-field-border) !important; }
html[data-theme="dark"] .json-strategy-action-card-tuning .ant-btn:hover,
html[data-theme="dark"] .json-strategy-duration-tuner .ant-btn:hover { color: var(--abgi-text) !important; background: var(--abgi-surface-hover) !important; border-color: var(--abgi-accent) !important; }
html[data-theme="dark"] .json-strategy-character-groups .ant-collapse { background: transparent !important; }
html[data-theme="dark"] .json-strategy-character-groups .ant-collapse-header,
html[data-theme="dark"] .json-strategy-character-groups .ant-collapse-expand-icon,
html[data-theme="dark"] .json-strategy-action-reference > span { color: var(--abgi-text) !important; }
html[data-theme="dark"] .json-strategy-action-reference,
html[data-theme="dark"] .json-strategy-duration-tuner,
html[data-theme="dark"] .json-strategy-command-edit { background: var(--abgi-surface-2) !important; border-color: var(--abgi-border) !important; color: var(--abgi-text) !important; }
html[data-theme="dark"] .json-strategy-embedded-drawer :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-select-selector, textarea) { background: var(--abgi-field) !important; border-color: var(--abgi-field-border) !important; color: var(--abgi-text) !important; }
/* JSON 辅助抽屉使用 root-class-name，确保 teleport 到 body 后仍能命中。 */
html[data-theme="dark"] .json-strategy-embedded-drawer .ant-drawer-content,
html[data-theme="dark"] .json-strategy-embedded-drawer .ant-drawer-header,
html[data-theme="dark"] .json-strategy-embedded-drawer .ant-drawer-body { background: var(--abgi-surface-solid) !important; color: var(--abgi-text) !important; border-color: var(--abgi-border) !important; }
html[data-theme="dark"] .json-strategy-embedded-drawer .ant-drawer-title,
html[data-theme="dark"] .json-strategy-embedded-drawer .ant-drawer-close { color: var(--abgi-text) !important; }
/* 防止窄栏里视图切换和插入模板按钮横向挤压截断。 */
.json-strategy-workbench .json-strategy-view-row { flex-wrap: wrap; }
/* 电脑端暗色提亮：拉开左栏、卡片、输入框与次要文字层级，防止黑底压抑与占位符隐身。 */
html[data-theme="dark"] .json-strategy-workbench--embedded .json-strategy-outline {
  background: #252b38 !important;
  border-right-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .json-strategy-workbench--embedded .json-strategy-editor {
  background: #1f2430 !important;
}
html[data-theme="dark"] .json-strategy-workbench--embedded .json-strategy-embedded-tools,
html[data-theme="dark"] .json-strategy-workbench--embedded .json-strategy-universal-preset,
html[data-theme="dark"] .json-strategy-workbench--embedded .json-strategy-meta {
  background: #2d3444 !important;
  border-color: var(--abgi-border) !important;
}
html[data-theme="dark"] .json-strategy-workbench--embedded .json-strategy-action-item {
  background: #2d3444 !important;
  border-color: var(--abgi-border) !important;
}
html[data-theme="dark"] .json-strategy-workbench--embedded .json-strategy-action-item--active {
  background: rgba(37, 99, 235, 0.28) !important;
  border-color: rgba(96, 165, 250, 0.8) !important;
  color: #eff6ff !important;
}
html[data-theme="dark"] .json-strategy-workbench :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-select-selector) {
  background: #353d50 !important;
  border-color: var(--abgi-field-border) !important;
  color: #edf1f7 !important;
}
html[data-theme="dark"] .json-strategy-workbench :is(.ant-input::placeholder, .ant-select-selection-placeholder, textarea::placeholder) {
  color: rgba(226, 232, 240, 0.65) !important;
}
html[data-theme="dark"] .json-strategy-workbench :is(.ant-select-arrow, .ant-input-clear-icon, .ant-input-prefix, .ant-input-suffix) {
  color: rgba(226, 232, 240, 0.72) !important;
}
html[data-theme="dark"] .json-strategy-workbench :is(.json-strategy-section-head > span, .json-strategy-field > span, .json-strategy-switch-field > span, .json-strategy-action-copy em, .json-strategy-action-copy small, .json-strategy-action-reference small, .json-strategy-embedded-tool-copy span) {
  color: #c5cad8 !important;
}
html[data-theme="dark"] .json-strategy-workbench :is(.json-strategy-preset, .json-strategy-library-action, .json-strategy-token, .json-strategy-command-chip, .json-strategy-view-row .ant-btn, .json-strategy-embedded-tool-actions .ant-btn) {
  background: #353d50 !important;
  border-color: var(--abgi-border) !important;
  color: #eef1f8 !important;
}
html[data-theme="dark"] .json-strategy-workbench .ant-segmented {
  background: #2d3444 !important;
  color: #c5cad8 !important;
}
html[data-theme="dark"] .json-strategy-workbench .ant-segmented-item-selected {
  background: #7aa2f7 !important;
  color: #ffffff !important;
}
</style>

<style scoped>
/* JSON 编辑器统一采用 AI 推荐页的深藏青玻璃态，覆盖独立页和嵌入工作台。 */
.json-strategy-workbench {
  /* 默认粉色主题变量与 MysTool 外层保持统一的浅粉白卡片和高对比文字。 */
  --json-glass-bg: rgba(255, 255, 255, 0.88);
  --json-glass-bg-deep: rgba(255, 248, 252, 0.90);
  --json-glass-card: rgba(255, 255, 255, 0.94);
  --json-glass-card-strong: #fff1f8;
  --json-glass-border: rgba(244, 180, 214, 0.72);
  --json-glass-border-strong: rgba(217, 70, 143, 0.34);
  --json-glass-text: #3f274c;
  --json-glass-text-secondary: #6f5d7a;
  --json-glass-text-muted: #9683a2;
  --json-glass-blue: #d9468f;
  --json-glass-blue-light: #b24c89;
  overflow: hidden;
  border: 1px solid var(--json-glass-border);
  border-radius: 16px;
  background: var(--json-glass-bg);
  color: var(--json-glass-text);
  box-shadow: 0 12px 30px rgba(112, 76, 121, .09);
}

.json-strategy-workbench--embedded {
  overflow: visible;
  border: 0;
  border-radius: 0;
  background: transparent;
  box-shadow: none;
  backdrop-filter: none;
}

.json-strategy-header {
  border-bottom: 1px solid var(--json-glass-border);
  background: var(--json-glass-bg);
}

.json-strategy-heading h2,
.json-strategy-meta-summary strong,
.json-strategy-embedded-ai-head strong,
.json-strategy-wizard-head h3 {
  color: var(--json-glass-text) !important;
}

.json-strategy-kicker,
.json-strategy-guided-kicker,
.json-strategy-section-head span,
.json-strategy-editor-title span,
.json-strategy-universal-copy span {
  color: var(--json-glass-blue-light) !important;
}

.json-strategy-meta-summary,
.json-strategy-meta,
.json-strategy-universal-preset,
.json-strategy-ai-agent {
  border-color: var(--json-glass-border) !important;
  background: var(--json-glass-card) !important;
}

.json-strategy-meta-summary {
  margin: 10px 12px 0;
  border: 1px solid var(--json-glass-border);
  border-radius: 12px;
  background: var(--json-glass-card) !important;
}

.json-strategy-meta-summary span,
.json-strategy-embedded-ai-head small,
.json-strategy-section-head small,
.json-strategy-editor-title small,
.json-strategy-universal-copy small,
.json-strategy-field > span,
.json-strategy-switch-field > span,
.json-strategy-file-recommendation,
.json-strategy-save-target > span {
  color: var(--json-glass-text-secondary) !important;
}

.json-strategy-layout {
  background: var(--json-glass-bg-deep);
}

.json-strategy-outline,
.json-strategy-preview {
  background: var(--json-glass-card) !important;
  border-color: var(--json-glass-border) !important;
}

.json-strategy-editor {
  background: var(--json-glass-bg-deep) !important;
}

.json-strategy-section-head,
.json-strategy-template-row,
.json-strategy-view-row,
.json-strategy-outline-tools {
  border-color: var(--json-glass-border) !important;
}

.json-strategy-tabs :deep(.ant-tabs-nav),
.json-strategy-library-tabs :deep(.ant-tabs-nav) {
  border-bottom: 1px solid var(--json-glass-border);
  background: var(--json-glass-bg) !important;
}

.json-strategy-tabs :deep(.ant-tabs-tab),
.json-strategy-library-tabs :deep(.ant-tabs-tab) {
  color: var(--json-glass-text-secondary) !important;
}

.json-strategy-tabs :deep(.ant-tabs-tab-active .ant-tabs-tab-btn),
.json-strategy-library-tabs :deep(.ant-tabs-tab-active .ant-tabs-tab-btn) {
  color: var(--json-glass-blue-light) !important;
}

.json-strategy-tabs :deep(.ant-tabs-ink-bar),
.json-strategy-library-tabs :deep(.ant-tabs-ink-bar) {
  background: var(--json-glass-blue) !important;
}

.json-strategy-tabs :deep(.ant-tabs-content-holder),
.json-strategy-library-tabs :deep(.ant-tabs-content-holder) {
  background: transparent !important;
}

.json-strategy-action-item {
  border-color: transparent !important;
  background: var(--json-glass-bg-deep) !important;
  color: var(--json-glass-text-secondary) !important;
}

.json-strategy-action-item:hover {
  border-color: color-mix(in srgb, var(--json-glass-blue-light) 48%, transparent) !important;
  background: var(--json-glass-card-strong) !important;
}

.json-strategy-action-item--active {
  border-color: color-mix(in srgb, var(--json-glass-blue-light) 78%, transparent) !important;
  background: color-mix(in srgb, var(--json-glass-blue) 14%, var(--json-glass-card)) !important;
  box-shadow: inset 3px 0 0 var(--json-glass-blue) !important;
}

.json-strategy-action-priority {
  background: color-mix(in srgb, var(--json-glass-blue) 16%, transparent) !important;
  color: var(--json-glass-blue-light) !important;
}

.json-strategy-action-copy strong,
.json-strategy-action-method,
.json-strategy-action-copy small,
.json-strategy-action-card-summary,
.json-strategy-action-card-commands {
  color: var(--json-glass-text) !important;
}

.json-strategy-action-copy small,
.json-strategy-action-card-summary,
.json-strategy-action-card-commands {
  color: var(--json-glass-text-secondary) !important;
}

.json-strategy-condition-builder,
.json-strategy-command-builder,
.json-strategy-more-priority {
  border-top-color: var(--json-glass-border) !important;
}

.json-strategy-switch-field,
.json-strategy-action-reference,
.json-strategy-duration-tuner,
.json-strategy-command-edit,
.json-strategy-token-row,
.json-strategy-command-chips,
.json-strategy-validation {
  border-color: var(--json-glass-border) !important;
  background: var(--json-glass-card) !important;
}

.json-strategy-universal-preset {
  margin: 10px 12px;
  border: 1px solid var(--json-glass-border) !important;
  border-radius: 12px;
  background: var(--json-glass-card) !important;
}

.json-strategy-universal-preset :deep(.ant-btn),
.json-strategy-view-row :deep(.ant-btn),
.json-strategy-outline-tools :deep(.ant-btn),
.json-strategy-command-head-actions :deep(.ant-btn),
.json-strategy-duration-tuner :deep(.ant-btn) {
  border-color: var(--json-glass-border-strong) !important;
  background: var(--json-glass-card) !important;
  color: var(--json-glass-text-secondary) !important;
}

.json-strategy-universal-preset :deep(.ant-btn:hover),
.json-strategy-view-row :deep(.ant-btn:hover),
.json-strategy-outline-tools :deep(.ant-btn:hover),
.json-strategy-command-head-actions :deep(.ant-btn:hover),
.json-strategy-duration-tuner :deep(.ant-btn:hover) {
  border-color: color-mix(in srgb, var(--json-glass-blue-light) 72%, transparent) !important;
  background: color-mix(in srgb, var(--json-glass-blue) 12%, var(--json-glass-card)) !important;
  color: var(--json-glass-text) !important;
}

.json-strategy-workbench :deep(.ant-input),
.json-strategy-workbench :deep(.ant-input-affix-wrapper),
.json-strategy-workbench :deep(.ant-input-number),
.json-strategy-workbench :deep(.ant-select-selector),
.json-strategy-workbench :deep(textarea) {
  border-color: var(--json-glass-border-strong) !important;
  background: var(--json-glass-card) !important;
  color: var(--json-glass-text) !important;
  box-shadow: none !important;
}

.json-strategy-workbench :deep(.ant-input-number-input),
.json-strategy-workbench :deep(.ant-select-selection-item),
.json-strategy-workbench :deep(.ant-select-selection-search-input),
.json-strategy-workbench :deep(.ant-input),
.json-strategy-workbench :deep(textarea) {
  color: var(--json-glass-text) !important;
}

.json-strategy-workbench :deep(.ant-input::placeholder),
.json-strategy-workbench :deep(textarea::placeholder),
.json-strategy-workbench :deep(.ant-select-selection-placeholder),
.json-strategy-workbench :deep(.ant-input-number-input::placeholder) {
  color: var(--json-glass-text-muted) !important;
}

.json-strategy-workbench :deep(.ant-select-arrow),
.json-strategy-workbench :deep(.ant-input-clear-icon),
.json-strategy-workbench :deep(.ant-input-prefix),
.json-strategy-workbench :deep(.ant-input-suffix) {
  color: var(--json-glass-text-secondary) !important;
}

.json-strategy-workbench :deep(.ant-input:focus),
.json-strategy-workbench :deep(.ant-input-focused),
.json-strategy-workbench :deep(.ant-input-affix-wrapper-focused),
.json-strategy-workbench :deep(.ant-select-focused .ant-select-selector),
.json-strategy-workbench :deep(.ant-input-number-focused) {
  border-color: color-mix(in srgb, var(--json-glass-blue) 80%, transparent) !important;
  box-shadow: 0 0 0 2px color-mix(in srgb, var(--json-glass-blue) 13%, transparent) !important;
}

.json-strategy-workbench :deep(.ant-btn) {
  border-color: var(--json-glass-border-strong) !important;
  background: var(--json-glass-card) !important;
  color: var(--json-glass-text-secondary) !important;
}

.json-strategy-workbench :deep(.ant-btn:hover:not(:disabled)) {
  border-color: color-mix(in srgb, var(--json-glass-blue-light) 68%, transparent) !important;
  background: color-mix(in srgb, var(--json-glass-blue) 12%, var(--json-glass-card)) !important;
  color: var(--json-glass-text) !important;
}

.json-strategy-workbench :deep(.ant-btn-primary) {
  border-color: var(--json-glass-blue) !important;
  background: linear-gradient(135deg, var(--json-glass-blue-light), var(--json-glass-blue)) !important;
  color: #ffffff !important;
}

.json-strategy-workbench :deep(.ant-btn-dangerous) {
  border-color: rgba(248, 113, 113, .38) !important;
  background: rgba(127, 29, 29, .24) !important;
  color: #fca5a5 !important;
}

.json-strategy-workbench :deep(.ant-switch) {
  background: color-mix(in srgb, var(--json-glass-text-muted) 45%, transparent) !important;
}

.json-strategy-workbench :deep(.ant-switch-checked) {
  background: var(--json-glass-blue) !important;
}

.json-strategy-workbench :deep(.ant-segmented) {
  background: var(--json-glass-card) !important;
  color: var(--json-glass-text-secondary) !important;
}

.json-strategy-workbench :deep(.ant-segmented-item-selected) {
  background: var(--json-glass-blue) !important;
  color: #ffffff !important;
  box-shadow: none !important;
}

.json-strategy-workbench :deep(.ant-tag) {
  border-color: var(--json-glass-border) !important;
  background: color-mix(in srgb, var(--json-glass-blue) 12%, var(--json-glass-card)) !important;
  color: var(--json-glass-blue-light) !important;
}

.json-strategy-workbench :deep(.ant-empty-description),
.json-strategy-workbench :deep(.ant-empty-normal .ant-empty-description) {
  color: var(--json-glass-text-muted) !important;
}

.json-strategy-workbench :deep(.ant-alert) {
  border-color: var(--json-glass-border) !important;
  background: var(--json-glass-card) !important;
}

.json-strategy-workbench :deep(.ant-alert-message),
.json-strategy-workbench :deep(.ant-alert-description) {
  color: var(--json-glass-text-secondary) !important;
}

@media (max-width: 720px) {
  .json-strategy-workbench {
    border-radius: 11px;
  }

  .json-strategy-meta-summary,
  .json-strategy-universal-preset {
    margin-right: 8px;
    margin-left: 8px;
  }
}
</style>

<style>
/* 深色主题规则放在非 scoped 样式中，确保 html[data-theme] 选择器完整进入编译产物。 */
html[data-theme="dark"] .json-strategy-workbench {
  --json-glass-bg: rgba(15, 23, 36, .88);
  --json-glass-bg-deep: rgba(9, 15, 27, .96);
  --json-glass-card: rgba(15, 23, 42, .72);
  --json-glass-card-strong: rgba(18, 28, 45, .86);
  --json-glass-border: rgba(148, 163, 184, .18);
  --json-glass-border-strong: rgba(148, 163, 184, .25);
  --json-glass-text: #f1f5f9;
  --json-glass-text-secondary: #94a3b8;
  --json-glass-text-muted: #64748b;
  --json-glass-blue: #3b82f6;
  --json-glass-blue-light: #60a5fa;
  background: linear-gradient(145deg, rgba(15, 23, 36, .96), rgba(9, 15, 27, .92));
  box-shadow: 0 20px 60px rgba(2, 8, 23, .28);
  backdrop-filter: blur(18px) saturate(125%);
}

/* 深色下需要更深的容器和输入底色，避免浅色主题默认值参与混色。 */
html[data-theme="dark"] .json-strategy-workbench .json-strategy-meta-summary,
html[data-theme="dark"] .json-strategy-workbench .json-strategy-universal-preset { background: linear-gradient(135deg, rgba(18, 28, 45, .9), rgba(15, 23, 42, .72)) !important; }
html[data-theme="dark"] .json-strategy-workbench .json-strategy-outline { background: rgba(15, 23, 42, .72) !important; }
html[data-theme="dark"] .json-strategy-workbench .json-strategy-editor { background: rgba(9, 15, 27, .82) !important; }
html[data-theme="dark"] .json-strategy-workbench .json-strategy-tabs .ant-tabs-nav,
html[data-theme="dark"] .json-strategy-workbench .json-strategy-library-tabs .ant-tabs-nav { background: rgba(15, 23, 36, .88) !important; }
html[data-theme="dark"] .json-strategy-workbench .ant-input,
html[data-theme="dark"] .json-strategy-workbench .ant-input-affix-wrapper,
html[data-theme="dark"] .json-strategy-workbench .ant-input-number,
html[data-theme="dark"] .json-strategy-workbench .ant-select-selector,
html[data-theme="dark"] .json-strategy-workbench textarea,
html[data-theme="dark"] .json-strategy-workbench .ant-segmented { background: rgba(15, 23, 42, .72) !important; }
html[data-theme="dark"] .json-strategy-workbench .ant-btn-primary { background: linear-gradient(135deg, #2563eb, #3b82f6) !important; color: #eff6ff !important; }
html[data-theme="dark"] .json-strategy-workbench .ant-btn:hover:not(:disabled) { background: rgba(37, 99, 235, .2) !important; color: #dbeafe !important; }
</style>

<style>
.json-strategy-scenario-control { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; font-size: 12px; color: #5b4a69; }
html[data-theme="dark"] .json-strategy-scenario-control { color: #b8c0d4; }
</style>
