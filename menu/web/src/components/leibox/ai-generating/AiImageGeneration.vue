<script setup lang="ts">
import { ref, onMounted, onBeforeUnmount, watch } from "vue";
import { mountAiImageGeneration, type AiImageGenerationOptions } from "./AiImageGenerationEngine.js";
import type { MotionController } from "./motion-runtime";
// 中文注释：保持原有默认动画，同时支持祈愿页的紧凑加载反馈。
const props = withDefaults(defineProps<{ options?: AiImageGenerationOptions; active?: boolean }>(), { active: true });
const host = ref<HTMLDivElement | null>(null);
let controller: MotionController | undefined;
function mount() {
  // 中文注释：关闭状态时不创建动画实例，减少空闲页面开销。
  if (!props.active || !host.value || controller) return;
  // 中文注释：小型状态条使用短视口高度，保留点阵引擎但不占满首屏。
  const mountOptions = { ...props.options, height: props.options?.compact ? (props.options.height ?? 52) : props.options?.height };
  controller = mountAiImageGeneration(host.value, mountOptions);
  syncPresentation();
}
function syncPresentation() {
  // 中文注释：状态文案和紧凑尺寸同步更新，始终不覆盖宿主内容。
  if (!controller) return;
  controller.element.dataset.compact = String(Boolean(props.options?.compact));
  // 中文注释：样式注入 Shadow DOM，只影响此组件实例。
  let compactStyle = controller.root.querySelector<HTMLStyleElement>("style[data-compact-style]");
  if (!compactStyle) {
    compactStyle = controller.element.ownerDocument.createElement("style");
    compactStyle.dataset.compactStyle = "";
    compactStyle.textContent = `:host([data-compact=true]) .container{flex-direction:row;align-items:center;gap:8px;height:52px}:host([data-compact=true]) .title{padding:0;font-size:12px;white-space:nowrap}:host([data-compact=true]) .card{width:58px;height:36px;border-radius:10px;flex:none}:host([data-compact=true]) .grid{transform:scale(.085);transform-origin:center}`;
    controller.root.appendChild(compactStyle);
  }
  controller.update({ height: props.options?.compact ? (props.options.height ?? 52) : props.options?.height });
  const title = controller.root.querySelector<HTMLElement>(".title");
  if (title) {
    title.setAttribute("aria-live", "polite");
    if (props.options?.statusText) title.textContent = props.options.statusText;
  }
}
function unmount() {
  // 中文注释：销毁阴影根节点与动效计时器，切换结束后释放资源。
  controller?.destroy();
  controller = undefined;
}
onMounted(mount);
watch(() => props.active, value => value ? mount() : unmount());
watch(() => props.options, value => {
  controller?.update(value ?? {});
  syncPresentation();
}, { deep: true });
onBeforeUnmount(unmount);
</script>

<template><div v-show="active" ref="host" data-motion-component="ai-generating" /></template>
