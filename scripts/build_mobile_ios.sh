#!/usr/bin/env bash
# Build the iOS .ipa with the pinned libmpv XCFramework.
#
# Usage:
#   scripts/build_mobile_ios.sh --xcframework PATH
#
# SwiftPM resolves a local binaryTarget path relative to the package root,
# so the framework cannot stay in its download directory. This copies the
# mygo-player module into .mygo/mobile, places the XCFramework inside its
# Swift package, and points a temporary replace directive at the copy for
# the build. go.mod is restored afterwards.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
XCFRAMEWORK=""

while [ $# -gt 0 ]; do
  case "$1" in
    --xcframework) XCFRAMEWORK="${2:-}"; shift 2 ;;
    -h|--help)
      sed -n '2,9p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    *) echo "error: unknown argument: $1" >&2; exit 2 ;;
  esac
done

if [ -z "$XCFRAMEWORK" ] || [ ! -d "$XCFRAMEWORK" ]; then
  echo "error: --xcframework must point to an existing Libmpv.xcframework" >&2
  exit 2
fi

(cd "$ROOT" && go mod download github.com/arixbit/mygo-player)
MODULE="$(cd "$ROOT" && go list -m -f '{{.Dir}}' github.com/arixbit/mygo-player)"
if [ -z "$MODULE" ] || [ ! -d "$MODULE" ]; then
  echo "error: cannot locate the mygo-player module after go mod download" >&2
  exit 1
fi

WORK="$(cd "$ROOT" && pwd)/.mygo/mobile/mygo-player"
rm -rf "$WORK"
mkdir -p "$(dirname "$WORK")"
cp -a "$MODULE" "$WORK"
chmod -R u+w "$WORK"
rm -rf "$WORK/internal/mobilempv/swift/Libmpv.xcframework"
cp -a "$XCFRAMEWORK" "$WORK/internal/mobilempv/swift/Libmpv.xcframework"

BAK="$ROOT/go.mod.fyom-mobile.bak"
rm -f "$BAK"
cp "$ROOT/go.mod" "$BAK"
restore() {
  if [ -f "$BAK" ]; then
    mv -f "$BAK" "$ROOT/go.mod"
  fi
}
trap restore EXIT

(
  cd "$ROOT"
  go mod edit -replace "github.com/arixbit/mygo-player=$WORK"
  MYGO_NATIVE_MPV_IOS_XCFRAMEWORK=Libmpv.xcframework go tool mygo build -platform ios
)
