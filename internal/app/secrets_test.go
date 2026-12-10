package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPlainSecretsNote: secrets written as text are found; references to
// files and hashed passwords are not.
func TestPlainSecretsNote(t *testing.T) {
	dir := t.TempDir()
	main := filepath.Join(dir, "configuration.nix")
	os.WriteFile(main, []byte(`{ ... }: {
  imports = [ ./wifi.nix ];
  networking.wireless.networks."Home".pskFile = "/run/keys/home";
  users.users.alice.hashedPassword = "$y$j9T$abc";
  services.foo.settings.api_key = "sk-123";
}
`), 0o644)
	os.WriteFile(filepath.Join(dir, "wifi.nix"), []byte(`{ ... }: {
  networking.wireless.networks."Office".psk = "hunter22";
}
`), 0o644)
	note := PlainSecretsNote(main, dir)
	for _, want := range []string{"wifi.nix:2 networking.wireless.networks.Office.psk", "configuration.nix:5 services.foo.settings.api_key"} {
		if !strings.Contains(note, want) {
			t.Errorf("%q missing in:\n%s", want, note)
		}
	}
	list, _, _ := strings.Cut(note, "\n")
	for _, not := range []string{"pskFile", "hashedPassword"} {
		if strings.Contains(list, not) {
			t.Errorf("%s is not a secret in text:\n%s", not, note)
		}
	}
}
