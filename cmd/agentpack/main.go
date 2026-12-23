package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agentpack/internal/builder"
	"agentpack/internal/checker"
	"agentpack/internal/config"
	"agentpack/internal/envcheck"
	"agentpack/internal/i18n"
	"agentpack/internal/logger"
	"agentpack/internal/payload"
	"agentpack/internal/plugin"
	"agentpack/internal/reconcile"
	"agentpack/internal/scaffold"
	"agentpack/internal/verifier"
)

const version = "0.1.1"

func printUsage() {
	fmt.Print(i18n.T("usage.header", version))
	fmt.Println(i18n.T("usage.title"))
	fmt.Println(i18n.T("usage.init"))
	fmt.Println(i18n.T("usage.check"))
	fmt.Println(i18n.T("usage.build"))
	fmt.Println(i18n.T("usage.build_target"))
	fmt.Println(i18n.T("usage.verify"))
	fmt.Println(i18n.T("usage.lang"))
	fmt.Println(i18n.T("usage.plugin_list"))
	fmt.Println(i18n.T("usage.plugin_check"))
	fmt.Println(i18n.T("usage.plugin_rules"))
	fmt.Println(i18n.T("usage.plugin_apply"))
	fmt.Println(i18n.T("usage.logs"))
	fmt.Println(i18n.T("usage.version"))
	fmt.Println(i18n.T("usage.help"))
}

var (
	isAgentMode  = false
	useANSIColor = true
)

func devColor(code, s string) string {
	if isAgentMode || !useANSIColor {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func cGreen(s string) string  { return devColor("32", s) }
func cYellow(s string) string { return devColor("33", s) }
func cRed(s string) string    { return devColor("31", s) }
func cCyan(s string) string   { return devColor("36", s) }
func cDim(s string) string    { return devColor("90", s) }

func main() {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		useANSIColor = false
	}
	verbose := false
	cliLang := ""
	rawArgs := os.Args[1:]
	var args []string
	for i := 0; i < len(rawArgs); i++ {
		a := rawArgs[i]
		if a == "--agent" {
			isAgentMode = true
			continue
		}
		if a == "--verbose" || a == "-V" {
			verbose = true
			continue
		}
		if a == "--lang" && i+1 < len(rawArgs) {
			cliLang = rawArgs[i+1]
			i++
			continue
		}
		if strings.HasPrefix(a, "--lang=") {
			cliLang = strings.TrimPrefix(a, "--lang=")
			continue
		}
		args = append(args, a)
	}

	logger.Init(verbose)
	defer logger.Close()

	// 先解析语言优先级：CLI --lang > agentpack.json locale > ~/.agentpack/config.json > 系统语言
	projectLocale := ""
	if len(args) >= 1 {
		if wsDir := resolveWorkspaceDir(args[0], args); wsDir != "" {
			if absDir, err := filepath.Abs(wsDir); err == nil && reconcile.IsDeveloperWorkspace(absDir) {
				if cfg, cfgErr := config.Load(absDir); cfgErr == nil {
					projectLocale = cfg.Locale
				}
			}
		}
	}
	i18n.Resolve(cliLang, projectLocale)

	if len(args) < 1 {
		printUsage()
		os.Exit(1)
	}

	start := time.Now()
	cmd := args[0]
	logger.Info("command_start", "cmd", cmd, "lang", i18n.Current(), "args", strings.Join(args[1:], " "))

	// 全局前置状态调和（One-shot）：只要在开发者工作区内运行任意业务/维护命令，立即执行自动修复与漂移/阻断检测；
	// 命中 Fatal 严重错误直接报错并中止执行。
	runGlobalPreReconcile(cmd, args)

	switch cmd {
	case "init":
		cwd, err := os.Getwd()
		if err != nil {
			fatal(cmd, err)
		}
		targetDir := cwd
		if len(args) >= 2 && args[1] != "." {
			projName := strings.TrimSpace(args[1])
			if filepath.IsAbs(projName) || strings.HasPrefix(projName, "~") || strings.Contains(projName, "..") || strings.ContainsAny(projName, "/\\") {
				fatal(cmd, fmt.Errorf(i18n.T("init.bad_path", args[1])))
			}
			targetDir = filepath.Join(cwd, projName)
		}
		if err := envcheck.CheckWorkingDir(targetDir); err != nil {
			fatal(cmd, err)
		}
		name := filepath.Base(targetDir)
		if err := scaffold.Init(targetDir, name); err != nil {
			fatal(cmd, err)
		}
		logger.Info("command_done", "cmd", cmd, "dir", targetDir, "elapsed_ms", time.Since(start).Milliseconds())
		fmt.Print(i18n.T("init.success", targetDir))
		fmt.Println(i18n.T("init.next"))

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
			if isAgentMode {
				fmt.Println(i18n.T("check.pass"))
			} else {
				fmt.Println(cGreen("✔ " + i18n.T("check.pass")))
			}
			return
		}
		for _, iss := range rep.Issues {
			printIssueLine(iss)
			logger.Warn("check_issue", "level", iss.Level, "file", iss.File, "msg", iss.Message)
		}
		if rep.HasErrors() {
			fatal(cmd, fmt.Errorf("%s (%s)", i18n.T("check.fatal"), absDir))
		}

	case "build":
		targetVal, dir, skipVerify, splitZip := parseBuildArgs(args[1:])
		absDir, err := filepath.Abs(dir)
		if err != nil {
			fatal(cmd, err)
		}

		rep, err := checker.Run(absDir)
		if err != nil {
			fatal(cmd, err)
		}
		for _, iss := range rep.Issues {
			printIssueLine(iss)
		}
		if rep.HasErrors() {
			fatal(cmd, fmt.Errorf("%s (%s)", i18n.T("build.aborted"), absDir))
		}

		buildOpts := builder.Options{Target: targetVal, SplitZip: splitZip}
		if !isAgentMode {
			buildOpts.OnProgress = func(msg string) {
				fmt.Println(cDim("⏳ " + msg))
			}
		}
		res, err := builder.Build(absDir, buildOpts)
		if err != nil {
			fatal(cmd, err)
		}
		if !skipVerify {
			fmt.Println(cDim(i18n.T("verify.running")))
			vRep, vErr := verifier.RunWithZips(absDir, res.ZipPaths)
			if vErr != nil {
				fatal(cmd, vErr)
			}
			printVerifyReport(vRep)
			if vRep.HasErrors() {
				fatal(cmd, fmt.Errorf("%s (%s)", i18n.T("verify.fatal"), absDir))
			}
		}
		logger.Info("command_done", "cmd", cmd, "target", targetVal, "split", splitZip, "obfuscated_go", res.ObfuscatedGo, "files", strings.Join(res.BuiltFiles, ","), "elapsed_ms", time.Since(start).Milliseconds())
		fmt.Println(cCyan("========================================================"))
		if isAgentMode {
			fmt.Println(i18n.T("build.success"))
		} else {
			fmt.Println(cGreen("✔ " + i18n.T("build.success")))
		}
		fmt.Println(cCyan("========================================================"))
		fmt.Print(i18n.T("build.release_dir", res.ReleaseDir))
		if len(res.ZipPaths) > 0 {
			for _, zp := range res.ZipPaths {
				fmt.Print(i18n.T("build.zip_path", zp))
			}
		} else {
			fmt.Print(i18n.T("build.zip_path", res.ZipPath))
		}
		if res.BackupDir != "" {
			fmt.Print(i18n.T("build.backup_dir", res.BackupDir))
		}
		fmt.Println(cDim("--------------------------------------------------------"))
		fmt.Println(i18n.T("build.benchmark_title"))
		fmt.Print(i18n.T("build.has_agents", res.Stats.HasSourceAgents))
		fmt.Print(i18n.T("build.rules", res.Stats.RuleFiles, res.Stats.ClauseCount))
		fmt.Print(i18n.T("build.templates", res.Stats.TemplateFiles))
		fmt.Print(i18n.T("build.refs", res.Stats.ReferenceFiles))
		fmt.Print(i18n.T("build.canary", res.Stats.HasCanary))
		fmt.Print(i18n.T("build.payload_size", res.Stats.AlwaysDocs, res.Stats.ChunkCount, res.Stats.PayloadChars, res.Stats.OnDemandDocs, res.Stats.OnDemandChars))
		fmt.Print(i18n.T("build.payload_tokens", payload.FormatTokenEstimate(res.Stats.EstimatedTokens)))
		fmt.Println(cCyan("========================================================"))

	case "verify":
		dir := "."
		if len(args) >= 2 {
			dir = args[1]
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			fatal(cmd, err)
		}
		vRep, err := verifier.Run(absDir)
		if err != nil {
			fatal(cmd, err)
		}
		printVerifyReport(vRep)
		if vRep.HasErrors() {
			fatal(cmd, fmt.Errorf("%s (%s)", i18n.T("verify.fatal"), absDir))
		}
		logger.Info("command_done", "cmd", cmd, "issues", len(vRep.Issues), "elapsed_ms", time.Since(start).Milliseconds())

	case "lang":
		handleLangCmd(args[1:])
		logger.Info("command_done", "cmd", cmd, "elapsed_ms", time.Since(start).Milliseconds())

	case "plugin":
		handlePluginCmd(args[1:])
		logger.Info("command_done", "cmd", cmd, "elapsed_ms", time.Since(start).Milliseconds())

	case "logs":
		p := logger.LogPath()
		if p == "" {
			fmt.Println(i18n.T("logs.none"))
			return
		}
		fmt.Print(i18n.T("logs.path", p))
		raw, err := os.ReadFile(p)
		if err != nil {
			fmt.Println(i18n.T("logs.empty"))
			return
		}
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		if len(lines) > 30 {
			lines = lines[len(lines)-30:]
		}
		fmt.Println(i18n.T("logs.recent"))
		for _, l := range lines {
			fmt.Println(l)
		}

	case "version", "-v", "--version":
		fmt.Printf("agentpack v%s\n", version)

	case "help", "-h", "--help":
		printUsage()

	default:
		fmt.Fprint(os.Stderr, i18n.T("cmd.unknown", cmd))
		printUsage()
		os.Exit(1)
	}
}

func handleLangCmd(subArgs []string) {
	if len(subArgs) == 0 {
		globalVal := i18n.LoadOrInitGlobalLocale()
		fmt.Print(i18n.T("lang.current", i18n.Current(), globalVal, i18n.DetectSystemLocale()))
		if p := i18n.GlobalConfigPath(); p != "" {
			fmt.Print(i18n.T("lang.config_path", p))
		}
		return
	}
	val := strings.ToLower(strings.TrimSpace(subArgs[0]))
	if val != "zh" && val != "en" && val != "auto" {
		fatal("lang", fmt.Errorf("%s", i18n.T("lang.invalid", subArgs[0])))
	}
	if err := i18n.SaveGlobalLocale(val); err != nil {
		fatal("lang", err)
	}
	active := i18n.Resolve("", "")
	fmt.Print(i18n.T("lang.updated", val, active))
}

// parseBuildArgs 支持 --target（含逗号组合如 mac,win 或多次传入 --target）、--split、--skip-verify 与 [dir] 任意先后顺序
func parseBuildArgs(subArgs []string) (target string, dir string, skipVerify bool, splitZip bool) {
	var targets []string
	dir = "."
	for i := 0; i < len(subArgs); i++ {
		a := subArgs[i]
		if a == "--skip-verify" {
			skipVerify = true
			continue
		}
		if a == "--split" {
			splitZip = true
			continue
		}
		if a == "--target" && i+1 < len(subArgs) {
			targets = append(targets, subArgs[i+1])
			i++
			continue
		}
		if strings.HasPrefix(a, "--target=") {
			targets = append(targets, strings.TrimPrefix(a, "--target="))
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		if dir == "." {
			dir = a
		}
	}
	if len(targets) == 0 {
		return "native", dir, skipVerify, splitZip
	}
	return strings.Join(targets, ","), dir, skipVerify, splitZip
}

// resolveWorkspaceDir 根据子命令参数定位目标工作区目录；不需要工作区的命令返回空字符串
func resolveWorkspaceDir(cmd string, args []string) string {
	switch cmd {
	case "init", "lang", "version", "-v", "--version", "help", "-h", "--help":
		return ""
	case "check", "verify":
		if len(args) >= 2 {
			return args[1]
		}
		return "."
	case "build":
		_, dir, _, _ := parseBuildArgs(args[1:])
		return dir
	case "plugin":
		if len(args) >= 4 && args[1] == "apply" {
			return args[3]
		}
		return "."
	default:
		return "."
	}
}

// runGlobalPreReconcile 全局前置调和钩子：只要在开发者工作区运行 agentpack，立即执行自动修复 + 漂移/阻断检测
func runGlobalPreReconcile(cmd string, args []string) {
	wsDir := resolveWorkspaceDir(cmd, args)
	if wsDir == "" {
		return
	}
	if err := envcheck.CheckWorkingDir(wsDir); err != nil {
		fatal(cmd, err)
	}
	absDir, err := filepath.Abs(wsDir)
	if err != nil || !reconcile.IsDeveloperWorkspace(absDir) {
		return
	}

	projName := filepath.Base(absDir)
	if cfg, cfgErr := config.Load(absDir); cfgErr == nil && cfg.Name != "" {
		projName = cfg.Name
	}

	rep := reconcile.RunDeveloperWorkspace(absDir, projName)
	printReconcileReport(rep)
	if rep.HasFatal() {
		fatal(cmd, fmt.Errorf("%s", i18n.T("reconcile.fatal_abort", len(rep.FatalItems()))))
	}
}

func printVerifyReport(rep *verifier.Report) {
	s := rep.Stats
	fmt.Print(i18n.T("verify.summary",
		s.SourceFilesTotal, s.CoveredByCore, s.CoveredByPublic, s.CoveredByStudio, s.CoveredByActions, s.DroppedSourceFiles,
		s.VerifiedAlwaysPages, s.VerifiedOnDemand, s.CheckedDocRefs, s.CheckedAssetPaths, s.ZipEntries,
	))
	if len(rep.Issues) == 0 {
		if isAgentMode {
			fmt.Println(i18n.T("verify.pass"))
		} else {
			fmt.Println(cGreen("✔ " + i18n.T("verify.pass")))
		}
		return
	}
	for _, iss := range rep.Issues {
		if isAgentMode {
			fmt.Printf("[%s:%s] %s: %s\n", iss.Level, iss.Code, iss.Target, iss.Message)
		} else if iss.Level == "ERROR" {
			fmt.Printf("%s [%s] %s: %s\n", cRed("✖ [ERROR]"), iss.Code, iss.Target, iss.Message)
		} else {
			fmt.Printf("%s [%s] %s: %s\n", cYellow("⚠ [WARN]"), iss.Code, iss.Target, iss.Message)
		}
		logger.Warn("verify_issue", "level", iss.Level, "code", iss.Code, "target", iss.Target, "msg", iss.Message)
	}
}

func printIssueLine(iss checker.Issue) {
	if isAgentMode {
		fmt.Printf("[%s] %s: %s\n", iss.Level, iss.File, iss.Message)
		return
	}
	if iss.Level == "ERROR" {
		fmt.Printf("%s %s: %s\n", cRed("✖ [ERROR]"), iss.File, iss.Message)
	} else {
		fmt.Printf("%s %s: %s\n", cYellow("⚠ [WARN]"), iss.File, iss.Message)
	}
}

func printReconcileReport(rep *reconcile.Report) {
	for _, f := range rep.AppliedFixes() {
		if isAgentMode {
			fmt.Printf("[RECONCILE:%s] %s: %s\n", strings.ToUpper(string(f.Action)), f.Path, f.Message)
		} else {
			fmt.Printf("%s %s: %s\n", cYellow("⚠ ["+i18n.T("reconcile.auto_fix_tag")+"]"), f.Path, f.Message)
		}
		logger.Warn("reconcile_applied", "code", f.Code, "path", f.Path, "action", string(f.Action), "msg", f.Message)
	}
	for _, f := range rep.ActionItems() {
		if isAgentMode {
			fmt.Printf("[ACTION_REQUIRED:%s] %s: %s\n", f.Code, f.Path, f.Message)
			if f.NextStep != "" {
				fmt.Print(i18n.T("reconcile.next_step", f.NextStep))
			}
		} else {
			fmt.Printf("%s %s: %s\n", cYellow("⚠ ["+f.Code+"]"), f.Path, f.Message)
		}
		logger.Warn("reconcile_drift", "code", f.Code, "path", f.Path, "msg", f.Message)
	}
	for _, f := range rep.FatalItems() {
		if isAgentMode {
			fmt.Fprintf(os.Stderr, "[RECONCILE:FATAL:%s] %s: %s\n", f.Code, f.Path, f.Message)
			if f.NextStep != "" {
				fmt.Fprint(os.Stderr, i18n.T("reconcile.fatal_fix", f.NextStep))
			}
		} else {
			fmt.Fprintf(os.Stderr, "%s %s: %s\n", cRed("✖ [FATAL:"+f.Code+"]"), f.Path, f.Message)
		}
		logger.Error("reconcile_fatal", "code", f.Code, "path", f.Path, "msg", f.Message)
	}
}

func printStats(rep *checker.Report) {
	fmt.Print(i18n.T("stats.docs",
		rep.Stats.TotalDocs, rep.Stats.AlwaysDocs, rep.Stats.OnDemandDocs, rep.Stats.ClauseCount))
	fmt.Print(i18n.T("stats.size", rep.Stats.ChunkCount, rep.Stats.PayloadChars, rep.Stats.OnDemandChars))
	fmt.Print(i18n.T("stats.tokens", payload.FormatTokenEstimate(rep.Stats.EstimatedTokens)))
}

func handlePluginCmd(subArgs []string) {
	if len(subArgs) < 1 {
		fmt.Fprintln(os.Stderr, i18n.T("plugin.usage"))
		os.Exit(1)
	}
	now := time.Now()
	switch subArgs[0] {
	case "check":
		issues := plugin.ValidateAll()
		if len(issues) == 0 {
			fmt.Println(i18n.T("plugin.check_ok"))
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
			fatal("plugin check", fmt.Errorf("%s", i18n.T("plugin.check_fail")))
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
		fmt.Print(i18n.T("plugin.list_header", len(list)))
		for _, m := range list {
			var tags []string
			if devDef[m.ID] {
				tags = append(tags, i18n.T("plugin.tag_dev"))
			}
			if userDef[m.ID] {
				tags = append(tags, i18n.T("plugin.tag_user"))
			}
			tagStr := ""
			if len(tags) > 0 {
				tagStr = " [" + strings.Join(tags, " / ") + "]"
			}
			fmt.Printf("  - %s (v%s, audience=%s)%s: %s\n", m.ID, m.Version, m.Audience, tagStr, m.Summary)
		}
	case "rules":
		if len(subArgs) < 2 {
			fmt.Fprintln(os.Stderr, i18n.T("plugin.rules_usage"))
			os.Exit(1)
		}
		topic := ""
		if len(subArgs) >= 3 {
			topic = subArgs[2]
		}
		vars := map[string]string{
			"PROJECT_NAME": "MyProject",
			"VERSION":      version,
			"DATE":         now.Format("2006-01-02"),
			"DATETIME":     now.Format("2006-01-02 15:04"),
		}
		text, err := plugin.ReadRuleTopic(subArgs[1], topic, false, vars)
		if err != nil {
			fatal("plugin rules", err)
		}
		if text == "" {
			fmt.Print(i18n.T("plugin.rules_empty", subArgs[1]))
			return
		}
		fmt.Println(text)
	case "apply":
		if len(subArgs) < 2 {
			fmt.Fprintln(os.Stderr, i18n.T("plugin.apply_usage"))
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
			"DATE":         now.Format("2006-01-02"),
			"DATETIME":     now.Format("2006-01-02 15:04"),
		}
		created, skipped, err := plugin.ApplyTemplates(subArgs[1], absDir, false, vars, false)
		if err != nil {
			fatal("plugin apply", err)
		}
		fmt.Print(i18n.T("plugin.apply_done", subArgs[1], absDir, len(created), len(skipped)))
	default:
		fmt.Fprint(os.Stderr, i18n.T("plugin.unknown", subArgs[0]))
		os.Exit(1)
	}
}

func fatal(cmd string, err error) {
	logger.Error("command_failed", "cmd", cmd, "error", err.Error())
	fmt.Fprint(os.Stderr, i18n.T("err.prefix", err))
	if p := logger.LogPath(); p != "" {
		fmt.Fprint(os.Stderr, i18n.T("err.log_hint", p))
	}
	os.Exit(1)
}
