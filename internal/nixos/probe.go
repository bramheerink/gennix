package nixos

import (
	"context"
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

//go:embed probe.nix
var probeNix []byte

//go:embed ownopts.nix
var ownOptsNix []byte

// Winner is one definition that determines an option's value.
type Winner struct {
	File  string  `json:"file"`
	Value *string `json:"value"`
}

// Probe is what NixOS made of one option path.
type Probe struct {
	Found       bool     `json:"found"`
	Option      string   `json:"option"`
	Rest        []string `json:"rest"`
	Type        string   `json:"type"`
	ReadOnly    bool     `json:"readOnly"`
	AliasOf     *string  `json:"aliasOf"`
	Removed     bool     `json:"removed"`
	HighestPrio int      `json:"highestPrio"`
	Winners     []Winner `json:"winners"`
	UserWins    bool     `json:"userWins"`
	Value       *string  `json:"value"`
	Default     *string  `json:"default"`
}

type ProbeResult struct {
	Options          []Probe  `json:"options"`
	Warnings         []string `json:"warnings"`
	FailedAssertions []string `json:"failedAssertions"`
}

func withScript(name string, data []byte, fn func(path string) error) error {
	dir, err := os.MkdirTemp("", "nixtui-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		return err
	}
	return fn(p)
}

// ProbeOptions evaluates the configuration once and reports, for every path,
// the effective value, which definitions win (file, value) and at which
// priority, and whether one of userFiles is among the winners.
func ProbeOptions(ctx context.Context, t Target, paths [][]string, userFiles []string) (*ProbeResult, error) {
	pj, _ := json.Marshal(paths)
	uj, _ := json.Marshal(userFiles)
	var r ProbeResult
	err := withScript("probe.nix", probeNix, func(p string) error {
		out, err := run(ctx, t, "--eval", "--strict", "--json", p,
			"--argstr", "pathsJSON", string(pj), "--argstr", "userFilesJSON", string(uj))
		if err != nil {
			return err
		}
		return json.Unmarshal(out, &r)
	})
	return &r, err
}

// PrioName explains a module priority in plain words.
func PrioName(p int) string {
	switch {
	case p <= 10:
		return "VM override"
	case p <= 50:
		return "forced (mkForce)"
	case p < 100:
		return "override"
	case p == 100:
		return "a plain value"
	case p <= 1000:
		return "a default (mkDefault)"
	case p <= 1500:
		return "the option's own default"
	}
	return "not set"
}

// OwnOption is an option declared by the configuration's own modules.
type OwnOption struct {
	Name         string   `json:"name"`
	Type         string   `json:"type"`
	Description  *string  `json:"description"`
	Default      *string  `json:"default"`
	ReadOnly     bool     `json:"readOnly"`
	Declarations []string `json:"declarations"`
}

// OwnOptions lists the options declared by modules inside dir.
func OwnOptions(ctx context.Context, t Target, dir string) ([]OwnOption, error) {
	var out []OwnOption
	err := withScript("ownopts.nix", ownOptsNix, func(p string) error {
		b, err := run(ctx, t, "--eval", "--strict", "--json", p, "--argstr", "dir", strings.TrimSuffix(dir, "/")+"/")
		if err != nil {
			return err
		}
		return json.Unmarshal(b, &out)
	})
	return out, err
}

//go:embed homeopts.nix
var homeOptsNix []byte

// HomeOptions lists all Home Manager options of the configuration's Home
// Manager version (names relative to home-manager.users.<user>).
func HomeOptions(ctx context.Context, t Target) ([]OwnOption, error) {
	out, err := RunScript(ctx, t, homeOptsNix)
	if err != nil {
		return nil, err
	}
	var opts []OwnOption
	return opts, json.Unmarshal(out, &opts)
}
