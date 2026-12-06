# Options declared by the configuration's own modules (declarations inside
# dir), so they can be shown and edited like NixOS options.
{ sys, dir }:
let
  nixos = sys;
  lib = nixos.pkgs.lib;
  docs = lib.optionAttrSetToDocList nixos.options;
  mine = o: lib.any (d: lib.hasPrefix dir (toString d)) o.declarations;
  txt = d: if d == null then null else if builtins.isString d then d else d.text or (builtins.toJSON d);
in map (o: {
  inherit (o) name type readOnly;
  description = o.description or null;
  default = txt (o.default or null);
  example = txt (o.example or null);
  declarations = map toString o.declarations;
}) (builtins.filter (o: o.visible && mine o) docs)
