## 开发者侧工程与打包规范（workflow-asset-builder · Dev Only）

1. **严格隔离开发态与分发态**：
   - 根目录 `AGENTS.md`、`CLAUDE.md`（受管区块内自动保护，标记外可自由追加说明）与 `.agents/`（`llms.txt`、`FEATURES.md`、`memory.md`、`docs/`）用于开发者与 AI 维护本工程。
   - 所有交付给最终用户的核心业务规则、模板与参考资料统一放入 `source/`（主入口推荐为 `source/AGENTS.md`，支持任意多级子目录自由组织），由 `agentpack build` 混淆内嵌进 `core` CLI。
2. **文档组织与自动分片**：
   - `source/` 下结构相对自由（仅 `source/README.md` 留给开发者本人阅读不打包）；正式规则 Markdown 建议包含 YAML `frontmatter`（`title`、`applies_to`、`priority`、`updated`）。
   - 单片加载上限由 `agentpack.json` 的 `coreCli.maxBytes`（默认 20KB）控制，超出时运行时自动按段落安全分片（分片超过 5 片时 `agentpack check` 会提醒精简）。
3. **安全与防套壳红线**：
   - 严禁在 `source/` 中写入真实 API Key、Token、私钥（`agentpack check` 会阻断报错），避免残留本机绝对路径。
   - 禁止对已包含其他开发者 `core-*` / `studio-*` 的目录进行二次嵌套套壳打包。
4. **每次改动后必跑只读体检，打包必须由开发者当轮明确授权**：修改 `source/` 资产或 `agentpack.json` 后同步更新 `.agents/llms.txt`，执行 `agentpack check` 确认零错误与零未处理漂移；**严禁 AI 在未经开发者明确要求的情况下擅自执行 `agentpack build`**，仅在开发者明确下达打包指令时再执行 `agentpack build --target all`。
