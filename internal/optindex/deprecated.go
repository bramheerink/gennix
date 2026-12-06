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
)

//go:embed deprecated.nix
var deprecatedNix []byte

// Deprecated is an option name NixOS no longer offers under that name.
type Deprecated struct {
	Path string `json:"path"`
	Kind string `json:"kind"` // renamed | removed | changed | alias | hidden
	To   string `json:"to,omitempty"`
}

// Deprecations returns the deprecated option names for the channel, cached in
// ~/.cache/gennix (one evaluation of about 2 s, once per channel).
func Deprecations(ctx context.Context, channel, nixpkgs string) (map[string]Deprecated, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	cache := filepath.Join(dir, "gennix", "deprecated-"+channel+".json")
	var list []Deprecated
	if b, err := os.ReadFile(cache); err == nil && json.Unmarshal(b, &list) == nil {
		return index(list), nil
	}
	tmp, err := os.MkdirTemp("", "gennix-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	script := filepath.Join(tmp, "deprecated.nix")
	if err := os.WriteFile(script, deprecatedNix, 0o644); err != nil {
		return nil, err
	}
	args := []string{"--eval", "--strict", "--json", script}
	if nixpkgs != "" {
		args = append(args, "-I", "nixpkgs="+nixpkgs)
	}
	cmd := exec.CommandContext(ctx, "nix-instantiate", args...)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("listing deprecated options failed: %v", err)
	}
	if err := json.Unmarshal(out.Bytes(), &list); err != nil {
		return nil, err
	}
	os.MkdirAll(filepath.Dir(cache), 0o755)
	os.WriteFile(cache, out.Bytes(), 0o644)
	return index(list), nil
}

func index(list []Deprecated) map[string]Deprecated {
	m := make(map[string]Deprecated, len(list))
	for _, d := range list {
		m[d.Path] = d
	}
	return m
}

// Explain says in plain words what happened to a deprecated option.
func (d Deprecated) Explain() string {
	switch d.Kind {
	case "renamed", "alias":
		return fmt.Sprintf("%s was renamed to %s; use %s", d.Path, d.To, d.To)
	case "removed":
		return fmt.Sprintf("%s was removed from NixOS and no longer has any effect", d.Path)
	case "changed":
		return fmt.Sprintf("%s was replaced by an option with a different type; see the NixOS release notes", d.Path)
	}
	return fmt.Sprintf("%s is an internal or hidden option", d.Path)
}
