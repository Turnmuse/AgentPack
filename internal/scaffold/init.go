package scaffold

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agentpack/docs"
	"agentpack/internal/config"
	"agentpack/internal/plugin"
	"agentpack/internal/reconcile"
	"agentpack/internal/templates"
)

// Init 初始化开发者工作区：
// 1. 受管入口（AGENTS.md、CLAUDE.md、.agents/AGENTS.md）统一由 internal/templates + internal/reconcile 落地；
// 2. 框架骨架（agentpack.json、.agents/docs/agentpack-manual.md、source/**）统一从 internal/templates/registry.json 索引渲染；
// 3. 通用协作结构由 plugins/registry.json 指定的默认内置插件模板复制落地。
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

	// 1. 通过全局受管模板索引与调和引擎落地 AGENTS.md、CLAUDE.md 与 .agents/AGENTS.md（单一真相来源）
	if recRep := reconcile.ReconcileManagedOnly(targetDir, projectName); recRep.HasFatal() {
		f := recRep.FatalItems()[0]
		return fmt.Errorf("%s: %s", f.Path, f.Message)
	}

	now := time.Now()
	today := now.Format("2006-01-02")
	nowDateTime := now.Format("2006-01-02 15:04")
	vars := map[string]string{
		"PROJECT_NAME": projectName,
		"VERSION":      cfg.Version,
		"DATE":         today,
		"DATETIME":     nowDateTime,
	}

	// 2. 写入开发者使用手册，并从 templates/registry.json 批量渲染 scaffold 类文件（source/README.md、source/AGENTS.md 及示例骨架）
	manualPath := filepath.Join(targetDir, ".agents", "docs", "agentpack-manual.md")
	if err := os.MkdirAll(filepath.Dir(manualPath), 0755); err != nil {
		return err
	}
	if _, err := os.Stat(manualPath); os.IsNotExist(err) {
		if err := os.WriteFile(manualPath, []byte(docs.DeveloperManual()), 0644); err != nil {
			return err
		}
	}

	scaffoldTpls, _, err := templates.RenderCategory("scaffold", "developer", vars)
	if err != nil {
		return fmt.Errorf("渲染开发者脚手架模板失败: %w", err)
	}
	for _, tpl := range scaffoldTpls {
		dest := filepath.Join(targetDir, filepath.FromSlash(tpl.TargetPath))
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		content := tpl.ManagedBlock + "\n"
		if existing, readErr := os.ReadFile(dest); readErr == nil {
			// 若目标目录已存在旧版脚手架留下的 .example.md 示例文件（缺少新契约 summary/when），自动无损升级示例头
			if strings.HasSuffix(dest, ".example.md") && !strings.Contains(string(existing), "\nsummary:") {
				_ = os.WriteFile(dest, []byte(content), 0644)
			}
			continue
		}
		if err := os.WriteFile(dest, []byte(content), 0644); err != nil {
			return err
		}
	}

	// 3. 应用 AgentPack 官方注册表中指定的默认开发者插件模板（自动硬拦截任何保留路径）
	reg, err := plugin.LoadRegistry()
	if err != nil {
		return err
	}
	for _, id := range reg.DefaultDeveloperPlugins {
		if _, _, err := plugin.ApplyTemplates(id, targetDir, false, vars, false); err != nil {
			return err
		}
	}

	// 4. 将开发者侧特有的 agentpack.json 与 source/ 初始业务骨架补充登记进 .agents/llms.txt，确保开箱即零漂移
	ensureDevEntriesInLlmsTxt(targetDir)
	return nil
}

type llmsEntry struct {
	Rel  string `json:"rel"`
	Line string `json:"line"`
}

func ensureDevEntriesInLlmsTxt(targetDir string) {
	llmsPath := filepath.Join(targetDir, ".agents", "llms.txt")
	raw, err := os.ReadFile(llmsPath)
	if err != nil {
		return
	}
	entriesRaw, err := templates.ReadRawFile("scaffold/dev-llms-entries.json")
	if err != nil {
		return
	}
	var devEntries []llmsEntry
	if err := json.Unmarshal(entriesRaw, &devEntries); err != nil {
		return
	}

	content := string(raw)
	var extra strings.Builder
	for _, e := range devEntries {
		if _, stErr := os.Stat(filepath.Join(targetDir, filepath.FromSlash(e.Rel))); stErr != nil {
			continue
		}
		if !strings.Contains(content, e.Rel+"｜") && !strings.Contains(content, e.Rel+"|") {
			extra.WriteString(e.Line + "\n")
		}
	}
	if extra.Len() > 0 {
		if !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		_ = os.WriteFile(llmsPath, []byte(content+extra.String()), 0644)
	}
}
