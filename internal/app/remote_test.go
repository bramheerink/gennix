package app

import "testing"

func TestLaterRelease(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"nixos-26.11.1731.4d32be5ef474", "nixos-26.11.1344.c8885d2a398f", true},
		{"nixos-26.11.1344.c8885d2a398f", "nixos-26.11.1731.4d32be5ef474", false},
		{"nixos-27.05.12.abcdef123456", "nixos-26.11.1731.4d32be5ef474", true},
		{"nixos-26.11.1731.4d32be5ef474", "nixos-27.05.12.abcdef123456", false},
		{"nixos-26.11.1731.4d32be5ef474", "nixos-26.11.1731.4d32be5ef474", false},
		{"", "nixos-26.11.1731.4d32be5ef474", false},
	} {
		if got := laterRelease(c.a, c.b); got != c.want {
			t.Errorf("laterRelease(%s, %s) = %v", c.a, c.b, got)
		}
	}
}
