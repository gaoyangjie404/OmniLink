#!/usr/bin/env python3
"""Install the separately distributed, hash-pinned Xray runtime."""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import tempfile
import urllib.request
import zipfile

VERSION = "v26.11.9"
# SHA-256 digests are the published release asset digests. Update the
# complete table together when changing the pinned upstream version.
ASSETS = {
    ("linux", "amd64"): ("linux-64", "b651f7e1d9966ee2c1b1ee1bf8b52c72771824d3065dce96bbc8bcc19ed95f82"),
    ("linux", "arm64"): ("linux-arm64-v8a", "64ed6858982a7f5eb85d88b811089063bd4f17561f4c8f44e0f1dc8e6f6430be"),
    ("darwin", "amd64"): ("macos-64", "488963e676e06f5e48547f9dd38116aaca8de4234959b4272ae8f284e658dfd0"),
    ("darwin", "arm64"): ("macos-arm64-v8a", "233f0c66681cd0726f81a6b2b6ed6a5710869e312047b522e46ed53035bebd26"),
    ("windows", "amd64"): ("windows-64", "1262522266337b824f07beb8e1375786b437683b3890105469088f8e17e0a69d"),
    ("windows", "arm64"): ("windows-arm64-v8a", "9fdd48ff890e54ffdc37f92df9037c940fe4d4f914755b70cc644b97e9678a83"),
}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("os", choices=("linux", "darwin", "windows"))
    parser.add_argument("arch", choices=("amd64", "arm64"))
    parser.add_argument("destination", type=Path)
    parser.add_argument("--archive", type=Path, help="offline copy of the exact upstream ZIP")
    args = parser.parse_args()
    asset, expected = ASSETS[(args.os, args.arch)]
    url = f"https://github.com/XTLS/Xray-core/releases/download/{VERSION}/Xray-{asset}.zip"
    suffix = ".exe" if args.os == "windows" else ""
    with tempfile.TemporaryDirectory() as temp_dir:
        temp = Path(temp_dir)
        archive = args.archive
        if archive is None:
            archive = temp / "release.zip"
            with urllib.request.urlopen(url, timeout=90) as response, archive.open("wb") as out:
                shutil.copyfileobj(response, out)
        with archive.open("rb") as stream:
            digest = hashlib.file_digest(stream, "sha256").hexdigest()
        if digest != expected:
            raise SystemExit(f"unexpected SHA-256 for {archive.name}; Xray was not installed")
        resources = args.destination / "resources" / "xray"
        args.destination.mkdir(parents=True, exist_ok=True)
        resources.mkdir(parents=True, exist_ok=True)
        inputs = {
            "xray" + suffix: args.destination / ("xray-engine" + suffix),
            "LICENSE": resources / "LICENSE",
            "geoip.dat": resources / "geoip.dat",
            "geosite.dat": resources / "geosite.dat",
        }
        with zipfile.ZipFile(archive) as release:
            for name in inputs:
                release.getinfo(name)
            for name, dest in inputs.items():
                with tempfile.NamedTemporaryFile(dir=dest.parent, delete=False) as staged:
                    staged_path = Path(staged.name)
                    try:
                        with release.open(name) as source:
                            shutil.copyfileobj(source, staged)
                    except Exception:
                        staged.close()
                        staged_path.unlink(missing_ok=True)
                        raise
                try:
                    staged_path.chmod(0o755 if name == "xray" + suffix else 0o644)
                    os.replace(staged_path, dest)
                finally:
                    staged_path.unlink(missing_ok=True)
        (resources / "SOURCE.txt").write_text(f"Xray-core {VERSION}\n{url}\nRelease ZIP SHA-256: {expected}\n", encoding="utf-8")
    print(f"Installed Xray-core {VERSION} in {args.destination}")


if __name__ == "__main__":
    main()
