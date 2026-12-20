# 数据流与存储

[文档导航](./README.md) · [系统架构](./architecture.md) · [运行指南](./operations.md)

**工作台的「数据查看」只读取 PostgreSQL 中的 `dataset_records`。** 一次执行可以有很多批，每批可以有很多条记录。`local` 模式只保存文件；`kafka` 模式由 Data Sink 异步写入数据库。两种模式都能产生成功的执行摘要。

## 1. 数据归谁管理

| 数据 | 写入方 | 读取方与用途 |
| --- | --- | --- |
| `datasets` | Control Plane | 数据集定义一条记录的 JSON Schema，供任务编辑、校验和结果展示使用 |
| `tasks` | Control Plane | 每项任务引用一个当前数据集，保存采集指令、参数、字段获取方式、模型选择、限制和定时计划 |
| `task_runs` | Control Plane | 每次执行一行；同时承担持久队列和历史记录，保存不可变的业务快照、可变状态、容器关联和摘要 |
| Kafka 结果 Topic | Worker 生产，Data Sink 消费 | 传递已校验的记录批次；消费进度由 Kafka 消费者组维护 |
| `dataset_records` | Data Sink 追加 | Control Plane 按 Run 或数据集查询、统计与导出。所有数据集共用一张表 |
| `control-plane/skills/` | Control Plane 管理，服务器管理员也可直接维护 | 用户的 Skill 原文件，独立备份。数据库只存候选名称，不保留版本包 |
| 运行归档 | Worker 生成产物，Control Plane 收集并归档事件 | 执行详情与排障；本地模式的业务记录也保存在这里 |

```mermaid
erDiagram
    datasets ||--o{ tasks : "当前绑定 dataset_id"
    tasks ||--o{ task_runs : "历次执行 task_id"
    task_runs ||--o{ dataset_records : "原始记录 run_id"
```

图中是数据库外键。**查询历史记录时只沿外键回到 Run，再读快照中的数据集 ID。** 例如任务今天从数据集 A 改绑到 B，昨天的记录仍属于 A。

Control Plane 维护[数据库迁移](../control-plane/backend/migrations/)。Data Sink 不建表，只需要目标库、Schema 和原始表的相应权限。Worker 无需 PostgreSQL 凭证。

## 2. 入队快照和运行环境

[入队逻辑](../control-plane/backend/internal/run/run.go)把 Task 与当时的 Dataset 合并为[执行快照](../control-plane/backend/internal/run/snapshot.go)。平台在启动容器前将任务写入 `/input/task.json`。快照固定 Skill 名称列表；装配时从本地目录读取最新文件，经 Docker API 传入容器的 `/app/skills/`。宿主机稍后的修改不影响容器内副本。模型读取过的内容可能出现在会话归档中，Skill 不应包含凭证。

| 在哪里确定 | 内容 | 何时变化 |
| --- | --- | --- |
| `task_runs.task_snapshot` | `metadata` 中的 `taskId`、`runId`、`createdAt`，采集指令、参数、输出定义、浏览器选项、工具、Skill 和自定义环境变量名称、思考深度与限制 | 入队时固定。修改 Task 不追溯更新已有 Run |
| `task_runs.result` | 入队时先记录非敏感的模型 ID；收尾时合并执行结果 | 由平台更新，保留该次执行的模型选择 |
| Docker 容器环境 | 选定模型的地址和凭证、按需提供的 CDP 地址、提交模式与 Kafka 参数、[所选环境变量](./operations.md#worker-自定义环境变量)的实际值 | 下发时按[当前运行配置](../control-plane/backend/internal/config.go)解析，不写入业务快照 |

因此，修改提交模式后，**尚未创建容器的排队任务**可能使用新模式。判断某次实际使用的模式，查看该 Run 的 `run.start` 或 `result.json` 中的 `sink`。

### 数据集和字段约定

- Dataset 使用独立 ID，不维护版本。`datasets.json_schema` 使用有界的 Draft-07 子集，根为对象，支持嵌套对象和数组。`title` 和 `x-order` 是展示注解，生成 Worker 输入时递归移除，名为 `title` 的业务属性仍保留。
- Task 的字段获取说明来自数据集字段描述和任务覆盖值。下发的 `output` 包含 `datasetId`、`recordDescription`、`jsonSchema` 和 `acquisition`。路径如 `reviews[].rating`，父级可覆盖后代，子级可补充。每个叶子都需有有效说明。
- 有任务引用（含软删除）或历史 Run 时，结构、字段描述、约束和顺序锁定。可改数据集名称、记录描述和字段显示名。改变业务结构时复制为新数据集。`taskCount` 只统计当前未删除任务，不能据此判断是否锁定。
- [003](../control-plane/backend/migrations/003_flatten_datasets.sql) 将旧版本映射为独立数据集；[004](../control-plane/backend/migrations/004_dataset_json_schema.sql) 将旧字段数组转为 JSON Schema。历史快照和原始行保留。旧排队任务只转换下发副本，Worker 兼容旧 `output.fields`。详见[数据模型](../control-plane/data-model.md)。

## 3. 从提交工具到目标存储

Agent 调用 `await tools.submit_records({sourceURL, records})`。平台元数据由 Worker 从快照补入，提交目标由运行环境决定。

[提交工具](../crawl-worker/src/records.ts)串行处理配额和确认。每批 1–100 条，来源须为无用户名和密码的 HTTP(S) 地址；配置 `allowedHosts` 后还要满足主机限制。Ajv 按本次执行的 Schema 校验每条记录，任一不合格就整批拒绝。`maxRecords` 为已确认总条数上限，包含重复；设为 `0` 也仍有单批上限。

| | [local](../crawl-worker/src/sinks.ts) | [kafka](../crawl-worker/src/kafka.ts) |
| --- | --- | --- |
| 写入单位 | 每条一行 JSON，批量追加到 `records.jsonl` | 每批一条 UTF-8 JSON 消息，值最大 1,000,000 字节 |
| 业务内容 | 每行的 `data` 为单个对象，另含任务元数据、`datasetId`、`sourceURL`、`submittedAt` | 消息键为 `runId`，值中的 `records[]` 直接存放业务对象 |
| 成功确认 | 文件追加并刷新成功 | KafkaJS `acks: -1` 收到同步副本确认 |
| 查看位置 | 执行详情 → 产物 | Data Sink 写入后，在执行详情 → 数据及 `/data` 查看 |

目标确认后工具返回 `{count, total, submittedAt}`，分别表示本批条数、累计确认条数和本批提交时间。发送失败不自动改写本地文件。Kafka 确认超时时实际接收状态可能未知，直接重发可能产生重复。

### Kafka v2 示例

以下消息包含两条商品记录。第一条的 `reviews` 是业务数组，入库后仍属于这一条商品。另有[包含重复记录的真实格式测试样例](../data-sink/test/testdata/worker-v2.json)。

```json
{
  "version": 2,
  "metadata": {
    "taskId": "01940000-0000-7000-8000-000000000001",
    "runId": "01940000-0000-7000-8000-000000000002",
    "createdAt": "2026-12-17T02:00:00Z"
  },
  "datasetId": "01940000-0000-7000-8000-000000000003",
  "submittedAt": "2026-12-17T02:00:12Z",
  "sourceURL": "https://example.org/products",
  "records": [
    {"sku": "A1", "reviews": [{"rating": 5}, {"rating": 4}]},
    {"sku": "B2", "reviews": []}
  ]
}
```

## 4. 一条消息怎样变成两行

[消息解析器](../data-sink/internal/message.go)检查 v2 协议、长度、UTF-8、非零 Run UUID、带时区的提交时间和对象数组。它不再次校验业务 Schema，也不查询任务或数据集。写入器通过[一条参数化 INSERT](../data-sink/queries/records.sql) 展开数组，整批原子追加至[原始表](../control-plane/backend/migrations/002_dataset_records.sql)。上例写入两行，同一批共享 Run ID 和时间。

| `dataset_records` 列 | 来源 | 含义 |
| --- | --- | --- |
| `run_id UUID` | `metadata.runId` | 外键指向 `task_runs.id`，不依赖 Kafka 消息键确定归属 |
| `data JSONB` | `records[i]` | 一个完整业务对象，不增加外层 `data` 包装 |
| `submitted_at TIMESTAMPTZ` | `submittedAt` | Worker 提交时间，区别于 Run 创建时间和数据库写入时间 |

表只有这三列和 `run_id` 普通索引，无主键、唯一约束、批内序号或事件 ID。消息中的 `sourceURL`、`datasetId` 不单独入表。相同记录可重复出现，系统不覆盖旧行，也不维护去重集合。

### 写入确认、位点与重放

[消费循环](../data-sink/internal/consumer.go)允许分区间并发，同分区串行。只提交从该分区开始连续处理成功的消息的下一位点。

| 处理结果 | 行为 |
| --- | --- |
| 数据库写入成功 | 允许提交该消息的下一位点 |
| 临时数据库错误 | 停止该分区后续处理，回退读取位置，按配置退避重试 |
| 协议错误、非法数据、Run 外键缺失 | 配置了死信 Topic 时转发整条原始消息，确认后可推进源位点；未配置或未获确认时保留位点重试 |
| 数据库已写入，位点提交未确认 | 重试提交；进程中断或重试失败可能重放，重复入库 |

这是**至少一次传递**。位点推进可能来自死信隔离；入库行数也可能包含重放。两者都不能单独证明业务数据完整。更多细节见[异常分类](../data-sink/internal/handler.go)和[消费恢复示例](../data-sink/architecture.md)。

## 5. 工作台如何查询

- [按 Run 查询](../control-plane/backend/queries/run.sql)：`GET /api/runs/:id/records`，使用 `run_id` 过滤，按提交时间、JSONB 内容升序展示。返回 `{total, items:[{data, submittedAt}]}`。`total` 为实际入库行数。
- [按数据集查询](../control-plane/backend/queries/data.sql)：`GET /api/datasets/:id/records`，先通过 `run_id` 关联 `task_runs`，再用 `run_dataset_id(task_snapshot)` 解析当次归属。按提交时间倒序、Run ID 倒序、JSONB 内容升序排列。任务改名、改绑或软删除不改变历史归属。
- 两种查询都保留重复和失败、取消、超时前已写入的记录。同批的原始提交顺序不可恢复。持续写入时，分页和总数可能短暂变化。
- `/data` 支持任务、执行、提交时间和业务字段关键词筛选。任务与执行仅用于筛选，不增加来源系统列。[流式导出](../control-plane/backend/internal/api/export.go)支持 CSV、JSONL；对象和数组在 CSV 中写成单元格 JSON 文本，JSONL 保留层级和数字精度。

## 6. 运行归档与文件

容器内产物位于 `/app/runs/`，平台收集至 `<controlPlane.runsDir>/<runId>/`。默认路径为 `control-plane/backend/runs/<runId>/`。归档可能因启动失败或强制退出而不完整。

| 文件 | 用途 |
| --- | --- |
| `task.json`、`result.json` | Worker 实际输入和执行摘要，后者含 `status`、`sink`、`records`、`batches`、`usage` 和 `cost` |
| `events.jsonl` | 平台归档的脱敏执行事件，用于详情页历史与 SSE 续读 |
| `session.jsonl` | Pi 原生会话，可能含网页内容和工具参数。归档后 API 分页提取用户指令、助手可见回复、工具调用与返回文本，不提供原始文件 |
| `records.jsonl` | 仅 local 模式，平台不会自动导入数据库 |
| `artifacts/` | 启用附件工具时保存的本地文本附件；当前未接入 MinIO |
| `.collected` | 平台记录产物收集和退出信息，用于重启恢复 |

任务参数、来源 URL、会话和业务数据均可能敏感。不要将这些文件或含凭证的配置直接附到问题报告中。
