---
option: users.groups
related: users.users.<name>.extraGroups, users.users.<name>.group, users.users
rank: 6
---

Extra user groups that NixOS should create. Groups are used to share access to files and devices between several users or services. Each entry is named after the group and can set things like a fixed group ID or its members. Many groups, such as `wheel` or `docker`, are already created by NixOS or by the modules that need them, so you only need this for your own groups. Left empty, only those built-in groups exist. Removing a group a service or user relies on can cut off access to its files.

```nix
users.groups.media = { };
```
