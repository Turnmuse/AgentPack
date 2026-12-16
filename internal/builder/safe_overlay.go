package builder

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// backupExistingReleaseDir 将现有成品目录整体备份至 .agentpack/last-build-backup（最多保留 1 份）。
// 在 macOS 上优先使用 APFS 写时复制克隆（cp -cR），快且不占双倍空间；其他环境自动回退到流式递归拷贝。
func backupExistingReleaseDir(projectDir, releaseDir string) (string, error) {
	apDir := filepath.Join(projectDir, ".agentpack")
	if err := os.MkdirAll(apDir, 0755); err != nil {
		return "", err
	}
	backupDir := filepath.Join(apDir, "last-build-backup")
	tmpBackup, err := os.MkdirTemp(apDir, ".last-build-backup-tmp-*")
	if err != nil {
		return "", err
	}
	_ = os.RemoveAll(tmpBackup)
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.RemoveAll(tmpBackup)
		}
	}()

	cloned := false
	if runtime.GOOS == "darwin" {
		if err := exec.Command("cp", "-cR", releaseDir, tmpBackup).Run(); err == nil {
			cloned = true
		} else {
			_ = os.RemoveAll(tmpBackup)
		}
	}
	if !cloned {
		if err := copyDirRecursive(releaseDir, tmpBackup); err != nil {
			return "", err
		}
	}

	if err := os.RemoveAll(backupDir); err != nil {
		return "", err
	}
	if err := os.Rename(tmpBackup, backupDir); err != nil {
		return "", err
	}
	cleanupTmp = false
	return backupDir, nil
}

// copyDirRecursive 流式递归拷贝目录（保留权限与符号链接，避免大文件占满内存）
func copyDirRecursive(srcDir, dstDir string) error {
	return filepath.WalkDir(srcDir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		target := dstDir
		if rel != "." {
			target = filepath.Join(dstDir, rel)
		}
		if d.Type()&os.ModeSymlink != 0 {
			linkDest, err := os.Readlink(p)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
			return os.Symlink(linkDest, target)
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return copyFileStream(p, target, info.Mode().Perm())
	})
}

func copyFileStream(src, dst string, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, perm)
}

// overlayMoveDir 将临时构建目录中的新文件逐个移动覆盖到成品目录：
// 同名官方文件自动更新，成品目录中已有的用户本地文件/目录（如工程目录）原封不动保留、绝不删除。
func overlayMoveDir(srcDir, dstDir string) error {
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		return err
	}
	return filepath.WalkDir(srcDir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil || rel == "." {
			return err
		}
		target := filepath.Join(dstDir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		if err := os.Rename(p, target); err == nil {
			return nil
		}
		// 兼容 Windows（同名文件已存在时 Rename 需先移除目标文件）或跨设备回退拷贝
		if st, stErr := os.Stat(target); stErr == nil && !st.IsDir() {
			_ = os.Remove(target)
			if err := os.Rename(p, target); err == nil {
				return nil
			}
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if err := copyFileStream(p, target, info.Mode().Perm()); err != nil {
			return err
		}
		return os.Remove(p)
	})
}
