---
option: services.hypridle.enable
related: programs.hyprland.enable, programs.hyprlock.enable
rank: 2
---

Hypridle is the idle watcher made for the Hyprland desktop. It runs in the background of your graphical session and can dim the screen, lock it, or suspend the machine after a period of inactivity. Enabling this installs hypridle and starts it automatically when your graphical session begins. What it actually does is defined in your own hypridle configuration file in your home directory. Leave it off if you do not use Hyprland or already have another idle or screen-lock tool.

```nix
services.hypridle.enable = true;
```
