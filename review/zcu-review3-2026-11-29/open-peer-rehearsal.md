# Open-peer sync rehearsal result — November 29, 2026

## Verdict

**PASSED in 257.92 seconds.** Certificate-free peering, downloader sync, and the
activation wallet/reward switch all verified between two independent nodes.

## Observed evidence

```
peered without certificates: miner=1 follower=1
mined height 1 with a real Scrypt parent proof
mined height 2 with a real Scrypt parent proof
mined height 3 with a real Scrypt parent proof
follower confirms switch: blocks 2-3 paid 14.00000000 ZCU each to 0x0000000000000000000000000000000000001234
OPEN-PEER SYNC REHEARSAL COMPLETE: certificate-free handshake, downloader sync, activation switch verified. Nothing deployed.
--- PASS: TestZCUUpgradeOpenPeerSyncRehearsal (257.92s)
```

The test then asserted, on the follower side:

- identical tip hash between miner and follower
- both peers still connected after activation, so the parameter checksums agree
- block 1 paid the legacy required coinbase; blocks 2 and 3 paid the configured
  upgrade coinbase
- the upgrade wallet's balance equalled exactly two blocks of the configured
  reward, and the legacy wallet received a non-zero pre-activation reward

## What the test actually exercises

| Step | Path exercised |
| --- | --- |
| Peering | Real TCP sockets, `p2p.Server.AddPeer`, full devp2p handshake, no certificate configured on either side |
| Mining | `scrypt_createAuxBlock` → real Scrypt parent proof → `scrypt_submitAuxBlock` on the miner only |
| Sync | Production `eth` downloader on the follower, independent consensus verification |
| Activation | Configurable `zcuUpgradeBlock` with the per-chain wallet, reward and spacing checksum |

The test is opt-in (`ZCU_PEER_REHEARSAL=1`) and uses only temporary data
directories on `127.0.0.1`. It touches no production node, pool, file or
credential.

## Two configuration details worth recording

Getting the dial to succeed required understanding two limits in the p2p server,
both of which silently refused the connection:

1. The dial budget is `MaxPeers / DialRatio`. With `MaxPeers: 1` that is `0`, so
   a manually added static peer is never dialed at all.
2. The inbound budget is `MaxPeers - (MaxPeers / DialRatio)`. With `DialRatio: 1`
   that is `0`, so every inbound connection is rejected with `too many peers`
   even while the node has no peers.

The test therefore uses `MaxPeers: 2` with `DialRatio: 2`, which leaves one dial
slot and one inbound slot. This matters for the live rollout: a node configured
with a single peer slot and an aggressive dial ratio cannot accept the peering
arrangement this chain depends on.

## Scope of the claim

This is a loopback rehearsal. It proves the handshake, the sync path and the
activation switch. It does **not** prove internet reachability, firewall or
security-group behaviour across the real fleet — that remains part of the
coordinated fleet rehearsal.

## Still outstanding before any activation

1. Real Yiimp ZCU process against an isolated test chain across a low activation.
2. Source integration: apply the approved patch on a branch, review, merge, then
   independently reproduce a release from the merged commit.
3. Coordinated binary plus amended-genesis init across the fleet.
4. Pool and explorer confirmation policy raised to roughly 120 blocks,
   height-aware, coordinated at activation rather than weeks early.
5. Final auditor sign-off on the exact patch and the operational runbook.
