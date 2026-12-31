# Security architecture

Who trusts whom, and what stops an attacker at each border. Threats in detail: [THREAT_MODEL.md](THREAT_MODEL.md). Findings: [SECURITY_FINDINGS.md](SECURITY_FINDINGS.md).
No outside audit has happened.

```mermaid
flowchart LR
  I((Internet)) -->|26656| S[Sentries]
  I -->|HTTPS, by the operator's TLS proxy| P[Proxy: limits, allowed methods]
  P --> R[RPC node]
  P --> G[Gateway]
  G --> R
  R -->|26656| S
  S -->|private| V[Validator, no key]
  X[Signer: key, limits, log] -->|Noise, dials out| V
  M[Monitoring] -.->|private| S & V & X & R & G
```

| Border | Protection | Proof |
|---|---|---|
| Internet to validator | No route: the validator listens only in a private network, and sentries never tell its id | `verify.py`: separation, secrecy |
| Internet to RPC | List of allowed methods and paths, limits for requests, connections, sizes and time for each address, no administration | `verify.py`: abuse |
| Internet to gateway | Keys stored as hashes, limits for each key, errors without internals. It holds **no** key that can sign | `gateway` tests |
| Node to signer | Both sides prove who they are; the signer dials, so it has no open port; [limits](KEY_MANAGEMENT_OPERATIONS.md) | `TestSigner...`, `FuzzRequests` |
| User to chain | Keys stay in the browser or program of the user, encrypted; each signature shows what it signs | `web/tests`, SDK tests |
| Governance to chain | Only votes change rules. No administrator, and the genesis check finds a hidden one | `chain/app/gov_test.go`, `TestCheckFindsAHiddenAdministrator` |
| Other chains | Only light clients of CometBFT chains, quotas, off until a vote | `chain/app/ibc_test.go` |
| Developer to user | Locked and scanned dependencies, pinned actions and images, builds that anybody can repeat, checksums | CI |

## Rules for the code

- State transitions use no clock, random numbers or network; the linter enforces it.
- Containers and units run without root, read-only, without capabilities.
- Secrets come from files or the keyring, never from arguments, images or the repository. CI scans the whole history.
- A service that cannot do its work says so in its health check, and does not answer with old data as if it were new.
- Logs hold no keys, seed phrases, API keys or signed bytes.

## What it does not protect against

More than a third of the voting power in one hand; an attack that fills the internet line; a stolen signer machine; a computer of a user with malware; a mistake in Cosmos SDK, CometBFT or this code
that no test has shown. One team wrote and tested everything.
