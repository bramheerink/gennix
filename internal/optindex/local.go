package optindex

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gennix/internal/release"
)

//go:embed local.nix
var localNix []byte

// FromNixpkgs builds the catalogue from the NixOS code in nixpkgs itself (one
// evaluation of a few seconds), without network: what NixOS offers is then
// exactly what the configuration builds with. It replaces the cached
// catalogue of channel.
func FromNixpkgs(ctx context.Context, channel, nixpkgs string) (*Index, error) {
	if nixpkgs == "" {
		return nil, fmt.Errorf("the NixOS code the configuration uses is not known")
	}
	tmp, err := os.MkdirTemp("", "gennix-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	script := filepath.Join(tmp, "options.nix")
	if err := os.WriteFile(script, localNix, 0o644); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "nix-instantiate", "--eval", "--strict", "--json", script, "-I", "nixpkgs="+nixpkgs)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("listing the options of %s failed: %v\n%s", nixpkgs, err, lastLines(stderr.String(), 5))
	}
	opts, err := parse(&out)
	if err != nil {
		return nil, fmt.Errorf("parsing the options of %s: %w", nixpkgs, err)
	}
	path, err := CachePath(channel)
	if err != nil {
		return nil, err
	}
	if err := save(path, opts); err != nil {
		return nil, err
	}
	release.Record(path, release.Local(nixpkgs))
	ix := &Index{Channel: channel, Updated: time.Now(), Opts: opts}
	ix.build()
	ix.ftsPath = path + ".fts"
	go ix.searchOnce.Do(ix.buildSearch)
	return ix, nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// save writes the catalogue cache atomically.
func save(path string, opts []Option) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(opts)
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid()) // per process: two gennix may write at once
	if err := writeSynced(tmp, data); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}
