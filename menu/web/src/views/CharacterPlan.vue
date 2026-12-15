<template>
  <!-- 页面只对应一个配置组的脚本设置，保留原有粉色、渐变和圆角风格。 -->
  <div class="kawaii-page cultivation-surface">
    <main class="script-editor">
      <header class="script-header">
        <a-button type="text" @click="router.push('/')">← 返回首页</a-button>
        <h1>角色养成一条龙<button class="script-help" aria-label="查看功能与使用说明" title="使用说明" @click="helpOpen = true"><QuestionCircleOutlined /></button></h1>
        <p>按角色面板计算材料，保存到配置组。</p>
      </header>
      <section class="script-shell">
        <div class="script-toolbar">
          <label>配置组<a-select :value="group" :options="groupOptions" :loading="loading" :disabled="busy" show-search option-filter-prop="label" placeholder="选择配置组" @change="changeGroup" /></label>
          <a-button :disabled="busy || !group || !revision" @click="openAutoFill">按角色面板计算</a-button>
          <a-button :loading="loading" :disabled="busy && !loading" @click="reload">重新读取</a-button>
        </div>
        <a-alert v-if="error" type="error" show-icon :message="error" />
        <a-alert v-if="notice" type="info" show-icon :message="notice" closable @close="notice = ''" />
        <a-alert v-if="revision && !hasScript" type="info" show-icon message="这个配置组还没有角色养成一条龙，保存时会自动加入。" />
        <a-empty v-if="!loading && !groupOptions.length && !error" description="暂无配置组，请先在配置组管理中新建一个配置组。" />
        <template v-if="group && revision">
          <!-- 自动生成角色展示为可移除的标签，移除后立即重算两类角色材料。 -->
          <div v-if="characters.length" class="script-generated">
            <span>自动填写</span>
            <a-tag v-for="item in characters" :key="item.name" :closable="!busy" @close.prevent="removeCharacter(item.name)">{{ item.name }} · {{ item.level }}级 · {{ item.talents.join('/') }}</a-tag>
            <a-button type="link" size="small" :disabled="busy" @click="openAutoFill">调整目标</a-button>
          </div>
          <div class="script-form" :inert="busy || undefined" :aria-busy="busy">
            <section v-for="category in categories" :key="category.key" class="script-material-section">
              <div class="script-section-head"><h2>{{ category.label }}</h2><span>{{ usedSlots(category) }}/{{ category.slots.length }}</span></div>
              <div v-for="slot in visibleSlots(category)" :key="slot.name" class="script-material-row" :class="{ 'script-material-row-boss': category.key === 'boss' }">
                <label class="script-material-type">{{ category.typeLabel }} {{ slot.index + 1 }}
                  <a-select :value="settings[slot.name]" :options="materialOptions(slot)" :aria-label="`${category.typeLabel}${slot.index + 1}`" show-search option-filter-prop="label" @change="changeMaterial(slot, $event)" />
                </label>
                <label v-for="(quality, index) in category.qualities" :key="quality" class="script-material-count" :class="`quality-${index}`">{{ quality }}
                  <a-input-number :value="countValue(slot, index)" :min="0" :max="10000000" :precision="0" :disabled="settings[slot.name] === '无' || !settings[slot.name]" :aria-label="`${category.label}${slot.index + 1}${quality === '数量' ? '' : quality}数量`" placeholder="0" @change="changeCount(slot, index, $event)" />
                </label>
                <a-button type="text" class="script-remove" :disabled="settings[slot.name] === '无'" :aria-label="`清空${category.label}${slot.index + 1}`" @click="clearSlot(slot)">清空</a-button>
              </div>
              <p v-if="!category.slots.length" class="script-muted">当前脚本没有提供这类材料。</p>
              <a-button v-if="category.slots.length > 1" type="link" size="small" class="script-expand" @click="expanded[category.key] = !expanded[category.key]">{{ expanded[category.key] ? '收起空位' : '展开全部空位' }}</a-button>
            </section>
            <!-- 队伍和恢复能量直接显示，其余脚本开关收进更多设置。 -->
            <section class="script-options">
              <label v-if="fieldMap.teamName">挑战队伍名称<a-input v-model:value="settings.teamName" :maxlength="200" placeholder="填写游戏中的队伍名称" /></label>
              <a-checkbox v-if="fieldMap.energyMax" v-model:checked="settings.energyMax">挑战前恢复满能量</a-checkbox>
            </section>
            <details v-if="extraFields.length" class="script-extra">
              <summary>更多设置</summary>
              <div v-for="field in extraFields" :key="field.name" class="script-extra-field">
                <a-checkbox v-if="field.type === 'checkbox'" v-model:checked="settings[field.name]" :title="field.label">{{ shortLabel(field) }}</a-checkbox>
                <label v-else-if="field.type === 'select'">{{ shortLabel(field) }}<a-select v-model:value="settings[field.name]" :options="field.options.map((value) => ({ value, label: value }))" /></label>
                <label v-else-if="field.type === 'input-text'">{{ shortLabel(field) }}<a-input v-model:value="settings[field.name]" /></label>
              </div>
            </details>
            <a-checkbox v-if="fieldMap.unfairContractTerms" v-model:checked="settings.unfairContractTerms" class="script-terms" :title="fieldMap.unfairContractTerms.label">已阅读并同意脚本使用条款（运行前需勾选）</a-checkbox>
          </div>
          <footer class="script-save-bar">
            <div><strong>{{ dirty ? '有未保存修改' : '已读取当前配置' }}</strong><span>数量填目标库存量，脚本运行时检查已有材料。</span></div>
            <a-button :disabled="busy" @click="clearMaterials">清空材料</a-button>
            <a-button type="primary" :loading="saving" :disabled="busy || !dirty" @click="save">保存到配置组</a-button>
          </footer>
        </template>
      </section>
      <!-- 备份默认折叠，删除记录不会删除当前角色和脚本设置。 -->
      <details v-if="group && revision" class="script-history" @toggle="historyToggle">
        <summary>同步与备份记录</summary>
        <div class="script-history-toolbar"><span>保存自动备份，可恢复或删除。</span><a-button size="small" :loading="historyLoading" @click="loadHistory">刷新</a-button></div>
        <article v-for="record in groupHistory" :key="record.id" class="script-history-row">
          <div><strong>#{{ record.id }} {{ operationLabel(record.operation) }}</strong><span>{{ formatCultivationTime(record.createdAt) }} · {{ statusLabel(record.status) }}</span><small v-if="record.error">{{ record.error }}</small></div>
          <a-button size="small" :disabled="busy || !!deletingId || !['success', 'recovery_required'].includes(record.status)" @click="restore(record)">恢复</a-button>
          <a-button size="small" danger :loading="deletingId === record.id" :disabled="busy || !!deletingId || record.status === 'pending'" @click="deleteHistory(record)">删除</a-button>
        </article>
        <a-empty v-if="!historyLoading && !groupHistory.length" description="暂无备份记录" />
      </details>
    </main>
    <!-- 帮助只解释填写和保存，复杂实现不进入用户操作流程。 -->
    <a-modal wrap-class-name="cultivation-surface" :open="helpOpen" title="使用说明" :width="510" centered @cancel="helpOpen = false">
      <ol class="script-help-text">
        <li>选配置组，点“按角色面板计算”。</li>
        <li>选角色、设目标，自动读取面板当前等级和天赋，算出所需材料。</li>
        <li>点“保存到配置组”，再从配置组管理运行脚本。</li>
      </ol>
      <p class="script-help-note">填写的是目标库存量。移除角色会重算；清空材料后保存才会写入。每次保存都有备份，删除记录只删除备份。</p>
      <template #footer><a-button type="primary" @click="helpOpen = false">我知道了</a-button></template>
    </a-modal>
    <!-- 自动填写使用独立草稿，取消弹窗不改变主表单和配置文件。 -->
    <a-modal wrap-class-name="cultivation-surface" :open="autoOpen" title="按角色面板计算" :width="800" @cancel="closeAuto">
      <div class="script-auto">
        <a-alert v-if="autoError" type="error" show-icon :message="autoError" />
        <label>角色面板<a-select :value="panelKey || undefined" :options="panelOptions" :loading="catalogLoading" :disabled="catalogLoading" placeholder="选择角色面板" @change="changePanel" /></label>
        <p v-if="catalog.panel" class="script-muted">当前等级、天赋来自此面板 · {{ formatCultivationTime(catalog.panel.updatedAt) }}</p>
        <a-alert v-if="!panelKey && !catalogLoading" type="info" show-icon :message="catalog.panels.length ? '请选择角色面板。' : '暂无面板，请先在米游社工具更新角色面板；也可选择手动填写。'" />
        <p v-if="autoSourceNotice" class="script-muted">{{ autoSourceNotice }}</p>
        <label>选择角色<a-select v-model:value="selectedNames" mode="multiple" :options="characterOptions" :loading="catalogLoading" :disabled="catalogLoading || !panelKey || !catalogReady" show-search option-filter-prop="label" placeholder="选择需要培养的角色" /></label>
        <ScriptCharacterTargets v-for="(item, index) in autoDraft" :key="item.name" :model-value="item" :current-readonly="!!item.uid" :ascension-readonly="!!item.uid && currentMap[item.name]?.ascension != null" @update:model-value="autoDraft[index] = $event" @remove="selectedNames = selectedNames.filter((name) => name !== item.name)" />
        <!-- 选择角色或调整目标后实时计算，确认按钮只把已显示的结果填到主表单。 -->
        <div v-if="autoDraft.length || characters.length" class="script-auto-result" aria-live="polite">
          <strong>{{ autoCalculating ? '正在自动计算…' : '自动计算结果' }}</strong>
          <template v-if="autoResult && !autoCalculating">
            <p v-for="row in autoPreviewRows" :key="row.label">{{ row.label }}：{{ row.text }}</p>
            <small>同种材料已合并，武器与队伍保留原值。</small>
          </template>
          <p v-else-if="!autoCalculating">选择角色和目标后自动计算。</p>
        </div>
        <details v-if="legacy.length" class="script-legacy">
          <summary>导入旧计划的角色目标（原记录保留）</summary>
          <div v-for="plan in legacy" :key="plan.id"><span>{{ plan.name || '旧计划' }} {{ plan.uid ? `· ${plan.uid}` : '' }}{{ plan.paused ? ' · 原已暂停' : '' }}</span><a-button size="small" :disabled="!!plan.error" @click="importLegacy(plan)">导入</a-button><small v-if="plan.error">{{ plan.error }}</small></div>
        </details>
      </div>
      <template #footer><a-button @click="closeAuto">取消</a-button><a-button type="primary" :loading="autoCalculating" :disabled="!canApplyAuto" @click="applyAuto">使用计算结果</a-button></template>
    </a-modal>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Modal, message } from 'ant-design-vue'
import { QuestionCircleOutlined } from '@ant-design/icons-vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { apiMethods } from '@/utils/api'
import { ascensionBounds, cultivationErrorText, formatCultivationTime, isValidCultivationTarget } from '@/utils/cultivation.mjs'
import ScriptCharacterTargets from '@/components/character-plan/ScriptCharacterTargets.vue'
import '@/components/character-plan/workbench.css'

// 主表单只持有当前配置组，保存版本、自动填写角色与材料一起记住。
const router = useRouter()
const route = useRoute()
const group = ref('')
const groups = ref([])
const fields = ref([])
const settings = ref({})
const characters = ref([])
const revision = ref('')
const baseline = ref('')
const hasScript = ref(false)
const legacy = ref([])
const loading = ref(false)
const saving = ref(false)
const calculating = ref(false)
const error = ref('')
const notice = ref('')
const expanded = ref({ talent: false, boss: false, weapon: false })
const helpOpen = ref(false)
const history = ref([])
const historyLoading = ref(false)
const deletingId = ref(0)
let disposed = false
let documentSequence = 0
let historySequence = 0
let calculateSequence = 0
let calculateController
const clone = (value) => JSON.parse(JSON.stringify(value))
const snapshot = () => JSON.stringify([settings.value, characters.value])
const dirty = computed(() => !!revision.value && snapshot() !== baseline.value)
const busy = computed(() => loading.value || saving.value || calculating.value)
const groupOptions = computed(() => groups.value.map((value) => ({ value, label: value })))
const fieldMap = computed(() => Object.fromEntries(fields.value.map((field) => [field.name, field])))
const extraFields = computed(() => fields.value.filter((field) => !/^(talentBook|boss|weapon)/.test(field.name) && !['teamName', 'energyMax', 'unfairContractTerms'].includes(field.name)))
const shortLabel = (field) => field.name === 'ifClearLog' ? '下次运行时清空脚本已完成记录' : field.label.split('\n')[0]
const checkResponse = (response) => { if (response?.status !== 'success') throw new Error(response?.message || '操作失败'); return response.data }
const rememberGroup = (value) => { try { localStorage.setItem('cultivation-script-group', value) } catch { /* 禁止存储时仍可在本次会话使用。 */ } }

// 材料槽位来自脚本，数量拆为品质输入，主表单直接展示保存结果。
const categories = computed(() => [
  { key: 'talent', label: '天赋书', typeLabel: '天赋书类型', prefix: 'talentBookName', count: 'talentBookRequireCounts', qualities: ['绿', '蓝', '紫'] },
  { key: 'boss', label: '首领材料', typeLabel: '首领', prefix: 'bossName', count: 'bossRequireCounts', qualities: ['数量'] },
  { key: 'weapon', label: '武器材料', typeLabel: '武器材料类型', prefix: 'weaponName', count: 'weaponMaterialRequireCounts', qualities: ['绿', '蓝', '紫', '金'] }
].map((category) => ({
  ...category,
  slots: fields.value.filter((field) => new RegExp(`^${category.prefix}\\d+$`).test(field.name)).map((field) => ({
    ...field, category: category.key, tiers: category.qualities.length,
    index: Number(field.name.slice(category.prefix.length)), count: category.count + field.name.slice(category.prefix.length)
  })).sort((left, right) => left.index - right.index)
})))
const activeSlot = (slot) => settings.value[slot.name] && settings.value[slot.name] !== '无'
const usedSlots = (category) => category.slots.filter(activeSlot).length
const visibleSlots = (category) => {
  if (expanded.value[category.key]) return category.slots
  const active = category.slots.filter(activeSlot)
  // 有材料时只显示已用槽位，首次填写则保留一行空位，避免空表单占满页面。
  return active.length ? active : category.slots.slice(0, 1)
}
const materialOptions = (slot) => {
  const options = slot.options.map((value) => ({ value, label: value }))
  const value = settings.value[slot.name]
  if (value && !slot.options.includes(value)) options.unshift({ value, label: `${value}（请确认类型）` })
  return options
}
const countValue = (slot, index) => {
  const raw = String(settings.value[slot.count] || '').split('-')[index]
  return /^\d+$/.test(raw || '') ? Number(raw) : null
}
const manualMaterial = (slot) => {
  if (slot.category !== 'weapon' && characters.value.length) {
    characters.value = []
    notice.value = '已转为手动填写，当前材料保留。'
  }
}
const changeMaterial = (slot, value) => {
  manualMaterial(slot)
  settings.value[slot.name] = value
  if (value === '无') settings.value[slot.count] = ''
}
const changeCount = (slot, index, value) => {
  manualMaterial(slot)
  const counts = Array.from({ length: slot.tiers }, (_, part) => countValue(slot, part) ?? 0)
  counts[index] = value ?? 0
  settings.value[slot.count] = counts.join('-')
}
const clearSlot = (slot) => changeMaterial(slot, '无')
const clearMaterials = () => {
  characters.value = []
  for (const category of categories.value) for (const slot of category.slots) {
    settings.value[slot.name] = '无'
    settings.value[slot.count] = ''
  }
  notice.value = '材料已清空，保存后写入配置组。'
}

// 切换组和离开时保护未保存填写，正常保存只需一次点击。
const confirmDiscard = () => !dirty.value ? Promise.resolve(true) : new Promise((resolve) => Modal.confirm({
  title: '放弃未保存的填写？', content: '材料还没有保存到配置组。', okText: '放弃修改', cancelText: '继续填写',
  centered: true, wrapClassName: 'cultivation-surface', onOk: () => resolve(true), onCancel: () => resolve(false)
}))
const loadDocument = async (name = '') => {
  const request = ++documentSequence
  loading.value = true
  error.value = ''
  try {
    const data = checkResponse(await apiMethods.getCultivationScript(name))
    if (disposed || request !== documentSequence) return
    groups.value = data.groups || []
    group.value = data.group || ''
    fields.value = data.fields || []
    settings.value = data.settings || {}
    characters.value = data.characters || []
    revision.value = data.revision || ''
    legacy.value = data.legacy || []
    hasScript.value = !!data.hasScript
    notice.value = data.notice || ''
    baseline.value = snapshot()
    if (group.value) rememberGroup(group.value)
  } catch (cause) {
    if (!disposed && request === documentSequence) error.value = cultivationErrorText(cause, '读取失败，已保留当前填写')
  } finally { if (!disposed && request === documentSequence) loading.value = false }
}
const changeGroup = async (name) => { if (!busy.value && await confirmDiscard()) await loadDocument(name) }
const reload = async () => { if (!busy.value && await confirmDiscard()) await loadDocument(group.value) }
const save = async () => {
  if (busy.value || !revision.value) return
  saving.value = true
  error.value = ''
  try {
    const response = await apiMethods.saveCultivationScript({ group: group.value, revision: revision.value, settings: settings.value, characters: characters.value })
    const data = checkResponse(response)
    settings.value = data.settings
    characters.value = data.characters || characters.value
    revision.value = data.revision
    baseline.value = snapshot()
    hasScript.value = true
    notice.value = ''
    message.success(`已保存到「${group.value}」，备份 #${response.recordId}`)
    await loadHistory()
  } catch (cause) { error.value = cultivationErrorText(cause, '保存失败，当前填写已保留') } finally { saving.value = false }
}

// 默认读取当前账号或唯一面板；面板角色只编辑目标，手动当前值需主动切换来源。
const autoOpen = ref(false)
const autoError = ref('')
const autoSourceNotice = ref('')
const autoDraft = ref([])
const selectedNames = ref([])
const catalogLoading = ref(false)
const catalogReady = ref(false)
const catalog = ref({ names: [], panels: [], characters: [] })
const panelKey = ref('')
let catalogSequence = 0
const panelOptions = computed(() => [
  ...catalog.value.panels.map((panel) => ({ value: JSON.stringify([panel.uid, panel.region]), label: `${panel.nickname || '面板'} · ${panel.uid} · ${panel.region}` })),
  { value: 'manual', label: '手动填写当前状态' }
])
const characterOptions = computed(() => panelKey.value === 'manual'
  ? catalog.value.names.map((value) => ({ value, label: value }))
  : catalog.value.characters.map((item) => ({ value: item.name, label: `${item.name} · ${item.level}级 · ${item.talents.join('/')}`, disabled: !!item.error })))
const currentMap = computed(() => Object.fromEntries(catalog.value.characters.map((item) => [item.name, item])))
const newCharacter = (name) => {
  const current = currentMap.value[name]
  const currentLevel = current?.level || 1
  const [uid = '', region = ''] = panelKey.value && panelKey.value !== 'manual' ? JSON.parse(panelKey.value) : []
  const bounds = ascensionBounds(currentLevel)
  const currentTalents = current?.talents || [1, 1, 1]
  const caps = [1, 1, 2, 4, 6, 8, 10]
  const inferred = Math.max(...currentTalents) > caps[bounds[0]] ? bounds[1] : bounds[0]
  return { name, uid, region, currentLevel, currentAscension: current?.ascension ?? inferred, currentTalents, level: 90, ascension: 6, talents: [10, 10, 10] }
}
const syncAutoCurrent = () => {
  const previousCount = autoDraft.value.length
  // 切换账号时移除该面板没有的角色，禁止继续使用上一个账号的等级。
  if (panelKey.value !== 'manual') autoDraft.value = autoDraft.value.filter((item) => currentMap.value[item.name])
  autoDraft.value = autoDraft.value.map((item) => {
    if (panelKey.value === 'manual') return { ...item, uid: '', region: '' }
    const current = newCharacter(item.name)
    const [minimum, maximum] = ascensionBounds(current.currentLevel)
    const samePanel = item.uid === current.uid && item.region === current.region
    const confirmed = samePanel ? Math.max(current.currentAscension, Math.max(minimum, Math.min(maximum, item.currentAscension))) : current.currentAscension
    return { ...item, uid: current.uid, region: current.region, currentLevel: current.currentLevel,
      currentAscension: currentMap.value[item.name].ascension ?? confirmed, currentTalents: current.currentTalents }
  })
  selectedNames.value = autoDraft.value.map((item) => item.name)
  if (autoDraft.value.length < previousCount) autoSourceNotice.value = '已移除此面板中没有的角色，请重新选择。'
}
const loadCatalog = async () => {
  const request = ++catalogSequence
  catalogLoading.value = true
  catalogReady.value = false
  autoError.value = ''
  try {
    const manual = panelKey.value === 'manual'
    const [uid, region] = panelKey.value && !manual ? JSON.parse(panelKey.value) : []
    const data = checkResponse(await apiMethods.getCultivationScriptCharacters(manual ? { manual: true } : uid ? { uid, region } : {}))
    if (!disposed && request === catalogSequence) {
      catalog.value = data
      if (data.uid && data.region) panelKey.value = JSON.stringify([data.uid, data.region])
      catalogReady.value = true
      if (panelKey.value) syncAutoCurrent()
      return true
    }
    return false
  } catch (cause) {
    if (!disposed && request === catalogSequence) {
      catalog.value = { ...catalog.value, characters: [] }
      autoError.value = cultivationErrorText(cause, '面板读取失败，请更新面板或选择手动填写')
    }
    return false
  }
  finally { if (!disposed && request === catalogSequence) catalogLoading.value = false }
}
const changePanel = async (value) => {
  panelKey.value = value
  autoSourceNotice.value = ''
  await loadCatalog()
}
watch(selectedNames, (names) => {
  const previous = new Map(autoDraft.value.map((item) => [item.name, item]))
  autoDraft.value = names.map((name) => previous.get(name) || newCharacter(name))
}, { flush: 'sync' })
const openAutoFill = async () => {
  autoError.value = ''
  autoSourceNotice.value = ''
  autoDraft.value = clone(characters.value)
  selectedNames.value = autoDraft.value.map((item) => item.name)
  const bound = characters.value.find((item) => item.uid && item.region)
  if (bound) panelKey.value = JSON.stringify([bound.uid, bound.region])
  autoOpen.value = true
  await loadCatalog()
}
const cancelCalculation = () => { calculateSequence++; calculateController?.abort(); calculating.value = false }
const closeAuto = () => { cancelAutoPreview(); catalogSequence++; catalogLoading.value = false; autoOpen.value = false }
const calculate = async (items) => {
  cancelCalculation()
  const request = ++calculateSequence
  calculateController = new AbortController()
  calculating.value = true
  try {
    const response = await apiMethods.calculateCultivationScript(clone(items), calculateController.signal)
    if (disposed || request !== calculateSequence) return false
    Object.assign(settings.value, checkResponse(response))
    characters.value = response.characters || clone(items)
    notice.value = items.length ? '已自动填写，确认材料后保存即可。' : '已移除全部角色，天赋书与首领材料已清空。'
    return true
  } finally { if (!disposed && request === calculateSequence) calculating.value = false }
}
// 弹窗实时计算只更新预览，快速修改会取消旧请求，结果与当前目标一致时才允许使用。
const autoCalculating = ref(false)
const autoResult = ref(null)
let autoTimer
let autoController
let autoSequence = 0
const autoSignature = computed(() => JSON.stringify([panelKey.value, autoDraft.value]))
const canApplyAuto = computed(() => !catalogLoading.value && !autoCalculating.value && !autoError.value && autoResult.value?.signature === autoSignature.value && (!!selectedNames.value.length || !!characters.value.length))
const autoPreviewRows = computed(() => categories.value.filter((category) => category.key !== 'weapon').map((category) => {
  const values = autoResult.value?.settings || {}
  const rows = category.slots.filter((slot) => values[slot.name] && values[slot.name] !== '无').map((slot) => {
    const counts = String(values[slot.count] || '').split('-')
    return `${values[slot.name]} ${category.qualities.map((quality, index) => `${quality === '数量' ? '' : quality}${counts[index] || 0}`).join(' / ')}`
  })
  return { label: category.label, text: rows.join('；') || '无需补充' }
}))
const cancelAutoPreview = () => {
  clearTimeout(autoTimer)
  autoController?.abort()
  autoSequence++
  autoCalculating.value = false
  autoResult.value = null
}
watch([autoDraft, panelKey, catalogLoading, autoOpen], () => {
  cancelAutoPreview()
  if (!autoOpen.value || catalogLoading.value || !catalogReady.value || !panelKey.value) return
  autoError.value = ''
  const missing = panelKey.value !== 'manual' && autoDraft.value.find((item) => !currentMap.value[item.name] || currentMap.value[item.name].error)
  if (missing) { autoError.value = `${missing.name}的面板数据缺失，请更新面板或重新选择。`; return }
  const signature = autoSignature.value
  const items = clone(autoDraft.value)
  const request = autoSequence
  autoCalculating.value = true
  autoTimer = setTimeout(async () => {
    autoController = new AbortController()
    try {
      const response = await apiMethods.calculateCultivationScript(items, autoController.signal)
      if (disposed || request !== autoSequence) return
      autoResult.value = { signature, settings: checkResponse(response), characters: response.characters || items }
    } catch (cause) {
      if (!disposed && request === autoSequence) autoError.value = cultivationErrorText(cause, '自动计算失败，请检查面板与目标')
    } finally { if (!disposed && request === autoSequence) autoCalculating.value = false }
  }, 220)
}, { deep: true })
const applyAuto = () => {
  if (!canApplyAuto.value) return
  Object.assign(settings.value, autoResult.value.settings)
  characters.value = clone(autoResult.value.characters)
  notice.value = characters.value.length ? '已按角色当前状态计算，保存后生效。' : '已移除全部角色，天赋书与首领材料已清空。'
  closeAuto()
}
const removeCharacter = async (name) => {
  if (busy.value) return
  error.value = ''
  try { await calculate(characters.value.filter((item) => item.name !== name)) }
  catch (cause) { error.value = cultivationErrorText(cause, '重算失败，原材料已保留') }
}
const importLegacy = (plan) => {
  autoDraft.value = clone(plan.characters || [])
  selectedNames.value = autoDraft.value.map((item) => item.name)
  autoError.value = ''
  if (catalogReady.value && panelKey.value) syncAutoCurrent()
  else if (plan.notice) message.warning(plan.notice)
}

// 备份按当前配置组展示，恢复时同样自动保存恢复前的内容。
const groupHistory = computed(() => history.value.filter((item) => item.groups?.some((name) => name.toLowerCase() === group.value.toLowerCase())))
const operationLabel = (operation) => ({ script_save: '保存配置', script_restore: '恢复配置', upsert: '旧版保存', delete: '旧版删除', sync: '旧版同步', recalculate: '旧版重算', restore: '旧版恢复', bind: '旧版绑定' }[operation] || operation)
const statusLabel = (status) => ({ success: '成功', pending: '进行中', rolled_back: '失败已回滚', recovery_required: '需要恢复' }[status] || status)
const loadHistory = async () => {
  const request = ++historySequence
  historyLoading.value = true
  try {
    const data = checkResponse(await apiMethods.getCharacterPlanHistory())
    if (!disposed && request === historySequence) history.value = data || []
  } catch (cause) { if (!disposed && request === historySequence) message.error(cultivationErrorText(cause, '读取备份失败')) }
  finally { if (!disposed && request === historySequence) historyLoading.value = false }
}
const historyToggle = (event) => { if (event.target.open) loadHistory() }
const deleteHistory = (record) => Modal.confirm({
  title: record.status === 'recovery_required' ? '删除仍需恢复的备份？' : '删除这条备份记录？',
  content: '删除后无法通过此记录恢复，当前材料和配置不会改变。', okText: '删除', cancelText: '取消', okType: 'danger', centered: true, wrapClassName: 'cultivation-surface',
  onOk: async () => {
    deletingId.value = record.id
    try {
      checkResponse(await apiMethods.deleteCharacterPlanHistory(record.id, record.status === 'recovery_required'))
      historySequence++
      history.value = history.value.filter((item) => item.id !== record.id)
      message.success('备份已删除')
    } catch (cause) { message.error(cultivationErrorText(cause, '删除失败')) } finally { deletingId.value = 0 }
  }
})
const restore = (record) => Modal.confirm({
  title: '恢复这次操作之前的配置？', content: `将恢复「${group.value}」的脚本配置${dirty.value ? '，当前未保存的填写会被替换' : ''}。旧计划记录保持不变。`,
  okText: '恢复', cancelText: '取消', centered: true, wrapClassName: 'cultivation-surface',
  onOk: async () => {
    saving.value = true
    error.value = ''
    try {
      checkResponse(await apiMethods.restoreCultivationScript({ group: group.value, revision: revision.value, recordId: record.id }))
      await loadDocument(group.value)
      await loadHistory()
      message.success('配置已恢复，并已备份恢复前的内容')
    } catch (cause) { error.value = cultivationErrorText(cause, '恢复失败') } finally { saving.value = false }
  }
})

// 米游社只传递角色与目标，用户确认前不会修改材料和配置文件。
const transferFromRoute = async () => {
  const name = typeof route.query.character === 'string' ? route.query.character : ''
  if (!name) return
  if (route.query.uid && route.query.region) panelKey.value = JSON.stringify([String(route.query.uid), String(route.query.region)])
  // 来自米游社的明确账号优先于配置组以前记住的角色账号。
  const incomingPanel = panelKey.value
  await openAutoFill()
  if (incomingPanel && panelKey.value !== incomingPanel) { panelKey.value = incomingPanel; await loadCatalog() }
  let item = newCharacter(name)
  if (typeof route.query.target === 'string') {
    try {
      const target = JSON.parse(route.query.target)
      if (!isValidCultivationTarget(target)) throw new Error('目标无效')
      const [minimum, maximum] = ascensionBounds(item.currentLevel)
      const currentAscension = currentMap.value[name]?.ascension ?? (target.currentAscension != null && target.currentAscension >= minimum && target.currentAscension <= maximum ? target.currentAscension : item.currentAscension)
      item = { ...item, level: target.level, ascension: target.ascension, talents: target.talents, currentAscension }
    } catch { autoError.value = '目标未能带入，请重新确认目标。' }
  }
  autoDraft.value = [...autoDraft.value.filter((current) => current.name !== name), item]
  selectedNames.value = autoDraft.value.map((current) => current.name)
}
const beforeUnload = (event) => { if (dirty.value) { event.preventDefault(); event.returnValue = '' } }
onBeforeRouteLeave(() => busy.value ? false : confirmDiscard())
onMounted(async () => {
  window.addEventListener('beforeunload', beforeUnload)
  let remembered = ''
  try { remembered = localStorage.getItem('cultivation-script-group') || '' } catch { /* 首次访问时由服务端选择默认组。 */ }
  await loadDocument(typeof route.query.group === 'string' ? route.query.group : remembered)
  if (!revision.value && remembered && !route.query.group) await loadDocument()
  if (revision.value) await transferFromRoute()
})
onBeforeUnmount(() => {
  disposed = true
  documentSequence++
  historySequence++
  catalogSequence++
  cancelCalculation()
  cancelAutoPreview()
  window.removeEventListener('beforeunload', beforeUnload)
})
</script>

<style scoped>
/* 主页面保留浅粉渐变与白色卡片，主要填写操作集中显示。 */
.kawaii-page{min-height:100vh;box-sizing:border-box;padding:24px 18px 48px;background:linear-gradient(180deg,#fffafb 0%,#f7eef2 100%)}
.script-editor{max-width:1060px;margin:0 auto;color:var(--cult-text)}
.script-header{margin-bottom:22px}.script-header>.ant-btn{padding-left:0;color:var(--cult-muted)}
.script-header h1{margin:12px 0 8px;color:var(--cult-text);font-size:27px;font-weight:700}.script-header p{margin:0;color:var(--cult-muted);font-size:13px}
.script-help{display:inline-flex;align-items:center;justify-content:center;width:27px;height:27px;margin-left:10px;padding:0;border:1px solid var(--cult-line);border-radius:50%;background:#fff5fa;color:#c96693;font-size:16px;vertical-align:middle;cursor:pointer}
.script-shell{padding:24px;border:1px solid var(--cult-line);border-radius:18px;background:#fff;box-shadow:0 10px 30px #a7718b14}
.script-toolbar{display:flex;gap:12px;align-items:flex-end;flex-wrap:wrap;margin-bottom:20px}.script-toolbar>label{display:grid;gap:7px;flex:1;max-width:420px;font-size:12px}.script-toolbar .ant-select{width:100%}.script-toolbar>.ant-btn{height:34px}
.script-shell>.ant-alert{margin-bottom:16px}.script-form{display:grid;gap:18px}
.script-generated{display:flex;align-items:center;gap:8px;flex-wrap:wrap;margin-bottom:18px;padding:12px 14px;border:1px solid var(--cult-line);border-radius:12px;background:#fff8fb}.script-generated>span{font-size:12px;color:var(--cult-muted)}.script-generated .ant-tag{margin:0;border-color:#f0dbe3;border-radius:7px;background:#fff;color:#805169}
.script-material-section{padding:18px;border:1px solid #f2e1e8;border-radius:14px;background:#fffdfd}.script-section-head{display:flex;justify-content:space-between;align-items:center;margin-bottom:14px}.script-section-head h2{margin:0;font-size:15px;color:var(--cult-text)}.script-section-head>span{font-size:11px;color:var(--cult-muted)}
.script-material-row{display:grid;grid-template-columns:minmax(165px,2.2fr) repeat(4,minmax(65px,1fr)) 46px;gap:12px;align-items:end;margin-top:12px}.script-material-section:first-child .script-material-row{grid-template-columns:minmax(165px,2.2fr) repeat(3,minmax(65px,1fr)) 46px}.script-material-row.script-material-row-boss{grid-template-columns:minmax(165px,2.2fr) minmax(90px,1fr) 46px;max-width:590px}
.script-material-row label{display:grid;gap:7px;min-width:0;color:var(--cult-muted);font-size:11px}.script-material-row .ant-select,.script-material-row .ant-input-number{width:100%}.script-material-count.quality-0{color:#6e9e83}.script-material-count.quality-1{color:#6c94ba}.script-material-count.quality-2{color:#a17bb9}.script-material-count.quality-3{color:#bc965c}.script-remove{padding:0;font-size:12px;color:#c26b92}.script-expand{padding:0;margin-top:12px;color:#bd6a91}
.script-options{display:flex;gap:24px;align-items:flex-end;flex-wrap:wrap;padding-top:4px}.script-options>label:not(.ant-checkbox-wrapper){display:grid;gap:7px;width:320px;font-size:12px;color:var(--cult-muted)}.script-options>.ant-checkbox-wrapper{padding-bottom:5px}.script-extra{padding-top:6px;font-size:12px}.script-extra summary{cursor:pointer;color:var(--cult-muted)}.script-extra-field{margin-top:12px}.script-extra-field>label:not(.ant-checkbox-wrapper){display:grid;gap:6px;max-width:400px}.script-terms{font-size:12px;color:var(--cult-muted)}.script-generated>.ant-btn-link{color:#bd6a91}
.script-save-bar{display:flex;gap:12px;align-items:center;flex-wrap:wrap;margin-top:24px;padding-top:18px;border-top:1px solid var(--cult-line)}.script-save-bar>div{display:grid;gap:4px;margin-right:auto}.script-save-bar strong{font-size:12px;font-weight:500}.script-save-bar span{font-size:11px;color:var(--cult-muted)}.script-save-bar>.ant-btn{height:38px}
.script-history{margin-top:18px;padding:15px 20px;border:1px solid var(--cult-line);border-radius:14px;background:#fffdfd;font-size:13px}.script-history summary{cursor:pointer;font-weight:600}.script-history-toolbar{display:flex;justify-content:space-between;align-items:center;margin:14px 0;color:var(--cult-muted);font-size:12px}.script-history-row{display:flex;align-items:center;gap:8px;padding:14px 0;border-top:1px solid var(--cult-line)}.script-history-row>div{display:grid;gap:5px;flex:1;min-width:0}.script-history-row strong{font-size:12px}.script-history-row span,.script-history-row small{font-size:11px;color:var(--cult-muted);overflow-wrap:anywhere}
.script-help-text{padding-left:20px;line-height:1.9;color:var(--cult-text);font-size:13px}.script-help-text li+li{margin-top:8px}.script-help-note{font-size:12px;color:var(--cult-muted);line-height:1.8}
.script-auto{display:grid;gap:18px;max-height:65vh;overflow-y:auto;padding:2px}.script-auto>label{display:grid;gap:7px;font-size:12px;color:var(--cult-muted)}.script-muted{margin:0;font-size:12px;color:var(--cult-muted);line-height:1.7}.script-legacy{font-size:12px;color:var(--cult-muted)}.script-legacy summary{cursor:pointer}.script-legacy>div{display:flex;flex-wrap:wrap;align-items:center;gap:8px;margin-top:12px}.script-legacy>div>span{flex:1}.script-legacy small{flex-basis:100%}
.script-help:focus-visible{outline:2px solid var(--cult-primary);outline-offset:3px}
/* 自动计算结果保持简短，直接列出天赋书各品质及首领数量。 */
.script-auto-result{padding:12px 14px;border:1px solid var(--cult-line);border-radius:12px;background:#fff8fb;color:var(--cult-text);font-size:12px}.script-auto-result strong{font-weight:600}.script-auto-result p{margin:8px 0;line-height:1.7;overflow-wrap:anywhere}.script-auto-result small{color:var(--cult-muted);font-size:11px}
/* 手机材料类型占整行，品质数量并排填写，避免页面横向滚动。 */
@media(max-width:650px){.kawaii-page{padding:18px 10px 32px}.script-header{padding:0 6px}.script-header h1{font-size:23px}.script-shell{padding:16px 12px}.script-toolbar{gap:9px}.script-toolbar>label{max-width:none;flex-basis:100%}.script-toolbar>.ant-btn{flex:1}.script-material-section{padding:14px 11px}.script-material-row,.script-material-section:first-child .script-material-row,.script-material-row.script-material-row-boss{grid-template-columns:repeat(4,minmax(0,1fr));gap:9px;max-width:none}.script-material-type{grid-column:1/-1}.script-material-row .script-remove{grid-column:4;grid-row:3;justify-self:end}.script-material-section:first-child .script-material-row{grid-template-columns:repeat(3,minmax(0,1fr))}.script-material-section:first-child .script-remove{grid-column:3}.script-material-row-boss .script-material-count{grid-column:1/3}.script-options{gap:15px}.script-options>label{width:100%}.script-save-bar{gap:9px}.script-save-bar>div{flex-basis:100%;margin-bottom:4px}.script-save-bar>.ant-btn{flex:1}.script-history{padding:14px}.script-history-row{flex-wrap:wrap}.script-history-row>div{flex-basis:100%;margin-bottom:4px}.script-extra,.script-terms{font-size:11px}}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.cultivation-surface.kawaii-page) {
  color-scheme: dark;
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 12% 0%, rgba(10, 132, 255, 0.12), transparent 60%),
    linear-gradient(160deg, #12141b, #0b0c10 72%);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-solid: #1c1c1e;
  --abgi-surface-2: rgba(44, 44, 46, 0.8);
  --abgi-surface-hover: rgba(255, 255, 255, 0.09);
  --abgi-field: rgba(18, 18, 20, 0.78);
  --abgi-field-border: rgba(255, 255, 255, 0.2);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-border-strong: rgba(255, 255, 255, 0.26);
  --abgi-separator: rgba(255, 255, 255, 0.1);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-text-muted: #8e8e93;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #64b5ff;
  --abgi-accent-soft: rgba(10, 132, 255, 0.18);
  --abgi-success: #30d158;
  --abgi-warning: #ff9f0a;
  --abgi-danger: #ff453a;
  --abgi-glass-highlight: inset 0 1px 0 rgba(255, 255, 255, 0.1);
  --abgi-shadow: var(--abgi-glass-highlight), 0 10px 30px rgba(0, 0, 0, 0.32);
  --abgi-shadow-elevated: var(--abgi-glass-highlight), 0 20px 50px rgba(0, 0, 0, 0.48);
}
html[data-theme="dark"] .cultivation-surface.kawaii-page {
  background: var(--abgi-bg-gradient);
  color: var(--abgi-text);
}

html[data-theme="dark"] .cultivation-surface :is(.script-shell,.script-history) {
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}

html[data-theme="dark"] .cultivation-surface :is(.script-help,.script-generated,.script-material-section,.script-auto-result) {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
  color: var(--abgi-text);
}

html[data-theme="dark"] .cultivation-surface .script-generated .ant-tag {
  background: var(--abgi-accent-soft);
  border-color: var(--abgi-border);
  color: var(--abgi-accent-text);
}

html[data-theme="dark"] .cultivation-surface :is(.script-editor,.script-header h1,.script-section-head h2,.script-help-text) {
  color: var(--abgi-text);
}

html[data-theme="dark"] .cultivation-surface :is(.script-header p,.script-generated>span,.script-section-head>span,.script-material-row label,.script-options>label,.script-extra summary,.script-terms,.script-save-bar span,.script-history-toolbar,.script-history-row span,.script-history-row small,.script-help-note,.script-auto>label,.script-muted,.script-legacy,.script-auto-result small) {
  color: var(--abgi-text-secondary);
}

html[data-theme="dark"] .cultivation-surface :is(.script-save-bar,.script-history-row) {
  border-color: var(--abgi-separator);
}

html[data-theme="dark"] .cultivation-surface :is(.script-material-count.quality-0,.script-material-count.quality-1,.script-material-count.quality-2,.script-material-count.quality-3) {
  color: var(--abgi-text-secondary);
}

html[data-theme="dark"] .cultivation-surface :is(.script-remove,.script-expand,.script-generated>.ant-btn-link) {
  color: var(--abgi-accent-text);
}

html[data-theme="dark"] .cultivation-surface .script-header>.ant-btn {
  color: var(--abgi-text-secondary);
}
</style>
