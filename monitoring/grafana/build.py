#!/usr/bin/env python3
"""Write the ten dashboards. "build.py --check" fails if the files are not what this program writes."""

import json
import pathlib
import sys

HERE = pathlib.Path(__file__).parent / "dashboards"
SOURCE = {"type": "prometheus", "uid": "prometheus"}
# Blue, orange, green, yellow, purple: distinguishable also with colour blindness, always with a name next to them. A colour
# belongs to a node, whatever else is shown.
HUES = ["#338ced", "#e76624", "#00a888", "#d28e05", "#9a73e8"]
NODES = [["node0", "val0", "sentry0a", "seed"], ["node1", "val1", "sentry0b", "rpc"], ["node2", "val2", "sentry1", "archive"], ["node3", "val3", "sentry2"], ["sentry3"]]
GOOD, WARN, BAD = "#0aac23", "#d28e05", "#dc3c3d"
N = 'role=~"$role"'


def color(name: str, hue: str) -> dict:
    return {"matcher": {"id": "byName", "options": name}, "properties": [{"id": "color", "value": {"mode": "fixed", "fixedColor": hue}}]}


def targets(queries) -> list:
    queries = [(queries, "{{node}}")] if isinstance(queries, str) else queries
    return [{"refId": chr(65 + i), "expr": e, "legendFormat": name, "datasource": SOURCE} for i, (e, name) in enumerate(queries)]


def stat(title, query, unit="none", steps=None, help=""):
    """One number. steps: [(from, colour)], the first one from the beginning."""
    steps = [{"color": c, "value": v} for v, c in (steps or [(None, "text")])]
    return {
        "type": "stat", "title": title, "description": help, "targets": targets([(query, title)]), "w": 4, "h": 4,
        "fieldConfig": {"defaults": {"unit": unit, "color": {"mode": "thresholds"}, "thresholds": {"mode": "absolute", "steps": steps}, "noValue": "no data"}, "overrides": []},
        "options": {"colorMode": "value", "graphMode": "none", "reduceOptions": {"calcs": ["lastNotNull"]}},
    }  # fmt: skip


def lines(title, queries, unit="none", help="", w=12, **limits):
    names = [q[1] for q in queries] if isinstance(queries, list) else []
    overrides = [color(n, HUES[i]) for i, group in enumerate(NODES) for n in group] + [color(n, HUES[i % 5]) for i, n in enumerate(names) if "{" not in n]
    return {
        "type": "timeseries", "title": title, "description": help, "targets": targets(queries), "w": w, "h": 8,
        "fieldConfig": {"defaults": {"unit": unit, "custom": {"lineWidth": 2, "fillOpacity": 0, "showPoints": "never", "spanNulls": False}, **limits}, "overrides": overrides},
        "options": {"legend": {"displayMode": "table", "placement": "right", "calcs": ["lastNotNull"]}, "tooltip": {"mode": "multi", "sort": "none"}},
    }  # fmt: skip


def alerts(title, names):
    query = f'ALERTS{{alertname=~"{names}",alertstate="firing"}}'
    return {
        "type": "table", "title": title, "description": "Empty is good. What to do: docs/operations/INCIDENT_RESPONSE.md", "w": 24, "h": 6,
        "targets": [{**targets([(query, "")])[0], "format": "table", "instant": True}],
        "fieldConfig": {"defaults": {"noValue": "-"}, "overrides": []}, "options": {"showHeader": True},
        "transformations": [{"id": "filterFieldsByName", "options": {"include": {"names": ["alertname", "severity", "node", "job"]}}}],
    }  # fmt: skip


ZERO_GOOD = [(None, GOOD), (1, BAD)]
height = "cometbft_consensus_latest_block_height"
interval = "max(rate(cometbft_consensus_block_interval_seconds_sum[1m]) / rate(cometbft_consensus_block_interval_seconds_count[1m]))"

BOARDS = {
    "network": ("Network overview", [
        stat("Block height", f"max({height})"),
        stat("Seconds per block", interval, "s"),
        stat("Missing validators", "max(cometbft_consensus_missing_validators)", steps=ZERO_GOOD),
        stat("Nodes that answer", 'sum(up{job="cometbft"})', help="Compare with the number of your nodes."),
        stat("Firing alerts", 'count(ALERTS{alertstate="firing"}) or vector(0)', steps=[(None, GOOD), (1, WARN)]),
        stat("Free disk", 'min(node_filesystem_avail_bytes{mountpoint="/"} / node_filesystem_size_bytes{mountpoint="/"})', "percentunit", [(None, BAD), (0.1, WARN), (0.2, GOOD)]),
        alerts("What fires now", ".+"),
        lines("Block height by node", f"{height}{{{N}}}", help="A flat line is a stopped node."),
        lines("Peers", f"cometbft_p2p_peers{{{N}}}", min=0),
        lines("Transactions per second in blocks", [("max(rate(cometbft_consensus_total_txs[1m]))", "network")], "none", min=0),
        lines("Answers (1) or not (0)", 'probe_success{job="rpc"}', min=0, max=1),
    ]),
    "validators": ("Validator health", [
        stat("Validators", "max(cometbft_consensus_validators)"),
        stat("Missing", "max(cometbft_consensus_missing_validators)", steps=ZERO_GOOD),
        stat("Missing power", "max(cometbft_consensus_missing_validators_power / cometbft_consensus_validators_power)", "percentunit", [(None, GOOD), (0.01, WARN), (0.25, BAD)], "The chain stops when a third is missing."),
        stat("Double signing", "max(max_over_time(cometbft_consensus_byzantine_validators[1h]))", steps=ZERO_GOOD),
        lines("Last height signed by the validator of each node", 'max by (node) (cometbft_consensus_validator_last_signed_height{role="validator"})'),
        lines("Blocks since the last signature", 'scalar(max(cometbft_consensus_latest_block_height)) - max by (node) (cometbft_consensus_validator_last_signed_height{role="validator"})', help="Rises while a validator does not sign.", min=0),
        lines("Voting power", 'max by (node) (cometbft_consensus_validator_power{role="validator"})', min=0),
        lines("Restarts in the last hour", 'changes(process_start_time_seconds{job="cometbft",role="validator"}[1h])', min=0),
    ]),
    "consensus": ("Consensus", [
        stat("Height", "max(cometbft_consensus_height)"),
        stat("Round", "max(cometbft_consensus_rounds)", steps=[(None, GOOD), (1, WARN), (2, BAD)], help="0 is normal: the first proposal was accepted."),
        lines("Rounds", f"cometbft_consensus_rounds{{{N}}}", min=0),
        lines("Seconds per block", [(interval, "network")], "s", min=0),
        lines("Time until two thirds have pre-voted", f"cometbft_consensus_quorum_prevote_delay{{{N}}}", "s", help="Grows with the distance between the validators.", min=0),
        lines("Votes that came too late, per second", f"sum by (node) (rate(cometbft_consensus_late_votes{{{N}}}[1m]))", min=0),
        lines("Block size", f"cometbft_consensus_block_size_bytes{{{N}}}", "bytes", min=0),
        lines("Catching up (1)", f"cometbft_blocksync_syncing{{{N}}}", min=0, max=1),
    ]),
    "transactions": ("Transactions", [
        stat("Per second", "max(rate(cometbft_consensus_total_txs[1m]))"),
        stat("Waiting in the mempool", "max(cometbft_mempool_size)", steps=[(None, GOOD), (1000, WARN), (4000, BAD)]),
        stat("Followed by the gateway", "max(wanger_gateway_open_transactions)", help="Submitted and not yet decided."),
        lines("Transactions per second in blocks", [("max(rate(cometbft_consensus_total_txs[1m]))", "network")], min=0),
        lines("Transactions that wait in the mempool", f"cometbft_mempool_size{{{N}}}", min=0),
        lines("Bytes that wait in the mempool", f"cometbft_mempool_size_bytes{{{N}}}", "bytes", min=0),
        lines("Submitted to the gateway, per second", [('sum by (status) (rate(wanger_gateway_requests_total{route="POST /v1/transactions"}[1m]))', "status {{status}}")], min=0),
    ]),
    "rpc": ("RPC and gateway", [
        stat("Nodes ready", 'sum(probe_success{job="rpc"})'),
        stat("Services ready", 'min(probe_success{job="ready"})', steps=[(None, BAD), (1, GOOD)]),
        stat("Blocks the index is behind", "max(wanger_gateway_node_height - wanger_gateway_index_height)", steps=[(None, GOOD), (5, WARN), (20, BAD)]),
        stat("Time for 95% of answers", "histogram_quantile(0.95, sum by (le) (rate(wanger_gateway_request_seconds_bucket[5m])))", "s", [(None, GOOD), (0.5, WARN), (2, BAD)]),
        lines("Time to answer a node's RPC", 'probe_duration_seconds{job="rpc"}', "s", min=0),
        lines("Requests to the gateway, per second", [("sum(rate(wanger_gateway_requests_total[1m]))", "all"), ('sum(rate(wanger_gateway_requests_total{status=~"5.."}[1m])) or vector(0)', "errors"), ("sum(rate(wanger_gateway_rate_limited_total[1m]))", "over the limit")], min=0),
        lines("Requests by address, per second", [('topk(5, sum by (route) (rate(wanger_gateway_requests_total[5m])))', "{{route}}")], min=0),
        lines("Open connections of the proxies", [("nginx_connections_active", "{{proxy}}")], min=0),
    ]),
    "infrastructure": ("Infrastructure", [
        stat("Free memory", "min(node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes)", "percentunit", [(None, BAD), (0.1, WARN), (0.2, GOOD)]),
        stat("Load per core", 'max(node_load5) / count(node_cpu_seconds_total{mode="idle"})', "percentunit", [(None, GOOD), (1, WARN), (2, BAD)]),
        lines("Memory", f'process_resident_memory_bytes{{job="cometbft",{N}}}', "bytes", min=0),
        lines("CPU cores in use", f'rate(process_cpu_seconds_total{{job="cometbft",{N}}}[1m])', min=0),
        lines("Network, received per second", f'rate(process_network_receive_bytes_total{{job="cometbft",{N}}}[1m])', "Bps", min=0),
        lines("Open files", f'process_open_fds{{job="cometbft",{N}}}', min=0),
        lines("Restarts in the last hour", f'changes(process_start_time_seconds{{job="cometbft",{N}}}[1h])', min=0),
    ]),
    "signer": ("Signer", [
        stat("Signer answers", 'min(up{job="signer"})', steps=[(None, BAD), (1, GOOD)]),
        stat("Seconds since the node asked", "max(time() - wanger_signer_last_request_timestamp_seconds)", "s", [(None, GOOD), (15, WARN), (60, BAD)], "The node asks all the time while it is connected."),
        stat("Refused in the last hour", 'sum(increase(wanger_signer_requests_total{result="refused"}[1h]))', steps=ZERO_GOOD, help="Look into audit.jsonl of the signer."),
        lines("Signatures per second", [('sum by (kind) (rate(wanger_signer_requests_total{result="signed"}[1m]))', "{{kind}}")], min=0),
        lines("Refusals per second", [('sum by (kind) (rate(wanger_signer_requests_total{result="refused"}[1m]))', "{{kind}}")], min=0),
        lines("Signed height and height of the network", [("max(wanger_signer_height)", "signer"), (f"max({height})", "network")]),
    ]),
    "storage": ("Storage and snapshots", [
        stat("Free disk", 'min(node_filesystem_avail_bytes{mountpoint="/"} / node_filesystem_size_bytes{mountpoint="/"})', "percentunit", [(None, BAD), (0.1, WARN), (0.2, GOOD)]),
        stat("Age of the newest snapshot, in blocks", f"max({height}) - max(wanger_snapshot_height)", steps=[(None, GOOD), (200, WARN)]),
        lines("Size of the databases", "sum by (node) (wanger_data_bytes)", "bytes", min=0),
        lines("Growth per hour", "sum by (node) (deriv(wanger_data_bytes[30m])) * 3600", "bytes"),
        lines("Newest snapshot", "wanger_snapshot_height > 0"),
        lines("Size by database", [("sum by (store) (wanger_data_bytes)", "{{store}}")], "bytes", min=0),
    ]),
    "upgrade": ("Upgrade status", [
        stat("Height", f"max({height})", help="Compare with: wangerd query upgrade plan"),
        stat("Nodes that answer", 'sum(up{job="cometbft"})'),
        stat("Nodes at the top", f"count({height} >= scalar(max({height})) - 2)"),
        stat("Restarted in the last hour", 'count(changes(process_start_time_seconds{job="cometbft"}[1h]) > 0) or vector(0)'),
        lines("Minutes since the last start", f'(time() - process_start_time_seconds{{job="cometbft",{N}}}) / 60', help="Falls to 0 when a node starts with the new release.", min=0),
        lines("Block height by node", f"{height}{{{N}}}", help="All nodes stop at the same height, then go on together."),
        lines("Missing validators", [("max(cometbft_consensus_missing_validators)", "missing")], min=0),
    ]),
    "security": ("Security events", [
        stat("Double signing", "max(max_over_time(cometbft_consensus_byzantine_validators[1h]))", steps=ZERO_GOOD),
        stat("Refused by the signer", 'sum(increase(wanger_signer_requests_total{result="refused"}[1h]))', steps=ZERO_GOOD),
        stat("Unknown API keys", 'sum(increase(wanger_gateway_requests_total{status="401"}[1h])) or vector(0)', steps=[(None, GOOD), (20, WARN)]),
        stat("Over the limit", "sum(increase(wanger_gateway_rate_limited_total[1h]))", steps=[(None, GOOD), (1000, WARN)]),
        alerts("Security alerts that fire", "DoubleSigning|Signer.*|RpcAbuse|KeyGuessing|ProxyCrowded"),
        lines("Refused requests per second", [("sum(rate(wanger_gateway_rate_limited_total[1m]))", "over the limit"), ('sum(rate(wanger_gateway_requests_total{status="401"}[1m])) or vector(0)', "unknown key"), ('sum(rate(wanger_gateway_requests_total{status="403"}[1m])) or vector(0)', "not allowed")], min=0),
        lines("New connections per second", [("rate(nginx_connections_accepted[1m])", "{{proxy}}")], min=0),
        lines("Peers", f"cometbft_p2p_peers{{{N}}}", help="A sudden change of the peers of a sentry deserves a look.", min=0),
    ]),
}  # fmt: skip


def board(name: str, title: str, panels: list) -> str:
    x = y = row = 0
    for i, p in enumerate(panels):
        w, h = p.pop("w"), p.pop("h")
        if x + w > 24:
            x, y, row = 0, y + row, 0
        p |= {"id": i + 1, "datasource": SOURCE, "gridPos": {"x": x, "y": y, "w": w, "h": h}}
        x, row = x + w, max(row, h)
        if i + 1 < len(panels) and panels[i + 1]["h"] != h:
            x, y, row = 0, y + row, 0
    roles = ["validator", "sentry", "other"]
    role = {
        "name": "role", "label": "Nodes", "type": "custom", "query": ",".join(roles), "includeAll": True, "current": {"text": "validator", "value": "validator"},
        "options": [{"text": r, "value": r, "selected": r == "validator"} for r in roles],
    }  # fmt: skip
    links = [{"title": "Dashboards", "type": "dashboards", "tags": ["wanger"], "asDropdown": True, "keepTime": True}]
    data = {
        "uid": f"wanger-{name}", "title": title, "tags": ["wanger"], "schemaVersion": 39, "version": 1, "editable": False, "refresh": "10s", "timezone": "browser",
        "time": {"from": "now-30m", "to": "now"}, "links": links, "templating": {"list": [role]}, "panels": panels,
    }  # fmt: skip
    return json.dumps(data, indent=1) + "\n"


files = {f"{name}.json": board(name, *spec) for name, spec in BOARDS.items()}
if "--check" in sys.argv:
    found = {p.name: p.read_text() for p in HERE.iterdir()}
    sys.exit(0 if found == files else "the dashboards are not current: run monitoring/grafana/build.py")
for old in HERE.glob("*.json"):
    if old.name not in files:
        old.unlink()
for name, text in files.items():
    (HERE / name).write_text(text)
