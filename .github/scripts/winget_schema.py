"""Validate a WinGet manifest folder against the JSON schemas its files declare.

Each GoReleaser-generated file names its schema in a `# yaml-language-server: $schema=...`
comment; that schema is downloaded and the file is checked against it. Exits 1 on any error.

Usage: python winget_schema.py <manifest-dir>
"""

import json
import pathlib
import re
import sys
import urllib.request

import jsonschema
import yaml

SCHEMA_RE = re.compile(r"^#\s*yaml-language-server:\s*\$schema=(\S+)", re.MULTILINE)


def main() -> int:
    folder = pathlib.Path(sys.argv[1])
    files = sorted(folder.glob("*.yaml"))
    if not files:
        print(f"no manifests in {folder}")
        return 1

    ok = True
    for path in files:
        text = path.read_text(encoding="utf-8")
        match = SCHEMA_RE.search(text)
        if not match:
            print(f"{path.name}: no $schema comment")
            ok = False
            continue
        url = match.group(1)
        with urllib.request.urlopen(url, timeout=30) as response:
            schema = json.load(response)
        errors = list(jsonschema.Draft7Validator(schema).iter_errors(yaml.safe_load(text)))
        print(f"{path.name}: {url} -> {'OK' if not errors else 'FAIL'}")
        for error in errors:
            ok = False
            print(f"  {list(error.path)}: {error.message}")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
