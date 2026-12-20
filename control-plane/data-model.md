# Control Plane 数据定义（首版）

本文描述迁移至 [004](./backend/migrations/004_dataset_json_schema.sql) 后的结构。[001](./backend/migrations/001_init.sql) 创建三张控制表，[002](./backend/migrations/002_dataset_records.sql) 增加原始记录表，[003](./backend/migrations/003_flatten_datasets.sql) 取消数据集版本和标识字段，004 将字段数组转换为 JSON Schema。迁移由用户显式执行，普通启动只检查所需结构。

| 表 | 职责 | 关联 |
| --- | --- | --- |
| `datasets` | 定义采集记录的结构，Dataset 即 Schema | 同一数据集可供多个任务引用 |
| `tasks` | 定义采集逻辑、参数和定时规则 | 每个 Task 通过 ID 引用一个 Dataset |
| `task_runs` | 持久执行队列、执行快照和结果 | 每个 Task 可创建多个 Run，每个 Run 表示一次执行请求，可能在容器启动前取消或失败 |

采集记录独立存储在 [002_dataset_records.sql](./backend/migrations/002_dataset_records.sql) 定义的 `dataset_records` 中。每行只保存 `run_id`、`data`、`submitted_at`。通过 `run_id` 关联 `task_runs`，调用 `run_dataset_id(task_snapshot)` 获取数据集 ID。新快照直接使用 `output.datasetId`，历史快照按 003 的映射解析。只建 `run_id` 普通索引，无主键或唯一索引，查询结果允许重复。迁移由 Control Plane 管理，记录写入由 Data Sink 负责，见[原始数据存储约定](../data-sink/README.md#5-原始数据存储约定)。

## 1. `datasets`：数据结构

主键为 `id`。数据集可直接编辑；被 Task 引用（含软删除）或存在历史 Run 时，锁定字段结构并禁止删除，数据集名称、描述和各字段的显示名 `title` 仍可修改。字段名、类型、必填约束、字段描述和顺序均受保护。需要不同结构时复制定义并创建独立数据集。任务保存与数据集更新、删除在事务中锁定同一 Dataset 行，避免校验期间字段发生变化。

| 字段 | PostgreSQL 类型 | 约束 / 默认值 | 含义 |
| --- | --- | --- | --- |
| `id` | `UUID` | 非空 | 数据集标识，对应 `output.datasetId` |
| `name` | `VARCHAR(200)` | 非空 | 数据集名称 |
| `description` | `TEXT` | 非空 | 单条记录的业务含义，对应 `output.recordDescription` |
| `json_schema` | `JSONB` | 非空 | Draft-07 子集，API 名为 `jsonSchema`，根为非空对象定义 |
| `created_at` | `TIMESTAMPTZ` | 非空 | 创建时间 |
| `updated_at` | `TIMESTAMPTZ` | 非空 | 最后更新时间 |

[004](./backend/migrations/004_dataset_json_schema.sql) 将原字段数组转换为 `json_schema`。旧 `label` 转为 `title`，必填字符串保留 `minLength: 1`，旧数组使用 `items.type: string`，保留字段描述、顺序和必填规则。业务记录、任务和历史快照保持原样。升级与备份要求见[后端迁移说明](./backend/README.md#从-002-或-003-升级至-004)。

- 对象必须有非空 `properties` 且 `additionalProperties: false`。字段名匹配 `^[a-zA-Z][a-zA-Z0-9_]{0,63}$`。`required` 表示必须出现。数组以单一 `items` 定义同类元素，可递归。根深度为 0，属性及数组元素每层加 1，最深 10，累计最多 4096 个属性。
- 标量支持 `string`、`integer`、`number`、`boolean` 及同类型非空枚举 `enum`。支持 `minLength/maxLength`、`minimum/maximum`、`minItems/maxItems`。`required` 只检查字段是否存在，非空需设 `minLength` 或 `minItems`。不支持 `null`、`$ref`、联合类型、组合或条件语法、动态属性及正则。
- `title` 为可选显示名，最多 100 字。`x-order` 指定同层全部字段的顺序，直接调用 API 省略时按键名排序。两者仅展示，均不下发 Worker。`description` 描述字段业务含义，参与采集。

### 嵌套数据示例

下例可作为 `POST /api/datasets` 的请求体。一个商品是一条记录，规格用对象表示，评价用对象数组表示。

```json
{
  "name": "商品信息",
  "description": "一条记录代表一个商品及其规格和评价",
  "jsonSchema": {
    "type": "object",
    "additionalProperties": false,
    "properties": {
      "title": { "type": "string", "title": "商品名称", "minLength": 1 },
      "specifications": {
        "type": "object",
        "additionalProperties": false,
        "properties": {
          "display": {
            "type": "object",
            "additionalProperties": false,
            "properties": { "size": { "type": "number", "description": "屏幕尺寸，单位英寸" } },
            "required": ["size"]
          }
        }
      },
      "reviews": {
        "type": "array",
        "items": {
          "type": "object",
          "additionalProperties": false,
          "properties": {
            "username": { "type": "string", "minLength": 1 },
            "rating": { "type": "integer", "minimum": 1, "maximum": 5 }
          },
          "required": ["username", "rating"]
        }
      }
    },
    "required": ["title"],
    "x-order": ["title", "specifications", "reviews"]
  }
}
```

符合该定义的单条记录：

```json
{"title":"示例商品","specifications":{"display":{"size":14}},"reviews":[{"username":"张三","rating":5}]}
```

Worker 每个任务编译一次 Schema。批内任一记录无效时整批拒绝，不发送、不计数。`reviews` 中的多条评价仍随商品存为一行；JSONL 保留层级，CSV 将对象或数组序列化为一个单元格内的 JSON 文本。

## 2. `tasks`：采集任务

主键为 `id`，外键 `dataset_id` 引用 `datasets(id)`，索引 `tasks_dataset(dataset_id)`。

| 字段 | PostgreSQL 类型 | 约束 / 默认值 | 含义 |
| --- | --- | --- | --- |
| `id` | `UUID` | 主键 | 平台创建任务时分配的 `taskId` |
| `name` | `VARCHAR(200)` | 非空 | 任务名称，写入 `instruction.name` |
| `dataset_id` | `UUID` | 非空 | 数据集标识 |
| `definition` | `JSONB` | 非空 | 采集配置，结构见下方 |
| `cron` | `VARCHAR(100)` | 可空 | 五段 Cron 表达式；为空时不定时触发 |
| `priority` | `INTEGER` | 非空，默认 `0` | 创建 Run 时复制，数值越大越优先 |
| `enabled` | `BOOLEAN` | 非空，默认 `true` | 是否启用定时触发 |
| `created_at` | `TIMESTAMPTZ` | 非空 | 创建时间 |
| `updated_at` | `TIMESTAMPTZ` | 非空 | 配置最后修改时间 |
| `deleted_at` | `TIMESTAMPTZ` | 可空 | 软删除时间，历史 Run 保留 |

`definition` 将六类配置保存在一个 JSON 对象中。下面的例子与上面的商品字段对应：

```json
{
  "instruction": {
    "goal": "采集商品名称、屏幕尺寸和评价",
    "entryURLs": ["https://example.com/products"],
    "allowedHosts": ["example.com"],
    "scope": "仅采集列表内的商品及其详情页",
    "strategy": "逐页打开商品详情，读取规格表和评价",
    "completionCriteria": "处理完最后一页后停止"
  },
  "parameters": {},
  "acquisition": {
    "title": "读取商品详情页标题",
    "specifications.display.size": "从规格表提取屏幕尺寸并转换为英寸",
    "reviews": "采集最近 20 条评价的昵称与评分",
    "reviews[].rating": "根据点亮的星星数量计算"
  },
  "capabilities": { "browser": { "enabled": true, "snapshotMode": "none" }, "skills": [], "environment": [] },
  "model": { "id": "deepseek-flash", "thinkingLevel": "off" },
  "limits": { "timeoutSeconds": 600, "maxRecords": 0 }
}
```

- `acquisition` 按路径指定获取方式，`.` 表示子字段，`[]` 表示每个数组元素，连续数组可写为 `matrix[][]`。示例中 `reviews` 覆盖 `reviews[].username`，`reviews[].rating` 单独补充评分规则。每个叶子（包括可选字段）都要被覆盖，不接受空说明和未知路径。
- [任务编辑器](./frontend/src/tasks/acquisition.ts)按以下优先级确定获取说明：当前路径自定义 → 最近的自定义祖先 → 当前字段 `description` → 上级有效说明。保存时省略与上级相同的规则，恢复默认只影响当前任务。直接调用 API 时需自行提供覆盖所有叶子的 `acquisition`；[后端](./backend/internal/dataset/schema.go)只校验路径、内容和覆盖范围，不从 Schema 自动填充。
- `capabilities.environment` 仅保存 [worker.environment](../docs/operations.md#worker-自定义环境变量) 中已声明的目标名称，例如 `["TAVILY_API_KEY", "SEARCH_REGION"]`，不得重复。省略视为 `[]`；保存、入队和装配时检查。描述、引用来源和实际值均不进入 Task、Run 或 `task.json`，不新增表或迁移。
- `capabilities.skills` 为有序、不可重复的候选名称数组，例如 `["product-price"]`，省略视为 `[]`。保存、入队和装配时检查所选资源。删除 Skill 前用 [SkillInUse](./backend/queries/task.sql) 检查未软删除的任务（含已暂停）和未关联容器的 `queued`、`starting` 执行。无需新增表或迁移。
- `model.id` 引用平台配置中的模型，不保存 API Key。`limits` 省略的项采用 Worker 默认值，`0` 仅关闭对应限制。
- `next_run_at` 不入库。显式启用 Cron 后，单实例调度器每分钟读取未删除、已启用且配置了 Cron 的任务。下次触发时间按统一时区计算。跳过已有未结束 Run 的定时触发，不补停机期间错过的触发，已创建的 Run 保留。

## 3. `task_runs`：执行实例与持久队列

主键为 `id`，外键 `task_id` 引用 `tasks(id)`。每次触发生成新的 `runId`，重新执行也创建新记录。首版不设独立尝试表、事件表或 `retry_of`。

| 字段 | PostgreSQL 类型 | 约束 / 默认值 | 含义 |
| --- | --- | --- | --- |
| `id` | `UUID` | 主键 | 执行标识 `runId`，由平台生成 UUIDv7 |
| `task_id` | `UUID` | 非空 | 所属任务 |
| `trigger_type` | `VARCHAR(20)` | 非空 | 当前创建 `manual`、`scheduled`；数据库和列表筛选另支持 `api` |
| `status` | `VARCHAR(20)` | 非空，默认 `queued` | 平台调度状态 |
| `priority` | `INTEGER` | 非空，默认 `0` | 入队时继承 Task，可在 queued 状态单独调整 |
| `task_snapshot` | `JSONB` | 非空 | 下发给 Worker 的完整 `task.json`，创建后不变 |
| `result` | `JSONB` | 非空，默认 `{}` | 入队时保存模型 ID，终态合并执行摘要或平台判定的状态和原因 |
| `container_id` | `TEXT` | 可空 | 创建成功后记录的 Docker 容器 ID |
| `created_at` | `TIMESTAMPTZ` | 非空 | 执行实例创建及入队时间，对应 `metadata.createdAt` |
| `started_at` | `TIMESTAMPTZ` | 可空 | Worker 实际开始执行的时间 |
| `finished_at` | `TIMESTAMPTZ` | 可空 | 进入终态的时间 |

### 任务快照生成

创建 Run 时读取 Task 和所引用的 Dataset，组装并校验输入后写入 `task_snapshot`。后续编辑任务不影响已经排队或执行中的 Run。字段映射以 [Worker 任务协议](../crawl-worker/src/task.ts) 为准。

| Worker 输入 | 来源 |
| --- | --- |
| `metadata` | `tasks.id`、`task_runs.id`、`task_runs.created_at` 分别映射为 `taskId`、`runId`、`createdAt` |
| `instruction` | `definition.instruction` 加上 `tasks.name` |
| `parameters`、`limits` | `definition` 中的对应对象 |
| `output` | Dataset 的 `datasetId`、`recordDescription`；`jsonSchema` 和 Task 的 `acquisition` 分别下发 |
| `capabilities` | Task 的浏览器配置、候选 Skill 名称 `skills`（默认 `[]`）、选中的环境变量名称 `environment`（空时为兼容旧 Worker 省略）和固定 `tools: ["submit_records"]`。装配时读取最新文件，正文、摘要、绝对路径均不写入快照 |
| `model` | 下发 Worker 支持的 `thinkingLevel` 和默认 `profile`；平台根据 `definition.model.id` 选择模型，通过运行环境注入实际模型 ID、接口和凭证 |
| `checkpoint` | 首版固定为 `null` |

[生成快照](./backend/internal/run/snapshot.go)时递归剔除 Schema 节点上的 `title` 和 `x-order`，保留 `description` 以及 `properties.title` 等同名业务字段。新输入使用 `output.jsonSchema`；[Worker](../crawl-worker/src/task.ts) 兼容旧 `output.fields`，旧输入同时提供两种表示时仍检查一致性，不改写历史快照。

Worker 的 `model` 不接受 `id`。平台在入队时将非敏感的模型 ID 写入 `result.model`，调度器按此 ID 查找运行配置，避免重读已修改的 Task。模型配置被移除时执行失败，不自动切换模型。凭证不进入快照。旧版本数据集的排队任务仅在[领取时](./backend/queries/run.sql)转换下发副本中的数据集 ID 并移除旧版本和标识字段，数据库中的原快照不变。

### 状态与写入时机

P1 复用现有表与状态约束。重新执行根据当前 Task 创建新 Run，保留原历史快照。接口见[运行约定](./backend/README.md#p1-运行约定)。

1. [创建 Run](./backend/internal/run/run.go) 时插入 `queued` 记录。执行和重跑接口均写入 `manual`，Cron 触发写入 `scheduled`。队列按 `priority DESC, created_at ASC, id ASC` 领取。
2. 调度器在事务中领取记录并改为 `starting`，提交后创建容器，记录 `container_id`。收到 `run.start` 后改为 `running` 并写入 `started_at`。
3. 运行中进度在内存汇总，经 SSE 推送。事件按序写入 `events.jsonl`，不为每条事件更新数据库。取消排队任务直接写入 `cancelled` 和结束时间；已领取任务进入 `cancelling`，终态写入时保留已接受的取消决定。
4. 终态为 `completed`、`failed`、`cancelled`、`timeout`。平台[核对摘要身份和退出结果](./backend/internal/run/run.go)，成功还要求退出码为 0 且确认提交数大于 0。[监控器](./backend/internal/scheduler/monitor.go)可因平台超时或 OOM 修正状态和原因。容器创建失败或摘要无效时，平台记录失败原因。
5. [终态 SQL](./backend/queries/run.sql) 写入 `finished_at`，用 JSONB `||` 按顺序合并已有 `result`、平台校验后的摘要和取消修正，同名键以后者为准。已接受的取消优先，未提供新模型字段时保留入队时的 `result.model`。归档 `result.json` 保留 Worker 原值，平台终态以 API 为准。

`status` 用于平台调度和查询；`result` 统一保存模型、轮数、记录数、批次数、文件数、Token 用量、费用及结束原因，不拆成独立列。Worker 的 `records` 是已确认提交数，不能当作数据库实际入库数。

镜像版本来自平台配置，退出码参与终态判定。运行产物按 `controlPlane.runsDir` 下的 `<runId>/` 归档。表中不另设 `worker_image`、`exit_code`、`last_event_seq`、`scheduled_at`、`updated_at` 或 `artifact_path`。

### 存储与索引

`task_runs` 使用未分区的 PostgreSQL 普通表。以下索引由迁移 001 和 003 创建：

- 等待队列：`(priority DESC, created_at, id) WHERE status = 'queued'`。
- 活跃容器核对：`(task_id) WHERE status IN ('starting', 'running', 'cancelling')`。
- 单任务执行历史：`(task_id, created_at DESC)`。
- 按执行快照查数据集引用：`runs_dataset` 表达式索引 `run_dataset_id(task_snapshot)`。
