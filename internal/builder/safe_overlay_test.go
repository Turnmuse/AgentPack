package builder

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentpack/internal/config"
)

func TestBuildSafeStagingBackupAndNonDestructiveOverlay(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("safe-overlay-demo")
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	srcAgents := filepath.Join(tmp, "source", "AGENTS.md")
	if err := os.MkdirAll(filepath.Dir(srcAgents), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcAgents, []byte("# 安全覆盖测试 v1\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. 首次构建：尚无旧目录，不产生备份
	res1, err := Build(tmp, Options{Target: "native"})
	if err != nil {
		t.Fatalf("first build failed: %v", err)
	}
	if res1.BackupDir != "" {
		t.Fatalf("expected empty BackupDir on first build, got %q", res1.BackupDir)
	}

	// 在成品目录中模拟用户创建的测试工程与个人笔记
	userProjFile := filepath.Join(res1.ReleaseDir, "工程", "12-08-视频项目", "script.md")
	if err := os.MkdirAll(filepath.Dir(userProjFile), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userProjFile, []byte("30分钟的工作成果"), 0644); err != nil {
		t.Fatal(err)
	}
	userNote := filepath.Join(res1.ReleaseDir, "我的笔记.txt")
	if err := os.WriteFile(userNote, []byte("不要删我"), 0644); err != nil {
		t.Fatal(err)
	}

	// 2. 第二次构建：官方文件更新，用户工程完好保留，.zip 100% 纯净不含用户文件，旧目录完整备份
	if err := os.WriteFile(srcAgents, []byte("# 安全覆盖测试 v2\n"), 0644); err != nil {
		t.Fatal(err)
	}
	res2, err := Build(tmp, Options{Target: "native"})
	if err != nil {
		t.Fatalf("second build failed: %v", err)
	}
	if res2.BackupDir == "" {
		t.Fatalf("expected BackupDir to be set on second build")
	}
	if res2.BuildKey == res1.BuildKey {
		t.Fatalf("expected new BuildKey on second build")
	}

	// 2a. 用户本地文件完好保留在 releaseDir 中
	gotProj, err := os.ReadFile(userProjFile)
	if err != nil || string(gotProj) != "30分钟的工作成果" {
		t.Fatalf("user project file was lost or modified: content=%q err=%v", string(gotProj), err)
	}
	gotNote, err := os.ReadFile(userNote)
	if err != nil || string(gotNote) != "不要删我" {
		t.Fatalf("user note was lost or modified: content=%q err=%v", string(gotNote), err)
	}

	// 2b. 官方文件已更新为新版本（BuildKey 为 res2.BuildKey）
	agents2, err := os.ReadFile(filepath.Join(res2.ReleaseDir, "AGENTS.md"))
	if err != nil || !strings.Contains(string(agents2), res2.BuildKey) {
		t.Fatalf("expected releaseDir/AGENTS.md to be updated with new BuildKey %q", res2.BuildKey)
	}

	// 2c. 整目录备份包含旧官方文件（res1.BuildKey）以及用户的工程文件
	backupAgents, err := os.ReadFile(filepath.Join(res2.BackupDir, "AGENTS.md"))
	if err != nil || !strings.Contains(string(backupAgents), res1.BuildKey) {
		t.Fatalf("expected backup AGENTS.md to contain first build key %q, err=%v", res1.BuildKey, err)
	}
	backupUserProj, err := os.ReadFile(filepath.Join(res2.BackupDir, "工程", "12-08-视频项目", "script.md"))
	if err != nil || string(backupUserProj) != "30分钟的工作成果" {
		t.Fatalf("expected backup to include user project file, got %q err=%v", string(backupUserProj), err)
	}

	// 2d. 成品 .zip 100% 纯净，绝不混入用户的 工程/ 或 我的笔记.txt
	zr, err := zip.OpenReader(res2.ZipPath)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "工程/") || f.Name == "我的笔记.txt" {
			_ = zr.Close()
			t.Fatalf("release zip leaked user local file: %s", f.Name)
		}
	}
	_ = zr.Close()

	// 2e. build/ 下不残留 .staging-* 临时目录
	buildEntries, err := os.ReadDir(filepath.Join(tmp, cfg.ReleaseDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range buildEntries {
		if strings.HasPrefix(e.Name(), ".staging-") {
			t.Fatalf("leftover staging dir found: %s", e.Name())
		}
	}

	// 3. 第三次构建：备份最多保留 1 份，内容滚动更新为第二次构建的快照
	res3, err := Build(tmp, Options{Target: "native"})
	if err != nil {
		t.Fatalf("third build failed: %v", err)
	}
	apEntries, err := os.ReadDir(filepath.Join(tmp, ".agentpack"))
	if err != nil {
		t.Fatal(err)
	}
	if len(apEntries) != 1 || apEntries[0].Name() != "last-build-backup" {
		t.Fatalf("expected exactly 1 rolling backup dir in .agentpack/, got %d entries", len(apEntries))
	}
	backupAgents3, err := os.ReadFile(filepath.Join(res3.BackupDir, "AGENTS.md"))
	if err != nil || !strings.Contains(string(backupAgents3), res2.BuildKey) {
		t.Fatalf("expected rolling backup to contain second build key %q", res2.BuildKey)
	}

	// 4. 构建中途失败（postBuild 报错）：原成品目录与用户工程纹丝不动，临时目录自动清理
	failHook := filepath.Join(tmp, "hooks", "fail.py")
	if err := os.MkdirAll(filepath.Dir(failHook), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(failHook, []byte("import sys; sys.exit(1)\n"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg.Hooks.PostBuild = &config.HookSpec{Script: "hooks/fail.py"}
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(tmp, Options{Target: "native"}); err == nil {
		t.Fatalf("expected build with failing postBuild hook to return error")
	}
	agentsAfterFail, err := os.ReadFile(filepath.Join(res3.ReleaseDir, "AGENTS.md"))
	if err != nil || !strings.Contains(string(agentsAfterFail), res3.BuildKey) {
		t.Fatalf("failed build must not alter existing releaseDir AGENTS.md")
	}
	if raw, err := os.ReadFile(userProjFile); err != nil || string(raw) != "30分钟的工作成果" {
		t.Fatalf("failed build must not alter user project file")
	}
}
