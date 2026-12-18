#!/usr/bin/env bash
# Download and unpack the pinned self-contained libmpv runtime bundle
# (fyom-org/fork-mpv release) for one platform into an output dir.
#
# Usage:
#   scripts/setup_runtime_libs.sh --out DIR [--platform TOKEN]
#
# Platform tokens accept asset names (linux-x86_64, macos-arm64,
# windows-ucrt64-x86_64, windows-clangarm64-arm64) or GOOS/GOARCH
# pairs (linux-amd64, darwin-arm64, windows-amd64). Default is the
# host platform. Downloads cache under
# ${FYOM_MPV_CACHE:-~/.cache/fyom-mpv/TAG/PLATFORM} and are verified
# against the release .sha256 asset before extraction.
#
# The output dir receives the runtime libraries flat (libmpv plus its
# full dependency closure, rpath-rewritten to the same directory),
# plus a .fyom-mpv-tag stamp. Windows/macOS alias files are provided
# under the names the mygo-player loader looks up (mpv-2.dll,
# libmpv.dylib).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck disable=SC1091
. "$ROOT/scripts/runtime_libs_release_config.env"

OUT=""
PLATFORM=""
while [ $# -gt 0 ]; do
  case "$1" in
    --out) OUT="$2"; shift 2 ;;
    --platform) PLATFORM="$2"; shift 2 ;;
    -h|--help)
      echo "usage: $0 --out DIR [--platform TOKEN]"
      exit 0
      ;;
    *)
      echo "error: unknown argument: $1" >&2
      exit 1
      ;;
  esac
done

if [ -z "$OUT" ]; then
  echo "error: --out is required" >&2
  exit 1
fi

if [ -z "$PLATFORM" ]; then
  case "$(uname -s)" in
    Linux) _os=linux ;;
    Darwin) _os=macos ;;
    MINGW*|MSYS*|CYGWIN*) _os=windows ;;
    *) _os="$(uname -s)" ;;
  esac
  case "$(uname -m)" in
    x86_64|amd64) _arch=x86_64 ;;
    aarch64|arm64) _arch=arm64 ;;
    *) _arch="$(uname -m)" ;;
  esac
  PLATFORM="${_os}-${_arch}"
fi

case "$PLATFORM" in
  linux-x86_64|linux-amd64) ASSET_PLATFORM=linux-x86_64; KIND=linux ;;
  linux-arm64|linux-aarch64) ASSET_PLATFORM=linux-arm64; KIND=linux ;;
  macos-x86_64|darwin-amd64|darwin-x86_64) ASSET_PLATFORM=macos-x86_64; KIND=macos ;;
  macos-arm64|darwin-arm64|macos-aarch64) ASSET_PLATFORM=macos-arm64; KIND=macos ;;
  windows-ucrt64-x86_64|windows-x64|windows-amd64) ASSET_PLATFORM=windows-ucrt64-x86_64; KIND=windows ;;
  windows-clangarm64-arm64|windows-arm64) ASSET_PLATFORM=windows-clangarm64-arm64; KIND=windows ;;
  *)
    echo "error: unsupported platform: $PLATFORM" >&2
    exit 1
    ;;
esac

ASSET="libmpv-${MPV_RELEASE_TAG}-dev-${ASSET_PLATFORM}.tar.gz"
BASE_URL="https://github.com/${MPV_RELEASE_REPO}/releases/download/${MPV_RELEASE_TAG}"
CACHE_BASE="${FYOM_MPV_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/fyom-mpv}"
CACHE_DIR="${CACHE_BASE}/${MPV_RELEASE_TAG}/${ASSET_PLATFORM}"
mkdir -p "$OUT" "$CACHE_DIR"

lib_present() {
  [ -e "$OUT/libmpv.so" ] || [ -e "$OUT/libmpv.dylib" ] || [ -e "$OUT/mpv-2.dll" ] || [ -e "$OUT/libmpv-2.dll" ]
}

if [ -f "$OUT/.fyom-mpv-tag" ] && [ "$(cat "$OUT/.fyom-mpv-tag")" = "$MPV_RELEASE_TAG" ] && lib_present; then
  echo "libmpv runtime already present in $OUT ($MPV_RELEASE_TAG)"
  exit 0
fi

verify_sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    (cd "$CACHE_DIR" && sha256sum -c "${ASSET}.sha256" >/dev/null)
  else
    (cd "$CACHE_DIR" && shasum -a 256 -c "${ASSET}.sha256" >/dev/null)
  fi
}

if [ ! -f "${CACHE_DIR}/${ASSET}" ] || ! verify_sha256 2>/dev/null; then
  echo "downloading ${BASE_URL}/${ASSET}"
  curl -fsSL -o "${CACHE_DIR}/${ASSET}" "${BASE_URL}/${ASSET}"
  curl -fsSL -o "${CACHE_DIR}/${ASSET}.sha256" "${BASE_URL}/${ASSET}.sha256"
  verify_sha256
  echo "sha256 verified: ${ASSET}"
fi

# A dir stamped with another tag holds that tag's libraries, which the
# glob below leaves beside the new ones (libmpv.so.2.5.0 next to
# libmpv.so.2.6.0). Drop every library of the kind before the new ones
# land; the dir is the runtime's own, so nothing else of that kind
# belongs in it.
if [ -f "$OUT/.fyom-mpv-tag" ] && [ "$(cat "$OUT/.fyom-mpv-tag")" != "$MPV_RELEASE_TAG" ]; then
  case "$KIND" in
    linux) rm -f "$OUT"/*.so* ;;
    macos) rm -f "$OUT"/*.dylib ;;
    windows) rm -f "$OUT"/*.dll ;;
  esac
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT
tar -xzf "${CACHE_DIR}/${ASSET}" -C "$TMP_DIR"

case "$KIND" in
  linux)
    cp -a "$TMP_DIR"/lib/*.so* "$OUT"/
    ;;
  macos)
    cp -a "$TMP_DIR"/lib/*.dylib "$OUT"/
    ;;
  windows)
    cp -a "$TMP_DIR"/bin/*.dll "$OUT"/
    ;;
esac

# The loader looks up mpv-2.dll (Windows) and libmpv.dylib (macOS);
# the fork tarballs ship libmpv-2.dll / libmpv.2.dylib.
if [ "$KIND" = windows ] && [ -e "$OUT/libmpv-2.dll" ] && [ ! -e "$OUT/mpv-2.dll" ]; then
  cp -a "$OUT/libmpv-2.dll" "$OUT/mpv-2.dll"
fi
if [ "$KIND" = macos ] && [ -e "$OUT/libmpv.2.dylib" ] && [ ! -e "$OUT/libmpv.dylib" ]; then
  cp -a "$OUT/libmpv.2.dylib" "$OUT/libmpv.dylib"
fi

printf '%s\n' "$MPV_RELEASE_TAG" > "$OUT/.fyom-mpv-tag"
echo "libmpv runtime ($MPV_RELEASE_TAG, $ASSET_PLATFORM) unpacked into $OUT"
