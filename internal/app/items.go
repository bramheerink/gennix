package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"gennix/internal/nixsrc"
	"gennix/internal/optindex"
)

// ItemCollections are option sets whose items people add by name: a user, a
// group, a mounted drive, a network interface, a tunnel, a website.
var ItemCollections = []string{
	"users.users", "users.groups", "fileSystems", "networking.interfaces",
	"networking.wireguard.interfaces", "services.nginx.virtualHosts",
}

// groupNewItems writes several settings of an item that is not in the
// configuration yet as one block, as people write it:
//
//	users.users.anna = {
//	  description = "Anna";
//	  isNormalUser = true;
//	};
//
// instead of one users.users.anna.… line per setting. Changes were checked
// one by one before.
func (a *App) groupNewItems(changes []Change) []Change {
	have := a.ConfigValues()
	type group struct {
		base  []string
		value map[string]any
		n     int
		first int
	}
	groups := map[string]*group{}
	itemOf := func(c Change) ([]string, []string, bool) {
		if c.Unset || len(c.AddPkgs)+len(c.RmPkgs) > 0 || c.Value == nil {
			return nil, nil, false
		}
		segs := nixsrc.SplitPath(c.Option)
		for _, col := range ItemCollections {
			p := strings.Split(col, ".")
			if len(segs) > len(p)+1 && strings.Join(segs[:len(p)], ".") == col {
				return segs[:len(p)+1], segs[len(p)+1:], true
			}
		}
		return nil, nil, false
	}
	isNew := func(base []string) bool {
		b := nixsrc.RenderPath(base)
		for k := range have {
			if k == b || strings.HasPrefix(k, b+".") {
				return false
			}
		}
		return true
	}
	for i, c := range changes {
		base, rest, ok := itemOf(c)
		if !ok || !isNew(base) {
			continue
		}
		key := nixsrc.RenderPath(base)
		g := groups[key]
		if g == nil {
			g = &group{base: base, value: map[string]any{}, first: i}
			groups[key] = g
		}
		v, _ := a.packageValue(c)
		m := g.value
		for _, s := range rest[:len(rest)-1] {
			sub, ok := m[s].(map[string]any)
			if !ok {
				sub = map[string]any{}
				m[s] = sub
			}
			m = sub
		}
		m[rest[len(rest)-1]] = v
		g.n++
	}
	var out []Change
	for i, c := range changes {
		base, _, ok := itemOf(c)
		if ok {
			if g := groups[nixsrc.RenderPath(base)]; g != nil && g.n > 1 {
				if g.first == i {
					out = append(out, Change{Option: nixsrc.RenderPath(g.base), Value: g.value})
				}
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

// keys that would turn a set of settings into module code
var moduleKeys = map[string]bool{"imports": true, "_module": true, "_file": true, "key": true, "config": true, "options": true, "disabledModules": true, "require": true}

// checkFields checks every setting in a set of settings as a change of its
// own (Advanced settings, admin groups, known values).
func (a *App) checkFields(ctx context.Context, option string, m map[string]any, confirmed bool) error {
	for k, v := range m {
		if moduleKeys[k] {
			return fmt.Errorf("%s: %q would make this module code, which gennix does not write", option, k)
		}
		if err := a.Check(ctx, Change{Option: option + "." + nixsrc.RenderPath([]string{k}), Value: v, Confirmed: confirmed}); err != nil {
			return err
		}
	}
	return nil
}

// notAModule: a setting that holds a set of settings (a submodule, e.g.
// users.users.<name>) takes an object. NixOS would read a path or text there
// as a module file to import: code nobody reviewed.
func notAModule(c Change, o optindex.Option) error {
	if _, ok := c.Value.(map[string]any); ok {
		return nil
	}
	t := o.Type
	item := false
	// the same option when the names have as many parts: o may be the
	// catalogue's pattern (specialisation.<name>.configuration) of c
	if n, m := len(nixsrc.SplitPath(c.Option)), len(nixsrc.SplitPath(o.Name)); n != m {
		// c is below o: an item of an attribute set of submodules
		item = n == m+1 && strings.Contains(t, "attribute set of") && strings.Contains(t, "submodule")
	} else {
		base := strings.TrimPrefix(t, "null or ")
		item = strings.HasPrefix(base, "submodule") || base == "module" || strings.Contains(base, "NixOS config") ||
			strings.Contains(base, "module") && !strings.Contains(base, "list of") && !strings.Contains(base, "attribute set of")
	}
	// text there is read as the path of a module file to import: never; a union
	// with a number (a port or a submodule) may still take the number
	_, text := c.Value.(string)
	union := strings.Contains(strings.TrimPrefix(t, "null or "), " or ")
	if item && c.Value != nil && (text || !union) {
		return fmt.Errorf("%s takes a set of settings (an object such as {\"isNormalUser\": true}), not %s", c.Option, describe(c.Value))
	}
	return nil
}

func describe(v any) string {
	switch v.(type) {
	case string:
		return "a text or path"
	case []any:
		return "a list"
	case bool:
		return "true/false"
	}
	return fmt.Sprintf("%T", v)
}

// checkUnset: removing a setting is a change too: removing a security
// setting (PasswordAuthentication = false, the firewall …) needs Advanced
// like setting it does.
func (a *App) checkUnset(ctx context.Context, option string) error {
	if option == "environment.systemPackages" || a.Advanced {
		return nil
	}
	self := optindex.Option{Name: option}
	why := ""
	switch {
	case self.Advanced():
		why = self.AdvancedWhy()
	default:
		if ox, err := a.layerOptions(ctx); err == nil {
			if o, ok := ox.Lookup(option); ok && o.Advanced() {
				why = o.AdvancedWhy()
			} else if p, ok := ox.LookupParent(option); ok && p.Advanced() {
				why = p.AdvancedWhy()
			}
		}
	}
	// a whole block may hold security settings: look inside it
	if why == "" {
		for name := range a.ConfigValues() {
			if strings.HasPrefix(name, option+".") && (optindex.Option{Name: name}).Advanced() {
				why = (optindex.Option{Name: name}).AdvancedWhy()
				break
			}
		}
	}
	if why != "" {
		return fmt.Errorf("removing %s changes an Advanced setting: %s. %s", option, why, a.advancedHow())
	}
	return nil
}

// lockEdits serialises changes to the configuration within this process and
// with other gennix processes (the TUI and an agent through MCP at the same
// time): one would otherwise restore or commit the other's half-done edit.
func (a *App) lockEdits() func() {
	a.mu.Lock()
	dir, _ := os.UserCacheDir()
	lockDir := filepath.Join(dir, "gennix", "locks")
	os.MkdirAll(lockDir, 0o755)
	sum := sha256.Sum256([]byte(a.Dir()))
	f, err := os.OpenFile(filepath.Join(lockDir, hex.EncodeToString(sum[:8])+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return a.mu.Unlock // no lock file possible: at least this process is serialised
	}
	syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
		a.mu.Unlock()
	}
}

// HoldEdits keeps every other change out (this process, the TUI, an agent
// through MCP) until the returned function is called: a deploy holds it
// from checking to building, so what it builds is what it checked.
func (a *App) HoldEdits() func() { return a.lockEdits() }
