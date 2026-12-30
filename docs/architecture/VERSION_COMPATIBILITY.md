# Version compatibility

Checked on 2026-12-30 against the module files on proxy.golang.org, the release notes, and
<https://docs.cosmos.network/sdk/latest/release-family>.

| Line | Cosmos SDK | CometBFT | ibc-go | Status upstream |
|---|---|---|---|---|
| **Selected** | **v0.55.2** | **v0.40.1** (module asks for v0.40.0) | v11.3.0 asks for exactly these two | supported |
| Older | v0.53.9 | v0.38.27 | v10 | security patches only |
| Skipped | v0.54.x | v0.39.x | | no longer patched; v0.54.0 to v0.54.4 are retracted |
| Not used | | v1.0.x | | no SDK release uses it |

Notes:

- v0.55.0 is retracted. v0.55.2 has a security fix (GHSA-m5cv-cwvp-25hg), so nothing older may be used.
- The README of CometBFT still names v0.38 as the supported line. The release family page is newer and was followed.
- We found no upstream statement that calls v0.55 "recommended for production"; its status is "supported".
- Upstream supports one line at a time and patches the previous one for about three months. Plan one SDK upgrade per
  upstream line, each through an on-chain upgrade.
- `go.mod` keeps the two `replace` lines of the SDK's reference application (keyring fork, goleveldb).

To change a version: read `UPGRADING.md` of the SDK, change `chain/go.mod`, run `make verify test-sim`, and update this
file, [TECHNOLOGY_STACK.md](TECHNOLOGY_STACK.md), the `Makefile` and the `Dockerfile` together.
