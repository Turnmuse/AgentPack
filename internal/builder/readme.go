package builder

import (
	"agentpack/internal/config"
	"agentpack/internal/templates"
)

// buildEndUserReadme 从全局内容资产索引（internal/templates/registry.json）按语言渲染最终用户根目录 README.md
func buildEndUserReadme(cfg *config.Config, isZh bool) (string, error) {
	locale := "en"
	if isZh {
		locale = "zh"
	}
	rt, _, err := templates.RenderLocalized("user-readme", locale, map[string]string{
		"PROJECT_NAME": cfg.Name,
		"VERSION":      cfg.Version,
	})
	if err != nil {
		return "", err
	}
	return rt.ManagedBlock + "\n", nil
}
