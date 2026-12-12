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
    args = sys.argv[1:]
    if len(args) < 3 or len(args) % 2 == 0:
        print(__doc__, file=sys.stderr)
        return 2
    output = args[0]
    pairs = [(args[i], args[i + 1]) for i in range(1, len(args), 2)]

    with zipfile.ZipFile(output, "w", zipfile.ZIP_DEFLATED) as zf:
        for arcname, source in pairs:
            if os.path.islink(source):
                info = zipfile.ZipInfo(arcname)
                info.create_system = 3
                info.external_attr = 0o120777 << 16
                zf.writestr(info, os.readlink(source))
            elif os.path.isdir(source):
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
    info.compress_type = zipfile.ZIP_DEFLATED
    # Preserve unix mode bits (executable bit matters for .app binaries).
    info.external_attr = (os.stat(full).st_mode & 0xFFFF) << 16
    with open(full, "rb") as fh:
        zf.writestr(info, fh.read())


if __name__ == "__main__":
    raise SystemExit(main())
