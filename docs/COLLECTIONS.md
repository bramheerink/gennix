# Collections: design (agreed 2026-12-10)

A **collection** is a named set of software and settings, such as "media
server" or "developer", that you can put on a machine in one go. This document
fixes the design. It is short on purpose: collections must stay simple. A
change to these rules is a design decision, not a code change.

## The rule: a collection is a helper that copies

Applying a collection **copies** its software and settings into the machine's
own `configuration.nix`, once. After that, the machine owns them.

- A machine does **not** import a collection. There is no link.
- Changing a machine changes only that machine. gennix never edits a
  collection because you changed a machine.
- Changing a collection changes only the collection. Machines that got it
  earlier do not change and are not told.
- Applying a collection twice is harmless: what the machine already has is
  skipped.
- A collection only reaches a machine when you apply it to that machine.
  There is no fleet-wide or automatic apply.

**Why:** a link would make every edit ask "this machine or all of them?", and a
change to a collection could reach machines you were not looking at. A copy is
predictable: what you see in a machine's configuration is all there is.

## Where collections live

`~/nixos/collections/<name>.nix`, in the same git repository as the
configurations, so every change to a collection is a version in the history.

A collection is a plain, readable NixOS module that works without gennix:

```nix
# Media server
# Jellyfin with its ports open, and tools to manage media files.
{ pkgs, ... }:
{
  services.jellyfin.enable = true;
  services.jellyfin.openFirewall = true;
  environment.systemPackages = with pkgs; [ ffmpeg mediainfo ];
}
```

- The first comment line is the name shown in gennix; the following comment
  lines are the description.
- The file name (`mediaserver`) is the id: lowercase letters, digits and `-`.

## What a collection may hold

Only what can be copied faithfully to another machine:

- settings with a fixed value: on/off, a number, text, or a list of those;
- packages in `environment.systemPackages`.

gennix refuses to save, and skips when applying (saying which and why):

- **code**: values that compute something (`mkIf`, variables, `let`, functions,
  `imports`); these mean something different on another machine;
- **file paths** (`./foo`): the file is not on the other machine;
- **machine-specific settings**: hardware, boot loader, disks
  (`fileSystems`, `swapDevices`, `boot.*`, `hardware.*`), `networking.hostName`,
  `networking.hostId` and `system.stateVersion`;
- **secrets**: options that hold a secret as text, and services that are
  blocked in gennix. A collection is a file you may share.

## Saving a collection

From a machine: pick the software and settings to keep, give a name and a
description. gennix writes a new file; it never overwrites an existing
collection without asking. Every save is one version.

## Applying a collection

On the selected machine, gennix compares each item with the configuration:

| The machine…                     | gennix                                   |
|----------------------------------|------------------------------------------|
| does not have it                 | adds it                                  |
| has some of its software         | adds the rest (lists are joined, never replaced) |
| has the same value               | skips it ("already like this")           |
| has a different value            | **asks**: keep yours (the default) or take the collection's |
| has it as code (computed)        | keeps yours and says so                  |

Then the chosen items go through the normal route for changes, as one batch:
every check that applies to a change made by hand (blocked services, readable
text, Advanced settings), verified by NixOS as a whole, recorded as **one
version** ("Applied collection Media server: …"), which can be undone from the
history. Nothing changes on the machine until you apply the configuration to
it (A). The preview is never skipped, and it is exact: NixOS evaluates the
whole configuration, it is not a simulation.

When two collections set the same option, the second apply asks like any
other difference. Nothing wins silently.

## Provenance: the history remembers, the files do not

The version of an apply records, as trailer lines in its message:

```
Collection: mediaserver
Collection-Version: <git id of the collection when applied>
Collection-Item: services.jellyfin.enable = true
Collection-Item: software: ffmpeg mediainfo
```

The items are what was actually written (after your answers), not the whole
collection. gennix writes **no comments** into `configuration.nix` about where
a line came from: comments go stale after the next edit and then lie. The
history answers "which collection set this?".

A collection's id (its file name) never changes once it exists: provenance
points at it. A renamed collection is a new collection.

## Comparing (later)

"Compare with collection" is read-only and per item: the same, you changed
it, or the collection changed since it was applied (compared with the
recorded version). Bringing a machine up to date is a normal apply with the
normal questions. Never automatic, never for all machines at once.

## Removing (later, defined now)

"Remove what Media server added" removes only the items that still have the
value the apply wrote, and asks about the rest. It says plainly what stays:
NixOS removes the software, services, firewall rules and generated files,
but **not data** (`/var/lib/jellyfin`, databases, home directories) and not
users' files. Undoing the apply's version is only offered while no later
version sits on top of it.

## Sharing

A collection from someone else is code you did not write. It comes in through
the same not-reviewed route as an adopted configuration (later).

## Not part of this design (on purpose)

These are hard rules. Each one is where comparable tools became complicated:

- **No linked or imported collections**, and no updates that spread to
  machines. Puppet, Ansible and Salt link roles to machines; removing a role
  then leaves its software behind, and a change reaches machines nobody was
  looking at. Windows Group Policy leaves settings behind ("tattooing").
- **No collections inside collections**, and no `enable` options. Puppet's
  roles-and-profiles layers and devos/digga's "suites" exist to manage
  overrides; digga deprecated its suites.
- **No placeholders or per-machine variables.** A collection is plain values.
- **No automatic merging** with conflict markers in your files (copier's
  `.rej` files): a difference is always a question.

Adding any of these needs a new design decision first.

## Why (research, 2026-12-10)

Copying with recorded provenance is how copier works (`.copier-answers.yml`
plus a 3-way update on request). Versions that never change under a machine
come from Chef Policyfiles and Katello content views (a new version reaches a
machine only when promoted). Showing drift instead of enforcing it silently
comes from Landscape, Fleet and `chezmoi diff`; Rudder's "audit before
enforce" is the preview. Exact removal by tracked membership comes from dnf5
groups. NixOS itself already removes what is no longer declared, which the
config-management tools above cannot.
