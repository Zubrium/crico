import hashlib
import importlib.util
from pathlib import Path
import tempfile
import unittest
import zipfile

spec = importlib.util.spec_from_file_location("verify_release", Path(__file__).with_name("verify-release.py"))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class ReleaseTest(unittest.TestCase):
    def test_checksums_and_license(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            license_file = root / "LICENSE"
            license_file.write_bytes(b"license")
            artifact = root / "skill.zip"
            with zipfile.ZipFile(artifact, "w") as archive:
                archive.writestr("skill/LICENSE", b"license")
            manifest = root / "SUMS"
            manifest.write_text(hashlib.sha256(artifact.read_bytes()).hexdigest() + "  skill.zip\n")
            module.verify(root, "SUMS", license_file)
            license_file.write_bytes(b"changed")
            with self.assertRaisesRegex(ValueError, "license mismatch"):
                module.verify(root, "SUMS", license_file)
            artifact.write_bytes(b"changed")
            with self.assertRaisesRegex(ValueError, "checksum mismatch"):
                module.verify(root, "SUMS", license_file)
            manifest.write_text("0  ../skill.zip\n")
            with self.assertRaisesRegex(ValueError, "invalid"):
                module.verify(root, "SUMS", license_file)


if __name__ == "__main__":
    unittest.main()
