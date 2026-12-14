<template>
  <a-form-item v-if="groups" label="配置组" :name="validated ? 'groupNames' : undefined"
    :rules="validated ? [{ required: true, type: 'array', min: 1, message: '请至少选择一个配置组' }] : undefined">
    <a-select mode="tags" :value="groupNames" :options="groupList.options" :loading="groupList.loading"
      :disabled="disabled" show-search allow-clear option-filter-prop="label" aria-label="配置组"
      placeholder="按运行顺序选择，也可输入组名后按回车" :get-popup-container="container"
      @focus="load(groupList, apiMethods.getListGroups)" @update:value="$emit('update:groupNames', $event)" />
    <div v-if="groupList.notice" class="target-notice" role="status">{{ groupList.notice }}</div>
  </a-form-item>
  <a-form-item v-else label="一条龙名称" :name="validated ? 'oneDragonName' : undefined"
    :rules="validated ? [{ required: true, whitespace: true, message: '请选择或输入一条龙名称' }] : undefined">
    <a-auto-complete :value="oneDragonName" :options="dragonList.options" :disabled="disabled"
      :filter-option="filterName" allow-clear aria-label="一条龙名称" placeholder="选择或输入一条龙名称"
      :get-popup-container="container" @focus="load(dragonList, apiMethods.getOneLongAllName)"
      @update:value="$emit('update:oneDragonName', $event || '')" />
    <div v-if="dragonList.notice" class="target-notice" role="status">{{ dragonList.notice }}</div>
  </a-form-item>
</template>

<script setup>
import { computed, reactive } from 'vue'
import { apiMethods } from '@/utils/api'
const props = defineProps({ kind: String, oneDragonName: String, groupNames: { type: Array, default: () => [] }, validated: Boolean, disabled: Boolean })
defineEmits(['update:oneDragonName', 'update:groupNames'])
const groups = computed(() => props.kind === 'bgiGroups')
const dragonList = reactive({ options: [], loading: false, notice: '' })
const groupList = reactive({ options: [], loading: false, notice: '' })
const container = () => document.fullscreenElement || document.body
const filterName = (input, option) => option.value.toLowerCase().includes(input.toLowerCase())
async function load(list, fetchNames) {
  if (list.loading || list.options.length) return
  list.loading = true
  try {
    const response = await fetchNames()
    const items = response?.data ?? response?.items ?? response
    const names = (Array.isArray(items) ? items : []).map(item => typeof item === 'string' ? item : item?.groupName || item?.name)
    list.options = [...new Set(names.filter(Boolean))].map(value => ({ value, label: value }))
    list.notice = list.options.length ? '' : '主机目录没有可选项，可输入目标安装目录中的名称。'
  } catch {
    list.notice = '未能读取主机的任务列表，可手动输入名称。'
  } finally {
    list.loading = false
  }
}
</script>

<style scoped>
.ant-select { width: 100%; }
.target-notice { margin-top: 4px; color: #637188; font-size: 13px; }
</style>

<style>
/* 任务目标字段的说明文字在暗夜背景下保持可读。 */
html[data-theme="dark"] .target-notice {
  color: var(--abgi-text-secondary, #93a2c3);
}
</style>
