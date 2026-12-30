"""Build release artifacts without publishing anything."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tarfile
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
PLATFORMS = [f"{osname}-{arch}" for osname in ("linux","darwin","windows") for arch in ("amd64","arm64")]

def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

def run(*args, **kwargs):
    subprocess.run(args, cwd=ROOT, check=True, **kwargs)

def archive(dest, files, windows=False):
    if windows:
        with zipfile.ZipFile(dest, "w", zipfile.ZIP_DEFLATED) as out:
            for file in files: out.write(file, file.name)
    else:
        with tarfile.open(dest, "w:gz") as out:
            for file in files: out.add(file, arcname=file.name)
    with (zipfile.ZipFile(dest) if windows else tarfile.open(dest)) as check:
        names = check.namelist() if windows else check.getnames()
        if "LICENSE" not in names: raise ValueError("missing license")
        data = check.read("LICENSE") if windows else check.extractfile("LICENSE").read()
        if data != (ROOT / "LICENSE").read_bytes(): raise ValueError("license mismatch")

def skills(version, out, selected):
    paths = []
    for name in selected:
        target = out / f"{name}-{version}.zip"
        with zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED) as z:
            for path, arc in ((ROOT / "skills" / name / "SKILL.md", f"{name}/SKILL.md"),
                              (ROOT / "LICENSE", f"{name}/LICENSE")):
                z.write(path, arc)
        with zipfile.ZipFile(target) as z:
            if z.read(f"{name}/LICENSE") != (ROOT/"LICENSE").read_bytes(): raise ValueError("license mismatch")
            if f"name: {name}\n" not in z.read(f"{name}/SKILL.md").decode(): raise ValueError("invalid skill")
        paths.append(target)
    return paths

def cli(version, out, platforms, nfpm):
    paths, hashes = [], {}
    for platform in platforms:
        osname, arch = platform.split("-")
        stage = out / "binaries" / platform
        stage.mkdir(parents=True, exist_ok=True)
        binary = stage / ("crico.exe" if osname == "windows" else "crico")
        env = dict(os.environ, GOOS=osname, GOARCH=arch, CGO_ENABLED="0", GOWORK="off")
        run("go", "build", "-C", "cli", "-trimpath", "-ldflags", f"-s -w -X main.version={version}",
            "-o", str(binary), "./cmd/crico", env=env)
        target = out / f"crico-{version}-{platform}.{'zip' if osname == 'windows' else 'tar.gz'}"
        archive(target, [binary, ROOT/"LICENSE"], osname == "windows")
        paths.append(target)
        hashes[platform] = (target.name, digest(target))
        if nfpm and osname == "linux":
            for fmt in ("deb", "rpm"):
                pkg = out / f"crico-{version}-{platform}.{fmt}"
                config = {"name":"crico","arch":arch,"platform":"linux","version":version,
                          "maintainer":"Zubrium","description":"Crico configuration CLI","license":"MIT",
                          "contents":[{"src":str(binary),"dst":"/usr/bin/crico"},
                                      {"src":str(ROOT/"LICENSE"),"dst":"/usr/share/licenses/crico/LICENSE"}]}
                with tempfile.NamedTemporaryFile(mode="w", suffix=".json") as f:
                    json.dump(config, f); f.flush()
                    run("nfpm","package","--config",f.name,"--packager",fmt,"--target",str(pkg))
                paths.append(pkg)
    if all(p in hashes for p in ("darwin-amd64","darwin-arm64","linux-amd64","linux-arm64")):
        formula = out / "crico.rb"
        lines = ['class Crico < Formula', '  desc "Crico configuration CLI"',
                 '  homepage "https://github.com/Zubrium/crico"', f'  version "{version}"', '  license "MIT"']
        for osname, ruby in (("darwin","on_macos"),("linux","on_linux")):
            lines.append(f"  {ruby} do")
            for arch, cpu in (("arm64","on_arm"),("amd64","on_intel")):
                filename, sha = hashes[f"{osname}-{arch}"]
                lines += [f"    {cpu} do", f'      url "https://github.com/Zubrium/crico/releases/download/cli%2Fv{version}/{filename}"',
                          f'      sha256 "{sha}"', "    end"]
            lines.append("  end")
        lines += ['  def install', '    bin.install "crico"', '    prefix.install "LICENSE"', '  end',
                  '  test do', '    system "#{bin}/crico", "--version"', '  end', 'end']
        formula.write_text("\n".join(lines)+"\n")
        paths.append(formula)
    return paths

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", required=True)
    parser.add_argument("--component", choices=("cli","skills","all"), default="all")
    parser.add_argument("--platform", action="append", choices=PLATFORMS)
    parser.add_argument("--nfpm", action="store_true")
    parser.add_argument("--skill", action="append", choices=("crico-cli","crico-sdk"))
    parser.add_argument("--out", default="dist/release")
    args = parser.parse_args()
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?|dev", args.version):
        parser.error("version must be a semantic version or dev")
    out = (ROOT / args.out).resolve()
    out.mkdir(parents=True, exist_ok=True)
    paths = []
    if args.component in ("cli","all"):
        paths += cli(args.version, out, args.platform or PLATFORMS, args.nfpm)
    if args.component in ("skills","all"):
        paths += skills(args.version, out, args.skill or ["crico-cli","crico-sdk"])
    checksum = out / f"SHA256SUMS-{args.component}-{args.version}"
    checksum.write_text("".join(f"{digest(p)}  {p.name}\n" for p in sorted(paths)))
    for p in paths:
        if digest(p) not in checksum.read_text(): raise ValueError("checksum mismatch")

if __name__ == "__main__":
    main()
