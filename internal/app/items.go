package app

import (
	"strings"

	"gennix/internal/nixsrc"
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
