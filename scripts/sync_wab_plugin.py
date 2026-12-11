#!/usr/bin/env python3
"""将本地 workflow-asset-builder 仓库的原始 SKILL.md、references/ 与核心脚本无损同步到 AgentPack 内置插件目录。
同步时自动将指向旧 ../resources/template-* 的相对路径链接改写为内置模板说明，确保插件零断链。
"""

import re
import shutil
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DEFAULT_SRC = ROOT.parent.parent.parent / "Skills" / "workflow-asset-builder"
DST = ROOT / "plugins" / "workflow-asset-builder"

RESOURCE_LINK_RE = re.compile(r"\[([^\]]+)\]\((?:\.\./|\./)?resources/([^)]+)\)")


PERSONA_REPLACEMENTS = [
    ("helping non-technical office users turn repeatable workflows\n  into portable, cross-tool AI Agent project assets",
     "engineering portable, cross-tool AI Agent project rule workspaces"),
    ("当职场小白希望把日常办公经验沉淀成跨 AI 工具可迁移的本地项目",
     "当需要打造跨 AI 工具可迁移的专业级项目规则工程"),
    ("Workflow Asset Builder (办公经验资产化、老项目整改与零门槛协同协议)",
     "Workflow Asset Builder (专业级项目规则工程、老项目整改与协同协议)"),
    ("serving non-technical office users (\"职场小白\")",
     "focused on building **professional, portable AI project rule workspaces**"),
    ("Hide terminal, Git, and Python jargon behind everyday office terms",
     "Match the user's technical depth—keep instructions direct, actionable, and free of unnecessary jargon"),
    ("中文小白说明书：目录地图、删改红绿灯表、VS Code 速认、大白话指挥卡",
     "项目使用说明书：目录地图、删改边界表、快速上手与协作指引"),
    ("so Chinese office users can easily understand",
     "so maintainers and collaborators can immediately understand"),
    ("Non-technical office users must **NEVER** have to learn Git commands",
     "Users should **NEVER** be forced to manually wrestle with low-level Git commands"),
]


def normalize_plugin_text(text: str) -> str:
    def repl(match: re.Match) -> str:
        filename = match.group(2)
        return f"`{filename}`（已内置为工作区模板，空白目录执行 `--ap-init` 或 `agentpack init` 自动生成）"

    text = RESOURCE_LINK_RE.sub(repl, text)
    for old, new in PERSONA_REPLACEMENTS:
        text = text.replace(old, new)
    return text


def sync_markdown(src_file: Path, dst_file: Path) -> None:
    raw = src_file.read_text(encoding="utf-8")
    cleaned = normalize_plugin_text(raw)
    dst_file.write_text(cleaned, encoding="utf-8")


def main() -> int:
    src = Path(sys.argv[1]).expanduser().resolve() if len(sys.argv) > 1 else DEFAULT_SRC
    if not (src / "SKILL.md").exists():
        print(f"错误: 未在 {src} 找到 SKILL.md，请传入 workflow-asset-builder 仓库路径。", file=sys.stderr)
        return 1

    rules_dir = DST / "rules"
    refs_dir = rules_dir / "references"
    scripts_dir = DST / "templates" / "scripts"
    docs_dir = DST / "templates" / "docs"
    refs_dir.mkdir(parents=True, exist_ok=True)
    scripts_dir.mkdir(parents=True, exist_ok=True)
    docs_dir.mkdir(parents=True, exist_ok=True)

    sync_markdown(src / "SKILL.md", rules_dir / "SKILL.md")
    count = 0
    for md in sorted((src / "references").glob("*.md")):
        sync_markdown(md, refs_dir / md.name)
        count += 1

    mapping = {
        src / "resources" / "template-check-project.py": scripts_dir / "check_project.py",
        src / "resources" / "template-git-guard.py": scripts_dir / "git_guard.py",
        src / "resources" / "template-docs-index.md": docs_dir / "INDEX.md",
    }
    for s, d in mapping.items():
        if s.exists():
            shutil.copy2(s, d)

    print(f"同步完成: SKILL.md + {count} 份 references/*.md（已清理 resources 相对路径）+ 核心脚本 -> {DST}")
    print("下一步：运行 `agentpack plugin check` 校验零断链，并重新 `go build`。")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
