package builder

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveGoCompilerModes(t *testing.T) {
	// off 模式始终返回标准 go 编译器
	bin, useGarble, goDir, err := resolveGoCompiler("off")
	if err != nil {
		t.Fatalf("resolveGoCompiler(off) failed: %v", err)
	}
	if useGarble {
		t.Fatalf("expected useGarble=false for off mode")
	}
	if !strings.Contains(strings.ToLower(filepath.Base(bin)), "go") || goDir == "" {
		t.Fatalf("unexpected go binary: bin=%q goDir=%q", bin, goDir)
	}

	// auto 模式永不报错（有 garble 用 garble，无则平滑回退 go）
	binAuto, usedAuto, _, err := resolveGoCompiler("auto")
	if err != nil {
		t.Fatalf("resolveGoCompiler(auto) failed: %v", err)
	}
	if binAuto == "" {
		t.Fatalf("expected non-empty compiler bin for auto mode")
	}

	// on 模式：若未装 garble 则返回清晰安装指引，若已装则返回 garble
	_, usedOn, _, errOn := resolveGoCompiler("on")
	if usedAuto {
		if errOn != nil || !usedOn {
			t.Fatalf("expected on mode to use garble when installed: usedOn=%v err=%v", usedOn, errOn)
		}
	} else {
		if errOn == nil || !strings.Contains(errOn.Error(), "mvdan.cc/garble") {
			t.Fatalf("expected install hint error when garble missing in on mode, got: %v", errOn)
		}
	}
}
