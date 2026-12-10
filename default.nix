# Build gennix: nix-build   ·   install: nix-env -f . -i   ·   run: ./result/bin/gennix
{ pkgs ? import <nixpkgs> { }, rev ? "", date ? "" }:
pkgs.buildGoModule {
  pname = "gennix";
  version = "0.9alpha";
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
  vendorHash = "sha256-QcbO7oUY0lpxA3IDQiGDQLOUDObnb/O0wAuon62cSI4=";
  subPackages = [ "." "cmd/nixos-uptodate" ];
  # which commit and date it was built from (shown at the bottom right)
  ldflags = pkgs.lib.optionals (rev != "") [ "-X gennix/internal/buildinfo.commit=${rev}" ]
    ++ pkgs.lib.optionals (date != "") [ "-X gennix/internal/buildinfo.date=${date}" ];
  meta = {
    description = "Build, check and deploy NixOS configurations without learning the Nix language";
    mainProgram = "gennix";
    license = pkgs.lib.licenses.mit;
  };
}
