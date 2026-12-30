#!/usr/bin/env python3
"""Run govulncheck on the chain and fail on every reachable vulnerability that has no accepted reason here.

Usage: check_vulnerabilities.py <govulncheck package@version>
"""

import json
import pathlib
import subprocess
import sys

ACCEPTED = {
    "GO-2026-5932": "x/crypto/openpgp is unmaintained and has no fix. The SDK uses only its text armor, for keys that a "
    "user exports or imports on their own computer. Nodes do not parse it from the network. Review at each SDK upgrade.",
}

chain = pathlib.Path(__file__).resolve().parent.parent / "chain"
run = subprocess.run(["go", "run", sys.argv[1], "-format", "json", "./..."], cwd=chain, capture_output=True, text=True)
if run.returncode:
    sys.exit(run.stderr or "govulncheck failed")

summaries, reachable, position = {}, {}, 0
decoder, text = json.JSONDecoder(), run.stdout
while position < len(text):
    if text[position].isspace():
        position += 1
        continue
    message, position = decoder.raw_decode(text, position)
    if "osv" in message:
        summaries[message["osv"]["id"]] = message["osv"].get("summary", "")
    finding = message.get("finding")
    # The first frame names a function only when our code can reach it.
    if finding and finding["trace"][0].get("function"):
        reachable[finding["osv"]] = finding.get("fixed_version", "no fix")

if not summaries:
    sys.exit("govulncheck returned no data")
new = [i for i in sorted(reachable) if i not in ACCEPTED]
for i in sorted(reachable):
    print(f"{'ACCEPTED' if i in ACCEPTED else 'NEW     '} {i} fixed in: {reachable[i]} | {summaries.get(i, '')}")
for i in set(ACCEPTED) - set(reachable):
    print(f"no longer reachable, remove the exception: {i}")
print(f"{len(reachable)} reachable, {len(new)} not accepted")
sys.exit(bool(new))
