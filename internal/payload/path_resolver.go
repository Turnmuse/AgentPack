package payload

import (
	"fmt"
	"hash/fnv"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"agentpack/internal/config"
)

// RefKind 表示解析并校验通过后的路径目标类型
type RefKind uint8

const (
	RefNone        RefKind = iota // 未匹配任何受管文档或明文资产（可能是示例、伪路径或断链）
	RefSourceDoc                  // 指向 source/ 内已纳入打包的文档
	RefPublicAsset                // 指向 public-assets 声明且磁盘真实存在的明文资产
)

// ResolvedRef 表示经过校验与规范化后的路径解析结果
type ResolvedRef struct {
	Kind      RefKind
	RelPath   string // RefSourceDoc: 相对 sourceDir 的路径；RefPublicAsset: 最终目标路径（用户根目录或 .agents/ 下）
	ShortID   string // 仅 on_demand 文档分配的跨版本稳定短 ID（如 "brief-3p8q" / "d-7k9m2x"），always 文档与 public-assets 为空
	LoadMode  string // RefSourceDoc: "always" | "on_demand"
	Writable  bool   // 仅 RefPublicAsset 有效
	AgentOnly bool   // 仅 RefPublicAsset 有效：true 表示位于 .agents/ 下，仅 AI 使用
	ValidPath bool   // 原始目标是否符合合法相对路径格式（非外链、非占位符、非伪协议）
}

type resolveCacheKey struct {
	baseDir   string
	rawTarget string
}

// PathResolver 提供带预索引与内存缓存的高性能路径解析器：
// 同一 (目录, 目标路径) 在整个 Compile / Check 生命周期内只解析、只校验、只 Stat 一次，
// 后续重复引用（即使出现 100 次）均为 O(1) 内存查表。
type PathResolver struct {
	projectDir   string
	sourcePrefix string
	docSet       map[string]bool
	docIDByRel   map[string]string
	docModeByRel map[string]string
	publicAssets []config.ResolvedPublicAsset
	publicRoots  map[string]bool

	resolveCache map[resolveCacheKey]ResolvedRef
	statCache    map[string]bool
}

var (
	// 完整匹配 Markdown 链接：支持 [text](path)、[text](path "title")、[text](<path with spaces (1).md> "title")
	mdLinkFlexRe = regexp.MustCompile(`\[([^\]]+)\]\((<[^>\r\n]+>(?:\s+(?:"[^"\r\n]*"|'[^'\r\n]*'|\([^)\r\n]*\)))?|[^)\r\n]+)\)`)
	// 剥离 Markdown 链接尾部的可选标题（"title" / 'title' / (title)）
	mdTrailingTitleRe = regexp.MustCompile(`\s+(?:"[^"\r\n]*"|'[^'\r\n]*'|\([^)\r\n]*\))$`)
	// 匹配行内反引号中的路径或命令行候选（支持任意 Unicode/中文/空格/括号及单字符反引号，防止同行反引号错位配对）
	inlineCodeSpanRe = regexp.MustCompile("`([^`\\r\\n]{1,400})`")
	// 语言无关命令行 Token 扫描器：匹配双引号路径、单引号路径，或非空白/非分隔符的带斜杠路径（支持 `--key=path`、`&&`、`;`、多空格）
	cmdTokenRe = regexp.MustCompile(`"([^"\r\n]+)"|'([^'\r\n]+)'|([^\s"'=;|&()<>]+[/\\][^\s"'=;|&()<>]+)`)
	// 纯文本/目录树围栏块路径 Token 扫描器（切分中英文标点，仅在精确命中受管资产清单时原位改写）
	textFenceTokenRe = regexp.MustCompile(`[^\s"'=;|&()<>（）【】，。；：、` + "`" + `]+[/\\][^\s"'=;|&()<>（）【】，。；：、` + "`" + `]+`)
	// 允许原位改写 public-assets 命令路径的 Shell 围栏代码块语言标识
	shellFenceLangs = map[string]bool{
		"bash": true, "sh": true, "zsh": true, "shell": true,
		"powershell": true, "pwsh": true, "cmd": true, "console": true,
	}
	// 允许对精确命中受管清单的路径做紧凑原位改写的纯文本/目录树围栏语言标识（含无语言标注）
	textFenceLangs = map[string]bool{
		"": true, "text": true, "txt": true, "plaintext": true, "tree": true, "markdown": true, "md": true,
	}
	// 行内代码路径扩展名白名单（同时覆盖文本文档与常见 public-assets 资产扩展名）
	inlinePathExtSet = map[string]bool{
		".md": true, ".txt": true, ".json": true, ".yaml": true, ".yml": true,
		".csv": true, ".xml": true, ".pdf": true, ".xlsx": true, ".xls": true,
		".docx": true, ".pptx": true, ".png": true, ".jpg": true, ".jpeg": true,
		".webp": true, ".svg": true, ".mp4": true, ".mp3": true, ".wav": true,
		".html": true, ".htm": true, ".py": true, ".js": true, ".mjs": true,
		".ts": true, ".tsx": true, ".go": true, ".sh": true, ".swift": true,
	}
	// 用于从普通代码语句中排除明显不是文件路径的字符
	invalidPathChars = "*?<>|$\"'\t\r\n;=&"
	// 显式 frontmatter id 校验：纯 ASCII 扁平标识（字母/数字开头，允许字母、数字、下划线、短横线，最长 48 字符）
	explicitDocIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,47}$`)
	// 清理 slug 中的非 ASCII 单词字符
	asciiSlugNonWord = regexp.MustCompile(`[^a-z0-9-]+`)
	multiDashRe      = regexp.MustCompile(`-{2,}`)
	// Windows 盘符绝对路径（如 C:\docs\a.md 或 D:/a.md）
	winAbsPathRe = regexp.MustCompile(`^[A-Za-z]:[/\\]`)
	// 过于通用的文件名：自动借用上级目录名提升可读性
	genericSlugNames = map[string]bool{
		"readme": true, "index": true, "theme": true,
		"config": true, "agents": true, "default": true, "main": true,
	}
)

// IsValidExplicitDocID 校验 frontmatter 中声明的显式短 ID 是否合法
func IsValidExplicitDocID(id string) bool {
	return explicitDocIDRe.MatchString(strings.TrimSpace(id))
}

// StripMarkdownLinkWrapper 剥离 Markdown 链接目标外层的尖括号 `<...>` 或尾部可选标题（`"title"` / `'title'` / `(title)`）
func StripMarkdownLinkWrapper(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if strings.HasPrefix(s, "<") {
		if end := strings.IndexByte(s, '>'); end > 1 {
			return strings.TrimSpace(s[1:end]), true
		}
		return "", false
	}
	if loc := mdTrailingTitleRe.FindStringIndex(s); loc != nil && loc[0] > 0 {
		s = strings.TrimSpace(s[:loc[0]])
	}
	return s, s != ""
}

// IsAbsolutePathRef 判断原始引用目标是否为绝对路径（POSIX /...、Windows 盘符 C:\...、UNC \\... 或 file://）
func IsAbsolutePathRef(raw string) bool {
	s, ok := StripMarkdownLinkWrapper(raw)
	if !ok {
		return false
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") ||
		strings.HasPrefix(lower, "tel:") ||
		strings.HasPrefix(lower, "data:") ||
		strings.HasPrefix(lower, "javascript:") ||
		strings.HasPrefix(s, "#") {
		return false
	}
	if strings.HasPrefix(lower, "file://") || strings.HasPrefix(s, "/") || strings.HasPrefix(s, "\\") {
		return true
	}
	return winAbsPathRe.MatchString(s)
}

// GenerateStableDocID 为 on_demand 文档生成跨版本稳定的扁平纯 ASCII 短 ID：
// 1. 若 frontmatter 显式声明了合法 id，则直接锁定该 ID（跨目录移动也不变）；
// 2. 否则基于相对路径计算轻量 FNV-1a 32 位哈希并转 Base36：
//    - 若文件名（或通用文件名的上级目录）含可读 ASCII 词干，生成 `<slug>-<4位base36>`（如 `brief-3p8q`）；
//    - 若为纯中文/非 ASCII 路径，生成 `d-<6位base36>`（如 `d-7k9m2x`）。
// 新增或删除其他文档绝不影响已有文档 ID。
func GenerateStableDocID(relPath, explicitID string, usedIDs map[string]bool) (string, error) {
	if usedIDs == nil {
		usedIDs = map[string]bool{}
	}
	if exp := strings.TrimSpace(explicitID); exp != "" {
		if !IsValidExplicitDocID(exp) {
			return "", fmt.Errorf("invalid explicit doc id %q", exp)
		}
		key := strings.ToLower(exp)
		if usedIDs[key] {
			return "", fmt.Errorf("duplicate explicit doc id %q", exp)
		}
		usedIDs[key] = true
		return exp, nil
	}

	normRel := path.Clean(strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(relPath)), "./"))
	h := fnv.New32a()
	_, _ = h.Write([]byte(normRel))
	b36 := strconv.FormatUint(uint64(h.Sum32()), 36)
	for len(b36) < 7 {
		b36 = "0" + b36
	}

	slug := extractReadableSlug(normRel)
	var cand string
	if slug != "" {
		cand = slug + "-" + b36[len(b36)-4:]
	} else {
		cand = "d-" + b36[len(b36)-6:]
	}

	if !usedIDs[strings.ToLower(cand)] {
		usedIDs[strings.ToLower(cand)] = true
		return cand, nil
	}
	// 极低概率哈希碰撞（或与大小写不敏感的显式 ID 冲突）时确定性退避（加长哈希或追加序号）
	for _, extra := range []string{b36[len(b36)-6:], b36} {
		alt := "d-" + extra
		if slug != "" {
			alt = slug + "-" + extra
		}
		if !usedIDs[strings.ToLower(alt)] {
			usedIDs[strings.ToLower(alt)] = true
			return alt, nil
		}
	}
	for i := 2; ; i++ {
		alt := fmt.Sprintf("%s-%d", cand, i)
		if !usedIDs[strings.ToLower(alt)] {
			usedIDs[strings.ToLower(alt)] = true
			return alt, nil
		}
	}
}

func extractReadableSlug(normRel string) string {
	base := path.Base(normRel)
	stem := strings.TrimSuffix(base, path.Ext(base))
	cleanStem := sanitizeASCIISlug(stem)
	if cleanStem == "" || genericSlugNames[cleanStem] {
		parent := path.Base(path.Dir(normRel))
		if parent != "" && parent != "." && parent != "/" {
			if pSlug := sanitizeASCIISlug(parent); pSlug != "" {
				cleanStem = pSlug
			}
		}
	}
	if len(cleanStem) < 2 {
		return ""
	}
	return cleanStem
}

func sanitizeASCIISlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "_", "-")
	s = asciiSlugNonWord.ReplaceAllString(s, "-")
	s = multiDashRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 16 {
		s = strings.TrimRight(s[:16], "-")
	}
	return s
}

// NewPathResolver 构建预索引与缓存解析器
func NewPathResolver(
	projectDir, sourceDir string,
	docSet map[string]bool,
	docModeByRel map[string]string,
	docIDByRel map[string]string,
	publicAssets []config.ResolvedPublicAsset,
) *PathResolver {
	srcPrefix := config.NormalizePublicAssetPath(sourceDir)
	if srcPrefix == "" {
		srcPrefix = "source"
	}
	pubRoots := make(map[string]bool, len(publicAssets))
	for _, pa := range publicAssets {
		if pa.Missing || pa.Ambiguous {
			continue
		}
		for _, p := range []string{pa.To, pa.DiskRel, pa.SourceRel} {
			norm := config.NormalizePublicAssetPath(p)
			if norm == "" {
				continue
			}
			first := strings.SplitN(norm, "/", 2)[0]
			if first != "" {
				pubRoots[first] = true
			}
		}
	}
	return &PathResolver{
		projectDir:   projectDir,
		sourcePrefix: srcPrefix,
		docSet:       docSet,
		docIDByRel:   docIDByRel,
		docModeByRel: docModeByRel,
		publicAssets: publicAssets,
		publicRoots:  pubRoots,
		resolveCache: make(map[resolveCacheKey]ResolvedRef, 64),
		statCache:    make(map[string]bool, 32),
	}
}

// SetDocMetaIndexes 在两阶段编译中回填最终的加载模式与短 ID 映射（同时清空解析缓存以确保一致）
func (r *PathResolver) SetDocMetaIndexes(docModeByRel, docIDByRel map[string]string) {
	r.docModeByRel = docModeByRel
	r.docIDByRel = docIDByRel
	r.resolveCache = make(map[resolveCacheKey]ResolvedRef, len(r.resolveCache))
}

// PublicTopRoots 返回已验证的 public-assets 顶层目录/文件名集合
func (r *PathResolver) PublicTopRoots() map[string]bool {
	return r.publicRoots
}

// NormalizeLinkTarget 规范化 Markdown 链接或行内路径目标：
// 支持尖括号包裹、可选标题、URL 编码（中文/%20）、Windows 反斜杠、#锚点 与 ?query；
// 若目标为外链、伪协议、纯锚点、占位符或非法路径格式，返回 ok=false。
func NormalizeLinkTarget(raw string) (clean string, ok bool) {
	s, okWrap := StripMarkdownLinkWrapper(raw)
	if !okWrap {
		return "", false
	}

	lower := strings.ToLower(s)
	if s == "" ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") ||
		strings.HasPrefix(lower, "tel:") ||
		strings.HasPrefix(lower, "data:") ||
		strings.HasPrefix(lower, "javascript:") ||
		strings.HasPrefix(lower, "file://") ||
		strings.HasPrefix(s, "#") ||
		IsAbsolutePathRef(s) {
		return "", false
	}

	// 剥离 #anchor 与 ?query
	if idx := strings.IndexByte(s, '#'); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.IndexByte(s, '?'); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}

	// 解码 URL 编码（如 %E4%B8%AD%E6%96%87.md、my%20doc.md）
	if strings.ContainsRune(s, '%') {
		if unescaped, err := url.PathUnescape(s); err == nil && unescaped != "" {
			s = unescaped
		}
	}

	// 过滤明显属于模板占位符、通配符或代码片段而非真实路径的文本
	if strings.ContainsAny(s, invalidPathChars) || strings.Contains(s, "{{") || strings.Contains(s, "}}") {
		return "", false
	}

	// 统一斜杠并清理 ./ 与尾部 /
	s = strings.ReplaceAll(s, "\\", "/")
	for strings.HasPrefix(s, "./") {
		s = strings.TrimPrefix(s, "./")
	}
	s = strings.TrimSuffix(s, "/")
	if s == "" || s == "." {
		return "", false
	}
	return s, true
}

// LooksLikeInlineFilePath 判断行内反引号内容是否具备“文件路径”形态（排除普通代码/CLI命令/版本号/域名）
func LooksLikeInlineFilePath(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "/") || strings.Contains(s, "://") {
		return false
	}
	// 行内代码里若包含明显的命令参数或代码运算符，直接排除
	if strings.ContainsAny(s, invalidPathChars+":()[]{}!@#") {
		return false
	}
	// 若包含空格，仅当看起来像明确带扩展名的路径且不含命令行标志或“命令 + 路径参数”形态时才放行
	if strings.ContainsRune(s, ' ') {
		if strings.Contains(s, " --") || strings.Contains(s, " -") {
			return false
		}
		fields := strings.Fields(s)
		if len(fields) >= 2 && !strings.ContainsAny(fields[0], "/\\") && strings.ContainsAny(fields[len(fields)-1], "/\\") {
			return false
		}
	}
	clean, ok := NormalizeLinkTarget(s)
	if !ok {
		return false
	}
	ext := strings.ToLower(path.Ext(clean))
	if ext == "" {
		return false
	}
	return inlinePathExtSet[ext]
}

// Resolve 解析并验证目标路径（带 O(1) 内存缓存，重复路径零重复计算与零重复磁盘 Stat）
func (r *PathResolver) Resolve(rawTarget, currentDocRel string) ResolvedRef {
	baseDir := path.Dir(currentDocRel)
	if baseDir == "." {
		baseDir = ""
	}
	key := resolveCacheKey{baseDir: baseDir, rawTarget: rawTarget}
	if cached, ok := r.resolveCache[key]; ok {
		return cached
	}

	res := r.resolveUncached(rawTarget, baseDir, currentDocRel)
	r.resolveCache[key] = res
	return res
}

func (r *PathResolver) resolveUncached(rawTarget, baseDir, currentDocRel string) ResolvedRef {
	cleanTarget, ok := NormalizeLinkTarget(rawTarget)
	if !ok {
		return ResolvedRef{Kind: RefNone, ValidPath: false}
	}

	// 1. 优先匹配 source/ 内打包文档（先相对当前文档目录，再相对 source 根，同时兼容误带 `<sourceDir>/` 前缀的写法）
	if resolved, okDoc := r.matchSourceDoc(cleanTarget, baseDir); okDoc {
		mode := LoadOnDemand
		if r.docModeByRel != nil {
			if m, exists := r.docModeByRel[resolved]; exists {
				mode = m
			}
		}
		shortID := ""
		if r.docIDByRel != nil {
			shortID = r.docIDByRel[resolved]
		}
		return ResolvedRef{
			Kind:      RefSourceDoc,
			RelPath:   resolved,
			ShortID:   shortID,
			LoadMode:  mode,
			ValidPath: true,
		}
	}

	// 2. 匹配 public-assets 声明且磁盘真实存在的明文资产（带 statCache 避免重复 os.Stat）
	if mapped, writable, agentOnly, okPub := r.matchPublicAsset(cleanTarget, baseDir, currentDocRel); okPub {
		return ResolvedRef{
			Kind:      RefPublicAsset,
			RelPath:   mapped,
			Writable:  writable,
			AgentOnly: agentOnly,
			ValidPath: true,
		}
	}

	return ResolvedRef{Kind: RefNone, ValidPath: true}
}

func (r *PathResolver) matchSourceDoc(cleanTarget, baseDir string) (string, bool) {
	if baseDir != "" {
		cand := path.Clean(path.Join(baseDir, cleanTarget))
		if r.docSet[cand] {
			return cand, true
		}
	}
	candRoot := path.Clean(cleanTarget)
	if r.docSet[candRoot] {
		return candRoot, true
	}
	// 兼容文档里直接写了 `source/rules/xxx.md` 的情况
	if strings.HasPrefix(candRoot, r.sourcePrefix+"/") {
		stripped := strings.TrimPrefix(candRoot, r.sourcePrefix+"/")
		if r.docSet[stripped] {
			return stripped, true
		}
	}
	return "", false
}

func (r *PathResolver) checkDiskCached(abs string) bool {
	if r.projectDir == "" {
		return true
	}
	cleanAbs := filepath.Clean(abs)
	if exists, ok := r.statCache[cleanAbs]; ok {
		return exists
	}
	_, err := os.Stat(cleanAbs)
	exists := err == nil
	r.statCache[cleanAbs] = exists
	return exists
}

func (r *PathResolver) matchPublicAsset(cleanTarget, baseDir, currentDocRel string) (mappedRel string, writable bool, agentOnly bool, ok bool) {
	if len(r.publicAssets) == 0 {
		return "", false, false, false
	}
	currentFromProj := path.Join(r.sourcePrefix, currentDocRel)
	relFromProj := path.Clean(path.Join(path.Dir(currentFromProj), cleanTarget))

	var srcCandidates []string
	if baseDir != "" {
		srcCandidates = append(srcCandidates, path.Clean(path.Join(baseDir, cleanTarget)))
	}
	srcCandidates = append(srcCandidates, path.Clean(cleanTarget))

	for _, e := range r.publicAssets {
		if e.Missing || e.Ambiguous || e.To == "" {
			continue
		}
		// 1. 相对项目根目录的真实磁盘路径匹配
		if !strings.HasPrefix(relFromProj, "..") && (relFromProj == e.DiskRel || strings.HasPrefix(relFromProj, e.DiskRel+"/")) {
			if r.checkDiskCached(filepath.Join(r.projectDir, filepath.FromSlash(relFromProj))) {
				suffix := strings.TrimPrefix(relFromProj, e.DiskRel)
				return path.Clean(e.To + suffix), e.Writable, e.AgentOnly, true
			}
		}
		// 1b. 从项目根目录视角直接写 DiskRel（例如 `source/tools/qa.mjs`、`source/samples/`）
		directDisk := path.Clean(cleanTarget)
		if !strings.HasPrefix(directDisk, "..") && (directDisk == e.DiskRel || strings.HasPrefix(directDisk, e.DiskRel+"/")) {
			if r.checkDiskCached(filepath.Join(r.projectDir, filepath.FromSlash(directDisk))) {
				suffix := strings.TrimPrefix(directDisk, e.DiskRel)
				return path.Clean(e.To + suffix), e.Writable, e.AgentOnly, true
			}
		}
		// 2. source/ 内部相对路径匹配
		if e.InSource && e.SourceRel != "" {
			for _, cand := range srcCandidates {
				if strings.HasPrefix(cand, "..") {
					continue
				}
				if cand == e.SourceRel || strings.HasPrefix(cand, e.SourceRel+"/") {
					abs := filepath.Join(r.projectDir, filepath.FromSlash(r.sourcePrefix), filepath.FromSlash(cand))
					if r.checkDiskCached(abs) {
						suffix := strings.TrimPrefix(cand, e.SourceRel)
						return path.Clean(e.To + suffix), e.Writable, e.AgentOnly, true
					}
				}
			}
		}
		// 3. 直接按最终输出路径匹配（如 `samples/demo.csv` 或 `.agents/tools/qa-check.mjs`）
		direct := path.Clean(cleanTarget)
		if !strings.HasPrefix(direct, "..") && (direct == e.To || strings.HasPrefix(direct, e.To+"/")) {
			suffix := strings.TrimPrefix(direct, e.To)
			abs := filepath.Join(r.projectDir, filepath.FromSlash(e.DiskRel+suffix))
			if r.checkDiskCached(abs) {
				return path.Clean(e.To + suffix), e.Writable, e.AgentOnly, true
			}
		}
	}
	return "", false, false, false
}

// ExtractMarkdownLinkTargets 提取 Markdown 正文（已去代码块）中的所有链接原始目标
func ExtractMarkdownLinkTargets(cleaned string) []string {
	matches := mdLinkFlexRe.FindAllStringSubmatch(cleaned, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) >= 3 {
			out = append(out, strings.TrimSpace(m[2]))
		}
	}
	return out
}

// ExtractInlineCodeRefs 提取 Markdown 正文（已去代码块）中具备文件路径形态的行内反引号内容
func ExtractInlineCodeRefs(cleaned string) []string {
	matches := inlineCodeSpanRe.FindAllStringSubmatch(cleaned, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) >= 2 && LooksLikeInlineFilePath(m[1]) {
			out = append(out, strings.TrimSpace(m[1]))
		}
	}
	return out
}

// ExtractInlineCodeSpans 提取 Markdown 正文（已去代码块）中的所有行内反引号原始内容
func ExtractInlineCodeSpans(cleaned string) []string {
	matches := inlineCodeSpanRe.FindAllStringSubmatch(cleaned, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) >= 2 {
			if s := strings.TrimSpace(m[1]); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// ExtractShellFenceBodies 提取 Markdown 中 Shell 围栏代码块（bash/sh/zsh 等）的正文内容
func ExtractShellFenceBodies(text string) []string {
	blocks := codeFenceRe.FindAllString(text, -1)
	if len(blocks) == 0 {
		return nil
	}
	var out []string
	for _, block := range blocks {
		nl := strings.IndexByte(block, '\n')
		if nl <= 3 {
			continue
		}
		lang := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(block[:nl], "```")))
		if fields := strings.Fields(lang); len(fields) > 0 {
			lang = fields[0]
		}
		if shellFenceLangs[lang] {
			body := strings.TrimSuffix(block[nl+1:], "```")
			out = append(out, body)
		}
	}
	return out
}

// ExtractCommandTokens 从命令行文本或 Shell 代码块中提取带斜杠的候选路径 Token
func ExtractCommandTokens(cmd string) []string {
	if !strings.ContainsAny(cmd, "/\\") {
		return nil
	}
	matches := cmdTokenRe.FindAllStringSubmatch(cmd, -1)
	if len(matches) == 0 {
		return nil
	}
	var out []string
	for _, m := range matches {
		val := m[1]
		if val == "" {
			val = m[2]
		}
		if val == "" {
			val = m[3]
		}
		val = strings.TrimSpace(val)
		if val != "" && strings.ContainsAny(val, "/\\") {
			out = append(out, val)
		}
	}
	return out
}

// LooksLikeStandaloneDirPath 判断行内反引号是否是一个独立目录路径（无空格/命令行标志、含斜杠、非 URL）
func LooksLikeStandaloneDirPath(raw string) bool {
	return looksLikeStandalonePublicDir(raw)
}

// looksLikeStandalonePublicDir 判断行内反引号是否是一个独立目录路径（无空格/命令行标志、含斜杠、非 URL）
func looksLikeStandalonePublicDir(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "/") || strings.Contains(s, "://") {
		return false
	}
	if strings.ContainsAny(s, invalidPathChars+" :()[]{}!@#") {
		return false
	}
	return strings.ContainsAny(s, "/\\")
}

// rewriteCommandTokens 对任意语言、任意空格/引号/传参格式的命令行做原位路径 Token 替换：
// - 不依赖动词（python3 / uv / node / go / bash / cp 等均通用）
// - 保留全部原有空格、Tab、引号、=、&&、; 及末尾斜杠
// - 仅当 Token 真实命中已声明且磁盘存在的 public-assets 时才原位替换为目标路径（RefPublicAsset），绝不破坏可执行语法
func (r *PathResolver) rewriteCommandTokens(cmd, currentDocRel string) string {
	if len(r.publicAssets) == 0 || !strings.ContainsAny(cmd, "/\\") {
		return cmd
	}
	return cmdTokenRe.ReplaceAllStringFunc(cmd, func(full string) string {
		quote := ""
		inner := full
		if len(full) >= 2 && ((full[0] == '"' && full[len(full)-1] == '"') || (full[0] == '\'' && full[len(full)-1] == '\'')) {
			quote = full[:1]
			inner = full[1 : len(full)-1]
		}
		if inner == "" || strings.Contains(inner, "://") {
			return full
		}
		ref := r.Resolve(inner, currentDocRel)
		if ref.Kind != RefPublicAsset {
			return full
		}
		replaced := ref.RelPath
		if (strings.HasSuffix(inner, "/") || strings.HasSuffix(inner, "\\")) && !strings.HasSuffix(replaced, "/") {
			replaced += "/"
		}
		return quote + replaced + quote
	})
}

// rewriteTextFenceManagedPaths 对纯文本/目录树/无语言围栏块执行“清单精准匹配”紧凑原位改写：
// 仅当 Token 精确命中已纳入本次打包清单的受管文档（RefSourceDoc）或公开资产（RefPublicAsset）时才替换，
// 其余业务目录树示例路径（如 `工程/<月-日>-<主题>/方案/分镜.md`、`设计/safe-area.json`）原样保留，零误伤且不破坏缩进排版。
func (r *PathResolver) rewriteTextFenceManagedPaths(body, currentDocRel, buildKey string) string {
	if !strings.ContainsAny(body, "/\\") {
		return body
	}
	return textFenceTokenRe.ReplaceAllStringFunc(body, func(tok string) string {
		if strings.Contains(tok, "://") {
			return tok
		}
		trimmed := trimCandidatePunct(tok)
		if trimmed == "" {
			return tok
		}
		suffix := tok[len(trimmed):]
		ref := r.Resolve(trimmed, currentDocRel)
		switch ref.Kind {
		case RefSourceDoc:
			if ref.LoadMode == LoadOnDemand {
				targetID := ref.ShortID
				if targetID == "" {
					targetID = ref.RelPath
				}
				return fmt.Sprintf("--ap-doc %s", targetID) + suffix
			}
			return fmt.Sprintf("[DOC: %s]", ref.RelPath) + suffix
		case RefPublicAsset:
			replaced := ref.RelPath
			if (strings.HasSuffix(trimmed, "/") || strings.HasSuffix(trimmed, "\\")) && !strings.HasSuffix(replaced, "/") {
				replaced += "/"
			}
			return replaced + suffix
		default:
			return tok
		}
	})
}

// RewriteText 使用预索引与缓存的 PathResolver 改写 Markdown 正文中的受管链接、行内路径与命令行资产路径：
// - on_demand 文档改写为短 ID 调用：`--agent --ap-doc <id> --k=<key>`（彻底屏蔽原始中文/多级目录名）
// - always 文档改写为内联提示：`[DOC: ...]`
// - public-assets（含目录与任意语言命令内的路径 Token）自动映射到目标根路径或 `.agents/` 路径
// - 纯文本/目录树/无语言围栏块仅对精确命中打包清单的受管路径做紧凑原位改写；编程语言代码块原样保护
// - 未通过校验的伪路径、外链或普通代码原样保留
func (r *PathResolver) RewriteText(text, currentDocRel, buildKey string) string {
	// 保护围栏代码块：Shell 类块改写 public-assets 命令路径，纯文本/目录树/无语言块仅对精准命中清单的受管路径做紧凑改写
	var codeBlocks []string
	protected := codeFenceRe.ReplaceAllStringFunc(text, func(block string) string {
		idx := len(codeBlocks)
		rewrittenBlock := block
		if nl := strings.IndexByte(block, '\n'); nl >= 3 {
			lang := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(block[:nl], "```")))
			if fields := strings.Fields(lang); len(fields) > 0 {
				lang = fields[0]
			}
			body := block[nl+1:]
			if shellFenceLangs[lang] {
				rewrittenBlock = block[:nl+1] + r.rewriteCommandTokens(body, currentDocRel)
			} else if textFenceLangs[lang] {
				rewrittenBlock = block[:nl+1] + r.rewriteTextFenceManagedPaths(body, currentDocRel, buildKey)
			}
		}
		codeBlocks = append(codeBlocks, rewrittenBlock)
		return fmt.Sprintf("\x00CODEBLOCK_%d\x00", idx)
	})

	formatRef := func(label string, ref ResolvedRef, isInlineCode bool, keepTrailingSlash bool) string {
		switch ref.Kind {
		case RefSourceDoc:
			if ref.LoadMode == LoadOnDemand {
				targetID := ref.ShortID
				if targetID == "" {
					targetID = ref.RelPath
				}
				cmdHint := fmt.Sprintf("--agent --ap-doc %s --k=%s", targetID, buildKey)
				if isInlineCode {
					return fmt.Sprintf("`%s`（按需拉取: `%s`）", targetID, cmdHint)
				}
				return fmt.Sprintf("%s（按需执行 `%s` 拉取）", label, cmdHint)
			}
			if isInlineCode {
				return fmt.Sprintf("`[DOC: %s]`", ref.RelPath)
			}
			return fmt.Sprintf("%s（见已加载上下文 [DOC: %s]）", label, ref.RelPath)

		case RefPublicAsset:
			outPath := ref.RelPath
			if keepTrailingSlash && !strings.HasSuffix(outPath, "/") {
				outPath += "/"
			}
			modeHint := "工作区根目录明文只读资产，直接从磁盘读取"
			if ref.AgentOnly {
				modeHint = ".agents 内 AI 专用明文资产，直接从磁盘读取/执行"
			} else if ref.Writable {
				modeHint = "工作区根目录明文可读写资产，直接从磁盘操作"
			}
			if isInlineCode {
				return fmt.Sprintf("`%s`（%s）", outPath, modeHint)
			}
			return fmt.Sprintf("%s（见 `%s`，%s）", label, outPath, modeHint)
		}
		return ""
	}

	protected = mdLinkFlexRe.ReplaceAllStringFunc(protected, func(full string) string {
		m := mdLinkFlexRe.FindStringSubmatch(full)
		if len(m) < 3 {
			return full
		}
		label, rawTarget := m[1], m[2]
		ref := r.Resolve(rawTarget, currentDocRel)
		if ref.Kind == RefNone {
			return full
		}
		return formatRef(label, ref, false, false)
	})

	protected = inlineCodeSpanRe.ReplaceAllStringFunc(protected, func(full string) string {
		m := inlineCodeSpanRe.FindStringSubmatch(full)
		if len(m) < 2 {
			return full
		}
		inner := m[1]
		if LooksLikeInlineFilePath(inner) {
			ref := r.Resolve(inner, currentDocRel)
			if ref.Kind != RefNone {
				return formatRef("", ref, true, false)
			}
			return full
		}
		if looksLikeStandalonePublicDir(inner) {
			ref := r.Resolve(inner, currentDocRel)
			if ref.Kind == RefPublicAsset {
				trailing := strings.HasSuffix(strings.TrimSpace(inner), "/") || strings.HasSuffix(strings.TrimSpace(inner), "\\")
				return formatRef("", ref, true, trailing)
			}
			return full
		}
		rewrittenCmd := r.rewriteCommandTokens(inner, currentDocRel)
		if rewrittenCmd != inner {
			return "`" + rewrittenCmd + "`"
		}
		return full
	})

	for i, block := range codeBlocks {
		protected = strings.Replace(protected, fmt.Sprintf("\x00CODEBLOCK_%d\x00", i), block, 1)
	}
	return protected
}

// PathCandidateKind 表示从文本中提取到的路径候选类型
type PathCandidateKind uint8

const (
	CandMarkdownLink PathCandidateKind = iota
	CandInlineFile
	CandInlineDir
	CandCommandToken
	CandBarePath
)

// PathCandidate 表示由公共提取器识别出的单条路径候选（供 checker 与 verifier 共用）
type PathCandidate struct {
	Kind PathCandidateKind
	Raw  string
}

var (
	docMarkerStripRe = regexp.MustCompile(`\[(?:ON_DEMAND_)?DOC:\s*[^\]\r\n]+\]`)
	bareDotRelRe     = regexp.MustCompile(`(?:^|[\s"'(\[（【=:：、])((?:\.\.?/)+[^\s"'()\[\]<>，。；：、）】》` + "`" + `]+)`)
	bareAgentRelRe   = regexp.MustCompile(`(?:^|[\s"'(\[（【=:：、])(\.agents/[^\s"'()\[\]<>，。；：、）】》` + "`" + `]+)`)
	bareExtRelRe     = regexp.MustCompile(`(?:^|[\s"'(\[（【=:：、])([^\s"'()\[\]<>，。；：、）】》` + "`" + `:/]+/[^\s"'()\[\]<>，。；：、）】》` + "`" + `]+\.(?:md|txt|json|yaml|yml|csv|xml|html|htm|js|mjs|ts|tsx|py|go|sh|pdf|xlsx|xls|docx|pptx|png|jpg|jpeg|webp|svg|mp4|mp3|wav))`)
)

func trimCandidatePunct(s string) string {
	s = strings.TrimSpace(s)
	for len(s) > 0 {
		last := s[len(s)-1]
		if strings.ContainsRune(".,;:)]}'\"`", rune(last)) {
			s = s[:len(s)-1]
			continue
		}
		break
	}
	return strings.TrimRight(s, "。，；：、）】》")
}

// ExtractPathCandidates 统一的路径候选提取器（checker 与 verifier 共用同一套识别口径）：
// - 对 Markdown：提取链接、行内反引号文件路径/目录、命令 Token，以及（当 includeBarePaths=true 时）正文中的裸路径
// - 对非 Markdown 文本（.txt/.json/.yaml/.csv/.xml 等）：提取裸相对路径（供只读检查告警）
func ExtractPathCandidates(text, fileExt, sourceDir string, includeBarePaths bool) []PathCandidate {
	var out []PathCandidate
	ext := strings.ToLower(strings.TrimSpace(fileExt))
	srcPrefix := config.NormalizePublicAssetPath(sourceDir)
	if srcPrefix == "" {
		srcPrefix = "source"
	}

	if ext == ".md" || ext == "" {
		cleaned := codeFenceRe.ReplaceAllString(text, " ")
		for _, target := range ExtractMarkdownLinkTargets(cleaned) {
			out = append(out, PathCandidate{Kind: CandMarkdownLink, Raw: target})
		}
		for _, span := range ExtractInlineCodeSpans(cleaned) {
			if LooksLikeInlineFilePath(span) {
				out = append(out, PathCandidate{Kind: CandInlineFile, Raw: span})
				continue
			}
			if LooksLikeStandaloneDirPath(span) {
				out = append(out, PathCandidate{Kind: CandInlineDir, Raw: span})
				continue
			}
			for _, tok := range ExtractCommandTokens(span) {
				out = append(out, PathCandidate{Kind: CandCommandToken, Raw: tok})
			}
		}
		for _, body := range ExtractShellFenceBodies(text) {
			for _, tok := range ExtractCommandTokens(body) {
				out = append(out, PathCandidate{Kind: CandCommandToken, Raw: tok})
			}
		}
		if includeBarePaths {
			prose := docMarkerStripRe.ReplaceAllString(cleaned, " ")
			prose = mdLinkFlexRe.ReplaceAllString(prose, " ")
			prose = inlineCodeSpanRe.ReplaceAllString(prose, " ")
			out = appendBareCandidates(out, prose, srcPrefix)
		}
		return out
	}

	// 非 Markdown 纯文本/结构化文件：仅扫描裸相对路径（不触发任何改写）
	if includeBarePaths {
		out = appendBareCandidates(out, text, srcPrefix)
	}
	return out
}

func appendBareCandidates(out []PathCandidate, text, srcPrefix string) []PathCandidate {
	bareSrcRe := regexp.MustCompile(`(?:^|[\s"'(\[（【=:：、])(` + regexp.QuoteMeta(srcPrefix) + `/[^\s"'()\[\]<>，。；：、）】》` + "`" + `]+)`)
	seen := make(map[string]bool)
	add := func(raw string) {
		p := trimCandidatePunct(raw)
		if p == "" || strings.Contains(p, "://") || strings.ContainsAny(p, "<>*{}") || strings.Contains(p, "...") {
			return
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, PathCandidate{Kind: CandBarePath, Raw: p})
		}
	}
	for _, re := range []*regexp.Regexp{bareDotRelRe, bareSrcRe, bareAgentRelRe, bareExtRelRe} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			if len(m) >= 2 {
				add(m[1])
			}
		}
	}
	return out
}
