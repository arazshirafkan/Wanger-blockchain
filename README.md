# Wanger Blockchain

A sovereign layer 1 blockchain built with Cosmos SDK v0.55 and CometBFT v0.40, in Go.

**State: works on one machine and is tested there. There is no public network and no token of value.** What is tested,
untested and planned: [docs/IMPLEMENTATION_PLAN.md](docs/IMPLEMENTATION_PLAN.md).

## Try it

Needs Docker with Compose v2.

```sh
make devnet-up        # four validators; RPC on http://127.0.0.1:26657
make devnet-verify    # transfer, equal state, network split and recovery
BOB=$(devnet/wangerd.sh keys show bob -a)
devnet/wangerd.sh tx bank send alice "$BOB" 1000uwang --fees 5000uwang -y
make monitoring-up    # Grafana on http://127.0.0.1:3000
make devnet-down      # or devnet-reset to start from zero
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
| `make test-sim`, `make test-fuzz` | random operations, arbitrary bytes |
| `make lint`, `make vuln` | static analysis, known vulnerabilities |
| `make verify` | all that a change must pass |

## What is special about this chain

- No code can create tokens after genesis ([ADR-0005](docs/architecture/ARCHITECTURE_DECISIONS.md)).
- No admin key and no privileged validator. Parameters change by vote only.
- Anybody with enough stake can validate.
- Mainnet parameters do not exist, and the software refuses to make them.

## Documentation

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

No licence has been chosen yet; until then all rights are reserved, except for the parts in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
