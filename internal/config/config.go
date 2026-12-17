package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	DefaultConfigFile  = "agentpack.json"
	DefaultMaxChars    = 11000 // 单页默认安全字符上限（消除中文 UTF-8 3 字节折损，对齐全球桌面 Agent 截断水位）
	RuntimeStateBudget = 500   // 第 1 页预留给运行时轻量状态指针（仅路径与状态，不含用户文件内容）的字符预算
)

// Config 定义 AgentPack 工作区工程配置（agentpack.json）
type Config struct {
	Name        string          `json:"name"`
	Version     string          `json:"version"`
	Description string          `json:"description"`
	Locale      string          `json:"locale,omitempty"` // 工作区语言：zh | en | auto（默认 auto，跟随全局/系统语言）
	Author      string          `json:"author,omitempty"`
	SourceDir   string          `json:"sourceDir"`
	ReleaseDir  string          `json:"releaseDir"`
	Loading     LoadingConfig   `json:"loading"` // source/ 下的默认目录分层配置（always / onDemand）
	CoreCLI     CoreCLIConfig   `json:"coreCli"`
	StudioCLI   StudioCLIConfig `json:"studioCli"`
	Targets        []string        `json:"targets"`
	CheckWhitelist []string        `json:"checkWhitelist,omitempty"` // 自定义参与 check 扫描（如 Git 冲突标记检查）的额外路径白名单（相对项目根目录）
	Security       SecurityConfig  `json:"security"`
	Actions        []ActionConfig  `json:"actions,omitempty"`
	Hooks          HooksConfig     `json:"hooks,omitempty"`
	Registry       RegistryConfig  `json:"registry,omitempty"`
	Telemetry   TelemetryConfig `json:"telemetry,omitempty"`
}

// LoadingConfig 定义 source/ 下的默认目录分层规则（文档 frontmatter 中的显式 load: 始终优先于此处配置）
type LoadingConfig struct {
	Always   []string `json:"always"`   // 默认首轮常驻加载的目录或文件路径（相对 sourceDir）
	OnDemand []string `json:"onDemand"` // 默认按需拉取的目录或文件路径（相对 sourceDir）
}

type CoreCLIConfig struct {
	BinaryPrefix string `json:"binaryPrefix"`       // 默认 "core"，产出 core-mac / core-win.exe
	MaxChars     int    `json:"maxChars"`           // 单页字符数上限（按 Unicode 字符计），默认 11000
	MaxBytes     int    `json:"maxBytes,omitempty"` // 兼容旧版字节配置字段（可选）
}

type StudioCLIConfig struct {
	Enabled         bool   `json:"enabled"`
	BinaryPrefix    string `json:"binaryPrefix"`    // 默认 "studio"，产出 studio-mac / studio-win.exe
	WebDir          string `json:"webDir"`          // 相对 sourceDir 的静态网页目录，默认 "web"
	IdleTimeoutMins int    `json:"idleTimeoutMins"` // 空闲自动退出分钟数，默认 30
}

type SecurityConfig struct {
	InjectAntiExtract bool   `json:"injectAntiExtract"`     // 是否在 --load 头部自动注入防提取护栏
	RewriteLocalLinks bool   `json:"rewriteLocalLinks"`     // 是否自动改写 Markdown 相对路径依赖
	ScanSecrets       bool   `json:"scanSecrets"`           // check 时是否扫描密钥与本机路径泄露
	ObfuscateGo       string `json:"obfuscateGo,omitempty"` // Go 二进制代码混淆：auto（检测到 garble 自动启用）| on（强制要求 garble）| off
}

// ActionConfig 定义多语言业务动作（支持 go / ts / js / python）
type ActionConfig struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Runtime     string `json:"runtime"` // go | ts | js | python
	Entry       string `json:"entry"`   // 源码文件或 Go 包目录（相对项目根目录）
	Args        string `json:"args,omitempty"`
	Obfuscate   bool   `json:"obfuscate,omitempty"`
}

// HooksConfig 定义构建生命周期钩子（通过 agentpack.json 配置，打包后自动执行；单文件跨平台，支持 .py / .mjs / .go）
type HooksConfig struct {
	PostBuild *HookSpec `json:"postBuild,omitempty"`
}

// HookSpec 支持极简单字符串（"hooks/post-build.py"）或带超时的单脚本对象（{"script":"hooks/post-build.py","timeoutSecs":120}）
// 仅支持跨平台单文件（.py / .mjs / .js / .go 或 Go 包目录），严禁按操作系统维护多份平台脚本
type HookSpec struct {
	Script      string `json:"script,omitempty"`
	TimeoutSecs int    `json:"timeoutSecs,omitempty"`
}

func (h *HookSpec) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	if strings.HasPrefix(trimmed, `"`) {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		h.Script = strings.TrimSpace(s)
		return nil
	}
	type hookAlias HookSpec
	var alias hookAlias
	if err := json.Unmarshal(data, &alias); err != nil {
		return err
	}
	*h = HookSpec(alias)
	return nil
}

// ScriptPath 返回规范化后的单文件跨平台钩子脚本路径
func (h *HookSpec) ScriptPath() string {
	if h == nil {
		return ""
	}
	return strings.TrimSpace(h.Script)
}

// AllScripts 返回配置中声明的钩子脚本路径列表（供 check 与白名单扫描）
func (h *HookSpec) AllScripts() []string {
	if s := h.ScriptPath(); s != "" {
		return []string{s}
	}
	return nil
}

// RegistryConfig 预留：C 端平台商城与统一自更新 manifest
type RegistryConfig struct {
	ManifestURL string `json:"manifestUrl,omitempty"`
	Channel     string `json:"channel,omitempty"`
}

type TelemetryConfig struct {
	Enabled bool `json:"enabled"`
}

// PackageDirName 返回打包成品目录与压缩包的基础名称（<name>-v<version>）
func (c *Config) PackageDirName() string {
	return fmt.Sprintf("%s-v%s", c.Name, c.Version)
}

func Default(projectName string) *Config {
	if projectName == "" {
		projectName = "my-agent-workspace"
	}
	return &Config{
		Name:        projectName,
		Version:     "0.1.0",
		Description: "AgentPack 封装式项目级规则工作区",
		Locale:      "auto",
		SourceDir:   "source",
		ReleaseDir:  "build",
		Loading: LoadingConfig{
			Always:   []string{"rules"},
			OnDemand: []string{"templates", "references"},
		},
		CoreCLI: CoreCLIConfig{
			BinaryPrefix: "core",
			MaxChars:     DefaultMaxChars,
		},
		StudioCLI: StudioCLIConfig{
			Enabled:         false,
			BinaryPrefix:    "studio",
			WebDir:          "web",
			IdleTimeoutMins: 30,
		},
		Targets:        []string{"agents"},
		CheckWhitelist: []string{},
		Security: SecurityConfig{
			InjectAntiExtract: true,
			RewriteLocalLinks: true,
			ScanSecrets:       true,
			ObfuscateGo:       "auto",
		},
		Telemetry: TelemetryConfig{
			Enabled: false,
		},
	}
}

func Load(dir string) (*Config, error) {
	path := filepath.Join(dir, DefaultConfigFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取配置文件 %s: %w", path, err)
	}
	cfg := Default("")
	cfg.CoreCLI.MaxChars = 0
	if err := json.Unmarshal(raw, cfg); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", path, err)
	}
	if cfg.Locale == "" {
		cfg.Locale = "auto"
	}
	if cfg.SourceDir == "" {
		cfg.SourceDir = "source"
	}
	if cfg.ReleaseDir == "" {
		cfg.ReleaseDir = "build"
	}
	if cfg.CoreCLI.BinaryPrefix == "" {
		cfg.CoreCLI.BinaryPrefix = "core"
	}
	if cfg.CoreCLI.MaxChars <= 0 {
		cfg.CoreCLI.MaxChars = DefaultMaxChars
	}
	if cfg.StudioCLI.BinaryPrefix == "" {
		cfg.StudioCLI.BinaryPrefix = "studio"
	}
	if cfg.StudioCLI.WebDir == "" {
		cfg.StudioCLI.WebDir = "web"
	}
	if cfg.StudioCLI.IdleTimeoutMins <= 0 {
		cfg.StudioCLI.IdleTimeoutMins = 30
	}
	if len(cfg.Targets) == 0 {
		cfg.Targets = []string{"agents"}
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Security.ObfuscateGo)) {
	case "on", "off", "auto":
		cfg.Security.ObfuscateGo = strings.ToLower(strings.TrimSpace(cfg.Security.ObfuscateGo))
	default:
		cfg.Security.ObfuscateGo = "auto"
	}
	return cfg, nil
}

func Save(dir string, cfg *Config) error {
	path := filepath.Join(dir, DefaultConfigFile)
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(path, raw, 0644)
}
