#!/usr/bin/env bash
# Repository-package entry point. Verifies and decompresses the adjacent patch.
set -Eeuo pipefail
HERE=$(dirname "$(realpath "$0")")
exec bash "$HERE/reproduce.sh" "$@"
