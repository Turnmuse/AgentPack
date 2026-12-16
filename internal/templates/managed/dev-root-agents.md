# {{PROJECT_NAME}} — 开发者工作区入口（AGENTS.md）

> **托管边界说明**：仅 `AGENTPACK:MANAGED` 起止注释标记范围内的内容由 AgentPack 自动托管（修改会被自动重置）；**标记范围之外（如本文件末尾）可自由追加项目补充说明，自动修复时将完整保留**。本文件仅用于开发者侧协作，不会进入 `release/` 分发目录。

- **每次会话启动与跨天失忆恢复**：先完整阅读 `.agents/AGENTS.md` 与 `.agents/llms.txt`；若长对话或跨天续聊后对项目结构与历史踩坑记忆模糊，重新核对上述文件后再动手。
- **两区职责与读写边界**：`source/`（自由多级目录组织核心业务资产）、`agentpack.json`（打包与 `loading` 分层配置）与 `public-assets`（类 `.gitignore` 按行配置需原样明文输出到最终用户根目录的文件/目录）归开发者维护；`.agents/` 归 AI 自主维护。**`build/`（`releaseDir`）仅为最终打包分发产物目录，开发者日常维护与本机调试严禁引导 AI 读取、引用或执行 `build/` 内的任何文件。**
- **修改 `source/` 强制收工闭环（必做）**：在 `source/` 内增删改任何业务规范、模板、参考或动作后，严禁直接结束回复——必须同步更新 `.agents/llms.txt`、按需更新 `.agents/FEATURES.md` 与 `.agents/memory.md`（仅在有真实新偏好、踩坑或废弃旧规则时记录，时间戳精确到 `YYYY-MM-DD HH:MM`），并运行 `agentpack --agent check` 确认 0 错误与 0 未处理 `[ACTION_REQUIRED]` 漂移。
- **`agentpack check` 与 `agentpack build` 权限严格分离（红线）**：日常改动与自检期间，AI **仅允许执行只读的 `agentpack --agent check`**；**严禁 AI 在未获得开发者当轮明确指令的情况下自行执行 `agentpack build`**（开发者可能正在 `build/` 成品目录内运行测试工程；即使执行 `build`，框架也会先在临时目录打包纯净 `.zip`、整体备份旧目录至 `.agentpack/last-build-backup/`（最多保留 1 份），再逐文件覆盖官方产物而不删除本地文件）。
