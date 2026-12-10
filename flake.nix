# gennix as a flake (alpha: things may still change between versions).
#
#   try it:      nix run github:bramheerink/gennix
#   install it:  nix profile install github:bramheerink/gennix
#   in NixOS:    inputs.gennix.url = "github:bramheerink/gennix";
#                environment.systemPackages = [ inputs.gennix.packages.${pkgs.system}.default ];
#
# Flakes must be on: add --extra-experimental-features 'nix-command flakes'
# to a command, or nix.settings.experimental-features = [ "nix-command" "flakes" ];
{
  description = "gennix (alpha): build, check and deploy NixOS configurations without learning the Nix language";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" ];
      forAll = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forAll (pkgs: rec {
        gennix = import ./default.nix {
          inherit pkgs;
          rev = self.shortRev or self.dirtyShortRev or "";
          date = builtins.substring 0 8 (self.lastModifiedDate or "");
        };
        default = gennix;
      });

      apps = forAll (pkgs: {
        default = {
          type = "app";
          program = "${self.packages.${pkgs.system}.gennix}/bin/gennix";
        };
      });

      overlays.default = final: prev: {
        gennix = import ./default.nix { pkgs = final; };
      };
    };
}
