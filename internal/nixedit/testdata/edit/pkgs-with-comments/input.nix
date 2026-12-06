{ pkgs, ... }:
{
  environment.systemPackages = with pkgs; [
    git # version control
    vim
  ];
}
