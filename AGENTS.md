# AI 采集平台 · 项目开发指南

平台根据数据集和采集任务调度单次网页采集，保存执行过程与结构化结果，支持查询和导出。

## 工作约定

- 从 [项目入口](./README.md) 和 [服务职责](./SERVICES.md) 了解全局。动手前阅读相关模块 README 和更具体的目录指令，结合源码核对现状。检查运行中的服务、已有改动和嵌套 Git 仓库，保留用户工作。
- 只改当前任务直接涉及的文件。用户要求先评审时，列明逐文件变更和验证范围，确认后实施。优先复用已有接口、官方工具和锁定的依赖，避免无关重构。
- 跨模块设计查 [系统架构](./docs/architecture.md) 和 [数据流与存储](./docs/storage.md)；配置、启动及排障查 [运行指南](./docs/operations.md)；历史路径查 [迁移记录](./docs/migration.md)。
- 变更入口、协议或路径时同步更新正式文档和链接。进度及待验收事项维护在 [开发进度](./control-plane/progress.md)。交付时区分实际验证、模拟测试和未验证事项，不编造结果。

## 安全边界

- 不读取、打印、覆盖或提交实际 `.env`、`config.yaml`、`config/.backup/`、密钥、完整 CDP 地址及敏感会话。只用脱敏示例、临时目录和虚构凭证。保留历史任务、原始记录、`runs/` 归档、既有配置和研究仓库。
- PostgreSQL、Kafka、Docker、Browserless 和 SSH 隧道由用户管理。未经本次明确授权，不连接真实依赖，不启动、停止或重启服务，不执行真实采集、付费调用、部署或镜像发布。正常启动会领取排队任务或消费消息并推进位点。
- 数据库迁移须由用户核对版本、停服、确认无在途写入并备份后显式执行。禁止自动迁移、重置消费位点或重跑任务。迁移 003、004 无法无损自动降级。
- `data-sink/test/kafka-e2e.ps1` 默认预检也连接真实依赖。普通测试前确认 `CONTROL_TEST_DOCKER`、`CP_KAFKA_E2E_MODE`、`SINK_E2E_MODE`、`CRAWLER_E2E_DIR` 未启用。

## 模块与契约

- [Launcher](./launcher/)：独立 Go 模块。`start.ps1` 和 `start.sh` 共用配置解析、按服务分发和进程管理。服务配置走标准输入，Worker 只接收本次需要的环境变量。各 Go 模块不跨项目导入 `internal` 包。
- [Control Plane](./control-plane/README.md)：[Go 后端](./control-plane/backend/README.md) 使用 Gin、pgx、sqlc、goose。PostgreSQL `task_runs` 兼作持久队列，单 Docker Engine 每个 Run 启动一个 Worker。开发版 API 只允许回环监听，保留跨站写入保护。
- [工作台](./control-plane/frontend/README.md)：Vue 3、TypeScript、Vite、Tailwind CSS、shadcn-vue、Pinia、Vue Router。遵循 [页面约定](./control-plane/frontend/pages.md)。
- [数据模型](./control-plane/data-model.md)：Dataset 定义 JSON Schema，Task 定义采集策略，Run 保存不可变快照。被任务（含软删除）或历史 Run 引用后锁定业务结构。结构变化时复制为新数据集。凭证不进入快照、API 或日志。
- [Crawl Worker](./crawl-worker/README.md)：Node.js / TypeScript，使用 Pi RPC、原生 Code Mode 和官方 Playwright MCP，按需连接 CDP。只挂载授权版本的 Tool / Skill。批量处理数据，限制模型上下文；`submit_records` 校验来源、Schema 和配额，整批确认后计数。
- [Data Sink](./data-sink/architecture.md)：Kafka 只传递结果。分区内按序处理，整批追加 PostgreSQL 或确认死信后再提交位点。允许重复，不去重、不复验业务 Schema、不查询任务归属。区分 Worker 确认数与实际入库行数；`local` 的 JSONL 不会自动入库。

## 离线验证

按改动选择对应目录执行。Windows 使用 `npm.cmd`，Linux / macOS 使用 `npm`。

| 工作目录 | 验证命令 |
| --- | --- |
| 根目录 | `./start.ps1 -Config ./config/config.example.yaml -Check` 或 `./start.sh --config ./config/config.example.yaml --check`。必须指定模板，默认路径会读取实际配置。 |
| `launcher/`、`control-plane/backend/`、`data-sink/` | 在涉及的模块分别运行 `go test ./...`、`go vet ./...`，并发或生命周期改动加 `go test -race ./...`。 |
| `control-plane/frontend/` | `npm.cmd test`：类型检查、构建及本机无头 Chrome 模拟 API 测试。 |
| `crawl-worker/` | `npm.cmd run check`、`npm.cmd test`、`npm.cmd run demo`。演示使用本机 Chrome 和模拟模型，不加 `--live`。 |

Go 测试放各模块 `test/`，样例放 `test/testdata/`。使用数据库替身、Kafka `kfake` 和独立测试进程。修改 SQL 后在受影响模块执行 `sqlc generate`、`sqlc vet`，不手改生成文件。
