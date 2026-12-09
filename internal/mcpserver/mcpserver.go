// Package mcpserver exposes the gennix actions as an MCP server (stdio), so an
// agent can read and build the NixOS system configuration. It is a thin layer
// over internal/app; the CLI uses exactly the same actions.
// Deploying (nixos-rebuild switch) is deliberately NOT available here: a human
// does that.
package mcpserver

import (
	"context"
	"fmt"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gennix/internal/app"
	"gennix/internal/configs"
)

const instructions = `gennix builds named NixOS configurations (each in ~/nixos/<name> with its own version history). It never touches the running
system: the user deploys a configuration themselves. Start with list_configs; create_config makes a new one from the current system,
from another configuration, or clean; select_config picks the one the other tools work on.
1. Understand first: config_overview (what is set where), explain_option (meaning + evaluated value), list_categories /
   search_options / option_info (all ~26k NixOS options with docs), search_packages / package_info (nixpkgs, with descriptions).
2. Change: apply_changes (several changes at once, verified once — preferred), or set_option / unset_option / add_packages /
   remove_packages. Every change is type-checked, written in place (comments and formatting preserved), verified by a full
   NixOS evaluation (rolled back automatically if NixOS rejects it) and recorded as a new version. Use dry_run=true to preview.
3. history / show_version / restore_version / undo_last manage versions. Deploying is NOT available here: tell the user to run
   "gennix vm" to try the configuration in a VM and "gennix apply" to deploy it.`

type noArgs struct{}
type upgradeArgs struct {
	Major bool `json:"major,omitempty" jsonschema:"true: to the next NixOS release; false: newest revision of the current release"`
}

type adoptArgs struct {
	Source string `json:"source" jsonschema:"a directory, a .nix file, github:owner/repo or a git URL"`
	Name   string `json:"name" jsonschema:"name of the new configuration"`
	Host   string `json:"host,omitempty" jsonschema:"the machine, for a flake that configures several"`
}

type inspectArgs struct {
	Source string `json:"source" jsonschema:"a directory, a .nix file, github:owner/repo or a git URL"`
	Host   string `json:"host,omitempty" jsonschema:"the machine, for a flake that configures several"`
}

type createArgs struct {
	Name  string `json:"name" jsonschema:"name of the new configuration (lowercase, digits, . _ -)"`
	From  string `json:"from,omitempty" jsonschema:"system (default) or the name of an existing configuration"`
	Clean bool   `json:"clean,omitempty" jsonschema:"start from a clean, minimal configuration"`
}

type configArgs struct {
	Name string `json:"name" jsonschema:"configuration name"`
}

type setArgs struct {
	Name   string `json:"name" jsonschema:"NixOS option name, e.g. services.openssh.enable"`
	Value  any    `json:"value" jsonschema:"JSON value: string, boolean, number, list or object"`
	DryRun bool   `json:"dry_run,omitempty" jsonschema:"only show the diff, do not write"`
}

type nameArgs struct {
	Name   string `json:"name" jsonschema:"NixOS option name"`
	DryRun bool   `json:"dry_run,omitempty" jsonschema:"only show the diff, do not write"`
}

type packagesArgs struct {
	Names  []string `json:"names" jsonschema:"nixpkgs attribute names, e.g. git or python3Packages.requests"`
	DryRun bool     `json:"dry_run,omitempty" jsonschema:"only show the diff, do not write"`
}

type changesArgs struct {
	Changes []app.Change `json:"changes" jsonschema:"list of changes: {option, value} to set, {option, unset: true} to remove, {add_packages: [...]} / {remove_packages: [...]}"`
	DryRun  bool         `json:"dry_run,omitempty" jsonschema:"only show the diff, do not write"`
}

type choicesArgs struct {
	Name  string `json:"name" jsonschema:"NixOS option name, e.g. time.timeZone or users.users.alice.extraGroups"`
	Query string `json:"query,omitempty" jsonschema:"optional filter (for packages: search words)"`
	Limit int    `json:"limit,omitempty" jsonschema:"max values (default 50)"`
}

type searchArgs struct {
	Query string `json:"query" jsonschema:"search words; matched against name and description"`
	Limit int    `json:"limit,omitempty" jsonschema:"max results (default 20)"`
}

type categoryArgs struct {
	Category string `json:"category,omitempty" jsonschema:"category number or name; empty lists all categories"`
	Group    string `json:"group,omitempty" jsonschema:"group number or key within the category, e.g. services.openssh"`
}

type versionArgs struct {
	Version string `json:"version" jsonschema:"version id from history"`
}

func result(s string, err error) (*mcp.CallToolResult, any, error) {
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}, nil, nil
}

// calls serialises tool calls: the SDK runs them concurrently, and a call's
// dry_run and selection must never leak into another call.
var calls sync.Mutex

func tool[In any](srv *mcp.Server, name, desc string, fn func(context.Context, In) (string, error)) {
	mcp.AddTool(srv, &mcp.Tool{Name: name, Description: desc},
		func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
			calls.Lock()
			defer calls.Unlock()
			return result(fn(ctx, in))
		})
}

// Run starts the server on stdin/stdout and blocks until the client stops.
func Run(ctx context.Context, a *app.App, store *configs.Store, version string) error {
	// The agent keeps its own selection: creating or selecting a configuration
	// here never changes the one the user works on (and deploys) with gennix.
	store.KeepSelection = true
	// An agent never makes Advanced changes (boot, file systems, who can log
	// in or become root): only the user can, with --advanced or in the TUI.
	a.Advanced, a.Agent = false, true
	srv := mcp.NewServer(&mcp.Implementation{Name: "gennix", Version: version}, &mcp.ServerOptions{Instructions: instructions})

	// Configurations
	tool(srv, "list_configs", "List the named configurations: which one is selected, where it came from, and which one is deployed (running).",
		func(ctx context.Context, _ noArgs) (string, error) { return ConfigList(store, a.ConfigName) })
	tool(srv, "create_config", "Create a new named configuration and select it. from=\"system\" (default) copies the current system's configuration, from=<name> copies another configuration, clean=true starts minimal (keeps this machine's hardware setup).",
		func(ctx context.Context, in createArgs) (string, error) {
			var c configs.Config
			var err error
			switch {
			case in.Clean:
				c, err = store.NewClean(in.Name)
			case in.From == "" || in.From == "system":
				c, err = store.NewFromSystem(in.Name)
			default:
				c, err = store.NewFrom(in.Name, in.From)
			}
			if err != nil {
				return "", err
			}
			a.Select(c)
			return fmt.Sprintf("Created configuration %q (%s) and selected it for this session.%s", c.Name, c.From, app.SecretsNote(c.Secrets)+app.PlainSecretsNote(c.Main(), c.Dir)), nil
		})
	tool(srv, "adopt_config", "Create a new named configuration from another configuration (directory, file, github:owner/repo or git URL), made to fit this machine: this machine's hardware settings, host name and stateVersion, and the user's account. Inspect it first with inspect_config. Nothing on the system changes.",
		func(ctx context.Context, in adoptArgs) (string, error) {
			return a.Adopt(ctx, store, in.Source, in.Name, in.Host, false)
		})
	tool(srv, "select_config", "Select the configuration that the other tools work on.",
		func(ctx context.Context, in configArgs) (string, error) {
			c, err := store.Get(in.Name)
			if err != nil {
				return "", err
			}
			a.Select(c)
			return fmt.Sprintf("Now working on configuration %q (in this session; the user's own selection is unchanged).", c.Name), nil
		})

	// Reading
	tool(srv, "inspect_config", "Read-only: explain a NixOS configuration (e.g. someone else's: a directory, a file, or github:owner/repo) in plain language — what it sets up, software, users, hardware it assumes, what to be careful with — and compare it with the selected configuration. Nothing of it is evaluated or run.",
		func(ctx context.Context, in inspectArgs) (string, error) { return a.Inspect(ctx, in.Source, in.Host) })
	tool(srv, "config_overview", "Read-only: everything set in the user's configuration, per file, with line, value and whether gennix can edit it (fixed value / package list) or not (computed code).",
		func(ctx context.Context, _ noArgs) (string, error) { return a.Overview() })
	tool(srv, "explain_option", "Read-only: explain one option with NixOS' own docs, its REAL value in this system (full evaluation, a few seconds), its default, and which file/line sets it.",
		func(ctx context.Context, in nameArgs) (string, error) { return a.Explain(ctx, in.Name) })
	tool(srv, "list_categories", "Browse all NixOS options by category: no arguments lists the categories; with category lists its groups; with category and group lists the options with docs and current values.",
		func(ctx context.Context, in categoryArgs) (string, error) {
			var args []string
			if in.Category != "" {
				args = append(args, in.Category)
				if in.Group != "" {
					args = append(args, in.Group)
				}
			}
			return a.Categories(ctx, args)
		})
	tool(srv, "search_options", "Search all NixOS options (same catalogue as search.nixos.org) by name and description; shows type and whether it is already set in the config.",
		func(ctx context.Context, in searchArgs) (string, error) {
			return a.SearchOptions(ctx, in.Query, defLimit(in.Limit))
		})
	tool(srv, "option_info", "Docs, type, category and default of one option from the catalogue (fast, no evaluation) plus its value in the config files.",
		func(ctx context.Context, in nameArgs) (string, error) { return a.OptionInfo(ctx, in.Name) })
	tool(srv, "option_choices", "The values an option can take, when known: fixed values of its type, locales, time zones, keyboard layouts, groups and users, kernel modules, network interfaces, disks, filesystem types, video drivers, fonts, packages, … Says whether only these values are valid or they are suggestions. Use it before set_option to pick a valid value.",
		func(ctx context.Context, in choicesArgs) (string, error) {
			return a.ChoicesText(ctx, in.Name, in.Query, defLimitN(in.Limit, 50))
		})
	tool(srv, "search_packages", "Search nixpkgs (same data as search.nixos.org) by name and description. [x] = installed. Read the descriptions to pick the right package.",
		func(ctx context.Context, in searchArgs) (string, error) {
			return a.SearchPackages(ctx, in.Query, defLimit(in.Limit))
		})
	tool(srv, "package_info", "Version, description and homepage of one package, and whether it is installed.",
		func(ctx context.Context, in nameArgs) (string, error) { return a.PackageInfo(ctx, in.Name) })
	tool(srv, "list_packages", "Packages in environment.systemPackages of the config, with descriptions.",
		func(ctx context.Context, _ noArgs) (string, error) { return a.ListPackages(ctx) })

	// Changing (each: type check → in-place edit → full verification → new version)
	tool(srv, "apply_changes", "Apply several changes at once (one verification, one version). Preferred over single calls when changing more than one thing.",
		func(ctx context.Context, in changesArgs) (string, error) {
			return with(a, in.DryRun, func() (string, error) { return a.Apply(ctx, in.Changes) })
		})
	tool(srv, "set_option", "Set one NixOS option, e.g. name=\"services.openssh.enable\" value=true. Replaces an existing fixed value in place or inserts a new line.",
		func(ctx context.Context, in setArgs) (string, error) {
			return with(a, in.DryRun, func() (string, error) { return a.SetOption(ctx, in.Name, in.Value) })
		})
	tool(srv, "unset_option", "Remove an option line from the configuration so the NixOS default applies again.",
		func(ctx context.Context, in nameArgs) (string, error) {
			return with(a, in.DryRun, func() (string, error) { return a.UnsetOption(ctx, in.Name) })
		})
	tool(srv, "add_packages", "Install packages: add them to the user's own environment.systemPackages list.",
		func(ctx context.Context, in packagesArgs) (string, error) {
			return with(a, in.DryRun, func() (string, error) { return a.EditPackages(ctx, in.Names, nil) })
		})
	tool(srv, "remove_packages", "Uninstall packages: remove them from environment.systemPackages.",
		func(ctx context.Context, in packagesArgs) (string, error) {
			return with(a, in.DryRun, func() (string, error) { return a.EditPackages(ctx, nil, in.Names) })
		})

	// Versions
	tool(srv, "system_status", "Read-only: does the running NixOS system match what the selected configuration builds now? Answers up to date, restart recommended, applied only until restart, starts at next restart, built but not applied, rebuild needed, or unknown. Evaluates without building (a few seconds, then cached).",
		func(ctx context.Context, in struct{}) (string, error) { return a.DriftText(ctx, false), nil })
	tool(srv, "history", "Recent versions of the configuration.",
		func(ctx context.Context, _ noArgs) (string, error) { return a.History(20) })
	tool(srv, "show_version", "Show what one version changed (diff).",
		func(ctx context.Context, in versionArgs) (string, error) { return a.ShowVersion(in.Version) })
	tool(srv, "restore_version", "Set the configuration back to an earlier version (recorded as a new version, so it can be undone).",
		func(ctx context.Context, in versionArgs) (string, error) { return a.Restore(ctx, in.Version) })
	tool(srv, "undo_last", "Go back to the version before the latest one.",
		func(ctx context.Context, _ noArgs) (string, error) { return a.Undo(ctx) })

	// Checking
	mcp.AddTool(srv, &mcp.Tool{Name: "verify_system",
		Description: "Verify the complete configuration: syntax of every imported file + full NixOS evaluation (nothing is built or deployed)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ noArgs) (*mcp.CallToolResult, any, error) {
			calls.Lock()
			defer calls.Unlock()
			s, ok, err := a.Verify(ctx)
			if err != nil {
				return nil, nil, err
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}, IsError: !ok}, nil, nil
		})
	tool(srv, "check_nixos_update", "Read-only: what moving the selected configuration to newer NixOS code would change. major=false: the newest revision of its release (security fixes); major=true: the next release (e.g. 26.11 → 27.05), with the renamed options, the release notes that concern this machine, and the check against the new code. Downloads the new NixOS code; nothing is saved or deployed. Only the user can carry it out (gennix update / gennix upgrade).",
		func(ctx context.Context, in upgradeArgs) (string, error) { return a.CheckUpgrade(ctx, in.Major) })
	tool(srv, "refresh_catalogues", "Make the package and option catalogues match the NixOS release the configuration builds with (downloads only when they differ; gennix also does this by itself).",
		func(ctx context.Context, _ noArgs) (string, error) {
			if changed, note := a.SyncCatalogues(ctx); changed || note != "" {
				return note + "\n", nil
			}
			return "The catalogues already match the release the configuration builds with.\n", nil
		})

	return srv.Run(ctx, &mcp.StdioTransport{})
}

func defLimit(n int) int {
	if n <= 0 {
		return 20
	}
	return n
}

// with runs fn with DryRun temporarily set (safe: tool calls are serialised).
func with(a *app.App, dry bool, fn func() (string, error)) (string, error) {
	prev := a.DryRun
	a.DryRun = dry
	defer func() { a.DryRun = prev }()
	return fn()
}

// ConfigList renders the configurations for the list_configs tool.
func ConfigList(store *configs.Store, cur string) (string, error) {
	list, _, err := store.List()
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "No configurations yet. Use create_config.", nil
	}
	deployed := store.Deployed()
	var out string
	for _, c := range list {
		line := fmt.Sprintf("%s — %s", c.Name, c.From)
		if c.Name == cur {
			line += " [selected]"
		}
		if c.Deployed != nil {
			line += fmt.Sprintf(" [deployed %s]", c.Deployed.When.Local().Format("2006-01-02 15:04"))
			if c.Name == deployed {
				line += " [running]"
			}
		}
		out += line + "\n"
	}
	return out, nil
}

func defLimitN(n, def int) int {
	if n <= 0 {
		return def
	}
	return n
}
