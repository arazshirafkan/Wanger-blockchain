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
- **Rules of the chain:** the fee floor is enforced by every node; modules `identity` and `assets`; IBC transfers with quotas. The upgrade `v2` brings them to a chain of the first version.
- Go, TypeScript and Python SDKs; gateway with indexer; faucet; explorer and wallet in English and Persian. Nothing is published.
- `wanger-signer` limits what a node can ask for, keeps an audit log, has metrics and prints its public key.
- `deploy/`: roles for nodes, proxy for a public RPC, setup of machines over SSH with systemd units, rehearsal of a public testnet.
- `wangerd genesis build` and `verify`: same inputs, same file; manifest to sign.
- Ten dashboards, 31 alerts, drills that check that messages arrive.
- Tests for delay, split networks, wrong clocks and a full disk. Releases that anybody can build again; scans of the images.
- A node that dies inside a commit starts again. Before, a crash during a large block could keep it down for ever.
- `wangerd keys import` no longer crashes on a key file whose encrypted part is too short.
