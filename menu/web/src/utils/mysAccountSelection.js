// 统一规范身份字段，避免对象属性顺序或额外字段影响选择恢复和异步校验。
export const mysSelectionKey = (value) => value?.accountId && value?.uid && value?.region
  ? JSON.stringify([String(value.accountId), String(value.uid), String(value.region)])
  : ''

export const mysSelectionStorageKey = 'autobgi_mys_account_role'
export const mysAccountsChangedKey = 'autobgi_mys_accounts_changed'

// 账户修改后同时通知当前页面和其他标签页，消息仅包含更新时间。
export const notifyMysAccountsChanged = () => {
  window.dispatchEvent(new Event(mysAccountsChangedKey))
  try {
    localStorage.setItem(mysAccountsChangedKey, String(Date.now()))
  } catch {
    // 浏览器禁止持久化时仍允许当前页面继续管理账户。
  }
}
