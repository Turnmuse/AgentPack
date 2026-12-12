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

> 1. 可在任意 Markdown 的 YAML frontmatter 中写 `load: always` 或 `load: on_demand` 覆盖默认层级。
> 2. **按需文档强制契约**：归为 `on_demand` 的 Markdown 文档必须在 frontmatter 中填写 `summary`（一句话作用）与 `when`（什么场景下必须读取的触发条件），否则 `agentpack check` 会阻断打包；JSON/CSV 等非 Markdown 数据文件豁免 frontmatter，但建议在规则中通过相对路径点名引用。
> 3. 带 `.example.md` 后缀的文件均为脚手架示例，可随时改名或删除（修改后请同步 `.agents/llms.txt` 并运行 `agentpack check`）。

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
