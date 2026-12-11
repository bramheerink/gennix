package workspace

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// Copy copies src to dir (which must be empty or not exist), skipping .git.
// Symbolic links are followed (dotfile setups often link configuration.nix
// into /etc/nixos), so the copy holds real files; a link that points nowhere
// or into a loop is an error rather than a silently missing file.
//
// Links that lead outside src are only followed when outside is set (your own
// system, e.g. a dotfiles setup); in someone else's code they could reach
// any file on this machine. A copy is limited to maxCopy bytes.
func Copy(src, dir string, outside bool) (copied []string, err error) {
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		return nil, fmt.Errorf("%s already exists and is not empty", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	root, err := filepath.EvalSymlinks(src)
	if err != nil {
		return nil, err
	}
	c := &copier{root: root, outside: outside, seen: map[string]bool{}}
	err = c.tree(src, dir, "", &copied)
	return copied, err
}

const maxCopy = 256 << 20

type copier struct {
	root    string
	outside bool
	seen    map[string]bool
	size    int64
}

func (c *copier) inside(real string) bool {
	return real == c.root || strings.HasPrefix(real, c.root+string(filepath.Separator))
}

func (c *copier) tree(src, dst, rel string, copied *[]string) error {
	real, err := filepath.EvalSymlinks(src)
	if err != nil {
		return fmt.Errorf("%s: a link that points nowhere (%w)", src, err)
	}
	if c.seen[real] {
		return fmt.Errorf("%s: a link that loops back into the configuration", src)
	}
	c.seen[real] = true
	defer delete(c.seen, real)
	entries, err := os.ReadDir(real)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if name == ".git" {
			continue
		}
		from, to, r := filepath.Join(real, name), filepath.Join(dst, name), filepath.Join(rel, name)
		st, err := os.Stat(from) // follows links
		if err != nil {
			return fmt.Errorf("%s: a link that points nowhere (%w)", from, err)
		}
		if r, err := filepath.EvalSymlinks(from); err != nil || (!c.outside && !c.inside(r)) {
			return fmt.Errorf("%s is a link to %s, outside the configuration; it was not copied (a configuration from someone else must not reach other files on this machine)", filepath.Join(rel, name), r)
		}
		switch {
		case st.IsDir():
			if err := os.MkdirAll(to, 0o755); err != nil {
				return err
			}
			if err := c.tree(from, to, r, copied); err != nil {
				return err
			}
		case st.Mode().IsRegular():
			if c.size += st.Size(); c.size > maxCopy {
				return fmt.Errorf("%s: more than %d MB, too large to be a configuration", src, maxCopy>>20)
			}
			if err := copyFile(from, to, st.Mode().Perm()); err != nil {
				return err
			}
			*copied = append(*copied, r)
		}
	}
	return nil
}

func copyFile(from, to string, mode os.FileMode) error {
	in, err := os.Open(from)
	if err != nil {
		return fmt.Errorf("%s: %w", from, err)
	}
	defer in.Close()
	if mode&0o077 == 0 { // keep private files private
		mode = 0o600
	} else {
		mode = 0o644
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

var wgKey = regexp.MustCompile(`^[A-Za-z0-9+/]{43}=\s*$`)

// SecretLike reports whether a file looks like a secret that does not belong
// in a version history (which may end up on GitHub): private keys and the
// like. Nix files are never treated as secrets: the configuration needs them.
func SecretLike(name string, content []byte) bool {
	base := strings.ToLower(filepath.Base(name))
	if strings.HasSuffix(base, ".nix") || strings.HasSuffix(base, ".pub") {
		return false
	}
	for _, s := range []string{".key", ".pem", ".p12", ".pfx", ".jks", ".keytab"} {
		if strings.HasSuffix(base, s) {
			return true
		}
	}
	for _, s := range []string{"id_rsa", "id_ed25519", "id_ecdsa", "id_dsa", ".env", "private", "password", "passwd", "secret", "token"} {
		if strings.HasPrefix(base, s) || strings.Contains(base, s) {
			// encrypted secrets (sops, age, agenix) are meant to be versioned
			if bytes.Contains(content, []byte("sops:")) || bytes.Contains(content, []byte("age-encryption.org")) || strings.HasSuffix(base, ".age") {
				return false
			}
			return true
		}
	}
	if bytes.Contains(content, []byte("PRIVATE KEY-----")) {
		return true
	}
	return wgKey.Match(content)
}

// ignoreSecrets lists the secret-looking files below dir in dir/.gitignore,
// so they stay on this machine and out of the history. It returns them.
func ignoreSecrets(dir string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.IsDir() && d.Name() == ".git" {
				return filepath.SkipDir
			}
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		b, _ := readHead(p, 64<<10)
		if SecretLike(p, b) {
			os.Chmod(p, 0o600) // readable by you only
			rel, _ := filepath.Rel(dir, p)
			found = append(found, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil || len(found) == 0 {
		return found, err
	}
	gi := filepath.Join(dir, ".gitignore")
	old, _ := os.ReadFile(gi)
	have := map[string]bool{}
	for _, l := range strings.Split(string(old), "\n") {
		have[strings.TrimSpace(l)] = true
	}
	var add strings.Builder
	if len(old) > 0 && !bytes.HasSuffix(old, []byte("\n")) {
		add.WriteString("\n")
	}
	if !have["# secrets: kept on this machine, not in the version history"] {
		add.WriteString("# secrets: kept on this machine, not in the version history\n")
	}
	for _, f := range found {
		if !have["/"+f] {
			add.WriteString("/" + f + "\n")
		}
	}
	return found, os.WriteFile(gi, append(old, add.String()...), 0o644)
}

func readHead(p string, n int64) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, n))
}

func hasFile(c *object.Commit, prefix, rel string) bool {
	tree, err := c.Tree()
	if err != nil {
		return false
	}
	_, err = tree.File(path.Join(prefix, filepath.ToSlash(rel)))
	return err == nil
}

// Dirty lists the files below dir that differ from the latest version: hand
// edits, or the leftovers of an interrupted change.
func Dirty(dir string) ([]string, error) {
	r, _, prefix, err := open(dir)
	if err != nil {
		return nil, err
	}
	wt, err := r.Worktree()
	if err != nil {
		return nil, err
	}
	st, err := wt.Status()
	if err != nil {
		return nil, err
	}
	var out []string
	for p, s := range st {
		if !under(prefix, p) || strings.HasSuffix(p, ".gennix-tmp") {
			continue
		}
		if s.Worktree == git.Unmodified && s.Staging == git.Unmodified {
			continue
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, prefix), "/")
		out = append(out, rel)
	}
	sort.Strings(out)
	return out, nil
}

// Clean returns an error naming the unsaved files, if there are any. Every
// change gennix makes starts from a saved version, so a version holds exactly
// that change and undo never takes your own edits with it.
func Clean(dir string) error {
	d, err := Dirty(dir)
	if err != nil || len(d) == 0 {
		return err
	}
	shown := d
	if len(shown) > 5 {
		shown = append(shown[:5:5], fmt.Sprintf("… (%d more)", len(d)-5))
	}
	return fmt.Errorf("these files changed outside gennix (or by an interrupted change) and are not saved as a version: %s\n"+
		"Save them first with: gennix save \"what you changed\"   or throw them away with: gennix discard",
		strings.Join(shown, ", "))
}

// Save records every change below dir (for example your own hand edits) as a
// new version. Secret-looking files are kept out and returned.
func Save(dir, msg string) (secrets []string, err error) {
	gitMu.Lock()
	defer gitMu.Unlock()
	if secrets, err = ignoreSecrets(dir); err != nil {
		return secrets, err
	}
	d, err := Dirty(dir)
	if err != nil {
		return secrets, err
	}
	if len(d) == 0 {
		return secrets, fmt.Errorf("nothing to save: every file matches the latest version")
	}
	return secrets, commit(dir, msg)
}

// Discard throws away unsaved changes to files that are in the latest
// version (they get their saved content back). New files are not deleted;
// they are returned so the caller can mention them.
func Discard(dir string) (restored, untracked []string, err error) {
	gitMu.Lock()
	defer gitMu.Unlock()
	r, root, prefix, err := open(dir)
	if err != nil {
		return nil, nil, err
	}
	wt, err := r.Worktree()
	if err != nil {
		return nil, nil, err
	}
	st, err := wt.Status()
	if err != nil {
		return nil, nil, err
	}
	head, err := resolve(r, "HEAD")
	if err != nil {
		return nil, nil, err
	}
	tree, err := head.Tree()
	if err != nil {
		return nil, nil, err
	}
	staged := false
	for p, s := range st {
		if !under(prefix, p) || strings.HasSuffix(p, ".gennix-tmp") {
			continue
		}
		staged = staged || s.Staging != git.Unmodified && s.Staging != git.Untracked
		rel := strings.TrimPrefix(strings.TrimPrefix(p, prefix), "/")
		if s.Staging == git.Added && s.Worktree == git.Deleted {
			continue // staged by an interrupted change and gone again: the reset below drops it
		}
		if s.Worktree == git.Untracked {
			untracked = append(untracked, rel)
			continue
		}
		f, err := tree.File(p)
		if err != nil { // added to the index but never saved
			untracked = append(untracked, rel)
			continue
		}
		content, err := f.Contents()
		if err != nil {
			return restored, untracked, err
		}
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return restored, untracked, err
		}
		tmp := full + ".gennix-tmp"
		if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
			return restored, untracked, err
		}
		if err := os.Rename(tmp, full); err != nil {
			return restored, untracked, err
		}
		restored = append(restored, rel)
	}
	// the index may hold staged changes from an interrupted commit
	if staged || len(restored) > 0 {
		wt.Reset(&git.ResetOptions{Commit: head.Hash, Mode: git.MixedReset})
	}
	sort.Strings(restored)
	sort.Strings(untracked)
	return restored, untracked, nil
}

// Edit is one file that differs from the latest version, with how many
// lines it adds and removes.
type Edit struct {
	Path           string
	Kind           string // "changed", "new" or "deleted"
	Added, Removed int
	Binary         bool
}

func (e Edit) String() string {
	switch {
	case e.Binary:
		return e.Path + " (" + e.Kind + ", not text)"
	case e.Kind == "new":
		return fmt.Sprintf("%s (new, %s)", e.Path, lines(e.Added))
	case e.Kind == "deleted":
		return fmt.Sprintf("%s (deleted, %s)", e.Path, lines(e.Removed))
	}
	return fmt.Sprintf("%s (+%d −%d)", e.Path, e.Added, e.Removed)
}

// Edits describes the unsaved files (see Dirty): what kind of change, and
// the lines added and removed (counted as lines, ignoring their order).
func Edits(dir string) ([]Edit, error) {
	d, err := Dirty(dir)
	if err != nil || len(d) == 0 {
		return nil, err
	}
	r, _, prefix, err := open(dir)
	if err != nil {
		return nil, err
	}
	var tree *object.Tree
	if ref, err := r.Head(); err == nil {
		if c, err := r.CommitObject(ref.Hash()); err == nil {
			tree, _ = c.Tree()
		}
	}
	var out []Edit
	for _, rel := range d {
		e := Edit{Path: rel}
		var old, cur []byte
		hasOld := false
		if tree != nil {
			if f, err := tree.File(path.Join(prefix, filepath.ToSlash(rel))); err == nil {
				if s, err := f.Contents(); err == nil {
					old, hasOld = []byte(s), true
				}
			}
		}
		b, rerr := readHead(filepath.Join(dir, rel), 4<<20)
		cur = b
		switch {
		case !hasOld:
			e.Kind = "new"
		case rerr != nil:
			e.Kind = "deleted"
		default:
			e.Kind = "changed"
		}
		if bytes.IndexByte(old, 0) >= 0 || bytes.IndexByte(cur, 0) >= 0 {
			e.Binary = true
		} else {
			e.Added, e.Removed = lineDiff(old, cur)
		}
		out = append(out, e)
	}
	return out, nil
}

// lineDiff counts the lines only in b (added) and only in a (removed).
func lineDiff(a, b []byte) (added, removed int) {
	count := map[string]int{}
	for _, l := range splitLines(a) {
		count[l]++
	}
	for _, l := range splitLines(b) {
		if count[l] > 0 {
			count[l]--
		} else {
			added++
		}
	}
	for _, n := range count {
		removed += n
	}
	return added, removed
}

func splitLines(b []byte) []string {
	s := strings.TrimSuffix(string(b), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func lines(n int) string {
	if n == 1 {
		return "1 line"
	}
	return fmt.Sprintf("%d lines", n)
}
