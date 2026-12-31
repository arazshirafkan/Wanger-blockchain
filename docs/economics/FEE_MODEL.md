# Fees

`fee = gas limit x gas price`, in `uwang`. The sender offers the fee; the chain refuses offers
below its gas price floor (0.025). A node may ask for more. A simple transfer uses about 80,000 gas; with a limit of 200,000 the fee is
5,000 uwang (0.005 WANG). The whole offer is charged, also for unused gas and for messages that fail.

Fees collect in one block and are handed out at the start of the next: 2% to the community pool (SDK default), the rest
to validators by voting power. Each validator keeps its commission (at least 5%) and its delegators share what is left.
Both parts must be withdrawn with a transaction. The community pool can only be spent by a governance vote.

| Limit | Value | Set by |
|---|---|---|
| Gas per block | 40,000,000 | consensus parameter |
| Block size | 1 MiB | consensus parameter |
| Gas price floor | 0.025 uwang | module `fees`, by vote between 0 and 1 (ADR-0014) |

A fee grant lets another account pay; the same floor holds, and the limit of the grant counts. A fee that is much too high is charged in
full: clients must warn.

## Consequences

- The cheapest spam costs 0.002 WANG for each transfer of 80,000 gas, and filling all blocks costs 1 WANG for each block. That is only
  worth something if the token is. Before a network with value the floor must be set again.
- A higher floor hurts small users first; a lower one makes filling the mempool cheap. The limit of 1 `uwang` keeps a vote affordable.
- Fees are the only income of validators, because nothing is minted.

Tests: `chain/app/fees_test.go`, `TestGovernanceChangesTheFeeFloor`, `TestFeesGoToValidatorsAndTheCommunityPool`.
