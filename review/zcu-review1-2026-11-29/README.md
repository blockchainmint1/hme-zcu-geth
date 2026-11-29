# ZCU review1 — startup difficulty and upgrade scheduling

**Review only. No mainnet activation, release, merge, installation, or live service change.** Bobby authorized this scoped implementation on Nov 29 after the auditor reviewed the original evidence package. Certificate authentication, duplicate-child AuxPoW remediation, upstream networking backports, and live pool migration remain outside this pass.

## Candidate and provenance

- Base: `blockchainmint1/hme-zcu-geth`, commit `a877cbb27062ff7f42f8336075a911d1dc18ed4b`.
- Replacement patch: `public/patches/zcu-review1.patch`.
- SHA-256: `ccd6813f85b08bc215b5fd8ecffb448d4e07da00034cd854a2d065d7e825b713`.
- Fourteen source/test files; no binaries, credentials, workflow changes, or production configuration.
- Apply this standalone patch to the base, **not on top of the old patch**.
- The withdrawn `zcu-mainnet-68920.patch` remains byte-identical historical evidence. Its build recipe still exits 1. Block 68,920 appears only in historical unit fixtures in the replacement, never as a production schedule.
- The revised client metadata is `zcu-review1`, not the withdrawn height.

## Implemented changes

### Padded LWMA startup

Every post-activation retarget uses a 60-sample window. Before 60 real post-activation samples exist, missing oldest samples are virtual 30-second intervals at the first activation block's difficulty. New real samples replace the virtual samples oldest first. The activation block still divides the prior difficulty by six, with the existing difficulty floor. No legacy difficulty or old 180-second intervals are injected as virtual samples.

The first real activation interval is still measured, capped at 180 seconds, and given the newest weight; this is not a claim of zero startup movement. Under the auditor's deterministic parent-arrival timestamp model, the first four difficulties are now **100, 86, 86, 87**, instead of the old **100, 17, 11, 14**. The regression failed against the old candidate at the second step (17 instead of 86) and passes on the replacement.

Independent one-real-sample vectors at activation difficulty 100: 1-second interval → 104; 15 seconds → 102; 30 seconds → 100; capped 180 seconds → 86. The padded mixed 30/45/60-second vector gives 98. Full-window and first-eviction tests remain present.

Six seeded 240-block simulations passed their documented 20–40-second mean sanity bound. Ideal timestamp means were 29.83, 29.50, 31.31 seconds; lagged timestamp means were 29.15, 28.85, 30.63 seconds. These are simulations, not live observations or proof of adversarial stability.

### Explicit per-chain activation

`ChainConfig.ZCUUpgradeBlock` is a `*big.Int`, serialized as `zcuUpgradeBlock`. **Nil disables the upgrade**, including at the withdrawn height and far beyond it. No existing genesis/config is automatically assigned an activation. Explicit Scrypt private chains can schedule an early rehearsal boundary; non-Scrypt, mixed-engine, negative, zero, and out-of-uint64 schedules are rejected by config validation.

Consensus, the required reward destination, and both mining API metadata paths use the same height-aware predicate. Unscheduled mainnet regression checks retain the old wallet, 212 ZCU reward, 180-second target, 40-block retarget, and legacy difficulty calculation.

### Fork identification and compatibility

The auditor's correction was verified: this Geth version discovers `*big.Int` config fields ending in `Block` through reflection. No production edit to `core/forkid` is necessary. Tests show the new field enters the fork checksum and that old/conflicting schedules are rejected after activation. Standard EIP-2124 intentionally tolerates differences in future schedules before activation; the test preserves that behavior rather than claiming immediate pre-fork separation.

The hand-written config compatibility list now includes the ZCU schedule. Introducing, removing, or moving an already-reached activation reports a conflict and rewind point; compatible future edits and identical schedules remain accepted. This uses existing Geth behavior, not a new production migration plan. Operators must not reinitialize or alter a live database from this review recipe.

## Tests and real importing-path rehearsal

- All six affected Go packages passed: `params`, `core/forkid`, `consensus/scrypt`, `miner`, `eth`, `core`.
- The standalone patch was dry-run/applied to another checksum-verified extraction; all fourteen resulting files match the tested source exactly, and all six packages passed again.
- Ten Python delivery tests passed: seven historical hold tests and three new checksum/untrusted-archive/rehearsal-mode checks. Shell syntax checks passed.
- The new source-only recipe was executed against the pinned archive in a fresh private temporary directory; it never installs or publishes a binary.
- The explicit real Scrypt private rehearsal passed in **231.43 seconds**. Its normal default-suite skip is opt-in only; the real run was explicitly enabled and passed, not skipped.

The private chain uses ID 31273 and a test-only activation at block 2. It exercises the production `CreateAuxBlock` → `SubmitAuxBlock` → miner result loop → canonical write/import acknowledgement. A second independent in-memory chain imports each actual block with `InsertChain`, real Scrypt consensus validation, matching tips, and exact reward-balance readback.

| Private block | Target interval | Reward destination | Independent matching tip |
| --- | --- | --- | --- |
| 1 | 180 seconds | Existing wallet | `0x0b756b3c0cef20a7bb6ccdd726e3c47b39e61da6ee8d6feaaee20c646671515a` |
| 2 | 30 seconds | Proposed new wallet | `0xd3abf66e281b5eab7c906c366032f90ccb0a9f89e811b96d98969426ef07a113` |
| 3 | 30 seconds | Proposed new wallet | `0x81e1848a87593ee1cc296b034fb64e344b31b9cc729166bf8eaabce3ca8a853e` |

Malformed pool proof submissions were rejected. Block 1 credited exactly 212 ZCU to the old wallet; blocks 2 and 3 each credited exactly 35.33333333 ZCU to the proposed new wallet. All real proofs used floor difficulty 1; the higher-difficulty startup arithmetic is tested separately by exact vectors and simulations.

**Limits:** this is a synthetic single-commitment parent coinbase encoded in the Yiimp wire format, not the live Yiimp/stratum process. It does not certify actual production pool payload variations, high-difficulty economics, certificate compatibility, full mainnet sync, peer connectivity, exploit remediation, or fleet rollout. No existing node, pool, wallet, public peer, or RPC credential was used.

## Reproduce privately

Use the recorded Go 1.21.13 Linux/amd64 toolchain for reproduction only; it is not a current production toolchain security recommendation. Obtain the base archive from:

`https://codeload.github.com/blockchainmint1/hme-zcu-geth/tar.gz/a877cbb27062ff7f42f8336075a911d1dc18ed4b`

The source archive must hash to `e1256e2efae09fd3139290ecab3182109e83ab3281031d8d2bb0d6c4fb44debb`; the recipe refuses any other file before creating its scratch directory. Codeload archive top-level naming may differ between repository names: use the recorded original `blockchainmint1/zcu-geth` URL if a downloaded archive does not match, rather than changing the trusted checksum.

```bash
# Set these to your local pinned archive and recorded Go toolchain.
export ZCU_REVIEW_SOURCE_ARCHIVE=/tmp/zcu-a877.tar.gz
export ZCU_REVIEW_GO=/tmp/go1.21.13/bin/go
bash public/install/zcu-review1-tests.sh

# Optional CPU-intensive real import rehearsal, isolated from all live nodes.
ZCU_PRIVATE_REHEARSAL=1 bash public/install/zcu-review1-tests.sh
```

In the GitHub review package, use `ZCU_REVIEW_PATCH` for the adjacent `zcu-review1.patch`, and run the adjacent `run-tests.sh`. No root privileges or service restart are required. Dependencies may be fetched by Go; all compilation outputs remain in private temporary/cache paths.

## Outstanding release gates

1. Auditor review of this exact replacement patch and source provenance.
2. Owner selection and compatibility-tested fixes for certificate and duplicate-child AuxPoW issues, plus evaluation of remaining audit findings.
3. Real Yiimp process/payload and operator confirmation-policy rehearsal; high-difficulty and adversarial LWMA review.
4. Historical mainnet validation, deployment-specific config migration, updated fleet plan, and a **new, separately approved future activation**.
5. Candidate-specific third-party sign-off before any merge intended for release, public release, or live rollout.

Part of the [honest.money ecosystem](https://honest.money) · [Terms](https://honest.money/terms) · [Privacy](https://honest.money/privacy) · [Manifesto](https://honest.money/manifesto)