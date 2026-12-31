# API reference

Two programs: `wanger-gateway` (this page, first part) and `wanger-faucet`. Both answer JSON. Neither is needed by the chain, neither holds a key
of a user. Heights, amounts and other 64-bit numbers are strings.

## Common to all addresses

- **Limits.** 10 requests per second for each client without a key (`--rate`), 256 KiB for a body. Answer 429 has `Retry-After`.
- **API keys.** `Authorization: Bearer <key>`. Made by the operator with `wanger-gateway add-key <name>`, shown once, stored as a hash. A key has its own limit.
- **Errors.** `{"error":{"code":"…","message":"…","hash":"…"},"request_id":"…"}`. The codes of transactions are those of the [SDKs](SDK_GUIDES.md#errors).
  Others: `invalid_request` 400, `invalid_key` 401, `not_found` and `no_route` 404, `idempotency_conflict` 409, `rate_limited` 429, `unavailable` 502, `overloaded` 503.
- **Pages.** `limit` is 1 to 100, 20 by default. If the answer has `next`, pass it as `before` (or `offset`, `after`, see below).

## Reading

| Address | Answer |
|---|---|
| `GET /v1/network` | chain id, heights of index and node, time between blocks, number of transactions, supply, bonded tokens |
| `GET /v1/fees?gas_limit=` | lowest gas price that validators accept, and the fee for a gas limit |
| `GET /v1/blocks?before=` | newest blocks first |
| `GET /v1/blocks/{height}?after=` | a block and its transactions |
| `GET /v1/transactions?before=` | newest transactions first |
| `GET /v1/transactions/{hash}` | one transaction and its state |
| `GET /v1/accounts/{address}` | balances, stake, rewards, stake that is being released, number and sequence |
| `GET /v1/accounts/{address}/transactions?before=` | transactions that concern the account |
| `GET /v1/validators`, `/v1/validators/{address}` | validators |
| `GET /v1/proposals?offset=`, `/v1/proposals/{id}` | votes, with the current count |
| `GET /v1/search?q=` | `{"kind","id"}` for a height, hash or address |
| `GET /v1/usage` | requests of your API key |
| `GET /healthz`, `GET /readyz` | the process lives; its answers are current (503 with a reason if not) |

## Sending

`POST /v1/transactions` with `{"tx_bytes":"<base64 of the signed transaction>"}` answers **202**: the gateway keeps the bytes and sends them again until
they are in a block or can never be. **202 does not mean that it is in a block.** Ask `GET /v1/transactions/{hash}`:

| `state` | `final` | |
|---|---|---|
| `submitted` | no | a node had it; nothing is decided |
| `committed` | yes | executed |
| `failed` | yes | in a block, no effect, fee charged |
| `rejected`, `expired`, `replaced` | yes | never executed, nothing charged |

With the header `Idempotency-Key: <up to 128 characters>` a repeated request gets the first answer, and the same key with other bytes gets 409. The same
bytes are never executed twice in any case.

## `/node/`

A selected part of the node's own REST interface, for the TypeScript and Python SDKs: `new Client({endpoint: "https://…/node"})`. Everything else is refused.

## Metrics

On a second port, `--metrics`, which must stay internal: requests by route and status, duration, refusals, height of the index, open transactions.

## Faucet

`POST /v1/fund` with `{"address":"wanger1…"}`. Answers when the tokens are in a block, with the hash. Limited for each address, each client and each
day. `GET /healthz`. It refuses every chain that is not a test network.
