package verifier

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"agentpack/internal/config"
	"agentpack/internal/payload"
	"agentpack/internal/plugin"
)

// Issue 表示打包前后对账验收发现的单条问题
type Issue struct {
	Level   string // "ERROR" | "WARN"
	Code    string // 结构化错误码（如 DROPPED_SOURCE_FILE、BROKEN_ASSET_PATH 等）
	Target  string // 涉及的文件、文档 ID 或产物路径
	Message string
}

// Stats 记录打包验收覆盖率与统计摘要
type Stats struct {
	ReleaseDir          string
	ZipPath             string
	SourceFilesTotal    int
	CoveredByCore       int
	CoveredByPublic     int
	CoveredByStudio     int
	CoveredByActions    int
	IgnoredSourceFiles  int
	DroppedSourceFiles  int
	VerifiedAlwaysPages int
	VerifiedOnDemand    int
	CheckedDocRefs      int
	CheckedAssetPaths   int
	ZipEntries          int
	NativeSmokeRan      bool
}

// Report 表示一次完整 verify 的结果
type Report struct {
	Stats  Stats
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
	buildKeyFlagRe   = regexp.MustCompile(`--k=([A-Za-z0-9_-]+)`)
	apDocRefRe       = regexp.MustCompile(`--ap-doc\s+([A-Za-z0-9_./-]+)`)
	hostAbsPathRe    = regexp.MustCompile(`(?:^|[\s` + "`" + `"'(\[（【])((?:/Users/[A-Za-z0-9._-]+/|/home/[A-Za-z0-9._-]+/|[A-Za-z]:\\Users\\[A-Za-z0-9._-]+\\)[^\s` + "`" + `"'()\[\]<>]+)`)
	privateDirRe     = regexp.MustCompile(`(?:^|[\s` + "`" + `"'(\[（【])(_personal/[^\s` + "`" + `"'()\[\]<>，。；：）】》]*)`)
)

// Run 自动读取项目 agentpack.json 与 public-assets，对成品目录、压缩包与编译后 CLI 执行 4 维全面对账验收。
func Run(projectDir string) (*Report, error) {
	return RunWithZips(projectDir, nil)
}

// RunWithZips 允许显式传入本次构建产出的一个或多个压缩包（支持 --split 分平台打包）；
// 若 zipPaths 为空，则默认检查 <pkgName>.zip，不存在时自动探测 <pkgName>-{mac,win,linux}.zip。
func RunWithZips(projectDir string, zipPaths []string) (*Report, error) {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(absDir)
	if err != nil {
		return nil, err
	}
	publicAssets, err := config.ResolvePublicAssets(absDir, cfg.SourceDir)
	if err != nil {
		return nil, err
	}

	pkgName := cfg.PackageDirName()
	releaseBase := filepath.Join(absDir, filepath.FromSlash(cfg.ReleaseDir))
	releaseDir := filepath.Join(releaseBase, pkgName)
	defaultZip := filepath.Join(releaseBase, pkgName+".zip")

	var targetZips []string
	isSplit := false
	if len(zipPaths) > 0 {
		targetZips = append(targetZips, zipPaths...)
		for _, zp := range targetZips {
			if filepath.Base(zp) != pkgName+".zip" {
				isSplit = true
				break
			}
		}
	} else if st, err := os.Stat(defaultZip); err == nil && !st.IsDir() {
		targetZips = []string{defaultZip}
	} else {
		for _, tag := range []string{"mac", "win", "linux"} {
			cand := filepath.Join(releaseBase, pkgName+"-"+tag+".zip")
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				targetZips = append(targetZips, cand)
				isSplit = true
			}
		}
	}

	primaryZip := defaultZip
	if len(targetZips) > 0 {
		primaryZip = targetZips[0]
	}

	rep := &Report{
		Stats: Stats{
			ReleaseDir: releaseDir,
			ZipPath:    primaryZip,
		},
	}

	if st, err := os.Stat(releaseDir); err != nil || !st.IsDir() {
		rep.add("ERROR", "MISSING_RELEASE_DIR", releaseDir, "未找到打包成品目录，请先运行 `agentpack build`")
		return rep, nil
	}
	if len(targetZips) == 0 {
		rep.add("ERROR", "MISSING_ZIP", defaultZip, "未找到成品压缩包 .zip，请先运行 `agentpack build`")
	}

	// 从成品 AGENTS.md 中提取真实构建密钥 --k
	buildKey := extractBuildKey(releaseDir)
	if buildKey == "" {
		rep.add("ERROR", "MISSING_BUILD_KEY", "AGENTS.md", "成品 AGENTS.md 中未找到构建密钥 --k=<key>")
		buildKey = payload.PlaceholderKey
	}

	bundle, err := payload.Compile(absDir, cfg, buildKey)
	if err != nil {
		return nil, fmt.Errorf("编译期载荷重建失败: %w", err)
	}

	// 维度 1：source/ 全量文件去向对账 + public-assets 逐文件 SHA-256 校验（直接复用 bundle.Manifest）
	verifySourceAndPublicAssets(absDir, cfg, bundle, releaseDir, rep)

	// 维度 3（置于运行二进制前执行，避免运行时生成的日志干扰）：成品目录 vs .zip 一致性与可执行权限核对
	for _, zp := range targetZips {
		if _, err := os.Stat(zp); err == nil {
			verifyReleaseZip(releaseDir, zp, isSplit, rep)
		} else {
			rep.add("ERROR", "MISSING_ZIP", zp, "未找到声明的成品压缩包 .zip")
		}
	}

	// 维度 2 & 维度 4：真机解码全量路径自洽核对 + 成品 CLI 实机冒烟测试
	verifyLiveBinaries(cfg, publicAssets, bundle, releaseDir, buildKey, rep)

	return rep, nil
}

func (r *Report) add(level, code, target, msg string) {
	r.Issues = append(r.Issues, Issue{
		Level:   level,
		Code:    code,
		Target:  target,
		Message: msg,
	})
}

func extractBuildKey(releaseDir string) string {
	raw, err := os.ReadFile(filepath.Join(releaseDir, "AGENTS.md"))
	if err != nil {
		return ""
	}
	m := buildKeyFlagRe.FindStringSubmatch(string(raw))
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func verifySourceAndPublicAssets(
	projectDir string,
	cfg *config.Config,
	bundle *payload.CompiledBundle,
	releaseDir string,
	rep *Report,
) {
	manifest := bundle.Manifest
	srcRoot := filepath.Join(projectDir, filepath.FromSlash(cfg.SourceDir))
	srcDirNorm := manifest.SourceDir

	for _, pub := range manifest.PublicEntries {
		if pub.Missing && pub.FromAbs != "" {
			rep.add("ERROR", "MISSING_PUBLIC_SOURCE", pub.Raw, fmt.Sprintf("public-assets 声明的源路径不存在: %s", pub.DiskRel))
		}
	}

	// 遍历 source/ 下每一个物理文件，直接复用 manifest.ClassifySourceRel 核对去向
	_ = filepath.WalkDir(srcRoot, func(cur string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if payload.IsIgnoredNoiseName(d.Name()) {
			return nil
		}
		rel, rErr := filepath.Rel(srcRoot, cur)
		if rErr != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)

		// source/README.md 是框架明文约定的开发者内部指南，不打包
		if strings.EqualFold(relSlash, "README.md") {
			rep.Stats.IgnoredSourceFiles++
			return nil
		}

		rep.Stats.SourceFilesTotal++

		switch manifest.ClassifySourceRel(relSlash) {
		case payload.AssetPublic:
			rep.Stats.CoveredByPublic++
		case payload.AssetCoreDoc:
			rep.Stats.CoveredByCore++
		case payload.AssetStudioWeb:
			rep.Stats.CoveredByStudio++
		case payload.AssetAction:
			rep.Stats.CoveredByActions++
		default:
			rep.Stats.DroppedSourceFiles++
			rep.add(
				"ERROR",
				"DROPPED_SOURCE_FILE",
				path.Join(srcDirNorm, relSlash),
				"该文件未加密打入 core、未在 public-assets 声明输出，也不属于 studioCli.webDir 或 actions，打包时已被静默忽略；请将其加入 public-assets（如 `agent: ...`）或移出 source/",
			)
		}
		return nil
	})

	// 逐文件核对所有 public-assets 在成品目录中存在且内容 SHA-256 完全一致
	for _, pair := range manifest.PublicPairs {
		dstAbs := filepath.Join(releaseDir, filepath.FromSlash(pair.DstRel))
		if st, err := os.Stat(dstAbs); err != nil || st.IsDir() {
			rep.add("ERROR", "MISSING_PUBLIC_ASSET", pair.DstRel, "public-assets 声明的文件未出现在成品目录中")
			continue
		}
		hSrc, err1 := fileSHA256(pair.SrcAbs)
		hDst, err2 := fileSHA256(dstAbs)
		if err1 != nil || err2 != nil || hSrc != hDst {
			rep.add("ERROR", "PUBLIC_ASSET_HASH_MISMATCH", pair.DstRel, "成品文件与源文件内容哈希不一致，请重新运行 `agentpack build`")
		}
	}
}

func verifyReleaseZip(releaseDir, zipPath string, isSplit bool, rep *Report) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		rep.add("ERROR", "ZIP_OPEN_FAIL", zipPath, fmt.Sprintf("无法打开成品压缩包: %v", err))
		return
	}
	defer zr.Close()

	zipFiles := map[string]*zip.File{}
	for _, f := range zr.File {
		name := strings.TrimPrefix(filepath.ToSlash(f.Name), "./")
		if strings.HasSuffix(name, "/") {
			continue
		}
		zipFiles[name] = f
	}
	rep.Stats.ZipEntries += len(zipFiles)

	var zipKeys []string
	for k := range zipFiles {
		zipKeys = append(zipKeys, k)
	}
	sort.Strings(zipKeys)

	// 以纯净临时目录打出的 .zip 为官方产物基准，逐项核对成品目录中的官方文件存在、大小一致且权限正确；
	// 不遍历也不报错成品目录中用户自行保留的本地文件/工程目录。
	for _, rel := range zipKeys {
		if strings.HasPrefix(rel, ".agents/logs/") || strings.HasPrefix(rel, ".agents/cache/") {
			continue
		}
		zf := zipFiles[rel]
		fullPath := filepath.Join(releaseDir, filepath.FromSlash(rel))
		info, statErr := os.Stat(fullPath)
		if statErr != nil || info.IsDir() {
			rep.add("WARN", "ZIP_EXTRA_FILE", rel, "成品 .zip 中存在成品目录已移除的文件，建议重新运行 `agentpack build`")
			continue
		}
		// 分平台 zip 中的受管入口文档仅渲染单平台指令，允许与全平台成品目录字节数不同
		isSplitEntryDoc := isSplit && (rel == "AGENTS.md" || rel == "CLAUDE.md" || rel == ".agents/AGENTS.md")
		if !isSplitEntryDoc && uint64(info.Size()) != zf.UncompressedSize64 {
			rep.add("ERROR", "ZIP_SIZE_MISMATCH", rel, fmt.Sprintf("成品目录大小 (%dB) 与 .zip 内大小 (%dB) 不一致", info.Size(), zf.UncompressedSize64))
		}
		if strings.HasPrefix(rel, ".agents/bin/") && !strings.HasSuffix(strings.ToLower(rel), ".exe") {
			if zf.Mode()&0111 == 0 {
				rep.add("ERROR", "ZIP_NO_EXEC_BIT", rel, "Unix 二进制在 .zip 压缩包中缺少可执行权限位 (0755)")
			}
			if runtime.GOOS != "windows" && info.Mode()&0111 == 0 {
				rep.add("ERROR", "DISK_NO_EXEC_BIT", rel, "Unix 二进制在成品目录中缺少可执行权限位 (0755)")
			}
		}
	}
}

func nativeBinSuffix() string {
	switch runtime.GOOS {
	case "darwin":
		return "-mac"
	case "windows":
		return "-win.exe"
	default:
		return "-linux"
	}
}

func verifyLiveBinaries(
	cfg *config.Config,
	publicAssets []config.ResolvedPublicAsset,
	bundle *payload.CompiledBundle,
	releaseDir string,
	buildKey string,
	rep *Report,
) {
	suffix := nativeBinSuffix()
	coreBin := filepath.Join(releaseDir, ".agents", "bin", cfg.CoreCLI.BinaryPrefix+suffix)
	if st, err := os.Stat(coreBin); err != nil || st.IsDir() {
		rep.add("WARN", "SKIP_NATIVE_DECODE", coreBin, fmt.Sprintf("未找到当前平台 (%s) 可执行核心 CLI，已跳过真机解码与实机冒烟测试（如需本机实测请使用 `--target native` 或 `--target all`）", runtime.GOOS))
		return
	}
	rep.Stats.NativeSmokeRan = true

	runCore := func(args ...string) (string, error) {
		cmd := exec.Command(coreBin, args...)
		cmd.Dir = releaseDir
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	// 维度 4a：实机冒烟 --ap-status 与 --ap-check
	statusOut, err := runCore("--agent", "--ap-status")
	if err != nil {
		rep.add("ERROR", "CLI_SMOKE_STATUS_FAIL", coreBin, fmt.Sprintf("core --agent --ap-status 执行失败: %v\n%s", err, strings.TrimSpace(statusOut)))
	} else {
		if !strings.Contains(statusOut, "CustomDirState: OK") {
			rep.add("ERROR", "CLI_CUSTOM_DIR_NOT_OK", ".agents/workspace.json", fmt.Sprintf("成品 --ap-status 显示个人定制区异常:\n%s", strings.TrimSpace(statusOut)))
		}
		if strings.Contains(statusOut, "[NON_EMPTY_PROJECT]") {
			rep.add("WARN", "UNEXPECTED_NON_EMPTY_ROOT", releaseDir, "刚打包完成的成品根目录触发了 [NON_EMPTY_PROJECT]，请检查是否存在未登记的额外顶层文件")
		}
	}

	checkOut, err := runCore("--agent", "--ap-check")
	if err != nil || !strings.Contains(checkOut, "[OK]") {
		rep.add("ERROR", "CLI_SMOKE_CHECK_FAIL", coreBin, fmt.Sprintf("core --agent --ap-check 未通过: %v\n%s", err, strings.TrimSpace(checkOut)))
	}

	// 维度 4b：若启用 studioCli，核对本机 studio 二进制存在且可正常响应 --version
	if cfg.StudioCLI.Enabled {
		studioBin := filepath.Join(releaseDir, ".agents", "bin", cfg.StudioCLI.BinaryPrefix+suffix)
		if st, err := os.Stat(studioBin); err != nil || st.IsDir() {
			rep.add("ERROR", "MISSING_STUDIO_BIN", studioBin, "已启用 studioCli，但成品中缺少当前平台的 studio 可执行文件")
		} else {
			cmd := exec.Command(studioBin, "--version")
			cmd.Dir = releaseDir
			if out, sErr := cmd.CombinedOutput(); sErr != nil {
				rep.add("ERROR", "STUDIO_SMOKE_FAIL", studioBin, fmt.Sprintf("studio --version 冒烟测试失败: %v\n%s", sErr, strings.TrimSpace(string(out))))
			}
		}
	}

	// 收集全部合法按需文档 ID（业务 on_demand 文档 + 内置最终用户治理插件主题）
	validDocIDs := map[string]bool{}
	for _, doc := range bundle.OnDemandDocs {
		validDocIDs[doc.ID] = true
	}
	if pluginRules, pErr := plugin.CollectDefaultEndUserRules(nil); pErr == nil {
		for _, pr := range pluginRules {
			validDocIDs[pr.PluginID+"/"+pr.Topic] = true
			if strings.EqualFold(pr.Topic, "SKILL") {
				validDocIDs[pr.PluginID] = true
			}
		}
	}

	// 收集已声明的面向用户根目录 public-assets 前缀，用于校验解码正文中的公开资产路径
	var rootPublicPrefixes []string
	for _, pub := range publicAssets {
		if pub.AgentOnly || pub.Missing {
			continue
		}
		p := strings.Trim(filepath.ToSlash(pub.To), "/")
		if p != "" {
			rootPublicPrefixes = append(rootPublicPrefixes, p)
		}
	}
	srcDirNorm := bundle.Manifest.SourceDir

	type decodedDoc struct {
		label         string
		text          string
		isAlwaysPage1 bool
	}
	var decodedDocs []decodedDoc

	// 维度 2a：真机拉取全部常驻分片 --load 1..N
	totalPages := len(bundle.AlwaysChunks)
	if totalPages == 0 {
		totalPages = 1
	}
	for page := 1; page <= totalPages; page++ {
		out, lErr := runCore("--agent", "--load", fmt.Sprintf("%d", page), "--k="+buildKey)
		if lErr != nil {
			rep.add("ERROR", "CORE_LOAD_FAIL", fmt.Sprintf("--load %d", page), fmt.Sprintf("拉取常驻分片失败: %v", lErr))
			continue
		}
		if page == 1 && !strings.Contains(out, "[CORE_RULES_START]") {
			rep.add("ERROR", "CORE_DECRYPT_FAIL", "--load 1", "使用成品 AGENTS.md 中的密钥未能解密 --load 1（输出不含 [CORE_RULES_START]）")
			continue
		}
		rep.Stats.VerifiedAlwaysPages++
		decodedDocs = append(decodedDocs, decodedDoc{
			label:         fmt.Sprintf("load:%d", page),
			text:          out,
			isAlwaysPage1: page == 1,
		})
	}

	// 维度 2b：真机拉取全部 on_demand 文档 --ap-doc <id>
	for _, doc := range bundle.OnDemandDocs {
		out, dErr := runCore("--agent", "--ap-doc", doc.ID, "--k="+buildKey)
		if dErr != nil || strings.Contains(out, "[AP_DOC_NOT_FOUND]") || strings.TrimSpace(out) == "" {
			rep.add("ERROR", "CORE_DOC_FETCH_FAIL", doc.ID, fmt.Sprintf("无法通过 core --ap-doc %s 拉取按需文档（原文件: %s）", doc.ID, doc.RelPath))
			continue
		}
		rep.Stats.VerifiedOnDemand++
		decodedDocs = append(decodedDocs, decodedDoc{
			label: fmt.Sprintf("ap-doc:%s (%s)", doc.ID, doc.RelPath),
			text:  out,
		})
	}

	// 维度 2c：扫描所有解码后文档，校验 --ap-doc ID、.agents/ 资产路径、残留 source/ 路径与隐私泄漏
	checkedIDs := map[string]bool{}
	checkedAssets := map[string]bool{}
	reportedIssues := map[string]bool{}
	addUnique := func(level, code, target, msg string) {
		key := level + "|" + code + "|" + target + "|" + msg
		if reportedIssues[key] {
			return
		}
		reportedIssues[key] = true
		rep.add(level, code, target, msg)
	}

	for _, dd := range decodedDocs {
		// 1) 校验全部 --ap-doc <id> 引用
		for _, m := range apDocRefRe.FindAllStringSubmatch(dd.text, -1) {
			id := strings.TrimRight(m[1], ".,;:)]}'\"`")
			if id == "" || strings.ContainsAny(id, "<>[]*...") {
				continue
			}
			if !checkedIDs[id] {
				checkedIDs[id] = true
				rep.Stats.CheckedDocRefs++
			}
			if !validDocIDs[id] {
				addUnique("ERROR", "BROKEN_DOC_ID", dd.label, fmt.Sprintf("引用了不存在的按需文档短 ID: `--ap-doc %s`", id))
			}
		}

		// 仅提取业务正文部分做路径与泄漏检查（跳过 AgentPack 框架顶部固定说明头）
		businessText := dd.text
		if dd.isAlwaysPage1 {
			if idx := strings.Index(businessText, "## PART 0:"); idx >= 0 {
				businessText = businessText[idx:]
			} else if idx := strings.Index(businessText, "[DOC:"); idx >= 0 {
				businessText = businessText[idx:]
			}
		}

		// 2 & 3) 复用与 checker 相同的 ExtractPathCandidates 提取路径，校验成品资产存在性与开发期路径零残留
		for _, cand := range payload.ExtractPathCandidates(businessText, ".md", cfg.SourceDir, true) {
			rawP := trimTrailingPathPunct(cand.Raw)
			if rawP == "" || strings.ContainsAny(rawP, "<>*{}[]") || strings.Contains(rawP, "...") {
				continue
			}
			normP := strings.TrimPrefix(filepath.ToSlash(rawP), "./")
			// 3a) 检查是否残留未改写的 <sourceDir>/... 原始开发路径（不限子目录名，兼容自定义 sourceDir）
			if strings.HasPrefix(normP, srcDirNorm+"/") || strings.HasPrefix(strings.ToLower(normP), strings.ToLower(srcDirNorm)+"/") {
				relToSrc := normP[len(srcDirNorm)+1:]
				isTopCategoryDir := strings.HasSuffix(relToSrc, "/") && !strings.Contains(strings.TrimSuffix(relToSrc, "/"), "/")
				if relToSrc != "" && !strings.EqualFold(relToSrc, "README.md") && !isTopCategoryDir {
					addUnique("ERROR", "RAW_SOURCE_PATH_LEAK", dd.label, fmt.Sprintf("打包后正文中残留未改写的开发期路径: `%s`", rawP))
					continue
				}
			}
			// 2a) 校验 .agents/<非系统保留路径>（支持带引号/空格及未加引号的中文路径）在成品中真实存在
			if strings.HasPrefix(normP, ".agents/") {
				if isSystemDotAgentsPath(normP) {
					continue
				}
				if !checkedAssets[normP] {
					checkedAssets[normP] = true
					rep.Stats.CheckedAssetPaths++
				}
				absAsset := filepath.Join(releaseDir, filepath.FromSlash(normP))
				if _, stErr := os.Stat(absAsset); stErr != nil {
					addUnique("ERROR", "BROKEN_ASSET_PATH", dd.label, fmt.Sprintf("成品中找不到被引用的资产路径: `%s`", normP))
				}
				continue
			}
			// 2b) 校验根目录 public-assets 路径在成品中真实存在
			for _, pubPfx := range rootPublicPrefixes {
				if normP == pubPfx || strings.HasPrefix(normP, pubPfx+"/") {
					if !checkedAssets[normP] {
						checkedAssets[normP] = true
						rep.Stats.CheckedAssetPaths++
					}
					absAsset := filepath.Join(releaseDir, filepath.FromSlash(normP))
					if _, stErr := os.Stat(absAsset); stErr != nil {
						addUnique("ERROR", "BROKEN_ASSET_PATH", dd.label, fmt.Sprintf("成品中找不到被引用的公开资产路径: `%s`", normP))
					}
					break
				}
			}
		}

		// 4) 检查业务正文中是否泄漏本机绝对路径或开发者私密目录 _personal/
		for _, m := range hostAbsPathRe.FindAllStringSubmatch(businessText, -1) {
			p := trimTrailingPathPunct(m[1])
			if strings.Contains(p, "...") || strings.Contains(p, "<") {
				continue
			}
			addUnique("ERROR", "ABS_PATH_LEAK", dd.label, fmt.Sprintf("打包后正文中泄漏本机绝对路径: `%s`", p))
		}
		for _, m := range privateDirRe.FindAllStringSubmatch(businessText, -1) {
			p := trimTrailingPathPunct(m[1])
			addUnique("ERROR", "PRIVATE_DIR_LEAK", dd.label, fmt.Sprintf("打包后正文中泄漏开发者私密路径: `%s`", p))
		}
	}
}

func isSystemDotAgentsPath(p string) bool {
	p = strings.TrimSuffix(strings.ToLower(p), "/")
	switch p {
	case ".agents", ".agents/bin", ".agents/cache", ".agents/logs",
		".agents/agents.md", ".agents/workspace.json", ".agents/llms.txt",
		".agents/memory.md", ".agents/features.md", ".agents/docs", ".agents/docs/index.md",
		".agents/docs/agentpack-manual.md":
		return true
	}
	return strings.HasPrefix(p, ".agents/bin/") ||
		strings.HasPrefix(p, ".agents/cache/") ||
		strings.HasPrefix(p, ".agents/logs/")
}

func trimTrailingPathPunct(s string) string {
	s = strings.TrimSpace(s)
	for len(s) > 0 {
		last := s[len(s)-1]
		if strings.ContainsRune(".,;:)]}'\"`", rune(last)) {
			s = s[:len(s)-1]
			continue
		}
		break
	}
	return strings.TrimRight(s, "。，；：）】》")
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
