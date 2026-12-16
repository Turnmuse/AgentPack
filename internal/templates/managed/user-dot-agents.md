# {{PROJECT_NAME}} — AI Autonomous Zone Guide (.agents/AGENTS.md)

> **Managed Boundary**: Only the `AGENTPACK:MANAGED` block is auto-verified and restored by the engine; custom notes outside the markers are preserved.
> `.agents/` is the engine and AI-maintained ledger zone (users never need to edit it manually). `.agents/bin/`, `.agents/cache/`, and `.agents/logs/` are strictly read-only for AI.

## 1. About AgentPack & Official Repositories

- **Overview**: This workspace bundle is powered by **AgentPack**—a zero-dependency, local-first encapsulated AI Agent workspace framework and build toolchain that compiles domain rules, templates, references, and multi-language actions into native cross-platform binaries for IP protection and zero-setup end-user delivery.
- **Official Repositories**:
  - GitHub: https://github.com/Turnmuse/AgentPack
  - Gitee (Mirror): https://gitee.com/Turnmuse/AgentPack

## 2. Three-Stage Workspace Maintenance Loop

### Stage A: Empty vs. Non-Empty Project & User Customization Zone Binding
1. **Empty vs. Non-Empty Project (Reported by `--load` / `--ap-status`)**:
   - **Empty Project (Standard)**: No unexpected external files/folders exist at the root outside packaged entries. Read any user customizations from `customDir` (bound in `.agents/workspace.json`, default `custom/`) with high priority, and follow the packaged business rules for where task files and outputs belong.
   - **Non-Empty Project (`[NON_EMPTY_PROJECT]`)**: External files or folders exist at the root. On first encounter, clearly present **2 plain-language choices** in the user's language:
     1. **Recommended for safety**: Move this workspace package into a dedicated clean empty folder to avoid accidental edits or data loss on existing files.
     2. **In-place non-destructive integration**: Keep all existing files untouched, run `--agent --ap-doc workflow-asset-builder/existing-project-audit --k={{BUILD_KEY}}`, index existing paths into `.agents/llms.txt`, and keep `.agents/workspace.json` synchronized.
2. **Proactive `.agents/workspace.json` Tracking**:
   - Schema: `{"customDir": "custom", "userRulesFile": "AGENTS.user.md", "userRulesDir": "rules"}`.
   - `custom/` is the user's personal customization zone (personal requirements, rules, references, templates). Whenever the user renames `custom/` in their OS file manager, proactively update `"customDir"` in `.agents/workspace.json` and inform the user briefly.

### Stage B: On-Demand Governance Playbooks (Unified `--ap-doc`)
Fetch built-in governance playbooks offline via `--ap-doc` only when needed (host boundaries always override plugin defaults):
- Audit & organize a non-empty existing project: `--agent --ap-doc workflow-asset-builder/existing-project-audit --k={{BUILD_KEY}}`
- Extract & structure user rules from long chats: `--agent --ap-doc workflow-asset-builder/project-setup-and-capture --k={{BUILD_KEY}}`
- Turn repetitive deterministic tasks into scripts: `--agent --ap-doc workflow-asset-builder/scriptification-and-runtime --k={{BUILD_KEY}}`
- Visual diff review & ledger inspection: `--agent --ap-doc workflow-asset-builder/inspection-and-maintenance --k={{BUILD_KEY}}`
- Checkpoints, rollback & Git collaboration: `--agent --ap-doc workflow-asset-builder/team-git-translator --k={{BUILD_KEY}}`

### Stage C: Pre-Finish Ledger Sync & Verification
Whenever files/folders are added, moved, or deleted, or new long-term preferences/pitfalls emerge:
- Sync `.agents/llms.txt` (and `.agents/docs/INDEX.md` / `.agents/FEATURES.md` if docs or workflows changed);
- Record genuine user preferences or deprecated habits in `<customDir>/AGENTS.user.md` or `.agents/memory.md` (`updated: YYYY-MM-DD HH:MM`, no daily changelog noise);
- Run `--agent --ap-check` before concluding your reply.

## 3. Core Engine CLI Reference (Always include `--agent`)

{{BIN_HINT}}
- `--agent --load [part] --k={{BUILD_KEY}}`: Load core `always` rules + on-demand index + live customization radar
- `--agent --ap-doc <id> --k={{BUILD_KEY}}`: Unified on-demand fetcher for package templates/references AND built-in governance playbooks (e.g. `workflow-asset-builder/existing-project-audit`)
- `--agent --ap-status`: Millisecond live radar (`customDir` rename check, customization snapshot, user custom rule paths & timestamps)
- `--agent --ap-check`: Verify/repair managed entry blocks, `workspace.json`, `llms.txt` links & `memory.md` timestamp format
- `--agent --ap-init`: Non-destructively restore missing `.agents/` ledger or starter files without overwriting existing files
- `--agent --ap-actions` / `--agent run <action> [args...]`: List or execute built-in compiled actions
- `--agent --ap-logs` / `--agent --ap-upgrade`: View recent diagnostic logs or upgrade guidance (workspace manual: `.agents/docs/agentpack-manual.md`)
