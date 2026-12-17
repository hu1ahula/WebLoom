# Webloom

Webloom 是一个由 AI 驱动的网页采集平台。你可以在工作台中定义数据集的字段和约束，用自然语言说明采集目标、范围和字段获取方式。AI 智能体按任务要求浏览网页、提取信息，系统按数据集定义校验并提交结构化记录。

采集任务可以手动执行或按计划运行。你可以在 Webloom 工作台实时查看执行进度，按数据集查询已入库的记录，并将结果导出为 CSV 或 JSONL。

[文档导航](./docs/README.md) · [系统架构](./docs/architecture.md) · [运行指南](./docs/operations.md) · [数据流与存储](./docs/storage.md) · [服务入口](./SERVICES.md)

| Webloom 核心模块 | 职责 |
| --- | --- |
| [Control Plane](./control-plane/README.md) | [Vue 工作台](./control-plane/frontend/README.md)和 [Go 后端](./control-plane/backend/README.md)，使用 PostgreSQL 持久队列调度 Docker 容器 |
| [Crawl Worker](./crawl-worker/README.md) | 每个容器执行一次采集，使用 Pi RPC、原生 Code Mode 和按需启用的 Playwright MCP，校验并提交记录 |
| [Data Sink](./data-sink/README.md) | 独立 Go 消费者，将 Kafka 消息中的业务记录逐行追加到 PostgreSQL |

## 统一启动两个 Go 服务

Windows 使用 [start.ps1](./start.ps1)（PowerShell 7.4+），Linux / macOS 使用 [start.sh](./start.sh)（Bash）。两个入口共用 Go 1.26.3+、Launcher 和 `config/` 下的配置。正式启动前准备好 PostgreSQL（迁移至 004）、Docker Engine 和 `crawl-worker:0.6.0` 镜像。Kafka 模式需预建 Topic，浏览器任务需配置 [Browserless](./docs/operations.md#容器访问宿主机)。详见[环境准备、配置迁入和排障](./docs/operations.md)。

**Linux / macOS**：准备好 `config/config.yaml` 和 `config/.env` 后，在项目根目录执行：

```bash
chmod +x start.sh  # 初次部署时如缺少执行权限
./start.sh --check
```

**Windows**：

```powershell
# 仅检查示例，不启动服务
.\start.ps1 -Config .\config\config.example.yaml -Check

# 首次使用：从示例复制，已有配置不覆盖
if (!(Test-Path .\config\config.yaml)) { Copy-Item .\config\config.example.yaml .\config\config.yaml }
if (!(Test-Path .\config\.env)) { Copy-Item .\config\.env.example .\config\.env }
# 填写实际参数和凭证后离线检查
.\start.ps1 -Check
```

在 [YAML](./config/config.example.yaml) 配置运行参数和 `${NAME}` 引用，密码、API Key、完整 CDP 地址填入同目录的 [`.env`](./config/.env.example)。同名进程环境变量优先。旧根目录和各模块的文件不会自动迁入，请按[字段对照](./docs/operations.md#3-配置与旧字段迁移)核对实际参数。`worker.recordSink` 必须明确选择：

- **`kafka`**：先启动 Data Sink，再启动 Control Plane。采集结果异步入库后可在工作台查询。
- **`local`**：仅启动 Control Plane。记录保存在执行产物 `records.jsonl` 中，不会自动入库。

**停止旧服务实例，核对队列和消费组后再启动。** 正常启动会调度已有任务，可能产生模型费用；Kafka 模式还会消费消息并写库。常规启动不执行迁移，不代管基础设施。按 `Ctrl+C` 停止本次启动的服务，已启动的 Worker 可能继续运行。

| 运行方式 | Windows | Linux / macOS |
| --- | --- | --- |
| 按配置启动 | `.\start.ps1` | `./start.sh` |
| 仅启动平台 | `.\start.ps1 -ControlPlane` | `./start.sh --control-plane` |
| 仅启动消费端 | `.\start.ps1 -DataSink` | `./start.sh --data-sink` |

## 启动工作台

在另一个终端从项目根目录执行：

```powershell
Set-Location .\control-plane\frontend
npm.cmd ci       # 首次安装或依赖变更时执行
npm.cmd run dev
```

默认访问 `http://127.0.0.1:5173/`，开发版仅供本机使用。操作顺序：**数据集 → 采集任务 → 执行记录 → 数据查看**。执行详情的「已提交」来自 Worker，「数据」来自数据库，两个数量可能暂时不同。

## 开发与历史

- [开发进度](./control-plane/progress.md) · [协作约定](./AGENTS.md)
- [Worker 本地演示](./crawl-worker/README.md#运行本地示例)：在 `crawl-worker/` 执行 `npm.cmd ci --ignore-scripts`、`npm.cmd run demo`，使用本机 Chrome 和模拟模型，无需启动平台。
- [旧原型归档与回归记录](./docs/migration.md) · [浏览器扩展](./crawler-extension/README.md)
