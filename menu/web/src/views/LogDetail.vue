<template>
    <div class="log-detail-page">
        <!-- 页面头部 - 已隐藏
        <header class="page-header enhanced-header">
            <div class="header-bg"></div>
            <div class="header-content">
                <div class="header-logo">
                    <span class="logo-icon">📄</span>
                </div>
                <div class="header-title-group">
                    <h1>日志详情</h1>
                    <p class="current-file" v-if="currentFileName">{{ currentFileName }}</p>
                </div>
                <button class="btn header-btn" @click="goBack">返回</button>
            </div>
            <div class="header-divider"></div>
        </header>
        -->

        <div class="container">
            <!-- 加载状态 -->
            <section v-if="loading" class="panel">
                <p class="loading-text">正在加载日志内容...</p>
            </section>

            <!-- 日志内容展示区域 -->
            <section v-else-if="logContent" class="panel log-content-panel">
                <iframe 
                    ref="logIframe"
                    class="log-iframe"
                    :srcdoc="iframeContent"
                    @load="onIframeLoad"
                ></iframe>
            </section>

            <!-- 无数据状态 -->
            <section v-else class="panel">
                <p class="no-data-text">无日志数据</p>
            </section>
        </div>
    </div>
</template>

<script>
import api from '@/utils/api'
import indexHtmlContent from '@/assets/index.html?raw'
import { useTheme } from '@/composables/useTheme'

const embeddedPageWidth = 980

// 嵌入日志拥有独立文档，深色实体材质在本组件维护。
const iframeDarkThemeCss = `
/* 独立日志文档不继承父页面令牌，在此提供可读的深色材质。 */
html[data-theme="dark"] {
    color-scheme: dark;
    --abgi-bg: #0b0c10;
    --abgi-bg-gradient: radial-gradient(ellipse at 12% 0%, rgba(10, 132, 255, 0.12), transparent 60%),
      linear-gradient(160deg, #12141b, #0b0c10 72%);
    --abgi-surface: #1c1c1e;
    --abgi-surface-solid: #1c1c1e;
    --abgi-surface-2: #2c2c2e;
    --abgi-surface-hover: rgba(255, 255, 255, 0.09);
    --abgi-field: #2c2c2e;
    --abgi-field-border: rgba(255, 255, 255, 0.2);
    --abgi-border: rgba(255, 255, 255, 0.14);
    --abgi-border-strong: rgba(255, 255, 255, 0.26);
    --abgi-separator: rgba(255, 255, 255, 0.1);
    --abgi-text: #f5f5f7;
    --abgi-text-secondary: #a1a1a6;
    --abgi-text-muted: #8e8e93;
    --abgi-accent: #0a84ff;
    --abgi-accent-text: #64b5ff;
    --abgi-accent-soft: rgba(10, 132, 255, 0.18);
    --abgi-success: #30d158;
    --abgi-warning: #ff9f0a;
    --abgi-danger: #ff453a;
    --abgi-glass-highlight: inset 0 1px 0 rgba(255, 255, 255, 0.1);
    --abgi-shadow: var(--abgi-glass-highlight), 0 10px 30px rgba(0, 0, 0, 0.32);
    --abgi-shadow-elevated: var(--abgi-glass-highlight), 0 20px 50px rgba(0, 0, 0, 0.48);
    background: var(--abgi-bg-gradient) !important;
    color: var(--abgi-text) !important;
}
/* 表格与内容面板使用实体深灰，滚动内容不参与背景模糊。 */
html[data-theme="dark"] body {
    background: transparent !important;
    color: var(--abgi-text) !important;
}
html[data-theme="dark"] :is(#dropZone, .group-container, table, #fileUploadContainer) {
    background: var(--abgi-surface) !important;
    color: var(--abgi-text) !important;
    border-color: var(--abgi-border) !important;
    backdrop-filter: none !important;
    -webkit-backdrop-filter: none !important;
    box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] td {
    background: transparent !important;
    color: var(--abgi-text) !important;
    border-color: var(--abgi-separator) !important;
}
/* 弹窗、导航及提示使用实色浮层，避免内容透过后影响可读性。 */
html[data-theme="dark"] :is(.coord-popup, .battle-popup, .quick-nav, .custom-alert) {
    background: var(--abgi-surface-solid) !important;
    color: var(--abgi-text) !important;
    border-color: var(--abgi-border) !important;
    box-shadow: var(--abgi-shadow) !important;
}
/* 表头、分组与按钮采用次级底色和冷蓝边界。 */
html[data-theme="dark"] :is(th, tr:nth-child(odd), tr:nth-child(even), .group-header, .group-header:hover, .team-roles-row, .team-roles-content, .coord-popup-header, .battle-popup-header, .quick-nav-header, .quick-nav-toggle, .control-btn, .custom-alert-btn, .mode-indicator, .filter-indicator, .time-toggle-indicator, .stats-toggle-indicator, .help-indicator, #quickNavTotalTime) {
    background: var(--abgi-surface-2) !important;
    color: var(--abgi-text) !important;
    border-color: var(--abgi-border) !important;
    box-shadow: none !important;
}
html[data-theme="dark"] .quick-nav-search {
    background: var(--abgi-field) !important;
    color: var(--abgi-text) !important;
    border-color: var(--abgi-field-border) !important;
}
/* 原始日志行内文字在独立文档内按主文字与次文字分层覆盖。 */
html[data-theme="dark"] :is(h2, h3, .main-row-name, .sub-row, .ignore-sort, .close-btn, .coord-item, .battle-item, #quickNavTotalTimeValue, .filter-keywords, [style*="color:#666"], [style*="color: #666"]) {
    color: var(--abgi-text) !important;
    border-color: var(--abgi-border) !important;
}
html[data-theme="dark"] :is(#dropZone.empty, small, .quick-nav-item, [style*="color: #999"]) {
    color: var(--abgi-text-secondary) !important;
}
/* 悬停使用轻柔蓝底，选中与上传操作使用系统蓝强调。 */
html[data-theme="dark"] :is(.quick-nav-item:hover, .close-btn:hover, #fileUploadBtn:hover) {
    background: var(--abgi-surface-hover) !important;
    color: var(--abgi-accent-text) !important;
    border-color: var(--abgi-accent) !important;
}
html[data-theme="dark"] :is(tr.highlighted, tr.highlighted > td, .quick-nav-item.active, .control-btn.active) {
    background: var(--abgi-accent-soft) !important;
    color: var(--abgi-accent-text) !important;
    border-color: var(--abgi-accent) !important;
}
/* 主按钮及悬停态保持蓝底白字的可读对比度。 */
html[data-theme="dark"] :is(#fileUploadBtn, #fileUploadBtn:hover, .custom-alert-btn, .custom-alert-btn:hover) {
    background: #0066cc !important;
    color: #ffffff !important;
    border-color: #0066cc !important;
}
/* 错误、警告、暂停与药剂提示保留原有状态色。 */
html[data-theme="dark"] :is(.red, .abnormal-alert, .strategy-error, .element-missing, .nahida-missing, .file-missing, .combat-script-error, .task-name-red, .duration-red) {
    color: #ff6961 !important;
}
html[data-theme="dark"] .dispatch-alert {
    color: #ff9f0a !important;
}
html[data-theme="dark"] :is(.pause-alert, .purple-alert) {
    color: #bf8cff !important;
}
html[data-theme="dark"] .auto-potion {
    color: #30d158 !important;
}
/* 面板内部使用细分隔线，遮罩保留深海蓝氛围。 */
html[data-theme="dark"] :is(.coord-item, .battle-item, .quick-nav-header) {
    border-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .overlay {
    background: rgba(0, 0, 0, 0.58) !important;
}
/* 无障碍偏好下禁用透明与模糊，包含独立文档的弹窗和导航浮层。 */
@media (prefers-reduced-transparency: reduce), (prefers-contrast: more) {
    html[data-theme="dark"],
    html[data-theme="dark"] :is(body, #dropZone, .group-container, table, #fileUploadContainer, .coord-popup, .battle-popup, .quick-nav, .custom-alert, .overlay) {
        background: #1c1c1e !important;
        backdrop-filter: none !important;
        -webkit-backdrop-filter: none !important;
        box-shadow: none !important;
    }
}
/* 高对比度下强化文字与边界，保留按钮与状态色的语义。 */
@media (prefers-contrast: more) {
    html[data-theme="dark"] {
        --abgi-text: #ffffff;
        --abgi-text-secondary: #e5e5ea;
        --abgi-text-muted: #c7c7cc;
        --abgi-border: #8e8e93;
        --abgi-field-border: #8e8e93;
        --abgi-separator: #8e8e93;
    }
}
`

export default {
    name: 'LogDetail',
    // 仅订阅已有主题状态，日志内容与解析流程保持原样。
    setup() {
        const { isDark } = useTheme()
        return { isDark }
    },
    data() {
        return {
            currentFileName: '',
            logContent: '',
            loading: false,
            iframeContent: '',
            iframeResizeObserver: null,
            // 保存嵌入文档的原始主题，切回默认主题时完整恢复。
            iframeThemeDocument: null,
            iframePreviousTheme: null
        }
    },
    // Vue 会在组件卸载时自动清理本地主题监听。
    watch: {
        isDark() {
            this.syncIframeTheme()
        }
    },
    async mounted() {
        window.addEventListener('resize', this.syncIframeSize)

        // 从路由参数获取文件名
        this.currentFileName = this.$route.query.file || ''
        if (this.currentFileName) {
            await this.loadLogContent()
        }
    },
    beforeUnmount() {
        window.removeEventListener('resize', this.syncIframeSize)
        this.iframeResizeObserver?.disconnect()
        this.iframeResizeObserver = null
    },
    methods: {
        // 只在 Apple 主题下注入样式，不重载 iframe，避免丢失折叠、筛选和滚动状态。
        syncIframeTheme() {
            const iframeDocument = this.$refs.logIframe?.contentDocument
            if (!iframeDocument?.head) return

            const styleId = 'abgi-log-detail-dark-theme'
            let themeStyle = iframeDocument.getElementById(styleId)
            if (this.isDark) {
                if (this.iframeThemeDocument !== iframeDocument) {
                    this.iframeThemeDocument = iframeDocument
                    this.iframePreviousTheme = iframeDocument.documentElement.getAttribute('data-theme')
                }
                if (!themeStyle) {
                    themeStyle = iframeDocument.createElement('style')
                    themeStyle.id = styleId
                    themeStyle.textContent = iframeDarkThemeCss
                    iframeDocument.head.appendChild(themeStyle)
                }
                iframeDocument.documentElement.setAttribute('data-theme', 'dark')
            } else if (themeStyle) {
                // 恢复原始属性而不是强行指定默认色，保留日志模板自己的颜色切换。
                themeStyle.remove()
                if (this.iframePreviousTheme === null) {
                    iframeDocument.documentElement.removeAttribute('data-theme')
                } else {
                    iframeDocument.documentElement.setAttribute('data-theme', this.iframePreviousTheme)
                }
                this.iframeThemeDocument = null
                this.iframePreviousTheme = null
            }
        },

        // 加载日志内容
        async loadLogContent() {
            if (!this.currentFileName) return

            this.loading = true
            try {
                // 调用接口获取日志内容
                const response = await api.get(`/api/logInfo?fileName=${encodeURIComponent(this.currentFileName)}`)
                this.logContent = response || ''
                
                // 加载 index.html 模板并注入日志内容
                await this.loadIndexHtml()
            } catch (error) {
                console.error('加载日志内容失败:', error)
                this.$message?.error('加载日志内容失败')
                this.logContent = ''
            } finally {
                this.loading = false
            }
        },

        // 加载 index.html 模板
        async loadIndexHtml() {
            try {
                // 使用导入的 HTML 内容
                let htmlContent = indexHtmlContent
                
                // 转义日志内容以便安全地注入到 JavaScript 中
                const escapedLogContent = this.logContent
                    .replace(/\\/g, '\\\\')
                    .replace(/`/g, '\\`')
                    .replace(/\$/g, '\\$')
                
                // 将日志内容注入到 HTML 中,直接调用 parseLog 函数处理
                this.iframeContent = htmlContent.replace(
                    '</body>',
                    `<script>
                        // 等待页面完全加载后直接处理日志内容
                        window.addEventListener('load', function() {
                            try {
                                const logContent = \`${escapedLogContent}\`;
                                const fileName = '${this.currentFileName}';
                                
                                // 重置解析上下文
                                if (typeof parsingContext !== 'undefined') {
                                    parsingContext.activeGroups.clear();
                                    parsingContext.activeTasks.clear();
                                    parsingContext.allGroups = [];
                                }
                                
                                // 重置时间追踪
                                if (typeof resetTimeTracker === 'function') {
                                    resetTimeTracker();
                                }
                                
                                const dropZone = document.getElementById('dropZone');
                                if (dropZone && typeof parseLog === 'function' && typeof finalizeParsing === 'function' && typeof generateHTML === 'function') {
                                    // 显示加载状态
                                    dropZone.innerHTML = '<div class="loading">解析中...</div>';
                                    dropZone.className = 'has-content';
                                    
                                    // 从文件名解析日期
                                    let fileDate = null;
                                    if (typeof parseDateFromFileName === 'function') {
                                        fileDate = parseDateFromFileName(fileName);
                                    }
                                    
                                    // 直接解析日志内容
                                    parseLog(logContent, fileDate);
                                    
                                    // 完成解析并生成HTML
                                    const result = finalizeParsing();
                                    dropZone.innerHTML = generateHTML(result);
                                    
                                    // 设置弹窗和其他功能
                                    if (typeof setupCoordPopups === 'function') {
                                        setupCoordPopups();
                                    }
                                    
                                    // 设置折叠功能
                                    document.querySelectorAll('.group-header').forEach((el, i) => {
                                        el.onclick = (e) => {
                                            const arrow = el.querySelector('.arrow');
                                            const content = document.getElementById(\`group-\${i}\`);
                                            const container = el.closest('.group-container');
                                            const headerRect = el.getBoundingClientRect();
                                            const isStickyAtTop = headerRect.top <= 15 && headerRect.top >= -10;
                                            
                                            if (isStickyAtTop) {
                                                const targetPosition = container.offsetTop - 40;
                                                const currentPosition = dropZone.scrollTop;
                                                const scrollDistance = Math.abs(targetPosition - currentPosition);
                                                const scrollDuration = Math.min(2000, Math.max(200, scrollDistance)) + 50;
                                                
                                                dropZone.scrollTo({
                                                    top: targetPosition,
                                                    behavior: 'smooth'
                                                });
                                                
                                                setTimeout(() => {
                                                    if (typeof toggleCollapseState === 'function') {
                                                        toggleCollapseState(el, content, arrow);
                                                    }
                                                }, scrollDuration);
                                            } else {
                                                if (typeof toggleCollapseState === 'function') {
                                                    toggleCollapseState(el, content, arrow);
                                                }
                                            }
                                        };
                                    });
                                    
                                    // 应用初始显示状态
                                    if (typeof updateTimeColumnsVisibility === 'function') {
                                        updateTimeColumnsVisibility();
                                    }
                                    if (typeof updateStatsColumnsVisibility === 'function') {
                                        updateStatsColumnsVisibility();
                                    }
                                    if (typeof updateTableFormat === 'function') {
                                        updateTableFormat();
                                    }
                                    if (typeof setupRowHighlight === 'function') {
                                        setupRowHighlight();
                                    }
                                    if (typeof showQuickNavToggle === 'function') {
                                        showQuickNavToggle();
                                    }
                                    
                                    // 标记已有日志数据
                                    if (typeof hasLogData !== 'undefined') {
                                        hasLogData = true;
                                    }
                                } else {
                                    dropZone.innerHTML = '<div class="error">日志解析函数未找到</div>';
                                }
                            } catch (error) {
                                console.error('处理日志内容失败:', error);
                                const dropZone = document.getElementById('dropZone');
                                if (dropZone) {
                                    dropZone.innerHTML = \`<div class="error">解析失败：\${error.message}</div>\`;
                                }
                            }
                        });
                    <\/script>
                    </body>`
                )
            } catch (error) {
                console.error('加载 index.html 失败:', error)
                this.$message?.error('加载页面模板失败')
            }
        },

        // iframe 加载完成回调
        onIframeLoad() {
            try {
                const iframe = this.$refs.logIframe
                if (iframe && iframe.contentWindow) {
                    // iframe 完成载入后同步当前主题，后续切换由组件监听处理。
                    this.syncIframeTheme()
                    this.observeIframeContainer()
                    this.syncIframeSize()

                    // 向 iframe 传递日志数据
                    iframe.contentWindow.postMessage({
                        type: 'LOG_DATA',
                        fileName: this.currentFileName,
                        content: this.logContent
                    }, '*')
                }
            } catch (error) {
                console.error('向 iframe 发送数据失败:', error)
            }
        },

        // iframe 不是顶层页面，手机浏览器不会自动应用其桌面布局缩放。
        // 在窄屏下为 iframe 保留原始 980px 排版宽度，再整体缩放到容器宽度。
        syncIframeSize() {
            const iframe = this.$refs.logIframe
            const panel = iframe?.parentElement
            if (!iframe || !panel) return

            const panelWidth = panel.clientWidth
            const panelHeight = panel.clientHeight
            if (!panelWidth || !panelHeight) return

            if (panelWidth >= embeddedPageWidth) {
                iframe.style.width = '100%'
                iframe.style.height = '100%'
                iframe.style.transform = 'none'
                return
            }

            const scale = panelWidth / embeddedPageWidth
            iframe.style.width = `${embeddedPageWidth}px`
            iframe.style.height = `${panelHeight / scale}px`
            iframe.style.transform = `scale(${scale})`
        },

        observeIframeContainer() {
            const panel = this.$refs.logIframe?.parentElement
            if (!panel || typeof ResizeObserver === 'undefined') return

            this.iframeResizeObserver?.disconnect()
            this.iframeResizeObserver = new ResizeObserver(() => {
                this.syncIframeSize()
            })
            this.iframeResizeObserver.observe(panel)
        },

        // 返回上一页
        goBack() {
            this.$router.back()
        }
    }
}
</script>

<style scoped>
.log-detail-page {
    --primary-color: #ff6eb4;
    --background-light: #fff6fb;
    --text-color: #ff6eb4;
    --border-color: #ffc0da;
    --hover-color: rgba(255, 192, 218, 0.3);
    width: 100%;
    height: 100vh;
    height: 100dvh;
    min-height: 0;
    box-sizing: border-box;
    background-color: var(--background-light);
    color: var(--text-color);
    background-image: url('data:image/svg+xml;utf8,<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100" viewBox="0 0 100 100"><circle cx="20" cy="20" r="5" fill="%23ffd6eb" opacity="0.6"/><circle cx="70" cy="70" r="7" fill="%23ffc0da" opacity="0.5"/></svg>');
    padding-bottom: 0;
    overflow: hidden;
}

.page-header {
    background-color: rgba(255, 255, 255, 0.8);
    padding: 30px 0 10px;
    text-align: center;
    height: 100px;
    box-shadow: 0 0 20px var(--primary-color);
    border-radius: 0 0 30px 30px;
    position: sticky;
    top: 0;
    z-index: 10;
}

.page-header.enhanced-header {
    position: relative;
    background: linear-gradient(90deg, #fff6fb 60%, #ff9ecf 100%);
    box-shadow: 0 8px 32px rgba(255, 110, 180, 0.15), 0 2px 8px rgba(255, 110, 180, 0.08);
    border-radius: 0 0 24px 24px;
    padding: 0;
    margin-bottom: 8px;
    overflow: hidden;
    z-index: 10;
}

.header-bg {
    position: absolute;
    
    top: 0; left: 0; right: 0; bottom: 0;
    background: radial-gradient(circle at 20% 40%, #e9a0d1 0%, #ecccde 60%, transparent 100%);
    opacity: 0.7;
    z-index: 0;
}

.header-content {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 20px;
    padding: 20px 20px 12px 20px;
    z-index: 1;
}

.header-logo {
    display: flex;
    align-items: center;
    justify-content: center;
    margin-right: 10px;
}

.logo-icon {
    font-size: 1.8rem;
    background: linear-gradient(45deg, #ff6eb4, #ff9ecf);
    border-radius: 12px;
    box-shadow: 0 2px 12px rgba(255, 110, 180, 0.18);
    padding: 6px 10px;
    color: #fff;
    border: 2px solid #ffc0da;
}

.header-title-group {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
    flex: 1;
}

.page-header.enhanced-header h1 {
    color: #ff6eb4;
    font-size: 1.4rem;
    font-weight: bold;
    margin: 0;
    text-shadow: 0 2px 12px #ffc0da;
    letter-spacing: 1px;
}

.current-file {
    color: #666;
    font-size: 0.75rem;
    margin: 0;
    font-weight: normal;
}

.header-btn {
    margin-top: 0;
    font-size: 0.85rem;
    padding: 6px 16px;
    border-radius: 20px;
    box-shadow: 0 2px 8px #ffc0da;
    background: linear-gradient(45deg, #fff, #ffe3f3);
    color: #ff6eb4;
    border: 2px solid #ff6eb4;
    font-weight: bold;
    transition: all 0.3s;
}

.header-btn:hover {
    background: linear-gradient(45deg, #ff6eb4, #ff9ecf);
    color: #fff;
    box-shadow: 0 4px 16px #ff9ecf;
    transform: scale(1.07);
}

.header-divider {
    width: 80%;
    height: 4px;
    margin: 0 auto 0 auto;
    background: linear-gradient(90deg, #ff6eb4 0%, #ff9ecf 100%);
    border-radius: 2px;
    box-shadow: 0 2px 8px #ffc0da;
    opacity: 0.25;
    margin-bottom: 2px;
}

.container {
    width: 100%;
    max-width: 100%;
    min-width: 0;
    min-height: 0;
    margin: 0;
    padding: 0;
    height: 100%;
    overflow: hidden;
}

.panel {
    box-sizing: border-box;
    background: rgba(255, 255, 255, 0.8);
    box-shadow: 0 0 15px #ffcce6;
    border-radius: 20px;
    padding: 20px 25px;
    margin-bottom: 30px;
}

.log-content-panel {
    width: 100%;
    min-width: 0;
    min-height: 0;
    padding: 0;
    overflow: hidden;
    height: 100%;
    border-radius: 0;
    margin-bottom: 0;
}

.log-iframe {
    display: block;
    width: 100%;
    height: 100%;
    min-width: 0;
    min-height: 0;
    border: none;
    border-radius: 0;
    transform-origin: top left;
}

.loading-text, .no-data-text {
    text-align: center;
    color: var(--primary-color);
    font-size: 1.2rem;
    padding: 40px 20px;
    background: linear-gradient(135deg, rgba(255, 255, 255, 0.9), rgba(255, 245, 252, 0.8));
    border-radius: 15px;
    border: 2px dashed var(--border-color);
}

/* 移动端适配 */
@media (max-width: 600px) {
    .header-content {
        flex-direction: column;
        gap: 15px;
        padding: 20px;
    }

    .header-title-group {
        align-items: center;
        text-align: center;
    }

    .page-header.enhanced-header h1 {
        font-size: 1.2rem;
    }

    .current-file {
        font-size: 0.7rem;
        text-align: center;
        word-break: break-all;
    }

    .logo-icon {
        font-size: 1.4rem;
        padding: 5px 8px;
    }

    .header-btn {
        font-size: 0.75rem;
        padding: 5px 12px;
    }

    .log-content-panel {
        height: 100%;
        min-height: 0;
    }
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.log-detail-page) {
  color-scheme: dark;
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 12% 0%, rgba(10, 132, 255, 0.12), transparent 60%),
    linear-gradient(160deg, #12141b, #0b0c10 72%);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-solid: #1c1c1e;
  --abgi-surface-2: rgba(44, 44, 46, 0.8);
  --abgi-surface-hover: rgba(255, 255, 255, 0.09);
  --abgi-field: rgba(18, 18, 20, 0.78);
  --abgi-field-border: rgba(255, 255, 255, 0.2);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-border-strong: rgba(255, 255, 255, 0.26);
  --abgi-separator: rgba(255, 255, 255, 0.1);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-text-muted: #8e8e93;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #64b5ff;
  --abgi-accent-soft: rgba(10, 132, 255, 0.18);
  --abgi-success: #30d158;
  --abgi-warning: #ff9f0a;
  --abgi-danger: #ff453a;
  --abgi-glass-highlight: inset 0 1px 0 rgba(255, 255, 255, 0.1);
  --abgi-shadow: var(--abgi-glass-highlight), 0 10px 30px rgba(0, 0, 0, 0.32);
  --abgi-shadow-elevated: var(--abgi-glass-highlight), 0 20px 50px rgba(0, 0, 0, 0.48);
}
html[data-theme="dark"] .log-detail-page {
    --primary-color: var(--abgi-accent-text);
    --background-light: var(--abgi-bg);
    --text-color: var(--abgi-text);
    --border-color: var(--abgi-border);
    --hover-color: var(--abgi-surface-hover);
    background: var(--abgi-bg-gradient);
    color: var(--abgi-text);
}

/* 加载、空状态和日志 iframe 使用玻璃面板，保留当前尺寸和滚动行为。 */
html[data-theme="dark"] .log-detail-page :is(.page-header, .page-header.enhanced-header, .panel, .loading-text, .no-data-text, .log-iframe) {
    background: var(--abgi-surface);
    color: var(--abgi-text);
    border-color: var(--abgi-border);
    backdrop-filter: blur(20px) saturate(180%);
    -webkit-backdrop-filter: blur(20px) saturate(180%);
    box-shadow: var(--abgi-shadow);
}

/* 头部装饰和按钮使用冷蓝边界，不影响返回操作。 */
html[data-theme="dark"] .log-detail-page :is(.header-bg, .header-divider) {
    background: var(--abgi-surface-2);
    box-shadow: none;
}
html[data-theme="dark"] .log-detail-page :is(.logo-icon, .header-btn, .header-btn:hover) {
    background: var(--abgi-surface-2);
    color: var(--abgi-text);
    border-color: var(--abgi-border);
    box-shadow: none;
}
html[data-theme="dark"] .log-detail-page .header-btn:hover {
    background: var(--abgi-surface-hover);
    border-color: var(--abgi-accent);
    color: var(--abgi-accent-text);
}

/* 主标题使用主文字，当前文件名使用次文字。 */
html[data-theme="dark"] .log-detail-page .page-header.enhanced-header h1 {
    color: var(--abgi-text);
    text-shadow: none;
}
html[data-theme="dark"] .log-detail-page .current-file {
    color: var(--abgi-text-secondary);
}
</style>
