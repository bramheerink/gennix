# nixtui

Build, check and deploy NixOS configurations without learning the Nix language,
from the command line, a colorful TUI, or through an AI agent (MCP).

- Edits your own `.nix` files in place (comments and style preserved).
- Every change is type-checked, verified with a full NixOS evaluation and saved
  as a version, so you can always undo it.
- Deploying builds the system first, checks that you cannot lock yourself out,
  activates it on trial, and switches back automatically unless you keep it.
- Explains any configuration, yours or someone else's, in plain language, and
  can adopt it for your machine.

```sh
nix-build                        # build (runs the tests)
./result/bin/nixtui inspect /etc/nixos
./result/bin/nixtui new laptop   # your own configuration in ~/nixos/laptop
./result/bin/nixtui              # the TUI
```

- User manual: [docs/MANUAL.md](docs/MANUAL.md)
- Design and status: [docs/DESIGN.md](docs/DESIGN.md)
- Deploy safety test (VM): `nix-build tests/deploy.nix`
