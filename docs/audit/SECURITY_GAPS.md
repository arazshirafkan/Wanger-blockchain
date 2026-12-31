# Security gaps

Open points of this repository. Attack paths and mitigations are in [the threat model](../security/THREAT_MODEL.md).
Weaknesses of other Wanger repositories are not listed here, because this repository is public.

| # | Gap | Needed before |
|---|---|---|
| G1 | No independent audit | Mainnet |
| G2 | One team controls every validator of every existing network. The devnet proves software, not decentralisation | Any claim of decentralisation |
| G3 | The remote signer keeps its key in a file and has only run in a container of its own, not on another computer. No hardware module, no outside review | Public testnet |
| G4 | Sentries and RPC proxy were tested on one computer only. Nothing here stops a flood that fills the internet line | Public testnet |
| G6 | GitHub settings (branch protection, private vulnerability reports, secret scanning) are the owner's to switch on; they could not be checked | Now |
| G7 | Alerts reach a stand-in only: no real receiver, no agreed on-call | Public testnet |
| G8 | No release exists. Builds can be repeated by anybody; signing needs a key of the owner | First release |
| G9 | Defects in dependencies are worked around here, but not reported upstream: signer connection and full mempool (CometBFT), key import (SDK) | Public testnet |
