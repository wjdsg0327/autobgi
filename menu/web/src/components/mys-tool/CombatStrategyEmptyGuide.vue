<template>
  <section class="combat-empty-guide" aria-labelledby="combat-empty-guide-title">
    <!-- 空状态只保留三个清晰入口，帮助用户从当前队伍直接开始策略编辑。 -->
    <div class="combat-empty-guide-heading">
      <span class="combat-empty-guide-kicker">START A STRATEGY</span>
      <h2 id="combat-empty-guide-title">从哪里开始？</h2>
      <p>选择一种起稿方式，工作台会把策略放到中央画布继续修改。</p>
    </div>
    <div class="combat-empty-guide-grid">
      <article class="combat-empty-guide-card combat-empty-guide-card--library">
        <div class="combat-empty-guide-icon">库</div>
        <div>
            <h3>从本机策略打开 / 套用</h3>
            <p>浏览 BetterGI 中已有的 TXT 与 JSON 策略，点击即可打开并继续编辑。</p>
        </div>
        <a-button type="primary" ghost @click="$emit('open-local')">打开本机策略</a-button>
      </article>
      <article class="combat-empty-guide-card combat-empty-guide-card--ai">
        <div class="combat-empty-guide-icon">AI</div>
        <div>
          <h3>按我的角色面板 AI 生成</h3>
          <p>结合米游社或望月数据，直接生成适合当前队伍的 JSON 条件策略。</p>
        </div>
        <div class="combat-empty-guide-actions">
          <a-button type="primary" @click="$emit('panel-generate')">按面板生成</a-button>
          <a-button type="primary" ghost @click="$emit('game-team-generate')">按游戏队伍生成</a-button>
        </div>
      </article>
      <article class="combat-empty-guide-card combat-empty-guide-card--blank">
        <div class="combat-empty-guide-icon">新</div>
        <div>
          <h3>空白新建</h3>
          <p>从最小结构开始，按需要编写线性连招或条件动作。</p>
        </div>
        <div class="combat-empty-guide-actions">
          <a-button size="small" @click="$emit('new-txt')">新建 TXT 线性策略</a-button>
          <a-button size="small" @click="$emit('new-json')">新建 JSON 条件策略</a-button>
        </div>
      </article>
    </div>
  </section>
</template>

<script setup>
// 引导卡只负责发出起稿意图，文件读取和编辑器动作由统一工作台处理。
defineEmits(['open-local', 'panel-generate', 'game-team-generate', 'new-txt', 'new-json'])
</script>

<style scoped>
/* 空状态使用三列卡片建立清晰入口，颜色与策略工作台保持一致。 */
.combat-empty-guide { display: grid; gap: 24px; min-height: 430px; align-content: center; padding: 28px clamp(12px, 4vw, 52px); color: #3f3349; }
.combat-empty-guide-heading { display: grid; gap: 6px; max-width: 720px; margin: 0 auto; text-align: center; }
.combat-empty-guide-kicker { color: #b24c89; font-size: 11px; font-weight: 900; letter-spacing: 1.8px; }
.combat-empty-guide-heading h2 { margin: 0; color: #3f3349; font-size: clamp(24px, 3vw, 32px); }
.combat-empty-guide-heading p { margin: 0; color: #6f6478; font-size: 13px; }
.combat-empty-guide-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 14px; max-width: 1120px; width: 100%; margin: 0 auto; }
.combat-empty-guide-card { display: grid; gap: 14px; min-height: 218px; padding: 20px; border: 1px solid #eadfec; border-radius: 17px; background: #fffaff; box-shadow: 0 10px 24px rgba(112, 76, 121, 0.08); }
.combat-empty-guide-card--library { background: linear-gradient(145deg, #fffaff, #fbf3ff); }
.combat-empty-guide-card--ai { border-color: #f3c9df; background: linear-gradient(145deg, #fffaff, #fff2f8); }
.combat-empty-guide-card--blank { background: linear-gradient(145deg, #fff, #f8f4fb); }
.combat-empty-guide-icon { display: inline-flex; width: 34px; height: 34px; align-items: center; justify-content: center; border-radius: 11px; background: #f3e5f5; color: #704c79; font-size: 12px; font-weight: 900; }
.combat-empty-guide-card--ai .combat-empty-guide-icon { background: #ffe2ef; color: #b24c89; }
.combat-empty-guide-card h3 { margin: 0 0 6px; color: #493d52; font-size: 15px; line-height: 1.35; }
.combat-empty-guide-card p { margin: 0; color: #6f6478; font-size: 12px; line-height: 1.7; }
.combat-empty-guide-card > .ant-btn, .combat-empty-guide-actions { align-self: end; }
.combat-empty-guide-actions { display: flex; flex-wrap: wrap; gap: 7px; }
.combat-empty-guide-card :deep(.ant-btn) { min-height: 32px; font-size: 12px; }
@media (max-width: 900px) { .combat-empty-guide-grid { grid-template-columns: 1fr; max-width: 520px; }.combat-empty-guide-card { min-height: 0; } }
@media (max-width: 520px) { .combat-empty-guide { padding: 22px 4px; }.combat-empty-guide-card { padding: 16px; } }
</style>

<style>
/* 深色主题保持引导卡片、正文和交互控件的层次与可读性。 */
html[data-theme="dark"] .combat-empty-guide {
  --abgi-surface: #252b38;
  --abgi-surface-2: #2d3444;
  --abgi-accent: #7aa2f7;
  --abgi-accent-text: #edf1f7;
  --abgi-text: #edf1f7;
  --abgi-text-secondary: #b8c0d4;
  --abgi-border: rgba(226, 232, 240, 0.14);
  color: var(--abgi-text);
}
html[data-theme="dark"] .combat-empty-guide-heading h2, html[data-theme="dark"] .combat-empty-guide-card h3 { color: var(--abgi-text) !important; }
html[data-theme="dark"] .combat-empty-guide-heading p, html[data-theme="dark"] .combat-empty-guide-card p { color: var(--abgi-text-secondary) !important; }
html[data-theme="dark"] .combat-empty-guide-card { background: var(--abgi-surface) !important; border-color: var(--abgi-border) !important; box-shadow: var(--abgi-shadow) !important; }
html[data-theme="dark"] .combat-empty-guide-icon { background: var(--abgi-accent-soft) !important; color: var(--abgi-accent-text) !important; }
html[data-theme="dark"] .combat-empty-guide-card .ant-btn:focus-visible { outline-color: var(--abgi-accent-text) !important; }
</style>
