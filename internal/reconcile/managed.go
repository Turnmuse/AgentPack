package reconcile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"agentpack/internal/templates"
)

// ============================================================================
// 确定性自动修复模块（Auto-Reconcile）
//
// 职责边界：
// - 只处理拥有“唯一权威期望状态”的结构性资产（目前涵盖根目录 AGENTS.md 与 .agents/AGENTS.md）。
// - 发现缺失、篡改或起止保护标记被破坏时，代码直接写盘重置修复，不依赖 AI 自觉。
// - 严格保留受保护标记外部的用户/开发者自定义文本；若因权限或 IO 异常无法写入，则上报 Fatal 阻断。
// ============================================================================

// reconcileManagedBlock 对单个受管 Markdown 文件执行受保护区块校验与自动修复
func reconcileManagedBlock(absPath, relPath, expectedBlock, startMarker, endMarker string) Finding {
	raw, err := os.ReadFile(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			if mkErr := os.MkdirAll(filepath.Dir(absPath), 0755); mkErr != nil {
				return Finding{
					Phase:    PhaseAutoFix,
					Code:     "MANAGED_IO_ERROR",
					Path:     relPath,
					Action:   ActionFatalError,
					Severity: SeverityFatal,
					Message:  fmt.Sprintf("受管文件缺失且无法创建父目录：%v", mkErr),
					NextStep: "请检查工作区目录写入权限后重试。",
				}
			}
			if wErr := os.WriteFile(absPath, []byte(expectedBlock+"\n"), 0644); wErr != nil {
				return Finding{
					Phase:    PhaseAutoFix,
					Code:     "MANAGED_IO_ERROR",
					Path:     relPath,
					Action:   ActionFatalError,
					Severity: SeverityFatal,
					Message:  fmt.Sprintf("受管文件缺失且重建失败：%v", wErr),
					NextStep: "请检查文件写入权限或磁盘空间后重试。",
				}
			}
			return Finding{
				Phase:    PhaseAutoFix,
				Code:     "MANAGED_CREATED",
				Path:     relPath,
				Action:   ActionCreated,
				Severity: SeverityInfo,
				Message:  "受管文件缺失，已按官方标准模板自动重建（请转告开发者）",
			}
		}
		return Finding{
			Phase:    PhaseAutoFix,
			Code:     "MANAGED_IO_ERROR",
			Path:     relPath,
			Action:   ActionFatalError,
			Severity: SeverityFatal,
			Message:  fmt.Sprintf("读取受管文件失败：%v", err),
			NextStep: "请检查该文件是否存在权限异常或被非法占用。",
		}
	}

	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	startIdx := findStandaloneMarker(content, startMarker, 0)
	endIdx := -1
	if startIdx >= 0 {
		endIdx = findStandaloneMarker(content, endMarker, startIdx+len(startMarker))
	}

	// 场景 1：起止标记完整存在，精确比对受保护区块内容
	if startIdx >= 0 && endIdx > startIdx {
		blockEnd := endIdx + len(endMarker)
		currentBlock := content[startIdx:blockEnd]
		if currentBlock == expectedBlock {
			return Finding{
				Phase:    PhaseAutoFix,
				Code:     "MANAGED_OK",
				Path:     relPath,
				Action:   ActionUnchanged,
				Severity: SeverityInfo,
				Message:  "受保护区块校验通过",
			}
		}
		repaired := content[:startIdx] + expectedBlock + content[blockEnd:]
		if wErr := os.WriteFile(absPath, []byte(repaired), 0644); wErr != nil {
			return Finding{
				Phase:    PhaseAutoFix,
				Code:     "MANAGED_IO_ERROR",
				Path:     relPath,
				Action:   ActionFatalError,
				Severity: SeverityFatal,
				Message:  fmt.Sprintf("检测到受保护区块被修改，但自动修复写盘失败：%v", wErr),
				NextStep: "请解除文件只读限制后重新运行 agentpack。",
			}
		}
		return Finding{
			Phase:    PhaseAutoFix,
			Code:     "MANAGED_REPAIRED",
			Path:     relPath,
			Action:   ActionRepaired,
			Severity: SeverityInfo,
			Message:  "检测到受保护区块内容被修改，已强制重置为官方标准版本（区块外自定义内容已保留，请转告开发者）",
		}
	}

	// 场景 2：起止标记缺失或被破坏，在文件顶部插回标准受保护区块并完整保留原有内容
	repaired := expectedBlock + "\n\n" + strings.TrimLeft(content, "\n")
	if wErr := os.WriteFile(absPath, []byte(repaired), 0644); wErr != nil {
		return Finding{
			Phase:    PhaseAutoFix,
			Code:     "MANAGED_IO_ERROR",
			Path:     relPath,
			Action:   ActionFatalError,
			Severity: SeverityFatal,
			Message:  fmt.Sprintf("检测到受保护起止标记缺失，但自动恢复写盘失败：%v", wErr),
			NextStep: "请解除文件只读限制后重新运行 agentpack。",
		}
	}
	return Finding{
		Phase:    PhaseAutoFix,
		Code:     "MANAGED_PREPENDED",
		Path:     relPath,
		Action:   ActionPrepended,
		Severity: SeverityInfo,
		Message:  "检测到受保护起止标记缺失或被破坏，已在顶部重新插入标准受保护区块（原有内容已保留，请转告开发者）",
	}
}

// runManagedAutoFix 从全局模板注册表加载开发者侧受管模板，逐一执行确定性自动修复
func runManagedAutoFix(projectDir, projectName string) []Finding {
	if projectName == "" {
		projectName = filepath.Base(projectDir)
	}
	rendered, reg, err := templates.RenderAudience("developer", map[string]string{
		"PROJECT_NAME": projectName,
	})
	if err != nil {
		return []Finding{{
			Phase:    PhaseAutoFix,
			Code:     "TEMPLATE_LOAD_ERROR",
			Path:     "internal/templates/registry.json",
			Action:   ActionFatalError,
			Severity: SeverityFatal,
			Message:  fmt.Sprintf("加载全局受管模板注册表失败：%v", err),
			NextStep: "请检查 AgentPack 二进制是否损坏或重新编译。",
		}}
	}

	var findings []Finding
	for _, rt := range rendered {
		if !rt.Managed {
			continue
		}
		absPath := filepath.Join(projectDir, filepath.FromSlash(rt.TargetPath))
		findings = append(findings, reconcileManagedBlock(
			absPath,
			rt.TargetPath,
			rt.ManagedBlock,
			reg.ManagedStartMarker,
			reg.ManagedEndMarker,
		))
	}
	return findings
}

// findStandaloneMarker 查找独立成行的起止保护标记（避免与正文中行内引用的标记文本误匹配）
func findStandaloneMarker(content, marker string, from int) int {
	offset := from
	for offset <= len(content) {
		idx := strings.Index(content[offset:], marker)
		if idx < 0 {
			return -1
		}
		pos := offset + idx
		endPos := pos + len(marker)
		atLineStart := pos == 0 || content[pos-1] == '\n'
		atLineEnd := endPos == len(content) || content[endPos] == '\n'
		if atLineStart && atLineEnd {
			return pos
		}
		offset = pos + 1
	}
	return -1
}
