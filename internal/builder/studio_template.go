package builder

import (
	"embed"
	"fmt"
)

//go:embed studio_src/*.tmpl
var studioSrcFS embed.FS

// generateStudioConfigGo 生成 studio 后台预览 CLI 编译期常量注入文件 config_gen.go
func generateStudioConfigGo(appName, version, buildTime, binaryPrefix string, idleTimeoutMins int) string {
	if binaryPrefix == "" {
		binaryPrefix = "studio"
	}
	if idleTimeoutMins <= 0 {
		idleTimeoutMins = 30
	}
	return fmt.Sprintf(`package main

const (
	appName         = %q
	appVersion      = %q
	buildTime       = %q
	binaryPrefix    = %q
	defaultIdleMins = %d
	logRelPath      = ".agents/logs/studio.log"
	stateRelPath    = ".agents/cache/studio.json"
)
`, appName, version, buildTime, binaryPrefix, idleTimeoutMins)
}

func readStudioSrcTemplate(name string) ([]byte, error) {
	return studioSrcFS.ReadFile("studio_src/" + name)
}
