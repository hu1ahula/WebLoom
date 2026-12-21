# Webloom

Webloom 是一个由 AI 驱动的网页采集平台。你可以在工作台中定义数据集的字段和约束，用自然语言说明采集目标、范围和字段获取方式。AI 智能体按任务要求浏览网页、提取信息，系统按数据集定义校验并提交结构化记录。

采集任务可以手动执行或按计划运行。你可以在 Webloom 工作台实时查看执行进度，按数据集查询已入库的记录，并将结果导出为 CSV 或 JSONL。

[文档导航](./docs/README.md) · [系统架构](./docs/architecture.md) · [运行指南](./docs/operations.md) · [数据流与存储](./docs/storage.md) · [服务入口](./SERVICES.md)

| Webloom 核心模块 | 职责 |
| --- | --- |
| [Control Plane](./control-plane/README.md) | [Vue 工作台](./control-plane/frontend/README.md)和 [Go 后端](./control-plane/backend/README.md)，使用 PostgreSQL 持久队列调度 Docker 容器 |
| [Crawl Worker](./crawl-worker/README.md) | 每个容器执行一次采集，使用 Pi RPC、原生 Code Mode 和按需启用的 Playwright MCP，校验并提交记录 |
| [Data Sink](./data-sink/README.md) | 独立 Go 消费者，将 Kafka 消息中的业务记录按批追加到 PostgreSQL，每条记录保存为一行 |

## 工作台预览

以笔记本电脑价格采集为例：定义要采集的字段，安排采集时间，查看执行耗时和模型用量，最后检查商品记录。以下为工作台实机截图，使用模拟数据，点击可查看原图。

| ① 数据集 · 定义字段和嵌套规格 | ② 采集任务 · 管理手动与定时采集 |
| --- | --- |
| [![数据集编辑器中的商品字段与嵌套规格](./docs/screenshots/schema.png)](./docs/screenshots/schema.png) | [![采集任务列表中的调度方式和最近执行状态](./docs/screenshots/tasks.png)](./docs/screenshots/tasks.png) |
| **③ 执行记录 · 查看提交数、耗时和费用** | **④ 数据查看 · 展开原始 JSON 并导出** |
| [![执行详情抽屉中的提交批次与模型用量](./docs/screenshots/run.png)](./docs/screenshots/run.png) | [![商品数据表与展开的原始 JSON](./docs/screenshots/data.png)](./docs/screenshots/data.png) |

## 快速开始

以下按**单机开发环境**说明，所有命令从项目根目录执行。Docker 运行中间件和采集容器，Go 服务与前端开发服务器运行在宿主机。默认采用 Kafka 模式，采集后可以直接在「数据查看」中查到入库结果。

### 1. 准备环境

| 依赖 | 要求 |
| --- | --- |
| [Docker](https://docs.docker.com/get-started/get-docker/) | 安装并启动 Docker Desktop 或 Docker Engine，使用 Linux 容器，安装 Compose v2。用 `docker info` 和 `docker compose version` 确认可用 |
| [Go](https://go.dev/dl/) | 1.26.3 或更高版本，启动脚本会编译 Launcher 和所需服务 |
| [Node.js](https://nodejs.org/) | 22.12 或更高版本，含 npm，用于启动前端 |
| 终端 | Windows 使用 PowerShell 7.4+；Linux / macOS 使用 Bash |
| 模型 API | 准备支持流式输出和工具调用的 OpenAI Chat Completions 兼容接口及 API Key。模板以 DeepSeek 为例 |

### 2. 配置并启动中间件

[infra/compose.yml](./infra/compose.yml) 提供三个独立服务。已有相应服务时可直接复用，核对地址、数据库和 Topic 后跳过对应的创建步骤。

| 服务 | 默认端口 | 用途 |
| --- | --- | --- |
| PostgreSQL 16 | `5432` | 保存数据集、任务、执行队列和采集结果。首次初始化时创建 `crawler` 用户和同名数据库 |
| Kafka 3.9.1 | `9092` | 将 Worker 提交的结果传给 Data Sink，需预建结果 Topic |
| Browserless | `3000` | 为浏览器任务提供 Chromium，Worker 通过 CDP 连接 |

**先复制模板，已有文件不要覆盖。** 右侧三个本地文件均已被 Git 忽略。不要把密码或令牌填回仓库中的模板。

| 模板 | 复制到 |
| --- | --- |
| [infra/compose.yml](./infra/compose.yml) | `config/compose.local.yaml` |
| [config/config.example.yaml](./config/config.example.yaml) | `config/config.yaml` |
| [config/.env.example](./config/.env.example) | `config/.env` |

在 `config/.env` 中填写 `DB_PASSWORD`，另加一行 `BROWSERLESS_TOKEN='自行生成的随机令牌'`，将示例文字换成随机值。在 `config/compose.local.yaml` 的两个服务下分别替换原有的空值，保留各自行的缩进：

```yaml
# services.postgres.environment 下
POSTGRES_PASSWORD: "${DB_PASSWORD:?请设置 DB_PASSWORD}"
# services.browserless.environment 下
TOKEN: "${BROWSERLESS_TOKEN:?请设置 BROWSERLESS_TOKEN}"
```

仅限本机开发时，将三个服务的端口映射改成 `127.0.0.1:5432:5432`、`127.0.0.1:9092:9092`、`127.0.0.1:3000:3000`，避免将中间件开放到外网。确认容器名和端口没有冲突后启动：

```bash
docker compose -p webloom --env-file config/.env -f config/compose.local.yaml up -d
docker compose -p webloom --env-file config/.env -f config/compose.local.yaml ps
```

等待 PostgreSQL 和 Kafka 就绪。以下命令适用于上述 Compose 的默认容器名和单节点 Kafka：

```bash
docker exec postgres pg_isready -U crawler -d crawler
docker exec kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --create --if-not-exists --topic crawler.records --partitions 1 --replication-factor 1
```

### 3. 构建 Worker，连接模型和浏览器

```bash
docker build -t crawl-worker:0.7.0 ./crawl-worker
```

在 `config/config.yaml` 中保留模板的数据库与 Kafka 宿主机地址，确认 `kafka.topic` 是 `crawler.records`。在已有的 `worker` 节点下设置以下字段：

```yaml
worker:
  network: webloom_default
  kafkaLoopbackHost: kafka
  recordSink: kafka
```

保留 `image`、`cpu`、`memoryMB` 等其他字段。`-p webloom` 创建的默认网络是 `webloom_default`。加入该网络后，Worker 可以用服务名访问 `kafka` 和 `browserless`，即使 Kafka 广播的是 `localhost`。宿主机上的 Data Sink 仍使用原始 Broker 地址。

在 `config/.env` 中填写以下三项：

- `ADMIN_PASSWORD`：工作台管理员密码，使用独立的强密码，最多 72 个 UTF-8 字节。默认用户名 `admin`，没有默认密码。旧配置升级也需设置此项，详见[管理员登录](./docs/operations.md#管理员登录)。

- `DEEPSEEK_API_KEY`：模型密钥。使用其他供应商时，同步调整 `config/config.yaml` 中的 `models[]`，包括实际模型 ID、`baseURL` 和密钥变量引用。
- `BROWSER_CDP_ENDPOINT`：填写 Worker 可访问的完整 Browserless WebSocket 地址。同一 Compose 网络内使用主机 `browserless`、端口 `3000`，查询参数 `token` 使用第 2 步的令牌值。请直接填写完整值，`.env` 不支持嵌套引用。

可选：在 `worker.environment` 声明[自定义环境变量](./docs/operations.md#worker-自定义环境变量)，在任务的「执行配置」中选择要注入的变量。默认不注入。密钥使用 `.env` 引用，不要写入任务或 Skill。

如果使用外部中间件或其他网络，请参阅[容器网络配置](./docs/operations.md#容器访问宿主机)。只需本地文件时，可将 `worker.recordSink` 改为 `local` 并跳过 Kafka；结果保存在执行产物 `records.jsonl`，不会自动入库。

### 4. 检查配置、初始化数据库并启动

Windows 使用 [start.ps1](./start.ps1)，Linux / macOS 使用 [start.sh](./start.sh)。脚本缺少执行权限时先执行 `chmod +x start.sh`。

| 操作 | Windows | Linux / macOS |
| --- | --- | --- |
| 离线检查配置 | `./start.ps1 -Check` | `./start.sh --check` |
| 首次初始化空库 | `./start.ps1 -Migrate` | `./start.sh --migrate` |
| 按配置启动服务 | `./start.ps1` | `./start.sh` |

检查只验证配置，不测试外部服务连通性。首次使用新建的空库，确认目标后执行迁移至 `004`。**已有数据库请先核对版本、停服、确认无在途 Worker 和写入、完整备份**，再按[升级说明](./control-plane/backend/README.md#从-002-或-003-升级至-004)处理。正常启动不会自动迁移。

Kafka 模式先启动 Data Sink，再启动 Control Plane。已有环境启动前请核对排队任务和消费组：启动会消费消息、写入数据库，并可能触发付费采集。按 `Ctrl+C` 停止本次启动的 Go 服务，已启动的 Worker 可能继续执行。单独启动服务见[运行指南](./docs/operations.md)。

### 5. 启动工作台

在另一个终端进入前端目录。Windows PowerShell 可将 `npm` 换成 `npm.cmd`。

```bash
cd control-plane/frontend
npm ci
npm run dev
```

打开 Vite 输出的本机地址，默认端口为 `5173`。使用管理员账号和刚设置的密码登录。请勿将开发服务器或后端 API 直接暴露到公网。

### 6. 完成第一次采集

1. **数据集**：新建「商品价格」，定义 `title`（字符串，商品名称）和 `price`（数值，商品售价）两个字段，填写字段描述并保存。
2. **采集任务**：选择该数据集，开启浏览器，入口可用 [Web Scraper 笔记本测试页](https://webscraper.io/test-sites/e-commerce/ajax/computers/laptops)。目标填写「采集笔记本电脑的名称和售价」，范围限定为第一页，策略为「按页面顺序读取商品卡片，价格去掉货币符号」，完成条件为「提交前 3 件商品后结束」。将采集记录数上限设为 `3`，确认模型后选择「保存并执行」。这会调用真实模型，可能产生费用。
3. **执行记录**：打开执行详情查看事件、提交数和模型用量。首次采集建议手动执行；需要自动采集时再开启[定时调度](./control-plane/backend/README.md#定时触发默认关闭)。
4. **数据查看**：选择「商品价格」，检查已入库的记录，按需导出 CSV 或 JSONL。Worker 确认提交与 Kafka 消费入库存在时间差，暂时看不到记录时可刷新或查看[排障指南](./docs/operations.md#4-排障从一个-run-开始)。

## 开发与历史

- [开发进度](./control-plane/progress.md) · [协作约定](./AGENTS.md)
- [Worker 镜像与单任务运行](./crawl-worker/README.md#docker-单任务运行) · [工作台页面与交互](./control-plane/frontend/pages.md)
- [旧原型归档与回归记录](./docs/migration.md) · [WebLoom Scout 浏览器扩展](./crawler-extension/README.md)
