<template>
  <div class="skills-page">
    <div class="page-header">
      <div class="header-left">
        <a-button class="back-btn" @click="goHome">返回首页</a-button>
        <h2>技能管理</h2>
      </div>
      <div class="header-actions">
        <a-input-search
          v-model:value="searchKeyword"
          placeholder="搜索技能..."
          style="width: 220px"
          @search="loadSkills"
        />
        <a-select v-model:value="filterType" style="width: 120px" @change="loadSkills" allowClear placeholder="类型筛选">
          <a-select-option value="">全部</a-select-option>
          <a-select-option value="user">自建</a-select-option>
          <a-select-option value="imported">导入</a-select-option>
        </a-select>
        <a-button type="primary" @click="showCreateModal">
          创建技能
        </a-button>
        <a-button @click="showImportModal">
          导入技能
        </a-button>
        <a-button @click="importPresetSkills" :loading="importingPreset">
          导入预置技能
        </a-button>
        <a-button @click="exportAll">
          导出全部
        </a-button>
      </div>
    </div>

    <!-- 技能卡片列表 -->
    <div class="skills-grid" v-if="skills.length > 0">
      <div
        v-for="skill in skills"
        :key="skill.id"
        class="skill-card"
        :class="{ disabled: !skill.enabled }"
      >
        <div class="skill-card-header">
          <span class="skill-icon">{{ skill.icon || '⚡' }}</span>
          <div class="skill-info">
            <div class="skill-name">{{ skill.name }}</div>
            <div class="skill-tags">
              <a-tag :color="skill.type === 'user' ? 'blue' : skill.type === 'imported' ? 'green' : 'orange'" size="small">
                {{ skill.type === 'user' ? '自建' : skill.type === 'imported' ? '导入' : '内置' }}
              </a-tag>
              <a-tag color="purple" size="small" v-if="skill.triggerType === 'keyword'" :title="skill.keywords">
                关键词: {{ skill.keywords?.length > 15 ? skill.keywords.slice(0, 15) + '...' : skill.keywords }}
              </a-tag>
              <a-tag color="cyan" size="small">
                {{ skill.aiMode === 'tool' ? '工具模式' : '聊天模式' }}
              </a-tag>
            </div>
          </div>
          <a-switch
            :checked="skill.enabled"
            size="small"
            @change="toggleSkill(skill)"
          />
        </div>
        <div class="skill-desc">{{ skill.description || '暂无描述' }}</div>
        <div class="skill-card-actions">
          <a-button type="link" size="small" @click="showRunModal(skill)">运行</a-button>
          <a-button type="link" size="small" @click="editSkill(skill)">编辑</a-button>
          <a-button type="link" size="small" @click="viewLogs(skill)">日志</a-button>
          <a-button type="link" size="small" @click="exportSkill(skill)">导出</a-button>
          <a-popconfirm title="确定删除该技能？" @confirm="deleteSkill(skill.id)">
            <a-button type="link" size="small" danger>删除</a-button>
          </a-popconfirm>
        </div>
      </div>
    </div>
    <a-empty v-else description="暂无技能，点击「创建技能」或「导入预置技能」开始" />

    <!-- 创建/编辑技能弹窗 -->
    <a-modal
      v-model:open="editModalVisible"
      :title="isEdit ? '编辑技能' : '创建技能'"
      width="720px"
      @ok="saveSkill"
      @cancel="editModalVisible = false"
    >
      <a-form :label-col="{ span: 5 }" :wrapper-col="{ span: 18 }">
        <a-form-item label="技能名称" required>
          <a-input v-model:value="editForm.name" placeholder="输入技能名称" />
        </a-form-item>
        <a-form-item label="图标">
          <a-input v-model:value="editForm.icon" placeholder="输入 emoji 图标，如 🎯" style="width: 80px" />
        </a-form-item>
        <a-form-item label="描述">
          <a-textarea v-model:value="editForm.description" placeholder="技能的用途描述" :rows="2" />
        </a-form-item>
        <a-form-item label="触发方式">
          <a-radio-group v-model:value="editForm.triggerType">
            <a-radio value="manual">手动触发</a-radio>
            <a-radio value="keyword">关键词触发</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item label="关键词" v-if="editForm.triggerType === 'keyword'">
          <a-input v-model:value="editForm.keywords" placeholder="多个关键词用逗号分隔" />
        </a-form-item>
        <a-form-item label="AI 模式">
          <a-radio-group v-model:value="editForm.aiMode">
            <a-radio value="tool">工具智能体（可读取文件/日志）</a-radio>
            <a-radio value="chat">普通聊天</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item label="系统提示词">
          <a-textarea v-model:value="editForm.systemPrompt" placeholder="给 AI 的指令，定义它在这个技能中的角色和行为" :rows="4" />
        </a-form-item>
        <a-form-item label="用户提示词模板">
          <a-textarea v-model:value="editForm.userPromptTemplate" placeholder="使用 {{input}} 作为用户输入的占位符" :rows="4" />
          <div class="form-tip">留空则直接使用用户输入作为 prompt。使用 <code v-text="inputPlaceholder"></code> 插入用户输入。</div>
        </a-form-item>
      </a-form>
    </a-modal>

    <!-- 运行技能弹窗 -->
    <a-modal
      v-model:open="runModalVisible"
      :title="'运行技能: ' + (runSkill?.name || '')"
      width="700px"
      :footer="null"
    >
      <div class="run-section">
        <a-textarea
          v-model:value="runInput"
          :placeholder="'输入内容...' + (runSkill?.userPromptTemplate ? '（将插入到模板的 {{input}} 位置）' : '')"
          :rows="3"
        />
        <div class="run-actions">
          <a-button type="primary" :loading="running" @click="runSkillAction">
            运行
          </a-button>
        </div>
      </div>
      <div v-if="runOutput" class="run-output">
        <a-divider>输出结果</a-divider>
        <div class="output-meta">
          <span v-if="runDuration">耗时: {{ runDuration }}ms</span>
        </div>
        <div class="markdown-body" v-html="renderMarkdown(runOutput)"></div>
      </div>
    </a-modal>

    <!-- 运行日志弹窗 -->
    <a-modal
      v-model:open="logsModalVisible"
      :title="'运行日志: ' + (logsSkill?.name || '')"
      width="800px"
      :footer="null"
    >
      <div style="margin-bottom: 12px; text-align: right;">
        <a-popconfirm title="确定清空该技能的所有运行日志？" @confirm="clearRunLogs">
          <a-button danger size="small">清空日志</a-button>
        </a-popconfirm>
      </div>
      <a-table
        :dataSource="runLogs"
        :columns="logColumns"
        size="small"
        :pagination="{ pageSize: 10 }"
        rowKey="id"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'success'">
            <a-tag :color="record.success ? 'green' : 'red'">
              {{ record.success ? '成功' : '失败' }}
            </a-tag>
          </template>
          <template v-if="column.key === 'duration'">
            {{ record.duration }}ms
          </template>
          <template v-if="column.key === 'output'">
            <a-button type="link" size="small" @click="showLogDetail(record)">查看</a-button>
          </template>
        </template>
      </a-table>
    </a-modal>

    <!-- 日志详情弹窗 -->
    <a-modal
      v-model:open="logDetailVisible"
      title="日志详情"
      width="700px"
      :footer="null"
    >
      <div v-if="logDetail">
        <h4>输入</h4>
        <pre class="log-pre">{{ logDetail.input }}</pre>
        <h4>输出</h4>
        <div class="markdown-body" v-html="renderMarkdown(logDetail.output)"></div>
        <div v-if="logDetail.errorMsg" class="log-error">
          <h4>错误</h4>
          <pre>{{ logDetail.errorMsg }}</pre>
        </div>
      </div>
    </a-modal>

    <!-- 导入弹窗 -->
    <a-modal
      v-model:open="importModalVisible"
      title="导入技能"
      width="600px"
      @ok="importSkills"
    >
      <a-textarea
        v-model:value="importJson"
        placeholder='粘贴技能 JSON 配置...'
        :rows="10"
      />
      <div class="form-tip">支持单个技能或批量导入格式（包含 skills 数组的 JSON）</div>
    </a-modal>
  </div>
</template>

<script setup>
import { ref, onMounted, computed } from 'vue'
import { useRouter } from 'vue-router'
import { message } from 'ant-design-vue'
import DOMPurify from 'dompurify'
import { marked } from 'marked'
import { apiMethods } from '@/utils/api'

const router = useRouter()
const inputPlaceholder = '{{input}}'

const skills = ref([])
const searchKeyword = ref('')
const filterType = ref('')

// 编辑相关
const editModalVisible = ref(false)
const isEdit = ref(false)
const editForm = ref({
  id: 0,
  name: '',
  description: '',
  icon: '⚡',
  triggerType: 'manual',
  keywords: '',
  aiMode: 'tool',
  systemPrompt: '',
  userPromptTemplate: ''
})

// 运行相关
const runModalVisible = ref(false)
const runSkill = ref(null)
const runInput = ref('')
const runOutput = ref('')
const runDuration = ref(0)
const running = ref(false)

// 日志相关
const logsModalVisible = ref(false)
const logsSkill = ref(null)
const runLogs = ref([])
const logDetailVisible = ref(false)
const logDetail = ref(null)

// 导入相关
const importModalVisible = ref(false)
const importJson = ref('')
const importingPreset = ref(false)

const logColumns = [
  { title: '时间', dataIndex: 'createdAt', key: 'createdAt', width: 160 },
  { title: '模式', dataIndex: 'mode', key: 'mode', width: 80 },
  { title: '状态', key: 'success', width: 80 },
  { title: '耗时', key: 'duration', width: 100 },
  { title: '输入', dataIndex: 'input', key: 'input', ellipsis: true },
  { title: '输出', key: 'output', width: 80 }
]

function goHome() {
  router.back()
}

function renderMarkdown(content) {
  const raw = typeof content === 'string' ? content : ''
  return DOMPurify.sanitize(marked.parse(raw))
}

async function loadSkills() {
  try {
    const params = {}
    if (searchKeyword.value) params.keyword = searchKeyword.value
    if (filterType.value) params.type = filterType.value
    const res = await apiMethods.getSkillList(params)
    skills.value = res.data || []
  } catch (e) {
    message.error('加载技能列表失败')
  }
}

function showCreateModal() {
  isEdit.value = false
  editForm.value = {
    id: 0,
    name: '',
    description: '',
    icon: '⚡',
    triggerType: 'manual',
    keywords: '',
    aiMode: 'tool',
    systemPrompt: '',
    userPromptTemplate: ''
  }
  editModalVisible.value = true
}

function editSkill(skill) {
  isEdit.value = true
  editForm.value = { ...skill }
  editModalVisible.value = true
}

async function saveSkill() {
  if (!editForm.value.name?.trim()) {
    message.warning('请输入技能名称')
    return
  }
  try {
    if (isEdit.value) {
      await apiMethods.updateSkill(editForm.value)
      message.success('更新成功')
    } else {
      await apiMethods.createSkill(editForm.value)
      message.success('创建成功')
    }
    editModalVisible.value = false
    loadSkills()
  } catch (e) {
    message.error('保存失败')
  }
}

async function deleteSkill(id) {
  try {
    await apiMethods.deleteSkill(id)
    message.success('删除成功')
    loadSkills()
  } catch (e) {
    message.error('删除失败')
  }
}

async function toggleSkill(skill) {
  try {
    await apiMethods.toggleSkill(skill.id)
    skill.enabled = !skill.enabled
  } catch (e) {
    message.error('操作失败')
  }
}

// 运行技能
function showRunModal(skill) {
  runSkill.value = skill
  runInput.value = ''
  runOutput.value = ''
  runDuration.value = 0
  runModalVisible.value = true
}

async function runSkillAction() {
  if (!runInput.value.trim()) {
    message.warning('请输入内容')
    return
  }
  running.value = true
  runOutput.value = ''
  runDuration.value = 0
  try {
    const res = await apiMethods.runSkill({
      skillId: runSkill.value.id,
      input: runInput.value
    })
    if (res.code === 1) {
      runOutput.value = res.data.output
      runDuration.value = res.data.duration
    } else {
      message.error(res.msg || '执行失败')
    }
  } catch (e) {
    message.error('执行失败')
  } finally {
    running.value = false
  }
}

// 日志
async function viewLogs(skill) {
  logsSkill.value = skill
  try {
    const res = await apiMethods.getSkillRunLogs(skill.id)
    runLogs.value = res.data || []
  } catch (e) {
    runLogs.value = []
  }
  logsModalVisible.value = true
}

function showLogDetail(record) {
  logDetail.value = record
  logDetailVisible.value = true
}

async function clearRunLogs() {
  if (!logsSkill.value) return
  try {
    const res = await apiMethods.clearSkillRunLogs(logsSkill.value.id)
    if (res.code === 1) {
      runLogs.value = []
      message.success('日志已清空')
    } else {
      message.error(res.msg || '清空失败')
    }
  } catch (e) {
    message.error('清空失败')
  }
}

// 导入导出
function showImportModal() {
  importJson.value = ''
  importModalVisible.value = true
}

async function importSkills() {
  if (!importJson.value.trim()) {
    message.warning('请粘贴技能 JSON')
    return
  }
  try {
    const data = JSON.parse(importJson.value)
    const res = await apiMethods.importSkills(data)
    if (res.code === 1) {
      message.success(res.msg)
      importModalVisible.value = false
      loadSkills()
    } else {
      message.error(res.msg || '导入失败')
    }
  } catch (e) {
    message.error('JSON 格式错误')
  }
}

async function importPresetSkills() {
  importingPreset.value = true
  try {
    const files = ['/skill_autohoeingonedragon.json', '/skill_abundantore.json', '/skill_collectcd.json']
    let totalImported = 0
    let totalSkipped = 0
    for (const file of files) {
      try {
        const response = await fetch(file)
        const data = await response.json()
        const res = await apiMethods.importSkills(data)
        if (res.code === 1) {
          const match = res.msg.match(/(\d+)\s*个成功.*?(\d+)\s*个跳过/)
          if (match) {
            totalImported += parseInt(match[1])
            totalSkipped += parseInt(match[2])
          }
        }
      } catch (e) {
        console.warn('导入预置技能文件失败:', file, e)
      }
    }
    if (totalImported > 0 || totalSkipped > 0) {
      message.success(`导入完成：${totalImported} 个成功，${totalSkipped} 个跳过（已存在）`)
      loadSkills()
    } else {
      message.error('导入预置技能失败')
    }
  } finally {
    importingPreset.value = false
  }
}

async function exportSkill(skill) {
  try {
    const res = await apiMethods.exportSkill(skill.id)
    downloadJSON(res, `skill_${skill.name}.json`)
  } catch (e) {
    message.error('导出失败')
  }
}

async function exportAll() {
  try {
    const res = await apiMethods.exportAllSkills()
    downloadJSON(res, 'skills_export.json')
  } catch (e) {
    message.error('导出失败')
  }
}

function downloadJSON(data, filename) {
  const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.click()
  URL.revokeObjectURL(url)
}

onMounted(() => {
  loadSkills()
})
</script>

<style scoped>
.skills-page {
  max-width: 1400px;
  margin: 0 auto;
  padding: 24px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 24px;
  flex-wrap: wrap;
  gap: 12px;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 12px;
}

.header-left h2 {
  margin: 0;
  color: #1a1a2e;
}

.header-actions {
  display: flex;
  gap: 10px;
  align-items: center;
  flex-wrap: wrap;
}

.back-btn {
  border-radius: 8px;
}

.skills-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
  gap: 16px;
}

.skill-card {
  background: #fff;
  border: 1px solid #e8e8e8;
  border-radius: 12px;
  padding: 16px;
  transition: all 0.2s;
}

.skill-card:hover {
  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.08);
  border-color: #d9d9d9;
}

.skill-card.disabled {
  opacity: 0.55;
}

.skill-card-header {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}

.skill-icon {
  font-size: 28px;
  line-height: 1;
  flex-shrink: 0;
}

.skill-info {
  flex: 1;
  min-width: 0;
}

.skill-name {
  font-size: 16px;
  font-weight: 600;
  color: #1a1a2e;
  margin-bottom: 6px;
}

.skill-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  overflow: hidden;
  max-height: 48px;
}

.skill-desc {
  margin: 12px 0;
  color: #666;
  font-size: 13px;
  line-height: 1.6;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.skill-card-actions {
  display: flex;
  gap: 0;
  border-top: 1px solid #f0f0f0;
  padding-top: 8px;
  margin-top: 8px;
}

.run-section {
  margin-bottom: 16px;
}

.run-actions {
  margin-top: 12px;
  display: flex;
  justify-content: flex-end;
}

.run-output {
  margin-top: 16px;
}

.output-meta {
  font-size: 12px;
  color: #999;
  margin-bottom: 8px;
}

.markdown-body {
  color: #333;
  line-height: 1.7;
  word-break: break-word;
  background: #fafafa;
  padding: 12px;
  border-radius: 8px;
  max-height: 400px;
  overflow-y: auto;
}

.markdown-body :deep(pre) {
  overflow-x: auto;
  padding: 12px;
  border-radius: 8px;
  background: #f5f5f5;
}

.markdown-body :deep(code) {
  font-family: Consolas, Monaco, monospace;
}

.log-pre {
  background: #f5f5f5;
  padding: 12px;
  border-radius: 8px;
  white-space: pre-wrap;
  word-break: break-word;
  font-size: 13px;
  max-height: 200px;
  overflow-y: auto;
}

.log-error pre {
  color: #cf1322;
}

.form-tip {
  font-size: 12px;
  color: #999;
  margin-top: 4px;
}

.form-tip code {
  background: #f5f5f5;
  padding: 1px 4px;
  border-radius: 3px;
  font-size: 11px;
}
</style>

<style>
/* 液态玻璃技能页：深色渐变与玻璃卡片保持原有卡片排布。 */
html[data-theme="dark"] .skills-page,
html[data-theme="dark"] .ant-modal-content:has(.run-section, .log-pre, [placeholder="使用 {{input}} 作为用户输入的占位符"]) {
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
  --abgi-accent-text: #409cff;
  --abgi-danger: #ff6961;
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .skills-page { background: var(--abgi-bg-gradient); color: var(--abgi-text); }
html[data-theme="dark"] .skills-page .skill-card {
  background: var(--abgi-surface); border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%); box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .skills-page .skill-card:hover { background: var(--abgi-surface-hover); border-color: var(--abgi-field-border); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .skills-page :is(.header-left h2, .skill-name) { color: var(--abgi-text); }
html[data-theme="dark"] .skills-page .skill-desc { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .skills-page .skill-card-actions { border-color: var(--abgi-separator); }
/* 技能弹窗通过现有内容特征定位，实体浮层与代码区域分层显示。 */
html[data-theme="dark"] .ant-modal-content:has(.run-section, .log-pre, [placeholder="使用 {{input}} 作为用户输入的占位符"]) { background: var(--abgi-surface-solid); border-color: var(--abgi-border); color: var(--abgi-text); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .ant-modal-body:has(.run-section, .log-pre) .markdown-body,
html[data-theme="dark"] .ant-modal-body .log-pre { background: var(--abgi-surface-2); color: var(--abgi-text); }
html[data-theme="dark"] .ant-modal-body:has(.run-section, .log-pre) .markdown-body :is(pre, code),
html[data-theme="dark"] .ant-modal-body:has([placeholder="使用 {{input}} 作为用户输入的占位符"]) .form-tip code { background: var(--abgi-field); color: var(--abgi-text); }
html[data-theme="dark"] .ant-modal-body:has(.run-section) .output-meta,
html[data-theme="dark"] .ant-modal-body:has([placeholder="使用 {{input}} 作为用户输入的占位符"]) .form-tip { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .ant-modal-body:has(.log-pre) .log-error pre { color: var(--abgi-danger); }
html[data-theme="dark"] .ant-modal-body:has(.run-section, .log-pre) .markdown-body a { color: var(--abgi-accent-text); }
</style>
