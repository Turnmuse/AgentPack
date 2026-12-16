package reconcile

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"agentpack/internal/config"
	"agentpack/internal/payload"
)

// ============================================================================
// 漂移与完整性检测模块（Drift & Integrity Detection）
//
// 职责边界：
// - 只读扫描，不代替人类或 AI 编造语义内容（如记忆正文、文件一句话说明或 Git 提交信息）。
// - 阻断级错误（SeverityFatal）：发现即中止命令执行，例如 agentpack.json 损坏、未清理的 Git 冲突标记。
// - 行动提示级漂移（SeverityActionRequired）：100% 检出 AI 容易遗忘的维护项，输出结构化信号与明确
//   NextStep，督促 AI 立刻执行下一步并汇报用户：
//     1. 根目录 AGENTS.md 精简度校验（≤ 300 行）；
//     2. .agents/memory.md 时间戳精度（必须为 YYYY-MM-DD HH:MM）与过期漂移检测；
//     3. .agents/llms.txt 双向校验（死链 + 核心文件漏登记）；
//     4. .agents/docs/INDEX.md 双向校验（断链 + 文档漏收录）及 .agents/docs/*.md frontmatter 时分校验；
//     5. Git 协同状态只读巡检（未提交变更 + 本地领先/落后上游提交数，完全取代 Python 版 git_guard.py）。
// ============================================================================

var (
	// 强制要求 memory.md 与 docs frontmatter 的 updated 字段精确到分钟（YYYY-MM-DD HH:MM）
	memoryUpdatedLineRe = regexp.MustCompile(`(?m)^updated:\s*(.+?)\s*$`)
	dateTimeMinuteRe    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}(?::\d{2})?$`)
	frontmatterBlockRe  = regexp.MustCompile(`(?s)^---\n(.*?)\n---\n`)
	requiredFMKeys      = []string{"title:", "applies_to:", "priority:", "updated:"}
	mdLinkRe            = regexp.MustCompile(`\[[^\]]+\]\(([^)]+)\)`)
	codeFenceRe         = regexp.MustCompile("(?s)```.*?```")
	conflictPrefixes    = []string{"<<<<<<<", "=======", ">>>>>>>"}
	driftSkipDirs       = map[string]bool{
		".git": true, ".venv": true, "venv": true, "node_modules": true,
		"__pycache__": true, "release": true, "dist": true, "custom": true, "workspace": true,
	}
	driftTextExts = map[string]bool{
		".md": true, ".txt": true, ".json": true, ".py": true,
		".go": true, ".yaml": true, ".yml": true, ".toml": true,
	}
)

// runDriftChecks 执行工作区全量只读完整性与漂移检测
func runDriftChecks(projectDir string) []Finding {
	var findings []Finding
	findings = append(findings, checkConfigIntegrity(projectDir)...)
	findings = append(findings, checkGitConflictMarkers(projectDir)...)
	findings = append(findings, checkAgentsLineCount(projectDir)...)
	findings = append(findings, checkMemoryMD(projectDir)...)
	findings = append(findings, checkLlmsTxt(projectDir)...)
	findings = append(findings, checkDocsIndex(projectDir)...)
	findings = append(findings, checkDocsFrontmatter(projectDir)...)
	findings = append(findings, checkGitStatus(projectDir)...)
	return findings
}

// checkAgentsLineCount 检查根目录 AGENTS.md 是否保持精简（≤ 300 行，防止长文污染首轮上下文）
func checkAgentsLineCount(projectDir string) []Finding {
	raw, err := os.ReadFile(filepath.Join(projectDir, "AGENTS.md"))
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	if len(lines) > 300 {
		return []Finding{{
			Phase:    PhaseDriftCheck,
			Code:     "AGENTS_TOO_LONG",
			Path:     "AGENTS.md",
			Action:   ActionDriftDetected,
			Severity: SeverityActionRequired,
			Message:  fmt.Sprintf("根目录 AGENTS.md 共 %d 行，超过 300 行精简上限", len(lines)),
			NextStep: "请将非核心长篇细节下沉到 .agents/docs/，仅在 AGENTS.md 保留地图与硬规则。",
		}}
	}
	return nil
}

// checkConfigIntegrity 校验 agentpack.json 是否存在且为合法 JSON（损坏直接阻断执行）
func checkConfigIntegrity(projectDir string) []Finding {
	cfgPath := filepath.Join(projectDir, "agentpack.json")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return []Finding{{
			Phase:    PhaseDriftCheck,
			Code:     "CONFIG_MISSING",
			Path:     "agentpack.json",
			Action:   ActionFatalError,
			Severity: SeverityFatal,
			Message:  fmt.Sprintf("无法读取工作区核心配置文件 agentpack.json：%v", err),
			NextStep: "请确认当前目录为有效的 AgentPack 开发者工作区，或先运行 `agentpack init`。",
		}}
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return []Finding{{
			Phase:    PhaseDriftCheck,
			Code:     "CONFIG_CORRUPT",
			Path:     "agentpack.json",
			Action:   ActionFatalError,
			Severity: SeverityFatal,
			Message:  fmt.Sprintf("agentpack.json 格式损坏（非法 JSON）：%v", err),
			NextStep: "请先修复 agentpack.json 的 JSON 语法错误，再继续执行命令。",
		}}
	}
	return nil
}

// checkGitConflictMarkers 采用白名单机制扫描真正参与 AgentPack 运行与打包的文本资产，发现未清理的 Git 合并冲突标记直接阻断
func checkGitConflictMarkers(projectDir string) []Finding {
	sourceDir := "source"
	var cfg *config.Config
	if loaded, err := config.Load(projectDir); err == nil && loaded != nil {
		cfg = loaded
		if normSrc := config.NormalizePublicAssetPath(cfg.SourceDir); normSrc != "" {
			sourceDir = normSrc
		}
	}

	var targets []string
	seenTargets := map[string]bool{}
	addTarget := func(absPath string) {
		if absPath == "" {
			return
		}
		clean := filepath.Clean(absPath)
		if rel, err := filepath.Rel(projectDir, clean); err != nil || strings.HasPrefix(rel, "..") {
			return
		}
		if !seenTargets[clean] {
			seenTargets[clean] = true
			targets = append(targets, clean)
		}
	}
	addRelTarget := func(relPath string) {
		norm := config.NormalizePublicAssetPath(relPath)
		if norm == "" || strings.HasPrefix(norm, "..") {
			return
		}
		addTarget(filepath.Join(projectDir, filepath.FromSlash(norm)))
	}

	// 1. 核心受管入口与标准工作区资产
	for _, coreRel := range []string{"AGENTS.md", "CLAUDE.md", "agentpack.json", "public-assets", ".agents", sourceDir} {
		addRelTarget(coreRel)
	}

	// 2. 自动纳入 public-assets 清单解析出的明文资产路径
	if assets, err := config.ResolvePublicAssets(projectDir, sourceDir); err == nil {
		for _, asset := range assets {
			if !asset.Missing && asset.FromAbs != "" {
				addTarget(asset.FromAbs)
			}
		}
	}

	// 3. 纳入动作脚本入口、构建钩子与用户在 agentpack.json 中显式配置的 checkWhitelist
	if cfg != nil {
		for _, act := range cfg.Actions {
			addRelTarget(act.Entry)
		}
		if cfg.Hooks.PostBuild != nil {
			for _, hs := range cfg.Hooks.PostBuild.AllScripts() {
				addRelTarget(hs)
			}
		}
		for _, w := range cfg.CheckWhitelist {
			addRelTarget(w)
		}
	}

	var findings []Finding
	scannedFiles := map[string]bool{}
	scanFile := func(path string) {
		clean := filepath.Clean(path)
		if scannedFiles[clean] {
			return
		}
		scannedFiles[clean] = true

		base := filepath.Base(clean)
		if base == "check_project.py" {
			return
		}
		if !driftTextExts[strings.ToLower(filepath.Ext(base))] {
			return
		}
		raw, err := os.ReadFile(clean)
		if err != nil {
			return
		}
		lines := strings.Split(string(raw), "\n")
		for idx, line := range lines {
			trimmed := strings.TrimLeft(line, " \t")
			for _, prefix := range conflictPrefixes {
				if strings.HasPrefix(trimmed, prefix) {
					rel, _ := filepath.Rel(projectDir, clean)
					findings = append(findings, Finding{
						Phase:    PhaseDriftCheck,
						Code:     "GIT_CONFLICT_MARKER",
						Path:     filepath.ToSlash(rel),
						Action:   ActionFatalError,
						Severity: SeverityFatal,
						Message:  fmt.Sprintf("第 %d 行存在未清理的 Git 合并冲突标记（%s），继续构建或运行将导致规则损坏", idx+1, prefix),
						NextStep: "请立即解决冲突并清理所有冲突标记后再重新执行命令。",
					})
					return
				}
			}
		}
	}

	for _, target := range targets {
		info, err := os.Stat(target)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			scanFile(target)
			continue
		}
		_ = filepath.WalkDir(target, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if d.IsDir() {
				if driftSkipDirs[d.Name()] {
					return filepath.SkipDir
				}
				rel, _ := filepath.Rel(projectDir, path)
				slash := filepath.ToSlash(rel)
				if slash == ".agents/bin" || slash == ".agents/cache" || slash == ".agents/logs" {
					return filepath.SkipDir
				}
				return nil
			}
			scanFile(path)
			return nil
		})
	}
	return findings
}

// checkMemoryMD 校验 .agents/memory.md 的结构与时间精度合规性（不采用草率的 10 分钟时钟催更，避免制造无效流水账）
func checkMemoryMD(projectDir string) []Finding {
	relPath := ".agents/memory.md"
	absPath := filepath.Join(projectDir, filepath.FromSlash(relPath))
	if _, err := os.Stat(absPath); err != nil {
		if os.IsNotExist(err) {
			return []Finding{{
				Phase:    PhaseDriftCheck,
				Code:     "MEMORY_MISSING",
				Path:     relPath,
				Action:   ActionDriftDetected,
				Severity: SeverityActionRequired,
				Message:  "缺少长期记忆文件 .agents/memory.md",
				NextStep: "请补建 .agents/memory.md 并在 YAML frontmatter 中写入精确到分钟的 `updated: YYYY-MM-DD HH:MM`。",
			}}
		}
		return nil
	}

	raw, err := os.ReadFile(absPath)
	if err != nil {
		return nil
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	var findings []Finding

	// 1. 校验 YAML frontmatter 与 updated 时分精度
	m := memoryUpdatedLineRe.FindStringSubmatch(content)
	if len(m) < 2 {
		findings = append(findings, Finding{
			Phase:    PhaseDriftCheck,
			Code:     "MEMORY_TIME_FORMAT",
			Path:     relPath,
			Action:   ActionDriftDetected,
			Severity: SeverityActionRequired,
			Message:  ".agents/memory.md 缺少 `updated: YYYY-MM-DD HH:MM` 时间戳字段",
			NextStep: "请在 .agents/memory.md 顶部 YAML frontmatter 中补充精确到分钟的 `updated: YYYY-MM-DD HH:MM`。",
		})
	} else {
		val := strings.Trim(strings.TrimSpace(m[1]), `"'`)
		if !dateTimeMinuteRe.MatchString(val) {
			findings = append(findings, Finding{
				Phase:    PhaseDriftCheck,
				Code:     "MEMORY_TIME_FORMAT",
				Path:     relPath,
				Action:   ActionDriftDetected,
				Severity: SeverityActionRequired,
				Message:  fmt.Sprintf(".agents/memory.md 的 updated 值 %q 未精确到时分（要求格式 YYYY-MM-DD HH:MM）", val),
				NextStep: fmt.Sprintf("请将 .agents/memory.md 的 updated 字段及新增记录时间统一更新为 `YYYY-MM-DD HH:MM`（当前参考：%s）。", time.Now().Format("2006-01-02 15:04")),
			})
		}
	}

	// 2. 校验核心记忆分区结构未被破坏（至少保留偏好/约定、避坑/踩坑、废弃/否决三类中的两类二级标题）
	sectionHits := 0
	for _, kw := range []string{"偏好", "避坑", "踩坑", "废弃"} {
		if strings.Contains(content, "## ") && strings.Contains(content, kw) {
			sectionHits++
		}
	}
	if sectionHits < 2 {
		findings = append(findings, Finding{
			Phase:    PhaseDriftCheck,
			Code:     "MEMORY_STRUCTURE_INVALID",
			Path:     relPath,
			Action:   ActionDriftDetected,
			Severity: SeverityActionRequired,
			Message:  ".agents/memory.md 缺少标准核心章节（需保留“偏好与约定”、“历史避坑”、“已废弃规则”结构）",
			NextStep: "请恢复 .agents/memory.md 的核心二级标题结构，确保偏好、避坑与已废弃规则分类清晰。",
		})
	}

	// 3. 防膨胀护栏：超过 250 行提醒精简，防止 AI 把长期记忆写成每日流水账
	lines := strings.Split(content, "\n")
	if len(lines) > 250 {
		findings = append(findings, Finding{
			Phase:    PhaseDriftCheck,
			Code:     "MEMORY_TOO_LONG",
			Path:     relPath,
			Action:   ActionDriftDetected,
			Severity: SeverityActionRequired,
			Message:  fmt.Sprintf(".agents/memory.md 已达 %d 行（超过 250 行精简上限），存在流水账膨胀风险", len(lines)),
			NextStep: "请清理日常流水账，仅保留高价值长期偏好、历史踩坑、被否决方案与已废弃旧规则，并更新 updated 时间。",
		})
	}

	return findings
}

// checkLlmsTxt 对 .agents/llms.txt 执行双向校验（正向查死链 + 反向查漏登记的核心文档）
func checkLlmsTxt(projectDir string) []Finding {
	relPath := ".agents/llms.txt"
	absPath := filepath.Join(projectDir, filepath.FromSlash(relPath))
	raw, err := os.ReadFile(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return []Finding{{
				Phase:    PhaseDriftCheck,
				Code:     "LLMS_MISSING",
				Path:     relPath,
				Action:   ActionDriftDetected,
				Severity: SeverityActionRequired,
				Message:  "缺少 AI 全局文件索引 .agents/llms.txt",
				NextStep: "请补建 .agents/llms.txt 并登记工作区关键文件路径、用途与阅读时机。",
			}}
		}
		return nil
	}

	registered := map[string]bool{}
	var findings []Finding
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	for idx, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		sep := ""
		if strings.Contains(line, "｜") {
			sep = "｜"
		} else if strings.Contains(line, "|") {
			sep = "|"
		}
		if sep == "" {
			continue
		}
		entryPath := strings.Trim(strings.TrimSpace(strings.SplitN(line, sep, 2)[0]), "`")
		if entryPath == "" || strings.HasPrefix(entryPath, "http://") || strings.HasPrefix(entryPath, "https://") {
			continue
		}
		cleanRel := filepath.ToSlash(filepath.Clean(entryPath))
		registered[cleanRel] = true
		if _, statErr := os.Stat(filepath.Join(projectDir, filepath.FromSlash(cleanRel))); statErr != nil {
			findings = append(findings, Finding{
				Phase:    PhaseDriftCheck,
				Code:     "LLMS_BROKEN_LINK",
				Path:     relPath,
				Action:   ActionDriftDetected,
				Severity: SeverityActionRequired,
				Message:  fmt.Sprintf(".agents/llms.txt 第 %d 行指向的路径不存在：%s", idx+1, entryPath),
				NextStep: fmt.Sprintf("请从 .agents/llms.txt 移除或修正失效条目 `%s`；若该文件属于被废弃的旧规则，请同步记入 .agents/memory.md 的“已废弃规则”（含 YYYY-MM-DD HH:MM 时间戳）。", entryPath),
			})
		}
	}

	// 反向检测：检查 .agents/docs/*.md、agentpack.json 以及 source/ 下的正式业务资产是否漏登记
	var unregistered []string
	docsDir := filepath.Join(projectDir, ".agents", "docs")
	_ = filepath.WalkDir(docsDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		if strings.ToLower(filepath.Ext(d.Name())) != ".md" {
			return nil
		}
		rel, _ := filepath.Rel(projectDir, path)
		slash := filepath.ToSlash(rel)
		if !registered[slash] {
			unregistered = append(unregistered, slash)
		}
		return nil
	})

	if cfg, cfgErr := config.Load(projectDir); cfgErr == nil {
		if !registered["agentpack.json"] {
			unregistered = append(unregistered, "agentpack.json")
		}
		if srcRels, srcErr := payload.ListPackableSourceDocs(projectDir, cfg); srcErr == nil {
			srcPrefix := filepath.ToSlash(strings.TrimSuffix(cfg.SourceDir, "/"))
			for _, r := range srcRels {
				fullRel := srcPrefix + "/" + r
				if !registered[fullRel] {
					unregistered = append(unregistered, fullRel)
				}
			}
		}
	}

	sort.Strings(unregistered)
	if len(unregistered) > 0 {
		findings = append(findings, Finding{
			Phase:    PhaseDriftCheck,
			Code:     "LLMS_DRIFT",
			Path:     relPath,
			Action:   ActionDriftDetected,
			Severity: SeverityActionRequired,
			Message:  fmt.Sprintf("发现 %d 份项目文件未登记到 .agents/llms.txt：%s", len(unregistered), strings.Join(unregistered, ", ")),
			NextStep: "请 AI 将上述新增文件按 `路径｜一句话说明｜何时读` 格式补充到 .agents/llms.txt。",
		})
	}

	return findings
}

// checkDocsIndex 对 .agents/docs/INDEX.md 执行双向校验（断链 + .agents/docs/ 下未收录的 .md）
func checkDocsIndex(projectDir string) []Finding {
	docsDir := filepath.Join(projectDir, ".agents", "docs")
	if _, err := os.Stat(docsDir); err != nil {
		return nil
	}

	indexRel := ".agents/docs/INDEX.md"
	indexAbs := filepath.Join(docsDir, "INDEX.md")
	raw, err := os.ReadFile(indexAbs)
	if err != nil {
		if os.IsNotExist(err) {
			return []Finding{{
				Phase:    PhaseDriftCheck,
				Code:     "INDEX_MISSING",
				Path:     indexRel,
				Action:   ActionDriftDetected,
				Severity: SeverityActionRequired,
				Message:  "存在 .agents/docs/ 目录，但缺少总索引 .agents/docs/INDEX.md",
				NextStep: "请补建 .agents/docs/INDEX.md 并收录 .agents/docs/ 下所有文档。",
			}}
		}
		return nil
	}

	cleaned := codeFenceRe.ReplaceAllString(string(raw), "")
	linked := map[string]bool{}
	var findings []Finding
	for _, m := range mdLinkRe.FindAllStringSubmatch(cleaned, -1) {
		target := strings.TrimSpace(m[1])
		if target == "" || strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
			strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") {
			continue
		}
		targetNoAnchor := strings.SplitN(target, "#", 2)[0]
		resolved := filepath.Join(docsDir, filepath.FromSlash(targetNoAnchor))
		if _, statErr := os.Stat(resolved); statErr != nil {
			findings = append(findings, Finding{
				Phase:    PhaseDriftCheck,
				Code:     "INDEX_BROKEN_LINK",
				Path:     indexRel,
				Action:   ActionDriftDetected,
				Severity: SeverityActionRequired,
				Message:  fmt.Sprintf(".agents/docs/INDEX.md 存在无效相对链接：%s", target),
				NextStep: fmt.Sprintf("请修正或删除 .agents/docs/INDEX.md 中的断链 `%s`。", target),
			})
			continue
		}
		if rel, relErr := filepath.Rel(docsDir, resolved); relErr == nil {
			linked[filepath.ToSlash(rel)] = true
		}
	}

	var unindexed []string
	_ = filepath.WalkDir(docsDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		if strings.ToLower(filepath.Ext(d.Name())) != ".md" || strings.EqualFold(d.Name(), "INDEX.md") {
			return nil
		}
		rel, _ := filepath.Rel(docsDir, path)
		slash := filepath.ToSlash(rel)
		if !linked[slash] {
			unindexed = append(unindexed, ".agents/docs/"+slash)
		}
		return nil
	})
	sort.Strings(unindexed)
	if len(unindexed) > 0 {
		findings = append(findings, Finding{
			Phase:    PhaseDriftCheck,
			Code:     "INDEX_DRIFT",
			Path:     indexRel,
			Action:   ActionDriftDetected,
			Severity: SeverityActionRequired,
			Message:  fmt.Sprintf("发现 %d 份文档未收录进 .agents/docs/INDEX.md：%s", len(unindexed), strings.Join(unindexed, ", ")),
			NextStep: "请 AI 将上述文档的相对链接补充到 .agents/docs/INDEX.md。",
		})
	}

	return findings
}

// checkDocsFrontmatter 检查 .agents/docs/ 下所有 .md 是否具备完整 YAML frontmatter 且 updated 精确到 YYYY-MM-DD HH:MM
func checkDocsFrontmatter(projectDir string) []Finding {
	docsDir := filepath.Join(projectDir, ".agents", "docs")
	if _, err := os.Stat(docsDir); err != nil {
		return nil
	}
	var findings []Finding
	_ = filepath.WalkDir(docsDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || strings.ToLower(filepath.Ext(d.Name())) != ".md" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		content := strings.ReplaceAll(string(raw), "\r\n", "\n")
		rel, _ := filepath.Rel(projectDir, path)
		slashRel := filepath.ToSlash(rel)
		fm := frontmatterBlockRe.FindStringSubmatch(content)
		if len(fm) < 2 {
			findings = append(findings, Finding{
				Phase:    PhaseDriftCheck,
				Code:     "DOC_FRONTMATTER_INVALID",
				Path:     slashRel,
				Action:   ActionDriftDetected,
				Severity: SeverityActionRequired,
				Message:  "缺少 YAML frontmatter（需包含 title / applies_to / priority / updated）",
				NextStep: "请为该文档补全 YAML frontmatter，其中 updated 精确到 YYYY-MM-DD HH:MM。",
			})
			return nil
		}
		fmBody := fm[1]
		var missing []string
		for _, k := range requiredFMKeys {
			if !strings.Contains(fmBody, k) {
				missing = append(missing, strings.TrimSuffix(k, ":"))
			}
		}
		if len(missing) > 0 {
			findings = append(findings, Finding{
				Phase:    PhaseDriftCheck,
				Code:     "DOC_FRONTMATTER_INVALID",
				Path:     slashRel,
				Action:   ActionDriftDetected,
				Severity: SeverityActionRequired,
				Message:  fmt.Sprintf("YAML frontmatter 缺少必填字段：%s", strings.Join(missing, ", ")),
				NextStep: "请补全缺失字段，其中 updated 精确到 YYYY-MM-DD HH:MM。",
			})
			return nil
		}
		if m := memoryUpdatedLineRe.FindStringSubmatch(fmBody); len(m) >= 2 {
			val := strings.Trim(strings.TrimSpace(m[1]), `"'`)
			if !dateTimeMinuteRe.MatchString(val) {
				findings = append(findings, Finding{
					Phase:    PhaseDriftCheck,
					Code:     "DOC_FRONTMATTER_INVALID",
					Path:     slashRel,
					Action:   ActionDriftDetected,
					Severity: SeverityActionRequired,
					Message:  fmt.Sprintf("YAML frontmatter 的 updated 值 %q 未精确到时分（要求 YYYY-MM-DD HH:MM）", val),
					NextStep: fmt.Sprintf("请将 %s 的 updated 字段更新为 YYYY-MM-DD HH:MM（参考：%s）。", slashRel, time.Now().Format("2006-01-02 15:04")),
				})
			}
		}
		return nil
	})
	return findings
}

// checkGitStatus 只读巡检 Git 协同状态（未提交变更 + 本地领先/落后上游分支提交数；绝不自动 commit 或 push）
func checkGitStatus(projectDir string) []Finding {
	if _, err := os.Stat(filepath.Join(projectDir, ".git")); err != nil {
		return nil
	}
	if _, err := exec.LookPath("git"); err != nil {
		return nil
	}

	var findings []Finding
	if out, err := exec.Command("git", "-C", projectDir, "status", "--porcelain").Output(); err == nil {
		if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
			changedLines := strings.Split(trimmed, "\n")
			findings = append(findings, Finding{
				Phase:    PhaseDriftCheck,
				Code:     "GIT_DIRTY",
				Path:     ".git",
				Action:   ActionDriftDetected,
				Severity: SeverityActionRequired,
				Message:  fmt.Sprintf("检测到 Git 工作区存在 %d 处未提交变更", len(changedLines)),
				NextStep: "请在完成当前阶段任务后，以通俗语言向开发者汇报改动并询问是否需要提交同步。",
			})
		}
	}

	// 零联网检查本地相对上游追踪分支的领先/落后提交数
	if out, err := exec.Command("git", "-C", projectDir, "rev-list", "--left-right", "--count", "@{u}...HEAD").Output(); err == nil {
		parts := strings.Fields(strings.TrimSpace(string(out)))
		if len(parts) == 2 && (parts[0] != "0" || parts[1] != "0") {
			findings = append(findings, Finding{
				Phase:    PhaseDriftCheck,
				Code:     "GIT_SYNC_DRIFT",
				Path:     ".git",
				Action:   ActionDriftDetected,
				Severity: SeverityActionRequired,
				Message:  fmt.Sprintf("本地分支与远端追踪分支存在同步差异（落后 %s 个提交 / 领先 %s 个未推送提交）", parts[0], parts[1]),
				NextStep: "请提醒开发者按需执行拉取或推送同步（需要协同协议时可运行 `agentpack plugin rules workflow-asset-builder team-git-translator`）。",
			})
		}
	}
	return findings
}
