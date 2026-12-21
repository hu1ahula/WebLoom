import { createApp, watch, watchEffect } from 'vue'
import { createPinia } from 'pinia'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import { browserLocale, i18n, locale, t } from './i18n'
import { pages, type Page } from './navigation'
import { persistWorkspace, useWorkspace } from './stores/workspace'
import { useAuth } from './stores/auth'
import './style.css'

declare module 'vue-router' {
  interface RouteMeta { page?: Page; immersive?: boolean }
}

const OverviewPage = () => import('./views/OverviewPage.vue')
const TasksPage = () => import('./views/TasksPage.vue')
const TaskEditor = () => import('./views/TaskEditor.vue')
const DatasetsPage = () => import('./views/DatasetsPage.vue')
const DatasetEditor = () => import('./views/DatasetEditor.vue')
const SkillsPage = () => import('./views/SkillsPage.vue')
const SkillEditor = () => import('./views/SkillEditor.vue')
const editorMeta = { page: pages.find(p => p.name === 'skills')!, immersive: true }
const taskPage = pages.find(p => p.name === 'tasks')!
const datasetPage = pages.find(p => p.name === 'datasets')!
const DataPage = () => import('./views/DataPage.vue')
const RunsPage = () => import('./views/RunsPage.vue')
const app = createApp(App)
app.use(createPinia())
const workspace = useWorkspace()
persistWorkspace(workspace)
app.use(i18n)
watchEffect(() => {
  locale.value = workspace.locale ?? browserLocale
  document.documentElement.lang = locale.value
})
watchEffect(() => document.documentElement.classList.toggle('dark', workspace.dark))

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    { path: '/login', name: 'login', component: () => import('./views/LoginPage.vue') },
    ...pages.map(page => ({
      path: page.path, name: page.name, meta: { page },
      component: { overview: OverviewPage, runs: RunsPage, data: DataPage, datasets: DatasetsPage, tasks: TasksPage, skills: SkillsPage }[page.name],
    })),
    { path: '/skills/new', name: 'skill-new', component: SkillEditor, meta: editorMeta },
    { path: '/skills/:name/edit', name: 'skill-edit', component: SkillEditor, meta: editorMeta },
    { path: '/tasks/new', name: 'task-new', component: TaskEditor, meta: { page: taskPage } },
    { path: '/tasks/:id/edit', name: 'task-edit', component: TaskEditor, meta: { page: taskPage } },
    { path: '/datasets/new', name: 'dataset-new', component: DatasetEditor, meta: { page: datasetPage } },
    { path: '/datasets/:id/edit', name: 'dataset-edit', component: DatasetEditor, meta: { page: datasetPage } },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
  scrollBehavior: () => ({ top: 0 }),
})
const auth = useAuth()
const initial = auth.check()
function loginRoute(path: string) {
  return { name: 'login', query: path === '/' ? {} : { redirect: path }, replace: true }
}
function destination(path: unknown) {
  if (typeof path !== 'string' || !/^\/(?![\/\\])/.test(path)) return '/'
  const to = router.resolve(path)
  return to.meta.page ? to.fullPath : '/'
}
router.beforeEach(async to => {
  await initial
  if (!auth.allowed && to.name !== 'login') return loginRoute(to.fullPath)
  if (auth.allowed && to.name === 'login') return destination(to.query.redirect)
})
watch(() => auth.allowed, allowed => {
  const current = router.currentRoute.value
  if (!current.name) return
  if (!allowed && current.name !== 'login') void router.replace(loginRoute(current.fullPath))
  if (allowed && current.name === 'login') void router.replace(destination(current.query.redirect))
}, { flush: 'post' })
window.addEventListener('webloom:unauthorized', auth.invalidate)
document.addEventListener('visibilitychange', () => {
  if (!document.hidden && auth.session?.enabled && !auth.busy) void auth.check()
})
watchEffect(() => {
  document.title = `${t(router.currentRoute.value.meta.page?.title ?? 'login.signIn')} · WebLoom`
})
app.use(router)
router.isReady().then(() => app.mount('#app'))
