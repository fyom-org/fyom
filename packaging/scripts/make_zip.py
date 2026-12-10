#!/usr/bin/env python3
"""Create a zip archive preserving unix permissions.

Fallback used by the Taskfile packaging tasks when neither `zip`
nor bsdtar is available (GNU tar's `-a` suffix handling produces
gzip tarballs misnamed .zip, so it is deliberately not used).

Usage: make_zip.py <output.zip> <arcname> <source>
  - source is a file: stored as <arcname>
  - source is a directory: stored recursively under <arcname>/
"""

import os
import sys
import zipfile


def main() -> int:
    if len(sys.argv) != 4:
        print(__doc__, file=sys.stderr)
        return 2
    output, arcname, source = sys.argv[1], sys.argv[2], sys.argv[3]

    with zipfile.ZipFile(output, "w", zipfile.ZIP_DEFLATED) as zf:
        if os.path.isdir(source):
            for dirpath, _dirnames, filenames in os.walk(source):
                for name in filenames:
                    full = os.path.join(dirpath, name)
                    rel = os.path.relpath(full, source)
                    arc = f"{arcname}/{rel}"
                    write_with_perm(zf, full, arc)
        else:
            write_with_perm(zf, source, arcname)
    return 0


def write_with_perm(zf: zipfile.ZipFile, full: str, arc: str) -> None:
    info = zipfile.ZipInfo.from_file(full, arc)
    # Preserve unix mode bits (executable bit matters for .app binaries).
    info.external_attr = (os.stat(full).st_mode & 0xFFFF) << 16
    with open(full, "rb") as fh:
        zf.writestr(info, fh.read())


if __name__ == "__main__":
    raise SystemExit(main())
