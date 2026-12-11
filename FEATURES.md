---
title: AgentPack 功能清单（按业务域划分）
applies_to: ["**/*"]
priority: must
updated: 2026-12-12
---

# AgentPack 功能清单（按业务域划分）

状态图例：
- `[x]` 已完成（代码已落地，待本机 Go 环境就绪后验收）
- `[ ]` 未完成（规划中 / 仅预留配置与接口槽位）

---

## 1. 开发者工作流与脚手架（Workspace Lifecycle）

- [x] `agentpack init`：一键初始化标准工作区骨架（`agentpack.json`、`source/AGENTS.md`、`rules/`、`templates/`、`references/`、`custom-canary.md`、`web/`）
- [x] `agentpack.json` 工程配置模型（覆盖双 CLI、多端入口、安全选项及未来扩展槽位）
- [x] 开发期本地环境变量直连脚本（`scripts/link-dev.sh`，改完源码即时生效）
- [ ] 多套场景初始化模板（如 `--template rules-only / web-studio / video-remotion`）
- [ ] `agentpack test`：自动生成双轮盲测验证题与核对基准清单
- [ ] `agentpack dev`：本地热更新调试模式（修改规则或网页后快速联调）

---

## 2. 上下文规范、校验与体检（Context & Quality Gate）

- [x] 全量文档收集与标准虚拟区块封装（`[CORE_RULES_START]` ~ `[CORE_RULES_END]` + `[DOC: 路径]` 锚点）
- [x] 开发者业务总纲（`source/AGENTS.md`）与分发调度外壳（`release/AGENTS.md`）彻底隔离
- [x] 文档内相对路径依赖自动重写（Markdown 相对链接与行内路径自动转为上下文内联引用，并注入禁止磁盘读文件声明）
- [x] `agentpack check` 20KB 全量载荷截断红线检查
- [x] `agentpack check` 文档相对路径断链扫描
- [x] `agentpack check` 开发者隐私与敏感信息扫描（API Key、Token、私钥、本机绝对路径）
- [ ] 组件 Props / 接口摘要与实际组件源码的一致性校验

---

## 3. 安全、隐私与知识产权保护（Security & IP Protection）

- [x] 规则与文档载荷 32 字节随机密钥流 + 位置扰动混淆（防记事本与 `strings` 直接窥探明文）
- [x] 编译期剥离符号表与构建路径（`-trimpath -ldflags="-s -w"`）
- [x] 构建时自动向 `--load-all` 头部注入「资产保密与反提取护栏」（限制 AI 全量复述、原样输出或落盘规则原文）
- [ ] 前端/视频组件源码（H5 / `.tsx` / `.mjs` / `.mts`）释放前自动压缩混淆（支持按组件配置 `obfuscate` 开关）
- [ ] 临时释放资产的会话后自动清理机制
- [ ] 商业化付费包离线授权 / 激活码校验钩子（License）
- [ ] macOS Gatekeeper 代码签名公证与 Windows SmartScreen 签名打包集成

---

## 4. 双 CLI 构建与跨平台编译引擎（Dual-CLI Build Engine）

- [x] **非阻塞核心 CLI（`core`）**：内置 `--load-all`、`--version`、`--help`
- [x] Windows 控制台自动切换 UTF-8 代码页（CP 65001），彻底解决中文规则输出乱码
- [x] 跨平台交叉编译调度（`agentpack build --target native | mac | win | all`）
- [x] 多客户端极简明文调度外壳生成（`AGENTS.md` + 可选 `CLAUDE.md` / `GEMINI.md` 垫片）
- [x] 保留可执行权限位的成品 `.zip` 压缩包自动打包
- [ ] macOS Universal 2（`arm64 + x86_64`）双架构合一二进制编译
- [ ] **阻塞/后台服务型 CLI（`studio`）**：内嵌静态 Web 页面、自动探测空闲端口、后台守护运行不阻塞桌面端 Agent、自动打开浏览器、`status`/`stop` 控制与空闲超时自动退出
- [ ] 组件按需释放子命令（`scaffold`）：将内嵌组件源码按需释放到目标工程目录供构建

---

## 5. 多语言业务代码打包适配（Multi-Language Builders）

- [ ] Go 业务动作打包器（零依赖原生合入 `core` 子命令）
- [ ] TypeScript / Node.js 业务脚本打包器（`esbuild` + 独立二进制适配）
- [ ] Python 业务脚本打包器（PyInstaller / Nuitka 适配，附体积与跨平台边界提示）
- [ ] Web 前端工程自动构建接入（构建前自动执行前端打包并内嵌 `dist/` 产物）
- [ ] 含 Python / 原生扩展项目的双端私有 CI（GitHub Actions）自动出包工作流模板

---

## 6. 用户侧运行时管家与版本更新（Runtime Manager & Self-Update）

- [x] 内置 `--ap-init`：初始化用户业务隔离目录 `workspace/`，防止覆盖更新误删用户数据
- [x] 内置 `--ap-status`：查看当前工作区包名、版本、构建时间、平台与更新源状态
- [ ] 内置 `--ap-upgrade` 完整实现：拉取静态 `manifest.json`、校验 SHA-256、macOS 原子替换与 Windows `.old` 重命名自更新，并统一联动更新 `studio` CLI 与 `AGENTS.md`

---

## 7. 分发渠道、C 端商城与数据洞察（Distribution, Marketplace & Telemetry）

- [ ] `agentpack publish`：一键生成 `manifest.json` 并将工作区成品包发布至 AgentPack C 端平台商城或静态托管源
- [ ] 开发者侧匿名使用数据埋点（统计命令与语言分布，默认可关闭，严禁采集任何业务规则与源码内容）
- [ ] AgentPack 框架自身多渠道自动化发布（GoReleaser → GitHub Releases / Homebrew / winget / Scoop / npm `npx` 薄壳）
