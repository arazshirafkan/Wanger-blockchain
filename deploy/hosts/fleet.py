#!/usr/bin/env python3
"""Set up the machines of one operator over SSH: signers, validators, sentries, and others.

    fleet.py <machines.csv> install <directory with wangerd and wanger-signer>
    fleet.py <machines.csv> keys                         make keys on each machine; prints public parts only
    fleet.py <machines.csv> configure <genesis.json>     needs "keys"; --peer id@host:port for sentries of other operators, --seed likewise
    fleet.py <machines.csv> start | stop | status
    fleet.py <machines.csv> upgrade <directory>          one machine after the other; stops and goes back when one does not recover
    fleet.py <machines.csv> rollback                     back to the programs before the last upgrade, one machine after the other
    fleet.py <machines.csv> check                        rights of files, clock, disk, and ports that are open and should not be

upgrade and rollback change programs, never data. They are for releases that do not change the rules of the chain. The others need a vote:
docs/operations/UPGRADE_RUNBOOK.md.

--only name,name limits a command to some machines. Every command can be repeated.
Private keys are made on the machine that uses them, and this program never reads or copies one. Keys of accounts do not belong on servers:
make the genesis transaction on your own computer with "wangerd genesis gentx --pubkey ... --node-id ...".
SSH must already know the machines: unknown host keys are refused.
"""

import argparse
import concurrent.futures
import csv
import hashlib
import json
import pathlib
import re
import shlex
import socket
import subprocess
import sys
import time

HERE = pathlib.Path(__file__).resolve().parent
ROLES = ("signer", "validator", "sentry", "seed", "rpc-public", "rpc-private", "archive")
SSH = ["-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "StrictHostKeyChecking=yes"]
NODE, SIGNER, OWN = "/var/lib/wanger/node", "/var/lib/wanger/signer", "runuser -u wanger --"


class Machine:
    def __init__(self, row: dict):
        self.name, self.role, self.ssh = row["name"], row["role"], row["ssh"]
        self.private, self.public, self.serves = row["private"], row["public"], row["serves"].split()
        self.home, self.unit = (SIGNER, "wanger-signer") if self.role == "signer" else (NODE, "wangerd")

    def run(self, command: str, data: bytes = b"") -> str:
        """Run a command as root on the machine."""
        done = subprocess.run(["ssh", *SSH, "--", self.ssh, "set -eu; " + command], input=data, capture_output=True, timeout=300)
        if done.returncode:
            raise RuntimeError(f"{self.name}: {done.stderr.decode(errors='replace').strip() or done.stdout.decode(errors='replace').strip() or 'failed'}")
        return done.stdout.decode().strip()

    def put(self, data: bytes, path: str, mode: str = "644", owner: str = "root") -> None:
        """Write a file, so that never half of it is there."""
        path = shlex.quote(path)
        self.run(f"cat > {path}.new; chown {owner}: {path}.new; chmod {mode} {path}.new; mv {path}.new {path}", data)


def read(path: str) -> list[Machine]:
    with open(path, encoding="utf-8") as file:
        machines = [Machine(row) for row in csv.DictReader(line for line in file if not line.startswith("#"))]
    names = {m.name: m for m in machines}
    problems = [] if len(names) == len(machines) and machines else ["names must be there, and be unique"]
    for m in machines:
        if m.role not in ROLES:
            problems.append(f"{m.name}: unknown role {m.role}")
        if not re.fullmatch(r"[a-z0-9-]+", m.name) or m.ssh.startswith("-") or not re.fullmatch(r"[0-9a-fA-F.:]+", m.private):
            problems.append(f"{m.name}: name, ssh or private address is not valid")
        if (m.public == "-") != (m.role in ("signer", "validator")):
            problems.append(f"{m.name}: signers and validators have no public address, all others need one")
        if m.role in ("signer", "sentry") and (not m.serves or any(names.get(v) is None or names[v].role != "validator" for v in m.serves)):
            problems.append(f"{m.name}: a {m.role} serves validators of this list")
        if m.role == "validator":
            if not any(s.role == "sentry" and m.name in s.serves for s in machines):
                problems.append(f"{m.name}: a validator needs a sentry")
            if sum(s.role == "signer" and m.name in s.serves for s in machines) > 1:
                problems.append(f"{m.name}: two signers with one key would sign twice")
        if m.role == "signer" and len(m.serves) != 1:
            problems.append(f"{m.name}: a signer serves one validator")
    if problems:
        sys.exit("\n".join(problems))
    return machines


def programs(m: Machine, directory: str) -> dict[str, bytes]:
    """The programs of a machine, compared with SHA256SUMS if the directory has one, as every release does."""
    names = {"signer": ["wanger-signer"], "validator": ["wangerd", "wanger-signer"]}.get(m.role, ["wangerd"])
    # A release has the programs for two kinds of processors. Its names say which.
    arch = {"x86_64": "amd64", "aarch64": "arm64"}.get(m.run("uname -m"), "unknown")
    released = {name: f"{name}-linux-{arch}" for name in names}
    source = {name: released[name] if (pathlib.Path(directory) / released[name]).exists() else name for name in names}
    files = {name: (pathlib.Path(directory) / source[name]).read_bytes() for name in names}
    sums = pathlib.Path(directory) / "SHA256SUMS"
    if sums.exists():
        known = {line.split()[-1].lstrip("*").removeprefix("./"): line.split()[0] for line in sums.read_text(encoding="utf-8").splitlines() if line.strip()}
        for name, data in files.items():
            if known.get(source[name]) != hashlib.sha256(data).hexdigest():
                raise RuntimeError(f"{source[name]} does not fit SHA256SUMS")
    return files


def digest(m: Machine, name: str) -> str:
    return m.run(f"sha256sum /usr/local/bin/{name} 2> /dev/null | cut -c1-64 || true")


def install(m: Machine, args) -> str:
    m.run("id wanger > /dev/null 2>&1 || useradd --system --home-dir /var/lib/wanger --shell /usr/sbin/nologin wanger; install -d -o wanger -g wanger -m 700 /var/lib/wanger; install -d /etc/wanger")
    running = m.run(f"systemctl is-active {m.unit} || true") == "active"
    for binary, data in programs(m, args.path).items():
        if digest(m, binary) != hashlib.sha256(data).hexdigest():
            if running:
                raise RuntimeError(f"{m.name}: {m.unit} is running with another program. Use upgrade, which changes one machine at a time")
            m.put(data, f"/usr/local/bin/{binary}", "755")
    m.put((HERE / f"{m.unit}.service").read_bytes(), f"/etc/systemd/system/{m.unit}.service")
    if m.role != "signer":
        m.put((HERE.parent / "configure.sh").read_bytes(), "/etc/wanger/configure.sh", "755")
    m.run("systemctl daemon-reload")
    return "installed"


def keys(m: Machine, args) -> str:
    if m.role == "signer":
        m.run(f"{OWN} wanger-signer init --home {SIGNER}")
    else:
        m.run(f"[ -f {NODE}/config/node_key.json ] || {OWN} wangerd init {m.name} --home {NODE} --chain-id {args.chain_id} > /dev/null 2>&1")
    return json.dumps(public(m))


def public(m: Machine) -> dict:
    if m.role == "signer":
        return {"peer_id": m.run(f"{OWN} wanger-signer id --home {SIGNER}"), "pubkey": m.run(f"{OWN} wanger-signer pubkey --home {SIGNER}")}
    out = {"node_id": m.run(f"{OWN} wangerd comet show-node-id --home {NODE}")}
    if m.role == "validator":
        # The signer knows its node by this other form of the same public key.
        out["peer_id"] = m.run(f"{OWN} wanger-signer id {NODE}/config/node_key.json --home {NODE}")
        out["pubkey"] = m.run(f"{OWN} wangerd comet show-validator --home {NODE}")
    return out


def configure(machines: list[Machine], chosen: list[Machine], args) -> None:
    genesis = pathlib.Path(args.path).read_bytes()
    if json.loads(genesis)["chain_id"] != args.chain_id:
        sys.exit("the genesis file is for another chain id than --chain-id")
    if args.chain_id != "wanger-local-1" and not args.peer and not args.seed:
        print("note: no --peer and no --seed: these machines know nobody else")
    ids = dict(zip([m.name for m in machines], each(machines, public)))

    def one(m: Machine) -> str:
        if m.role == "signer":
            validator = next(v for v in machines if v.name == m.serves[0])
            m.put(f"CHAIN_ID={args.chain_id}\nNODE=noise://{ids[validator.name]['peer_id']}@{validator.private}:26659\nMETRICS={m.private}:9470\n".encode(), "/etc/wanger/signer.env")
            return "configured"
        own = [s for s in machines if s.role == "sentry" and m.name in s.serves]
        siblings = [s for s in machines if s.role == "sentry" and s.name != m.name and set(s.serves) & set(m.serves)]
        settings = {"METRICS_BIND": m.private, "PRIVATE_NETWORK": "yes" if args.private_network else ""}
        if m.role == "validator":
            settings["PEERS"] = ",".join(f"{ids[s.name]['node_id']}@{s.private}:26656" for s in own)
            settings["P2P_BIND"] = m.private
            if signer := next((s for s in machines if s.role == "signer" and m.name in s.serves), None):
                settings["SIGNER"] = f"noise://{ids[signer.name]['peer_id']}@{m.private}:26659"
        else:
            peers = [f"{ids[v]['node_id']}@{next(x for x in machines if x.name == v).private}:26656" for v in m.serves]
            peers += [f"{ids[s.name]['node_id']}@{s.private}:26656" for s in siblings]
            if m.role not in ("sentry", "seed"):
                peers += [f"{ids[s.name]['node_id']}@{s.private}:26656" for s in machines if s.role == "sentry"]
                settings["API_BIND"] = m.private
            settings |= {"PEERS": ",".join(peers + (args.peer if m.role == "sentry" else [])), "SEEDS": ",".join(args.seed), "EXTERNAL_ADDRESS": f"{m.public}:26656"}
            settings["PRIVATE_IDS"] = ",".join(ids[v]["node_id"] for v in m.serves)
        m.put(genesis, f"{NODE}/config/genesis.json", "600", "wanger")
        m.run(f"{OWN} env {' '.join(shlex.quote(f'{k}={v}') for k, v in settings.items() if v)} /etc/wanger/configure.sh {m.role} {NODE}")
        return "configured"

    show(chosen, each(chosen, one))


def switch(m: Machine, args) -> str:
    m.run(f"systemctl {'enable' if args.command == 'start' else 'disable'} --now {m.unit} 2>&1")
    return "done"


def status(m: Machine, args) -> str:
    state = m.run(f"systemctl is-active {m.unit} || true")
    if m.role == "signer":
        return f"{state}, last signature {m.run(f'grep height {SIGNER}/priv_validator_state.json | tr -dc 0-9')}"
    if state != "active":
        return state
    api = m.private if m.role.startswith("rpc") or m.role == "archive" else "127.0.0.1"
    try:
        info = json.loads(m.run(f"wangerd status --node tcp://{api}:26657 --home /tmp/none 2> /dev/null"))["sync_info"]
    except RuntimeError:
        return "active, does not answer yet"
    return f"active, height {info['latest_block_height']}{', catching up' if info['catching_up'] else ''}"


def height(m: Machine) -> int:
    """The last block of a node or the last signature of a signer; -1 if it does not run or has old blocks to fetch."""
    text = status(m, None)
    found = re.search(r"^active, (?:height|last signature) (\d+)$", text)
    return int(found.group(1)) if found else -1


def recovered(m: Machine, before: int, seconds: int) -> bool:
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        if height(m) >= before + 2:
            return True
        time.sleep(2)
    return False


def one_by_one(machines: list[Machine], args, change) -> None:
    """Change programs so that at most one machine is away at a time. Validators come last: the others show first whether it works."""
    order = sorted(machines, key=lambda m: (m.role == "validator", m.role == "signer"))
    if away := [m.name for m in order if height(m) < 0]:
        raise RuntimeError(f"these machines are not well, so nothing was changed: {', '.join(away)}")
    for m in order:
        names = change(m)
        if not names:
            print(f"{m.name:14} {m.role:12} nothing to do", flush=True)
            continue
        before = height(m)
        m.run(f"systemctl reset-failed {m.unit} || true; systemctl restart {m.unit}")
        if not recovered(m, before, args.wait):
            m.run("cd /usr/local/bin; " + "; ".join(f"mv {n} {n}.failed; mv {n}.previous {n}; [ ! -f {n}.before ] || mv {n}.before {n}.previous" for n in names)
                  + f"; systemctl reset-failed {m.unit} || true; systemctl restart {m.unit}")
            back = "it works again with the old program" if recovered(m, before, args.wait) else "THE OLD PROGRAM DOES NOT WORK EITHER, look at it now"
            raise RuntimeError(f"{m.name} did not recover in {args.wait} s, {back}. The machines after it were not touched")
        print(f"{m.name:14} {m.role:12} changed, height {height(m)}", flush=True)


def upgrade(m: Machine, args) -> list[str]:
    changed = []
    for name, data in programs(m, args.path).items():
        if digest(m, name) != hashlib.sha256(data).hexdigest():
            # A failed upgrade must not cost the way back to the version before it: that one waits as ".before".
            m.run(f"cd /usr/local/bin; [ ! -f {name}.previous ] || mv {name}.previous {name}.before; cp -p {name} {name}.previous")
            m.put(data, f"/usr/local/bin/{name}", "755")
            changed.append(name)
    return changed


def rollback(m: Machine, args) -> list[str]:
    changed = []
    for name in {"signer": ["wanger-signer"], "validator": ["wangerd", "wanger-signer"]}.get(m.role, ["wangerd"]):
        if m.run(f"[ -f /usr/local/bin/{name}.previous ] && echo yes || true"):
            m.run(f"cd /usr/local/bin; mv {name}.previous {name}.next; mv {name} {name}.previous; mv {name}.next {name}")
            changed.append(name)
    return changed


def is_open(address: str, port: int) -> bool:
    try:
        with socket.create_connection((address, port), timeout=3):
            return True
    except OSError:
        return False


def check(m: Machine, args) -> str:
    """Mistakes that a person makes. It looks from the computer where it runs, so do not run it inside the private network."""
    problems = m.run(rf"""
        find {m.home} \( -name 'priv_validator_key.json' -o -name 'node_key.json' -o -name '*.key' \) -perm /077 -printf 'others can read %p\n' 2> /dev/null || true
        [ "$(stat -c %U:%a /var/lib/wanger)" = wanger:700 ] || echo 'the directory /var/lib/wanger is open to others'
        find /usr/local/bin/wanger* /etc/wanger /etc/systemd/system/wanger*.service ! -user root -printf 'does not belong to root: %p\n' -o -perm /022 -printf 'others can change %p\n' 2> /dev/null || true
        [ "$(timedatectl show -p NTPSynchronized --value 2> /dev/null)" = yes ] || echo 'the clock is not synchronised'
        [ "$(df --output=pcent /var/lib/wanger | tr -dc 0-9)" -lt 80 ] || echo 'the disk is more than 80% full'
        sshd -T 2> /dev/null | grep -qi '^passwordauthentication no' || echo 'SSH accepts passwords'
    """).splitlines()
    if m.role == "validator" and args.signers.get(m.name) and m.run(f"runuser -u wanger -- wangerd comet show-validator --home {NODE}") == args.signers[m.name]:
        problems.append("the key of the signer is also on this machine")
    if m.public != "-":
        problems += [f"port {port} is open to everybody" for port in (26657, 26658, 26659, 26660, 1317, 9090, 9470, 6060) if is_open(m.public, port)]
        if not is_open(m.public, 26656) and m.run(f"systemctl is-active {m.unit} || true") == "active":
            problems.append("port 26656 is closed: no other node can connect")
    return "good" if not problems else "\n" + "\n".join(f"    PROBLEM: {p}" for p in problems)


def each(machines: list[Machine], work) -> list:
    with concurrent.futures.ThreadPoolExecutor(8) as pool:
        return list(pool.map(work, machines))


def show(machines: list[Machine], results: list) -> None:
    for m, result in zip(machines, results):
        print(f"{m.name:14} {m.role:12} {result}")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("machines")
    parser.add_argument("command", choices=["install", "keys", "configure", "start", "stop", "status", "upgrade", "rollback", "check"])
    parser.add_argument("path", nargs="?")
    parser.add_argument("--chain-id", required=True)
    parser.add_argument("--only", default="")
    parser.add_argument("--peer", action="append", default=[])
    parser.add_argument("--seed", action="append", default=[])
    parser.add_argument("--private-network", action="store_true", help="for tests on one site: other nodes may have private addresses")
    parser.add_argument("--wait", type=int, default=300, help="seconds that a machine has to recover in an upgrade")
    args = parser.parse_args()
    if (args.command in ("install", "configure", "upgrade")) != bool(args.path):
        parser.error(f"{args.command}: wrong number of arguments")
    if not re.fullmatch(r"[a-z0-9-]+", args.chain_id):
        parser.error("the chain id is not valid")
    machines = read(args.machines)
    names = set(filter(None, args.only.split(",")))
    if unknown := names - {m.name for m in machines}:
        parser.error(f"unknown machines: {', '.join(sorted(unknown))}")
    chosen = [m for m in machines if not names or m.name in names]
    try:
        if args.command == "configure":
            configure(machines, chosen, args)
        elif args.command in ("upgrade", "rollback"):
            work = {"upgrade": upgrade, "rollback": rollback}[args.command]
            one_by_one(chosen, args, lambda m: work(m, args))
        else:
            args.signers = {}
            if args.command == "check":
                args.signers = {m.serves[0]: public(m)["pubkey"] for m in machines if m.role == "signer"}
            work = {"install": install, "check": check, "keys": keys, "status": status, "start": switch, "stop": switch}[args.command]
            results = each(chosen, lambda m: work(m, args))
            show(chosen, results)
            if args.command == "check" and any("PROBLEM" in r for r in results):
                sys.exit(1)
    except (RuntimeError, subprocess.TimeoutExpired) as error:
        sys.exit(f"FAILED: {error}")


if __name__ == "__main__":
    main()
