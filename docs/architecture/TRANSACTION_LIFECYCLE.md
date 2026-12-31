# Transaction life cycle

**Submitted is not committed.** A node that answers "code 0" has checked a transaction, nothing more. CometBFT v0.40.1 even answers 0 and
then drops the transaction when its mempool fills up at that moment (about 4% under overload, [measured](../operations/LOAD_TEST_REPORT.md)).
All Wanger clients follow the rules on this page: the SDKs, the gateway and the wallet.

| State | Meaning | Final |
|---|---|---|
| `submitted` | A node took it, or may have taken it | no |
| `committed` | In a block, executed without error. CometBFT blocks are final, there are no confirmations to count | yes |
| `failed` | In a block, but its message failed. The fee is charged, nothing else changed | yes |
| `rejected` | The node refused it and it is in no block | yes, for this node |
| `expired` | The chain has passed its timeout height without it. It can never be committed | yes |
| `replaced` | Another transaction used its sequence. It can never be committed | yes |
| `uncertain` | The client stopped waiting. It can still be committed until its timeout height | no |

## Rules

1. Every transaction carries a **timeout height** (default: 60 blocks ahead). Without it a client can never know that a payment will *not*
   happen.
2. The hash is known before sending. It is stored first, then the transaction is sent.
3. While it is in no block, the client sends **the same bytes** again, at growing intervals. The account sequence lets them count only once,
   so this cannot pay twice.
4. A client **never signs a new transaction for the same payment** before the old one is `failed`, `rejected`, `expired` or `replaced`.
   `uncertain` is not on this list.
5. A program that may crash gives the gateway an `Idempotency-Key`. The same key with another transaction is refused and
   answers with the first hash.

## Error codes

The same words in the three SDKs and in the gateway:

| Code | Cause | What to do |
|---|---|---|
| `insufficient_funds` | Balance too small for amount or fee | Show it |
| `insufficient_fee` | Below the floor of the chain or the node | Ask for the fee again, sign again |
| `sequence_mismatch` | Another transaction of this account came first | Read the account again, sign again |
| `mempool_full` | The node is overloaded | The client sends the same bytes again |
| `fee_too_high` | The fee is above the limit that the client set | Ask the user |
| `invalid_transaction`, `rejected` | Refused for another reason; the log says which | Do not repeat |
| `wrong_chain` | The node belongs to another chain | Check the configuration |
| `unavailable` | No answer. The transaction may have arrived | Goes on as `submitted` |

## Limits

- "Not found" is the word of one node, which must keep a transaction index. Clients that move large amounts should ask two nodes.
- After a crash without the gateway, a program must look up the hash that it stored (rule 2) before it does anything else.
- The defect in CometBFT itself is still there. A fix would change code next to consensus; it belongs upstream. Report text:
  [UPSTREAM_REPORTS.md](../security/UPSTREAM_REPORTS.md).
