package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"agentpack/internal/builder"
	"agentpack/internal/checker"
	"agentpack/internal/scaffold"
)

const version = "0.1.0"

func printUsage() {
	fmt.Printf("AgentPack v%s — 面向普通用户分发的封装式 Agent 工作区开发框架\n\n", version)
	fmt.Println("Usage:")
	fmt.Println("  agentpack init [dir]              初始化标准封装式工作区骨架")
	fmt.Println("  agentpack check [dir]             体检工作区（体积红线、断链、敏感密钥扫描）")
	fmt.Println("  agentpack build [flags] [dir]     混淆编译核心 CLI、后台 Web 服务 CLI 与成品 zip")
	fmt.Println("    --target native|mac|win|all     目标平台（默认 native）")
	fmt.Println("  agentpack version                 查看版本")
	fmt.Println("  agentpack help                    查看帮助")
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "init":
		dir := "."
		if len(os.Args) >= 3 {
			dir = os.Args[2]
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			fatal(err)
		}
		name := filepath.Base(absDir)
		if err := scaffold.Init(absDir, name); err != nil {
			fatal(err)
		}
		fmt.Printf("初始化成功！工作区目录: %s\n", absDir)
		fmt.Println("下一步：编辑 source/ 下的规则与网页，然后运行 `agentpack check` 和 `agentpack build`。")

	case "check":
		dir := "."
		if len(os.Args) >= 3 {
			dir = os.Args[2]
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			fatal(err)
		}
		rep, err := checker.Run(absDir)
		if err != nil {
			fatal(err)
		}
		printStats(rep)
		if len(rep.Issues) == 0 {
			fmt.Println("体检通过：未发现错误或告警。")
			return
		}
		for _, iss := range rep.Issues {
			fmt.Printf("[%s] %s: %s\n", iss.Level, iss.File, iss.Message)
		}
		if rep.HasErrors() {
			os.Exit(1)
		}

	case "build":
		fs := flag.NewFlagSet("build", flag.ExitOnError)
		target := fs.String("target", "native", "编译目标平台: native | mac | win | all")
		_ = fs.Parse(os.Args[2:])
		dir := "."
		if fs.NArg() >= 1 {
			dir = fs.Arg(0)
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			fatal(err)
		}

		// 构建前自动执行体检，存在 ERROR 则阻断构建
		rep, err := checker.Run(absDir)
		if err != nil {
			fatal(err)
		}
		for _, iss := range rep.Issues {
			fmt.Printf("[%s] %s: %s\n", iss.Level, iss.File, iss.Message)
		}
		if rep.HasErrors() {
			fmt.Fprintln(os.Stderr, "构建中止：请先修复上述 ERROR 项。")
			os.Exit(1)
		}

		res, err := builder.Build(absDir, builder.Options{Target: *target})
		if err != nil {
			fatal(err)
		}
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

	case "version", "-v", "--version":
		fmt.Printf("agentpack v%s\n", version)

	case "help", "-h", "--help":
		printUsage()

	default:
		fmt.Fprintf(os.Stderr, "未知命令: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printStats(rep *checker.Report) {
	fmt.Printf("文档统计: 总计 %d 份（规范 %d 份 / %d 条条款，模板 %d 份，参考 %d 份）\n",
		rep.Stats.TotalDocs, rep.Stats.RuleFiles, rep.Stats.ClauseCount, rep.Stats.TemplateFiles, rep.Stats.ReferenceFiles)
	fmt.Printf("载荷大小: %d 字节（%d 字符）\n", rep.Stats.PayloadBytes, rep.Stats.PayloadChars)
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "错误: %v\n", err)
	os.Exit(1)
}
