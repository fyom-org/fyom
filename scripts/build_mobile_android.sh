#!/usr/bin/env bash
# Build the Android packages: one APK per ABI for sideloading, and the
# universal AAB for Google Play. MyGo takes the ABIs from mygo.json, so
# the file is rewritten per build and restored afterwards.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
abi="all"

usage() {
    echo "usage: $0 [--abi all|arm64|amd64]" >&2
    exit 2
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --abi)
            abi="${2:-}"
            shift 2
            ;;
        -h|--help)
            usage
            ;;
        *)
            echo "unknown argument: $1" >&2
            usage
            ;;
    esac
done

case "$abi" in
    all|arm64|amd64) ;;
    *)
        echo "unknown ABI: $abi" >&2
        usage
        ;;
esac

for cmd in jq go; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
        echo "build_mobile_android: $cmd is required" >&2
        exit 1
    fi
done

config="$root/mygo.json"
out="$root/dist/android"
backup="$(mktemp)"
stage="$(mktemp -d)"
cp "$config" "$backup"

cleanup() {
    cp "$backup" "$config"
    rm -f "$backup"
    rm -rf "$stage"
}
trap cleanup EXIT

slug="$(jq -r '.slug // .name' "$backup" | tr '[:upper:]' '[:lower:]')"
version="$(jq -r '.version' "$backup")"

build_apk() {
    local abi="$1" label="$2"
    jq --arg abi "$abi" '.android.abis = [$abi]' "$backup" >"$config"
    rm -rf "$out"
    (cd "$root" && go tool mygo build -platform android)
    local apk="$out/$slug-$version.apk"
    if [[ ! -f "$apk" ]]; then
        echo "mygo build produced no APK for $abi" >&2
        exit 1
    fi
    mv "$apk" "$stage/$slug-$version-$label.apk"
}

case "$abi" in
    arm64)
        build_apk arm64 arm64-v8a
        ;;
    amd64)
        build_apk amd64 x86_64
        ;;
    all)
        build_apk arm64 arm64-v8a
        build_apk amd64 x86_64

        # The bundle for Google Play carries both ABIs; Play serves each
        # device only what it needs.
        cp "$backup" "$config"
        rm -rf "$out"
        (cd "$root" && go tool mygo build -platform android)
        aab="$out/$slug-$version.aab"
        if [[ ! -f "$aab" ]]; then
            echo "mygo build produced no AAB" >&2
            exit 1
        fi
        mv "$aab" "$stage/$slug-$version.aab"
        ;;
esac

rm -rf "$out"
mkdir -p "$out"
mv "$stage"/* "$out"/
ls -lh "$out"
