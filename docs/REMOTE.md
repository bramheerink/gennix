# Applying to another machine over SSH: design (2026-12-10; step 1 built)

Goal: one person (a company's administrator, or you) keeps every machine's
configuration in `~/nixos` on their own computer and applies it to each
machine from there, with the same safety net as on this machine. Nothing has
to be installed on the managed machine except NixOS and SSH.

Decision (user, 2026-12-10): gennix comes in as **root over SSH with a key**.
A key that can deploy NixOS is effectively root whatever the setup (it can
deploy any system), so a restricted sudo user would only look safer. The key
is what must be protected: one key per administrator, with a passphrase (ssh
agent) or a hardware key.

The person who *uses* a managed machine does not get root and is not in
`wheel` (user, 2026-12-10): root belongs to the administrator's key. So for
a remote target the guard "you keep admin rights (wheel + sudo)" becomes
"the administrator keeps deploy access" (below); a user without sudo is
normal there, not a lockout.

## The target

A configuration has a **target**: this machine (the default) or
`root@<host>` (an address, a host name, or a Tailscale name). It is kept in
the store's state file (`~/nixos/.gennix.json`), not in the configuration:
where you deploy from is about your computer, not about the machine.

`gennix target <config> root@nuc` sets it; `gennix target <config> local`
clears it. The header shows it: `● nuc → root@nuc`.

## Bringing an existing machine in

`gennix adopt root@nuc:/etc/nixos nuc` copies the machine's configuration
over SSH, as any adoption: not reviewed, nothing evaluated until you trust
it. Its hardware file comes along. The target is set to where it came from.

## What A does for a remote target

The same steps as on this machine, each one done where it belongs:

1. **Build here.** The configuration is built on your computer (faster, and
   the machine needs no build tools or downloads).
   A **channel** configuration builds with *that machine's* NixOS release
   (root's `nixos` channel there), never with yours: otherwise applying would
   quietly move the machine to your release. gennix reads only the release's
   *name* from the machine (validated, e.g. `nixos-26.11.1344.c8885d2a398f`)
   and downloads that release from releases.nixos.org. The NixOS code is
   never copied from the machine: it is evaluated on the administrator's
   computer, so a compromised machine must not be able to choose that code.
   (Tested: the NUC's adopted configuration built here gives exactly the
   store path that runs there.) A flake pins its NixOS code itself.
2. **Check against that machine.** The guards read the *machine's* facts
   over SSH (users, disks and partitions, boot loader, CPU vendor, free
   space in /boot, the running stateVersion), not this computer's.
   New for remote: **the deploy access must survive.** The new system must
   keep SSH on, root's key login allowed (`PermitRootLogin` not `no`), the
   key you deploy with among root's keys, and port 22 open. If not, A
   refuses before anything is copied.
3. **Copy.** `nix-copy-closure --to root@host --use-substitutes` sends only the store paths
   the machine lacks.
4. **Trial, on the machine.** The existing trial scripts run as root on the
   machine (`ssh root@host bash -c …`), with their watchdogs as systemd units
   *there*: if your laptop sleeps, the network drops or gennix crashes, the
   machine switches back by itself.
5. **Keep, over a new connection.** "Keep" is sent over a **fresh** SSH
   connection, not the one that started the trial. If the new system broke
   SSH or the network, keep cannot arrive and the watchdog switches back:
   you cannot lock yourself out of a remote machine.

The preview (what changes, services restarted, a restart needed for a new
kernel) compares with the machine's running system.

## Status and history

`gennix status` and the history compare with what runs on the target
(`readlink /run/current-system` and the generations over SSH). A target that
cannot be reached says so; it is never guessed.

## Step 1 as built (2026-12-10)

`gennix target`, `gennix adopt root@host:/path`, and `status`/`apply` for a
remote target. Every SSH call is a fresh connection (BatchMode, no
ControlMaster); gennix never accepts a host key by itself.

Tested on a NUC: its adopted configuration built here gave exactly the store
path running there; a change was tried, checked over a second connection and
kept; removing root's key was refused before copying; closing the firewall
for SSH (with --advanced) made keep fail and the NUC switched back by itself;
answering "no" switched back over a new connection.

`update`/`upgrade` work for a remote target too: the configuration moves to
newer NixOS code here, is built here, tried and kept there, and then root's
channel there is pointed at the new release. The configuration keeps building
with the newest release it was kept with, even if the channel there could not
follow (gennix never quietly moves a machine back).

`rollback` goes back to one of the machine's own generations (read over SSH;
nothing is built or copied). Before the trial it reads that generation's
files there: its SSH server, root's keys, and the sshd port and
PermitRootLogin. A generation that would cut off the administrator is
refused; the firewall is covered by the trial (keep cannot arrive).

Not yet for a remote target: setting the target from the TUI.

## Not now (later steps)

- The Machines tab (step 3): all targets at a glance.
- Applying to many machines at once.
- Installing a bare machine (nixos-anywhere, step 5).
- Machines that pull their configuration themselves.
