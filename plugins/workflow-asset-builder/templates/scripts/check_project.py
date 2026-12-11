#!/usr/bin/env python3
"""
项目规范自动体检脚本（零外部依赖，仅使用 Python 标准库）

用途：
把“靠提示词提醒 AI 守规矩”升级为“不合规直接报错”——每次修改完项目规则、文档或脚本后运行本脚本，
自动检查：
1. 根目录 `AGENTS.md` 是否存在且保持精简（≤ 300 行）；
2. 全局索引 `llms.txt` 中列出的文件路径是否真实存在（零死链）；
3. 若存在 `docs/` 目录：检查 `docs/INDEX.md` 相对链接是否有效，且 `docs/` 下所有 `.md` 是否具备
   完整 YAML frontmatter（`title`、`applies_to`、`priority`、`updated`）；
4. 扫描项目文本文件，确认不存在未清理的 Git 冲突残余标记；
5. 检查 `.gitignore` 是否屏蔽了 `.venv`、`.env` 与本地真实业务数据区（`工作区/` 或 `workspace/`）。

运行方式：
    python3 scripts/check_project.py
"""

from __future__ import annotations

import re
import sys
from pathlib import Path


PROJECT_ROOT = Path(__file__).resolve().parent.parent
SKIP_DIRS = {".git", ".venv", "venv", "node_modules", "__pycache__", "工作区", "workspace"}
TEXT_SUFFIXES = {".md", ".txt", ".py", ".json", ".yaml", ".yml", ".toml"}
CONFLICT_PATTERNS = ("<" * 7, "=" * 7, ">" * 7)
REQUIRED_FM_KEYS = ("title:", "applies_to:", "priority:", "updated:")


def check_agents_md(errors: list[str], warnings: list[str]) -> None:
    agents = PROJECT_ROOT / "AGENTS.md"
    if not agents.exists():
        errors.append("缺少根目录 AGENTS.md（AI 常驻入口文件）。")
        return
    lines = agents.read_text(encoding="utf-8", errors="replace").splitlines()
    if len(lines) > 300:
        errors.append(
            f"AGENTS.md 当前共 {len(lines)} 行，超过 300 行上限！请把长篇细节下沉到 docs/，仅保留地图、硬规则与必读清单。"
        )
    elif len(lines) > 250:
        warnings.append(f"AGENTS.md 已达 {len(lines)} 行，接近 300 行建议上限，请注意保持精简。")


def check_llms_txt(errors: list[str], warnings: list[str]) -> None:
    llms = PROJECT_ROOT / "llms.txt"
    if not llms.exists():
        warnings.append("未找到根目录 llms.txt（建议补充全局文件索引，防止 AI 漏读规范）。")
        return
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
        target = (PROJECT_ROOT / rel_path).resolve()
        if not target.exists():
            errors.append(f"llms.txt 第 {lineno} 行指向的路径不存在：{rel_path}")


def check_docs_dir(errors: list[str], warnings: list[str]) -> None:
    docs_dir = PROJECT_ROOT / "docs"
    if not docs_dir.exists():
        return

    index_md = docs_dir / "INDEX.md"
    if not index_md.exists():
        errors.append("存在 docs/ 目录，但缺少 docs/INDEX.md 文档总索引。")
    else:
        text = index_md.read_text(encoding="utf-8", errors="replace")
        cleaned = re.sub(r"```.*?```", "", text, flags=re.DOTALL)
        for target in re.findall(r"\[[^\]]+\]\(([^)]+)\)", cleaned):
            if target.startswith(("http://", "https://", "mailto:", "#")):
                continue
            target_path = target.split("#", 1)[0]
            if not (index_md.parent / target_path).resolve().exists():
                errors.append(f"docs/INDEX.md 存在无效相对链接：{target}")

    for md_file in sorted(docs_dir.rglob("*.md")):
        content = md_file.read_text(encoding="utf-8", errors="replace")
        fm_match = re.match(r"^---\n(.*?)\n---\n", content, re.DOTALL)
        rel = md_file.relative_to(PROJECT_ROOT).as_posix()
        if not fm_match:
            errors.append(f"{rel} 缺少 YAML frontmatter（需包含 title / applies_to / priority / updated）。")
            continue
        fm_body = fm_match.group(1)
        missing = [k.rstrip(":") for k in REQUIRED_FM_KEYS if k not in fm_body]
        if missing:
            errors.append(f"{rel} 的 frontmatter 缺少必填字段：{', '.join(missing)}")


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
        warnings.append("项目根目录缺少 .gitignore，容易误传大文件、虚拟环境或隐私密钥。")
        return
    txt = gi.read_text(encoding="utf-8", errors="replace")
    for token, label in ((".venv", "Python 虚拟环境 .venv"), (".env", "密钥文件 .env")):
        if token not in txt:
            warnings.append(f".gitignore 中未发现 {label} 的忽略规则，请检查防泄密配置。")
    if "工作区/" not in txt and "workspace/" not in txt:
        warnings.append(".gitignore 中未发现 工作区/（或 workspace/）的忽略规则，请确认真实业务数据不会误传。")


def main() -> int:
    errors: list[str] = []
    warnings: list[str] = []

    check_agents_md(errors, warnings)
    check_llms_txt(errors, warnings)
    check_docs_dir(errors, warnings)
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
