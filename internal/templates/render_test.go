package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRegistryIntegrityAndRendering(t *testing.T) {
	reg, err := LoadRegistry()
	if err != nil {
		t.Fatalf("LoadRegistry failed: %v", err)
	}
	if len(reg.Templates) == 0 {
		t.Fatalf("expected non-empty registry templates")
	}

	vars := map[string]string{
		"PROJECT_NAME":  "DemoProj",
		"VERSION":       "1.2.3",
		"DATETIME":      "2026-12-12 23:30",
		"UPDATED":       "2026-12-12 23:30",
		"BUILD_KEY":     "abcd1234",
		"LOAD_COMMANDS": "   - macOS: `./.agents/bin/core-mac --agent --load --k=abcd1234`",
		"BIN_HINT":      "- macOS: `./.agents/bin/core-mac --agent <args>`",
	}

	for _, entry := range reg.Templates {
		raw, err := ReadRawFile(entry.TemplateFile)
		if err != nil {
			t.Errorf("template %q file %q unreadable: %v", entry.ID, entry.TemplateFile, err)
			continue
		}
		if len(strings.TrimSpace(string(raw))) == 0 {
			t.Errorf("template %q file %q is empty", entry.ID, entry.TemplateFile)
		}

		rt, _, err := RenderByID(entry.ID, vars)
		if err != nil {
			t.Errorf("RenderByID(%q) failed: %v", entry.ID, err)
			continue
		}
		if entry.Managed {
			if !strings.HasPrefix(rt.ManagedBlock, reg.ManagedStartMarker) || !strings.HasSuffix(rt.ManagedBlock, reg.ManagedEndMarker) {
				t.Errorf("managed template %q missing start/end markers", entry.ID)
			}
		}
	}
}

func TestRenderLocalizedAndFallback(t *testing.T) {
	vars := map[string]string{"PROJECT_NAME": "Demo", "VERSION": "0.1.0"}

	zh, _, err := RenderLocalized("user-readme", "zh", vars)
	if err != nil {
		t.Fatalf("RenderLocalized zh failed: %v", err)
	}
	if !strings.Contains(zh.ManagedBlock, "使用指南") {
		t.Errorf("expected Chinese README, got: %s", zh.ManagedBlock[:60])
	}

	en, _, err := RenderLocalized("user-readme", "en", vars)
	if err != nil {
		t.Fatalf("RenderLocalized en failed: %v", err)
	}
	if !strings.Contains(en.ManagedBlock, "Quick Start Guide") {
		t.Errorf("expected English README, got: %s", en.ManagedBlock[:60])
	}

	// Unknown locale should fall back cleanly to English
	fb, _, err := RenderLocalized("user-readme", "ja", vars)
	if err != nil {
		t.Fatalf("RenderLocalized fallback failed: %v", err)
	}
	if !strings.Contains(fb.ManagedBlock, "Quick Start Guide") {
		t.Errorf("expected fallback to English README")
	}
}

func TestRenderCategoryAndAudience(t *testing.T) {
	scaffolds, _, err := RenderCategory("scaffold", "developer", map[string]string{
		"PROJECT_NAME": "Demo",
		"DATETIME":     "2026-12-12 23:30",
	})
	if err != nil {
		t.Fatalf("RenderCategory scaffold failed: %v", err)
	}
	if len(scaffolds) < 5 {
		t.Errorf("expected at least 5 scaffold templates, got %d", len(scaffolds))
	}

	devManaged, _, err := RenderAudience("developer", map[string]string{"PROJECT_NAME": "Demo"})
	if err != nil {
		t.Fatalf("RenderAudience developer failed: %v", err)
	}
	if len(devManaged) != 3 {
		t.Errorf("expected 3 developer managed templates, got %d", len(devManaged))
	}
}

func TestExternalOverridePrecedence(t *testing.T) {
	tmpHome := t.TempDir()
	origHome := os.Getenv("HOME")
	t.Cleanup(func() { _ = os.Setenv("HOME", origHome) })
	if err := os.Setenv("HOME", tmpHome); err != nil {
		t.Fatalf("setenv HOME failed: %v", err)
	}

	overrideFile := filepath.Join(tmpHome, ".agentpack", "templates", "prompts", "payload-anti-extract.md")
	if err := os.MkdirAll(filepath.Dir(overrideFile), 0755); err != nil {
		t.Fatal(err)
	}
	const customText = "- CUSTOM_OVERRIDE_GUARDRAIL_ACTIVE"
	if err := os.WriteFile(overrideFile, []byte(customText+"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	rt, _, err := RenderByID("prompt-payload-anti-extract", nil)
	if err != nil {
		t.Fatalf("RenderByID with override failed: %v", err)
	}
	if rt.ManagedBlock != customText {
		t.Errorf("expected external override %q, got %q", customText, rt.ManagedBlock)
	}
}
