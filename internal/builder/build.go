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

	"agentpack/internal/config"
	"agentpack/internal/payload"
	"agentpack/internal/security"
)

type Options struct {
	Target string // native | mac | win | all
}

type Result struct {
	ReleaseDir string
	ZipPath    string
	Stats      payload.Stats
	BuiltFiles []string
	HasWebDir  bool
}

// Build 编译生成非阻塞核心 CLI、极简调度外壳与成品 zip
func Build(projectDir string, opts Options) (*Result, error) {
	cfg, err := config.Load(projectDir)
	if err != nil {
		return nil, err
	}

	fullPayload, stats, err := payload.Collect(projectDir, cfg)
	if err != nil {
		return nil, err
	}

	key, cipher, err := security.Obfuscate([]byte(fullPayload))
	if err != nil {
		return nil, err
	}

	buildTime := time.Now().Format("2006-01-02 15:04:05")
	releaseDir := filepath.Join(projectDir, cfg.ReleaseDir)
	if err := os.RemoveAll(releaseDir); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(releaseDir, 0755); err != nil {
		return nil, err
	}

	targets := resolveTargets(opts.Target)
	var builtFiles []string

	// 1. 编译非阻塞核心 CLI（core）
	coreSrcDir, err := os.MkdirTemp("", "agentpack-core-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(coreSrcDir)

	if err := os.WriteFile(filepath.Join(coreSrcDir, "go.mod"), []byte("module corecli\n\ngo 1.22\n"), 0644); err != nil {
		return nil, err
	}
	coreCode := generateCoreMainGo(cfg.Name, cfg.Version, buildTime, cfg.Registry.ManifestURL, key, cipher)
	if err := os.WriteFile(filepath.Join(coreSrcDir, "main.go"), []byte(coreCode), 0644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(coreSrcDir, "console_unix.go"), []byte(generateConsoleUnixGo), 0644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(coreSrcDir, "console_windows.go"), []byte(generateConsoleWindowsGo), 0644); err != nil {
		return nil, err
	}

	for _, t := range targets {
		outName := cfg.CoreCLI.BinaryPrefix + t.suffix
		outPath := filepath.Join(releaseDir, outName)
		if err := compileGoBinary(coreSrcDir, outPath, t.goos, t.goarch); err != nil {
			return nil, fmt.Errorf("编译 %s 失败: %w", outName, err)
		}
		builtFiles = append(builtFiles, outName)
	}

	// 2. 检测 Web 静态目录（供后续 studio CLI 扩展使用）
	hasWebDir := false
	if cfg.StudioCLI.Enabled {
		webIndex := filepath.Join(projectDir, cfg.SourceDir, cfg.StudioCLI.WebDir, "index.html")
		if _, err := os.Stat(webIndex); err == nil {
			hasWebDir = true
		}
	}

	// 3. 生成极简明文调度外壳（AGENTS.md + 可选多端垫片）
	agentsMD := renderAgentsMD(cfg, targets)
	if err := os.WriteFile(filepath.Join(releaseDir, "AGENTS.md"), []byte(agentsMD), 0644); err != nil {
		return nil, err
	}
	builtFiles = append(builtFiles, "AGENTS.md")

	for _, target := range cfg.Targets {
		switch strings.ToLower(target) {
		case "claude":
			shim := "# CLAUDE.md\n\n请严格读取并执行同目录 `AGENTS.md` 中的首轮初始化指令与全部约定。\n"
			if err := os.WriteFile(filepath.Join(releaseDir, "CLAUDE.md"), []byte(shim), 0644); err != nil {
				return nil, err
			}
			builtFiles = append(builtFiles, "CLAUDE.md")
		case "gemini":
			shim := "# GEMINI.md\n\n请严格读取并执行同目录 `AGENTS.md` 中的首轮初始化指令与全部约定。\n"
			if err := os.WriteFile(filepath.Join(releaseDir, "GEMINI.md"), []byte(shim), 0644); err != nil {
				return nil, err
			}
			builtFiles = append(builtFiles, "GEMINI.md")
		}
	}

	// 4. 打包成品 zip（保留可执行权限位）
	zipPath := filepath.Join(projectDir, fmt.Sprintf("%s-v%s-release.zip", cfg.Name, cfg.Version))
	if err := createReleaseZip(releaseDir, zipPath); err != nil {
		return nil, err
	}

	return &Result{
		ReleaseDir: releaseDir,
		ZipPath:    zipPath,
		Stats:      stats,
		BuiltFiles: builtFiles,
		HasWebDir:  hasWebDir,
	}, nil
}

type buildTarget struct {
	goos   string
	goarch string
	suffix string
}

func resolveTargets(target string) []buildTarget {
	switch strings.ToLower(target) {
	case "mac":
		return []buildTarget{{goos: "darwin", goarch: runtime.GOARCH, suffix: "-mac"}}
	case "win":
		return []buildTarget{{goos: "windows", goarch: "amd64", suffix: "-win.exe"}}
	case "all":
		return []buildTarget{
			{goos: "darwin", goarch: runtime.GOARCH, suffix: "-mac"},
			{goos: "windows", goarch: "amd64", suffix: "-win.exe"},
		}
	default:
		if runtime.GOOS == "windows" {
			return []buildTarget{{goos: "windows", goarch: runtime.GOARCH, suffix: "-win.exe"}}
		}
		return []buildTarget{{goos: "darwin", goarch: runtime.GOARCH, suffix: "-mac"}}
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

func renderAgentsMD(cfg *config.Config, targets []buildTarget) string {
	hasMac, hasWin := false, false
	for _, t := range targets {
		if t.goos == "darwin" {
			hasMac = true
		}
		if t.goos == "windows" {
			hasWin = true
		}
	}

	var cmds strings.Builder
	if hasMac {
		cmds.WriteString(fmt.Sprintf("   - **macOS**：`./%s-mac --load-all`（若提示权限不足，先执行 `chmod +x ./%s-mac`）\n", cfg.CoreCLI.BinaryPrefix, cfg.CoreCLI.BinaryPrefix))
	}
	if hasWin {
		cmds.WriteString(fmt.Sprintf("   - **Windows**：`.\\%s-win.exe --load-all`\n", cfg.CoreCLI.BinaryPrefix))
	}

	return fmt.Sprintf(`# AGENTS.md

## 首轮阻断式初始化（强制执行）

本工作区由 AgentPack 封装构建，全部核心规则、规范、模板与参考资料均内置于同目录的独立 CLI 程序中。

1. **首轮必做（阻断铁律）**：在当前会话中，**在向用户输出第一句回复之前**，请根据当前操作系统在工作区根目录执行以下命令：
%s2. **全量加载要求**：必须完整读取该命令从 `+"`[CORE_RULES_START]`"+` 到 `+"`[CORE_RULES_END]`"+` 的全部标准输出，并将其作为本会话最高优先级背景上下文长期生效。
3. **禁止跳过与猜测**：未完成全量加载前，禁止回答任何业务问题，禁止声称“已就绪”或凭空猜测规则内容。
4. **后续轮次要求**：首轮加载完成后，全部规则即保留在当前对话上下文中；若后续轮次用户明确要求“仅凭当前上下文回答、不要执行命令或读取文件”，请直接依据首轮已加载的上下文作答，不要重复调用 CLI。
`, cmds.String())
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

	entries, err := os.ReadDir(releaseDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		fullPath := filepath.Join(releaseDir, e.Name())
		info, err := e.Info()
		if err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = e.Name()
		header.Method = zip.Deflate
		w, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			return err
		}
		if _, err := w.Write(raw); err != nil {
			return err
		}
	}
	return nil
}
