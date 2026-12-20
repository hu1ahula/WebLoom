# 运行指南

[文档导航](./README.md) · [系统架构](./architecture.md) · [数据流与存储](./storage.md)

根目录 [start.ps1](../start.ps1) 与 [start.sh](../start.sh) 共用同一 Launcher，默认读取 `config/` 下的 `config.yaml`、`.env`。要在工作台「数据查看」中看到采集结果，选择 **`worker.recordSink: kafka`**。只想验证 Worker 输出文件时使用 `local`。

## 1. 启动前准备

| 依赖 | 要求 |
| --- | --- |
| 启动器与后端 | Go 1.26.3+，Windows 使用 PowerShell 7.4+，Linux / macOS 使用 Bash。启动脚本编译所需程序，首次构建需准备 Go 模块依赖 |
| PostgreSQL | 两个服务使用同一数据库和 Schema；应用迁移至 004，确认对应账号具备权限 |
| Docker Engine | 本机可访问，已构建与快照兼容的 [Worker 镜像](../crawl-worker/README.md#docker-单任务运行)，当前示例为 `crawl-worker:0.7.0` |
| Kafka 模式 | 预建结果 Topic 和可选的死信 Topic。当前使用可信网络内的 PLAINTEXT，确认 Worker 和 Data Sink 都能访问 Broker 公布的地址 |
| 模型与浏览器 | Worker 能访问所选模型 API；开启浏览器的任务还需要可从容器访问的 [Browserless CDP](#容器访问宿主机) |
| 前端 | Node.js 22.12+ 和 npm，开发服务器单独启动 |

**本次配置调整无需迁移数据库。** 普通启动不执行迁移，不创建数据库或 Topic。首次部署或数据库升级前，请按[后端迁移说明](../control-plane/backend/README.md#配置和启动)核对目标库和版本。停服、确认无在途 Worker 和写入、备份后，才可手动执行 `./start.ps1 -Migrate`。该命令只向后端传递数据库配置，执行所有待应用迁移后退出。003 和 004 无法无损自动降级。

## 2. 统一启动

在项目根目录执行。已有实际配置时不要覆盖。

### Linux / macOS

```bash
chmod +x start.sh  # 从 Windows 复制后如缺少执行权限
./start.sh --help
./start.sh --check  # 检查已准备好的 config/config.yaml，不启动服务
```

| 命令 | 用途 |
| --- | --- |
| `./start.sh` | 按 `worker.recordSink` 启动，前台运行，按 Ctrl+C 停止 |
| `./start.sh --control-plane` | 仅启动平台，可附加 `--check` 做离线检查 |
| `./start.sh --data-sink` | 仅启动消费端，可附加 `--check` 做离线检查 |
| `./start.sh --config ./config/production.yaml --check` | 检查指定配置；相对路径从调用目录解析，`.env` 跟随 YAML |
| `./start.sh --migrate` | 仅在第 1 节所述停服、备份和确认目标库后手动执行，不能与其他模式或 `--check` 并用 |

首次部署按第 3 节准备文件。脚本无需 `source .env`，默认配置路径按脚本所在目录定位。Linux 原生 Docker 不一定能解析 `host.docker.internal`，请核对容器可达的 Kafka 和 CDP 地址。普通启动会领取任务，Kafka 模式还会消费消息并写库。

### Windows

```powershell
# 只验证示例配置，不读取实际 YAML 或 .env
.\start.ps1 -Config .\config\config.example.yaml -Check

# 首次使用：复制后按第 3 节迁入实际参数和凭证
if (!(Test-Path .\config\config.yaml)) { Copy-Item .\config\config.example.yaml .\config\config.yaml }
if (!(Test-Path .\config\.env)) { Copy-Item .\config\.env.example .\config\.env }
```

配置完成后，在准备启动服务的同一个 PowerShell 窗口执行：

```powershell
.\start.ps1 -Check
```

`-Check` 编译并离线检查所选服务，报告提交模式、凭证来源和脱敏 CDP 目标，不验证远程连通性、数据库版本、密钥有效性、Topic 或镜像。缺少所需数据库密码或开启认证时缺少管理员密码会使检查失败。模型 Key 或 CDP 缺值时报告缺项，实际使用时由后端在入队及下发阶段检查。名为 `config.example.yaml` 的文件仅允许模板检查，不读取凭证。

**正式启动会处理已有工作。** 请先停止旧服务实例并核对排队任务及消费组。Control Plane 会领取队列中的 Run，可能产生模型费用；Data Sink 会消费保留消息、写库并推进位点。

```powershell
.\start.ps1
```

| 模式 | 正常启动时的行为 |
| --- | --- |
| `kafka` | 检查配置和平台监听端口，启动 Data Sink。数据库和 Topic 检查通过、订阅后输出 `sink.ready`，启动器再启动 Control Plane。该事件不保证已获得分区或已写入数据 |
| `local` | 仅启动 Control Plane，Worker 记录写入 `records.jsonl`，不启动消费者 |

需要分别管理时用 `./start.ps1 -ControlPlane` 或 `./start.ps1 -DataSink`，可加 `-Check` 单独检查。仅启动平台仍按配置向 Worker 下发 Kafka 参数；仅启动消费端不检查平台端口、Docker 和模型，不能与 `local` 同用。两个单服务开关与 `-Migrate` 三者互斥，迁移不能与 `-Check` 同用。所有入口可加 `-Config .\config\production.yaml` 指定其他文件。

看到 `Control Plane 正在运行` 后，可在另一个终端启动工作台：

```powershell
Set-Location .\control-plane\frontend
npm.cmd ci       # 首次安装或依赖变更时执行
npm.cmd run dev
```

默认访问 `http://127.0.0.1:5173/`，以 Vite 输出为准。[开发代理](../control-plane/frontend/vite.config.ts)把 `/api` 转发至 `127.0.0.1:8080`。[管理员登录](#管理员登录)默认开启。后端仅允许回环监听，不要对外暴露开发服务器或后端端口。

### 停止与重启

- 在统一启动窗口按 `Ctrl+C`，请求本次启动的服务退出。任一受管进程异常退出时，另一个也会收到停止请求。启动器不会接管已独立运行的服务。前端在自己的终端停止。
- 停止 Control Plane 后，已启动的 Worker 容器可以继续执行。要终止某次采集，请在「执行记录」中取消对应 Run。重新启动应保持相同数据库、Docker Engine 和 `controlPlane.runsDir`，以便接管和读取归档。
- Data Sink 停止拉取后限时等待在途写入与位点提交。同一消费组重启后从已提交位点继续。无已提交位点时从最早保留的消息开始。不要为排障随意更换 `groupId` 或重置位点。

## 3. 配置与旧字段迁移

对照 [YAML 模板](../config/config.example.yaml)与[凭证模板](../config/.env.example)手动迁入。统一入口不读取旧根目录、各模块目录或备份目录中的配置。请保留实际的数据库、账号、Topic、消费组、模型 ID、CDP 和归档路径，勿直接套用示例值。

| 新配置 | 从旧统一配置迁入 |
| --- | --- |
| `database` | 保留公共连接参数。`password` 改为 `'${DB_PASSWORD}'`，值放入 `.env` 或进程环境 |
| `kafka` | 原 `recordSink.kafka.brokers` 和 `topic`，两个服务共用 |
| `browser.cdpEndpoint` | 原 `browser.endpointEnv` 指向的变量改写为完整引用，如 `'${BROWSER_CDP_ENDPOINT}'` |
| `models[].apiKey` | 保留 `id` 和 `baseURL`，原 `keyEnv` 改写为 `'${DEEPSEEK_API_KEY}'` 等引用。移除 `credentials`，值移至凭证来源 |
| `controlPlane` | `server.listen` → `listen`；将原 `scheduler` 和 `docker.maxConcurrency`、`docker.pollInterval` 合并至 `controlPlane.scheduler`。原 `docker.runsDir: ./runs` 对应 `controlPlane.runsDir: ./control-plane/backend/runs`，相对工作区根解析，已有归档不移动 |
| `controlPlane.skills` | 可选容量限制（MiB），默认 `maxEditSizeMB: 1`、`maxFileSizeMB: 10`、`maxTotalSizeMB: 20`、`maxAssemblySizeMB: 50`，从小到大允许相等，最大 1024。目录固定，不提供路径配置 |
| `worker` | 原 `docker` 下的 `image`、`network`、`cpu`、`memoryMB`。`recordSink.type` → `worker.recordSink`，`recordSink.kafka.loopbackHost` → `worker.kafkaLoopbackHost` |
| `dataSink` | 保持 `groupId`、`deadLetterTopic`、`maxFetchBytes`；将 `dataSink.service` 下各项上移至 `dataSink`，按需保留 `dataSink.database` |

### 管理员登录

**已有配置升级**：在选定 YAML 同目录的 `.env` 中增加 `ADMIN_PASSWORD`，使用独立、非空的强密码，最多 72 个 UTF-8 字节。没有默认密码。省略整个 `auth` 或 `enabled` 仍启用认证，默认值如下。修改已有 `controlPlane` 时保留其他字段：

```yaml
controlPlane:
  auth:
    enabled: true
    username: admin
    password: '${ADMIN_PASSWORD}'
    sessionTTL: 168h
```

- `username` 不含首尾空白，最多 128 字节。密码只在本地 `.env` 或进程环境提供，不复用数据库、模型、浏览器凭证变量。统一启动时 Launcher 对原密码的 UTF-8 字节计算 SHA-256，将 64 位小写十六进制摘要交给 bcrypt 加盐哈希（成本 12）。只向 Control Plane 传递管理员名、最终 bcrypt 哈希与会话配置。无需手工生成摘要或哈希，也无需数据库迁移。仅运行 Data Sink 或迁移不要求管理员密码。
- **升级时请同步更新 Launcher、后端和前端**，已有 `ADMIN_PASSWORD` 保持原值。刷新旧登录页；自有客户端需改为提交 `username` 和 `passwordSha256`，详见[登录接口](../control-plane/backend/README.md#api)。旧版明文 `password` 字段不再接受。
- 浏览器通过 Web Crypto 在本地计算摘要，需要 HTTPS 或受信任的本机地址（如 `http://localhost`、`http://127.0.0.1`）。**固定摘要可直接重放登录**，须像密码一样保护，禁止保存或记录摘要。网络部署必须使用 HTTPS。
- 在 `/login` 登录。会话从登录时开始计时，`sessionTTL` 为 1 秒至 365 天的整秒时长，默认 168 小时，不自动续期。侧栏底部可退出当前会话；修改密码后重启 Control Plane，所有会话失效。连续失败 5 次后暂停登录 1 分钟。
- 仅在可信本机上可显式设置 `controlPlane.auth.enabled: false`，此时工作台跳过登录，所有本机程序可直接操作业务 API。两种模式均保留回环监听和跨站写入保护。
- 开发环境使用同源 `/api` 代理。部署时使用独立站点和 HTTPS，反向代理须覆盖 `X-Forwarded-Proto: https`，转发 Cookie、保留原始 Host，禁止缓存认证和业务响应。避免记录请求体、Cookie 和 Set-Cookie。Cookie 不按端口隔离，不要与不可信应用共用主机名。不要直接公开 Vite 开发服务器。

### 配置切换与回退

切换前备份旧启动器、服务版本和配置，限制备份访问。先离线检查新配置，再核对排队任务、在途写入和消费组，停止旧实例后启动新服务。切换异常时停止新实例，恢复原启动器及配套配置，沿用原数据库、归档目录和消费组。恢复配置无法撤销已发生的业务写入，勿重置位点或自动重跑任务。

本地旧配置归档在 `config/.backup/<日期>/` 下，保留相对项目根目录的原路径。例如，旧消费端配置对应 `<日期>/data-sink/config.yaml`。仅在需要恢复旧部署时取用相应文件，避免覆盖当前配置。备份可能含明文凭证，已排除 Git 跟踪；复制项目、打包或部署时也要排除该目录。

### 凭证解析

密码、模型 Key 和 CDP 字段只接受完整 `${NAME}`，不能写明文、拼接或递归引用。变量名由字母、数字、下划线组成，首字符不能是数字。`.env` 每行一个 `NAME='值'`，特殊字符用单引号保护；不要提交文件或分享完整连接地址，限制本地读取权限。

[Launcher](../launcher/internal/secrets.go) 优先取同名进程环境变量，包括显式空值；其次只取选定 YAML 同目录的 `.env`。未引用的旧变量不会自动覆盖。凭证完全由环境提供时可省略 `.env`。配置修改后需重启相应进程。Launcher 通过标准输入[按服务分发](../launcher/internal/distribute.go)，不把凭证放进命令行或临时配置文件。Worker 仅获得当前模型、按需使用的 CDP、提交参数和任务选中的自定义变量，需限制 Docker 管理权限。

### Worker 自定义环境变量

在已有 `worker` 节点下添加 `environment`；省略或配置为 `[]` 时不提供自定义变量。例如：

```yaml
worker:
  environment:
    - name: TAVILY_API_KEY
      description: Tavily 搜索服务
      value: '${SEARCH_SERVICE_KEY}'
    - name: SEARCH_REGION
      description: 搜索区域
      value: 'cn'
```

- `name` 是容器中的目标名称；引用来源可不同。本例在同目录 `.env` 或进程环境设置 `SEARCH_SERVICE_KEY`。`value` 支持单行明文或完整引用，不支持拼接、命令替换或递归。所有值均按敏感信息处理；名称、描述对工作台可见，不要放入密钥。管理员和数据库密码不得复用。
- 启动或检查 Control Plane 时，全部声明都必须有值，包括未选中的变量。缺失、空串或纯空白会导致失败。模板检查不解析真实引用。仅启动 Data Sink 或迁移不分发这些变量。修改配置需重启生效。
- 从当前源码构建 `crawl-worker:0.7.0` 后，在「采集任务 → 执行配置 → 环境变量」搜索多选。保存、入队和创建容器前都会检查名称。入队固定名称，创建容器时使用当前值；已创建的容器不随配置变更。删除声明不影响平台启动，仍引用它的任务需重新配置，尚未装配的相关 Run 会失败。
- 仅允许可信管理员配置。目标名称保持原样，不强制前缀或检查系统保留名，请避免与 `CRAWL_*`、`NODE_OPTIONS`、`PATH` 等冲突。Docker 管理员和容器内可信代码可访问环境。选中 Skill 不会自动授权变量；[可信 Tool](../crawl-worker/README.md#自定义环境变量) 在内部读取，禁止将值写入返回、错误、记录、会话或附件。
- 事件和会话接口按已知值脱敏，短值可能同时遮盖普通文本。脱敏无法覆盖经过编码、转换或已轮换的旧值，也不会重写原始 Pi 会话。限制归档访问。

### 为什么有两个 database

两个进程必须读写同一个库中的 `dataset_records`。`dataSink.database` 允许消费者使用权限更小的账号和独立的池容量。

- **共用账号**：省略整个 `dataSink.database` 子段，保留 `dataSink.groupId` 等消费配置。两端继承公共账号和连接数。每个进程仍建立独立连接池；若公共上限是 10，两个进程的连接上限合计为 20。
- **独立账号**：设置 `dataSink.database.user` 后，消费端不继承公共密码，须单独指定 `dataSink.database.password: '${SINK_DB_PASSWORD}'` 并配置相应凭证。仅需修改消费端连接数时只设置 `dataSink.database.maxConnections`。消费账号需要库连接、Schema 使用及 `dataset_records` 的 SELECT、INSERT 权限，详见[检查 SQL](../data-sink/queries/access.sql)。
- **旧变量名**：已有 `CONTROL_DB_PASSWORD` 时可以继续使用 `database.password: '${CONTROL_DB_PASSWORD}'`。

### 如何判断实际读取了哪份配置

| 启动入口 | 读取来源 |
| --- | --- |
| 根 `start.ps1` / `start.sh` | `config/config.yaml` 或 `-Config` / `--config` 指定文件，凭证取进程环境或 YAML 同目录 `.env`。两个服务不会二次覆盖 |
| `control-plane/backend` 中 `go run ./cmd/server` | 后端独立 `config.yaml` 或 `-config` 指定文件，并读取该文件同目录 `.env`。省略 `recordSink` 时默认为 local |
| `data-sink` 中 `go run ./cmd/server` | 消费端独立 `config.yaml` 或 `-config` 指定文件，不自动读取 `.env`。正常启动即消费 |

模块目录不再保留本机的旧配置。单服务启动优先使用统一入口的 `-ControlPlane` / `-DataSink`（Shell：`--control-plane` / `--data-sink`）。直接运行 Go 程序需自行提供独立格式的配置，勿传入统一 YAML。独立部署说明：[Control Plane](../control-plane/backend/README.md) · [Data Sink](../data-sink/README.md)。

## 4. 排障：从一个 Run 开始

在「执行记录」中打开对应 Run，记录完整 `runId`。优先查看事件中的 `run.start` 和产物 `result.json` 的 `sink`、`records`、`batches`、`status`。当前配置可能与执行当时不同。

| 现象 | 核对顺序 |
| --- | --- |
| 已提交多条，`sink=local`，数据查看为空 | 在「产物」下载 `records.jsonl`。本次没有发送 Kafka。切换配置或启动 Data Sink 不会自动导入旧文件 |
| `sink=kafka`，Worker 确认数大于零，按 Run 查询仍为零 | 查看 Data Sink 的 Topic、消费组、积压和日志，按 `runId` 查 `采集记录已写入`。继续核对失败分区、死信、数据库与 Schema。`crawler.records` 和 `crawl.records` 是两个不同的 Topic |
| 有 `Kafka 位点已提交` 但记录缺失 | 核对同一 Topic、分区、offset 和 `异常消息已隔离` 日志。位点按分区推进，死信确认也可推进位点 |
| 执行详情已有入库记录，`/data` 中找不到 | 对照快照的 `output.datasetId` 选择数据集，清除任务、执行、关键词和时间筛选。按提交时间筛选，不能用当前任务绑定推断历史归属 |
| 入库行数超过确认数 | 核对重复提交、数据库成功后位点未确认导致的重放。原始表允许重复，不按业务键覆盖 |
| `records=0` 或提交结果未知 | 查看首次工具异常、来源限制、Schema、配额与 Kafka 发送错误。确认超时可能已经发送，重跑前核对历史和实际入库情况 |
| 任务一直排队 | 检查 Control Plane 进程、Docker 可用性、当前运行数与 `controlPlane.scheduler.maxConcurrency`。`GET /healthz` 检查 PostgreSQL 与 Docker，不检查 Kafka、模型或浏览器 |
| 登录页显示无法确认登录状态 | 检查前后端是否同步升级、同源 `/api/auth/session` 是否可用。确认已配置管理员密码，勿在日志中打印密码或 Cookie |
| 前端 API 返回 502 | 核对后端监听端口和启动日志。Kafka 模式下 Data Sink 启动失败会阻止 Control Plane 启动 |

执行详情的「数据」对应 `GET /api/runs/:id/records`，其中 `total` 为当前数据库行数。手动刷新可看到后续入库的批次。Run 终态不会随 Data Sink 的处理结果改变。

### 容器访问宿主机

Docker 桥接模式下，容器中的 `localhost` 和 `127.0.0.1` 指向容器自身。宿主机能访问 SSH 隧道，不保证 Worker 也能访问。

- **Skill**：正常启动自动创建 `control-plane/skills/`，`-Check` 不创建。限制该目录的系统用户读写权限并独立备份，切勿放入凭证或链接。关闭认证时[文件管理 API](../control-plane/backend/README.md#skill-管理)也允许匿名写入。使用非空 Skill 名称数组前，须从当前源码构建 `crawl-worker:0.7.0` 并更新 `worker.image`；远程 Docker 主机须预先具备该镜像。无需数据库迁移或共享挂载。
- **浏览器**：将 Worker 可访问的完整 Browserless CDP 地址（含路径和令牌）放在 `browser.cdpEndpoint` 引用的凭证变量中。支持 `ws`、`wss`、`http`、`https`。在启动后端的同一终端执行 `./start.ps1 -Check` 或 `./start.sh --check`，核对脱敏的 CDP 来源和目标类别。Docker Desktop 访问宿主机转发端口时可使用 `host.docker.internal`，保留原协议、端口、路径和查询参数。HTTP(S) 发现返回的 WebSocket 地址也要能从容器访问。
- **Kafka**：`worker.kafkaLoopbackHost` 只改写 Worker 连接 Broker 时遇到的回环主机，包括 Kafka 返回的 Leader 地址。原生 Data Sink 使用原始地址。该设置不会修改 CDP 配置。
- **凭证**：模型选项只表示配置了模型 ID。若提示凭证缺失，检查所用启动入口、`models[].apiKey` 或 `browser.cdpEndpoint` 引用与对应变量名，避免粘贴密钥或完整连接地址。
