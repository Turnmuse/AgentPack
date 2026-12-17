package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
)

// GenerateBuildKey 生成构建期 8 位随机十六进制短密钥（用于 --k 保护私有知识载荷，每次 build 自动轮换）
func GenerateBuildKey() (string, error) {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("生成构建密钥失败: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

func maskKeyBytes(in []byte) []byte {
	out := make([]byte, len(in))
	for i, b := range in {
		out[i] = b ^ byte((i*73+19)&0xFF)
	}
	return out
}

// Obfuscate 使用标准库 AES-256-GCM（32 字节随机密钥 + 12 字节随机 Nonce + 完整性认证标签）加密原始字节，
// 并对密钥字节做位置掩码，防止 strings/十六进制编辑器窥探明文或直接定位连续裸密钥。
func Obfuscate(plain []byte) (maskedKey []byte, sealed []byte, err error) {
	rawKey := make([]byte, 32)
	if _, err = rand.Read(rawKey); err != nil {
		return nil, nil, fmt.Errorf("生成随机密钥失败: %w", err)
	}
	defer func() {
		for i := range rawKey {
			rawKey[i] = 0
		}
	}()

	block, err := aes.NewCipher(rawKey)
	if err != nil {
		return nil, nil, fmt.Errorf("初始化 AES-256 失败: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, fmt.Errorf("初始化 AES-GCM 失败: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, nil, fmt.Errorf("生成随机 Nonce 失败: %w", err)
	}

	sealed = gcm.Seal(nonce, nonce, plain, nil)
	return maskKeyBytes(rawKey), sealed, nil
}

// Deobfuscate 解掩码密钥并执行 AES-256-GCM 解密与完整性校验
func Deobfuscate(maskedKey, sealed []byte) ([]byte, error) {
	if len(maskedKey) != 32 {
		return nil, fmt.Errorf("无效密钥长度: %d", len(maskedKey))
	}
	rawKey := maskKeyBytes(maskedKey)
	defer func() {
		for i := range rawKey {
			rawKey[i] = 0
		}
	}()

	block, err := aes.NewCipher(rawKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	if len(sealed) < ns {
		return nil, fmt.Errorf("密文长度异常")
	}
	return gcm.Open(nil, sealed[:ns], sealed[ns:], nil)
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
