---
option: programs.neovim.enable
related: programs.neovim.defaultEditor, programs.neovim.configure, programs.neovim.withPython3
rank: 7
---

Installs Neovim, a modern version of the Vim text editor, in a way that lets NixOS manage plugins, language providers and aliases such as `vi` and `vim`. As long as you leave `programs.neovim.configure` empty, Neovim still reads your own `~/.config/nvim` configuration as usual. Once you put settings or plugins in `programs.neovim.configure`, Neovim uses the NixOS-generated configuration instead and your own `init.vim` or `init.lua` is no longer loaded automatically. Leave it off if you do not use Neovim.

```nix
programs.neovim.enable = true;
```
