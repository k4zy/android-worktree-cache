"""Exercise the packaged installer offline with native release assets."""
import gzip
import hashlib
import io
import os
from pathlib import Path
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
echo "$9" >> "$HOME/requests"
case "$9" in
  "$BASE/SHA256SUMS"|"$BASE/$NAME") cp "$HOME/${9##*/}" "$8" ;;
  *) exit 22 ;;
esac
""")
    curl.chmod(0o755)
    base = "https://github.com/k4zy/android-worktree-cache/releases/download/" + version
    env = dict(os.environ, HOME=str(root), PATH=str(root) + ":" + os.environ["PATH"],
               BASE=base, NAME=name)
    default = root / ".local/bin/awtc"
    custom = root / "custom bin"
    target = custom / "awtc"
    sums = root / "SHA256SUMS"
    archive = root / name
    requests = root / "requests"

    def run(*args, success=False):
        result = subprocess.run(["sh", "-s", "--", *args], input=script,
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

    for extra, kind in [("../escape", b"0"), ("awtc", b"0"), ("other", b"0"),
                        (None, b"2"), (None, b"1"), (None, b"0")]:
        with gzip.GzipFile(str(archive), "wb", mtime=0) as stream, \
                tarfile.open(fileobj=stream, mode="w") as tar:
            for member in ["awtc", "LICENSE"] + ([extra] if extra else []):
                entry = tarfile.TarInfo(member)
                if member == "awtc" and kind != b"0":
                    entry.type = kind
                    entry.linkname = "LICENSE"
                    tar.addfile(entry)
                else:
                    payload = b'#!/bin/sh\ntouch "$HOME/executed"\n'
                    entry.size = len(payload)
                    tar.addfile(entry, io.BytesIO(payload))
        sums.write_text(checksum())
        good = extra is None and kind == b"0"
        run(*options, success=good)
        assert target.exists() == good
        assert not (custom / "escape").exists()
    assert target.read_bytes() == payload
    assert default.read_bytes() == previous
print("Installer tests passed")
