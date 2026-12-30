# Fees

`fee = gas limit x gas price`, in `uwang`. The sender offers the fee; a node refuses offers below its own
`minimum-gas-prices` (new nodes: 0.025). A simple transfer uses about 80,000 gas; with a limit of 200,000 the fee is
5,000 uwang (0.005 WANG). The whole offer is charged, also for unused gas and for messages that fail.

Fees collect in one block and are handed out at the start of the next: 2% to the community pool (SDK default), the rest
to validators by voting power. Each validator keeps its commission (at least 5%) and its delegators share what is left.
Both parts must be withdrawn with a transaction. The community pool can only be spent by a governance vote.

| Limit | Value | Set by |
|---|---|---|
| Gas per block | 40,000,000 | consensus parameter |
| Block size | 1 MiB | consensus parameter |
| Gas price floor | 0.025 uwang | each node (ADR-0007) |

Tests: `TestFeesGoToValidatorsAndTheCommunityPool`, `TestMempoolEnforcesTheFeeFloor`.
