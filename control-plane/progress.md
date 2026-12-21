# Control Plane 开发进度

P0 基本采集和 P1-01 至 P1-04 已实现。工作台已提供概览仪表盘及五个业务模块。数据库仍为迁移 **004**。支持 Skill 和自定义环境变量名称数组的 Worker 目标镜像为 **`crawl-worker:0.7.0`**，尚未构建或部署。实际数据库版本需单独核对。

[总体设计](./README.md) · [项目结构](./project-structure.md) · [数据定义](./data-model.md) · [后端运行约定](./backend/README.md) · [前端页面](./frontend/pages.md)

## 已实现

### 后端与数据存储

| 阶段 | 当前能力 |
| --- | --- |
| P0-01 基础工程 | Go、Gin、pgx、sqlc、显式 goose 迁移和健康检查。默认开启[单管理员 Session 认证](./backend/internal/api/auth.go)，仅允许回环监听，保留跨站写入保护。 |
| P0-02 Docker Executor | 镜像检查、容器创建、资源限制、任务注入、日志、等待、停止、产物回收与清理。 |
| P0-03 Dataset 与 Task | 数据集定义、任务管理、引用锁、字段获取方式与校验。支持列表筛选、最近执行和任务配置选项。 |
| P0-04 Run | UUIDv7、不可变快照、固定模型 ID、手动入队、执行列表与结果查询。 |
| P0-05 Scheduler | PostgreSQL 优先级队列、原子领取、全局并发、终态校验、归档与回收。 |
| P1-01 监控 | 读取 Docker Logs，汇总进度、归档事件、SSE 续读、会话消息提取和产物下载。 |
| P1-02 执行控制 | 取消、调整排队优先级、按当前 Task 重跑、外层超时与部分产物保留。 |
| P1-03 异常恢复 | 启动及周期核对、按身份接管容器、日志重连、终态恢复与清理。 |
| P1-04 定时触发 | 整分钟读取有效计划、统一时区、启停、下一次计划时间、跳过重叠。全局开关默认关闭。 |

- [Data Sink](../data-sink/README.md) 阶段 01–05：独立 Go 服务、依赖检查、Kafka v2 解析、按批原子追加、分区退避、手动提交位点、可选死信和优雅退出。控制端按 Run 或数据集查询原始行，支持组合筛选及 CSV / JSONL 流式导出。
- [迁移 003](./backend/migrations/003_flatten_datasets.sql)：单 ID 数据集、移除业务标识字段、历史快照归属映射。[迁移 004](./backend/migrations/004_dataset_json_schema.sql)：旧字段数组转 JSON Schema，支持递归校验、获取路径、结构锁、嵌套展示与导出。

- [Worker 自定义环境变量](../docs/operations.md#worker-自定义环境变量)：统一配置支持单行明文或完整引用，启动检查所有声明。Task 在执行配置中独立多选，Run 只固定名称，创建容器时按当前配置注入。工作台不接收值，Agent 提示词不增加变量信息。
- [Skill 管理与装配](./skill-tdd.md)：已实现文件管理 API、四项容量配置、Task 候选、删除保护、Docker 分发、Worker 文本读取和读取事件。[工作台](./frontend/pages.md#8-skills-管理与编辑)支持卡片管理、单 ZIP 导入导出、沉浸式单文件编辑、手动保存与冲突保护。Task 可搜索多选并提示异常引用，Run 概况仅展示快照中的候选名称。

### 工作台

| 页面 | 当前能力 |
| --- | --- |
| [概览](./frontend/src/views/OverviewPage.vue)与布局 | 单行实时指标、所选时段汇总、入库与 Token 趋势、模型用量、即将执行。估算费用仅显示合计。支持分区刷新、跨页筛选、折叠侧栏、移动抽屉和主题切换。 |
| [采集任务](./frontend/src/views/TasksPage.vue) | 列表、详情抽屉、结构化编辑、获取说明继承、定时配置、执行与跨页面筛选。 |
| [执行记录](./frontend/src/views/RunsPage.vue) | 列表筛选、自动刷新、执行控制、详情抽屉、事件续读、[时间轴与工具参数](./frontend/src/runs/EventTimeline.vue)、[实时对话预览与归档回放](./frontend/src/runs/RunConversation.vue)、入库数据、快照和下载。 |
| [数据查看](./frontend/src/views/DataPage.vue) | 组合筛选、动态列与偏好、嵌套展开、复制、分页和导出。任务与执行仅用于筛选。 |
| [数据集](./frontend/src/views/DatasetsPage.vue) | 列表、详情与关联任务、树形和源码编辑、复制、JSON 示例推断、锁定和删除确认。 |

### 工作台前置工具

- [WebLoom Scout](../crawler-extension/README.md) 是独立的 Chrome 侧栏扩展。支持跨页面标注、单标签页控制权交接、对话式 Schema 和 Task 建议。通过复制 Schema 与工作台衔接，不接入后端。隔离 Chromium 与模拟模型验证了标注、工具调用、控制交接、清理和复制；原生侧栏、权限提示及真实模型输出待验收。

### 配置与工程整理

- [独立 Launcher](../launcher/) 由 `start.ps1` 和 `start.sh` 共用，支持联合启动、单服务、离线检查和显式迁移。统一 YAML 引用同目录 `.env` 或进程环境中的凭证，通过标准输入向两个服务分别分发。支持独立消费账号和连接池容量。
- 正常启动平台时，统一配置必须显式选择 `worker.recordSink`。模板为 `kafka`；`local` 仅保存本地记录。省略提交配置时默认 local 的规则仅适用于直接运行独立后端。详见[运行指南](../docs/operations.md)。
- 旧本机配置已归档，统一模板集中在 `config/`。已整理生成产物、历史文档和 Git 忽略规则，项目开发约定集中在根目录 [AGENTS.md](../AGENTS.md)。

## 已有验证记录

以下记录按验证环境和当时版本归类，不代表新版服务已在真实环境完成全部验收。

### 自动化与隔离验证

- Go 测试、竞态检测、vet、sqlc 生成和检查已通过。HTTP、调度和数据查询使用数据库替身；消费端使用数据库替身和 Kafka `kfake`。覆盖事件去重、序号缺失、截断恢复、脱敏、SSE 多订阅与续读、取消、定时、Docker 失联、超时和 OOM。
- [前端模拟 API 测试](./frontend/test/)：本机无头 Chrome 通过 55 项，登录与会话 4（含缺少 Web Crypto 时禁止提交）、导航动效 3、概览 5、执行记录 13、数据查看 4、数据集 7、采集任务 8、[Skills 与任务装配](./frontend/test/skills.spec.ts) 11（含环境变量 2 项）。覆盖三类[详情抽屉](./frontend/src/components/DetailDrawer.vue)的滑入滑出、遮罩渐变和任务历史返回，以及[执行数据表](./frontend/src/runs/RunRecords.vue)的双向滚动翻页、跳页、失败重试和历史记录展示。任务接口另有[后端替身测试](./backend/test/task_list_test.go)。
- 概览接口使用 pgx 替身验证日期、夏令时、用量缺失和调度排序；使用临时内存 PGlite 与虚构数据执行生成的 SQL，核对时间边界、重复行、旧版 Token 字段、模型汇总和费用不重复累计。模拟样例为 13 行、2,000 Token、成功率 33.33%、已知费用 0.017 美元，另有 1 次费用未知。
- 迁移 003 阶段使用 `crawl-worker:0.5.0` 在隔离 Docker 网络验证新建与接管、事件、1 批 1 条、按 `datasetId` 关联的本地记录、归档和清理。
- 迁移 004 阶段已在本机构建 `crawl-worker:0.6.0`。Worker 模拟采集、隔离容器新建与接管、旧输入兼容及 `reviews` 对象数组提交通过。
- [管理员认证](../docs/operations.md#管理员登录)：虚构凭证验证 Launcher 只分发 SHA-256 摘要的 bcrypt 哈希、缺失密码拒绝启动、独立配置；Go HTTP 测试覆盖旧明文请求拒绝、摘要校验、登录限流、跨站写入、Cookie、业务 API、导出、下载、退出与活动 SSE 到期断开。另用本机无头 Chrome 访问隔离的 Go 测试路由，验证包含中文、特殊字符与首尾空格的测试密码经 Web Crypto 计算摘要后登录、真实 Cookie 刷新保持、退出后业务接口恢复 401（列表为模拟数据，无外部服务）。
- 统一配置的凭证分发、独立消费账号、子进程隔离和退出行为已通过模拟配置与测试进程验证。Windows 和 Git Bash 已验证模板检查；WSL 使用交叉编译程序验证 Shell 流程，未覆盖原生 Linux Go 编译或 macOS 实机运行。

- 自定义环境变量：Launcher 与后端测试、竞态检查和 `vet` 通过。用临时配置和虚构凭证运行统一入口 `-Check`，验证正常配置通过、空引用拒绝且诊断不含值；用数据库替身验证名称校验、快照、配置轮换和装配参数。Worker 类型检查、34 项测试及 20 条商品模拟演示通过；本地 Pi、模拟模型和测试 Tool 验证工具内部读取、模型请求不含变量信息。前端和 Worker 同时测试时各有一项失败，分开重跑两套全量测试均通过。
- Skill 后端专项测试使用临时目录、pgx 替身及本机 Docker HTTP 模拟服务；覆盖全量列表、文件操作、冲突、链接、ZIP、并发引用保护、排队后更新、传输顺序与失败清理。前端接入后 Go 测试、竞态检查和 `vet` 通过。另用无头 Chrome、前端构建产物和临时 `httptest` 服务验证真实 Go 文件 API：新建、保存中文文件、导出 ZIP、删除、重新导入并检查文件字节。该检查使用临时目录和数据库替身。Worker 类型检查和 33 项测试通过，真实 Pi 配合模拟模型验证候选隔离与脚本源码按需读取，模拟演示核对 20 条商品。`test/` 仍被现有 Git 规则忽略。

### 历史真实联调

- P0：用户通过 [local 验收脚本](./backend/test/laptops-e2e.ps1) 跑通 HTTP → PostgreSQL → Docker Worker → DeepSeek / Browserless，`completed`、5 轮、1 批 3 条，本地 JSONL。
- Data Sink 阶段：用户已完成 002 迁移，三字段表读写通过。`crawl-worker:0.4.0` 支持 Kafka 回环地址映射。模拟模型配合真实 Docker、Kafka、本机 Go Data Sink 和 PostgreSQL 写入 1 批 100 行，含 99 个不同 SKU；同组重启后位点和行数不变。`data-sink:0.1.0` 镜像仅做过构建和离线检查。
- 真实网页联调：官方 `deepseek-flash`、Browserless、Docker Worker、Kafka 和本机 Go Data Sink 采集并写入 3 件不同笔记本商品，按 Run 核对内容和提交时间，同组重启后仍为 3 行。该次平面数据联调早于 003、004 和新版联调入口。

## 待专项验收

- 自定义环境变量：真实 Docker 容器按 Task 注入、配置变更后的排队任务及运行中容器接管待验收。
- Skill：实际 PostgreSQL 引用查询、新镜像构建、真实 Docker（含远程）分发及重启接管、真实采集与读取记录。

真实依赖、写库、迁移及模型调用均需另行授权。[新版 Kafka 联调入口](../data-sink/test/kafka-e2e.ps1) 默认预检也会连接真实依赖。

- [ ] **管理员登录**：真实部署的 HTTPS 代理、Cookie 转发和重启失效尚待验收。需同步升级 Launcher、后端和前端，保留原 `ADMIN_PASSWORD`，详见[运行指南](../docs/operations.md#管理员登录)。
- [ ] **数据库升级**：在隔离数据库验证空库升级、旧定义转换、异常中止及备份恢复。实际升级前由用户核对版本、停服、确认无在途 Worker 和写入、完整备份，按[升级说明](./backend/README.md#从-002-或-003-升级至-004)显式执行缺少的迁移。
- [ ] **数据集与历史归属**：核对迁移前后的数量、ID、字段顺序、显示名、描述和约束，验证任务关联、历史快照、原始记录归属以及并发绑定、结构修改和删除的互斥行为。
- [ ] **嵌套数据全流程**：使用[嵌套商品样例](./data-model.md#嵌套数据示例)验证新版 Kafka 预检及 Control Plane → Worker → Kafka → Data Sink → PostgreSQL → 数据查看与导出。核对多条评价仍属于同一行，重复记录和嵌套值保留。
- [ ] **调度与监控**：真实 PostgreSQL 队列优先级、并发事务、取消与终态竞争、服务重启接管、Cron 触发及 SSE 联调。重建 Worker 镜像后核对嵌套工具参数、实时与历史时间轴及旧事件兼容。核对真实对话的初始用户指令、工具返回与预览切换。
- [ ] **列表与查询**：在真实 PostgreSQL 核对组合筛选、软删除、分页计数、多次执行和同创建时间排序；验证任务保存及执行、定时、跨页面筛选、按 Run 和数据集查询与导出。
- [ ] **概览仪表盘**：在真实 PostgreSQL 对照明细和统计，核对定时计划、时区及延迟入库。评估实时轮询和 7、30、90 天查询的执行计划与耗时，再决定是否需要时间索引。此次未新增迁移。

## 后续规划

- MinIO 存储。
- P1-05：浏览器或模型分项并发限制。当前只使用 `controlPlane.scheduler.maxConcurrency`。
- P1-06：任务导入导出、系统资源管理接口、历史产物保留策略。
- AI 辅助创建、模板、Tool 管理及多节点调度暂缓。
