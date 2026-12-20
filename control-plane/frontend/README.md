# Crawler 前端工作台

Vue 3 + TypeScript + Vite，使用 Tailwind CSS、shadcn-vue、Reka UI、Vue Router 和 Pinia。工作台独立启动，通过 REST 访问 [Go 后端](../backend/README.md)，活动执行通过 SSE 接收事件。路由、操作流程和页面状态见[页面与交互设计](./pages.md)。

## 本地运行

连接真实服务时，确认数据库已迁移至 004，检查后端是否已运行。需要启动时使用[工作区根目录的统一入口](../../docs/operations.md)，模块目录不再提供本机独立配置。

| 操作 | Windows（PowerShell） | Linux / macOS（Bash） |
| --- | --- | --- |
| 按提交模式启动 | `./start.ps1` | `./start.sh` |
| 仅启动后端 | `./start.ps1 -ControlPlane` | `./start.sh --control-plane` |

正常启动会领取排队任务，可能产生模型费用。Kafka 模式按配置启动时还会消费消息并写库；仅启动后端时需另有 Data Sink 消费，结果才能进入「数据查看」。local 模式的记录仅保存在执行归档中。

在另一个终端进入 `control-plane/frontend/`，使用 Node.js 22.12+ 和 npm（Linux / macOS 将 `npm.cmd` 换成 `npm`）：

```powershell
npm.cmd ci
npm.cmd run dev
```

打开 [Vite](./vite.config.ts) 输出的本机地址，默认端口 `5173`。开发代理将同源 `/api` 请求转发至 `http://127.0.0.1:8080`。如果修改后端监听端口，需同步调整代理目标。默认使用[单管理员登录](../../docs/operations.md#管理员登录)，需配套升级 Launcher 与后端。浏览器用 Web Crypto 计算 `passwordSha256` 后登录；仅在 HTTPS 或本机安全上下文（如 `http://127.0.0.1`、`http://localhost`）中可用，缺少支持时不会提交明文。登录后通过同源 HttpOnly Cookie 访问 API，工作台不持久化密码或摘要。不要将 Vite 或后端代理对外开放。

## 构建与验证

| 命令 | 用途 |
| --- | --- |
| `npm.cmd run check` | TypeScript 和 Vue 类型检查 |
| `npm.cmd run build` | 类型检查并构建到 `dist/` |
| `npm.cmd run preview` | 预览构建结果 |
| `npm.cmd test` | 构建并在 `127.0.0.1:5186` 临时预览，通过 Playwright 和本机无头 Chrome 拦截 API，无需启动后端或提供真实凭证 |

## 代码入口

[页面与交互设计](./pages.md)集中说明首次采集、任务配置、执行控制与数据导出。前后端调用关系见[项目结构](../project-structure.md)。

- [应用入口与路由](./src/main.ts) · [导航定义](./src/navigation.ts) · [工作台布局](./src/App.vue)
- [登录页](./src/views/LoginPage.vue) · [会话状态](./src/stores/auth.ts) · [路由与登录跳转](./src/main.ts)
- [界面偏好](./src/stores/workspace.ts) · [主题与布局样式](./src/style.css) · [shadcn-vue 配置](./components.json)
- [概览仪表盘](./src/views/OverviewPage.vue) · [分区刷新](./src/overview/useOverview.ts) · [采集统计与模型用量](./src/overview/Statistics.vue) · [按需加载的 ECharts 图表](./src/overview/Chart.vue) · [视觉参考](./example/image.png)
- [任务列表](./src/views/TasksPage.vue) · [编辑器](./src/views/TaskEditor.vue) · [Skill 与环境变量多选](./src/tasks/CapabilityPicker.vue) · [任务组件与逻辑](./src/tasks/) · [浏览器测试](./test/tasks.spec.ts)
- [执行列表](./src/views/RunsPage.vue) · [右侧抽屉](./src/runs/RunDrawer.vue) · [API 请求](./src/lib/api.ts) · [浏览器测试](./test/runs.spec.ts)
- [数据查看](./src/views/DataPage.vue) · [数据组件与状态](./src/data/) · [浏览器测试](./test/data.spec.ts)
- [数据集列表](./src/views/DatasetsPage.vue) · [编辑器](./src/views/DatasetEditor.vue) · [详情与导入](./src/datasets/) · [浏览器测试](./test/datasets.spec.ts)
- [Skills 管理](./src/views/SkillsPage.vue) · [沉浸式编辑器](./src/views/SkillEditor.vue) · [文件树与按需加载的 CodeMirror 6](./src/skills/) · [浏览器测试](./test/skills.spec.ts)
- [测试配置](./playwright.config.ts) · [开发代理](./vite.config.ts) · [构建与测试脚本](./package.json)
