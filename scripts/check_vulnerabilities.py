#!/usr/bin/env python3
"""Run govulncheck on the Go programs and fail on every reachable vulnerability that has no accepted reason here.

Usage: check_vulnerabilities.py <govulncheck package@version>
"""

import json
import pathlib
import subprocess
import sys

# Vulnerability id: reason why it is accepted for now. Empty since GO-2026-5932 was removed.
ACCEPTED: dict[str, str] = {}

chain = pathlib.Path(__file__).resolve().parent.parent / "chain"

# govulncheck cannot judge a module that is replaced by a local folder, so its silence about
# x/crypto/openpgp proves nothing. This does: the only package with that name is our own
# adapter to the maintained ProtonMail/go-crypto (docs/security/OPENPGP_REMEDIATION.md).
listing = subprocess.run(
    ["go", "list", "-deps", "-test", "-tags", "e2e sims rehearsal load", "-f", "{{.ImportPath}} {{.Dir}}", "./..."],
    cwd=chain, capture_output=True, text=True, check=True,
).stdout
adapter = chain / "third_party" / "openpgp"
for line in listing.splitlines():
    name, _, folder = line.partition(" ")
    if name.startswith("golang.org/x/crypto/openpgp") and (name, folder) != ("golang.org/x/crypto/openpgp/armor", str(adapter / "armor")):
        sys.exit(f"unmaintained OpenPGP code is compiled in: {name} from {folder}")
if "github.com/ProtonMail/go-crypto/openpgp/armor " not in listing:
    sys.exit("the OpenPGP adapter does not use the maintained package any more")
print("no unmaintained OpenPGP code is compiled in")

summaries, reachable = {}, {}
for module in (chain, chain.parent / "gateway"):  # the gateway contains the Go SDK
    run = subprocess.run(["go", "run", sys.argv[1], "-format", "json", "./..."], cwd=module, capture_output=True, text=True)
    if run.returncode:
        sys.exit(run.stderr or "govulncheck failed")

    decoder, text, position, found = json.JSONDecoder(), run.stdout, 0, False
    while position < len(text):
        if text[position].isspace():
            position += 1
            continue
        message, position = decoder.raw_decode(text, position)
        if "osv" in message:
            found = True
            summaries[message["osv"]["id"]] = message["osv"].get("summary", "")
        finding = message.get("finding")
        # The first frame names a function only when our code can reach it.
        if finding and finding["trace"][0].get("function"):
            reachable[finding["osv"]] = finding.get("fixed_version", "no fix")
    if not found:
        sys.exit(f"govulncheck returned no data for {module.name}")

new = [i for i in sorted(reachable) if i not in ACCEPTED]
for i in sorted(reachable):
    print(f"{'ACCEPTED' if i in ACCEPTED else 'NEW     '} {i} fixed in: {reachable[i]} | {summaries.get(i, '')}")
for i in set(ACCEPTED) - set(reachable):
    print(f"no longer reachable, remove the exception: {i}")
print(f"{len(reachable)} reachable, {len(new)} not accepted")
sys.exit(bool(new))
