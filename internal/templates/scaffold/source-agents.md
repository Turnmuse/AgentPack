---
title: {{PROJECT_NAME}} 业务总纲
applies_to: ["**/*"]
priority: must
updated: {{DATETIME}}
---

# {{PROJECT_NAME}} 业务总纲

> 示例模板：请按你的真实业务场景自由修改或重写（开发指引见 `source/README.md`）。

## 1. 角色与目标

- **角色定位**：（写明 AI 在本工作区中扮演的专业角色）
- **核心目标**：（用 1～2 句话说明交付给最终用户的核心结果）

## 2. 标准工作流与用户工作空间衔接

1. 明确用户的输入目标，优先检查用户个人定制区（默认 `custom/` 或 `.agents/workspace.json` 的 `customDir`）下的额外要求（`AGENTS.user.md`）、自定义规范、个人参考与个人模板（高优先级覆盖默认偏好）。
2. 严格遵循 `rules/core-rules.example.md` 中的核心业务规范（替换为你的正式规则文件，或直接写在本节）。
3. 套用 `templates/output.example.md` 的结构填充真实业务数据，将成品保存在本项目规则约定或用户指定的输出目录中；专有术语以 [术语表](references/glossary.example.md) 为准。

## 3. 业务红线

- （写明本业务场景下严禁出现的错误或越界行为）
