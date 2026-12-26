<template>
  <section class="game-team-panel" aria-label="望月游戏队伍战斗策略生成">
    <div class="game-team-toolbar">
      <div class="game-team-uid">
        <span class="game-team-label">望月 UID</span>
        <a-select
          v-if="uidOptions.length"
          v-model:value="selectedUid"
          size="small"
          :options="uidOptions"
          :loading="loading"
          placeholder="选择 UID"
          style="min-width: 148px"
          @change="loadTeams"
        />
        <span v-else class="game-team-muted">{{ loading ? '读取中…' : '暂无可用 UID' }}</span>
        <a-button size="small" :loading="loading" @click="loadTeams(selectedUid)">刷新队伍</a-button>
      </div>
      <div class="game-team-quick-actions">
        <a-button size="small" type="link" :disabled="!teams.length" @click="selectAllTeams">全选</a-button>
        <a-button size="small" type="link" :disabled="!selectedSlots.length" @click="selectedSlots = []">清空</a-button>
      </div>
    </div>

    <a-alert
      v-if="loadError"
      type="warning"
      show-icon
      :message="loadError"
    />
    <a-alert
      v-else-if="!loading && configured && !teams.length"
      type="info"
      show-icon
      message="当前望月快照未包含游戏内队伍（gi_wardrobe.teams）。请使用最新版望月客户端重新同步后再试。"
    />
    <a-alert
      v-else-if="!loading && !configured"
      type="info"
      show-icon
      message="尚未配置望月项目目录或暂无角色快照，请先前往望月页面完成配置和首次同步。"
    />

    <div v-if="teams.length" class="game-team-grid">
      <label
        v-for="team in teams"
        :key="team.slot"
        class="game-team-card"
        :class="{ 'game-team-card--selected': selectedSlots.includes(team.slot) }"
      >
        <input
          type="checkbox"
          class="game-team-checkbox"
          :checked="selectedSlots.includes(team.slot)"
          :disabled="generating"
          @change="toggleTeam(team.slot)"
        />
        <div class="game-team-card-body">
          <div class="game-team-card-head">
            <strong>{{ displayTeamName(team) }}</strong>
            <span class="game-team-slot">队伍 {{ team.slot }}</span>
            <a-tag v-if="team.current" color="magenta" size="small">当前出战</a-tag>
          </div>
          <div class="game-team-members">
            <span v-for="charName in team.characters" :key="charName" class="game-team-member-tag">
              {{ charName }}
            </span>
          </div>
        </div>
      </label>
    </div>

    <div class="game-team-options">
      <div class="game-team-option-row">
        <span class="game-team-label">战斗场景</span>
        <a-radio-group :value="scenario" size="small" button-style="solid" @change="emit('update:scenario', $event.target.value)">
          <a-radio-button value="overworld">大世界锄地</a-radio-button>
          <a-radio-button value="domain">副本秘境</a-radio-button>
          <a-radio-button value="endgame">高难 / 危战</a-radio-button>
        </a-radio-group>
      </div>
      <div v-if="selectedTeams.length >= 2" class="game-team-option-row">
        <span class="game-team-label">多队模式</span>
        <a-radio-group v-model:value="multiTeamMode" size="small" button-style="solid">
          <a-radio-button value="merged">合并为一份通用策略</a-radio-button>
          <a-radio-button value="separate">逐队分别生成独立策略</a-radio-button>
        </a-radio-group>
      </div>
    </div>

    <a-textarea
      v-model:value="instruction"
      :maxlength="6000"
      :auto-size="{ minRows: 2, maxRows: 5 }"
      placeholder="可选：补充站场偏好、循环长度、充能要求等；留空则按角色面板与场景自动编排"
    />

    <div class="game-team-actions">
      <a-button v-if="generating" danger @click="cancelGeneration">取消生成</a-button>
      <a-button
        type="primary"
        block
        :loading="generating"
        :disabled="!canSubmit"
        @click="startGeneration"
      >
        {{ submitLabel }}
      </a-button>
    </div>

    <a-alert v-if="submitError" type="error" show-icon :message="submitError" />

    <!-- 逐队批量生成进度与结果区 -->
    <section v-if="batchResults.length" class="game-team-batch">
      <div class="game-team-batch-head">
        <div>
          <strong>逐队生成结果</strong>
          <small>{{ batchCompletedCount }}/{{ batchResults.length }} 完成</small>
        </div>
        <a-button
          type="primary"
          size="small"
          :disabled="!batchSucceededResults.length || batchSaving || generating"
          :loading="batchSaving"
          @click="saveAllBatchResults"
        >
          一键批量写入 BetterGI
        </a-button>
      </div>

      <div class="game-team-batch-list">
        <article
          v-for="item in batchResults"
          :key="item.key"
          class="game-team-batch-item"
          :class="{ 'game-team-batch-item--active': activeBatchKey === item.key }"
          @click="activeBatchKey = item.key"
        >
          <div class="game-team-batch-item-head">
            <strong>{{ item.teamName }}</strong>
            <a-tag :color="statusTagColor(item.status)">{{ statusText(item.status) }}</a-tag>
          </div>
          <small>{{ item.team.characters.join(' · ') }}</small>
          <div v-if="item.status === 'done'" class="game-team-batch-meta">
            <span>{{ item.result?.strategy?.Actions?.length || 0 }} 个动作</span>
            <span v-if="item.fileName">{{ item.fileName }}</span>
          </div>
          <div v-if="item.status === 'error'" class="game-team-batch-error">
            {{ item.error }}
          </div>
          <div class="game-team-batch-item-actions" @click.stop>
            <a-button v-if="item.status === 'done'" size="small" @click="applyBatchItemToCanvas(item)">应用到画布</a-button>
            <a-button v-if="item.status === 'error'" size="small" :disabled="generating" @click="retrySingleBatchItem(item)">重试此队</a-button>
          </div>
        </article>
      </div>

      <div v-if="activeBatchItem?.status === 'done'" class="game-team-batch-preview">
        <div class="game-team-batch-preview-title">
          <strong>{{ activeBatchItem.teamName }} · 结论摘要</strong>
          <small v-if="activeBatchItem.result?.strategyAssessment?.cycleStatus">
            循环状态：{{ activeBatchItem.result.strategyAssessment.cycleStatus }}
          </small>
        </div>
        <p>{{ activeBatchItem.result?.summary || activeBatchItem.result?.strategyAssessment?.cycleSummary || '已生成可执行策略' }}</p>
        <ul v-if="activeBatchItem.result?.warnings?.length" class="game-team-batch-warnings">
          <li v-for="(warning, idx) in activeBatchItem.result.warnings" :key="idx">{{ warning }}</li>
        </ul>
      </div>
    </section>
  </section>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Modal, message } from 'ant-design-vue'
import { apiMethods } from '@/utils/api'

const props = defineProps({
  moongazerUid: { type: String, default: '' },
  thinkingLevel: { type: String, default: 'medium' },
  scenario: { type: String, default: 'overworld' },
})
const emit = defineEmits(['update:scenario', 'candidate-ready', 'apply-strategy', 'refresh-files'])

const loading = ref(false)
const configured = ref(true)
const loadError = ref('')
const uidOptions = ref([])
const selectedUid = ref(props.moongazerUid || '')
const teams = ref([])
const selectedSlots = ref([])
const multiTeamMode = ref('merged')
const instruction = ref('')
const generating = ref(false)
const submitError = ref('')
const batchResults = ref([])
const activeBatchKey = ref('')
const batchSaving = ref(false)
let activeAbortController = null
let cancelRequested = false

const unwrap = (response) => {
  if (response?.status === 'error') throw new Error(response.message || response.error || '请求失败')
  return response?.data && typeof response.data === 'object' ? response.data : response || {}
}

const displayTeamName = (team) => {
  const raw = String(team?.name || '').trim()
  return raw || (Array.isArray(team?.characters) ? team.characters.join('·') : `队伍${team?.slot || ''}`)
}

const sanitizeFileName = (name) => {
  const cleaned = String(name || '')
    .trim()
    .replace(/[\\/:*?"<>|]+/g, '_')
    .replace(/\s+/g, '_')
    .replace(/^_+|_+$/g, '')
    .slice(0, 64)
  return cleaned || '望月队伍策略'
}

const makeStrategyFileName = (team) => {
  const base = team?.name?.trim()
    ? sanitizeFileName(team.name)
    : sanitizeFileName((team?.characters || []).join('_'))
  return `${base}.json`
}

const selectedTeams = computed(() => teams.value.filter((team) => selectedSlots.value.includes(team.slot)))
const canSubmit = computed(() => !generating.value && !loading.value && selectedTeams.value.length > 0)
const submitLabel = computed(() => {
  const count = selectedTeams.value.length
  if (!count) return '请先选择至少一支游戏队伍'
  if (count === 1) return `为「${displayTeamName(selectedTeams.value[0])}」生成策略`
  return multiTeamMode.value === 'merged'
    ? `合并生成 ${count} 队通用策略`
    : `逐队生成 ${count} 份独立策略`
})

const batchCompletedCount = computed(() => batchResults.value.filter((item) => item.status === 'done' || item.status === 'error').length)
const batchSucceededResults = computed(() => batchResults.value.filter((item) => item.status === 'done' && item.result?.strategy))
const activeBatchItem = computed(() => batchResults.value.find((item) => item.key === activeBatchKey.value) || batchSucceededResults.value[0] || batchResults.value[0] || null)

const statusTagColor = (status) => ({ pending: 'default', running: 'processing', done: 'success', error: 'error' }[status] || 'default')
const statusText = (status) => ({ pending: '等待中', running: '生成中', done: '已完成', error: '失败' }[status] || status)

const toggleTeam = (slot) => {
  if (selectedSlots.value.includes(slot)) {
    selectedSlots.value = selectedSlots.value.filter((item) => item !== slot)
  } else {
    selectedSlots.value = [...selectedSlots.value, slot]
  }
}

const selectAllTeams = () => {
  selectedSlots.value = teams.value.map((team) => team.slot)
}

const loadTeams = async (uid = '') => {
  loading.value = true
  loadError.value = ''
  try {
    const data = unwrap(await apiMethods.getMoongazerStrategyPanel(uid || undefined))
    configured.value = data?.configured !== false
    const options = Array.isArray(data?.uids)
      ? data.uids.map((item) => ({ value: String(item.uid), label: item.label || `UID ${item.uid}` }))
      : []
    uidOptions.value = options
    selectedUid.value = String(data?.selectedUid || uid || options[0]?.value || '').trim()
    teams.value = Array.isArray(data?.teams) ? data.teams : []
    const validSlots = new Set(teams.value.map((team) => team.slot))
    selectedSlots.value = selectedSlots.value.filter((slot) => validSlots.has(slot))
    if (!selectedSlots.value.length && teams.value.length) {
      const current = teams.value.find((team) => team.current)
      selectedSlots.value = [current ? current.slot : teams.value[0].slot]
    }
  } catch (error) {
    loadError.value = error?.message || error?.error || '读取望月游戏队伍失败'
    teams.value = []
    selectedSlots.value = []
  } finally {
    loading.value = false
  }
}

const requestOne = async (teamList, signal) => {
  const payload = {
    mode: 'panel-generate',
    dataSource: 'moongazer',
    moongazerUid: selectedUid.value || undefined,
    selectedTeams: teamList.map((team) => ({
      slot: team.slot,
      name: team.name || '',
      characters: [...team.characters],
      current: Boolean(team.current),
    })),
    scenario: props.scenario || 'overworld',
    thinkingLevel: props.thinkingLevel || 'medium',
    instruction: instruction.value.trim(),
  }
  const response = await apiMethods.generateAutoFightStrategyWithAI(payload, signal)
  if (response?.status === 'error') {
    throw new Error(response.message || response.error || 'AI 生成失败')
  }
  const data = unwrap(response)
  if (data?.needsClarification) {
    throw new Error(data.clarification || data.summary || 'AI 需要更多信息')
  }
  if (!data?.strategy) {
    throw new Error('AI 未返回有效策略 JSON')
  }
  return data
}

const startGeneration = async () => {
  if (!canSubmit.value) return
  submitError.value = ''
  cancelRequested = false
  const chosen = [...selectedTeams.value]

  if (chosen.length === 1 || multiTeamMode.value === 'merged') {
    generating.value = true
    const controller = new AbortController()
    activeAbortController = controller
    try {
      const result = await requestOne(chosen, controller.signal)
      const defaultFileBase = chosen.length === 1
        ? sanitizeFileName(displayTeamName(chosen[0]))
        : sanitizeFileName(`多队通用_${chosen.length}队`)
      emit('candidate-ready', {
        result,
        suggestedFileBase: defaultFileBase,
        selectedTeams: chosen,
      })
    } catch (error) {
      if (!cancelRequested && error?.name !== 'CanceledError' && error?.name !== 'AbortError') {
        submitError.value = error?.message || error?.error || error?.response?.data?.message || '生成策略失败'
      }
    } finally {
      if (activeAbortController === controller) activeAbortController = null
      generating.value = false
    }
    return
  }

  // 逐队分别生成模式
  generating.value = true
  batchResults.value = chosen.map((team) => ({
    key: `slot-${team.slot}`,
    team,
    teamName: displayTeamName(team),
    fileName: makeStrategyFileName(team),
    status: 'pending',
    result: null,
    error: '',
  }))
  activeBatchKey.value = batchResults.value[0]?.key || ''

  for (let i = 0; i < batchResults.value.length; i += 1) {
    if (cancelRequested) break
    const item = batchResults.value[i]
    item.status = 'running'
    activeBatchKey.value = item.key
    const controller = new AbortController()
    activeAbortController = controller
    try {
      const result = await requestOne([item.team], controller.signal)
      item.result = result
      item.status = 'done'
    } catch (error) {
      if (cancelRequested || error?.name === 'CanceledError' || error?.name === 'AbortError') {
        item.status = 'pending'
        break
      }
      item.error = error?.message || error?.error || error?.response?.data?.message || '生成失败'
      item.status = 'error'
    } finally {
      if (activeAbortController === controller) activeAbortController = null
    }
  }
  generating.value = false
}

const retrySingleBatchItem = async (item) => {
  if (generating.value || !item) return
  generating.value = true
  cancelRequested = false
  item.status = 'running'
  item.error = ''
  const controller = new AbortController()
  activeAbortController = controller
  try {
    const result = await requestOne([item.team], controller.signal)
    item.result = result
    item.status = 'done'
    activeBatchKey.value = item.key
  } catch (error) {
    if (!cancelRequested && error?.name !== 'CanceledError' && error?.name !== 'AbortError') {
      item.error = error?.message || error?.error || error?.response?.data?.message || '重试失败'
      item.status = 'error'
    } else {
      item.status = 'error'
    }
  } finally {
    if (activeAbortController === controller) activeAbortController = null
    generating.value = false
  }
}

const cancelGeneration = () => {
  cancelRequested = true
  activeAbortController?.abort()
  activeAbortController = null
  generating.value = false
}

const applyBatchItemToCanvas = (item) => {
  if (!item?.result?.strategy) return
  const baseName = String(item.fileName || '').replace(/\.json$/i, '')
  emit('apply-strategy', {
    strategy: item.result.strategy,
    fileBaseName: baseName,
    selectedCharacters: item.team.characters,
  })
}

const uniqueFileName = (fileName, existingSet) => {
  if (!existingSet.has(fileName.toLowerCase())) return fileName
  const stem = fileName.replace(/\.json$/i, '')
  const d = new Date()
  const stamp = `${d.getFullYear()}${String(d.getMonth() + 1).padStart(2, '0')}${String(d.getDate()).padStart(2, '0')}`
  let candidate = `${stem}_${stamp}.json`
  let index = 2
  while (existingSet.has(candidate.toLowerCase())) {
    candidate = `${stem}_${stamp}_${index}.json`
    index += 1
  }
  return candidate
}

const askConflictResolution = (conflicts) => new Promise((resolve) => {
  Modal.confirm({
    title: `检测到 ${conflicts.length} 个同名策略文件`,
    content: `BetterGI AutoFight 目录已存在以下文件：${conflicts.join('、')}。点击“覆盖原文件”将直接更新；点击“自动加后缀”将保留原文件并另存新文件。`,
    okText: '覆盖原文件',
    cancelText: '自动加后缀',
    closable: true,
    onOk: () => resolve('overwrite'),
    onCancel: (arg) => {
      if (arg && arg.triggerCancel) resolve('cancel')
      else resolve('suffix')
    },
  })
})

const saveAllBatchResults = async () => {
  const succeeded = batchSucceededResults.value
  if (!succeeded.length) return
  batchSaving.value = true
  try {
    let existingSet = new Set()
    try {
      const filesRes = unwrap(await apiMethods.getAllAutoFightFiles())
      const items = Array.isArray(filesRes?.items) ? filesRes.items : Array.isArray(filesRes) ? filesRes : []
      existingSet = new Set(items.map((item) => String(item?.name || item?.path || '').trim().toLowerCase()).filter(Boolean))
    } catch {
      existingSet = new Set()
    }

    const planned = succeeded.map((item) => item.fileName)
    const conflicts = [...new Set(planned.filter((name) => existingSet.has(name.toLowerCase())))]
    let mode = 'overwrite'
    if (conflicts.length) {
      mode = await askConflictResolution(conflicts)
      if (mode === 'cancel') return
    }

    const usedNames = new Set(existingSet)
    let okCount = 0
    const failed = []
    for (const item of succeeded) {
      const targetName = mode === 'suffix' ? uniqueFileName(item.fileName, usedNames) : item.fileName
      usedNames.add(targetName.toLowerCase())
      try {
        await apiMethods.generateAutoFightStrategy({
          format: 'json',
          fileName: targetName,
          content: JSON.stringify(item.result.strategy, null, 2),
        })
        item.fileName = targetName
        okCount += 1
      } catch (error) {
        failed.push(`${item.teamName}（${error?.message || error?.error || '写入失败'}）`)
      }
    }

    if (okCount) {
      emit('refresh-files')
      message.success(`已写入 ${okCount} 份策略到 BetterGI AutoFight 目录`)
    }
    if (failed.length) {
      message.warning(`以下策略写入失败：${failed.join('、')}`)
    }
  } finally {
    batchSaving.value = false
  }
}

watch(() => props.moongazerUid, (uid) => {
  if (uid && uid !== selectedUid.value) {
    selectedUid.value = uid
    loadTeams(uid)
  }
})

onMounted(() => {
  loadTeams(selectedUid.value)
})

onBeforeUnmount(() => {
  cancelGeneration()
})
</script>

<style scoped>
.game-team-panel { display: grid; gap: 12px; color: #3f3349; }
.game-team-toolbar, .game-team-uid, .game-team-quick-actions, .game-team-option-row, .game-team-card-head, .game-team-batch-head, .game-team-batch-item-head, .game-team-batch-preview-title { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.game-team-toolbar, .game-team-batch-head, .game-team-batch-item-head, .game-team-batch-preview-title { justify-content: space-between; }
.game-team-label { font-size: 12px; font-weight: 700; color: #5b4a69; flex: 0 0 auto; }
.game-team-muted { font-size: 12px; color: #8b7b96; }
.game-team-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(230px, 1fr)); gap: 8px; max-height: 280px; overflow-y: auto; padding-right: 2px; }
.game-team-card { display: flex; align-items: flex-start; gap: 8px; padding: 10px 11px; border: 1px solid #eadfec; border-radius: 12px; background: #fff; cursor: pointer; transition: border-color .15s, background .15s; }
.game-team-card:hover { border-color: #d9a0c2; }
.game-team-card--selected { border-color: #b24c89; background: #fff4fa; }
.game-team-checkbox { margin-top: 3px; accent-color: #b24c89; }
.game-team-card-body { display: grid; gap: 6px; min-width: 0; flex: 1; }
.game-team-card-head strong { font-size: 13px; color: #3f3349; }
.game-team-slot { font-size: 11px; color: #8b7b96; }
.game-team-members { display: flex; flex-wrap: wrap; gap: 4px; }
.game-team-member-tag { padding: 2px 7px; border-radius: 999px; background: #f4ecf8; color: #5b4a8b; font-size: 11px; }
.game-team-options { display: grid; gap: 8px; padding: 10px 12px; border: 1px solid #eadfec; border-radius: 12px; background: #fcf8fe; }
.game-team-actions { display: flex; gap: 8px; align-items: center; }
.game-team-batch { display: grid; gap: 10px; padding: 12px; border: 1px solid #eadfec; border-radius: 12px; background: #fffaff; }
.game-team-batch-head small { margin-left: 6px; color: #6f6478; font-size: 12px; }
.game-team-batch-list { display: grid; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); gap: 8px; }
.game-team-batch-item { display: grid; gap: 5px; padding: 10px; border: 1px solid #eadfec; border-radius: 10px; background: #fff; cursor: pointer; }
.game-team-batch-item--active { border-color: #b24c89; background: #fff4fa; }
.game-team-batch-item small { color: #6f6478; font-size: 11px; }
.game-team-batch-meta { display: flex; justify-content: space-between; font-size: 11px; color: #5b4a69; }
.game-team-batch-error { font-size: 11px; color: #a83e4b; }
.game-team-batch-item-actions { display: flex; gap: 6px; flex-wrap: wrap; margin-top: 2px; }
.game-team-batch-preview { display: grid; gap: 6px; padding: 10px; border-radius: 10px; background: #f8f2fb; font-size: 12px; }
.game-team-batch-preview p { margin: 0; color: #493d52; line-height: 1.5; }
.game-team-batch-warnings { margin: 0; padding-left: 16px; color: #805000; font-size: 11px; }
</style>

<style>
html[data-theme="dark"] .game-team-panel { color: #edf1f7; }
html[data-theme="dark"] .game-team-label,
html[data-theme="dark"] .game-team-card-head strong,
html[data-theme="dark"] .game-team-batch-preview p { color: #edf1f7; }
html[data-theme="dark"] .game-team-muted,
html[data-theme="dark"] .game-team-slot,
html[data-theme="dark"] .game-team-batch-item small,
html[data-theme="dark"] .game-team-batch-meta,
html[data-theme="dark"] .game-team-batch-head small { color: #b8c0d4; }
html[data-theme="dark"] .game-team-card,
html[data-theme="dark"] .game-team-batch-item { background: #252b38; border-color: rgba(226, 232, 240, 0.14); }
html[data-theme="dark"] .game-team-card--selected,
html[data-theme="dark"] .game-team-batch-item--active { background: rgba(122, 162, 247, 0.16); border-color: #7aa2f7; }
html[data-theme="dark"] .game-team-options,
html[data-theme="dark"] .game-team-batch,
html[data-theme="dark"] .game-team-batch-preview { background: #2d3444; border-color: rgba(226, 232, 240, 0.14); }
html[data-theme="dark"] .game-team-member-tag { background: rgba(122, 162, 247, 0.18); color: #dce8ff; }
html[data-theme="dark"] .game-team-batch-warnings { color: #fcd34d; }
</style>
