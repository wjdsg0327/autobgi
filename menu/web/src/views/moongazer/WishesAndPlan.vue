<script setup>
import { useMoongazerData } from './client'
import WishLedger from './WishLedger.vue'
import PlanGoals from './PlanGoals.vue'

// 祈愿和规划按 UID 保存在数据库，角色等级与背包数量则取自当前展示的快照。
const props = defineProps({ tab: String, uid: [Number, String], path: String, revision: Number, account: Object, snapshot: Object, preselect: [String, Object], locateGoal: String })
const emit = defineEmits(['handled'])

// 首次读取结束后保持下方工作页挂载，祈愿分页和规划筛选随数据就地更新。
const { data: result, loading, error, refresh } = useMoongazerData(props, () => props.tab, () => props.uid)
// 定位参数由子组件在数据和目标节点就绪后确认，避免挂载时提前清空。
</script>

<template>
  <!-- 规划需要选中账号的 UID；祈愿页面自行展示空库提示，仍可浏览往期卡池。 -->
  <p v-if="tab === 'planner' && !uid" class="mg-notice">当前快照没有 UID，无法读取该账号的养成规划。</p>
  <p v-else-if="loading" class="mg-notice" role="status">正在读取…</p>
  <div v-else-if="error" class="mg-notice" role="alert">{{ error }} <button class="mg-btn" @click="refresh">重试</button></div>
  <WishLedger v-else-if="tab === 'wishes'" :uid="uid" :data="result" :account="account" :snapshot="snapshot" :path="path" />
  <PlanGoals v-else :data="result" :uid="uid" :account="account" :snapshot="snapshot" :path="path" :preselect="preselect" :locate-goal="locateGoal" @saved="refresh" @handled="emit('handled', $event)" />
</template>
