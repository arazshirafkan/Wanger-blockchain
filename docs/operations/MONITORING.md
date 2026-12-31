# Monitoring

Prometheus, Alertmanager and Grafana for the devnet. Everything stays on this computer: all ports are bound to 127.0.0.1
and alerts are sent nowhere.

| Command | Does |
|---|---|
| `make monitoring-up` | Starts it next to a running devnet |
| `make monitoring-check` | Validates all files and tests each alert rule with made-up data. No devnet needed |
| `make monitoring-verify` | Stops one validator, then a second one, and checks that the alerts reach Alertmanager and end after the repair (about 3 minutes) |
| `make monitoring-down` | Stops it and keeps its data |

Grafana: <http://127.0.0.1:3000> (no login, read only). Prometheus: <http://127.0.0.1:9095>. Alertmanager:
<http://127.0.0.1:9093>.

The rehearsal of a public testnet (`make testnet-up`) has the same programs and more to watch:

| Command | Does |
|---|---|
| `make testnet-monitoring-up` | Starts it for the running rehearsal, on the same ports |
| `make testnet-drill` | Stops signer, gateway, validator and RPC node, floods the API, and checks that each alert reaches a stand-in for a messenger, begins **and** ends, and that every query of every dashboard has data (about 6 minutes) |

## Dashboards

Ten, written by `monitoring/grafana/build.py`: network overview, validator health, consensus, transactions, RPC and gateway, infrastructure, signer, storage
and snapshots, upgrade status, security events. Change the program, not the JSON files. On the devnet the panels for signer, gateway and proxy are empty,
because it has none.

## What is measured

| Question | Source |
|---|---|
| Height, block time, rounds, missing validators, last signature, evidence, peers, mempool, syncing | CometBFT, port 26660 |
| Restarts, memory, CPU of each node | The same endpoint (`process_*`) |
| Transactions, time in begin and end blocker | Cosmos SDK telemetry, `/metrics` on the REST port |
| Does the RPC answer, and how fast | blackbox exporter asks `/health` |
| Size of each database | A small container that sees only `data/`, read-only. It cannot see `config/` with the keys |
| Signatures and refusals of the remote signer, last request of its node | `wanger-signer --metrics` |
| Requests, errors, refusals, index height, open submissions | Gateway, port 9464 |
| Open and new connections of the proxies | nginx exporter |
| Newest snapshot | The container that measures the databases |
| CPU, memory, disk of the computer | node exporter, without access to its files |

## Alerts

`monitoring/alerts.yml` has 20 for the chain, `alerts.services.yml` 12 for signer, gateway and proxies. Each has a severity, a test with
made-up data, and a section in [INCIDENT_RESPONSE.md](INCIDENT_RESPONSE.md) with its owner and what to do; `make monitoring-check`
fails when one is missing.

| | Proof |
|---|---|
| ChainHalted, NodeDown, RpcDown, ValidatorsMissing, QuorumAtRisk, NodeRestarted | Real faults on the devnet, seen in Alertmanager, ended after the repair |
| SignerDown, SignerIdle, OwnValidatorSilent, ServiceDown, RpcAbuse | Real faults on the rehearsal; the message for beginning and end arrived |
| All others | Rule test with made-up data; the drill also checks that every metric they use exists |

In the drill of 2026-12-31 the alerts for a stopped validator were complete after 68 s and the one for a stopped chain after
75 s. The waiting times in the rules cause most of that: they keep a short hiccup from waking somebody.

## Limits, and what a real network needs (recommended, not done)

- MemoryHigh fires at 3 GB. A node with default settings needs about 1.8 GiB after an hour of load.
- The limits fit four equal validators with a block every 2 to 3 seconds on one computer. Set them again for each network.
- Alertmanager needs a receiver: [`alertmanager.example.yml`](../../monitoring/alertmanager.example.yml) shows a webhook, mail and Slack with credentials in
  files. Its syntax is checked; delivery was tested only to the stand-in, no real account is connected.
- Monitoring on the same computer dies with it. Real validators need it elsewhere, and something that notices when the
  monitoring itself is dead.
- The metrics port must never be public: it shows peers and versions. Use a private network.
- Each operator watches the own nodes. One shared Prometheus for all validators would be a single point of failure.
