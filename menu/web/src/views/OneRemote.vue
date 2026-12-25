<template>
  <a-config-provider :theme="pageTheme">
  <main class="rdp-page">
    <div class="page-shell">
    <header class="page-header">
      <div class="header-main">
        <a-button class="back-button" aria-label="返回首页" @click="returnHome">
          <template #icon><ArrowLeftOutlined /></template>
        </a-button>
        <div class="page-heading">
          <span class="eyebrow">ONE REMOTE</span>
          <h1>远程桌面</h1>
          <p>管理账户与连接，在桌面墙里照看每一个会话。</p>
        </div>
      </div>
      <div class="header-actions">
        <a-button v-if="embeddedAvailable" type="primary" @click="openRemoteConsole(router)">
          <template #icon><AppstoreOutlined /></template>
          网页桌面墙
        </a-button>
        <a-button v-if="embeddedAvailable && statusData.localWindowActions" :loading="nativeWallLoading" @click="openNativeWall()">
          <template #icon><DesktopOutlined /></template>
          本机桌面墙
        </a-button>
        <a-button :loading="refreshLoading" aria-label="刷新账户和会话状态" @click="loadAll()">
          <template #icon><ReloadOutlined /></template>
          刷新
        </a-button>
      </div>
    </header>

    <section class="overview" aria-label="远程桌面状态概览">
      <div class="overview-item">
        <span class="metric-label">连接服务</span>
        <strong :class="['metric-value', { 'is-online': statusKnown && statusData.reachable && embeddedAvailable }]">
          <span class="status-dot" aria-hidden="true"></span>{{ serviceStatusLabel }}
        </strong>
        <span class="metric-detail">{{ statusKnown && embeddedAvailable ? `${statusData.localHost}:${statusData.localPort}` : '本机 RDP 服务' }}</span>
      </div>
      <div class="overview-item">
        <span class="metric-label">已连接 / 账户</span>
        <strong class="metric-value metric-number">{{ statusKnown ? connectedCount : '—' }} <span>/ {{ profilesLoaded ? profiles.length : '—' }}</span></strong>
        <span class="metric-detail">后台会话与查看画面独立管理</span>
      </div>
      <div class="overview-item">
        <span class="metric-label">需要关注</span>
        <strong :class="['metric-value metric-number', { 'is-warning': statusKnown && attentionCount > 0 }]">{{ statusKnown ? attentionCount : '—' }} <span>个账户</span></strong>
        <span class="metric-detail">{{ statusKnown ? (attentionCount ? '连接失败、重连或程序异常' : '暂无连接或程序异常') : '正在获取会话状态' }}</span>
      </div>
      <div class="overview-item performance-metric">
        <span class="metric-label">主机负载</span>
        <div class="performance-values">
          <span><b>{{ performanceData.CPUUsage }}</b><small>CPU</small></span>
          <span><b>{{ performanceData.MemoryUsage }}</b><small>内存</small></span>
          <span><b>{{ performanceData.GPUUsage }}</b><small>GPU</small></span>
        </div>
      </div>
    </section>

    <a-alert
      v-if="loadError"
      type="warning"
      show-icon
      class="page-alert"
      :message="loadError"
      description="已保留上次加载的账户。点击刷新后重试；未知状态不会显示为已连接。"
    />
    <a-alert
      v-if="statusKnown && embeddedAvailable && !statusData.reachable"
      type="warning"
      show-icon
      class="page-alert"
      :message="`本机 RDP 端口 ${statusData.localPort} 当前不可连接`"
      :description="statusData.reachabilityError || undefined"
    />
    <a-alert
      v-if="statusKnown && circuitOpenCount > 0"
      type="warning"
      show-icon
      class="page-alert"
      :message="`${circuitOpenCount} 个档案的重连已熔断`"
      description="达到最大重连次数后已释放桌面资源，需要手动重新启动。"
    />
    <a-alert v-if="statusKnown && statusData.concurrentSessions?.singleSessionPerUser === false" type="info" show-icon class="page-alert" message="建议开启单用户单会话策略以允许掉线直接接管原会话" />
    <a-alert
      v-if="statusKnown && statusData.commonStartup?.items?.length > 0 && profiles.some((item) => item.disableMachineStartup)"
      type="info"
      show-icon
      class="page-alert"
      :message="commonStartupNotice"
    />

    <a-tabs v-model:activeKey="activeSection" class="management-tabs" aria-label="远程桌面管理分类">
      <a-tab-pane key="profiles">
        <template #tab><span class="tab-label"><DesktopOutlined />账户档案<span class="tab-count">{{ profilesLoaded ? profiles.length : '—' }}</span></span></template>
        <section class="account-section" aria-label="账户档案">
          <div class="section-header">
            <div>
              <h2>你的远程账户</h2>
              <p class="section-subtitle">选择账户连接桌面。需要挂机时，可在档案里设置连接后运行的预定程序。</p>
            </div>
            <a-button v-if="embeddedAvailable" type="primary" @click="openCreateProfile">
              <template #icon><PlusOutlined /></template>新建档案
            </a-button>
          </div>
          <a-alert v-if="statusData.windowPreferenceError" class="page-alert" type="warning" show-icon :message="statusData.windowPreferenceError" />
          <div v-if="embeddedAvailable && profiles.length" class="profile-toolbar">
            <a-input v-model:value="profileSearch" allow-clear class="profile-search" placeholder="搜索名称、账户或域" aria-label="搜索账户档案">
              <template #prefix><SearchOutlined /></template>
            </a-input>
            <div class="profile-filters">
              <a-select v-model:value="profileFilter" :options="profileFilterOptions" aria-label="按连接状态筛选账户" />
              <a-select v-model:value="backendFilter" :options="backendFilterOptions" aria-label="按查看方式筛选账户" />
              <span class="result-count" role="status">{{ filteredProfiles.length }} / {{ profiles.length }} 个账户</span>
            </div>
          </div>
          <a-spin :spinning="profilesLoading || (!configLoaded && refreshLoading)" tip="正在读取账户">
            <div v-if="!configLoaded || (rdpFeatureEnabled && !statusLoaded && !profiles.length)" class="empty-state">
              <div class="empty-icon"><CloudServerOutlined /></div>
              <h3>{{ refreshLoading ? '正在获取主机状态' : '暂时无法读取主机状态' }}</h3>
              <p>连接服务返回状态后，账户和可用操作会显示在这里。</p>
              <a-button v-if="!refreshLoading" @click="loadAll()">重新加载</a-button>
            </div>
            <div v-else-if="!embeddedAvailable" class="empty-state">
              <div class="empty-icon"><DesktopOutlined /></div>
              <h3>{{ rdpFeatureEnabled ? '当前使用外部 1Remote' : '开始使用远程桌面' }}</h3>
              <p>{{ rdpFeatureEnabled ? '可以在「外部 1Remote」中启动已有档案；内置账户需要启用 embedded 模式。' : '开启内置 RDP 后，即可添加 Windows 账户并在桌面墙集中查看。' }}</p>
              <div class="empty-actions">
                <a-button type="primary" @click="showSetupGuide">查看配置指南</a-button>
                <a-button @click="activeSection = 'external'">打开外部 1Remote</a-button>
              </div>
            </div>
            <div v-else-if="!profiles.length" class="empty-state">
              <div class="empty-icon"><DesktopOutlined /></div>
              <h3>{{ profilesLoaded ? '添加你的第一个远程账户' : '账户档案尚未加载' }}</h3>
              <p>{{ profilesLoaded ? '使用 Windows 账户创建档案，连接后即可加入网页或本机桌面墙。' : '请刷新重试，已保存的档案不会被此状态改变。' }}</p>
              <a-button v-if="profilesLoaded" type="primary" @click="openCreateProfile"><template #icon><PlusOutlined /></template>新建档案</a-button>
              <a-button v-else @click="loadAll()">重新加载</a-button>
            </div>
            <div v-else-if="!filteredProfiles.length" class="empty-state compact-empty">
              <div class="empty-icon"><SearchOutlined /></div>
              <h3>没有找到符合条件的账户</h3>
              <p>试试其他名称，或清除当前筛选条件。</p>
              <a-button @click="clearProfileFilters">清除筛选</a-button>
            </div>
            <div v-else class="profile-grid">
              <article v-for="record in filteredProfiles" :key="record.id" class="profile-card" :aria-label="`${record.name} 账户档案`" :aria-busy="isAnyProfileBusy(record.id)">
                <div class="profile-heading">
                  <div class="profile-avatar" :class="{ 'native-avatar': nativeView(record) }"><DesktopOutlined /></div>
                  <div class="profile-identity">
                    <h3 :title="record.name">{{ record.name }}</h3>
                    <p :title="formatAccount(record)">{{ formatAccount(record) }}</p>
                  </div>
                  <span :class="['connection-badge', profileStateClass(record)]">
                    <span class="status-dot" aria-hidden="true"></span>{{ profileStateLabel(record) }}
                  </span>
                </div>
                <dl class="profile-facts">
                  <div><dt>分辨率</dt><dd>{{ record.width }} × {{ record.height }}</dd></div>
                  <div>
                    <dt>查看方式</dt>
                    <dd>
                      <a-select v-if="statusData.localWindowActions"
                        size="small"
                        :aria-label="`${record.name} 的桌面查看方式`"
                        :value="nativeView(record) ? 'native' : 'web'"
                        :disabled="!statusKnown || isDesired(record) || isAnyProfileBusy(record.id)"
                        :title="isDesired(record) ? '停止连接后可切换查看方式' : undefined"
                        :loading="isProfileBusy(record.id, 'preference')"
                        :options="desktopOptions"
                        @change="(backend) => changeWindowPreference(record, backend)"
                      />
                      <span v-else>{{ nativeView(record) ? '本机桌面墙' : '网页桌面墙' }}</span>
                    </dd>
                  </div>
                  <div>
                    <dt>随 ABGI 连接</dt>
                    <dd><a-switch size="small" :aria-label="`${record.name} 随 ABGI 启动时自动连接`" :checked="record.autoStart" :loading="isProfileBusy(record.id, 'autoStart')" :disabled="isAnyProfileBusy(record.id)" @change="(checked) => updateAutoStart(record, checked)" /><span>{{ record.autoStart ? '开启' : '关闭' }}</span></dd>
                  </div>
                  <div><dt>Windows 登录列表</dt><dd>{{ record.hideFromLogin ? '已隐藏' : '可见' }}</dd></div>
                  <div><dt>系统级开机自启</dt><dd>{{ record.disableMachineStartup ? '已屏蔽' : '默认' }}</dd></div>
                </dl>
                <div class="profile-programs">
                  <span><PlaySquareOutlined />预定程序 <b>{{ record.sessionActionIds?.length || 0 }}</b></span>
                  <span v-if="record.autoRunSessionActions && record.sessionActionIds?.length" class="auto-run-badge" title="首次连接和重连成功后运行已绑定的程序">
                    <PlayCircleOutlined /> 连接后自动运行
                  </span>
                </div>
                <p v-if="statusKnown && record.managedStatus?.lastError" class="card-notice is-error" :title="record.managedStatus.lastError">{{ record.managedStatus.lastError }}</p>
                <!-- 失败详情仅在失败或熔断时展示，自动重连期间不闪烁报错；会话 ID 必须为正数。 -->
                <div v-if="statusKnown && record.managedStatus && (record.managedStatus.state === 'failed' || record.managedStatus.circuitOpen) && (record.managedStatus.failureClass || record.managedStatus.actionRequired || record.managedStatus.circuitOpen)" class="card-notice is-error">
                  <span v-if="Number(record.managedStatus.disconnectedSessionId) > 0 || record.managedStatus.failureClass === 'max_connections'">原会话断开后仍占用连接数</span>
                  <span v-else>{{ record.managedStatus.error || record.managedStatus.lastError || '连接异常' }}</span>
                  <span v-if="Number(record.managedStatus.disconnectedSessionId) > 0">会话 ID：{{ record.managedStatus.disconnectedSessionId }}</span>
                  <a-button v-if="Number(record.managedStatus.disconnectedSessionId) > 0 || record.managedStatus.failureClass === 'max_connections' || record.managedStatus.actionRequired === 'cleanup_disconnected'" size="small" :loading="isProfileBusy(record.id, 'cleanup')" :disabled="isAnyProfileBusy(record.id)" @click="cleanupDisconnected(record)">清理断开会话并重连</a-button>
                </div>
                <p v-if="statusKnown && !record.managedStatus?.failureClass && !record.managedStatus?.actionRequired && !record.managedStatus?.circuitOpen && record.managedStatus?.sessionActionError" class="card-notice is-error" :title="record.managedStatus.sessionActionError">预定程序：{{ record.managedStatus.sessionActionError }}</p>
                <p v-else-if="statusKnown && !record.managedStatus?.failureClass && !record.managedStatus?.actionRequired && !record.managedStatus?.circuitOpen && record.managedStatus?.windowFallback && isDesired(record)" class="card-notice" :title="record.managedStatus.windowFallback">本次连接已回退为网页查看</p>
                <p v-else-if="nativeView(record) && !statusData.localWindowActions" class="card-notice">在 ABGI 主机上打开本机桌面墙查看</p>
                <div class="card-actions" :class="{ 'with-extra-actions': canRefreshPicture(record) || hasBoundBGI(record) }">
                  <a-button v-if="statusKnown && record.managedStatus?.state === 'connected'" type="primary" :disabled="isAnyProfileBusy(record.id) || (nativeView(record) && !statusData.localWindowActions)" :loading="isProfileBusy(record.id, 'window')" :aria-label="`在${nativeView(record) ? '本机' : '网页'}桌面墙查看 ${record.name}`" @click="openDesktop(record)">
                    <template #icon><DesktopOutlined /></template>{{ nativeView(record) ? '本机查看' : '网页查看' }}
                  </a-button>
                  <a-button v-else type="primary" :disabled="!statusKnown || isDesired(record) || isAnyProfileBusy(record.id)" :loading="isProfileBusy(record.id, 'start')" :aria-label="`启动 ${record.name} 的连接`" @click="startProfile(record)">
                    <template #icon><PlayCircleOutlined /></template>{{ statusKnown && isDesired(record) ? '连接中' : '启动连接' }}
                  </a-button>
                  <a-button v-if="canRefreshPicture(record)" :disabled="isAnyProfileBusy(record.id)"
                    title="在网页桌面墙刷新此账户的画面" :aria-label="`刷新画面（${record.name}）`"
                    @click="openRemoteConsole(router, record.id, { refresh: true })">
                    <template #icon><ReloadOutlined /></template>刷新画面
                  </a-button>
                  <a-button :aria-label="`${record.name} 的预定程序`" @click="openSessionActions(record)">预定程序</a-button>
                  <a-button v-if="embeddedAvailable && hasBoundBGI(record)" :disabled="!statusKnown || isAnyProfileBusy(record.id)"
                    :aria-label="`为 ${record.name} 运行 BGI`" @click="openSessionActions(record, true)">
                    <template #icon><ThunderboltOutlined /></template>运行 BGI
                  </a-button>
                  <a-dropdown :trigger="['click']" placement="bottomRight">
                    <a-button :loading="isMenuActionBusy(record.id)" :aria-label="`${record.name} 的更多操作`">更多<DownOutlined /></a-button>
                    <template #overlay>
                      <a-menu :aria-label="`${record.name} 的操作菜单`" @click="({ key }) => handleProfileMenu(record, key)">
                        <a-menu-item-group title="账户与连接">
                          <a-menu-item key="edit" :disabled="isAnyProfileBusy(record.id)"><EditOutlined />编辑档案</a-menu-item>
                          <a-menu-item key="restart" danger :disabled="!canRestartConnection(record)"><ReloadOutlined />重启 RDP 连接</a-menu-item>
                          <a-menu-item key="stop" :disabled="!statusKnown || !isDesired(record) || isAnyProfileBusy(record.id)"><StopOutlined />停止连接</a-menu-item>
                          <a-menu-item key="passwordNeverExpires" :disabled="isAnyProfileBusy(record.id)"><KeyOutlined />密码永不过期</a-menu-item>
                        </a-menu-item-group>
                        <a-menu-item key="logoff" danger :disabled="isAnyProfileBusy(record.id)"><LogoutOutlined />注销 Windows 会话</a-menu-item>
                        <a-menu-item key="delete" danger :disabled="isAnyProfileBusy(record.id)"><DeleteOutlined />删除档案</a-menu-item>
                      </a-menu>
                    </template>
                  </a-dropdown>
                </div>
              </article>
            </div>
          </a-spin>
          <div v-if="embeddedAvailable" class="account-footer"><SafetyCertificateOutlined />账户密码由当前 Windows 用户的 DPAPI 保护<span>关闭桌面墙画面不会停止后台会话。</span><span>本机桌面墙接管会话后默认开启「自动游戏鼠标」：在原神等 3D 游戏转视角时自动锁定光标并转发相对位移；打开菜单、按 <code>Alt</code> 呼出光标或切换窗口时自动释放。随时可按 <code>Ctrl+Alt+M</code> 手动切换或强制退出。</span></div>
        </section>
      </a-tab-pane>
      <a-tab-pane key="sessions">
        <template #tab><span class="tab-label"><TeamOutlined />Windows 会话<span class="tab-count">{{ sessionsLoaded ? sessions.length : '—' }}</span></span></template>
        <section class="workspace-panel" aria-label="Windows 会话">
          <div class="section-header">
            <div><h2>Windows 会话</h2><p class="section-subtitle">主机上的会话状态。注销会结束该会话及其中的程序。</p></div>
            <a-input v-model:value="sessionSearch" allow-clear placeholder="搜索用户、会话名或 ID" aria-label="搜索 Windows 会话" class="session-search"><template #prefix><SearchOutlined /></template></a-input>
          </div>
          <a-spin :spinning="sessionsLoading">
            <div v-if="!filteredSessions.length" class="empty-state compact-empty">
              <div class="empty-icon"><TeamOutlined /></div>
              <h3>{{ sessionSearch ? '没有匹配的 Windows 会话' : sessionsLoaded ? '暂无 Windows 会话' : '会话列表尚未加载' }}</h3>
              <p>{{ sessionSearch ? '尝试其他用户名、会话名或 ID。' : sessionsLoaded ? 'Windows 会话建立后会显示在这里。' : '点击刷新，重新读取主机会话列表。' }}</p>
            </div>
            <template v-else>
              <div class="session-list-header" aria-hidden="true"><span>账户 / 会话</span><span>会话 ID</span><span>状态</span><span>操作</span></div>
              <ul class="session-list">
                <li v-for="session in pagedSessions" :key="session.ID">
                  <div class="session-identity"><span class="session-avatar"><UserOutlined /></span><div><strong>{{ session.Username || '系统会话' }}</strong><small>{{ session.SessionName || '未命名会话' }}</small></div></div>
                  <span class="session-id"><small>ID</small>{{ session.ID }}</span>
                  <span><a-tag :color="windowsStateColor(session.State)">{{ session.State || '未知' }}</a-tag></span>
                  <a-button type="text" danger :disabled="!session.Username" :aria-label="`注销 ${session.Username || '系统'} 的 Windows 会话 ${session.ID}`" @click="confirmLogoffSession(session)"><template #icon><LogoutOutlined /></template>注销</a-button>
                </li>
              </ul>
              <a-pagination v-model:current="sessionPage" :page-size="10" :total="filteredSessions.length" :show-size-changer="false" hide-on-single-page class="session-pagination" />
            </template>
          </a-spin>
        </section>
      </a-tab-pane>
      <a-tab-pane key="external">
        <template #tab><span class="tab-label"><ExportOutlined />外部 1Remote</span></template>
        <section class="workspace-panel external-panel" aria-label="外部 1Remote 启动器">
          <div class="external-icon"><ExportOutlined /></div>
          <div class="external-content">
            <h2>继续使用已有的 1Remote 档案</h2>
            <p class="section-subtitle">填写外部 1Remote 中的档案名称或用户名，交由已配置的启动器打开。</p>
            <form class="launcher-row" @submit.prevent="startExternal">
              <a-input v-model:value="externalLauncher" allow-clear placeholder="档案名称或用户名" aria-label="外部 1Remote 档案名称或用户名" />
              <a-button html-type="submit" type="primary" :loading="externalStartLoading"><template #icon><PlayCircleOutlined /></template>启动 1Remote</a-button>
            </form>
            <p class="field-note">外部档案的连接与画面由 1Remote 管理。</p>
          </div>
        </section>
      </a-tab-pane>
    </a-tabs>

    <a-collapse v-model:activeKey="detailActiveKeys" class="support-panels" :bordered="false">
      <a-collapse-panel v-if="embeddedAvailable" key="host">
        <template #header><span class="support-title"><SafetyCertificateOutlined />主机与连接详情<span>资源配额、主用户保护、防火墙</span></span></template>
        <div class="host-details">
          <div><h3>资源配额</h3><strong>{{ statusKnown ? resourceUsageText : '状态未知' }}</strong><p>桌面上限 {{ statusData.resources?.maxDesktopWidth || 3840 }} × {{ statusData.resources?.maxDesktopHeight || 2160 }}</p></div>
          <div><h3>主用户保护</h3><strong>{{ statusKnown ? `${protectedAccountCount} 个身份` : '状态未知' }}</strong><p>{{ statusKnown ? protectedAccountText : '请刷新主机状态' }}</p></div>
          <div><h3>防火墙</h3><strong>沿用 Windows 规则</strong><p>ABGI 不接管现有 RDP 防火墙规则。</p></div>
        </div>
      </a-collapse-panel>
      <a-collapse-panel key="guide">
        <template #header><span id="rdp-setup-guide" class="support-title"><QuestionCircleOutlined />配置指南与常见问题<span>第一次连接？从这里开始</span></span></template>
        <ol class="setup-steps">
          <li><h3>准备 Windows 账户</h3><p>为每个桌面准备独立的账户和密码，并允许该账户远程登录。Windows Hello PIN 不能代替账户密码。</p></li>
          <li><h3>开启 Windows 远程桌面</h3><p>在「设置 → 系统 → 远程桌面」中开启服务。主机需支持 RDP；普通客户端的并发能力取决于 Windows 版本和多会话环境。</p></li>
          <li><h3>开启 ABGI 内置 RDP</h3><p>在 <code>abgiUser.yaml</code> 的 <code>sys_config</code> 下设置 <code>rdp_enabled: true</code>，在 <code>main.json</code> 中将 <code>OneRemote.Mode</code> 设为 <code>embedded</code>，保留其他配置后重启 ABGI。</p></li>
          <li><h3>连接与查看</h3><p>新建档案后点击「启动连接」，然后打开对应的桌面墙。每次连接成功都会执行档案中启用的自动运行任务。配置了自动连接的档案会在 ABGI 启动后自动连接。关闭画面后，后台会话继续运行。</p></li>
        </ol>
        <div class="guide-troubleshooting">
          <div><h3>连接失败</h3><p>检查 TermService、RDP 端口与账户密码。连接地址以主机详情为准，浏览器的 Web 端口不是 RDP 端口。</p></div>
          <div><h3>网页与本机桌面墙</h3><p>网页模式可在浏览器查看；本机模式在 ABGI 主机显示。先停止连接，再切换查看方式。</p></div>
          <div><h3>程序与管理员验证</h3><p>「预定程序」使用已启用的程序模板，修改绑定或开启自动运行时可能需要再次验证 ABGI 管理员身份。基础 RDP 连接不需要开启 <code>session_actions_enabled</code>。</p></div>
          <div><h3>观看与挂机</h3><p>没有查看者时可降低本地画面处理开销。需要结束 Windows 会话时，请使用「注销」；注销会关闭该会话中的程序。</p></div>
        </div>
      </a-collapse-panel>
    </a-collapse>
    </div>

    <a-modal
      v-model:open="profileModalOpen"
      :title="editingProfileId ? '编辑 RDP 档案' : '新建 RDP 档案'"
      :confirm-loading="profileSaving"
      ok-text="保存"
      cancel-text="取消"
      width="720px"
      class="profile-editor"
      @ok="saveProfile"
    >
      <p class="editor-intro">设置 Windows 登录信息、桌面偏好和连接后要运行的程序。</p>
      <a-form ref="profileFormRef" :model="profileForm" :rules="profileRules" layout="vertical">
        <a-divider orientation="left">账户与凭据</a-divider>
        <a-row :gutter="16">
          <a-col :xs="24" :md="12">
            <a-form-item label="显示名称" name="name">
              <a-input v-model:value="profileForm.name" aria-label="档案显示名称" placeholder="例如：日常任务账户" />
            </a-form-item>
          </a-col>
          <a-col :xs="24" :md="12">
            <a-form-item label="Windows 用户名" name="username">
              <a-input v-model:value="profileForm.username" aria-label="Windows 用户名" autocomplete="off" />
            </a-form-item>
          </a-col>
        </a-row>
        <a-row :gutter="16">
          <a-col :xs="24" :md="12">
            <a-form-item label="域" name="domain">
              <a-input v-model:value="profileForm.domain" aria-label="Windows 账户域" placeholder="本地账户可留空" />
            </a-form-item>
          </a-col>
          <a-col :xs="24" :md="12">
            <a-form-item label="Windows 密码" name="password">
              <a-input-password
                v-model:value="profileForm.password"
                aria-label="Windows 账户密码"
                autocomplete="new-password"
                :placeholder="editingProfileId ? '留空保留原密码' : ''"
              />
            </a-form-item>
          </a-col>
        </a-row>
        <p class="field-note">使用账户密码，而非 Windows Hello PIN。{{ editingProfileId ? '密码留空会保留原凭据。' : '凭据由当前 Windows 用户的 DPAPI 保护。' }}</p>
        <a-divider orientation="left">桌面与连接</a-divider>
        <a-row :gutter="16">
          <a-col :xs="24" :md="12">
            <a-form-item label="宽度" name="width">
              <a-input-number v-model:value="profileForm.width" aria-label="桌面宽度（像素）" :min="320" :max="3840" :precision="0" class="full-width" />
            </a-form-item>
          </a-col>
          <a-col :xs="24" :md="12">
            <a-form-item label="高度" name="height">
              <a-input-number v-model:value="profileForm.height" aria-label="桌面高度（像素）" :min="200" :max="2160" :precision="0" class="full-width" />
            </a-form-item>
          </a-col>
        </a-row>
        <a-form-item>
          <a-checkbox v-model:checked="profileForm.autoStart">ABGI 启动时自动连接</a-checkbox>
        </a-form-item>
        <a-form-item>
          <a-checkbox v-model:checked="profileForm.hideFromLogin">从 Windows 登录和切换用户列表隐藏</a-checkbox>
        </a-form-item>
        <a-form-item>
          <a-checkbox v-model:checked="profileForm.autoLogoffDisconnectedOnLimit">遇连接数上限时自动清理同用户断开会话</a-checkbox>
          <p class="field-note">仅在连接数达到上限时尝试清理；默认关闭。</p>
        </a-form-item>
        <a-form-item>
          <a-checkbox v-model:checked="profileForm.disableMachineStartup">屏蔽系统级开机自启（仅对该 RDP 账户生效）</a-checkbox>
          <p class="field-note">屏蔽该账户的机器级注册表自启项（不影响主用户），需注销并重新登录后生效；默认关闭。</p>
        </a-form-item>
        <a-divider orientation="left">连接后运行</a-divider>
        <a-form-item label="预定程序" extra="选择此账户要用的程序，包括 BetterGI 的一条龙和配置组。留空则只连接桌面。">
          <a-select
            v-model:value="profileForm.sessionActionIds"
            aria-label="绑定预定程序模板"
            mode="multiple"
            show-search
            allow-clear
            option-filter-prop="label"
            :options="sessionActionOptions"
            :loading="sessionActionLoading"
            :disabled="!sessionActionOptions.length"
            placeholder="选择已启用的程序模板（可选，最多 16 个）"
          />
          <span v-if="sessionActionNotice" class="secondary-cell" role="status">{{ sessionActionNotice }}</span>
        </a-form-item>
        <a-form-item v-if="profileForm.sessionActionIds.length" label="连接成功后自动运行"
          extra="首次连接或断线重连成功时各运行一次。关闭后，仍可从档案卡手动运行。">
          <a-switch v-model:checked="profileForm.autoRunSessionActions" aria-label="连接后自动运行预定程序" />
        </a-form-item>
        <div class="program-tools">
          <router-link :to="{ path: '/SessionActions', query: { tab: 'templates' } }" target="_blank" rel="noopener">管理预定程序（新标签页）</router-link>
          <a-button type="link" size="small" :loading="sessionActionLoading" @click="loadSessionActionCatalog(true)">刷新可选程序</a-button>
        </div>
      </a-form>
    </a-modal>
    <a-modal
      v-model:open="bindingAuthOpen"
      title="验证管理员身份"
      ok-text="验证并保存档案"
      cancel-text="取消"
      :confirm-loading="bindingAuthBusy"
      @ok="verifyBindingLogin"
      @cancel="bindingAdmin.password = ''"
    >
      <a-form layout="vertical" @finish="verifyBindingLogin">
        <a-form-item label="ABGI 管理员账号" required>
          <a-input v-model:value="bindingAdmin.username" aria-label="ABGI 管理员账号" autocomplete="username" />
        </a-form-item>
        <a-form-item label="管理员密码" required>
          <a-input-password v-model:value="bindingAdmin.password" aria-label="ABGI 管理员密码" autocomplete="current-password" />
        </a-form-item>
      </a-form>
    </a-modal>
    <OneRemotePrograms v-model:open="programsOpen" :profile="programsProfile" :bgi-only="programsBGIOnly" @started="loadAll({ silent: true })" />
  </main>
  </a-config-provider>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  AppstoreOutlined,
  ArrowLeftOutlined,
  CloudServerOutlined,
  DeleteOutlined,
  DesktopOutlined,
  DownOutlined,
  EditOutlined,
  ExportOutlined,
  KeyOutlined,
  LogoutOutlined,
  PlayCircleOutlined,
  PlaySquareOutlined,
  PlusOutlined,
  QuestionCircleOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
  SearchOutlined,
  StopOutlined,
  TeamOutlined,
  ThunderboltOutlined,
  UserOutlined
} from '@ant-design/icons-vue'
import { useRouter } from 'vue-router'
import { apiMethods } from '@/utils/api'
import { openRemoteConsole, usesNativeDesktop } from '@/utils/openRemoteDesktop'
import OneRemotePrograms from '@/components/oneRemote/OneRemotePrograms.vue'
import { programLabel, useSessionPrograms } from '@/composables/useSessionPrograms'

const router = useRouter()
const pageTheme = {
  token: {
    colorPrimary: '#3564df',
    colorText: '#202d43',
    colorTextSecondary: '#637188',
    colorBorder: '#dce3ed',
    colorBgContainer: '#ffffff',
    borderRadius: 8,
    controlHeight: 36,
    fontFamily: '"Segoe UI", "Microsoft YaHei", sans-serif'
  }
}
const profiles = ref([])
const sessions = ref([])
const rdpFeatureEnabled = ref(false)
const configLoaded = ref(false)
const statusLoaded = ref(false)
const statusStale = ref(false)
const profilesLoaded = ref(false)
const sessionsLoaded = ref(false)
const loadError = ref('')
const activeSection = ref('profiles')
const detailActiveKeys = ref([])
const profileSearch = ref('')
const profileFilter = ref('all')
const backendFilter = ref('all')
const sessionPage = ref(1)
const nativeWallLoading = ref(false)
const programsOpen = ref(false)
const programsProfileId = ref('')
const programsProfile = computed(() => profiles.value.find(profile => profile.id === programsProfileId.value))
const statusData = ref({
  mode: 'embedded',
  localHost: '127.0.0.2',
  localPort: 3389,
  reachable: false,
  managedSessions: [],
  concurrentSessions: { enforced: false, supported: false, provider: 'unknown', reason: '', singleSessionPerUser: undefined },
  firewall: { enforced: false, compliant: false, allowedRemoteAddresses: [] },
  protected: { accounts: [], error: '' },
  resources: {},
  commonStartup: { path: '', items: [] }
})
const performanceData = ref({ CPUUsage: '-', MemoryUsage: '-', GPUUsage: '-' })
const profilesLoading = ref(false)
const sessionsLoading = ref(false)
const statusLoading = ref(false)
const performanceLoading = ref(false)
const refreshInFlight = ref(false)
const profileModalOpen = ref(false)
const profileSaving = ref(false)
const profileFormRef = ref()
const editingProfile = ref(null)
const editingProfileId = computed(() => editingProfile.value?.id || '')
const { catalog: sessionActionCatalog, loading: sessionActionLoading, notice: sessionActionNotice,
  load: loadSessionActionCatalog, hasBoundBGI } = useSessionPrograms()
const programsBGIOnly = ref(false)
const bindingAuthOpen = ref(false)
const bindingAuthBusy = ref(false)
const bindingAdmin = reactive({ username: '', password: '' })
const externalLauncher = ref('')
const externalStartLoading = ref(false)
const sessionSearch = ref('')
const profileBusy = reactive({})

const profileForm = reactive({
  name: '',
  username: '',
  domain: '',
  password: '',
  width: 1920,
  height: 1080,
  autoStart: false,
  autoLogoffDisconnectedOnLimit: false,
  disableMachineStartup: false,
  hideFromLogin: true,
  sessionActionIds: [],
  autoRunSessionActions: false
})

watch(() => profileForm.sessionActionIds.length, count => {
  if (!count) profileForm.autoRunSessionActions = false
})

const profileRules = computed(() => ({
  name: [{ required: true, message: '请输入显示名称' }],
  username: [{ required: true, message: '请输入 Windows 用户名' }],
  password: editingProfileId.value ? [] : [{ required: true, message: '请输入 Windows 密码' }],
  width: [{ required: true, type: 'number', message: '请输入宽度' }],
  height: [{ required: true, type: 'number', message: '请输入高度' }]
}))

const desktopOptions = [{ value: 'web', label: '网页桌面墙' }, { value: 'native', label: '本机桌面墙' }]
const profileFilterOptions = [
  { value: 'all', label: '全部状态' },
  { value: 'connected', label: '已连接' },
  { value: 'inactive', label: '未连接' },
  { value: 'attention', label: '需要关注' },
  { value: 'unknown', label: '状态未知' }
]
const backendFilterOptions = [{ value: 'all', label: '全部查看方式' }, ...desktopOptions]

const sessionActionOptions = computed(() => {
  const selected = new Set(profileForm.sessionActionIds)
  const options = sessionActionCatalog.value.map((action) => ({
    value: action.id,
    label: programLabel(action),
    disabled: selected.size >= 16 && !selected.has(action.id)
  }))
  const known = new Set(options.map((option) => option.value))
  for (const id of selected) {
    if (!known.has(id)) options.push({ value: id, label: `已绑定 · ${id}` })
  }
  return options
})

const embeddedAvailable = computed(() => rdpFeatureEnabled.value && statusData.value.mode === 'embedded')
const statusKnown = computed(() => statusLoaded.value && !statusStale.value && rdpFeatureEnabled.value)
const serviceStatusLabel = computed(() => {
  if (!configLoaded.value) return '等待状态'
  if (!rdpFeatureEnabled.value) return '未启用'
  if (!statusKnown.value) return '状态未知'
  if (!embeddedAvailable.value) return '外部 1Remote'
  return statusData.value.reachable ? '可连接' : '不可连接'
})

const managedStatusMap = computed(() => {
  const map = new Map()
  for (const status of statusData.value.managedSessions || []) {
    map.set(status.profileId, status)
  }
  return map
})

const profilesWithStatus = computed(() => profiles.value.map((profile) => ({
  ...profile,
  managedStatus: managedStatusMap.value.get(profile.id)
})))

const hasProfileIssue = (profile) => Boolean(
  profile.managedStatus?.circuitOpen ||
  ['failed', 'reconnecting'].includes(profile.managedStatus?.state) ||
  profile.managedStatus?.sessionActionError
)
const filteredProfiles = computed(() => {
  const query = profileSearch.value.trim().toLowerCase()
  return profilesWithStatus.value.filter((profile) => {
    if (query && ![profile.name, profile.username, profile.domain].some((value) => String(value || '').toLowerCase().includes(query))) return false
    if (backendFilter.value !== 'all' && (nativeView(profile) ? 'native' : 'web') !== backendFilter.value) return false
    if (profileFilter.value === 'all') return true
    if (profileFilter.value === 'unknown') return !statusKnown.value
    if (!statusKnown.value) return false
    if (profileFilter.value === 'attention') return hasProfileIssue(profile)
    if (profileFilter.value === 'inactive') return !isDesired(profile) && profile.managedStatus?.state !== 'connected'
    return profile.managedStatus?.state === profileFilter.value
  })
})
const attentionCount = computed(() => profilesWithStatus.value.filter(hasProfileIssue).length)
const connectedCount = computed(() => (statusData.value.managedSessions || []).filter((item) => item.state === 'connected').length)
const circuitOpenCount = computed(() => (statusData.value.managedSessions || []).filter((item) => item.circuitOpen).length)
const protectedAccountCount = computed(() => statusData.value.protected?.accounts?.length || 0)
const protectedAccountText = computed(() => {
  if (statusData.value.protected?.error) return statusData.value.protected.error
  const accounts = statusData.value.protected?.accounts || []
  return accounts.map((item) => item.domain ? `${item.domain}\\${item.username} (${item.sessionId})` : `${item.username} (${item.sessionId})`).join('、') || '未识别'
})
const resourceUsageText = computed(() => {
  const resources = statusData.value.resources || {}
  const used = Number(resources.reservedBytes || 0) / 1024 / 1024
  const maximum = Number(resources.maxReservedBytes || 0) / 1024 / 1024
  return `${resources.activeSessions || 0}/${resources.maxActiveSessions || 8} 会话 · ${used.toFixed(1)}/${maximum.toFixed(0)} MiB`
})
// 将公共启动目录条目统一转换为可读名称，兼容字符串和对象两种状态返回格式。
const commonStartupNotice = computed(() => {
  const startup = statusData.value.commonStartup || { path: '', items: [] }
  const items = startup.items || []
  const names = items.slice(0, 3).map((item) => {
    if (typeof item === 'string') return item
    return item?.name || item?.Name || item?.path || item?.Path || '未命名自启项'
  })
  const suffix = items.length > 3 ? '等' : ''
  return `检测到公共启动目录（${startup.path}）中仍有 ${items.length} 个自启项：${names.join('、')}${suffix}。这些快捷方式对所有用户生效，如需彻底阻止其在 RDP 子用户启动，可手动移至主用户的个人启动目录（shell:startup）。`
})
const refreshLoading = computed(() => profilesLoading.value || sessionsLoading.value || statusLoading.value || performanceLoading.value)
const filteredSessions = computed(() => {
  const query = sessionSearch.value.trim().toLowerCase()
  if (!query) return sessions.value
  return sessions.value.filter((session) =>
    String(session.Username || '').toLowerCase().includes(query) ||
    String(session.SessionName || '').toLowerCase().includes(query) ||
    String(session.ID ?? '').includes(query)
  )
})
const pagedSessions = computed(() => filteredSessions.value.slice((sessionPage.value - 1) * 10, sessionPage.value * 10))
watch(sessionSearch, () => { sessionPage.value = 1 })
watch(() => filteredSessions.value.length, (count) => {
  sessionPage.value = Math.min(sessionPage.value, Math.max(1, Math.ceil(count / 10)))
})

const clearProfileFilters = () => {
  profileSearch.value = ''
  profileFilter.value = 'all'
  backendFilter.value = 'all'
}
const showSetupGuide = async () => {
  if (!detailActiveKeys.value.includes('guide')) detailActiveKeys.value = [...detailActiveKeys.value, 'guide']
  await nextTick()
  document.getElementById('rdp-setup-guide')?.scrollIntoView({ block: 'start' })
}

const errorText = (error, fallback) => error?.error || error?.message || fallback
const formatAccount = (profile) => profile.domain ? `${profile.domain}\\${profile.username}` : profile.username
const isDesired = (profile) => Boolean(profile.managedStatus?.desired)
const busyKey = (id, action) => `${id}:${action}`
const isProfileBusy = (id, action) => Boolean(profileBusy[busyKey(id, action)])
const isAnyProfileBusy = (id) => Object.keys(profileBusy).some((key) => key.startsWith(`${id}:`) && profileBusy[key])
const isMenuActionBusy = (id) => ['stop', 'restart', 'passwordPolicy', 'logoff', 'delete'].some((action) => isProfileBusy(id, action))

const setProfileBusy = (id, action, value) => {
  profileBusy[busyKey(id, action)] = value
}

const stateLabel = (state) => ({
  starting: '连接中',
  connected: '已连接',
  reconnecting: '重连中',
  failed: '失败',
  stopped: '已停止'
}[state] || '未启动')

const profileStateLabel = (profile) => {
  if (!statusKnown.value) return '状态未知'
  return profile.managedStatus?.circuitOpen ? '重连已熔断' : stateLabel(profile.managedStatus?.state)
}
const profileStateClass = (profile) => {
  if (!statusKnown.value) return 'state-unknown'
  if (profile.managedStatus?.circuitOpen) return 'state-failed'
  return `state-${profile.managedStatus?.state || 'stopped'}`
}


const windowsStateColor = (state) => {
  const value = String(state || '').toLowerCase()
  if (value.includes('active') || value.includes('活动')) return 'success'
  if (value.includes('disc') || value.includes('断开')) return 'warning'
  if (value.includes('listen') || value.includes('监听')) return 'blue'
  return 'default'
}

let refreshTimer = 0
let disposed = false

const loadAll = async ({ silent = false } = {}) => {
  if (disposed || refreshInFlight.value) return
  refreshInFlight.value = true
  if (!silent) {
    profilesLoading.value = true
    sessionsLoading.value = true
    statusLoading.value = true
    performanceLoading.value = true
  }
  try {
    const systemConfig = await apiMethods.getSystemConfig()
    if (disposed) return
    configLoaded.value = true
    rdpFeatureEnabled.value = systemConfig?.rdpEnabled === true
    const results = await Promise.allSettled([
      rdpFeatureEnabled.value ? apiMethods.oneRemoteGetProfiles() : Promise.resolve({ data: [] }),
      apiMethods.oneRemoteGetSessions(),
      rdpFeatureEnabled.value ? apiMethods.oneRemoteGetStatus() : Promise.resolve({ data: {} }),
      apiMethods.oneRemotePerformance()
    ])
    if (disposed) return
    if (results[0].status === 'fulfilled') {
      profiles.value = results[0].value?.data || []
      profilesLoaded.value = true
    }
    if (results[1].status === 'fulfilled') {
      sessions.value = results[1].value?.data || []
      sessionsLoaded.value = true
    }
    const statusPayload = results[2].status === 'fulfilled' ? results[2].value?.data : null
    const validStatus = statusPayload && typeof statusPayload.reachable === 'boolean' &&
      typeof statusPayload.mode === 'string' && Array.isArray(statusPayload.managedSessions)
    if (validStatus) {
      statusData.value = {
        ...statusData.value, localWindowActions: false, nativeProfiles: undefined, windowPreferenceError: '',
        ...statusPayload
      }
      statusLoaded.value = rdpFeatureEnabled.value
      statusStale.value = false
      if (embeddedAvailable.value) void loadSessionActionCatalog(!silent)
    } else {
      statusStale.value = rdpFeatureEnabled.value
      if (!rdpFeatureEnabled.value) statusLoaded.value = false
    }
    performanceData.value = results[3].status === 'fulfilled'
      ? { CPUUsage: '—', MemoryUsage: '—', GPUUsage: '—', ...(results[3].value?.data || {}) }
      : { CPUUsage: '—', MemoryUsage: '—', GPUUsage: '—' }
    const labels = ['账户档案', 'Windows 会话', '连接状态', '主机负载']
    const failed = labels.filter((label, index) => results[index].status === 'rejected' ||
      (index === 2 && rdpFeatureEnabled.value && !validStatus))
    loadError.value = failed.length ? `${failed.join('、')}暂时无法更新` : ''
  } catch (error) {
    if (disposed) return
    statusStale.value = true
    loadError.value = errorText(error, '暂时无法读取主机配置')
  } finally {
    profilesLoading.value = false
    sessionsLoading.value = false
    statusLoading.value = false
    performanceLoading.value = false
    refreshInFlight.value = false
  }
}

const resetProfileForm = () => {
  Object.assign(profileForm, {
    name: '',
    username: '',
    domain: '',
    password: '',
    width: 1920,
    height: 1080,
    autoStart: false,
    autoLogoffDisconnectedOnLimit: false,
    disableMachineStartup: false,
    hideFromLogin: true,
    sessionActionIds: [],
    autoRunSessionActions: false
  })
  profileFormRef.value?.clearValidate()
}

const openCreateProfile = () => {
  editingProfile.value = null
  resetProfileForm()
  profileModalOpen.value = true
  loadSessionActionCatalog()
}

const openEditProfile = (profile) => {
  editingProfile.value = profile
  Object.assign(profileForm, {
    name: profile.name,
    username: profile.username,
    domain: profile.domain || '',
    password: '',
    width: profile.width,
    height: profile.height,
    autoStart: profile.autoStart,
    autoLogoffDisconnectedOnLimit: Boolean(profile.autoLogoffDisconnectedOnLimit),
    disableMachineStartup: Boolean(profile.disableMachineStartup),
    hideFromLogin: profile.hideFromLogin,
    sessionActionIds: [...(profile.sessionActionIds || [])],
    autoRunSessionActions: Boolean(profile.autoRunSessionActions)
  })
  profileFormRef.value?.clearValidate()
  profileModalOpen.value = true
  loadSessionActionCatalog()
}

const profilePayload = () => ({
  name: profileForm.name.trim(),
  username: profileForm.username.trim(),
  domain: profileForm.domain.trim(),
  password: profileForm.password,
  width: Number(profileForm.width),
  height: Number(profileForm.height),
  autoStart: profileForm.autoStart,
  autoLogoffDisconnectedOnLimit: Boolean(profileForm.autoLogoffDisconnectedOnLimit),
  disableMachineStartup: Boolean(profileForm.disableMachineStartup),
  hideFromLogin: profileForm.hideFromLogin,
  autoRunSessionActions: Boolean(profileForm.sessionActionIds.length && profileForm.autoRunSessionActions)
})

const saveProfile = async () => {
  if (profileSaving.value) return
  try {
    profileSaving.value = true
    await profileFormRef.value?.validate()
    const payload = profilePayload()
    const profile = editingProfile.value
    const ids = profileForm.sessionActionIds
    const previous = profile?.sessionActionIds || []
    const bindingChanged = ids.length !== previous.length || ids.some((id, index) => id !== previous[index])
    const accountChanged = profile && (payload.username.toLowerCase() !== profile.username.toLowerCase() ||
      payload.domain.toLowerCase() !== (profile.domain || '').toLowerCase())
    const enablingAutoRun = payload.autoRunSessionActions && !profile?.autoRunSessionActions
    if (ids.length && (bindingChanged || accountChanged || enablingAutoRun)) {
      payload.sessionActionIds = [...ids]
      if (profile) await apiMethods.sessionActionsUpdateProfile(profile.id, payload)
      else await apiMethods.sessionActionsCreateProfile(payload)
    } else if (profile) {
      if (bindingChanged) payload.sessionActionIds = []
      await apiMethods.oneRemoteUpdateProfile(profile.id, payload)
    } else {
      await apiMethods.oneRemoteCreateProfile(payload)
    }
    profileModalOpen.value = false
    message.success('档案已保存')
    await loadAll({ silent: true })
  } catch (error) {
    if (['RECENT_AUTH_REQUIRED', 'REAUTH_REQUIRED'].includes(error?.errorCode)) {
      bindingAdmin.password = ''
      bindingAuthOpen.value = true
    } else if (!error?.errorFields) {
      message.error(errorText(error, '保存档案失败'))
    }
  } finally {
    profileSaving.value = false
  }
}

const verifyBindingLogin = async () => {
  if (bindingAuthBusy.value) return
  if (!bindingAdmin.username.trim() || !bindingAdmin.password) {
    message.warning('请输入 ABGI 管理员账号和密码')
    return
  }
  bindingAuthBusy.value = true
  try {
    const result = await apiMethods.login(bindingAdmin.username.trim(), bindingAdmin.password)
    if (!result?.aBgiToken) throw result
    if (!bindingAuthOpen.value || !profileModalOpen.value) return
    localStorage.setItem('aBgiToken', result.aBgiToken)
    bindingAuthOpen.value = false
    await saveProfile()
  } catch (error) {
    message.error(errorText(error, '管理员身份验证失败'))
  } finally {
    bindingAdmin.password = ''
    bindingAuthBusy.value = false
  }
}

const runProfileAction = async (profile, action, request, successMessage) => {
  if (isAnyProfileBusy(profile.id)) return false
  try {
    setProfileBusy(profile.id, action, true)
    await request()
    message.success(successMessage)
    await loadAll({ silent: true })
    return true
  } catch (error) {
    message.error(errorText(error, `${successMessage}失败`))
    return false
  } finally {
    setProfileBusy(profile.id, action, false)
  }
}

const returnHome = () => {
  const previous = window.history.state?.back
  if (previous && router.resolve(previous).path === '/') router.back()
  else router.replace('/')
}

const nativeView = (profile) => usesNativeDesktop(profile.id, profile.managedStatus, statusData.value.nativeProfiles)
const canRefreshPicture = (profile) => statusKnown.value && embeddedAvailable.value && isDesired(profile) &&
  !nativeView(profile) && ['connected', 'reconnecting'].includes(profile.managedStatus.state)
const canRestartConnection = (profile) => statusKnown.value && embeddedAvailable.value &&
  profile.managedStatus?.state !== 'starting' && !isAnyProfileBusy(profile.id)
const changeWindowPreference = (profile, backend) => {
  const save = () => runProfileAction(profile, 'preference',
    () => apiMethods.oneRemoteSetWindowPreference(profile.id, backend), '查看方式已保存')
  if (backend === 'web') return save()
  Modal.confirm({
    title: `在本机桌面墙中查看 ${profile.name}？`,
    content: '桌面将显示在 ABGI 主机的桌面墙中。需要通过手机或浏览器查看时，可在停止连接后切回网页模式。',
    okText: '使用本机桌面墙',
    cancelText: '取消',
    onOk: save
  })
}
const openNativeWall = async () => {
  if (nativeWallLoading.value) return
  nativeWallLoading.value = true
  try {
    await apiMethods.oneRemoteOpenNativeWall()
    message.success('已打开本机桌面墙')
  } catch (error) {
    message.error(errorText(error, '打开本机桌面墙失败'))
  } finally {
    nativeWallLoading.value = false
  }
}
const openDesktop = (profile) => nativeView(profile)
  ? runProfileAction(profile, 'window', () => apiMethods.oneRemoteOpenNativeWall(profile.id), '已在本机桌面墙打开账户')
  : openRemoteConsole(router, profile.id)

const openSessionActions = (profile, bgiOnly = false) => {
  programsBGIOnly.value = bgiOnly
  programsProfileId.value = profile.id
  programsOpen.value = true
}

const startProfile = (profile) => runProfileAction(
  profile, 'start', () => apiMethods.oneRemoteStartProfile(profile.id), '连接请求已提交'
)

const cleanupDisconnected = (profile) => runProfileAction(profile, 'cleanup',
  () => apiMethods.oneRemoteCleanupDisconnected(profile.id, true), '已提交清理断开会话并重连')

const stopProfile = (profile) => runProfileAction(
  profile, 'stop', () => apiMethods.oneRemoteStopProfile(profile.id), '连接已停止'
)

let restartDialog
const confirmRestartConnection = (profile) => {
  if (restartDialog || !canRestartConnection(profile)) return
  const account = formatAccount(profile)
  restartDialog = Modal.confirm({
    title: `重启 ${profile.name} 的 RDP 连接？`,
    content: `将断开 Windows 账户 ${account} 的 RDP 连接，随连接运行的预定程序可能停止。重连成功后会按档案设置重新投递。`,
    okText: '重启 RDP 连接',
    okType: 'danger',
    cancelText: '取消',
    autoFocusButton: 'cancel',
    afterClose: () => { restartDialog = null },
    onOk: () => {
      const target = profilesWithStatus.value.find(item => item.id === profile.id)
      if (disposed || !target || formatAccount(target) !== account || !canRestartConnection(target)) {
        if (!disposed) message.warning('账户或连接状态已变化，请重新确认。')
        return
      }
      return runProfileAction(target, 'restart', async () => {
        const stopped = await apiMethods.oneRemoteStopProfile(target.id)
        if (stopped?.message !== 'success' && stopped?.status !== 'success') {
          throw new Error(stopped?.error || '未能确认 RDP 连接已停止')
        }
        try {
          await apiMethods.oneRemoteStartProfile(target.id)
        } catch (error) {
          void loadAll({ silent: true })
          throw new Error(`RDP 连接已停止，启动失败。${errorText(error, '')}`)
        }
      }, `${account} 的 RDP 连接重启请求已提交`)
    }
  })
}

const updateAutoStart = async (profile, checked) => {
  await runProfileAction(profile, 'autoStart', () => apiMethods.oneRemoteUpdateProfile(profile.id, {
    name: profile.name,
    username: profile.username,
    domain: profile.domain || '',
    password: '',
    width: profile.width,
    height: profile.height,
    autoStart: checked,
    autoLogoffDisconnectedOnLimit: Boolean(profile.autoLogoffDisconnectedOnLimit),
    disableMachineStartup: Boolean(profile.disableMachineStartup),
    hideFromLogin: profile.hideFromLogin,
    autoRunSessionActions: Boolean(profile.autoRunSessionActions)
  }), '自动连接设置已更新')
}

const confirmLogoffProfile = (profile) => {
  Modal.confirm({
    title: `注销 ${profile.name} 的 Windows 会话？`,
    content: '该账户中的程序会被关闭，未保存的工作可能丢失。仅停止观看时，请关闭桌面墙中的画面。',
    okText: '注销',
    okType: 'danger',
    cancelText: '取消',
    onOk: () => runProfileAction(
      profile, 'logoff', () => apiMethods.oneRemoteLogoffProfile(profile.id), 'Windows 会话已注销'
    )
  })
}

const confirmDeleteProfile = (profile) => {
  Modal.confirm({
    title: `删除档案 ${profile.name}？`,
    content: '档案及保存的连接配置将被删除；此操作不会删除 Windows 账户。',
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    onOk: () => runProfileAction(profile, 'delete', () => apiMethods.oneRemoteDeleteProfile(profile.id), '档案已删除')
  })
}

const openPasswordNeverExpiresDialog = async (profile) => {
  if (isAnyProfileBusy(profile.id)) return
  let policy
  setProfileBusy(profile.id, 'passwordPolicy', true)
  try {
    const response = await apiMethods.oneRemoteGetPasswordPolicy(profile.id)
    policy = response?.data
  } catch (error) {
    if (!disposed) message.error(errorText(error, '无法查询密码过期策略'))
    return
  } finally {
    setProfileBusy(profile.id, 'passwordPolicy', false)
  }
  if (disposed) return
  if (!policy?.supported) {
    Modal.info({
      title: '密码永不过期',
      content: policy?.error || '此账户不支持密码过期管理（仅限本地 Windows 账户）'
    })
    return
  }
  const current = policy.neverExpires
  Modal.confirm({
    title: `${profile.name} · 密码永不过期`,
    content: current
      ? '当前账户密码已设置为永不过期。是否取消该设置（密码将按系统策略过期）？'
      : '将此账户密码设置为永不过期，避免密码到期导致 RDP 连接中断。确认继续？',
    okText: current ? '取消永不过期' : '设置永不过期',
    okType: current ? 'default' : 'primary',
    cancelText: '关闭',
    onOk: () => runProfileAction(
      profile, 'passwordPolicy', () => apiMethods.oneRemoteSetPasswordNeverExpires(profile.id, !current),
      current ? '已取消密码永不过期' : '账户密码已设置为永不过期'
    )
  })
}

const confirmLogoffSession = (session) => {
  Modal.confirm({
    title: `注销 Windows 会话 ${session.ID}？`,
    content: '此操作会关闭该会话中的程序。请先保存需要保留的工作。',
    okText: '注销',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      try {
        await apiMethods.oneRemoteLogoff({ id: session.ID, username: session.Username || undefined })
        message.success('Windows 会话已注销')
        await loadAll({ silent: true })
      } catch (error) {
        message.error(errorText(error, '注销失败'))
      }
    }
  })
}

const startExternal = async () => {
  if (externalStartLoading.value) return
  const launcher = externalLauncher.value.trim()
  if (!launcher) {
    message.warning('请输入档案名称或用户名')
    return
  }
  try {
    externalStartLoading.value = true
    await apiMethods.oneRemoteStart(launcher)
    message.success('已启动外部 1Remote')
  } catch (error) {
    message.error(errorText(error, '启动外部 1Remote 失败'))
  } finally {
    externalStartLoading.value = false
  }
}

const handleProfileMenu = (profile, action) => {
  const actions = {
    edit: openEditProfile,
    restart: confirmRestartConnection,
    stop: stopProfile,
    passwordNeverExpires: openPasswordNeverExpiresDialog,
    logoff: confirmLogoffProfile,
    delete: confirmDeleteProfile
  }
  return actions[action]?.(profile)
}

onMounted(async () => {
  await loadAll()
  if (disposed) return
  refreshTimer = window.setInterval(() => {
    if (!refreshInFlight.value && !document.hidden) loadAll({ silent: true })
  }, 3000)
})

onBeforeUnmount(() => {
  disposed = true
  restartDialog?.destroy()
  if (refreshTimer) {
    window.clearInterval(refreshTimer)
    refreshTimer = 0
  }
})
</script>

<style scoped>
.rdp-page {
  width: 100%;
  height: 100vh;
  height: 100dvh;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  padding: 32px clamp(16px, 4vw, 56px) 40px;
  color: #202d43;
  background: #f3f5f9;
  font-family: "Segoe UI", "Microsoft YaHei", sans-serif;
  font-size: 14px;
  line-height: 1.5;
}

.rdp-page,
.rdp-page * {
  box-sizing: border-box;
}

.page-shell {
  width: 100%;
  max-width: 1400px;
  margin: 0 auto;
}

.rdp-page h1,
.rdp-page h2,
.rdp-page h3,
.profile-editor h3 {
  color: #202d43;
  letter-spacing: 0;
}

.rdp-page h2 {
  margin: 0;
  font-size: 18px;
  font-weight: 650;
}

.rdp-page h3 {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
}

.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
  margin-bottom: 28px;
}

.header-main,
.header-actions,
.tab-label,
.profile-filters,
.support-title,
.account-footer {
  display: flex;
  align-items: center;
}

.header-main {
  gap: 16px;
  min-width: 0;
}

.back-button {
  flex-shrink: 0;
  width: 38px;
  height: 38px;
  color: #53647e;
  background: #fff;
}

.eyebrow {
  display: block;
  margin-bottom: 3px;
  color: #697b98;
  font-size: 10px;
  font-weight: 700;
  letter-spacing: 2px;
}

.page-heading h1 {
  margin: 0;
  font-size: 28px;
  font-weight: 650;
  line-height: 1.3;
}

.page-heading p,
.section-subtitle {
  margin: 6px 0 0;
  color: #65738a;
  font-size: 13px;
  line-height: 1.7;
}

.header-actions {
  flex-wrap: wrap;
  gap: 10px;
}

.overview {
  display: grid;
  grid-template-columns: 1fr 1fr 1fr 1.25fr;
  margin-bottom: 24px;
  border: 1px solid #e0e6ef;
  border-radius: 12px;
  background: #fff;
}

.overview-item {
  min-width: 0;
  margin: 18px 0;
  padding: 0 22px;
  border-right: 1px solid #e8edf3;
}

.overview-item:last-child {
  border-right: 0;
}

.metric-label,
.metric-detail {
  display: block;
  color: #65738a;
  font-size: 12px;
}

.metric-detail {
  margin-top: 6px;
  color: #718097;
  font-size: 11px;
  overflow-wrap: anywhere;
}

.metric-value {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 9px;
  font-size: 18px;
  font-weight: 600;
}

.metric-number {
  gap: 6px;
  font-size: 24px;
  line-height: 1.2;
  font-variant-numeric: tabular-nums;
}

.metric-number > span {
  color: #708098;
  font-size: 12px;
  font-weight: 400;
}

.status-dot {
  display: inline-block;
  flex-shrink: 0;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}

.is-online {
  color: #207450;
}

.is-warning {
  color: #a66510;
}

.performance-values {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
  margin-top: 12px;
  font-variant-numeric: tabular-nums;
}

.performance-values b,
.performance-values small {
  display: block;
}

.performance-values b {
  color: #283a55;
  font-size: 16px;
  font-weight: 600;
  overflow-wrap: anywhere;
}

.performance-values small {
  margin-top: 4px;
  color: #708098;
  font-size: 11px;
}

.page-alert {
  margin-bottom: 16px;
}

.management-tabs :deep(.ant-tabs-nav) {
  margin-bottom: 22px;
}

.management-tabs :deep(.ant-tabs-tab) {
  padding: 14px 0;
}

.management-tabs :deep(.ant-tabs-content-holder) {
  min-width: 0;
}

.tab-label {
  gap: 8px;
}

.tab-count {
  min-width: 23px;
  padding: 0 6px;
  border-radius: 5px;
  color: #65738a;
  background: #e7ecf3;
  font-size: 12px;
  text-align: center;
}

.section-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  margin-bottom: 20px;
}

.section-header > .ant-btn {
  flex-shrink: 0;
}

.profile-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 18px;
}

.profile-search {
  max-width: 340px;
  min-width: 200px;
}

.profile-filters {
  gap: 10px;
  flex-wrap: wrap;
}

.profile-filters :deep(.ant-select) {
  width: 142px;
}

.result-count {
  color: #65738a;
  font-size: 12px;
  white-space: nowrap;
}

.profile-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 340px), 1fr));
  gap: 18px;
  align-items: stretch;
}

.profile-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: 20px;
  border: 1px solid #dfe6ef;
  border-radius: 12px;
  background: #fff;
  box-shadow: 0 2px 4px #22365804;
  transition: border-color 150ms, box-shadow 150ms;
}

.profile-card:hover,
.profile-card:focus-within {
  border-color: #b7c8e3;
  box-shadow: 0 5px 16px #22365808;
}

.profile-heading {
  display: grid;
  grid-template-columns: 40px minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
}

.profile-avatar,
.empty-icon,
.external-icon,
.session-avatar {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  color: #3564df;
  background: #edf2fd;
}

.profile-avatar {
  width: 40px;
  height: 40px;
  border-radius: 10px;
  font-size: 21px;
}

.native-avatar {
  color: #53667e;
  background: #edf1f6;
}

.profile-identity {
  min-width: 0;
}

.profile-identity h3,
.profile-identity p {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.profile-identity h3 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.profile-identity p {
  margin: 3px 0 0;
  color: #6c7b90;
  font-size: 12px;
  font-family: "Cascadia Code", Consolas, "Microsoft YaHei", monospace;
}

.connection-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 7px;
  border-radius: 5px;
  color: #65738a;
  background: #f0f3f7;
  font-size: 11px;
  white-space: nowrap;
}

.state-connected {
  color: #23724e;
  background: #edf7f1;
}

.state-starting,
.state-reconnecting {
  color: #946111;
  background: #fff6e6;
}

.state-failed {
  color: #b33c32;
  background: #fef0ed;
}

.profile-facts {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 15px 18px;
  margin: 23px 0 20px;
}

.profile-facts > div {
  min-width: 0;
}

.profile-facts dt {
  margin-bottom: 6px;
  color: #718097;
  font-size: 11px;
}

.profile-facts dd {
  display: flex;
  align-items: center;
  gap: 7px;
  min-height: 24px;
  margin: 0;
  color: #34445e;
  font-size: 12px;
}

.profile-facts :deep(.ant-select) {
  width: 132px;
  max-width: 100%;
  font-size: 12px;
}

.profile-programs {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px 12px;
  margin-top: auto;
  padding: 11px 0;
  border-top: 1px solid #edf0f5;
  color: #69788e;
  font-size: 12px;
}

.profile-programs > span {
  display: flex;
  align-items: center;
  gap: 6px;
}

.profile-programs .auto-run-badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 1px 6px;
  border-radius: 4px;
  color: #2f6fba;
  background: #e8f1fc;
  font-size: 11px;
}

.profile-programs b {
  color: #4c5e78;
  font-size: 12px;
  font-weight: 500;
}

.card-notice.is-error {
  color: #b23e35;
}

.card-notice {
  margin: 0 0 10px;
  padding: 8px 10px;
  border-radius: 6px;
  color: #816827;
  background: #faf7ef;
  font-size: 12px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.card-notice.is-error {
  background: #fdf3f1;
}

.card-actions {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto;
  gap: 8px;
  margin-top: 4px;
}

.card-actions.with-extra-actions {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.card-actions :deep(.ant-btn) {
  padding-inline: 11px;
  font-size: 13px;
}

.account-footer {
  flex-wrap: wrap;
  gap: 7px;
  margin: 18px 0 0;
  color: #6d7d94;
  font-size: 12px;
}

.account-footer > span:last-child {
  margin-left: auto;
}

.workspace-panel {
  min-width: 0;
  padding: 24px;
  border: 1px solid #e0e6ef;
  border-radius: 12px;
  background: #fff;
}

.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  min-height: 310px;
  padding: 36px 20px;
  border: 1px dashed #d1dce9;
  border-radius: 12px;
  background: #fff;
  text-align: center;
}

.compact-empty {
  min-height: 240px;
}

.empty-icon {
  width: 56px;
  height: 56px;
  margin-bottom: 4px;
  border-radius: 16px;
  font-size: 27px;
}

.empty-state h3 {
  font-size: 17px;
}

.empty-state p {
  max-width: 430px;
  margin: 0 0 6px;
  color: #6b7b92;
  font-size: 13px;
  line-height: 1.8;
}

.empty-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 10px;
}

.session-search {
  width: 270px;
  max-width: 100%;
}

.session-list-header,
.session-list > li {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 90px 140px 80px;
  align-items: center;
  gap: 20px;
}

.session-list-header {
  padding: 12px 16px;
  border-radius: 7px;
  color: #69788e;
  background: #f3f6fa;
  font-size: 12px;
}

.session-list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.session-list > li {
  padding: 16px;
  border-bottom: 1px solid #edf0f5;
}

.session-identity {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.session-identity > div {
  min-width: 0;
}

.session-avatar {
  width: 36px;
  height: 36px;
  border-radius: 9px;
  color: #627590;
  background: #f1f4f8;
}

.session-identity strong,
.session-identity small {
  display: block;
  overflow-wrap: anywhere;
}

.session-identity strong {
  font-weight: 500;
}

.session-identity small {
  margin-top: 3px;
  color: #718097;
  font-size: 12px;
}

.session-id {
  color: #65738a;
  font-variant-numeric: tabular-nums;
}

.session-id small {
  display: none;
}

.session-pagination {
  margin-top: 18px;
  text-align: right;
}

.external-panel {
  display: flex;
  gap: 24px;
  padding: 36px;
}

.external-icon {
  width: 64px;
  height: 64px;
  border-radius: 16px;
  font-size: 28px;
}

.external-content {
  width: 100%;
  max-width: 660px;
  min-width: 0;
}

.launcher-row {
  display: flex;
  gap: 10px;
  margin-top: 24px;
}

.launcher-row :deep(.ant-btn) {
  flex-shrink: 0;
}

.field-note,
.editor-intro,
.secondary-cell {
  display: block;
  color: #68778f;
  font-size: 12px;
  line-height: 1.8;
}

.program-tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
}

.editor-intro {
  margin: 10px 0 0;
  font-size: 13px;
}

.support-panels {
  margin-top: 28px;
  border: 1px solid #e0e6ef;
  border-radius: 10px;
  background: #fff;
}

.support-panels :deep(.ant-collapse-item) {
  border-color: #e8edf3;
}

.support-panels :deep(.ant-collapse-item:last-child) {
  border-bottom: 0;
}

.support-panels :deep(.ant-collapse-header) {
  align-items: center;
  padding: 16px 20px;
}

.support-title {
  flex-wrap: wrap;
  gap: 8px;
  color: #53647e;
  font-size: 13px;
}

.support-title > span:last-child {
  margin-left: auto;
  color: #728198;
  font-size: 12px;
}

.host-details {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 24px;
  padding: 4px 8px 12px;
}

.host-details strong {
  display: block;
  margin-top: 10px;
  font-size: 13px;
  font-weight: 500;
}

.host-details p,
.setup-steps p,
.guide-troubleshooting p {
  margin: 6px 0 0;
  color: #6b7b92;
  font-size: 12px;
  line-height: 1.8;
  overflow-wrap: anywhere;
}

.setup-steps {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 24px 34px;
  margin: 6px 0 24px;
  padding: 0 12px 0 28px;
}

.setup-steps li {
  padding-left: 5px;
}

.setup-steps li::marker {
  color: #3564df;
  font-weight: 600;
}

.guide-troubleshooting {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 20px 28px;
  padding: 22px 8px 8px;
  border-top: 1px solid #e8edf3;
}

.support-panels code {
  padding: 1px 4px;
  color: #365781;
  background: #f0f4f9;
  font-size: 11px;
}

.full-width {
  width: 100%;
}

.rdp-page :deep(.ant-btn:focus-visible),
.rdp-page :deep(.ant-select-focused .ant-select-selector),
.rdp-page :deep(.ant-collapse-header:focus-visible) {
  outline: 2px solid #3564df;
  outline-offset: 3px;
}

@media (max-width: 1100px) {
  .page-header {
    align-items: flex-start;
  }

  .header-actions {
    justify-content: flex-end;
    max-width: 340px;
  }

  .overview {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .overview-item:nth-child(2) {
    border-right: 0;
  }

  .overview-item:nth-child(n + 3) {
    padding-top: 16px;
    margin-top: 0;
    border-top: 1px solid #edf0f5;
  }

  .profile-toolbar {
    align-items: stretch;
    flex-direction: column;
  }

  .profile-search {
    max-width: none;
  }
}

@media (prefers-reduced-motion: reduce) {
  .profile-card {
    transition: none;
  }
}

@media (max-width: 700px) {
  .rdp-page {
    padding: 20px 16px 28px;
  }

  .page-header,
  .section-header {
    align-items: stretch;
    flex-direction: column;
    gap: 16px;
  }

  .header-actions {
    justify-content: flex-start;
    max-width: none;
    gap: 8px;
  }

  .header-actions :deep(.ant-btn) {
    flex: 1 0 auto;
    padding-inline: 10px;
    font-size: 13px;
  }

  .page-heading h1 {
    font-size: 25px;
  }

  .page-heading p {
    font-size: 12px;
  }

  .overview-item {
    padding-inline: 14px;
    margin-block: 14px;
  }

  .metric-detail {
    font-size: 10px;
  }

  .performance-values {
    gap: 7px;
  }

  .performance-values b {
    font-size: 13px;
  }

  .section-header > .ant-btn {
    align-self: flex-start;
  }

  .profile-card {
    padding: 16px;
  }

  .profile-filters :deep(.ant-select) {
    flex: 1;
    min-width: 120px;
    width: auto;
  }

  .result-count {
    width: 100%;
  }

  .account-footer > span:last-child {
    width: 100%;
    margin-left: 0;
  }

  .workspace-panel {
    padding: 18px;
  }

  .session-search {
    width: 100%;
  }

  .session-list-header {
    display: none;
  }

  .session-list > li {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 10px;
    padding: 16px 0;
  }

  .session-id {
    text-align: right;
    font-size: 12px;
  }

  .session-id small {
    display: inline;
    margin-right: 5px;
  }

  .session-list > li > .ant-btn {
    justify-self: end;
  }

  .external-panel {
    flex-direction: column;
    gap: 16px;
  }

  .host-details,
  .setup-steps,
  .guide-troubleshooting {
    grid-template-columns: minmax(0, 1fr);
  }

  .support-title > span:last-child {
    display: none;
  }
}

@media (max-width: 380px) {
  .rdp-page {
    padding-inline: 12px;
  }

  .profile-heading {
    grid-template-columns: 34px minmax(0, 1fr);
  }

  .profile-avatar {
    width: 34px;
    height: 34px;
  }

  .connection-badge {
    grid-column: 2;
    justify-self: start;
  }

  .card-actions :deep(.ant-btn) {
    padding-inline: 7px;
    font-size: 12px;
  }

  .profile-facts {
    gap: 12px;
  }

  .launcher-row {
    align-items: stretch;
    flex-direction: column;
  }
}
</style>

<style>
/* 液态玻璃统一深色渐变与玻璃面板，保留远程管理页原有布局。 */
html[data-theme="dark"] .rdp-page,
html[data-theme="dark"] .profile-editor,
html[data-theme="dark"]:has(.rdp-page) :is(.ant-modal, .ant-select-dropdown, .ant-dropdown-menu) {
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
  --abgi-success: #4ade80;
  --abgi-warning: #fbbf24;
  --abgi-danger: #f87171;
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
  color-scheme: dark;
}
html[data-theme="dark"] .rdp-page {
  color: var(--abgi-text);
  background: var(--abgi-bg-gradient);
}
html[data-theme="dark"] .rdp-page :is(.overview, .profile-card, .workspace-panel, .empty-state, .support-panels) {
  color: var(--abgi-text);
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .rdp-page :is(h1, h2, h3, .performance-values b, .profile-facts dd, .profile-programs b) {
  color: var(--abgi-text);
}
html[data-theme="dark"] .rdp-page :is(.eyebrow, .page-heading p, .section-subtitle, .metric-label, .metric-detail, .metric-number > span, .performance-values small, .result-count, .profile-identity p, .profile-facts dt, .profile-programs, .account-footer, .empty-state p, .session-identity small, .session-id, .field-note, .secondary-cell, .support-title, .support-title > span:last-child, .host-details p, .setup-steps p, .guide-troubleshooting p),
html[data-theme="dark"] .profile-editor :is(.field-note, .editor-intro, .secondary-cell) {
  color: var(--abgi-text-secondary);
}
html[data-theme="dark"] .profile-editor h3 {
  color: var(--abgi-text);
}
html[data-theme="dark"] .rdp-page :is(.back-button, .tab-count, .profile-avatar, .empty-icon, .external-icon, .session-avatar, .connection-badge, .session-list-header, .support-panels code, .profile-programs .auto-run-badge) {
  color: var(--abgi-text);
  background: var(--abgi-surface-2);
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"] .rdp-page :is(.overview-item, .profile-programs, .session-list > li, .guide-troubleshooting, .ant-collapse-item, .ant-collapse-content) {
  border-color: var(--abgi-border);
}
html[data-theme="dark"] .rdp-page .profile-card:is(:hover, :focus-within) {
  border-color: var(--abgi-accent);
  box-shadow: var(--abgi-shadow);
}
/* 状态只保留高对比文字，保持状态徽章和提示块清晰。 */
html[data-theme="dark"] .rdp-page :is(.state-connected, .is-online) {
  color: var(--abgi-success);
}
html[data-theme="dark"] .rdp-page :is(.state-starting, .state-reconnecting, .is-warning, .card-notice) {
  color: var(--abgi-warning);
}
html[data-theme="dark"] .rdp-page :is(.state-failed, .card-notice.is-error) {
  color: var(--abgi-danger);
}
html[data-theme="dark"] .rdp-page :is(.connection-badge, .card-notice, .card-notice.is-error) {
  background: var(--abgi-surface-2);
}
/* 通过深色样式覆盖页面的 ConfigProvider 配色。 */
html[data-theme="dark"] :is(.rdp-page, .profile-editor) :is(.ant-tabs, .ant-tabs-tab, .ant-tabs-tab-btn, .ant-collapse-header, .ant-collapse-content, .ant-radio-wrapper, .ant-checkbox-wrapper, .ant-empty-description, .ant-select-selection-item, .ant-select-arrow, .ant-input-number-input, .ant-form-item-extra) {
  color: var(--abgi-text);
}
html[data-theme="dark"] :is(.rdp-page, .profile-editor) :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-select-selector, .ant-collapse-content) {
  color: var(--abgi-text) !important;
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
}
html[data-theme="dark"] :is(.rdp-page, .profile-editor) .ant-btn:not(.ant-btn-primary):not(.ant-btn-dangerous) {
  color: var(--abgi-text);
  background: var(--abgi-surface-2);
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"] .rdp-page :is(.ant-alert, .ant-tag) {
  color: var(--abgi-text);
  background: var(--abgi-surface-2);
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"] .rdp-page :is(.ant-alert-message, .ant-alert-description) {
  color: var(--abgi-text);
}
html[data-theme="dark"] .profile-editor :is(.ant-divider, .ant-divider-inner-text, .ant-select-selection-overflow-item) {
  color: var(--abgi-text);
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"] .profile-editor .ant-form-item-extra {
  color: var(--abgi-text-secondary);
}
/* 局部配置仍会传给复选框和分页，显式补齐控件内部及选中状态。 */
html[data-theme="dark"] .profile-editor .ant-checkbox-inner,
html[data-theme="dark"] .rdp-page :is(.ant-pagination-item, .ant-pagination-item-link) {
  color: var(--abgi-text);
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
}
html[data-theme="dark"] .profile-editor .ant-checkbox-checked .ant-checkbox-inner,
html[data-theme="dark"] .rdp-page .ant-pagination-item-active {
  background: linear-gradient(135deg, #2563eb, #1d4ed8) !important;
  border-color: var(--abgi-accent) !important;
}
html[data-theme="dark"] .profile-editor .ant-checkbox-checked .ant-checkbox-inner::after {
  border-color: var(--abgi-surface-solid);
}
html[data-theme="dark"] .rdp-page .ant-pagination-item a {
  color: var(--abgi-text);
}
/* 选中页码在蓝色底上使用白字。 */
html[data-theme="dark"] .rdp-page .ant-pagination-item-active a {
  color: var(--abgi-text);
}
html[data-theme="dark"] .rdp-page :is(.ant-pagination-disabled .ant-pagination-item-link, .ant-pagination-item-ellipsis) {
  color: var(--abgi-text-secondary);
}
/* 数值输入的步进按钮和选择器清空按钮有独立底色，避免悬停时出现白块。 */
html[data-theme="dark"] :is(.rdp-page, .profile-editor) :is(.ant-input-number-handler-wrap, .ant-select-clear) {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"] :is(.rdp-page, .profile-editor) .ant-input-number-handler {
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"] :is(.rdp-page, .profile-editor) :is(.ant-input-number-handler-up-inner, .ant-input-number-handler-down-inner, .ant-input-password-icon, .ant-input-clear-icon, .ant-select-selection-item-remove) {
  color: var(--abgi-text-secondary);
}
/* 本页的下拉菜单和管理员验证弹窗挂在 body 下，以页面存在条件限定覆盖。 */
html[data-theme="dark"]:has(.rdp-page) .ant-select-dropdown {
  color: var(--abgi-text);
  background: var(--abgi-surface-solid);
}
html[data-theme="dark"]:has(.rdp-page) :is(.ant-select-item, .ant-select-selection-item, .ant-select-arrow, .ant-modal-confirm-title, .ant-modal-confirm-content) {
  color: var(--abgi-text);
}
html[data-theme="dark"]:has(.rdp-page) :is(.ant-select-selection-placeholder, .ant-select-item-option-disabled, .ant-select-clear, .ant-empty-description) {
  color: var(--abgi-text-secondary);
}
/* 更多菜单及无专属类的认证弹窗也继承本页配置，使用深色背景和亮色文字。 */
html[data-theme="dark"]:has(.rdp-page) .ant-dropdown-menu {
  color: var(--abgi-text);
  background: var(--abgi-surface-solid);
  border-color: var(--abgi-border);
}
html[data-theme="dark"]:has(.rdp-page) .ant-dropdown-menu-item {
  color: var(--abgi-text);
}
html[data-theme="dark"]:has(.rdp-page) :is(.ant-dropdown-menu-item-group-title, .ant-dropdown-menu-item-disabled) {
  color: var(--abgi-text-secondary);
}
html[data-theme="dark"]:has(.rdp-page) .ant-dropdown-menu-item-danger:not(.ant-dropdown-menu-item-disabled) {
  color: var(--abgi-danger);
}
html[data-theme="dark"]:has(.rdp-page) :is(.ant-dropdown-menu-item:hover, .ant-dropdown-menu-item-active, .ant-dropdown-menu-item-selected) {
  background: var(--abgi-surface-hover);
}
html[data-theme="dark"]:has(.rdp-page) :is(.ant-modal-footer, .ant-modal-confirm-btns) .ant-btn:not(.ant-btn-primary):not(.ant-btn-dangerous) {
  color: var(--abgi-text);
  background: var(--abgi-surface-2);
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"]:has(.rdp-page) :is(.ant-modal-footer, .ant-modal-confirm-btns) .ant-btn:not(.ant-btn-primary):not(.ant-btn-dangerous):hover {
  color: var(--abgi-accent-text);
  background: var(--abgi-surface-hover);
  border-color: var(--abgi-accent);
}
/* 预定程序和认证弹窗中的内部控件也需避开页面的白底 token。 */
html[data-theme="dark"]:has(.rdp-page) .ant-modal :is(.ant-select-clear, .ant-input-number-handler-wrap) {
  background: var(--abgi-field);
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"]:has(.rdp-page) .ant-modal :is(.ant-input-password-icon, .ant-input-clear-icon, .ant-select-selection-item-remove) {
  color: var(--abgi-text-secondary);
}
html[data-theme="dark"]:has(.rdp-page) :is(.rdp-page, .ant-modal) .ant-btn-default.ant-btn-dangerous {
  color: var(--abgi-danger);
  background: var(--abgi-surface-2);
  border-color: var(--abgi-field-border);
}
/* 弹窗关闭图标悬停时也会读取局部文字配置，单独保持高对比。 */
html[data-theme="dark"]:has(.rdp-page) .ant-modal .ant-modal-close {
  color: var(--abgi-text-secondary);
}
html[data-theme="dark"]:has(.rdp-page) .ant-modal .ant-modal-close:is(:hover, :focus-visible) {
  color: var(--abgi-text);
  background: var(--abgi-surface-hover);
}
/* 表单与普通按钮分别使用输入底和次级底，选中状态使用系统蓝。 */
html[data-theme="dark"] :is(.rdp-page, .profile-editor) .ant-collapse-content {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] :is(.rdp-page, .profile-editor) :is(.ant-input, .ant-input-number, .ant-input-affix-wrapper, .ant-select-selector):is(:hover, :focus, :focus-within),
html[data-theme="dark"] :is(.rdp-page, .profile-editor) .ant-btn:not(.ant-btn-primary):not(.ant-btn-dangerous):hover {
  border-color: var(--abgi-accent) !important;
}
html[data-theme="dark"] :is(.rdp-page, .profile-editor) :is(.ant-input, .ant-input-number-input)::placeholder {
  color: var(--abgi-text-muted);
}
html[data-theme="dark"] .profile-editor .ant-radio-inner {
  background: var(--abgi-field);
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"] :is(.rdp-page, .profile-editor) .ant-btn-primary:not(:disabled),
html[data-theme="dark"]:has(.rdp-page) .ant-modal .ant-btn-primary:not(:disabled) {
  color: var(--abgi-text);
  background: linear-gradient(135deg, #2563eb, #1d4ed8);
  border-color: var(--abgi-accent);
}
html[data-theme="dark"] .rdp-page .ant-tabs-tab-active .ant-tabs-tab-btn,
html[data-theme="dark"]:has(.rdp-page) .ant-select-item-option-selected:not(.ant-select-item-option-disabled) {
  color: var(--abgi-accent-text);
}
html[data-theme="dark"] .rdp-page .ant-tabs-ink-bar,
html[data-theme="dark"] .profile-editor .ant-radio-checked .ant-radio-inner {
  background: linear-gradient(135deg, #2563eb, #1d4ed8);
  border-color: var(--abgi-accent);
}
html[data-theme="dark"]:has(.rdp-page) .ant-select-item-option-selected:not(.ant-select-item-option-disabled) {
  background: var(--abgi-accent-soft);
}
html[data-theme="dark"]:has(.rdp-page) .ant-select-item-option-active:not(.ant-select-item-option-disabled) {
  background: var(--abgi-surface-hover);
}
/* 提示占位与禁用文字保留清晰的主次层级。 */
html[data-theme="dark"]:has(.rdp-page) .ant-select-selection-placeholder {
  color: var(--abgi-text-muted);
}
</style>
