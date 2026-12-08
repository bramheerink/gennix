---
option: programs.neovim.withRuby
related: programs.neovim.enable, programs.neovim.withPython3
rank: 2
---

Adds Ruby support to Neovim, needed only by the few plugins that are written in Ruby. If a plugin or `:checkhealth` reports that the Ruby provider is missing and you need that plugin, turn this on. Off by default, which keeps the installation smaller. Has no effect unless `programs.neovim.enable` is on.

```nix
programs.neovim.withRuby = true;
```
