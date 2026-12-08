---
title: Add a group
---

A group bundles users so they share access: to files and folders owned by the group, or to devices and programs that check it. NixOS already makes groups like `docker`, `audio` or `networkmanager` when you turn those on.

Make your own, e.g. for a shared family folder, then add users to it with the group's [members](option:users.groups.<name>.members) or each user's [extra groups](option:users.users.<name>.extraGroups).
