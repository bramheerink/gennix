# NixOS module: tell in the shell prompt when the system needs a rebuild,
# a restart, or an update.
#
#   imports = [ /path/to/gennix/nix/nixos-uptodate.nix ];
#   programs.nixos-uptodate.enable = true;
#
# A background service runs nixos-uptodate (it evaluates the configuration
# like nixos-rebuild, without building) after boot, after every rebuild,
# when /etc/nixos changes, and every hour; it writes its answer to
# /run/nixos-uptodate. The prompt only reads that file, so it costs nothing:
#
#   ⟳ rebuild [alice@laptop:~]$      your configuration differs from what runs
#   ↻ restart [alice@laptop:~]$      another kernel runs than the system has
#   ⬆ update  [alice@laptop:~]$      a newer NixOS release is out
{ config, lib, pkgs, ... }:
let
  cfg = config.programs.nixos-uptodate;
  dir = "/run/nixos-uptodate";
  flags = lib.concatStringsSep " " (
    lib.optional (cfg.flake != null) "-flake ${lib.escapeShellArg cfg.flake}"
    ++ lib.optional (!cfg.checkUpdates) "-offline"
  );
in
{
  options.programs.nixos-uptodate = {
    enable = lib.mkEnableOption "a background check whether the running system matches its configuration (rebuild, restart or update needed), shown with `nixos-uptodate` and in the shell prompt";
    package = lib.mkOption {
      type = lib.types.package;
      default = import ../nixos-uptodate.nix { inherit pkgs; };
      defaultText = lib.literalExpression "nixos-uptodate from gennix";
      description = "The nixos-uptodate package.";
    };
    prompt = lib.mkOption {
      type = lib.types.bool;
      default = true;
      description = "Show the answer before the bash and zsh prompt (⟳ rebuild, ↻ restart, ⬆ update); nothing when all is well.";
    };
    flake = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "/etc/nixos#myhost";
      description = "The flake the system is built from. Default: /etc/nixos when it has a flake.nix, otherwise the channel configuration (nixos-config in NIX_PATH).";
    };
    checkUpdates = lib.mkOption {
      type = lib.types.bool;
      default = true;
      description = "Also ask channels.nixos.org whether a newer NixOS release is out (one small request, at most every six hours).";
    };
    command = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "gennix status --json";
      description = "Command that prints the answer as JSON (default: nixos-uptodate -json). With gennix, whose configurations live in your home folder: \"gennix status --json\", together with `user`.";
    };
    user = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "alice";
      description = "User the check runs as (for gennix: the owner of the configurations). Default: an unprivileged user made for it, never root: the check evaluates Nix code.";
    };
    interval = lib.mkOption {
      type = lib.types.str;
      default = "1h";
      description = "How often to check besides after boot, rebuilds and changes in /etc/nixos (a systemd time span).";
    };
  };

  config = lib.mkIf cfg.enable {
    environment.systemPackages = [ cfg.package ];

    systemd.services.nixos-uptodate = {
      description = "Check whether the running system matches its configuration";
      # evaluate as nixos-rebuild run with sudo would: root's search path
      environment = {
        NIX_PATH = lib.concatStringsSep ":" config.nix.nixPath;
        XDG_CACHE_HOME = "/var/cache/nixos-uptodate";
      };
      path = [ cfg.package config.nix.package pkgs.coreutils pkgs.gnugrep ];
      serviceConfig = {
        Type = "oneshot";
        Nice = 19;
        IOSchedulingClass = "idle";
        RuntimeDirectory = "nixos-uptodate";
        RuntimeDirectoryPreserve = "yes";
        RuntimeDirectoryMode = "0755";
        CacheDirectory = "nixos-uptodate";
        TimeoutStartSec = "5min";
        User = if cfg.user == null then "nixos-uptodate" else cfg.user;
      };
      script = ''
        ${if cfg.command != null then cfg.command else "nixos-uptodate -json ${flags}"} > ${dir}/status.json.tmp || true
        mv ${dir}/status.json.tmp ${dir}/status.json
        word=""
        case "$(grep -o '"state": "[a-z-]*"' ${dir}/status.json | head -1)" in
          *'"behind"'|*'"built"') word=rebuild ;;
          *'"restart"'|*'"next-boot"'|*'"test"') word=restart ;;
          *'"current"') grep -q '"available": true' ${dir}/status.json && word=update ;;
        esac
        printf '%s' "$word" > ${dir}/prompt.tmp
        mv ${dir}/prompt.tmp ${dir}/prompt
      '';
    };
    # a system user without rights of its own: the check evaluates Nix code,
    # so it does not run as root
    users.users.nixos-uptodate = lib.mkIf (cfg.user == null) {
      isSystemUser = true;
      group = "nixos-uptodate";
      description = "nixos-uptodate check";
    };
    users.groups.nixos-uptodate = lib.mkIf (cfg.user == null) { };

    systemd.timers.nixos-uptodate = {
      wantedBy = [ "timers.target" ];
      timerConfig = {
        OnBootSec = "2min";
        OnUnitActiveSec = cfg.interval;
      };
    };
    # after a rebuild (a new generation) and when the configuration changes
    systemd.paths.nixos-uptodate = {
      wantedBy = [ "paths.target" ];
      pathConfig.PathChanged = [ "/nix/var/nix/profiles" "/etc/nixos" ];
    };
    # also after nixos-rebuild test (which adds no generation)
    system.activationScripts.nixos-uptodate = lib.stringAfter [ "etc" ] ''
      ${config.systemd.package}/bin/systemctl start --no-block nixos-uptodate.service 2>/dev/null || true
    '';

    programs.bash.interactiveShellInit = lib.mkIf cfg.prompt ''
      __nixos_uptodate_prompt() {
        local w="" p=""
        read -r w < ${dir}/prompt 2>/dev/null
        case "$w" in
          rebuild) p=$'\001\e[33m\002⟳ rebuild\001\e[0m\002 ' ;;
          restart) p=$'\001\e[35m\002↻ restart\001\e[0m\002 ' ;;
          update)  p=$'\001\e[36m\002⬆ update\001\e[0m\002 ' ;;
        esac
        PS1="$p''${PS1#"$__nixos_uptodate_p"}"
        __nixos_uptodate_p="$p"
      }
      if [[ "$(declare -p PROMPT_COMMAND 2>/dev/null)" == "declare -a"* ]]; then
        PROMPT_COMMAND+=(__nixos_uptodate_prompt)
      else
        PROMPT_COMMAND="''${PROMPT_COMMAND:+$PROMPT_COMMAND;}__nixos_uptodate_prompt"
      fi
    '';
    programs.zsh.interactiveShellInit = lib.mkIf cfg.prompt ''
      __nixos_uptodate_prompt() {
        local w="" p=""
        read -r w < ${dir}/prompt 2>/dev/null
        case "$w" in
          rebuild) p='%F{yellow}⟳ rebuild%f ' ;;
          restart) p='%F{magenta}↻ restart%f ' ;;
          update)  p='%F{cyan}⬆ update%f ' ;;
        esac
        PROMPT="$p''${PROMPT#"$__nixos_uptodate_p"}"
        __nixos_uptodate_p="$p"
      }
      autoload -Uz add-zsh-hook && add-zsh-hook precmd __nixos_uptodate_prompt
    '';
  };
}
