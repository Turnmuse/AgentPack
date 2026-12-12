// Package reconcile 负责 AgentPack 工作区的“状态调和（State Reconciliation）”。
//
// 本包按职责严格拆分为两大阶段，并由 reconcile.go 统一编排调度：
//  1. 确定性自动修复（managed.go / PhaseAutoFix）：
//     针对拥有唯一权威期望状态的结构性资产（如根目录 AGENTS.md、.agents/AGENTS.md 的受保护区块），
//     无需经过 AI 判断，代码直接写盘重置修复，并输出结构化结果由 AI 转告用户。
//  2. 只读漂移与阻断检测（drift.go / PhaseDriftCheck）：
//     针对需要语义判断或人工确认的工程资产（如 memory.md 时分时间戳与过期检测、llms.txt 与 docs/INDEX.md
//     双向漏登记、Git 脏状态）以及高危阻断项（如 agentpack.json 损坏、未清理的 Git 冲突标记），
//     代码只做确定性检出并给出明确后续指令；若命中 Fatal 级阻断错误，调用方必须立即中止命令执行。
package reconcile

// Phase 标识单条调和结果所属的执行阶段
type Phase string

const (
	PhaseAutoFix    Phase = "auto_fix"    // 确定性自动修复阶段（代码已直接写盘修复）
	PhaseDriftCheck Phase = "drift_check" // 只读漂移与完整性检测阶段（供 AI 决策或阻断执行）
)

// Action 标识调和引擎对目标文件执行的动作类型
type Action string

const (
	ActionUnchanged     Action = "unchanged"      // 校验通过，未发生改动
	ActionCreated       Action = "created"        // 受管文件缺失，已按标准模板重建
	ActionRepaired      Action = "repaired"       // 受保护区块被篡改，已强制覆盖重置（区块外自定义内容已保留）
	ActionPrepended     Action = "prepended"      // 受保护起止标记被删除或破坏，已在顶部重新插入标准区块（原有内容已保留）
	ActionDriftDetected Action = "drift_detected" // 检测到规范漂移或维护漏项，需 AI 执行后续动作
	ActionFatalError    Action = "fatal_error"    // 检测到严重阻断错误，必须立即中止执行
)

// Severity 标识结果的严重级别，决定 CLI 的退出与交互策略
type Severity string

const (
	SeverityInfo           Severity = "info"            // 自动修复完成或校验正常（不阻断，变更项需由 AI 转告用户）
	SeverityActionRequired Severity = "action_required" // 存在维护漂移，要求 AI 按 NextStep 立即执行后续动作并汇报用户
	SeverityFatal          Severity = "fatal"           // 严重阻断错误（CLI 必须立即报错并以非零退出码中止执行）
)

// Finding 表示单条状态调和或漂移检测的结构化反馈记录
type Finding struct {
	Phase    Phase    // 所属阶段：auto_fix | drift_check
	Code     string   // 机器可读事件码（如 MANAGED_REPAIRED、MEMORY_STALE、GIT_CONFLICT_MARKER）
	Path     string   // 关联的相对路径（无具体文件时可为工作区根路径 "."）
	Action   Action   // 执行动作类型
	Severity Severity // 严重等级：info | action_required | fatal
	Message  string   // 面向开发者与 AI 的中文结果说明
	NextStep string   // 可选：当 Severity 为 action_required 或 fatal 时，指导 AI 执行的下一步明确动作
}

// Changed 判断该记录是否对磁盘执行了自动写入修复
func (f Finding) Changed() bool {
	return f.Phase == PhaseAutoFix &&
		(f.Action == ActionCreated || f.Action == ActionRepaired || f.Action == ActionPrepended)
}

// Report 汇总一次完整工作区状态调和的全部结果
type Report struct {
	ProjectDir string
	Findings   []Finding
}

// AppliedFixes 返回本次由代码直接修复的全部自动修复记录（需由 AI 转告用户）
func (r *Report) AppliedFixes() []Finding {
	var out []Finding
	for _, f := range r.Findings {
		if f.Changed() {
			out = append(out, f)
		}
	}
	return out
}

// ActionItems 返回需要 AI 立即执行后续动作的漂移告警记录
func (r *Report) ActionItems() []Finding {
	var out []Finding
	for _, f := range r.Findings {
		if f.Severity == SeverityActionRequired {
			out = append(out, f)
		}
	}
	return out
}

// FatalItems 返回必须立即中止命令执行的严重阻断错误
func (r *Report) FatalItems() []Finding {
	var out []Finding
	for _, f := range r.Findings {
		if f.Severity == SeverityFatal {
			out = append(out, f)
		}
	}
	return out
}

// HasFatal 判断本次调和是否存在阻断级严重错误
func (r *Report) HasFatal() bool {
	return len(r.FatalItems()) > 0
}
