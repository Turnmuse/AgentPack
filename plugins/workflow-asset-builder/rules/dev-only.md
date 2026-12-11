## 开发者侧工程与打包规范（workflow-asset-builder · Dev Only）

1. **严格隔离开发态与分发态**：
   - 根目录 `AGENTS.md`、`llms.txt`、`FEATURES.md`、`.agents/memory.md` 仅用于开发者与 AI 维护本工程，不会进入 `release/`。
   - 所有交付给最终用户的核心规则、模板与参考资料统一放入 `source/`（主入口为 `source/AGENTS.md`），由 `agentpack build` 加密内嵌进 `core` CLI。
2. **文档元数据与体积控制**：
   - `source/` 下所有 Markdown 建议包含 YAML `frontmatter`（`title`、`applies_to`、`priority`、`updated`）。
   - 全量规则载荷控制在 `agentpack.json` 的 `maxBytes`（默认 20KB）以内，防止桌面端 Agent 截断标准输出。
3. **安全与防套壳红线**：
   - 严禁在 `source/` 中写入真实 API Key、Token、私钥或本机绝对路径（`agentpack check` 会自动拦截）。
   - 禁止对已包含其他开发者 `core-mac` / `core-win.exe` 的目录进行二次嵌套打包。
4. **每次改动后必跑体检**：修改 `source/` 规则或 `agentpack.json` 后先执行 `agentpack check`，无 `ERROR` 后再执行 `agentpack build --target all`。
