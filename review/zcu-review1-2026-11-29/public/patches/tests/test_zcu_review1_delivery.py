from pathlib import Path
import hashlib
import os
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT.parent / "install" / "zcu-review1-tests.sh"


class ZCUReviewDeliveryTests(unittest.TestCase):
    def test_rejects_untrusted_archive_before_creating_a_build_directory(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source = root / "untrusted.tar.gz"
            source.write_bytes(b"not the pinned source")
            before = set(root.iterdir())
            result = subprocess.run(
                ["bash", str(SCRIPT)],
                env={**os.environ, "ZCU_REVIEW_SOURCE_ARCHIVE": str(source), "TMPDIR": directory,
                     "ZCU_PRIVATE_REHEARSAL": "0"}, capture_output=True, check=False,
            )
            self.assertNotEqual(result.returncode, 0)
            self.assertEqual(set(root.iterdir()), before)

    def test_rejects_invalid_private_rehearsal_mode(self):
        result = subprocess.run(
            ["bash", str(SCRIPT)],
            env={**os.environ, "ZCU_PRIVATE_REHEARSAL": "production"},
            capture_output=True, check=False,
        )
        self.assertNotEqual(result.returncode, 0)

    def test_replacement_patch_matches_frozen_review_checksum(self):
        self.assertEqual(
            hashlib.sha256((ROOT / "zcu-review1.patch").read_bytes()).hexdigest(),
            "ccd6813f85b08bc215b5fd8ecffb448d4e07da00034cd854a2d065d7e825b713",
        )


if __name__ == "__main__":
    unittest.main()