# Control Plane Go 后端

本目录为独立 Go 项目。提供 HTTP API、PostgreSQL 队列、单节点 Docker 调度、实时监控、执行控制、重启接管及可选 Cron。前端独立开发。参见[总体设计](../README.md)、[表结构](../data-model.md)、[开发进度](../progress.md)。

## 配置和启动

在工作区根目录使用 [start.ps1](../../start.ps1) 或 [start.sh](../../start.sh)。两个入口共用 [Launcher](../../launcher/)，读取 `config/config.yaml` 和同目录 `.env`，通过 `-config -` 和标准输入向独立的后端进程分发配置。受管后端不读取本目录的配置，也不再用旧环境变量覆盖收到的凭证。

| 操作 | Windows（PowerShell） | Linux / macOS（Bash） |
| --- | --- | --- |
| 仅离线检查后端模板 | `./start.ps1 -Config ./config/config.example.yaml -ControlPlane -Check` | `./start.sh --config ./config/config.example.yaml --control-plane --check` |
| 离线检查实际后端配置 | `./start.ps1 -ControlPlane -Check` | `./start.sh --control-plane --check` |
| 仅启动后端 | `./start.ps1 -ControlPlane` | `./start.sh --control-plane` |
| 按提交模式启动 | `./start.ps1` | `./start.sh` |

**正常启动会领取已有排队任务，可能产生费用。** 启动前核对服务实例和队列。按模式启动时，`kafka` 会先启动 Data Sink，消费消息、写库并推进位点；`local` 只启动后端。仅启动后端不会改变提交模式。配置、凭证、退出与排障见[运行指南](../../docs/operations.md)。

需要 Go 1.26.3+、自行提供的 PostgreSQL 数据库、可访问的 Docker Engine 和已构建的 `crawl-worker:0.7.0` 镜像。0.6.0 不支持平台下发的非空 Skill 名称数组。程序不会启动 PostgreSQL、创建数据库、拉取镜像或加载 Worker 目录的 `.env`。

### 独立部署兼容入口

以下为直接执行 Go 程序时的独立格式，仅在 `control-plane/backend/` 下使用，参考[独立配置测试样例](./test/testdata/standalone.yaml)。不要给 `go run` 传入工作区统一 YAML。

1. 在 `config.yaml` 的 `database` 填入 `host`、`port`、`name`、`user`、`password`、`sslmode`、`maxConnections`。可改用 `CONTROL_DB_PASSWORD` 环境变量覆盖密码。建议用独立数据库，远程连接优先使用 `verify-full`。`config.yaml` 和 `runs/` 已忽略，禁止提交。
2. 独立格式使用顶层 `auth.enabled`、`auth.username`、`auth.sessionTTL`，默认值与[统一启动](../../docs/operations.md#管理员登录)一致。管理员密码从 `ADMIN_PASSWORD` 进程变量或同目录 `.env` 读取，由独立后端按与 Launcher 相同的规则计算 SHA-256 小写十六进制摘要，再以 bcrypt（成本 12）加盐哈希。`server.listen` 必填，样例为 `127.0.0.1:8080`，只接受回环地址或 `localhost`。旧配置中的 `server.tokenEnv` 会被忽略。
3. 可在独立 `config.yaml` 同目录的 `.env` 中填写 `models[].keyEnv` 指定的模型密钥（示例 `CRAWL_MODEL_API_KEY`）。浏览器任务还需 `browser.endpointEnv` 指定的 CDP 地址（示例 `CRAWL_CDP_ENDPOINT`）。模型和 CDP 地址必须能从 Worker 容器访问。多个模型可使用不同变量名。含 `$` 或 `#` 的值建议用单引号包裹。不要提交 `.env`。
4. 启动时自动读取所选 `-config` 文件同目录的 `.env`，不向上搜索项目根目录。进程环境变量（含显式空值）优先于 `.env`，`CONTROL_DB_PASSWORD` 再覆盖 YAML 数据库密码。`.env` 缺失时按原配置运行，读取或解析失败时退出。修改文件后需重启后端。`-check` 和 `-migrate` 使用同样的加载规则；`-check` 校验配置、文件格式和管理员凭证，模型及浏览器凭证在任务入队及下发时检查。独立后端在顶层 `environment` 声明[自定义环境变量](../../docs/operations.md#worker-自定义环境变量)，格式与统一配置的 `worker.environment` 相同，启动与 `-check` 要求全部有值。统一模式只接收 Launcher 已解析的值。服务不会把数据库配置传给 Worker。

```powershell
go run ./cmd/server -check    # 离线校验配置，不连接数据库、Docker 或模型
go run ./cmd/server -migrate  # 显式执行迁移后退出，只需要数据库配置
go run ./cmd/server           # 启动 HTTP 服务和队列调度器
```

普通启动和 `-check` 会输出脱敏的「Worker CDP 配置」，仅显示来源、协议、目标类别和端口，不连接浏览器。若显示「进程环境变量（覆盖 .env）」且地址错误，在启动后端的同一 PowerShell 中执行 `Remove-Item Env:CRAWL_CDP_ENDPOINT -ErrorAction SilentlyContinue`（变量名以 `browser.endpointEnv` 为准）后重新检查。Docker Desktop 桥接模式访问宿主机隧道时使用 `ws://host.docker.internal:3000` 并保留原有路径和查询参数。回环地址指向容器自身。HTTP(S) 方式还需确认服务返回的 WebSocket 地址能从容器访问。

支持 `-config <路径>`。`-migrate` 使用 `control_plane_goose_version` 记录版本并执行全部待应用迁移，需要建表权限。001 创建三张控制平台表；[002](./migrations/002_dataset_records.sql) 新增 [Data Sink](../../data-sink/README.md) 使用的 `dataset_records` 表和索引。[003](./migrations/003_flatten_datasets.sql) 将数据集改为单 ID 主键，移除标识字段。[004](./migrations/004_dataset_json_schema.sql) 将旧字段数组转换为 `datasets.json_schema`，不改写历史快照和原始记录。普通启动检查 003 的快照解析函数和 004 的新列，不自动迁移。**启动后会立即消费已排队的 Run**，真实模型可能收费。首版只运行一个后端实例。Ctrl+C 停止 HTTP、调度和监控，已启动的 Worker 继续在 Docker 中执行，服务下次启动时接管。保持相同的数据库、Docker Engine 和 `runsDir`，避免旧容器丢失关联。

### 从 002 或 003 升级至 004

1. 由用户核对目标数据库、`control_plane_goose_version` 的已应用版本和待执行迁移。确认账号具备修改表、创建函数和索引的权限。
2. 停止 Control Plane 和 Data Sink，确认没有在途 Worker 或其他写入，完整备份数据库。停止后端不会自动终止已启动的容器。003 删除 `identity_fields`，004 引入嵌套结构，无法无损自动降级，回退需要恢复相应备份。
3. 确认目标 Docker 主机已有 `crawl-worker:0.7.0`，将统一配置的 `worker.image`（独立格式为 `docker.image`）改为该标签。
4. 完成以上检查后，由用户在工作区根目录显式执行 `./start.ps1 -Migrate` 或 `./start.sh --migrate`。核对版本、ID、定义、任务关联、历史快照和原始记录归属，再按提交模式启动配套服务及前端。

原 V1 保留 ID。V2 起按原 ID 与版本确定性生成独立 UUID，名称追加 `_V2` 等后缀，任务外键同步更新。`task_runs.task_snapshot` 和 `dataset_records` 不改写；`run_dataset_id(task_snapshot)` 解析历史归属，旧排队任务仅在下发时转换副本。

## API

`GET /healthz` 公开返回 PostgreSQL 和 Docker 的可用状态。默认开启[单管理员会话认证](./internal/api/auth.go)，下列三个认证接口之外的所有 `/api` 请求均须携带有效会话，包括 SSE、产物下载及导出；未登录返回 401。浏览器通过同源 `/api` 代理发送请求，保留跨站写入保护。普通业务请求体为 JSON，最大 1 MiB；Skill 文本保存与上传另设容量限制。列表支持 `limit`（默认 20，最大 100）和 `offset`。

- `GET /api/auth/session`：返回 `{enabled,authenticated}`，仅已登录时附带 `username`、`expiresInMs`（剩余毫秒）。
- `POST /api/auth/login`：接受 `application/json` 的 `{username,passwordSha256}`（最多 4 KiB）。`passwordSha256` 是原密码 UTF-8 字节的 SHA-256 摘要，以 64 个小写十六进制字符表示。密码不裁剪、不做 Unicode 规范化。旧 `password` 字段返回 400；摘要可重放，部署时须使用 HTTPS，禁止记录请求体。成功返回会话状态并设置 `webloom_session` Cookie，路径 `/api`，HttpOnly、SameSite=Strict，TLS 或代理设置 `X-Forwarded-Proto: https` 时附加 Secure。失败返回 401；并发校验或连续 5 次失败后的 1 分钟内返回 429。关闭认证时登录返回 403。
- `POST /api/auth/logout`：销毁当前会话，清除 Cookie，返回 204。会话仅保存在单个进程内，最多 32 个，超限淘汰最早到期者。重启全部失效；退出或到期会取消关联请求上下文，包括活动 SSE。

| 接口 | 用途 |
| --- | --- |
| `GET /api/overview/live` | 平台时间、当前执行状态数、今日完成/失败/超时数、定时开关及下一次触发时间最早的五个任务 |
| `GET /api/overview/stats` | 所选时段汇总、入库与 Token 趋势、模型用量 |
| `POST /api/datasets`、`PUT /api/datasets/:id` | 创建、原地完整更新。已被任务（含软删除）或执行引用时只允许修改数据集名称、描述及字段显示名 `title`；改变字段结构、描述或顺序返回 409 |
| `GET /api/datasets`、`GET /api/datasets/:id` | 数据集列表、详情，附带 `locked`、`taskCount` 和 `totalCount`。列表支持 `q` 搜索名称。复制时仅取名称、描述和字段重新 POST 创建 |
| `GET /api/datasets/:id/tasks` | 分页列出当前关联的未删除任务，返回 ID、名称、启用状态、创建时间和 `totalCount` |
| `DELETE /api/datasets/:id` | 删除未引用的数据集；存在引用时返回 409 |
| `GET /api/datasets/:id/records` | 按数据集跨执行分页查询原始行 |
| `GET /api/datasets/:id/records/tasks` | 有入库数据的任务选项，按任务 ID 取最近一次对应快照中的名称 |
| `GET /api/datasets/:id/records/runs` | 有入库数据的执行选项，可选 `taskId`，按创建时间倒序 |
| `GET /api/datasets/:id/records/export` | 按相同条件流式下载 CSV 或 JSONL |
| `POST /api/tasks`、`PUT /api/tasks/:id`、`DELETE /api/tasks/:id` | 创建、完整替换、软删除任务，历史 Run 保留 |
| `GET /api/tasks`、`GET /api/tasks/:id` | 任务列表、详情；均返回单个下次计划触发时间 `nextRunAt`，没有可用时间时为 `null` |
| `GET /api/task-options` | 已配置的 `models[].id`、`environment: [{name, description}]`（不含值和来源）、`scheduler.cronEnabled` 及实际生效的 `scheduler.timezone`（默认 UTC），不探测外部服务 |
| `POST /api/tasks/:id/run` | 手动创建独立 Run，返回 HTTP 202 和 `{runId,status}` |
| `GET /api/runs`、`GET /api/tasks/:id/runs`、`GET /api/runs/:id` | 执行列表、单任务历史、含快照的执行详情；两个列表支持 `?status=queued` 等单状态筛选，排队列表按领取顺序展示 |
| `POST /api/tasks/:id/enable`、`POST /api/tasks/:id/disable` | 启停此任务的定时触发，保留已入队执行与手动执行能力 |
| `POST /api/runs/:id/cancel` | 排队直接取消；启动或运行中进入 `cancelling`；重复请求保持该状态；已结束返回 409 |
| `POST /api/runs/:id/rerun` | 仅允许终态 Run，按**当前 Task 定义**创建新手动 Run，返回 202；原任务已删除时返回 404 |
| `PATCH /api/runs/:id/priority` | 仅排队时允许，请求体 `{"priority":10}`；数值越大越先执行，不修改原 Task |
| `GET /api/runs/:id/records` | 按 Run 分页查询 PostgreSQL 中的原始记录和实际入库行数 |
| `GET /api/runs/:id/progress` | 最新进度：状态、时长、轮数、Token、估算费用、提交数、工具、错误、最新序号和已检测到的缺失序号数 `missing` |
| `GET /api/runs/:id/events` | 按发生顺序分页读取事件，支持 `limit`、`offset` |
| `GET /api/runs/:id/stream` | SSE，支持 `Last-Event-ID`，见下文 |
| `GET /api/runs/:id/session` | 执行结束后分页读取用户指令、助手回复、工具调用和返回文本；不提供原始会话文件、隐藏推理、系统消息及供应商元数据 |
| `GET /api/runs/:id/artifacts`、`GET /api/runs/:id/artifacts/:file` | 可下载文件列表及附件下载。执行中仅开放事件文件；结束后包括任务、结果、记录和文本附件 |

[概览接口](./internal/api/overview.go)均返回 `asOf` 和调度时区 `timezone`（未配置时为 UTC）。实时接口的 `today` 是今日零点，`counts` 区分 `running`、`starting`、`cancelling`、`queued` 和今日结束的 `completed`、`failed`、`timeout`。`cronEnabled` 关闭时 `upcoming` 为空数组；开启时按 `task.Next()`、任务 ID 升序取前五项，每个任务只出现一次。

- 统计接口 `range=today|yesterday|7d|30d|custom`，默认 `7d`。自定义另传 `start=YYYY-MM-DD&end=YYYY-MM-DD`，含首尾且最多 90 天，不允许未来日期。非法范围返回 400。含今天时截止 `asOf`。`from/to` 表示带时区的左闭右开区间。
- [单条聚合查询](./queries/overview.sql)分别计算执行和记录，返回所选时段的 `current`、按 `grain`（`hour` 或 `day`）补齐的 `series` 和按 Token 降序排列的 `models`。`current` 中的完成、失败、超时次数用于计算成功率。执行按 `finished_at` 归属，四类终态都计入用量。`tokens` 取 `result.usage.totalTokens` 或旧 `result.tokens`；`cost` 取美元 `result.cost.total`。两者均含 `total`、`known`、`missing`。仅 `current` 包含费用，`series` 只返回 `at`、`records`、`tokens`，`models` 只返回 `name` 和 `tokens`。没有执行时合计为零，有执行但全部未知时为 `null`。
- `records` 按 `submitted_at` 统计已入库原始行，包含重复、未结束或未成功执行的记录。直接按时间分组，不关联数据集或读取记录正文、执行归档。详见[概览交互](../frontend/pages.md#7-概览仪表盘)。

任务列表支持 `q`（任务名称字面子串，忽略大小写）、`datasetId`、`scheduleType` 组合筛选。`manual` 为无 Cron，`scheduled` 为已启用的定时计划，`paused` 为已暂停的计划。全局调度关闭时分类不变，`nextRunAt` 为空。列表按创建时间和 ID 倒序，每项增加 `datasetName`、`totalCount` 和最近创建的 `latestRun`（`id`、`status`、`createdAt`、`finishedAt`，从未执行为 `null`）。空页返回 `[]`。

执行和重跑接口均创建 `manual` 执行，包括工作台以外的 HTTP 调用；Cron 创建 `scheduled` 执行。`api` 是数据库允许的筛选值，当前没有单独将执行标为 `api` 的入口。

执行列表和单任务历史支持组合筛选：`q` 按快照任务名称或 Run ID 做不区分大小写的子串匹配（最多 200 字），`status`、`triggerType`（`manual` / `scheduled` / `api`）、`from` 和 `to`（带时区 RFC3339，含起点、不含终点）。`timeField` 默认为 `createdAt`，传 `finishedAt` 时按结束时间筛选，排序仍默认按创建时间倒序。保持数组响应，每行附带 `taskName`、筛选后总数 `totalCount`，活动执行有内存事件时附带 `progress`。空页为 `[]`。

`GET /api/runs/:id/records?limit=20&offset=0` 需要已应用 002 和 `dataset_records` 的 SELECT 权限。返回 `{total,items:[{data,submittedAt}]}`，按提交时间、JSONB 内容升序，保留重复行；同批内没有原始序号。`total` 为数据库行数，与 Worker 已确认提交数独立。持续写入时计数和页面内容可能短暂不同。`local` 模式的记录使用产物下载接口。

`taskCount` 仅统计当前未删除的关联任务，即使数量为 0，历史执行或软删除任务也可能使 `locked` 为真。接口使用 `jsonSchema`，支持 [Draft-07 子集](../data-model.md)。`title` 和 `x-order` 仅用于展示。Worker、采集记录和导出仍以属性键为准。

### 数据查看

`GET /api/datasets/:id/records` 使用 `run_dataset_id(task_snapshot)` 确定归属，需完成迁移 004 和具备原始表 SELECT 权限。返回 `{total,items:[{data,submittedAt}]}`，不返回任务、执行快照等额外信息。按提交时间倒序、执行 ID 倒序、业务 JSONB 升序排列，保留重复和非成功执行已入库的行。使用 `limit` 和 `offset` 分页，查询期间新增数据可能使分页偏移。

- 可选 `taskId`、`runId`、`from`、`to`（按提交时间，含起点、不含终点，带时区 RFC3339）。`q` 对业务字段值做不区分大小写的字面量子串搜索，最多 200 字；大数据集建议同时限定时间。数据集、任务、执行选项分别支持按名称、名称或任务 ID、执行 ID 搜索，也支持分页。
- 导出使用同一组筛选条件，`format=csv|jsonl`，`scope=all|page`（默认 all，仅 page 使用分页参数）。`fields` 按逗号分隔列名，默认全部业务字段，按需加入 `__submittedAt`。导出按请求时的数据重新查询，单条 SQL 流式读取，最长 10 分钟。CSV 含 UTF-8 BOM，可能触发电子表格公式的文本前加单引号。JSONL 保留数字精度和完整层级。CSV 中对象和数组作为 JSON 文本写入单元格。

### 创建请求示例

示例请求体使用同一字段 `sku`。创建 Dataset 后，用返回的 `id` 替换 Task 示例中的占位符。

```json
{
  "name":"产品", "description":"一条商品记录",
  "jsonSchema":{"type":"object","additionalProperties":false,"required":["sku"],
    "properties":{"sku":{"type":"string","minLength":1,"description":"商品编号"}}}
}
```

```json
{
  "name":"读取商品参数", "datasetId":"<Dataset UUID>",
  "definition":{
    "instruction":{"goal":"提交参数中的商品编号","scope":"仅限参数","strategy":"直接读取 sku","completionCriteria":"提交后结束","entryURLs":[]},
    "parameters":{"sku":"sku-1"}, "acquisition":{"sku":"读取 parameters.sku"},
    "capabilities":{"browser":{"enabled":false}},
    "model":{"id":"deepseek-flash"}, "limits":{"timeoutSeconds":120,"maxRecords":1}
  }
}
```

`definition.capabilities.environment` 可传已声明的目标名称数组，默认 `[]`。保存、入队和装配时校验，不接受任意宿主机变量或直接传值。快照只固定名称，创建容器时从当前配置注入所选值，详情见[数据模型](../data-model.md)。

快照在入队时生成，非敏感模型 ID 暂存在 `result.model`，启动时按 ID 查配置。原始会话、附件、事件、任务输入都可能含业务敏感信息，须限制归档目录和 API 访问。

### 记录提交目标

[统一配置](../../config/config.example.yaml)要求显式选择 `worker.recordSink`。`local` 模式将记录保存在 `runs/<runId>/records.jsonl`，`test/laptops-e2e.ps1` 使用该模式。`kafka` 模式共用 `kafka.brokers` 和 `kafka.topic`，Docker Desktop 访问宿主机可设置 `worker.kafkaLoopbackHost: host.docker.internal`。独立格式仍使用 `recordSink.type` 与 `recordSink.kafka`。

集群和 Topic 应与 Data Sink 一致。Worker 必须能访问引导地址及 Kafka 公布的各 Broker 地址；地址已可达时省略 `worker.kafkaLoopbackHost`。该可选映射从 Worker 0.4.0 起支持，仅替换回环主机名，保留端口。当前使用可信网络 PLAINTEXT。目标通过 Worker 环境变量下发，不进入任务快照，启动新容器时取当前配置。Kafka 模式不生成 `records.jsonl`，发送失败不回退；`result.records` 表示已确认提交量，实际入库按 `run_id` 另查。详见 [Data Sink 联调说明](../../data-sink/README.md#7-开发顺序与验收)。

## Skill 管理

正常启动时，统一入口使用 Launcher 指定的 `control-plane/backend/` 工作目录，独立入口要求配置文件位于 `control-plane/backend/`，两者均定位到同级 `control-plane/skills/`。目录不存在时创建，不存入 Git。独立配置用顶层 `skills`，统一配置用 `controlPlane.skills`，字段相同。四项上限依次为 `maxEditSizeMB`、`maxFileSizeMB`、`maxTotalSizeMB`、`maxAssemblySizeMB`，默认 1、10、20、50 MiB，取值满足 `1 ≤ 编辑 ≤ 文件 ≤ 单个 Skill ≤ 单次装配 ≤ 1024`。单个 Skill 最多 200 个文件、10 层子目录。

`<name>/SKILL.md` 的 Frontmatter 必须有与目录一致的 `name` 和非空 `description`（最多 1024 字符）。名称允许 1–64 个小写字母、数字和非连续的内部连字符，避开系统保留名。不要设置 `disable-model-invocation: true`。通过目录扫描发现，不需要导入数据库。所有接口受平台认证开关控制，关闭时允许匿名读写，仍检查跨站请求、路径和文件类型。

| `/api/skills` 下的接口 | 请求与响应 |
| --- | --- |
| `GET /api/skills?q=&limit=20&offset=0` | 按名称、描述搜索；返回 `{items,total}`，元数据含 `name,description,valid,issues,updatedAt`，时间指入口修改时间 |
| `POST /api/skills`、`GET /:name`、`DELETE /:name` | 以 `{name,description}` 创建、查看元数据、删除。被未删除 Task 或待分发 Run 引用时删除返回 409 |
| `GET /api/skills?all=true` | 一次获取全部元数据，保留 `{items,total}` 结构，可用 `q`，不可与 `limit` 或 `offset` 同时使用 |
| `GET /:name/tree` | 文件树返回节点数组，类型为 `file` 或 `directory` |
| `GET /:name/files?path=SKILL.md`、`PUT /:name/files` | 返回 `{path,content,size,hash}`。保存提交 `{path,content,hash}`，原始字节摘要不匹配返回 409。只编辑 UTF-8 文本 |
| `POST /:name/files`、`DELETE /:name/files?path=...` | `{path,type}` 创建；删除文件或空目录，入口不能直接删除 |
| `POST /:name/rename` | `{from,to}` 在同一 Skill 内移动，不覆盖现有目标，不移动入口 |
| `POST /:name/upload?path=...`、`GET /:name/download?path=...` | 上传新文件、下载附件，允许普通二进制文件 |
| `POST /import`、`GET /:name/export` | 管理页导入单个 ZIP；新建编辑器首次保存提交单独的 `SKILL.md`，受 `maxEditSizeMB` 限制。成功返回 201 及元数据，不覆盖已有目录；导出带名称目录的 ZIP |

上传、导入使用 `multipart/form-data`，仅一个 `file` 字段。ZIP 可在根部放入口或包含一个与 `name` 相同的顶层目录。所有路径均为 Skill 内部相对路径，使用 `/`。不接受越界、链接和特殊文件，隐藏文件及临时文件不参与分发。文件冲突返回 409、容量超限返回 413、非文本编辑返回 415。

Task 设置 `definition.capabilities.skills: ["product-price"]`，不选时省略或传 `[]`。入队固定名称，创建容器前打包最新内容，上传至 `/app/skills` 后才允许启动。装配失败不会静默跳过。修改本地目录不影响已装配的 Worker。候选、成功读取的 `tool.end.skill` 和实际执行结果相互独立。详见 [TDD](../skill-tdd.md) 和 [Worker 读取范围](../../crawl-worker/README.md#按需加载-skill)。

## P1 运行约定

### 监控

Worker 的 stdout 经 Docker Logs API 持续读取。只接收匹配 `runId` 和 `taskId` 的已知事件，要求时间戳有效、`seq` 大于已归档的最大序号，过滤异常或超过 64 KiB 的行，屏蔽已配置密钥及常见令牌。stderr 独立丢弃，不把原始内容写入服务日志。`events.jsonl` 由平台追加，断线时回读 Docker 保留的历史并按 `seq` 去重。Docker 日志驱动需支持 `docker logs`，轮转过早可能缺失历史。`missing` 只统计已观察到的序号间隙。旧 P0 运行没有事件归档，仍可查询摘要。

工具事件可带 `id`、`parentId` 和 `turn`。`tool.start` 可含 `args`（参数对象或提交、文件摘要）；`argsOmitted` 为 `size` 或 `credentials` 时表示未记录参数。`tool.end` 可带 `durationMs`，保留 `ok`、错误和回执。历史事件、SSE 和事件文件使用同一份归档，不从原始会话补取参数。工具参数可能包含业务数据和脚本，需限制访问。

浏览器可通过 `fetch` 流式读取 SSE。事件 `worker` 的 `id` 为 Worker 原始 `seq`，重连传 `Last-Event-ID: 12` 只读后续事件。`status` 发送平台状态，收到终态后关闭连接。客户端单独读取文件，慢连接不会阻塞日志接收。信息展示不作为成功判据。

[会话接口](./internal/api/session.go)沿用 `limit`、`offset` 和数组响应。`user` 支持字符串和文本块；`assistant` 提供 `turn`、`text`、`stopReason` 及可选 `calls`；`toolResult` 通过 `id` 和 `tool` 对应调用，提供 `text` 与 `isError`。仅提取可见文本和顶层工具调用，不返回图片、工具内部详情或隐藏推理。普通参数最多 16 KiB，每条最多 64 次调用；参数过大或命中凭证特征时标记 `argsOmitted`。初始用户指令保留至单行读取上限，后续文本最多 64 KiB；超长文本或消息行超过 1 MiB 时以 `truncated` 标识。会话可能含采集页面和业务信息，仅限可信本机访问。

### 取消、超时与恢复

- 执行中的取消由调度器检查数据库状态，Docker Stop 发送 SIGTERM，10 秒未退出由 Engine 强制终止。启动前复查状态。终态写入与取消竞争时，已提交的取消请求优先。能取得的部分记录和文件仍归档。
- 创建及任务注入限时 60 秒，启动请求限时 30 秒。执行外层时限为任务 `timeoutSeconds`（省略按 300 秒）加 15 秒；显式 `0` 关闭执行时限。每次收集限时 5 分钟，最多尝试三次。Worker 文件保留原值，平台终态以 API `status`、`result` 为准，包括平台超时、OOM 和用户取消。
- 启动时及运行中约每 15 秒核对数据库与带标签容器。按标签、名称和容器 ID 核验，接管存量容器并计入全局并发。只重新排队确定未关联、未启动的 Run。已关联容器丢失时检查归档，缺少有效信息则失败，不自动重跑。未匹配的容器保留供检查。Docker 不可用时暂停核对，不凭连接异常宣布容器丢失。
- `.collected` 是平台内部归档完成标记，记录退出信息以恢复未提交的终态。收集失败保留容器，结果写入失败后重新核对。接管不恢复 Agent 会话或网页操作。

### 定时触发（默认关闭）

**启用前核对已有任务，自动采集可能产生费用。** 在[统一配置](../../config/config.example.yaml)已有的 `controlPlane.scheduler` 下修改以下两项，保留原有并发和轮询设置：

```yaml
controlPlane:
  scheduler:
    cronEnabled: true
    timezone: Asia/Shanghai
```

- **服务配置**：全局开关和时区在启动时加载，修改后需重启服务。省略时区使用 UTC。直接运行 Go 后端的独立格式使用顶层 `scheduler`。
- **任务配置**：全局开启后，每个整分钟从数据库读取未删除且启用的五段 Cron 计划，例如 `0 8 * * *` 表示每日 08:00。编辑任务计划或暂停、恢复定时无需重启。
- **触发条件**：入队前复查任务版本。已有排队、启动、运行或取消中的 Run 时跳过本次，不补停机期间错过的触发。任务接口按查询时刻计算 `nextRunAt`，仅表示下一次计划时间；无计划、已暂停或全局关闭时为 `null`。

## 真实采集验收（PowerShell 7.4+）

[脚本](./test/laptops-e2e.ps1) 从本机 API 创建 Dataset、Task 和 Run，采集 Web Scraper 测试站前三件笔记本商品。**只有 `-Live` 会发起新采集，写入真实数据库并可能产生费用。** 每次会新增独立记录，不删除历史数据。脚本不负责启动 PostgreSQL、迁移数据库、启动 Browserless 或拉取镜像。

在 `backend/` 目录执行，以下启动方式二选一：

```powershell
# 后端尚未运行：编译并启动本地后端，随后执行采集
.\test\laptops-e2e.ps1 -StartServer -Live

# 后端已经运行：直接调用本机接口
.\test\laptops-e2e.ps1 -Live
```

`-StartServer` 通过 `start.ps1 -ControlPlane` 检查并启动，默认使用 `config/config.yaml`，可用 `-Config` 指定另一份统一配置。必须选择 `worker.recordSink: local`，提前配置模型和容器可达的 CDP 地址。启用认证时脚本交互式询问工作台管理员凭证，后续通过会话 Cookie 调用本机 API，不自动改写回环地址。后端会领取已有排队任务，脚本结束后继续运行。已有服务请勿重复启动。

默认端口 `8080`、模型 `deepseek-flash`、归档目录 `backend/runs/`。自定义值通过 `-Port`、`-Model`、`-RunsDir` 指定，须与后端配置匹配。Docker CLI 需连接后端使用的同一个 Engine。脚本轮询状态，核对快照、4 个归档文件、1 批 3 条不同商品、执行摘要及容器回收。成功时只检查会话文件非空；零记录失败时，在本地会话中匹配回环地址拒绝连接的错误，不打印会话原文。成功时展示商品与模型用量。

默认等待 420 秒，可用 `-WaitSeconds` 调整。超时不会取消后台任务。保留脚本输出的 Run ID，使用以下命令重新验收已有结果，不会重新提交：

```powershell
.\test\laptops-e2e.ps1 -RunId '<已有的 Run UUID>'
```

## 验证

所有 `*_test.go` 文件都放在 `test/`，模拟模型放在 `test/testdata/`。普通离线测试前确认 `CONTROL_TEST_DOCKER`、`CP_KAFKA_E2E_MODE`、`SINK_E2E_MODE` 和 `CRAWLER_E2E_DIR` 未启用。从 `backend/` 运行 `go test ./test/...` 可单独执行测试，`go test ./...` 同时检查所有包能否编译。

```powershell
go test ./...
go vet ./...
# 可选：使用本机镜像、两个临时容器和内部网络，不连接真实数据库或模型
$env:CONTROL_TEST_DOCKER = '1'
try { go test -count=1 -run TestDockerWorker -v ./test } finally { Remove-Item Env:CONTROL_TEST_DOCKER }
```

迁移位于 `migrations/`，业务 SQL 位于 `queries/`。修改 SQL 后使用 sqlc v1.31.1 执行 `sqlc generate`、`sqlc vet`，再运行 Go 测试。已包含生成文件，普通编译不需要安装 sqlc。默认 API 测试使用 pgx 替身，不验证真实数据库的 SQL 执行、事务锁或权限。
