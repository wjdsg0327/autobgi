import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath, URL } from 'node:url'
import Components from 'unplugin-vue-components/vite'
import { AntDesignVueResolver } from 'unplugin-vue-components/resolvers'
// import { visualizer } from 'rollup-plugin-visualizer'
// import styleImport from 'vite-plugin-style-import'

const baseURL = 'http://localhost:8083'

export default defineConfig({
  plugins: [
    vue(),
    Components({
      dts: false,
      resolvers: [
        AntDesignVueResolver({
          importStyle: false
        })
      ]
    }),
    // visualizer(), // 打包分析（如未安装可注释）
    // styleImport({
    //   libs: [
    //     {
    //       libraryName: 'ant-design-vue',
    //       esModule: true,
    //       resolveStyle: (name) => {
    //         return `ant-design-vue/es/${name}/style/index`
    //       }
    //     }
    //   ]
    // })
  ],
  publicDir: 'static',
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url))
    }
  },
  server: {
    host: '0.0.0.0',
    port: 3000,
    proxy: {
      '/api': {
        target: baseURL,
        // Keep the browser-facing Host so strict Origin checks remain same-origin.
        changeOrigin: false,
        xfwd: true,
        ws: true
      },
      '/js': {
        target: baseURL,
        changeOrigin: true
      },
      '/ws': {
        target: baseURL,
        ws: true,
        changeOrigin: true
      },
      '/img': {
        target: baseURL,
        changeOrigin: true
      }
    }
  },
  build: {
    minify: 'terser',
    terserOptions: {
      compress: {
        drop_console: true,
        drop_debugger: true
      }
    },
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes('node_modules')) {
            // TXT 编辑器依赖独立分包，只有打开 TXT 工作区时才下载。
            if (id.includes('/@codemirror/') || id.includes('/@lezer/') || id.includes('/style-mod/') || id.includes('/w3c-keyname/') || id.includes('/crelt/')) return 'txt-code-editor'
            if (id.includes('ant-design-vue') || id.includes('@ant-design')) return 'antd'
            if (id.includes('/echarts/')) return 'echarts'
            if (id.includes('/xlsx/')) return 'xlsx'
            if (id.includes('/flv.js/')) return 'flv'
            if (id.includes('/swiper/')) return 'swiper'
            return 'vendor'
          }
        }
      }
    }
  }
})
