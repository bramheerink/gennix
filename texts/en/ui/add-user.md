---
title: Add a user
---

A person who logs in to this machine, with their own home folder (`/home/<name>`) and password.

gennix creates a **normal user**. Afterwards you can add [groups](option:users.users.<name>.extraGroups), a [login shell](option:users.users.<name>.shell) or an [SSH key](option:users.users.<name>.openssh.authorizedKeys.keys), and administrator rights (the `wheel` group, Advanced).

NixOS creates the account when you deploy. `adduser` is not needed: an account made with it would not be part of your configuration.
