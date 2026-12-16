#!/usr/bin/env python3
"""
项目规范自动体检脚本（零外部依赖，仅使用 Python 标准库）

适配 AgentPack 两区分离布局（.agents/ AI 自治区 + source/ 或 custom/ 人工区），
同时向后兼容传统根目录布局：
1. 检查根目录 `AGENTS.md` 是否存在且保持精简（≤ 300 行）；
2. 检查 `.agents/llms.txt`（或根目录 `llms.txt`）双向一致性（零死链 + 无漏登记文档）；
3. 检查 `.agents/docs/`（或根目录 `docs/`）下的 `INDEX.md` 双向一致性与 YAML frontmatter；
4. 检查 `.agents/memory.md` 的 `updated` 字段是否精确到分钟（`YYYY-MM-DD HH:MM`）；
5. 扫描项目文本文件，确认不存在未清理的 Git 冲突残余标记；
6. 若存在 `.gitignore`（开发者项目），检查是否忽略了临时产物与敏感文件。

运行方式：
    python3 .agents/scripts/check_project.py
"""

from __future__ import annotations

import re
import sys
from pathlib import Path


def resolve_project_root() -> Path:
    here = Path(__file__).resolve()
    if here.parent.name == "scripts" and here.parent.parent.name == ".agents":
        return here.parent.parent.parent
    return here.parent.parent


PROJECT_ROOT = resolve_project_root()
SKIP_DIRS = {".git", ".venv", "venv", "node_modules", "__pycache__", "工作区", "custom", "workspace", "release", "dist", "bin", "cache", "logs"}
TEXT_SUFFIXES = {".md", ".txt", ".py", ".json", ".yaml", ".yml", ".toml"}
CONFLICT_PATTERNS = ("<" * 7, "=" * 7, ">" * 7)
REQUIRED_FM_KEYS = ("title:", "applies_to:", "priority:", "updated:")
DATETIME_MIN_RE = re.compile(r"^\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}(?::\d{2})?$")


def check_agents_md(errors: list[str], warnings: list[str]) -> None:
    agents = PROJECT_ROOT / "AGENTS.md"
    if not agents.exists():
        errors.append("缺少根目录 AGENTS.md（AI 常驻入口文件）。")
        return
    lines = agents.read_text(encoding="utf-8", errors="replace").splitlines()
    if len(lines) > 300:
        errors.append(
            f"AGENTS.md 当前共 {len(lines)} 行，超过 300 行上限！请把长篇细节下沉到 .agents/docs/，仅保留地图、硬规则与必读清单。"
        )
    elif len(lines) > 250:
        warnings.append(f"AGENTS.md 已达 {len(lines)} 行，接近 300 行建议上限，请注意保持精简。")


def check_llms_txt(errors: list[str], warnings: list[str]) -> None:
    llms = PROJECT_ROOT / ".agents" / "llms.txt"
    if not llms.exists():
        llms = PROJECT_ROOT / "llms.txt"
    if not llms.exists():
        warnings.append("未找到 .agents/llms.txt（建议补充全局文件索引，防止 AI 漏读规范）。")
        return
    llms_rel = llms.relative_to(PROJECT_ROOT).as_posix()
    registered: set[str] = set()
    for lineno, raw in enumerate(llms.read_text(encoding="utf-8", errors="replace").splitlines(), 1):
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        sep = "｜" if "｜" in line else ("|" if "|" in line else None)
        if not sep:
            continue
        rel_path = line.split(sep, 1)[0].strip().strip("`")
        if not rel_path or rel_path.startswith(("http://", "https://")):
            continue
        registered.add(Path(rel_path).as_posix())
        target = (PROJECT_ROOT / rel_path).resolve()
        if not target.exists():
            errors.append(f"{llms_rel} 第 {lineno} 行指向的路径不存在：{rel_path}")

    docs_dir = PROJECT_ROOT / ".agents" / "docs"
    if not docs_dir.exists():
        docs_dir = PROJECT_ROOT / "docs"
    if docs_dir.exists():
        for md_file in sorted(docs_dir.rglob("*.md")):
            rel = md_file.relative_to(PROJECT_ROOT).as_posix()
            if rel not in registered:
                warnings.append(f"{llms_rel} 漏登记文档：{rel}")


def check_docs_dir(errors: list[str], warnings: list[str]) -> None:
    docs_dir = PROJECT_ROOT / ".agents" / "docs"
    if not docs_dir.exists():
        docs_dir = PROJECT_ROOT / "docs"
    if not docs_dir.exists():
        return

    docs_rel = docs_dir.relative_to(PROJECT_ROOT).as_posix()
    index_md = docs_dir / "INDEX.md"
    linked: set[str] = set()
    if not index_md.exists():
        errors.append(f"存在 {docs_rel}/ 目录，但缺少 {docs_rel}/INDEX.md 文档总索引。")
    else:
        text = index_md.read_text(encoding="utf-8", errors="replace")
        cleaned = re.sub(r"```.*?```", "", text, flags=re.DOTALL)
        for target in re.findall(r"\[[^\]]+\]\(([^)]+)\)", cleaned):
            if target.startswith(("http://", "https://", "mailto:", "#")):
                continue
            target_path = target.split("#", 1)[0]
            resolved = (index_md.parent / target_path).resolve()
            if not resolved.exists():
                errors.append(f"{docs_rel}/INDEX.md 存在无效相对链接：{target}")
            else:
                try:
                    linked.add(resolved.relative_to(docs_dir.resolve()).as_posix())
                except ValueError:
                    pass

    for md_file in sorted(docs_dir.rglob("*.md")):
        content = md_file.read_text(encoding="utf-8", errors="replace")
        fm_match = re.match(r"^---\n(.*?)\n---\n", content, re.DOTALL)
        rel = md_file.relative_to(PROJECT_ROOT).as_posix()
        if not fm_match:
            errors.append(f"{rel} 缺少 YAML frontmatter（需包含 title / applies_to / priority / updated）。")
        else:
            fm_body = fm_match.group(1)
            missing = [k.rstrip(":") for k in REQUIRED_FM_KEYS if k not in fm_body]
            if missing:
                errors.append(f"{rel} 的 frontmatter 缺少必填字段：{', '.join(missing)}")
        if index_md.exists() and md_file.name != "INDEX.md":
            rel_in_docs = md_file.relative_to(docs_dir).as_posix()
            if rel_in_docs not in linked:
                warnings.append(f"{docs_rel}/INDEX.md 未收录文档：{rel}")


def check_memory_md(errors: list[str], warnings: list[str]) -> None:
    mem = PROJECT_ROOT / ".agents" / "memory.md"
    if not mem.exists():
        return
    content = mem.read_text(encoding="utf-8", errors="replace")
    m = re.search(r"(?m)^updated:\s*(.+?)\s*$", content)
    if not m:
        errors.append(".agents/memory.md 缺少 `updated: YYYY-MM-DD HH:MM` 时间戳字段。")
        return
    val = m.group(1).strip().strip("\"'")
    if not DATETIME_MIN_RE.match(val):
        errors.append(
            f".agents/memory.md 的 updated 值 {val!r} 未精确到时分（要求格式 YYYY-MM-DD HH:MM）。"
        )


def check_conflict_markers(errors: list[str]) -> None:
    for path in PROJECT_ROOT.rglob("*"):
        if not path.is_file():
            continue
        rel_parts = path.relative_to(PROJECT_ROOT).parts
        if any(part in SKIP_DIRS for part in rel_parts):
            continue
        if path.suffix.lower() not in TEXT_SUFFIXES:
            continue
        if path.name == "check_project.py":
            continue
        text = path.read_text(encoding="utf-8", errors="replace")
        for lineno, line in enumerate(text.splitlines(), 1):
            stripped = line.lstrip()
            if any(stripped.startswith(marker) for marker in CONFLICT_PATTERNS):
                rel = path.relative_to(PROJECT_ROOT).as_posix()
                errors.append(f"{rel} 第 {lineno} 行发现未清理的 Git 冲突标记！")
                break


def check_gitignore(warnings: list[str]) -> None:
    gi = PROJECT_ROOT / ".gitignore"
    if not gi.exists():
        return
    txt = gi.read_text(encoding="utf-8", errors="replace")
    if ".agents/logs/" not in txt and ".agentpack/" not in txt:
        warnings.append(".gitignore 中未发现 .agents/logs/ 忽略规则，请检查运行时日志过滤配置。")


def main() -> int:
    errors: list[str] = []
    warnings: list[str] = []

    check_agents_md(errors, warnings)
    check_llms_txt(errors, warnings)
    check_docs_dir(errors, warnings)
    check_memory_md(errors, warnings)
    check_conflict_markers(errors)
    check_gitignore(warnings)

    print("=== 项目规范自动体检报告 ===")
    if warnings:
        print("\n[提醒 / Warnings]")
        for item in warnings:
            print(f"  - ⚠️ {item}")

    if errors:
        print("\n[不合规项 / Errors（请先修复）]")
        for item in errors:
            print(f"  - ❌ {item}")
        print(f"\n体检未通过：共发现 {len(errors)} 项不合规问题。")
        return 1

    print("\n✅ 全部硬性规范检查通过！")
    return 0


if __name__ == "__main__":
    sys.exit(main())
