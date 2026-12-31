# Wanger Blockchain

A sovereign layer 1 blockchain built with Cosmos SDK v0.55 and CometBFT v0.40, in Go.

**State: works on one machine and is tested there. There is no public network, no token of value and no outside audit.**
Chain, signer, gateway, SDKs, explorer and wallet exist. What was tested how: [docs/MASTER_BUILD_STATUS.md](docs/MASTER_BUILD_STATUS.md).

## Try it

Needs Docker with Compose v2.

```sh
make devnet-up        # four validators; RPC on http://127.0.0.1:26657
make devnet-verify    # transfer, equal state, network split and recovery
BOB=$(devnet/wangerd.sh keys show bob -a)
devnet/wangerd.sh tx bank send alice "$BOB" 1000uwang --fees 5000uwang -y
make monitoring-up    # Grafana on http://127.0.0.1:3000
make devnet-down      # or devnet-reset to start from zero

make testnet-up       # the whole product: sentries, signer, gateway, explorer on :18081, wallet on :18082
make testnet-down
```

## Develop

Needs Go 1.26. `make help` lists everything.

| | |
|---|---|
| `make build` | `build/wangerd`, `build/wanger-signer` |
| `make test` | unit and state machine tests (seconds) |
| `make test-e2e` | real processes: payments, staking, votes, crashes, joining (3 to 4 minutes) |
| `make test-upgrade`, `make test-operations` | upgrades, remote signer, backup, recovery, key rotation (3 minutes each) |
| `make test-load`, `make test-soak` | measurements on this computer (15 minutes, 1 hour) |
| `make test-distance`, `make test-hosts`, `make test-disk` | delay, split networks, wrong clocks, machines with systemd, full disk |
| `make test-gateway`, `make test-sdk`, `make test-web`, `make test-ibc` | clients and a second network |
| `make test-integration` | the whole product from start to upgrade (20 minutes) |
| `make test-sim`, `make test-fuzz` | random operations, arbitrary bytes |
| `make lint`, `make vuln` | static analysis, known vulnerabilities |
| `make verify` | all that a change must pass |

## What is special about this chain

- No code can create tokens after genesis ([ADR-0005](docs/architecture/ARCHITECTURE_DECISIONS.md)).
- No admin key and no privileged validator. Parameters change by vote only.
- Anybody with enough stake can validate.
- Mainnet parameters do not exist, and the software refuses to make them.

## Documentation

Start: [use it](docs/developers/GETTING_STARTED.md) · [develop](docs/deployment/LOCAL_DEVELOPMENT.md) · [operate](docs/operations/OPERATIONS_MANUAL.md) · [several machines](docs/deployment/MULTI_MACHINE_DEPLOYMENT.md) ·
[public testnet package](docs/deployment/PUBLIC_TESTNET_READINESS.md) · [decisions for the owner](docs/governance/OWNER_DECISIONS.md) · [releases](docs/releases/RELEASE_PROCESS.md)

[Protocol](docs/protocol/PROTOCOL_SPECIFICATION.md) ·
[Network](docs/architecture/NETWORK_ARCHITECTURE.md) ·
[IBC](docs/architecture/INTEROPERABILITY.md) ·
[Security](docs/security/SECURITY_ARCHITECTURE.md) ·
[Findings](docs/security/SECURITY_FINDINGS.md) ·
[API](docs/developers/API_REFERENCE.md) ·
[SDKs](docs/developers/SDK_GUIDES.md) ·
[Economic options](docs/economics/ECONOMIC_MODEL_OPTIONS.md) ·
[Architecture](docs/architecture/SYSTEM_ARCHITECTURE.md) ·
[Decisions](docs/architecture/ARCHITECTURE_DECISIONS.md) ·
[Versions](docs/architecture/VERSION_COMPATIBILITY.md) ·
[Devnet](docs/deployment/LOCAL_DEVNET.md) ·
[Genesis](docs/protocol/GENESIS_SPEC.md) ·
[Transactions](docs/protocol/TRANSACTION_SPEC.md) ·
[Validators](docs/validators/VALIDATOR_GUIDE.md) ·
[Keys](docs/security/KEY_MANAGEMENT.md) ·
[Threat model](docs/security/THREAT_MODEL.md) ·
[Test report](docs/security/SECURITY_TEST_REPORT.md) ·
[Token](docs/economics/TOKEN_MODEL.md) ·
[Fees](docs/economics/FEE_MODEL.md) ·
[Governance](docs/governance/GOVERNANCE_MODEL.md) ·
[Upgrades](docs/governance/UPGRADE_POLICY.md) ·
[Readiness](docs/deployment/PRODUCTION_READINESS.md) ·
[Audit](docs/audit/REPOSITORY_AUDIT.md)

Operations: [Upgrade](docs/operations/UPGRADE_RUNBOOK.md) ·
[Incidents](docs/operations/INCIDENT_RESPONSE.md) ·
[Recovery](docs/operations/VALIDATOR_RECOVERY.md) ·
[Backup](docs/operations/BACKUP_AND_RESTORE.md) ·
[Monitoring](docs/operations/MONITORING.md) ·
[Load](docs/operations/LOAD_TEST_REPORT.md) ·
[Remote signer](docs/security/REMOTE_SIGNER.md) ·
[OpenPGP](docs/security/OPENPGP_REMEDIATION.md)

The owner has not chosen a licence yet. [What that means](docs/governance/OWNER_DECISIONS.md); parts of others are listed in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
