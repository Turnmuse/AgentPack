---
title: AgentPack 使用与 API 参考手册（实时同步）
applies_to: ["CLI 命令变更", "配置项变更", "插件规范变更", "核心 API 维护", "开发者与用户使用手册"]
priority: must
updated: 2026-12-21 20:30
---

# AgentPack 使用与 API 参考手册

> **实时同步铁律**：本手册是 AgentPack 的权威参考手册，同时也是自动裁切生成开发者工作区与最终用户工作区 `.agents/docs/agentpack-manual.md` 的单一真相来源（自动继承顶部 `updated` 时间戳）。每次增改命令、配置字段、插件规范或核心接口时，**必须同步更新本文件**。

---

## 1. 项目简介与官方仓库

**AgentPack** 是一款**零外部依赖、本地优先**的封装式 AI Agent 工作区开发与分发框架。

- **核心职责**：将开发者沉淀在 `source/` 中的业务规则、模板、参考资料与多语言脚本动作，封装为跨平台原生二进制（macOS Universal 2 / Windows / Linux）与受保护双入口（`AGENTS.md` + 极简桥接 `CLAUDE.md`）；既保护核心知识资产不被明文泄露，又让最终用户“解压即用”，零环境配置接入任意通用桌面端 AI 工具。
- **两区分离与高度自由理念**：
  - **开发者侧**：`source/` 为自由业务源目录（支持任意多级子目录与常见结构化文本模板，辅以断链、密钥与索引漏登体检），`.agents/` 为 AI 自治区。
  - **最终用户侧**：`custom/`（由 `.agents/workspace.json` 的 `customDir` 动态绑定）为**用户个人定制区**，专门存放最终用户自己的额外要求（`AGENTS.user.md`）、自定义规范、个人参考与个人模板（高优先级覆盖包内默认偏好；用户可自由删改或重命名，由 AI 主动跟进）；具体业务产出目录由各开发者在业务规则中定义（按需通过 `hooks.postBuild` 预建），框架本身严格保持业务无关；AgentPack 打包托管资产对 AI 全程可读但严禁 AI 篡改。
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
| `agentpack build [flags] [dir]` | `--target native\|mac\|win\|linux\|all`（支持逗号/加号组合如 `mac,win`、`mac,win,linux` 或重复传 `--target`）、`--split`（按目标平台拆分独立 `.zip`）、`--skip-verify`、`--agent`、`--lang zh\|en` | **安全 5 步非破坏性构建（AI 严禁未经开发者当轮明确要求擅自执行）**：先在同盘临时目录完整编译与执行 `hooks.postBuild` → 直接拿临时目录打包 100% 纯净 `.zip`（默认合并为单包 `<name>-v<ver>.zip`；附加 `--split` 时按目标平台分别产出 `<name>-v<ver>-mac.zip` / `-win.zip` / `-linux.zip`，各包仅含对应平台二进制与单平台入口文档，共享同一构建密钥）→ 若旧成品目录存在则整体备份至 `.agentpack/last-build-backup/`（最多保留 1 份，macOS 走 APFS 写时复制克隆）→ 清理不属于本次目标的残留旧平台二进制并将临时目录新文件逐个覆盖进成品目录（不清空、不删除任何本地用户文件）→ 清理临时目录并自动执行 `agentpack verify` 验收（`--skip-verify` 可应急跳过） |
| `agentpack verify [dir]` | `--agent`、`--verbose` / `-V`、`--lang zh\|en` | **打包前后全量对账验收**：自动读取 `agentpack.json` 与 `public-assets` 定位源码与成品（自动识别合并单包或 `--split` 拆分的 `-mac.zip` / `-win.zip` / `-linux.zip`），4 维硬检——① `source/` 全量物理文件去向对账（防 `.tsx` 等组件静默漏打）+ `public-assets` 逐文件 SHA-256 校验；② 真机解码全部 `--load` 与 `--ap-doc`，校验短 ID、磁盘资产路径、零 `source/` 残留与零私密/绝对路径泄漏；③ 以纯净 `.zip` 为基准核对成品目录官方文件完整性及执行权限位（自动放行成品目录中保留的本地用户文件）；④ 成品 `core` / `studio` 实机冒烟测试 |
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
  "checkWhitelist": [],
  "security": {
    "injectAntiExtract": true,
    "rewriteLocalLinks": true,
    "scanSecrets": true,
    "obfuscateGo": "auto"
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
  - **单文档显式覆盖与门禁**：任意 Markdown 可在 frontmatter 声明 `load: always | on_demand` 覆盖目录配置；最终归为 `on_demand` 的 Markdown 必填 `summary` 与 `when` 字段，否则 `check` 阻断打包；可选声明 `id: <ascii-id>`（字母/数字开头，仅允许字母、数字、下划线、短横线）以在文档跨目录移动时永久锁定其 `--ap-doc` 短 ID。所有文档内链仅允许相对路径，绝对路径将在 `check` 阶段直接报错。
- **`coreCli.maxChars`**：编译期预切分的单页字符上限（按 Unicode 字符计，默认 `11000` 字符/页，第 1 页预留 `500` 字符给运行时工作区路径指针，绝不通过 `--load` 返回用户磁盘文件内容）。
- **`actions[]`**：支持 Go / TS-JS（Bun）/ Python（PyInstaller / Nuitka）编译内嵌；运行时自动向子进程注入 `AGENTPACK_ROOT`、`AGENTPACK_WORKSPACE` 与 `AGENTPACK_CALLER_CWD` 环境变量。
- **`checkWhitelist[]`**：`agentpack check` 的 Git 冲突标记扫描采用**白名单机制**，默认仅扫描真正参与 AgentPack 运行与打包的资产（`AGENTS.md`、`CLAUDE.md`、`agentpack.json`、`public-assets` 文件及其解析出的全部外部/内部明文资产路径、`.agents/`、`sourceDir`、`actions[].entry`）。用户可在 `checkWhitelist` 中追加自定义需要纳入校验的相对路径，而 `_references/`、`_personal/` 等外部参考或私人目录不会触发误报。
- **独立明文资产清单（`public-assets`）**：与 `agentpack.json` 同级，采用类 `.gitignore` 极简按行格式，支持**两类输出归属**：
  1. **面向用户（默认，放用户根目录）**：直接写 `samples/` 或 `source/samples/`，原样输出至最终用户根目录（与 `.agents/`、`custom/` 同级）；
  2. **仅面向 AI（放 `.agents/` 下，不暴露在用户根目录）**：写 `agent: source/tools/` 或 `source/tools/ -> .agents/tools`，原样输出至 `.agents/tools/`，保持最终用户根目录极致清爽（允许 `.agents/` 下任意非保留子目录，严禁覆写 `.agents/bin|cache|logs|AGENTS.md|workspace.json|docs/agentpack-manual.md` 或 `custom/`）。
  命中项自动从加密二进制排除，规则与文档中的引用支持**开发/打包双端零换算**：开发者在 `source/` 中直接写相对路径（包括独立路径、无扩展名目录如 `starters/remotion/`，以及 `python3` / `uv` / `node` / `bash` 等任意语言命令行或 Shell 围栏代码块里的 `tools/qa.py`、`--script=tools/qa.py`、"tools/my script.py"），编译期会自动原位改写为最终目标路径（如 `.agents/tools/qa.py`、`.agents/starters/remotion/`），保留原有空格、引号与命令语法，非受管外链或伪路径原样保留。
- **开发态路径引用规范与 `check` 拦截红线**：
  - **开发态路径唯一原则**：`source/` 内打包文档的链接、行内代码与 Shell 代码块命令**一律写开发态真实相对路径**（支持相对于当前文档、`sourceDir` 根，或带 `sourceDir/` 前缀且能映射到已打包文档/`public-assets` 的真实路径），严禁提前手写打包后的 `.agents/...` 路径、严禁引用无法映射的 `source/` 裸目录或未纳入 `public-assets` 的本地私有目录；`build/`（`releaseDir`）仅为最终分发产物，开发调试阶段严禁回读 `build/`。
  - **合法运行时白名单**：仅框架编译生成的运行时入口（`.agents/bin/*`）与运行时账本（`.agents/AGENTS.md`、`workspace.json`、`llms.txt`、`memory.md`、`docs/`、`cache/`、`logs/`）及 `custom/`、`workspace/` 允许保留；其余抢跑 `.agents/` 路径、无法自动映射的 `source/` 残留路径及未纳入打包的本地路径均会在 `agentpack check` 阶段被直接阻断。
- **`studioCli`（后台静态预览服务 CLI）**：当 `studioCli.enabled: true` 且 `source/<webDir>/index.html` 存在时，构建期自动将静态网页整包嵌入编译为跨平台 `.agents/bin/studio-mac`（Universal 2）与 `studio-win.exe`：
  - `start [--port 0] [--idle <分钟>] [--open|--no-open]`：自动探测空闲端口，以独立后台进程启动并**立刻返回 URL 与退出码 0（绝不阻塞 Agent 终端）**；带原子文件锁防并发多开，并做深度健康+首页可用性探针——**旧实例健康直接复用，已死/僵死/报错则强制清理残留 PID 并自动重启**；
  - **双阶段无侵入智能自动退出（开发者无需在网页里写任何代码）**：
    1. **开着网页挂机**：AgentPack 自动注入监控脚本监听主窗口与同源 `iframe` 的真实鼠标/键盘/滚轮/触摸操作，连续无操作满 `idleTimeoutMins`（默认 30 分钟）即自动关闭；
    2. **关闭网页**：通过 `pagehide` / `beforeunload` + `sendBeacon` 感知标签页关闭，全部页面关闭后 **1 分钟内（默认 45 秒）自动优雅退出**并清理状态文件；
  - `status` / `stop`：查询运行状态、活跃标签数与无操作时长，或手动立即停止。
- **`hooks.postBuild`（单文件跨平台打包后置钩子）**：在 `agentpack.json` 中可选配置打包完成（成品目录已就绪、`.zip` 压缩之前）自动执行的**单一跨平台脚本**，便于开发者按需创建目录、写入动态文件或自定义后处理（产物自动打入 `.zip`）：
  - **极简单文件配置**：`"hooks": { "postBuild": "hooks/post-build.py" }`（或需要自定义超时时写 `{ "script": "hooks/post-build.py", "timeoutSecs": 120 }`）；
  - **支持 3 种跨平台语言（1 个文件 macOS / Windows / Linux 通用，无需分平台改脚本）**：`.py`（Python 3）、`.mjs` / `.js`（Node.js）、`.go`（单 `.go` 文件或 Go 包目录，由 `go run` 执行）；`agentpack check` 自动拦截 `.sh`/`.ps1`/`.bat` 等平台专属脚本；
  - **传入契约**：成品目录绝对路径作为**第 1 命令行参数**传入，并注入标准环境变量 `AGENTPACK_RELEASE_DIR`、`AGENTPACK_PROJECT_DIR`、`AGENTPACK_SOURCE_DIR`、`AGENTPACK_PROJECT_NAME`、`AGENTPACK_VERSION`、`AGENTPACK_BUILD_KEY`；退出码非 0 中止构建。

---

## 3. 最终用户侧核心 CLI 使用手册（`.agents/bin/core-*`）

### 3.1 目录职责、用户配置与读写边界

- **`README.md`**（根目录）：面向非技术普通用户的通俗上手指南与首次系统安全放行说明。
- **`AGENTS.md` & `CLAUDE.md`**（根目录全英文受管双入口）：打包后面向通用桌面端 AI 输出紧凑全英文协议（内置用户对话语言跟随锁，多页时明牌列出全部并行加载指令）；`AGENTPACK:MANAGED` 标记内由引擎自愈，**标记外允许用户或开发者自由追加说明**。
- **`.agents/workspace.json`**（用户个人定制区绑定配置）：
  ```json
  {
    "customDir": "custom",
    "userRulesFile": "AGENTS.user.md",
    "userRulesDir": "rules"
  }
  ```
  当普通用户直接重命名 `custom/` 文件夹时，**由 AI 根据 `--load` / `--ap-status` 提示主动判断并自动更新 `customDir`**，无需普通用户手动编辑 JSON。（若开发者通过 `hooks.postBuild` 在成品根目录新建了业务文件夹，构建器会自动将对应顶层名写入 `packagedRoots` 字段，使 `core` 视为合法打包目录而不会误报非空老项目；兼容读取旧字段 `workspaceDir`。）
- **`custom/`（或 `customDir` 指定目录 — 用户个人定制区）**：
  - 专门存放用户自己的**额外要求（`AGENTS.user.md`）、自定义规范、个人参考与个人模板**（高优先级生效，不混放日常业务成品）；默认仅预置单层极简引导文件 `AGENTS.user.md`，用户可 100% 自由增删改名。
- **AI 读写权限铁律**：AgentPack 打包与托管的一切文件对 AI **全部可读**；但 AI **严禁修改受管标记区块及 `.agents/bin|cache|logs|docs/agentpack-manual.md`**；日常业务产出目录遵循业务包自身规则或用户对话指示。

### 3.2 核心 CLI 命令表

在工作区根目录（或任意子目录，`core` 会自动通过自身可执行路径锚定回工作区根目录）执行 `./.agents/bin/core-mac <参数>`（Windows 执行 `.\.agents\bin\core-win.exe <参数>`）：

| 命令（AI 执行时均附加 `--agent`） | 说明 |
| :--- | :--- |
| `--agent --load [part] --k=<key>` | 读取编译期预切分的 `always` 核心规则与按需富摘要索引，并在第 1 页附带轻量工作目录与用户规则磁盘路径指针（不返回用户文件内容）；未带正确 `--k` 时输出安全伪装乱码流 |
| `--agent --ap-doc <id> --k=<key>` | 按需解码输出 `on_demand` 模板、参考资料或数据资产（编译期自动将源路径通过轻量 FNV-1a 哈希映射为跨版本稳定的一对一纯 ASCII 扁平短 ID，如 `brief-3p8q` / `d-7k9m2x`，也支持在 frontmatter 中通过 `id:` 显式锁定；彻底屏蔽原始中文/多级目录名且增删其他文件不影响已有 ID；`public-assets` 明文资产保持原路径不变；受 `--k` 保护，未授权输出乱码流） |
| `--agent --ap-rule <plugin> [topic] --k=<key>` | 按需离线输出内置治理插件剧本（顶部带宿主架构优先护栏，受 `--k` 保护） |
| `--ap-status`（AI 加 `--agent`） | 动态状态雷达：人工运行输出彩色极简摘要；`--agent` 模式输出生效 `customDir`、个人定制区快照、空/非空项目状态及用户自定义规则磁盘路径与修改时间戳 |
| `--ap-check`（AI 加 `--agent`） | 工作区体检与自愈：人工运行输出绿/黄/红彩色结果；`--agent` 模式输出结构化修复项与索引校验结果 |
| `--ap-init`（AI 加 `--agent`） | 无损幂等补齐缺失的 `.agents/` 基础台账与工作区引导文件（绝不覆盖已有文件） |
| `run <action> [args...]` | 解码缓存并执行内嵌业务动作，自动注入 `AGENTPACK_ROOT` / `AGENTPACK_CUSTOM_DIR` / `AGENTPACK_WORKSPACE` 环境变量 |
| `--ap-actions` / `--ap-logs` / `--ap-upgrade` | 查看动作列表、最近 30 行彩色排障日志或升级说明 |
| `--version` / `--help` | 人类终端帮助菜单（自动隐藏 `--agent`、`--load`、`--ap-doc`、`--ap-rule`、`--k` 等内部知识协议参数） |

### 3.3 规则冲突仲裁优先级

1. **资产保密与受管区块禁改红线**（最高优先级，不可绕过；正常套用模板生成业务成品完全放行）
2. **用户当前对话中的明确指令**
3. **`<customDir>/AGENTS.user.md` 及用户个人定制规范/参考/模板**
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
| `internal/payload` | `IsPackableSourceRel(...)`, `NewPathResolver(...)`, `GenerateStableDocID(...)`, `Compile(...)`, `Collect(...)`, `EstimateTokens(...)` | 多级自由 `source/` 资产收集、跨版本 FNV-1a 稳定短 ID、语言无关命令行 Token 与目录前缀改写、反提取边界声明与 Token 估算 |
| `internal/checker` | `Run(projectDir)` | 多级路径断链、分片评估、密钥与本机路径、多语言动作及防套壳全面体检 |
| `internal/security` | `Obfuscate(plain)`, `Deobfuscate(key, sealed)`, `FormatGoByteSlice(b)` | 标准库 AES-256-GCM 加密 + 掩码密钥防篡改 |
| `internal/builder` | `Build(projectDir, opts)` | 动作编译、`core` 代码生成（含 CWD 锚定与 `workspace.json` 动态雷达）、macOS Universal 2 合并与纯净 `.zip` 打包 |
| `internal/logger` | `Init(verbose)`, `Info/Warn/Error(...)`, `LogPath()`, `Close()` | 结构化排障日志（`log/slog`） |
