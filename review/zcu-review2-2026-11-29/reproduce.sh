#!/usr/bin/env bash
# Source-only reproduction in a new private temporary directory; no installation.
set -Eeuo pipefail
umask 077

SOURCE_SHA256=e1256e2efae09fd3139290ecab3182109e83ab3281031d8d2bb0d6c4fb44debb
PATCH_SHA256=d59f58d0fb267deb94b4ee05b43f9b06b0cbba76f8519ac13faefcbf4d24e8fd
PATCH_GZIP_SHA256=984e416933bd033c670f6625915f02e188e66456506e8cfaeba2c8fe0cc9c0f7
SOURCE_ARCHIVE=${ZCU_REVIEW_SOURCE_ARCHIVE:-}
GO=${ZCU_REVIEW_GO:-go}
REAL_REHEARSAL=${ZCU_PRIVATE_REHEARSAL:-0}
[[ $REAL_REHEARSAL == 0 || $REAL_REHEARSAL == 1 ]] || { echo "Invalid rehearsal mode" >&2; exit 1; }
[[ -n $SOURCE_ARCHIVE && -f $SOURCE_ARCHIVE ]] || { echo "Provide the pinned source archive in ZCU_REVIEW_SOURCE_ARCHIVE" >&2; exit 1; }
printf '%s  %s\n' "$SOURCE_SHA256" "$SOURCE_ARCHIVE" | sha256sum -c -

HERE=$(dirname "$(realpath "$0")")
PATCH_GZIP="$HERE/zcu-review2.patch.gz"
[[ -f $PATCH_GZIP ]] || { echo "Compressed review patch not found" >&2; exit 1; }
printf '%s  %s\n' "$PATCH_GZIP_SHA256" "$PATCH_GZIP" | sha256sum -c -
[[ $("$GO" version) == 'go version go1.21.13 linux/amd64' ]] || { echo "Use the recorded Go 1.21.13 Linux/amd64 reproduction toolchain" >&2; exit 1; }

WORK=$(mktemp -d "${TMPDIR:-/tmp}/zcu-review2-XXXXXX")
trap 'printf "Private reproduction directory: %s\n" "$WORK"' EXIT
PATCH="$WORK/zcu-review2.patch"
gzip -dc "$PATCH_GZIP" > "$PATCH"
printf '%s  %s\n' "$PATCH_SHA256" "$PATCH" | sha256sum -c -
mkdir -p "$WORK/source"
tar -xzf "$SOURCE_ARCHIVE" -C "$WORK/source" --strip-components=1
patch --dry-run -p1 -d "$WORK/source" < "$PATCH"
patch -p1 -d "$WORK/source" < "$PATCH"
export GOTOOLCHAIN=local GOENV=off
export GOCACHE=${ZCU_REVIEW_GOCACHE:-$WORK/go-cache}
export GOPATH=${ZCU_REVIEW_GOPATH:-$WORK/go-path}
cd "$WORK/source"
"$GO" test ./params ./core/forkid ./consensus/scrypt ./miner ./p2p ./eth/protocols/eth ./core/rawdb ./eth ./core -count=1
"$GO" vet ./params ./core/forkid ./consensus/scrypt ./miner ./p2p ./eth/protocols/eth ./core/rawdb ./eth ./core
if [[ $REAL_REHEARSAL == 1 ]]; then
  "$GO" test ./eth -run '^TestZCUUpgradePrivateImportRehearsal$' -v -count=1 -timeout=25m
fi
echo "SOURCE TESTS COMPLETE. No binary installed, service restarted, or release uploaded."
