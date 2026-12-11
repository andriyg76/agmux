#!/usr/bin/env bash
# Stages libghostty-vt into deps/ghostty-vt/{include,lib} for `go build -tags ghosttyvt`.
# Linux has no prebuilt release, so it is built offline from the release's source and deps tarballs with Zig
# from PyPI's ziglang package. macOS stages the release's xcframework, whose macOS slice is universal.
#   fetch-ghostty-vt.sh --windows amd64|arm64
# stages the release's windows-gnu zip into deps/ghostty-vt-windows-<arch>, for a cross build with `zig cc`.
set -euo pipefail

version=1.0.1
zig_version=0.17.1
base="https://release.files.ghostty.org/libghostty-vt/$version"
root="$(cd "$(dirname "$0")/.." && pwd)"

if [[ ${1-} == --windows ]]; then
	case ${2-} in amd64) zarch=x86_64 ;; arm64) zarch=aarch64 ;; *) echo "usage: $0 --windows amd64|arm64" >&2; exit 2 ;; esac
	target="$root/deps/ghostty-vt-windows-$2"
	[[ -f "$target/.version" && "$(cat "$target/.version")" == "$version" ]] && exit 0
	zip="ghostty-vt-$version-$zarch-windows-gnu.zip"
	work="$root/build/ghostty-vt-$version-windows-$2"
	rm -rf "$work" "$target"
	mkdir -p "$work" "$target/lib"
	cd "$work"
	curl -fsSLO "$base/SHA256SUMS"
	curl -fsSLO "$base/$zip"
	grep -E " $zip\$" SHA256SUMS | sha256sum -c -
	unzip -q "$zip"
	cp -R "${zip%.zip}/include" "$target/include"
	cp "${zip%.zip}/LICENSE" "$target/LICENSE"
	# cgo refuses a .lib in LDFLAGS; the static library is an ar archive, so it links under the usual name
	cp "${zip%.zip}/lib/ghostty-vt-static.lib" "$target/lib/libghostty-vt.a"
	echo "$version" > "$target/.version"
	rm -rf "$work"
	echo "libghostty-vt $version staged in $target"
	exit 0
fi
target="$root/deps/ghostty-vt"
stamp="$target/.version"
want="$version $(uname -s) $(uname -m)"

if [[ -f "$stamp" && "$(cat "$stamp")" == "$want" && -f "$target/lib/libghostty-vt.a" ]]; then
	exit 0
fi
if [[ "$(uname -s)" == Darwin ]]; then
	zip="ghostty-vt-$version.xcframework.zip"
	work="$root/build/ghostty-vt-$version-macos"
	rm -rf "$work" "$target"
	mkdir -p "$work" "$target/lib"
	cd "$work"
	curl -fsSLO "$base/SHA256SUMS"
	curl -fsSLO "$base/$zip"
	grep -E " $zip\$" SHA256SUMS | shasum -a 256 -c -
	unzip -q "$zip"
	slice=ghostty-vt.xcframework/macos-arm64_x86_64
	cp -R "$slice/Headers" "$target/include"
	cp "$slice/libghostty-vt.a" "$target/lib/"
	# the xcframework carries no LICENSE; the release's source tarball does
	src="libghostty-vt-$version.tar.gz"
	curl -fsSLO "$base/$src"
	grep -E " $src\$" SHA256SUMS | shasum -a 256 -c -
	tar -xzf "$src" "libghostty-vt-$version/LICENSE"
	cp "libghostty-vt-$version/LICENSE" "$target/LICENSE"
	echo "$want" > "$stamp"
	rm -rf "$work"
	echo "libghostty-vt $version staged in $target"
	exit 0
fi
[[ "$(uname -s)" == Linux ]] || { echo "fetch-ghostty-vt.sh: only Linux, macOS and --windows are scripted" >&2; exit 1; }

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
