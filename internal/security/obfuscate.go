package security

import (
	"crypto/rand"
	"fmt"
	"strings"
)

// Obfuscate 使用 32 字节随机密钥流 + 位置扰动混淆原始字节，防止 strings/文本编辑器直接窥探明文
func Obfuscate(plain []byte) (key []byte, cipher []byte, err error) {
	key = make([]byte, 32)
	if _, err = rand.Read(key); err != nil {
		return nil, nil, fmt.Errorf("生成随机密钥失败: %w", err)
	}
	cipher = make([]byte, len(plain))
	for i, b := range plain {
		cipher[i] = b ^ key[i&31] ^ byte((i*73+19)&0xFF)
	}
	return key, cipher, nil
}

// FormatGoByteSlice 将字节切片格式化为 Go 源码中的 []byte 字面量
func FormatGoByteSlice(data []byte) string {
	var sb strings.Builder
	sb.WriteString("[]byte{\n")
	for i := 0; i < len(data); i += 16 {
		end := i + 16
		if end > len(data) {
			end = len(data)
		}
		sb.WriteString("\t")
		for j := i; j < end; j++ {
			if j > i {
				sb.WriteString(" ")
			}
			sb.WriteString(fmt.Sprintf("0x%02x,", data[j]))
		}
		sb.WriteString("\n")
	}
	sb.WriteString("}")
	return sb.String()
}
