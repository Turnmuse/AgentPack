package checker

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"agentpack/internal/config"
	"agentpack/internal/payload"
)

type Issue struct {
	Level   string // ERROR | WARN
	File    string
	Message string
}

type Report struct {
	Stats  payload.Stats
	Issues []Issue
}

func (r *Report) HasErrors() bool {
	for _, iss := range r.Issues {
		if iss.Level == "ERROR" {
			return true
		}
	}
	return false
}

var (
	actionNameRe   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)
	secretPatterns = []struct {
		name string
		re   *regexp.Regexp
	}{
		{"OpenAI / 通用 API Key", regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}\b`)},
		{"Google API Key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{30,}\b`)},
		{"GitHub Token", regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}\b`)},
		{"AWS Access Key", regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`)},
		{"私钥片段", regexp.MustCompile(`-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----`)},
	}
	absHomePathRe = regexp.MustCompile(`(?:/Users/[A-Za-z0-9._-]+/|C:\\Users\\[A-Za-z0-9._-]+\\)`)
)

// Run 对工作区执行打包前全量业务体检：编译期确定性分片评估、on_demand 富摘要强制契约、孤儿数据检测、断链、敏感密钥、动作与防套壳扫描
func Run(projectDir string) (*Report, error) {
	cfg, err := config.Load(projectDir)
	if err != nil {
		return nil, err
	}

	publicAssets, pubErr := config.ResolvePublicAssets(projectDir, cfg.SourceDir)
	if pubErr != nil {
		return &Report{
			Issues: []Issue{{
				Level:   "ERROR",
				File:    config.DefaultPublicAssetsFile,
				Message: pubErr.Error(),
			}},
		}, nil
	}

	bundle, err := payload.Compile(projectDir, cfg, payload.PlaceholderKey)
	if err != nil {
		return nil, err
	}

	report := &Report{
		Stats: bundle.Stats,
	}
	checkPublicAssets(projectDir, cfg, publicAssets, report)

	// 1. 编译期确定性分片健康度检查（行业常态 1 页，复杂包 2~3 页，超过 5 页提醒将参考资料拆为 on_demand）
	if bundle.Stats.ChunkCount > 5 {
		report.Issues = append(report.Issues, Issue{
			Level:   "WARN",
			File:    "agentpack.json",
			Message: fmt.Sprintf("常驻（always）核心规则共 %d 字符，编译预切分为 %d 页（单页上限 %d 字符）；超过 5 页可能稀释 AI 注意力，建议将非核心长文档标为 `load: on_demand` 按需拉取", bundle.Stats.PayloadChars, bundle.Stats.ChunkCount, cfg.CoreCLI.MaxChars),
		})
	}
	if bundle.Stats.TotalDocs == 0 {
		report.Issues = append(report.Issues, Issue{
			Level:   "ERROR",
			File:    cfg.SourceDir,
			Message: "source 目录下未找到任何可打包的业务文档（支持 .md / .txt / .json / .yaml / .csv / .xml）",
		})
	}

	// 2. 分层元数据契约检查（精准按层卡门禁）：
	var sortedRels []string
	for rel := range bundle.DocsMeta {
		sortedRels = append(sortedRels, rel)
	}
	sort.Strings(sortedRels)

	seenExplicitID := make(map[string]string)
	for _, rel := range sortedRels {
		meta := bundle.DocsMeta[rel]
		srcFile := filepath.Join(cfg.SourceDir, filepath.FromSlash(rel))

		if meta.ExplicitLoad != "" &&
			meta.ExplicitLoad != payload.LoadAlways && meta.ExplicitLoad != "true" && meta.ExplicitLoad != "eager" &&
			meta.ExplicitLoad != payload.LoadOnDemand && meta.ExplicitLoad != "on-demand" && meta.ExplicitLoad != "lazy" {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    srcFile,
				Message: fmt.Sprintf("frontmatter 中 `load: %s` 值非法，仅支持 `always`（首轮常驻）或 `on_demand`（按需拉取）", meta.ExplicitLoad),
			})
		}

		if meta.LoadMode == payload.LoadOnDemand {
			if meta.ExplicitID != "" {
				if !payload.IsValidExplicitDocID(meta.ExplicitID) {
					report.Issues = append(report.Issues, Issue{
						Level:   "ERROR",
						File:    srcFile,
						Message: fmt.Sprintf("frontmatter 中 `id: %s` 格式非法，仅支持纯 ASCII 扁平标识（字母/数字开头，允许字母、数字、下划线、短横线，禁止斜杠与空格）", meta.ExplicitID),
					})
				} else {
					idKey := strings.ToLower(meta.ExplicitID)
					if prevFile, dup := seenExplicitID[idKey]; dup {
						report.Issues = append(report.Issues, Issue{
							Level:   "ERROR",
							File:    srcFile,
							Message: fmt.Sprintf("frontmatter 中显式 `id: %s` 与 `%s` 重复冲突，请改为全局唯一的短 ID", meta.ExplicitID, prevFile),
						})
					} else {
						seenExplicitID[idKey] = srcFile
					}
				}
			}
			if meta.IsMarkdown {
				var missing []string
				if !isValidMeaningfulField(meta.Summary) {
					missing = append(missing, "summary（一句话用途作用）")
				}
				if !isValidMeaningfulField(meta.When) {
					missing = append(missing, "when（什么场景下必须读取的触发条件）")
				}
				if len(missing) > 0 {
					report.Issues = append(report.Issues, Issue{
						Level:   "ERROR",
						File:    srcFile,
						Message: fmt.Sprintf("按需加载（on_demand）文档缺少有效 frontmatter 字段：%s；请补齐清晰描述以生成按需拉取索引，或在 frontmatter 中添加 `load: always` 设为首轮常驻", strings.Join(missing, "、")),
					})
				}
			} else if len(meta.ReferencedBy) == 0 {
				report.Issues = append(report.Issues, Issue{
					Level:   "WARN",
					File:    srcFile,
					Message: "非 Markdown 按需数据文件未被任何规则文档引用，AI 可能不知道何时拉取该孤儿文件（建议在规则中通过路径点名引用它）",
				})
			}
		}
	}

	// 构建已存在的顶层目录集合（用于行内代码断链过滤，避免把示例代码误报为断链）并直接复用 bundle.Resolver（带预索引与缓存）
	topDirs := map[string]bool{"rules": true, "templates": true, "references": true}
	for _, p := range bundle.Stats.DocPaths {
		if slashIdx := strings.Index(p, "/"); slashIdx > 0 {
			topDirs[p[:slashIdx]] = true
		}
	}
	resolver := bundle.Resolver
	for pubRoot := range resolver.PublicTopRoots() {
		topDirs[pubRoot] = true
	}

	sourceRoot := filepath.Join(projectDir, cfg.SourceDir)
	_ = filepath.WalkDir(sourceRoot, func(fullPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(sourceRoot, fullPath)
		relSlash := filepath.ToSlash(rel)
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext != ".md" && ext != ".txt" && ext != ".json" && ext != ".yaml" && ext != ".yml" &&
			ext != ".csv" && ext != ".xml" && ext != ".html" && ext != ".js" && ext != ".ts" && ext != ".py" && ext != ".go" {
			return nil
		}
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			return nil
		}
		text := string(raw)

		// 3. 多级相对路径断链、抢跑路径、误带 source/ 前缀与未纳入打包路径检查（复用共享 ExtractPathCandidates + PathResolver + AssetManifest）
		if payload.IsPackableSourceRel(relSlash, cfg, projectDir) {
			srcFile := filepath.Join(cfg.SourceDir, rel)
			seen := map[string]bool{}
			candidates := payload.ExtractPathCandidates(text, ext, cfg.SourceDir, true)

			checkCandidateToken := func(target string, checkMissingInTopDirs bool, isBare bool) {
				if seen[target] || isExternalOrRuntimeTarget(target) {
					return
				}
				cleanT, okNorm := payload.NormalizeLinkTarget(target)
				if !okNorm || !strings.Contains(cleanT, "/") {
					return
				}
				if checkDevPathBoundary(target, relSlash, srcFile, projectDir, cfg, publicAssets, resolver, report) {
					seen[target] = true
					return
				}
				ref := resolver.Resolve(target, relSlash)
				if ref.Kind != payload.RefNone {
					seen[target] = true
					if isBare && ext == ".md" {
						report.Issues = append(report.Issues, Issue{
							Level:   "WARN",
							File:    srcFile,
							Message: fmt.Sprintf("正文中裸写了受管路径 `%s`（未用反引号或 Markdown 链接包裹），打包时不会自动改写；建议改为 `` `%s` `` 或 `[名称](%s)`", target, target, target),
						})
					}
					return
				}
				if existsUnpackagedOnDisk(cleanT, relSlash, projectDir, cfg.SourceDir) &&
					(bundle.Manifest == nil || !bundle.Manifest.IsPackagedDevPath(resolveToProjRel(cleanT, relSlash, cfg.SourceDir))) {
					seen[target] = true
					level := "ERROR"
					if isBare || ext != ".md" {
						level = "WARN"
					}
					report.Issues = append(report.Issues, Issue{
						Level:   level,
						File:    srcFile,
						Message: fmt.Sprintf("引用了本地存在但未纳入打包或 public-assets 的路径 `%s`，打包分发后会导致 AI 断链", target),
					})
					return
				}
				if checkMissingInTopDirs && ext == ".md" {
					firstSeg := strings.SplitN(cleanT, "/", 2)[0]
					if topDirs[firstSeg] || firstSeg == cfg.SourceDir {
						seen[target] = true
						report.Issues = append(report.Issues, Issue{
							Level:   "ERROR",
							File:    srcFile,
							Message: fmt.Sprintf("引用了不存在的相对路径 `%s`，打包进 CLI 后会导致 AI 断链", target),
						})
					}
				}
			}

			for _, cand := range candidates {
				target := cand.Raw
				switch cand.Kind {
				case payload.CandMarkdownLink:
					if isExternalOrRuntimeTarget(target) || seen[target] {
						continue
					}
					seen[target] = true
					if payload.IsAbsolutePathRef(target) {
						report.Issues = append(report.Issues, Issue{
							Level:   "ERROR",
							File:    srcFile,
							Message: fmt.Sprintf("链接 `%s` 使用了绝对路径，打包规范仅允许使用相对路径", target),
						})
						continue
					}
					if checkDevPathBoundary(target, relSlash, srcFile, projectDir, cfg, publicAssets, resolver, report) {
						continue
					}
					ref := resolver.Resolve(target, relSlash)
					if !ref.ValidPath {
						continue
					}
					if ref.Kind == payload.RefNone {
						report.Issues = append(report.Issues, Issue{
							Level:   "ERROR",
							File:    srcFile,
							Message: fmt.Sprintf("引用了不存在或未纳入打包的相对路径 `%s`，打包进 CLI 后会导致 AI 断链", target),
						})
					}
				case payload.CandInlineFile:
					checkCandidateToken(target, true, false)
				case payload.CandInlineDir, payload.CandCommandToken:
					checkCandidateToken(target, false, false)
				case payload.CandBarePath:
					checkCandidateToken(target, false, true)
				}
			}
		}

		// 4. 敏感密钥与本机绝对路径扫描
		if cfg.Security.ScanSecrets {
			for _, sp := range secretPatterns {
				if sp.re.MatchString(text) {
					report.Issues = append(report.Issues, Issue{
						Level:   "ERROR",
						File:    filepath.Join(cfg.SourceDir, rel),
						Message: fmt.Sprintf("检测到疑似敏感信息（%s），禁止打包进分发二进制", sp.name),
					})
				}
			}
			if absHomePathRe.MatchString(text) {
				report.Issues = append(report.Issues, Issue{
					Level:   "WARN",
					File:    filepath.Join(cfg.SourceDir, rel),
					Message: "检测到本机用户目录绝对路径（如 /Users/... 或 C:\\Users\\...），分发给其他用户前建议改为相对路径",
				})
			}
		}
		return nil
	})

	// 5. 多语言业务动作体检（actions）与构建后置钩子（hooks）
	checkActions(projectDir, cfg, report)
	checkHooks(projectDir, cfg, report)

	// 6. 禁止嵌套套壳打包检测
	detectNestedAgentPack(projectDir, cfg, report)

	// 7. Studio Web 目录检查（启用 studioCli 时必须存在 index.html）
	if cfg.StudioCLI.Enabled {
		webDir := filepath.Join(sourceRoot, cfg.StudioCLI.WebDir)
		indexPath := filepath.Join(webDir, "index.html")
		if _, err := os.Stat(indexPath); err != nil {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    filepath.Join(cfg.SourceDir, cfg.StudioCLI.WebDir),
				Message: "已启用 studioCli，但未找到 index.html（请提供静态网页入口或将 studioCli.enabled 设为 false）",
			})
		}
	}

	return report, nil
}

func isValidMeaningfulField(s string) bool {
	v := strings.TrimSpace(s)
	if len([]rune(v)) < 3 {
		return false
	}
	lower := strings.ToLower(v)
	if lower == ">-" || lower == "|-" || lower == "todo" || lower == "tbd" || lower == "none" || v == "..." || v == "---" {
		return false
	}
	return true
}

func isExternalOrRuntimeTarget(target string) bool {
	s, ok := payload.StripMarkdownLinkWrapper(target)
	if !ok {
		return true
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "tel:") ||
		strings.HasPrefix(lower, "data:") || strings.HasPrefix(lower, "javascript:") ||
		strings.HasPrefix(s, "#") {
		return true
	}
	noAnchor := strings.SplitN(strings.SplitN(s, "#", 2)[0], "?", 2)[0]
	norm := path.Clean(strings.TrimPrefix(filepath.ToSlash(noAnchor), "./"))
	if norm == "" || norm == "." {
		return true
	}
	if norm == "custom" || strings.HasPrefix(norm, "custom/") ||
		norm == "workspace" || strings.HasPrefix(norm, "workspace/") ||
		isAllowedRuntimeDotAgents(norm) ||
		strings.EqualFold(norm, "AGENTS.user.md") || strings.EqualFold(norm, "source/README.md") {
		return true
	}
	return false
}

func isAllowedRuntimeDotAgents(norm string) bool {
	if norm == ".agents" {
		return true
	}
	if !strings.HasPrefix(norm, ".agents/") {
		return false
	}
	allowedPrefixes := []string{
		".agents/bin", ".agents/cache", ".agents/logs", ".agents/docs",
	}
	for _, p := range allowedPrefixes {
		if norm == p || strings.HasPrefix(norm, p+"/") {
			return true
		}
	}
	allowedFiles := []string{
		".agents/AGENTS.md", ".agents/workspace.json", ".agents/llms.txt", ".agents/memory.md", ".agents/FEATURES.md",
	}
	for _, f := range allowedFiles {
		if strings.EqualFold(norm, f) {
			return true
		}
	}
	return false
}

func checkDevPathBoundary(target, currentDocRel, srcFile, projectDir string, cfg *config.Config, publicAssets []config.ResolvedPublicAsset, resolver *payload.PathResolver, report *Report) bool {
	cleanT, ok := payload.NormalizeLinkTarget(target)
	if !ok {
		return false
	}
	if strings.HasPrefix(cleanT, ".agents/") && !isAllowedRuntimeDotAgents(cleanT) {
		subpath := strings.TrimPrefix(cleanT, ".agents/")
		hitPublic := false
		for _, pa := range publicAssets {
			if pa.Missing || pa.Ambiguous || pa.To == "" {
				continue
			}
			if cleanT == pa.To || strings.HasPrefix(cleanT, pa.To+"/") {
				hitPublic = true
				break
			}
		}
		if !hitPublic && projectDir != "" {
			if _, err := os.Stat(filepath.Join(projectDir, cfg.SourceDir, filepath.FromSlash(subpath))); err == nil {
				hitPublic = true
			}
		}
		if hitPublic {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    srcFile,
				Message: fmt.Sprintf("引用了打包后路径 `%s`，开发阶段请改写为开发态相对路径（打包时会自动改写）", target),
			})
			return true
		}
	}
	srcPrefix := config.NormalizePublicAssetPath(cfg.SourceDir)
	if srcPrefix == "" {
		srcPrefix = "source"
	}
	if strings.HasPrefix(cleanT, srcPrefix+"/") && !strings.EqualFold(cleanT, srcPrefix+"/README.md") {
		// 若能被 PathResolver 识别为已纳入打包的文档或 public-assets，打包期会自动改写，直接放行
		if resolver != nil && resolver.Resolve(target, currentDocRel).Kind != payload.RefNone {
			return false
		}
		report.Issues = append(report.Issues, Issue{
			Level:   "ERROR",
			File:    srcFile,
			Message: fmt.Sprintf("引用 `%s` 带有 `%s/` 前缀且无法自动映射为打包资产（打包后不存在该目录），请改为有效资产路径或移除 `%s/` 前缀", target, srcPrefix, srcPrefix),
		})
		return true
	}
	return false
}

func resolveToProjRel(cleanT, currentDocRel, sourceDir string) string {
	srcPrefix := config.NormalizePublicAssetPath(sourceDir)
	if srcPrefix == "" {
		srcPrefix = "source"
	}
	baseDir := path.Dir(currentDocRel)
	if baseDir == "." {
		baseDir = ""
	}
	fromDoc := path.Clean(path.Join(srcPrefix, baseDir, cleanT))
	if !strings.HasPrefix(fromDoc, "..") {
		return fromDoc
	}
	return path.Clean(cleanT)
}

func existsUnpackagedOnDisk(cleanT, currentDocRel, projectDir, sourceDir string) bool {
	if projectDir == "" || cleanT == "" {
		return false
	}
	srcPrefix := config.NormalizePublicAssetPath(sourceDir)
	if srcPrefix == "" {
		srcPrefix = "source"
	}
	baseDir := path.Dir(currentDocRel)
	candidates := []string{
		filepath.Join(projectDir, filepath.FromSlash(cleanT)),
		filepath.Join(projectDir, filepath.FromSlash(srcPrefix), filepath.FromSlash(cleanT)),
	}
	if baseDir != "." && baseDir != "" {
		relFromDoc := path.Clean(path.Join(baseDir, cleanT))
		if !strings.HasPrefix(relFromDoc, "..") {
			candidates = append(candidates, filepath.Join(projectDir, filepath.FromSlash(srcPrefix), filepath.FromSlash(relFromDoc)))
		}
		relFromProj := path.Clean(path.Join(srcPrefix, baseDir, cleanT))
		if !strings.HasPrefix(relFromProj, "..") {
			candidates = append(candidates, filepath.Join(projectDir, filepath.FromSlash(relFromProj)))
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return true
		}
	}
	return false
}

func checkActions(projectDir string, cfg *config.Config, report *Report) {
	seen := make(map[string]bool, len(cfg.Actions))
	home, _ := os.UserHomeDir()

	for idx, act := range cfg.Actions {
		loc := fmt.Sprintf("agentpack.json#actions[%d]", idx)
		name := strings.TrimSpace(act.Name)
		if name == "" {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    loc,
				Message: "业务动作缺少 name 字段",
			})
			continue
		}
		if !actionNameRe.MatchString(name) {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    loc,
				Message: fmt.Sprintf("业务动作名称 %q 不合法，仅支持字母/数字开头及字母、数字、下划线、短横线", name),
			})
		}
		if seen[name] {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    loc,
				Message: fmt.Sprintf("检测到重复的业务动作名称 %q", name),
			})
		}
		seen[name] = true

		entry := strings.TrimSpace(act.Entry)
		if entry == "" {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    loc,
				Message: fmt.Sprintf("业务动作 %q 缺少 entry 入口路径", name),
			})
		} else {
			absEntry := entry
			if !filepath.IsAbs(absEntry) {
				absEntry = filepath.Join(projectDir, absEntry)
			}
			if _, err := os.Stat(absEntry); err != nil {
				report.Issues = append(report.Issues, Issue{
					Level:   "ERROR",
					File:    entry,
					Message: fmt.Sprintf("业务动作 %q 的入口文件或目录不存在", name),
				})
			}
		}

		rt := strings.ToLower(strings.TrimSpace(act.Runtime))
		switch rt {
		case "go":
			if !hasExecutable("go", "/opt/homebrew/bin/go", "/usr/local/go/bin/go") {
				report.Issues = append(report.Issues, Issue{
					Level:   "WARN",
					File:    loc,
					Message: fmt.Sprintf("动作 %q 需要 Go 编译器，当前环境未检测到 go 命令", name),
				})
			}
		case "ts", "js":
			if !hasExecutable("bun", "/opt/homebrew/bin/bun", filepath.Join(home, ".bun", "bin", "bun")) {
				report.Issues = append(report.Issues, Issue{
					Level:   "WARN",
					File:    loc,
					Message: fmt.Sprintf("动作 %q（runtime=%s）打包需要 Bun，未检测到 bun（建议 brew install oven-sh/bun/bun）", name, rt),
				})
			}
		case "python", "py":
			hasPyI := hasExecutable("pyinstaller", "/opt/homebrew/bin/pyinstaller", "/usr/local/bin/pyinstaller")
			hasNuitka := hasExecutable("nuitka", "/opt/homebrew/bin/nuitka", "/usr/local/bin/nuitka")
			if !hasPyI && !hasNuitka {
				report.Issues = append(report.Issues, Issue{
					Level:   "WARN",
					File:    loc,
					Message: fmt.Sprintf("动作 %q（runtime=%s）打包需要 PyInstaller 或 Nuitka，未检测到（建议 pip install pyinstaller）", name, rt),
				})
			}
		default:
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    loc,
				Message: fmt.Sprintf("业务动作 %q 使用了不支持的 runtime %q（仅支持 go / ts / js / python）", name, act.Runtime),
			})
		}
	}
}

func checkHooks(projectDir string, cfg *config.Config, report *Report) {
	if cfg == nil || cfg.Hooks.PostBuild == nil {
		return
	}
	for _, script := range cfg.Hooks.PostBuild.AllScripts() {
		loc := "agentpack.json#hooks.postBuild"
		if strings.HasPrefix(script, "..") || strings.Contains(filepath.ToSlash(script), "/../") {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    loc,
				Message: fmt.Sprintf("postBuild 钩子脚本路径非法（禁止跨目录遍历）: %q", script),
			})
			continue
		}
		abs := script
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(projectDir, filepath.FromSlash(script))
		}
		info, err := os.Stat(abs)
		if err != nil {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    script,
				Message: fmt.Sprintf("hooks.postBuild 指定的脚本文件不存在: %q", script),
			})
			continue
		}
		if info.IsDir() {
			goFiles, _ := filepath.Glob(filepath.Join(abs, "*.go"))
			if len(goFiles) == 0 {
				report.Issues = append(report.Issues, Issue{
					Level:   "ERROR",
					File:    script,
					Message: fmt.Sprintf("hooks.postBuild 目录 %q 内未找到 .go 文件（单文件跨平台钩子仅支持 .py / .mjs / .go）", script),
				})
			}
			continue
		}
		ext := strings.ToLower(filepath.Ext(abs))
		if ext != ".py" && ext != ".mjs" && ext != ".js" && ext != ".go" {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    script,
				Message: fmt.Sprintf("hooks.postBuild 脚本 %q 类型 %q 不受支持：为避免跨平台写多套脚本，仅支持单文件跨平台的 .py、.mjs(.js) 或 .go", script, ext),
			})
		}
	}
}

func hasExecutable(name string, fallbacks ...string) bool {
	if _, err := exec.LookPath(name); err == nil {
		return true
	}
	for _, c := range fallbacks {
		if c != "" {
			if _, err := os.Stat(c); err == nil {
				return true
			}
		}
	}
	return false
}

func checkPublicAssets(projectDir string, cfg *config.Config, entries []config.ResolvedPublicAsset, report *Report) {
	seenTo := map[string]bool{}
	for idx, e := range entries {
		loc := fmt.Sprintf("%s#%d", config.DefaultPublicAssetsFile, idx+1)
		if e.Raw == "" {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    loc,
				Message: "明文资产条目为空",
			})
			continue
		}
		if strings.HasPrefix(e.Raw, "..") || strings.Contains(e.Raw, "/../") || strings.HasPrefix(e.To, "..") || strings.Contains(e.To, "/../") {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    loc,
				Message: fmt.Sprintf("明文资产路径非法（禁止跨目录遍历）: %q", e.Raw),
			})
			continue
		}
		if e.Ambiguous {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    loc,
				Message: fmt.Sprintf("明文资产 %q 在项目根目录与 %s/ 内同时存在同名文件/目录，请修改其中一个名称以消除冲突", e.Raw, cfg.SourceDir),
			})
			continue
		}
		if config.IsReservedPublicTarget(e.To) {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    loc,
				Message: fmt.Sprintf("明文资产目标路径 %q 触碰框架保留路径（如 .agents/bin|cache|logs|AGENTS.md|workspace.json）或 workspace/，严禁覆盖", e.To),
			})
		}
		toKey := strings.ToLower(e.To)
		if seenTo[toKey] {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    loc,
				Message: fmt.Sprintf("明文资产输出到用户根目录的路径 %q 存在重名冲突（请确保 source 内外映射后的名称互不重复）", e.To),
			})
		}
		seenTo[toKey] = true

		if e.Missing {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    e.DiskRel,
				Message: fmt.Sprintf("%s 指定的明文源文件/目录不存在: %s（支持项目根目录相对路径或 %s/ 内路径）", config.DefaultPublicAssetsFile, e.Raw, cfg.SourceDir),
			})
		}
	}
}

func detectNestedAgentPack(projectDir string, cfg *config.Config, report *Report) {
	checkDirs := []string{
		projectDir,
		filepath.Join(projectDir, ".agents", "bin"),
		filepath.Join(projectDir, cfg.SourceDir),
		filepath.Join(projectDir, cfg.SourceDir, ".agents", "bin"),
	}
	for _, dir := range checkDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			lower := strings.ToLower(e.Name())
			if lower == "core-mac" || lower == "core-win.exe" || lower == "studio-mac" || lower == "studio-win.exe" {
				rel, _ := filepath.Rel(projectDir, filepath.Join(dir, e.Name()))
				report.Issues = append(report.Issues, Issue{
					Level:   "ERROR",
					File:    rel,
					Message: "检测到已存在的 AgentPack 编译产物 CLI，不支持对其他开发者的封装包进行二次嵌套套壳打包",
				})
			}
		}
	}

	sourceAgents := filepath.Join(projectDir, cfg.SourceDir, "AGENTS.md")
	if raw, err := os.ReadFile(sourceAgents); err == nil {
		txt := string(raw)
		if strings.Contains(txt, "[CORE_RULES_START]") && strings.Contains(txt, "--load") {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    filepath.Join(cfg.SourceDir, "AGENTS.md"),
				Message: "检测到 source/AGENTS.md 包含 AgentPack 调度外壳指令，不支持嵌套套壳打包",
			})
		}
	}
}
