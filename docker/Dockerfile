# syntax=docker/dockerfile:1.25.0
#
# Build from repository root:
#
#   docker buildx build --platform linux/amd64,linux/arm64 -f docker/Dockerfile -t fyom:dev .
#   (single-arch local builds work too; TARGETARCH falls back to the host arch)
#
# Do not run:
#
#   docker build ./docker
#
# because this Dockerfile needs repository-root files such as:
#   go.mod
#   flake.nix
#   frontend/
#   cmd/
#   internal/
#   configs/fyom.yaml
#   docker/entrypoint.sh

ARG NIX_IMAGE=ghcr.io/nixos/nix:2.36.0
ARG RUNTIME_IMAGE=docker.io/alpine:3.25.0

FROM --platform=$BUILDPLATFORM ${NIX_IMAGE} AS frontend

WORKDIR /src

ENV NIX_CONFIG="experimental-features = nix-command flakes"
ENV CI=true

COPY . .

RUN --mount=type=cache,target=/root/.cache \
    --mount=type=cache,target=/root/.bun/install/cache \
    set -eux; \
    nix develop --command bash -lc '\
      set -euxo pipefail; \
      export CI=true; \
      echo "== Environment (frontend, build platform) =="; \
      node --version; \
      bun --version; \
      echo; \
      echo "== Sanity check paths =="; \
      test -f go.mod; \
      test -f frontend/package.json; \
      test -d cmd/fyom; \
      grep -R "web/dist\|web/" -n . \
        --exclude-dir=.git \
        --exclude-dir=node_modules \
        --exclude-dir=dist \
        --exclude-dir=tmp \
        --exclude-dir=result \
        || true; \
      echo; \
      echo "== Install frontend dependencies =="; \
      (cd frontend && bun install --frozen-lockfile); \
      echo; \
      echo "== Build frontend =="; \
      if node -e "const s=require(\"./frontend/package.json\").scripts||{}; process.exit(s[\"build:full\"] ? 0 : 1)"; then \
        (cd frontend && bun run build:full); \
      else \
        (cd frontend && bun run build); \
      fi; \
      test -f frontend/dist/index.html; \
      if [ -f scripts/delete-sourcemaps.js ]; then \
        node scripts/delete-sourcemaps.js frontend/dist; \
      fi; \
    '

FROM --platform=$BUILDPLATFORM ${NIX_IMAGE} AS builder

WORKDIR /src

ENV NIX_CONFIG="experimental-features = nix-command flakes"
ENV CI=true

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown
# Automatic platform arg provided by buildx (amd64/arm64/...).
ARG TARGETARCH=""

ENV VERSION=${VERSION}
ENV COMMIT=${COMMIT}
ENV BUILD_TIME=${BUILD_TIME}

COPY . .
COPY --from=frontend /src/frontend/dist ./frontend/dist

# Build a Linux server/container binary for $TARGETARCH.
#
# Invariants:
# - This is NOT the desktop build.
# - Container binary must not depend on GTK/WebKit.
# - CGO_ENABLED=0 keeps the binary suitable for Alpine runtime.
# - Output goes to dist/fyom on the builder; collected to /out/fyom.
RUN --mount=type=cache,target=/root/.cache \
    --mount=type=cache,target=/root/go/pkg/mod \
    set -eux; \
    nix develop --command bash -lc '\
      set -euxo pipefail; \
      export CI=true; \
      export CGO_ENABLED=0; \
      export GOOS=linux; \
      arch="${TARGETARCH}"; \
      if [ -z "$arch" ]; then \
        case "$(uname -m)" in \
          x86_64) arch="amd64" ;; \
          aarch64|arm64) arch="arm64" ;; \
          *) arch="amd64" ;; \
        esac; \
      fi; \
      export GOARCH="$arch"; \
      echo "== Environment (builder, cross-compiling) =="; \
      go version; \
      echo "GOOS=$GOOS GOARCH=$GOARCH (TARGETARCH=${TARGETARCH:-unset})"; \
      echo "VERSION=${VERSION}"; \
      echo "COMMIT=${COMMIT}"; \
      echo "BUILD_TIME=${BUILD_TIME}"; \
      test -f frontend/dist/index.html; \
      echo; \
      echo "== Check Go packages =="; \
      go list ./cmd/fyom; \
      echo; \
      echo "== Build server binary =="; \
      mkdir -p dist; \
      go build \
        -trimpath \
        -tags server \
        -ldflags "-s -w \
          -X github.com/fyom/fyom/internal/version.Version=${VERSION} \
          -X github.com/fyom/fyom/internal/version.Commit=${COMMIT} \
          -X github.com/fyom/fyom/internal/version.BuildTime=${BUILD_TIME}" \
        -o dist/fyom \
        ./cmd/fyom; \
      test -x dist/fyom; \
    '

RUN set -eux; \
    test -f /src/dist/fyom; \
    test -x /src/dist/fyom; \
    mkdir -p /out; \
    cp /src/dist/fyom /out/fyom; \
    chmod 0755 /out/fyom; \
    if command -v strip >/dev/null 2>&1; then \
      strip /out/fyom || true; \
    fi; \
    echo "Collected binary:"; \
    ls -lah /out/fyom; \
    file /out/fyom || true; \
    ldd /out/fyom || true

FROM ${RUNTIME_IMAGE} AS runtime

LABEL org.opencontainers.image.title="fyom"
LABEL org.opencontainers.image.description="fyom server container image"
LABEL org.opencontainers.image.licenses="UNSPECIFIED"

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown

LABEL org.opencontainers.image.version="${VERSION}"
LABEL org.opencontainers.image.revision="${COMMIT}"
LABEL org.opencontainers.image.created="${BUILD_TIME}"

ENV FYOM_CONFIG=/app/configs/fyom.yaml
ENV FYOM_DB_PATH=/app/data/fyom.db
ENV RUST_LOG=info

WORKDIR /app

RUN set -eux; \
    apk add --no-cache ca-certificates tzdata su-exec; \
    addgroup -S -g 10001 fyom; \
    adduser -S -D -H -u 10001 -G fyom fyom; \
    mkdir -p /app/data /app/configs; \
    chown -R fyom:fyom /app

COPY --from=builder /out/fyom /app/fyom
COPY --chown=fyom:fyom configs/fyom.yaml /app/configs/fyom.yaml
COPY docker/entrypoint.sh /usr/local/bin/fyom-entrypoint

RUN set -eux; \
    chmod 0755 /app/fyom; \
    chmod 0755 /usr/local/bin/fyom-entrypoint; \
    chown fyom:fyom /app/fyom; \
    chown -R fyom:fyom /app/data /app/configs

EXPOSE 27402

VOLUME ["/app/data"]

ENTRYPOINT ["fyom-entrypoint"]
CMD ["/app/fyom"]
