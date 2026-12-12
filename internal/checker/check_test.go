package checker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentpack/internal/config"
)

func TestOnDemandFrontmatterGateAndOrphanDataWarn(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("chk-pkg")
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	write := func(rel, content string) {
		p := filepath.Join(tmp, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0755)
		_ = os.WriteFile(p, []byte(content), 0644)
	}

	// 1. on_demand Markdown 缺少 summary/when -> 应报 ERROR 阻断；未被引用的 orphan.json -> 应报 WARN
	write("source/AGENTS.md", "# 总纲\n1. 引用 `templates/used.json`。")
	write("source/templates/bad.md", "---\ntitle: 缺少摘要的模板\n---\n正文")
	write("source/templates/used.json", `{"ok": true}`)
	write("source/references/orphan.json", `{"orphan": true}`)

	rep1, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if !rep1.HasErrors() {
		t.Fatalf("expected ERROR when on_demand markdown misses summary & when")
	}

	hasOrphanWarn, hasUsedWarn := false, false
	for _, iss := range rep1.Issues {
		if iss.Level == "WARN" && strings.Contains(iss.File, "orphan.json") {
			hasOrphanWarn = true
		}
		if strings.Contains(iss.File, "used.json") {
			hasUsedWarn = true
		}
	}
	if !hasOrphanWarn {
		t.Errorf("expected WARN for unreferenced orphan.json, got: %+v", rep1.Issues)
	}
	if hasUsedWarn {
		t.Errorf("referenced used.json should not trigger orphan warning")
	}

	// 2. 补齐 summary 与 when 后，ERROR 应清零
	write("source/templates/bad.md", "---\ntitle: 合规模板\nsummary: 标准输出结构\nwhen: 输出报告前拉取\n---\n正文")
	rep2, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run 2 failed: %v", err)
	}
	if rep2.HasErrors() {
		t.Errorf("expected zero errors after adding summary & when, got: %+v", rep2.Issues)
	}
}

func TestPublicAssetsValidationAndLinkPass(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("pub-chk-pkg")
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	write := func(rel, content string) {
		p := filepath.Join(tmp, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0755)
		_ = os.WriteFile(p, []byte(content), 0644)
	}

	write("source/AGENTS.md", "# 总纲\n1. 查看 [样本](samples/demo.xlsx) 与 `samples/note.txt`。")
	write("source/samples/demo.xlsx", "fake-xlsx")
	write("source/samples/note.txt", "hello")
	write("public-assets", "# 示例明文目录\nsamples\n")

	rep1, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run valid public-assets failed: %v", err)
	}
	if rep1.HasErrors() {
		t.Errorf("expected zero errors when linking valid public assets, got: %+v", rep1.Issues)
	}

	// 触碰保留路径 workspace/ 应阻断
	write("public-assets", "workspace/samples\n")
	rep2, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run reserved public-assets failed: %v", err)
	}
	if !rep2.HasErrors() {
		t.Fatalf("expected ERROR when public-assets targets reserved path workspace/samples")
	}
}
