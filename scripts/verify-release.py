"""Verify release checksums and embedded project licenses before publication."""
import argparse
import hashlib
from pathlib import Path
import tarfile
import zipfile


def verify(directory, manifest, license_file):
    root = Path(directory).resolve()
    expected_license = Path(license_file).read_bytes()
    seen = set()
    for line in (root / manifest).read_text().splitlines():
        digest, name = line.split("  ", 1)
        if not name or Path(name).name != name or name in seen:
            raise ValueError("invalid or duplicate artifact name")
        seen.add(name)
        path = root / name
        if hashlib.sha256(path.read_bytes()).hexdigest() != digest:
            raise ValueError(f"checksum mismatch: {name}")
        if name.endswith((".zip", ".tar.gz")):
            if name.endswith(".zip"):
                with zipfile.ZipFile(path) as archive:
                    licenses = [n for n in archive.namelist() if n == "LICENSE" or n.endswith("/LICENSE")]
                    contents = [archive.read(n) for n in licenses]
            else:
                with tarfile.open(path) as archive:
                    licenses = [n for n in archive.getnames() if n == "LICENSE" or n.endswith("/LICENSE")]
                    contents = [archive.extractfile(n).read() for n in licenses]
            if contents != [expected_license]:
                raise ValueError(f"license mismatch: {name}")
    if not seen:
        raise ValueError("empty checksum manifest")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("directory")
    parser.add_argument("manifest")
    parser.add_argument("--license", default="LICENSE")
    args = parser.parse_args()
    verify(args.directory, args.manifest, args.license)
