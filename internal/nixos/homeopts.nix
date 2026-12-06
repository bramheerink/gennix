# All Home Manager options (the per-user layer), from the configuration's own
# Home Manager version: name (relative to home-manager.users.<user>), type,
# default and description.
{ sys }:
let
  inherit (sys.pkgs) lib;
  docs = lib.optionAttrSetToDocList (sys.options.home-manager.users.type.getSubOptions [ ]);
  txt = d: if d == null then null else if builtins.isString d then d else d.text or (builtins.toJSON d);
  safe = v: let r = builtins.tryEval (txt v); in if r.success then r.value else null;
in
map (o: {
  name = lib.removePrefix "<name>." o.name;
  type = o.type or "";
  description = txt (o.description or null);
  default = safe (o.default or null);
  readOnly = o.readOnly or false;
  declarations = map toString (o.declarations or [ ]);
}) (builtins.filter (o: (o.visible or true) && !(o.internal or false)) docs)
