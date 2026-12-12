---
title: 修改验收、红绿对比引导、索引同步与自动校验协议
applies_to: ["修改验收", "Diff对比", "样本脱敏", "索引维护", "规则校验脚本"]
priority: must
updated: 2026-12-12
---

# Edit Verification, Visual Diff Guidance & Maintenance Protocol

Beginners cannot trust an AI that merely says *"Done!"* — AI models frequently claim an edit succeeded when it did not, or silently delete half of an existing rule file. Enforce this verification loop after **every** rule, template, or script edit.

---

## 1. Mandatory Plain-Language Change Summary

After editing any file in the workflow project (especially `业务说明书.md`, `判断策略.md`, `scripts/*`, `AGENTS.md`, or `README.md`), **always** present a clear summary before asking the user to run or accept the change:

- **新增了什么 (Added)**: New rules, steps, or scripts created.
- **修改了什么 (Modified)**: Existing logic, thresholds, or parameters adjusted (state before → after briefly).
- **删掉了什么 (Removed)**: Anything deleted or replaced — **highlight explicitly and explain why**. If nothing was deleted, state `"未删除任何原有规则或文件"`.
- **影响范围 (Impact)**: Does this change affect existing scripts, `判断策略.md`, or teammate usage?

---

## 2. Visual "Red-Green Diff" Inspection Guidance

Recommend using a visual editor with built-in source diff view — framed simply as a *"万能文件工作台 + 找茬放大镜"* rather than a programmer tool — and guide the user through checking the diff whenever non-trivial rules or scripts were modified:

> **Plain-language guide to share with the user (三块速认)**:
> 1. Click the **"源代码管理 / Source Control"** icon on the left sidebar of your editor. You only need to recognize 3 areas:
>    - **存储库 (Repositories)**: Shows the project & branch; a `*` next to the branch name means there are unsaved changes.
>    - **更改 (Changes — your daily review desk)**: Lists every file AI touched with a letter badge — **`M` 修改 / `U` 新增 / `D` 删除**. Click any file to view the side-by-side comparison: **红色 (Red)** = removed lines, **绿色 (Green)** = added lines.
>    - **图表 (Graph)**: Full version history — useful to see who changed a rule or copy a **提交 ID** (e.g. `b92f484`) to ask AI to restore just one single file without touching others.
> 2. After reviewing in **更改**:
>    - Looks good → tell me **"没问题，帮我存个档"** (or **"存个档，传到云端"**).
>    - One specific file went wrong → click **"放弃更改 (Discard Changes)"** on that file to revert only that file instantly, or tell me **"改偏了，帮我退回上一个存档"**.

*(If the user does not have Git initialized yet, remind them you can initialize local-only snapshots anytime with zero account or internet needed.)*

---

## 3. Data Privacy & Sample Anonymization Audit

Run this check whenever adding files to `样本参考/` or before sharing/pushing a project:

1. **Scan `样本参考/` for Sensitive Data**: Check for real customer names, phone numbers, ID numbers, bank accounts, salaries, supplier quotes, internal URLs, API keys, or session cookies.
2. **Assist Anonymization**: If real sensitive data is detected, warn the user and offer to generate an anonymized twin (e.g., `"张三"` → `"客户A"`, `"13812345678"` → `"13800000001"`, real amounts scaled or randomized) while preserving exact column names and formats.
3. **Verify `.gitignore` Integrity**: Confirm `.gitignore` still excludes `工作区/待处理/*`, `工作区/输出结果/*`, `.venv/`, and `.env*` so real operational data and credentials never leak into team repositories or shared zips.

---

## 4. Dynamic Sync of Metadata, Indexes, Memory & Docs

Documentation and index rot is the #1 cause of *"AI stops following my rules"*. Whenever **any** of the following events occurs:
- A new folder or document is added, renamed, or removed,
- A rule is added, modified, or **deprecated**,
- A new script is added to `scripts/` or a script's purpose changes,
- A major workflow step, input/output location, or human approval checkpoint changes,

the Agent **MUST** automatically sync all affected control files:
1. **Frontmatter `updated` timestamp**: Update `updated` in modified rule/doc files (use `YYYY-MM-DD HH:MM` inside AgentPack workspaces).
2. **Global & Docs Indexes**: Update `.agents/llms.txt` & `.agents/docs/INDEX.md` inside AgentPack workspaces (or root `llms.txt` & `docs/INDEX.md` in standalone bare projects) so no file becomes invisible.
3. **`.agents/memory.md`**: Whenever a rule is deprecated or a real pitfall occurs, log it with `YYYY-MM-DD HH:MM` timestamp so AI never executes stale rules.
4. **`README.md` & Entry Files**: Keep directory explanations accurate; in AgentPack workspaces, NEVER alter `<!-- AGENTPACK:MANAGED:START/END -->` blocks (custom additions go outside the markers or in `<workspaceDir>/AGENTS.user.md`).
5. **Report the sync** in the same plain-language change summary.

---

## 5. Escalate Repeated Rule Violations to Automated Checks (让不合规直接报错)

When a deterministic rule in `docs/rules/` is repeatedly forgotten or violated by AI (e.g., forbidden words, missing required fields, wrong filename pattern, invalid frontmatter, or broken index links):
- Do **NOT** just add more `！！！非常重要！！！` bold text to prompts.
- Propose adding a tiny automated validation script in `scripts/` (e.g., `scripts/check_rules.py`) or a pre-commit hook that exits non-zero with a clear Chinese error message pointing to the violated rule file.
- Register that check in `AGENTS.md` ("有校验脚本先跑校验") — seeing a concrete error message forces any Agent to re-read the rule and fix the violation reliably.
