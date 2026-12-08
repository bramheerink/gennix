---
title: Add a mounted drive or share
---

A disk, partition or network share that is mounted at a folder at every start. You give the folder; then set:

- the [device](option:fileSystems.<name>.device), e.g. `/dev/disk/by-uuid/…` (see `lsblk -f`)
- its [file system type](option:fileSystems.<name>.fsType), e.g. `ext4`, `btrfs`, `nfs`

A wrong entry can stop the machine from starting. Try it with `V` (VM) first, or add the [mount option](option:fileSystems.<name>.options) `nofail`.
