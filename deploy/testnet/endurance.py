#!/usr/bin/env python3
"""Long run of the whole product: payments, monitoring and planned faults on the running rehearsal.

Needs "make testnet-up testnet-monitoring-up sdk-tools". Usage: endurance.py HOURS OUT.jsonl
Each line of the result is written at once, so a run that is cut off still shows how far it came. Only a run that reached its
full time ends with "passed": true. Payments use test keys of the rehearsal; nothing leaves this computer.
"""

import base64
import hashlib
import http.client
import json
import pathlib
import subprocess
import sys
import threading
import time

HERE = pathlib.Path(__file__).resolve().parent
sys.path.remove(str(HERE))  # it has a drill.py too
sys.path[:0] = [str(HERE.parents[1] / "monitoring"), str(HERE.parents[1] / "sdk/python/src"), str(HERE)]
import drill
import verify
from wanger_sdk import Client, ErrorCode, Key, Network, WangerError, msg

drill.COMPOSE[:] = ["docker", "compose", "-p", "wanger-testnet"]
PAUSE = 2.0  # seconds between two payments of one account
LEAST_DISK = 4e9
# What is broken, for how long, and the alerts that must come and go.
FAULTS = [
    ("signer0", 75, {"SignerDown/val0"}),
    ("val2", 75, {"NodeDown/val2", "ValidatorsMissing"}),
    ("gateway", 75, {"ServiceDown/gateway"}),
    ("rpc", 75, {"NodeDown/rpc", "RpcDown/rpc"}),
]
MEASURES = {
    "height": "max(cometbft_consensus_latest_block_height)",
    "height_lowest": "min(cometbft_consensus_latest_block_height)",
    "missing_validators": "max(cometbft_consensus_missing_validators)",
    "validators": "max(cometbft_consensus_validators)",
    "peers_lowest": 'min(cometbft_p2p_peers{role!="validator"})',
    "mempool": "max(cometbft_mempool_size)",
    "memory_max_mib": 'max(process_resident_memory_bytes{job="cometbft"}) / 1048576',
    "memory_all_mib": "sum(process_resident_memory_bytes) / 1048576",
    "cpu_cores": "sum(rate(process_cpu_seconds_total[2m]))",
    "data_all_mib": "sum(wanger_data_bytes) / 1048576",
    "data_max_node_mib": "max(sum by (node) (wanger_data_bytes)) / 1048576",
    "disk_free_mib": 'min(node_filesystem_avail_bytes{mountpoint="/"}) / 1048576',
    "host_memory_free_mib": "min(node_memory_MemAvailable_bytes) / 1048576",
    "rpc_up": 'min(probe_success{job="rpc"})',
    "services_up": 'min(probe_success{job="ready"})',
    "signer_idle_s": "max(time() - wanger_signer_last_request_timestamp_seconds)",
    "index_behind": "max(wanger_gateway_node_height - wanger_gateway_index_height)",
}


class Run:
    def __init__(self, hours: float, out: pathlib.Path) -> None:
        self.began, self.length = time.time(), hours * 3600
        self.file, self.lock = out.open("x"), threading.Lock()
        self.stop = threading.Event()
        self.problems: list[str] = []
        self.signed: dict[str, str] = {}  # hash: what the client was told at the end
        self.blocks: dict[str, tuple[int, int]] = {}  # hash: height and code, read from the blocks by another thread
        self.twice = 0
        self.checked = 0  # height

    def write(self, kind: str, **values: object) -> None:
        with self.lock:
            self.file.write(json.dumps({"kind": kind, "t": round(time.time() - self.began, 1), **values}) + "\n")
            self.file.flush()

    def problem(self, text: str) -> None:
        self.problems.append(text)
        self.write("problem", text=text)

    def pay(self, name: str) -> None:
        """One account pays again and again, and follows each payment to its proven end."""
        key = Key.from_mnemonic(verify.volume(f"cat /n/accounts/{name}.mnemonic").strip())
        client = Client(Network("wanger-local-1", f"http://127.0.0.1:{verify.RPC}"))
        while not self.stop.is_set():
            begin = time.time()
            try:
                tx = client.sign(key, [msg.send(key.address, key.address, 1)], gas_limit=120_000)
            except WangerError:
                self.stop.wait(PAUSE)  # nothing was signed: the node is away
                continue
            hash_ = tx.hash.upper()
            self.signed[hash_] = "open"
            try:
                client.submit(tx)
                answer = "accepted"
            except WangerError as error:
                answer = str(error.code)
            end = "uncertain"
            while end == "uncertain":  # the time to wait is over, the payment is not: go on
                try:
                    client.wait(tx)
                    end = "committed"
                except WangerError as error:
                    end = str(error.code)
                    if error.code == ErrorCode.UNCERTAIN and time.time() > self.began + self.length + 900:
                        break
            self.signed[hash_] = end
            self.write("tx", hash=hash_, account=name, answer=answer, end=end, seconds=round(time.time() - begin, 2))
            self.stop.wait(max(0.0, PAUSE - (time.time() - begin)))

    def read_blocks(self) -> None:
        """Reads every block on its own, to compare with what the clients were told."""
        height = self.first
        while not self.stop.is_set() or height <= self.last:
            try:
                if height > verify.height() - 1:
                    time.sleep(1)
                    continue
                txs = verify.get(verify.RPC, f"/block?height={height}")["result"]["block"]["data"]["txs"] or []
                results = verify.get(verify.RPC, f"/block_results?height={height}")["result"]["txs_results"] or []
            except (OSError, KeyError, ValueError, http.client.HTTPException):
                time.sleep(1)
                continue
            for raw, result in zip(txs, results, strict=True):
                hash_ = hashlib.sha256(base64.b64decode(raw)).hexdigest().upper()
                self.twice += hash_ in self.blocks
                self.blocks[hash_] = height, result["code"]
            self.checked = height
            height += 1

    def measure(self) -> None:
        while not self.stop.wait(60):
            values: dict[str, float | None] = {}
            try:
                for name, expression in MEASURES.items():
                    found = drill.query(expression)
                    values[name] = round(float(found[0]["value"][1]), 2) if found else None
                self.write("sample", **values, alerts=sorted(a for a in drill.alerts() if "/" not in a), blocks_checked=self.checked, signed=len(self.signed))
            except OSError as error:
                self.problem(f"no measurement: {error}")
            if (values.get("disk_free_mib") or 1e9) * 1048576 < LEAST_DISK:
                self.problem("the disk is nearly full: the run ends early")
                self.stop.set()

    def fault(self, service: str, seconds: int, expected: set[str]) -> None:
        self.write("fault", service=service, state="stopped")
        begin = time.time()
        drill.compose("stop", service)
        seen: set[str] = set()
        try:
            while time.time() - begin < 180 and (time.time() - begin < seconds or not expected <= seen):
                seen |= drill.alerts()
                time.sleep(2)
        finally:
            drill.compose("start", service)
        self.write("fault", service=service, state="started", seconds=round(time.time() - begin), alerts=sorted(seen))
        if not expected <= seen:
            self.problem(f"{service} stopped: no alert {sorted(expected - seen)}")
        back = time.time()
        while expected & (now := drill.alerts()):
            if time.time() - back > 420:
                self.problem(f"{service} is back, but these alerts do not end: {sorted(expected & now)}")
                return
            time.sleep(2)
        self.write("fault", service=service, state="alerts ended", seconds=round(time.time() - back))

    def release(self, home: str) -> None:
        """Like an operator: a validator that was away for half of the window of 50 blocks is jailed, and asks to come back after a minute.
        Without that the next fault would stop the chain, because three validators cannot spare one."""

        def bonded() -> bool:
            return all(v["status"] == "bonded" for v in verify.get(verify.EXPLORER, "/api/v1/validators")["validators"])

        verify.until("an answer of the gateway", 60, lambda: bonded() or True)
        if bonded():
            return
        time.sleep(62)
        verify.operator(home, "operator", "tx", "slashing", "unjail")
        verify.until(f"{home} in the active set", 30, bonded)
        self.write("fault", service=home, state="released from jail")

    def main(self) -> bool:
        self.first = self.last = verify.height()
        self.write("start", hours=self.length / 3600, height=self.first, pause=PAUSE, faults=[f[0] for f in FAULTS])
        threads = [threading.Thread(target=self.pay, args=(n,)) for n in ("alice", "bob")]
        reader = threading.Thread(target=self.read_blocks)
        meter = threading.Thread(target=self.measure)
        for thread in [*threads, reader, meter]:
            thread.start()
        # Eight faults, equally far from each other, the first after a ninth of the time.
        for number in range(1, 9):
            self.stop.wait(max(0.0, self.began + self.length * number / 9 - time.time()))
            if self.stop.is_set():
                break
            try:
                service, seconds, expected = FAULTS[(number - 1) % len(FAULTS)]
                self.fault(service, seconds, expected)
                self.release({"signer0": "val0"}.get(service, service))
            except (OSError, ValueError, subprocess.CalledProcessError, SystemExit) as error:  # verify ends the program when something fails
                self.problem(f"fault {number}: {error!r}")
        self.stop.wait(max(0.0, self.began + self.length - time.time()))
        reached = time.time() - self.began
        self.last = 1 << 62  # the reader goes on until the clients have finished
        self.stop.set()
        for thread in [*threads, meter]:
            thread.join()
        self.last = verify.height()
        reader.join()
        verify.agreement()  # ends the program when the states differ

        good = {h for h, (_, code) in self.blocks.items() if code == 0}
        wrong = [h for h, end in self.signed.items() if (end == "committed") != (h in good)]
        ends: dict[str, int] = {}
        for end in self.signed.values():
            ends[end] = ends.get(end, 0) + 1
        without = sum(end in ("open", "uncertain") for end in self.signed.values())
        passed = reached >= self.length and not self.problems and not wrong and not without and not self.twice
        self.write("end", passed=passed, hours_wanted=self.length / 3600, hours_reached=round(reached / 3600, 3), signed=len(self.signed), ends=ends,
                   without_final_status=without, told_wrong=len(wrong), executed_twice=self.twice, blocks_checked=self.last - self.first + 1,
                   same_state_on_all_nodes=True, problems=self.problems)  # fmt: skip
        return passed


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    if not Run(float(sys.argv[1]), pathlib.Path(sys.argv[2])).main():
        sys.exit("FAILED: read the last line of the result")
    print("ok")
