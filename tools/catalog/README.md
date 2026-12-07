# tools/catalog: the software catalogue overlay

gennix's software store shows NixOS's own package list (fetched by every gennix
from channels.nixos.org) and ranks it with a small overlay that **we** maintain:
per program its kind (app, cli, …), group, a popularity score (0–100) and a
few search keywords. That overlay, `internal/pkgindex/overlay.tsv.gz` (~400 KB),
is embedded in gennix. Nothing else is served by us.

**gennix users never trigger an AI call and need no key.** Labelling happens
only here, run by the maintainer with the maintainer's key. This is a separate
Go module so the Anthropic SDK can never end up in gennix (`TestNoAIInGennix`
guards that).

## Sources (all public)

| Source | Signal |
|---|---|
| channels.nixos.org `packages.json.br` | which programs exist (attribute = the ID), descriptions, homepages |
| Debian popcon `by_inst.gz` | people who use a package regularly (discounted ×0.8: desktop metapackages install many apps by default) |
| Homebrew analytics (formulae + casks, 365 days) | installs on request; counted only when the Homebrew homepage matches the nixpkgs homepage (Homebrew's `helm` is not the synthesizer) |
| Flathub `collection/popular` | installs last month of desktop apps; ignored when Flathub's category contradicts our group (name collisions) |

A program's score is its best percentile among these sources (missing from a
source is not a penalty). Variants (`libreoffice-qt`, `yt-dlp-light`, `ffmpeg_6`)
share a family and show as one entry.

Labels (kind, group, keywords, blurb) are written by **Claude Haiku 5.5**,
50 programs per request, and kept in `data/labels.json`; a refresh only labels
programs that are new or newly popular.

## Refresh (monthly is plenty)

```sh
cd tools/catalog
go run . fetch -channel nixos-26.11   # ~80 MB of public data into data/sources (not in git)
go run . build                        # overlay + data/todo.jsonl (popular programs without a label)
go run . label                        # labels data/todo.jsonl with Haiku (key: ~/.config/gennix/anthropic-key)
go run . build                        # again, now with the new labels
cd ../.. && go test ./internal/pkgindex # TestRanking must pass before committing
```

Commit `internal/pkgindex/overlay.tsv.gz` and `tools/catalog/data/labels.json`.

**Cost.** Labelling all ~8,200 popular programs once cost about $0.47; a
monthly refresh labels a few dozen new ones for well under a cent. Set a
monthly spend limit in the Anthropic console as a safety net.

## Quality

`internal/pkgindex/rank_test.go` (TestRanking) holds the ranking to what blind
judgements taught: Firefox in the top 3 for "web browser", no ffmpeg for
"video player", LibreOffice once and first for "office suite", flagship apps on
a group's first page, exact names first, one entry per program, and a search
under 60 ms per typed letter. Blind evaluation during design: plain text search
23/70, popularity-only 34/70, this ranking 55/70; Haiku labels scored 44/60
against Opus labels 45/60 on unseen queries.
