"""Boundary tests for the CI gate, using synthetic Go coverage blocks."""
import contextlib
import io
import os
import tempfile
import unittest
from pathlib import Path

from coverage import check


class Gate(unittest.TestCase):
    def test_thresholds(self):
        previous = Path.cwd()
        with tempfile.TemporaryDirectory() as work:
            os.chdir(work)
            try:
                for file in ("sdk/application/access.go", "cli/application/engine.go"):
                    Path(file).parent.mkdir(parents=True, exist_ok=True)
                    Path(file).write_text("func sample() {}\n")
                for normal, critical, failed in (
                    (80, 90, False), (79, 100, True), (100, 89, True),
                    (100, None, True),
                ):
                    with self.subTest(normal=normal, critical=critical):
                        profile = Path("profile")
                        lines = ["mode: atomic"]
                        for file, hits in (("cli/application/engine.go", normal), ("sdk/application/access.go", critical)):
                            if hits is None:
                                continue
                            lines.extend([f"{file}:1.1,2.1 {hits} 1",
                                          f"{file}:1.1,2.1 {hits} 0",
                                          f"{file}:3.1,4.1 {100-hits} 0"])
                        profile.write_text("\n".join(lines))
                        with contextlib.redirect_stdout(io.StringIO()):
                            self.assertEqual(check([profile]), failed)
            finally:
                os.chdir(previous)


if __name__ == "__main__":
    unittest.main()
