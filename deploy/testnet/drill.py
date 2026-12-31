#!/usr/bin/env python3
"""Break the running rehearsal and check that the alerts reach the pager, and end again.

Needs "make testnet-up testnet-monitoring-up". It stops containers of the rehearsal and starts them again.
"""

import concurrent.futures
import json
import pathlib
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.request

sys.path.insert(0, str(pathlib.Path(__file__).parents[2] / "monitoring"))
import drill  # noqa: E402
import verify  # noqa: E402

drill.COMPOSE[:] = ["docker", "compose", "-p", "wanger-testnet"]
SERIOUS = {"NodeDown", "RpcDown", "SignerDown", "SignerIdle", "SignerRefuses", "ServiceDown", "ValidatorsMissing", "QuorumAtRisk", "ChainHalted", "DoubleSigning", "IndexBroken", "RpcAbuse", "FewPeers", "TargetDown", "NodeBehind", "OwnValidatorSilent"}  # fmt: skip


def dashboards() -> None:
    """Every query of every dashboard must work, and nearly all must find something."""
    empty = []
    count = 0
    for board in drill.get("http://127.0.0.1:3000/api/search?tag=wanger"):
        for panel in drill.get(f"http://127.0.0.1:3000/api/dashboards/uid/{board['uid']}")["dashboard"]["panels"]:
            for target in panel["targets"]:
                count += 1
                if not drill.query(target["expr"].replace("$role", ".*")) and panel["type"] != "table":
                    empty.append(f"{board['title']}: {panel['title']}")
    if count < 70 or empty:
        sys.exit(f"FAILED: {count} queries, without data: {empty}")
    print(f"ok: all {count} queries of the dashboards have data", flush=True)


def visit() -> None:
    """One request of each kind, so that the counters exist."""
    api = "http://127.0.0.1:18081/api"
    for path, data, headers in (("/v1/network", None, {}), ("/v1/transactions", b"{}", {}), ("/v1/usage", None, {"Authorization": "Bearer x"}), ("/node/nothing", None, {})):
        try:
            urllib.request.urlopen(urllib.request.Request(api + path, data, headers), timeout=5).close()
        except urllib.error.HTTPError:
            pass  # three of them must be refused


def flood(stop: threading.Event) -> None:
    def ask(_: int) -> None:
        try:
            urllib.request.urlopen("http://127.0.0.1:18081/api/v1/network", timeout=5).close()
        except urllib.error.HTTPError:
            pass  # refused: that is the point

    with concurrent.futures.ThreadPoolExecutor(8) as pool:
        while not stop.is_set():
            list(pool.map(ask, range(16)))
            time.sleep(0.5)


def guess_keys() -> None:
    """Somebody tries API keys, slowly enough to stay below the limit of requests."""
    for _ in range(130):
        try:
            request = urllib.request.Request("http://127.0.0.1:18081/api/v1/usage", headers={"Authorization": "Bearer guess"})
            urllib.request.urlopen(request, timeout=5).close()
        except urllib.error.HTTPError:
            pass
        time.sleep(0.15)


def release() -> None:
    """A validator that was away for half of the window of 50 blocks is jailed. Its operator brings it back after a minute."""

    def free() -> bool:
        validators = verify.get(verify.EXPLORER, "/api/v1/validators")["validators"]
        return all(v["status"] == "bonded" for v in validators)

    verify.until("an answer of the gateway", 60, lambda: free() or True)
    if free():
        return
    time.sleep(62)
    verify.operator("val0", "operator", "tx", "slashing", "unjail")
    verify.until("val0 in the active set", 30, free)
    print("ok: val0 was jailed for its absence, and its operator released it", flush=True)


def messages() -> set[tuple[str, str]]:
    """What the pager was told: alert, and firing or resolved."""
    lines = subprocess.run([*drill.COMPOSE, "logs", "--no-log-prefix", "pager"], capture_output=True, text=True, check=True).stdout.splitlines()
    found = [json.loads(json.loads(line)["message"]) for line in lines if line.startswith('{"message"')]
    return {(a["labels"]["alertname"], a["status"]) for m in found for a in m["alerts"]}


def told(*names: str) -> None:
    """Keep the fault until the message is out: Alertmanager waits 5 s, and says nothing about an alert that ends before that."""
    verify.until(f"messages about {names}", 60, lambda: {(n, "firing") for n in names} <= messages())


def main() -> None:
    release()
    visit()
    drill.ready(22)
    drill.wait("the healthy rehearsal has no alert", 120, absent=SERIOUS)
    stop = threading.Event()
    attacker = threading.Thread(target=flood, args=(stop,))
    try:
        attacker.start()
        drill.compose("stop", "signer0", "gateway")
        drill.wait("signer and gateway are down", 120, {"SignerDown/val0", "ServiceDown/gateway", "OwnValidatorSilent/val0"}, {"ChainHalted", "RpcAbuse"})
        told("SignerDown", "ServiceDown", "OwnValidatorSilent")
        drill.compose("start", "signer0", "gateway")
        drill.wait("the flood is noticed", 120, {"RpcAbuse"}, {"SignerDown", "ServiceDown"})
        told("RpcAbuse")
        stop.set()
        drill.compose("stop", "val0", "rpc")
        drill.wait("a signer without its node, services without theirs", 150, {"SignerIdle/val0", "NodeDown/val0", "NodeDown/rpc", "RpcDown/rpc", "ServiceDown/gateway"}, {"ChainHalted"})
        told("SignerIdle", "NodeDown")
    finally:
        stop.set()
        drill.compose("start", "signer0", "gateway", "val0", "rpc")
    release()
    drill.wait("the first part ends", 240, absent=SERIOUS)
    link = "wanger-testnet_p2p"
    subprocess.run(["docker", "network", "disconnect", link, "wanger-testnet-archive-1"], check=True)
    try:
        guess_keys()
        drill.wait("a node is cut off, and somebody guesses keys", 180, {"FewPeers/archive", "NodeBehind/archive", "KeyGuessing"}, {"NodeDown", "ChainHalted"})
        told("FewPeers", "NodeBehind", "KeyGuessing")
    finally:
        subprocess.run(["docker", "network", "connect", "--ip", "172.31.0.17", link, "wanger-testnet-archive-1"], check=True)
    for _ in range(3):
        drill.compose("restart", "archive")
        time.sleep(15)  # Prometheus must see each start
    drill.wait("a node starts again and again", 90, {"RestartLoop/archive", "NodeRestarted/archive"}, {"ChainHalted"})
    told("RestartLoop")
    drill.wait("all alerts end after the repair", 240, absent=SERIOUS)
    time.sleep(15)
    got = messages()
    want = {(name, state) for name in ("SignerDown", "SignerIdle", "ServiceDown", "RpcAbuse", "NodeDown", "OwnValidatorSilent", "FewPeers", "NodeBehind") for state in ("firing", "resolved")}
    want |= {("KeyGuessing", "firing"), ("RestartLoop", "firing")}  # they look back 5 and 10 minutes, so their end takes that long
    if missing := want - got:
        sys.exit(f"FAILED: the pager got no message: {sorted(missing)}")
    print("ok: the pager got a message for the beginning and the end of each alert", flush=True)
    visit()  # the counters began again with the gateway
    time.sleep(12)
    dashboards()


if __name__ == "__main__":
    main()
