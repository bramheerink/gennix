package optindex

import "testing"

// TestAdvancedNames: options that hold code or secrets are Advanced by their
// name and type, also when no list names them (the review's cases); ordinary
// choices are not.
func TestAdvancedNames(t *testing.T) {
	lines := `strings concatenated with "\n"`
	for _, o := range []Option{
		{Name: "programs.zsh.interactiveShellInit", Type: lines},
		{Name: "programs.zsh.promptInit", Type: lines},
		{Name: "programs.fish.shellInit", Type: lines},
		{Name: "powerManagement.powerUpCommands", Type: lines},
		{Name: "services.xserver.displayManager.setupCommands", Type: lines},
		{Name: "networking.networkmanager.dispatcherScripts", Type: "list of (submodule)"},
		{Name: "services.acpid.handlers.<name>.action", Type: lines},
		{Name: "system.userActivationScripts", Type: "attribute set of (string or submodule)"},
		{Name: "systemd.services.<name>.preStart", Type: lines},
		{Name: "services.borgbackup.jobs.<name>.postHook", Type: lines},
		{Name: "programs.ssh.extraConfig", Type: lines},
		{Name: "nixpkgs.config.permittedInsecurePackages", Type: "list of string"},
		{Name: "networking.wireless.networks.<name>.psk", Type: "null or string"},
		{Name: "services.gitea-actions-runner.instances.<name>.token", Type: "null or string"},
		{Name: "networking.wireguard.interfaces.<name>.privateKey", Type: "null or string"},
		{Name: "services.foo.settings.api_key"}, // below a set: type unknown
	} {
		if !o.Advanced() {
			t.Errorf("%s (%s) must be Advanced", o.Name, o.Type)
		}
	}
	for _, o := range []Option{
		{Name: "networking.hostName", Type: "string"},
		{Name: "time.timeZone", Type: "null or string"},
		{Name: "services.openssh.enable", Type: "boolean"},
		{Name: "programs.firefox.enable", Type: "boolean"},
		{Name: "environment.shellAliases", Type: "attribute set of (null or string)"},
		{Name: "networking.wireless.networks.<name>.pskFile", Type: "null or absolute path"},
		{Name: "services.syncthing.relay.token", Type: "null or absolute path"},
		{Name: "services.oauth2-proxy.passAccessToken", Type: "boolean"},
		{Name: "services.foo.execWheelOnly", Type: "boolean"}, // a name like code, but on/off
		{Name: "services.printing.enable", Type: "boolean"},
		{Name: "users.users.<name>.extraGroups", Type: "list of string"},
	} {
		if o.Advanced() {
			t.Errorf("%s (%s) must not be Advanced", o.Name, o.Type)
		}
	}
}

// TestAgentRestricted: what opens the machine, moves name lookups or
// changes every shell is the user's call, never an agent's.
func TestAgentRestricted(t *testing.T) {
	for _, n := range []string{"services.openssh.enable", "services.tailscale.enable", "networking.firewall.enable",
		"networking.firewall.allowedTCPPorts", "services.foo.openFirewall", "networking.nameservers",
		"networking.extraHosts", "networking.hosts", "programs.ssh.knownHosts", "environment.variables",
		"environment.sessionVariables.LD_PRELOAD", "environment.shellAliases", "programs.bash.shellAliases",
		"services.xrdp.enable", "services.syncthing.settings.gui.port"} {
		if AgentRestricted(n) == "" {
			t.Errorf("%s must be restricted for agents", n)
		}
	}
	for _, n := range []string{"programs.firefox.enable", "time.timeZone", "services.printing.enable",
		"networking.hostName", "networking.networkmanager.enable", "environment.systemPackages"} {
		if AgentRestricted(n) != "" {
			t.Errorf("%s must be allowed for agents", n)
		}
	}
}
