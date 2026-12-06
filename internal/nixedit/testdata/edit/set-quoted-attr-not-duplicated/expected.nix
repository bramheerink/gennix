{ ... }:
{
  fileSystems."/" = {
    device = "/dev/disk/by-label/root";
    fsType = "btrfs";
  };
}
