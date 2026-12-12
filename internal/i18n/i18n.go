// Package i18n 提供零外部依赖的轻量多语言国际化支持（参考 Flutter ARB / go-i18n 的扁平 JSON 词典设计）。
//
// 职责与边界：
//  1. 仅翻译面向用户/开发者的自定义 CLI 提示、摘要与错误前缀；底层系统错误（err.Error()）、
//     编译器原始输出与结构化排障日志（slog）保持原样透传，不做翻译。
//  2. 语言优先级：命令行 `--lang` > 项目 `agentpack.json` 的 `locale` > 本机全局配置 `~/.agentpack/config.json`
//     > 操作系统语言自动检测（首次运行时自动检测并写入全局配置）。
//  3. 扩展新语言（如日语 ja）只需在 locales/ 下新增 `ja.json` 并在 Normalize 中放行即可。
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed locales/*.json
var localeFS embed.FS

type globalConfig struct {
	Locale string `json:"locale"` // "zh" | "en" | "auto"
}

var (
	catalogs = map[string]map[string]string{}
	current  = "en"
)

func init() {
	for _, lang := range []string{"en", "zh"} {
		raw, err := localeFS.ReadFile("locales/" + lang + ".json")
		if err != nil {
			continue
		}
		m := map[string]string{}
		if json.Unmarshal(raw, &m) == nil {
			catalogs[lang] = m
		}
	}
	current = DetectSystemLocale()
}

// Normalize 规范化语言标识：返回 "zh"、"en" 或空字符串（无效）
func Normalize(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case s == "zh" || strings.HasPrefix(s, "zh-") || strings.HasPrefix(s, "zh_"):
		return "zh"
	case s == "en" || strings.HasPrefix(s, "en-") || strings.HasPrefix(s, "en_"):
		return "en"
	default:
		return ""
	}
}

// DetectSystemLocale 自动检测当前操作系统语言（命中中文返回 "zh"，其余默认 "en"）
func DetectSystemLocale() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		if v := os.Getenv(key); v != "" {
			if n := Normalize(v); n != "" {
				return n
			}
		}
	}
	// macOS 桌面终端有时未导出 LANG，补充读取系统 AppleLocale（纯本地只读，零联网）
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("defaults", "read", "-g", "AppleLocale").Output(); err == nil {
			if n := Normalize(string(out)); n != "" {
				return n
			}
		}
	}
	return "en"
}

// GlobalConfigPath 返回本机全局配置文件路径（~/.agentpack/config.json）
func GlobalConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".agentpack", "config.json")
}

// LoadOrInitGlobalLocale 读取 ~/.agentpack/config.json 中的全局语言；首次使用自动按系统语言初始化并持久化
func LoadOrInitGlobalLocale() string {
	p := GlobalConfigPath()
	if p == "" {
		return DetectSystemLocale()
	}
	raw, err := os.ReadFile(p)
	if err == nil {
		var cfg globalConfig
		if json.Unmarshal(raw, &cfg) == nil && cfg.Locale != "" {
			return cfg.Locale
		}
	}
	// 首次运行：自动检测系统语言并落盘为本机默认全局配置
	detected := DetectSystemLocale()
	_ = SaveGlobalLocale(detected)
	return detected
}

// SaveGlobalLocale 写入本机全局默认语言（支持 "zh" | "en" | "auto"）
func SaveGlobalLocale(locale string) error {
	val := strings.ToLower(strings.TrimSpace(locale))
	if val != "zh" && val != "en" && val != "auto" {
		return fmt.Errorf("unsupported locale %q", locale)
	}
	p := GlobalConfigPath()
	if p == "" {
		return fmt.Errorf("cannot resolve user home directory")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(globalConfig{Locale: val}, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(p, raw, 0644)
}

// Resolve 按优先级解析并设置当前生效语言：
// CLI `--lang` > 项目 `agentpack.json` 的 `locale` > 本机全局配置 `~/.agentpack/config.json` > 系统语言
func Resolve(cliLang, projectLocale string) string {
	if n := Normalize(cliLang); n != "" {
		current = n
		return current
	}
	if strings.ToLower(strings.TrimSpace(projectLocale)) != "auto" {
		if n := Normalize(projectLocale); n != "" {
			current = n
			return current
		}
	}
	globalVal := LoadOrInitGlobalLocale()
	if strings.ToLower(strings.TrimSpace(globalVal)) != "auto" {
		if n := Normalize(globalVal); n != "" {
			current = n
			return current
		}
	}
	current = DetectSystemLocale()
	return current
}

// Current 返回当前生效语言（"zh" 或 "en"）
func Current() string {
	return current
}

// IsZh 判断当前是否为中文环境
func IsZh() bool {
	return current == "zh"
}

// T 按当前语言查找词典并格式化；若当前语言缺少该键则自动回退到 en，再回退到原始 key
func T(key string, args ...any) string {
	tmpl, ok := catalogs[current][key]
	if !ok {
		tmpl, ok = catalogs["en"][key]
	}
	if !ok {
		tmpl = key
	}
	if len(args) == 0 {
		return tmpl
	}
	return fmt.Sprintf(tmpl, args...)
}
