package builder

import (
	"archive/zip"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	Target string // native | mac | win | linux | all
}

type Result struct {
	ReleaseDir string
	ZipPath    string
	BuildKey   string
	Stats      payload.Stats
	BuiltFiles []string
	HasWebDir  bool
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
	pkgName := fmt.Sprintf("%s-v%s", cfg.Name, cfg.Version)
	releaseDir := filepath.Join(buildBaseDir, pkgName)
	if err := os.RemoveAll(releaseDir); err != nil {
		return nil, err
	}
	binDir := filepath.Join(releaseDir, ".agents", "bin")
	if err := os.MkdirAll(binDir, 0755); err != nil {
		return nil, err
	}

	targets := resolveTargets(opts.Target)
	var builtFiles []string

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

	for _, t := range targets {
		outName := cfg.CoreCLI.BinaryPrefix + t.suffix
		outPath := filepath.Join(binDir, outName)

		if t.universalMac {
			if err := buildUniversalMacCore(projectDir, coreSrcDir, outPath, cfg.Actions); err != nil {
				return nil, fmt.Errorf("编译 %s 失败: %w", outName, err)
			}
		} else {
			builtActs, err := buildActionsForTarget(projectDir, cfg.Actions, t)
			if err != nil {
				return nil, fmt.Errorf("构建目标 %s/%s 的业务动作失败: %w", t.goos, t.goarch, err)
			}
			if err := os.WriteFile(filepath.Join(coreSrcDir, "actions_gen.go"), []byte(generateActionsGo(builtActs)), 0644); err != nil {
				return nil, err
			}
			if err := compileGoBinary(coreSrcDir, outPath, t.goos, t.goarch); err != nil {
				return nil, fmt.Errorf("编译 %s 失败: %w", outName, err)
			}
		}
		builtFiles = append(builtFiles, filepath.ToSlash(filepath.Join(".agents", "bin", outName)))
	}

	// 2. 检测 Web 静态目录（供后续 studio CLI 扩展使用）
	hasWebDir := false
	if cfg.StudioCLI.Enabled {
		webIndex := filepath.Join(projectDir, cfg.SourceDir, cfg.StudioCLI.WebDir, "index.html")
		if _, err := os.Stat(webIndex); err == nil {
			hasWebDir = true
		}
	}

	// 3. 写入全英文受管入口 AGENTS.md + CLAUDE.md + .agents/AGENTS.md + .agents/workspace.json + 使用手册
	if err := os.WriteFile(filepath.Join(releaseDir, "AGENTS.md"), []byte(rootAgentsTpl.ManagedBlock+"\n"), 0644); err != nil {
		return nil, err
	}
	builtFiles = append(builtFiles, "AGENTS.md")

	if err := os.WriteFile(filepath.Join(releaseDir, "CLAUDE.md"), []byte(rootClaudeTpl.ManagedBlock+"\n"), 0644); err != nil {
		return nil, err
	}
	builtFiles = append(builtFiles, "CLAUDE.md")

	if err := os.WriteFile(filepath.Join(releaseDir, ".agents", "AGENTS.md"), []byte(dotAgentsTpl.ManagedBlock+"\n"), 0644); err != nil {
		return nil, err
	}
	builtFiles = append(builtFiles, ".agents/AGENTS.md")

	wsTpl, _, err := templates.RenderByID("user-workspace-json", nil)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(releaseDir, ".agents", "workspace.json"), []byte(wsTpl.ManagedBlock+"\n"), 0644); err != nil {
		return nil, err
	}
	builtFiles = append(builtFiles, ".agents/workspace.json")

	docsDir := filepath.Join(releaseDir, ".agents", "docs")
	if err := os.MkdirAll(docsDir, 0755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(docsDir, "agentpack-manual.md"), []byte(docs.EndUserManual()), 0644); err != nil {
		return nil, err
	}
	builtFiles = append(builtFiles, ".agents/docs/agentpack-manual.md")

	// 3b. 打包期预生成扁平极简的用户工作目录（仅 workspace/AGENTS.user.md）与 .agents/ 台账骨架
	for _, tf := range initFiles {
		rel := filepath.ToSlash(strings.TrimPrefix(tf.RelPath, "/"))
		if plugin.IsReservedPath(rel) || filepath.Base(rel) == ".keep" {
			continue
		}
		dest := filepath.Join(releaseDir, filepath.FromSlash(rel))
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

	// 3b2. 复制 public-assets.json 中声明的明文资产到最终用户根目录（与 workspace/ 同级）
	if copiedPub, err := copyPublicAssets(projectDir, cfg, publicAssets, releaseDir); err != nil {
		return nil, err
	} else {
		builtFiles = append(builtFiles, copiedPub...)
	}

	// 3c. 生成面向普通用户的根目录使用说明 README.md（按项目/系统语言从 templates 索引渲染）
	userReadme, err := buildEndUserReadme(cfg, i18n.IsZh())
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(releaseDir, "README.md"), []byte(userReadme), 0644); err != nil {
		return nil, err
	}
	builtFiles = append(builtFiles, "README.md")

	// 4. 递归打包成品 zip（统一输出至 build/<name>-v<version>.zip，保留 .agents/bin/ 下 Unix 二进制可执行权限位）
	zipPath := filepath.Join(buildBaseDir, pkgName+".zip")
	if err := createReleaseZip(releaseDir, zipPath); err != nil {
		return nil, err
	}

	return &Result{
		ReleaseDir: releaseDir,
		ZipPath:    zipPath,
		BuildKey:   buildKey,
		Stats:      bundle.Stats,
		BuiltFiles: builtFiles,
		HasWebDir:  hasWebDir,
	}, nil
}

type buildTarget struct {
	goos         string
	goarch       string
	suffix       string
	universalMac bool
}

func resolveTargets(target string) []buildTarget {
	canLipo := runtime.GOOS == "darwin" && hasLipo()
	macArch := runtime.GOARCH
	if runtime.GOOS != "darwin" {
		macArch = "arm64"
	}

	switch strings.ToLower(strings.TrimSpace(target)) {
	case "mac":
		return []buildTarget{{goos: "darwin", goarch: macArch, suffix: "-mac", universalMac: canLipo}}
	case "win":
		return []buildTarget{{goos: "windows", goarch: "amd64", suffix: "-win.exe"}}
	case "linux":
		return []buildTarget{{goos: "linux", goarch: "amd64", suffix: "-linux"}}
	case "all":
		return []buildTarget{
			{goos: "darwin", goarch: macArch, suffix: "-mac", universalMac: canLipo},
			{goos: "windows", goarch: "amd64", suffix: "-win.exe"},
		}
	default:
		if runtime.GOOS == "windows" {
			return []buildTarget{{goos: "windows", goarch: runtime.GOARCH, suffix: "-win.exe"}}
		}
		if runtime.GOOS == "linux" {
			return []buildTarget{{goos: "linux", goarch: runtime.GOARCH, suffix: "-linux"}}
		}
		return []buildTarget{{goos: "darwin", goarch: runtime.GOARCH, suffix: "-mac"}}
	}
}

func hasLipo() bool {
	_, err := exec.LookPath("lipo")
	return err == nil
}

func buildUniversalMacCore(projectDir, coreSrcDir, outPath string, actions []config.ActionConfig) error {
	for _, act := range actions {
		rt := strings.ToLower(strings.TrimSpace(act.Runtime))
		if rt == "python" || rt == "py" {
			t := buildTarget{goos: "darwin", goarch: runtime.GOARCH, suffix: "-mac"}
			builtActs, err := buildActionsForTarget(projectDir, actions, t)
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(coreSrcDir, "actions_gen.go"), []byte(generateActionsGo(builtActs)), 0644); err != nil {
				return err
			}
			return compileGoBinary(coreSrcDir, outPath, "darwin", runtime.GOARCH)
		}
	}

	tmpDir, err := os.MkdirTemp("", "agentpack-univ-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	var sliceBins []string
	for _, arch := range []string{"arm64", "amd64"} {
		t := buildTarget{goos: "darwin", goarch: arch, suffix: "-mac"}
		builtActs, err := buildActionsForTarget(projectDir, actions, t)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(coreSrcDir, "actions_gen.go"), []byte(generateActionsGo(builtActs)), 0644); err != nil {
			return err
		}
		archOut := filepath.Join(tmpDir, "core-"+arch)
		if err := compileGoBinary(coreSrcDir, archOut, "darwin", arch); err != nil {
			return err
		}
		sliceBins = append(sliceBins, archOut)
	}

	cmd := exec.Command("lipo", "-create", "-output", outPath, sliceBins[0], sliceBins[1])
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("lipo 合并 Universal Binary 失败: %v\n%s", err, string(out))
	}
	_ = os.Chmod(outPath, 0755)
	return nil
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

func compileGoBinary(srcDir, outPath, goos, goarch string) error {
	goBin, err := exec.LookPath("go")
	if err != nil {
		for _, candidate := range []string{"/opt/homebrew/bin/go", "/usr/local/go/bin/go"} {
			if _, statErr := os.Stat(candidate); statErr == nil {
				goBin = candidate
				break
			}
		}
	}
	if goBin == "" {
		return fmt.Errorf("未找到 go 编译器，请先安装 Go（例如 brew install go）")
	}

	cmd := exec.Command(goBin, "build", "-trimpath", "-ldflags=-s -w", "-o", outPath, ".")
	cmd.Dir = srcDir
	cmd.Env = append(os.Environ(),
		"CGO_ENABLED=0",
		"GOOS="+goos,
		"GOARCH="+goarch,
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v\n%s", err, string(output))
	}
	if goos != "windows" {
		_ = os.Chmod(outPath, 0755)
	}
	return nil
}

func createReleaseZip(releaseDir, zipPath string) error {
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
		w, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(fullPath)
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
