<template> <!-- 两个页面共用完整的配置组详情编辑弹窗。 -->
  <Teleport to="body"> <!-- 将浮层挂载到页面根部，避免卡片变换和裁剪影响定位。 -->
    <transition name="fade-modal"> <!-- 保持详情弹窗的淡入淡出效果。 -->
      <div class="modal-overlay pd-overlay" v-if="showProjectDetailModal" @click="closeProjectDetail"> <!-- 关闭详情时保护尚未保存的修改。 -->
        <div class="pd-dialog" role="dialog" aria-modal="true" :aria-label="detailGroupName + ' 配置组详情'" @click.stop> <!-- 为配置组编辑弹窗提供可访问名称。 -->
          <div class="pd-header"> <!-- 展示配置组标题和关闭入口。 -->
            <div class="pd-header-info"> <!-- 排列配置组标题信息。 -->
              <div class="pd-header-icon">📂</div> <!-- 显示配置组图标。 -->
              <div> <!-- 展示详情编辑内容。 -->
                <h3 class="pd-title">{{ detailGroupName }}</h3> <!-- 显示完整配置组名称。 -->
                <span class="pd-subtitle">{{ projectDetails.length }} 个项目</span> <!-- 显示当前项目数量。 -->
              </div> <!-- 结束当前详情编辑区域。 -->
            </div> <!-- 结束当前详情编辑区域。 -->
            <button class="pd-close" aria-label="关闭详情" :disabled="detailSaving" @click="closeProjectDetail">&times;</button> <!-- 保存期间避免关闭弹窗丢失反馈。 -->
          </div> <!-- 结束当前详情编辑区域。 -->

          <div class="pd-tabs" role="tablist" aria-label="配置组编辑内容"> <!-- 使用页签区分项目设置与组设置。 -->
            <button id="group-projects-tab" type="button" role="tab" aria-controls="group-projects-panel" :aria-selected="detailTab === 'projects'" :class="{ active: detailTab === 'projects' }" @click="detailTab = 'projects'">脚本项目 <span>{{ projectDetails.length }}</span></button> <!-- 保留现有脚本项目编辑入口。 -->
            <button id="group-settings-tab" type="button" role="tab" aria-controls="group-settings-panel" :aria-selected="detailTab === 'settings'" :class="{ active: detailTab === 'settings' }" @click="detailTab = 'settings'">配置组设置 <span v-if="Object.keys(detailConfigErrors).length">待检查</span></button> <!-- 显示组设置及其校验状态。 -->
          </div> <!-- 结束页签导航。 -->
          <div class="pd-body" :inert="detailSaving || undefined" :aria-busy="detailSaving"> <!-- 保存期间冻结编辑，保证草稿与提交内容一致。 -->
            <div v-if="detailLoading" class="pd-loading"> <!-- 显示详情加载状态。 -->
              <div class="pd-spinner"></div> <!-- 显示加载动画。 -->
              <span>加载中...</span> <!-- 展示详情编辑内容。 -->
            </div> <!-- 结束当前详情编辑区域。 -->
            <div v-else-if="detailError" class="pd-empty pd-error" role="alert"> <!-- 显示读取失败并禁止默认配置被误提交。 -->
              <span>{{ detailError }}</span> <!-- 展示后端返回的读取错误。 -->
              <button type="button" class="pd-btn pd-btn-primary" @click="reloadProjectDetail">重新加载</button> <!-- 为读取失败提供恢复入口。 -->
            </div> <!-- 结束读取失败提示。 -->
            <template v-else-if="detailLoaded"> <!-- 只允许编辑成功读取的配置。 -->
              <div v-if="detailConflict" class="pd-conflict" role="alert"> <!-- 配置被外部修改后保留草稿并提供重载入口。 -->
                <span>配置文件已被修改，当前草稿尚未保存。请重新加载后再编辑。</span> <!-- 说明版本冲突及当前草稿状态。 -->
                <button type="button" class="pd-btn pd-btn-ghost" @click="reloadProjectDetail">重新加载</button> <!-- 经用户确认后读取最新文件。 -->
              </div> <!-- 结束文件版本冲突提示。 -->
              <section id="group-projects-panel" v-show="detailTab === 'projects'" role="tabpanel" aria-labelledby="group-projects-tab"> <!-- 切换页签时保留项目草稿。 -->
              <div class="pd-toolbar"> <!-- 组织脚本和路线添加入口。 -->
                <div class="pd-toolbar-row"> <!-- 排列同一类添加操作。 -->
                  <a-select v-model:value="selectedJsScript" show-search allow-clear class="pd-script-select" placeholder="选择本地 JS 脚本" :filter-option="filterSelectOption" :loading="jsScriptLoading" @focus="loadJsScripts" > <!-- 绑定选择控件并保留当前草稿值。 -->
                    <a-select-option v-for="script in jsScriptOptions" :key="script.name" :value="script.name"> <!-- 展示可选脚本或参数值。 -->
                      {{ script.label }} <!-- 显示当前操作状态或选项内容。 -->
                    </a-select-option> <!-- 结束当前详情编辑区域。 -->
                  </a-select> <!-- 结束当前详情编辑区域。 -->
                  <button class="pd-btn pd-btn-primary pd-add-btn" @click="addJsProject" :disabled="!selectedJsScript"> <!-- 触发对应操作并遵守可用状态。 -->
                    添加 JS <!-- 展示详情编辑内容。 -->
                  </button> <!-- 结束当前详情编辑区域。 -->
                </div> <!-- 结束当前详情编辑区域。 -->
                <div class="pd-toolbar-row"> <!-- 排列同一类添加操作。 -->
                  <button class="pd-route-drawer-btn" @click="openPathingDrawer" :disabled="pathingLoading"> <!-- 触发对应操作并遵守可用状态。 -->
                    {{ pathingLoading ? '读取路线中...' : '选择本地路线' }} <!-- 显示当前操作状态或选项内容。 -->
                    <span v-if="checkedPathingKeys.length > 0" class="pd-route-count">{{ checkedPathingRoutes.length }}</span> <!-- 展示详情编辑内容。 -->
                  </button> <!-- 结束当前详情编辑区域。 -->
                  <button class="pd-btn pd-btn-primary pd-add-btn" @click="addPathingProjects" :disabled="checkedPathingRoutes.length === 0"> <!-- 触发对应操作并遵守可用状态。 -->
                    添加路线 <!-- 展示详情编辑内容。 -->
                  </button> <!-- 结束当前详情编辑区域。 -->
                </div> <!-- 结束当前详情编辑区域。 -->
              </div> <!-- 结束当前详情编辑区域。 -->
              <div v-if="projectDetails.length === 0" class="pd-empty"> <!-- 显示空项目提示。 -->
                <div class="pd-empty-icon">📭</div> <!-- 展示详情编辑内容。 -->
                <span>暂无项目</span> <!-- 展示详情编辑内容。 -->
              </div> <!-- 结束当前详情编辑区域。 -->
            <div v-else class="pd-list"> <!-- 排列当前配置组的脚本项目。 -->
              <div v-for="(proj, pIdx) in projectDetails" :key="pIdx" class="pd-card"> <!-- 渲染单个脚本项目卡片。 -->
                <div class="pd-card-head"> <!-- 显示项目名称和状态。 -->
                  <div class="pd-card-title">{{ proj.name }}</div> <!-- 显示项目名称。 -->
                  <div class="pd-card-tags"> <!-- 排列项目标签。 -->
                    <span class="pd-tag pd-tag-index">#{{ proj.index }}</span> <!-- 展示项目序号类型或启用状态。 -->
                    <span class="pd-tag pd-tag-type">{{ proj.type }}</span> <!-- 展示项目序号类型或启用状态。 -->
                    <span class="pd-tag" :class="proj.status === 'Enabled' ? 'pd-tag-on' : 'pd-tag-off'">{{ proj.status }}</span> <!-- 展示项目序号类型或启用状态。 -->
                  </div> <!-- 结束当前详情编辑区域。 -->
                </div> <!-- 结束当前详情编辑区域。 -->
                <div class="pd-card-body"> <!-- 容纳脚本信息和编辑项。 -->
                  <div class="pd-info-grid"> <!-- 排列脚本基本信息。 -->
                    <div class="pd-info-item"> <!-- 展示一项脚本信息。 -->
                      <span class="pd-info-label">名称</span> <!-- 显示脚本信息名称。 -->
                      <span class="pd-info-value">{{ proj.name }}</span> <!-- 显示脚本信息内容。 -->
                    </div> <!-- 结束当前详情编辑区域。 -->
                    <div class="pd-info-item"> <!-- 展示一项脚本信息。 -->
                      <span class="pd-info-label">文件夹</span> <!-- 显示脚本信息名称。 -->
                      <span class="pd-info-value pd-info-mono">{{ proj.folderName }}</span> <!-- 显示脚本信息内容。 -->
                    </div> <!-- 结束当前详情编辑区域。 -->
                  </div> <!-- 结束当前详情编辑区域。 -->

                  <div class="pd-edit-section"> <!-- 组织项目可编辑属性。 -->
                    <div class="pd-edit-row"> <!-- 排列脚本属性和输入控件。 -->
                      <label>序号</label> <!-- 标识当前脚本编辑字段。 -->
                      <a-input-number v-model:value="proj.index" size="small" :min="0" class="pd-input" /> <!-- 将输入值同步到当前编辑状态。 -->
                    </div> <!-- 结束当前详情编辑区域。 -->
                    <div class="pd-edit-row"> <!-- 排列脚本属性和输入控件。 -->
                      <label>状态</label> <!-- 标识当前脚本编辑字段。 -->
                      <a-select v-model:value="proj.status" size="small" class="pd-input"> <!-- 绑定选择控件并保留当前草稿值。 -->
                        <a-select-option value="Enabled">Enabled</a-select-option> <!-- 展示可选脚本或参数值。 -->
                        <a-select-option value="Disabled">Disabled</a-select-option> <!-- 展示可选脚本或参数值。 -->
                      </a-select> <!-- 结束当前详情编辑区域。 -->
                    </div> <!-- 结束当前详情编辑区域。 -->
                    <div class="pd-edit-row pd-edit-row-switch"> <!-- 排列脚本属性和输入控件。 -->
                      <label>允许通知</label> <!-- 标识当前脚本编辑字段。 -->
                      <a-switch v-model:checked="proj.allowJsNotification" size="small" /> <!-- 通过开关修改脚本布尔参数。 -->
                    </div> <!-- 结束当前详情编辑区域。 -->
                  </div> <!-- 结束当前详情编辑区域。 -->

                  <div v-if="proj.jsScriptSettingsObject && Object.keys(proj.jsScriptSettingsObject).length > 0" class="pd-settings"> <!-- 展示脚本专属配置。 -->
                    <div class="pd-settings-head"> <!-- 标识脚本配置区域。 -->
                      <span class="pd-settings-icon">⚙️</span> <!-- 展示详情编辑内容。 -->
                      <span>脚本配置</span> <!-- 展示详情编辑内容。 -->
                    </div> <!-- 结束当前详情编辑区域。 -->
                    <div class="pd-settings-list"> <!-- 排列脚本自定义参数。 -->
                      <div v-for="(value, key) in proj.jsScriptSettingsObject" :key="key" class="pd-setting-item"> <!-- 渲染一个脚本参数。 -->
                        <label class="pd-setting-label" :title="key">{{ getSettingsLabel(proj.folderName, key) }}</label> <!-- 标识当前脚本编辑字段。 -->
                        <div class="pd-setting-control"> <!-- 容纳脚本参数输入控件。 -->
                          <a-select v-if="getSettingsType(proj.folderName, key) === 'select'" v-model:value="proj.jsScriptSettingsObject[key]" size="small" class="pd-input"> <!-- 绑定选择控件并保留当前草稿值。 -->
                            <a-select-option v-for="opt in getSettingsOptions(proj.folderName, key)" :key="opt" :value="opt">{{ opt }}</a-select-option> <!-- 展示可选脚本或参数值。 -->
                          </a-select> <!-- 结束当前详情编辑区域。 -->
                          <a-switch v-else-if="getSettingsType(proj.folderName, key) === 'checkbox' || typeof value === 'boolean'" v-model:checked="proj.jsScriptSettingsObject[key]" size="small" /> <!-- 通过开关修改脚本布尔参数。 -->
                          <a-input v-else v-model:value="proj.jsScriptSettingsObject[key]" size="small" class="pd-input" /> <!-- 将输入值同步到当前编辑状态。 -->
                        </div> <!-- 结束当前详情编辑区域。 -->
                      </div> <!-- 结束当前详情编辑区域。 -->
                    </div> <!-- 结束当前详情编辑区域。 -->
                  </div> <!-- 结束当前详情编辑区域。 -->
                </div> <!-- 结束当前详情编辑区域。 -->
              </div> <!-- 结束当前详情编辑区域。 -->
            </div> <!-- 结束当前详情编辑区域。 -->
              </section> <!-- 结束脚本项目页签。 -->
              <section id="group-settings-panel" v-show="detailTab === 'settings'" role="tabpanel" aria-labelledby="group-settings-tab"> <!-- 独立展示配置组自身的设置。 -->
                <GroupSettingsEditor v-model="groupConfigDraft" :original-value="groupConfigOriginal" :disabled="detailSaving" :errors="detailConfigErrors" /> <!-- 共享组设置草稿并显示保存校验结果。 -->
              </section> <!-- 结束配置组设置页签。 -->
            </template> <!-- 结束成功加载后的编辑区域。 -->
          </div> <!-- 结束当前详情编辑区域。 -->

          <div class="pd-footer"> <!-- 排列统一保存和取消入口。 -->
            <span v-if="detailDirty" class="pd-unsaved">有未保存的修改</span> <!-- 显示两个页签共同的待保存状态。 -->
            <button class="pd-btn pd-btn-ghost" :disabled="detailSaving" @click="closeProjectDetail">取消</button> <!-- 取消操作统一执行草稿保护。 -->
            <button class="pd-btn pd-btn-primary" @click="saveProjectDetail" :disabled="detailSaving || detailLoading || !detailLoaded"> <!-- 只有完整读取后才能统一保存。 -->
              <span v-if="detailSaving" class="pd-btn-spinner"></span> <!-- 展示详情编辑内容。 -->
              {{ detailSaving ? '保存中...' : '保存全部' }} <!-- 明确此操作同时保存脚本项目与配置组设置。 -->
            </button> <!-- 结束统一保存按钮。 -->
          </div> <!-- 结束当前详情编辑区域。 -->
        </div> <!-- 结束当前详情编辑区域。 -->
      </div> <!-- 结束当前详情编辑区域。 -->
    </transition> <!-- 结束当前详情编辑区域。 -->

    <a-drawer v-model:open="pathingDrawerOpen" title="选择本地地图追踪路线" :placement="pathingDrawerPlacement" :width="pathingDrawerWidth" :height="pathingDrawerHeight" class="pathing-drawer" > <!-- 根据视口方向与尺寸展示路线选择抽屉。 -->
      <div class="pathing-drawer-body"> <!-- 组织路线搜索和选择内容。 -->
        <a-input v-model:value="pathingSearchInput" placeholder="搜索文件夹或 JSON 文件" allow-clear class="pathing-search" /> <!-- 将输入值同步到当前编辑状态。 -->
        <div class="pathing-drawer-meta"> <!-- 显示路线来源和选中数量。 -->
          <span>来自 User\\AutoPathing</span> <!-- 展示详情编辑内容。 -->
          <span>{{ checkedPathingRoutes.length }} 条待添加</span> <!-- 展示详情编辑内容。 -->
        </div> <!-- 结束当前详情编辑区域。 -->
        <div v-if="pathingLoading" class="pathing-drawer-empty">正在读取本地路线...</div> <!-- 展示详情编辑内容。 -->
        <div v-else-if="pathingTreeData.length === 0" class="pathing-drawer-empty">未找到本地路线 JSON</div> <!-- 展示详情编辑内容。 -->
        <a-tree v-else v-model:checkedKeys="checkedPathingKeys" :expandedKeys="activePathingExpandedKeys" checkable :height="pathingTreeHeight" :virtual="true" :autoExpandParent="Boolean(pathingSearch)" :tree-data="pathingTreeData" :selectable="false" class="pathing-tree" @check="onPathingTreeCheck" @expand="onPathingTreeExpand" /> <!-- 使用虚拟树选择路线并同步展开状态。 -->
      </div> <!-- 结束当前详情编辑区域。 -->
      <template #footer> <!-- 提供路线抽屉底部操作区。 -->
        <div class="pathing-drawer-footer"> <!-- 排列路线确认和清空按钮。 -->
          <button class="pd-btn pd-btn-ghost" @click="clearPathingSelection">清空</button> <!-- 触发对应操作并遵守可用状态。 -->
          <button class="pd-btn pd-btn-primary" @click="confirmPathingDrawer" :disabled="checkedPathingRoutes.length === 0"> <!-- 触发对应操作并遵守可用状态。 -->
            选好了 <!-- 展示详情编辑内容。 -->
          </button> <!-- 结束当前详情编辑区域。 -->
        </div> <!-- 结束当前详情编辑区域。 -->
      </template> <!-- 结束当前详情编辑区域。 -->
    </a-drawer> <!-- 结束当前详情编辑区域。 -->
  </Teleport> <!-- 结束共享详情浮层挂载。 -->
</template> <!-- 结束共享详情模板。 -->
<script setup> // 共享弹窗独立管理编辑状态和视口生命周期。
import { onBeforeUnmount, onMounted, ref } from 'vue' // 引入组件状态和视口监听生命周期。
import { useListGroupsDetail } from '@/composables/useListGroupsDetail.js' // 复用项目、组设置和路线编辑逻辑。
import GroupSettingsEditor from './GroupSettingsEditor.vue' // 复用全部配置组设置表单。
const windowHeight = ref(typeof window === 'undefined' ? 720 : window.innerHeight) // 初始化抽屉使用的视口高度。
const windowWidth = ref(typeof window === 'undefined' ? 1280 : window.innerWidth) // 初始化抽屉使用的视口宽度。
const updateViewportSize = () => { // 在窗口变化时同步路线抽屉布局。
  windowHeight.value = window.innerHeight // 同步当前视口高度和虚拟树可用空间。
  windowWidth.value = window.innerWidth // 同步当前视口宽度和抽屉方向。
} // 结束视口同步方法。
onMounted(() => { // 仅在共享弹窗挂载期间监听窗口变化。
  updateViewportSize() // 挂载时校准初始视口尺寸。
  window.addEventListener('resize', updateViewportSize) // 保持手机旋转及窗口缩放后的抽屉尺寸准确。
}) // 结束挂载初始化。
onBeforeUnmount(() => window.removeEventListener('resize', updateViewportSize)) // 页面离开时移除监听，避免重复订阅。
const detail = useListGroupsDetail({ windowHeight, windowWidth }) // 向详情逻辑注入组件拥有的响应式视口。
const showProjectDetailModal = detail.showProjectDetailModal // 转发详情状态或操作供共享模板使用。
const detailGroupName = detail.detailGroupName // 转发详情状态或操作供共享模板使用。
const projectDetails = detail.projectDetails // 转发详情状态或操作供共享模板使用。
const detailLoading = detail.detailLoading // 转发详情状态或操作供共享模板使用。
const detailSaving = detail.detailSaving // 转发详情状态或操作供共享模板使用。
const detailTab = detail.detailTab // 绑定当前详情页签。
const detailLoaded = detail.detailLoaded // 绑定完整读取标记以控制保存按钮。
const detailError = detail.detailError // 绑定配置读取错误提示。
const detailConflict = detail.detailConflict // 绑定文件版本冲突及重载入口。
const detailDirty = detail.detailDirty // 绑定两个页签共用的未保存状态。
const detailConfigErrors = detail.detailConfigErrors // 绑定组设置字段校验结果。
const groupConfigDraft = detail.groupConfigDraft // 绑定可编辑的配置组草稿。
const groupConfigOriginal = detail.groupConfigOriginal // 绑定用于计算修改补丁的初始配置。
const closeProjectDetail = detail.closeProjectDetail // 统一处理关闭与丢弃草稿确认。
const reloadProjectDetail = detail.reloadProjectDetail // 统一处理读取失败与版本冲突后的重载。
const jsScriptOptions = detail.jsScriptOptions // 转发详情状态或操作供共享模板使用。
const jsScriptLoading = detail.jsScriptLoading // 转发详情状态或操作供共享模板使用。
const selectedJsScript = detail.selectedJsScript // 转发详情状态或操作供共享模板使用。
const pathingLoading = detail.pathingLoading // 转发详情状态或操作供共享模板使用。
const pathingDrawerOpen = detail.pathingDrawerOpen // 转发详情状态或操作供共享模板使用。
const checkedPathingKeys = detail.checkedPathingKeys // 转发详情状态或操作供共享模板使用。
const pathingSearchInput = detail.pathingSearchInput // 转发详情状态或操作供共享模板使用。
const pathingSearch = detail.pathingSearch // 转发详情状态或操作供共享模板使用。
const pathingDrawerPlacement = detail.pathingDrawerPlacement // 转发详情状态或操作供共享模板使用。
const pathingDrawerWidth = detail.pathingDrawerWidth // 转发详情状态或操作供共享模板使用。
const pathingDrawerHeight = detail.pathingDrawerHeight // 转发详情状态或操作供共享模板使用。
const pathingTreeHeight = detail.pathingTreeHeight // 转发详情状态或操作供共享模板使用。
const checkedPathingRoutes = detail.checkedPathingRoutes // 转发详情状态或操作供共享模板使用。
const pathingTreeData = detail.pathingTreeData // 转发详情状态或操作供共享模板使用。
const activePathingExpandedKeys = detail.activePathingExpandedKeys // 转发详情状态或操作供共享模板使用。
const loadJsScripts = detail.loadJsScripts // 转发详情状态或操作供共享模板使用。
const filterSelectOption = detail.filterSelectOption // 转发详情状态或操作供共享模板使用。
const openPathingDrawer = detail.openPathingDrawer // 转发详情状态或操作供共享模板使用。
const onPathingTreeCheck = detail.onPathingTreeCheck // 转发详情状态或操作供共享模板使用。
const onPathingTreeExpand = detail.onPathingTreeExpand // 转发详情状态或操作供共享模板使用。
const clearPathingSelection = detail.clearPathingSelection // 转发详情状态或操作供共享模板使用。
const confirmPathingDrawer = detail.confirmPathingDrawer // 转发详情状态或操作供共享模板使用。
const addJsProject = detail.addJsProject // 转发详情状态或操作供共享模板使用。
const addPathingProjects = detail.addPathingProjects // 转发详情状态或操作供共享模板使用。
const getSettingsLabel = detail.getSettingsLabel // 转发详情状态或操作供共享模板使用。
const getSettingsType = detail.getSettingsType // 转发详情状态或操作供共享模板使用。
const getSettingsOptions = detail.getSettingsOptions // 转发详情状态或操作供共享模板使用。
const saveProjectDetail = detail.saveProjectDetail // 转发详情状态或操作供共享模板使用。
const open = (groupName, tab = 'projects') => detail.openProjectDetail(groupName, tab) // 将目标组和初始页签交给带草稿确认的统一入口。
defineExpose({ open }) // 仅暴露父页面需要的打开方法。
</script> <!-- 结束共享详情交互逻辑。 -->
<style scoped> /* 将详情及路线样式封装在共享组件中。 */
.modal-overlay { position: fixed; top: 0; left: 0; width: 100%; height: 100%; background: rgba(0, 0, 0, 0.5); backdrop-filter: blur(10px) saturate(180%); z-index: 1000; display: flex; align-items: center; justify-content: center; padding: 20px; animation: overlayFade 0.3s ease; } /* 保持详情弹窗和路线控件布局。 */
@keyframes overlayFade { /* 按视口适配布局或定义弹窗动画。 */
  from { opacity: 0; } /* 保留动画起止位置和透明度。 */
  to { opacity: 1; } /* 保留动画起止位置和透明度。 */
} /* 结束当前布局或动画规则。 */
.fade-modal-enter-active, .fade-modal-leave-active { transition: opacity 0.3s ease; } /* 保持详情弹窗和路线控件布局。 */
.fade-modal-enter-from, .fade-modal-leave-to { opacity: 0; } /* 保持详情弹窗和路线控件布局。 */
/* ========== 项目详情弹窗 - 美化版 ========== */
.pd-overlay { padding: 16px; } /* 保持详情弹窗和路线控件布局。 */
.pd-dialog { background: #fff; width: 100%; max-width: 860px; max-height: 90vh; border-radius: 20px; display: flex; flex-direction: column; overflow: hidden; box-shadow: 0 24px 80px rgba(0, 0, 0, 0.18), 0 8px 24px rgba(255, 110, 180, 0.12); animation: pdSlideUp 0.35s cubic-bezier(0.16, 1, 0.3, 1); } /* 限制弹窗尺寸，内部内容独立滚动并保留入场动画。 */
@keyframes pdSlideUp { /* 按视口适配布局或定义弹窗动画。 */
  from { opacity: 0; transform: translateY(30px) scale(0.97); } /* 保留动画起止位置和透明度。 */
  to { opacity: 1; transform: translateY(0) scale(1); } /* 保留动画起止位置和透明度。 */
} /* 结束当前布局或动画规则。 */
.pd-header { display: flex; align-items: center; justify-content: space-between; padding: 18px 20px; background: linear-gradient(135deg, #ff6eb4 0%, #ff8cc8 100%); color: #fff; flex-shrink: 0; } /* 展示配置组标题和关闭入口。 */
.pd-header-info { display: flex; align-items: center; gap: 12px; } /* 排列配置组标题信息。 */
.pd-header-icon { font-size: 1.6rem; filter: drop-shadow(0 2px 4px rgba(0,0,0,0.15)); } /* 显示配置组图标。 */
.pd-title { margin: 0; font-size: 1.1rem; font-weight: 700; line-height: 1.3; } /* 显示完整配置组名称。 */
.pd-subtitle { font-size: 0.75rem; opacity: 0.85; } /* 显示当前项目数量。 */
.pd-close { background: rgba(255,255,255,0.2); border: none; color: #fff; width: 32px; height: 32px; border-radius: 50%; font-size: 1.2rem; cursor: pointer; display: flex; align-items: center; justify-content: center; transition: background 0.2s; flex-shrink: 0; } /* 保持详情弹窗和路线控件布局。 */
.pd-close:hover { background: rgba(255,255,255,0.35); } /* 保持详情弹窗和路线控件布局。 */
.pd-body { flex: 1; overflow-y: auto; padding: 16px; background: #faf5f8; } /* 保持详情弹窗和路线控件布局。 */
.pd-loading { display: flex; flex-direction: column; align-items: center; gap: 12px; padding: 50px 0; color: #999; font-size: 0.85rem; } /* 显示详情加载状态。 */
.pd-spinner { width: 32px; height: 32px; border: 3px solid #f0d0e0; border-top-color: #ff6eb4; border-radius: 50%; animation: pdSpin 0.8s linear infinite; } /* 显示加载动画。 */
@keyframes pdSpin { /* 按视口适配布局或定义弹窗动画。 */
  to { transform: rotate(360deg); } /* 保留动画起止位置和透明度。 */
} /* 结束当前布局或动画规则。 */
.pd-empty { display: flex; flex-direction: column; align-items: center; gap: 8px; padding: 50px 0; color: #bbb; font-size: 0.85rem; } /* 显示空项目提示。 */
.pd-empty-icon { font-size: 2.5rem; } /* 保持详情弹窗和路线控件布局。 */
.pd-toolbar { display: flex; flex-direction: column; gap: 10px; margin-bottom: 16px; padding: 12px; background: #fff7fb; border: 1px solid rgba(255, 110, 180, 0.16); border-radius: 14px; } /* 组织脚本和路线添加入口。 */
.pd-toolbar-row { display: flex; gap: 10px; } /* 排列同一类添加操作。 */
.pd-script-select { flex: 1; min-width: 0; } /* 保持详情弹窗和路线控件布局。 */
.pd-add-btn { flex-shrink: 0; } /* 保持详情弹窗和路线控件布局。 */
.pd-route-drawer-btn { flex: 1; min-width: 0; border: 1px solid #ffd0e2; background: #fff; color: #d63384; border-radius: 10px; padding: 9px 12px; cursor: pointer; font-weight: 700; text-align: left; transition: all 0.2s; } /* 保持详情弹窗和路线控件布局。 */
.pd-route-drawer-btn:hover:not(:disabled) { border-color: #ff8cc8; box-shadow: 0 3px 12px rgba(255, 110, 180, 0.14); } /* 保持详情弹窗和路线控件布局。 */
.pd-route-drawer-btn:disabled { cursor: not-allowed; opacity: 0.6; } /* 保持详情弹窗和路线控件布局。 */
.pd-route-count { float: right; min-width: 24px; padding: 1px 7px; border-radius: 999px; background: #ff6eb4; color: #fff; text-align: center; } /* 保持详情弹窗和路线控件布局。 */
.pathing-drawer-body { display: flex; flex-direction: column; gap: 12px; height: 100%; min-height: 0; } /* 组织路线搜索和选择内容。 */
.pathing-search { width: 100%; } /* 保持详情弹窗和路线控件布局。 */
.pathing-drawer-meta { display: flex; justify-content: space-between; gap: 12px; color: #999; font-size: 12px; } /* 显示路线来源和选中数量。 */
.pathing-drawer-empty { padding: 36px 12px; color: #999; text-align: center; background: #fff7fb; border: 1px dashed #ffc6dd; border-radius: 12px; } /* 保持详情弹窗和路线控件布局。 */
.pathing-tree { flex: 1; min-height: 0; padding: 10px; background: #fff7fb; border: 1px solid rgba(255, 110, 180, 0.16); border-radius: 12px; overflow: auto; } /* 保持详情弹窗和路线控件布局。 */
.pathing-tree :deep(.ant-tree-list), .pathing-tree :deep(.ant-tree-list-holder), .pathing-tree :deep(.ant-tree-list-holder-inner) { max-width: 100%; } /* 保持详情弹窗和路线控件布局。 */
.pathing-tree :deep(.ant-tree-treenode) { max-width: 100%; } /* 保持详情弹窗和路线控件布局。 */
.pathing-tree :deep(.ant-tree-node-content-wrapper) { min-width: 0; overflow: hidden; } /* 保持详情弹窗和路线控件布局。 */
.pathing-tree :deep(.ant-tree-title) { display: inline-block; max-width: 100%; overflow: hidden; text-overflow: ellipsis; vertical-align: top; white-space: nowrap; } /* 保持详情弹窗和路线控件布局。 */
.pathing-drawer-footer { display: flex; justify-content: flex-end; gap: 10px; } /* 排列路线确认和清空按钮。 */
.pathing-drawer :deep(.ant-drawer-body) { min-height: 0; overflow: hidden; } /* 保持详情弹窗和路线控件布局。 */
.pathing-drawer :deep(.ant-drawer-content) { overflow: hidden; } /* 保持详情弹窗和路线控件布局。 */
.pd-list { display: flex; flex-direction: column; gap: 14px; } /* 排列当前配置组的脚本项目。 */
.pd-card { background: #fff; border-radius: 14px; overflow: hidden; border: 1px solid #f0e0ea; transition: box-shadow 0.25s; } /* 渲染单个脚本项目卡片。 */
.pd-card:hover { box-shadow: 0 4px 20px rgba(255, 110, 180, 0.1); } /* 渲染单个脚本项目卡片。 */
.pd-card-head { padding: 14px 16px 10px; border-bottom: 1px solid #f8eef4; } /* 显示项目名称和状态。 */
.pd-card-title { font-weight: 700; font-size: 0.95rem; color: #333; word-break: break-all; line-height: 1.4; margin-bottom: 8px; } /* 显示项目名称。 */
.pd-card-tags { display: flex; flex-wrap: wrap; gap: 6px; } /* 排列项目标签。 */
.pd-tag { font-size: 0.7rem; padding: 2px 8px; border-radius: 6px; font-weight: 600; line-height: 1.6; } /* 展示项目序号类型或启用状态。 */
.pd-tag-index { background: #ff6eb4; color: #fff; } /* 保持详情弹窗和路线控件布局。 */
.pd-tag-type { background: #f0e0f6; color: #9b59b6; } /* 保持详情弹窗和路线控件布局。 */
.pd-tag-on { background: #e6f9ed; color: #27ae60; } /* 保持详情弹窗和路线控件布局。 */
.pd-tag-off { background: #fde8e8; color: #e74c3c; } /* 保持详情弹窗和路线控件布局。 */
.pd-card-body { padding: 14px 16px 16px; } /* 容纳脚本信息和编辑项。 */
.pd-info-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; margin-bottom: 14px; } /* 排列脚本基本信息。 */
.pd-info-item { background: #faf5f8; border-radius: 8px; padding: 8px 10px; } /* 展示一项脚本信息。 */
.pd-info-label { display: block; font-size: 0.7rem; color: #999; margin-bottom: 2px; } /* 显示脚本信息名称。 */
.pd-info-value { font-size: 0.82rem; color: #444; font-weight: 500; word-break: break-all; } /* 显示脚本信息内容。 */
.pd-info-mono { font-family: Consolas, monospace; font-size: 0.78rem; color: #888; } /* 保持详情弹窗和路线控件布局。 */
.pd-edit-section { display: flex; flex-direction: column; gap: 10px; margin-bottom: 14px; } /* 组织项目可编辑属性。 */
.pd-edit-row { display: flex; align-items: center; gap: 10px; } /* 排列脚本属性和输入控件。 */
.pd-edit-row label { flex-shrink: 0; width: 56px; font-size: 0.82rem; color: #666; text-align: right; } /* 排列脚本属性和输入控件。 */
.pd-edit-row .pd-input { flex: 1; } /* 排列脚本属性和输入控件。 */
.pd-edit-row-switch { justify-content: space-between; } /* 保持详情弹窗和路线控件布局。 */
.pd-edit-row-switch label { width: auto; } /* 保持详情弹窗和路线控件布局。 */
.pd-settings { border-top: 1px solid #f0e0ea; padding-top: 14px; } /* 展示脚本专属配置。 */
.pd-settings-head { display: flex; align-items: center; gap: 6px; font-size: 0.85rem; font-weight: 600; color: #d63384; margin-bottom: 12px; } /* 标识脚本配置区域。 */
.pd-settings-icon { font-size: 1rem; } /* 保持详情弹窗和路线控件布局。 */
.pd-settings-list { display: flex; flex-direction: column; gap: 12px; } /* 排列脚本自定义参数。 */
.pd-setting-item { display: flex; flex-direction: column; gap: 4px; } /* 渲染一个脚本参数。 */
.pd-setting-label { font-size: 0.8rem; color: #666; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } /* 展示脚本参数中文名称。 */
.pd-setting-control { width: 100%; } /* 容纳脚本参数输入控件。 */
.pd-setting-control .pd-input { width: 100%; } /* 容纳脚本参数输入控件。 */
.pd-footer { display: flex; justify-content: flex-end; gap: 10px; padding: 14px 20px; border-top: 1px solid #f0e0ea; background: #fff; flex-shrink: 0; } /* 排列统一保存和取消入口。 */
.pd-btn { border: none; cursor: pointer; font-weight: 600; font-size: 0.9rem; border-radius: 10px; padding: 9px 22px; transition: all 0.2s; display: inline-flex; align-items: center; gap: 6px; } /* 保持详情弹窗和路线控件布局。 */
.pd-btn:active { transform: scale(0.97); } /* 保持详情弹窗和路线控件布局。 */
.pd-btn:disabled { opacity: 0.6; cursor: not-allowed; } /* 保持详情弹窗和路线控件布局。 */
.pd-btn-ghost { background: #f5f0f3; color: #666; } /* 保持详情弹窗和路线控件布局。 */
.pd-btn-ghost:hover { background: #ebe3e8; } /* 保持详情弹窗和路线控件布局。 */
.pd-btn-primary { background: linear-gradient(135deg, #ff6eb4, #ff8cc8); color: #fff; box-shadow: 0 3px 12px rgba(255, 110, 180, 0.3); } /* 保持详情弹窗和路线控件布局。 */
.pd-btn-primary:hover:not(:disabled) { box-shadow: 0 5px 18px rgba(255, 110, 180, 0.4); transform: translateY(-1px); } /* 保持详情弹窗和路线控件布局。 */
.pd-btn-spinner { width: 14px; height: 14px; border: 2px solid rgba(255,255,255,0.3); border-top-color: #fff; border-radius: 50%; animation: pdSpin 0.7s linear infinite; } /* 保持详情弹窗和路线控件布局。 */
/* ========== 手机端适配 ========== */
@media (max-width: 480px) { /* 按视口适配布局或定义弹窗动画。 */
  .pd-overlay { padding: 0; align-items: flex-end; } /* 保持详情弹窗和路线控件布局。 */
  .pd-dialog { max-width: 100%; max-height: 95vh; border-radius: 20px 20px 0 0; animation: pdSlideUpMobile 0.3s ease-out; } /* 保持详情弹窗和路线控件布局。 */
  @keyframes pdSlideUpMobile { /* 按视口适配布局或定义弹窗动画。 */
    from { transform: translateY(100%); } /* 保留动画起止位置和透明度。 */
    to { transform: translateY(0); } /* 保留动画起止位置和透明度。 */
  } /* 结束当前布局或动画规则。 */
  .pd-header { padding: 16px; } /* 展示配置组标题和关闭入口。 */
  .pd-title { font-size: 1rem; } /* 显示完整配置组名称。 */
  .pd-body { padding: 12px; } /* 保持详情弹窗和路线控件布局。 */
  .pd-toolbar-row { flex-direction: column; } /* 排列同一类添加操作。 */
  .pathing-drawer-footer { flex-direction: row; gap: 8px; } /* 排列路线确认和清空按钮。 */
  .pathing-drawer-footer .pd-btn { flex: 1; justify-content: center; } /* 排列路线确认和清空按钮。 */
  .pd-info-grid { grid-template-columns: 1fr; } /* 排列脚本基本信息。 */
  .pd-edit-row label { width: 50px; font-size: 0.78rem; } /* 排列脚本属性和输入控件。 */
  .pd-footer { padding: 12px 16px; padding-bottom: calc(12px + env(safe-area-inset-bottom)); } /* 排列统一保存和取消入口。 */
  .pd-btn { padding: 10px 20px; font-size: 0.85rem; flex: 1; justify-content: center; } /* 保持详情弹窗和路线控件布局。 */
  .pathing-drawer :deep(.ant-drawer-content-wrapper) { border-radius: 18px 18px 0 0; overflow: hidden; } /* 保持详情弹窗和路线控件布局。 */
  .pathing-drawer :deep(.ant-drawer-header) { padding: 12px 16px; } /* 保持详情弹窗和路线控件布局。 */
  .pathing-drawer :deep(.ant-drawer-title) { font-size: 14px; } /* 保持详情弹窗和路线控件布局。 */
  .pathing-drawer :deep(.ant-drawer-body) { padding: 12px 14px; } /* 保持详情弹窗和路线控件布局。 */
  .pathing-drawer :deep(.ant-drawer-footer) { padding: 10px 14px calc(10px + env(safe-area-inset-bottom)); } /* 保持详情弹窗和路线控件布局。 */
  .pathing-drawer-body { gap: 8px; } /* 组织路线搜索和选择内容。 */
  .pathing-drawer-meta { font-size: 11px; } /* 显示路线来源和选中数量。 */
  .pathing-tree { padding: 6px; border-radius: 10px; } /* 保持详情弹窗和路线控件布局。 */
  .pathing-tree :deep(.ant-tree-indent-unit) { width: 12px; } /* 保持详情弹窗和路线控件布局。 */
  .pathing-tree :deep(.ant-tree-switcher), .pathing-tree :deep(.ant-tree-checkbox) { flex-shrink: 0; } /* 保持详情弹窗和路线控件布局。 */
} /* 结束当前布局或动画规则。 */
@media (min-width: 481px) and (max-width: 768px) { /* 按视口适配布局或定义弹窗动画。 */
  .pd-dialog { max-width: 520px; } /* 保持详情弹窗和路线控件布局。 */
} /* 结束当前布局或动画规则。 */
.pd-tabs { display: flex; gap: 8px; padding: 12px 20px 0; background: #fff; flex-shrink: 0; border-bottom: 1px solid #f0e0ea; } /* 保持详情弹窗和路线控件布局。 */
/* 将页签固定在可滚动内容上方。 */
.pd-tabs button { border: 0; border-bottom: 3px solid transparent; border-radius: 8px 8px 0 0; padding: 12px 16px; color: #746775; background: transparent; font: inherit; font-size: 14px; cursor: pointer; } /* 保持详情弹窗和路线控件布局。 */
/* 提供易于点击的页签按钮。 */
.pd-tabs button.active { color: #c82d79; border-bottom-color: #e95499; background: #fff5fa; font-weight: 700; } /* 保持详情弹窗和路线控件布局。 */
/* 标识当前编辑页签。 */
.pd-tabs button:focus-visible { outline: 2px solid #e95499; outline-offset: -2px; } /* 保持详情弹窗和路线控件布局。 */
/* 支持键盘聚焦时识别页签。 */
.pd-tabs button span { margin-left: 5px; font-size: 12px; opacity: .8; } /* 保持详情弹窗和路线控件布局。 */
/* 弱化项目数量及校验状态。 */
.pd-unsaved { margin-right: auto; color: #a16935; font-size: 12px; align-self: center; } /* 保持详情弹窗和路线控件布局。 */
/* 在统一保存区提示草稿状态。 */
.pd-error { color: #b73d5a; gap: 18px; overflow-wrap: anywhere; } /* 保持详情弹窗和路线控件布局。 */
/* 保证长错误信息也能在窄屏内展示。 */
.pd-conflict { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 12px; margin-bottom: 14px; border: 1px solid #efd3a6; border-radius: 10px; background: #fff9ed; color: #85581e; font-size: 13px; } /* 保持详情弹窗和路线控件布局。 */
/* 在版本冲突时显示可恢复的保存状态。 */
.pd-conflict .pd-btn { white-space: nowrap; padding: 8px 12px; font-size: 12px; } /* 保持详情弹窗和路线控件布局。 */
/* 保持重载入口清晰可见。 */
@media (max-width: 640px) { /* 按视口适配布局或定义弹窗动画。 */
  /* 调整手机端页签与保存栏。 */
  .pd-tabs { padding: 6px 12px 0; gap: 4px; } /* 保持详情弹窗和路线控件布局。 */
  /* 节省窄屏水平空间。 */
  .pd-tabs button { flex: 1; padding: 12px 6px; font-size: 13px; } /* 保持详情弹窗和路线控件布局。 */
  /* 保持两个页签等宽且便于触摸。 */
  .pd-footer { flex-wrap: wrap; } /* 排列统一保存和取消入口。 */
  /* 避免未保存提示挤压按钮。 */
  .pd-unsaved { flex-basis: 100%; margin: 0; text-align: right; } /* 保持详情弹窗和路线控件布局。 */
  /* 在手机端独占一行显示草稿提示。 */
  .pd-conflict { align-items: flex-start; flex-direction: column; } /* 保持详情弹窗和路线控件布局。 */
  /* 让冲突提示与按钮适配窄屏。 */
} /* 结束当前布局或动画规则。 */
/* 结束手机端编辑布局。 */
* { box-sizing: border-box; -webkit-tap-highlight-color: transparent; } /* 让共享弹窗尺寸与触摸反馈不依赖父页面。 */
.pd-overlay, .pathing-drawer { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif; } /* 挂载到页面外后仍沿用调度页面字体。 */
.pd-header-info { min-width: 0; } /* 允许完整配置组名称在窄屏内收缩。 */
.pd-title { overflow-wrap: anywhere; } /* 子目录或长组名换行展示，避免挤出关闭按钮。 */
</style> <!-- 结束共享详情样式。 -->

<style>
/* 暗色主题使用望月靛蓝玻璃面板与星海蓝高亮，保留原有布局与交互。 */
html[data-theme="dark"] .pd-dialog{background:var(--abgi-surface-solid, #1b2540);color:var(--abgi-text, #e3e9f6);box-shadow:var(--abgi-shadow)}
html[data-theme="dark"] .pd-dialog :is(.pd-header,.pd-footer,.pd-tabs,.pd-card){background:var(--abgi-surface-solid, #1b2540);border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .pd-dialog .pd-body{background:var(--abgi-bg-gradient, #141c30)}
html[data-theme="dark"] .pd-dialog :is(.pd-toolbar,.pd-route-drawer-btn,.pd-info-item,.pd-btn-ghost,.pd-btn-primary,.pd-conflict){background:var(--abgi-surface-2, rgba(24, 35, 62, 0.72));border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));color:var(--abgi-text, #e3e9f6);box-shadow:none}
html[data-theme="dark"] .pd-dialog :is(.pd-card-title,.pd-info-value,.pd-settings-head){color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .pd-dialog :is(.pd-loading,.pd-empty,.pd-info-label,.pd-info-mono,.pd-edit-row label,.pd-setting-label,.pd-tabs button){color:var(--abgi-text-secondary, #93a2c3)}
html[data-theme="dark"] .pd-dialog :is(.pd-unsaved,.pd-conflict){color:#ffd666}
html[data-theme="dark"] .pd-dialog .pd-error{color:#ff7875}
html[data-theme="dark"] .pathing-drawer :is(.ant-drawer-content,.ant-drawer-header,.ant-drawer-body,.ant-drawer-footer,.pathing-tree,.pathing-drawer-empty){background:var(--abgi-surface-solid, #1b2540);border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));color:var(--abgi-text, #e3e9f6)}

html[data-theme="dark"] .pd-dialog :is(.pd-close,.pd-route-count,.pd-tag-index,.pd-tag-type,.pd-tag-on,.pd-tag-off){background:var(--abgi-surface-hover, rgba(170, 195, 245, 0.12));color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .pd-dialog .pd-tag-on{color:#95de64}
html[data-theme="dark"] .pd-dialog .pd-tag-off{color:#ff7875}
html[data-theme="dark"] .pd-dialog :is(.pd-card-head,.pd-settings){border-color:var(--abgi-border, rgba(160, 185, 235, 0.22))}
html[data-theme="dark"] .pd-dialog :is(.pd-btn-ghost:hover,.pd-route-drawer-btn:hover:not(:disabled),.pd-btn-primary:hover:not(:disabled),.pd-card:hover){background:var(--abgi-surface-hover, rgba(170, 195, 245, 0.12));border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));color:var(--abgi-text, #e3e9f6);box-shadow:none}
html[data-theme="dark"] .pd-dialog .pd-spinner{border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));border-top-color:var(--abgi-accent, #1668dc)}
html[data-theme="dark"] .pathing-drawer :is(.ant-tree,.ant-drawer-title,.ant-drawer-close){background:transparent;color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .pathing-drawer .pathing-drawer-meta{color:var(--abgi-text-secondary, #93a2c3)}
html[data-theme="dark"] .pathing-drawer .ant-tree .ant-tree-node-content-wrapper:is(:hover,.ant-tree-node-selected){background:var(--abgi-surface-hover, rgba(170, 195, 245, 0.12));color:var(--abgi-text, #e3e9f6)}
/* 详情卡片使用玻璃表面，主操作和选中页签使用冷蓝强调。 */
html[data-theme="dark"] .pd-dialog .pd-card{background:var(--abgi-surface, rgba(34, 48, 82, 0.52));backdrop-filter:blur(12px);box-shadow:var(--abgi-shadow)}
html[data-theme="dark"] .pd-dialog :is(.pd-btn-primary,.pd-tabs button.active){background:var(--abgi-accent-soft, rgba(22, 104, 220, 0.22));border-color:var(--abgi-accent, #1668dc);color:var(--abgi-accent-text, #7fb2ff)}
</style>
