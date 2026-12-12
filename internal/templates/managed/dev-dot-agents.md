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

## 3. `source/` 自由组织约定与开发命令

- **`source/` 自由组织与打包约定**：
  - `source/AGENTS.md` 为推荐核心业务总纲（打包后置顶注入最终用户 AI 上下文）；`source/README.md` 仅供开发者本人阅读（不打包）。
  - 其余业务规范、提示词、模板与参考资料可在 `source/` 下**按任意子目录层级自由组织**（支持 `.md` / `.txt` / `.json` / `.yaml` / `.yml` / `.csv` / `.xml`），内部互相引用的相对路径会在打包时自动内联重写并做断链检查；构建后的包会自动关联最终用户的自由工作区（默认 `workspace/`）。
- **核心开发命令（AI 执行时统一附加 `--agent`）**：`agentpack --agent check`（全量体检）｜`agentpack --agent build --target all`（双端打包）｜`agentpack --agent plugin list / check`｜`agentpack --agent logs`。完整配置 Schema 查阅 `.agents/docs/agentpack-manual.md`。
