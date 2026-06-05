# ZCU Display-Order Parent Work Validation - 2026-05-23

Yiimp diagnostic test showed ZCU AuxPoW parent hashes satisfy the target in Litecoin/Yiimp display byte order, not raw scrypt output order.

Observed from Yiimp ZCU raw-gate diagnostic:
- raw_meets=0
- display_meets=89
- display_only=89
- raw_meets_now=0
- display_meets_now=1

Therefore verifyAuxPoWParentWork must compare byte-reversed/display-order scrypt hash against the ZCU target. Otherwise valid merged-mining parent work is rejected as:
scrypt: invalid auxpow parent work

Built candidate:
e68b892019f6b4a6c6b8db35a17fa6f05a116c1e3ea2d9acf20f7492736e012d
/root/backups/zcu-geth-display-parentwork-build-20260523-050528/geth.display-parentwork
