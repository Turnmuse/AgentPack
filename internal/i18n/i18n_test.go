package i18n

import (
	"os"
	"testing"
)

func TestResolvePrecedence(t *testing.T) {
	tmpHome := t.TempDir()
	origHome := os.Getenv("HOME")
	t.Cleanup(func() { _ = os.Setenv("HOME", origHome) })
	_ = os.Setenv("HOME", tmpHome)

	if err := SaveGlobalLocale("zh"); err != nil {
		t.Fatalf("SaveGlobalLocale failed: %v", err)
	}

	// CLI flag overrides project & global
	if got := Resolve("en", "zh"); got != "en" {
		t.Errorf("expected CLI override en, got %q", got)
	}
	// Project locale overrides global when CLI empty
	if got := Resolve("", "en"); got != "en" {
		t.Errorf("expected project override en, got %q", got)
	}
	// Global locale applies when CLI & project are auto/empty
	if got := Resolve("", "auto"); got != "zh" {
		t.Errorf("expected global zh, got %q", got)
	}
	// Dictionary lookup works in both locales
	Resolve("zh", "")
	if got := T("reconcile.auto_fix_tag"); got != "自动修复" {
		t.Errorf("expected zh key 自动修复, got %q", got)
	}
	Resolve("en", "")
	if got := T("reconcile.auto_fix_tag"); got != "Auto-Repaired" {
		t.Errorf("expected en key Auto-Repaired, got %q", got)
	}
}
