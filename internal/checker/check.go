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
	mdLinkCheckRe  = regexp.MustCompile(`\[[^\]]+\]\(([^)\s]+)\)`)
	inlineRefRe    = regexp.MustCompile("`([A-Za-z0-9._\\-/\u4e00-\u9fa5]+/[A-Za-z0-9._\\-/\u4e00-\u9fa5]+\\.(?:md|txt|json|yaml|yml|csv|xml))`")
	codeFenceStrip = regexp.MustCompile("(?s)```.*?```")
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

	// 构建已存在的虚拟路径集合与顶层自定义目录集合（用于校验自定义目录行内路径断链）
	docSet := make(map[string]bool, len(bundle.Stats.DocPaths))
	topDirs := map[string]bool{"rules": true, "templates": true, "references": true}
	for _, p := range bundle.Stats.DocPaths {
		docSet[p] = true
		if slashIdx := strings.Index(p, "/"); slashIdx > 0 {
			topDirs[p[:slashIdx]] = true
		}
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

		// 3. 多级相对路径断链检查（针对会被打包进 payload 的 Markdown 文档）
		if ext == ".md" && payload.IsPackableSourceRel(relSlash, cfg, projectDir) {
			cleaned := codeFenceStrip.ReplaceAllString(text, "")
			seen := map[string]bool{}

			for _, m := range mdLinkCheckRe.FindAllStringSubmatch(cleaned, -1) {
				target := strings.TrimSpace(m[1])
				if isExternalOrRuntimeTarget(target) || seen[target] {
					continue
				}
				seen[target] = true
				_, okDoc := payload.ResolveSourceRef(target, relSlash, docSet)
				_, _, okPub := payload.ResolvePublicAssetRef(target, relSlash, projectDir, cfg.SourceDir, publicAssets)
				if !okDoc && !okPub {
					report.Issues = append(report.Issues, Issue{
						Level:   "ERROR",
						File:    filepath.Join(cfg.SourceDir, rel),
						Message: fmt.Sprintf("引用了不存在或未纳入打包的相对路径 `%s`，打包进 CLI 后会导致 AI 断链", target),
					})
				}
			}

			for _, m := range inlineRefRe.FindAllStringSubmatch(cleaned, -1) {
				target := strings.TrimSpace(m[1])
				if seen[target] || strings.Contains(target, "*") || strings.Contains(target, "<") || isExternalOrRuntimeTarget(target) {
					continue
				}
				cleanT := strings.TrimPrefix(target, "./")
				firstSeg := strings.SplitN(cleanT, "/", 2)[0]
				_, _, okPub := payload.ResolvePublicAssetRef(target, relSlash, projectDir, cfg.SourceDir, publicAssets)
				if okPub {
					seen[target] = true
					continue
				}
				if !topDirs[firstSeg] {
					continue
				}
				seen[target] = true
				if _, ok := payload.ResolveSourceRef(target, relSlash, docSet); !ok {
					report.Issues = append(report.Issues, Issue{
						Level:   "ERROR",
						File:    filepath.Join(cfg.SourceDir, rel),
						Message: fmt.Sprintf("引用了不存在的相对路径 `%s`，打包进 CLI 后会导致 AI 断链", target),
					})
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

	// 5. 多语言业务动作体检（actions）
	checkActions(projectDir, cfg, report)

	// 6. 禁止嵌套套壳打包检测
	detectNestedAgentPack(projectDir, cfg, report)

	// 7. Studio Web 目录检查
	if cfg.StudioCLI.Enabled {
		webDir := filepath.Join(sourceRoot, cfg.StudioCLI.WebDir)
		indexPath := filepath.Join(webDir, "index.html")
		if _, err := os.Stat(indexPath); err != nil {
			report.Issues = append(report.Issues, Issue{
				Level:   "WARN",
				File:    filepath.Join(cfg.SourceDir, cfg.StudioCLI.WebDir),
				Message: "已启用 studioCli，但未找到 index.html（studio 本地预览将在后续版本接入构建）",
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
	if target == "" || strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
		strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") {
		return true
	}
	noAnchor := strings.SplitN(target, "#", 2)[0]
	norm := path.Clean(strings.TrimPrefix(filepath.ToSlash(noAnchor), "./"))
	if norm == "" || norm == "." {
		return true
	}
	if norm == "workspace" || strings.HasPrefix(norm, "workspace/") ||
		norm == ".agents" || strings.HasPrefix(norm, ".agents/") ||
		strings.EqualFold(norm, "AGENTS.user.md") || strings.EqualFold(norm, "source/README.md") {
		return true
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
				Message: fmt.Sprintf("明文资产目标路径 %q 触碰框架保留路径或 workspace/，严禁覆盖", e.To),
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
