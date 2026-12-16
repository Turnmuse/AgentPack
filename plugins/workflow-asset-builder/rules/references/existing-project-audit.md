---
title: 已有老项目 8 维体检与非破坏性整改协议
applies_to: ["老项目优化", "AI不按规则执行", "规范补全", "RAG判断"]
priority: must
updated: 2026-12-12
---

# Existing Project Audit, Context Architecture & Non-Destructive Retrofit Protocol

Use this playbook when the user already has one or more existing AI/Agent projects that suffer from **"AI 不按规则执行 / 经常漏读规范 / 上下文越聊越忘 / 规范散乱"** and wants to diagnose, fill gaps, and optimize them cleanly.

---

## Core Architectural Principle (约束靠注入，导航靠索引，海量资料才上真 RAG)

Before diagnosing or adding tooling, apply this 3-tier classification:

| Content Type | Mechanism | Why |
| :--- | :--- | :--- |
| **硬性规范、禁令、常用命令入口** | **常驻注入**（根目录 `AGENTS.md` / `CLAUDE.md`，总长 ≤ 300 行，硬规则 ≤ 20 条） | 每次启动必读，绝不能靠语义相似度“碰巧命中” |
| **目录结构与文档清单** | **索引导航**（根目录 `llms.txt` + 目录 `INDEX.md` + Markdown `frontmatter`） | 用一句话和 `priority: must` / `applies_to` 精准判断是否打开，比向量检索更准更省 Token |
| **大体量、低命中率资料**（历史档案、外部大文档、庞大代码库） | **真 RAG**（中文必须混合检索：BM25 + jieba 分词 + 向量 + Rerank） | 只有大规模语义召回场景才值得引入检索基础设施 |

**Golden Rule**: Most "AI ignores my rules" failures are **NOT** retrieval failures — they happen because **the Agent never knew the rule file existed, or the entry file was too bloated, or old/new rules conflicted silently**.

---

## Hard Rule for Existing Projects: Non-Destructive Retrofit (尊重老项目既有路径)

When optimizing an **existing** project:
1. **DO NOT forcibly rename or move existing fixed folders/subpaths** (e.g., if the project already uses `参考资料/`, `文案工作区/`, `规范/`, or `src/`, keep them where they are so existing scripts, links, and user habits never break!).
2. **Do NOT force strict `docs/rules/` renaming on old projects** unless the user explicitly asks for a full directory reorganization.
3. Instead, **overlay the missing control layers in place**:
   - **In standalone bare folders**: Root `AGENTS.md` (pointing directly to actual paths), root `llms.txt`, non-destructive YAML `frontmatter`, optional `INDEX.md`, `.agents/memory.md`, and lightweight `scripts/` checks.
   - **Inside an AgentPack managed workspace** (has `<!-- AGENTPACK:MANAGED:START -->` or `.agents/AGENTS.md`): **NEVER modify `AGENTPACK:MANAGED` blocks** in `AGENTS.md` / `CLAUDE.md` / `.agents/AGENTS.md` (append outside markers only if needed); register all existing project files into `.agents/llms.txt` and `.agents/docs/INDEX.md` (never create duplicate root `llms.txt`); keep `.agents/workspace.json` `customDir` synced to the user's personal customization zone without forcing multi-level subfolders.

---

## Step 1: 8-Dimension Read-Only Diagnosis (老项目 8 维体检)

Scan the existing project (read-only first!) and inspect each dimension:

1. **常驻入口体检 (`AGENTS.md` / `CLAUDE.md`)**
   - Does a root `AGENTS.md` exist?
   - Is it concise (`<= 300` lines) and focused strictly on **3 things**: (a) 项目结构地图, (b) 核心硬规则清单 (`<= 20` 条), (c) 动手前必读文件清单 & 冲突优先级仲裁?
   - *Common bug*: Either missing completely, or stuffed with 800 lines of prose so the model ignores half of it.
2. **全局与目录索引体检 (`llms.txt` & `INDEX.md`)**
   - Can an Agent see every important rule/guide in one glance (`路径｜一句话说明｜何时读`) without guessing filenames?
   - *Common bug*: Rules scattered across 6–15 `.md` files; Agent reads one and misses the rest.
3. **Frontmatter 元数据与时效体检**
   - Do key Markdown rule/guide files carry YAML frontmatter (`title`, `applies_to`, `priority: must|should|reference`, `updated: YYYY-MM-DD`)?
   - *Common bug*: No `priority: must` or `applies_to` metadata, so Agent cannot deterministically filter what must be read for the current task.
4. **文档结构与分块体检 (`##` 标题结构)**
   - Are long documents structured with clean `##` section headings (so reading/chunking preserves section context), with hard rules separated from background prose?
5. **长期记忆与废弃规则体检 (`.agents/memory.md`)**
   - Is there a dedicated `.agents/memory.md` recording: 历史踩坑、用户偏好、被否决过的方案、**以及“哪条旧规则已废弃及原因”**?
   - *Common bug*: Old rules still linger in notes or chat, causing AI to keep executing obsolete conventions.
6. **决策背景体检（为什么这么定）**
   - Are non-obvious design/business decisions documented with their *rationale* (ADR / 决策记录), so future Agents don't "helpfully" undo them?
7. **自动校验与代码化体检（让不合规直接报错）**
   - Are deterministic repetitive tasks still being done manually by LLM instead of `scripts/` (see [scriptification-and-runtime.md](./scriptification-and-runtime.md))?
   - For rules that AI repeatedly violates (naming format, required sections, forbidden words, schema checks), is there a lightweight validation script / pre-commit check that throws an explicit error? *(When an Agent sees an error message, it automatically re-reads the rule — far more reliable than adding more prompt emphasis.)*
8. **安全防线与 Git 协同体检**
   - Does `.gitignore` shield `.venv/`, secrets, and large operational data?
   - Is `scripts/git_guard.py` present (when Git is used) and does `README.md` clearly explain safe-to-delete vs. do-not-delete folders?
   - **Anti-Overengineering Check**: Did someone prematurely build a heavy vector RAG for `< 200` files? If so, recommend replacing rule lookup with `AGENTS.md` + `llms.txt` + frontmatter grep.

---

## Step 2: Present 《老项目体检报告与非破坏性补全方案》 (Strict Confirmation Gate)

**STOP before editing any file.** Present a crisp Chinese report:
1. **核心病灶诊断**：按严重度列出“为什么 AI 在这个项目里容易不按规矩执行”（对应上述 8 项中的缺失项）。
2. **严格保留不动的既有结构**：明确向用户承诺哪些现有文件夹与路径保持原样不动。
3. **分步补全优化清单**（标明 `[必补]` / `[建议]` / `[按需]`）：
   - `[必补]` 补齐常驻入口与索引（裸项目建根目录 `AGENTS.md` 与 `llms.txt`；AgentPack 托管项目严禁改受管区块，统一将既有文件登记进 `.agents/llms.txt` 并同步 `.agents/workspace.json`）
   - `[必补]` 为现有核心规范/手册 `.md` 无损补充 YAML `frontmatter`（含 `priority` / `applies_to` / `updated`）
   - `[必补]` 建立 `.agents/memory.md`（沉淀已有踩坑、偏好与废弃规则）
   - `[建议]` 在文档较多的既有目录下补充 `INDEX.md`
   - `[建议]` 部署通用规范自动体检脚本 `scripts/check_project.py`（从 `template-check-project.py`（已内置为工作区模板，按需通过 `--ap-init` 或 `agentpack init` 幂等补齐） 复制），并按需为 AI 反复违规的业务硬指标追加校验逻辑
   - `[按需]` 补充 `scripts/git_guard.py`、`.gitignore` 隐私防线或更新 `README.md`

Wait for the user to approve (or pick which items to apply).

---

## Step 3: Execute Retrofit & Verify

1. If Git is enabled, confirm the working tree is clean (or offer to save a pre-retrofit checkpoint first so rollback is effortless!).
2. Apply only the approved additions/edits — never silently delete existing business rules.
3. Verify all paths referenced in `AGENTS.md`, `llms.txt`, and `INDEX.md` actually exist on disk.
4. Follow [inspection-and-maintenance.md](./inspection-and-maintenance.md): output a plain-language change summary and guide the user to inspect red-green Diff before saving a checkpoint.

---

## Appendix: When Is Real Vector/Hybrid RAG Actually Worth Building?

**Do NOT build vector RAG** for projects with a few dozen rule/workflow docs — it lowers precision on exact rule keywords ("禁止", "必须", exact field names) while adding maintenance overhead.

Only recommend introducing real RAG when **at least 2 of these 3 conditions** hold:
1. Document volume exceeds **200 files** or **500,000 Chinese characters (50 万字)**;
2. Knowledge content changes frequently across many files;
3. Tasks regularly require cross-document synthesis over large reference archives.

When those thresholds ARE met, follow 4 professional design rules:
1. **Chinese Hybrid Retrieval**: Combine **BM25 (with `jieba` Chinese tokenization)** + **dense vector search** + **rerank** (never vector-only for Chinese specs).
2. **Heading-Aware Chunking**: Split by `##` headings and prepend a **context header** (`文件标题 > 所属章节`) to every chunk so retrieved snippets never lose their scope.
3. **Scoped Retrieval Entrypoints**: Create task-scoped retrieval filters (e.g., query only relevant rule/ADR subsets by `applies_to` / folder) rather than one giant catch-all bucket.
4. **Lightweight Tool-Driven Access**: Prefer a local embedded store (**LanceDB** / **Chroma**) or an **MCP document-search tool** that the Agent queries on demand, rather than passively stuffing huge retrieval dumps into context.
