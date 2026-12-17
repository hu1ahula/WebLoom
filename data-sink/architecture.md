# Data Sink 当前架构

Data Sink 是独立的 Go 常驻服务，负责把 Kafka 中的采集结果追加到 PostgreSQL。**一条 Kafka 消息对应一次批量写入，每个业务对象单独存一行。** 服务按分区手动提交消费位点，采用至少一次传递，允许重复记录。

## 1. 在平台中的位置

```mermaid
flowchart LR
    CP[Control Plane] -->|创建 Run、下发任务和提交配置| W[Docker Worker]
    CP -->|管理表结构和执行状态| R[(PostgreSQL: task_runs)]
    W -->|local| L[records.jsonl]
    W -->|kafka：每批一条 v2 消息| K[Kafka 结果 Topic]
    K -->|按消费者组读取| S[Data Sink 常驻进程]
    S -->|批量追加| D[(PostgreSQL: dataset_records)]
    D -.->|run_id 外键| R
    S -->|永久错误，可选| Q[Kafka 死信 Topic]
    S -.->|写入或隔离成功后提交位点| K
```

- **Control Plane** 先创建 Run，管理数据库迁移和任务调度。统一入口显式设置 `worker.recordSink`，只有 `kafka` 模式的记录进入 Data Sink。
- **Worker** 负责采集、来源与业务 Schema 校验。Kafka 确认后，Worker 才把该批计入已提交数量。
- **Data Sink** 只需 Kafka 和 PostgreSQL。它不调用 Control Plane API，不读取任务快照、不修改 Run 状态，也不依赖模型、浏览器、Redis 或 Docker。

Run 状态、Worker 已提交数量、数据库实际行数分别反映执行、投递和入库。Run 完成时可能仍有消息待消费；失败、取消或超时的 Run 也可能已有部分数据入库。

## 2. 进程与模块

服务使用独立 [Go Module](./go.mod)，优先以原生可执行程序常驻运行。[Docker 镜像](./Dockerfile)是可选部署方式。以下模块都在同一进程中运行。

| 模块 | 实现与职责 |
| --- | --- |
| [入口](./cmd/server/main.go) · [配置](./internal/config.go) | 解析 YAML 和命令行参数，处理退出信号，通过 `slog` 输出 JSON 日志 |
| [服务生命周期](./internal/service.go) | `Run` 创建客户端；`Serve` 管理启动检查、消费、限时退出和连接释放 |
| [Kafka 客户端](./internal/kafka.go) · [消费循环](./internal/consumer.go) | 使用 franz-go 管理消费者组、分区并发、位点提交、回退和再均衡 |
| [消息处理](./internal/handler.go) · [协议解析](./internal/message.go) | `handle` 调用 `DecodeMessage` 和 `Append`，按处理结果决定确认、重试或转入死信 |
| [数据库连接](./internal/db.go) · [写入器](./internal/writer.go) | 通过 pgxpool 和 sqlc 生成的 [store](./internal/store/) 执行参数化 SQL，核对影响行数 |

**启动顺序：** 加载配置 → 检查数据库连接、写入列及 SELECT/INSERT 权限 → 检查源 Topic 和可选死信 Topic 的分区及 Leader → 订阅并消费。服务不自动建表、迁移或创建 Topic。`-check` 仅检查配置，不连接外部服务。

**退出顺序：** 收到 Ctrl+C 或 SIGTERM 后停止拉取和启动新工作。默认 20 秒退出预算中，前 16 秒用于等待在途处理和位点提交，剩余时间用于关闭客户端。

## 3. 一批记录如何入库

[Worker v2](../crawl-worker/src/records.ts) 用 `runId` 作为 Kafka 消息键。消息值为 UTF-8 JSON，最大 1,000,000 字节，`records` 包含 1–100 个对象。Data Sink 从消息值读取 `version` 和下列三个字段，不依赖消息键判断归属。

| 消息值 | `dataset_records` 列 | 含义 |
| --- | --- | --- |
| `metadata.runId` | `run_id UUID NOT NULL` | 一次执行的标识，外键指向 `task_runs.id` |
| `records[i]` | `data JSONB NOT NULL` | 一个完整业务对象，数据库约束为 JSON 对象 |
| `submittedAt` | `submitted_at TIMESTAMPTZ NOT NULL` | Worker 提交时间，同批共享，不代表数据库写入时间 |

1. 解析器检查版本、非零 UUID、带时区的 RFC3339 时间和对象数组。使用 `json.RawMessage` 保留业务对象，避免中途把大整数转成浮点数。任一元素无效，整批拒绝。
2. 写入器将 Run ID、提交时间和对象数组传给[一条 INSERT 语句](./queries/records.sql)。PostgreSQL 用 `unnest` 展开数组，转换成 JSONB 并原子追加。100 条记录只执行一次 INSERT，语句失败时整批回滚。
3. 写入器核对影响行数，消费循环在本轮处理结束后统一提交各分区已完成的位点。

所有 Dataset 共用[三字段原始表](../control-plane/backend/migrations/002_dataset_records.sql)，只建 `run_id` 普通 B-tree 索引，无主键或唯一约束。Data Sink 不计算事件 ID、不查重、不更新旧行。查询方可通过 `run_dataset_id(task_snapshot)` 获取当次数据集 ID。按执行查询原始记录：

```sql
SELECT data, submitted_at
FROM dataset_records
WHERE run_id = $1;
```

## 4. 并发与故障恢复

每次 `PollRecords` 默认最多取 8 条消息，按分区分组，最多并行处理 4 个分区。**同一分区串行处理，遇到失败即停止该分区后续消息。** 多实例使用相同 `groupId` 分担分区；只有一个分区时，增加实例不会提高该 Topic 的消费并行度。

每轮处理限时 20 秒，单条消息限时 10 秒，位点提交另限 10 秒。消费期间暂缓分区交接，处理完提交与回退后允许再均衡。服务不维护跨批次的历史记录集合。

| 处理结果 | 位点与恢复行为 |
| --- | --- |
| PostgreSQL 写入成功 | 计入该分区从头开始连续处理成功的消息范围 |
| 数据库连接、权限或写入确认异常 | 不跳过失败消息，回退读取位置并暂停对应分区，按 500 毫秒至 30 秒指数退避 |
| 协议错误、SQLSTATE `22` 类数据错误或 `23503` 外键缺失 | 若配置死信 Topic，转发整条原始消息并等待确认。未配置或转发失败时保留位点，重试该分区 |
| 位点提交未确认 | 先只重试提交；超时或消费者组身份失效时，回退本轮读取位置，允许重放 |
| 服务重启或分区重新分配 | 从消费组已提交的位点继续；没有已提交位点时从最早保留的消息开始 |

**示例：** 同一分区读到 offset 40、41、42。40 写入成功，41 写入失败且未隔离，则 42 暂不处理。此时提交的下一读取位置为 **41**，恢复后从 41 继续。其他分区可独立推进。

PostgreSQL 写入和 Kafka 位点提交是两个独立操作。若数据库已提交、位点尚未提交时进程中断，重放可能再次写入同一批。死信确认也能推进位点，因此判断某次 Run 的实际入库量应查询原始表，不能仅看 Kafka 消费进度。

## 5. 验证范围

| 已验证场景 | 结果 |
| --- | --- |
| 模拟模型 → Docker Worker → 真实 Kafka → 本机 Go Data Sink → PostgreSQL | 一批 100 行、99 个不同 SKU，重复记录保留 |
| DeepSeek 官方 API + Browserless 真实网页采集 → 同一结果链路 | 一批 3 件不同笔记本，Kafka 消息与数据库内容、提交时间一致 |
| 两次联调后分别重建同组消费者 | 已提交位点和数据库行数均保持不变 |

故障重试、死信和双消费者再均衡由[自动化测试](./test/)覆盖，未在真实集群注入故障。独立容器已通过离线配置检查，真实联调使用原生 Go 服务。

[统一配置示例](../config/config.example.yaml) · [运行与验收](./README.md#7-开发顺序与验收) · [平台架构](../docs/architecture.md) · [存储约定](../docs/storage.md)
