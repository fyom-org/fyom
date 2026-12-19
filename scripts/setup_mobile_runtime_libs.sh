#!/usr/bin/env bash
# Download the pinned mobile libmpv runtimes (fyom-org/fork-mpv) and lay
# them out for a MyGo mobile build.
#
# Usage:
#   scripts/setup_mobile_runtime_libs.sh --platform android --out DIR [--abis arm64-v8a,x86_64]
#   scripts/setup_mobile_runtime_libs.sh --platform ios --out DIR
#
# Android: writes <out>/<abi>/libmpv.so for MYGO_NATIVE_MPV_ANDROID_DIR.
# iOS: writes <out>/Libmpv.xcframework for MYGO_NATIVE_MPV_IOS_XCFRAMEWORK.
#
# Downloads cache under ${FYOM_MPV_CACHE:-~/.cache/fyom-mpv/TAG/PLATFORM}
# and are verified against the release .sha256 asset.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck disable=SC1091
. "$ROOT/scripts/runtime_libs_release_config.env"

PLATFORM=""
OUT=""
ABIS="arm64-v8a,x86_64"

usage() {
  sed -n '2,15p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

while [ $# -gt 0 ]; do
  case "$1" in
    --platform) PLATFORM="${2:-}"; shift 2 ;;
    --out) OUT="${2:-}"; shift 2 ;;
    --abis) ABIS="${2:-}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "error: unknown argument: $1" >&2; usage >&2; exit 2 ;;
  esac
done

if [ -z "$OUT" ]; then
  echo "error: --out is required" >&2
  exit 2
fi
case "$PLATFORM" in
  android|ios) ;;
  *) echo "error: --platform must be android or ios" >&2; exit 2 ;;
esac

BASE_URL="https://github.com/${MPV_RELEASE_REPO}/releases/download/${MPV_RELEASE_TAG}"
CACHE_BASE="${FYOM_MPV_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/fyom-mpv}"
CACHE_DIR="${CACHE_BASE}/${MPV_RELEASE_TAG}/${PLATFORM}"
mkdir -p "$CACHE_DIR" "$OUT"

verify_sha256() {
  local asset="$1"
  if command -v sha256sum >/dev/null 2>&1; then
    (cd "$CACHE_DIR" && sha256sum -c "${asset}.sha256" >/dev/null)
  else
    (cd "$CACHE_DIR" && shasum -a 256 -c "${asset}.sha256" >/dev/null)
  fi
}

fetch_asset() {
  local asset="$1"
  if [ ! -f "${CACHE_DIR}/${asset}" ] || ! verify_sha256 "$asset" 2>/dev/null; then
    echo "downloading ${BASE_URL}/${asset}"
    curl -fsSL -o "${CACHE_DIR}/${asset}" "${BASE_URL}/${asset}"
    curl -fsSL -o "${CACHE_DIR}/${asset}.sha256" "${BASE_URL}/${asset}.sha256"
    verify_sha256 "$asset"
    echo "sha256 verified: ${asset}"
  fi
}

case "$PLATFORM" in
  android)
    old_ifs="$IFS"
    IFS=','
    set -- $ABIS
    IFS="$old_ifs"
    for abi in "$@"; do
      abi="$(printf '%s' "$abi" | tr -d '[:space:]')"
      [ -n "$abi" ] || continue
      asset="libmpv-${MPV_RELEASE_TAG}-dev-android-${abi}.tar.gz"
      fetch_asset "$asset"
      tmp="$(mktemp -d)"
      trap 'rm -rf "$tmp"' EXIT
      tar -xzf "${CACHE_DIR}/${asset}" -C "$tmp"
      if [ ! -f "$tmp/lib/libmpv.so" ]; then
        echo "error: ${asset} has no lib/libmpv.so" >&2
        exit 1
      fi
      mkdir -p "$OUT/$abi"
      cp -a "$tmp/lib/libmpv.so" "$OUT/$abi/libmpv.so"
      rm -rf "$tmp"
      trap - EXIT
      echo "Android libmpv ($MPV_RELEASE_TAG, $abi) unpacked into $OUT/$abi"
    done
    printf '%s\n' "$MPV_RELEASE_TAG" > "$OUT/.fyom-mpv-tag"
    echo "MYGO_NATIVE_MPV_ANDROID_DIR=$OUT"
    ;;
  ios)
    asset="libmpv-${MPV_RELEASE_TAG}-dev-ios-xcframework.zip"
    fetch_asset "$asset"
    tmp="$(mktemp -d)"
    trap 'rm -rf "$tmp"' EXIT
    unzip -q "${CACHE_DIR}/${asset}" -d "$tmp"
    if [ ! -d "$tmp/Libmpv.xcframework" ]; then
      echo "error: ${asset} has no Libmpv.xcframework" >&2
      exit 1
    fi
    rm -rf "$OUT/Libmpv.xcframework"
    cp -a "$tmp/Libmpv.xcframework" "$OUT/Libmpv.xcframework"
    printf '%s\n' "$MPV_RELEASE_TAG" > "$OUT/.fyom-mpv-tag"
    echo "iOS Libmpv.xcframework ($MPV_RELEASE_TAG) unpacked into $OUT/Libmpv.xcframework"
    echo "MYGO_NATIVE_MPV_IOS_XCFRAMEWORK=$OUT/Libmpv.xcframework"
    ;;
esac
