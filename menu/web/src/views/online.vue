<template>
  <div class="anime-container">
    <div class="layout-wrapper">
      
      <aside class="control-panel">
        <div class="panel-header">
          <h1>🌸 联机管理</h1>
          <p class="subtitle">Online Center</p>
        </div>

        <div class="control-group switch-group">
          <div class="switch-label">
            <span>🔧 调机模式</span>
            <span class="status-text" :class="{ active: isDebugMode }">
              {{ isDebugMode ? 'ON' : 'OFF' }}
            </span>
          </div>
          <div class="sakura-switch" :class="{ active: isDebugMode }" @click="isDebugMode = !isDebugMode">
            <div class="switch-handle"></div>
          </div>
        </div>

        <div class="control-group status-group">
          <div class="switch-label">
            <span>📡 在线状态</span>
          </div>
          <div class="status-badge" @click="fetchOnlineStatus" :title="statusLoading ? '正在刷新' : '点击刷新'">
            <span v-if="statusLoading">刷新中...</span>
            <span
              v-else
              class="status-value"
              :class="onlineStatus === '在线' || onlineStatus === '联机中' ? 'badge-online' : (onlineStatus ? 'badge-offline' : 'badge-unknown')"
            >{{ onlineStatus || '未知' }}</span>
            <!-- <span v-else-if="onlineStatus === true" class="badge-online">在线</span>
            <span v-else-if="onlineStatus === false" class="badge-offline">离线</span>
            <span v-else class="badge-unknown">未知</span> -->
          </div>
        </div>

        <div class="launch-count-panel">
          <div class="count-header">
            <span class="icon">🚀</span>
            <span class="label">上线次数</span>
          </div>
          <div class="count-display">{{ launchCount }}</div>
          <button class="clear-btn" @click="clearLaunchCount">
            <span>🧽</span> 清零
          </button>
        </div>

        <!-- 空房检测为可选功能，保存后由后台按间隔查询，不依赖页面是否打开。 -->
        <section class="fallback-panel" aria-label="房间无人时执行脚本设置">
          <div class="fallback-heading">
            <span>房间无人时执行脚本</span>
            <a-switch v-model:checked="fallbackForm.enabled" :disabled="!fallbackLoaded || fallbackSaving" checked-children="开" un-checked-children="关" />
          </div>
          <p class="fallback-help">上线后按间隔检测指定房间，有人继续检测，无人则自动下线并执行凯瑟琳工坊脚本。本机正常发车后停止检测。</p>
          <div v-if="fallbackForm.enabled" class="fallback-fields">
            <label for="online-fallback-minutes">检测间隔（分钟）</label>
            <a-input-number id="online-fallback-minutes" v-model:value="fallbackForm.timeoutMinutes" :min="1" :max="1440" :precision="0" :disabled="fallbackSaving" />
            <!-- 房间使用稳定编号保存，已失效的选择保留显示，避免静默换房。 -->
            <div class="fallback-script-label">
              <label for="online-fallback-room">检测房间</label>
              <button type="button" class="fallback-refresh" :disabled="fallbackSaving" @click="fetchOnlineDetail">刷新</button>
            </div>
            <a-select id="online-fallback-room" v-model:value="fallbackForm.groupId" :options="fallbackRoomOptions" :disabled="fallbackSaving" show-search option-filter-prop="label" placeholder="请选择要检测的房间" allow-clear />
            <p class="fallback-room-help">按显示的总人数判断，包含自己、调试成员和模拟成员；自己在所选房间也算有人。</p>
            <div class="fallback-script-label">
              <label for="online-fallback-script">工坊脚本</label>
              <button type="button" class="fallback-refresh" :disabled="fallbackScriptsLoading || fallbackSaving" @click="loadFallbackScripts">刷新</button>
            </div>
            <a-select id="online-fallback-script" v-model:value="fallbackForm.scriptId" :options="fallbackScriptOptions" :loading="fallbackScriptsLoading" :disabled="fallbackSaving" show-search option-filter-prop="label" placeholder="请选择凯瑟琳工坊脚本" allow-clear />
          </div>
          <a-button v-if="fallbackLoadError" block :loading="fallbackLoading" @click="loadFallbackConfig">重试读取设置</a-button>
          <a-button v-else block :loading="fallbackSaving || fallbackLoading" :disabled="!fallbackLoaded" @click="saveFallbackConfig">保存设置</a-button>
        </section>

        <!-- 联机脚本设置写入当前配置组，并清理重复的 ABGI 日志兜底动作。 -->
        <section class="one-dragon-panel" aria-label="联机脚本设置">
          <div class="fallback-heading">
            <span>联机脚本设置</span>
            <a-tag v-if="oneDragonSettingsLoaded && oneDragonGroupReady" color="green">配置组已同步</a-tag>
            <a-tag v-else-if="oneDragonSettingsLoaded" color="orange">配置组不可用</a-tag>
          </div>
          <p class="fallback-help">默认勾选炸车、正常结束和收尾额外B；收尾额外B只新增日志编排。取消勾选后，该项保存时保持原设置，不会新增或清理对应日志编排。</p>
          <div class="one-dragon-fields">
            <div class="one-dragon-field">
              <div class="one-dragon-field-heading">
                <a-checkbox
                  v-model:checked="oneDragonFillSelection.waiting"
                  :disabled="oneDragonSettingsLoading || oneDragonSettingsSaving || !oneDragonSettingsLoaded || !oneDragonGroupReady"
                >填充炸车</a-checkbox>
                <label for="online-crash-one-dragon">炸车后的一条龙</label>
              </div>
              <a-select
                id="online-crash-one-dragon"
                v-model:value="crashOneDragonForm.dragonName"
                :options="crashOneDragonOptions"
                :loading="oneDragonSettingsLoading"
                :disabled="oneDragonSettingsLoading || oneDragonSettingsSaving || !oneDragonSettingsLoaded || !oneDragonGroupReady || !oneDragonFillSelection.waiting"
                show-search
                allow-clear
                option-filter-prop="label"
                placeholder="选择一条龙；清空后关闭"
                @change="setOneDragonScriptMode('waiting')"
              />
              <span class="one-dragon-field-help">{{ oneDragonTriggerMode.waiting === 'log' ? '当前由炸车日志编排触发。' : '写入脚本设置：waitingOneDragon。' }}</span>
            </div>
            <div class="one-dragon-field">
              <div class="one-dragon-field-heading">
                <a-checkbox
                  v-model:checked="oneDragonFillSelection.after"
                  :disabled="oneDragonSettingsLoading || oneDragonSettingsSaving || !oneDragonSettingsLoaded || !oneDragonGroupReady"
                >填充正常结束</a-checkbox>
                <label for="online-normal-one-dragon">正常结束后一条龙</label>
              </div>
              <a-select
                id="online-normal-one-dragon"
                v-model:value="normalOneDragonForm.dragonName"
                :options="normalOneDragonOptions"
                :loading="oneDragonSettingsLoading"
                :disabled="oneDragonSettingsLoading || oneDragonSettingsSaving || !oneDragonSettingsLoaded || !oneDragonGroupReady || !oneDragonFillSelection.after"
                show-search
                allow-clear
                option-filter-prop="label"
                placeholder="选择一条龙；清空后关闭"
                @change="setOneDragonScriptMode('after')"
              />
              <span class="one-dragon-field-help">{{ oneDragonTriggerMode.after === 'log' ? '当前由正常结束日志编排触发。' : '写入脚本设置：afterOneDragon，仅在正常收尾且不再重上线时执行。' }}</span>
            </div>
            <div class="one-dragon-field">
              <div class="one-dragon-field-heading">
                <a-checkbox
                  v-model:checked="oneDragonFillSelection.extraB"
                  :disabled="oneDragonSettingsLoading || oneDragonSettingsSaving || !oneDragonSettingsLoaded || !oneDragonGroupReady"
                >填充收尾额外B</a-checkbox>
                <label for="online-extra-b-one-dragon">运行收尾路线收尾额外B</label>
              </div>
              <a-select
                id="online-extra-b-one-dragon"
                v-model:value="extraBOneDragonForm.dragonName"
                :options="extraBOneDragonOptions"
                :loading="oneDragonSettingsLoading"
                :disabled="oneDragonSettingsLoading || oneDragonSettingsSaving || !oneDragonSettingsLoaded || !oneDragonGroupReady || !oneDragonFillSelection.extraB"
                show-search
                allow-clear
                option-filter-prop="label"
                placeholder="选择一条龙；清空后停用日志编排"
                @change="setExtraBLogMode"
              />
              <span class="one-dragon-field-help">只新增 ABGI 日志编排，不写入前置脚本配置；关键词：运行收尾路线收尾额外B。</span>
            </div>
          </div>
          <div class="one-dragon-toggle">
            <div>
              <div class="one-dragon-toggle-label">完成2/3p路线后提前踢出2/3p</div>
              <div class="one-dragon-field-help">写入脚本设置：preKick；脚本会在对应路线完成且踢人识别成功时提前踢出对应队员。</div>
            </div>
            <a-switch
              v-model:checked="preKickForm.enabled"
              :disabled="oneDragonSettingsLoading || oneDragonSettingsSaving || !oneDragonSettingsLoaded || !oneDragonGroupReady"
              checked-children="开"
              un-checked-children="关"
            />
          </div>
          <div v-if="oneDragonGroupName" class="one-dragon-group-name">当前配置组：{{ oneDragonGroupName }}</div>
          <a-button
            v-if="oneDragonSettingsLoadError"
            block
            :loading="oneDragonSettingsLoading"
            @click="loadCrashOneDragonConfig"
          >重试读取设置</a-button>
          <a-button
            v-else
            block
            :loading="oneDragonSettingsSaving || oneDragonSettingsLoading"
            :disabled="oneDragonSettingsLoading || !oneDragonSettingsLoaded || !oneDragonGroupReady"
            @click="saveCrashOneDragonConfig"
          >保存并写入配置组</a-button>
        </section>

        <div class="action-buttons">
          <button class="anime-btn btn-online" @click="StartOnline(null)">
            <span class="icon">🐶</span> 
            <span>一键上线</span>
          </button>
          
          <button class="anime-btn btn-refresh" @click="refreshAll">
            <span class="icon">🔄</span> 
            <span>刷新详情</span>
          </button>
          
          <button class="anime-btn btn-report" @click="openReportBomb">
            <span class="icon">🧨</span> 
            <span>举报炸弹</span>
          </button>
          
          <button class="anime-btn btn-offline" @click="offline(null)">
            <span class="icon">💤</span> 
            <span>一键下线</span>
          </button>
          
          <button class="anime-btn btn-create" @click="openCreateRoom">
            <span class="icon">🧩</span> 
            <span>创建房间</span>
          </button>
          
          <button class="anime-btn btn-home" @click="goHome">
            <span class="icon">🏠</span> 
            <span>返回主页</span>
          </button>
        </div>
      </aside>

      <main class="content-area">
        <div v-if="detailList.length === 0" class="empty-state">
          <div class="empty-icon">🍃</div>
          <p>暂无房间数据，请点击刷新...</p>
        </div>

        <div class="room-grid" v-else>
          <div 
            v-for="(item, index) in detailList" 
            :key="item.key || index" 
            class="room-card"
          >
            <div v-if="item.is_homeowner" class="room-ribbon">我的房间</div>
            <div class="card-header">
              <h3 class="room-title">{{ item.title }}</h3>
              <div class="card-actions">
                <button
                  v-if="item.is_homeowner"
                  type="button"
                  class="room-edit-btn"
                  @click="openRoomEditor(item)"
                >
                  编辑
                </button>
                <button
                  type="button"
                  class="room-log-btn"
                  @click="openRoomLogs(item)"
                >
                  今日日志
                </button>
                <span class="room-count" :class="{ 'has-people': item.count > 0 }">
                  {{ item.count }} 人在线
                </span>
              </div>
            </div>
            
            <p class="room-desc">{{ item.description || '暂无描述' }}</p>

            <div class="divider"></div>

            <div class="member-area">
              <div v-if="item.members && item.members.length > 0" class="member-list">
                <div 
                  v-for="(member, mIndex) in item.members" 
                  :key="mIndex" 
                  class="member-pill"
                >
                  <span class="avatar">👤</span>
                  <span class="name">{{ member.name }}</span>
                  <span class="status-tag" :class="member.abgi_type === 'debug' ? 'tag-debug' : 'tag-run'">
                    {{ member.abgi_type === 'noDebug' ? '正常跑' : (member.abgi_type === 'debug' ? '调试中' : member.abgi_type) }}
                  </span>
                </div>
              </div>
              <div v-else class="no-member">
                (｡•́︿•̀｡) 暂无人员
              </div>
            </div>
          </div>
        </div>
      </main>
      
      <a-modal
        v-model:open="reportModal.open"
        title="举报炸弹"
        :confirm-loading="reportModal.loading"
        :width="isMobile ? '95vw' : 520"
        centered
        @ok="handleReportOk"
        @cancel="handleReportCancel"
        ok-text="提交"
        cancel-text="取消"
        class="anime-modal"
      >
        <div style="display:flex; flex-direction: column; gap:12px; padding-top: 8px;">
          <div>
            <div style="font-weight:700; margin-bottom:6px;">炸弹人</div>
            <a-input v-model:value="reportModal.BombName" placeholder="炸弹人" />
          </div>
          <div>
            <div style="font-weight:700; margin-bottom:6px;">行为</div>
            <a-input v-model:value="reportModal.BombAction" placeholder="行为" />
          </div>
        </div>
      </a-modal>

      <a-modal
        v-model:open="roomEditModal.open"
        title="编辑房间"
        :confirm-loading="roomEditModal.loading"
        :width="isMobile ? '95vw' : 520"
        centered
        :ok-button-props="{ disabled: roomEditModal.queryLoading }"
        @ok="handleRoomEditOk"
        @cancel="handleRoomEditCancel"
        ok-text="确认"
        cancel-text="取消"
        class="anime-modal"
      >
        <a-spin :spinning="roomEditModal.queryLoading">
          <div style="display:flex; flex-direction: column; gap:12px; padding-top: 8px;">
            <div>
              <div style="font-weight:700; margin-bottom:6px;">房间名</div>
              <a-input v-model:value="roomEditModal.group_name" disabled />
            </div>
            <div>
              <div style="font-weight:700; margin-bottom:6px;">描述</div>
              <a-textarea
                v-model:value="roomEditModal.description"
                :auto-size="{ minRows: 2, maxRows: 6 }"
                placeholder="房间描述"
              />
            </div>
            <div style="display:flex; gap: 16px; flex-wrap: wrap;">
              <div>
                <div style="font-weight:700; margin-bottom:6px;">是否启用</div>
                <a-switch v-model:checked="roomEditModal.is_active" />
              </div>
              <div>
                <div style="font-weight:700; margin-bottom:6px;">是否开放</div>
                <a-switch v-model:checked="roomEditModal.is_open" />
              </div>
            </div>
          </div>
        </a-spin>
      </a-modal>

      <a-modal
        v-model:open="createRoomModal.open"
        title="创建房间"
        :confirm-loading="createRoomModal.loading"
        :width="isMobile ? '95vw' : 520"
        centered
        @ok="handleCreateRoomOk"
        @cancel="handleCreateRoomCancel"
        ok-text="确认"
        cancel-text="取消"
        class="anime-modal"
      >
        <div style="display:flex; flex-direction: column; gap:12px; padding-top: 8px;">
          <div>
            <div style="font-weight:700; margin-bottom:6px;">房间名</div>
            <a-input v-model:value="createRoomModal.name" placeholder="房间名" allow-clear />
          </div>
          <div>
            <div style="font-weight:700; margin-bottom:6px;">描述</div>
            <a-textarea
              v-model:value="createRoomModal.description"
              :auto-size="{ minRows: 2, maxRows: 6 }"
              placeholder="房间描述"
              allow-clear
            />
          </div>
        </div>
      </a-modal>

      <a-modal
        v-model:open="roomLogModal.open"
        title="今日日志"
        :width="isMobile ? '95vw' : 760"
        centered
        :footer="null"
        class="anime-modal room-log-modal"
        @cancel="handleRoomLogCancel"
      >
        <div class="room-log-heading">
          <span class="room-log-room">{{ roomLogModal.group_name }}</span>
          <button type="button" class="room-log-refresh" :disabled="roomLogModal.loading" @click="loadRoomLogs(true)">
            {{ roomLogModal.loading ? '刷新中...' : '刷新' }}
          </button>
        </div>
        <a-spin :spinning="roomLogModal.loading">
          <div v-if="roomLogModal.error" class="room-log-error">{{ roomLogModal.error }}</div>
          <div v-else-if="roomLogModal.logs.length === 0" class="room-log-empty">今日暂无日志</div>
          <div v-else class="room-log-list">
            <div v-for="(log, logIndex) in roomLogModal.logs" :key="log.id || `${log.created_at || log.createdAt || logIndex}-${logIndex}`" class="room-log-item">
              <time class="room-log-time">{{ formatRoomLogTime(log.created_at || log.createdAt || log.time) }}</time>
              <span class="room-log-level" :class="roomLogLevelClass(log.level)">{{ log.level || '信息' }}</span>
              <span class="room-log-event">{{ roomLogEventLabel(log.event_type || log.eventType || log.type) }}</span>
              <span class="room-log-user">{{ log.user_name || log.userName || log.name || log.uid || '系统' }}</span>
              <span class="room-log-message">{{ log.message || log.msg || '无描述' }}</span>
            </div>
          </div>
        </a-spin>
      </a-modal>
    </div>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import { message, Modal } from 'ant-design-vue'
import api, { apiMethods } from '@/utils/api'
import { useRouter } from 'vue-router'

const isDebugMode = ref(false)
const detailList = ref([])
const router = useRouter()
const launchCount = ref(0)
const onlineStatus = ref(null) // null = unknown, true = online, false = offline
const statusLoading = ref(false)
const isMobile = ref(window.innerWidth <= 480)

// 空房检测设置独立持久化，默认关闭；读取成功后才允许修改，避免覆盖已有设置。
const fallbackForm = reactive({ enabled: false, timeoutMinutes: 5, groupId: undefined, scriptId: undefined })
const fallbackLoading = ref(false)
const fallbackLoaded = ref(false)
const fallbackLoadError = ref(false)
const fallbackSaving = ref(false)
const fallbackScripts = ref([])
const fallbackScriptsLoading = ref(false)
const fallbackScriptOptions = computed(() => fallbackScripts.value.map(item => ({ value: item.id, label: item.nickname })))

// 结束日志关键词用于识别既有规则，并在用户确认后创建或更新日志触发。
const crashOneDragonKeywordCandidates = ['本次运行炸车，结束时间', '本次运行炸车']
const normalOneDragonKeywordCandidates = ['本次运行正常结束，结束时间', '本次运行正常结束']
// 收尾额外B只绑定日志关键词，不绑定 ArtifactsGroupPurchasing 脚本设置。
const extraBOneDragonKeywordCandidates = ['运行收尾路线收尾额外B']
const crashOneDragonForm = reactive({ dragonName: undefined })
const crashOneDragonNames = ref([])
const crashOneDragonRule = ref(null)
const crashOneDragonRules = ref([])
const normalOneDragonRules = ref([])
const extraBOneDragonRules = ref([])
// 下拉选项保留配置组中已经存在但当前一条龙列表暂未返回的名称，避免加载时静默改变用户配置。
const buildOneDragonOptions = (selectedName) => {
  const options = crashOneDragonNames.value.map(name => ({ value: name, label: name }))
  const selected = String(selectedName || '').trim()
  if (selected && !options.some(option => option.value === selected)) {
    options.push({ value: selected, label: `${selected}（当前列表不可用）`, disabled: true })
  }
  return options
}
const crashOneDragonOptions = computed(() => buildOneDragonOptions(crashOneDragonForm.dragonName))
// 正常结束后一条龙默认使用脚本原生设置，用户确认后可切换为日志编排触发。
const normalOneDragonForm = reactive({ dragonName: undefined })
const normalOneDragonOptions = computed(() => buildOneDragonOptions(normalOneDragonForm.dragonName))
// 收尾额外B只通过日志编排启动一条龙，不写入脚本配置组。
const extraBOneDragonForm = reactive({ dragonName: undefined })
const extraBOneDragonOptions = computed(() => buildOneDragonOptions(extraBOneDragonForm.dragonName))
// 三个可填充事件默认都参与处理，用户可以单独取消任意一项。
const oneDragonFillSelection = reactive({ waiting: true, after: true, extraB: true })
// 提前踢人开关沿用脚本原生 preKick 设置，缺失时默认关闭。
const preKickForm = reactive({ enabled: false })
// 记录两项一条龙当前由脚本设置还是日志编排触发，避免保存时重新写入脚本造成重复启动。
const oneDragonTriggerMode = reactive({ waiting: 'script', after: 'script' })
// 记录用户是否正在编辑原本由日志编排触发的字段，便于清空时同步停用旧规则。
const oneDragonLogEditingState = reactive({ waiting: false, after: false })
// 记录用户暂不新增日志编排的名称，避免只修改其他开关时重复弹窗。
const oneDragonLogPromptDismissed = reactive({ waiting: '', after: '', extraB: '' })
// 保存配置组脚本设置所需的当前组、版本和项目快照。
const oneDragonGroupState = reactive({ groupName: '', revision: '', projects: [], loaded: false })
const oneDragonSettingsLoading = ref(false)
const oneDragonSettingsLoaded = ref(false)
const oneDragonSettingsLoadError = ref(false)
const oneDragonSettingsSaving = ref(false)
const oneDragonGroupName = computed(() => oneDragonGroupState.groupName)
const oneDragonGroupReady = computed(() => oneDragonGroupState.loaded && oneDragonGroupState.projects.length > 0)

// 用户重新选择一条龙时回到脚本设置模式，保存后再决定是否迁移到日志编排。
const setOneDragonScriptMode = (field) => {
  if (field !== 'waiting' && field !== 'after') return
  oneDragonLogEditingState[field] = oneDragonTriggerMode[field] === 'log'
  oneDragonLogPromptDismissed[field] = ''
  oneDragonTriggerMode[field] = 'script'
}

// 用户修改收尾额外B时清除本次暂不新增的记录，下一次保存重新按新名称确认。
const setExtraBLogMode = () => {
  oneDragonLogPromptDismissed.extraB = ''
}

// 复用房间详情生成选项，暂不可用的已选房间仍显示编号，但不能作为新目标保存。
const fallbackAvailableRoomOptions = computed(() => detailList.value.map(item => ({
  value: Number(item.group_id),
  label: item.title || `房间 ${item.group_id}`
})).filter(item => Number.isInteger(item.value) && item.value > 0))
const fallbackRoomOptions = computed(() => {
  const options = fallbackAvailableRoomOptions.value
  const groupId = fallbackForm.groupId
  if (groupId && !options.some(item => item.value === groupId)) {
    return [...options, { value: groupId, label: `房间 ${groupId}（暂不可用，请刷新）`, disabled: true }]
  }
  return options
})

const reportModal = reactive({
  open: false,
  loading: false,
  BombName: '',
  BombAction: ''
})

const roomEditModal = reactive({
  open: false,
  loading: false,
  queryLoading: false,
  group_name: '',
  description: '',
  is_active: false,
  is_open: false
})

const createRoomModal = reactive({
  open: false,
  loading: false,
  name: '',
  description: ''
})

// 房间日志弹窗状态，只保存当前打开房间的日志。
const roomLogModal = reactive({
  open: false,
  loading: false,
  error: '',
  group_name: '',
  logs: []
})

const openReportBomb = () => {
  reportModal.BombName = ''
  reportModal.BombAction = ''
  reportModal.open = true
}

const handleReportCancel = () => {
  reportModal.open = false
}

const handleReportOk = async () => {
  if (!reportModal.BombName || !reportModal.BombAction) {
    message.warning('请填写完整信息')
    return
  }
  reportModal.loading = true
  try {
    const res = await apiMethods.reportBomb({
      BombName: reportModal.BombName,
      BombAction: reportModal.BombAction
    })
    
    // 优先显示后端返回的 message (兼容 200 和被拦截器处理的 500)
    if (res && res.message) {
      Modal.info({
        title: '举报结果',
        content: res.message,
        okText: '确定',
        width: isMobile.value ? 360 : 520,
        centered: true,
        class: 'anime-modal'
      })
    } else {
      message.success('举报成功')
    }

    reportModal.open = false
  } catch (e) {
    // 处理未被拦截器转换为数据的错误
    const errorMsg = e.response?.data?.message || e.message || '举报失败'
    message.error(errorMsg)
  } finally {
    reportModal.loading = false
  }
}

const getErrorMessage = (e, fallback) => {
  if (!e) return fallback
  if (typeof e === 'string') return e
  return e.response?.data?.message || e.response?.data?.error || e.data?.message || e.data?.error || e.message || e.error || e.msg || fallback
}

// 统一还原后端配置，旧配置没有目标房间时安全关闭检测并保留时间和脚本。
const applyFallbackConfig = (value) => {
  const groupId = Number(value?.groupId)
  fallbackForm.groupId = Number.isInteger(groupId) && groupId > 0 ? groupId : undefined
  fallbackForm.enabled = value?.enabled === true && fallbackForm.groupId !== undefined
  fallbackForm.timeoutMinutes = Number(value?.timeoutMinutes) || 5
  fallbackForm.scriptId = Number(value?.scriptId) > 0 ? Number(value.scriptId) : undefined
}

// 读取后台保存的空房检测策略，失败时保留禁用状态并提供重试入口。
const loadFallbackConfig = async () => {
  if (fallbackLoading.value) return
  fallbackLoading.value = true
  fallbackLoadError.value = false
  try {
    const response = await apiMethods.getOnlineFallbackConfig()
    applyFallbackConfig(response?.data ?? response)
    fallbackLoaded.value = true
  } catch (error) {
    fallbackLoadError.value = true
    message.error(getErrorMessage(error, '读取空房检测设置失败'))
  } finally {
    fallbackLoading.value = false
  }
}

// 使用工坊中已保存的脚本编号作为目标，兼容现有接口的字段大小写与包装层。
const loadFallbackScripts = async () => {
  if (fallbackScriptsLoading.value) return
  fallbackScriptsLoading.value = true
  try {
    const response = await apiMethods.getScriptManagementList()
    const scripts = Array.isArray(response) ? response : (Array.isArray(response?.data) ? response.data : [])
    fallbackScripts.value = scripts.map(item => ({
      id: Number(item.id ?? item.ID),
      nickname: String(item.nickname || item.Nickname || item.name || item.Name || `脚本 ${item.id ?? item.ID}`)
    })).filter(item => Number.isInteger(item.id) && item.id > 0)
  } catch (error) {
    message.error(getErrorMessage(error, '读取凯瑟琳工坊脚本失败'))
  } finally {
    fallbackScriptsLoading.value = false
  }
}

// 保存前校验间隔和启用目标，关闭时保留房间和脚本选择，旧设置不会自动启用。
const saveFallbackConfig = async () => {
  if (!fallbackLoaded.value || fallbackSaving.value) return
  const timeoutMinutes = Number(fallbackForm.timeoutMinutes)
  const groupId = Number(fallbackForm.groupId) || 0
  const scriptId = Number(fallbackForm.scriptId) || 0
  if (!Number.isInteger(timeoutMinutes) || timeoutMinutes < 1 || timeoutMinutes > 1440) {
    message.warning('检测间隔需要在 1 到 1440 分钟之间')
    return
  }
  if (fallbackForm.enabled && (!Number.isInteger(groupId) || groupId <= 0 || !fallbackAvailableRoomOptions.value.some(item => item.value === groupId))) {
    message.warning('请选择有效的检测房间；列表未更新时请先刷新')
    return
  }
  if (fallbackForm.enabled && (!Number.isInteger(scriptId) || scriptId <= 0 || !fallbackScripts.value.some(item => item.id === scriptId))) {
    message.warning('请选择有效的凯瑟琳工坊脚本；列表未更新时请先刷新')
    return
  }
  fallbackSaving.value = true
  try {
    const response = await apiMethods.updateOnlineFallbackConfig({ enabled: fallbackForm.enabled, timeoutMinutes, groupId, scriptId })
    applyFallbackConfig(response?.data ?? response)
    message.success(fallbackForm.enabled ? '配置已保存，当前检测间隔已重新计时' : '配置已保存，空房检测已关闭')
  } catch (error) {
    message.error(getErrorMessage(error, '保存空房检测设置失败'))
  } finally {
    fallbackSaving.value = false
  }
}

// 统一提取一条龙名称列表，兼容接口直接返回数组和 data 包装格式。
const normalizeOneDragonNames = (response) => {
  const value = response?.data ?? response
  if (!Array.isArray(value)) return []
  return [...new Set(value.map(item => {
    if (typeof item === 'string') return item.trim()
    return String(item?.name ?? item?.Name ?? item?.value ?? '').trim()
  }).filter(Boolean))]
}

// 统一读取日志编排关键词和动作，兼容旧版字符串字段。
const normalizeLogAutomationRule = (rule) => ({
  id: Number(rule?.id || rule?.ID || 0),
  enabled: ![false, 0, '0', 'false'].includes(rule?.enabled),
  keywords: (Array.isArray(rule?.keywords) ? rule.keywords : []).map(item => (
    typeof item === 'string'
      ? { keyword: item.trim(), matchMode: 'contains' }
      : {
        keyword: String(item?.keyword ?? item?.Keyword ?? '').trim(),
        matchMode: item?.matchMode === 'regex' || item?.MatchMode === 'regex' ? 'regex' : 'contains'
      }
  )).filter(item => item.keyword),
  actions: (Array.isArray(rule?.actions) ? rule.actions : []).map(action => ({
    // 监控凭据由服务端按本规则的节点 ID 沿用，页面只保留公开字段。
    id: Number(action?.id ?? action?.ID ?? 0),
    behavior: String(action?.behavior ?? action?.Behavior ?? '').trim(),
    data: String(action?.data ?? action?.Data ?? '')
  })).filter(action => action.behavior)
})

// 兼容配置接口的 data 包装，并读取当前狗粮联机配置组名称。
const normalizeConfigResponse = (response) => response?.data ?? response
const getCurrentOneDragonGroupName = (response) => {
  const config = normalizeConfigResponse(response)
  return String(config?.Account?.GouLangGroupName ?? config?.account?.GouLangGroupName ?? '').trim()
}

// 只同步当前配置组中的 ArtifactsGroupPurchasing 项目，避免修改其他脚本项目。
const findArtifactsGroupProjects = (detail) => (Array.isArray(detail?.projects) ? detail.projects : [])
  .filter(project => (
    String(project?.folderName ?? '').trim() === 'ArtifactsGroupPurchasing'
    && Number.isInteger(Number(project?.index))
  ))

// 从配置组项目中读取脚本设置，多个实例取第一个非空值并保持旧值可回显。
const readProjectDragonSetting = (projects, key) => projects
  .map(project => String(project?.jsScriptSettingsObject?.[key] ?? '').trim())
  .find(Boolean) || ''

// 读取布尔脚本设置时保留 false，兼容配置组中的布尔、数字和字符串类型。
const normalizeBooleanSetting = (value) => [true, 1, '1', 'true'].includes(value)
const readProjectBooleanSetting = (projects, key, defaultValue = false) => {
  const project = projects.find(item => item?.jsScriptSettingsObject && Object.prototype.hasOwnProperty.call(item.jsScriptSettingsObject, key))
  return project ? normalizeBooleanSetting(project.jsScriptSettingsObject[key]) : defaultValue
}

// 按关键词集合收集同一结束事件的全部日志规则，兼容精确关键词和旧版短关键词。
const findOneDragonRules = (rules, candidates) => rules.filter(rule => {
  const keywords = normalizeLogAutomationRule(rule).keywords
  return keywords.some(keyword => candidates.includes(keyword.keyword))
})

// 选择一条主规则：优先保留当前启用且已有启动一条龙动作的规则，再考虑完整关键词。
const selectOneDragonRule = (rules, candidates) => {
  const matchedRules = findOneDragonRules(rules, candidates)
  return matchedRules.reduce((selected, rule) => {
    if (!selected) return rule
    const selectedData = normalizeLogAutomationRule(selected)
    const currentData = normalizeLogAutomationRule(rule)
    const selectedHasAction = selectedData.actions.some(action => action.behavior === 'start_oneLong' && action.data.trim())
    const currentHasAction = currentData.actions.some(action => action.behavior === 'start_oneLong' && action.data.trim())
    const selectedScore = (selectedData.enabled && selectedHasAction ? 100 : 0)
      + (selectedHasAction ? 20 : 0)
      + (selectedData.keywords.some(keyword => keyword.keyword === candidates[0]) ? 10 : 0)
      + (selectedData.enabled ? 1 : 0)
    const currentScore = (currentData.enabled && currentHasAction ? 100 : 0)
      + (currentHasAction ? 20 : 0)
      + (currentData.keywords.some(keyword => keyword.keyword === candidates[0]) ? 10 : 0)
      + (currentData.enabled ? 1 : 0)
    return currentScore > selectedScore ? rule : selected
  }, null)
}

// 在候选关键词中复用已有规则，避免因为版本差异产生重复的炸车规则。
const findCrashOneDragonRule = (rules) => selectOneDragonRule(rules, crashOneDragonKeywordCandidates)

// 按关键词集合查找一条主规则，兼容精确关键词和旧版短关键词。
const findOneDragonRule = (rules, candidates) => selectOneDragonRule(rules, candidates)

// 合并保存接口的简略响应，避免旧版接口只返回 id 时丢失页面状态。
const mergeSavedLogAutomationRule = (response, fallback) => {
  const saved = response?.data ?? response
  const normalized = normalizeLogAutomationRule(saved)
  return {
    id: normalized.id || fallback.id,
    enabled: saved?.enabled != null ? normalized.enabled : fallback.enabled,
    keywords: normalized.keywords.length ? normalized.keywords : fallback.keywords,
    actions: normalized.actions.length ? normalized.actions : fallback.actions
  }
}

// 读取规则中的启动一条龙名称，只有启用规则才作为当前日志触发源回显。
const readEnabledOneDragonAction = (rule) => {
  if (!rule?.enabled) return ''
  return rule.actions.find(action => action.behavior === 'start_oneLong' && action.data.trim())?.data.trim() || ''
}

// 保存后提示用户是否把所选事件切换为日志编排触发。
const confirmOneDragonLogAutomation = (items) => new Promise(resolve => {
  const normalTimingNote = items.includes('正常结束后一条龙')
    ? '正常结束日志会在每次正常结束时触发；'
    : ''
  Modal.confirm({
    title: '新增日志编排？',
    content: `保存已完成。${normalTimingNote}${items.join('、')}可以通过日志编排启动一条龙；同意后会清空对应脚本触发字段，避免重复启动。`,
    okText: '新增日志编排',
    cancelText: '暂不新增',
    onOk: () => resolve(true),
    onCancel: () => resolve(false)
  })
})

// 合并非启动动作时按行为和参数去重，避免清理重复规则后又重复执行相同节点。
const collectNonStartActions = (primary, duplicates = []) => {
  const primaryActions = normalizeLogAutomationRule(primary).actions
  const nonStartActions = []
  const actionKeys = new Set()
  const appendAction = (action) => {
    if (action.behavior === 'start_oneLong') return
    const key = `${action.behavior}\u0000${action.data}`
    if (actionKeys.has(key)) return
    actionKeys.add(key)
    nonStartActions.push({ behavior: action.behavior, data: action.data })
  }
  primaryActions.forEach(appendAction)
  duplicates.forEach(rule => normalizeLogAutomationRule(rule).actions.forEach(appendAction))
  return { primaryActions, nonStartActions }
}

// 合并动作并保留主规则原有启动节点的位置，确保同一事件只启动当前选择的一条龙。
const mergeOneDragonActions = (primary, duplicates, dragonName) => {
  const { primaryActions, nonStartActions } = collectNonStartActions(primary, duplicates)
  const startIndex = primaryActions.findIndex(action => action.behavior === 'start_oneLong')
  const startAction = { behavior: 'start_oneLong', data: dragonName }
  const insertIndex = startIndex < 0 ? nonStartActions.length : Math.min(startIndex, nonStartActions.length)
  nonStartActions.splice(insertIndex, 0, startAction)
  return nonStartActions
}

// 合并重复规则的关键词，保留重复规则中除结束事件关键词之外的其他触发词。
const mergeOneDragonKeywords = (primary, duplicates) => {
  const keywords = normalizeLogAutomationRule(primary).keywords
  const seen = new Set(keywords.map(item => item.keyword))
  duplicates.forEach(rule => normalizeLogAutomationRule(rule).keywords.forEach(keyword => {
    if (seen.has(keyword.keyword)) return
    seen.add(keyword.keyword)
    keywords.push(keyword)
  }))
  return keywords
}

// 删除同一事件的重复规则；动作和关键词由调用方先合并到主规则。
const removeDuplicateOneDragonRules = async (rules, duplicates) => {
  for (const duplicate of duplicates) {
    if (duplicate.id) {
      await apiMethods.deleteLogAutomationRule(duplicate.id)
    }
    const index = rules.indexOf(duplicate)
    if (index >= 0) rules.splice(index, 1)
  }
}

// 监控节点的凭据绑定所属规则。涉及监控时，每条规则都在原处增删启动行为。
const hasOneDragonMonitor = rules => rules.some(rule =>
  normalizeLogAutomationRule(rule).actions.some(action => action.behavior === 'run_ai_monitor')
)

const updateOneDragonInPlace = async (rule, dragonName) => {
  const current = normalizeLogAutomationRule(rule)
  const isStart = action => action.behavior === 'start_oneLong'
  const startIndex = current.actions.findIndex(isStart)
  const actions = current.actions.filter(action => !isStart(action))
  // 移除启动行为后还有其他节点时，保留原来的启用状态、节点顺序和全部监控 ID。
  const enabled = dragonName ? true : actions.length > 0 && current.enabled
  if (!dragonName && (startIndex < 0 || (!actions.length && !current.enabled))) return rule
  if (dragonName || !actions.length) {
    // 接口要求至少一个行为，只包含启动行为的规则在关闭时保留该节点并停用。
    const start = startIndex >= 0 ? current.actions[startIndex] : { behavior: 'start_oneLong' }
    actions.splice(startIndex < 0 ? actions.length : startIndex, 0, { ...start, data: dragonName || start.data })
  }
  const payload = { id: current.id, keywords: current.keywords, enabled, actions }
  const saved = await apiMethods.updateLogAutomationRule(payload)
  return Object.assign(rule, mergeSavedLogAutomationRule(saved, payload))
}

// 为一个结束事件创建或更新唯一的启动一条龙规则，先合并并删除重复规则。
const upsertOneDragonLogRule = async (rules, candidates, dragonName) => {
  const matchingRules = findOneDragonRules(rules, candidates)
  const existing = selectOneDragonRule(matchingRules, candidates)
  if (!existing) {
    const fallback = {
      id: 0,
      enabled: true,
      keywords: [{ keyword: candidates[0], matchMode: 'contains' }],
      actions: [{ behavior: 'start_oneLong', data: dragonName }]
    }
    const response = await apiMethods.createLogAutomationRule(fallback)
    const savedRule = mergeSavedLogAutomationRule(response, fallback)
    rules.push(savedRule)
    return savedRule
  }

  const duplicates = matchingRules.filter(rule => rule !== existing)
  // 只在选中的主规则启动一次；其他规则可以继续用各自的 Key 执行巡检。
  if (hasOneDragonMonitor(matchingRules)) {
    const saved = await updateOneDragonInPlace(existing, dragonName)
    for (const duplicate of duplicates) await updateOneDragonInPlace(duplicate, '')
    return saved
  }
  const duplicateActions = duplicates.flatMap(rule => (
    normalizeLogAutomationRule(rule).actions.filter(action => action.behavior !== 'start_oneLong')
  ))
  const keywords = mergeOneDragonKeywords(existing, duplicates)
  if (duplicates.length) {
    await removeDuplicateOneDragonRules(rules, duplicates)
  }

  const actions = mergeOneDragonActions(existing, [{ actions: duplicateActions }], dragonName)
  const normalizedExisting = normalizeLogAutomationRule(existing)
  const fallback = {
    id: normalizedExisting.id,
    enabled: true,
    keywords,
    actions
  }
  const response = await apiMethods.updateLogAutomationRule(fallback)
  const savedRule = mergeSavedLogAutomationRule(response, fallback)
  Object.assign(existing, savedRule)
  return savedRule
}

// 读取一条龙列表、日志兜底规则和当前配置组脚本设置。
const loadCrashOneDragonConfig = async () => {
  if (oneDragonSettingsLoading.value) return
  oneDragonSettingsLoading.value = true
  oneDragonSettingsLoadError.value = false
  oneDragonSettingsLoaded.value = false
  oneDragonGroupState.loaded = false
  try {
    const [oneDragonResponse, rulesResponse, configResponse] = await Promise.all([
      apiMethods.getOneLongAllName(),
      apiMethods.getLogAutomationRules(),
      apiMethods.getConfig()
    ])
    crashOneDragonNames.value = normalizeOneDragonNames(oneDragonResponse)
    const rules = Array.isArray(rulesResponse) ? rulesResponse : (Array.isArray(rulesResponse?.data) ? rulesResponse.data : [])
    const normalizedRules = rules.map(normalizeLogAutomationRule)
    crashOneDragonRules.value = normalizedRules.filter(rule => (
      rule.keywords.some(keyword => crashOneDragonKeywordCandidates.includes(keyword.keyword))
    ))
    normalOneDragonRules.value = normalizedRules.filter(rule => (
      rule.keywords.some(keyword => normalOneDragonKeywordCandidates.includes(keyword.keyword))
    ))
    extraBOneDragonRules.value = normalizedRules.filter(rule => (
      rule.keywords.some(keyword => extraBOneDragonKeywordCandidates.includes(keyword.keyword))
    ))
    crashOneDragonRule.value = findCrashOneDragonRule(normalizedRules)

    const groupName = getCurrentOneDragonGroupName(configResponse)
    if (!groupName) throw new Error('当前未配置狗粮联机配置组，无法自动填充配置组设置')
    const detail = await apiMethods.getGroupDetail(groupName)
    if (!detail || detail.status !== 'success') {
      throw new Error(detail?.msg || detail?.error || '读取当前配置组失败')
    }
    const projects = findArtifactsGroupProjects(detail)
    if (!projects.length) {
      throw new Error(`配置组“${groupName}”中没有 ArtifactsGroupPurchasing 项目`)
    }

    oneDragonGroupState.groupName = groupName
    oneDragonGroupState.revision = detail.revision || ''
    oneDragonGroupState.projects = projects
    oneDragonGroupState.loaded = true

    const scriptWaitingName = readProjectDragonSetting(projects, 'waitingOneDragon')
    const scriptAfterName = readProjectDragonSetting(projects, 'afterOneDragon')
    const scriptPreKick = readProjectBooleanSetting(projects, 'preKick')
    const fallbackWaitingName = readEnabledOneDragonAction(crashOneDragonRule.value)
    const fallbackAfterName = readEnabledOneDragonAction(findOneDragonRule(normalizedRules, normalOneDragonKeywordCandidates))
    const fallbackExtraBName = readEnabledOneDragonAction(findOneDragonRule(normalizedRules, extraBOneDragonKeywordCandidates))
    crashOneDragonForm.dragonName = scriptWaitingName || fallbackWaitingName || undefined
    normalOneDragonForm.dragonName = scriptAfterName || fallbackAfterName || undefined
    extraBOneDragonForm.dragonName = fallbackExtraBName || undefined
    oneDragonTriggerMode.waiting = scriptWaitingName ? 'script' : (fallbackWaitingName ? 'log' : 'script')
    oneDragonTriggerMode.after = scriptAfterName ? 'script' : (fallbackAfterName ? 'log' : 'script')
    oneDragonLogEditingState.waiting = false
    oneDragonLogEditingState.after = false
    oneDragonLogPromptDismissed.waiting = ''
    oneDragonLogPromptDismissed.after = ''
    oneDragonLogPromptDismissed.extraB = ''
    preKickForm.enabled = scriptPreKick
    oneDragonSettingsLoaded.value = true

    // 脚本设置已有炸车方案时，自动停用同一事件的日志兜底动作。
    if (scriptWaitingName && crashOneDragonRules.value.some(rule => rule.enabled && rule.actions.some(action => action.behavior === 'start_oneLong'))) {
      try {
        await disableCrashOneDragonRules()
      } catch (error) {
        message.warning(getErrorMessage(error, '脚本设置已读取，但清理重复日志动作失败，请保存后重试'))
      }
    }
    if (scriptAfterName && normalOneDragonRules.value.some(rule => rule.enabled && rule.actions.some(action => action.behavior === 'start_oneLong'))) {
      try {
        await disableNormalOneDragonRules()
      } catch (error) {
        message.warning(getErrorMessage(error, '正常结束脚本设置已读取，但清理重复日志动作失败，请保存后重试'))
      }
    }
  } catch (error) {
    oneDragonSettingsLoadError.value = true
    message.error(getErrorMessage(error, '读取联机一条龙设置失败'))
  } finally {
    oneDragonSettingsLoading.value = false
  }
}

// 将两项一条龙名称和提前踢人开关增量写入当前配置组中的所有目标脚本项目。
const saveOneDragonGroupSettings = async (waitingOneDragon, afterOneDragon, preKick) => {
  if (!oneDragonGroupReady.value) {
    throw new Error('当前配置组不可用，无法保存联机一条龙设置')
  }
  const projects = oneDragonGroupState.projects.map(project => ({
    index: Number(project.index),
    jsScriptSettingsObject: {
      waitingOneDragon,
      afterOneDragon,
      preKick
    }
  }))
  const response = await apiMethods.saveProjectSettings(
    oneDragonGroupState.groupName,
    projects,
    undefined,
    oneDragonGroupState.revision
  )
  if (!response || response.status !== 'success') {
    throw new Error(response?.msg || response?.error || '保存配置组设置失败')
  }
  oneDragonGroupState.revision = response.revision || oneDragonGroupState.revision
  oneDragonGroupState.projects = oneDragonGroupState.projects.map(project => ({
    ...project,
    jsScriptSettingsObject: {
      ...(project.jsScriptSettingsObject || {}),
      waitingOneDragon,
      afterOneDragon,
      preKick
    }
  }))
}

// 停用所有匹配炸车关键词的启动一条龙动作，防止脚本 waitingOneDragon 与 ABGI 重复执行。
const disableCrashOneDragonRules = async () => {
  await disableOneDragonRules(crashOneDragonRules.value, crashOneDragonKeywordCandidates)
}

// 停用指定关键词规则中的启动一条龙动作，保留规则中的其他动作。
const disableOneDragonRules = async (rules, candidates) => {
  const matchingRules = findOneDragonRules(rules, candidates)
  // 用户切回脚本触发时，只修改含启动行为的规则，独立的 AI 监控规则保持原状。
  if (hasOneDragonMonitor(matchingRules)) {
    for (const rule of matchingRules) await updateOneDragonInPlace(rule, '')
    if (candidates === crashOneDragonKeywordCandidates) {
      crashOneDragonRule.value = findOneDragonRule(rules, candidates)
    }
    return
  }
  const primary = selectOneDragonRule(matchingRules, candidates)
  if (!primary) return
  const duplicates = matchingRules.filter(rule => rule !== primary)
  const duplicateActions = duplicates.flatMap(rule => (
    normalizeLogAutomationRule(rule).actions.filter(action => action.behavior !== 'start_oneLong')
  ))
  const keywords = mergeOneDragonKeywords(primary, duplicates)
  if (duplicates.length) {
    await removeDuplicateOneDragonRules(rules, duplicates)
  }

  const normalizedPrimary = normalizeLogAutomationRule(primary)
  const { nonStartActions } = collectNonStartActions(primary, [{ actions: duplicateActions }])
  const startAction = normalizedPrimary.actions.find(action => action.behavior === 'start_oneLong')
  const preservedActions = nonStartActions.length
    ? nonStartActions
    : (startAction ? [{ behavior: 'start_oneLong', data: startAction.data }] : normalizedPrimary.actions)
  const enabled = nonStartActions.length ? normalizedPrimary.enabled : false
  // 已经停用且只保留启动动作的规则无需重复请求，保证重复保存保持幂等。
  if (!(preservedActions.length === 1 && preservedActions[0].behavior === 'start_oneLong' && !normalizedPrimary.enabled)
    || duplicates.length
    || nonStartActions.length) {
    const updated = await apiMethods.updateLogAutomationRule({
      id: normalizedPrimary.id,
      keywords,
      enabled,
      actions: preservedActions
    })
    const nextRule = mergeSavedLogAutomationRule(updated, {
      id: normalizedPrimary.id,
      enabled,
      keywords,
      actions: preservedActions
    })
    Object.assign(primary, nextRule)
  }
  if (candidates === crashOneDragonKeywordCandidates) {
    crashOneDragonRule.value = findOneDragonRule(rules, candidates)
  }
}

// 停用正常结束关键词规则中的启动一条龙动作，避免脚本收尾条件之外的重复触发。
const disableNormalOneDragonRules = async () => {
  await disableOneDragonRules(normalOneDragonRules.value, normalOneDragonKeywordCandidates)
}

// 停用收尾额外B日志中的启动一条龙动作，保持该项只由用户当前选择控制。
const disableExtraBOneDragonRules = async () => {
  await disableOneDragonRules(extraBOneDragonRules.value, extraBOneDragonKeywordCandidates)
}

// 将勾选的一条龙从脚本触发切换到日志编排触发，并清空对应脚本字段防止重复启动。
const switchOneDragonToLogAutomation = async (
  waitingOneDragon,
  afterOneDragon,
  preKick,
  fillSelection,
  previousSettings
) => {
  const useWaitingLog = fillSelection.waiting && oneDragonTriggerMode.waiting === 'script' && Boolean(waitingOneDragon)
  const useAfterLog = fillSelection.after && oneDragonTriggerMode.after === 'script' && Boolean(afterOneDragon)
  if (!useWaitingLog && !useAfterLog) return

  const groupWaiting = fillSelection.waiting
    ? (useWaitingLog ? '' : waitingOneDragon)
    : previousSettings.waiting
  const groupAfter = fillSelection.after
    ? (useAfterLog ? '' : afterOneDragon)
    : previousSettings.after
  await saveOneDragonGroupSettings(groupWaiting, groupAfter, preKick)

  if (useWaitingLog) {
    await upsertOneDragonLogRule(crashOneDragonRules.value, crashOneDragonKeywordCandidates, waitingOneDragon)
    oneDragonTriggerMode.waiting = 'log'
  }
  if (useAfterLog) {
    await upsertOneDragonLogRule(normalOneDragonRules.value, normalOneDragonKeywordCandidates, afterOneDragon)
    oneDragonTriggerMode.after = 'log'
  }
}

// 保存联机一条龙与提前踢人配置，并按用户确认结果选择脚本或日志编排触发。
const saveCrashOneDragonConfig = async () => {
  if (!oneDragonSettingsLoaded.value || !oneDragonGroupReady.value || oneDragonSettingsSaving.value) return
  const fillWaiting = oneDragonFillSelection.waiting === true
  const fillAfter = oneDragonFillSelection.after === true
  const fillExtraB = oneDragonFillSelection.extraB === true
  const waitingOneDragon = fillWaiting ? String(crashOneDragonForm.dragonName || '').trim() : ''
  const afterOneDragon = fillAfter ? String(normalOneDragonForm.dragonName || '').trim() : ''
  const extraBOneDragon = fillExtraB ? String(extraBOneDragonForm.dragonName || '').trim() : ''
  const preKick = preKickForm.enabled === true
  if ((fillWaiting && waitingOneDragon && !crashOneDragonNames.value.includes(waitingOneDragon))
    || (fillAfter && afterOneDragon && !crashOneDragonNames.value.includes(afterOneDragon))) {
    message.warning('请选择有效的一条龙配置；列表未更新时请先重试读取')
    return
  }

  oneDragonSettingsSaving.value = true
  try {
    const previousWaitingOneDragon = readProjectDragonSetting(oneDragonGroupState.projects, 'waitingOneDragon')
    const previousAfterOneDragon = readProjectDragonSetting(oneDragonGroupState.projects, 'afterOneDragon')
    const previousExtraBOneDragon = readEnabledOneDragonAction(
      findOneDragonRule(extraBOneDragonRules.value, extraBOneDragonKeywordCandidates)
    )
    const waitingForGroup = fillWaiting
      ? (oneDragonTriggerMode.waiting === 'log' ? '' : waitingOneDragon)
      : previousWaitingOneDragon
    const afterForGroup = fillAfter
      ? (oneDragonTriggerMode.after === 'log' ? '' : afterOneDragon)
      : previousAfterOneDragon
    await saveOneDragonGroupSettings(waitingForGroup, afterForGroup, preKick)
    try {
      // 只有启用过对应脚本设置，或本次刚填写了对应字段时，才迁移并停用旧日志动作。
      if (fillWaiting && (waitingForGroup || previousWaitingOneDragon || (oneDragonLogEditingState.waiting && !waitingOneDragon))) await disableCrashOneDragonRules()
      if (fillAfter && (afterForGroup || previousAfterOneDragon || (oneDragonLogEditingState.after && !afterOneDragon))) await disableNormalOneDragonRules()
      if (fillExtraB && !extraBOneDragon && previousExtraBOneDragon) await disableExtraBOneDragonRules()

      const logAutomationItems = []
      if (fillWaiting && oneDragonTriggerMode.waiting === 'script' && waitingOneDragon && oneDragonLogPromptDismissed.waiting !== waitingOneDragon) logAutomationItems.push('炸车后的一条龙')
      if (fillAfter && oneDragonTriggerMode.after === 'script' && afterOneDragon && oneDragonLogPromptDismissed.after !== afterOneDragon) logAutomationItems.push('正常结束后一条龙')
      if (fillExtraB && extraBOneDragon && extraBOneDragon !== previousExtraBOneDragon && oneDragonLogPromptDismissed.extraB !== extraBOneDragon) logAutomationItems.push('收尾额外B后一条龙')
      if (logAutomationItems.length) {
        const confirmed = await confirmOneDragonLogAutomation(logAutomationItems)
        if (confirmed) {
          await switchOneDragonToLogAutomation(
            waitingOneDragon,
            afterOneDragon,
            preKick,
            { waiting: fillWaiting, after: fillAfter },
            { waiting: previousWaitingOneDragon, after: previousAfterOneDragon }
          )
          if (fillExtraB && extraBOneDragon) {
            await upsertOneDragonLogRule(extraBOneDragonRules.value, extraBOneDragonKeywordCandidates, extraBOneDragon)
          }
          oneDragonLogPromptDismissed.waiting = ''
          oneDragonLogPromptDismissed.after = ''
          oneDragonLogPromptDismissed.extraB = ''
          message.success('联机脚本设置已保存，并已新增日志编排')
        } else {
          if (fillWaiting && oneDragonTriggerMode.waiting === 'script' && waitingOneDragon) oneDragonLogPromptDismissed.waiting = waitingOneDragon
          if (fillAfter && oneDragonTriggerMode.after === 'script' && afterOneDragon) oneDragonLogPromptDismissed.after = afterOneDragon
          if (fillExtraB && extraBOneDragon) oneDragonLogPromptDismissed.extraB = extraBOneDragon
          message.success('联机脚本设置已写入配置组')
        }
      } else {
        const logModeEnabled = (fillWaiting && oneDragonTriggerMode.waiting === 'log' && waitingOneDragon)
          || (fillAfter && oneDragonTriggerMode.after === 'log' && afterOneDragon)
          || (fillExtraB && extraBOneDragon)
        // 即使用户没有改动字段，也重新合并当前事件规则，清理历史重复日志并校正各自的一条龙名称。
        if (fillWaiting && oneDragonTriggerMode.waiting === 'log' && waitingOneDragon) {
          await upsertOneDragonLogRule(crashOneDragonRules.value, crashOneDragonKeywordCandidates, waitingOneDragon)
        }
        if (fillAfter && oneDragonTriggerMode.after === 'log' && afterOneDragon) {
          await upsertOneDragonLogRule(normalOneDragonRules.value, normalOneDragonKeywordCandidates, afterOneDragon)
        }
        if (fillExtraB && extraBOneDragon && oneDragonLogPromptDismissed.extraB !== extraBOneDragon) {
          await upsertOneDragonLogRule(extraBOneDragonRules.value, extraBOneDragonKeywordCandidates, extraBOneDragon)
        }
        message.success(!fillWaiting && !fillAfter && !fillExtraB
          ? '配置组设置已写入，未勾选的一条龙设置保持不变'
          : logModeEnabled
          ? '联机脚本设置已写入配置组，已有日志编排继续生效'
          : '联机脚本设置已写入配置组，重复的日志动作已停用')
      }
      oneDragonLogEditingState.waiting = false
      oneDragonLogEditingState.after = false
    } catch (error) {
      // 配置组已经成功落盘时单独提示清理失败，避免用户误以为两项设置都没有保存。
      message.warning(`配置组设置已写入，但日志编排处理失败：${getErrorMessage(error, '请稍后重试')}`)
    }
  } catch (error) {
    message.error(getErrorMessage(error, '保存联机脚本设置失败'))
  } finally {
    oneDragonSettingsSaving.value = false
  }
}

const openRoomEditor = async (room) => {
  roomEditModal.group_name = room?.title || room?.key || ''
  roomEditModal.description = ''
  roomEditModal.is_active = false
  roomEditModal.is_open = false
  roomEditModal.open = true
  roomEditModal.queryLoading = true

  try {
    const res = await api.post('/api/abgiSSE/HomeownerQueryGroup', {
      group_name: roomEditModal.group_name
    })
    const data = res?.message
    if (!data) {
      message.error('查询房间信息失败')
      return
    }
    roomEditModal.group_name = data.group_name || roomEditModal.group_name
    roomEditModal.description = data.description || ''
    roomEditModal.is_active = data.is_active === true || data.is_active === 1 || data.is_active === '1' || data.is_active === 'true'
    roomEditModal.is_open = data.is_open === true || data.is_open === 1 || data.is_open === '1' || data.is_open === 'true'
  } catch (e) {
    message.error(getErrorMessage(e, '查询房间信息失败'))
  } finally {
    roomEditModal.queryLoading = false
  }
}

const handleRoomEditCancel = () => {
  roomEditModal.open = false
}

const handleRoomEditOk = async () => {
  if (!roomEditModal.group_name) {
    message.warning('房间名不能为空')
    return
  }

  roomEditModal.loading = true
  try {
    const res = await api.post('/api/abgiSSE/HomeownerUpdateGroup', {
      group_name: roomEditModal.group_name,
      description: roomEditModal.description,
      is_active: roomEditModal.is_active,
      is_open: roomEditModal.is_open
    })
    message.success(res?.message || '房间信息更新成功')
    roomEditModal.open = false
    await fetchOnlineDetail()
  } catch (e) {
    message.error(getErrorMessage(e, '更新房间信息失败'))
  } finally {
    roomEditModal.loading = false
  }
}

const openCreateRoom = () => {
  createRoomModal.name = ''
  createRoomModal.description = ''
  createRoomModal.open = true
}

const handleCreateRoomCancel = () => {
  createRoomModal.open = false
}

const handleCreateRoomOk = async () => {
  const name = (createRoomModal.name || '').trim()
  if (!name) {
    message.warning('请填写房间名')
    return
  }

  createRoomModal.loading = true
  try {
    const res = await api.post('/api/abgiSSE/HomeownerCreateGroup', {
      name,
      description: createRoomModal.description || ''
    })
    message.success(res?.message || '创建房间成功')
    createRoomModal.open = false
    await fetchOnlineDetail()
  } catch (e) {
    message.error(getErrorMessage(e, '创建房间失败'))
  } finally {
    createRoomModal.loading = false
  }
}

// 统一提取远端日志数组，兼容直接数组和 message/data 包装格式。
const normalizeRoomLogs = (response) => {
  if (Array.isArray(response)) return response
  if (Array.isArray(response?.message)) return response.message
  if (Array.isArray(response?.data)) return response.data
  if (Array.isArray(response?.logs)) return response.logs
  return []
}

// 格式化服务端时间，无法解析时保留原始内容。
const formatRoomLogTime = (value) => {
  if (!value) return '--'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return String(value)
  return date.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

// 将日志级别映射到可读的样式类。
const roomLogLevelClass = (level) => {
  const normalized = String(level || '').toLowerCase()
  if (normalized.includes('error') || normalized.includes('fatal') || normalized.includes('错误')) return 'log-level-error'
  if (normalized.includes('warn') || normalized.includes('警告')) return 'log-level-warn'
  return 'log-level-info'
}

// 将联机服务器事件类型转换为中文标签，未知事件保留原名称。
const roomLogEventLabel = (eventType) => {
  const labels = {
    online: '上线',
    launch: '上线',
    debug: '调试',
    reject: '拒绝',
    access_rejected: '拒绝',
    debug_rejected: '调试拒绝',
    denied: '拒绝',
    disconnect: '断开',
    offline: '断开',
    start: '发车',
    dispatch: '发车',
    car_started: '发车',
    car_finished: '联机完成',
    passenger_departed: '乘客发车',
    passenger_boarded: '乘客上车',
    car_delivery_failed: '发车失败',
    kick: '踢下线',
    admin_kick: '管理员踢下线',
    forced_disconnect: '强制断开',
    room_assigned: '分配房间',
    switch_room: '换房',
    room_switch: '换房',
    room_switched_in: '换入房间',
    room_switched_out: '换出房间',
    update_group: '配置变更',
    room_created: '创建房间',
    room_updated: '更新房间',
    room_deleted: '删除房间',
    room_owner_changed: '房主变更',
    room_membership_changed: '成员变更',
    simulated_online: '模拟上线',
    simulated_offline: '模拟下线',
    simulated_deleted: '删除模拟用户',
    simulated_updated: '更新模拟用户'
  }
  const normalized = String(eventType || '').trim()
  return labels[normalized.toLowerCase()] || normalized || '系统'
}

// 从远端读取当前打开房间的今日日志。
const loadRoomLogs = async (showErrorMessage = false) => {
  if (!roomLogModal.group_name) return
  roomLogModal.loading = true
  roomLogModal.error = ''
  try {
    const response = await apiMethods.getRoomLogs(roomLogModal.group_name)
    roomLogModal.logs = normalizeRoomLogs(response)
  } catch (error) {
    roomLogModal.logs = []
    roomLogModal.error = getErrorMessage(error, '读取房间日志失败')
    if (showErrorMessage) message.error(roomLogModal.error)
  } finally {
    roomLogModal.loading = false
  }
}

// 所有有效用户都可以打开任意房间的日志弹窗。
const openRoomLogs = async (room) => {
  roomLogModal.group_name = room.title || room.key || ''
  roomLogModal.logs = []
  roomLogModal.error = ''
  roomLogModal.open = true
  await loadRoomLogs(false)
}

// 关闭日志弹窗并清空旧错误，避免下次打开时闪现历史状态。
const handleRoomLogCancel = () => {
  roomLogModal.open = false
  roomLogModal.error = ''
}


// /**
//  * 检测是否为 WebView 环境
//  * @returns {boolean} true 表示是 WebView
//  */
// const isWebView = () => {
//   const ua = navigator.userAgent.toLowerCase()
  
//   // 1. 微信、QQ 等常见 APP 内核
//   if (ua.match(/micromessenger|qq\/|weibo/i)) {
//     return true
//   }

//   // 2. Android WebView 特征 (通常包含 'wv' 或 'version/x.x')
//   // 很多安卓内置浏览器 UserAgent 会包含 Version/4.0 这种标识，而 Chrome 浏览器通常不会
//   const isAndroid = ua.indexOf('android') > -1
//   if (isAndroid && (ua.indexOf('wv') > -1 || ua.indexOf('version/') > -1)) {
//     return true
//   }
//   return false
// }


const fetchOnlineDetail = async () => {
  try {
    const res = await api.get('/api/abgiSSE/getOnlineUser')
    detailList.value = res.map(item => ({
      key: item.group_name,
      group_id: item.group_id,
      title: item.group_name,
      description: item.description,
      count: item.count,
      members: Array.isArray(item.members) ? item.members : [],
      is_homeowner: item.is_homeowner === true || item.is_homeowner === 1 || item.is_homeowner === '1' || item.is_homeowner === 'true',
      status: item.count > 0,
      time: ''
    }))
  } catch (e) {
    message.error('获取联机详情失败')
  }
}

const fetchOnlineStatus = async () => {
  statusLoading.value = "未知"
  try {
    const res = await api.get('/api/abgiSSE/getOnlineStatus')
    // 接口返回 true/false；确保布尔值
    onlineStatus.value = res
  } catch (e) {
    console.error('获取在线状态失败', e)
    message.error('获取在线状态失败')
    onlineStatus.value = null
  } finally {
    statusLoading.value = false
  }
}

const fetchLaunchCount = async () => {
  try {
    const res = await apiMethods.getNumberOfLaunches()
    launchCount.value = res.number || 0
  } catch (e) {
    console.error('获取上线次数失败', e)
  }
}

// 刷新所有：详情 + 在线状态
const refreshAll = async () => {
  await Promise.all([fetchOnlineDetail(), fetchOnlineStatus()])
}

const clearLaunchCount = async () => {
  Modal.confirm({
    title: '确认清零？',
    content: '确定要清空上线次数吗？',
    okText: '确定',
    cancelText: '取消',
    centered: true,
    class: 'anime-modal',
    async onOk() {
      try {
        await apiMethods.clearNumberOfLaunches()
        Modal.destroyAll()
        message.success('清零成功')
        fetchLaunchCount()
      } catch (e) {
        message.error(e.message || '清零失败')
      }
    }
  })
}

const offline = (typeKey) => {
  Modal.confirm({
    title: '确认下线吗？',
    content: typeKey ? `下线【${typeKey}】？` : '确认全部下线？',
    okText: '确定',
    cancelText: '取消',
    centered: true,
    class: 'anime-modal',
    async onOk() {
      try {
        await apiMethods.offline(typeKey || 'all')
        Modal.destroyAll()
        Modal.info({ title: '下线结果', content: '下线成功', okText: '关闭', centered: true })
        await fetchOnlineDetail()
        // 下线后同时刷新在线状态
        await fetchOnlineStatus()
      } catch (e) {
        message.error(e.message || '操作失败')
      }
    }
  })
}

const StartOnline = (typeKey) => {
  Modal.confirm({
    title: '确认上线吗？',
    content: typeKey ? `上线【${typeKey}】？` : '确认一键上线？',
    okText: '确定',
    cancelText: '取消',
    centered: true,
    class: 'anime-modal',
    async onOk() {
      try {
        const response = await apiMethods.StartOnline(typeKey || 'noDebug', isDebugMode.value)
        console.log(response)
        Modal.destroyAll()
        Modal.info({ title: '上线结果', content: response, okText: '关闭', centered: true })
        await fetchOnlineDetail()
        await fetchLaunchCount() // 上线成功后刷新上线次数
        // 上线后同时刷新在线状态
        await fetchOnlineStatus()
      } catch (e) {
        console.log("=====", e)
        const errorMsg = getErrorMessage(e, '上线失败')
        message.error(errorMsg)
        // 拒绝上线时立即刷新状态，显示服务器返回的关闭原因。
        await fetchOnlineStatus()
      }
    }
  })
}

const goHome = () => {
  router.push('/')
}

onMounted(() => {
  const handleResize = () => {
    isMobile.value = window.innerWidth <= 480
  }
  window.addEventListener('resize', handleResize)
  
  // // === 在这里进行拦截 ===
  // if (isWebView()) {
  //   // 暴力替换整个页面内容
  //   document.body.innerHTML = `
  //     <div style="
  //       display: flex;
  //       flex-direction: column;
  //       justify-content: center;
  //       align-items: center;
  //       height: 100vh;
  //       background: #fff0f5;
  //       font-family: sans-serif;
  //       color: #555;
  //       text-align: center;
  //     ">
  //       <div style="font-size: 60px; margin-bottom: 20px;">🚫</div>
  //       <h2 style="color: #ff69b4;">非法访问</h2>
  //       <p>为了安全与体验，请点击右上角选择<br/><b>"在浏览器打开"</b> (Chrome / Safari)</p>
  //     </div>
  //   `
  //   // 阻止后续逻辑执行
  //   return
  // }
  
  // 正常环境则加载数据
  fetchOnlineDetail()
  fetchLaunchCount()
  // 页面进入时请求一次在线状态
  fetchOnlineStatus()
  // 配置与工坊脚本和房间列表并行读取，实际定时检测由后台负责。
  loadFallbackConfig()
  loadFallbackScripts()
  // 页面进入时同时读取 ABGI 的炸车日志编排设置。
  loadCrashOneDragonConfig()
})

onUnmounted(() => {
  const handleResize = () => {}
  window.removeEventListener('resize', handleResize)
})

</script>

<style scoped>
@import '../assets/fonts3.css';

/* 全局容器：樱花背景 */
.anime-container {
  min-height: 100vh;
  background: linear-gradient(135deg, #fff0f5 0%, #e6f7ff 100%);
  background-image: 
    radial-gradient(#ffc0cb 15%, transparent 16%),
    radial-gradient(#87ceeb 15%, transparent 16%);
  background-size: 30px 30px;
  background-position: 0 0, 15px 15px;
  font-family: 'Nunito', 'Fredoka', 'Microsoft YaHei', sans-serif;
  color: #555;
  padding: 20px;
  box-sizing: border-box;
}

/* 布局包装 */
.layout-wrapper {
  max-width: 1400px;
  margin: 0 auto;
  display: flex;
  gap: 30px;
  align-items: flex-start;
}

/* === 左侧控制面板 === */
.control-panel {
  width: 300px;
  background: rgba(255, 255, 255, 0.85);
  backdrop-filter: blur(12px);
  border-radius: 24px;
  padding: 30px 20px;
  box-shadow: 0 8px 32px rgba(255, 182, 193, 0.3);
  border: 2px solid #fff;
  position: sticky;
  top: 20px;
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.panel-header {
  text-align: center;
  margin-bottom: 10px;
}

.panel-header h1 {
  font-size: 26px;
  color: #ff69b4;
  margin: 0;
  font-weight: 800;
  letter-spacing: 1px;
}

.subtitle {
  font-size: 14px;
  color: #aab;
  margin: 5px 0 0;
}

/* 开关组 */
.switch-group {
  display: flex;
  justify-content: space-between;
  align-items: center;
  background: #fdfdfd;
  padding: 15px;
  border-radius: 16px;
  box-shadow: inset 0 2px 6px rgba(0,0,0,0.04);
}

.status-group {
  display: flex;
  justify-content: space-between;
  align-items: center;
  background: #fff8f9;
  padding: 12px;
  border-radius: 12px;
  box-shadow: inset 0 1px 4px rgba(0,0,0,0.03);
}

.status-text-small { font-size: 12px; color: #999; margin-top: 2px; }

.status-badge {
  min-width: 86px;
  text-align: center;
  padding: 6px 10px;
  border-radius: 12px;
  font-weight: 700;
  cursor: pointer;
  user-select: none;
}

.badge-online { background: #e6ffec; color: #237804; border: 1px solid #b7eb8f; }
.badge-offline { background: #fff1f0; color: #cf1322; border: 1px solid #ffa39e; }
.badge-unknown { background: #fffbe6; color: #614700; border: 1px solid #ffe58f; }

.switch-label {
  display: flex;
  flex-direction: column;
  font-weight: 700;
  color: #666;
}

.status-text {
  font-size: 12px;
  color: #ccc;
  margin-top: 2px;
}
.status-text.active { color: #ff69b4; }

/* 自定义樱花开关 */
.sakura-switch {
  width: 56px;
  height: 28px;
  background: #eee;
  border-radius: 14px;
  position: relative;
  cursor: pointer;
  transition: all 0.3s cubic-bezier(0.4, 0.0, 0.2, 1);
}

.sakura-switch.active {
  background: #ff9ebb;
  box-shadow: 0 0 10px rgba(255, 158, 187, 0.5);
}

.switch-handle {
  width: 22px;
  height: 22px;
  background: #fff;
  border-radius: 50%;
  position: absolute;
  top: 3px;
  left: 3px;
  transition: transform 0.3s cubic-bezier(0.4, 0.0, 0.2, 1);
  box-shadow: 0 2px 4px rgba(0,0,0,0.2);
}

.sakura-switch.active .switch-handle {
  transform: translateX(28px);
}

/* 上线次数面板 */
.launch-count-panel {
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  border-radius: 16px;
  padding: 20px;
  color: #fff;
  box-shadow: 0 6px 20px rgba(102, 126, 234, 0.3);
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.count-header {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 14px;
  font-weight: 600;
  opacity: 0.95;
}

.count-header .icon {
  font-size: 18px;
}

.count-display {
  font-size: 48px;
  font-weight: 800;
  text-align: center;
  letter-spacing: 2px;
  text-shadow: 0 2px 8px rgba(0, 0, 0, 0.2);
  padding: 10px 0;
}

.clear-btn {
  background: rgba(255, 255, 255, 0.2);
  border: 1px solid rgba(255, 255, 255, 0.3);
  color: #fff;
  padding: 10px;
  border-radius: 12px;
  font-weight: 600;
  font-size: 14px;
  cursor: pointer;
  transition: all 0.2s;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
}

.clear-btn:hover {
  background: rgba(255, 255, 255, 0.3);
  transform: translateY(-2px);
}

.clear-btn:active {
  transform: scale(0.95);
}

/* 可选空房检测设置沿用联机页粉色面板，字段保持单列以适配窄屏。 */
.fallback-panel {
  padding: 16px;
  border: 1px solid #ffd6e7;
  border-radius: 16px;
  background: linear-gradient(145deg, #fff6fa, #f8fcff);
}

.fallback-heading,
.fallback-script-label {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
}

.fallback-heading {
  color: #bd5686;
  font-size: 15px;
  font-weight: 700;
}

.fallback-help {
  margin: 10px 0 14px;
  color: #8d7c86;
  font-size: 12px;
  line-height: 1.7;
}

.fallback-fields {
  display: grid;
  gap: 8px;
  margin-bottom: 14px;
  color: #79646f;
  font-size: 13px;
}

.fallback-fields :deep(.ant-input-number),
.fallback-fields :deep(.ant-select) {
  width: 100%;
  min-width: 0;
}

/* 人数口径紧邻房间选择展示，避免误认为会排除自己或调试成员。 */
.fallback-room-help {
  margin: 0 0 4px;
  color: #8d7c86;
  font-size: 12px;
  line-height: 1.7;
}

.fallback-refresh {
  padding: 0;
  border: 0;
  background: transparent;
  color: #c96596;
  font-size: 12px;
  cursor: pointer;
}

.fallback-refresh:disabled {
  opacity: 0.5;
  cursor: default;
}

/* 炸车后一条龙设置沿用联机页面板风格，并明确这是 ABGI 日志编排联动。 */
.one-dragon-panel {
  padding: 16px;
  border: 1px solid #ffd6e7;
  border-radius: 16px;
  background: linear-gradient(145deg, #fffaf0, #fff6fa);
}

.one-dragon-panel :deep(.ant-select),
.one-dragon-panel :deep(.ant-btn) {
  width: 100%;
}

/* 两个一条龙设置并排展示，窄屏时自动回落为单列。 */
.one-dragon-fields {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

/* 单个设置项保持标签、选择器和说明的垂直间距。 */
.one-dragon-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

/* 事件勾选和对应标题放在同一行，便于用户明确选择要填充的项目。 */
.one-dragon-field-heading {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: 24px;
}

/* 说明文字提示实际写入的脚本设置键，降低配置误解。 */
.one-dragon-field-help,
.one-dragon-group-name {
  color: #8d7c86;
  font-size: 12px;
  line-height: 1.7;
}

/* 提前踢人开关单独占一行，避免和一条龙选择器混淆。 */
.one-dragon-toggle {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 14px;
  padding: 10px 12px;
  border: 1px solid rgba(255, 193, 218, 0.7);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.72);
}

/* 提前踢人设置的主标签使用较高对比度，说明文字继续复用辅助文字样式。 */
.one-dragon-toggle-label {
  color: #634d59;
  font-size: 14px;
  font-weight: 700;
}

/* 配置组名称单独展示，便于确认保存目标。 */
.one-dragon-group-name {
  margin-top: 10px;
  word-break: break-all;
}

@media (max-width: 680px) {
  /* 移动端将两个字段改为单列，避免选择器被压缩。 */
  .one-dragon-fields {
    grid-template-columns: 1fr;
  }
}

/* 按钮组 */
.action-buttons {
  display: flex;
  flex-direction: column;
  gap: 15px;
}

.anime-btn {
  width: 100%;
  border: none;
  padding: 14px;
  border-radius: 18px;
  font-weight: 700;
  font-size: 16px;
  color: #130202;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  transition: all 0.2s;
  box-shadow: 0 4px 15px rgba(0,0,0,0.1);
  position: relative;
  overflow: hidden;
}

.anime-btn:active {
  transform: scale(0.96);
}

.anime-btn:hover {
  transform: translateY(-3px);
  filter: brightness(1.05);
}

.btn-online {
  background: linear-gradient(135deg, #ff9a9e 0%, #fecfef 99%, #fecfef 100%);
  box-shadow: 0 4px 15px rgba(255, 154, 158, 0.4);
}

.btn-refresh {
  background: linear-gradient(135deg, #a18cd1 0%, #fbc2eb 100%);
  box-shadow: 0 4px 15px rgba(161, 140, 209, 0.4);
}

.btn-offline {
  background: linear-gradient(135deg, #84fab0 0%, #8fd3f4 100%);
  box-shadow: 0 4px 15px rgba(132, 250, 176, 0.4);
}

.btn-create {
  background: linear-gradient(135deg, #ffe259 0%, #ffa751 100%);
  box-shadow: 0 4px 15px rgba(255, 167, 81, 0.4);
}

.btn-report {
  background: linear-gradient(135deg, #ff7e5f 0%, #feb47b 100%);
  box-shadow: 0 4px 15px rgba(255, 126, 95, 0.4);
}

.btn-home {
  background: #fff;
  color: #888;
  border: 2px solid #eee;
  box-shadow: none;
}
.btn-home:hover {
  background: #f8f8f8;
  border-color: #ddd;
}

.anime-modal :deep(.ant-modal-content) {
  border-radius: 20px;
  border: 3px solid #ffcce6;
  background: #fff0f5;
  box-shadow: 0 12px 32px rgba(255, 182, 193, 0.35);
}
.anime-modal :deep(.ant-modal-header) {
  background: transparent;
  border-bottom: 2px dashed #ffb6c1;
}
.anime-modal :deep(.ant-modal-title) {
  color: #ff3385;
  text-align: center;
  font-weight: 800;
}
.anime-modal :deep(.ant-modal-footer) {
  display: flex;
  justify-content: center;
  gap: 12px;
}
.anime-modal :deep(.ant-btn) {
  border-radius: 12px;
  font-weight: 700;
}
.anime-modal :deep(.ant-btn-primary) {
  background: linear-gradient(135deg, #ff9a9e 0%, #fecfef 100%);
  border-color: #ff85ad;
  color: #fff;
}
.anime-modal :deep(.ant-input) {
  border-radius: 12px;
  border: 2px solid #ffd6e7;
  background: #fff;
}

/* === 右侧详情内容 === */
.content-area {
  flex: 1;
}

.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 60px;
  background: rgba(255,255,255,0.6);
  border-radius: 20px;
  color: #aaa;
}
.empty-icon { font-size: 48px; margin-bottom: 10px; opacity: 0.5; }

.room-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
  gap: 24px;
}

/* 房间卡片 */
.room-card {
  background: #ffffff;
  border-radius: 24px;
  padding: 24px;
  border: 1px solid #fff;
  box-shadow: 0 6px 20px rgba(176, 196, 222, 0.2);
  transition: all 0.3s ease;
  position: relative;
  overflow: hidden;
}

.room-ribbon {
  position: absolute;
  top: 14px;
  right: -46px;
  transform: rotate(45deg);
  transform-origin: center;
  background: linear-gradient(135deg, #ff6fb2 0%, #ffb6d5 100%);
  color: #fff;
  font-weight: 800;
  font-size: 12px;
  padding: 6px 56px;
  letter-spacing: 1px;
  box-shadow: 0 6px 14px rgba(255, 105, 180, 0.35);
  z-index: 2;
  user-select: none;
  pointer-events: none;
}

.room-card:hover {
  transform: translateY(-5px);
  box-shadow: 0 12px 30px rgba(255, 182, 193, 0.35);
  border-color: #ffe6ea;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 10px;
}

.card-actions {
  display: inline-flex;
  align-items: center;
  gap: 10px;
}

.room-edit-btn {
  border: 1px solid #ffd6e7;
  background: #fff0f5;
  color: #ff3385;
  font-weight: 800;
  border-radius: 10px;
  padding: 4px 10px;
  cursor: pointer;
  line-height: 1;
  transition: all 0.2s ease;
}

.room-edit-btn:hover {
  border-color: #ff9ecf;
  background: #ffe6f1;
}

/* 房主日志入口按钮。 */
.room-log-btn {
  border: 1px solid #b7eb8f;
  background: #f6ffed;
  color: #389e0d;
  font-weight: 800;
  border-radius: 10px;
  padding: 4px 10px;
  cursor: pointer;
  line-height: 1;
  transition: all 0.2s ease;
}

.room-log-btn:hover {
  border-color: #95de64;
  background: #eaffd9;
}

.room-title {
  margin: 0;
  font-size: 18px;
  color: #444;
  font-weight: 700;
}

.room-count {
  font-size: 12px;
  background: #eee;
  padding: 4px 10px;
  border-radius: 10px;
  color: #999;
}
.room-count.has-people {
  background: #e6f7ff;
  color: #1890ff;
  font-weight: 600;
}

.room-desc {
  font-size: 13px;
  color: #888;
  line-height: 1.5;
  margin-bottom: 15px;
}

.divider {
  height: 1px;
  background: repeating-linear-gradient(to right, #eee 0, #eee 5px, transparent 5px, transparent 10px);
  margin-bottom: 15px;
}

/* 成员列表 */
.member-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.member-pill {
  display: flex;
  align-items: center;
  background: #f9f9f9;
  border-radius: 12px;
  padding: 8px 12px;
  transition: background 0.2s;
}

.member-pill:hover {
  background: #fff0f5; /* 浅粉色 hover */
}

.avatar { margin-right: 8px; font-size: 14px; }
.name { flex: 1; font-size: 14px; color: #555; font-weight: 600; }

.status-tag {
  font-size: 11px;
  padding: 3px 8px;
  border-radius: 8px;
}

.tag-run {
  background: #e6ffec;
  color: #52c41a;
  border: 1px solid #b7eb8f;
}

.tag-debug {
  background: #fffbe6;
  color: #faad14;
  border: 1px solid #ffe58f;
}

.no-member {
  text-align: center;
  color: #ccc;
  font-size: 13px;
  padding: 10px 0;
}

/* 房间日志弹窗内容。 */
.room-log-heading {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  margin-bottom: 12px;
}

.room-log-room {
  min-width: 0;
  color: #555;
  font-weight: 800;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.room-log-refresh {
  flex: 0 0 auto;
  border: 1px solid #91d5ff;
  border-radius: 10px;
  background: #e6f7ff;
  color: #096dd9;
  padding: 5px 12px;
  cursor: pointer;
  font-weight: 700;
}

.room-log-refresh:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.room-log-list {
  max-height: min(55vh, 520px);
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.room-log-item {
  display: grid;
  grid-template-columns: 82px 52px 70px minmax(80px, 120px) minmax(0, 1fr);
  align-items: center;
  gap: 8px;
  padding: 9px 10px;
  border-radius: 10px;
  background: #fff;
  border: 1px solid #ffe6ef;
  color: #666;
  font-size: 13px;
}

.room-log-time {
  color: #999;
  font-variant-numeric: tabular-nums;
}

.room-log-level,
.room-log-event {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  border-radius: 7px;
  padding: 2px 6px;
  text-align: center;
  font-size: 11px;
  white-space: nowrap;
}

.log-level-info {
  color: #096dd9;
  background: #e6f7ff;
}

.log-level-warn {
  color: #d48806;
  background: #fffbe6;
}

.log-level-error {
  color: #cf1322;
  background: #fff1f0;
}

.room-log-event {
  color: #c41d7f;
  background: #fff0f6;
}

.room-log-user {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-weight: 700;
}

.room-log-message {
  min-width: 0;
  overflow-wrap: anywhere;
}

.room-log-empty,
.room-log-error {
  min-height: 100px;
  display: flex;
  justify-content: center;
  align-items: center;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.75);
  color: #aaa;
}

.room-log-error {
  color: #cf1322;
  background: #fff1f0;
}

/* === 移动端适配 === */
@media (max-width: 900px) {
  .layout-wrapper {
    flex-direction: column;
    align-items: stretch;
  }
  
  .control-panel {
    width: 100%;
    position: relative;
    top: 0;
    margin-bottom: 20px;
    padding: 20px;
    box-sizing: border-box;
  }
  
  .action-buttons {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }

  .anime-btn {
    font-size: 14px;
    padding: 10px;
  }
}

@media (max-width: 480px) {
  .anime-container {
    padding: 10px;
  }
  
  .panel-header h1 {
    font-size: 22px;
  }
  
  /* 手机端按钮两行排列 */
  .action-buttons {
    grid-template-columns: 1fr 1fr;
  }
  
  .room-grid {
    grid-template-columns: 1fr; /* 手机端单列 */
  }

  .room-log-item {
    grid-template-columns: 70px 48px 62px minmax(0, 1fr);
  }

  .room-log-message {
    grid-column: 1 / -1;
  }
}
</style>

<style>
/* 联机页液态玻璃使用深色渐变，所有覆盖仅在深色主题生效。 */
html[data-theme="dark"] .anime-container,
html[data-theme="dark"] .anime-modal:has(input[placeholder="炸弹人"], input[placeholder="房间名"], textarea[placeholder="房间描述"], .room-log-heading) {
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
  --abgi-text-muted: #6e6e73;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #409cff;
  --abgi-success: #30d158;
  --abgi-warning: #ff9f0a;
  --abgi-danger: #ff6961;
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .anime-container {
  color: var(--abgi-text);
  background: var(--abgi-bg-gradient);
}
html[data-theme="dark"] .anime-container :is(.control-panel, .room-card, .empty-state, .fallback-panel, .one-dragon-panel, .launch-count-panel) {
  color: var(--abgi-text);
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .anime-container :is(.switch-group, .status-group, .one-dragon-toggle, .member-pill, .room-count, .room-count.has-people, .room-ribbon, .status-tag, .badge-online, .badge-offline, .badge-unknown) {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
  box-shadow: none;
}
html[data-theme="dark"] .anime-container :is(.panel-header h1, .switch-label, .fallback-heading, .fallback-fields, .one-dragon-toggle-label, .room-title, .name, .room-count.has-people, .status-text.active) {
  color: var(--abgi-text);
}
html[data-theme="dark"] .anime-container :is(.subtitle, .status-text-small, .status-text, .fallback-help, .fallback-room-help, .one-dragon-field-help, .one-dragon-group-name, .room-desc, .room-count, .no-member) {
  color: var(--abgi-text-secondary);
}
/* 开关激活时使用蓝色底，关闭时保留系统蓝轨道与次文字色滑块。 */
html[data-theme="dark"] .anime-container .sakura-switch {
  background: var(--abgi-field-border);
  box-shadow: none;
}
html[data-theme="dark"] .anime-container .sakura-switch.active {
  background: var(--abgi-accent);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .anime-container .switch-handle {
  background: var(--abgi-text-secondary);
}
html[data-theme="dark"] .anime-container .sakura-switch.active .switch-handle {
  background: var(--abgi-surface-solid);
}
/* 普通操作和悬停使用次级块，主要联机操作使用系统蓝。 */
html[data-theme="dark"] .anime-container :is(.anime-btn, .clear-btn, .room-edit-btn, .room-log-btn, .fallback-refresh) {
  color: var(--abgi-text);
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
  box-shadow: none;
}
html[data-theme="dark"] .anime-container :is(.btn-online, .btn-create) { background: var(--abgi-accent); border-color: var(--abgi-accent); color: var(--abgi-text); }
html[data-theme="dark"] .anime-container :is(.anime-btn:hover, .clear-btn:hover, .room-edit-btn:hover, .room-log-btn:hover, .member-pill:hover, .fallback-refresh:hover:not(:disabled)) {
  background: var(--abgi-surface-hover);
  border-color: var(--abgi-accent);
  box-shadow: none;
}
/* 主操作悬停时保持实色背景，避免白字叠在透明底上。 */
html[data-theme="dark"] .anime-container :is(.btn-online, .btn-create):hover:not(:disabled),
html[data-theme="dark"] .anime-modal:has(input[placeholder="炸弹人"], input[placeholder="房间名"], textarea[placeholder="房间描述"], .room-log-heading) .ant-btn-primary:hover:not(:disabled) {
  background: var(--abgi-accent-text) !important;
  color: var(--abgi-text);
}
html[data-theme="dark"] .anime-container .room-card:hover {
  border-color: var(--abgi-accent);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .anime-container .divider {
  background: var(--abgi-separator);
}
html[data-theme="dark"] .anime-container .fallback-refresh {
  color: var(--abgi-text);
}
/* 运行与调试徽章保留状态含义，背景统一为深色面板色。 */
html[data-theme="dark"] .anime-container :is(.badge-online, .tag-run) {
  color: var(--abgi-success);
}
html[data-theme="dark"] .anime-container .badge-offline {
  color: var(--abgi-danger);
}
html[data-theme="dark"] .anime-container :is(.badge-unknown, .tag-debug) {
  color: var(--abgi-warning);
}
html[data-theme="dark"] .anime-container :is(.ant-checkbox-wrapper, .ant-select-selection-item, .ant-select-arrow, .ant-input-number-input) {
  color: var(--abgi-text);
}
html[data-theme="dark"] .anime-container :is(.ant-select-selector, .ant-input-number) {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
}
html[data-theme="dark"] .anime-container :is(.ant-select-focused .ant-select-selector, .ant-input-number-focused) { border-color: var(--abgi-accent) !important; }
html[data-theme="dark"] .anime-container .ant-select-selection-placeholder { color: var(--abgi-text-muted); }
/* 页面外的联机弹窗使用深色实体背景，保留已有专属选择器边界。 */
html[data-theme="dark"] .anime-modal:has(input[placeholder="炸弹人"], input[placeholder="房间名"], textarea[placeholder="房间描述"], .room-log-heading) .ant-modal-content {
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-solid) !important;
  border-color: var(--abgi-border);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .anime-modal:has(input[placeholder="炸弹人"], input[placeholder="房间名"], textarea[placeholder="房间描述"], .room-log-heading) :is(.ant-modal-header, .ant-modal-footer) {
  background: var(--abgi-surface-solid) !important;
  border-color: var(--abgi-separator);
}
html[data-theme="dark"] .anime-modal:has(input[placeholder="炸弹人"], input[placeholder="房间名"], textarea[placeholder="房间描述"], .room-log-heading) :is(.ant-modal-title, .ant-modal-close, .ant-checkbox-wrapper, .ant-radio-wrapper, .ant-form-item-label > label, .room-log-room, .room-log-item) {
  color: var(--abgi-text) !important;
}
/* 日志条目和普通按钮采用次级底，输入字段和主按钮分别覆盖。 */
html[data-theme="dark"] .anime-modal:has(input[placeholder="炸弹人"], input[placeholder="房间名"], textarea[placeholder="房间描述"], .room-log-heading) :is(.ant-btn, .room-log-refresh, .room-log-item, .room-log-empty, .room-log-error, .room-log-event, .log-level-info, .log-level-warn, .log-level-error) {
  color: var(--abgi-text);
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
  box-shadow: none;
}
html[data-theme="dark"] .anime-modal:has(input[placeholder="炸弹人"], input[placeholder="房间名"], textarea[placeholder="房间描述"], .room-log-heading) :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-select-selector) { background: var(--abgi-field) !important; color: var(--abgi-text); border-color: var(--abgi-field-border) !important; }
html[data-theme="dark"] .anime-modal:has(input[placeholder="炸弹人"], input[placeholder="房间名"], textarea[placeholder="房间描述"], .room-log-heading) .ant-btn-primary { background: var(--abgi-accent) !important; color: var(--abgi-text); border-color: var(--abgi-accent) !important; }
html[data-theme="dark"] .anime-modal:has(input[placeholder="炸弹人"], input[placeholder="房间名"], textarea[placeholder="房间描述"], .room-log-heading) :is(.ant-btn:hover:not(:disabled), .room-log-refresh:hover:not(:disabled)) { background: var(--abgi-surface-hover) !important; border-color: var(--abgi-accent) !important; }
html[data-theme="dark"] .anime-modal:has(input[placeholder="炸弹人"], input[placeholder="房间名"], textarea[placeholder="房间描述"], .room-log-heading) :is(input, textarea)::placeholder { color: var(--abgi-text-muted); }
html[data-theme="dark"] .anime-modal:has(input[placeholder="炸弹人"], input[placeholder="房间名"], textarea[placeholder="房间描述"], .room-log-heading) :is(.room-log-time, .room-log-empty, .ant-select-selection-placeholder) {
  color: var(--abgi-text-secondary);
}
html[data-theme="dark"] .anime-modal:has(input[placeholder="炸弹人"], input[placeholder="房间名"], textarea[placeholder="房间描述"], .room-log-heading) :is(.room-log-error, .log-level-error) {
  color: var(--abgi-danger);
}
html[data-theme="dark"] .anime-modal:has(input[placeholder="炸弹人"], input[placeholder="房间名"], textarea[placeholder="房间描述"], .room-log-heading) .log-level-warn {
  color: var(--abgi-warning);
}
html[data-theme="dark"] .anime-modal:has(input[placeholder="炸弹人"], input[placeholder="房间名"], textarea[placeholder="房间描述"], .room-log-heading) .log-level-info {
  color: var(--abgi-accent-text);
}
</style>

<style>
.anime-modal .ant-modal-content {
  border-radius: 20px;
  border: 3px solid #ffcce6;
  background: #fff0f5;
  box-shadow: 0 12px 32px rgba(255, 182, 193, 0.35);
}
.anime-modal .ant-modal-header {
  background: transparent;
  border-bottom: 2px dashed #ffb6c1;
}
.anime-modal .ant-modal-title {
  color: #ff3385;
  text-align: center;
  font-weight: 800;
}
.anime-modal .ant-modal-footer {
  display: flex;
  justify-content: center;
  gap: 12px;
}
.anime-modal .ant-btn {
  border-radius: 12px;
  font-weight: 700;
}
.anime-modal .ant-btn-primary {
  background: linear-gradient(135deg, #ff9a9e 0%, #fecfef 100%);
  border-color: #ff85ad;
  color: #fff;
}
.anime-modal .ant-input {
  border-radius: 12px;
  border: 2px solid #ffd6e7;
  background: #fff;
}
</style>
