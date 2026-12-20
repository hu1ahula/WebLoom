import { BookOpen, Database, History, LayoutGrid, ListChecks, TableProperties } from '@lucide/vue'

export const pages = [
  { name: 'overview', path: '/', title: '概览', group: '', icon: LayoutGrid, description: '工作台首页' },
  { name: 'tasks', path: '/tasks', title: '采集任务', group: '采集管理', icon: ListChecks, description: '管理采集规则与定时计划' },
  { name: 'runs', path: '/runs', title: '执行记录', group: '采集管理', icon: History, description: '跟踪执行进度与运行历史' },
  { name: 'data', path: '/data', title: '数据查看', group: '数据管理', icon: TableProperties, description: '浏览已入库的采集结果' },
  { name: 'datasets', path: '/datasets', title: '数据集', group: '数据管理', icon: Database, description: '定义采集字段与数据类型' },
  { name: 'skills', path: '/skills', title: 'Skills', group: '能力管理', icon: BookOpen, description: '管理采集知识与参考文件' },
] as const

export type Page = (typeof pages)[number]
export const sections = [...new Set(pages.map(page => page.group))].map(title => ({
  title,
  links: pages.filter(page => page.group === title),
}))
