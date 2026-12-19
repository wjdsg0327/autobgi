<template>
  <!-- 图标为装饰用途，业务含义由旁边的中文标签提供。 -->
  <span class="genshin-ledger-icon" :class="iconClass" aria-hidden="true"></span>
</template>

<script>
// 两张 MCP 生成图集通过背景定位复用，战斗分类使用不同轮廓。
const ICON_CLASSES = {
  mora: 'icon-mora', other: 'icon-compass',
  chest: 'icon-chest',
  records: 'icon-journal', task: 'icon-journal', exploration: 'icon-compass',
  monster: 'icon-combat', elite: 'icon-elite', small: 'icon-slime'
}

export default {
  name: 'GenshinLedgerIcon',
  // 未知类型回退为摩拉图标，保证新增收益分类仍有完整展示。
  props: { kind: { type: String, default: 'mora' } },
  computed: {
    iconClass() { return ICON_CLASSES[this.kind] || ICON_CLASSES.mora }
  }
}
</script>

<style scoped>
/* 使用正方形图集的四个象限，柔和混合底色以融入浅色账本。 */
.genshin-ledger-icon {
  display: inline-block;
  width: var(--game-icon-size, 40px);
  height: var(--game-icon-size, 40px);
  flex: 0 0 auto;
  background-image: url('@/assets/genshin-ledger-icons.webp');
  background-size: 200% 200%;
  background-repeat: no-repeat;
  mix-blend-mode: multiply;
  pointer-events: none;
}
/* 四种素材的位置与生成图集的顺序保持一致。 */
.icon-mora { background-position: 0 0; }
.icon-chest { background-position: 100% 0; }
.icon-journal { background-position: 0 100%; }
/* 战斗图集区分总怪双剑、精英机关、小怪史莱姆和探索罗盘。 */
.icon-combat, .icon-elite, .icon-slime, .icon-compass {
  background-image: url('@/assets/genshin-combat-icons.webp');
}
.icon-combat { background-position: 0 0; }
.icon-elite { background-position: 100% 0; }
.icon-slime { background-position: 0 100%; }
.icon-compass { background-position: 100% 100%; }
</style>

<style>
/* 深色图集使用透明底，避免正片叠底压暗图标。 */
html[data-theme="dark"] .genshin-ledger-icon {
  background-image: url('@/assets/genshin-ledger-icons-dark.webp');
  mix-blend-mode: normal;
  filter: drop-shadow(0 2px 6px rgba(0, 0, 0, 0.45));
}
html[data-theme="dark"] .genshin-ledger-icon:is(.icon-combat, .icon-elite, .icon-slime, .icon-compass) {
  background-image: url('@/assets/genshin-combat-icons-dark.webp');
}
</style>
