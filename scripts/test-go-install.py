"""Exercise versioned Go installation with a temporary local module proxy."""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]


def escape_module(name):
    return "".join("!" + c.lower() if c.isupper() else c for c in name)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", required=True)
    args = parser.parse_args()
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?", args.version):
        parser.error("invalid semantic version")
    version = "v" + args.version
    tracked = subprocess.check_output(["git", "ls-files", "-z", "--", "sdk", "cli"], cwd=ROOT).decode().split("\0")
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        proxy = root / "proxy"
        for component in ("sdk", "cli"):
            module = f"github.com/Zubrium/crico/{component}"
            directory = proxy / escape_module(module) / "@v"
            directory.mkdir(parents=True)
            source = ROOT / component
            (directory / f"{version}.mod").write_bytes((source / "go.mod").read_bytes())
            (directory / f"{version}.info").write_text(json.dumps({"Version": version, "Time": "2026-01-01T00:00:00Z"}))
            with zipfile.ZipFile(directory / f"{version}.zip", "w", zipfile.ZIP_DEFLATED) as archive:
                for name in sorted(tracked):
                    path = ROOT / name
                    if name.startswith(component + "/") and path.is_file():
                        archive.write(path, f"{module}@{version}/{path.relative_to(source).as_posix()}")
        env = dict(os.environ, GOWORK="off", GOSUMDB="off", GOPROXY=proxy.as_uri() + ",https://proxy.golang.org",
                   GOBIN=str(root / "bin"), GOMODCACHE=str(root / "modcache"))
        subprocess.run(["go", "mod", "download", "github.com/Zubrium/crico/sdk@" + version], cwd=root, env=env, check=True)
        subprocess.run(["go", "install", "github.com/Zubrium/crico/cli/presentation/crico@" + version], cwd=root, env=env, check=True)
        binary = root / "bin" / ("crico.exe" if os.name == "nt" else "crico")
        result = subprocess.check_output([binary, "--version"], text=True).strip()
        if result != "crico version " + args.version:
            raise ValueError(f"unexpected version: {result}")


if __name__ == "__main__":
    main()
