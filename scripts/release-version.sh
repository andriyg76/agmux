#!/usr/bin/env bash
# release-version.sh KIND [BRANCH]: the next release version and its base, as agterm-win's release-version.ps1 rules them.
#   KIND    major | minor | incremental, or pre: an intermediate build from any branch, <next patch>-pre<N>, as
#           agterm-win's server-release.yml numbers agterm-server's, so it always sorts above the last release
#   BRANCH  main releases any kind; version/v<major>.<minor> maintains a superseded line and releases only its patches.
# VERSION holds the line as major.minor.0 for unreleased builds, so a line's first release is .1; a minor or major
# release rewrites it. Prints shell assignments: version, base (the last release tag, or none), base_line, latest,
# new_line.
set -euo pipefail
kind=${1-} branch=${2:-$(git rev-parse --abbrev-ref HEAD)}
root=$(cd "$(dirname "$0")/.." && pwd)
die() { echo "release-version: $*" >&2; exit 1; }
[[ $kind =~ ^(major|minor|incremental|pre)$ ]] || die "usage: $0 major|minor|incremental|pre [BRANCH]"
stored=$(head -1 "$root/VERSION" | tr -d '[:space:]')
[[ $stored =~ ^([0-9]+)\.([0-9]+)\.0$ ]] || die "VERSION must be <major>.<minor>.0, got '$stored'"

if base=$(git -C "$root" describe --tags --abbrev=0 --match 'v[0-9]*' --exclude 'v*-*' HEAD 2>/dev/null); then
  [[ $base =~ ^v([0-9]+)\.([0-9]+)\.([0-9]+)$ ]] || die "the last release tag $base is not v<major>.<minor>.<patch>"
  major=${BASH_REMATCH[1]} minor=${BASH_REMATCH[2]} patch=${BASH_REMATCH[3]}
else # the first release: VERSION names its line
  base=none
  [[ $stored =~ ^([0-9]+)\.([0-9]+)\.0$ ]]
  major=${BASH_REMATCH[1]} minor=${BASH_REMATCH[2]} patch=0
fi
base_line=$major.$minor

if [[ $kind == pre ]]; then
  next=$major.$minor.$((patch + 1))
  last=$(git -C "$root" tag --list "v$next-pre*" | sed -nE "s/^v${next//./\\.}-pre([0-9]+)$/\1/p" | sort -n | tail -1)
  printf 'version=%s\nbase=%s\nbase_line=%s\nlatest=false\nnew_line=false\n' "$next-pre$((${last:-0} + 1))" "$base" "$base_line"
  exit 0
fi

maintenance=false
if [[ $branch =~ ^version/v([0-9]+\.[0-9]+)$ ]]; then
  maintenance=true
  [[ ${BASH_REMATCH[1]} == "$base_line" ]] || die "$branch maintains ${BASH_REMATCH[1]}, but its last release is $base"
  [[ $kind == incremental ]] || die "$branch releases only incremental; $kind runs from main"
elif [[ $branch != main ]]; then
  die "releases run from main or version/v<major>.<minor>, not $branch"
fi
[[ $stored == "$base_line.0" ]] || die "VERSION is $stored, but the last release $base is on the $base_line line"
# once a line has its maintenance branch, its patches come from there
if ! $maintenance && [[ $kind == incremental ]] && git -C "$root" ls-remote --exit-code --heads origin "version/v$base_line" >/dev/null 2>&1; then
  die "version/v$base_line maintains $base_line; release its patch from there, or a minor or major from main"
fi

case $kind in
  major) next=$((major + 1)).0.1 ;;
  minor) next=$major.$((minor + 1)).1 ;;
  incremental) next=$major.$minor.$((patch + 1)) ;;
esac
[[ -z $(git -C "$root" tag --list "v$next") ]] || die "v$next is already tagged"
latest=true; $maintenance && latest=false
new_line=false; [[ $kind != incremental ]] && new_line=true
printf 'version=%s\nbase=%s\nbase_line=%s\nlatest=%s\nnew_line=%s\n' "$next" "$base" "$base_line" "$latest" "$new_line"
