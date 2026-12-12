// 米游社相关页面统一脱敏展示角色 UID，仅保留末四位；请求仍使用原始身份。
export const maskRoleUID = uid => {
  const value = String(uid ?? '').trim()
  if (!value) return '-'
  return value.length > 4 ? '*'.repeat(value.length - 4) + value.slice(-4) : '*'.repeat(value.length)
}

// 后端提示可能包含当前角色 UID，展示提示时同样隐藏完整标识。
export const maskRoleMessage = (text, uid) => uid ? String(text || '').split(String(uid)).join(maskRoleUID(uid)) : text
