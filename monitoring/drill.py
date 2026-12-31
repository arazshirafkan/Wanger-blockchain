#!/usr/bin/env python3
"""Break the running devnet and check that the right alerts reach Alertmanager, and end again.

Needs "make devnet-up monitoring-up". It stops containers of the devnet and starts them again.
"""

import json
import re
import subprocess
import sys
import time
import urllib.parse
import urllib.request

COMPOSE = ["docker", "compose", "-p", "wanger-devnet"]

# This counter does not exist before a mempool was full. TestReliability checks its name while that happens.
ONLY_AFTER_THE_FIRST = {"cometbft_mempool_rejected_txs"}


def get(url: str):
    with urllib.request.urlopen(url, timeout=5) as answer:
        return json.load(answer)


def alerts() -> set[str]:
    """Active alerts in Alertmanager, also those that a bigger alert hides, as name or name/node."""
    found = set()
    for alert in get("http://127.0.0.1:9093/api/v2/alerts?active=true&inhibited=true"):
        labels = alert["labels"]
        found |= {labels["alertname"], f"{labels['alertname']}/{labels.get('node', '')}"}
    return found


def compose(*args: str) -> None:
    subprocess.run([*COMPOSE, *args], check=True, capture_output=True)


def wait(what: str, seconds: int, expected=frozenset(), absent=frozenset()) -> None:
    started, now = time.monotonic(), set()
    while time.monotonic() - started < seconds:
        now = alerts()
        if expected <= now and not absent & now:
            print(f"ok after {time.monotonic() - started:3.0f} s: {what}", flush=True)
            return
        time.sleep(1)
    sys.exit(f"FAILED: {what}: missing {sorted(expected - now)}, unexpected {sorted(absent & now)}")


def query(expression: str) -> list:
    return get("http://127.0.0.1:9095/api/v1/query?query=" + urllib.parse.quote(expression))["data"]["result"]


def problem(targets: int = 13) -> str:
    """What is missing before the drill can start; empty when the monitoring sees everything."""
    try:
        up = query("count(up == 1)")
        if not up or up[0]["value"][1] != str(targets):
            return f"{targets} targets should be up, got {up}"
        rules = [r for g in get("http://127.0.0.1:9095/api/v1/rules")["data"]["groups"] for r in g["rules"]]
        # An alert on a metric that does not exist would never fire and nobody would know.
        names = {n for r in rules for n in re.findall(r"\b(?:cometbft|process|node|wanger|probe|nginx)_[a-z_]+\b", r["query"])}
        names -= ONLY_AFTER_THE_FIRST
        missing = [n for n in sorted(names) if not query(f"last_over_time({n}[2m])")]
        if missing:
            return f"alerts use metrics that do not exist: {missing}"
        if not query('node_filesystem_avail_bytes{mountpoint="/"}'):
            return "the free disk space is unknown"
        alerts()
        print(f"ok: {len(rules)} alerts use {len(names)} metrics and all of them exist", flush=True)
        return ""
    except OSError as error:  # still starting
        return str(error)


def ready(targets: int = 13) -> None:
    started = time.monotonic()
    while reason := problem(targets):
        if time.monotonic() - started > 120:
            sys.exit(f"FAILED: {reason}")
        time.sleep(2)


def main() -> None:
    trouble = {"NodeDown", "RpcDown", "ValidatorsMissing", "QuorumAtRisk", "ChainHalted", "DoubleSigning", "TargetDown", "NodeBehind"}
    ready()
    wait("the healthy network has no alert", 120, absent=trouble)
    try:
        compose("stop", "node3")
        wait("one validator down is noticed", 150, {"NodeDown/node3", "RpcDown/node3", "ValidatorsMissing", "QuorumAtRisk"}, {"ChainHalted"})
        compose("stop", "node2")
        wait("the stopped chain is noticed", 150, {"ChainHalted", "NodeDown/node2"})
    finally:
        compose("start", "node2", "node3")
    wait("all alerts end after the repair, the restarts are reported", 240, {"NodeRestarted/node2", "NodeRestarted/node3"}, trouble)


if __name__ == "__main__":
    main()
