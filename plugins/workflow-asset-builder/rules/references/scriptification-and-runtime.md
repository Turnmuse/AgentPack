---
title: 可代码化判断清单与运行环境零污染隔离协议
applies_to: ["省Token脚本化", "Python虚拟环境", "uv/venv隔离", "规则校验脚本"]
priority: must
updated: 2026-12-10
---

# Scriptification & Zero-Pollution Runtime Isolation Protocol

Core principle: **Rules belong in Markdown (`业务说明书.md` / `判断策略.md`), deterministic mechanics belong in local scripts (`scripts/`).** Never make an AI re-invent the same file conversion, table merge, or compression logic on every run.

---

## 1. 可代码化判断清单（哪些业务工作必须优先写脚本省 Token）

**强制审核义务**：在设计新项目蓝图或从对话提炼流程时，AI **不得**偷懒把原本可以用代码稳定完成的业务留在提示词里每次靠大模型硬跑。必须逐一对照下表，帮用户把**所有适合代码化的环节**主动识别出来并提议放进 `scripts/`：

### 1.1 高频必须优先代码化的 7 大类业务工作

| 业务类别 | 具体办公/业务场景示例 | 为什么要代码化（省 Token + 零幻觉） |
| :--- | :--- | :--- |
| **1. 批量文件与目录管理** | 批量重命名、按日期/部门归类移动文件、扫描目录生成文件清单、重复文件去重、批量解压/打包压缩 | 100% 确定性动作，0 Token 消耗，几百个文件毫秒级完成 |
| **2. 表格与结构化数据处理（Excel / CSV / JSON）** | 多表合并/拆分、大表筛选与去重、跨表匹配（VLOOKUP/XLOOKUP）、透视汇总与精确计算（求和/均值/同比/环比/占比/排名）、字段清洗标准化（日期、手机号、金额、空值校验）、按固定阈值标红异常行 | 大模型直接算账和读大表既贵又容易算错或漏行；脚本可 100% 精确处理 10 万行以上数据，AI 只需读脚本输出的精简汇总 |
| **3. 文档批量转换、提取与模板填充** | PDF 拆分/合并/页数统计/文字与表格提取；Word/Markdown/HTML/PDF/TXT 互转；按固定模板批量生成合同、通知单、工资条、标准周报/Excel/PPT/HTML 报告 | 避免把几十页原文反复塞进对话上下文，且生成版式 100% 统一稳定 |
| **4. 多媒体与图片批处理** | 图片批量压缩、裁剪、加水印、改分辨率/格式转换；音视频剪辑、转码、提取音轨、按时间切分、提取关键帧 | 极大减少多模态上传体积与 Token 消耗，AI 只需看关键帧或转写后的精简文本 |
| **5. 固定规则的网页抓取、接口调用与流程自动化** | 抓取结构固定的网页数据、调用稳定的 HTTP API / 飞书 / 钉钉 / 企业微信 / 邮箱接口拉取或推送数据、浏览器固定路径点击/填表/下载报表（RPA 风格） | 固定路径跑脚本稳定且几乎零成本；仅当页面结构突变或需要理解非结构化内容时才由 AI 介入 |
| **6. 精准校验、比对、正则提取/脱敏与规则自动验收** | 两份表格或文档逐行差异比对（Diff）、正则表达式批量提取订单号/发票号/邮箱/链接、按规则自动脱敏手机号/身份证/银行卡、必填字段合规性检查、**以及针对 AI 容易遗漏的硬规范编写自动校验脚本（如 `scripts/check_rules.py`：检查输出格式、禁用词、frontmatter 与索引完整性）** | 规则明确可穷举，代码零遗漏、零幻觉；**不合规直接报错会逼 AI 自动回头读规范，比任何提示词都可靠** |
| **7. 基于结构化数据的图表与看板生成** | 将清洗好的数据批量生成统一风格的柱状图、折线图、饼图、趋势图或本地 HTML 数据看板 | 数值与图形严格对应，每次样式一致、可一键重跑 |

### 1.2 AI 3 秒自检口诀（落盘前必须逐条过一遍）

只要某个业务步骤满足以下**任意一条**，AI 默认就必须向用户提议**代码化（写进 `scripts/`）**，不能留在纯对话里每次手跑：
1. **规则固定可穷举**：“只要满足 X 条件，就执行 Y 动作”。
2. **要求 100% 精准无幻觉**：涉及算账、金额核对、数量统计、跨表匹配、逐行比对。
3. **重复执行或批量处理**：每周/每天重复跑，或一次要处理多个文件 / 大量数据行。
4. **原料很大但需要 AI 思考的部分很小**：先用脚本筛选、压缩、算统计或提摘要，再把精简结果交给 AI。

### 1.3 真正应该留给 AI（`业务说明书.md` / `判断策略.md`）的工作

以下工作**不要强行硬编码**，应保留给 AI 结合 `判断策略.md` 完成：
* **语义理解与模糊归类**：读懂客户情绪、从非结构化长文中提炼核心观点、按业务含义给杂乱反馈分类。
* **创意与表达润色**：撰写汇报摘要、按不同受众改写语气、起标题、起草对外沟通草稿。
* **综合研判与异常解释**：结合 `判断策略.md` 解释“为什么这批数据异常”、给出业务建议或风险提示。
* **处理高度不固定的临时杂乱输入**：每次来料结构都完全不同、无法提炼稳定解析规则的零散素材。

### 1.4 推荐的“省 Token 三段式”混合流水线

只要业务既包含大量数据处理又需要 AI 分析判断，一律优先设计为三段式流水线：
1. **`scripts/` 本地预处理**：脚本在本地完成清洗、筛选、合并、计算统计或切片 → 输出一份体积极小的中间摘要/异常清单。
2. **AI 结合 `判断策略.md` 研判**：AI 只读这份精简摘要 + `判断策略.md` → 产出结构化结论、解释或文字草稿（极省 Token）。
3. **`scripts/` 本地成品渲染**：脚本按固定模板把最终结果写入标准格式的 Excel/Word/HTML 成品，保存到 `工作区/输出结果/`（绝不覆盖原件）。

---

## 2. Runtime & Environment Safety Red Lines (Python Primary)

Many office beginners have zero development setup — or have an old system Python that OS utilities or other apps depend on. **Breaking their machine is unacceptable.**

### Absolute Prohibitions
- **NEVER** uninstall, overwrite, or modify system Python (`/usr/bin/python3`, system `PATH` shims, etc.).
- **NEVER** run global `pip install ...` (or `pip3 install --break-system-packages`) outside an isolated project `.venv/`.
- **NEVER** create `.venv/` inside a low-space Windows `C:` drive or macOS iCloud-synced folder without checking [boundary-and-triage.md](./boundary-and-triage.md) first.

### Detection & Reuse Priority Order

Run a lightweight, read-only probe before proposing any installation:
1. **Project-local `.venv/` exists?** → Reuse it directly.
2. **Safe environment/version manager installed (`uv`, `pyenv`, `conda`, `mise`)?** → Prefer `uv` (fast, manages isolated Python versions + `.venv/` without touching system Python).
3. **Acceptable system Python (`>= 3.9` with `venv` module) exists?** → Use it **strictly** to create a project-local `.venv/` (`python -m venv .venv`), then install packages only inside `.venv/`.

### Explicit Consent Gate Before Installing Anything

If **any** of the following is true:
- No Python is installed, or installed Python is too old (`< 3.9`) / lacks `venv` (`python3-venv` missing on Linux),
- An environment manager (`uv`) needs to be installed, or
- Scripts require heavy external binaries/packages (e.g., `ffmpeg`, Playwright browser downloads, OCR models, large data libraries),

**STOP and ask the user in plain language BEFORE running any installer.** Your approval request MUST state all 5 items:
1. **What** will be installed (e.g., "`uv` Python 环境管家 + 项目独立的表格处理组件").
2. **Why** it is needed (what capability or token savings it unlocks).
3. **Where & how isolated** it will be (e.g., "只装在这个项目文件夹的 `.venv/` 里，绝对不会动你电脑原本的系统环境").
4. **Estimated disk footprint & drive check** (plus Windows `C:` drive check if applicable!).
5. **How to remove cleanly** later (e.g., "以后不需要了，直接删掉项目里的 `.venv` 文件夹就能清理干净").

Proceed **only** after the user gives explicit approval.

---

## 3. Portability & Team Reproducibility Hygiene

Every script created in `scripts/` must work on a teammate's computer (Windows or macOS) without manual path surgery:

1. **ASCII Script Paths**: Keep script filenames and `scripts/` folder ASCII-only (`process_sales.py`, not `处理销售表.py`) to avoid Windows/shell encoding glitches.
2. **Relative Paths Only**: Resolve paths relative to `Path(__file__).resolve().parent.parent` (the project root). **Never** hardcode `C:\Users\Alice\...` or `/Users/edwin/...`.
3. **Explicit UTF-8 Encoding**: Always specify `encoding="utf-8"` (or `utf-8-sig` for CSVs opened in Windows Excel) when reading/writing text/CSV files.
4. **Read-Only Inputs, Timestamped/Separate Outputs**: Read from `工作区/待处理/` and write to `工作区/输出结果/`. Never overwrite input files in place.
5. **Dependency Manifest**: Maintain `scripts/requirements.txt` (pinned or minimum-safe versions) so any teammate's AI Agent can recreate `.venv/` in one step.
6. **Document Every Script (Chinese Docstrings & Output)**: Write script header docstrings, key comments, and terminal progress/error messages in Simplified Chinese so maintainers and collaborators can immediately understand what the script is doing, and register its plain-language purpose & command in `docs/guides/业务执行手册.md`, `llms.txt`, and `README.md` (see [inspection-and-maintenance.md](./inspection-and-maintenance.md)).
