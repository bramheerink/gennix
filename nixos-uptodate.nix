# Only the nixos-uptodate tool: nix-build nixos-uptodate.nix
# (default.nix builds it together with gennix.)
{ pkgs ? import <nixpkgs> { } }:
(import ./default.nix { inherit pkgs; }).overrideAttrs (old: {
  pname = "nixos-uptodate";
  subPackages = [ "cmd/nixos-uptodate" ];
  meta = old.meta // {
    description = "Tell whether the running NixOS system matches its configuration: rebuild or restart needed?";
    mainProgram = "nixos-uptodate";
  };
})
