# gennix design: configurable and verifiable NixOS, reliably

This document combines five research tracks (merge semantics, structured types,
option sources and flakes, robust editing, and deploy/validation/sync) into one
design. Claims marked **[V]** were verified by experiment on NixOS 26.11.937 /
Nix 2.35.6; **[R]** means read in nixpkgs source or official docs.

## 1. Purpose and principles

gennix is a **config builder** for NixOS, for people who do not want to learn the
Nix language. You build named configurations, try them, and deploy one. Use it
from the CLI, a TUI, or let an agent drive it over MCP.

Principles, in priority order:

1. **Every step can be checked and undone.** gennix may refuse a change. It
   deploys only the system it built and checked, on trial first, with the
   previous system kept in the boot menu; it refuses what it can tell would
   lock you out or not boot on this machine; every change it keeps is a
   version. The limits are stated, not hidden: going back restores the system,
   not the data programs changed while it ran, and checks cannot prove that
   every program works on every machine.
2. **Nix is the referee.** gennix does not reimplement Nix semantics. It asks the
   evaluator, and treats its own understanding as a convenience layer for the UI.
3. **Safe by default, powerful behind "Advanced".** Settings that can stop a
   machine from booting or lock you out are hidden in the basic view.
4. **Edits look hand-written.** Changes are minimal byte-range edits that keep
   comments, layout and style. No silent whole-file reformatting.
5. **Every change is explained.** You see the change in plain language and as a
   diff, then what NixOS made of it, before anything is deployed.

## 2. How NixOS configuration works (what gennix relies on)

- **Modules and options.** A configuration is a tree of modules (`imports`). Every
  module sets *options*. NixOS declares about 26k options, each with a *type*,
  default and description. Your own modules can declare more (`options.my.*`),
  and so can Home Manager (about 7.9k, under `home-manager.users.<name>`).
- **Merging** [V]. Definitions of one option from all modules are merged per type:
  - Single values (bool, int, str, enum, path) must agree; differing values are
    a conflict.
  - `package`/`uniq`/`raw` allow only one definition, even an equal one.
  - Lists concatenate.
  - Attribute sets and submodules merge key by key.
  - `lines`/separated strings join in `mkOrder` order.
  - An option's `apply` can reshape the result (the firewall port list is sorted
    and de-duplicated).
- **Priorities** [V]. Before merging, only the definitions with the numerically
  lowest priority survive:

  | Wrapper | Priority |
  |---|---|
  | `mkVMOverride` | 10 |
  | `mkForce` | 50 |
  | plain value | 100 |
  | `mkDefault` | 1000 |
  | option default | 1500 |

  A value that loses **disappears completely**: the evaluated `files` and
  `definitionsWithLocations` only list the winners. gennix must therefore know
  your definition and its priority from its own parse, and compare.
- **Laziness** [V]. Evaluating the system only type-checks options something
  reads. A bad value in an unread option (`my.gaming.resolution = "8k"` in an
  enum) passes a plain `toplevel` evaluation. It is caught only when that path
  is forced.
- **Renamed and removed options** [V]. These are hidden from `options.json`:
  848 renamed, 931 removed and 36 changed in 26.11. They work through
  warnings, or fail through assertions. A deprecation catalogue can be built
  from one evaluation in about 1.7 s.
- **Assertions and warnings** [V] can be read cheaply from
  `config.assertions`/`config.warnings`, without building. Some warnings only
  reach stderr (`trace:`, `evaluation warning:`).
- **Hardware.** The kernel and udev detect most hardware at boot, so the
  configuration does not describe it. What *is* fixed lives in
  `hardware-configuration.nix`:
  - the initrd modules needed to read the root disk;
  - file systems by UUID;
  - EFI vs BIOS boot;
  - microcode, and explicit drivers.

  This part is per machine. It is generated without root by
  `nixos-generate-config --show-hardware-config` [V].
- **Generations.** Every deploy is a generation. Older generations stay in the
  boot menu, which is the last-resort rollback. `system.stateVersion` fixes
  stateful defaults; it never upgrades anything and must never be bumped by a
  tool.

## 3. Architecture

```
            CLI ─┐
            TUI ─┼─ app (actions) ─┬─ Backend (eval/build/deploy: channel | flake)
            MCP ─┘                 ├─ Catalogue (option sources + types + deprecations)
                                   ├─ Source model (tree-sitter CST, classification)
                                   ├─ Editor (byte-range primitives)
                                   ├─ Validator (layered, see §5)
                                   └─ Store (named configs, git via go-git, sync, secrets)
```

### 3.1 Backend (channel now, flakes later)

```go
type Backend interface {
    Eval(ctx, fn NixFn, args) ([]byte, error)        // lambda over {config, options, lib}
    Verify(ctx, touched [][]string) (VerifyResult, error)
    Build(ctx) (storePath string, err error)
    Activate(ctx, storePath, mode string) error      // test | switch | boot
    Fingerprint() string                             // nixpkgs rev + HM rev
}
```

**Channel backend.** Evaluates `import <nixpkgs/nixos> { configuration = … }` via
`nix-instantiate`, builds with `nix-build`, and deploys through
`nixos-rebuild --store-path` (§5).

**Flake backend.** Evaluates
`(builtins.getFlake "git+file://…").nixosConfigurations.<host>`. Before
evaluating it must:
- `git add -N` new files, because untracked files are invisible to flakes [V];
- rewrite `<nixpkgs/…>` imports to `inputs.nixpkgs + "/…"`, because pure
  evaluation rejects them [V].

Migrating a channel config to a flake means generating a minimal `flake.nix`
around the existing configuration, then checking that the set option values
are unchanged.

### 3.2 Catalogue: one evaluation, all option sources [V]

`lib.optionAttrSetToDocList` on the user's own evaluated configuration gives
everything in about 2.4 s:
- the upstream options (26,085 visible);
- the user's own options (filtered by declaration path inside the config dir);
- Home Manager options (via `getSubOptions`, when HM is imported).

It matches the exact nixpkgs revision in use. The catalogue is cached per
`Fingerprint()`. The downloaded `options.json.br` becomes a first-run/offline
fallback. Every option records:
- **Source:** `nixos`, `yours:<file>` or `home:<user>`;
- **Category:** NixOS' module tree, mapped to user-facing categories (done);
- **Advanced flag:** see §4.3.

Structured types come from a schema dump (`type.name`, `functor.payload`,
`nestedTypes`, `getSubOptions`), about 0.9 s per option family [V]:
- enum values, regex patterns and placeholders are real data;
- integer bounds only exist in the description text and are parsed from it.

Two gaps need extra data:
- `listOf (attrsOf port)` (port ranges) is not a submodule, so its fields come
  from a small table of known fields;
- systemd `*Config` sets need a free-form key/value editor.

### 3.3 Source model and editor

- **Grammar.** Vendor upstream tree-sitter-nix into `internal/tsnix` (MIT, a
  9-line cgo binding). The pinned go-sitter-forest grammar fails on trailing
  commas in function arguments (`{ a, b, }:`, the alejandra style). That broke
  96 of 855 real-world files; with the current upstream grammar the count is 0
  [V].
- **Paths** are `[]string` everywhere, and segments are quoted only when
  rendering. This fixes `environment.etc."foo.conf"` and `fileSystems."/"`.
- **Classification** shown in the TUI, each with a plain-language reason:

  | Kind | Behavior |
  |---|---|
  | Value, Text block, List, Package list | editable |
  | Default / Forced | editable; the wrapper is kept |
  | Via variable | edits the `let` binding when it is used once and is a literal |
  | Conditional (mkIf) | read-only |
  | Calculated | read-only |
  | Follows another setting | read-only |
  | Generated file | read-only |
  | Set elsewhere | read-only |

  Every read-only row offers one escape hatch: **Override** (Advanced).
- **Primitives** are byte-range splices, and each one re-parses its result:
  - **SetValue** keeps the wrapper and the string style (`''…''` stays a block).
  - **ListEdit** handles `with pkgs; […]`, `[ pkgs.a ]` and
    `attrValues { inherit (pkgs) …; }`. It skips comments, keeps the layout
    (one item per line or inline), and edits only the left side of `++`.
  - **SetField / AddItem / RenameItem / RemoveItem / ListAppend / ListRemove /
    ListSetField** cover named items (`users.users.<name>`, `fileSystems."<path>"`,
    `networking.interfaces.<name>`) and lists of records (WireGuard peers,
    addresses). They were verified end-to-end on fixtures.
  - **Insert** follows a deterministic placement rule:
    1. Insert into the explicit `config = {}` if there is one.
    2. Otherwise into the longest existing nested block for the path's prefix,
       e.g. `jack.enable` goes into `services.pipewire = { … }`.
    3. Otherwise after the last binding with the same prefix.
    4. Otherwise before `system.stateVersion`.

    Insert never converts between dotted and nested style.
  - **Unset** also removes the trailing comment, an orphaned heading comment,
    and an emptied parent block.
  - **Override** writes `lib.mkOverride (p-1) v` into `gennix-overrides.nix`,
    which is imported once. It is used for code-defined values and for
    `hardware-configuration.nix`.
- **Formatting.** Keep edits minimal. Running nixfmt over whole files would
  rewrite most configs (only 51 of 284 alejandra-formatted files are
  nixfmt-clean [V]), so "Format with nixfmt" is an explicit action with its own
  version.

## 4. Configurable in the TUI

### 4.1 Navigation (exists)

Configurations › category › group › option, plus search and software. The
detail pane shows the docs. A pending pane collects changes with a live diff;
`s` applies them as one verified version.

### 4.2 What the detail pane must show

```
Effective:  "no"                (forced, by other.nix)
Yours:      "yes"               (configuration.nix:41) - OVERRIDDEN, has no effect
Default:    "prohibit-password"
Source:     NixOS · Network Services › services.openssh
```

For lists it shows "92 packages: 7 yours, 85 from 23 modules". Values in this
pane come from a **probe**: one evaluation for many paths (2–3.5 s) [V],
returning `highestPrio`, the winners, `readOnly`, `aliasOf`, `removed`, the
value, the default, and the assertions and warnings.

### 4.3 Basic vs Advanced

The basic view hides options whose wrong value can make a machine unbootable,
lock you out, or corrupt state. These are behind **Advanced**, which shows an
extra explanation and confirmation:
- `boot.*` (loader, kernel, initrd), `fileSystems`, `swapDevices`,
  `hardware-configuration.nix`, and `system.stateVersion`;
- `users.mutableUsers`, removing users from `wheel`, and `security.sudo`/`pam`;
- `nix.*` daemon settings and `systemd.*` low-level settings;
- `networking.interfaces`/`systemd.network`, when the target machine is
  remote;
- writing `mkForce`/overrides and raw Nix expressions;
- deploy modes `boot`/`test` and flake input updates.

### 4.4 Widgets by type

| Type | Widget |
|---|---|
| bool | toggle |
| enum | picker |
| int with bounds | numeric field showing its range |
| `strMatching` | text field with the pattern as a hint; red until it matches |
| `nullOr` | adds "(unset)" |
| `listOf` scalar | chip editor |
| `attrsOf` scalar / freeform | key/value table |
| `attrsOf submodule` | collection view: add, rename, delete; enter opens a form |
| `listOf submodule` | record table: append, delete, reorder; enter opens a form |
| package | package picker |

Forms stack with a breadcrumb (`users.users › alice › subUidRanges[0]`).
Validators run on every keystroke.

Every option carries a source badge: `[NixOS]`, `[Yours: modules/gaming.nix]`
or `[Home: alice]`. A "Your modules" category lists your own options.

## 5. Validation: layered, nothing deployed unless every layer passes

| # | Layer | When | Catches |
|---|---|---|---|
| L0 | Input validator (type tree) | keystroke | wrong type, enum, range, pattern, required field |
| L1 | Re-parse (tree-sitter) | every edit | an edit that would produce invalid Nix |
| L2 | Pre-write probe | before writing | override loss (your value would lose to `mkForce` or a module), conflicting definitions, read-only options, deprecated names (suggests the new one) |
| L3 | Verify | after writing (rolled back on failure) | evaluation errors, **forced edited paths** (the laziness gap), failed assertions, warnings |
| L4 | Build | deploy | the full closure, without root; GC-rooted store path `$NEW` |
| L5 | Boot test (optional: `apply --boot-test` or `gennix boottest`) | deploy | system state, failed units, login, DM screenshot, journal errors |
| L6 | Lockout guards | deploy | loss of access or a non-booting machine |
| L7 | Trial activation | deploy | runtime failures on real hardware |

**L3: forced edited paths.** Verify adds `deepSeq` of every path the edit
touched (+0.4 s) [V].

**L4: unpinned fetches.** The build warns about `fetchGit`/`fetchTarball`
without `rev`/`sha256`.

**L5: boot test.** It waits with `systemctl is-system-running --wait`. The
current check reads too early and saw `starting` [V]. Failed units are
classified:
- **VM/hardware:** inactive with `ConditionResult=no`, or units such as fwupd,
  tlp and bluetooth;
- **real:** a unit you enabled;
- **unknown:** anything else.

It also checks that firewall ports from the config are listening, and runs
`su -l <user> -c true`. Results read "boots in a VM", never "will boot".

**L6: lockout guards** (no root needed) [V]:
- you stay in `wheel` and sudo still works;
- every normal user can log in (your user has no password option, so on a
  fresh machine it would be locked);
- every `fileSystems` and swap device exists in `/dev/disk`;
- the loader matches the firmware (EFI vs BIOS);
- the microcode vendor matches the CPU and `hostPlatform` matches the machine;
- `stateVersion` is unchanged;
- `/boot` has room: one generation is about 63 MB with `linuxPackages_latest`
  and nothing limits the number of generations, so gennix suggests
  `configurationLimit`.

**L7: trial activation.** Deploy is a state machine:

1. **Preview.** If `$NEW` is the running system, it reports "already running"
   and stops. Otherwise it shows:
   - which units change, by diffing `etc/systemd/system`;
   - whether a reboot is needed (kernel, initrd, init interface);
   - whether switch inhibitors force a "deploy for next boot";
   - free space on `/boot`.
2. **Trial.** It arms a root watchdog first:
   `systemd-run --on-active=120 …/profiles/system/bin/switch-to-configuration test`.
   Then it runs `nixos-rebuild test --store-path $NEW`. The TUI asks "Is
   everything working? [Keep] [Undo]". If gennix crashes or the session
   freezes, the system reverts by itself. The GNOME session survives, because
   display managers have `restartIfChanged = false` [R].
3. **Commit.** On Keep it stops the watchdog, then runs
   `nixos-rebuild switch --store-path $NEW`. It records the git revision in
   `system.configurationRevision` and marks the config as deployed.
4. **Failure.** `switch-to-configuration` exit codes [R] are mapped to plain
   language, and the system is reverted at once:

   | Code | Meaning |
   |---|---|
   | 1 | check, boot loader or lock failure |
   | 2 | activation script failed |
   | 4 | units failed |
   | 100 | needs a reboot: offer "deploy for next boot" |

5. **Rollback.** `gennix rollback` lists generations with their config
   revision. Last resort: the previous entry in the boot menu.

**Critical fix.** `apply` must activate the exact store path it built. Today it
re-evaluates as root through `nixos-rebuild switch`, with root's channel and an
unpinned `fetchGit`. That can deploy a system that was never tested [V].

## 6. Store, multiple machines, sync and secrets

- **Layout.** All configurations live in `~/nixos` as one git repo (go-git):
  - `~/nixos/<config>/configuration.nix`, shared by all machines;
  - `~/nixos/<config>/machines/<label>/hardware-configuration.nix`, one per
    machine;
  - `~/nixos/.gennix.json`, git-ignored, holding machine-local state (this
    machine's label, deploy history).

  At build time gennix generates a wrapper that imports the config, this
  machine's hardware file, and this machine's host name and `stateVersion`.
- **New machine.** `gennix clone`, then pick a config. gennix says "made on
  lamport (ThinkPad T480s); this computer needs its own hardware file",
  generates the file, and lists the mismatches: nixos-hardware imports,
  kvm-intel vs kvm-amd, GPU, LUKS, interface names, `resumeDevice`, and
  ThinkPad-only services.
- **GitHub.**
  - **`gennix github connect`** uses the OAuth device flow (no secret, `repo`
    scope). Fallbacks: a pasted fine-grained PAT, `gh auth token` or SSH. The
    token is stored in Secret Service or a 0600 file, never in `~/nixos`. The
    repo is created **private** (`POST /user/repos`).
  - **`gennix sync`** steps:
    1. run the secret scan;
    2. commit;
    3. fetch;
    4. fast-forward, or merge per file (go-git only fast-forwards, so gennix
       writes the merge commit itself when the changed paths don't overlap);
    5. on a real conflict, offer "mine / theirs / keep both as a new config".
       Never write conflict markers.
- **Secret scan** blocks commits and pushes:
  - **Option names:** `password`, `initialPassword`, `hashedPassword`,
    `initialHashedPassword`, `*.privateKey`, `psk`, `pskRaw`, `auth`,
    `sae_password`;
  - **Name pattern:** `(?i)(token|secret|apikey|api_key|passw|credential)\s*=\s*"`;
  - **Value patterns:** `-----BEGIN … PRIVATE KEY-----`, `AGE-SECRET-KEY-1`,
    GitHub, AWS and Slack token formats, and crypt hashes;
  - **Allowed:** `*File = "/run/secrets/…"` paths.

  Repos must be private even for hashes: weak passwords crack offline, and
  configs reveal your name, hostnames, UUIDs and installed software.
- **Secrets (sops-nix).**
  - Generate age keys in Go (`filippo.io/age`). The machine key goes to
    `/var/lib/sops-nix/key.txt` in one sudo step; this machine has no SSH host
    keys.
  - Write `.sops.yaml` and edit secrets through sops.
  - Generate `hashedPasswordFile = config.sops.secrets.<n>.path` with
    `neededForUsers = true`.

## 7. Known defects to fix first (found by the research)

| # | Defect | Area | Fix |
|---|---|---|---|
| 1 | `apply` re-evaluates as root, so it can deploy an untested system | deploy | `--store-path $NEW` |
| 2 | Verify misses bad values in unread options | validation | force the edited paths |
| 3 | A plain value written where a module uses `mkForce` silently has no effect | validation | pre-write probe (L2) |
| 4 | Trailing-comma configs (alejandra style) cannot be edited | parser | vendor the upstream grammar |
| 5 | Inserting into a module with explicit `config = {}` breaks evaluation | editor | body = config block |
| 6 | Dots in quoted names (`environment.etc."foo.conf"`) produce invalid Nix; `fileSystems."/"` is duplicated | editor | `[]string` paths |
| 7 | A comment inside a list makes it read-only; only the first package list is considered | editor | skip comment nodes; pick the editable list |
| 8 | Unset leaves orphaned comments; multi-line strings and lists lose their layout | editor | primitives in §3.3 |
| 9 | Boot test reads failed units before boot finished | validation | `is-system-running --wait` |
| 10 | A config deployed on a new machine can lock the user out (no password option) | deploy | lockout guard L6 |

## 8. Roadmap

1. **Safety first:** defects 1–3 and 9–10; deploy state machine with trial and
   watchdog; lockout guards.
2. **Editing robustness:** vendored grammar, `[]string` paths, the full primitive
   set with golden tests and corpus property tests (round-trip invariants over
   855 real files), defects 4–8.
3. **Understanding:** probe-driven detail pane (effective vs yours), deprecation
   catalogue, own-options and Home Manager catalogue from one evaluation,
   Basic/Advanced split.
4. **Structured editing:** schema dump, collection/record/form views, widgets per
   type; networking and users first.
5. **Multi-machine and sync:** per-machine hardware, clone flow, GitHub device
   flow, secret scan, sops-nix.
6. **Flakes:** flake backend, migration, `nix flake update` as an explicit action.

## Sources

- nixpkgs 26.11.937:
  - `lib/modules.nix` (mergeDefinitions, filterOverrides, priorities, rename
    modules)
  - `lib/options.nix`, `lib/types.nix`, `lib/asserts.nix`
  - `nixos/modules/system/activation/{top-level,switchable-system,pre-switch-check}.nix`
  - `pkgs/by-name/sw/switch-to-configuration-ng/src/main.rs`
  - `services/display-managers/generic.nix`
- NixOS manual: option priorities and option types.
- tree-sitter-nix (commits 4b952d9 and bae4c4f, PR #131), nil assists,
  vlinkz/nix-editor, nixfmt 1.5.0.
- go-git v5.19.4; GitHub docs (OAuth device flow, create repository,
  fine-grained PAT permissions).
- deploy-rs, sops-nix, Home Manager (`release-26.11`, `docs/default.nix`).
- Public configs used as corpus: Misterio77/nix-config, mitchellh/nixos-config,
  ryan4yin/nix-config, dustinlyons/nixos-config.

## Status

**Phase 1 (safety): done.** Defects 1, 2, 3, 9 and 10 are fixed:
- `apply` activates the exact built store path, through
  `switch-to-configuration` with the safeguards below; nothing is re-evaluated
  as root.
- `verify` and every change force all fixed values in the configuration (L3).
  Changes whose file does not win are rolled back with an explanation (L2,
  checked after the write).
- Lockout guards (L6). Disk, boot loader and architecture problems block hard.
  Lost admin rights, users who cannot log in and a changed `stateVersion` are
  "risky": they need `--advanced`.
- Deploy preview: already running, changed services, kernel change, a reboot
  still pending, live switch not possible.
- Trial activation with a 120 s root watchdog, then commit to the boot menu.
  `system.configurationRevision` records the configuration version.
  `apply --dry` shows every privileged step without running it.
- The boot test waits for `is-system-running`, checks logins, and classifies
  failed units as VM-only or real; deploy is gated on it.
- `rollback` lists generations and asks for confirmation.

Also fixed along the way: body detection in files that start with a comment,
and quote-aware option paths (`SplitPath`) for forcing values.

Not yet verified for real: the actual sudo steps (trial, watchdog, commit).
They are only exercised through `--dry`, because running them changes the
machine.

**Phase 2 (editing robustness): done.** Defects 4–8 are fixed:
- **Grammar:** the upstream tree-sitter grammar is vendored in
  `internal/tsnix` (MIT). 855 of 855 corpus files now parse; before, 96 did
  not.
- **Paths:** option paths are segment lists end to end
  (`environment.etc."foo.conf"`, `fileSystems."/"`).
- **Editable forms:**
  - values inside `lib.mkDefault`, `mkForce` and `mkOverride N` (the wrapper
    is kept);
  - `[ pkgs.a pkgs.b ]` lists;
  - `with pkgs; [ … ] ++ …`, where only the fixed left part is edited;
  - lists with comments.
- **Package lists:** an item is removed from whichever list holds it, and new
  items go to the main module's list in that list's own style. Package
  changes can span several files.
- **Placement:** new settings go into the longest matching nested block,
  after related settings, or above `system.stateVersion` and its comment.
  They also respect an explicit `config = { … }` and keep one-line spacing.
- **Style:** `''…''` text blocks and one-item-per-line lists keep their shape.
- **Unset** removes:
  - the trailing comment;
  - a heading comment that becomes orphaned (only when the setting was its
    own paragraph);
  - a block that becomes empty;
  - a doubled blank line.
- **Tests:**
  - 20 golden cases, each reviewed by hand;
  - corpus property tests over 855 real files from 4 public repositories:
    651 insert+unset and 34 package add+remove round trips are
    byte-identical, and 5,834 unsets stay valid Nix (0 failures). Run them
    with `GENNIX_CORPUS=dir1:dir2 go test ./...`.

Still open from the editing design:
- edit through a `let` variable;
- the "Override" escape hatch;
- `builtins.attrValues { inherit (pkgs) …; }` lists;
- an explicit "format with nixfmt" action.

**Phase 3 (understanding): done (Home Manager deferred).**
- **Your own options:** options declared by your own modules are extracted
  from one evaluation. It only runs when a file declares options, and the
  result is cached by content. They appear as "Your Modules" with a "yours"
  badge and are type-checked like NixOS options.
- **Who wins:** one probe evaluation per group shows the effective value, the
  winning file and priority, and "your value is OVERRIDDEN". This appears in
  `explain` and in the TUI detail pane.
- **Deprecated options:** a catalogue (cached per channel) turns a renamed,
  removed or changed option into a suggestion (`set` refuses and names the
  new option). `verify` lists outdated names with file and line.
- **Basic / Advanced:** dangerous options (`boot.*`, `fileSystems`, sudo/pam,
  `systemd.*`, `nix.settings`, …) are hidden in the basic view. Changing
  them needs `-advanced` on the CLI or the `a` toggle in the TUI, which
  shows a red ADVANCED pill. An agent (MCP) can never change them: the
  refusal tells it to ask the user, who makes the change themselves.

**Deploy safety, proven end to end.** `tests/deploy.nix` (`nix-build
tests/deploy.nix`, about 80 s) boots a VM with a real EFI boot loader and
activates prebuilt systems through the same trial/watchdog/commit code as
`apply`:
1. declining the trial switches back (2.6 s);
2. killing gennix during the trial: the root watchdog switches back on its own
   (~25 s);
3. an activation where a service fails is reverted at once;
4. "keep" commits to the boot menu, and the system comes back after a reboot.

All four pass.

**Installation:** `default.nix` builds gennix as a package (it uses
`proxyVendor` because go-tree-sitter's C headers are not vendored; the unit
tests run during the build). Use `nix-build`, or `nix-env -f . -i` to
install.

**Plain-language errors: done.** `internal/nixerr` explains Nix output. It
was written against real Nix 2.35 outputs, kept in `testdata/`, and covers:
- a value of the wrong kind;
- an unknown option ("did you mean", or the new name of an outdated one);
- conflicting definitions (each file:line with its value);
- an option that may only be set once;
- an unknown package (closest real names, e.g. nodejs_18 → nodejs_22/24/26);
- a syntax error (with a hint like "a ';' is probably missing");
- a removed option (with NixOS' reason and `gennix unset …`);
- unfree, insecure and broken packages (the exact command to allow them);
- infinite recursion (which option);
- a missing file;
- a build failure (which package, its last log lines, and `nix-store -l`).

Every diagnosis says what is wrong, where (file:line in your configuration)
and how to fix it, preferably as a gennix command. The full Nix output is kept
in `~/.cache/gennix/last-error.log`. It is used by `set` and `pkg add`
refusals, by change verification, `verify`, `explain`, undo/restore and the
deploy build, so the CLI, the TUI and MCP all get it.

**Flakes: done (Home Manager next).**
- **Target abstraction:** every Nix helper receives the evaluated system as
  `sys`. A channel configuration is evaluated through
  `nixos/lib/eval-config.nix`, a flake through
  `(builtins.getFlake "git+file://…?dir=<config>").nixosConfigurations.<host>`.
  Build, VM, checks, probe, own options and deploy facts work for both. New
  files are staged in git first, because flakes only see tracked files. File
  paths Nix reports from the store copy are mapped back to the user's files,
  for "who wins", `explain` and the silent-loss check.
- **`gennix flake init`:**
  - converts a channel configuration to a flake that pins the exact nixpkgs
    revision of the channel;
  - turns unpinned `builtins.fetchGit` / `fetchTarball` in `let` blocks
    (refused by flakes) into locked inputs (`inputs.<name>`, `flake = false`),
    and adds `inputs` to the module arguments;
  - checks that every setting keeps its value (package lists compared by
    name) and that the whole system evaluates, and rolls back completely
    otherwise.

  Tested on a copy of the real configuration (nixos-hardware via fetchGit):
  56/56 settings identical, 13.6 s.
- **`gennix flake update`** updates the inputs, verifies, and restores the
  old lock on failure.
- **Not yet:** the headless boot test for flakes (`gennix vm` works), and the
  catalogue still follows the channel rather than the flake's pinned nixpkgs.

**Planned: understand someone else's configuration.** People share their
configurations. Before using one, gennix should answer "what does this do
for me?":
- import it;
- explain it in plain language (services, programs, hardware assumptions,
  risky settings);
- show what would change compared with your own system;
- try it in a VM.

This builds on overview, explain, who-wins, preview and vm.

**Home Manager (the Home layer): done.**
- **`gennix home init [user]`** sets up Home Manager in the release that
  matches the system's NixOS release:
  - a channel configuration gets a pinned `fetchTarball` (with its sha256);
  - a flake gets a `home-manager` input that follows nixpkgs, and `inputs`
    is added to the module arguments if needed;
  - a `home.nix` is created for the user;
  - `configuration.nix` gets `home-manager.useGlobalPkgs`,
    `home-manager.useUserPackages` and
    `home-manager.users.<user> = import ./home.nix`.

  Everything is verified and rolled back on failure. Tested on a channel copy
  (12.8 s) and a flake copy (10.6 s) of the real configuration.
- **`gennix home <command>`** runs the same commands (set, unset, pkg, option
  search/list/info) on `home.nix`. The catalogue comes from the
  configuration's own Home Manager (5,609 options in five categories: Your
  Programs, Your Services, Home & Files, Look & Desktop, Other). It is
  cached, type-checked, and "did you mean" suggestions come from the Home
  catalogue. Packages go to `home.packages`.
- **In the TUI**, `H` switches between System and Home (pill "HOME · <user>").

**Known weak spot: search ranking.** For example, "ssh server" does not put
`services.openssh.enable` first. This needs synonyms and popularity rather
than only name and description matches.

**Understand a configuration ("what does this do for me?"): first version done.**
`gennix inspect <dir | file | github:owner/repo | git URL> [--host name]` and
the MCP tool `inspect_config` only *read* a configuration (nothing of it is
evaluated or run) and explain:
- **What it sets up**, per category: what is turned on, with NixOS' own
  one-line explanation, and keys of set-like options grouped.
- **Software**, with descriptions.
- **Users**, and which of them are administrators.
- **Hardware it assumes:** disk UUIDs, drivers, CPU, nixos-hardware
  profiles.
- **What to be careful with:**
  - a non-default kernel or kernel parameters;
  - sudo/pam changes, `users.mutableUsers = false`, low-level systemd
    changes;
  - `stateVersion` (keep your own);
  - unfree software, open ports, the firewall turned off, password SSH,
    passwords written in the file;
  - downloaded or external code;
  - how many settings are computed.
- **How it differs from the selected configuration:** turned on, lost,
  software added/lost, hostname/time zone/locale/keyboard/stateVersion.

For flakes it reads the hosts and their local modules from `flake.nix`
without evaluating it. Tested on `/etc/nixos` (0.2 s) and on a 7-machine
public flake. Next: "adopt" a configuration as a new named one with your own
hardware settings swapped in, then `vm`.

**Adopt a configuration: done.** `gennix adopt <source> <name> [--host x]`
(and the MCP tool `adopt_config`) copies another configuration (a flake as a
whole, a directory, or a single file) into a new named configuration and makes
it fit this machine:
- this machine's hardware settings (`nixos-generate-config
  --show-hardware-config`) replace theirs, or are added and imported when
  there were none;
- the host name and `system.stateVersion` become this machine's;
- your user is added as an administrator if it is missing (with a warning
  when `users.mutableUsers = false`);
- hardware profiles that came along are listed;
- it is verified on this machine, and the configuration is kept with a
  diagnosis when it does not evaluate yet (e.g. the owner's secrets).

Configurations may now have their main file in a subdirectory (adopted
flakes: `hosts/<x>/default.nix`), and the store remembers the flake host.
Tested with a made-up AMD/KDE configuration of another machine: 6.3 s, with
minimal edits (host name, stateVersion, your user, hardware file).

**Inspect and adopt in the TUI: done.**
- The start screen (C) has "Look at a configuration — yours or someone
  else's": type a folder, a .nix file or `github:owner/repo`.
- The report screen shows the inspect result full width and colored (✓ turned
  on, ! careful/hardware, + / − compared with yours), and scrolls.
- A flake with several machines first shows a picker.
- `a` adopts it under a name you choose. The result shows what was adapted
  to this machine, and Enter starts working on the new configuration.
- `I` explains the current configuration; `i` on the start screen explains
  the selected one.

Walked through end to end in a TUI snapshot test (start → report → adopt
prompt, plus the 7-machine picker).

### Status: hardening after the independent review (2026-12-06)

An independent review found holes in the safety net. They were fixed, a re-review
found four more (a stale-lock race that let two trials overlap and an exit-code
collision that hid it in the test, Advanced bypassed below freeform attribute
sets, trust laundered through `new --from`, symlinks followed out of someone
else's tree); those are fixed too. Known gaps are listed at the end.

**Deploy safety net (internal/deploy/trial.go).** All root work runs as small
scripts, one sudo call per phase, with tools from the previously running
system:
- *trial*: a host-wide lock (`/run/gennix-trial`; a second deploy is refused),
  a GC root for the running system, watchdog 1 (budget + trial), the activation
  as its own systemd unit with `RuntimeMaxSec` (like nixos-rebuild: it survives
  gennix and the terminal; a hang is stopped), then watchdog 2 for the user's
  window, which starts *after* activation.
- *revert* goes to the system that was **running** before (not the profile, which
  differs after `apply --test`), stops a hanging activation, waits for
  switch-to-configuration's lock with `flock` (only to wait; it takes the lock
  itself), and retries a bounded number of times.
- *keep* registers and switches; if the boot loader cannot be updated (full
  /boot) the profile is rolled back and the half-made generation deleted, so
  profile and boot menu always agree. A running system that is not the boot
  default (power cut between the two) is repaired by the next deploy.
- `rollback [N]` uses the same trial; generations are read from the profile
  links; "running" comes from the running system's `configurationRevision`
  (`gennix:<config>:<version>`), and the stateVersion guard reads the value
  recorded in the running system.

**Versions.** Every change starts from a saved version (`workspace.Clean`), so a
version holds exactly one change; own edits are saved with `save` or dropped with
`discard`. Consecutive undos walk back. `restore` only accepts versions from the
configuration's own history that contain its main file. Copies follow symbolic
links; secret-looking files are git-ignored and reported; the state file is
written atomically under a cross-process lock.

**Agents and other people's code.** MCP tool calls are serialised; the agent
keeps its own selection. Adopted configurations are not evaluated until a person
runs `trust` (`nixos.Target.Untrusted` blocks every evaluation and build).
Security-relevant options (SSH keys, passwords, sudo/security, firewall, /etc,
cron, autologin) are Advanced, with a specific reason. Lists cannot cover every
module, so names and types decide too: an option whose last name part says it
holds code (…Commands, …Script, …Init, …Hook, extra…Config, pre/postStart,
exec…) or a secret as text (psk, token, privateKey, …; not when its type is a
path or on/off) is Advanced (`optindex.Option.Advanced`). Agents have a further
limit, `optindex.AgentRestricted`: remote access (SSH, Tailscale, xrdp, …),
firewall ports and `openFirewall`, name resolution (`networking.hosts`,
`nameservers`, resolved), SSH trust, and environment variables or aliases for
every shell. Those are ordinary choices for a person, but not something a
prompt-injected agent may do unseen.

**Values are data, never code.** Option names and values are rendered by
`nixexpr` (`Quote`, `Value`, `Pkg` as an attribute path), and every value is
parsed back before it is written (`nixsrc.Inert`): a string with `${…}`, a
variable, a function call or a path is refused as an internal error. That net
exists because the escaping of `''…''` blocks once had a hole (2026-12-08
review: a `'` before `${` became `'''${`, which Nix runs); blocks are now only
kept for text without `${` and `''`. Nix strings are read back with
`nixexpr.Unquote` (Nix's rules, not Go's). All configuration writes go through
`nixedit.WriteFile`, which follows symlinks and refuses `/etc`, `/nix/store`,
`/run` and `/boot`; `writable()` also refuses the `system` configuration and
running as root, so "/etc/nixos is never changed" no longer depends on file
permissions. A deploy holds the edit lock from checking to building.

**Tests.**
- `tests/chaos.nix`: 17 rounds in an EFI VM — decline, broken activation script,
  failing service, slow activation (window starts after it), gennix killed during
  a slow and a hanging activation, gennix exiting after activation, `--test`
  then a declined trial (+ garbage collection meanwhile), concurrent deploys
  (also in the same instant), crash during a trial, power cut between register
  and switch, lost sudo, kernel change with reboots, full /boot, rollback to a
  chosen generation, a boot-only change. After every round: on the expected
  system, no gennix units, lock or GC root left, the user still has sudo.
- `tests/cli-e2e.sh`: 46 checks of the CLI and MCP server in a throwaway store
  (adopt/trust, editing and refusals, Advanced reasons, own edits, versions,
  agent isolation, deploy pre-checks).
- `tests/deploy.nix`: the original four deploy scenarios.

**After the re-review.**
- The trial lock is only treated as stale when no gennix unit runs *and* it is
  older than a minute; switch-to-configuration's own exit codes are passed on as
  100+code, apart from gennix's 11–14.
- Keep stops watchdog 2 *before* its checks; then it asks the new system whether
  the user can still use sudo after logging in again (an explicit "not allowed",
  sudo gone, or a local account without a password while sudo wants one) and
  switches back if not. LDAP/SSSD users are not judged.
- Ctrl-C or a closing terminal no longer cuts a root step in half; Ctrl-C at the
  keep question means no.
- gennix's version label is a file in the built system (`gennix-revision`), so a
  flake's own `configurationRevision` keeps working.
- Advanced is checked on the full name (also below freeform attribute sets);
  added: root build hooks, SSH/firewall/udev extras, shell init, password files,
  and extraGroups that amount to root (wheel, docker, libvirtd, …).
- Copies of unreviewed configurations stay unreviewed; the TUI adopt no longer
  trusts (press T). Links out of someone else's tree are refused; copies are
  capped at 256 MB. Secret-looking files get mode 600.
- `discard` also clears files an interrupted change staged and removed.
- A crashed systemd-boot install leaves `loader.tmp`, which blocks every later
  install; keep removes it while holding the deploy lock.

**Known gaps (not done).** No unit tests for deploy, workspace, configs, app and
mcpserver (covered only end-to-end); no TUI rollback; no command to delete or
rename a configuration; no lock between processes editing the *same*
configuration (only the state file is locked); the TUI's lazy catalogue caches
are filled without a lock; sudo-rs's listing wording and a user with a real
password plus `wheelNeedsPassword` are not tested in the VM; `apply` itself (as
opposed to `activate`) is not run in the VM.

### Status: plain-language explanations (2026-12-07)

Every option now has a paragraph "In plain words" (TUI detail pane, `option
info`, `explain`, MCP `option_info`), above the official description.
- **Hand-written, 379 options** (`texts/en/options/*.md`, one Markdown file each, embedded):
  the options real configurations use (`tools/optfreq` over 855 files of four
  public configs, ≥2 uses), the NixOS installer template, a typical
  GNOME laptop configuration, and common newcomer needs. Each has an example
  line and related options. Written by agents from the module sources, then
  fact-checked against NixOS 26.11: 37 of 379 (≈10%) were corrected (e.g.
  PostgreSQL major upgrades start with an *empty* database, not a refusal;
  the NVIDIA module does *not* enable `hardware.graphics.enable`;
  `boot.initrd.systemd.enable` no longer exists).
- **Automatic summary** for every other option: the official first sentence
  made friendlier, the type in plain words, the default, the Advanced reason,
  marked as automatic.
- `TestExplanations` is the quality gate: real option names, real related
  options (or settings below a freeform option), valid Nix examples, 30–140
  words, no marketing filler. Re-run the fact-check when moving to a new NixOS
  release; regenerate the selection with `go run ./tools/optfreq`.

### Status: the software store (2026-12-07)

The software view is a store, not a list of 152,000 packages: groups fold open
and show the most used programs first, a page at a time (12, then 25 more),
applications and terminal programs apart; typing searches everything with the
same ranking (exact name first, then relevance × popularity, applications before
command-line tools, libraries only by name, one entry per program).
- Ranking data is a small overlay keyed by the nixpkgs attribute
  (`internal/pkgindex/overlay.tsv.gz`, ~400 KB, embedded), built by the maintainer
  pipeline in `tools/catalog` from public popularity numbers (Debian popcon,
  Homebrew, Flathub; name collisions filtered by homepage and category) and
  labels by Claude Haiku 5.5 (~$0.47 for all ~8,200 popular programs; refreshes
  cost cents). NixOS's own package list stays the source of what exists.
- gennix never calls an AI service; `TestNoAIInGennix` keeps AI SDKs out of the
  gennix module, and the catalogue tool is a separate module.
- `TestRanking` (pkgindex) is the regression gate for every refresh.
- Fixed on the way: a space typed in the software search installed the selected
  package; it now types a space (space installs only while browsing).

Known gaps: the overlay follows nixos-26.11 attribute names (other channels
mostly share them; unknown programs still show, unranked); "notes" also finds
MuseScore (music notes); chat ranks Discord front-ends above Signal and Element
because they are popular on Flathub.

### Status: option search and overview ranked by real use (2026-12-07)

Option search ranks like the software store: per query word a match in the
option's name counts fully, in its description or explanation half; an exact
name, a top-level setting (hostname: networking.hostName) or the switch of the
thing named (docker: virtualisation.docker.enable) comes first; the rest is
relevance × usage. Usage is how many of 855 real configuration files set the
option (`internal/optindex/usage.tsv`, from tools/optfreq), with options that
have a written explanation counting as used, and a group's use lifting its
options a little. A small synonym list maps newcomer words to NixOS words
(update → upgrade, garbage → gc, keyboard → xkb, wifi → wireless …). Matches
start at a word ("print" is not in "fprintd"). The full overview (B) lists
groups and options most used first. `TestOptionRanking` holds 18 queries
(ssh server, fingerprint, time zone, printer, automatic updates, docker, …);
search takes ~22 ms per typed letter. An empty search explains that desktop
look and feel is not a NixOS option. Fixed: multi-line defaults broke option
rows.

### Status: choosing values from lists (2026-12-07)

Options with a known set of values are chosen from a list (TUI picker: type
to filter, enter to choose; list-valued options toggle entries; for
suggestion lists your own value can be used too), checked on the command line
with a "did you mean", listed with `gennix option choices <option> [filter]`
and over MCP (`option_choices`; `option_info` mentions the list).

| Source | Values |
|---|---|
| the option type | ~750 enums (`one of …`) |
| shipped with gennix (`internal/optindex/choices`, refreshed with `tools/catalog choices`) | glibc locales (the system only holds the ones it built) |
| shipped, curated | filesystem types, mount options, kernel parameters, calendar times, video drivers (from NixOS's own list), sessions, DNS/NTP servers, platforms, well-known groups with what they grant |
| this machine (read-only, no root) | time zones (every zone in /etc/zoneinfo), xkb layouts/variants/options, console keymaps and fonts, groups and users, kernel modules of the running kernel, network interfaces, disks by UUID (lsblk), filesystem labels, installed fonts, Nix experimental features |
| the configuration | users and groups it defines |
| the package catalogue | `package` options (variants of the right program first, e.g. postgresql_18 then _19, _17 …), `list of package`, and the kernel sets for `boot.kernelPackages` (zen, latest, …) |

The mapping from option to kind of value is a rule table
(`optindex.DomainOf`, tested in TestDomains) from a research pass over the
10,472 text options; database users and durations are excluded on purpose.
Exhaustive lists (video drivers, filesystem types, packages, kernels, enums,
locales, time zones) refuse other values; suggestion lists do not. Package
names become package references (`pkgs.postgresql_18`); a single package
reference in a configuration is now editable, and `pkgs` is added to the
module's arguments when needed. My machine has `D` to remove a setting's whole
block (e.g. all of `i18n.extraLocaleSettings`), and unset removes a whole
block. Adding an admin group (wheel, docker, …) needs Advanced; keeping one
does not.

### Status: does the running system match? (2026-12-08)

NixOS does not record whether its configuration files still build what
runs. gennix answers it (`gennix status [--fresh|--json]`, MCP
`system_status`, the TUI header) by evaluating, read-only and without root,
the store path of the system a deploy would build and comparing it with
`/run/current-system`, the default boot entry and `/run/booted-system`
(`internal/drift`). States: up to date · restart recommended (another kernel
runs; only new early boot files is still "up to date") · applied until restart (`test`, or a trial) · starts at next
restart · built but not applied · rebuild needed · another configuration runs
· unknown (never "rebuild needed" when the evaluation fails).

Findings from the research (scratchpad report, 2026-12-07):
- Output paths are compared, not `.drv` files: different derivations can give
  the same system, images register no deriver, copied systems lack the `.drv`.
- `nix-instantiate --eval` is read-only (no `.drv`, no builds; a config that
  needs a build during evaluation fails instead). ~7 s here: the output path
  is a hash over the whole build graph (10,427 derivations for this laptop),
  which Nix rebuilds from scratch on every evaluation (profile, 2026-12-08:
  make-derivation 43% inclusive, the module system 25% self, the manual 11%,
  the configuration itself ~0%).
- So the answer is cached on a **fingerprint** of what the evaluation reads
  (`fingerprintOf`): the expression and arguments, every `<name>` on the
  search path by its store path, the configuration's files byte for byte
  (symlinks followed; unreadable files by size and ctime), and the files and
  folders outside the configuration that its code names. Equal fingerprint,
  equal answer: 0.08 s instead of ~7 s. Nix files are hashed as bytes too,
  not by meaning: their own text can reach the system
  (`system.copySystemConfiguration`, `"${./.}"`, a flake's `self`), so even
  a comment can change the result (an earlier version ignored comments; the
  review of 2026-12-08 showed that is unsound). Answers are not stored when a
  file changed during the evaluation or when not everything could be hashed;
  a fetch counts as pinned only with its own `rev`/`hash`/`narHash`
  attribute, and a fetcher passed around under another name is impure. Reused for a day (a safety net); for an hour when the
  configuration reads what the fingerprint cannot see (unpinned
  `builtins.fetchGit`, `getEnv`, `currentTime`, a path built while
  evaluating). A deploy records what it built, so the check after it needs no
  evaluation at all. This is the missing "verifying trace" / early cutoff
  for evaluation in the terms of *Build Systems à la Carte* (Mokhov,
  Mitchell, Peyton Jones).

- eval-config gives a *different system from the same files* unless it is
  told where it was called from (`modulesLocation`, as `<nixpkgs/nixos>`
  does): the module list is wrapped differently and e.g. systemPackages are
  ordered differently. gennix's channel target now passes it, so gennix and
  nixos-rebuild build identical systems (TestSameSystemAsNixosRebuild).
- A system deployed outside gennix is compared with the plain system; one
  deployed by gennix with the expression gennix deploys (it bakes in its
  version label). When only that label differs, it says so.
- Known limits: unpinned fetches can resolve differently for root and the
  user; user channels in NIX_PATH differ from root's; flags given once to
  nixos-rebuild (-I, --override-input) are invisible. "Up to date" is
  relative to the current channel or lock, not upstream. The same path does
  not prove the activation succeeded.
- Upstream fit: nixos-rebuild-ng (`nixos-rebuild status`), which knows the
  file/flake, host, profile and specialisation; no issue or RFC exists yet.

### Status: apps, items, in-TUI deploy, fast search (2026-12-08)

- **Apps** (`internal/apps`): NixOS modules are linked to the software they
  are about by the module's `<prefix>.package` option (following references
  between package options), else its file name, else `overrides.txt`. The
  module *file* is the unit (sshd.nix also declares a user's SSH keys).
  Curated `desktop.txt` / `homeserver.txt` decide what the Store features;
  the focus is desktop and home-server users, not cluster professionals
  (they use agents through MCP). Server chapters you do not use fold into
  "Server software".
- **Items** (users, groups, drives, interfaces, tunnels, websites): `＋ add …`
  asks a checked name, presets what every item needs, and opens the item;
  several settings of a new item are written as one block in every front end
  (`app.groupNewItems`).
- **Deploy inside the TUI**: `internal/flow` is the deploy state machine with
  a small UI interface, shared by the CLI and the TUI. In the TUI sudo's
  password is asked in a hidden field before the first root step; afterwards
  sudo only runs with `-n`, so it never prompts through the screen. New users
  get their password (chpasswd) after a successful deploy, unless
  `users.mutableUsers = false`.
- **Search**: SQLite FTS5 trigram indexes (`internal/fts`, modernc.org/sqlite,
  pure Go) per catalogue, built once in the background, replaced atomically;
  searches score only their candidates. One- and two-letter queries use a
  name-prefix index. Catalogues record their NixOS release (`internal/release`)
  and follow the release the configuration builds with (after start and
  hourly; offline nothing changes).
- **nixos-uptodate** (`cmd/nixos-uptodate`, `nix/nixos-uptodate.nix`): the
  rebuild check as a standalone tool and a NixOS module for the shell prompt.

### Status: updates and release upgrades (2026-12-08)

`gennix update` (newest revision of the release) and `gennix upgrade` (the
next release) are one flow (`app.PrepareUpgrade`, `flow.Upgrade`):

1. **Only change.** The configuration must be the running version, so a
   problem afterwards can only come from the new NixOS code.
2. **Prepare** (edit lock held, nothing saved): resolve the channel
   (`channels.nixos.org/<channel>` redirects to the exact release), download
   that release's `nixexprs.tar.xz` into the store (channel), or retarget the
   flake's release inputs (`nixos-26.11` → `nixos-27.05`, Home Manager
   `release-26.11` → `release-27.05`) and lock them. Home Manager's pinned
   tarball is re-pinned with a fresh checksum. Option names the *new* code
   lists as renamed (its `mkRenamedOptionModule` aliases) are renamed where
   the full path is written; inside a block they are reported. Text that
   still names the old release is reported.
3. **Report**: the full check (`Verify`) with the new code; the release
   notes' backward incompatibilities (`rl-YYMM.section.md` of the new code)
   that mention a module this system enables (evaluated: `<prefix>.enable`),
   an option set in the files, or an installed package; the end of support.
   No AI: plain matching.
4. **Save, build, guards, trial, keep** as a deploy. The version is saved
   before the build so the system records it; unless the new system ends up
   as the boot default, the configuration is restored to the version before
   (`workspace.Restore`, so the attempt stays in the history).
5. **Channel last**: root's `nixos` channel is pointed at
   `channels.nixos.org/<channel>` only after keep (a root step like the
   trial's), so the channel never runs ahead of a system that was not kept.
   If the channel moved on during the upgrade, status shows the next update.

Agents get `check_nixos_update` (the report; files are put back) and nothing
that saves or deploys. `gennix status` and the TUI pill report an available
update, a next release that is out (`drift.Update.Next`, negative answers
cached too) and the last month of support (`release.EOL`: YY.05 until
31 December, YY.11 until 30 June of the next year). Flakes now get the update
check as well, and the renamed-option catalogue follows a flake's own
nixpkgs (cached per NixOS code, no longer per channel name).

Tested: `TestPrepareUpgrade` builds a made-up next release (the real NixOS
code with another version, a renamed option and a release note) and checks
the renames, the notes, the check with the new code, stateVersion and undo.
The channel step after keep was tested on real hardware on 2026-12-09 (below).

## Status: tested on real hardware (2026-12-09)

On a spare Intel NUC (NUC5i5RYB, BIOS boot with GRUB, NixOS 26.11.937 freshly
installed from the graphical ISO with "No desktop"), as its user over SSH:

| Step | Result |
|---|---|
| `inspect /etc/nixos` | reads it; now says its hardware is this machine's own |
| `new nuc`, `pkg add htop`, `set time.timeZone …` | each verified (about 6 s) and a version |
| `apply`, trial declined | switched back; the old system runs, nothing left over |
| `apply`, keep | GRUB menu updated; after a reboot the kept system runs, no failed units |
| `rollback`, keep | back on the previous generation |
| `update` while another system runs | refused, with the command to deploy first |
| `update` 26.11.937 → 26.11.1344, keep | built, trial (NetworkManager restarted; the SSH session survived), kept, root's channel set; after a reboot `status --fresh` says up to date |
| `upgrade --check` | 27.05 not out yet, support until 30 June 2027 |
| `undo` + `apply` | the time zone back, deployed |

Found and fixed there: `inspect` called a machine's own disks "only on the
original machine"; the deploy preview said "no services change" when software
was added (it now lists software added, removed and updated); `history` showed
times in the zone each version was saved in (now local time).

Also since the review: `tests/e2e.nix` runs the CLI test offline in a fresh
NixOS VM, which found that gennix could not change anything without internet
(the option catalogue is now read from the NixOS code itself when it cannot
be downloaded), and CI runs the unit and VM tests on every push.

## Status: the whole flow as a VM test (2026-12-09)

`tests/workflow.nix` repeats the hardware run in CI: a VM whose /etc/nixos
describes itself (`tests/workflow-machine.nix`), so what gennix builds boots
in it. It runs `new`, a package and a setting, `apply` declined and kept, a
reboot, `rollback`, `update` refused while another system runs, `update` to a
newer release served by a stand-in for channels.nixos.org (the same NixOS code
with another version; `GENNIX_CHANNELS` points gennix at it), kept, root's
channel moved along, a reboot, and `status`. About four minutes.

Building inside the VM needs no network: it carries the build inputs of
NixOS's glue (etc, units, initrd, system-path and the outputs it links,
NixOS's own tools), about 1.4 GB, instead of every package's (60 GB).

Found by it and fixed: `status --fresh` reused the remembered answer about
the newest release (up to six hours old); the channel step after an update
could get an hour-old download from Nix's cache (it now downloads fresh), and
then reported an older channel as having "moved on".
