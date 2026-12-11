---
title: 零 Git 黑话协同、智能巡检与单文件恢复协议
applies_to: ["本地存档", "跨设备同步", "团队协作", "冲突调解", "单文件恢复"]
priority: must
updated: 2026-12-10
---

# Plain-Language Solo Checkpoints, Proactive Git Guard & Team Git Translator

**Golden Rule**: Users should **NEVER** be forced to manually wrestle with low-level Git commands (`git pull`, `rebase`, `stash`, `HEAD`, `checkout`, `restore`) or raw `<<<<<<<` conflict markers unless they choose to. You act as the reliable Git operator underneath and clear status translator on top — and every project built by this Skill embeds these rules directly into `AGENTS.md` + `scripts/git_guard.py` so the workspace gets timely, automatic protection every day.

---

## Tier 0: 智能主动巡检与分时段提醒机制（内置于目标项目 `scripts/git_guard.py`）

Projects created by this Skill include a zero-dependency script `scripts/git_guard.py` (copied from `template-git-guard.py`（已内置为工作区模板，空白目录执行 `--ap-init` 或 `agentpack init` 自动生成）).

1. **Pre-Condition Check (Silent When No Git)**:
   - At the start of a new conversation inside a workflow project, run `python3 scripts/git_guard.py` silently in the background.
   - If `"has_git": false`, **stay completely silent** and proceed directly with the user's task.
2. **Morning / New Session Remote Update Check (`07:00–12:00` or whenever `behind > 0`)**:
   - When `"behind" > 0`, give a concise plain-language briefing: who committed what, which rules or scripts changed, and the **pre-merge conflict check result** (`potential_conflict`).
   - Ask the user whether to pull and merge now — **never pull/overwrite silently without confirmation**.
   - If `potential_conflict` is `true`, transition immediately to **Workflow 4 (Conflict Mediation)** before merging.
3. **Late-Afternoon / Evening Gentle Sync Reminder (`17:00–22:59` or after major edits)**:
   - When `dirty_files.all` is non-empty or `ahead > 0`, gently remind the user which files have unsaved/unpushed edits and offer to run a quick privacy/large-file check and sync them to the cloud.
   - **Natural Tone Rule**: **Never** use stiff robotic phrases like *"检测到现在是上班/下班时间"*. Phrase it naturally (e.g., *"顺便提醒一下，今天本地改了《业务说明书.md》等 2 份文件还没传到云端，需要我现在帮你检查并存个档吗？"*).
4. **Anti-Spam Deduplication**:
   - After reminding once in the current time window (or if the user says "先不用"), run `python3 scripts/git_guard.py --mark-reminded <morning|evening|regular>` so the user is not nagged repeatedly in the same window.

---

## Tier A: Solo Local Checkpoints, Cross-Device Sync & Single-File Recovery

Even a solo user needs "save points" and seamless sync between office and home computers.

1. **Beginner Zero-Threshold Onboarding (装 Git + 选免费云端仓库)**:
   - Check `git --version`. If Git is missing, offer to guide installation cleanly.
   - If the user wants cross-device sync (company ↔ home) or team sharing, explain that free cloud hosts (**Gitee 码云** for smooth domestic access, or **GitHub**) work out of the box, and walk them through linking the remote.
   - **Mandatory Pre-Push Rule**: Ensure `.gitignore` (from `../resources/template-gitignore.txt`) is in place **BEFORE** `git init` / first commit so large media, `.venv/`, `.env`, and `工作区/` real data are never uploaded!
   - Configure `--local` `user.name` / `user.email` if unset globally so commits never fail with *"Author identity unknown"*.
2. **Personal Cross-Device Sync ("开工前先拉、收工后就传")**:
   - Before leaving one computer: `"帮我把今天的改动存个档，传到云端"` → run pre-share safety scan → commit with clear Chinese message → push.
   - Switching to another computer: `"把云端最新的拉下来"` → check local dirty state + pre-merge conflicts → pull cleanly.
3. **Save a Checkpoint ("存个档")**:
   - Run pre-commit privacy/size scan (never commit `.env`, huge binaries, or `工作区/` real data).
   - Stage changes and commit with a clear Chinese business message (e.g., `优化判断策略：增加异常订单过滤阈值`).
4. **Single-File Precision Recovery by Commit ID (只恢复单个文件，不动其他文件)**:
   - *Trigger*: User copies a commit ID from VS Code's「图表」panel (e.g., `b92f484`) and says: `"这次 b92f484 提交，帮我把它里面的 业务说明书.md 恢复下，其他文件别动。"`
   - *Action*:
     1. Verify the commit ID and file path exist (`git show --stat <commit_id> -- <file>`).
     2. Run `git restore --source=<commit_id> -- <file>` (or `git checkout <commit_id> -- <file>` on older Git).
     3. Confirm that **only** the target file changed (`git status --short`), guide the user to check the red-green Diff, and ask whether to save a new checkpoint.
5. **Full Rollback ("退回上一版")**:
   - Inspect `git status` first; if unsaved edits exist, ask whether to back them up before reverting.
   - Show the last 3–5 checkpoints in plain language (date + what changed) and confirm which version to restore.

---

## Tier B: Team Collaboration (5 High-Frequency Workflows)

### Workflow 1: 每日开工同步 + 变更简报 (Daily Sync & Plain-Language Briefing)
*Trigger*: Proactive `git_guard.py` morning check, or user asks `"帮我看看云端有没有更新，有就拉下来，用大白话告诉我谁改了哪条规矩"`
1. **Dirty Working Tree & Pre-Merge Conflict Protection (Mandatory First Step)**:
   - Run `python3 scripts/git_guard.py --force` (or `git status --porcelain` + `git fetch` + conflict check) **before** pulling.
   - If local uncommitted edits exist in rules/scripts, **do NOT blindly run `git pull`**. Tell the user what they edited locally and ask:
     - Option A: Save local edits as a checkpoint first, then sync with the team.
     - Option B: Temporarily tuck local edits aside (`git stash`), pull team updates, then restore local edits (handling any overlap via Workflow 4).
2. **Fetch & Inspect Delta**:
   - Inspect incoming commits/diffs (`git log HEAD..@{u}` and `git diff --stat HEAD..@{u}`) and verify `potential_conflict` before merging.
3. **Output Plain-Language Briefing**:
   - Who updated what, when.
   - Which business rules (`业务说明书.md` / `判断策略.md`) or scripts (`scripts/`) changed.
   - **What the user needs to watch out for today** (e.g., *"小王把异常金额阈值从 500 改成了 300，今天跑表时结果会更严格"*).

---

### Workflow 2: 分享自己的优化 (Pre-Share Safety Scan + Push)
*Trigger*: `"把我刚改好的规则上传给团队"` / `"存个档，传到云端"`
1. **Pre-Push Safety Scan (Mandatory)**:
   - Check `git status` and staged diff for:
     - Secrets/credentials (`.env`, API keys, tokens, passwords),
     - Real customer/company data accidentally placed outside `工作区/`,
     - `.venv/` or oversized media/data files (`> 5 MB`),
     - Unintended large deletions in `业务说明书.md` / `判断策略.md`.
   - If anything risky appears, **STOP** and resolve with the user first.
2. **Preview & Confirm**:
   - Summarize in plain language what changes will be shared.
   - After user confirms, commit (with a clear business message) and push. If remote rejects because teammates pushed newer changes first, smoothly transition to **Workflow 1 + Workflow 4** — never run `git push --force`.

---

### Workflow 3: 管理者 / 老带新先查再合并闭环 (Review Before Merging)
*Trigger*: `"帮我看看他改了哪条规范、有没有动到原来的标准，先别合并，给我一个红绿对比"`
1. **Inspect Incoming Changes Without Merging Yet**:
   - Read the actual diff of rules, scripts, and `.gitignore` / dependencies from the teammate's branch/PR/commits.
2. **Deliver a 4-Point Plain-Language Audit Report + Red-Green Diff Guidance**:
   - **改动内容**：他具体改了哪些业务规矩或脚本？
   - **业务价值与破坏风险**：这些改动合理吗？有没有不小心删掉或冲突原有的核心标准？
   - **脚本安全与隐私体检**：有没有危险文件操作（删原件、改系统环境）、硬编码路径、泄露真实数据或密钥？
   - **审查建议**：明确给出 `建议合并` / `建议退回修改` / `需要当面确认` 及理由，并引导管理者在 VS Code 红绿对比中快速复核关键改动。
3. **Decision Gate**:
   - If approved (`"没问题，合并进主版本，同步到云端"`) → merge cleanly, update `README.md` if structure changed, push to cloud, and confirm completion.
   - If rejected (`"别合并，先退回原样，再帮我写段修改意见发给他"`) → keep main clean / revert any preview state back to original, and draft a polite, specific revision message the reviewer can copy-paste directly to the teammate.

---

### Workflow 4: 多人修改冲突调解员 (Conflict Mediation — Never Dictate Overwrites)
*Trigger*: Pre-merge check detects overlap, merge/pull reports a conflict, or user says `"好像提示冲突了"`
1. **STOP immediately**: Never silently run `--ours` / `--theirs` or overwrite either colleague's work.
2. **Inspect & Translate Both Sides**:
   - Read the conflicting files and clearly explain in plain language:
     - **为什么会冲突**：哪份文件、哪一段规则被两个人同时改了。
     - **A 的改法**：保留了什么 / 改成了什么意图。
     - **B 的改法**：保留了什么 / 改成了什么意图。
3. **Propose Business-Aligned Resolution**:
   - Combine with `业务说明书.md` goals and propose 1–3 clear choices (e.g., *"建议把两人的条件合并：既保留张三的新阈值，又保留李四加的空值保护"*).
4. **Apply After Approval & Verify Cleanliness**:
   - Apply the user's chosen resolution.
   - **Mandatory check**: Scan resolved files to verify zero leftover `<<<<<<<`, `=======`, or `>>>>>>>` conflict markers remain before completing the merge/checkpoint.

---

### Workflow 5: 无法访问 GitHub 时的团队协作适配 (Non-GitHub & No-Git Fallbacks)
Never assume the team uses or can reach GitHub:
- **Alternative Git hosts**: Work identically with **Gitee（码云）**, **公司内网 GitLab**, **Gitea**, or **局域网共享裸仓库**. If GitHub times out, inform the user clearly and ask if they use Gitee or an internal Git server.
- **Zero-Git-Server Fallback (WeChat / 网盘 / 共享文件夹交接)**:
  - If the team truly has no Git server at all, help the user package a clean shareable zip (strictly excluding `.venv/`, `.git/`, and `工作区/` real data!) and append a dated entry to `CHANGELOG.md` inside the project so teammates still know what changed and why.
