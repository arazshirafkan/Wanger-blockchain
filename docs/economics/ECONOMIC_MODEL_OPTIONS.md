# Economic options

For the owner's decision. Nothing here is decided, and nothing here is an offer, a forecast of value or legal advice. Test tokens have no value.
What runs today: [TOKEN_MODEL.md](TOKEN_MODEL.md), [FEE_MODEL.md](FEE_MODEL.md).

## The question behind all options

Somebody must pay the validators. The arithmetic does not depend on a price:

> yearly income of all validators = fees + new tokens + payments from a treasury

A simple transfer pays 0.003 to 0.005 WANG at today's floor.

| Transfers per day | Fees per year at 0.005 WANG | Share of a supply of 1,000,000,000 WANG |
|---|---|---|
| 1,000 | 1,825 WANG | 0.0002% |
| 100,000 | 182,500 WANG | 0.02% |
| 1,000,000 | 1,825,000 WANG | 0.18% |

Even a million transfers a day pay a small part of what other proof-of-stake networks give their validators through inflation, often several percent of the supply per year. So **fees alone
do not pay for security in the first years**, unless the floor is much higher or operators work for other reasons. The supply in this table is only an example.

## Options

| | A Fixed supply, fees only (now) | B Inflation by vote (`x/mint`) | C Treasury pays for a limited time | D Service fees |
|---|---|---|---|---|
| Who pays | Users | Everybody who does not stake | The first allocation | Users of registries, gateways |
| New code | none | standard module and an upgrade | none for single payments: a vote spends from the community pool | an upgrade: no module charges a fee of its own today |
| Early network | weak | strong | strong while it lasts | weak |
| Main danger | Few validators, cheap attack | Rate becomes a political fight; dilution | Few hands hold much; cliff at the end | Users avoid it |
| Way back | open | hard | ends by itself | easy |

They can be combined. Burning a part of the fees lowers the supply but takes income from the validators; without inflation it makes the main problem worse.

## Recommendation

1. Every test network: A. It is the simplest and keeps every other option open.
2. Mainnet, if there will be one: study C with a fixed end and a public payment plan first, B second. Reason: C can be ended and needs no change of the promise "nobody can mint".
3. Before that: an independent economist, a lawyer for each country where tokens would be given out, and data from a public testnet with outside validators.

## Decisions that the owner must make

| Decision | Default for tests | What to consider |
|---|---|---|
| Total supply and who gets what | devnet accounts only | No holder near a third; publish every allocation with its purpose. `wangerd genesis build` demands a purpose for each line |
| Locked allocations | none | The SDK has vesting accounts; not tested here |
| Floor of the gas price | 0.025 uwang | Has a meaning only with a value; a vote can change it between 0 and 1 |
| Commission, at least | 5% | Prevents a race to zero |
| Part for the community pool | 2% | Payments need a vote |
| Punishment: offline, double signing | 0.01%, 5% | Higher punishes beginners |
| Unbonding time | 21 days | Longer is safer and worse to use. IBC depends on it |
| Deposit for a proposal | 100 WANG | High keeps out spam and small holders |

A model with real numbers was not made: every input except the fee of a transaction would be invented.
