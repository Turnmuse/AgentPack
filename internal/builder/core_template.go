package builder

import (
	"fmt"

	"agentpack/internal/security"
)

// generateCoreMainGo 生成非阻塞核心 CLI 的 Go 源码（--load 全量注入 + 智能空目录 --ap-init + 静默排障日志）
func generateCoreMainGo(appName, version, buildTime, manifestURL string, key, cipher []byte) string {
	keyLiteral := security.FormatGoByteSlice(key)
	dataLiteral := security.FormatGoByteSlice(cipher)

	return fmt.Sprintf(`package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	appName     = %q
	appVersion  = %q
	buildTime   = %q
	manifestURL = %q
	logRelPath  = ".agentpack/logs/core.log"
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

func appendLog(level, msg string) {
	_ = os.MkdirAll(filepath.Dir(logRelPath), 0755)
	f, err := os.OpenFile(logRelPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	line := fmt.Sprintf("%%s [%%s] %%s\n", time.Now().Format("2006-01-02 15:04:05"), level, msg)
	_, _ = f.WriteString(line)
}

func printHelp() {
	fmt.Printf("%%s core CLI v%%s (built %%s, %%s/%%s)\n", appName, appVersion, buildTime, runtime.GOOS, runtime.GOARCH)
	fmt.Println("Usage:")
	fmt.Println("  --load         输出工作区全量核心规则、通用护航规范与上下文")
	fmt.Println("  --ap-init      仅适用于空白工作区：快速初始化标准目录与用户扩展区")
	fmt.Println("  --ap-status    查看当前工作区包版本与运行状态")
	fmt.Println("  --ap-logs      查看最近 30 行运行排障日志")
	fmt.Println("  --ap-upgrade   检查并自更新当前工作区包（需配置 manifestUrl）")
	fmt.Println("  --version      查看版本号与构建时间")
	fmt.Println("  --help         查看帮助")
}

// isFrameworkEntry 判断目录项是否属于 AgentPack 框架自身文件（用于识别空白工作区 vs 已有业务项目）
func isFrameworkEntry(name string) bool {
	lower := strings.ToLower(name)
	if lower == "agents.md" || lower == "claude.md" || lower == "gemini.md" || lower == ".agentpack" || lower == ".ds_store" {
		return true
	}
	if strings.HasPrefix(lower, "core-") || strings.HasPrefix(lower, "studio-") {
		return true
	}
	return false
}

func runApInit() int {
	entries, err := os.ReadDir(".")
	if err != nil {
		appendLog("ERROR", fmt.Sprintf("ap-init readdir failed: %%v", err))
		fmt.Fprintf(os.Stderr, "读取当前目录失败: %%v\n", err)
		return 1
	}

	var existingUserItems []string
	for _, e := range entries {
		if !isFrameworkEntry(e.Name()) {
			existingUserItems = append(existingUserItems, e.Name())
		}
	}
	if len(existingUserItems) > 0 {
		appendLog("WARN", fmt.Sprintf("ap-init skipped on non-empty dir: %%v", existingUserItems))
		fmt.Println("检测到当前目录已存在业务文件/文件夹，已自动跳过 --ap-init（防止破坏原有项目结构）：")
		fmt.Printf("  已有条目示例: %%s\n", strings.Join(existingUserItems, ", "))
		fmt.Println("请由 AI 按照 --load 中注入的「已有老项目非破坏性适配规范」原位叠加协作结构，切勿挪动或覆盖原有目录。")
		return 0
	}

	dirs := []string{
		filepath.Join("workspace", "inbox"),
		filepath.Join("workspace", "output"),
		"user-rules",
		".agents",
		filepath.Join(".agentpack", "logs"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0755); err != nil {
			appendLog("ERROR", fmt.Sprintf("ap-init mkdir %%s failed: %%v", d, err))
			fmt.Fprintf(os.Stderr, "创建目录 %%s 失败: %%v\n", d, err)
			return 1
		}
	}

	memPath := filepath.Join(".agents", "memory.md")
	if _, err := os.Stat(memPath); os.IsNotExist(err) {
		memContent := fmt.Sprintf("# 用户个人偏好与长期记忆\n\n> 由 %%s（v%%s）自动初始化。AI 在获得你的同意后，可在此沉淀你的个人风格偏好、历史避坑与已废弃自定义规则。\n\n## 个人偏好\n\n- （待记录）\n\n## 历史避坑\n\n- （待记录）\n\n## 已废弃的个人规则\n\n- （暂无）\n", appName, appVersion)
		_ = os.WriteFile(memPath, []byte(memContent), 0644)
	}

	userRuleReadme := filepath.Join("user-rules", "README.md")
	if _, err := os.Stat(userRuleReadme); os.IsNotExist(err) {
		ruleGuide := "# 用户自定义扩展规则区（user-rules/）\n\n你可以在此以普通 Markdown 文件补充自己的额外需求、行业术语或输出偏好。\n- 无需任何加密或复杂配置，AI 会在每次干活时自动结合开发者内置规范与你的扩展规则执行。\n- 若你的偏好与开发者默认业务习惯冲突，以你的自定义规则为准（但不得绕过资产保密与防提取红线）。\n"
		_ = os.WriteFile(userRuleReadme, []byte(ruleGuide), 0644)
	}

	if exe, err := os.Executable(); err == nil {
		_ = os.Remove(exe + ".old")
	}

	appendLog("INFO", "ap-init succeeded on clean workspace")
	absWs, _ := filepath.Abs("workspace")
	fmt.Println("空白工作区快速初始化完成！已为你配置标准 AI 协作目录：")
	fmt.Printf("  - 原始输入（只读）: %%s\n", filepath.Join(absWs, "inbox"))
	fmt.Printf("  - 产物输出目录:     %%s\n", filepath.Join(absWs, "output"))
	fmt.Printf("  - 用户扩展规则区:   user-rules/\n")
	fmt.Printf("  - 个人长期记忆:     %%s\n", memPath)
	return 0
}

func runApStatus() int {
	fmt.Printf("Package:  %%s\n", appName)
	fmt.Printf("Version:  v%%s\n", appVersion)
	fmt.Printf("Built:    %%s\n", buildTime)
	fmt.Printf("Platform: %%s/%%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Printf("LogFile:  %%s\n", logRelPath)
	if manifestURL != "" {
		fmt.Printf("Manifest: %%s\n", manifestURL)
	} else {
		fmt.Println("Manifest: (未配置远端更新源，当前为纯离线包)")
	}
	return 0
}

func runApLogs() int {
	raw, err := os.ReadFile(logRelPath)
	if err != nil {
		fmt.Printf("暂无排障日志（路径: %%s）\n", logRelPath)
		return 0
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) > 30 {
		lines = lines[len(lines)-30:]
	}
	fmt.Printf("日志文件: %%s\n", logRelPath)
	for _, l := range lines {
		fmt.Println(l)
	}
	return 0
}

func runApUpgrade() int {
	appendLog("INFO", "ap-upgrade invoked")
	if manifestURL == "" {
		fmt.Println("当前包未配置 manifestUrl，属于纯离线分发包；如需升级请直接下载最新压缩包覆盖框架文件（workspace/、user-rules/ 与 .agents/memory.md 不受影响）。")
		return 0
	}
	fmt.Printf("自更新通道已预留（Manifest: %%s），将在 AgentPack V0.3 接入商城清单校验与原子自替换。\n", manifestURL)
	return 0
}

func main() {
	ensureUTF8Console()

	if len(os.Args) != 2 {
		appendLog("WARN", fmt.Sprintf("invalid args: %%v", os.Args[1:]))
		printHelp()
		os.Exit(1)
	}
	switch os.Args[1] {
	case "--load":
		buf := decodePayload()
		_, err := os.Stdout.Write(buf)
		for i := range buf {
			buf[i] = 0
		}
		if err != nil {
			appendLog("ERROR", fmt.Sprintf("load stdout write failed: %%v", err))
			os.Exit(1)
		}
		appendLog("INFO", "load succeeded")
	case "--ap-init":
		os.Exit(runApInit())
	case "--ap-status":
		os.Exit(runApStatus())
	case "--ap-logs":
		os.Exit(runApLogs())
	case "--ap-upgrade":
		os.Exit(runApUpgrade())
	case "--version", "-v":
		fmt.Printf("%%s core v%%s (built %%s)\n", appName, appVersion, buildTime)
	case "--help", "-h":
		printHelp()
	default:
		appendLog("WARN", fmt.Sprintf("unknown flag: %%s", os.Args[1]))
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
