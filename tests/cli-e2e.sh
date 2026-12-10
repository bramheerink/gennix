#!/usr/bin/env bash
# End-to-end test of gennix itself (no root, nothing on the system changes):
# drives the real CLI and MCP server through editing, verification, versions,
# own edits, adoption of an untrusted configuration, Advanced settings and the
# deploy checks, in a throwaway store. Every step asserts what gennix did.
#
# Run: tests/cli-e2e.sh [path/to/gennix]   (inside nix-shell, or with a built gennix)
set -uo pipefail
G=$(readlink -f "${1:-./gennix}")
if [ -z "${1:-}" ] && [ -n "$(find . \( -path ./vendor -o -path ./docs -o -path ./tests -o -path ./.git \) -prune -o \( -name "*.go" -o -name "*.md" -o -name "*.theme" -o -name "*.nix" -o -name "*.txt" -o -name "*.tsv" \) -newer "$G" -print -quit)" ]; then
  echo "./gennix is older than the source: rebuild it first (go build -o gennix .)" >&2; exit 2
fi
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
export GENNIX_HOME=$T/store
export XDG_CONFIG_HOME=$T/config # gennix settings: the defaults
fails=0 n=0

ok()   { n=$((n+1)); echo "  ✓ $1"; }
bad()  { n=$((n+1)); fails=$((fails+1)); echo "  ✗ $1"; echo "$2" | sed 's/^/      | /' | tail -15; }
# expect <description> <0|1 expected success> <regex the output must match> -- command…
expect() {
  local what=$1 want=$2 re=$3; shift 4
  local out rc
  out=$("$@" 2>&1); rc=$?
  if { [ "$want" = 0 ] && [ $rc -ne 0 ]; } || { [ "$want" = 1 ] && [ $rc -eq 0 ]; }; then
    bad "$what (exit $rc)" "$out"; return
  fi
  if [ -n "$re" ] && ! grep -Eq -- "$re" <<<"$out"; then
    bad "$what (output does not match /$re/)" "$out"; return
  fi
  ok "$what"
}
versions() { "$G" -c "$1" history 2>/dev/null | grep -c '^ *[0-9a-f]\{8\}'; }
check() { if eval "$2"; then ok "$1"; else bad "$1" "($2)"; fi; }

echo "== a configuration from a shared source (symlinked main file, a private key)"
src=$T/shared && mkdir -p $src/real
cat > $src/real/configuration.nix <<'EOF'
{ pkgs, ... }:
{
  boot.loader.systemd-boot.enable = true;
  networking.hostName = "theirs";
  time.timeZone = "UTC";
  environment.systemPackages = with pkgs; [ git ];
  system.stateVersion = "26.11";
}
EOF
ln -s real/configuration.nix $src/configuration.nix
echo "aGVsbG8gd29ybGQgdGhpcyBpcyBhIHdpcmVndWFyZCBrZXk=" > $src/wg-private.key
expect "adopt copies it without running its code" 0 "has NOT been run" -- bash -c "echo no | '$G' adopt '$src' shared"
c=$GENNIX_HOME/shared
check "the symlinked main file became a real file" "[ -f $c/configuration.nix ] && [ ! -L $c/configuration.nix ]"
check "the private key is kept out of the history" "grep -q '/wg-private.key' $c/.gitignore && ! git -C $GENNIX_HOME ls-files | grep -q wg-private.key"
check "the key file is private (600)" "[ \"\$(stat -c %a $c/wg-private.key)\" = 600 ]"
expect "the config is listed" 0 "shared" -- "$G" configs
expect "an unreviewed config is never evaluated (verify)" 1 "not been reviewed" -- "$G" -c shared verify
expect "… nor changed" 1 "not been reviewed" -- "$G" -c shared set time.timeZone Europe/Amsterdam
expect "trust asks, and a no keeps it untrusted" 0 "Not allowed yet" -- bash -c "echo no | '$G' -c shared trust"
expect "a copy of an unreviewed configuration is created" 0 "Created" -- "$G" new copy1 --from shared
expect "… and is just as unreviewed" 1 "not been reviewed" -- "$G" -c copy1 verify
esc=$T/escape && mkdir -p $esc/cfg $esc/outside && echo secret > $esc/outside/notes.txt
cp $src/real/configuration.nix $esc/cfg/ && ln -s ../outside $esc/cfg/linked
expect "adopt refuses a link that leads out of the configuration" 1 "outside the configuration" -- bash -c "echo no | '$G' adopt '$esc/cfg' escape"
check "… and copied nothing from outside" "! grep -rqs secret $GENNIX_HOME/escape"
expect "trust with yes checks it" 0 "Checking it|evaluates|allowed" -- bash -c "echo yes | '$G' -c shared trust"
# make it evaluate on this machine (adopt replaced the hardware with this machine's)
expect "after trust it can be verified" 0 "" -- "$G" -c shared verify

echo "== editing"
v0=$(versions shared)
expect "a good change is verified and saved" 0 "verified" -- "$G" -c shared set time.timeZone Europe/Amsterdam
check "… as exactly one new version" "[ $(versions shared) = $((v0+1)) ]"
expect "a value of the wrong type is refused" 1 "" -- "$G" -c shared set networking.hostName 42
expect "a time zone with a space is refused with an example" 1 "America/New_York" -- "$G" -c shared set time.timeZone "New York"
expect "an unknown option gets a suggestion" 1 "did you mean" -- "$G" -c shared set networking.hostNme x
check "refused changes leave no version" "[ $(versions shared) = $((v0+1)) ]"
expect "a dry run writes nothing" 0 "nothing is written|dry run" -- "$G" -c shared -n set time.timeZone UTC
check "… really nothing" "grep -q Europe/Amsterdam $c/configuration.nix"
expect "an option name is data, not code" 0 '\\\$\{toString 42\}' -- "$G" -c shared -n -advanced set 'environment.etc."${toString 42}".text' hi
expect "a setting below an attribute set the catalogue does not describe is checked by NixOS" 0 "verified" -- "$G" -c shared set programs.dconf.profiles.user.databases '[{"settings":{"org/gnome/login-screen":{"enable-smartcard-authentication":false}}}]'
expect "… and a wrong type there is still refused" 1 "true or false" -- "$G" -c shared set programs.dconf.profiles.user.enableUserDb '"ja"' -confirm-readable
expect "… but a typo is not accepted" 1 "not a known" -- "$G" -c shared set programs.dconf.profilez.user.databases '[]'

echo "== Advanced and security settings"
expect "turning the firewall off needs --advanced" 1 "exposes every listening service" -- "$G" -c shared set networking.firewall.enable false
expect "a plain-text password needs --advanced and says why" 1 "readable by every user" -- "$G" -c shared set users.users.alice.password secret
expect "SSH keys need --advanced" 1 "can log in" -- "$G" -c shared set 'users.users.alice.openssh.authorizedKeys.keys' '["ssh-ed25519 AAAA x"]'
expect "the boot loader needs --advanced" 1 "Advanced" -- "$G" -c shared set boot.loader.timeout 3
expect "a root build hook below nix.settings needs --advanced" 1 "Advanced" -- "$G" -c shared -n set nix.settings.post-build-hook /tmp/x
expect "an SSH key command below openssh.settings needs --advanced" 1 "Advanced" -- "$G" -c shared -n set services.openssh.settings.AuthorizedKeysCommand /x
expect "adding someone to wheel needs --advanced" 1 "root rights" -- "$G" -c shared -n set users.users.alice.extraGroups '["video","wheel"]'
expect "a harmless group does not" 0 "dry run" -- "$G" -c shared -n set users.users.alice.extraGroups '["video"]'
expect "a service that needs a plain-text secret is turned off, even with --advanced" 1 "turned off in gennix for security" -- "$G" -c shared -advanced set services.icecast.enable true
expect "… but turning it off is fine" 0 "dry run" -- "$G" -c shared -n set services.icecast.enable false
expect "help secrets explains why" 0 "readable by everyone" -- "$G" help secrets

echo "== typed text is readable by everyone: confirmed or refused"
expect "without a terminal it needs -confirm-readable" 1 "readable by every user.*confirm-readable" -- "$G" -c shared set services.getty.helpLine Hello </dev/null
check "… and writes nothing" "! grep -q helpLine $c/configuration.nix"
expect "a wrong value is refused before the question" 1 "must match the pattern" -- "$G" -c shared set networking.hostName 'bad name!' </dev/null
expect "with -confirm-readable it is written" 0 "verified" -- "$G" -c shared set services.getty.helpLine Hello -confirm-readable
expect "a choice from a list needs no confirmation" 0 "verified" -- "$G" -c shared set time.timeZone Europe/Berlin </dev/null
expect "the question can be turned off" 0 "confirm-readable +off" -- "$G" settings set confirm-readable off
expect "… and then text is written without it" 0 "verified" -- "$G" -c shared set services.getty.helpLine "Hello again" </dev/null
"$G" settings set confirm-readable on >/dev/null

echo "== your own edits"
sed -i 's/networking.hostName = .*/networking.hostName = "handmade";/' $c/configuration.nix
expect "gennix refuses to mix its change with unsaved edits" 1 "not saved as a version" -- "$G" -c shared set time.timeZone UTC
expect "undo is refused too" 1 "not saved as a version" -- "$G" -c shared undo
expect "save checks and records them" 0 "saved as version" -- "$G" -c shared save "my host name"
check "… with the name" "grep -q handmade $c/configuration.nix && '$G' -c shared history 2>&1 | grep -q 'my host name'"
echo 'this is { broken' >> $c/configuration.nix
expect "save refuses broken edits" 1 "does not work|not saved" -- "$G" -c shared save "oops"
expect "discard asks first" 1 "not confirmed" -- bash -c "echo no | '$G' -c shared discard"
expect "discard with yes restores the saved files" 0 "back to the saved version" -- bash -c "echo yes | '$G' -c shared discard"
check "… and the file is good again" "! grep -q broken $c/configuration.nix"
echo "{ }" > $c/stray.nix && git -C $GENNIX_HOME add shared/stray.nix && rm $c/stray.nix
expect "a file an interrupted change staged and removed blocks changes" 1 "not saved as a version" -- "$G" -c shared set time.timeZone UTC
expect "… and discard clears it" 0 "" -- bash -c "echo yes | '$G' -c shared discard"
expect "… after which changes work again" 0 "" -- "$G" -c shared -n set time.timeZone UTC
touch $c/notes.txt
expect "discard leaves new files alone and says so" 0 "notes.txt" -- bash -c "echo yes | '$G' -c shared discard"
rm $c/notes.txt

echo "== packages (also without network: NixOS is the check)"
expect "a package is added and verified" 0 "verified" -- "$G" -c shared pkg add hello
check "… into the file" "grep -q hello $c/configuration.nix"
expect "a package that does not exist is refused" 1 "no package|not in the package|hellox|does not exist" -- "$G" -c shared pkg add hellox
check "… and leaves nothing behind" "! grep -q hellox $c/configuration.nix && [ -z \"\$(git -C $GENNIX_HOME status --porcelain)\" ]"
expect "a package is removed" 0 "verified" -- "$G" -c shared pkg rm hello

echo "== versions"
expect "undo goes back one version" 0 "Undone" -- "$G" -c shared undo
first=$(git -C $GENNIX_HOME rev-list --max-parents=0 HEAD | cut -c1-8)
expect "restore refuses the store's first commit (it would wipe the config)" 1 "not in the history|does not contain" -- "$G" -c shared restore $first
expect "new copies another configuration" 0 "Created" -- "$G" new other --from shared
other=$(git -C $GENNIX_HOME log --format=%h -1 -- other)
expect "restore refuses a version of another configuration" 1 "not in the history" -- "$G" -c shared restore $other
own=$("$G" -c shared history 2>&1 | grep -o '^ *[0-9a-f]\{8\}' | sed -n 2p | tr -d ' ')
expect "restore of an own version works" 0 "Restored" -- "$G" -c shared restore $own
oldest=$("$G" -c shared history 2>&1 | grep -o '^ *[0-9a-f]\{8\}' | tail -1 | tr -d ' ')
expect "undo stops at the first version" 1 "nothing before it|nothing to undo" -- bash -c "for i in {1..20}; do '$G' -c shared undo >/dev/null 2>&1 || break; done; '$G' -c shared undo"
check "the config still exists after all that" "'$G' configs 2>&1 | grep -q shared"

echo "== does the running system match? (read-only)"
st=$("$G" -c shared status --json 2>&1)
check "status names a state and the running system" "grep -Eq '\"state\": \"(current|restart|test|next-boot|built|behind|other|unknown)\"' <<<\"\$st\" && grep -q '\"running\"' <<<\"\$st\""
check "… a configuration that does not run here is not up to date" "! grep -q '\"state\": \"current\"' <<<\"\$st\""
check "… and checking wrote nothing" "[ -z \"\$(git -C $GENNIX_HOME status --porcelain)\" ]"

echo "== the agent (MCP)"
"$G" use shared >/dev/null 2>&1
# mcp sends requests to the MCP server and keeps its input open until every
# request has its answer (at most 5 minutes: a slow machine is not a failure)
mcp() {
  local got; got=$(mktemp)
  { printf '%s\n' '{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}' \
                  '{"jsonrpc":"2.0","method":"notifications/initialized"}' "$@"
    for _ in $(seq 300); do
      [ "$(grep -c '^{"jsonrpc":"2.0","id":' "$got")" -gt "$#" ] && break # answers, not notifications
      sleep 1
    done; } | "$G" mcp 2>/dev/null > "$got"
  cat "$got"; rm -f "$got"
}
out=$(mcp \
  '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"set_option","arguments":{"name":"time.timeZone","value":"Asia/Tokyo","dry_run":true}}}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"set_option","arguments":{"name":"boot.loader.timeout","value":7,"advanced":true,"dry_run":true}}}' \
  '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"set_option","arguments":{"name":"boot.loader.timeout","value":8}}}' \
  '{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"select_config","arguments":{"name":"other"}}}' \
  '{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"set_option","arguments":{"name":"services.openssh.enable","value":true}}}' \
  '{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"set_option","arguments":{"name":"networking.firewall.allowedTCPPorts","value":[22]}}}' \
  '{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"adopt_config","arguments":{"source":"'$src'","name":"agentadopt"}}}')
check "concurrent dry runs write nothing" "! grep -q Asia/Tokyo $c/configuration.nix && ! grep -q 'timeout = 7' $c/configuration.nix"
r3=$(grep '"id":3' <<<"$out"); r5=$(grep '"id":5' <<<"$out")
r2=$(grep '"id":2' <<<"$out")
check "an agent cannot make an Advanced change, even when it asks for it" "! grep -q 'timeout = 7' $c/configuration.nix && grep -Eq '\"isError\":true|\"error\":' <<<\"\$r2\""
check "… and is told to ask the user" "! grep -q 'timeout = 8' $c/configuration.nix && grep -q 'An agent cannot make Advanced changes' <<<\"\$r3\""
r6=$(grep '"id":6' <<<"$out"); r7=$(grep '"id":7' <<<"$out")
check "an agent cannot open the machine to the network (SSH, firewall ports)" "grep -q 'an agent cannot change this on its own' <<<\"\$r6\" && grep -q 'an agent cannot change this on its own' <<<\"\$r7\""
expect "the running system's own configuration is never changed" 1 "never changed" -- "$G" -c system set time.timeZone Europe/Amsterdam
expect "the running system's own configuration is never upgraded" 1 "never changed" -- "$G" -c system upgrade --check
check "the agent's selection does not change the user's" "'$G' configs 2>&1 | grep -q '▸ shared'"
check "an agent's adoption is not evaluated" "grep -q 'NOT been run' <<<\"\$r5\" && { '$G' -c agentadopt verify 2>&1 || true; } | grep -q 'not been reviewed'"
check "… nor by the rebuild check" "'$G' -c agentadopt status --json 2>&1 | grep -q '\"state\": \"unknown\"'"
tools=$(mcp '{"jsonrpc":"2.0","id":9,"method":"tools/list"}')
names=$(grep -o '"name":"[a-z_]*"' <<<"$tools" | cut -d'"' -f4 | sort -u)
check "the agent has tools, but none to trust or deploy" "grep -qx set_option <<<\"\$names\" && ! grep -Eqx 'trust|apply|deploy|rollback' <<<\"\$names\""

echo "== collections (copied, never linked)"
o=$GENNIX_HOME/other
mkdir -p $GENNIX_HOME/collections
cat > $GENNIX_HOME/collections/office.nix <<'NIX'
# Office
# What every desk has.
{ pkgs, ... }:
{
  services.printing.enable = true;
  time.timeZone = "Asia/Tokyo";
  networking.firewall.allowedTCPPorts = [ 631 ];
  networking.hostName = "desk";
  environment.systemPackages = with pkgs; [ hello cowsay ];
}
NIX
"$G" -c other set time.timeZone Europe/Amsterdam --confirm-readable >/dev/null 2>&1
expect "a collection is listed" 0 "Office" -- "$G" collection list
expect "machine-specific settings are never copied" 0 "networking.hostName: not copied" -- "$G" collection show office
expect "applying keeps a different value of yours, and says how to take it" 0 "yours is kept: \"Europe/Amsterdam\"" -- "$G" -c other collection apply office
check "… it wrote the rest (software it already had is skipped), not the host name" "grep -q 'services.printing.enable = true' $o/configuration.nix && grep -q cowsay $o/configuration.nix && ! grep -q '\"desk\"' $o/configuration.nix && grep -q Europe/Amsterdam $o/configuration.nix"
check "… as one version that records where it came from" "git -C $GENNIX_HOME log -1 --format=%B | grep -q '^Collection: office' && git -C $GENNIX_HOME log -1 --format=%B | grep -q '^Collection-Item: software: cowsay'"
expect "applying it again changes nothing" 0 "Nothing to do" -- "$G" -c other collection apply office
expect "-take takes the collection's value" 0 "verified" -- "$G" -c other collection apply office -take time.timeZone --confirm-readable
check "… and the configuration now has it" "grep -q Asia/Tokyo $o/configuration.nix"
check "the configuration has no link to the collection" "! grep -q collections $o/configuration.nix"
expect "undo takes the whole apply back" 0 "" -- "$G" -c other undo
check "… and the undo does not repeat the provenance" "! git -C $GENNIX_HOME log -1 --format=%B | grep -q '^Collection'"
expect "save makes a collection from a configuration" 0 "Saved collection" -- "$G" -c other collection save desk -title Desk services.printing.enable pkg:hello
check "… a readable file, recorded as a version" "grep -q '^# Desk' $GENNIX_HOME/collections/desk.nix && git -C $GENNIX_HOME log -1 --format=%s | grep -q '\[collections\] Saved collection Desk'"
expect "save never overwrites a collection by itself" 1 "already exists" -- "$G" -c other collection save desk services.printing.enable
expect "a machine-specific setting cannot go into a collection" 1 "belongs to one machine" -- "$G" -c other collection save hw networking.hostName
expect "a configuration cannot be named collections" 1 "taken" -- "$G" new collections --from other

echo "== another machine (no network needed)"
expect "a target is root on another machine" 1 "as root" -- "$G" -c other target aph@nuc
expect "a target cannot smuggle ssh options" 1 "not a machine to deploy to" -- "$G" -c other target "root@-oProxyCommand=touch"
expect "an unknown machine is refused before it is recorded" 1 "cannot find the machine|cannot reach" -- "$G" -c other target root@gennix-test.invalid
expect "the configuration stays on this machine" 0 "deployed to this machine" -- "$G" -c other target
# a target that was set while the machine was reachable, and is not now
sed -i 's|^    "other": {$|    "other": {\n      "target": "root@gennix-test.invalid",|' $GENNIX_HOME/.gennix.json
expect "rollback goes to the target's generations" 1 "cannot find the machine|cannot reach" -- "$G" -c other rollback --dry
expect "update reads the target first" 1 "Nothing on gennix-test.invalid was changed" -- "$G" -c other update --check
"$G" -c other target local >/dev/null 2>&1
out=$(mcp '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"adopt_config","arguments":{"source":"root@nuc:/etc/nixos","name":"x"}}}')
if grep -q 'agent cannot take over' <<<"$out"; then ok "an agent cannot adopt another machine over SSH"; else bad "an agent cannot adopt another machine over SSH" "$out"; fi

echo "== deploy checks (dry, no root)"
echo "# a hand edit" >> $c/configuration.nix
expect "apply refuses unsaved edits" 1 "not saved as a version" -- "$G" -c shared apply --dry
"$G" -c shared discard <<<yes >/dev/null 2>&1
expect "rollback --dry lists this machine's generations" 0 "generation|Generation" -- "$G" rollback --dry

echo
if [ $fails -eq 0 ]; then echo "all $n checks passed"; else echo "$fails of $n checks FAILED"; exit 1; fi
