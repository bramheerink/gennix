---
option: services.fprintd.enable
related: security.pam.services, services.fprintd.tod.enable
rank: 6
---

Runs fprintd, the service that talks to fingerprint readers, so you can enroll fingerprints and use them to unlock the screen, log in or confirm `sudo`. After enabling, enroll a finger with `fprintd-enroll` or your desktop's settings. Only works if your reader is supported by libfprint; some readers need extra drivers. Leave it off if your computer has no fingerprint reader.

```nix
services.fprintd.enable = true;
```
