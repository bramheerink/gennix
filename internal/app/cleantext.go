package app

import (
	"context"
	"strings"

	"gennix/internal/configs"
)

// Inspect explains a configuration (yours or someone else's) in plain words.
// What comes from it (option names, values, user and package names) is shown
// without terminal control characters: a repository cannot hide lines with
// cursor moves or write the clipboard through the report.
func (a *App) Inspect(ctx context.Context, src, host string) (string, error) {
	s, err := a.inspect(ctx, src, host)
	return CleanText(s), err
}

// Adopt makes someone else's configuration fit this machine (see adopt);
// its report is cleaned like Inspect's.
func (a *App) Adopt(ctx context.Context, store *configs.Store, src, name, host string, trust bool) (string, error) {
	s, err := a.adopt(ctx, store, src, name, host, trust)
	return CleanText(s), err
}

// CleanText removes terminal control characters (C0 except newline and tab,
// DEL, and C1 such as the 8-bit escape), so text from outside cannot steer
// the terminal.
func CleanText(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return r
		case r < 0x20 || r == 0x7f || r >= 0x80 && r <= 0x9f:
			return '·'
		}
		return r
	}, s)
}
