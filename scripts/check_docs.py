"""Check the documented CLI commands and help without contacting a product."""
from pathlib import Path
import re
import subprocess

binary = "bin/crico"
help_text = subprocess.check_output([binary, "--help"], text=True)
for command in ("describe", "read", "plan", "apply"):
    if command not in help_text:
        raise ValueError(f"missing command {command}")
    subprocess.run([binary, command, "--help"], capture_output=True, check=True)
for doc in Path("docs").glob("*.md"):
    for command in re.findall(r"^crico ([a-z]+)(?: |$)", doc.read_text(), re.M):
        if command not in ("describe", "read", "plan", "apply"):
            raise ValueError(f"{doc}: unknown command {command}")
