#!/usr/bin/env python3
"""Fail when a Markdown file links to a file of this repository that does not exist."""

import pathlib
import re
import sys

root = pathlib.Path(__file__).resolve().parent.parent
broken = []
for page in sorted(root.rglob("*.md")):
    if {"node_modules", "build", "data"} & set(page.relative_to(root).parts):
        continue
    for target in re.findall(r"\]\(([^)\s]+)\)", page.read_text(encoding="utf-8")):
        if re.match(r"[a-z]+:|#", target):
            continue
        if not (page.parent / target.split("#")[0]).exists():
            broken.append(f"{page.relative_to(root)}: {target}")
print("\n".join(broken) or "all links are fine")
sys.exit(bool(broken))
