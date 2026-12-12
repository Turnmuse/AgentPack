package docs

import (
	_ "embed"
	"regexp"
	"strings"

	"agentpack/internal/templates"
)

//go:embed guides/AgentPack-API参考手册.md
var fullReferenceManual string

var fmUpdatedRe = regexp.MustCompile(`(?m)^updated:\s*(.+?)\s*$`)

func extractSourceUpdated(md string) string {
	s := strings.ReplaceAll(md, "\r\n", "\n")
	if strings.HasPrefix(s, "---\n") {
		if idx := strings.Index(s[4:], "\n---\n"); idx >= 0 {
			fm := s[4 : 4+idx]
			if m := fmUpdatedRe.FindStringSubmatch(fm); len(m) >= 2 {
				val := strings.Trim(strings.TrimSpace(m[1]), `"'`)
				if val != "" {
					return val
				}
			}
		}
	}
	return "2026-12-12 21:30"
}

func stripFrontmatter(md string) string {
	s := strings.ReplaceAll(md, "\r\n", "\n")
	if strings.HasPrefix(s, "---\n") {
		if idx := strings.Index(s[4:], "\n---\n"); idx >= 0 {
			return strings.TrimSpace(s[4+idx+5:])
		}
	}
	return strings.TrimSpace(s)
}

func extractSection(body, startHeading, nextHeading string) string {
	startIdx := strings.Index(body, startHeading)
	if startIdx < 0 {
		return ""
	}
	rest := body[startIdx:]
	if nextHeading != "" {
		if endIdx := strings.Index(rest, nextHeading); endIdx >= 0 {
			rest = rest[:endIdx]
		}
	}
	return strings.TrimRight(strings.TrimSpace(rest), "\n- ")
}

// DeveloperManual 返回面向业务包开发者的精干参考手册（动态同步源手册 updated 时间戳）
func DeveloperManual() string {
	updated := extractSourceUpdated(fullReferenceManual)
	body := stripFrontmatter(fullReferenceManual)

	secDevCLI := extractSection(body, "## 2. ", "\n## 3. ")
	secCoreCmds := extractSection(body, "### 3.2 ", "\n### 3.3 ")
	secPlugin := extractSection(body, "## 4. ", "\n## 5. ")

	var sb strings.Builder
	sb.WriteString("---\n" +
		"title: AgentPack Developer Manual\n" +
		"applies_to: [\"agentpack.json\", \"source/**/*\", \"CLI usage\"]\n" +
		"priority: reference\n" +
		"updated: " + updated + "\n" +
		"---\n\n" +
		"# AgentPack Developer Manual\n\n" +
		"> 本手册提供开发者侧命令、配置 Schema、成品验收命令与插件规范查表（框架介绍与官方仓库见 `.agents/AGENTS.md`）。\n\n")
	if secDevCLI != "" {
		sb.WriteString(secDevCLI + "\n\n")
	}
	if secCoreCmds != "" {
		sb.WriteString("## 成品验收常用 `core` CLI 命令速查\n\n")
		if nl := strings.Index(secCoreCmds, "\n"); nl >= 0 {
			sb.WriteString(strings.TrimSpace(secCoreCmds[nl+1:]) + "\n\n")
		} else {
			sb.WriteString(secCoreCmds + "\n\n")
		}
	}
	if secPlugin != "" {
		sb.WriteString(secPlugin + "\n")
	}
	return sb.String()
}

// EndUserManual 从全局模板索引（internal/templates/release/user-manual.md）渲染最终用户全英文运行时参考手册
func EndUserManual() string {
	updated := extractSourceUpdated(fullReferenceManual)
	rt, _, err := templates.RenderByID("user-manual", map[string]string{
		"UPDATED": updated,
	})
	if err != nil {
		return ""
	}
	return rt.ManagedBlock + "\n"
}
