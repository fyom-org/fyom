#!/usr/bin/env bash
# Verify that the mobile client entry point stays free of the embedded
# server and web frontend dependency trees.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

deps="$(GOOS=android GOARCH=arm64 CGO_ENABLED=1 go list -deps ./cmd/fyom-mobile)"
failed=0

for pkg in \
    github.com/fyom-org/fyom/frontend \
    github.com/fyom-org/fyom/internal/app \
    github.com/fyom-org/fyom/internal/config \
    github.com/fyom-org/fyom/internal/desktop \
    github.com/fyom-org/fyom/internal/handler \
    github.com/fyom-org/fyom/internal/middleware \
    github.com/fyom-org/fyom/internal/playback \
    github.com/fyom-org/fyom/internal/provider \
    github.com/fyom-org/fyom/internal/repository \
    github.com/fyom-org/fyom/internal/server \
    github.com/fyom-org/fyom/internal/service \
    github.com/fyom-org/fyom/migrations; do
    if grep -Fxq -- "$pkg" <<<"$deps"; then
        echo "error: mobile client imports forbidden package $pkg" >&2
        failed=1
    fi
done

if grep -Eq '^(modernc\.org/sqlite|github\.com/aws/aws-sdk-go-v2|github\.com/go-chi/chi)(/|$)' <<<"$deps"; then
    echo "error: mobile client imports a server-only database/AWS/HTTP package" >&2
    failed=1
fi

for pkg in \
    github.com/fyom-org/fyom/internal/desktopui \
    github.com/fyom-org/fyom/internal/client \
    github.com/fyom-org/fyom/internal/discovery/mobileplugin \
    github.com/fyom-org/fyom/internal/tvplatform; do
    if ! grep -Fxq -- "$pkg" <<<"$deps"; then
        echo "error: mobile client is missing required package $pkg" >&2
        failed=1
    fi
done

if [[ "$failed" -ne 0 ]]; then
    exit 1
fi

echo "mobile client dependency check passed ($(printf '%s\n' "$deps" | wc -l | tr -d ' ') packages)"
