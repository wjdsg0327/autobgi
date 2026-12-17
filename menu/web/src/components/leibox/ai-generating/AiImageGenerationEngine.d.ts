import type { MotionOptions, MotionController } from "./motion-runtime";

/** 点阵动效配置，保留 LeiBox 原始尺寸与减弱动效能力。 */
export interface AiImageGenerationOptions extends MotionOptions {
  /** 在业务同步期间显示的状态文案，由宿主自行叠加。 */
  statusText?: string;
  /** 使用小型同步状态条尺寸；默认状态下沿用 LeiBox 原始展示。 */
  compact?: boolean;
}

export function mountAiImageGeneration(target: HTMLElement, options?: AiImageGenerationOptions): MotionController;
