# Token model

Everything here is **for test networks**. No token has been issued, sold or valued, and none may be without explicit
approval and legal review.

| Item | Now |
|---|---|
| Unit | `uwang`; 1 WANG = 1,000,000 uwang |
| Supply | Fixed in genesis. No code can mint (ADR-0005) |
| Supply can fall by | slashing, burned governance deposits, key rotation fees (1 WANG each, tested) |
| Allocation on the devnet | 4 operators with 1,000,000 WANG each (half of it staked), alice and bob with 100,000 WANG each |
| Rewards | transaction fees only |

More detail and arithmetic: [ECONOMIC_MODEL_OPTIONS.md](ECONOMIC_MODEL_OPTIONS.md).

## Options for the owner's decision

| Option | For | Against |
|---|---|---|
| A. Fixed supply (current) | Simple, no dilution, no hidden policy | Fees must pay for security; a new chain has few fees |
| B. Inflation that follows the bonded share (`x/mint`) | Pays validators from day one; well known | Dilutes those who do not stake; the rate is a political question |
| C. Fixed supply plus a treasury that pays validators for a limited time | Pays early validators without minting | Needs a large genesis allocation in few hands |
| D. Burn part of the fees | Counterweight to B | Lowers the income of validators |

Recommendation: keep A for all test networks, and decide between B and C with an independent economic review before
mainnet. B needs only a standard module and an upgrade, so A closes no door.

## Risks

- **Concentration.** Whoever holds a third of the stake can stop the chain, and more than two thirds decide everything.
  A genesis distribution to one organisation is a centralised network, whatever the software can do.
- **Low security budget.** Cheap stake means cheap attacks.
- **Law.** A transferable token can be a regulated financial product. This is not legal advice; get some before a public
  distribution, also of "free" tokens.
