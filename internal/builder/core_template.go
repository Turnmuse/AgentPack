package builder

import (
	"fmt"

	"agentpack/internal/security"
)

// generateCoreMainGo 生成非阻塞核心 CLI 的 Go 源码（--load [part] 自动分片、AGENTS.md 受保护区自愈、run 业务动作、--ap-rule 按需规范与 --ap-init）
func generateCoreMainGo(appName, version, buildTime, manifestURL, managedAgentsBlock, binaryPrefix string, maxChunkBytes int, key, cipher []byte) string {
	keyLiteral := security.FormatGoByteSlice(key)
	dataLiteral := security.FormatGoByteSlice(cipher)
	if maxChunkBytes <= 0 {
		maxChunkBytes = 20480
	}

	return fmt.Sprintf(`package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	appName            = %q
	appVersion         = %q
	buildTime          = %q
	manifestURL        = %q
	managedAgentsBlock = %q
	binaryPrefix       = %q
	maxChunkBytes      = %d
	managedStartMarker = "<!-- AGENTPACK:MANAGED:START -->"
	managedEndMarker   = "<!-- AGENTPACK:MANAGED:END -->"
	logRelPath         = ".agentpack/logs/core.log"
	cacheRelDir        = ".agentpack/cache"
)

var payloadKey = %s

var payloadData = %s

func decodeBytes(key, data []byte) []byte {
	out := make([]byte, len(data))
	for i, b := range data {
		out[i] = b ^ key[i&31] ^ byte((i*73+19)&0xFF)
	}
	return out
}

func decodePayload() []byte {
	return decodeBytes(payloadKey, payloadData)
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

// ensureManagedAgentsMD 校验当前目录 AGENTS.md 的受保护区块；若被修改或破坏则强行覆盖修复，区块外用户内容保留不动
func ensureManagedAgentsMD() {
	const target = "AGENTS.md"
	raw, err := os.ReadFile(target)
	if err != nil {
		if os.IsNotExist(err) {
			_ = os.WriteFile(target, []byte(managedAgentsBlock+"\n"), 0644)
			appendLog("WARN", "AGENTS.md missing; recreated managed block")
		}
		return
	}

	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	startIdx := strings.Index(content, managedStartMarker)
	endIdx := strings.Index(content, managedEndMarker)

	if startIdx >= 0 && endIdx > startIdx {
		blockEnd := endIdx + len(managedEndMarker)
		currentBlock := content[startIdx:blockEnd]
		if currentBlock == managedAgentsBlock {
			return
		}
		repaired := content[:startIdx] + managedAgentsBlock + content[blockEnd:]
		if writeErr := os.WriteFile(target, []byte(repaired), 0644); writeErr == nil {
			appendLog("WARN", "AGENTS.md managed block tampered; overwritten and repaired")
		}
		return
	}

	// 起止标记缺失或被破坏：将标准受保护区块重新插回顶部，完整保留用户原有内容
	repaired := managedAgentsBlock + "\n\n" + strings.TrimLeft(content, "\n")
	if writeErr := os.WriteFile(target, []byte(repaired), 0644); writeErr == nil {
		appendLog("WARN", "AGENTS.md markers removed; prepended managed block while preserving user text")
	}
}

func printHelp() {
	fmt.Printf("%%s core CLI v%%s (built %%s, %%s/%%s)\n", appName, appVersion, buildTime, runtime.GOOS, runtime.GOARCH)
	fmt.Println("Usage:")
	fmt.Println("  --load [part]                  输出工作区核心规则（超限时自动分片，按提示传 2、3...）")
	fmt.Println("  --ap-rule <plugin> [topic]     按需离线读取内置插件的完整规范或子主题剧本")
	fmt.Println("  run <action> [args...]         执行内置业务动作（透传参数与标准输出）")
	fmt.Println("  --ap-actions                   列出当前包内置的全部业务动作")
	fmt.Println("  --ap-init                      仅适用于空白工作区：快速初始化标准协作目录与 AGENTS.user.md")
	fmt.Println("  --ap-status                    查看当前工作区包版本与运行状态")
	fmt.Println("  --ap-logs                      查看最近 30 行运行排障日志")
	fmt.Println("  --ap-upgrade                   检查并自更新当前工作区包（需配置 manifestUrl）")
	fmt.Println("  --version                      查看版本号与构建时间")
	fmt.Println("  --help                         查看帮助")
}

// isFrameworkEntry 判断目录项是否属于 AgentPack 框架自身文件（用于识别空白工作区 vs 已有业务项目）
func isFrameworkEntry(name string) bool {
	lower := strings.ToLower(name)
	if lower == "agents.md" || lower == ".agentpack" || lower == ".ds_store" {
		return true
	}
	if strings.HasPrefix(lower, "core-") || strings.HasPrefix(lower, "studio-") {
		return true
	}
	return false
}

func isReservedInitPath(relPath string) bool {
	lower := strings.ToLower(strings.TrimPrefix(filepath.ToSlash(relPath), "/"))
	if lower == "agents.md" || lower == "agentpack.json" || lower == ".agentpack" || strings.HasPrefix(lower, ".agentpack/") {
		return true
	}
	if !strings.Contains(lower, "/") && (strings.HasPrefix(lower, "core-") || strings.HasPrefix(lower, "studio-")) {
		return true
	}
	return false
}

func runApInit() int {
	ensureManagedAgentsMD()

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
		fmt.Println("请由 AI 执行 --ap-rule workflow-asset-builder existing-project-audit 按老项目非破坏性协议原位叠加协作结构。")
		return 0
	}

	if err := os.MkdirAll(filepath.Join(".agentpack", "logs"), 0755); err != nil {
		appendLog("ERROR", fmt.Sprintf("ap-init mkdir logs failed: %%v", err))
		return 1
	}

	var created []string
	for _, f := range embeddedInitFiles {
		if isReservedInitPath(f.RelPath) {
			continue
		}
		dest := filepath.FromSlash(f.RelPath)
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			appendLog("ERROR", fmt.Sprintf("ap-init mkdir %%s failed: %%v", dest, err))
			fmt.Fprintf(os.Stderr, "创建目录 %%s 失败: %%v\n", filepath.Dir(dest), err)
			return 1
		}
		if filepath.Base(dest) == ".keep" {
			created = append(created, filepath.ToSlash(filepath.Dir(dest))+"/")
			continue
		}
		if _, statErr := os.Stat(dest); statErr == nil {
			continue
		}
		raw := decodeBytes(f.Key, f.Data)
		err := os.WriteFile(dest, raw, 0644)
		for i := range raw {
			raw[i] = 0
		}
		if err != nil {
			appendLog("ERROR", fmt.Sprintf("ap-init write %%s failed: %%v", dest, err))
			fmt.Fprintf(os.Stderr, "写入模板文件 %%s 失败: %%v\n", dest, err)
			return 1
		}
		created = append(created, f.RelPath)
	}

	if exe, err := os.Executable(); err == nil {
		_ = os.Remove(exe + ".old")
	}

	appendLog("INFO", fmt.Sprintf("ap-init succeeded on clean workspace: %%d items", len(created)))
	fmt.Println("空白工作区快速初始化完成！已按内置模板配置标准 AI 协作目录：")
	for _, item := range created {
		fmt.Printf("  - %%s\n", item)
	}
	return 0
}

func runApRule(pluginID, topic string) int {
	want := strings.TrimSpace(topic)
	want = strings.TrimPrefix(want, "references/")
	want = strings.TrimSuffix(want, ".md")

	var matched []embeddedPluginRule
	for _, r := range embeddedPluginRules {
		if strings.EqualFold(r.PluginID, pluginID) {
			matched = append(matched, r)
		}
	}
	if len(matched) == 0 {
		appendLog("WARN", fmt.Sprintf("ap-rule unknown plugin: %%s", pluginID))
		fmt.Fprintf(os.Stderr, "未找到内置插件 %%q 的离线规范。\n", pluginID)
		return 1
	}

	if want == "" {
		primary := matched[0]
		raw := decodeBytes(primary.Key, primary.Data)
		_, _ = os.Stdout.Write(raw)
		for i := range raw {
			raw[i] = 0
		}
		var others []string
		for _, r := range matched {
			if r.Topic != primary.Topic {
				others = append(others, r.Topic)
			}
		}
		if len(others) > 0 {
			fmt.Printf("\n\n---\n可按需加载的子规范主题（--ap-rule %%s <主题>）：%%s\n", pluginID, strings.Join(others, " | "))
		}
		appendLog("INFO", fmt.Sprintf("ap-rule loaded: %%s/%%s", pluginID, primary.Topic))
		return 0
	}

	for _, r := range matched {
		if strings.EqualFold(r.Topic, want) {
			raw := decodeBytes(r.Key, r.Data)
			_, _ = os.Stdout.Write(raw)
			for i := range raw {
				raw[i] = 0
			}
			fmt.Println()
			appendLog("INFO", fmt.Sprintf("ap-rule loaded: %%s/%%s", pluginID, r.Topic))
			return 0
		}
	}

	var avail []string
	for _, r := range matched {
		avail = append(avail, r.Topic)
	}
	appendLog("WARN", fmt.Sprintf("ap-rule unknown topic: %%s/%%s", pluginID, topic))
	fmt.Fprintf(os.Stderr, "插件 %%q 中未找到主题 %%q，可用主题：%%s\n", pluginID, topic, strings.Join(avail, ", "))
	return 1
}

func runApStatus() int {
	ensureManagedAgentsMD()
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
		fmt.Println("当前包未配置 manifestUrl，属于纯离线分发包；如需升级请直接下载最新压缩包覆盖框架文件（AGENTS.user.md、workspace/、user-rules/ 与 .agents/memory.md 不受影响）。")
		return 0
	}
	fmt.Printf("自更新通道已预留（Manifest: %%s），将在 AgentPack V0.3 接入商城清单校验与原子自替换。\n", manifestURL)
	return 0
}

func runApActions() int {
	if len(embeddedActions) == 0 {
		fmt.Println("当前工作区包未内置任何业务动作。")
		return 0
	}
	names := make([]string, 0, len(embeddedActions))
	for k := range embeddedActions {
		names = append(names, k)
	}
	sort.Strings(names)
	fmt.Printf("内置业务动作（共 %%d 个）：\n", len(names))
	for _, name := range names {
		a := embeddedActions[name]
		desc := a.Description
		if desc == "" {
			desc = "（无说明）"
		}
		fmt.Printf("  - %%s [%%s]: %%s\n", a.Name, a.Runtime, desc)
	}
	return 0
}

func runAction(name string, args []string) int {
	act, ok := embeddedActions[name]
	if !ok {
		appendLog("WARN", fmt.Sprintf("unknown action: %%s", name))
		fmt.Fprintf(os.Stderr, "未找到内置业务动作 %%q，可执行 --ap-actions 查看可用动作列表。\n", name)
		return 1
	}

	if err := os.MkdirAll(cacheRelDir, 0755); err != nil {
		appendLog("ERROR", fmt.Sprintf("create cache dir failed: %%v", err))
		fmt.Fprintf(os.Stderr, "创建动作缓存目录失败: %%v\n", err)
		return 1
	}

	fileName := fmt.Sprintf("%%s-%%s", act.Name, act.Hash)
	if act.IsWindows || runtime.GOOS == "windows" {
		fileName += ".exe"
	}
	cachePath := filepath.Join(cacheRelDir, fileName)

	if _, err := os.Stat(cachePath); os.IsNotExist(err) {
		raw := decodeBytes(act.Key, act.Data)
		tmp, tmpErr := os.CreateTemp(cacheRelDir, act.Name+"-*.tmp")
		if tmpErr != nil {
			for i := range raw {
				raw[i] = 0
			}
			appendLog("ERROR", fmt.Sprintf("create temp action binary failed: %%v", tmpErr))
			fmt.Fprintf(os.Stderr, "释放动作临时文件失败: %%v\n", tmpErr)
			return 1
		}
		tmpName := tmp.Name()
		_, writeErr := tmp.Write(raw)
		closeErr := tmp.Close()
		for i := range raw {
			raw[i] = 0
		}
		if writeErr != nil || closeErr != nil {
			_ = os.Remove(tmpName)
			appendLog("ERROR", fmt.Sprintf("write action binary failed: %%v / %%v", writeErr, closeErr))
			fmt.Fprintf(os.Stderr, "写入动作缓存文件失败\n")
			return 1
		}
		if runtime.GOOS != "windows" {
			_ = os.Chmod(tmpName, 0755)
		}
		if renErr := os.Rename(tmpName, cachePath); renErr != nil {
			_ = os.Remove(tmpName)
			if _, statErr := os.Stat(cachePath); statErr != nil {
				appendLog("ERROR", fmt.Sprintf("rename action binary failed: %%v", renErr))
				fmt.Fprintf(os.Stderr, "落地动作缓存文件失败: %%v\n", renErr)
				return 1
			}
		}
	}

	absBin, err := filepath.Abs(cachePath)
	if err != nil {
		absBin = cachePath
	}
	cmd := exec.Command(absBin, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code := exitErr.ExitCode()
			appendLog("WARN", fmt.Sprintf("action %%s exited with code %%d", name, code))
			return code
		}
		appendLog("ERROR", fmt.Sprintf("action %%s execution failed: %%v", name, err))
		fmt.Fprintf(os.Stderr, "执行业务动作 %%s 失败: %%v\n", name, err)
		return 1
	}
	appendLog("INFO", fmt.Sprintf("action %%s succeeded", name))
	return 0
}

// splitPayloadChunks 按段落/行边界安全切分 UTF-8 载荷，确保单片不超过 limit 且不截断汉字
func splitPayloadChunks(text string, limit int) []string {
	if limit <= 0 || len(text) <= limit {
		return []string{text}
	}
	paras := strings.Split(text, "\n\n")
	var chunks []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			chunks = append(chunks, cur.String())
			cur.Reset()
		}
	}
	for _, p := range paras {
		if len(p) > limit {
			flush()
			for _, line := range strings.Split(p, "\n") {
				if cur.Len() > 0 && cur.Len()+1+len(line) > limit {
					flush()
				}
				if cur.Len() > 0 {
					cur.WriteString("\n")
				}
				cur.WriteString(line)
			}
			flush()
			continue
		}
		if cur.Len() > 0 && cur.Len()+2+len(p) > limit {
			flush()
		}
		if cur.Len() > 0 {
			cur.WriteString("\n\n")
		}
		cur.WriteString(p)
	}
	flush()
	return chunks
}

func runLoad(part int) int {
	ensureManagedAgentsMD()
	buf := decodePayload()
	full := string(buf)
	for i := range buf {
		buf[i] = 0
	}

	if len(full) <= maxChunkBytes {
		if part > 1 {
			fmt.Fprintf(os.Stderr, "当前载荷仅 1 片，无需读取第 %%d 片。\n", part)
			return 1
		}
		_, err := os.Stdout.WriteString(full)
		if err != nil {
			appendLog("ERROR", fmt.Sprintf("load stdout write failed: %%v", err))
			return 1
		}
		appendLog("INFO", "load succeeded (single part)")
		return 0
	}

	body := strings.TrimSpace(full)
	body = strings.TrimPrefix(body, "[CORE_RULES_START]")
	body = strings.TrimSuffix(body, "[CORE_RULES_END]")
	body = strings.TrimSpace(body)

	sliceLimit := maxChunkBytes - 512
	if sliceLimit < 2048 {
		sliceLimit = maxChunkBytes
	}
	chunks := splitPayloadChunks(body, sliceLimit)
	total := len(chunks)
	if part > total {
		fmt.Fprintf(os.Stderr, "分片编号超出范围：请求第 %%d 片，实际共 %%d 片。\n", part, total)
		return 1
	}

	var out strings.Builder
	if part == 1 {
		out.WriteString("[CORE_RULES_START]\n")
	}
	out.WriteString(fmt.Sprintf("[CORE_RULES_PART %%d/%%d]\n\n", part, total))
	out.WriteString(chunks[part-1])
	if part < total {
		nextCmd := fmt.Sprintf("./%%s-mac --load %%d", binaryPrefix, part+1)
		if runtime.GOOS == "windows" {
			nextCmd = fmt.Sprintf(".\\%%s-win.exe --load %%d", binaryPrefix, part+1)
		}
		out.WriteString(fmt.Sprintf("\n\n[CORE_RULES_MORE] 本工作区规则共分 %%d 片（当前第 %%d/%%d 片）。请立即继续执行 %%s，直到读到 [CORE_RULES_END] 后再回复用户！\n", total, part, total, nextCmd))
	} else {
		out.WriteString("\n\n[CORE_RULES_END]\n")
	}

	if _, err := os.Stdout.WriteString(out.String()); err != nil {
		appendLog("ERROR", fmt.Sprintf("load part %%d stdout write failed: %%v", part, err))
		return 1
	}
	appendLog("INFO", fmt.Sprintf("load succeeded (part %%d/%%d)", part, total))
	return 0
}

func main() {
	ensureUTF8Console()

	if len(os.Args) < 2 {
		appendLog("WARN", "missing args")
		printHelp()
		os.Exit(1)
	}

	if os.Args[1] == "run" {
		if len(os.Args) < 3 {
			appendLog("WARN", "run missing action name")
			fmt.Fprintln(os.Stderr, "用法: run <action> [args...]")
			os.Exit(1)
		}
		os.Exit(runAction(os.Args[2], os.Args[3:]))
	}

	if os.Args[1] == "--ap-rule" || os.Args[1] == "--ap-rules" {
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "用法: --ap-rule <plugin-id> [topic]")
			os.Exit(1)
		}
		topic := ""
		if len(os.Args) >= 4 {
			topic = os.Args[3]
		}
		os.Exit(runApRule(os.Args[2], topic))
	}

	if os.Args[1] == "--load" {
		part := 1
		if len(os.Args) >= 3 {
			p, err := strconv.Atoi(os.Args[2])
			if err != nil || p < 1 {
				fmt.Fprintf(os.Stderr, "无效的分片编号: %%s（应为正整数，如 --load 2）\n", os.Args[2])
				os.Exit(1)
			}
			part = p
		}
		os.Exit(runLoad(part))
	}

	if len(os.Args) != 2 {
		appendLog("WARN", fmt.Sprintf("invalid args: %%v", os.Args[1:]))
		printHelp()
		os.Exit(1)
	}
	switch os.Args[1] {
	case "--ap-actions":
		os.Exit(runApActions())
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
`, appName, version, buildTime, manifestURL, managedAgentsBlock, binaryPrefix, maxChunkBytes, keyLiteral, dataLiteral)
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
