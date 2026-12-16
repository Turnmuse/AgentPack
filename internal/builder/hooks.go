package builder

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"agentpack/internal/config"
)

const defaultHookTimeoutSecs = 120

// IsSupportedPostBuildHook 判断路径是否为受支持的跨平台单文件钩子（.py / .mjs / .js / .go 或 Go 包目录）
func IsSupportedPostBuildHook(absPath string, isDir bool) bool {
	if isDir {
		matches, _ := filepath.Glob(filepath.Join(absPath, "*.go"))
		return len(matches) > 0
	}
	ext := strings.ToLower(filepath.Ext(absPath))
	switch ext {
	case ".py", ".mjs", ".js", ".go":
		return true
	default:
		return false
	}
}

// runPostBuildHook 在成品目录生成完毕、压缩 .zip 之前执行开发者配置的跨平台单文件 postBuild 钩子（支持 .py / .mjs / .go）：
// - 自动将 releaseDir 作为第 1 参数及 AGENTPACK_RELEASE_DIR 环境变量传给脚本；
// - 退出码非 0 立刻中止构建并输出钩子日志。
func runPostBuildHook(projectDir string, cfg *config.Config, releaseDir, buildKey string) error {
	if cfg == nil || cfg.Hooks.PostBuild == nil {
		return nil
	}
	rawScript := cfg.Hooks.PostBuild.ScriptPath()
	if rawScript == "" {
		return nil
	}
	if strings.HasPrefix(rawScript, "..") || strings.Contains(filepath.ToSlash(rawScript), "/../") {
		return fmt.Errorf("postBuild 钩子路径禁止越界: %q", rawScript)
	}

	absScript := rawScript
	if !filepath.IsAbs(absScript) {
		absScript = filepath.Join(projectDir, filepath.FromSlash(rawScript))
	}
	absScript = filepath.Clean(absScript)
	info, err := os.Stat(absScript)
	if err != nil {
		return fmt.Errorf("未找到 postBuild 钩子脚本 %q: %w", rawScript, err)
	}
	if !IsSupportedPostBuildHook(absScript, info.IsDir()) {
		return fmt.Errorf("postBuild 钩子 %q 不受支持：为保证单文件跨平台通用，仅支持 .py、.mjs(.js) 或 .go（Go 文件/包目录）", rawScript)
	}

	timeoutSecs := cfg.Hooks.PostBuild.TimeoutSecs
	if timeoutSecs <= 0 {
		timeoutSecs = defaultHookTimeoutSecs
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSecs)*time.Second)
	defer cancel()

	cmdBin, cmdArgs, cmdDir, err := buildHookCommand(projectDir, absScript, info.IsDir(), releaseDir)
	if err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, cmdBin, cmdArgs...)
	cmd.Dir = cmdDir
	cmd.Env = append(os.Environ(),
		"AGENTPACK_RELEASE_DIR="+releaseDir,
		"AGENTPACK_PROJECT_DIR="+projectDir,
		"AGENTPACK_SOURCE_DIR="+filepath.Join(projectDir, filepath.FromSlash(cfg.SourceDir)),
		"AGENTPACK_PROJECT_NAME="+cfg.Name,
		"AGENTPACK_VERSION="+cfg.Version,
		"AGENTPACK_BUILD_KEY="+buildKey,
	)

	out, runErr := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("postBuild 钩子 %q 执行超时（>%ds）\n%s", rawScript, timeoutSecs, strings.TrimSpace(string(out)))
	}
	if runErr != nil {
		return fmt.Errorf("postBuild 钩子 %q 执行失败: %v\n%s", rawScript, runErr, strings.TrimSpace(string(out)))
	}
	return nil
}

func buildHookCommand(projectDir, absScript string, isDir bool, releaseDir string) (bin string, args []string, workDir string, err error) {
	if isDir || strings.EqualFold(filepath.Ext(absScript), ".go") {
		goBin, gErr := findGoBin()
		if gErr != nil {
			return "", nil, "", gErr
		}
		if isDir {
			return goBin, []string{"run", ".", releaseDir}, absScript, nil
		}
		return goBin, []string{"run", absScript, releaseDir}, filepath.Dir(absScript), nil
	}

	ext := strings.ToLower(filepath.Ext(absScript))
	switch ext {
	case ".py":
		for _, py := range []string{"python3", "python"} {
			if p, lErr := exec.LookPath(py); lErr == nil {
				return p, []string{absScript, releaseDir}, projectDir, nil
			}
		}
		return "", nil, "", fmt.Errorf("执行 .py 钩子需要 Python 3（未在 PATH 中检测到 python3/python）")
	case ".mjs", ".js":
		if p, lErr := exec.LookPath("node"); lErr == nil {
			return p, []string{absScript, releaseDir}, projectDir, nil
		}
		for _, cand := range []string{"/opt/homebrew/bin/node", "/usr/local/bin/node"} {
			if _, sErr := os.Stat(cand); sErr == nil {
				return cand, []string{absScript, releaseDir}, projectDir, nil
			}
		}
		return "", nil, "", fmt.Errorf("执行 %s 钩子需要 Node.js（未在 PATH 中检测到 node）", ext)
	default:
		return "", nil, "", fmt.Errorf("不支持的 postBuild 钩子类型 %q（仅支持 .py / .mjs / .go）", ext)
	}
}

func findGoBin() (string, error) {
	if p, err := exec.LookPath("go"); err == nil {
		return p, nil
	}
	for _, cand := range []string{"/opt/homebrew/bin/go", "/usr/local/go/bin/go"} {
		if _, err := os.Stat(cand); err == nil {
			return cand, nil
		}
	}
	return "", fmt.Errorf("执行 .go 钩子需要 Go 环境（未检测到 go 命令）")
}
