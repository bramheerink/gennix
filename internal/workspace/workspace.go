// Package workspace handles the files and version history of configurations,
// and building a test VM.
//
// All configurations live in one git repository (the store, e.g. ~/nixos, with
// one sub-directory per configuration), written with go-git so no git binary
// or git config is needed. Every configuration still has its own history: the
// functions here take a configuration directory and only look at, commit and
// restore the files below it. One repository is also what gets synced with
// GitHub.
package workspace

import (
	"context"
	"errors"
	"fmt"
	"gennix/internal/nixos"
	"io"

	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-git/go-git/v5"
	gitconfig "github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// DefaultDir is ~/nixos.
func DefaultDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "nixos")
}

// EnsureRepo makes root a git repository if it is not one yet. Machine-local
// files (listed in ignore) are kept out of the repository.
func EnsureRepo(root string, ignore ...string) error {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	if _, err := git.PlainOpen(root); err == nil {
		return nil
	}
	if _, err := git.PlainInit(root, false); err != nil {
		return err
	}
	if len(ignore) > 0 {
		if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(strings.Join(ignore, "\n")+"\n"), 0o644); err != nil {
			return err
		}
	}
	return Commit(root, "Start of the gennix configuration store")
}

// Init copies src (e.g. /etc/nixos) into the configuration directory dir and
// records it as the first version, with message msg. Files that look like
// secrets (private keys, …) are copied but kept out of the history; they are
// returned in secrets so the caller can warn about them.
func Init(src, dir, msg string, outside bool) (copied, secrets []string, err error) {
	copied, err = Copy(src, dir, outside)
	if err != nil {
		return copied, nil, err
	}
	if secrets, err = ignoreSecrets(dir); err != nil {
		return copied, secrets, err
	}
	return copied, secrets, Commit(dir, msg)
}

// open finds the repository that contains dir and dir's path inside it.
func open(dir string) (*git.Repository, string, string, error) {
	if dir == "" {
		return nil, "", "", fmt.Errorf("no configuration selected")
	}
	r, err := git.PlainOpenWithOptions(dir, &git.PlainOpenOptions{DetectDotGit: true})
	if err != nil {
		return nil, "", "", fmt.Errorf("%s has no version history: %w", dir, err)
	}
	wt, err := r.Worktree()
	if err != nil {
		return nil, "", "", err
	}
	root := wt.Filesystem.Root()
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return nil, "", "", err
	}
	if rel == "." {
		rel = ""
	}
	return r, root, filepath.ToSlash(rel), nil
}

func under(prefix, path string) bool {
	return prefix == "" || path == prefix || strings.HasPrefix(path, prefix+"/")
}

// author uses the user's global git identity if there is one, else "gennix".
func author() *object.Signature {
	sig := &object.Signature{Name: "gennix", Email: "gennix@localhost", When: time.Now()}
	if c, err := gitconfig.LoadConfig(gitconfig.GlobalScope); err == nil && c.User.Email != "" {
		sig.Name, sig.Email = c.User.Name, c.User.Email
	}
	return sig
}

// Commit records the changes below dir as a new version. The message is
// prefixed with the configuration name.
// gitMu serialises what writes the git index (commits, restores, staging
// for flakes): the TUI stages files from background work while you edit.
var gitMu sync.Mutex

func Commit(dir, msg string) error {
	gitMu.Lock()
	defer gitMu.Unlock()
	return commit(dir, msg)
}

// commit records a version. When that fails nothing stays staged, so the
// caller can put the files back and the next version holds only what it says.
func commit(dir, msg string) (err error) {
	r, _, prefix, err := open(dir)
	if err != nil {
		return fmt.Errorf("recording the version failed: %w", err)
	}
	wt, err := r.Worktree()
	if err != nil {
		return fmt.Errorf("recording the version failed: %w", err)
	}
	// (a reset would need to move the branch, which may be what failed)
	before, err := r.Storer.Index()
	if err != nil {
		return fmt.Errorf("recording the version failed: %w", err)
	}
	defer func() {
		if err == nil {
			return
		}
		r.Storer.SetIndex(before)
		err = fmt.Errorf("recording the version failed: %w", err)
	}()
	st, err := wt.Status()
	if err != nil {
		return err
	}
	changed := false
	for path, s := range st {
		if !under(prefix, path) {
			continue
		}
		changed = true
		if s.Worktree == git.Deleted {
			if _, err := wt.Remove(path); err != nil {
				return err
			}
		} else if _, err := wt.Add(path); err != nil {
			return err
		}
	}
	if !changed {
		return nil
	}
	if prefix != "" {
		msg = "[" + prefix + "] " + msg
	}
	_, err = wt.Commit(msg, &git.CommitOptions{Author: author()})
	return err
}

// Subject is a version message without its trailer lines (the provenance of
// an applied collection): those describe that one version only, so a restore
// or an undo must not repeat them.
func Subject(msg string) string { return strings.TrimSpace(strings.SplitN(msg, "\n\n", 2)[0]) }

// Version is one entry in the history.
type Version struct {
	ID      string // short hash
	When    time.Time
	Message string
	// Content identifies the files of the configuration at this version: two
	// versions with the same Content have exactly the same files (a restore)
	Content string
	hash    plumbing.Hash
}

// History returns the most recent versions of the configuration in dir, newest first.
func History(dir string, n int) ([]Version, error) {
	r, _, prefix, err := open(dir)
	if err != nil {
		return nil, err
	}
	// versions of this configuration; marking it (not) reviewed is not a version
	// of its contents, so undo and restore never land on it
	opts := &git.LogOptions{PathFilter: func(p string) bool {
		return under(prefix, p) && path.Base(p) != UnreviewedFile
	}}
	it, err := r.Log(opts)
	if err != nil {
		if errors.Is(err, plumbing.ErrReferenceNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var out []Version
	err = it.ForEach(func(c *object.Commit) error {
		if len(out) >= n {
			return errStop
		}
		msg := strings.TrimSpace(c.Message)
		msg = strings.TrimPrefix(msg, "["+prefix+"] ")
		content := ""
		if t, err := c.Tree(); err == nil {
			if prefix == "" {
				content = t.Hash.String()
			} else if st, err := t.Tree(prefix); err == nil {
				content = st.Hash.String()
			}
		}
		out = append(out, Version{ID: c.Hash.String()[:8], When: c.Author.When.Local(), Message: msg, Content: content, hash: c.Hash})
		return nil
	})
	if err != nil && !errors.Is(err, errStop) {
		return nil, err
	}
	return out, nil
}

var errStop = errors.New("stop")

func resolve(r *git.Repository, id string) (*object.Commit, error) {
	h, err := r.ResolveRevision(plumbing.Revision(id))
	if err != nil {
		return nil, fmt.Errorf("unknown version %q", id)
	}
	return r.CommitObject(*h)
}

// Restore sets the configuration in dir back to version id and records that as
// a new version (so a restore can itself be undone).
//
// Only versions from this configuration's own history are accepted, and only
// ones that contain its main file (mainRel, relative to dir): a restore can
// never wipe a configuration.
func Restore(dir, id, mainRel string) (string, error) {
	gitMu.Lock()
	defer gitMu.Unlock()
	r, root, prefix, err := open(dir)
	if err != nil {
		return "", err
	}
	if err := Clean(dir); err != nil {
		return "", err
	}
	target, err := resolve(r, id)
	if err != nil {
		return "", err
	}
	own, err := History(dir, 1<<30)
	if err != nil {
		return "", err
	}
	mine := false
	for _, v := range own {
		mine = mine || v.hash == target.Hash
	}
	if !mine {
		return "", fmt.Errorf("version %q is not in the history of this configuration (see: gennix history)", id)
	}
	if !hasFile(target, prefix, mainRel) {
		return "", fmt.Errorf("version %q does not contain %s, so restoring it would leave no configuration; pick a later version", id, mainRel)
	}
	if err := restoreTree(r, root, prefix, target); err != nil {
		return "", err
	}
	msg := Subject(strings.TrimPrefix(strings.TrimSpace(target.Message), "["+prefix+"] "))
	return msg, commit(dir, fmt.Sprintf("Restore version %s (%s)", target.Hash.String()[:8], msg))
}

// Undo returns the configuration to its state before its latest version.
//
// Undos in a row walk further back: the first undoes the latest change, the
// next one the change before it, and so on (an undo is itself a version, so
// it can be restored like any other).
func Undo(dir, mainRel string) (string, error) {
	gitMu.Lock()
	defer gitMu.Unlock()
	r, root, prefix, err := open(dir)
	if err != nil {
		return "", err
	}
	if err := Clean(dir); err != nil {
		return "", err
	}
	vs, err := History(dir, 1<<30)
	if err != nil {
		return "", err
	}
	k := 0 // undos in a row at the top
	for k < len(vs) && strings.HasPrefix(vs[k].Message, "Undo: ") {
		k++
	}
	undo, target := 2*k, 2*k+1 // the change to undo, and the version before it
	if undo >= len(vs) {
		return "", fmt.Errorf("nothing to undo yet")
	}
	var before *object.Commit
	if target < len(vs) {
		if before, err = r.CommitObject(vs[target].hash); err != nil {
			return "", err
		}
	}
	if before == nil || !hasFile(before, prefix, mainRel) {
		return "", fmt.Errorf("this is the first version of the configuration; there is nothing before it to go back to")
	}
	if err := restoreTree(r, root, prefix, before); err != nil {
		return "", err
	}
	subj := Subject(vs[undo].Message)
	return subj, commit(dir, "Undo: "+subj)
}

// restoreTree makes the files below prefix match target's tree.
func restoreTree(r *git.Repository, root, prefix string, target *object.Commit) error {
	head, err := resolve(r, "HEAD")
	if err != nil {
		return err
	}
	from, err := head.Tree()
	if err != nil {
		return err
	}
	to, err := target.Tree()
	if err != nil {
		return err
	}
	changes, err := object.DiffTree(from, to)
	if err != nil {
		return err
	}
	for _, ch := range changes {
		name := ch.To.Name
		if name == "" {
			name = ch.From.Name
		}
		if !under(prefix, name) || path.Base(name) == UnreviewedFile {
			// the not-reviewed mark is never restored or removed by going back:
			// only allowing the configuration (trust) changes it
			continue
		}
		path := filepath.Join(root, filepath.FromSlash(name))
		if ch.To.Name == "" { // deleted in target
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
			continue
		}
		f, err := to.File(ch.To.Name)
		if err != nil {
			return err
		}
		content, err := f.Contents()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// ShowVersion returns the diff that version id introduced.
func ShowVersion(dir, id string) (string, error) {
	r, _, _, err := open(dir)
	if err != nil {
		return "", err
	}
	c, err := resolve(r, id)
	if err != nil {
		return "", err
	}
	header := fmt.Sprintf("%s  %s  %s\n\n", c.Hash.String()[:8], c.Author.When.Local().Format("2006-01-02 15:04"), strings.TrimSpace(c.Message))
	if c.NumParents() == 0 {
		return header + "(first version)\n", nil
	}
	parent, err := c.Parent(0)
	if err != nil {
		return "", err
	}
	patch, err := parent.Patch(c)
	if err != nil {
		return "", err
	}
	return header + patch.String(), nil
}

// Head returns the short id of the configuration's latest version.
func Head(dir string) string {
	vs, err := History(dir, 1)
	if err != nil || len(vs) == 0 {
		return ""
	}
	return vs[0].ID
}

// vmExpr: the VM of the target (%s), with VM-only conveniences added.
const vmExpr = `((%s).extendModules {
  modules = [ ({ config, lib, ... }: {
    # VM only: a temporary password for every normal user, and somewhat more
    # resources. The configuration itself is not touched.
    virtualisation.vmVariant = {
      users.users = lib.mapAttrs (_: _: { initialPassword = "gennix"; hashedPassword = lib.mkForce null; hashedPasswordFile = lib.mkForce null; password = lib.mkForce null; })
        (lib.filterAttrs (_: u: u.isNormalUser) config.users.users);
      users.mutableUsers = lib.mkForce true;
      virtualisation.memorySize = lib.mkDefault 4096;
      virtualisation.cores = lib.mkDefault 4;
    };
  }) ];
}).config.system.build.vm`

// VMDir is where the test VM's disk lives.
func VMDir() string {
	dir, _ := os.UserCacheDir()
	return filepath.Join(dir, "gennix", "vm")
}

// BuildVM builds the VM (no root needed) and returns the path of its start
// script. progress receives Nix's build output.
func BuildVM(ctx context.Context, t nixos.Target, progress io.Writer) (string, error) {
	if err := t.Allowed(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(VMDir(), 0o755); err != nil {
		return "", err
	}
	link := filepath.Join(VMDir(), "result")
	args := append([]string{"-E", fmt.Sprintf(vmExpr, t.Expr()), "-o", link}, t.BuildArgs()...)
	cmd := exec.CommandContext(ctx, "nix-build", args...)
	cmd.Stdout, cmd.Stderr = io.Discard, progress
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("building the VM failed: %w", err)
	}
	matches, _ := filepath.Glob(filepath.Join(link, "bin", "run-*-vm"))
	if len(matches) == 0 {
		return "", fmt.Errorf("no start script found in %s/bin", link)
	}
	return matches[0], nil
}

// RunVM starts the VM and blocks until it shuts down. The disk lives in VMDir.
func RunVM(script string, reset bool) error {
	disk := filepath.Join(VMDir(), "disk.qcow2")
	if reset {
		os.Remove(disk)
	}
	cmd := exec.Command(script)
	cmd.Dir = VMDir()
	cmd.Env = append(os.Environ(), "NIX_DISK_IMAGE="+disk)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// FlakeRef returns the flake reference for a configuration directory and makes
// its files visible to Nix: flakes only see files git tracks, so new files are
// staged first. Outside a git repository it falls back to a path: reference.
func FlakeRef(dir string) string {
	gitMu.Lock()
	defer gitMu.Unlock()
	r, root, rel, err := open(dir)
	if err != nil {
		return "path:" + dir
	}
	if wt, err := r.Worktree(); err == nil {
		target := rel
		if target == "" {
			target = "."
		}
		wt.AddWithOptions(&git.AddOptions{Path: target})
	}
	ref := "git+file://" + root
	if rel != "" {
		ref += "?dir=" + rel
	}
	return ref
}

// Clone fetches a git repository (shallow, read-only use) into dir.
func Clone(ctx context.Context, url, dir string) error {
	_, err := git.PlainCloneContext(ctx, dir, false, &git.CloneOptions{URL: url, Depth: 1})
	return err
}

// UnreviewedFile marks a configuration adopted from elsewhere that nobody
// reviewed yet (see configs). Undo and restore leave it as it is.
const UnreviewedFile = ".gennix-unreviewed"
