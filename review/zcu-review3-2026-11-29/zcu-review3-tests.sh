#!/usr/bin/env bash
# Source-only reproduction in a new private temporary directory; no installation.
#
# review3 adds the open-public two-node peer/sync rehearsal to the approved
# review2 code baseline. It is a superset of zcu-review2.patch: apply it to the
# base, never on top of review1 or review2.
set -Eeuo pipefail
umask 077

SOURCE_SHA256=e1256e2efae09fd3139290ecab3182109e83ab3281031d8d2bb0d6c4fb44debb
PATCH_SHA256=b5c2f95e95a9240894d7feb2a6adb0fec0819e8ade6c9da2081cb804ddfddcbb
SOURCE_ARCHIVE=${ZCU_REVIEW_SOURCE_ARCHIVE:-}
GO=${ZCU_REVIEW_GO:-go}
REAL_REHEARSAL=${ZCU_PRIVATE_REHEARSAL:-0}
PEER_REHEARSAL=${ZCU_PEER_REHEARSAL:-0}
[[ $REAL_REHEARSAL == 0 || $REAL_REHEARSAL == 1 ]] || { echo "Invalid private rehearsal mode" >&2; exit 1; }
[[ $PEER_REHEARSAL == 0 || $PEER_REHEARSAL == 1 ]] || { echo "Invalid peer rehearsal mode" >&2; exit 1; }
[[ -n $SOURCE_ARCHIVE && -f $SOURCE_ARCHIVE ]] || { echo "Provide the pinned source archive in ZCU_REVIEW_SOURCE_ARCHIVE" >&2; exit 1; }
printf '%s  %s\n' "$SOURCE_SHA256" "$SOURCE_ARCHIVE" | sha256sum -c -

HERE=$(dirname "$(realpath "$0")")
# Workspace layout; repository handoff passes its adjacent patch explicitly.
PATCH=${ZCU_REVIEW_PATCH:-$HERE/../patches/zcu-review3.patch}
[[ -f $PATCH ]] || { echo "Review patch not found" >&2; exit 1; }
printf '%s  %s\n' "$PATCH_SHA256" "$PATCH" | sha256sum -c -
[[ $("$GO" version) == 'go version go1.21.13 linux/amd64' ]] || { echo "Use the recorded Go 1.21.13 Linux/amd64 reproduction toolchain" >&2; exit 1; }

WORK=$(mktemp -d "${TMPDIR:-/tmp}/zcu-review3-XXXXXX")
trap 'printf "Private reproduction directory: %s\n" "$WORK"' EXIT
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
if [[ $PEER_REHEARSAL == 1 ]]; then
  ZCU_PEER_REHEARSAL=1 "$GO" test ./eth -run '^TestZCUUpgradeOpenPeerSyncRehearsal$' -v -count=1 -timeout=25m
fi
echo "SOURCE TESTS COMPLETE. No binary installed, service restarted, or release uploaded."
