<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { mountGlassTabMenu, type GlassTabMenuOptions } from "./GlassTabMenuEngine.js";
import type { MotionController } from "./motion-runtime";

/** LeiBox 原始玻璃菜单的扩展项，供祈愿记录页面传入卡池筛选。 */
export interface GlassTabItem {
  label: string;
  value: string;
  count?: number;
  disabled?: boolean;
}

/** LeiBox 组件配置，保留原 options，同时支持自定义标签和动作入口。 */
export interface GlassTabMenuProps extends GlassTabMenuOptions {
  tabs?: GlassTabItem[];
  activeValue?: string;
  actions?: GlassTabItem[];
}

const props = defineProps<{ options?: GlassTabMenuProps }>();
const emit = defineEmits<{
  (event: "change", value: string): void;
  (event: "action", value: string): void;
}>();
const host = ref<HTMLDivElement | null>(null);
let controller: MotionController | undefined;

const customTabs = computed(() => props.options?.tabs ?? []);
const customActions = computed(() => props.options?.actions ?? []);
const isCustom = computed(() => customTabs.value.length > 0);
const activeValue = computed(() => props.options?.activeValue ?? customTabs.value[0]?.value ?? "");
const activeIndex = computed(() => Math.max(0, customTabs.value.findIndex(item => item.value === activeValue.value)));

function selectTab(item: GlassTabItem) {
  // 中文注释：把用户选择透传给父页面，由父页面更新卡池筛选值。
  if (item.disabled) return;
  emit("change", item.value);
}

function selectAction(item: GlassTabItem) {
  // 中文注释：动作入口只负责发事件，导入和视图状态仍由业务页管理。
  if (item.disabled) return;
  emit("action", item.value);
}

function mountOriginal() {
  // 中文注释：无自定义标签时继续使用 LeiBox 原始动画菜单。
  if (!isCustom.value && host.value && !controller) {
    controller = mountGlassTabMenu(host.value, props.options);
  }
}

function destroyOriginal() {
  // 中文注释：销毁原生动效实例，避免切换模式后保留监听器。
  controller?.destroy();
  controller = undefined;
}

onMounted(mountOriginal);
watch(() => props.options, async (value) => {
  if (isCustom.value) {
    destroyOriginal();
    return;
  }
  if (controller) controller.update(value ?? {});
  else {
    await nextTick();
    mountOriginal();
  }
}, { deep: true });
onBeforeUnmount(destroyOriginal);
</script>

<template>
  <!-- 自定义模式沿用 LeiBox 玻璃质感，但避免固定四项限制。 -->
  <nav v-if="isCustom" class="leibox-tab-menu" aria-label="卡池筛选">
    <div class="leibox-tab-list" role="tablist" :style="{ '--tab-count': customTabs.length, '--active-index': activeIndex }">
      <span class="leibox-tab-selection" aria-hidden="true" />
      <button
        v-for="item in customTabs"
        :key="item.value"
        class="leibox-tab"
        :class="{ active: activeValue === item.value }"
        :disabled="item.disabled"
        role="tab"
        :aria-selected="activeValue === item.value"
        type="button"
        @click="selectTab(item)"
      >
        <span>{{ item.label }}</span>
        <small v-if="item.count !== undefined">{{ item.count }}</small>
      </button>
    </div>
    <div v-if="customActions.length" class="leibox-tab-actions" role="group" aria-label="记录工具">
      <button
        v-for="item in customActions"
        :key="item.value"
        class="leibox-action"
        :disabled="item.disabled"
        type="button"
        @click="selectAction(item)"
      >{{ item.label }}</button>
    </div>
  </nav>
  <div v-else ref="host" data-motion-component="glass-tab-menu" />
</template>

<style scoped>
/* 中文注释：统一变量让浅色与 Apple Liquid Glass 深色主题共享组件结构。 */
.leibox-tab-menu {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  width: 100%;
  min-width: 0;
  padding: 0.3rem;
  border: 1px solid var(--glass-border, rgba(255, 255, 255, 0.48));
  border-radius: 1.1rem;
  background: var(--glass-surface, rgba(255, 255, 255, 0.42));
  box-shadow: var(--glass-shadow, 0 0.4rem 1.4rem rgba(65, 59, 87, 0.12));
  backdrop-filter: blur(1rem) saturate(1.2);
}
.leibox-tab-list { position: relative; display: flex; flex: 1; gap: 0; min-width: 0; overflow-x: auto; scrollbar-width: none; }
.leibox-tab-list::-webkit-scrollbar { display: none; }
.leibox-tab-selection { position: absolute; z-index: 0; top: 0; bottom: 0; left: 0; width: calc(100% / var(--tab-count)); border-radius: 0.82rem; background: var(--glass-active, rgba(255, 255, 255, 0.82)); box-shadow: 0 0.25rem 0.7rem rgba(82, 77, 99, 0.14); transform: translateX(calc(var(--active-index) * 100%)); transition: transform 0.28s cubic-bezier(0.2, 0.8, 0.2, 1); pointer-events: none; }
.leibox-tab, .leibox-action {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.32rem;
  min-height: 2.25rem;
  padding: 0.35rem 0.72rem;
  border: 0;
  border-radius: 0.82rem;
  color: var(--glass-text-muted, rgba(37, 35, 45, 0.7));
  background: transparent;
  cursor: pointer;
  white-space: nowrap;
  transition: color 0.2s ease, background 0.2s ease, transform 0.2s ease;
}
.leibox-tab { z-index: 1; flex: 1; }
.leibox-tab:hover, .leibox-action:hover { color: var(--glass-text, #25232d); background: var(--glass-hover, rgba(255, 255, 255, 0.45)); }
.leibox-tab.active { color: var(--glass-text, #25232d); }
.leibox-tab.active::after { content: ""; position: absolute; right: 0.55rem; bottom: 0.18rem; left: 0.55rem; height: 0.13rem; border-radius: 1rem; background: var(--glass-accent, #7468d8); }
.leibox-tab small { font-size: 0.7em; opacity: 0.65; }
.leibox-tab:disabled, .leibox-action:disabled { opacity: 0.45; cursor: not-allowed; }
.leibox-tab:focus-visible, .leibox-action:focus-visible { outline: 2px solid var(--glass-accent, #7468d8); outline-offset: 2px; }
.leibox-tab-actions { display: flex; flex: none; gap: 0.2rem; padding-left: 0.2rem; border-left: 1px solid var(--glass-border, rgba(255, 255, 255, 0.42)); }
.leibox-action { min-height: 2rem; padding-inline: 0.58rem; font-size: 0.78rem; }
:global(html[data-theme="dark"]) .leibox-tab-menu { --glass-border: rgba(255, 255, 255, 0.13); --glass-surface: rgba(32, 34, 43, 0.74); --glass-hover: rgba(255, 255, 255, 0.1); --glass-active: rgba(255, 255, 255, 0.16); --glass-text: rgba(246, 247, 255, 0.96); --glass-text-muted: rgba(224, 226, 242, 0.68); --glass-shadow: 0 0.5rem 1.8rem rgba(0, 0, 0, 0.24); }
</style>
