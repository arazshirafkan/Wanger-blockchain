# Web wallet

Keys are made, encrypted (scrypt, AES-256-GCM) and used in the browser and never leave it. **No independent audit. Test tokens only.**

- `src/core.ts` holds keys, networks and the life of a transaction and knows nothing about pages.
- What the user confirms is decoded from the very bytes that will be signed. Unknown messages cannot be signed.
- A transaction is stored before it is sent. A closed page goes on with the same bytes, and a second payment has to wait.
- The wallet locks after 5 minutes. The recovery phrase needs the password each time.
- `public/networks.json` lists the networks. Only addresses of the same site are accepted.

Not protected: a computer with malware, a browser extension that reads pages, a web server that delivers changed files. That last one is why a
wallet with real value would need a signed extension or app, or a hardware wallet. Hardware wallets are not supported.

Develop: like the explorer, with `-w @wanger/wallet`. Test: `make test-web`.
