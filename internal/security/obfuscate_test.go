package security

import (
	"bytes"
	"testing"
)

func TestObfuscateRoundTripAndTamperDetection(t *testing.T) {
	plain := []byte("AgentPack AES-256-GCM payload test · 中文载荷校验")
	key, sealed, err := Obfuscate(plain)
	if err != nil {
		t.Fatalf("Obfuscate failed: %v", err)
	}
	if len(key) != 32 {
		t.Fatalf("expected 32-byte key, got %d", len(key))
	}
	if bytes.Contains(sealed, []byte("AES-256-GCM")) {
		t.Fatalf("sealed payload must not contain plaintext")
	}

	got, err := Deobfuscate(key, sealed)
	if err != nil {
		t.Fatalf("Deobfuscate failed: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("round-trip mismatch: got %q, want %q", got, plain)
	}

	// 篡改密文字节必须被 GCM 认证标签拦截
	tampered := append([]byte(nil), sealed...)
	tampered[len(tampered)-1] ^= 0xFF
	if _, err := Deobfuscate(key, tampered); err == nil {
		t.Fatalf("expected tamper detection error, got nil")
	}
}

func TestObfuscateEmptyPayload(t *testing.T) {
	key, sealed, err := Obfuscate(nil)
	if err != nil {
		t.Fatalf("Obfuscate empty failed: %v", err)
	}
	got, err := Deobfuscate(key, sealed)
	if err != nil {
		t.Fatalf("Deobfuscate empty failed: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected empty plaintext, got %d bytes", len(got))
	}
}
