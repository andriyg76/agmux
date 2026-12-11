#!/usr/bin/env bash
# release-notes.sh VERSION [--check]: the GitHub release notes for agmux VERSION, written for users before the release
# runs: docs/release-notes/v<VERSION>.md verbatim, or else docs/release-notes/next.md under a title line (the release
# workflow then files it as v<VERSION>.md). --check fails, before anything is built, when there are none.
set -euo pipefail
version=${1-} root=$(cd "$(dirname "$0")/.." && pwd)
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "usage: $0 <major>.<minor>.<patch> [--check]" >&2; exit 2; }
named=$root/docs/release-notes/v$version.md next=$root/docs/release-notes/next.md
if [[ -s $named ]]; then src=$named
elif [[ -s $next ]]; then src=$next
else echo "no release notes for $version: commit docs/release-notes/next.md (or v$version.md) before releasing" >&2; exit 1
fi
[[ ${2-} == --check ]] && exit 0
[[ $src == "$next" ]] && printf 'agmux %s\n\n' "$version"
cat "$src"
