# Catalogue of deprecated option paths for the current nixpkgs: renamed (with
# the new name), removed, changed and plain aliases. NixOS hides these from
# options.json; this lists them so nixtui can suggest the new name.
# Catalogue of hidden/deprecated option paths for the current nixpkgs (cache per channel revision).
let
  nixos = import <nixpkgs/nixos> { configuration = { boot.loader.grub.enable = false; fileSystems."/".device = "x"; system.stateVersion = "26.11"; }; };
  lib = nixos.pkgs.lib;
  desc = o: let d = o.description or ""; in if builtins.isString d then d else d.text or "";
  classify = o:
    let m = builtins.match "Alias of [{]option[}]`([^`]*)`[.]" (desc o); in
    if m != null then { kind = if o.visible or true then "alias" else "renamed"; to = builtins.head m; }
    else if (builtins.tryEval ((o.default or null) == "_mkMergedOptionModule")).value == true then { kind = "changed"; }
    else if o ? apply && !(o ? description) && !(o ? default) && (o.type.name or "") == "unspecified" then { kind = "removed"; }
    else { kind = "hidden"; };
  hidden = lib.filter (o: (o.visible or true) != true || (builtins.match "Alias of .*" (desc o)) != null)
    (lib.collect lib.isOption (removeAttrs nixos.options [ "_module" ]));
in map (o: { path = lib.showOption o.loc; } // classify o) hidden
