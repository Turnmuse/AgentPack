# AgentPack

**AgentPack** 是一套面向普通用户分发的「封装式 Agent 工作区开发框架与构建工具链」（Go 零第三方依赖实现）。

开发者按规范维护明文 `source/` 目录，通过 `agentpack build` 一键混淆编译出：
- **非阻塞核心 CLI（`core-mac` / `core-win.exe`）**：全量注入核心规则与防提取安全护栏，内置 `--ap-init` / `--ap-status` / `--ap-upgrade` 用户侧管家，自动修复 Windows 终端 UTF-8 中文乱码；
- **后台 Web 服务 CLI（`studio-mac` / `studio-win.exe`）**：内嵌加密静态网页，自动探测空闲端口、后台守护不阻塞桌面端 Agent、自动打开浏览器、支持空闲超时自动退出；
- **极简明文调度外壳（`AGENTS.md` + 可选 `CLAUDE.md` / `GEMINI.md`）** 与可直接发给普通用户的 `.zip` 成品压缩包。

完整功能规划与进度见 [FEATURES.md](./FEATURES.md)。

## 快速启用（开发期环境变量直连）

1. 确保本机已安装 Go（macOS 执行 `brew install go`）。
2. 在本仓库根目录执行一次开发链接脚本：
   ```bash
   bash scripts/link-dev.sh
   ```
   执行后，系统任意目录下直接运行 `agentpack` 都会实时执行当前开发目录的最新代码。

## 核心命令

```bash
agentpack init my-workspace         # 初始化标准工作区骨架
agentpack check my-workspace        # 体检：20KB 体积红线、相对路径断链、密钥与本机路径扫描
agentpack build my-workspace        # 编译本机平台发布包（release/ + 成品 .zip）
agentpack build --target all .      # 在 Mac 上一键交叉编译 macOS + Windows 双端发布包
```

## 目录结构

```
AgentPack/
├── AGENTS.md                       # AI 开发常驻入口（附 CLAUDE.md / GEMINI.md 垫片）
├── llms.txt                        # 全局文件索引（路径｜说明｜何时读）
├── FEATURES.md                     # 按 7 大业务域划分的功能清单与进度
├── docs/                           # 规范与架构决策中心（含 INDEX.md / rules/ / decisions/）
├── .agents/memory.md               # 长期记忆、踩坑记录与已否决方案
├── cmd/agentpack/main.go           # CLI 主入口
├── internal/
│   ├── config/config.go            # agentpack.json 配置模型（含多语言/商城/埋点预留字段）
│   ├── scaffold/init.go            # init 脚手架生成
│   ├── checker/check.go            # check 全面体检（体积/断链/安全隐私扫描）
│   ├── payload/collect.go          # 文档收集、防提取护栏注入、相对路径自动锚点重写
│   ├── security/obfuscate.go       # 随机密钥流字节混淆
│   └── builder/
│       ├── build.go                # 构建与跨平台交叉编译调度
│       └── core_template.go        # 非阻塞核心 CLI 模板
└── scripts/
    ├── link-dev.sh                 # 一键接入系统 PATH（开发直连模式）
    ├── check_project.py            # 项目规范自动体检脚本
    └── git_guard.py                # 零依赖智能 Git 协同巡检助手
```
