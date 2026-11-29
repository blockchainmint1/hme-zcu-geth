# Ubuntu 24.04 EC2 peer rehearsal v2 — test-only correction

Owner log: both nodes connected without certificates, mined and synchronized block 1, then failed at block 2 after the seven-minute CPU-proof allowance; total 588.55 seconds, exit 1. No activation checks passed on this EC2 run.

The script extracts pinned merged main a73df0087d8175b743e42a71a3b95533cea1f7fc and verifies source archive SHA-256 95636ee30bbfc205aebb7264564783e2bc52ee2001b3134193c822277e6f0254. It changes exactly one TEST helper line: seven to twenty minutes per real Scrypt proof. Whole test: 75 minutes. Original and modified test-file checksums are enforced. No consensus target, difficulty, reward, proof check, nonce cap, peer assertion or production file changes.

Visible owner-only persistent logs and cleanup of read-only Go module files preserve failure status. An exclusive lock prevents overlapping v2 runs. All three real proofs, matching tips, production downloader and independent test wallet/reward readback remain required.

This is evidence-branch preparation, not a main merge, release, activation or actual Yiimp test. Live services, binaries, data, firewall and security groups stay untouched. EC2 v2 result remains pending the owner rerun; CPU credits/capacity were not measured. A longer allowance is not a guaranteed pass or auditor sign-off.
