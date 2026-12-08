---
option: programs.git.lfs.enable
related: programs.git.enable
rank: 2
---

Installs Git LFS (Large File Storage) and sets it up for Git. LFS is used by projects that store big files, such as images, videos, game assets or datasets, outside the normal Git history. If you clone such a project without LFS, you get small placeholder files instead of the real content. Leave it off unless you work with repositories that use LFS. Works together with `programs.git.enable`.

```nix
programs.git.lfs.enable = true;
```
