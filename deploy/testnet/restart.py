#!/usr/bin/env python3
"""Cut every container of the running rehearsal at once, as a power loss of the computer does, and start all again.

The helpers start before the nodes, which is the worst order: with automatic addresses in the range of the fixed
ones, a helper took the address of the RPC node and the node stayed down. Needs the rehearsal and its monitoring."""

import subprocess
import sys
import time

PROJECT = "wanger-testnet"
NODES = ["val0", "val1", "val2", "val3", "sentry0a", "sentry0b", "sentry1", "sentry2", "sentry3", "seed", "archive", "rpc"]


def docker(*arguments):
    done = subprocess.run(["docker", *arguments], capture_output=True, text=True)
    return done.returncode, done.stdout.strip(), done.stderr.strip()


def height(node):
    """The last block of a node, or -1 when it does not answer."""
    code, out, _ = docker("exec", f"{PROJECT}-{node}-1", "wangerd", "status", "--home", "/node", "--node", address(node), "--output", "json")
    if code:
        return -1
    at = out.find('"latest_block_height":"')
    return int(out[at + 23 :].split('"')[0]) if at >= 0 else -1


def address(node):
    _, out, _ = docker("inspect", f"{PROJECT}-{node}-1", "--format", "{{json .Config.Healthcheck.Test}}")
    return next((w for w in out.replace('"', " ").replace(",", " ").split() if w.startswith("tcp://")), "tcp://127.0.0.1:26657")


def main():
    _, out, _ = docker("ps", "--filter", f"label=com.docker.compose.project={PROJECT}", "--format", '{{.Label "com.docker.compose.service"}}')
    services = out.split()
    missing = [n for n in NODES if n not in services]
    if missing:
        sys.exit(f"not running before the test: {missing}")
    before = {n: height(n) for n in NODES}
    print("heights before the cut", before)
    if min(before.values()) < 1:
        sys.exit("a node gives no height before the test")

    names = [f"{PROJECT}-{s}-1" for s in services]
    code, _, err = docker("kill", *names)
    if code:
        sys.exit(f"cut failed: {err}")
    failed = []
    helpers = sorted(s for s in services if s not in NODES and s != "signer0")
    for service in [*helpers, "signer0", *NODES]:
        code, _, err = docker("start", f"{PROJECT}-{service}-1")
        if code:
            failed.append(service)
            print(f"{service} did not start: {err}")
    if failed:
        sys.exit(f"FAIL: {failed}")

    top, end = max(before.values()), time.time() + 180
    while time.time() < end:
        now = {n: height(n) for n in NODES}
        if min(now.values()) >= top + 5:
            print("heights after the cut ", now)
            print(f"PASS: {len(services)} containers came back and every node is at least 5 blocks past the cut")
            return
        time.sleep(3)
    sys.exit(f"FAIL: after 180 s the nodes are at {now}, wanted {top + 5}")


main()
