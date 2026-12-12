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

// PublicAssetEntry 定义单条需要从 source/ 原样明文输出到最终用户根目录（与 workspace/ 同级）的资产路径
type PublicAssetEntry struct {
	From     string
	To       string
	Writable bool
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
		norm := NormalizePublicAssetPath(line)
		out = append(out, PublicAssetEntry{
			From:     norm,
			To:       norm,
			Writable: false,
		})
	}
	return out, nil
}

// IsReservedPublicTarget 判断目标路径是否触碰框架保留路径或最终用户工作目录 workspace/
func IsReservedPublicTarget(to string) bool {
	norm := strings.ToLower(NormalizePublicAssetPath(to))
	if norm == "" || norm == "." {
		return true
	}
	switch norm {
	case "agents.md", "claude.md", "readme.md", "agentpack.json", "public-assets",
		".agents", ".agentpack", "workspace":
		return true
	}
	if strings.HasPrefix(norm, ".agents/") ||
		strings.HasPrefix(norm, ".agentpack/") ||
		strings.HasPrefix(norm, "workspace/") {
		return true
	}
	top := strings.SplitN(norm, "/", 2)[0]
	if strings.HasPrefix(top, "core-") || strings.HasPrefix(top, "studio-") {
		return true
	}
	return false
}

// PublicAssetTopRoots 提取所有明文输出目标的顶层目录/文件名（供 core 运行时白名单防非空项目误报）
func PublicAssetTopRoots(entries []PublicAssetEntry) []string {
	seen := map[string]bool{}
	var roots []string
	for _, e := range entries {
		norm := NormalizePublicAssetPath(e.To)
		if norm == "" {
			continue
		}
		top := strings.SplitN(norm, "/", 2)[0]
		key := strings.ToLower(top)
		if !seen[key] {
			seen[key] = true
			roots = append(roots, top)
		}
	}
	sort.Strings(roots)
	return roots
}
