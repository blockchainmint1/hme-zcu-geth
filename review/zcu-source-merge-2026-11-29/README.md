# ZCU review3 source merge and fresh EC2 rehearsal

**Date:** November 29, 2026  
**Status:** tested source merged; no tag, release, deployment or activation

## Owner decisions

- The current HME Yiimp pool runs Ubuntu 22.04 and is being rebuilt because of a Yiimp incident.
- The replacement pool will run Ubuntu 24.04; fresh ZCU rehearsals therefore target Ubuntu 24.04.
- The former node-omni EC2 machine was terminated and must not be treated as available.
- Bobby will create the fresh EC2 rehearsal server himself.
- Bobby explicitly approved merging the real source changes into the protected main branch.

## Protected source integration

| Item | Value |
| --- | --- |
| Repository | `blockchainmint1/hme-zcu-geth` |
| Evidence-only draft | PR #1; not the source integration mechanism |
| Source pull request | [PR #2](https://github.com/blockchainmint1/hme-zcu-geth/pull/2) |
| Source commit | `089f680d9807906891e554f21f761cc4abb92298` |
| Merged main commit | `a73df0087d8175b743e42a71a3b95533cea1f7fc` |
| Merged tree | `e084362c24869167f429ac64f420d3d6edc6b4dc` |
| Source archive SHA-256 | `95636ee30bbfc205aebb7264564783e2bc52ee2001b3134193c822277e6f0254` |
| Review3 patch SHA-256 | `b5c2f95e95a9240894d7feb2a6adb0fec0819e8ade6c9da2081cb804ddfddcbb` |

The source PR applied the exact 35-path review3 tree to main. Branch protection remained enabled and the normal pull-request merge endpoint succeeded; no protection was bypassed.

The downloaded archive of merged commit `a73df008` was compared recursively with the tested reconstruction and matched byte-for-byte. Nine Go packages, `go vet`, and a fresh `./cmd/geth` build then passed from the merged archive. The binary identifies itself as `1.10.26-zcu-review2`, built with Go 1.21.13 on Linux/amd64.

## Safety boundary

No mainnet activation is scheduled. The upgrade remains disabled unless a chain configuration supplies a valid activation and all economics. The merge did not install a binary, restart a service, alter a node or pool, change stratum, open a port, tag a release, or deploy anything.

## Fresh EC2 settings

Use these settings for the disposable rehearsal server:

- **Name:** `zcu-review3-rehearsal`
- **Image:** Ubuntu Server 24.04 LTS, 64-bit x86
- **Instance:** `t3.large` (2 vCPU, 8 GiB RAM), recommended for compiling ZCU plus an isolated Yiimp rehearsal
- **Disk:** 100 GiB gp3
- **Public IP:** enabled for direct downloads and EC2 Instance Connect; no NAT gateway is needed for this single temporary machine
- **Inbound:** TCP 22 from **My IP** only
- **Do not open:** ZCU P2P, RPC, explorer, web or stratum ports during initial preparation
- **Outbound:** normal outbound internet access for pinned source/toolchain downloads

Approximate US East (N. Virginia) on-demand cost if left running continuously: about $60/month for `t3.large`, $8/month for 100 GiB gp3, and $3.65/month for a public IPv4 address—roughly $72/month total. Prices vary by region and time; stop or terminate the disposable machine when finished to avoid ongoing charges.

## Setup

`public/install/zcu-ec2-rehearsal-setup.sh` verifies Ubuntu 24.04 on x86_64, installs only build prerequisites, verifies the official Go 1.21.13 archive, downloads and checksum-verifies the exact merged source, runs the nine-package tests plus vet, and builds the binary under `/opt/zcu-rehearsal`.

It does **not** install Yiimp or create any node service. The real Yiimp rehearsal requires the replacement pool's actual source and configuration layout; those have not been supplied or inventoried, so no pool paths or installation steps have been invented.

## Remaining gates

1. Bobby creates the fresh Ubuntu 24.04 EC2 machine and runs the verified setup script.
2. Inventory the replacement Yiimp software without copying production secrets into the test machine.
3. Run the actual Yiimp ZCU process against an isolated test chain across a low activation.
4. Repeat the public two-node rehearsal on Ubuntu 24.04 and verify network/security-group reachability separately.
5. Coordinate binary plus amended-genesis initialization across every active node and the replacement pool.
6. Raise pool/explorer confirmations to 20 before activation and approximately 120 from activation, height-aware—not sixfold early under 180-second blocks.
7. Obtain final auditor sign-off on the merged commit and operational runbook before choosing any activation height.
