# nixos-uptodate

Does the running NixOS system match what its configuration builds now? Do I
need a rebuild, or a restart?

```
$ nixos-uptodate
✓ up to date (the next start uses new early boot files)
  checked   channel configuration /etc/nixos/configuration.nix
  running   /nix/store/cpfz65…-nixos-system-laptop-26.11.937.dd3cfcafd316
  booted    /nix/store/vjwnhf…-nixos-system-nixos-26.11.937.dd3cfcafd316
```

NixOS does not record which files a system was built from. nixos-uptodate
evaluates the configuration the way `nixos-rebuild` does (a flake in
`/etc/nixos`, `-flake REF[#host]`, or `<nixpkgs/nixos>` with `NIX_PATH` and
`-I`), read-only and without root: nothing is built and nothing is written
(no `.drv` files, no `flake.lock`). The store path it would build is compared
with `/run/current-system`, the default boot entry and `/run/booted-system`:

| answer | exit |
|---|---|
| up to date | 0 |
| rebuild needed · built but not applied | 1 |
| restart recommended (another kernel runs) · starts at next restart · applied until restart (`nixos-rebuild test`) | 2 |
| unknown (the evaluation failed) | 3 |

The evaluation takes seconds (Nix recomputes the whole build graph of the
system every time), so the answer is reused while nothing it depends on
changed: the configuration's files byte for byte (through symlinks: a
configuration in a dotfiles folder linked from /etc/nixos counts as that
folder; a file only root can read by its size and change time), files it
names outside its folder, and nixpkgs by its store path. An answer is only
stored when no file changed while evaluating. Then it answers in about
a tenth of a second. A reused answer is checked again after a day; after an
hour when the configuration reads things that can change by themselves
(`builtins.fetchGit` on a branch, `getEnv`). `-fresh` evaluates again.

Output paths are compared, not derivations: different derivations can build
the same system, and systems from images or other machines have no local
derivation.

Limits: options given once to `nixos-rebuild` (`--override-input`, `-I`, a
specialisation) are invisible unless given again; a user channel in your
`NIX_PATH` differs from root's (it says so); "up to date" is relative to your
channel or lock file, not to upstream; the same path does not prove that the
activation succeeded.

Part of [gennix](../../README.md), which uses the same check in its top bar.

## In the shell prompt

`nix/nixos-uptodate.nix` is a NixOS module. A background service runs the
check after boot, after every rebuild, when `/etc/nixos` changes and every
hour, and writes the answer to `/run/nixos-uptodate`; the bash and zsh
prompts only read that file:

```
⟳ rebuild [alice@laptop:~]$     your configuration differs from what runs
↻ restart [alice@laptop:~]$     another kernel runs than the system has
⬆ update  [alice@laptop:~]$     a newer NixOS release is out
```

```nix
imports = [ /path/to/gennix/nix/nixos-uptodate.nix ];
programs.nixos-uptodate.enable = true;
# with gennix, whose configurations live in your home folder:
# programs.nixos-uptodate = { command = "gennix status --json"; user = "alice"; };
```

Elsewhere (fish, starship): read `/run/nixos-uptodate/prompt` (one word:
rebuild, restart, update, or nothing). Tested in a VM: `nix-build tests/uptodate.nix`.
