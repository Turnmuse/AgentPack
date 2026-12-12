#!/usr/bin/env python3
"""
项目智能 Git 协同巡检小助手（零外部依赖，仅使用 Python 标准库）

用途：
1. 自动检测当前项目是否已初始化 Git 仓库；如果没有 `.git`，静默返回，绝不打扰用户。
2. 结合当前本地时间段（上午 07:00–12:00 / 傍晚 17:00–23:00 / 其他时段），
   用轻量代码检查本地未提交改动、未推送存档，以及云端是否有同事或另一台电脑的新提交。
3. 在发现云端更新时，自动执行合并前冲突预检（`git merge-tree` + 文件重叠检查），
   输出结构化 JSON 给 AI Agent，辅助 AI 用大白话向用户发出及时、克制、不刷屏的提醒。

常用调用方式：
- 常规巡检（带同日同时段防打扰记录）：python3 scripts/git_guard.py
- 强制巡检（忽略防打扰记录，立即检查）：python3 scripts/git_guard.py --force
- 标记某时段已提醒（避免同一时段反复刷屏）：python3 scripts/git_guard.py --mark-reminded morning
"""

from __future__ import annotations

import argparse
import datetime
import json
import os
import subprocess
import sys
from pathlib import Path
from typing import Any


PROJECT_ROOT = Path(__file__).resolve().parent.parent
STATE_FILE = PROJECT_ROOT / ".git" / "git_guard_state.json"


def run_git(args: list[str], timeout: int = 5) -> tuple[int, str, str]:
    """在项目根目录安全执行只读/轻量 Git 命令，严禁弹出交互密码框。"""
    env = os.environ.copy()
    env["GIT_TERMINAL_PROMPT"] = "0"
    try:
        proc = subprocess.run(
            ["git", *args],
            cwd=str(PROJECT_ROOT),
            env=env,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            timeout=timeout,
        )
        return proc.returncode, proc.stdout.strip(), proc.stderr.strip()
    except FileNotFoundError:
        return 127, "", "系统未安装 git"
    except subprocess.TimeoutExpired:
        return 124, "", f"执行超时（超过 {timeout} 秒）"


def get_time_window(now: datetime.datetime) -> str:
    """根据当前本地小时判断隐性时间窗口（供策略调度，不用于生硬措辞）。"""
    hour = now.hour
    if 7 <= hour < 12:
        return "morning"
    if 17 <= hour < 23:
        return "evening"
    return "regular"


def load_state() -> dict[str, Any]:
    if not STATE_FILE.exists():
        return {}
    try:
        return json.loads(STATE_FILE.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError):
        return {}


def save_state(state: dict[str, Any]) -> None:
    try:
        STATE_FILE.write_text(
            json.dumps(state, ensure_ascii=False, indent=2),
            encoding="utf-8",
        )
    except OSError:
        pass


def parse_dirty_files(porcelain_output: str) -> dict[str, list[str]]:
    """将 git status --porcelain 结果归类为 修改(M) / 新增(U) / 删除(D)。"""
    modified: list[str] = []
    untracked: list[str] = []
    deleted: list[str] = []

    for line in porcelain_output.splitlines():
        if not line or len(line) < 4:
            continue
        code = line[:2]
        path = line[3:].strip()
        if code == "??":
            untracked.append(path)
        elif "D" in code:
            deleted.append(path)
        else:
            modified.append(path)

    return {
        "modified": modified,
        "untracked": untracked,
        "deleted": deleted,
        "all": modified + untracked + deleted,
    }


def check_pre_merge_conflict(
    upstream_ref: str,
    local_dirty_paths: list[str],
    incoming_files: list[str],
) -> tuple[bool, list[str]]:
    """合并前冲突预检：结合工作区重叠文件检查与 git merge-tree 干跑。"""
    overlap = sorted(set(local_dirty_paths) & set(incoming_files))
    conflict_files = list(overlap)
    potential_conflict = bool(overlap)

    # Git 2.38+ 支持无副作用的 merge-tree --write-tree 预检
    code, out, _ = run_git(["merge-tree", "--write-tree", "HEAD", upstream_ref], timeout=5)
    if code == 1:
        potential_conflict = True
        for line in out.splitlines():
            if "CONFLICT" in line:
                conflict_files.append(line.strip())

    # 去重保序
    deduped = list(dict.fromkeys(conflict_files))
    return potential_conflict, deduped


def main() -> int:
    parser = argparse.ArgumentParser(description="项目智能 Git 协同巡检小助手")
    parser.add_argument("--force", action="store_true", help="忽略同时段防打扰记录，强制检查")
    parser.add_argument(
        "--mark-reminded",
        choices=["morning", "evening", "regular"],
        help="记录今天该时段已完成提醒，避免重复刷屏",
    )
    parser.add_argument("--timeout", type=int, default=5, help="远端 fetch 超时秒数（默认 5 秒）")
    args = parser.parse_args()

    git_dir = PROJECT_ROOT / ".git"
    if not git_dir.exists():
        print(json.dumps({"has_git": False, "recommended_action": "silent"}, ensure_ascii=False, indent=2))
        return 0

    now = datetime.datetime.now()
    today = now.strftime("%Y-%m-%d")
    time_window = get_time_window(now)

    if args.mark_reminded:
        state = load_state()
        reminded = state.get(today, [])
        if args.mark_reminded not in reminded:
            reminded.append(args.mark_reminded)
        save_state({today: reminded})
        print(json.dumps({"marked": True, "date": today, "window": args.mark_reminded}, ensure_ascii=False))
        return 0

    state = load_state()
    already_reminded = (not args.force) and (time_window in state.get(today, []))

    _, branch, _ = run_git(["rev-parse", "--abbrev-ref", "HEAD"])
    _, porcelain, _ = run_git(["status", "--porcelain"])
    dirty = parse_dirty_files(porcelain)

    # 检查是否配置了远端上游分支
    up_code, upstream_ref, _ = run_git(["rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"])
    has_upstream = up_code == 0 and bool(upstream_ref)

    fetch_status = "no_remote"
    ahead = 0
    behind = 0
    incoming_commits: list[dict[str, str]] = []
    incoming_files: list[str] = []
    potential_conflict = False
    conflict_details: list[str] = []

    if has_upstream:
        f_code, _, f_err = run_git(["fetch", "--quiet"], timeout=args.timeout)
        if f_code == 0:
            fetch_status = "ok"
        else:
            fetch_status = f"offline_or_error: {f_err or '无法连接远端仓库'}"

        c_code, counts, _ = run_git(["rev-list", "--left-right", "--count", f"HEAD...{upstream_ref}"])
        if c_code == 0 and counts:
            parts = counts.split()
            if len(parts) == 2 and parts[0].isdigit() and parts[1].isdigit():
                ahead, behind = int(parts[0]), int(parts[1])

        if behind > 0:
            l_code, log_out, _ = run_git(
                ["log", f"HEAD..{upstream_ref}", "--pretty=format:%h|%an|%ar|%s", "-n", "10"]
            )
            if l_code == 0 and log_out:
                for row in log_out.splitlines():
                    cols = row.split("|", 3)
                    if len(cols) == 4:
                        incoming_commits.append(
                            {
                                "hash": cols[0],
                                "author": cols[1],
                                "when": cols[2],
                                "subject": cols[3],
                            }
                        )

            d_code, diff_names, _ = run_git(["diff", "--name-only", f"HEAD..{upstream_ref}"])
            if d_code == 0 and diff_names:
                incoming_files = [p.strip() for p in diff_names.splitlines() if p.strip()]

            potential_conflict, conflict_details = check_pre_merge_conflict(
                upstream_ref, dirty["all"], incoming_files
            )

    # 根据时段与状态给出推荐动作
    has_local_unsynced = bool(dirty["all"]) or ahead > 0
    recommended_action = "silent"
    hints: list[str] = []

    if not already_reminded:
        need_pull_notice = behind > 0
        need_push_notice = has_local_unsynced and (time_window == "evening" or args.force)

        if need_pull_notice and need_push_notice:
            recommended_action = "prompt_both"
        elif need_pull_notice:
            recommended_action = "prompt_pull_briefing"
        elif need_push_notice:
            recommended_action = "prompt_commit_push"

    if behind > 0:
        conflict_note = "检测到可能存在冲突，请先对比再合并" if potential_conflict else "预检无冲突，可安全拉取"
        hints.append(f"云端有 {behind} 条新提交（涉及 {len(incoming_files)} 个文件；{conflict_note}）")
    if dirty["all"]:
        hints.append(
            f"本地有 {len(dirty['all'])} 项未存档改动"
            f"（修改 {len(dirty['modified'])} / 新增 {len(dirty['untracked'])} / 删除 {len(dirty['deleted'])}）"
        )
    if ahead > 0:
        hints.append(f"本地有 {ahead} 条已存档但尚未传到云端的提交")

    result = {
        "has_git": True,
        "checked_at": now.strftime("%Y-%m-%d %H:%M:%S"),
        "time_window": time_window,
        "already_reminded_this_window": already_reminded,
        "branch": branch or "main",
        "has_upstream": has_upstream,
        "upstream": upstream_ref if has_upstream else None,
        "fetch_status": fetch_status,
        "dirty_files": dirty,
        "ahead": ahead,
        "behind": behind,
        "incoming_commits": incoming_commits,
        "incoming_files": incoming_files,
        "potential_conflict": potential_conflict,
        "conflict_details": conflict_details,
        "recommended_action": recommended_action,
        "summary_hint": "；".join(hints) if hints else "本地与云端已保持干净同步。",
    }
    print(json.dumps(result, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())
