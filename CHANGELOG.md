# Changelog

## Unreleased

- First version of the chain: Cosmos SDK v0.55.2, CometBFT v0.40.1, standard modules, no minting.
- `wangerd genesis apply-network` and `check-network`; profiles for local, integration and a testnet proposal.
- `wangerd start` refuses an invalid `config.toml`; the SDK checks only a file that it creates itself.
- Four-validator devnet in Docker, end-to-end tests with real processes, simulation and fuzz tests, CI.
