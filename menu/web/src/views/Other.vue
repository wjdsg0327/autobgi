<template>
    <div class="other-page">
        <!-- 轻量静态樱花波点与柔光背景（无持续重绘动画，长列表滚动更流畅） -->
        <div class="bg-pattern" aria-hidden="true"></div>
        <div class="bg-glow" aria-hidden="true"></div>

        <!-- 悬浮玻璃顶栏 -->
        <header class="page-header glass-card">
            <div class="header-content">
                <div class="header-left">
                    <button type="button" class="back-btn" @click="$router.push('/')">
                        <span>←</span>
                        <span>首页</span>
                    </button>
                    <div class="header-logo">
                        <span class="logo-icon">🧩</span>
                    </div>
                    <div class="header-title-group">
                        <span class="eyebrow">AUTO BGI · LOG ANALYSIS</span>
                        <h1>日志分析</h1>
                    </div>
                </div>
                <div v-if="analysisData.length > 0" class="header-right-badge">
                    <span class="header-pill">{{ configGroupCount }} 配置组 · {{ builtinTaskCount }} 内置任务</span>
                </div>
            </div>
        </header>

        <!-- 快速书签导航（电脑端右侧悬浮玻璃抽屉 / 手机端顶部折叠卡片） -->
        <div v-if="analysisData.length > 0 && filteredAnalysisData.length > 0" class="bookmark-nav glass-card">
            <div class="bookmark-header" @click="toggleBookmark">
                <span class="bookmark-title">📑 快速导航</span>
                <span class="bookmark-toggle-hint">{{ bookmarkVisible ? '收起 ▾' : '展开 ▸' }}</span>
            </div>
            <transition name="slide-left">
                <div v-if="bookmarkVisible" class="bookmark-list">
                    <div
                        v-for="(group, index) in filteredAnalysisData"
                        :key="getItemKey(group)"
                        class="bookmark-item"
                        :class="{ 'active': currentActiveGroup === getItemKey(group) }"
                        @click="scrollToGroup(group)"
                    >
                        <span class="bookmark-number">{{ index + 1 }}</span>
                        <span class="bookmark-name" :title="group.GroupName">{{ isConfigGroup(group) ? '🔧' : (getTaskType(group) === 'one_dragon' ? '🐉' : '⚡') }} {{ formatGroupName(group.GroupName) }}</span>
                        <span v-if="group.Consuming" class="bookmark-time">{{ group.Consuming }}</span>
                    </div>
                </div>
            </transition>
        </div>

        <div class="container">
            <!-- 文件选择玻璃面板 -->
            <section class="panel glass-card file-selector-panel">
                <div class="file-selector-header">
                    <div class="file-label-group">
                        <span class="file-icon">📂</span>
                        <h3>日志文件</h3>
                    </div>
                    <select
                        v-model="selectedFile"
                        class="file-select"
                        :disabled="loading || logFiles.length === 0"
                    >
                        <option value="" disabled>请选择日志文件</option>
                        <option v-for="file in logFiles" :key="file" :value="file">
                            {{ formatFileName(file) }}
                        </option>
                    </select>
                    <div class="file-selector-actions">
                        <button
                            class="btn view-detail-btn"
                            @click="viewLogDetail"
                            :disabled="!selectedFile || loading"
                            title="查看日志详情"
                        >
                            📄 鱼佬日志分析
                        </button>
                        <button
                            class="btn download-full-btn"
                            @click="downloadFullLog"
                            :disabled="!selectedFile || loading || downloadingLog"
                            title="下载完整日志文件"
                        >
                            📥 {{ downloadingLog ? '下载中...' : '下载整个日志' }}
                        </button>
                        <!-- 错误关键字管理按钮 -->
                        <button
                            class="btn error-keyword-btn"
                            @click="openKeywordModal"
                            title="管理日志分析错误关键字"
                        >
                            ⚙ 错误关键字
                        </button>
                    </div>
                </div>
            </section>

            <!-- 详细日志分析面板 -->
            <section v-if="analysisData.length > 0" class="panel glass-card analysis-panel">
                <div class="panel-title">
                    <div class="panel-title-left">
                        <h2>📊 日志分析结果</h2>
                        <div class="stats-badge">
                            <span class="stats-count">{{ typeFilterCounts[taskTypeFilter] }}</span>
                            <span class="stats-label">项</span>
                        </div>
                        <div
                            class="total-mola-badge"
                            :class="{ 'total-mola-negative': totalMolaRevenue < 0 }"
                            title="所有执行分段的摩拉收益合计"
                        >
                            <span class="total-mola-label">💰 总摩拉收益</span>
                            <span class="total-mola-value">{{ formatMola(totalMolaRevenue) }}</span>
                        </div>
                    </div>

                    <div class="type-filter-group" role="group" aria-label="按任务类型筛选">
                        <button v-for="item in taskTypeFilters" :key="item.value" type="button" class="type-filter-btn" :class="{ 'type-filter-active': taskTypeFilter === item.value }" :aria-pressed="taskTypeFilter === item.value" @click="taskTypeFilter = item.value">{{ item.label }} <span>{{ item.count }}</span></button>
                    </div>

                    <div class="panel-title-right">
                        <div class="threshold-setting">
                            <span class="threshold-label">⚡ 快速路线阈值</span>
                            <input
                                v-model.number="routeThreshold"
                                type="number"
                                class="threshold-input"
                                min="1"
                                max="300"
                                step="1"
                            />
                            <span class="threshold-unit">秒</span>
                        </div>
                        <button
                            class="btn export-route-btn"
                            @click="exportEfficiencyRoutes"
                            :disabled="!selectedFile || loading || exportingRoutes"
                            title="按每分钟收入排序（耗时短、收益高排前面）"
                        >
                            ⬇️ {{ exportingRoutes ? '导出中...' : '导出效率路线分析' }}
                        </button>
                    </div>
                </div>

                <div class="analysis-result">
                    <div v-if="filteredAnalysisData.length === 0" class="no-tasks">当前筛选条件下没有项目</div>
                    <div
                        v-for="group in filteredAnalysisData"
                        :key="getItemKey(group)"
                        :id="`group-${encodeURIComponent(getItemKey(group))}`"
                        class="group-card"
                        :class="{ 'is-expanded': expandedGroups.includes(getItemKey(group)) }"
                    >
                        <!-- 卡片头部 -->
                        <div class="group-header">
                            <div class="group-title" @click="toggleGroupDetails(group)">
                                <div class="group-icon">{{ isConfigGroup(group) ? '🔧' : (getTaskType(group) === 'one_dragon' ? '🐉' : '⚡') }}</div>
                                <div class="group-main-info">
                                    <h3 class="group-name">{{ group.GroupName }}</h3>
                                    <span v-if="isBuiltinTask(group)" class="task-type-badge" :class="getTaskType(group) === 'one_dragon' ? 'one-dragon-badge' : 'builtin-badge'">{{ getTaskType(group) === 'one_dragon' ? '一条龙' : '内置任务' }}</span>
                                    <!-- 统计信息 -->
                                    <div v-if="isConfigGroup(group)" class="group-stats">
                                        <span class="stat-badge stat-js" title="JS脚本数量">
                                            📜 {{ countJsScripts(group) }} 个脚本
                                        </span>
                                        <span class="stat-badge stat-route" title="地图追踪路线数量">
                                            🗺️ {{ countMapRoutes(group) }} 条路线
                                        </span>
                                        <span
                                            v-if="countShortRoutes(group) > 0"
                                            class="stat-badge stat-short"
                                            :title="'耗时<' + routeThreshold + '秒的路线'"
                                        >
                                            ⚡ {{ countShortRoutes(group) }} 条快速路线
                                        </span>
                                    </div>

                                    <div class="group-segments-list">
                                        <div
                                            v-for="(seg, segIdx) in group.Segments"
                                            :key="segIdx"
                                            class="group-time-info"
                                        >
                                            <span class="time-badge start">{{ seg.StartTime }}</span>
                                            <span class="duration-arrow">→</span>
                                            <span class="time-badge end">{{ seg.EndTime }}</span>
                                            <span class="duration-badge">⏱ {{ seg.Consuming }}</span>
                                            <span class="mola-pill">
                                                <svg class="icon" viewBox="0 0 1024 1024" version="1.1" xmlns="http://www.w3.org/2000/svg" width="15" height="15">
                                                    <path d="M443.904 623.104a281.6 278.016 90 1 0 556.032 0 281.6 278.016 90 1 0-556.032 0Z" fill="#E09B40"></path>
                                                    <path d="M721.92 604.672m-278.016 0a278.016 278.016 0 1 0 556.032 0 278.016 278.016 0 1 0-556.032 0Z" fill="#FFD151"></path>
                                                    <path d="M562.688 740.352l159.744-332.288 33.792-79.36c-11.264-1.536-23.04-2.56-34.304-2.56-153.6 0-278.016 124.416-278.016 278.016 0 71.168 27.136 135.68 70.656 184.832l48.128-48.64z" fill="#FFDD99"></path>
                                                    <path d="M721.92 604.672m-231.424 0a231.424 231.424 0 1 0 462.848 0 231.424 231.424 0 1 0-462.848 0Z" fill="#D39548"></path>
                                                    <path d="M491.52 612.352a230.912 223.744 0 1 0 461.824 0 230.912 223.744 0 1 0-461.824 0Z" fill="#E6B141"></path>
                                                    <path d="M662.016 686.592l33.28 10.752 33.28 6.144 40.448-8.704v13.824l-37.376 12.8-34.816-8.704zM668.672 549.376l33.792-10.752 32.768-6.144 40.96 8.192V527.36l-37.376-13.312-35.328 9.216z" fill="#D39548"></path>
                                                    <path d="M177.152 657.408c1.536 1.024 3.584 2.048 5.12 2.56l9.728-16.896c-1.536-1.024-3.584-1.536-5.12-2.56l-9.728 16.896z" fill="#EFC04B"></path>
                                                </svg>
                                                <span>{{ seg.Mola }}</span>
                                            </span>
                                        </div>
                                    </div>
                                </div>
                            </div>

                            <div class="group-actions">
                                <!-- 收益分析仅面向包含锄地一条龙 JS 脚本的配置组，使用独立弹窗隔离角色与请求状态。 -->
                                <button
                                    v-if="hasHoeingOneDragonScript(group)"
                                    type="button"
                                    class="btn group-settings-btn"
                                    :disabled="!selectedFile"
                                    @click.stop="openHoeingMoraleAnalysis(group)"
                                >
                                    💰 锄地收益分析
                                </button>
                                <button
                                    v-if="canEditGroupSettings(group)"
                                    type="button"
                                    class="btn group-settings-btn"
                                    @click.stop="openGroupSettings(group)"
                                    title="修改此配置组当前设置"
                                >
                                    ⚙️ 设置
                                </button>
                                <button
                                    v-if="isConfigGroup(group)"
                                    class="btn archive-btn-always"
                                    @click="archiveGroup(group)"
                                    title="归档此配置组"
                                >
                                    📥 归档
                                </button>
                                <button
                                    class="btn error-extract-btn"
                                    @click="extractErrors(group)"
                                    title="提取错误信息"
                                >
                                    ⚠️ 错误提取
                                </button>
                                <button
                                    class="btn group-log-btn"
                                    @click="viewGroupLog(group)"
                                    title="查看配置组日志"
                                >
                                    📋 日志详情
                                </button>
                                <button
                                    type="button"
                                    class="btn toggle-btn"
                                    @click="toggleGroupDetails(group)"
                                >
                                    {{ expandedGroups.includes(getItemKey(group)) ? '收起 ▴' : (isConfigGroup(group) ? '路线详情 ▾' : '任务详情 ▾') }}
                                </button>
                            </div>
                        </div>

                        <!-- 卡片内容 - 可折叠 -->
                        <div v-if="expandedGroups.includes(getItemKey(group))" class="group-content">
                            <div class="error-section">
                                <h4 class="section-title">❗ 错误汇总</h4>
                                <div v-if="errorSummaryEntries(group).length > 0" class="error-summary error-filter-summary">
                                    <button
                                        v-for="([errorName, errorCount]) in errorSummaryEntries(group)"
                                        :key="errorName"
                                        type="button"
                                        class="error-filter-item"
                                        :class="{ 'error-filter-item-active': isErrorSelected(group, errorName) }"
                                        :aria-pressed="isErrorSelected(group, errorName)"
                                        @click="toggleErrorFilter(group, errorName)"
                                    >
                                        <span class="error-filter-name">{{ errorName }}</span>
                                        <span class="error-filter-count">{{ errorCount }}</span>
                                    </button>
                                </div>
                                <div v-else class="error-summary error-summary-empty">(无记录)</div>
                            </div>

                            <!-- 收入汇总 -->
                            <div class="income-section">
                                <h4 class="section-title income-toggle-title" @click="lookIncome">
                                    <span>💰 查询收入汇总</span>
                                    <span class="income-click-tip">点击展开 / 收起</span>
                                </h4>
                                <div class="error-summary income" v-html="formatIncomeMap(group.SumIncome)"></div>
                            </div>

                            <!-- 路线详情 -->
                            <div v-if="group.LogAnalysis2Json && group.LogAnalysis2Json.length > 0" class="tasks-section">
                                <h4 class="section-title route-details-title">
                                    <span>{{ isConfigGroup(group) ? '🗺️ 路线详情' : '📌 执行记录' }}</span>
                                    <button
                                        v-if="isConfigGroup(group)"
                                        type="button"
                                        class="route-order-btn"
                                        :aria-pressed="!!reversedRoutesByGroup[getItemKey(group)]"
                                        :title="reversedRoutesByGroup[getItemKey(group)] ? '切换为顺序显示' : '切换为倒序显示'"
                                        @click="toggleRouteOrder(group)"
                                    >
                                        {{ reversedRoutesByGroup[getItemKey(group)] ? '↑ 倒序' : '↓ 顺序' }}
                                    </button>
                                    <span v-if="isConfigGroup(group) && selectedErrorsByGroup[getItemKey(group)]" class="route-filter-status">
                                        已筛选：{{ selectedErrorsByGroup[getItemKey(group)] }}
                                    </span>
                                </h4>
                                <div v-if="filteredRoutes(group).length > 0" class="tasks-grid">
                                    <div
                                        v-for="(sub, subIndex) in filteredRoutes(group)"
                                        :key="`${sub.JsonName}-${sub.StartTime}-${subIndex}`"
                                        class="task-card"
                                        :class="{ 'task-card-short': isConfigGroup(group) && isShortRoute(sub.Consuming) }"
                                    >
                                        <div class="task-header">
                                            <span class="task-icon">{{ isConfigGroup(group) && isShortRoute(sub.Consuming) ? '⚡' : '⚙️' }}</span>
                                            <h5 class="task-name">{{ sub.JsonName }}</h5>
                                        </div>
                                        <div class="task-details">
                                            <div class="task-time">
                                                <span class="task-time-label">开始</span>
                                                <span class="task-start">{{ sub.StartTime }}</span>
                                                <span class="task-time-label">结束</span>
                                                <span class="task-end">{{ sub.EndTime }}</span>
                                                <span class="task-time-label">耗时</span>
                                                <span class="task-duration">{{ sub.Consuming }}</span>
                                                <span v-if="sub.Mola > 0" class="task-mola">
                                                    <svg class="icon" viewBox="0 0 1024 1024" version="1.1" xmlns="http://www.w3.org/2000/svg" width="14" height="14">
                                                        <path d="M443.904 623.104a281.6 278.016 90 1 0 556.032 0 281.6 278.016 90 1 0-556.032 0Z" fill="#E09B40"></path>
                                                        <path d="M721.92 604.672m-278.016 0a278.016 278.016 0 1 0 556.032 0 278.016 278.016 0 1 0-556.032 0Z" fill="#FFD151"></path>
                                                        <path d="M562.688 740.352l159.744-332.288 33.792-79.36c-11.264-1.536-23.04-2.56-34.304-2.56-153.6 0-278.016 124.416-278.016 278.016 0 71.168 27.136 135.68 70.656 184.832l48.128-48.64z" fill="#FFDD99"></path>
                                                        <path d="M721.92 604.672m-231.424 0a231.424 231.424 0 1 0 462.848 0 231.424 231.424 0 1 0-462.848 0Z" fill="#D39548"></path>
                                                        <path d="M491.52 612.352a230.912 223.744 0 1 0 461.824 0 230.912 223.744 0 1 0-461.824 0Z" fill="#E6B141"></path>
                                                        <path d="M662.016 686.592l33.28 10.752 33.28 6.144 40.448-8.704v13.824l-37.376 12.8-34.816-8.704zM668.672 549.376l33.792-10.752 32.768-6.144 40.96 8.192V527.36l-37.376-13.312-35.328 9.216z" fill="#D39548"></path>
                                                        <path d="M177.152 657.408c1.536 1.024 3.584 2.048 5.12 2.56l9.728-16.896c-1.536-1.024-3.584-1.536-5.12-2.56l-9.728 16.896z" fill="#EFC04B"></path>
                                                    </svg>
                                                    <span>{{ sub.Mola }}</span>
                                                </span>
                                            </div>
                                            <div class="task-income">
                                                <strong>💰 收入：</strong>
                                                <div class="income-content" v-html="formatIncomeMap(sub.Income)"></div>
                                            </div>
                                            <div class="task-errors">
                                                <strong>⚠️ 错误：</strong>
                                                <div class="error-content" v-html="formatMap(sub.Errors)"></div>
                                                <strong>📍 相关坐标：</strong>
                                                <div class="error-content" v-html="formatMap(sub.ErrorsMark)"></div>
                                            </div>
                                        </div>
                                    </div>
                                </div>
                                <div v-else class="no-tasks">
                                    <div class="no-tasks-icon">🔍</div>
                                    <p>暂无包含“{{ selectedErrorsByGroup[getItemKey(group)] }}”错误的路线</p>
                                </div>
                            </div>

                            <div v-else-if="isConfigGroup(group)" class="no-tasks">
                                <div class="no-tasks-icon">📭</div>
                                <p>暂无路线记录</p>
                            </div>
                        </div>
                    </div>
                </div>
            </section>

            <!-- 加载状态 -->
            <section v-else-if="loading" class="panel glass-card">
                <p class="loading-text">⏳ 正在加载分析数据...</p>
            </section>

            <!-- 无数据状态 -->
            <section v-else class="panel glass-card">
                <p class="no-data-text">📭 暂无数据，请选择日志文件</p>
            </section>
        </div>

        <!-- 回到顶部按钮 -->
        <button
            class="back-to-top-btn"
            @click="scrollToTop"
            title="回到顶部"
        >
            <span class="back-to-top-icon">⬆️</span>
            <span class="back-to-top-text">顶部</span>
        </button>

        <!-- 错误关键字管理弹框 -->
        <div v-if="showKeywordModal" class="error-modal-overlay" @click="closeKeywordModal">
            <div class="keyword-modal glass-modal" @click.stop>
                <div class="error-modal-header">
                    <h3>⚙ 错误关键字管理</h3>
                    <button class="modal-close-btn" @click="closeKeywordModal">✕</button>
                </div>
                <div class="error-modal-content">
                    <p class="keyword-modal-desc">这些关键字用于日志分析时识别错误行，修改后点击保存生效。</p>
                    <!-- 加载状态 -->
                    <div v-if="keywordsLoading" class="keyword-loading">⏳ 加载中...</div>
                    <!-- 关键字列表 -->
                    <div v-else class="keyword-list">
                        <div v-if="editKeywords.length === 0" class="keyword-empty">暂无关键字，请在下方添加</div>
                        <div
                            v-for="(kw, idx) in editKeywords"
                            :key="idx"
                            class="keyword-row"
                        >
                            <span class="keyword-text">{{ kw }}</span>
                            <button class="keyword-del-btn" @click="removeKeyword(idx)" title="删除此关键字">删除</button>
                        </div>
                    </div>
                    <!-- 新增输入区 -->
                    <div class="keyword-add-row">
                        <input
                            v-model="keywordNewInput"
                            class="keyword-input"
                            type="text"
                            placeholder="输入新关键字..."
                            @keydown.enter="addKeyword"
                        />
                        <button class="btn keyword-add-btn" @click="addKeyword">添加</button>
                    </div>
                    <!-- 操作按钮行 -->
                    <div class="keyword-actions">
                        <button
                            class="btn keyword-reset-btn"
                            :disabled="keywordResetting || keywordSaving"
                            @click="resetKeywords"
                        >{{ keywordResetting ? '重置中...' : '重置默认' }}</button>
                        <div class="keyword-actions-right">
                            <button
                                class="btn keyword-cancel-btn"
                                :disabled="keywordSaving || keywordResetting"
                                @click="closeKeywordModal"
                            >取消</button>
                            <button
                                class="btn keyword-save-btn"
                                :disabled="keywordSaving || keywordResetting"
                                @click="saveKeywords"
                            >{{ keywordSaving ? '保存中...' : '保存' }}</button>
                        </div>
                    </div>
                </div>
            </div>
        </div>

        <!-- 错误提取弹框 -->
        <div v-if="showErrorModal" class="error-modal-overlay" @click="closeErrorModal">
            <div class="error-modal glass-modal" @click.stop>
                <div class="error-modal-header">
                    <h3>⚠️ 错误信息提取</h3>
                    <button class="modal-close-btn" @click="closeErrorModal">✕</button>
                </div>
                <div class="error-modal-content">
                    <div class="error-summary-info">
                        <span><strong>配置组：</strong>{{ currentErrorGroup?.GroupName }}</span>
                        <span><strong>文件：</strong>{{ selectedFile }}</span>
                        <span><strong>错误总数：</strong>{{ extractedErrors.length }}</span>
                    </div>

                    <div v-if="extractedErrors.length > 0" class="error-table-container">
                        <div class="error-table-header">
                            <button class="copy-all-btn" @click="copyAllErrors">
                                📋 复制全部（含汇总信息）
                            </button>
                        </div>
                        <div class="error-table">
                            <table>
                                <thead>
                                    <tr>
                                        <th>序号</th>
                                        <th>子任务名称</th>
                                        <th>错误名称</th>
                                        <th>坐标</th>
                                        <th>次数</th>
                                        <th>时间</th>
                                        <th>操作</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    <tr v-for="(error, index) in extractedErrors" :key="index">
                                        <td>{{ index + 1 }}</td>
                                        <td>{{ error.taskName || '未知任务' }}</td>
                                        <td>{{ error.errorName || '未知错误' }}</td>
                                        <td>{{ error.coordinates || '无坐标' }}</td>
                                        <td>{{ error.count || 1 }}</td>
                                        <td>{{ error.ErrorTime || '未知时间' }}</td>
                                        <td>
                                            <button class="copy-single-btn" @click="copySingleError(error, index)" title="复制此错误（含汇总信息）">
                                                复制
                                            </button>
                                        </td>
                                    </tr>
                                </tbody>
                            </table>
                        </div>
                    </div>

                    <div v-else class="no-errors">
                        <div class="no-errors-icon">✅</div>
                        <p>该配置组暂无错误信息</p>
                    </div>
                </div>
            </div>
        </div>

        <!-- 配置组日志详情弹框 -->
        <div v-if="showGroupLogModal" class="error-modal-overlay" @click="closeGroupLogModal">
            <div class="group-log-modal glass-modal" @click.stop>
                <div class="error-modal-header">
                    <h3>📋 配置组日志详情</h3>
                    <button class="modal-close-btn" @click="closeGroupLogModal">✕</button>
                </div>
                <div class="group-log-info">
                    <span><strong>配置组：</strong>{{ currentLogGroup }}</span>
                    <span><strong>文件：</strong>{{ selectedFile }}</span>
                    <span><strong>执行次数：</strong>{{ groupLogSegments.length }}</span>
                </div>
                <div v-if="groupLogSegments.length > 0" class="group-log-tabs">
                    <div class="tab-list">
                        <button
                            v-for="(seg, idx) in groupLogSegments"
                            :key="idx"
                            class="tab-btn"
                            :class="{ 'tab-active': currentLogSegmentIndex === idx }"
                            @click="currentLogSegmentIndex = idx"
                        >
                            <span>第 {{ idx + 1 }} 次</span>
                            <span class="tab-time">{{ seg.start_time || '未知' }}</span>
                        </button>
                    </div>
                    <div class="tab-content">
                        <div class="log-toolbar">
                            <div class="log-time-range">
                                <span class="time-badge start">{{ groupLogSegments[currentLogSegmentIndex]?.start_time || '未知' }}</span>
                                <span class="duration-arrow">→</span>
                                <span class="time-badge end">{{ groupLogSegments[currentLogSegmentIndex]?.end_time || '未知' }}</span>
                            </div>
                            <div class="log-toolbar-btns">
                                <button class="btn export-log-btn" @click="exportGroupLog" title="导出为 .log 文件">
                                    📥 导出日志
                                </button>
                                <button
                                    class="btn export-log-btn combat-strategy-generate"
                                    :disabled="combatStrategyLoading || groupLogLoading || !groupLogSegments[currentLogSegmentIndex]?.lines?.length"
                                    @click="generateCombatStrategyFromLog"
                                    title="分析本次执行的完整日志，搜索筛选不影响生成内容"
                                >
                                    {{ combatStrategyLoading ? '正在分析日志...' : '生成json战斗策略' }}
                                </button>
                                <button
                                    class="btn export-log-btn combat-strategy-generate"
                                    :disabled="combatStrategyLoading || !!combatOptimizationSnapshot || groupLogLoading || !groupLogSegments[currentLogSegmentIndex]?.lines?.length"
                                    @click="optimizeCombatStrategyFromLog"
                                    title="按日志策略名称精确匹配 JSON 的 Info.Name，预览后确认覆盖真实文件"
                                >
                                    优化json策略
                                </button>
                            </div>
                            <div class="log-search-box">
                                <input
                                    v-model="logSearchKeyword"
                                    type="text"
                                    class="log-search-input"
                                    placeholder="搜索日志内容..."
                                    @keydown.enter="logSearchNext"
                                />
                                <span v-if="logSearchKeyword" class="log-search-count">
                                    {{ logMatchIndices.length > 0 ? logCurrentMatchIdx + 1 : 0 }}/{{ logMatchIndices.length }}
                                </span>
                                <button v-if="logSearchKeyword" class="log-search-nav" @click="logSearchPrev" title="上一个">▲</button>
                                <button v-if="logSearchKeyword" class="log-search-nav" @click="logSearchNext" title="下一个">▼</button>
                                <button v-if="logSearchKeyword" class="log-search-clear" @click="logSearchKeyword = ''" title="清除">✕</button>
                            </div>
                        </div>
                        <a-alert v-if="combatStrategyError" class="combat-strategy-error" type="error" show-icon :message="combatStrategyError" />
                        <div class="log-lines-container" ref="logLinesContainer">
                            <template v-for="(line, lineIdx) in groupLogSegments[currentLogSegmentIndex]?.lines" :key="lineIdx">
                                <div
                                    v-show="!logSearchKeyword || logMatches[lineIdx]"
                                    class="log-line"
                                    :class="[
                                        getLogLineClass(line),
                                        { 'log-line-highlight': logMatchIndices[logCurrentMatchIdx] === lineIdx }
                                    ]"
                                >
                                    <span class="line-number">{{ lineIdx + 1 }}</span>
                                    <span class="line-content" v-html="highlightLogLine(line)"></span>
                                </div>
                            </template>
                            <div v-if="logSearchKeyword && logMatchIndices.length === 0" class="log-no-match">
                                未找到匹配内容
                            </div>
                        </div>
                    </div>
                </div>
                <div v-else class="no-errors">
                    <div class="no-errors-icon">📭</div>
                    <p>{{ groupLogLoading ? '正在加载日志...' : '未找到该配置组的日志记录' }}</p>
                </div>
            </div>
        </div>

        <a-modal
            :open="showCombatTeamModal"
            title="选择生成策略的队伍"
            :width="680"
            ok-text="生成策略"
            cancel-text="取消"
            :confirm-loading="combatStrategyLoading"
            :ok-button-props="{ disabled: !selectedCombatTeamId || combatStrategyLoading }"
            @ok="confirmCombatStrategyTeam"
            @cancel="resetCombatStrategy"
        >
            <p class="combat-strategy-description">本次执行识别到多支队伍，请选择一队，仅分析该队伍的战斗记录。</p>
            <div class="combat-strategy-team-list" role="radiogroup" aria-label="日志中的战斗队伍">
                <label
                    v-for="team in combatStrategyTeams"
                    :key="team.id"
                    class="combat-strategy-team"
                    :class="{ 'combat-strategy-team-selected': selectedCombatTeamId === team.id }"
                >
                    <input v-model="selectedCombatTeamId" type="radio" name="combat-log-team" :value="team.id" :disabled="combatStrategyLoading" />
                    <span class="combat-strategy-team-text">{{ team.characters.join('、') }}<small>{{ team.battleCount }} 场战斗</small></span>
                </label>
            </div>
            <a-alert v-if="combatStrategyError" class="combat-strategy-error" type="error" show-icon :message="combatStrategyError" />
        </a-modal>

        <a-modal
            :open="showCombatStrategyModal"
            title="日志生成的 JSON 战斗策略"
            :width="'min(1440px, 96vw)'"
            :footer="null"
            :destroy-on-close="true"
            :mask-closable="false"
            @cancel="resetCombatStrategy"
        >
            <div v-if="combatStrategyResult" class="combat-strategy-preview">
                <div class="combat-strategy-characters">
                    <span v-for="character in combatStrategyResult.characters" :key="character">{{ character }}</span>
                </div>
                <p class="combat-strategy-description">分析范围：当前配置组第 {{ combatStrategySnapshot.segmentIndex + 1 }} 次执行的完整日志。</p>
                <div v-if="combatStrategyResult.summary" class="combat-strategy-summary">
                    <strong>优化依据</strong>
                    <p>{{ combatStrategyResult.summary }}</p>
                </div>
                <a-alert v-if="combatStrategyResult.warnings?.length" type="warning" show-icon message="注意事项">
                    <template #description>
                        <ul class="combat-strategy-warnings">
                            <li v-for="(warning, index) in combatStrategyResult.warnings" :key="index">{{ warning }}</li>
                        </ul>
                    </template>
                </a-alert>
                <a-alert type="info" show-icon message="生成结果尚未写入文件。可在下方编辑、下载 JSON，或点击“写入 BetterGI”保存至 User/AutoFight；同名文件会被覆盖。" />
                <JsonCombatStrategyEditor
                    :key="combatStrategyEditorKey"
                    :initial-strategy="combatStrategyResult.strategy"
                    :initial-file-name="combatStrategyResult.fileName"
                    :remember-file-name="false"
                />
            </div>
        </a-modal>

        <CombatLogOptimizationDialog
            v-if="combatOptimizationSnapshot"
            :snapshot="combatOptimizationSnapshot"
            @close="combatOptimizationSnapshot = null"
        />
        <GroupDetailDialog ref="groupDetailDialog" />
        <!-- 保存打开时的文件与组名快照，避免文件切换后串用上下文。 -->
        <HoeingMoraleAnalysisModal
            v-if="hoeingMoraleContext"
            :open="!!hoeingMoraleContext"
            :file="hoeingMoraleContext.file"
            :group-name="hoeingMoraleContext.groupName"
            @update:open="!$event && (hoeingMoraleContext = null)"
        />
    </div>
</template>

<script>
import api, { apiMethods } from '@/utils/api'
import GroupDetailDialog from '@/components/list-groups/GroupDetailDialog.vue'
import JsonCombatStrategyEditor from '@/components/mys-tool/JsonCombatStrategyEditor.vue'
import CombatLogOptimizationDialog from '@/components/mys-tool/CombatLogOptimizationDialog.vue'
// 收益分析的样式和数据生命周期由独立组件维护。
import HoeingMoraleAnalysisModal from './other/HoeingMoraleAnalysisModal.vue'

export default {
    name: 'Other',
    components: { GroupDetailDialog, JsonCombatStrategyEditor, CombatLogOptimizationDialog, HoeingMoraleAnalysisModal },
    data() {
        return {
            logFiles: [],
            selectedFile: '',
            // 仅记录当前打开的配置组分析上下文，不复用其他日志弹窗状态。
            hoeingMoraleContext: null,
            analysisData: [],
            taskTypeFilter: 'all',
            taskTypeFilters: [],
            loading: false,
            exportingRoutes: false,
            downloadingLog: false,
            expandedGroups: [],
            bookmarkVisible: false,
            currentActiveGroup: '',
            showErrorModal: false,
            currentErrorGroup: null,
            extractedErrors: [],
            selectedErrorsByGroup: {},
            reversedRoutesByGroup: {},
            routeThreshold: 30,
            showGroupLogModal: false,
            currentLogGroup: '',
            groupLogSegments: [],
            groupLogLoading: false,
            groupLogRequestId: 0,
            currentLogSegmentIndex: 0,
            logSearchKeyword: '',
            logCurrentMatchIdx: -1,
            combatOptimizationSnapshot: null,
            combatStrategyLoading: false,
            combatStrategyRequestId: 0,
            combatStrategyController: null,
            combatStrategySnapshot: null,
            combatStrategyTeams: [],
            selectedCombatTeamId: '',
            showCombatTeamModal: false,
            showCombatStrategyModal: false,
            combatStrategyResult: null,
            combatStrategyEditorKey: 0,
            combatStrategyError: '',
            // 错误关键字管理弹框状态
            showKeywordModal: false,
            editKeywords: [],
            keywordNewInput: '',
            keywordsLoading: false,
            keywordSaving: false,
            keywordResetting: false
        }
    },
    async mounted() {
        await this.loadLogFiles()
    },
    beforeUnmount() {
        this.resetCombatStrategy()
        this.groupLogRequestId += 1
    },
    watch: {
        selectedFile(newVal, oldVal) {
            this.closeGroupLogModal()
            // 切换文件时关闭旧分析，防止用户误把旧结果当成新文件数据。
            this.hoeingMoraleContext = null
            if (newVal && newVal !== oldVal) {
                this.loadAnalysisData()
            }
        },
        logSearchKeyword() {
            this.logCurrentMatchIdx = -1
            this.$nextTick(() => {
                if (this.logMatchIndices.length > 0) {
                    this.logCurrentMatchIdx = 0
                    this.scrollToMatch(0)
                }
            })
        },
        currentLogSegmentIndex: {
            flush: 'sync',
            handler() {
                this.resetCombatStrategy()
                this.logSearchKeyword = ''
                this.logCurrentMatchIdx = -1
            }
        }
    },
    computed: {
        logMatches() {
            const map = {}
            if (!this.logSearchKeyword) return map
            const seg = this.groupLogSegments[this.currentLogSegmentIndex]
            if (!seg || !seg.lines) return map
            const kw = this.logSearchKeyword.toLowerCase()
            seg.lines.forEach((line, idx) => {
                if (line.toLowerCase().includes(kw)) {
                    map[idx] = true
                }
            })
            return map
        },
        logMatchIndices() {
            return Object.keys(this.logMatches).map(Number)
        },
        totalMolaRevenue() {
            return this.analysisData.reduce((total, group) => {
                if (this.getTaskType(group) === 'one_dragon' || group.GroupName === '合计') return total
                const segments = Array.isArray(group.Segments) ? group.Segments : []
                return total + segments.reduce((sum, seg) => sum + Number(seg.Mola || 0), 0)
            }, 0)
        },
        configGroupCount() { return this.analysisData.filter(group => this.isConfigGroup(group)).length },
        builtinTaskCount() { return this.analysisData.filter(group => this.isBuiltinTask(group)).length },
        typeFilterCounts() { return { all: this.analysisData.length, group: this.configGroupCount, builtin: this.builtinTaskCount } },
        filteredAnalysisData() {
            if (this.taskTypeFilter === 'group') return this.analysisData.filter(group => this.isConfigGroup(group))
            if (this.taskTypeFilter === 'builtin') return this.analysisData.filter(group => this.isBuiltinTask(group))
            return this.analysisData
        }
    },
    methods: {
        // 仅当配置组内执行过「锄地一条龙」JS 脚本时展示收益分析入口。
        hasHoeingOneDragonScript(group) {
            if (!this.isConfigGroup(group)) return false
            const tasks = Array.isArray(group?.LogAnalysis2Json) ? group.LogAnalysis2Json : []
            return tasks.some(sub => {
                const name = String(sub?.JsonName || '')
                if (!name.includes('开始执行JS脚本')) return false
                return name.includes('锄地一条龙') || name.toLowerCase().includes('autohoeingonedragon')
            })
        },
        // 打开时固定日志文件和配置组名称，非锄地一条龙配置组不提供入口。
        openHoeingMoraleAnalysis(group) {
            if (!this.selectedFile || !this.hasHoeingOneDragonScript(group)) return
            this.hoeingMoraleContext = { file: this.selectedFile, groupName: group.GroupName }
        },
        // 统一识别任务类型，并为同名任务生成隔离状态的复合键
        getTaskType(group) { return group?.TaskType || 'group' },
        isConfigGroup(group) { return this.getTaskType(group) === 'group' },
        isBuiltinTask(group) { return this.getTaskType(group) === 'builtin' || this.getTaskType(group) === 'one_dragon' },
        getItemKey(group) { return `${this.getTaskType(group)}:${group?.GroupName || ''}` },
        canEditGroupSettings(group) {
            if (!this.isConfigGroup(group)) return false
            const groupName = group?.GroupName
            return typeof groupName === 'string' && groupName.trim().length > 0 && groupName.trim() !== '合计'
        },
        openGroupSettings(group) {
            if (!this.canEditGroupSettings(group)) return
            return this.$refs.groupDetailDialog.open(group.GroupName, 'settings')
        },
        async loadLogFiles() {
            try {
                const response = await api.get('/api/logFiles')
                this.logFiles = response.files || []
                if (this.logFiles.length > 0) {
                    this.selectedFile = this.logFiles[0]
                }
            } catch (error) {
                console.error('加载日志文件列表失败:', error)
                this.$message?.error('加载日志文件列表失败')
            }
        },

        async loadAnalysisData() {
            if (!this.selectedFile) return

            this.loading = true
            this.selectedErrorsByGroup = {}
            this.reversedRoutesByGroup = {}
            this.taskTypeFilter = 'all'
            try {
                const response = await api.get(`/api/LogAnalysis2Page?file=${encodeURIComponent(this.selectedFile)}`)
                this.analysisData = response.data || []
                this.taskTypeFilters = [
                    { value: 'all', label: '全部', count: this.analysisData.length },
                    { value: 'group', label: '配置组', count: this.analysisData.filter(group => this.isConfigGroup(group)).length },
                    { value: 'builtin', label: '内置任务', count: this.analysisData.filter(group => this.isBuiltinTask(group)).length }
                ]
                this.currentActiveGroup = ''
                this.expandedGroups = []
            } catch (error) {
                console.error('加载分析数据失败:', error)
                this.$message?.error('加载分析数据失败')
            } finally {
                this.loading = false
            }
        },

        async archiveGroup(group) {
            try {
                const archiveItem = {
                    GroupName: group.GroupName,
                    Segments: group.Segments
                }

                const response = await api.post('/api/archive', archiveItem)
                this.$message?.success('归档成功: ' + response)
            } catch (error) {
                console.error('归档失败:', error)
                this.$message?.error('归档失败')
            }
        },

        formatMap(mapData) {
            if (!mapData || Object.keys(mapData).length === 0) {
                return '(无记录)'
            }
            return Object.entries(mapData)
                .map(([k, v]) => `- ${k}：${v}`)
                .join('<br>')
        },

        errorSummaryEntries(group) {
            if (!group || !group.ErrorSummary) return []
            return Object.entries(group.ErrorSummary)
        },

        toggleErrorFilter(group, errorName) {
            if (!group || !group.GroupName) return

            const groupName = this.getItemKey(group)
            if (this.selectedErrorsByGroup[groupName] === errorName) {
                const nextFilters = { ...this.selectedErrorsByGroup }
                delete nextFilters[groupName]
                this.selectedErrorsByGroup = nextFilters
                return
            }

            this.selectedErrorsByGroup = {
                ...this.selectedErrorsByGroup,
                [groupName]: errorName
            }
        },

        isErrorSelected(group, errorName) {
            return Boolean(group && this.selectedErrorsByGroup[this.getItemKey(group)] === errorName)
        },

        toggleRouteOrder(group) {
            if (!group || !group.GroupName) return
            const groupName = this.getItemKey(group)
            this.reversedRoutesByGroup[groupName] = !this.reversedRoutesByGroup[groupName]
        },

        filteredRoutes(group) {
            const routes = Array.isArray(group && group.LogAnalysis2Json)
                ? group.LogAnalysis2Json
                : []
            const selectedError = group ? this.selectedErrorsByGroup[this.getItemKey(group)] : ''

            const visibleRoutes = selectedError ? routes.filter(route => (
                route.Errors && Object.prototype.hasOwnProperty.call(route.Errors, selectedError)
            )) : routes
            return group && this.reversedRoutesByGroup[this.getItemKey(group)]
                ? [...visibleRoutes].reverse()
                : visibleRoutes
        },

        formatIncomeMap(mapData) {
            if (!mapData || Object.keys(mapData).length === 0) {
                return '(无记录)'
            }
            return Object.entries(mapData)
                .sort((a, b) => Number(b[1]) - Number(a[1]))
                .map(
                    ([k, v]) =>
                        `<span style="display:inline-block;margin:3px 8px 3px 0;padding:3px 10px;border-radius:999px;border:1px solid rgba(244,91,143,0.28);background:#fff0f6;color:#593a4a;font-weight:700;font-size:12px;white-space:nowrap;">${k}：${v}</span>`
                )
                .join('')
        },

        formatMola(value) {
            const num = Number(value || 0)
            return num.toLocaleString('zh-CN')
        },

        formatFileName(fileName) {
            if (!fileName) return ''
            if (fileName.length > 50) {
                return fileName.substring(0, 47) + '...'
            }
            return fileName
        },

        toggleGroupDetails(group) {
            const groupName = typeof group === 'string' ? group : this.getItemKey(group)
            const index = this.expandedGroups.indexOf(groupName)
            if (index > -1) {
                this.expandedGroups.splice(index, 1)
            } else {
                this.expandedGroups = [groupName]
            }
        },

        toggleBookmark() {
            this.bookmarkVisible = !this.bookmarkVisible
        },

        scrollToGroup(group) {
            const groupName = this.getItemKey(group)
            this.bookmarkVisible = true
            const element = document.getElementById(`group-${encodeURIComponent(groupName)}`)
            if (element) {
                element.scrollIntoView({
                    behavior: 'smooth',
                    block: 'start',
                    inline: 'nearest'
                })
                this.currentActiveGroup = groupName
                if (!this.expandedGroups.includes(groupName)) {
                    this.expandedGroups = [groupName]
                }
            }
        },

        countJsScripts(group) {
            if (!group.LogAnalysis2Json || group.LogAnalysis2Json.length === 0) return 0
            return group.LogAnalysis2Json.filter(sub => sub.JsonName && sub.JsonName.includes('开始执行JS脚本')).length
        },

        countMapRoutes(group) {
            if (!group.LogAnalysis2Json || group.LogAnalysis2Json.length === 0) return 0
            return group.LogAnalysis2Json.filter(sub => sub.JsonName && sub.JsonName.includes('开始执行地图追踪任务')).length
        },

        countShortRoutes(group) {
            if (!group.LogAnalysis2Json || group.LogAnalysis2Json.length === 0) return 0
            return group.LogAnalysis2Json.filter(sub => {
                if (!sub.JsonName || !sub.JsonName.includes('开始执行地图追踪任务')) return false
                if (!sub.Consuming) return false
                const seconds = this.parseConsumingToSeconds(sub.Consuming)
                return seconds > 0 && seconds < this.routeThreshold
            }).length
        },

        parseConsumingToSeconds(consuming) {
            if (!consuming) return 0
            let totalSeconds = 0
            const minMatch = consuming.match(/(\d+)m/)
            if (minMatch) {
                totalSeconds += parseInt(minMatch[1]) * 60
            }
            const secMatch = consuming.match(/([\d.]+)s/)
            if (secMatch) {
                totalSeconds += parseFloat(secMatch[1])
            }
            return totalSeconds
        },

        isShortRoute(consuming) {
            if (!consuming) return false
            const seconds = this.parseConsumingToSeconds(consuming)
            return seconds > 0 && seconds < this.routeThreshold
        },

        formatGroupName(groupName) {
            if (!groupName) return ''
            if (groupName.length > 20) {
                return groupName.substring(0, 17) + '...'
            }
            return groupName
        },

        testClick() {
            try {
                const pageHeader = document.querySelector('.page-header')
                if (pageHeader) {
                    pageHeader.scrollIntoView({
                        behavior: 'smooth',
                        block: 'start'
                    })
                }
                window.scrollTo({
                    top: 0,
                    behavior: 'smooth'
                })
                document.documentElement.scrollTop = 0
                document.body.scrollTop = 0
            } catch (error) {
                console.error('滚动失败:', error)
            }
        },

        scrollToTop() {
            try {
                const pageHeader = document.querySelector('.page-header')
                if (pageHeader) {
                    pageHeader.scrollIntoView({
                        behavior: 'smooth',
                        block: 'start'
                    })
                }
                window.scrollTo({
                    top: 0,
                    behavior: 'smooth'
                })
                document.documentElement.scrollTop = 0
                document.body.scrollTop = 0
            } catch (error) {
                console.error('滚动到顶部失败:', error)
            }
        },

        lookIncome() {
            const incomeElements = document.querySelectorAll('.income');
            incomeElements.forEach(el => {
                if (el.style.display === 'none') {
                    el.style.display = 'block';
                } else {
                    el.style.display = 'none';
                }
            });
        },

        extractErrors(group) {
            this.currentErrorGroup = group;
            this.extractedErrors = [];

            const errors = [];

            if (group.LogAnalysis2Json && group.LogAnalysis2Json.length > 0) {
                group.LogAnalysis2Json.forEach(subTask => {
                    if (subTask.Errors && Object.keys(subTask.Errors).length > 0) {
                        Object.entries(subTask.Errors).forEach(([errorName, errorCount]) => {
                            let coordinates = '无坐标';

                            if (subTask.ErrorsMark && Object.keys(subTask.ErrorsMark).length > 0) {
                                coordinates = Object.entries(subTask.ErrorsMark)
                                    .map(([key, value]) => `${key}: ${value}`)
                                    .join(', ');
                            }

                            errors.push({
                                taskName: subTask.JsonName,
                                errorName: errorName,
                                coordinates: coordinates,
                                count: errorCount,
                                ErrorTime: subTask.ErrorTime,
                            });
                        });
                    }
                });
            }

            if (group.ErrorSummary && Object.keys(group.ErrorSummary).length > 0) {
                Object.entries(group.ErrorSummary).forEach(([errorName, errorCount]) => {
                    const existingError = errors.find(err => err.errorName === errorName);
                    if (!existingError) {
                        errors.push({
                            taskName: '配置组级别',
                            errorName: errorName,
                            coordinates: '无坐标',
                            count: errorCount
                        });
                    }
                });
            }

            this.extractedErrors = errors;
            this.showErrorModal = true;

            if (errors.length > 0) {
                this.$message?.success(`成功提取到 ${errors.length} 条错误信息！`);
            } else {
                this.$message?.info('该配置组暂无错误信息');
            }
        },

        closeErrorModal() {
            this.showErrorModal = false;
            this.currentErrorGroup = null;
            this.extractedErrors = [];
        },

        async viewGroupLog(group) {
            this.resetCombatStrategy()
            const requestId = ++this.groupLogRequestId
            this.currentLogGroup = group.GroupName;
            this.groupLogSegments = [];
            this.currentLogSegmentIndex = 0;
            this.groupLogLoading = true;
            this.showGroupLogModal = true;

            try {
                const response = await api.get(`/api/groupLog?file=${encodeURIComponent(this.selectedFile)}&group=${encodeURIComponent(group.GroupName)}&type=${encodeURIComponent(this.getTaskType(group))}`);
                if (requestId !== this.groupLogRequestId || !this.showGroupLogModal) return
                this.groupLogSegments = response.segments || [];
            } catch (error) {
                if (requestId !== this.groupLogRequestId || !this.showGroupLogModal) return
                console.error('获取配置组日志失败:', error);
                this.$message?.error('获取配置组日志失败');
            } finally {
                if (requestId === this.groupLogRequestId) this.groupLogLoading = false
            }
        },

        closeGroupLogModal() {
            this.resetCombatStrategy()
            this.groupLogRequestId += 1
            this.groupLogLoading = false
            this.showGroupLogModal = false;
            this.currentLogGroup = '';
            this.groupLogSegments = [];
            this.currentLogSegmentIndex = 0;
        },

        optimizeCombatStrategyFromLog() {
            if (this.combatStrategyLoading || this.groupLogLoading || !this.showGroupLogModal || this.combatOptimizationSnapshot) return
            const segment = this.groupLogSegments[this.currentLogSegmentIndex]
            if (!Array.isArray(segment?.lines) || !segment.lines.length) return
            this.resetCombatStrategy()
            this.combatOptimizationSnapshot = {
                logLines: segment.lines.map(line => String(line)),
                sourceFileName: this.selectedFile,
                groupName: this.currentLogGroup,
                segmentIndex: this.currentLogSegmentIndex
            }
        },

        resetCombatStrategy() {
            this.combatOptimizationSnapshot = null
            this.combatStrategyRequestId += 1
            this.combatStrategyController?.abort()
            this.combatStrategyController = null
            this.combatStrategyLoading = false
            this.combatStrategySnapshot = null
            this.combatStrategyTeams = []
            this.selectedCombatTeamId = ''
            this.showCombatTeamModal = false
            this.showCombatStrategyModal = false
            this.combatStrategyResult = null
            this.combatStrategyError = ''
        },

        async generateCombatStrategyFromLog() {
            if (this.combatStrategyLoading || this.groupLogLoading || !this.showGroupLogModal) return
            const segment = this.groupLogSegments[this.currentLogSegmentIndex]
            if (!Array.isArray(segment?.lines) || segment.lines.length === 0) {
                this.combatStrategyError = '当前执行没有可用于生成战斗策略的日志。'
                return
            }
            this.resetCombatStrategy()
            this.combatStrategySnapshot = {
                logLines: segment.lines.map(line => String(line)),
                sourceFileName: this.selectedFile,
                groupName: this.currentLogGroup,
                segmentIndex: this.currentLogSegmentIndex
            }
            await this.requestCombatLogStrategy()
        },

        async confirmCombatStrategyTeam() {
            if (!this.selectedCombatTeamId || this.combatStrategyLoading) return
            await this.requestCombatLogStrategy(this.selectedCombatTeamId)
        },

        async requestCombatLogStrategy(teamId = '') {
            const snapshot = this.combatStrategySnapshot
            if (!snapshot || this.combatStrategyLoading) return
            const payload = teamId ? { ...snapshot, teamId } : { ...snapshot }
            if (new Blob([JSON.stringify(payload)]).size > 16 * 1024 * 1024) {
                this.combatStrategyError = '本次执行日志超过 16 MiB，请选择日志较少的执行记录后重试。'
                return
            }
            const controller = new AbortController()
            const requestId = ++this.combatStrategyRequestId
            this.combatStrategyController = controller
            this.combatStrategyLoading = true
            this.combatStrategyError = ''
            try {
                const response = await apiMethods.generateCombatStrategyFromLog(payload, controller.signal)
                if (!this.isCurrentCombatStrategyRequest(requestId, snapshot, controller)) return
                const result = response?.data
                if (response?.status !== 'success' || !result) throw new Error(response?.message || response?.error || '生成策略失败，请稍后重试。')
                if (result.needsClarification) {
                    this.combatStrategyError = result.clarification || result.summary || '日志中没有有效的四人队伍或对应战斗证据，请选择包含自动战斗记录的执行。'
                    return
                }
                if (result.needsTeamSelection) {
                    if (!Array.isArray(result.teams) || result.teams.length === 0) throw new Error('日志未返回可选择的有效队伍。')
                    this.combatStrategyTeams = result.teams
                    this.selectedCombatTeamId = result.teams[0].id
                    this.showCombatTeamModal = true
                    return
                }
                if (!result.strategy?.Info || !Array.isArray(result.strategy?.Actions) || result.characters?.length !== 4 || !result.fileName) throw new Error('生成结果不完整，请重新生成策略。')
                this.combatStrategyResult = result
                this.combatStrategyEditorKey += 1
                this.showCombatTeamModal = false
                this.showCombatStrategyModal = true
            } catch (error) {
                if (!this.isCurrentCombatStrategyRequest(requestId, snapshot, controller)) return
                this.combatStrategyError = error?.error_code === 'NETWORK_TIMEOUT' ? '生成战斗策略超时，请稍后重试。' : error?.error || error?.message || '生成战斗策略失败，请稍后重试。'
            } finally {
                if (requestId === this.combatStrategyRequestId) {
                    this.combatStrategyLoading = false
                    this.combatStrategyController = null
                }
            }
        },

        isCurrentCombatStrategyRequest(requestId, snapshot, controller) {
            return !controller.signal.aborted && requestId === this.combatStrategyRequestId && this.showGroupLogModal && snapshot.sourceFileName === this.selectedFile && snapshot.groupName === this.currentLogGroup && snapshot.segmentIndex === this.currentLogSegmentIndex
        },

        exportGroupLog() {
            const seg = this.groupLogSegments[this.currentLogSegmentIndex]
            if (!seg || !seg.lines || seg.lines.length === 0) {
                this.$message?.warning('当前没有可导出的日志内容')
                return
            }
            const content = seg.lines.join('\n')
            const safeGroup = (this.currentLogGroup || 'log').replace(/[\\/:*?"<>|]/g, '_')
            const safeTime = (seg.start_time || '').replace(/[\\/:*?"<>|]/g, '_')
            const fileName = `${safeGroup}_${safeTime}.log`
            const blob = new Blob([content], { type: 'text/plain;charset=utf-8;' })
            const url = URL.createObjectURL(blob)
            const link = document.createElement('a')
            link.href = url
            link.download = fileName
            document.body.appendChild(link)
            link.click()
            document.body.removeChild(link)
            URL.revokeObjectURL(url)
            this.$message?.success(`已导出：${fileName}`)
        },

        getLogLineClass(line) {
            if (!line) return '';
            if (line.includes('[ERR]') || line.includes('错误') || line.includes('Error') || line.includes('error')) {
                return 'log-line-error';
            }
            if (line.includes('[WARN]') || line.includes('警告') || line.includes('Warning')) {
                return 'log-line-warn';
            }
            if (line.includes('加载完成') || line.includes('执行结束')) {
                return 'log-line-marker';
            }
            return '';
        },

        highlightLogLine(line) {
            if (!line) return '';
            if (!this.logSearchKeyword) return this.escapeHtml(line);
            const escaped = this.escapeHtml(line);
            const kw = this.escapeHtml(this.logSearchKeyword);
            const regex = new RegExp(kw.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'gi');
            return escaped.replace(regex, '<mark class="log-search-hl">$&</mark>');
        },

        escapeHtml(str) {
            return str.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
        },

        logSearchPrev() {
            if (this.logMatchIndices.length === 0) return;
            this.logCurrentMatchIdx = this.logCurrentMatchIdx <= 0
                ? this.logMatchIndices.length - 1
                : this.logCurrentMatchIdx - 1;
            this.scrollToMatch(this.logCurrentMatchIdx);
        },

        logSearchNext() {
            if (this.logMatchIndices.length === 0) return;
            this.logCurrentMatchIdx = this.logCurrentMatchIdx >= this.logMatchIndices.length - 1
                ? 0
                : this.logCurrentMatchIdx + 1;
            this.scrollToMatch(this.logCurrentMatchIdx);
        },

        scrollToMatch(matchIdx) {
            const lineIdx = this.logMatchIndices[matchIdx];
            if (lineIdx === undefined) return;
            this.$nextTick(() => {
                const container = this.$refs.logLinesContainer;
                if (!container) return;
                const lines = container.querySelectorAll('.log-line');
                if (lines[lineIdx]) {
                    lines[lineIdx].scrollIntoView({ block: 'center', behavior: 'smooth' });
                }
            });
        },

        copyAllErrors() {
            const summaryInfo = [
                `配置组: ${this.currentErrorGroup?.GroupName || '未知配置组'}`,
                `文件: ${this.selectedFile || '未知文件'}`,
                `错误总数: ${this.extractedErrors.length}`,
                `提取时间: ${new Date().toLocaleString()}`,
                '======\n'
            ].join('\n');

            const errorDetails = this.extractedErrors.map(err => {
                return `子任务: ${err.taskName || '未知任务'}, 错误: ${err.errorName || '未知错误'}, 坐标: ${err.coordinates || '无坐标'}, 次数: ${err.count || 1}\n======`;
            }).join('\n');

            const fullText = summaryInfo + errorDetails;
            this.copyToClipboard(fullText);
        },

        copySingleError(error, index) {
            const summaryInfo = [
                `配置组: ${this.currentErrorGroup?.GroupName || '未知配置组'}`,
                `文件: ${this.selectedFile || '未知文件'}`,
                `错误总数: ${this.extractedErrors.length}`,
                `当前错误序号: ${index + 1}`,
                `提取时间: ${new Date().toLocaleString()}`,
                ''
            ].join('\n');

            const errorDetail = `子任务: ${error.taskName || '未知任务'}, 错误: ${error.errorName || '未知错误'}, 坐标: ${error.coordinates || '无坐标'}, 次数: ${error.count || 1}`;

            const fullText = summaryInfo + errorDetail;
            this.copyToClipboard(fullText);
        },

        copyToClipboard(text) {
            const textarea = document.createElement('textarea');
            textarea.value = text;
            document.body.appendChild(textarea);
            textarea.select();
            document.execCommand('copy');
            document.body.removeChild(textarea);
            this.$message?.success('复制成功！（包含配置组、文件、错误总数等汇总信息）');
        },

        viewLogDetail() {
            if (!this.selectedFile) {
                this.$message?.warning('请先选择一个日志文件');
                return;
            }
            this.$router.push({
                path: '/logDetail',
                query: { file: this.selectedFile }
            });
        },

        async downloadFullLog() {
            if (!this.selectedFile || this.downloadingLog) return
            this.downloadingLog = true
            try {
                const response = await api.get(`/api/logInfo?fileName=${encodeURIComponent(this.selectedFile)}`)
                const content = typeof response === 'string' ? response : String(response || '')
                if (!content) {
                    this.$message?.warning('当前日志文件没有可下载内容')
                    return
                }
                const safeFileName = String(this.selectedFile).replace(/[\\/:*?"<>|]/g, '_')
                const fileName = safeFileName.toLowerCase().endsWith('.log') ? safeFileName : `${safeFileName}.log`
                const blob = new Blob([content], { type: 'text/plain;charset=utf-8;' })
                const url = URL.createObjectURL(blob)
                const link = document.createElement('a')
                link.href = url
                link.download = fileName
                document.body.appendChild(link)
                link.click()
                document.body.removeChild(link)
                URL.revokeObjectURL(url)
                this.$message?.success(`已下载：${fileName}`)
            } catch (error) {
                console.error('下载完整日志失败:', error)
                this.$message?.error('下载完整日志失败')
            } finally {
                this.downloadingLog = false
            }
        },

        formatIncomeDetailForCsv(mapData) {
            if (!mapData || Object.keys(mapData).length === 0) {
                return ''
            }
            return Object.entries(mapData)
                .sort((a, b) => Number(b[1]) - Number(a[1]))
                .map(([k, v]) => `${k}:${v}`)
                .join('; ')
        },

        escapeCsvCell(value) {
            const str = value === null || value === undefined ? '' : String(value)
            if (/[",\n\r]/.test(str)) {
                return `"${str.replace(/"/g, '""')}"`
            }
            return str
        },

        downloadCsvFile(csvText, fileName) {
            const blob = new Blob([`\uFEFF${csvText}`], { type: 'text/csv;charset=utf-8;' })
            const url = URL.createObjectURL(blob)
            const link = document.createElement('a')
            link.href = url
            link.download = fileName
            document.body.appendChild(link)
            link.click()
            document.body.removeChild(link)
            URL.revokeObjectURL(url)
        },

        async exportEfficiencyRoutes() {
            if (!this.selectedFile) {
                this.$message?.warning('请先选择一个日志文件')
                return
            }
            if (this.exportingRoutes) return

            this.exportingRoutes = true
            try {
                const response = await api.get(`/api/LogAnalysis2EfficiencyRoutes?file=${encodeURIComponent(this.selectedFile)}`)
                const routes = response?.data || []
                if (!Array.isArray(routes) || routes.length === 0) {
                    this.$message?.info('没有可导出的路线数据')
                    return
                }

                const header = [
                    '序号',
                    '配置组',
                    '路线',
                    '开始时间',
                    '结束时间',
                    '耗时',
                    '耗时(秒)',
                    '收入总数',
                    '每分钟收入',
                    '错误数',
                    '收入明细'
                ]

                const lines = [header.map(this.escapeCsvCell).join(',')]
                routes.forEach((r, idx) => {
                    const row = [
                        idx + 1,
                        r.GroupName || '',
                        r.RouteName || '',
                        r.StartTime || '',
                        r.EndTime || '',
                        r.Consuming || '',
                        r.DurationSec || 0,
                        r.IncomeTotal || 0,
                        typeof r.IncomePerMin === 'number' ? r.IncomePerMin.toFixed(2) : '0.00',
                        r.ErrorTotal || 0,
                        this.formatIncomeDetailForCsv(r.Income)
                    ]
                    lines.push(row.map(this.escapeCsvCell).join(','))
                })

                const safeBase = String(this.selectedFile || 'log').replace(/[\\/:*?"<>|]/g, '_')
                const fileName = `效率路线_${safeBase}.csv`
                this.downloadCsvFile(lines.join('\n'), fileName)
                this.$message?.success(`已导出：${fileName}`)
            } catch (error) {
                console.error('导出效率路线失败:', error)
                this.$message?.error('导出效率路线失败')
            } finally {
                this.exportingRoutes = false
            }
        },

        // 打开错误关键字管理弹框，从后端拉取当前关键字列表
        async openKeywordModal() {
            this.showKeywordModal = true
            this.keywordsLoading = true
            this.keywordNewInput = ''
            try {
                const response = await api.get('/api/errorKeywords')
                // 后端返回 keywords（当前生效）和 defaults（默认列表），编辑时使用当前生效列表
                this.editKeywords = Array.isArray(response?.keywords) ? [...response.keywords] : []
            } catch (error) {
                console.error('获取错误关键字失败:', error)
                this.$message?.error('获取错误关键字失败')
                this.editKeywords = []
            } finally {
                this.keywordsLoading = false
            }
        },

        // 关闭弹框并清空临时编辑状态
        closeKeywordModal() {
            this.showKeywordModal = false
            this.editKeywords = []
            this.keywordNewInput = ''
        },

        // 将输入框内容添加到编辑列表（去空、去重）
        addKeyword() {
            const kw = this.keywordNewInput.trim()
            if (!kw) {
                this.$message?.warning('关键字不能为空')
                return
            }
            if (this.editKeywords.includes(kw)) {
                this.$message?.warning('该关键字已存在')
                return
            }
            this.editKeywords.push(kw)
            this.keywordNewInput = ''
        },

        // 从编辑列表中删除指定位置的关键字
        removeKeyword(index) {
            this.editKeywords.splice(index, 1)
        },

        // 保存当前编辑的关键字列表到后端
        async saveKeywords() {
            this.keywordSaving = true
            try {
                const response = await api.post('/api/errorKeywords', { keywords: this.editKeywords })
                this.editKeywords = Array.isArray(response?.keywords) ? response.keywords : this.editKeywords
                this.$message?.success('错误关键字已保存')
                this.closeKeywordModal()
            } catch (error) {
                console.error('保存错误关键字失败:', error)
                this.$message?.error('保存错误关键字失败')
            } finally {
                this.keywordSaving = false
            }
        },

        // 重置为后端默认关键字列表
        async resetKeywords() {
            this.keywordResetting = true
            try {
                const response = await api.post('/api/errorKeywords/reset', {})
                this.editKeywords = Array.isArray(response?.keywords) ? [...response.keywords] : []
                this.$message?.success('已重置为默认关键字')
            } catch (error) {
                console.error('重置错误关键字失败:', error)
                this.$message?.error('重置错误关键字失败')
            } finally {
                this.keywordResetting = false
            }
        }
    }
}
</script>

<style scoped>
/* ─── 清透樱花粉玻璃卡片主题变量 ─────────────────── */
.other-page {
    --pink: #f45b8f;
    --pink-soft: #ff85ad;
    --pink-bg: #ffedf4;
    --ink-title: #36222c;
    --ink-body: #593a4a;
    --ink-sub: #866374;
    --glass-bg: rgba(255, 255, 255, 0.78);
    --glass-border: rgba(255, 255, 255, 0.94);
    --glass-shadow: 0 8px 24px rgba(235, 95, 148, 0.09);
    --maxw: 1360px;

    position: relative;
    min-height: 100vh;
    min-height: 100dvh;
    padding: 16px 0 64px;
    color: var(--ink-title);
    background-color: var(--pink-bg);
    font-family: "PingFang SC", "Microsoft YaHei", -apple-system, BlinkMacSystemFont, sans-serif;
    overflow-x: hidden;
    -webkit-tap-highlight-color: transparent;
}

.other-page *,
.other-page *::before,
.other-page *::after {
    box-sizing: border-box;
}

button,
select,
input {
    font-family: inherit;
}

/* 静态樱花波点与柔光背景（零性能负担） */
.bg-pattern {
    position: fixed;
    inset: 0;
    background-image: radial-gradient(rgba(244, 91, 143, 0.16) 1.5px, transparent 1.5px);
    background-size: 20px 20px;
    z-index: 0;
    pointer-events: none;
}

.bg-glow {
    position: fixed;
    inset: 0;
    z-index: 0;
    pointer-events: none;
    background:
        radial-gradient(circle at 10% 8%, rgba(255, 179, 209, 0.42), transparent 42%),
        radial-gradient(circle at 90% 24%, rgba(214, 232, 255, 0.44), transparent 45%),
        radial-gradient(circle at 48% 92%, rgba(255, 194, 219, 0.36), transparent 48%);
}

/* 核心玻璃卡片 */
.glass-card {
    background: var(--glass-bg);
    border: 1.5px solid var(--glass-border);
    border-radius: 20px;
    box-shadow:
        var(--glass-shadow),
        inset 0 1px 0 rgba(255, 255, 255, 0.98);
    backdrop-filter: blur(14px) saturate(140%);
    -webkit-backdrop-filter: blur(14px) saturate(140%);
}

/* ─── 悬浮玻璃顶栏 ───────────────────────────────── */
.page-header {
    position: relative;
    z-index: 10;
    width: 92%;
    max-width: var(--maxw);
    margin: 0 auto 14px;
    padding: 14px 20px;
}

.header-content {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 14px;
    flex-wrap: wrap;
}

.header-left {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
}

.back-btn {
    height: 36px;
    padding: 0 13px;
    border: 1px solid rgba(244, 91, 143, 0.28);
    border-radius: 12px;
    background: rgba(255, 255, 255, 0.88);
    color: var(--pink);
    font-size: 13px;
    font-weight: 700;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    cursor: pointer;
    white-space: nowrap;
    transition: transform 0.15s ease, background 0.15s ease, border-color 0.15s ease;
}

.back-btn:hover {
    transform: translateX(-2px);
    background: #fff;
    border-color: var(--pink);
}

.header-logo {
    flex: none;
}

.logo-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 42px;
    height: 42px;
    font-size: 20px;
    background: linear-gradient(135deg, #ff7aa8, #f45b8f);
    border-radius: 13px;
    color: #fff;
    box-shadow: 0 4px 12px rgba(244, 91, 143, 0.25);
}

.header-title-group {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
}

.eyebrow {
    color: var(--pink);
    font-size: 11px;
    font-weight: 800;
    letter-spacing: 1.6px;
}

.page-header h1 {
    margin: 0;
    color: var(--ink-title);
    font-size: 20px;
    font-weight: 800;
    line-height: 1.2;
}

.header-pill {
    padding: 4px 12px;
    border-radius: 999px;
    background: rgba(244, 91, 143, 0.12);
    border: 1px solid rgba(244, 91, 143, 0.25);
    color: var(--pink);
    font-size: 12px;
    font-weight: 700;
}

/* ─── 主容器 ─────────────────────────────────────── */
.container {
    position: relative;
    z-index: 1;
    width: 92%;
    max-width: var(--maxw);
    margin: 0 auto;
}

.panel {
    padding: 18px 20px;
    margin-bottom: 16px;
}

/* ─── 文件选择器面板 ─────────────────────────────── */
.file-selector-panel {
    padding: 14px 20px;
}

.file-selector-header {
    display: flex;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
}

.file-label-group {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    flex: none;
}

.file-icon {
    font-size: 17px;
}

.file-selector-header h3 {
    color: var(--ink-title);
    font-size: 15px;
    margin: 0;
    font-weight: 800;
    white-space: nowrap;
}

.file-select {
    flex: 1;
    min-width: 220px;
    height: 38px;
    padding: 0 12px;
    border: 1px solid rgba(244, 91, 143, 0.28);
    border-radius: 12px;
    color: var(--ink-title);
    background-color: rgba(255, 255, 255, 0.9);
    font-size: 13.5px;
    font-weight: 700;
    cursor: pointer;
    outline: none;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
}

.file-select:focus {
    border-color: var(--pink);
    box-shadow: 0 0 0 3px rgba(244, 91, 143, 0.14);
}

.file-select:disabled {
    opacity: 0.55;
    cursor: not-allowed;
}

.file-selector-actions {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
}

.btn {
    height: 36px;
    padding: 0 15px;
    border: none;
    border-radius: 12px;
    font-size: 13px;
    font-weight: 700;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    white-space: nowrap;
    transition: transform 0.15s ease, box-shadow 0.15s ease, background 0.15s ease;
}

.btn:hover:not(:disabled) {
    transform: translateY(-1px);
}

.btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
}

.view-detail-btn {
    background: linear-gradient(135deg, #60a5fa, #3b82f6);
    color: #fff;
    box-shadow: 0 3px 10px rgba(59, 130, 246, 0.24);
}

.download-full-btn {
    background: rgba(255, 255, 255, 0.9);
    color: var(--pink);
    border: 1px solid rgba(244, 91, 143, 0.3);
}

.download-full-btn:hover:not(:disabled) {
    background: #fff;
    border-color: var(--pink);
}

.export-route-btn {
    background: linear-gradient(135deg, #34d399, #10b981);
    color: #fff;
    box-shadow: 0 3px 10px rgba(16, 185, 129, 0.24);
}

/* ─── 书签快速导航 ───────────────────────────────── */
.bookmark-nav {
    position: fixed;
    top: 50%;
    right: 0;
    transform: translateY(-50%);
    z-index: 90;
    max-height: 70vh;
    border-right: none;
    border-radius: 18px 0 0 18px;
    overflow: hidden;
    box-shadow: -6px 4px 24px rgba(235, 95, 148, 0.14);
}

.bookmark-header {
    background: linear-gradient(135deg, #ff7aa8, #f45b8f);
    color: #fff;
    padding: 10px 14px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    font-weight: 800;
    font-size: 13px;
    cursor: pointer;
}

.bookmark-toggle-hint {
    font-size: 11px;
    opacity: 0.9;
}

.bookmark-list {
    max-height: 58vh;
    overflow-y: auto;
    padding: 6px 0;
    background: rgba(255, 255, 255, 0.92);
}

.bookmark-list::-webkit-scrollbar {
    width: 4px;
}

.bookmark-list::-webkit-scrollbar-thumb {
    background: #f5b5ce;
    border-radius: 999px;
}

.bookmark-item {
    display: flex;
    align-items: center;
    padding: 8px 12px;
    cursor: pointer;
    transition: background 0.15s ease;
    border-bottom: 1px solid rgba(244, 91, 143, 0.08);
    gap: 8px;
    min-width: 210px;
}

.bookmark-item:hover {
    background: #fff0f6;
}

.bookmark-item.active {
    background: #ffe6f0;
    border-left: 3px solid var(--pink);
    padding-left: 9px;
    font-weight: 800;
}

.bookmark-number {
    background: rgba(244, 91, 143, 0.14);
    color: var(--pink);
    font-size: 11px;
    font-weight: 800;
    padding: 1px 6px;
    border-radius: 999px;
    min-width: 20px;
    text-align: center;
    flex-shrink: 0;
}

.bookmark-name {
    flex: 1;
    font-size: 12.5px;
    color: var(--ink-title);
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.bookmark-time {
    font-size: 11px;
    color: var(--ink-sub);
    background: rgba(255, 255, 255, 0.85);
    padding: 1px 6px;
    border-radius: 8px;
    font-weight: 700;
    flex-shrink: 0;
}

.slide-left-enter-active,
.slide-left-leave-active {
    transition: all 0.2s ease;
}

.slide-left-enter-from,
.slide-left-leave-to {
    opacity: 0;
    transform: translateX(20px);
}

/* ─── 分析面板头部与控制项 ───────────────────────── */
.panel-title {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 12px;
    margin-bottom: 18px;
    padding-bottom: 14px;
    border-bottom: 1.5px dashed rgba(244, 91, 143, 0.24);
}

.panel-title-left,
.panel-title-right {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 10px;
}

.panel-title h2 {
    margin: 0;
    font-size: 18px;
    font-weight: 800;
    color: var(--ink-title);
}

.stats-badge {
    padding: 5px 12px;
    border-radius: 999px;
    background: rgba(244, 91, 143, 0.12);
    border: 1px solid rgba(244, 91, 143, 0.25);
    color: var(--pink);
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-weight: 800;
    font-size: 12.5px;
}

/* 任务类型筛选按钮沿用樱花玻璃色系 */
.type-filter-group {
    display: inline-flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px;
}

.type-filter-btn {
    min-height: 32px;
    padding: 4px 11px;
    color: var(--ink-body);
    font-size: 12px;
    font-weight: 700;
    background: rgba(255, 255, 255, 0.78);
    border: 1px solid rgba(244, 91, 143, 0.24);
    border-radius: 999px;
    cursor: pointer;
}

.type-filter-btn span {
    margin-left: 3px;
    color: var(--pink);
    font-variant-numeric: tabular-nums;
}

.type-filter-btn.type-filter-active {
    color: #fff;
    background: linear-gradient(135deg, #ff7aa8, #f45b8f);
    border-color: transparent;
}

.type-filter-btn.type-filter-active span {
    color: #fff;
}

.total-mola-badge {
    background: #fef3c7;
    color: #92400e;
    padding: 5px 13px;
    border-radius: 999px;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-weight: 800;
    border: 1px solid #fde68a;
    white-space: nowrap;
}

.total-mola-negative {
    background: #ffe4e6;
    color: #be123c;
    border-color: #fecdd3;
}

.total-mola-label {
    font-size: 12px;
}

.total-mola-value {
    font-size: 14px;
    font-variant-numeric: tabular-nums;
}

.threshold-setting {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    background: rgba(255, 255, 255, 0.86);
    padding: 4px 11px;
    border-radius: 12px;
    border: 1px solid rgba(244, 91, 143, 0.24);
}

.threshold-label,
.threshold-unit {
    font-size: 12.5px;
    color: var(--ink-body);
    font-weight: 700;
    white-space: nowrap;
}

.threshold-input {
    width: 52px;
    height: 26px;
    padding: 0 6px;
    border: 1px solid rgba(244, 91, 143, 0.3);
    border-radius: 8px;
    font-size: 13px;
    color: var(--pink);
    text-align: center;
    font-weight: 800;
    background: #fff;
    outline: none;
}

.threshold-input:focus {
    border-color: var(--pink);
}

/* ─── 配置组玻璃卡片 ─────────────────────────────── */
.group-card {
    background: rgba(255, 255, 255, 0.88);
    border: 1px solid rgba(244, 91, 143, 0.22);
    border-left: 4px solid var(--pink);
    border-radius: 18px;
    margin-bottom: 16px;
    overflow: hidden;
    transition: border-color 0.15s ease, background 0.15s ease;
}

.group-card:last-child {
    margin-bottom: 0;
}

.group-card:hover {
    background: rgba(255, 255, 255, 0.96);
    border-color: rgba(244, 91, 143, 0.42);
}

.group-header {
    padding: 16px 18px;
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 16px;
}

.group-title {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    flex: 1;
    min-width: 0;
    cursor: pointer;
}

.group-icon {
    flex: none;
    width: 40px;
    height: 40px;
    border-radius: 12px;
    font-size: 19px;
    background: #fff0f6;
    border: 1px solid rgba(244, 91, 143, 0.25);
    display: grid;
    place-items: center;
}

.group-main-info {
    flex: 1;
    min-width: 0;
}

.group-name {
    margin: 0 0 6px;
    font-size: 16px;
    color: var(--ink-title);
    font-weight: 800;
    line-height: 1.35;
    word-break: break-word;
}

/* 内置任务与一条龙使用独立色彩标签 */
.task-type-badge {
    display: inline-flex;
    margin: 0 0 7px;
    padding: 3px 10px;
    border-radius: 999px;
    font-size: 11.5px;
    font-weight: 800;
}

.builtin-badge {
    color: #a34d0a;
    background: #fff3df;
    border: 1px solid #f7c987;
}

.one-dragon-badge {
    color: #6844a5;
    background: #f1eaff;
    border: 1px solid #d7c4ff;
}

.group-stats {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
}

.stat-badge {
    display: inline-flex;
    align-items: center;
    padding: 2px 9px;
    border-radius: 999px;
    font-size: 11.5px;
    font-weight: 700;
    white-space: nowrap;
}

.stat-js {
    background: #e2f7ec;
    color: #1f8a52;
    border: 1px solid rgba(31, 138, 82, 0.24);
}

.stat-route {
    background: #e6f4ff;
    color: #1677ff;
    border: 1px solid #bae0ff;
}

.stat-short {
    background: #fff7e6;
    color: #d46b08;
    border: 1px solid #ffd591;
}

.group-segments-list {
    margin-top: 8px;
    display: flex;
    flex-direction: column;
    gap: 6px;
}

.group-time-info {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
}

.time-badge {
    padding: 2px 8px;
    border-radius: 8px;
    font-size: 12px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
}

.time-badge.start {
    background: rgba(226, 247, 236, 0.8);
    color: #1f8a52;
    border: 1px solid rgba(31, 138, 82, 0.22);
}

.time-badge.end {
    background: rgba(255, 241, 240, 0.85);
    color: #cf1322;
    border: 1px solid #ffa39e;
}

.duration-arrow {
    color: var(--ink-sub);
    font-weight: 800;
    font-size: 12px;
}

.duration-badge {
    background: #fff0f6;
    color: var(--pink);
    border: 1px solid rgba(244, 91, 143, 0.25);
    padding: 2px 9px;
    border-radius: 999px;
    font-size: 12px;
    font-weight: 700;
}

.mola-pill {
    background: #fef3c7;
    color: #92400e;
    padding: 2px 10px;
    border-radius: 999px;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: 12px;
    font-weight: 800;
    border: 1px solid #fde68a;
}

.group-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
    justify-content: flex-end;
    flex-shrink: 0;
}

.group-actions .btn {
    height: 34px;
    padding: 0 13px;
    font-size: 12.5px;
}

.group-settings-btn {
    background: linear-gradient(135deg, #a78bfa, #8b5cf6);
    color: #fff;
}

.archive-btn-always {
    background: linear-gradient(135deg, #34d399, #10b981);
    color: #fff;
}

.error-extract-btn {
    background: linear-gradient(135deg, #fb7185, #e11d48);
    color: #fff;
}

.group-log-btn {
    background: linear-gradient(135deg, #60a5fa, #3b82f6);
    color: #fff;
}

.toggle-btn {
    background: rgba(255, 240, 246, 0.95);
    color: var(--pink);
    border: 1px solid rgba(244, 91, 143, 0.3);
}

/* ─── 配置组展开详情区 ───────────────────────────── */
.group-content {
    padding: 18px 20px 20px;
    background: rgba(255, 248, 251, 0.72);
    border-top: 1px dashed rgba(244, 91, 143, 0.24);
    display: flex;
    flex-direction: column;
    gap: 16px;
}

.section-title {
    color: var(--ink-title);
    font-size: 14.5px;
    font-weight: 800;
    margin: 0 0 10px;
    display: flex;
    align-items: center;
    gap: 8px;
}

.income-toggle-title {
    cursor: pointer;
    justify-content: space-between;
}

.income-click-tip {
    font-size: 11.5px;
    font-weight: 700;
    color: var(--pink);
    background: #fff;
    padding: 2px 9px;
    border-radius: 999px;
    border: 1px solid rgba(244, 91, 143, 0.25);
}

.error-section,
.income-section,
.tasks-section {
    padding: 14px 16px;
    background: rgba(255, 255, 255, 0.85);
    border-radius: 15px;
    border: 1px solid rgba(244, 91, 143, 0.18);
}

.error-summary {
    font-size: 13px;
    color: var(--ink-body);
    line-height: 1.6;
}

.income {
    display: none;
}

.error-filter-summary {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
}

.error-filter-item {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    max-width: 100%;
    padding: 5px 11px;
    color: var(--ink-body);
    font-size: 12.5px;
    font-weight: 700;
    background: #fff;
    border: 1px solid rgba(225, 29, 72, 0.25);
    border-radius: 999px;
    cursor: pointer;
    transition: all 0.15s ease;
}

.error-filter-item:hover {
    color: #be123c;
    border-color: rgba(225, 29, 72, 0.5);
}

.error-filter-item-active {
    color: #fff;
    background: linear-gradient(135deg, #fb7185, #e11d48);
    border-color: #e11d48;
}

.error-filter-name {
    min-width: 0;
    overflow-wrap: anywhere;
}

.error-filter-count {
    flex: none;
    padding: 0 7px;
    color: #be123c;
    font-weight: 800;
    background: rgba(225, 29, 72, 0.1);
    border-radius: 999px;
}

.error-filter-item-active .error-filter-count {
    color: #be123c;
    background: #fff;
}

.error-summary-empty {
    color: var(--ink-sub);
    font-size: 12.5px;
}

.route-details-title {
    flex-wrap: wrap;
}

.route-order-btn {
    padding: 2px 10px;
    color: var(--pink);
    font-size: 12px;
    font-weight: 700;
    background: #fff0f6;
    border: 1px solid rgba(244, 91, 143, 0.28);
    border-radius: 999px;
    cursor: pointer;
}

.route-order-btn:hover,
.route-order-btn[aria-pressed="true"] {
    background: var(--pink);
    color: #fff;
    border-color: var(--pink);
}

.route-filter-status {
    margin-left: auto;
    padding: 2px 10px;
    color: #be123c;
    font-size: 12px;
    font-weight: 700;
    background: #ffe4e6;
    border: 1px solid #fecdd3;
    border-radius: 999px;
}

/* ─── 子路线卡片网格 ─────────────────────────────── */
.tasks-grid {
    display: grid;
    gap: 12px;
    grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
}

.task-card {
    background: rgba(255, 255, 255, 0.94);
    border: 1px solid rgba(244, 91, 143, 0.2);
    border-left: 3.5px solid rgba(244, 91, 143, 0.55);
    border-radius: 14px;
    padding: 14px;
    transition: transform 0.15s ease, border-color 0.15s ease;
}

.task-card:hover {
    transform: translateY(-2px);
    border-color: rgba(244, 91, 143, 0.45);
}

.task-card-short {
    border-color: #fcd34d !important;
    border-left: 3.5px solid #f59e0b !important;
    background: rgba(255, 251, 235, 0.94) !important;
}

.task-card-short .task-name {
    color: #b45309 !important;
}

.task-header {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    margin-bottom: 10px;
    padding-bottom: 8px;
    border-bottom: 1px dashed rgba(244, 91, 143, 0.18);
}

.task-icon {
    font-size: 15px;
    flex: none;
}

.task-name {
    margin: 0;
    color: var(--ink-title);
    font-size: 14px;
    font-weight: 800;
    line-height: 1.35;
    word-break: break-all;
}

.task-details {
    display: flex;
    flex-direction: column;
    gap: 8px;
}

.task-time {
    display: flex;
    align-items: center;
    gap: 5px;
    flex-wrap: wrap;
}

.task-time-label {
    color: var(--ink-sub);
    font-weight: 700;
    font-size: 11.5px;
}

.task-start,
.task-end,
.task-duration {
    padding: 1px 7px;
    border-radius: 7px;
    font-size: 11.5px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
}

.task-start {
    background: #e2f7ec;
    color: #1f8a52;
}

.task-end {
    background: #fff1f0;
    color: #cf1322;
}

.task-duration {
    background: #fff0f6;
    color: var(--pink);
}

.task-mola {
    background: #fef3c7;
    color: #92400e;
    padding: 1px 8px;
    border-radius: 999px;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-weight: 800;
    font-size: 11.5px;
    border: 1px solid #fde68a;
}

.task-income strong,
.task-errors strong {
    display: block;
    font-size: 12px;
    color: var(--ink-sub);
    margin-top: 4px;
}

.income-content,
.error-content {
    background: rgba(255, 245, 250, 0.72);
    padding: 6px 10px;
    border-radius: 9px;
    border: 1px solid rgba(244, 91, 143, 0.16);
    margin-top: 3px;
    font-size: 12px;
    color: var(--ink-body);
    line-height: 1.5;
    word-break: break-word;
}

.no-tasks {
    text-align: center;
    padding: 28px;
    color: var(--ink-sub);
    font-size: 13px;
    font-weight: 600;
}

.no-tasks-icon {
    font-size: 32px;
    margin-bottom: 6px;
}

.loading-text,
.no-data-text {
    text-align: center;
    color: var(--ink-sub);
    font-size: 14px;
    font-weight: 700;
    padding: 48px 20px;
}

/* ─── 回到顶部悬浮按钮 ───────────────────────────── */
.back-to-top-btn {
    position: fixed;
    bottom: 24px;
    right: 24px;
    width: 50px;
    height: 50px;
    background: linear-gradient(135deg, #ff7aa8, #f45b8f);
    color: #fff;
    border: 2px solid rgba(255, 255, 255, 0.9);
    border-radius: 50%;
    cursor: pointer;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    box-shadow: 0 6px 18px rgba(244, 91, 143, 0.34);
    transition: transform 0.15s ease;
    z-index: 85;
    font-weight: 800;
}

.back-to-top-btn:hover {
    transform: translateY(-2px);
}

.back-to-top-icon {
    font-size: 14px;
    line-height: 1;
}

.back-to-top-text {
    font-size: 10px;
    line-height: 1.2;
}

/* ─── 弹窗遮罩与玻璃弹框（修复层级避免被顶栏遮挡） ─── */
.error-modal-overlay {
    position: fixed;
    inset: 0;
    background: rgba(54, 34, 44, 0.32);
    backdrop-filter: blur(8px);
    -webkit-backdrop-filter: blur(8px);
    display: flex;
    justify-content: center;
    align-items: center;
    padding: 16px;
    z-index: 1000;
}

.glass-modal {
    background: linear-gradient(160deg, rgba(255, 251, 253, 0.96), rgba(255, 240, 246, 0.94));
    border: 1.5px solid rgba(255, 255, 255, 0.95);
    border-radius: 22px;
    box-shadow: 0 20px 50px rgba(54, 34, 44, 0.22);
    width: 100%;
    max-width: 1060px;
    max-height: 86vh;
    display: flex;
    flex-direction: column;
    overflow: hidden;
}

.error-modal-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 14px 20px;
    background: linear-gradient(135deg, #ff7aa8, #f45b8f);
    color: #fff;
}

.error-modal-header h3 {
    margin: 0;
    color: #fff;
    font-size: 16px;
    font-weight: 800;
}

.modal-close-btn {
    width: 30px;
    height: 30px;
    border-radius: 50%;
    background: rgba(255, 255, 255, 0.22);
    border: 1px solid rgba(255, 255, 255, 0.5);
    color: #fff;
    font-size: 14px;
    font-weight: 800;
    cursor: pointer;
    display: grid;
    place-items: center;
    transition: background 0.15s ease;
}

.modal-close-btn:hover {
    background: rgba(255, 255, 255, 0.38);
}

.error-modal-content {
    padding: 18px 20px;
    overflow-y: auto;
    flex: 1;
}

.error-summary-info,
.group-log-info {
    display: flex;
    flex-wrap: wrap;
    gap: 10px 20px;
    padding: 12px 16px;
    font-size: 13px;
    color: var(--ink-body);
    background: rgba(255, 255, 255, 0.85);
    border-bottom: 1px dashed rgba(244, 91, 143, 0.24);
}

.error-summary-info {
    border-radius: 13px;
    border: 1px solid rgba(244, 91, 143, 0.2);
    margin-bottom: 14px;
}

.error-table-container {
    border: 1px solid rgba(244, 91, 143, 0.22);
    border-radius: 14px;
    overflow: hidden;
    background: #fff;
}

.error-table-header {
    display: flex;
    justify-content: flex-end;
    padding: 10px 14px;
    background: #fff0f6;
    border-bottom: 1px solid rgba(244, 91, 143, 0.2);
}

.copy-all-btn {
    background: linear-gradient(135deg, #ff7aa8, #f45b8f);
    color: #fff;
    border: none;
    padding: 6px 14px;
    border-radius: 10px;
    font-size: 12.5px;
    font-weight: 700;
    cursor: pointer;
}

.error-table {
    width: 100%;
    overflow-x: auto;
    font-size: 12.5px;
    color: var(--ink-body);
}

.error-table table {
    width: 100%;
    border-collapse: collapse;
}

.error-table th,
.error-table td {
    padding: 10px 12px;
    text-align: left;
    border-bottom: 1px solid rgba(244, 91, 143, 0.12);
    white-space: nowrap;
}

.error-table th {
    background: rgba(255, 237, 244, 0.85);
    font-weight: 800;
    color: var(--ink-title);
}

.copy-single-btn {
    background: #e2f7ec;
    color: #1f8a52;
    border: 1px solid rgba(31, 138, 82, 0.28);
    padding: 4px 10px;
    border-radius: 8px;
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
}

.copy-single-btn:hover {
    background: #1f8a52;
    color: #fff;
}

.no-errors {
    text-align: center;
    padding: 36px 20px;
    color: var(--ink-sub);
}

.no-errors-icon {
    font-size: 36px;
    margin-bottom: 8px;
}

/* ─── 配置组日志详情标签与代码区 ─────────────────── */
.group-log-tabs {
    display: flex;
    flex-direction: column;
    flex: 1;
    overflow: hidden;
}

.tab-list {
    display: flex;
    gap: 4px;
    background: rgba(255, 255, 255, 0.72);
    border-bottom: 1.5px solid rgba(244, 91, 143, 0.2);
    overflow-x: auto;
    padding: 8px 16px 0;
    flex-shrink: 0;
}

.tab-btn {
    padding: 8px 14px;
    border: none;
    border-radius: 10px 10px 0 0;
    background: transparent;
    cursor: pointer;
    font-size: 12.5px;
    font-weight: 700;
    color: var(--ink-sub);
    border-bottom: 2.5px solid transparent;
    transition: all 0.15s ease;
    white-space: nowrap;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 2px;
}

.tab-btn:hover {
    color: var(--pink);
    background: rgba(255, 240, 246, 0.6);
}

.tab-btn.tab-active {
    color: var(--pink);
    border-bottom-color: var(--pink);
    background: #fff0f6;
}

.tab-time {
    font-size: 11px;
    font-weight: 600;
    color: var(--ink-sub);
}

.tab-content {
    flex: 1;
    overflow-y: auto;
    padding: 14px 18px;
}

.log-toolbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 12px;
    gap: 10px;
    flex-wrap: wrap;
}

.log-time-range,
.log-toolbar-btns {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
}

.export-log-btn {
    height: 32px;
    padding: 0 12px;
    font-size: 12px;
    border-radius: 10px;
    background: linear-gradient(135deg, #34d399, #10b981);
    color: #fff;
}

.combat-strategy-generate {
    background: linear-gradient(135deg, #ff7aa8, #f45b8f);
    white-space: nowrap;
}

.log-search-box {
    display: flex;
    align-items: center;
    gap: 5px;
    background: #282c34;
    border: 1px solid #444;
    border-radius: 10px;
    padding: 3px 8px;
}

.log-search-input {
    background: transparent;
    border: none;
    color: #e5e7eb;
    font-size: 12.5px;
    outline: none;
    width: 170px;
    padding: 3px 0;
}

.log-search-count {
    color: #9ca3af;
    font-size: 11.5px;
    min-width: 36px;
    text-align: center;
}

.log-search-nav,
.log-search-clear {
    background: transparent;
    border: 1px solid #555;
    color: #d1d5db;
    cursor: pointer;
    padding: 1px 6px;
    border-radius: 5px;
    font-size: 11px;
}

.log-lines-container {
    font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
    font-size: 12.5px;
    line-height: 1.6;
    background: #1e1e24;
    color: #e2e8f0;
    border-radius: 14px;
    padding: 14px;
    max-height: 54vh;
    overflow-y: auto;
}

.log-line {
    display: flex;
    gap: 12px;
    padding: 1px 0;
}

.log-line:hover {
    background: rgba(255, 255, 255, 0.05);
}

.line-number {
    color: #64748b;
    min-width: 36px;
    text-align: right;
    user-select: none;
    flex-shrink: 0;
    font-size: 11.5px;
}

.line-content {
    word-break: break-all;
    white-space: pre-wrap;
    flex: 1;
}

.log-line-error .line-content {
    color: #fca5a5;
}

.log-line-warn .line-content {
    color: #fcd34d;
}

.log-line-marker .line-content {
    color: #7dd3fc;
    font-weight: 700;
}

.log-search-hl {
    background: #fde047;
    color: #1e1e24;
    border-radius: 2px;
    padding: 0 2px;
}

.log-line-highlight {
    background: rgba(253, 224, 71, 0.12) !important;
    border-left: 3px solid #facc15;
    padding-left: 6px;
}

.log-no-match {
    color: #94a3b8;
    text-align: center;
    padding: 24px;
}

/* 战斗策略生成弹窗样式 */
.combat-strategy-error {
    margin: 10px 0;
}

.combat-strategy-description {
    opacity: 0.85;
    line-height: 1.6;
}

.combat-strategy-team-list {
    display: grid;
    gap: 10px;
}

.combat-strategy-team {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 14px;
    border: 1px solid rgba(244, 91, 143, 0.28);
    border-radius: 12px;
    cursor: pointer;
}

.combat-strategy-team-selected {
    border-color: var(--pink);
    background: #fff0f6;
}

.combat-strategy-team-text {
    min-width: 0;
    overflow-wrap: anywhere;
}

.combat-strategy-team-text small {
    display: block;
    margin-top: 4px;
    opacity: 0.72;
}

.combat-strategy-preview {
    display: grid;
    gap: 12px;
    min-width: 0;
}

.combat-strategy-characters {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
}

.combat-strategy-characters span {
    padding: 4px 12px;
    border: 1px solid rgba(244, 91, 143, 0.35);
    border-radius: 999px;
    background: #fff0f6;
    color: var(--pink);
    font-weight: 700;
}

.combat-strategy-summary p {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    margin: 6px 0 0;
    line-height: 1.6;
}

.combat-strategy-warnings {
    margin: 0;
    padding-left: 18px;
}

/* ─── 手机端适配 (≤ 768px) ───────────────────────── */
@media (max-width: 768px) {
    .other-page {
        padding: 10px 0 44px;
    }

    .page-header,
    .container {
        width: 94%;
    }

    .page-header {
        padding: 12px 14px;
        border-radius: 18px;
        margin-bottom: 12px;
    }

    .file-selector-header {
        flex-direction: column;
        align-items: stretch;
        gap: 10px;
    }

    .file-select {
        min-width: 0;
        width: 100%;
    }

    .file-selector-actions {
        display: grid;
        grid-template-columns: repeat(2, minmax(0, 1fr));
        gap: 8px;
    }

    .bookmark-nav {
        position: relative;
        top: auto;
        right: auto;
        transform: none;
        width: 94%;
        max-height: none;
        margin: 0 auto 12px;
        border-right: 1.5px solid var(--glass-border);
        border-radius: 18px;
    }

    .bookmark-list {
        max-height: 200px;
    }

    .bookmark-item {
        min-width: 0;
    }

    .panel {
        padding: 14px;
        border-radius: 18px;
        margin-bottom: 12px;
    }

    .panel-title {
        flex-direction: column;
        align-items: stretch;
    }

    .panel-title-left,
    .panel-title-right {
        width: 100%;
    }

    .export-route-btn {
        flex: 1;
    }

    .group-header {
        flex-direction: column;
        align-items: stretch;
        padding: 14px;
    }

    .group-actions {
        display: grid;
        grid-template-columns: repeat(2, minmax(0, 1fr));
        gap: 8px;
    }

    .group-actions .toggle-btn {
        grid-column: 1 / -1;
    }

    .group-content {
        padding: 12px;
    }

    .tasks-grid {
        grid-template-columns: 1fr;
    }

    .back-to-top-btn {
        bottom: 16px;
        right: 16px;
        width: 44px;
        height: 44px;
    }

    .log-search-box,
    .log-search-input {
        width: 100%;
    }
}

/* ─── 错误关键字管理弹框样式 ─────────────────────── */
/* 弹框尺寸较小，适合关键字管理 */
.keyword-modal {
    max-width: 560px;
}

/* 说明文字 */
.keyword-modal-desc {
    color: var(--ink-sub);
    font-size: 13px;
    margin: 0 0 14px;
    line-height: 1.5;
}

/* 加载占位 */
.keyword-loading {
    color: var(--ink-sub);
    font-size: 13px;
    padding: 20px 0;
    text-align: center;
}

/* 关键字列表容器 */
.keyword-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
    max-height: 320px;
    overflow-y: auto;
    margin-bottom: 14px;
    padding-right: 2px;
}

/* 空列表占位文字 */
.keyword-empty {
    color: var(--ink-sub);
    font-size: 13px;
    padding: 16px 0;
    text-align: center;
    border: 1.5px dashed rgba(244, 91, 143, 0.3);
    border-radius: 10px;
}

/* 单行关键字：文本 + 删除按钮横向排列 */
.keyword-row {
    display: flex;
    align-items: center;
    gap: 8px;
    background: rgba(255, 255, 255, 0.85);
    border: 1px solid rgba(244, 91, 143, 0.18);
    border-radius: 10px;
    padding: 7px 12px;
}

/* 关键字文本，溢出截断 */
.keyword-text {
    flex: 1;
    font-size: 13.5px;
    color: var(--ink-body);
    word-break: break-all;
}

/* 删除按钮 */
.keyword-del-btn {
    flex-shrink: 0;
    padding: 2px 10px;
    border-radius: 7px;
    border: 1px solid rgba(244, 91, 143, 0.4);
    background: rgba(255, 240, 246, 0.9);
    color: var(--pink);
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
    transition: background 0.12s;
}

.keyword-del-btn:hover {
    background: rgba(244, 91, 143, 0.15);
}

/* 新增关键字输入行 */
.keyword-add-row {
    display: flex;
    gap: 8px;
    margin-bottom: 16px;
}

/* 新增关键字文本框 */
.keyword-input {
    flex: 1;
    padding: 7px 12px;
    border: 1.5px solid rgba(244, 91, 143, 0.3);
    border-radius: 10px;
    font-size: 13.5px;
    color: var(--ink-title);
    background: rgba(255, 255, 255, 0.9);
    outline: none;
    transition: border-color 0.15s;
}

.keyword-input:focus {
    border-color: var(--pink);
}

/* 添加按钮 */
.keyword-add-btn {
    background: linear-gradient(135deg, #ff7aa8, #f45b8f);
    color: #fff;
    border: none;
    padding: 7px 16px;
    border-radius: 10px;
    font-size: 13px;
    font-weight: 700;
    cursor: pointer;
    white-space: nowrap;
}

/* 操作按钮行：重置在左，保存/取消在右 */
.keyword-actions {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    padding-top: 4px;
    border-top: 1px dashed rgba(244, 91, 143, 0.2);
    margin-top: 4px;
}

.keyword-actions-right {
    display: flex;
    gap: 8px;
}

/* 重置默认按钮 */
.keyword-reset-btn {
    padding: 7px 14px;
    border-radius: 10px;
    border: 1.5px solid rgba(244, 91, 143, 0.35);
    background: rgba(255, 240, 246, 0.9);
    color: var(--pink);
    font-size: 13px;
    font-weight: 700;
    cursor: pointer;
}

.keyword-reset-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
}

/* 取消按钮 */
.keyword-cancel-btn {
    padding: 7px 16px;
    border-radius: 10px;
    border: 1.5px solid rgba(89, 58, 74, 0.2);
    background: rgba(255, 255, 255, 0.85);
    color: var(--ink-body);
    font-size: 13px;
    font-weight: 700;
    cursor: pointer;
}

.keyword-cancel-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
}

/* 保存按钮 */
.keyword-save-btn {
    padding: 7px 20px;
    border-radius: 10px;
    border: none;
    background: linear-gradient(135deg, #ff7aa8, #f45b8f);
    color: #fff;
    font-size: 13px;
    font-weight: 700;
    cursor: pointer;
}

.keyword-save-btn:disabled {
    opacity: 0.55;
    cursor: not-allowed;
}

/* 入口按钮：与同组按钮风格一致 */
.error-keyword-btn {
    background: rgba(255, 240, 246, 0.9);
    color: var(--pink);
    border: 1.5px solid rgba(244, 91, 143, 0.35);
    padding: 7px 14px;
    border-radius: 10px;
    font-size: 13px;
    font-weight: 700;
    cursor: pointer;
    transition: background 0.12s;
}

.error-keyword-btn:hover {
    background: rgba(244, 91, 143, 0.12);
}
</style>

<style>
/* 暗色主题只保留页面语义映射，基础令牌直接继承全局暗色主题。 */
html[data-theme="dark"] .other-page {
  --pink: var(--abgi-accent-text);
  --pink-soft: var(--abgi-accent-text);
  --pink-bg: var(--abgi-bg);
  --ink-title: var(--abgi-text);
  --ink-body: var(--abgi-text);
  --ink-sub: var(--abgi-text-secondary);
  --glass-bg: var(--abgi-surface);
  --glass-border: var(--abgi-border);
  --glass-shadow: var(--abgi-shadow);
  color: var(--abgi-text);
  background: var(--abgi-bg-gradient);
}
html[data-theme="dark"] .other-page :is(.bg-pattern, .bg-glow) { background: none; }
/* 仅指定的外层玻璃容器保留背景模糊，避免嵌套玻璃发生合成异常。 */
html[data-theme="dark"] .other-page :is(.page-header, .file-selector-panel, .bookmark-nav, .bookmark-list) {
   background: var(--abgi-surface);
   color: var(--abgi-text);
   border-color: var(--abgi-border);
   box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .other-page .glass-card {
   backdrop-filter: none !important;
   -webkit-backdrop-filter: none !important;
}
html[data-theme="dark"] .other-page :is(.page-header, .file-selector-panel, .bookmark-nav, .bookmark-list) {
   backdrop-filter: blur(20px) saturate(180%);
   -webkit-backdrop-filter: blur(20px) saturate(180%);
}
/* 主分析面板使用实体深灰，内部配置组和任务卡片使用稳定的次级表面。 */
html[data-theme="dark"] .other-page .analysis-panel {
   background: var(--abgi-surface-solid);
   backdrop-filter: none !important;
   -webkit-backdrop-filter: none !important;
}
html[data-theme="dark"] .other-page :is(.group-card, .task-card) {
   background: var(--abgi-surface-2);
   border-color: var(--abgi-border);
   box-shadow: none;
   backdrop-filter: none !important;
   -webkit-backdrop-filter: none !important;
}
html[data-theme="dark"] .other-page :is(.error-table-container, .log-lines-container) { background: var(--abgi-surface-2); color: var(--abgi-text); border-color: var(--abgi-border); }
html[data-theme="dark"] .other-page :is(.group-card:hover, .task-card:hover) { background: var(--abgi-surface-hover); border-color: var(--abgi-accent); }
html[data-theme="dark"] .other-page :is(.group-content, .error-section, .income-section, .tasks-section, .threshold-setting, .income-content, .error-content, .error-summary-info, .group-log-info, .error-table-header, .error-table th, .tab-list, .log-search-box, .keyword-row) {
  background: var(--abgi-surface-2);
  color: var(--abgi-text);
  border-color: var(--abgi-border);
}
html[data-theme="dark"] .other-page :is(.panel-title, .task-header, .bookmark-item, .error-table th, .error-table td, .keyword-actions) { border-color: var(--abgi-separator); }
html[data-theme="dark"] .other-page :is(.bookmark-item:hover, .tab-btn:hover) { background: var(--abgi-surface-hover); color: var(--abgi-accent-text); }
html[data-theme="dark"] .other-page :is(.bookmark-item.active, .combat-strategy-team-selected) { background: var(--abgi-accent-soft); color: var(--abgi-accent-text); border-color: var(--abgi-accent); }
/* 普通操作采用次级块底色，字段独立使用深色输入表面。 */
html[data-theme="dark"] .other-page :is(button, .back-btn, .btn, .copy-all-btn, .copy-single-btn, .error-filter-item, .route-order-btn) {
  background: var(--abgi-surface-2) !important;
  color: var(--abgi-text) !important;
  border-color: var(--abgi-border) !important;
  box-shadow: none;
}
html[data-theme="dark"] .other-page :is(input, select, .file-select, .threshold-input, .keyword-input, .log-search-input) { background: var(--abgi-field) !important; color: var(--abgi-text) !important; border-color: var(--abgi-field-border) !important; box-shadow: none; }
html[data-theme="dark"] .other-page button:hover:not(:disabled) { background: var(--abgi-surface-hover) !important; border-color: var(--abgi-accent) !important; }
html[data-theme="dark"] .other-page :is(input:focus, select:focus) { border-color: var(--abgi-accent) !important; }
html[data-theme="dark"] .other-page :is(input, select)::placeholder { color: var(--abgi-text-muted); }
/* 当前标签、选中筛选与保存操作保留清晰的蓝色激活反馈。 */
html[data-theme="dark"] .other-page :is(.tab-btn.tab-active, .error-filter-item-active, .route-order-btn[aria-pressed="true"]) { background: var(--abgi-accent-soft) !important; color: var(--abgi-accent-text) !important; border-color: var(--abgi-accent) !important; }
html[data-theme="dark"] .other-page :is(.keyword-save-btn, .combat-strategy-generate) { background: var(--abgi-accent) !important; color: var(--abgi-text) !important; border-color: var(--abgi-accent) !important; }
/* 各种收益、时间及数量标签移除浅底，保留原文及原来的状态信息。 */
html[data-theme="dark"] .other-page :is(.logo-icon, .bookmark-header, .header-pill, .bookmark-number, .bookmark-time, .stats-badge, .total-mola-badge, .total-mola-negative, .group-icon, .stat-js, .stat-route, .stat-short, .time-badge.start, .time-badge.end, .duration-badge, .mola-pill, .income-click-tip, .error-filter-count, .route-filter-status, .task-start, .task-end, .task-duration, .task-mola, .combat-strategy-characters span) {
  background: var(--abgi-surface-2);
  color: var(--abgi-text);
  border-color: var(--abgi-border);
  box-shadow: none;
}
/* 快速路线原有样式包含强制浅底，深色下同样需要强制覆盖。 */
html[data-theme="dark"] .other-page .task-card-short { background: var(--abgi-accent-soft) !important; border-color: var(--abgi-accent) !important; }
html[data-theme="dark"] .other-page .task-card-short .task-name { color: var(--abgi-text) !important; }
/* 收益内容由脚本生成内联颜色，仅覆盖其颜色而不改变生成逻辑。 */
html[data-theme="dark"] .other-page :is(.income-content, .error-summary.income) span[style] { background: var(--abgi-surface-2) !important; color: var(--abgi-text) !important; border-color: var(--abgi-border) !important; }
/* 自定义弹窗使用深色实体表面，遮罩不再压成纯黑。 */
html[data-theme="dark"] .other-page .error-modal-overlay { background: rgba(0, 0, 0, 0.55); }
html[data-theme="dark"] .other-page .glass-modal { background: var(--abgi-surface-solid); color: var(--abgi-text); border-color: var(--abgi-border); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .other-page .error-modal-header { background: var(--abgi-surface-2); color: var(--abgi-text); }
html[data-theme="dark"] .other-page .error-modal-header h3 { color: var(--abgi-text); }
/* 日志搜索以蓝色标记命中结果，正文保持清晰的文字层次。 */
html[data-theme="dark"] .other-page :is(.log-search-count, .line-number, .log-no-match) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .other-page .log-line:hover { background: var(--abgi-surface-hover); }
html[data-theme="dark"] .other-page .log-search-hl { background: var(--abgi-accent-soft); color: var(--abgi-accent-text); }
html[data-theme="dark"] .other-page .log-line-highlight { background: var(--abgi-accent-soft) !important; border-left-color: var(--abgi-accent); }
html[data-theme="dark"] .other-page .combat-strategy-team { border-color: var(--abgi-field-border); }
html[data-theme="dark"] .other-page .combat-strategy-error { background: var(--abgi-surface-2); color: var(--abgi-text); border-color: var(--abgi-field-border); }
html[data-theme="dark"] .other-page .combat-strategy-error :is(.ant-alert-message, .ant-alert-description) { color: var(--abgi-text); }
html[data-theme="dark"] .other-page .bookmark-list::-webkit-scrollbar-thumb { background: var(--abgi-field-border); }
/* 用户关闭动画时保持桌面端书签导航的垂直居中定位。 */
@media (prefers-reduced-motion: reduce) {
  html[data-theme="dark"] .other-page .bookmark-nav { transform: translateY(-50%) !important; }
}
/* 用户关闭透明效果时，玻璃容器改用实体深灰背景。 */
@media (prefers-reduced-transparency: reduce) {
  html[data-theme="dark"] .other-page :is(.page-header, .file-selector-panel, .bookmark-nav, .bookmark-list) {
    background: #0f1724;
    backdrop-filter: none !important;
    -webkit-backdrop-filter: none !important;
  }
}
/* 移动端书签导航保持正常文档流，即使同时关闭动画也不恢复桌面定位。 */
@media (max-width: 768px) {
  html[data-theme="dark"] .other-page .bookmark-nav { transform: none !important; }
}
</style>
