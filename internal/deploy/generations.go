package deploy

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Generation is one entry of the system profile (one line in the boot menu).
type Generation struct {
	Number   int
	Path     string // the system (store path)
	When     time.Time
	NixOS    string
	Kernel   string
	Revision string // configurationRevision, e.g. gennix:laptop:6df1e460
	Default  bool   // the boot default (what the profile points to)
	Running  bool   // what runs now
}

var genLink = regexp.MustCompile(`^system-(\d+)-link$`)

// Generations lists the system generations, newest first. It reads the
// profile directly (no root, no dependency on nixos-rebuild's output format).
func Generations() ([]Generation, error) {
	dir := filepath.Dir(systemProfile)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("cannot read the system generations: %w", err)
	}
	running := realpath("/run/current-system")
	var out []Generation
	for _, e := range entries {
		m := genLink.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		link := filepath.Join(dir, e.Name())
		path := realpath(link)
		if path == "" {
			continue // garbage-collected
		}
		n, _ := strconv.Atoi(m[1])
		g := Generation{Number: n, Path: path, Default: readLinkName(systemProfile) == e.Name(), Running: path == running}
		if st, err := os.Lstat(link); err == nil {
			g.When = st.ModTime()
		}
		g.NixOS = readTrim(filepath.Join(path, "nixos-version"))
		if k := realpath(filepath.Join(path, "kernel")); k != "" {
			name := filepath.Base(filepath.Dir(k)) // <hash>-linux-6.12.1
			if i := strings.Index(name, "-linux-"); i >= 0 {
				g.Kernel = name[i+len("-linux-"):]
			}
		}
		g.Revision = Revision(path)
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number > out[j].Number })
	return out, nil
}

func readLinkName(p string) string {
	t, err := os.Readlink(p)
	if err != nil {
		return ""
	}
	return filepath.Base(t)
}

// revisions caches Revision per store path (a built system never changes).
var revisions sync.Map

// Revision returns system.configurationRevision of a built system ("" if unset).
func Revision(system string) string {
	if p := realpath(system); p != "" {
		system = p
	}
	if v, ok := revisions.Load(system); ok {
		return v.(string)
	}
	v := readTrim(filepath.Join(system, "gennix-revision"))
	if v == "" {
		v = revision(system) // systems built before this file existed, or outside gennix
	}
	revisions.Store(system, v)
	return v
}

func revision(system string) string {
	out, err := exec.Command(filepath.Join(system, "sw", "bin", "nixos-version"), "--json").Output()
	if err != nil {
		return ""
	}
	var v struct {
		ConfigurationRevision string `json:"configurationRevision"`
	}
	json.Unmarshal(out, &v)
	return v.ConfigurationRevision
}

// RunningConfig returns the gennix configuration and version that the running
// system was built from ("", "" if it was not deployed by gennix). It is read
// from the system itself, so it is right after a rollback, a boot-menu choice
// or a nixos-rebuild outside gennix.
func RunningConfig() (name, version string) {
	return ParseRevision(Revision("/run/current-system"))
}

// ParseRevision splits "gennix:<config>:<version>".
func ParseRevision(rev string) (name, version string) {
	parts := strings.SplitN(rev, ":", 3)
	if len(parts) != 3 || parts[0] != "gennix" {
		return "", ""
	}
	return parts[1], parts[2]
}

// RevisionFor is what gennix records as configurationRevision.
func RevisionFor(name, version string) string {
	if version == "" {
		return ""
	}
	return "gennix:" + name + ":" + version
}

// FormatGenerations prints the newest n generations.
func FormatGenerations(gens []Generation, n int) string {
	var b strings.Builder
	for i, g := range gens {
		if i == n {
			fmt.Fprintf(&b, "  … %d older\n", len(gens)-n)
			break
		}
		mark := "  "
		if g.Running {
			mark = "▸ "
		}
		what := "-"
		if name, v := ParseRevision(g.Revision); name != "" {
			what = name + " " + v
		}
		flags := ""
		if g.Default {
			flags += "  [boot default]"
		}
		if g.Running {
			flags += "  [running]"
		}
		fmt.Fprintf(&b, "%s%3d  %s  NixOS %-22s kernel %-8s  %s%s\n", mark, g.Number, g.When.Format("2006-01-02 15:04"), g.NixOS, g.Kernel, what, flags)
	}
	return b.String()
}

// PickGeneration finds generation number n, or (n == 0) the newest one that
// is older than the running system.
func PickGeneration(gens []Generation, n int) (Generation, error) {
	if n > 0 {
		for _, g := range gens {
			if g.Number == n {
				return g, nil
			}
		}
		return Generation{}, fmt.Errorf("there is no generation %d (it may have been garbage-collected); see the list above", n)
	}
	cur := -1
	for _, g := range gens {
		if g.Running {
			cur = g.Number
			break
		}
	}
	for _, g := range gens {
		if (cur < 0 || g.Number < cur) && !g.Running {
			return g, nil
		}
	}
	return Generation{}, fmt.Errorf("there is no earlier generation to go back to")
}
