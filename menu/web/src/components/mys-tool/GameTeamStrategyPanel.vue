<template>
  <section class="game-team-panel" aria-label="望月游戏队伍战斗策略生成">
    <div class="game-team-toolbar">
      <div v-if="!context" class="game-team-uid">
        <span class="game-team-label">望月 UID</span>
        <a-select
          v-if="uidOptions.length"
          :value="selectedUid"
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
      <span v-else class="game-team-muted">{{ loading ? '正在读取望月队伍…' : '望月游戏队伍' }}</span>
      <div class="game-team-quick-actions">
        <a-button size="small" type="link" :disabled="generating || !teams.length" @click="selectAllTeams">全选</a-button>
        <a-button size="small" type="link" :disabled="generating || !selectedSlots.length" @click="selectedSlots = []">清空</a-button>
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
            <a-button v-if="item.status === 'done'" size="small" :disabled="batchSaving" @click="applyBatchItemToCanvas(item)">应用到草稿</a-button>
            <a-button v-if="item.status === 'error' || item.status === 'pending'" size="small" :disabled="generating || batchSaving" @click="retrySingleBatchItem(item)">重试此队</a-button>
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
// 逐队结果也必须经过和 JSON 候选相同的执行校验，失败项只供手动修正。
import { prepareGeneratedCombatStrategy, validateGeneratedCombatStrategy } from '@/utils/combatStrategyGenerated.mjs'
import { extractAIErrorDetails, requestErrorMessage } from './jsonStrategy/helpers.js'

const props = defineProps({
  moongazerUid: { type: String, default: '' },
  thinkingLevel: { type: String, default: 'medium' },
  scenario: { type: String, default: 'overworld' },
  context: { type: Object, default: null },
})
const emit = defineEmits(['update:scenario', 'candidate-ready', 'generation-error', 'apply-strategy', 'refresh-files'])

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
// 请求序号与结果批次分别管理，取消后晚到的回包无法修改新批次。
let activeRun = null
let nextBatchId = 0
let loadSequence = 0
let disposed = false

const unwrap = (response) => {
  if (response?.status && !['success', 'ok'].includes(response.status)) throw response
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
const canSubmit = computed(() => Boolean(selectedUid.value) && !generating.value && !loading.value && !batchSaving.value && selectedTeams.value.length > 0)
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

// 受控模式复用上层快照；独立调用才提供 UID 选择、刷新和网络回退。
const setTeams = (uid, list) => {
  const nextUid = String(uid || '').trim()
  const changed = selectedUid.value !== nextUid
  // UID 变化时连同旧批次的重试入口一起失效，避免混用不同账号的结果。
  if (changed) {
    cancelGeneration()
    batchResults.value = []
    activeBatchKey.value = submitError.value = ''
  }
  selectedUid.value = nextUid
  teams.value = Array.isArray(list) ? list : []
  const validSlots = new Set(teams.value.map((team) => team.slot))
  selectedSlots.value = changed ? [] : selectedSlots.value.filter(slot => validSlots.has(slot))
  if (!selectedSlots.value.length && teams.value.length) selectedSlots.value = [(teams.value.find(team => team.current) || teams.value[0]).slot]
}
const loadTeams = async (uid = '') => {
  if (props.context) return
  const request = ++loadSequence
  loading.value = true
  loadError.value = ''
  try {
    const data = unwrap(await apiMethods.getMoongazerStrategyPanel(uid || undefined))
    if (request !== loadSequence) return
    configured.value = data?.configured !== false
    uidOptions.value = Array.isArray(data?.uids) ? data.uids.map(item => ({ value: String(item.uid), label: item.label || `UID ${item.uid}` })) : []
    if (uid && data.selectedUid && String(data.selectedUid) !== String(uid)) throw new Error('所选望月 UID 不可用，请重新选择。')
    setTeams(data?.selectedUid || uid || uidOptions.value[0]?.value, data?.teams)
  } catch (error) {
    if (request !== loadSequence) return
    loadError.value = requestErrorMessage(error, '读取望月游戏队伍失败')
    setTeams(uid, [])
  } finally { if (request === loadSequence) loading.value = false }
}

const freezeTeam = (team) => Object.freeze({ slot: team.slot, name: team.name || '', characters: Object.freeze([...team.characters]), current: Boolean(team.current) })
const beginRun = () => {
  const run = { controller: new AbortController() }
  activeRun = run
  generating.value = true
  return run
}
const finishRun = (run) => {
  if (activeRun === run) { activeRun = null; generating.value = false }
}
const cancelGeneration = () => {
  const run = activeRun
  if (!run) return
  finishRun(run)
  run.controller.abort()
  for (const item of batchResults.value) if (item.status === 'running') item.status = 'pending'
}
const requestOne = async (snapshot, teamList, signal) => {
  const payload = {
    mode: 'panel-generate',
    dataSource: 'moongazer',
    moongazerUid: snapshot.moongazerUid || undefined,
    selectedTeams: teamList,
    scenario: snapshot.scenario,
    thinkingLevel: snapshot.thinkingLevel,
    instruction: snapshot.instruction,
  }
  const response = await apiMethods.generateAutoFightStrategyWithAI(payload, signal)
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
  const snapshot = Object.freeze({
    id: ++nextBatchId, moongazerUid: selectedUid.value, scenario: props.scenario || 'overworld',
    thinkingLevel: props.thinkingLevel || 'medium', instruction: instruction.value.trim(),
    teams: Object.freeze(selectedTeams.value.map(freezeTeam)), mode: multiTeamMode.value,
  })
  const run = beginRun()
  const chosen = snapshot.teams
  batchResults.value = []
  activeBatchKey.value = ''
  try {
    if (chosen.length === 1 || snapshot.mode === 'merged') {
      const result = await requestOne(snapshot, chosen, run.controller.signal)
      if (activeRun !== run) return
      emit('candidate-ready', { result, suggestedFileBase: sanitizeFileName(chosen.length === 1 ? displayTeamName(chosen[0]) : `多队通用_${chosen.length}队`), selectedTeams: chosen, ...sourceContext(snapshot) })
      return
    }
    batchResults.value = chosen.map((team, index) => ({ key: `${snapshot.id}:${index}`, snapshot, team, teamName: displayTeamName(team), fileName: makeStrategyFileName(team), status: 'pending', result: null, error: '' }))
    const rows = batchResults.value.slice()
    for (const item of rows) {
      if (activeRun !== run) break
      await generateBatchItem(run, item)
    }
  } catch (error) {
    if (activeRun === run) {
      const details = extractAIErrorDetails(error)
      const source = { dataSource: 'moongazer', moongazerUid: snapshot.moongazerUid, scenario: snapshot.scenario, selectedTeams: chosen, selectedCharacters: [...new Set(chosen.flatMap(team => team.characters))] }
      submitError.value = [requestErrorMessage(error, '生成策略失败'), ...details.diagnostics, ...details.warnings].map(item => typeof item === 'string' ? item : JSON.stringify(item)).join('；')
      emit('generation-error', { error, details, source })
    }
  } finally { finishRun(run) }
}

const sourceContext = (snapshot) => ({ dataSource: 'moongazer', moongazerUid: snapshot.moongazerUid, scenario: snapshot.scenario })
const generateBatchItem = async (run, item) => {
  activeBatchKey.value = item.key
  item.status = 'running'
  item.error = ''
  try {
    const result = await requestOne(item.snapshot, [item.team], run.controller.signal)
    if (activeRun !== run) return
    // 批量写入不会经过编辑器的应用按钮，因此在计入成功项之前完成校验。
    const options = { knownCharacters: new Set(item.team.characters) }
    try {
      const prepared = prepareGeneratedCombatStrategy(result.strategy, options)
      item.result = { ...result, strategy: prepared.strategy, warnings: [...new Set([...(result.warnings || []), ...prepared.warnings])] }
    } catch (cause) {
      cause.errorCode = 'AI_REPAIR_FAILED'
      cause.data = { failedDraft: result.strategy, diagnostics: validateGeneratedCombatStrategy(result.strategy, options), warnings: result.warnings }
      throw cause
    }
    item.status = 'done'
  } catch (error) {
    if (activeRun !== run) return
    const details = extractAIErrorDetails(error)
    item.error = [requestErrorMessage(error, '生成失败'), ...details.diagnostics, ...details.warnings].map(value => typeof value === 'string' ? value : JSON.stringify(value)).join('；')
    emit('generation-error', { error, details, source: { dataSource: 'moongazer', moongazerUid: item.snapshot.moongazerUid, scenario: item.snapshot.scenario, selectedTeams: [item.team], selectedCharacters: item.team.characters } })
    item.status = 'error'
  }
}
const retrySingleBatchItem = async (item) => {
  if (generating.value || batchSaving.value || !batchResults.value.includes(item)) return
  const run = beginRun()
  try { await generateBatchItem(run, item) } finally { finishRun(run) }
}

const applyBatchItemToCanvas = (item) => {
  if (!item?.result?.strategy) return
  const baseName = String(item.fileName || '').replace(/\.json$/i, '')
  emit('apply-strategy', {
    strategy: item.result.strategy,
    fileBaseName: baseName,
    selectedCharacters: item.team.characters,
    selectedTeams: [item.team],
    ...sourceContext(item.snapshot),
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

// 同名统一另存；所有即将写入的名字提前保留，避免覆盖已有文件或本批其他队伍。
let conflictDialog
const askConflictResolution = (conflicts) => new Promise((resolve) => {
  conflictDialog = Modal.confirm({ title: '批量写入发现同名策略', content: `以下名称会自动加后缀：${conflicts.join('、')}。`, okText: '自动加后缀并写入', cancelText: '取消', onOk: () => { resolve(true) }, onCancel: () => { resolve(false) } })
}).finally(() => { conflictDialog = null })

const saveAllBatchResults = async () => {
  if (generating.value || batchSaving.value || !batchSucceededResults.value.length) return
  // 等待目录或重名确认期间可能切换 UID；旧批次不得继续发起写入。
  const batch = batchResults.value
  const currentBatch = () => !disposed && batchResults.value === batch
  const succeeded = batchSucceededResults.value.map(row => ({ row, fileName: row.fileName, teamName: row.teamName, content: JSON.stringify(row.result.strategy, null, 2) }))
  batchSaving.value = true
  try {
    const filesRes = unwrap(await apiMethods.getAllAutoFightFiles())
    const items = Array.isArray(filesRes?.items) ? filesRes.items : Array.isArray(filesRes) ? filesRes : null
    // 先验证列表中每一项都可用于查重；不可靠的清单不能当作空目录。
    if (!items || items.some(item => !String(item?.path || item?.name || '').trim())) throw new Error('策略文件列表格式无效')
    if (!currentBatch()) return
    const usedNames = new Set(items.map(item => String(item?.path || item?.name || '').trim().toLowerCase()).filter(Boolean))
    const conflicts = new Set()
    const plan = succeeded.map((item) => {
      const targetName = uniqueFileName(item.fileName, usedNames)
      if (targetName !== item.fileName) conflicts.add(item.fileName)
      usedNames.add(targetName.toLowerCase())
      return { ...item, targetName }
    })
    if (conflicts.size && !await askConflictResolution([...conflicts])) return
    let okCount = 0
    const failed = []
    for (const item of plan) {
      if (!currentBatch()) break
      try {
        unwrap(await apiMethods.generateAutoFightStrategy({ format: 'json', fileName: item.targetName, content: item.content }))
        item.row.fileName = item.targetName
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
  } catch (error) {
    if (!disposed) message.error(`未写入策略：${requestErrorMessage(error, '无法读取 BetterGI 文件列表')}`)
  } finally {
    batchSaving.value = false
  }
}

watch(() => props.moongazerUid, (uid) => {
  if (!props.context && uid && uid !== selectedUid.value) loadTeams(uid)
})

watch(() => [props.context?.moongazerUid, props.context?.gameTeams, props.context?.moongazerLoading, props.context?.moongazerConfigured, props.context?.moongazerError], ([uid, list, pending, ready, error]) => {
  if (!props.context) return
  loading.value = Boolean(pending)
  configured.value = ready !== false
  loadError.value = error || ''
  if (uid !== selectedUid.value || list !== teams.value) setTeams(uid, list)
}, { immediate: true })

onMounted(() => {
  if (props.context) props.context.loadMoongazer?.()
  else loadTeams(selectedUid.value)
})

onBeforeUnmount(() => {
  disposed = true
  loadSequence++
  cancelGeneration()
  conflictDialog?.destroy()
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
