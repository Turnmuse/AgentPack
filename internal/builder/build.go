package builder

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"agentpack/docs"
	"agentpack/internal/config"
	"agentpack/internal/i18n"
	"agentpack/internal/payload"
	"agentpack/internal/plugin"
	"agentpack/internal/security"
	"agentpack/internal/templates"
)

type Options struct {
	Target     string           // native | mac | win | linux | all，支持逗号/加号组合如 mac,win 或 mac,win,linux
	SplitZip   bool             // 为 true 时按目标平台分别产出 <name>-v<ver>-mac.zip / -win.zip / -linux.zip
	OnProgress func(msg string) // 可选：构建阶段进度回调（人机终端实时提示，避免长时间静默）
}

type Result struct {
	ReleaseDir   string
	ZipPath      string   // 主成品压缩包路径（SplitZip=true 时为首个分平台包路径）
	ZipPaths     []string // 本次构建产出的全部成品压缩包路径
	BackupDir    string
	BuildKey     string
	Stats        payload.Stats
	BuiltFiles   []string
	HasWebDir    bool
	ObfuscatedGo bool
}



// Build 编译生成非阻塞核心 CLI（放于 .agents/bin/）、全英文受保护双入口（AGENTS.md + CLAUDE.md + .agents/AGENTS.md）、用户配置与成品 zip
func Build(projectDir string, opts Options) (*Result, error) {
	for _, iss := range plugin.ValidateAll() {
		if iss.Level == "ERROR" {
			return nil, fmt.Errorf("内置插件规范校验失败 [%s] %s: %s", iss.Plugin, iss.Path, iss.Message)
		}
	}

	cfg, err := config.Load(projectDir)
	if err != nil {
		return nil, err
	}
	publicAssets, err := config.ResolvePublicAssets(projectDir, cfg.SourceDir)
	if err != nil {
		return nil, err
	}

	buildKey, err := security.GenerateBuildKey()
	if err != nil {
		return nil, err
	}

	bundle, err := payload.Compile(projectDir, cfg, buildKey)
	if err != nil {
		return nil, err
	}

	buildTime := time.Now().Format("2006-01-02 15:04:05")
	buildBaseDir := filepath.Join(projectDir, cfg.ReleaseDir)
	pkgName := cfg.PackageDirName()
	releaseDir := filepath.Join(buildBaseDir, pkgName)
	if err := os.MkdirAll(buildBaseDir, 0755); err != nil {
		return nil, err
	}
	// 1. 先在同盘建立干净临时目录完成全部构建，中途报错自动清理，原成品目录零损伤
	stagingDir, err := os.MkdirTemp(buildBaseDir, ".staging-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stagingDir)

	binDir := filepath.Join(stagingDir, ".agents", "bin")
	if err := os.MkdirAll(binDir, 0755); err != nil {
		return nil, err
	}

	targets, err := resolveTargets(opts.Target)
	if err != nil {
		return nil, err
	}
	var builtFiles []string
	emitProgress := func(format string, args ...any) {
		if opts.OnProgress != nil {
			opts.OnProgress(fmt.Sprintf(format, args...))
		}
	}

	// 从全局受管模板索引渲染最终用户侧全英文受管入口（明牌写入编译期确定的分片指令与 --agent --k=<buildKey>）
	tplVars := buildEndUserTemplateVars(cfg, targets, buildKey, len(bundle.AlwaysChunks))
	rootAgentsTpl, reg, err := templates.RenderByID("user-root-agents", tplVars)
	if err != nil {
		return nil, err
	}
	rootClaudeTpl, _, err := templates.RenderByID("user-root-claude", tplVars)
	if err != nil {
		return nil, err
	}
	dotAgentsTpl, _, err := templates.RenderByID("user-dot-agents", tplVars)
	if err != nil {
		return nil, err
	}

	// 1. 编译非阻塞核心 CLI（core -> release/.agents/bin/）
	coreSrcDir, err := os.MkdirTemp("", "agentpack-core-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(coreSrcDir)

	if err := os.WriteFile(filepath.Join(coreSrcDir, "go.mod"), []byte("module corecli\n\ngo 1.22\n"), 0644); err != nil {
		return nil, err
	}
	configGenCode := generateCoreConfigGo(
		cfg.Name,
		cfg.Version,
		buildTime,
		cfg.Registry.ManifestURL,
		buildKey,
		rootAgentsTpl.ManagedBlock,
		rootClaudeTpl.ManagedBlock,
		dotAgentsTpl.ManagedBlock,
		reg.ManagedStartMarker,
		reg.ManagedEndMarker,
		cfg.CoreCLI.BinaryPrefix,
		config.PublicAssetTopRoots(publicAssets),
	)
	if err := os.WriteFile(filepath.Join(coreSrcDir, "config_gen.go"), []byte(configGenCode), 0644); err != nil {
		return nil, err
	}
	for _, pair := range []struct {
		tmpl string
		dest string
	}{
		{"main.go.tmpl", "main.go"},
		{"console_unix.go.tmpl", "console_unix.go"},
		{"console_windows.go.tmpl", "console_windows.go"},
	} {
		raw, rErr := readCoreSrcTemplate(pair.tmpl)
		if rErr != nil {
			return nil, fmt.Errorf("读取核心 CLI 源码模板 %s 失败: %w", pair.tmpl, rErr)
		}
		if err := os.WriteFile(filepath.Join(coreSrcDir, pair.dest), raw, 0644); err != nil {
			return nil, err
		}
	}

	now := time.Now()
	vars := map[string]string{
		"PROJECT_NAME": cfg.Name,
		"VERSION":      cfg.Version,
		"DATE":         now.Format("2006-01-02"),
		"DATETIME":     now.Format("2006-01-02 15:04"),
		"BUILD_KEY":    buildKey,
	}
	initFiles, err := plugin.CollectDefaultEndUserTemplates(vars)
	if err != nil {
		return nil, fmt.Errorf("收集最终用户初始化模板失败: %w", err)
	}
	pluginRules, err := plugin.CollectDefaultEndUserRules(vars)
	if err != nil {
		return nil, fmt.Errorf("收集最终用户按需规范失败: %w", err)
	}
	pluginsGenCode, err := generatePluginsGenGo(bundle.AlwaysChunks, bundle.OnDemandDocs, initFiles, pluginRules)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(coreSrcDir, "plugins_gen.go"), []byte(pluginsGenCode), 0644); err != nil {
		return nil, err
	}

	obfuscatedGo := false
	for idx, t := range targets {
		outName := cfg.CoreCLI.BinaryPrefix + t.suffix
		outPath := filepath.Join(binDir, outName)
		archLabel := t.goos + "/" + t.goarch
		if t.universalMac {
			archLabel = "darwin/arm64+amd64 Universal 2"
		}
		emitProgress("[%d/%d] 正在编译核心 CLI 与内嵌动作: %s (%s)...", idx+1, len(targets), outName, archLabel)

		if t.universalMac {
			usedGarble, err := buildUniversalMacCore(projectDir, coreSrcDir, outPath, cfg.Actions, cfg.Security.ObfuscateGo)
			if err != nil {
				return nil, fmt.Errorf("编译 %s 失败: %w", outName, err)
			}
			if usedGarble {
				obfuscatedGo = true
			}
		} else {
			builtActs, err := buildActionsForTarget(projectDir, cfg.Actions, t, cfg.Security.ObfuscateGo)
			if err != nil {
				return nil, fmt.Errorf("构建目标 %s/%s 的业务动作失败: %w", t.goos, t.goarch, err)
			}
			if err := writeActionsGenGo(coreSrcDir, builtActs); err != nil {
				return nil, err
			}
			usedGarble, err := compileGoBinary(coreSrcDir, outPath, t.goos, t.goarch, cfg.Security.ObfuscateGo)
			if err != nil {
				return nil, fmt.Errorf("编译 %s 失败: %w", outName, err)
			}
			if usedGarble {
				obfuscatedGo = true
			}
		}
		builtFiles = append(builtFiles, filepath.ToSlash(filepath.Join(".agents", "bin", outName)))
	}

	// 2. 编译后台预览服务 CLI（studio -> release/.agents/bin/，仅当 studioCli.enabled 且 source/<webDir>/index.html 存在）
	hasWebDir := false
	if cfg.StudioCLI.Enabled {
		webDirName := strings.TrimSpace(cfg.StudioCLI.WebDir)
		if webDirName == "" {
			webDirName = "web"
		}
		webSrcRoot := filepath.Join(projectDir, cfg.SourceDir, filepath.FromSlash(webDirName))
		if _, err := os.Stat(filepath.Join(webSrcRoot, "index.html")); err != nil {
			return nil, fmt.Errorf("已启用 studioCli，但未找到静态网页入口 %s: %w", filepath.Join(webSrcRoot, "index.html"), err)
		}
		hasWebDir = true
		emitProgress("正在编译预览服务 CLI (%s)...", cfg.StudioCLI.BinaryPrefix)
		studioFiles, sErr := buildStudioCLI(cfg, webSrcRoot, targets, binDir, buildTime)
		if sErr != nil {
			return nil, fmt.Errorf("构建 studio 预览服务失败: %w", sErr)
		}
		builtFiles = append(builtFiles, studioFiles...)
	}

	// 3. 写入全英文受管入口 AGENTS.md + CLAUDE.md + .agents/AGENTS.md + .agents/workspace.json + 使用手册（全部写入临时目录）
	if err := os.WriteFile(filepath.Join(stagingDir, "AGENTS.md"), []byte(rootAgentsTpl.ManagedBlock+"\n"), 0644); err != nil {
		return nil, err
	}
	builtFiles = append(builtFiles, "AGENTS.md")

	if err := os.WriteFile(filepath.Join(stagingDir, "CLAUDE.md"), []byte(rootClaudeTpl.ManagedBlock+"\n"), 0644); err != nil {
		return nil, err
	}
	builtFiles = append(builtFiles, "CLAUDE.md")

	if err := os.WriteFile(filepath.Join(stagingDir, ".agents", "AGENTS.md"), []byte(dotAgentsTpl.ManagedBlock+"\n"), 0644); err != nil {
		return nil, err
	}
	builtFiles = append(builtFiles, ".agents/AGENTS.md")

	wsTpl, _, err := templates.RenderByID("user-workspace-json", nil)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(stagingDir, ".agents", "workspace.json"), []byte(wsTpl.ManagedBlock+"\n"), 0644); err != nil {
		return nil, err
	}
	builtFiles = append(builtFiles, ".agents/workspace.json")

	docsDir := filepath.Join(stagingDir, ".agents", "docs")
	if err := os.MkdirAll(docsDir, 0755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(docsDir, "agentpack-manual.md"), []byte(docs.EndUserManual()), 0644); err != nil {
		return nil, err
	}
	builtFiles = append(builtFiles, ".agents/docs/agentpack-manual.md")

	// 3b. 打包期预生成极简的用户个人定制区（custom/AGENTS.user.md）与 .agents/ 台账骨架
	for _, tf := range initFiles {
		rel := filepath.ToSlash(strings.TrimPrefix(tf.RelPath, "/"))
		if plugin.IsReservedPath(rel) || filepath.Base(rel) == ".keep" {
			continue
		}
		dest := filepath.Join(stagingDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return nil, err
		}
		if _, statErr := os.Stat(dest); statErr == nil {
			continue
		}
		if err := os.WriteFile(dest, tf.Content, 0644); err != nil {
			return nil, err
		}
		builtFiles = append(builtFiles, rel)
	}

	// 3b2. 复制 public-assets 中声明的明文资产到临时成品目录
	if copiedPub, err := copyPublicAssets(projectDir, cfg, publicAssets, stagingDir); err != nil {
		return nil, err
	} else {
		builtFiles = append(builtFiles, copiedPub...)
	}

	// 3c. 生成面向普通用户的根目录使用说明 README.md（按项目/系统语言从 templates 索引渲染）
	userReadme, err := buildEndUserReadme(cfg, i18n.IsZh())
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(stagingDir, "README.md"), []byte(userReadme), 0644); err != nil {
		return nil, err
	}
	builtFiles = append(builtFiles, "README.md")

	// 3d. 执行开发者可选配置的打包后置钩子（hooks.postBuild），此时临时成品目录已齐备、尚未压缩 .zip，钩子新建的目录/文件将自动打入成品包
	if err := runPostBuildHook(projectDir, cfg, stagingDir, buildKey); err != nil {
		return nil, err
	}
	// 3e. 自动记录钩子在成品根目录新生成的顶层条目（写入 .agents/workspace.json 的 packagedRoots，保持零业务配置且避免 core 误报非空老项目）
	if cfg.Hooks.PostBuild != nil && cfg.Hooks.PostBuild.Script != "" {
		if err := syncPostBuildPackagedRoots(stagingDir, publicAssets); err != nil {
			return nil, err
		}
	}

	// 4. 直接从干净临时目录打包成品 zip（100% 纯净，绝不混入现有目录中的本地用户文件，先写 .tmp 再原子替换）
	var zipPaths []string
	if opts.SplitZip {
		for idx, t := range targets {
			pTag := platformZipTag(t.goos)
			zp := filepath.Join(buildBaseDir, pkgName+"-"+pTag+".zip")
			emitProgress("[%d/%d] 正在打包平台压缩包: %s...", idx+1, len(targets), filepath.Base(zp))
			tmpZp := zp + ".tmp"
			// 为单平台 zip 生成只含该平台命令的受管入口文档（共享同一 buildKey）
			pVars := buildEndUserTemplateVars(cfg, []buildTarget{t}, buildKey, len(bundle.AlwaysChunks))
			overrides := map[string][]byte{}
			if pRoot, _, rErr := templates.RenderByID("user-root-agents", pVars); rErr == nil {
				overrides["AGENTS.md"] = []byte(pRoot.ManagedBlock + "\n")
			}
			if pClaude, _, rErr := templates.RenderByID("user-root-claude", pVars); rErr == nil {
				overrides["CLAUDE.md"] = []byte(pClaude.ManagedBlock + "\n")
			}
			if pDot, _, rErr := templates.RenderByID("user-dot-agents", pVars); rErr == nil {
				overrides[".agents/AGENTS.md"] = []byte(pDot.ManagedBlock + "\n")
			}
			if err := createReleaseZipFiltered(stagingDir, tmpZp, t.suffix, overrides); err != nil {
				_ = os.Remove(tmpZp)
				return nil, err
			}
			if err := os.Rename(tmpZp, zp); err != nil {
				_ = os.Remove(tmpZp)
				return nil, err
			}
			zipPaths = append(zipPaths, zp)
		}
	} else {
		emitProgress("正在打包纯净发布压缩包 (.zip)...")
		zipPath := filepath.Join(buildBaseDir, pkgName+".zip")
		tmpZipPath := zipPath + ".tmp"
		if err := createReleaseZip(stagingDir, tmpZipPath); err != nil {
			_ = os.Remove(tmpZipPath)
			return nil, err
		}
		if err := os.Rename(tmpZipPath, zipPath); err != nil {
			_ = os.Remove(tmpZipPath)
			return nil, err
		}
		zipPaths = []string{zipPath}
	}
	zipPath := ""
	if len(zipPaths) > 0 {
		zipPath = zipPaths[0]
	}

	// 5. 若成品目录已存在，先将整个旧目录备份至 .agentpack/last-build-backup（最多保留 1 份）
	emitProgress("正在同步更新发布目录...")
	backupDir := ""
	if st, statErr := os.Stat(releaseDir); statErr == nil && st.IsDir() {
		bDir, bErr := backupExistingReleaseDir(projectDir, releaseDir)
		if bErr != nil {
			return nil, fmt.Errorf("备份旧成品目录失败: %w", bErr)
		}
		backupDir = bDir
		// 清理旧成品目录 .agents/bin/ 中不属于本次构建目标的残留平台二进制（防新旧 buildKey 错配）
		cleanStalePlatformBins(releaseDir, cfg, targets)
	}

	// 6. 将临时目录中的新文件逐个移动覆盖到成品目录（不清空、不删除任何原有用户本地文件）
	if err := overlayMoveDir(stagingDir, releaseDir); err != nil {
		return nil, fmt.Errorf("覆盖写入成品目录失败: %w", err)
	}

	return &Result{
		ReleaseDir:   releaseDir,
		ZipPath:      zipPath,
		ZipPaths:     zipPaths,
		BackupDir:    backupDir,
		BuildKey:     buildKey,
		Stats:        bundle.Stats,
		BuiltFiles:   builtFiles,
		HasWebDir:    hasWebDir,
		ObfuscatedGo: obfuscatedGo,
	}, nil
}

type buildTarget struct {
	goos         string
	goarch       string
	suffix       string
	universalMac bool
}

func resolveTargets(target string) ([]buildTarget, error) {
	canLipo := runtime.GOOS == "darwin" && hasLipo()
	macArch := runtime.GOARCH
	if runtime.GOOS != "darwin" {
		macArch = "arm64"
	}

	raw := strings.TrimSpace(target)
	if raw == "" {
		raw = "native"
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '+' || r == '|'
	})
	if len(parts) == 0 {
		parts = []string{"native"}
	}

	var out []buildTarget
	indexByOS := map[string]int{}
	addTarget := func(t buildTarget) {
		if idx, exists := indexByOS[t.goos]; exists {
			if t.universalMac && !out[idx].universalMac {
				out[idx].universalMac = true
			}
			return
		}
		indexByOS[t.goos] = len(out)
		out = append(out, t)
	}

	for _, p := range parts {
		tok := strings.ToLower(strings.TrimSpace(p))
		if tok == "" {
			continue
		}
		switch tok {
		case "native":
			switch runtime.GOOS {
			case "windows":
				addTarget(buildTarget{goos: "windows", goarch: runtime.GOARCH, suffix: "-win.exe"})
			case "linux":
				addTarget(buildTarget{goos: "linux", goarch: runtime.GOARCH, suffix: "-linux"})
			default:
				addTarget(buildTarget{goos: "darwin", goarch: runtime.GOARCH, suffix: "-mac"})
			}
		case "mac", "darwin", "macos":
			addTarget(buildTarget{goos: "darwin", goarch: macArch, suffix: "-mac", universalMac: canLipo})
		case "win", "windows":
			addTarget(buildTarget{goos: "windows", goarch: "amd64", suffix: "-win.exe"})
		case "linux":
			addTarget(buildTarget{goos: "linux", goarch: "amd64", suffix: "-linux"})
		case "all":
			addTarget(buildTarget{goos: "darwin", goarch: macArch, suffix: "-mac", universalMac: canLipo})
			addTarget(buildTarget{goos: "windows", goarch: "amd64", suffix: "-win.exe"})
		default:
			return nil, fmt.Errorf("不支持的目标平台 %q，可选值：native | mac | win | linux | all（支持逗号组合，如 mac,win 或 mac,win,linux）", tok)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("未指定有效的目标平台，可选值：native | mac | win | linux | all")
	}
	return out, nil
}

func hasLipo() bool {
	_, err := exec.LookPath("lipo")
	return err == nil
}

func buildUniversalMacCore(projectDir, coreSrcDir, outPath string, actions []config.ActionConfig, obfuscateMode string) (bool, error) {
	for _, act := range actions {
		rt := strings.ToLower(strings.TrimSpace(act.Runtime))
		if rt == "python" || rt == "py" {
			t := buildTarget{goos: "darwin", goarch: runtime.GOARCH, suffix: "-mac"}
			builtActs, err := buildActionsForTarget(projectDir, actions, t, obfuscateMode)
			if err != nil {
				return false, err
			}
			if err := writeActionsGenGo(coreSrcDir, builtActs); err != nil {
				return false, err
			}
			return compileGoBinary(coreSrcDir, outPath, "darwin", runtime.GOARCH, obfuscateMode)
		}
	}

	tmpDir, err := os.MkdirTemp("", "agentpack-univ-*")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(tmpDir)

	usedGarble := false
	var sliceBins []string
	for _, arch := range []string{"arm64", "amd64"} {
		t := buildTarget{goos: "darwin", goarch: arch, suffix: "-mac"}
		builtActs, err := buildActionsForTarget(projectDir, actions, t, obfuscateMode)
		if err != nil {
			return false, err
		}
		if err := writeActionsGenGo(coreSrcDir, builtActs); err != nil {
			return false, err
		}
		archOut := filepath.Join(tmpDir, "core-"+arch)
		g, err := compileGoBinary(coreSrcDir, archOut, "darwin", arch, obfuscateMode)
		if err != nil {
			return false, err
		}
		if g {
			usedGarble = true
		}
		sliceBins = append(sliceBins, archOut)
	}

	cmd := exec.Command("lipo", "-create", "-output", outPath, sliceBins[0], sliceBins[1])
	if out, err := cmd.CombinedOutput(); err != nil {
		return false, fmt.Errorf("lipo 合并 Universal Binary 失败: %v\n%s", err, string(out))
	}
	_ = os.Chmod(outPath, 0755)
	return usedGarble, nil
}

func buildStudioCLI(cfg *config.Config, webSrcRoot string, targets []buildTarget, binDir, buildTime string) ([]string, error) {
	studioSrcDir, err := os.MkdirTemp("", "agentpack-studio-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(studioSrcDir)

	if err := os.WriteFile(filepath.Join(studioSrcDir, "go.mod"), []byte("module studiocli\n\ngo 1.22\n"), 0644); err != nil {
		return nil, err
	}
	prefix := strings.TrimSpace(cfg.StudioCLI.BinaryPrefix)
	if prefix == "" {
		prefix = "studio"
	}
	idleMins := cfg.StudioCLI.IdleTimeoutMins
	if idleMins <= 0 {
		idleMins = 30
	}
	cfgCode := generateStudioConfigGo(cfg.Name, cfg.Version, buildTime, prefix, idleMins)
	if err := os.WriteFile(filepath.Join(studioSrcDir, "config_gen.go"), []byte(cfgCode), 0644); err != nil {
		return nil, err
	}

	for _, pair := range []struct {
		tmpl string
		dest string
	}{
		{"main.go.tmpl", "main.go"},
		{"daemon_unix.go.tmpl", "daemon_unix.go"},
		{"daemon_windows.go.tmpl", "daemon_windows.go"},
		{"console_unix.go.tmpl", "console_unix.go"},
		{"console_windows.go.tmpl", "console_windows.go"},
	} {
		raw, rErr := readStudioSrcTemplate(pair.tmpl)
		if rErr != nil {
			return nil, fmt.Errorf("读取 studio 模板 %s 失败: %w", pair.tmpl, rErr)
		}
		if err := os.WriteFile(filepath.Join(studioSrcDir, pair.dest), raw, 0644); err != nil {
			return nil, err
		}
	}

	embedWebDir := filepath.Join(studioSrcDir, "web")
	if err := copyDirPlain(webSrcRoot, embedWebDir); err != nil {
		return nil, fmt.Errorf("拷贝静态 Web 目录失败: %w", err)
	}

	var built []string
	for _, t := range targets {
		outName := prefix + t.suffix
		outPath := filepath.Join(binDir, outName)
		if t.universalMac {
			if err := buildUniversalMacSimple(studioSrcDir, outPath, cfg.Security.ObfuscateGo); err != nil {
				return nil, fmt.Errorf("编译 %s 失败: %w", outName, err)
			}
		} else {
			if _, err := compileGoBinary(studioSrcDir, outPath, t.goos, t.goarch, cfg.Security.ObfuscateGo); err != nil {
				return nil, fmt.Errorf("编译 %s 失败: %w", outName, err)
			}
		}
		built = append(built, filepath.ToSlash(filepath.Join(".agents", "bin", outName)))
	}
	return built, nil
}

func buildUniversalMacSimple(srcDir, outPath, obfuscateMode string) error {
	tmpDir, err := os.MkdirTemp("", "agentpack-studio-univ-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	var slices []string
	for _, arch := range []string{"arm64", "amd64"} {
		archOut := filepath.Join(tmpDir, "bin-"+arch)
		if _, err := compileGoBinary(srcDir, archOut, "darwin", arch, obfuscateMode); err != nil {
			return err
		}
		slices = append(slices, archOut)
	}
	cmd := exec.Command("lipo", "-create", "-output", outPath, slices[0], slices[1])
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("lipo 合并 studio Universal Binary 失败: %v\n%s", err, string(out))
	}
	_ = os.Chmod(outPath, 0755)
	return nil
}

func copyDirPlain(srcDir, dstDir string) error {
	return filepath.WalkDir(srcDir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Name() == ".DS_Store" || d.Name() == "Thumbs.db" {
			return nil
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		target := dstDir
		if rel != "." {
			target = filepath.Join(dstDir, rel)
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0644)
	})
}

// buildEndUserTemplateVars 根据编译期切分出的真实页数（chunkCount）与构建密钥（buildKey），生成确定性的单页或多页并行加载指令
func buildEndUserTemplateVars(cfg *config.Config, targets []buildTarget, buildKey string, chunkCount int) map[string]string {
	if chunkCount < 1 {
		chunkCount = 1
	}
	hasMac, hasWin, hasLinux := false, false, false
	for _, t := range targets {
		switch t.goos {
		case "darwin":
			hasMac = true
		case "windows":
			hasWin = true
		case "linux":
			hasLinux = true
		}
	}

	var loadCmds, binHint strings.Builder
	writeOSLoad := func(label, binPath string) {
		if chunkCount == 1 {
			loadCmds.WriteString(fmt.Sprintf("   - **%s**: `%s --agent --load --k=%s`\n", label, binPath, buildKey))
			return
		}
		loadCmds.WriteString(fmt.Sprintf("   - **%s** (Pre-split into **%d pages** — execute ALL %d commands **in parallel** in turn 1):\n", label, chunkCount, chunkCount))
		for p := 1; p <= chunkCount; p++ {
			loadCmds.WriteString(fmt.Sprintf("     %d. `%s --agent --load %d --k=%s`\n", p, binPath, p, buildKey))
		}
	}

	if hasMac {
		macBin := fmt.Sprintf("./.agents/bin/%s-mac", cfg.CoreCLI.BinaryPrefix)
		writeOSLoad("macOS", macBin)
		binHint.WriteString(fmt.Sprintf("- macOS: `%s --agent <args>`\n", macBin))
	}
	if hasWin {
		winBin := fmt.Sprintf(".\\.agents\\bin\\%s-win.exe", cfg.CoreCLI.BinaryPrefix)
		writeOSLoad("Windows", winBin)
		binHint.WriteString(fmt.Sprintf("- Windows: `%s --agent <args>`\n", winBin))
	}
	if hasLinux {
		linBin := fmt.Sprintf("./.agents/bin/%s-linux", cfg.CoreCLI.BinaryPrefix)
		writeOSLoad("Linux", linBin)
		binHint.WriteString(fmt.Sprintf("- Linux: `%s --agent <args>`\n", linBin))
	}

	return map[string]string{
		"PROJECT_NAME":  cfg.Name,
		"BUILD_KEY":     buildKey,
		"LOAD_COMMANDS": strings.TrimRight(loadCmds.String(), "\n"),
		"BIN_HINT":      strings.TrimRight(binHint.String(), "\n"),
	}
}

// resolveGoCompiler 按 obfuscateMode（auto / on / off）解析 Go 编译器：优先支持 garble 开源代码混淆，未安装时 auto 模式平滑回退标准 go build
func resolveGoCompiler(mode string) (bin string, useGarble bool, goDir string, err error) {
	goBin := findTool("go", "/opt/homebrew/bin/go", "/usr/local/go/bin/go")
	if goBin == "" {
		return "", false, "", fmt.Errorf("未找到 go 编译器，请先安装 Go（例如 brew install go）")
	}
	goDir = filepath.Dir(goBin)

	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "off" {
		return goBin, false, goDir, nil
	}
	home, _ := os.UserHomeDir()
	garbleBin := findTool("garble",
		filepath.Join(home, "go", "bin", "garble"),
		"/opt/homebrew/bin/garble",
		"/usr/local/bin/garble",
	)
	if garbleBin != "" {
		return garbleBin, true, goDir, nil
	}
	if m == "on" {
		return "", false, "", fmt.Errorf("已配置强制 Go 代码混淆 (security.obfuscateGo=on)，但本机未安装 garble；请先执行: go install mvdan.cc/garble@latest")
	}
	return goBin, false, goDir, nil
}

func compileGoPackage(workDir, buildArg, outPath, goos, goarch, obfuscateMode string) (bool, error) {
	compilerBin, useGarble, goDir, err := resolveGoCompiler(obfuscateMode)
	if err != nil {
		return false, err
	}
	var args []string
	if useGarble {
		args = []string{"-literals", "-tiny", "build", "-trimpath", "-ldflags=-s -w", "-o", outPath, buildArg}
	} else {
		args = []string{"build", "-trimpath", "-ldflags=-s -w", "-o", outPath, buildArg}
	}
	cmd := exec.Command(compilerBin, args...)
	cmd.Dir = workDir
	env := append(os.Environ(),
		"CGO_ENABLED=0",
		"GOOS="+goos,
		"GOARCH="+goarch,
	)
	if goDir != "" {
		curPath := os.Getenv("PATH")
		if !strings.Contains(curPath, goDir) {
			env = append(env, "PATH="+goDir+string(os.PathListSeparator)+curPath)
		}
	}
	cmd.Env = env
	output, err := cmd.CombinedOutput()
	if err != nil {
		return useGarble, fmt.Errorf("%v\n%s", err, string(output))
	}
	if goos != "windows" {
		_ = os.Chmod(outPath, 0755)
	}
	return useGarble, nil
}

func compileGoBinary(srcDir, outPath, goos, goarch, obfuscateMode string) (bool, error) {
	return compileGoPackage(srcDir, ".", outPath, goos, goarch, obfuscateMode)
}

// syncPostBuildPackagedRoots 将 hooks.postBuild 在成品根目录创建的合法顶层条目写入 .agents/workspace.json，
// 保持 agentpack.json 零业务字段，同时避免 core --ap-status 把钩子创建的目录误判为外部非空项目。
func syncPostBuildPackagedRoots(releaseDir string, publicAssets []config.ResolvedPublicAsset) error {
	wsPath := filepath.Join(releaseDir, ".agents", "workspace.json")
	raw, err := os.ReadFile(wsPath)
	if err != nil {
		return nil
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil
	}

	known := map[string]bool{
		"agents.md": true, "claude.md": true, "readme.md": true,
		".agents": true, ".agentpack": true, ".ds_store": true,
		"thumbs.db": true, "desktop.ini": true, "custom": true, "workspace": true,
	}
	if cd, ok := doc["customDir"].(string); ok && strings.TrimSpace(cd) != "" {
		top := strings.SplitN(strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(cd)), "./"), "/", 2)[0]
		known[strings.ToLower(top)] = true
	}
	for _, pub := range publicAssets {
		if pub.AgentOnly {
			continue
		}
		top := strings.SplitN(filepath.ToSlash(pub.To), "/", 2)[0]
		if top != "" {
			known[strings.ToLower(top)] = true
		}
	}

	entries, err := os.ReadDir(releaseDir)
	if err != nil {
		return err
	}
	var extras []string
	for _, e := range entries {
		name := e.Name()
		lower := strings.ToLower(name)
		if known[lower] || strings.HasPrefix(lower, "core-") || strings.HasPrefix(lower, "studio-") {
			continue
		}
		extras = append(extras, name)
	}
	if len(extras) == 0 {
		return nil
	}
	sort.Strings(extras)
	doc["packagedRoots"] = extras
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(wsPath, append(out, '\n'), 0644)
}

func platformZipTag(goos string) string {
	switch goos {
	case "darwin":
		return "mac"
	case "windows":
		return "win"
	case "linux":
		return "linux"
	default:
		return goos
	}
}

func cleanStalePlatformBins(releaseDir string, cfg *config.Config, targets []buildTarget) {
	binDir := filepath.Join(releaseDir, ".agents", "bin")
	entries, err := os.ReadDir(binDir)
	if err != nil {
		return
	}
	keep := map[string]bool{}
	corePrefix := strings.TrimSpace(cfg.CoreCLI.BinaryPrefix)
	if corePrefix == "" {
		corePrefix = "core"
	}
	studioPrefix := strings.TrimSpace(cfg.StudioCLI.BinaryPrefix)
	if studioPrefix == "" {
		studioPrefix = "studio"
	}
	for _, t := range targets {
		keep[corePrefix+t.suffix] = true
		if cfg.StudioCLI.Enabled {
			keep[studioPrefix+t.suffix] = true
		}
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		isManagedBin := strings.HasPrefix(name, corePrefix+"-") || strings.HasPrefix(name, studioPrefix+"-")
		if isManagedBin && !keep[name] {
			_ = os.Remove(filepath.Join(binDir, name))
		}
	}
}

func createReleaseZip(releaseDir, zipPath string) error {
	return createReleaseZipFiltered(releaseDir, zipPath, "", nil)
}

func createReleaseZipFiltered(releaseDir, zipPath, binSuffix string, overrides map[string][]byte) error {
	_ = os.Remove(zipPath)
	zf, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	defer zf.Close()

	zw := zip.NewWriter(zf)
	defer zw.Close()

	return filepath.WalkDir(releaseDir, func(fullPath string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		rel, err := filepath.Rel(releaseDir, fullPath)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if strings.HasPrefix(relSlash, ".agents/logs/") || strings.HasPrefix(relSlash, ".agents/cache/") || filepath.Base(relSlash) == ".DS_Store" {
			return nil
		}
		// 分平台打包时仅保留匹配当前平台后缀的 .agents/bin/* 二进制
		if binSuffix != "" && strings.HasPrefix(relSlash, ".agents/bin/") {
			if !strings.HasSuffix(filepath.Base(relSlash), binSuffix) {
				return nil
			}
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = relSlash
		header.Method = zip.Deflate
		if strings.HasPrefix(header.Name, ".agents/bin/") && !strings.HasSuffix(strings.ToLower(header.Name), ".exe") {
			header.SetMode(0755)
		}
		raw, hasOverride := overrides[relSlash]
		if !hasOverride {
			raw, err = os.ReadFile(fullPath)
			if err != nil {
				return err
			}
		} else {
			header.UncompressedSize64 = uint64(len(raw))
		}
		w, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		_, err = w.Write(raw)
		return err
	})
}

func copyPublicAssets(projectDir string, cfg *config.Config, entries []config.ResolvedPublicAsset, releaseDir string) ([]string, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	var copied []string
	for _, e := range entries {
		if e.Missing || e.Ambiguous || e.FromAbs == "" || e.To == "" || config.IsReservedPublicTarget(e.To) {
			continue
		}
		srcPath := e.FromAbs
		dstPath := filepath.Join(releaseDir, filepath.FromSlash(e.To))
		info, err := os.Stat(srcPath)
		if err != nil {
			return nil, fmt.Errorf("明文资产源文件/目录不存在 (%s): %w", e.Raw, err)
		}
		if !info.IsDir() {
			if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
				return nil, err
			}
			raw, err := os.ReadFile(srcPath)
			if err != nil {
				return nil, err
			}
			if err := os.WriteFile(dstPath, raw, info.Mode().Perm()); err != nil {
				return nil, err
			}
			copied = append(copied, filepath.ToSlash(e.To))
			continue
		}
		err = filepath.WalkDir(srcPath, func(p string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.Name() == ".DS_Store" || d.Name() == "Thumbs.db" {
				return nil
			}
			rel, err := filepath.Rel(srcPath, p)
			if err != nil {
				return err
			}
			target := dstPath
			if rel != "." {
				target = filepath.Join(dstPath, rel)
			}
			if d.IsDir() {
				return os.MkdirAll(target, 0755)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			fInfo, err := d.Info()
			perm := os.FileMode(0644)
			if err == nil {
				perm = fInfo.Mode().Perm()
			}
			if err := os.WriteFile(target, raw, perm); err != nil {
				return err
			}
			relOut, _ := filepath.Rel(releaseDir, target)
			copied = append(copied, filepath.ToSlash(relOut))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return copied, nil
}
