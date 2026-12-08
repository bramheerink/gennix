---
option: programs.bat.enable
related: programs.bat.settings
rank: 2
---

Installs `bat`, a nicer version of the `cat` command for viewing files in the terminal. It adds syntax coloring, line numbers and Git change markers, and pages long files automatically. It can be configured system-wide through `programs.bat.settings`. It is purely a convenience; leaving it off changes nothing about your system, and `cat` keeps working as usual either way.

```nix
programs.bat.enable = true;
```
