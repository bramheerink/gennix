---
option: programs.neovim.defaultEditor
related: programs.neovim.enable, environment.variables
rank: 5
---

Makes Neovim the default text editor by setting the `EDITOR` environment variable, which programs like `git commit`, `crontab -e` and `sudoedit` use to decide which editor to open. It only works together with `programs.neovim.enable`; on its own it does nothing and installs nothing. Leave it off if you prefer another editor such as nano; in that case those programs use whatever editor is configured elsewhere. You may need to log out and back in before the change is noticed.

```nix
programs.neovim.defaultEditor = true;
```
