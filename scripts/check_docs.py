"""Resolve documented shell commands through Cobra help without executing them."""
from pathlib import Path
import re
import shlex
import subprocess


def check(text, binary):
    for line in text.splitlines():
        if not re.match(r"^(?:bin/)?crico ", line):
            continue
        args = shlex.split(line)[1:]
        if args[:1] == ["--dir"]:
            args = args[2:]
        if not args or args[0].startswith("-"):
            continue
        command = []
        for arg in args:
            if arg.startswith("-"):
                break
            command.append(arg)
        # Cobra's help command only looks up the path. Never execute examples.
        reply = subprocess.run([binary, "help", *command], capture_output=True, text=True)
        if reply.returncode or "crico " + " ".join(command) not in reply.stdout:
            raise ValueError(f"unknown documentation command: {line}")


if __name__ == "__main__":
    for doc in Path("docs").rglob("*.md"):
        check(doc.read_text(), "bin/crico")
    try:
        check("crico missing-command", "bin/crico")
    except ValueError:
        pass
    else:
        raise AssertionError("unknown command was accepted")
