import type { MotionOptions, MotionController } from "./motion-runtime";

/** LeiBox 玻璃菜单的可配置标签，适用于祈愿卡池导航。 */
export interface GlassTabItem {
  label: string;
  value: string;
  count?: number;
  disabled?: boolean;
}

/** 保留原动效参数，同时支持业务侧标签、选中值和动作入口。 */
export interface GlassTabMenuOptions extends MotionOptions {
  tabs?: GlassTabItem[];
  activeValue?: string;
  actions?: GlassTabItem[];
}

export function mountGlassTabMenu(target: HTMLElement, options?: GlassTabMenuOptions): MotionController;
