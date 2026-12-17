# Data Sink 首版功能设计

[当前架构](./architecture.md) · [统一配置](../config/config.example.yaml) · [运行与验收](#7-开发顺序与验收)

**阶段 01–05 已实现。** Docker Worker → Kafka → 本机 Go Data Sink → PostgreSQL 已通过两次联调：模拟模型 100 行（含重复），DeepSeek 官方 API + Browserless 实际采集 3 件笔记本。两次均核对了记录内容、提交时间及消费位点，同组重启后行数不变。独立镜像已构建并通过离线配置检查。正常启动通过依赖检查后会立即加入消费者组、读取消息、写入数据库并提交位点。新消费者组从最早保留的消息开始，已有组从已提交位点继续。只检查配置请使用 `-check`，见[第 7 节](#7-开发顺序与验收)。

Data Sink 是独立的 Go 常驻服务。目标是把 Kafka 消息中每条业务记录独立追加到 PostgreSQL，供平台按 `run_id` 查询某次采集结果。原始表允许重复，去重由外部流程单独处理。

通过根目录 [start.ps1](../start.ps1) 可与 Control Plane [统一配置和启动](../README.md#统一启动两个-go-服务)，Kafka 模式下保持独立进程。使用同一数据库地址、库名、Kafka brokers 和 Topic，消费账号和组仍可独立设置。原有单独启动方式及联调脚本沿用本目录配置。

## 1. 首版功能清单

| 编号 | 功能 | 行为 |
| --- | --- | --- |
| DS-01 | 服务启动与退出 | 加载配置、检查依赖和表权限；退出时停止拉取，限时等待在途事务，释放连接 |
| DS-02 | Kafka 消费 | 消费者组订阅结果 Topic，分区间有限并行、分区内按序处理，手动提交位点 |
| DS-03 | 消息解析 | 解析批次、检查协议结构，不查询 Run 或核对任务归属 |
| DS-04 | 记录映射 | 将 `metadata.runId`、单个业务对象和 `submittedAt` 映射为一行 |
| DS-05 | 逐条存储 | `records[]` 每个元素对应 `dataset_records` 的一行，重复内容照常追加 |
| DS-06 | 故障处理与恢复 | 临时错误退避重试，永久错误可靠隔离，重启或分区重新分配后从已提交位点恢复 |
| DS-07 | 运行观测 | 记录批次耗时、写入行数、失败原因和位点提交结果，日志脱敏 |

### 版本范围与写入规则

| 决策 | 当前实现 | 影响 |
| --- | --- | --- |
| 消息版本（已实现） | 解析 Worker `0.3.0` 起的 v2，按 `version` 显式判断 | 当前拒绝 v1 和未知版本 |
| 事务粒度 | 一条 Kafka 消息对应一条 PostgreSQL 多行 INSERT，使用语句级隐式事务 | 语句失败整批回滚；重复记录照常追加 |
| 异常隔离 | `kafka.deadLetterTopic` 可选，默认留空。配置后，永久错误须收到死信写入确认才能推进源位点 | 未配置或隔离失败时，暂停对应分区并退避重试，其他分区可以继续 |

## 2. 服务边界与技术选型

```text
Crawl Worker ──► Kafka · crawl.records ──► Data Sink ──► PostgreSQL · dataset_records
                                               └── 异常批次 → Kafka · crawl.records.dlq（可选）
```

- **Crawl Worker** 按 Dataset Schema 校验业务字段、必填项和类型，校验来源后提交记录。Kafka 确认仅代表消息已被接收。Worker 不直接访问数据库。
- **Data Sink** 独立编译、配置和部署。只依赖消息内容映射记录，不读取 `task_runs`、`datasets` 或完整 Schema，不重复校验业务字段，不修改 Run 的状态或执行摘要。不依赖 Control Plane HTTP 服务在线。
- **Control Plane** 管理 Dataset、Task、Run 和[数据库迁移](../control-plane/backend/migrations/)，通过 `GET /api/runs/:id/records` 提供按 Run 查询。[统一配置](../config/config.example.yaml)中设置 `worker.recordSink: kafka` 后，Worker 发送到 `kafka` 指定的集群与 Topic。
- **外部去重** 由用户单独实现，可选用 Redis 等方案。Data Sink 不连接 Redis，不计算 `event_id`，不查询已有记录或判断重复、冲突。

| 用途 | 技术选型 |
| --- | --- |
| 语言与部署 | Go 1.26.3、独立 Go Module、可执行文件、Docker |
| Kafka | [franz-go](https://github.com/twmb/franz-go) `kgo`，消费者组、手动提交、分区再均衡处理 |
| 数据库 | PostgreSQL + JSONB、[pgx/v5](https://github.com/jackc/pgx)、`pgxpool`、[sqlc](https://sqlc.dev/) |
| 消息解析 | `encoding/json`、`json.RawMessage`，直接保留单个业务对象 |
| 配置与日志 | YAML、环境变量、`log/slog` |
| 测试 | Go `testing`、竞态检测；测试集中在 `test/`，样例放在 `test/testdata/` |

首版不动态建表、修改历史记录、创建视图或消费本地 `records.jsonl`。业务查询、数据清洗、统计分析及 MinIO 文件管理不属于 Data Sink。

## 3. 输入协议

以 Worker 的 [RecordBatch](../crawl-worker/src/records.ts) 和 [Kafka 生产者](../crawl-worker/src/kafka.ts) 为准。消息键为 `metadata.runId`，值为 UTF-8 JSON，每条消息包含同一 Run、同一 Dataset 的 1–100 条记录，消息值最大 1,000,000 字节。

```json
{
  "version": 2,
  "metadata": {
    "taskId": "01940000-0000-7000-8000-000000000001",
    "runId": "01940000-0000-7000-8000-000000000002",
    "createdAt": "2026-12-15T10:00:00Z"
  },
  "datasetId": "01940000-0000-7000-8000-000000000003",
  "submittedAt": "2026-12-15T10:01:00Z",
  "sourceURL": "https://example.com/laptops",
  "records": [
    {"platform": "jd", "sku": "L001", "title": "ThinkPad", "price": 8999},
    {"platform": "jd", "sku": "L002", "title": "MacBook", "price": 12999}
  ]
}
```

[DecodeMessage](./internal/message.go) 接收 Kafka 消息值 `[]byte`，返回按原顺序排列的 `[]Record`。只读取版本和映射需要的字段，要求 `metadata.runId` 为带连字符的非零 UUID，`submittedAt` 为带时区的 RFC3339 时间，统一转换为 UTC。`records[]` 每个元素必须是 JSON 对象，以 `json.RawMessage` 保留原始内容，不将数字转换为浮点数。解析失败时不返回部分记录，错误不携带原消息内容。

Kafka 消息保留 `datasetId`，不单独写入原始表。Worker 0.5.0 不再输出 `schemaVersion`，Data Sink 可同时消费新旧 v2 消息。业务对象中的 `data`、`eventId` 等同名字段均按业务数据保留。

Run 可能仍在运行，也可能在提交部分数据后失败、取消或超时。已提交的有效记录均可入库，无需等待 Run 达到 `completed`。

## 4. 重复记录与消费重放

原始表保存每次成功写入的全部记录，不承诺唯一性。

| 场景 | 入库结果（未经过外部去重） |
| --- | --- |
| 同批提交两条完全相同的记录 | 新增 2 行 |
| 同一 Run 两次提交相同 SKU、不同价格 | 两个价格都保留 |
| 不同 Run 提交同一商品 | 各自写入对应的 `run_id` |
| 第 3 节的消息已提交数据库，Kafka 位点未提交，重放后再次写入成功 | 再新增 2 行，合计 4 行 |

按 `run_id` 统计的表行数可能超过 Worker 确认的提交数。

## 5. 原始数据存储约定

Control Plane 的 [002_dataset_records.sql](../control-plane/backend/migrations/002_dataset_records.sql) 定义统一业务表 `dataset_records`，由用户显式执行迁移。

| 字段 | PostgreSQL 类型 | 来源与用途 |
| --- | --- | --- |
| `run_id` | `UUID NOT NULL` | `metadata.runId`，关联 `task_runs.id` |
| `data` | `JSONB NOT NULL` | `records[]` 中的单个业务对象，约束为 JSON 对象 |
| `submitted_at` | `TIMESTAMPTZ NOT NULL` | `submittedAt`，Worker 提交时间 |

表无主键、无唯一约束，只有 `run_id` 普通索引和指向 `task_runs(id)` 的外键。只保存 Worker 提交时间，不记录数据库入库时间。平台通过 `run_id` 关联 `task_runs`，使用迁移 003 的 `run_dataset_id(task_snapshot)` 获取数据集 ID，不依赖 Task 当前配置。Data Sink 写入时不查询快照。

```sql
SELECT run_id, data, submitted_at
FROM dataset_records
WHERE run_id = $1;
```

## 6. 逐条存储、事务与恢复

1. [消费者](./internal/consumer.go)使用 `PollRecords`，每次最多领取 `service.maxInFlightBatches` 条消息，按分区分组。同一分区顺序处理，同时工作的分区数不超过 `service.maxConcurrentPartitions`。
2. [消息处理器](./internal/handler.go)解析 `records[]`。[写入器](./internal/writer.go)将 Run、提交时间和业务对象列表作为三个参数交给 [sqlc 写入语句](./queries/records.sql)。`unnest` 将参数数组展开，每行只存一个 JSONB 对象。写入行数须与批次条数相等。
3. 关闭自动提交。每轮只向 `CommitRecords` 传入各分区连续成功的最后一条消息。处理至 offset 42 时提交 43。某条消息失败会停止该分区后续处理，先提交此前已成功的部分，再将本地读取位置回退到失败消息并暂停该分区。
4. `BlockRebalanceOnPoll` 将分区交接推迟到当前窗口处理完成。单条处理限时 10 秒，整轮处理限时 20 秒，提交位点另限 10 秒，每轮结束释放再均衡限制。退避等待不占用处理协程。

| 故障 | 处理方式 |
| --- | --- |
| PostgreSQL 或 Kafka 短暂不可用 | 保留未确认位点，按上限退避重试 |
| 数据库已提交，Kafka 位点提交失败 | 先只重试位点提交。若超时仍未确认或组成员身份失效，回退本轮读取位置，允许重复入库 |
| 协议或结构错误、PostgreSQL 数据错误（SQLSTATE 22 类）、Run 外键不存在（23503） | 作为永久错误处理；配置死信 Topic 时整条消息转发，数据库连接、权限等运行故障不会转为死信 |
| 死信未配置或发送失败 | 不提交对应原消息的位点，暂停该分区并按 `retryInitial` 至 `retryMax` 指数退避重试 |
| 分区重新分配或服务退出 | 停止领取相关分区的新工作，限时等待在途事务，只确认已完成的连续位点 |

死信使用 `源Topic:分区:offset` 作为键，值为原始消息字节。Headers 保存 `source-topic`、`source-partition`、`source-offset`、`source-key`、`error-category`、`error-reason`，可定位具体记录时另含 `record-number`（从 1 开始）。死信本身也可能重投。

日志记录 Topic、分区、offset、可解析的 Run ID、写入行数、耗时及错误类别。禁止输出凭证、来源 URL 查询参数和完整原始消息。死信含业务数据，需单独限制读取权限和保留时间。

## 7. 开发顺序与验收

| 阶段 | 交付内容 | 验收条件 |
| --- | --- | --- |
| 01 基础工程（已实现） | 独立 Go Module、配置、依赖和权限检查、连接池、日志、优雅退出、迁移文件 | 离线检查不连接外部服务；正常启动不自动迁移，不读取平台业务表 |
| 02 消息解析与记录映射（已实现） | Worker v2 解码、逐条映射入库字段 | 解析无需数据库或业务标识字段；含重复对象的批次按原条数输出 |
| 03 PostgreSQL 写入（已实现） | 参数化追加、事务、写入统计 | 100 条记录新增 100 行，每行 `data` 是一个对象；重复记录保留；事务失败无部分写入 |
| 04 Kafka 消费（已实现） | 消费者组、手动提交、分区并发、重试与异常隔离 | 模拟提交失败、重启和再均衡，验证不会跳过未处理消息，覆盖重放导致的重复写入 |
| 05 平台联调（已实现） | Control Plane 增加可选 Kafka 配置；构建独立 Data Sink 镜像 | 验证 Worker → Kafka → Data Sink → PostgreSQL，按 Run 查询结果；原 `local` 模式仍可使用 |

### 本地验证

在 `data-sink/` 下执行，使用 Go 1.26.3+。`-check` 严格解析单份 YAML、校验参数并构造连接池配置，不连接 PostgreSQL 或 Kafka。自动化测试使用数据库替身及 franz-go 的 `kfake`，后者只在本机回环地址临时监听，不读取本地 `config.yaml`。

```powershell
go run ./cmd/server -config test/testdata/standalone.yaml -check
go test ./...
go vet ./...
go test -race ./...
go build -o bin/data-sink.exe ./cmd/server
```

单独验证解析器：`go test -count=1 -run '^TestDecode' -v ./test`。[测试样例](./test/testdata/worker-v2.json)由 Worker 的 `createSubmitter` 和 `kafkaSink` 通过内存生产者生成，包含三条记录，第一条与第三条相同。[解析测试](./test/message_test.go)验证重复保留、重放、原始数字、时区、大小和数量边界、无效输入及错误脱敏。

[写入测试](./test/writer_test.go)验证 100 条业务记录的参数映射、按消息执行一次 INSERT、重复保留和错误脱敏。[Kafka 测试](./test/kafka_test.go)和[消费控制测试](./test/consumer_test.go)验证位点提交、失败分区、死信、重放、重启、双消费者再均衡和退出。真实环境已验证成功写入及重启续读，未在真实服务上注入事务失败、位点提交失败或死信故障。

日常在工作区根目录使用 `./start.ps1 -DataSink -Check` 仅检查消费端，`./start.ps1 -DataSink` 单独启动。共享数据库和 Kafka 设置，`dataSink` 下直接配置消费组、并发、退避、超时等，详见[运行指南](../docs/operations.md)。直接执行 Go 程序或仅部署消费端容器时使用[独立格式](./test/testdata/standalone.yaml)，默认读取工作目录 `config.yaml`，支持 `-config`。仅独立文件入口支持 `SINK_DB_PASSWORD` 自动覆盖，不读取 `.env`。

### 平台联调（PowerShell 7.4+）

从 `data-sink/` 执行[联调脚本](./test/kafka-e2e.ps1)。使用工作区 `config/config.yaml` 及同目录 `.env`，可传 `-Config`。要求 `worker.recordSink: kafka`、同一数据库和 Schema、已完成 004 迁移的控制平台、预建 Topic、Docker Desktop 和 `crawl-worker:0.6.0`。使用专用测试环境，暂停其他调度器、生产者和消费者。预检要求消费者组无活跃成员、无积压，需具备查询组及位点的权限。

```powershell
.\test\kafka-e2e.ps1        # 连接真实依赖，只读检查并临时创建 Docker 网络及探测容器
.\test\kafka-e2e.ps1 -Live  # 模拟模型；创建 Dataset、禁用的 Task、Run，发送 100 条、写库并推进组位点
.\test\kafka-e2e.ps1 -Live -Laptops  # 真实模型和 Browserless；采集 3 件笔记本，可能收费
```

- [Launcher 测试入口](../launcher/test/kafka-e2e/main.go)分别向[消费端预检](./test/live_test.go)和[平台测试进程](../control-plane/backend/test/kafka_live_test.go)传递必要配置，使用临时 Docker 网络、配置中的镜像和 `worker.kafkaLoopbackHost`。不改写配置、不执行迁移。预检和单独 `-Live` 不传真实模型密钥或 CDP，不调用付费模型或外部网站。
- `-Live -Laptops` 默认选 `deepseek-flash`，可加 `-Model <ID>`。模型须支持 HTTPS OpenAI 兼容的流式 Chat Completions 及工具调用。`browser.cdpEndpoint` 引用的地址需从容器可达，回环地址不会自动映射。真实任务访问 Web Scraper 测试站，限 3 条、15 轮、150000 Token、300 秒；不自动重跑。
- 测试用临时 HTTP 服务创建数据，在同一事务内按 ID 领取专用 Run，不执行普通队列的全局领取。运行真实 Docker Worker，通过 `submit_records` 提交。[消费验证](./test/live_verify_test.go)只放行指定 Run 的一批记录（模拟模式 100 条含重复；真实模式 3 件商品，核对来源、名称、正数价格和不同详情链接），使用本机 Go `Serve` 和真实 Kafka 客户端，检查消息键、JSONB 内容、提交时间和位点；关闭后重建客户端以同组复查。测试禁用死信且不会清理测试数据、重置位点。遇到未确认提交时先核对该 Run 和组位点，勿直接重复发送。
- 数据库检查直接按 `run_id` 查询。此测试不验证正常队列竞争、常驻部署或跨系统恰好一次写入。

### Docker 镜像

[Dockerfile](./Dockerfile)使用多阶段构建，运行层仅含程序和 CA 证书，以 `65532:65532` 运行；[构建清单](./.dockerignore)排除本地配置、测试和二进制。以下检查不联网：

```powershell
docker build -t data-sink:0.1.0 .
docker run --rm --network none --read-only --mount "type=bind,source=$((Resolve-Path test/testdata/standalone.yaml).Path),target=/app/config.yaml,readonly" data-sink:0.1.0 -check
```

实际消费时只读挂载容器专用配置到 `/app/config.yaml`，确保运行用户可读，移除 `--network none` 和 `-check`，`--stop-timeout` 应大于 `service.shutdownTimeout`。PostgreSQL、Kafka 引导地址和 Broker 公布的地址都必须从容器可达。Worker 的 `loopbackHost` 不作用于 Data Sink；若 Kafka 只公布回环地址，可在宿主机运行 Go 服务，或调整 Kafka 监听配置后部署容器。

### 连接真实依赖（会消费并写入）

1. 使用与 Control Plane 相同的数据库和 Schema。需升级时，由用户停服并备份，在工作区根目录执行 `./start.ps1 -Migrate`，应用待执行的迁移（包括 002）。Data Sink 自身不执行迁移。已应用旧版 002 的数据库不会自动重跑该版本，需单独升级后才能使用三列写入方案。
2. 独立账号需要数据库连接及 Schema 使用权、`dataset_records` 表的 SELECT 和 INSERT 权限。[启动检查](./queries/access.sql)检查写入列、表权限及是否存在其他无默认值的必填列，不试写，也不要求 `task_runs`、`datasets` 的 SELECT 权限。Worker 的 `runId` 必须已存在于 `task_runs`。
3. 在可信网络提供 PLAINTEXT Kafka，预建 `kafka.topic`，配置 `brokers` 为 `host:port` 列表。授予源 Topic 和 `groupId` 消费权限。选择独立且稳定的组名；同组实例分担分区，更换组名可能重新消费历史消息。`maxFetchBytes` 限制单次拉取，Kafka 仍可能返回超过限制的首个批次。
4. 使用 `deadLetterTopic` 时需预建不同于源 Topic 的主题，授予元数据查询和写入权限，并为原消息及额外 Headers 预留容量。启动时检查 Topic 和分区 Leader，生产与消费权限由实际操作验证。
5. 在工作区根目录执行 `./start.ps1 -DataSink -Check` 离线检查。执行 `./start.ps1 -DataSink` 后，依赖检查通过即开始消费。启动检查合计限时 `dataSink.startupTimeout`（默认 15 秒）。Ctrl+C 或 SIGTERM 停止拉取和新工作；`dataSink.shutdownTimeout`（默认 20 秒）的前 80% 用于等待在途处理和提交，剩余时间用于关闭客户端。

[sqlc 配置](./sqlc.yaml)在生成时引用 Control Plane 的迁移文件。修改 SQL 后在 `data-sink/` 执行 `sqlc generate` 和 `sqlc vet`（v1.31.1）。`internal/store/` 为生成代码，普通构建及运行不依赖 sqlc 或 Control Plane 进程。
