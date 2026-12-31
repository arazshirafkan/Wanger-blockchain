# Governance

The standard `x/gov` module: a proposal carries messages, stake votes, and the messages run if the vote passes.

| Parameter | local | testnet (proposal) |
|---|---|---|
| Deposit, expedited | 10, 50 WANG | 100, 500 WANG |
| Deposit period | 1 minute | 2 days |
| Voting period, expedited | 1 minute, 30 seconds | 2 days, 1 day |
| Quorum, threshold, veto | 33.4%, 50%, 33.4% | same (SDK defaults) |

A vote can change module and consensus parameters, spend the community pool and schedule an upgrade. It cannot mint
tokens, take funds from an account or change code: validators must install new software themselves.

**Privileged operations.** The only authority in the code is the address of the governance module. There is no admin
key, no freeze and no address of Wanger with special rights.

**Bootstrap stage, plainly.** As long as one organisation holds most of the stake, it decides every vote alone. Such a
network is centralised, and must be described that way. Stage B begins when no operator holds a third of the stake.

Tested: a parameter change from proposal to effect (`TestUse`), spending from the community pool, veto, hostile proposals and changes of the fee floor (`chain/app/gov_test.go`), upgrades
(`make test-upgrade`), a vote in the wallet (`make test-web`). Decisions that are open: [OWNER_DECISIONS.md](OWNER_DECISIONS.md).
