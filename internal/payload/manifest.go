package payload

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"agentpack/internal/config"
)

// AssetKind 表示打包资产在最终产物中的去向分类
type AssetKind uint8

const (
	AssetNone      AssetKind = iota // 未纳入打包或框架忽略的内部文件（如 source/README.md）
	AssetCoreDoc                    // 加密/压缩打入 core 二进制的知识文档（always / on_demand）
	AssetPublic                     // 按 public-assets 声明原样拷贝到用户根目录或 .agents/ 的明文资产
	AssetStudioWeb                  // 打入 studio 二进制的静态 Web 目录
	AssetAction                     // 编译进 core 子命令的业务动作源码/入口
)

// PublicFilePair 记录单个 public-assets 物理文件的源路径与成品目标路径映射
type PublicFilePair struct {
	SrcAbs    string
	DstRel    string
	InSource  bool
	SourceRel string
	AgentOnly bool
	Writable  bool
}

// AssetManifest 统一记录本次打包的全部受管资产清单（Single Source of Truth），
// 供 collect / checker / verifier 三方共用，消除归类逻辑重复与口径漂移。
type AssetManifest struct {
	ProjectDir      string
	SourceDir       string // 规范化后的 sourceDir（如 "source"）
	PublicSourceMap map[string]string
	PublicPairs     []PublicFilePair
	PublicEntries   []config.ResolvedPublicAsset
	StudioWebPrefix string   // 相对 sourceDir 的 web 目录前缀
	ActionPrefixes  []string // 相对 sourceDir 的 action 入口前缀
	ActionDevRels   []string // 相对项目根目录的 action 入口前缀（兼容在 source/ 外的 action）
	CoreDocSet      map[string]bool
	CoreDocTargets  map[string]string // sourceRel -> ShortID (on_demand) 或 sourceRel (always)
}

// IsIgnoredNoiseName 判断是否为应静默忽略的操作系统/占位杂项文件名
func IsIgnoredNoiseName(name string) bool {
	lower := strings.ToLower(name)
	return lower == ".ds_store" || lower == "thumbs.db" || lower == "desktop.ini" || lower == ".gitkeep" || lower == ".keep"
}

// BuildAssetManifest 统一扫描并构建覆盖 CoreDoc / PublicAsset / StudioWeb / Action 四类去向的完整资产清单
func BuildAssetManifest(projectDir string, cfg *config.Config, publicAssets []config.ResolvedPublicAsset) (*AssetManifest, error) {
	srcDirNorm := "source"
	if cfg != nil && strings.TrimSpace(cfg.SourceDir) != "" {
		srcDirNorm = config.NormalizePublicAssetPath(cfg.SourceDir)
		if srcDirNorm == "" {
			srcDirNorm = "source"
		}
	}
	srcRoot := filepath.Join(projectDir, filepath.FromSlash(srcDirNorm))

	m := &AssetManifest{
		ProjectDir:      projectDir,
		SourceDir:       srcDirNorm,
		PublicSourceMap: make(map[string]string),
		PublicEntries:   publicAssets,
		CoreDocSet:      make(map[string]bool),
		CoreDocTargets:  make(map[string]string),
	}

	if cfg != nil && cfg.StudioCLI.Enabled && strings.TrimSpace(cfg.StudioCLI.WebDir) != "" {
		w := strings.Trim(filepath.ToSlash(strings.TrimSpace(cfg.StudioCLI.WebDir)), "/")
		w = strings.TrimPrefix(w, srcDirNorm+"/")
		m.StudioWebPrefix = w
	} else if cfg != nil && strings.TrimSpace(cfg.StudioCLI.WebDir) != "" {
		w := strings.Trim(filepath.ToSlash(strings.TrimSpace(cfg.StudioCLI.WebDir)), "/")
		w = strings.TrimPrefix(w, srcDirNorm+"/")
		m.StudioWebPrefix = w
	} else {
		m.StudioWebPrefix = "web"
	}

	if cfg != nil {
		for _, act := range cfg.Actions {
			entry := strings.Trim(filepath.ToSlash(strings.TrimSpace(act.Entry)), "/")
			if entry == "" {
				continue
			}
			m.ActionDevRels = append(m.ActionDevRels, entry)
			if strings.HasPrefix(entry, srcDirNorm+"/") {
				m.ActionPrefixes = append(m.ActionPrefixes, strings.TrimPrefix(entry, srcDirNorm+"/"))
			} else {
				cand := filepath.Join(srcRoot, filepath.FromSlash(entry))
				if _, stErr := os.Stat(cand); stErr == nil {
					m.ActionPrefixes = append(m.ActionPrefixes, entry)
				}
			}
		}
	}

	for _, pub := range publicAssets {
		if pub.Missing || pub.Ambiguous || pub.FromAbs == "" {
			continue
		}
		info, err := os.Stat(pub.FromAbs)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			pair := PublicFilePair{
				SrcAbs:    pub.FromAbs,
				DstRel:    filepath.ToSlash(pub.To),
				InSource:  pub.InSource,
				SourceRel: filepath.ToSlash(pub.SourceRel),
				AgentOnly: pub.AgentOnly,
				Writable:  pub.Writable,
			}
			m.PublicPairs = append(m.PublicPairs, pair)
			if pub.InSource && pair.SourceRel != "" {
				m.PublicSourceMap[pair.SourceRel] = pair.DstRel
			}
			continue
		}
		_ = filepath.WalkDir(pub.FromAbs, func(cur string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				if d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			if IsIgnoredNoiseName(d.Name()) {
				return nil
			}
			sub, rErr := filepath.Rel(pub.FromAbs, cur)
			if rErr != nil {
				return nil
			}
			subSlash := filepath.ToSlash(sub)
			dstRel := path.Join(filepath.ToSlash(pub.To), subSlash)
			srcRel := ""
			if pub.InSource {
				srcRel = path.Join(filepath.ToSlash(pub.SourceRel), subSlash)
				m.PublicSourceMap[srcRel] = dstRel
			}
			m.PublicPairs = append(m.PublicPairs, PublicFilePair{
				SrcAbs:    cur,
				DstRel:    dstRel,
				InSource:  pub.InSource,
				SourceRel: srcRel,
				AgentOnly: pub.AgentOnly,
				Writable:  pub.Writable,
			})
			return nil
		})
	}

	return m, nil
}

func matchManifestPrefix(rel, prefix string) bool {
	if prefix == "" {
		return false
	}
	return rel == prefix || strings.HasPrefix(rel, prefix+"/")
}

// ClassifySourceRel 判定 sourceDir 下相对路径的最终打包归属
func (m *AssetManifest) ClassifySourceRel(relSlash string) AssetKind {
	norm := path.Clean(strings.TrimPrefix(filepath.ToSlash(relSlash), "/"))
	if norm == "." || norm == "" {
		return AssetNone
	}
	if strings.EqualFold(norm, "README.md") {
		return AssetNone
	}
	if _, ok := m.PublicSourceMap[norm]; ok {
		return AssetPublic
	}
	for _, pub := range m.PublicEntries {
		if pub.Missing || pub.Ambiguous || !pub.InSource || pub.SourceRel == "" {
			continue
		}
		if matchManifestPrefix(norm, pub.SourceRel) {
			return AssetPublic
		}
	}
	if m.CoreDocSet[norm] {
		return AssetCoreDoc
	}
	if matchManifestPrefix(norm, m.StudioWebPrefix) {
		return AssetStudioWeb
	}
	for _, ap := range m.ActionPrefixes {
		if matchManifestPrefix(norm, ap) {
			return AssetAction
		}
	}
	return AssetNone
}

// PopulateCoreDocTargets 在 Compile 分配好 shortID 后回填受管文档的目标映射
func (m *AssetManifest) PopulateCoreDocTargets(docsMeta map[string]*DocMeta) {
	for rel, meta := range docsMeta {
		m.CoreDocSet[rel] = true
		if meta != nil && meta.LoadMode == LoadOnDemand && meta.ID != "" {
			m.CoreDocTargets[rel] = meta.ID
		} else {
			m.CoreDocTargets[rel] = rel
		}
	}
}

// IsPackagedDevPath 判断相对于项目根目录的路径（文件或目录）是否已纳入本次打包清单中的任意一类
func (m *AssetManifest) IsPackagedDevPath(relFromProj string) bool {
	norm := path.Clean(strings.TrimPrefix(filepath.ToSlash(relFromProj), "./"))
	if norm == "" || norm == "." || strings.HasPrefix(norm, "..") {
		return false
	}
	// 1. 匹配 public-assets（DiskRel 或 To）
	for _, pub := range m.PublicEntries {
		if pub.Missing || pub.Ambiguous {
			continue
		}
		if matchManifestPrefix(norm, pub.DiskRel) || matchManifestPrefix(norm, pub.To) {
			return true
		}
	}
	// 2. 匹配 action 入口
	for _, ad := range m.ActionDevRels {
		if matchManifestPrefix(norm, ad) {
			return true
		}
	}
	// 3. 若位于 sourceDir 下，检查 CoreDoc / StudioWeb / ActionPrefixes
	if strings.HasPrefix(norm, m.SourceDir+"/") {
		sub := strings.TrimPrefix(norm, m.SourceDir+"/")
		if m.ClassifySourceRel(sub) != AssetNone {
			return true
		}
		// 也可能是 CoreDoc 的父目录（例如引用了 `rules/` 或 `templates/`）
		for docRel := range m.CoreDocSet {
			if strings.HasPrefix(docRel, sub+"/") {
				return true
			}
		}
	}
	return false
}
