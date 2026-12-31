#!/usr/bin/env python3
"""Set up the machines of one operator over SSH: signers, validators, sentries, and others.

    fleet.py <machines.csv> install <directory with wangerd and wanger-signer>
    fleet.py <machines.csv> keys                         make keys on each machine; prints public parts only
    fleet.py <machines.csv> configure <genesis.json>     needs "keys"; --peer id@host:port for sentries of other operators, --seed likewise
    fleet.py <machines.csv> start | stop | status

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
import subprocess
import sys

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


def install(m: Machine, args) -> str:
    m.run("id wanger > /dev/null 2>&1 || useradd --system --home-dir /var/lib/wanger --shell /usr/sbin/nologin wanger; install -d -o wanger -g wanger -m 700 /var/lib/wanger; install -d /etc/wanger")
    for binary in {"signer": ["wanger-signer"], "validator": ["wangerd", "wanger-signer"]}.get(m.role, ["wangerd"]):
        data = (pathlib.Path(args.path) / binary).read_bytes()
        if m.run(f"sha256sum /usr/local/bin/{binary} 2> /dev/null | cut -c1-64 || true") != hashlib.sha256(data).hexdigest():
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


def each(machines: list[Machine], work) -> list:
    with concurrent.futures.ThreadPoolExecutor(8) as pool:
        return list(pool.map(work, machines))


def show(machines: list[Machine], results: list) -> None:
    for m, result in zip(machines, results):
        print(f"{m.name:14} {m.role:12} {result}")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("machines")
    parser.add_argument("command", choices=["install", "keys", "configure", "start", "stop", "status"])
    parser.add_argument("path", nargs="?")
    parser.add_argument("--chain-id", required=True)
    parser.add_argument("--only", default="")
    parser.add_argument("--peer", action="append", default=[])
    parser.add_argument("--seed", action="append", default=[])
    parser.add_argument("--private-network", action="store_true", help="for tests on one site: other nodes may have private addresses")
    args = parser.parse_args()
    if (args.command in ("install", "configure")) != bool(args.path):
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
        else:
            work = {"install": install, "keys": keys, "status": status, "start": switch, "stop": switch}[args.command]
            show(chosen, each(chosen, lambda m: work(m, args)))
    except (RuntimeError, subprocess.TimeoutExpired) as error:
        sys.exit(f"FAILED: {error}")


if __name__ == "__main__":
    main()
