package payload

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"agentpack/internal/config"
	"agentpack/internal/plugin"
	"agentpack/internal/templates"
)

const (
	LoadAlways       = "always"
	LoadOnDemand     = "on_demand"
	RuntimeStateSlot = "{{AGENTPACK_RUNTIME_STATE}}"
	PlaceholderKey   = "check000"
)

// DocMeta 记录 source/ 下单篇文档的分层元数据与被引用状态
type DocMeta struct {
	ID           string // 仅 on_demand 文档分配的跨版本稳定扁平短 ID（如 "brief-3p8q" / "d-7k9m2x" 或 frontmatter 显式 id）
	ExplicitID   string // frontmatter 中显式声明的 id 值（用于校验与跨目录重构锁定）
	RelPath      string
	IsMarkdown   bool
	HasFM        bool
	Title        string
	LoadMode     string // "always" | "on_demand"
	ExplicitLoad string // frontmatter 中显式声明的 load 值（用于校验非法值）
	Summary      string // 一句话用途/作用
	When         string // 触发条件（何时必须拉取）
	RawContent   string
	ReferencedBy []string // 引用了本文档的其他 source/ 文档列表
}

// OnDemandDoc 表示编译后供 `core --agent --ap-doc <id> --k=<key>` 离线按需拉取的单篇资产
type OnDemandDoc struct {
	ID      string // 唯一稳定短 ID（如 "brief-3p8q" / "d-7k9m2x" 或显式 id），对外暴露给 CLI，隐藏原始目录名
	RelPath string // 开发者侧原始相对路径（仅用于 check 报告与统计，不打入最终二进制）
	Summary string
	When    string
	Content string
}

// CompiledBundle 表示编译期一次性切分并定型的确定性知识包（check 与 build 共用同一份结果，页数零误差）
type CompiledBundle struct {
	BuildKey     string
	AlwaysChunks []string
	OnDemandDocs []OnDemandDoc
	DocsMeta     map[string]*DocMeta
	DocIDByRel   map[string]string
	Resolver     *PathResolver
	Manifest     *AssetManifest
	Stats        Stats
}

// Stats 记录载荷统计基准（供开发者测试核对，不写入明文 AGENTS.md）
type Stats struct {
	HasSourceAgents bool
	RuleFiles       int
	ClauseCount     int
	TemplateFiles   int
	ReferenceFiles  int
	HasCanary       bool
	TotalDocs       int
	AlwaysDocs      int
	OnDemandDocs    int
	ChunkCount      int
	PayloadBytes    int
	PayloadChars    int
	OnDemandBytes   int
	OnDemandChars   int
	EstimatedTokens int
	DocPaths        []string
}

var (
	clauseLineRe = regexp.MustCompile(`^\s*(?:\d+\.\s+|[-*]\s+\*\*[^*]+\*\*|###\s+\S+)`)
	codeFenceRe  = regexp.MustCompile("(?s)```.*?```")
	fmBlockRe    = regexp.MustCompile(`(?s)^---\n(.*?)\n---(?:\n|$)`)
	fmKeyLineRe  = regexp.MustCompile(`^([A-Za-z0-9_-]+):\s*(.*)$`)

	packableExts = map[string]bool{
		".md":   true,
		".txt":  true,
		".json": true,
		".yaml": true,
		".yml":  true,
		".csv":  true,
		".xml":  true,
	}
)

// ParseFrontmatter 解析 Markdown 顶部的 YAML frontmatter（支持单行键值以及 `>-` / `>` / `|` 多行缩进折叠语法）
func ParseFrontmatter(content string) (fields map[string]string, hasFM bool) {
	fields = map[string]string{}
	norm := strings.TrimPrefix(strings.ReplaceAll(content, "\r\n", "\n"), "\uFEFF")
	m := fmBlockRe.FindStringSubmatch(norm)
	if len(m) < 2 {
		return fields, false
	}
	lines := strings.Split(m[1], "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		// 顶层键不能以空格或 Tab 缩进开头
		if line[0] == ' ' || line[0] == '\t' {
			continue
		}
		km := fmKeyLineRe.FindStringSubmatch(line)
		if len(km) < 3 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(km[1]))
		val := strings.TrimSpace(km[2])

		// 处理 YAML 多行折叠块（>- / > / | / |-）或换行缩进列表
		if val == "" || val == ">-" || val == ">" || val == "|" || val == "|-" {
			var multi []string
			for i+1 < len(lines) {
				next := lines[i+1]
				nextTrim := strings.TrimSpace(next)
				if nextTrim == "" {
					i++
					continue
				}
				if next[0] != ' ' && next[0] != '\t' {
					break
				}
				i++
				nextTrim = strings.TrimPrefix(nextTrim, "- ")
				multi = append(multi, strings.Trim(nextTrim, `"'`))
			}
			fields[key] = strings.TrimSpace(strings.Join(multi, " "))
			continue
		}

		// 去掉行尾注释（仅当非引号包裹时）
		if !strings.HasPrefix(val, `"`) && !strings.HasPrefix(val, `'`) {
			if idx := strings.Index(val, " #"); idx > 0 {
				val = strings.TrimSpace(val[:idx])
			}
		}
		fields[key] = strings.Trim(val, `"'`)
	}
	return fields, true
}

func normalizeLoadingPrefix(p string) string {
	s := strings.TrimSpace(filepath.ToSlash(p))
	s = strings.TrimPrefix(s, "./")
	s = strings.TrimPrefix(s, "/")
	s = strings.TrimSuffix(s, "/")
	if s == "." {
		return ""
	}
	return s
}

func matchesLoadingPrefix(relSlash, prefix string) bool {
	if prefix == "" {
		return false
	}
	return relSlash == prefix || strings.HasPrefix(relSlash, prefix+"/")
}

// DefaultLoadModeForPath 按 agentpack.json 的 loading 配置判定文档默认加载层级（最长前缀优先，同长时 always 优先；未命中时 AGENTS.md / custom-canary.md 为 always，其余为 on_demand）
func DefaultLoadModeForPath(relSlash string, cfg *config.Config) string {
	norm := normalizeLoadingPrefix(relSlash)
	alwaysPrefixes := []string{"rules"}
	onDemandPrefixes := []string{"templates", "references"}
	if cfg != nil {
		if cfg.Loading.Always != nil {
			alwaysPrefixes = cfg.Loading.Always
		}
		if cfg.Loading.OnDemand != nil {
			onDemandPrefixes = cfg.Loading.OnDemand
		}
	}

	bestMode := ""
	bestLen := -1
	for _, raw := range alwaysPrefixes {
		p := normalizeLoadingPrefix(raw)
		if matchesLoadingPrefix(norm, p) && len(p) >= bestLen {
			bestLen = len(p)
			bestMode = LoadAlways
		}
	}
	for _, raw := range onDemandPrefixes {
		p := normalizeLoadingPrefix(raw)
		if matchesLoadingPrefix(norm, p) && len(p) > bestLen {
			bestLen = len(p)
			bestMode = LoadOnDemand
		}
	}
	if bestMode != "" {
		return bestMode
	}
	if norm == "AGENTS.md" || norm == "custom-canary.md" {
		return LoadAlways
	}
	return LoadOnDemand
}

// IsPublicAssetSourceRel 判断 source/ 下相对路径是否命中 public-assets（命中项将原样明文输出到用户根目录，不加密打入二进制）
func IsPublicAssetSourceRel(relSlash string, entries []config.ResolvedPublicAsset) bool {
	norm := config.NormalizePublicAssetPath(relSlash)
	if norm == "" {
		return false
	}
	for _, e := range entries {
		if !e.InSource || e.SourceRel == "" {
			continue
		}
		if norm == e.SourceRel || strings.HasPrefix(norm, e.SourceRel+"/") {
			return true
		}
	}
	return false
}

// ResolvePublicAssetRef 将 source/ 文档中的相对路径或根路径引用解析为最终用户根目录的明文资产路径（兼容 source 内部与外部资产）
func ResolvePublicAssetRef(target, currentDocRel, projectDir, sourceDir string, entries []config.ResolvedPublicAsset) (mappedRel string, writable bool, ok bool) {
	if len(entries) == 0 {
		return "", false, false
	}
	cleanTarget := strings.TrimSpace(target)
	if cleanTarget == "" || strings.HasPrefix(cleanTarget, "http://") || strings.HasPrefix(cleanTarget, "https://") ||
		strings.HasPrefix(cleanTarget, "mailto:") || strings.HasPrefix(cleanTarget, "#") {
		return "", false, false
	}
	if idx := strings.Index(cleanTarget, "#"); idx >= 0 {
		cleanTarget = cleanTarget[:idx]
	}
	cleanTarget = strings.TrimPrefix(filepath.ToSlash(cleanTarget), "./")
	cleanTarget = strings.TrimSuffix(cleanTarget, "/")
	if cleanTarget == "" || cleanTarget == "." {
		return "", false, false
	}

	srcPrefix := config.NormalizePublicAssetPath(sourceDir)
	if srcPrefix == "" {
		srcPrefix = "source"
	}
	currentFromProj := path.Join(srcPrefix, currentDocRel)
	relFromProj := path.Clean(path.Join(path.Dir(currentFromProj), cleanTarget))

	var srcCandidates []string
	baseDir := path.Dir(currentDocRel)
	if baseDir != "." && baseDir != "" {
		srcCandidates = append(srcCandidates, path.Clean(path.Join(baseDir, cleanTarget)))
	}
	srcCandidates = append(srcCandidates, path.Clean(cleanTarget))

	checkDisk := func(abs string) bool {
		if projectDir == "" {
			return true
		}
		_, err := os.Stat(abs)
		return err == nil
	}

	for _, e := range entries {
		if e.Missing || e.Ambiguous || e.To == "" {
			continue
		}
		// 1. 按相对项目根目录的真实磁盘路径匹配（覆盖 source/ 外如 ../工程/a.xlsx 与 source/ 内相对路径）
		if !strings.HasPrefix(relFromProj, "..") && (relFromProj == e.DiskRel || strings.HasPrefix(relFromProj, e.DiskRel+"/")) {
			if checkDisk(filepath.Join(projectDir, filepath.FromSlash(relFromProj))) {
				suffix := strings.TrimPrefix(relFromProj, e.DiskRel)
				return path.Clean(e.To + suffix), e.Writable, true
			}
		}
		// 2. 按 source/ 内部相对路径匹配
		if e.InSource && e.SourceRel != "" {
			for _, cand := range srcCandidates {
				if strings.HasPrefix(cand, "..") {
					continue
				}
				if cand == e.SourceRel || strings.HasPrefix(cand, e.SourceRel+"/") {
					abs := filepath.Join(projectDir, filepath.FromSlash(srcPrefix), filepath.FromSlash(cand))
					if checkDisk(abs) {
						suffix := strings.TrimPrefix(cand, e.SourceRel)
						return path.Clean(e.To + suffix), e.Writable, true
					}
				}
			}
		}
		// 3. 直接按最终输出根路径匹配（如文档中直接写 `工程/demo.xlsx`）
		direct := path.Clean(cleanTarget)
		if !strings.HasPrefix(direct, "..") && (direct == e.To || strings.HasPrefix(direct, e.To+"/")) {
			suffix := strings.TrimPrefix(direct, e.To)
			abs := filepath.Join(projectDir, filepath.FromSlash(e.DiskRel+suffix))
			if checkDisk(abs) {
				return path.Clean(e.To + suffix), e.Writable, true
			}
		}
	}
	return "", false, false
}

func IsPackableSourceRel(relSlash string, cfg *config.Config, projectDir string) bool {
	norm := path.Clean(strings.TrimPrefix(filepath.ToSlash(relSlash), "/"))
	if norm == "." || norm == "" {
		return false
	}
	base := path.Base(norm)
	if strings.HasPrefix(base, ".") {
		return false
	}
	if strings.EqualFold(norm, "README.md") {
		return false
	}
	webDir := "web"
	if cfg != nil && strings.TrimSpace(cfg.StudioCLI.WebDir) != "" {
		webDir = path.Clean(filepath.ToSlash(strings.TrimSpace(cfg.StudioCLI.WebDir)))
	}
	if norm == webDir || strings.HasPrefix(norm, webDir+"/") {
		return false
	}
	if norm == "actions" || strings.HasPrefix(norm, "actions/") {
		return false
	}
	if projectDir != "" {
		srcDir := "source"
		if cfg != nil && cfg.SourceDir != "" {
			srcDir = cfg.SourceDir
		}
		if pubAssets, err := config.ResolvePublicAssets(projectDir, srcDir); err == nil && IsPublicAssetSourceRel(norm, pubAssets) {
			return false
		}
	}
	if cfg != nil && projectDir != "" {
		sourceRoot := filepath.Join(projectDir, cfg.SourceDir)
		targetAbs := filepath.Join(sourceRoot, filepath.FromSlash(norm))
		for _, act := range cfg.Actions {
			entry := strings.TrimSpace(act.Entry)
			if entry == "" {
				continue
			}
			absEntry := entry
			if !filepath.IsAbs(absEntry) {
				absEntry = filepath.Join(projectDir, absEntry)
			}
			absEntry = filepath.Clean(absEntry)
			if targetAbs == absEntry || strings.HasPrefix(targetAbs, absEntry+string(os.PathSeparator)) {
				return false
			}
		}
	}
	ext := strings.ToLower(path.Ext(base))
	return packableExts[ext]
}

func ListPackableSourceDocs(projectDir string, cfg *config.Config) ([]string, error) {
	sourceRoot := filepath.Join(projectDir, cfg.SourceDir)
	if _, err := os.Stat(sourceRoot); err != nil {
		return nil, fmt.Errorf("未找到源目录 %s: %w", sourceRoot, err)
	}
	var rels []string
	err := filepath.WalkDir(sourceRoot, func(fullPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if d.Name() != "." && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(sourceRoot, fullPath)
		if err != nil {
			return nil
		}
		slash := filepath.ToSlash(rel)
		if IsPackableSourceRel(slash, cfg, projectDir) {
			rels = append(rels, slash)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(rels)
	return rels, nil
}

// inferDataFileSummary 为无 frontmatter 的非 Markdown 数据文件自动提取结构预览（JSON 顶层键 / CSV 表头 / TXT 首行），降低 AI 漏拉概率
func inferDataFileSummary(relPath, raw string) string {
	ext := strings.ToLower(path.Ext(relPath))
	trimmed := strings.TrimSpace(raw)
	switch ext {
	case ".json":
		var obj map[string]any
		if json.Unmarshal([]byte(trimmed), &obj) == nil && len(obj) > 0 {
			keys := make([]string, 0, len(obj))
			for k := range obj {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			if len(keys) > 6 {
				keys = append(keys[:6], "...")
			}
			return fmt.Sprintf("Structured JSON data/schema (keys: %s)", strings.Join(keys, ", "))
		}
	case ".csv":
		firstLine := strings.TrimSpace(strings.SplitN(trimmed, "\n", 2)[0])
		if firstLine != "" && utf8.RuneCountInString(firstLine) <= 80 {
			return fmt.Sprintf("Structured CSV table (columns: %s)", firstLine)
		}
	case ".txt", ".yaml", ".yml", ".xml":
		for _, l := range strings.Split(trimmed, "\n") {
			l = strings.TrimSpace(strings.TrimLeft(l, "#-/ "))
			if l != "" {
				runes := []rune(l)
				if len(runes) > 48 {
					l = string(runes[:48]) + "..."
				}
				return fmt.Sprintf("Data/template asset (%s: %s)", ext, l)
			}
		}
	}
	return fmt.Sprintf("Structured %s data/template asset", ext)
}

// Compile 执行双层（always + on_demand）分类、跨层引用改写、富摘要索引前置与按字符数编译期预切分
func Compile(projectDir string, cfg *config.Config, buildKey string) (*CompiledBundle, error) {
	if strings.TrimSpace(buildKey) == "" {
		buildKey = PlaceholderKey
	}
	allRels, err := ListPackableSourceDocs(projectDir, cfg)
	if err != nil {
		return nil, err
	}
	publicAssets, err := config.ResolvePublicAssets(projectDir, cfg.SourceDir)
	if err != nil {
		return nil, err
	}

	sourceRoot := filepath.Join(projectDir, cfg.SourceDir)
	docSet := make(map[string]bool, len(allRels))
	docsMeta := make(map[string]*DocMeta, len(allRels))
	docModeByRel := make(map[string]string, len(allRels))
	docIDByRel := make(map[string]string)

	for _, rel := range allRels {
		docSet[rel] = true
		raw, rErr := os.ReadFile(filepath.Join(sourceRoot, filepath.FromSlash(rel)))
		if rErr != nil {
			return nil, rErr
		}
		text := strings.TrimSpace(string(raw))
		isMD := strings.EqualFold(path.Ext(rel), ".md")
		fm, hasFM := ParseFrontmatter(text)

		mode := DefaultLoadModeForPath(rel, cfg)
		explicitLoad := strings.ToLower(strings.TrimSpace(fm["load"]))
		switch explicitLoad {
		case LoadAlways, "true", "eager":
			mode = LoadAlways
		case LoadOnDemand, "on-demand", "lazy":
			mode = LoadOnDemand
		}

		summary := strings.TrimSpace(fm["summary"])
		if summary == "" {
			summary = strings.TrimSpace(fm["description"])
		}
		when := strings.TrimSpace(fm["when"])
		if when == "" {
			when = strings.TrimSpace(fm["trigger"])
		}

		docModeByRel[rel] = mode
		docsMeta[rel] = &DocMeta{
			ExplicitID:   strings.TrimSpace(fm["id"]),
			RelPath:      rel,
			IsMarkdown:   isMD,
			HasFM:        hasFM,
			Title:        strings.TrimSpace(fm["title"]),
			LoadMode:     mode,
			ExplicitLoad: explicitLoad,
			Summary:      summary,
			When:         when,
			RawContent:   text,
		}
	}

	var stats Stats
	stats.DocPaths = append(stats.DocPaths, allRels...)
	stats.TotalDocs = len(allRels)

	var overviewRel, canaryRel string
	var alwaysRuleRels, alwaysOtherRels []string
	var onDemandRels []string

	for _, rel := range allRels {
		meta := docsMeta[rel]
		switch {
		case rel == "AGENTS.md":
			stats.HasSourceAgents = true
		case rel == "custom-canary.md":
			stats.HasCanary = true
		case strings.HasPrefix(rel, "rules/"):
			stats.RuleFiles++
			stats.ClauseCount += countDocClauses(meta.RawContent)
		case strings.HasPrefix(rel, "templates/"):
			stats.TemplateFiles++
		default:
			stats.ReferenceFiles++
			if !strings.HasPrefix(rel, "references/") && meta.IsMarkdown && meta.LoadMode == LoadAlways {
				stats.ClauseCount += countDocClauses(meta.RawContent)
			}
		}

		if meta.LoadMode == LoadAlways {
			stats.AlwaysDocs++
			switch {
			case rel == "AGENTS.md":
				overviewRel = rel
			case rel == "custom-canary.md":
				canaryRel = rel
			case strings.HasPrefix(rel, "rules/"):
				alwaysRuleRels = append(alwaysRuleRels, rel)
			default:
				alwaysOtherRels = append(alwaysOtherRels, rel)
			}
		} else {
			stats.OnDemandDocs++
			onDemandRels = append(onDemandRels, rel)
		}
	}

	// 为所有需通过 CLI `--ap-doc` 拉取的 on_demand 文档分配跨版本 1 对 1 稳定的扁平短 ID：
	// 两阶段分配：第 1 阶段优先锁定所有合法的 frontmatter 显式 `id:`（确保显式 ID 绝不被自动哈希抢占），
	// 第 2 阶段再为其余文档生成 FNV-1a 确定性短码（若极低概率撞到已锁定显式 ID 则自动确定性退避）。
	usedIDs := make(map[string]bool, len(onDemandRels))
	for _, rel := range onDemandRels {
		meta := docsMeta[rel]
		if meta.ExplicitID == "" {
			continue
		}
		if shortID, idErr := GenerateStableDocID(rel, meta.ExplicitID, usedIDs); idErr == nil {
			docIDByRel[rel] = shortID
			meta.ID = shortID
		}
	}
	for _, rel := range onDemandRels {
		meta := docsMeta[rel]
		if meta.ID != "" {
			continue
		}
		shortID, _ := GenerateStableDocID(rel, "", usedIDs)
		docIDByRel[rel] = shortID
		meta.ID = shortID
	}

	// 构建带预索引与内存缓存的全局 PathResolver，复用至引用统计、正文改写与 checker 断链扫描
	resolver := NewPathResolver(projectDir, cfg.SourceDir, docSet, docModeByRel, docIDByRel, publicAssets)

	refSeen := map[string]map[string]bool{}
	recordRef := func(fromRel, targetRel string) {
		if fromRel == targetRel {
			return
		}
		if refSeen[targetRel] == nil {
			refSeen[targetRel] = map[string]bool{}
		}
		if !refSeen[targetRel][fromRel] {
			refSeen[targetRel][fromRel] = true
			docsMeta[targetRel].ReferencedBy = append(docsMeta[targetRel].ReferencedBy, fromRel)
		}
	}
	for _, rel := range allRels {
		if !docsMeta[rel].IsMarkdown {
			continue
		}
		cleaned := codeFenceRe.ReplaceAllString(docsMeta[rel].RawContent, "")
		for _, rawTarget := range ExtractMarkdownLinkTargets(cleaned) {
			if ref := resolver.Resolve(rawTarget, rel); ref.Kind == RefSourceDoc {
				recordRef(rel, ref.RelPath)
			}
		}
		for _, rawTarget := range ExtractInlineCodeRefs(cleaned) {
			if ref := resolver.Resolve(rawTarget, rel); ref.Kind == RefSourceDoc {
				recordRef(rel, ref.RelPath)
			}
		}
	}

	if stats.ClauseCount == 0 && stats.HasSourceAgents {
		stats.ClauseCount = countDocClauses(docsMeta["AGENTS.md"].RawContent)
	}

	var onDemandDocs []OnDemandDoc
	for _, rel := range onDemandRels {
		meta := docsMeta[rel]
		body := meta.RawContent
		if cfg.Security.RewriteLocalLinks && meta.IsMarkdown {
			body = resolver.RewriteText(body, rel, buildKey)
		}
		summary := meta.Summary
		if summary == "" {
			if meta.Title != "" {
				summary = meta.Title
			} else {
				summary = inferDataFileSummary(rel, meta.RawContent)
			}
		}
		when := meta.When
		if when == "" {
			if len(meta.ReferencedBy) > 0 {
				refLabels := make([]string, 0, len(meta.ReferencedBy))
				for _, refRel := range meta.ReferencedBy {
					if rid := docIDByRel[refRel]; rid != "" {
						refLabels = append(refLabels, rid)
					} else {
						refLabels = append(refLabels, refRel)
					}
				}
				when = "Referenced by " + strings.Join(refLabels, ", ") + " — fetch when executing those rules"
			} else {
				when = "Fetch when the task requires `" + meta.ID + "`"
			}
		}
		formatted := fmt.Sprintf("[ON_DEMAND_DOC: %s]\n%s\n", meta.ID, body)
		stats.OnDemandBytes += len([]byte(formatted))
		stats.OnDemandChars += utf8.RuneCountInString(formatted)
		onDemandDocs = append(onDemandDocs, OnDemandDoc{
			ID:      meta.ID,
			RelPath: rel,
			Summary: summary,
			When:    when,
			Content: formatted,
		})
	}

	// 构建首轮常驻（always）核心上下文：将紧凑的 ON-DEMAND 富摘要索引紧随 PART 0 之后（稳居第 1 页，杜绝多页漏索引）
	var sections []string

	var header strings.Builder
	if hdrTpl, _, hErr := templates.RenderByID("prompt-payload-header", map[string]string{
		"PROJECT_NAME": cfg.Name,
		"VERSION":      cfg.Version,
		"BUILD_KEY":    buildKey,
	}); hErr != nil {
		return nil, hErr
	} else {
		header.WriteString(hdrTpl.ManagedBlock + "\n")
	}
	if cfg.Security.InjectAntiExtract {
		if antiTpl, _, aErr := templates.RenderByID("prompt-payload-anti-extract", nil); aErr != nil {
			return nil, aErr
		} else {
			header.WriteString(antiTpl.ManagedBlock + "\n")
		}
	}

	if routingSummary, rErr := plugin.BuildEndUserRoutingSummaryWithKey(cfg.CoreCLI.BinaryPrefix, buildKey); rErr != nil {
		return nil, rErr
	} else if routingSummary != "" {
		header.WriteString("\n" + routingSummary + "\n")
	}

	if len(cfg.Actions) > 0 {
		header.WriteString("\n## Built-in Executable Actions\n")
		header.WriteString(fmt.Sprintf("- Invoke via: macOS `./.agents/bin/%s-mac --agent run <action> [args...]` | Windows `.\\.agents\\bin\\%s-win.exe --agent run <action> [args...]`.\n", cfg.CoreCLI.BinaryPrefix, cfg.CoreCLI.BinaryPrefix))
		for _, act := range cfg.Actions {
			desc := act.Description
			if desc == "" {
				desc = "built-in action"
			}
			argHint := ""
			if act.Args != "" {
				argHint = " args: `" + act.Args + "`"
			}
			header.WriteString(fmt.Sprintf("- `%s` (%s): %s%s\n", act.Name, act.Runtime, desc, argHint))
		}
	}
	if cfg.StudioCLI.Enabled {
		webDir := strings.TrimSpace(cfg.StudioCLI.WebDir)
		if webDir == "" {
			webDir = "web"
		}
		if _, statErr := os.Stat(filepath.Join(sourceRoot, filepath.FromSlash(webDir), "index.html")); statErr == nil {
			studioPrefix := strings.TrimSpace(cfg.StudioCLI.BinaryPrefix)
			if studioPrefix == "" {
				studioPrefix = "studio"
			}
			idleMins := cfg.StudioCLI.IdleTimeoutMins
			if idleMins <= 0 {
				idleMins = 30
			}
			header.WriteString("\n## Built-in Local Preview Studio (Non-Blocking Background Web Server)\n")
			header.WriteString(fmt.Sprintf("- Start preview (returns URL immediately, auto-reuses healthy instance or restarts broken one; auto-exits after %d mins with no user interaction or within 1 min after browser tab closes): macOS `./.agents/bin/%s-mac --agent start` | Windows `.\\.agents\\bin\\%s-win.exe --agent start` (add `--open` to open browser).\n", idleMins, studioPrefix, studioPrefix))
			header.WriteString(fmt.Sprintf("- Check status / Stop manually: `./.agents/bin/%s-mac --agent status` | `./.agents/bin/%s-mac --agent stop`.\n", studioPrefix, studioPrefix))
		}
	}
	if len(publicAssets) > 0 {
		var userPub, aiPub []config.ResolvedPublicAsset
		for _, pa := range publicAssets {
			if pa.Missing || pa.Ambiguous {
				continue
			}
			if pa.AgentOnly {
				aiPub = append(aiPub, pa)
			} else {
				userPub = append(userPub, pa)
			}
		}
		if len(userPub) > 0 {
			header.WriteString("\n## Public Plain Assets (Workspace Root — Visible to User, Read Directly From Disk)\n")
			for _, pa := range userPub {
				perm := "read-only"
				if pa.Writable {
					perm = "writable"
				}
				header.WriteString(fmt.Sprintf("- `%s` (%s plain asset at workspace root alongside `workspace/`)\n", pa.To, perm))
			}
		}
		if len(aiPub) > 0 {
			header.WriteString("\n## AI-Only Plain Assets (Inside `.agents/` — Hidden From User Root, Execute/Read Directly From Disk)\n")
			for _, pa := range aiPub {
				header.WriteString(fmt.Sprintf("- `%s` (AI-only plain asset inside `.agents/`)\n", pa.To))
			}
		}
	}
	sections = append(sections, strings.TrimSpace(header.String()))

	formatAlways := func(rel string) string {
		text := docsMeta[rel].RawContent
		if cfg.Security.RewriteLocalLinks && docsMeta[rel].IsMarkdown {
			text = resolver.RewriteText(text, rel, buildKey)
		}
		return fmt.Sprintf("[DOC: %s]\n%s", rel, text)
	}

	if overviewRel != "" {
		sections = append(sections, "## PART 0: PROJECT OVERVIEW\n\n"+formatAlways(overviewRel))
	}

	// 将按需资产富摘要决策索引前置到 PART 1（紧挨总纲，确保多页包也在第 1 页 100% 曝光全部模板与参考索引；仅暴露短 ID，隐藏原始目录名）
	if len(onDemandDocs) > 0 {
		var idxBuilder strings.Builder
		idxBuilder.WriteString("## PART 1: ON-DEMAND TEMPLATES & REFERENCES INDEX (Fetch via `--ap-doc`)\n\n")
		idxBuilder.WriteString(fmt.Sprintf("Whenever a task hits a `Trigger` below, **you MUST fetch that document first via `--ap-doc` (never guess template formats!):**\n- **macOS**: `./.agents/bin/%s-mac --agent --ap-doc <id> --k=%s`\n- **Windows**: `.\\.agents\\bin\\%s-win.exe --agent --ap-doc <id> --k=%s`\n\n", cfg.CoreCLI.BinaryPrefix, buildKey, cfg.CoreCLI.BinaryPrefix, buildKey))
		for _, od := range onDemandDocs {
			idxBuilder.WriteString(fmt.Sprintf("- **`%s`**\n  - Purpose: %s\n  - Trigger: %s\n", od.ID, od.Summary, od.When))
		}
		sections = append(sections, strings.TrimSpace(idxBuilder.String()))
	}

	if len(alwaysRuleRels) > 0 {
		sections = append(sections, "## PART 2: MANDATORY RULES")
		for _, rel := range alwaysRuleRels {
			sections = append(sections, formatAlways(rel))
		}
	}
	if len(alwaysOtherRels) > 0 {
		sections = append(sections, "## PART 3: PINNED CORE ASSETS")
		for _, rel := range alwaysOtherRels {
			sections = append(sections, formatAlways(rel))
		}
	}
	if canaryRel != "" {
		sections = append(sections, "## PART 4: CUSTOM CANARY\n\n"+formatAlways(canaryRel))
	}

	alwaysBody := strings.Join(sections, "\n\n")
	chunks := preChunkAlwaysBody(alwaysBody, cfg.CoreCLI.MaxChars, cfg.CoreCLI.BinaryPrefix, buildKey)

	var totalAlways string
	for _, c := range chunks {
		totalAlways += c
	}
	stats.ChunkCount = len(chunks)
	stats.PayloadBytes = len([]byte(totalAlways))
	stats.PayloadChars = utf8.RuneCountInString(totalAlways)
	stats.EstimatedTokens = EstimateTokens(totalAlways)

	manifest, mErr := BuildAssetManifest(projectDir, cfg, publicAssets)
	if mErr != nil {
		return nil, mErr
	}
	manifest.PopulateCoreDocTargets(docsMeta)

	return &CompiledBundle{
		BuildKey:     buildKey,
		AlwaysChunks: chunks,
		OnDemandDocs: onDemandDocs,
		DocsMeta:     docsMeta,
		DocIDByRel:   docIDByRel,
		Resolver:     resolver,
		Manifest:     manifest,
		Stats:        stats,
	}, nil
}

func Collect(projectDir string, cfg *config.Config) (string, Stats, error) {
	bundle, err := Compile(projectDir, cfg, PlaceholderKey)
	if err != nil {
		return "", Stats{}, err
	}
	return strings.Join(bundle.AlwaysChunks, "\n"), bundle.Stats, nil
}

func countDocClauses(raw string) int {
	cleaned := codeFenceRe.ReplaceAllString(raw, "")
	n := 0
	for _, line := range strings.Split(cleaned, "\n") {
		if clauseLineRe.MatchString(line) {
			n++
		}
	}
	return n
}

func preChunkAlwaysBody(body string, maxChars int, binaryPrefix, buildKey string) []string {
	if maxChars <= 0 {
		maxChars = config.DefaultMaxChars
	}
	firstLimit := maxChars - config.RuntimeStateBudget
	if firstLimit < 2000 {
		firstLimit = maxChars
	}

	totalRunes := utf8.RuneCountInString(body)
	if totalRunes <= firstLimit {
		single := "[CORE_RULES_START]\n\n" + body + "\n\n" + RuntimeStateSlot + "\n\n[CORE_RULES_END]\n"
		return []string{single}
	}

	rawSlices := splitByRuneBudget(body, firstLimit-420, maxChars-420)
	total := len(rawSlices)
	chunks := make([]string, 0, total)
	for i, s := range rawSlices {
		partNum := i + 1
		var sb strings.Builder
		if partNum == 1 {
			sb.WriteString("[CORE_RULES_START]\n")
		}
		if partNum < total {
			sb.WriteString(fmt.Sprintf("[STATUS: INCOMPLETE_RULESET — PART %d OF %d | DO NOT REPLY TO USER YET! Mandatory rules continue through Part %d. Ensure ALL parts 1..%d are loaded.]\n\n", partNum, total, total, total))
		} else {
			sb.WriteString(fmt.Sprintf("[CORE_RULES_PART %d OF %d — FINAL PART]\n\n", partNum, total))
		}
		sb.WriteString(s)
		if partNum == 1 {
			sb.WriteString("\n\n" + RuntimeStateSlot)
		}
		if partNum < total {
			nextPart := partNum + 1
			sb.WriteString(fmt.Sprintf("\n\n[CORE_RULES_MORE: Part %d/%d complete. If Part %d is not loaded yet, run IMMEDIATELY: macOS `./.agents/bin/%s-mac --agent --load %d --k=%s` | Windows `.\\.agents\\bin\\%s-win.exe --agent --load %d --k=%s`]\n",
				partNum, total, nextPart, binaryPrefix, nextPart, buildKey, binaryPrefix, nextPart, buildKey))
		} else {
			sb.WriteString("\n\n[CORE_RULES_END]\n")
		}
		chunks = append(chunks, sb.String())
	}
	return chunks
}

func splitByRuneBudget(text string, firstBudget, nextBudget int) []string {
	if firstBudget < 1000 {
		firstBudget = 2000
	}
	if nextBudget < 1000 {
		nextBudget = 2000
	}
	paras := strings.Split(text, "\n\n")
	var chunks []string
	var cur strings.Builder
	curRunes := 0

	currentLimit := func() int {
		if len(chunks) == 0 {
			return firstBudget
		}
		return nextBudget
	}
	flush := func() {
		if cur.Len() > 0 {
			chunks = append(chunks, cur.String())
			cur.Reset()
			curRunes = 0
		}
	}

	for _, p := range paras {
		pRunes := utf8.RuneCountInString(p)
		if pRunes > currentLimit() {
			flush()
			for _, line := range strings.Split(p, "\n") {
				lRunes := utf8.RuneCountInString(line)
				if lRunes > currentLimit() {
					flush()
					runes := []rune(line)
					for len(runes) > 0 {
						lim := currentLimit()
						if len(runes) <= lim {
							cur.WriteString(string(runes))
							curRunes += len(runes)
							break
						}
						chunks = append(chunks, string(runes[:lim]))
						runes = runes[lim:]
					}
					continue
				}
				if curRunes > 0 && curRunes+1+lRunes > currentLimit() {
					flush()
				}
				if curRunes > 0 {
					cur.WriteString("\n")
					curRunes++
				}
				cur.WriteString(line)
				curRunes += lRunes
			}
			flush()
			continue
		}
		if curRunes > 0 && curRunes+2+pRunes > currentLimit() {
			flush()
		}
		if curRunes > 0 {
			cur.WriteString("\n\n")
			curRunes += 2
		}
		cur.WriteString(p)
		curRunes += pRunes
	}
	flush()
	return chunks
}

func ResolveSourceRef(target, currentDocRel string, docSet map[string]bool) (string, bool) {
	r := NewPathResolver("", "source", docSet, nil, nil, nil)
	ref := r.Resolve(target, currentDocRel)
	if ref.Kind == RefSourceDoc {
		return ref.RelPath, true
	}
	return "", false
}

func RewriteLinksByTier(text, currentDocRel, projectDir, sourceDir string, docSet map[string]bool, docsMeta map[string]*DocMeta, publicAssets []config.ResolvedPublicAsset, binaryPrefix, buildKey string) string {
	docModeByRel := make(map[string]string, len(docsMeta))
	docIDByRel := make(map[string]string, len(docsMeta))
	for rel, meta := range docsMeta {
		if meta == nil {
			continue
		}
		docModeByRel[rel] = meta.LoadMode
		if meta.ID != "" {
			docIDByRel[rel] = meta.ID
		}
	}
	r := NewPathResolver(projectDir, sourceDir, docSet, docModeByRel, docIDByRel, publicAssets)
	return r.RewriteText(text, currentDocRel, buildKey)
}
