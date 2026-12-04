#!/usr/bin/env python3
"""Check drafted Confluence storage files against their originals before publishing.

Expects pairs in one directory: <id>.orig.xhtml (exported page) and <id>.xhtml (draft).
For each draft it checks XML well-formedness and reports images, page links, external
links and macros that were removed or added. Usage: validate_storage.py <dir> [id ...]
Exit status is 1 when any draft is not well-formed.
"""

import collections
import glob
import html.entities
import os
import re
import sys
import xml.dom.minidom


def well_formed(storage: str) -> None:
    def entity(match: re.Match) -> str:
        name = match.group(1)
        if name in ("amp", "lt", "gt", "quot", "apos"):
            return match.group(0)
        code = html.entities.name2codepoint.get(name)
        return f"&#{code};" if code else match.group(0)

    text = re.sub(r"&([A-Za-z][A-Za-z0-9]*);", entity, storage)
    xml.dom.minidom.parseString(f'<r xmlns:ac="ac" xmlns:ri="ri">{text}</r>')


def inventory(storage: str) -> dict:
    return {
        "images": collections.Counter(
            re.findall(r'<ri:attachment ri:filename="([^"]+)"', storage)
        ),
        "page links": collections.Counter(
            re.findall(r'ri:content-title="([^"]+)"', storage)
        ),
        "urls": collections.Counter(re.findall(r'href="([^"]+)"', storage)),
        "macros": collections.Counter(
            re.findall(r'ac:structured-macro ac:name="([^"]+)"', storage)
        ),
    }


def main() -> int:
    directory = sys.argv[1]
    ids = sys.argv[2:] or sorted(
        os.path.basename(path)[: -len(".orig.xhtml")]
        for path in glob.glob(os.path.join(directory, "*.orig.xhtml"))
    )
    ok = True
    for page in ids:
        original = open(
            os.path.join(directory, f"{page}.orig.xhtml"), encoding="utf-8"
        ).read()
        draft = open(os.path.join(directory, f"{page}.xhtml"), encoding="utf-8").read()
        try:
            well_formed(draft)
        except Exception as error:  # noqa: BLE001 - report any parser failure
            print(f"{page}: NOT WELL-FORMED: {error}")
            ok = False
            continue
        before, after = inventory(original), inventory(draft)
        notes = []
        for kind in before:
            removed, added = before[kind] - after[kind], after[kind] - before[kind]
            if removed:
                notes.append(f"{kind} removed {dict(removed)}")
            if added:
                notes.append(f"{kind} added {dict(added)}")
        print(f"{page}: " + ("; ".join(notes) if notes else "OK"))
    print("all well-formed" if ok else "ERRORS")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
