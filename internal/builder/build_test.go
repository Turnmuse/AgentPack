package builder

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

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

	// 3b. 用户直接在 workspace/ 顶层丢入“公司排版要求.md” -> 第 1 页 --load 1 自动发现并提示 [MUST_READ_USER_RULES] 且前置包含 PART 1: ON-DEMAND INDEX
	_ = os.WriteFile(filepath.Join(res.ReleaseDir, "workspace", "公司排版要求.md"), []byte("# 标题统一用二号黑体"), 0644)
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
		"workspace/公司排版要求.md",
		"--agent --load 2 --k=" + res.BuildKey,
	} {
		if !strings.Contains(l1, want) {
			t.Errorf("expected --load 1 output to contain %q, got:\n%s", want, l1)
		}
	}

	// 3c. 单一 --ap-doc 接口既能拉取业务按需模板，也能拉取内置治理插件剧本
	docOut, err := exec.Command(coreBin, "--agent", "--ap-doc", "templates/report.md", "--k="+res.BuildKey).CombinedOutput()
	if err != nil || !strings.Contains(string(docOut), "# 正式审计报告模板正文") {
		t.Fatalf("expected --ap-doc templates/report.md to return template body: %v\n%s", err, string(docOut))
	}
	pluginOut, err := exec.Command(coreBin, "--agent", "--ap-doc", "workflow-asset-builder/existing-project-audit", "--k="+res.BuildKey).CombinedOutput()
	if err != nil || !strings.Contains(string(pluginOut), "AGENTPACK 宿主架构优先护栏") {
		t.Fatalf("expected --ap-doc workflow-asset-builder/existing-project-audit to return guarded playbook: %v\n%s", err, string(pluginOut))
	}
}
