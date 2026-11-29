# ZCU review3 — open-peer sync rehearsal evidence

**Date:** November 29, 2026
**Code baseline:** the approved review2 code (GitHub commit `6a857f80`), unchanged
**Review branch commit before this package:** `b1285e544140db1a4671933b3d968373b0c7a13d`
**main:** `a877cbb27062ff7f42f8336075a911d1dc18ed4b` — untouched

## What this package adds

review3 adds one thing to the approved review2 code baseline: a live two-node
peer and sync rehearsal (`eth/zcu_upgrade_peer_rehearsal_test.go`). No consensus,
networking, mining or economics code changed. The patch is a strict superset of
`zcu-review2.patch` — 35 paths instead of 34.

## What it proves

Two independent nodes, each with its own data directory and real TCP listener,
connected and synchronized over the wire with **no authentication certificate
configured on either side**, and the follower reproduced the wallet and reward
switch through the production downloader rather than an in-process shortcut.

This closes the "open-public two-node peer/sync rehearsal" release gate. It does
not close the Yiimp merged-mining gate.

## Files

| File | Purpose |
| --- | --- |
| `zcu-review3.patch` | The 35-path source delta, applied to the pinned base, never on top of review1 or review2 |
| `open-peer-rehearsal.md` | Test result, reproduction command, and notes for the auditor |
| `SHA256SUMS` | Fingerprints of every file in this folder |

## Reproduce it

```sh
export ZCU_REVIEW_SOURCE_ARCHIVE=/path/to/base-a877cbb2.tar.gz
export ZCU_REVIEW_GO=/path/to/go1.21.13
ZCU_PEER_REHEARSAL=1 bash zcu-review3-tests.sh
```

The harness verifies the base archive and patch fingerprints, rebuilds the
source in a private temporary directory, runs the nine-package test suite plus
`go vet`, and then the opt-in rehearsals. It installs nothing.

## Boundaries

- Nothing was merged, tagged, released, deployed or activated.
- `main` is unchanged. Draft pull request #1 remains evidence, not a merge.
- Merging this branch alone would still not upgrade the source; the patch must
  be applied on a source-integration branch and reproduced from the merged
  commit before any release.
- The wallet, reward and block-spacing values remain per-chain configuration
  supplied at genesis; the proposed mainnet activation height is still unset.
