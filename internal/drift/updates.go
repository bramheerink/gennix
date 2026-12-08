package drift

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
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
}

// UpdateTTL: how long the answer about the newest release is reused.
var UpdateTTL = 6 * time.Hour

// ChannelBase is where NixOS publishes its channels (a variable for tests).
var ChannelBase = "https://channels.nixos.org"

// ChannelUpdate: for a channel configuration, nixpkgs is a channel folder
// (…/nixos-26.11.937.dd3cfcafd316/nixos) that names its version and revision.
func ChannelUpdate(ctx context.Context, nixpkgs string) (*Update, error) {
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
	return compareRelease(ctx, ch, rev, "sudo nix-channel --update, then rebuild")
}

// FlakeUpdate: the nixpkgs input of a flake's lock file, when it follows a
// NixOS release branch (github:NixOS/nixpkgs/nixos-26.11).
func FlakeUpdate(ctx context.Context, dir string) (*Update, error) {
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
	return compareRelease(ctx, n.Original.Ref, n.Locked.Rev, "nix flake update, then rebuild")
}

func compareRelease(ctx context.Context, ch, rev, how string) (*Update, error) {
	latest, err := latestRelease(ctx, ch)
	if err != nil {
		return nil, err
	}
	// nixos-26.11 and nixos-26.11-small look the same from here; the -small
	// channel releases more often. Being on the newest of either is current.
	if latest != rev && !strings.HasSuffix(ch, "-small") {
		if small, err := latestRelease(ctx, ch+"-small"); err == nil && small == rev {
			return &Update{Channel: ch + "-small", Have: rev, Latest: small, How: how}, nil
		}
	}
	return &Update{Channel: ch, Have: rev, Latest: latest, Available: latest != rev, How: how}, nil
}

// latestRelease asks channels.nixos.org for the revision of the newest
// release of a channel (one small request, cached).
func latestRelease(ctx context.Context, ch string) (string, error) {
	key := "release:" + ch
	mu.Lock()
	cache := loadCache()
	mu.Unlock()
	if e, ok := cache[key]; ok && time.Since(e.At) < UpdateTTL {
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
