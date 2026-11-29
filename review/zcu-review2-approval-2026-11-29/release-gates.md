# ZCU release gates — operational runbook

Every gate below must pass before any ZCU node or pool process is upgraded.
Code approval alone does not authorize rollout.

## 1. Owner wallet verification — complete

Bobby explicitly confirmed at **03:48 UTC on Nov 29, 2026** that the full EIP-55
destination `0xa17442A688d38875063F46FD3ae2BA2f2e4A8C82` exactly matches the
wallet he controls, character by character. This closes the exact-address
checklist item; it does not schedule activation or authorize deployment.

## 2. Actual Yiimp process rehearsal — open

Run the real pool ZCU process against an isolated test chain across a low
configured activation. Exercise actual `CreateAuxBlock`/`SubmitAuxBlock`
traffic, duplicate submission behavior, stale work, and independent block
import. Confirm old and new wallet/reward/spacing behavior at the boundary.
**Do not restart or reconfigure the production pool or stratum for this
rehearsal.**

Historical payload compatibility is already approved; live-process compatibility
is still open.

## 3. Open public two-node synchronization — open

Start two isolated review2 nodes without certificate credentials, establish an
ordinary public devp2p connection, and synchronize the chain. Include one
legacy-configuration startup with stale certificate flags to prove they are
ignored. The auditor's full import proves historical consensus compatibility,
but not live peer negotiation.

## 4. Pool and explorer confirmation policy — open

Preserve the existing approximately 60-minute wait: 20 blocks at 180 seconds
before activation, 120 blocks at 30 seconds after activation.

**Do not switch to 120 blocks days early.** Under the current 180-second cadence
that would temporarily create an approximately six-hour wait. Prefer a
height-aware policy (20 before activation, 120 from activation); if the operator
software cannot do that, coordinate the cutover with activation and document the
operational risk. No geth constant can enforce external pool/explorer policy.

## 5. Integrate the approved source and reproduce the release — open

Draft PR #1 is an evidence package; it does **not** apply the 34 source changes
to `main`. Merging that evidence PR alone would not produce an upgraded node.

After the operational rehearsals and explicit merge approval, create a
source-integration branch by applying the exact approved patch to `a877cbb2`,
verify the resulting 34 paths and hash, obtain review of the integration diff,
and merge without bypassing protections. Build the release from that merged
source commit and independently reproduce its checksum. Do not build a release
merely from the review-artifact commit.

## 6. Coordinated binary and genesis rollout — open

Inventory and upgrade all six expected processes: node1, node2, node3,
`rpc.zerochill.com`, `node-zcu.honest.money`, and the pool's ZCU process.
Preserve wallets, data directories, service identities, and unrelated
coins/stratum.

Each process needs **both** the reviewed binary and `geth init` using the amended
genesis. Back up configuration first and rehearse the exact migration. Verify
matching chain ID, genesis hash, `zcuUpgradeBlock`, coinbase, exact reward
integer, and target spacing through `admin.nodeInfo`. A binary-only or
genesis-only upgrade risks a fork.

## 7. Activation and postponement — open

Choose a new height only after the preceding gates and final sign-off. Leave at
least 72 hours after the last node upgrade, calculate the height from the
then-current tip and observed pre-activation cadence, and prepare a reviewed
postponement binary before announcing it. Do not reuse 68,920 or its withdrawn
date estimate.

After activation, verify the last legacy block, first upgraded block, one shared
tip, first payment to the new wallet, exact reward, 30-second target behavior,
stable LWMA startup, and healthy peer/pool/explorer operation.

## Separate follow-up work

Broader dependency modernization, custody hardening, and optional solo-sealing
recovery are not part of this release and were not claimed as completed by the
code approval.

---

Part of the [honest.money ecosystem](https://honest.money) ·
[Terms](https://honest.money/terms) ·
[Privacy](https://honest.money/privacy) ·
[Manifesto](https://honest.money/manifesto)
