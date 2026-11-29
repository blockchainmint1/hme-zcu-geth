# ZCU — auditor review only

Part of the [Honest Money Ecosystem](https://honest.money), alongside TXC and ISK.

Owner-selected source repository: blockchainmint1/hme-zcu-geth. Base commit: a877cbb27062ff7f42f8336075a911d1dc18ed4b. Prepared workspace evidence commit: 80e9fc504bf006f86e89b76fe1beb0f155aa40f9.

## STOP — no activation scheduled

All network updates remain on hold. Block 68,920 and its date estimate are withdrawn. This branch adds only review artifacts; no active Go source, workflow, release, tag or production configuration is changed. The archived build script exits with status 1 before any download or package operation. Do not remove that guard or deploy this historical patch.

## What is here

- Byte-identical combined candidate patch, including Go regression tests: proposed reward wallet 0xa17442a688d38875063f46fd3ae2ba2f2e4a8c82, 30-second target, 35.33333333 ZCU reward, and 60-block LWMA-1.
- Disabled isolated build recipe and seven Python delivery tests.
- Full audit compatibility assessment and independently reproduced probe results.
- SHA256SUMS for exact-file verification.

## Important distinction

These are previously prepared candidate changes, NOT completed fixes for the new audit findings. Certificate acceptance and duplicate-child AuxPoW defects remain unresolved; the candidate has a reproduced lagged-timestamp LWMA startup issue. Proposed remediations await owner selection and regression testing. Passing exploit probes confirm defects, not security. Passing local candidate tests do not prove actual pool block acceptance or fleet safety. See audit-assessment.md for precise findings and limitations.

The original auditor probes were run unmodified in an isolated temporary checkout; they are not installed as permanent tests here, consistent with the supplied probe README. The candidate Go tests are embedded in the patch.

## Review checks

From this directory:

```sh
sha256sum -c SHA256SUMS
python3 -m unittest discover -s public/patches/tests -p test_zcu_mainnet_upgrade.py
bash -n public/install/zcu-build-68920.sh
```

Seven delivery tests reran successfully on Nov 29, 2026. The script execution test confirmed exit 1. These verify packaging and the hold, not remediation.

## Before any release

Agree on fixes, implement failing-then-passing regressions, preserve historical consensus, verify certificate migration and real Yiimp proofs, run two-node sync/pool rehearsals, obtain candidate-specific audit approval, select a NEW future activation height, then separately authorize rollout. Do not change stratum or other coin services.

## Historical connection failure

The assessment preserves the earlier OAuth organization-policy refusal as historical evidence. This new review delivery uses the newly configured hme-zcu-geth connection instead.
