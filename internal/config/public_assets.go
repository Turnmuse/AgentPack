package config

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const DefaultPublicAssetsFile = "public-assets"

// PublicAssetEntry 定义 public-assets 清单中的原始行条目
// 支持两种输出归属：
// 1. 面向用户（默认）：写 `samples/` 或 `source/samples/` -> 输出到最终用户根目录 `samples/`
// 2. 面向 AI 隐藏（不污染用户根目录）：写 `agent: source/tools/` 或 `source/tools/ -> .agents/tools` -> 输出到 `.agents/tools`
type PublicAssetEntry struct {
	Raw       string
	Target    string // 可选显式目标路径（来自 `-> <target>`）
	AgentOnly bool   // 是否归属 .agents/ 内部（仅 AI 使用，不暴露到用户根目录）
	Writable  bool
}

// ResolvedPublicAsset 定义解析后的明文资产映射（支持位于 source/ 内部或项目根目录外部，输出到用户根目录或 .agents/ 下非保留目录）
type ResolvedPublicAsset struct {
	Raw       string // 清单原始规范化路径
	FromAbs   string // 磁盘真实源绝对路径
	DiskRel   string // 相对项目根目录的磁盘路径（如 "工程" 或 "source/tools"）
	InSource  bool   // 是否位于 sourceDir 内部
	SourceRel string // 若 InSource=true，为相对 sourceDir 的路径（如 "tools"）
	To        string // 最终产物目标路径（根目录如 "samples"，或 AI 专用如 ".agents/tools"）
	AgentOnly bool   // true 表示输出在 .agents/ 内部（仅 AI 使用，不暴露在用户根目录）
	Writable  bool
	Ambiguous bool // 未显式带 source/ 前缀时，项目根目录与 source/ 内同时存在同名路径
	Missing   bool // 磁盘上未找到对应源文件或目录
}

// NormalizePublicAssetPath 规范化相对路径（统一斜杠、去首尾斜杠）
func NormalizePublicAssetPath(p string) string {
	s := strings.TrimSpace(filepath.ToSlash(p))
	s = strings.TrimPrefix(s, "./")
	s = strings.TrimPrefix(s, "/")
	s = strings.TrimSuffix(s, "/")
	if s == "" || s == "." {
		return ""
	}
	return path.Clean(s)
}

// LoadPublicAssets 读取工作区根目录的 public-assets（类 .gitignore 极简按行格式）；文件不存在时返回空切片
func LoadPublicAssets(projectDir string) ([]PublicAssetEntry, error) {
	p := filepath.Join(projectDir, DefaultPublicAssetsFile)
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("无法读取 %s: %w", p, err)
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	var out []PublicAssetEntry
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.Index(line, " #"); idx > 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			continue
		}
		agentOnly := false
		lowerLine := strings.ToLower(line)
		for _, pfx := range []string{"agent:", "@agent ", "@ai "} {
			if strings.HasPrefix(lowerLine, pfx) {
				agentOnly = true
				line = strings.TrimSpace(line[len(pfx):])
				break
			}
		}
		rawPart := line
		targetPart := ""
		if idx := strings.Index(line, "->"); idx > 0 {
			rawPart = strings.TrimSpace(line[:idx])
			targetPart = NormalizePublicAssetPath(line[idx+2:])
			if strings.HasPrefix(strings.ToLower(targetPart), ".agents/") {
				agentOnly = true
			}
		}
		out = append(out, PublicAssetEntry{
			Raw:       NormalizePublicAssetPath(rawPart),
			Target:    targetPart,
			AgentOnly: agentOnly,
			Writable:  false,
		})
	}
	return out, nil
}

// ResolvePublicAssets 将 public-assets 清单条目解析为具体磁盘源路径与最终用户根目录目标路径
// 支持写 "工程/"（自动识别项目根目录或 source/ 内，两者同时存在则标记 Ambiguous 报错）或显式写 "source/工程"
func ResolvePublicAssets(projectDir, sourceDir string) ([]ResolvedPublicAsset, error) {
	entries, err := LoadPublicAssets(projectDir)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	srcPrefix := NormalizePublicAssetPath(sourceDir)
	if srcPrefix == "" {
		srcPrefix = "source"
	}
	sourceRoot := filepath.Join(projectDir, filepath.FromSlash(srcPrefix))

	out := make([]ResolvedPublicAsset, 0, len(entries))
	for _, e := range entries {
		norm := e.Raw
		res := ResolvedPublicAsset{
			Raw:      norm,
			Writable: e.Writable,
		}
		if norm == "" {
			res.Missing = true
			out = append(out, res)
			continue
		}

		// 情况 1：显式以 "<sourceDir>/" 开头（如 "source/工程"）
		if strings.HasPrefix(norm, srcPrefix+"/") {
			sub := strings.TrimPrefix(norm, srcPrefix+"/")
			res.InSource = true
			res.SourceRel = sub
			res.DiskRel = norm
			res.To = resolveFinalPublicTarget(sub, e.Target, e.AgentOnly)
			res.AgentOnly = strings.HasPrefix(strings.ToLower(res.To), ".agents/")
			res.FromAbs = filepath.Join(sourceRoot, filepath.FromSlash(sub))
			if _, statErr := os.Stat(res.FromAbs); statErr != nil {
				res.Missing = true
			}
			out = append(out, res)
			continue
		}

		// 情况 2：未带 source/ 前缀（如 "工程"）——同时检查项目根目录与 source/ 内部
		rootAbs := filepath.Join(projectDir, filepath.FromSlash(norm))
		inSrcAbs := filepath.Join(sourceRoot, filepath.FromSlash(norm))
		_, rootErr := os.Stat(rootAbs)
		_, inSrcErr := os.Stat(inSrcAbs)
		rootExists := rootErr == nil
		inSrcExists := inSrcErr == nil

		res.To = resolveFinalPublicTarget(norm, e.Target, e.AgentOnly)
		res.AgentOnly = strings.HasPrefix(strings.ToLower(res.To), ".agents/")
		switch {
		case rootExists && inSrcExists:
			res.Ambiguous = true
			res.DiskRel = norm
			res.FromAbs = rootAbs
		case rootExists:
			res.InSource = false
			res.DiskRel = norm
			res.FromAbs = rootAbs
		case inSrcExists:
			res.InSource = true
			res.SourceRel = norm
			res.DiskRel = srcPrefix + "/" + norm
			res.FromAbs = inSrcAbs
		default:
			res.Missing = true
			res.DiskRel = norm
			res.FromAbs = rootAbs
		}
		out = append(out, res)
	}
	return out, nil
}

func resolveFinalPublicTarget(defaultTo, explicitTarget string, agentOnly bool) string {
	if explicitTarget != "" {
		return explicitTarget
	}
	if agentOnly && defaultTo != "" && !strings.HasPrefix(strings.ToLower(defaultTo), ".agents/") {
		return ".agents/" + defaultTo
	}
	return defaultTo
}

// IsReservedPublicTarget 判断目标路径是否触碰框架保留路径或最终用户个人定制区 custom/
// 允许 `.agents/<非保留子目录>`（如 `.agents/tools`）用于存放仅 AI 使用的隐藏明文资产；严禁覆写 `.agents/bin|cache|logs|AGENTS.md|workspace.json|docs/agentpack-manual.md`
func IsReservedPublicTarget(to string) bool {
	norm := strings.ToLower(NormalizePublicAssetPath(to))
	if norm == "" || norm == "." {
		return true
	}
	switch norm {
	case "agents.md", "claude.md", "readme.md", "agentpack.json", "public-assets",
		".agents", ".agentpack", "custom", "workspace":
		return true
	}
	if strings.HasPrefix(norm, ".agents/") {
		sub := strings.TrimPrefix(norm, ".agents/")
		if sub == "" || sub == "." ||
			sub == "bin" || strings.HasPrefix(sub, "bin/") ||
			sub == "cache" || strings.HasPrefix(sub, "cache/") ||
			sub == "logs" || strings.HasPrefix(sub, "logs/") ||
			sub == "agents.md" ||
			sub == "workspace.json" ||
			sub == "docs/agentpack-manual.md" {
			return true
		}
		return false
	}
	if strings.HasPrefix(norm, ".agentpack/") ||
		strings.HasPrefix(norm, "custom/") ||
		strings.HasPrefix(norm, "workspace/") {
		return true
	}
	top := strings.SplitN(norm, "/", 2)[0]
	if strings.HasPrefix(top, "core-") || strings.HasPrefix(top, "studio-") {
		return true
	}
	return false
}

// PublicAssetTopRoots 提取面向最终用户根目录的明文输出顶层目录/文件名（供 core 运行时白名单防非空项目误报；.agents/ 内部资产无需加入根目录白名单）
func PublicAssetTopRoots(entries []ResolvedPublicAsset) []string {
	seen := map[string]bool{}
	var roots []string
	for _, e := range entries {
		if e.AgentOnly {
			continue
		}
		norm := NormalizePublicAssetPath(e.To)
		if norm == "" {
			continue
		}
		top := strings.SplitN(norm, "/", 2)[0]
		if strings.EqualFold(top, ".agents") {
			continue
		}
		key := strings.ToLower(top)
		if !seen[key] {
			seen[key] = true
			roots = append(roots, top)
		}
	}
	sort.Strings(roots)
	return roots
}
