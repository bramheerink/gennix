package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"gennix/internal/app"
	"gennix/internal/collections"
	"gennix/internal/deploy"
)

// runCollection: gennix collection list|show|save|apply (docs/COLLECTIONS.md).
func runCollection(ctx context.Context, a *app.App, rest []string, out func(string, error) error, busy func(string)) error {
	if len(rest) == 0 {
		return fmt.Errorf("usage: gennix collection list|show|save|apply …")
	}
	sub, args := rest[0], rest[1:]
	switch sub {
	case "list", "ls":
		cs, err := a.Collections()
		if err != nil {
			return err
		}
		if len(cs) == 0 {
			fmt.Println("No collections yet. Make one from a configuration with: gennix collection save <name> -all")
			return nil
		}
		for _, c := range cs {
			fmt.Printf("%-20s %s (%d items)\n", c.ID, c.Name, len(c.Items))
		}
		return nil
	case "show":
		if len(args) != 1 {
			return fmt.Errorf("usage: gennix collection show <name>")
		}
		c, err := collections.Find(a.CollectionsRoot(), args[0])
		if err != nil {
			return err
		}
		fmt.Println(c.Name)
		if c.Description != "" {
			fmt.Println(c.Description)
		}
		fmt.Println()
		for _, it := range c.Items {
			fmt.Println("  " + it.Text())
		}
		for _, s := range c.Skipped {
			fmt.Printf("  ✗ %s: not copied, %s\n", s.What, s.Why)
		}
		fmt.Println("\n" + c.Path)
		return nil
	case "save":
		var id, title, desc string
		var opts, pkgs []string
		all, replace := false, false
		for i := 0; i < len(args); i++ {
			switch v := args[i]; {
			case v == "-all" || v == "--all":
				all = true
			case v == "-replace" || v == "--replace":
				replace = true
			case (v == "-title" || v == "--title" || v == "-desc" || v == "--desc") && i+1 < len(args):
				i++
				if strings.Contains(v, "title") {
					title = args[i]
				} else {
					desc = args[i]
				}
			case strings.HasPrefix(v, "pkg:"):
				pkgs = append(pkgs, strings.TrimPrefix(v, "pkg:"))
			case strings.HasPrefix(v, "-"):
				return fmt.Errorf("unknown flag %s", v)
			case id == "":
				id = v
			default:
				opts = append(opts, v)
			}
		}
		if id == "" || (!all && len(opts)+len(pkgs) == 0) {
			return fmt.Errorf("usage: gennix collection save <name> [-title T] [-desc D] [-replace] (-all | <option>… pkg:<name>…)")
		}
		if all {
			items, skipped, err := a.CopyableItems(ctx)
			if err != nil {
				return err
			}
			for _, it := range items {
				if it.Option == "" {
					pkgs = append(pkgs, it.Pkgs...)
				} else {
					opts = append(opts, it.Option)
				}
			}
			for _, s := range skipped {
				fmt.Fprintf(os.Stderr, "  left out %s: %s\n", s.What, s.Why)
			}
		}
		return out(a.SaveCollection(ctx, id, title, desc, opts, pkgs, replace))
	case "apply":
		var id string
		var take []string
		for i := 0; i < len(args); i++ {
			switch v := args[i]; {
			case (v == "-take" || v == "--take") && i+1 < len(args):
				i++
				take = append(take, args[i])
			case strings.HasPrefix(v, "-"):
				return fmt.Errorf("unknown flag %s", v)
			case id == "":
				id = v
			default:
				return fmt.Errorf("usage: gennix collection apply <name> [-take <option>]…")
			}
		}
		if id == "" {
			return fmt.Errorf("usage: gennix collection apply <name> [-take <option>]…")
		}
		c, offers, err := a.PlanCollection(ctx, id)
		if err != nil {
			return err
		}
		taken := map[string]bool{}
		for _, t := range take {
			taken[t] = true
		}
		fmt.Printf("%s → %s\n", c.Name, a.ConfigName)
		readable := false
		for _, o := range offers {
			fmt.Println("  " + offerLine(o, taken[o.Item.Option]))
			writes := o.State == app.OfferAdd || o.State == app.OfferJoin || o.State == app.OfferDiffers && taken[o.Item.Option]
			readable = readable || writes && o.Readable
		}
		for _, s := range c.Skipped {
			fmt.Printf("  ✗ %s: not copied, %s\n", s.What, s.Why)
		}
		fmt.Println()
		if readable && !a.DryRun && !a.ReadableOK && isTerminal() {
			fmt.Fprintf(os.Stderr, "%s\nType \"yes\" to write it anyway: ", app.ReadableNote)
			if deploy.Ask(deploy.Input) != "yes" {
				return fmt.Errorf("not confirmed; nothing changed")
			}
			a.ReadableOK = true
		}
		busy("Changing and verifying…")
		return out(a.ApplyCollection(ctx, id, take, a.ReadableOK))
	}
	return fmt.Errorf("unknown collection command %q", sub)
}

// offerLine: what applying does with one item, in one line.
func offerLine(o app.Offer, taken bool) string {
	t := o.Item.Text()
	switch o.State {
	case app.OfferAdd:
		return "+ " + t
	case app.OfferJoin:
		return "+ " + t + "   (added to yours: " + o.Current + ")"
	case app.OfferSame:
		return "= " + t + "   (already like this)"
	case app.OfferDiffers:
		if taken {
			return "~ " + t + "   (replaces yours: " + o.Current + ")"
		}
		return "? " + t + "   (yours is kept: " + o.Current + "; take it with -take " + o.Item.Option + ")"
	case app.OfferKept:
		return "· " + t + "   (" + o.Why + ")"
	}
	return "✗ " + t + "   (not written: " + o.Why + ")"
}
