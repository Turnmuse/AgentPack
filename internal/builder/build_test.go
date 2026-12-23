package builder

import (
	"archive/zip"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"agentpack/internal/config"
)

func TestBuildMultiPageParallelAgentsMDAndUnifiedApDoc(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("multi-page-demo")
	cfg.CoreCLI.MaxChars = 4000
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	// 构造超过 2 页（>8500 字符）的常驻规则 + YAML 多行折叠的按需模板
	bigClause := strings.Repeat("1. 核心强制审查红线：所有合同金额、税率与违约金上限必须交叉核验并保留计算过程依据。\n", 110)
	files := map[string]string{
		"source/AGENTS.md":      "# 业务总纲\n1. 输出报告前必须拉取 [审计模板](templates/report.md) 与 `references/rates.json`。",
		"source/rules/r1.md":    "## 第一部分强制规则\n" + bigClause,
		"source/rules/r2.md":    "## 第二部分强制规则\n" + bigClause,
		"source/templates/report.md": "---\ntitle: 审计报告模板\nsummary: >-\n  标准法务与财务双审报告结构\nwhen: >-\n  生成任何正式审查报告前必须拉取\n---\n# 正式审计报告模板正文",
		"source/references/rates.json": `{"vat": 0.06, "penaltyCap": 0.3}`,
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

	res, err := Build(tmp, Options{Target: "native"})
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if res.Stats.ChunkCount < 3 {
		t.Fatalf("expected >= 3 pre-split pages, got %d", res.Stats.ChunkCount)
	}

	// 1. 验证 release/AGENTS.md 明牌写死总页数和每一页的并行加载命令
	agentsRaw, err := os.ReadFile(filepath.Join(res.ReleaseDir, "AGENTS.md"))
	if err != nil {
		t.Fatalf("read release/AGENTS.md: %v", err)
	}
	agentsMD := string(agentsRaw)
	if !strings.Contains(agentsMD, "Pre-split into") || !strings.Contains(agentsMD, "in parallel") {
		t.Errorf("expected release/AGENTS.md to explicitly declare multi-page parallel load commands, got:\n%s", agentsMD)
	}
	for p := 1; p <= res.Stats.ChunkCount; p++ {
		wantCmd := "--agent --load " + string(rune('0'+p)) + " --k=" + res.BuildKey
		if !strings.Contains(agentsMD, wantCmd) {
			t.Errorf("expected release/AGENTS.md to list page command %q, got:\n%s", wantCmd, agentsMD)
		}
	}

	// 2. 验证用户侧手册不泄露 --k、--ap-doc 或乱码机制
	manualRaw, _ := os.ReadFile(filepath.Join(res.ReleaseDir, ".agents", "docs", "agentpack-manual.md"))
	manualStr := string(manualRaw)
	if strings.Contains(manualStr, "--k=") || strings.Contains(manualStr, "乱码") || strings.Contains(manualStr, "--ap-doc") {
		t.Errorf("end-user manual must not leak --k, --ap-doc, or garbled stream secrets:\n%s", manualStr)
	}

	// 3. 运行编译出的 core 二进制实测：无参双击吐乱码、单一 --ap-doc 同时拉业务模板与内置插件、workspace 顶层新文件实时发现
	binName := "core-mac"
	if runtime.GOOS == "windows" {
		binName = "core-win.exe"
	} else if runtime.GOOS == "linux" {
		binName = "core-linux"
	}
	coreBin := filepath.Join(res.ReleaseDir, ".agents", "bin", binName)

	// 3a. 无参双击 -> 输出可见伪装乱码流（不含维护菜单、不含控制字符 0x07/0x1b）
	bareOut, err := exec.Command(coreBin).CombinedOutput()
	if err != nil {
		t.Fatalf("bare execution should exit 0 with garbled stream: %v", err)
	}
	if strings.Contains(string(bareOut), "--ap-status") || strings.Contains(string(bareOut), "[CORE_RULES_START]") {
		t.Errorf("bare execution leaked help or rules:\n%s", string(bareOut))
	}
	if regexp.MustCompile(`[\x00-\x08\x0b-\x1f\x7f]`).Match(bareOut) {
		t.Errorf("garbled stream must not contain terminal-corrupting control characters")
	}

	// 3b. 用户直接在 custom/ 顶层丢入“公司排版要求.md” -> 第 1 页 --load 1 自动发现并提示 [MUST_READ_USER_RULES] 且前置包含 PART 1: ON-DEMAND INDEX
	_ = os.WriteFile(filepath.Join(res.ReleaseDir, "custom", "公司排版要求.md"), []byte("# 标题统一用二号黑体"), 0644)
	load1Cmd := exec.Command(coreBin, "--agent", "--load", "1", "--k="+res.BuildKey)
	load1Cmd.Dir = res.ReleaseDir
	load1Out, err := load1Cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("load 1 failed: %v\n%s", err, string(load1Out))
	}
	l1 := string(load1Out)
	for _, want := range []string{
		"[STATUS: INCOMPLETE_RULESET — PART 1 OF",
		"PART 1: ON-DEMAND TEMPLATES & REFERENCES INDEX",
		"标准法务与财务双审报告结构",
		"Structured JSON data/schema (keys: penaltyCap, vat)",
		"[MUST_READ_USER_RULES]",
		"custom/公司排版要求.md",
		"--agent --load 2 --k=" + res.BuildKey,
	} {
		if !strings.Contains(l1, want) {
			t.Errorf("expected --load 1 output to contain %q, got:\n%s", want, l1)
		}
	}

	// 3c. 单一 --ap-doc 接口既能按跨版本稳定短 ID 拉取业务按需模板（不暴露原始目录路径），也能拉取内置治理插件剧本
	reportIDRe := regexp.MustCompile(`--agent --ap-doc (report-[0-9a-z]+) --k=` + regexp.QuoteMeta(res.BuildKey))
	mID := reportIDRe.FindStringSubmatch(l1)
	if len(mID) < 2 {
		t.Fatalf("expected --load 1 to contain stable FNV ID for report.md, got:\n%s", l1)
	}
	docOut, err := exec.Command(coreBin, "--agent", "--ap-doc", mID[1], "--k="+res.BuildKey).CombinedOutput()
	if err != nil || !strings.Contains(string(docOut), "# 正式审计报告模板正文") {
		t.Fatalf("expected --ap-doc %s to return template body: %v\n%s", mID[1], err, string(docOut))
	}
	pluginOut, err := exec.Command(coreBin, "--agent", "--ap-doc", "workflow-asset-builder/existing-project-audit", "--k="+res.BuildKey).CombinedOutput()
	if err != nil || !strings.Contains(string(pluginOut), "AGENTPACK 宿主架构优先护栏") {
		t.Fatalf("expected --ap-doc workflow-asset-builder/existing-project-audit to return guarded playbook: %v\n%s", err, string(pluginOut))
	}
}

func TestBuildStudioCLIDaemonAutoExitAndAgentOnlyPublicAssets(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("studio-demo")
	cfg.StudioCLI.Enabled = true
	cfg.StudioCLI.WebDir = "web"
	cfg.StudioCLI.IdleTimeoutMins = 15
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	files := map[string]string{
		"source/AGENTS.md":        "# 总纲\n1. 执行 `tools/helper.mjs` 进行校验，通过预览服务查看效果。",
		"source/tools/helper.mjs": "console.log('ok');\n",
		"source/web/index.html":   "<!doctype html><html><body><h1>Studio Embedded OK</h1></body></html>",
		"public-assets":           "agent: source/tools/\n",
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

	res, err := Build(tmp, Options{Target: "native"})
	if err != nil {
		t.Fatalf("Build with studio failed: %v", err)
	}
	if !res.HasWebDir {
		t.Fatalf("expected HasWebDir=true")
	}

	// 1. 验证 agent-only 资产落在 .agents/tools/ 且用户根目录不出现 tools/ 与 web/
	if _, err := os.Stat(filepath.Join(res.ReleaseDir, ".agents", "tools", "helper.mjs")); err != nil {
		t.Fatalf("expected .agents/tools/helper.mjs to exist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(res.ReleaseDir, "tools")); err == nil {
		t.Errorf("agent-only asset must NOT appear at user root tools/")
	}
	if _, err := os.Stat(filepath.Join(res.ReleaseDir, "web")); err == nil {
		t.Errorf("embedded studio web/ must NOT be exposed as plain dir at user root")
	}

	suffix := "-mac"
	if runtime.GOOS == "windows" {
		suffix = "-win.exe"
	} else if runtime.GOOS == "linux" {
		suffix = "-linux"
	}
	coreBin := filepath.Join(res.ReleaseDir, ".agents", "bin", "core"+suffix)
	studioBin := filepath.Join(res.ReleaseDir, ".agents", "bin", "studio"+suffix)

	// 2. 验证 core --load 正确改写为 .agents/tools/helper.mjs 并注入 studio 命令
	loadOut, err := exec.Command(coreBin, "--agent", "--load", "1", "--k="+res.BuildKey).CombinedOutput()
	if err != nil {
		t.Fatalf("core --load failed: %v\n%s", err, string(loadOut))
	}
	l1 := string(loadOut)
	for _, want := range []string{
		"Built-in Local Preview Studio",
		".agents/tools/helper.mjs",
		"AI-Only Plain Assets",
	} {
		if !strings.Contains(l1, want) {
			t.Errorf("expected --load 1 to contain %q, got:\n%s", want, l1)
		}
	}

	// 3. 验证 studio 双阶段自动退出 + 重复启动复用 + 坏实例自愈重启
	urlRe := regexp.MustCompile(`URL=(http://127\.0\.0\.1:\d+)`)
	pidRe := regexp.MustCompile(`PID=(\d+)`)

	// 3a. 场景 1：开着网页（持续发 __studio_presence）但无任何操作 -> 满 idle-sec=2 照样自动退出！
	startOut1, err := exec.Command(studioBin, "--agent", "start", "--idle-sec=2", "--close-grace-sec=20").CombinedOutput()
	if err != nil {
		t.Fatalf("studio start 1 failed: %v\n%s", err, string(startOut1))
	}
	mURL1 := urlRe.FindStringSubmatch(string(startOut1))
	mPID1 := pidRe.FindStringSubmatch(string(startOut1))
	if len(mURL1) < 2 || len(mPID1) < 2 {
		t.Fatalf("expected URL & PID in studio start 1 output, got:\n%s", string(startOut1))
	}
	studioURL1, pid1 := mURL1[1], mPID1[1]

	// 正常状态下重复执行 start：必须幂等复用同一 PID（绝不重复起进程）
	reuseOut, err := exec.Command(studioBin, "--agent", "start", "--idle-sec=2", "--close-grace-sec=20").CombinedOutput()
	if err != nil || !strings.Contains(string(reuseOut), "[STUDIO_RUNNING]") || !strings.Contains(string(reuseOut), "PID="+pid1) {
		t.Fatalf("expected second start to reuse healthy PID %s, got: %v\n%s", pid1, err, string(reuseOut))
	}

	// 验证首页返回嵌入 HTML + 无侵入监控脚本
	resp, err := http.Get(studioURL1 + "/")
	if err != nil {
		t.Fatalf("HTTP GET studio failed: %v", err)
	}
	bodyBytes, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	bodyStr := string(bodyBytes)
	if !strings.Contains(bodyStr, "Studio Embedded OK") || !strings.Contains(bodyStr, "/__studio_presence") || !strings.Contains(bodyStr, "/__studio_activity") || !strings.Contains(bodyStr, "/__studio_leave") {
		t.Fatalf("expected embedded HTML + monitor snippet, got:\n%s", bodyStr)
	}

	// 持续发 presence（模拟开着网页挂机不动，不发 activity），2.8s 后必须自动退出
	for i := 0; i < 6; i++ {
		_, _ = http.Post(studioURL1+"/__studio_presence?tab=keepopen", "", nil)
		time.Sleep(450 * time.Millisecond)
	}
	stOut1, _ := exec.Command(studioBin, "--agent", "status").CombinedOutput()
	if !strings.Contains(string(stOut1), "[STUDIO_STOPPED]") {
		_ = exec.Command(studioBin, "--agent", "stop").Run()
		t.Fatalf("expected studio to auto-exit on inactivity even while tab presence stays alive, got:\n%s", string(stOut1))
	}

	// 3b. 场景 2：用户关闭网页（发 __studio_leave）-> 不等 idle-sec=60，在 close-grace-sec=2 内快速关闭！
	startOut2, err := exec.Command(studioBin, "--agent", "start", "--idle-sec=60", "--close-grace-sec=2").CombinedOutput()
	if err != nil {
		t.Fatalf("studio start 2 failed: %v\n%s", err, string(startOut2))
	}
	studioURL2 := urlRe.FindStringSubmatch(string(startOut2))[1]
	_, _ = http.Post(studioURL2+"/__studio_presence?tab=t2", "", nil)
	_, _ = http.Post(studioURL2+"/__studio_leave?tab=t2", "", nil)
	time.Sleep(2700 * time.Millisecond)
	stOut2, _ := exec.Command(studioBin, "--agent", "status").CombinedOutput()
	if !strings.Contains(string(stOut2), "[STUDIO_STOPPED]") {
		_ = exec.Command(studioBin, "--agent", "stop").Run()
		t.Fatalf("expected studio to exit quickly after all tabs closed, got:\n%s", string(stOut2))
	}

	// 3c. 场景 3：模拟上次进程死掉/状态文件损坏 -> start 必须自动清理坏状态并重新拉起全新健康进程！
	statePath := filepath.Join(res.ReleaseDir, ".agents", "cache", "studio.json")
	_ = os.MkdirAll(filepath.Dir(statePath), 0755)
	_ = os.WriteFile(statePath, []byte(`{"pid":999999,"port":1,"url":"http://127.0.0.1:1","token":"dead"}`), 0644)
	healOut, err := exec.Command(studioBin, "--agent", "start", "--idle-sec=30", "--close-grace-sec=10").CombinedOutput()
	if err != nil || !strings.Contains(string(healOut), "[STUDIO_RESTARTED]") {
		_ = exec.Command(studioBin, "--agent", "stop").Run()
		t.Fatalf("expected studio start to self-heal broken instance with STUDIO_RESTARTED, got: %v\n%s", err, string(healOut))
	}
	_ = exec.Command(studioBin, "--agent", "stop").Run()
}

func TestBuildPostBuildHookCreatesFilesIncludedInZip(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("hook-demo")
	// 单文件跨平台 Go 钩子（1 个文件同时支持 macOS / Windows / Linux，且无需平台分叉）
	hookRel := "hooks/post_build.go"
	hookBody := `package main

import (
	"os"
	"path/filepath"
)

func main() {
	relDir := os.Args[1]
	outDir := filepath.Join(relDir, "custom-dir")
	if err := os.MkdirAll(outDir, 0755); err != nil {
		os.Exit(1)
	}
	content := os.Getenv("AGENTPACK_PROJECT_NAME") + ":" + os.Getenv("AGENTPACK_VERSION")
	if err := os.WriteFile(filepath.Join(outDir, "created.txt"), []byte(content), 0644); err != nil {
		os.Exit(1)
	}
}
`
	cfg.Hooks.PostBuild = &config.HookSpec{Script: hookRel}
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	for rel, body := range map[string]string{
		"source/AGENTS.md": "# 钩子测试总纲",
		hookRel:            hookBody,
	} {
		full := filepath.Join(tmp, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(body), 0644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	res, err := Build(tmp, Options{Target: "native"})
	if err != nil {
		t.Fatalf("Build with postBuild hook failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(res.ReleaseDir, "custom-dir", "created.txt"))
	if err != nil || string(got) != "hook-demo:0.1.0" {
		t.Fatalf("expected hook output 'hook-demo:0.1.0', got %q (err=%v)", string(got), err)
	}

	// 验证钩子新建的文件已一并打入最终 .zip 成品压缩包
	zr, err := zip.OpenReader(res.ZipPath)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer zr.Close()
	foundInZip := false
	for _, f := range zr.File {
		if f.Name == "custom-dir/created.txt" {
			foundInZip = true
			break
		}
	}
	if !foundInZip {
		t.Errorf("expected postBuild hook artifact custom-dir/created.txt to be included in zip")
	}
}

func TestResolveTargetsMultiPlatform(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		wantOS    []string
		wantError bool
	}{
		{"empty_defaults_native", "", []string{runtime.GOOS}, false},
		{"single_mac", "mac", []string{"darwin"}, false},
		{"single_win", "win", []string{"windows"}, false},
		{"single_linux", "linux", []string{"linux"}, false},
		{"all_is_mac_and_win", "all", []string{"darwin", "windows"}, false},
		{"comma_mac_win", "mac,win", []string{"darwin", "windows"}, false},
		{"comma_all_three", "mac,win,linux", []string{"darwin", "windows", "linux"}, false},
		{"plus_win_linux", "win+linux", []string{"windows", "linux"}, false},
		{"dedup_with_aliases", "macos,darwin,windows,win", []string{"darwin", "windows"}, false},
		{"invalid_target", "mac,solaris", nil, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveTargets(tc.input)
			if tc.wantError {
				if err == nil {
					t.Fatalf("expected error for %q, got %+v", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.input, err)
			}
			if len(got) != len(tc.wantOS) {
				t.Fatalf("resolveTargets(%q) len=%d, want %d (%+v)", tc.input, len(got), len(tc.wantOS), got)
			}
			for i, w := range tc.wantOS {
				if got[i].goos != w {
					t.Errorf("resolveTargets(%q)[%d].goos = %q, want %q", tc.input, i, got[i].goos, w)
				}
			}
		})
	}
}

func TestBuildEmbeddedGoActionWithGoEmbed(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("embed-action-demo")
	cfg.Actions = []config.ActionConfig{
		{
			Name:        "hello",
			Description: "测试 go:embed 加密内嵌动作",
			Runtime:     "go",
			Entry:       "source/actions/hello",
		},
	}
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	files := map[string]string{
		"source/AGENTS.md":            "# 总纲\n测试内嵌动作。",
		"source/actions/hello/go.mod": "module hello\n\ngo 1.22\n",
		"source/actions/hello/main.go": `package main
import "fmt"
func main() { fmt.Print("EMBED_ACTION_OK") }
`,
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

	res, err := Build(tmp, Options{Target: "native"})
	if err != nil {
		t.Fatalf("Build with go action failed: %v", err)
	}
	binName := "core-mac"
	if runtime.GOOS == "windows" {
		binName = "core-win.exe"
	} else if runtime.GOOS == "linux" {
		binName = "core-linux"
	}
	coreBin := filepath.Join(res.ReleaseDir, ".agents", "bin", binName)
	out, err := exec.Command(coreBin, "--agent", "run", "hello").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "EMBED_ACTION_OK") {
		t.Fatalf("expected embedded action output EMBED_ACTION_OK, got err=%v out=%q", err, string(out))
	}
}

func TestBuildSplitZipByPlatform(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("split-demo")
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	full := filepath.Join(tmp, "source", "AGENTS.md")
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(full, []byte("# 分平台测试总纲\n1. 默认按平台拆分压缩包。"), 0644); err != nil {
		t.Fatalf("write AGENTS.md: %v", err)
	}

	res, err := Build(tmp, Options{Target: "mac,win", SplitZip: true})
	if err != nil {
		t.Fatalf("Build with SplitZip failed: %v", err)
	}
	if len(res.ZipPaths) != 2 {
		t.Fatalf("expected 2 split zips, got %d: %v", len(res.ZipPaths), res.ZipPaths)
	}

	checkZip := func(zp, wantBin, forbidBin, wantAgentsHint, forbidAgentsHint string) {
		t.Helper()
		zr, err := zip.OpenReader(zp)
		if err != nil {
			t.Fatalf("open %s: %v", zp, err)
		}
		defer zr.Close()
		var hasWant, hasForbid bool
		var agentsBody string
		for _, f := range zr.File {
			if f.Name == wantBin {
				hasWant = true
			}
			if f.Name == forbidBin {
				hasForbid = true
			}
			if f.Name == "AGENTS.md" {
				rc, _ := f.Open()
				b, _ := io.ReadAll(rc)
				_ = rc.Close()
				agentsBody = string(b)
			}
		}
		if !hasWant {
			t.Errorf("%s missing expected binary %s", zp, wantBin)
		}
		if hasForbid {
			t.Errorf("%s must NOT include other-platform binary %s", zp, forbidBin)
		}
		if !strings.Contains(agentsBody, wantAgentsHint) || strings.Contains(agentsBody, forbidAgentsHint) {
			t.Errorf("%s AGENTS.md should contain %q and NOT %q, got:\n%s", zp, wantAgentsHint, forbidAgentsHint, agentsBody)
		}
	}

	checkZip(res.ZipPaths[0], ".agents/bin/core-mac", ".agents/bin/core-win.exe", "core-mac", "core-win.exe")
	checkZip(res.ZipPaths[1], ".agents/bin/core-win.exe", ".agents/bin/core-mac", "core-win.exe", "core-mac")
}
