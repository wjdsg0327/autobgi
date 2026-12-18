<template>
  <!-- 缓存里缺图时保留稳定占位，名称由卡片自身负责显示。 -->
  <span ref="host" v-bind="$attrs" class="mg-item-icon mg-game-icon" :class="{ 'mg-glyph': glyph }" :data-rarity="rarity" :data-element="element" :data-icon-ready="props.name && url && imageLoaded && !imageFailed ? '' : undefined" :title="$attrs.title ?? alt" aria-hidden="true">
    <img v-if="url" :key="url" :src="url" alt="" draggable="false" referrerpolicy="no-referrer" @load="onImageLoad(url)" @error="onImageError" v-show="!imageFailed && !elementStyle">
    <span v-if="!url || imageFailed">{{ alt?.trim()?.slice(0, 1) || '·' }}</span>
    <span v-if="elementStyle" class="element-icon" :style="elementStyle" aria-hidden="true"><span /></span>
    <span v-if="element" class="element-badge"><MoongazerIcon :name="ELEMENT_ICONS[element]" :alt="text.game.elements[element]" :path="path" glyph /></span>
  </span>
</template>

<script>
import { ARCANA, ARCANA_BACK, ARCANA_BACKGROUND } from './upstream/domain/arcana'
import { QUESTS } from './upstream/domain/quests'
import { WEAPON_TYPE_ICONS } from './upstream/domain/elements'
import { SLOT_ICONS } from './upstream/domain/good'

// 所有实例共用白名单，仅在缓存缺失时回退到望月使用的公开图标源。
const publicIcons = new Map([
  ...Object.values(ELEMENT_ICONS).map(name => [name, `IconElement/${name}.png`]),
  // 自定义目标、武器及未知素材共用游戏问号图标作为公开源兜底。
  ['UI_ItemIcon_None', 'Bg/UI_ItemIcon_None.png'],
  // 旧版缓存缺少任务章节图标时，按望月的章节目录回退。
  ...QUESTS.map(({ icon }) => [icon, `ChapterIcon/${icon}.png`]),
  ...Object.values(WEAPON_TYPE_ICONS).map(name => [name, `GachaTypeIcon/${name}.png`]),
  ...Object.values(SLOT_ICONS).map(name => [name, `RelicTypeIcon/${name}.png`]),
  ...ARCANA.map(({ icon }) => [icon, `Tarot/UI/CompactCards/${icon}.png`]),
  ...ARCANA.map(({ art }) => [art, `Tarot/Cards/${art}.png`]),
  [ARCANA_BACK, `Tarot/UI/CardElements/${ARCANA_BACK}.png`],
  [ARCANA_BACKGROUND, `Tarot/UI/Backgrounds/${ARCANA_BACKGROUND}.png`],
])
function fallbackIcon(name) {
  const resource = publicIcons.get(name)
  if (resource) return `https://static-tiny.snapgenshin.cn/${resource}`
  if (name?.startsWith('UI_MonsterIcon_')) return `https://static-tiny.snapgenshin.cn/MonsterIcon/${name}.png`
  // 动物图标按望月规则优先回退到 Yatta 的 monster 目录，名称和大小写原样保留。
  if (name?.startsWith('UI_AnimalIcon_')) return `https://gi.yatta.moe/assets/UI/monster/${name}.png`
  return ''
}
</script>

<script setup>
import { computed, onMounted, onBeforeUnmount, ref, watch } from 'vue'
import { ELEMENT_ICONS, ELEMENT_FIT, isElement } from './upstream/domain/elements'
import { text } from './upstream/i18n'

// 调用方指定的名片、头像和角标尺寸都绑定到实际图标容器。
defineOptions({ inheritAttrs: false })
const props = defineProps({ name: String, path: String, alt: String, rarity: Number, element: String, glyph: Boolean })
const emit = defineEmits(['ready'])
const host = ref(null)
const visible = ref(false)
const url = ref('')
const imageFailed = ref(false)
// 圣牌全图加载完毕后才替换缩略图，两种图源都缺失时继续显示占位。
const imageLoaded = ref(false)
// 元素 glyph 仅在图片解码后以 blob URL 绘制 mask，避免跨域资源限制。
const elementStyle = computed(() => {
  const key = props.element && isElement(props.element) ? props.element : Object.keys(ELEMENT_ICONS).find(item => ELEMENT_ICONS[item] === props.name)
  if (!key || !props.glyph || !url.value || !imageLoaded.value || imageFailed.value) return null
  const fit = ELEMENT_FIT[key]
  return { '--icon': `url("${url.value}")`, '--color': `var(--el-${key}-glyph)`, '--glow': `var(--el-${key}-glow)`, '--edge': `var(--el-${key}-edge)`, '--size': `${fit.scale * 100}%`, '--x': `${(fit.x / fit.scale - .5) * 100}%`, '--y': `${(fit.y / fit.scale - .5) * 100}%` }
})
let observer

// 向父组件同步图标是否已经成功加载，便于父组件仅通过类名控制展示状态。
watch(() => Boolean(props.name && url.value && imageLoaded.value && !imageFailed.value), ready => emit('ready', ready), { immediate: true })

// 只接受当前图源的加载事件，忽略切换名称或 URL 后迟到的旧事件。
function onImageLoad(loadedUrl) {
  if (loadedUrl && loadedUrl === url.value && props.name) imageLoaded.value = true
}

// 无法解码本地缓存时再尝试公开图标，避免同一 URL 重试。
function onImageError() {
  imageLoaded.value = false
  const fallback = fallbackIcon(props.name)
  if (fallback && url.value !== fallback) url.value = fallback
  else imageFailed.value = true
}

// 仅为接近视口的卡片读取图标，避免大背包首次进入时并发请求数百张图片。
onMounted(() => {
  if (!window.IntersectionObserver) { visible.value = true; return }
  observer = new IntersectionObserver(([item]) => {
    if (item.isIntersecting) { visible.value = true; observer.disconnect() }
  }, { rootMargin: '140px' })
  observer.observe(host.value)
})
onBeforeUnmount(() => observer?.disconnect())

// 图片也通过同源鉴权请求获取，切换数据库或离开页面即释放浏览器对象 URL。
watch(() => [visible.value, props.path, props.name], async ([shown, path, name], _, cleanup) => {
  url.value = ''
  imageFailed.value = false
  imageLoaded.value = false
  if (!shown || !name) return
  const controller = new AbortController()
  let objectUrl
  cleanup(() => {
    controller.abort()
    if (objectUrl) URL.revokeObjectURL(objectUrl)
  })
  try {
    const params = new URLSearchParams({ name })
    if (path) params.set('path', path)
    const token = localStorage.getItem('aBgiToken')
    const response = await fetch('/api/moongazer/icon?' + params, {
      headers: token ? { Authorization: token } : {},
      signal: controller.signal,
    })
    if (!response.ok) {
      if (!controller.signal.aborted) url.value = fallbackIcon(name)
      return
    }
    const blob = await response.blob()
    if (!controller.signal.aborted) { objectUrl = URL.createObjectURL(blob); url.value = objectUrl }
  } catch {
    // 公共请求只有固定图标名，ABGI 鉴权头和数据路径仅用于同源缓存请求。
    if (!controller.signal.aborted) url.value = fallbackIcon(name)
  }
})
</script>

<style scoped>
/* 星级色阶沿用 0.4.7 的游戏图标配色，暗色主题降低背景亮度。 */
.mg-game-icon { position:relative; isolation:isolate; font-weight:600; user-select:none }
.mg-game-icon[data-rarity] { background:linear-gradient(135deg,var(--from),var(--to)); color:#fffd }
.mg-game-icon[data-rarity="1"] { --from:#6a6d74; --to:#868586 }
.mg-game-icon[data-rarity="2"] { --from:#4b6c67; --to:#519072 }
.mg-game-icon[data-rarity="3"] { --from:#567496; --to:#5392b8 }
.mg-game-icon[data-rarity="4"] { --from:#5e5789; --to:#9c75b7 }
.mg-game-icon[data-rarity="5"] { --from:#945c2c; --to:#b27330 }
:global(.mg-dark) .mg-game-icon[data-rarity] { background:linear-gradient(135deg,color-mix(in srgb,var(--from) 50%,transparent),color-mix(in srgb,var(--to) 50%,transparent)) }
.mg-game-icon[data-element] { overflow:visible; background:color-mix(in srgb,var(--element) 22%,transparent); border:1px solid color-mix(in srgb,var(--element) 55%,transparent) }
.mg-game-icon[data-element] > img { border-radius:inherit }
.mg-game-icon[data-element="pyro"] { --element:#e2533a }
.mg-game-icon[data-element="hydro"] { --element:#2f8fe0 }
.mg-game-icon[data-element="anemo"] { --element:#2fb39a }
.mg-game-icon[data-element="electro"] { --element:#9b6ae0 }
.mg-game-icon[data-element="dendro"] { --element:#5fa834 }
.mg-game-icon[data-element="cryo"] { --element:#6cc0dc }
.mg-game-icon[data-element="geo"] { --element:#d4a23a }
.element-badge { position:absolute; right:-4px; bottom:-4px; width:var(--badge-size,22px); height:var(--badge-size,22px); display:grid; place-items:center; background:var(--mg-bg); border-radius:50% }
.mg-glyph { background:transparent; border:0; border-radius:0; box-shadow:none; color:var(--mg-muted); overflow:visible }
.mg-glyph > img { filter:drop-shadow(0 0 .8px #435872) }
.mg-glyph > .element-icon { position:absolute; inset:0; background:radial-gradient(circle closest-side,rgb(var(--glow) / .81) 30%,rgb(var(--glow) / .65) 45%,rgb(var(--glow) / .37) 65%,transparent 95%) }
.mg-glyph > .element-icon > span { position:absolute; inset:0; filter:drop-shadow(0 0 .4px rgb(var(--edge))) drop-shadow(0 0 1px rgb(var(--edge) / .45)) }
.mg-glyph > .element-icon > span::before { content:""; position:absolute; left:50%; top:50%; width:var(--size); height:var(--size); translate:var(--x) var(--y); background:var(--color); mask:var(--icon) center / contain no-repeat }
.element-badge .mg-game-icon { width:65%; height:65%; font-size:8px }
</style>
