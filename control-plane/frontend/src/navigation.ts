import { BookOpen, Database, History, LayoutGrid, ListChecks, TableProperties } from '@lucide/vue'

export const pages = [
  { name: 'overview', path: '/', title: 'navigation.overview', group: '', icon: LayoutGrid },
  { name: 'tasks', path: '/tasks', title: 'navigation.tasks', group: 'navigation.collection', icon: ListChecks },
  { name: 'runs', path: '/runs', title: 'navigation.runs', group: 'navigation.collection', icon: History },
  { name: 'data', path: '/data', title: 'navigation.data', group: 'navigation.management', icon: TableProperties },
  { name: 'datasets', path: '/datasets', title: 'navigation.datasets', group: 'navigation.management', icon: Database },
  { name: 'skills', path: '/skills', title: 'navigation.skills', group: 'navigation.capabilities', icon: BookOpen },
] as const

export type Page = (typeof pages)[number]
export const sections = [...new Set(pages.map(page => page.group))].map(title => ({
  title,
  links: pages.filter(page => page.group === title),
}))
