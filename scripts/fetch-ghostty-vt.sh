#!/usr/bin/env bash
# Stages libghostty-vt into deps/ghostty-vt/{include,lib} for `go build -tags ghosttyvt`.
# Linux has no prebuilt release, so it is built offline from the release's source and deps tarballs with Zig
# from PyPI's ziglang package. macOS: the release's xcframework; Windows: its windows-gnu zip (not scripted here).
set -euo pipefail

version=1.0.1
zig_version=0.17.1
base="https://release.files.ghostty.org/libghostty-vt/$version"
root="$(cd "$(dirname "$0")/.." && pwd)"
target="$root/deps/ghostty-vt"
stamp="$target/.version"
want="$version $(uname -s) $(uname -m)"

if [[ -f "$stamp" && "$(cat "$stamp")" == "$want" && -f "$target/lib/libghostty-vt.a" ]]; then
	exit 0
fi
[[ "$(uname -s)" == Linux ]] || { echo "fetch-ghostty-vt.sh: only Linux is scripted" >&2; exit 1; }

work="$root/build/ghostty-vt-$version"
rm -rf "$work"
mkdir -p "$work"
cd "$work"
for f in SHA256SUMS "libghostty-vt-$version.tar.gz" "libghostty-vt-$version-deps.tar.gz"; do
	curl -fsSLO "$base/$f"
done
grep -E " libghostty-vt-$version(-deps)?\.tar\.gz\$" SHA256SUMS | sha256sum -c -
tar -xzf "libghostty-vt-$version.tar.gz"
tar -xzf "libghostty-vt-$version-deps.tar.gz"

python3 -m venv zig
zig/bin/pip -q install "ziglang==$zig_version"
# an empty cache: with Zig 0.17 a cache holding a package archive can crash the build (PACKAGING-LIBGHOSTTY.md)
(cd "libghostty-vt-$version" && DESTDIR="$work/pkg" ZIG_GLOBAL_CACHE_DIR="$work/cache" \
	../zig/bin/python -m ziglang build --prefix /usr --system "../libghostty-vt-$version-deps" \
	-Doptimize=ReleaseFast -Dcpu=baseline)

rm -rf "$target"
mkdir -p "$target/lib"
cp -R "$work/pkg/usr/include" "$target/include"
cp "$work/pkg/usr/lib/libghostty-vt.a" "$target/lib/"
cp "libghostty-vt-$version/LICENSE" "$target/LICENSE"
echo "$want" > "$stamp"
rm -rf "$work"
echo "libghostty-vt $version staged in $target"
