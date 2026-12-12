# {{PROJECT_NAME}} — 业务源目录开发指南（source/README.md）

> 本文件面向**开发者本人**，用于说明 `source/` 的组织方式与打包边界。打包构建时本文件**不会进入 `release/` 成品**，也不会注入最终用户的 AI 上下文。

## 1. 双层加载架构（常驻 always + 按需 on_demand）

| 推荐路径（支持自由多级子目录） | 默认加载层级 | 职责与元数据规范 |
| :--- | :---: | :--- |
| `source/AGENTS.md` | **`always`**（首轮常驻） | **核心业务总纲**（置顶进入上下文） |
| `source/rules/**` | **`always`**（首轮常驻） | **强制业务红线与全局规范**（100% 首轮注入，绝不漏读） |
| `source/templates/**` | **`on_demand`**（按需拉取） | **可复用产出模板**（首轮注入富摘要索引，触发时由 AI 按需拉取） |
| `source/references/**`（或自定义目录） | **`on_demand`**（按需拉取） | **术语表、行业资料与结构化数据资产** |
| `source/actions/` | 独立编译二进制 | **可选：多语言业务动作源码**（在 `agentpack.json` 的 `actions` 登记后编译内嵌） |

> 1. **默认目录分层可配置**：可在 `agentpack.json` 的 `loading.always` 与 `loading.onDemand` 中自由增减目录路径（初始化默认 `always: ["rules"]`、`onDemand: ["templates", "references"]`；子目录按最长前缀优先匹配）。
> 2. **单文档显式覆盖**：在任意 Markdown 的 YAML frontmatter 中写 `load: always` 或 `load: on_demand`，优先级高于 `agentpack.json` 目录配置。
> 3. **按需文档强制契约**：归为 `on_demand` 的 Markdown 文档必须在 frontmatter 中填写 `summary`（一句话作用）与 `when`（什么场景下必须读取的触发条件），否则 `agentpack check` 会阻断打包；JSON/CSV 等非 Markdown 数据文件豁免 frontmatter，但建议在规则中通过相对路径点名引用。
> 4. 带 `.example.md` 后缀的文件均为脚手架示例，可随时改名或删除（修改后请同步 `.agents/llms.txt` 并运行 `agentpack check`）。

## 2. 标准 YAML frontmatter 格式

```yaml
---
title: 规范或模板标题
load: on_demand                    # 可选：always（首轮常驻）| on_demand（按需拉取）
summary: 一句话说明本文档的作用     # on_demand Markdown 必填
when: 生成最终交付报告前必须拉取    # on_demand Markdown 必填（触发条件）
applies_to: ["**/*"]
priority: must
updated: {{DATETIME}}          # 精确到分钟（YYYY-MM-DD HH:MM）
---
```

## 3. 明文输出到最终用户根目录（`public-assets`）

如果某些素材、示例文件或业务目录需要**不加密、直接以明文放在最终用户根目录（与 `.agents/`、`workspace/` 同级）**，请在根目录的 `public-assets` 中按行添加路径（写法与 `.gitignore` 相同，每行一个路径，`#` 开头为注释）：
- **同时支持 `source/` 外部（项目根目录，如 `工程/`）与 `source/` 内部（如 `source/samples` 或 `samples`）**；若清单中涉及的 `source/` 内外存在同名冲突，`agentpack check` 会报错提示改名；
- 命中项会自动从加密二进制中排除（支持 `.xlsx` / `.pdf` / 图片等任意文件），打包时原样复制到 `build/<name>-v<version>/` 与 `.zip` 根目录，且规则中的引用会自动改写不报断链。
