# 服务入口

[系统架构与执行时序](./docs/architecture.md) · [启动、配置与排障](./docs/operations.md) · [消息与存储](./docs/storage.md)

| 项目 | 进程与职责 | 入口 |
| --- | --- | --- |
| Control Plane | Vue 工作台与 Go 后端。管理数据集、任务、Run、容器和结果查询 | [前端](./control-plane/frontend/README.md) · [后端](./control-plane/backend/README.md) |
| Crawl Worker | 每次执行一个容器。Pi 驱动采集，提交业务记录，输出事件与摘要 | [运行与镜像](./crawl-worker/README.md) · [任务示例](./crawl-worker/examples/) |
| Data Sink | Kafka 模式的独立 Go 消费者。追加写入 PostgreSQL，管理位点和重试 | [服务说明](./data-sink/README.md) · [消费机制](./data-sink/architecture.md) |

## 本地入口

[统一启动](./docs/operations.md)：根目录 [start.ps1](./start.ps1) 或 [start.sh](./start.sh) 通过 Launcher 读取 `config/config.yaml` 及同目录 `.env`，管理两个 Go 服务。Kafka 模式先启动 Data Sink，再启动 Control Plane；local 模式只启动 Control Plane，采集记录保留在 `records.jsonl`。工作台开发服务器另行启动。

`./start.ps1 -Config ./config/config.example.yaml -Check` 或 `./start.sh --config ./config/config.example.yaml --check` 只检查示例配置。正常启动会处理已有队列；Kafka 模式还会消费消息并写入数据库。

## 外部依赖与历史系统

PostgreSQL 保存平台数据、持久任务队列和原始记录。Kafka 只传递采集结果。Docker Engine 按需创建 Worker；浏览器任务通过官方 Playwright MCP 使用[外部 Browserless](./docs/operations.md#容器访问宿主机)。这些依赖与模型 API 由用户管理。

[旧 JavaScript 原型](./docs/migration.md)及其浏览器池使用独立协议，仅作历史参考。
