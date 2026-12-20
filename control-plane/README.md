# Control Plane

Control Plane 由独立启动的 [Vue 工作台](./frontend/README.md)和常驻的 [Go 后端](./backend/README.md)组成。工作台通过 REST 和 SSE 管理数据集与采集任务、监控执行、查询和导出入库记录。[概览仪表盘](./frontend/pages.md#7-概览仪表盘)汇总队列、采集产出、执行成功率、模型用量与估算费用，可从实时指标进入执行记录，从定时计划打开任务详情。

[运行指南](../docs/operations.md) · [页面与交互](./frontend/pages.md) · [项目结构](./project-structure.md) · [数据定义](./data-model.md) · [开发与验收进度](./progress.md)

## 1. 技术栈

| 用途 | 选型 |
| --- | --- |
| 前端 | Vue 3、TypeScript、Vite、Tailwind CSS、shadcn-vue、Vue Router、Pinia |
| 后端与接口 | Go、Gin、REST API、SSE |
| 数据库与持久队列 | PostgreSQL、JSONB，使用 `pgx` 连接数据库 |
| SQL 与数据库迁移 | `sqlc`、`goose` |
| 定时触发 | `robfig/cron` |
| 容器管理 | Docker Engine API、Docker 官方 Go SDK |
| 配置与日志 | YAML、环境变量、Go `slog` |

## 2. 架构设计

Go 后端单实例运行。HTTP 服务、定时触发器和队列调度器共用一个进程，管理一个 Docker Engine，可并发运行多个 Worker 容器。PostgreSQL 的 `task_runs` 同时保存队列和执行历史，Kafka 只传递采集结果。

```mermaid
flowchart LR
    Config[统一 YAML 与凭证引用] --> Launcher[Launcher]
    Launcher -->|标准输入| CP[Go 后端]
    Launcher -->|Kafka 模式下按需启动| Sink[Data Sink]
    Web[Vue 工作台] <-->|REST / SSE| CP
    CP <-->|任务、队列、执行摘要| PG[(PostgreSQL)]
    CP <-->|容器管理、日志、产物| Docker[Docker Engine]
    Docker -->|每个 Run 启动一个容器| Worker[Crawl Worker]
    Worker -->|按需连接| Browser[Browserless]
    Worker --> Model[模型 API]
    Worker -->|kafka| Kafka[Kafka]
    Kafka --> Sink
    Sink -->|整批追加| PG
    Worker -->|local| File[records.jsonl]
    File -->|经 Docker 收集| Archive[本机执行归档]
```

- **[Launcher](../launcher/)** 由根目录 `start.ps1` 或 `start.sh` 调用。它解析[统一配置](../config/config.example.yaml)及[凭证引用](../config/.env.example)，通过标准输入向各服务分别分发所需配置。联合启动时，Kafka 模式等待 Data Sink 报告 `sink.ready` 后启动后端；local 模式只启动后端。
- **Go 后端** 管理业务状态和容器生命周期，向 Worker 注入本次执行所需的模型、浏览器、提交目标配置及所选自定义环境变量。
- **[Crawl Worker](../crawl-worker/README.md)** 执行单次采集，运行 Pi Agent、调用工具、提交记录并报告执行结果。
- **[Data Sink](../data-sink/architecture.md)** 消费 Kafka 消息，每批用一条 SQL 原子追加，每条业务记录占一行，保留重复。`worker.recordSink` 必须显式选择 `kafka` 或 `local`。local 记录只保存在 `records.jsonl`，不会自动入库。执行详情分别展示 Worker 确认数和数据库实际行数，详见[数据流与存储约定](../docs/storage.md)。

## 3. 核心业务模型

| 实体 | 数据表 | 含义 |
| --- | --- | --- |
| Dataset | `datasets` | 数据集即 Schema，定义字段、类型和必填约束。多个任务可引用同一数据集，引用后锁定字段。 |
| Task | `tasks` | 长期保存的采集定义，通过 ID 引用一个 Dataset，指定采集范围、字段获取方式、模型、限制和定时规则。 |
| Run | `task_runs` | 一次执行，保存不可变的任务快照、队列状态、容器关联及最终摘要。每次重新执行都创建新的 Run。 |

例如，两个电商网站可共用一份商品 Schema，分别在 Task 中说明如何获取价格。每天触发时各自创建 Run，后续修改 Task 不影响已入队的快照。字段与约束见[数据定义](./data-model.md)。

## 4. 核心模块

| 模块 | 职责 |
| --- | --- |
| Dataset | 校验字段，管理数据集的创建、修改、查询和删除。 |
| Task | 管理采集配置，校验数据集引用、字段获取方式和定时规则。 |
| Run | 组装任务快照，管理执行状态、实时事件、进度与最终结果。 |
| Scheduler | 触发定时任务，按优先级和可用容量领取 Run，监控容器，核对异常状态并释放资源。 |
| Executor | 封装 Docker 操作，包括创建容器、注入任务、启动、获取日志、停止、取回产物和清理。 |

各模块的文件职责和调用关系见[前后端项目结构](./project-structure.md)。

## 5. 任务执行流程

1. **触发**：工作台和直接调用执行或重跑接口均创建 `manual` 执行。全局 Cron 开启后，调度器每分钟检查数据库中的有效计划，按需创建 `scheduled` 执行。任务接口按查询时刻计算 `nextRunAt`。
2. **入队**：平台读取 Task 和关联的 Dataset，生成完整快照，写入 `task_runs`，状态为 `queued`。手动调用此时即可获得 `runId`。
3. **调度**：检查 Worker 全局并发容量（浏览器和模型分项并发暂缓），按优先级和入队时间领取 Run，在数据库事务内将状态更新为 `starting`。
4. **启动**：领取事务提交后，解析运行环境，按快照中的名称打包最新 Skill。创建容器并注入环境变量，复制 `task.json` 和所选资源，再保存 `container_id`。复查取消状态后启动容器，收到匹配的 `run.start` 后进入 `running`。
5. **监控**：平台从 Docker 日志流读取事件，在内存中汇总进度，经 SSE 推送给前端。平台重启时，按 `runId` 标签核对活动容器并恢复监控。
6. **结束**：容器退出后收集产物，结合 Worker 摘要、退出情况和取消状态确定终态。确认归档和数据库结果均已保存后清理容器；收集失败时保留容器供检查。

## 6. 与 Crawl Worker 的交互

| 交互 | 约定 |
| --- | --- |
| 任务下发 | 平台分配 `taskId`、`runId`、`createdAt`，在容器启动前将完整的 [Worker 任务文件](../crawl-worker/src/task.ts) 写入 `/input/task.json`。 |
| 运行配置 | 通过容器环境提供模型、Browserless、提交目标配置及[按任务选择的环境变量](../docs/operations.md#worker-自定义环境变量)。凭证不得写入任务快照或普通日志。浏览器任务设置 `CRAWL_CDP_ENDPOINT`。 |
| 工具与技能 | 默认启用 Code Mode 和 `submit_records`，按浏览器配置启用 Playwright MCP，默认不加载 Skill。通过[工作台 Skills](./frontend/pages.md#8-skills-管理与编辑)或[后端 API](./backend/README.md#skill-管理)维护本地文件并在 Task 的执行配置中选择候选，Pi 按需读取，不自动授权 Tool。详见 [Skill 技术设计](./skill-tdd.md)。 |
| 实时事件 | Worker 经 stdout 发送 JSONL。平台按 `runId` 处理事件，保存脱敏的 `events.jsonl`，不逐条写入 PostgreSQL。 |
| 取消与异常 | 排队任务可直接取消。已启动任务通过 Docker 发送停止信号，等待 Worker 清理资源。容器异常退出且没有执行摘要时，平台记录脱敏后的失败原因。 |
| 执行产物 | 从 `/app/runs` 收集 `result.json`、`session.jsonl` 等产物，按 `runs/{runId}/` 归档。通过校验的摘要合并到 `task_runs.result`，平台可因超时、OOM 或取消修正终态。会话文件按敏感数据保护。 |
