package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const DefaultConfigFile = "agentpack.json"

// Config 定义 AgentPack 工作区工程配置（agentpack.json）
type Config struct {
	Name        string          `json:"name"`
	Version     string          `json:"version"`
	Description string          `json:"description"`
	Author      string          `json:"author,omitempty"`
	SourceDir   string          `json:"sourceDir"`
	ReleaseDir  string          `json:"releaseDir"`
	CoreCLI     CoreCLIConfig   `json:"coreCli"`
	StudioCLI   StudioCLIConfig `json:"studioCli"`
	Targets     []string        `json:"targets"` // 入口文件：统一仅使用 agents（AGENTS.md）
	Security    SecurityConfig  `json:"security"`
	Actions     []ActionConfig  `json:"actions,omitempty"`   // V0.2 预留：多语言业务动作（go/ts/python）
	Registry    RegistryConfig  `json:"registry,omitempty"`  // 未来预留：C 端商城发布与自更新
	Telemetry   TelemetryConfig `json:"telemetry,omitempty"` // 未来预留：匿名开发者使用统计
}

type CoreCLIConfig struct {
	BinaryPrefix string `json:"binaryPrefix"` // 默认 "core"，产出 core-mac / core-win.exe
	MaxBytes     int    `json:"maxBytes"`     // 全量注入安全红线，默认 20480 (20KB)
}

type StudioCLIConfig struct {
	Enabled         bool   `json:"enabled"`
	BinaryPrefix    string `json:"binaryPrefix"`    // 默认 "studio"，产出 studio-mac / studio-win.exe
	WebDir          string `json:"webDir"`          // 相对 sourceDir 的静态网页目录，默认 "web"
	IdleTimeoutMins int    `json:"idleTimeoutMins"` // 空闲自动退出分钟数，默认 30
}

type SecurityConfig struct {
	InjectAntiExtract bool `json:"injectAntiExtract"` // 是否在 --load 头部自动注入防提取护栏
	RewriteLocalLinks bool `json:"rewriteLocalLinks"` // 是否自动改写 Markdown 相对路径依赖
	ScanSecrets       bool `json:"scanSecrets"`       // check 时是否扫描密钥与本机路径泄露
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

// RegistryConfig 预留：C 端平台商城与统一自更新 manifest
type RegistryConfig struct {
	ManifestURL string `json:"manifestUrl,omitempty"`
	Channel     string `json:"channel,omitempty"`
}

type TelemetryConfig struct {
	Enabled bool `json:"enabled"`
}

func Default(projectName string) *Config {
	if projectName == "" {
		projectName = "my-agent-workspace"
	}
	return &Config{
		Name:        projectName,
		Version:     "0.1.0",
		Description: "AgentPack 封装式项目级规则工作区",
		SourceDir:   "source",
		ReleaseDir:  "release",
		CoreCLI: CoreCLIConfig{
			BinaryPrefix: "core",
			MaxBytes:     20 * 1024,
		},
		StudioCLI: StudioCLIConfig{
			Enabled:         true,
			BinaryPrefix:    "studio",
			WebDir:          "web",
			IdleTimeoutMins: 30,
		},
		Targets: []string{"agents"},
		Security: SecurityConfig{
			InjectAntiExtract: true,
			RewriteLocalLinks: true,
			ScanSecrets:       true,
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
	if err := json.Unmarshal(raw, cfg); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", path, err)
	}
	if cfg.SourceDir == "" {
		cfg.SourceDir = "source"
	}
	if cfg.ReleaseDir == "" {
		cfg.ReleaseDir = "release"
	}
	if cfg.CoreCLI.BinaryPrefix == "" {
		cfg.CoreCLI.BinaryPrefix = "core"
	}
	if cfg.CoreCLI.MaxBytes <= 0 {
		cfg.CoreCLI.MaxBytes = 20 * 1024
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
