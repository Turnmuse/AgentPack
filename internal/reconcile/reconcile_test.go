package reconcile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentpack/internal/config"
)

func TestManagedPreservesOutsideContentAndDriftChecksSource(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("rec-test")
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	// 1. 首次生成受管文件（AGENTS.md + CLAUDE.md + .agents/AGENTS.md）
	rep1 := ReconcileManagedOnly(tmp, "rec-test")
	if rep1.HasFatal() {
		t.Fatalf("unexpected fatal in ReconcileManagedOnly: %+v", rep1.FatalItems())
	}
	for _, p := range []string{"AGENTS.md", "CLAUDE.md", ".agents/AGENTS.md"} {
		if _, err := os.Stat(filepath.Join(tmp, filepath.FromSlash(p))); err != nil {
			t.Fatalf("expected managed file %s to be created: %v", p, err)
		}
	}

	// 2. 在受管标记外部追加自定义内容，并故意篡改标记内部内容，验证修复时保留标记外内容
	agentsPath := filepath.Join(tmp, "AGENTS.md")
	orig, _ := os.ReadFile(agentsPath)
	tampered := strings.Replace(string(orig), "开发者工作区入口", "被篡改的标题", 1) + "\n## 开发者在标记外自由追加的自定义说明\n- 保留我（即使正文中提到 `<!-- AGENTPACK:MANAGED:END -->` 也不会误判）\n"
	_ = os.WriteFile(agentsPath, []byte(tampered), 0644)

	// 准备合规的 memory.md、docs/INDEX.md 与漏登记了 source/rules/new.md 的 llms.txt
	_ = os.MkdirAll(filepath.Join(tmp, "source", "rules"), 0755)
	_ = os.WriteFile(filepath.Join(tmp, "source", "rules", "new.md"), []byte("# 新规则\n1. 条款"), 0644)
	_ = os.WriteFile(filepath.Join(tmp, ".agents", "memory.md"), []byte("---\ntitle: mem\napplies_to: [\"**/*\"]\npriority: should\nupdated: 2026-12-12 19:00\n---\n\n## 偏好与约定\n- a\n\n## 历史避坑\n- b\n\n## 已废弃规则\n- c\n"), 0644)
	_ = os.WriteFile(filepath.Join(tmp, ".agents", "llms.txt"), []byte("agentpack.json｜配置｜读\n"), 0644)

	rep2 := RunDeveloperWorkspace(tmp, "rec-test")
	repairedRaw, _ := os.ReadFile(agentsPath)
	repairedStr := string(repairedRaw)
	if strings.Contains(repairedStr, "被篡改的标题") {
		t.Errorf("managed block should have been reset to canonical text")
	}
	if !strings.Contains(repairedStr, "## 开发者在标记外自由追加的自定义说明") {
		t.Errorf("custom content outside managed markers must be preserved, got:\n%s", repairedStr)
	}

	foundLlmsDrift := false
	for _, f := range rep2.ActionItems() {
		if f.Code == "LLMS_DRIFT" && strings.Contains(f.Message, "source/rules/new.md") {
			foundLlmsDrift = true
		}
		if f.Code == "MEMORY_STALE" {
			t.Errorf("MEMORY_STALE should no longer be triggered by mere file timestamps")
		}
	}
	if !foundLlmsDrift {
		t.Errorf("expected LLMS_DRIFT to detect unregistered source/rules/new.md, got: %+v", rep2.ActionItems())
	}
}

func TestConflictCheckWhitelistAndPublicAssets(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("whitelist-test")
	cfg.CheckWhitelist = []string{"custom-scripts"}
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	_ = os.MkdirAll(filepath.Join(tmp, "source"), 0755)
	_ = os.MkdirAll(filepath.Join(tmp, ".agents"), 0755)

	// 1. 非白名单目录（如 _references/）包含分割线/冲突标记，不应被误报
	refDir := filepath.Join(tmp, "_references", "repos", "hyperframes")
	_ = os.MkdirAll(refDir, 0755)
	_ = os.WriteFile(filepath.Join(refDir, "shaders.THIRD-PARTY-LICENSES.txt"), []byte("=======\nMIT License\n"), 0644)

	if findings := checkGitConflictMarkers(tmp); len(findings) != 0 {
		t.Fatalf("expected non-whitelisted _references/ to be ignored, got: %+v", findings)
	}

	// 2. public-assets 声明的目录自动进入白名单，若含冲突标记必须拦截
	sharedDir := filepath.Join(tmp, "shared-assets")
	_ = os.MkdirAll(sharedDir, 0755)
	_ = os.WriteFile(filepath.Join(sharedDir, "license.txt"), []byte("<<<<<<< HEAD\nfoo\n"), 0644)
	_ = os.WriteFile(filepath.Join(tmp, "public-assets"), []byte("shared-assets/\n"), 0644)

	// 3. agentpack.json checkWhitelist 声明的目录也必须扫描
	customDir := filepath.Join(tmp, "custom-scripts")
	_ = os.MkdirAll(customDir, 0755)
	_ = os.WriteFile(filepath.Join(customDir, "helper.py"), []byte(">>>>>>> main\n"), 0644)

	findings := checkGitConflictMarkers(tmp)
	foundPublic := false
	foundCustom := false
	for _, f := range findings {
		if f.Code == "GIT_CONFLICT_MARKER" && f.Path == "shared-assets/license.txt" {
			foundPublic = true
		}
		if f.Code == "GIT_CONFLICT_MARKER" && f.Path == "custom-scripts/helper.py" {
			foundCustom = true
		}
	}
	if !foundPublic || !foundCustom {
		t.Fatalf("expected both public-assets and checkWhitelist conflicts to be caught, got: %+v", findings)
	}
}
