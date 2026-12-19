<template>
  <!-- 品质行只展示服务端计算结果，未知库存不会在页面上被转换为零。 -->
  <div class="cooking-item-scroll">
    <table class="cooking-item-table">
      <thead><tr><th>料理 / 品质</th><th>库存</th><th>目标</th><th>剩余份数</th><th>完成进度</th><th>每次制作配方</th><th>操作</th></tr></thead>
      <tbody>
        <tr v-for="item in items" :key="item.key" :class="{ 'is-disabled': !item.enabled }">
          <td><strong>{{ item.name }}</strong><span class="row-caption">{{ qualityLabels[item.quality] || item.quality }}<template v-if="item.character"> · {{ item.character }}</template></span><span v-if="item.kind === 'special'" class="row-caption">仅统计进度</span></td>
          <td><span :class="{ unknown: item.inventory == null }">{{ item.inventory == null ? '未知' : number(item.inventory) }}</span><span class="row-caption">{{ item.inventorySource === 'manual' ? '本次扫描补录' : item.scannedInventory != null ? '扫描库存' : '未识别' }}</span></td>
          <td>{{ number(item.target) }}<span v-if="!item.enabled" class="row-caption">已停用</span></td>
          <td>{{ item.enabled ? number(item.remaining) : '—' }}</td>
          <td><template v-if="item.enabled && item.progress != null"><div class="progress-track"><span :style="{ width: `${Math.max(0, Math.min(100, item.progress * 100))}%` }"></span></div><span>{{ percent(item.progress) }}</span></template><span v-else>{{ item.enabled ? '未知' : '未参与统计' }}</span></td>
          <td class="recipe-cell"><span>{{ (item.ingredients || []).map(part => `${part.name} × ${number(part.amount)}`).join('、') || '暂无配方' }}</span><span v-if="item.outputAmount === 0" class="row-caption unknown">每次产量待核验</span><span v-else-if="item.outputAmount > 1" class="row-caption">每次产出 {{ number(item.outputAmount) }} 份</span><span v-if="item.note" class="row-caption">{{ item.note }}</span></td>
          <td><a-button size="small" :disabled="!editable" @click="$emit('edit', item)">目标 / 库存</a-button></td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup>
// 共用品质表用于料理分组与药剂列表，编辑由父页面统一保存。
defineProps({ items: { type: Array, default: () => [] }, editable: Boolean })
defineEmits(['edit'])
const qualityLabels = { strange: '奇怪', normal: '普通', delicious: '美味', special: '角色特色', potion: '精油 / 药剂' }
const number = value => value == null ? '—' : Number(value).toLocaleString('zh-CN', { maximumFractionDigits: 2 })
const percent = value => `${(Number(value) * 100).toFixed(1)}%`
</script>

<style scoped>
/* 独立表格样式隔离全局表格配色，并允许小屏横向浏览完整数据。 */
.cooking-item-scroll { overflow-x: auto; }
.cooking-item-table { border-collapse: collapse; width: 100%; min-width: 980px; text-align: left; font-size: 13px; color: #463743; border: 0; }
.cooking-item-table th { background: #f9f4f7; color: #796572; font-size: 12px; font-weight: 500; padding: 12px; border: 0; white-space: nowrap; }
.cooking-item-table td { padding: 13px 12px; border: 0; border-top: 1px solid #eee5eb; background: #fff; vertical-align: top; }
.cooking-item-table tr:nth-child(2n) { background: transparent; }
.cooking-item-table strong { font-weight: 600; }
.cooking-item-table td:nth-child(2), .cooking-item-table td:nth-child(3), .cooking-item-table td:nth-child(4) { white-space: nowrap; font-variant-numeric: tabular-nums; }
.row-caption { display: block; color: #8c7e88; font-size: 11px; margin-top: 4px; }
.unknown { color: #a4732b; }
.recipe-cell { min-width: 260px; max-width: 360px; line-height: 1.7; }
.is-disabled { opacity: .65; }
.progress-track { height: 5px; width: 100px; border-radius: 9px; background: #f0e7ee; margin: 4px 0 6px; overflow: hidden; }
.progress-track > span { display: block; height: 100%; border-radius: inherit; background: #c45d8b; }
</style>

<style>
/* 深色玻璃主题使用全局表面、文字和强调色。 */
html[data-theme="dark"] .cooking-item-scroll .cooking-item-table { color: var(--abgi-text, #f1f5f9); }
html[data-theme="dark"] .cooking-item-scroll .cooking-item-table th { background: var(--abgi-surface-2, rgba(15, 23, 42, 0.72)); color: var(--abgi-text-secondary, #94a3b8); }
html[data-theme="dark"] .cooking-item-scroll .cooking-item-table td { background: var(--abgi-surface, rgba(15, 23, 36, 0.88)); border-color: var(--abgi-border, rgba(148, 163, 184, 0.16)); }
html[data-theme="dark"] .cooking-item-scroll .row-caption { color: var(--abgi-text-secondary, #94a3b8); }
html[data-theme="dark"] .cooking-item-scroll .unknown { color: var(--abgi-warning, #fbbf24); }
html[data-theme="dark"] .cooking-item-scroll .progress-track { background: var(--abgi-field-border, rgba(148, 163, 184, 0.22)); }
html[data-theme="dark"] .cooking-item-scroll .progress-track > span { background: var(--abgi-text, #f1f5f9); }

/* 明细表使用次级表面与细分隔线，进度条统一为蓝色。 */
html[data-theme="dark"] .cooking-item-scroll .cooking-item-table td { background: var(--abgi-surface-2, rgba(15, 23, 42, 0.72)); border-color: var(--abgi-separator, rgba(148, 163, 184, 0.16)); }
html[data-theme="dark"] .cooking-item-scroll .progress-track { background: var(--abgi-accent-soft, rgba(37, 99, 235, 0.14)); }
html[data-theme="dark"] .cooking-item-scroll .progress-track > span { background: var(--abgi-accent, #3b82f6); }
</style>
