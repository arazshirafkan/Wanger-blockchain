#!/usr/bin/env python3
"""Set up nine machines with fleet.py over SSH, start a network, and break it.

The machines are containers with their own systemd, SSH server, user accounts and address, all on this computer: this tests the procedure
and the programs, not the internet, and one person holds everything. Needs "make build".
"""

import json
import pathlib
import subprocess
import sys
import time

ROOT = pathlib.Path(__file__).resolve().parents[2]
CHAIN, NET, PREFIX = "wanger-local-1", "172.32.0", "wanger-machine-"
IMAGE = sys.argv[1] if len(sys.argv) > 1 else "wanger/machine:test"
VALIDATORS = ["val0", "val1", "val2", "val3"]
MACHINES = {"signer0": ("signer", "val0"), **{v: ("validator", "") for v in VALIDATORS}, "sentry-x": ("sentry", "val0 val1 val2"), "sentry-y": ("sentry", "val1 val2 val3")}
LATER = {"rpc": ("rpc-private", "")}
ADDRESS = {name: f"{NET}.{i + 10}" for i, name in enumerate([*MACHINES, *LATER])}


def docker(*args: str, check: bool = True) -> str:
    done = subprocess.run(["docker", *args], capture_output=True, text=True)
    if check and done.returncode:
        sys.exit(f"FAILED: docker {' '.join(args)[:200]}\n{done.stdout}{done.stderr}")
    return done.stdout.strip()


def desk(command: str, check: bool = True) -> str:
    """The operator's own computer."""
    return docker("exec", PREFIX + "desk", "sh", "-euc", "umask 022; " + command, check=check)


def on(machine: str, command: str, check: bool = True) -> str:
    return docker("exec", PREFIX + machine, "sh", "-c", "umask 022; " + command, check=check)


def fleet(args: str) -> str:
    return desk(f"python3 /repo/deploy/hosts/fleet.py /root/machines.csv --chain-id {CHAIN} --private-network {args}")


def heights() -> dict:
    out = {}
    for line in fleet("status").splitlines():
        name, _, *rest = line.split()
        if "height" in rest and "catching" not in line:
            out[name] = int(rest[rest.index("height") + 1].strip(","))
    return out


def until(what: str, seconds: int, check):
    start = time.monotonic()
    while not (value := check()):
        if time.monotonic() - start > seconds:
            print(fleet("status"))
            sys.exit(f"FAILED: {what}")
        time.sleep(1)
    print(f"ok after {time.monotonic() - start:3.0f} s: {what}", flush=True)
    return value


def everybody(height: int, without=()) -> bool:
    now = heights()
    return all(now.get(n, 0) >= height for n in ADDRESS if n in running and n not in without and MACHINES.get(n, LATER.get(n))[0] != "signer")


def machines_csv(which: dict) -> None:
    rows = ["name,role,ssh,private,public,serves"]
    rows += [f"{n},{role},root@{ADDRESS[n]},{ADDRESS[n]},{'-' if role in ('signer', 'validator') else ADDRESS[n]},{serves}" for n, (role, serves) in which.items()]
    desk(f"printf '%s\\n' '{chr(10).join(rows)}' > /root/machines.csv")


def boot(names) -> None:
    for name in names:
        docker("run", "-d", "--privileged", "--hostname", name, "--name", PREFIX + name, "--network", PREFIX + "net", "--ip", ADDRESS.get(name, f"{NET}.5"), "--tmpfs", "/run", "--tmpfs", "/tmp", *(["-v", f"{ROOT}:/repo:ro"] if name == "desk" else []), IMAGE)  # fmt: skip


def trust(names) -> None:
    """What a hosting provider's console is for: put the operator's key on the machine and read its host key."""
    key = desk("cat /root/.ssh/id_ed25519.pub")
    for name in names:
        host = until(f"{name} has an SSH server", 30, lambda n=name: on(n, "systemctl is-active -q ssh && cat /etc/ssh/ssh_host_ed25519_key.pub", check=False))
        on(name, f"install -d -m 700 /root/.ssh; echo '{key}' > /root/.ssh/authorized_keys")
        desk(f"echo '{ADDRESS[name]} {host}' >> /root/.ssh/known_hosts")


def clean() -> None:
    for name in ["desk", *ADDRESS]:
        docker("rm", "-f", "-v", PREFIX + name, check=False)
    docker("network", "rm", PREFIX + "net", check=False)


running = dict(MACHINES)


def main() -> None:
    clean()
    docker("network", "create", "--internal", "--subnet", f"{NET}.0/24", PREFIX + "net")
    boot(["desk", *MACHINES])
    desk("mkdir -p -m 700 /root/.ssh; ssh-keygen -q -t ed25519 -N '' -f /root/.ssh/id_ed25519")
    machines_csv(MACHINES)
    refused = subprocess.run(["docker", "exec", PREFIX + "desk", "python3", "/repo/deploy/hosts/fleet.py", "/root/machines.csv", "--chain-id", CHAIN, "status"], capture_output=True, text=True)
    if refused.returncode == 0 or "Host key verification failed" not in refused.stderr:
        sys.exit(f"FAILED: an unknown machine is not refused: {refused.stderr}")
    print("ok: machines with unknown host keys are refused")
    trust(MACHINES)
    fleet("install /repo/build")
    public = {line.split()[0]: json.loads(line.split(maxsplit=2)[2]) for line in fleet("keys").splitlines()}

    # The accounts live on the desk. Every validator asks for its place with a transaction for the public key of its machine.
    desk(f"export PATH=$PATH:/repo/build; mkdir /root/gentxs; echo address,uwang,purpose > /root/accounts.csv; wangerd init desk --home /root/w --chain-id {CHAIN} > /dev/null 2>&1; wangerd genesis apply-network local --home /root/w > /dev/null")
    for v in VALIDATORS:
        pubkey = public["signer0" if v == "val0" else v]["pubkey"]
        desk(f"""export PATH=$PATH:/repo/build
            wangerd keys add {v} --keyring-backend test --home /root/w > /dev/null 2>&1; a=$(wangerd keys show {v} -a --keyring-backend test --home /root/w)
            echo "$a,20000000,validator {v}" >> /root/accounts.csv; wangerd genesis add-genesis-account $a 20000000uwang --home /root/w
            wangerd genesis gentx {v} 10000000uwang --chain-id {CHAIN} --moniker {v} --pubkey '{pubkey}' --node-id {public[v]["node_id"]} --ip 192.0.2.1 --keyring-backend test --home /root/w --output-document /root/gentxs/{v}.json 2> /dev/null""")  # fmt: skip
    desk("/repo/build/wangerd genesis build local --accounts /root/accounts.csv --gentxs /root/gentxs --time 2026-01-01T00:00:00Z --output /root/genesis.json --home /root/w > /dev/null")
    fleet("configure /root/genesis.json")
    fleet("start")
    until("four validators on their own machines make blocks", 90, lambda: everybody(5))
    if "last signature" not in fleet("status --only signer0") or on("val0", "ls /var/lib/wanger/node/data/priv_validator_state.json && grep -c '\"height\": \"0\"' /var/lib/wanger/node/data/priv_validator_state.json", check=False).split()[-1] != "1":
        sys.exit("FAILED: val0 signs with its own key instead of the one of the signer")
    print("ok: the key of val0 is on the machine signer0 only")

    first = on("val1", "systemctl show -p MainPID --value wangerd")
    on("val1", "kill -9 $(systemctl show -p MainPID --value wangerd)")
    until("systemd starts a crashed node again", 30, lambda: on("val1", "systemctl show -p MainPID --value wangerd") not in ("0", first))
    if on("val1", "runuser -u wanger -- cat /root/.ssh/authorized_keys /etc/ssh/ssh_host_ed25519_key 2>&1 | grep -c denied") != "2" or "wanger" != on("val1", "stat -c %U /proc/$(systemctl show -p MainPID --value wangerd)"):
        sys.exit("FAILED: the node runs with too many rights")

    top = max(heights().values())
    docker("kill", PREFIX + "val3")
    del running["val3"]
    survivors = [n for n in running if n not in ("signer0", "val3")]
    def go_on() -> bool:
        h = [int(on(n, "wangerd status --home /tmp/none 2>/dev/null | sed -n 's/.*latest_block_height\":\"\\([0-9]*\\)\".*/\\1/p'") or 0) for n in survivors]
        return min(h) > top + 5
    until("a whole machine dies, and the others go on", 60, go_on)
    docker("start", PREFIX + "val3")
    running["val3"] = MACHINES["val3"]
    until("the machine comes back, starts its node by itself and catches up", 90, lambda: on("val3", "systemctl is-active -q ssh && echo y", check=False) and everybody(top + 6))

    boot(LATER)
    trust(LATER)
    machines_csv(MACHINES | LATER)
    running.update(LATER)
    fleet("install /repo/build --only rpc")
    fleet("keys --only rpc")
    fleet("configure /root/genesis.json --only rpc")
    fleet("start --only rpc")
    until("a new machine joins and has all blocks", 90, lambda: everybody(max(heights().values()) - 2) and "rpc" in heights())
    h = max(heights().values()) - 5
    states = {n: on(n, f"curl -s http://{ADDRESS[n] if n == 'rpc' else '127.0.0.1'}:26657/header?height={h}") for n in running if n != "signer0"}
    if len(set(states.values())) != 1 or '"app_hash"' not in states["rpc"]:
        sys.exit(f"FAILED: different states at height {h}")
    print(f"ok: {len(states)} machines have the same state at height {h}")
    before = fleet("configure /root/genesis.json") and fleet("install /repo/build")
    if "FAILED" in before:
        sys.exit(before)
    fleet("stop")
    fleet("start")
    until("repeating every command and restarting everything does no harm", 90, lambda: everybody(h + 8))


if __name__ == "__main__":
    try:
        main()
    finally:
        if "--keep" not in sys.argv:
            clean()
