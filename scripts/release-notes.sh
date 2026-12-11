#!/usr/bin/env bash
# release-notes.sh: the release notes, kept in docs/release-notes/next.md between releases.
#   release-notes.sh --draft          start next.md from the commits since the last release, for editing; an existing
#                                     next.md is left alone
#   release-notes.sh --check          fail unless next.md has notes (the release checks before it builds anything)
#   release-notes.sh VERSION          print the GitHub release notes for VERSION: next.md under a title line
#   release-notes.sh --file VERSION   add next.md to CHANGELOG.md, the release history (newest first), and delete it
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
next=$root/docs/release-notes/next.md history=$root/CHANGELOG.md
die() { echo "release-notes: $*" >&2; exit 1; }
version_ok() { [[ ${1-} =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "VERSION must be <major>.<minor>.<patch>, got '${1-}'"; }
has_notes() { [[ -f $next ]] && grep -q '[^[:space:]]' "$next"; }

case ${1-} in
  --draft)
    if has_notes; then echo "$next exists; edit it"; exit 0; fi
    base=$(git -C "$root" describe --tags --abbrev=0 --match 'v[0-9]*' --exclude 'v*-*' HEAD 2>/dev/null || true)
    mkdir -p "${next%/*}"
    {
      echo "<!-- Notes for the next release, for users; edit, then commit. Drafted from the commits since ${base:-the start}. -->"
      echo
      git -C "$root" log --no-merges --format='- %s' ${base:+"$base"..}HEAD | grep -v -E '^- (VERSION |File the release notes)'
    } > "$next"
    echo "drafted $next"
    ;;
  --check)
    has_notes || die "no release notes: write docs/release-notes/next.md (scripts/release-notes.sh --draft starts one) and commit it"
    ;;
  --file)
    version_ok "${2-}"
    has_notes || die "no docs/release-notes/next.md to file"
    entry=$(printf '## %s (%s)\n\n%s\n' "$2" "$(date -u +%Y-%m-%d)" "$(sed '/^<!--.*-->$/d' "$next" | sed '/./,$!d')")
    if [[ -f $history ]]; then
      { head -1 "$history"; echo; echo "$entry"; tail -n +2 "$history"; } > "$history.new"
    else
      printf '# agmux release history\n\n%s\n' "$entry" > "$history.new"
    fi
    mv "$history.new" "$history"
    rm "$next"
    ;;
  *)
    version_ok "${1-}"
    has_notes || die "no docs/release-notes/next.md for $1"
    printf 'agmux %s\n\n' "$1"
    sed '/^<!--.*-->$/d' "$next" | sed '/./,$!d'
    ;;
esac
