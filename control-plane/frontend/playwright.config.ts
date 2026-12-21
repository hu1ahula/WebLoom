import { defineConfig } from '@playwright/test'

const baseURL = 'http://127.0.0.1:5186'
export default defineConfig({
  testDir: 'test',
  use: { baseURL, locale: 'zh-CN', channel: 'chrome', viewport: { width: 1366, height: 768 }, reducedMotion: 'reduce' },
  webServer: {
    command: 'node node_modules/vite/bin/vite.js preview --host 127.0.0.1 --port 5186 --strictPort',
    url: baseURL,
  },
})
