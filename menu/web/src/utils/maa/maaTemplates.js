import { appendQuickStep, createQuickStep, deserializePipeline } from './maaPipeline.js'

/** 内置模板仅包含用户可理解的步骤，不把底层 JSON 暴露给向导。 */
export const MAA_QUICK_TEMPLATES = [
  {
    id: 'text-login',
    name: '识别文字并输入',
    description: '找到指定文字，点击后输入内容。',
    steps: [
      { kind: 'text-click', label: '识别文字并点击' },
      { kind: 'input-text', label: '输入文本', inputText: '' }
    ]
  },
  {
    id: 'open-and-click',
    name: '启动应用并点击',
    description: '启动应用，等待界面出现后点击目标。',
    steps: [
      { kind: 'launch-app', label: '启动应用', package: '' },
      { kind: 'image-click', label: '识别图片并点击', template: '' }
    ]
  },
  {
    id: 'repeat-task',
    name: '重复执行',
    description: '点击目标并按指定次数重复执行。',
    steps: [
      { kind: 'image-click', label: '识别图片并点击', template: '' },
      { kind: 'loop', label: '重复执行', repeat: 2 }
    ]
  }
]

export const getMaaQuickTemplates = () => MAA_QUICK_TEMPLATES.map((template) => ({
  ...template,
  steps: template.steps.map((step) => ({ ...step }))
}))

/** 根据模板生成可编辑 Pipeline，步骤之间会自动连接。 */
export const expandMaaTemplate = (template, options = {}) => {
  const source = typeof template === 'string'
    ? MAA_QUICK_TEMPLATES.find((item) => item.id === template)
    : template
  const model = deserializePipeline({})
  if (!source) return model
  source.steps.forEach((step) => appendQuickStep(model, createQuickStep(step.kind, step)))
  if (options.entry) model.entry = options.entry
  model.templateId = source.id
  model.dirty = true
  return model
}
