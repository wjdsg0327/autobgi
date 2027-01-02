<template>
  <div class="login-container">
    <div class="bg-layer"></div>
    <div class="grid-pattern"></div>
    
    <div class="bg-decoration" aria-hidden="true">
      <div class="floating-shape shape-1"></div>
      <div class="floating-shape shape-2"></div>
      <div class="floating-shape shape-3"></div>
      <div class="star star-1">✨</div>
      <div class="star star-2">⭐</div>
      <div class="star star-3">✨</div>
      <div class="star star-4">🌟</div>
    </div>

    <div class="login-card-wrapper">
      <div class="card-ribbon">🎀</div>

      <div class="card-header">
        <h1 class="system-title">{{ systemName }}</h1>
        <div class="subtitle-badge">
          <span>✨ 欢迎回来 Master ✨</span>
        </div>
      </div>

      <a-form
        :model="formState"
        @finish="onFinish"
        @finishFailed="onFinishFailed"
        :label-col="{ span: 0 }"
        :wrapper-col="{ span: 24 }"
        class="login-form"
      >
        <a-form-item
          name="username"
          :rules="[{ required: true, message: '请输入用户名哦~' }]"
        >
          <div class="input-group">
            <span class="input-icon">👤</span>
            <a-input
              v-model:value="formState.username"
              placeholder="请输入用户名..."
              class="kawaii-input"
              :bordered="false"
            />
          </div>
        </a-form-item>

        <a-form-item
          name="password"
          :rules="[{ required: true, message: '请输入密码哦~' }]"
        >
          <div class="input-group">
            <span class="input-icon">🔐</span>
            <a-input-password
              v-model:value="formState.password"
              placeholder="请输入密码..."
              class="kawaii-input"
              :bordered="false"
            />
          </div>
        </a-form-item>

        <a-form-item>
          <a-button
            type="primary"
            html-type="submit"
            :loading="loading"
            block
            class="kawaii-button"
          >
            {{ loading ? '少女祈祷中...✨' : '进入异世界 →' }}
          </a-button>
        </a-form-item>

        <transition name="bounce">
          <div v-if="errorMessage" class="error-bubble">
            <span class="error-icon">💢</span> {{ errorMessage }}
          </div>
        </transition>
      </a-form>

      <div class="card-footer">
        <div class="footer-divider"></div>
        <p class="footer-text" @click="aaa">嘿~这是一个神秘的地方呢🎀</p>
        <!-- <div class="contact-pill">qq群：215053644</div> -->
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { message } from 'ant-design-vue'
import { apiMethods } from '../utils/api'

const router = useRouter()
const route = useRoute()
const loading = ref(false)
const errorMessage = ref('')
const systemName = ref('登录')

const formState = ref({
  username: '',
  password: ''
})

// 在 script setup 顶部添加定义
const isUniappReady = ref(false) //

// 页面挂载时获取系统配置
onMounted(async () => {
  void import('../assets/css2.css')
  try {
    const response = await apiMethods.getSystemConfig()
    if (response.systemName) {
      systemName.value = response.systemName
    }
  } catch (error) {
    console.error('获取系统配置失败:', error)
  }



// const initUniBridge = () => {
//     isUniappReady.value = true;
//     console.log('✨ UniApp Bridge 已就绪');
//     // 自动握手一次
//     if (window.uni && window.uni.postMessage) {
//       // window.uni.postMessage({ data: { type: '思姐真可爱', msg: 'abgi已经连接' } });
//       console.log('✨ 已向 UniApp 发送握手消息');
//     }
//   };

//   // 2. 同时尝试两种检查方式
//   if (window.UniAppJSBridgeReady) {
//     initUniBridge();
//   } else {
//     document.addEventListener('UniAppJSBridgeReady', initUniBridge);
//   }


})

const aaa = () => {
    console.log("Check Uni Object:", window.uni);

      // 在 Uniapp WebView 中，官方 SDK 会挂载 window.uni
      if (window.uni && window.uni.postMessage) {
        window.uni.postMessage({
          data: { 
            action: '思姐真可爱',
            content: '来自神秘地方的数据🎀' 
          }
        });
        message.success('已向异世界发送信号✨');
      } else {
        console.error("【提示】当前不在 UniApp 环境，或 SDK 尚未加载。");
        message.warning('咒语失效了，请在 App 中尝试哦~');
      }
};

// 只接受站内绝对路径；先检查原值与解码值，再验证规范化后的目标。
function getSafeRedirect(value) {
  if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//')) return null
  const unsafeCharacters = /[\\\u0000-\u001f\u007f-\u009f]/

  try {
    if (unsafeCharacters.test(value) || unsafeCharacters.test(decodeURIComponent(value))) return null
    const url = new URL(value, window.location.origin)
    const path = decodeURIComponent(url.pathname)
    if (url.origin !== window.location.origin || path.startsWith('//') || /^\/login\/?$/i.test(path)) return null
    return url.pathname + url.search + url.hash
  } catch (_) {
    return null
  }
}

const onFinish = async () => {
  // 在首次 await 前加锁，合并连续点击和回车触发的提交。
  if (loading.value) return
  loading.value = true
  errorMessage.value = ''

  try {
    const response = await apiMethods.login(
      formState.value.username,
      formState.value.password
    )

    if (response.code === 200 && response.aBgiToken) {
      try {
        localStorage.setItem('aBgiToken', response.aBgiToken)
      } catch (_) {
        errorMessage.value = '浏览器无法保存登录状态，请允许站点使用本地存储后重试'
        message.error(errorMessage.value)
        return
      }
      message.success('登录成功！')
      const safeRedirect = getSafeRedirect(route.query.redirect)
      await router.replace(safeRedirect || '/')
    } else {
      // Prioritize errorCode, then error, then msg, then message
      let errorMsg = '登录失败，请重试'
      if (response.errorCode) {
        switch (response.errorCode) {
          case 'USER_NOT_FOUND':
            errorMsg = '账号不存在'
            break
          case 'PASSWORD_INCORRECT':
            errorMsg = '密码错误'
            break
          case 'TOKEN_GENERATION_FAILED':
            errorMsg = '令牌生成失败'
            break
          case 'INVALID_REQUEST':
            errorMsg = '请求参数无效'
            break
          case 'INTERNAL_SERVER_ERROR':
            errorMsg = '服务器内部错误'
            break
          case 'UNAUTHORIZED': // For AuthMiddleware 401
            errorMsg = '会话已过期，请重新登录'
            break
          default:
            errorMsg = response.error || response.msg || response.message || errorMsg
        }
      } else if (response.error) {
        errorMsg = response.error
      } else if (response.msg) {
        errorMsg = response.msg
      } else if (response.message) {
        errorMsg = response.message
      }

      errorMessage.value = errorMsg
      message.error('登录失败：' + errorMsg)
    }
  } catch (error) {
    errorMessage.value = error.message || '登录失败，请重试'
    message.error('网络错误：' + error.message)
  } finally {
    loading.value = false
  }
}

const onFinishFailed = (errorInfo) => {
  console.log('Failed:', errorInfo)
}



</script>

<style scoped>
/* ========== 全局容器与背景 ========== */
.login-container {
  display: flex;
  justify-content: center;
  align-items: center;
  min-height: 100vh;
  position: relative;
  overflow: hidden;
  font-family: 'Fredoka', 'Microsoft YaHei', sans-serif;
}

/* 渐变底层 */
.bg-layer {
  position: absolute;
  top: 0; left: 0; right: 0; bottom: 0;
  background: linear-gradient(120deg, #fccb90 0%, #d57eeb 100%);
  opacity: 0.6;
  z-index: -2;
}

/* 波点网格 */
.grid-pattern {
  position: absolute;
  top: 0; left: 0; right: 0; bottom: 0;
  background-image: 
    radial-gradient(#ffffff 2px, transparent 2px),
    linear-gradient(rgba(255, 255, 255, 0.1) 1px, transparent 1px),
    linear-gradient(90deg, rgba(255, 255, 255, 0.1) 1px, transparent 1px);
  background-size: 30px 30px, 50px 50px, 50px 50px;
  background-position: 0 0, 0 0, 0 0;
  z-index: -1;
}

/* ========== 漂浮装饰 ========== */
.bg-decoration {
  position: absolute;
  width: 100%;
  height: 100%;
  pointer-events: none;
  z-index: 0;
}

.floating-shape {
  position: absolute;
  border-radius: 50%;
  filter: blur(40px);
  animation: float 10s infinite ease-in-out;
}

.shape-1 {
  width: 300px; height: 300px;
  background: #ff9a9e;
  top: -50px; left: -50px;
  opacity: 0.5;
}

.shape-2 {
  width: 400px; height: 400px;
  background: #a18cd1;
  bottom: -100px; right: -100px;
  opacity: 0.4;
  animation-delay: -5s;
}

/* 淡金与浅粉的辅助光斑，保持低透明度。 */
.shape-3 {
  width: 140px; height: 140px;
  top: 12%; right: 12%;
  background: radial-gradient(circle, #ffe8ad, #ffd8e9 65%, transparent 76%);
  opacity: 0.32;
  animation-delay: -2s;
}

.star {
  position: absolute;
  font-size: 24px;
  animation: twinkle 3s infinite alternate;
}
.star-1 { top: 15%; left: 10%; animation-delay: 0s; }
.star-2 { top: 25%; right: 20%; animation-delay: 1s; font-size: 18px; }
.star-3 { bottom: 20%; left: 15%; animation-delay: 2s; }
.star-4 { bottom: 10%; right: 10%; animation-delay: 1.5s; font-size: 30px;}

@keyframes float {
  0%, 100% { transform: translate(0, 0); }
  50% { transform: translate(20px, 30px); }
}
@keyframes twinkle {
  0% { transform: scale(1) rotate(0deg); opacity: 0.6; }
  100% { transform: scale(1.2) rotate(15deg); opacity: 1; }
}

/* ========== 卡片核心 ========== */
.login-card-wrapper {
  position: relative;
  z-index: 10;
  width: 90%;
  max-width: 420px;
  background: rgba(255, 255, 255, 0.75);
  backdrop-filter: blur(15px);
  -webkit-backdrop-filter: blur(15px);
  border-radius: 24px;
  padding: 40px 30px;
  box-shadow: 
    0 10px 40px rgba(255, 154, 158, 0.3),
    0 0 0 5px rgba(255, 255, 255, 0.4);
  border: 2px solid #fff;
  animation: cardEnter 0.6s cubic-bezier(0.175, 0.885, 0.32, 1.275);
}

@keyframes cardEnter {
  from { opacity: 0; transform: translateY(50px) scale(0.9); }
  to { opacity: 1; transform: translateY(0) scale(1); }
}

.card-ribbon {
  position: absolute;
  top: -25px;
  left: 50%;
  transform: translateX(-50%);
  font-size: 40px;
  filter: drop-shadow(0 5px 5px rgba(0,0,0,0.1));
  z-index: 20;
}

/* ========== 头部修改区域 (重点) ========== */
.card-header {
  display: flex;             /* 启用Flex布局 */
  flex-direction: column;    /* 垂直排列：上标题，下副标题 */
  align-items: center;       /* 水平居中 */
  justify-content: center;
  margin-bottom: 35px;
  width: 100%;
}

.system-title {
  display: block;            /* 块级元素 */
  width: 100%;               /* 占满整行宽度 */
  text-align: center;        /* 文字居中 */
  margin: 0 0 15px 0;        /* 底部留出间距，与副标题分开 */
  font-size: 26px;
  font-weight: 800;
  color: #5c5c8a;
  letter-spacing: 2px;
  text-shadow: 2px 2px 0px #fff;
  line-height: 1.4;          /* 优化行高 */
}

.subtitle-badge {
  display: inline-block;
  background: #ffebf7;
  padding: 5px 15px;
  border-radius: 20px;
  border: 1px dashed #ffb7d6;
}

.subtitle-badge span {
  color: #ff85b3;
  font-size: 13px;
  font-weight: bold;
}

/* ========== 表单控件 ========== */
.input-group {
  display: flex;
  align-items: center;
  background: #fff;
  border: 2px solid #f0f0f0;
  border-radius: 999px;
  padding: 5px 15px;
  transition: all 0.3s ease;
}

.input-group:focus-within {
  border-color: #ffb7d6;
  box-shadow: 0 0 15px rgba(255, 183, 214, 0.4);
  transform: translateY(-2px);
}

.input-icon {
  font-size: 18px;
  margin-right: 8px;
  filter: grayscale(0.5);
  transition: 0.3s;
}

.input-group:focus-within .input-icon {
  filter: grayscale(0);
  transform: scale(1.1);
}

.kawaii-input {
  flex: 1;
  background: transparent !important;
  height: 38px;
  font-size: 14px;
  color: #666;
}

:deep(.ant-input-password), 
:deep(.ant-input), 
:deep(.ant-input:focus), 
:deep(.ant-input-focused) {
  box-shadow: none !important;
  border: none !important;
}

:deep(.ant-input-password-icon) {
  color: #e3729e !important;
}
:deep(.ant-input-password-icon:hover) {
  color: #d9487d !important;
}

/* ========== 按钮 ========== */
.kawaii-button {
  height: 48px;
  border-radius: 999px;
  background: linear-gradient(90deg, #ff7aa2 0%, #ff93ab 55%, #ff8598 100%);
  border: none;
  font-size: 16px;
  font-weight: bold;
  color: #642039;
  text-shadow: 0 1px 1px rgba(255, 255, 255, 0.28);
  box-shadow: 0 6px 20px rgba(255, 154, 158, 0.4);
  transition: all 0.3s cubic-bezier(0.175, 0.885, 0.32, 1.275);
  margin-top: 10px;
}

.kawaii-button.ant-btn:hover,
.kawaii-button.ant-btn:focus {
  background: linear-gradient(90deg, #ff85b3 0%, #ff9a9e 100%);
  color: #642039;
  transform: translateY(-3px) scale(1.02);
  box-shadow: 0 10px 25px rgba(255, 133, 179, 0.5);
}

.kawaii-button:active {
  transform: translateY(1px) scale(0.98);
}

/* ========== 错误提示 ========== */
.error-bubble {
  background: #fff1f0;
  border: 1px solid #ffccc7;
  color: #ff4d4f;
  padding: 10px;
  border-radius: 12px;
  font-size: 13px;
  text-align: center;
  margin-top: 5px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
}

.bounce-enter-active {
  animation: bounce-in 0.5s;
}
.bounce-leave-active {
  animation: bounce-in 0.5s reverse;
}
@keyframes bounce-in {
  0% { transform: scale(0); }
  50% { transform: scale(1.1); }
  100% { transform: scale(1); }
}

/* ========== 底部 ========== */
.card-footer {
  margin-top: 25px;
  text-align: center;
}

.footer-divider {
  height: 2px;
  background: repeating-linear-gradient(
    90deg,
    #ffb7d6 0,
    #ffb7d6 6px,
    transparent 6px,
    transparent 12px
  );
  margin-bottom: 15px;
  opacity: 0.5;
}

.footer-text {
  color: #999;
  font-size: 12px;
  margin-bottom: 8px;
}

.contact-pill {
  display: inline-block;
  background: #f0f5ff;
  color: #85a5ff;
  padding: 4px 12px;
  border-radius: 10px;
  font-size: 12px;
  font-weight: bold;
}

/* ========== 响应式 ========== */
@media (max-width: 768px) {
  .star-2 { top: 12%; right: 2%; }
  .star-3 { bottom: 12%; left: 2%; font-size: 19px; }
}

@media (max-width: 480px) {
  .login-card-wrapper {
    width: 85%;
    padding: 30px 20px;
  }
  
  .system-title {
    font-size: 22px;
  }
  
  .kawaii-button {
    height: 44px;
    font-size: 15px;
  }
  
  .star-2 { top: 6%; right: 1%; font-size: 15px; }
  .star-3 { bottom: 6%; left: 1%; font-size: 17px; }
  .star-4 { display: none; }
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.login-container) {
  color-scheme: dark;
  --abgi-bg: #090f1b;
  --abgi-bg-gradient: linear-gradient(145deg, rgba(15, 23, 36, 0.94), rgba(11, 18, 30, 0.86));
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-solid: #0f1724;
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-surface-hover: rgba(37, 99, 235, 0.14);
  --abgi-field: rgba(15, 23, 42, 0.76);
  --abgi-field-border: rgba(148, 163, 184, 0.22);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-border-strong: rgba(148, 163, 184, 0.25);
  --abgi-separator: rgba(148, 163, 184, 0.16);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-text-muted: #64748b;
  --abgi-accent: #3b82f6;
  --abgi-accent-text: #60a5fa;
  --abgi-accent-soft: rgba(37, 99, 235, 0.14);
  --abgi-success: #4ade80;
  --abgi-warning: #fbbf24;
  --abgi-danger: #f87171;
  --abgi-glass-highlight: inset 0 1px 0 rgba(148, 163, 184, 0.08);
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
  --abgi-shadow-elevated: 0 20px 60px rgba(2, 8, 23, 0.30);
}
html[data-theme="dark"] .login-container {
  background: var(--abgi-bg-gradient);
  color: var(--abgi-text);
}
html[data-theme="dark"] .login-container :is(.bg-layer, .grid-pattern) { background: transparent; }
html[data-theme="dark"] .login-container :is(.bg-decoration, .card-ribbon) { visibility: hidden; }
html[data-theme="dark"] .login-container .login-card-wrapper {
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .login-container .system-title {
  color: var(--abgi-text);
  text-shadow: none;
}
/* Apple 主题：标签、输入底色和焦点轮廓分别使用系统蓝强调与深灰字段变量。 */
html[data-theme="dark"] .login-container :is(.subtitle-badge, .contact-pill) {
  background: var(--abgi-accent-soft);
  border-color: var(--abgi-border);
  color: var(--abgi-accent-text);
}
html[data-theme="dark"] .login-container .input-group {
  background: var(--abgi-field);
  border-color: var(--abgi-field-border);
  color: var(--abgi-text);
}
html[data-theme="dark"] .login-container .input-group:focus-within {
  border-color: var(--abgi-accent);
  box-shadow: 0 0 0 2px var(--abgi-accent-soft);
}
html[data-theme="dark"] .login-container .subtitle-badge span { color: var(--abgi-accent-text); }
html[data-theme="dark"] .login-container :is(.kawaii-input, .ant-input) { color: var(--abgi-text); }
html[data-theme="dark"] .login-container .ant-input::placeholder { color: var(--abgi-text-muted) !important; }
html[data-theme="dark"] .login-container .footer-text,
html[data-theme="dark"] .login-container .ant-input-password-icon { color: var(--abgi-text-secondary) !important; }
html[data-theme="dark"] .login-container .ant-input-password-icon:hover { color: var(--abgi-accent-text) !important; }
/* Apple 主题：登录按钮使用系统蓝，错误提示继续保留红色语义。 */
html[data-theme="dark"] .login-container .kawaii-button {
  background: var(--abgi-accent) !important;
  color: var(--abgi-text);
  box-shadow: var(--abgi-shadow);
  text-shadow: none;
}
html[data-theme="dark"] .login-container .kawaii-button:is(:hover, :focus) {
  background: var(--abgi-accent) !important;
  box-shadow: 0 0 0 2px var(--abgi-accent-soft), var(--abgi-shadow);
}
html[data-theme="dark"] .login-container .error-bubble {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
  color: #f87171;
}
html[data-theme="dark"] .login-container .footer-divider { background: var(--abgi-separator); }
</style>
