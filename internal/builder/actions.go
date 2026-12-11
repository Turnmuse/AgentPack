package builder

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"agentpack/internal/config"
	"agentpack/internal/security"
)

// builtAction 表示某个多语言业务动作编译并混淆后的内嵌资产
type builtAction struct {
	Name        string
	Description string
	Runtime     string
	Hash        string
	IsWindows   bool
	Key         []byte
	Cipher      []byte
}

// buildActionsForTarget 为指定目标平台编译全部配置的 Go / TS / Python 业务动作并做混淆
func buildActionsForTarget(projectDir string, actions []config.ActionConfig, t buildTarget) ([]builtAction, error) {
	if len(actions) == 0 {
		return nil, nil
	}

	tmpDir, err := os.MkdirTemp("", "agentpack-actions-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	var result []builtAction
	for _, act := range actions {
		entryPath := act.Entry
		if !filepath.IsAbs(entryPath) {
			entryPath = filepath.Join(projectDir, entryPath)
		}
		outBin := filepath.Join(tmpDir, act.Name)
		if t.goos == "windows" {
			outBin += ".exe"
		}

		rt := strings.ToLower(strings.TrimSpace(act.Runtime))
		switch rt {
		case "go":
			if err := buildGoAction(entryPath, outBin, t); err != nil {
				return nil, fmt.Errorf("编译 Go 动作 %q 失败: %w", act.Name, err)
			}
		case "ts", "js":
			if err := buildTSAction(entryPath, outBin, t); err != nil {
				return nil, fmt.Errorf("编译 TS/JS 动作 %q 失败: %w", act.Name, err)
			}
		case "python", "py":
			if err := buildPythonAction(entryPath, outBin, t); err != nil {
				return nil, fmt.Errorf("编译 Python 动作 %q 失败: %w", act.Name, err)
			}
		default:
			return nil, fmt.Errorf("动作 %q 使用了不支持的 runtime: %q（支持 go / ts / js / python）", act.Name, act.Runtime)
		}

		raw, err := os.ReadFile(outBin)
		if err != nil {
			return nil, fmt.Errorf("读取编译产物 %s 失败: %w", outBin, err)
		}
		sum := sha256.Sum256(raw)
		shortHash := hex.EncodeToString(sum[:6])
		key, cipher, err := security.Obfuscate(raw)
		if err != nil {
			return nil, err
		}

		result = append(result, builtAction{
			Name:        act.Name,
			Description: act.Description,
			Runtime:     rt,
			Hash:        shortHash,
			IsWindows:   t.goos == "windows",
			Key:         key,
			Cipher:      cipher,
		})
	}
	return result, nil
}

func buildGoAction(entryPath, outBin string, t buildTarget) error {
	goBin := findTool("go", "/opt/homebrew/bin/go", "/usr/local/go/bin/go")
	if goBin == "" {
		return fmt.Errorf("未找到 go 编译器，请先安装 Go")
	}

	info, err := os.Stat(entryPath)
	if err != nil {
		return fmt.Errorf("入口路径不存在 %s: %w", entryPath, err)
	}

	workDir := entryPath
	buildArg := "."
	if !info.IsDir() {
		workDir = filepath.Dir(entryPath)
		buildArg = filepath.Base(entryPath)
	}

	cmd := exec.Command(goBin, "build", "-trimpath", "-ldflags=-s -w", "-o", outBin, buildArg)
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(),
		"CGO_ENABLED=0",
		"GOOS="+t.goos,
		"GOARCH="+t.goarch,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func buildTSAction(entryPath, outBin string, t buildTarget) error {
	home, _ := os.UserHomeDir()
	bunBin := findTool("bun", "/opt/homebrew/bin/bun", filepath.Join(home, ".bun", "bin", "bun"))
	if bunBin == "" {
		return fmt.Errorf("打包 TypeScript/JS 动作需要安装 Bun（推荐执行 `brew install oven-sh/bun/bun` 或 `curl -fsSL https://bun.sh/install | bash`）")
	}

	bunTarget := ""
	switch {
	case t.goos == "darwin" && t.goarch == "arm64":
		bunTarget = "bun-darwin-arm64"
	case t.goos == "darwin" && t.goarch == "amd64":
		bunTarget = "bun-darwin-x64"
	case t.goos == "windows":
		bunTarget = "bun-windows-x64"
	}

	args := []string{"build", "--compile", "--minify", entryPath, "--outfile", outBin}
	if bunTarget != "" {
		args = append(args, "--target="+bunTarget)
	}
	cmd := exec.Command(bunBin, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func buildPythonAction(entryPath, outBin string, t buildTarget) error {
	if t.goos != runtime.GOOS {
		return fmt.Errorf("Python 独立打包器不支持在 %s 上直接交叉编译 %s 目标；请在目标系统本地构建或使用私有双端 CI（GitHub Actions）", runtime.GOOS, t.goos)
	}

	outDir := filepath.Dir(outBin)
	outName := strings.TrimSuffix(filepath.Base(outBin), ".exe")

	if pyinstaller := findTool("pyinstaller", "/opt/homebrew/bin/pyinstaller", "/usr/local/bin/pyinstaller"); pyinstaller != "" {
		workDir := filepath.Join(outDir, "pyi-build-"+outName)
		specDir := filepath.Join(outDir, "pyi-spec-"+outName)
		cmd := exec.Command(
			pyinstaller,
			"--onefile",
			"--clean",
			"--noconfirm",
			"--distpath", outDir,
			"--workpath", workDir,
			"--specpath", specDir,
			"--name", outName,
			entryPath,
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("pyinstaller 构建失败: %v\n%s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}

	if nuitka := findTool("nuitka", "/opt/homebrew/bin/nuitka", "/usr/local/bin/nuitka"); nuitka != "" {
		cmd := exec.Command(
			nuitka,
			"--onefile",
			"--output-dir="+outDir,
			"--output-filename="+filepath.Base(outBin),
			entryPath,
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("nuitka 构建失败: %v\n%s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}

	return fmt.Errorf("打包 Python 动作需要本机安装 PyInstaller 或 Nuitka（推荐 `pip install pyinstaller`）")
}

func findTool(name string, fallbacks ...string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, c := range fallbacks {
		if c != "" {
			if _, err := os.Stat(c); err == nil {
				return c
			}
		}
	}
	return ""
}

// generateActionsGo 生成内嵌动作注册表 Go 源码（单独文件 actions_gen.go）
func generateActionsGo(actions []builtAction) string {
	var sb strings.Builder
	sb.WriteString("package main\n\n")
	sb.WriteString("type embeddedAction struct {\n")
	sb.WriteString("\tName        string\n")
	sb.WriteString("\tDescription string\n")
	sb.WriteString("\tRuntime     string\n")
	sb.WriteString("\tHash        string\n")
	sb.WriteString("\tIsWindows   bool\n")
	sb.WriteString("\tKey         []byte\n")
	sb.WriteString("\tData        []byte\n")
	sb.WriteString("}\n\n")
	sb.WriteString("var embeddedActions = map[string]embeddedAction{\n")
	for _, a := range actions {
		sb.WriteString(fmt.Sprintf("\t%q: {\n", a.Name))
		sb.WriteString(fmt.Sprintf("\t\tName:        %q,\n", a.Name))
		sb.WriteString(fmt.Sprintf("\t\tDescription: %q,\n", a.Description))
		sb.WriteString(fmt.Sprintf("\t\tRuntime:     %q,\n", a.Runtime))
		sb.WriteString(fmt.Sprintf("\t\tHash:        %q,\n", a.Hash))
		sb.WriteString(fmt.Sprintf("\t\tIsWindows:   %v,\n", a.IsWindows))
		sb.WriteString(fmt.Sprintf("\t\tKey:         %s,\n", security.FormatGoByteSlice(a.Key)))
		sb.WriteString(fmt.Sprintf("\t\tData:        %s,\n", security.FormatGoByteSlice(a.Cipher)))
		sb.WriteString("\t},\n")
	}
	sb.WriteString("}\n")
	return sb.String()
}
