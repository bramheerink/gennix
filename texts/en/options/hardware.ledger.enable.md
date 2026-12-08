---
option: hardware.ledger.enable
related: environment.systemPackages
rank: 2
---

Installs device rules that let normal users access Ledger hardware cryptocurrency wallets over USB, so apps like Ledger Live can talk to the device without running as root. Off by default; without it, the wallet is typically not detected or access is denied. Turn it on only if you own a Ledger device. It does not install the Ledger Live app itself; add that separately to your packages.

```nix
hardware.ledger.enable = true;
```
