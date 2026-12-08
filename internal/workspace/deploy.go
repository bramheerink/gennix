package workspace

import (
	"bytes"
	"context"
	"fmt"
	"gennix/internal/nixexpr"
	"gennix/internal/nixos"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Build builds the complete system of a configuration without activating it
// and without root (like nixos-rebuild build). If this succeeds, every package
// and the whole system closure exist, so deploying cannot fail on a build error.
// Returns the store path of the built system.
// rev (may be empty) is recorded as system.configurationRevision, so every
// generation in the boot menu can be traced back to a configuration version.
func Build(ctx context.Context, t nixos.Target, rev string, progress io.Writer) (string, error) {
	if err := t.Allowed(); err != nil {
		return "", err
	}
	dir := filepath.Join(VMDir(), "..", "build")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	// one link (a garbage-collector root until the deploy roots it) per
	// process: two builds at once never read each other's result
	link := filepath.Join(dir, fmt.Sprintf("system-%d", os.Getpid()))
	cleanLinks(dir)
	args := append([]string{"-E", fmt.Sprintf(buildExpr, t.Expr()), "--argstr", "rev", rev, "-o", link}, t.BuildArgs()...)
	cmd := exec.CommandContext(ctx, "nix-build", args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, progress
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("building the system failed: %w", err)
	}
	// the path nix-build printed: exactly what this build produced
	sys := strings.TrimSpace(out.String())
	if i := strings.LastIndexByte(sys, '\n'); i >= 0 {
		sys = sys[i+1:]
	}
	if !strings.HasPrefix(sys, "/nix/store/") {
		return "", fmt.Errorf("building the system gave no store path (%q)", sys)
	}
	return sys, nil
}

// buildExpr: the system of the target (%s), with the configuration version recorded.
const buildExpr = `{ rev }:
((%s).extendModules {
  modules = [ ({ config, lib, ... }: {
    system.configurationRevision = lib.mkIf (rev != "") (lib.mkDefault rev);
    # so the next deploy can compare stateVersion with what really runs
    # gennix's own label in a file of its own: a flake may set
    # configurationRevision itself (e.g. to self.rev), and that must keep working
    system.systemBuilderCommands = "echo -n ${config.system.stateVersion} > $out/gennix-state-version\n"
      + lib.optionalString (rev != "") "echo -n ${lib.escapeShellArg rev} > $out/gennix-revision\n";
  }) ];
}).config.system.build.toplevel`

// SystemExpr is the expression of the system Build would build, for a
// read-only evaluation of its store path (no build, no .drv files).
func SystemExpr(t nixos.Target, rev string) string {
	return fmt.Sprintf("(%s) { rev = %s; }", fmt.Sprintf(buildExpr, t.Expr()), nixexpr.Quote(rev))
}

// cleanLinks removes build links of gennix processes that no longer run.
func cleanLinks(dir string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		pid, ok := strings.CutPrefix(e.Name(), "system-")
		if !ok {
			continue
		}
		if _, err := os.Stat("/proc/" + pid); err != nil {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	os.Remove(filepath.Join(dir, "system")) // the shared link of older versions
}
