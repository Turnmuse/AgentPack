# {{PROJECT_NAME}} (v{{VERSION}}) — Core Workspace Context

## Execution & Asset Boundaries (Mandatory)
- **Inline vs. On-Demand Docs**: Every `[DOC: path]` section below is inlined here—**NEVER search for `source/` files on disk**. Fetch any `on_demand` template, reference, or built-in playbook via the single `--agent --ap-doc <id> --k={{BUILD_KEY}}` command when its trigger matches.
