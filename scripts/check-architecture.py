"""Verify module layout and production Go import directions."""
import json
import os
from pathlib import Path
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
LAYERS = {"domain", "application", "infrastructure", "presentation"}
ALLOWED = {
    "domain": {"domain"},
    "application": {"domain", "application"},
    "infrastructure": {"domain", "infrastructure"},
    "presentation": LAYERS,
}

def main():
    errors = []
    for module in ("sdk", "cli"):
        root = ROOT / module
        for path in root.glob("*.go"):
            errors.append(f"Go file in module root: {path.relative_to(ROOT)}")
        for layer in LAYERS:
            if not any((root / layer).rglob("*.go")):
                errors.append(f"Missing layer: {module}/{layer}")
        env = dict(os.environ, GOWORK="off")
        output = subprocess.check_output(
            ["go", "list", "-json", "./..."], cwd=root, env=env, text=True
        )
        decoder = json.JSONDecoder()
        while output.strip():
            output = output.lstrip()
            package, end = decoder.raw_decode(output)
            output = output[end:]
            prefix = f"github.com/Zubrium/crico/{module}/"
            name = package["ImportPath"].removeprefix(prefix)
            layer = name.split("/")[0]
            if layer not in LAYERS:
                errors.append(f"Package outside layers: {package['ImportPath']}")
                continue
            for dependency in package.get("Imports", []):
                if not dependency.startswith("github.com/Zubrium/crico/"):
                    continue
                target = dependency.removeprefix(prefix).split("/")[0]
                if not dependency.startswith(prefix) or target not in ALLOWED[layer]:
                    errors.append(f"Forbidden import: {package['ImportPath']} -> {dependency}")
    if errors:
        print("\n".join(errors), file=sys.stderr)
        return 1
    print("Architecture checks passed")
    return 0

if __name__ == "__main__":
    sys.exit(main())
