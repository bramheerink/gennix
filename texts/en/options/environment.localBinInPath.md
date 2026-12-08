---
option: environment.localBinInPath
related: environment.systemPackages, environment.variables
rank: 2
---

Adds `~/.local/bin`, the personal program folder in each user's home directory, to the search path for commands. Some tools, such as `pipx` or install scripts, put programs there and expect you to run them by name. Off by default, so programs in that folder only run when you type their full path. Turning it on affects all users. It is safe, though it means a program in your home folder can take precedence over or be confused with a system command of the same name.

```nix
environment.localBinInPath = true;
```
