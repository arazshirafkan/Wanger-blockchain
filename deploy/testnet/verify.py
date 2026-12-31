#!/usr/bin/env python3
"""Check the running rehearsal from the outside: separation, limits against abuse, faults, equal state.

Needs "make testnet-up". It stops and cuts off containers of the rehearsal and repairs them again. All on one computer: it proves
the configuration, not the behaviour of independent operators.
"""

import concurrent.futures
import http.client
import json
import os
import re
import socket
import subprocess
import sys
import time
import urllib.request

PROJECT = "wanger-testnet"
RPC, EXPLORER, WALLET = 18080, 18081, 18082
VALIDATORS = {"val0": "172.31.1.2", "val1": "172.31.2.2", "val2": "172.31.3.2", "val3": "172.31.4.2"}


def run(*args: str, check: bool = True) -> str:
    done = subprocess.run(args, capture_output=True, text=True)
    if check and done.returncode:
        sys.exit(f"FAILED: {' '.join(args)}\n{done.stdout}{done.stderr}")
    return done.stdout + done.stderr


def container(service: str) -> str:
    return f"{PROJECT}-{service}-1"


def compose(*args: str) -> None:
    run("docker", "compose", "-p", PROJECT, *args)


def get(port: int, path: str) -> dict:
    with urllib.request.urlopen(f"http://127.0.0.1:{port}{path}", timeout=10) as answer:
        return json.load(answer)


def ok(what: str) -> None:
    print(f"ok: {what}", flush=True)


def need(condition: object, what: str) -> None:
    if not condition:
        sys.exit(f"FAILED: {what}")


def height() -> int:
    return int(get(RPC, "/status")["result"]["sync_info"]["latest_block_height"])


def until(what: str, seconds: float, done) -> None:
    end, last = time.monotonic() + seconds, None
    while time.monotonic() < end:
        try:
            if done():
                return
            last = None
        except (OSError, KeyError, ValueError, http.client.HTTPException) as error:
            last = error
        time.sleep(0.5)
    sys.exit(f"FAILED: {what} did not happen in {seconds} s ({last})")


def grows(blocks: int = 3, seconds: float = 60) -> None:
    goal = height() + blocks
    until(f"height {goal}", seconds, lambda: height() >= goal)


def signs(number: int) -> bool:
    """Is the validator among the signers of the newest block?"""
    commit = get(RPC, "/commit")["result"]["signed_header"]["commit"]["signatures"]
    return ADDRESSES[number] in {s["validator_address"] for s in commit if s["block_id_flag"] == 2}


def volume(command: str) -> str:
    return run("docker", "run", "--rm", "--network", "none", "-v", f"{PROJECT}_network:/n:ro", "--entrypoint", "sh", "wanger/wangerd-tools:devnet", "-c", command)


def separation() -> None:
    """Runs a stranger next to the public nodes and tries every door."""
    doors = {f"{ip}:{port}": False for ip in [*VALIDATORS.values(), "172.31.5.2", "172.31.5.3"] for port in (26656, 26657, 26659, 26660, 9470)}
    public = [f"172.31.0.{n}" for n in (10, 11, 12, 13, 14, 15, 16, 17)]
    doors |= {f"{ip}:26656": True for ip in public}
    doors |= {f"{ip}:{port}": False for ip in public for port in (26657, 26660, 1317, 9090)}
    tests = " ".join(d.replace(":", "/") for d in doors)
    script = f"for d in {tests}; do (nc -z -w 2 ${{d%/*}} ${{d#*/}} 2>/dev/null && echo $d open || echo $d shut) & done; wait"
    out = run("docker", "run", "--rm", "--network", f"{PROJECT}_p2p", "--entrypoint", "sh", "wanger/wangerd-tools:devnet", "-c", script)
    found = {k.replace("/", ":"): v == "open" for k, v in (line.split() for line in out.splitlines())}
    wrong = {d: found.get(d) for d, want in doors.items() if found.get(d) != want}
    need(not wrong, f"these doors are not as they should be: {wrong}")
    ok(f"a stranger reaches the P2P port of the 8 public nodes and none of {sum(not v for v in doors.values())} other doors")

    ports = run("docker", "ps", "--filter", f"label=com.docker.compose.project={PROJECT}", "--format", "{{.Ports}}")
    need(not re.search(r"(0\.0\.0\.0|\[::\]):\d+->", ports), "a port is published on all addresses")
    ok("every published port is on 127.0.0.1")


def secrecy() -> None:
    """Comes last: nodes write their address books every two minutes."""
    files = "/n/seed/config/addrbook.json /n/rpc/config/addrbook.json /n/archive/config/addrbook.json"
    until("the address books", 130, lambda: volume(f"ls {files} 2>/dev/null").count("json") == 3)
    ids = {v: volume(f"wangerd comet show-node-id --home /n/{v}").strip() for v in VALIDATORS}
    books = volume(f"cat {files}")
    peers = json.dumps(get(RPC, "/status"))
    leaked = [v for v, i in ids.items() if i in books or i in peers]
    need(len(books) > 500 and not leaked, f"the public nodes know the validators {leaked}")
    # A node always writes a key file. With a signer it must be one that validates nothing.
    spare = json.loads(volume("cat /n/val0/config/priv_validator_key.json"))["address"]
    need(spare not in ADDRESSES, "val0 holds the key of a validator although it has a signer")
    ok("no public node knows the address or id of a validator, and the key of val0 is only in its signer")


def raw(port: int, data: bytes = b"") -> socket.socket:
    s = socket.create_connection(("127.0.0.1", port), 5)
    s.settimeout(12)
    if data:
        s.sendall(data)
    return s


def closed_after(s: socket.socket) -> float:
    begin = time.monotonic()
    try:
        while s.recv(4096):
            pass
    except ConnectionError:
        pass
    except TimeoutError:
        return 99
    return time.monotonic() - begin


def status(port: int, method: str, path: str, body: bytes | None = None, headers: dict | None = None) -> int:
    c = http.client.HTTPConnection("127.0.0.1", port, timeout=20)
    try:
        c.request(method, path, body, headers or {})
        return c.getresponse().status
    except (BrokenPipeError, ConnectionResetError):
        return 413  # refused while it was still being sent
    finally:
        c.close()


# Another client: a container on the same network as the proxy has its own address.
NEIGHBOUR = "for i in 1 2 3 4 5 6 7 8 9 10; do wget -qO- -T 3 http://proxy:8080/health >/dev/null && echo fine; sleep 0.3; done"


def abuse() -> None:
    for path in ("/net_info", "/dump_consensus_state", "/genesis", "/broadcast_tx_commit?tx=0x00", "/dial_peers", "/unsafe_flush_mempool", "/metrics", "/node_info/../metrics"):
        need(status(RPC, "GET", path) == 404, f"the proxy passes {path}")
    need(status(RPC, "POST", "/", b"x" * 400_000) == 413, "a large body is accepted")
    ok("8 internal addresses and a large body are refused")

    # 200 connections of one client that say nothing, 20 that send one byte a second. Others must not notice.
    idle = [raw(RPC) for _ in range(200)]
    slow = [raw(RPC, b"POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 1000\r\nX-A: ") for _ in range(20)]
    with concurrent.futures.ThreadPoolExecutor(64) as pool:
        neighbour = pool.submit(run, "docker", "run", "--rm", "--network", f"{PROJECT}_edge", "--entrypoint", "sh", "wanger/wangerd-tools:devnet", "-c", NEIGHBOUR)
        for _ in range(3):
            time.sleep(1)
            for s in slow:
                try:
                    s.sendall(b"a")
                except OSError:
                    pass
        times = list(pool.map(closed_after, idle + slow))
        need(max(times) < 10, f"a silent client keeps a connection for {max(times):.0f} s")
        need(neighbour.result().count("fine") == 10, "another client suffered from idle connections")
        ok(f"200 silent and 20 slow connections are closed after at most {max(times) + 3:.0f} s; another client was served all the time")

        flood = list(pool.map(lambda _: status(RPC, "GET", "/status"), range(400)))
        need(flood.count(429) > 200 and set(flood) <= {200, 429}, f"flood: {sorted(set(flood))}, {flood.count(429)} refused")
        until("service after a flood", 5, lambda: status(RPC, "GET", "/status") == 200)
        ok(f"flood of 400 requests: {flood.count(200)} answered, {flood.count(429)} refused, served again right after it")

    time.sleep(2)
    upgrade = {"Upgrade": "websocket", "Connection": "Upgrade", "Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "AAAAAAAAAAAAAAAAAAAAAA=="}
    text = "GET /websocket HTTP/1.1\r\nHost: x\r\n" + "".join(f"{k}: {v}\r\n" for k, v in upgrade.items()) + "\r\n"
    sockets = [raw(RPC, text.encode()) for _ in range(6)]
    answers = sorted(s.recv(64).split()[1].decode() for s in sockets)
    need(answers == ["101"] * 3 + ["429"] * 3, f"WebSockets of one client: {answers}")
    for s in sockets:
        s.close()
    until("a new WebSocket after the others closed", 5, lambda: raw(RPC, text.encode()).recv(64).split()[1] == b"101")
    ok("one client gets 3 WebSockets, and a new one after it closed the others")

    for port in (EXPLORER, WALLET):
        with urllib.request.urlopen(f"http://127.0.0.1:{port}/", timeout=5) as page:
            policy = page.headers["Content-Security-Policy"] or ""
            need("frame-ancestors 'none'" in policy and "unsafe" not in policy, "the page has a weak content security policy")
    need(status(EXPLORER, "GET", "/faucet/healthz") == 404, "the explorer passes requests to the faucet")
    ok("explorer and wallet send their security rules")


def sentry_peers(address: str) -> int:
    out = run("docker", "run", "--rm", "--network", f"{PROJECT}_v0", "--entrypoint", "wget", "wanger/wangerd-tools:devnet", "-qO-", f"http://{address}:26660/metrics")
    return int(sum(float(line.split()[-1]) for line in out.splitlines() if line.startswith("cometbft_p2p_peers{")))


def faults() -> None:
    # A new sentry first knows its validator and the other sentry only. It asks for more addresses every 30 s. Until it has some, the two are
    # not a replacement for each other. An operator must wait for the same thing: docs/deployment/MULTI_MACHINE_DEPLOYMENT.md.
    for address in ("172.31.1.10", "172.31.1.11"):
        until(f"the sentry {address} to have friends outside", 120, lambda a=address: sentry_peers(a) >= 4)
    cut = {s: f"172.31.0.{n}" for s, n in (("sentry1", 12), ("sentry2", 13), ("sentry3", 14))}
    try:
        compose("kill", "sentry0a")
        grows()
        until("a block signed by val0", 30, lambda: signs(0))
        ok("one of two sentries dies: its validator goes on")

        compose("kill", "signer0")
        grows()
        until("a block without val0", 30, lambda: not signs(0))
        compose("start", "signer0", "sentry0a")
        until("val0 to sign again", 60, lambda: signs(0))
        ok("the signer dies: the network goes on, and val0 signs again when it is back")

        for s in ("sentry1", "sentry2"):
            run("docker", "network", "disconnect", f"{PROJECT}_p2p", container(s))
        until("the chain to stop", 40, lambda: (lambda h: (time.sleep(8), height() == h)[1])(height()))
        stopped = height()
        ready = status(EXPLORER, "GET", "/api/readyz")
        ok(f"two of four validators are cut off: no block after {stopped} (gateway readiness: {ready})")
    finally:
        for s in ("sentry1", "sentry2"):
            run("docker", "network", "connect", "--ip", cut[s], f"{PROJECT}_p2p", container(s), check=False)
    until("blocks after the split", 120, lambda: height() >= stopped + 3)
    ok("the network goes on after the split")

    begin = time.monotonic()
    compose("restart", "rpc")
    until("the RPC node to catch up", 60, lambda: not get(RPC, "/status")["result"]["sync_info"]["catching_up"])
    until("the gateway to follow", 60, lambda: status(EXPLORER, "GET", "/api/readyz") == 200)
    ok(f"the RPC node restarted; everything behind it serves again after {time.monotonic() - begin:.0f} s")


def agreement() -> None:
    goal = height()
    time.sleep(3)
    hashes = {}
    for service in [*VALIDATORS, "sentry0a", "sentry0b", "sentry1", "sentry2", "sentry3", "seed", "archive"]:
        out = run("docker", "exec", container(service), "/usr/bin/wangerd", "query", "block", "--type=height", str(goal), "--home", "/node", "--node", "tcp://127.0.0.1:26657", "-o", "json", check=False)
        found = re.search(r'"app_hash":\s*"([^"]+)"', out)
        hashes[service] = found.group(1) if found else out[-200:]
    need(len(set(hashes.values())) == 1, f"different states at height {goal}: {hashes}")
    ok(f"{len(hashes)} nodes have the same state at height {goal}")


NODES = [*VALIDATORS, "sentry0a", "sentry0b", "sentry1", "sentry2", "sentry3", "seed", "rpc", "archive"]
NEXT = "wanger/wangerd:rehearsal-v2"


def operator(home: str, key: str, *command: str) -> dict:
    """Runs wangerd with the keys of one home on the inner network."""
    out = run(
        "docker", "run", "--rm", "--network", f"{PROJECT}_back", "-v", f"{PROJECT}_network:/n", "--entrypoint", "wangerd", "wanger/wangerd-tools:devnet",
        *command, "--from", key, "--home", f"/n/{home}", "--keyring-backend", "test", "--node", "tcp://rpc:26657", "--chain-id", "wanger-local-1",
        "--fees", "10000uwang", "--gas", "400000", "--yes", "-o", "json",
    )  # fmt: skip
    answer = json.loads(out[out.index("{") : out.rindex("}") + 1])
    need(answer["code"] == 0, f"{command}: {answer}")
    until("the transaction in a block", 30, lambda: get(RPC, f"/tx?hash=0x{answer['txhash']}")["result"]["tx_result"]["code"] == 0)
    return answer


def upgrade() -> None:
    """The operators vote for a new release, all nodes stop at its height, and the new image goes on. Needs "make docker-rehearsal"."""
    gov = get(RPC, "/cosmos/auth/v1beta1/module_accounts/gov")["account"]
    authority = gov.get("value", gov).get("address") or gov["base_account"]["address"]
    goal = height() + 75  # a minute of voting at more than one second for each block
    plan = {"name": "rehearsal-v2", "height": str(goal), "info": ""}
    proposal = {
        "title": "Rehearsal", "summary": "Upgrade", "deposit": "10000000uwang",
        "messages": [{"@type": "/cosmos.upgrade.v1beta1.MsgSoftwareUpgrade", "authority": authority, "plan": plan}],
    }  # fmt: skip
    run("docker", "run", "--rm", "-v", f"{PROJECT}_network:/n", "-e", f"P={json.dumps(proposal)}", "--entrypoint", "sh", "wanger/wangerd-tools:devnet", "-c", 'printf %s "$P" > /n/accounts/plan.json')
    supply = get(RPC, "/cosmos/bank/v1beta1/supply/by_denom?denom=uwang")["amount"]["amount"]
    operator("accounts", "alice", "tx", "gov", "submit-proposal", "/n/accounts/plan.json")
    number = max(int(p["id"]) for p in get(RPC, "/cosmos/gov/v1/proposals?pagination.reverse=true")["proposals"])
    for v in VALIDATORS:
        operator(v, "operator", "tx", "gov", "vote", str(number), "yes")
    ok(f"all validators voted for the upgrade at height {goal}")
    # The block of the upgrade is stored but not executed, so /status is no help.
    executed = lambda: int(get(RPC, "/abci_info")["result"]["response"]["last_block_height"])  # noqa: E731
    until("the halt", 240, lambda: executed() == goal - 1)
    time.sleep(6)
    need(executed() == goal - 1, "the old release went on")
    switch(goal, supply)


def switch(goal: int, supply: str) -> None:
    os.environ["WANGERD_IMAGE"] = NEXT
    begin = time.monotonic()
    run("docker", "compose", "-f", "deploy/testnet/compose.yml", "up", "-d", "--no-deps", *NODES)
    until("blocks of the new release", 120, lambda: height() >= goal + 3)
    ok(f"the network runs the new release, {time.monotonic() - begin:.0f} s after the start of the change")
    need(get(RPC, "/cosmos/bank/v1beta1/supply/by_denom?denom=uwang")["amount"]["amount"] == supply, "the supply changed")
    until("val0 to sign with its remote signer", 60, lambda: signs(0))
    until("the gateway to follow", 60, lambda: status(EXPLORER, "GET", "/api/readyz") == 200)
    agreement()


PARTS = {"separation": separation, "abuse": abuse, "faults": faults, "agreement": agreement, "secrecy": secrecy}
if __name__ == "__main__":
    until("the first blocks", 120, lambda: height() >= 3)
    ADDRESSES = [
        json.loads(volume(f"cat /n/{p}/priv_validator_key.json"))["address"] for p in ("signer0", "val1/config", "val2/config", "val3/config")
    ]
    if os.getenv("CI"):
        print(run("docker", "stats", "--no-stream", "--format", "{{.Name}} {{.MemUsage}} {{.CPUPerc}}"))
    for name in sys.argv[1:] or PARTS:
        {**PARTS, "upgrade": upgrade}[name]()
