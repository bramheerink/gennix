# One evaluation that checks a configuration thoroughly (read-only, nothing is built):
#  - failed assertions and warnings, as data;
#  - for every touched option path: which option it belongs to, which files
#    define the winning value and at what priority, and the value itself is
#    forced (Nix is lazy: a bad value in an option nothing reads would
#    otherwise pass unnoticed);
#  - the toplevel derivation (the whole system evaluates).
{ sys, touched ? "[]" }:
let
  nixos = sys;
  inherit (nixos) options;
  cfg = nixos.config;
  inherit (nixos.pkgs) lib;

  # sys: the evaluated NixOS system (channel: eval-config.nix, flake:
  # nixosConfigurations.<host>); both have config, options and pkgs.
  paths = builtins.fromJSON touched;

  # Force a value deeply, but not into packages or huge package sets.
  force =
    depth: v:
    if depth == 0 then
      null
    else if lib.isDerivation v then
      v.drvPath
    else if builtins.isList v then
      map (force (depth - 1)) v
    else if builtins.isAttrs v then
      lib.mapAttrs (_: force (depth - 1)) v
    else if builtins.isFunction v then
      null
    else
      v;

  # The deepest prefix of path that is a real option.
  find =
    path: n:
    if n == 0 then
      null
    else
      let
        p = lib.take n path;
        o = lib.attrByPath p null options;
      in
      if lib.isOption o then { inherit p o; } else find path (n - 1);

  info =
    path:
    let
      hit = find path (builtins.length path);
    in
    if hit == null then
      {
        found = false;
        path = path;
      }
    else
      {
        found = true;
        inherit path;
        option = lib.concatStringsSep "." hit.p;
        highestPrio = hit.o.highestPrio or 9999;
        files = map toString (hit.o.files or [ ]);
        readOnly = hit.o.readOnly or false;
        forced = builtins.deepSeq (force 6 (lib.attrByPath path null cfg)) true;
      };

  failed = map (a: a.message) (builtins.filter (a: !a.assertion) cfg.assertions);
in
{
  warnings = cfg.warnings;
  inherit failed;
  paths = map info paths;
  drvPath = if failed == [ ] then cfg.system.build.toplevel.drvPath else null;
  # what boots: a new kernel or initrd needs a restart after deploying
  boot =
    let
      out = v: let r = builtins.tryEval (toString v); in if r.success then r.value else "";
    in
    if failed == [ ] then {
      kernel = out cfg.boot.kernelPackages.kernel.outPath;
      initrd = out cfg.system.build.initialRamdisk.outPath;
    } else { kernel = ""; initrd = ""; };
}
