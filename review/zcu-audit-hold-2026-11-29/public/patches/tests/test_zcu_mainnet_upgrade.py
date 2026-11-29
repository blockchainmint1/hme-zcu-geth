from pathlib import Path
import hashlib
import re
import subprocess
import unittest

ROOT = Path(__file__).resolve().parents[1]
PATCH = (ROOT / "zcu-mainnet-68920.patch").read_text()
BUILD = (ROOT.parent / "install" / "zcu-build-68920.sh").read_text()


class ZCUMainnetUpgradeTests(unittest.TestCase):
    def test_withdrawn_candidate_build_stops_before_any_side_effect(self):
        result = subprocess.run(
            ["bash", str(ROOT.parent / "install" / "zcu-build-68920.sh")],
            capture_output=True, text=True, check=False,
        )
        self.assertEqual(result.returncode, 1)
        self.assertIn("Block 68920 is withdrawn", result.stderr)
        self.assertLess(BUILD.index("exit 1"), BUILD.index("apt-get update"))
        self.assertLess(BUILD.index("exit 1"), BUILD.index("curl -fsSL"))

    def test_activation_and_confirmed_wallet(self):
        self.assertIn("ZCUMainnetUpgradeActivationHeight = uint64(68920)", PATCH)
        self.assertIn("0xa17442a688d38875063f46fd3ae2ba2f2e4a8c82", PATCH)
        self.assertIn("ZCUMainnetChainID                 = uint64(90031273)", PATCH)
        self.assertIn("return ZCUMainnetUpgradeCoinbaseAddress, true", PATCH)

    def test_reward_is_one_sixth_rounded_down(self):
        self.assertIn("big.NewInt(3533333333), big.NewInt(1e10)", PATCH)
        old_reward = 212 * 10**18
        new_reward = 3_533_333_333 * 10**10
        self.assertEqual(new_reward, 35_333_333_330_000_000_000)
        self.assertLess(new_reward * 6, old_reward)
        self.assertEqual(old_reward * 480 - new_reward * 2880, 9_600_000_000_000)

    def test_thirty_second_lwma_replaces_legacy_retarget(self):
        self.assertIn("zcuMainnetUpgradeTargetSpacingSeconds = uint64(30)", PATCH)
        self.assertIn("zcuMainnetUpgradeLWMAWindow           = uint64(60)", PATCH)
        self.assertIn("ScryptRetargetIntervalAt", PATCH)
        self.assertIn("return 1", PATCH)
        self.assertIn("header.Number.Uint64() >= zcuMainnetUpgradeActivationHeight", PATCH)

    def test_activation_difficulty_matches_sixfold_cadence(self):
        self.assertIn("zcuMainnetUpgradeDifficultyDivisor    = uint64(6)", PATCH)
        self.assertIn("nextNumber == zcuMainnetUpgradeActivationHeight", PATCH)
        self.assertIn("new(big.Int).SetUint64(zcuMainnetUpgradeDifficultyDivisor)", PATCH)

    def test_pool_interfaces_use_height_aware_rules(self):
        self.assertIn("ScryptTargetSpacingSecondsAt(api.chain.Config(), number)", PATCH)
        self.assertIn("ScryptTargetSpacingSecondsAt(api.e.BlockChain().Config(), header.Number)", PATCH)
        self.assertIn("ScryptRetargetIntervalAt(api.e.BlockChain().Config(), header.Number)", PATCH)
        self.assertIn('VersionMeta  = "zcu-68920"', PATCH)

    def test_patch_is_pinned_in_isolated_noninstalling_build(self):
        digest = hashlib.sha256((ROOT / "zcu-mainnet-68920.patch").read_bytes()).hexdigest()
        self.assertEqual(digest, "6186a5dc903b689a8648e21003a07d76544b314ceb85fc2a264ceaebb33157e2")
        self.assertIn(f"PATCH_SHA256={digest}", BUILD)
        self.assertIn("go test ./consensus/scrypt ./miner ./eth ./core ./params", BUILD)
        self.assertNotRegex(BUILD, re.compile(r"\bsystemctl\b|\bapt-get\s+install\s+geth\b|\bgh\s+release\b"))
        self.assertIn("Nothing was installed, restarted, or uploaded.", BUILD)


if __name__ == "__main__":
    unittest.main()
