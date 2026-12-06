{ config, lib, ... }:
{
  options.my.enable = lib.mkEnableOption "my thing";
  config = {
    networking.hostName = "box";
    time.timeZone = "UTC";
  };
}
