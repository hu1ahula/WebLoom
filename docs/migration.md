# 目录迁移记录

当前平台请查阅[系统架构](./architecture.md)和[运行指南](./operations.md)。PostgreSQL 升级另见[数据库迁移文件](../control-plane/backend/migrations/)及[后端升级说明](../control-plane/backend/README.md#从-002-或-003-升级至-004)。

## 2026-12-17 · 统一配置与旧设计归档

- 根目录和三个业务模块的 6 份旧配置移至本地 `config/.backup/2026-12-17/`，保持原相对路径。该目录不提交；恢复注意事项见[配置切换与回退](./operations.md#配置切换与回退)。
- [早期架构图](./archive/architecture.drawio)保留原始设计，图中的 MongoDB 等选型已过时。
- 当时保留了可单独加载的浏览器扩展原型及原目录。该原型现已移除，新版见[浏览器扩展设计](../crawler-extension/design.md)。

## 2026-12-04 · 旧原型移动与保留

以下记录截至 2026-12-04。当前工作区不包含 `legacy/`、`crawler-extension-tests/` 和 `browser-pool-ts/`，下表中的历史路径不作为当前运行或测试入口。

| 原目录 | 归档时目录 | 处理 |
| --- | --- | --- |
| `crawler-platform/` | `legacy/crawler-platform/` | 整体归档，包含源码、配置、依赖、历史任务及结果 |
| `browser-pool/` | `legacy/browser-pool/` | 整体归档，保留自研 JavaScript 池供回归参考 |
| `browser-chat/` | `legacy/browser-chat/` | 归档早期浏览器交互原型 |
| `integration-tests/` | `legacy/integration-tests/` | 旧跨服务测试继续与旧实现配套 |
| `SERVICES.md` | `legacy/SERVICES.md` | 保留旧运行指南，根目录改为新架构入口 |
| 空 `agent-runtime/` | `crawl-worker/` | 统一命名；原目录没有实现文件 |
| `browser-pool-ts/` | 原位 | 独立研究仓库与 Git 历史保留，不作为新方案默认运行组件 |
| `crawler-extension/`、`crawler-extension-tests/` | 原位 | 模板编制相关代码保留 |

归档前未检测到旧 Node 服务正在运行。旧平台 `data/` 中 11 个 JSON、JSONL、SQLite 文件在移动前后做 SHA-256 比较，内容一致；凭证文件随目录保留，不展示其内容。归档客户端的池凭证路径调整为自身目录下的相对路径。

扩展的浏览器测试原来复用 `browser-chat` 的依赖与演示页面，引用已调整为 `legacy/browser-chat`；扩展本身的运行代码不变。

### 当时未实施

- 未安装或替换为 Pi Runtime。
- 未复制、安装或部署 pi-dispatch。
- 未启动 Browserless、拉取镜像或重建旧服务器镜像。
- 未把旧模型对话循环直接迁成新控制平台或 Worker。
- 未修改历史记录格式、业务数据或浏览器扩展行为。

### 当时的后续计划（历史记录）

在新目录中逐步开发：先验证 Browserless 的基础浏览与工具适配，再接入 Pi 会话和自定义工具，最后建立平台任务队列与容器调度。已有 Code Mode、批量校验与幂等逻辑可从旧原型中迁移；迁移时给出对应测试，替代实现验证后再决定是否删除旧归档。

### 当时的校验

- 旧工作台 5 项、旧浏览器池 5 项、跨服务生命周期 1 项、扩展 6 项测试通过，共 17 项。
- 迁移后的旧浏览器采集集成验证通过：两个 Worker 同时运行，各提交 5 条去重数据，会话隔离、排队和租约回收正常；模型使用本机协议替身。
- 扩展浏览器测试引用的 Playwright 文件与演示页面新路径存在。
- 8 份新入口文档的代码围栏及 14 个本地链接检查通过。
- Browserless Compose 模板完成 YAML 解析与必要字段检查；未执行 Docker Compose 渲染、镜像拉取、服务启动或 Browserless 真实采集验证。

上述回归结果用于确认目录移动未破坏旧原型，不是新架构的功能验收。
