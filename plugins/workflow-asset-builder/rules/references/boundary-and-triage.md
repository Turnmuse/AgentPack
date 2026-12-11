---
title: 任务边界体检、大文件拦截与磁盘安全协议
applies_to: ["任务评估", "边界红绿灯", "大文件拦截", "Windows C盘检查"]
priority: must
updated: 2026-12-10
---

# Boundary Triage, Large-Input Interception & Disk Safety Protocol

Run the checks in this playbook **before** scaffolding a new workflow project, onboarding an oversized input, or creating local runtime environments (`.venv/`).

---

## 1. Task Feasibility & Decomposition Triage

Core mental model for explaining boundaries to beginners:
> **Treat the AI Agent as a fast, tireless intern who can still make mistakes.** Anything that runs on a computer with clear rules and safe retry can become a workflow asset; anything requiring unstated social nuance or carrying irreversible consequences needs human gating or exclusion.

### Two Mandatory Split Signals

Stop trying to automate the entire workflow at once whenever either signal appears:

1. **Signal A — Oversized / Unclear Scope**
   - *Symptom*: The user cannot explain the core flow in 3 plain sentences, or mixes 4+ unrelated daily chores together.
   - *Agent Action*: Help the user pick **one** highest-pain, self-contained sub-step to build and verify first, then expand modularly.
2. **Signal B — Cross-Person Waiting Loop**
   - *Symptom*: The workflow requires "I do Part 1 → send to colleague → wait days for colleague's reply → resume Part 2 automatically".
   - *Agent Action*: Explicitly cut the loop. Automate **only the user's own single-player segment** (generating a ready-to-send message or notification at the end is fine; waiting mid-workflow across people is not).

---

## 2. Risk Traffic Light (风险红绿灯判定)

Classify the proposed workflow (and each step inside it) before designing the project:

| Level | Criteria | Mandatory Agent Design Action |
| :--- | :--- | :--- |
| **🟢 Green (Safe Auto)** | Single-machine data/file work + clear deterministic or repeatable criteria + harmless to re-run (e.g., table merge, renaming, formatting, log summary) | Proceed directly; still keep raw inputs read-only (`工作区/待处理/`) and output to `工作区/输出结果/`. |
| **🟡 Yellow (Draft + Human Gate)** | Requires domain judgment or produces external-facing deliverables (e.g., weekly executive summary, competitor brief, customer reply, team announcement) | **Mandatory gate**: In `业务说明书.md`, mark an explicit `【人工拍板卡点】`. AI/scripts output a draft only — never auto-send or auto-publish. |
| **🔴 Red (Do Not Automate)** | 1. High-emotion interpersonal judgment (soothing angry VIPs, HR disputes)<br>2. Criteria change every single run with zero stable baseline<br>3. Irreversible consequences (deleting/overwriting core raw data, direct payments, signing/issuing formal legal contracts) | **Advise against full automation immediately.** Explain the concrete risk in plain language and offer a safe downgrade (e.g., AI prepares a background checklist or reference summary, human handles the action). |

---

## 3. Large-File & Huge-Dataset Interception Protocol

**Never** dump large files directly into LLM context — it burns user tokens/quota, triggers silent truncation, or hangs the client.

### Step 1: Lightweight Metadata Pre-Check (Before Reading Content)

Before reading user-supplied files, run a quick metadata check (file size in MB, line/row count via lightweight script/command, PDF page count, or media duration/count) without printing file contents.

### Step 2: Thresholds & Mandatory Stop

| Input Type | Interception Threshold | Main Risks if Ignored |
| :--- | :--- | :--- |
| Plain text / CSV / Excel / JSON | `> 2 MB` or `> 5,000 rows` | Silent truncation, missed rows, high token burn |
| PDF documents | `> 10 MB` or `> 50 pages` | Incomplete extraction, context overflow |
| Image batches | `> 20 files` or total `> 20 MB` | Slow vision calls, quota exhaustion |
| Video / Audio | `> 20 MB` or `> 5 minutes` | Upload failure, massive token cost, timeouts |

### Step 3: Standard Plain-Language Warning & 3-Option Menu

When any threshold is triggered, **STOP** direct reading and reply with:
1. **What was detected**: Exact file name, size / row count / page count / duration.
2. **Why it is blocked**: Explain in plain words that letting AI read it raw will burn large amounts of quota, run slowly, or silently skip the middle/end.
3. **Three clear choices**:
   - **Option A (Recommended)**: Let the Agent write a local preprocessing script in `scripts/` (compress, slice by page/chapter, aggregate statistics, or extract keyframes/transcript) so AI only reads the compact result.
   - **Option B**: User manually splits the file into smaller batches first.
   - **Option C**: User explicitly confirms they understand the token cost and insists on direct processing (only proceed if technically feasible and user explicitly says yes).

---

## 4. Disk & Storage Path Safety Check (Windows C-Drive Protection + macOS iCloud Check)

Run a read-only OS, target-path, and drive-space check **before**:
- creating a new workflow project folder,
- creating a `.venv/` virtual environment or installing tools like `uv` / FFmpeg / Playwright, or
- copying/generating large media or dataset outputs.

### How to Inspect (Read-Only)
- **Windows**: Check all mounted filesystem drives' free space and total size (e.g., PowerShell `Get-PSDrive -PSProvider FileSystem` or `wmic` / Python `shutil.disk_usage` across existing drive letters `C:`–`Z:`). Identify whether the proposed path resolves onto `C:\` (remember: Windows `Desktop`, `Documents`, and `Downloads` almost always live under `C:\Users\<name>\`!).
- **macOS / Linux**: Check `df -h` on the target mount point; on macOS, also check if the target path sits inside `~/Desktop`, `~/Documents`, or `~/Library/Mobile Documents` (iCloud Drive sync risk).

### Windows Decision Matrix (Strict Enforcement)

| Condition | Action Level | Required Agent Behavior |
| :--- | :--- | :--- |
| Target is on `C:\` **AND** `C:` free space is `< 20 GB` OR `< 10%` free **AND** another local drive (`D:`, `E:`, etc.) has ample space (`>= 30 GB` free) | **🛑 Tier 2: Hard Stop & Strong Warning** | **Immediately halt project creation / tool installation.** Show the exact remaining space on `C:` vs. `D:`/`E:`. Strongly warn that AI projects accumulate scripts, Python environments (hundreds of MB to several GB), and output files — continuing on a tight `C:` drive risks severe system slowdown, Windows Update failures, or disk-full crashes. Recommend a clean path on the spacious drive (e.g. `D:\AI_Projects\<project_name>\`). Do **not** write to `C:` unless the user explicitly acknowledges the risk and insists. |
| Target is on `C:\` **AND** `C:` has adequate space (`>= 30 GB` and `>= 15%` free) **AND** another drive (`D:`, `E:`, etc.) has ample space | **⚠️ Tier 1: Advisory Warning** | Gently remind the user that Windows `C:` is the system drive (and Desktop/Documents live on `C:`). Suggest placing long-term AI projects and Python environments on `D:` / `E:` to keep the system drive clean. Proceed only after the user picks `D:`/`E:` or confirms staying on `C:`. |
| Windows machine has **only `C:`** (single-drive laptop) | **ℹ️ Single-Drive Fallback** | **Never** tell the user to move to a non-existent `D:` drive. If `C:` has `< 15 GB` free, warn them to free disk space or plug in an external drive before installing runtimes or processing large media; otherwise recommend a clean dedicated folder like `C:\AI_Projects\<project_name>\` instead of scattering files on the Desktop. |

### macOS / Linux Checks
- If free disk space is `< 15 GB`, warn before installing Python runtimes, browser binaries, or processing large videos/datasets.
- On macOS, if the user selects `~/Desktop` or `~/Documents` and iCloud Drive sync is active, advise moving the project to `~/AI_Projects/<project_name>/` because cloud-syncing `.venv/` and `.git/` wastes cloud storage and frequently corrupts locks/symlinks.
