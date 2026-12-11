package plugins

import "embed"

// FS 嵌入 plugins/ 目录下全部内置插件（含 registry.json、各插件的 plugin.json、templates/ 与 rules/）
// 新增插件只需在 plugins/ 下新建目录，无需修改 Go 源码。
//
//go:embed all:*
var FS embed.FS
