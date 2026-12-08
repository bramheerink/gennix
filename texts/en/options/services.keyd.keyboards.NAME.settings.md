---
option: services.keyd.keyboards.<name>.settings
related: services.keyd.enable, services.keyd.keyboards.<name>.ids
rank: 3
---

The key remapping rules for one keyboard profile, written to `/etc/keyd/<name>.conf`. Sections such as `main` hold the mappings, for example `capslock = "overload(control, esc)"`. Which keyboards the profile applies to is set separately with `ids` (all keyboards by default). For symbols, use key names like `equal` instead of `=`. Left empty, no keys are changed. A mistake usually just means the remap does not work, but mapping away keys you need can make typing awkward until you fix it.

```nix
services.keyd.keyboards.default.settings.main.capslock = "overload(control, esc)";
```
