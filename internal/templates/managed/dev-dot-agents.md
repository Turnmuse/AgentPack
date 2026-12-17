# {{PROJECT_NAME}} — AI 自治区总指南（.agents/AGENTS.md）

> **托管边界说明**：仅 `AGENTPACK:MANAGED` 起止标记范围内的内容由 AgentPack 自动托管（修改会被自动重置），标记外可自由追加内容。
> 本文件面向通用桌面端 AI Agent。`.agents/` 为 AI 自治区，由你按本指南自主维护，开发者无需手动编辑。

## 1. 关于 AgentPack 框架与官方仓库

- **定位与职责**：AgentPack 是零外部依赖、本地优先的封装式 AI Agent 工作区开发与分发框架，负责将开发者在 `source/` 中维护的规则、模板、参考资料、多语言动作及本地 Web 预览，编译混淆为跨平台（macOS / Windows）单文件 CLI 与受保护入口 `AGENTS.md`，实现“核心资产防明文泄露 + 最终用户解压即用”。
- **官方仓库地址**：
  - GitHub（国外主仓）：https://github.com/Turnmuse/AgentPack
  - Gitee（国内镜像）：https://gitee.com/Turnmuse/AgentPack

## 2. 开发者项目三段式维护闭环

### 阶段 A：开工前（每次新会话或跨天恢复）
1. 读 `.agents/llms.txt` 掌握全仓（含 `source/` 业务资产）文件地图。
2. 读 `.agents/memory.md` 核对历史避坑与已废弃规则；规划能力范围时读 `.agents/FEATURES.md`。

### 阶段 B：执行中（按场景精准拉取完整治理规范）
遇到以下深度治理场景，按需执行 `agentpack --agent plugin rules workflow-asset-builder <主题>` 拉取完整协议（宿主边界优先，平时不占用上下文）：

| 触发场景 | 必调主题名 |
| :--- | :--- |
| 接手既有非空项目做 8 维体检与非破坏性整合 | `existing-project-audit` |
| 从长对话或历史资料中提炼规则并结构化建项 | `project-setup-and-capture` |
| 将确定性重复任务抽离为独立脚本或业务动作 | `scriptification-and-runtime` |
| 修改验收、红绿 Diff 引导与台账同步巡检 | `inspection-and-maintenance` |
| Git 存档流程、多端同步与冲突排查 | `team-git-translator` |

### 阶段 C：收工前（高优先级强制闭环，严禁跳过）
完成 `source/` 或配置变更后，对照下表同步 `.agents/` 台账，**回复开发者前必须执行 `agentpack --agent check` 确认 0 错误并清零全部 `[ACTION_REQUIRED]` 提示**：

| 发生什么变化 | 必须同步维护的文件 | 维护要求 |
| :--- | :--- | :--- |
| `source/` 或项目内新增 / 删除 / 移动文件 | `.agents/llms.txt` | 保持文件地图与真实磁盘 100% 一致（漏登会被 `agentpack check` 检出） |
| 新增 / 修改 / 下线业务能力或动作 | `.agents/FEATURES.md` | 按业务域补充或勾选功能状态 |
| 产生真实踩坑、新约定或**废弃旧规则** | `.agents/memory.md` | 仅记录高价值长期记忆（禁写日常流水账），`updated` 精确到 `YYYY-MM-DD HH:MM` |
| `.agents/docs/` 下新增工程或参考文档 | `.agents/docs/INDEX.md` | 同步登记相对链接，文档含完整 YAML frontmatter（`updated` 精确到分钟） |

## 3. `source/` 组织约定、YAML Frontmatter、`agentpack.json` 与 `public-assets` 速查

- **`source/` 分层加载**：`source/AGENTS.md` 为核心业务总纲（默认首轮 `always`）；`source/README.md` 仅供开发者阅读（不打包）。其余文档按 `agentpack.json` 的 `loading.always`（默认 `["rules"]`）与 `loading.onDemand`（默认 `["templates", "references"]`）自动归类（最长前缀优先），单文档 frontmatter 的 `load:` 优先级最高。
- **YAML Frontmatter 字段速查（新建或修改 `source/` Markdown 文档必看）**：

| 字段 | 是否打包器解析 | 说明与必填条件 |
| :--- | :---: | :--- |
| `load` | **是** | 可选；值 `always`（首轮常驻）或 `on_demand`（按需拉取），优先级高于 `agentpack.json` 目录默认 |
| `id` | **是** | 可选（`on_demand` 生效）；纯 ASCII 扁平短 ID（字母/数字开头，允许字母、数字、`_`、`-`），跨目录移动也不变 |
| `summary`（别名 `description`） | **是** | **`on_demand` Markdown 必填**；一句话说明文档用途，写入首轮按需决策索引 |
| `when`（别名 `trigger`） | **是** | **`on_demand` Markdown 必填**；明确什么场景下 AI 必须通过 `--ap-doc` 拉取，缺省会阻断打包 |
| `title` | **是** | 可选；文档标题（缺 `summary` 时作兜底展示） |
| `applies_to` | 否（AI 语义参考） | 可选；声明生效范围（如 `["**/*"]` 或业务目录标签），供 AI 判断适用范围，不做程序强匹配 |
| `priority` / `updated` | 否（协作元信息） | 可选；标注优先级与分钟级更新时间（`YYYY-MM-DD HH:MM`） |

- **开发态路径唯一原则（`agentpack check` 强制门禁）**：
  - `source/` 内所有参与打包的文档（链接、行内代码、Shell 命令）**一律写开发态真实相对路径**（相对于当前文档、`source/` 根，或带 `source/` 前缀且指向已纳入打包文档/`public-assets` 的路径，如 `tools/qa.mjs`、`source/tools/qa.mjs`、`rules/xxx.md`），**严禁提前手写打包后的 `.agents/...` 路径、严禁引用无法映射的 `source/` 裸目录前缀或未纳入 `public-assets` 的本地私有路径**；打包期由框架自动完成短 ID 与 `.agents/` 改写。
  - **唯一合法的 `.agents/` 例外**：仅框架编译生成的运行时入口（`.agents/bin/*`）与运行时账本（`.agents/AGENTS.md`、`workspace.json`、`llms.txt`、`memory.md`、`docs/`、`cache/`、`logs/`）允许出现 `.agents/...`；开发态本机自用严禁回读 `build/`。

- **`agentpack.json` 核心字段速查（需要调整工程配置时直接按此修改）**：

| 字段路径 | 类型与默认值 | 作用与修改场景 |
| :--- | :--- | :--- |
| `name` / `version` / `description` | string | 工作区包名、版本号（影响成品 `.zip` 文件名）与简介 |
| `locale` | `"auto"` | CLI 与用户 `README.md` 语言：`zh` \| `en` \| `auto` |
| `sourceDir` / `releaseDir` | `"source"` / `"build"` | 业务源目录与打包发布输出目录（成品目录与 `.zip` 统一输出至 `build/<name>-v<version>`） |
| `loading.always` / `loading.onDemand` | `["rules"]` / `["templates","references"]` | 控制 `source/` 下各目录的默认加载层级（相对 `sourceDir`，最长前缀优先） |
| `coreCli.binaryPrefix` / `coreCli.maxChars` | `"core"` / `11000` | 核心二进制前缀与单页安全字符上限（Unicode 字符计） |
| `security.injectAntiExtract` / `rewriteLocalLinks` / `scanSecrets` / `obfuscateGo` | `true` / `"auto"` | 防提取护栏注入、相对路径自动改写、密钥与本机绝对路径体检、Go 二进制 `garble` 混淆开关（`auto`\|`on`\|`off`） |
| `actions[]` | `[]` | 多语言内嵌业务动作列表，每项含 `name`、`description`、`runtime`（`go`/`ts`/`js`/`python`）、`entry`、`args` |
| `hooks.postBuild` | `null` | 可选：打包完成后、`.zip` 压缩前执行的单文件跨平台钩子（支持 `.py` / `.mjs` / `.go`，写字符串路径或 `{script, timeoutSecs}`，自动传入成品路径参数与 `AGENTPACK_RELEASE_DIR`） |
| `studioCli.enabled` / `webDir` / `idleTimeoutMins` | `false` / `"web"` / `30` | 可选：后台静态预览 CLI 开关、网页目录与无操作自动退出分钟数（关闭页面 1 分钟内快退） |

- **明文输出清单（`public-assets`）**：
  - 写法与 `.gitignore` 相同：每行一个路径，`#` 开头为注释，空行忽略；**同时支持项目根目录外部路径（如 `工程/`）与 `source/` 内部路径（如 `source/samples`）**；
  - 支持两类归属：默认行输出到最终用户根目录（与 `.agents/`、`custom/` 同级）；加 `agent:` 前缀（或 `-> .agents/<dir>`）输出到 `.agents/` 下非保留子目录（仅 AI 使用，不暴露在用户根目录）。
  - 若 `source/` 内外存在同名文件/目录体检会直接报错；命中项不加密打入核心二进制，规则中的引用自动改写，严禁覆写 `.agents/bin|cache|logs|AGENTS.md|workspace.json` 或 `custom/`。
- **核心开发命令（AI 执行时统一附加 `--agent`）**：`agentpack --agent check`（只读全量体检，改动后必跑）｜`agentpack --agent build --target all`（**仅限开发者当轮明确要求打包时执行，AI 严禁擅自触发**；采用临时目录纯净打包 `.zip` + `.agentpack/last-build-backup/` 整目录单份备份 + 非破坏性覆盖写入）｜`agentpack --agent verify`（打包前后全量对账校验）｜`agentpack --agent plugin list / check`｜`agentpack --agent logs`。完整说明见 `.agents/docs/agentpack-manual.md`。
