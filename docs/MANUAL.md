# gennix user manual

gennix helps you build, check and deploy NixOS configurations without learning
the Nix language. This manual is for people who are new to NixOS. Maybe you
installed it on a laptop, opened `/etc/nixos/configuration.nix`, and thought
"what a difficult config file, no idea how this works". You don't need to
understand that file to use gennix.

Contents:

1. [What gennix is](#1-what-gennix-is)
2. [Install and first run](#2-install-and-first-run)
3. [Key ideas in plain words](#3-key-ideas-in-plain-words)
4. [A guided first session](#4-a-guided-first-session)
5. [The TUI](#5-the-tui)
6. [Common tasks](#6-common-tasks)
7. [When something goes wrong](#7-when-something-goes-wrong)
8. [Using gennix with an AI agent (MCP)](#8-using-gennix-with-an-ai-agent-mcp)
9. [Command reference and glossary](#9-command-reference-and-glossary)
10. [Limitations and known gaps](#10-limitations-and-known-gaps)

---

## 1. What gennix is

On NixOS, one set of files describes your whole system: its software, its
services, its users and its settings. gennix is a config builder for those
files. You can search all of NixOS' settings (about 26,000) and all of its
software in plain language, change them with simple commands or a colorful
TUI (a full-screen terminal program), try the result in a virtual machine,
and then deploy it. You can also let an AI agent do the building for you.

**The safety promise**

- **Nothing on your running system changes until you deploy.** Every command
  except `apply` and `rollback` only works on a copy in `~/nixos`.
- **Every change is checked.** Each one is type-checked and then verified
  with a full NixOS evaluation. If NixOS rejects it, the change is undone and
  you get an explanation.
- **Deploying is a trial first.** The new system runs on trial for 120
  seconds. If you don't confirm it, or if gennix or your session crashes, the
  machine switches back to the old system by itself.
- **You can always go back.** Every change is saved as a version you can
  undo, and every deploy leaves the previous system in the boot menu. A
  change that cannot be saved as a version is undone, not kept unsaved.

**What it does not promise.** Going back restores the system's programs,
settings and services, not your data: what a new version of a program did to
its data stays done (see [Key ideas](#3-key-ideas-in-plain-words)). The
checks find what NixOS and this machine can tell in advance; they cannot
prove that every program works on your hardware. That is what the trial and
the boot menu are for.

## 2. Install and first run

gennix is an **alpha**: it works, but things may still change between
versions. It is built with Nix.

**As a flake** (flakes must be on: add `--extra-experimental-features
'nix-command flakes'` to the commands, or set
`nix.settings.experimental-features = [ "nix-command" "flakes" ];`):

```sh
nix run github:bramheerink/gennix              # try it without installing
nix profile install github:bramheerink/gennix  # install it for your user
```

or in a NixOS configuration that is a flake:

```nix
inputs.gennix.url = "github:bramheerink/gennix";
# …
environment.systemPackages = [ inputs.gennix.packages.${pkgs.system}.default ];
```

**From a checkout of the repository:**

```sh
nix-build              # builds ./result/bin/gennix (runs the tests too)
nix-env -f . -i        # or: install it into your user profile
```

`gennix version` (and the bottom right of the TUI) says which version, build
and date you run.

Then start it:

```sh
gennix                 # opens the TUI (same as: gennix tui)
gennix help            # lists every command
```

The first time you run it, gennix loads the option and package catalogues for
your NixOS version (for example `nixos-26.11`). They belong to that version:
within it nothing changes, so gennix fetches new ones only when your NixOS
version changes (after `gennix update`), in the background. The top bar says
which version they are for; `R` or `gennix refresh` fetches them again.

If you have no configuration yet, the TUI opens on the **Configurations**
screen and offers to create one (see [section 4](#4-a-guided-first-session)).

## 3. Key ideas in plain words

**Configuration.** A configuration is a named set of NixOS files, for example
`laptop` or `experiment`. Each one lives in `~/nixos/<name>`. You can have as
many as you like. One of them is *selected*: that is the one that commands
work on. `gennix configs` lists them all:

```
▸ demo                 6df1e460  channel    current system (/etc/nixos)
  zen                  4bdb321c  channel    adopted from ~/Downloads/theirs

▸ = selected (gennix use <name>) · stored in /home/you/nixos
```

The columns are: the name, the current version, the kind (channel or flake,
see below), and where it came from. A configuration you deployed also shows
`deployed <date> (version …)` and `← running`.

**The running system ("system").** The configuration your machine runs now
lives in `/etc/nixos`. gennix calls it `system`. You can read it
(`gennix -c system overview`), but you can't change it with gennix. To work
on it, make your own copy with `gennix new <name>`.

**Versions.** Every change you make is saved as a new version, like an undo
history that never forgets. You can list versions (`history`), see what one
changed (`show`), go back one step (`undo`), or go back to any earlier
version (`restore`). Going back is saved as a new version too, so you can
also undo the undo.

**Deploy.** Deploying makes your machine run a configuration. `gennix apply`
does it in six steps, and stops at the first one that fails:

| Step | What happens | Needs root? |
|---|---|---|
| 1/6 Check | syntax of every file, full NixOS evaluation, every value checked | no |
| 2/6 Build | builds the complete system | no |
| 3/6 Safety checks | can you still log in and use sudo? Do the disks and the boot loader match this machine? Is there room in `/boot`? | no |
| 4/6 Compare | what changes compared with the running system (services, installed software, kernel) | no |
| 5/6 Trial | activates the new system with an automatic way back after **120 seconds** | yes (sudo) |
| 6/6 Keep | adds it to the boot menu as the new default | yes (sudo) |

During the trial gennix asks you to type `keep`. If you type anything else,
or don't answer in time, the machine switches back. If gennix is killed, a
timer that runs as root switches back on its own. What gets activated is
exactly the system that was built and checked in steps 1 and 2.

Switching back restores the programs, settings and services of the old
system. It cannot undo what the new system *did* in the meantime:

- a database or app that upgraded its data on start (PostgreSQL, Nextcloud,
  Gitea after a major version change) keeps the new format, which the old
  version may not read;
- with `users.mutableUsers = false`, passwords and accounts are rewritten from
  the configuration;
- files that a cleanup rule removed stay removed.

So before a change like that, make a backup of that service's data.

**System and Home.** NixOS settings apply to the whole machine (the
**System** layer). Home Manager is an add-on that manages *your own*
programs and settings files ("dotfiles"), such as your git name and your
shell (the **Home** layer). gennix can set up Home Manager for you, and the
same commands then work on your home with `gennix home …`.

**Basic and Advanced settings.** Some settings can stop a machine from
booting or lock you out if they're wrong: the boot loader, the kernel, disks
(`fileSystems`), sudo and login rules, low-level `systemd` and `nix`
settings, and `system.stateVersion`. So are settings whose value is code that
runs as root or in every shell (anything called …Commands, …Script, …Init,
…Hook, extraConfig, preStart) and secrets written as text (a Wi-Fi `psk`, a
`token`, a `privateKey`; use the option's `…File` variant). They're hidden
behind **Advanced**. You
can still change them, but only on purpose: with `-advanced` on the command
line, or with `a` in the TUI.

**Channel or flake.** There are two ways to choose which NixOS version a
configuration uses:

- A **channel** configuration uses the NixOS version installed on your
  machine. This is what a fresh install gives you.
- A **flake** configuration writes the exact version into a file
  (`flake.lock`), so you get the same result every time. You update it on
  purpose with `gennix update` (or `gennix flake update` for every input).

As a newcomer you can stay with a channel. `gennix flake init` converts a
configuration to a flake whenever you want to.

## 4. A guided first session

This session uses real output from a ThinkPad laptop called `laptop` running
GNOME. Long lines are shortened with `…`.

### 4.1 Understand your current system

Start by asking what your current configuration does. `inspect` only reads
it and never runs anything:

```
$ gennix inspect /etc/nixos
/etc/nixos
a NixOS configuration · 2 files read · nothing was run

What it sets up
  Desktop & Graphics
    ✓ GDM, the GNOME Display Manager  (services.displayManager.gdm)
    ✓ Enable GNOME desktop manager  (services.desktopManager.gnome)
  Hardware
    ✓ fwupd, a DBus service that allows applications to update firmware  (services.fwupd)
    ✓ printing support through the CUPS daemon  (services.printing)
  Language, Time & Keyboard
    · time.timeZone = "Europe/Amsterdam" — The time zone used when displaying times and dates.
  …
Software (9 packages)
  vim — Most popular clone of the VI editor
  git — Distributed version control system
  …
Made for specific hardware (replace with your own before using it)
  ! disk partition for "/": /dev/disk/by-uuid/41eaa98d-… (exists only on the original machine)
  ! hardware profile from nixos-hardware: "${nixos-hardware}/lenovo/thinkpad/x1/6th-gen"

Things to be careful with
  ! boot.kernelPackages = pkgs.linuxPackages_latest: uses a different kernel than the NixOS default
  ! allows unfree (non open source) software
  …
```

Each line that starts with `✓` is something that is turned on. Each line
that starts with `·` is a setting, with NixOS' own one-line explanation.

### 4.2 Create your own configuration

```
$ gennix new laptop
Created configuration "laptop" (current system (/etc/nixos)) in /home/you/nixos/laptop and selected it.
Nothing on your system has changed. Build it with set / pkg add / the TUI, try it with
gennix vm, and deploy it with gennix apply.
```

This copies `/etc/nixos` into `~/nixos/laptop`. Names use lowercase letters,
digits, `.`, `_` and `-`. Other ways to start:

- `gennix new test --from laptop` makes a copy of another configuration.
- `gennix new fresh --clean` starts from a minimal configuration. It has only
  a boot loader, a host name, your user and this machine's hardware settings.
- `gennix adopt …` starts from someone else's configuration (see
  [6.8](#68-look-at-someone-elses-configuration-and-adopt-it)).

Now see what your configuration sets, file by file:

```
$ gennix overview
/home/you/nixos/laptop/configuration.nix
  l16   boot.loader.systemd-boot.enable              true                         on/off
  l33   networking.hostName                          "laptop"                    text
  l37   time.timeZone                                "Europe/Amsterdam"               text
  l104  environment.systemPackages                   vim wget vlc wl-clipboard …  package list (9)
  l116  system.stateVersion                          "26.11"                      text
  …
```

`l37` is the line number. The last column tells you what gennix can do with
the setting: it can change `on/off`, `text`, `list` and `package list`
values. A value computed by Nix code (for example
`follows pkgs.linuxPackages_latest`) is read-only for gennix.

To learn what a single setting does, and what its real value is, use
`explain`:

```
$ gennix explain time.timeZone
time.timeZone

In plain words:
  Sets which time zone your clock shows. …

NixOS says:
  The time zone used when displaying times and dates. …

Type:     null or string without spaces
Value:    "Europe/Amsterdam"
Default:  null

Where it comes from:
  /home/you/nixos/laptop/configuration.nix:37  time.timeZone = "Europe/Amsterdam"
    → fixed value: gennix can change this

Who wins:
  Effective: "Europe/Amsterdam"  (a plain value, from configuration.nix)
```

"Who wins" matters when several files set the same option. If another file
forces a different value, `explain` tells you that your value is
**OVERRIDDEN**, so it has no effect.

### 4.3 Change things

On the command line:

```
$ gennix set time.timeZone America/New_York
• time.timeZone: "Europe/Amsterdam" → "America/New_York"

── configuration.nix
  …
    # Tijdzone & Lokalisatie
-   time.timeZone = "Europe/Amsterdam";
+   time.timeZone = "America/New_York";
    i18n.defaultLocale = "en_US.UTF-8";
✓ verified in 6.9s (…-nixos-system-laptop-26.11.937.dd3cfcafd316.drv)
  Try it: gennix vm   ·   deploy: gennix apply
```

gennix edits only that one line and keeps your comments and layout. (The
Dutch comment in this example was already in the file.) Then it verifies the
whole system. More examples:

```
$ gennix set services.openssh.enable true      # turn on the SSH server
• services.openssh.enable = true (new)
…
$ gennix pkg add gimp                           # install software
+ gimp 3.2.8 — GNU Image Manipulation Program
• installed: gimp
…
✓ verified in 6.8s
```

Values are written as JSON when they look like JSON (`true`, `3`,
`[22,443]`). Anything else is treated as text. Quote lists in the shell:
`gennix set networking.firewall.allowedTCPPorts '[22,443]'`. Put `-n` before
the command to see a change without making it:
`gennix -n set time.timeZone UTC`.

In the TUI the same changes go like this:

1. Press `/` and type `timezone`.
2. Select `time.timeZone`, press `enter`, type `America/New_York`, and press
   `enter`.
3. Press `p`, type `gimp`, and press `space` to mark it for installation.
4. All changes collect in the **Pending changes** pane with a live diff.
   Press `s` (or `ctrl+s` in a search view) to apply them as one verified
   version.

### 4.4 Try it in a virtual machine

```sh
gennix vm          # builds the configuration and boots it in a window
gennix vm -reset   # the same, with a fresh VM disk
```

The VM uses your configuration but not your disks. Log in with your own user
name and the password `gennix`. Close the window when you're done. Nothing
on your machine changes. The first build can take a while.

### 4.5 Deploy

In the TUI, press `A`: the same steps run inside gennix, with their output in
a panel. gennix asks for your sudo password in a hidden field right before
the first step that needs root, and asks "Keep it?" with a countdown (`k`
keeps, `r` switches back now). If you added a user in this session, gennix
then asks for that user's password (twice). On the command line:

```
$ gennix apply
Deploying configuration "laptop"

[1/6] Checking the configuration (syntax, full evaluation, every value forced)…
      ✓ valid

[2/6] Building the complete system (no root needed)…
      ✓ /nix/store/470kj2kf…-nixos-system-laptop-26.11.937.dd3cfcafd316

[3/6] Safety checks against this machine (lockout, disks, boot loader)…
      ✓ you (alice) can still log in
      ✓ you keep admin rights (wheel + sudo)
      ✓ all disks and partitions exist on this machine
      ✓ the boot loader matches this machine (EFI)
      ✓ /boot has room (811 MB free)

[4/6] Comparing with the running system…
      What changes:
        added     3: sshd-keygen.service, sshd.service, sshd@.service
        changed   2: firewall.service, systemd-tmpfiles-resetup.service

[5/6] Trial: activating the new system with an automatic way back (120 s)…

The new system is active on trial. Check that everything works.
Type "keep" and Enter within 110 seconds to keep it; anything else, or no answer, switches back.
> keep

[6/6] Keeping it: adding it to the boot menu…

✓ Configuration "laptop" (version 6df1e460) is now running and is the default at boot.
  Go back at any time with: gennix rollback (or pick the previous entry in the boot menu)
```

Steps 5 and 6 ask for your sudo password. Useful variants:

- `gennix apply --dry` runs steps 1 to 4 for real and then only *prints* the
  sudo commands it would run. Nothing changes.
- `gennix apply --test` keeps the new system only until the next reboot. It
  doesn't get a boot menu entry.
- `gennix apply --boot-test` boots the configuration in a hidden VM first and
  checks that it comes up cleanly (channel configurations only, see
  [section 10](#10-limitations-and-known-gaps)).

If some services fail to start during the trial, gennix lists them and asks
you anyway: a service can fail on its first start for a good reason (it
waits for a setting or a login). If you do not keep it, or do not answer,
your previous system comes back.

If sudo on your machine uses a fingerprint, a security key or a one-time code,
the TUI lets sudo ask in the terminal itself (it notices this from
`/etc/pam.d/sudo`; in the password field, `tab` does the same).

If a change can't be tried live, gennix registers it for the next boot and
tells you to reboot. If the kernel changed, it reminds you to reboot to
start the new kernel.

### 4.6 Undo and roll back

There are two kinds of "going back":

- **Undo a change in your configuration** (nothing on the system changes):

  ```
  $ gennix history
  fff263a5  2026-12-06 15:47  installed: gimp
  7c4e60d5  2026-12-06 15:47  services.openssh.enable = true (new)
  088d15c4  2026-12-06 15:47  time.timeZone: "Europe/Amsterdam" → "America/New_York"
  7e95cb7c  2026-12-06 15:46  Copy of the current system (/etc/nixos)

  $ gennix undo
  Undone: installed: gimp
  ✓ verified

  $ gennix restore 088d15c4
  Restored to version 088d15c4 (time.timeZone: "Europe/Amsterdam" → "America/New_York")
  ✓ verified
  ```

  `gennix show <version>` shows exactly what a version changed. Undo again to
  go one more step back (undos in a row walk back through the history).
  Remember to run `apply` again if you want the machine to run the older
  version.

- **Your own edits.** You may edit the files in `~/nixos/<name>` yourself.
  gennix never mixes them into one of its own versions: until you save them,
  `set`, `undo` and `apply` stop and tell you which files changed.
  `gennix save "what I changed"` checks the configuration and saves them as a
  version; `gennix discard` (it asks first) gives the files their saved
  content back. Files that look like secrets (private keys and the like) stay
  in the folder but are never saved in the history.
  Secrets written *inside* a Nix file (a Wi-Fi `psk = "…"`, a `token`) can't be
  left out that way: `new`, `adopt` and `save` warn about each one, with the
  `…File` option to use instead. Change such a secret after moving it: the old
  one stays in the history.
- **Switch the running system back** to the previous deploy:
  `gennix rollback`, or to any generation: `gennix rollback 12`. It lists the
  system generations (newest first, with the configuration and version each
  one came from, and which one runs now) and asks you to type `yes`. Going
  back is tried first, exactly like a deploy, with the same automatic way
  back, and becomes a new entry at the top of the boot menu. It needs sudo.
  `gennix configs` always shows what really runs, also after a rollback or a
  choice in the boot menu.

## 5. The TUI

Start it with `gennix` (or `gennix tui`). The terminal must be at least
70×18 characters.

**Layout**

```
┌ header: ◈ gennix  ● laptop  flake  running   ● 2 pending  HOME · alex  ADVANCED   nixos-26.11 · options · packages
├───────────────────────────────┬──────────────────────────────────────────
│ List (left)                   │ Details / Option (right top)
│ breadcrumb: All settings ›    │ docs, type, default, "yours" (with line),
│ category › group              │ "effective" (who wins), Advanced warning
│                               ├──────────────────────────────────────────
│                               │ Changes / Pending changes / Result
│                               │ live diff of what you are about to apply
├───────────────────────────────┴──────────────────────────────────────────
└ footer: status message, then key hints for this screen
```

- **The list** starts with **Software**, then the categories. Open a
  category to see its groups (for example `services.openssh`), and a group
  to see its options. `✓ n` counts the settings you have set, and a yellow
  `● n` counts pending ones. `◉` means on and `○` means off. Options can
  carry an `advanced` or `yours` (declared by your own files) badge.
- **The detail pane** shows the documentation, type, default, your value
  with its line, and the *effective* value (what NixOS really uses, and
  which file wins).
- **The lower pane** shows pending changes with a live diff, and afterwards
  the result or a plain-language error.

**One rule for keys** (the route of k9s and lazygit). The list has the
focus, and letters are commands, the same on every screen. `/` puts you in
the search field: what you type goes into it, and the field is lit with a
`typing` label. `enter` keeps the search and goes to the results; `↓` and
`tab` go to the list too. Screens that are there to type in (search, choosing
a value, the actions menu) start in the field. The footer only names keys
that work where you are, right now.

**`esc` is always one step back:** a field with text is cleared; an empty
field gives the list the focus (or closes a menu); the list goes to the
previous screen; on the first screen `esc` (or `q`) closes gennix. When
changes are still waiting, it asks first.

**Three words.** A change you make *waits* (yellow, in the Changes panel).
**Save** (`s`) writes the waiting changes into your configuration, checks
the whole system and keeps them as a version; the machine does not change
yet. **Apply to this machine** (`A`, like `gennix apply`) builds your saved
configuration and runs it, with a trial and a way back. The header says
where you are: `● 2 pending`, `saved, not on this machine yet`, or `system
up to date`.

**Questions.** Everything with consequences asks first in a popup in the
middle of the screen: **Yes** or **No**, by clicking, `←` `→` and `enter`, or
`y` and `n`/`esc`. Other keys do nothing while it is open.

**Everything is also in a menu.** `?` (or `ctrl+p` while typing) opens the
actions menu: every action you can use on this screen now, with its key.
Type to narrow it down and press `enter`: it runs on the screen you came
from. So you never need to remember a key, and the menu teaches them.

**Buttons.** `tab` from the list moves to the Changes panel at the bottom
right. Its buttons are **save** and **discard** when changes are waiting,
otherwise **history**, **try in VM** and **apply to machine**. Choose with `←` `→`, run
with `enter`; `tab` or `esc` goes back. The panel with the focus has a
colored border.

**Keys in the list**

| Key | Action |
|---|---|
| `↑` `↓` (or `k` `j`) | move |
| `pgup` `pgdown`, `g`/`home`, `G`/`end` | jump |
| `enter` or `→`/`l` | open; on an option: toggle on/off, or edit its value; on a program with settings (`▸`): open them right under it |
| `esc`, `←`/`h`, `backspace` | back |
| `space` | toggle an on/off option; install or remove a program |
| `d` | back to the default (removes your setting) |
| `D` | in My machine: remove the whole group a setting belongs to |
| `/` | search: the field on this screen, or all options |
| `p` | software: search, install, remove |
| `s` (`ctrl+s` anywhere) | save the waiting changes (checked, kept as one version; the machine does not change yet). Files edited outside gennix (the header says *✎ N files edited outside gennix*) are saved first, like `gennix save`: it lists them with the lines they change and suggests a description you can edit |
| `r` (`ctrl+r` anywhere) | discard all pending changes; with none, throw away the edits made outside gennix, like `gennix discard` (after a question that names the files; new files are left alone) |
| `u` | history: the versions of your configuration and the NixOS generations (the boot menu); go back to one from there, after a question |
| `K` | collections: copy a named set of software and settings onto this configuration, or save one from it (§6.11) |
| `V` | try the configuration in a VM (`gennix vm`) |
| `A` | apply to this machine (`gennix apply`): build and run it, with a trial and a way back |
| `U` | update NixOS (`gennix update`, or `gennix upgrade` when only a new release is out), shown when the header says *⬆ NixOS update*: it checks your configuration with the new NixOS code, asks before saving, and then runs it like `A`, with a trial and a way back. It needs this machine to run your saved configuration (a pending restart is fine) |
| `T` | allow checking an adopted configuration you reviewed (asks in a popup) |
| `a` | show or hide Advanced settings |
| `H` | switch between System and Home (after `gennix home init`) |
| `I` | explain the configuration ("what does this do for me?") |
| `C` | configurations: switch, create, look at another one |
| `,` | settings: safety questions, motion, theme and colors |
| `R` | refresh (in the footer as *updates?*): check again for NixOS updates and whether this machine runs your configuration, and refresh the lists of settings and software (the header warns, in orange, when the lists are not for your NixOS) |
| `?` | all actions |
| `tab` | to the buttons of the Changes panel |
| `ctrl+u` / `ctrl+d` | scroll the lower pane |
| `ctrl+t` | next color theme |
| `q` | quit (press twice if changes are still pending) |
| `ctrl+c` | quit immediately |

When you edit a value, the panel at the top right shows an input field with
the option's type. Press `enter` to confirm and `esc` to cancel. An empty
value means "back to the NixOS default". Write lists as JSON, for example
`[22, 443]`.

**History (`u`).** No key undoes anything by itself. `u` opens the history.
At the top it says where you are, in two lines:

```
Your files:    a54350df  (10 Dec 10:56) · not deployed
This machine:  e810b03a  (generation 13, 10 Dec 10:02)
```

Below that are the versions of your configuration, each marked with what it
is: `your files` (where your files are now), `runs` (what this machine
runs), `in boot menu · gen 12` (deployed earlier; it can still be started)
or `never deployed`. The details on the right show what a version changed.
Then NixOS's own list for this machine: the generations, which are the
entries of the boot menu, each with the version it came from.

`enter` on a version or a generation shows only what makes sense for it,
each choice saying what happens:

- **Undo it** (your latest version): your files become like the version
  before it; it stays in the history as undone.
- **Deploy it** (your latest version, when it does not run): like `A`.
- **Make my files like this version** (any other version, earlier or later):
  saved as a new version, so that can be undone too.
- **Run generation N on this machine**: `gennix rollback`, with sudo, a
  trial and the automatic way back. Your files do not change.

Nothing on the machine changes until you deploy or run a generation, and
every choice asks once more; any other key than `enter` cancels.

**The Configurations screen** (`C`) lists your configurations. It also
offers *Look at a configuration — yours or someone else's* **(new)**, *New
from the current system*, *New clean configuration* and *New copy of …*.
`enter` chooses an entry, and `i` explains the selected configuration.

**The report screen (new)** shows what a configuration does. Scroll with
`↑` `↓`, `pgup` `pgdown` or `space`. Press `a` to adopt the configuration for
this machine (gennix asks for a name), and `esc` or `q` to go back. For a
flake with several machines, pick the machine first. After adopting, press
`enter` to start working on the new configuration.

You can't switch configurations, switch between System and Home, or start a
VM or apply to the machine while changes are waiting. gennix asks you to save (`s`) or
discard (`r`) them first, or use the buttons (`tab`).

**Help texts and links (new).** The explanations in the Details panel are
Markdown files in `texts/` (see `texts/README.md`): `code` is peach, the most
important words are blue, terms are mauve and warnings yellow. A word with a
small number (`groups¹`) and the numbered "see also" options are links:
`alt+1`, `alt+2`, … (or just the number when you are not typing a search)
opens that option or package. `esc` brings you back. Texts are shown in your
language when someone has translated them (`GENNIX_LANG=nl`, or your `LANG`),
otherwise in English.

**Settings and color themes.** `,` (or *Settings* in the `?` menu) opens
gennix's own settings:

- **Safety:** ask before writing text you typed (see 6.10).
- **Motion:** animations on or off. Some themes have a small flag next to
  the logo that waves gently; off, it stands still.
- **Theme:** NixOS (the default), Dracula, Gruvbox, High contrast, Nord,
  Pride (the six colors of the rainbow flag, with a waving flag) and
  Solarized. `enter` uses one at once; `ctrl+t` switches to the next one
  anywhere. gennix remembers your choice in `~/.config/gennix/theme`, and
  `GENNIX_THEME=nord` picks one for a single run.
- **Colors of this theme:** all 13 colors, each with a light and a dark
  value and where it is used. `enter` changes one (`#7EBAE4`, or two:
  `#3B6CB5 #7EBAE4`). Your changes are saved as your own version of the
  theme in `~/.config/gennix/themes/`; *Back to the built-in colors* removes
  it. A theme file can also be written by hand; see `themes/README.md`.

On the command line, `gennix settings` lists the settings and
`gennix settings set <name> on|off` changes one.

## 6. Common tasks

### 6.1 Install or remove software

```sh
gennix pkg search image editor     # [x] marks what is installed
gennix pkg info gimp               # version, description, homepage
gennix pkg add gimp inkscape
gennix pkg rm vlc
gennix pkg list                    # what is installed now
```

```
$ gennix pkg info gimp
Package:      gimp
Version:      3.2.8
Description:  GNU Image Manipulation Program
Homepage:     https://www.gimp.org/
Installed:    no
```

gennix only removes packages from lists it can edit. If a package comes from
code it can't edit, it says so and changes nothing.

Some programs are installed by a NixOS module rather than by your package
list: `programs.firefox.enable = true` installs Firefox. gennix counts those
as installed too and says why ("installed by programs.firefox.enable"). To
remove such a program, turn its module off: in the TUI, `space` on it does
that for you (as a pending change).

**Is my system up to date?** The top bar says whether the running system is
what your configuration builds: "system up to date", "new kernel at the next restart",
"saved, not on this machine yet · A applies it", … gennix works it out in the background without
building anything. On the command line: `gennix status`.

**In your shell prompt.** `nix/nixos-uptodate.nix` (a NixOS module) shows
"⟳ rebuild", "↻ restart" or "⬆ update" before your bash or zsh prompt when
needed; set it to `command = "gennix status --json"; user = "<you>";` when
you deploy with gennix. The same check works without gennix:
`nixos-uptodate`.

**Choosing values.** Settings with a known set of values open a list instead
of a text field: locales, time zones, keyboard layouts, groups, kernel
modules, network interfaces, disks, video drivers, packages, kernels and more.
Type to filter, `enter` to choose; for settings that hold several values
(groups, keyboard layouts) `enter` adds or removes. On the command line,
`gennix option choices <option>` lists them, and a typo gets a "did you mean".

**Language and region.** NixOS has ten locale settings (`i18n.defaultLocale`
and nine `LC_*` in `i18n.extraLocaleSettings`), and their names do not say
what they change. In the TUI every one of them, and the row *Language and
formats*, opens one screen that shows what you see instead: language, time
zone, clock (24-hour or AM/PM), date order, years (2026, or the Thai Buddhist
era's 2569), first day of the week, day and month names, numbers, money,
paper, units, and addresses and phone numbers. Choose an outcome (euro, a
24-hour clock, years as 2026) and gennix finds the locale that gives it and
writes it to the one setting it belongs to. `LC_TIME` decides five of those
rows together; gennix keeps the others where a locale allows it, and before
you choose, the screen shows everything a choice changes. Ready-made
combinations (English with European formats, …) are at the bottom. The
examples are glibc's own, for every locale, also ones the machine has not
built (`tools/localeexamples`). Formats take effect at the next login; on
GNOME, *Settings › Region & Language* can override them per user.

**In the TUI the software view is a store** (`p`). At the top, *Desktop essentials* lists
programs NixOS sets up for you (Steam, Firefox, Docker, VPNs, …) and *Home
server* what people run at home (Jellyfin, Immich, Nextcloud, Home
Assistant, AdGuard Home, …). `enter` on such a program opens it: installed
or not, its switches (e.g. *runs in the background*), your settings and the
commonly changed ones, and a search over all its settings. Groups such as *Graphics &
Photos* or *Games* fold open with `enter` and show the most used programs
first, 12 at a time (`＋ 25 more…` shows more); programs with a window and
terminal programs are listed apart. Each program has a one-line explanation
and how widely it is used (from public numbers: Debian, Flathub, Homebrew).
Type to search all 152,000 packages; results are ranked the same way, so
"image editor" gives GIMP first and an exact name always comes first. While
browsing, `space` installs; once you type, use `enter`.

**Add a user (or a drive, a website, …).** In *Users & Security* choose
`＋ add a user…`, type a name, and set it up: full name, groups (picked from
a list), shell. gennix writes it as one block (`users.users.anna = { … };`)
and, when you deploy from the TUI, asks for the new user's password. The
same `＋ add …` exists for groups, mounted drives or shares, network
interfaces, WireGuard tunnels and websites.

**Search is instant.** gennix keeps a search index (SQLite full-text) of
the package and option catalogues in `~/.cache/gennix`, built once in the
background. The catalogues follow the NixOS release your channel is on:
after an update or upgrade gennix fetches that release's catalogues by
itself (and without internet keeps working with what it has). On a first
run without internet, gennix reads the options from the NixOS code itself
(a few seconds); package search then waits for a connection, but adding a
package still works, since NixOS checks that it exists. The top bar
shows *⬆ NixOS update* (or *⬆ NixOS 27.05 is out*) when a newer version is
out, next to what it says about the running system; press `U` to carry it
out without leaving gennix (see
[6.7](#67-keep-nixos-up-to-date-and-move-to-a-new-release)).

### 6.2 Find a setting

The same 26,000 options that search.nixos.org shows can be searched in
three ways:

```
$ gennix option search openssh
services.openssh.enable  (boolean)
    Whether to enable the OpenSSH secure shell daemon, which allows secure remote logins.
services.openssh.ports  (list of 16 bit unsigned integer; …)
…

$ gennix option list                  # categories
 1. System & Boot                 Boot loader, kernel, systemd, storage, swap, power management
    1159 options in 67 groups, 10 set in your config
 …
 7. Language, Time & Keyboard     Time zone, language and region, keyboard layout, console
 …
$ gennix option list 7                # groups in a category
$ gennix option list 7 time           # the options in a group, with docs and your values

$ gennix option info services.openssh.enable
…
Type:      boolean
Category:  Network Services
Default:   false
In your config: not set (the default applies)

Change it:  gennix set services.openssh.enable <value>
```

Tip: search for the program's name ("openssh", "pipewire", "printing")
rather than a description such as "ssh server". See
[section 10](#10-limitations-and-known-gaps).

### 6.3 Turn a service on (or off)

```sh
gennix set services.printing.enable true
gennix set services.openssh.enable false
gennix unset services.openssh.enable     # remove the line: the NixOS default applies again
```

In the TUI, find the option and press `space`.

### 6.4 Change an Advanced setting

```
$ gennix set boot.loader.timeout 3
gennix: boot.loader.timeout is an Advanced setting: a wrong value can make the machine
unbootable or lock you out. Change it with --advanced (and try the result with gennix vm
before deploying)

$ gennix -advanced set boot.loader.timeout 3
```

`-advanced` works before or after the command (`gennix set … -advanced` too). In the TUI, press `a` (the red
`ADVANCED` pill appears). Always try Advanced changes with `gennix vm` first.

### 6.5 Set up Home Manager and git

```
$ gennix home init
Home Manager (release-26.11, matching NixOS 26.11) is set up for alice.
  Your own settings live in home.nix; the system settings stay in configuration.nix.
  ✓ verified: the whole system, including your home, evaluates.
```

`home init` downloads the Home Manager release that matches your NixOS
release (once), creates `home.nix`, and connects it to `configuration.nix`.
Then put `home` in front of the usual commands:

```sh
gennix home set programs.git.enable true
gennix home set programs.git.settings '{"user":{"name":"Alex Doe","email":"alex@example.com"}}'
gennix home pkg add htop                 # software just for you
gennix home option search git
gennix home option list                  # Your Programs, Your Services, Home & Files, …
```

In the TUI, press `H` to switch between System and Home.

### 6.6 Convert to a flake, and update

```
$ gennix flake init
Configuration "laptop" is now a flake (host "laptop").
  nixpkgs is pinned to dd3cfcafd316, the exact version of your channel.
  nixos-hardware (configuration.nix:4) → flake input github:NixOS/nixos-hardware/master
  ✓ all 57 settings have the same value as before, and the whole system evaluates.

Everything works as before: set, pkg, verify, vm and apply now use the flake.
Update NixOS and the inputs later with: gennix flake update
```

`flake init` keeps the same NixOS version and checks that every setting
keeps its value. If anything differs, it undoes the whole conversion.
`gennix flake update` updates NixOS and the other inputs and verifies the
result. If that fails, it keeps the old versions (the old lock).

### 6.7 Keep NixOS up to date, and move to a new release

Nothing on NixOS updates by itself. There are two kinds of newer NixOS:

- an **update**: the newest version of the release you are on (for example
  26.11), with security fixes. Do this often.
- an **upgrade**: the next release (26.11 → 27.05). Releases come out in May
  and November, and each one gets security fixes for seven months: 26.11
  until 30 June 2027. The top bar and `gennix status` say when an update or
  a new release is out, and warn in the last month of support. They ask
  channels.nixos.org at most every six hours; `gennix status --fresh` asks now.

```
$ gennix update
Preparing the update of "laptop": downloading the new NixOS code and checking your configuration with it…

Update: NixOS 26.11.937.dd3cfcafd316 → 26.11.1344.c8885d2a398f

Check against the new NixOS code:
  …
  Result: the configuration is valid.

Save this and build NixOS 26.11.1344.c8885d2a398f? Type "yes":
```

After "yes" it goes like `gennix apply`: build, safety checks, comparison
with the running system, a trial with the automatic way back, and keep.
`gennix upgrade` does the same for the next release, and first shows more:

- **Renamed options** are renamed in your files (`zramSwap.on →
  zramSwap.enable`). The old names would still work for a while, with a
  warning. An option set inside a block (`services.x = { … };`) is listed
  for you to rename yourself.
- **Removed options and packages** make the check fail, with the reason.
  Nothing is saved then.
- **Release notes about your machine**: the incompatible changes of the new
  release that mention a service this machine runs, an option you set or a
  package you install. Read them before you say yes.
- **Home Manager** moves to the matching release.
- **system.stateVersion stays**: it is not a version to upgrade.

The rules:

- **One change at a time.** The configuration must be what runs now (deploy
  your own changes first), so a problem after the upgrade can only come from
  the upgrade.
- **One release at a time**, as NixOS supports: 26.05 → 26.11 → 27.05.
- **Nothing sticks unless you keep it.** If the check, the build or the
  trial fails, or you say no, your files go back to the version before (the
  attempt stays in `gennix history`) and the system stays as it was.
- **Channel configurations:** root's `nixos` channel follows only once the
  new system is kept, so the channel and the running system always agree.
  You no longer run `sudo nix-channel --update` yourself. (This also changes
  what `/etc/nixos` builds with, as `nix-channel --update` always did.)
- **Flake configurations:** the new version goes into `flake.lock` (and the
  release in `flake.nix`), so it is part of the saved version.

In the TUI, `U` runs the same steps: the report scrolls by in a panel
(read back with ↑↓), it asks before saving, and the trial asks before
keeping.

`gennix update --check` and `gennix upgrade --check` only show the report.
They download the new NixOS code (about 50 MB) and change nothing. An agent
can ask for the same report (`check_nixos_update`), but only you can carry
it out.

### 6.8 Look at someone else's configuration and adopt it

People share their NixOS configurations on GitHub. Before you use one, ask
gennix what it would do for you. Nothing of it is run:

```sh
gennix inspect github:someone/nix-config --host x
gennix inspect ~/Downloads/theirs        # a directory
gennix inspect ./configuration.nix       # a single file
```

`--host` picks a machine when a flake configures several. Besides "what it
sets up", the report lists the hardware it assumes, things to be careful
with, and how it differs from your selected configuration:

```
Compared with your configuration "demo"
  + it turns on: services.desktopManager.plasma6, services.displayManager.sddm
  - you would lose: programs.firefox, services.desktopManager.gnome, services.printing, …
  + new software: htop, krita
  ~ networking.hostName: yours "laptop", theirs "zen"
  ~ system.stateVersion: yours "26.11", theirs "24.05"
```

**New: `gennix adopt <source> <name> [--host <machine>]`** creates a new named
configuration from it and makes it fit *this* machine. The source can be a
directory, a `.nix` file, `github:owner/repo` or a git URL. For a flake, the
whole flake is copied. `adopt`:

- replaces their hardware settings with this machine's (detected with
  `nixos-generate-config --show-hardware-config`);
- sets the host name and `system.stateVersion` to this machine's values;
- adds your own user as an administrator if the configuration doesn't have
  it, so you can still log in;
- lists the hardware profiles that came with it (for example nixos-hardware
  AMD modules), so you can decide whether to keep them;
- does **not** run its Nix code yet. Evaluating a configuration runs its
  code with your permissions, and that code could read your files. The copy
  is marked as not reviewed: nothing checks or builds it until you allow it.
  The command line asks right away; later it is `gennix -c <name> trust`, or
  `T` in the TUI (the header shows a red NOT REVIEWED until then). A copy
  of an unreviewed configuration is just as unreviewed. Links that lead out
  of someone else's configuration are refused.
- once allowed, verifies the result and tells you honestly what doesn't work
  yet (for example secrets that only the original owner has). If it doesn't
  evaluate yet, it keeps the configuration so you can fix it.

```
$ gennix adopt ~/Downloads/theirs zen
Created configuration "zen", adopted from /home/you/Downloads/theirs, and selected it.
  ✓ replaced their hardware settings with this machine's (hardware-configuration.nix)
  ✓ set the host name to this machine's (laptop)
  ✓ keep this machine's system.stateVersion (26.11)
  ✓ add you (alice) as an administrator, so you can still log in
  ! it imports the hardware profile "${nixos-hardware}/common/cpu/amd"; remove it if it does not match your machine

Checking it on this machine…
  ✓ it evaluates on this machine.

Nothing on your system changed. Next:
  gennix inspect /home/you/nixos/zen    review it once more
  gennix vm                     try it in a throwaway VM
  gennix apply                  deploy it (with the automatic way back)
```

The typical flow:

```sh
gennix inspect github:someone/nix-config --host x
gennix adopt github:someone/nix-config theirs --host x
gennix vm
gennix apply
```

In the TUI: press `C`, choose *Look at a configuration*, type the source,
read the report, and press `a` to adopt it.

### 6.9 Compare and check

```sh
gennix inspect ~/nixos/laptop      # explain a configuration and compare it with the selected one
gennix -c system overview          # the running system, read-only
gennix -c test explain time.timeZone   # one command on another configuration
gennix verify                      # is the whole configuration valid? (exit code 2 if not)
gennix build                       # build the full system without activating it
gennix boottest                    # boot it headless in a VM and check it comes up
gennix export /tmp/my-config       # copy all files somewhere else
```

### 6.10 Passwords and other secrets

NixOS copies your configuration into `/nix/store`, and **every user and
program on the machine can read the store**. A password, Wi-Fi key or token
written in a setting (`services.x.password = "…"`) is therefore readable by
all of them, and stays in the version history too. The Nix manual says so
itself: <https://nix.dev/manual/nix/stable/store/secrets>.

gennix marks every setting that takes a secret as text with a red
**plain-text secret** pill. Its details, `gennix option info` and the result
of a change show the safer way for that setting: usually its file variant
(`passwordFile`, `tokenFile`, `environmentFile`, …), pointing to a file
outside the configuration that only root can read. Such settings are
Advanced, so writing one needs `-advanced`.

**Typed text needs your confirmation.** Any text you type into a setting
yourself (a name, a message, a URL) is readable by everyone in the same way,
so gennix says so in the edit panel and asks you to confirm it: in the TUI by
pressing enter a second time, on the command line by answering `yes` (in a
script: add `-confirm-readable`). A value you choose from a list (a time zone,
a language), a path, a number or on/off needs no confirmation. An AI agent
can never confirm for you: it tells you the value, and you set it yourself.
To stop being asked, turn the question off: `gennix settings set
confirm-readable off` (`gennix settings` lists gennix's own settings).

**Services that are turned off.** A few NixOS services only work with a
secret that NixOS can only take as plain text: Graylog, Icecast, Jupyter,
Kasm, rkvm, Yandex Disk, cntlm, nntp-proxy, hologram-server and two Prometheus
exporters (Pi-hole, imap-mailstat). gennix lists them and explains them, but
won't turn them on or change their settings, not even with `-advanced`;
turning one off is always possible. The same goes for about twenty single
secret settings of optional features (such as a database password for a
backend you don't have to use). Where there is a safe alternative (Loki for Graylog, JupyterHub for Jupyter, rclone for Yandex Disk, …), the explanation names it. The list was checked against the NixOS module
source; if an entry is no longer right, for example because NixOS added a
safe way to pass the secret, please open an issue at
<https://github.com/bramheerink/gennix/issues>.

`gennix help secrets` explains it in full, with the other safe ways
(NetworkManager for Wi-Fi, `hashedPasswordFile` for users, sops-nix or agenix
for encrypted secrets in git). An overview of the tools:
<https://wiki.nixos.org/wiki/Comparison_of_secret_managing_schemes>.

### 6.11 Collections: the same setup on several machines

A **collection** is a named set of software and settings, such as "Office
laptop" or "Media server", that you can copy onto any configuration. It is a
plain `.nix` file in `~/nixos/collections/`, readable without gennix.

**Copying, not linking.** Applying a collection copies its items into the
configuration once. After that the configuration owns them: changing the
machine never changes the collection, and changing the collection never
changes a machine that already got it. To bring a machine up to date with a
changed collection, apply it again; you see every difference first.

In the TUI, press `K`:

- **Save this configuration as a new collection…** lists what can be shared,
  ticked (users are not ticked at first: a collection is often for other
  people's machines). Space or enter ticks; the top row asks a name and what
  it is for.
- **Enter on a collection** shows, per item, what copying it would do:
  `+` added (a list gets the entries it misses), `=` already like this,
  `?` your value is different and is **kept** unless you choose the
  collection's with enter or space, `·` your configuration computes it,
  `✗` not written, with the reason (an Advanced setting, a blocked service).
  The top row copies, after one question.

On the command line:

```sh
gennix collection save office -title "Office laptop" -desc "What every desk has" -all
gennix collection show office
gennix -c laptop collection apply office                     # different values stay yours
gennix -c laptop collection apply office -take time.timeZone # … except this one
```

Applying is **one version**, checked by NixOS like every change, and undone
from the history (`u`) like every version. The version also records which
collection it came from and what it wrote. Nothing on the machine changes
until you apply the configuration to it (`A`).

What never goes into a collection: hardware, disks and the boot loader, the
machine's name, `system.stateVersion`, file paths, computed values (code),
secrets and services gennix turns off. The design and why it works this way:
[COLLECTIONS.md](COLLECTIONS.md).

### 6.12 Manage another machine over SSH

You can keep another machine's configuration on your own computer and apply
it from there, with the same checks and the same automatic way back. Only
NixOS and SSH are needed on that machine. This is how an administrator
manages several machines, such as a home server or the laptops of a company.

gennix logs in to the other machine **as root, with a key**. The person who
uses that machine doesn't need root or `sudo`. Before you start, the
machine must accept your key for root:

```nix
users.users.root.openssh.authorizedKeys.keys = [ "ssh-ed25519 AAAA… you@your-computer" ];
services.openssh.enable = true;   # root may log in with a key only (the NixOS default)
```

Connect once yourself (`ssh root@nuc`) and check the host key's
fingerprint. gennix never accepts an unknown or changed host key by itself.

**Take over the machine's own configuration:**

```sh
gennix adopt root@nuc:/etc/nixos nuc   # copies its files over SSH
gennix -c nuc trust                    # after you read it (gennix inspect)
gennix -c nuc status                   # what runs there
gennix -c nuc apply                    # build here, try there, keep
```

Or point an existing configuration at a machine with
`gennix -c nuc target root@nuc`. `gennix target local` points it back at
this computer. The TUI's header shows the target: `● nuc → root@nuc`.

**What `apply` does for another machine:**

1. **It builds here.** The other machine doesn't need build tools or
   downloads. A channel configuration builds with **that machine's own
   NixOS release**, not yours, so applying never quietly updates it. gennix
   downloads that release from releases.nixos.org by its name. It never
   copies NixOS code from the machine, so a machine can't make your
   computer run code.
2. **It checks against that machine.** The checks use that machine's disks,
   boot loader and accounts. One check is new: **you must still be able to
   deploy afterwards.** SSH stays on, root still accepts your key, and the
   firewall and port still let you in.
3. **It copies only what is missing.** Anything a public binary cache has is
   downloaded by the machine itself.
4. **It tries the new system there.** The watchdogs run *on that machine*.
   If your laptop sleeps or the network drops, the machine switches back by
   itself.
5. **It keeps the new system over a new connection.** If the new system cut
   off SSH or the network, "keep" can't arrive, and the machine switches
   back. You can't lock yourself out.

**Updating and going back work the same way:**

- `gennix -c nuc update` and `gennix -c nuc upgrade` move the configuration
  to newer NixOS code, build here, and try and keep it there. Afterwards root's
  channel *on that machine* is pointed at the new release. If that step fails,
  gennix keeps building with the new release anyway: it never quietly moves a
  machine back.
- `gennix -c nuc rollback [N]` goes back to one of **that machine's own
  generations** (they are already there: nothing is built or copied). It
  first shows what changes and checks that you can still reach the machine
  with that generation. A generation without SSH, or one where root doesn't
  accept your key yet, is refused.

Passwords for new users: set them there with `ssh root@nuc passwd <user>`.

To use a specific key, use your `~/.ssh/config` (`Host nuc`,
`IdentityFile …`), or set `NIX_SSHOPTS` as you would for Nix itself. The
design and its reasons are in [REMOTE.md](REMOTE.md).

## 7. When something goes wrong

**Errors are explained.** gennix translates Nix errors into what is wrong,
where (file and line), and how to fix it, preferably as a gennix command.
The full Nix output is always kept in `~/.cache/gennix/last-error.log`. Some
real examples:

```
$ gennix set services.openssh.enabled true
gennix: "services.openssh.enabled" is not a NixOS option; did you mean services.openssh.enable or services.opkssh.enable?

$ gennix pkg add nodejs_18
gennix: there is no package called nodejs_18; did you mean nodejs_22 or nodejs_24 or nodejs_26? (gennix pkg search nodejs_18)

$ gennix set services.openssh.enable yes
gennix: services.openssh.enable expects boolean, got "yes"

$ gennix verify          # after a ';' went missing in a hand edit
2. Full system evaluation, every value you set forced (nothing is built)
   FAILED after 0.6s:
   ✗ the file is not valid Nix: unexpected '=', expecting ';'
     where: configuration.nix:34
     the line: networking.networkmanager.enable = true;
     fix:   a ';' is probably missing at the end of the line before
     (full Nix output: /home/you/.cache/gennix/last-error.log)
```

gennix also explains conflicting definitions, removed or renamed options,
unfree, insecure and broken packages (with the exact setting that allows
them), infinite recursion, missing files, and failed builds (which package
failed, and its last log lines).

**"NixOS rejected this, so nothing was changed."** When a change doesn't
pass verification, gennix puts the file back exactly as it was. No version
is saved. Your configuration is still the last good one.

**A deploy is blocked by the safety checks.** In step 3, gennix refuses to
deploy when:

- a disk or partition in the configuration doesn't exist on this machine;
- the boot loader doesn't match the firmware (EFI or BIOS);
- the system is built for a different kind of computer.

These blocks are hard: fix the configuration, for example with `adopt` or by
using this machine's hardware settings. Some risks are "risky" instead:
you'd lose admin rights, a user couldn't log in, or `system.stateVersion`
changed. Those block the deploy too, but `gennix apply --advanced` deploys
anyway after showing them. Every blocked deploy ends with "Nothing on your
system was changed."

**The trial goes wrong.** If something looks broken during the 120-second
trial, don't type `keep`. Just wait, or type anything else. If a service
fails to start during activation, gennix switches back at once.

**After a deploy you regret.** Run `gennix rollback`. If the machine doesn't
boot properly, restart it and pick the previous entry in the **boot menu**.
NixOS keeps older systems there, and that always works.

## 8. Using gennix with an AI agent (MCP)

`gennix mcp` runs an MCP server (Model Context Protocol) over stdio. An AI
agent can then read and build your configurations with the same actions as
the CLI. For Claude Code:

```sh
claude mcp add gennix -- gennix mcp
```

**What an agent can do:** everything in the "Configurations", "Understand",
"Build" and "Versions" groups of [section 9](#9-command-reference-and-glossary),
plus `adopt_config` **(new)** and `check_nixos_update` (the report of
`update --check` / `upgrade --check`; carrying it out is yours). Changes can be previewed with `dry_run`, and
`apply_changes` makes several changes with one verification and one
version. An agent can never change Advanced settings: it gets a refusal that
tells it to explain the change to you, so you can make it yourself with
`--advanced` or in the TUI.

The agent works on its own selection: selecting or creating a configuration
there never changes the one *you* work on and deploy. A configuration the
agent adopts is not evaluated until you review it and run `gennix trust`;
the agent cannot do that. Settings that decide who can log in or become
root (SSH keys, passwords, sudo, the firewall, `/etc` files, cron) are
Advanced, so an agent cannot touch them at all. Some settings are an
ordinary choice for you but not for an agent on its own: turning on SSH,
Tailscale or remote desktop, opening firewall ports, changing DNS servers or
`/etc/hosts`, trusted SSH host keys, and environment variables or aliases for
every shell. An agent that wants one of those explains it to you instead.
That protects you when an agent is misled by text it reads (a README, a web
page) into doing something you did not ask for.

**What an agent can't do:** deploy. There's no tool for `apply`, `vm`,
`rollback` or anything that needs sudo. The agent is told to ask you to run
`gennix vm` and `gennix apply` yourself. Its changes get the same checks and
version history as yours, so you can review them (`history`, `show`) and
undo them.

**Example prompts:**

- "Explain in plain words what my NixOS configuration does."
- "Set my time zone to America/Chicago and install VLC and GIMP."
- "I want to reach this laptop over SSH from my desktop. Set that up, and
  tell me what it changes."
- "Look at github:someone/nix-config, tell me what it would change for me,
  and adopt it as `theirs` if it's safe."
- "Undo what you just did."

Home Manager and flake commands aren't available over MCP yet. Use the CLI
or the TUI for those.

## 9. Command reference and glossary

Usage: `gennix [flags] <command> [arguments]`. **Global flags go before the
command.**

| Flag | Meaning |
|---|---|
| `-c <name>` | run one command on another configuration (`system` = the running one, read-only) |
| `-n` | dry run: only show what would change |
| `-advanced` | allow changing Advanced settings |
| `-confirm-readable` | you agree that text typed into settings is readable by every user (no question) |
| `-channel <name>` | channel for the package and option catalogues (default: your release, e.g. `nixos-26.11`) |
| `-nixpkgs <path>` | path to nixpkgs (default: `<nixpkgs>` from `NIX_PATH`) |
| `-config <path>` | work on a configuration.nix directly (advanced; overrides `-c`) |

**Configurations**

| Command | What it does |
|---|---|
| `configs` | list configurations (selected, deployed, running) |
| `new <name>` | new configuration from your current system |
| `new <name> --from <config>` | new configuration as a copy of another one |
| `new <name> --clean` | new minimal configuration (keeps this machine's hardware settings) |
| `adopt <source> <name> [--host x]` | **new:** someone else's configuration, made to fit this machine |
| `use <name>` | select the configuration that commands work on |

**Understand (read-only)**

| Command | What it does |
|---|---|
| `overview` | what your configuration sets, per file and line |
| `explain <option>` | what a setting does, its real value, where it's set, and who wins |
| `inspect <dir\|file\|github:o/r\|git URL> [--host x]` | what a configuration does for you, and how it differs from yours |
| `option list [category] [group]` | browse all options by category |
| `option search <words…>` | search all options |
| `option info <option>` | docs, type and default of one option |
| `help secrets` | why a password in a setting is readable by everyone, and the safe ways |
| `version` | which gennix this is: version, build (commit) and date, also shown at the bottom right of the TUI |
| `settings [set <name> on\|off]` | gennix's own settings, such as `confirm-readable` |
| `pkg search <words…>` | search software |
| `pkg info <name>` | version, description and homepage |
| `pkg list` | installed software |
| `verify` | syntax and full evaluation of the whole configuration |

**Build** (each change is verified and saved as a version)

| Command | What it does |
|---|---|
| `set <option> <value>` | set an option (JSON value, otherwise text) |
| `unset <option>` | remove an option; the NixOS default applies again |
| `pkg add <name…>` / `pkg rm <name…>` | install / remove software |

**Collections**

| Command | What it does |
|---|---|
| `collection list` · `show <name>` | your collections, and what one holds |
| `collection save <name> [-title T] [-desc D] (-all \| <option>… pkg:<name>…)` | make a collection from this configuration |
| `collection apply <name> [-take <option>]…` | copy a collection into this configuration (§6.11) |

**Other machines**

| Command | What it does |
|---|---|
| `adopt root@host:/etc/nixos <name>` | take over another machine's configuration over SSH; it is deployed there |
| `target [root@host \| local]` | where this configuration is deployed (§6.12) |

**Versions**

| Command | What it does |
|---|---|
| `history` | recent versions |
| `show <version>` | what a version changed |
| `restore <version>` | go back to a version (saved as a new version) |
| `undo` | go back to the version before the latest one (again: one more step) |
| `save ["message"]` | **new:** check and save your own edits to the files as a version |
| `discard` | **new:** throw away unsaved edits (asks first) |
| `trust` | **new:** allow checking and building an adopted configuration after you reviewed it |

**Try and deploy**

| Command | What it does |
|---|---|
| `vm [-reset]` | boot the configuration in a throwaway VM (password `gennix`) |
| `build` | build the complete system without activating it |
| `boottest` | boot it headless in a VM and check that it comes up |
| `apply [--dry] [--test] [--boot-test] [--advanced]` | deploy in six steps with a 120-second trial (`deploy` also works) |
| `rollback [N] [--test] [--dry]` | switch back to the previous or to generation N, tried first like a deploy (sudo) |
| `update [--check] [--dry]` | install the newest NixOS of your release (security fixes), tried and kept like `apply` |
| `upgrade [--check] [--dry]` | move to the next NixOS release: renamed options, release notes about your machine, Home Manager along |

**Home, flakes, other**

| Command | What it does |
|---|---|
| `home init [user]` | set up Home Manager matching your NixOS release |
| `home <command>` | run `set`, `unset`, `pkg`, `option` on your home |
| `flake init` | convert the configuration to a flake (same NixOS version, every setting checked) |
| `flake update` | update NixOS and the other inputs; keep the old lock if that fails |
| `export <dir>` | copy the complete configuration to a directory |
| `refresh` | refresh the package and option catalogues |
| `tui` | the TUI (the default without a command) |
| `mcp` | MCP server on stdio, for agents |
| `help` | the full usage text |

Your configurations live in `~/nixos`. Set `GENNIX_HOME` to use another
folder, for example to experiment. Set `GENNIX_CHANNELS` to use a mirror of
channels.nixos.org (for releases, updates and the catalogues).

### Glossary

- **NixOS**: a Linux distribution where the whole system is described in
  configuration files and built from them.
- **configuration.nix**: the main file of a NixOS configuration. It sets
  options and imports other files, such as `hardware-configuration.nix`.
- **Option**: one setting, such as `time.timeZone` or
  `services.openssh.enable`. Every option has a type (on/off, text, list, …)
  and a default.
- **Package**: a piece of software from nixpkgs, NixOS' very large
  software collection.
- **Flake**: a way to pin the exact versions of NixOS and other sources in
  `flake.nix` and `flake.lock`, so that a build is reproducible.
- **Home Manager**: an add-on that manages per-user programs and settings
  files (in gennix: the Home layer, `home.nix`).
- **Generation**: one deployed version of the system. Older generations stay
  in the boot menu.
- **stateVersion**: `system.stateVersion` records which NixOS release this
  machine was *first installed* with, so that stored data stays compatible.
  It's not a version to upgrade. Keep your machine's own value.
- **nixos-hardware**: a public collection of settings for specific hardware
  (for example `lenovo/thinkpad/x1/6th-gen`, or AMD CPU modules). It's useful
  when it matches your machine, and wrong when it doesn't.

## 10. Limitations and known gaps

- **Search ranking.** Searching for words such as "ssh server" doesn't put
  `services.openssh.enable` first. Search for the program's name instead
  ("openssh").
- **Boot test and flakes.** `boottest` and `apply --boot-test` don't support
  flake configurations yet. Use `gennix vm` for those.
- **Catalogue for flakes.** The option and package catalogues follow the
  release of the running system, not the exact NixOS version pinned in a
  flake. Renamed options do follow the flake.
- **Upgrades in the TUI.** `update` and `upgrade` are command-line only for
  now; the TUI says when one is due.
- **Home Manager from a channel** (`<home-manager>`) is not moved along by
  `upgrade`; it tells you the command.
- **Structured editing.** Things that have names inside them, such as users,
  network interfaces or WireGuard peers, can be set on the command line
  (`gennix set users.users.alex.description "Alex"`), but the TUI doesn't
  have forms for them yet. In the TUI, such options show a hint with the
  `gennix set` command to use.
- **Code gennix doesn't edit.** Values computed by Nix code (`if`, `let`
  variables, functions) are read-only. gennix tells you so; edit those by
  hand. Package lists of the form `builtins.attrValues { inherit (pkgs) …; }`
  aren't edited either.
- **No Override button yet.** You can't force a value over another module's
  value from gennix yet, and there's no "format with nixfmt" action.
- **Home Manager and flakes over MCP.** Agents can't use `home` or `flake`
  commands yet.
- **Planned, not built:** GitHub sync (`github connect`, `sync`) with a
  secret scan, secrets with sops-nix, and one shared configuration for
  several machines (`clone`). For now, `adopt` is the way to bring a
  configuration to another machine.
