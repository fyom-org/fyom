#!/usr/bin/env bash
# Regression test for the Taskfile frontend lock.
#
# On a tree without frontend/dist, two parallel
# `task build:frontend:dist` invocations must be serialized by
# tmp/frontend.lock: both exit 0, exactly one Vite build runs, and
# both logs show the lock wait/acquire lines. Guards against
# reintroducing the parallel-dist-build race (Vite >= 8.4 command
# lock failures, installs racing tsc) when new parallel tasks are
# added. Run inside `nix develop` (needs task, bun, node, flock).
set -uo pipefail

cd "$(dirname "$0")/.."

for cmd in task bun node; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "error: '$cmd' not found; run inside 'nix develop'." >&2
    exit 2
  fi
done

logdir="$(mktemp -d)"
trap 'rm -rf "$logdir"' EXIT

echo "[concurrency-test] removing frontend/dist and racing two build:frontend:dist invocations"
rm -rf frontend/dist

task build:frontend:dist >"$logdir/a.log" 2>&1 &
pid_a=$!
task build:frontend:dist >"$logdir/b.log" 2>&1 &
pid_b=$!

fail=0
wait "$pid_a" || fail=1
wait "$pid_b" || fail=1

builds_a=$(grep -c "building client environment" "$logdir/a.log" || true)
builds_b=$(grep -c "building client environment" "$logdir/b.log" || true)
echo "[concurrency-test] vite builds: a=$builds_a b=$builds_b (expect total 1)"
echo "[concurrency-test] lock lines:"
grep -h "^\[frontend-lock\]" "$logdir/a.log" "$logdir/b.log" | sort | uniq -c || true

if [ "$((builds_a + builds_b))" -ne 1 ]; then
  echo "FAIL: expected exactly one Vite build across both invocations" >&2
  fail=1
fi
if grep -q "another Vite build process" "$logdir/a.log" "$logdir/b.log"; then
  echo "FAIL: Vite command-lock collision detected" >&2
  fail=1
fi
for f in "$logdir/a.log" "$logdir/b.log"; do
  if ! grep -q "^\[frontend-lock\] acquired" "$f"; then
    echo "FAIL: $f never acquired the frontend lock" >&2
    fail=1
  fi
done
if [ ! -f frontend/dist/index.html ]; then
  echo "FAIL: frontend/dist/index.html missing after run" >&2
  fail=1
fi

if [ "$fail" -ne 0 ]; then
  echo "--- log a ($logdir/a.log) ---" >&2
  cat "$logdir/a.log" >&2
  echo "--- log b ($logdir/b.log) ---" >&2
  cat "$logdir/b.log" >&2
  trap - EXIT
  echo "[concurrency-test] logs retained in $logdir" >&2
  exit 1
fi

echo "[concurrency-test] PASS: parallel dist builds serialized by the frontend lock"
