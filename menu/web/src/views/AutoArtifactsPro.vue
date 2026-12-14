<template>
  <div class="page">
    <!-- 背景装饰层：波点底纹 + 柔光环境光斑 -->
    <div class="bg-decor" aria-hidden="true">
      <span class="orb orb-a"></span>
      <span class="orb orb-b"></span>
      <span class="orb orb-c"></span>
    </div>

    <!-- 悬浮玻璃顶栏 -->
    <header class="topbar">
      <div class="topbar-inner">
        <button class="nav-pill-btn" @click="goToHome" aria-label="返回主页" title="返回主页">
          <span class="btn-symbol">⌂</span>
          <span class="btn-text">首页</span>
        </button>

        <div class="brand">
          <div v-if="artImages.length" class="brand-art">
            <div v-if="artImages.length > 1" ref="artEl" class="swiper brand-swiper">
              <div class="swiper-wrapper">
                <div v-for="(img, i) in artImages" :key="i" class="swiper-slide">
                  <img :src="img" alt="" />
                </div>
              </div>
            </div>
            <img v-else :src="artImages[0]" alt="" />
          </div>

          <div class="brand-text">
            <p class="brand-kicker">◆ AUTO ARTIFACTS</p>
            <h1 class="title">{{ displayTitle }}</h1>
            <div class="badge-row">
              <span v-if="localVersion" class="badge badge-plain">{{ localVersion }}</span>
              <span v-if="jsVersion" class="badge" :class="verClass">{{ jsVersion }}</span>
              <span v-if="lastUpdated" class="badge badge-plain">🕒 {{ lastUpdated }} 同步</span>
            </div>
          </div>
        </div>

        <button
          class="nav-pill-btn is-primary"
          :disabled="loading"
          @click="refresh"
          aria-label="刷新数据"
          title="刷新数据"
        >
          <span class="btn-symbol" :class="{ spinning: loading }">⟳</span>
          <span class="btn-text">{{ loading ? '刷新中' : '刷新' }}</span>
        </button>
      </div>
    </header>

    <main class="content">
      <!-- 加载中 -->
      <div v-if="loading && !cards.length" class="state-panel glass-panel">
        <div class="spinner"></div>
        <p class="state-title">正在召唤数据中…</p>
        <p class="state-sub">命运齿轮正在转动，请稍候</p>
      </div>

      <!-- 加载失败 -->
      <div v-else-if="error" class="state-panel glass-panel">
        <div class="state-emoji">⚠️</div>
        <p class="state-title">数据加载失败</p>
        <p class="state-sub">{{ error }}</p>
        <button class="retry-btn" @click="refresh">重试一下</button>
      </div>

      <!-- 暂无数据 -->
      <div v-else-if="!cards.length" class="state-panel glass-panel">
        <div class="state-emoji">☁️</div>
        <p class="state-title">暂无收益记录</p>
        <p class="state-sub">后端还没有同步到任何狗粮记录文件</p>
      </div>

      <!-- 数据区 -->
      <template v-else>
        <!-- 收益总览 -->
        <section class="overview" aria-label="收益总览">
          <div class="tile glass-panel">
            <span class="tile-icon t-pink">👥</span>
            <div class="tile-body">
              <span class="tile-label">联机账号</span>
              <span class="tile-value">{{ overview.accounts }}</span>
            </div>
          </div>
          <div class="tile glass-panel">
            <span class="tile-icon t-cyan">🧾</span>
            <div class="tile-body">
              <span class="tile-label">收益记录</span>
              <span class="tile-value">{{ overview.runs }}<small> 次</small></span>
            </div>
          </div>
          <div class="tile glass-panel">
            <span class="tile-icon t-rose">✨</span>
            <div class="tile-body">
              <span class="tile-label">均次经验</span>
              <span class="tile-value pos" :title="`所有账号合计 ${fmtCompact(overview.exp)}`">{{ fmtCompact(overview.avgExp) }}</span>
            </div>
          </div>
          <div class="tile glass-panel">
            <span class="tile-icon t-gold">💰</span>
            <div class="tile-body">
              <span class="tile-label">均次摩拉</span>
              <span class="tile-value" :class="overview.avgMora < 0 ? 'neg' : 'pos'" :title="`所有账号合计 ${fmtCompact(overview.mora)}`">{{ signedCompact(overview.avgMora) }}</span>
            </div>
          </div>
        </section>

        <!-- 账号卡片（电脑端双列 Bento 网格） -->
        <section class="cards" aria-label="账号收益明细">
          <article v-for="card in cards" :key="card.key" class="card glass-panel">
            <header class="card-head">
              <span class="file-badge">📄</span>
              <div class="file-info">
                <h2 class="file-name" :title="card.fileName">{{ card.fileName }}</h2>
                <div v-if="card.mark || card.activateShort" class="chip-row">
                  <span v-if="card.mark" class="chip chip-pink" :title="`上次收尾路线：${card.mark}`">🏁 {{ card.mark }}</span>
                  <span v-if="card.activateShort" class="chip chip-cyan" :title="card.activateTime">🕐 {{ card.activateShort }}</span>
                </div>
              </div>
            </header>

            <div class="stat-row">
              <div class="stat">
                <span class="stat-label">收益次数</span>
                <span class="stat-value">{{ card.runCount }}</span>
              </div>
              <div class="stat">
                <span class="stat-label">均次经验</span>
                <span class="stat-value pos" :title="`合计 ${fmtInt(card.totalExp)}`">{{ fmtCompact(card.avgExp) }}</span>
              </div>
              <div class="stat">
                <span class="stat-label">均次摩拉</span>
                <span class="stat-value" :class="card.avgMora < 0 ? 'neg' : 'pos'" :title="`合计 ${fmtInt(card.totalMora)}`">{{ signedCompact(card.avgMora) }}</span>
              </div>
            </div>

            <div class="spark-box">
              <div class="spark-caption">
                <span>📈 经验走势 · 近 {{ card.sparkValues.length }} 次</span>
                <span v-if="card.sparkValues.length" class="peak-badge">峰值 {{ fmtCompact(card.peak) }}</span>
              </div>
              <svg
                v-if="card.spark"
                class="spark"
                viewBox="0 0 100 32"
                preserveAspectRatio="none"
                role="img"
                aria-label="经验走势图"
              >
                <defs>
                  <linearGradient :id="`spark-fill-${card.id}`" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stop-color="#ff3385" stop-opacity=".3" />
                    <stop offset="100%" stop-color="#ff99cc" stop-opacity=".02" />
                  </linearGradient>
                  <linearGradient :id="`spark-line-${card.id}`" x1="0" y1="0" x2="1" y2="0">
                    <stop offset="0%" stop-color="#ff85b8" />
                    <stop offset="100%" stop-color="#ff2a7f" />
                  </linearGradient>
                </defs>
                <path :d="card.spark.area" :fill="`url(#spark-fill-${card.id})`" />
                <path
                  :d="card.spark.line"
                  fill="none"
                  :stroke="`url(#spark-line-${card.id})`"
                  stroke-width="2"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  vector-effect="non-scaling-stroke"
                />
                <circle :cx="card.spark.last[0]" :cy="card.spark.last[1]" r="2.6" fill="#ff2a7f" stroke="#fff" stroke-width="1" />
              </svg>
              <p v-else class="spark-empty">记录太少，还画不出走势～</p>
            </div>

            <div class="history">
              <div class="history-head">
                <div class="history-title-group">
                  <span class="history-title">🌸 收益明细</span>
                  <span class="history-count">({{ card.rows.length }})</span>
                </div>
                <div class="history-actions">
                  <span class="route-tags">
                    <span
                      v-for="rc in card.routeChips"
                      :key="rc.route"
                      class="route-tag"
                      :style="{ background: routeColor(rc.route) }"
                    >{{ rc.route }}×{{ rc.count }}</span>
                  </span>
                  <!-- 展开后顶部也提供快捷收起入口 -->
                  <button
                    v-if="card.rows.length > previewCount && isExpanded(card.key)"
                    type="button"
                    class="top-collapse-btn"
                    @click="toggleExpand(card.key)"
                  >
                    收起 ▴
                  </button>
                </div>
              </div>

              <ul
                :ref="(el) => setListRef(card.key, el)"
                class="run-list"
                :class="{ 'is-expanded': isExpanded(card.key) }"
              >
                <li v-for="(row, ri) in visibleRows(card)" :key="ri" :class="row.run ? 'run-row' : 'raw-row'">
                  <template v-if="row.run">
                    <span class="run-date" :title="row.run.date">
                      {{ shortDate(row.run.date) }}
                      <i v-if="row.run.isToday" class="today-dot">今</i>
                    </span>
                    <span class="run-route" :style="{ background: routeColor(row.run.route) }">{{ row.run.route }}</span>
                    <span class="run-exp pos" :title="`狗粮经验 ${row.run.exp}`">+{{ fmtInt(row.run.exp) }}</span>
                    <span class="run-mora" :class="row.run.mora < 0 ? 'neg' : 'pos'" :title="`摩拉 ${row.run.mora}`">{{ signedInt(row.run.mora) }}</span>
                  </template>
                  <template v-else>{{ row.raw }}</template>
                </li>
              </ul>

              <button
                v-if="card.rows.length > previewCount"
                type="button"
                class="expand-btn"
                @click="toggleExpand(card.key)"
              >
                {{ isExpanded(card.key) ? '收起记录' : `展开全部 ${card.rows.length} 条` }}
                <i class="chev" :class="{ open: isExpanded(card.key) }">▾</i>
              </button>
            </div>

            <button class="chart-btn" @click="openChart(card.fileName)">
              <span class="chart-btn-icon">📊</span>
              <span>查看完整收益折线图</span>
              <span class="chart-btn-arrow">→</span>
            </button>
          </article>
        </section>
      </template>
    </main>

    <!-- 底部装饰 -->
    <footer class="footer">🌸「愿收益与你同在。」🌸</footer>
  </div>
</template>

<script>
import { ref, reactive, computed, onMounted, nextTick, onBeforeUnmount } from 'vue'
import { useRouter } from 'vue-router'
import { Swiper } from 'swiper'
import { Autoplay, EffectFade } from 'swiper/modules'
import 'swiper/css'
import 'swiper/css/effect-fade'
import { apiMethods } from '@/utils/api'

// 明细行格式（与后端 GetAutoArtifactsPro2 的解析保持一致）：
// "日期:2025/01/15，运行路线A，狗粮经验65420，摩拉-584230"
const ROUTE_COLORS = {
  A: '#ff4fa8',
  B: '#7c5cff',
  C: '#00b8d9',
  D: '#ff9f43',
  E: '#2dd4a7',
  F: '#8ea2ff'
}
const PREVIEW_COUNT = 3

const parseNumber = (str) => {
  const m = String(str || '').match(/-?\d+/)
  return m ? parseInt(m[0], 10) : 0
}

const parseRunLine = (line) => {
  const parts = String(line || '').split('，')
  if (parts.length !== 4) return null
  const date = parts[0].replace('日期:', '').trim()
  const routeMatch = parts[1].match(/[A-Za-z]/)
  if (!date || !routeMatch) return null
  return {
    date,
    route: routeMatch[0].toUpperCase(),
    exp: parseNumber(parts[2]),
    mora: parseNumber(parts[3])
  }
}

const todayKey = () => {
  const now = new Date()
  const p = (n) => String(n).padStart(2, '0')
  return `${now.getFullYear()}${p(now.getMonth() + 1)}${p(now.getDate())}`
}

const shortDate = (date) => {
  const parts = String(date).split(/\D+/).filter(Boolean)
  if (parts.length === 3 && Number(parts[0]) === new Date().getFullYear()) {
    return `${parts[1]}/${parts[2]}`
  }
  return date
}

const extractActivate = (str) => {
  const m = String(str || '').match(/(\d{4}[-/]\d{1,2}[-/]\d{1,2})[ T](\d{1,2}:\d{2})(?::\d{2})?/)
  if (!m) return { time: '', short: '', ms: 0 }
  return {
    time: `${m[1]} ${m[2]}`,
    short: `${m[1]} ${m[2]}`,
    ms: Date.parse(`${m[1].replace(/\//g, '-')}T${m[2]}:00`) || 0
  }
}

const buildSpark = (values) => {
  const vs = values.slice(-24)
  if (vs.length < 2) return null
  const W = 100
  const H = 32
  const PAD = 3
  const max = Math.max(...vs)
  const span = max || 1
  const stepX = (W - PAD * 2) / (vs.length - 1)
  const pts = vs.map((v, i) => [
    +(PAD + stepX * i).toFixed(2),
    +(H - PAD - (v / span) * (H - PAD * 2)).toFixed(2)
  ])
  const line = pts.map((p, i) => `${i ? 'L' : 'M'}${p[0]} ${p[1]}`).join(' ')
  const area = `${line} L${pts[pts.length - 1][0]} ${H} L${pts[0][0]} ${H} Z`
  return { line, area, last: pts[pts.length - 1] }
}

const fmtInt = (n) => (Number(n) || 0).toLocaleString('zh-CN')

const fmtCompact = (n) => {
  const abs = Math.abs(Number(n) || 0)
  const sign = Number(n) < 0 ? '-' : ''
  if (abs >= 1e8) return sign + `${(abs / 1e8).toFixed(2)}`.replace(/\.?0+$/, '') + '亿'
  if (abs >= 1e4) return sign + `${(abs / 1e4).toFixed(1)}`.replace(/\.0$/, '') + '万'
  return sign + String(abs)
}

const signedCompact = (n) => {
  const v = Number(n) || 0
  return (v > 0 ? '+' : '') + fmtCompact(v)
}

const signedInt = (n) => {
  const v = Number(n) || 0
  return (v > 0 ? '+' : '') + fmtInt(v)
}

export default {
  name: 'AutoArtifactsPro',
  setup() {
    const router = useRouter()

    const title = ref('')
    const jsVersion = ref('')
    const items = ref([])
    const artImages = ref([])
    const loading = ref(false)
    const error = ref('')
    const lastUpdated = ref('')
    const expandedMap = reactive({})
    const listRefs = new Map()
    const artEl = ref(null)

    const swipers = []

    const setListRef = (key, el) => {
      if (el) listRefs.set(key, el)
      else listRefs.delete(key)
    }

    const goToHome = () => {
      router.push('/')
    }

    const openChart = (fileName) => {
      router.push({ path: '/getAutoArtifactsPro2', query: { fileName } })
    }

    const destroySwipers = () => {
      swipers.forEach((s) => {
        try {
          s && s.destroy && s.destroy(true, true)
        } catch (e) {}
      })
      swipers.length = 0
    }

    const initArtSwiper = async () => {
      await nextTick()
      destroySwipers()
      if (artImages.value.length > 1 && artEl.value) {
        try {
          swipers.push(
            new Swiper(artEl.value, {
              modules: [Autoplay, EffectFade],
              loop: true,
              autoplay: { delay: 3500, disableOnInteraction: false },
              effect: 'fade',
              fadeEffect: { crossFade: true }
            })
          )
        } catch (e) {}
      }
    }

    const loadImages = async () => {
      try {
        const data = await apiMethods.getImages()
        const list = (data && (data.images || data.data)) || []
        artImages.value = list
          .filter((name) => typeof name === 'string' && name)
          .map((name) => (name.includes('/') ? name : `/static/image/${name}`))
      } catch (err) {
        console.error('Failed to load images:', err)
        artImages.value = []
      }
    }

    const loadData = async () => {
      loading.value = true
      error.value = ''
      try {
        const data = await apiMethods.getAutoArtifactsPro()
        title.value = (data && data.title) || '狗粮批发-联机收益查询'
        jsVersion.value = (data && data.JsVersion) || ''
        items.value = (data && data.items) || []
      } catch (err) {
        console.error('Failed to load AutoArtifactsPro data:', err)
        items.value = []
        error.value = (err && err.error) || '无法获取后端数据，请确认服务已启动。'
      } finally {
        loading.value = false
        const now = new Date()
        lastUpdated.value = `${String(now.getHours()).padStart(2, '0')}:${String(now.getMinutes()).padStart(2, '0')}`
        await initArtSwiper()
      }
    }

    const refresh = () => loadData()

    const buildCard = (item, index) => {
      const rawLines = Array.isArray(item && item.Detail) ? item.Detail : []
      const rows = rawLines.map((line) => {
        const run = parseRunLine(line)
        return run
          ? { run: { ...run, isToday: run.date.replace(/\D/g, '') === todayKey() } }
          : { raw: line }
      })
      const runs = rows.filter((r) => r.run).map((r) => r.run)
      const totalExp = runs.reduce((s, r) => s + r.exp, 0)
      const totalMora = runs.reduce((s, r) => s + r.mora, 0)
      const routeCounts = {}
      runs.forEach((r) => {
        routeCounts[r.route] = (routeCounts[r.route] || 0) + 1
      })
      const sparkValues = runs.slice().reverse().slice(-24).map((r) => Math.max(0, r.exp))
      const activate = extractActivate(item && item.ActivateTime)

      return {
        id: index,
        key: (item && item.FileName) || `#${index}`,
        fileName: (item && item.FileName) || '未知记录',
        mark: (item && item.Mark) || '',
        activateTime: activate.time,
        activateShort: activate.short,
        activeMs: activate.ms,
        rows,
        runCount: runs.length,
        totalExp,
        totalMora,
        avgExp: runs.length ? Math.round(totalExp / runs.length) : 0,
        avgMora: runs.length ? Math.round(totalMora / runs.length) : 0,
        sparkValues,
        spark: buildSpark(sparkValues),
        peak: sparkValues.length ? Math.max(...sparkValues) : 0,
        routeChips: Object.entries(routeCounts)
          .map(([route, count]) => ({ route, count }))
          .sort((a, b) => b.count - a.count)
          .slice(0, 6)
      }
    }

    const cards = computed(() => {
      return items.value
        .map((item, i) => buildCard(item, i))
        .sort((a, b) => (b.activeMs || 0) - (a.activeMs || 0))
    })

    const overview = computed(() => {
      let runs = 0
      let exp = 0
      let mora = 0
      cards.value.forEach((c) => {
        runs += c.runCount
        exp += c.totalExp
        mora += c.totalMora
      })
      return {
        accounts: cards.value.length,
        runs,
        exp,
        mora,
        avgExp: runs ? Math.round(exp / runs) : 0,
        avgMora: runs ? Math.round(mora / runs) : 0
      }
    })

    const displayTitle = computed(() => (title.value || '狗粮批发-联机收益查询').replace(/【[^】]*】/g, '').trim())
    const localVersion = computed(() => {
      const m = title.value.match(/【([^】]*)】/)
      return m ? m[1] : ''
    })
    const verClass = computed(() => {
      const v = jsVersion.value || ''
      if (v === '最新') return 'badge-ok'
      if (v.startsWith('有更新')) return 'badge-update'
      return 'badge-plain'
    })

    const isExpanded = (key) => !!expandedMap[key]
    const toggleExpand = (key) => {
      const next = !expandedMap[key]
      expandedMap[key] = next
      // 收起时重置内部滚动位置，确保下次查看从最新一条开始
      if (!next) {
        const listEl = listRefs.get(key)
        if (listEl) listEl.scrollTop = 0
      }
    }
    const visibleRows = (card) => (isExpanded(card.key) ? card.rows : card.rows.slice(0, PREVIEW_COUNT))
    const routeColor = (route) => ROUTE_COLORS[route] || '#8ea2ff'

    onMounted(async () => {
      await loadImages()
      await loadData()
    })

    onBeforeUnmount(() => {
      destroySwipers()
      listRefs.clear()
    })

    return {
      title,
      jsVersion,
      localVersion,
      displayTitle,
      verClass,
      artImages,
      artEl,
      loading,
      error,
      lastUpdated,
      cards,
      overview,
      previewCount: PREVIEW_COUNT,
      setListRef,
      isExpanded,
      toggleExpand,
      visibleRows,
      routeColor,
      fmtInt,
      fmtCompact,
      signedCompact,
      signedInt,
      shortDate,
      goToHome,
      openChart,
      refresh
    }
  }
}
</script>

<style scoped>
/* ==== 全局波点与磨砂玻璃变量 ==== */
.page {
  --ink: #d81b60;
  --ink-deep: #9c1c54;
  --ink-soft: #b54d7d;
  --ink-faint: #d982a9;
  --pink: #ff3385;
  --pink-vivid: #ff2a7f;
  --violet: #7c5cff;
  --cyan: #00a8cc;
  --gold: #f59f00;
  --green: #14a06e;
  --red: #e5484d;
  --r-xl: 24px;
  --r-md: 16px;
  --maxw: 1140px;

  position: relative;
  min-height: 100vh;
  min-height: 100dvh;
  padding-bottom: calc(36px + env(safe-area-inset-bottom));
  color: var(--ink);
  font-family: 'Comic Sans MS', 'Microsoft YaHei', 'PingFang SC', sans-serif;
  background-color: #ffecf5;
  background-image: radial-gradient(#ffcce6 2px, transparent 2px);
  background-size: 20px 20px;
  -webkit-tap-highlight-color: transparent;
  -webkit-font-smoothing: antialiased;
}

.page *,
.page *::before,
.page *::after {
  box-sizing: border-box;
  margin: 0;
  padding: 0;
}

::selection {
  background: rgba(255, 102, 163, 0.25);
}

/* ==== 环境光斑层 ==== */
.bg-decor {
  position: fixed;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
  z-index: 0;
}

.orb {
  position: absolute;
  border-radius: 50%;
  filter: blur(60px);
  opacity: 0.65;
}

.orb-a {
  width: clamp(260px, 40vw, 440px);
  height: clamp(260px, 40vw, 440px);
  left: -100px;
  top: -80px;
  background: radial-gradient(circle, #ff99cc 0%, rgba(255, 153, 204, 0) 70%);
  animation: drift 16s ease-in-out infinite alternate;
}

.orb-b {
  width: clamp(240px, 38vw, 420px);
  height: clamp(240px, 38vw, 420px);
  right: -100px;
  top: 20%;
  background: radial-gradient(circle, #ffb3d9 0%, rgba(255, 179, 217, 0) 70%);
  animation: drift 19s ease-in-out infinite alternate-reverse;
}

.orb-c {
  width: clamp(260px, 40vw, 440px);
  height: clamp(260px, 40vw, 440px);
  left: 24%;
  bottom: -140px;
  background: radial-gradient(circle, #ffd6e7 0%, rgba(255, 214, 231, 0) 70%);
  animation: drift 22s ease-in-out infinite alternate;
}

@keyframes drift {
  from { transform: translate3d(0, 0, 0) scale(1); }
  to { transform: translate3d(36px, -26px, 0) scale(1.08); }
}

/* ==== 通用玻璃拟态面板 ==== */
.glass-panel {
  border-radius: var(--r-xl);
  border: 2px solid rgba(255, 255, 255, 0.84);
  background: linear-gradient(145deg, rgba(255, 255, 255, 0.74), rgba(255, 240, 247, 0.58));
  box-shadow:
    0 10px 32px rgba(255, 105, 180, 0.14),
    inset 0 1px 1px rgba(255, 255, 255, 0.95);
  backdrop-filter: blur(16px) saturate(160%);
  -webkit-backdrop-filter: blur(16px) saturate(160%);
}

/* ==== 悬浮玻璃顶栏 ==== */
.topbar {
  position: sticky;
  top: 0;
  z-index: 30;
  backdrop-filter: blur(18px) saturate(160%);
  -webkit-backdrop-filter: blur(18px) saturate(160%);
  background: linear-gradient(180deg, rgba(255, 245, 250, 0.82), rgba(255, 255, 255, 0.68));
  border-bottom: 1.5px solid rgba(255, 255, 255, 0.85);
  box-shadow: 0 8px 24px rgba(255, 105, 180, 0.14);
}

.topbar-inner {
  max-width: var(--maxw);
  margin: 0 auto;
  padding: 12px clamp(14px, 3vw, 24px);
  padding-top: max(12px, env(safe-area-inset-top));
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
}

.nav-pill-btn {
  flex: none;
  height: 40px;
  padding: 0 14px;
  border-radius: 16px;
  border: 1px solid rgba(255, 153, 204, 0.85);
  background: rgba(255, 245, 250, 0.85);
  color: var(--pink);
  font-size: 13px;
  font-weight: 900;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  white-space: nowrap;
  box-shadow:
    0 4px 12px rgba(255, 105, 180, 0.15),
    inset 0 1px 0 rgba(255, 255, 255, 0.9);
  transition: transform 0.2s ease, box-shadow 0.2s ease, background 0.2s ease;
}

.nav-pill-btn.is-primary {
  background: linear-gradient(135deg, #ff85b8 0%, #ff4d94 100%);
  color: #fff;
  border-color: rgba(255, 255, 255, 0.75);
}

.nav-pill-btn:hover:not(:disabled) {
  transform: translateY(-2px);
  box-shadow: 0 8px 20px rgba(255, 105, 180, 0.24);
}

.nav-pill-btn:disabled {
  opacity: 0.6;
  cursor: default;
}

.btn-symbol {
  font-size: 16px;
  line-height: 1;
  display: inline-block;
}

.btn-symbol.spinning {
  animation: spinRot 1s linear infinite;
}

@keyframes spinRot {
  to { transform: rotate(360deg); }
}

.brand {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
}

.brand-art {
  flex: none;
  width: 48px;
  height: 48px;
  border-radius: 16px;
  overflow: hidden;
  border: 2px solid #fff;
  box-shadow: 0 4px 14px rgba(255, 79, 168, 0.26), 0 0 0 1.5px rgba(255, 153, 204, 0.65);
  background: rgba(255, 230, 240, 0.8);
}

.brand-art img,
.brand-swiper {
  width: 100%;
  height: 100%;
  display: block;
}

.brand-swiper .swiper-slide img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.brand-text {
  min-width: 0;
  text-align: left;
}

.brand-kicker {
  color: #ff4d94;
  font-size: 10px;
  font-weight: 900;
  letter-spacing: 1.8px;
  line-height: 1;
  margin-bottom: 3px;
}

.title {
  color: var(--pink-vivid);
  font-size: clamp(1.05rem, 2.4vw, 1.38rem);
  font-weight: 900;
  letter-spacing: 0.3px;
  line-height: 1.25;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  text-shadow: 0 2px 6px rgba(255, 255, 255, 0.85);
}

.badge-row {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 4px;
}

.badge {
  font-size: 11px;
  font-weight: 800;
  padding: 1px 9px;
  border-radius: 999px;
  line-height: 1.5;
  white-space: nowrap;
}

.badge-plain {
  color: var(--ink-soft);
  background: rgba(255, 255, 255, 0.72);
  border: 1px solid rgba(255, 153, 204, 0.55);
}

.badge-ok {
  color: #0c7a55;
  background: rgba(217, 247, 190, 0.85);
  border: 1px solid rgba(20, 160, 110, 0.35);
}

.badge-update {
  color: #ad6800;
  background: rgba(255, 241, 184, 0.9);
  border: 1px solid rgba(245, 158, 11, 0.45);
  animation: badgePulse 1.6s ease-in-out infinite;
}

@keyframes badgePulse {
  50% { box-shadow: 0 0 0 4px rgba(255, 176, 32, 0.18); }
}

/* ==== 主内容区 ==== */
.content {
  position: relative;
  z-index: 1;
  max-width: var(--maxw);
  margin: 0 auto;
  padding: 18px clamp(14px, 3vw, 24px) 0;
}

/* 状态面板：加载 / 失败 / 空 */
.state-panel {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  text-align: center;
  padding: 64px 20px;
}

.state-emoji {
  font-size: 42px;
  filter: drop-shadow(0 6px 14px rgba(255, 79, 168, 0.28));
}

.state-title {
  margin-top: 4px;
  color: var(--pink-vivid);
  font-size: 1.12rem;
  font-weight: 900;
}

.state-sub {
  font-size: 0.9rem;
  color: var(--ink-soft);
  max-width: 46ch;
}

.spinner {
  width: 46px;
  height: 46px;
  margin-bottom: 6px;
  border-radius: 50%;
  border: 3.5px solid rgba(255, 153, 204, 0.35);
  border-top-color: var(--pink-vivid);
  animation: spinRot 1s linear infinite;
}

.retry-btn {
  margin-top: 12px;
  min-height: 40px;
  padding: 0 28px;
  border: none;
  border-radius: 999px;
  background: linear-gradient(135deg, #ff85b8 0%, #ff4d94 100%);
  color: #fff;
  font-weight: 900;
  font-size: 14px;
  cursor: pointer;
  box-shadow: 0 8px 20px rgba(255, 79, 168, 0.3);
  transition: transform 0.18s ease, box-shadow 0.18s ease;
}

.retry-btn:hover {
  transform: translateY(-2px);
  box-shadow: 0 12px 26px rgba(255, 79, 168, 0.38);
}

/* ==== 四宫格收益总览 ==== */
.overview {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  margin-bottom: 18px;
}

.tile {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 14px 16px;
  border-radius: 20px;
  min-width: 0;
  transition: transform 0.2s ease, box-shadow 0.2s ease;
}

.tile:hover {
  transform: translateY(-2px);
  box-shadow: 0 12px 28px rgba(255, 105, 180, 0.2);
}

.tile-icon {
  flex: none;
  width: 42px;
  height: 42px;
  border-radius: 14px;
  display: grid;
  place-items: center;
  font-size: 20px;
  border: 1px solid rgba(255, 255, 255, 0.85);
}

.t-pink { background: rgba(255, 102, 163, 0.16); }
.t-cyan { background: rgba(0, 184, 217, 0.14); }
.t-rose { background: rgba(255, 79, 168, 0.16); }
.t-gold { background: rgba(255, 176, 32, 0.18); }

.tile-body {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.tile-label {
  font-size: 12px;
  color: var(--ink-soft);
  font-weight: 800;
  white-space: nowrap;
}

.tile-value {
  color: var(--ink-deep);
  font-size: 20px;
  font-weight: 900;
  font-variant-numeric: tabular-nums;
  line-height: 1.2;
  white-space: nowrap;
}

.tile-value small {
  font-size: 12px;
  font-weight: 800;
  color: var(--ink-soft);
}

.pos { color: var(--green); }
.neg { color: var(--red); }

/* ==== 账号卡片网格 ==== */
.cards {
  display: grid;
  grid-template-columns: 1fr;
  gap: 16px;
}

.card {
  position: relative;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 18px 20px;
  transition: transform 0.2s ease, box-shadow 0.2s ease, border-color 0.2s ease;
}

.card::before {
  content: '';
  position: absolute;
  inset: 0 0 auto 0;
  height: 4px;
  background: linear-gradient(90deg, #ff99cc, #ff3385, #ff85b8);
  opacity: 0.9;
}

.card:hover {
  transform: translateY(-2px);
  border-color: rgba(255, 153, 204, 0.95);
  box-shadow: 0 14px 36px rgba(255, 105, 180, 0.22);
}

.card-head {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.file-badge {
  flex: none;
  width: 42px;
  height: 42px;
  border-radius: 14px;
  display: grid;
  place-items: center;
  font-size: 19px;
  background: rgba(255, 255, 255, 0.78);
  border: 1.5px solid rgba(255, 153, 204, 0.7);
  box-shadow: 0 4px 10px rgba(255, 105, 180, 0.12);
}

.file-info {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.file-name {
  min-width: 0;
  color: var(--ink-deep);
  font-size: 1.05rem;
  font-weight: 900;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.chip-row {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  font-weight: 800;
  padding: 2px 9px;
  border-radius: 999px;
  max-width: 100%;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.chip-pink {
  color: #c2185b;
  background: rgba(255, 230, 240, 0.85);
  border: 1px solid rgba(255, 153, 204, 0.65);
}

.chip-cyan {
  color: #0e7f9c;
  background: rgba(224, 247, 250, 0.82);
  border: 1px solid rgba(0, 184, 217, 0.32);
  font-variant-numeric: tabular-nums;
}

/* ==== 三项指标胶囊 ==== */
.stat-row {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}

.stat {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding: 10px 12px;
  border-radius: var(--r-md);
  background: rgba(255, 255, 255, 0.56);
  border: 1px solid rgba(255, 255, 255, 0.88);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.85);
  min-width: 0;
}

.stat-label {
  font-size: 11.5px;
  font-weight: 800;
  color: var(--ink-soft);
  white-space: nowrap;
}

.stat-value {
  color: var(--ink-deep);
  font-size: 17px;
  font-weight: 900;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.stat-value.pos { color: var(--green); }
.stat-value.neg { color: var(--red); }

/* ==== 走势图玻璃盒 ==== */
.spark-box {
  padding: 10px 14px 8px;
  border-radius: var(--r-md);
  background: rgba(255, 255, 255, 0.5);
  border: 1px solid rgba(255, 182, 193, 0.55);
}

.spark-caption {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 12px;
  font-weight: 800;
  color: var(--ink-soft);
  margin-bottom: 6px;
}

.peak-badge {
  padding: 1px 8px;
  border-radius: 999px;
  background: rgba(255, 230, 240, 0.9);
  color: var(--pink-vivid);
  font-size: 11px;
}

.spark {
  display: block;
  width: 100%;
  height: 54px;
}

.spark-empty {
  padding: 16px 0 12px;
  text-align: center;
  font-size: 12px;
  font-weight: 700;
  color: var(--ink-faint);
}

/* ==== 收益明细列表（支持内部独立滚动与顶部快捷收起） ==== */
.history {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.history-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}

.history-title-group {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.history-title {
  font-size: 12.5px;
  font-weight: 900;
  color: var(--ink);
}

.history-count {
  font-size: 11.5px;
  font-weight: 800;
  color: var(--ink-soft);
}

.history-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.route-tags {
  display: flex;
  gap: 4px;
  flex-wrap: wrap;
}

.route-tag {
  font-size: 10.5px;
  font-weight: 900;
  color: #fff;
  padding: 2px 7px;
  border-radius: 999px;
  font-variant-numeric: tabular-nums;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.12);
}

.top-collapse-btn {
  padding: 2px 9px;
  border-radius: 999px;
  border: 1px solid rgba(255, 102, 163, 0.75);
  background: rgba(255, 230, 240, 0.92);
  color: var(--pink-vivid);
  font-size: 11px;
  font-weight: 900;
  cursor: pointer;
  white-space: nowrap;
  transition: background 0.18s ease, transform 0.18s ease;
}

.top-collapse-btn:hover {
  background: #ff66a3;
  color: #fff;
  transform: translateY(-1px);
}

.run-list {
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

/* 展开 200+ 条记录时启用内部独立滚动，收起按钮始终保持在视野内 */
.run-list.is-expanded {
  max-height: 360px;
  overflow-y: auto;
  overscroll-behavior: contain;
  -webkit-overflow-scrolling: touch;
  padding: 6px;
  border-radius: 16px;
  background: rgba(255, 255, 255, 0.36);
  border: 1px solid rgba(255, 182, 193, 0.55);
  box-shadow: inset 0 2px 8px rgba(255, 105, 180, 0.08);
  scrollbar-width: thin;
  scrollbar-color: rgba(255, 102, 163, 0.65) rgba(255, 230, 240, 0.45);
}

.run-list.is-expanded::-webkit-scrollbar {
  width: 6px;
}

.run-list.is-expanded::-webkit-scrollbar-track {
  background: rgba(255, 230, 240, 0.45);
  border-radius: 999px;
}

.run-list.is-expanded::-webkit-scrollbar-thumb {
  background: linear-gradient(180deg, #ff99cc, #ff4d94);
  border-radius: 999px;
}

.run-list.is-expanded::-webkit-scrollbar-thumb:hover {
  background: #ff2a7f;
}

.run-row {
  display: grid;
  grid-template-columns: max-content max-content 1fr max-content;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  border-radius: 12px;
  background: rgba(255, 245, 250, 0.72);
  border: 1px solid rgba(255, 255, 255, 0.85);
  font-variant-numeric: tabular-nums;
  transition: background 0.18s ease;
}

.run-row:hover {
  background: rgba(255, 255, 255, 0.92);
}

.run-date {
  font-size: 12px;
  font-weight: 800;
  color: var(--ink-soft);
  white-space: nowrap;
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.today-dot {
  font-style: normal;
  font-size: 10px;
  font-weight: 900;
  color: #fff;
  background: var(--gold);
  border-radius: 6px;
  padding: 1px 5px;
}

.run-route {
  width: 22px;
  height: 22px;
  border-radius: 8px;
  display: grid;
  place-items: center;
  color: #fff;
  font-size: 12px;
  font-weight: 900;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.14);
}

.run-exp,
.run-mora {
  font-size: 13px;
  font-weight: 900;
  text-align: right;
  white-space: nowrap;
}

.raw-row {
  padding: 8px 12px;
  border-radius: 12px;
  background: rgba(255, 245, 250, 0.55);
  font-size: 12px;
  color: var(--ink-faint);
  word-break: break-all;
}

.expand-btn {
  align-self: center;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  border: 1px solid rgba(255, 153, 204, 0.75);
  background: rgba(255, 255, 255, 0.78);
  color: var(--pink);
  font-size: 12px;
  font-weight: 900;
  cursor: pointer;
  padding: 6px 16px;
  border-radius: 999px;
  box-shadow: 0 3px 10px rgba(255, 105, 180, 0.12);
  transition: background 0.18s ease, transform 0.18s ease;
}

.expand-btn:hover {
  background: rgba(255, 255, 255, 0.96);
  transform: translateY(-1px);
}

.chev {
  font-style: normal;
  display: inline-block;
  transition: transform 0.2s ease;
}

.chev.open {
  transform: rotate(180deg);
}

/* ==== 底部折线图操作按钮 ==== */
.chart-btn {
  margin-top: auto;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  width: 100%;
  min-height: 44px;
  border: none;
  border-radius: 16px;
  background: linear-gradient(135deg, #ff85b8 0%, #ff4d94 100%);
  color: #fff;
  font-size: 14px;
  font-weight: 900;
  letter-spacing: 0.5px;
  cursor: pointer;
  box-shadow: 0 8px 20px rgba(255, 77, 148, 0.28);
  transition: transform 0.18s ease, box-shadow 0.18s ease, filter 0.18s ease;
}

.chart-btn:hover {
  transform: translateY(-2px);
  box-shadow: 0 12px 26px rgba(255, 77, 148, 0.38);
  filter: brightness(1.03);
}

.chart-btn:active {
  transform: translateY(1px) scale(0.99);
}

.chart-btn-arrow {
  transition: transform 0.18s ease;
}

.chart-btn:hover .chart-btn-arrow {
  transform: translateX(4px);
}

/* ==== 底部装饰 ==== */
.footer {
  position: relative;
  z-index: 1;
  text-align: center;
  padding: 24px 16px 0;
  color: var(--ink-soft);
  font-size: 13px;
  font-weight: 800;
  letter-spacing: 1px;
}

/* ==== 无障碍与降级 ==== */
.nav-pill-btn:focus-visible,
.top-collapse-btn:focus-visible,
.chart-btn:focus-visible,
.expand-btn:focus-visible,
.retry-btn:focus-visible {
  outline: 2.5px solid var(--pink-vivid);
  outline-offset: 2px;
}

@media (prefers-reduced-motion: reduce) {
  .orb,
  .badge-update,
  .spinner,
  .btn-symbol.spinning { animation: none !important; }
  .card,
  .tile,
  .nav-pill-btn,
  .top-collapse-btn,
  .chart-btn,
  .retry-btn,
  .chev,
  .chart-btn-arrow { transition: none !important; }
}

/* ==== 电脑端双列 Bento 网格适配 (≥ 900px) ==== */
@media (min-width: 900px) {
  .cards {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 18px;
    align-items: start;
  }
}

/* ==== 手机端紧凑美学适配 (≤ 640px) ==== */
@media (max-width: 640px) {
  .topbar-inner {
    padding: 10px 12px;
    gap: 8px;
  }

  .nav-pill-btn {
    height: 36px;
    padding: 0 10px;
    border-radius: 13px;
    font-size: 12px;
  }

  .brand {
    justify-content: flex-start;
    gap: 9px;
  }

  .brand-art {
    width: 40px;
    height: 40px;
    border-radius: 12px;
  }

  .brand-kicker {
    display: none;
  }

  .overview {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }

  .tile {
    padding: 11px 12px;
    gap: 10px;
    border-radius: 18px;
  }

  .tile-icon {
    width: 36px;
    height: 36px;
    border-radius: 11px;
    font-size: 17px;
  }

  .tile-value {
    font-size: 17px;
  }

  .card {
    padding: 15px 14px;
    border-radius: 20px;
  }

  .spark {
    height: 46px;
  }

  .run-list.is-expanded {
    max-height: 300px;
  }

  .run-row {
    gap: 8px;
    padding: 7px 10px;
  }
}

/* 窄屏微调，防止统计数值被截断 */
@media (max-width: 400px) {
  .btn-text {
    display: none;
  }

  .nav-pill-btn {
    width: 36px;
    padding: 0;
  }

  .stat {
    padding: 8px 9px;
  }

  .stat-value {
    font-size: 15px;
  }

  .stat-label {
    font-size: 10.5px;
  }
}
</style>

<style>
/* 望月暗黑主题复用深蓝玻璃配色，保留原有布局与默认粉色样式。 */
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) {
  --pink: var(--abgi-accent-text, #7fb2ff);
  --pink-bg: var(--abgi-bg, #141c30);
  --ink: var(--abgi-text, #e3e9f6);
  --ink-deep: var(--abgi-text, #e3e9f6);
  --ink-title: var(--abgi-text, #e3e9f6);
  --ink-body: var(--abgi-text, #e3e9f6);
  --ink-sub: var(--abgi-text-secondary, #93a2c3);
  --ink-soft: var(--abgi-text-secondary, #93a2c3);
  --ink-faint: var(--abgi-text-muted, #6f81a8);
  --glass-bg: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  --glass-border: var(--abgi-border, rgba(160, 185, 235, 0.22));
  --glass-shadow: var(--abgi-shadow);
  --card-bg: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  --stroke: var(--abgi-border, rgba(160, 185, 235, 0.22));
  --stroke-pink: var(--abgi-border, rgba(160, 185, 235, 0.22));
  --shadow-card: var(--abgi-shadow);
}

/* 通过既有专属顶栏限定收益列表，避免影响其他页面。 */
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) {
  color: var(--abgi-text, #e3e9f6);
  background: var(--abgi-bg-gradient, #141c30);
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker)::selection,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .t-pink,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .t-cyan,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .t-rose,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .t-gold,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .card::before,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .run-list.is-expanded::-webkit-scrollbar-track,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .run-list.is-expanded::-webkit-scrollbar-thumb {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .orb-a,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .orb-b,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .orb-c {
  background: none;
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .glass-panel {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  box-shadow: var(--abgi-shadow);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .topbar {
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  border-bottom-color: var(--abgi-separator, rgba(160, 185, 235, 0.14));
  box-shadow: var(--abgi-shadow);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .nav-pill-btn,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .expand-btn {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  color: var(--abgi-text, #e3e9f6);
  box-shadow: none;
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .nav-pill-btn.is-primary {
  background: var(--abgi-accent, #1668dc);
  color: var(--abgi-text, #e3e9f6);
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .nav-pill-btn:hover:not(:disabled),
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .retry-btn:hover,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .tile:hover,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .chart-btn:hover {
  box-shadow: none;
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .brand-art {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  box-shadow: none;
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .brand-kicker,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .state-title,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .tile-value,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .file-name,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .stat-value,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .history-title {
  color: var(--abgi-text, #e3e9f6);
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .title {
  color: var(--abgi-text, #e3e9f6);
  text-shadow: none;
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .badge-plain {
  color: var(--abgi-text-secondary, #93a2c3);
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .badge-ok {
  color: #86efac;
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .badge-update {
  color: #fcd34d;
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .state-sub,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .tile-label,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .tile-value small,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .stat-label,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .spark-caption,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .spark-empty,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .history-count,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .run-date,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .footer {
  color: var(--abgi-text-secondary, #93a2c3);
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .spinner {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  border-top-color: var(--abgi-accent-text, #7fb2ff);
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .retry-btn,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .chart-btn {
  background: var(--abgi-accent, #1668dc);
  color: var(--abgi-text, #e3e9f6);
  box-shadow: none;
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .tile-icon {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .pos,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .stat-value.pos {
  color: #86efac;
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .neg,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .stat-value.neg {
  color: #fca5a5;
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .card:hover {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  box-shadow: none;
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .file-badge,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .stat,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .run-list.is-expanded {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  box-shadow: none;
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .chip-pink,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .chip-cyan {
  color: var(--abgi-text, #e3e9f6);
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .spark-box,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .run-row {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .peak-badge {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  color: var(--abgi-text, #e3e9f6);
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .route-tag,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .run-route {
  color: var(--abgi-text, #e3e9f6);
  box-shadow: none;
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .top-collapse-btn {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  color: var(--abgi-text, #e3e9f6);
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .top-collapse-btn:hover {
  background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12));
  color: var(--abgi-text, #e3e9f6);
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .run-list.is-expanded::-webkit-scrollbar-thumb:hover,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .run-row:hover,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .expand-btn:hover {
  background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12));
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .today-dot {
  color: var(--abgi-text, #e3e9f6);
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .raw-row {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  color: var(--abgi-text-secondary, #93a2c3);
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .route-tag,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .run-route {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  color: var(--abgi-text, #e3e9f6);
}


/* 保留焦点提示与加载反馈，只替换装饰颜色。 */
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) :focus-visible {
  outline-color: var(--abgi-accent-text, #7fb2ff);
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .state-emoji {
  filter: none;
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .badge-update {
  box-shadow: none !important;
}

html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .spark circle {
  stroke: var(--abgi-surface, rgba(34, 48, 82, 0.52));
}


/* 加载圆环使用明亮前景色，保留原有旋转反馈。 */
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .spinner {
  border-top-color: var(--abgi-accent-text, #7fb2ff);
}


/* 星海蓝突出收益入口和卡片标记，次级区域保留玻璃层次。 */
html[data-theme="dark"] .page:has(> .topbar .brand-kicker)::selection,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .card::before,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .chip-pink,
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .chip-cyan {
  background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22));
  color: var(--abgi-accent-text, #7fb2ff);
}
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .nav-pill-btn:hover:not(:disabled),
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .tile:hover {
  background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12));
}
html[data-theme="dark"] .page:has(> .topbar .brand-kicker) .run-list.is-expanded::-webkit-scrollbar-thumb {
  background: var(--abgi-border, rgba(160, 185, 235, 0.22));
}
</style>
