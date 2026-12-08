---
option: programs.neovim.withPython3
related: programs.neovim.enable, programs.neovim.withRuby
rank: 2
---

Adds Python 3 support to Neovim. Neovim can run plugins written in several languages, and some popular plugins are written in Python, so they need this to work. If a plugin or the `:checkhealth` command reports that a Python 3 provider is missing, turn this on. Off by default, which keeps the installation smaller. Has no effect unless `programs.neovim.enable` is on.

```nix
programs.neovim.withPython3 = true;
```
