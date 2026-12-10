package deploy

import (
	"strings"
	"testing"
)

const nucKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIEXtmg4R6qOhRcJ5AJRJg5YARqgSf53vyYYilDo/PD59"

func TestParseProbe(t *testing.T) {
	out := `running /nix/store/aaa-nixos-system
default /nix/store/aaa-nixos-system
booted /nix/store/bbb-nixos-system
revision gennix:nuc:58c44923
statever 25.05
efi yes
arch x86_64
cpu GenuineIntel
user root
user aph
dev /dev/disk/by-uuid/1234
bootfree 123456
channel /nix/store/ccc-nixos-26.11/nixos
chanrel nixos-26.11.1344.c8885d2a398f
key ` + nucKey + ` deploy
homekey command="x" ssh-ed25519 AAAAOTHER home
cur-kernel /nix/store/k1/bzImage
iface systemd
unit sshd.service /nix/store/u1-unit-sshd.service
ustore postgresql.service /nix/store/0123456789abcdfghijklmnpqrsvwxyz-postgresql-15.8
unit postgresql.service /nix/store/u2-unit-postgresql.service
pkg /nix/store/0123456789abcdfghijklmnpqrsvwxyz-htop-3.4.1
`
	m := parseProbe("root@nuc", []byte(out))
	if m.Running != "/nix/store/aaa-nixos-system" || m.Booted != "/nix/store/bbb-nixos-system" || m.Revision != "gennix:nuc:58c44923" {
		t.Errorf("systems: %+v", m)
	}
	if !m.EFI || m.Platform != "x86_64-linux" || m.CPUVendor != "GenuineIntel" || m.BootFree != 123456 || m.StateVersion != "25.05" {
		t.Errorf("hardware: %+v", m)
	}
	if !m.UserExists("aph") || m.UserExists("bob") || !m.DeviceExists("/dev/disk/by-uuid/1234") || m.DeviceExists("/dev/sda1") {
		t.Errorf("users or devices wrong")
	}
	if m.ChannelRelease != "nixos-26.11.1344.c8885d2a398f" || len(m.RootKeys) != 2 || len(m.HomeKeys) != 1 {
		t.Errorf("channel/keys: %q %v %v", m.ChannelRelease, m.RootKeys, m.HomeKeys)
	}
	if m.cur.pkgs["htop"] != "3.4.1" || m.cur.units["sshd.service"] == "" || !strings.Contains(m.cur.unitText("postgresql.service"), "postgresql-15.8") {
		t.Errorf("view: %+v", m.cur)
	}
	// a channel that is not a release is not trusted to be one
	if parseProbe("root@nuc", []byte("chanrel nixos-$(evil)\n")).ChannelRelease != "" {
		t.Error("a made-up release name was accepted")
	}
}

func TestAccessGuards(t *testing.T) {
	m := &Machine{Remote: "root@nuc", RootKeys: []string{nucKey + " deploy"}}
	f := &Facts{}
	f.SSH.Enable, f.SSH.RootKeys, f.SSH.Ports, f.SSH.OpenFirewall, f.SSH.Firewall = true, []string{nucKey + " other comment"}, []int{22}, true, true
	offered := []string{nucKey}
	level := func(fs []Finding) Level {
		worst := OK
		for _, x := range fs {
			worst = max(worst, x.Level)
		}
		return worst
	}
	if l := level(AccessGuards(f, m, offered, 22)); l != OK {
		t.Errorf("fine config: %v", AccessGuards(f, m, offered, 22))
	}
	g := *f
	g.SSH.RootKeys = nil
	if l := level(AccessGuards(&g, m, offered, 22)); l != Block {
		t.Errorf("key removed: level %v", l)
	}
	// the key also in /root/.ssh/authorized_keys, which NixOS reads too
	m2 := *m
	m2.HomeKeys = []string{nucKey}
	g.SSH.KeysInHome = true
	if l := level(AccessGuards(&g, &m2, offered, 22)); l != OK {
		t.Errorf("key in root's home: level %v", l)
	}
	g = *f
	g.SSH.Enable = false
	if l := level(AccessGuards(&g, m, offered, 22)); l != Block {
		t.Errorf("ssh off: level %v", l)
	}
	g = *f
	g.SSH.PermitRootLogin = "no"
	if l := level(AccessGuards(&g, m, offered, 22)); l != Block {
		t.Errorf("no root login: level %v", l)
	}
	g = *f
	g.SSH.Ports = []int{2222}
	if l := level(AccessGuards(&g, m, offered, 22)); l != Block {
		t.Errorf("other port: level %v", l)
	}
	g = *f
	g.SSH.OpenFirewall, g.SSH.TrustedInterfaces = false, []string{"lo"}
	if l := level(AccessGuards(&g, m, offered, 22)); l != Risky {
		t.Errorf("firewall closed: level %v", l)
	}
	g.SSH.TrustedInterfaces = []string{"lo", "tailscale0"}
	if l := level(AccessGuards(&g, m, offered, 22)); l != Warn {
		t.Errorf("firewall open on tailscale: level %v", l)
	}
	// which key is used cannot be told: warn, never pass silently
	if l := level(AccessGuards(f, m, nil, 22)); l != Warn {
		t.Errorf("unknown key: level %v", l)
	}
}

func TestRemoteGuardsSkipLocalAccount(t *testing.T) {
	m := &Machine{Remote: "root@nuc", users: map[string]bool{"root": true}, devices: map[string]bool{}, Platform: "x86_64-linux", EFI: true}
	f := &Facts{HostPlatform: "x86_64-linux"}
	f.Loader.SystemdBoot = true
	for _, x := range Guards(f, m) {
		if x.Level != OK {
			t.Errorf("unexpected finding on a remote machine without the local user: %s", x)
		}
	}
}
