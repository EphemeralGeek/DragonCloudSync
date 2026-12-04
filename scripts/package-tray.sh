#!/bin/bash
# Package the DragonCloudSync system tray binary for the target platform(s).
#
# Usage:
#   ./scripts/package-tray.sh            # build for the host platform
#   ./scripts/package-tray.sh host       # build for the host platform (explicit)
#   ./scripts/package-tray.sh linux      # cross-compile for linux/amd64
#   ./scripts/package-tray.sh darwin     # cross-compile for darwin/amd64
#   ./scripts/package-tray.sh windows    # cross-compile for windows/amd64
#
# Output: dist/dragoncloudsync-tray[<platform>]
#
# Notes on cross-compilation:
#   The tray binary depends on Fyne, whose desktop backend links against
#   OpenGL (go-gl) and therefore requires cgo plus a C cross-compiler for the
#   target platform. The host build always works. Cross-compilation works only
#   when the target toolchain is installed, e.g.:
#     - windows: x86_64-w64-mingw32-gcc  (CC=x86_64-w64-mingw32-gcc)
#     - darwin:  clang with the macOS SDK (CC=clang, CFLAGS for the SDK)
#   If the toolchain is missing, the script prints the required environment
#   and skips that platform rather than failing the whole run.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST="$ROOT/dist"
BIN="dragoncloudsync-tray"

# Map a platform name to GOOS/GOARCH and the output suffix.
platform_spec() {
	case "$1" in
		host)   echo "host::host" ;;
		linux)  echo "linux:amd64:linux" ;;
		darwin) echo "darwin:amd64:darwin" ;;
		windows) echo "windows:amd64:windows" ;;
		*)      echo "" ;;
	esac
}

build_one() {
	local platform="$1"
	local spec
	spec="$(platform_spec "$platform")"
	if [ -z "$spec" ]; then
		echo "==> $platform: unknown platform (host|linux|darwin|windows)" >&2
		return 1
	fi
	local goos goarch suffix
	goos="${spec%%:*}"
	rest="${spec#*:}"
	goarch="${rest%%:*}"
	suffix="${rest#*:}"

	local out="$DIST/$BIN"
	if [ "$suffix" != "host" ]; then
		out="$DIST/$BIN-$suffix"
	fi

	if [ "$goos" = "host" ]; then
		echo "==> Building $BIN for host"
		( cd "$ROOT" && go build -o "$out" ./cmd/dragoncloudsync-tray )
		return 0
	fi

	# Cross-compile requires cgo + a target cross-compiler.
	if [ -z "${CC:-}" ] || [ -z "${CFLAGS:-}" ]; then
		echo "==> $platform: cross-compiler not configured; skipping." >&2
		echo "    Set CC to the $platform cross-compiler (e.g. CC=x86_64-w64-mingw32-gcc for windows)" >&2
		return 0
	fi

	echo "==> Building $BIN for $goos/$goarch"
	( cd "$ROOT" && GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=1 go build -o "$out" ./cmd/dragoncloudsync-tray )
}

main() {
	local platform="${1:-host}"
	mkdir -p "$DIST"
	build_one "$platform"
	echo "==> Done: $DIST"
}

main "$@"
