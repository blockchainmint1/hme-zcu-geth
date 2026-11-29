#!/usr/bin/env bash
# Disposable Ubuntu 24.04 rehearsal only; no installed binary or live service changes.
set -Eeuo pipefail
umask 077

MERGED_COMMIT='a73df0087d8175b743e42a71a3b95533cea1f7fc'
SOURCE_SHA256='95636ee30bbfc205aebb7264564783e2bc52ee2001b3134193c822277e6f0254'
ROOT='/opt/zcu-rehearsal'
SOURCE_ARCHIVE="$ROOT/downloads/zcu-${MERGED_COMMIT}.tar.gz"
GO="$ROOT/toolchain/go/bin/go"
TEST_NAME='TestZCUUpgradeOpenPeerSyncRehearsal'

if [[ ${EUID} -eq 0 ]]; then
  echo 'Run this as the normal ubuntu user, not as root.' >&2
  exit 1
fi
# shellcheck disable=SC1091
source /etc/os-release
if [[ ${ID:-} != ubuntu || ${VERSION_ID:-} != 24.04 || $(uname -m) != x86_64 ]]; then
  echo 'This isolated rehearsal requires Ubuntu 24.04 on x86_64.' >&2
  exit 1
fi
if [[ ! -x "$GO" || ! -f "$SOURCE_ARCHIVE" ]]; then
  echo 'The pinned merged-source preparation is missing.' >&2
  exit 1
fi
if [[ $($GO version) != 'go version go1.21.13 linux/amd64' ]]; then
  echo 'The prepared Go toolchain does not match.' >&2
  exit 1
fi
for tool in patch flock tee; do
  command -v "$tool" >/dev/null || { echo "Required tool missing: $tool" >&2; exit 1; }
done
exec 9>"$ROOT/work/peer-rehearsal-v2.lock"
flock -n 9 || { echo 'Another v2 rehearsal is already running; do not start a second copy.' >&2; exit 1; }
LOG=$(mktemp "$HOME/zcu-peer-rehearsal-v2.XXXXXX.log")
exec > >(tee -a "$LOG") 2>&1
printf 'Complete log: %s\n' "$LOG"
printf '%s  %s\n' "$SOURCE_SHA256" "$SOURCE_ARCHIVE" | sha256sum --check --strict

WORK=$(mktemp -d "$ROOT/work/peer-rehearsal-v2.XXXXXX")
cleanup() {
  local result=$?
  trap - EXIT
  # Go's downloaded modules are read-only; change only this run's owned files.
  if ! chmod -R u+w -- "$WORK" || ! rm -rf -- "$WORK"; then
    printf 'Temporary cleanup failed; retained directory: %s\n' "$WORK" >&2
    if [[ $result -eq 0 ]]; then result=1; fi
  fi
  printf '\nRehearsal exit code: %s\nComplete log: %s\n' "$result" "$LOG"
  exit "$result"
}
trap cleanup EXIT
install -d "$WORK/source" "$WORK/go-cache" "$WORK/go-path" "$WORK/tmp"
tar -xzf "$SOURCE_ARCHIVE" -C "$WORK/source" --strip-components=1
cd "$WORK/source"
printf '%s  %s\n' '119b672173c343151edfa03bcd52660fa80894766b7dcd9f9b0a8bebed4623fd' \
  eth/zcu_upgrade_rehearsal_test.go | sha256sum --check --strict
# Exactly one TEST helper timeout changes; production consensus remains unchanged.
patch --batch --forward --fuzz=0 -p1 <<'PATCH'
--- a/eth/zcu_upgrade_rehearsal_test.go
+++ b/eth/zcu_upgrade_rehearsal_test.go
@@ -173,7 +173,7 @@
 	copy(base[36:68], root[:])
 	binary.LittleEndian.PutUint32(base[68:72], uint32(header.Time))
 	target := zcuscrypt.DifficultyToTargetAt(header.Difficulty, header.Number.Uint64())
-	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Minute)
+	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
 	defer cancel()
 	found := make(chan []byte, 1)
 	var wg sync.WaitGroup
PATCH
printf '%s  %s\n' '0cd9306b7d615d5dfb1c3a4911bf89f67af1aaac8745cd737805dad68a8f1a30' \
  eth/zcu_upgrade_rehearsal_test.go | sha256sum --check --strict

export GOTOOLCHAIN=local GOENV=off GOFLAGS=-modcacherw
export GOCACHE="$WORK/go-cache" GOPATH="$WORK/go-path" TMPDIR="$WORK/tmp"
export ZCU_PEER_REHEARSAL=1
printf 'Testing pinned commit %s with a test-only mining timeout adjustment.\n' "$MERGED_COMMIT"
printf 'Mining allowance: 20 minutes per block; full test limit: 75 minutes.\n'
printf 'Progress stays visible; quiet periods during CPU mining are normal.\n'
printf 'Both nodes use temporary data and loopback only; all proof checks remain enabled.\n'
"$GO" test ./eth -run "^${TEST_NAME}$" -count=1 -v -timeout=75m

cat <<'EOF'

UBUNTU 24.04 OPEN-PEER REHEARSAL PASSED (TEST-ONLY TIME ALLOWANCE).
Three real Scrypt AuxPoW blocks mined, certificate-free peers synchronized,
matching tips and the test wallet/reward switch verified by the follower.
No installed binary, mainnet data, Yiimp, service or firewall was changed.
No mainnet activation is scheduled. The actual Yiimp rehearsal remains held.
EOF
