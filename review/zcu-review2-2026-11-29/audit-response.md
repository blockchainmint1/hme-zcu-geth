# ZCU review2 — open peering, proof hardening, networking fixes, and per-chain economics

**Review only. No mainnet activation, merge, release, installation, pool restart, or live service change.** Bobby authorized continued review-only remediation on Nov 29 at 03:16 UTC and selected an **open public ZCU network** at 03:18 UTC. Block 68,920 remains withdrawn; no replacement height is scheduled.

## Candidate and provenance

- Base: `blockchainmint1/hme-zcu-geth` commit `a877cbb27062ff7f42f8336075a911d1dc18ed4b`.
- Standalone replacement: `public/patches/zcu-review2.patch`; apply to the base, **not** on top of review1.
- Patch SHA-256: `d59f58d0fb267deb94b4ee05b43f9b06b0cbba76f8519ac13faefcbf4d24e8fd`.
- Thirty-four changed, added, or deleted source/test paths. No binaries, credentials, workflows, production configuration, or live schedules.
- Client metadata: `1.10.26-zcu-review2`.

## Implemented remediation

### Open public peering — H1/M2

Bobby selected open public nodes rather than a repaired permissioned certificate system. The certificate handshake gate and its implementation/tests are removed. Legacy `zcu.rootkey` and `zcu.authkey` settings are deprecated and ignored, so stale paths cannot prevent startup or isolate an existing operator. Missing and malformed legacy handshake extensions do not reject peers. The public-peering regression starts with deliberately nonexistent legacy certificate paths and completes the devp2p handshake.

This does **not** claim the live fleet has already migrated. Until a reviewed binary is deployed, existing node behavior remains unchanged.

### Single positioned child commitment — H2

After the explicitly configured activation, a parent coinbase must contain exactly one `ZCUAUXCOMMIT` marker, immediately followed by the expected child hash. Two commitments, or a sole commitment to another child, are rejected. Pre-activation proofs retain the historical substring rule so syncing old blocks is not retroactively broken.

### Header extraData bound — M4

Historical proofs retain the 64 KiB limit. From activation, AuxPoW extraData is capped at **8 KiB**, and non-AuxPoW extraData above Ethereum's normal **32 bytes** is rejected. Boundary tests cover legacy 64 KiB, upgraded 32/33-byte plain data, and exact 8 KiB/8 KiB-plus-one AuxPoW-marked headers.

### Networking denial-of-service backports — H3

- CVE-2023-40591: upstream PR 27887 moves pong responses into the tracked ping loop with a 16-entry queue instead of spawning an unbounded goroutine per ping. A bounded-queue regression accompanies the existing ping test.
- CVE-2024-32972: zero-count contiguous header requests return no headers before `count-1` can underflow. The upstream PR 29534 2 MiB ancient-header read cap is also applied. Hash, number, and unknown-origin zero-count requests are tested.

These focused fixes do not turn Geth 1.10.26 into a current upstream release; broader dependency/runtime modernization remains separate work.

### Pool work retention and submissions — M5/M6

The active pool API retains work for at most **10 minutes** and **256 entries**, evicting oldest work first. The unused duplicate consensus API and its separate unbounded map are deleted. Stale tasks are rejected before side-block writes. Re-submitting the exact imported block returns success, preserving idempotent pool accounting.

### Complete per-chain upgrade configuration — R2/L3

A schedule now requires all of:

- `zcuUpgradeBlock`
- `zcuUpgradeCoinbase`
- `zcuUpgradeReward`
- `zcuUpgradeTargetSpacing`

There is no implicit mainnet wallet or economics fallback. Missing, zero, negative, non-Scrypt, and orphan-parameter configurations are rejected. Activation difficulty scales by the configured legacy/upgraded spacing ratio; the proposed 180-to-30-second configuration retains the tested divide-by-six behavior.

All economics join the post-activation peer checksum, not just the height. Same-height chains with different wallets or rewards have different fork IDs, and changing parameters after activation reports a configuration conflict. Future differences retain normal EIP-2124 behavior before activation.

### Difficulty fail-closed behavior — S1

Missing activation-window ancestors or invalid historical difficulty values now produce invalid zero difficulty rather than silently inheriting the parent. Since `CalcDifficulty` cannot return an error, zero forces rejection instead of allowing different nodes to silently accept different expected difficulties. Legacy exported timing functions without height awareness and the dead API that used them were removed.

## Existing proposed economics remain owner-selected

The mainnet proposal remains new wallet `0xa17442a688d38875063f46fd3ae2ba2f2e4a8c82`, 30-second targets, exactly 35.33333333 ZCU per block, and padded 60-sample LWMA-1. These values are not activated or inserted into mainnet genesis by this patch. Bobby confirmed on Nov 29 at 03:16 UTC that the old mining wallet is controlled and its approximately 14.5 million ZCU historical receipts are accounted for; no keys or funds were requested or moved.

## Verification performed

- All nine affected Go packages passed: `params`, `core/forkid`, `consensus/scrypt`, `miner`, `p2p`, `eth/protocols/eth`, `core/rawdb`, `eth`, and `core`.
- `go vet` passed on all nine packages with Go 1.21.13.
- The patch applied cleanly to a fresh checksum-verified base extraction; all 34 resulting paths matched the tested source byte-for-byte, with zero diff output.
- The complete nine-package test and vet suite passed again on the clean reconstruction.
- The real private Scrypt rehearsal passed in **194.59 seconds**. Three actual parent proofs crossed test-only activation at block 2 through production `CreateAuxBlock` → `SubmitAuxBlock` → worker import acknowledgement. An independent observer imported every block with `InsertChain` and matched tips.
- Block 1 paid exactly 212 ZCU to the legacy test wallet. Blocks 2 and 3 each paid exactly **7 ZCU** to private-only wallet `0x0000000000000000000000000000000000001234`, proving no mainnet-wallet fallback.
- Every valid submission was submitted twice; the exact duplicate returned success. Independent imports matched. Malformed submissions remained rejected.

### Private rehearsal tips

| Height | Reward destination | Canonical and observer-matching hash |
| --- | --- | --- |
| 1 | Legacy test wallet | `0x1595d884cab18149e783c8a017ad5a4c5a792390b2440e12995d0a748b8417da` |
| 2 | Private `0x…1234`, 7 ZCU | `0x87d552e9c44e65b5a81d890eb4422b2c412ada93601667abd7cd5fdf83e4b03b` |
| 3 | Private `0x…1234`, 7 ZCU | `0x232ba97a4d4bdfb728756e7c69c7cdcd8a96ff2ba84c1216cea680967f00b893` |

These hashes are illustrative evidence from one wall-clock-dependent private run, not expected deterministic fixtures.

## Reproduce privately

```bash
export ZCU_REVIEW_SOURCE_ARCHIVE=/tmp/zcu-a877.tar.gz
export ZCU_REVIEW_GO=/tmp/go1.21.13/bin/go
bash run-tests.sh

# Optional CPU-intensive real proof/import rehearsal; isolated and offline.
ZCU_PRIVATE_REHEARSAL=1 bash run-tests.sh
```

The repository package carries `zcu-review2.patch.gz` (SHA-256 `984e416933bd033c670f6625915f02e188e66456506e8cfaeba2c8fe0cc9c0f7`). The script verifies it and decompresses to the canonical patch with SHA-256 `d59f58d0fb267deb94b4ee05b43f9b06b0cbba76f8519ac13faefcbf4d24e8fd`.

The source archive must have SHA-256 `e1256e2efae09fd3139290ecab3182109e83ab3281031d8d2bb0d6c4fb44debb`. The script refuses other input before creating its work directory and installs nothing.

## Remaining release gates and operator runbook requirements

1. Third-party review of this exact patch and a merged-commit release reproduction.
2. Real Yiimp process/payload variations and high-difficulty/adversarial LWMA testing; the private proof uses the Yiimp wire shape but is not the live pool process.
3. Full historical mainnet sync and open-public two-node peer/sync rehearsal, plus deployment-specific configuration migration.
4. Pool and explorer confirmation counts raised sixfold to approximately **120 blocks** before 30-second activation, preserving the previous approximate 60-minute wait. No geth constant can configure external operator policy.
5. Every eventual mainnet node needs both the reviewed binary and `geth init` with the amended genesis. The runbook must cover node1, node2, node3, rpc.zerochill.com, node-zcu.honest.money, and the pool ZCU process, then verify identical `zcuUpgradeBlock`, wallet, reward, and spacing through `admin.nodeInfo`. One without the other risks a fork.
6. Broader resilience/economics decisions remain separate: optional solo-sealing recovery, hardware/multisig custody, dependency modernization, and any other audit items not explicitly listed above.
7. Only after those gates: choose a **new** future activation, allow at least three days of blocks after the last node upgrade, obtain candidate-specific sign-off, and prepare postponement/rollback instructions.

No live pool, node, wallet, public peer, RPC credential, or production data directory was used.

Part of the [honest.money ecosystem](https://honest.money) · [Terms](https://honest.money/terms) · [Privacy](https://honest.money/privacy) · [Manifesto](https://honest.money/manifesto)
