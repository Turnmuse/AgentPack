**English** | [简体中文](./README_CN.md)

# AgentPack

**Package your AI Agent workflows into zero-setup, protected local workspaces for everyday users.**

AgentPack is an **encapsulated Agent Workspace development framework and build toolchain** built on top of open project-rule conventions (`AGENTS.md` / `CLAUDE.md`). Like packaging a desktop app, it lets developers author domain rules, templates, references, and multi-language actions inside a flexible `source/` directory and compile them into a **zero-dependency, tamper-resistant, cross-platform (macOS Universal 2 / Windows / Linux)** workspace bundle that non-technical users can unzip and use right away in any desktop AI tool.

---

## Why AgentPack?

Delivering a mature AI workflow (content production, document review, data processing, engineering SOPs) to everyday users hits three walls:

1. **Environment friction**: Everyday users should never have to install Python, Node.js, Git, or virtual environments.
2. **Unreliable rule adherence & multi-day amnesia**: Scattered prompt files get missed on turn 1 or forgotten after context compression across multi-day chats.
3. **Zero IP protection**: Shipping raw Markdown folders exposes all domain rules and prompt architectures to trivial copying or accidental breakage.

**How AgentPack solves it**: It cleanly separates the **developer workspace** (`source/` + `agentpack.json`) from the **end-user bundle** (auto-healing `AGENTS.md` & `CLAUDE.md` entry bridges + obfuscated native binaries in `.agents/bin/` + a 100% free `workspace/` folder for the user). End users simply unzip the bundle and open the folder in any desktop AI tool that supports project rule files.

---

## Key Capabilities

- **100% Local & Zero Host Dependencies**: Pure Go standard-library core compiles into standalone native binaries (`core-mac` Universal `arm64+x86_64` and `core-win.exe` with automatic UTF-8 `CP 65001` console output).
- **Flexible `source/` Authoring for Developers**: Organize rules, templates, and references in arbitrary multi-level subdirectories (`.md`, `.txt`, `.json`, `.yaml`, `.csv`, `.xml`) with automatic relative-link inlining (`[DOC: path]`), broken-link checks, secret scanning, and auto-chunked loading (`--load [part]`).
- **100% Free User Workspace & Proactive AI Tracking**:
  - Ships a flat, clutter-free `workspace/` (with an optional `AGENTS.user.md` guide—no rigid multi-level subfolder locks).
  - Everyday users can freely organize files or even rename `workspace/` directly; the built-in runtime radar (`[WORKSPACE_RUNTIME_STATE]` & `--ap-status`) detects folder renames and newly added user rules across multi-day chats so the AI automatically updates `.agents/workspace.json` and stays in sync.
  - Clear read/write boundaries: all packaged assets are readable by the AI, while managed blocks (`<!-- AGENTPACK:MANAGED:START/END -->`) and engine files are protected (users/developers can still freely append custom notes outside the managed markers).
- **Multi-Language Built-in Actions**: Compile Go, TypeScript/JS (Bun), or Python (PyInstaller/Nuitka) scripts into obfuscated embedded actions invoked via `core run <action>`.

---

## 3-Step Developer Workflow

### 1. Initialize a Developer Workspace

```bash
agentpack init my-workflow
cd my-workflow
```

```text
my-workflow/
├── AGENTS.md & CLAUDE.md     # Managed dev entry bridges (auto-healed)
├── agentpack.json            # Package metadata, chunk budget & multi-language actions
├── .agents/                  # AI-maintained project map (llms.txt), memory & manual
└── source/                   # [Developer authoring area — never shipped as plain text]
    ├── README.md             # Authoring guide (developer-only, excluded from build)
    ├── AGENTS.md             # Master workflow overview (injected at top of core --load)
    ├── rules/                # Domain rules (supports arbitrary subdirectories)
    ├── templates/            # Reusable deliverable templates
    └── references/           # Glossaries & reference specs
```

### 2. Run Pre-Build Quality & Security Checks

```bash
agentpack check
```

Reconciles managed entry blocks, verifies `.agents/llms.txt` coverage of `source/`, validates `.agents/memory.md` structure, checks multi-level relative links, and scans for accidental API keys or nested binaries.

### 3. Build Cross-Platform End-User Bundles

```bash
agentpack build --target all

# Optional: split into per-platform zip bundles (<name>-v<ver>-mac.zip, -win.zip, etc.)
agentpack build --target mac,win --split
```

Generates a clean `release/` directory and `my-workflow-v0.1.0.zip` (or per-platform `-mac.zip` / `-win.zip` when `--split` is passed, each containing only that OS's binaries and entry commands):

```text
release/
├── README.md                 # Plain-language user quickstart & first-run OS unblock tips
├── AGENTS.md & CLAUDE.md     # Auto-healing startup bridges (custom notes allowed outside markers)
├── workspace/                # 100% free user working folder (flat AGENTS.user.md starter)
└── .agents/                  # Engine (.agents/bin/core-*), workspace.json & AI memory/indexes
```

---

## Notes

- **Security Scope**: Built-in stream obfuscation, symbol stripping, and anti-extraction guardrails protect against casual inspection and prompt dumping while allowing normal template-based deliverable generation.
- **OS First-Run Prompts**: Unsigned binaries downloaded from the internet may trigger macOS Gatekeeper or Windows SmartScreen on first launch; the generated user `README.md` includes one-step unblock instructions, and commercial releases can apply platform code signing.
