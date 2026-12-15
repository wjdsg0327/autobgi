<template>
  <div class="bg-container">
    <a-card title="背景管理" class="bg-card">
      <a-tabs v-model:activeKey="activeTab" type="card">
        <a-tab-pane key="wallpaper" tab="壁纸设置">
          <a-row :gutter="[16, 16]">
            <a-col :span="6" v-for="wallpaper in wallpapers" :key="wallpaper.id">
              <a-card 
                class="wallpaper-card"
                :class="{ active: currentWallpaper === wallpaper.id }"
                @click="setWallpaper(wallpaper)"
              >
                <img :src="wallpaper.thumbnail" :alt="wallpaper.name" class="wallpaper-preview" />
                <div class="wallpaper-info">
                  <div class="wallpaper-name">{{ wallpaper.name }}</div>
                  <div class="wallpaper-size">{{ wallpaper.size }}</div>
                </div>
              </a-card>
            </a-col>
          </a-row>
        </a-tab-pane>

        <a-tab-pane key="theme" tab="主题设置">
          <a-row :gutter="16">
            <a-col :span="12">
              <a-card title="颜色主题" size="small">
                <a-space direction="vertical" style="width: 100%">
                  <div v-for="theme in themes" :key="theme.name" class="theme-option">
                    <a-radio 
                      :value="theme.name" 
                      v-model:checked="currentTheme"
                      @change="setTheme(theme)"
                    >
                      <span class="theme-name">{{ theme.displayName }}</span>
                      <div class="theme-preview">
                        <span 
                          v-for="color in theme.colors" 
                          :key="color"
                          class="color-dot"
                          :style="{ backgroundColor: color }"
                        ></span>
                      </div>
                    </a-radio>
                  </div>
                </a-space>
              </a-card>
            </a-col>

            <a-col :span="12">
              <a-card title="动画设置" size="small">
                <a-form layout="vertical">
                  <a-form-item label="樱花动画">
                    <a-switch v-model:checked="animationSettings.sakura" @change="updateAnimations" />
                  </a-form-item>
                  <a-form-item label="背景粒子">
                    <a-switch v-model:checked="animationSettings.particles" @change="updateAnimations" />
                  </a-form-item>
                  <a-form-item label="动画速度">
                    <a-slider 
                      v-model:value="animationSettings.speed" 
                      :min="0.5" 
                      :max="2" 
                      :step="0.1"
                      @change="updateAnimations"
                    />
                  </a-form-item>
                </a-form>
              </a-card>
            </a-col>
          </a-row>
        </a-tab-pane>

        <a-tab-pane key="upload" tab="上传背景">
          <a-upload-dragger
            v-model:fileList="fileList"
            :before-upload="beforeUpload"
            @change="handleUpload"
            accept="image/*"
            :multiple="false"
          >
            <p class="ant-upload-drag-icon">
              <InboxOutlined />
            </p>
            <p class="ant-upload-text">点击或拖拽文件到此区域上传</p>
            <p class="ant-upload-hint">
              支持 JPG、PNG、GIF 格式，建议尺寸 1920x1080
            </p>
          </a-upload-dragger>
        </a-tab-pane>
      </a-tabs>
    </a-card>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import { message } from 'ant-design-vue'
import { InboxOutlined } from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'

const activeTab = ref('wallpaper')
const currentWallpaper = ref('')
const currentTheme = ref('default')
const fileList = ref([])

const wallpapers = ref([
  {
    id: 'bg1',
    name: '二次元风格1',
    thumbnail: '/static/image/bd.jpg',
    size: '1920x1080'
  },
  {
    id: 'bg2',
    name: '二次元风格2',
    thumbnail: '/static/image/ff.png',
    size: '1920x1080'
  },
  {
    id: 'bg3',
    name: '二次元风格3',
    thumbnail: '/static/image/ng.jpg',
    size: '1920x1080'
  },
  {
    id: 'bg4',
    name: '二次元风格4',
    thumbnail: '/static/image/sh.jpg',
    size: '1920x1080'
  }
])

const themes = ref([
  {
    name: 'default',
    displayName: '默认粉色',
    colors: ['#ffecf5', '#ff6699', '#ffd1e0', '#ff99cc']
  },
  {
    name: 'blue',
    displayName: '蓝色主题',
    colors: ['#e6f7ff', '#1890ff', '#91d5ff', '#40a9ff']
  },
  {
    name: 'purple',
    displayName: '紫色主题',
    colors: ['#f9f0ff', '#722ed1', '#d3adf7', '#9254de']
  },
  {
    name: 'green',
    displayName: '绿色主题',
    colors: ['#f6ffed', '#52c41a', '#b7eb8f', '#73d13d']
  }
])

const animationSettings = reactive({
  sakura: true,
  particles: false,
  speed: 1.0
})

const setWallpaper = (wallpaper) => {
  currentWallpaper.value = wallpaper.id
  message.success(`已设置壁纸: ${wallpaper.name}`)
  
  // 这里可以调用API保存设置
  // apiMethods.setWallpaper({ wallpaperId: wallpaper.id })
}

const setTheme = (theme) => {
  currentTheme.value = theme.name
  message.success(`已切换到: ${theme.displayName}`)
  
  // 这里可以动态修改CSS变量来改变主题
  document.documentElement.style.setProperty('--primary-color', theme.colors[1])
}

const updateAnimations = () => {
  message.success('动画设置已更新')
  // 这里可以调用API保存动画设置
}

const beforeUpload = (file) => {
  const isImage = file.type.startsWith('image/')
  if (!isImage) {
    message.error('只能上传图片文件!')
    return false
  }
  
  const isLt10M = file.size / 1024 / 1024 < 10
  if (!isLt10M) {
    message.error('图片大小不能超过10MB!')
    return false
  }
  
  return true
}

const handleUpload = (info) => {
  if (info.file.status === 'done') {
    message.success('上传成功!')
    // 刷新壁纸列表
  } else if (info.file.status === 'error') {
    message.error('上传失败!')
  }
}

onMounted(() => {
  // 加载当前设置
  currentWallpaper.value = 'bg1'
  currentTheme.value = 'default'
})
</script>

<style scoped>
.bg-container {
  padding: 20px;
  background: #ffeaf4;
  min-height: 100vh;
}

.bg-card {
  border-radius: 16px !important;
  box-shadow: 0 4px 12px rgba(255, 105, 180, 0.1) !important;
}

.wallpaper-card {
  cursor: pointer;
  border-radius: 12px !important;
  transition: all 0.3s ease;
  border: 2px solid transparent !important;
}

.wallpaper-card:hover {
  transform: translateY(-2px);
  box-shadow: 0 4px 15px rgba(255, 102, 170, 0.2) !important;
}

.wallpaper-card.active {
  border-color: #ff99cc !important;
  box-shadow: 0 0 15px rgba(255, 102, 170, 0.3) !important;
}

.wallpaper-preview {
  width: 100%;
  height: 120px;
  object-fit: cover;
  border-radius: 8px;
}

.wallpaper-info {
  margin-top: 8px;
  text-align: center;
}

.wallpaper-name {
  font-weight: bold;
  color: #ff5599;
}

.wallpaper-size {
  font-size: 12px;
  color: #999;
}

.theme-option {
  padding: 12px;
  border: 1px solid #f0f0f0;
  border-radius: 8px;
  margin-bottom: 8px;
  transition: all 0.3s ease;
}

.theme-option:hover {
  border-color: #ff99cc;
  background: #fff0f7;
}

.theme-name {
  margin-left: 8px;
  font-weight: bold;
  color: #ff5599;
}

.theme-preview {
  display: flex;
  gap: 4px;
  margin-top: 4px;
  margin-left: 24px;
}

.color-dot {
  width: 16px;
  height: 16px;
  border-radius: 50%;
  border: 1px solid #ddd;
}

:deep(.ant-card-head-title) {
  color: #ff5599;
  font-size: 18px;
  font-weight: bold;
}

:deep(.ant-upload-drag) {
  border: 2px dashed #ff99cc;
  border-radius: 12px;
}

:deep(.ant-upload-drag:hover) {
  border-color: #ff6699;
}

:deep(.ant-upload-drag-icon) {
  color: #ff99cc;
}
</style>
<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.bg-container) {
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
html[data-theme="dark"] .bg-container {
  background: var(--abgi-bg-gradient) !important;
}

html[data-theme="dark"] .bg-container .bg-card,
html[data-theme="dark"] .bg-container .wallpaper-card:hover {
  box-shadow: none !important;
}

html[data-theme="dark"] .bg-container .wallpaper-card,
html[data-theme="dark"] .bg-container .theme-option,
html[data-theme="dark"] .bg-container .color-dot,
html[data-theme="dark"] .bg-container .ant-upload-drag {
  border-color: var(--abgi-border) !important;
}

html[data-theme="dark"] .bg-container .wallpaper-card.active {
  border-color: var(--abgi-accent) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .bg-container .wallpaper-name,
html[data-theme="dark"] .bg-container .theme-name,
html[data-theme="dark"] .bg-container .ant-card-head-title,
html[data-theme="dark"] .bg-container .ant-upload-drag-icon {
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .bg-container .wallpaper-size {
  color: var(--abgi-text-secondary) !important;
}

html[data-theme="dark"] .bg-container .theme-option:hover {
  border-color: var(--abgi-border-strong) !important;
  background: var(--abgi-surface-hover) !important;
}

html[data-theme="dark"] .bg-container .ant-upload-drag:hover {
  border-color: var(--abgi-border-strong) !important;
}

/* Apple 主题：补齐组件内部文字、输入控件和禁用状态，覆盖原有内联颜色。 */
html[data-theme="dark"] .bg-container {
  color: var(--abgi-text);
  color-scheme: dark;
}
html[data-theme="dark"] .bg-container :is(h1, h2, h3, h4, .ant-card-head-title, .ant-typography, .ant-form-item-label > label, .ant-statistic-content, .ant-statistic-content-value) {
  color: var(--abgi-text) !important;
  text-shadow: none !important;
}
html[data-theme="dark"] .bg-container :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-input-number-input, .ant-select-selector, .ant-picker, .ant-picker-input > input) {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] .bg-container :is(input, textarea)::placeholder {
  color: var(--abgi-text-muted) !important;
}
html[data-theme="dark"] .bg-container :is(.ant-card, .ant-alert, .ant-collapse, .ant-collapse-content, .ant-upload-drag, .ant-tabs-tab, .ant-radio-button-wrapper, .ant-tag:where(:not([class*="ant-tag-"]):not([style*="background"]):not([style*="color"]))) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .bg-container :is(.ant-card-head, .ant-divider, .ant-list-item) {
  border-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .bg-container :is(.ant-alert-message, .ant-alert-description, .ant-checkbox-wrapper, .ant-radio-wrapper, .ant-select-selection-item, .ant-select-arrow, .ant-collapse-header, .ant-empty-description, .ant-tabs-tab-btn) {
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .bg-container :is(.ant-btn, .ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border-strong) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] .bg-container :is(.ant-btn, button):disabled,
html[data-theme="dark"] .bg-container :is(.ant-input-disabled, .ant-select-disabled .ant-select-selector) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text-muted) !important;
}
html[data-theme="dark"] .bg-container :is(button, input, textarea, select):focus-visible {
  outline-color: var(--abgi-accent-text);
}

/* Apple 主题：伪元素独立匹配，确保标签页分隔线使用深灰边框。 */
html[data-theme="dark"] .bg-container .ant-tabs-nav::before {
  border-color: var(--abgi-separator) !important;
}

/* Apple 主题：玻璃卡片保持通透层次，主按钮与已选状态使用系统蓝高亮。 */
html[data-theme="dark"] .bg-container .ant-card {
  background: var(--abgi-surface) !important;
  border-color: var(--abgi-border) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  -webkit-backdrop-filter: blur(20px) saturate(180%) !important;
  box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] .bg-container .ant-btn-primary:not(:disabled) {
  background: var(--abgi-accent) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .bg-container :is(.ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-accent-soft) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .bg-container .ant-btn:not(.ant-btn-primary):not(:disabled):hover {
  background: var(--abgi-surface-hover) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}

/* Apple 主题：壁纸卡片和预览选择边框使用玻璃表面及冷蓝描边。 */
html[data-theme="dark"] .bg-container .bg-card,
html[data-theme="dark"] .bg-container .wallpaper-card {
  background: var(--abgi-surface) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  -webkit-backdrop-filter: blur(20px) saturate(180%) !important;
  box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] .bg-container .theme-option {
  background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .bg-container .wallpaper-card.active {
  border-color: var(--abgi-accent) !important;
  box-shadow: 0 0 0 2px var(--abgi-accent-soft) !important;
}
html[data-theme="dark"] .bg-container :is(.theme-name, .ant-upload-drag-icon) {
  color: var(--abgi-accent-text) !important;
}
</style>
