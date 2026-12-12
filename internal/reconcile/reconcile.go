package reconcile

import (
	"os"
	"path/filepath"
)

// ============================================================================
// 状态调和统一编排入口（Reconcile Orchestrator）
//
// 职责：
// - 作为整个 internal/reconcile 包的唯一对外协调入口，统一串联：
//     Phase 1 -> managed.go（确定性自动修复，直接写盘并产出变更日志）
//     Phase 2 -> drift.go  （只读完整性与漂移检测，产出阻断错误或 AI 行动指令）
// - 所有外部调用方（cmd/agentpack、internal/scaffold 等）只对接本文件，不直接耦合子模块细节。
// ============================================================================

// IsDeveloperWorkspace 判断目标目录是否为已初始化的 AgentPack 开发者工作区（存在 agentpack.json）
func IsDeveloperWorkspace(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "agentpack.json"))
	return err == nil && !info.IsDir()
}

// RunDeveloperWorkspace 对开发者工作区执行完整的两阶段状态调和：
//  1. 先执行确定性自动修复（重置被篡改/缺失的受管 AGENTS.md 区块）；
//  2. 再执行只读阻断与漂移检测（配置完整性、Git 冲突标记、memory.md 时分时间戳与过期、
//     llms.txt 与 docs/INDEX.md 双向漏登记、Git 脏工作区）。
//
// 调用方在拿到 *Report 后应：
//   - 若 rep.HasFatal() 为 true，立即打印阻断错误并以非零退出码中止后续命令；
//   - 将 rep.AppliedFixes() 输出给 AI，由 AI 转告开发者代码自动修复了哪些内容；
//   - 将 rep.ActionItems() 输出给 AI，督促 AI 立刻执行 NextStep 并汇报开发者。
func RunDeveloperWorkspace(projectDir, projectName string) *Report {
	rep := &Report{ProjectDir: projectDir}
	rep.Findings = append(rep.Findings, runManagedAutoFix(projectDir, projectName)...)
	rep.Findings = append(rep.Findings, runDriftChecks(projectDir)...)
	return rep
}

// ReconcileManagedOnly 仅执行 Phase 1 确定性受管文件落地/修复（专供 agentpack init 新建工作区阶段使用，
// 避免在骨架尚未生成完毕前误报 memory.md / llms.txt 漂移）
func ReconcileManagedOnly(projectDir, projectName string) *Report {
	rep := &Report{ProjectDir: projectDir}
	rep.Findings = append(rep.Findings, runManagedAutoFix(projectDir, projectName)...)
	return rep
}
