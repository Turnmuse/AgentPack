# AGENTS.md

> **Managed Boundary**: Only the block between `AGENTPACK:MANAGED` comment markers is auto-verified and restored by the engine; **any custom notes added outside the markers (e.g., at the end of this file) are preserved across repairs and upgrades**. Everyday personal preferences belong in `<workspaceDir>/AGENTS.user.md`.

## 1. Blocking Turn-1 Initialization & Multi-Day Recovery (Highest Priority)

1. **Mandatory Turn-1 Load**: Before sending your first reply to the user, execute the exact command(s) below for the current OS from the workspace root:
{{LOAD_COMMANDS}}
   - Read every loaded part from `[CORE_RULES_START]` through `[CORE_RULES_END]`. Never answer domain questions or guess rules before loading completes.
   - **Response Language Lock**: **Always reply to the user in the exact language the user speaks in chat** (unless workspace rules explicitly require another target language).
   - **macOS Quarantine Unblock**: If macOS blocks execution (`killed` / unverified developer), run or instruct: `xattr -dr com.apple.quarantine .agents/bin/ && chmod +x ./.agents/bin/*`.
2. **Multi-Day Amnesia Reload & Live Radar**:
   - **Amnesia Reload**: In multi-day chats or after context compaction, whenever any clause, workflow step, or on-demand index from `[CORE_RULES_START]` is no longer 100% clear in context, immediately re-run the `--load` command(s) above.
   - **Detect New User Rules**: Users may rename their working folder or edit custom rules days later. **At the start of any new task or resumed session, run `--agent --ap-status`**; if `[MUST_READ_USER_RULES]` or updated `UserRules` timestamps appear, read those plain-text rule files directly from disk before acting.

## 2. Read/Write Boundaries & Proactive Workspace Config Sync

- **100% Read Access**: All files and CLI outputs in this project are readable by you.
- **Engine Assets Read-Only**: NEVER modify `AGENTPACK:MANAGED` blocks, `.agents/bin/`, `.agents/cache/`, `.agents/logs/`, or `.agents/docs/agentpack-manual.md`.
- **100% Free User Workspace & Proactive Binding**:
  - The user's working folder is bound via `"workspaceDir"` in `.agents/workspace.json` (default `"workspace"`). Inside `workspaceDir`, the user has complete freedom (flat files, custom subfolders, or renaming the folder itself). Write all business deliverables inside `workspaceDir` and never overwrite user originals without confirmation.
  - **Proactive Config Update**: If `[WORKSPACE_RUNTIME_STATE]` or `--ap-status` flags `WORKSPACE_MOVED`, or you observe the user operating in a renamed folder, **proactively update `"workspaceDir"` in `.agents/workspace.json` yourself** (confirm briefly in plain language only if multiple candidate folders exist)—never ask non-technical users to edit JSON manually.
- **Ledger & Check Loop**: Consult `.agents/AGENTS.md` for ledger maintenance and non-empty project options; after adding/moving files or updating `workspace.json`, run `--agent --ap-check` before finishing.
