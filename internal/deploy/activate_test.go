package deploy

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDataUpgrades(t *testing.T) {
	dir := t.TempDir()
	unit := func(name, body string) string {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(body), 0o644)
		return p
	}
	h := "/nix/store/0123456789abcdfghijklmnpqrsvwxyz-"
	old := unit("old", "ExecStart="+h+"postgresql-and-plugins-15.8/bin/postgres\nEnvironment=PATH="+h+"coreutils-9.5/bin\n")
	same := unit("same", "ExecStart="+h+"postgresql-and-plugins-15.8/bin/postgres -c x\nEnvironment=PATH="+h+"coreutils-9.6/bin\n")
	nw := unit("new", "ExecStart="+h+"postgresql-and-plugins-16.4/bin/postgres\n")
	if got := dataUpgrades(old, same); len(got) != 0 {
		t.Errorf("same version, other unit: %v", got)
	}
	if got, want := dataUpgrades(old, nw), []string{"postgresql-and-plugins 15.8 → 16.4"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
