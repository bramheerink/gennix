package optindex

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestOptionRanking holds option search to what a newcomer means: the option
// that does the thing comes first or near it, not an obscure setting that
// happens to contain the word. Runs against the cached option catalogue.
func TestOptionRanking(t *testing.T) {
	channel := os.Getenv("GENNIX_CHANNEL")
	if channel == "" {
		channel = "nixos-26.11"
	}
	ix, err := Load(channel)
	if err != nil {
		t.Skipf("no cached option catalogue for %s: %v", channel, err)
	}
	inTop := func(q string, n int, want ...string) {
		t.Helper()
		var got []string
		for _, o := range ix.Search(q, n) {
			got = append(got, o.Name)
		}
		for _, w := range want {
			for _, g := range got {
				if g == w || strings.HasSuffix(w, ".*") && strings.HasPrefix(g, strings.TrimSuffix(w, "*")) {
					return
				}
			}
		}
		t.Errorf("%q: none of %v in the top %d: %v", q, want, n, got)
	}
	inTop("ssh server", 1, "services.openssh.enable")
	inTop("fingerprint", 2, "services.fprintd.enable")
	inTop("time zone", 1, "time.timeZone")
	inTop("hostname", 1, "networking.hostName")
	inTop("printer", 2, "services.printing.enable")
	inTop("automatic updates", 1, "system.autoUpgrade.enable")
	inTop("bluetooth", 1, "hardware.bluetooth.enable")
	inTop("steam", 1, "programs.steam.enable")
	inTop("docker", 1, "virtualisation.docker.enable")
	inTop("firewall", 1, "networking.firewall.enable")
	inTop("keyboard layout", 3, "services.xserver.xkb.layout", "console.keyMap")
	inTop("garbage collection", 3, "nix.gc.automatic")
	inTop("sound", 2, "services.pipewire.enable")
	inTop("wifi", 2, "networking.networkmanager.enable", "networking.wireless.enable")
	inTop("desktop", 3, "services.desktopManager.gnome.enable", "services.desktopManager.plasma6.enable")
	inTop("flatpak", 1, "services.flatpak.enable")
	inTop("swap", 2, "zramSwap.enable", "swapDevices")
	inTop("virtual machine", 3, "virtualisation.libvirtd.enable", "programs.virt-manager.enable")

	start := time.Now()
	for _, q := range []string{"s", "ss", "ssh", "ssh ", "ssh s", "ssh se", "ssh server"} {
		ix.Search(q, 300)
	}
	if per := time.Since(start) / 7; per > 60*time.Millisecond && !raceDetector {
		t.Errorf("option search takes %v per letter", per)
	} else {
		t.Logf("%v per typed letter over %d options", per, len(ix.Opts))
	}
}
