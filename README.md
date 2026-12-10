# gennix

Build, check and deploy NixOS configurations without learning the Nix language,
from the command line, a colorful TUI, or through an AI agent (MCP).

- Edits your own `.nix` files in place (comments and style preserved).
- Every change is type-checked, verified with a full NixOS evaluation and saved
  as a version, so you can always undo it.
- Deploying builds the system first, checks that you cannot lock yourself out,
  activates it on trial, and switches back automatically unless you keep it.
  Switching back restores the system, not data that programs changed in the
  meantime ([what is and isn't promised](docs/MANUAL.md#1-what-gennix-is)).
- Explains any configuration, yours or someone else's, in plain language, and
  can adopt it for your machine.

> **Alpha.** gennix works and is tested on real machines and in NixOS VMs, but
> things may still change between versions. It never changes your running
> system without asking, and every change can be undone.

## Install

Try it without installing (on NixOS; flakes are switched on for this one
command):

```sh
nix run --extra-experimental-features 'nix-command flakes' github:bramheerink/gennix/v0.9-alpha
```

Install it for your user, without flakes:

```sh
nix-env -if https://github.com/bramheerink/gennix/archive/refs/tags/v0.9-alpha.tar.gz
```

Or in a NixOS configuration that is a flake:

```nix
inputs.gennix.url = "github:bramheerink/gennix/v0.9-alpha";
# …
environment.systemPackages = [ inputs.gennix.packages.${pkgs.system}.default ];
```

Then run `gennix`. From a checkout:

```sh
nix-build                        # build (runs the tests)
./result/bin/gennix inspect /etc/nixos
./result/bin/gennix new laptop   # your own configuration in ~/nixos/laptop
./result/bin/gennix              # the TUI
```

- User manual: [docs/MANUAL.md](docs/MANUAL.md)
- Design and status: [docs/DESIGN.md](docs/DESIGN.md)
- Tests: `nix-build` (unit), `tests/cli-e2e.sh` (CLI), and NixOS VM tests
  `nix-build tests/e2e.nix` (offline, fresh machine), `tests/workflow.nix`
  (a new user's whole flow with reboots and an update), `tests/deploy.nix`
  (deploy safety net), `tests/chaos.nix`; CI runs them on every push to
  main, the chaos test only when started by hand
  (`.github/workflows/ci.yml`)
