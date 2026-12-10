# Facts about a configuration that decide whether deploying it could lock you
# out or leave the machine unbootable. Read-only; nothing is built.
{ sys }:
let
  nixos = sys;
  cfg = nixos.config;
  inherit (nixos.pkgs) lib;

  # Some sub-options have no default and throw when read; treat those as null.
  get =
    v:
    let
      t = builtins.tryEval v;
    in
    if t.success then t.value else null;
  str = v: if v == null then null else toString v;

  normal = lib.filterAttrs (_: u: u.isNormalUser) cfg.users.users;
  canLogin =
    u:
    builtins.any (x: x != null) [
      (get (u.password or null))
      (get (u.hashedPassword or null))
      (get (u.hashedPasswordFile or null))
      (get (u.initialPassword or null))
      (get (u.initialHashedPassword or null))
    ]
    || (get u.openssh.authorizedKeys.keys) != [ ];
in
{
  stateVersion = cfg.system.stateVersion;
  hostName = cfg.networking.hostName;
  hostPlatform = nixos.pkgs.stdenv.hostPlatform.system;
  fileSystems = lib.mapAttrsToList (mp: fs: {
    mountPoint = mp;
    device = str (get fs.device);
    label = str (get fs.label);
    fsType = get fs.fsType;
    nofail = builtins.elem "nofail" (get fs.options);
  }) cfg.fileSystems;
  swapDevices = map (s: {
    device = str (get s.device);
    label = str (get (s.label or null));
  }) cfg.swapDevices;
  loader = {
    systemdBoot = cfg.boot.loader.systemd-boot.enable;
    grub = cfg.boot.loader.grub.enable;
    grubEfi = cfg.boot.loader.grub.efiSupport;
    grubDevices = cfg.boot.loader.grub.devices;
    isContainer = cfg.boot.isContainer;
  };
  mutableUsers = cfg.users.mutableUsers;
  sudo = cfg.security.sudo.enable || (cfg.security.sudo-rs.enable or false);
  doas = cfg.security.doas.enable;
  users = lib.mapAttrs (_: u: {
    groups = u.extraGroups;
    canLogin = canLogin u;
  }) normal;
  # can the administrator still deploy to it over SSH as root?
  ssh = {
    enable = cfg.services.openssh.enable;
    permitRootLogin = get (cfg.services.openssh.settings.PermitRootLogin or null);
    ports = get cfg.services.openssh.ports;
    openFirewall = get cfg.services.openssh.openFirewall;
    rootKeys = get cfg.users.users.root.openssh.authorizedKeys.keys;
    rootKeyFiles = builtins.length (get cfg.users.users.root.openssh.authorizedKeys.keyFiles);
    keysInHome = get (cfg.services.openssh.authorizedKeysInHomedir or true);
    firewall = cfg.networking.firewall.enable;
    allowedTCPPorts = get cfg.networking.firewall.allowedTCPPorts;
    trustedInterfaces = get cfg.networking.firewall.trustedInterfaces;
  };
  intelMicrocode = cfg.hardware.cpu.intel.updateMicrocode;
  amdMicrocode = cfg.hardware.cpu.amd.updateMicrocode;
}
