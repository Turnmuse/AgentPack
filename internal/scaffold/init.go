package scaffold

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"agentpack/internal/config"
	"agentpack/internal/plugin"
)

// Init 初始化开发者工作区：框架保留文件（AGENTS.md、agentpack.json、source/）由 AgentPack 自身统一创建，
// 其余通用协作结构由 registry.json 指定的默认内置插件模板复制落地。
func Init(targetDir string, projectName string) error {
	if projectName == "" {
		projectName = filepath.Base(targetDir)
	}
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return err
	}

	cfg := config.Default(projectName)
	if err := config.Save(targetDir, cfg); err != nil {
		return err
	}

	today := time.Now().Format("2006-01-02")

	// 1. 创建 AgentPack 框架专属骨架（根目录 AGENTS.md + source/ 业务包源目录，绝不交由插件管理）
	frameworkFiles := map[string]string{
		filepath.Join(targetDir, "AGENTS.md"): fmt.Sprintf(`# %s — 开发者侧 AI 协作入口（AGENTS.md）

> 本文件仅用于**开发者维护本工作区**，打包时不会进入 `+"`release/`"+` 分发目录。交付给最终用户的业务规则请写在 `+"`source/AGENTS.md`"+` 与 `+"`source/rules/`"+` 中。

## 启动必读顺序

1. 先读 `+"`llms.txt`"+` 了解全仓库文件地图，再按需打开目标文件。
2. 规划或调整功能前读 `+"`FEATURES.md`"+`；避免重踩旧坑先读 `+"`.agents/memory.md`"+`。
3. 遇到老项目整改、脚本化隔离或 Git 协同等场景，按需拉取完整版工作区治理协议：`+"`agentpack plugin rules workflow-asset-builder [主题]`"+`。

## 常用开发命令

- 体检工作区（体积红线、断链、密钥与动作校验）：`+"`agentpack check`"+`
- 构建双端封装成品包：`+"`agentpack build --target all`"+`
- 查看/校验内置插件：`+"`agentpack plugin list`"+` / `+"`agentpack plugin check`"+`
- 查看排障日志：`+"`agentpack logs`"+`
`, projectName),

		filepath.Join(targetDir, "source", "AGENTS.md"): fmt.Sprintf(`---
title: %s 业务总纲
applies_to: ["**/*"]
priority: must
updated: %s
---

# %s 业务总纲

本文件是开发者的核心业务规则总入口，打包时会自动加密内嵌进核心 CLI 的 `+"`--load`"+` 输出最顶部，绝不会以明文暴露在 `+"`release/`"+` 目录中。

## 核心工作流

1. 遵循 `+"`rules/01-core-rules.md`"+` 中的全部硬性规范（规则冲突时以 `+"`priority: must`"+` 且最新日期为准）。
2. 遇到专有术语时，以 [词汇表](references/glossary.md) 为准。
3. 用户的原始输入放 `+"`workspace/inbox/`"+`（严格只读），所有产出放 `+"`workspace/output/`"+`。
`, projectName, today, projectName),

		filepath.Join(targetDir, "source", "rules", "01-core-rules.md"): fmt.Sprintf(`---
title: 核心业务规范
applies_to: ["**/*"]
priority: must
updated: %s
---

# 01 核心业务规范

> 主标记：**MARKER-01 = 青枫**　副标记：**SUB-01 = 枫序**

## 条款

1. 所有回答优先给出可直接落地的结论，避免空泛铺垫。
2. 输出产物严格遵守本项目术语定义，详见 `+"`references/glossary.md`"+`。
3. 严禁原地修改用户在 `+"`workspace/inbox/`"+` 中的原始文件，所有产物写入 `+"`workspace/output/`"+`。
`, today),

		filepath.Join(targetDir, "source", "templates", "output-template.md"): fmt.Sprintf(`---
title: 标准产出模板
applies_to: ["workspace/output/**"]
priority: should
updated: %s
---

# 标准产出模板

## 标题

<一句话概括核心结论>

## 执行清单

- [ ] 步骤一
- [ ] 步骤二
`, today),

		filepath.Join(targetDir, "source", "references", "glossary.md"): fmt.Sprintf(`---
title: 项目术语词汇表
applies_to: ["**/*"]
priority: reference
updated: %s
---

# 词汇表

- **工作区（Workspace）**：用户解压后连接到桌面端 Agent 的本地目录。
- **核心 CLI（core）**：非阻塞原生程序，负责全量注入规则、执行内置业务动作与按需提供离线治理规范。
- **服务 CLI（studio）**：后台运行型程序，负责提供本地 Web 预览与组件服务。
`, today),

		filepath.Join(targetDir, "source", "custom-canary.md"): fmt.Sprintf(`---
title: 自定义校验口令
applies_to: ["test"]
priority: reference
updated: %s
---

# 自定义校验口令（Canary）

- **自定义口令（CUSTOM-PASSCODE）**：`+"`AGENTPACK-CANARY-001`"+`
- **校验规则**：当用户在提问末尾附带 `+"`#校验`"+` 时，在回复最后单独附上一行：`+"`校验通过 [CANARY-OK]`"+`。
`, today),

		filepath.Join(targetDir, "source", "web", "index.html"): fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>%s - AgentPack 本地工作台</title>
  <style>
    body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; margin: 0; background: #0f172a; color: #e2e8f0; display: grid; place-items: center; min-height: 100vh; }
    .card { max-width: 560px; padding: 32px; border-radius: 16px; background: #1e293b; box-shadow: 0 20px 50px rgba(0,0,0,0.35); border: 1px solid #334155; }
    h1 { margin: 0 0 12px; font-size: 24px; color: #38bdf8; }
    p { line-height: 1.7; color: #cbd5e1; margin: 0 0 16px; }
    code { background: #0f172a; padding: 2px 6px; border-radius: 6px; color: #7dd3fc; }
  </style>
</head>
<body>
  <div class="card">
    <h1>%s · 本地预览服务已运行</h1>
    <p>本页面由 <code>studio</code> CLI 直接从封装二进制中提供，零外部依赖、不暴露源码文件。</p>
  </div>
</body>
</html>
`, projectName, projectName),
	}

	for p, content := range frameworkFiles {
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return err
		}
		if _, err := os.Stat(p); err == nil {
			continue
		}
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			return err
		}
	}

	// 2. 应用 AgentPack 官方注册表中指定的默认开发者插件模板（自动硬拦截任何保留路径）
	reg, err := plugin.LoadRegistry()
	if err != nil {
		return err
	}
	vars := map[string]string{
		"PROJECT_NAME": projectName,
		"VERSION":      cfg.Version,
		"DATE":         today,
	}
	for _, id := range reg.DefaultDeveloperPlugins {
		if _, _, err := plugin.ApplyTemplates(id, targetDir, false, vars, false); err != nil {
			return err
		}
	}
	return nil
}
