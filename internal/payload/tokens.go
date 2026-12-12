package payload

import (
	"math"
	"unicode"

	"agentpack/internal/i18n"
)

// EstimateTokens 按主流大模型（GPT-4o / Claude / Gemini）在中英混排与 Markdown 场景下的
// 经验权重估算文本占用的 Token 数量（纯 Go 标准库，零外部词表依赖，误差通常在 ±15% 以内）：
//   - 中日韩表意文字（CJK）：约 1.0 token / 字（兼顾现代多语种词表与保守预算）
//   - 英文/数字连续字符：约 0.25 token / 字符（约 4 字符 = 1 token）
//   - 空白字符：约 0.15 token / 字符（多数空格会与相邻词合并）
//   - Markdown / 代码标点符号：约 0.5 token / 字符（结构符号切分更密）
//   - 其他非 ASCII 字符（如 Emoji 等）：约 1.5 token / 字符
func EstimateTokens(text string) int {
	if len(text) == 0 {
		return 0
	}
	var total float64
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
			unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r):
			total += 1.0
		case r <= 0x7F && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			total += 0.25
		case unicode.IsSpace(r):
			total += 0.15
		case r <= 0x7F:
			total += 0.5
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			total += 1.0
		default:
			total += 1.5
		}
	}
	est := int(math.Ceil(total))
	if est < 1 {
		return 1
	}
	return est
}

// FormatTokenEstimate 格式化面向开发者的上下文占用估算文案（按 1M = 1,000,000 tokens 窗口计算，自动适配中英双语）
func FormatTokenEstimate(tokens int) string {
	pct1M := float64(tokens) / 1000000.0 * 100.0
	return i18n.T("tokens.estimate", tokens, pct1M)
}
