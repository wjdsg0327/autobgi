<template> <!-- 展示配置组自身的设置编辑器。 -->
  <div class="group-settings-editor"> <!-- 容纳帮助说明和全部设置分区。 -->
    <p class="settings-intro">设置作用于当前配置组。折叠分类可查找更多选项，关闭功能会保留已有参数。</p> <!-- 说明设置范围和开关行为。 -->
    <a-alert v-if="Object.keys(displayErrors).length" type="error" show-icon message="部分设置需要检查，请查看标红的配置项。" class="settings-error-summary" /> <!-- 汇总显示当前编辑错误。 -->
    <a-collapse v-model:activeKey="activeSections" :bordered="false" class="settings-sections"> <!-- 为长表单提供可独立展开的分类。 -->
      <a-collapse-panel v-for="section in groupSettingSections" :key="section.id" :header="section.title"> <!-- 按原生设置场景组织配置项。 -->
        <p v-if="section.description" class="section-description">{{ section.description }}</p> <!-- 解释整个分区的行为。 -->
        <div v-for="field in visibleFields(section)" :key="field.path" class="setting-row" :class="{ 'has-error': displayErrors[field.path] }" :data-setting-path="field.path"> <!-- 通过稳定路径标识每个配置项。 -->
          <div class="setting-copy"> <!-- 将字段名称和帮助说明放在一起。 -->
            <label :for="inputId(field)" class="setting-label">{{ field.label }}<span v-if="field.unit" class="setting-unit">（{{ field.unit }}）</span></label> <!-- 使用稳定编号关联标签和输入控件。 -->
            <p v-if="field.help" :id="helpId(field)" class="setting-help">{{ field.help }}</p> <!-- 为字段提供中文帮助和特殊值说明。 -->
          </div> <!-- 结束字段说明区域。 -->
          <div class="setting-control" :class="{ 'boolean-control': field.type === 'boolean' }"> <!-- 在右侧显示对应类型的输入控件。 -->
            <a-switch v-if="field.type === 'boolean'" :id="inputId(field)" :checked="valueOf(field) === true" :disabled="fieldDisabled(field)" :aria-describedby="descriptionIds(field)" checked-children="开启" un-checked-children="关闭" @change="changeField(field, $event)" /> <!-- 用布尔开关编辑原生布尔值。 -->
            <a-select v-else-if="field.options || field.dynamicOptions" :id="inputId(field)" :value="valueOf(field)" :options="optionsFor(field)" :disabled="fieldDisabled(field)" :loading="Boolean(field.dynamicOptions) && strategiesLoading" :show-search="Boolean(field.dynamicOptions)" option-filter-prop="label" :status="displayErrors[field.path] ? 'error' : undefined" :aria-describedby="descriptionIds(field)" :aria-invalid="Boolean(displayErrors[field.path])" @change="changeField(field, $event)" @dropdown-visible-change="opened => onDropdown(field, opened)" /> <!-- 保持字符串和数字枚举各自的值类型。 -->
            <a-input-number v-else-if="field.type === 'number'" :id="inputId(field)" :value="valueOf(field)" :disabled="fieldDisabled(field)" :precision="field.integer ? 0 : undefined" :step="field.integer ? 1 : field.path.endsWith('paimonEndCheckDelay') ? 0.05 : 0.1" :placeholder="field.nullable ? '留空使用默认行为' : '请输入数字'" :status="displayErrors[field.path] ? 'error' : undefined" :aria-describedby="descriptionIds(field)" :aria-invalid="Boolean(displayErrors[field.path])" @change="changeField(field, $event)" /> <!-- 用数字输入保留小数和可空整数值。 -->
            <a-input v-else :id="inputId(field)" :value="valueOf(field) ?? ''" :disabled="fieldDisabled(field)" :placeholder="field.nullable ? '可留空' : undefined" :status="displayErrors[field.path] ? 'error' : undefined" :aria-describedby="descriptionIds(field)" :aria-invalid="Boolean(displayErrors[field.path])" allow-clear @update:value="changeField(field, $event)" /> <!-- 文本和数字字符串均按原生字符串类型保存。 -->
            <p v-if="displayErrors[field.path]" :id="errorId(field)" class="setting-error" role="alert">{{ displayErrors[field.path] }}</p> <!-- 把校验错误关联到具体输入控件。 -->
            <div v-if="field.dynamicOptions && strategiesError" class="strategy-error" role="status"> <!-- 保留当前策略并显示选项加载失败。 -->
              <span>{{ strategiesError }}</span> <!-- 给出可理解的策略加载错误。 -->
              <button type="button" :disabled="strategiesLoading || disabled" @click="loadStrategies">重新加载</button> <!-- 允许用户重新读取策略列表。 -->
            </div> <!-- 结束策略加载错误区域。 -->
          </div> <!-- 结束字段输入区域。 -->
        </div> <!-- 结束单个字段行。 -->
      </a-collapse-panel> <!-- 结束当前设置分区。 -->
    </a-collapse> <!-- 结束设置分区折叠容器。 -->
  </div> <!-- 结束配置组设置编辑器。 -->
</template> <!-- 结束设置编辑器模板。 -->
<script setup> // 配置组设置编辑器的交互逻辑。
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue' // 引入响应式状态和生命周期函数。
import { apiMethods } from '@/utils/api' // 使用现有鉴权与错误处理接口读取策略。
import { getGroupConfigField, groupSettingSections, isGroupFieldVisible, updateGroupConfigField, validateGroupConfigPatch } from './groupSettingsSchema.mjs' // 复用原生字段定义与配置联动。
const props = defineProps({ modelValue: { type: Object, required: true }, originalValue: { type: Object, required: true }, disabled: { type: Boolean, default: false }, errors: { type: Object, default: () => ({}) } }) // 接收父组件的草稿快照和保存校验结果。
const emit = defineEmits(['update:modelValue']) // 只通过新对象通知父组件配置发生变化。
const activeSections = ref(['pathing']) // 默认展开常用的地图追踪设置。
const touched = ref(new Set()) // 只为用户编辑过的字段即时显示错误。
const submitted = ref(false) // 提交检查后显示所有本次修改的错误。
const externalErrorValues = ref({}) // 记录父组件错误到达时各字段的值以识别过期错误。
const strategies = ref(['根据队伍自动选择', '自动连招（实验）']) // 网络请求完成前保留原生固定策略选项。
const strategiesLoading = ref(false) // 显示策略选项读取状态。
const strategiesError = ref('') // 存储可直接显示的策略选项错误。
let strategyRequest = 0 // 使用递增标识丢弃过期的列表请求。
let disposed = false // 在卸载后停止更新组件状态。
const localErrors = computed(() => validateGroupConfigPatch(props.originalValue, props.modelValue)) // 从当前草稿计算本次变化的校验结果。
const activeExternalErrors = computed(() => Object.fromEntries(Object.entries(props.errors).filter(([path]) => externalErrorValues.value[path] === JSON.stringify(getGroupConfigField(props.modelValue, path))))) // 只保留对应字段自错误到达后仍未改变的外部错误。
const displayErrors = computed(() => ({ ...Object.fromEntries(Object.entries(localErrors.value).filter(([path]) => submitted.value || touched.value.has(path) || Object.hasOwn(props.errors, path))), ...activeExternalErrors.value })) // 字段被修改后用实时校验替代旧错误，同时保留其他字段反馈。
const inputId = field => `group-setting-${field.path.replaceAll('.', '-')}` // 根据配置路径生成稳定输入编号。
const helpId = field => `${inputId(field)}-help` // 为帮助文本生成独立编号。
const errorId = field => `${inputId(field)}-error` // 为错误消息生成独立编号。
const descriptionIds = field => [field.help ? helpId(field) : '', displayErrors.value[field.path] ? errorId(field) : ''].filter(Boolean).join(' ') || undefined // 将帮助与错误一起提供给辅助阅读工具。
const valueOf = field => getGroupConfigField(props.modelValue, field.path) // 读取草稿中的字段值。
const visibleFields = section => section.fields.filter(field => isGroupFieldVisible(field, props.modelValue) || displayErrors.value[field.path]) // 保留错误字段以便修复隐藏配置。
const fieldDisabled = field => props.disabled || (field.disabledWhen === 'noGuardian' && !getGroupConfigField(props.modelValue, 'pathingConfig.autoFightConfig.guardianAvatar')) // 与原生保持盾奶位未指定时禁用技能控制。
const optionsFor = field => { // 构建枚举或动态策略的可选值列表。
  const options = field.dynamicOptions ? strategies.value.map(value => ({ value, label: value })) : [...field.options] // 保持选项原始值类型。
  const value = valueOf(field) // 检查当前配置是否含有旧版或已不存在的选项。
  if (value !== undefined && !options.some(option => option.value === value)) options.push({ value, label: `当前值：${String(value)}` }) // 显示并保留已有未知枚举或丢失的策略名称。
  return options // 返回当前字段完整的选项列表。
} // 结束选项构建函数。
const changeField = (field, value) => { // 将单个控件的更新转换成完整的新草稿。
  if (fieldDisabled(field)) return // 忽略禁用状态下的交互事件。
  const nextValue = field.nullable && value === '' ? null : value // 清空可空料理名称时保存原生空值。
  const next = updateGroupConfigField(props.modelValue, field.path, nextValue) // 应用原生互斥和距离联动。
  touched.value = new Set([...touched.value, field.path]) // 记录用户直接修改过的配置项。
  emit('update:modelValue', next) // 由父组件管理唯一的可保存草稿。
} // 结束字段更新处理。
const loadStrategies = async () => { // 每次需要时重新读取主机上的战斗策略。
  const request = ++strategyRequest // 标记当前异步请求的有效顺序。
  strategiesLoading.value = true // 显示列表读取状态。
  strategiesError.value = '' // 新请求开始时清除旧错误。
  try { // 统一处理接口返回和网络错误。
    const response = await apiMethods.getGroupConfigOptions() // 使用共享接口读取配置组选项。
    const data = response?.data ?? response // 同时兼容已解包和标准响应对象。
    if (data?.status !== 'success' || !Array.isArray(data.combatStrategies)) throw new Error(data?.msg || data?.message || '战斗策略列表加载失败') // 优先显示后端返回的中文错误且不清空现有选项。
    if (!disposed && request === strategyRequest) strategies.value = [...new Set(['根据队伍自动选择', '自动连招（实验）', ...data.combatStrategies.filter(value => typeof value === 'string')])] // 去重并保留原生固定选项。
  } catch (error) { // 列表读取失败不影响已有设置编辑。
    if (!disposed && request === strategyRequest) strategiesError.value = error?.msg || error?.message || error?.error || '战斗策略列表加载失败，请重试' // 兼容后端错误字段并保留现有选项。
  } finally { // 仅由当前请求结束加载状态。
    if (!disposed && request === strategyRequest) strategiesLoading.value = false // 防止过期请求覆盖后续加载状态。
  } // 结束选项读取请求。
} // 结束策略加载函数。
const onDropdown = (field, opened) => { if (opened && field.dynamicOptions && !props.disabled) loadStrategies() } // 与原生一致在每次展开策略下拉时重新扫描。
const revealErrors = errors => { // 自动展开包含错误字段的分区。
  const sections = groupSettingSections.filter(section => section.fields.some(field => errors[field.path])).map(section => section.id) // 找出需要让用户看到的错误分区。
  activeSections.value = [...new Set([...activeSections.value, ...sections])] // 保持已展开分区并追加错误分区。
} // 结束错误分区展开函数。
const validate = () => { // 向父组件提供保存前的表单验证接口。
  submitted.value = true // 提交时完整展示本次编辑中的错误。
  const errors = { ...localErrors.value, ...activeExternalErrors.value } // 排除已修改字段对应的旧服务端错误。
  revealErrors(errors) // 自动打开所有需要修改的分区。
  return Object.keys(errors).length === 0 // 仅当表单无错误时允许继续保存。
} // 结束公开校验函数。
watch(() => props.errors, errors => { externalErrorValues.value = Object.fromEntries(Object.keys(errors).map(path => [path, JSON.stringify(getGroupConfigField(props.modelValue, path))])); revealErrors(errors) }, { deep: true, immediate: true }) // 接收新外部错误时逐项快照并展开相关分区。
watch(() => props.originalValue, () => { touched.value = new Set(); submitted.value = false }) // 切组或保存成功后清除上一份草稿的交互状态。
onMounted(loadStrategies) // 首次打开编辑器时准备真实的战斗策略列表。
onBeforeUnmount(() => { disposed = true; strategyRequest += 1 }) // 卸载后忽略尚未完成的异步请求。
defineExpose({ validate }) // 公开父组件保存动作需要的校验方法。
</script> <!-- 结束交互脚本。 -->
<style scoped> /* 配置组设置在桌面和移动端共用的布局样式。 */
.group-settings-editor { color: #524656; min-width: 0; } /* 与工作台的柔和配色保持一致。 */
.settings-intro { margin: 0 0 18px; color: #8b788a; font-size: 13px; line-height: 1.75; } /* 让范围说明易读但不抢占视觉重点。 */
.settings-error-summary { margin-bottom: 16px; } /* 将错误提示与分类面板分隔。 */
.settings-sections { background: transparent; } /* 让外层详情面板统一控制背景。 */
.settings-sections :deep(.ant-collapse-item) { margin-bottom: 12px; border: 1px solid #f0e4ed; border-radius: 14px !important; overflow: hidden; background: #fff; } /* 将长表单组织为清晰的折叠卡片。 */
.settings-sections :deep(.ant-collapse-header) { align-items: center !important; padding: 15px 18px !important; color: #715266 !important; font-weight: 600; background: #fff8fb; } /* 突出可点击的分类标题。 */
.settings-sections :deep(.ant-collapse-content-box) { padding: 0 18px 8px !important; } /* 保持分类内部紧凑一致的边距。 */
.section-description { color: #8b788a; font-size: 12px; line-height: 1.7; margin: 14px 0 0; } /* 展示分区级别的补充说明。 */
.setting-row { display: grid; grid-template-columns: minmax(0, 1fr) minmax(190px, 42%); align-items: center; gap: 18px; padding: 17px 0; border-bottom: 1px solid #f4edf2; } /* 为说明和输入提供稳定的两列布局。 */
.setting-row:last-of-type { border-bottom: 0; } /* 去掉分区末尾多余的分隔线。 */
.setting-copy { min-width: 0; } /* 允许帮助文本在窄空间正常换行。 */
.setting-label { font-size: 13px; font-weight: 550; line-height: 1.6; color: #594756; overflow-wrap: anywhere; } /* 保持字段名称清楚且不会溢出。 */
.setting-unit { color: #967f91; font-size: 12px; font-weight: 400; } /* 将单位与字段名称作轻量区分。 */
.setting-help { margin: 5px 0 0; font-size: 12px; color: #988394; line-height: 1.65; overflow-wrap: anywhere; } /* 保证长帮助说明可以自然换行。 */
.setting-control { min-width: 0; } /* 防止宽下拉项撑开整个详情面板。 */
.setting-control > :deep(.ant-select), .setting-control > :deep(.ant-input-number) { width: 100%; } /* 统一下拉和数字控件的宽度。 */
.boolean-control { justify-self: end; text-align: right; } /* 让布尔开关排列整齐。 */
.has-error .setting-label { color: #bb364b; } /* 将有问题的字段标签同步标红。 */
.setting-error { margin: 6px 0 0; color: #bb364b; font-size: 12px; line-height: 1.5; } /* 展示明确且贴近控件的错误反馈。 */
.strategy-error { margin-top: 7px; color: #aa6b3d; font-size: 12px; line-height: 1.6; } /* 将可重试的策略读取错误与校验错误区分。 */
.strategy-error button { padding: 0; margin-left: 8px; border: 0; background: none; color: #b34d80; cursor: pointer; text-decoration: underline; } /* 提供轻量的选项加载重试入口。 */
.strategy-error button:disabled { opacity: 0.5; cursor: default; } /* 表示加载过程中不能重复点击重试。 */
@media (max-width: 640px) { /* 在手机上采用字段说明在上输入在下的布局。 */
  .settings-sections :deep(.ant-collapse-content-box) { padding: 0 14px 6px !important; } /* 在小屏上适当缩小卡片内边距。 */
  .setting-row { grid-template-columns: minmax(0, 1fr); gap: 10px; padding: 15px 0; } /* 避免双列内容挤压输入控件。 */
  .setting-row:has(.boolean-control) { grid-template-columns: minmax(0, 1fr) auto; gap: 12px; } /* 简单开关仍保持名称与控件并排。 */
  .setting-label { font-size: 13px; } /* 保持手机端字段名称的易读尺寸。 */
  .setting-control { width: 100%; } /* 让文本和数字输入占满可用宽度。 */
  .boolean-control { width: auto; } /* 避免布尔开关被拉伸到整行。 */
} /* 结束移动端布局规则。 */
</style> <!-- 结束配置组设置样式。 -->

<style>
/* 暗色主题使用望月靛蓝玻璃面板与星海蓝高亮，保留原有布局与交互。 */
html[data-theme="dark"] .group-settings-editor{color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .group-settings-editor .settings-sections .ant-collapse-item{background:var(--abgi-surface, rgba(34, 48, 82, 0.52));border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));backdrop-filter:blur(12px);box-shadow:var(--abgi-shadow)}
html[data-theme="dark"] .group-settings-editor .settings-sections .ant-collapse-header{background:var(--abgi-surface-2, rgba(24, 35, 62, 0.72));color:var(--abgi-text, #e3e9f6)!important}
html[data-theme="dark"] .group-settings-editor .settings-sections .ant-collapse-content{background:var(--abgi-surface, rgba(34, 48, 82, 0.52));border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .group-settings-editor .setting-row{border-color:var(--abgi-separator, rgba(160, 185, 235, 0.14))}
html[data-theme="dark"] .group-settings-editor .setting-label{color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .group-settings-editor :is(.settings-intro,.section-description,.setting-unit,.setting-help){color:var(--abgi-text-secondary, #93a2c3)}
html[data-theme="dark"] .group-settings-editor :is(.has-error .setting-label,.setting-error){color:#ff7875}

html[data-theme="dark"] .group-settings-editor .strategy-error{color:#ffd666}
html[data-theme="dark"] .group-settings-editor .strategy-error button{color:var(--abgi-text, #e3e9f6)}

</style>
