# Security gaps

Open points of this repository. Attack paths and mitigations are in [the threat model](../security/THREAT_MODEL.md).
Weaknesses of other Wanger repositories are not listed here, because this repository is public.

| # | Gap | Needed before |
|---|---|---|
| G1 | No independent audit | Mainnet |
| G2 | One team controls every validator of every existing network. The devnet proves software, not decentralisation | Any claim of decentralisation |
| G3 | The remote signer keeps its key in a file and has only run on the same computer as the node. No hardware module, no outside review | Public testnet |
| G4 | No sentry or DDoS setup. Load tests exist for one computer only; idle connections of one client can block an RPC port | Public testnet |
| G5 | The minimum fee is not enforced by consensus (T3) | Public testnet |
| G6 | GitHub settings (branch protection, private vulnerability reports, secret scanning) are the owner's to switch on; they could not be checked | Now |
| G7 | Alerts work, but reach nobody: no receiver, no agreed on-call | Public testnet |
| G8 | Releases are not signed and carry no provenance | First release |
| G9 | Defects in dependencies are worked around here, but not reported upstream: signer connection and full mempool (CometBFT), key import (SDK) | Public testnet |
