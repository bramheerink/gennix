# Every NixOS option, from the NixOS code at <nixpkgs>, in the format of the
# catalogue channels.nixos.org publishes (options.json): for use offline, and
# for NixOS code that has no published catalogue.
let
  nixpkgs = <nixpkgs>;
  lib = import (nixpkgs + "/lib");
  eval = import (nixpkgs + "/nixos/lib/eval-config.nix") {
    system = builtins.currentSystem;
    modules = [ { system.stateVersion = lib.trivial.release; } ];
  };
  # a description or default that does not evaluate is left out, not fatal
  safe = v: let r = builtins.tryEval (builtins.deepSeq v v); in if r.success then r.value else null;
  shown = o: (o.visible == true || o.visible == "shallow") && !(o.internal or false);
in
builtins.listToAttrs (map (o: {
  inherit (o) name;
  value = {
    type = o.type or "";
    readOnly = o.readOnly or false;
    description = safe (o.description or "");
    default = safe (o.default or null);
    declarations = map toString (o.declarations or [ ]);
  };
}) (builtins.filter shown (lib.optionAttrSetToDocList eval.options)))
