# AI 采集平台 · 文档导航

平台由三个项目组成：**Control Plane** 管理任务、调度和查询，**Crawl Worker** 执行一次采集，**Data Sink** 将 Kafka 中的记录写入 PostgreSQL。工作台属于 Control Plane，统一启动器负责管理两个 Go 进程。

## 按问题阅读

| 想了解什么 | 从这里开始 |
| --- | --- |
| 三个项目怎样协作？一个任务会产生哪些进程？ | [系统架构](./architecture.md) · 部署图、执行时序、取消与恢复 |
| 点击执行后，哪些配置会固定？数据归哪个数据集？ | [数据流与存储](./storage.md) · 快照、Kafka v2、原始表、查询与导出 |
| 如何启动？两个 `database` 如何配置？采集成功却没有数据怎么办？ | [运行指南](./operations.md) · 启动顺序、配置来源、故障定位 |
| 接口、表结构和执行状态有哪些？ | [后端 API](../control-plane/backend/README.md#api) · [数据模型](../control-plane/data-model.md) · [前端页面](../control-plane/frontend/pages.md) |

## 按项目查实现

| 项目 | 代码和说明 | 主要验证入口 |
| --- | --- | --- |
| Control Plane | [总体设计](../control-plane/README.md) · [Vue 工作台](../control-plane/frontend/README.md) · [Go 后端](../control-plane/backend/README.md) · [开发进度](../control-plane/progress.md) | [前端测试](../control-plane/frontend/test/) · [后端测试](../control-plane/backend/test/) |
| Crawl Worker | [运行与任务协议](../crawl-worker/README.md) · [任务示例](../crawl-worker/examples/) · [浏览器接入](./operations.md#容器访问宿主机) | [Worker 测试与模拟演示](../crawl-worker/test/) |
| Data Sink | [配置和消费规则](../data-sink/README.md) · [分区、重试与恢复](../data-sink/architecture.md) | [消费与写入测试](../data-sink/test/) |

[Launcher](../launcher/main.go) 是独立的 Go 启动工具，负责[读取配置](../launcher/internal/config.go)、[解析凭证](../launcher/internal/secrets.go)、[分发配置](../launcher/internal/distribute.go)和[进程管理](../launcher/internal/process.go)。在 `launcher/` 下运行 `go test ./...` 可验证[配置和测试子进程](../launcher/test/)。

## 设计记录与历史

- [嵌套数据示例](../control-plane/data-model.md#嵌套数据示例)说明 JSON Schema、字段获取路径和快照规则。迁移、联调与采集任务的验收事项见[开发进度](../control-plane/progress.md)。
- [目录迁移记录](./migration.md) 记录旧 JavaScript 原型的归档。数据库升级另见 [SQL 迁移目录](../control-plane/backend/migrations/) 和[后端升级说明](../control-plane/backend/README.md#从-002-或-003-升级至-004)。

跨项目约定统一维护在本目录。服务内部参数、接口清单和测试细节维护在各项目文档；未来能力与当前运行链路分开描述。
