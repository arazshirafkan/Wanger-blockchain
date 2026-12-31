# Explorer

Shows blocks, transactions, accounts, validators and votes, in English and Persian. It holds no data of its own: everything comes
from the gateway under `/api`. A transaction is marked "Final" only when it is in a block without an error.

Develop: `npm ci && npm run build -w @wanger/sdk && npm run dev -w @wanger/explorer` with a gateway on port 8080. Test: `make test-web`.

Everything on a chain is written by strangers. The pages show it as text only, never as a link or HTML, and a content security policy
allows scripts from this site only.
