import { computed, onBeforeUnmount, onMounted, reactive, ref, unref, watch } from 'vue' // 使用响应式状态和组件生命周期管理屏幕视口。

export const useScreenViewport = ({ viewportRef, frameSize, hasFrame }) => { // 为屏幕图片和画布提供共用的缩放与拖动行为。
  const zoomScale = ref(1) // 默认按视口大小完整展示画面。
  const pan = reactive({ x: 0, y: 0 }) // 记录画面中心相对于视口中心的偏移。
  const viewportSize = reactive({ width: 0, height: 0 }) // 保存当前可见区域的实际尺寸。
  const pointers = new Map() // 保存至多两个正在操作画面的触点。
  let gesture = null // 保存本轮手势开始时的中心、距离和画面位置。
  let resizeObserver = null // 在支持的浏览器中监听视口尺寸变化。
  const clamp = (value, minimum, maximum) => Math.min(maximum, Math.max(minimum, value)) // 将数值限制在允许的范围内。
  const transformStyle = computed(() => ({ // 将图片和画布放在同一个铺满视口的变换层中。
    transform: `translate(${pan.x}px, ${pan.y}px) scale(${zoomScale.value})`, // 先围绕中心缩放，再按视口像素平移。
    transformOrigin: 'center center' // 让缩放坐标与画面居中的布局保持一致。
  })) // 完成画面层样式计算。

  const clampPan = () => { // 根据实际等比例完整显示后的图片尺寸限制拖动边界。
    const size = unref(frameSize) // 兼容直接响应式尺寸与尺寸引用。
    const width = Number(size?.width) // 读取原始画面的宽度。
    const height = Number(size?.height) // 读取原始画面的高度。
    const validFrame = Number.isFinite(width) && width > 0 && Number.isFinite(height) && height > 0 // 尚无有效尺寸时保持画面居中。
    const fitScale = validFrame ? Math.min(viewportSize.width / width, viewportSize.height / height) : 0 // 计算与等比例完整显示相同的基础缩放。
    const limitX = validFrame ? Math.max(0, (width * fitScale * zoomScale.value - viewportSize.width) / 2) : 0 // 仅当真实图片宽度超出视口时允许横向移动。
    const limitY = validFrame ? Math.max(0, (height * fitScale * zoomScale.value - viewportSize.height) / 2) : 0 // 仅当真实图片高度超出视口时允许纵向移动。
    pan.x = clamp(pan.x, -limitX, limitX) // 防止横向拖出图片边缘并留下额外空白。
    pan.y = clamp(pan.y, -limitY, limitY) // 防止纵向拖出图片边缘并留下额外空白。
  } // 完成画面边界限制。

  const pointerPosition = (pointer) => { // 将浏览器坐标转换为以视口中心为原点的坐标。
    const bounds = unref(viewportRef)?.getBoundingClientRect() // 每次读取位置，兼容页面滚动和全屏切换。
    return { x: pointer.x - (bounds?.left || 0) - viewportSize.width / 2, y: pointer.y - (bounds?.top || 0) - viewportSize.height / 2 } // 使用与画面变换相同的中心坐标系。
  } // 完成触点坐标转换。

  const readGesturePoints = () => { // 取得当前触点的中心和双指距离。
    const points = [...pointers.values()].map(pointerPosition) // 按触点进入顺序读取至多两个有效位置。
    if (points.length === 0) return null // 没有触点时不创建手势状态。
    const first = points[0] // 取得单指拖动或双指操作中的第一个触点。
    const second = points[1] || first // 单指时复用同一点，简化中心计算。
    return { x: (first.x + second.x) / 2, y: (first.y + second.y) / 2, distance: Math.max(1, Math.hypot(second.x - first.x, second.y - first.y)), count: points.length } // 避免双指重合时出现除零。
  } // 完成当前手势几何信息读取。

  const rebaseGesture = () => { // 触点数量或视口改变时以当前画面重新建立手势基准。
    const points = readGesturePoints() // 获取当前仍存在的触点位置。
    gesture = points ? { ...points, zoom: zoomScale.value, panX: pan.x, panY: pan.y } : null // 防止双指切换单指时画面跳动。
  } // 完成手势基准更新。

  const updateViewport = () => { // 在挂载、尺寸变化和手势开始时更新视口几何信息。
    const bounds = unref(viewportRef)?.getBoundingClientRect() // 使用真实视口尺寸计算图片显示范围。
    viewportSize.width = Math.max(0, bounds?.width || 0) // 隐藏或移除的视口不保留旧宽度。
    viewportSize.height = Math.max(0, bounds?.height || 0) // 隐藏或移除的视口不保留旧高度。
    clampPan() // 屏幕旋转、全屏切换或画面尺寸变化后重新约束位置。
    rebaseGesture() // 尺寸变化后让仍在进行的拖动从当前位置继续。
  } // 完成视口更新。

  const releasePointer = (pointerId, pointer) => { // 安全释放由视口捕获的触点。
    try { // 浏览器可能已经在取消事件中自动释放捕获。
      if (pointer.element?.hasPointerCapture?.(pointerId)) pointer.element.releasePointerCapture(pointerId) // 只释放仍属于当前元素的捕获。
    } catch { // 元素移除或浏览器提前释放时允许清理继续完成。
      return // 捕获已经失效，不再执行额外操作。
    } // 完成浏览器捕获释放保护。
  } // 完成单个触点释放。

  const stopGestures = () => { // 页面退出或连接停止时清理触点，但保留用户当前缩放。
    const captured = [...pointers.entries()] // 先保留待释放的元素和触点信息。
    pointers.clear() // 先清空记录，避免释放捕获触发的事件递归处理旧触点。
    gesture = null // 停止沿用已经结束的拖动或缩放基准。
    for (const [pointerId, pointer] of captured) releasePointer(pointerId, pointer) // 释放每个仍有效的浏览器捕获。
  } // 完成所有手势清理。

  const fitImage = () => { // 恢复完整显示画面的初始视图。
    stopGestures() // 重置视图时终止旧手势，避免下一次移动恢复旧偏移。
    zoomScale.value = 1 // 回到等比例完整显示时的一倍缩放。
    pan.x = 0 // 将画面水平居中。
    pan.y = 0 // 将画面垂直居中。
    updateViewport() // 使用当前尺寸刷新边界信息。
  } // 完成适应窗口操作。

  const handleWheel = (event) => { // 使用鼠标滚轮围绕指针位置缩放画面。
    if (!unref(hasFrame) || !unref(viewportRef)) return // 尚无画面时不拦截页面原有行为。
    event.preventDefault() // 已有画面时由视口处理滚轮，避免页面同时滚动。
    updateViewport() // 在计算锚点前同步当前视口的大小。
    const delta = event.deltaY * (event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? viewportSize.height : 1) // 将按行和按页滚动转换为近似像素距离。
    if (!Number.isFinite(delta)) return // 忽略不完整的滚轮事件，避免产生无效变换。
    const nextZoom = clamp(zoomScale.value * Math.exp(-delta * 0.002), 1, 6) // 将缩放范围限制为一倍至六倍。
    const anchor = pointerPosition({ x: event.clientX, y: event.clientY }) // 使用指针下的画面位置作为缩放锚点。
    const ratio = nextZoom / zoomScale.value // 计算相对于当前视图的缩放比例。
    pan.x = anchor.x - (anchor.x - pan.x) * ratio // 缩放后尽量保持指针下的横向内容不变。
    pan.y = anchor.y - (anchor.y - pan.y) * ratio // 缩放后尽量保持指针下的纵向内容不变。
    zoomScale.value = nextZoom // 应用限制后的缩放倍数。
    clampPan() // 接近边缘时优先保证图片覆盖可拖动区域。
    rebaseGesture() // 兼容按住鼠标拖动期间同时使用滚轮。
  } // 完成滚轮缩放。

  const handlePointerDown = (event) => { // 开始单指拖动或双指缩放。
    if (!unref(hasFrame) || !unref(viewportRef) || (event.button !== undefined && event.button !== 0)) return // 仅接收有画面时的触摸或鼠标主键。
    if (pointers.has(event.pointerId) || pointers.size >= 2) return // 忽略重复触点和双指之外的额外触点。
    event.preventDefault() // 阻止浏览器拖动图片或选中文本。
    updateViewport() // 在新增触点前同步视口和已有手势。
    const element = unref(viewportRef) // 始终由视口捕获触点，不改变兄弟控件的事件行为。
    pointers.set(event.pointerId, { x: event.clientX, y: event.clientY, element }) // 保存触点位置和负责捕获的元素。
    try { // 捕获可能因触点已经取消而失败。
      element.setPointerCapture?.(event.pointerId) // 拖动离开视口后仍接收移动和结束事件。
    } catch { // 捕获失败时立即清理该触点，避免遗留无法结束的手势。
      pointers.delete(event.pointerId) // 不保留未能捕获的触点。
    } // 完成触点捕获保护。
    rebaseGesture() // 根据当前单指或双指状态重新确定操作基准。
  } // 完成手势开始处理。

  const handlePointerMove = (event) => { // 根据触点移动更新平移和双指缩放。
    if (!unref(hasFrame)) { // 连接中断后不允许遗留触点继续移动画面。
      stopGestures() // 清理已经失去画面的操作状态。
      return // 等待重新收到画面后开始新手势。
    } // 完成画面有效性检查。
    const pointer = pointers.get(event.pointerId) // 只处理由当前视口接收的触点。
    if (!pointer || !gesture) return // 忽略控件事件以及已经结束的手势。
    event.preventDefault() // 手势进行时阻止页面原生拖动和滚动。
    pointer.x = event.clientX // 更新触点的最新横坐标。
    pointer.y = event.clientY // 更新触点的最新纵坐标。
    const points = readGesturePoints() // 计算当前单指位置或双指中心和距离。
    if (points.count === 2) { // 双指操作同时支持中心移动和距离缩放。
      const nextZoom = clamp(gesture.zoom * points.distance / gesture.distance, 1, 6) // 根据初始双指距离计算有限范围内的缩放。
      const ratio = nextZoom / gesture.zoom // 将当前缩放换算为相对于手势开始时的比例。
      pan.x = points.x - (gesture.x - gesture.panX) * ratio // 保持双指中心下的内容跟随横向移动。
      pan.y = points.y - (gesture.y - gesture.panY) * ratio // 保持双指中心下的内容跟随纵向移动。
      zoomScale.value = nextZoom // 应用双指缩放的当前倍数。
    } else if (zoomScale.value > 1) { // 单指仅在画面放大后执行拖动。
      pan.x = gesture.panX + points.x - gesture.x // 将横向拖动距离叠加到手势起始位置。
      pan.y = gesture.panY + points.y - gesture.y // 将纵向拖动距离叠加到手势起始位置。
    } // 完成当前手势的画面位置计算。
    clampPan() // 保证拖动和缩放之后真实图片仍位于合法边界内。
  } // 完成手势移动处理。

  const handlePointerUp = (event) => { // 共用处理触点抬起、取消和捕获丢失事件。
    const pointer = pointers.get(event.pointerId) // 找到需要结束的触点及其捕获元素。
    if (!pointer) return // 重复结束或捕获释放产生的迟到事件无需处理。
    pointers.delete(event.pointerId) // 先使当前触点失效，避免释放捕获引起重复处理。
    releasePointer(event.pointerId, pointer) // 安全解除当前触点的浏览器捕获。
    rebaseGesture() // 双指结束一指后允许剩余手指平滑继续拖动。
  } // 完成手势结束处理。

  watch(() => [unref(frameSize)?.width, unref(frameSize)?.height], updateViewport, { flush: 'post' }) // 分辨率变化后按新的真实图片比例重新限制边界。
  watch(() => Boolean(unref(hasFrame)), (ready) => { // 画面失效时停止所有正在进行的操作。
    if (!ready) stopGestures() // 保留缩放位置，等待新的画面恢复显示。
  }) // 完成画面有效性监听。

  onMounted(() => { // 在真实视口挂载后开始监听大小变化。
    updateViewport() // 初始化等比例显示和拖动边界所需的尺寸。
    if (typeof ResizeObserver !== 'undefined') { // 优先响应容器尺寸和全屏布局变化。
      resizeObserver = new ResizeObserver(updateViewport) // 为当前组件创建独立的尺寸监听器。
      if (unref(viewportRef)) resizeObserver.observe(unref(viewportRef)) // 仅观察承载图片的视口元素。
    } else { // 在旧浏览器中使用窗口尺寸事件兼容屏幕旋转。
      window.addEventListener('resize', updateViewport) // 缺少容器监听能力时仍更新窗口变化。
    } // 完成尺寸监听注册。
  }) // 完成组合函数挂载处理。

  onBeforeUnmount(() => { // 组件销毁时停止触点和尺寸监听。
    stopGestures() // 防止销毁后仍保留浏览器触点捕获。
    resizeObserver?.disconnect() // 解除视口尺寸监听，释放元素引用。
    resizeObserver = null // 清除尺寸监听器引用。
    window.removeEventListener('resize', updateViewport) // 安全移除可能注册的兼容监听器。
  }) // 完成组合函数销毁处理。

  return { transformStyle, zoomScale, fitImage, handleWheel, handlePointerDown, handlePointerMove, handlePointerUp, stopGestures, updateViewport } // 提供视口样式、状态和需要绑定的事件处理函数。
} // 完成屏幕视口组合函数。
