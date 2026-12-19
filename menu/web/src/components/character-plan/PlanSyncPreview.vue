<template>
  <!-- 写入确认集中展示真正的服务端差异，提交按钮不绕过预览指纹。 -->
  <a-modal wrap-class-name="cultivation-surface" :open="open" :title="title" :width="880" :closable="!loading" :mask-closable="!loading" :keyboard="!loading" @cancel="$emit('close')">
    <div class="sync-preview">
      <a-alert v-if="error" type="error" show-icon :message="error" />
      <template v-if="preview">
        <div v-if="preview.plan" class="preview-plan">
          <strong>{{ preview.plan.name }}</strong><span>{{ preview.plan.uid }} · {{ preview.plan.region }}</span>
          <span>扫描账户：{{ preview.plan.bagAccount || '未命名账户（根目录）' }}</span>
        </div>
        <a-alert v-if="preview.warnings?.length" type="info" show-icon>
          <template #message><div v-for="warning in preview.warnings" :key="warning">{{ warning }}</div></template>
        </a-alert>
        <section v-for="group in preview.groups" :key="group.name" class="preview-group">
          <div class="preview-group-head"><strong>{{ group.name }}</strong><span>天赋书 {{ group.talentUsed }}/{{ group.talentSlots }} · BOSS {{ group.bossUsed }}/{{ group.bossSlots }}</span></div>
          <!-- 多个培养脚本的清理分别标注项目，避免同名材料字段在预览中混淆。 -->
          <div v-for="change in group.changes" :key="`${change.project || ''}:${change.field}`" class="preview-change">
            <strong>{{ change.project ? `${change.project} · ` : '' }}{{ fieldLabel(change.field) }}</strong>
            <span><small>修改前</small>{{ valueText(change.before) }}</span>
            <span><small>修改后</small>{{ valueText(change.after) }}</span>
          </div>
          <p v-if="!group.changes.length">脚本设置无需变化，仍会核对文件版本并保存本次计划状态。</p>
        </section>
      </template>
    </div>
    <template #footer>
      <a-button :disabled="loading" @click="$emit('close')">返回</a-button>
      <a-button v-if="!preview" :loading="loading" @click="$emit('refresh')">重新预览</a-button>
      <a-button type="primary" :loading="loading" :disabled="!preview?.token" @click="$emit('apply')">{{ confirmLabel }}</a-button>
    </template>
  </a-modal>
</template>

<script setup>
import { computed } from 'vue'

// 预览组件保持无写入副作用，实际请求由页面携带完整草稿与版本指纹提交。
const props = defineProps({
  open: { type: Boolean, default: false },
  preview: { type: Object, default: null },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' }
})
defineEmits(['close', 'refresh', 'apply'])
const title = computed(() => props.preview?.action === 'recalculate' ? '重新计算培养配置' : props.preview?.action === 'delete' ? '删除计划并同步配置' : props.preview?.action === 'restore' ? '恢复计划与配置备份' : props.preview?.action === 'bind' ? '绑定同组旧计划并同步' : '保存前配置预览')
const confirmLabel = computed(() => props.preview?.action === 'recalculate' ? '确认重算配置' : props.preview?.action === 'delete' ? '确认删除并同步' : props.preview?.action === 'restore' ? '确认恢复备份' : props.preview?.action === 'sync' ? '确认重新同步' : props.preview?.action === 'bind' ? '确认绑定并同步' : '保存并同步')
const valueText = (value) => value == null ? '未设置' : value === '' ? '空值' : typeof value === 'object' ? JSON.stringify(value) : String(value)
const fieldLabel = (field) => {
  const match = field.match(/^(talentBookName|talentBookRequireCounts|bossName|bossRequireCounts)(\d+)$/)
  if (!match) return field
  const labels = { talentBookName: '天赋书', talentBookRequireCounts: '天赋书目标库存', bossName: 'BOSS', bossRequireCounts: 'BOSS目标库存' }
  return `${labels[match[1]]} ${Number(match[2]) + 1}`
}
</script>

<style scoped>
/* 配置差异沿用原页的粉色分区，窄屏上下阅读以保留完整字段。 */
.sync-preview{display:grid;gap:16px;color:var(--cult-text,#5f3d4c)}
.preview-plan,.preview-group-head{display:flex;gap:12px;justify-content:space-between;flex-wrap:wrap}
.preview-plan{padding:12px 14px;border:1px solid var(--cult-line,#f0dbe3);border-radius:12px;background:#fffafb}
.preview-plan span,.preview-group-head span{font-size:12px;color:var(--cult-muted,#8a6a78)}
.preview-group{border:1px solid var(--cult-line,#f0dbe3);border-radius:14px;background:#fffdfd;padding:14px}
.preview-group-head{padding-bottom:12px}
.preview-change{display:grid;grid-template-columns:minmax(140px,1fr) repeat(2,minmax(0,1fr));gap:12px;padding:10px 0;border-top:1px solid var(--cult-line,#f0dbe3);font-size:12px}
.preview-change span{display:grid;gap:4px;overflow-wrap:anywhere;white-space:pre-wrap}
.preview-change small{color:var(--cult-muted,#8a6a78);font-size:11px}
.preview-group p{font-size:12px;color:var(--cult-muted,#8a6a78);margin:0}
@media(max-width:600px){.preview-change{grid-template-columns:1fr 1fr}.preview-change>strong{grid-column:1/-1}}
</style>

<style>
/* 深色玻璃主题使用全局表面、文字和强调色。 */
html[data-theme="dark"] .sync-preview{color:var(--abgi-text, #f1f5f9)}
html[data-theme="dark"] .sync-preview :is(.preview-plan,.preview-group){
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  backdrop-filter: blur(20px) saturate(180%);
  background:var(--abgi-surface, rgba(15, 23, 36, 0.88));border-color:var(--abgi-border, rgba(148, 163, 184, 0.16));backdrop-filter:blur(20px) saturate(180%);box-shadow:var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30))
}
html[data-theme="dark"] .sync-preview :is(.preview-plan span,.preview-group-head span,.preview-change small,.preview-group p){color:var(--abgi-text-secondary, #94a3b8);border-color:var(--abgi-separator, rgba(148, 163, 184, 0.16))}
html[data-theme="dark"] .sync-preview .preview-change{border-color:var(--abgi-separator, rgba(148, 163, 184, 0.16))}

</style>
