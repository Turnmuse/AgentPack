**English** | [简体中文](./README_CN.md)

# AgentPack

**Package your AI Agent workflows into zero-setup, protected local workspaces for everyday users.**

AgentPack is an **encapsulated Agent Workspace development framework and build toolchain** built on top of the open `AGENTS.md` standard. Like packaging a desktop app, it lets developers author rules, templates, scripts, and local web UIs in a clean `source/` directory and compile them into a **zero-dependency, tamper-resistant, cross-platform (macOS / Windows)** workspace bundle that non-technical users can unzip and use immediately.

---

## Why AgentPack?

Delivering a professional AI workflow (video production, content creation, data analysis, engineering SOPs) to non-technical users hits three walls:

1. **Environment friction**: Everyday users cannot set up Python, Node.js, Git, or virtual environments.
2. **Unreliable rule triggering**: On-demand skills frequently miss critical rules, leading to inconsistent outputs.
3. **Zero IP protection**: Plain-text `AGENTS.md` folders expose all prompts, domain rules, and component code to trivial copying.

**How AgentPack solves it**: It cleanly separates the **authoring workspace** (structured plain-text `source/`) from the **distribution bundle** (a minimal `AGENTS.md` bootstrapper + obfuscated native CLI binaries). End users simply unzip the package and open the folder in Gemini Desktop, Claude Code, Cursor, or Codex.

---

## Built-in Best Practices (Powered by Workspace Asset Engineering)

Beyond packaging, AgentPack embeds battle-tested AI workspace engineering practices on **both sides**:

- **For Developers (`agentpack init` & `check`)**: Automatically scaffolds a structured rule/guide/decision hierarchy with YAML `frontmatter` (`title`, `applies_to`, `priority`, `updated`), checks 20KB stdout truncation limits, detects broken internal links, and scans for accidental API keys or local path leaks.
- **For End Users (Built-in Universal Rules & `--ap-init`)**: Automatically equips every distributed workspace with universal AI safeguards—read-only original inputs (`workspace/inbox/`), isolated outputs (`workspace/output/`), large-file interception, personal long-term memory (`.agents/memory.md`), clear change summaries, and local diagnostic logs (`--ap-logs`).

---

## Comparison with Existing Standards

AgentPack builds **on top of `AGENTS.md`** rather than competing with open protocols:

| Dimension | `AGENTS.md` (Entry Protocol) | `Agent Skills` (Skill Protocol) | **AgentPack (Framework & Toolchain)** |
| :--- | :--- | :--- | :--- |
| Target Audience | Developers | Developers / Teams | **Non-technical end users (unzip & go)** |
| Context Loading | Static plain-text read | On-demand progressive disclosure | **First-turn blocking full context injection** |
| Asset Protection | Plain Markdown | Plain folders & scripts | **Obfuscated native binaries + anti-extract guardrails** |
| Runtime Dependencies | Host dev environment | Often Python / Node.js | **Single native binary, zero host dependencies** |
| Built-in Workspace Ops | None | None | **Workspace isolation, user memory, logs & self-update** |

---

## Key Features

- **100% Local & Zero Cloud Cost**: Runs entirely on the user's machine and reuses their own desktop Agent's compute.
- **Dual-CLI Runtime Architecture**:
  - **Non-blocking Core CLI (`core`)**: Injects full rules on turn 1, executes deterministic actions, ships built-in workspace management (`--ap-init`, `--ap-status`, `--ap-logs`, `--ap-upgrade`), and automatically enforces UTF-8 (`CP 65001`) on Windows consoles.
  - **Background Service CLI (`studio`, planned)**: Serves embedded local web previews and UI components on an ephemeral port in the background without blocking desktop Agent terminals.
- **Layered Security & Privacy**:
  - 32-byte random keystream obfuscation + stripped symbols (`-trimpath -ldflags="-s -w"`);
  - Automatic prompt-level anti-extraction guardrails injected at build time;
  - Automatic rewriting of relative doc paths into inline `[DOC: path]` anchors so Agents never fail looking for hidden files on disk;
  - Pre-build secret & broken-link scanning.
- **Cross-Platform Packaging**: Cross-compile `core-mac` and `core-win.exe` in a single command, with optional `CLAUDE.md` / `GEMINI.md` compatibility shims.

---

## 3-Step Developer Workflow

### 1. Initialize a Workspace Project

```bash
agentpack init my-workflow
cd my-workflow
```

```text
my-workflow/
├── agentpack.json            # Project config (name, version, security, targets, dual-CLI)
└── source/                   # [Authoring only — never shipped as plain text]
    ├── AGENTS.md             # Your master workflow overview (embedded at top of core CLI)
    ├── rules/                # Hard domain rules (with YAML frontmatter)
    ├── templates/            # Reusable output templates
    ├── references/           # Glossary & domain references
    ├── custom-canary.md      # Optional verification passcode for blind context testing
    └── web/                  # Optional local preview static web assets
```

### 2. Run Pre-Build Quality & Security Checks

```bash
agentpack check
```

Checks the 20KB truncation budget, YAML frontmatter completeness, relative doc links, and potential API key or local path leaks.

### 3. Build Cross-Platform End-User Bundles

```bash
# Build for current OS
agentpack build

# Cross-compile macOS + Windows in one command
agentpack build --target all
```

Generates a clean `release/` folder and a ready-to-share `my-workflow-v0.1.0-release.zip`:

```text
release/
├── AGENTS.md                 # Minimal plain-text bootstrapper (zero secrets)
├── core-mac                  # Standalone macOS binary (zero dependencies)
└── core-win.exe              # Standalone Windows binary (zero dependencies)
```

---

## Roadmap & Status

AgentPack is currently in **V0.1**. See the full domain-organized feature checklist and progress in [FEATURES.md](./FEATURES.md).

## Notes

- **Security Scope**: Built-in obfuscation and anti-extraction guardrails are designed to prevent casual inspection and copying by everyday users, not determined reverse engineering.
- **OS Code Signing**: For wide public distribution, sign `core-mac` (macOS Gatekeeper notarization) and `core-win.exe` (Windows SmartScreen) to avoid first-run OS warnings.
