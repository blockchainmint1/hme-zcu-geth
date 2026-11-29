#!/usr/bin/env bash
# Prepare a FRESH Ubuntu 24.04 x86_64 EC2 instance for isolated ZCU rehearsals.
# This installs build tools and the merged source only. It does not install or
# configure Yiimp, open ports, create services, join mainnet, or touch a live pool.
set -Eeuo pipefail
umask 077

EXPECTED_RELEASE='24.04'
EXPECTED_ARCH='x86_64'
MERGED_COMMIT='a73df0087d8175b743e42a71a3b95533cea1f7fc'
SOURCE_SHA256='95636ee30bbfc205aebb7264564783e2bc52ee2001b3134193c822277e6f0254'
GO_VERSION='1.21.13'
GO_SHA256='502fc16d5910562461e6a6631fb6377de2322aad7304bf2bcd23500ba9dab4a7'
ROOT='/opt/zcu-rehearsal'

if [[ ${EUID} -eq 0 ]]; then
  echo 'Run this as the normal ubuntu user with sudo available, not as root.' >&2
  exit 1
fi
if [[ ! -r /etc/os-release ]]; then
  echo 'Cannot identify this operating system.' >&2
  exit 1
fi
# shellcheck disable=SC1091
source /etc/os-release
if [[ ${ID:-} != 'ubuntu' || ${VERSION_ID:-} != "$EXPECTED_RELEASE" ]]; then
  echo "This rehearsal requires Ubuntu ${EXPECTED_RELEASE}; found ${PRETTY_NAME:-unknown}." >&2
  exit 1
fi
if [[ $(uname -m) != "$EXPECTED_ARCH" ]]; then
  echo "This pinned toolchain requires ${EXPECTED_ARCH}; found $(uname -m)." >&2
  exit 1
fi

printf 'Confirmed %s on %s.\n' "$PRETTY_NAME" "$(uname -m)"
sudo apt-get update
sudo apt-get install -y --no-install-recommends \
  build-essential ca-certificates curl git patch pkg-config
sudo install -d -o "$USER" -g "$(id -gn)" \
  "$ROOT" "$ROOT/downloads" "$ROOT/toolchain" "$ROOT/source" "$ROOT/bin" "$ROOT/work"

GO_ARCHIVE="$ROOT/downloads/go${GO_VERSION}.linux-amd64.tar.gz"
if [[ ! -f "$GO_ARCHIVE" ]]; then
  curl --fail --location --proto '=https' --tlsv1.2 \
    "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" \
    --output "$GO_ARCHIVE"
fi
printf '%s  %s\n' "$GO_SHA256" "$GO_ARCHIVE" | sha256sum --check --strict
if [[ ! -x "$ROOT/toolchain/go/bin/go" ]]; then
  tar -xzf "$GO_ARCHIVE" -C "$ROOT/toolchain"
fi
GO="$ROOT/toolchain/go/bin/go"
[[ $($GO version) == "go version go${GO_VERSION} linux/amd64" ]]

SOURCE_ARCHIVE="$ROOT/downloads/zcu-${MERGED_COMMIT}.tar.gz"
if [[ ! -f "$SOURCE_ARCHIVE" ]]; then
  curl --fail --location --proto '=https' --tlsv1.2 \
    "https://codeload.github.com/blockchainmint1/hme-zcu-geth/tar.gz/${MERGED_COMMIT}" \
    --output "$SOURCE_ARCHIVE"
fi
printf '%s  %s\n' "$SOURCE_SHA256" "$SOURCE_ARCHIVE" | sha256sum --check --strict

SOURCE_DIR="$ROOT/source/$MERGED_COMMIT"
if [[ ! -d "$SOURCE_DIR" ]]; then
  install -d "$SOURCE_DIR"
  tar -xzf "$SOURCE_ARCHIVE" -C "$SOURCE_DIR" --strip-components=1
fi

export GOTOOLCHAIN=local GOENV=off
export GOCACHE="$ROOT/work/go-cache"
export GOPATH="$ROOT/work/go-path"
cd "$SOURCE_DIR"
"$GO" test ./params ./core/forkid ./consensus/scrypt ./miner ./p2p \
  ./eth/protocols/eth ./core/rawdb ./eth ./core -count=1
"$GO" vet ./params ./core/forkid ./consensus/scrypt ./miner ./p2p \
  ./eth/protocols/eth ./core/rawdb ./eth ./core
"$GO" build -o "$ROOT/bin/geth-zcu-review3" ./cmd/geth
"$ROOT/bin/geth-zcu-review3" version

cat <<EOF

ZCU merged-source preparation is complete.
Binary: $ROOT/bin/geth-zcu-review3
Source commit: $MERGED_COMMIT

No Yiimp configuration, live-chain data, node service, firewall rule or port was
created or changed. The next step is the isolated replacement-pool rehearsal.
EOF
