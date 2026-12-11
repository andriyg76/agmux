#!/usr/bin/env bash
# package.sh OS ARCH VERSION BINARY OUTDIR: one release archive, laid out as agterm-server's (agterm-win's
# scripts/server-package.sh): the binary, LICENSE and licenses/<component>/ at the archive's root.
#   OS    linux | macos | windows       ARCH  amd64 | arm64
#   -> OUTDIR/agmux-VERSION-OS-x86_64|aarch64.tar.gz (.zip for windows) and its .sha256
set -euo pipefail
[[ $# -eq 5 ]] || { sed -n 2,5p "$0" >&2; exit 2; }
os=$1 arch=$2 version=$3 bin=$4 out=$5
root=$(cd "$(dirname "$0")/.." && pwd)
case $arch in amd64) asset=x86_64 ;; arm64) asset=aarch64 ;; *) echo "package.sh: arch $arch" >&2; exit 2 ;; esac
case $os in
  linux | macos) deps=$root/deps/ghostty-vt exe=agmux ext=tar.gz ;;
  windows) deps=$root/deps/ghostty-vt-windows-$arch exe=agmux.exe ext=zip ;;
  *) echo "package.sh: os $os" >&2; exit 2 ;;
esac
[[ -f $bin ]] || { echo "package.sh: no binary $bin" >&2; exit 1; }
[[ -f $deps/LICENSE ]] || { echo "package.sh: no libghostty-vt LICENSE in $deps; run scripts/fetch-ghostty-vt.sh" >&2; exit 1; }

stage=$(mktemp -d "${TMPDIR:-/tmp}/agmux-stage.XXXXXX")
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/licenses/libghostty-vt" "$out" && chmod 755 "$stage"
out=$(cd "$out" && pwd)
cp "$bin" "$stage/$exe" && chmod 755 "$stage/$exe"
cp "$root/LICENSE" "$root/README.md" "$stage/"
cp "$deps/LICENSE" "$stage/licenses/libghostty-vt/"
name=agmux-$version-$os-$asset.$ext
rm -f "$out/$name"
if [[ $ext == zip ]]; then
  (cd "$stage" && zip -qrX "$out/$name" .)
elif tar --version 2>/dev/null | grep -q bsdtar; then
  COPYFILE_DISABLE=1 tar --no-xattrs --no-mac-metadata -C "$stage" -czf "$out/$name" .
else
  tar --owner=0 --group=0 -C "$stage" -czf "$out/$name" .
fi
(cd "$out" && { command -v sha256sum >/dev/null && sha256sum "$name" || shasum -a 256 "$name"; } > "$name.sha256")
cat "$out/$name.sha256"
