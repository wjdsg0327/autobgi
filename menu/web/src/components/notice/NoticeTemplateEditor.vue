<template>
  <section class="notice-template-editor">
    <div class="editor-heading">
      <div>
        <h3>统一通知模板</h3>
        <p>模板只应用于官方 QQ Bot 通知；其他通知渠道保持原来的格式。</p>
      </div>
      <a-switch :checked="template.Enabled" checked-children="启用" un-checked-children="关闭" @change="value => updateField('Enabled', value)" />
    </div>

    <div v-if="template.Enabled" class="editor-body">
      <a-radio-group :value="template.Type || 'text'" button-style="solid" @change="event => updateField('Type', event.target.value)">
        <a-radio-button value="text">文字模板</a-radio-button>
        <a-radio-button value="image">图片模板</a-radio-button>
      </a-radio-group>

      <div class="variable-panel">
        <span class="variable-label">插入参数：</span>
        <a-button v-for="item in variableItems" :key="item.value" size="small" @click="insertVariable(item.value)">
          {{ item.label }}
        </a-button>
      </div>

      <a-textarea
        ref="editorRef"
        :value="template.Markdown"
        :rows="9"
        class="template-textarea"
        placeholder="例如：## {{时间}}\n\n{{日志}}\n\n配置组：{{配置组}}"
        @input="event => updateField('Markdown', event.target.value)"
      />
      <div class="template-toolbar">
        <div class="template-help">QQBot 支持：# / ## 标题、**加粗**、__下划线加粗__、*斜体*、***粗斜体***、~~删除线~~、链接、带尺寸图片、列表/嵌套列表、引用、分隔线和换行；图片模板额外支持 GFM 表格与代码块，远程图片只显示说明文字。</div>
        <a-button size="small" @click="resetTemplate">恢复默认模板</a-button>
      </div>
      <a-alert v-if="unknownVariables.length" type="warning" show-icon class="template-alert">
        <template #message>发现未识别的变量</template>
        <template #description>{{ unknownVariables.join('、') }}</template>
      </a-alert>

      <div v-if="template.Type === 'image'" class="image-options">
        <div class="image-upload-row">
          <div>
            <div class="option-label">背景图片</div>
            <div class="upload-actions">
              <a-upload :show-upload-list="false" accept="image/png,image/jpeg,image/webp" :before-upload="handleBackgroundUpload">
                <a-button :loading="uploading">
                  <CloudUploadOutlined /> 上传背景图
                </a-button>
              </a-upload>
              <a-button v-if="template.BackgroundImage" danger size="small" @click="removeBackgroundImage">移除背景图</a-button>
            </div>
            <span v-if="template.BackgroundImage" class="background-path">{{ template.BackgroundImage }}</span>
          </div>
          <div class="color-control">
            <div class="option-label">文字颜色</div>
            <div class="color-input-row">
              <input :value="template.TextColor || '#FFFFFF'" type="color" aria-label="选择文字颜色" @input="handleTextColorInput" />
              <a-input :value="template.TextColor || '#FFFFFF'" size="small" @change="event => updateField('TextColor', event.target.value)" />
            </div>
          </div>
          <div class="font-size-control">
            <div class="option-label">文字字号</div>
            <div class="font-size-input-row">
              <a-input-number :value="Number(template.FontSize) || 22" :min="10" :max="72" @change="value => updateField('FontSize', Number(value) || 0)" />
              <span>默认 22 px</span>
            </div>
          </div>
        </div>
        <div v-if="palette.length" class="palette-row">
          <span class="option-label">背景图提取颜色</span>
          <button
            v-for="color in palette"
            :key="color"
            class="palette-color"
            :style="{ backgroundColor: color }"
            :title="`使用 ${color}`"
            type="button"
            @click="updateField('TextColor', color)"
          />
        </div>
        <div class="position-control">
          <div class="option-label">文字位置</div>
          <div class="position-grid" aria-label="选择图片文字位置">
            <button
              v-for="position in positionOptions"
              :key="position.value"
              type="button"
              class="position-button"
              :class="{ active: (template.TextPosition || 'top-left') === position.value }"
              :title="position.label"
              @click="updateField('TextPosition', position.value)"
            >
              {{ position.icon }}
            </button>
          </div>
          <div class="offset-row">
            <span>X 偏移</span>
            <a-input-number :value="Number(template.TextOffsetX) || 0" :min="-2000" :max="2000" @change="value => updateField('TextOffsetX', Number(value) || 0)" />
            <span>Y 偏移</span>
            <a-input-number :value="Number(template.TextOffsetY) || 0" :min="-2000" :max="2000" @change="value => updateField('TextOffsetY', Number(value) || 0)" />
          </div>
        </div>
        <div v-if="template.BackgroundImage" class="background-preview">
          <img :src="backgroundUrl" alt="通知背景图预览" @load="handleBackgroundImageLoad" />
        </div>
      </div>

      <div class="preview-grid">
        <div class="preview-panel">
          <div class="preview-title">实时预览</div>
          <div v-if="template.Type !== 'image'" class="markdown-preview" v-html="textPreviewHtml"></div>
          <div v-else class="image-preview">
            <img v-if="imagePreviewUrl" :src="imagePreviewUrl" alt="通知图片模板预览" />
            <a-empty v-else description="上传背景图后显示图片预览" />
            <div v-if="previewLoading" class="preview-loading" aria-label="正在更新图片预览">
              <a-spin size="small" />
            </div>
          </div>
          <a-alert v-if="previewError" type="error" show-icon :message="previewError" class="template-alert" />
        </div>
        <div class="sample-panel">
          <div class="preview-title">预览参数</div>
          <div class="sample-list">
            <div><span>时间</span><strong>{{ previewContext.time || '暂无' }}</strong></div>
            <div><span>日志</span><strong>{{ previewContext.log || '暂无' }}</strong></div>
            <div><span>配置组</span><strong>{{ previewContext.group || '暂无' }}</strong></div>
            <div><span>正在运行路线</span><strong>{{ previewContext.route || '暂无' }}</strong></div>
            <div><span>正在运行 JS 脚本</span><strong>{{ previewContext.jsScript || '暂无' }}</strong></div>
            <!-- 脚本进度直接展示后端日志状态，与模板变量使用同一份数据。 -->
            <div><span>脚本进度</span><strong>{{ previewContext.jsProgress || '暂无' }}</strong></div>
            <div><span>预计结束时间</span><strong>{{ previewContext.expectedToEnd || '暂无' }}</strong></div>
            <div><span>进度条</span><strong>{{ previewContext.progress || '⬜⬜⬜⬜⬜⬜⬜⬜⬜⬜ 0%' }}</strong></div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import DOMPurify from 'dompurify'
import { marked } from 'marked'
import { message } from 'ant-design-vue'
import { CloudUploadOutlined } from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'

// 组件只通过 v-model 更新模板对象，避免直接修改父组件的嵌套状态。
const props = defineProps({
  modelValue: {
    type: Object,
    default: () => ({})
  }
})
const emit = defineEmits(['update:modelValue'])

// 提供旧配置缺少模板字段时的安全默认值。
const defaultTemplate = {
  Enabled: false,
  Type: 'text',
  Markdown: '',
  BackgroundImage: '',
  TextColor: '#FFFFFF',
  FontSize: 0,
  TextPosition: 'top-left',
  TextOffsetX: 0,
  TextOffsetY: 0
}
const template = computed(() => ({ ...defaultTemplate, ...(props.modelValue || {}) }))
const editorRef = ref(null)
const uploading = ref(false)
const previewLoading = ref(false)
const previewError = ref('')
const previewContext = ref({})
const imagePreviewUrl = ref('')
const palette = ref([])
let previewTimer = 0
let previewRequestID = 0
let previewAbortController = null
let contextRefreshTimer = 0

// 变量名称与后端模板替换规则保持一致，按钮负责把占位符插入编辑器光标位置。
// 九宫格位置使用直观图标展示，偏移量再用于精细调整。
const positionOptions = [
  { value: 'top-left', label: '左上', icon: '↖' },
  { value: 'top-center', label: '上中', icon: '↑' },
  { value: 'top-right', label: '右上', icon: '↗' },
  { value: 'center-left', label: '左中', icon: '←' },
  { value: 'center', label: '居中', icon: '•' },
  { value: 'center-right', label: '右中', icon: '→' },
  { value: 'bottom-left', label: '左下', icon: '↙' },
  { value: 'bottom-center', label: '下中', icon: '↓' },
  { value: 'bottom-right', label: '右下', icon: '↘' }
]

const variableItems = [
  { label: '时间', value: '{{时间}}' },
  { label: '日志', value: '{{日志}}' },
  { label: '配置组', value: '{{配置组}}' },
  { label: '正在运行路线', value: '{{正在运行路线}}' },
  { label: '正在运行 JS 脚本', value: '{{正在运行js脚本}}' },
  // 脚本进度沿用运行状态字段名，插入后可被前后端共同识别。
  { label: '脚本进度', value: '{{jsProgress}}' },
  { label: '预计结束时间', value: '{{ExpectedToEnd}}' },
  { label: '进度条', value: '{{进度条}}' }
]
const knownVariables = new Set(variableItems.map(item => item.value))

// 统一发送更新事件，保证字段名与 Go 配置结构保持一致。
const updateField = (field, value) => {
  emit('update:modelValue', { ...template.value, [field]: value })
}

// 将占位符插入文本框当前选区，并恢复光标位置方便连续编辑。
const insertVariable = async value => {
  const element = editorRef.value?.resizableTextArea?.textArea || editorRef.value?.$el?.querySelector('textarea')
  const source = String(template.value.Markdown || '')
  const start = element?.selectionStart ?? source.length
  const end = element?.selectionEnd ?? start
  updateField('Markdown', `${source.slice(0, start)}${value}${source.slice(end)}`)
  await nextTick()
  if (element) {
    const cursor = start + value.length
    element.focus()
    element.setSelectionRange(cursor, cursor)
  }
}

// 使用前端 Markdown 渲染器展示文字模板，并过滤 HTML 防止预览注入。
const previewMarkdown = computed(() => {
  const context = previewContext.value || {}
  const replacements = {
    '{{时间}}': context.time || '暂无',
    '{{日志}}': context.log || '暂无',
    '{{配置组}}': context.group || '暂无',
    '{{正在运行路线}}': context.route || '暂无',
    '{{正在运行js脚本}}': context.jsScript || '暂无',
    // 保留脚本进度原文，由后端统一处理缺失值。
    '{{jsProgress}}': context.jsProgress || '暂无',
    '{{ExpectedToEnd}}': context.expectedToEnd || '暂无',
    '{{进度条}}': context.progress || '⬜⬜⬜⬜⬜⬜⬜⬜⬜⬜ 0%'
  }
  const rendered = Object.entries(replacements).reduce((result, [key, value]) => result.split(key).join(value), String(template.value.Markdown || ''))
  // 将 QQBot 的双下划线语法映射成预览可见的下划线加粗效果。
  return rendered.replace(/__([^_\n]+?)__/g, '<u><strong>$1</strong></u>')
})
const textPreviewHtml = computed(() => DOMPurify.sanitize(marked.parse(previewMarkdown.value || '请输入 Markdown 模板')))

// 找出模板中未定义的占位符，帮助用户在编辑阶段及时发现拼写问题。
const unknownVariables = computed(() => {
  const matches = String(template.value.Markdown || '').match(/{{[^{}]+}}/g) || []
  return [...new Set(matches.filter(value => !knownVariables.has(value)))]
})

// 根据当前路径生成同源背景图地址。
const backgroundUrl = computed(() => {
  const path = String(template.value.BackgroundImage || '')
  if (!path) return ''
  return path.startsWith('/') ? path : `/${path}`
})

// 验证保存前的模板输入，避免后端预览和实际发送才发现限制错误。
const validate = () => {
  if (!template.value.Enabled) return true
  const markdown = String(template.value.Markdown || '')
  if (new TextEncoder().encode(markdown).length > 64 * 1024) {
    message.error('Markdown 模板不能超过 64 KiB')
    return false
  }
  if (markdown.split('\n').length > 1000) {
    message.error('Markdown 模板不能超过 1000 行')
    return false
  }
  if (!markdown.trim()) return true
  if (!['text', 'image'].includes(String(template.value.Type || 'text').toLowerCase())) {
    message.error('模板类型无效')
    return false
  }
  if (template.value.Type === 'image' && !template.value.BackgroundImage) {
    message.error('图片模板需要先上传背景图')
    return false
  }
  const fontSize = Number(template.value.FontSize) || 0
  if (fontSize !== 0 && (fontSize < 10 || fontSize > 72)) {
    message.error('图片模板字号必须在 10 到 72 之间')
    return false
  }
  if (template.value.TextColor && !/^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/iu.test(String(template.value.TextColor).trim())) {
    message.error('文字颜色必须是三位或六位十六进制颜色')
    return false
  }
  if (template.value.TextPosition && !positionOptions.some(item => item.value === template.value.TextPosition)) {
    message.error('图片模板文字位置无效')
    return false
  }
  return true
}

// 清理背景图引用，释放预览请求的旧结果。
const removeBackgroundImage = () => {
  updateField('BackgroundImage', '')
  palette.value = []
  previewRequestID += 1
  if (previewAbortController) previewAbortController.abort()
  if (imagePreviewUrl.value) {
    URL.revokeObjectURL(imagePreviewUrl.value)
    imagePreviewUrl.value = ''
  }
}

// 恢复模板默认值，保留关闭状态以避免误启用通知模板。
const resetTemplate = () => {
  emit('update:modelValue', { ...defaultTemplate })
  palette.value = []
  previewError.value = ''
}

// 上传背景图后保存服务端路径，并立即提取本地图片代表色。
const handleBackgroundUpload = async file => {
  if (!file.type.startsWith('image/')) {
    message.error('请选择图片文件')
    return false
  }
  if (file.size > 10 * 1024 * 1024) {
    message.error('背景图片不能超过 10MB')
    return false
  }
  uploading.value = true
  try {
    const response = await apiMethods.uploadNoticeTemplateBackground(file)
    const path = response?.data?.path || response?.path || ''
    if (!path) throw new Error('服务端没有返回背景图路径')
    updateField('BackgroundImage', path)
    const localObjectURL = URL.createObjectURL(file)
    try {
      await extractPalette(localObjectURL)
    } finally {
      URL.revokeObjectURL(localObjectURL)
    }
    message.success('背景图上传成功')
  } catch (error) {
    message.error(`背景图上传失败：${error?.message || '未知错误'}`)
  } finally {
    uploading.value = false
  }
  return false
}

// 手动颜色输入同时更新颜色选择器和文本颜色字段。
const handleTextColorInput = event => updateField('TextColor', event.target.value)

// 从图片中按网格采样并量化颜色，生成可点击的代表色面板。
const extractPalette = source => new Promise(resolve => {
  const image = new Image()
  image.onload = () => {
    const canvas = document.createElement('canvas')
    const width = Math.min(image.naturalWidth || image.width, 160)
    const height = Math.min(image.naturalHeight || image.height, 160)
    canvas.width = width
    canvas.height = height
    const context = canvas.getContext('2d', { willReadFrequently: true })
    if (!context) return resolve()
    context.drawImage(image, 0, 0, width, height)
    const pixels = context.getImageData(0, 0, width, height).data
    const counts = new Map()
    for (let index = 0; index < pixels.length; index += 16) {
      const alpha = pixels[index + 3]
      if (alpha < 180) continue
      const red = Math.round(pixels[index] / 32) * 32
      const green = Math.round(pixels[index + 1] / 32) * 32
      const blue = Math.round(pixels[index + 2] / 32) * 32
      const key = [Math.min(red, 255), Math.min(green, 255), Math.min(blue, 255)].join(',')
      counts.set(key, (counts.get(key) || 0) + 1)
    }
    palette.value = [...counts.entries()]
      .sort((left, right) => right[1] - left[1])
      .slice(0, 8)
      .map(([key]) => `#${key.split(',').map(value => Number(value).toString(16).padStart(2, '0')).join('').toUpperCase()}`)
    resolve()
  }
  image.onerror = () => resolve()
  image.src = source
})

// 已保存背景图首次加载时也提取颜色，保证重新打开页面仍有颜色建议。
const handleBackgroundImageLoad = () => {
  if (backgroundUrl.value) extractPalette(backgroundUrl.value)
}

// 调用服务端生成图片预览，使用递增请求编号丢弃过期响应。
const requestImagePreview = async () => {
  previewRequestID += 1
  const requestID = previewRequestID
  if (previewAbortController) previewAbortController.abort()
  if (template.value.Type !== 'image' || !template.value.BackgroundImage || !template.value.Markdown) {
    previewLoading.value = false
    previewError.value = ''
    if (imagePreviewUrl.value) {
      URL.revokeObjectURL(imagePreviewUrl.value)
      imagePreviewUrl.value = ''
    }
    return
  }
  previewAbortController = new AbortController()
  previewLoading.value = true
  previewError.value = ''
  try {
    const response = await apiMethods.previewNoticeTemplate({
      template: template.value,
      log: previewContext.value.log || '这是一条示例通知日志'
    }, previewAbortController.signal)
    if (requestID !== previewRequestID) return
    const nextPreviewURL = URL.createObjectURL(response)
    if (imagePreviewUrl.value) URL.revokeObjectURL(imagePreviewUrl.value)
    imagePreviewUrl.value = nextPreviewURL
  } catch (error) {
    if (requestID !== previewRequestID || error?.code === 'ERR_CANCELED' || error?.name === 'CanceledError') return
    // 保留上一张成功预览，只提示这次生成失败。
    previewError.value = error?.message || error?.error || '图片预览生成失败'
  } finally {
    if (requestID === previewRequestID) previewLoading.value = false
  }
}

// 输入变化后延迟生成图片，避免连续输入时频繁请求服务端。
const scheduleImagePreview = () => {
  window.clearTimeout(previewTimer)
  previewTimer = window.setTimeout(requestImagePreview, 250)
}

// 读取服务端当前状态，用于预览参数和变量说明。
const loadPreviewContext = async () => {
  try {
    const response = await apiMethods.getNoticeTemplateContext()
    previewContext.value = response?.data || {}
    // 只有脚本进度变量的图片模板也需要随运行状态定时刷新。
    if (/\{\{(?:时间|日志|配置组|正在运行路线|正在运行js脚本|jsProgress|ExpectedToEnd|进度条)\}\}/u.test(String(template.value.Markdown || ''))) {
      scheduleImagePreview()
    }
  } catch (error) {
    previewError.value = error?.message || '无法读取通知预览参数'
  }
}

// 监听模板变化，保持文字预览同步并触发图片预览。
watch(() => JSON.stringify(template.value), scheduleImagePreview)

onMounted(async () => {
  await loadPreviewContext()
  if (backgroundUrl.value) await extractPalette(backgroundUrl.value)
  contextRefreshTimer = window.setInterval(loadPreviewContext, 5000)
  scheduleImagePreview()
})

defineExpose({ validate })

onBeforeUnmount(() => {
  window.clearTimeout(previewTimer)
  window.clearInterval(contextRefreshTimer)
  if (previewAbortController) previewAbortController.abort()
  if (imagePreviewUrl.value) URL.revokeObjectURL(imagePreviewUrl.value)
})
</script>

<style scoped>
/* 编辑器整体采用分区布局，让配置、预览和状态提示保持清晰。 */
.notice-template-editor { margin-top: 18px; padding: 18px; border: 1px solid #f0d4e2; border-radius: 14px; background: linear-gradient(135deg, #fffaff, #fff); }
/* 标题区域把模板开关固定在右侧，方便快速启停。 */
.editor-heading { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; }
/* 编辑器标题使用较小层级，避免压过通知渠道配置。 */
.editor-heading h3 { margin: 0; color: #9b315f; font-size: 18px; }
/* 帮助文字说明模板关闭后的兼容行为。 */
.editor-heading p { margin: 5px 0 0; color: #8a6a78; font-size: 12px; }
/* 启用后内容使用垂直间距分隔各类控件。 */
.editor-body { display: flex; flex-direction: column; gap: 12px; margin-top: 16px; }
/* 变量按钮面板允许在窄屏自动换行。 */
.variable-panel { display: flex; align-items: center; flex-wrap: wrap; gap: 7px; }
/* 变量面板标签使用浅色，减少视觉干扰。 */
.variable-label, .option-label { color: #7c5264; font-size: 12px; font-weight: 600; }
/* Markdown 编辑区使用等宽字体，便于观察占位符和标记。 */
.template-textarea :deep(textarea) { min-height: 180px; font-family: Consolas, 'Microsoft YaHei', monospace; line-height: 1.7; }
/* 工具栏让恢复默认操作和 Markdown 帮助保持同一行。 */
.template-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
/* 语法提示与占位符警告使用紧凑间距。 */
.template-help { color: #8a6a78; font-size: 12px; line-height: 1.6; }
/* 图片选项区用浅色边框区分文字模板配置。 */
.image-options { display: flex; flex-direction: column; gap: 12px; padding: 14px; border: 1px dashed #e6b5ca; border-radius: 10px; background: rgba(255, 248, 252, .8); }
/* 上传和颜色控件在宽屏并排，在窄屏自动堆叠。 */
.image-upload-row { display: flex; flex-wrap: wrap; align-items: flex-start; gap: 28px; }
/* 上传和移除按钮保持紧凑并允许窄屏换行。 */
.upload-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
/* 背景路径允许换行，避免长 UUID 撑破布局。 */
.background-path { display: block; max-width: 360px; margin-top: 8px; color: #987384; font-size: 11px; overflow-wrap: anywhere; }
/* 字号控件保持和颜色控件相同的紧凑布局。 */
.font-size-input-row { display: flex; align-items: center; gap: 8px; margin-top: 5px; color: #987384; font-size: 11px; }
/* 字号输入限制在合理宽度，避免撑破图片选项区。 */
.font-size-input-row :deep(.ant-input-number) { width: 104px; }
/* 颜色输入区域让原生选择器和十六进制输入保持同一行。 */
.color-input-row { display: flex; align-items: center; gap: 8px; margin-top: 5px; }
/* 原生颜色选择器保留明显点击区域。 */
.color-input-row input[type='color'] { width: 38px; height: 32px; padding: 2px; border: 1px solid #d9b7c6; border-radius: 6px; background: #fff; cursor: pointer; }
/* 调色板使用圆形色块表示自动提取的代表色。 */
.palette-row { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
/* 颜色色块带边框，方便浅色文字颜色被识别。 */
.palette-color { width: 28px; height: 28px; border: 2px solid #fff; border-radius: 50%; box-shadow: 0 0 0 1px #d8c1cc; cursor: pointer; }
/* 九宫格按钮帮助用户快速选择文字锚点。 */
.position-control { display: flex; flex-direction: column; gap: 8px; }
/* 九宫格使用三列布局，按钮大小保持一致。 */
.position-grid { display: grid; grid-template-columns: repeat(3, 34px); gap: 5px; }
/* 位置按钮使用浅色边框表示可选状态。 */
.position-button { width: 34px; height: 30px; border: 1px solid #dfc0cf; border-radius: 6px; color: #8b5970; background: #fff; cursor: pointer; }
/* 当前选中的位置使用主题色突出显示。 */
.position-button.active { border-color: #b9366d; color: #fff; background: #b9366d; }
/* X/Y 偏移控件允许用户对九宫格位置进行微调。 */
.offset-row { display: flex; align-items: center; flex-wrap: wrap; gap: 7px; color: #7c5264; font-size: 12px; }
/* 偏移输入保持紧凑，避免占用预览区宽度。 */
.offset-row :deep(.ant-input-number) { width: 92px; }
/* 背景图预览限制高度，避免编辑页被超大图片撑开。 */
.background-preview img { display: block; max-width: 100%; max-height: 180px; border-radius: 8px; object-fit: contain; }
/* 预览区和参数区在宽屏分成两列。 */
.preview-grid { display: grid; grid-template-columns: minmax(0, 1.4fr) minmax(220px, .6fr); gap: 12px; }
/* 预览卡片统一使用浅色边框和内边距。 */
.preview-panel, .sample-panel { min-height: 180px; padding: 14px; border: 1px solid #f0dce5; border-radius: 10px; background: #fff; }
/* 预览标题与内容保持明确层级。 */
.preview-title { margin-bottom: 10px; color: #9b315f; font-size: 13px; font-weight: 700; }
/* Markdown 预览复用项目的基础排版，并限制溢出。 */
.markdown-preview { min-height: 130px; padding: 12px 16px; overflow: auto; color: #4a2737; background: #fff8fc; border-radius: 8px; }
/* 图片预览保留旧图，加载中的新图使用角标叠加，避免刷新闪烁。 */
.image-preview { position: relative; }
/* 预览加载角标固定在右上角，不遮挡主要内容。 */
.preview-loading { position: absolute; top: 8px; right: 8px; display: flex; align-items: center; justify-content: center; width: 28px; height: 28px; border-radius: 50%; background: rgba(255, 255, 255, .85); box-shadow: 0 2px 8px rgba(80, 40, 60, .16); }
/* 图片预览保持背景比例并居中显示。 */
.image-preview { display: flex; min-height: 130px; align-items: center; justify-content: center; overflow: hidden; border-radius: 8px; background: #fff8fc; }
/* 服务端返回的图片预览适配容器宽度。 */
.image-preview img { display: block; max-width: 100%; max-height: 420px; object-fit: contain; }
/* 示例参数使用标签和值两列展示。 */
.sample-list { display: flex; flex-direction: column; gap: 9px; }
/* 每个示例参数保持对齐并允许长内容换行。 */
.sample-list div { display: grid; grid-template-columns: 96px minmax(0, 1fr); gap: 8px; color: #9a7a88; font-size: 12px; }
/* 示例值使用深色并允许换行。 */
.sample-list strong { color: #573746; font-weight: 600; overflow-wrap: anywhere; }
/* 错误提示在编辑器内保持紧凑。 */
.template-alert { margin-top: 2px; }
/* 窄屏将预览和参数改为上下排列。 */
@media (max-width: 760px) { .preview-grid { grid-template-columns: minmax(0, 1fr); } .notice-template-editor { padding: 14px; } }
</style>

<style>
/* 望月暗黑：通知编辑器使用半透明玻璃面板，预览和参数区域保留层次。 */
html[data-theme="dark"] .notice-template-editor {
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  color: var(--abgi-text, #e3e9f6);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .notice-template-editor :is(.image-options, .preview-panel, .sample-panel) { background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); }
html[data-theme="dark"] .notice-template-editor :is(.editor-heading h3, .preview-title, .sample-list strong) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .notice-template-editor :is(.editor-heading p, .variable-label, .option-label, .template-help, .background-path, .font-size-input-row, .offset-row, .sample-list div) { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .notice-template-editor :is(.markdown-preview, .image-preview) { background: var(--abgi-field, rgba(15, 22, 40, 0.75)); color: var(--abgi-text, #e3e9f6); box-shadow: none; }
html[data-theme="dark"] .notice-template-editor .preview-loading { background: var(--abgi-surface-solid, #1b2540); color: var(--abgi-text, #e3e9f6); box-shadow: var(--abgi-shadow); }
/* 望月暗黑：颜色控件保留用户选择的色块，仅调整边框、字段底色和定位选中态。 */
html[data-theme="dark"] .notice-template-editor .color-input-row input[type='color'] { background: var(--abgi-field, rgba(15, 22, 40, 0.75)); border-color: var(--abgi-field-border, #3a4f7e); }
html[data-theme="dark"] .notice-template-editor .palette-color { border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); box-shadow: 0 0 0 1px var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .notice-template-editor .position-button { background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .notice-template-editor .position-button:hover { background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)); border-color: var(--abgi-accent, #1668dc); color: var(--abgi-accent-text, #7fb2ff); }
html[data-theme="dark"] .notice-template-editor .position-button.active { background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); border-color: var(--abgi-accent, #1668dc); color: var(--abgi-accent-text, #7fb2ff); }
/* 望月暗黑：动态 Markdown 文字和分隔线使用统一变量，链接采用蓝色强调。 */
html[data-theme="dark"] .notice-template-editor .markdown-preview :is(h1, h2, h3, h4, h5, h6, strong, th, td) { color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)); }
html[data-theme="dark"] .notice-template-editor .markdown-preview :is(pre, code, blockquote) { background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); }
html[data-theme="dark"] .notice-template-editor .markdown-preview a { color: var(--abgi-accent-text, #7fb2ff); }
/* 望月暗黑：输入字段、普通按钮和单选选中态分别使用字段底、次级底与蓝色强调。 */
html[data-theme="dark"] .notice-template-editor :is(.ant-input, .ant-input-number) { background: var(--abgi-field, rgba(15, 22, 40, 0.75)); border-color: var(--abgi-field-border, #3a4f7e); color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .notice-template-editor :is(.ant-btn-default, .ant-radio-button-wrapper) { background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .notice-template-editor .ant-input::placeholder,
html[data-theme="dark"] .notice-template-editor .ant-input-number-input::placeholder { color: var(--abgi-text-muted, #6f81a8) !important; }
html[data-theme="dark"] .notice-template-editor .ant-input-number-input { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .notice-template-editor .ant-radio-button-wrapper-checked { background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); border-color: var(--abgi-accent, #1668dc); color: var(--abgi-accent-text, #7fb2ff); }
</style>
