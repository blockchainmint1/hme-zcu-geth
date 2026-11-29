<div align="center">

# ZERO CHILL UNITS

### ZCU · Ethereum-compatible execution. Scrypt-powered consensus.

**The ZCU chain client for the Honest Money Ecosystem.**

[![EVM compatible](https://img.shields.io/badge/Execution-EVM-16876A?style=flat-square)](https://zerochill.com/build)
[![Scrypt AuxPoW](https://img.shields.io/badge/Consensus-Scrypt%20%2B%20AuxPoW-30363D?style=flat-square)](#how-zcu-fits-together)
[![Chain ID](https://img.shields.io/badge/Mainnet-90031273-1976D2?style=flat-square)](#mainnet-at-a-glance)
[![Source merged](https://img.shields.io/badge/Review3%20source-MERGED-16876A?style=flat-square)](#development-status--read-this-first)
[![No activation](https://img.shields.io/badge/Mainnet%20activation-NOT%20SCHEDULED-B42318?style=flat-square)](#development-status--read-this-first)

[Developer hub](https://zerochill.com/build) · [Block explorer](https://mempool.zerochill.com) · [Chain documentation](https://core.honest.money/chains/zcu) · [Merged source PR](https://github.com/blockchainmint1/hme-zcu-geth/pull/2)

</div>

---

## Familiar tools. A different foundation.

**Zero Chill Units (ZCU)** is a go-ethereum-derived blockchain combining Ethereum-compatible accounts and smart-contract execution with **Scrypt proof-of-work and AuxPoW merged mining**. ZCU is the native currency used for transaction fees.

Developers can work with Ethereum-style `0x` addresses, Solidity, JSON-RPC, and familiar EVM tooling. Node and pool operators work with ZCU-specific consensus, reward rules, open public peering, and mining RPC extensions—not Ethereum's production consensus.

This repository is the owner-selected home for **ZCU chain development, source review, and reproducible audit evidence**. It belongs to the broader [Honest Money Ecosystem](https://honest.money): our networks, coins, wallets, explorers, and tools working toward honest money.

> [!IMPORTANT]
> **An EVM-compatible chain is not an Ethereum node.** Use ZCU's chain identity, genesis, consensus rules, and reviewed operating instructions. Do not substitute an upstream Ethereum Geth binary for this client.

## Development status — read this first

> [!WARNING]
> **The audited review3 source is merged, but no mainnet activation is scheduled and no production rollout is approved.**
> The former block **68,920** target and its date estimate remain withdrawn. Merging source is not a release, deployment, or activation.

| Workstream | Current status |
| :--- | :--- |
| Original source baseline | Geth-derived 1.10.26 code; baseline commit `a877cbb27062ff7f42f8336075a911d1dc18ed4b` |
| Merged source | Protected PR #2 merged review3 at main commit `a73df0087d8175b743e42a71a3b95533cea1f7fc` |
| Combined network candidate | Per-chain wallet/reward/spacing configuration, padded LWMA-1, single-child commitments, and bounded header data |
| Network access decision | **Open public peering** selected by the owner; certificate gating removed and legacy certificate flags ignored |
| Verification | Nine-package tests, vet, merged-source byte comparison, fresh binary build, real private Scrypt imports, full historical replay, and open two-node sync all passed |
| Release and rollout | **On hold**; fresh Ubuntu 24.04 Yiimp rehearsal, height-aware confirmations, coordinated fleet/genesis migration, and final operational sign-off remain |

Do **not** deploy from this branch or infer activation approval from the source merge. Passing tests does not establish live-pool compatibility or production readiness.

### For the auditor

Start with **[merged source PR #2](https://github.com/blockchainmint1/hme-zcu-geth/pull/2)**, the **[source-merge and fresh-EC2 package](https://github.com/blockchainmint1/hme-zcu-geth/tree/review/zcu-audit-hold-2026-11-29/review/zcu-source-merge-2026-11-29)**, and the historical **[review2 package](https://github.com/blockchainmint1/hme-zcu-geth/tree/review/zcu-audit-hold-2026-11-29/review/zcu-review2-2026-11-29)**.

Review2 contains the standalone tested patch, checksum-pinned reproduction scripts, detailed audit response, private real-proof evidence, and checksums. It supersedes review1 and applies directly to base commit `a877cbb27062ff7f42f8336075a911d1dc18ed4b`. Earlier packages remain immutable historical evidence.

[Approval record](https://github.com/blockchainmint1/hme-zcu-geth/tree/review/zcu-audit-hold-2026-11-29/review/zcu-review2-approval-2026-11-29) documents the independent sign-off, the owner's exact wallet confirmation, and the remaining release gates.

**[review3 package](https://github.com/blockchainmint1/hme-zcu-geth/tree/review/zcu-audit-hold-2026-11-29/review/zcu-review3-2026-11-29)** adds the live two-node peer and sync rehearsal on top of the approved review2 code: two independent nodes peered with no authentication certificate configured on either side, the follower synced through the production downloader, and the wallet and reward switch verified independently across activation. The patch is a 35-path superset of review2 and still applies directly to base commit `a877cbb27062ff7f42f8336075a911d1dc18ed4b`.

**Prior review commits:** [`ec09e6ad`](https://github.com/blockchainmint1/hme-zcu-geth/commit/ec09e6ad014f872f1fb5382b00d8f505abd08d1d) (historical evidence) and [`cb3ed5d`](https://github.com/blockchainmint1/hme-zcu-geth/commit/cb3ed5dae062fbada3f4bf4652d4f6e26ba3f252) (startup/scheduling pass).

---

## Mainnet at a glance

| Setting | ZCU mainnet |
| :--- | :--- |
| Network | Zero Chill Units Mainnet |
| Native currency | **ZCU**, 18 decimals |
| Chain ID / network ID | **90031273** · `0x55dc4a9` |
| Execution | Ethereum Virtual Machine |
| Consensus | Scrypt PoW with AuxPoW merged-mining support |
| Existing target block interval | **180 seconds** · actual arrival times vary |
| Existing block reward | **212 ZCU** |
| Existing difficulty schedule | **40-block** retarget interval |
| Node-to-node port | **31347**; discovery settings depend on the reviewed node configuration |
| Public RPC | [`https://node-zcu.honest.money`](https://node-zcu.honest.money) |
| Explorer / mempool | [`https://mempool.zerochill.com`](https://mempool.zerochill.com) |

**Canonical genesis hash**

```text
0x5955f084185288486e2917322958294b47e4a94156f4d02bbb918dfdadcd515a
```

Chain ID and genesis were read back from the public RPC on **November 29, 2026**. The links above match the official [ZCU developer hub](https://zerochill.com/build). Baseline economic values describe the existing source rules, not the withdrawn candidate. Public endpoint availability is not guaranteed by this README.

### Proposed changes are not current settings

| Parameter | Existing rules | Archived proposal — on hold |
| :--- | :--- | :--- |
| Required reward destination | Existing fixed destination | `0xa17442a688d38875063f46fd3ae2ba2f2e4a8c82` |
| Target interval | 180 seconds | 30 seconds |
| Reward per block | 212 ZCU | 35.33333333 ZCU |
| Difficulty adjustment | Every 40 blocks | Per-block LWMA-1, 60-block window |
| Activation | Existing rules | **No activation scheduled** |

The proposed reward rounds one-sixth down: at the target cadence, expected issuance is **0.0000096 ZCU/day lower** than the existing **101,760 ZCU/day**, not higher. These are target-based calculations, not a prediction of observed daily production. The proposal remains subject to revision and audit.

## How ZCU fits together

```mermaid
flowchart LR
    Wallets[Wallets and applications] --> RPC[Wallet-safe ZCU JSON-RPC]
    RPC --> Nodes[ZCU nodes]
    Nodes --> EVM[EVM execution and ZCU state]
    Nodes --> Explorer[Explorer and mempool indexing]
    Explorer --> Wallets
    Parent[Scrypt parent-chain work] --> Pool[Merged-mining pool]
    Pool --> Aux[ZCU AuxPoW submission]
    Aux --> Nodes
```

- **Wallets and applications** use EVM-compatible calls for balances, transactions, and contracts.
- **Explorers and mempool services** answer indexed history and common network queries without making every app scan a node.
- **Nodes** execute transactions and enforce ZCU's consensus and reward rules.
- **Mining pools** use ZCU's custom AuxPoW interfaces; those interfaces are not ordinary wallet APIs.

For the wider integration policy, see **[how Honest Money apps should talk to the network](https://core.honest.money/chains/integration)**.

## Connect a wallet or application

Use this custom network in an EVM-compatible wallet such as MetaMask or Rabby:

```text
Network name:       Zero Chill Units Mainnet
RPC URL:            https://node-zcu.honest.money
Chain ID:           90031273
Currency symbol:    ZCU
Block explorer:     https://mempool.zerochill.com
```

For applications, the same RPC can be used with Ethereum-compatible libraries such as ethers or viem. Verify the network before signing or broadcasting transactions. Keep signing keys in the wallet or a properly protected signing service—never in this repository.

<details>
<summary><strong>Read-only connection checks</strong></summary>

```bash
# Expected chain ID: 0x55dc4a9
curl -sS https://node-zcu.honest.money \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"eth_chainId","params":[]}'

# Compare result.hash with the canonical genesis above.
curl -sS https://node-zcu.honest.money \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":2,"method":"eth_getBlockByNumber","params":["0x0",false]}'
```

These calls do not submit transactions or change node settings. A matching identity is not a substitute for checking endpoint health and trust.

</details>

## Build and review source

**Use a disposable development environment, not a live node or the mining pool.** Compilation is not installation or deployment approval.

The existing candidate was tested on Linux x86_64 with **Go 1.21.13** and a C build toolchain. That is a historical reproduction environment, not a claim that this old Go release is a current security recommendation. Toolchain modernization requires compatibility testing with this older Geth base.

From the **repository root**—there is no `source/` wrapper:

```bash
make geth
./build/bin/geth version

# Focused source tests; allow time for consensus/miner packages.
go test ./consensus/scrypt ./miner ./eth ./core ./params
```

The output is `build/bin/geth`. Do not copy it into a production service or initialize a production data directory based on this README. Use reviewed genesis, open-peer, and service configuration from the [developer hub](https://zerochill.com/build) and [chain documentation](https://core.honest.money/chains/zcu). Review2 ignores the obsolete `zcu.rootkey` and `zcu.authkey` certificate flags so legacy configurations do not restrict public peering.

### Source map

| Directory | Responsibility |
| :--- | :--- |
| `cmd/geth/` | Client command-line entry point |
| `consensus/scrypt/` | Scrypt consensus and AuxPoW interfaces |
| `core/` · `params/` | Chain state, validation, and network parameters |
| `eth/` · `miner/` | Ethereum-compatible services and mining integration |
| `p2p/` · `node/` · `rpc/` | Peer transport, node lifecycle, and RPC |
| `accounts/` · `signer/` | Account and signing infrastructure |
| `tests/` · `docs/` | Test support and technical documentation |
| `review/` on the review branch | Archived candidate and auditor evidence—not active consensus code |

### Pool integration

```text
scrypt_createAuxBlock
scrypt_submitAuxBlock
```

AuxPoW markers include `ZCUAUX1` and `ZCUAUXCOMMIT`. After a configured review2 activation, exactly one positioned child commitment is required and proofs are capped at 8 KiB; historical blocks keep their original rules. Any change to proof parsing or difficulty must still be tested against actual Yiimp submissions and historical blocks. Keep pool management private; do not publish mining RPC credentials or change stratum as part of a chain-client update.

## Security and contribution boundaries

- **Review first.** Keep work on a separate branch and use a pull request. Consensus changes require regression cases, historical compatibility, and auditor sign-off before rollout.
- **Keep management private.** Never expose `admin`, `debug`, `personal`, unlocked-account controls, or pool management as public wallet APIs. HTTPS and origin checks alone are not authentication.
- **Keep secrets out of Git.** No wallet seeds, private keys, keystores, node credentials, environment files, or credential-bearing runtime configs.
- **Preserve production.** No data-directory wipe, genesis replacement, daemon swap, or pool restart without a separately reviewed operating plan. Open peering is a review-source decision until the audited rollout; it does not authorize changing live nodes.
- **Do not publish sensitive new exploit details in an issue.** Arrange private disclosure with the repository maintainers. The inherited [`SECURITY.md`](SECURITY.md) describes upstream Ethereum's policy; it is not a ZCU-specific support or release guarantee.

Completed remediation, test evidence, and remaining release gates are recorded in the [review2 audit response](https://github.com/blockchainmint1/hme-zcu-geth/blob/review/zcu-audit-hold-2026-11-29/review/zcu-review2-2026-11-29/audit-response.md). Nothing here claims that ZCU has passed a full production security audit or that every broader resilience and modernization recommendation is complete.

## One ecosystem. Connected tools.

| Network / resource | Where to explore |
| :--- | :--- |
| **ZCU · Zero Chill Units** | [Build on ZCU](https://zerochill.com/build) · [ZCU chain workspace](https://core.honest.money/chains/zcu) |
| **TXC · TEXITcoin** | [TEXITcoin developer resources](https://texitcoin.org/build) · [TXC chain workspace](https://core.honest.money/chains/txc) |
| **ISK · Iskandercoin** | [ISK chain workspace](https://core.honest.money/chains/isk) |
| **Honest Money tools** | [Chain hub](https://core.honest.money/chains) · [Application integration guide](https://core.honest.money/chains/integration) |
| **Ecosystem participation** | [Honest Money](https://honest.money) · [Current ecosystem API reference](https://honest.money/api) |

Building a wallet, explorer, app, or service? Use the current ecosystem reference for member sign-in and other shared services. Honest Money member identity is separate from control of a blockchain signing key.

## License and provenance

ZCU builds on **[go-ethereum](https://github.com/ethereum/go-ethereum)**. Preserve upstream attribution and review [`COPYING`](COPYING), [`COPYING.LESSER`](COPYING.LESSER), and file-level license headers before reuse or distribution. See [`AUTHORS`](AUTHORS) for upstream contributors. This documentation does not replace the applicable source licenses.

---

<div align="center">

**Part of the [honest.money ecosystem](https://honest.money)**

[Terms](https://honest.money/terms) · [Privacy](https://honest.money/privacy) · [Manifesto](https://honest.money/manifesto)

</div>
