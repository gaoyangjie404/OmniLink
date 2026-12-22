#!/usr/bin/env python3
"""Install the separately distributed, hash-pinned Concord runtime.

Concord (concord-net/concord) is the experimental fourth core. The
engine is an unsigned upstream binary, pinned to one release and
verified against the SHA-256 digests from that release's SHA256SUMS
before it is installed as concord-engine[.exe] beside the app.
"""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import tempfile
import urllib.request

VERSION = "v0.1.0+3"
ASSET_VERSION = "v0.1.0.3"
# SHA-256 digests are the published release asset digests. Update the
# complete table together when changing the pinned upstream version.
ASSETS = {
    ("linux", "amd64"): ("x86_64-unknown-linux-gnu", "37e26a3c11c7ab8f7a0696561b5fca315f954bd4b8595209df9173caf75c740b"),
    ("linux", "arm64"): ("aarch64-unknown-linux-gnu", "b0262ae8cb566a271b1ba92932c41fe6aed8799af6a22471bd5d47bb41a922a6"),
    ("darwin", "amd64"): ("x86_64-apple-darwin", "5adf269199faeab00b57c66a20c6298527698713043d36d578834fae277b5221"),
    ("darwin", "arm64"): ("aarch64-apple-darwin", "80e886673a92ea166bdbc051e588ea3227217ca4557d0fa80c7cd10379750613"),
    ("windows", "amd64"): ("x86_64-pc-windows-msvc.exe", "6ddccdbb94b4fb5de537ea2f649142a4fca306826711729fd099ef42cbb94d42"),
    ("windows", "arm64"): ("aarch64-pc-windows-msvc.exe", "f3657035e4c0342a0e29c26c74149dca94a3f0b8df9bd9f17848c91003ec1043"),
}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("os", choices=("linux", "darwin", "windows"))
    parser.add_argument("arch", choices=("amd64", "arm64"))
    parser.add_argument("destination", type=Path)
    parser.add_argument("--archive", type=Path, help="offline copy of the exact upstream binary")
    args = parser.parse_args()
    target, expected = ASSETS[(args.os, args.arch)]
    asset = f"concord-{ASSET_VERSION}-{target}"
    url = f"https://github.com/concord-net/concord/releases/download/{VERSION.replace('+', '%2B')}/{asset}"
    suffix = ".exe" if args.os == "windows" else ""
    with tempfile.TemporaryDirectory() as temp_dir:
        temp = Path(temp_dir)
        binary = args.archive
        if binary is None:
            binary = temp / asset
            with urllib.request.urlopen(url, timeout=120) as response, binary.open("wb") as out:
                shutil.copyfileobj(response, out)
        with binary.open("rb") as stream:
            digest = hashlib.file_digest(stream, "sha256").hexdigest()
        if digest != expected:
            raise SystemExit(f"unexpected SHA-256 for {binary.name}; Concord was not installed")
        resources = args.destination / "resources" / "concord"
        args.destination.mkdir(parents=True, exist_ok=True)
        resources.mkdir(parents=True, exist_ok=True)
        dest = args.destination / ("concord-engine" + suffix)
        with tempfile.NamedTemporaryFile(dir=dest.parent, delete=False) as staged:
            staged_path = Path(staged.name)
            try:
                with binary.open("rb") as source:
                    shutil.copyfileobj(source, staged)
            except Exception:
                staged.close()
                staged_path.unlink(missing_ok=True)
                raise
        try:
            staged_path.chmod(0o755)
            os.replace(staged_path, dest)
        finally:
            staged_path.unlink(missing_ok=True)
        (resources / "SOURCE.txt").write_text(
            f"Concord {VERSION} (experimental core, GPL-3.0-or-later)\n"
            f"https://github.com/concord-net/concord\n"
            f"{url}\n"
            f"Binary SHA-256: {expected}\n"
            f"The upstream binary is unsigned; Windows SmartScreen or antivirus may warn on first run.\n",
            encoding="utf-8",
        )
    print(f"Installed Concord {VERSION} in {args.destination}")


if __name__ == "__main__":
    main()
