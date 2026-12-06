package workspace

import (
	"context"
	"fmt"
	"io"
	"nixtui/internal/nixos"
	"os"
	"os/exec"
	"path/filepath"
)

// Build builds the complete system of a configuration without activating it
// and without root (like nixos-rebuild build). If this succeeds, every package
// and the whole system closure exist, so deploying cannot fail on a build error.
// Returns the store path of the built system.
// rev (may be empty) is recorded as system.configurationRevision, so every
// generation in the boot menu can be traced back to a configuration version.
func Build(ctx context.Context, t nixos.Target, rev string, progress io.Writer) (string, error) {
	dir := filepath.Join(VMDir(), "..", "build")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	link := filepath.Join(dir, "system")
	args := append([]string{"-E", fmt.Sprintf(buildExpr, t.Expr()), "--argstr", "rev", rev, "-o", link}, t.BuildArgs()...)
	cmd := exec.CommandContext(ctx, "nix-build", args...)
	cmd.Stdout, cmd.Stderr = io.Discard, progress
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("building the system failed: %w", err)
	}
	return filepath.EvalSymlinks(link)
}

// buildExpr: the system of the target (%s), with the configuration version recorded.
const buildExpr = `{ rev }:
((%s).extendModules {
  modules = [ ({ lib, ... }: { system.configurationRevision = lib.mkIf (rev != "") (lib.mkDefault rev); }) ];
}).config.system.build.toplevel`
