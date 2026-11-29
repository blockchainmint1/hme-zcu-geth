#!/usr/bin/env bash
# Build and test the ZCU combined mainnet upgrade in an isolated directory.
# This script never installs a binary, restarts a service, or uploads anything.
set -Eeuo pipefail
umask 077

echo "STOP: ZCU upgrades are on hold for the Nov 29 full audit review." >&2
echo "Block 68920 is withdrawn. This archived build recipe must not produce deployment binaries." >&2
exit 1

SOURCE_COMMIT=a877cbb27062ff7f42f8336075a911d1dc18ed4b
SOURCE_SHA256=e1256e2efae09fd3139290ecab3182109e83ab3281031d8d2bb0d6c4fb44debb
PATCH_SHA256=6186a5dc903b689a8648e21003a07d76544b314ceb85fc2a264ceaebb33157e2
GO_VERSION=1.21.13
GO_SHA256=502fc16d5910562461e6a6631fb6377de2322aad7304bf2bcd23500ba9dab4a7
PATCH_URL=${ZCU_PATCH_URL:-https://core.honest.money/patches/zcu-mainnet-68920.patch}

[[ $EUID -eq 0 ]] || { echo "Run as root on a disposable build box; no live service is touched." >&2; exit 1; }
[[ $(uname -m) == x86_64 ]] || { echo "This pinned build is for x86_64 Linux only." >&2; exit 1; }

export DEBIAN_FRONTEND=noninteractive
if [[ ${ZCU_SKIP_SYSTEM_PACKAGES:-0} != 1 ]]; then
  apt-get update -y
  apt-get install -y --no-install-recommends build-essential ca-certificates curl patch
fi

BUILD_PARENT=${ZCU_BUILD_PARENT:-/root}
[[ -d $BUILD_PARENT ]] || { echo "Build parent does not exist: $BUILD_PARENT" >&2; exit 1; }
WORK=$(mktemp -d "$BUILD_PARENT/zcu-68920-build-XXXXXX")
trap 'echo "Build directory retained for inspection: $WORK"' EXIT
mkdir -p "$WORK"/{downloads,source,toolchain,output}

curl -fsSL --retry 3 "https://codeload.github.com/blockchainmint1/zcu-geth/tar.gz/$SOURCE_COMMIT" -o "$WORK/downloads/source.tar.gz"
curl -fsSL --retry 3 "$PATCH_URL" -o "$WORK/downloads/upgrade.patch"
curl -fsSL --retry 3 "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" -o "$WORK/downloads/go.tar.gz"

printf '%s  %s\n' "$SOURCE_SHA256" "$WORK/downloads/source.tar.gz" | sha256sum -c -
printf '%s  %s\n' "$PATCH_SHA256" "$WORK/downloads/upgrade.patch" | sha256sum -c -
printf '%s  %s\n' "$GO_SHA256" "$WORK/downloads/go.tar.gz" | sha256sum -c -

tar -C "$WORK/source" --strip-components=1 -xzf "$WORK/downloads/source.tar.gz"
tar -C "$WORK/toolchain" --strip-components=1 -xzf "$WORK/downloads/go.tar.gz"
patch --dry-run -p1 -d "$WORK/source" < "$WORK/downloads/upgrade.patch"
patch -p1 -d "$WORK/source" < "$WORK/downloads/upgrade.patch"

export PATH="$WORK/toolchain/bin:$PATH"
export GOPATH="$WORK/gopath"
export GOCACHE="$WORK/gocache"
cd "$WORK/source"
[[ $(go version) == "go version go${GO_VERSION} linux/amd64" ]]
go test ./consensus/scrypt ./miner ./eth ./core ./params
make geth

VERSION=$(build/bin/geth version)
printf '%s\n' "$VERSION"
grep -q 'Version: 1.10.26-zcu-68920' <<<"$VERSION"
install -m 0750 build/bin/geth "$WORK/output/geth"
sha256sum "$WORK/output/geth" | tee "$WORK/output/geth.sha256"

printf '\nZCU BUILD AND TESTS PASSED\n'
printf 'Candidate binary: %s/output/geth\n' "$WORK"
printf 'Nothing was installed, restarted, or uploaded.\n'
