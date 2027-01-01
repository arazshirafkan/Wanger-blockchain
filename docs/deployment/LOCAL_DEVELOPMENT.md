# Local development

Needs Go 1.26, Node 22, Python 3.13 and, for the networks, Docker with Compose v2. `make help` lists every command.

| You want | Command | More |
|---|---|---|
| Programs | `make build` | |
| A small network | `make devnet-up` | [LOCAL_DEVNET.md](LOCAL_DEVNET.md) |
| Everything a public testnet would have | `make testnet-up`, then `make testnet-monitoring-up` | [PUBLIC_TESTNET_READINESS.md](PUBLIC_TESTNET_READINESS.md) |
| Machines with systemd and SSH | `make test-hosts` | [MULTI_MACHINE_DEPLOYMENT.md](MULTI_MACHINE_DEPLOYMENT.md) |
| A network for one command | `scripts/with_network.sh <command>` | Used by the tests of gateway, SDKs and pages |

## Tests

| Command | Time | Shows |
|---|---|---|
| `make test`, `make test-race` | seconds, minutes | Rules of the state machine |
| `make test-e2e`, `test-distance`, `test-upgrade`, `test-operations`, `test-ibc` | 3 minutes each | Real processes |
| `make test-reliability` | minutes, depends on the rates | Every payment has a proven end, also when the network is overloaded |
| `make test-power-loss` | 8 minutes | Cuts the power of a virtual machine. Needs QEMU |
| `make test-integration` | 10 to 20 minutes | The whole product on a new rehearsal |
| `deploy/testnet/endurance.py 24 out.jsonl` | 24 hours | Payments and planned faults on the running rehearsal |
| `make testnet-restart` | 1 minute | Cuts all containers of the rehearsal at once and starts them in the worst order. Needs the monitoring |
| `make test-genesis` | 20 seconds | The ceremony for a genesis file |
| `make test-gateway`, `test-sdk`, `test-web` | 1 to 2 minutes each | Clients against a real network. Not while the rehearsal runs: both use port 18080 |
| `make testnet-verify`, `testnet-drill` | 4 and 9 minutes | Rehearsal: separation, abuse, faults, alerts |
| `make lint vuln scan-images` | minutes | Static analysis, known vulnerabilities |

## Where things are

The structure differs from the plan of the brief in three places, to avoid a second copy of anything:

| Part | Place | Reason |
|---|---|---|
| Signer | `chain/signer`, `chain/cmd/wanger-signer` | Uses the same CometBFT version as the node, always |
| Indexer | `gateway/internal/index` | One process and one database are enough for one gateway |
| Identity and assets | `chain/x/identity`, `chain/x/assets` | They are rules of the chain; the credential functions are in the SDKs |
