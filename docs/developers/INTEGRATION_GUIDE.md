# Integration guide

How another product uses the chain. Nothing outside this repository is connected today, and nothing here was run by another team.

## Which door

| You want to | Use |
|---|---|
| Read, show, search | the gateway, [API_REFERENCE.md](API_REFERENCE.md) |
| Pay, stake, vote from your own key | an SDK, [SDK_GUIDES.md](SDK_GUIDES.md) |
| Let users sign | your page asks their wallet. **Never ask a user for a recovery phrase** |
| Identity of people or organisations | [IDENTITY.md](../protocol/IDENTITY.md) and `@wanger/sdk/credentials` |
| Certificates, tickets, product passports | [ASSETS.md](../protocol/ASSETS.md) |
| Another chain | IBC, [INTEROPERABILITY.md](../architecture/INTEROPERABILITY.md) |

## Receiving payments

1. Give every order its own address: `Key.fromMnemonic(words, n)`. A memo is easily forgotten, and it is public.
2. Watch `GET /v1/accounts/{address}/transactions` and count only `committed`. A block is final: there is no need to wait for more of them.
3. Read the amount from the transfer events, not from the message: a message can fail.

## Wanger ID and other Wanger services

- A user proves control of a DID by signing a challenge that names your service and expires (`presentCredential`, `verifyPresentation`).
- Verify the issuer against your own list. The chain says who controls a DID, **not** who that person is.
- Store on the chain: identifiers, public keys, commitments of revocations. Never names, documents, e-mail addresses, or hashes of them: a hash of
  something guessable can be guessed, and the chain never forgets.

## Before you go live

There is no "live" yet. A public network needs the decisions in [PUBLIC_TESTNET_READINESS.md](../deployment/PUBLIC_TESTNET_READINESS.md), a network with
real value an independent audit.
