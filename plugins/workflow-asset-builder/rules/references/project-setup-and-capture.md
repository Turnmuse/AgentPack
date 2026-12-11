---
title: 双入口建项与长对话经验抢救落盘协议
applies_to: ["从零建项目", "长对话经验沉淀", "上下文压缩审计"]
priority: must
updated: 2026-12-10
---

# Project Setup & Long-Chat Capture Protocol

Use this playbook when creating a new portable workflow project from scratch (**Mode A**) or rescuing/structuring hard-won rules from an ongoing long conversation (**Mode B**).

*(If the user already has an existing project with fixed folders and wants to diagnose why AI isn't following rules and retrofit it non-destructively, switch to [existing-project-audit.md](./existing-project-audit.md) instead!)*

---

## Mode A: Greenfield Project Setup (从零新建项目)

### Step 1: Boundary & Disk Pre-Flight
Read and apply [boundary-and-triage.md](./boundary-and-triage.md) first:
1. Check if the task fits automation or needs splitting (Signal A / Signal B).
2. Classify risk level (🟢 / 🟡 / 🔴).
3. Check the proposed storage location (especially Windows `C:` drive space & Desktop/iCloud traps).

### Step 2: Lightweight Guided Intake (Max 1–2 Short Rounds)
Ask only what is missing, using plain business language with concrete examples:
1. **Goal & Trigger**: What triggers this task (e.g., "every Friday when sales sheets arrive") and what does "done" look like?
2. **Inputs & Outputs**: What files/formats go in, roughly how big are they, and what output format is expected?
3. **Personal Judgment Rules**: What counts as "good / abnormal / needs attention"? (Mention this goes into `判断策略.md` so it stays reusable.)
4. **Usage Scope**: Solo use or shared with teammates? *(Default all project files to Simplified Chinese; only create English docs like `README_EN.md` if the user explicitly requests English.)*

### Step 3: Present 《项目落盘蓝图》 & Wait for Approval
**Do NOT create files yet.** Audit every step against the code-ification checklist in [scriptification-and-runtime.md](./scriptification-and-runtime.md), then present a crisp Chinese blueprint covering:
- **Target path** (confirming safe drive/location)
- **Folder & file map** (semantic Chinese names — never arbitrary numeric prefixes; `scripts/` stays ASCII)
- **Division of labor (with explicit code-ification check)**: For every step, clearly mark `[建议代码化/本地脚本省Token]` vs. `[AI 结合判断策略研判]` vs. `[人工拍板卡点]`, briefly explaining *why* each scriptable step should become code so no deterministic business work is left un-coded
- **Whether any local runtime/script is needed** (only preview; actual installation still obeys [scriptification-and-runtime.md](./scriptification-and-runtime.md))

Wait for user confirmation ("可以，按这个建" or adjustments).

### Step 4: Scaffold Using `resources/` Templates (Industry-Standard Chinese Layout)
Load templates from `../resources/` and adapt them cleanly **in Simplified Chinese** to the user's specific workflow (keep `AGENTS.md` ≤ 300 lines and ≤ 20 hard rules; ensure every `docs/**/*.md` has YAML `frontmatter` with `title`, `applies_to`, `priority`, `updated` and clean `##` headings):
1. `AGENTS.md` ← `template-agents-entry.md`（已内置为工作区模板，空白目录执行 `--ap-init` 或 `agentpack init` 自动生成） *(常驻入口：结构地图 + 硬规则 + 必读清单 + 智能 Git 守则)*
2. `llms.txt` ← `template-llms.txt`（已内置为工作区模板，空白目录执行 `--ap-init` 或 `agentpack init` 自动生成） *(全局文件索引：`路径｜一句话说明｜何时读`)*
3. `README.md` ← `template-readme-zh.md`（已内置为工作区模板，空白目录执行 `--ap-init` 或 `agentpack init` 自动生成） *(only add `README_EN.md` from `template-readme-en.md` if the user explicitly requested English)*
4. `docs/INDEX.md` ← `template-docs-index.md`（已内置为工作区模板，空白目录执行 `--ap-init` 或 `agentpack init` 自动生成）
5. `docs/rules/判断策略.md` ← `template-judgment-rules.md`（已内置为工作区模板，空白目录执行 `--ap-init` 或 `agentpack init` 自动生成） *(priority: must; authoritative when rules conflict)*
6. `docs/guides/业务执行手册.md` ← `template-business-spec.md`（已内置为工作区模板，空白目录执行 `--ap-init` 或 `agentpack init` 自动生成） *(priority: must)*
7. `docs/decisions/` *(create folder; add an ADR record whenever a non-obvious design/tool decision is made)*
8. `.agents/memory.md` ← `template-memory.md`（已内置为工作区模板，空白目录执行 `--ap-init` 或 `agentpack init` 自动生成） *(长期记忆：用户偏好、历史踩坑、被否决方案与已废弃规则)*
9. `.gitignore` ← `template-gitignore.txt`（已内置为工作区模板，空白目录执行 `--ap-init` 或 `agentpack init` 自动生成）
10. `scripts/git_guard.py` ← `template-git-guard.py`（已内置为工作区模板，空白目录执行 `--ap-init` 或 `agentpack init` 自动生成） *(zero-dependency proactive Git check helper; stays silent until Git is initialized)*
11. `scripts/check_project.py` ← `template-check-project.py`（已内置为工作区模板，空白目录执行 `--ap-init` 或 `agentpack init` 自动生成） *(zero-dependency automated rule/index/frontmatter validator so violations fail loudly)*
12. Create folders: `scripts/`, `样本参考/`, `工作区/待处理/.gitkeep`, `工作区/输出结果/.gitkeep`.

*Path & language hygiene note*: Keep `scripts/` and `.venv/` folder/filenames strictly ASCII (`process_sales.py`) so Python/Windows tooling never fails on non-ASCII paths, while writing all docstrings, comments, progress logs, and documentation inside the project in Simplified Chinese.

### Step 5: Initial Local Checkpoint & Quick Tour
1. Check if `git` is available locally. If yes, initialize a local repo (`git init`) and create the first local snapshot (`首次存档：初始化项目结构与业务规范`) following [team-git-translator.md](./team-git-translator.md) — **no remote account required**. If `git` is not installed, do not block setup; note that local snapshots can be enabled later if desired.
2. Give the user a quick tour:
   - Put raw files in `工作区/待处理/`
   - Check results in `工作区/输出结果/`
   - Open `README.md` anytime for copy-pasteable AI prompts and the "safe to delete vs. do not delete" table.
   - Let them know the project already has built-in smart Git sync rules (`AGENTS.md` + `scripts/git_guard.py`): once linked to a cloud repo (like Gitee/GitHub), any AI opening the project will automatically check for updates, pre-check conflicts before pulling, and gently remind them to save/sync uncommitted edits.

---

## Mode B: Retroactive Capture from Existing / Long Conversations (已有对话经验抢救落盘)

**Critical Reality Check**: When invoked inside an existing or long conversation, AI context windows often compress, summarize, or drop earlier turns. Early formatting rules, exception handling, or nuanced user corrections may be incomplete or missing. **Never** pretend to remember everything and write directly to disk.

### Step 1: Context Compression Check & Workspace Audit
1. Evaluate whether the current conversation history appears compressed, summarized, or missing earlier turns/details.
2. Scan all currently visible conversation turns for:
   - Business goals, input/output formats, and operational steps;
   - **Strategies & judgment criteria (对话中的核心策略)** — preferences, quality standards, thresholds, exception fallbacks, rejected approaches, and lessons learned;
   - Steps that should be scriptified (`scripts/`) per [scriptification-and-runtime.md](./scriptification-and-runtime.md).
3. Inspect the current workspace directory (if any scripts, sample outputs, or notes already exist on disk) so disk reality supplements compressed chat memory.
4. Explicitly classify every recovered detail into:
   - **已确认 (Confirmed)**: directly observed in visible chat or on-disk files.
   - **疑似压缩遗漏 / 模糊项 (Suspected Gap / Ambiguous)**: places where rules appear to jump, reference earlier unspecified formats, or look truncated by context compression.

### Step 2: Compression Warning + 《落盘方案与策略确认单》 (Strict Pre-Write Gate)
**STOP before creating or writing ANY project files.** First align on the plan and strategies with the user:

1. **⚠️ 对话压缩与后续调优提醒（如检测到或疑似发生上下文压缩，必须前置说明）**：
   - Explicitly remind the user in plain language: *“由于我们这段对话已经较长/可能发生了上下文压缩，早期细节不够充分，现在直接整理落盘的项目会是一个**高起点初版**，后续你实际跑业务时，大概率还需要根据真实效果继续微调和‘二次培训’（把遗漏的规矩或新踩的坑补进 `判断策略.md` 和 `业务说明书.md`）。”*
2. **落盘整体方案（先定方案再动手）**：
   - **核心目标、适用边界与风险红绿灯**
   - **建议落盘位置与中文项目结构**（执行 [boundary-and-triage.md](./boundary-and-triage.md) 的 Windows C 盘/磁盘检查）
   - **操作步骤与代码化分工**：对照 [scriptification-and-runtime.md](./scriptification-and-runtime.md) 逐项标注 `[建议代码化/本地脚本省Token]` / `[AI 结合判断策略研判]` / `[需人工拍板]`，确保可代码化的业务不遗漏
3. **重点梳理：从对话中提炼出的核心策略与判断标准（请用户逐条核对）**：
   - Explicitly list every judgment rule, preference, threshold, output style requirement, exception handling rule, and pitfall recovered from the chat (proposed content for `判断策略.md` & `业务说明书.md`) so the user can judge whether it accurately reflects their real intent.
4. **⚠️ 疑似遗漏或需补充确认的问题**：
   - List concrete questions for the user to verify or fill back in (e.g., *“前面提到要过滤异常订单，但具体金额阈值在上下文里看不到了，这次先定多少？”*).
5. **明确等待用户拍板**：
   - Ask the user to confirm whether the **plan** and **extracted strategies** are accurate (`“请帮我核对一下上面的落盘方案和提炼出来的策略有没有偏差或遗漏，确认无误后我再正式创建文件。”`). Do **NOT** write to disk until the user confirms.

### Step 3: Refine, Scaffold & Hand Off
1. Incorporate the user's corrections and missing details.
2. Scaffold (or safely update) the standard **Chinese** project files from `resources/` (`AGENTS.md`, `llms.txt`, `docs/INDEX.md`, `docs/rules/判断策略.md`, `docs/guides/业务执行手册.md`, `.agents/memory.md`, `README.md`, `.gitignore`, and `scripts/git_guard.py` from `template-git-guard.py`（已内置为工作区模板，空白目录执行 `--ap-init` 或 `agentpack init` 自动生成）). If capturing into an *already-existing* project with fixed folders, follow the non-destructive rules in [existing-project-audit.md](./existing-project-audit.md).
3. If repetitive/deterministic steps were identified and user approves, hand off script extraction and `.venv/` setup to [scriptification-and-runtime.md](./scriptification-and-runtime.md).
4. Run change verification ([inspection-and-maintenance.md](./inspection-and-maintenance.md)) and create the initial local Git checkpoint.
