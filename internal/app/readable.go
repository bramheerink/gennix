package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gennix/internal/optindex"
)

// ReadableNote is said with every text typed into a setting.
const ReadableNote = "What you type here is readable by every user on this machine (the Nix store is world-readable) and stays in the configuration's version history. Do not put a password or other secret here."

// ReadableError: the change writes typed text, and the user has not
// confirmed yet that everyone on the machine may read it.
type ReadableError struct{ Option string }

func (e *ReadableError) Error() string {
	return e.Option + ": " + ReadableNote + " Confirm it: in the TUI press enter a second time; on the command line answer yes, or add -confirm-readable. To stop asking: gennix settings set confirm-readable off"
}

// errAgentReadable: an agent cannot confirm for the user.
func errAgentReadable(option string) error {
	return fmt.Errorf("%s: an agent cannot write typed text: %s Tell the user the value; they can set it themselves with gennix set (which asks them to confirm) or in the TUI", option, ReadableNote)
}

// IsReadableError reports whether err only asks for that confirmation.
func IsReadableError(err error) bool {
	var r *ReadableError
	return errors.As(err, &r)
}

// checkReadable asks for confirmation of free text (see NeedsReadableConfirm).
func (a *App) checkReadable(ctx context.Context, c Change) error {
	if c.Unset || c.Option == "" || a.DryRun || c.Confirmed || a.ReadableOK && !a.Agent {
		return nil
	}
	if !a.ConfirmReadable {
		return nil
	}
	if !a.NeedsReadableConfirm(ctx, c.Option, c.Value) {
		return nil
	}
	if a.Agent {
		return errAgentReadable(c.Option)
	}
	return &ReadableError{Option: c.Option}
}

// NeedsReadableConfirm: the value is text typed into a free-text setting (not
// chosen from a list, not a path, a number or on/off).
func (a *App) NeedsReadableConfirm(ctx context.Context, option string, v any) bool {
	if !hasText(v) || publicKeys(option, v) {
		return false
	}
	ox, err := a.layerOptions(ctx)
	if err != nil {
		return true
	}
	o, ok := ox.Lookup(option)
	if !ok {
		// below a set of settings the catalogue does not describe: any text
		_, ok := ox.LookupParent(option)
		return ok
	}
	return a.ReadableText(ctx, o, v)
}

// ReadableText: v is typed text for the free-text option o.
func (a *App) ReadableText(ctx context.Context, o optindex.Option, v any) bool {
	if !hasText(v) || publicKeys(o.Name, v) || !o.FreeText() {
		return false
	}
	_, choices := a.Choices(ctx, o)
	return !choices
}

// hasText: the value holds a non-empty text somewhere.
func hasText(v any) bool {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x) != ""
	case []any:
		for _, e := range x {
			if hasText(e) {
				return true
			}
		}
	case map[string]any:
		for _, e := range x {
			if hasText(e) {
				return true
			}
		}
	}
	return false
}

// publicKeys: SSH public keys for authorizedKeys. They are public by nature,
// so there is nothing to confirm; anything else in the list (say, a pasted
// private key) still is.
func publicKeys(option string, v any) bool {
	if !strings.HasSuffix(option, ".openssh.authorizedKeys.keys") {
		return false
	}
	l, ok := v.([]any)
	if !ok || len(l) == 0 {
		return false
	}
	for _, e := range l {
		s, ok := e.(string)
		f := strings.Fields(s)
		if !ok || len(f) < 2 || !(strings.HasPrefix(f[0], "ssh-") || strings.HasPrefix(f[0], "ecdsa-sha2-") || strings.HasPrefix(f[0], "sk-")) || strings.Contains(s, "PRIVATE KEY") {
			return false
		}
	}
	return true
}
