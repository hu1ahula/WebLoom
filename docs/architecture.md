# 系统架构

[文档导航](./README.md) · [数据流与存储](./storage.md) · [运行指南](./operations.md)

当前平台采用**单节点 Docker 调度**。Control Plane 用 PostgreSQL 保存任务和执行状态，按需创建 Worker 容器。需要从工作台查询数据时，Worker 向 Kafka 发送采集结果，由独立的 Data Sink 写入 PostgreSQL。

## 1. 三个项目的职责

| 项目 | 运行方式 | 负责 | 边界 |
| --- | --- | --- | --- |
| [Control Plane](../control-plane/README.md) | Vue 3 工作台独立提供页面；一个 Go 后端常驻 | 管理数据集和任务，创建 Run，调度容器，汇总事件与费用，归档产物，查询和导出数据 | 不执行 Pi 对话，不消费 Kafka 结果消息 |
| [Crawl Worker](../crawl-worker/README.md) | 平台为每个进入执行阶段的 Run 创建一个 Docker 容器，完成后退出 | 按快照执行采集，校验业务记录，提交批次，输出事件与摘要 | 不轮询队列，不访问平台数据库，不决定数据归属 |
| [Data Sink](../data-sink/architecture.md) | Kafka 模式下独立 Go 进程常驻，可单独部署 | 消费结果消息，批量追加原始记录，管理消费位点、重试和可选死信 | 不调用平台 API，不读取任务定义或业务 Schema，不更新 Run 状态 |

```mermaid
flowchart TB
    UI["Vue 工作台"] <-->|REST / SSE| CP["Control Plane · Go"]
    CP <-->|"管理任务与队列，查询结果"| PG[(PostgreSQL)]
    CP <-->|"容器操作、日志与归档"| Engine["Docker Engine"]
    Engine -->|"每个 Run 一个容器"| W["Crawl Worker · Node.js"]
    W <-->|"模型请求"| Model["模型 API"]
    W <-->|"按需使用 CDP"| Browser["Browserless · Chrome"]
    W -->|"kafka：每批一条消息"| K["Kafka 结果 Topic"]
    K -->|"消费"| DS["Data Sink · Go"]
    DS -->|"追加 dataset_records"| PG
    DS -.->|"确认消费位点"| K
    W -->|"local：仅写文件"| File["records.jsonl"]
```

图中 `local` 与 `kafka` 为互斥路径。**任务队列在 PostgreSQL 的 `task_runs` 中，Kafka 只传递采集结果。** Data Sink 停止后，运行中的 Worker 仍可能继续向 Kafka 提交消息。停止调度也不会撤回已提交的消息。

### 启动与部署边界

- 根目录 [start.ps1](../start.ps1) 和 [start.sh](../start.sh) 调用同一个[独立 Go 启动器](../launcher/main.go)，读取 `config/config.yaml`，按字段从进程环境或同目录 `.env` 解析凭证，通过标准输入[分别发送必要配置](../launcher/internal/distribute.go)，管理两个独立服务进程。Kafka 模式下先等待 Data Sink 发出 `sink.ready`，再启动 Control Plane；local 模式只启动 Control Plane。启动器不参与任务执行或数据转发。
- 统一启动时，两进程由[同一个启动器管理](../launcher/internal/process.go)。任一进程异常退出，启动器会请求另一个退出。需要互不影响地重启时，分别使用 `-ControlPlane`、`-DataSink` 启动。两种方式都使用各自的数据库连接池。
- [管理员认证](./operations.md#管理员登录)默认开启。浏览器和 Launcher 各自计算管理员密码的 SHA-256 小写十六进制摘要。Launcher 仅向 Control Plane 分发该摘要的 bcrypt 加盐哈希用于验证。登录摘要可重放，部署时须使用 HTTPS。后端使用内存 Session 与 HttpOnly Cookie 统一保护业务 API、SSE、导出和下载。Worker 与 Data Sink 不接收管理员凭证或会话。
- 前端开发服务器、Docker Engine、PostgreSQL、Kafka、模型服务和 Browserless 独立管理。只有平台调度的 Worker 必须使用容器。Data Sink 另有[可选镜像](../data-sink/Dockerfile)。

## 2. 从数据集到一次执行

例如，两个网站分别有一项商品采集任务，共用一份商品数据集。每个任务都能多次执行，数据查看页可以合并展示两个网站的结果，也可以按任务或某次执行筛选。

| 对象 | 回答的问题 | 在哪里查看 |
| --- | --- | --- |
| Dataset | 一条记录有哪些字段、类型和约束？ | `/datasets`，定义 JSON Schema |
| Task | 到哪里采集、怎样取得字段、用什么模型、何时停止或定时执行？ | `/tasks`，编辑当前定义并引用一个 Dataset |
| Run | 这一次使用哪份快照，执行到了哪里，确认提交了多少条？ | `/runs`，查看状态、事件、会话对话流、快照、数据与产物 |
| Record | 哪些业务对象已经写入数据库？ | `/data`，按数据集查询和导出，可筛选 Task 或 Run |

**任务可以编辑，已入队的业务快照保持不变。** 重新执行使用当前任务创建新 Run；暂停定时不取消已有 Run，也不禁止手动执行。任务改绑数据集后，历史数据按当次快照归属。详见[数据模型](../control-plane/data-model.md)。

## 3. 一次采集的时序

下图展示手动执行、Kafka 模式、正常完成的路径。为便于阅读，省略 Docker Engine 的中转调用。

```mermaid
sequenceDiagram
    participant UI as 工作台
    participant CP as Control Plane
    participant PG as PostgreSQL
    participant W as Crawl Worker
    participant K as Kafka
    participant DS as Data Sink
    UI->>CP: POST /api/tasks/:id/run
    CP->>PG: 读取 Task 和 Dataset，写入 queued Run 与快照
    CP-->>UI: HTTP 202，返回 runId
    CP->>PG: 按优先级领取，更新为 starting
    CP->>W: 创建容器，注入任务文件和运行环境，启动
    W-->>CP: run.start，后续事件经 Docker 日志传回
    CP->>PG: 更新为 running
    CP-->>UI: SSE 推送执行事件
    loop 每个通过校验的批次
        W->>K: 发送 v2 消息，键为 runId
        K-->>W: 生产确认
    end
    par 执行收尾
        W-->>CP: 退出，平台收集 result.json 等产物
        CP->>PG: 核对摘要和退出情况，写入终态
    and 异步消费，可在 Worker 运行期间开始
        K-->>DS: 按分区拉取消息
        DS->>PG: 每批一次 INSERT，每条记录一行
        PG-->>DS: 写入成功
        DS->>K: 提交下一读取位点
    end
    UI->>CP: GET /api/runs/:id/records
    CP->>PG: 按 run_id 查询实际入库记录
    CP-->>UI: total 和 items
```

`202` 只表示入队成功。Worker 收到的提交确认、Run 的终态、数据库可查询的行数分别来自三条路径，彼此没有统一的完成时刻。数据可能先于 Run 结束出现，也可能稍后才可见。

## 4. Control Plane 如何调度和恢复

1. **触发与入队**：[手动执行和定时触发](../control-plane/backend/internal/run/run.go)共用入队逻辑，校验当前 Task、Dataset 和运行凭证，生成 `runId` 与[任务快照](../control-plane/backend/internal/run/snapshot.go)。[Cron](../control-plane/backend/internal/scheduler/cron.go) 使用统一时区和五段表达式，每整分钟检查；同一任务已有未结束 Run 时跳过本次定时触发，停机期间不补发。
2. **领取与启动**：[调度器](../control-plane/backend/internal/scheduler/scheduler.go) 按 `controlPlane.scheduler.maxConcurrency` 控制并发。[领取 SQL](../control-plane/backend/queries/run.sql) 按优先级降序、创建时间和 ID 升序，用 `FOR UPDATE SKIP LOCKED` 原子领取。平台先保存容器关联，再请求启动。正常状态为 `queued → starting → running → completed`，失败或超时分别为 `failed`、`timeout`。
3. **监控与归档**：[监控逻辑](../control-plane/backend/internal/scheduler/monitor.go) 从 Docker 日志读取 `run.start` 等事件，经 [SSE](../control-plane/backend/internal/api/sse.go) 推送并归档。退出后收集产物，核对 Run、任务、模型、提交数和退出码。`completed` 要求成功摘要、退出码 0 且确认记录数大于 0，不能证明采集范围已经覆盖。
4. **取消**：排队时可调优先级或直接取消；启动或运行时先进入 `cancelling`，停止容器并收尾，最终为 `cancelled`。已确认提交的批次保留。
5. **重启接管**：[恢复逻辑](../control-plane/backend/internal/scheduler/reconcile.go) 核对数据库、Docker 标签和容器 ID。未关联且确认未启动的 Run 可重新排队；已启动的容器继续监控，已退出的收集或恢复归档。缺少匹配容器且无可用归档时记录失败，不自动重做采集。

## 5. 单个 Worker 内部

```mermaid
flowchart LR
    subgraph Container["一个 crawl-worker 容器"]
        S["Supervisor"] <-->|"Pi RPC"| P["Pi Agent + Code Mode"]
        P <-->|"MCP stdio"| MCP["Playwright MCP（可选）"]
        P --> T["submit_records：校验和提交"]
        S --> A["事件与执行摘要"]
        P --> Session["Pi 原生会话"]
    end
    MCP <-->|CDP| B["Browserless"]
    P <-->|API| L["模型服务"]
    T --> Target["Kafka 或本地 JSONL"]
```

- [CLI](../crawl-worker/src/cli.ts) 读取 `/input/task.json`，为本次执行创建独立目录。[上下文装配](../crawl-worker/src/context.ts) 准备模型、工具与 MCP 配置，[Supervisor](../crawl-worker/src/supervisor.ts) 通过 Pi RPC 管理执行、限制、用量和取消。
- 浏览器任务在容器内按需启动官方 Playwright MCP，通过 CDP 访问外部 Chrome。Pi RPC 和 MCP 都使用标准输入输出通信，不需要额外开放 MCP 端口。无浏览器任务跳过该进程。
- 平台固定下发 `submit_records`，默认 `skills: []`。Task 可通过 API 选择 Skill 名称。Control Plane 在装配时从 `control-plane/skills/` 读取所选目录，将 TAR 通过 Docker API 传入 `/app/skills/`。Pi 仅发现这些候选，按需读取文本，不直接执行自带脚本。独立 CLI 兼容旧版 Skill 和可信工具的版本目录，可使用本机 Chrome。能力范围见 [Worker 说明](../crawl-worker/README.md)。
- [自定义环境变量](./operations.md#worker-自定义环境变量)由 Task 单独选择。平台按快照名称和当前配置向容器注入值，不把变量清单或值加入模型提示词，不通过 Skill 自动授权。
- **恢复边界**：平台可接管仍存在的 Worker 容器。新 Run 不续接旧 Pi 对话、浏览器页面或业务游标，`checkpoint` 当前为 `null`。

## 6. 当前范围

首版使用结构化任务表单、单 Docker Engine 和全局 Worker 并发限制。浏览器与模型分项并发、多节点调度、AI 辅助模板编制、跨运行脚本复用和 MinIO 文件存储均未纳入当前主流程。平台启动不依赖[浏览器扩展](../crawler-extension/design.md)或[旧 JavaScript 原型](./migration.md)。
