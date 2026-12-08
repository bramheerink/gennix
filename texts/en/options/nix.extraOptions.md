---
option: nix.extraOptions
related: nix.settings, nix.settings.experimental-features
rank: 12
---

Raw text that is added to the end of Nix's own settings file, `/etc/nix/nix.conf`. It exists for settings that are awkward to write any other way; for nearly everything, `nix.settings` is the clearer and safer place. Leave it empty unless a guide tells you to paste a specific line here. Because the text goes in unchecked, a typo or an invalid setting can make Nix print errors or refuse to work, which can stop you from rebuilding the system until you fix it.

```nix
nix.extraOptions = "keep-outputs = true";
```
