# Identity

The module `identity` stores public keys under an identifier, and revocations. **Nothing about a person belongs on the chain**, and no
message has a field for text. It makes no statement about legal identity.

| On the chain | Off the chain |
|---|---|
| `did:wanger:<40 hex digits>`, its keys, controller and recovery account | Names, documents, attributes, credentials, proofs |
| Hash of a random number for each **revoked** credential | Credentials that are valid, who holds them, who checked them |

## Rules

- The identifier is a hash of the creator's address and a random salt, so nobody can take it first.
- Controller or recovery account replace keys, controller and recovery account. An update names the version that it replaces.
- Keys are Ed25519, P-256 or secp256k1, named `key-1`, `key-2`... Invalid points are refused.
- Deactivation and revocation are final. An unknown issuer is an error, never "not revoked".
- Governance can stop new identifiers. It cannot change or read anything of a user.

## Credentials

Issuer, holder and verifier work outside the chain with SD-JWT credentials (RFC 9901), which let the holder show single attributes. The
verifier takes the issuer's key from the chain, checks the signature, and asks for the revocation of
`sha256(status id)`. The status id is a random number inside the credential. See the TypeScript SDK.

## Limits for privacy

- Controller account and DID are linked for everybody. Use an account that is used for nothing else, and one DID for each relation.
- A revocation shows that some credential of this issuer was revoked, and when. Issuers with few credentials should revoke in batches.
- A verifier that asks a public node reveals to that node which credential it checks. Use an own node.
- What is on the chain stays there. That is why there is no field for anything personal.

W3C DID Core describes the document; the method `did:wanger` is not registered with W3C. Tests: `chain/app/identity_test.go`.
