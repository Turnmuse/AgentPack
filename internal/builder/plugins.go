package builder

import (
	"fmt"
	"strings"

	"agentpack/internal/payload"
	"agentpack/internal/plugin"
	"agentpack/internal/security"
)

// generatePluginsGenGo 将编译期预切分的常驻分片、按需拉取文档、用户初始化模板与内置插件规范全部独立随机流混淆内嵌到 plugins_gen.go
func generatePluginsGenGo(alwaysChunks []string, onDemandDocs []payload.OnDemandDoc, files []plugin.TemplateFile, rules []plugin.RuleDoc) (string, error) {
	var sb strings.Builder
	sb.WriteString("package main\n\n")

	sb.WriteString("type embeddedChunk struct {\n")
	sb.WriteString("\tKey  []byte\n")
	sb.WriteString("\tData []byte\n")
	sb.WriteString("}\n\n")

	sb.WriteString("type embeddedOnDemandDoc struct {\n")
	sb.WriteString("\tID   string\n")
	sb.WriteString("\tKey  []byte\n")
	sb.WriteString("\tData []byte\n")
	sb.WriteString("}\n\n")

	sb.WriteString("type embeddedInitFile struct {\n")
	sb.WriteString("\tRelPath string\n")
	sb.WriteString("\tKey     []byte\n")
	sb.WriteString("\tData    []byte\n")
	sb.WriteString("}\n\n")

	sb.WriteString("type embeddedPluginRule struct {\n")
	sb.WriteString("\tPluginID string\n")
	sb.WriteString("\tTopic    string\n")
	sb.WriteString("\tKey      []byte\n")
	sb.WriteString("\tData     []byte\n")
	sb.WriteString("}\n\n")

	sb.WriteString("var embeddedAlwaysChunks = []embeddedChunk{\n")
	for _, ch := range alwaysChunks {
		key, cipher, err := security.Obfuscate([]byte(ch))
		if err != nil {
			return "", err
		}
		sb.WriteString("\t{\n")
		sb.WriteString(fmt.Sprintf("\t\tKey:  %s,\n", security.FormatGoByteSlice(key)))
		sb.WriteString(fmt.Sprintf("\t\tData: %s,\n", security.FormatGoByteSlice(cipher)))
		sb.WriteString("\t},\n")
	}
	sb.WriteString("}\n\n")

	sb.WriteString("var embeddedOnDemandDocs = []embeddedOnDemandDoc{\n")
	for _, doc := range onDemandDocs {
		key, cipher, err := security.Obfuscate([]byte(doc.Content))
		if err != nil {
			return "", err
		}
		docID := doc.ID
		if docID == "" {
			docID = doc.RelPath
		}
		sb.WriteString("\t{\n")
		sb.WriteString(fmt.Sprintf("\t\tID:   %q,\n", docID))
		sb.WriteString(fmt.Sprintf("\t\tKey:  %s,\n", security.FormatGoByteSlice(key)))
		sb.WriteString(fmt.Sprintf("\t\tData: %s,\n", security.FormatGoByteSlice(cipher)))
		sb.WriteString("\t},\n")
	}
	sb.WriteString("}\n\n")

	sb.WriteString("var embeddedInitFiles = []embeddedInitFile{\n")
	for _, f := range files {
		key, cipher, err := security.Obfuscate(f.Content)
		if err != nil {
			return "", err
		}
		sb.WriteString("\t{\n")
		sb.WriteString(fmt.Sprintf("\t\tRelPath: %q,\n", f.RelPath))
		sb.WriteString(fmt.Sprintf("\t\tKey:     %s,\n", security.FormatGoByteSlice(key)))
		sb.WriteString(fmt.Sprintf("\t\tData:    %s,\n", security.FormatGoByteSlice(cipher)))
		sb.WriteString("\t},\n")
	}
	sb.WriteString("}\n\n")

	sb.WriteString("var embeddedPluginRules = []embeddedPluginRule{\n")
	for _, r := range rules {
		key, cipher, err := security.Obfuscate(r.Content)
		if err != nil {
			return "", err
		}
		sb.WriteString("\t{\n")
		sb.WriteString(fmt.Sprintf("\t\tPluginID: %q,\n", r.PluginID))
		sb.WriteString(fmt.Sprintf("\t\tTopic:    %q,\n", r.Topic))
		sb.WriteString(fmt.Sprintf("\t\tKey:      %s,\n", security.FormatGoByteSlice(key)))
		sb.WriteString(fmt.Sprintf("\t\tData:     %s,\n", security.FormatGoByteSlice(cipher)))
		sb.WriteString("\t},\n")
	}
	sb.WriteString("}\n")
	return sb.String(), nil
}
