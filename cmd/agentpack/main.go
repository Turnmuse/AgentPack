package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agentpack/internal/builder"
	"agentpack/internal/checker"
	"agentpack/internal/logger"
	"agentpack/internal/plugin"
	"agentpack/internal/scaffold"
)

const version = "0.1.0"

func printUsage() {
	fmt.Printf("AgentPack v%s — 面向普通用户分发的封装式 Agent 工作区开发框架\n\n", version)
	fmt.Println("Usage:")
	fmt.Println("  agentpack [--verbose] init [dir]             通过内置插件模板初始化工作区骨架")
	fmt.Println("  agentpack [--verbose] check [dir]            体检工作区（20KB 红线、断链、密钥与动作校验）")
	fmt.Println("  agentpack [--verbose] build [flags] [dir]    混淆编译核心 CLI 与成品 zip")
	fmt.Println("    --target native|mac|win|all                目标平台（默认 native）")
	fmt.Println("  agentpack plugin list                        列出所有内置 Agent 插件")
	fmt.Println("  agentpack plugin check                       校验所有内置插件的清单与保留路径红线")
	fmt.Println("  agentpack plugin rules <id> [topic]          按需输出指定插件的主规范或子主题剧本")
	fmt.Println("  agentpack plugin apply <id> [dir]            按需实例化指定插件模板（不覆盖已有文件）")
	fmt.Println("  agentpack logs                               查看本机最近排障日志路径与末尾内容")
	fmt.Println("  agentpack version                         查看版本")
	fmt.Println("  agentpack help                            查看帮助")
}

func main() {
	verbose := false
	rawArgs := os.Args[1:]
	var args []string
	for _, a := range rawArgs {
		if a == "--verbose" || a == "-V" {
			verbose = true
			continue
		}
		args = append(args, a)
	}

	logger.Init(verbose)
	defer logger.Close()

	if len(args) < 1 {
		printUsage()
		os.Exit(1)
	}

	start := time.Now()
	cmd := args[0]
	logger.Info("command_start", "cmd", cmd, "args", strings.Join(args[1:], " "))

	switch cmd {
	case "init":
		dir := "."
		if len(args) >= 2 {
			dir = args[1]
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			fatal(cmd, err)
		}
		name := filepath.Base(absDir)
		if err := scaffold.Init(absDir, name); err != nil {
			fatal(cmd, err)
		}
		logger.Info("command_done", "cmd", cmd, "dir", absDir, "elapsed_ms", time.Since(start).Milliseconds())
		fmt.Printf("初始化成功！工作区目录: %s\n", absDir)
		fmt.Println("下一步：编辑 source/ 下的规则与网页，然后运行 `agentpack check` 和 `agentpack build`。")

	case "check":
		dir := "."
		if len(args) >= 2 {
			dir = args[1]
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			fatal(cmd, err)
		}
		rep, err := checker.Run(absDir)
		if err != nil {
			fatal(cmd, err)
		}
		printStats(rep)
		if len(rep.Issues) == 0 {
			logger.Info("command_done", "cmd", cmd, "issues", 0, "elapsed_ms", time.Since(start).Milliseconds())
			fmt.Println("体检通过：未发现错误或告警。")
			return
		}
		for _, iss := range rep.Issues {
			fmt.Printf("[%s] %s: %s\n", iss.Level, iss.File, iss.Message)
			logger.Warn("check_issue", "level", iss.Level, "file", iss.File, "msg", iss.Message)
		}
		if rep.HasErrors() {
			fatal(cmd, fmt.Errorf("体检存在阻塞性 ERROR 项"))
		}

	case "build":
		fs := flag.NewFlagSet("build", flag.ExitOnError)
		target := fs.String("target", "native", "编译目标平台: native | mac | win | all")
		_ = fs.Parse(args[1:])
		dir := "."
		if fs.NArg() >= 1 {
			dir = fs.Arg(0)
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			fatal(cmd, err)
		}

		rep, err := checker.Run(absDir)
		if err != nil {
			fatal(cmd, err)
		}
		for _, iss := range rep.Issues {
			fmt.Printf("[%s] %s: %s\n", iss.Level, iss.File, iss.Message)
		}
		if rep.HasErrors() {
			fatal(cmd, fmt.Errorf("构建中止：请先修复上述 ERROR 项"))
		}

		res, err := builder.Build(absDir, builder.Options{Target: *target})
		if err != nil {
			fatal(cmd, err)
		}
		logger.Info("command_done", "cmd", cmd, "target", *target, "files", strings.Join(res.BuiltFiles, ","), "elapsed_ms", time.Since(start).Milliseconds())
		fmt.Println("========================================================")
		fmt.Println("AgentPack 构建成功！")
		fmt.Println("========================================================")
		fmt.Printf("发布目录:   %s\n", res.ReleaseDir)
		fmt.Printf("成品压缩包: %s\n", res.ZipPath)
		fmt.Printf("生成产物:   %v\n", res.BuiltFiles)
		fmt.Println("--------------------------------------------------------")
		fmt.Println("【测试方核对基准（不会写入明文 AGENTS.md）】")
		fmt.Printf("  - 业务总纲 (source/AGENTS.md): %v\n", res.Stats.HasSourceAgents)
		fmt.Printf("  - 规范文件 (rules/):           %d 份（共 %d 条条款）\n", res.Stats.RuleFiles, res.Stats.ClauseCount)
		fmt.Printf("  - 模板文件 (templates/):       %d 份\n", res.Stats.TemplateFiles)
		fmt.Printf("  - 参考文件 (references/):      %d 份\n", res.Stats.ReferenceFiles)
		fmt.Printf("  - 自定义口令 (canary):         %v\n", res.Stats.HasCanary)
		fmt.Printf("  - 载荷大小:                    %d 字节（%d 字符）\n", res.Stats.PayloadBytes, res.Stats.PayloadChars)
		fmt.Println("========================================================")

	case "plugin":
		handlePluginCmd(args[1:])
		logger.Info("command_done", "cmd", cmd, "elapsed_ms", time.Since(start).Milliseconds())

	case "logs":
		p := logger.LogPath()
		if p == "" {
			fmt.Println("当前未生成日志文件。")
			return
		}
		fmt.Printf("当前日志文件: %s\n", p)
		raw, err := os.ReadFile(p)
		if err != nil {
			fmt.Println("暂无历史日志内容。")
			return
		}
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		if len(lines) > 30 {
			lines = lines[len(lines)-30:]
		}
		fmt.Println("--- 最近日志 ---")
		for _, l := range lines {
			fmt.Println(l)
		}

	case "version", "-v", "--version":
		fmt.Printf("agentpack v%s\n", version)

	case "help", "-h", "--help":
		printUsage()

	default:
		fmt.Fprintf(os.Stderr, "未知命令: %s\n\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

func printStats(rep *checker.Report) {
	fmt.Printf("文档统计: 总计 %d 份（规范 %d 份 / %d 条条款，模板 %d 份，参考 %d 份）\n",
		rep.Stats.TotalDocs, rep.Stats.RuleFiles, rep.Stats.ClauseCount, rep.Stats.TemplateFiles, rep.Stats.ReferenceFiles)
	fmt.Printf("载荷大小: %d 字节（%d 字符）\n", rep.Stats.PayloadBytes, rep.Stats.PayloadChars)
}

func handlePluginCmd(subArgs []string) {
	if len(subArgs) < 1 {
		fmt.Fprintln(os.Stderr, "用法: agentpack plugin <list | check | rules <id> [topic] | apply <id> [dir]>")
		os.Exit(1)
	}
	switch subArgs[0] {
	case "check":
		issues := plugin.ValidateAll()
		if len(issues) == 0 {
			fmt.Println("内置插件校验通过：所有插件均符合保留路径与清单规范。")
			return
		}
		hasErr := false
		for _, iss := range issues {
			fmt.Printf("[%s] (%s) %s: %s\n", iss.Level, iss.Plugin, iss.Path, iss.Message)
			if iss.Level == "ERROR" {
				hasErr = true
			}
		}
		if hasErr {
			fatal("plugin check", fmt.Errorf("插件规范校验存在阻塞性 ERROR 项"))
		}
	case "list":
		list, err := plugin.List("")
		if err != nil {
			fatal("plugin list", err)
		}
		reg, _ := plugin.LoadRegistry()
		devDef := map[string]bool{}
		userDef := map[string]bool{}
		if reg != nil {
			for _, id := range reg.DefaultDeveloperPlugins {
				devDef[id] = true
			}
			for _, id := range reg.DefaultEndUserPlugins {
				userDef[id] = true
			}
		}
		fmt.Printf("内置 Agent 插件（共 %d 个）：\n", len(list))
		for _, m := range list {
			var tags []string
			if devDef[m.ID] {
				tags = append(tags, "默认开发模板")
			}
			if userDef[m.ID] {
				tags = append(tags, "默认内置用户侧")
			}
			tagStr := ""
			if len(tags) > 0 {
				tagStr = " [" + strings.Join(tags, " / ") + "]"
			}
			fmt.Printf("  - %s (v%s, audience=%s)%s: %s\n", m.ID, m.Version, m.Audience, tagStr, m.Summary)
		}
	case "rules":
		if len(subArgs) < 2 {
			fmt.Fprintln(os.Stderr, "用法: agentpack plugin rules <plugin-id> [topic]")
			os.Exit(1)
		}
		topic := ""
		if len(subArgs) >= 3 {
			topic = subArgs[2]
		}
		vars := map[string]string{
			"PROJECT_NAME": "MyProject",
			"VERSION":      version,
			"DATE":         time.Now().Format("2006-01-02"),
		}
		text, err := plugin.ReadRuleTopic(subArgs[1], topic, false, vars)
		if err != nil {
			fatal("plugin rules", err)
		}
		if text == "" {
			fmt.Printf("插件 %q 未包含面向开发者的规则文档。\n", subArgs[1])
			return
		}
		fmt.Println(text)
	case "apply":
		if len(subArgs) < 2 {
			fmt.Fprintln(os.Stderr, "用法: agentpack plugin apply <plugin-id> [dir]")
			os.Exit(1)
		}
		dir := "."
		if len(subArgs) >= 3 {
			dir = subArgs[2]
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			fatal("plugin apply", err)
		}
		vars := map[string]string{
			"PROJECT_NAME": filepath.Base(absDir),
			"VERSION":      version,
			"DATE":         time.Now().Format("2006-01-02"),
		}
		created, skipped, err := plugin.ApplyTemplates(subArgs[1], absDir, false, vars, false)
		if err != nil {
			fatal("plugin apply", err)
		}
		fmt.Printf("插件 %s 模板已应用到 %s（新增 %d 个文件，跳过已存在 %d 个文件）\n", subArgs[1], absDir, len(created), len(skipped))
	default:
		fmt.Fprintf(os.Stderr, "未知 plugin 子命令: %s\n", subArgs[0])
		os.Exit(1)
	}
}

func fatal(cmd string, err error) {
	logger.Error("command_failed", "cmd", cmd, "error", err.Error())
	fmt.Fprintf(os.Stderr, "错误: %v\n", err)
	if p := logger.LogPath(); p != "" {
		fmt.Fprintf(os.Stderr, "排查日志: %s（也可运行 `agentpack logs` 查看）\n", p)
	}
	os.Exit(1)
}
