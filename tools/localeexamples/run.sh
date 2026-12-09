#!/usr/bin/env bash
# Regenerates internal/optindex/choices/locale-examples.tsv (see gen.py).
set -euo pipefail
cd "$(dirname "$0")/../.."
archive=$(nix-build '<nixpkgs>' -A glibcLocales --no-out-link)/lib/locale/locale-archive
nix-shell -p python3 glibc.bin --run \
  "LOCALE_ARCHIVE=$archive python3 -I tools/localeexamples/gen.py internal/optindex/choices/locales.txt internal/optindex/choices/locale-examples.tsv"
