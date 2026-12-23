[English](./README.md) | **简体中文**

# AgentPack

**把你的 AI Agent 工作流，打包成普通人解压即用的本地专业工作区。**

AgentPack 是一套基于开放项目规则约定（`AGENTS.md` / `CLAUDE.md`）构建的**封装式 Agent 工作区开发框架与打包工具链**。你可以像打包桌面应用一样，在自由的 `source/` 目录中编写业务规则、SOP、产出模板与多语言动作脚本，一键编译为**零环境依赖、防明文窥探、跨平台（macOS Universal 2 双架构 / Windows / Linux）**的成品工作区压缩包，直接交付给不懂技术的普通用户，在任意支持项目规则的桌面端 AI 工具中解压即用。

---

## 为什么需要 AgentPack？

当你把一套成熟的 AI 工作流（如内容创作、合同审阅、数据处理、研发规范）交付给普通用户时，往往会撞上三堵墙：

1. **普通人配不了环境**：不懂技术的用户不会装 Python、Node.js、Git 或虚拟环境，脚本发过去根本跑不起来。
2. **规则易漏读、跨天易失忆**：散装规则文件首轮容易漏读，聊了几天上下文压缩后 AI 还会“失忆”，用户中途新增的个人要求也经常被忽略。
3. **核心资产裸奔易改坏**：直接发明文文件夹，核心提示词与业务规范用记事本就能抄走，还容易被用户误删改坏。

**AgentPack 的解法**：将**开发者工作区**（`source/` 自由多级源码区 + `agentpack.json`）与**普通用户分发包**（受保护双入口 `AGENTS.md` & `CLAUDE.md` + `.agents/bin/` 原生混淆内核 + 用户 100% 自由支配的 `workspace/`）彻底分离。普通用户解压后用任意常用的桌面端 AI 工具打开文件夹即可直接对话干活。

---

## 核心特性

- **100% 本地运行与零外部依赖**：框架底座纯 Go 标准库实现；单命令交叉编译 macOS Universal 2（同时原生兼容 Apple Silicon 与 Intel Mac）及 Windows `.exe`（自动切换 `CP 65001` UTF-8 输出杜绝中文乱码）。
- **开发者 `source/` 自由多级组织 + 严密体检**：
  - 支持在 `source/` 下按任意子目录层级组织 `.md / .txt / .json / .yaml / .csv / .xml` 规则与模板，构建时自动改写相对路径为 `[DOC: 路径]` 内联锚点；
  - 超出单片预算（默认 20KB）自动按段落安全分片（`--load [part]`）；
  - `agentpack check` 自动自愈受管入口、检测 `source/` 漏登 `.agents/llms.txt`、校验多级断链并拦截 API Key / 私钥泄露。
- **普通用户 `workspace/` 100% 自由 + 跨天动态感知雷达**：
  - **扁平零束缚模板**：`workspace/` 默认仅放一份单层通俗引导 `AGENTS.user.md`，不强塞多层级空文件夹；用户可在里面自由放文件、增删任意子目录，甚至**直接把 `workspace` 文件夹改名**（AI 通过内置雷达与 `.agents/workspace.json` 自动感知并主动更新绑定，无需小白手改配置）。
  - **跨天防失忆与动态感知**：常驻入口内置跨天失忆重跑 `--load` 铁律，配合 `--ap-status` 毫秒级雷达实时识别“空项目 vs 非空项目”及用户几天后新增的自定义规则修改时间。
  - **清晰的读写与扩展边界**：AgentPack 打包与托管内容对 AI 全部可读但禁改；`AGENTS.md` / `CLAUDE.md` 仅 `AGENTPACK:MANAGED` 标记内部锁死自愈，**标记范围之外允许开发者或普通用户自由追加说明**。
- **多语言业务动作内嵌**：支持将 Go、TypeScript/JS（Bun）、Python（PyInstaller / Nuitka）脚本编译混淆内嵌进 `core run <action>`，并自动向子进程注入工作区根目录环境变量。

---

## 开发者 3 步上手工作流

### 1. 初始化开发者工作区

```bash
agentpack init my-workflow
cd my-workflow
```

```text
my-workflow/
├── AGENTS.md & CLAUDE.md     # 受管双入口（标记内自动保护自愈）
├── agentpack.json            # 包配置（版本、语言、单片阈值、多语言动作）
├── .agents/                  # AI 维护区（含已预登记 source/ 的 llms.txt、记忆与开发手册）
└── source/                   # 【仅开发者维护，绝不以明文分发】
    ├── README.md             # 源目录开发指南（仅供开发者本人阅读，不打包）
    ├── AGENTS.md             # 核心业务总纲（加密置顶注入最终用户 AI 上下文）
    ├── rules/                # 强制业务规范（支持自由建多级分类子目录）
    ├── templates/            # 可复用产出模板
    └── references/           # 术语表与扩展资料
```

### 2. 体检工作区与安全基线

```bash
agentpack check
```

自动校验受管区块、检查 `source/` 文件是否完整登记进 `.agents/llms.txt`、验证 `.agents/memory.md` 结构、扫描多级相对路径断链及疑似敏感密钥。

### 3. 一键构建跨平台用户成品包

```bash
agentpack build --target all

# 可选：按平台拆分打包为独立压缩包（各自仅含对应平台二进制与入口文档，体积更小）
agentpack build --target mac,win --split
```

在 `release/` 生成开箱即用的纯净目录并自动打包 `my-workflow-v0.1.0.zip`（加 `--split` 时分别产出 `-mac.zip` / `-win.zip` 等独立包，自动过滤本地测试日志与缓存）：

```text
release/
├── README.md                 # 普通用户三步上手指南（含首次下载系统安全放行说明）
├── AGENTS.md & CLAUDE.md     # 受保护双启动桥接入口（标记外可自由追加内容）
├── workspace/                # 用户 100% 自由工作台（仅含单层 AGENTS.user.md 引导模板）
└── .agents/                  # 核心引擎 (.agents/bin/core-*)、workspace.json 与 AI 自治台账
```

---

## 注意事项

- **安全边界说明**：内置流混淆、符号表剥离与反提取护栏用于防止普通用户直接翻看明文或用一句话套取规则原文，同时完全放行 AI 套用内置模板为用户正常生成业务交付物。
- **首次系统安全提示**：未进行商业代码签名的可执行程序在普通用户首次从网络下载运行时，可能触发 macOS Gatekeeper 或 Windows SmartScreen 提示；生成的 `release/README.md` 已内置一键解除隔离指引，正式商业大规模分发可结合平台签名公证。
