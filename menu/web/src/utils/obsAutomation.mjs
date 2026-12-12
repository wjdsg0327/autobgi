// 将数据库中的字符串参数安全解析为对象；旧数据或非法 JSON 返回空对象，避免页面崩溃。
export function parseOBSActionData(data) {
  try {
    const value = JSON.parse(String(data || ''))
    return value && typeof value === 'object' && !Array.isArray(value) ? value : {}
  } catch (error) {
    return {}
  }
}

// 更新单个表单字段时保留同一动作中的其他结构化参数。
export function serializeOBSActionData(data, patch) {
  return JSON.stringify({ ...parseOBSActionData(data), ...patch })
}

// 在提交前校验 OBS 动作的必填字段，后端仍会执行同样的最终校验。
export function validateOBSActionData(kind, data) {
  const value = String(data || '').trim()
  if (['obs_create_chapter', 'obs_set_program_scene', '添加obs章节', '切换obs场景', '保存obs来源截图'].includes(kind) && !value) {
    return '需要填写 OBS 参数'
  }
  if (kind === 'obs_save_source_screenshot' && !value) return '需要选择 OBS 来源'

  if (['obs_set_scene_item_enabled', '设置obs来源显隐'].includes(kind)) {
    const payload = parseOBSActionData(value)
    if (!payload.sceneName || !Number(payload.sceneItemId)) return '需要选择场景和来源'
  }
  if (['obs_set_input_mute', '设置obs输入静音'].includes(kind)) {
    const payload = parseOBSActionData(value)
    if (!payload.inputName || typeof payload.muted !== 'boolean') return '需要选择音频输入和静音状态'
  }
  if (['obs_set_input_volume', '设置obs输入音量'].includes(kind)) {
    const payload = parseOBSActionData(value)
    const volume = Number(payload.volumePercent)
    if (!payload.inputName || !Number.isFinite(volume) || volume < 0 || volume > 100) return '需要选择音频输入，音量必须在 0-100 之间'
  }
  return ''
}
