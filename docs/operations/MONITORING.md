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
| `make testnet-drill` | Stops signer, gateway, validator and RPC node, floods the API, cuts off the archive node, guesses keys, restarts a node again and again, and checks that each alert reaches a stand-in for a messenger, begins **and** ends, and that every query of every dashboard has data (about 9 minutes) |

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

15 were caused by a real fault, 17 only by made-up data in a rule test. For all of them the drill checks that the metrics exist. **No person gets a message: no real
receiver is connected.** The last column is a judgement, not a measurement.

| Alert | Severity | Waits | Proof that it fires | Fires without a fault when |
|---|---|---|---|---|
| [ChainHalted](INCIDENT_RESPONSE.md#the-chain-has-stopped) | critical | 15s | real, devnet | a planned halt for an upgrade |
| [ValidatorsMissing](INCIDENT_RESPONSE.md#a-validator-misses-blocks) | warning | 30s | real, devnet | any validator that is restarted for longer than 30 s |
| [OwnValidatorSilent](INCIDENT_RESPONSE.md#a-validator-misses-blocks) | critical | 30s | real, rehearsal, message sent and ended | a validator that was taken out on purpose |
| [ValidatorLeft](INCIDENT_RESPONSE.md#a-validator-misses-blocks) | warning | 30s | made-up data only | somebody leaves on purpose; goes on for an hour |
| [QuorumAtRisk](INCIDENT_RESPONSE.md#a-validator-misses-blocks) | critical | 1m | real, devnet | with four equal validators already one missing is enough |
| [DoubleSigning](INCIDENT_RESPONSE.md#double-signing) | critical | at once | made-up data only | none known |
| [ConsensusSlow](INCIDENT_RESPONSE.md#blocks-are-slow) | warning | 30s | made-up data only | a proposer that is away; long distances |
| [MempoolFilling](INCIDENT_RESPONSE.md#blocks-are-slow) | warning | 30s | made-up data only | a short wave of payments |
| [TransactionsLost](INCIDENT_RESPONSE.md#blocks-are-slow) | warning | at once | made-up data only; the metric was seen to count in `make test-reliability` | counts also refusals that the client was told about; a Prometheus without history |
| [NodeDown](INCIDENT_RESPONSE.md#a-node-is-down) | critical | 20s | real, rehearsal, message sent and ended | planned restart over 20 s |
| [RpcDown](INCIDENT_RESPONSE.md#a-node-is-down) | warning | 20s | real, rehearsal, message sent and ended | planned restart over 20 s |
| [NodeBehind](INCIDENT_RESPONSE.md#a-node-is-behind) | warning | 30s | real, rehearsal, message sent and ended | a new node that is catching up |
| [FewPeers](INCIDENT_RESPONSE.md#a-node-is-behind) | warning | 1m | real, rehearsal, message sent and ended | a new node in its first minute |
| [NodeRestarted](INCIDENT_RESPONSE.md#a-node-is-down) | info | at once | real, devnet | every planned restart; only for information |
| [RestartLoop](INCIDENT_RESPONSE.md#a-node-is-down) | critical | at once | real, rehearsal, message sent; its end takes 10 minutes and was not waited for | three planned restarts in 10 minutes |
| [MemoryHigh](INCIDENT_RESPONSE.md#resources-run-out) | warning | 2m | made-up data only | a large state with the default cache |
| [CpuHigh](INCIDENT_RESPONSE.md#resources-run-out) | warning | 5m | made-up data only | catching up; high load |
| [DiskLow](INCIDENT_RESPONSE.md#resources-run-out) | critical | 1m | made-up data only | a small disk: it measures a share, not a size |
| [StorageGrowsFast](INCIDENT_RESPONSE.md#resources-run-out) | warning | at once | made-up data only | catching up |
| [TargetDown](INCIDENT_RESPONSE.md#monitoring-is-blind) | warning | 1m | made-up data only | none known |
| [SignerDown](INCIDENT_RESPONSE.md#the-signer-does-not-sign) | critical | 20s | real, rehearsal, message sent and ended | planned restart over 20 s |
| [SignerIdle](INCIDENT_RESPONSE.md#the-signer-does-not-sign) | critical | 20s | real, rehearsal, message sent and ended | its node is restarted |
| [SignerRefuses](INCIDENT_RESPONSE.md#the-signer-refuses-requests) | critical | at once | made-up data only | the node repeats a request after a crash |
| [ServiceDown](INCIDENT_RESPONSE.md#gateway-or-pages-do-not-serve) | critical | 20s | real, rehearsal, message sent and ended | planned restart over 20 s |
| [IndexBehind](INCIDENT_RESPONSE.md#gateway-or-pages-do-not-serve) | warning | 30s | made-up data only | the index is built again |
| [IndexBroken](INCIDENT_RESPONSE.md#gateway-or-pages-do-not-serve) | critical | at once | made-up data only | none known |
| [GatewayErrors](INCIDENT_RESPONSE.md#gateway-or-pages-do-not-serve) | warning | 1m | made-up data only | the node behind it is restarted |
| [TransactionsStuck](INCIDENT_RESPONSE.md#blocks-are-slow) | warning | 5m | made-up data only | a wave of payments with a low fee |
| [SnapshotOld](INCIDENT_RESPONSE.md#resources-run-out) | warning | 1m | made-up data only | other snapshot interval |
| [RpcAbuse](INCIDENT_RESPONSE.md#somebody-floods-the-rpc) | warning | 10s | real, rehearsal, message sent and ended | many users behind one address |
| [ProxyCrowded](INCIDENT_RESPONSE.md#somebody-floods-the-rpc) | critical | 30s | made-up data only | many honest users |
| [KeyGuessing](INCIDENT_RESPONSE.md#somebody-floods-the-rpc) | warning | at once | real, rehearsal, message sent; its end takes 5 minutes and was not waited for | a customer with an old key in a loop |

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
