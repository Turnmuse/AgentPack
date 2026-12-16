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
	termsID := bundle.DocIDByRel["references/terms.md"]
	outID := bundle.DocIDByRel["templates/out.md"]
	schemaID := bundle.DocIDByRel["templates/schema.json"]
	if termsID == "" || outID == "" || schemaID == "" {
		t.Fatalf("expected short IDs for all on_demand docs, got: %+v", bundle.DocIDByRel)
	}
	for _, want := range []string{
		"[DOC: rules/finance/audit.md]",
		"[DOC: custom/pinned.md]",
		"--agent --ap-doc " + outID + " --k=a1b2c3d4",
		"--agent --ap-doc " + schemaID + " --k=a1b2c3d4",
		"--agent --ap-doc " + termsID + " --k=a1b2c3d4",
		"Purpose: 标准审计报告模板",
		"Trigger: 生成最终报告前拉取",
	} {
		if !strings.Contains(joinedAlways, want) {
			t.Errorf("expected always payload to contain %q, got:\n%s", want, joinedAlways)
		}
	}
	if strings.Contains(joinedAlways, "--ap-doc templates/out.md") {
		t.Errorf("on_demand CLI commands must use short IDs instead of raw directory paths")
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

func TestPathResolverMultilingualFormatsValidationAndCache(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("i18n-paths-pkg")
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	files := map[string]string{
		"source/AGENTS.md": strings.Join([]string{
			"# 多语言路径与防误判测试",
			"- URL编码中文：[规范](%E5%8F%82%E8%80%83%E8%B5%84%E6%96%99/%E4%B8%AD%E6%96%87%20%E6%8C%87%E5%8D%97.md#sec1)",
			"- 尖括号含空格：[带空格](<参考资料/中文 指南.md> \"标题\")",
			"- 反斜杠与标题：[反斜杠](参考资料\\中文%20指南.md '说明')",
			"- 显式ID引用：[自定义ID](templates/explicit.md)",
			"- 外部与非相对路径绝不误改：`https://github.com/Turnmuse/workflow-asset-builder`、`Turnmuse/workflow-asset-builder`、`/Users/alice/secret.md`、`C:\\docs\\a.md`、`foo/bar/fake.json`",
			strings.Repeat("- 重复引用：`参考资料/中文 指南.md`\n", 100),
		}, "\n"),
		"source/参考资料/中文 指南.md": "---\ntitle: 中文指南\nsummary: 验证中文与空格路径短ID映射\nwhen: 测试多语言路径时拉取\n---\n# 正文\n- 文档间互相引用：[自定义ID](../templates/explicit.md)",
		"source/templates/explicit.md": "---\nid: custom-brief\ntitle: 自定义固定ID文档\nsummary: 验证 frontmatter 显式 id 锁定\nwhen: 测试显式 id 时拉取\n---\n# 显式 ID 正文",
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

	bundle1, err := Compile(tmp, cfg, "99887766")
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	cnID1 := bundle1.DocIDByRel["参考资料/中文 指南.md"]
	if !strings.HasPrefix(cnID1, "d-") || len(cnID1) != 8 {
		t.Fatalf("expected deterministic FNV ID d-xxxxxx for pure Chinese path, got %q", cnID1)
	}
	if bundle1.DocIDByRel["templates/explicit.md"] != "custom-brief" {
		t.Fatalf("expected explicit frontmatter id custom-brief, got %q", bundle1.DocIDByRel["templates/explicit.md"])
	}

	// 新增一个字母序靠前的按需文件，验证原有文件 ID 跨版本 1 对 1 绝对不变
	extraPath := filepath.Join(tmp, "source", "00-aaa.md")
	if err := os.WriteFile(extraPath, []byte("---\ntitle: 新增前置文件\nsummary: 占位\nwhen: 测试稳定性\n---\n# 新增"), 0644); err != nil {
		t.Fatalf("write extra: %v", err)
	}
	bundle2, err := Compile(tmp, cfg, "99887766")
	if err != nil {
		t.Fatalf("Compile 2 failed: %v", err)
	}
	if bundle2.DocIDByRel["参考资料/中文 指南.md"] != cnID1 {
		t.Fatalf("stable ID shifted after adding new file: before=%q after=%q", cnID1, bundle2.DocIDByRel["参考资料/中文 指南.md"])
	}

	joined := strings.Join(bundle1.AlwaysChunks, "\n")
	if strings.Contains(joined, "参考资料/中文 指南.md") {
		t.Errorf("raw Chinese/spaced directory path should be hidden behind stable ID %s", cnID1)
	}
	if count := strings.Count(joined, "--agent --ap-doc "+cnID1+" --k=99887766"); count < 103 {
		t.Errorf("expected all 103+ valid references to rewrite to %s, got %d", cnID1, count)
	}
	// 验证 on_demand 文档内部相互引用也自动完成改写
	foundCrossRef := false
	for _, od := range bundle1.OnDemandDocs {
		if od.ID == cnID1 && strings.Contains(od.Content, "--agent --ap-doc custom-brief --k=99887766") {
			foundCrossRef = true
		}
	}
	if !foundCrossRef {
		t.Errorf("expected cross-reference inside on_demand doc to be rewritten to custom-brief")
	}
	// 外部链接、GitHub 短仓库名、绝对路径、示例伪路径必须原样保留，绝不误改
	for _, untouched := range []string{
		"`https://github.com/Turnmuse/workflow-asset-builder`",
		"`Turnmuse/workflow-asset-builder`",
		"`/Users/alice/secret.md`",
		"`C:\\docs\\a.md`",
		"`foo/bar/fake.json`",
	} {
		if !strings.Contains(joined, untouched) {
			t.Errorf("expected non-relative/external ref %s to remain untouched", untouched)
		}
	}
	// 验证缓存生效：100+ 次重复引用只产生极少量缓存条目
	if len(bundle1.Resolver.resolveCache) > 10 {
		t.Errorf("expected resolver cache to deduplicate repeated refs, got %d entries", len(bundle1.Resolver.resolveCache))
	}
}

func TestPathResolverEdgeCasesAndCaseInsensitiveCollision(t *testing.T) {
	// 1. 显式 ID 大小写不敏感占位：与自动生成的 FNV 短 ID 大小写冲突时，自动 ID 必须确定性退避
	autoID, err := GenerateStableDocID("templates/brief.md", "", nil)
	if err != nil {
		t.Fatalf("GenerateStableDocID auto failed: %v", err)
	}
	used := map[string]bool{}
	explicitUpper := strings.ToUpper(autoID)
	gotExp, err := GenerateStableDocID("templates/other.md", explicitUpper, used)
	if err != nil || gotExp != explicitUpper {
		t.Fatalf("expected explicit ID %q, got %q (err=%v)", explicitUpper, gotExp, err)
	}
	gotFallback, err := GenerateStableDocID("templates/brief.md", "", used)
	if err != nil {
		t.Fatalf("GenerateStableDocID fallback failed: %v", err)
	}
	if strings.EqualFold(gotFallback, explicitUpper) {
		t.Fatalf("auto ID %q must not collide case-insensitively with explicit ID %q", gotFallback, explicitUpper)
	}

	// 2. 尖括号含括号路径 + title、无尖括号含空格路径 + title
	md := strings.Join([]string{
		`- [括号路径](<参考资料/中文 (1).md> "带标题")`,
		`- [空格带标题](参考资料/中文 指南.md "说明")`,
	}, "\n")
	targets := ExtractMarkdownLinkTargets(md)
	if len(targets) != 2 {
		t.Fatalf("expected 2 targets, got %d: %v", len(targets), targets)
	}
	if clean, ok := NormalizeLinkTarget(targets[0]); !ok || clean != "参考资料/中文 (1).md" {
		t.Errorf("unexpected target[0] normalized: ok=%v clean=%q (raw=%q)", ok, clean, targets[0])
	}
	if clean, ok := NormalizeLinkTarget(targets[1]); !ok || clean != "参考资料/中文 指南.md" {
		t.Errorf("unexpected target[1] normalized: ok=%v clean=%q (raw=%q)", ok, clean, targets[1])
	}

	// 3. ParseFrontmatter 兼容 UTF-8 BOM 与仅有 frontmatter（无尾部换行）的文档
	fm, hasFM := ParseFrontmatter("\uFEFF---\nid: bom-doc\nsummary: 仅头部文档\nwhen: 测试边界\n---")
	if !hasFM || fm["id"] != "bom-doc" || fm["summary"] != "仅头部文档" {
		t.Errorf("ParseFrontmatter failed on BOM / no-trailing-newline doc: hasFM=%v fm=%+v", hasFM, fm)
	}
}

func TestCommandTokensAndDirectoryRewriteAgnostic(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("cmd-agnostic-pkg")
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	pubTxt := "agent: source/tools/\nagent: source/starters/\n"
	if err := os.WriteFile(filepath.Join(tmp, config.DefaultPublicAssetsFile), []byte(pubTxt), 0644); err != nil {
		t.Fatalf("write public-assets: %v", err)
	}

	files := map[string]string{
		"source/AGENTS.md": strings.Join([]string{
			"# 多语言命令行与目录前缀自动改写测试",
			"- Python 多空格：`python3   tools/qa.py   --strict`",
			"- uv 等号传参 + 引号含空格：`uv run --script=tools/qa.py --extra=\"tools/my script.py\"`",
			"- Windows 反斜杠 + 串联：`python tools\\qa.py && node tools/run.mjs`",
			"- 独立目录前缀：`starters/remotion/`",
			"- 非受管外部仓不误改：`git clone https://github.com/Turnmuse/workflow-asset-builder` 与 `echo Turnmuse/workflow-asset-builder`",
			"```bash",
			"python3   tools/qa.py   --from-fence",
			"cp -r starters/remotion/ ./out/",
			"```",
			"```python",
			"# 非 Shell 代码块必须原样保留",
			"script = 'tools/qa.py'",
			"```",
		}, "\n"),
		"source/tools/qa.py":              "print('ok')\n",
		"source/tools/my script.py":       "print('space ok')\n",
		"source/tools/run.mjs":            "console.log('ok')\n",
		"source/starters/remotion/app.ts": "export const ok = true;\n",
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

	bundle, err := Compile(tmp, cfg, "cmdkey99")
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	joined := strings.Join(bundle.AlwaysChunks, "\n")

	for _, want := range []string{
		"`python3   .agents/tools/qa.py   --strict`",
		"`uv run --script=.agents/tools/qa.py --extra=\".agents/tools/my script.py\"`",
		"`python .agents/tools/qa.py && node .agents/tools/run.mjs`",
		"`.agents/starters/remotion/`（.agents 内 AI 专用明文资产",
		"`git clone https://github.com/Turnmuse/workflow-asset-builder`",
		"`echo Turnmuse/workflow-asset-builder`",
		"python3   .agents/tools/qa.py   --from-fence",
		"cp -r .agents/starters/remotion/ ./out/",
		"script = 'tools/qa.py'",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected compiled payload to contain %q, got:\n%s", want, joined)
		}
	}
}
