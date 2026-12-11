package checker

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"agentpack/internal/config"
	"agentpack/internal/payload"
)

type Issue struct {
	Level   string // ERROR | WARN
	File    string
	Message string
}

type Report struct {
	Stats  payload.Stats
	Issues []Issue
}

func (r *Report) HasErrors() bool {
	for _, iss := range r.Issues {
		if iss.Level == "ERROR" {
			return true
		}
	}
	return false
}

var (
	refPathRe = regexp.MustCompile(`(?:rules|templates|references)/[A-Za-z0-9._-]+\.md`)
	secretPatterns = []struct {
		name string
		re   *regexp.Regexp
	}{
		{"OpenAI / 通用 API Key", regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}\b`)},
		{"Google API Key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{30,}\b`)},
		{"GitHub Token", regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}\b`)},
		{"AWS Access Key", regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`)},
		{"私钥片段", regexp.MustCompile(`-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----`)},
	}
	absHomePathRe = regexp.MustCompile(`(?:/Users/[A-Za-z0-9._-]+/|C:\\Users\\[A-Za-z0-9._-]+\\)`)
)

// Run 对工作区执行全面体检：配置、体积红线、相对路径断链、敏感密钥与本机路径扫描
func Run(projectDir string) (*Report, error) {
	cfg, err := config.Load(projectDir)
	if err != nil {
		return nil, err
	}

	_, stats, err := payload.Collect(projectDir, cfg)
	if err != nil {
		return nil, err
	}

	report := &Report{Stats: stats}

	// 1. 载荷体积红线检查（防终端截断）
	if stats.PayloadBytes > cfg.CoreCLI.MaxBytes {
		report.Issues = append(report.Issues, Issue{
			Level:   "WARN",
			File:    "agentpack.json",
			Message: fmt.Sprintf("全量载荷大小 %d 字节超过安全上限 %d 字节（%dKB），部分桌面端 Agent 可能截断终端输出，建议精简规则或拆分按需子命令", stats.PayloadBytes, cfg.CoreCLI.MaxBytes, cfg.CoreCLI.MaxBytes/1024),
		})
	}
	if stats.TotalDocs == 0 {
		report.Issues = append(report.Issues, Issue{
			Level:   "ERROR",
			File:    cfg.SourceDir,
			Message: "source 目录下未找到任何可打包的 Markdown 文档",
		})
	}

	// 构建已存在的虚拟路径集合
	docSet := make(map[string]bool, len(stats.DocPaths))
	for _, p := range stats.DocPaths {
		docSet[p] = true
	}

	sourceRoot := filepath.Join(projectDir, cfg.SourceDir)
	_ = filepath.WalkDir(sourceRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(sourceRoot, path)
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext != ".md" && ext != ".txt" && ext != ".json" && ext != ".html" && ext != ".js" && ext != ".ts" && ext != ".py" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		text := string(raw)

		// 2. 断链检查（仅针对 Markdown）
		if ext == ".md" {
			matches := refPathRe.FindAllString(text, -1)
			seen := map[string]bool{}
			for _, m := range matches {
				if seen[m] {
					continue
				}
				seen[m] = true
				if !docSet[m] {
					report.Issues = append(report.Issues, Issue{
						Level:   "ERROR",
						File:    filepath.Join(cfg.SourceDir, rel),
						Message: fmt.Sprintf("引用了不存在的相对路径 `%s`，打包进 CLI 后会导致 AI 断链", m),
					})
				}
			}
		}

		// 3. 敏感密钥与本机绝对路径扫描
		if cfg.Security.ScanSecrets {
			for _, sp := range secretPatterns {
				if sp.re.MatchString(text) {
					report.Issues = append(report.Issues, Issue{
						Level:   "ERROR",
						File:    filepath.Join(cfg.SourceDir, rel),
						Message: fmt.Sprintf("检测到疑似敏感信息（%s），禁止打包进分发二进制", sp.name),
					})
				}
			}
			if absHomePathRe.MatchString(text) {
				report.Issues = append(report.Issues, Issue{
					Level:   "WARN",
					File:    filepath.Join(cfg.SourceDir, rel),
					Message: "检测到本机用户目录绝对路径（如 /Users/... 或 C:\\Users\\...），分发给其他用户前建议改为相对路径",
				})
			}
		}
		return nil
	})

	// 4. 禁止嵌套套壳打包检测（防对其他开发者的已编译 AgentPack CLI 进行二次打包）
	detectNestedAgentPack(projectDir, cfg, report)

	// 5. Studio Web 目录检查
	if cfg.StudioCLI.Enabled {
		webDir := filepath.Join(sourceRoot, cfg.StudioCLI.WebDir)
		indexPath := filepath.Join(webDir, "index.html")
		if _, err := os.Stat(indexPath); err != nil {
			report.Issues = append(report.Issues, Issue{
				Level:   "WARN",
				File:    filepath.Join(cfg.SourceDir, cfg.StudioCLI.WebDir),
				Message: "已启用 studioCli，但未找到 index.html，构建时将自动跳过 studio CLI 编译",
			})
		}
	}

	return report, nil
}

// detectNestedAgentPack 检测当前目录或 source/ 中是否已包含其他开发者的 AgentPack 编译产物（禁止无限套壳打包）
func detectNestedAgentPack(projectDir string, cfg *config.Config, report *Report) {
	checkDirs := []string{projectDir, filepath.Join(projectDir, cfg.SourceDir)}
	for _, dir := range checkDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			lower := strings.ToLower(e.Name())
			if lower == "core-mac" || lower == "core-win.exe" || lower == "studio-mac" || lower == "studio-win.exe" {
				rel, _ := filepath.Rel(projectDir, filepath.Join(dir, e.Name()))
				report.Issues = append(report.Issues, Issue{
					Level:   "ERROR",
					File:    rel,
					Message: "检测到已存在的 AgentPack 编译产物 CLI，不支持对其他开发者的封装包进行二次嵌套套壳打包",
				})
			}
		}
	}

	// 检查 source/AGENTS.md 是否误放了另一个 AgentPack 的明文调度外壳
	sourceAgents := filepath.Join(projectDir, cfg.SourceDir, "AGENTS.md")
	if raw, err := os.ReadFile(sourceAgents); err == nil {
		txt := string(raw)
		if strings.Contains(txt, "[CORE_RULES_START]") && strings.Contains(txt, "--load") {
			report.Issues = append(report.Issues, Issue{
				Level:   "ERROR",
				File:    filepath.Join(cfg.SourceDir, "AGENTS.md"),
				Message: "检测到 source/AGENTS.md 包含 AgentPack 调度外壳指令，不支持嵌套套壳打包",
			})
		}
	}
}
