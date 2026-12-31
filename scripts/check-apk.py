#!/usr/bin/env python3
"""Fails if an app file contains a path of the computer that built it. Such a path can
hold somebody's user name, and compilers write it into the app without a word.

  scripts/check-apk.py APK...

It reads the files inside the app without unpacking them to disk: the names in a release
build differ in upper and lower case only, which a Mac takes for the same file.
"""
import os
import sys
import zipfile

here = os.path.dirname(os.path.abspath(__file__))
roots = {os.path.dirname(here), os.path.realpath(os.path.dirname(here))}
paths = ["/Users/", "/home/", *sorted(roots)]
# Android's own file formats hold text in either encoding.
needles = [path.encode(encoding) for path in paths for encoding in ("utf-8", "utf-16-le")]


def check(apk):
    with zipfile.ZipFile(apk) as archive:
        entries = archive.infolist()
        found = [e.filename for e in entries if any(n in archive.read(e) for n in needles)]
    if not entries:
        sys.exit(f"{apk} is empty")
    for name in found:
        print(f"{apk}: {name} contains a path of the computer that built it")
    if not found:
        print(f"{apk}: {len(entries)} files, no path of the computer that built it")
    return not found


if len(sys.argv) < 2:
    sys.exit(__doc__)
if not all([check(apk) for apk in sys.argv[1:]]):
    sys.exit(1)
