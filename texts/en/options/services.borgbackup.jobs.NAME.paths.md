---
option: services.borgbackup.jobs.<name>.paths
related: services.borgbackup.jobs.<name>.repo, services.borgbackup.jobs.<name>.encryption.mode, services.borgbackup.jobs.<name>.startAt, services.borgbackup.jobs.<name>.exclude
rank: 8
---

The folders or files that this BorgBackup job copies into its backup. Borg makes compressed, deduplicated and optionally encrypted backups, and NixOS runs each job on a schedule. List the data you care about, typically your home folder or service data. Each job also needs a repository (`repo`) and an encryption mode. Exactly one of `paths` or `dumpCommand` must be set: leaving both unset, or setting both, stops the rebuild with an error.

```nix
services.borgbackup.jobs.home.paths = [ "/home/alice" ];
```
