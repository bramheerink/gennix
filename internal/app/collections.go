package app

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"

	"gennix/internal/collections"
	"gennix/internal/configs"
	"gennix/internal/nixexpr"
	"gennix/internal/nixsrc"
	"gennix/internal/optindex"
	"gennix/internal/workspace"
)

// Collections: named sets of software and settings that are copied onto a
// configuration, never linked. The design is fixed in docs/COLLECTIONS.md.

// CollectionsRoot is the store that holds the collections (~/nixos).
func (a *App) CollectionsRoot() string { return configs.Open().Root }

func (a *App) Collections() ([]collections.Collection, error) {
	return collections.List(a.CollectionsRoot())
}

// What applying a collection does with one item.
const (
	OfferAdd     = "add"     // the machine does not have it: added
	OfferJoin    = "join"    // a list: the missing entries are added to yours
	OfferSame    = "same"    // the machine already has it
	OfferDiffers = "differs" // the machine has another value: you choose
	OfferKept    = "kept"    // the machine computes it: yours is kept
	OfferRefused = "refused" // gennix cannot write it (blocked, secret, Advanced, unknown)
)

// Offer is one item of a collection, compared with the configuration.
type Offer struct {
	Item     collections.Item
	State    string
	Current  string // the machine's value as Nix (join, differs, kept)
	Why      string // refused, kept
	Readable bool   // text every user can read: needs your confirmation
}

// Change is what applying the offer writes.
func (o Offer) Change() Change {
	if o.Item.Option == "" {
		return Change{AddPkgs: o.Item.Pkgs}
	}
	return Change{Option: o.Item.Option, Value: o.Item.Value}
}

func (a *App) collectionsReady() error {
	if a.SystemConfig == "" {
		return errNoConfig
	}
	if a.Home {
		return fmt.Errorf("collections hold system settings; leave the Home layer first")
	}
	return nil
}

// PlanCollection compares every item of collection id with the configuration.
// It changes nothing.
func (a *App) PlanCollection(ctx context.Context, id string) (collections.Collection, []Offer, error) {
	if err := a.collectionsReady(); err != nil {
		return collections.Collection{}, nil, err
	}
	c, err := collections.Find(a.CollectionsRoot(), id)
	if err != nil {
		return c, nil, err
	}
	values := a.ConfigValues()
	installed := map[string]bool{}
	for _, p := range a.Installed() {
		installed[p] = true
	}
	var offers []Offer
	for _, it := range c.Items {
		if it.Option == "" {
			for _, p := range it.Pkgs {
				o := Offer{Item: collections.Item{Pkgs: []string{p}}, State: OfferAdd}
				if installed[p] {
					o.State = OfferSame
				} else if err := a.check(ctx, o.Change()); err != nil {
					o.State, o.Why = OfferRefused, err.Error()
				}
				offers = append(offers, o)
			}
			continue
		}
		offers = append(offers, a.offer(ctx, it, values))
	}
	return c, offers, nil
}

func (a *App) offer(ctx context.Context, it collections.Item, values map[string]nixsrc.Binding) Offer {
	o := Offer{Item: it, State: OfferAdd}
	if why := a.notCopyable(ctx, it.Option); why != "" {
		o.State, o.Why = OfferRefused, why
		return o
	}
	if b, ok := values[it.Option]; ok {
		o.Current = b.Value
		cur, plain := collections.Value(b.Value)
		switch {
		case b.Kind != nixsrc.Literal || !plain:
			o.State, o.Why = OfferKept, "your configuration computes it ("+b.Detail+"); yours is kept"
			return o
		case nixexpr.Value(cur) == nixexpr.Value(it.Value):
			o.State = OfferSame
			return o
		}
		// lists are joined, never replaced
		cl, ok1 := cur.([]any)
		nl, ok2 := it.Value.([]any)
		if ok1 && ok2 {
			joined := append([]any{}, cl...)
			for _, v := range nl {
				if !containsValue(joined, v) {
					joined = append(joined, v)
				}
			}
			if len(joined) == len(cl) {
				o.State = OfferSame
				return o
			}
			o.State, o.Item.Value = OfferJoin, joined
		} else {
			o.State = OfferDiffers
		}
	}
	if err := a.check(ctx, o.Change()); err != nil {
		o.State, o.Why = OfferRefused, err.Error()
		return o
	}
	o.Readable = a.ConfirmReadable && a.NeedsReadableConfirm(ctx, it.Option, o.Item.Value)
	return o
}

func containsValue(l []any, v any) bool {
	for _, x := range l {
		if nixexpr.Value(x) == nixexpr.Value(v) {
			return true
		}
	}
	return false
}

// notCopyable: why an option can never be part of a collection (a collection
// is a file you may share), or "".
func (a *App) notCopyable(ctx context.Context, option string) string {
	if why := collections.MachineSpecific(option); why != "" {
		return why
	}
	if b, ok := optindex.BlockOf(option); ok {
		return b.Explain()
	}
	if ox, err := a.layerOptions(ctx); err == nil {
		if o, ok := ox.Lookup(option); ok && o.HoldsSecret() {
			return "holds a secret as text; a collection is a file you may share"
		}
	}
	return ""
}

// ApplyCollection copies collection id into the configuration: everything
// it adds or joins, and of the items with another value only those in take.
// One verified version, with the provenance in its message.
// confirmed: the user agreed that text in it is readable by every user.
func (a *App) ApplyCollection(ctx context.Context, id string, take []string, confirmed bool) (string, error) {
	c, offers, err := a.PlanCollection(ctx, id)
	if err != nil {
		return "", err
	}
	want := map[string]bool{}
	for _, t := range take {
		want[t] = true
	}
	var changes []Change
	var pkgs []string
	var written []collections.Item
	for _, o := range offers {
		switch {
		case o.State == OfferDiffers && want[o.Item.Option], o.State == OfferAdd, o.State == OfferJoin:
		default:
			continue
		}
		if o.Item.Option == "" {
			pkgs = append(pkgs, o.Item.Pkgs...)
			continue
		}
		ch := o.Change()
		ch.Confirmed = confirmed
		changes = append(changes, ch)
		written = append(written, o.Item)
	}
	if len(pkgs) > 0 {
		changes = append(changes, Change{AddPkgs: pkgs})
		written = append(written, collections.Item{Pkgs: pkgs})
	}
	if len(changes) == 0 {
		return "Nothing to do: this configuration already has what " + c.Name + " adds (or you kept your own values).\n", nil
	}
	if a.DryRun {
		return a.Apply(ctx, changes)
	}
	// a collection edited by hand becomes a version first, so the
	// provenance points at what was really applied
	dir := collections.Dir(a.CollectionsRoot())
	if err := workspace.Commit(dir, "Collection "+c.ID+" edited by hand"); err != nil {
		return "", err
	}
	var tr strings.Builder
	fmt.Fprintf(&tr, "Collection: %s\nCollection-Version: %s\n", c.ID, workspace.Head(dir))
	for _, it := range written {
		fmt.Fprintf(&tr, "Collection-Item: %s\n", it.Text())
	}
	return a.apply(ctx, changes, "Applied collection "+c.Name, tr.String())
}

// CopyableItems is what of this configuration could go into a collection,
// and what could not, with the reason.
func (a *App) CopyableItems(ctx context.Context) ([]collections.Item, []collections.Skip, error) {
	if err := a.collectionsReady(); err != nil {
		return nil, nil, err
	}
	values := a.ConfigValues()
	names := make([]string, 0, len(values))
	for n := range values {
		names = append(names, n)
	}
	sort.Strings(names)
	var items []collections.Item
	var skipped []collections.Skip
	for _, n := range names {
		b := values[n]
		if b.Kind == nixsrc.PackageList {
			continue
		}
		it, why := collections.Setting(b)
		if why == "" {
			why = a.notCopyable(ctx, n)
		}
		if why != "" {
			skipped = append(skipped, collections.Skip{What: n, Why: why})
			continue
		}
		items = append(items, it)
	}
	if pk := a.Installed(); len(pk) > 0 {
		items = append(items, collections.Item{Pkgs: pk})
	}
	return items, skipped, nil
}

// SaveCollection writes a new collection (or replaces one) from settings and
// packages of this configuration, and records it as a version.
func (a *App) SaveCollection(ctx context.Context, id, name, desc string, options, pkgs []string, replace bool) (string, error) {
	if err := a.collectionsReady(); err != nil {
		return "", err
	}
	if err := collections.ValidID(id); err != nil {
		return "", err
	}
	if strings.TrimSpace(name) == "" {
		name = id
	}
	values := a.ConfigValues()
	var items []collections.Item
	for _, opt := range options {
		b, ok := values[opt]
		if !ok {
			return "", fmt.Errorf("%s is not set in this configuration", opt)
		}
		it, why := collections.Setting(b)
		if why == "" {
			why = a.notCopyable(ctx, opt)
		}
		if why != "" {
			return "", fmt.Errorf("%s cannot go into a collection: %s", opt, why)
		}
		items = append(items, it)
	}
	if len(pkgs) > 0 {
		if err := a.check(ctx, Change{AddPkgs: pkgs}); err != nil {
			return "", err
		}
		items = append(items, collections.Item{Pkgs: pkgs})
	}
	if len(items) == 0 {
		return "", fmt.Errorf("a collection needs at least one setting or package")
	}
	root := a.CollectionsRoot()
	if err := workspace.EnsureRepo(root, ".gennix.json", ".gennix.lock", "*.gennix-tmp"); err != nil {
		return "", err
	}
	data := collections.Render(name, desc, items)
	path, err := collections.Write(root, id, data, replace)
	if err != nil {
		return "", err
	}
	// what was written must read back as the same items
	back, err := collections.Load(path)
	if err != nil || len(back.Skipped) > 0 || len(back.Items) != len(items) {
		os.Remove(path)
		return "", fmt.Errorf("the collection did not read back as written (%v %v); nothing was saved", err, back.Skipped)
	}
	msg := fmt.Sprintf("Saved collection %s (%d settings, %d packages)", oneLine(name, 60), len(options), len(pkgs))
	if err := workspace.Commit(collections.Dir(root), msg); err != nil {
		os.Remove(path)
		return "", err
	}
	return fmt.Sprintf("✓ %s\n  %s\n  Put it on a configuration with: gennix collection apply %s\n", msg, path, id), nil
}
