# Decisions for the owner

Recommendations with reasons. **None of them is decided**, and the repository uses development values until then.

## Licence

The repository has no licence of its own today. This is not legal advice; ask a lawyer before you decide.

**What that means.** Without a licence copyright stays with its owner by default. By publishing on GitHub the owner has given other users of GitHub some rights through its
[terms](https://docs.github.com/en/site-policy/github-terms/github-terms-of-service) (section D.5): to view the code and to fork it **within GitHub**. The law of a country can allow more, for example private study.
Everything else is unclear: whether somebody may run a node with it, change it, or pass it on outside GitHub. It is **not** true that a missing licence forbids everything, and not true that public code is free to use.
For a public testnet "unclear" is the problem: a careful outside operator will not run software on that basis. The parts from the Cosmos SDK are under Apache-2.0 in any case
([THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md)).

| | Apache-2.0 | MIT | AGPL-3.0 | No licence |
|---|---|---|---|---|
| Patents | Explicit grant; it ends for whoever sues | Says nothing about patents | Explicit grant | Nothing |
| Passing on | Allowed, also in closed products | Allowed, also in closed products | Only with the whole source, also for services | Forks within GitHub; otherwise ask the owner |
| Attribution | Licence, notices, statement of changes | Licence text | Licence, source | |
| Contributions | Under the same licence by default (section 5) | Not said | Same licence | Unclear |
| Commercial use | Yes | Yes | Yes, but companies avoid it | Not granted |
| Warranty | None, stated | None, stated | None, stated | Nothing is stated |
| Fits the ecosystem | Cosmos SDK, CometBFT use it; ibc-go uses MIT | Yes | Cannot be put into Apache projects | No |

**Recommendation: Apache-2.0** for everything in this repository. Four files are adapted from the Cosmos SDK, which has this licence, so nothing conflicts. The name and logo stay with the
owner: section 6 grants no trademark rights. Consequence: others may start a competing network with this code, and a licence once given cannot be taken back for the published version.

## Names and numbers

| Decision | Used now | Recommendation | Cheap to change until |
|---|---|---|---|
| Name of the chain | Wanger | Keep, after a search for trademarks by a professional | public testnet |
| Unit, smallest unit | WANG, `uwang`, 6 decimals | Keep: it fits chain, wallet, SDKs, fees and IBC, and an EVM is still possible ([ADR 0020](../architecture/EVM_DECISION.md)). One `uwang` is the smallest amount and the smallest fee step | public testnet |
| Address prefix | `wanger` | Keep, and register it in the public list of Bech32 prefixes (SLIP-173) | public testnet |
| Coin type (SLIP-44) | **1**, allocated to "Testnet (all coins)" | Keep 1 for all test networks. For a mainnet apply for an own number, see below | first real user |
| Chain ids | `wanger-local-1`, `wanger-integration-1`; the profile `wanger-testnet-1` exists and was never started as a network | `wanger-testnet-1`; mainnet `wanger-1` | each start |
| Test token | WANG everywhere | Show it as **tWANG** in wallet and explorer of a public testnet, so that nobody mistakes it for something of value | public testnet |

### Coin type: the procedure

Checked on 2026-12-31 in [SLIP-44](https://github.com/satoshilabs/slips/blob/master/slip-0044.md): number 1 is "Testnet (all coins)", 118 is ATOM, and there is no entry for Wanger. **Nobody has applied for one.**

1. Choose a free number between 0 and 2147483647 and a symbol of 3 or 4 letters that no other entry has. "WANG" was free on that day.
2. Open a pull request at `satoshilabs/slips` that adds one row, sorted by number. It must link to a wallet that implements BIP-44 for the coin; this repository has one.
3. Only after it is merged: change `CoinType` in `chain/app/params.go`, `COIN_TYPE` in both SDKs, and the shared test address. Existing recovery phrases then lead to other accounts, so this must happen before the first account of value.

Cost of the 1: wallets that only know the number 118 must be told the path, and hardware wallets may refuse a path that they do not know (not tested; no hardware wallet was used). Gain: a phrase used for tests never opens an account on a chain with real money.

### Keeping development and public networks apart

Every signature contains the chain id, so a transaction for one network is not valid on another. `genesis build` and `genesis check-network` refuse a public network when any address in the file belongs to a published test phrase or to a
key from the tests of this repository. Development networks make new random keys each time. What no program can see: a person who copies a key from a development network by hand. Make new keys for each network.

## Governance

| Parameter | Proposal | Reason |
|---|---|---|
| Voting period | 2 days on the testnet; 5 to 7 on a mainnet | People need a weekend |
| Quorum, threshold, veto | 33.4%, 50%, 33.4% | Defaults of the SDK, understood by everybody |
| Deposit | 100 WANG | Test value |
| Who decides at the start | The team, **and it must say so** | One holder of most of the stake is not governance |
| Spending from the community pool | Only by vote, never automatic | Tested |

Economic decisions: [ECONOMIC_MODEL_OPTIONS.md](../economics/ECONOMIC_MODEL_OPTIONS.md).

## Others

| Decision | Recommendation |
|---|---|
| Branch `claude/wanger-blockchain-complete-build` | Review it and make it `main`; protect `main` |
| Outside audit | Ask for offers now; it takes months |
| Reports to the projects we use | Approve them; the crash of key imports goes to a private address |
| Tests on hardware modules | Lend or buy one device for a test network |
| Publishing packages | Reserve the names on npm and PyPI after the licence |
