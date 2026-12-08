---
option: nix.gc.options
related: nix.gc.automatic, nix.gc.dates
rank: 10
---

Extra instructions passed to the cleanup program when automatic garbage collection runs. Left empty, it only deletes things no system generation uses, so old generations stay and keep their space. The most common value is `--delete-older-than 30d`, which removes generations older than thirty days so their files can be cleaned up too. Be aware that deleted generations disappear from the boot menu and can no longer be rolled back to. Only matters when `nix.gc.automatic` is on.

```nix
nix.gc.options = "--delete-older-than 30d";
```
