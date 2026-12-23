package builder

import (
	"bytes"
	"compress/gzip"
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
	Compressed  bool
	Key         []byte
	Cipher      []byte
}

// buildActionsForTarget 为指定目标平台编译全部配置的 Go / TS / Python 业务动作并做加密打包
func buildActionsForTarget(projectDir string, actions []config.ActionConfig, t buildTarget, defaultObfuscateGo string) ([]builtAction, error) {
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
			obfMode := defaultObfuscateGo
			if act.Obfuscate {
				obfMode = "on"
			}
			if err := buildGoAction(entryPath, outBin, t, obfMode); err != nil {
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

		// 先 gzip 压缩再 AES-256-GCM 加密，大幅缩减内嵌二进制体积且不降低加密/混淆强度
		payloadBytes := raw
		compressed := false
		var gzBuf bytes.Buffer
		if gzW, gErr := gzip.NewWriterLevel(&gzBuf, gzip.BestCompression); gErr == nil {
			if _, wErr := gzW.Write(raw); wErr == nil && gzW.Close() == nil && gzBuf.Len() < len(raw) {
				payloadBytes = gzBuf.Bytes()
				compressed = true
			}
		}
		key, cipher, err := security.Obfuscate(payloadBytes)
		if err != nil {
			return nil, err
		}

		result = append(result, builtAction{
			Name:        act.Name,
			Description: act.Description,
			Runtime:     rt,
			Hash:        shortHash,
			IsWindows:   t.goos == "windows",
			Compressed:  compressed,
			Key:         key,
			Cipher:      cipher,
		})
	}
	return result, nil
}

func buildGoAction(entryPath, outBin string, t buildTarget, obfuscateMode string) error {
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

	_, err = compileGoPackage(workDir, buildArg, outBin, t.goos, t.goarch, obfuscateMode)
	return err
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

// writeActionsGenGo 将已混淆且经 AES-256-GCM 加密的内嵌动作密文落盘并通过 //go:embed 写入 actions_gen.go，
// 避免大体积二进制展开为数千万字节的 []byte 字面量源码拖慢 Go 编译器与 garble AST 处理。
func writeActionsGenGo(coreSrcDir string, actions []builtAction) error {
	embedDir := filepath.Join(coreSrcDir, "embedded_actions")
	if err := os.RemoveAll(embedDir); err != nil {
		return err
	}
	if len(actions) > 0 {
		if err := os.MkdirAll(embedDir, 0755); err != nil {
			return err
		}
	}

	var sb strings.Builder
	sb.WriteString("package main\n\n")
	if len(actions) > 0 {
		sb.WriteString("import _ \"embed\"\n\n")
		for i, a := range actions {
			relFile := fmt.Sprintf("embedded_actions/act_%d.bin", i)
			absFile := filepath.Join(coreSrcDir, filepath.FromSlash(relFile))
			if err := os.WriteFile(absFile, a.Cipher, 0644); err != nil {
				return err
			}
			sb.WriteString(fmt.Sprintf("//go:embed %s\n", relFile))
			sb.WriteString(fmt.Sprintf("var embeddedActionData%d []byte\n\n", i))
		}
	}

	sb.WriteString("type embeddedAction struct {\n")
	sb.WriteString("\tName        string\n")
	sb.WriteString("\tDescription string\n")
	sb.WriteString("\tRuntime     string\n")
	sb.WriteString("\tHash        string\n")
	sb.WriteString("\tIsWindows   bool\n")
	sb.WriteString("\tCompressed  bool\n")
	sb.WriteString("\tKey         []byte\n")
	sb.WriteString("\tData        []byte\n")
	sb.WriteString("}\n\n")
	sb.WriteString("var embeddedActions = map[string]embeddedAction{\n")
	for i, a := range actions {
		sb.WriteString(fmt.Sprintf("\t%q: {\n", a.Name))
		sb.WriteString(fmt.Sprintf("\t\tName:        %q,\n", a.Name))
		sb.WriteString(fmt.Sprintf("\t\tDescription: %q,\n", a.Description))
		sb.WriteString(fmt.Sprintf("\t\tRuntime:     %q,\n", a.Runtime))
		sb.WriteString(fmt.Sprintf("\t\tHash:        %q,\n", a.Hash))
		sb.WriteString(fmt.Sprintf("\t\tIsWindows:   %v,\n", a.IsWindows))
		sb.WriteString(fmt.Sprintf("\t\tCompressed:  %v,\n", a.Compressed))
		sb.WriteString(fmt.Sprintf("\t\tKey:         %s,\n", security.FormatGoByteSlice(a.Key)))
		sb.WriteString(fmt.Sprintf("\t\tData:        embeddedActionData%d,\n", i))
		sb.WriteString("\t},\n")
	}
	sb.WriteString("}\n")
	return os.WriteFile(filepath.Join(coreSrcDir, "actions_gen.go"), []byte(sb.String()), 0644)
}
