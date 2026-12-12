package templates

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed registry.json managed/* scaffold/* release/* prompts/*
var fs embed.FS

// Registry 描述全仓内容资产的统一索引配置（单一真相来源，支持外部 ~/.agentpack/templates 覆写）
type Registry struct {
	Version            string          `json:"version"`
	ManagedStartMarker string          `json:"managedStartMarker"`
	ManagedEndMarker   string          `json:"managedEndMarker"`
	Templates          []TemplateEntry `json:"templates"`
}

// TemplateEntry 描述单份外置内容资产的索引元数据
type TemplateEntry struct {
	ID           string `json:"id"`
	Category     string `json:"category"`         // managed | scaffold | release
	Audience     string `json:"audience"`         // developer | end-user
	Locale       string `json:"locale,omitempty"` // 可选：zh | en
	TargetPath   string `json:"targetPath"`       // 相对工作区根目录的路径
	TemplateFile string `json:"templateFile"`     // 相对 internal/templates/ 的资产路径
	Managed      bool   `json:"managed"`          // 是否包裹 MANAGED 起止保护标记
	Description  string `json:"description"`
}

// RenderedTemplate 表示渲染完成的目标文件与期望内容
type RenderedTemplate struct {
	ID           string
	Category     string
	Locale       string
	TargetPath   string
	Managed      bool
	ManagedBlock string // 若 Managed=true，包含起止标记；否则为正文
}

// ReadRawFile 读取模板目录中的原始文件，优先支持本机外部目录 ~/.agentpack/templates/<relPath> 覆盖，未覆盖时回退内置 embed.FS
func ReadRawFile(relPath string) ([]byte, error) {
	cleanRel := filepath.ToSlash(strings.TrimPrefix(relPath, "/"))
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		overridePath := filepath.Join(home, ".agentpack", "templates", filepath.FromSlash(cleanRel))
		if raw, readErr := os.ReadFile(overridePath); readErr == nil {
			return raw, nil
		}
	}
	return fs.ReadFile(cleanRel)
}

// LoadRegistry 读取全仓内容资产索引配置
func LoadRegistry() (*Registry, error) {
	raw, err := ReadRawFile("registry.json")
	if err != nil {
		return nil, fmt.Errorf("读取 templates/registry.json 失败: %w", err)
	}
	var reg Registry
	if err := json.Unmarshal(raw, &reg); err != nil {
		return nil, fmt.Errorf("解析 templates/registry.json 失败: %w", err)
	}
	return &reg, nil
}

// RenderByID 按模板 ID 渲染内容资产（自动应用变量替换与 MANAGED 起止标记）
func RenderByID(id string, vars map[string]string) (*RenderedTemplate, *Registry, error) {
	reg, err := LoadRegistry()
	if err != nil {
		return nil, nil, err
	}
	for _, entry := range reg.Templates {
		if entry.ID == id {
			rt, err := renderEntry(reg, entry, vars)
			return rt, reg, err
		}
	}
	return nil, nil, fmt.Errorf("未在 templates/registry.json 中找到模板 ID %q", id)
}

// RenderLocalized 按模板 ID 与语言（如 zh / en）渲染多语言内容资产（未命中时自动回退英文或首个匹配项）
func RenderLocalized(id, locale string, vars map[string]string) (*RenderedTemplate, *Registry, error) {
	reg, err := LoadRegistry()
	if err != nil {
		return nil, nil, err
	}
	want := strings.ToLower(strings.TrimSpace(locale))
	var fallback *TemplateEntry
	for i := range reg.Templates {
		entry := &reg.Templates[i]
		if entry.ID != id {
			continue
		}
		if strings.EqualFold(entry.Locale, want) {
			rt, err := renderEntry(reg, *entry, vars)
			return rt, reg, err
		}
		if fallback == nil || strings.EqualFold(entry.Locale, "en") {
			fallback = entry
		}
	}
	if fallback != nil {
		rt, err := renderEntry(reg, *fallback, vars)
		return rt, reg, err
	}
	return nil, nil, fmt.Errorf("未在 templates/registry.json 中找到多语言模板 ID %q (locale=%q)", id, locale)
}

// RenderAudience 按受众（developer / end-user）批量渲染全部受管（managed=true）模板
func RenderAudience(audience string, vars map[string]string) ([]RenderedTemplate, *Registry, error) {
	reg, err := LoadRegistry()
	if err != nil {
		return nil, nil, err
	}
	var out []RenderedTemplate
	for _, entry := range reg.Templates {
		if !entry.Managed || !strings.EqualFold(entry.Audience, audience) {
			continue
		}
		rt, err := renderEntry(reg, entry, vars)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, *rt)
	}
	return out, reg, nil
}

// RenderCategory 按分类（managed / scaffold / release）与受众批量渲染内容资产
func RenderCategory(category, audience string, vars map[string]string) ([]RenderedTemplate, *Registry, error) {
	reg, err := LoadRegistry()
	if err != nil {
		return nil, nil, err
	}
	var out []RenderedTemplate
	for _, entry := range reg.Templates {
		if !strings.EqualFold(entry.Category, category) {
			continue
		}
		if audience != "" && !strings.EqualFold(entry.Audience, audience) {
			continue
		}
		rt, err := renderEntry(reg, entry, vars)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, *rt)
	}
	return out, reg, nil
}

func renderEntry(reg *Registry, entry TemplateEntry, vars map[string]string) (*RenderedTemplate, error) {
	raw, err := ReadRawFile(entry.TemplateFile)
	if err != nil {
		return nil, fmt.Errorf("读取模板文件 %q 失败: %w", entry.TemplateFile, err)
	}
	body := strings.ReplaceAll(string(raw), "\r\n", "\n")
	for k, v := range vars {
		body = strings.ReplaceAll(body, "{{"+k+"}}", v)
	}
	body = strings.TrimSpace(body)

	block := body
	if entry.Managed {
		block = reg.ManagedStartMarker + "\n" + body + "\n" + reg.ManagedEndMarker
	}
	return &RenderedTemplate{
		ID:           entry.ID,
		Category:     entry.Category,
		Locale:       entry.Locale,
		TargetPath:   entry.TargetPath,
		Managed:      entry.Managed,
		ManagedBlock: block,
	}, nil
}
