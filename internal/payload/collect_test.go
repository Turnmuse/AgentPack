package payload

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentpack/internal/config"
)

func TestCompileDualTierLinksAndPreChunking(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("demo-pkg")
	cfg.CoreCLI.MaxChars = 3000
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	longRule := "### 核心条款\n" + strings.Repeat("1. 必须严格核验所有输入字段与金额单位，不得遗漏任何边界条件。\n", 60)

	files := map[string]string{
		"source/README.md":              "# 仅供开发者阅读，不应进入打包载荷",
		"source/AGENTS.md":              "# 总纲\n1. 参见 [子目录规则](rules/finance/audit.md)、[产出模板](templates/out.md) 与 `templates/schema.json`。",
		"source/rules/finance/audit.md": longRule + "\n核对 [术语](../../references/terms.md)。",
		"source/templates/out.md":       "---\ntitle: 报告模板\nsummary: >-\n  标准审计报告模板\nwhen:\n  - 生成最终报告前拉取\n---\n# 模板正文",
		"source/templates/schema.json":  `{"title": "{{TITLE}}"}`,
		"source/references/terms.md":    "---\ntitle: 术语表\nsummary: 财务专有术语定义\nwhen: 遇到专有财务词汇时拉取\n---\n- **术语A**：定义",
		"source/custom/pinned.md":       "---\ntitle: 置顶自定义规范\nload: always\n---\n1. 显式声明 always 的自定义目录文档应进入首轮常驻。",
		"source/actions/calc/main.go":   "package main\nfunc main() {}",
	}
	for rel, body := range files {
		full := filepath.Join(tmp, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte(body), 0644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	bundle, err := Compile(tmp, cfg, "a1b2c3d4")
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}

	if bundle.Stats.AlwaysDocs != 3 {
		t.Errorf("expected 3 always docs (AGENTS.md, rules/finance/audit.md, custom/pinned.md), got %d", bundle.Stats.AlwaysDocs)
	}
	if bundle.Stats.OnDemandDocs != 3 {
		t.Errorf("expected 3 on_demand docs (templates/out.md, templates/schema.json, references/terms.md), got %d", bundle.Stats.OnDemandDocs)
	}
	if len(bundle.AlwaysChunks) < 2 {
		t.Fatalf("expected pre-chunking into >=2 pages under MaxChars=3000, got %d", len(bundle.AlwaysChunks))
	}
	if !strings.Contains(bundle.AlwaysChunks[0], "[STATUS: INCOMPLETE_RULESET — PART 1 OF") {
		t.Errorf("expected chunk 1 to carry INCOMPLETE_RULESET barrier header")
	}
	if !strings.Contains(bundle.AlwaysChunks[0], RuntimeStateSlot) {
		t.Errorf("expected chunk 1 to reserve RuntimeStateSlot")
	}

	joinedAlways := strings.Join(bundle.AlwaysChunks, "\n")
	if strings.Contains(joinedAlways, "仅供开发者阅读") || strings.Contains(joinedAlways, "# 模板正文") {
		t.Errorf("always payload must exclude source/README.md and on_demand body text")
	}
	for _, want := range []string{
		"[DOC: rules/finance/audit.md]",
		"[DOC: custom/pinned.md]",
		"--agent --ap-doc templates/out.md --k=a1b2c3d4",
		"--agent --ap-doc templates/schema.json --k=a1b2c3d4",
		"--agent --ap-doc references/terms.md --k=a1b2c3d4",
		"Purpose: 标准审计报告模板",
		"Trigger: 生成最终报告前拉取",
	} {
		if !strings.Contains(joinedAlways, want) {
			t.Errorf("expected always payload to contain %q, got:\n%s", want, joinedAlways)
		}
	}
}
