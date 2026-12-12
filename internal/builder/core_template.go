package builder

import (
	"embed"
	"fmt"
)

//go:embed core_src/*.tmpl
var coreSrcFS embed.FS

// generateCoreConfigGo 生成核心 CLI 编译期常量注入文件 config_gen.go（将构建元数据与受管区块与主逻辑完全解耦）
func generateCoreConfigGo(appName, version, buildTime, manifestURL, buildKey, managedRootAgentsBlock, managedRootClaudeBlock, managedDotAgentsBlock, startMarker, endMarker, binaryPrefix string, publicRoots []string) string {
	return fmt.Sprintf(`package main

const (
	appName                = %q
	appVersion             = %q
	buildTime              = %q
	manifestURL            = %q
	expectedBuildKey       = %q
	managedRootAgentsBlock = %q
	managedRootClaudeBlock = %q
	managedDotAgentsBlock  = %q
	managedStartMarker     = %q
	managedEndMarker       = %q
	binaryPrefix           = %q
	runtimeStateSlot       = "{{AGENTPACK_RUNTIME_STATE}}"
	logRelPath             = ".agents/logs/core.log"
	cacheRelDir            = ".agents/cache"
	wsConfigRelPath        = ".agents/workspace.json"
)

var packagedPublicRoots = %#v
`, appName, version, buildTime, manifestURL, buildKey, managedRootAgentsBlock, managedRootClaudeBlock, managedDotAgentsBlock, startMarker, endMarker, binaryPrefix, publicRoots)
}

func readCoreSrcTemplate(name string) ([]byte, error) {
	return coreSrcFS.ReadFile("core_src/" + name)
}
