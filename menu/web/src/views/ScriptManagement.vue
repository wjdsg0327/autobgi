<!-- 凯瑟琳工坊页面，提供脚本记录的增删改查与启动入口。 -->
<template>
  <!-- 页面根容器。 -->
  <div class="script-management-page">
    <!-- 背景装饰光斑。 -->
    <div class="bg-circle circle-1"></div>
    <div class="bg-circle circle-2"></div>

    <!-- 主内容容器。 -->
    <div class="main-container">
      <!-- 页面主标题。 -->
      <a-typography-title :level="2" class="page-title">
        <span>✨ 凯瑟琳工坊 ✨</span>
      </a-typography-title>

      <!-- 顶部工具栏卡片。 -->
      <header class="script-topbar pink-card">
        <!-- 左侧标题区。 -->
        <div class="topbar-copy">
          <span class="eyebrow">ABGI Script</span>
          <!-- 标题旁提供凯瑟琳工坊功能说明入口。 -->
          <div class="topbar-title-row">
            <h1>凯瑟琳工坊</h1>
            <!-- 使用问号图标按钮打开功能说明弹窗。 -->
            <a-tooltip title="查看凯瑟琳工坊说明">
              <a-button
                  class="help-icon-button"
                  type="text"
                  shape="circle"
                  aria-label="查看凯瑟琳工坊说明"
                  @click="helpVisible = true"
              >
                <template #icon><QuestionCircleOutlined /></template>
              </a-button>
            </a-tooltip>
          </div>
          <p>管理并启动本机 bat、vbs、python、exe 文件</p>
        </div>
        <!-- 右侧操作区。 -->
        <div class="topbar-actions">
          <a-button class="pink-btn text-btn" @click="goHome">
            <template #icon><ArrowLeftOutlined /></template>
            返回首页
          </a-button>
          <a-button class="pink-btn ghost-btn" :loading="loading" @click="loadScripts">
            <template #icon><ReloadOutlined /></template>
            刷新
          </a-button>
          <!-- 显示文字说明入口，便于快速找到使用指南。 -->
          <a-button class="pink-btn ghost-btn" @click="helpVisible = true">
            <template #icon><QuestionCircleOutlined /></template>
            使用说明
          </a-button>
          <a-button class="pink-btn ghost-btn" @click="openQueueManager">
            工坊队列管理
          </a-button>
          <a-button class="pink-btn ghost-btn" @click="openQueue">
            临时工坊队列
          </a-button>
          <a-button class="pink-btn submit-btn topbar-create-btn" @click="openCreate">
            <template #icon><PlusOutlined /></template>
            新增脚本
          </a-button>
        </div>
      </header>

      <!-- 凯瑟琳工坊功能说明弹窗。 -->
      <a-modal
          v-model:open="helpVisible"
          title="凯瑟琳工坊使用说明"
          :width="680"
          :footer="null"
          wrap-class-name="script-modal"
      >
        <div class="workshop-help">
          <a-alert
              type="info"
              show-icon
              message="把本机程序整理成可重复运行的脚本任务"
              description="凯瑟琳工坊负责记录并启动本机的 BAT、VBS、Python 和 EXE 文件，适合把日常操作整理成一个按钮或一条自动化流程。"
          />

          <!-- 按脚本配置、队列执行、退出码排错和状态联动组织指南。 -->
          <section class="help-section">
            <h3>1. 新增与编辑脚本</h3>
            <ul>
              <li>点击“新增脚本”，填写脚本昵称和路径；保存后可在列表中启动、编辑或删除。脚本昵称不能以 <code>+</code> 开头。</li>
              <li>仅支持本机已存在的 <code>.bat</code>、<code>.vbs</code>、<code>.py</code>、<code>.exe</code> 文件，须填写带盘符的绝对路径，例如 <code>C:\scripts\daily.bat</code>；不支持 UNC 网络路径或 <code>%环境变量%</code>。</li>
              <li>启动参数按 Windows 命令行规则解析，包含空格的参数请使用英文双引号包裹，例如 <code>--name "每日任务 A"</code>。</li>
            </ul>
          </section>

          <section class="help-section">
            <h3>2. 队列执行方式与脚本间隔</h3>
            <ul>
              <li><strong>临时工坊队列：</strong>临时选择至少两个脚本运行；<strong>工坊队列管理：</strong>为队列命名并保存脚本顺序和间隔，方便重复运行及功能联动。两者均可在执行顺序列表中使用“上移”“下移”调整顺序。</li>
              <li><strong>等待程序退出后继续（默认）：</strong>当前程序退出成功后再执行下一项；BetterGI 提权交接时会自动继续跟踪新实例，等待其关闭。</li>
              <li><strong>程序启动后立即继续：</strong>启动成功后即可继续队列，适用于启动后持续运行、无需阻塞队列的 GUI 程序。</li>
              <li><strong>脚本间隔（秒）：</strong>默认从上一个程序成功退出后开始计时；若该脚本选择“程序启动后立即继续”，则从启动成功后开始计时。倒计时结束后启动下一项，<code>0</code> 表示不延迟。</li>
            </ul>
          </section>

          <section class="help-section">
            <h3>3. 退出码与常见问题</h3>
            <p><strong>队列默认仅将退出码 <code>0</code> 视为成功。</strong>BetterGI 的提权交接码 <code>553</code> 会自动识别，无需手动填写。</p>
            <ul>
              <li><strong>为什么“杀进程”后队列停止？</strong><code>taskkill</code> 等命令在目标程序未运行时，可能返回退出码 <code>1</code> 或 <code>128</code>，队列会判定失败并停止。请先查看错误信息及脚本自身日志，确认是否属于正常结束。</li>
              <li>若确认属于正常结束，可在对应脚本编辑页的<strong>允许的退出码</strong>中填入实际返回值，例如 <code>1</code>；多个值用英文逗号分隔，例如 <code>1,128</code>，最多允许 16 个额外退出码。</li>
              <li>对于 BAT 脚本，也可在确认相关情况无需报错后，在脚本末尾加上 <code>exit /b 0</code>，明确返回成功。请避免把真正的执行错误一并忽略。</li>
            </ul>
          </section>

          <section class="help-section">
            <h3>4. 运行状态、控制与功能联动</h3>
            <ul>
              <li>队列运行时会显示当前进度、当前脚本及下一脚本倒计时；遇到异常可查看错误信息，运行中可点击“中止当前队列”。</li>
              <li>状态暂不可查时，可点击“重新查询状态”恢复查询，或选择“结束追踪”。结束追踪仅停止页面跟踪，后台队列可能仍在运行。</li>
              <li>已保存的工坊队列可在凯瑟琳值班表、日志关键词自动化及配置页启动选项中选择，按定时、事件或启动条件自动执行。</li>
            </ul>
          </section>

          <a-button block class="pink-btn submit-btn help-close-button" @click="helpVisible = false">知道了</a-button>
        </div>
      </a-modal>

      <!-- 统计卡片行。 -->
      <div class="stats-cards">
        <div class="stat-card pink-card hover-effect">
          <span class="stat-icon stat-icon-total"><AppstoreOutlined /></span>
          <div class="stat-info">
            <div class="stat-label">脚本总数</div>
            <div class="stat-value">{{ scripts.length }}</div>
            <div class="stat-desc">条脚本记录</div>
          </div>
        </div>
        <div class="stat-card pink-card hover-effect">
          <span class="stat-icon stat-icon-bat"><FileTextOutlined /></span>
          <div class="stat-info">
            <div class="stat-label">BAT 脚本</div>
            <div class="stat-value">{{ countByType('BAT') }}</div>
            <div class="stat-desc">批处理任务</div>
          </div>
        </div>
        <div class="stat-card pink-card hover-effect">
          <span class="stat-icon stat-icon-vbs"><CodeOutlined /></span>
          <div class="stat-info">
            <div class="stat-label">VBS 脚本</div>
            <div class="stat-value">{{ countByType('VBS') }}</div>
            <div class="stat-desc">Windows 脚本</div>
          </div>
        </div>
        <div class="stat-card pink-card hover-effect">
          <span class="stat-icon stat-icon-py"><ThunderboltOutlined /></span>
          <div class="stat-info">
            <div class="stat-label">PY 脚本</div>
            <div class="stat-value">{{ countByType('PY') }}</div>
            <div class="stat-desc">Python 任务</div>
          </div>
        </div>
        <div class="stat-card pink-card hover-effect">
          <span class="stat-icon stat-icon-exe"><PlayCircleOutlined /></span>
          <div class="stat-info">
            <div class="stat-label">EXE 程序</div>
            <div class="stat-value">{{ countByType('EXE') }}</div>
            <div class="stat-desc">可执行程序</div>
          </div>
        </div>
      </div>

      <!-- 主内容卡片。 -->
      <a-card :bordered="false" class="pink-card script-card">
        <a-alert
            type="info"
            show-icon
            class="script-tip"
            message="支持 .bat、.vbs、.py、.exe 文件"
        />

        <!-- 桌面端 / 平板：标准表格 -->
        <a-table
            v-if="!isMobile"
            :data-source="scripts"
            :columns="columns"
            :loading="loading"
            :pagination="{ pageSize: 10, showSizeChanger: true }"
            :locale="{ emptyText: '' }"
            :scroll="{ x: 920 }"
            row-key="id"
            size="middle"
            class="script-table"
        >
          <template #bodyCell="{ column, record }">
            <!-- 将启动入口放在脚本昵称旁，减少跨列点击时选错脚本的情况。 -->
            <template v-if="column.key === 'nickname'">
              <div class="script-name-cell">
                <span class="script-name-text">{{ record.nickname }}</span>
                <a-button
                    class="pink-btn submit-btn script-name-run-btn"
                    size="small"
                    :loading="runningId === record.id"
                    @click="runScript(record)"
                >
                  <template #icon><PlayCircleOutlined /></template>
                  启动
                </a-button>
              </div>
            </template>
            <template v-else-if="column.key === 'type'">
              <a-tag :color="scriptTypeColor(record.path)">{{ scriptType(record.path) }}</a-tag>
            </template>
            <template v-else-if="column.key === 'path'">
              <a-tooltip :title="record.path">
                <span class="script-path">{{ record.path }}</span>
              </a-tooltip>
            </template>
            <template v-else-if="column.key === 'updatedAt'">
              {{ formatDate(record.updatedAt || record.updated_at || record.createdAt || record.created_at) }}
            </template>
            <template v-else-if="column.key === 'actions'">
              <div class="row-actions">
                <div class="primary-actions">
                  <a-button class="pink-btn ghost-btn" size="small" @click="openEdit(record)">
                    <template #icon><EditOutlined /></template>
                    编辑
                  </a-button>
                </div>
                <div class="danger-action-edge">
                  <a-popconfirm title="确定删除这个脚本吗？" ok-text="删除" cancel-text="取消" @confirm="deleteScript(record)">
                    <a-button type="text" danger size="small" class="edge-delete-btn" aria-label="删除脚本">
                      <template #icon><DeleteOutlined /></template>
                      删除
                    </a-button>
                  </a-popconfirm>
                </div>
              </div>
            </template>
          </template>
        </a-table>

        <!-- 手机端：美化卡片列表 -->
        <div v-else class="mobile-script-list">
          <a-spin :spinning="loading">
              <div v-for="record in mobilePaginatedScripts" :key="record.id" class="mobile-script-item">
              <div class="mobile-item-top">
                <span class="mobile-item-name">{{ record.nickname }}</span>
                <a-tag :color="scriptTypeColor(record.path)" class="mobile-type-tag">
                  {{ scriptType(record.path) }}
                </a-tag>
                <!-- 移动端同样将启动入口贴近脚本名称，避免与其他卡片操作混淆。 -->
                <a-button
                    class="pink-btn submit-btn mobile-run-btn"
                    size="small"
                    :loading="runningId === record.id"
                    @click="runScript(record)"
                >
                  <template #icon><PlayCircleOutlined /></template>
                  启动
                </a-button>
              </div>

              <div class="mobile-item-path">{{ record.path }}</div>

              <div class="mobile-item-bottom">
                <span class="mobile-item-time">
                  {{ formatDate(record.updatedAt || record.updated_at || record.createdAt || record.created_at) }}
                </span>
                <div class="mobile-item-actions">
                  <a-button class="pink-btn ghost-btn mobile-edit-btn" size="small" @click="openEdit(record)">
                    <template #icon><EditOutlined /></template>
                    编辑
                  </a-button>
                  <!-- 删除与编辑并排，确认后再删除当前脚本。 -->
                  <a-popconfirm title="确定删除这个脚本吗？" ok-text="删除" cancel-text="取消" @confirm="deleteScript(record)">
                    <a-button type="text" danger size="small" class="mobile-edge-delete-btn" aria-label="删除脚本">
                      <template #icon><DeleteOutlined /></template>
                      删除
                    </a-button>
                  </a-popconfirm>
                </div>
              </div>
            </div>
          </a-spin>

          <div v-if="scripts.length > 0" class="mobile-pagination-wrap">
             <a-pagination
                 simple
                 v-model:current="mobilePage"
                 :page-size="mobilePageSize"
                 :total="scripts.length"
                 class="mobile-pagination"
             />
          </div>
        </div>

        <a-empty v-if="!loading && scripts.length === 0" class="script-empty" description="暂无脚本记录，请先新增脚本" />
      </a-card>
    </div>

    <!-- 持久化工坊队列管理弹窗。 -->
    <a-modal
        v-model:open="queueManagerVisible"
        title="工坊队列管理"
        :width="760"
        :confirm-loading="queueRecordSaving"
        :ok-button-props="{ disabled: queueRecordSaving || queueRecordScriptIds.length < 2 || !isValidQueueDelaySeconds(queueRecordDelaySeconds) }"
        ok-text="保存队列"
        cancel-text="关闭"
        wrap-class-name="script-modal"
        @ok="saveQueueRecord"
        @cancel="closeQueueManager"
    >
      <a-form layout="vertical">
        <a-form-item label="队列名称" required>
          <a-input v-model:value="queueRecordName" maxlength="128" allow-clear placeholder="例如：每日任务链" />
        </a-form-item>
        <a-form-item label="选择脚本" required>
          <a-select
              v-model:value="queueRecordScriptIds"
              mode="multiple"
              :options="queueOptions"
              :disabled="queueRecordSaving"
              class="queue-select"
              placeholder="请选择至少两个脚本"
          />
        </a-form-item>
        <a-form-item label="脚本间隔（秒）">
          <a-input-number
              v-model:value="queueRecordDelaySeconds"
              :min="0"
              :max="maxQueueDelaySeconds"
              :precision="0"
              :disabled="queueRecordSaving"
              class="queue-select"
          />
          <div class="field-help">默认等待上一个程序退出后计时；若该脚本设为“启动后立即继续”，则从启动成功后计时。填 0 表示不延迟。</div>
        </a-form-item>
      </a-form>
      <a-list v-if="selectedQueueRecordScripts.length" bordered size="small" class="queue-list">
        <template #header>执行顺序（可使用箭头调整）</template>
        <a-list-item v-for="(item, index) in selectedQueueRecordScripts" :key="item.id">
          <span>{{ index + 1 }}. {{ item.nickname }}</span>
          <a-space>
            <a-button size="small" :disabled="index === 0 || queueRecordSaving" @click="moveQueueRecordItem(index, -1)">上移</a-button>
            <a-button size="small" :disabled="index === selectedQueueRecordScripts.length - 1 || queueRecordSaving" @click="moveQueueRecordItem(index, 1)">下移</a-button>
          </a-space>
        </a-list-item>
      </a-list>
      <a-divider>已保存队列</a-divider>
      <a-list :data-source="savedQueues" :loading="savedQueuesLoading" bordered>
        <template #renderItem="{ item }">
          <a-list-item>
            <div class="saved-queue-row">
              <div class="saved-queue-meta">
                <strong>{{ item.name }}</strong>
                <span class="queue-record-count">{{ item.scripts?.length || 0 }} 个脚本</span>
                <span class="queue-record-count">间隔 {{ item.delaySeconds ?? 0 }} 秒</span>
              </div>
              <div class="saved-queue-actions">
                <div class="saved-queue-main-actions">
                  <a-button
                      size="small"
                      class="pink-btn submit-btn"
                      :loading="queueRunSubmitting && pendingSavedQueueId === item.id"
                      :disabled="queueRunSubmitting || queueSubmitting || isQueueActive"
                      @click="runSavedQueue(item)"
                  >
                    运行工坊队列
                  </a-button>
                  <a-button size="small" class="pink-btn ghost-btn" @click="editQueueRecord(item)">编辑</a-button>
                </div>
                <a-popconfirm title="确定删除这个工坊队列吗？" ok-text="删除" cancel-text="取消" @confirm="deleteQueueRecord(item)">
                  <a-button type="text" size="small" danger class="edge-delete-btn" aria-label="删除队列">
                    <template #icon><DeleteOutlined /></template>
                    <span class="delete-label">删除</span>
                  </a-button>
                </a-popconfirm>
              </div>
            </div>
          </a-list-item>
        </template>
      </a-list>
      <a-descriptions v-if="queueRunStatus" bordered size="small" :column="1" class="queue-status">
        <a-descriptions-item label="运行队列">{{ queueRunStatus.name || '-' }}</a-descriptions-item>
        <a-descriptions-item label="状态">{{ queueStatusText(queueRunStatus.status) }}</a-descriptions-item>
        <a-descriptions-item label="进度">{{ queueRunStatus.completed || 0 }} / {{ queueRunStatus.total || 0 }}</a-descriptions-item>
        <a-descriptions-item label="脚本间隔">{{ queueRunStatus.delaySeconds ?? 0 }} 秒</a-descriptions-item>
        <a-descriptions-item v-if="queueWaitRemaining(queueRunStatus) !== null" label="下一脚本">约 {{ queueWaitRemaining(queueRunStatus) }} 秒后启动</a-descriptions-item>
        <a-descriptions-item v-if="queueRunStatus.currentNickname" label="当前脚本">{{ queueRunStatus.currentNickname }}</a-descriptions-item>
        <a-descriptions-item v-else-if="queueRunStatus.lastCompletedNickname" label="最近完成脚本">{{ queueRunStatus.lastCompletedNickname }}</a-descriptions-item>
        <a-descriptions-item v-if="queueRunStatus.error" label="错误">{{ queueRunStatus.error }}</a-descriptions-item>
      </a-descriptions>
      <a-alert v-if="queueFailureHint(queueRunStatus)" type="warning" show-icon class="queue-tip" :message="queueFailureHint(queueRunStatus)" />
      <a-button v-if="queueRunStatus && ['queued', 'running'].includes(queueRunStatus.status)" danger block class="queue-abort-button" :loading="queueAbortSubmitting" @click="abortSavedQueue">中止当前队列</a-button>
      <a-button v-if="queueRunStatus?.status === 'unavailable'" block class="queue-abort-button" :loading="savedQueueStatusRetrying" @click="retryQueueStatus('saved')">重新查询状态</a-button>
      <a-popconfirm v-if="queueRunStatus?.status === 'unavailable'" title="确定结束追踪吗？后台队列可能仍在运行。" ok-text="结束追踪" cancel-text="取消" @confirm="forgetQueueStatus('saved')">
        <a-button block class="queue-abort-button">结束追踪</a-button>
      </a-popconfirm>
    </a-modal>

    <!-- 新增和编辑脚本弹窗。 -->
    <a-modal
        v-model:open="formVisible"
        :title="editingId ? '编辑脚本' : '新增脚本'"
        :confirm-loading="saving"
        ok-text="保存"
        cancel-text="取消"
        wrap-class-name="script-modal"
        @ok="saveScript"
        @cancel="closeForm"
    >
      <a-form ref="formRef" :model="form" :rules="rules" layout="vertical" class="script-form">
        <a-form-item label="脚本昵称" name="nickname">
          <a-input v-model:value="form.nickname" allow-clear maxlength="80" class="pink-input" placeholder="例如：每日签到" />
        </a-form-item>
        <a-form-item label="脚本路径" name="path">
          <a-input v-model:value="form.path" allow-clear class="pink-input" placeholder="请输入绝对路径，例如 C:\scripts\daily.py 或 C:\tools\demo.exe" />
          <div class="field-help">只支持已存在的 .bat、.vbs、.py、.exe 普通文件。</div>
        </a-form-item>
        <a-form-item label="启动参数" name="arguments">
          <a-textarea
              v-model:value="form.arguments"
              :rows="3"
              :maxlength="4096"
              show-count
              allow-clear
              class="pink-input"
              placeholder="例如：--startOneDragon 配置名称"
          />
          <div class="field-help">参数按 Windows 命令行规则解析；包含空格的参数请使用双引号包裹。</div>
        </a-form-item>
        <a-form-item label="允许的退出码" name="successExitCodes">
          <a-input
              v-model:value="form.successExitCodes"
              allow-clear
              maxlength="256"
              class="pink-input"
              placeholder="例如：553 或 0,553"
          />
          <div class="field-help">默认仅将退出码 0 视为成功；BetterGI.exe 的提权交接码 553 会自动识别，无需手工填写。其他退出码仅在确认程序正常完成时填写，多个值请用英文逗号分隔。</div>
        </a-form-item>
        <a-form-item label="队列执行方式" name="queueMode">
          <a-select v-model:value="form.queueMode" class="queue-select">
            <a-select-option value="wait_exit">等待程序退出后继续</a-select-option>
            <a-select-option value="after_start">程序启动后立即继续</a-select-option>
          </a-select>
          <div class="field-help">默认等待程序退出。BetterGI 提权交接时会继续跟踪新实例并等待关闭；仅当你希望其他 GUI 程序启动后就运行下一个脚本时，才选择“程序启动后立即继续”。</div>
        </a-form-item>
      </a-form>
    </a-modal>

    <!-- 工坊队列配置和进度弹窗。 -->
    <a-modal
        v-model:open="queueVisible"
        title="工坊队列"
        :confirm-loading="queueSubmitting"
        :ok-button-props="{ disabled: queueScriptIds.length < 2 || queueSubmitting || queueRunSubmitting || isQueueActive || !isValidQueueDelaySeconds(queueDelaySeconds) }"
        ok-text="运行工坊队列"
        cancel-text="关闭"
        wrap-class-name="script-modal"
        @ok="startQueue"
        @cancel="closeQueue"
    >
      <a-alert
          type="info"
          show-icon
          message="请选择至少两个脚本；队列按下方顺序及每个脚本的执行方式运行。"
          class="queue-tip"
      />
      <a-select
          v-model:value="queueScriptIds"
          mode="multiple"
          class="queue-select"
          :options="queueOptions"
          :disabled="queueSubmitting || queueStatus?.status === 'running' || queueStatus?.status === 'queued'"
          placeholder="请选择要连续运行的脚本"
      />
      <a-form layout="vertical" class="queue-delay-form">
        <a-form-item label="脚本间隔（秒）">
          <a-input-number
              v-model:value="queueDelaySeconds"
              :min="0"
              :max="maxQueueDelaySeconds"
              :precision="0"
              :disabled="queueSubmitting || isQueueActive"
              class="queue-select"
          />
          <div class="field-help">默认等待上一个程序退出后计时；若该脚本设为“启动后立即继续”，则从启动成功后计时。填 0 表示不延迟。</div>
        </a-form-item>
      </a-form>
      <a-list v-if="selectedQueueScripts.length" bordered size="small" class="queue-list">
        <template #header>执行顺序（可使用箭头调整）</template>
        <a-list-item v-for="(item, index) in selectedQueueScripts" :key="item.id">
          <span>{{ index + 1 }}. {{ item.nickname }}</span>
          <a-space>
            <a-button size="small" :disabled="index === 0 || queueSubmitting" @click="moveQueueItem(index, -1)">上移</a-button>
            <a-button size="small" :disabled="index === selectedQueueScripts.length - 1 || queueSubmitting" @click="moveQueueItem(index, 1)">下移</a-button>
          </a-space>
        </a-list-item>
      </a-list>
      <a-descriptions v-if="queueStatus" bordered size="small" :column="1" class="queue-status">
        <a-descriptions-item label="状态">{{ queueStatusLabel }}</a-descriptions-item>
        <a-descriptions-item label="进度">{{ queueStatus.completed }} / {{ queueStatus.total }}</a-descriptions-item>
        <a-descriptions-item label="脚本间隔">{{ queueStatus.delaySeconds ?? 0 }} 秒</a-descriptions-item>
        <a-descriptions-item v-if="queueWaitRemaining(queueStatus) !== null" label="下一脚本">约 {{ queueWaitRemaining(queueStatus) }} 秒后启动</a-descriptions-item>
        <a-descriptions-item v-if="queueStatus.currentNickname" label="当前脚本">{{ queueStatus.currentNickname }}</a-descriptions-item>
        <a-descriptions-item v-else-if="queueStatus.lastCompletedNickname" label="最近完成脚本">{{ queueStatus.lastCompletedNickname }}</a-descriptions-item>
        <a-descriptions-item v-if="queueStatus.error" label="错误">{{ queueStatus.error }}</a-descriptions-item>
      </a-descriptions>
      <a-alert v-if="queueFailureHint(queueStatus)" type="warning" show-icon class="queue-tip" :message="queueFailureHint(queueStatus)" />
      <a-space v-if="queueStatus && ['queued', 'running', 'unavailable'].includes(queueStatus.status)" class="queue-control-actions">
        <a-button v-if="['queued', 'running'].includes(queueStatus.status)" danger :loading="temporaryQueueAbortSubmitting" @click="abortQueue">中止当前队列</a-button>
        <a-button v-else :loading="queueStatusRetrying" @click="retryQueueStatus('temporary')">重新查询状态</a-button>
        <a-popconfirm v-if="queueStatus.status === 'unavailable'" title="确定结束追踪吗？后台队列可能仍在运行。" ok-text="结束追踪" cancel-text="取消" @confirm="forgetQueueStatus('temporary')">
          <a-button>结束追踪</a-button>
        </a-popconfirm>
      </a-space>
    </a-modal>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { message } from 'ant-design-vue'
import {
  AppstoreOutlined,
  ArrowLeftOutlined,
  CodeOutlined,
  DeleteOutlined,
  EditOutlined,
  FileTextOutlined,
  PlayCircleOutlined,
  PlusOutlined,
  QuestionCircleOutlined,
  ReloadOutlined,
  ThunderboltOutlined
} from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'

const router = useRouter()
const scripts = ref([])
const loading = ref(false)
const saving = ref(false)
const helpVisible = ref(false)
const runningId = ref(null)
const formVisible = ref(false)
const editingId = ref(null)
const formRef = ref(null)
// 中文注释：编辑弹窗会话代次用于隔离迟到保存响应，避免关闭或切换表单后误操作新会话。
let formSessionId = 0
const isMobile = ref(false)
// 移动端分页独立保存当前页，桌面端继续由 a-table 管理分页。
const mobilePage = ref(1)
const mobilePageSize = 10
const queueVisible = ref(false)
const queueScriptIds = ref([])
const queueDelaySeconds = ref(0)
const queueSubmitting = ref(false)
const queueStatus = ref(null)
const temporaryQueueAbortSubmitting = ref(false)
const queueStatusRetrying = ref(false)
let mobileMediaQuery = null
const queueManagerVisible = ref(false)
const savedQueues = ref([])
const savedQueuesLoading = ref(false)
const queueRecordSaving = ref(false)
const queueRecordId = ref(null)
const queueRecordName = ref('')
const queueRecordScriptIds = ref([])
const queueRecordDelaySeconds = ref(0)
const maxQueueDelaySeconds = 86400
const queueRunStatus = ref(null)
const queueRunSubmitting = ref(false)
const pendingSavedQueueId = ref(null)
const queueAbortSubmitting = ref(false)
const savedQueueStatusRetrying = ref(false)
const queuePollState = {
  temporary: { timer: null, generation: 0 },
  saved: { timer: null, generation: 0 }
}
const queueStorageKeys = {
  temporary: 'scriptManagementTemporaryQueueStatus',
  saved: 'scriptManagementSavedQueueStatus'
}
let pageDisposed = false

// 刷新或删除后将移动端页码限制在有效范围，避免末页删除后出现空白页。
watch(() => scripts.value.length, () => {
  const maxPage = Math.max(1, Math.ceil(scripts.value.length / mobilePageSize))
  if (mobilePage.value > maxPage) mobilePage.value = maxPage
})

const form = reactive({ nickname: '', path: '', arguments: '', successExitCodes: '', queueMode: 'wait_exit' })
const rules = {
  nickname: [
    { required: true, whitespace: true, message: '请输入脚本昵称' },
    { validator: (_, value) => value && !String(value).trim().startsWith('+') ? Promise.resolve() : Promise.reject(new Error('脚本昵称不能以 + 开头')) }
  ],
  path: [
    { required: true, whitespace: true, message: '请输入脚本路径' },
    { validator: (_, value) => isSupportedPath(value) ? Promise.resolve() : Promise.reject(new Error('请输入绝对路径及 .bat、.vbs、.py 或 .exe 文件')) }
  ],
  successExitCodes: [
    { validator: (_, value) => isValidSuccessExitCodes(value) ? Promise.resolve() : Promise.reject(new Error('请用英文逗号分隔 0 到 4294967295 之间的整数，最多 16 个额外退出码')) }
  ],
  queueMode: [
    { required: true, message: '请选择队列执行方式' },
    { validator: (_, value) => ['wait_exit', 'after_start'].includes(value) ? Promise.resolve() : Promise.reject(new Error('队列执行方式无效')) }
  ]
}

const columns = [
  { title: '昵称', dataIndex: 'nickname', key: 'nickname', width: 260 },
  { title: '脚本路径', dataIndex: 'path', key: 'path', responsive: ['md'] },
  { title: '类型', dataIndex: 'path', key: 'type', width: 110, responsive: ['md'] },
  { title: '更新时间', dataIndex: 'updatedAt', key: 'updatedAt', width: 190, responsive: ['md'] },
  { title: '操作', key: 'actions', width: 150 }
]

const queueOptions = computed(() => scripts.value.map(item => ({ label: item.nickname, value: item.id })))
const selectedQueueScripts = computed(() => queueScriptIds.value.map(id => scripts.value.find(item => item.id === id)).filter(Boolean))
const selectedQueueRecordScripts = computed(() => queueRecordScriptIds.value.map(id => scripts.value.find(item => item.id === id)).filter(Boolean))
// 移动端卡片只渲染当前页切片，分页控件与桌面端共享同一份脚本数据。
const mobilePaginatedScripts = computed(() => {
  const start = (mobilePage.value - 1) * mobilePageSize
  return scripts.value.slice(start, start + mobilePageSize)
})
const queueStatusLabel = computed(() => queueStatusText(queueStatus.value?.status))
const queueStatusText = (status) => ({ queued: '等待启动', running: '运行中', completed: '已完成', failed: '执行失败', aborted: '已中止', unavailable: '状态暂不可查' }[status] || '未开始')
const isValidQueueDelaySeconds = (value) => value !== null && value !== undefined && value !== '' && Number.isInteger(Number(value)) && Number(value) >= 0 && Number(value) <= maxQueueDelaySeconds
const queueWaitRemaining = (status) => {
  if (status?.status !== 'running' || !status?.nextStartAt) return null
  const deadline = Date.parse(status.nextStartAt)
  if (!Number.isFinite(deadline)) return null
  return Math.max(0, Math.ceil((deadline - Date.now()) / 1000))
}
const isQueueActive = computed(() => [queueStatus.value, queueRunStatus.value].some(status => ['queued', 'running', 'unavailable'].includes(status?.status)))
const queueFailureHint = (status) => {
  if (status?.status !== 'failed') return ''
  const exitCode = String(status.error || '').match(/(?:exit status|退出码)\s*[:：]?\s*(-?\d+)/i)?.[1]
  if (exitCode) return `目标程序返回非零退出码 ${exitCode}，队列因此停止。请先检查程序自身日志；若确认这是正常结束，可在脚本编辑页将其加入“允许的退出码”。`
  return '队列已停止，请检查上方错误信息和脚本自身日志。'
}

const syncMobileState = () => {
  isMobile.value = Boolean(mobileMediaQuery?.matches)
}

const goHome = () => router.push('/')

const normalizeList = (payload) => {
  if (Array.isArray(payload)) return payload
  if (Array.isArray(payload?.data)) return payload.data
  if (Array.isArray(payload?.items)) return payload.items
  if (Array.isArray(payload?.data?.items)) return payload.data.items
  return []
}

const normalizeScriptDisplayName = (item) => {
  const nickname = String(item?.nickname ?? item?.Nickname ?? item?.name ?? '').trim()
  if (nickname) return nickname
  const path = String(item?.path ?? item?.Path ?? '').trim().replace(/[\\/]+$/, '')
  const parts = path.split(/[\\/]/)
  const id = item?.id ?? item?.ID
  return parts[parts.length - 1] || (id ? `脚本${id}` : '未命名脚本')
}

const normalizeScript = (item) => ({
  ...item,
  id: item?.id ?? item?.ID,
  nickname: normalizeScriptDisplayName(item),
  path: item?.path ?? item?.Path ?? '',
  successExitCodes: item?.successExitCodes ?? item?.SuccessExitCodes ?? '',
  queueMode: item?.queueMode ?? item?.QueueMode ?? 'wait_exit'
})

const loadScripts = async () => {
  loading.value = true
  try {
    const result = await apiMethods.getScriptManagementList()
    // 仅接受已知响应结构，格式错误时保留上次成功列表，避免误显示为空。
    const validResponse = Array.isArray(result)
      || Array.isArray(result?.data)
      || Array.isArray(result?.items)
      || Array.isArray(result?.data?.items)
    if (!validResponse) throw new Error('脚本列表响应格式无效')
    scripts.value = normalizeList(result).map(normalizeScript)
  } catch (error) {
    // 刷新失败保留已有脚本数据，并提示用户可以再次刷新。
    message.error(error?.error || error?.message || '加载脚本列表失败')
  } finally {
    loading.value = false
  }
}

const isSupportedPath = (value) => {
  const path = String(value || '').trim()
  if (!path || path.includes('\0') || path.includes('%') || path.startsWith('\\\\') || path.startsWith('\\\\.\\')) return false
  if (!/^[A-Za-z]:[\\/]/.test(path)) return false
  return /\.(bat|vbs|py|exe)$/i.test(path)
}

const isValidSuccessExitCodes = (value) => {
  const raw = String(value ?? '').trim()
  if (!raw) return true
  const codes = raw.split(',')
  const valid = codes.every(part => {
    const code = part.trim()
    if (!/^\d+$/.test(code)) return false
    const number = Number(code)
    return Number.isSafeInteger(number) && number <= 4294967295
  })
  return valid && new Set(codes.map(part => Number(part.trim())).filter(code => code !== 0)).size <= 16
}

const scriptType = (path) => {
  const ext = String(path || '').split('.').pop()?.toLowerCase()
  return ext ? ext.toUpperCase() : '未知'
}

const countByType = (ext) => scripts.value.filter(item => scriptType(item.path) === ext).length
const scriptTypeColor = (path) => ({ BAT: 'orange', VBS: 'purple', PY: 'blue', EXE: 'green' }[scriptType(path)] || 'default')

const formatDate = (value) => {
  if (!value) return '-'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? String(value) : date.toLocaleString('zh-CN', { hour12: false })
}

const openCreate = () => {
  formSessionId += 1
  saving.value = false
  editingId.value = null
  form.nickname = ''
  form.path = ''
  form.arguments = ''
  form.successExitCodes = ''
  form.queueMode = 'wait_exit'
  formVisible.value = true
}

const openEdit = (record) => {
  formSessionId += 1
  saving.value = false
  editingId.value = record.id
  form.nickname = record.nickname || ''
  form.path = record.path || ''
  form.arguments = record.arguments || ''
  form.successExitCodes = record.successExitCodes || ''
  form.queueMode = record.queueMode || 'wait_exit'
  formVisible.value = true
}

const closeForm = () => {
  formSessionId += 1
  saving.value = false
  formVisible.value = false
  editingId.value = null
  formRef.value?.clearValidate()
}

const saveScript = async () => {
  const requestSessionId = formSessionId
  try {
    await formRef.value?.validate()
  } catch (_) {
    return
  }
  // 中文注释：校验期间若弹窗已关闭或切换，丢弃旧会话的待提交表单。
  if (requestSessionId !== formSessionId || !formVisible.value) return
  saving.value = true
  try {
    const payload = {
      nickname: form.nickname.trim(),
      path: form.path.trim(),
      arguments: form.arguments.trim(),
      successExitCodes: form.successExitCodes.trim(),
      queueMode: form.queueMode
    }
    if (editingId.value !== null && editingId.value !== undefined) {
      await apiMethods.updateScriptManagement({ id: editingId.value, ...payload })
      message.success('脚本已更新')
    } else {
      await apiMethods.createScriptManagement(payload)
      message.success('脚本已新增')
    }
    // 中文注释：列表刷新始终执行，只有发起请求的弹窗会话可被当前保存关闭。
    if (requestSessionId === formSessionId) closeForm()
    await loadScripts()
  } catch (error) {
    message.error(error?.error || error?.message || '保存脚本失败')
  } finally {
    // 中文注释：旧请求不能清除新编辑弹窗自己的保存状态。
    if (requestSessionId === formSessionId) saving.value = false
  }
}

const deleteScript = async (record) => {
  try {
    await apiMethods.deleteScriptManagement(record.id)
    message.success('脚本已删除')
    await loadScripts()
  } catch (error) {
    message.error(error?.error || error?.message || '删除脚本失败')
  }
}

const runScript = async (record) => {
  runningId.value = record.id
  try {
    // 启动接口按 JSON 对象接收脚本编号，避免将裸数字绑定为无效请求。
    await apiMethods.runScriptManagement({ id: record.id })
    message.success(`已启动：${record.nickname}`)
  } catch (error) {
    message.error(error?.error || error?.message || '启动脚本失败')
  } finally {
    runningId.value = null
  }
}

const clearQueueTimer = (kind) => {
  const state = queuePollState[kind]
  if (state?.timer) {
    clearTimeout(state.timer)
    state.timer = null
  }
}

const persistQueueStatus = (kind, status) => {
  if (typeof window === 'undefined' || !window.sessionStorage) return
  const key = queueStorageKeys[kind]
  if (!key) return
  if (!status || !['queued', 'running', 'unavailable'].includes(status.status)) {
    window.sessionStorage.removeItem(key)
    return
  }
  window.sessionStorage.setItem(key, JSON.stringify(status))
}

const readPersistedQueueStatus = (kind) => {
  if (typeof window === 'undefined' || !window.sessionStorage) return null
  const key = queueStorageKeys[kind]
  if (!key) return null
  try {
    const raw = window.sessionStorage.getItem(key)
    return raw ? JSON.parse(raw) : null
  } catch (_) {
    return null
  }
}

const applyQueueStatus = (kind, nextStatus, generation) => {
  if (pageDisposed || queuePollState[kind].generation !== generation) return
  if (kind === 'temporary') {
    queueStatus.value = nextStatus
  } else {
    queueRunStatus.value = nextStatus
  }
  persistQueueStatus(kind, nextStatus)
}

const pollQueueStatus = async (kind, runId, generation) => {
  clearQueueTimer(kind)
  if (pageDisposed || queuePollState[kind].generation !== generation || !runId) return
  try {
    const fetcher = apiMethods.getScriptManagementQueueStatus
    const res = await fetcher(runId)
    const statusData = res?.data ?? res
    if (!statusData || pageDisposed || queuePollState[kind].generation !== generation) return
    applyQueueStatus(kind, statusData, generation)
    if (['queued', 'running'].includes(statusData.status)) {
      queuePollState[kind].timer = setTimeout(() => {
        pollQueueStatus(kind, runId, generation)
      }, 1000)
    }
  } catch (error) {
    if (pageDisposed || queuePollState[kind].generation !== generation) return
    const current = kind === 'temporary' ? queueStatus.value : queueRunStatus.value
    const unavailableStatus = {
      ...(current || { id: runId }),
      id: current?.id || runId,
      status: 'unavailable',
      error: error?.error || error?.message || '无法查询队列状态'
    }
    applyQueueStatus(kind, unavailableStatus, generation)
  }
}

const retryQueueStatus = async (kind) => {
  const current = kind === 'temporary' ? queueStatus.value : queueRunStatus.value
  const runId = current?.id || current?.runId
  if (!runId) return
  if (kind === 'temporary') {
    queueStatusRetrying.value = true
  } else {
    savedQueueStatusRetrying.value = true
  }
  const generation = ++queuePollState[kind].generation
  try {
    await pollQueueStatus(kind, runId, generation)
  } finally {
    if (kind === 'temporary') {
      queueStatusRetrying.value = false
    } else {
      savedQueueStatusRetrying.value = false
    }
  }
}

const forgetQueueStatus = (kind) => {
  clearQueueTimer(kind)
  queuePollState[kind].generation += 1
  if (kind === 'temporary') {
    queueStatus.value = null
  } else {
    queueRunStatus.value = null
  }
  persistQueueStatus(kind, null)
}

const openQueue = () => {
  queueVisible.value = true
}

const closeQueue = () => {
  queueVisible.value = false
}

const moveQueueItem = (index, delta) => {
  const target = index + delta
  if (target < 0 || target >= queueScriptIds.value.length) return
  const copy = [...queueScriptIds.value]
  const [moved] = copy.splice(index, 1)
  copy.splice(target, 0, moved)
  queueScriptIds.value = copy
}

const startQueue = async () => {
  if (queueScriptIds.value.length < 2 || !isValidQueueDelaySeconds(queueDelaySeconds.value)) return
  queueSubmitting.value = true
  const generation = ++queuePollState.temporary.generation
  try {
    const res = await apiMethods.queueScriptManagement({
      scriptIds: [...queueScriptIds.value],
      delaySeconds: Number(queueDelaySeconds.value)
    })
    const created = res?.data ?? res
    applyQueueStatus('temporary', created, generation)
    message.success('临时工坊队列已启动')
    const runId = created?.id || created?.runId
    if (runId && ['queued', 'running'].includes(created?.status)) {
      pollQueueStatus('temporary', runId, generation)
    }
  } catch (error) {
    message.error(error?.error || error?.message || '启动工坊队列失败')
  } finally {
    queueSubmitting.value = false
  }
}

const abortQueue = async () => {
  const runId = queueStatus.value?.id || queueStatus.value?.runId
  if (!runId) return
  temporaryQueueAbortSubmitting.value = true
  try {
    await apiMethods.abortScriptManagementQueue(runId)
    message.success('已发送中止指令')
    await pollQueueStatus('temporary', runId, queuePollState.temporary.generation)
  } catch (error) {
    message.error(error?.error || error?.message || '中止队列失败')
  } finally {
    temporaryQueueAbortSubmitting.value = false
  }
}

const openQueueManager = async () => {
  queueManagerVisible.value = true
  queueRecordId.value = null
  queueRecordName.value = ''
  queueRecordScriptIds.value = []
  queueRecordDelaySeconds.value = 0
  await loadSavedQueues()
}

const closeQueueManager = () => {
  queueManagerVisible.value = false
}

const loadSavedQueues = async () => {
  savedQueuesLoading.value = true
  try {
    const result = await apiMethods.getScriptManagementQueues()
    const list = Array.isArray(result) ? result : Array.isArray(result?.data) ? result.data : []
    savedQueues.value = list.map(queue => ({
      ...queue,
      scripts: Array.isArray(queue.scripts) ? queue.scripts : [],
      delaySeconds: Number(queue.delaySeconds ?? queue.DelaySeconds ?? 0)
    }))
  } catch (error) {
    savedQueues.value = []
    message.error(error?.error || error?.message || '加载工坊队列失败')
  } finally {
    savedQueuesLoading.value = false
  }
}

const moveQueueRecordItem = (index, delta) => {
  const target = index + delta
  if (target < 0 || target >= queueRecordScriptIds.value.length) return
  const copy = [...queueRecordScriptIds.value]
  const [moved] = copy.splice(index, 1)
  copy.splice(target, 0, moved)
  queueRecordScriptIds.value = copy
}

const editQueueRecord = (queue) => {
  queueRecordId.value = queue.id
  queueRecordName.value = queue.name || ''
  queueRecordScriptIds.value = (queue.scripts || []).map(item => item?.id ?? item)
  queueRecordDelaySeconds.value = Number(queue.delaySeconds ?? queue.DelaySeconds ?? 0)
}

const saveQueueRecord = async () => {
  if (!String(queueRecordName.value || '').trim()) {
    message.warning('请输入队列名称')
    return
  }
  if (queueRecordScriptIds.value.length < 2 || !isValidQueueDelaySeconds(queueRecordDelaySeconds.value)) return
  queueRecordSaving.value = true
  try {
    const payload = {
      name: queueRecordName.value.trim(),
      scriptIds: [...queueRecordScriptIds.value],
      delaySeconds: Number(queueRecordDelaySeconds.value)
    }
    if (queueRecordId.value !== null && queueRecordId.value !== undefined) {
      await apiMethods.updateScriptManagementQueue({ id: queueRecordId.value, ...payload })
      message.success('工坊队列已更新')
    } else {
      await apiMethods.createScriptManagementQueue(payload)
      message.success('工坊队列已保存')
    }
    queueRecordId.value = null
    queueRecordName.value = ''
    queueRecordScriptIds.value = []
    queueRecordDelaySeconds.value = 0
    await loadSavedQueues()
  } catch (error) {
    message.error(error?.error || error?.message || '保存工坊队列失败')
  } finally {
    queueRecordSaving.value = false
  }
}

const deleteQueueRecord = async (queue) => {
  try {
    await apiMethods.deleteScriptManagementQueue(queue.id)
    message.success('工坊队列已删除')
    if (queueRecordId.value === queue.id) {
      queueRecordId.value = null
      queueRecordName.value = ''
      queueRecordScriptIds.value = []
      queueRecordDelaySeconds.value = 0
    }
    await loadSavedQueues()
  } catch (error) {
    message.error(error?.error || error?.message || '删除工坊队列失败')
  }
}

const runSavedQueue = async (queue) => {
  queueRunSubmitting.value = true
  pendingSavedQueueId.value = queue.id
  const generation = ++queuePollState.saved.generation
  try {
    const res = await apiMethods.runScriptManagementQueue(queue.id)
    const created = res?.data ?? res
    applyQueueStatus('saved', created, generation)
    message.success(`已启动队列：${queue.name}`)
    const runId = created?.id || created?.runId
    if (runId && ['queued', 'running'].includes(created?.status)) {
      pollQueueStatus('saved', runId, generation)
    }
  } catch (error) {
    message.error(error?.error || error?.message || '运行工坊队列失败')
  } finally {
    queueRunSubmitting.value = false
    pendingSavedQueueId.value = null
  }
}

const abortSavedQueue = async () => {
  const runId = queueRunStatus.value?.id || queueRunStatus.value?.runId
  if (!runId) return
  queueAbortSubmitting.value = true
  try {
    await apiMethods.abortScriptManagementQueue(runId)
    message.success('已发送中止指令')
    await pollQueueStatus('saved', runId, queuePollState.saved.generation)
  } catch (error) {
    message.error(error?.error || error?.message || '中止工坊队列失败')
  } finally {
    queueAbortSubmitting.value = false
  }
}

onMounted(() => {
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    mobileMediaQuery = window.matchMedia('(max-width: 768px)')
    syncMobileState()
    if (typeof mobileMediaQuery.addEventListener === 'function') {
      mobileMediaQuery.addEventListener('change', syncMobileState)
    } else if (typeof mobileMediaQuery.addListener === 'function') {
      mobileMediaQuery.addListener(syncMobileState)
    }
  }

  const persistedTemp = readPersistedQueueStatus('temporary')
  if (persistedTemp && ['queued', 'running', 'unavailable'].includes(persistedTemp.status)) {
    queueStatus.value = persistedTemp
    const gen = ++queuePollState.temporary.generation
    const runId = persistedTemp.id || persistedTemp.runId
    if (runId && ['queued', 'running'].includes(persistedTemp.status)) {
      pollQueueStatus('temporary', runId, gen)
    }
  }

  const persistedSaved = readPersistedQueueStatus('saved')
  if (persistedSaved && ['queued', 'running', 'unavailable'].includes(persistedSaved.status)) {
    queueRunStatus.value = persistedSaved
    const gen = ++queuePollState.saved.generation
    const runId = persistedSaved.id || persistedSaved.runId
    if (runId && ['queued', 'running'].includes(persistedSaved.status)) {
      pollQueueStatus('saved', runId, gen)
    }
  }

  loadScripts()
})

onUnmounted(() => {
  pageDisposed = true
  clearQueueTimer('temporary')
  clearQueueTimer('saved')
  if (mobileMediaQuery) {
    if (typeof mobileMediaQuery.removeEventListener === 'function') {
      mobileMediaQuery.removeEventListener('change', syncMobileState)
    } else if (typeof mobileMediaQuery.removeListener === 'function') {
      mobileMediaQuery.removeListener(syncMobileState)
    }
  }
})
</script>

<style scoped>
.script-management-page {
  position: relative;
  min-height: 100vh;
  padding: 24px 20px 48px;
  background: linear-gradient(155deg, #fff5f8 0%, #fdf2f8 48%, #f8f7ff 100%);
  overflow-x: clip;
}

.bg-circle {
  position: fixed;
  border-radius: 50%;
  pointer-events: none;
  filter: blur(56px);
  opacity: 0.55;
  z-index: 0;
}

.circle-1 {
  width: 280px;
  height: 280px;
  top: -70px;
  right: -60px;
  background: #fbcfe8;
}

.circle-2 {
  width: 240px;
  height: 240px;
  bottom: 40px;
  left: -80px;
  background: #e9d5ff;
}

.main-container {
  position: relative;
  z-index: 1;
  max-width: 1240px;
  margin: 0 auto;
}

.page-title {
  text-align: center;
  margin-bottom: 18px;
}

.pink-card {
  background: rgba(255, 255, 255, 0.92);
  backdrop-filter: blur(14px);
  border: 1px solid rgba(244, 114, 182, 0.24);
  border-radius: 20px;
  box-shadow:
      0 10px 28px rgba(219, 39, 119, 0.08),
      inset 0 1px 0 rgba(255, 255, 255, 0.85);
}

.script-topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 18px 22px;
  margin-bottom: 18px;
}

.eyebrow {
  display: inline-block;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.05em;
  color: #db2777;
  margin-bottom: 4px;
}

.topbar-title-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.topbar-title-row h1 {
  margin: 0;
  font-size: 22px;
  line-height: 1.3;
  color: #3f1d2e;
}

.topbar-copy p {
  margin: 4px 0 0;
  font-size: 13px;
  color: #6b7280;
}

.topbar-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 10px;
}

.stats-cards {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 14px;
  margin-bottom: 18px;
}

.stat-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 14px 16px;
}

.stat-icon {
  width: 40px;
  height: 40px;
  border-radius: 12px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 18px;
  flex-shrink: 0;
}

.stat-icon-total { background: #fce7f3; color: #db2777; }
.stat-icon-bat { background: #ffedd5; color: #ea580c; }
.stat-icon-vbs { background: #f3e8ff; color: #7e22ce; }
.stat-icon-py { background: #dbeafe; color: #2563eb; }
.stat-icon-exe { background: #dcfce7; color: #16a34a; }

.stat-label { font-size: 12px; color: #6b7280; }
.stat-value { font-size: 20px; font-weight: 700; line-height: 1.25; color: #1f2937; }
.stat-desc { font-size: 11px; color: #9ca3af; }

.script-card {
  border-radius: 20px;
}

.script-tip,
.queue-tip {
  margin-bottom: 14px;
  border-radius: 12px;
}

.script-path {
  display: inline-block;
  max-width: 340px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  vertical-align: bottom;
}

.queue-select {
  width: 100%;
}

.field-help {
  margin-top: 6px;
  font-size: 12px;
  line-height: 1.5;
  color: #6b7280;
}

.queue-list,
.queue-status,
.queue-delay-form {
  margin-top: 14px;
}

.saved-queue-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  width: 100%;
}

.saved-queue-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.saved-queue-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.saved-queue-main-actions {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 6px;
}

.queue-record-count {
  font-size: 12px;
  color: #6b7280;
}

.queue-abort-button {
  margin-top: 10px;
}

.queue-control-actions {
  margin-top: 12px;
  display: flex;
  flex-wrap: wrap;
}

/* 长篇指南独立滚动，窄屏下路径和命令允许换行。 */
.workshop-help {
  max-height: 70vh;
  overflow-y: auto;
  overflow-wrap: anywhere;
}

.help-section {
  margin-top: 14px;
}

.help-section h3 {
  margin-bottom: 4px;
  font-size: 15px;
  color: var(--abgi-text, #3f1d2e);
}

.help-section p,
.help-section ul {
  margin: 0 0 6px;
  color: var(--abgi-text-secondary, #4b5563);
  font-size: 13px;
  line-height: 1.75;
}

/* 列表、重点和行内命令沿用粉色卡片主题，并兼容深色主题。 */
.help-section ul {
  padding-left: 20px;
}

.help-section li + li {
  margin-top: 6px;
}

.help-section strong {
  color: var(--abgi-text, #3f1d2e);
}

.help-section code {
  padding: 1px 4px;
  border-radius: 4px;
  background: var(--abgi-accent-soft, #fdf2f8);
  color: var(--abgi-accent-text, #9d174d);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  white-space: normal;
}

.help-close-button {
  margin-top: 16px;
}

.script-empty {
  padding: 28px 0 12px;
}

@media (max-width: 768px) {
  .script-management-page {
    padding: 12px 12px 32px;
  }

  .page-title {
    font-size: 20px;
    margin-bottom: 12px;
  }

  .script-topbar {
    flex-direction: column;
    align-items: stretch;
    gap: 12px;
    padding: 14px;
    border-radius: 16px;
    background: linear-gradient(165deg, rgba(255, 255, 255, 0.96), rgba(253, 242, 248, 0.92));
  }

  .topbar-title-row h1 {
    font-size: 19px;
  }

  .topbar-actions {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
    justify-content: stretch;
  }

  .topbar-actions :last-child {
    grid-column: 1 / -1;
  }

  .topbar-actions :deep(.ant-btn) {
    width: 100%;
    height: 36px;
    border-radius: 11px;
    padding-inline: 10px;
    font-size: 13px;
    font-weight: 500;
  }

  .stats-cards {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
    margin-bottom: 14px;
  }

  .stats-cards > .stat-card:last-child {
    grid-column: 1 / -1;
  }

  .stat-card {
    padding: 11px 12px;
    gap: 10px;
    border-radius: 16px;
    background: linear-gradient(155deg, rgba(255, 255, 255, 0.95), rgba(255, 248, 252, 0.9));
  }

  .stat-icon {
    width: 36px;
    height: 36px;
    border-radius: 11px;
    font-size: 16px;
  }

  .stat-value {
    font-size: 18px;
    color: #3f1d2e;
  }

  .script-card {
    border-radius: 16px;
  }

  .script-card :deep(.ant-card-body) {
    padding: 12px;
  }

  .saved-queue-row {
    flex-direction: column;
    align-items: stretch;
    gap: 8px;
  }

  .saved-queue-actions {
    width: 100%;
  }

  .saved-queue-actions .delete-label {
    display: none;
  }

  .script-modal :deep(.ant-modal) {
    max-width: calc(100vw - 20px);
    margin: 12px auto;
  }

  .script-modal :deep(.ant-modal-body) {
    max-height: 72vh;
    overflow-y: auto;
    padding: 14px;
  }
}
</style>

<style>
.script-management-page .script-card .ant-table,
.script-management-page .script-card .ant-table-container,
.script-management-page .script-card .ant-table-content,
.script-management-page .script-card table {
  background: transparent !important;
  border-collapse: separate !important;
  border-spacing: 0 !important;
}

.script-management-page .script-card .ant-table-thead > tr > th {
  background: #fdf2f8 !important;
  color: #4b283a !important;
  font-weight: 600 !important;
  border-bottom: 1px solid rgba(244, 114, 182, 0.26) !important;
}

.script-management-page .script-card .ant-table-tbody > tr > td {
  background: #ffffff !important;
  border-bottom: 1px solid #fce7f3 !important;
  vertical-align: middle !important;
}

.script-management-page .script-card .ant-table-tbody > tr:hover > td {
  background: #fff8fb !important;
}

/* 桌面端将昵称和启动按钮放在同一个紧凑单元格中。 */
.script-management-page .script-name-cell {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.script-management-page .script-name-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: #3f1d2e;
  font-weight: 600;
}

.script-management-page .script-name-run-btn {
  flex-shrink: 0;
}

.script-management-page .script-card .ant-table-measure-row,
.script-management-page .script-card .ant-table-measure-row > td {
  height: 0 !important;
  min-height: 0 !important;
  padding: 0 !important;
  border: 0 !important;
  background: transparent !important;
  font-size: 0 !important;
  line-height: 0 !important;
}

.script-management-page .row-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  width: 100%;
}

.script-management-page .primary-actions {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.script-management-page .primary-actions .submit-btn.ant-btn,
.script-management-page .topbar-create-btn.ant-btn,
.script-management-page .script-name-run-btn.ant-btn,
.script-management-page .mobile-run-btn.ant-btn {
  background: linear-gradient(135deg, #ec4899 0%, #db2777 100%) !important;
  border: none !important;
  color: #ffffff !important;
  box-shadow: 0 4px 12px rgba(219, 39, 119, 0.22);
}

.script-management-page .primary-actions .submit-btn.ant-btn:hover,
.script-management-page .topbar-create-btn.ant-btn:hover,
.script-management-page .script-name-run-btn.ant-btn:hover,
.script-management-page .mobile-run-btn.ant-btn:hover {
  background: linear-gradient(135deg, #f472b6 0%, #ec4899 100%) !important;
  color: #ffffff !important;
}

.script-management-page .primary-actions .ghost-btn.ant-btn,
.script-management-page .mobile-edit-btn.ant-btn {
  background: #fff5fa !important;
  border: 1px solid rgba(244, 114, 182, 0.36) !important;
  color: #9d174d !important;
}

.script-management-page .primary-actions .ghost-btn.ant-btn:hover,
.script-management-page .mobile-edit-btn.ant-btn:is(:hover, :focus-visible) {
  background: #fce7f3 !important;
  border-color: #f472b6 !important;
  color: #831843 !important;
}

.script-management-page .danger-action-edge {
  margin-left: auto;
  flex-shrink: 0;
}

.script-management-page .edge-delete-btn {
  opacity: 0.68;
}

.script-management-page .edge-delete-btn:hover,
.script-management-page .edge-delete-btn:focus-visible {
  opacity: 1;
}

.script-management-page .mobile-script-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.script-management-page .mobile-script-item {
  position: relative;
  padding: 13px 14px 12px;
  border-radius: 16px;
  background: linear-gradient(160deg, #ffffff 0%, #fff7fb 100%);
  border: 1px solid rgba(244, 114, 182, 0.26);
  box-shadow:
      0 6px 16px rgba(219, 39, 119, 0.06),
      inset 0 1px 0 rgba(255, 255, 255, 0.9);
}

/* 顶部剩余宽度留给脚本名称，长名称显示省略号。 */
.script-management-page .mobile-item-top {
  display: flex;
  align-items: center;
  gap: 7px;
}

.script-management-page .mobile-item-name {
  min-width: 0;
  flex: 1;
  font-size: 15px;
  font-weight: 600;
  color: #3f1d2e;
  letter-spacing: 0.01em;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.script-management-page .mobile-type-tag {
  flex-shrink: 0;
  margin-inline-end: 0;
  border-radius: 6px;
  font-weight: 600;
}

/* 移动端启动按钮紧邻昵称显示，编辑和删除按钮放在卡片底部。 */
.script-management-page .mobile-item-top .mobile-run-btn {
  flex-shrink: 0;
  padding-inline: 8px;
  border-radius: 9px;
  font-size: 12px;
}

.script-management-page .mobile-item-path {
  margin-top: 8px;
  padding: 6px 9px;
  border-radius: 9px;
  background: rgba(252, 231, 243, 0.45);
  border: 1px solid rgba(244, 114, 182, 0.14);
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 11.5px;
  line-height: 1.45;
  color: #5c4b55;
  word-break: break-all;
}

/* 底部空间不足时整组操作换行，避免挤压时间或卡片溢出。 */
.script-management-page .mobile-item-bottom {
  margin-top: 11px;
  padding-top: 9px;
  border-top: 1px dashed rgba(244, 114, 182, 0.28);
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

/* 窄屏优先让时间换行，编辑和删除保持同排。 */
.script-management-page .mobile-item-time {
  flex: 1 1 120px;
  min-width: 0;
  overflow-wrap: anywhere;
  font-size: 11.5px;
  color: #9ca3af;
}

.script-management-page .mobile-item-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
  margin-left: auto;
}

.script-management-page .mobile-item-actions .ant-btn-sm {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 28px;
  padding-inline: 8px;
  border-radius: 9px;
  font-size: 12px;
}

/* 删除按钮在悬停和键盘聚焦时使用相同的提示色。 */
.script-management-page .mobile-item-actions .mobile-edge-delete-btn:is(:hover, :focus-visible) {
  background: rgba(239, 68, 68, 0.08);
}

.script-management-page .mobile-pagination-wrap {
  margin-top: 14px;
  padding-top: 6px;
  display: flex;
  justify-content: center;
}

.script-management-page .mobile-pagination .ant-pagination-simple-pager input {
  border-radius: 8px;
  border-color: rgba(244, 114, 182, 0.35);
  background: #fffafd;
}
</style>

<style>
/* 液态玻璃主题仅覆盖当前页面及弹窗。 */
html[data-theme="dark"] .script-management-page,
html[data-theme="dark"] .script-modal {
  --abgi-bg: #090f1b;
  --abgi-bg-gradient: var(--abgi-bg);
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-solid: #0f1724;
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-field: var(--abgi-surface-2);
  --abgi-surface-hover: rgba(59, 130, 246, 0.14);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-border-strong: rgba(255, 255, 255, 0.28);
  --abgi-field-border: var(--abgi-border);
  --abgi-separator: var(--abgi-border);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-text-muted: #6e6e73;
  --abgi-accent: #3b82f6;
  --abgi-accent-text: #60a5fa;
  --abgi-accent-soft: rgba(37, 99, 235, 0.12);
  --abgi-danger: #f87171;
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .script-management-page {
  background: var(--abgi-bg-gradient) !important;
}

html[data-theme="dark"] :is(.script-management-page, .script-modal) .circle-1,
html[data-theme="dark"] :is(.script-management-page, .script-modal) .circle-2 {
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] :is(.script-management-page, .script-modal) .pink-card,
html[data-theme="dark"] .script-management-page .mobile-script-item {
  background: var(--abgi-surface) !important;
  border-color: var(--abgi-border) !important;
  box-shadow: var(--abgi-shadow) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
}

html[data-theme="dark"] :is(.script-management-page, .script-modal) .eyebrow,
html[data-theme="dark"] :is(.script-management-page, .script-modal) .topbar-title-row h1,
html[data-theme="dark"] :is(.script-management-page, .script-modal) .stat-value,
html[data-theme="dark"] .script-management-page .script-name-text,
html[data-theme="dark"] .script-management-page .mobile-item-name {
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] :is(.script-management-page, .script-modal) .topbar-copy p,
html[data-theme="dark"] :is(.script-management-page, .script-modal) .stat-label,
html[data-theme="dark"] :is(.script-management-page, .script-modal) .stat-desc,
html[data-theme="dark"] :is(.script-management-page, .script-modal) .field-help,
html[data-theme="dark"] :is(.script-management-page, .script-modal) .queue-record-count,
html[data-theme="dark"] :is(.script-management-page, .script-modal) .help-section p,
html[data-theme="dark"] .script-management-page .mobile-item-time {
  color: var(--abgi-text-secondary) !important;
}

html[data-theme="dark"] :is(.script-management-page, .script-modal) .stat-icon-total,
html[data-theme="dark"] :is(.script-management-page, .script-modal) .stat-icon-bat,
html[data-theme="dark"] :is(.script-management-page, .script-modal) .stat-icon-vbs,
html[data-theme="dark"] :is(.script-management-page, .script-modal) .stat-icon-py,
html[data-theme="dark"] :is(.script-management-page, .script-modal) .stat-icon-exe,
html[data-theme="dark"] .script-management-page .primary-actions .submit-btn.ant-btn:hover,
html[data-theme="dark"] .script-management-page .topbar-create-btn.ant-btn:hover,
html[data-theme="dark"] .script-management-page .script-name-run-btn.ant-btn:hover,
html[data-theme="dark"] .script-management-page .mobile-run-btn.ant-btn:hover {
  background: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}

@media (max-width: 768px) {
  html[data-theme="dark"] :is(.script-management-page, .script-modal) .script-topbar,
  html[data-theme="dark"] :is(.script-management-page, .script-modal) .stat-card {
    background: var(--abgi-surface) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  box-shadow: var(--abgi-shadow) !important;
  }
}

@media (max-width: 768px) {
  html[data-theme="dark"] :is(.script-management-page, .script-modal) .stat-value {
    color: var(--abgi-text) !important;
  }
}

html[data-theme="dark"] .script-management-page .script-card .ant-table,
html[data-theme="dark"] .script-management-page .script-card .ant-table-container,
html[data-theme="dark"] .script-management-page .script-card .ant-table-content,
html[data-theme="dark"] .script-management-page .script-card table,
html[data-theme="dark"] .script-management-page .script-card .ant-table-measure-row,
html[data-theme="dark"] .script-management-page .script-card .ant-table-measure-row > td {
  background: transparent !important;
}

html[data-theme="dark"] .script-management-page .script-card .ant-table-thead > tr > th {
  background: var(--abgi-surface-2) !important;
  color: var(--abgi-text) !important;
  border-bottom-color: var(--abgi-separator) !important;
}

html[data-theme="dark"] .script-management-page .script-card .ant-table-tbody > tr > td {
  background: var(--abgi-surface-2) !important;
  border-bottom-color: var(--abgi-separator) !important;
}

html[data-theme="dark"] .script-management-page .script-card .ant-table-tbody > tr:hover > td {
  background: var(--abgi-surface-hover) !important;
}

html[data-theme="dark"] .script-management-page .primary-actions .submit-btn.ant-btn,
html[data-theme="dark"] .script-management-page .topbar-create-btn.ant-btn,
html[data-theme="dark"] .script-management-page .script-name-run-btn.ant-btn,
html[data-theme="dark"] .script-management-page .mobile-run-btn.ant-btn {
  background: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .script-management-page .primary-actions .ghost-btn.ant-btn,
html[data-theme="dark"] .script-management-page .mobile-edit-btn.ant-btn {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .script-management-page .primary-actions .ghost-btn.ant-btn:hover,
html[data-theme="dark"] .script-management-page .mobile-edit-btn.ant-btn:is(:hover, :focus-visible) {
  background: var(--abgi-surface-hover) !important;
  border-color: var(--abgi-border-strong) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .script-management-page .mobile-item-path {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text-secondary) !important;
}

html[data-theme="dark"] .script-management-page .mobile-item-bottom {
  border-top-color: var(--abgi-separator) !important;
}

html[data-theme="dark"] .script-management-page .mobile-pagination .ant-pagination-simple-pager input {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-field) !important;
}

/* 液态玻璃：补齐组件内部文字、输入控件和禁用状态，覆盖原有内联颜色。 */
html[data-theme="dark"] :is(.script-management-page, .script-modal) {
  color: var(--abgi-text);
  color-scheme: dark;
}
html[data-theme="dark"] :is(.script-management-page, .script-modal) :is(h1, h2, h3, h4, .ant-card-head-title, .ant-typography, .ant-form-item-label > label, .ant-statistic-content, .ant-statistic-content-value) {
  color: var(--abgi-text) !important;
  text-shadow: none !important;
}
html[data-theme="dark"] :is(.script-management-page, .script-modal) :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-input-number-input, .ant-select-selector, .ant-picker, .ant-picker-input > input) {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] :is(.script-management-page, .script-modal) :is(input, textarea)::placeholder {
  color: var(--abgi-text-muted) !important;
}
html[data-theme="dark"] :is(.script-management-page, .script-modal) :is(.ant-card, .ant-alert, .ant-collapse, .ant-collapse-content, .ant-upload-drag, .ant-tabs-tab, .ant-radio-button-wrapper, .ant-tag:where(:not([class*="ant-tag-"]):not([style*="background"]):not([style*="color"]))) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] :is(.script-management-page, .script-modal) :is(.ant-card-head, .ant-divider, .ant-list-item) {
  border-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] :is(.script-management-page, .script-modal) :is(.ant-alert-message, .ant-alert-description, .ant-checkbox-wrapper, .ant-radio-wrapper, .ant-select-selection-item, .ant-select-arrow, .ant-collapse-header, .ant-empty-description, .ant-tabs-tab-btn) {
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] :is(.script-management-page, .script-modal) :is(.ant-btn, .ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border-strong) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] :is(.script-management-page, .script-modal) :is(.ant-btn, button):disabled,
html[data-theme="dark"] :is(.script-management-page, .script-modal) :is(.ant-input-disabled, .ant-select-disabled .ant-select-selector) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text-muted) !important;
}
html[data-theme="dark"] :is(.script-management-page, .script-modal) :is(button, input, textarea, select):focus-visible {
  outline-color: var(--abgi-accent-text);
}

/* 液态玻璃：取消装饰光晕，让深色渐变自然透出。 */
html[data-theme="dark"] .script-management-page .bg-circle {
  background: transparent !important;
  box-shadow: none !important;
}

/* 液态玻璃：伪元素独立匹配，确保标签页分隔线使用深色边框。 */
html[data-theme="dark"] :is(.script-management-page, .script-modal) .ant-tabs-nav::before {
  border-color: var(--abgi-separator) !important;
}

/* 液态玻璃：玻璃卡片保持通透层次，主按钮与已选状态使用系统蓝高亮。 */
html[data-theme="dark"] :is(.script-management-page, .script-modal) .ant-card {
  background: var(--abgi-surface) !important;
  border-color: var(--abgi-border) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] :is(.script-management-page, .script-modal) .ant-btn-primary:not(:disabled) {
  background: var(--abgi-accent) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] :is(.script-management-page, .script-modal) :is(.ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-accent-soft) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] :is(.script-management-page, .script-modal) .ant-btn:not(.ant-btn-primary):not(:disabled):hover {
  background: var(--abgi-surface-hover) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}

/* 液态玻璃：运行与创建操作使用系统蓝，脚本弹窗保持不透明深色底色。 */
html[data-theme="dark"] .script-management-page :is(.submit-btn, .topbar-create-btn, .script-name-run-btn, .mobile-run-btn):not(:disabled) {
  background: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .script-modal :is(.ant-modal-content, .ant-modal-header) {
  background: var(--abgi-surface-solid) !important;
  border-color: var(--abgi-border) !important;
  box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] :is(.script-management-page, .script-modal) :is(.stat-icon-total, .stat-icon-bat, .stat-icon-vbs, .stat-icon-py, .stat-icon-exe) {
  background: var(--abgi-accent-soft) !important;
  color: var(--abgi-accent-text) !important;
}

/* 液态玻璃：高优先级运行按钮在禁用时回到弱化表面，避免与可用操作混淆。 */
html[data-theme="dark"] .script-management-page .primary-actions .submit-btn.ant-btn:disabled,
html[data-theme="dark"] .script-management-page .topbar-create-btn.ant-btn:disabled,
html[data-theme="dark"] .script-management-page .script-name-run-btn.ant-btn:disabled,
html[data-theme="dark"] .script-management-page .mobile-run-btn.ant-btn:disabled {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text-muted) !important;
}

/* 优先于暗色通用按钮规则，保留删除提示色和一致的悬停、聚焦反馈。 */
html[data-theme="dark"] .script-management-page .mobile-item-actions .mobile-edge-delete-btn.ant-btn:not(:disabled) {
  background: transparent !important;
  border-color: transparent !important;
  color: var(--abgi-danger) !important;
}

html[data-theme="dark"] .script-management-page .mobile-item-actions .mobile-edge-delete-btn.ant-btn:not(:disabled):is(:hover, :focus-visible) {
  background: rgba(255, 105, 97, 0.16) !important;
  border-color: transparent !important;
  color: var(--abgi-danger) !important;
}
</style>
