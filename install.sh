#!/bin/sh
set -eu

exec python3 -I - "$@" <<'PY'
import argparse
import gzip
import hashlib
import os
from pathlib import Path
import platform
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile


def require(condition, message):
    if not condition:
        sys.exit("awtc: " + message)


def digest(path):
    with path.open("rb") as stream:
        return hashlib.sha256(stream.read()).hexdigest()


def install():
    parser = argparse.ArgumentParser(prog="install.sh", allow_abbrev=False)
    parser.add_argument("--version", required=True, action="append")
    parser.add_argument("--bin-dir", type=Path, default=Path.home() / ".local/bin")
    args = parser.parse_args()
    version = args.version[0]
    require(len(args.version) == 1 and re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", version),
            "provide one --version vX.Y.Z")
    system = {"Darwin": "darwin", "Linux": "linux"}.get(platform.system())
    arch = {"x86_64": "amd64", "amd64": "amd64", "aarch64": "arm64",
            "arm64": "arm64"}.get(platform.machine().lower())
    require(system and arch, "expected macOS or Linux on amd64 or arm64")
    name = f"awtc_{system}_{arch}.tar.gz"
    base = "https://github.com/k4zy/android-worktree-cache/releases/download/" + version
    directory = args.bin_dir
    require(directory.is_absolute() and ".." not in directory.parts,
            "use an absolute --bin-dir without '..'")
    for parent in reversed([directory, *directory.parents]):
        require(not parent.is_symlink(), f"symlink in destination: {parent}")
    directory.mkdir(parents=True, exist_ok=True)
    target = directory / "awtc"
    require(not os.path.lexists(target), f"{target} exists, use a new --bin-dir")

    with tempfile.TemporaryDirectory(prefix=".awtc-", dir=str(directory)) as tmp:
        stage = Path(tmp)

        def download(asset):
            path = stage / asset
            subprocess.run(["curl", "-q", "-fsSL", "--proto", "=https",
                            "--proto-redir", "=https", "-o", str(path),
                            base + "/" + asset], check=True)
            return path

        checksums = {}
        for line in download("SHA256SUMS").read_bytes().splitlines():
            match = re.fullmatch(rb"([0-9a-f]{64})  ([a-zA-Z0-9_.-]+)", line)
            require(match, "malformed SHA256SUMS")
            key = match[2].decode("ascii")
            require(key not in checksums, "duplicate checksum")
            checksums[key] = match[1].decode("ascii")
        require(name in checksums, "missing archive checksum")
        archive = download(name)
        require(digest(archive) == checksums[name], "archive checksum mismatch")

        binary = stage / "awtc"
        with gzip.open(archive) as data, tarfile.open(fileobj=data, mode="r:") as tar:
            members = tar.getmembers()
            require(sorted(m.name for m in members) == ["LICENSE", "awtc"]
                    and all(m.type in (tarfile.REGTYPE, tarfile.AREGTYPE)
                            and m.sparse is None for m in members),
                    "expected only regular files awtc and LICENSE")
            # Never apply archive paths, permissions or ownership to disk.
            with tar.extractfile("awtc") as src, binary.open("xb") as dst:
                shutil.copyfileobj(src, dst)
        require(binary.stat().st_size > 0, "empty binary")
        binary.chmod(0o755)
        # Atomic publication fails if another installer created the target.
        os.link(binary, target)
    print(f"Installed awtc {version} at {target}")


try:
    install()
except (OSError, EOFError, tarfile.TarError, subprocess.CalledProcessError) as error:
    sys.exit(f"awtc: {error}")
PY
