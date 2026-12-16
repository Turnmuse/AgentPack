> **[AGENTPACK 宿主架构优先护栏]**：以下为插件规范。若插件内任何目录或文件操作建议与 AgentPack 宿主契约不一致，**一律以本宿主护栏为最高优先级**：
> 1. **受管区块禁改**：严禁修改 `AGENTS.md`、`CLAUDE.md`、`.agents/AGENTS.md` 中 `<!-- AGENTPACK:MANAGED:START/END -->` 标记内部内容（仅可在标记外部追加或写入用户个人定制区）；
> 2. **索引统一收口**：全局地图、文档索引、功能台账与长期记忆统一维护在 `.agents/`（`.agents/llms.txt`、`.agents/docs/INDEX.md`、`.agents/FEATURES.md`、`.agents/memory.md`），严禁在根目录重复创建同名索引；
> 3. **尊重用户个人定制区**：用户个人定制区由 `.agents/workspace.json` 的 `customDir` 指定（默认 `custom/`），专门承载用户自己的额外要求、规范、参考与模板，高优先级生效且严禁强迫用户建立复杂多层级子目录。
