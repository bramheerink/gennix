{ pkgs ? import <nixpkgs> { } }:
pkgs.mkShell {
  packages = with pkgs; [
    go
    gopls
    gotools
    # keyboard layouts and console keymaps: the pickers read them from the
    # Nix store (always there on NixOS; this brings them to CI)
    xkeyboard_config
    kbd.out
  ];
}
