package plugin

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"agentpack/internal/templates"
	"agentpack/plugins"
)

var mdRelLinkRe = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)

// Registry 由 AgentPack 核心团队统一维护，决定哪些插件默认用于开发者 init 与最终用户内置
type Registry struct {
	DefaultDeveloperPlugins []string `json:"defaultDeveloperPlugins"`
	DefaultEndUserPlugins   []string `json:"defaultEndUserPlugins"`
}

// Manifest 描述单个插件的元数据、受众与两端忽略名单（全部配置收敛在 plugin.json 中）
type Manifest struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Version    string   `json:"version"`
	Summary    string   `json:"summary"`
	Audience   string   `json:"audience"` // developer | end-user | both
	DevIgnore  []string `json:"devIgnore,omitempty"`
	UserIgnore []string `json:"userIgnore,omitempty"`
}

// TemplateFile 表示插件内待复制或嵌入的单个模板文件（仅供程序实例化，不注入 AI 上下文）
type TemplateFile struct {
	RelPath string // 相对目标工作区根目录的 POSIX 路径
	Content []byte
}

// RuleDoc 表示插件内可供 AI 按需拉取的单份规范文档
type RuleDoc struct {
	PluginID string
	Topic    string // 如 "SKILL"、"existing-project-audit"、"dev-only"
	RelPath  string // 相对 rules/ 的路径
	Content  []byte
}

// CheckIssue 表示插件规范校验结果
type CheckIssue struct {
	Level   string // ERROR | WARN
	Plugin  string
	Path    string
	Message string
}

// IsReservedPath 判断相对路径是否命中 AgentPack 框架保留路径（插件严禁触碰）
func IsReservedPath(relPath string) bool {
	norm := path.Clean(strings.TrimPrefix(filepath.ToSlash(relPath), "/"))
	lower := strings.ToLower(norm)
	if lower == "agents.md" || lower == "claude.md" || lower == ".agents/agents.md" ||
		lower == ".agents/workspace.json" || lower == ".agents/docs/agentpack-manual.md" || lower == "agentpack.json" {
		return true
	}
	if lower == ".agents/bin" || strings.HasPrefix(lower, ".agents/bin/") ||
		lower == ".agents/cache" || strings.HasPrefix(lower, ".agents/cache/") ||
		lower == ".agents/logs" || strings.HasPrefix(lower, ".agents/logs/") ||
		lower == ".agentpack" || strings.HasPrefix(lower, ".agentpack/") {
		return true
	}
	base := path.Base(lower)
	if !strings.Contains(lower, "/") && (strings.HasPrefix(base, "core-") || strings.HasPrefix(base, "studio-")) {
		return true
	}
	return false
}

// LoadRegistry 读取 AgentPack 官方默认插件清单
func LoadRegistry() (*Registry, error) {
	raw, err := fs.ReadFile(plugins.FS, "registry.json")
	if err != nil {
		return nil, fmt.Errorf("读取插件注册表 registry.json 失败: %w", err)
	}
	var reg Registry
	if err := json.Unmarshal(raw, &reg); err != nil {
		return nil, fmt.Errorf("解析 registry.json 失败: %w", err)
	}
	return &reg, nil
}

// List 列出所有内置插件；audienceFilter 为空则返回全部，否则按 "developer" 或 "end-user" 过滤
func List(audienceFilter string) ([]Manifest, error) {
	entries, err := fs.ReadDir(plugins.FS, ".")
	if err != nil {
		return nil, err
	}
	var result []Manifest
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		m, err := Get(e.Name())
		if err != nil {
			continue
		}
		if audienceFilter != "" && !matchesAudience(m.Audience, audienceFilter) {
			continue
		}
		result = append(result, *m)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

// Get 读取指定插件的 plugin.json
func Get(id string) (*Manifest, error) {
	manifestPath := path.Join(id, "plugin.json")
	raw, err := fs.ReadFile(plugins.FS, manifestPath)
	if err != nil {
		return nil, fmt.Errorf("未找到插件 %q: %w", id, err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("解析插件 %q 的 plugin.json 失败: %w", id, err)
	}
	if m.ID == "" {
		m.ID = id
	}
	return &m, nil
}

// ValidateAll 对所有内置插件与 registry.json 执行硬性规范检查（拦截保留路径冲突、非法清单与相对路径断链）
func ValidateAll() []CheckIssue {
	var issues []CheckIssue

	reg, err := LoadRegistry()
	if err != nil {
		issues = append(issues, CheckIssue{Level: "ERROR", Plugin: "registry.json", Path: "plugins/registry.json", Message: err.Error()})
		return issues
	}

	entries, err := fs.ReadDir(plugins.FS, ".")
	if err != nil {
		issues = append(issues, CheckIssue{Level: "ERROR", Plugin: "*", Path: "plugins/", Message: err.Error()})
		return issues
	}

	validIDs := map[string]Manifest{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		id := e.Name()
		m, err := Get(id)
		if err != nil {
			issues = append(issues, CheckIssue{Level: "ERROR", Plugin: id, Path: path.Join(id, "plugin.json"), Message: err.Error()})
			continue
		}
		aud := strings.ToLower(strings.TrimSpace(m.Audience))
		if aud != "developer" && aud != "end-user" && aud != "both" {
			issues = append(issues, CheckIssue{
				Level:   "ERROR",
				Plugin:  id,
				Path:    path.Join(id, "plugin.json"),
				Message: fmt.Sprintf("audience %q 非法，仅支持 developer / end-user / both", m.Audience),
			})
		}
		if strings.TrimSpace(m.Summary) == "" {
			issues = append(issues, CheckIssue{
				Level:   "WARN",
				Plugin:  id,
				Path:    path.Join(id, "plugin.json"),
				Message: "缺少 summary 一句话简介",
			})
		}
		validIDs[id] = *m

		// 强拦截 1：插件 templates/ 下严禁包含 AgentPack 框架保留路径
		tplRoot := path.Join(id, "templates")
		if _, statErr := fs.Stat(plugins.FS, tplRoot); statErr == nil {
			_ = fs.WalkDir(plugins.FS, tplRoot, func(p string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil || d.IsDir() {
					return nil
				}
				tplRel := strings.TrimPrefix(p, tplRoot+"/")
				if IsReservedPath(tplRel) {
					issues = append(issues, CheckIssue{
						Level:   "ERROR",
						Plugin:  id,
						Path:    p,
						Message: fmt.Sprintf("插件模板禁止包含框架保留路径 %q（AGENTS.md / agentpack.json / core-* / studio-* / .agentpack/ 归 AgentPack 统一管理）", tplRel),
					})
				}
				return nil
			})
		}

		// 强拦截 2：扫描插件 rules/**/*.md 中的所有相对路径 Markdown 链接，目标文件不存在则阻断编译
		rulesRoot := path.Join(id, "rules")
		if _, statErr := fs.Stat(plugins.FS, rulesRoot); statErr == nil {
			_ = fs.WalkDir(plugins.FS, rulesRoot, func(p string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
					return nil
				}
				raw, readErr := fs.ReadFile(plugins.FS, p)
				if readErr != nil {
					return nil
				}
				baseDir := path.Dir(p)
				for _, match := range mdRelLinkRe.FindAllStringSubmatch(string(raw), -1) {
					target := strings.TrimSpace(match[2])
					if target == "" || strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") {
						continue
					}
					if hashIdx := strings.Index(target, "#"); hashIdx >= 0 {
						target = target[:hashIdx]
					}
					if target == "" {
						continue
					}
					resolved := path.Clean(path.Join(baseDir, target))
					if !strings.HasPrefix(resolved, rulesRoot+"/") {
						issues = append(issues, CheckIssue{
							Level:   "ERROR",
							Plugin:  id,
							Path:    p,
							Message: fmt.Sprintf("规范文档包含越界或不可达的相对路径链接 %q（插件规则仅允许引用同插件 rules/ 内存在的 .md 文件）", match[2]),
						})
						continue
					}
					if _, targetErr := fs.Stat(plugins.FS, resolved); targetErr != nil {
						issues = append(issues, CheckIssue{
							Level:   "ERROR",
							Plugin:  id,
							Path:    p,
							Message: fmt.Sprintf("规范文档引用了不存在的相对路径 %q（解析结果: %s）", match[2], resolved),
						})
					}
				}
				return nil
			})
		}
	}

	for _, id := range reg.DefaultDeveloperPlugins {
		if m, ok := validIDs[id]; !ok {
			issues = append(issues, CheckIssue{Level: "ERROR", Plugin: id, Path: "registry.json", Message: "defaultDeveloperPlugins 引用了不存在的插件"})
		} else if !matchesAudience(m.Audience, "developer") {
			issues = append(issues, CheckIssue{Level: "ERROR", Plugin: id, Path: "registry.json", Message: "插件 audience 不支持 developer，不能加入 defaultDeveloperPlugins"})
		}
	}
	for _, id := range reg.DefaultEndUserPlugins {
		if m, ok := validIDs[id]; !ok {
			issues = append(issues, CheckIssue{Level: "ERROR", Plugin: id, Path: "registry.json", Message: "defaultEndUserPlugins 引用了不存在的插件"})
		} else if !matchesAudience(m.Audience, "end-user") {
			issues = append(issues, CheckIssue{Level: "ERROR", Plugin: id, Path: "registry.json", Message: "插件 audience 不支持 end-user，不能加入 defaultEndUserPlugins"})
		}
	}

	return issues
}

func matchesAudience(audience, target string) bool {
	a := strings.ToLower(strings.TrimSpace(audience))
	t := strings.ToLower(strings.TrimSpace(target))
	if a == "both" {
		return true
	}
	return a == t
}

func isIgnoredForUser(pluginRelPath string, ignoreList []string) bool {
	norm := path.Clean(strings.TrimPrefix(pluginRelPath, "/"))
	for _, rule := range ignoreList {
		r := strings.TrimSpace(rule)
		if r == "" || strings.HasPrefix(r, "#") {
			continue
		}
		if strings.HasSuffix(r, "/") {
			prefix := strings.TrimSuffix(r, "/")
			if norm == prefix || strings.HasPrefix(norm, prefix+"/") {
				return true
			}
		} else if norm == path.Clean(r) {
			return true
		}
	}
	return false
}

func renderVars(raw []byte, vars map[string]string) []byte {
	if len(vars) == 0 {
		return raw
	}
	s := string(raw)
	for k, v := range vars {
		s = strings.ReplaceAll(s, "{{"+k+"}}", v)
	}
	return []byte(s)
}

// CollectTemplates 收集插件 templates/ 下的模板文件（自动跳过框架保留路径；forEndUser=true 时按 userIgnore 裁剪）
func CollectTemplates(id string, forEndUser bool, vars map[string]string) ([]TemplateFile, error) {
	m, err := Get(id)
	if err != nil {
		return nil, err
	}
	if forEndUser && !matchesAudience(m.Audience, "end-user") {
		return nil, nil
	}
	if !forEndUser && !matchesAudience(m.Audience, "developer") {
		return nil, nil
	}

	tplRoot := path.Join(id, "templates")
	if _, err := fs.Stat(plugins.FS, tplRoot); err != nil {
		return nil, nil
	}

	var files []TemplateFile
	err = fs.WalkDir(plugins.FS, tplRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		pluginRel := strings.TrimPrefix(p, id+"/")
		if forEndUser && isIgnoredForUser(pluginRel, m.UserIgnore) {
			return nil
		}
		if !forEndUser && isIgnoredForUser(pluginRel, m.DevIgnore) {
			return nil
		}
		tplRel := strings.TrimPrefix(p, tplRoot+"/")
		if IsReservedPath(tplRel) {
			return nil
		}
		raw, err := fs.ReadFile(plugins.FS, p)
		if err != nil {
			return err
		}
		files = append(files, TemplateFile{
			RelPath: tplRel,
			Content: renderVars(raw, vars),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].RelPath < files[j].RelPath })
	return files, nil
}

// ApplyTemplates 将插件模板复制到目标目录（硬拦截保留路径，默认非破坏性跳过已有文件）
func ApplyTemplates(id, targetDir string, forEndUser bool, vars map[string]string, force bool) (created []string, skipped []string, err error) {
	files, err := CollectTemplates(id, forEndUser, vars)
	if err != nil {
		return nil, nil, err
	}
	for _, f := range files {
		if IsReservedPath(f.RelPath) {
			continue
		}
		dest := filepath.Join(targetDir, filepath.FromSlash(f.RelPath))
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return created, skipped, err
		}
		if filepath.Base(dest) == ".keep" {
			continue
		}
		if !force {
			if _, statErr := os.Stat(dest); statErr == nil {
				skipped = append(skipped, f.RelPath)
				continue
			}
		}
		if err := os.WriteFile(dest, f.Content, 0644); err != nil {
			return created, skipped, err
		}
		created = append(created, f.RelPath)
	}
	return created, skipped, nil
}

// CollectRules 递归收集插件 rules/ 下全部 Markdown 规范（自动重写内部互链为按需加载命令）
func CollectRules(id string, forEndUser bool, vars map[string]string) ([]RuleDoc, error) {
	m, err := Get(id)
	if err != nil {
		return nil, err
	}
	if forEndUser && !matchesAudience(m.Audience, "end-user") {
		return nil, nil
	}
	if !forEndUser && !matchesAudience(m.Audience, "developer") {
		return nil, nil
	}

	rulesRoot := path.Join(id, "rules")
	if _, err := fs.Stat(plugins.FS, rulesRoot); err != nil {
		return nil, nil
	}

	var docs []RuleDoc
	err = fs.WalkDir(plugins.FS, rulesRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			return nil
		}
		pluginRel := strings.TrimPrefix(p, id+"/")
		if forEndUser && isIgnoredForUser(pluginRel, m.UserIgnore) {
			return nil
		}
		if !forEndUser && isIgnoredForUser(pluginRel, m.DevIgnore) {
			return nil
		}
		rel := strings.TrimPrefix(p, rulesRoot+"/")
		topic := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
		raw, err := fs.ReadFile(plugins.FS, p)
		if err != nil {
			return err
		}
		buildKey := ""
		if vars != nil {
			buildKey = vars["BUILD_KEY"]
		}
		rendered := renderVars(raw, vars)
		rewritten := prependHostGuard(rewriteRuleLinks(string(rendered), id, path.Dir(p), rulesRoot, forEndUser, buildKey), forEndUser)
		docs = append(docs, RuleDoc{
			PluginID: id,
			Topic:    topic,
			RelPath:  rel,
			Content:  []byte(rewritten),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(docs, func(i, j int) bool {
		if docs[i].Topic == "SKILL" && docs[j].Topic != "SKILL" {
			return true
		}
		if docs[j].Topic == "SKILL" && docs[i].Topic != "SKILL" {
			return false
		}
		return docs[i].RelPath < docs[j].RelPath
	})
	return docs, nil
}

// ReadRuleTopic 按需读取指定插件的某份规范（topic 为空则返回主入口 SKILL.md 并附上可用主题列表）
func ReadRuleTopic(id, topic string, forEndUser bool, vars map[string]string) (string, error) {
	docs, err := CollectRules(id, forEndUser, vars)
	if err != nil {
		return "", err
	}
	if len(docs) == 0 {
		return "", nil
	}

	want := strings.TrimSpace(topic)
	want = strings.TrimPrefix(want, "references/")
	want = strings.TrimSuffix(want, ".md")

	if want == "" {
		primary := docs[0]
		var others []string
		for _, d := range docs {
			if d.Topic != primary.Topic {
				others = append(others, d.Topic)
			}
		}
		out := strings.TrimSpace(string(primary.Content))
		if len(others) > 0 {
			out += "\n\n---\n可按需加载的子规范主题：" + strings.Join(others, " | ") + "\n"
		}
		return out, nil
	}

	for _, d := range docs {
		if strings.EqualFold(d.Topic, want) || strings.EqualFold(strings.TrimSuffix(d.RelPath, ".md"), want) {
			return strings.TrimSpace(string(d.Content)), nil
		}
	}

	var avail []string
	for _, d := range docs {
		avail = append(avail, d.Topic)
	}
	return "", fmt.Errorf("插件 %q 中未找到主题 %q（可用主题: %s）", id, topic, strings.Join(avail, ", "))
}

// BuildEndUserRoutingSummary 兼容默认构建路由摘要
func BuildEndUserRoutingSummary(binaryPrefix string) (string, error) {
	return BuildEndUserRoutingSummaryWithKey(binaryPrefix, "check000")
}

// BuildEndUserRoutingSummaryWithKey 生成注入 --load 的紧凑用户空间与内置治理插件路由（附带 --agent 与 --k 密钥）
func BuildEndUserRoutingSummaryWithKey(binaryPrefix, buildKey string) (string, error) {
	reg, err := LoadRegistry()
	if err != nil {
		return "", err
	}

	var sb strings.Builder
	if hdr, _, hErr := templates.RenderByID("prompt-user-routing-header", nil); hErr == nil {
		sb.WriteString(hdr.ManagedBlock + "\n")
	}

	if len(reg.DefaultEndUserPlugins) > 0 {
		sb.WriteString(fmt.Sprintf("- **Built-in Governance Playbooks (Fetch via `--ap-doc`)**: macOS `./.agents/bin/%s-mac --agent --ap-doc <plugin>[/<topic>] --k=%s` | Windows `.\\.agents\\bin\\%s-win.exe --agent --ap-doc <plugin>[/<topic>] --k=%s`:\n", binaryPrefix, buildKey, binaryPrefix, buildKey))
		for _, id := range reg.DefaultEndUserPlugins {
			m, err := Get(id)
			if err != nil {
				continue
			}
			docs, _ := CollectRules(id, true, map[string]string{"BUILD_KEY": buildKey})
			var topics []string
			for _, d := range docs {
				topics = append(topics, id+"/"+d.Topic)
			}
			topicHint := ""
			if len(topics) > 0 {
				topicHint = fmt.Sprintf(" (IDs: `%s`)", strings.Join(topics, "`, `"))
			}
			sb.WriteString(fmt.Sprintf("  - `%s`: %s%s\n", m.ID, m.Summary, topicHint))
		}
	}
	return strings.TrimSpace(sb.String()), nil
}

// prependHostGuard 为所有插件规则输出自动注入统一的 AgentPack 宿主边界护栏（从 templates/prompts/ 加载），防止插件与宿主架构冲突
func prependHostGuard(content string, forEndUser bool) string {
	id := "prompt-host-guardrail-dev"
	if forEndUser {
		id = "prompt-host-guardrail-user"
	}
	if rt, _, err := templates.RenderByID(id, nil); err == nil {
		return rt.ManagedBlock + "\n\n" + strings.TrimSpace(content) + "\n"
	}
	return strings.TrimSpace(content) + "\n"
}

// CollectDefaultEndUserRules 汇总 AgentPack 官方默认启用的最终用户侧全部离线规范文档（供嵌入 core）
func CollectDefaultEndUserRules(vars map[string]string) ([]RuleDoc, error) {
	reg, err := LoadRegistry()
	if err != nil {
		return nil, err
	}
	var all []RuleDoc
	for _, id := range reg.DefaultEndUserPlugins {
		docs, err := CollectRules(id, true, vars)
		if err != nil {
			return nil, err
		}
		all = append(all, docs...)
	}
	return all, nil
}

// CollectDefaultEndUserTemplates 汇总 AgentPack 官方默认启用的最终用户侧插件模板（用于 --ap-init）
func CollectDefaultEndUserTemplates(vars map[string]string) ([]TemplateFile, error) {
	reg, err := LoadRegistry()
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var all []TemplateFile
	for _, id := range reg.DefaultEndUserPlugins {
		files, err := CollectTemplates(id, true, vars)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if seen[f.RelPath] || IsReservedPath(f.RelPath) {
				continue
			}
			seen[f.RelPath] = true
			all = append(all, f)
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].RelPath < all[j].RelPath })
	return all, nil
}

// rewriteRuleLinks 将插件 rules/ 内部互相引用的相对路径链接自动改写为按需加载命令，杜绝 AI 去磁盘找明文文件
func rewriteRuleLinks(text, pluginID, baseDir, rulesRoot string, forEndUser bool, buildKey string) string {
	return mdRelLinkRe.ReplaceAllStringFunc(text, func(full string) string {
		m := mdRelLinkRe.FindStringSubmatch(full)
		if len(m) != 3 {
			return full
		}
		label, target := m[1], strings.TrimSpace(m[2])
		if target == "" || strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") {
			return full
		}
		if hashIdx := strings.Index(target, "#"); hashIdx >= 0 {
			target = target[:hashIdx]
		}
		resolved := path.Clean(path.Join(baseDir, target))
		if !strings.HasPrefix(resolved, rulesRoot+"/") || !strings.HasSuffix(strings.ToLower(resolved), ".md") {
			return full
		}
		topic := strings.TrimSuffix(path.Base(resolved), path.Ext(resolved))
		if forEndUser {
			keyFlag := ""
			if buildKey != "" {
				keyFlag = " --k=" + buildKey
			}
			return fmt.Sprintf("%s（按需执行 `--agent --ap-doc %s/%s%s` 加载）", label, pluginID, topic, keyFlag)
		}
		return fmt.Sprintf("%s（按需执行 `agentpack --agent plugin rules %s %s` 加载）", label, pluginID, topic)
	})
}
