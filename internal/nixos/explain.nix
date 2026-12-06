# Asks NixOS itself what an option means and what its real value is in the
# system configuration (read-only; nothing is built).
{ option, sys }:
let
  nixos = sys;
  inherit (nixos) options;
  inherit (nixos.pkgs) lib;

  path = lib.splitString "." option;

  # Find the longest prefix that is a real option (e.g. for
  # i18n.extraLocaleSettings.LC_TIME that is i18n.extraLocaleSettings).
  find =
    n:
    if n == 0 then
      null
    else
      let
        p = lib.take n path;
        o = lib.attrByPath p null options;
      in
      if lib.isOption o then { inherit p o; } else find (n - 1);

  hit = find (builtins.length path);
  text = d: if builtins.isString d then d else d.text or "";
in
if hit == null then
  { found = false; }
else
  let
    o = hit.o;
    v = lib.attrByPath (lib.drop (builtins.length hit.p) path) null o.value;
  in
  {
    found = true;
    option = lib.concatStringsSep "." hit.p;
    description = text (o.description or "");
    type = o.type.description or "";
    value = lib.generators.toPretty { } v;
    default = if o ? default then lib.generators.toPretty { } o.default else null;
    files = map (d: toString d.file) o.definitionsWithLocations;
  }
