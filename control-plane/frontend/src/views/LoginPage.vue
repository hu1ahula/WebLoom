<script setup lang="ts">
import { computed, ref } from 'vue'
import { Eye, EyeOff, LoaderCircle, Moon, Sun } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { useAuth } from '@/stores/auth'
import { message, request } from '@/lib/api'
import { useWorkspace } from '@/stores/workspace'

const auth = useAuth(), workspace = useWorkspace()
const username = ref(''), password = ref<HTMLInputElement>(), visible = ref(false)
const nextTheme = computed(() => workspace.dark ? '浅色模式' : '深色模式')
async function submit() {
  if (auth.busy || !password.value) return
  auth.busy = true
  auth.error = ''
  try {
    // Keep the password out of Pinia state and action arguments.
    await request('auth/login', { method: 'POST', body: JSON.stringify({ username: username.value.trim(), password: password.value.value }) })
    await auth.check()
    if (!auth.allowed) auth.error = '未能确认登录，请检查浏览器 Cookie 设置和服务连接。'
  } catch (e) { auth.error = message(e) }
  finally {
    if (password.value) password.value.value = ''
    visible.value = false
    auth.busy = false
  }
}
</script>

<template>
  <main class="login">
    <div class="woven" aria-hidden="true">
      <svg viewBox="0 0 900 900" preserveAspectRatio="xMidYMid slice" fill="none">
        <defs>
          <linearGradient id="thread" x1="0" y1="0" x2="1" y2="0">
            <stop stop-color="#ffa063"/><stop offset=".42" stop-color="#f75b20"/>
            <stop offset=".74" stop-color="#ff7743"/><stop offset="1" stop-color="#ffb16f"/>
          </linearGradient>
        </defs>
        <g class="warp" stroke="currentColor" stroke-width="1" opacity=".38">
          <path v-for="i in 64" :key="i" :d="`M-100 ${70+i*5} C260 ${-40+i*12} 390 ${1100-i*9} 1000 ${530+i*7}`" />
        </g>
        <g class="weft" stroke="url(#thread)" stroke-width="1.35" opacity=".83">
          <path v-for="i in 84" :key="i" :d="`M-100 ${680+i*3.7} C270 ${880-i*13} 350 ${-130+i*11} 1000 ${180+i*4.2}`" />
        </g>
        <g class="twist" stroke="url(#thread)" opacity=".55">
          <path v-for="i in 40" :key="i" :d="`M${-60+i*5} 1040 C${490-i*9} 630 ${80+i*19} 500 ${720+i*8} -120`" />
        </g>
      </svg>
    </div>
    <div class="login-panel">
      <Button variant="ghost" size="icon" class="absolute top-5 right-5" :aria-label="nextTheme" :title="`切换到${nextTheme}`"
        @click="workspace.dark = !workspace.dark"><component :is="workspace.dark ? Sun : Moon" /></Button>
      <section class="w-full max-w-[340px]">
        <div class="mb-11 flex items-center gap-3 text-2xl font-semibold tracking-[-.04em]">
          <img src="/crawler.svg" alt="" width="40" height="40" />WebLoom
        </div>
        <h1 class="mb-8 text-[26px] font-semibold">欢迎回来</h1>
        <form v-if="auth.session" @submit.prevent="submit" class="grid gap-5" method="post">
          <label class="grid gap-2 text-sm">用户名
            <input v-model="username" name="username" autocomplete="username" autocapitalize="off" spellcheck="false" required maxlength="128" />
          </label>
          <div class="grid gap-2 text-sm">
            <label for="password">密码</label>
            <div class="relative">
              <input id="password" ref="password" :type="visible ? 'text' : 'password'" name="password" autocomplete="current-password" required />
              <Button type="button" size="icon-sm" variant="ghost" class="absolute top-1/2 right-2 -translate-y-1/2 text-muted-foreground"
                :aria-label="visible ? '隐藏密码' : '显示密码'" @click="visible = !visible"><component :is="visible ? EyeOff : Eye" /></Button>
            </div>
          </div>
          <p v-if="auth.error" role="alert" class="text-sm text-red-500">{{ auth.error }}</p>
          <Button type="submit" variant="secondary" class="mt-2 rounded-xl" :disabled="auth.busy">
            <LoaderCircle v-if="auth.busy" class="animate-spin" />{{ auth.busy ? '登录中…' : '登录' }}
          </Button>
        </form>
        <template v-else>
          <p role="alert" class="mb-5 text-sm text-muted-foreground">{{ auth.error }}</p>
          <Button variant="secondary" class="w-full rounded-xl" @click="auth.check">重新连接</Button>
        </template>
      </section>
    </div>
  </main>
</template>

<style scoped>
.login { display: grid; grid-template-columns: 3fr 2fr; min-height: 100dvh; background: var(--card); }
.woven { position: relative; overflow: hidden; color: #a49a90; background: radial-gradient(ellipse at 40% 50%, var(--tint), var(--background) 72%); }
.woven svg { position: absolute; width: 100%; height: 100%; }
.login-panel { position: relative; display: grid; place-items: center; padding: 80px clamp(24px, 5vw, 64px); }
.login-panel input { background: var(--accent); border: 1px solid var(--border); width: 100%; min-width: 0; height: 46px; border-radius: 12px; padding-inline: 14px; }
.login-panel input:focus { outline: 2px solid color-mix(in srgb, var(--primary) 23%, transparent); outline-offset: 1px; border-color: var(--primary); }
#password { padding-right: 46px; }
@media (width < 1280px) { .login { grid-template-columns: 1fr 1fr; } }
@media (width < 900px) { .login { grid-template-columns: minmax(0, 1fr); } .woven { display: none; } }
@media (prefers-reduced-motion: no-preference) {
  .login-panel section { animation: arrive 320ms ease-out; }
  .woven g { transform-origin: center; animation: drift 19s ease-in-out infinite alternate; }
  .woven .weft { animation-duration: 15s; animation-direction: alternate-reverse; }
  .woven .twist { animation-duration: 23s; animation-delay: -10s; }
}
@keyframes arrive { from { opacity: 0; transform: translateY(8px); } }
@keyframes drift { from { transform: translateY(-2%) rotate(-3deg); } to { transform: translateY(2%) rotate(3deg); } }
</style>
