#!/usr/bin/env python3
"""The acceptance test for a network on real machines. Nobody has run it on real machines yet.

    acceptance.py <machines.csv> --chain-id <id> [--hours 24] [--break] [--output report.json]

It asks every machine what it is, compares the state of all nodes, watches them for the given time, and with --break also kills one node,
cuts off one validator and restarts one machine. machines.csv is the list of fleet.py, with the machines of all operators whose SSH you may use.

What it can prove is limited by the machines. It writes the level that it found and never a higher one:
  containers            one kernel: tests programs and steps only
  virtual machines      own kernels; they can still stand on one computer
  separate computers    only if a person writes the providers and places into the column "place" and signs the report: no program can see that
Independent operators cannot be proven by a program at all: one SSH key that opens all machines shows the opposite.
"""

import argparse
import datetime
import json
import sys
import time

import fleet


def facts(m: fleet.Machine) -> dict:
    out = {}
    for name, command in {
        "machine_id": "cat /etc/machine-id",
        "boot_id": "cat /proc/sys/kernel/random/boot_id",
        "kernel": "uname -r",
        "kind": "systemd-detect-virt || true",
        "system": ". /etc/os-release; echo $PRETTY_NAME",
        "clock_synchronised": "timedatectl show -p NTPSynchronized --value || true",
        "cpus": "nproc",
        "memory_kib": "awk '/MemTotal/ {print $2}' /proc/meminfo",
    }.items():
        out[name] = m.run(command)
    return out


def level(machines: list[dict]) -> str:
    kinds = {f["kind"] for f in machines}
    if kinds & {"docker", "podman", "lxc", "lxc-libvirt", "systemd-nspawn", "container-other", "openvz", "wsl"} or len({f["boot_id"] for f in machines}) < len(machines):
        return "containers"
    if len({f["machine_id"] for f in machines}) < len(machines):
        return "copies of one machine: the machine ids are equal"
    return "virtual machines" if kinds != {"none"} else "machines without a hypervisor"


def header(m: fleet.Machine, height: int) -> str:
    api = m.private if m.role.startswith("rpc") or m.role == "archive" else "127.0.0.1"
    answer = m.run(f"curl -sf -m 10 'http://{api}:26657/header?height={height}'")
    return json.dumps(json.loads(answer)["result"]["header"], sort_keys=True)


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("machines")
    parser.add_argument("--chain-id", required=True)
    parser.add_argument("--hours", type=float, default=24)
    parser.add_argument("--break", dest="destroy", action="store_true")
    parser.add_argument("--output", default="acceptance.json")
    args = parser.parse_args()
    machines = fleet.read(args.machines)
    nodes = [m for m in machines if m.role != "signer"]
    report = {"chain_id": args.chain_id, "begin": datetime.datetime.now(datetime.UTC).isoformat(timespec="seconds"), "steps": []}
    failed = False

    def step(name: str, good: bool, detail: object) -> None:
        nonlocal failed
        failed |= not good
        report["steps"].append({"name": name, "result": "pass" if good else "FAIL", "detail": detail})
        print(f"{'ok  ' if good else 'FAIL'} {name}: {detail}", flush=True)

    def heights() -> dict[str, int]:
        return dict(zip([m.name for m in nodes], fleet.each(nodes, fleet.height)))

    def same_state(name: str) -> None:
        height = min(heights().values()) - 2
        headers = set(fleet.each(nodes, lambda m: header(m, height))) if height > 0 else set()
        step(name, len(headers) == 1, f"block {height} on {len(nodes)} nodes")

    def until(name: str, seconds: int, good) -> None:
        begin = time.monotonic()
        while time.monotonic() - begin < seconds:
            if good():
                return step(name, True, f"after {time.monotonic() - begin:.0f} s")
            time.sleep(2)
        step(name, False, f"not within {seconds} s: {heights()}")

    found = fleet.each(machines, facts)
    report["machines"] = {m.name: {"role": m.role} | f for m, f in zip(machines, found)}
    report["level"] = level(found)
    print(f"level: {report['level']}")
    step("all clocks are synchronised", all(f["clock_synchronised"] == "yes" for f in found), {m.name: f["clock_synchronised"] for m, f in zip(machines, found)})
    slow = {}
    for a in (m for m in nodes if m.role != "validator"):
        for b in (m for m in nodes if m.role != "validator" and m is not a):
            slow[f"{a.name} to {b.name}"] = a.run(f"ping -c 3 -q {b.public} 2> /dev/null | sed -n 's|.*= [^/]*/\\([^/]*\\)/.*|\\1 ms|p' || true") or "no answer to ping"
    step("time between machines that others can reach", True, slow)
    same_state("all nodes have the same state")

    if args.destroy:
        validators = [m for m in nodes if m.role == "validator"]
        if len(validators) < 4:
            step("enough validators to break one", False, len(validators))
        else:
            one, two = validators[-1], validators[-2]
            top = max(heights().values())
            one.run("systemctl kill -s KILL wangerd")
            until(f"{one.name}: the node was killed and comes back", 300, lambda: fleet.height(one) > top + 3)
            top = max(heights().values())
            two.run("systemctl stop wangerd")
            others = [m for m in nodes if m is not two]
            until(f"{two.name} is away and the others go on", 300, lambda: min(fleet.each(others, fleet.height)) > top + 10)
            two.run("systemctl start wangerd")
            until(f"{two.name} catches up", 900, lambda: fleet.height(two) > top + 10)
            boot = one.run("cat /proc/sys/kernel/random/boot_id")
            one.run("systemd-run --on-active=1 systemctl reboot > /dev/null 2>&1")

            def returned() -> bool:
                try:
                    return one.run("cat /proc/sys/kernel/random/boot_id") != boot and fleet.height(one) > top + 15
                except (RuntimeError, OSError):
                    return False

            until(f"{one.name}: the machine restarts and its node comes back by itself", 900, returned)
            same_state("all nodes have the same state after that")

    begin, end = max(heights().values()), time.monotonic() + args.hours * 3600
    stalls, unwell, samples, last = 0, {}, 0, begin
    while time.monotonic() < end:
        time.sleep(min(60, max(0.0, end - time.monotonic())))
        now = heights()
        samples += 1
        stalls += max(now.values()) <= last
        last = max(last, *now.values())
        for name, height in now.items():
            if height < last - 5:
                unwell[name] = unwell.get(name, 0) + 1
    step(f"{args.hours} hours: blocks in every minute, no node behind", not stalls and not unwell, {"blocks": last - begin, "samples": samples, "minutes_without_a_block": stalls, "minutes_behind": unwell})
    same_state("all nodes have the same state at the end")
    report["end"], report["passed"] = datetime.datetime.now(datetime.UTC).isoformat(timespec="seconds"), not failed
    with open(args.output, "w", encoding="utf-8") as file:
        json.dump(report, file, indent=1)
    print(f"{'PASSED' if not failed else 'FAILED'} on the level: {report['level']}. Report: {args.output}")
    sys.exit(failed)


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, OSError) as error:
        sys.exit(f"FAILED: {error}")
