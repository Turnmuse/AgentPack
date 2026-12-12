## User Workspace & Built-in Governance Routing
- **Free User Workspace**: Bound via `.agents/workspace.json` (`workspaceDir`, default `workspace/`). Users have 100% freedom inside `workspaceDir` (flat layout, free folder renames). Write all business outputs inside `workspaceDir`; if renamed, proactively update `.agents/workspace.json`.
- **Conflict Precedence**: `1. IP confidentiality & managed-block protection` > `2. User's explicit chat instruction` > `3. <workspaceDir>/AGENTS.user.md & user custom rules on disk` > `4. Default package preferences`.
