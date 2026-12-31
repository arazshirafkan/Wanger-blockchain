# Releases

No release exists yet. The steps up to the signature are tested; publishing is a decision of the owner and nothing does it by itself.

## Version numbers

| Change | Number | Installation |
|---|---|---|
| Other state for the same blocks, also through a dependency | `v2.0.0`: first number, equal to the name of the plan on the chain | By vote, everybody at one height: [UPGRADE_POLICY.md](../governance/UPGRADE_POLICY.md) |
| New function without that | second number | One node after the other |
| Repair without that | third number | One node after the other |

Below `v1.0.0` nothing is promised. SDKs, gateway and pages carry the number of the chain release that they were tested with.

## Steps

1. `CHANGELOG.md`: rename "Unreleased" to the version. Say first what an operator must do.
2. All workflows green on the commit; `make verify` by a second person. For a state-breaking release also the rehearsal on an exported state.
3. Tag the commit with a signed tag. The workflow `Release build` runs all tests, builds and keeps the files as artifacts of the run.
4. **Somebody else** builds the same tag and compares:

   ```sh
   scripts/release.sh v0.1.0 dist && cat dist/SHA256SUMS
   ```

5. The owner signs `SHA256SUMS` with a key that is on no server (`SIGN_KEY=key.pem scripts/release.sh ...`) and publishes the files by hand.

## The first candidate: a proposal

| | |
|---|---|
| Tag | `v0.1.0-rc.1`, signed, on the commit that [FINAL_ENGINEERING_AUDIT.md](../audit/FINAL_ENGINEERING_AUDIT.md) names. **It does not exist. Only the owner may allow it** |
| Command | `scripts/release_candidate.sh <commit> v0.1.0-rc.1 <directory>` (about 10 minutes) |
| Content | programs, explorer, wallet, SDK packages, `operator-kit.tar.gz` (installation, sentries, proxies, monitoring, documents), `network-parameters.json`, `GENESIS_CHECK.txt`, `PROVENANCE.json`, `SHA256SUMS` |
| Checked by the script | every file is built twice and equal; the program knows its version; a genesis for the public profile can be built with new keys and refuses published ones; no key or database in a file |
| Not in it | a genesis, a key, an address of a server, a licence: those are decisions of the owner |

`PROVENANCE.json` names commit and tools. It is a statement of whoever built it, not a proof by somebody else.

## What is in it

`scripts/release.sh` takes only committed files, builds twice in different directories, the second time without cache, and stops when one byte differs.

| File | Content |
|---|---|
| `wangerd`, `wanger-signer`, `wanger-gateway`, `wanger-faucet` for Linux amd64 and arm64 | The arm64 files are built, **never run** |
| `MODULES.txt` | Every module inside the files, with version and checksum |
| `BUILD.json` | Commit, version, Go version |
| `NOTES.md` | The part of the changelog |
| `SHA256SUMS`, `SHA256SUMS.sig` | Checksums; signature if a key was given |

Provenance here means: everybody can repeat the build from the commit. There is no attestation by a third party: the one of GitHub writes to a
public log, which needs the owner's approval. Container images are **not** reproducible byte for byte, because they install package updates; the programs in
them come from the same source.

## Later, with approval

Publishing to npm, PyPI or a container registry. The package names are not reserved. No workflow has a credential for it.
