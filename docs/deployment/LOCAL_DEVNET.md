# Local devnet

Four validators, each in its own container with its own keys, volume and configuration. It shows that the software works.
It is not a decentralised network: everything runs on one computer.

| Command | Does |
|---|---|
| `make devnet-up` | Builds the images, creates keys and genesis the first time, starts and waits until all nodes are healthy |
| `make devnet-status` | Containers and block heights |
| `make devnet-verify` | Transfer, equal state on all nodes, network split and recovery (about 2 minutes) |
| `make devnet-upgrade` | Upgrades it by vote to a test release and checks it ([runbook](../operations/UPGRADE_RUNBOOK.md), about 6 minutes) |
| `make monitoring-up` | Prometheus, Alertmanager, Grafana on <http://127.0.0.1:3000> ([more](../operations/MONITORING.md)) |
| `make devnet-logs` | Logs |
| `make devnet-down` | Stops and keeps the state |
| `make devnet-reset` | **Deletes** state and test keys, starts again |

Needs Docker with Compose v2. All ports are bound to 127.0.0.1:

| | node0 | node1 | node2 | node3 |
|---|---|---|---|---|
| RPC | 26657 | 26667 | 26677 | 26687 |
| REST, gRPC | 1317, 9090 | | | |

`devnet/wangerd.sh` runs the command line with the test users alice and bob:

```sh
devnet/wangerd.sh query bank balances "$(devnet/wangerd.sh keys show alice -a)"
```

More examples: [TRANSACTION_SPEC.md](../protocol/TRANSACTION_SPEC.md). Without Docker:

```sh
make build && WANGERD=build/wangerd OUT=devnet/data devnet/scripts/init.sh
build/wangerd start --home devnet/data/node0   # one terminal per node, node0 to node3
```

Behind a proxy that inspects TLS:
`make devnet-up DOCKER_BUILD_FLAGS="--network host --secret id=extra_ca,src=/path/to/ca.crt"`

After a change of the genesis parameters or the state machine, use `make devnet-reset`: old state does not fit.
