package envcheck

import (
	"fmt"
	"path/filepath"
	"strings"

	"agentpack/internal/i18n"
)

// IsTrashPath 判断路径是否位于操作系统废纸篓 / 回收站目录（macOS .Trash / .Trashes、Linux Trash、Windows $Recycle.Bin）
func IsTrashPath(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	norm := strings.ToLower(strings.ReplaceAll(filepath.ToSlash(p), "\\", "/"))
	for _, marker := range []string{
		"/.trash/",
		"/.trashes/",
		"/.local/share/trash/",
		"/$recycle.bin/",
	} {
		if strings.Contains(norm, marker) {
			return true
		}
	}
	for _, suffix := range []string{
		"/.trash",
		"/.trashes",
		"/.local/share/trash",
		"/$recycle.bin",
	} {
		if strings.HasSuffix(norm, suffix) {
			return true
		}
	}
	return false
}

// CheckWorkingDir 执行工作区环境前置检查（当前拦截系统废纸篓/回收站滞留路径，后续可扩展其他运行环境校验）
func CheckWorkingDir(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	realDir := absDir
	if eval, evalErr := filepath.EvalSymlinks(absDir); evalErr == nil && eval != "" {
		realDir = eval
	}
	if IsTrashPath(absDir) || IsTrashPath(realDir) {
		return fmt.Errorf("%s", i18n.T("env.in_trash", realDir))
	}
	return nil
}
