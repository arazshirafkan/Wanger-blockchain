#!/usr/bin/env python3
"""Read "go test -v" from the input, print a short summary, and fail if a test was skipped or none ran.

go test counts a skipped test as a success and says so only with -v. Usage: go test -v ... | count_tests.py <lowest number of subtests>
"""

import re
import sys

results: dict[str, list[str]] = {"PASS": [], "SKIP": [], "FAIL": []}
tail: list[str] = []
verdict = False
for line in sys.stdin:
    tail = [*tail[-400:], line]
    if found := re.match(r"\s*--- (PASS|SKIP|FAIL): (\S+)", line):
        results[found[1]].append(found[2])
    elif "skipping: " in line:
        print(line.strip())
    verdict |= bool(re.match(r"ok\s", line))
subtests = [name for name in results["PASS"] if "/" in name]
print(f"{len(results['PASS'])} passed, of them {len(subtests)} subtests; {len(results['SKIP'])} skipped: {results['SKIP']}; {len(results['FAIL'])} failed: {results['FAIL']}")
if results["FAIL"] or results["SKIP"] or not verdict or len(subtests) < int(sys.argv[1]):
    sys.stdout.writelines(tail)
    sys.exit("FAILED: a test failed, was skipped, or did not run")
