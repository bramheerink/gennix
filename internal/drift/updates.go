package drift

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gennix/internal/release"
)

// Update says whether a newer NixOS release exists than the nixpkgs the
// configuration builds with. Nothing on NixOS updates by itself: a channel
// is updated with nix-channel --update, a flake with nix flake update.
type Update struct {
	Channel   string `json:"channel"`   // e.g. nixos-26.11
	Have      string `json:"have"`      // nixpkgs revision in use
	Latest    string `json:"latest"`    // newest released revision of the channel
	Available bool   `json:"available"` // Have is not the newest release
	How       string `json:"how"`       // the command that updates
	// Next: the next NixOS release, when it is out (27.05 while on 26.11)
	Next string `json:"next,omitempty"`
	// EOL: the last day this release gets security fixes (2027-06-30)
	EOL string `json:"eol,omitempty"`
}

// UpdateTTL: how long the answer about the newest release is reused.
var UpdateTTL = 6 * time.Hour

// ChannelBase is where NixOS publishes its channels (a variable for tests).
var ChannelBase = release.ChannelBase

// ChannelUpdate: for a channel configuration, nixpkgs is a channel folder
// (…/nixos-26.11.937.dd3cfcafd316/nixos) that names its version and revision.
// fresh: ask channels.nixos.org again instead of reusing an answer.
func ChannelUpdate(ctx context.Context, nixpkgs string, fresh bool) (*Update, error) {
	rev := readTrim(filepath.Join(nixpkgs, ".git-revision"))
	ver := readTrim(filepath.Join(nixpkgs, ".version"))
	suffix := readTrim(filepath.Join(nixpkgs, ".version-suffix"))
	if rev == "" || ver == "" {
		return nil, fmt.Errorf("%s does not say which NixOS release it is", nixpkgs)
	}
	// 26.11 → nixos-26.11; a pre-release (26.11pre…) is nixos-unstable. The
	// -small variants cannot be told apart from here; they release more often.
	ch := "nixos-" + ver
	if strings.Contains(suffix, "pre") {
		ch = "nixos-unstable"
	}
	return compareRelease(ctx, ch, rev, "sudo nix-channel --update, then rebuild", fresh)
}

// FlakeUpdate: the nixpkgs input of a flake's lock file, when it follows a
// NixOS release branch (github:NixOS/nixpkgs/nixos-26.11).
func FlakeUpdate(ctx context.Context, dir string, fresh bool) (*Update, error) {
	b, err := os.ReadFile(filepath.Join(dir, "flake.lock"))
	if err != nil {
		return nil, err
	}
	var lock struct {
		Root  string `json:"root"`
		Nodes map[string]struct {
			Inputs map[string]any `json:"inputs"`
			Locked struct {
				Rev string `json:"rev"`
			} `json:"locked"`
			Original struct {
				Owner, Repo, Ref string
			} `json:"original"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(b, &lock); err != nil {
		return nil, err
	}
	name, _ := lock.Nodes[lock.Root].Inputs["nixpkgs"].(string)
	n, ok := lock.Nodes[name]
	if !ok || n.Original.Repo != "nixpkgs" || !strings.HasPrefix(n.Original.Ref, "nixos-") && !strings.HasPrefix(n.Original.Ref, "nixpkgs-") {
		return nil, fmt.Errorf("the flake's nixpkgs does not follow a NixOS release branch")
	}
	return compareRelease(ctx, n.Original.Ref, n.Locked.Rev, "nix flake update, then rebuild", fresh)
}

func compareRelease(ctx context.Context, ch, rev, how string, fresh bool) (*Update, error) {
	latest, err := latestRelease(ctx, ch, fresh)
	if err != nil {
		return nil, err
	}
	// a remembered answer that differs from what is in use may only be older
	// (after an update, or nix-channel --update): ask again before claiming
	// that something newer is out. Offline the remembered answer stands.
	if latest != rev && !fresh {
		if now, err := latestRelease(ctx, ch, true); err == nil {
			latest = now
		}
	}
	// nixos-26.11 and nixos-26.11-small look the same from here; the -small
	// channel releases more often. Being on the newest of either is current.
	if latest != rev && !strings.HasSuffix(ch, "-small") {
		if small, err := latestRelease(ctx, ch+"-small", true); err == nil && small == rev {
			return &Update{Channel: ch + "-small", Have: rev, Latest: small, How: how}, nil
		}
	}
	return nextRelease(ctx, fresh, &Update{Channel: ch, Have: rev, Latest: latest, Available: latest != rev, How: how}), nil
}

var releaseChannel = regexp.MustCompile(`^(nixos-|nixpkgs-)(\d\d\.\d\d)(-small)?$`)

// nextRelease fills in the end of support and whether the next release is out.
func nextRelease(ctx context.Context, fresh bool, u *Update) *Update {
	m := releaseChannel.FindStringSubmatch(u.Channel)
	if m == nil {
		return u
	}
	if e := release.EOL(m[2]); !e.IsZero() {
		u.EOL = e.Format("2006-01-02")
	}
	if n := release.Next(m[2]); n != "" {
		if _, err := latestRelease(ctx, m[1]+n+m[3], fresh); err == nil {
			u.Next = n
		}
	}
	return u
}

// latestRelease asks channels.nixos.org for the revision of the newest
// release of a channel (one small request, cached).
func latestRelease(ctx context.Context, ch string, fresh bool) (string, error) {
	key := "release:" + ch
	mu.Lock()
	cache := loadCache()
	mu.Unlock()
	if e, ok := cache[key]; ok && !fresh && time.Since(e.At) < UpdateTTL {
		if e.Path == "-" {
			return "", fmt.Errorf("channels.nixos.org does not know the channel %s", ch)
		}
		return e.Path, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ChannelBase+"/"+ch+"/git-revision", nil)
	req.Header.Set("User-Agent", "nixos-uptodate")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("could not ask channels.nixos.org: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
	rev := strings.TrimSpace(string(body))
	if resp.StatusCode == http.StatusNotFound {
		// remembered too: a release that is not out yet is asked about again
		// after UpdateTTL, not on every status
		mu.Lock()
		cache = loadCache()
		cache[key] = entry{Path: "-", At: time.Now()}
		saveCache(cache)
		mu.Unlock()
	}
	if resp.StatusCode != 200 || len(rev) != 40 {
		return "", fmt.Errorf("channels.nixos.org does not know the channel %s", ch)
	}
	mu.Lock()
	cache = loadCache()
	cache[key] = entry{Path: rev, At: time.Now()}
	saveCache(cache)
	mu.Unlock()
	return rev, nil
}

func readTrim(p string) string {
	b, _ := os.ReadFile(p)
	return strings.TrimSpace(string(b))
}
