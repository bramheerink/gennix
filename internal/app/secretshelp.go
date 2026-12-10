package app

// SecretsHelp is the text of "gennix help secrets": why a password written in
// a NixOS setting is readable by everyone, and how to keep it private.
const SecretsHelp = `Secrets in NixOS: why a password in a setting is readable by everyone

NixOS turns your configuration into files in /nix/store: configuration files,
scripts and services. The store is shared by all users so that software can be
reused safely, and Nix has no per-file permissions in it: every user and every
program on the machine can read every file there. So a password, Wi-Fi key or
token written in a setting (services.x.password = "…") ends up readable by
all of them. It also stays in the configuration's version history (and on
GitHub if you ever push it), and in old system versions until they are
cleaned up.

What the multi-user model does protect: no user can change the store or
another user's software, builds run in a sandbox, and only root can change the
system. What it does not protect is that the contents can be read.

Other Linux systems keep such a secret private with file permissions (like
/etc/shadow, readable by root only). On NixOS you do the same, but outside the
store: the configuration only says where the secret is, and the secret itself
gets onto the machine another way.

The safe ways, simplest first:

  1. Use the setting's file variant. Most settings that take a secret have one:
     passwordFile, tokenFile, pskFile, environmentFile, …  Put the secret in a
     file outside the configuration, readable by root only:
         sudo install -m 600 /dev/null /var/lib/secrets/x
         sudoedit /var/lib/secrets/x
     and set the file variant to "/var/lib/secrets/x". gennix shows the file
     variant with every setting that takes a secret as text.
  2. Let a program keep it. Wi-Fi passwords set in GNOME or KDE are kept by
     NetworkManager, readable by root only. User passwords: set them with
     passwd, or use hashedPasswordFile.
  3. Encrypted in the configuration, with sops-nix or agenix. The secret is in
     your git repository encrypted; at boot the machine decrypts it with its
     own key into /run/secrets, readable only by the service that needs it.
     Best when you manage several machines or share the configuration.
     gennix does not set these up yet.

What gennix does about it: every setting that takes a secret as text is
marked, with the safer way for that setting. Any text you type into a setting
needs your confirmation that everyone may read it (turn the question off with:
gennix settings set confirm-readable off). Services that only work with a
plain-text secret are turned off in gennix: you can read about them, but
gennix will not turn them on. If one of those is no longer right, please open
an issue: https://github.com/bramheerink/gennix/issues

Is this being fixed? Not in the store itself. The original request for private
store files (NixOS/nix issue 8, from 2012) was closed in 2026 without being
built, and a proposal for store permissions (RFC 143) is still open. The work
goes the other way: every NixOS module getting a file variant, and services
reading secrets through systemd credentials.

More:
  https://wiki.nixos.org/wiki/Comparison_of_secret_managing_schemes
  https://nix.dev/manual/nix/stable/store/secrets
  https://github.com/Mic92/sops-nix   ·   https://github.com/ryantm/agenix
`
