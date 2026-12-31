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

## After milestone 2

The master build covers everything that was planned here: [status](MASTER_BUILD_STATUS.md). Decisions for the owner: [OWNER_DECISIONS.md](governance/OWNER_DECISIONS.md).
