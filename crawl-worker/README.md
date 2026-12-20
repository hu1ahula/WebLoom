# Crawl Worker

本地版从 JSON 文件读取一次采集任务，用 Pi RPC、原生 Code Mode 和官方 Playwright MCP 操作本机 Chrome。Worker 保存 Pi 原生会话和采集结果，通过标准输出实时报告进度与回执。运行它只需 Node.js 22.19+ 和已安装的 Chrome，无需调度平台、Docker、Kafka 或数据库。

## 运行本地示例

在项目的 `crawl-worker` 目录下运行。新环境首次安装使用 `npm.cmd ci --ignore-scripts`。已安装依赖时直接执行下面的命令。

```powershell
npm.cmd run demo
```

加上 `-- --headed` 可以看到独立的 Chrome 窗口。示例在回环地址的临时端口提供两页商品，点击详情时才加载随机价格。示例程序会把实际端口写入[示例任务](./examples/task.json)的副本。运行后服务关闭，示例中的网址仅在测试期间有效。

默认示例由本地 OpenAI 兼容测试服务返回预设的工具调用，实际执行 Pi、MCP、Chrome 与本地提交扩展。第一轮请求读取价格 Skill，接下来两轮用 Code Mode 分页采集，第四轮结束。演示检查 Skill 正文按需进入上下文，逐条校验 20 个商品的编号、标题和价格，核对两批回执和详情请求，检查模型请求中没有商品编号。真实模型如何选择 Skill 需在 `--live` 模式另行验证。

## 使用自己的模型

平台运行使用[统一配置](../docs/operations.md)，Control Plane 仅向容器注入当前模型、按需使用的 CDP 和提交参数。独立 CLI 不自动读取任何 `.env`。本地调试请在当前进程环境中显式提供 `CRAWL_MODEL_BASE_URL`（通常以 `/v1` 结尾）、`CRAWL_MODEL_ID` 和 `CRAWL_MODEL_API_KEY`。接口须支持 OpenAI Chat Completions、流式输出和工具调用。勿把平台整份 `.env` 传给 Worker。

- `npm.cmd run demo -- --live --headed` 让配置的模型处理同一个本地示例并核对结果。此模式会实际调用模型。
- **本地模板**：`npm.cmd run local -- .\examples\webscraper-laptops\task.json`。也可复制[示例模板](./examples/task.json)并修改采集要求。模板的 `metadata` 只填 `taskId`，[本地启动脚本](./scripts/run-local.ts) 每次生成新的 `runId`（UUID）和 `createdAt`，不改写模板。此命令使用配置的模型和提交目标，可能产生费用。
- **完整执行任务**：`npm.cmd start -- .\task-run.json`。需要纯 JSONL 输出时直接用 `node src/cli.ts .\task-run.json`。Worker 要求调用方提供完整的 `metadata`，缺少字段时在创建运行目录和启动 Pi 前退出。请勿把已有运行快照传给 `local`。
- `CRAWL_HEADLESS=false` 显示本地浏览器，非标准安装位置可设 `CRAWL_CHROME_PATH`。自定义任务设置 `CRAWL_CDP_ENDPOINT` 后改用远程 Chrome。示例始终使用本机浏览器，避免远端无法访问本地测试页。
- `npm.cmd test` 验证任务与批次校验、重复数据转交、Kafka 模拟回执、无浏览器提交、文本附件、浏览器取消及模型超时。使用本机回环端口和隔离的 Chrome。执行 `npm.cmd run check` 检查 TypeScript 类型。

## Docker 单任务运行

在 `crawl-worker/` 目录构建 Linux 镜像：

```powershell
docker build -t crawl-worker:0.7.0 .
```

镜像使用 Node.js 24 和锁文件中的生产依赖，以 `node` 用户（UID 1000）运行 `node src/cli.ts /input/task.json`。不包含 `.env`、Chrome、Skill、外部工具、示例、测试或历史产物。容器按完整任务执行一次，退出时返回 Worker 退出码。

准备好完整的 `task-run.json`（`metadata` 含 `taskId`、`runId`、`createdAt`）和独立的 `worker.env` 后，可用以下 PowerShell 命令模拟控制平台下发。运行会使用配置的模型和提交目标。

```powershell
$skills = (Resolve-Path .\skills).Path
$tools = (Resolve-Path .\tools).Path
$output = (New-Item -ItemType Directory -Path (Join-Path $PWD "runs\docker-$(New-Guid)") -Force).FullName
$id = docker create --init --env-file .\worker.env `
  --mount "type=bind,src=$skills,dst=/app/skills,readonly" `
  --mount "type=bind,src=$tools,dst=/app/tools,readonly" `
  --mount "type=bind,src=$output,dst=/app/runs" `
  crawl-worker:0.7.0
if ($LASTEXITCODE -ne 0) { throw '创建容器失败' }
try {
  docker cp .\task-run.json "${id}:/input/task.json"
  if ($LASTEXITCODE -ne 0) { throw '写入任务失败' }
  docker start -a $id
  if ($LASTEXITCODE -ne 0) { throw "Worker 执行失败，检查 $output 和容器输出" }
} finally {
  docker rm $id | Out-Null
}
```

- `worker.env` 放在版本控制之外，使用 Docker `--env-file` 的 `KEY=value` 格式，不要给值加引号。配置 `CRAWL_MODEL_BASE_URL`、`CRAWL_MODEL_ID`、`CRAWL_MODEL_API_KEY`。浏览器任务还需 `CRAWL_CDP_ENDPOINT`，镜像默认 `CRAWL_REQUIRE_CDP=true`，缺少地址时在调用模型前失败。地址要从容器内可达，`localhost` 指容器自身。
- 不使用外部工具或 Skill 时可分别省略 `/app/tools` 或 `/app/skills` 挂载及对应的路径解析。平台任务使用 `/app/skills/<名称>/SKILL.md`，旧版独立任务使用 `/app/skills/<名称>/<版本>/SKILL.md`。输入文件和 Skill 应允许容器用户读取，输出目录应允许 UID 1000 写入。每次执行使用独立的输出目录。
- 控制平台也可以用 Docker API 在创建容器后、启动前写入 `/input/task.json`，或直接只读挂载此文件。标准输出为 JSONL 事件。未挂载输出目录时，删除容器前要从 `/app/runs` 取回产物。会话可能包含敏感数据。
- 本机已用隔离网络内的模拟模型验证无浏览器任务、Skill 挂载、Code Mode 提交、结果取回及缺少 CDP 时的失败路径。远程 Browserless 的本地输出采集、模拟模型的真实 Kafka 提交已分别验证。

## 选择记录提交方式

`submit_records({sourceURL, records})` 的调用方式保持不变。Worker 从运行环境读取 `CRAWL_RECORD_SINK`；默认 `local`，每批直接追加到 `records.jsonl`。`npm.cmd run demo` 固定使用本地模式。自定义任务可通过以下进程环境变量配置 Kafka：

```dotenv
CRAWL_RECORD_SINK=kafka
CRAWL_KAFKA_BROKERS=localhost:9092
CRAWL_KAFKA_TOPIC=crawl.records
```

- `0.4.0` 起可选 `CRAWL_KAFKA_LOOPBACK_HOST=host.docker.internal`。Docker Desktop 下，将引导地址和 Kafka 元数据里的 `localhost`、`127.0.0.1`、`::1` 回环主机替换为宿主机，端口保持不变。多个 Broker 必须有可区分的地址或端口。地址已可达时无需设置。
- KafkaJS 2.2.4，当前支持可信网络中的 PLAINTEXT 连接。多个 `host:port` 用逗号分隔。提前创建非压缩（`cleanup.policy=delete`）主题；Agent 无权选择目标。缺少配置时启动失败；发送失败不会切换到本地。
- 每批一条消息，键为 `runId`，UTF-8 JSON 值为 `{version: 2, metadata, datasetId, submittedAt, sourceURL, records: [row, ...]}`，最多 1,000,000 字节。`records` 直接包含符合 Dataset 定义的业务对象，如 `[{"sku":"L001","price":8999}]`。v1 的 `{eventId, data}` 包装已移除，消费者应按 `version` 解析，勿用业务字段名判断版本。`metadata` 来自本次任务快照。按 `acks=-1` 等待同步副本确认，超时可能意味着接收状态未知。Kafka 模式不生成 `records.jsonl`，不提供文件上传到对象存储的能力。
- 回执仅包含 `count`（本批条数）、`total`（累计条数）和 `submittedAt`（提交时间）。批次仅用于传输和计数，无独立 ID。`result.json` 的 `sink`、`batches` 和 `records` 按实际目标及收到的成功回执统计。执行中断可能导致目标已接收但 Worker 尚未收到回执，可由下游根据运行、数据集和业务标识核对。Kafka 确认不代表数据库已写入。
- Worker 只校验并转交记录，不生成 `eventId`。相同标识的记录全部保留，[Data Sink](../data-sink/README.md) 将按每条记录一行追加到原始表，去重由外部流程处理。其他队列实现 [RecordSink](./src/records.ts) 的异步 `publish` 和可选 `close`，在 [sinks.ts](./src/sinks.ts) 注册。

## 按任务配置浏览器自动快照

在 [任务示例](./examples/task.json) 的 `capabilities.browser` 中设置 `snapshotMode`。以下是任务 JSON 片段。

```json
{
  "capabilities": {
    "browser": {
      "enabled": true,
      "snapshotMode": "none"
    }
  }
}
```

| `snapshotMode` | Playwright MCP 的行为 |
| --- | --- |
| `none` | 示例采用此值。导航、点击、等待后不自动生成页面快照，Agent 仍可用 `browser_snapshot` 主动查看页面。 |
| `full` | 开启自动快照，便于调试。省略字段时采用此值，兼容已有任务。 |

Worker 启动前会拒绝其他取值。浏览器启用时，该字段会传给 MCP 的 `--snapshot-mode`，对本机 Chrome 和配置 CDP 地址的任务采用同一逻辑。可在运行目录的 `task.json` 和标准输出的 `pi.start` 事件中核对配置。浏览器禁用时不启动 MCP。

自动生成的页面结构文件位于临时目录 `work/.playwright-mcp/`，随运行收尾清理。修改配置只对新启动的任务生效。

## 按版本挂载工具

`capabilities.tools` 中内置工具仍用字符串：`submit_records` 必选，`upload_file` 可选。省略整个字段时默认只有 `submit_records`。外部工具用 `{name, version}` 引用，例如：

```json
{
  "capabilities": {
    "browser": { "enabled": false },
    "tools": ["submit_records", { "name": "resolve_url", "version": "1.0.0" }]
  }
}
```

本地从 `tools/<name>/<version>/tool.ts` 读取；容器中对应 `/app/tools/<name>/<version>/tool.ts`。只加载本次任务选中的版本，不扫描目录，也不回退到其他版本。注册发生在 Pi 启动时。入口缺失、导入失败、定义名称不符等情况会在请求模型前结束任务。`tool.start`、`tool.end` 记录实际调用，版本保存在任务快照中。

- 工具名为小写字母开头的 1–64 位小写字母、数字或下划线，不能重复、覆盖内置工具或使用 `mcp__` 前缀。任务不能指定脚本路径、代码或启动命令。
- 一个入口默认导出一个 Pi `defineTool()` 定义，名称与目录一致，使用 TypeBox 对象参数。Worker 统一通过 Code Mode 暴露。示例 [resolve_url@1.0.0](./tools/resolve_url/1.0.0/tool.ts) 只解析链接，不访问网络：`await tools.resolve_url({ baseURL: 'https://example.org/list/', href: '../item/1' })` 返回 `https://example.org/item/1`。
- **只挂载经过审核的可信工具。** 工具模块在 Pi 子进程内执行，可访问该进程的文件、网络和环境变量。只读挂载用于防止改写工具文件，不提供代码沙箱。控制平台应按任务授权，只提供允许的工具版本及依赖。运行时不执行安装命令；只依赖现有环境的工具更新无需重建镜像。

## 自定义环境变量

[平台配置](../docs/operations.md#worker-自定义环境变量)声明可用变量，Task 独立选择，`capabilities.environment` 只传目标名称数组，省略视为 `[]`。平台创建容器时注入所选值。独立 CLI 使用调用方提供的环境，不读取 `.env`；所选变量缺失或为空时启动失败。旧镜像不支持该字段，使用前请从当前源码构建镜像。

可信 Tool 可在内部读取 `process.env` 并仅返回业务结果。平台不把变量清单、描述或值加入提示词，不提供读取环境的工具，Skill 不会自动取得执行权限。不要将凭证写入工具描述、参数、日志、异常、返回内容、采集记录或附件。Worker 对事件文本和失败原因按已知值脱敏；原始 Pi 会话可能保存工具返回，须限制访问。

## 按需加载 Skill

平台任务的 `capabilities.skills` 为名称数组。Control Plane 在启动前通过 Docker API 将各候选的最新文件写入 `/app/skills/<名称>/`，Docker Engine 自动解包，镜像不包含用户 Skill。独立 CLI 仍兼容旧格式 `[{"name":"product-price","version":"1.0.0"}]` 和示例版本目录。

```json
{
  "capabilities": {
    "browser": { "enabled": true, "snapshotMode": "none" },
    "skills": ["product-price"]
  }
}
```

1. Worker 禁用默认 Skill 发现，用 `--skill` 逐个指定所选 `SKILL.md` 的绝对路径。Pi 在本机解析文件头，首轮系统提示词仅列出名称、简介和路径。参见 [Pi 的 Skill 加载说明](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/skills.md#understand-how-skills-load)。
2. 模型按简介判断是否调用 `read`。读取后，正文作为工具结果进入后续上下文。名称数组允许读取所选目录内的 UTF-8 文本，包括脚本源码；不直接执行自带脚本，不开放 Shell，不授予额外 Tool 权限。旧版对象只允许入口与该版本 `references/` 下的 Markdown。长文件支持 `offset`、`limit` 分段读取。
3. 未选择 Skill 时不提供 `read`。成功读取时，标准输出的 `tool.end` 事件包含 `skill.name`、相对路径 `skill.file`；仅旧版输入另有 `skill.version`。读取的正文可在会话中查看。

同一名称只能选择一次。文件头中的 `name` 需与任务一致，`description` 应说明适用场景，且不能设置 `disable-model-invocation: true`。示例见 [product-price](./skills/product-price/1.0.0/SKILL.md)。缺失或不可用的 Skill 会在请求模型前报错。选中 Skill 只代表允许模型使用，必需的输出约束应放在任务和提交校验中。

## 当前版本的输入和产物

任务字段见 [task.ts](./src/task.ts)。Worker 接收的 `metadata` 必须包含 `taskId`、`runId` 和 `createdAt`（带时区的 ISO 8601 时间）。控制平台创建任务时分配 `taskId`，创建执行实例时分配 `runId` 并记录 `createdAt`。Worker 校验并沿用这三个值。旧执行任务中的 `attemptId`、`templateId` 和 `templateVersion` 仅在读取时兼容，不写入新快照或消息。0.6.0 的 `output` 使用 `datasetId`、`recordDescription`、`jsonSchema`、`acquisition`。[输入检查](./src/schema.ts)支持 Draft-07 子集和有界递归，业务记录根为对象。`acquisition` 以 `.` 表示子字段、`[]` 表示数组元素，父级说明覆盖后代；如 `reviews[].rating`。展示属性 `title`、`x-order` 不下发。提交时 Ajv 校验每条记录，任一不合格则整批拒绝。旧 `fields` 在读取时转换，保留旧 Schema 一致性检查；旧 `schemaVersion`、`identityFields` 不写入新快照、JSONL 或 Kafka 消息。浏览器关闭时可处理参数中的数据。主机列表用于入口、提交来源校验及任务指引，未实现浏览器网络层隔离。请将凭证留在运行配置中，任务、记录和来源 URL 会原样保存在本机。

`limits` 各项独立生效：填 `0` 关闭该项 Worker 限制，省略则采用默认值，负数和小数无效。例如 `"limits": { "maxTokens": 0 }` 仅取消累计 Token 上限，仍统计用量。

| 字段 | 限制 | 默认值 |
| --- | --- | ---: |
| `timeoutSeconds` | 任务时长（秒） | 300 |
| `maxRecords` | 已确认的提交总条数（含重复） | 100 |
| `maxTurns` | 模型轮数 | 30 |
| `maxTokens` | 累计 Token | 250000 |
| `maxFiles` | 附件数量 | 50 |
| `maxFileSizeMB` | 单个附件大小（MiB） | 5 |

关闭限制不影响任务停止条件、手动取消、每批 1–100 条的提交要求或外部服务自身的限制。

每次运行写入独立的 `runs/<时间戳>-<随机后缀>/`，终端显示实际路径。

| 文件 | 内容 |
| --- | --- |
| `task.json` | 保留调用方元数据，补齐默认值和输出 Schema 的快照 |
| `session.jsonl` | Pi 原生会话，包含系统提示词、模型消息、Code Mode 代码、工具结果和用量 |
| `records.jsonl` | 仅本地模式，业务字段在 `data` 中；记录包含 `taskId`、`runId`、`datasetId`、来源和时间，不再附加 `eventId` |
| `result.json` | 状态、结束原因、记录数、批次数、文件数、模型 `model`、轮数、`usage` 用量和 `cost` 费用 |

新任务的 `result.json` 用 `usage` 替代顶层 `tokens`。各字段按 Pi 每轮模型响应累加：`input` 为非缓存输入，`output` 为输出，`cacheRead` 和 `cacheWrite` 分别为缓存读取和写入，`totalTokens` 为累计总量。未上报的字段按 0 计。`limits.maxTokens` 仍按 `usage.totalTokens` 判断。标准输出中的 `model.response` 和 `run.end` 保留累计 `tokens`，`run.end` 同时包含 `usage`。

`result.json` 与 `run.end` 输出本次运行的模型和累计费用，`model.response` 输出截至当前轮的累计费用。例如：

```json
{
  "model": "deepseek-flash",
  "cost": { "currency": "USD", "total": 0.0272976, "source": "catalog" }
}
```

Worker 按模型 ID 查找 Pi 内置目录，遇到同名模型再按接口地址匹配。只把单价传给自定义 Provider，保持原有接口和凭证。按轮累计 Pi 返回的 `usage.cost.total`，`source` 表示费用来源：`catalog` 为目录估算，`provider` 为服务商上报，`mixed` 为两者混合。缺少可用价格或用量时，`source` 为 `unavailable`、`total` 为 `null`，采集仍正常执行。费用仅覆盖已收到的模型响应，不含浏览器、服务器等开销。目录单价随 Pi 版本更新，未按时段、折扣或代理加价调整，实际扣费以服务商账单为准。

Worker 用 `--session` 指定本次运行的会话文件。可用 Pi 的 `SessionManager.open` 读取，或在 Worker 目录执行 `.\node_modules\.bin\pi.cmd --export .\runs\<运行目录>\session.jsonl output.html` 手动导出。Code Mode 的嵌套调用可查 `toolResult.nestedCalls`，部分参数和错误可能被截断。原生会话可能包含网页内容和工具参数，分享前请检查敏感信息。若 Pi 在创建会话前启动失败，则没有会话文件。

正常取消或超时保留已提交的数据，结束时清理 `pi/` 和 `work/`。本地模式写入失败时尝试回退到本批之前的文件长度，强制终止进程可能留下不完整的末批。调用 `upload_file` 保存的 HTML、JSON、TXT 附件额外保留在 `artifacts/`。

`submit_records` 每批接收 1 到 100 条记录，整批通过来源、Schema 和数量校验后才发送。Worker 不保留历史记录索引，重复提交也会占用 `limits.maxRecords`。Pi 正常结束且至少提交一条有效记录时为 `completed`，零提交或执行错误为 `failed`。Ctrl+C 取消为 `cancelled`，超时为 `timeout`。令牌数按供应方上报值累计，可能为零。完成状态只反映执行和提交情况，无法证明站点全量覆盖。

本地实现使用 Pi 官方 RPC 入口和 stdin/stdout 传输，按 LF 解析事件，在 `agent_settled` 后关闭输入流并等待 Pi 退出。运行事件与批次回执实时输出，不另存日志。每次运行使用隔离配置和独立会话。当前 Worker 不支持恢复 Pi 对话或跨目录断点续跑，`checkpoint` 暂为 `null`。控制平台已能调度 Worker 并下发 Kafka 配置，MinIO 尚待接入。

## 执行单元

一个 Worker 执行一次有界任务：接收已经合并模板与参数的任务快照，启动 Pi，按需使用浏览器，提交结构化数据和文件引用，输出事件及执行摘要后退出。

本地 CLI 和 Docker 镜像共用 `src/cli.ts` 入口；一个 TaskRun 的执行尝试对应一个 Worker 实例。任务内容、tools/skills 和凭证在运行时提供，不按网站分别构建镜像。

平台组件、Worker 内部进程关系和 Docker 镜像构建边界见[架构图](../docs/architecture.md)。Supervisor、Pi、原生 Code Mode、Playwright MCP 与提交/上传工具打包为一个 Worker 镜像；Chrome 由独立的 Browserless 服务运行。

## 目标架构与后续模块

下文描述面向正式部署的设计。现阶段的可运行范围以上面的本地版说明为准。

### 1. 任务与配置加载

- 读取任务快照：任务/执行标识、目标与采集说明、起始位置、输出 JSON Schema、停止条件、tools/skills 和是否使用浏览器。
- 读取运行配置：模型、Browserless CDP、Kafka、MinIO 和工作目录；模型接口支持可配置地址与模型的 OpenAI 兼容接口。
- 校验必需配置，建立每次执行独立的工作目录，保存用于追踪的非敏感快照。
- 凭证从运行环境或受控配置读取，不写入提示词、普通日志或任务快照。

具体字段与接口在实现时定义并版本化。定时规则由控制平台解释，Worker 只接收一次待执行任务。

### 2. Pi 启动与生命周期管理

- Supervisor 通过官方 RPC 入口启动 Pi 子进程，订阅事件后发送任务。
- RPC 使用 stdin/stdout JSON 协议，Pi 的协议输出与诊断日志分别处理；首版无需另建 HTTP RPC 服务。
- 为每次执行准备隔离的 Pi 配置与会话目录，只配置任务需要的资源。
- 处理正常结束、启动失败、模型/工具错误、用户取消和超时，输出明确的终态与退出码。
- 限制执行时长、记录数量、模型调用等预算；限制由程序执行，同时写入任务说明。
- 结束时等待已发起的提交完成或记录明确失败，再关闭客户端、MCP 子进程和浏览器连接；取消时保留已确认的提交回执。

Pi 负责模型与工具循环、会话和上下文机制；Worker 负责外层生命周期和采集任务语义。Pi 空闲或停止不代表业务目标已经达到，更不代表结果已入库。

### 3. 上下文与 Skill 装配

- 上下文包含采集规则、任务目标、输出 Schema、采集说明、所选技能的可用信息、工具说明和停止条件。
- Skill 使用运行时提供的指定目录；按 Pi 的加载机制供本次任务使用。首版不实现技能市场或运行时安装依赖。
- 浏览过程中仅向模型提供必要页面观察、摘要、计数、游标和少量样本。
- 批量记录在 Code Mode 中处理并提交；通过标准输出发送回执和进度。

本地版保存 Pi 原生会话。Pi 对话恢复、浏览器页面恢复和数据提交状态恢复需要分别设计。

### 4. Playwright MCP 接入

- 使用官方 Playwright MCP 提供浏览器工具，不开发自定义 `browser.*` 工具集或 Playwright 代码执行器。
- 需要浏览器时，为任务配置一个 stdio MCP 子进程，通过 `--cdp-endpoint` 或等价配置连接 Browserless；不在 Worker 中启动本地 Chrome。
- Agent 调用 MCP 提供的导航、快照、点击、输入等工具；需要提取页面数据时使用相应 MCP 能力。
- 直接采用标准 MCP 工具接入，不增加单工具级隐藏或过滤逻辑。
- 不需要浏览器时，不启动 Playwright MCP。
- 配置调用超时并管理连接生命周期；连接地址中的认证信息不进入模型上下文。

Browserless 是远程浏览器服务，Playwright MCP 是运行在 Worker 侧的工具服务，两者不是同一个进程。旧版 `/v1/sessions/.../call` 自定义 HTTP 协议不适用于这条链路。

### 5. Code Mode

- 优先复用锁定版本的 Pi 原生 Code Mode 与 MCP 集成，不另写 Agent 循环或复制旧 QuickJS 执行器。
- 模型使用 JavaScript 串联 MCP 工具、处理返回结果并调用提交工具，不直接编写 Playwright API 代码。
- Playwright 对象和连接保留在 MCP 服务内部，Code Mode 不导入 Playwright、不接收 `Page` 对象。
- 根据 MCP 返回的内容块或结构化内容读取 JSON 数据，不能假设所有工具直接返回记录数组；结果读取方式在接入验证中确定。
- 嵌套工具调用可观测，返回模型的内容控制为摘要、计数和必要样本。

### 6. 批量数据提交

- 以 Pi 扩展注册可从 Code Mode 调用的批量提交工具。
- 根据任务的 JSON Schema 校验记录，补齐可信的任务、执行、数据集和来源等元数据。
- 同一批次重投时保留 `runId`、`datasetId` 和原始记录。重投可能产生重复行。
- 使用宿主侧 Kafka 客户端发送消息，按条数和消息大小限制批次，并处理背压与错误。
- 收到 Kafka 确认后才返回提交成功；向模型返回批次回执、计数和必要错误信息。

[跨服务联调](../data-sink/test/kafka-e2e.ps1)已用模拟模型验证真实 Kafka 提交、消费与入库。业务 Schema 由 Worker 校验，下游 Data Sink 负责逐条追加和消费位点管理。Kafka 接收与 PostgreSQL 入库分别记录。详见[数据流与存储约定](../docs/storage.md)。

### 7. 文件与产物上传

- 提供可从 Code Mode 调用的上传工具，将可读取的文件或内容写入 MinIO。
- 返回稳定对象引用、内容类型、大小和校验值；引用可以随结构化记录提交 Kafka。
- 文件先上传成功，再作为已就绪产物提交；上传失败应明确返回。
- 初期覆盖 HTML、图片及普通下载文件，设置文件大小、下载超时和工作目录限制。
- 区分 MCP 的本地输出和远程浏览器上的路径，不能把 Browserless 服务器路径当作 Worker 本地文件。

复杂视频下载和文件生命周期清理可在基础上传链路验证后实现。Kafka 和模型上下文不传递大文件二进制内容。

### 8. 事件、进度与执行摘要

- 转换 Pi RPC 与自定义工具事件，输出带任务/执行标识、序号和时间的结构化事件。
- `tool.start` 记录 `args`，包括 Code Mode 脚本和浏览器调用参数。`submit_records` 只记录 `sourceURL`、`recordCount`，`upload_file` 只记录 `format`、`size`（字节）。参数 JSON 超过 16 KiB 或命中常见账号密码特征时省略，`argsOmitted` 分别为 `size`、`credentials`。参数和脚本仍可能包含业务信息，不要在任务中写入凭证。
- `tool.start` / `tool.end` 通过 `id` 关联，带 `turn`，嵌套调用另有 `parentId`。Pi 提供耗时时，结束事件附带 `durationMs`。需重新构建并使用包含这些改动的 Worker 镜像，旧事件仍可查看。
- 至少覆盖启动、模型输出、工具调用、数据提交、文件上传、错误和结束；按模型实际返回记录 token 用量，费用需要有可核对的计价配置。
- 首版事件可以输出 JSONL，诊断日志走 stderr；后续控制平台接入事件出口，不把上报协议硬编码到采集工具中。
- 输出最终执行状态、结束原因、Kafka 已确认记录数/批次数、文件数、错误和未覆盖范围。
- 控制平台依据这些事实展示执行过程，实际入库数量由落盘服务提供。

## 一次运行的目标链路

```text
任务快照 + 运行配置
  → 校验、创建工作目录、装配上下文和 Skill
  → 配置 Pi、Code Mode、自定义提交/上传工具与所需 MCP
  → Supervisor 启动 Pi RPC，订阅事件并发送任务
  → Pi 调用 Playwright MCP；MCP 通过 CDP 连接 Browserless
  → Code Mode 整理采集记录，上传文件并取得引用
  → 提交工具校验并发送 Kafka，记录确认回执
  → Pi 停止，Supervisor 核对执行事实并输出摘要
  → 释放连接、关闭子进程并退出
```

无浏览器任务跳过 Playwright MCP 和 Browserless。文件上传仅在任务需要时使用。

## 本地代码组织

当前本地实现按以下方式组织。

```text
crawl-worker/
├─ src/
│  ├─ cli.ts                 完整执行任务入口
│  ├─ task.ts                任务与运行配置校验
│  ├─ context.ts             任务上下文与 Skill 装配
│  ├─ skills.ts              所选 Skill 路径与可读范围
│  ├─ tools.ts               按名称和版本加载挂载的 Pi 工具
│  ├─ supervisor.ts          生命周期、限制、取消与收尾
│  ├─ collector.ts           Pi 扩展，注册提交和本地文本附件工具
│  ├─ records.ts             批次校验、消息结构、提交与回执
│  ├─ sinks.ts               运行配置、适配器选择、本地 JSONL 追加
│  └─ kafka.ts               Kafka 生产者与批次发送
├─ scripts/run-local.ts      将本地模板转换为一次执行任务
├─ examples/task.json        本地示例模板
├─ skills/                   版本化技能说明
├─ tools/                    版本化工具模块（运行时挂载）
├─ test/                     针对协议、提交及生命周期的验证
└─ README.md
```

本地版采用 TypeScript/Node.js，Pi 与 Playwright MCP 依赖锁定版本。演示使用本机 Chrome。

## 实现顺序与验收

1. 已完成本地入口、Pi RPC 启停、事件输出、上下文与 Skill 加载，以及 Code Mode 调用 MCP、批量写入本地与文本附件保存的验证。
2. 接通 Playwright MCP → Browserless，验证导航、快照、交互以及取消后的资源释放。
3. 使用真实 Kafka 集群验证批次发送、消费及确认失败处理。
4. 接入 MinIO，验证文件上传、记录引用和失败反馈。

核心验收用例：给定一个列表页、采集说明和输出 Schema，Agent 通过 MCP 操作页面，采集约 20 条记录并分批提交 Kafka，实时输出事件和可核对的最终摘要。另验证配置错误、Schema 错误、提交失败、超时、取消和无浏览器任务。

Runtime 的范围止于一次任务的执行、结果提交和资源释放。定时与多任务调度、容器创建、Browserless 服务部署、Kafka 消费落盘、PostgreSQL 查询和工作台界面属于外部组件。

## 旧实现参考与资料

旧原型的批量校验、Worker CLI 和模拟模型回归见[目录迁移记录](../docs/migration.md)。当前 Pi Runtime 的验证入口见[运行本地示例](#运行本地示例)和[自动化测试](./test/)。

- [Pi RPC](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/rpc.md)
- [Pi MCP](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/mcp.md)
- [Pi Code Mode](https://github.com/earendil-works/pi/blob/main/packages/codemode/README.md)
- [Playwright MCP](https://github.com/microsoft/playwright-mcp)

项目内的依赖版本由 `package-lock.json` 固定。
