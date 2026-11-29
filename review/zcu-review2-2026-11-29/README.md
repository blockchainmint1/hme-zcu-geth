# ZCU review2 — auditor package

**STOP: review evidence only. No activation is scheduled. Do not merge, release, install, or deploy from this package.**

This standalone patch supersedes review1. Apply it only to base commit `a877cbb27062ff7f42f8336075a911d1dc18ed4b`, never on top of the old candidate.

## Scope

- Bobby-selected open public peering; certificate gating removed and stale certificate flags ignored.
- Activation-gated single positioned AuxPoW child commitment.
- Activation-gated 8 KiB AuxPoW and 32-byte ordinary extraData limits; historical rules preserved.
- Focused CVE-2023-40591 and CVE-2024-32972 networking fixes.
- Bounded pool work cache, stale-work rejection, and exact-duplicate success.
- Mandatory per-chain activation, wallet, reward, and spacing with parameter-sensitive peer IDs.
- Fail-closed missing-history difficulty behavior and removal of the unused duplicate API.

See `audit-response.md` for exact tests, limits, and remaining release gates.

## Frozen inputs

- Base archive SHA-256: `e1256e2efae09fd3139290ecab3182109e83ab3281031d8d2bb0d6c4fb44debb`
- Compressed patch `zcu-review2.patch.gz` SHA-256: `984e416933bd033c670f6625915f02e188e66456506e8cfaeba2c8fe0cc9c0f7`
- Decompressed patch SHA-256: `d59f58d0fb267deb94b4ee05b43f9b06b0cbba76f8519ac13faefcbf4d24e8fd`
- Reproduction toolchain: Go 1.21.13 Linux/amd64 (historical reproduction environment, not a current production toolchain recommendation)

The reproduction script verifies both checksums and decompresses the patch automatically. To inspect it manually: `gzip -dc zcu-review2.patch.gz > zcu-review2.patch`.

## Reproduce in a disposable directory

```bash
export ZCU_REVIEW_SOURCE_ARCHIVE=/path/to/pinned-base.tar.gz
export ZCU_REVIEW_GO=/path/to/go1.21.13/bin/go
bash run-tests.sh

# Optional several-minute real Scrypt proof and independent import rehearsal.
ZCU_PRIVATE_REHEARSAL=1 bash run-tests.sh
```

`SHA256SUMS` covers the patch, scripts, notes, and evidence. The scripts install nothing, change no service, and use no production data or credentials.

## Still required before any release

Independent auditor approval, actual Yiimp process/payload tests, high-difficulty/adversarial difficulty review, historical mainnet sync, open-public two-node sync, operator confirmation increases to approximately 120 blocks, and a coordinated binary-plus-genesis runbook for every active node and the pool. Only then may a new future activation be selected.

Part of the [honest.money ecosystem](https://honest.money) · [Terms](https://honest.money/terms) · [Privacy](https://honest.money/privacy) · [Manifesto](https://honest.money/manifesto)
