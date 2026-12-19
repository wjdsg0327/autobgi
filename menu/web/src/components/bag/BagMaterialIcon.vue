<template>
  <!-- 名称由相邻文本朗读；缺图、加载中和汇总指标都保持同样的占位尺寸。 -->
  <span ref="host" class="bag-material-icon" :style="{ '--bag-icon-size': size + 'px' }" :data-rarity="item.rarity" aria-hidden="true">
    <img v-if="src" :key="src" :src="src" alt="" crossorigin="anonymous" referrerpolicy="no-referrer" decoding="async" draggable="false" @error="imageFailed">
    <ChartColumn v-else-if="item.metric" />
    <span v-else>{{ Array.from(item.name || '')[0] || '·' }}</span>
  </span>
</template>

<script setup>
import { computed, inject, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ChartColumn } from '@lucide/vue'
import { resolveBagMaterialIcon } from '@/utils/bagMaterialIcons'

// 卡片、表格与详情共用同一组件，物品 ID 和扫描分类仅在数据源提供时传入。
const props = defineProps({
  name: String,
  itemId: [String, Number],
  category: String,
  source: String,
  size: { type: Number, default: 40 }
})
const item = computed(() => resolveBagMaterialIcon(props.name, props.itemId, props.category, props.source))
const host = ref(null)
const visible = ref(false)
const src = ref('')
// 配置尚在加载时保留占位；未启用望月的页面直接使用图鉴图片。
const directory = inject('moongazerIconDirectory', ref(''))
const remote = computed(() => item.value.icon ? 'https://enka.network/ui/' + encodeURIComponent(item.value.icon) + '.png' : '')
let observer

// 列表中仅接近可视区域的图标发起请求，离开页面时解绑观察器。
onMounted(() => {
  if (!window.IntersectionObserver) { visible.value = true; return }
  observer = new IntersectionObserver(([entry]) => {
    if (entry.isIntersecting) { visible.value = true; observer.disconnect() }
  }, { rootMargin: '120px' })
  observer.observe(host.value)
})
onBeforeUnmount(() => observer?.disconnect())

// 仅同源望月缓存使用 ABGI 登录凭据。缓存不可用时，交由浏览器匿名加载图鉴图片。
watch([visible, () => item.value.icon, directory], async ([shown, icon, path], _, cleanup) => {
  src.value = ''
  if (!shown || !icon || path === null) return
  if (!path) { src.value = remote.value; return }
  const controller = new AbortController()
  let objectURL
  cleanup(() => {
    controller.abort()
    if (objectURL) URL.revokeObjectURL(objectURL)
  })
  try {
    const params = new URLSearchParams({ name: icon, path })
    const token = localStorage.getItem('aBgiToken')
    const response = await fetch('/api/moongazer/icon?' + params, {
      headers: token ? { Authorization: token } : {}, signal: controller.signal
    })
    if (response.ok) {
      const blob = await response.blob()
      if (controller.signal.aborted) return
      objectURL = URL.createObjectURL(blob)
      src.value = objectURL
      return
    }
  } catch { /* 路径失效、离线或组件已卸载时交给下方统一处理。 */ }
  if (!controller.signal.aborted) src.value = remote.value
})

// 忽略旧图片的错误事件，本地文件损坏可尝试图床，图床失败则保留名称首字。
function imageFailed(event) {
  if (event.currentTarget.getAttribute('src') !== src.value) return
  src.value = src.value === remote.value ? '' : remote.value
}
</script>

<style scoped>
/* 色板沿用望月游戏图鉴的品质色，未知材料继承当前页面的中性色。 */
.bag-material-icon {
  display:inline-grid; place-items:center; flex:none; width:var(--bag-icon-size); height:var(--bag-icon-size);
  border-radius:calc(var(--bag-icon-size) * .22); overflow:hidden; vertical-align:middle;
  color:var(--mg-muted,#55617c); background:var(--mg-soft,#e5ebf4); font-size:calc(var(--bag-icon-size) * .43);
  font-weight:600; line-height:1; user-select:none;
}
.bag-material-icon[data-rarity="1"] { --icon-from:#6a6d74; --icon-to:#868586 }
.bag-material-icon[data-rarity="2"] { --icon-from:#4b6c67; --icon-to:#519072 }
.bag-material-icon[data-rarity="3"] { --icon-from:#567496; --icon-to:#5392b8 }
.bag-material-icon[data-rarity="4"] { --icon-from:#5e5789; --icon-to:#9c75b7 }
.bag-material-icon[data-rarity="5"] { --icon-from:#945c2c; --icon-to:#b27330 }
.bag-material-icon[data-rarity]:not([data-rarity="0"]) { background:linear-gradient(135deg,var(--icon-from),var(--icon-to)); color:white }
/* 页面与挂在 body 的弹窗在暗色下均使用望月的半透明品质渐变。 */
:global(:is(.mg-dark,body.bag-journal-dark) .bag-material-icon[data-rarity]:not([data-rarity="0"])) {
  background:linear-gradient(135deg,color-mix(in srgb,var(--icon-from) 50%,transparent),color-mix(in srgb,var(--icon-to) 50%,transparent));
}
.bag-material-icon img { display:block; width:100%; height:100%; object-fit:contain }
.bag-material-icon svg { width:55%; height:55% }
</style>

<style>
/* 深色玻璃图标在页面和背包浮层中使用实色底，保留物品图片本身与品质标记。 */
html[data-theme="dark"] :is(.bag-page,.bag-journal-dialog,.bag-dialog) .bag-material-icon,
html[data-theme="dark"] :is(.bag-page,.bag-journal-dialog,.bag-dialog) .bag-material-icon[data-rarity]:not([data-rarity="0"]) {
  color: var(--abgi-text, #f1f5f9); background: var(--abgi-surface-2, rgba(15, 23, 42, 0.72));
}
</style>
