# Repository audit

Date: 2026-12-30. Status words: **verified** (read or run by the auditor), **not inspected**.

## Target repository

`arazshirafkan/Wanger-blockchain` was empty (verified): no commit, no branch, no pull request, no workflow, no file.
There was nothing to preserve, no duplicate, no abandoned component and no conflict with existing code. There is also
no `main` branch yet; see "Branches" below.

## Other Wanger repositories

Read at the newest commit of the default branch. History and side branches were not read, and their test suites were
not run.

| Repository | Commit | What it is | Go files | Blockchain code |
|---|---|---|---|---|
| Wanger-platform | c167047 | Shared services: accounts (OpenID Connect), API keys, billing, support, status. FastAPI, PostgreSQL | 0 | none |
| Wanger-web | dcd0f57 | Public website, English and Persian. React, Cloudflare Workers | 0 | none |
| Wanger-sec | 93d7778 | Telegram moderation bot. Python | 0 | none |
| Wanger-trading | 11404b3 | Trading decision support with simulated money. FastAPI, React | 0 | none |
| Wanger-build | 69bccc6 | README, licence and .gitignore only | 0 | none |

"None" is the result of a text search for blockchain, CometBFT, Cosmos SDK, secp256k1, web3, ethers, BIP-39 and
verifiable credentials.

**Not inspected:** the other repositories of the account (bots, games, academy, architect, medtrack and so on). The
inventory in `Wanger-platform/docs/01-ecosystem-audit.md` describes most of them and names no blockchain component.
Two repositories that belong to other people were left alone.

## Conclusions

1. The chain is built from zero, so the framework's conventions decide the layout.
2. Wanger ID, API keys and usage tracking exist in Wanger-platform. The developer gateway must use them, not copy them:
   [REUSABLE_COMPONENTS.md](REUSABLE_COMPONENTS.md), [INTEGRATION_MAP.md](INTEGRATION_MAP.md).
3. Wanger-platform, Wanger-web and Wanger-sec have no licence file, so publishing code copied from them needs the
   owner's decision first.

## Branches

Development happens on a branch. GitHub makes the first branch that is pushed to an empty repository the default one,
so the owner should create `main` from a reviewed commit and set it as the protected default branch.
