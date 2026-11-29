#!/usr/bin/env bash
# Run the certificate-free two-node ZCU rehearsal on the prepared Ubuntu 24.04
# EC2 machine. Both nodes use temporary data directories and loopback TCP only.
# No mainnet data, Yiimp configuration, service, firewall rule or port is changed.
set -Eeuo pipefail
umask 077

EXPECTED_RELEASE='24.04'
EXPECTED_ARCH='x86_64'
MERGED_COMMIT='a73df0087d8175b743e42a71a3b95533cea1f7fc'
SOURCE_SHA256='95636ee30bbfc205aebb7264564783e2bc52ee2001b3134193c822277e6f0254'
GO_VERSION='1.21.13'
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
if [[ ${ID:-} != 'ubuntu' || ${VERSION_ID:-} != "$EXPECTED_RELEASE" ]]; then
  echo "This rehearsal requires Ubuntu ${EXPECTED_RELEASE}; found ${PRETTY_NAME:-unknown}." >&2
  exit 1
fi
if [[ $(uname -m) != "$EXPECTED_ARCH" ]]; then
  echo "This rehearsal requires ${EXPECTED_ARCH}; found $(uname -m)." >&2
  exit 1
fi
if [[ ! -x "$GO" || ! -f "$SOURCE_ARCHIVE" ]]; then
  echo 'Merged-source preparation is incomplete. Run zcu-ec2-rehearsal-setup.sh first.' >&2
  exit 1
fi
if [[ $($GO version) != "go version go${GO_VERSION} linux/amd64" ]]; then
  echo 'The pinned Go toolchain does not match the prepared rehearsal.' >&2
  exit 1
fi
printf '%s  %s\n' "$SOURCE_SHA256" "$SOURCE_ARCHIVE" | sha256sum --check --strict

WORK=$(mktemp -d "$ROOT/work/peer-rehearsal.XXXXXX")
cleanup() {
  rm -rf -- "$WORK"
}
trap cleanup EXIT
install -d "$WORK/source" "$WORK/go-cache" "$WORK/go-path"
tar -xzf "$SOURCE_ARCHIVE" -C "$WORK/source" --strip-components=1

export GOTOOLCHAIN=local GOENV=off
export GOCACHE="$WORK/go-cache"
export GOPATH="$WORK/go-path"
export ZCU_PEER_REHEARSAL=1
cd "$WORK/source"

printf 'Running %s from merged commit %s.\n' "$TEST_NAME" "$MERGED_COMMIT"
printf 'Both nodes are temporary and communicate over loopback only.\n'
"$GO" test ./eth -run "^${TEST_NAME}$" -count=1 -v -timeout=15m

cat <<'EOF'

UBUNTU 24.04 OPEN-PEER REHEARSAL PASSED.
Two independent nodes connected without certificates, synchronized three real
Scrypt AuxPoW blocks across activation, and agreed on the payout and reward.
No production node, pool, chain data, service, firewall rule or port was changed.
The Yiimp gate remains held until the HME Pool replacement installation is ready.
EOF
