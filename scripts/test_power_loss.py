#!/usr/bin/env python3
"""Pull the plug of a validator that runs in a virtual machine with its own kernel, again and again, while the network has load.

The machine is QEMU with an ext4 disk. SIGKILL to QEMU ends it as a power cut does: everything that the kernel of the machine
had not yet written to its disk is gone, also what the node believed to be written. After each cut the node must start without
help and reach the same state root as the other validators, and it must never sign two different votes.

Usage, as root: scripts/with_network.sh scripts/test_power_loss.py [cuts]
Needs qemu-system-x86, a kernel image with virtio and ext4 built in (linux-image-virtual), busybox-static and cpio.
A real disk can also lie about flushes. This does not test that.
"""

import json
import os
import random
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import time
import urllib.request
from pathlib import Path

CUTS = int(sys.argv[1]) if len(sys.argv) > 1 else 10
KERNEL = os.environ.get("KERNEL", "/boot/vmlinuz")
WANGERD = os.environ["WANGERD"]
NET = Path(os.environ["WANGER_DIR"])
BASE = int(os.environ["WANGER_RPC"].rsplit(":", 1)[1])
VM_RPC = f"http://127.0.0.1:{BASE + 3}"
work = Path(tempfile.mkdtemp())
seed = int(os.environ.get("SEED", "1"))
rng = random.Random(seed)

INIT = """#!/bin/busybox sh
/bin/busybox --install -s /bin
mount -t proc proc /proc; mount -t sysfs sys /sys; mount -t devtmpfs dev /dev; mount -t tmpfs tmp /tmp
ip link set lo up; ip link set eth0 up; ip addr add 10.0.2.15/24 dev eth0; ip route add default via 10.0.2.2
mount -t ext4 /dev/vda /data || { echo "POWERTEST cannot mount"; poweroff -f; }
echo "POWERTEST start"
wangerd start --home /data/node 2>&1
echo "POWERTEST ended $?"
sync; poweroff -f
"""


def ask(url: str) -> dict:
    with urllib.request.urlopen(url, timeout=5) as answer:
        return json.load(answer)["result"]


def height(rpc: str) -> int:
    try:
        return int(ask(rpc + "/status")["sync_info"]["latest_block_height"])
    except (OSError, ValueError, KeyError):
        return 0


def run(*command: str, **options) -> None:
    subprocess.run(command, check=True, stdout=subprocess.DEVNULL, **options)


def make_machine() -> None:
    subprocess.run(["pkill", "-f", f"start --home {NET}/node3$"], check=True)  # the VM takes its place
    time.sleep(2)
    home = NET / "node3"
    config = home / "config/config.toml"
    text = re.sub(r"127\.0\.0\.1:(\d+)", r"10.0.2.2:\1", config.read_text())
    text = re.sub(r'laddr = "tcp://10\.0\.2\.2:', 'laddr = "tcp://0.0.0.0:', text)
    text = re.sub(r'prometheus_listen_addr = "10\.0\.2\.2:', 'prometheus_listen_addr = "0.0.0.0:', text)
    config.write_text(text)
    app = home / "config/app.toml"
    app.write_text(app.read_text().replace("127.0.0.1", "0.0.0.0"))
    root = work / "root"
    for name in ("bin", "proc", "sys", "dev", "tmp", "data"):
        (root / name).mkdir(parents=True)
    shutil.copy(shutil.which("busybox") or "/bin/busybox", root / "bin/busybox")
    shutil.copy(WANGERD, root / "bin/wangerd")
    (root / "init").write_text(INIT)
    (root / "init").chmod(0o755)
    run("sh", "-c", f"find . | cpio -o -H newc --quiet | gzip -1 > {work}/initrd", cwd=root)
    disk = work / "stage"
    disk.mkdir()
    shutil.copytree(home, disk / "node")
    run("mkfs.ext4", "-q", "-d", str(disk), str(work / "disk"), "4G")


def boot(number: int) -> tuple[subprocess.Popen, Path]:
    log = work / f"boot{number}.log"
    log.touch()
    accel = ["-accel", "kvm", "-cpu", "host"] if os.path.exists("/dev/kvm") else ["-accel", "tcg,thread=multi", "-cpu", "max"]
    machine = subprocess.Popen(
        ["qemu-system-x86_64", *accel, "-smp", "2", "-m", "2048", "-nographic", "-no-reboot", "-monitor", "none",
         "-kernel", KERNEL, "-initrd", f"{work}/initrd", "-append", "console=ttyS0 quiet panic=-1 net.ifnames=0",
         "-drive", f"file={work}/disk,format=raw,if=virtio,cache=writeback", "-serial", f"file:{log}",
         "-nic", f"user,model=virtio-net-pci,hostfwd=tcp:127.0.0.1:{BASE + 3}-:{BASE + 3}"],
        stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
    )  # fmt: skip
    return machine, log


def fail(message: str, log: Path) -> None:
    print(f"FAILED: {message}\n" + "\n".join(log.read_text(errors="replace").splitlines()[-40:]))
    print(f"files: {work}")
    sys.exit(1)


def wait_for(target: int, machine: subprocess.Popen, log: Path, seconds: int = 300) -> int:
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        if machine.poll() is not None or "POWERTEST ended" in log.read_text(errors="replace"):
            fail("the node ended by itself", log)
        now = height(VM_RPC)
        if now >= target:
            return now
        time.sleep(0.2)
    fail(f"no block {target} in {seconds} s", log)
    return 0


def main() -> None:
    make_machine()
    others = os.environ["WANGER_RPC"]
    reached, repaired = 0, 0
    machine = None
    print(f"seed {seed}, {CUTS} cuts, {'KVM' if os.path.exists('/dev/kvm') else 'emulated processor'}", flush=True)
    try:
        for cut in range(CUTS + 1):
            machine, log = boot(cut)
            begin = time.monotonic()
            now = wait_for(max(reached, 1) + 3, machine, log)
            text = log.read_text(errors="replace")
            found = re.search(r"Completed ABCI Handshake.*?appHeight=.*?(\d+)", text)
            repaired += "removed an unfinished block" in text
            print(f"start {cut}: at height {now} after {time.monotonic() - begin:.0f} s, was {reached}, "
                  f"app {found.group(1) if found else '?'}, repair {'yes' if 'removed an unfinished' in text else 'no'}", flush=True)
            if cut == CUTS:
                break
            time.sleep(rng.uniform(0, 8))
            reached = height(VM_RPC) or now
            machine.send_signal(signal.SIGKILL)
            machine.wait()
        # An emulated processor may never catch up with the others under load. What it has executed is enough to compare.
        target = wait_for(height(VM_RPC) + 10, machine, log) - 1
        for h in range(1, target + 1):
            mine, theirs = (ask(f"{rpc}/block?height={h}")["block"]["header"] for rpc in (VM_RPC, others))
            if mine != theirs:
                fail(f"block {h} differs", log)
        executed = int(ask(VM_RPC + "/abci_info")["response"]["last_block_height"])
        if ask(VM_RPC + "/abci_info")["response"]["last_block_app_hash"] == "" or executed < target:
            fail("the state is behind the blocks", log)
        results = [ask(f"{rpc}/abci_query?path=%22/store/bank/key%22&data=0x00&height={target - 1}") for rpc in (VM_RPC, others)]
        if results[0] != results[1]:
            fail("a query gives different answers", log)
        for h in range(1, height(others)):
            if ask(f"{others}/block?height={h}")["block"]["evidence"]["evidence"]:
                fail(f"evidence of two different votes in block {h}", log)
        print(f"ok: {CUTS} power cuts, {repaired} starts repaired an unfinished block, all {target} blocks and state roots are "
              f"equal to those of the others, no evidence of double signing", flush=True)
    finally:
        if machine and machine.poll() is None:
            machine.kill()
            machine.wait()
    shutil.rmtree(work)


main()
