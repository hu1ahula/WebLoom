import { defineConfig } from 'wxt'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  modules: ['@wxt-dev/module-vue'],
  imports: false,
  vite: () => ({ plugins: [tailwindcss()] }),
  manifest: {
    name: 'WebLoom Scout',
    description: '在当前网页标注数据，通过对话设计 WebLoom 数据集和采集任务。',
    minimum_chrome_version: '120',
    action: { default_title: '打开 WebLoom Scout' },
    permissions: ['sidePanel', 'debugger', 'storage', 'activeTab'],
    optional_host_permissions: ['https://*/*', 'http://*/*'],
  },
})
