"""Verify that v1 requests and response fields remain compatible."""
import json
import hashlib
from pathlib import Path
import sys

root = Path("contracts/v1")
baseline = json.loads((root / "compatibility.json").read_text())
rpc = json.loads((root / "openrpc.json").read_text())
schema = json.loads((root / "schemas/protocol.json").read_text())["definitions"]
methods = {method["name"]: method for method in rpc["methods"]}
errors = []
def schema_hash(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True, separators=(",", ":")).encode()).hexdigest()

for name, old in baseline["methods"].items():
    if name not in methods:
        errors.append(f"{name}: removed method")
        continue
    params = {p["name"]: p for p in methods[name]["params"]}
    required = {key for key, value in params.items() if value.get("required")}
    if required - set(old["required"]):
        errors.append(f"{name}: new required parameters {sorted(required - set(old['required']))}")
    if set(old["parameters"]) - params.keys():
        errors.append(f"{name}: removed parameters")
    for key, signature in old["parameters"].items():
        if key in params and schema_hash(params[key]["schema"]) != signature:
            errors.append(f"{name}: changed parameter schema {key}")
for name, old in baseline["responses"].items():
    if name not in schema:
        errors.append(f"{name}: removed response")
        continue
    current = schema[name]
    if set(old["required"]) - set(current.get("required", [])):
        errors.append(f"{name}: removed required response fields")
    for key, signature in old["properties"].items():
        if schema_hash(current.get("properties", {}).get(key)) != signature:
            errors.append(f"{name}: changed response field {key}")
if errors:
    print("\n".join(errors), file=sys.stderr)
    sys.exit(1)
print("RPC v1 compatibility verified")
