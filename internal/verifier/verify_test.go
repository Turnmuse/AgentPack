package verifier_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentpack/internal/builder"
	"agentpack/internal/config"
	"agentpack/internal/scaffold"
	"agentpack/internal/verifier"
)

func TestVerifyCleanBuildAndDetections(t *testing.T) {
	dir := t.TempDir()
	if err := scaffold.Init(dir, "VerifyDemo"); err != nil {
		t.Fatalf("scaffold.Init failed: %v", err)
	}

	write := func(rel, content string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	write("source/AGENTS.md", "---\ntitle: 总纲\nload: always\n---\n# 总纲\n先看 `rules/core.md`。\n")
	write("source/rules/core.md", "---\ntitle: 核心规范\nload: always\n---\n# 核心规范\n1. 参考 `templates/brief.md`。\n2. 执行 `node .agents/tools/helper.mjs`。\n3. 复用 `templates/components/Card.tsx`。\n")
	write("source/templates/brief.md", "---\ntitle: 简报模板\nload: on_demand\nsummary: 标准简报结构\nwhen: 产出简报时拉取\n---\n# 简报正文\n")
	write("source/tools/helper.mjs", "console.log('ok');\n")
	write("source/templates/components/Card.tsx", "export const Card = () => null;\n")
	write("public-assets", "agent: source/tools/\nsource/templates/components/ -> .agents/components\n")

	// 增加跨平台 postBuild 钩子在成品根目录创建业务目录（测试 core 不误报 NON_EMPTY_PROJECT 且 zip 一致）
	write("hooks/post_build.py", `import os, sys, pathlib
rel = pathlib.Path(sys.argv[1])
out = rel / "projects"
out.mkdir(exist_ok=True)
(out / "README.txt").write_text("projects dir\n", encoding="utf-8")
`)
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Hooks.PostBuild = &config.HookSpec{Script: "hooks/post_build.py"}
	if err := config.Save(dir, cfg); err != nil {
		t.Fatal(err)
	}

	res, err := builder.Build(dir, builder.Options{Target: "native"})
	if err != nil {
		t.Fatalf("builder.Build failed: %v", err)
	}

	// 1. 干净构建 -> verify 必须 0 错误 0 告警
	rep, err := verifier.Run(dir)
	if err != nil {
		t.Fatalf("verifier.Run failed: %v", err)
	}
	if len(rep.Issues) != 0 {
		t.Fatalf("expected 0 verify issues on clean build, got: %+v", rep.Issues)
	}
	if rep.Stats.DroppedSourceFiles != 0 || !rep.Stats.NativeSmokeRan || rep.Stats.VerifiedAlwaysPages == 0 || rep.Stats.VerifiedOnDemand == 0 {
		t.Fatalf("unexpected verify stats: %+v", rep.Stats)
	}
	if rep.Stats.CheckedAssetPaths < 2 {
		t.Fatalf("expected at least 2 checked asset paths (.agents/tools & .agents/components), got %d", rep.Stats.CheckedAssetPaths)
	}

	// 2. 在 source/ 下放入未声明进 public-assets 的 .tsx 组件代码 -> 必须捕获 DROPPED_SOURCE_FILE
	write("source/templates/orphan.tsx", "export const Orphan = () => null;\n")
	rep2, err := verifier.Run(dir)
	if err != nil {
		t.Fatalf("verifier.Run (orphan) failed: %v", err)
	}
	if !hasIssueCode(rep2, "ERROR", "DROPPED_SOURCE_FILE") {
		t.Fatalf("expected ERROR:DROPPED_SOURCE_FILE for orphan.tsx, got: %+v", rep2.Issues)
	}
	_ = os.Remove(filepath.Join(dir, "source", "templates", "orphan.tsx"))

	// 3. 篡改成品目录中 public-assets 拷贝出的文件 -> 必须捕获 PUBLIC_ASSET_HASH_MISMATCH & ZIP_SIZE_MISMATCH
	helperInRel := filepath.Join(res.ReleaseDir, ".agents", "tools", "helper.mjs")
	if err := os.WriteFile(helperInRel, []byte("console.log('tampered-length');\n"), 0644); err != nil {
		t.Fatal(err)
	}
	rep3, err := verifier.Run(dir)
	if err != nil {
		t.Fatalf("verifier.Run (tampered) failed: %v", err)
	}
	if !hasIssueCode(rep3, "ERROR", "PUBLIC_ASSET_HASH_MISMATCH") {
		t.Fatalf("expected ERROR:PUBLIC_ASSET_HASH_MISMATCH, got: %+v", rep3.Issues)
	}

	// 4. 删除成品中被规则引用的 .agents/tools/helper.mjs -> 必须捕获 BROKEN_ASSET_PATH
	_ = os.Remove(helperInRel)
	rep4, err := verifier.Run(dir)
	if err != nil {
		t.Fatalf("verifier.Run (missing asset) failed: %v", err)
	}
	if !hasIssueCode(rep4, "ERROR", "BROKEN_ASSET_PATH") {
		t.Fatalf("expected ERROR:BROKEN_ASSET_PATH, got: %+v", rep4.Issues)
	}
}

func TestVerifyCatchesPrivatePathLeak(t *testing.T) {
	dir := t.TempDir()
	if err := scaffold.Init(dir, "LeakDemo"); err != nil {
		t.Fatalf("scaffold.Init failed: %v", err)
	}
	p := filepath.Join(dir, "source", "AGENTS.md")
	if err := os.WriteFile(p, []byte("---\ntitle: 总纲\nload: always\n---\n# 总纲\n不要忘记参考 `_personal/secret.md`。\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := builder.Build(dir, builder.Options{Target: "native"}); err != nil {
		t.Fatalf("builder.Build failed: %v", err)
	}
	rep, err := verifier.Run(dir)
	if err != nil {
		t.Fatalf("verifier.Run failed: %v", err)
	}
	if !hasIssueCode(rep, "ERROR", "PRIVATE_DIR_LEAK") {
		t.Fatalf("expected ERROR:PRIVATE_DIR_LEAK, got: %+v", rep.Issues)
	}
}

func hasIssueCode(rep *verifier.Report, level, code string) bool {
	for _, iss := range rep.Issues {
		if strings.EqualFold(iss.Level, level) && iss.Code == code {
			return true
		}
	}
	return false
}

func TestVerifyCustomSubdirLeakAndChineseAgentPath(t *testing.T) {
	dir := t.TempDir()
	if err := scaffold.Init(dir, "CustomSubdirDemo"); err != nil {
		t.Fatalf("scaffold.Init failed: %v", err)
	}
	p := filepath.Join(dir, "source", "AGENTS.md")
	content := "---\ntitle: 总纲\nload: always\n---\n# 总纲\n1. 未改写自定义子目录：`source/starters/README.md`。\n2. 不存在的中文资产：.agents/不存在的目录/分镜模板.md。\n"
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := builder.Build(dir, builder.Options{Target: "native"}); err != nil {
		t.Fatalf("builder.Build failed: %v", err)
	}
	rep, err := verifier.Run(dir)
	if err != nil {
		t.Fatalf("verifier.Run failed: %v", err)
	}
	if !hasIssueCode(rep, "ERROR", "RAW_SOURCE_PATH_LEAK") {
		t.Errorf("expected ERROR:RAW_SOURCE_PATH_LEAK for source/starters/README.md, got: %+v", rep.Issues)
	}
	if !hasIssueCode(rep, "ERROR", "BROKEN_ASSET_PATH") {
		t.Errorf("expected ERROR:BROKEN_ASSET_PATH for unquoted Chinese .agents path, got: %+v", rep.Issues)
	}
}

func TestVerifyAllowsPreservedUserFilesInReleaseDir(t *testing.T) {
	dir := t.TempDir()
	if err := scaffold.Init(dir, "UserFilesDemo"); err != nil {
		t.Fatalf("scaffold.Init failed: %v", err)
	}
	res, err := builder.Build(dir, builder.Options{Target: "native"})
	if err != nil {
		t.Fatalf("first build failed: %v", err)
	}

	// 用户在成品目录中新建本地业务工程目录
	userFile := filepath.Join(res.ReleaseDir, "工程", "video-01", "draft.md")
	if err := os.MkdirAll(filepath.Dir(userFile), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userFile, []byte("in-progress"), 0644); err != nil {
		t.Fatal(err)
	}

	// 再次安全覆盖构建 + verify：不应因保留的本地工程触发 ERROR（如 ZIP_MISSING_FILE）
	if _, err := builder.Build(dir, builder.Options{Target: "native"}); err != nil {
		t.Fatalf("second build failed: %v", err)
	}
	rep, err := verifier.Run(dir)
	if err != nil {
		t.Fatalf("verifier.Run failed: %v", err)
	}
	if rep.HasErrors() {
		t.Fatalf("expected 0 verify errors when releaseDir has preserved user files, got: %+v", rep.Issues)
	}
}
