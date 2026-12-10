package nixos

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestartAfter(t *testing.T) {
	dir := t.TempDir()
	BootedLink = dir
	defer func() { BootedLink = "/run/booted-system" }()
	os.Symlink("/nix/store/aaa-linux-7.3.7/bzImage", filepath.Join(dir, "kernel"))
	os.Symlink("/nix/store/bbb-initrd-linux-7.3.7/initrd", filepath.Join(dir, "initrd"))
	r := &CheckResult{}
	r.Boot.Kernel, r.Boot.Initrd = "/nix/store/ccc-linux-7.3.8", "/nix/store/ddd-initrd-linux-7.3.8"
	if got := r.RestartAfter(); !strings.Contains(got, "7.3.7 → 7.3.8") {
		t.Errorf("new kernel: %q", got)
	}
	r.Boot.Kernel, r.Boot.Initrd = "/nix/store/aaa-linux-7.3.7", "/nix/store/bbb-initrd-linux-7.3.7"
	if got := r.RestartAfter(); got != "" {
		t.Errorf("same kernel and initrd: %q", got)
	}
	r.Boot.Initrd = "/nix/store/eee-initrd-linux-7.3.7"
	if got := r.RestartAfter(); !strings.Contains(got, "initrd") {
		t.Errorf("new initrd: %q", got)
	}
}
