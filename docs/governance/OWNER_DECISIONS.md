# Decisions for the owner

Recommendations with reasons. **None of them is decided**, and the repository uses development values until then.

## Licence

There is no licence today: everybody can read the code, nobody may use, change or run it, including outside validators. This is not legal advice.

| | Apache-2.0 | MIT | AGPL-3.0 | No licence |
|---|---|---|---|---|
| Patents | Explicit grant; it ends for whoever sues | Silent | Explicit grant | |
| Passing on | Allowed, also in closed products | Allowed, also in closed products | Only with the whole source, also for services | Forbidden |
| Attribution | Licence, notices, statement of changes | Licence text | Licence, source | |
| Contributions | Under the same licence by default (section 5) | Not said | Same licence | Unclear |
| Commercial use | Yes | Yes | Yes, but companies avoid it | No |
| Fits the ecosystem | Cosmos SDK, CometBFT use it; ibc-go uses MIT | Yes | Cannot be put into Apache projects | No |

**Recommendation: Apache-2.0** for everything in this repository. Four files are adapted from the Cosmos SDK, which has this licence, so nothing conflicts. The name and logo stay with the
owner: section 6 grants no trademark rights. Consequence: others may start a competing network with this code, and a licence once given cannot be taken back for the published version.

## Names and numbers

| Decision | Used now | Recommendation | Cheap to change until |
|---|---|---|---|
| Name of the chain | Wanger | Keep, after a search for trademarks by a professional | public testnet |
| Unit, smallest unit | WANG, `uwang`, 6 decimals | Keep. 6 decimals is the habit of Cosmos chains; an EVM would need [another solution](../architecture/EVM_DECISION.md). Decide about EVM first | public testnet |
| Address prefix | `wanger` | Keep, and register it in the public list of Bech32 prefixes (SLIP-173) | public testnet |
| Coin type (SLIP-44) | 118, shared with other Cosmos chains | Either is defensible. 118: works with every Cosmos wallet at once. An own number: addresses cannot be linked with other chains, but each hardware wallet needs an app for it. **Recommended: stay at 118 for the testnet, and decide with the choice of wallets** | first real user |
| Chain ids | `wanger-local-1`, `wanger-integration-1` | `wanger-testnet-1`; mainnet `wanger-1` | each start |
| Test token | WANG everywhere | Show it as **tWANG** in wallet and explorer of a public testnet, so that nobody mistakes it for something of value | public testnet |

The entry about the coin type differs from ADR-0006, which wanted an own number. The reason for the change is the wallet support; both reasons are above for the owner to weigh.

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
