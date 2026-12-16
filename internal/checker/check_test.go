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

	// 支持 source/ 外部路径与 source/ 内部显式路径并存（不同名 -> 通过）
	write("工程/demo.xlsx", "outside-xlsx")
	write("source/AGENTS.md", "# 总纲\n1. 查看 [外部工程](../工程/demo.xlsx) 与 [内部样本](samples/demo.xlsx)。")
	write("public-assets", "工程/\nsource/samples\n")
	rep3, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run mixed outside+inside public-assets failed: %v", err)
	}
	if rep3.HasErrors() {
		t.Errorf("expected zero errors for distinct outside + inside public-assets, got: %+v", rep3.Issues)
	}

	// source/ 内外出现同名目录且在 public-assets 中引用 -> 应报错
	write("source/工程/dup.txt", "inside-dup")
	write("public-assets", "工程/\n")
	rep4, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run ambiguous public-assets failed: %v", err)
	}
	if !rep4.HasErrors() {
		t.Fatalf("expected ERROR when both 工程/ and source/工程/ exist and 工程/ is listed in public-assets")
	}

	// 若未列入 public-assets，则 source/ 内外同名不报错
	write("source/AGENTS.md", "# 总纲\n1. 正常规范。")
	write("source/工程/dup.txt", "normal-data")
	write("public-assets", "")
	rep5, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run unlisted same-name dir failed: %v", err)
	}
	if rep5.HasErrors() {
		t.Errorf("expected zero errors when same-name dir is NOT listed in public-assets, got: %+v", rep5.Issues)
	}

	// 支持 agent: 前缀将仅 AI 使用的脚本/工具放入 .agents/<非保留目录>（不污染用户根目录），同时严禁覆写 .agents/bin
	write("source/tools/qa.mjs", "console.log('ok')")
	write("source/AGENTS.md", "# 总纲\n1. 运行 `tools/qa.mjs`。")
	write("public-assets", "agent: source/tools/\n")
	repAgentOK, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run agent-only public-assets failed: %v", err)
	}
	if repAgentOK.HasErrors() {
		t.Errorf("expected zero errors for agent-only .agents/tools, got: %+v", repAgentOK.Issues)
	}

	write("public-assets", "source/tools/ -> .agents/bin\n")
	repAgentReserved, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run reserved .agents/bin check failed: %v", err)
	}
	if !repAgentReserved.HasErrors() {
		t.Fatalf("expected ERROR when targeting reserved .agents/bin")
	}

	// 验证 hooks.postBuild 指向不存在的脚本或平台专属脚本(.sh)时在 check 阶段直接报错阻断
	write("public-assets", "")
	cfg.Hooks.PostBuild = &config.HookSpec{Script: "hooks/missing.py"}
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save cfg with missing hook: %v", err)
	}
	repHookMissing, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run missing hook check failed: %v", err)
	}
	if !repHookMissing.HasErrors() {
		t.Fatalf("expected ERROR when hooks.postBuild script does not exist")
	}

	write("hooks/only-mac.sh", "#!/bin/sh\necho hi\n")
	cfg.Hooks.PostBuild = &config.HookSpec{Script: "hooks/only-mac.sh"}
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save cfg with .sh hook: %v", err)
	}
	repHookBadExt, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run bad ext hook check failed: %v", err)
	}
	if !repHookBadExt.HasErrors() {
		t.Fatalf("expected ERROR when hooks.postBuild uses platform-specific .sh instead of .py/.mjs/.go")
	}
}

func TestAbsolutePathBlockedAndExternalRefsIgnored(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("abs-chk-pkg")
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	write := func(rel, content string) {
		p := filepath.Join(tmp, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0755)
		_ = os.WriteFile(p, []byte(content), 0644)
	}

	// 1. 合法的外部链接 + GitHub 短仓库名行内代码 + 尖括号/带标题的运行时路径 -> 零误报
	write("source/AGENTS.md", strings.Join([]string{
		"# 总纲",
		"- GitHub 仓库：[workflow-asset-builder](https://github.com/Turnmuse/workflow-asset-builder)",
		"- 短仓库名：`Turnmuse/workflow-asset-builder`",
		"- 工作区指针：[用户工作区](<workspace/my brief.md>)、[用户规则](workspace/AGENTS.user.md \"说明\")",
		"- 合法相对引用：[指南](templates/guide.md)",
	}, "\n"))
	write("source/templates/guide.md", "---\nid: custom-guide\ntitle: 指南\nsummary: 指南模板\nwhen: 需要指南时读取\n---\n# 正文")

	repOK, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run ok case failed: %v", err)
	}
	if repOK.HasErrors() {
		t.Errorf("expected zero errors for external URL and GitHub short repo, got: %+v", repOK.Issues)
	}

	// 2. Markdown 链接使用绝对路径 + 非法显式 id -> 均应报 ERROR
	write("source/AGENTS.md", strings.Join([]string{
		"# 总纲",
		"- POSIX 绝对路径：[本地](/Users/alice/secret.md)",
		"- Windows 绝对路径：[Win](C:\\docs\\a.md)",
		"- file 协议：[File](file:///etc/hosts)",
	}, "\n"))
	write("source/templates/guide.md", "---\nid: bad/id with space\ntitle: 指南\nsummary: 指南模板\nwhen: 需要指南时读取\n---\n# 正文")

	repErr, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run error case failed: %v", err)
	}
	absErrCount := 0
	badIDErr := false
	for _, iss := range repErr.Issues {
		if iss.Level == "ERROR" && strings.Contains(iss.Message, "使用了绝对路径") {
			absErrCount++
		}
		if iss.Level == "ERROR" && strings.Contains(iss.Message, "id:") {
			badIDErr = true
		}
	}
	if absErrCount != 3 {
		t.Errorf("expected 3 absolute-path ERRORs (POSIX, Windows, file://), got %d; issues=%+v", absErrCount, repErr.Issues)
	}
	if !badIDErr {
		t.Errorf("expected ERROR for invalid frontmatter id, got: %+v", repErr.Issues)
	}

	// 3. 两个不同文档声明相同的显式 id（含大小写不敏感）-> 应报 ERROR 阻断
	write("source/AGENTS.md", "# 总纲")
	write("source/templates/guide.md", "---\nid: Shared-ID\ntitle: 指南A\nsummary: 指南模板A\nwhen: 场景A\n---\n# A")
	write("source/templates/guide2.md", "---\nid: shared-id\ntitle: 指南B\nsummary: 指南模板B\nwhen: 场景B\n---\n# B")

	repDup, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run duplicate explicit id failed: %v", err)
	}
	hasDupIDErr := false
	for _, iss := range repDup.Issues {
		if iss.Level == "ERROR" && strings.Contains(iss.Message, "重复冲突") {
			hasDupIDErr = true
		}
	}
	if !hasDupIDErr {
		t.Errorf("expected ERROR for duplicate explicit frontmatter id, got: %+v", repDup.Issues)
	}
}

func TestDevPathBoundaryChecks(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("dev-boundary-pkg")
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	write := func(rel, content string) {
		p := filepath.Join(tmp, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0755)
		_ = os.WriteFile(p, []byte(content), 0644)
	}

	write("source/tools/qa.mjs", "console.log('ok')")
	write("_personal/secret.py", "print('private')")
	write("public-assets", "agent: source/tools/\n")

	// 1. 合规写法：开发态相对路径 + 可自动转换的 source/ 前缀路径 + 运行时白名单 .agents/bin/core-mac & .agents/workspace.json -> 零 ERROR
	write("source/AGENTS.md", strings.Join([]string{
		"# 总纲",
		"- 运行 `./.agents/bin/core-mac --agent run env-check`",
		"- 查看 `.agents/workspace.json`",
		"- 质检：`node tools/qa.mjs` 与 `source/tools/qa.mjs`",
		"- 互引：`source/AGENTS.md`",
		"```bash",
		"node tools/qa.mjs --strict",
		"node source/tools/qa.mjs --strict",
		"```",
	}, "\n"))
	repOK, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run ok failed: %v", err)
	}
	if repOK.HasErrors() {
		t.Errorf("expected zero errors for valid dev paths, resolvable source/ prefixes, and runtime whitelist, got: %+v", repOK.Issues)
	}

	// 2. 违规写法：抢跑 .agents/tools/、无法映射的 source/ 目录或死链、引用未打包本地路径 _personal/secret.py -> 均报 ERROR
	write("source/AGENTS.md", strings.Join([]string{
		"# 总纲",
		"- 行内抢跑：`node .agents/tools/qa.mjs`",
		"- 无法映射的 source 前缀：`source/rules/`",
		"- 未打包本地路径：`python3 _personal/secret.py`",
		"```bash",
		"python3 _personal/secret.py --flag",
		"node .agents/tools/qa.mjs",
		"```",
	}, "\n"))
	repErr, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run error case failed: %v", err)
	}
	var prePackagedErr, sourcePrefixErr, unpackagedErr bool
	for _, iss := range repErr.Issues {
		if iss.Level != "ERROR" {
			continue
		}
		if strings.Contains(iss.Message, "打包后路径") {
			prePackagedErr = true
		}
		if strings.Contains(iss.Message, "无法自动映射为打包资产") {
			sourcePrefixErr = true
		}
		if strings.Contains(iss.Message, "未纳入打包") {
			unpackagedErr = true
		}
	}
	if !prePackagedErr || !sourcePrefixErr || !unpackagedErr {
		t.Errorf("expected prePackagedErr=%v, sourcePrefixErr=%v, unpackagedErr=%v; issues=%+v",
			prePackagedErr, sourcePrefixErr, unpackagedErr, repErr.Issues)
	}
}

func TestBarePathsAndNonMarkdownRelativePathWarnings(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default("warn-paths-pkg")
	if err := config.Save(tmp, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	write := func(rel, content string) {
		p := filepath.Join(tmp, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0755)
		_ = os.WriteFile(p, []byte(content), 0644)
	}

	write("source/AGENTS.md", "# 总纲\n1. 纯文本裸引用 templates/guide.md（未加反引号或链接）。\n2. 复用 `templates/meta.json`。\n")
	write("source/templates/guide.md", "---\ntitle: 指南\nsummary: 标准指南结构与说明\nwhen: 需要指南时\n---\n# 正文")
	write("source/templates/meta.json", `{"secret": "../_personal/local.py"}`)
	write("_personal/local.py", "print(1)")

	rep, err := Run(tmp)
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if rep.HasErrors() {
		t.Fatalf("expected only WARNs (no ERRORs), got: %+v", rep.Issues)
	}
	var bareWarn, nonMDWarn bool
	for _, iss := range rep.Issues {
		if iss.Level != "WARN" {
			continue
		}
		if strings.Contains(iss.Message, "裸写了受管路径") {
			bareWarn = true
		}
		if strings.Contains(iss.File, "meta.json") && strings.Contains(iss.Message, "未纳入打包或 public-assets") {
			nonMDWarn = true
		}
	}
	if !bareWarn || !nonMDWarn {
		t.Errorf("expected bareWarn=%v, nonMDWarn=%v; issues=%+v", bareWarn, nonMDWarn, rep.Issues)
	}
}
