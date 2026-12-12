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

func TestConfigurableLoadingDirectoriesAndOverride(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("custom-loading-pkg")
	cfg.Loading = config.LoadingConfig{
		Always:   []string{"rules", "policies/core"},
		OnDemand: []string{"templates", "references", "rules/archive"},
	}
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	loaded, err := config.Load(tmp)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	files := map[string]string{
		"source/rules/main.md":              "# 主规范",
		"source/rules/archive/legacy.md":    "---\ntitle: 旧规\nsummary: 历史兼容条款\nwhen: 遇到旧版本项目时读取\n---\n# 旧规",
		"source/policies/core/redline.md":   "# 自定义常驻目录规范",
		"source/policies/core/optional.md":  "---\ntitle: 显式降级\nload: on_demand\nsummary: 可选补充细则\nwhen: 需要补充审查时读取\n---\n# 可选",
		"source/references/pinned-ref.md":   "---\ntitle: 显式升级\nload: always\n---\n# 置顶参考",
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

	bundle, err := Compile(tmp, loaded, "deadbeef")
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}

	wantModes := map[string]string{
		"rules/main.md":             LoadAlways,
		"rules/archive/legacy.md":   LoadOnDemand, // 最长前缀匹配覆盖 rules
		"policies/core/redline.md":  LoadAlways,   // 自定义 always 目录
		"policies/core/optional.md": LoadOnDemand, // 显式 frontmatter load 覆盖 always 目录
		"references/pinned-ref.md":  LoadAlways,   // 显式 frontmatter load 覆盖 onDemand 目录
	}
	for rel, want := range wantModes {
		got := bundle.DocsMeta[rel].LoadMode
		if got != want {
			t.Errorf("%s: expected LoadMode=%s, got %s", rel, want, got)
		}
	}
}

func TestPublicAssetsExclusionAndLinkRewrite(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("pub-assets-pkg")
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	pubTxt := `# 明文资产清单（类 .gitignore 写法）
samples/
brand/guide.pdf # 品牌手册

exports
`
	if err := os.WriteFile(filepath.Join(tmp, config.DefaultPublicAssetsFile), []byte(pubTxt), 0644); err != nil {
		t.Fatalf("write public-assets: %v", err)
	}

	files := map[string]string{
		"source/AGENTS.md":        "# 总纲\n1. 参考 [样例表](samples/demo.csv)、[品牌手册](brand/guide.pdf) 与 `exports/out.json`。",
		"source/samples/demo.csv": "a,b\n1,2\n",
		"source/brand/guide.pdf":  "%PDF-1.4 fake",
		"source/exports/out.json": `{"ready":true}`,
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

	bundle, err := Compile(tmp, cfg, "cafe1234")
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if bundle.Stats.TotalDocs != 1 {
		t.Fatalf("expected only AGENTS.md to be packed (public assets excluded), got TotalDocs=%d (%v)", bundle.Stats.TotalDocs, bundle.Stats.DocPaths)
	}

	joined := strings.Join(bundle.AlwaysChunks, "\n")
	for _, want := range []string{
		"## Public Plain Assets (Workspace Root",
		"- `samples` (read-only plain asset",
		"- `brand/guide.pdf` (read-only plain asset",
		"- `exports` (read-only plain asset",
		"samples/demo.csv",
		"brand/guide.pdf",
		"exports/out.json",
		"明文只读资产",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected always payload to contain %q, got:\n%s", want, joined)
		}
	}
}
