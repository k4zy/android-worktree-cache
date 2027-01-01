"""Exercise the packaged installer offline with native release assets."""
import gzip
import hashlib
import io
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile

dist = Path(sys.argv[1]).resolve()
version = sys.argv[2]
native = subprocess.check_output(["go", "env", "GOOS", "GOARCH"], text=True)
name = "awtc_" + "_".join(native.split()) + ".tar.gz"
script = (dist / "install.sh").read_bytes()
assert script == Path("install.sh").read_bytes()
assert hashlib.sha256(script).hexdigest() + "  install.sh" in (dist / "SHA256SUMS").read_text().splitlines()

with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp).resolve()
    curl = root / "curl"
    curl.write_text("""#!/bin/sh
set -eu
if [ "$#" = 4 ] && [ "$4" = "$INSTALLER" ]; then
  cat "$HOME/install.sh"
  exit
fi
echo "$9" >> "$HOME/requests"
case "$9" in
  "$BASE/SHA256SUMS"|"$BASE/$NAME") cp "$HOME/${9##*/}" "$8" ;;
  *) exit 22 ;;
esac
""")
    curl.chmod(0o755)
    base = "https://github.com/k4zy/android-worktree-cache/releases/download/" + version
    (root / "install.sh").write_bytes(script)
    latest = "https://github.com/k4zy/android-worktree-cache/releases/latest/download/install.sh"
    env = dict(os.environ, HOME=str(root), PATH=str(root) + ":" + os.environ["PATH"],
               BASE=base, NAME=name, INSTALLER=latest)
    default = root / ".local/bin/awtc"
    custom = root / "custom bin"
    target = custom / "awtc"
    sums = root / "SHA256SUMS"
    archive = root / name
    requests = root / "requests"

    def run(*args, success=False):
        pipeline = """curl -qfsSL --proto '=https' "$INSTALLER" | bash -s -- "$@" """
        result = subprocess.run(["bash", "-o", "pipefail", "-c", pipeline, "test", *args],
                                env=env, capture_output=True)
        assert (result.returncode == 0) == success, (args, result.stderr)
        assert not list(root.rglob(".awtc-*"))
        assert not (root / "executed").exists()

    pin = ["--version", version]
    options = pin + ["--bin-dir", str(custom)]
    run()
    for bad in ["latest", "1.2.3", "v1.2", "v1.2.3/evil", "v1.2.3\n", "v1.2.3-rc"]:
        run("--version", bad)
    run(*pin, *pin)
    run(*pin, "--bin-dir", "../bin")
    assert not requests.exists()

    archive.write_bytes((dist / name).read_bytes())
    sums.write_bytes((dist / "SHA256SUMS").read_bytes())
    run(*pin, success=True)
    assert requests.read_text().splitlines() == [base + "/SHA256SUMS", base + "/" + name]
    assert subprocess.check_output([default, "--version"], text=True).strip() == version
    # Exercise the fallback with only standard installer and fixture tools.
    for tool in "bash cat cp awk uname mkdir mktemp rm tar gzip chmod ln shasum".split():
        (root / tool).symlink_to(shutil.which(tool))
    original_path = env["PATH"]
    env["PATH"] = str(root)
    fallback = root / "fallback"
    run(*pin, "--bin-dir", str(fallback), success=True)
    assert (fallback / "awtc").read_bytes() == default.read_bytes()
    env["PATH"] = original_path
    previous = default.read_bytes()
    run(*pin)
    assert default.read_bytes() == previous

    custom.mkdir()
    target.symlink_to(default)
    run(*options)
    assert target.is_symlink() and default.read_bytes() == previous
    target.unlink()
    target.write_bytes(b"manual")
    run(*options)
    assert target.read_bytes() == b"manual"
    target.unlink()
    alias = root / "alias"
    alias.symlink_to(custom)
    run(*pin, "--bin-dir", str(alias))
    assert not target.exists()

    def checksum():
        return hashlib.sha256(archive.read_bytes()).hexdigest() + "  " + name + "\n"

    valid = checksum()
    for content in ["", valid * 2, valid.replace(name, "other"), valid[1:],
                    "0" * 64 + "  " + name + "\n"]:
        sums.write_text(content)
        run(*options)
        assert not target.exists()

    pair = ["awtc", "LICENSE"]
    cases = [(pair + [extra], None, b"0") for extra in ("../escape", "awtc", "other")]
    cases += [([bad, "LICENSE"], None, b"0") for bad in ("../awtc", "/awtc", "LICENSE")]
    cases += [(pair, member, kind) for member in pair for kind in (b"2", b"1")]
    cases += [(["awtc"], None, b"0"), (pair, None, b"0")]
    for names, link, kind in cases:
        with gzip.GzipFile(str(archive), "wb", mtime=0) as stream, \
                tarfile.open(fileobj=stream, mode="w") as tar:
            for member in names:
                entry = tarfile.TarInfo(member)
                if member == link:
                    entry.type = kind
                    entry.linkname = "LICENSE" if link == "awtc" else "awtc"
                    tar.addfile(entry)
                else:
                    payload = b'#!/bin/sh\ntouch "$HOME/executed"\n'
                    entry.size = len(payload)
                    tar.addfile(entry, io.BytesIO(payload))
        sums.write_text(checksum())
        good = names == pair and link is None
        run(*options, success=good)
        assert target.exists() == good
        assert not (custom / "escape").exists()
    assert target.read_bytes() == payload
    assert default.read_bytes() == previous
print("Installer tests passed")
