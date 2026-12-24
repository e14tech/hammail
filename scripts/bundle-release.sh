#!/usr/bin/env bash
# Build HamMail and the companion gardop TNC as two separate binaries and
# pack them together. gardop is never compiled into the hammail executable.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="${VERSION:-0.6.3}"
DIST="${DIST:-$ROOT/dist}"
GARDOP_REPO="${GARDOP_REPO:-https://github.com/e14tech/gardop.git}"
GARDOP_REF="${GARDOP_REF:-b70368cee5ed66edf10302acb961d4f0062f87e2b742d456a8151c5f85eaa6f5}"
GARDOP_SRC_SET="${GARDOP_SRC:-}"
GARDOP_SRC="${GARDOP_SRC:-}"
FROM_TREE=0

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

if [[ -n "$GARDOP_SRC_SET" ]]; then
  FROM_TREE=1
elif [[ -z "$GARDOP_SRC" && -d "$ROOT/../gardop" ]]; then
  GARDOP_SRC="$ROOT/../gardop"
  FROM_TREE=1
fi
if [[ -z "$GARDOP_SRC" ]]; then
  mkdir -p "$ROOT/.deps"
  if [[ ! -d "$ROOT/.deps/gardop" ]]; then
    git clone --filter=blob:none --no-checkout "$GARDOP_REPO" "$ROOT/.deps/gardop"
    git -C "$ROOT/.deps/gardop" fetch --depth 1 origin "$GARDOP_REF"
    git -C "$ROOT/.deps/gardop" checkout --detach FETCH_HEAD
  fi
  GARDOP_SRC="$ROOT/.deps/gardop"
fi

echo "building companion ${GARDOP_BIN} from ${GARDOP_SRC}"
(cd "$GARDOP_SRC" && go build -o "$DIST/$GARDOP_BIN" ./cmd/gardop)

if [[ ! -f "$GARDOP_SRC/LICENSE" ]]; then
  echo "gardop LICENSE not found in ${GARDOP_SRC}" >&2
  exit 1
fi
if [[ ! -f "$GARDOP_SRC/THIRD_PARTY_LICENSES" ]]; then
  echo "gardop THIRD_PARTY_LICENSES not found in ${GARDOP_SRC}" >&2
  exit 1
fi

if ! cmp -s "$GARDOP_SRC/LICENSE" "$ROOT/LICENSE.gardop"; then
  echo "gardop LICENSE in ${GARDOP_SRC} does not match LICENSE.gardop" >&2
  exit 1
fi
if ! cmp -s "$GARDOP_SRC/THIRD_PARTY_LICENSES" "$ROOT/THIRD_PARTY_LICENSES.gardop"; then
  if [[ "$FROM_TREE" -eq 1 ]]; then
    echo "warning: gardop THIRD_PARTY_LICENSES in ${GARDOP_SRC} differs from THIRD_PARTY_LICENSES.gardop; shipping the source-tree file" >&2
  else
    echo "gardop THIRD_PARTY_LICENSES in ${GARDOP_SRC} does not match THIRD_PARTY_LICENSES.gardop" >&2
    exit 1
  fi
fi

cp "$ROOT/LICENSE" "$ROOT/THIRD_PARTY_LICENSES" "$DIST/"
cp "$ROOT/LICENSE.gardop" "$DIST/LICENSE.gardop"
cp "$GARDOP_SRC/THIRD_PARTY_LICENSES" "$DIST/THIRD_PARTY_LICENSES.gardop"

ARCHIVE="$ROOT/hammail-${VERSION}-companion.tar.gz"
tar -C "$DIST" -czf "$ARCHIVE" "$HAMMAIL_BIN" "$GARDOP_BIN" LICENSE THIRD_PARTY_LICENSES LICENSE.gardop THIRD_PARTY_LICENSES.gardop
echo "wrote $ARCHIVE"
echo "companion layout:"
echo "  $HAMMAIL_BIN"
echo "  $GARDOP_BIN"
echo "  LICENSE"
echo "  THIRD_PARTY_LICENSES"
echo "  LICENSE.gardop"
echo "  THIRD_PARTY_LICENSES.gardop"
