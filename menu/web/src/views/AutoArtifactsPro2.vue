<template>
  <div id="rotate-wrapper" class="page">
    <!-- 背景装饰层 -->
    <div class="bg-decor" aria-hidden="true">
      <span class="orb orb-a"></span>
      <span class="orb orb-b"></span>
      <span class="orb orb-c"></span>
      <div class="bg-dots"></div>
    </div>

    <!-- 顶栏 -->
    <header class="topbar">
      <div class="topbar-inner">
        <button class="icon-btn" @click="goHome" aria-label="返回收益列表" title="返回收益列表">⟵</button>

        <div class="brand-text">
          <h1 class="title">{{ title }}</h1>
          <p v-if="subtitle" class="subtitle">{{ subtitle }}</p>
        </div>

        <span v-if="fileName" class="file-chip" :title="fileName">📄 {{ fileName }}</span>
      </div>
    </header>

    <main class="content">
      <!-- 加载中 -->
      <div v-if="loading" class="state-panel">
        <div class="spinner"></div>
        <p class="state-title">正在同步「联机收益曲线」</p>
        <p class="state-sub">命运齿轮正在转动，请稍候</p>
      </div>

      <!-- 加载失败 -->
      <div v-else-if="error" class="state-panel">
        <div class="state-emoji">⚠️</div>
        <p class="state-title">数据加载失败</p>
        <p class="state-sub">{{ error }}</p>
        <button class="retry-btn" @click="fetchData">重试一下</button>
      </div>

      <!-- 图表容器 -->
      <section v-else class="chart-shell">
        <div class="chart-head">
          <div class="chip"><span class="chip-dot" aria-hidden="true"></span>收益曲线</div>
          <div class="hint">手机端可左右拖动时间轴</div>
        </div>

        <!-- 关键：id 与 ref 保持不变，echarts 初始化不变 -->
        <div id="chart" ref="chartContainer"></div>

        <div class="footer-actions">
          <button class="back-pill" @click="goHome">
            <span class="back-icon" aria-hidden="true">⟵</span>
            返回收益列表
          </button>
        </div>
      </section>
    </main>

    <!-- 底部装饰 -->
    <footer class="footer">「愿收益与你同在。」</footer>
  </div>
</template>

<script setup>
import { ref, onMounted, onUnmounted, nextTick, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import * as echarts from 'echarts'
import { useTheme } from '@/composables/useTheme'

// 主题状态仅更新图表配色，切换后同步刷新画布。
const { isDark } = useTheme()

const route = useRoute()
const router = useRouter()

// 与收益列表页一致的配色
const EXP_COLOR = '#ff4fa8'
const MORA_COLOR = '#7c5cff'
const INK_SOFT = '#8a76a8'

// 响应式数据
const title = ref('狗粮批发-联机收益折线图')
const subtitle = ref('')
const loading = ref(true)
const error = ref('')
const chartContainer = ref(null)
let chartInstance = null

// 获取文件名参数
const fileName = ref(route.query.fileName || '')

// 工具：大数字万单位缩写
const fmtCompact = (n) => {
  const abs = Math.abs(Number(n) || 0)
  const sign = Number(n) < 0 ? '-' : ''
  if (abs >= 1e8) return sign + `${(abs / 1e8).toFixed(2)}`.replace(/\.?0+$/, '') + '亿'
  if (abs >= 1e4) return sign + `${(abs / 1e4).toFixed(1)}`.replace(/\.0$/, '') + '万'
  return sign + String(abs)
}

// 工具：当年日期省去年份（2026/08/30 -> 08/30）
const shortDate = (date) => {
  const parts = String(date).split(/\D+/).filter(Boolean)
  if (parts.length === 3 && Number(parts[0]) === new Date().getFullYear()) {
    return `${parts[1]}/${parts[2]}`
  }
  return date
}

// 获取数据的方法（接口、字段、逻辑不改）
const fetchData = async () => {
  try {
    loading.value = true
    error.value = ''
    chartData.value = null

    // 使用与原始HTML完全相同的API调用方式
    const url = `/api/getAutoArtifactsPro2?fileName=${fileName.value}&json=1`
    // 从 localStorage 读取 token 并加入请求头（与 api.js 保持一致的字段）
    const token = localStorage.getItem('aBgiToken')
    const headers = {}
    if (token) {
      headers['Authorization'] = token
    }

    const response = await fetch(url, { headers })

    if (!response.ok) {
      throw new Error(`HTTP error! status: ${response.status}`)
    }

    const data = await response.json()

    // 验证数据结构
    if (!data || !data.dates || !data.line || !data.dogExp || !data.mora) {
      throw new Error('数据格式不正确，缺少必要字段')
    }

    // 先存储数据
    chartData.value = data

    // 副标题展示真实信息：文件名 · 记录数 · 时间范围（接口返回 newest-first）
    const dates = data.dates || []
    subtitle.value = dates.length
      ? `共 ${dates.length} 次记录 · ${shortDate(dates[dates.length - 1])} ~ ${shortDate(dates[0])}`
      : '暂无收益记录'

    // 设置loading为false，让DOM渲染
    loading.value = false

    // 等待DOM更新完成后再渲染图表
    await nextTick()
    renderChart(data)
  } catch (err) {
    console.error('获取数据失败:', err)
    error.value = '加载数据失败：' + (err.message || '未知错误')
    loading.value = false
  }
}

// 存储数据，等待DOM渲染完成后再渲染图表
const chartData = ref(null)

// 渲染图表（数据获取逻辑不变，仅优化可视化参数）
const renderChart = async (data, retryCount = 0) => {
  if (!chartContainer.value) {
    console.error('图表容器不存在，重试次数:', retryCount)

    // 如果容器不存在，等待100ms后重试，最多重试3次
    if (retryCount < 3) {
      setTimeout(() => {
        renderChart(data, retryCount + 1)
      }, 100)
      return
    }
    console.error('图表容器始终不存在，放弃渲染')
    return
  }

  // 初始化图表
  chartInstance = echarts.getInstanceByDom(chartContainer.value) || echarts.init(chartContainer.value)

  const dates = data.dates.slice().reverse()
  const lines = data.line.slice().reverse()
  const dogExp = data.dogExp.slice().reverse()
  const mora = data.mora.slice().reverse()

  const dogExpWithLine = dogExp.map((val, i) => ({
    value: val,
    line: lines[i]
  }))
  const moraWithLine = mora.map((val, i) => ({
    value: val,
    line: lines[i]
  }))

  // 切换主题时同步更新折线、标记与渐变填充。
  const EXP_COLOR = isDark.value ? '#0a84ff' : '#ff4fa8'
  const MORA_COLOR = isDark.value ? '#bf5af2' : '#7c5cff'
  const areaGradient = (color) =>
    new echarts.graphic.LinearGradient(0, 0, 0, 1, [
      { offset: 0, color: `${color}26` },
      { offset: 1, color: `${color}03` }
    ])

  const seriesBase = (color) => ({
    type: 'line',
    smooth: 0.35,
    showSymbol: false,
    symbol: 'circle',
    symbolSize: 7,
    sampling: 'lttb',
    lineStyle: { width: 3, color },
    itemStyle: { color, borderColor: isDark.value ? '#1c1c1e' : '#fff', borderWidth: 2 },
    emphasis: { focus: 'series', scale: 1.4 },
    // 均次参考线
    markLine: {
      silent: true,
      symbol: 'none',
      lineStyle: { color, opacity: 0.4, type: 'dashed', width: 1 },
      label: {
        position: 'insideStartTop',
        fontSize: 11,
        fontWeight: 700,
        color,
        formatter: (p) => `均次 ${fmtCompact(p.value)}`
      },
      data: [{ type: 'average', name: '均次' }]
    }
  })

  const option = {
    backgroundColor: 'transparent',
    animationDuration: 700,
    animationEasing: 'cubicOut',
    tooltip: {
      trigger: 'axis',
      backgroundColor: isDark.value ? 'rgba(28, 28, 30, 0.94)' : 'rgba(255, 255, 255, 0.96)',
      borderColor: isDark.value ? 'rgba(255, 255, 255, 0.14)' : 'rgba(124, 92, 255, 0.25)',
      borderWidth: 1,
      padding: [10, 14],
      extraCssText: isDark.value ? 'backdrop-filter: blur(20px) saturate(180%); border-radius: 12px; box-shadow: var(--abgi-shadow);' : 'box-shadow: 0 12px 32px rgba(124, 92, 255, 0.18); border-radius: 12px;',
      textStyle: { color: isDark.value ? '#f5f5f7' : '#3b2358', fontSize: 12.5 },
      axisPointer: {
        type: 'line',
        lineStyle: { color: isDark.value ? '#a1a1a6' : 'rgba(124, 92, 255, 0.4)', type: 'dashed' }
      },
      formatter: function (params) {
        let html = `<div style="font-weight:800;margin-bottom:6px;">${params[0].axisValue}</div>`
        params.forEach((item) => {
          html += `<div style="display:flex;align-items:center;gap:6px;margin-top:4px;">
            ${item.marker}
            <span style="color:${isDark.value ? '#a1a1a6' : '#6b5a86'};">${item.seriesName}</span>
            <span style="font-weight:800;margin-left:auto;padding-left:18px;font-variant-numeric:tabular-nums;">${Number(item.value).toLocaleString('zh-CN')}</span>
            <span style="background:${isDark.value ? 'rgba(255, 255, 255, 0.10)' : '#f3eaff'};color:${isDark.value ? '#f5f5f7' : '#7c5cff'};border-radius:6px;padding:1px 7px;font-size:11px;font-weight:700;">路线 ${item.data.line}</span>
          </div>`
        })
        return html
      }
    },
    legend: {
      top: 6,
      icon: 'roundRect',
      itemWidth: 16,
      itemHeight: 5,
      itemGap: 20,
      textStyle: { color: isDark.value ? '#f5f5f7' : '#5a4a75', fontSize: 12, fontWeight: 600 },
      data: ['狗粮经验', '摩拉']
    },
    toolbox: {
      right: 6,
      top: 2,
      feature: {
        saveAsImage: { title: '保存为图片', name: fileName.value || '收益折线图' }
      },
      iconStyle: { borderColor: isDark.value ? '#a1a1a6' : 'rgba(124, 92, 255, 0.55)' },
      emphasis: { iconStyle: { borderColor: EXP_COLOR } }
    },
    grid: {
      left: 14,
      right: 20,
      top: 46,
      bottom: 52,
      containLabel: true
    },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: dates,
      axisTick: { show: false },
      axisLine: { lineStyle: { color: isDark.value ? 'rgba(255, 255, 255, 0.14)' : 'rgba(59, 35, 88, 0.18)' } },
      axisLabel: {
        color: isDark.value ? '#a1a1a6' : INK_SOFT,
        fontSize: 11,
        hideOverlap: true,
        formatter: shortDate,
        // 同一天多次记录时只显示当天第一个标签，避免相邻重复
        interval: (index) => index === 0 || dates[index] !== dates[index - 1]
      }
    },
    yAxis: {
      type: 'value',
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { color: isDark.value ? '#a1a1a6' : INK_SOFT, fontSize: 11, formatter: fmtCompact },
      splitLine: { lineStyle: { color: isDark.value ? 'rgba(255, 255, 255, 0.10)' : 'rgba(124, 92, 255, 0.12)', type: [4, 4] } }
    },
    dataZoom: [
      {
        // 触屏拖动/双指缩放；桌面端不劫持鼠标滚轮，翻页滚动不受影响
        type: 'inside',
        throttle: 50,
        zoomOnMouseWheel: false
      },
      {
        type: 'slider',
        height: 20,
        bottom: 8,
        borderColor: 'transparent',
        backgroundColor: isDark.value ? 'rgba(28, 28, 30, 0.94)' : 'rgba(124, 92, 255, 0.07)',
        fillerColor: isDark.value ? 'rgba(10, 132, 255, 0.14)' : 'rgba(255, 79, 168, 0.14)',
        handleIcon: 'circle',
        handleSize: '62%',
        handleStyle: { color: isDark.value ? 'rgba(255, 255, 255, 0.14)' : '#fff', borderColor: EXP_COLOR, borderWidth: 2 },
        moveHandleSize: 0,
        brushSelect: false,
        labelFormatter: (index, valueStr) => shortDate(valueStr),
        textStyle: { color: isDark.value ? '#a1a1a6' : INK_SOFT, fontSize: 10 },
        dataBackground: {
          lineStyle: { color: isDark.value ? 'rgba(10, 132, 255, 0.3)' : 'rgba(255, 79, 168, 0.3)' },
          areaStyle: { color: isDark.value ? 'rgba(10, 132, 255, 0.08)' : 'rgba(255, 79, 168, 0.08)' }
        },
        selectedDataBackground: {
          lineStyle: { color: isDark.value ? 'rgba(10, 132, 255, 0.55)' : 'rgba(255, 79, 168, 0.55)' },
          areaStyle: { color: isDark.value ? 'rgba(10, 132, 255, 0.14)' : 'rgba(255, 79, 168, 0.14)' }
        }
      }
    ],
    series: [
      {
        ...seriesBase(EXP_COLOR),
        name: '狗粮经验',
        areaStyle: { color: areaGradient(EXP_COLOR) },
        // 峰值标注：只标最高点，不逐点标数字
        markPoint: {
          symbol: 'circle',
          symbolSize: 9,
          itemStyle: { color: isDark.value ? '#1c1c1e' : '#fff', borderColor: EXP_COLOR, borderWidth: 2.5 },
          label: {
            show: true,
            position: 'top',
            distance: 8,
            color: isDark.value ? '#0a84ff' : '#d6336c',
            fontWeight: 800,
            fontSize: 11,
            formatter: (p) => fmtCompact(p.value)
          },
          data: [{ type: 'max', name: '峰值' }]
        },
        data: dogExpWithLine
      },
      {
        ...seriesBase(MORA_COLOR),
        name: '摩拉',
        areaStyle: { color: areaGradient(MORA_COLOR) },
        data: moraWithLine
      }
    ]
  }

  chartInstance.setOption(option)
}

// 切换主题时使用已有数据更新图表，避免重复初始化。
watch(isDark, () => {
  if (chartData.value && chartContainer.value) renderChart(chartData.value)
})

// 返回收益列表
const goHome = () => {
  router.push('/getAutoArtifactsPro')
}

// 窗口大小变化时重新调整图表
const handleResize = () => {
  if (chartInstance) {
    chartInstance.resize()
  }
}

// 生命周期
onMounted(() => {
  fetchData()
  window.addEventListener('resize', handleResize)
})

onUnmounted(() => {
  if (chartInstance) {
    chartInstance.dispose()
    chartInstance = null
  }
  window.removeEventListener('resize', handleResize)
})
</script>

<style scoped>
/* ========= 与收益列表页一致的浅粉紫玻璃风 ========= */
.page {
  --ink: #3b2358;
  --ink-soft: rgba(59, 35, 88, 0.6);
  --ink-faint: rgba(59, 35, 88, 0.42);
  --pink: #ff4fa8;
  --violet: #7c5cff;
  --cyan: #00b8d9;
  --card-bg: linear-gradient(155deg, rgba(255, 255, 255, 0.94), rgba(255, 243, 251, 0.84));
  --stroke: rgba(124, 92, 255, 0.16);
  --stroke-pink: rgba(255, 79, 168, 0.24);
  --r-xl: 20px;
  --r-md: 14px;
  --shadow-card: 0 12px 32px rgba(124, 92, 255, 0.1), 0 2px 10px rgba(255, 79, 168, 0.06);
  --maxw: 1200px;

  position: relative;
  min-height: 100vh;
  min-height: 100dvh;
  padding-bottom: calc(26px + env(safe-area-inset-bottom));
  color: var(--ink);
  font-family: ui-sans-serif, system-ui, -apple-system, 'Segoe UI', Roboto, 'PingFang SC',
    'Microsoft YaHei', 'Noto Sans CJK SC', sans-serif;
  background: linear-gradient(165deg, #fdf3fb 0%, #f3f7ff 55%, #eefaff 100%);
  -webkit-tap-highlight-color: transparent;
  -webkit-font-smoothing: antialiased;
}

* { box-sizing: border-box; margin: 0; padding: 0; }

::selection { background: rgba(255, 79, 168, 0.25); }

/* ---------- 背景装饰 ---------- */
.bg-decor {
  position: absolute;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
  z-index: 0;
}
.orb {
  position: absolute;
  border-radius: 50%;
  filter: blur(70px);
  opacity: 0.55;
}
.orb-a {
  width: clamp(220px, 42vw, 440px);
  height: clamp(220px, 42vw, 440px);
  left: -120px;
  top: -100px;
  background: radial-gradient(circle, rgba(124, 92, 255, 0.5), transparent 65%);
  animation: drift 16s ease-in-out infinite alternate;
}
.orb-b {
  width: clamp(200px, 38vw, 400px);
  height: clamp(200px, 38vw, 400px);
  right: -110px;
  top: 14%;
  background: radial-gradient(circle, rgba(0, 184, 217, 0.42), transparent 65%);
  animation: drift 19s ease-in-out infinite alternate-reverse;
}
.orb-c {
  width: clamp(220px, 40vw, 420px);
  height: clamp(220px, 40vw, 420px);
  left: 28%;
  bottom: -160px;
  background: radial-gradient(circle, rgba(255, 79, 168, 0.44), transparent 65%);
  animation: drift 22s ease-in-out infinite alternate;
}
@keyframes drift {
  from { transform: translate3d(0, 0, 0) scale(1); }
  to { transform: translate3d(44px, -32px, 0) scale(1.12); }
}
.bg-dots {
  position: absolute;
  inset: 0;
  background-image: radial-gradient(rgba(124, 92, 255, 0.16) 1px, transparent 1px);
  background-size: 24px 24px;
  mask-image: linear-gradient(to bottom, rgba(0, 0, 0, 0.9), rgba(0, 0, 0, 0.25) 40%, transparent 80%);
  -webkit-mask-image: linear-gradient(to bottom, rgba(0, 0, 0, 0.9), rgba(0, 0, 0, 0.25) 40%, transparent 80%);
}

/* ---------- 顶栏 ---------- */
.topbar {
  position: sticky;
  top: 0;
  z-index: 30;
  backdrop-filter: blur(18px) saturate(1.5);
  -webkit-backdrop-filter: blur(18px) saturate(1.5);
  background: rgba(255, 255, 255, 0.74);
  border-bottom: 1px solid rgba(124, 92, 255, 0.14);
  box-shadow: 0 6px 24px rgba(124, 92, 255, 0.08);
}
.topbar-inner {
  max-width: var(--maxw);
  margin: 0 auto;
  padding: 10px clamp(12px, 3vw, 20px);
  padding-top: max(10px, env(safe-area-inset-top));
  display: flex;
  align-items: center;
  gap: 12px;
}
.icon-btn {
  flex: none;
  width: 40px;
  height: 40px;
  border-radius: 12px;
  border: 1px solid var(--stroke);
  background: #fff;
  color: var(--ink);
  font-size: 18px;
  line-height: 1;
  cursor: pointer;
  display: grid;
  place-items: center;
  box-shadow: 0 2px 8px rgba(124, 92, 255, 0.1);
  transition: transform 0.18s ease, border-color 0.18s ease, color 0.18s ease;
}
.icon-btn:hover {
  transform: translateY(-1px);
  border-color: var(--stroke-pink);
  color: var(--pink);
}
.brand-text { flex: 1; min-width: 0; }
.title {
  font-size: clamp(1.02rem, 2.4vw, 1.3rem);
  font-weight: 800;
  letter-spacing: 0.3px;
  line-height: 1.25;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.subtitle {
  margin-top: 3px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink-soft);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.file-chip {
  flex: none;
  max-width: 34vw;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11.5px;
  font-weight: 700;
  padding: 4px 10px;
  border-radius: 999px;
  color: #5b3fd6;
  background: rgba(124, 92, 255, 0.1);
  border: 1px solid rgba(124, 92, 255, 0.25);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* ---------- 内容区 ---------- */
.content {
  position: relative;
  z-index: 1;
  max-width: var(--maxw);
  margin: 0 auto;
  padding: 16px clamp(12px, 3vw, 20px) 0;
}

/* 状态面板：加载 / 失败 */
.state-panel {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  text-align: center;
  padding: 64px 20px;
  border-radius: var(--r-xl);
  background: var(--card-bg);
  border: 1px dashed var(--stroke-pink);
  box-shadow: var(--shadow-card);
}
.state-emoji { font-size: 40px; filter: drop-shadow(0 6px 14px rgba(255, 79, 168, 0.3)); }
.state-title { margin-top: 4px; font-size: 1.08rem; font-weight: 800; }
.state-sub { font-size: 0.9rem; color: var(--ink-soft); max-width: 46ch; }
.spinner {
  width: 46px;
  height: 46px;
  margin-bottom: 6px;
  border-radius: 50%;
  border: 3.5px solid rgba(124, 92, 255, 0.18);
  border-top-color: var(--pink);
  animation: spinRot 1s linear infinite;
}
@keyframes spinRot { to { transform: rotate(360deg); } }
.retry-btn {
  margin-top: 10px;
  min-height: 40px;
  padding: 0 26px;
  border: none;
  border-radius: 999px;
  background: linear-gradient(120deg, var(--pink), var(--violet));
  color: #fff;
  font-weight: 800;
  font-size: 14px;
  cursor: pointer;
  box-shadow: 0 8px 20px rgba(255, 79, 168, 0.3);
  transition: transform 0.18s ease, box-shadow 0.18s ease;
}
.retry-btn:hover { transform: translateY(-1px); box-shadow: 0 12px 26px rgba(255, 79, 168, 0.38); }

/* ---------- 图表卡片 ---------- */
.chart-shell {
  padding: clamp(12px, 2vw, 16px);
  border-radius: var(--r-xl);
  background: var(--card-bg);
  border: 1px solid var(--stroke);
  box-shadow: var(--shadow-card);
}
.chart-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  margin-bottom: 10px;
}
.chip {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 5px 12px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
  color: #5b3fd6;
  background: rgba(124, 92, 255, 0.1);
  border: 1px solid rgba(124, 92, 255, 0.22);
}
.chip-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: radial-gradient(circle at 30% 30%, var(--pink), var(--violet));
  box-shadow: 0 0 10px rgba(255, 79, 168, 0.5);
}
.hint {
  font-size: 12px;
  color: var(--ink-faint);
  font-weight: 600;
}

/* 关键：#chart 必须存在。这里做自适应高度 */
#chart {
  width: 100%;
  height: clamp(380px, 62vh, 720px);
  border-radius: var(--r-md);
  background:
    radial-gradient(900px 400px at 15% 0%, rgba(255, 79, 168, 0.05), transparent 60%),
    radial-gradient(800px 400px at 85% 0%, rgba(124, 92, 255, 0.05), transparent 60%),
    #fff;
  border: 1px solid rgba(124, 92, 255, 0.14);
  overflow: hidden;
}

/* 底部按钮区 */
.footer-actions {
  display: flex;
  justify-content: center;
  margin-top: 12px;
}
.back-pill {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-height: 42px;
  padding: 0 22px;
  border: 1px solid var(--stroke);
  border-radius: 999px;
  background: #fff;
  color: var(--ink);
  font-size: 14px;
  font-weight: 800;
  cursor: pointer;
  box-shadow: 0 4px 14px rgba(124, 92, 255, 0.12);
  transition: transform 0.18s ease, border-color 0.18s ease, color 0.18s ease;
  user-select: none;
  white-space: nowrap;
}
.back-pill:hover {
  transform: translateY(-1px);
  border-color: var(--stroke-pink);
  color: var(--pink);
}
.back-pill:active { transform: translateY(1px) scale(0.99); }
.back-icon { font-size: 16px; }

/* ---------- 底部 ---------- */
.footer {
  position: relative;
  z-index: 1;
  text-align: center;
  padding: 18px 16px 0;
  color: var(--ink-faint);
  font-size: 13px;
  font-weight: 700;
  letter-spacing: 1px;
}

/* ---------- 无障碍 ---------- */
.icon-btn:focus-visible,
.back-pill:focus-visible,
.retry-btn:focus-visible {
  outline: 2.5px solid var(--violet);
  outline-offset: 2px;
}

@media (prefers-reduced-motion: reduce) {
  .orb { animation: none !important; }
  .icon-btn,
  .retry-btn,
  .back-pill { transition: none !important; }
}

/* 手机端优化 */
@media (max-width: 640px) {
  .file-chip { display: none; }
  #chart {
    height: clamp(340px, 56vh, 560px);
    border-radius: 12px;
  }
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(#rotate-wrapper.page) {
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
html[data-theme="dark"] #rotate-wrapper.page {
  --pink: var(--abgi-accent-text);
  --pink-bg: var(--abgi-bg);
  --ink: var(--abgi-text);
  --ink-deep: var(--abgi-text);
  --ink-title: var(--abgi-text);
  --ink-body: var(--abgi-text);
  --ink-sub: var(--abgi-text-secondary);
  --ink-soft: var(--abgi-text-secondary);
  --ink-faint: var(--abgi-text-muted);
  --glass-bg: var(--abgi-surface);
  --glass-border: var(--abgi-border);
  --glass-shadow: var(--abgi-shadow);
  --card-bg: var(--abgi-surface);
  --stroke: var(--abgi-border);
  --stroke-pink: var(--abgi-border);
  --shadow-card: var(--abgi-shadow);
}

html[data-theme="dark"] #rotate-wrapper.page {
  color: var(--abgi-text);
  background: var(--abgi-bg-gradient);
}

html[data-theme="dark"] #rotate-wrapper.page::selection {
  background: var(--abgi-surface-2);
}

html[data-theme="dark"] #rotate-wrapper.page .orb-a,
html[data-theme="dark"] #rotate-wrapper.page .orb-b,
html[data-theme="dark"] #rotate-wrapper.page .orb-c,
html[data-theme="dark"] #rotate-wrapper.page .bg-dots {
  background: none;
}

html[data-theme="dark"] #rotate-wrapper.page .topbar {
  background: var(--abgi-surface);
  border-bottom-color: var(--abgi-separator);
  box-shadow: var(--abgi-shadow);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
}

html[data-theme="dark"] #rotate-wrapper.page .icon-btn,
html[data-theme="dark"] #rotate-wrapper.page .back-pill {
  border-color: var(--abgi-border);
  background: var(--abgi-surface-2);
  color: var(--abgi-text);
  box-shadow: none;
}

html[data-theme="dark"] #rotate-wrapper.page .icon-btn:hover,
html[data-theme="dark"] #rotate-wrapper.page .back-pill:hover {
  border-color: var(--abgi-border);
  color: var(--abgi-text);
}

html[data-theme="dark"] #rotate-wrapper.page .subtitle,
html[data-theme="dark"] #rotate-wrapper.page .state-sub,
html[data-theme="dark"] #rotate-wrapper.page .hint,
html[data-theme="dark"] #rotate-wrapper.page .footer {
  color: var(--abgi-text-secondary);
}

html[data-theme="dark"] #rotate-wrapper.page .file-chip,
html[data-theme="dark"] #rotate-wrapper.page .chip {
  color: var(--abgi-text);
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
}

html[data-theme="dark"] #rotate-wrapper.page .state-panel,
html[data-theme="dark"] #rotate-wrapper.page .chart-shell {
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  box-shadow: var(--abgi-shadow);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
}

html[data-theme="dark"] #rotate-wrapper.page .spinner {
  border-color: var(--abgi-border);
  border-top-color: var(--abgi-accent-text);
}

html[data-theme="dark"] #rotate-wrapper.page .retry-btn {
  background: var(--abgi-accent);
  color: var(--abgi-text);
  box-shadow: none;
}

html[data-theme="dark"] #rotate-wrapper.page .retry-btn:hover {
  box-shadow: none;
}

html[data-theme="dark"] #rotate-wrapper.page .chip-dot {
  background: var(--abgi-text-secondary);
  box-shadow: none;
}

html[data-theme="dark"] #rotate-wrapper.page #chart {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
}


/* 保留焦点提示与加载反馈，只替换装饰颜色。 */
html[data-theme="dark"] #rotate-wrapper.page :focus-visible {
  outline-color: var(--abgi-accent-text);
}

html[data-theme="dark"] #rotate-wrapper.page .state-emoji {
  filter: none;
}


/* 加载圆环使用明亮前景色，保留原有旋转反馈。 */
html[data-theme="dark"] #rotate-wrapper.page .spinner {
  border-top-color: var(--abgi-accent-text);
}


/* 标签和选中文字使用系统蓝，保持图表容器及按钮布局。 */
html[data-theme="dark"] #rotate-wrapper.page::selection,
html[data-theme="dark"] #rotate-wrapper.page .file-chip,
html[data-theme="dark"] #rotate-wrapper.page .chip {
  background: var(--abgi-accent-soft);
  color: var(--abgi-accent-text);
}
html[data-theme="dark"] #rotate-wrapper.page .icon-btn:hover,
html[data-theme="dark"] #rotate-wrapper.page .back-pill:hover {
  background: var(--abgi-surface-hover);
}
</style>
