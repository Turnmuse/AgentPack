package payload

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentpack/internal/config"
)

func TestExtractPathCandidatesUnified(t *testing.T) {
	md := strings.Join([]string{
		"# 标题",
		"1. 链接：[规则](rules/core.md)",
		"2. 行内命令：`node .agents/tools/helper.mjs`",
		"3. 裸相对路径：请参考 ../shared/guide.md 以及 .agents/资产/分镜模板.md。",
		"4. 裸源码路径：source/starters/README.md",
		"5. 已改写标记不应重复扫：[DOC: rules/core.md]",
	}, "\n")

	candsNoBare := ExtractPathCandidates(md, ".md", "source", false)
	for _, c := range candsNoBare {
		if c.Kind == CandBarePath {
			t.Fatalf("did not expect CandBarePath when includeBarePaths=false, got: %+v", c)
		}
	}

	cands := ExtractPathCandidates(md, ".md", "source", true)
	has := func(kind PathCandidateKind, want string) bool {
		for _, c := range cands {
			if c.Kind == kind && c.Raw == want {
				return true
			}
		}
		return false
	}
	if !has(CandMarkdownLink, "rules/core.md") {
		t.Errorf("expected CandMarkdownLink rules/core.md, got: %+v", cands)
	}
	if !has(CandCommandToken, ".agents/tools/helper.mjs") {
		t.Errorf("expected CandCommandToken .agents/tools/helper.mjs, got: %+v", cands)
	}
	if !has(CandBarePath, "../shared/guide.md") {
		t.Errorf("expected CandBarePath ../shared/guide.md, got: %+v", cands)
	}
	if !has(CandBarePath, ".agents/资产/分镜模板.md") {
		t.Errorf("expected CandBarePath for unquoted Chinese .agents path, got: %+v", cands)
	}
	if !has(CandBarePath, "source/starters/README.md") {
		t.Errorf("expected CandBarePath source/starters/README.md, got: %+v", cands)
	}

	// 非 Markdown 文本（如 .json/.txt）：仅提取裸相对路径
	jsonText := `{"script": "../_personal/secret.py", "doc": "source/tools/run.py"}`
	nonMD := ExtractPathCandidates(jsonText, ".json", "source", true)
	if len(nonMD) < 2 {
		t.Fatalf("expected >=2 bare candidates in .json, got: %+v", nonMD)
	}
}

func TestAssetManifestClassificationAndDevBoundary(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("manifest-demo")
	cfg.StudioCLI.Enabled = true
	cfg.StudioCLI.WebDir = "web"
	cfg.Actions = []config.ActionConfig{{Name: "hello", Entry: "actions/hello.go"}}

	write := func(rel, content string) {
		p := filepath.Join(tmp, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0755)
		_ = os.WriteFile(p, []byte(content), 0644)
	}
	write("source/AGENTS.md", "# 总纲")
	write("source/tools/run.py", "print(1)")
	write("source/web/index.html", "<h1>hi</h1>")
	write("source/actions/hello.go", "package main")
	write("source/templates/orphan.tsx", "export const X = 1")
	write("_personal/local.py", "print(2)")
	write("public-assets", "agent: source/tools/\n")

	pubAssets, err := config.ResolvePublicAssets(tmp, cfg.SourceDir)
	if err != nil {
		t.Fatalf("ResolvePublicAssets failed: %v", err)
	}
	manifest, err := BuildAssetManifest(tmp, cfg, pubAssets)
	if err != nil {
		t.Fatalf("BuildAssetManifest failed: %v", err)
	}
	manifest.PopulateCoreDocTargets(map[string]*DocMeta{"AGENTS.md": {LoadMode: LoadAlways}})

	if got := manifest.ClassifySourceRel("AGENTS.md"); got != AssetCoreDoc {
		t.Errorf("expected AssetCoreDoc, got %v", got)
	}
	if got := manifest.ClassifySourceRel("tools/run.py"); got != AssetPublic {
		t.Errorf("expected AssetPublic, got %v", got)
	}
	if got := manifest.ClassifySourceRel("web/index.html"); got != AssetStudioWeb {
		t.Errorf("expected AssetStudioWeb, got %v", got)
	}
	if got := manifest.ClassifySourceRel("actions/hello.go"); got != AssetAction {
		t.Errorf("expected AssetAction, got %v", got)
	}
	if got := manifest.ClassifySourceRel("templates/orphan.tsx"); got != AssetNone {
		t.Errorf("expected AssetNone, got %v", got)
	}

	if !manifest.IsPackagedDevPath("source/tools/run.py") || !manifest.IsPackagedDevPath("source/AGENTS.md") {
		t.Errorf("expected packaged dev paths to return true")
	}
	if manifest.IsPackagedDevPath("_personal/local.py") {
		t.Errorf("expected _personal/local.py to return false")
	}
}

func TestSingleCharBacktickAndTextFenceManagedRewrite(t *testing.T) {
	docSet := map[string]bool{
		"rules/core.md":                      true,
		"templates/brand-motion-language.md": true,
		"templates/分镜.md":                    true,
	}
	docMode := map[string]string{
		"rules/core.md":                      LoadAlways,
		"templates/brand-motion-language.md": LoadOnDemand,
		"templates/分镜.md":                    LoadOnDemand,
	}
	docID := map[string]string{
		"templates/brand-motion-language.md": "brand-v7gj",
		"templates/分镜.md":                    "templates-mxp7",
	}
	r := NewPathResolver("", "source", docSet, docMode, docID, nil)

	src := strings.Join([]string{
		"先完成第 `0` 节与第 `1` 节，色板由 `templates/brand-motion-language.md` 决定。",
		"```text",
		"工程/<月-日>-<主题>/",
		"├── 方案/ 分镜.md（按 templates/分镜.md）",
		"└── 设计/ safe-area.json（按 templates/brand-motion-language.md）",
		"```",
		"```ts",
		"const sample = 'templates/分镜.md';",
		"```",
	}, "\n")

	got := r.RewriteText(src, "rules/core.md", "k123")
	if !strings.Contains(got, "--agent --ap-doc brand-v7gj --k=k123") {
		t.Errorf("expected inline path after single-char backticks to be rewritten, got:\n%s", got)
	}
	if !strings.Contains(got, "分镜.md（按 --ap-doc templates-mxp7）") {
		t.Errorf("expected managed path in text fence to be rewritten compactly, got:\n%s", got)
	}
	if !strings.Contains(got, "safe-area.json（按 --ap-doc brand-v7gj）") {
		t.Errorf("expected second managed path in text fence to be rewritten, got:\n%s", got)
	}
	if !strings.Contains(got, "工程/<月-日>-<主题>/") {
		t.Errorf("expected non-managed directory tree line to remain intact, got:\n%s", got)
	}
	if !strings.Contains(got, "const sample = 'templates/分镜.md';") {
		t.Errorf("expected ts code fence to remain untouched, got:\n%s", got)
	}
}
