# ZCU review2 — independent approval record

**Nov 29, 2026 · code baseline approved · release and activation still on hold.**

This folder records what the third-party auditor approved, what the owner
confirmed, and what still has to happen before any ZCU node or the pool changes.

## Approved

- **Commit [`6a857f80`](https://github.com/blockchainmint1/hme-zcu-geth/commit/6a857f8043510a78de77774c546c83623e5aa224)**
  is approved as the **code baseline for a release candidate**.
- The exact patch fingerprint matches the workspace copy:
  `d59f58d0fb267deb94b4ee05b43f9b06b0cbba76f8519ac13faefcbf4d24e8fd`.
- All **68,487** historical mainnet blocks were independently imported to tips
  matching both public nodes, with and without a future upgrade schedule.
- All **68,486** historical mined proofs satisfy review2's future
  single-commitment rule; the largest historical AuxPoW `extraData` was 749 bytes.

## Confirmed by the owner

- **Wallet:** `0xa17442A688d38875063F46FD3ae2BA2f2e4A8C82` — Bobby confirmed at
  **03:48 UTC on Nov 29, 2026** that this full EIP-55 address matches the wallet
  he controls, character by character.
- **Old mining wallet:** controlled and its approximately 14.5 million ZCU
  historical mining balance accounted for (confirmed Nov 29 at 03:16 UTC).
- **Network access:** open public peering selected; certificate gating removed.

## Not approved, not done

- **No activation is scheduled.** The former block **68,920** and its date
  estimate stay withdrawn.
- Draft PR #1 is an **evidence package**. Merging it alone does **not** apply the
  34 source changes to `main` and would not produce an upgraded node.
- Still open: the real Yiimp process rehearsal, an open two-node public sync,
  height-aware pool/explorer confirmations (about 120 after activation), a true
  source-integration merge with a release rebuilt from the merged commit, and a
  coordinated binary-plus-genesis rollout across all six ZCU processes.

## Files

| File | Contents |
| :--- | :--- |
| `independent-approval.md` | The approval decision, identifiers, auditor-reported evidence, and disposition of every non-blocking remark |
| `release-gates.md` | The operational runbook: each remaining gate, its pass condition, and the safety warnings |
| `SHA256SUMS` | Fingerprints for the files in this folder |

**Read [release-gates.md](release-gates.md) before touching any live system.**
Nothing in this folder authorizes a merge, install, restart, stratum change, or
activation.

---

Part of the [honest.money ecosystem](https://honest.money) ·
[Terms](https://honest.money/terms) ·
[Privacy](https://honest.money/privacy) ·
[Manifesto](https://honest.money/manifesto)
