package release

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// NixOS releases twice a year: YY.05 (end of May) and YY.11 (end of
// November). A release gets security fixes for seven months, until the end
// of June (YY.11) or December (YY.05); there is one month of overlap to move
// to the next one.

var version = regexp.MustCompile(`^(\d\d)\.(05|11)$`)

// Next is the release after ver: 26.11 → 27.05, 27.05 → 27.11. "" when ver
// is not a release version (unstable, 26.11pre…).
func Next(ver string) string {
	m := version.FindStringSubmatch(ver)
	if m == nil {
		return ""
	}
	yy, _ := strconv.Atoi(m[1])
	if m[2] == "05" {
		return fmt.Sprintf("%02d.11", yy)
	}
	return fmt.Sprintf("%02d.05", yy+1)
}

// EOL is the last day ver gets security fixes (zero for no release version).
func EOL(ver string) time.Time {
	m := version.FindStringSubmatch(ver)
	if m == nil {
		return time.Time{}
	}
	yy, _ := strconv.Atoi(m[1])
	if m[2] == "05" {
		return time.Date(2000+yy, time.December, 31, 0, 0, 0, 0, time.UTC)
	}
	return time.Date(2001+yy, time.June, 30, 0, 0, 0, 0, time.UTC)
}

// Due is roughly when ver comes out.
func Due(ver string) string {
	m := version.FindStringSubmatch(ver)
	if m == nil {
		return ""
	}
	month := "May"
	if m[2] == "11" {
		month = "November"
	}
	return month + " 20" + m[1]
}

// Version is the NixOS version of a release name: nixos-26.11.937.dd3… → 26.11.
func Version(rel string) string {
	if m := name.FindStringSubmatch(rel); m != nil {
		return m[1]
	}
	return ""
}

// ChannelBase is where NixOS publishes its channels: channels.nixos.org, or
// a mirror of it in GENNIX_CHANNELS (also used by the VM tests).
var ChannelBase = channelBase()

func channelBase() string {
	if b := strings.TrimRight(os.Getenv("GENNIX_CHANNELS"), "/"); b != "" {
		return b
	}
	return "https://channels.nixos.org"
}

// ErrNotOut: the channel does not exist (yet).
var ErrNotOut = fmt.Errorf("not released")

// Resolve asks which release a channel points at now (one small request):
// nixos-26.11 → nixos-26.11.1344.c8885d2a398f and the URL of its files.
func Resolve(ctx context.Context, channel string) (rel, url string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "HEAD", ChannelBase+"/"+channel, nil)
	req.Header.Set("User-Agent", "gennix")
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("could not ask channels.nixos.org: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", "", ErrNotOut
	}
	loc := resp.Header.Get("Location")
	rel = Find(path.Base(loc))
	// https, or plain http from a mirror that is itself plain http (a test)
	secure := strings.HasPrefix(loc, "https://") || strings.HasPrefix(ChannelBase, "http://") && strings.HasPrefix(loc, "http://")
	if resp.StatusCode/100 != 3 || rel == "" || !secure {
		return "", "", fmt.Errorf("channels.nixos.org gave an unexpected answer for %s (%s)", channel, resp.Status)
	}
	return rel, strings.TrimRight(loc, "/"), nil
}

// Fetch downloads the NixOS code of a release (its nixexprs.tar.xz, about
// 50 MB) into the Nix store and returns its path, named after the release so
// Find recognises it. Nothing else changes.
func Fetch(ctx context.Context, url, rel string) (string, error) {
	out, err := exec.CommandContext(ctx, "nix-prefetch-url", "--unpack", "--print-path", "--name", rel, url+"/nixexprs.tar.xz").Output()
	if err != nil {
		msg := err.Error()
		if ee, ok := err.(*exec.ExitError); ok {
			msg = strings.TrimSpace(string(ee.Stderr))
		}
		return "", fmt.Errorf("downloading %s failed: %s", rel, msg)
	}
	lines := strings.Fields(string(out))
	if len(lines) != 2 || !strings.HasPrefix(lines[1], "/nix/store/") {
		return "", fmt.Errorf("downloading %s gave no store path", rel)
	}
	return lines[1], nil
}
