package deploy

import (
	"context"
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

	"gennix/internal/remote"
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

// generationsScript lists another machine's system generations: number,
// time of the link, system, NixOS version, kernel and gennix's label.
const generationsScript = `
cur=$(readlink -f /run/current-system)
def=$(readlink /nix/var/nix/profiles/system)
echo "running $cur"
for l in /nix/var/nix/profiles/system-*-link; do
  p=$(readlink -f "$l") && [ -e "$p" ] || continue
  n=${l##*/system-}; n=${n%-link}
  r=$(cat $p/gennix-revision 2>/dev/null)
  [ -n "$r" ] || r=$($p/sw/bin/nixos-version --json 2>/dev/null | sed -n 's/.*"configurationRevision":"\([^"]*\)".*/\1/p')
  d=; [ "${l##*/}" = "$def" ] && d=default
  printf 'gen\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$n" "$(stat -c %Y "$l")" "$p" "$(cat $p/nixos-version 2>/dev/null)" "$(readlink -f $p/kernel)" "$r" "$d"
done
`

// storePath: what another machine reports as a system must be a store path.
var storePath = regexp.MustCompile(`^/nix/store/[0-9a-z]{32}-[A-Za-z0-9+_.?=-]+$`)

// RemoteGenerations lists another machine's system generations, newest first.
// Everything it reports is checked or cleaned: it is shown in this terminal.
func RemoteGenerations(ctx context.Context, t remote.Target) ([]Generation, error) {
	out, err := t.Script(ctx, generationsScript)
	if err != nil {
		return nil, err
	}
	return parseGenerations(out), nil
}

func parseGenerations(out []byte) []Generation {
	running := ""
	var gens []Generation
	for _, l := range strings.Split(string(out), "\n") {
		if r, ok := strings.CutPrefix(l, "running "); ok {
			running = r
			continue
		}
		f := strings.Split(l, "\t")
		if len(f) != 8 || f[0] != "gen" || !storePath.MatchString(f[3]) {
			continue
		}
		n, err := strconv.Atoi(f[1])
		if err != nil || n <= 0 {
			continue
		}
		g := Generation{Number: n, Path: f[3], NixOS: printable(f[4]), Revision: printable(f[6]), Default: f[7] == "default", Running: f[3] == running}
		if s, err := strconv.ParseInt(f[2], 10, 64); err == nil {
			g.When = time.Unix(s, 0)
		}
		if i := strings.Index(filepath.Base(filepath.Dir(f[5])), "-linux-"); i >= 0 {
			g.Kernel = printable(filepath.Base(filepath.Dir(f[5]))[i+len("-linux-"):])
		}
		gens = append(gens, g)
	}
	sort.Slice(gens, func(i, j int) bool { return gens[i].Number > gens[j].Number })
	return gens
}

// printable drops control characters (another machine must not be able to
// send terminal escapes) and bounds the length.
func printable(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r >= 0x80 && r < 0xa0 {
			return -1
		}
		return r
	}, s)
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

// RemotePreview compares a system that is already on m (an earlier
// generation) with what runs there, reading it there. It also returns
// whether the administrator can still reach m as root after switching to it.
func RemotePreview(ctx context.Context, m *Machine, sys string, offered []string, port int) (Preview, []Finding, error) {
	if sys == m.Running {
		return Preview{AlreadyRunning: true}, nil, nil
	}
	if !storePath.MatchString(sys) {
		return Preview{}, nil, fmt.Errorf("%q is not a system", sys)
	}
	out, err := m.Remote.Script(ctx, viewFunc+`[ -e "$1/nixos-version" ] || { echo "gennix: $1 is not a system there" >&2; exit 3; }
view new- "$1"`, sys)
	if err != nil {
		return Preview{}, nil, err
	}
	nw := parseProbe(m.Remote, out).other
	if nw == nil {
		return Preview{}, nil, fmt.Errorf("could not read %s on %s", sys, m.Where())
	}
	nw.path = sys
	return makePreview(m.cur, nw), systemAccess(m, nw, offered, port), nil
}

// systemAccess: AccessGuards for a system that is already built (an earlier
// generation), read from its files instead of from a configuration.
func systemAccess(m *Machine, nw *sysView, offered []string, port int) []Finding {
	f := &Facts{}
	f.SSH.Enable, f.SSH.PermitRootLogin, f.SSH.Ports = nw.sshd, nw.permitRoot, nw.sshPorts
	f.SSH.RootKeys, f.SSH.KeysInHome = nw.rootKeys, true
	// the firewall cannot be read from the files; the trial catches it (keep
	// cannot arrive, so the machine switches back)
	f.SSH.OpenFirewall = true
	return AccessGuards(f, m, offered, port)
}
