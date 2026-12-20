# Control Plane 项目结构

[Vue 工作台](./frontend/README.md)与 [Go 后端](./backend/README.md)独立构建、独立运行，通过 REST 和 SSE 通信。根目录的 [Launcher](../launcher/) 负责后端和 Data Sink 的启动与配置分发，前端开发服务器另行启动。业务边界见[总体设计](./README.md)，表结构与快照见[数据定义](./data-model.md)。

## 目录导航

```text
control-plane/
├── README.md                 架构、运行模式与业务模型
├── project-structure.md      代码入口和调用关系
├── data-model.md             数据表、Schema、快照与状态写入
├── progress.md               开发状态、验收记录和待办
├── skill-tdd.md              Skill 文件管理、装配与验收条件
├── skills/                   服务启动时创建的资源库，Git 忽略
├── frontend/                 Vue 工作台
│   ├── src/                  视图、组件、路由和业务逻辑
│   ├── public/               静态资源
│   ├── example/              视觉参考
│   ├── test/                 Playwright 模拟 API 测试
│   ├── pages.md              页面与交互设计
│   └── README.md             开发、构建与验证
└── backend/                  Go 后端
    ├── cmd/server/           HTTP 服务和显式迁移入口
    ├── internal/             业务模块、配置和数据库访问
    ├── migrations/           goose 迁移及嵌入入口
    ├── queries/              sqlc 查询源文件
    ├── test/                 Go 测试、联调脚本及 testdata 样例
    └── README.md             启动、API、运行约定与验证
```

## 前端代码入口

[main.ts](./frontend/src/main.ts) 注册路由和 Pinia，结合[会话状态](./frontend/src/stores/auth.ts)控制[登录页](./frontend/src/views/LoginPage.vue)与工作台之间的跳转，[navigation.ts](./frontend/src/navigation.ts) 定义一级导航。[App.vue](./frontend/src/App.vue) 维护布局、抽屉导航和主题切换，[workspace.ts](./frontend/src/stores/workspace.ts) 保存工作台偏好。通用组件位于 [components/](./frontend/src/components/)，API 请求经 [lib/api.ts](./frontend/src/lib/api.ts) 发送，开发代理见 [vite.config.ts](./frontend/vite.config.ts)。

| 功能 | 视图 | 主要逻辑与组件 |
| --- | --- | --- |
| 概览 | [OverviewPage.vue](./frontend/src/views/OverviewPage.vue) | [刷新与图表](./frontend/src/overview/)调用[概览 API](./backend/internal/api/overview.go)，读取[聚合结果](./backend/queries/overview.sql)及下一次定时计划 |
| Skills | [SkillsPage.vue](./frontend/src/views/SkillsPage.vue)、[SkillEditor.vue](./frontend/src/views/SkillEditor.vue) | [skills/](./frontend/src/skills/)：目录请求、卡片与标签、文件树、CodeMirror 6、保存冲突和任务候选多选 |
| 采集任务 | [TasksPage.vue](./frontend/src/views/TasksPage.vue)、[TaskEditor.vue](./frontend/src/views/TaskEditor.vue) | [tasks/](./frontend/src/tasks/)：任务详情、编辑状态、获取说明继承、定时与确认操作 |
| 执行记录 | [RunsPage.vue](./frontend/src/views/RunsPage.vue) | [runs/](./frontend/src/runs/)：列表轮询、详情抽屉、SSE 续读、执行控制和产物 |
| 数据查看 | [DataPage.vue](./frontend/src/views/DataPage.vue) | [data/](./frontend/src/data/)：数据集选择、筛选、列偏好、嵌套展示和导出 |
| 数据集 | [DatasetsPage.vue](./frontend/src/views/DatasetsPage.vue)、[DatasetEditor.vue](./frontend/src/views/DatasetEditor.vue) | [datasets/](./frontend/src/datasets/)：详情、树形字段、源码编辑和示例推断 |

[页面与交互设计](./frontend/pages.md)说明用户操作路径。前端测试配置见 [playwright.config.ts](./frontend/playwright.config.ts)，用例按页面放在 [test/](./frontend/test/)。

## 后端代码入口

[cmd/server/main.go](./backend/cmd/server/main.go) 解析启动参数，区分离线检查、迁移和正常服务。正常启动检查数据库结构及 Docker，启动 HTTP 服务、队列调度器和可选 Cron。

| 模块 | 职责与定位 |
| --- | --- |
| [config.go](./backend/internal/config.go)、[db.go](./backend/internal/db.go) | 受管标准输入和独立 YAML、配置校验、Worker 环境、pgx 连接池、结构检查与显式迁移 |
| [api/](./backend/internal/api/) | `router.go` 注册路由、健康检查和跨站写入保护；`auth.go` 处理登录、内存 Session 和业务接口认证；`dataset.go`、`task.go`、`run.go` 管理业务对象；`monitor.go`、`sse.go` 处理监控与下载；`data.go`、`export.go` 处理数据查看与导出 |
| [dataset/](./backend/internal/dataset/) | 数据集读写和引用保护；`schema.go` 校验 Draft-07 子集、获取路径并剔除展示属性 |
| [skill/](./backend/internal/skill/) | [文件 API](./backend/internal/api/skill.go)、受限目录读写、冲突检测、发现校验、ZIP 导入导出、候选检查与 TAR 装配。资源根固定为 `control-plane/skills/` |
| [task/](./backend/internal/task/) | 校验任务定义、模型、入口、执行限制和 Cron，计算下一次计划时间 |
| [run/](./backend/internal/run/) | `run.go` 入队、解析模型和校验终态；`snapshot.go` 组装任务输入；`events.go` 处理事件、脱敏、归档和进度恢复 |
| [scheduler/](./backend/internal/scheduler/) | `scheduler.go` 控制并发、领取、启动与保存终态；`monitor.go` 监听、取消、超时与回收；`reconcile.go` 接管与恢复；`cron.go` 定时触发 |
| [executor/docker.go](./backend/internal/executor/docker.go) | Docker SDK、容器操作、任务注入、日志读取及安全提取产物 |
| [store/](./backend/internal/store/) | `db.go`、`models.go`、`*.sql.go` 由 sqlc 生成；`dataset_lock.go`、`dispatch.go`、`records.go`、`errors.go` 分别处理事务锁、领取结果转换、流式查询和业务错误 |

数据库演进见 [migrations/](./backend/migrations/)。SQL 修改从 [queries/](./backend/queries/) 和 [sqlc.yaml](./backend/sqlc.yaml) 入手，重新生成并检查代码，不直接修改生成文件。

## 关键调用流程

### 保存定义与创建执行

1. 任务编辑器从 `GET /api/task-options` 获取模型、环境变量名称和描述、调度选项，按数据集生成获取说明。后端在保存任务、修改或删除数据集时通过 [WithDatasetLock](./backend/internal/store/dataset_lock.go) 锁定目标数据集行。
2. 手动执行、终态重跑调用 `run.Create`；定时触发调用 `run.Schedule`。两者均读取当前任务、数据集和模型配置，校验后生成[不可变快照](./backend/internal/run/snapshot.go)。
3. [Enqueue](./backend/queries/run.sql) 再次检查任务修改时间，定时执行还检查启用状态和未结束的 Run。写入 `queued` 后，执行和重跑接口返回 HTTP 202。

### 领取、监控与恢复

1. 调度器在有可用并发名额时调用手写的 [ClaimNext](./backend/internal/store/dispatch.go)，由 sqlc 生成的 `ClaimNextForDispatch` 执行[领取 SQL](./backend/queries/run.sql)。单条 SQL 锁定队列项并改为 `starting`，仅对旧快照的下发副本转换数据集标识。
2. Docker 创建容器时注入环境变量，随后复制 `/input/task.json` 和可选的 `/app/skills/` 目录。调度器保存容器 ID、复查取消状态，再启动容器。匹配的 `run.start` 事件触发 `running` 状态更新。
3. 监控器读取 Docker stdout，按序号过滤并归档事件。[SSE 接口](./backend/internal/api/sse.go) 从归档回放数据；[执行详情](./frontend/src/runs/useRunDetail.ts) 使用 `Last-Event-ID` 续读。
4. 容器退出后收集产物，写入 `<runsDir>/<runId>/` 和 `.collected` 标记，核对摘要和退出信息。确认终态写入后清理容器。启动及周期核对时，[恢复逻辑](./backend/internal/scheduler/reconcile.go) 接管已有容器或从归档恢复结果，不重放已执行的网页操作。

### 记录查询与导出

Kafka 模式由独立的 [Data Sink](../data-sink/architecture.md) 写入 `dataset_records`。执行详情通过 [run.sql](./backend/queries/run.sql) 查单次执行；数据查看及导出通过 [data.sql](./backend/queries/data.sql) 按历史快照确定数据集归属。local 模式的 `records.jsonl` 通过产物接口下载。

## 后端测试与联调

- [test/](./backend/test/) 集中存放 Go 测试；[testdata/](./backend/test/testdata/) 存放独立配置和模拟模型。配置与凭证见 [config_test.go](./backend/test/config_test.go)、[dotenv_test.go](./backend/test/dotenv_test.go)。
- 列表与查询见 [task_list_test.go](./backend/test/task_list_test.go)、[run_list_test.go](./backend/test/run_list_test.go)、[dataset_test.go](./backend/test/dataset_test.go)、[data_test.go](./backend/test/data_test.go)。调度与监控见 [scheduler_test.go](./backend/test/scheduler_test.go)、[control_test.go](./backend/test/control_test.go)、[monitor_test.go](./backend/test/monitor_test.go)、[reconcile_test.go](./backend/test/reconcile_test.go)。
- [隔离容器测试](./backend/test/docker_integration_test.go) 需要显式启用 Docker。真实 local 验收使用 [laptops-e2e.ps1](./backend/test/laptops-e2e.ps1)；Kafka 联调涉及 [kafka_live_test.go](./backend/test/kafka_live_test.go) 和 [laptops_kafka_test.go](./backend/test/laptops_kafka_test.go)。[Kafka 联调脚本](../data-sink/test/kafka-e2e.ps1) 默认预检也会连接真实依赖，使用条件见[后端验证说明](./backend/README.md#验证)和 [Data Sink 联调说明](../data-sink/README.md#7-开发顺序与验收)。
