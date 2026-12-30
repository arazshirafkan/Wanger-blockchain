# Reusable components

Nothing has been integrated yet. The verdict says what to do when the milestone comes.

| Component | Where | Use for | Verdict |
|---|---|---|---|
| Wanger ID: OpenID Connect, ES256 tokens, public JWKS | Wanger-platform `modules/identity`, `core/tokens.py` | Sign-in to the developer gateway; account linking | Use as a service. Never as authority over a blockchain account |
| Offline token check | Wanger-platform `sdks/python/.../verify.py`, `sdks/typescript/src/tokens.ts` | Gateway checks tokens without calling the platform | Use the SDK |
| API keys, scopes, usage | Wanger-platform `modules/connect` | Gateway access control and usage | Use as a service |
| Rate limiter | Wanger-platform `core/ratelimit.py` | Gateway limits | Design is reusable; it counts in one process only |
| Status checks and heartbeats | Wanger-platform `modules/status` | Public network status | Use as a service |
| CI pattern: GitHub-owned actions only, tools pinned by digest, SBOM, gitleaks | Wanger-platform `.github/workflows/ci.yml` | This repository's pipelines | Pattern reused |
| Bilingual UI: i18next, right-to-left layout, Persian digits, axe tests | Wanger-web `src/i18n`, `e2e` | Explorer and wallet | Reuse the approach and texts |
