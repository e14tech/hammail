#!/usr/bin/env bash
# Build HamMail and the companion gardop TNC as two separate binaries and
# pack them together. gardop is never compiled into the hammail executable.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="${VERSION:-0.6.0}"
DIST="${DIST:-$ROOT/dist}"
GARDOP_REPO="${GARDOP_REPO:-https://github.com/e14tech/gardop.git}"
GARDOP_REF="${GARDOP_REF:-v0.4.0}"
GARDOP_SRC="${GARDOP_SRC:-}"

HAMMAIL_BIN="hammail"
GARDOP_BIN="gardop"
LDFLAGS="-X github.com/e14tech/hammail/internal/version.buildVersion=${VERSION}"
if [[ "${GOOS:-$(go env GOOS)}" == "windows" ]]; then
  HAMMAIL_BIN="hammail.exe"
  GARDOP_BIN="gardop.exe"
  LDFLAGS="${LDFLAGS} -H windowsgui"
fi

mkdir -p "$DIST"

echo "building ${HAMMAIL_BIN} ${VERSION}"
(cd "$ROOT" && go build -ldflags "$LDFLAGS" -o "$DIST/$HAMMAIL_BIN" ./cmd/hammail)

if [[ -z "$GARDOP_SRC" && -d "$ROOT/../gardop" ]]; then
  GARDOP_SRC="$ROOT/../gardop"
fi
if [[ -z "$GARDOP_SRC" ]]; then
  mkdir -p "$ROOT/.deps"
  if [[ ! -d "$ROOT/.deps/gardop" ]]; then
    git clone --depth 1 --branch "$GARDOP_REF" "$GARDOP_REPO" "$ROOT/.deps/gardop"
  fi
  GARDOP_SRC="$ROOT/.deps/gardop"
fi

echo "building companion ${GARDOP_BIN} from ${GARDOP_SRC}"
(cd "$GARDOP_SRC" && go build -o "$DIST/$GARDOP_BIN" ./cmd/gardop)

ARCHIVE="$ROOT/hammail-${VERSION}-companion.tar.gz"
tar -C "$DIST" -czf "$ARCHIVE" "$HAMMAIL_BIN" "$GARDOP_BIN"
echo "wrote $ARCHIVE"
echo "companion layout:"
echo "  $HAMMAIL_BIN"
echo "  $GARDOP_BIN"
