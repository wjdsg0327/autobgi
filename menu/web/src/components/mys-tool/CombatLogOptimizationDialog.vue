<template>
    <!-- 定位、分析和预览均不写入；只有第二次确认才提交服务端保存凭证。 -->
    <a-modal :open="true" title="优化 JSON 策略" :width="'min(1320px, 96vw)'" :footer="null" :mask-closable="false" :closable="!saving" :keyboard="!saving" @cancel="close">
        <div class="optimization-dialog">
            <!-- 明确分析日志来源、搜索无关性和路径选择规则。 -->
            <p>配置组：{{ snapshot.groupName }} · 第 {{ snapshot.segmentIndex + 1 }} 次执行 · {{ snapshot.sourceFileName }}</p>
<!--            <a-alert type="info" show-icon message="日志中的策略名称对应 JSON 的 Info.Name，不是文件名。扫描 User/AutoFight 并精确匹配该字段，动作数不作为匹配条件；分析和取消不会修改文件。" />&lt;!&ndash; 明确按内容名称匹配，保留真实文件路径供用户核对 &ndash;&gt;-->
            <a-alert v-if="scanWarnings.length" type="warning" show-icon message="部分 JSON 文件未参与名称匹配"><template #description><ul><li v-for="(warning, index) in scanWarnings" :key="index">{{ warning }}</li></ul></template></a-alert><!-- 无效或超限文件单独提示，避免误报为确定不存在 -->
            <div v-if="loading" class="optimization-loading" role="status"><a-spin /><span>{{ phase === 'locate' ? '正在识别和定位策略文件...' : '正在结合原策略分析日志，最长约 5 分钟...' }}</span></div><!-- 用独立状态文本确保读屏和非嵌套加载组件均能显示分析进度 -->
            <!-- 相同 Info.Name 可以来自不同文件名或子目录，必须展示真实路径供用户选择。 -->
            <div v-if="candidates.length && !result" class="optimization-candidates">
                <p>请选择本次需要优化的json策略文件。</p>
                <label v-for="(candidate, index) in candidates" :key="`${candidate.strategyName}-${candidate.fileName}-${index}`" class="optimization-candidate">
                    <input v-model="selectedFile" type="radio" name="combat-optimization-file" :value="candidate.fileName" :disabled="loading || !!candidate.error" />
                    <span>日志策略名称：{{ candidate.strategyName }}<br />{{ candidate.fileName ? `真实文件：User/AutoFight/${candidate.fileName}` : '未找到精确匹配的文件' }}<small v-if="candidate.error">{{ candidate.error }}</small></span>
                </label>
            </div>
            <a-alert v-if="error" :type="errorType" show-icon :message="error" />
            <!-- 澄清后允许用户补充站场时长、动作次数或漏放目标，再复用同一日志重新分析。 -->
            <div v-if="candidates.length && !result" class="optimization-instruction">
                <label class="optimization-instruction-label" for="combat-optimization-instruction">补充优化要求（可选）</label>
                <a-textarea
                    id="combat-optimization-instruction"
                    v-model:value="optimizationInstruction"
                    :rows="3"
                    :maxlength="8000"
                    show-count
                    placeholder="例如：允许奥黛塔连续站场攻击 3 秒；或每执行 4 次“奥黛塔站场”后必须检查一次。只修复疑似大招漏放时，请说明是否允许调整 q 的等待和就绪判断。"
                />
            </div>
            <!-- 用纯文本显示模型解释和 JSON，避免日志或模型输出形成 HTML 注入。 -->
            <template v-if="result">
                <p>策略名称：{{ result.strategyName }}</p><!-- 名称用于理解分析对象，真实路径才决定覆盖目标 -->
                <h3>将覆盖：User/AutoFight/{{ result.fileName }}</h3>
                <section class="optimization-summary"><h4>优化说明与日志依据</h4><p>{{ result.summary }}</p></section>
                <section><h4>实际动作差异</h4><ul><li v-for="(change, index) in result.changes" :key="index">{{ change }}</li></ul></section>
                <a-alert v-if="result.warnings?.length" type="warning" show-icon message="确认前请注意"><template #description><ul><li v-for="(warning, index) in result.warnings" :key="index">{{ warning }}</li></ul></template></a-alert>
                <div class="optimization-previews">
                    <section><h4>原 JSON 策略（分析时的文件）</h4><pre tabindex="0">{{ result.originalContent }}</pre></section>
                    <section><h4>优化后 JSON 策略（尚未写入）</h4><pre tabindex="0">{{ result.optimizedContent }}</pre></section>
                </div>
            </template>
            <!-- 覆盖失败保留预览；过期或文件冲突可重新分析，不允许绕过版本检查强制覆盖。 -->
            <div class="optimization-actions">
                <a-button :disabled="saving" @click="close">{{ loading ? '取消分析' : '取消，不修改文件' }}</a-button>
                <a-button v-if="!candidates.length && !loading" @click="locate">重新定位</a-button>
                <a-button v-if="candidates.length && !loading" :disabled="!selectedFile || saving" @click="analyze">{{ optimizationInstruction.trim() ? '按补充要求分析' : (result ? '重新分析' : '分析优化') }}</a-button>
                <a-button v-if="result" type="primary" danger :disabled="loading || saving" @click="confirmVisible = true">覆盖原策略…</a-button>
            </div>
        </div>
    </a-modal>
    <!-- 单独确认窗口清楚显示精确目标，关闭确认窗口只回到预览且不发保存请求。 -->
    <a-modal :open="confirmVisible" title="确认覆盖原 JSON 策略？" ok-text="确认覆盖原文件" cancel-text="返回预览" :confirm-loading="saving" :cancel-button-props="{ disabled: saving }" :closable="!saving" :keyboard="!saving" :mask-closable="false" @ok="apply" @cancel="confirmVisible = false">
        <p>策略名称：{{ result?.strategyName }}</p><!-- 二次确认同时展示内容名称和真实文件路径，防止同名策略误选 -->
        <p>将用上方预览的优化内容替换 <strong>User/AutoFight/{{ result?.fileName }}</strong>。</p>
        <p>此操作直接覆盖原文件；如需保留原版，请先自行备份。若原文件自分析后已改变，服务端会拒绝覆盖。</p>
        <a-alert v-if="saveError" type="error" show-icon :message="saveError" />
    </a-modal>
</template>

<script>
// 复用现有 API 鉴权和错误信息，不引入另一套模型配置或保存接口。
import { apiMethods } from '@/utils/api'

export default {
    name: 'CombatLogOptimizationDialog',
    props: { snapshot: { type: Object, required: true } }, // 首次点击时固定日志来源与全部行。
    emits: ['close'], // 由父页面清理快照；卸载会取消尚未完成的只读请求。
    data() {
        // 分开维护名称扫描警告、分析与保存状态，取消分析永远不触发保存。
        return { candidates: [], scanWarnings: [], selectedFile: '', optimizationInstruction: '', loading: false, phase: 'locate', error: '', errorType: 'error', result: null, controller: null, requestId: 0, confirmVisible: false, saving: false, saveError: '', disposed: false } // 保存澄清后的用户补充要求，并区分警告与请求失败。
    },
    mounted() { this.locate() }, // 首次展示只定位，用户确认文件后才调用 AI。
    beforeUnmount() { this.disposed = true; this.cancelRead() }, // 防止关闭页面后的过期结果更新界面。
    methods: {
        // 主动取消和序列失效同时执行，兼容请求已经返回但回调尚未运行的情况。
        cancelRead() {
            this.requestId += 1
            this.controller?.abort()
            this.controller = null
            this.loading = false
        },
        // 已经显式确认的写入不能伪装为可撤销；保存中保持窗口直到结果返回。
        close() {
            if (this.saving) return
            this.cancelRead()
            this.$emit('close')
        },
        // 通用只读请求保留超时和后端校验错误，超过请求限制不静默截断快照。
        async readRequest(phase, method, payload, accept) {
            this.cancelRead()
            this.error = ''
            this.errorType = 'error' // 每次请求默认按真正的请求或解析失败处理。
            if (new Blob([JSON.stringify(payload)]).size > 16 * 1024 * 1024) {
                this.error = '本次执行日志超过 16 MiB，请选择较短的执行记录。'
                return
            }
            const id = ++this.requestId
            const controller = new AbortController()
            this.controller = controller
            this.loading = true
            this.phase = phase
            try {
                const response = await method(payload, controller.signal)
                if (controller.signal.aborted || id !== this.requestId || this.disposed) return
                if (response?.status !== 'success' || !response.data) throw new Error(response?.message || '服务端未返回有效数据。')
                accept(response.data)
            } catch (error) {
                if (controller.signal.aborted || id !== this.requestId || this.disposed) return
                this.error = error?.error_code === 'NETWORK_TIMEOUT' ? '分析请求超时，原文件没有被修改，请稍后重试。' : error?.error || error?.message || '请求失败，原文件没有被修改。'
            } finally {
                if (id === this.requestId) { this.loading = false; this.controller = null }
            }
        },
        // 唯一有效文件可默认选中；多个实际路径必须由用户明确选择。
        async locate() {
            this.result = null
            this.selectedFile = ''
            this.candidates = []
            this.scanWarnings = [] // 每次定位清除上次目录扫描警告。
            await this.readRequest('locate', apiMethods.locateCombatLogStrategies, { logLines: this.snapshot.logLines }, data => {
                this.candidates = Array.isArray(data.candidates) ? data.candidates : []
                this.scanWarnings = Array.isArray(data.warnings) ? data.warnings : [] // 明确显示哪些文件未能检查 Info.Name。
                const files = [...new Set(this.candidates.filter(item => !item.error && item.fileName).map(item => item.fileName))]
                this.selectedFile = files.length === 1 ? files[0] : ''
                if (!files.length) { this.errorType = 'warning'; this.error = '未找到与日志策略名称精确匹配的可用文件，请检查策略内容和扫描警告；不会按文件名猜测。' } // 区分名称不匹配和文件不可读取。
            })
        },
        // 重新分析先丢弃旧候选，防止失败后误用先前的覆盖凭证。
        async analyze() {
            if (!this.selectedFile || this.loading || this.saving) return
            this.result = null
            this.confirmVisible = false
            this.saveError = ''
            await this.readRequest('analyze', apiMethods.analyzeCombatLogOptimization, { logLines: this.snapshot.logLines, fileName: this.selectedFile, instruction: this.optimizationInstruction.trim() }, data => {
                if (data.needsClarification) { this.errorType = 'warning'; this.error = data.clarification || data.summary || '日志证据不足，原策略保持不变。'; return } // 澄清是安全停顿，不是服务异常。
                if (!data.token || !data.strategyName || !data.originalContent || !data.optimizedContent || data.fileName !== this.selectedFile) throw new Error('优化结果缺少策略名称、真实路径或完整内容，不能覆盖原文件。') // 名称用于展示，覆盖仍只绑定已选择的真实路径。
                const strategy = JSON.parse(data.optimizedContent)
                if (!strategy?.Info || !Array.isArray(strategy.Actions) || !strategy.Actions.length) throw new Error('优化结果不是完整 JSON 策略，不能覆盖原文件。')
                this.result = data
            })
        },
        // 唯一写入入口位于第二次确认事件；仅提交不可伪造的候选凭证。
        async apply() {
            if (!this.confirmVisible || !this.result?.token || this.saving) return
            this.saving = true
            this.saveError = ''
            try {
                const response = await apiMethods.applyCombatLogOptimization(this.result.token)
                if (response?.status !== 'success') throw new Error(response?.message || '覆盖失败。')
                if (this.disposed) return
                this.$message?.success(`已更新 User/AutoFight/${this.result.fileName}`)
                this.confirmVisible = false
                this.$emit('close')
            } catch (error) {
                if (this.disposed) return
                this.saveError = error?.error_code === 'NETWORK_TIMEOUT' || error?.error_code === 'NETWORK_ERROR' ? '未收到保存结果，文件可能已更新；请先检查原文件，重新分析后再操作。' : error?.error || error?.message || '覆盖失败，请检查原文件后重试。'
            } finally { this.saving = false }
        }
    }
}
</script>

<style scoped>
/* 使用现有弹窗和提示组件，仅补充长文本、候选列表及双栏预览的必要布局。 */
.optimization-dialog { display: flex; flex-direction: column; gap: 16px; }
.optimization-dialog p { margin: 0; overflow-wrap: anywhere; }
.optimization-loading { padding: 32px; }
.optimization-candidates { max-height: 300px; overflow-y: auto; }
.optimization-candidate { display: flex; gap: 12px; padding: 12px; border-bottom: 1px solid #eee; overflow-wrap: anywhere; }
.optimization-candidate small { display: block; color: #cf1322; }
.optimization-instruction { display: flex; flex-direction: column; gap: 8px; }
.optimization-instruction-label { font-weight: 600; }
.optimization-summary p { white-space: pre-wrap; }
.optimization-previews { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
.optimization-previews pre { max-height: 480px; overflow: auto; padding: 12px; background: #f6f8fa; border: 1px solid #ddd; font-size: 12px; }
.optimization-actions { display: flex; justify-content: flex-end; flex-wrap: wrap; gap: 10px; }
/* 小屏幕上下排列原文和优化结果，避免压缩到无法核对。 */
@media (max-width: 760px) { .optimization-previews { grid-template-columns: 1fr; } }
</style>

<style>

/* 望月暗黑主题：优化结果使用冷蓝边线与深蓝代码预览底色。 */
html[data-theme="dark"] .optimization-dialog,
html[data-theme="dark"] .optimization-dialog h3,
html[data-theme="dark"] .optimization-dialog h4 {
  color: var(--abgi-text, #e3e9f6);
}
html[data-theme="dark"] .optimization-dialog .optimization-candidate {
  border-bottom-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)) !important;
}
html[data-theme="dark"] .optimization-dialog .optimization-candidate small {
  color: var(--abgi-text-secondary, #93a2c3) !important;
}
html[data-theme="dark"] .optimization-dialog .optimization-previews pre {
  background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important; border-color: var(--abgi-field-border, #3a4f7e) !important; color: var(--abgi-text, #e3e9f6) !important;
}
/* 优化预览弹窗采用实色深蓝浮层，避免背景透出干扰结果核对。 */
html[data-theme="dark"] .ant-modal:has(.optimization-dialog) :is(.ant-modal-content, .ant-modal-header) {
  background: var(--abgi-surface-solid, #1b2540) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}
</style>
