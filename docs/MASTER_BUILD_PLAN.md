# Plan of the master build

Each phase ends with tests, a security look at the change, documents and a commit. [Status](MASTER_BUILD_STATUS.md) is kept up to date.

| Phase | Done when |
|---|---|
| 0 Baseline | Every claim of milestone 2 was checked again |
| 1 Protocol | The fee floor is consensus; the client rules are written and tested; hostile votes tested; upgrade from the old binary tested |
| 2 Network | Sentry and RPC profiles run in containers; faults with real network delay and cuts pass; hosts can be set up from one inventory |
| 3 Signer | Rate limit, audit log, safe stop and an interface for hardware; attacks on it tested |
| 4 Monitoring | Ten dashboards; every critical alert was seen firing and ending |
| 5 Genesis, votes, economics | One command builds the same genesis from the same input; signed manifest; options for the owner |
| 6 Interoperability | Tokens cross between two networks through a relayer; written decisions on EVM and bridges |
| 7 Developers | Gateway, indexer and three SDKs send and follow a real transaction in CI |
| 8 Explorer, 9 Wallet | Browser tests in English and Persian against a real network |
| 10 Identity and assets | Modules with rules, limits, events; credentials work with an established library |
| 11 Security | Register of findings; static analysis, fuzzing, race detector, scans |
| 12 CI and releases | Reproducible build proved in CI; release files with checksums; nothing is published by itself |
| 13 Public testnet package | A rehearsal on one computer; nothing is launched |
| 14 Decisions | Recommendations on licence, names and parameters |
| 15 Integration | The 24 steps of the brief run as one test |

Decisions about the design are in [ARCHITECTURE_DECISIONS.md](architecture/ARCHITECTURE_DECISIONS.md).
