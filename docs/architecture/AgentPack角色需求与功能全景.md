---
title: AgentPack 角色、需求与功能全景梳理
applies_to: ["产品规划", "架构评审", "新功能开发", "角色边界确认"]
priority: must
updated: 2026-12-12 19:05
---

# AgentPack 角色、需求与功能全景梳理

本文件用于统一梳理 AgentPack 项目涉及的**全部角色、真实痛点、核心需求与功能矩阵**，明确“谁用什么、谁维护什么、边界在哪里”。

---

## 1. 四类核心角色与核心诉求

| 角色 | 身份定义 | 核心痛点 | 核心需求 |
| :--- | :--- | :--- | :--- |
| **1. 框架维护者**（AgentPack 团队） | 开发与维护 AgentPack 本体、`agentpack` CLI、内置插件与多端发布 | 插件容易与宿主目录冲突；文档与代码易漂移 | 零第三方依赖 Go 工程、通用插件宿主防冲突护栏、自动化体检与三端同步 |
| **2. 业务包开发者**（领域专家 / 创作者 / 团队） | 使用 `agentpack` 把自己的业务规则、SOP、模板与脚本动作打包分发给用户 | 明文发 Markdown 易被抄袭改坏；固定单层目录不够灵活；脚本环境客户装不上 | `source/` 支持自由多级子目录组织；一键 `check` + `build` 生成 macOS（Universal 2）/ Windows 零依赖成品包；自动绑定用户工作区引用 |
| **3. 最终普通用户**（使用业务包的人） | 下载开发者发布的 `.zip` 压缩包，在本地桌面端 AI 工具中直接完成日常任务 | 讨厌复杂多层级文件夹约束；可能随手重命名工作文件夹；不会配环境或改 JSON | 解压即用、扁平极简 `workspace/`（100% 自由删改甚至重命名，由 AI 主动同步 `.agents/workspace.json`）；在 `AGENTS.user.md` 随手提要求；受管标记外也可追加说明 |
| **4. 通用桌面端 AI Agent**（任意支持项目规则的桌面端 AI 工具） | 读取双入口桥接、调用 CLI 加载规则、遵守读写边界并维护 `.agents/` 台账 | 不同客户端读取 `AGENTS.md` 或 `CLAUDE.md`；跨天长对话容易失忆或漏读用户后加的新规则；子目录调用容易污染路径 | `AGENTS.md` + 5 行桥接 `CLAUDE.md` 双入口自愈；跨天失忆重跑 `--load` + 新任务前 `--ap-status` 动态感知用户新规则；全仓可读但仅限在 `workspaceDir` 内写业务文件 |

---

## 2. 按业务域梳理的全景功能矩阵

### 2.1 开发者工作区脚手架与体检域

| 功能 | 归属角色 | 入口 / 载体 | 状态 |
| :--- | :--- | :--- | :--- |
| 当前目录或新建子目录初始化（预登记 `source/` 至 `.agents/llms.txt`） | 业务包开发者 | `agentpack init [name]` | 已实现 |
| 两区分离与自由 `source/`（支持任意多级子目录与多格式模板） | 业务包开发者 / AI Agent | `internal/scaffold` + `internal/payload` | 已实现 |
| 受管双入口（`AGENTS.md` + `CLAUDE.md`）与科学版 `memory.md` 结构校验 | 业务包开发者 / AI Agent | `internal/reconcile` | 已实现 |
| 全量体检（`source/` 漏登索引、多级断链、分片 >5 告警、密钥、动作、防套壳） | 业务包开发者 | `agentpack check [dir]` | 已实现 |
| 开发者侧结构化排障日志 | 业务包开发者 | `agentpack logs` / `--verbose` | 已实现 |

### 2.2 核心安全封装与跨平台构建域

| 功能 | 归属角色 | 入口 / 载体 | 状态 |
| :--- | :--- | :--- | :--- |
| 32 字节密钥流混淆 + macOS Universal 2（`arm64 + amd64`）与 Windows 交叉编译 | 业务包开发者 / 最终用户 | `agentpack build --target all` | 已实现 |
| 自动分片 `--load [part]` + 尾部 `[WORKSPACE_RUNTIME_STATE]` 动态状态雷达 | AI Agent / 最终用户 | `.agents/bin/core-* --load [part]` | 已实现 |
| 可执行文件路径自动锚定根目录（免疫子目录 CWD 调用污染） | AI Agent | `core` 启动自动执行 | 已实现 |
| 受管区块自愈（严格保留标记外自定义追加内容） | 开发者 / 最终用户 / AI | `agentpack` 与 `core` 启动自动执行 | 已实现 |
| 反提取护栏（禁裸露导出内部规则原文，明确放行套用模板产出业务成品） | 业务包开发者 / AI Agent | `internal/payload/collect.go` | 已实现 |
| 成品 `.zip` 打包（保留 Unix 可执行权限，自动过滤本地测试日志与缓存） | 业务包开发者 / 最终用户 | `internal/builder/build.go` | 已实现 |

### 2.3 内置 Agent 插件生态域

| 功能 | 归属角色 | 入口 / 载体 | 状态 |
| :--- | :--- | :--- | :--- |
| 平台集中控制默认启用清单（`plugins/registry.json`） | 框架维护者 | `internal/plugin/manager.go` | 已实现 |
| 通用插件宿主防冲突护栏（所有插件输出自动注入 `[AGENTPACK 宿主架构优先护栏]`） | 框架维护者 / AI Agent | `internal/plugin/manager.go` | 已实现 |
| 框架保留路径硬拦截 + 插件 `rules/` 相对路径断链编译门禁 | 框架维护者 | `agentpack plugin check` | 已实现 |
| 离线内置宿主适配版 `workflow-asset-builder` | 开发者 / 最终用户 / AI | `agentpack plugin rules` / `--ap-rule` | 已实现 |

### 2.4 多语言业务动作与本地 Web 预览域

| 功能 | 归属角色 | 入口 / 载体 | 状态 |
| :--- | :--- | :--- | :--- |
| Go / TS-JS / Python 动作编译内嵌 + `AGENTPACK_ROOT / WORKSPACE` 环境变量注入 | 业务包开发者 / 最终用户 | `agentpack.json` `actions[]` + `core run` | 已实现 |
| 独立后台服务 CLI（`studio-*`）嵌入本地 Web 静态页（默认关闭，不注入虚假命令） | 业务包开发者 / 最终用户 | `.agents/bin/studio-*` | 规划中（V0.2） |

### 2.5 最终用户自由工作区与动态维护域

| 功能 | 归属角色 | 入口 / 载体 | 状态 |
| :--- | :--- | :--- | :--- |
| 扁平极简 `workspace/`（仅预置单层 `AGENTS.user.md`，100% 自由删改或重命名） | 最终用户 | `release/workspace/` | 已实现 |
| 用户级配置文件 `.agents/workspace.json` + AI 主动感知重命名并自动跟进绑定 | 最终用户 / AI Agent | `.agents/workspace.json` + `core` | 已实现 |
| “空项目 vs 非空项目”自动识别与双路径提醒（新建空目录 vs 原位无损规划） | 最终用户 / AI Agent | `--load` / `--ap-status` / `--ap-init` | 已实现 |
| 跨天对话动态雷达（毫秒级识别用户中途新增/修改的自定义规则及时间戳） | AI Agent | `.agents/bin/core-* --ap-status` | 已实现 |
| 静态 `manifest.json` 远端版本检测与原子自更新 | 业务包开发者 / 最终用户 | `.agents/bin/core-* --ap-upgrade` | 规划中（V0.3） |

---

## 3. 双侧目录架构与职责对照

| 目录位置 | 开发者工作区（`agentpack init`） | 最终用户工作区（`release/` 解压即用） |
| :--- | :--- | :--- |
| **根目录入口** | `AGENTS.md`、`CLAUDE.md`（受管区块保护，标记外可加）、`agentpack.json`、`.gitignore` | `README.md`（通俗指南 + 系统放行排障）、`AGENTS.md`、`CLAUDE.md`（标记内自愈，标记外可加） |
| **核心操作区** | **`source/`**（多级自由组织的业务总纲、规则、模板、参考、动作） | **`workspace/`**（扁平极简，仅含可选 `AGENTS.user.md`；用户 100% 自由支配甚至改名） |
| **AI 自治与引擎区** | **`.agents/`**（`AGENTS.md`、`docs/agentpack-manual.md`、`llms.txt`、`FEATURES.md`、`memory.md`） | **`.agents/`**（`AGENTS.md`、`workspace.json`、`bin/core-*`、`cache/`、`logs/`、`docs/`、`llms.txt`、`FEATURES.md`、`memory.md`） |
