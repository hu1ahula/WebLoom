# WebLoom Scout

Chrome 侧栏里的采集任务设计助手。标注网页上的示例，和 Agent 一起整理字段，复制 JSON Schema 到 WebLoom 创建数据集，再参考配置建议填写采集任务。扩展独立运行，不连接 WebLoom 后端，不创建、调度或执行正式任务。

[设计与权限说明](./design.md) · [数据集规则](../control-plane/data-model.md) · [工作台操作](../control-plane/frontend/pages.md)

## 构建与加载

需要 Node.js ≥ 22.19 和 Chrome 120+。在本目录执行（Linux/macOS 使用 `npm`）：

```powershell
npm.cmd ci
npm.cmd run build
```

打开 `chrome://extensions`，启用开发者模式，选择「加载已解压的扩展程序」，加载 **`crawler-extension/.output/chrome-mv3/`**。旧原型若已安装，请先停用。更新代码后重新构建，在扩展管理页重新加载并重开侧栏。`npm.cmd run zip` 可打包本地 ZIP。安装后不需要本地 Node 服务、Playwright、MCP 或 Docker。

## 从网页到采集任务

1. 打开普通网页，点击工具栏的 WebLoom Scout。打开模型设置，填写 Base URL（如 `https://api.example.com/v1`）、模型名称和 API Key，保存时允许访问对应模型接口。扩展追加 `/chat/completions`，模型须支持流式输出、`stream_options.include_usage` 和工具调用。截图需要视觉模型。
2. 点击「连接当前页」。Chrome 会显示调试提示。扩展只绑定该标签页，切换标签不会自动改绑。需要切换目标时先断开，再连接。连接默认只读。
3. 点击「开始标注」，悬停高亮，`↑` 选择父级，`↓` 原路返回，单击添加或取消。`Esc` 结束标注。可在同一标签页进入详情后继续追加。标注只发送编号、文本、来源地址及可用的图片说明和地址。旧页面标注保留文字，无法在新页面定位。
4. 输入「每件商品一条记录，价格用数字，整理为 WebLoom Schema」。可继续要求追加字段、更改类型，或请 Agent 观察网页、读取真实样本。`Enter` 发送，`Shift+Enter` 换行。
5. 在完整 JSON 代码块上点击「复制」。工作台选择「数据集 → 新建数据集」，填写名称和描述，切换到 **JSON Schema** 源码模式，粘贴并保存。「从 JSON 导入」用于从示例记录推断字段。最终校验由工作台完成，模型输出有误时可把错误发回对话修正。
6. 确认结构后，要求「按工作台七个配置区域给出 Task 建议」。用户自行创建任务，正式 Worker 不继承当前浏览器的登录状态。**关闭或重载侧栏会清空当前对话、标注和生成结果。**

## 操作权限与数据

- 连接后可读取页面、截图及连接期间观察到的部分文本和 JSON 响应。授权后 Agent 可在同一标签页跨站导航、操作页面和执行页面 JavaScript，授权跨轮次有效。浏览器自身限制、权限提示和人工接管入口仍保留。
- **停止**中断当前模型循环，不归还持续授权。**用户接管**立即撤销后续操作权限，恢复用户输入，允许只读分析继续。已发出的动作可能完成。断开、调试器脱离或关闭侧栏会释放控制权。遇到异常可直接取消 Chrome 的调试提示。
- 登录、支付、修改业务数据等限制依靠提示词，不能保证模型不会误操作。只连接可信且允许交给所选模型处理的页面。页面正文、URL、标注、截图及工具结果可能包含隐私信息。避免在敏感页面连接或交出控制权。
- 模型密钥默认仅在本次浏览器会话中保存。勾选「记住 API Key」会保存到扩展本地存储，Chrome 不提供凭证级加密。取消勾选再保存可删除长期副本。更改接口地址需重新输入密钥并清空原对话。建议使用 HTTPS。
- 首版支持主文档。页面操作使用 DOM 事件，不保证兼容必须依赖受信任物理事件、纯 CSS 悬停、跨域 iframe、封闭 Shadow DOM 或弹窗新标签页的网站。网络观察仅记录最近 100 个响应的有限元信息，响应体可能不可用。单轮至多 24 次模型请求，单次请求 90 秒。

## 开发与验证

- [侧栏](./entrypoints/sidepanel/App.vue) · [模型循环](./lib/agent.ts) · [系统提示词](./lib/prompt.ts) · [浏览器连接与权限](./lib/browser.ts) · [标注](./lib/marks.ts) · [后台清理](./entrypoints/background.ts)
- `npm.cmd run dev` 运行 WXT 开发环境。`npm.cmd run check` 生成类型并运行 Vue 类型检查。
- `npm.cmd test` 构建扩展并运行 [Node 检查](./checks/agent.test.mjs)。设置 `SCOUT_CHROMIUM` 为支持命令行加载解压扩展的 Chromium 可执行文件后，还会运行 [MV3 集成测试](./checks/browser.test.mjs)。未指定时浏览器用例明确跳过。Playwright 仅为测试依赖。
- 集成测试使用临时独立配置和本地拦截的测试页面，在扩展页面中加载构建后的侧栏。调试器和存储使用真实 Chromium API；模型、权限弹窗和剪贴板使用替身。原生侧栏开关、真实权限提示、实际模型服务和目标站点仍需手动验收。
