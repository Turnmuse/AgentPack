package envcheck

import (
	"os"
	"path/filepath"
	"testing"

	"agentpack/internal/i18n"
)

func TestIsTrashPath(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/Users/edwinlee/.Trash/ap-test-demo 凌晨12-20-40-545", true},
		{"/Users/edwinlee/.Trash", true},
		{"/Volumes/Data/.Trashes/501/demo", true},
		{"/home/user/.local/share/Trash/files/demo", true},
		{`C:\$Recycle.Bin\S-1-5-21\demo`, true},
		{"/Users/edwinlee/Desktop/AIDevelopment/ap-test-demo", false},
		{"/tmp/agentpack-demo", false},
	}
	for _, tc := range cases {
		if got := IsTrashPath(tc.path); got != tc.want {
			t.Errorf("IsTrashPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestCheckWorkingDir(t *testing.T) {
	i18n.Resolve("zh", "")
	normalDir := t.TempDir()
	if err := CheckWorkingDir(normalDir); err != nil {
		t.Fatalf("expected normal dir %q to pass, got: %v", normalDir, err)
	}

	fakeTrash := filepath.Join(normalDir, ".Trash", "ap-test-demo")
	if err := os.MkdirAll(fakeTrash, 0755); err != nil {
		t.Fatalf("mkdir fakeTrash: %v", err)
	}
	if err := CheckWorkingDir(fakeTrash); err == nil {
		t.Fatalf("expected fakeTrash %q to be blocked by CheckWorkingDir", fakeTrash)
	}
}
