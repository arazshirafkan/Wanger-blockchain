# Status of the master build

Words: **unit** = tested inside one program, **integration** = tested with real processes on one computer. Nothing here was run by independent
operators, audited, or approved for production.

| Phase | State | Evidence |
|---|---|---|
| 0 Baseline | done | [MASTER_BUILD_BASELINE.md](audit/MASTER_BUILD_BASELINE.md) |
| 1 Protocol: fee rule, hostile votes, upgrade from the first version | integration | `make test test-upgrade` |
| 6 IBC between two networks, repair of an expired client | integration | `make test-ibc` |
| 6 EVM | not built, blocked by the 6 decimals | [EVM_DECISION.md](architecture/EVM_DECISION.md) |
| 6 Bridges | not built on purpose | [INTEROPERABILITY.md](architecture/INTEROPERABILITY.md) |
| 10 Identity and assets on the chain | unit | `chain/app/identity_test.go`, `assets_test.go` |
| All others | open | |
