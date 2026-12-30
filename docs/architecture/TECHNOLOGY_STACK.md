# Technology stack

## In use

| Part | Choice | Version | Why |
|---|---|---|---|
| Language | Go | 1.26.12 | Newest patch of the Go line that the SDK release is built with (1.26.11) |
| Application framework | Cosmos SDK | v0.55.2 | The only line listed as "supported" |
| Consensus | CometBFT | v0.40.1 | The release notes of SDK v0.55.2 ask chains to use it instead of v0.40.0 |
| State store | IAVL and goleveldb, through `store/v2` | see `chain/go.mod` | Framework default |
| Node image | distroless static, no shell, user 65532 | pinned by digest | Small attack surface |
| Devnet | Docker Compose v2 | | Four separate containers and volumes |
| CI | GitHub Actions, actions by GitHub only, pinned by commit | | No third-party action can change the build |
| Analysis | golangci-lint v2.14.0 (with gosec), govulncheck | pinned in the `Makefile` | |

`chain/go.sum` pins every module by hash.

## Chosen for later milestones, not in use

PostgreSQL 16 (explorer index; same line as Wanger-platform), Prometheus and Grafana, buf (when Wanger gets its own
Protocol Buffers module), TypeScript and Python for the SDKs. Versions are chosen when the work starts.
