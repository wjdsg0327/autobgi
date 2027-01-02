<template>
  <div ref="configRoot" class="config-container">
    <div class="floating-elements">
      <div class="floating-heart" v-for="i in 6" :key="`heart-${i}`" :style="{ animationDelay: `${i * 0.5}s` }">💖</div>
      <div class="floating-star" v-for="i in 4" :key="`star-${i}`" :style="{ animationDelay: `${i * 0.7}s` }">✨</div>
    </div>

    <div class="content-wrapper">
      <h1 class="page-title">
        <span class="title-icon">🌸</span>
        配置设置
        <span class="title-icon">🌸</span>
      </h1>

      <a-alert
        message="敏感信息不会在页面中回显"
        description="只有需要修改时才填写；不修改请留空，保存时会自动保留原配置。"
        type="info"
        show-icon
        class="sensitive-alert"
      />

      <!-- 定位工具只导航，不改变配置和卡片的显示条件。 -->
      <div class="config-locator" @keydown.esc="fieldQuery = ''">
        <nav class="config-anchors" aria-label="配置分组">
          <button v-for="group in configGroups" :key="group.id" type="button" @click="locateConfigGroup(group.id)">
            {{ group.label }}
          </button>
        </nav>
        <div class="config-search">
          <a-input v-model:value="fieldQuery" size="small" allow-clear placeholder="定位字段或帮助文字"
            aria-label="定位字段或帮助文字" @pressEnter="selectFirstField">
            <template #prefix><SearchOutlined /></template>
          </a-input>
          <div v-if="fieldQuery.trim()" class="config-search-results" aria-label="字段搜索结果">
            <button v-for="field in matchingFields" :key="field.key" type="button" @click="locateField(field)">
              <span>{{ field.label }}</span><small>{{ field.group }}{{ field.target ? '' : ' · 请先检查功能开关或通知类型' }}</small>
            </button>
            <p v-if="!matchingFields.length" role="status">未找到匹配字段</p>
          </div>
        </div>
      </div>

      <!-- 读取失败时始终保留重试入口，不允许以空白表单保存。 -->
      <a-alert v-if="configLoadState === 'error'" class="config-load-error" type="error" show-icon
        message="配置读取失败" description="重新读取成功前无法保存，现有配置不会被此表单覆盖。">
        <template #action><a-button size="small" @click="loadConfig">重试读取</a-button></template>
      </a-alert>

      <a-form :model="formData" :disabled="configLoadState !== 'ready'" :inert="configLoadState !== 'ready' || undefined" layout="vertical" @finish="handleSubmit" class="config-form">

        <a-card id="config-basic" title="基础设置" class="config-card">
          <template #extra><span class="card-icon">⚙️</span></template>
          <a-row :gutter="24">
            <a-col :span="24">
              <a-form-item label="网页主题（全站总开关）" name="WebTheme" class="form-item-enhanced">
                <div style="display: flex; align-items: center; gap: 12px; flex-wrap: wrap;">
                  <a-radio-group v-model:value="formData.WebTheme" button-style="solid" @update:value="handleWebThemeChange">
                    <a-radio-button value="default">🌸 默认粉色主题</a-radio-button>
                    <a-radio-button value="dark">🌑 Apple 深色主题</a-radio-button>
                  </a-radio-group>
                  <span class="help-text" style="margin-top: 0;">切换立即生效并自动保存至服务端</span>
                </div>
              </a-form-item>
            </a-col>
            <a-col :xs="24" :md="12">
               <a-form-item label="BetterGI 本地路径" name="BetterGIAddress" class="form-item-enhanced">
                  <a-input v-model:value="formData.BetterGIAddress" placeholder="例如 D:\subject\lua\BetterGI" class="enhanced-input">
                    <template #prefix><span class="input-icon">📂</span></template>
                  </a-input>
                  <div class="help-text">💡 填写路径，不能包含逗号，请使用单斜杠</div>
               </a-form-item>
            </a-col>
            <a-col :xs="24" :md="12">
              <a-form-item label="端口号" name="post" class="form-item-enhanced">
                <a-input v-model:value="formData.post" placeholder="默认 8082" class="enhanced-input">
                  <template #prefix><span class="input-icon">🔌</span></template>
                </a-input>
              </a-form-item>
            </a-col>
            <a-col :span="24">
              <a-form-item label="BGI 关闭提示内容" name="content" class="form-item-enhanced">
                <a-textarea v-model:value="formData.content" :rows="3" placeholder="BGI关闭后发送到企业微信的内容" class="enhanced-textarea" />
                <div class="help-text">💡 可填写网页链接，例如背包地址</div>
              </a-form-item>
            </a-col>
          </a-row>
        </a-card>

        <a-row :gutter="24">
          <!-- <a-col :xs="24" :lg="12">
            <a-card title="背包统计" class="config-card">
              <template #extra>
                <div class="card-extra">
                  <span class="card-icon">🎒</span>
                  <a-tooltip title="配合仓库背包统计、摩拉OCR使用">
                    <QuestionCircleOutlined class="help-icon-btn" />
                  </a-tooltip>
                </div>
              </template>
              <div class="dynamic-list">
                <div v-for="(item, index) in formData.bagKeywords" :key="`bag-${index}`" class="list-item-wrapper">
                  <a-input v-model:value="formData.bagKeywords[index]" placeholder="输入材料名称" class="enhanced-input">
                    <template #prefix>💎</template>
                  </a-input>
                  <a-button type="primary" danger shape="circle" @click="removeBagKeyword(index)" v-if="formData.bagKeywords.length > 1" class="icon-btn">
                    <DeleteOutlined />
                  </a-button>
                </div>
                <a-button type="dashed" block @click="addBagKeyword" class="add-btn">
                  <PlusOutlined /> 添加材料
                </a-button>
              </div>
            </a-card>
          </a-col> -->

<!--          <a-col :xs="24" :lg="24">-->
<!--            <a-card title="关注关键字" class="config-card">-->
<!--              <template #extra>-->
<!--                <div class="card-extra">-->
<!--                  <span class="card-icon">📜</span>-->
<!--                  <a-tooltip title="触发关键词将通知企业微信">-->
<!--                    <QuestionCircleOutlined class="help-icon-btn" />-->
<!--                  </a-tooltip>-->
<!--                </div>-->
<!--              </template>-->
<!--            </a-card>-->
<!--          </a-col>-->
        </a-row>

        <a-card id="config-switches" title="功能开关" class="config-card">
          <template #extra><span class="card-icon">🎮</span></template>
          <div class="switch-grid">
            <div class="switch-item">
               <a-checkbox v-model:checked="formData.OneLong.AutoUpdateJs" class="enhanced-checkbox">🔄 自动更新 JS</a-checkbox>
            </div>
            <div class="switch-item">
               <a-checkbox v-model:checked="formData.Control.OBSReplayBuffer" class="enhanced-checkbox">📼 OBS 重放缓冲</a-checkbox>
            </div>
            <div class="switch-item">
               <a-checkbox v-model:checked="formData.Control.SendWeChatImage" class="enhanced-checkbox">📸 每小时发截图</a-checkbox>
            </div>
            <div class="switch-item">
               <a-checkbox v-model:checked="formData.Control.AutoStart" class="enhanced-checkbox">🚀 开机自启动</a-checkbox>
            </div>
            <div v-if="formData.Control.AutoStart" class="switch-item auto-start-wrapper">
              <div class="auto-start-editor">
                <a-form-item label="启动方式" class="form-item-enhanced auto-start-field">
                  <a-select
                    v-model:value="autoStartEditor.mode"
                    :options="autoStartModeOptions"
                    class="enhanced-select"
                    @change="handleAutoStartModeChange"
                  />
                </a-form-item>

                <a-form-item
                  v-if="autoStartEditor.mode === AUTO_START_MODE.ONE_LONG || autoStartEditor.mode === AUTO_START_MODE.CONTINUE_ONE_LONG"
                  label="一条龙名称"
                  class="form-item-enhanced auto-start-field"
                >
                  <a-select
                    v-model:value="autoStartEditor.oneLongName"
                    :options="configOptions"
                    :loading="configOptionsLoading"
                    class="enhanced-select"
                    placeholder="请选择一条龙"
                    show-search
                    allow-clear
                    option-filter-prop="label"
                    @change="markAutoStartArgsDirty"
                  />
                  <div v-if="autoStartEditor.mode === AUTO_START_MODE.CONTINUE_ONE_LONG" class="help-text">
                    按最近运行记录启动未完成的配置组；没有记录时全部启动
                  </div>
                </a-form-item>

                <a-form-item
                  v-else-if="autoStartEditor.mode === AUTO_START_MODE.START_GROUPS"
                  label="配置组"
                  class="form-item-enhanced auto-start-field"
                >
                  <a-select
                    v-model:value="autoStartEditor.groupNames"
                    :options="groupOptions"
                    :loading="groupOptionsLoading"
                    class="enhanced-select"
                    placeholder="请选择一个或多个配置组"
                    mode="multiple"
                    show-search
                    allow-clear
                    option-filter-prop="label"
                    :max-tag-count="'responsive'"
                    @change="handleAutoStartGroupChange"
                  />
                </a-form-item>

                <a-form-item
                  v-else-if="autoStartEditor.mode === AUTO_START_MODE.START_RDP_USER"
                  label="RDP 档案"
                  class="form-item-enhanced auto-start-field"
                >
                  <a-select
                    v-model:value="autoStartEditor.rdpProfileID"
                    :options="rdpProfileOptions"
                    :loading="rdpProfileOptionsLoading"
                    class="enhanced-select"
                    placeholder="请选择要启动的 RDP 用户"
                    show-search
                    allow-clear
                    option-filter-prop="label"
                    @change="markAutoStartArgsDirty"
                  />
                </a-form-item>

                <!-- 凯瑟琳工坊开机启动：选择单个脚本或持久化队列。 -->
                <template v-else-if="autoStartEditor.mode === AUTO_START_MODE.SCRIPT_MANAGEMENT">
                  <a-form-item label="工坊类型" class="form-item-enhanced auto-start-field">
                    <a-select
                      v-model:value="autoStartEditor.scriptManagementType"
                      :options="scriptManagementTypeOptions"
                      class="enhanced-select"
                      @change="handleScriptManagementTypeChange"
                    />
                  </a-form-item>

                  <a-form-item label="工坊目标" class="form-item-enhanced auto-start-field">
                    <a-select
                      v-model:value="autoStartEditor.scriptManagementID"
                      :options="scriptManagementTargetOptions"
                      :loading="scriptManagementOptionsLoading"
                      class="enhanced-select"
                      placeholder="请选择要启动的脚本或队列"
                      show-search
                      allow-clear
                      option-filter-prop="label"
                      @change="markAutoStartArgsDirty"
                    />
                  </a-form-item>
                </template>

                <a-form-item v-else label="自定义参数" class="form-item-enhanced auto-start-field">
                  <a-input
                    v-model:value="autoStartEditor.customArgs"
                    placeholder="例如：updateJs / online；留空时仅启动 ABGI"
                    class="enhanced-input"
                    @input="markAutoStartArgsDirty"
                  >
                    <template #prefix>⌨️</template>
                  </a-input>
                </a-form-item>
              </div>
            </div>
            <div class="switch-item">
               <a-checkbox v-model:checked="formData.Control.AbgiScreen" class="enhanced-checkbox">🖥️ 实时屏幕 (高功耗)</a-checkbox>
               <div class="help-text">打开后可在首页进入屏幕共享，关闭时不会采集屏幕</div>
            </div>
            <div class="switch-item">
               <a-checkbox v-model:checked="formData.Control.IsCloseYuanShen" class="enhanced-checkbox">❌ BGI关闭时关闭原神</a-checkbox>
            </div>
            <!-- 关闭原神后，仅在一条龙进度和日志均未确认结束时执行所选行为。 -->
            <div v-if="formData.Control.IsCloseYuanShen" class="switch-item auto-start-wrapper">
              <div class="auto-start-editor">
                <a-form-item label="未完成任务处理" class="form-item-enhanced auto-start-field">
                  <a-select
                    v-model:value="formData.Control.BgiCloseAction"
                    :options="bgiCloseActionOptions"
                    class="enhanced-select"
                  />
<!--                  <div class="help-text">关闭原神后，仅当一条龙未完成且最新日志最后 20 行没有结束标记时触发。</div>-->
                  <div v-if="formData.Control.BgiCloseAction === 'continue'" class="help-text">使用 BetterGI 当前选中的一条龙配置，继续执行未完成的配置组。</div>
                </a-form-item>

                <!-- 工坊目标独立于开机启动配置，复用已加载的脚本和队列列表。 -->
                <template v-if="formData.Control.BgiCloseAction === 'script_management'">
                  <a-form-item label="工坊类型" class="form-item-enhanced auto-start-field">
                    <a-select
                      v-model:value="formData.Control.BgiCloseScriptManagementType"
                      :options="scriptManagementTypeOptions"
                      class="enhanced-select"
                      @change="handleBgiCloseScriptManagementTypeChange"
                    />
                  </a-form-item>
                  <a-form-item label="工坊目标" class="form-item-enhanced auto-start-field">
                    <a-select
                      v-model:value="formData.Control.BgiCloseScriptManagementID"
                      :options="bgiCloseScriptManagementTargetOptions"
                      :loading="scriptManagementOptionsLoading"
                      class="enhanced-select"
                      placeholder="请选择要启动的脚本或队列"
                      show-search
                      allow-clear
                      option-filter-prop="label"
                    />
                  </a-form-item>
                </template>
              </div>
            </div>
            <div class="switch-item">
               <a-checkbox v-model:checked="formData.Control.IsRedBlood" class="enhanced-checkbox">❌ 是否开启血条检测</a-checkbox>
            </div>
            <div class="switch-item" v-if="formData.Control.IsRedBlood" style="display:flex;align-items:center;gap:8px;">
              <span class="config-field-label" style="color:#555">触发吃药次数：</span>
              <a-input-number v-model:value="formData.Control.RedBloodCount" :min="0" :max="99" class="enhanced-input" style="width:120px" />
            </div>
            <div class="switch-item" v-if="formData.Control.IsRedBlood">
               <a-checkbox v-model:checked="formData.Control.IsReviveIcon" class="enhanced-checkbox">🍳 同时检测复活图标</a-checkbox>
               <div class="help-text">检测到右下角复活图标时自动按 Z</div>
            </div>

            <div class="switch-item">
               <a-checkbox v-model:checked="formData.Control.IsMcp" class="enhanced-checkbox">是否开启MCP</a-checkbox>
            </div>
            <div class="switch-item">
               <a-checkbox v-model:checked="formData.Maa.Enable" class="enhanced-checkbox">🤖 启用 Maa 功能</a-checkbox>
               <div class="help-text">关闭后首页隐藏 Maa 控制台</div>
            </div>
            <div class="switch-item">
               <a-checkbox v-model:checked="formData.Control.IsQScreenshot" class="enhanced-checkbox">🎯 Q技能检测</a-checkbox>
               <div class="help-text">💡 需要去群里下载 onnxruntime.dll 文件，放到根目录下的 bin 文件夹中</div>
            </div>

          </div>
        </a-card>

        <a-card id="config-remote" title="外部 1Remote 配置" class="config-card">
          <template #extra><span class="card-icon">💻</span></template>
          <a-form-item label="1Remote 安装路径" class="form-item-enhanced">
            <a-input
              v-model:value="formData.OneRemote.LogFilePath"
              placeholder="例如 D:\1R\1Remote.exe"
              class="enhanced-input"
            >
              <template #prefix>📂</template>
            </a-input>
            <div class="help-text">原来的“启动1Remote”始终使用此程序执行 --launcher，不受内置 RDP 开关和模式影响。</div>
          </a-form-item>
        </a-card>

        <a-card id="config-ai" title="AI 配置" class="config-card">
          <template #extra><span class="card-icon">🤖</span></template>
          <a-form-item class="checkbox-item">
            <a-checkbox v-model:checked="formData.AbgiAiConfig.IsAbgiAi" class="enhanced-checkbox">
              启用 AI 助手
            </a-checkbox>
          </a-form-item>

          <a-row :gutter="24" v-if="formData.AbgiAiConfig.IsAbgiAi" class="fade-in-section">
            <a-col :xs="24" :md="12">
              <a-form-item label="模型名称" class="form-item-enhanced">
                <a-input
                  v-model:value="formData.AbgiAiConfig.Model"
                  placeholder="例如 gpt-4o-mini / deepseek-chat"
                  class="enhanced-input"
                >
                  <template #prefix>🧠</template>
                </a-input>
              </a-form-item>
            </a-col>
            <a-col :xs="24" :md="12">
              <a-form-item label="Base URL" class="form-item-enhanced">
                <a-input
                  v-model:value="formData.AbgiAiConfig.BaseURL"
                  placeholder="例如 https://api.openai.com/v1"
                  class="enhanced-input"
                >
                  <template #prefix>🌐</template>
                </a-input>
              </a-form-item>
            </a-col>
            <a-col :span="24">
              <a-form-item label="API Key" class="form-item-enhanced">
                <a-input-password
                  v-model:value="formData.AbgiAiConfig.ApiKey"
                  placeholder="仅修改时填写，不修改请留空"
                  class="enhanced-input"
                >
                  <template #prefix>🔑</template>
                </a-input-password>
              </a-form-item>
              <div class="help-text">💡 AI 聊天页会直接读取这里保存到 main.json 的 AbgiAiConfig。</div>
            </a-col>
          </a-row>
        </a-card>

        <a-card id="config-tunnel" title="内网穿透配置" class="config-card">
          <template #extra><span class="card-icon">🌐</span></template>
          <a-row :gutter="24">
            <a-col :span="24">
              <a-form-item label="穿透密钥" class="form-item-enhanced">
                <a-input-password
                  v-model:value="formData.Tunnel.TunnelSecretKey"
                  placeholder="可选，填写后自动解析服务器地址、账号、密码和服务端端口"
                  class="enhanced-input"
                >
                  <template #prefix>🔑</template>
                </a-input-password>
              </a-form-item>
            </a-col>
            <a-col :xs="24" :md="6">
              <a-form-item label="服务器地址" class="form-item-enhanced">
                <a-input v-model:value="formData.Tunnel.ServerAddr" placeholder="留空使用默认服务器地址" class="enhanced-input">
                  <template #prefix>🔗</template>
                </a-input>
              </a-form-item>
            </a-col>
            <a-col :xs="24" :md="6">
              <a-form-item label="账号" class="form-item-enhanced">
                <a-input v-model:value="formData.Tunnel.Username" placeholder="请输入穿透账号" class="enhanced-input">
                  <template #prefix>👤</template>
                </a-input>
              </a-form-item>
            </a-col>
            <a-col :xs="24" :md="6">
              <a-form-item label="密码" class="form-item-enhanced">
                <a-input-password v-model:value="formData.Tunnel.Password" placeholder="仅修改时填写，不修改请留空" class="enhanced-input" />
              </a-form-item>
            </a-col>
            <a-col :xs="24" :md="6">
              <a-form-item label="远程端口" class="form-item-enhanced">
                <a-input v-model:value="formData.Tunnel.RemotePort" placeholder="填写服务端返回的 tunnel_port" class="enhanced-input">
                  <template #prefix>🚪</template>
                </a-input>
              </a-form-item>
            </a-col>
          </a-row>
        </a-card>

        <a-card id="config-obs" title="录屏设置 (OBS)" class="config-card">
          <template #extra>
            <div class="card-extra">
              <span class="card-icon">🔍</span>
              <a-tooltip title="需开启OBS Websocket">
                <QuestionCircleOutlined class="help-icon-btn" />
              </a-tooltip>
            </div>
          </template>
          <a-form-item class="checkbox-item">
            <a-checkbox v-model:checked="formData.ScreenRecord.IsRecord" class="enhanced-checkbox">启用录屏功能</a-checkbox>
          </a-form-item>
          <a-row :gutter="24" v-if="formData.ScreenRecord.IsRecord" class="fade-in-section">
            <a-col :xs="24" :md="12">
              <a-form-item label="OBS 地址" class="form-item-enhanced">
                <a-input v-model:value="formData.ScreenRecord.StartScreen" placeholder="例如 localhost:4455 或 ws://localhost:4455" class="enhanced-input" />
              </a-form-item>
            </a-col>
             <a-col :xs="24" :md="12">
              <a-form-item label="密码" class="form-item-enhanced">
                <a-input-password v-model:value="formData.ScreenRecord.EndScreen" placeholder="仅修改时填写，不修改请留空" class="enhanced-input" />
              </a-form-item>
            </a-col>
                 <a-col :xs="24" :md="12">
              <a-form-item label="ABGI 录制文件目录" class="form-item-enhanced">
                <a-input v-model:value="formData.ScreenRecord.ObsSavePath" placeholder="例如 D:\Videos\OBS" class="enhanced-input" />
              </a-form-item>
            </a-col>
            <a-col :span="24">
              <div class="obs-connection-tools">
                <a-button
                  html-type="button"
                  :loading="obsTestLoading"
                  :disabled="loading || !String(formData.ScreenRecord.StartScreen || '').trim()"
                  @click="handleObsTest"
                >
                  <ApiOutlined /> 测试 OBS 连接
                </a-button>
                <div v-if="obsTestResult" class="obs-test-result">
                  <a-tag color="success">OBS {{ obsTestResult.obsVersion }}</a-tag>
                  <span>WebSocket {{ obsTestResult.webSocketVersion }}</span>
                  <span>协议 {{ obsTestResult.protocolVersion }}</span>
                  <span v-if="obsTestResult.recordDirectory">录制目录：{{ obsTestResult.recordDirectory }}</span>
                </div>
              </div>
              <a-alert
                v-if="obsTestError"
                type="error"
                show-icon
                message="OBS 连接测试失败"
                :description="obsTestError"
                class="obs-directory-alert"
              />
              <a-alert
                v-if="obsDirectoryMismatch"
                type="warning"
                show-icon
                message="OBS 与 ABGI 的录制目录不同"
                description="只提示差异，不会自动修改 OBS 配置。"
                class="obs-directory-alert"
              />
            </a-col>
          </a-row>
        </a-card>

        <a-card id="config-notice" title="消息通知" class="config-card">
          <template #extra><span class="card-icon">📢</span></template>

          <a-form-item label="通知类型" class="form-item-enhanced">
            <a-select v-model:value="formData.Notice.Type" class="enhanced-select">
               <a-select-option value="Wechat">企业微信 (Wechat)</a-select-option>
               <a-select-option value="TG">Telegram</a-select-option>
               <a-select-option value="FeiShu">飞书 (FeiShu)</a-select-option>
               <a-select-option value="OneBot">OneBot</a-select-option>
               <a-select-option value="QQBot">官方 QQ 机器人 (QQBot)</a-select-option>
               <a-select-option value="DingTalk">钉钉 (DingTalk)</a-select-option>
            </a-select>
          </a-form-item>

          <div v-if="formData.Notice.Type === 'Wechat'" class="fade-in-section" data-config-section="企业微信">
            <a-form-item label="Webhook 地址" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.Wechat" placeholder="仅修改时填写，不修改请留空" class="enhanced-input"><template #prefix>💬</template></a-input-password>
            </a-form-item>
          </div>

          <div v-if="formData.Notice.Type === 'TG'" class="fade-in-section" data-config-section="Telegram">
            <a-form-item label="Bot Token" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.TGNotice.TGToken" placeholder="仅修改时填写，不修改请留空" class="enhanced-input"><template #prefix>🤖</template></a-input-password>
            </a-form-item>
            <a-form-item label="Chat ID" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.TGNotice.ChatID" class="enhanced-input"><template #prefix>🆔</template></a-input-password>
            </a-form-item>
             <a-form-item label="代理地址" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.TGNotice.Proxy" class="enhanced-input"><template #prefix>🌐</template></a-input-password>
            </a-form-item>
          </div>

          <div v-if="formData.Notice.Type === 'FeiShu'" class="fade-in-section" data-config-section="飞书">
             <a-form-item label="Webhook URL" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.FeiShu.FeiShuWebhookURL" placeholder="仅修改时填写，不修改请留空" class="enhanced-input"><template #prefix>🔗</template></a-input-password>
            </a-form-item>
            <a-form-item label="App ID" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.FeiShu.AppID" class="enhanced-input"><template #prefix>🆔</template></a-input-password>
            </a-form-item>
            <a-form-item label="App Secret" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.FeiShu.AppSecret" placeholder="仅修改时填写，不修改请留空" class="enhanced-input"><template #prefix>🔑</template></a-input-password>
            </a-form-item>
          </div>

          <div v-if="formData.Notice.Type === 'OneBot'" class="fade-in-section" data-config-section="OneBot">
             <a-form-item label="API Base" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.OneBot.APIBase" class="enhanced-input"><template #prefix>🌐</template></a-input-password>
            </a-form-item>
            <a-form-item label="Token" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.OneBot.Token" placeholder="仅修改时填写，不修改请留空" class="enhanced-input"><template #prefix>🎟️</template></a-input-password>
            </a-form-item>
             <a-form-item label="QQ号/机器人 UUID" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.OneBot.QQNum" placeholder="仅修改时填写，不修改请留空" class="enhanced-input"><template #prefix>🐧</template></a-input-password>
              <div class="help-text">支持纯数字 QQ号或腾讯官方机器人 UUID</div>
            </a-form-item>
            <a-form-item label="群号/群 UUID" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.OneBot.GroupNum" class="enhanced-input"><template #prefix>👥</template></a-input-password>
              <div class="help-text">支持纯数字 QQ群号或腾讯官方群 UUID</div>
            </a-form-item>
            <a-form-item label="签名密钥 (Secret)" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.OneBot.Secret" placeholder="仅修改时填写，不修改请留空" class="enhanced-input"><template #prefix>🔑</template></a-input-password>
              <div class="help-text">💡 NapCat 上报消息的签名密钥，可选</div>
            </a-form-item>
          </div>

           <!-- 官方 QQ 机器人使用官方 OpenID，不与 OneBot 的 QQ 号配置混用。 -->
          <div v-if="formData.Notice.Type === 'QQBot'" class="fade-in-section" data-config-section="官方 QQ 机器人">
            <a-form-item label="App ID" class="form-item-enhanced">
              <a-input v-model:value="formData.Notice.QQBot.AppID" class="enhanced-input"><template #prefix>🆔</template></a-input>
            </a-form-item>
            <a-form-item label="App Secret" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.QQBot.AppSecret" placeholder="仅修改时填写，不修改请留空" class="enhanced-input"><template #prefix>🔑</template></a-input-password>
            </a-form-item>
            <a-form-item label="私聊 User OpenID" class="form-item-enhanced">
              <a-input v-model:value="formData.Notice.QQBot.UserOpenID" class="enhanced-input"><template #prefix>👤</template></a-input>
              <div class="help-text">官方 QQ 机器人私聊接收者 OpenID，不是普通 QQ 号；首次可私聊发送 【获取OpenID】，按回复填写</div>
            </a-form-item>
            <a-form-item label="群聊 Group OpenID" class="form-item-enhanced">
              <a-input v-model:value="formData.Notice.QQBot.GroupOpenID" class="enhanced-input"><template #prefix>👥</template></a-input>
              <div class="help-text">配置后优先发送到群聊；留空时发送到私聊</div>
            </a-form-item>
            <a-form-item label="API Base（可选）" class="form-item-enhanced">
              <a-input v-model:value="formData.Notice.QQBot.APIBase" placeholder="默认 https://api.bot.qq.com" class="enhanced-input"><template #prefix>🌐</template></a-input>
            </a-form-item>
            <a-form-item label="Gateway URL（可选）" class="form-item-enhanced">
              <a-input v-model:value="formData.Notice.QQBot.GatewayURL" placeholder="留空则使用官方网关" class="enhanced-input"><template #prefix>🔗</template></a-input>
            </a-form-item>
            <!-- “我的”菜单由用户配置，保存后自动同步到官方 QQ 单聊菜单。 -->
            <a-form-item label="我的菜单（二级，QQ单聊）" class="form-item-enhanced">
              <div class="qqbot-custom-menu-editor">
                <div
                  v-for="(item, index) in formData.Notice.QQBot.CustomMenus"
                  :key="`qqbot-custom-menu-${index}`"
                  class="qqbot-custom-menu-row"
                >
                  <a-input
                    v-model:value="item.Name"
                    :maxlength="QQBOT_CUSTOM_MENU_MAX_NAME_LENGTH"
                    show-count
                    placeholder="菜单名称"
                    class="enhanced-input"
                  >
                    <template #prefix>🏷️</template>
                  </a-input>
                  <a-input
                    v-model:value="item.Command"
                    placeholder="点击后发送的命令，例如：情况"
                    class="enhanced-input"
                  >
                    <template #prefix>⌨️</template>
                  </a-input>
                  <a-button
                    type="primary"
                    danger
                    shape="circle"
                    class="icon-btn"
                    aria-label="删除自定义 QQ 菜单"
                    @click="removeQQBotCustomMenu(index)"
                  >
                    <DeleteOutlined />
                  </a-button>
                </div>
                <a-button
                  type="dashed"
                  block
                  class="add-btn"
                  :disabled="formData.Notice.QQBot.CustomMenus.length >= QQBOT_CUSTOM_MENU_MAX_COUNT"
                  @click="addQQBotCustomMenu"
                >
                  <PlusOutlined /> 添加菜单
                </a-button>
                <div class="help-text">
                  最多添加 {{ QQBOT_CUSTOM_MENU_MAX_COUNT }} 项；名称最多 {{ QQBOT_CUSTOM_MENU_MAX_NAME_LENGTH }} 个字符，命令会填入 QQ 输入框。
                  没有自定义项时仍显示“我的”菜单。保存后 ABGI 会自动同步 QQ 官方菜单；若 QQ 客户端仍显示旧文字，请重新进入会话并稍等片刻。
                </div>
              </div>
            </a-form-item>
          </div>

          <div v-if="formData.Notice.Type === 'DingTalk'" class="fade-in-section" data-config-section="钉钉">
            <a-form-item label="Webhook URL" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.DingTalk.WebhookURL" placeholder="仅修改时填写，不修改请留空" class="enhanced-input"><template #prefix>🔗</template></a-input-password>
            </a-form-item>
            <a-form-item label="加签密钥 (Secret)" class="form-item-enhanced">
              <a-input-password v-model:value="formData.Notice.DingTalk.Secret" placeholder="仅修改时填写，不修改请留空" class="enhanced-input"><template #prefix>🔑</template></a-input-password>
              <div class="help-text">💡 钉钉机器人安全设置中的加签密钥，可选</div>
            </a-form-item>
            <!-- 钉钉从实例的 HTTPS 地址取回本次监控生成的截图。 -->
            <a-form-item label="ABGI 截图服务地址" class="form-item-enhanced">
              <a-input v-model:value="formData.Notice.DingTalk.ScreenshotBaseURL" type="url" placeholder="https://abgi.example.com" class="enhanced-input" />
              <div class="help-text">填写钉钉可访问的本机 ABGI HTTPS 地址，用于接收原神异常、恢复时的窗口截图和未运行时的主屏截图。</div>
            </a-form-item>
          </div>


          <!-- 统一通知模板编辑器负责变量插入、Markdown 预览、背景图和文字颜色配置。 -->
          <NoticeTemplateEditor ref="noticeTemplateEditorRef" v-model="formData.Notice.Template" />
</a-card>

        <a-card v-if="formData.CommandBot.QQBot" id="config-yunzai" title="云崽连接" class="config-card">
          <template #extra><span class="card-icon">🔌</span></template>
          <div class="switch-grid">
            <div class="switch-item">
              <a-checkbox v-model:checked="formData.Yunzai.Enabled" class="enhanced-checkbox">启用云崽桥接</a-checkbox>
            </div>
          </div>
          <a-row :gutter="24">
            <a-col :xs="24" :md="12">
              <a-form-item label="转发前缀" class="form-item-enhanced">
                <a-input v-model:value="formData.Yunzai.PrefixesText" placeholder="#，多个前缀用逗号分隔" class="enhanced-input" />
              </a-form-item>
            </a-col>
            <a-col :xs="24" :md="12">
              <a-form-item label="最小重连间隔（秒）" class="form-item-enhanced">
                <a-input-number v-model:value="formData.Yunzai.ReconnectMin" :min="1" :max="300" class="enhanced-input" />
              </a-form-item>
            </a-col>
            <a-col :xs="24" :md="12">
              <a-form-item label="最大重连间隔（秒）" class="form-item-enhanced">
                <a-input-number v-model:value="formData.Yunzai.ReconnectMax" :min="1" :max="3600" class="enhanced-input" />
              </a-form-item>
            </a-col>
          </a-row>
<!--          <div class="help-text">连接地址和鉴权由系统固定管理，self_id 自动使用 QQBot AppID；仅转发以配置前缀开头的消息。</div>-->
        </a-card>

        <a-card id="config-bots" title="命令机器人" class="config-card">
          <template #extra><span class="card-icon">🤖</span></template>
          <div class="switch-grid">
            <div class="switch-item">
              <a-checkbox v-model:checked="formData.CommandBot.TgBOT" class="enhanced-checkbox">启用 TG 机器人</a-checkbox>
            </div>
            <div class="switch-item">
              <a-checkbox v-model:checked="formData.CommandBot.FeiShuBot" class="enhanced-checkbox">启用飞书机器人</a-checkbox>
            </div>
            <div class="switch-item">
              <a-checkbox v-model:checked="formData.CommandBot.QQBot" class="enhanced-checkbox">启用官方 QQ 机器人</a-checkbox>
            </div>
          </div>
        </a-card>

        <a-card id="config-account" title="联机设置" class="config-card account-card">
          <template #extra><span class="card-icon">🔗</span></template>
          <a-row :gutter="24">
            <a-col :xs="24" :md="12">
              <a-form-item label="UID" class="form-item-enhanced">
                <a-input-password v-model:value="formData.Account.Uid" class="enhanced-input"><template #prefix>🆔</template></a-input-password>
              </a-form-item>
            </a-col>
            <a-col :xs="24" :md="12">
              <a-form-item label="旅行者名字" class="form-item-enhanced">
                <a-input-password v-model:value="formData.Account.Name" class="enhanced-input"><template #prefix>🥵</template></a-input-password>
              </a-form-item>
            </a-col>
          </a-row>

          <div class="highlight-box">
             <a-checkbox v-model:checked="formData.Account.IsMultiUser" class="enhanced-checkbox">批发是否是多账号</a-checkbox>
          </div>

          <a-row :gutter="24">
             <a-col :xs="24" :md="12">
              <a-form-item label="狗粮联机配置组" class="form-item-enhanced">
                <a-input v-model:value="formData.Account.GouLangGroupName" class="enhanced-input"><template #prefix>🐶</template></a-input>
              </a-form-item>
            </a-col>
            <a-col :xs="24" :md="12">
              <a-form-item label="联机 SecretKey" class="form-item-enhanced">
                <a-input-password v-model:value="formData.Account.SecretKey" class="enhanced-input"><template #prefix>🔑</template></a-input-password>
              </a-form-item>
            </a-col>
          </a-row>
        </a-card>

        <!-- 零高度的粘性提示停在原提交区上方，窄屏也不会遮住按钮。 -->
        <div v-if="isDirty" class="config-dirty-dock">
          <div class="config-dirty-bar">
            <span role="status">有未保存修改</span><span aria-hidden="true">·</span>
            <a-button type="link" size="small" :loading="loading" @click="handleSubmit">立即保存</a-button>
          </div>
        </div>
        <div class="submit-section">
          <a-button
            type="primary"
            size="large"
            @click="handleSubmit"
            :loading="loading"
            :disabled="configLoadState !== 'ready' || loading"
            class="submit-btn"
          >
            <span class="submit-icon">💾</span> 保存所有配置 <span class="submit-icon">💾</span>
          </a-button>
        </div>

      </a-form>
    </div>
  </div>
</template>

<script setup>
import { computed, ref, reactive, shallowRef, onBeforeUnmount, onMounted, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  QuestionCircleOutlined,
  PlusOutlined,
  DeleteOutlined,
  ApiOutlined,
  SearchOutlined
} from '@ant-design/icons-vue'
import { onBeforeRouteLeave } from 'vue-router'
// 假设这是你的API路径，保持不变
import { apiMethods } from '@/utils/api'
import { useTheme, normalizeTheme } from '@/composables/useTheme'
import NoticeTemplateEditor from '@/components/notice/NoticeTemplateEditor.vue'
const configRoot = ref()
const noticeTemplateEditorRef = ref()
const loading = ref(false)
const configLoadState = ref('loading')
const obsTestLoading = ref(false)
const obsTestResult = ref(null)
const obsTestError = ref('')
const configOptions = ref([])
const groupOptions = ref([])
const rdpProfileOptions = ref([])
const configOptionsLoading = ref(false)
const groupOptionsLoading = ref(false)
const rdpProfileOptionsLoading = ref(false)
// 保存凯瑟琳工坊脚本和持久化队列选项，供开机启动方式选择。
const scriptManagementScripts = ref([])
const scriptManagementQueues = ref([])
const scriptManagementOptionsLoading = ref(false)

// 官方 QQ 菜单二级最多支持五项，名称按官方限制最多保留十四个字符。
const QQBOT_CUSTOM_MENU_MAX_COUNT = 5
const QQBOT_CUSTOM_MENU_MAX_NAME_LENGTH = 14

// 创建一条空的自定义 QQ 菜单编辑项。
const createQQBotCustomMenu = () => ({
  Name: '',
  Command: ''
})

// 将后端返回的自定义菜单转换为表单需要的稳定数组结构。
const normalizeQQBotCustomMenus = menus => {
  if (!Array.isArray(menus)) return []
  return menus.map(item => ({
    Name: String(item?.Name ?? '').trim(),
    Command: String(item?.Command ?? '').trim()
  }))
}

// 添加自定义 QQ 菜单，前端先限制官方二级菜单数量。
const addQQBotCustomMenu = () => {
  const menus = formData.Notice.QQBot.CustomMenus
  if (menus.length >= QQBOT_CUSTOM_MENU_MAX_COUNT) {
    message.warning(`“我的”菜单最多添加 ${QQBOT_CUSTOM_MENU_MAX_COUNT} 项`)
    return
  }
  menus.push(createQQBotCustomMenu())
}

// 删除指定的自定义 QQ 菜单。
const removeQQBotCustomMenu = index => {
  formData.Notice.QQBot.CustomMenus.splice(index, 1)
}

// 保存前校验自定义 QQ 菜单，避免官方接口因非法菜单结构拒绝整体同步。
const validateQQBotCustomMenus = () => {
  const menus = formData.Notice.QQBot.CustomMenus
  if (!Array.isArray(menus)) {
    formData.Notice.QQBot.CustomMenus = []
    return true
  }
  if (menus.length > QQBOT_CUSTOM_MENU_MAX_COUNT) {
    message.error(`“我的”菜单最多只能配置 ${QQBOT_CUSTOM_MENU_MAX_COUNT} 项`)
    return false
  }
  for (const [index, item] of menus.entries()) {
    const name = String(item?.Name ?? '').trim()
    const command = String(item?.Command ?? '').trim()
    if (!name || !command) {
      message.error(`请完整填写“我的”菜单第 ${index + 1} 项的名称和命令`)
      return false
    }
    if (Array.from(name).length > QQBOT_CUSTOM_MENU_MAX_NAME_LENGTH) {
      message.error(`“我的”菜单第 ${index + 1} 项名称不能超过 ${QQBOT_CUSTOM_MENU_MAX_NAME_LENGTH} 个字符`)
      return false
    }
    item.Name = name
    item.Command = command
  }
  return true
}

const AUTO_START_MODE = Object.freeze({
  ONE_LONG: 'oneLong',
  CONTINUE_ONE_LONG: 'continueOneLong',
  START_GROUPS: 'startGroups',
  START_RDP_USER: 'startRDPUser',
  // 使用独立命令名区分凯瑟琳工坊启动目标。
  SCRIPT_MANAGEMENT: 'scriptManagement',
  CUSTOM: 'custom'
})

const autoStartModeOptions = [
  { label: '启动一条龙', value: AUTO_START_MODE.ONE_LONG },
  { label: '继续跑', value: AUTO_START_MODE.CONTINUE_ONE_LONG },
  { label: '启动多个配置组', value: AUTO_START_MODE.START_GROUPS },
  { label: '启动 RDP 用户', value: AUTO_START_MODE.START_RDP_USER },
  { label: '启动凯瑟琳工坊', value: AUTO_START_MODE.SCRIPT_MANAGEMENT },
  { label: '自定义参数', value: AUTO_START_MODE.CUSTOM }
]

// 凯瑟琳工坊支持启动单个脚本或已经保存的脚本队列。
const scriptManagementTypeOptions = [
  { label: '脚本', value: 'script' },
  { label: '队列', value: 'queue' }
]

// BetterGI 异常关闭后的行为默认通知，用户可选择恢复任务或不作处理。
const bgiCloseActionOptions = [
  { label: '启动凯瑟琳工坊', value: 'script_management' },
  { label: '继续跑', value: 'continue' },
  { label: '通知', value: 'notify' },
  { label: '不做任何操作', value: 'none' }
]

// 原始参数与编辑状态分开保存，避免用户修改其他配置时意外改写旧启动参数。
const autoStartEditor = reactive({
  mode: AUTO_START_MODE.CUSTOM,
  oneLongName: undefined,
  groupNames: [],
  rdpProfileID: undefined,
  scriptManagementType: 'script',
  scriptManagementID: undefined,
  customArgs: '',
  originalArgs: '',
  dirty: false
})

const { setTheme } = useTheme()
let themeEditVersion = 0
let configWriteQueue = Promise.resolve()

// 两个接口都写入 main.json；串行落盘，主题在浏览器中仍立即切换。
const queueConfigWrite = write => {
  const pending = configWriteQueue.then(write)
  configWriteQueue = pending.catch(() => {})
  return pending
}

const handleWebThemeChange = async (valueOrEvent) => {
  if (configLoadState.value !== 'ready') return
  const version = ++themeEditVersion
  const raw = typeof valueOrEvent === 'string' ? valueOrEvent : valueOrEvent?.target?.value
  const nextTheme = normalizeTheme(raw ?? formData.WebTheme)
  formData.WebTheme = nextTheme
  setTheme(nextTheme)
  try {
    await queueConfigWrite(() => apiMethods.setWebTheme(nextTheme))
    if (version === themeEditVersion) message.success(nextTheme === 'dark' ? '已切换为极简暗夜主题' : '已切换为默认粉色主题')
  } catch (error) {
    if (version === themeEditVersion) message.warning('本地主题已切换，但同步服务端失败: ' + (error?.message || '未知错误'))
  }
}


// 表单数据 - 保持你的原始结构不变
const formData = reactive({
  WebTheme: 'default',
  BetterGIAddress: '',
  content: '',
  post: '10086',
  bagKeywords: [''],
  OneLong: {
    AutoUpdateJs: true
  },
  Control: {
    IsCloseYuanShen: false,
    // 为旧配置提供关闭后的行为默认值，目标未选择时在保存前校验。
    BgiCloseAction: 'notify',
    BgiCloseScriptManagementType: 'script',
    BgiCloseScriptManagementID: undefined,
    SendWeChatImage: false,
    AutoStart: false,
    AutoStartArgs: '',
    AbgiScreen: false,
    OBSReplayBuffer: false,
    IsRedBlood: false,
    RedBloodCount: 0,
    IsReviveIcon: false,
    IsMcp: false,
    IsQScreenshot: false
  },
  OneRemote: {
    IsMonitor: false,
    Mode: 'embedded',
    LocalPort: 3389,
    LogFilePath: '',
    AllowedRemoteAddresses: [],
    MaxActiveSessions: 8,
    MaxDesktopMemoryMB: 512,
    MaxReconnectAttempts: 3,
  },
  ScreenRecord: {
    IsRecord: false,
    StartScreen: '',
    EndScreen: '',
    ObsSavePath: '',
  },
  BgiLog: '',
  basePath: '',
  Notice: {
    Type: 'Wechat',
    Wechat: '',
    TGNotice: {
      TGToken: '',
      ChatID: 0,
      Proxy: ''
    },
    OneBot: {
      APIBase: "",
      Token: "",
      QQNum: "",
      GroupNum: "",
      Secret: ""
    },
    QQBot: {
      AppID: '',
      AppSecret: '',
      ClientSecret: '',
      UserOpenID: '',
      GroupOpenID: '',
      GatewayURL: '',
      APIBase: '',
      Intents: 0,
      // 旧配置没有该字段时使用空数组，避免动态表单访问 undefined。
      CustomMenus: []
    },
    FeiShu: {
      FeiShuWebhookURL: '',
      AppID: '',
      AppSecret: ''
    },
    DingTalk: {
      WebhookURL: '',
      Secret: '',
      // 钉钉通过本实例的 HTTPS 地址读取单次监控截图。
      ScreenshotBaseURL: ''
    },
    // 统一通知模板默认关闭，保证旧配置继续使用旧版通知格式。
    Template: {
      Enabled: false,
      Type: 'text',
      Markdown: '',
      BackgroundImage: '',
      TextColor: '#FFFFFF',
      FontSize: 0,
      TextPosition: 'top-left',
      TextOffsetX: 0,
      TextOffsetY: 0
    },
  },
  Yunzai: {
    Enabled: false,
    Prefixes: ['#'],
    PrefixesText: '#',
    ReconnectMin: 1,
    ReconnectMax: 30,
  },
  RepoUrl: "",
  Account: {
    Uid: "",
    Name: "",
    IsMultiUser: false,
    GouLangGroupName: "",
    SecretKey: "",
  },
  CommandBot: {
    TgBOT: false,
    FeiShuBot: false,
    QQBot: false,
  },
  AbgiAiConfig: {
    IsAbgiAi: false,
    ApiKey: "",
    BaseURL: "",
    Model: "",
  },
  Tunnel: {
    ServerAddr: '',
    Username: '',
    Password: '',
    RemotePort: '',
    TunnelSecretKey: '',
  },
  Maa: {
    Enable: false,
    LibDir: 'lib\\MaaFramework\\bin',
    ResourceDir: 'MaaResources',
    UserDir: 'MaaUser',
    Controller: 'win32',
    WindowName: '原神',
    WindowClassName: '',
    ProcessName: '',
    AdbPath: '',
    AdbAddress: '',
    AgentPath: '',
  }
})

const normalizeLocalPath = value => String(value || '').trim().replace(/[\\/]+$/, '').toLowerCase()
const obsDirectoryMismatch = computed(() => {
  const obsPath = normalizeLocalPath(obsTestResult.value?.recordDirectory)
  const abgiPath = normalizeLocalPath(formData.ScreenRecord.ObsSavePath)
  return Boolean(obsPath && abgiPath && obsPath !== abgiPath)
})

// 解析由本页面生成的带引号参数，无法识别的旧格式继续按自定义参数处理。
const parseQuotedAutoStartNames = value => {
  let remaining = String(value || '').trim()
  const names = []

  while (remaining) {
    const match = remaining.match(/^"([^"]+)"(?:\s+|$)/)
    if (!match) return null
    names.push(match[1])
    remaining = remaining.slice(match[0].length).trimStart()
  }

  return names.length ? names : null
}

const parseSingleAutoStartName = (value, command) => {
  const trimmed = String(value || '').trim()
  const prefix = `${command} `
  if (!trimmed.startsWith(prefix)) return null

  const rawName = trimmed.slice(prefix.length).trim()
  if (!rawName) return null
  const quotedNames = parseQuotedAutoStartNames(rawName)
  if (quotedNames?.length === 1) return quotedNames[0]
  if (rawName.includes('"')) return null
  return rawName
}

// 解析开机启动参数中的凯瑟琳工坊目标，使用数据库编号保证启动项稳定。
const parseScriptManagementArgs = value => {
  const parts = String(value || '').trim().split(/\s+/)
  if (parts.length !== 3 || parts[0] !== 'ScriptManagement' || !['script', 'queue'].includes(parts[1]) || !/^\d+$/.test(parts[2])) return null
  return { type: parts[1], id: Number(parts[2]) }
}
const initializeAutoStartEditor = value => {
  const originalArgs = String(value ?? '')
  const oneLongName = parseSingleAutoStartName(originalArgs, 'OneLong')
  const continueOneLongName = parseSingleAutoStartName(originalArgs, 'ContinueOneLong')
  const rdpProfileID = parseSingleAutoStartName(originalArgs, 'StartRDPUser')
  const trimmed = originalArgs.trim()
  const groupNames = trimmed.startsWith('StartGroups ')
    ? parseQuotedAutoStartNames(trimmed.slice('StartGroups '.length))
    : null
  const scriptManagement = parseScriptManagementArgs(originalArgs)

  autoStartEditor.originalArgs = originalArgs
  autoStartEditor.customArgs = originalArgs
  autoStartEditor.oneLongName = undefined
  autoStartEditor.groupNames = []
  autoStartEditor.rdpProfileID = undefined
  autoStartEditor.scriptManagementType = 'script'
  autoStartEditor.scriptManagementID = undefined
  autoStartEditor.mode = AUTO_START_MODE.CUSTOM

  if (oneLongName !== null) {
    autoStartEditor.mode = AUTO_START_MODE.ONE_LONG
    autoStartEditor.oneLongName = oneLongName
  } else if (continueOneLongName !== null) {
    autoStartEditor.mode = AUTO_START_MODE.CONTINUE_ONE_LONG
    autoStartEditor.oneLongName = continueOneLongName
  } else if (groupNames) {
    autoStartEditor.mode = AUTO_START_MODE.START_GROUPS
    autoStartEditor.groupNames = groupNames
  } else if (rdpProfileID !== null) {
    autoStartEditor.mode = AUTO_START_MODE.START_RDP_USER
    autoStartEditor.rdpProfileID = rdpProfileID
  } else if (scriptManagement) {
    autoStartEditor.mode = AUTO_START_MODE.SCRIPT_MANAGEMENT
    autoStartEditor.scriptManagementType = scriptManagement.type
    autoStartEditor.scriptManagementID = scriptManagement.id
  }

  autoStartEditor.dirty = false
}

const markAutoStartArgsDirty = () => {
  autoStartEditor.dirty = true
}

const handleAutoStartModeChange = () => {
  markAutoStartArgsDirty()
}
// 切换工坊类型时清空旧目标，避免把脚本编号误用于队列或反之。
const handleScriptManagementTypeChange = () => {
  autoStartEditor.scriptManagementID = undefined
  markAutoStartArgsDirty()
}

// 根据当前工坊类型生成下拉选项，统一兼容后端返回包装层。
const scriptManagementTargetOptions = computed(() => {
  if (autoStartEditor.scriptManagementType === 'queue') {
    return scriptManagementQueues.value.map(item => ({ label: item.name, value: item.id }))
  }
  return scriptManagementScripts.value.map(item => ({ label: item.nickname || item.name || `脚本${item.id}`, value: item.id }))
})

// 关闭后执行的目标与开机启动分别选择，但共享同一份工坊列表和加载状态。
const bgiCloseScriptManagementTargetOptions = computed(() => {
  if (formData.Control.BgiCloseScriptManagementType === 'queue') {
    return scriptManagementQueues.value.map(item => ({ label: item.name, value: item.id }))
  }
  return scriptManagementScripts.value.map(item => ({ label: item.nickname || item.name || `脚本${item.id}`, value: item.id }))
})

// 切换工坊类型后清空目标，避免脚本和队列之间相同编号导致误启动。
const handleBgiCloseScriptManagementTypeChange = () => {
  formData.Control.BgiCloseScriptManagementID = undefined
}

// 兼容旧配置缺少字段、空值以及大小写和空格差异，未知行为恢复为通知。
const normalizeBgiCloseAction = () => {
  const action = String(formData.Control.BgiCloseAction || '').trim().toLowerCase()
  formData.Control.BgiCloseAction = bgiCloseActionOptions.some(option => option.value === action) ? action : 'notify'
  const type = String(formData.Control.BgiCloseScriptManagementType || '').trim().toLowerCase()
  formData.Control.BgiCloseScriptManagementType = type === 'queue' ? 'queue' : 'script'
  const targetID = Number(formData.Control.BgiCloseScriptManagementID)
  formData.Control.BgiCloseScriptManagementID = Number.isInteger(targetID) && targetID > 0 ? targetID : undefined
}

// 总开关开启且选择工坊时，必须先选择有效编号，其他行为允许保留空目标。
const validateBgiCloseAction = () => {
  normalizeBgiCloseAction()
  if (formData.Control.IsCloseYuanShen && formData.Control.BgiCloseAction === 'script_management' && !formData.Control.BgiCloseScriptManagementID) {
    message.warning('请选择 BetterGI 关闭后要启动的凯瑟琳工坊脚本或队列')
    return false
  }
  return true
}

// 多选结果按配置组接口顺序排列，接口中已不存在的旧选项放在末尾保留。
const orderAutoStartGroupNames = names => {
  const selectedNames = Array.isArray(names)
    ? names.map(name => String(name || '').trim()).filter(Boolean)
    : []
  const selected = new Set(selectedNames)
  const ordered = groupOptions.value
    .map(option => option.value)
    .filter(name => selected.has(name))

  selectedNames.forEach(name => {
    if (!ordered.includes(name)) ordered.push(name)
  })
  return ordered
}

const handleAutoStartGroupChange = names => {
  autoStartEditor.groupNames = orderAutoStartGroupNames(names)
  markAutoStartArgsDirty()
}

const quoteAutoStartName = value => `"${String(value || '').trim()}"`

const buildAutoStartArgs = () => {
  if (!autoStartEditor.dirty) return autoStartEditor.originalArgs

  if (autoStartEditor.mode === AUTO_START_MODE.ONE_LONG) {
    return `OneLong ${quoteAutoStartName(autoStartEditor.oneLongName)}`
  }
  if (autoStartEditor.mode === AUTO_START_MODE.CONTINUE_ONE_LONG) {
    return `ContinueOneLong ${quoteAutoStartName(autoStartEditor.oneLongName)}`
  }
  if (autoStartEditor.mode === AUTO_START_MODE.START_GROUPS) {
    return `StartGroups ${orderAutoStartGroupNames(autoStartEditor.groupNames).map(quoteAutoStartName).join(' ')}`
  }
  if (autoStartEditor.mode === AUTO_START_MODE.START_RDP_USER) {
    return `StartRDPUser ${quoteAutoStartName(autoStartEditor.rdpProfileID)}`
  }
  // 将所选脚本或队列编号编码到开机启动参数中。
  if (autoStartEditor.mode === AUTO_START_MODE.SCRIPT_MANAGEMENT) {
    return `ScriptManagement ${autoStartEditor.scriptManagementType} ${Number(autoStartEditor.scriptManagementID)}`
  }
  return autoStartEditor.customArgs
}

// 快照比较真实表单和开机参数草稿，独立即时保存的主题不参与比较。
const configDraftSnapshot = computed(() => {
  const { WebTheme, ...draft } = formData
  const { dirty, originalArgs, ...autoStartDraft } = autoStartEditor
  return JSON.stringify([draft, autoStartDraft, buildAutoStartArgs()])
})
const savedConfigSnapshot = ref('')
const saveHasLaterEdits = ref(false)
const isDirty = computed(() => configLoadState.value === 'ready' && (
  saveHasLaterEdits.value || configDraftSnapshot.value !== savedConfigSnapshot.value
))
let configEditVersion = 0
watch(configDraftSnapshot, () => { configEditVersion += 1 }, { flush: 'sync' })

// 卡片 ID 与现有顺序对应；条件未满足时定位到负责开启该卡片的设置。
const configGroups = [
  ['basic', '基础设置'], ['switches', '功能开关'], ['remote', '外部 1Remote'], ['ai', 'AI 配置'],
  ['tunnel', '内网穿透'], ['obs', 'OBS 录屏'], ['notice', '消息通知'], ['yunzai', '云崽连接'],
  ['bots', '命令机器人'], ['account', '联机设置']
].map(([id, label]) => ({ id: `config-${id}`, label }))

// 原有 v-if 保持不变。未展开的字段仍可按固定文案搜索，并定位到所在卡片。
const conditionalFields = [
  ['config-switches', '', '启动方式', '一条龙名称|按最近运行记录启动未完成的配置组；没有记录时全部启动', '配置组', 'RDP 档案', '工坊类型', '工坊目标', '自定义参数', '未完成任务处理|使用 BetterGI 当前选中的一条龙配置，继续执行未完成的配置组', '触发吃药次数：', '🍳 同时检测复活图标|检测到右下角复活图标时自动按 Z'],
  ['config-ai', '', '模型名称', 'Base URL', 'API Key|AI 聊天页会直接读取这里保存到 main.json 的 AbgiAiConfig'],
  ['config-obs', '', 'OBS 地址', '密码', 'ABGI 录制文件目录'],
  ['config-notice', '企业微信', 'Webhook 地址'],
  ['config-notice', 'Telegram', 'Bot Token', 'Chat ID', '代理地址'],
  ['config-notice', '飞书', 'Webhook URL', 'App ID', 'App Secret'],
  ['config-notice', 'OneBot', 'API Base', 'Token', 'QQ号/机器人 UUID|支持纯数字 QQ号或腾讯官方机器人 UUID', '群号/群 UUID|支持纯数字 QQ群号或腾讯官方群 UUID', '签名密钥 (Secret)|NapCat 上报消息的签名密钥，可选'],
  ['config-notice', '官方 QQ 机器人', 'App ID', 'App Secret', '私聊 User OpenID|官方 QQ 机器人私聊接收者 OpenID，不是普通 QQ 号；首次可私聊发送【获取OpenID】，按回复填写', '群聊 Group OpenID|配置后优先发送到群聊；留空时发送到私聊', 'API Base（可选）', 'Gateway URL（可选）', '菜单名称', '点击后发送的命令|点击后发送的命令，例如：情况', '我的菜单（二级，QQ单聊）|没有自定义项时仍显示“我的”菜单。保存后 ABGI 会自动同步 QQ 官方菜单'],
  ['config-notice', '钉钉', 'Webhook URL', '加签密钥 (Secret)|钉钉机器人安全设置中的加签密钥，可选', 'ABGI 截图服务地址|填写钉钉可访问的本机 ABGI HTTPS 地址，用于接收原神异常、恢复时的窗口截图和未运行时的主屏截图'],
  ['config-notice', '', '统一通知模板|模板只应用于官方 QQ Bot 通知；其他通知渠道保持原来的格式。', '插入参数', '背景图片', '文字颜色', '文字字号', '文字位置', 'X 偏移', 'Y 偏移'],
  ['config-yunzai', '', '启用云崽桥接', '转发前缀', '最小重连间隔（秒）', '最大重连间隔（秒）', '云崽连接']
].flatMap(([cardId, section, ...fields]) => fields.map(text => {
  const [label, help = ''] = text.split('|')
  return { cardId, section, label, help }
}))

const fieldQuery = ref('')
const matchingFields = shallowRef([])
const fieldLabelSelector = '.ant-form-item-label > label, .enhanced-checkbox, .config-field-label, .notice-template-editor h3, .notice-template-editor .option-label, .notice-template-editor .offset-row > span'
const fieldHelpSelector = '.help-text, .ant-form-item-extra, .template-help, .editor-heading p'
const fieldTargetSelector = '.ant-form-item, .switch-item, .highlight-box, .editor-heading, .image-upload-row > div, .palette-row, .position-control, .offset-row'
const searchText = value => String(value || '').trim().toLocaleLowerCase('zh-CN')

// 只读取专用标签/帮助节点的文字，不读取表单值、输入元素属性或通知预览。
watch(() => {
  const { Control, AbgiAiConfig, ScreenRecord, Notice, CommandBot } = formData
  return [fieldQuery.value, configRoot.value, Control.AutoStart, autoStartEditor.mode,
    Control.IsCloseYuanShen, Control.BgiCloseAction, Control.IsRedBlood, AbgiAiConfig.IsAbgiAi,
    ScreenRecord.IsRecord, Notice.Type, Notice.Template?.Enabled, Notice.Template?.Type, CommandBot.QQBot]
}, ([query, root]) => {
  const tokens = searchText(query).split(/\s+/).filter(Boolean)
  if (!tokens.length || !root) {
    matchingFields.value = []
    return
  }
  const fields = []
  const mountedKeys = new Set()
  for (const { id, label: groupLabel } of configGroups) {
    const card = root.querySelector(`#${id}`)
    if (!card) continue
    card.querySelectorAll(fieldLabelSelector).forEach(node => {
      const label = node.textContent.trim()
      const target = node.closest(fieldTargetSelector) || node
      const section = node.closest('[data-config-section]')?.dataset.configSection || ''
      const siblingHelp = target.nextElementSibling?.matches(fieldHelpSelector) ? target.nextElementSibling.textContent : ''
      const help = [...target.querySelectorAll(fieldHelpSelector)].map(element => element.textContent).join(' ') + ' ' + siblingHelp
      mountedKeys.add(`${id}:${section}:${label}`)
      fields.push({ cardId: id, label, target, help, group: section || groupLabel })
    })
  }
  for (const field of conditionalFields) {
    if (!mountedKeys.has(`${field.cardId}:${field.section}:${field.label}`)) {
      fields.push({ ...field, group: field.section || configGroups.find(group => group.id === field.cardId).label })
    }
  }
  matchingFields.value = fields.map((field, key) => ({ ...field, key })).filter(field => (
    tokens.every(token => searchText(`${field.label} ${field.help} ${field.group}`).includes(token))
  ))
}, { flush: 'post' })

let highlightedTarget
let highlightTimer
const clearConfigHighlight = () => {
  clearTimeout(highlightTimer)
  highlightedTarget?.classList.remove('config-locate-highlight')
  highlightedTarget = undefined
}
const locateConfigTarget = target => {
  if (!target) return
  fieldQuery.value = ''
  clearConfigHighlight()
  highlightedTarget = target
  target.classList.add('config-locate-highlight')
  target.scrollIntoView({ behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'center', inline: 'nearest' })
  highlightTimer = setTimeout(clearConfigHighlight, 2200)
}
const locateConfigGroup = id => locateConfigTarget(configRoot.value?.querySelector(`#${id}`) || (
  id === 'config-yunzai' ? configRoot.value?.querySelector('#config-bots') : null
))
const locateField = field => {
  if (field.target?.isConnected) locateConfigTarget(field.target)
  else locateConfigGroup(field.cardId)
}
const selectFirstField = () => {
  if (matchingFields.value.length) locateField(matchingFields.value[0])
}

const validateAutoStartEditor = () => {
  if (!formData.Control.AutoStart || !autoStartEditor.dirty) return true

  if (
    (autoStartEditor.mode === AUTO_START_MODE.ONE_LONG || autoStartEditor.mode === AUTO_START_MODE.CONTINUE_ONE_LONG) &&
    !String(autoStartEditor.oneLongName || '').trim()
  ) {
    message.warning('请选择一条龙名称')
    return false
  }
  if (autoStartEditor.mode === AUTO_START_MODE.START_GROUPS && orderAutoStartGroupNames(autoStartEditor.groupNames).length === 0) {
    message.warning('请至少选择一个配置组')
    return false
  }
  if (autoStartEditor.mode === AUTO_START_MODE.START_RDP_USER && !String(autoStartEditor.rdpProfileID || '').trim()) {
    message.warning('请选择要启动的 RDP 档案')
    return false
  }
  if (
    autoStartEditor.mode === AUTO_START_MODE.SCRIPT_MANAGEMENT &&
    (!['script', 'queue'].includes(autoStartEditor.scriptManagementType) || !Number.isInteger(Number(autoStartEditor.scriptManagementID)) || Number(autoStartEditor.scriptManagementID) <= 0)
  ) {
    message.warning('请选择要启动的凯瑟琳工坊脚本或队列')
    return false
  }
  return true
}

// 加载凯瑟琳工坊脚本和持久化队列，供开机启动方式选择。
const fetchScriptManagementOptions = async () => {
  scriptManagementOptionsLoading.value = true
  try {
    const [scriptResponse, queueResponse] = await Promise.all([
      apiMethods.getScriptManagementList(),
      apiMethods.getScriptManagementQueues()
    ])
    const scripts = Array.isArray(scriptResponse) ? scriptResponse : (Array.isArray(scriptResponse?.data) ? scriptResponse.data : [])
    const queues = Array.isArray(queueResponse) ? queueResponse : (Array.isArray(queueResponse?.data) ? queueResponse.data : [])
    scriptManagementScripts.value = scripts.map(item => ({ ...item, id: Number(item.id ?? item.ID), nickname: item.nickname || item.Nickname || item.name || item.Name || `脚本${item.id}` })).filter(item => item.id > 0)
    scriptManagementQueues.value = queues.map(item => ({ ...item, id: Number(item.id ?? item.ID), name: String(item.name ?? item.Name ?? '').trim() })).filter(item => item.id > 0 && item.name)
  } catch (error) {
    console.error('获取凯瑟琳工坊启动选项失败:', error)
    scriptManagementScripts.value = []
    scriptManagementQueues.value = []
  } finally {
    scriptManagementOptionsLoading.value = false
  }
}
// 获取一条龙配置选项。
const fetchConfigOptions = async () => {
  configOptionsLoading.value = true
  try {
    const response = await apiMethods.getOneLongAllName()
    configOptions.value = response.data?.map(item => ({
      label: item.replace('.json', ''),
      value: item
    })) || []
  } catch (error) {
    console.error('获取配置选项失败:', error)
  } finally {
    configOptionsLoading.value = false
  }
}

// 获取配置组选项，失败时不改动当前选择和启动参数。
const fetchGroupOptions = async () => {
  groupOptionsLoading.value = true
  try {
    const response = await apiMethods.getListGroups()
    const names = Array.isArray(response)
      ? response
      : (Array.isArray(response?.items) ? response.items : [])
    groupOptions.value = names.map(name => ({ label: name, value: name }))
  } catch (error) {
    console.error('获取配置组选项失败:', error)
  } finally {
    groupOptionsLoading.value = false
  }
}

// 获取 RDP 档案选项，启动参数保存稳定的档案 ID。
const fetchRDPProfileOptions = async () => {
  rdpProfileOptionsLoading.value = true
  try {
    const response = await apiMethods.oneRemoteGetProfiles()
    const profiles = Array.isArray(response?.data) ? response.data : []
    rdpProfileOptions.value = profiles.map(profile => ({
      label: `${profile.name}（${profile.username}）`,
      value: profile.id
    }))
  } catch (error) {
    console.error('获取 RDP 档案选项失败:', error)
  } finally {
    rdpProfileOptionsLoading.value = false
  }
}


// 加载配置
const loadConfig = async () => {
  configLoadState.value = 'loading'
  try {
    const response = await apiMethods.getConfig()
    const data = response?.data
    if (response?.status !== 'success' || !data || typeof data !== 'object' || Array.isArray(data) || !Object.keys(data).length) {
      throw new Error('配置读取响应无效')
    }

    {
      formData.WebTheme = normalizeTheme(data.WebTheme)
      setTheme(formData.WebTheme)
      formData.BetterGIAddress = data.BetterGIAddress || ''
      formData.content = data.content || ''
      formData.post = (data.post || '').replace(':', '')
      formData.basePath = data.basePath || ''
      formData.BgiLog = data.BgiLog || ''
      formData.RepoUrl = data.RepoUrl || ''

      if (data.BagStatistics) {
        formData.bagKeywords = data.BagStatistics.split(',').map(k => k.trim()).filter(k => k)
      }
      if (formData.bagKeywords.length === 0) formData.bagKeywords = ['']


      if (data.OneLong) Object.assign(formData.OneLong, data.OneLong)
      if (data.Control) {
        Object.assign(formData.Control, data.Control)
        initializeAutoStartEditor(data.Control.AutoStartArgs)
        // 确保 RedBloodCount 为数字类型（后端可能返回字符串）
        formData.Control.RedBloodCount = Number(formData.Control.RedBloodCount) || 0
      }
      // 合并配置后统一补齐关闭行为，确保旧版本配置也有可用默认选项。
      normalizeBgiCloseAction()
      if (data.OneRemote) Object.assign(formData.OneRemote, data.OneRemote)
      if (data.ScreenRecord) Object.assign(formData.ScreenRecord, data.ScreenRecord)
      if (data.Notice) {
        // 保证来自后端的数值字段被解析为数字类型，避免输入组件将其变为字符串
        const notice = Object.assign({}, data.Notice)
        if (notice.TGNotice) {
          // ChatID 可能来自后端为字符串或数字，强制转为数字（无效时为 0）
          notice.TGNotice = Object.assign({}, notice.TGNotice)
          notice.TGNotice.ChatID = Number(notice.TGNotice.ChatID) || 0
        }
        if (notice.OneBot) {
          notice.OneBot = Object.assign({}, notice.OneBot)
        }
        if (notice.QQBot) {
          notice.QQBot = Object.assign({}, notice.QQBot)
          // 兼容没有 CustomMenus 字段的旧版 main.json。
          notice.QQBot.CustomMenus = normalizeQQBotCustomMenus(notice.QQBot.CustomMenus)
        }
        Object.assign(formData.Notice, notice)
      }
      if (data.Yunzai) {
        Object.assign(formData.Yunzai, data.Yunzai)
        const prefixes = Array.isArray(data.Yunzai.Prefixes) ? data.Yunzai.Prefixes : []
        formData.Yunzai.PrefixesText = prefixes.join(',') || '#'
        formData.Yunzai.ReconnectMin = Number(data.Yunzai.ReconnectMin) || 1
        formData.Yunzai.ReconnectMax = Number(data.Yunzai.ReconnectMax) || 30
      }
      if (data.Account) Object.assign(formData.Account, data.Account)
      if (data.CommandBot) Object.assign(formData.CommandBot, data.CommandBot)
      if (data.AbgiAiConfig) {
        Object.assign(formData.AbgiAiConfig, data.AbgiAiConfig)
        formData.AbgiAiConfig.BaseURL = data.AbgiAiConfig.BaseURL || data.AbgiAiConfig.BaseUrl || ''
      }
      if (data.Tunnel) {
        Object.assign(formData.Tunnel, data.Tunnel)
      } else if (data.Chisel) {
        Object.assign(formData.Tunnel, data.Chisel)
      }
      if (data.Maa) Object.assign(formData.Maa, data.Maa)
    }
    savedConfigSnapshot.value = configDraftSnapshot.value
    saveHasLaterEdits.value = false
    configLoadState.value = 'ready'
  } catch {
    // 错误条不显示原始响应，避免泄露配置数据。
    configLoadState.value = 'error'
  }
}

// 提交表单
const handleSubmit = async () => {
  if (configLoadState.value !== 'ready' || loading.value) return
  if (!validateAutoStartEditor()) return
  // 保存前验证关闭后的工坊目标，避免自动处理时发现未配置启动对象。
  if (!validateBgiCloseAction()) return
  if (!noticeTemplateEditorRef.value?.validate()) return
  if (!validateQQBotCustomMenus()) return

  const autoStartArgsAtSubmit = buildAutoStartArgs()
  loading.value = true
  try {
    const payload = {
      BetterGIAddress: formData.BetterGIAddress,
      content: formData.content,
      BagStatistics: formData.bagKeywords.filter(k => k.trim()).join(','),
      post: ':' + formData.post,
      OneLong: formData.OneLong,
      Control: {
        ...formData.Control,
        // 空目标以 0 持久化，已有选择保持为整数编号。
        BgiCloseScriptManagementID: Number(formData.Control.BgiCloseScriptManagementID) || 0,
        AutoStartArgs: autoStartArgsAtSubmit
      },
      OneRemote: formData.OneRemote,
      ScreenRecord: formData.ScreenRecord,
      BgiLog: formData.BgiLog,
      basePath: formData.basePath,
      Notice: formData.Notice,
      Yunzai: {
        Enabled: !!formData.Yunzai.Enabled && !!formData.CommandBot.QQBot,
        Prefixes: String(formData.Yunzai.PrefixesText || '')
          .split(',')
          .map(prefix => prefix.trim())
          .filter(Boolean),
        ReconnectMin: Number(formData.Yunzai.ReconnectMin) || 1,
        ReconnectMax: Number(formData.Yunzai.ReconnectMax) || 30
      },
      Account: formData.Account,
      RepoUrl: formData.RepoUrl,
      CommandBot: formData.CommandBot,
      AbgiAiConfig: {
        IsAbgiAi: formData.AbgiAiConfig.IsAbgiAi,
        ApiKey: formData.AbgiAiConfig.ApiKey,
        BaseUrl: formData.AbgiAiConfig.BaseURL,
        Model: formData.AbgiAiConfig.Model
      },
      Tunnel: {
        ServerAddr: String(formData.Tunnel.ServerAddr || '').trim(),
        Username: String(formData.Tunnel.Username || '').trim(),
        Password: String(formData.Tunnel.Password || '').trim(),
        RemotePort: String(formData.Tunnel.RemotePort || '').trim(),
        TunnelSecretKey: String(formData.Tunnel.TunnelSecretKey || '').trim()
      },
      Maa: {
        Enable: !!formData.Maa.Enable,
        LibDir: formData.Maa.LibDir,
        ResourceDir: formData.Maa.ResourceDir,
        UserDir: formData.Maa.UserDir,
        Controller: formData.Maa.Controller,
        WindowName: formData.Maa.WindowName,
        WindowClassName: formData.Maa.WindowClassName,
        ProcessName: formData.Maa.ProcessName,
        AdbPath: formData.Maa.AdbPath,
        AdbAddress: formData.Maa.AdbAddress,
        AgentPath: formData.Maa.AgentPath
      }
    }

    // 提交前确保某些应该为数值的字段被转换成 Number（避免输入组件或用户输入导致为字符串）
    if (payload.Notice) {
      if (payload.Notice.TGNotice) {
        payload.Notice = { ...payload.Notice, TGNotice: { ...payload.Notice.TGNotice, ChatID: Number(payload.Notice.TGNotice.ChatID) || 0 } }
      }
    }
    // 确保 Control.RedBloodCount 为数字
    if (payload.Control) {
      payload.Control.RedBloodCount = Number(payload.Control.RedBloodCount) || 0
      payload.Control.IsReviveIcon = !!payload.Control.IsReviveIcon
    }

    // 固定本次请求；等待期间继续编辑时保留新草稿和离开提醒。
    const submittedPayload = JSON.parse(JSON.stringify(payload))
    const submittedVersion = configEditVersion
    const response = await queueConfigWrite(() => apiMethods.updateConfig(submittedPayload))
    if (response?.status !== 'success') throw new Error(response?.message || response?.msg || '保存未成功')
    if (configEditVersion === submittedVersion) {
      formData.Control.AutoStartArgs = autoStartArgsAtSubmit
      autoStartEditor.originalArgs = autoStartArgsAtSubmit
      autoStartEditor.dirty = false
      savedConfigSnapshot.value = configDraftSnapshot.value
      saveHasLaterEdits.value = false
    } else {
      // 即便编辑值暂时回到旧基准，也不能视为与刚写入的内容一致。
      saveHasLaterEdits.value = true
    }
    message.success('保存成功！')
  } catch (error) {
    message.error('保存失败: ' + error.message)
  } finally {
    loading.value = false
  }
}

// 云崽桥接依赖官方 QQBot；关闭 QQBot 时立即关闭云崽开关，避免提交无效组合。
watch(
  () => formData.CommandBot.QQBot,
  enabled => {
    if (!enabled) formData.Yunzai.Enabled = false
  }, { flush: 'sync' }
)

// 使用临时客户端测试表单中的地址和密码，不影响当前已连接的 OBS Manager。
const handleObsTest = async () => {
  obsTestLoading.value = true
  obsTestResult.value = null
  obsTestError.value = ''
  try {
    const response = await apiMethods.TestOBSConnection({
      address: String(formData.ScreenRecord.StartScreen || '').trim(),
      password: String(formData.ScreenRecord.EndScreen || '')
    })
    obsTestResult.value = response?.msg || null
    message.success('OBS 连接测试成功')
  } catch (error) {
    // API 拦截器可能直接抛出 {status, msg}，需要兼容两种错误结构。
    obsTestError.value = error?.msg || error?.response?.data?.msg || error?.error || error?.message || '未知错误'
    message.error(`OBS 连接测试失败：${obsTestError.value}`)
  } finally {
    obsTestLoading.value = false
  }
}

// 路由导航和刷新共用未保存状态；保存请求期间留在当前页。
const beforeUnload = event => {
  if (!isDirty.value && !loading.value) return
  event.preventDefault()
  event.returnValue = ''
}
onBeforeRouteLeave(() => {
  if (loading.value) {
    message.info('配置正在保存，请稍候')
    return false
  }
  if (!isDirty.value) return true
  return new Promise(resolve => {
    Modal.confirm({
      title: '放弃未保存的配置修改？',
      okText: '放弃并离开',
      cancelText: '继续编辑',
      okButtonProps: { danger: true },
      onOk: () => { resolve(true) },
      onCancel: () => { resolve(false) }
    })
  })
})

onMounted(() => {
  window.addEventListener('beforeunload', beforeUnload)
  fetchConfigOptions()
  fetchGroupOptions()
  fetchRDPProfileOptions()
  fetchScriptManagementOptions()
  loadConfig()
})
onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', beforeUnload)
  clearConfigHighlight()
})
</script>

<style scoped>
/* 全局容器 - 增加渐变背景 */
.config-container {
  min-height: 100vh;
  background: linear-gradient(135deg, #ffeaf4 0%, #fff0f7 50%, #ffe6f2 100%);
  position: relative;
  overflow-x: clip;
  padding: 40px 20px;
}

/* 装饰性背景元素 */
.floating-elements {
  position: fixed;
  top: 0; left: 0; width: 100%; height: 100%;
  pointer-events: none; z-index: 1;
}

.floating-heart {
  position: absolute;
  font-size: 24px;
  animation: floatHeart 6s ease-in-out infinite;
  opacity: 0.6;
}

.floating-heart:nth-child(1) { top: 10%; left: 10%; }
.floating-heart:nth-child(2) { top: 20%; right: 15%; }
.floating-heart:nth-child(3) { top: 60%; left: 5%; }
.floating-heart:nth-child(4) { top: 80%; right: 10%; }
.floating-heart:nth-child(5) { top: 40%; left: 80%; }
.floating-heart:nth-child(6) { top: 70%; right: 5%; }

.floating-star {
  position: absolute;
  font-size: 18px;
  animation: floatStar 8s ease-in-out infinite;
  opacity: 0.5;
}
.floating-star:nth-child(1) { top: 15%; left: 20%; }
.floating-star:nth-child(2) { top: 45%; right: 20%; }
.floating-star:nth-child(3) { top: 75%; left: 15%; }
.floating-star:nth-child(4) { top: 25%; right: 5%; }

@keyframes floatHeart {
  0%, 100% { transform: translateY(0) rotate(0deg); }
  50% { transform: translateY(-25px) rotate(15deg); }
}

@keyframes floatStar {
  0%, 100% { transform: scale(1) rotate(0deg); opacity: 0.5; }
  50% { transform: scale(1.3) rotate(180deg); opacity: 0.9; }
}

/* 内容区域 */
.content-wrapper {
  position: relative;
  z-index: 2;
  max-width: 1000px;
  margin: 0 auto;
}

.page-title {
  color: #ff5599;
  text-align: center;
  margin-bottom: 40px;
  font-size: 32px;
  font-weight: 800;
  text-shadow: 2px 2px 0px rgba(255, 255, 255, 0.8);
  animation: titlePulse 2s infinite ease-in-out;
}
@keyframes titlePulse {
  0%, 100% { transform: scale(1); }
  50% { transform: scale(1.05); }
}

.title-icon { margin: 0 10px; font-size: 28px; }

.sensitive-alert {
  margin-bottom: 24px;
  border-radius: 12px;
}

/* 定位工具沿用配置页的粉色玻璃表面，搜索结果独立浮在卡片上方。 */
.config-container {
  --locator-surface: rgba(255, 250, 253, 0.96);
  --locator-border: #f1c8da;
  --locator-text: #794664;
  --locator-muted: #79586c;
  --locator-accent: #bb437b;
  --locator-hover: #ffeaf4;
  --locator-outline: rgba(217, 76, 140, 0.52);
  --locator-shadow: 0 8px 22px rgba(153, 69, 113, 0.13);
}
.config-locator {
  position: relative;
  z-index: 3;
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 16px;
}
.config-anchors {
  display: flex;
  flex: 1;
  gap: 5px;
  min-width: 0;
  overflow-x: auto;
  padding: 3px 2px;
  scrollbar-width: thin;
}
.config-anchors button {
  white-space: nowrap;
  padding: 3px 8px;
  font-size: 12px;
  border: 1px solid var(--locator-border);
  border-radius: 999px;
  background: var(--locator-surface);
  color: var(--locator-text);
  cursor: pointer;
}
.config-search { position: relative; flex: 0 0 clamp(126px, 23%, 210px); min-width: 0; }
.config-search :deep(.ant-input-affix-wrapper) {
  border-radius: 999px;
  padding-inline: 8px;
  border-color: var(--locator-border);
  background: var(--locator-surface);
  color: var(--locator-muted);
}
.config-search :deep(.ant-input) { color: var(--locator-text); background: transparent; }
.config-search :deep(.ant-input::placeholder),
.config-search :deep(.ant-input-clear-icon) { color: var(--locator-muted); }
.config-search-results,
.config-dirty-bar {
  border: 1px solid var(--locator-border);
  background: var(--locator-surface);
  color: var(--locator-text);
  box-shadow: var(--locator-shadow);
  backdrop-filter: blur(16px);
}
.config-search-results {
  position: absolute;
  inset: calc(100% + 6px) 0 auto auto;
  width: min(320px, calc(100vw - 32px));
  max-height: 240px;
  overflow: auto;
  border-radius: 12px;
  padding: 4px;
}
.config-search-results button {
  display: grid;
  width: 100%;
  text-align: left;
  padding: 5px 8px;
  border: none;
  border-radius: 7px;
  background: transparent;
  color: inherit;
  cursor: pointer;
}
.config-anchors button:is(:hover, :focus-visible),
.config-search-results button:is(:hover, :focus-visible) {
  background: var(--locator-hover);
  color: var(--locator-accent);
}
.config-search-results small,
.config-search-results p { color: var(--locator-muted); }
.config-search-results p { margin: 0; padding: 6px 8px; }
.config-load-error { margin-bottom: 16px; border-radius: 12px; }

/* 零高度停靠区不改变原保存区布局。 */
.config-dirty-dock { position: sticky; bottom: max(84px, calc(env(safe-area-inset-bottom) + 76px)); height: 0; z-index: 4; pointer-events: none; }
.config-dirty-bar {
  position: absolute;
  bottom: 0;
  right: 0;
  display: flex;
  align-items: center;
  gap: 5px;
  padding: 3px 6px 3px 10px;
  border-radius: 999px;
  font-size: 12px;
  white-space: nowrap;
  pointer-events: auto;
}
.config-dirty-bar :deep(.ant-btn-link) { color: var(--locator-accent); }

/* 卡片样式 */
.config-card {
  border-radius: 20px !important;
  border: 2px solid rgba(255, 255, 255, 0.8) !important;
  box-shadow: 0 10px 30px rgba(255, 182, 193, 0.3) !important;
  background: rgba(255, 255, 255, 0.75) !important;
  backdrop-filter: blur(12px);
  margin-bottom: 24px;
  transition: transform 0.3s ease, box-shadow 0.3s ease;
}

.config-card:hover {
  transform: translateY(-5px);
  box-shadow: 0 15px 40px rgba(255, 105, 180, 0.25) !important;
  border-color: #ffb6c1 !important;
}

:deep(.ant-card-head) {
  border-bottom: 1px solid rgba(255, 105, 180, 0.1) !important;
  font-size: 18px;
  color: #ff66aa;
  font-weight: bold;
}

:deep(.ant-card-body) {
  padding: 24px;
}

/* 输入框增强 */
.enhanced-input, .enhanced-textarea, .enhanced-select :deep(.ant-select-selector) {
  border-radius: 12px !important;
  border: 1px solid #ffd1dc !important;
  background: rgba(255, 255, 255, 0.9) !important;
  box-shadow: inset 0 2px 4px rgba(0,0,0,0.02);
  transition: all 0.3s;
}

.enhanced-input:hover, .enhanced-input:focus,
.enhanced-textarea:hover, .enhanced-textarea:focus,
.enhanced-select:hover :deep(.ant-select-selector) {
  border-color: #ff88bb !important;
  box-shadow: 0 0 0 3px rgba(255, 136, 187, 0.2) !important;
}

.input-icon { margin-right: 8px; font-size: 16px; }

/* 帮助文本 */
.help-text {
  font-size: 12px;
  color: #ff88aa;
  margin-top: 6px;
  margin-left: 4px;
}

/* 动态列表 */
.dynamic-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

/* QQBot“我的”菜单在桌面端横向编辑，窄屏时自动改为上下排列。 */
.qqbot-custom-menu-editor {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.qqbot-custom-menu-row {
  display: grid;
  grid-template-columns: minmax(140px, 0.8fr) minmax(220px, 1.2fr) auto;
  gap: 10px;
  align-items: center;
}
.list-item-wrapper {
  display: flex;
  gap: 10px;
  align-items: center;
}
.icon-btn {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
}
.add-btn {
  border-radius: 12px;
  border-style: dashed;
  border-color: #ff99cc;
  color: #ff66aa;
}
.add-btn:hover {
  border-color: #ff3388;
  color: #ff3388;
}

/* 增强Checkbox */
.enhanced-checkbox {
  font-size: 15px;
  color: #555;
  transition: color 0.3s;
  padding: 8px 0;
}
.enhanced-checkbox:hover {
  color: #ff5599;
}
:deep(.ant-checkbox-inner) {
  border-radius: 6px;
  border-color: #ff99cc;
}
:deep(.ant-checkbox-checked .ant-checkbox-inner) {
  background-color: #ff66aa;
  border-color: #ff66aa;
}

/* 开关网格 */
.switch-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  gap: 12px;
}

/* 开机启动采用“方式 + 目标”两段式布局，桌面端便于横向扫描。 */
.auto-start-wrapper {
  grid-column: 1 / -1;
  width: 100%;
}

.auto-start-editor {
  display: grid;
  grid-template-columns: minmax(180px, 0.7fr) minmax(280px, 1.3fr);
  gap: 16px;
  width: 100%;
  padding: 14px 16px;
  border: 1px solid rgba(255, 153, 204, 0.45);
  border-radius: 12px;
  background: rgba(255, 248, 252, 0.72);
}

.auto-start-field {
  min-width: 0;
  margin-bottom: 0;
}

.auto-start-field :deep(.ant-select) {
  width: 100%;
}

/* 特殊高亮盒子 */
.highlight-box {
  margin: 16px 0;
  padding: 16px;
  border: 2px dashed #ff99cc;
  border-radius: 16px;
  background: rgba(255, 240, 245, 0.5);
  text-align: center;
}

/* 提交按钮 */
.submit-section {
  text-align: center;
  margin-top: 40px;
  margin-bottom: 40px;
}
.submit-btn {
  background: linear-gradient(90deg, #ff88bb, #ff6699);
  border: none;
  height: 56px;
  padding: 0 50px;
  font-size: 18px;
  border-radius: 28px;
  box-shadow: 0 10px 25px rgba(255, 102, 153, 0.4);
  transition: all 0.3s;
}
.submit-btn:hover {
  transform: translateY(-3px) scale(1.02);
  box-shadow: 0 15px 35px rgba(255, 102, 153, 0.5);
  background: linear-gradient(90deg, #ff77aa, #ff5588);
}

/* 淡入动画 */
.fade-in-section {
  animation: fadeIn 0.4s ease-out;
  margin-top: 10px;
}

.obs-connection-tools {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  margin-top: 2px;
}
.obs-test-result {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  color: #555;
  font-size: 12px;
}
.obs-directory-alert {
  margin-top: 12px;
}
@keyframes fadeIn {
  from { opacity: 0; transform: translateY(-5px); }
  to { opacity: 1; transform: translateY(0); }
}

/* 响应式调整 */
@media (max-width: 768px) {
  .config-container { padding: 20px 10px; }
  .config-card { padding: 0; }
  :deep(.ant-card-body) { padding: 16px; }
  .page-title { font-size: 24px; }
  .submit-btn { width: 100%; }
  .obs-connection-tools { align-items: stretch; flex-direction: column; }
  .auto-start-editor { grid-template-columns: minmax(0, 1fr); padding: 12px; }
  .qqbot-custom-menu-row { grid-template-columns: minmax(0, 1fr) auto; }
  .qqbot-custom-menu-row .enhanced-input:nth-child(2) { grid-column: 1 / -1; grid-row: 2; }
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.config-container) {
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
html[data-theme="dark"] .config-container { background: var(--abgi-bg-gradient) !important; color: var(--abgi-text) !important; }
html[data-theme="dark"] .config-container .floating-elements { visibility: hidden; }
html[data-theme="dark"] .config-container .page-title { color: var(--abgi-text); text-shadow: none; }
html[data-theme="dark"] .config-container .config-card,
html[data-theme="dark"] .config-container .config-card:hover {
  background: var(--abgi-surface) !important;
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] .config-container .config-card:hover { border-color: var(--abgi-field-border) !important; }
html[data-theme="dark"] .config-container .config-card .ant-card-head {
  border-bottom-color: var(--abgi-separator) !important;
  color: var(--abgi-text);
}
/* Apple 主题：字段使用深灰输入底，悬停与聚焦通过冷蓝边框反馈。 */
html[data-theme="dark"] .config-container :is(.enhanced-input, .enhanced-textarea),
html[data-theme="dark"] .config-container .enhanced-select .ant-select-selector {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text);
  box-shadow: none;
}
html[data-theme="dark"] .config-container :is(.enhanced-input, .enhanced-textarea):is(:hover, :focus, :focus-within),
html[data-theme="dark"] .config-container .enhanced-select:is(:hover, :focus-within) .ant-select-selector {
  border-color: var(--abgi-accent) !important;
  box-shadow: 0 0 0 2px var(--abgi-accent-soft) !important;
}
html[data-theme="dark"] .config-container .enhanced-input :is(input, textarea),
html[data-theme="dark"] .config-container .enhanced-checkbox,
html[data-theme="dark"] .config-container .enhanced-checkbox:hover,
html[data-theme="dark"] .config-container .switch-item > span[style*="color"] {
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .config-container :is(.help-text, .obs-test-result) { color: var(--abgi-text-secondary); }
/* Apple 主题：辅助配置区使用次级表面，勾选状态与新增入口使用蓝色强调。 */
html[data-theme="dark"] .config-container :is(.auto-start-editor, .highlight-box, .add-btn) {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
  color: var(--abgi-text);
}
html[data-theme="dark"] .config-container .add-btn:hover { background: var(--abgi-surface-hover); border-color: var(--abgi-accent); color: var(--abgi-accent-text); }
html[data-theme="dark"] .config-container .ant-checkbox-inner { background: var(--abgi-field); border-color: var(--abgi-field-border); }
html[data-theme="dark"] .config-container .ant-checkbox-checked .ant-checkbox-inner { background: var(--abgi-accent); border-color: var(--abgi-accent); }
/* Apple 主题：保存按钮沿用原有位置与反馈，以系统蓝替换粉色渐变。 */
html[data-theme="dark"] .config-container .submit-btn {
  background: var(--abgi-accent);
  color: var(--abgi-text);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .config-container .submit-btn:hover {
  background: var(--abgi-accent);
  color: var(--abgi-text);
  box-shadow: 0 0 0 2px var(--abgi-accent-soft), var(--abgi-shadow);
}

/* 新增控件使用同一套 Apple 深色玻璃变量。 */
html[data-theme="dark"] .config-container {
  --locator-surface: var(--abgi-surface);
  --locator-border: var(--abgi-field-border);
  --locator-text: var(--abgi-text);
  --locator-muted: var(--abgi-text-secondary);
  --locator-accent: var(--abgi-accent-text);
  --locator-hover: var(--abgi-surface-hover);
  --locator-outline: rgba(96, 165, 250, 0.64);
  --locator-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .config-container .config-load-error {
  background: var(--abgi-surface);
  border-color: var(--abgi-danger);
}
html[data-theme="dark"] .config-container .config-load-error :is(.ant-alert-message, .ant-alert-description) { color: var(--abgi-text); }
.config-container .config-locate-highlight {
  outline: 2px solid var(--locator-outline);
  outline-offset: 3px;
  border-radius: 8px;
  animation: config-locate-fade 2.2s ease-out both;
}
@keyframes config-locate-fade {
  0%, 62% { outline-color: var(--locator-outline); }
  100% { outline-color: transparent; }
}
</style>
