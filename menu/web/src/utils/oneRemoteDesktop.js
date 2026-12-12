export function oneRemoteDesktopWebSocketURL(profileId) {
  const token = localStorage.getItem('aBgiToken') || ''
  const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${protocol}//${location.host}/api/oneRemote/desktop/${encodeURIComponent(profileId)}/ws?token=${encodeURIComponent(token)}`
}

export function validDesktopSize(width, height) {
  return Number.isInteger(width) && Number.isInteger(height) &&
    width >= 320 && width <= 3840 && height >= 200 && height <= 2160
}

export function readDesktopRectangle(buffer, canvas) {
  const view = new DataView(buffer)
  if (view.byteLength <= 16 || view.getUint32(0) !== 0x41524631) throw new Error('画面帧头无效')
  const x = view.getUint16(4, true)
  const y = view.getUint16(6, true)
  const width = view.getUint16(8, true)
  const height = view.getUint16(10, true)
  if (!width || !height || x + width > canvas.width || y + height > canvas.height) {
    throw new Error('画面更新区域越界')
  }
  return { x, y, width, height, sequence: view.getUint32(12, true) }
}
