import { createApp, watchEffect } from 'vue'
import { createPinia } from 'pinia'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import OverviewPage from './views/OverviewPage.vue'
import { pages, type Page } from './navigation'
import { persistWorkspace, useWorkspace } from './stores/workspace'
import './style.css'

declare module 'vue-router' {
  interface RouteMeta { page: Page }
}

const TasksPage = () => import('./views/TasksPage.vue')
const TaskEditor = () => import('./views/TaskEditor.vue')
const DatasetsPage = () => import('./views/DatasetsPage.vue')
const DatasetEditor = () => import('./views/DatasetEditor.vue')
const taskPage = pages.find(p => p.name === 'tasks')!
const datasetPage = pages.find(p => p.name === 'datasets')!
const DataPage = () => import('./views/DataPage.vue')
const RunsPage = () => import('./views/RunsPage.vue')
const app = createApp(App)
app.use(createPinia())
const workspace = useWorkspace()
persistWorkspace(workspace)
watchEffect(() => document.documentElement.classList.toggle('dark', workspace.dark))

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    ...pages.map(page => ({
      path: page.path, name: page.name, meta: { page },
      component: page.name === 'overview' ? OverviewPage : page.name === 'runs' ? RunsPage : page.name === 'data' ? DataPage : page.name === 'datasets' ? DatasetsPage : TasksPage,
    })),
    { path: '/tasks/new', name: 'task-new', component: TaskEditor, meta: { page: taskPage } },
    { path: '/tasks/:id/edit', name: 'task-edit', component: TaskEditor, meta: { page: taskPage } },
    { path: '/datasets/new', name: 'dataset-new', component: DatasetEditor, meta: { page: datasetPage } },
    { path: '/datasets/:id/edit', name: 'dataset-edit', component: DatasetEditor, meta: { page: datasetPage } },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
  scrollBehavior: () => ({ top: 0 }),
})
router.afterEach((to, _from, failure) => {
  if (failure) return
  document.title = `${to.meta.page.title} · Crawler`
  workspace.visit(to.meta.page)
})
app.use(router)
router.isReady().then(() => app.mount('#app'))
