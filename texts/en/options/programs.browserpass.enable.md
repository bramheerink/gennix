---
option: programs.browserpass.enable
related: programs.gnupg.agent.enable, programs.firefox.enable
rank: 2
---

Installs the native helper for Browserpass, a browser extension that fills in passwords from `pass`, the standard Unix password manager. The extension alone cannot read your password files; this helper is the bridge and is registered for Firefox and Chromium-based browsers such as Chrome, Brave and Vivaldi. Turn it on only if you use `pass` together with the Browserpass extension. Your GPG setup must already work for decrypting passwords.

```nix
programs.browserpass.enable = true;
```
