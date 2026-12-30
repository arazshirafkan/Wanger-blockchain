# Security gaps

Open points of this repository. Attack paths and mitigations are in [the threat model](../security/THREAT_MODEL.md).
Weaknesses of other Wanger repositories are not listed here, because this repository is public.

| # | Gap | Needed before |
|---|---|---|
| G1 | No independent audit | Mainnet |
| G2 | One team controls every validator of every existing network. The devnet proves software, not decentralisation | Any claim of decentralisation |
| G3 | Validator keys are plain files. A remote signer is documented, not tested | Public testnet |
| G4 | No sentry or DDoS setup, no load test | Public testnet |
| G5 | The minimum fee is not enforced by consensus (T3) | Public testnet |
| G6 | GitHub settings (branch protection, private vulnerability reports, secret scanning) are the owner's to switch on; they could not be checked | Now |
| G7 | No alerting for missed blocks, double signing or low disk | Public testnet |
| G8 | Releases are not signed and carry no provenance | First release |
