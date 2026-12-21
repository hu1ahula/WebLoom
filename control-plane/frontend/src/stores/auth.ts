import { t, useNotice } from '@/i18n'
import { computed, ref, shallowRef } from 'vue'
import { defineStore } from 'pinia'
import { api, message, request } from '@/lib/api'

type Session = { enabled: boolean; authenticated: boolean; username?: string; expiresInMs?: number }

// Only the browser holds the HttpOnly cookie. Never persist login state in workspace preferences.
export const useAuth = defineStore('auth', () => {
  const session = shallowRef<Session>()
  const allowed = computed(() => session.value?.enabled === false || session.value?.authenticated === true)
  const error = useNotice(), busy = ref(false)
  let timer: number | undefined
  let generation = 0

  function update(value: Session) {
    generation++
    clearTimeout(timer)
    error.value = ''
    session.value = value
    if (value.authenticated) {
      const until = Date.now() + value.expiresInMs!
      function expire() {
        const left = until - Date.now()
        if (left <= 0) invalidate()
        else timer = window.setTimeout(expire, Math.min(left, 2_000_000_000))
      }
      expire()
    }
  }
  function invalidate() {
    update({ enabled: true, authenticated: false })
  }
  async function check() {
    const id = ++generation
    try {
      const state = await api<Session>('auth/session')
      if (id !== generation) return
      if (typeof state.enabled !== 'boolean' || typeof state.authenticated !== 'boolean' ||
        (state.authenticated && (!state.username || !Number.isFinite(state.expiresInMs)))) throw Error()
      update(state)
    } catch (e) {
      if (id === generation && !session.value) error.value = () => t('login.checkFailed', { error: message(e) })
    }
  }
  async function logout() {
    if (busy.value) return
    busy.value = true
    error.value = ''
    try {
      await request('auth/logout', { method: 'POST' })
      invalidate()
    } catch { error.value = () => t('login.logoutFailed') }
    finally { busy.value = false }
  }
  function setError(detail: () => string) { error.value = detail }
  return { session, allowed, busy, error, setError, check, logout, invalidate }
})
