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
    if (!window.isSecureContext || !window.crypto?.subtle) {
      auth.error = '登录需要 Web Crypto，请使用支持该功能的浏览器，通过 HTTPS 或本机 localhost 访问。'
      return
    }
    // The digest is a reusable credential. Keep it out of Pinia and browser storage.
    const account = username.value.trim()
    const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(password.value.value))
    const passwordSha256 = Array.from(new Uint8Array(digest), b => b.toString(16).padStart(2, '0')).join('')
    await request('auth/login', { method: 'POST', body: JSON.stringify({ username: account, passwordSha256 }) })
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
    <div class="glow" aria-hidden="true">
      <div class="halo" />
      <svg viewBox="0 0 1000 1000" preserveAspectRatio="none" fill="none" stroke="currentColor">
        <path d="M-200 785 C180 910 355 594 645 651 S1000 570 1200 325" />
        <path d="M-200 858 C190 932 372 547 675 630 S1010 527 1200 260" />
        <path d="M-200 680 C150 925 360 678 620 688 S950 618 1200 392" />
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
          <p v-if="auth.error" role="alert" class="text-sm text-red-900 dark:text-red-100">{{ auth.error }}</p>
          <Button type="submit" variant="secondary" class="mt-2 rounded-xl" :disabled="auth.busy">
            <LoaderCircle v-if="auth.busy" class="animate-spin" />{{ auth.busy ? '登录中…' : '登录' }}
          </Button>
        </form>
        <template v-else>
          <p role="alert" class="mb-5 text-sm">{{ auth.error }}</p>
          <Button variant="secondary" class="w-full rounded-xl" @click="auth.check">重新连接</Button>
        </template>
      </section>
    </div>
  </main>
</template>

<style scoped>
.login { display: grid; grid-template-columns: 3fr 2fr; min-height: 100dvh; background: var(--card); }
.glow {
  --sky: #fffaf3; --haze: #d9ccfb; --peach: #ffc696;
  --light: #fff1cf; --amber: #ff8536; --coral: #ff7566;
  grid-area: 1 / 1 / 2 / -1; position: relative; overflow: hidden; color: #fffdf3;
  background:
    radial-gradient(ellipse 75% 68% at -8% 85%, var(--haze), transparent),
    radial-gradient(ellipse 95% 80% at 105% 68%, var(--peach), transparent), var(--sky);
}
.dark .glow {
  --sky: #19171b; --haze: #524271; --peach: #793c32;
  --light: #ffa861; --amber: #ee5b18; --coral: #ad3746; color: #ffcfab;
}
.glow::before, .halo {
  position: absolute; inset: -20%; transform: rotate(-18deg); filter: blur(4vmin);
}
.glow::before {
  content: '';
  background:
    radial-gradient(ellipse 41% 24% at 77% 77%, var(--amber) 12%, transparent),
    radial-gradient(ellipse 52% 32% at 53% 88%, var(--coral) 12%, transparent),
    radial-gradient(ellipse 50% 21% at 40% 59%, var(--peach), transparent);
}
.halo { background: radial-gradient(ellipse 37% 13% at 66% 67%, var(--light), transparent); }
.glow svg {
  position: absolute; inset: 0; width: 100%; height: 100%;
  mask-image: linear-gradient(90deg, #0003 34%, #000 50%, #0003 66%);
  mask-size: 300% 100%; mask-position: 50% 0;
}
.glow path { vector-effect: non-scaling-stroke; transform-origin: center; opacity: .76; }
.glow path:nth-child(2) { opacity: .45; }
.glow path:nth-child(3) { opacity: .55; }
.glow::after {
  content: ''; position: absolute; inset: 0; opacity: .15;
  background: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='160' height='160'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='.86' numOctaves='3' stitchTiles='stitch'/%3E%3CfeColorMatrix type='saturate' values='0'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)'/%3E%3C/svg%3E");
}
.login-panel {
  --glass: #ffffff69; --edge: #ffffff9c;
  grid-area: 1 / -2 / 2 / -1; position: relative; display: grid; place-items: center;
  padding: 80px clamp(24px, 5vw, 64px);
}
.dark .login-panel { --glass: #19171c91; --edge: #ffffff24; }
@media (width >= 900px) {
  .login-panel {
    background: var(--glass); backdrop-filter: blur(32px) saturate(115%);
    border-left: 1px solid var(--edge); box-shadow: -10px 0 40px #391c1008;
  }
}
.login-panel input {
  background: color-mix(in srgb, var(--card) 70%, transparent);
  border: 1px solid color-mix(in srgb, var(--foreground) 12%, transparent);
  width: 100%; min-width: 0; height: 46px; border-radius: 12px; padding-inline: 14px;
}
.login-panel input:focus { outline: 2px solid color-mix(in srgb, var(--primary) 23%, transparent); outline-offset: 1px; border-color: var(--primary); }
#password { padding-right: 46px; }
@media (width < 1280px) { .login { grid-template-columns: 1fr 1fr; } }
@media (width < 900px) {
  .login { grid-template-columns: minmax(0, 1fr); }
  .login-panel { padding-inline: 16px; }
  .login-panel section {
    max-width: 404px; padding: 32px clamp(20px, 6vw, 32px);
    background: var(--glass); backdrop-filter: blur(24px) saturate(115%);
    border: 1px solid var(--edge); border-radius: 24px; box-shadow: 0 12px 40px #391c1010;
  }
}
@media (prefers-reduced-motion: no-preference) {
  .login-panel section { animation: arrive 320ms ease-out; }
  .glow::before { animation: drift 19s ease-in-out -3s infinite; }
  .halo { animation: shimmer 13s ease-in-out -2s infinite; }
  .glow svg { animation: sweep 8s linear -4s infinite; }
  .glow path { animation: ripple 7s ease-in-out -3s infinite alternate; }
  .glow path:nth-child(2) { animation-duration: 9s; animation-delay: -7s; }
  .glow path:nth-child(3) { animation-duration: 6s; animation-delay: -10s; }
}
@keyframes arrive { from { opacity: 0; transform: translateY(8px); } }
@keyframes drift {
  32% { transform: translate(-9%, -6%) rotate(-10deg) scale(1.09); }
  68% { transform: translate(-4%, 3%) rotate(-25deg) scale(1.12); }
}
@keyframes shimmer {
  36% { transform: translate(-15%, 4%) rotate(-28deg) scale(1.1); }
  72% { transform: translate(-3%, -8%) rotate(-8deg); opacity: .62; }
}
@keyframes sweep { from { mask-position: 100% 0; } to { mask-position: 0 0; } }
@keyframes ripple {
  from { transform: translate(-6%, 3%) skewY(-5deg); }
  to { transform: translate(7%, -4%) skewY(5deg); }
}
</style>
