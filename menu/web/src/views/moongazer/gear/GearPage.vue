<script setup>
import { ref } from 'vue'
import { SlidersHorizontal, RefreshCw, Save, Users, Sparkles, Layers, UserRound, BookOpen } from '@lucide/vue'
import MgSegmented from '../components/MgSegmented.vue'
import MgDialog from '../components/MgDialog.vue'
import { useGearStore } from './useGearStore.js'
import SoloTab from './SoloTab.vue'
import TeamTab from './TeamTab.vue'
import SeedsTab from './SeedsTab.vue'
import TidyTab from './TidyTab.vue'
import BuildsTab from './BuildsTab.vue'
import './gear.css'

// 父页面按需加载整个工作台；切换页签销毁旧视图及其计算任务。
const props = defineProps({ uid: [Number, String], snapshot: Object, snapshots: Array, account: Object,
  path: String, dataPath: String, revision: Number, onNavigate: Function })
const s = useGearStore(props)
const pages = { 角色: SoloTab, 队伍: TeamTab, 潜力: SeedsTab, 整理: TidyTab, 方案: BuildsTab }
const tabs = Object.keys(pages).map((value, i) => ({ value, label: value, icon: [UserRound, Users, Sparkles, Layers, BookOpen][i] }))
const tab = ref('角色'), refresh = ref(false), help = ref(false)
function reload() {
  if (['未保存', '冲突'].includes(s.status)) refresh.value = true
  else s.load()
}
</script>

<template>
  <div class="gear-work">
    <header class="mg-panel g-head g-stack">
      <div class="g-row">
        <SlidersHorizontal class="g-accent"/><h2>配装</h2>
        <span class="g-tag" :title="s.presets.updatedAt">{{ s.origin }}预设</span>
        <small v-if="uid">UID {{ uid }} · {{ s.options.length }} 位角色 · {{ s.source.artifacts.length }} 件圣遗物</small>
        <span class="g-spacer"/><small role="status">{{ s.status }}</small>
        <button class="mg-btn" :disabled="!uid || s.status === '保存中'" @click="reload"><RefreshCw/>刷新</button>
        <button class="mg-btn primary" :disabled="!s.ready || ['保存中','冲突'].includes(s.status)" @click="s.save"><Save/>保存</button>
      </div>
      <div class="g-row"><MgSegmented v-model="tab" :options="tabs" aria-label="配装工作台"/><span class="g-spacer"/>
        <button class="mg-btn mg-btn-sm ghost" @click="help = true">游戏内操作 · 望月客户端</button>
      </div>
      <span v-if="s.error" role="alert" class="g-error">{{ s.error }}</span>
    </header>
    <div v-if="!uid || !account || !s.ready || (!s.options.length && !s.source.artifacts.length)" class="mg-panel g-empty">
      <Layers/><h3>{{ !uid ? '请选择一个账号' : !account || (!s.options.length && !s.source.artifacts.length) ? '请切换到含角色或圣遗物明细的快照' : s.error ? '读取失败，请刷新重试' : '正在读取配装与预设…' }}</h3>
    </div>
    <component v-else :is="pages[tab]" :key="`${uid}:${s.path}:${snapshot?.id}`" :inert="s.status === '冲突'" @edit="tab = '方案'" @help="help = true"/>
    <MgDialog v-model="refresh" title="重新载入配装？"><p>将丢弃尚未保存的改动，读取当前数据库。</p>
      <template #footer><button class="mg-btn" @click="refresh = false">取消</button><button class="mg-btn danger" @click="refresh = false; s.load()">放弃改动并刷新</button></template>
    </MgDialog>
    <MgDialog v-model="help" title="在望月客户端操作"><p>加锁 / 解锁 / 加星标 / 定位 / 换上</p>
      <p v-if="s.status !== '已保存'">当前状态：{{ s.status || '读取中' }}。请先确认保存成功。</p>
      <p v-else>配装与保留/废弃标记已实时写入望月数据库；游戏内键鼠自动化请在望月客户端中执行（可从顶部状态栏一键启动望月）</p>
    </MgDialog>
  </div>
</template>
