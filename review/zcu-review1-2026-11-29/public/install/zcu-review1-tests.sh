#!/usr/bin/env bash
# Source-only reproduction in a new private temporary directory; no installation.
set -Eeuo pipefail
umask 077

SOURCE_SHA256=e1256e2efae09fd3139290ecab3182109e83ab3281031d8d2bb0d6c4fb44debb
PATCH_SHA256=ccd6813f85b08bc215b5fd8ecffb448d4e07da00034cd854a2d065d7e825b713
SOURCE_ARCHIVE=${ZCU_REVIEW_SOURCE_ARCHIVE:-}
GO=${ZCU_REVIEW_GO:-go}
REAL_REHEARSAL=${ZCU_PRIVATE_REHEARSAL:-0}
[[ $REAL_REHEARSAL == 0 || $REAL_REHEARSAL == 1 ]] || { echo "Invalid rehearsal mode" >&2; exit 1; }
[[ -n $SOURCE_ARCHIVE && -f $SOURCE_ARCHIVE ]] || { echo "Provide the pinned source archive in ZCU_REVIEW_SOURCE_ARCHIVE" >&2; exit 1; }
printf '%s  %s\n' "$SOURCE_SHA256" "$SOURCE_ARCHIVE" | sha256sum -c -

HERE=$(dirname "$(realpath "$0")")
# Workspace layout; repository handoff passes its adjacent patch explicitly.
PATCH=${ZCU_REVIEW_PATCH:-$HERE/../patches/zcu-review1.patch}
[[ -f $PATCH ]] || { echo "Review patch not found" >&2; exit 1; }
printf '%s  %s\n' "$PATCH_SHA256" "$PATCH" | sha256sum -c -
[[ $("$GO" version) == 'go version go1.21.13 linux/amd64' ]] || { echo "Use the recorded Go 1.21.13 Linux/amd64 reproduction toolchain" >&2; exit 1; }

WORK=$(mktemp -d "${TMPDIR:-/tmp}/zcu-review1-XXXXXX")
trap 'printf "Private reproduction directory: %s\n" "$WORK"' EXIT
mkdir -p "$WORK/source"
tar -xzf "$SOURCE_ARCHIVE" -C "$WORK/source" --strip-components=1
patch --dry-run -p1 -d "$WORK/source" < "$PATCH"
patch -p1 -d "$WORK/source" < "$PATCH"
export GOTOOLCHAIN=local GOENV=off
export GOCACHE=${ZCU_REVIEW_GOCACHE:-$WORK/go-cache}
export GOPATH=${ZCU_REVIEW_GOPATH:-$WORK/go-path}
cd "$WORK/source"
"$GO" test ./params ./core/forkid ./consensus/scrypt ./miner ./eth ./core -count=1
if [[ $REAL_REHEARSAL == 1 ]]; then
  "$GO" test ./eth -run '^TestZCUUpgradePrivateImportRehearsal$' -v -count=1 -timeout=25m
fi
echo "SOURCE TESTS COMPLETE. No binary installed, service restarted, or release uploaded."