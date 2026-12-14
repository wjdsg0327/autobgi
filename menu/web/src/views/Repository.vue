<template>
  <div class="repository-page">
    <header class="repository-header">
      <div class="header-leading">
        <a-button class="icon-button" type="text" aria-label="返回首页" title="返回首页" @click="router.push('/')">
          <ArrowLeftOutlined />
        </a-button>
        <div class="header-copy">
          <div class="eyebrow"><span class="eyebrow-dot"></span>ABGI COMMUNITY</div>
          <h1>ABGI 仓库</h1>
          <p>脚本、路线与战斗策略的轻量文件中心</p>
          <div class="header-meta">
            <span class="header-status"><span class="status-dot"></span>同源安全中转</span>
            <span class="header-stat">{{ totalFiles }} 个文件</span>
            <span v-if="lastLoadedAt" class="header-stat">更新于 {{ formatDate(lastLoadedAt) }}</span>
          </div>
        </div>
      </div>
      <div class="header-actions">
        <a-button class="action-button" @click="openUpload">
          <UploadOutlined />
          授权上传
        </a-button>
        <a-button class="action-button" :loading="loading" @click="loadRepository">
          <ReloadOutlined />
          刷新
        </a-button>
        <a-button class="action-button admin-button" type="primary" @click="openAdmin">
          <LockOutlined />
          管理中心
        </a-button>
      </div>
    </header>

    <main class="repository-content">
      <aside class="repository-panel category-panel">
        <div class="panel-heading">
          <div>
            <div class="panel-caption">COLLECTIONS</div>
            <h2>文件分类</h2>
          </div>
          <span class="panel-count">{{ categories.length }}</span>
        </div>
        <button
          class="category-item"
          :class="{ active: selectedCategory === 'all' }"
          :aria-pressed="selectedCategory === 'all'"
          type="button"
          @click="selectCategory('all')"
        >
          <span class="category-mark all-mark">A</span>
          <span class="category-copy">
            <strong>全部文件</strong>
            <small>浏览仓库中的所有内容</small>
          </span>
          <span class="category-count">{{ totalFiles }}</span>
        </button>
        <button
          v-for="category in categories"
          :key="category.key"
          class="category-item"
          :class="{ active: selectedCategory === category.key }"
          :aria-pressed="selectedCategory === category.key"
          type="button"
          @click="selectCategory(category.key)"
        >
          <span class="category-mark" :data-category="category.key">{{ category.key.slice(0, 1).toUpperCase() }}</span>
          <span class="category-copy">
            <strong>{{ category.name }}</strong>
            <small>{{ category.description }}</small>
          </span>
          <span class="category-count">{{ countFiles(category.key) }}</span>
        </button>
        <div class="category-note">
          <span class="note-icon"><UploadOutlined /></span>
          <span><strong>授权上传</strong><small>限时码一次性使用，永久码可重复使用</small></span>
        </div>
      </aside>

      <section class="repository-panel tree-panel">
        <div class="panel-toolbar">
          <div>
            <div class="panel-caption">REPOSITORY TREE</div>
            <h2>{{ activeCategoryName }}</h2>
            <p class="panel-subtitle">{{ visibleFileCount }} 个文件 · 选择文件查看详情</p>
          </div>
          <a-input-search v-model:value="searchText" placeholder="搜索文件或路径" allow-clear class="tree-search" />
        </div>
        <a-spin :spinning="loading">
          <a-empty v-if="!filteredTreeData.length" description="暂无文件" class="tree-empty" />
          <a-tree
            v-else
            :tree-data="filteredTreeData"
            :selected-keys="selectedKeys"
            :expanded-keys="expandedKeys"
            :auto-expand-parent="true"
            block-node
            show-line
            @select="handleTreeSelect"
            @expand="handleTreeExpand"
          >
            <template #title="{ title, type }">
              <span class="tree-title">
                <span class="tree-dot" :class="type === 'directory' ? 'folder' : 'file'"></span>
                {{ title }}
              </span>
            </template>
          </a-tree>
        </a-spin>
      </section>

      <section class="repository-panel detail-panel">
        <div v-if="selectedNode" class="file-detail">
          <div class="file-icon" :class="{ directory: selectedNode.type === 'directory' }">
            <FolderOpenOutlined v-if="selectedNode.type === 'directory'" />
            <FileOutlined v-else />
          </div>
          <div class="file-type">{{ selectedNode.type === 'directory' ? '目录' : '文件' }}</div>
          <h2>{{ selectedNode.title }}</h2>
          <p class="file-path">{{ selectedNode.path }}</p>
          <div v-if="selectedNode.type === 'directory'" class="file-meta">
            <span>文件夹</span>
            <span v-if="isSubscribableDirectory(selectedNode)">可整体订阅</span>
          </div>
          <div v-if="selectedNode.type !== 'directory'" class="file-meta">
            <span>{{ formatSize(selectedNode.size) }}</span>
            <span>{{ formatDate(selectedNode.modified) }}</span>
          </div>
          <div v-if="selectedNode.type !== 'directory' || isSubscribableDirectory(selectedNode)" class="detail-actions">
            <a-button v-if="selectedNode.type !== 'directory'" type="primary" block :loading="downloading" aria-label="下载当前文件" @click="downloadSelected">
              <DownloadOutlined />
              下载文件
            </a-button>
            <!-- 下载进度：网络较慢时给用户持续反馈。 -->
            <a-progress v-if="downloading" :percent="downloadProgress" size="small" status="active" />
            <a-button block :loading="subscribing" @click="subscribeSelected">
              <BellOutlined />
              {{ selectedNode.type === 'directory' ? '订阅并更新文件夹' : '订阅并更新' }}
            </a-button>
            <a-button block aria-label="复制当前仓库路径" @click="copySelectedPath">
              <CopyOutlined />
              复制仓库路径
            </a-button>
          </div>
          <p v-if="selectedNode.type !== 'directory' || isSubscribableDirectory(selectedNode)" class="detail-hint">
            <CloudDownloadOutlined /> {{ selectedNode.type === 'directory' ? '文件夹内容会安装并更新到本机 BetterGI User 目录' : '订阅后会安装并更新到本机 BetterGI User 目录' }}
          </p>
          <!-- JS 脚本目录遵循 BGI 的 manifest.json 规则，明确告诉用户哪些本地文件会被保留。 -->
          <p v-if="selectedNode.type === 'directory' && isJsScriptDirectory(selectedNode)" class="detail-hint detail-preserve-hint">
            <SafetyCertificateOutlined /> 更新时保留 manifest.json 声明的文件和目录，其他旧文件会按远端仓库同步清理
          </p>
        </div>
        <div v-else class="detail-empty">
          <div class="empty-mark"><FileOutlined /></div>
          <strong>选择一个文件</strong>
          <span>查看大小、更新时间并执行下载或订阅</span>
        </div>
      </section>
    </main>

    <a-modal v-model:open="uploadOpen" class="repository-modal" title="使用授权码上传" :confirm-loading="uploading" ok-text="上传" cancel-text="取消" @ok="submitUpload" @cancel="resetUploadSelection">
      <a-alert type="info" show-icon message="永久授权码没有过期时间，可以重复上传；限时授权码按有效期使用且成功上传一次后失效。同名文件会更新仓库中的旧版本。" />
      <a-form :model="uploadForm" layout="vertical" class="modal-form">
        <a-form-item label="文件分类">
          <a-select v-model:value="uploadForm.category" :options="categoryOptions" />
        </a-form-item>
        <a-form-item label="上传内容">
          <div class="upload-mode-switch" role="group" aria-label="上传内容类型">
            <button type="button" :class="{ active: uploadMode === 'file' }" :aria-pressed="uploadMode === 'file'" @click="uploadMode = 'file'">选择文件</button>
            <button type="button" :class="{ active: uploadMode === 'folder' }" :aria-pressed="uploadMode === 'folder'" @click="uploadMode = 'folder'">选择文件夹</button>
          </div>
          <!-- 上传选择区：支持文件多选、文件夹选择和拖拽上传。 -->
          <div
            class="upload-dropzone"
            :class="{ dragging: uploadDragging }"
            @dragover.prevent="uploadDragging = true"
            @dragleave.prevent="uploadDragging = false"
            @drop.prevent="handleFileDrop"
          >
            <input v-if="uploadMode === 'file'" :key="uploadInputKey" class="file-input" type="file" accept="*/*" multiple aria-label="选择要上传的文件" @change="handleFileChange">
            <input v-else :key="`folder-${uploadInputKey}`" class="file-input" type="file" accept="*/*" webkitdirectory directory multiple aria-label="选择要上传的文件夹" @change="handleFileChange">
            <small class="upload-drop-hint">也可以把文件拖到这里，支持一次选择多个文件</small>
          </div>
          <!-- 文件清单：允许上传前移除误选文件。 -->
          <div v-if="uploadForm.files.length" class="upload-selection">
            <div class="upload-selection-head">
              <span>已选择 {{ uploadForm.files.length }} 个文件，共 {{ formatSize(uploadTotalBytes) }}<span v-if="uploadForm.files.length > 1">，将保留文件夹内目录结构</span></span>
              <button type="button" aria-label="清空上传文件" @click="clearUploadFiles">清空</button>
            </div>
            <ul class="upload-file-list">
              <li v-for="(file, index) in uploadForm.files.slice(0, 5)" :key="`${file.name}-${file.lastModified}-${index}`">
                <span>{{ file.webkitRelativePath || file.name }}</span>
                <button type="button" :aria-label="`移除文件 ${file.webkitRelativePath || file.name}`" @click="removeUploadFile(index)">移除</button>
              </li>
            </ul>
            <small v-if="uploadForm.files.length > 5">还有 {{ uploadForm.files.length - 5 }} 个文件未展开</small>
          </div>
          <a-progress v-if="uploading" :percent="uploadProgress" size="small" status="active" />
        </a-form-item>
        <!-- 上传接口只校验授权码本身，限时码和永久码都可以直接粘贴使用。 -->
        <a-form-item label="上传授权码（限时/永久均可）">
          <a-input-password v-model:value="uploadForm.code" placeholder="粘贴管理员生成的限时或永久授权码" />
<!--        <small class="upload-code-hint">永久授权码可重复使用；限时授权码成功上传一次后立即失效。</small>-->
        </a-form-item>
      </a-form>
    </a-modal>

    <a-drawer v-model:open="adminOpen" class="admin-drawer" title="仓库管理中心" width="min(430px, calc(100vw - 24px))" destroy-on-close>
      <template v-if="!adminToken">
        <div class="admin-intro">
          <div class="admin-intro-icon"><LockOutlined /></div>
          <div>
            <h3>管理员登录</h3>
          </div>
        </div>
        <form class="admin-login-form" autocomplete="on" novalidate @submit.prevent="loginAdmin">
          <label class="admin-field" for="repository-admin-username">
            <span>管理员账号</span>
            <input
              id="repository-admin-username"
              v-model="adminForm.username"
              name="username"
              type="text"
              autocomplete="username"
              required
              placeholder="输入管理员账号"
            >
          </label>
          <label class="admin-field" for="repository-admin-password">
            <span>管理员密码</span>
            <input
              id="repository-admin-password"
              v-model="adminForm.password"
              name="password"
              type="password"
              autocomplete="current-password"
              required
              placeholder="输入管理员密码"
            >
          </label>
          <a-button class="login-button" type="primary" html-type="submit" :loading="adminLoading" block>
            <KeyOutlined />
            登录管理面板
          </a-button>
        </form>
      </template>
      <template v-else>
        <div class="admin-toolbar">
          <div>
            <span class="admin-section-title">授权码管理</span>
            <small>永久码可重复使用，限时码成功上传一次后失效</small>
          </div>
          <div class="code-create-actions">
            <!-- 允许管理员选择授权码有效期，永久选项由服务端保存为无过期时间。 -->
            <a-select
              v-model:value="codeValidity"
              size="small"
              class="code-validity-select"
              aria-label="授权码有效期"
              :options="codeValidityOptions"
            />
            <a-button type="primary" size="small" @click="createCode"><KeyOutlined />生成授权码</a-button>
          </div>
        </div>
        <a-alert v-if="newCode" type="success" show-icon class="new-code-alert">
          <template #message>
            新授权码（{{ newCodePermanent ? '永久有效，可重复使用' : '限时有效，成功上传一次后失效' }}）
          </template>
          <template #description>
            <code>{{ newCode }}</code>
            <a-button type="text" size="small" title="复制授权码" aria-label="复制授权码" @click="copyCode"><CopyOutlined /></a-button>
            <!-- 管理员自己上传时可以直接把刚生成的永久码填入上传表单，避免手动复制粘贴。 -->
            <a-button type="link" size="small" @click="useNewCodeForUpload">使用此码上传</a-button>
          </template>
        </a-alert>
        <a-list :data-source="codes" size="small" class="code-list">
          <template #header>授权码（{{ codes.length }}，永久码可复制和删除）</template>
          <template #renderItem="{ item }">
            <a-list-item>
              <div class="code-item">
                <div class="code-item-main">
                  <code v-if="item.code" class="code-item-value">{{ item.code }}</code>
                  <span v-else class="code-item-unavailable">{{ item.permanent ? '旧永久码未保存明文，请重新生成' : '限时码只在生成时显示' }}</span>
                  <small>{{ item.permanent || !item.expiresAt ? '永久有效，可重复使用' : `有效至 ${formatDate(item.expiresAt)}，成功上传一次后失效` }} · 编号 {{ item.id }}</small>
                </div>
                <div class="code-item-actions">
                  <a-button v-if="item.code" type="text" size="small" title="复制授权码" aria-label="复制授权码" @click="copyExistingCode(item.code)">
                    <CopyOutlined />
                  </a-button>
                  <a-popconfirm
                    title="确定删除这个授权码吗？删除后立即失效。"
                    ok-text="删除"
                    cancel-text="取消"
                    ok-type="danger"
                    :disabled="deletingCodeId === item.id"
                    @confirm="deleteAuthorizationCode(item)"
                  >
                    <a-button type="text" danger size="small" :loading="deletingCodeId === item.id" title="删除授权码" :aria-label="`删除授权码 ${item.id}`">
                      <DeleteOutlined />
                    </a-button>
                  </a-popconfirm>
                </div>
              </div>
            </a-list-item>
          </template>
        </a-list>
        <a-divider />
        <div class="admin-toolbar admin-files-heading">
          <div>
            <span class="admin-section-title">仓库文件</span>
            <small>按目录查看文件，可直接删除文件或二级目录</small>
          </div>
          <div class="admin-file-toolbar">
            <a-tag color="blue">{{ adminFiles.length }} 个文件</a-tag>
            <a-button
              type="text"
              size="small"
              title="刷新文件列表"
              aria-label="刷新文件列表"
              :loading="loading"
              @click="refreshAdminFiles"
            >
              <ReloadOutlined />
            </a-button>
          </div>
        </div>
        <!-- 管理员文件区使用树形展示，目录删除会连同目录下所有内容一起删除。 -->
        <a-tree
          v-if="adminTreeData.length"
          :tree-data="adminTreeData"
          :expanded-keys="adminExpandedKeys"
          block-node
          show-line
          class="admin-tree"
          @expand="handleAdminTreeExpand"
        >
          <template #title="{ title, type, path, size, deletable }">
            <div class="admin-tree-node">
              <div class="admin-tree-copy" :title="path">
                <span class="admin-tree-icon">
                  <FolderOpenOutlined v-if="type === 'directory'" />
                  <FileOutlined v-else />
                </span>
                <strong>{{ title }}</strong>
                <small v-if="type === 'file'">{{ formatSize(size) }}</small>
              </div>
              <a-popconfirm
                v-if="deletable"
                :title="type === 'directory' ? `确定删除目录“${path}”及其全部内容吗？` : `确定删除文件“${path}”吗？`"
                ok-text="删除"
                cancel-text="取消"
                ok-type="danger"
                :disabled="deletingPath === path"
                @confirm="deleteAdminNode({ type, path })"
              >
                <a-button
                  type="text"
                  danger
                  size="small"
                  :loading="deletingPath === path"
                  :title="type === 'directory' ? `删除目录 ${path}` : `删除文件 ${path}`"
                  :aria-label="type === 'directory' ? `删除目录 ${path}` : `删除文件 ${path}`"
                  @click.stop
                >
                  <DeleteOutlined />
                </a-button>
              </a-popconfirm>
            </div>
          </template>
        </a-tree>
        <a-empty v-else description="暂无仓库文件" class="admin-file-empty" />
        <a-button class="logout-button" type="text" @click="logoutAdmin"><LogoutOutlined />退出管理员</a-button>
      </template>
    </a-drawer>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { useRouter } from 'vue-router'
import {
  ArrowLeftOutlined,
  BellOutlined,
  CloudDownloadOutlined,
  CopyOutlined,
  DeleteOutlined,
  DownloadOutlined,
  FileOutlined,
  FolderOpenOutlined,
  KeyOutlined,
  LockOutlined,
  LogoutOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
  UploadOutlined
} from '@ant-design/icons-vue'
import { apiMethods } from '../utils/api'

const router = useRouter()
// 页面交互状态：分别维护加载、下载、订阅和上传，避免按钮互相阻塞。
const loading = ref(false)
const downloading = ref(false)
const downloadProgress = ref(0)
const subscribing = ref(false)
const uploading = ref(false)
const uploadProgress = ref(0)
const uploadDragging = ref(false)
const adminLoading = ref(false)
const uploadOpen = ref(false)
const adminOpen = ref(false)
const searchText = ref('')
const selectedCategory = ref('all')
const selectedKeys = ref([])
const expandedKeys = ref([])
const selectedNode = ref(null)
const categories = ref([])
const rawTree = ref([])
const codes = ref([])
const newCode = ref('')
// 当前生成授权码的有效期选择，默认保持旧行为的 24 小时。
const codeValidity = ref('24h')
const codeValidityOptions = [
  { value: '24h', label: '24 小时' },
  { value: 'permanent', label: '永久有效' }
]
const newCodePermanent = ref(false)
// 单独维护授权码删除状态，避免删除授权码时阻塞文件树操作。
const deletingCodeId = ref('')
const deletingPath = ref('')
// 管理员树默认收起目录，用户点击后再展开需要操作的层级。
const adminExpandedKeys = ref([])
const adminToken = ref(localStorage.getItem('abgiRepositoryAdminToken') || '')
const adminForm = reactive({ username: '', password: '' })
const uploadMode = ref('file')
const uploadInputKey = ref(0)
const uploadForm = reactive({ category: 'js', code: '', files: [] })
const lastLoadedAt = ref(null)
const categoryOptions = computed(() => categories.value.map((item) => ({ value: item.key, label: item.name })))
const activeCategoryName = computed(() => selectedCategory.value === 'all' ? '全部文件' : categories.value.find((item) => item.key === selectedCategory.value)?.name || '文件')
// 计算当前选择的总大小，上传前可以直观看到流量和文件数量。
const uploadTotalBytes = computed(() => uploadForm.files.reduce((total, file) => total + Number(file.size || 0), 0))

const countFiles = (category) => {
  const root = rawTree.value.find((item) => item.path === category)
  const walk = (node) => (node.type === 'file' ? 1 : (node.children || []).reduce((total, child) => total + walk(child), 0))
  return root ? walk(root) : 0
}

const matches = (node) => {
  const query = searchText.value.trim().toLowerCase()
  if (!query) return true
  return String(node.title || node.name || '').toLowerCase().includes(query) || String(node.path || '').toLowerCase().includes(query) || (node.children || []).some(matches)
}

const mapNode = (node) => ({
  key: node.path,
  title: node.name,
  path: node.path,
  type: node.type,
  size: node.size,
  modified: node.modified,
  children: (node.children || []).filter(matches).map(mapNode),
  isLeaf: node.type !== 'directory'
})

// 搜索时自动展开所有匹配目录，避免用户逐层点击查找文件。
const collectDirectoryKeys = (nodes, keys = []) => {
  nodes.forEach((node) => {
    if (node.type === 'directory') {
      keys.push(node.key)
      collectDirectoryKeys(node.children || [], keys)
    }
  })
  return keys
}

watch([searchText, selectedCategory, rawTree], ([value]) => {
  if (String(value || '').trim()) expandedKeys.value = collectDirectoryKeys(filteredTreeData.value)
})

const filteredTreeData = computed(() => {
  const nodes = selectedCategory.value === 'all' ? rawTree.value : rawTree.value.filter((item) => item.path === selectedCategory.value)
  return nodes.filter(matches).map(mapNode)
})

const totalFiles = computed(() => categories.value.reduce((total, category) => total + countFiles(category.key), 0))
const visibleFileCount = computed(() => {
  const walk = (node) => node.type === 'file' ? 1 : (node.children || []).reduce((sum, child) => sum + walk(child), 0)
  return filteredTreeData.value.reduce((sum, node) => sum + walk(node), 0)
})

// 公共仓库树和管理员树共用同一份数据，扁平文件列表只用于显示文件数量。
const adminFiles = computed(() => {
  const files = []
  const walk = (node) => {
    if (node?.type === 'file') {
      const [category, ...relativeParts] = String(node.path || '').split('/')
      files.push({
        ...node,
        category,
        relativePath: relativeParts.join('/')
      })
      return
    }
    ;(node?.children || []).forEach(walk)
  }
  rawTree.value.forEach(walk)
  return files
})

// 将仓库节点转换成管理员树节点，并标记可删除的文件和二级目录。
const mapAdminNode = (node) => {
  const [category, ...relativeParts] = String(node?.path || '').split('/')
  const relativePath = relativeParts.join('/')
  return {
    key: `admin:${node.path}`,
    title: node.name,
    path: node.path,
    type: node.type,
    size: node.size,
    modified: node.modified,
    category,
    relativePath,
    // 分类根目录不能直接删除，文件和分类下的目录允许删除。
    deletable: node.type === 'file' || (node.type === 'directory' && Boolean(relativePath)),
    children: (node.children || []).map(mapAdminNode)
  }
}

// 管理员区按分类、目录、文件的层级展示仓库内容。
const adminTreeData = computed(() => rawTree.value.map(mapAdminNode))

const loadRepository = async () => {
  // 刷新前记录当前路径，刷新后尽量恢复用户正在查看的文件。
  const previousPath = selectedNode.value?.path || ''
  loading.value = true
  try {
    const result = await apiMethods.getRepositoryTree()
    categories.value = result?.categories || []
    rawTree.value = result?.tree || []
    lastLoadedAt.value = new Date()
    if (!categories.value.some((item) => item.key === selectedCategory.value) && selectedCategory.value !== 'all') selectedCategory.value = 'all'
    const refreshedNode = findNodeByPath(rawTree.value, previousPath)
    if (refreshedNode) {
      selectedNode.value = mapNode(refreshedNode)
      selectedKeys.value = [previousPath]
    } else if (previousPath) {
      selectedNode.value = null
      selectedKeys.value = []
    }
  } catch (error) {
    message.error(repositoryErrorMessage(error, '读取仓库失败'))
  } finally {
    loading.value = false
  }
}

// 在最新仓库树中查找指定路径，用于刷新后恢复选择状态。
const findNodeByPath = (nodes, path) => {
  if (!path) return null
  for (const node of nodes || []) {
    if (node.path === path) return node
    const found = findNodeByPath(node.children, path)
    if (found) return found
  }
  return null
}

const handleTreeSelect = (keys, event) => {
  selectedKeys.value = keys
  selectedNode.value = event?.node || null
}

// 记录用户手动展开的目录，搜索时会由 watch 自动补齐匹配目录。
const handleTreeExpand = (keys) => { expandedKeys.value = keys }

// 记录管理员树的展开状态，避免刷新或删除后目录折叠造成迷失。
const handleAdminTreeExpand = (keys) => { adminExpandedKeys.value = keys }

const isSubscribableDirectory = (node) => {
  if (!node || node.type !== 'directory') return false
  const [category, ...relativeParts] = String(node.path || '').split('/')
  return relativeParts.length > 0 && [ 'js', 'pathing' ].includes(category)
}

// JS 脚本目录使用 manifest.json 的 saved_files 规则保留本机用户文件。
const isJsScriptDirectory = (node) => {
  if (!node || node.type !== 'directory') return false
  const [category, ...relativeParts] = String(node.path || '').split('/')
  return category === 'js' && relativeParts.length > 0
}

const downloadSelected = async () => {
  const target = selectedNode.value
  if (!target || target.type === 'directory') return
  if (downloading.value) return
  downloading.value = true
  downloadProgress.value = 0
  try {
    const response = await apiMethods.downloadRepositoryFile(target.path, (event) => {
      if (event?.total) downloadProgress.value = Math.min(100, Math.round((event.loaded / event.total) * 100))
    })
    const blob = response instanceof Blob ? response : response?.data
    if (!(blob instanceof Blob)) throw new Error('下载响应无效')
    const objectURL = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = objectURL
    link.download = target.title || 'repository-file'
    link.rel = 'noopener'
    document.body.appendChild(link)
    link.click()
    link.remove()
    downloadProgress.value = 100
    window.setTimeout(() => URL.revokeObjectURL(objectURL), 1000)
    message.success('文件下载已开始')
  } catch (error) {
    message.error(repositoryErrorMessage(error, '下载失败'))
  } finally {
    downloading.value = false
    window.setTimeout(() => { downloadProgress.value = 0 }, 600)
  }
}

// 将当前仓库路径复制到剪贴板，方便用户分享或定位同一文件。
const copySelectedPath = async () => {
  if (!selectedNode.value?.path) return
  try {
    await navigator.clipboard.writeText(selectedNode.value.path)
    message.success('仓库路径已复制')
  } catch {
    message.warning('复制失败，请手动选择路径')
  }
}

const selectCategory = (category) => {
  selectedCategory.value = category
  selectedKeys.value = []
  selectedNode.value = null
}

// 优先显示中转层返回的业务错误，必要时把错误码附在提示中帮助定位问题。
const repositoryErrorMessage = (error, fallback) => {
  const detail = String(error?.error || error?.message || '').trim()
  const code = String(error?.error_code || error?.errorCode || error?.code || '').trim()
  if (detail && code && !detail.includes(code)) return `${detail}（错误码：${code}）`
  return detail || (code ? `请求失败（错误码：${code}）` : fallback)
}

const subscribeSelected = async () => {
  if (!selectedNode.value || (selectedNode.value.type === 'directory' && !isSubscribableDirectory(selectedNode.value))) return
  if (subscribing.value) return
  subscribing.value = true
  try {
    const [category, ...pathParts] = selectedNode.value.path.split('/')
    const result = await apiMethods.subscribeRepositoryFile({
      category,
      path: pathParts.join('/'),
      directory: selectedNode.value.type === 'directory',
      subscriber: localStorage.getItem('abgiRepositorySubscriber') || ''
    })
    const localTarget = result?.localRelativePath || result?.localPath
    if (result?.directory) {
      const installedCount = Number(result?.count || result?.downloaded || 0)
      const preservedCount = Number(result?.preservedCount || 0)
      const version = result?.version || result?.scriptVersion
      const versionText = version ? `，版本 ${version}` : ''
      const preservedText = preservedCount > 0 ? `，保留 ${preservedCount} 项本地文件` : ''
      message.success(localTarget
        ? `已订阅并安装 ${installedCount} 个文件${preservedText}${versionText} 到 ${localTarget}`
        : `订阅成功，已安装 ${installedCount} 个文件${preservedText}${versionText}`)
    } else {
      message.success(localTarget ? `已订阅并安装到 ${localTarget}` : '订阅成功，文件已安装到本机')
    }
    // 订阅可能更新仓库内容，完成后刷新树并由 loadRepository 恢复当前选中节点。
    await loadRepository()
  } catch (error) {
    message.error(repositoryErrorMessage(error, '订阅失败'))
  } finally {
    subscribing.value = false
  }
}

const openAdmin = () => {
  adminOpen.value = true
  if (adminToken.value) loadAdminData()
}

const openUpload = () => {
  if (selectedCategory.value !== 'all') uploadForm.category = selectedCategory.value
  uploadOpen.value = true
}

const loginAdmin = async (eventOrValues = adminForm) => {
  // Read the native controls on submit as well as the reactive state. This
  // keeps browser/password-manager autofill from appearing populated while
  // leaving the Vue model empty, which used to trigger a false required error.
  const form = eventOrValues?.currentTarget || eventOrValues?.target
  const usernameControl = form?.elements?.namedItem?.('username')
  const passwordControl = form?.elements?.namedItem?.('password')
  const username = String(usernameControl?.value ?? eventOrValues?.username ?? adminForm.username ?? '').trim()
  const password = String(passwordControl?.value ?? eventOrValues?.password ?? adminForm.password ?? '')
  adminForm.username = username
  adminForm.password = password
  if (!username || !password.trim()) {
    message.warning('请填写管理员账号和密码')
    return
  }
  adminLoading.value = true
  try {
    const result = await apiMethods.repositoryAdminLogin(username, password)
    if (!result?.token) throw { error: '登录响应无效，请稍后重试' }
    adminToken.value = result.token
    localStorage.setItem('abgiRepositoryAdminToken', result.token)
    const loaded = await loadAdminData()
    if (!loaded) return
    adminForm.password = ''
    message.success('管理员登录成功')
  } catch (error) {
    message.error(repositoryErrorMessage(error, '管理员登录失败'))
  } finally {
    adminLoading.value = false
  }
}

const loadAdminData = async () => {
  try {
    const [codeResult, treeResult] = await Promise.all([
      apiMethods.repositoryListCodes(adminToken.value),
      apiMethods.getRepositoryTree()
    ])
    codes.value = codeResult?.codes || []
    categories.value = treeResult?.categories || categories.value
    rawTree.value = treeResult?.tree || []
    // 管理员树默认收起，避免文件较多时打开管理中心就展开全部目录。
    adminExpandedKeys.value = []
    return true
  } catch (error) {
    adminToken.value = ''
    localStorage.removeItem('abgiRepositoryAdminToken')
    message.error(repositoryErrorMessage(error, '管理员授权已失效'))
    return false
  }
}

const refreshAdminFiles = async () => {
  // 管理员刷新同时更新树的展开状态，确保刚删除的目录不会残留在界面中。
  await loadAdminData()
}

// 判断选中文件是否位于被删除节点之下，避免删除目录后详情面板仍显示失效文件。
const isPathInDeletedNode = (selectedPath, deletedPath) => selectedPath === deletedPath || selectedPath.startsWith(`${deletedPath}/`)

// 删除管理员树中的文件或二级目录，目录删除由仓库服务递归处理其全部内容。
const deleteAdminNode = async (item) => {
  if (!item || !item.path || deletingPath.value) return
  const [category, ...relativeParts] = String(item.path).split('/')
  const relativePath = relativeParts.join('/')
  // 分类根目录没有相对路径，禁止误删整个分类。
  if (!category || !relativePath) return
  deletingPath.value = item.path
  try {
    await apiMethods.repositoryAdminDeletePath(category, relativePath, adminToken.value)
    if (isPathInDeletedNode(selectedNode.value?.path || '', item.path)) {
      selectedKeys.value = []
      selectedNode.value = null
    }
    message.success(item.type === 'directory' ? '目录及其内容已删除' : '文件已删除')
    await loadAdminData()
  } catch (error) {
    message.error(repositoryErrorMessage(error, item.type === 'directory' ? '删除目录失败' : '删除文件失败'))
  } finally {
    deletingPath.value = ''
  }
}

// 复制管理员列表中仍可恢复的永久授权码，旧版本只保存 hash 的码会提示重新生成。
const copyExistingCode = async (code) => {
  const value = String(code || '').trim()
  if (!value) return
  try {
    await navigator.clipboard.writeText(value)
    message.success('授权码已复制')
  } catch {
    message.warning('复制失败，请手动选择授权码')
  }
}

// 删除管理员列表中的授权码，删除后该码不能再上传。
const deleteAuthorizationCode = async (item) => {
  const id = String(item?.id || '').trim()
  if (!id || deletingCodeId.value) return
  deletingCodeId.value = id
  try {
    await apiMethods.repositoryAdminDeleteCode(id, adminToken.value)
    if (newCode.value && newCode.value === item.code) {
      newCode.value = ''
      newCodePermanent.value = false
    }
    message.success('授权码已删除')
    await loadAdminData()
  } catch (error) {
    message.error(repositoryErrorMessage(error, '删除授权码失败'))
  } finally {
    deletingCodeId.value = ''
  }
}

const logoutAdmin = () => {
  adminToken.value = ''
  adminForm.password = ''
  codes.value = []
  newCode.value = ''
  newCodePermanent.value = false
  localStorage.removeItem('abgiRepositoryAdminToken')
  message.success('已退出管理员')
}

const createCode = async () => {
  try {
    const permanent = codeValidity.value === 'permanent'
    // 永久授权仍传 ttlMinutes=0 兼容旧字段，同时用 permanent 明确表达无期限语义。
    const result = await apiMethods.repositoryCreateCode(permanent ? 0 : 24 * 60, adminToken.value, permanent)
    newCode.value = result.code
    newCodePermanent.value = Boolean(result.permanent) || permanent
    await loadAdminData()
  } catch (error) {
    message.error(repositoryErrorMessage(error, '生成授权码失败'))
  }
}

const copyCode = async () => {
  try {
    await navigator.clipboard.writeText(newCode.value)
    message.success('授权码已复制')
  } catch {
    message.warning('复制失败，请手动选择授权码')
  }
}

// 将刚生成的授权码自动填入上传表单，管理员可以直接选择文件后提交。
const useNewCodeForUpload = () => {
  if (!newCode.value) return
  uploadForm.code = newCode.value
  adminOpen.value = false
  openUpload()
  message.info(newCodePermanent.value ? '永久授权码已填入上传表单，请选择文件后上传' : '授权码已填入上传表单，请选择文件后上传')
}

// 统一处理文件选择和拖拽，并按相对路径去重，避免重复上传同一个文件。
const normalizeUploadFiles = (files) => {
  const existing = uploadForm.files || []
  const merged = [...existing, ...Array.from(files || [])]
  const unique = new Map()
  merged.forEach((file) => {
    const path = file.webkitRelativePath || file.name
    // 同一路径以后加入的文件覆盖先前选择，避免一次请求写入重复路径。
    unique.set(path, file)
  })
  uploadForm.files = Array.from(unique.values())
}

// 文件选择事件清空 input 值，允许用户重复选择同名文件后再次触发 change。
const handleFileChange = (event) => {
  normalizeUploadFiles(event.target.files)
  event.target.value = ''
}

// 文件拖拽事件只接收浏览器提供的文件对象，不改变目录上传的相对路径。
const handleFileDrop = (event) => {
  uploadDragging.value = false
  normalizeUploadFiles(event.dataTransfer?.files)
}

// 上传前移除单个误选文件，并保持其余文件的选择顺序。
const removeUploadFile = (index) => {
  uploadForm.files.splice(index, 1)
}

// 一次清空已选文件，但保留分类和授权码，方便重新选择上传内容。
const clearUploadFiles = () => {
  uploadForm.files = []
  uploadInputKey.value += 1
}

const resetUploadSelection = () => {
  uploadForm.files = []
  uploadForm.code = ''
  uploadProgress.value = 0
  uploadDragging.value = false
  uploadInputKey.value += 1
}

const submitUpload = async () => {
  if (!uploadForm.files.length || !uploadForm.code.trim()) {
    message.warning('请选择文件或文件夹并填写授权码')
    return
  }
  uploading.value = true
  uploadProgress.value = 0
  try {
    await apiMethods.uploadRepositoryFiles(uploadForm.files, uploadForm.category, uploadForm.code, (event) => {
      if (event?.total) uploadProgress.value = Math.min(100, Math.round((event.loaded / event.total) * 100))
    })
    uploadProgress.value = 100
    message.success(uploadForm.files.length > 1 ? `已上传 ${uploadForm.files.length} 个文件` : '文件已上传')
    uploadOpen.value = false
    resetUploadSelection()
    await loadRepository()
  } catch (error) {
    message.error(repositoryErrorMessage(error, '上传失败，授权码可能已失效'))
  } finally {
    uploading.value = false
  }
}

const formatSize = (size) => {
  if (!size) return '0 B'
  if (size < 1024) return `${size} B`
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`
  if (size < 1024 * 1024 * 1024) return `${(size / (1024 * 1024)).toFixed(1)} MB`
  return `${(size / (1024 * 1024 * 1024)).toFixed(1)} GB`
}

const formatDate = (value) => value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '永久有效'

onMounted(loadRepository)
</script>

<style scoped>
.repository-page {
  --repo-ink: #3f3040;
  --repo-muted: #8c7586;
  --repo-pink: #ff4f96;
  --repo-pink-soft: #ffe4f0;
  --repo-mint: #2aa795;
  --repo-blue: #5e87cf;
  min-height: 100vh;
  padding: 28px clamp(14px, 4vw, 64px) 54px;
  color: var(--repo-ink);
  background-color: #ffecf5;
  background-image: radial-gradient(#ffcce6 2px, transparent 2px);
  background-size: 20px 20px;
  font-family: 'Comic Sans MS', 'Microsoft YaHei', sans-serif;
}

.repository-page::before {
  position: fixed;
  z-index: 0;
  inset: 0;
  pointer-events: none;
  content: '';
  background: linear-gradient(125deg, rgba(255, 255, 255, .32), transparent 46%, rgba(255, 183, 214, .18));
}

.repository-header,
.repository-content {
  position: relative;
  z-index: 1;
  width: min(1440px, 100%);
  margin-inline: auto;
}

.repository-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
  margin-bottom: 22px;
  padding: 28px 30px;
  overflow: hidden;
  border: 2px solid rgba(255, 255, 255, .82);
  border-radius: 26px;
  background: linear-gradient(118deg, rgba(255, 255, 255, .9), rgba(255, 246, 251, .72));
  box-shadow: 0 12px 34px rgba(255, 105, 180, .18);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}

.repository-header::after {
  position: absolute;
  right: -54px;
  bottom: -76px;
  width: 250px;
  height: 150px;
  border: 2px solid rgba(255, 105, 180, .16);
  border-radius: 50%;
  content: '';
  transform: rotate(-14deg);
}

.header-leading {
  display: flex;
  align-items: flex-start;
  min-width: 0;
  gap: 14px;
}

.icon-button {
  flex: 0 0 auto;
  margin-top: 2px;
  color: #b45380;
  font-size: 19px;
}

.icon-button:hover { color: var(--repo-pink) !important; background: var(--repo-pink-soft) !important; }

.header-copy { min-width: 0; }

.eyebrow,
.panel-caption {
  color: #bd7297;
  font-size: 11px;
  font-weight: 800;
  letter-spacing: .14em;
  line-height: 1.25;
  text-transform: uppercase;
}

.eyebrow { display: inline-flex; align-items: center; gap: 7px; }
.eyebrow-dot,
.status-dot { display: inline-block; width: 7px; height: 7px; border-radius: 50%; background: var(--repo-pink); box-shadow: 0 0 0 4px rgba(255, 79, 150, .14); }

.repository-header h1 {
  margin: 6px 0 5px;
  color: #3c2637;
  font-size: 40px;
  font-weight: 900;
  line-height: 1.08;
}

.repository-header p { margin: 0; color: var(--repo-muted); font-size: 14px; }

.header-meta { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; margin-top: 14px; color: #a17791; font-size: 12px; }
.header-status, .header-stat { display: inline-flex; align-items: center; gap: 7px; }
.header-status { padding: 5px 10px; color: #9a4771; border: 1px solid rgba(255, 125, 177, .34); border-radius: 999px; background: rgba(255, 228, 240, .74); }
.header-stat { padding-left: 12px; border-left: 1px solid rgba(189, 114, 151, .3); }

.header-actions { position: relative; z-index: 1; display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 9px; }
.header-actions :deep(.ant-btn) { height: 38px; border-color: rgba(255, 135, 183, .45); border-radius: 12px; color: #8d4b6d; background: rgba(255, 255, 255, .72); box-shadow: 0 4px 12px rgba(255, 105, 180, .1); }
.header-actions :deep(.ant-btn:hover) { color: var(--repo-pink); border-color: var(--repo-pink); background: #fff; }
.header-actions :deep(.admin-button) { color: #fff; border-color: var(--repo-pink); background: linear-gradient(135deg, #ff73ab, #f23d86); }
.header-actions :deep(.admin-button:hover) { color: #fff; border-color: #e9387d; background: linear-gradient(135deg, #ff5d9d, #e9387d); }

.repository-content {
  display: grid;
  grid-template-columns: minmax(210px, 260px) minmax(330px, 1fr) minmax(250px, 320px);
  gap: 16px;
  min-height: 620px;
}

.repository-panel {
  min-width: 0;
  padding: 22px;
  border: 2px solid rgba(255, 255, 255, .82);
  border-radius: 22px;
  background: rgba(255, 255, 255, .7);
  box-shadow: 0 10px 28px rgba(255, 105, 180, .12);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}

.category-panel { display: flex; flex-direction: column; gap: 8px; }
.panel-heading { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; margin-bottom: 8px; }
.panel-heading h2 { margin: 5px 0 0; color: #4a3043; font-size: 19px; font-weight: 900; }
.panel-count { min-width: 28px; padding: 4px 8px; color: #b44d7b; font-size: 12px; text-align: center; border: 1px solid rgba(255, 128, 180, .3); border-radius: 999px; background: rgba(255, 227, 240, .75); }

.category-item {
  display: grid;
  grid-template-columns: 32px minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 11px 10px;
  color: #65495d;
  text-align: left;
  border: 1px solid transparent;
  border-radius: 14px;
  background: transparent;
  cursor: pointer;
  transition: background .2s ease, border-color .2s ease, transform .2s ease;
}

.category-item:hover { border-color: rgba(255, 128, 180, .32); background: rgba(255, 238, 247, .8); transform: translateX(2px); }
.category-item.active { color: #a93f70; border-color: rgba(255, 105, 180, .4); background: linear-gradient(110deg, rgba(255, 228, 240, .95), rgba(255, 245, 250, .68)); box-shadow: 0 5px 14px rgba(255, 105, 180, .1); }
.category-mark { display: grid; width: 30px; height: 30px; place-items: center; color: #fff; font-size: 12px; font-weight: 900; border-radius: 10px; background: var(--repo-mint); box-shadow: 0 4px 9px rgba(42, 167, 149, .2); }
.category-mark[data-category="pathing"] { background: #d18b52; box-shadow: 0 4px 9px rgba(209, 139, 82, .2); }
.category-mark[data-category="combat"] { background: #ba6687; box-shadow: 0 4px 9px rgba(186, 102, 135, .2); }
.category-mark[data-category="config"] { background: var(--repo-blue); box-shadow: 0 4px 9px rgba(94, 135, 207, .2); }
.category-mark.all-mark { background: var(--repo-pink); box-shadow: 0 4px 9px rgba(255, 79, 150, .22); }
.category-copy { display: flex; min-width: 0; flex-direction: column; gap: 3px; }
.category-copy strong { overflow: hidden; font-size: 13px; text-overflow: ellipsis; white-space: nowrap; }
.category-copy small { overflow: hidden; color: #987e90; font-size: 11px; line-height: 1.35; text-overflow: ellipsis; white-space: nowrap; }
.category-count { color: #a9899e; font-size: 12px; }

.category-note { display: flex; align-items: center; gap: 9px; margin-top: auto; padding: 14px 4px 2px; color: #967d8f; font-size: 12px; border-top: 1px solid rgba(189, 114, 151, .2); }
.category-note > span:last-child { display: flex; flex-direction: column; gap: 2px; }
.category-note strong { color: #a8547a; font-size: 12px; }
.category-note small { color: #ad98a7; font-size: 11px; line-height: 1.35; }
.note-icon { display: grid; width: 28px; height: 28px; place-items: center; color: #c35b88; border-radius: 9px; background: var(--repo-pink-soft); }

.tree-panel { display: flex; flex-direction: column; }
.panel-toolbar { display: flex; align-items: flex-end; justify-content: space-between; gap: 16px; padding-bottom: 17px; border-bottom: 1px solid rgba(189, 114, 151, .2); }
.panel-toolbar h2 { margin: 5px 0 3px; color: #4a3043; font-size: 22px; font-weight: 900; }
.panel-subtitle { margin: 0; color: #a5899a; font-size: 12px; }
.tree-search { width: min(240px, 42%); }
.tree-search :deep(.ant-input-affix-wrapper), .tree-search :deep(.ant-input-group-addon .ant-btn) { border-color: rgba(255, 128, 180, .32); background: rgba(255, 255, 255, .64); }
.tree-search :deep(.ant-input-affix-wrapper-focused) { border-color: var(--repo-pink); box-shadow: 0 0 0 2px rgba(255, 79, 150, .12); }
.tree-panel :deep(.ant-spin-nested-loading), .tree-panel :deep(.ant-spin-container) { flex: 1; min-height: 0; }
.tree-panel :deep(.ant-tree) { margin-top: 16px; padding: 6px 2px 10px; color: #5d4657; background: transparent; }
.tree-panel :deep(.ant-tree .ant-tree-node-content-wrapper) { min-height: 34px; padding: 5px 8px; border-radius: 10px; }
.tree-panel :deep(.ant-tree .ant-tree-node-content-wrapper:hover) { background: rgba(255, 228, 240, .74); }
.tree-panel :deep(.ant-tree .ant-tree-node-selected) { color: #a03c6d; background: rgba(255, 211, 231, .88); }
.tree-panel :deep(.ant-tree-switcher) { color: #bd7b9d; }
.tree-title { display: inline-flex; align-items: center; gap: 9px; color: inherit; }
.tree-dot { width: 8px; height: 8px; background: #8bc4b9; box-shadow: 0 0 0 3px rgba(139, 196, 185, .18); }
.tree-dot.folder { background: #d49b64; box-shadow: 0 0 0 3px rgba(212, 155, 100, .18); }
.tree-dot.file { border-radius: 50%; }
.tree-empty { margin: 54px 0; }

.detail-panel { display: flex; align-items: center; justify-content: center; min-height: 260px; }
.file-detail { width: 100%; text-align: center; }
.file-icon { display: grid; width: 66px; height: 66px; place-items: center; margin: 0 auto 15px; color: #ce4f87; font-size: 27px; border: 1px solid rgba(255, 128, 180, .34); border-radius: 18px; background: linear-gradient(145deg, #ffe2ef, #fff5fa); box-shadow: 0 8px 18px rgba(255, 105, 180, .15); }
.file-icon.directory { color: #d18b52; border-color: rgba(209, 139, 82, .3); background: linear-gradient(145deg, #fff0df, #fff9f2); }
.file-type { color: #b2849e; font-size: 10px; font-weight: 800; letter-spacing: .14em; text-transform: uppercase; }
.file-detail h2 { margin: 8px 0 7px; overflow-wrap: anywhere; color: #4a3043; font-size: 19px; font-weight: 900; }
.file-path { max-width: 260px; margin: 0 auto; overflow-wrap: anywhere; color: #9e8998; font-size: 12px; line-height: 1.5; }
.file-meta { display: flex; justify-content: center; gap: 14px; margin: 15px 0 22px; color: #947b8d; font-size: 12px; }
.detail-actions { display: grid; gap: 9px; margin-top: 24px; }
.detail-actions :deep(.ant-btn) { height: 38px; border-radius: 11px; }
.detail-actions :deep(.ant-btn-primary) { border-color: var(--repo-pink); background: linear-gradient(135deg, #ff73ab, #f23d86); }
.detail-actions :deep(.ant-btn:not(.ant-btn-primary)) { color: #a44b75; border-color: rgba(255, 128, 180, .35); background: rgba(255, 246, 251, .72); }
.detail-hint { display: flex; align-items: center; justify-content: center; gap: 6px; margin: 16px 0 0; color: #a88c9d; font-size: 11px; line-height: 1.45; }
.detail-hint :deep(.anticon) { color: var(--repo-mint); }
.detail-preserve-hint { color: #9a7187; }
.detail-preserve-hint :deep(.anticon) { color: #d18a3b; }
.detail-empty { display: flex; align-items: center; flex-direction: column; gap: 8px; color: #a5899a; text-align: center; }
.detail-empty strong { color: #765468; font-size: 15px; }
.detail-empty span { max-width: 190px; font-size: 12px; line-height: 1.5; }
.empty-mark { display: grid; width: 56px; height: 56px; place-items: center; margin-bottom: 7px; color: #cf90ad; font-size: 24px; border: 1px dashed rgba(207, 144, 173, .55); border-radius: 16px; background: rgba(255, 237, 246, .54); }

.modal-form { margin-top: 20px; }
.file-input { width: 100%; padding: 9px; color: #7a6071; border: 1px dashed rgba(255, 128, 180, .45); border-radius: 10px; background: rgba(255, 245, 250, .7); }
/* 上传拖拽区域样式，拖入文件时提供明确的视觉反馈。 */
.upload-dropzone { padding: 10px; border: 1px dashed rgba(255, 128, 180, .45); border-radius: 12px; background: rgba(255, 245, 250, .52); transition: border-color .2s ease, background .2s ease, transform .2s ease; }
.upload-dropzone.dragging { border-color: var(--repo-pink); background: rgba(255, 226, 239, .9); transform: translateY(-1px); }
.upload-dropzone .file-input { border: 0; background: transparent; }
.upload-drop-hint { display: block; margin-top: 6px; color: #a5899a; font-size: 11px; text-align: center; }
.upload-code-hint { display: block; margin-top: 6px; color: #a5899a; font-size: 11px; line-height: 1.45; }
.upload-mode-switch { display: inline-flex; gap: 4px; margin-bottom: 9px; padding: 3px; border: 1px solid rgba(255, 128, 180, .22); border-radius: 9px; background: rgba(255, 240, 248, .7); }
.upload-mode-switch button { padding: 6px 10px; color: #9d7188; border: 0; border-radius: 7px; background: transparent; cursor: pointer; font-size: 12px; }
.upload-mode-switch button.active { color: #fff; background: linear-gradient(135deg, #ff73ab, #f23d86); }
.upload-selection { display: block; margin-top: 7px; color: #9a8190; font-size: 11px; line-height: 1.4; }
.upload-selection-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.upload-selection-head > button { flex: 0 0 auto; padding: 0; color: #b44d7b; border: 0; background: transparent; cursor: pointer; font-size: 11px; }
.upload-selection-head > button:hover { color: var(--repo-pink); }
/* 文件列表样式：限制高度，避免批量上传时撑开弹窗。 */
.upload-file-list { display: grid; gap: 4px; max-height: 126px; margin: 8px 0 4px; padding: 0; overflow-y: auto; list-style: none; }
.upload-file-list li { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 5px 7px; color: #765468; border-radius: 7px; background: rgba(255, 255, 255, .68); }
.upload-file-list li span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.upload-file-list button { flex: 0 0 auto; padding: 0; color: #b44d7b; border: 0; background: transparent; cursor: pointer; font-size: 11px; }
.upload-file-list button:hover { color: var(--repo-pink); }
.admin-intro { display: flex; align-items: flex-start; gap: 12px; margin-bottom: 18px; }
.admin-intro-icon { display: grid; width: 42px; height: 42px; flex: 0 0 auto; place-items: center; color: #c94880; border-radius: 13px; background: var(--repo-pink-soft); }
.admin-intro h3 { margin: 2px 0 4px; color: #4a3043; font-size: 18px; }
.admin-intro p { margin: 0; color: #9a8190; font-size: 12px; line-height: 1.5; }
.admin-config-tip { margin-bottom: 20px; }
.admin-login-form { display: grid; gap: 14px; }
.admin-field { display: grid; gap: 7px; margin: 0; color: #765468; font-size: 12px; font-weight: 700; }
.admin-field input { width: 100%; height: 40px; padding: 0 12px; color: #4a3043; border: 1px solid rgba(255, 128, 180, .34); border-radius: 10px; outline: none; background: rgba(255, 255, 255, .78); transition: border-color .2s ease, box-shadow .2s ease; }
.admin-field input::placeholder { color: #bba5b2; }
.admin-field input:focus { border-color: var(--repo-pink); box-shadow: 0 0 0 3px rgba(255, 79, 150, .12); }
.login-button { height: 40px; border-radius: 11px; background: linear-gradient(135deg, #ff73ab, #f23d86); }
.admin-toolbar { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; margin-bottom: 14px; font-weight: 600; }
.admin-toolbar > div { display: flex; min-width: 0; flex-direction: column; gap: 4px; }
.admin-section-title { color: #5a3d50; font-size: 14px; font-weight: 800; }
.admin-toolbar small { color: #a68c9c; font-size: 11px; font-weight: 400; line-height: 1.35; }
.admin-toolbar :deep(.ant-btn) { border-radius: 9px; }
.new-code-alert { margin-bottom: 18px; }
.new-code-alert code { display: inline-block; max-width: 270px; overflow-wrap: anywhere; color: #a83e70; font-size: 13px; }
.new-code-alert :deep(.ant-btn) { color: #bd4f80; }
.code-create-actions { display: flex; align-items: center; gap: 8px; }
.code-validity-select { min-width: 104px; }
.code-list { margin-top: 12px; }
.code-list small, .admin-toolbar small, :deep(.ant-list-item) small { color: #a68c9c; }
.code-list :deep(.ant-list-header) { color: #896276; font-size: 12px; background: transparent; }
/* 授权码列表同时展示可复制的永久码和独立的撤销按钮，避免操作互相挤压。 */
.code-item { display: flex; align-items: center; justify-content: space-between; min-width: 0; gap: 8px; }
.code-item-main { display: grid; min-width: 0; gap: 3px; }
.code-item-value { max-width: 245px; overflow-wrap: anywhere; color: #a83e70; font-size: 12px; }
.code-item-unavailable { color: #a68c9c; font-size: 11px; }
.code-item-actions { display: inline-flex; flex: 0 0 auto; align-items: center; gap: 2px; }
.code-item-actions :deep(.ant-btn) { display: inline-grid; width: 28px; height: 28px; padding: 0; place-items: center; border-radius: 7px; }
:deep(.ant-list-item) { border-color: rgba(189, 114, 151, .16); }
:deep(.ant-list-item > div) { display: grid; gap: 2px; min-width: 0; }
:deep(.ant-list-item strong), :deep(.ant-list-item > span) { overflow: hidden; color: #6f4d62; text-overflow: ellipsis; white-space: nowrap; }
.admin-files-heading { align-items: center; margin-bottom: 8px; }
.admin-file-toolbar { display: inline-flex; align-items: center; gap: 4px; }
.admin-file-toolbar :deep(.ant-tag) { margin-inline-end: 0; }
.admin-file-toolbar :deep(.ant-btn) { display: inline-grid; width: 30px; height: 30px; padding: 0; place-items: center; color: #a44b75; border-radius: 8px; }
.admin-file-toolbar :deep(.ant-btn:hover) { color: var(--repo-pink); background: var(--repo-pink-soft); }
/* 管理员树保持紧凑层级，并为每个可删除节点预留操作空间。 */
.admin-tree { max-height: 330px; margin-top: 4px; padding-right: 3px; overflow-y: auto; }
.admin-tree :deep(.ant-tree-treenode) { width: 100%; padding: 2px 0; }
.admin-tree :deep(.ant-tree-node-content-wrapper) { min-width: 0; flex: 1; padding: 3px 5px; border-radius: 8px; }
.admin-tree :deep(.ant-tree-node-content-wrapper:hover) { background: rgba(255, 230, 242, .72); }
.admin-tree :deep(.ant-tree-title) { display: block; width: 100%; }
.admin-tree-node { display: flex; align-items: center; justify-content: space-between; min-width: 0; gap: 6px; }
.admin-tree-copy { display: flex; align-items: center; min-width: 0; gap: 6px; color: #6f4d62; }
.admin-tree-copy strong { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.admin-tree-copy small { flex: 0 0 auto; color: #a68c9c; font-size: 10px; }
.admin-tree-icon { display: inline-grid; width: 18px; flex: 0 0 auto; place-items: center; color: #c65b88; }
.admin-tree :deep(.ant-tree-treenode-switcher-open) + .ant-tree-node-content-wrapper .admin-tree-icon { color: #d18b52; }
.admin-tree-node :deep(.ant-btn) { display: inline-grid; width: 27px; height: 27px; flex: 0 0 auto; padding: 0; place-items: center; border-radius: 7px; }
.admin-tree-node :deep(.ant-btn:hover) { background: #fff0f3; }
.admin-file-list { max-height: 260px; overflow-y: auto; margin-top: 4px; padding-right: 3px; }
.admin-file-list :deep(.ant-list-item) { align-items: center; gap: 8px; padding: 8px 2px; }
.admin-file-copy { min-width: 0; flex: 1; }
.admin-file-path { display: flex; align-items: center; min-width: 0; gap: 7px; color: #6f4d62; }
.admin-file-path :deep(.anticon) { flex: 0 0 auto; color: #c65b88; }
.admin-file-path strong { min-width: 0; }
.admin-file-copy small { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.admin-file-list :deep(.ant-btn) { display: inline-grid; width: 30px; height: 30px; flex: 0 0 auto; padding: 0; place-items: center; border-radius: 8px; }
.admin-file-list :deep(.ant-btn:hover) { background: #fff0f3; }
.admin-file-empty { margin: 20px 0; }
.logout-button { width: 100%; margin-top: 20px; color: #a96a8a; border-top: 1px solid rgba(189, 114, 151, .16); border-radius: 0; }
.logout-button:hover { color: #d3417d; }

@media (max-width: 1080px) {
  .repository-content { grid-template-columns: minmax(190px, 220px) minmax(0, 1fr); }
  .detail-panel { grid-column: 1 / -1; min-height: 250px; }
}

@media (max-width: 700px) {
  .repository-page { padding: 16px 11px 32px; }
  .repository-header { align-items: flex-start; flex-direction: column; padding: 22px 19px; }
  .repository-header h1 { font-size: 30px; }
  .header-actions { width: 100%; justify-content: stretch; }
  .header-actions :deep(.ant-btn) { flex: 1; min-width: 0; padding-inline: 8px; }
  .repository-content { display: block; min-height: 0; }
  .repository-panel { margin-bottom: 14px; padding: 18px; }
  .category-panel { min-height: 0; }
  .category-note { margin-top: 10px; }
  .panel-toolbar { align-items: stretch; flex-direction: column; }
  .tree-search { width: 100%; }
  .detail-panel { min-height: 290px; margin-bottom: 0; }
}
</style>

<style>
/* 望月暗黑主题：仓库页面采用深蓝渐变，已有专属弹层同步使用冷蓝配色。 */
html[data-theme="dark"] .repository-page {
  --repo-ink: var(--abgi-text, #e3e9f6);
  --repo-muted: var(--abgi-text-secondary, #93a2c3);
  --repo-pink: var(--abgi-accent, #1668dc);
  --repo-pink-soft: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22));
  --repo-mint: var(--abgi-accent-text, #7fb2ff);
  --repo-blue: var(--abgi-accent-text, #7fb2ff);
  background: var(--abgi-bg-gradient, #141c30);
  color: var(--abgi-text, #e3e9f6);
}
html[data-theme="dark"] .repository-page::before { background: none; }
/* 页头与三列内容面板使用统一玻璃表面，保留原有尺寸与排列。 */
html[data-theme="dark"] .repository-page :is(.repository-header, .repository-panel) {
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .repository-page .repository-header::after { border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); }
/* 分类、文件详情与树节点的文字分为正文和次要信息。 */
html[data-theme="dark"] .repository-page :is(.repository-header h1, .panel-heading h2, .panel-toolbar h2, .file-detail h2, .detail-empty strong, .category-item, .category-note strong) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .repository-page :is(.eyebrow, .panel-caption, .header-meta, .category-copy small, .category-count, .category-note, .category-note small, .panel-subtitle, .file-type, .file-path, .file-meta, .detail-hint, .detail-preserve-hint, .detail-empty) { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .repository-page :is(.header-status, .panel-count, .category-mark, .category-mark[data-category], .category-mark.all-mark, .note-icon, .file-icon, .file-icon.directory, .empty-mark) { background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); color: var(--abgi-accent-text, #7fb2ff); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); box-shadow: none; }
/* 分类悬停与选中分别使用柔和悬停底色和蓝色强调底色。 */
html[data-theme="dark"] .repository-page .category-item:hover { background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)); color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); box-shadow: none; }
html[data-theme="dark"] .repository-page .category-item.active { background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); color: var(--abgi-accent-text, #7fb2ff); border-color: var(--abgi-accent, #1668dc); box-shadow: none; }
html[data-theme="dark"] .repository-page :is(.header-stat, .category-note, .panel-toolbar) { border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)); }
html[data-theme="dark"] .repository-page :is(.eyebrow-dot, .status-dot, .tree-dot, .tree-dot.folder) { background: var(--abgi-accent-text, #7fb2ff); box-shadow: 0 0 0 3px var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); }
/* 输入字段、次级按钮与提示区分开着色，避免按钮和字段共用单一底色。 */
html[data-theme="dark"] :is(.repository-page, .repository-modal, .admin-drawer) :is(.ant-btn, .ant-tag, .ant-alert) {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  color: var(--abgi-text, #e3e9f6) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  box-shadow: none;
}
html[data-theme="dark"] :is(.repository-page, .repository-modal, .admin-drawer) :is(.ant-input, .ant-input-affix-wrapper, .ant-input-group-addon, .ant-select-selector, .admin-field input) {
  background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important;
  color: var(--abgi-text, #e3e9f6) !important;
  border-color: var(--abgi-field-border, #3a4f7e) !important;
}
html[data-theme="dark"] :is(.repository-page, .repository-modal, .admin-drawer) .ant-btn:not(:disabled):hover { background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)) !important; color: var(--abgi-accent-text, #7fb2ff) !important; border-color: var(--abgi-accent, #1668dc) !important; box-shadow: none; }
html[data-theme="dark"] :is(.repository-page, .repository-modal, .admin-drawer) :is(.ant-input:focus, .ant-input-affix-wrapper-focused, .ant-select-focused .ant-select-selector, .admin-field input:focus) { border-color: var(--abgi-accent, #1668dc) !important; box-shadow: 0 0 0 2px var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)) !important; }
/* 下载、上传与管理员登录等主操作使用星海蓝按钮。 */
html[data-theme="dark"] :is(.repository-page, .repository-modal, .admin-drawer) :is(.ant-btn-primary, .admin-button, .login-button):not(:disabled) { background: var(--abgi-accent, #1668dc) !important; color: var(--abgi-text, #e3e9f6) !important; border-color: var(--abgi-accent, #1668dc) !important; }
html[data-theme="dark"] :is(.repository-page, .repository-modal, .admin-drawer) :is(.ant-btn-primary, .admin-button, .login-button):not(:disabled):hover { background: var(--abgi-accent, #1668dc) !important; color: var(--abgi-text, #e3e9f6) !important; border-color: var(--abgi-accent-text, #7fb2ff) !important; box-shadow: 0 0 0 2px var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)) !important; }
/* 弹窗和抽屉采用不透明深蓝表面，避免页面透出干扰表单内容。 */
html[data-theme="dark"] .repository-modal :is(.ant-modal-content, .ant-modal-header),
html[data-theme="dark"] .admin-drawer :is(.ant-drawer-content, .ant-drawer-header, .ant-drawer-body) {
  background: var(--abgi-surface-solid, #1b2540) !important;
  color: var(--abgi-text, #e3e9f6) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
}
html[data-theme="dark"] :is(.repository-modal, .admin-drawer) :is(.ant-modal-title, .ant-modal-close, .ant-drawer-title, .ant-drawer-close) { color: var(--abgi-text, #e3e9f6) !important; }
/* 树节点悬停与选中各自呈现层次，正文和分隔线沿用统一变量。 */
html[data-theme="dark"] :is(.repository-page, .repository-modal, .admin-drawer) :is(.ant-tree, .ant-tree-switcher, .ant-list-item, .ant-list-header, .ant-alert-message, .ant-alert-description, .ant-form-item-label > label) { background: transparent; color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)); }
html[data-theme="dark"] :is(.repository-page, .admin-drawer) .ant-tree .ant-tree-node-content-wrapper:hover { background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)); color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] :is(.repository-page, .admin-drawer) .ant-tree .ant-tree-node-content-wrapper.ant-tree-node-selected { background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); color: var(--abgi-accent-text, #7fb2ff); }
html[data-theme="dark"] :is(.repository-page, .repository-modal, .admin-drawer) :is(.ant-empty-description, .ant-select-arrow, .ant-input-clear-icon) { color: var(--abgi-text-secondary, #93a2c3) !important; }
html[data-theme="dark"] :is(.repository-page, .repository-modal, .admin-drawer) :is(.ant-btn:disabled, .ant-select-selection-placeholder) { color: var(--abgi-text-muted, #6f81a8) !important; }
/* 上传区域与授权码管理使用次级深蓝块，文件字段独立使用输入底色。 */
html[data-theme="dark"] .repository-modal :is(.upload-dropzone, .upload-mode-switch, .upload-file-list li) { background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); }
html[data-theme="dark"] .repository-modal .file-input { background: var(--abgi-field, rgba(15, 22, 40, 0.75)); color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-field-border, #3a4f7e); }
html[data-theme="dark"] .repository-modal .upload-dropzone.dragging { background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); border-color: var(--abgi-accent, #1668dc); }
html[data-theme="dark"] .repository-modal :is(.upload-mode-switch button, .upload-selection-head > button, .upload-file-list button) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .repository-modal .upload-mode-switch button.active { background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); color: var(--abgi-accent-text, #7fb2ff); }
html[data-theme="dark"] .repository-modal :is(.upload-mode-switch button:hover, .upload-selection-head > button:hover, .upload-file-list button:hover) { color: var(--abgi-accent-text, #7fb2ff); }
html[data-theme="dark"] .repository-modal :is(.upload-drop-hint, .upload-code-hint, .upload-selection) { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .admin-drawer :is(.admin-intro-icon, .admin-tree-icon) { color: var(--abgi-accent-text, #7fb2ff); background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); }
html[data-theme="dark"] .admin-drawer :is(.admin-intro h3, .admin-field, .admin-section-title, .new-code-alert code, .code-item-value, .ant-list-item strong, .ant-list-item > span, .admin-tree-copy, .admin-file-path, .admin-file-path .anticon) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .admin-drawer :is(.admin-intro p, .admin-toolbar small, .code-list small, .ant-list-item small, .code-item-unavailable, .admin-tree-copy small) { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] :is(.repository-page, .repository-modal, .admin-drawer) :is(input, .ant-input)::placeholder { color: var(--abgi-text-muted, #6f81a8); }
html[data-theme="dark"] .admin-drawer .logout-button { border-top-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)) !important; }
</style>
