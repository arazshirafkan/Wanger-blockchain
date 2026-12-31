# SDK guides

Three SDKs with the same rules: [TypeScript](../../sdk/typescript), [Python](../../sdk/python), [Go](../../sdk/go). They are tested against a real
four-node network (`make test-sdk`). None is published in a package registry and none was audited.

| | TypeScript | Python | Go |
|---|---|---|---|
| Connect | `Client.connect({chainId, endpoint})` | `Client.connect(Network(chain_id, url))` | `wanger.Dial(ctx, Config{...})` |
| Talks to | REST port, or a gateway at `/node` | the same | gRPC port |
| Amounts | `bigint` of uwang | `int` | `int64`, `math.Int` |
| Sign only | `sign`, or `prepare` and `signPrepared` | `sign` | `Sign` |
| Send bytes | `submit` | `submit` | `Submit` |
| Wait for the end | `wait` | `wait` | `Wait` |
| All of it | `send` | `send` | `Send` |

Every client checks the chain id when it connects and refuses another chain. Account numbers have 64 bits: never put them into a JavaScript `number`.

## Errors

Every failure carries one of these codes. **What to do depends on the code only**, never on the message.

| Code | Charged? | What to do |
|---|---|---|
| `insufficient_funds`, `invalid_transaction`, `rejected`, `fee_too_high`, `wrong_chain` | no | Change something. Trying again does not help |
| `insufficient_fee`, `sequence_mismatch` | no | Sign again |
| `mempool_full`, `unavailable` | no, see below | Send the **same bytes** again later. The SDK does it for you during `wait` |
| `failed` | the fee | It is in a block and had no effect. Read the message |
| `expired`, `replaced` | no | It can never be executed. Signing a new one is safe |
| `uncertain` | **perhaps** | Do **not** sign a new one. Call `wait` again with the same signed transaction |

`uncertain` means that the network was away for longer than you wanted to wait. If you sign a second payment now, both may be executed.
Every transaction ends at a block height (60 blocks by default), so after some time the answer is always certain.

## The safe way to pay

1. `sign`.
2. **Store the signed bytes, their hash and your own reference** in your database.
3. `submit`, then `wait`.
4. After a crash: load what has no result yet and call `wait` with it. `wait` sends the bytes again if needed.

One account sends one transaction at a time: each needs the sequence after the last one. For more, use several accounts, or several
messages in one transaction.

## Show before you sign

A wallet should show what the bytes say, not what the program meant (TypeScript):

```ts
const prepared = await client.prepare(key, messages);
const { messages: shown, fee } = decodeTx(prepared.unsigned);   // value is undefined for an unknown message: refuse to sign it
const signed = client.signPrepared(key, prepared);
```

## Keys

`lock` and `unlock` (TypeScript) encrypt a recovery phrase with a password. The Python and Go packages store nothing. A key in the memory of a
program can be read by whoever controls the computer; there is no support for hardware wallets.

## Versions

All three have version 0.1.0 and follow the chain in this repository. Before 1.0, a new minor version may break programs; the changelog
says so. How a release is made: [RELEASE_PROCESS.md](../releases/RELEASE_PROCESS.md).
