# Technical debt

The repository started empty, so there is no inherited debt. This list holds what the first milestone knowingly left.

| # | Item | Effect | Plan |
|---|---|---|---|
| T1 | The simulation test adapts code of the SDK's simapp | Must follow upstream at each SDK upgrade | Compare at each upgrade |
| T2 | `app.go` follows simapp's manual wiring | Same | Same |
| T3 | The minimum fee is a setting of each node, not a rule of the chain | A proposer can include a transaction with a lower fee | Decide before the public testnet (ADR-0007) |
| T4 | No upgrade has been rehearsed: there is only one version | The upgrade path is wired but unproven | Rehearse with the first state change |
| T5 | Account transactions are tested with one key type (secp256k1) and direct signing | Multisig and Amino signing rely on SDK tests | Add with the SDK milestone |
| T6 | Go is pinned to 1.26 because the SDK release is built with it | 1.27 is untested here | Follow the SDK |
