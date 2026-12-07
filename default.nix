# Build gennix: nix-build   ·   install: nix-env -f . -i   ·   run: ./result/bin/gennix
{ pkgs ? import <nixpkgs> { } }:
pkgs.buildGoModule {
  pname = "gennix";
  version = "0.4.0";
  src = pkgs.lib.cleanSourceWith {
    src = ./.;
    # the catalogue tool (its own module, with its downloaded sources) is not
    # part of gennix; only its output, internal/pkgindex/overlay.tsv.gz, is
    filter = path: type:
      !(pkgs.lib.hasSuffix "/gennix" path && type == "regular")
      && baseNameOf path != "result"
      && !(pkgs.lib.hasInfix "/tools/catalog" path);
  };
  # proxyVendor keeps the C headers of go-tree-sitter, which go mod vendor drops
  proxyVendor = true;
  vendorHash = "sha256-FAf6uHKx5gDBfMbGjOOdr+sTmZfevJTODlW2wZz/oVg=";
  subPackages = [ "." "cmd/nixos-uptodate" ];
  meta = {
    description = "Build, check and deploy NixOS configurations without learning the Nix language";
    mainProgram = "gennix";
    license = pkgs.lib.licenses.mit;
  };
}
