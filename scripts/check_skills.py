"""Check the self-contained instructions shipped in each skill archive."""
import re
from pathlib import Path

REQUIRED = {
    "crico-cli": ("plan --output json", "deferred", "awaiting_approval", "status --run", "unknown", "явн"),
    "crico-sdk": ("AccessProvider", "Store", "discovery", "OperationID", "event_id", "SDD", "утверждения"),
}


def validate(name, body):
    parts = body.split("---\n", 2)
    if len(parts) != 3 or parts[0] or parts[1].splitlines()[:1] != ["name: " + name]:
        raise ValueError(f"{name}: invalid front matter")
    if not re.search(r"^description: \S", parts[1], re.M):
        raise ValueError(f"{name}: missing description")
    for term in REQUIRED[name]:
        if term not in parts[2]:
            raise ValueError(f"{name}: missing guidance for {term}")
    for link in re.findall(r"\]\(([^)]+)\)", parts[2]):
        if not link.startswith(("https://", "#")):
            raise ValueError(f"{name}: local dependency missing from standalone archive")


if __name__ == "__main__":
    for skill in REQUIRED:
        validate(skill, Path("skills", skill, "SKILL.md").read_text())
