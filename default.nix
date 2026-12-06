# Build nixtui: nix-build   ·   install: nix-env -f . -i   ·   run: ./result/bin/nixtui
{ pkgs ? import <nixpkgs> { } }:
pkgs.buildGoModule {
  pname = "nixtui";
  version = "0.4.0";
  src = pkgs.lib.cleanSourceWith {
    src = ./.;
    filter = path: type: !(pkgs.lib.hasSuffix "/nixtui" path && type == "regular") && baseNameOf path != "result";
  };
  # proxyVendor keeps the C headers of go-tree-sitter, which go mod vendor drops
  proxyVendor = true;
  vendorHash = "sha256-FAf6uHKx5gDBfMbGjOOdr+sTmZfevJTODlW2wZz/oVg=";
  subPackages = [ "." ];
  meta = {
    description = "Build, check and deploy NixOS configurations without learning the Nix language";
    mainProgram = "nixtui";
    license = pkgs.lib.licenses.mit;
  };
}
