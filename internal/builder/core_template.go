package builder

import (
	"fmt"

	"agentpack/internal/security"
)

// generateCoreMainGo 生成非阻塞核心 CLI 的 Go 源码（内嵌混淆载荷 + 内置 AgentPack 运行时管家）
func generateCoreMainGo(appName, version, buildTime, manifestURL string, key, cipher []byte) string {
	keyLiteral := security.FormatGoByteSlice(key)
	dataLiteral := security.FormatGoByteSlice(cipher)

	return fmt.Sprintf(`package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

const (
	appName     = %q
	appVersion  = %q
	buildTime   = %q
	manifestURL = %q
)

var payloadKey = %s

var payloadData = %s

func decodePayload() []byte {
	out := make([]byte, len(payloadData))
	for i, b := range payloadData {
		out[i] = b ^ payloadKey[i&31] ^ byte((i*73+19)&0xFF)
	}
	return out
}

func printHelp() {
	fmt.Printf("%%s core CLI v%%s (built %%s, %%s/%%s)\n", appName, appVersion, buildTime, runtime.GOOS, runtime.GOARCH)
	fmt.Println("Usage:")
	fmt.Println("  --load-all     输出工作区全量核心规则与上下文")
	fmt.Println("  --ap-init      初始化用户工作目录（创建 workspace/ 隔离区）")
	fmt.Println("  --ap-status    查看当前工作区包版本与运行状态")
	fmt.Println("  --ap-upgrade   检查并自更新当前工作区包（需配置 manifestUrl）")
	fmt.Println("  --version      查看版本号与构建时间")
	fmt.Println("  --help         查看帮助")
}

func runApInit() int {
	wsDir := "workspace"
	if err := os.MkdirAll(wsDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "创建 workspace/ 失败: %%v\n", err)
		return 1
	}
	// 清理 Windows 上次自更新遗留的 .old 文件
	if exe, err := os.Executable(); err == nil {
		_ = os.Remove(exe + ".old")
	}
	abs, _ := filepath.Abs(wsDir)
	fmt.Printf("工作区初始化完成！用户业务文件请存放在: %%s\n", abs)
	return 0
}

func runApStatus() int {
	fmt.Printf("Package:  %%s\n", appName)
	fmt.Printf("Version:  v%%s\n", appVersion)
	fmt.Printf("Built:    %%s\n", buildTime)
	fmt.Printf("Platform: %%s/%%s\n", runtime.GOOS, runtime.GOARCH)
	if manifestURL != "" {
		fmt.Printf("Manifest: %%s\n", manifestURL)
	} else {
		fmt.Println("Manifest: (未配置远端更新源，当前为纯离线包)")
	}
	return 0
}

func runApUpgrade() int {
	if manifestURL == "" {
		fmt.Println("当前包未配置 manifestUrl，属于纯离线分发包；如需升级请直接下载最新压缩包覆盖框架文件（workspace/ 目录不受影响）。")
		return 0
	}
	fmt.Printf("自更新通道已预留（Manifest: %%s），将在 AgentPack V0.3 接入商城清单校验与原子自替换。\n", manifestURL)
	return 0
}

func main() {
	ensureUTF8Console()

	if len(os.Args) != 2 {
		printHelp()
		os.Exit(1)
	}
	switch os.Args[1] {
	case "--load-all":
		buf := decodePayload()
		_, _ = os.Stdout.Write(buf)
		for i := range buf {
			buf[i] = 0
		}
	case "--ap-init":
		os.Exit(runApInit())
	case "--ap-status":
		os.Exit(runApStatus())
	case "--ap-upgrade":
		os.Exit(runApUpgrade())
	case "--version", "-v":
		fmt.Printf("%%s core v%%s (built %%s)\n", appName, appVersion, buildTime)
	case "--help", "-h":
		printHelp()
	default:
		printHelp()
		os.Exit(1)
	}
}
`, appName, version, buildTime, manifestURL, keyLiteral, dataLiteral)
}

// generateConsoleUnixGo 非 Windows 平台的 UTF-8 控制台空实现
const generateConsoleUnixGo = `//go:build !windows

package main

func ensureUTF8Console() {}
`

// generateConsoleWindowsGo Windows 平台强制切换控制台为 UTF-8 (CP 65001)，彻底解决中文规则乱码
const generateConsoleWindowsGo = `//go:build windows

package main

import "syscall"

func ensureUTF8Console() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	setCP := kernel32.NewProc("SetConsoleOutputCP")
	_, _, _ = setCP.Call(uintptr(65001))
}
`
