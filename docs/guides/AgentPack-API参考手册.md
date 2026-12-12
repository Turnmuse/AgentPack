---
title: AgentPack 使用与 API 参考手册（实时同步）
applies_to: ["CLI 命令变更", "配置项变更", "插件规范变更", "核心 API 维护", "开发者与用户使用手册"]
priority: must
updated: 2026-12-13 00:46
---

# AgentPack 使用与 API 参考手册

> **实时同步铁律**：本手册是 AgentPack 的权威参考手册，同时也是自动裁切生成开发者工作区与最终用户工作区 `.agents/docs/agentpack-manual.md` 的单一真相来源（自动继承顶部 `updated` 时间戳）。每次增改命令、配置字段、插件规范或核心接口时，**必须同步更新本文件**。

---

## 1. 项目简介与官方仓库

**AgentPack** 是一款**零外部依赖、本地优先**的封装式 AI Agent 工作区开发与分发框架。

- **核心职责**：将开发者沉淀在 `source/` 中的业务规则、模板、参考资料与多语言脚本动作，封装为跨平台原生二进制（macOS Universal 2 / Windows / Linux）与受保护双入口（`AGENTS.md` + 极简桥接 `CLAUDE.md`）；既保护核心知识资产不被明文泄露，又让最终用户“解压即用”，零环境配置接入任意通用桌面端 AI 工具。
- **两区分离与高度自由理念**：
  - **开发者侧**：`source/` 为自由业务源目录（支持任意多级子目录与常见结构化文本模板，辅以断链、密钥与索引漏登体检），`.agents/` 为 AI 自治区。
  - **最终用户侧**：`workspace/`（由 `.agents/workspace.json` 动态绑定）为用户 100% 自由操作区（默认扁平极简仅含 `AGENTS.user.md`，无强制多层级子目录，用户可任意删改甚至直接把 `workspace` 改名，由 AI 主动感知跟进）；AgentPack 打包托管资产对 AI 全程可读但严禁 AI 篡改。
- **官方仓库地址**：
  - **GitHub（国外主仓）**：<https://github.com/Turnmuse/AgentPack>
  - **Gitee（国内镜像）**：<https://gitee.com/Turnmuse/AgentPack>

---

## 2. 开发者 CLI 使用手册（`agentpack`）

### 2.1 命令速查表

| 命令 | 参数与选项 | 说明 |
| :--- | :--- | :--- |
| `agentpack init [name]` | `--verbose` / `-V`、`--lang zh\|en` | 不传参时初始化**当前目录**；传入 `<name>` 时新建 `./<name>` 工作区。创建受管 `AGENTS.md` + `CLAUDE.md`、`agentpack.json`、`source/`、`.agents/`，并将初始 `source/` 资产预登记进 `.agents/llms.txt` |
| `agentpack check [dir]` | `--agent`、`--verbose` / `-V`、`--lang zh\|en` | 全量体检：受管区块自愈、`source/` 漏登 `llms.txt` 检测、`on_demand` 按需文档 `summary + when` 强制门禁与孤儿数据检测、按字符编译预切分评估（>5 页告警）、多级断链、密钥与动作检测 |
| `agentpack build [flags] [dir]` | `--target native\|mac\|win\|linux\|all`、`--agent`、`--lang zh\|en` | 编译期按字符数一次性预切分 `always` 核心分片、封装 `on_demand` 按需资产、随机生成 `--k` 构建密钥、编译混淆 `.agents/bin/core-*`（macOS Universal 2）、生成全英文用户端受管双入口与语言跟随的用户版 `README.md`，并打包纯净 `.zip` |
| `agentpack lang [zh\|en\|auto]` | 无 | 查看或设置本机全局默认语言（`~/.agentpack/config.json`）。优先级：`--lang` > `agentpack.json` 的 `locale` > 全局配置 > 系统语言 |
| `agentpack plugin list` | 无 | 列出全部内置插件及其 `audience` 与默认启用标签 |
| `agentpack plugin check` | 无 | 校验全部内置插件：`plugin.json` 合法性、框架保留路径硬拦截、`rules/` 零相对路径断链 |
| `agentpack plugin rules <id> [topic]` | `[topic]` 可选 | 按需输出指定插件规范或子主题剧本（自动注入 `[AGENTPACK 宿主架构优先护栏]` 与命令链接改写） |
| `agentpack plugin apply <id> [dir]` | `[dir]` 默认当前目录 | 非破坏性复制插件 `templates/` 到目标目录（硬拦截保留路径，跳过已存在文件） |
| `agentpack logs` | 无 | 输出本机 `~/.agentpack/logs/agentpack-YYYY-MM-DD.log` 路径及最近 30 行排障日志 |
| `agentpack version` | `-v` / `--version` | 查看当前版本号 |

### 2.2 工程配置 Schema（`agentpack.json`）

```json
{
  "name": "my-workspace",
  "version": "0.1.0",
  "description": "工作区说明",
  "locale": "auto",
  "sourceDir": "source",
  "releaseDir": "build",
  "loading": {
    "always": ["rules"],
    "onDemand": ["templates", "references"]
  },
  "coreCli": {
    "binaryPrefix": "core",
    "maxChars": 11000
  },
  "studioCli": {
    "enabled": false,
    "binaryPrefix": "studio",
    "webDir": "web",
    "idleTimeoutMins": 30
  },
  "targets": ["agents"],
  "security": {
    "injectAntiExtract": true,
    "rewriteLocalLinks": true,
    "scanSecrets": true
  },
  "actions": [
    {
      "name": "wordcount",
      "description": "动作一句话说明",
      "runtime": "go | ts | js | python",
      "entry": "source/actions/wordcount",
      "args": "<text>"
    }
  ],
  "registry": {
    "manifestUrl": "",
    "channel": ""
  },
  "telemetry": {
    "enabled": false
  }
}
```

- **`loading` 与 `source/` 双层加载契约**：
  - **目录默认配置（`loading.always` / `loading.onDemand`）**：开发者可在 `agentpack.json` 中自由增减默认归属目录（初始化默认 `always: ["rules"]`、`onDemand: ["templates", "references"]`；子目录按最长前缀优先匹配，未命中路径中 `source/AGENTS.md` 与 `source/custom-canary.md` 为 `always`，其余为 `on_demand`）；
  - **单文档显式覆盖与门禁**：任意 Markdown 可在 frontmatter 声明 `load: always | on_demand` 覆盖目录配置；最终归为 `on_demand` 的 Markdown 必填 `summary` 与 `when` 字段，否则 `check` 阻断打包。
- **`coreCli.maxChars`**：编译期预切分的单页字符上限（按 Unicode 字符计，默认 `11000` 字符/页，第 1 页预留 `500` 字符给运行时工作区路径指针，绝不通过 `--load` 返回用户磁盘文件内容）。
- **`actions[]`**：支持 Go / TS-JS（Bun）/ Python（PyInstaller / Nuitka）编译内嵌；运行时自动向子进程注入 `AGENTPACK_ROOT`、`AGENTPACK_WORKSPACE` 与 `AGENTPACK_CALLER_CWD` 环境变量。
- **独立明文根资产清单（`public-assets`）**：与 `agentpack.json` 同级，采用与 `.gitignore` 相同的极简按行格式（每行一个路径，`#` 开头为注释，空行忽略）。同时支持 `source/` 外部（项目根目录相对路径如 `工程/`）与 `source/` 内部（如 `source/samples` 或 `samples`），最终统一输出到最终用户根目录（与 `.agents/`、`workspace/` 同级）；若清单中涉及的 `source/` 内外存在同名文件/目录则体检直接报错。命中项自动从加密二进制排除（支持任意二进制/办公文件），规则中对它们的相对引用会自动改写，且 `core` 运行时自动加入根目录白名单；严禁指向框架保留路径或 `workspace/`。

---

## 3. 最终用户侧核心 CLI 使用手册（`.agents/bin/core-*`）

### 3.1 目录职责、用户配置与读写边界

- **`README.md`**（根目录）：面向非技术普通用户的通俗上手指南与首次系统安全放行说明。
- **`AGENTS.md` & `CLAUDE.md`**（根目录全英文受管双入口）：打包后面向通用桌面端 AI 输出紧凑全英文协议（内置用户对话语言跟随锁，多页时明牌列出全部并行加载指令）；`AGENTPACK:MANAGED` 标记内由引擎自愈，**标记外允许用户或开发者自由追加说明**。
- **`.agents/workspace.json`**（用户工作目录配置）：
  ```json
  {
    "workspaceDir": "workspace",
    "userRulesFile": "AGENTS.user.md",
    "userRulesDir": "rules"
  }
  ```
  当普通用户直接重命名 `workspace` 文件夹或切换到其他工作目录时，**由 AI 根据 `--load` / `--ap-status` 提示主动判断并自动更新 `workspaceDir`**，无需普通用户手动编辑 JSON。
- **`workspace/`（或 `workspaceDir` 指定目录 — 用户 100% 自由空间）**：
  - 默认仅预置单层极简引导文件 `AGENTS.user.md`（不预设复杂多级空文件夹），用户可在其中随意放置文件、增删子文件夹、补充个人要求（或自建 `rules/*.md`），甚至删掉 `AGENTS.user.md`。
- **AI 读写权限铁律**：AgentPack 打包与托管的一切文件对 AI **全部可读**；但 AI **严禁修改受管标记区块及 `.agents/bin|cache|logs|docs/agentpack-manual.md`**，所有业务产出与业务文件修改仅限在当前生效的 `workspaceDir` 内执行。

### 3.2 核心 CLI 命令表

在工作区根目录（或任意子目录，`core` 会自动通过自身可执行路径锚定回工作区根目录）执行 `./.agents/bin/core-mac <参数>`（Windows 执行 `.\.agents\bin\core-win.exe <参数>`）：

| 命令（AI 执行时均附加 `--agent`） | 说明 |
| :--- | :--- |
| `--agent --load [part] --k=<key>` | 读取编译期预切分的 `always` 核心规则与按需富摘要索引，并在第 1 页附带轻量工作目录与用户规则磁盘路径指针（不返回用户文件内容）；未带正确 `--k` 时输出安全伪装乱码流 |
| `--agent --ap-doc <path> --k=<key>` | 按需解码输出 `on_demand` 模板、参考资料或数据资产（受 `--k` 保护，未授权输出乱码流） |
| `--agent --ap-rule <plugin> [topic] --k=<key>` | 按需离线输出内置治理插件剧本（顶部带宿主架构优先护栏，受 `--k` 保护） |
| `--ap-status`（AI 加 `--agent`） | 动态工作区雷达：人工运行输出彩色极简摘要；`--agent` 模式输出生效 `workspaceDir`、空/非空项目状态及用户自定义规则磁盘路径与修改时间戳 |
| `--ap-check`（AI 加 `--agent`） | 工作区体检与自愈：人工运行输出绿/黄/红彩色结果；`--agent` 模式输出结构化修复项与索引校验结果 |
| `--ap-init`（AI 加 `--agent`） | 无损幂等补齐缺失的 `.agents/` 基础台账与工作区引导文件（绝不覆盖已有文件） |
| `run <action> [args...]` | 解码缓存并执行内嵌业务动作，自动注入 `AGENTPACK_ROOT` / `AGENTPACK_WORKSPACE` 环境变量 |
| `--ap-actions` / `--ap-logs` / `--ap-upgrade` | 查看动作列表、最近 30 行彩色排障日志或升级说明 |
| `--version` / `--help` | 人类终端帮助菜单（自动隐藏 `--agent`、`--load`、`--ap-doc`、`--ap-rule`、`--k` 等内部知识协议参数） |

### 3.3 规则冲突仲裁优先级

1. **资产保密与受管区块禁改红线**（最高优先级，不可绕过；正常套用模板生成业务成品完全放行）
2. **用户当前对话中的明确指令**
3. **`<workspaceDir>/AGENTS.user.md` 及用户自定义规则**
4. **工作区包默认业务偏好**

---

## 4. 内置插件规范（`plugins/registry.json` & `plugin.json`）

- **`plugins/registry.json`**（仅由 AgentPack 官方维护）：集中声明 `defaultDeveloperPlugins` 与 `defaultEndUserPlugins`。
- **`plugins/<id>/plugin.json`**：声明 `id` / `name` / `version` / `summary` / `audience`（`"developer"` | `"end-user"` | `"both"`）/ `devIgnore` / `userIgnore`。
- **通用宿主优先护栏**：`internal/plugin` 在输出任何插件的 `rules/` 时，均会自动前置 `[AGENTPACK 宿主架构优先护栏]`，确保任何第三方或未来新增插件均不会误导 AI 篡改受管区块或在根目录乱建重复索引。
- **框架保留路径（插件严禁触碰，`plugin check` 硬拦截）**：
  - `AGENTS.md`、`CLAUDE.md`、`.agents/AGENTS.md`、`.agents/workspace.json`、`.agents/bin/`、`.agents/cache/`、`.agents/logs/`、`.agents/docs/agentpack-manual.md`、`agentpack.json`、`.agentpack/`、`core-*`、`studio-*`。

---

## 5. 核心 Go 内部包 API 速览（框架自身维护者参考）

| 包路径 | 核心导出接口 | 职责 |
| :--- | :--- | :--- |
| `docs` | `DeveloperManual()`, `EndUserManual()` | 从本权威手册按角色动态裁切生成双端 `.agents/docs/agentpack-manual.md`（动态继承 `updated` 时间戳） |
| `internal/templates` | `LoadRegistry()`, `RenderByID(...)`, `RenderLocalized(...)`, `RenderAudience(...)`, `RenderCategory(...)`, `ReadRawFile(...)` | 全仓内容资产统一索引 v2.0（管理 `managed/`、`scaffold/`、`release/` 全部外置模板与多语言配置，支持 `~/.agentpack/templates/` 外部覆盖） |
| `internal/reconcile` | `IsDeveloperWorkspace(dir)`, `RunDeveloperWorkspace(dir, name)`, `ReconcileManagedOnly(dir, name)` | 开发者工作区确定性受管区块自愈 + `source/` 漏登 `llms.txt` 校验 + 科学版 `memory.md` 结构与分钟级时间校验 |
| `internal/i18n` | `Resolve(...)`, `T(...)`, `Current()`, `IsZh()` | 零依赖中英双语国际化词典引擎 |
| `internal/config` | `Default(name)`, `Load(dir)`, `Save(dir, cfg)` | `agentpack.json` 配置模型与默认值管理 |
| `internal/plugin` | `ValidateAll()`, `IsReservedPath(p)`, `CollectTemplates(...)`, `CollectRules(...)`, `ReadRuleTopic(...)`, `BuildEndUserRoutingSummary(...)` | 内置插件嵌入管理、保留路径拦截、通用宿主防冲突护栏注入与按需加载 |
| `internal/scaffold` | `Init(targetDir, projectName)` | 开发者工作区初始化与初始 `source/` 索引自动登记 |
| `internal/payload` | `IsPackableSourceRel(...)`, `ListPackableSourceDocs(...)`, `ResolveSourceRef(...)`, `Collect(...)`, `EstimateTokens(...)` | 多级自由 `source/` 资产收集、相对路径内联改写、反提取边界声明与 Token 估算 |
| `internal/checker` | `Run(projectDir)` | 多级路径断链、分片评估、密钥与本机路径、多语言动作及防套壳全面体检 |
| `internal/security` | `Obfuscate(plain)`, `FormatGoByteSlice(b)` | 32 字节密钥流 + 位置扰动混淆 |
| `internal/builder` | `Build(projectDir, opts)` | 动作编译、`core` 代码生成（含 CWD 锚定与 `workspace.json` 动态雷达）、macOS Universal 2 合并与纯净 `.zip` 打包 |
| `internal/logger` | `Init(verbose)`, `Info/Warn/Error(...)`, `LogPath()`, `Close()` | 结构化排障日志（`log/slog`） |
