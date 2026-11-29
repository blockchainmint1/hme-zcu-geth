# ZCU fresh Ubuntu 24.04 EC2 preparation confirmed

**Date:** November 29, 2026  
**Status:** owner-reported preparation succeeded; two-node EC2 rehearsal supplied, replacement Yiimp installation not ready

## Owner-reported result

Bobby ran the checksum-verified setup script on the fresh rehearsal server and pasted its successful final output. The server reported:

| Item | Reported value |
| --- | --- |
| Binary version | `1.10.26-zcu-review2` |
| Architecture | `amd64` |
| Go toolchain | `go1.21.13` |
| Operating system | Linux |
| Binary | `/opt/zcu-rehearsal/bin/geth-zcu-review3` |
| Merged source commit | `a73df0087d8175b743e42a71a3b95533cea1f7fc` |

The reported source commit exactly matches protected `main` in `blockchainmint1/hme-zcu-geth`. GitHub reports that branch remains protected. The version label intentionally remains `1.10.26-zcu-review2`; the filename distinguishes the merged review3 rehearsal binary.

The setup output confirms that it created or changed no Yiimp configuration, live-chain data, node service, firewall rule or port. This is owner-supplied terminal evidence, not independent shell access to the EC2 instance.

## Next non-pool gate

`public/install/zcu-ec2-peer-rehearsal.sh` runs the existing `TestZCUUpgradeOpenPeerSyncRehearsal` from a fresh extraction of the pinned, checksum-verified merged archive. It:

- requires Ubuntu 24.04 on x86_64 and the previously prepared toolchain/archive;
- creates a unique temporary work directory under `/opt/zcu-rehearsal/work`;
- starts two independent in-process nodes with separate temporary data directories;
- uses real loopback TCP peering without authentication certificates;
- mines three real Scrypt AuxPoW blocks across a test-only activation;
- requires the follower to synchronize through the production downloader and independently verify the payout and reward switch;
- removes its temporary work directory on exit;
- installs nothing, starts no persistent service, opens no firewall/security-group port, and touches no production chain or pool.

This proves the merged source's two-node behavior on the owner's Ubuntu 24.04 machine once Bobby returns its successful output. It does not prove internet security-group reachability or Yiimp compatibility.

## HME Pool coordination and Yiimp dependency

At Bobby's direction, the separate **HME Pool** project was inspected read-only at snapshot commit `a98fcc4c`. The replacement source is present there:

- `infra/yiimp/upstream/` — immutable public tpruvot Yiimp baseline at commit `52f68f8`;
- `infra/yiimp/hme/` — immutable June 4, 2026 customized comparison baseline, not blanket deployment approval;
- `infra/yiimp/patches/` — five repository-first stratum patches for the clean rebuild;
- `infra/new-box/stratum-build.sh` — isolated build-only path that refuses an existing production stratum and does not configure or start mining.

The pool project's current checklist explicitly says **only LTC and DOGE are being prepared on the new host; TXC and ISK remain held, and ZCU stays separate and last**. Bobby also confirmed the new Yiimp installation is not ready to rehearse. Accordingly, no Yiimp installation or ZCU pool rehearsal should be attempted yet.

The reviewed five-patch set adds ZCU to an RPC-mode source allowlist only. Two older compatibility patches remain under `zcu-yiimp-patch/`, but they are not part of that reviewed new-host set and include obsolete live-server patch/restart commands. They must not be run on the fresh server or production. Any future ZCU integration belongs in the HME Pool project with its own exact-source audit and isolated activation gates.

No production secrets, live chain data, old-host files or pool configuration were copied to the disposable server.

## Evidence wording note

The merged test configures a custom post-activation reward of **7 ZCU per block**, so blocks 2 and 3 pay **14 ZCU total** to the test wallet. Its existing final log line says "14.00000000 ZCU each"; that is a test-log wording error, not the asserted balance or production reward. The balance assertion checks 14 ZCU total. Production economics remain 35.33333333 ZCU only when explicitly configured for a future activation; no mainnet activation is scheduled.

## Remaining production gates

1. Run the actual replacement Yiimp ZCU process against an isolated test chain across a low activation.
2. Verify merged-mining submission, stale-work handling, payout address, reward and difficulty transition.
3. Separately verify real network/security-group reachability for the open public network.
4. Coordinate the reviewed binary and amended-genesis initialization across every active node and the replacement pool.
5. Use height-aware confirmations: 20 before activation and approximately 120 from activation, not sixfold early under 180-second blocks.
6. Obtain final auditor sign-off before choosing an activation or deploying anything.

No activation is scheduled. Withdrawn block 68,920 remains unused.
