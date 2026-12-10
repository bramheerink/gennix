package optindex

import (
	"strings"
)

// SecretsWiki is a public overview of the ways to keep secrets out of the
// Nix store, linked from every warning about a plain-text secret.
const SecretsWiki = "https://wiki.nixos.org/wiki/Comparison_of_secret_managing_schemes"

// HoldsSecret: the option's value is a secret itself, written as text, so it
// ends up in the world-readable Nix store and the version history.
func (o Option) HoldsSecret() bool { return o.holdsSecret() }

// SecretWarning is the warning shown with every option that takes a secret as
// text, including the safer way to give it. Empty for other options.
func (ix *Index) SecretWarning(o Option) string {
	if !o.holdsSecret() {
		return ""
	}
	return "Plain-text secret: what you write here becomes readable by every user and program on this machine " +
		"(the Nix store is world-readable) and stays in the configuration's version history. " +
		"Safer: " + ix.SafeRoute(o) + ". Why and how: gennix help secrets, or " + SecretsWiki
}

// SafeRoute says how to give the option's secret without writing it in the
// configuration: an option that reads it from a file, where one exists.
func (ix *Index) SafeRoute(o Option) string {
	n := o.Name
	last := n[strings.LastIndex(n, ".")+1:]
	parent := strings.TrimSuffix(n, "."+last)
	switch {
	case strings.HasPrefix(n, "users.users.") || strings.HasPrefix(n, "users.extraUsers."):
		return "hashedPasswordFile, a root-only file with a hash made by mkpasswd (or set the password with passwd after the first boot)"
	case strings.HasPrefix(n, "networking.wireless.networks."):
		return `networking.wireless.secretsFile, a root-only file with lines like "home_psk=…", and here the reference "ext:home_psk"; or let NetworkManager (GNOME, KDE) keep Wi-Fi passwords, which it stores readable by root only`
	case strings.HasPrefix(n, "services.borgbackup.jobs.") && last == "passphrase":
		return `encryption.passCommand, a command that prints it, e.g. "cat /run/keys/borg" with that file readable by root only`
	case strings.HasPrefix(n, "services.grafana.settings."):
		return `write $__file{/path/to/file} as the value: Grafana then reads the secret from that root-only file`
	}
	for _, suf := range []string{"File", "Path", "Command", "_file", "_path", "_command"} {
		if f, ok := ix.Lookup(n + suf); ok {
			return f.Name + ", the path of a file outside the configuration that holds it (readable by root and the service only)"
		}
	}
	// a file of settings for the whole service: walk up to services.<name>
	for p := parent; strings.Count(p, ".") >= 1; p = p[:strings.LastIndex(p, ".")] {
		for _, s := range []string{"environmentFile", "environmentFiles", "credentialsFile", "secretFile", "secretsFile"} {
			if f, ok := ix.Lookup(p + "." + s); ok {
				return f.Name + ", a root-only file outside the configuration that the service reads at start (see its description for the variable name)"
			}
		}
	}
	return "gennix knows no file variant for this setting; the service's documentation may describe another way (an environment file or an include), otherwise it stays readable on this machine"
}

// FreeText: the value is text you type yourself (a string type), not a path,
// a package, a choice from fixed values, a number or on/off. Any such text
// ends up readable by every user on the machine.
func (o Option) FreeText() bool {
	t := o.Type
	if !strings.Contains(t, "string") {
		return false
	}
	for _, not := range []string{"path", "package", "one of "} {
		if strings.Contains(t, not) {
			return false
		}
	}
	return true
}
