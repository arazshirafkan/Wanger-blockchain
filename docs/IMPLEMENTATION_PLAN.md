# Implementation plan and status

States: **tested** (implemented and covered by a test here), **untested** (implemented or inherited from the SDK, not
tested here), **designed**, **planned**. Update this file with every milestone.

## Milestone 1: foundation and local network

| Part | State |
|---|---|
| Audit, version check, ADRs, threat model | done |
| Chain: accounts, transfers, fees, fixed supply | tested |
| Invalid, replayed and changed transactions refused | tested |
| Determinism, restart, export and import | tested |
| Staking, unbonding, downtime jail, double-sign slashing | tested |
| Governance parameter change | tested |
| Community pool spending, vesting, authz, fee grants, multisig | untested (simulation only) |
| Consensus key rotation, remote signer, upgrade path | tested in milestone 2 |
| Genesis profiles and checks | tested |
| Four-node devnet: crash, freeze, loss of quorum, split, wrong genesis, wrong configuration | tested |
| Snapshot sync, new validator joins | tested |
| CI workflows | run on every push |

## Milestone 2: operational readiness

| Part | State |
|---|---|
| Upgrade: normal, too early, defective, skipped alone, abandoned, restart | tested, with a test release |
| Upgrade of the Docker devnet by vote | tested |
| Remote signer: authentication, crashes of both sides, no second signature | tested, on one computer, key in a file |
| Hardware security module | untested |
| Backup and restore, lost server, key rotation | tested |
| Monitoring with 17 alerts | rules tested; 6 alerts tested with real faults |
| Load, RPC clients, faults under load, limits, soak | measured, on one computer |
| OpenPGP weakness GO-2026-5932 | removed |
| Runbooks | written; the technical steps are tested, the work between people is not |

## Next milestones

| # | Milestone | Done when |
|---|---|---|
| 3 | TypeScript and Python SDKs, API reference | Examples send a transfer on the devnet in CI |
| 4 | Explorer: indexer, PostgreSQL, bilingual UI | Index equals chain after a backfill and a restart |
| 5 | Identity module: ADR on DID method and library choice first, then keys, issuers, revocation | No personal data on chain; privacy review |
| 6 | Developer gateway on top of Wanger-platform | Chain and SDKs work with the gateway switched off |
| 7 | Wallet | Keys never leave the device; outside review |
| 8 | Public testnet candidate | All "T" rows in [PRODUCTION_READINESS.md](deployment/PRODUCTION_READINESS.md) are closed |

IBC, EVM and mainnet each need a separate approval.

## Decisions the owner must make

1. Licence. Recommendation: Apache-2.0, the licence of Cosmos SDK and CometBFT, because of its patent clause.
2. Final names, address prefix and coin type (ADR-0006), before the public testnet.
3. Issuance (options in [TOKEN_MODEL.md](economics/TOKEN_MODEL.md)), before mainnet.
4. Who runs the first independent validators.
