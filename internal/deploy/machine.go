package deploy

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gennix/internal/release"
	"gennix/internal/remote"
)

// Machine is what the guards and the preview need to know about the machine
// that is deployed to: this one (read directly) or another one (read over
// SSH in one connection, see probeScript).
type Machine struct {
	Remote remote.Target // "" for this machine

	Running, Default, Booted string // store paths
	Revision                 string // gennix's label of the running system
	StateVersion             string // the running system's stateVersion, if gennix recorded it
	// Links: real paths of the running and booted systems' kernel files (status only)
	Links map[string]string

	EFI       bool
	Platform  string // e.g. x86_64-linux
	CPUVendor string
	users     map[string]bool
	devices   map[string]bool
	BootFree  int64 // bytes free in /boot; -1 unknown
	StoreFree int64 // bytes free in /nix/store; -1 unknown (remote only)

	// remote only
	Channel        string   // root's nixos channel (the nixpkgs a channel configuration builds with there)
	ChannelRelease string   // the NixOS release it is (nixos-26.11.1344.c8885d2a398f), if it is one
	RootKeys       []string // keys root accepts now (both authorized_keys files)
	HomeKeys       []string // of those, the ones in /root/.ssh/authorized_keys
	cur            *sysView // the running system, for the preview
	other          *sysView // another system read with it (a generation to go back to)
}

// UserExists: the account exists on the machine.
func (m *Machine) UserExists(name string) bool {
	if m.users != nil {
		return m.users[name]
	}
	return userExists(name)
}

// DeviceExists: the disk or partition exists on the machine.
func (m *Machine) DeviceExists(dev string) bool {
	if m.devices != nil {
		return m.devices[dev]
	}
	_, err := os.Stat(dev)
	return err == nil
}

// Where names the machine in messages.
func (m *Machine) Where() string {
	if m.Remote == "" {
		return "this machine"
	}
	return m.Remote.Host()
}

// ThisMachine describes the machine gennix runs on.
func ThisMachine() *Machine {
	m := &Machine{
		Running: realpath("/run/current-system"), Default: realpath(systemProfile), Booted: realpath("/run/booted-system"),
		Platform: hostPlatform(), CPUVendor: cpuVendor(), BootFree: -1, StoreFree: -1,
	}
	m.Revision = Revision("/run/current-system")
	m.StateVersion = RunningStateVersion()
	_, err := os.Stat("/sys/firmware/efi")
	m.EFI = err == nil
	var st syscall.Statfs_t
	if syscall.Statfs("/boot", &st) == nil {
		m.BootFree = int64(st.Bavail) * int64(st.Bsize)
	}
	return m
}

// viewFunc reads one system for the preview: `view <prefix> <system>` prints
// its kernel, units, software and SSH access, each line led by prefix.
const viewFunc = `
view() {
  p=$1; s=$2
  echo "${p}kernel $(readlink -f $s/kernel)"; echo "${p}initrd $(readlink -f $s/initrd)"
  echo "${p}iface $(cat $s/init-interface-version 2>/dev/null)"
  sed "s/^/${p}inhib /" $s/switch-inhibitors 2>/dev/null
  for u in $s/etc/systemd/system/*; do
    n=${u##*/}
    case $n in *.wants|*.requires|*.d) continue;; esac
    echo "${p}unit $n $(readlink -f $u)"
    grep -ohE '/nix/store/[0-9a-z]{32}-[A-Za-z][A-Za-z0-9+_.-]*' "$u" 2>/dev/null | sort -u | sed "s|^|${p}ustore $n |"
  done
  nix-store --query --references "$(readlink -f $s/sw)" | sed "s/^/${p}pkg /"
  { [ -e $s/etc/systemd/system/sshd.service ] || [ -e $s/etc/systemd/system/sshd.socket ]; } && echo "${p}sshd yes"
  sed "s/^/${p}rootkey /" $s/etc/ssh/authorized_keys.d/root 2>/dev/null
  grep -iE '^[[:space:]]*(Port|PermitRootLogin)[[:space:]]' $s/etc/ssh/sshd_config 2>/dev/null | sed "s/^[[:space:]]*/${p}sshd_config /"
}
`

// probeScript reads everything about a remote machine in one connection.
// Arguments: devices to check.
const probeScript = viewFunc + `
cur=$(readlink -f /run/current-system)
echo "running $cur"
echo "default $(readlink -f /nix/var/nix/profiles/system)"
echo "booted $(readlink -f /run/booted-system)"
echo "revision $(cat $cur/gennix-revision 2>/dev/null)"
echo "statever $(cat $cur/gennix-state-version 2>/dev/null)"
[ -d /sys/firmware/efi ] && echo "efi yes"
echo "arch $(uname -m)"
echo "cpu $(sed -n 's/^vendor_id[[:space:]]*: //p' /proc/cpuinfo | head -n1)"
getent passwd | cut -d: -f1 | sed 's/^/user /'
for d in "$@"; do [ -e "$d" ] && echo "dev $d"; done
echo "bootfree $(df -B1 --output=avail /boot 2>/dev/null | tail -n1)"
echo "storefree $(df -B1 --output=avail /nix/store 2>/dev/null | tail -n1)"
ch=$(readlink -f /nix/var/nix/profiles/per-user/root/channels/nixos)
echo "channel $ch"
[ -n "$ch" ] && echo "chanrel nixos-$(cat $ch/.version 2>/dev/null)$(cat $ch/.version-suffix 2>/dev/null)"
cat /etc/ssh/authorized_keys.d/root 2>/dev/null | sed 's/^/key /'
cat /root/.ssh/authorized_keys 2>/dev/null | sed 's/^/homekey /'
echo "booted-kernel $(readlink -f /run/booted-system/kernel)"
echo "booted-initrd $(readlink -f /run/booted-system/initrd)"
view "" $cur
`

// RemoteMachine reads another machine over SSH. devices are the disks and
// partitions the new configuration needs (see Devices).
func RemoteMachine(ctx context.Context, t remote.Target, devices []string) (*Machine, error) {
	out, err := t.Script(ctx, probeScript, devices...)
	if err != nil {
		return nil, err
	}
	return parseProbe(t, out), nil
}

func parseProbe(t remote.Target, out []byte) *Machine {
	m := &Machine{Remote: t, users: map[string]bool{}, devices: map[string]bool{}, BootFree: -1, StoreFree: -1}
	cur, nw := newView(), newView()
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		k, v, _ := strings.Cut(sc.Text(), " ")
		if rest, ok := strings.CutPrefix(k, "new-"); ok {
			nw.take(rest, v)
			continue
		}
		if cur.take(k, v) {
			continue
		}
		switch k {
		case "running":
			m.Running, cur.path = v, v
		case "default":
			m.Default = v
		case "booted":
			m.Booted = v
		case "revision":
			m.Revision = v
		case "link":
			if m.Links == nil {
				m.Links = map[string]string{}
			}
			p, r, _ := strings.Cut(v, " ")
			m.Links[p] = r
		case "statever":
			m.StateVersion = v
		case "efi":
			m.EFI = true
		case "arch":
			m.Platform = v + "-linux"
		case "cpu":
			m.CPUVendor = v
		case "user":
			m.users[v] = true
		case "dev":
			m.devices[v] = true
		case "bootfree", "storefree":
			if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
				if k == "bootfree" {
					m.BootFree = n
				} else {
					m.StoreFree = n
				}
			}
		case "channel":
			m.Channel = v
		case "chanrel":
			if release.Find(v) == v {
				m.ChannelRelease = v
			}
		case "key":
			m.RootKeys = append(m.RootKeys, v)
		case "homekey":
			m.RootKeys = append(m.RootKeys, v)
			m.HomeKeys = append(m.HomeKeys, v)
		case "booted-kernel":
			cur.bootedKernel = v
		case "booted-initrd":
			cur.bootedInitrd = v
		}
	}
	m.cur = cur.done()
	if nw.path != "" || len(nw.units) > 0 {
		m.other = nw.done()
	}
	return m
}

func newView() *sysView {
	return &sysView{units: map[string]string{}, pkgs: map[string]string{}, stores: map[string]string{}}
}

// take reads one line of viewFunc's output; false: not a view line.
func (v *sysView) take(k, val string) bool {
	switch k {
	case "path":
		v.path = val
	case "kernel":
		v.kernel = val
	case "initrd":
		v.initrd = val
	case "iface":
		v.iface = val
	case "inhib":
		v.inhibLines = append(v.inhibLines, val)
	case "unit":
		n, p, _ := strings.Cut(val, " ")
		v.units[n] = p
	case "ustore":
		n, p, _ := strings.Cut(val, " ")
		v.stores[n] += p + "\n"
	case "pkg":
		v.addPkg(val)
	case "sshd":
		v.sshd = true
	case "rootkey":
		v.rootKeys = append(v.rootKeys, val)
	case "sshd_config":
		f := strings.Fields(val)
		if len(f) < 2 {
			break
		}
		switch strings.ToLower(f[0]) {
		case "port":
			if n, err := strconv.Atoi(f[1]); err == nil {
				v.sshPorts = append(v.sshPorts, n)
			}
		case "permitrootlogin":
			v.permitRoot = f[1]
		}
	default:
		return false
	}
	return true
}

func (v *sysView) done() *sysView {
	v.inhib = strings.TrimSpace(strings.Join(v.inhibLines, "\n"))
	if len(v.pkgs) == 0 {
		v.pkgs = nil // unknown, not "nothing installed"
	}
	return v
}

// Devices lists the disks and partitions a configuration's file systems and
// swap need.
func Devices(f *Facts) []string {
	var out []string
	for _, fs := range append(append([]FS{}, f.FileSystems...), f.SwapDevices...) {
		if d := deviceFor(fs); d != "" {
			out = append(out, d)
		}
	}
	return out
}

// keyID is a public key without its comment: type and base64.
func keyID(line string) string {
	f := strings.Fields(line)
	for i, w := range f {
		// options (from="…",command=…) come before the type
		if strings.HasPrefix(w, "ssh-") || strings.HasPrefix(w, "ecdsa-") || strings.HasPrefix(w, "sk-") {
			if i+1 < len(f) {
				return w + " " + f[i+1]
			}
		}
	}
	return ""
}

// OfferedKeys: the public keys this computer can log in with to t (the ssh
// agent's, and the identity files ssh would try, with NIX_SSHOPTS).
func OfferedKeys(ctx context.Context, t remote.Target) []string {
	var keys []string
	if out, err := exec.CommandContext(ctx, "ssh-add", "-L").Output(); err == nil {
		for _, l := range strings.Split(string(out), "\n") {
			if id := keyID(l); id != "" {
				keys = append(keys, id)
			}
		}
	}
	args := append([]string{"-G"}, strings.Fields(os.Getenv("NIX_SSHOPTS"))...)
	out, err := exec.CommandContext(ctx, "ssh", append(args, string(t))...).Output()
	if err != nil {
		return keys
	}
	home, _ := os.UserHomeDir()
	for _, l := range strings.Split(string(out), "\n") {
		k, v, ok := strings.Cut(l, " ")
		if !ok || k != "identityfile" {
			continue
		}
		if strings.HasPrefix(v, "~/") {
			v = filepath.Join(home, v[2:])
		}
		if b, err := os.ReadFile(v + ".pub"); err == nil {
			if id := keyID(string(b)); id != "" {
				keys = append(keys, id)
			}
		}
	}
	return keys
}

// SSHPort is the port ssh connects to t on.
func SSHPort(ctx context.Context, t remote.Target) int {
	args := append([]string{"-G"}, strings.Fields(os.Getenv("NIX_SSHOPTS"))...)
	out, err := exec.CommandContext(ctx, "ssh", append(args, string(t))...).Output()
	if err == nil {
		for _, l := range strings.Split(string(out), "\n") {
			if k, v, ok := strings.Cut(l, " "); ok && k == "port" {
				if n, err := strconv.Atoi(v); err == nil {
					return n
				}
			}
		}
	}
	return 22
}

// AccessGuards: after the deploy, can the administrator still reach the
// machine as root over SSH with the key used now? (A live switch that breaks
// it is switched back by the watchdog, since "keep" cannot arrive; a deploy
// for the next boot has no such net, so these block.)
func AccessGuards(f *Facts, m *Machine, offered []string, port int) []Finding {
	var out []Finding
	add := func(l Level, format string, a ...any) { out = append(out, Finding{l, fmt.Sprintf(format, a...)}) }
	s := f.SSH
	if !s.Enable {
		add(Block, "SSH is off in this configuration (services.openssh.enable): you could not deploy to %s again", m.Where())
		return out
	}
	switch s.PermitRootLogin {
	case "no", "forced-commands-only":
		add(Block, "root may not log in over SSH in this configuration (PermitRootLogin %q): you could not deploy to %s again", s.PermitRootLogin, m.Where())
		return out
	}
	// the key in use: one this computer offers that root accepts now
	now := map[string]bool{}
	for _, k := range m.RootKeys {
		now[keyID(k)] = true
	}
	var using []string
	for _, k := range offered {
		if now[k] {
			using = append(using, k)
		}
	}
	keep := map[string]bool{}
	for _, k := range s.RootKeys {
		keep[keyID(k)] = true
	}
	if s.KeysInHome {
		for _, k := range m.HomeKeys {
			keep[keyID(k)] = true
		}
	}
	switch {
	case len(using) == 0:
		add(Warn, "could not tell which key you log in to %s with (a certificate or a hardware key?); make sure root keeps it", m.Where())
	case !anyIn(using, keep) && s.RootKeyFiles > 0:
		add(Warn, "root's keys come partly from files (authorizedKeys.keyFiles) that gennix cannot read; make sure your key is in them")
	case !anyIn(using, keep):
		add(Block, "root would no longer accept your key on %s (it is not in users.users.root.openssh.authorizedKeys.keys): you could not deploy again", m.Where())
	default:
		add(OK, "you can still deploy to %s (SSH on, root accepts your key)", m.Where())
	}
	if len(s.Ports) > 0 && !containsInt(s.Ports, port) {
		add(Block, "SSH would listen on port %s, but you connect on port %d", joinInts(s.Ports), port)
	} else if s.Firewall && !s.OpenFirewall && !containsInt(s.AllowedTCPPorts, port) {
		var trusted []string // the loopback interface does not count: nobody deploys through it
		for _, i := range s.TrustedInterfaces {
			if i != "lo" {
				trusted = append(trusted, i)
			}
		}
		if len(trusted) > 0 {
			add(Warn, "the firewall does not open SSH (port %d) except on %s; fine if you reach %s that way", port, strings.Join(trusted, ", "), m.Where())
		} else {
			add(Risky, "the firewall would close SSH (port %d): you could not deploy to %s again", port, m.Where())
		}
	}
	return out
}

func anyIn(keys []string, set map[string]bool) bool {
	for _, k := range keys {
		if set[k] {
			return true
		}
	}
	return false
}

func containsInt(l []int, n int) bool {
	for _, x := range l {
		if x == n {
			return true
		}
	}
	return false
}

func joinInts(l []int) string {
	s := make([]string, len(l))
	for i, n := range l {
		s[i] = strconv.Itoa(n)
	}
	return strings.Join(s, ", ")
}

// me is the person deploying, for the lockout guards on this machine.
func me() string {
	u, _ := user.Current()
	if u == nil {
		return ""
	}
	return u.Username
}

// statusScript: what runs, boots next and booted, and gennix's label.
const statusScript = `
echo "running $(readlink -f /run/current-system)"
echo "default $(readlink -f /nix/var/nix/profiles/system)"
echo "booted $(readlink -f /run/booted-system)"
echo "revision $(cat /run/current-system/gennix-revision 2>/dev/null)"
for s in /run/current-system /run/booted-system; do
  r=$(readlink -f $s)
  for f in kernel initrd kernel-modules; do echo "link $r/$f $(readlink -f $r/$f)"; done
done
`

// RemoteStatus reads only what runs on another machine (for gennix status).
func RemoteStatus(ctx context.Context, t remote.Target) (*Machine, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := t.Script(ctx, statusScript)
	if err != nil {
		return nil, err
	}
	return parseProbe(t, out), nil
}
