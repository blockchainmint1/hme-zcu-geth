# ZCU review2 — independent approval record

**Nov 29, 2026 — code baseline approved; release and activation remain on hold.**

## Decision and immutable identifiers

The third-party auditor approved **review2 as the code baseline for a release
candidate**. This is not approval to merge, deploy, choose an activation height,
or restart the pool.

- Repository: `blockchainmint1/hme-zcu-geth`
- Approved review commit: `6a857f8043510a78de77774c546c83623e5aa224`
- Draft evidence PR: https://github.com/blockchainmint1/hme-zcu-geth/pull/1
- Base commit: `a877cbb27062ff7f42f8336075a911d1dc18ed4b`
- Canonical patch: `public/patches/zcu-review2.patch` (workspace copy)
- Verified patch SHA-256: `d59f58d0fb267deb94b4ee05b43f9b06b0cbba76f8519ac13faefcbf4d24e8fd`
- Proposed wallet: `0xa17442A688d38875063F46FD3ae2BA2f2e4A8C82`
- Proposed reward: exactly `35333333330000000000` wei, or 35.33333333 ZCU
- Proposed target spacing: 30 seconds, replacing 180 seconds
- Activation: **none scheduled; withdrawn block 68,920 must not be used**

The workspace patch fingerprint and the repository review-tree commit were
checked while recording this approval. The independent test results below are
the auditor's reported evidence, not tests rerun in the delivery workspace
during this review.

## Independent evidence reported by the auditor

1. The compressed and uncompressed package checksums matched, and the 34-path
   patch applied cleanly to the base.
2. All nine affected Go packages passed tests and `go vet` under Go 1.21.13. The
   private real-Scrypt rehearsal passed with configured 7 ZCU rewards.
3. The auditor fetched and imported all **68,487 mainnet blocks** with full
   consensus verification. The resulting tip matched both public nodes.
   Repeating the import with a future schedule at block 100,000 produced the
   identical tip, demonstrating unchanged historical validation in that rehearsal.
4. All **68,486 historical mined blocks** passed the new
   single-positioned-commitment rule. The largest observed AuxPoW `extraData` was
   749 bytes, below the future 8 KiB cap; no historical proof had multiple
   commitments.
5. Direct probes rejected duplicate and misplaced commitments after activation
   while retaining legacy behavior before activation.
6. Both networking backports matched their upstream changes. The auditor
   confirmed the zero-count header-request underflow existed in this base and
   could otherwise request the entire header chain.
7. Certificate gating was absent, while old certificate flags remained accepted
   and ignored for startup compatibility.

This closes the exact-patch code-review gate and the historical
import/payload-compatibility gate. It does not replace running the actual Yiimp
process or an open two-node peer rehearsal.

## Non-blocking remarks — disposition

- **Exact reward integer:** accepted as a release-runbook requirement. Write
  `35333333330000000000` directly as a decimal JSON integer. Do not pass it
  through floating-point tools. Verify the stored value through
  `admin.nodeInfo` after every genesis initialization.
- **Serialized zero address:** no change required; validation treats an unset
  wallet as absent.
- **Integer activation divisor:** no change required for the proposed
  180-to-30-second transition, which divides exactly by six.
- **Bootstrap certificate cleanup:** not applicable to the selected
  `hme-zcu-geth` review tree at commit `6a857f80`. Its recursive repository tree
  contains no `zcu-mainnet/` paths and no tracked PEM/key/certificate files. Do
  not invent a cleanup commit for artifacts that are not in this repository.
  Re-check any separately sourced operator bundle before release.
- **Old-wallet balance:** the auditor observed about 829,983 ZCU remaining at
  block 68,486 against 14,519,032 ZCU minted to the old wallet, with the
  difference transferred out. This is attributed auditor evidence and is
  consistent with the owner's custody/accounting confirmation; it is not a new
  independently queried balance in the delivery workspace.

## Owner confirmations recorded

| Item | Confirmed | Detail |
| :--- | :--- | :--- |
| Destination wallet | Nov 29, 2026 at 03:48 UTC | `0xa17442A688d38875063F46FD3ae2BA2f2e4A8C82` matches the wallet the owner controls, character by character. Closes the exact-address checklist item; does not schedule activation. |
| Old mining wallet | Nov 29, 2026 at 03:16 UTC | Controlled, and its approximately 14.5 million ZCU historical mining balance is accounted for. No keys or funds were requested or moved. |
| Network access model | Nov 29, 2026 at 03:18 UTC | Open public peering selected; certificate gating removed rather than rotated. |

## Scope boundary

No live node, pool, stratum, explorer, wallet, DNS, production configuration,
release, or funds were changed while recording this approval. Broader dependency
modernization, custody hardening, and optional solo-sealing recovery remain
separate follow-up work, not silently claimed as completed by this approval.

---

Part of the [honest.money ecosystem](https://honest.money) ·
[Terms](https://honest.money/terms) ·
[Privacy](https://honest.money/privacy) ·
[Manifesto](https://honest.money/manifesto)
