#!/usr/bin/env python3
"""Build a macOS .icns from a PNG without iconutil.

Used by the Linux CI packaging path. ImageMagick (`magick` or
`convert`) resizes the source; the ICNS container stores PNG payloads
that current macOS accepts.

Usage: make_icns.py <input.png> <output.icns>
"""

from __future__ import annotations

import os
import shutil
import struct
import subprocess
import sys
import tempfile

# PNG-backed ICNS types used by Finder for a modern app icon.
SIZES = (
    ("icp4", 16),
    ("icp5", 32),
    ("icp6", 64),
    ("ic07", 128),
    ("ic08", 256),
    ("ic09", 512),
    ("ic10", 1024),
    ("ic11", 32),
    ("ic12", 64),
    ("ic13", 256),
    ("ic14", 512),
)


def magick_bin() -> str:
    for name in ("magick", "convert"):
        path = shutil.which(name)
        if path:
            return path
    raise SystemExit("make_icns.py: ImageMagick magick/convert is required")


def resize_png(tool: str, src: str, size: int, dest: str) -> None:
    cmd = [tool]
    if os.path.basename(tool) == "magick":
        cmd.append(src)
        cmd.extend(["-resize", f"{size}x{size}", dest])
    else:
        cmd.extend([src, "-resize", f"{size}x{size}", dest])
    subprocess.run(cmd, check=True, stdout=subprocess.DEVNULL)


def write_icns(chunks: list[tuple[str, bytes]], dest: str) -> None:
    body = bytearray()
    for ostype, data in chunks:
        body.extend(ostype.encode("ascii"))
        body.extend(struct.pack(">I", 8 + len(data)))
        body.extend(data)
    with open(dest, "wb") as fh:
        fh.write(b"icns")
        fh.write(struct.pack(">I", 8 + len(body)))
        fh.write(body)


def main() -> int:
    if len(sys.argv) != 3:
        print("usage: make_icns.py <input.png> <output.icns>", file=sys.stderr)
        return 2
    src, dest = sys.argv[1], sys.argv[2]
    tool = magick_bin()
    chunks: list[tuple[str, bytes]] = []
    with tempfile.TemporaryDirectory() as tmp:
        for ostype, size in SIZES:
            png = os.path.join(tmp, f"{ostype}.png")
            resize_png(tool, src, size, png)
            with open(png, "rb") as fh:
                chunks.append((ostype, fh.read()))
    write_icns(chunks, dest)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
