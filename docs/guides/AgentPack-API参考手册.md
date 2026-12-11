---
title: AgentPack API 与命令参考手册（实时同步）
applies_to: ["CLI 命令变更", "配置项变更", "插件规范变更", "核心 API 维护"]
priority: must
updated: 2026-12-12
---

# AgentPack API 与命令参考手册

> **实时同步铁律**：每次新增/修改 `agentpack` 命令、`core` CLI 参数、`agentpack.json` 字段、插件 `plugin.json` / `registry.json` 结构或核心内部包接口时，**必须同步更新本文件与 `updated` 日期**。

---

## 1. 开发者 CLI 命令（`agentpack`）

| 命令 | 参数与选项 | 说明 |
| :--- | :--- | :--- |
| `agentpack init [dir]` | `--verbose` / `-V` | 初始化开发者工作区：由框架创建 `AGENTS.md`、`agentpack.json`、`source/`，并应用 `registry.json` 中默认开发者插件模板 |
| `agentpack check [dir]` | `--verbose` / `-V` | 工作区体检：自动分片评估（>5 片告警）、断链扫描、密钥与本机路径扫描、多语言动作校验、禁止嵌套套壳检测 |
| `agentpack build [flags] [dir]` | `--target native\|mac\|win\|all` | 先强制执行 `plugin.ValidateAll()` 与 `checker.Run()`，再编译混淆 `core` CLI、多语言动作与成品 `.zip` |
| `agentpack plugin list` | 无 | 列出全部内置插件及其 `audience` 与默认归属标签 |
| `agentpack plugin check` | 无 | 校验全部内置插件：`plugin.json` 合法性、严禁触碰框架保留路径、严禁 `rules/` 存在不可达相对路径断链 |
| `agentpack plugin rules <id> [topic]` | `[topic]` 可选 | 按需输出指定插件的主入口规范（`SKILL.md`）或子主题剧本，并自动将内部相对路径重写为命令 |
| `agentpack plugin apply <id> [dir]` | `[dir]` 默认当前目录 | 非破坏性复制插件 `templates/` 到目标目录（硬拦截框架保留路径，跳过已存在文件） |
| `agentpack logs` | 无 | 输出本机 `~/.agentpack/logs/agentpack-YYYY-MM-DD.log` 路径及最近 30 行日志 |
| `agentpack version` | `-v` / `--version` | 查看当前版本号 |

---

## 2. 最终用户侧核心 CLI 命令（`core-mac` / `core-win.exe`）

| 命令 | 说明 |
| :--- | :--- |
| `--load [part]` | 校验并自愈同目录 `AGENTS.md` 受保护区块，随后输出核心规则与轻量插件路由索引；超过 `maxBytes` 时自动按段落分片，末尾输出 `[CORE_RULES_MORE]` 引导依次读取 `--load 2`、`--load 3`... 直至 `[CORE_RULES_END]` |
| `--ap-rule <plugin> [topic]` | 按需离线解码并输出内置插件的完整原版规范或子主题剧本（别名 `--ap-rules`），所有内部互链均已自动改写为 `--ap-rule` 命令 |
| `run <action> [args...]` | 解码缓存（`.agentpack/cache/<name>-<hash>[.exe]`）并执行内嵌多语言业务动作，完整透传 `stdin`/`stdout`/`stderr` 与退出码 |
| `--ap-actions` | 列出当前包内置的全部多语言业务动作 |
| `--ap-init` | 先自愈 `AGENTS.md`，再检测目录是否为空；仅空白目录释放内置插件模板（含 `AGENTS.user.md`、`llms.txt`、`FEATURES.md`、`scripts/` 等），已有业务文件的老项目自动跳过 |
| `--ap-status` | 自愈 `AGENTS.md` 并输出包名、版本、构建时间、平台、日志路径与更新源状态 |
| `--ap-logs` | 输出 `.agentpack/logs/core.log` 最近 30 行排障日志 |
| `--ap-upgrade` | 自更新入口（V0.3 接入静态 `manifest.json` 校验与原子自替换） |
| `--version` / `--help` | 查看版本与帮助 |

---

## 3. 工程配置 Schema（`agentpack.json`）

```json
{
  "name": "my-workspace",
  "version": "0.1.0",
  "description": "工作区说明",
  "sourceDir": "source",
  "releaseDir": "release",
  "coreCli": {
    "binaryPrefix": "core",
    "maxBytes": 20480
  },
  "studioCli": {
    "enabled": true,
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

---

## 4. 插件配置 Schema（`plugins/registry.json` & `plugin.json`）

- **`plugins/registry.json`**（仅由 AgentPack 官方维护）：
  - `defaultDeveloperPlugins`: `agentpack init` 默认应用的开发者插件 ID 列表。
  - `defaultEndUserPlugins`: `agentpack build` 默认内嵌至最终用户 `core` CLI 的插件 ID 列表。
- **`plugins/<id>/plugin.json`**（单个插件全部配置收敛于此）：
  - `id` / `name` / `version` / `summary`: 插件元数据。
  - `audience`: `"developer"` | `"end-user"` | `"both"`。
  - `userIgnore`: 当 `audience == "both"` 时，面向最终用户裁剪掉的相对路径或目录前缀列表（如 `["templates/.gitignore", "rules/dev-only.md"]`）。
- **框架保留路径（插件严禁触碰，`plugin check` 硬拦截）**：
  - `AGENTS.md`、`agentpack.json`、`.agentpack/`、`core-*`、`studio-*`。

---

## 5. 核心 Go 内部包 API 速览

| 包路径 | 核心导出接口 | 职责 |
| :--- | :--- | :--- |
| `internal/config` | `Default(name)`, `Load(dir)`, `Save(dir, cfg)` | `agentpack.json` 读写与默认值补全 |
| `internal/plugin` | `LoadRegistry()`, `List(aud)`, `Get(id)`, `ValidateAll()`, `IsReservedPath(p)`, `CollectTemplates(...)`, `ApplyTemplates(...)`, `CollectRules(...)`, `ReadRuleTopic(...)`, `BuildEndUserRoutingSummary(prefix)` | 内置插件嵌入管理、保留路径拦截、断链校验、链接自动改写与按需加载 |
| `internal/scaffold` | `Init(targetDir, projectName)` | 开发者工作区初始化（框架骨架 + 默认插件模板） |
| `internal/payload` | `Collect(projectDir, cfg)` | 规则收集、路径内联改写、防提取护栏与轻量插件路由索引注入 |
| `internal/checker` | `Run(projectDir)` | 全面工作区体检与报告生成 |
| `internal/security` | `Obfuscate(plain)`, `FormatGoByteSlice(b)` | 32 字节密钥流 + 位置扰动混淆 |
| `internal/builder` | `Build(projectDir, opts)` | 插件校验、多语言动作编译、`core` 源码生成、交叉编译与 `.zip` 打包 |
| `internal/logger` | `Init(verbose)`, `Info/Warn/Error(...)`, `LogPath()`, `Close()` | 结构化日志（`log/slog`）与本地排障落盘 |
