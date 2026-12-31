# Changelog

## Unreleased

- First version of the chain: Cosmos SDK v0.55.2, CometBFT v0.40.1, standard modules, no minting.
- `wangerd genesis apply-network` and `check-network`; profiles for local, integration and a testnet proposal.
- `wangerd start` refuses an invalid `config.toml`; the SDK checks only a file that it creates itself.
- Four-validator devnet in Docker, end-to-end tests with real processes, simulation and fuzz tests, CI.
- Upgrades can migrate state and add stores; rehearsals with a second test version, also on the Docker devnet.
- `wanger-signer`: remote signer for test networks with an authenticated connection.
- Monitoring for the devnet: Prometheus, Alertmanager, Grafana, 17 tested alerts. The devnet switches SDK telemetry on.
- Load, fault and soak tests; tests for backup, recovery and key rotation; operation runbooks.
- The simulation needs a third of the memory; before, CI machines could run out of it.
- The unmaintained `x/crypto/openpgp` is replaced; no accepted vulnerability is left.
- `wangerd keys import` no longer crashes on a key file whose encrypted part is too short.
