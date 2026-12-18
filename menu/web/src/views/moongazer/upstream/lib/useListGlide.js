// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// Vue 版列表 FLIP：记录更新前布局，并独立处理增删、位移与容器高度。
import { onBeforeUnmount, onBeforeUpdate, onUpdated, shallowRef, toValue, watch } from 'vue'

const OUT_MS = 150
const IN = { duration: 240, delay: 100, fill: 'backwards' }
const RESIZE = { duration: 450, easing: 'cubic-bezier(.22,1,.36,1)' }

// 调用方把返回值绑定到相对定位的面板；拖拽过程中暂停动画以免叠加位移。
export function useListGlide(key, { disabled = false } = {}) {
  const panel = shallowRef(null)
  const animations = new Set()
  const ghosts = new Set()
  const moves = new Map()
  let before = null
  let lastHeight = null
  let heightAnimation = null
  let observer
  const media = globalThis.matchMedia?.('(prefers-reduced-motion: reduce)')
  const allowed = () => !media?.matches && !toValue(disabled) && typeof panel.value?.animate === 'function'
    && !panel.value.querySelector('[data-moved], [data-dragging]')

  // 使用布局偏移保存 FLIP 起点，保留屏幕坐标供删除项脱离文档流后原地淡出。
  function places(root) {
    const box = root.getBoundingClientRect()
    return new Map([...root.querySelectorAll('[data-glide]')].filter(el => !el.closest('[data-glide-ghost]')).map(el => {
      const rect = el.getBoundingClientRect()
      return [el, {
        x: el.offsetLeft, y: el.offsetTop, parent: el.offsetParent,
        left: rect.left - box.left + root.scrollLeft - root.clientLeft,
        top: rect.top - box.top + root.scrollTop - root.clientTop,
        width: rect.width, height: rect.height,
        translate: getComputedStyle(el).translate,
      }]
    }))
  }

  // 所有动画都纳入清理，快速连续修改时从正在显示的位置接续。
  function animate(el, frames, options, done) {
    const animation = el.animate(frames, options)
    animations.add(animation)
    const finish = () => {
      animations.delete(animation)
      animation.removeEventListener('finish', finish)
      animation.removeEventListener('cancel', finish)
      done?.()
    }
    animation.addEventListener('finish', finish)
    animation.addEventListener('cancel', finish)
    return animation
  }

  // 高度动画取消后测量自然高度，避免把动画中间值当成新目标高度。
  function glideHeight(from = lastHeight) {
    const root = panel.value
    if (!root) return
    const visual = heightAnimation ? root.getBoundingClientRect().height : from
    const running = heightAnimation
    heightAnimation = null
    running?.cancel()
    const target = root.getBoundingClientRect().height
    lastHeight = target
    if (visual == null || Math.abs(target - visual) < 1 || !allowed()) return
    root.dataset.gliding = ''
    const animation = animate(root, [
      { height: `${visual}px`, flexGrow: 0, flexShrink: 0, flexBasis: 'auto' },
      { height: `${target}px`, flexGrow: 0, flexShrink: 0, flexBasis: 'auto' },
    ], RESIZE, () => {
      if (heightAnimation !== animation) return
      heightAnimation = null
      delete root.dataset.gliding
      // 字体或图标加载也可能在动画途中改变自然高度。
      glideHeight(target)
    })
    heightAnimation = animation
  }

  // 删除项使用克隆，避免与 Vue 的节点回收冲突；所有后代一并清除列表标记。
  function leave(el, place) {
    const root = panel.value
    const ghost = el.cloneNode(true)
    ghost.removeAttribute('data-glide')
    ghost.dataset.glideGhost = ''
    ghost.inert = true
    ghost.setAttribute('aria-hidden', 'true')
    for (const node of [ghost, ...ghost.querySelectorAll('*')]) {
      node.removeAttribute('id')
      node.removeAttribute('data-glide')
      node.style.setProperty('list-style', 'none', 'important')
      node.style.setProperty('list-style-type', 'none', 'important')
    }
    Object.assign(ghost.style, {
      position: 'absolute', margin: '0', pointerEvents: 'none', boxSizing: 'border-box',
      left: `${place.left}px`, top: `${place.top}px`, width: `${place.width}px`, height: `${place.height}px`,
      contentVisibility: 'visible', translate: 'none', transform: 'none',
    })
    root.append(ghost)
    ghosts.add(ghost)
    animate(ghost, [{ opacity: 1 }, { opacity: 0 }], { duration: OUT_MS, fill: 'forwards' }, () => {
      ghosts.delete(ghost)
      ghost.remove()
    })
  }

  // 更新前读取布局；依赖键用于说明动画关联的数据，布局在每次渲染时统一读取。
  onBeforeUpdate(() => {
    toValue(key)
    if (!panel.value) return
    before = places(panel.value)
    lastHeight = panel.value.getBoundingClientRect().height
  })
  onUpdated(() => {
    const root = panel.value
    if (!root) return
    const now = places(root)
    if (before && allowed()) {
      for (const [el, place] of now) {
        const was = before.get(el)
        if (was && was.parent === place.parent) {
          const [x = 0, y = 0] = was.translate.split(' ').map(Number.parseFloat)
          const dx = was.x - place.x + (x || 0)
          const dy = was.y - place.y + (y || 0)
          if (!dx && !dy) continue
          moves.get(el)?.cancel()
          const animation = animate(el, [{ translate: `${dx}px ${dy}px` }, { translate: '0px 0px' }], RESIZE, () => {
            if (moves.get(el) === animation) moves.delete(el)
          })
          moves.set(el, animation)
        } else if (!was && !(now.has(place.parent) && !before.has(place.parent))) {
          animate(el, [{ opacity: 0, transform: 'translateY(6px)' }, { opacity: 1, transform: 'translateY(0)' }], { ...IN, easing: RESIZE.easing })
        }
      }
      for (const [el, place] of before) {
        // 父分组消失时随父节点淡出，避免子项重复出现。
        if (!now.has(el) && !(before.has(place.parent) && !now.has(place.parent))) leave(el, place)
      }
    }
    before = null
    glideHeight()
  })

  // 减少动态效果偏好实时生效，卸载和面板切换均清除克隆与观察器。
  function stop() {
    observer?.disconnect()
    heightAnimation = null
    for (const animation of [...animations]) animation.cancel()
    for (const ghost of ghosts) ghost.remove()
    ghosts.clear()
    moves.clear()
    if (panel.value) delete panel.value.dataset.gliding
    before = null
    lastHeight = null
  }
  watch(panel, root => {
    stop()
    if (!root) return
    lastHeight = root.getBoundingClientRect().height
    if (typeof ResizeObserver === 'undefined') return
    observer = new ResizeObserver(() => {
      if (!heightAnimation) glideHeight()
    })
    observer.observe(root)
  }, { flush: 'post' })
  // 关闭动效只取消正在运行的效果，保留观察器以便偏好恢复后继续工作。
  const reduce = () => {
    if (!media.matches) return
    heightAnimation = null
    for (const animation of [...animations]) animation.cancel()
    if (panel.value) { delete panel.value.dataset.gliding; lastHeight = panel.value.getBoundingClientRect().height }
  }
  media?.addEventListener?.('change', reduce)
  onBeforeUnmount(() => { stop(); media?.removeEventListener?.('change', reduce) })
  return panel
}
