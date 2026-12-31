# Technical debt

The repository started empty, so there is no inherited debt. This list holds what the milestones knowingly left.

| # | Item | Effect | Plan |
|---|---|---|---|
| T1 | The simulation test adapts code of the SDK's simapp | Must follow upstream at each SDK upgrade | Compare at each upgrade |
| T2 | `app.go` follows simapp's manual wiring | Same | Same |
| T4 | `v2` is rehearsed from the program of milestone 1 on a small state, not on a large or public one | A real migration can still fail or take long | Rehearse each real release on exported state |
| T5 | Account transactions are tested with one key type (secp256k1) and direct signing | Multisig and Amino signing rely on SDK tests | Add with the SDK milestone |
| T6 | Go is pinned to 1.26 because the SDK release is built with it | 1.27 is untested here | Follow the SDK |
| T7 | `chain/third_party/openpgp` replaces a module of the SDK | Must be checked at each SDK upgrade | Delete it when the SDK uses a maintained package |
| T9 | The simulation framework frees no memory before a process ends; more blocks or seeds may not fit a CI machine | Test is killed | Keep one process for each group |
| T8 | `wanger-signer` works around two defects of CometBFT v0.40.1 | Same, at each CometBFT upgrade | Report upstream; delete the workaround when fixed |
